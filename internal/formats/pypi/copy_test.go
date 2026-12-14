package pypi

import (
	"context"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
)

// copyHosts are a source and a target repository over one twin, as the platform's port serves every repository of the format.
func copyHosts() (src, dst *formattest.Host) {
	o := hostOptions()
	src = formattest.NewHost(New(), o)
	o.RepoKey, o.RepoID, o.FirstID = "pypi-release", 2, 1<<20
	return src, formattest.NewHost(New(), o)
}

// copyPyPI copies project at version of src into dst as the platform does: the format's closure, less the paths of skip, is linked
// into dst on the same bytes (a path dst holds with those bytes is unchanged), then OnItemsCopied runs in dst's transaction.
func copyPyPI(t *testing.T, src, dst *formattest.Host, project, version string, skip ...string) error {
	t.Helper()
	return copyFrom(t, src, src.Ref(), dst, project, version, skip...)
}

// copyFrom is copyPyPI with the source repository named by ref: a source of another class than its host's.
func copyFrom(t *testing.T, src *formattest.Host, ref formats.RepoRef, dst *formattest.Host, project, version string, skip ...string) error {
	t.Helper()
	ctx := context.Background()
	sp, sv, ok := src.VersionRows(project, version)
	if !ok {
		t.Fatalf("the source holds no %s %s", project, version)
	}
	closure, err := New().VersionClosure(ctx, src, ref, formats.CopyVersion{Package: project, Version: version, TargetPackage: project, TargetVersion: version})
	if err != nil {
		return err
	}
	ev := formats.CopyEvent{
		Source: ref, Target: dst.Ref(), Package: project, Version: version, TargetPackage: project, TargetVersion: version,
		SourcePackage: sp, SourceVersion: sv, Actor: "alice", Data: twinOf(dst),
	}
	held := dst.LiveItems("")
	for _, c := range closure {
		if slices.Contains(skip, c.Source) {
			continue
		}
		it, ok, err := src.Items().Stat(ctx, src.Ref(), formats.Path{Path: c.Source})
		if err != nil || !ok {
			t.Fatalf("the closure names %s, which the source does not hold: %v", c.Source, err)
		}
		rc, err := src.Items().Open(ctx, it)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		ci := formats.CopiedItem{Source: it.Ref, Version: it.Version, SHA256: it.Digests.SHA256, Size: int64(len(b))}
		if h, ok := held[c.Target]; ok && slices.Equal(h[:], it.Digests.SHA256) {
			d, _, _ := dst.Items().Stat(ctx, dst.Ref(), formats.Path{Path: c.Target})
			ci.Target, ci.Unchanged = d.Ref, true
		} else {
			ci.Target = dst.PutItem(c.Target, "application/octet-stream", b)
		}
		ev.Items = append(ev.Items, ci)
	}
	rq, err := dst.NewRequest(ctx, http.MethodPost, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	return dst.Write(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		ev.Packages = w
		return New().OnItemsCopied(ctx, tx, ev)
	})
}

// yank yanks a version of h in the twin with a reason.
func yank(t *testing.T, h *formattest.Host, project, version, reason string) {
	t.Helper()
	_, v, ok := h.VersionRows(project, version)
	if !ok {
		t.Fatalf("no version %s %s", project, version)
	}
	if _, err := twinOf(h).SetYank(context.Background(), nil, rows.YankChange{VersionID: int64(v.ID), Yanked: true, Reason: reason}); err != nil {
		t.Fatal(err)
	}
}

// TestR_PYPI_012_ACopiedReleaseKeepsItsFilesCompanionsAndYank: a yanked release of a wheel and an sdist copied into another local
// repository takes the wheel's core metadata along, its page lists both files with the core metadata's digest and the yank's reason,
// and package.published names the source; a release copied into a version the target holds adds the file it lacks and keeps the
// target's yank; a core metadata the source does not hold is not announced; a deleted name with other bytes refuses the copy with
// pypi_file_exists; the descriptor states no rename (Q-PYPI-58, Q-PYPI-59, storage.md R-STOR-019, Q-STOR-771). Milliseconds; the in-memory twin, files of a few
// hundred bytes.
func TestR_PYPI_012_ACopiedReleaseKeepsItsFilesCompanionsAndYank(t *testing.T) {
	src, dst := copyHosts()
	for _, s := range []func(*formattest.Host) error{wheel("six", "1.17.0"), sdist("six", "1.17.0"), wheel("seven", "1.0"), sdist("seven", "1.0")} {
		if err := s(src); err != nil {
			t.Fatal(err)
		}
	}
	yank(t, src, "six", "1.17", "broken on 3.13")
	if err := copyPyPI(t, src, dst, "six", "1.17"); err != nil {
		t.Fatalf("the copy: %v", err)
	}
	page := jsonPage(t, dst, "six")
	if len(page.Files) != 2 || page.Files[0]["filename"] != sixWheel || page.Files[0]["core-metadata"] == nil ||
		page.Files[1]["core-metadata"] != nil || page.Files[1]["yanked"] != "broken on 3.13" {
		t.Errorf("the target's page: %+v", page.Files)
	}
	if r := get(t, dst, "packages/six/"+sixWheel+".metadata", "", ""); r.Code != http.StatusOK {
		t.Errorf("the target's core metadata: %d", r.Code)
	}
	tw := twinOf(dst)
	tw.mu.Lock()
	var pubs []rows.Published
	for _, p := range tw.published {
		if p.RepoKey == "it/pypi-release" {
			pubs = append(pubs, p)
		}
	}
	tw.mu.Unlock()
	if len(pubs) != 2 || pubs[0].CopiedFrom != "it/main" || pubs[0].Claim == "" {
		t.Errorf("package.published of the copy: %+v", pubs)
	}
	if err := copyPyPI(t, src, dst, "six", "1.17"); err != nil {
		t.Errorf("the same copy again: %v", err)
	}

	// The target holds seven 1.0's wheel, unyanked; the source's release is yanked and has an sdist besides.
	if err := wheel("seven", "1.0")(dst); err != nil {
		t.Fatal(err)
	}
	yank(t, src, "seven", "1", "superseded")
	if err := copyPyPI(t, src, dst, "seven", "1"); err != nil {
		t.Fatalf("the copy into a held version: %v", err)
	}
	if page := jsonPage(t, dst, "seven"); len(page.Files) != 2 || page.Files[0]["yanked"] != false {
		t.Errorf("the held version's page: %+v", page.Files)
	}

	// A remote that has not fetched a wheel's core metadata: the target announces none.
	other, plain := copyHosts()
	if err := wheel("six", "1.17.0")(other); err != nil {
		t.Fatal(err)
	}
	if err := copyPyPI(t, other, plain, "six", "1.17", MetadataPath("six", sixWheel)); err != nil {
		t.Fatal(err)
	}
	if page := jsonPage(t, plain, "six"); len(page.Files) != 1 || page.Files[0]["core-metadata"] != nil {
		t.Errorf("a wheel copied without its core metadata: %+v", page.Files)
	}

	gone, tomb := copyHosts()
	if err := uploadFile("six", "1.17.0", sixSdist, sdistOf("six", "1.17.0", "other bytes"))(tomb); err != nil {
		t.Fatal(err)
	}
	if err := tomb.Remove(context.Background(), nil, "delete", FilePath("six", sixSdist)); err != nil {
		t.Fatal(err)
	}
	if err := sdist("six", "1.17.0")(gone); err != nil {
		t.Fatal(err)
	}
	err := copyPyPI(t, gone, tomb, "six", "1.17")
	if e, ok := errs.As(err); !ok || e.Code != errs.CodePyPIFileExists {
		t.Errorf("a deleted name with other bytes: %v, want pypi_file_exists", err)
	}

	if New().Descriptor().CopyRenames {
		t.Error("PyPI states CopyRenames: a release's name and version stand in its files' names and metadata")
	}
}

// TestR_PYPI_012_ACopyOutOfARemoteTakesTheUpstreamsYankAndCoreMetadata: a release copied out of a remote is yanked as the remote's
// stored page lists it, with the first reason a copied file names, after the closure renewed that page through the remote's upstream;
// the core metadata of a wheel the remote has not stored is fetched for the copy and announced in the target. A page whose upstream
// lifted the yank yanks nothing, and a remote whose upstream cannot be asked copies what it holds (Q-PYPI-61, Q-PYPI-62). Milliseconds;
// the in-memory twin with a fake upstream, files of a few hundred bytes.
func TestR_PYPI_012_ACopyOutOfARemoteTakesTheUpstreamsYankAndCoreMetadata(t *testing.T) {
	stored := func(tw *twin, repoID int64, yanked bool) {
		pg := index.Page{Name: "six", Files: []index.File{
			{Filename: sixWheel, URL: index.FileURL("six", sixWheel), Yanked: yanked, YankReason: "broken on 3.13"},
			{Filename: sixSdist, URL: index.FileURL("six", sixSdist), Yanked: yanked},
			{Filename: "six-1.16.0.tar.gz", URL: index.FileURL("six", "six-1.16.0.tar.gz"), Yanked: true, YankReason: "another release"},
		}}
		tw.mu.Lock()
		tw.pages[fileKey{repo: repoID, filename: pagePath("six").Path}] = pg.Render(index.JSON)
		tw.unheld[MetadataPath("six", sixWheel)] = true
		tw.mu.Unlock()
	}
	remote := func(h *formattest.Host) formats.RepoRef {
		ref := h.Ref()
		ref.Class = catalog.Remote
		return ref
	}
	for _, c := range []struct {
		name               string
		yanked, upstream   bool
		wantYank, wantMeta any
		wantAsked          []string
	}{
		{
			name: "yanked upstream, core metadata fetched", yanked: true, upstream: true, wantYank: "broken on 3.13", wantMeta: true,
			wantAsked: []string{"document simple/six", "artifact " + MetadataPath("six", sixWheel)},
		},
		{
			name: "the yank lifted upstream", upstream: true, wantYank: false, wantMeta: true,
			wantAsked: []string{"document simple/six", "artifact " + MetadataPath("six", sixWheel)},
		},
		{name: "no upstream: the stored page, no core metadata", yanked: true, wantYank: "broken on 3.13", wantMeta: false},
	} {
		t.Run(c.name, func(t *testing.T) {
			src, dst := copyHosts()
			for _, s := range []func(*formattest.Host) error{wheel("six", "1.17.0"), sdist("six", "1.17.0")} {
				if err := s(src); err != nil {
					t.Fatal(err)
				}
			}
			tw := twinOf(src)
			stored(tw, src.Ref().ID, c.yanked)
			up := &fakeUpstream{tw: tw}
			if c.upstream {
				tw.upstream = up
			}
			if err := copyFrom(t, src, remote(src), dst, "six", "1.17"); err != nil {
				t.Fatalf("the copy: %v", err)
			}
			page := jsonPage(t, dst, "six")
			if len(page.Files) != 2 || page.Files[0]["filename"] != sixWheel || page.Files[0]["yanked"] != c.wantYank ||
				page.Files[1]["yanked"] != c.wantYank || (page.Files[0]["core-metadata"] != nil) != c.wantMeta {
				t.Errorf("the target's page: %+v", page.Files)
			}
			if !slices.Equal(up.asked, c.wantAsked) {
				t.Errorf("the upstream was asked %q, want %q", up.asked, c.wantAsked)
			}
		})
	}
}
