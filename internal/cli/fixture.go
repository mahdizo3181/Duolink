package cli

import (
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return fs
}

func httpishFixture(token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/sample", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Duolink-Bench-Token") != token && r.URL.Query().Get("token") != token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.Method {
		case http.MethodGet:
			mib, _ := strconv.Atoi(r.URL.Query().Get("mib"))
			if mib <= 0 {
				mib = 1
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Length", strconv.Itoa(mib*1024*1024))
			buf := make([]byte, 32*1024)
			_, _ = rand.Read(buf)
			left := mib * 1024 * 1024
			for left > 0 {
				n := len(buf)
				if n > left {
					n = left
				}
				if _, err := w.Write(buf[:n]); err != nil {
					return
				}
				left -= n
			}
		case http.MethodPost, http.MethodPut:
			n, err := io.Copy(io.Discard, r.Body)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"received": n})
		default:
			http.Error(w, "method", http.StatusMethodNotAllowed)
		}
	})
	return mux
}

func serveHTTP(addr string, h http.Handler) error {
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	return srv.ListenAndServe()
}

func runBenchFull(socks, target string, parallel, mib int) error {
	token := os.Getenv("DUOLINK_BENCH_TOKEN")
	if token == "" {
		return fmt.Errorf("set DUOLINK_BENCH_TOKEN")
	}
	fmt.Printf("bench socks=%s target=%s parallel=%d mib=%d\n", socks, target, parallel, mib)

	client := &http.Client{
		Transport: &http.Transport{
			DialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
			Dial: func(network, addr string) (net.Conn, error) {
				return dialSOCKS5(socks, addr)
			},
			DisableCompression: true,
		},
	}

	if err := benchDirection(client, "download", parallel, func() (int64, error) {
		u := fmt.Sprintf("%s?mib=%d&token=%s", target, mib, token)
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			return 0, err
		}
		req.Header.Set("X-Duolink-Bench-Token", token)
		resp, err := client.Do(req)
		if err != nil {
			return 0, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			return 0, fmt.Errorf("status %d: %s", resp.StatusCode, b)
		}
		return io.Copy(io.Discard, resp.Body)
	}); err != nil {
		return err
	}

	return benchDirection(client, "upload", parallel, func() (int64, error) {
		size := int64(mib) * 1024 * 1024
		pr, pw := io.Pipe()
		go func() {
			buf := make([]byte, 32*1024)
			_, _ = rand.Read(buf)
			left := size
			var err error
			for left > 0 && err == nil {
				n := int64(len(buf))
				if n > left {
					n = left
				}
				_, err = pw.Write(buf[:n])
				left -= n
			}
			_ = pw.CloseWithError(err)
		}()
		req, err := http.NewRequest(http.MethodPost, target+"?token="+token, pr)
		if err != nil {
			return 0, err
		}
		req.Header.Set("X-Duolink-Bench-Token", token)
		req.ContentLength = size
		resp, err := client.Do(req)
		if err != nil {
			return 0, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			return 0, fmt.Errorf("status %d: %s", resp.StatusCode, b)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		return size, nil
	})
}

func benchDirection(client *http.Client, name string, parallel int, fn func() (int64, error)) error {
	_ = client
	var wg sync.WaitGroup
	var total atomic.Int64
	errCh := make(chan error, parallel)
	start := time.Now()
	for i := 0; i < parallel; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := fn()
			if err != nil {
				errCh <- err
				return
			}
			total.Add(n)
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		return fmt.Errorf("%s: %w", name, err)
	}
	elapsed := time.Since(start).Seconds()
	if elapsed <= 0 {
		elapsed = 0.001
	}
	mbps := float64(total.Load()) * 8 / elapsed / 1e6
	fmt.Printf("%s: %d bytes in %.2fs (%.2f Mbit/s)\n", name, total.Load(), elapsed, mbps)
	return nil
}

func dialSOCKS5(proxy, addr string) (net.Conn, error) {
	conn, err := net.DialTimeout("tcp", proxy, 10*time.Second)
	if err != nil {
		return nil, err
	}
	if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		conn.Close()
		return nil, err
	}
	resp := make([]byte, 2)
	if _, err := io.ReadFull(conn, resp); err != nil || resp[0] != 5 || resp[1] != 0 {
		conn.Close()
		return nil, fmt.Errorf("socks greeting failed")
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		conn.Close()
		return nil, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		conn.Close()
		return nil, err
	}
	req := []byte{0x05, 0x01, 0x00, 0x03, byte(len(host))}
	req = append(req, host...)
	req = append(req, byte(port>>8), byte(port))
	if _, err := conn.Write(req); err != nil {
		conn.Close()
		return nil, err
	}
	hdr := make([]byte, 4)
	if _, err := io.ReadFull(conn, hdr); err != nil {
		conn.Close()
		return nil, err
	}
	if hdr[1] != 0 {
		conn.Close()
		return nil, fmt.Errorf("socks connect status %d", hdr[1])
	}
	switch hdr[3] {
	case 0x01:
		_, err = io.ReadFull(conn, make([]byte, 4+2))
	case 0x03:
		l := make([]byte, 1)
		if _, err = io.ReadFull(conn, l); err == nil {
			_, err = io.ReadFull(conn, make([]byte, int(l[0])+2))
		}
	case 0x04:
		_, err = io.ReadFull(conn, make([]byte, 16+2))
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}
