package formats

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/repository"
)

// recordHandler keeps every record it is given.
type recordHandler struct{ got *[]slog.Record }

func (recordHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h recordHandler) Handle(_ context.Context, r slog.Record) error {
	*h.got = append(*h.got, r)
	return nil
}
func (h recordHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h recordHandler) WithGroup(string) slog.Handler      { return h }

// shaped is a format whose error shape is visible in a test.
type shaped struct{ fake }

func (shaped) WriteError(w http.ResponseWriter, _ *http.Request, err error) {
	w.Header().Set("X-Shape", "native")
	status := http.StatusInternalServerError
	if e, ok := errs.As(err); ok {
		status = e.Status()
		for k, v := range e.Headers {
			w.Header().Set(k, v)
		}
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, "native error")
}

func serve(t *testing.T, kind RouteKind, h HandlerFunc, sameOrigin bool) *httptest.ResponseRecorder {
	t.Helper()
	return serveOn(t, EndpointFacts{}, kind, h, sameOrigin)
}

func serveOn(t *testing.T, ep EndpointFacts, kind RouteKind, h HandlerFunc, sameOrigin bool) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	rq := &Request{
		Request:  httptest.NewRequest(http.MethodGet, "/api/probe/key/left-pad/-/left-pad-1.0.0.tgz", nil),
		Repo:     &repository.Repository{Name: qr("key"), Format: "probe"},
		Route:    &Route{Name: "probe.get", Kind: kind, Handler: h},
		Path:     Path{Path: "left-pad/-/left-pad-1.0.0.tgz"},
		Log:      slog.New(slog.DiscardHandler),
		Endpoint: ep,
	}
	ServeRoute(shaped{fake{d: valid("probe")}}, rec, rq, sameOrigin)
	return rec
}

func write(body string) HandlerFunc {
	return func(_ context.Context, _ *Request, w http.ResponseWriter) error {
		_, err := io.WriteString(w, body)
		return err
	}
}

// TestR_ARCH_007_ServeRouteWrapsTheContentRoutes: a route of kind Download, Metadata,
// Computed or Volatile answers with the content headers, whatever the handler does to
// them; a route of another kind is not wrapped (Q-ARCH-258).
func TestR_ARCH_007_ServeRouteWrapsTheContentRoutes(t *testing.T) {
	const csp = "sandbox; default-src 'none'"
	for _, k := range []RouteKind{Download, Metadata, Computed, Volatile} {
		t.Run("R-ARCH-007 a "+k.String()+" route carries the headers", func(t *testing.T) {
			rec := serve(t, k, write("x"), false)
			h := rec.Header()
			if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") != csp || h.Get("Cross-Origin-Resource-Policy") != "same-site" {
				t.Fatalf("headers = %v", h)
			}
			if got := h.Get("Content-Disposition") != ""; got != (k == Download) {
				t.Fatalf("Content-Disposition = %q on a %s route", h.Get("Content-Disposition"), k)
			}
			if k == Download && !strings.Contains(h.Get("Content-Disposition"), "left-pad-1.0.0.tgz") {
				t.Fatalf("the file name is the last segment of the path: %q", h.Get("Content-Disposition"))
			}
		})
	}
	t.Run("R-ARCH-007 a handler that removes the policy before it writes still sends it", func(t *testing.T) {
		rec := serve(t, Download, func(_ context.Context, _ *Request, w http.ResponseWriter) error {
			w.Header().Del("Content-Security-Policy")
			w.Header().Del("X-Content-Type-Options")
			_, err := io.WriteString(w, "x")
			return err
		}, false)
		if rec.Header().Get("Content-Security-Policy") != csp || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("headers = %v", rec.Header())
		}
	})
	t.Run("a request the session cookie authenticated gets the same-origin policy", func(t *testing.T) {
		if got := serve(t, Metadata, write("x"), true).Header().Get("Cross-Origin-Resource-Policy"); got != "same-origin" {
			t.Fatalf("policy = %q", got)
		}
	})
	t.Run("a volatile route that returns package-derived bytes carries the metadata headers and no attachment", func(t *testing.T) {
		rec := serve(t, Volatile, func(_ context.Context, _ *Request, w http.ResponseWriter) error {
			w.Header().Del("Content-Security-Policy")
			w.Header().Set("Content-Type", "application/json")
			_, err := io.WriteString(w, `{"data":[{"title":"<script>x</script>"}]}`)
			return err
		}, false)
		h := rec.Header()
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") != csp || h.Get("Cross-Origin-Resource-Policy") != "same-site" {
			t.Fatalf("headers = %v", h)
		}
		if h.Get("Content-Disposition") != "" {
			t.Fatalf("a search answer is no attachment: %q", h.Get("Content-Disposition"))
		}
		if got := serve(t, Volatile, write("x"), true).Header().Get("Cross-Origin-Resource-Policy"); got != "same-origin" {
			t.Fatalf("the session cookie's policy = %q", got)
		}
	})
	for _, k := range []RouteKind{Upload, Delete, Admin} {
		t.Run("R-ARCH-007 a "+k.String()+" route is not wrapped", func(t *testing.T) {
			if got := serve(t, k, write("x"), false).Header().Get("Content-Security-Policy"); got != "" {
				t.Fatalf("a %s route got the content headers: %q", k, got)
			}
		})
	}
}

// TestR_ARCH_023_ServeRouteRendersErrorsInTheFormatsShape: an error before the status
// line is the format's own shape and no attachment; one after it aborts the
// connection; a panic is a 500 in the format's shape (R-ARCH-028).
func TestR_ARCH_023_ServeRouteRendersErrorsInTheFormatsShape(t *testing.T) {
	t.Run("an error before the status line", func(t *testing.T) {
		rec := serve(t, Download, func(context.Context, *Request, http.ResponseWriter) error {
			return errs.E(errs.NotFound, errs.CodeNotFound, "no")
		}, false)
		if rec.Code != 404 || rec.Header().Get("X-Shape") != "native" {
			t.Fatalf("answer %d %v", rec.Code, rec.Header())
		}
		if rec.Header().Get("Content-Disposition") != "" {
			t.Fatal("an error response is no attachment")
		}
	})
	t.Run("R-ARCH-028 a panic is recovered and answered as 500 in the format's shape", func(t *testing.T) {
		rec := serve(t, Metadata, func(context.Context, *Request, http.ResponseWriter) error { panic("boom") }, false)
		if rec.Code != 500 || rec.Header().Get("X-Shape") != "native" {
			t.Fatalf("answer %d %v", rec.Code, rec.Header())
		}
	})
	t.Run("an error after the status line aborts the connection", func(t *testing.T) {
		defer func() {
			if err, _ := recover().(error); !errors.Is(err, http.ErrAbortHandler) {
				t.Fatalf("recovered %v, want http.ErrAbortHandler", err)
			}
		}()
		serve(t, Download, func(_ context.Context, _ *Request, w http.ResponseWriter) error {
			_, _ = io.WriteString(w, "partial")
			return errors.New("the object store failed")
		}, false)
		t.Fatal("no abort")
	})
	t.Run("R-REPO-026 a client that left after the status line is no failure of the route", func(t *testing.T) {
		for _, c := range []struct {
			name   string
			gone   bool
			err    error
			level  slog.Level
			prefix string
		}{
			{"the client left", true, context.Canceled, slog.LevelInfo, "the client went away"},
			{"a cancel of Quader's own while the client waits", false, context.Canceled, slog.LevelError, "a format route failed"},
			{"another failure", true, errors.New("the object store failed"), slog.LevelError, "a format route failed"},
		} {
			ctx, cancel := context.WithCancel(context.Background())
			if c.gone {
				cancel()
			}
			var logged []slog.Record
			rq := &Request{
				Request: httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/probe/key/left-pad/-/left-pad-1.0.0.tgz", nil),
				Repo:    &repository.Repository{Name: qr("key"), Format: "probe"},
				Route: &Route{Name: "probe.get", Kind: Download, Handler: func(_ context.Context, _ *Request, w http.ResponseWriter) error {
					_, _ = io.WriteString(w, "partial")
					return c.err
				}},
				Path: Path{Path: "left-pad/-/left-pad-1.0.0.tgz"},
				Log:  slog.New(recordHandler{&logged}),
			}
			func() {
				defer func() {
					if err, _ := recover().(error); !errors.Is(err, http.ErrAbortHandler) {
						t.Fatalf("%s: recovered %v, want http.ErrAbortHandler", c.name, err)
					}
				}()
				ServeRoute(shaped{fake{d: valid("probe")}}, httptest.NewRecorder(), rq, false)
			}()
			cancel()
			if len(logged) != 1 || logged[0].Level != c.level || !strings.HasPrefix(logged[0].Message, c.prefix) {
				t.Fatalf("%s: logged %+v, want one %s line %q", c.name, logged, c.level, c.prefix)
			}
		}
	})
	t.Run("a panic after the status line aborts the connection", func(t *testing.T) {
		defer func() {
			if err, _ := recover().(error); !errors.Is(err, http.ErrAbortHandler) {
				t.Fatalf("recovered %v, want http.ErrAbortHandler", err)
			}
		}()
		serve(t, Download, func(_ context.Context, _ *Request, w http.ResponseWriter) error {
			_, _ = io.WriteString(w, "partial")
			panic("boom")
		}, false)
	})
	t.Run("http.ErrAbortHandler passes through", func(t *testing.T) {
		defer func() {
			if err, _ := recover().(error); !errors.Is(err, http.ErrAbortHandler) {
				t.Fatalf("recovered %v", err)
			}
		}()
		serve(t, Download, func(context.Context, *Request, http.ResponseWriter) error { panic(http.ErrAbortHandler) }, false)
	})
}

func TestTemplate(t *testing.T) {
	m := Template("/{package}/-/{file}")
	if p, ok := m("left-pad/-/left-pad-1.0.0.tgz"); !ok || p["package"] != "left-pad" || p["file"] != "left-pad-1.0.0.tgz" {
		t.Fatalf("match = %v %v", p, ok)
	}
	for _, no := range []string{"", "left-pad", "left-pad/x/left-pad-1.0.0.tgz", "left-pad/-/", "left-pad/-/a/b", "/-/a"} {
		if _, ok := m(no); ok {
			t.Errorf("%q matched", no)
		}
	}
	if _, ok := Template("/{package}")("%zz"); ok {
		t.Error("a malformed escape matched")
	}
	t.Run("a template that mixes text and a placeholder is a programming error", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Fatal("no panic")
			}
		}()
		Template("/{name}.json")
	})
}

// TestR_EP_018_NoCacheStatusOnAnEndpointWithRules: on an endpoint with exposure rules no
// answer of a format route carries Cache-Status, set by the handler, by an engine before
// a body or in an error's headers; on any other endpoint it is kept (R-REPO-047, Q-EP-60).
func TestR_EP_018_NoCacheStatusOnAnEndpointWithRules(t *testing.T) {
	const status = "quader; fwd=miss; stored"
	routes := map[string]HandlerFunc{
		"a document": func(_ context.Context, _ *Request, w http.ResponseWriter) error {
			w.Header().Set("Cache-Status", status)
			_, err := io.WriteString(w, "{}")
			return err
		},
		"a 304": func(_ context.Context, _ *Request, w http.ResponseWriter) error {
			w.Header().Set("Cache-Status", status)
			w.WriteHeader(http.StatusNotModified)
			return nil
		},
		"an error": func(context.Context, *Request, http.ResponseWriter) error {
			return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "bad", errs.WithHeader("Cache-Status", status))
		},
	}
	for name, h := range routes {
		for _, k := range []RouteKind{Download, Metadata, Admin} {
			t.Run("R-EP-018 "+name+" of a "+k.String()+" route on an endpoint with rules", func(t *testing.T) {
				if got := serveOn(t, EndpointFacts{Name: "customers", Rules: true}, k, h, false).Header().Get("Cache-Status"); got != "" {
					t.Fatalf("Cache-Status = %q", got)
				}
			})
			t.Run("R-REPO-047 "+name+" of a "+k.String()+" route on an endpoint without rules", func(t *testing.T) {
				if got := serveOn(t, EndpointFacts{Name: "default"}, k, h, false).Header().Get("Cache-Status"); got != status {
					t.Fatalf("Cache-Status = %q", got)
				}
			})
		}
	}
}

// TestR_AUTHZ_016_AMissingItemsNotFoundCarriesTheHeadersOfAHiddenOnes: a remote's 404 for an item its upstream lacks, from the
// upstream's answer or its negative entry, with the Cache-Status in the error's headers or also set by the handler before the error,
// answers header for header and byte for byte what a hidden item's 404 answers, which carries no Cache-Status; the error's Cache-Status
// stays in the log (R-REPO-047, Q-ARCH-1254). Unit, three requests without a body; milliseconds.
func TestR_AUTHZ_016_AMissingItemsNotFoundCarriesTheHeadersOfAHiddenOnes(t *testing.T) {
	answer := func(h HandlerFunc, log *slog.Logger) (http.Header, string) {
		t.Helper()
		rec := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/probe/key/left-pad/-/left-pad-1.0.0.tgz", nil)
		rq := &Request{
			Request:  r.WithContext(observability.ContextWithLogger(r.Context(), log)),
			Repo:     &repository.Repository{Name: qr("key"), Class: repository.Remote, Format: "probe"},
			Route:    &Route{Name: "probe.get", Kind: Download, Handler: h},
			Path:     Path{Path: "left-pad/-/left-pad-1.0.0.tgz"},
			Log:      log,
			Endpoint: EndpointFacts{Name: "default"},
		}
		ServeRoute(fake{d: valid("probe")}, rec, rq, false)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status %d", rec.Code)
		}
		return rec.Header(), rec.Body.String()
	}
	hiddenHeader, hiddenBody := answer(func(context.Context, *Request, http.ResponseWriter) error { return authz.NotFound() },
		slog.New(slog.DiscardHandler))
	for name, h := range map[string]HandlerFunc{
		"the upstream's 404": func(context.Context, *Request, http.ResponseWriter) error {
			return errs.UpstreamMissing(errs.WithHeader("Cache-Status", "quader; fwd=uri-miss; fwd-status=404"))
		},
		"the negative entry, its header also set by the handler": func(_ context.Context, _ *Request, w http.ResponseWriter) error {
			w.Header().Set("Cache-Status", "quader; hit; detail=negative")
			return errs.UpstreamMissing(errs.WithHeader("Cache-Status", "quader; hit; detail=negative"))
		},
	} {
		var logged bytes.Buffer
		header, body := answer(h, slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
		if !maps.EqualFunc(header, hiddenHeader, slices.Equal) || body != hiddenBody {
			t.Errorf("%s answers\n%v %s\nwhere a hidden item answers\n%v %s", name, header, body, hiddenHeader, hiddenBody)
		}
		if !strings.Contains(logged.String(), "cache_status=") {
			t.Errorf("%s: the log lost the Cache-Status: %s", name, logged.String())
		}
	}
}
