package httpserver

import (
	"compress/gzip"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"sync"
)

// CompressMinBytes is the smallest JSON answer [Compress] compresses (api-and-ui.md R-API-017, Q-API-560): below it the gzip
// header, trailer and work cost more than the bytes they save.
const CompressMinBytes = 1024

// CompressOptions configure [Compress].
type CompressOptions struct {
	// Plain reports whether the answer of a request leaves as its handler wrote it, never compressed and without Vary: one that
	// carries a secret (a token's value, a link, a device code), so that its length tells nothing about the secret (the BREACH class
	// of attack), and a file or an export, whatever its media type. Nil marks none.
	Plain func(*http.Request) bool
	// HoldsSecret reports whether bytes of an answer hold a secret the replica issued; such an answer goes out uncompressed
	// whatever its operation declares. Nil finds none.
	HoldsSecret func([]byte) bool
	// SecretLength is the length of the longest secret HoldsSecret finds: a secret cut across writes is found by it. 0 looks at each
	// write alone.
	SecretLength int
	// Undeclared learns every answer HoldsSecret caught on an operation Plain did not mark: a defect of the document. Nil learns
	// nothing.
	Undeclared func(*http.Request)
}

// Compress compresses a JSON answer of at least [CompressMinBytes] with gzip when the request's Accept-Encoding accepts it, and
// sets Vary: Accept-Encoding on every JSON answer it could have compressed (R-API-017). It leaves alone an answer that is no JSON
// (a file, an export, an image), one that is already encoded or ranged, a HEAD, a 204 and a 304, and every answer
// o.Plain marks.
func Compress(next http.Handler, o CompressOptions) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o.Plain != nil && o.Plain(r) {
			next.ServeHTTP(w, r)
			return
		}
		cw := &compressWriter{ResponseWriter: w, r: r, o: o, accepts: AcceptsGzip(r.Header.Values("Accept-Encoding"))}
		// No defer: after a panic the buffered answer is dropped and the chain's recovery answers it (R-ARCH-005).
		next.ServeHTTP(cw, r)
		cw.finish()
	})
}

// AcceptsGzip reports whether the values of an Accept-Encoding header accept gzip (RFC 9110 section 12.5.3): gzip, x-gzip or *
// with a quality above 0, where a gzip of quality 0 refuses it whatever * says.
func AcceptsGzip(values []string) bool {
	star, gz := -1.0, -1.0
	for _, v := range values {
		for part := range strings.SplitSeq(v, ",") {
			coding, params, _ := strings.Cut(strings.TrimSpace(part), ";")
			q := 1.0
			for p := range strings.SplitSeq(params, ";") {
				if k, val, ok := strings.Cut(strings.TrimSpace(p), "="); ok && strings.EqualFold(strings.TrimSpace(k), "q") {
					if f, ok := parseQ(val); ok {
						q = f
					}
				}
			}
			switch strings.ToLower(strings.TrimSpace(coding)) {
			case "gzip", "x-gzip":
				gz = max(gz, q)
			case "*":
				star = max(star, q)
			}
		}
	}
	if gz >= 0 {
		return gz > 0
	}
	return star > 0
}

// compressible reports whether a Content-Type is JSON: application/json or a type with the suffix +json (problem details, merge
// patch, SCIM). JSON Lines and every other type are not.
func compressible(contentType string) bool {
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	return mt == "application/json" || strings.HasSuffix(mt, "+json")
}

var gzipWriters = sync.Pool{New: func() any { return gzip.NewWriter(io.Discard) }}

// compressWriter holds the status line of a compressible answer until CompressMinBytes of its body arrived or the handler
// returned, then sends it plain or gzip-compressed.
type compressWriter struct {
	http.ResponseWriter
	r       *http.Request
	o       CompressOptions
	accepts bool

	status int  // the status the handler wrote, 0 before
	hold   bool // the status line and buf wait for the decision
	buf    []byte
	gz     *gzip.Writer
	tail   []byte // the last SecretLength-1 bytes given to gz: the most of a secret that the next write may end
}

// WriteHeader decides whether the answer can be compressed; only an answer that can and whose client accepts it is held.
func (w *compressWriter) WriteHeader(code int) {
	if code >= 100 && code < 200 && code != http.StatusSwitchingProtocols {
		w.ResponseWriter.WriteHeader(code)
		return
	}
	if w.status != 0 {
		return
	}
	w.status = code
	h := w.Header()
	eligible := code != http.StatusNoContent && code != http.StatusNotModified &&
		h.Get("Content-Encoding") == "" && h.Get("Content-Range") == "" && compressible(h.Get("Content-Type"))
	if eligible {
		h.Add("Vary", "Accept-Encoding") // a HEAD carries the headers of its GET
	}
	if eligible && w.accepts && w.r.Method != http.MethodHead {
		w.hold = true
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *compressWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	switch {
	case w.gz != nil:
		if w.holdsSecret(p) {
			// Compressed bytes are out already: the only answer left that does not compress the secret is a broken one.
			w.undeclared()
			panic(http.ErrAbortHandler)
		}
		w.keepTail(p)
		return w.gz.Write(p)
	case w.hold:
		w.buf = append(w.buf, p...)
		if len(w.buf) >= CompressMinBytes {
			if err := w.start(true); err != nil {
				return 0, err
			}
		}
		return len(p), nil
	}
	return w.ResponseWriter.Write(p)
}

// holdsSecret reports whether a secret lies in p or began in the writes before and ends in it.
func (w *compressWriter) holdsSecret(p []byte) bool {
	if w.o.HoldsSecret == nil {
		return false
	}
	if w.o.HoldsSecret(p) {
		return true
	}
	if len(w.tail) == 0 {
		return false
	}
	return w.o.HoldsSecret(slices.Concat(w.tail, p[:min(len(p), w.o.SecretLength-1)]))
}

// keepTail keeps the end of what gzip got, across writes shorter than a secret too.
func (w *compressWriter) keepTail(p []byte) {
	if w.o.HoldsSecret == nil || w.o.SecretLength < 2 {
		return
	}
	n := w.o.SecretLength - 1
	p = p[max(len(p)-n, 0):]
	drop := max(len(w.tail)+len(p)-n, 0)
	w.tail = append(w.tail[:copy(w.tail, w.tail[drop:])], p...)
}

// start ends the hold: the status line goes out, compressed when compress is set and the held bytes hold no secret, and the held
// bytes after it.
func (w *compressWriter) start(compress bool) error {
	w.hold = false
	if compress && w.holdsSecret(w.buf) {
		w.undeclared()
		compress = false
	}
	buf := w.buf
	w.buf = nil
	if !compress {
		w.ResponseWriter.WriteHeader(w.status)
		_, err := w.ResponseWriter.Write(buf)
		return err
	}
	h := w.Header()
	h.Del("Content-Length")
	h.Set("Content-Encoding", "gzip")
	w.ResponseWriter.WriteHeader(w.status)
	w.gz = gzipWriters.Get().(*gzip.Writer)
	w.gz.Reset(w.ResponseWriter)
	w.keepTail(buf)
	_, err := w.gz.Write(buf)
	return err
}

func (w *compressWriter) undeclared() {
	if w.o.Undeclared != nil {
		w.o.Undeclared(w.r)
	}
}

// finish sends what is held when the handler returned: an answer below CompressMinBytes goes out plain; a compressed one ends its
// stream.
func (w *compressWriter) finish() {
	switch {
	case w.hold:
		_ = w.start(false)
	case w.gz != nil:
		_ = w.gz.Close()
		w.gz.Reset(io.Discard)
		gzipWriters.Put(w.gz)
		w.gz = nil
	}
}

// Flush implements http.Flusher: a handler that flushes wants its bytes on the way, so a held answer is compressed from here on.
func (w *compressWriter) Flush() {
	if w.hold {
		_ = w.start(len(w.buf) > 0)
	}
	if w.gz != nil {
		_ = w.gz.Flush()
	}
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap returns the wrapped writer for http.ResponseController.
func (w *compressWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
