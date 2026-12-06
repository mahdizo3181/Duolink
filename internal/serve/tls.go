package serve

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"path/filepath"
)

func publicCertPaths() (cert, key string, err error) {
	candidates := []string{}
	if d := os.Getenv("CREDENTIALS_DIRECTORY"); d != "" {
		candidates = append(candidates, d)
	}
	if d := os.Getenv("DUOLINK_TLS_DIR"); d != "" {
		candidates = append(candidates, d)
	}
	candidates = append(candidates, configDirFallback())
	for _, dir := range candidates {
		c := filepath.Join(dir, "public.pem")
		k := filepath.Join(dir, "public.key")
		if fileOK(c) && fileOK(k) {
			return c, k, nil
		}
	}
	return "", "", fmt.Errorf("public TLS certificate not found (public.pem / public.key)")
}

func configDirFallback() string {
	if d := os.Getenv("DUOLINK_DIR"); d != "" {
		return d
	}
	return "/etc/duolink"
}

func fileOK(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Size() > 0
}

func LoadPublicTLS() (*tls.Config, error) {
	certFile, keyFile, err := publicCertPaths()
	if err != nil {
		return nil, err
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
		NextProtos:   []string{"h2", "http/1.1"},
	}, nil
}

func LoadLinkPool(dir string) (*x509.CertPool, error) {
	pem, err := os.ReadFile(filepath.Join(dir, "link-ca.pem"))
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("invalid link-ca.pem")
	}
	return pool, nil
}

func LoadLinkCertificate(dir string) (tls.Certificate, error) {
	return tls.LoadX509KeyPair(
		filepath.Join(dir, "link-cert.pem"),
		filepath.Join(dir, "link-key.pem"),
	)
}

func BackhaulServerTLS(dir string) (*tls.Config, error) {
	pool, err := LoadLinkPool(dir)
	if err != nil {
		return nil, err
	}
	cert, err := LoadLinkCertificate(dir)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientCAs:    pool,
		ClientAuth:   tls.RequireAndVerifyClientCert,
		MinVersion:   tls.VersionTLS12,
		NextProtos:   []string{"h2", "http/1.1"},
	}, nil
}

func BackhaulClientTLS(dir string) (*tls.Config, error) {
	pool, err := LoadLinkPool(dir)
	if err != nil {
		return nil, err
	}
	cert, err := LoadLinkCertificate(dir)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      pool,
		ServerName:   "duolink-exit.internal",
		MinVersion:   tls.VersionTLS12,
		NextProtos:   []string{"h2", "http/1.1"},
	}, nil
}
