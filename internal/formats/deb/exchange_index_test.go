package deb

import (
	"context"
	"crypto/sha256"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_DEB_021_TheListedIndexIsReadOutsideTheCacheThroughTheEnginesPassThrough: when the stored index document is another file than the
// stored release lists, the listed file is read through the engine's pass-through (Query), which takes a fetch slot, collapses
// concurrent reads and asks the populate check and the request's mode, never through Exchange, which asks none of them. A read the engine
// may not make (the cache view, only-if-cached, offline, a caller who may not populate) and a body that is not the listed file, by size
// or by hash, answer 502 deb_index_mismatch (R-DEB-021, R-REPO-032, R-AUTHZ-008). Milliseconds, a few bytes.
func TestR_DEB_021_TheListedIndexIsReadOutsideTheCacheThroughTheEnginesPassThrough(t *testing.T) {
	const p = "dists/stable/main/binary-amd64/Packages"
	index := []byte("Package: hello\n")
	listed := rows.ReleaseFile{Path: "main/binary-amd64/Packages", SHA256: sha256.Sum256(index), Size: int64(len(index))}
	for _, tc := range []struct {
		name   string
		answer func() (*formats.QueryResult, error)
		ok     bool
	}{
		{"the listed file", func() (*formats.QueryResult, error) { return &formats.QueryResult{Body: index}, nil }, true},
		{"a read the engine may not make", func() (*formats.QueryResult, error) { return nil, formats.ErrOffline }, false},
		{"an upstream without the file", func() (*formats.QueryResult, error) {
			return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The upstream has no such resource.")
		}, false},
		{"another file", func() (*formats.QueryResult, error) {
			return &formats.QueryResult{Body: []byte("Package: other\n")}, nil
		}, false},
		{"the listed file and more", func() (*formats.QueryResult, error) {
			return &formats.QueryResult{Body: append(append([]byte(nil), index...), 'x')}, nil
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var queries, exchanges int
			m := &formattest.MemRemote{
				Queries: func(_ context.Context, _ *formats.Request, q formats.Query) (*formats.QueryResult, error) {
					queries++
					if q.Path.Path != p || q.TTL != 0 || len(q.Params) != 0 {
						t.Errorf("the query: %+v", q)
					}
					return tc.answer()
				},
				Exchanges: func(context.Context, *formats.Request, formats.Exchange) (*http.Response, error) {
					exchanges++
					return nil, formats.ErrOffline
				},
			}
			f := New()
			h := formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: noReleases{}, Resolver: noShadow{}, Remote: m})
			rq, err := h.NewRequest(context.Background(), http.MethodGet, p, nil)
			if err != nil {
				t.Fatal(err)
			}
			v, body, err := f.exchangeIndex(context.Background(), rq, p, listed)
			switch {
			case queries != 1 || exchanges != 0:
				t.Errorf("%d queries and %d exchanges, want one query and no exchange", queries, exchanges)
			case tc.ok && (err != nil || string(body) != string(index) || v.sum != listed.SHA256):
				t.Errorf("the listed file: %v %q", err, body)
			case !tc.ok && (codeOf(err) != errs.CodeDebIndexMismatch || body != nil):
				t.Errorf("%v, want 502 deb_index_mismatch", err)
			}
		})
	}
	if _, err := (remoteAdapter{}).UpstreamQuery(context.Background(), remoteContext(t, "https://deb.example/debian/", ""), formats.Query{Path: formats.Path{Path: "pool/main/h/hello/hello_1.0_amd64.deb"}}); err == nil {
		t.Error("the pass-through takes a pool file")
	}
	req, err := (remoteAdapter{}).UpstreamQuery(context.Background(), remoteContext(t, "https://deb.example/debian/", ""), formats.Query{Path: formats.Path{Path: p}})
	if err != nil || req.URL.String() != "https://deb.example/debian/"+p {
		t.Errorf("the pass-through of the index: %v %v", req, err)
	}
}
