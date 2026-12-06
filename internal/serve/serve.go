package serve

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/duolink/duolink/internal/config"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
)

func Run() error {
	dir := config.Dir()
	n, err := config.LoadNode(dir)
	if err != nil {
		return fmt.Errorf("open %s: %w", config.NodePath(dir), err)
	}
	if n.Role != "upload" && n.Role != "exit" {
		return fmt.Errorf("invalid Role %q", n.Role)
	}

	engine, err := NewEngine(n, dir)
	if err != nil {
		return err
	}

	publicTLS, err := LoadPublicTLS()
	if err != nil {
		return err
	}

	errCh := make(chan error, 3)

	// Admin dashboard (plain HTTP on loopback)
	go func() {
		srv := &http.Server{
			Addr:              n.Admin,
			Handler:           engine.AdminHandler(),
			ReadHeaderTimeout: 10 * time.Second,
		}
		errCh <- srv.ListenAndServe()
	}()

	// Public TLS listener
	go func() {
		ln, err := net.Listen("tcp", n.PublicListen)
		if err != nil {
			errCh <- err
			return
		}
		tlsLn := tls.NewListener(ln, publicTLS)
		srv := &http.Server{
			Handler:           engine.Handler(false),
			ReadHeaderTimeout: 20 * time.Second,
			IdleTimeout:       15 * time.Minute,
		}
		_ = http2.ConfigureServer(srv, &http2.Server{})
		errCh <- srv.Serve(tlsLn)
	}()

	// Exit backhaul mTLS listener
	if n.Role == "exit" {
		if n.BackListen == "" {
			return fmt.Errorf("exit node missing BackListen")
		}
		backTLS, err := BackhaulServerTLS(dir)
		if err != nil {
			return err
		}
		go func() {
			ln, err := net.Listen("tcp", n.BackListen)
			if err != nil {
				errCh <- err
				return
			}
			tlsLn := tls.NewListener(ln, backTLS)
			srv := &http.Server{
				Handler:           engine.Handler(true),
				ReadHeaderTimeout: 20 * time.Second,
				IdleTimeout:       15 * time.Minute,
			}
			_ = http2.ConfigureServer(srv, &http2.Server{})
			errCh <- srv.Serve(tlsLn)
		}()
	}

	return <-errCh
}

// H2CServer is available for local tests against cleartext HTTP/2 upstreams.
func H2CServer(handler http.Handler) http.Handler {
	h2s := &http2.Server{}
	return h2c.NewHandler(handler, h2s)
}
