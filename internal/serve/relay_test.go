package serve_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/duolink/duolink/internal/certs"
	"github.com/duolink/duolink/internal/config"
	"github.com/duolink/duolink/internal/serve"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
)

func TestUploadToExitRelay(t *testing.T) {
	dir := t.TempDir()
	uploadDir := filepath.Join(dir, "upload")
	exitDir := filepath.Join(dir, "exit")

	ca, err := certs.NewLinkCA()
	if err != nil {
		t.Fatal(err)
	}
	caPEM := ca.CAPEM()
	upCert, upKey, err := ca.Issue("duolink-upload.internal", 1)
	if err != nil {
		t.Fatal(err)
	}
	exCert, exKey, err := ca.Issue("duolink-exit.internal", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := certs.WritePair(uploadDir, "upload", caPEM, upCert, upKey); err != nil {
		t.Fatal(err)
	}
	if err := certs.WritePair(exitDir, "exit", caPEM, exCert, exKey); err != nil {
		t.Fatal(err)
	}

	pubCert, pubKey := mustSelfSigned(t, "localhost")
	for _, d := range []string{uploadDir, exitDir} {
		if err := os.WriteFile(filepath.Join(d, "public.pem"), pubCert, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "public.key"), pubKey, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	coreLn := startH2CCore(t)
	coreAddr := coreLn.Addr().String()

	backLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	pubUp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	pubEx, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	adminUp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	adminEx, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	path := "/connect/testpath"
	uploadNode := &config.Node{
		Role: "upload", Upload: "127.0.0.1:443", Download: "127.0.0.1:443",
		DownloadTLSName: "localhost", Backhaul: backLn.Addr().String(),
		PublicListen: pubUp.Addr().String(), Core: coreAddr,
		Admin: adminUp.Addr().String(), Path: path, MaxStreams: 0,
	}
	exitNode := &config.Node{
		Role: "exit", Upload: "127.0.0.1:443", Download: "127.0.0.1:443",
		DownloadTLSName: "localhost", Backhaul: backLn.Addr().String(),
		PublicListen: pubEx.Addr().String(), BackListen: backLn.Addr().String(),
		Core: coreAddr, Admin: adminEx.Addr().String(), Path: path, MaxStreams: 0,
	}
	if err := config.SaveNode(uploadDir, uploadNode); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveNode(exitDir, exitNode); err != nil {
		t.Fatal(err)
	}

	startNode(t, exitDir, exitNode, pubEx, backLn, adminEx)
	startNode(t, uploadDir, uploadNode, pubUp, nil, adminUp)
	time.Sleep(200 * time.Millisecond)

	client := &http.Client{
		Transport: &http2.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"h2"}},
		},
		Timeout: 5 * time.Second,
	}

	body := []byte("hello-relay")
	resp, err := client.Post("https://"+pubUp.Addr().String()+path+"/sess", "application/octet-stream", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("upload POST: %v", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("upload status %d body %s", resp.StatusCode, b)
	}
	want := fmt.Sprintf("OK POST %s/sess bytes=%d", path, len(body))
	if string(b) != want {
		t.Fatalf("got %q want %q", b, want)
	}

	resp, err = client.Get("https://" + pubEx.Addr().String() + path + "/sess")
	if err != nil {
		t.Fatalf("exit GET: %v", err)
	}
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("exit status %d body %s", resp.StatusCode, b)
	}
	want = fmt.Sprintf("OK GET %s/sess bytes=0", path)
	if string(b) != want {
		t.Fatalf("got %q want %q", b, want)
	}

	st, err := http.Get("http://" + adminUp.Addr().String() + "/status")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Body.Close()
	raw, _ := io.ReadAll(st.Body)
	if !strings.Contains(string(raw), "upload_body_bytes") || !strings.Contains(string(raw), `"role"`) {
		t.Fatalf("bad status: %s", raw)
	}
}

func startNode(t *testing.T, dir string, n *config.Node, pubLn net.Listener, backLn net.Listener, adminLn net.Listener) {
	t.Helper()
	t.Setenv("DUOLINK_TLS_DIR", dir)
	engine, err := serve.NewEngine(n, dir)
	if err != nil {
		t.Fatal(err)
	}
	pubTLS, err := serve.LoadPublicTLS()
	if err != nil {
		t.Fatal(err)
	}
	go http.Serve(adminLn, engine.AdminHandler())

	go func() {
		tlsLn := tls.NewListener(pubLn, pubTLS)
		srv := &http.Server{Handler: engine.Handler(false), ReadHeaderTimeout: 5 * time.Second}
		_ = http2.ConfigureServer(srv, &http2.Server{})
		_ = srv.Serve(tlsLn)
	}()

	if n.Role == "exit" && backLn != nil {
		backTLS, err := serve.BackhaulServerTLS(dir)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			tlsLn := tls.NewListener(backLn, backTLS)
			srv := &http.Server{Handler: engine.Handler(true), ReadHeaderTimeout: 5 * time.Second}
			_ = http2.ConfigureServer(srv, &http2.Server{})
			_ = srv.Serve(tlsLn)
		}()
	}
}

func startH2CCore(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintf(w, "OK %s %s bytes=%d", r.Method, r.URL.Path, len(b))
	})
	srv := &http.Server{Handler: h2c.NewHandler(mux, &http2.Server{})}
	go srv.Serve(ln)
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()); ln.Close() })
	return ln
}

func mustSelfSigned(t *testing.T, cn string) (certPEM, keyPEM []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{cn},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	b, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: b})
	return
}
