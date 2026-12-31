package pypi

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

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
	return copyWith(t, New(), src, ref, dst, project, version, skip...)
}

// copyWith is copyFrom with the closure named by f. A closure that refuses an item copies nothing and answers its refusal, as the
// platform reports the version refused.
func copyWith(t *testing.T, f *Format, src *formattest.Host, ref formats.RepoRef, dst *formattest.Host, project, version string, skip ...string) error {
	t.Helper()
	ctx := context.Background()
	sp, sv, ok := src.VersionRows(project, version)
	if !ok {
		t.Fatalf("the source holds no %s %s", project, version)
	}
	closure, err := f.VersionClosure(ctx, src, ref, formats.CopyVersion{Package: project, Version: version, TargetPackage: project, TargetVersion: version})
	if err != nil {
		return err
	}
	for _, c := range closure {
		if c.Refusal != nil {
			return c.Refusal
		}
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
		ci := formats.CopiedItem{Source: it.Ref, Version: it.Version, SHA256: it.Digests.SHA256, Size: int64(len(b)), Read: c.Read}
		if h, ok := held[c.Target]; ok && slices.Equal(h[:], it.Digests.SHA256) {
			d, _, _ := dst.Items().Stat(ctx, dst.Ref(), formats.Path{Path: c.Target})
			ci.Target, ci.Unchanged = d.Ref, true
		} else {
			ci.Target = dst.PutItem(c.Target, "application/octet-stream", b)
			if ok {
				ci.Replaced = h[:]
			}
		}
		ev.Items = append(ev.Items, ci)
	}
	rq, err := dst.NewRequest(ctx, http.MethodPost, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	return dst.WriteCopy(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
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

// storePage stores the remote's page of six, validated age ago, whose release 1.17.0 is yanked or not, and leaves the wheel's core
// metadata unheld.
func storePage(tw *twin, repoID int64, yanked bool, age time.Duration) {
	pg := index.Page{Name: "six", Files: []index.File{
		{Filename: sixWheel, URL: index.FileURL("six", sixWheel), Yanked: yanked, YankReason: "broken on 3.13"},
		{Filename: sixSdist, URL: index.FileURL("six", sixSdist), Yanked: yanked},
		{Filename: "six-1.16.0.tar.gz", URL: index.FileURL("six", "six-1.16.0.tar.gz"), Yanked: true, YankReason: "another release"},
	}}
	k := fileKey{repo: repoID, filename: pagePath("six").Path}
	tw.mu.Lock()
	tw.pages[k] = pg.Render(index.JSON)
	tw.pageAt[k] = tw.clock.Add(-age)
	tw.unheld[MetadataPath("six", sixWheel)] = true
	tw.mu.Unlock()
}

// remoteSource is a source host holding six 1.17.0, a wheel and an sdist, with its reference as a remote's, and a local target.
func remoteSource(t *testing.T) (src, dst *formattest.Host, ref formats.RepoRef) {
	t.Helper()
	src, dst = copyHosts()
	for _, s := range []func(*formattest.Host) error{wheel("six", "1.17.0"), sdist("six", "1.17.0")} {
		if err := s(src); err != nil {
			t.Fatal(err)
		}
	}
	ref = src.Ref()
	ref.Class = catalog.Remote
	return src, dst, ref
}

// TestR_PYPI_012_ACopyOutOfARemoteTakesTheUpstreamsYankAndCoreMetadata: a release copied out of a remote is yanked as the remote's
// stored page lists it, with the first reason a copied file names; a page past its 600 s is renewed through the remote's upstream first,
// a page within them is read without a request; the core metadata of a wheel the remote has not stored is fetched for the copy and
// announced in the target. A page whose upstream lifted the yank yanks nothing. Where no upstream can be asked, a page within its period
// is copied without the core metadata, and one past it fails the copy, not the release (Q-PYPI-61, Q-PYPI-62, Q-PYPI-7170).
// Milliseconds; the in-memory twin with a fake upstream, files of a few hundred bytes.
func TestR_PYPI_012_ACopyOutOfARemoteTakesTheUpstreamsYankAndCoreMetadata(t *testing.T) {
	renewed := []string{"document simple/six", "artifact " + MetadataPath("six", sixWheel)}
	for _, c := range []struct {
		name               string
		yanked, upstream   bool
		age                time.Duration
		wantYank, wantMeta any
		wantAsked          []string
		wantErr            string
	}{
		{
			name: "a stale page renewed, yanked upstream, core metadata fetched", yanked: true, upstream: true, age: 601 * time.Second,
			wantYank: "broken on 3.13", wantMeta: true, wantAsked: renewed,
		},
		{name: "the yank lifted upstream", upstream: true, age: 601 * time.Second, wantYank: false, wantMeta: true, wantAsked: renewed},
		{
			name: "a page within its period is read without a request", yanked: true, upstream: true, age: 10 * time.Second,
			wantYank: "broken on 3.13", wantMeta: true, wantAsked: renewed[1:],
		},
		{name: "no upstream: a page within its period, no core metadata", yanked: true, age: 10 * time.Second, wantYank: "broken on 3.13", wantMeta: false},
		{name: "no upstream: a page past its period fails the copy", yanked: true, age: 601 * time.Second, wantErr: "no upstream"},
	} {
		t.Run(c.name, func(t *testing.T) {
			src, dst, ref := remoteSource(t)
			tw := twinOf(src)
			storePage(tw, src.Ref().ID, c.yanked, c.age)
			up := &fakeUpstream{tw: tw}
			if c.upstream {
				tw.upstream = up
			}
			err := copyFrom(t, src, ref, dst, "six", "1.17")
			if c.wantErr != "" {
				if err == nil || err.Error() != c.wantErr {
					t.Fatalf("the copy: %v, want %s", err, c.wantErr)
				}
				return
			}
			if err != nil {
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

// TestR_PYPI_012_ACopyOutOfARemoteWhoseUpstreamDoesNotAnswerRefusesAStalePage: an upstream that never answers, the closure's bound set
// to 50 ms. A page stored 601 s ago, past the remote's 600 s, is asked for, not renewed, and the release is refused with
// pypi_page_stale for each of its files, nothing copied; a page of 10 s is read as it stands and the release is copied with its yank,
// the wheel's core metadata, asked for and not answered, not announced (Q-PYPI-64). The refusal is a conflict that says what the copy lacks
// and blames nobody; why the page was not renewed is its cause, unchanged, and nothing more is fetched for the release (Q-PYPI-7170). About
// 150 ms; the in-memory twin, files of a few hundred bytes.
func TestR_PYPI_012_ACopyOutOfARemoteWhoseUpstreamDoesNotAnswerRefusesAStalePage(t *testing.T) {
	f := New()
	f.closureFetch = 50 * time.Millisecond
	t.Run("a page of 601 s refuses", func(t *testing.T) {
		src, dst, ref := remoteSource(t)
		tw := twinOf(src)
		storePage(tw, src.Ref().ID, true, 601*time.Second)
		tw.upstream = &fakeUpstream{tw: tw, silent: true}
		closure, err := f.VersionClosure(context.Background(), src, ref, formats.CopyVersion{Package: "six", Version: "1.17", TargetPackage: "six", TargetVersion: "1.17"})
		if err != nil {
			t.Fatal(err)
		}
		if len(closure) != 2 {
			t.Fatalf("the closure: %+v, want the wheel and the sdist", closure)
		}
		for _, c := range closure {
			if e, ok := errs.As(c.Refusal); !ok || e.Code != errs.CodePyPIPageStale || e.Kind != errs.Conflict ||
				!strings.Contains(e.Detail, "six") || !strings.Contains(e.Detail, "1.17") {
				t.Errorf("%s: refusal %v, want pypi_page_stale naming six 1.17", c.Source, c.Refusal)
			}
		}
		if !slices.Equal(tw.upstream.asked, []string{"document simple/six"}) {
			t.Errorf("the upstream was asked %q, want the page", tw.upstream.asked)
		}
		if err := copyWith(t, f, src, ref, dst, "six", "1.17"); err == nil {
			t.Error("the copy went through")
		}
		if n := len(dst.LiveItems("")); n != 0 {
			t.Errorf("the target holds %d items", n)
		}
	})
	for name, stored := range map[string]bool{"a page that was not renewed": true, "a page the remote does not store": false} {
		t.Run(name, func(t *testing.T) {
			src, _, ref := remoteSource(t)
			tw := twinOf(src)
			storePage(tw, src.Ref().ID, true, 601*time.Second)
			lacks := "stored page of six is past its period"
			if !stored {
				clear(tw.pages)
				lacks = "stores no page of six"
			}
			offline := errors.New("the remote is offline")
			tw.upstream = &fakeUpstream{tw: tw, failed: offline}
			closure, err := f.VersionClosure(t.Context(), src, ref, formats.CopyVersion{Package: "six", Version: "1.17", TargetPackage: "six", TargetVersion: "1.17"})
			if err != nil || len(closure) != 2 {
				t.Fatalf("the closure: %+v, %v", closure, err)
			}
			for _, c := range closure {
				if e, ok := errs.As(c.Refusal); !ok || !strings.Contains(e.Detail, lacks) || strings.Contains(e.Detail, "upstream") || !errors.Is(c.Refusal, offline) {
					t.Errorf("%s: refusal %v, want %q, no upstream blamed, and the cause", c.Source, c.Refusal, lacks)
				}
			}
			if !slices.Equal(tw.upstream.asked, []string{"document simple/six"}) {
				t.Errorf("the upstream was asked %q, want the page alone", tw.upstream.asked)
			}
		})
	}
	t.Run("a copy given up refuses nothing", func(t *testing.T) {
		src, _, ref := remoteSource(t)
		tw := twinOf(src)
		storePage(tw, src.Ref().ID, true, 601*time.Second)
		tw.upstream = &fakeUpstream{tw: tw, silent: true}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Millisecond)
		defer cancel()
		if c, err := f.VersionClosure(ctx, src, ref, formats.CopyVersion{Package: "six", Version: "1.17", TargetPackage: "six", TargetVersion: "1.17"}); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%+v, %v", c, err)
		}
	})
	t.Run("a page of 10 s copies", func(t *testing.T) {
		src, dst, ref := remoteSource(t)
		tw := twinOf(src)
		storePage(tw, src.Ref().ID, true, 10*time.Second)
		tw.upstream = &fakeUpstream{tw: tw, silent: true}
		if err := copyWith(t, f, src, ref, dst, "six", "1.17"); err != nil {
			t.Fatalf("the copy: %v", err)
		}
		page := jsonPage(t, dst, "six")
		if len(page.Files) != 2 || page.Files[0]["yanked"] != "broken on 3.13" || page.Files[0]["core-metadata"] != nil {
			t.Errorf("the target's page: %+v", page.Files)
		}
		if !slices.Equal(tw.upstream.asked, []string{"artifact " + MetadataPath("six", sixWheel)}) {
			t.Errorf("the upstream was asked %q, want the core metadata alone", tw.upstream.asked)
		}
	})
}

// TestR_PYPI_012_AFileTheSourceHoldsNoLiveRowOfIsNotCopied: a distribution file without its row, or with its row in the trash, is refused
// with 409 conflict and no promise of a retry: the upload and the fill write the row with the file, so nothing writes it later.
// Microseconds, the twin, no bytes.
func TestR_PYPI_012_AFileTheSourceHoldsNoLiveRowOfIsNotCopied(t *testing.T) {
	tw := newTwin()
	tw.files[fileKey{1, "demo", "demo-1.2.3-py3-none-any.whl"}] = rows.File{State: rows.StateTrashed}
	for _, file := range []string{"demo-1.2.3.tar.gz", "demo-1.2.3-py3-none-any.whl"} {
		e := formats.CopyEvent{
			Source: formats.RepoRef{ID: 1, Class: formats.Remote}, Package: "demo", Version: "1.2.3", TargetPackage: "demo", TargetVersion: "1.2.3",
			Items: []formats.CopiedItem{{Target: formats.ItemRef{Path: "packages/demo/" + file}}},
		}
		_, err := copiedDists(t.Context(), nil, tw, e)
		want := file + " is not described in the source; it is not copied."
		if x, ok := errs.As(err); !ok || x.Kind != errs.Conflict || x.Detail != want {
			t.Errorf("%s: %v, want 409 %q", file, err, want)
		}
	}
}

// TestR_STOR_019_ACopyKeepsAHeldFilesCompanions: a copy with overwrite that brings other core metadata of a file the
// target holds is refused with pypi_file_exists, also when it brings a further file of the version; the same files again pass
// (Q-STOR-862). Milliseconds; the in-memory twin, files of a few hundred bytes.
func TestR_STOR_019_ACopyKeepsAHeldFilesCompanions(t *testing.T) {
	src, dst := copyHosts()
	for _, h := range []*formattest.Host{src, dst} {
		if err := wheel("six", "1.17.0")(h); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyPyPI(t, src, dst, "six", "1.17"); err != nil {
		t.Fatalf("the same files again: %v", err)
	}
	refused := func(name string) {
		t.Helper()
		dst.PutItem(MetadataPath("six", sixWheel), "application/octet-stream", []byte("other metadata"))
		if e, ok := errs.As(copyPyPI(t, src, dst, "six", "1.17")); !ok || e.Kind != errs.Conflict || e.Code != errs.CodePyPIFileExists {
			t.Errorf("%s: %v, want 409 pypi_file_exists", name, e)
		}
	}
	refused("other core metadata of a held wheel")
	if err := sdist("six", "1.17.0")(src); err != nil {
		t.Fatal(err)
	}
	refused("the same beside a new sdist")
}

// TestR_PYPI_012_ACompanionThatArrivesLaterIsNamed: a copy that brings a core metadata and a provenance for a wheel the target holds
// without them names both at the wheel's row and raises the project's revision once, publishes no file, and changes nothing when it runs
// again; beside a new sdist it names them as well. A row that names another companion keeps it, and the copy is refused (Q-STOR-862).
// Milliseconds; the in-memory twin, files of a few hundred bytes.
func TestR_PYPI_012_ACompanionThatArrivesLaterIsNamed(t *testing.T) {
	provenance := []byte(`{"version":1}`)
	sum := sha256.Sum256(provenance)
	for name, tc := range map[string]struct {
		sdist bool
		named *[32]byte
		code  string
	}{
		"the companions alone":     {},
		"beside a new sdist":       {sdist: true},
		"the row names another":    {named: &[32]byte{1}, code: errs.CodePyPIFileExists},
		"the row names it already": {named: &sum},
	} {
		t.Run(name, func(t *testing.T) {
			src, dst := copyHosts()
			tw := twinOf(dst)
			if err := wheel("six", "1.17.0")(src); err != nil {
				t.Fatal(err)
			}
			if err := copyPyPI(t, src, dst, "six", "1.17", MetadataPath("six", sixWheel)); err != nil {
				t.Fatal(err)
			}
			src.PutItem(ProvenancePath("six", sixWheel), "application/octet-stream", provenance)
			name := func(repoID int64, sum *[32]byte) {
				k := fileKey{repoID, "six", sixWheel}
				f := tw.files[k]
				f.Provenance = sum
				tw.files[k] = f
			}
			name(src.Ref().ID, &sum)
			name(dst.Ref().ID, tc.named)
			published := len(tw.published)
			if tc.sdist {
				if err := sdist("six", "1.17.0")(src); err != nil {
					t.Fatal(err)
				}
				published += 2 // the upload's and the copy's
			}
			before := dst.RevSeq("six")
			err := copyPyPI(t, src, dst, "six", "1.17")
			if tc.code != "" {
				if e, ok := errs.As(err); !ok || e.Code != tc.code || dst.RevSeq("six") != before {
					t.Fatalf("the copy: %v, want %s and the revision %d", err, tc.code, before)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			held, source := tw.files[fileKey{dst.Ref().ID, "six", sixWheel}], tw.files[fileKey{src.Ref().ID, "six", sixWheel}]
			if held.CoreMetadata == nil || *held.CoreMetadata != *source.CoreMetadata || held.Provenance == nil || *held.Provenance != sum {
				t.Errorf("the held wheel's row names %x and %x", held.CoreMetadata, held.Provenance)
			}
			if got := dst.RevSeq("six"); got != before+1 || len(tw.published) != published {
				t.Errorf("the revision went from %d to %d, %d files are published, want %d", before, got, len(tw.published), published)
			}
			if err := copyPyPI(t, src, dst, "six", "1.17"); err != nil || dst.RevSeq("six") != before+1 {
				t.Errorf("the same copy again: %v, the revision %d", err, dst.RevSeq("six"))
			}
		})
	}
}

// TestR_ARCH_019_ACopyTakesTheYankStoredAtItsCommit: a copy out of a remote whose project page was replaced after the closure read it is
// given up, and the one planned again takes the new page's yank. In process, two files of a few hundred bytes, milliseconds.
func TestR_ARCH_019_ACopyTakesTheYankStoredAtItsCommit(t *testing.T) {
	src, dst, ref := remoteSource(t)
	tw := twinOf(src)
	storePage(tw, src.Ref().ID, false, 10*time.Second)
	dst.OnNextWrite(func() { storePage(tw, src.Ref().ID, true, 10*time.Second) })
	if err := copyFrom(t, src, ref, dst, "six", "1.17"); !errs.IsDocumentChanged(err) {
		t.Fatalf("after a replaced page: %v, want the copy given up", err)
	}
	o := hostOptions()
	o.Data, o.RepoKey, o.RepoID, o.FirstID = tw, "pypi-again", 3, 2<<20 // the kit does not take the refused copy's items back
	dst = formattest.NewHost(New(), o)
	if err := copyFrom(t, src, ref, dst, "six", "1.17"); err != nil {
		t.Fatal(err)
	}
	if page := jsonPage(t, dst, "six"); len(page.Files) != 2 || page.Files[0]["yanked"] != "broken on 3.13" {
		t.Errorf("the target's page %+v, want the new page's yank", page.Files)
	}
}
