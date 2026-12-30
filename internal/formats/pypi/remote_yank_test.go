package pypi

import (
	"bytes"
	"context"
	"maps"
	"net/url"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
)

// TestR_PYPI_012_ARemoteMarksTheVersionsItsUpstreamYanked: a remote records its upstream's yank on the versions it holds, so that its
// screens mark them (Q-PYPI-63). A version a file's fill creates takes the yank the stored page lists for that file, with its reason; a
// page's fill yanks a held version whose held file it lists yanked, with the first reason such a file names, and unyanks one whose
// yank the upstream lifted; a file the remote does not hold yanks nothing, a version the remote does not hold gets no row, a page older than the stored one changes nothing, and none of
// it is recorded as an event. Unit, milliseconds; the in-memory twin, files of a few hundred bytes.
func TestR_PYPI_012_ARemoteMarksTheVersionsItsUpstreamYanked(t *testing.T) {
	tw := newTwin()
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Data: tw, RemoteURL: upstreamIndex})
	ctx := context.Background()
	const sdist116, wheel116, sdist115 = "six-1.16.0.tar.gz", "six-1.16.0-py3-none-any.whl", "six-1.15.0.tar.gz"
	page := func(fs ...index.File) []byte {
		for i := range fs {
			fs[i].URL = index.FileURL("six", fs[i].Filename)
		}
		return index.Page{Name: "six", Files: fs}.Render(index.JSON)
	}
	tw.pages[fileKey{repo: h.Ref().ID, filename: pagePath("six").Path}] = page(
		index.File{Filename: sixWheel, Yanked: true, YankReason: "broken on 3.13"},
		index.File{Filename: sdist116},
	)
	if _, err := h.Fill(ctx, formats.Path{Path: FilePath("six", sixWheel)}, "application/zip", wheelOf("six", "1.17.0", "w"), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Fill(ctx, formats.Path{Path: FilePath("six", sdist116)}, "application/gzip", sdistOf("six", "1.16.0", "s"), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Fill(ctx, formats.Path{Path: FilePath("six", wheel116)}, "application/zip", wheelOf("six", "1.16.0", "w"), nil); err != nil {
		t.Fatal(err)
	}
	if got, want := remoteYanks(t, h, tw), map[string]string{"1.17": "broken on 3.13"}; !maps.Equal(got, want) {
		t.Fatalf("after the files' fills: %v, want %v", got, want)
	}

	fill := func(stored time.Time, doc []byte, project string) {
		t.Helper()
		base, err := url.Parse(upstreamIndex)
		if err != nil {
			t.Fatal(err)
		}
		ra := New().Remote()
		p := formats.Path{Path: pagePath(project).Path}
		prep, err := ra.PrepareFill(ctx, formats.RemoteContext{Repo: h.Repo(), Upstream: base}, p, "", bytes.NewReader(doc), int64(len(doc)))
		if err != nil {
			t.Fatal(err)
		}
		err = h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
			_, err := ra.OnFill(ctx, tx, formats.FillEvent{
				Repo: h.Ref(), Path: p, Prepared: prep, StoredAt: stored, FetchedAt: time.Now(), Packages: w, Data: tw,
			})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// The upstream lifts 1.17's yank but for a wheel the remote does not hold, yanks 1.16 with a reason on its second file only, and
	// yanks 1.15, which the remote does not hold.
	fill(time.Time{}, page(
		index.File{Filename: sixWheel},
		index.File{Filename: "six-1.17.0-cp313-cp313-manylinux_2_17_x86_64.whl", Yanked: true, YankReason: "not held"},
		index.File{Filename: sdist116, Yanked: true},
		index.File{Filename: wheel116, Yanked: true, YankReason: "use 1.17"},
		index.File{Filename: sdist115, Yanked: true, YankReason: "old"},
	), "six")
	if got, want := remoteYanks(t, h, tw), map[string]string{"1.16": "use 1.17"}; !maps.Equal(got, want) {
		t.Errorf("after the page's fill: %v, want %v", got, want)
	}
	// A page fetched before the stored one changes no row.
	fill(time.Now().Add(time.Hour), page(index.File{Filename: sixWheel, Yanked: true}, index.File{Filename: sdist116}), "six")
	if got, want := remoteYanks(t, h, tw), map[string]string{"1.16": "use 1.17"}; !maps.Equal(got, want) {
		t.Errorf("after an older page's fill: %v, want %v", got, want)
	}
	// A project the remote holds no file of gets no package row.
	fill(time.Time{}, index.Page{Name: "seven", Files: []index.File{
		{Filename: "seven-1.0.tar.gz", URL: index.FileURL("seven", "seven-1.0.tar.gz"), Yanked: true},
	}}.Render(index.JSON), "seven")
	if _, found, err := h.Packages().Package(ctx, h.Ref(), "seven"); err != nil || found {
		t.Errorf("a page of a project the remote holds nothing of created its package row (%v)", err)
	}
	if len(tw.yankLog) != 0 {
		t.Errorf("an upstream's yank was recorded as an event: %+v", tw.yankLog)
	}
}

// remoteYanks reads the yank of each version of six the host holds, by version.
func remoteYanks(t *testing.T, h *formattest.Host, tw *twin) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := h.Write(context.Background(), nil, func(_ formats.Tx, w formats.PackageWriter) error {
		pkg, _, err := w.EnsureLocked(context.Background(), h.Ref(), "six", "six")
		if err != nil {
			return err
		}
		live, err := w.Versions(context.Background(), pkg)
		if err != nil {
			return err
		}
		tw.mu.Lock()
		defer tw.mu.Unlock()
		for _, v := range live {
			if r, ok := tw.yanks[int64(v.ID)]; ok {
				out[v.Version] = r
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestR_ARCH_019_AFilesYankIsTheOneStoredAtItsCommit: a file whose project page was replaced between its inspection and its commit, as by
// a yank, marks its version as the new page lists it. In process, one wheel, milliseconds.
func TestR_ARCH_019_AFilesYankIsTheOneStoredAtItsCommit(t *testing.T) {
	tw := newTwin()
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Data: tw, RemoteURL: upstreamIndex})
	storePage(tw, h.Ref().ID, false, 0)
	formattest.FillAcrossAReplacement(t, h, formats.Path{Path: FilePath("six", sixWheel)}, "application/zip", wheelOf("six", "1.17.0", "w"), nil,
		func() { storePage(tw, h.Ref().ID, true, 0) })
	if got, want := remoteYanks(t, h, tw), map[string]string{"1.17": "broken on 3.13"}; !maps.Equal(got, want) {
		t.Errorf("the yanks %v, want %v", got, want)
	}
}
