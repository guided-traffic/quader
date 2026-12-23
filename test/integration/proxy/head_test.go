//go:build integration

package proxy

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/proxy/proxytest"
)

// TestR_REPO_025_AnUpstreamsHeadNeverFailsAFill: what an upstream writes into the head of its answer decides no transaction. An entity
// tag, a media type or an address the database would refuse, or that is longer than anything an upstream needs, is dropped or cut, and
// the document, its alias and the artifact are stored and served; the refresh after a dropped tag asks without a validator, and a 304
// whose tag is dropped keeps the stored one.
func TestR_REPO_025_AnUpstreamsHeadNeverFailsAFill(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	rem := e.remote("head", up)
	r := e.newReplica("a", replicaOpts{})
	long := strings.Repeat("s", 9<<10)

	for name, c := range map[string]struct {
		etag, ctype, target string
		wantTag, wantType   string
		wantURL             string // "" is the whole address
	}{
		"plain":      {etag: `"v1"`, ctype: "application/json; charset=utf-8", wantTag: `"v1"`, wantType: "application/json"},
		"long-tag":   {etag: `"` + strings.Repeat("e", 2<<10) + `"`, ctype: "application/json", wantType: "application/json"},
		"latin-tag":  {etag: "\"caf\xe9\"", ctype: "application/json", wantType: "application/json"},
		"long-type":  {etag: `"v1"`, ctype: "application/" + strings.Repeat("x", 300), wantTag: `"v1"`},
		"long-param": {etag: `"v1"`, ctype: "application/json; note=" + strings.Repeat("x", 300), wantTag: `"v1"`, wantType: "application/json"},
		"latin-type": {etag: `"v1"`, ctype: "application/caf\xe9", wantTag: `"v1"`},
		"redirected": {etag: `"v1"`, ctype: "application/json", target: "/store/" + long, wantTag: `"v1"`, wantType: "application/json", wantURL: up.URL},
		"latin-name": {etag: `"v1"`, ctype: "application/json", target: "/store/x?caf\xe9=1", wantTag: `"v1"`, wantType: "application/json", wantURL: up.URL + "/store/x?[REDACTED]"},
	} {
		t.Run(name, func(t *testing.T) {
			e := e.at(t)
			answer := func(body string) http.HandlerFunc {
				return func(w http.ResponseWriter, q *http.Request) {
					if c.target != "" && !strings.HasPrefix(q.URL.Path, "/store/") {
						w.Header()["Location"] = []string{c.target}
						w.WriteHeader(http.StatusFound)
						return
					}
					w.Header()["Etag"], w.Header()["Content-Type"] = []string{c.etag}, []string{c.ctype}
					_, _ = w.Write([]byte(body))
				}
			}
			doc, file, alias := "pkg/"+name, "pkg/"+name+"/-/f-1.tgz", "pkg/"+name+"-digest"
			body := "alias " + alias + "\n" + name
			up.Set("/"+doc, proxytest.Route{Handler: answer(body)})
			up.Set("/"+file, proxytest.Route{Handler: answer(name)})
			if c.target != "" {
				path, _, _ := strings.Cut(c.target, "?")
				up.Set(path, proxytest.Route{Handler: answer(body)})
			}
			if s := r.metadata(rem, doc); s.status != http.StatusOK || string(s.body) != body {
				t.Fatalf("the document: %d %s", s.status, s.body)
			}
			if s := r.artifact(rem, file); s.status != http.StatusOK {
				t.Fatalf("the artifact: %d %s", s.status, s.body)
			}
			if s := r.artifact(rem, alias); s.status != http.StatusOK || string(s.body) != body {
				t.Fatalf("the alias: %d %s", s.status, s.body)
			}
			for _, path := range []string{doc, file, alias} {
				if got := e.text("SELECT coalesce(upstream_etag, '') FROM remote_cache_entries WHERE path = $1", path); got != c.wantTag {
					t.Errorf("%s keeps the tag %.40q (%d bytes), want %q", path, got, len(got), c.wantTag)
				}
				if got := e.text("SELECT upstream_url FROM remote_cache_entries WHERE path = $1", path); c.wantURL != "" && got != c.wantURL {
					t.Errorf("%s keeps the address %.60q (%d bytes), want %q", path, got, len(got), c.wantURL)
				}
			}
			if got := e.text("SELECT coalesce(media_type, '') FROM remote_cache_entries WHERE path = $1", doc); got != c.wantType {
				t.Errorf("the document keeps the type %.60q, want %q", got, c.wantType)
			}
			if got := e.text("SELECT coalesce(media_type, '') FROM items WHERE path = $1", alias); got != c.wantType {
				t.Errorf("the alias keeps the type %.60q, want %q", got, c.wantType)
			}
			if got := e.text("SELECT coalesce(media_type, '') FROM items WHERE path = $1", file); len(got) > 255 || strings.Contains(got, "\xe9") {
				t.Errorf("the artifact keeps the type %.60q (%d bytes)", got, len(got))
			}

			// The refresh: a kept tag validates the document, a dropped one has it fetched whole.
			e.exec("UPDATE remote_cache_entries SET expires_at = now() - interval '1 second' WHERE path = $1", doc)
			if s := r.metadata(rem, doc); s.status != http.StatusOK || string(s.body) != body {
				t.Fatalf("the refresh: %d %s", s.status, s.body)
			}
			if want := map[bool]int{true: 1, false: 0}[c.wantTag != ""]; up.Conditional("/"+doc) != want {
				t.Errorf("%d conditional requests, want %d", up.Conditional("/"+doc), want)
			}
		})
	}

	t.Run("304", func(t *testing.T) {
		e := e.at(t)
		for _, tag := range []string{`"` + strings.Repeat("e", 2<<10) + `"`, "\"caf\xe9\""} {
			up.Set("/pkg/unchanged", proxytest.Route{Handler: func(w http.ResponseWriter, q *http.Request) {
				if q.Header.Get("If-None-Match") != "" {
					w.Header()["Etag"] = []string{tag}
					w.WriteHeader(http.StatusNotModified)
					return
				}
				w.Header().Set("ETag", `"v1"`)
				_, _ = w.Write([]byte("same"))
			}})
			for range 2 {
				if s := r.metadata(rem, "pkg/unchanged"); s.status != http.StatusOK || string(s.body) != "same" {
					t.Fatalf("%d %s", s.status, s.body)
				}
				e.exec("UPDATE remote_cache_entries SET expires_at = now() - interval '1 second' WHERE path = 'pkg/unchanged'")
			}
			if got := e.text("SELECT coalesce(upstream_etag, '') FROM remote_cache_entries WHERE path = 'pkg/unchanged'"); got != `"v1"` {
				t.Errorf("the entry keeps the tag %.40q (%d bytes)", got, len(got))
			}
		}
		if up.Conditional("/pkg/unchanged") == 0 {
			t.Error("no refresh asked with the validator")
		}
	})
}
