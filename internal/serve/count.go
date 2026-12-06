package serve

import (
	"io"
	"net/http"
	"sync/atomic"
)

type countReadCloser struct {
	io.ReadCloser
	n *atomic.Int64
}

func (c countReadCloser) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	if n > 0 {
		c.n.Add(int64(n))
	}
	return n, err
}

type countWriter struct {
	http.ResponseWriter
	n     *atomic.Int64
	wrote int64
}

func (w *countWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	if n > 0 {
		w.n.Add(int64(n))
		w.wrote += int64(n)
	}
	return n, err
}

func (w *countWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func wrapRequestBody(r *http.Request, n *atomic.Int64) {
	if r.Body == nil || r.Body == http.NoBody {
		return
	}
	r.Body = countReadCloser{ReadCloser: r.Body, n: n}
}
