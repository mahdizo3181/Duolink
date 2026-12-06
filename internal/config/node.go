package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const (
	EnvDir     = "DUOLINK_DIR"
	DefaultDir = "/etc/duolink"
)

type Node struct {
	Role                 string            `json:"Role"`
	Upload               string            `json:"Upload"`
	Download             string            `json:"Download"`
	DownloadTLSName      string            `json:"DownloadTLSName"`
	Backhaul             string            `json:"Backhaul"`
	PublicListen         string            `json:"PublicListen"`
	BackListen           string            `json:"BackListen"`
	Core                 string            `json:"Core"`
	Admin                string            `json:"Admin"`
	Path                 string            `json:"Path"`
	MaxStreams           int               `json:"MaxStreams"`
	FrontNetworks        []string          `json:"FrontNetworks"`
	InboundRoutes         map[string]string `json:"InboundRoutes,omitempty"`
	BackhaulPrewarm       int               `json:"BackhaulPrewarm,omitempty"`
	BackhaulMaxAgeSeconds int               `json:"BackhaulMaxAgeSeconds,omitempty"`
	ForwardClientIP       bool              `json:"ForwardClientIP,omitempty"`
}

func Dir() string {
	if d := os.Getenv(EnvDir); d != "" {
		return d
	}
	return DefaultDir
}

func NodePath(dir string) string { return filepath.Join(dir, "node.json") }
func CorePath(dir string) string { return filepath.Join(dir, "core.json") }

func LoadNode(dir string) (*Node, error) {
	b, err := os.ReadFile(NodePath(dir))
	if err != nil {
		return nil, err
	}
	var n Node
	if err := json.Unmarshal(b, &n); err != nil {
		return nil, fmt.Errorf("node.json: %w", err)
	}
	return &n, nil
}

func SaveNode(dir string, n *Node) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	b, err := json.MarshalIndent(n, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := NodePath(dir) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, NodePath(dir))
}
