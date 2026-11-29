package docsite

import (
	"bytes"
	"crypto/rand"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/manual"
)

// fileCSP is the policy of every answer that is not a document: a file is never a page, so it may run nothing and be framed by
// nothing, an SVG opened on its own included.
const fileCSP = "default-src 'none'; frame-ancestors 'none'; sandbox"

// ServeHTTP answers GET and HEAD with the site: a document with its nonce and policy, a file of `_/`, the crawlers' files, a
// section's address without its slash redirected, and every other address the 404 page in the layout. It sets no cookie and reads
// nothing of the request but its method, path and the headers of caching and compression.
func (s *Site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	hd := w.Header()
	// The headers of every answer, as an installation sends them for /docs/ (R-API-054), and the framing guard of the Bastion's
	// pages (R-BAS-117) for a browser older than frame-ancestors.
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("X-Frame-Options", "DENY")
	hd.Set("Referrer-Policy", "same-origin")
	hd.Set("Cross-Origin-Opener-Policy", "same-origin")
	hd.Set("Cross-Origin-Resource-Policy", "same-origin")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		hd.Set("Allow", "GET, HEAD")
		hd.Set("Content-Security-Policy", fileCSP)
		hd.Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = io.WriteString(w, "Method Not Allowed\n")
		return
	}
	rest, inside := strings.CutPrefix(r.URL.Path, s.base)
	f := s.files[rest]
	if !inside {
		f = nil
	}
	if f == nil {
		// A section's address without its slash: the redirect names the section of the site, never the request's text.
		if target, ok := s.sections[rest]; inside && ok {
			hd.Set("Content-Security-Policy", fileCSP)
			hd.Set("Location", target)
			w.WriteHeader(http.StatusMovedPermanently)
			return
		}
		f = s.notFound
	}
	s.write(w, r, f)
}

func (s *Site) write(w http.ResponseWriter, r *http.Request, f *file) {
	hd := w.Header()
	hd.Set("Content-Type", f.contentType)
	switch {
	case f.immutable:
		hd.Set("Cache-Control", "public, max-age=31536000, immutable")
	default:
		hd.Set("Cache-Control", "no-cache")
	}
	body, etag := f.body, f.etag
	if f.gz != nil {
		hd.Set("Vary", "Accept-Encoding")
		if acceptsGzip(r.Header.Get("Accept-Encoding")) {
			body, etag = f.gz, strings.TrimSuffix(f.etag, `"`)+`-gz"`
			hd.Set("Content-Encoding", "gzip")
		}
	}
	if f.status == http.StatusOK {
		hd.Set("ETag", etag)
		// A 304 carries no CSP: the browser keeps the stored one, whose nonce is the stored document's.
		if etagMatches(r.Header.Get("If-None-Match"), etag) {
			hd.Del("Content-Type")
			hd.Del("Content-Encoding")
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	if f.document {
		nonce := rand.Text()
		hd.Set("Content-Security-Policy", manual.ContentSecurityPolicy(nonce))
		body = bytes.ReplaceAll(body, []byte(manual.NonceSlot), []byte(nonce))
	} else {
		hd.Set("Content-Security-Policy", fileCSP)
	}
	hd.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(f.status)
	if r.Method != http.MethodHead {
		// #nosec G705 -- the release's own document; nothing of the request is written into it
		_, _ = w.Write(body)
	}
}

// acceptsGzip reports whether an Accept-Encoding header admits gzip.
func acceptsGzip(header string) bool {
	for t := range strings.SplitSeq(header, ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(t), ";")
		if !strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			continue
		}
		q, found := strings.CutPrefix(strings.ReplaceAll(params, " ", ""), "q=")
		if !found {
			return true
		}
		v, err := strconv.ParseFloat(q, 64)
		return err == nil && v > 0
	}
	return false
}

// etagMatches reports whether an If-None-Match header names etag (or is *).
func etagMatches(header, etag string) bool {
	for t := range strings.SplitSeq(header, ",") {
		t = strings.TrimSpace(t)
		if t == "*" || strings.TrimPrefix(t, "W/") == etag {
			return true
		}
	}
	return false
}

// maxLoggedPath bounds the path a log line carries.
const maxLoggedPath = 256

// Logged writes one line per request to log: the method, the path, the status, the duration and the bytes of the body. It keeps
// no client address, no header and no query (R-ARCH-039): the privacy notice of the site's operator can say that the server
// records no reader.
func Logged(h http.Handler, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &recorder{ResponseWriter: w, status: http.StatusOK}
		h.ServeHTTP(rec, r)
		p := r.URL.Path
		if len(p) > maxLoggedPath {
			p = p[:maxLoggedPath]
		}
		log.LogAttrs(r.Context(), slog.LevelInfo, "request",
			slog.String("method", r.Method), slog.String("path", p), slog.Int("status", rec.status),
			slog.Float64("duration_ms", float64(time.Since(start).Microseconds())/1000), slog.Int64("bytes", rec.bytes))
	})
}

// recorder notes the status and the bytes a handler writes.
type recorder struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
}

func (r *recorder) WriteHeader(status int) {
	if !r.wroteHeader {
		r.status, r.wroteHeader = status, true
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(p []byte) (int, error) {
	r.wroteHeader = true
	n, err := r.ResponseWriter.Write(p)
	r.bytes += int64(n)
	return n, err
}
