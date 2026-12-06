package serve

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/duolink/duolink/internal/config"
	"golang.org/x/net/http2"
)

type Engine struct {
	Node   *config.Node
	Dir    string
	Stats  *Stats
	fronts []*net.IPNet

	uploadTransport atomic.Pointer[http.RoundTripper]
	coreTransport   http.RoundTripper
	routeTransport  http.RoundTripper

	maxAge  time.Duration
	prewarm int
}

func NewEngine(n *config.Node, dir string) (*Engine, error) {
	e := &Engine{
		Node:    n,
		Dir:     dir,
		Stats:   &Stats{},
		prewarm: n.BackhaulPrewarm,
	}
	if n.BackhaulMaxAgeSeconds > 0 {
		e.maxAge = time.Duration(n.BackhaulMaxAgeSeconds) * time.Second
	}
	for _, cidr := range n.FrontNetworks {
		_, ipn, err := net.ParseCIDR(strings.TrimSpace(cidr))
		if err != nil {
			return nil, fmt.Errorf("FrontNetworks %q: %w", cidr, err)
		}
		e.fronts = append(e.fronts, ipn)
	}
	e.coreTransport = h2cTransport()
	e.routeTransport = h2cTransport()
	if n.Role == "upload" {
		rt, err := e.newBackhaulTransport()
		if err != nil {
			return nil, err
		}
		e.uploadTransport.Store(&rt)
		if e.prewarm > 0 {
			go e.prewarmBackhaul()
		}
		if e.maxAge > 0 {
			go e.rotateBackhaul()
		}
	}
	return e, nil
}

func h2cTransport() http.RoundTripper {
	return &http2.Transport{
		AllowHTTP: true,
		DialTLSContext: func(ctx context.Context, network, addr string, _ *tls.Config) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		},
	}
}

func (e *Engine) newBackhaulTransport() (http.RoundTripper, error) {
	tlsCfg, err := BackhaulClientTLS(e.Dir)
	if err != nil {
		return nil, err
	}
	return &http2.Transport{
		DialTLSContext: func(ctx context.Context, network, addr string, cfg *tls.Config) (net.Conn, error) {
			var d net.Dialer
			conn, err := d.DialContext(ctx, network, addr)
			if err != nil {
				return nil, err
			}
			return tls.Client(conn, tlsCfg), nil
		},
	}, nil
}

func (e *Engine) prewarmBackhaul() {
	rt := e.uploadTransport.Load()
	if rt == nil {
		return
	}
	client := &http.Client{Transport: *rt, Timeout: 5 * time.Second}
	for i := 0; i < e.prewarm; i++ {
		req, _ := http.NewRequest(http.MethodOptions, "https://"+e.Node.Backhaul+"/", nil)
		resp, err := client.Do(req)
		if err == nil {
			resp.Body.Close()
		}
	}
}

func (e *Engine) rotateBackhaul() {
	for {
		time.Sleep(e.maxAge)
		rt, err := e.newBackhaulTransport()
		if err != nil {
			continue
		}
		e.uploadTransport.Store(&rt)
	}
}

func (e *Engine) allowFront(r *http.Request) bool {
	if len(e.fronts) == 0 {
		return true
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	for _, n := range e.fronts {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func (e *Engine) matchRoute(path string) (prefix, target string, ok bool) {
	best := ""
	bestTarget := ""
	check := func(p, t string) {
		if p == "" {
			return
		}
		if path == p || strings.HasPrefix(path, strings.TrimRight(p, "/")+"/") || path == strings.TrimRight(p, "/") {
			if len(p) >= len(best) {
				best = p
				bestTarget = t
			}
		}
	}
	check(e.Node.Path, e.Node.Core)
	for p, t := range e.Node.InboundRoutes {
		dest := t
		if dest == "" {
			dest = e.Node.Core
		}
		check(p, dest)
	}
	if best == "" {
		return "", "", false
	}
	return best, bestTarget, true
}

func (e *Engine) Handler(fromBackhaul bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !fromBackhaul && !e.allowFront(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if !fromBackhaul && e.Node.MaxStreams > 0 {
			if int(e.Stats.ActiveStreams.Load()) >= e.Node.MaxStreams {
				e.Stats.BusyRejections.Add(1)
				http.Error(w, "too many streams", http.StatusServiceUnavailable)
				return
			}
		}
		_, target, ok := e.matchRoute(r.URL.Path)
		if !ok {
			http.NotFound(w, r)
			return
		}

		var transport http.RoundTripper
		var upstream *url.URL
		if e.Node.Role == "upload" && !fromBackhaul {
			rt := e.uploadTransport.Load()
			if rt == nil {
				http.Error(w, "backhaul unavailable", http.StatusBadGateway)
				return
			}
			transport = *rt
			upstream = &url.URL{Scheme: "https", Host: e.Node.Backhaul}
		} else {
			transport = e.coreTransport
			if target != e.Node.Core {
				transport = e.routeTransport
			}
			upstream = &url.URL{Scheme: "http", Host: target}
		}

		e.Stats.ActiveStreams.Add(1)
		defer e.Stats.ActiveStreams.Add(-1)

		wrapRequestBody(r, &e.Stats.UploadBodyBytes)

		proxy := httputil.ReverseProxy{
			Director: func(req *http.Request) {
				req.URL.Scheme = upstream.Scheme
				req.URL.Host = upstream.Host
				req.Host = upstream.Host
				if e.Node.ForwardClientIP {
					ip, _, _ := net.SplitHostPort(r.RemoteAddr)
					if ip != "" {
						req.Header.Set("X-Forwarded-For", ip)
					}
				}
			},
			Transport:     transport,
			FlushInterval: -1,
			ErrorHandler: func(rw http.ResponseWriter, req *http.Request, err error) {
				e.Stats.UpstreamErrors.Add(1)
				http.Error(rw, "upstream error", http.StatusBadGateway)
			},
		}

		cw := &countWriter{ResponseWriter: w, n: &e.Stats.DownloadBodyBytes}
		proxy.ServeHTTP(cw, r)
	})
}
