package composer

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// lostArchive is a host whose remote holds the archives without their objects.
type lostArchive struct{ formats.Host }

func (h lostArchive) Remote() formats.RemoteFetcher { return lostArchiveRemote{h.Host.Remote()} }

type lostArchiveRemote struct{ formats.RemoteFetcher }

func (lostArchiveRemote) Cached(context.Context, *formats.Request, formats.Path) (formats.Item, bool, error) {
	return formats.Item{}, false, errs.ContentMissing("", nil)
}

// TestR_REPO_025_ALostArchiveIsFetchedAgain: a remote's stored archive whose object is lost is asked of the engine as one that is not
// stored, its version read from the package's document, the stored one or the upstream's; where no document names it, the answer is the lost
// copy's 503, never a 404, and says so unless the request reads the cache alone. Unit tier, an archive of a few hundred bytes in memory.
func TestR_REPO_025_ALostArchiveIsFetchedAgain(t *testing.T) {
	for _, c := range []struct {
		name                 string
		listed               string
		stored, served, view bool
	}{
		{"the stored document names it", kitKept, true, true, false},
		{"the upstream's document names it", kitKept, false, true, false},
		{"no document names it", kitRefused, true, false, false},
		{"no stored document names it, the cache alone", kitRefused, true, false, true},
	} {
		up := kitRemote(c.listed)
		up.Artifacts[kitDist(kitKept)] = kitArchive(kitKept)
		h := remoteHost(up)
		if c.stored {
			if err := storedDocuments(up)(h); err != nil {
				t.Fatal(err)
			}
		}
		rq, err := h.NewRequest(t.Context(), http.MethodGet, kitDist(kitKept), nil)
		if err != nil {
			t.Fatal(err)
		}
		rq.Host, rq.CacheView = lostArchive{rq.Host}, c.view
		resp := h.ServeRequest(rq, false)
		asked := slices.Contains(up.Asked(), "artifact "+kitDist(kitKept))
		if c.served && (resp.Code != http.StatusOK || !slices.Equal(resp.Body.Bytes(), kitArchive(kitKept)) || !asked) ||
			!c.served && (resp.Code != http.StatusServiceUnavailable || asked || strings.Contains(resp.Body.String(), "no longer lists it") == c.view) {
			t.Errorf("%s: %d %.200s, the archive asked for %t", c.name, resp.Code, resp.Body, asked)
		}
	}
}
