package hex

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

// testKey is the repository key of the twin: one 2048-bit RSA key per test binary, made once.
var testKey = sync.OnceValue(func() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
})

// twinRow is a release the twin holds.
type twinRow struct {
	rows.Release
	at time.Time
}

// twin is the in-memory twin of the data port: the releases by repository, name and version in the order of their publishes, and the
// published events. It knows nothing of the items' state: a row is served until its tarball is removed for good.
type twin struct {
	mu        sync.Mutex
	releases  []twinRow
	published []rows.Published
}

var _ Store = (*twin)(nil)

func newTwin() *twin { return &twin{} }

func (t *twin) find(repoID int64, name, version string) int {
	return slices.IndexFunc(t.releases, func(r twinRow) bool {
		return r.RepoID == repoID && r.Name == name && r.Version == version
	})
}

func (t *twin) Release(_ context.Context, _ formats.Tx, repoID int64, name, version string) (rows.Held, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.find(repoID, name, version)
	if i < 0 {
		return rows.Held{}, false, nil
	}
	r := t.releases[i]
	return rows.Held{Version: r.Version, InnerChecksum: r.InnerChecksum, OuterChecksum: r.OuterChecksum, Stored: true}, true, nil
}

func (t *twin) PutRelease(_ context.Context, _ formats.Tx, r rows.Release) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.find(r.RepoID, r.Name, r.Version); i >= 0 {
		return fmt.Errorf("twin: %s %s is held", r.Name, r.Version)
	}
	t.releases = append(t.releases, twinRow{Release: r, at: time.Now().UTC().Truncate(time.Microsecond)})
	return nil
}

func (t *twin) DropRelease(_ context.Context, _ formats.Tx, repoID int64, name, version string, itemID int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.find(repoID, name, version); i >= 0 && t.releases[i].ItemID == itemID {
		t.releases = slices.Delete(t.releases, i, i+1)
	}
	return nil
}

// sorted are the releases of a repository by name and in Elixir's order.
func (t *twin) sorted(repoID int64) []twinRow {
	var out []twinRow
	for _, r := range t.releases {
		if r.RepoID == repoID {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b twinRow) int {
		if a.Name != b.Name {
			return compareText(a.Name, b.Name)
		}
		return bytes.Compare(a.Precedence, b.Precedence)
	})
	return out
}

func (t *twin) Listed(_ context.Context, repoID int64) ([]rows.Listed, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Listed
	for _, r := range t.sorted(repoID) {
		out = append(out, rows.Listed{Name: r.Name, Version: r.Version, ChangedAt: r.at})
	}
	return out, nil
}

func (t *twin) PackageReleases(_ context.Context, repoID int64, name string) ([]rows.Served, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Served
	for _, r := range t.sorted(repoID) {
		if r.Name == name {
			out = append(out, rows.Served{
				Version: r.Version, InnerChecksum: r.InnerChecksum, OuterChecksum: r.OuterChecksum, Requirements: r.Requirements,
				PublishedAt: r.at, ChangedAt: r.at,
			})
		}
	}
	return out, nil
}

func (t *twin) StoredVersions(_ context.Context, repoID int64, name string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.releases) - 1; i >= 0 && len(out) < limit; i-- {
		if r := t.releases[i]; r.RepoID == repoID && r.Name == name {
			out = append(out, r.Version)
		}
	}
	return out, nil
}

func (t *twin) RecordPublished(_ context.Context, _ formats.Tx, p rows.Published) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.published = append(t.published, p)
	return nil
}

func (t *twin) PublicKey(context.Context, int64) ([]byte, error) {
	der, err := x509.MarshalPKIXPublicKey(&testKey().PublicKey)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), nil
}

func (t *twin) Signer(context.Context, int64) (crypto.Signer, error) { return testKey(), nil }

// proceedResolver lets every first version through the shadowing check.
type proceedResolver struct{ formattest.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// hostOptions is a fresh host over the twin and a resolver that lets every publish through.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: newTwin(), Resolver: proceedResolver{}}
}

// post sends the publish of a tarball under the path's name.
func post(h *formattest.Host, name string, body []byte) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodPost, "api/packages/"+name+"/releases", bytes.NewReader(body), false,
		func(r *http.Request) {
			r.ContentLength = int64(len(body))
			r.Header.Set("Content-Type", "application/octet-stream")
		})
}

// get sends GET of a path of the layout.
func get(h *formattest.Host, p string) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodGet, p, nil, false)
}

// published is a seed step: the publish of a release that must store it.
func published(s hextest.Spec) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		r, err := post(h, s.Name, hextest.Build(s))
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("publish %s %s: %d %s", s.Name, s.Version, r.Code, r.Body.String())
		}
		return err
	}
}

// seedRelease is a seed step: the publish of a release of one module.
func seedRelease(name, version string) func(h *formattest.Host) error {
	return published(hextest.Spec{Name: name, Version: version})
}
