package httpserver

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// jsonOf answers a JSON body of n bytes with the given status.
func jsonOf(n, status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write(jsonBody(n))
	})
}

// jsonBody is a JSON string of n bytes.
func jsonBody(n int) []byte {
	return []byte(`"` + strings.Repeat("a", max(n-2, 0)) + `"`)
}

func serveCompressed(h http.Handler, o CompressOptions, method, acceptEncoding string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/api/v1/x", nil)
	if acceptEncoding != "" {
		r.Header.Set("Accept-Encoding", acceptEncoding)
	}
	rec := httptest.NewRecorder()
	Compress(h, o).ServeHTTP(rec, r)
	return rec
}

// TestR_API_017_AJSONAnswerIsCompressedWhenTheClientAcceptsIt: a JSON answer of at least 1 KiB is gzip-compressed for a client that
// accepts gzip; a smaller one, a client that does not accept it, a HEAD, and every answer that is no JSON, already encoded, a 204 or
// a 304 go out plain. Every JSON answer that could have been compressed, and its HEAD, carries Vary: Accept-Encoding. Unit, microseconds, 2 KiB.
func TestR_API_017_AJSONAnswerIsCompressedWhenTheClientAcceptsIt(t *testing.T) {
	t.Run("R-API-017 a 2 KiB JSON answer is compressed and decompresses to the same bytes", func(t *testing.T) {
		rec := serveCompressed(jsonOf(2048, http.StatusOK), CompressOptions{}, http.MethodGet, "br, gzip;q=0.8")
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Encoding") != "gzip" || rec.Header().Get("Vary") != "Accept-Encoding" {
			t.Fatalf("status %d, Content-Encoding %q, Vary %q", rec.Code, rec.Header().Get("Content-Encoding"), rec.Header().Get("Vary"))
		}
		zr, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(zr)
		if err != nil || !bytes.Equal(got, jsonBody(2048)) {
			t.Fatalf("decompressed %d bytes, err %v", len(got), err)
		}
	})
	t.Run("R-API-017 a problem of 2 KiB is JSON too", func(t *testing.T) {
		h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write(jsonBody(2048))
		})
		if rec := serveCompressed(h, CompressOptions{}, http.MethodPost, "gzip"); rec.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("Content-Encoding %q", rec.Header().Get("Content-Encoding"))
		}
	})
	for _, c := range []struct {
		name, method, accept string
		h                    http.Handler
		vary                 bool
	}{
		{"an answer below 1 KiB", http.MethodGet, "gzip", jsonOf(CompressMinBytes-1, http.StatusOK), true},
		{"a client that does not accept gzip", http.MethodGet, "", jsonOf(2048, http.StatusOK), true},
		{"a client that refuses gzip by quality 0", http.MethodGet, "gzip;q=0, *", jsonOf(2048, http.StatusOK), true},
		{"a HEAD", http.MethodHead, "gzip", jsonOf(2048, http.StatusOK), true},
		{"a 204", http.MethodDelete, "gzip", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNoContent)
		}), false},
		{"a file", http.MethodGet, "gzip", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(jsonBody(2048))
		}), false},
		{"an export of JSON Lines", http.MethodGet, "gzip", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/x-ndjson")
			_, _ = w.Write(jsonBody(2048))
		}), false},
		{"an answer already encoded", http.MethodGet, "gzip", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(jsonBody(2048))
		}), false},
	} {
		t.Run("R-API-017 "+c.name+" goes out plain", func(t *testing.T) {
			rec := serveCompressed(c.h, CompressOptions{}, c.method, c.accept)
			if c.name != "an answer already encoded" && rec.Header().Get("Content-Encoding") != "" {
				t.Fatalf("Content-Encoding %q", rec.Header().Get("Content-Encoding"))
			}
			if got := rec.Header().Get("Vary") == "Accept-Encoding"; got != c.vary {
				t.Fatalf("Vary %q, want it %v", rec.Header().Get("Vary"), c.vary)
			}
			if c.method == http.MethodGet && c.name != "an answer already encoded" && rec.Body.Len() < CompressMinBytes-1 {
				t.Fatalf("body of %d bytes", rec.Body.Len())
			}
		})
	}
}

// TestR_API_017_AnAnswerThatCarriesASecretIsNeverCompressed: the answer of an operation marked as answering a secret goes out plain
// and without Vary, however large; an answer whose bytes hold a secret the replica issued goes out plain although its operation is
// not marked, and the defect is reported. Unit, microseconds, 2 KiB.
func TestR_API_017_AnAnswerThatCarriesASecretIsNeverCompressed(t *testing.T) {
	t.Run("R-API-017 a marked operation", func(t *testing.T) {
		o := CompressOptions{Secret: func(*http.Request) bool { return true }}
		rec := serveCompressed(jsonOf(4096, http.StatusCreated), o, http.MethodPost, "gzip")
		if rec.Header().Get("Content-Encoding") != "" || rec.Header().Get("Vary") != "" || rec.Body.Len() != 4096 {
			t.Fatalf("Content-Encoding %q, Vary %q, %d bytes", rec.Header().Get("Content-Encoding"), rec.Header().Get("Vary"), rec.Body.Len())
		}
	})
	t.Run("R-API-017 an unmarked operation whose answer holds a secret", func(t *testing.T) {
		reported := 0
		o := CompressOptions{
			HoldsSecret: func(b []byte) bool { return bytes.Contains(b, []byte("SECRET")) },
			Undeclared:  func(*http.Request) { reported++ },
		}
		h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(append([]byte(`{"token":"SECRET","pad":`), jsonBody(2048)...))
		})
		rec := serveCompressed(h, o, http.MethodPost, "gzip")
		if rec.Header().Get("Content-Encoding") != "" || !bytes.Contains(rec.Body.Bytes(), []byte("SECRET")) || reported != 1 {
			t.Fatalf("Content-Encoding %q, reported %d", rec.Header().Get("Content-Encoding"), reported)
		}
	})
}

// TestR_API_017_AcceptEncodingDecides: gzip is accepted by name or by *, at any quality above 0; a gzip of quality 0 refuses it
// whatever * says. Unit, microseconds.
func TestR_API_017_AcceptEncodingDecides(t *testing.T) {
	for in, want := range map[string]bool{
		"": false, "gzip": true, "GZIP": true, "x-gzip": true, "br": false, "*": true, "*;q=0": false, "gzip;q=0": false,
		"gzip;q=0, *": false, "br;q=1, gzip;q=0.001": true, "identity": false, "deflate, gzip;q=0.5": true,
	} {
		if got := AcceptsGzip([]string{in}); got != want {
			t.Errorf("AcceptsGzip(%q) = %v, want %v", in, got, want)
		}
	}
}
