package vsx

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

// lostObject is a host whose stored .vsix is lost: its ranged reads and the cache tier answer so, until a fetch writes the object again
// where restores is set. It counts the fetches.
type lostObject struct {
	formats.Host
	lost, restores bool
	own, answers   int
}

func (h *lostObject) Items() formats.ItemStore      { return lostObjectItems{h.Host.Items(), h} }
func (h *lostObject) Remote() formats.RemoteFetcher { return lostObjectRemote{h.Host.Remote(), h} }

func (h *lostObject) err() error {
	if h.lost {
		return errs.ContentMissing("", nil)
	}
	return nil
}

func (h *lostObject) fetched(n *int) error {
	*n++
	h.lost = h.lost && !h.restores
	return h.err()
}

type lostObjectItems struct {
	formats.ItemStore
	h *lostObject
}

func (s lostObjectItems) OpenRange(ctx context.Context, it formats.Item, off, n int64) (io.ReadCloser, error) {
	if err := s.h.err(); err != nil {
		return nil, err
	}
	return s.ItemStore.OpenRange(ctx, it, off, n)
}

type lostObjectRemote struct {
	formats.RemoteFetcher
	h *lostObject
}

func (r lostObjectRemote) Cached(ctx context.Context, rq *formats.Request, p formats.Path) (formats.Item, bool, error) {
	if err := r.h.err(); err != nil {
		return formats.Item{}, false, err
	}
	return r.RemoteFetcher.Cached(ctx, rq, p)
}

func (r lostObjectRemote) FetchOwn(context.Context, *formats.Request, formats.Path, formats.Digests, int64) ([]byte, error) {
	return nil, r.h.fetched(&r.h.own)
}

func (r lostObjectRemote) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, w http.ResponseWriter) error {
	if err := r.h.fetched(&r.h.answers); err != nil {
		return err
	}
	return r.RemoteFetcher.Artifact(ctx, rq, p, d, w)
}

// TestR_VSX_008_ALostVSIXIsFetchedAgain: a remote's stored .vsix whose object is lost is fetched again once, by a request for one of its
// members and by its own download, and the answer is the file's; where the fetch does not restore it, the answer is the lost copy's 503,
// and so it is, without a fetch, where the upstream no longer lists the version or the request reads the cache alone (R-REPO-025). Unit tier,
// an archive of a few kilobytes in memory.
func TestR_VSX_008_ALostVSIXIsFetchedAgain(t *testing.T) {
	universal := kitSpec(kitKept, "")
	member := "vscode/unpkg/kit/core/" + kitKept + "/extension/package.json"
	pkg, file := string(vsxtest.PackageJSON(universal)), string(vsxtest.VSIX(universal))
	for _, c := range []struct {
		name, path, want string
		restores, view   bool
		listed           string
		own, answers     int
	}{
		{"a member", member, pkg, true, false, kitKept, 1, 0},
		{"a web resource", assetPath(universal, assetWebResources) + "/extension/package.json", pkg, true, false, kitKept, 1, 0},
		{"a member, not restored", member, "", false, false, kitKept, 1, 0},
		{"a member, no longer listed", member, "", true, false, kitRefused, 0, 0},
		{"a member, the cache alone", member, "", true, true, kitKept, 0, 0},
		{"the .vsix", assetPath(universal, assetVSIX), file, true, false, kitKept, 0, 1},
		{"the .vsix, not restored", assetPath(universal, assetVSIX), "", false, false, kitKept, 0, 1},
		{"the .vsix, no longer listed", assetPath(universal, assetVSIX), "", true, false, kitRefused, 0, 0},
		{"the .vsix, the cache alone", assetPath(universal, assetVSIX), "", true, true, kitKept, 0, 0},
	} {
		up := kitRemote(c.listed)
		h := testHost(up)
		if err := storedUpstream(up)(h); err != nil {
			t.Fatal(err)
		}
		if err := filledVSIX(universal)(h); err != nil {
			t.Fatal(err)
		}
		rq, err := h.NewRequest(context.Background(), http.MethodGet, c.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		l := &lostObject{Host: rq.Host, lost: true, restores: c.restores}
		rq.Host, rq.CacheView = l, c.view
		resp := h.ServeRequest(rq, false)
		status := http.StatusOK
		if c.want == "" {
			status = http.StatusServiceUnavailable
		}
		if resp.Code != status || c.want != "" && resp.Body.String() != c.want || l.own != c.own || l.answers != c.answers {
			t.Errorf("%s: %d %.200q after %d own fetches and %d of the client's, want %d, %d and %d", c.name, resp.Code, resp.Body, l.own, l.answers, status, c.own, c.answers)
		}
	}
}
