package platform

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"
)

var gzipPool = sync.Pool{New: func() any { w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed); return w }}

// compressed shrinks text answers for callers that accept it, to spare the
// server's bandwidth. Archives and fonts are already compressed.
type compressed struct {
	http.ResponseWriter
	zip     *gzip.Writer
	decided bool
}

func (c *compressed) WriteHeader(status int) {
	if !c.decided {
		c.decided = true
		h := c.Header()
		kind := h.Get("Content-Type")
		text := strings.HasPrefix(kind, "text/") || strings.HasPrefix(kind, "application/json") ||
			strings.HasPrefix(kind, "application/javascript") || strings.HasPrefix(kind, "image/svg")
		if text && status == http.StatusOK || text && status == http.StatusCreated {
			h.Set("Content-Encoding", "gzip")
			h.Add("Vary", "Accept-Encoding")
			h.Del("Content-Length")
			c.zip = gzipPool.Get().(*gzip.Writer)
			c.zip.Reset(c.ResponseWriter)
		}
	}
	c.ResponseWriter.WriteHeader(status)
}

func (c *compressed) Write(b []byte) (int, error) {
	if !c.decided {
		c.WriteHeader(http.StatusOK)
	}
	if c.zip != nil {
		return c.zip.Write(b)
	}
	return c.ResponseWriter.Write(b)
}

func compress(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || r.Header.Get("Range") != "" || r.Method == http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		c := &compressed{ResponseWriter: w}
		defer func() {
			if c.zip != nil {
				_ = c.zip.Close()
				gzipPool.Put(c.zip)
			}
		}()
		next.ServeHTTP(c, r)
	})
}
