package config

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strconv"
)

type CoreConfig struct {
	Log       CoreLog       `json:"log"`
	Inbounds  []CoreInbound `json:"inbounds"`
	Outbounds []any         `json:"outbounds"`
	Routing   CoreRouting   `json:"routing"`
}

type CoreLog struct {
	Loglevel string `json:"loglevel"`
}

type CoreInbound struct {
	Listen         string         `json:"listen"`
	Port           int            `json:"port"`
	Protocol       string         `json:"protocol"`
	Settings       CoreSettings   `json:"settings"`
	StreamSettings map[string]any `json:"streamSettings"`
}

type CoreSettings struct {
	Clients    []CoreClient `json:"clients"`
	Decryption string       `json:"decryption"`
}

type CoreClient struct {
	Email string `json:"email"`
	ID    string `json:"id"`
}

type CoreRouting struct {
	DomainStrategy string          `json:"domainStrategy"`
	Rules          []map[string]any `json:"rules"`
}

func DefaultCore(path, coreAddr string) (*CoreConfig, error) {
	host, portStr, err := net.SplitHostPort(coreAddr)
	if err != nil {
		return nil, fmt.Errorf("Core address: %w", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, fmt.Errorf("Core port: %w", err)
	}
	return &CoreConfig{
		Log: CoreLog{Loglevel: "warning"},
		Inbounds: []CoreInbound{{
			Listen:   host,
			Port:     port,
			Protocol: "vless",
			Settings: CoreSettings{
				Clients:    []CoreClient{},
				Decryption: "none",
			},
			StreamSettings: map[string]any{
				"network": "xhttp",
				"xhttpSettings": map[string]any{
					"mode": "auto",
					"path": path,
				},
			},
		}},
		Outbounds: []any{
			map[string]any{
				"protocol": "freedom",
				"settings": map[string]any{"domainStrategy": "UseIP"},
				"tag":      "internet",
			},
			map[string]any{
				"protocol": "blackhole",
				"tag":      "deny",
			},
		},
		Routing: CoreRouting{
			DomainStrategy: "IPOnDemand",
			Rules: []map[string]any{{
				"type": "field",
				"ip": []string{
					"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8",
					"169.254.0.0/16", "172.16.0.0/12", "192.168.0.0/16",
					"224.0.0.0/4", "240.0.0.0/4",
					"::/128", "::1/128", "fc00::/7", "fe80::/10", "ff00::/8",
				},
				"outboundTag": "deny",
			}},
		},
	}, nil
}

func LoadCore(dir string) (*CoreConfig, error) {
	b, err := os.ReadFile(CorePath(dir))
	if err != nil {
		return nil, err
	}
	var c CoreConfig
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func SaveCore(dir string, c *CoreConfig) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := CorePath(dir) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, CorePath(dir))
}

func FirstUserSeed(c *CoreConfig, email, id string) {
	if len(c.Inbounds) == 0 {
		return
	}
	if len(c.Inbounds[0].Settings.Clients) == 0 {
		c.Inbounds[0].Settings.Clients = []CoreClient{{Email: email, ID: id}}
	}
}
