package docssearch

import (
	"log/slog"
	"net/http"
	"time"
)

// maxLoggedPath bounds the path a log line carries.
const maxLoggedPath = 256

// logged writes one line per request: method, path, status, duration and the bytes of the answer (R-AGENT-022). It keeps no client
// address, no header and no query, so neither the pod's log nor its operator learns who asked what.
func logged(h http.Handler, log *slog.Logger) http.Handler {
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

// recorder notes the status and the bytes a handler writes; Unwrap lets http.ResponseController reach the connection's Flush.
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

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
