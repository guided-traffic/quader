package deb

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// countingRemote is an upstream that has no file at all and counts the documents a handler asks the engine for.
type countingRemote struct {
	*formattest.MemRemote
	mu    sync.Mutex
	asked []string
}

func (c *countingRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	c.mu.Lock()
	c.asked = append(c.asked, p.Path)
	c.mu.Unlock()
	return c.MemRemote.Metadata(ctx, rq, p, variant)
}

func (c *countingRemote) take() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.asked
	c.asked = nil
	return out
}

// TestR_AUTHZ_016_ADocumentTheUpstreamLacksAnswersAsAHiddenOne: a document the remote engine answers with its negative entry (a release,
// an index, a by-hash file) is the problem of a hidden item, code and detail, with its cause for the log. Unit, one read of the kit's
// empty upstream; microseconds.
func TestR_AUTHZ_016_ADocumentTheUpstreamLacksAnswersAsAHiddenOne(t *testing.T) {
	f := New()
	h := formattest.NewHost(f, formattest.HostOptions{
		Class: formats.Remote, Data: noReleases{}, Resolver: noShadow{},
		Remote: &formattest.MemRemote{NegativeMisses: true},
	})
	rq, err := h.NewRequest(t.Context(), http.MethodGet, "dists/stable/InRelease", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = f.metadata(t.Context(), rq, noReleases{}, "dists/stable", "dists/stable/InRelease")
	problem := func(err error) string {
		t.Helper()
		p, _ := errs.ProblemOf(err, "", "")
		b, jerr := json.Marshal(p)
		if jerr != nil {
			t.Fatal(jerr)
		}
		return string(b)
	}
	if got, hidden := problem(err), problem(authz.NotFound()); got != hidden {
		t.Errorf("a document the upstream lacks answers %s, a hidden item %s", got, hidden)
	}
	if e, _ := errs.As(err); e == nil || e.Err == nil {
		t.Errorf("the 404 lost its cause: %v", err)
	}
}

// noReleases is the data port of a remote that has stored no release yet.
type noReleases struct{ restStore }

func (noReleases) Releases(context.Context, int64, []string) ([]rows.Release, error) { return nil, nil }

// TestR_DEB_021_AnIndexPathAsksOnlyTheReleaseDirectoriesTheLayoutAllows: an index path of a directory without a stored release asks
// the upstream for the release documents of the directories an archive's layout can hold one in, never of every directory above the
// path. A suite below dists/ has at most four segments, a flat directory's indexes lie in the directory itself (a pdiff's Index one
// level deeper), so one client request that finds no release costs at most eight upstream requests below dists/ and two in a flat
// repository, however deep the path is (R-DEB-021).
func TestR_DEB_021_AnIndexPathAsksOnlyTheReleaseDirectoriesTheLayoutAllows(t *testing.T) {
	f := New()
	up := &countingRemote{MemRemote: &formattest.MemRemote{}}
	h := formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: noReleases{}, Resolver: noShadow{}, Remote: up})
	deep := strings.Repeat("a/", 64)
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"x1/" + deep + "Packages", []string{"x1/" + deep + "InRelease", "x1/" + deep + "Release"}},
		{"x2/" + deep + "Packages.diff/Index", []string{"x2/" + deep + "InRelease", "x2/" + deep + "Release"}},
		{"Packages.gz", []string{"InRelease", "Release"}},
		{"dists/x3/" + deep + "Packages", []string{
			"dists/x3/InRelease", "dists/x3/Release",
			"dists/x3/a/InRelease", "dists/x3/a/Release",
			"dists/x3/a/a/InRelease", "dists/x3/a/a/Release",
			"dists/x3/a/a/a/InRelease", "dists/x3/a/a/a/Release",
		}},
		{"dists/stable/updates/main/binary-amd64/Packages.xz", []string{
			"dists/stable/InRelease", "dists/stable/Release",
			"dists/stable/updates/InRelease", "dists/stable/updates/Release",
			"dists/stable/updates/main/InRelease", "dists/stable/updates/main/Release",
			"dists/stable/updates/main/binary-amd64/InRelease", "dists/stable/updates/main/binary-amd64/Release",
		}},
	} {
		resp, err := h.Serve(context.Background(), http.MethodGet, tc.path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if resp.Code != http.StatusNotFound || !strings.Contains(resp.Body.String(), "deb_not_in_release") {
			t.Errorf("%s: %d %s", tc.path, resp.Code, resp.Body.String())
		}
		if got := up.take(); strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("%s asked the upstream for %d documents %v, want %v", tc.path, len(got), got, tc.want)
		}
	}
	// The release of a directory deeper than a suite can be is no document of the archive: answered without an upstream request.
	resp, err := h.Serve(context.Background(), http.MethodGet, "dists/x4/"+deep+"InRelease", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Code != http.StatusNotFound {
		t.Errorf("a release deeper than a suite: %d %s", resp.Code, resp.Body.String())
	}
	if got := up.take(); len(got) != 0 {
		t.Errorf("a release deeper than a suite asked the upstream for %v", got)
	}
}
