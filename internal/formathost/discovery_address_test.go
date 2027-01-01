package formathost

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo"
	"github.com/guided-traffic/quader/internal/proxy"
)

// discoveryEngine is a remote whose discovery document was asked at another address of the repository: lacking says that the address it has
// now answered 404 for it, otherwise that address could not be asked. fresh is what an unstored read of the document answers.
type discoveryEngine struct {
	folderEngine
	lacking bool
	fresh   string
}

func (e *discoveryEngine) EnsureCurrent(context.Context, proxy.Request, time.Time) (*proxy.Document, proxy.Currency, error) {
	d := &proxy.Document{
		OfAnotherAddress: true, Stale: true, Outdated: true, Status: proxy.CacheStatus{Stale: true},
		Bytes: func(context.Context) ([]byte, error) { return []byte(`{"dl":"https://former.example.org/dl"}`), nil },
	}
	if e.lacking {
		d.AskedAt = time.Unix(1, 0)
	}
	return d, proxy.Unknown, nil
}

func (e *discoveryEngine) Metadata(ctx context.Context, rq proxy.Request) (*proxy.Document, error) {
	d, _, err := e.EnsureCurrent(ctx, rq, time.Time{})
	return d, err
}

func (e *discoveryEngine) Query(ctx context.Context, rq proxy.QueryRequest) (*proxy.QueryResponse, error) {
	_, err := rq.Build(ctx, proxy.UpstreamBase{URL: &url.URL{Scheme: "https", Host: "index.example.org", Path: "/"}})
	return &proxy.QueryResponse{}, err
}

func (e *discoveryEngine) Peruse(ctx context.Context, rq proxy.Request, _ proxy.Get, resolve proxy.DocumentResolver) (*proxy.GetResult, error) {
	e.requested = append(e.requested, rq.Path)
	return &proxy.GetResult{Status: http.StatusOK, Header: http.Header{}, Body: []byte(e.fresh)}, nil
}

// TestR_REPO_043_TheHostBindsNoDiscoveryDocumentOfAnotherAddress (Q-REPO-206370): a discovery document of another address of the repository
// gives no address to a query, to a pass or to the catalogue. A query and a pass fail as the upstream's failure, with the sentence of a
// missing document where the address the repository has now lacks it; the catalogue reads the document there, unstored. Any other document
// of another address is answered as stored. Unit, milliseconds, documents of a few bytes.
func TestR_REPO_043_TheHostBindsNoDiscoveryDocumentOfAnotherAddress(t *testing.T) {
	if formats.RemoteCapabilities(cargo.ID).Discovery == nil { // the capabilities are read at the registration
		formats.Register(cargo.New())
	}
	disc, _, ok := formats.RemoteCapabilities(cargo.ID).Discovery.DiscoveryDocument()
	if !ok {
		t.Fatal("Cargo names no discovery document")
	}
	const fresh = `{"dl":"https://index.example.org/dl"}`
	failed := func(t *testing.T, what string, err error) {
		t.Helper()
		if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamError {
			t.Errorf("%s: %v, want the upstream's failure", what, err)
		}
	}
	for name, lacking := range map[string]bool{"the address cannot be asked": false, "the address lacks it": true} {
		t.Run(name, func(t *testing.T) {
			eng := &discoveryEngine{lacking: lacking, fresh: fresh}
			h, m := remoteOver(t, cargo.New(), `{"remote":{"url":"https://index.example.org/","mode":"proxy"}}`, eng)
			repo, err := h.o.Repos.ByID(t.Context(), 7)
			if err != nil {
				t.Fatal(err)
			}
			rq := m.request(t.Context(), repo, disc)
			_, err = (&remote{h: h, e: eng}).discovery(t.Context(), rq, formats.RemoteCapabilities(cargo.ID).Discovery, formats.RemoteContext{Repo: &repo})
			failed(t, "a query", err)

			run, err := h.BackgroundUpstream(t.Context(), formats.RepoRef{ID: 7})
			if err != nil {
				t.Fatal(err)
			}
			_, _, err = run.Document(t.Context(), disc.Path, "")
			failed(t, "a pass", err)
			if b, found, err := run.Document(t.Context(), "se/rd/serde", ""); err != nil || !found || len(b) == 0 {
				t.Errorf("another document of a pass: %q, %t, %v; want the stored copy", b, found, err)
			}

			u, err := m.CatalogueUpstream(t.Context(), 7, CatalogueLend{})
			if err != nil {
				t.Fatal(err)
			}
			if b, found, err := u.Document(t.Context(), disc.Path, ""); err != nil || !found || string(b) != fresh {
				t.Errorf("the catalogue's: %q, %t, %v; want the document read from the address the repository has", b, found, err)
			}
			if _, _, err := u.Document(t.Context(), "se/rd/serde", ""); err != nil {
				t.Errorf("another document of the catalogue: %v", err)
			}
			if want := []string{disc.Path}; !slices.Equal(eng.requested, want) {
				t.Errorf("the catalogue read %v from the upstream, want %v", eng.requested, want)
			}
		})
	}
}
