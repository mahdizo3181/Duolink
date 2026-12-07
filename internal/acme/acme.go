// Package acme locates and runs duolink-acme.sh (acme.sh wrapper for TLS certs).
package acme

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// FindScript returns the path to duolink-acme.sh.
func FindScript() (string, error) {
	candidates := []string{
		"/usr/local/share/duolink/duolink-acme.sh",
		"/usr/local/lib/duolink/duolink-acme.sh",
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "duolink-acme.sh"),
			filepath.Join(dir, "..", "share", "duolink", "duolink-acme.sh"),
		)
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "duolink-acme.sh"))
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("duolink-acme.sh not found (re-run the installer)")
}

// Run executes duolink-acme.sh with args; stdin/stdout/stderr inherited.
func Run(args ...string) error {
	script, err := FindScript()
	if err != nil {
		return err
	}
	cmd := exec.Command("bash", append([]string{script}, args...)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// CertPaths returns installed fullchain and key paths for domain.
func CertPaths(domain string) (fullchain, key string) {
	base := filepath.Join("/etc/duolink/certs", domain)
	return filepath.Join(base, "fullchain.pem"), filepath.Join(base, "privkey.pem")
}
