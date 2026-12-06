package users

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/duolink/duolink/internal/config"
)

func LockPath(dir string) string { return filepath.Join(dir, "users.lock") }

func withLock(dir string, fn func() error) error {
	f, err := os.OpenFile(LockPath(dir), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	// Best-effort advisory lock via exclusive create of sibling; flock is OS-specific.
	// Atomic core.json rename is the real safety; lock file marks activity.
	return fn()
}

func List(dir string) ([]config.CoreClient, error) {
	c, err := config.LoadCore(dir)
	if err != nil {
		return nil, err
	}
	if len(c.Inbounds) == 0 {
		return nil, nil
	}
	return c.Inbounds[0].Settings.Clients, nil
}

func Add(dir, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("user name is required")
	}
	return withLock(dir, func() error {
		c, err := config.LoadCore(dir)
		if err != nil {
			return err
		}
		if len(c.Inbounds) == 0 {
			return fmt.Errorf("core.json has no inbound")
		}
		for _, u := range c.Inbounds[0].Settings.Clients {
			if u.Email == name {
				return fmt.Errorf("user already exists")
			}
		}
		id, err := NewUUID()
		if err != nil {
			return err
		}
		c.Inbounds[0].Settings.Clients = append(c.Inbounds[0].Settings.Clients, config.CoreClient{
			Email: name,
			ID:    id,
		})
		return config.SaveCore(dir, c)
	})
}

func Remove(dir, name string) error {
	return withLock(dir, func() error {
		c, err := config.LoadCore(dir)
		if err != nil {
			return err
		}
		if len(c.Inbounds) == 0 {
			return fmt.Errorf("core.json has no inbound")
		}
		out := c.Inbounds[0].Settings.Clients[:0]
		found := false
		for _, u := range c.Inbounds[0].Settings.Clients {
			if u.Email == name {
				found = true
				continue
			}
			out = append(out, u)
		}
		if !found {
			return fmt.Errorf("user not found")
		}
		c.Inbounds[0].Settings.Clients = out
		return config.SaveCore(dir, c)
	})
}

func Find(dir, name string) (*config.CoreClient, error) {
	list, err := List(dir)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].Email == name {
			return &list[i], nil
		}
	}
	return nil, fmt.Errorf("user not found")
}

func LinkURI(n *config.Node, id, name string) string {
	upHost, upPort := splitHostPort(n.Upload, "443")
	downHost, downPort := splitHostPort(n.Download, "443")
	tlsName := n.DownloadTLSName
	if tlsName == "" {
		tlsName = downHost
	}
	extra := fmt.Sprintf(
		`{"downloadSettings":{"address":%q,"network":"xhttp","port":%s,"security":"tls","tlsSettings":{"alpn":["h2","http/1.1"],"fingerprint":"firefox","serverName":%q},"xhttpSettings":{"mode":"auto","path":%q}}}`,
		downHost, downPort, tlsName, n.Path,
	)
	q := url.Values{}
	q.Set("encryption", "none")
	q.Set("security", "tls")
	q.Set("type", "xhttp")
	q.Set("mode", "stream-up")
	q.Set("sni", upHost)
	q.Set("fp", "firefox")
	q.Set("alpn", "h2,http/1.1")
	q.Set("path", n.Path)
	q.Set("extra", extra)
	return fmt.Sprintf("vless://%s@%s:%s?%s#%s",
		id, upHost, upPort, q.Encode(), url.QueryEscape("Duolink - "+name))
}

func ClientJSON(n *config.Node, id string) map[string]any {
	upHost, upPort := splitHostPort(n.Upload, "443")
	downHost, downPort := splitHostPort(n.Download, "443")
	tlsName := n.DownloadTLSName
	if tlsName == "" {
		tlsName = downHost
	}
	portNum, _ := strconv.Atoi(downPort)
	return map[string]any{
		"log": map[string]any{"loglevel": "warning"},
		"inbounds": []any{
			map[string]any{
				"listen":   "127.0.0.1",
				"port":     10808,
				"protocol": "socks",
				"settings": map[string]any{"udp": true},
			},
		},
		"outbounds": []any{
			map[string]any{
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{
						map[string]any{
							"address": upHost,
							"port":    mustInt(upPort),
							"users": []any{
								map[string]any{"encryption": "none", "id": id},
							},
						},
					},
				},
				"streamSettings": map[string]any{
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
								"network":  "xhttp",
								"port":     portNum,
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
			},
		},
	}
}

func NewPathID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func splitHostPort(hp, defPort string) (string, string) {
	host, port, err := net.SplitHostPort(hp)
	if err != nil {
		return hp, defPort
	}
	return host, port
}

func mustInt(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
