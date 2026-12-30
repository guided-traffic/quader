package conan

import (
	"crypto/sha256"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// copyTo copies what path names of acme-core/1.0.0 into dst, as the platform does it: the closure's bytes at their paths, then the copier.
// It answers the copied paths.
func copyTo(t *testing.T, src, dst *formattest.Host, st *twin, path string) (int, error) {
	t.Helper()
	closure, err := New().VersionClosure(t.Context(), src, src.Ref(), formats.CopyVersion{
		Package: "acme-core", Version: "1.0.0", TargetPackage: "acme-core", TargetVersion: "1.0.0", Path: path, Target: dst.Ref(),
	})
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]rows.File{}
	held, _ := st.HeldRevisions(t.Context(), nil, src.Ref().ID, rows.Reference{Name: "acme-core", Version: "1.0.0"})
	for _, r := range held {
		for _, f := range r.Files {
			files[f.Stored] = f
		}
	}
	there := dst.LiveItems("")
	ev := formats.CopyEvent{
		Source: src.Ref(), Target: dst.Ref(), Package: "acme-core", Version: "1.0.0", TargetPackage: "acme-core", TargetVersion: "1.0.0", Data: st,
	}
	for _, c := range closure {
		f := files[c.Source]
		if c.Document {
			b := st.documents[c.Source]
			f = rows.File{SHA256: sha256.Sum256(b), Size: int64(len(b))}
		}
		it := formats.CopiedItem{Target: formats.ItemRef{Repo: dst.Ref(), Path: c.Target}, SHA256: f.SHA256[:], Size: f.Size, Read: c.Read}
		// An item a refused copy left is not the target's: the platform takes it back with its transaction.
		if id := st.itemAt(dst.Ref().ID, c.Target); id != 0 && there[c.Target] == f.SHA256 {
			it.Unchanged, it.Target.ID = true, id
		} else {
			b, fetched := st.contents[c.Source]
			if c.Document {
				b, fetched = st.documents[c.Source]
			}
			if !fetched {
				body, _ := src.SignatureEventOf(c.Source, formats.OriginUpload)
				if b, err = body.Content.Bytes(1 << 20); err != nil {
					t.Fatal(err)
				}
			}
			it.Target = dst.PutItem(c.Target, "", b)
		}
		ev.Items = append(ev.Items, it)
	}
	caller, err := dst.NewRequest(t.Context(), http.MethodGet, pathPing, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	st.notes = nil
	ev.Note = func(n formats.CopyNote) { st.notes = append(st.notes, n.Code+": "+n.Text) }
	return len(closure), dst.WriteCopy(t.Context(), caller, func(tx formats.Tx, w formats.PackageWriter) error {
		ev.Packages = w
		return noting{New()}.OnItemsCopied(t.Context(), tx, ev)
	})
}

// twoHosts are two local repositories over one data port.
func twoHosts(t *testing.T, steps ...func(h *formattest.Host) error) (src, dst *formattest.Host, st *twin) {
	t.Helper()
	o := hostOptions()
	src, st = newHost(t, o, steps...)
	o.RepoKey, o.RepoID, o.FirstID = "copy-target", 2, 1<<20
	dst, _ = newHost(t, o)
	return src, dst, st
}

func revisionsIn(t *testing.T, st *twin, repoID int64) []rows.HeldRevision {
	t.Helper()
	out, err := st.HeldRevisions(t.Context(), nil, repoID, rows.Reference{Name: "acme-core", Version: "1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestR_CONAN_015_ACopyTakesWhatThePathNames: the version, a recipe revision with its binaries, the recipe alone, every binary, one binary
// and one package revision, a path inside a revision rounded up to it.
func TestR_CONAN_015_ACopyTakesWhatThePathNames(t *testing.T) {
	l := newLifecycle("acme-core/1.0.0")
	h, st := newHost(t, hostOptions(), l.upload(), uploaded(l.old.Just("metadata/logs/build.log", []byte("ok\n"))))
	dir := func(r conantest.Revision) string { return strings.TrimSuffix(r.Stored(""), "/") }
	rrev := strings.TrimSuffix(l.old.Stored(""), "/export/")
	closure := func(repo formats.RepoRef, path string) ([]formats.ClosureItem, error) {
		return New().VersionClosure(t.Context(), h, repo, formats.CopyVersion{Package: "acme-core", Version: "1.0.0", Path: path})
	}
	for _, c := range []struct {
		path string
		want []conantest.Revision
	}{
		{"", []conantest.Revision{l.old, l.linux, l.rebuilt, l.windows, l.newer}},
		{"acme-core/1.0.0/_/_", []conantest.Revision{l.old, l.linux, l.rebuilt, l.windows, l.newer}},
		{rrev, []conantest.Revision{l.old, l.linux, l.rebuilt, l.windows}},
		{dir(l.old), []conantest.Revision{l.old}},
		{l.old.Stored("conanfile.py"), []conantest.Revision{l.old}},
		{dir(l.old) + "/metadata/logs", []conantest.Revision{l.old}},
		{rrev + "/package", []conantest.Revision{l.linux, l.rebuilt, l.windows}},
		{rrev + "/package/" + l.linux.PkgID, []conantest.Revision{l.linux, l.rebuilt}},
		{dir(l.rebuilt), []conantest.Revision{l.rebuilt}},
		{l.rebuilt.Stored("conaninfo.txt"), []conantest.Revision{l.rebuilt}},
	} {
		got, err := closure(h.Ref(), c.path)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]bool{}
		for _, r := range c.want {
			for _, f := range r.Files {
				want[r.Stored(f.Name)] = true
			}
			if r.PkgID == "" && r.RRev == l.old.RRev {
				want[r.Stored("metadata/logs/build.log")] = true
			}
		}
		if len(got) != len(want) {
			t.Errorf("%s: %d files, want %d", c.path, len(got), len(want))
		}
		for _, x := range got {
			if !want[x.Source] || x.Target != x.Source || x.Refusal != nil {
				t.Errorf("%s: takes %+v", c.path, x)
			}
		}
	}
	for _, r := range []conantest.Revision{l.old, l.newer} {
		st.gone(st.itemAt(1, r.Stored("conanmanifest.txt")), true)
	}
	for _, r := range []conantest.Revision{l.linux, l.rebuilt, l.windows} {
		st.gone(st.itemAt(1, r.Stored("conanmanifest.txt")), true)
	}
	if _, err := closure(h.Ref(), ""); errs.KindOf(err) != errs.NotFound {
		t.Errorf("a copy of a version in the trash: %v", err)
	}
}

// TestR_CONAN_015_ACopyIsStoredAsAnUploadIs: a revision with its binaries arrives complete at the target's time in the source's order
// (Q-CONAN-56), is recorded with its source and claims the name once; the same copy again changes nothing; a revision the target holds in
// other bytes is left out, one with the same bytes takes the metadata it lacks (Q-CONAN-55).
func TestR_CONAN_015_ACopyIsStoredAsAnUploadIs(t *testing.T) {
	l := newLifecycle("acme-core/1.0.0")
	src, dst, st := twoHosts(t, l.upload())
	st.published = nil
	if n, err := copyTo(t, src, dst, st, ""); n != 15 || err != nil {
		t.Fatalf("%d files, %v", n, err)
	}
	holds(t, dst, "the copy", l.old, l.linux, l.rebuilt, l.windows, l.newer)
	leads(t, dst, "the copy", &l.newer)
	from, to := revisionsIn(t, st, 1), revisionsIn(t, st, 2)
	if len(to) != 5 || !to[0].RevisedAt.After(from[4].RevisedAt) {
		t.Fatalf("the target holds %d revisions, the first of %v after %v", len(to), to[0].RevisedAt, from[4].RevisedAt)
	}
	for i, want := range []string{l.old.RRev, l.newer.RRev} {
		if to[i].Key.RRev != want || !to[i].Key.IsRecipe() {
			t.Errorf("recipe %d of the target is %+v", i, to[i].Key)
		}
	}
	claims := 0
	for _, p := range st.published {
		if p.CopiedFrom != src.Ref().Name.String() || p.RepoKey != dst.Ref().Name.String() || len(p.Files) != 3 {
			t.Errorf("recorded: %+v", p)
		}
		if p.Claim != "" {
			claims++
		}
	}
	if len(st.published) != 5 || claims != 1 {
		t.Errorf("%d events, %d with the claim", len(st.published), claims)
	}
	if b := read(t, dst, l.old.Dir()+"/search").Body.String(); !strings.Contains(b, l.linux.PkgID) || !strings.Contains(b, "os=Windows") {
		t.Errorf("the binaries of the copy: %s", b)
	}

	if err := uploaded(l.old.Just("metadata/build.log", []byte("ok\n")))(src); err != nil {
		t.Fatal(err)
	}
	if n, err := copyTo(t, src, dst, st, ""); n != 16 || err != nil {
		t.Fatalf("again: %d files, %v", n, err)
	}
	if got := revisionsIn(t, st, 2); len(st.published) != 5 || len(got) != 5 || got[0].RevisedAt != to[0].RevisedAt || len(got[0].Files) != 4 {
		t.Errorf("again: %d events, %+v", len(st.published), got)
	}

	// The binary packed another time: the same revision, another archive (conan_package.tgz is in no manifest).
	st.mu.Lock()
	st.at(keyOf(2, l.windows)).files[0].SHA256[0] ^= 1
	st.mu.Unlock()
	if n, err := copyTo(t, src, dst, st, ""); n != 13 || err != nil {
		t.Errorf("beside a revision of other bytes: %d files, %v", n, err)
	}
}

// TestR_CONAN_015_ACopyIsRefused: a binary into a repository without its recipe revision, and a revision beside an unfinished upload of it.
func TestR_CONAN_015_ACopyIsRefused(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	binary := conantest.Binary(recipe, "Linux", "one")
	src, dst, st := twoHosts(t, uploaded(recipe, binary))
	_, err := copyTo(t, src, dst, st, strings.TrimSuffix(binary.Stored(""), "/"))
	refuses(t, "a binary alone", err, "copy the folder of the recipe revision with its binaries")
	if len(revisionsIn(t, st, 2)) != 0 {
		t.Error("the refused copy left a revision")
	}
	src, dst, st = twoHosts(t, uploaded(recipe, binary))
	if err := uploaded(recipe.Just("conan_export.tgz", []byte("half")))(dst); err != nil {
		t.Fatal(err)
	}
	_, err = copyTo(t, src, dst, st, "")
	refuses(t, "beside an unfinished upload", err, "An unfinished upload")
}

// TestR_CONAN_015_ACopyOutOfARemoteIsWhole: the copy asks for the files a remote holds no file of, takes a revision that has them all at the
// target's time, and refuses one that lacks a file its manifest names, as one with an archive past the bounds of the check (Q-CONAN-57).
// Recipes and binaries below a kilobyte.
func TestR_CONAN_015_ACopyOutOfARemoteIsWhole(t *testing.T) {
	const ref = "acme-core/1.0.0"
	recipe := conantest.Recipe(ref, "one") // conanfile.py and a header among its exported sources
	binary := conantest.Binary(recipe, "Linux", "one")
	hosts := func(steps ...func(h *formattest.Host) error) (src, dst *formattest.Host, st *twin) {
		src, st = remoteHost(t, &formattest.MemRemote{}, steps...)
		o := hostOptions()
		o.Data, o.RepoKey, o.RepoID, o.FirstID = st, "copy-target", 2, 1<<20
		dst, _ = newHost(t, o)
		return src, dst, st
	}
	installed := []func(h *formattest.Host) error{
		fetched(recipe, "conanmanifest.txt", "conanfile.py"), fetched(binary, "conanmanifest.txt", "conaninfo.txt"),
	}
	src, dst, st := hosts(installed...)
	lists := []formats.CopyFetch{{Path: recipe.Dir() + "/files", Listing: true}, {Path: binary.Dir() + "/files", Listing: true}}
	fetches(t, src, "without the upstream's lists", nil,
		lists[0], formats.CopyFetch{Path: recipe.Stored("conan_export.tgz")}, formats.CopyFetch{Path: recipe.Stored("conan_sources.tgz")},
		lists[1], formats.CopyFetch{Path: binary.Stored("conan_package.tgz")})
	_, err := copyTo(t, src, dst, st, "")
	if refuses(t, "a recipe without its sources", err, "without its conan_sources.tgz"); !strings.Contains(err.Error(), errs.CodeConanNotCached) {
		t.Errorf("refused with %v", err)
	}
	if err := fetched(recipe, "conan_sources.tgz")(src); err != nil {
		t.Fatal(err)
	}
	_, err = copyTo(t, src, dst, st, "")
	refuses(t, "a binary without its archive", err, "without its conan_package.tgz")
	if len(revisionsIn(t, st, 2)) != 0 {
		t.Error("the refused copy left a revision")
	}
	if n, err := copyTo(t, src, dst, st, strings.TrimSuffix(recipe.Stored(""), "/")); n != 3 || err != nil {
		t.Errorf("the recipe alone: %d files, %v", n, err)
	}
	if err := fetched(binary, "conan_package.tgz")(src); err != nil {
		t.Fatal(err)
	}
	if n, err := copyTo(t, src, dst, st, ""); n != 6 || err != nil {
		t.Errorf("whole: %d files, %v", n, err)
	}
	holds(t, dst, "the copy", recipe, binary)
	if len(st.notes) != 1 || !strings.HasPrefix(st.notes[0], "conan_metadata_missing: Whether the upstream ") {
		t.Errorf("the upstream's list was never read: %q", st.notes)
	}
	fetches(t, src, "whole without the upstream's lists", nil, lists...)

	src, dst, st = hosts(append(installed, fetched(recipe, "conan_sources.tgz"), fetched(binary, "conan_package.tgz"))...)
	st.unchecked = binary.Stored("conan_package.tgz")
	if _, err = copyTo(t, src, dst, st, ""); err == nil || !strings.Contains(err.Error(), errs.CodeUploadWouldBeRefused) {
		t.Errorf("an archive nothing held to the manifest: %v", err)
	}

	failed := New().CopyFetchFailed(recipe.Stored("conan_sources.tgz"))
	refuses(t, "a fetch that failed", failed, "The remote does not hold "+recipe.Stored("conan_sources.tgz")+" and could not fetch it.")
}

// fetches holds what a copy of what src holds fetches, beside the files at also, to want.
func fetches(t *testing.T, src *formattest.Host, what string, also []string, want ...formats.CopyFetch) {
	t.Helper()
	held := slices.Clone(also)
	for p := range src.LiveItems("") {
		held = append(held, p)
	}
	slices.Sort(held)
	got, err := New().CopyFetches(t.Context(), src, src.Ref(), held)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("%s: the copy fetches\n%+v, want\n%+v (%v)", what, got, want, err)
	}
}

// TestR_CONAN_015_ACopyOutOfARemoteTakesWhatTheUpstreamLists: by the upstream's list of a revision's files a copy asks for the archives
// under the compression the upstream has them in, and for the metadata/ files, those the remote lacks first and at most a hundred of a
// revision; what the remote stores of them is copied with their revision, and the copy says when one the upstream lists is not in it
// (Q-CONAN-10500). Recipes and binaries below a kilobyte.
func TestR_CONAN_015_ACopyOutOfARemoteTakesWhatTheUpstreamLists(t *testing.T) {
	const log, sbom = "metadata/logs/build.log", "metadata/sbom.json"
	recipe := conantest.Recipe("acme-core/1.0.0", "one").Zstd("conan_sources")
	src, st := remoteHost(t, &formattest.MemRemote{}, fetched(recipe, "conanmanifest.txt", "conanfile.py"))
	o := hostOptions()
	o.Data, o.RepoKey, o.RepoID, o.FirstID = st, "copy-target", 2, 1<<20
	dst, _ := newHost(t, o)

	list := formats.CopyFetch{Path: recipe.Dir() + "/files", Listing: true}
	st.documents[list.Path] = conantest.FilesJSON(recipe.With(log, nil).With(sbom, nil).With("cmd.txt", nil))
	optional := func(name string) formats.CopyFetch {
		return formats.CopyFetch{Path: recipe.Stored(name), Optional: true}
	}
	fetches(t, src, "by the upstream's list", nil, list, formats.CopyFetch{Path: recipe.Stored("conan_sources.tzst")}, optional(log), optional(sbom))

	if err := fetched(recipe, "conan_sources.tzst")(src); err != nil {
		t.Fatal(err)
	}
	st.documents[recipe.Stored(log)] = []byte("built once\n")
	fetches(t, src, "with the log stored", []string{recipe.Stored(log)}, list, optional(sbom), optional(log))
	if n, err := copyTo(t, src, dst, st, ""); n != 4 || err != nil {
		t.Fatalf("%d files, %v", n, err)
	}
	holds(t, dst, "the copy", recipe.With(log, []byte("built once\n")))
	if got := revisionsIn(t, st, 2); len(got) != 1 || len(got[0].Files) != 4 {
		t.Errorf("the target holds %+v", got)
	}
	if len(st.notes) != 1 || !strings.HasPrefix(st.notes[0], "conan_metadata_missing: 1 of the files below metadata/ ") {
		t.Errorf("a file the copy lacks: %q", st.notes)
	}
	st.documents[recipe.Stored(sbom)] = []byte("{}\n")
	if n, err := copyTo(t, src, dst, st, ""); n != 5 || err != nil || len(st.notes) != 0 {
		t.Errorf("again, with every file: %d files, %v, %q", n, err, st.notes)
	}

	many := recipe
	for i := range maxCopiedMetadata + 1 {
		many = many.With("metadata/"+strconv.Itoa(i), nil)
	}
	st.documents[list.Path] = conantest.FilesJSON(many)
	if got, err := New().CopyFetches(t.Context(), src, src.Ref(), []string{recipe.Stored("conanmanifest.txt")}); err != nil || len(got) != 3+maxCopiedMetadata {
		t.Errorf("of a hundred and one metadata files the copy names %d paths, %v", len(got), err)
	}
}

// TestR_ARCH_019_ACopyReadsTheListingStoredAtItsCommit: a copy out of a remote whose listing of the files was replaced after the closure
// read it is given up and stores nothing, and the one planned again says what the new listing says. In process, a recipe, milliseconds.
func TestR_ARCH_019_ACopyReadsTheListingStoredAtItsCommit(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	src, st := remoteHost(t, &formattest.MemRemote{}, fetched(recipe, "conanmanifest.txt", "conanfile.py", "conan_sources.tgz"))
	o := hostOptions()
	o.Data, o.RepoKey, o.RepoID, o.FirstID = st, "copy-target", 2, 1<<20
	dst, _ := newHost(t, o)
	list := recipe.Dir() + "/files"
	st.documents[list] = conantest.FilesJSON(recipe)
	dst.OnNextWrite(func() { st.documents[list] = conantest.FilesJSON(recipe.With("metadata/sbom.json", nil)) })
	if _, err := copyTo(t, src, dst, st, ""); !errs.IsDocumentChanged(err) || len(revisionsIn(t, st, 2)) != 0 {
		t.Fatalf("after a replaced listing: %v, %d revisions, want the copy given up", err, len(revisionsIn(t, st, 2)))
	}
	if _, err := copyTo(t, src, dst, st, ""); err != nil || len(st.notes) != 1 || !strings.Contains(st.notes[0], ": 1 of the files below metadata/ ") {
		t.Errorf("planned again: %v, %q, want the note of the file the new listing names", err, st.notes)
	}
}
