package serve

import (
	_ "embed"
	"encoding/json"
	"net"
	"net/http"
)

//go:embed dashboard.html
var dashboardHTML []byte

func (e *Engine) AdminHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(dashboardHTML)
	})
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(e.Stats.Snapshot(e.Node.Role))
	})
	mux.HandleFunc("/profiles", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(e.profilePayload())
	})
	return mux
}

func (e *Engine) profilePayload() map[string]any {
	n := e.Node
	upHost, upPort := splitHP(n.Upload, "443")
	downHost, downPort := splitHP(n.Download, "443")
	tlsName := n.DownloadTLSName
	if tlsName == "" {
		tlsName = downHost
	}
	paths := []string{n.Path}
	for p := range n.InboundRoutes {
		paths = append(paths, p)
	}
	return map[string]any{
		"paths":  paths,
		"upload": upHost + ":" + upPort,
		"stream": map[string]any{
			"network":  "xhttp",
			"security": "tls",
			"tlsSettings": map[string]any{
				"alpn":        []string{"h2", "http/1.1"},
				"fingerprint": "firefox",
				"serverName":  upHost,
			},
			"xhttpSettings": map[string]any{
				"mode": "stream-up",
				"path": n.Path,
				"extra": map[string]any{
					"downloadSettings": map[string]any{
						"address":  downHost,
						"port":     atoi(downPort),
						"network":  "xhttp",
						"security": "tls",
						"tlsSettings": map[string]any{
							"alpn":        []string{"h2", "http/1.1"},
							"fingerprint": "firefox",
							"serverName":  tlsName,
						},
						"xhttpSettings": map[string]any{
							"mode": "auto",
							"path": n.Path,
						},
					},
				},
			},
		},
	}
}

func splitHP(hp, def string) (string, string) {
	host, port, err := net.SplitHostPort(hp)
	if err != nil {
		return hp, def
	}
	return host, port
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}
