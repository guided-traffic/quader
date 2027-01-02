package deb

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// untaken is a remote engine whose every document the object store did not take.
type untaken struct{ *formattest.MemRemote }

func (u untaken) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	d, err := u.MemRemote.Metadata(ctx, rq, p, variant)
	if err == nil {
		d.NotStored = errs.E(errs.InsufficientStorage, errs.CodeQuotaExceeded, "the object store is full")
	}
	return d, err
}

// heldReleases is the data port of a remote with the releases it holds, whatever directory is asked for.
type heldReleases struct {
	restStore
	held []rows.Release
}

func (s heldReleases) Releases(context.Context, int64, []string) ([]rows.Release, error) {
	return s.held, nil
}

// TestR_DEB_020_R_DEB_021_AReleaseTheObjectStoreDidNotTake: with upstream keys an InRelease without a record is refused as not stored, 507,
// and not as a release no key verifies, which one whose record has no verifying key still is, 502. An index no stored release names is 507
// with a release that could not be stored, and 404 with one that is stored. Unit, releases of a few bytes, a millisecond.
func TestR_DEB_020_R_DEB_021_AReleaseTheObjectStoreDidNotTake(t *testing.T) {
	const suite, index = "dists/stable/InRelease", "dists/stable/main/binary-amd64/Packages"
	k := newTestKey(t)
	rel := []byte("Suite: stable\n")
	mem := &formattest.MemRemote{Docs: map[string][]byte{suite: rel}}
	recorded := func(signer string) []rows.Release {
		return []rows.Release{{Dir: "dists/stable", Document: rows.DocInRelease, SHA256: sha256.Sum256(rel), VerifiedBy: signer}}
	}
	for _, c := range []struct {
		name string
		path string
		up   formats.RemoteFetcher
		keys string
		held []rows.Release
		code int
		says string
	}{
		{"an InRelease of which nothing is recorded", suite, untaken{mem}, k.public, nil, http.StatusInsufficientStorage, errs.CodeQuotaExceeded},
		{"an InRelease no key verifies", suite, untaken{mem}, k.public, recorded(""), http.StatusBadGateway, errs.CodeDebUpstreamSignatureInvalid},
		{"an InRelease a key verifies", suite, untaken{mem}, k.public, recorded("AB"), http.StatusOK, ""},
		{"a stored InRelease without a record", suite, mem, k.public, nil, http.StatusBadGateway, errs.CodeDebUpstreamSignatureInvalid},
		{"an InRelease of a remote without keys", suite, untaken{mem}, "", nil, http.StatusOK, ""},
		{"an index of a release that is not stored", index, untaken{mem}, "", nil, http.StatusInsufficientStorage, errs.CodeQuotaExceeded},
		{"an index no stored release names", index, mem, "", nil, http.StatusNotFound, errs.CodeDebNotInRelease},
	} {
		doc := map[string]any{}
		if c.keys != "" {
			doc["deb"] = map[string]any{"upstreamKeys": c.keys}
		}
		h := formattest.NewHost(New(), formattest.HostOptions{
			Class: formats.Remote, Data: heldReleases{held: c.held}, Resolver: noShadow{}, Remote: c.up, RemoteURL: "https://deb.kit.test/", Document: doc,
		})
		r, err := h.Serve(t.Context(), http.MethodGet, c.path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		var p struct {
			Code string `json:"code"`
		}
		if r.Code != http.StatusOK {
			_ = json.Unmarshal(r.Body.Bytes(), &p)
		}
		if r.Code != c.code || p.Code != c.says {
			t.Errorf("%s: %d %s, want %d %s", c.name, r.Code, r.Body, c.code, c.says)
		}
	}
}
