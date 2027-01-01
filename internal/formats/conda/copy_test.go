package conda

import (
	"context"
	"crypto/sha256"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// copyHosts are two channels of an installation on one twin of the data port: src holds what the specs upload, dst nothing.
func copyHosts(t *testing.T, specs ...condatest.Spec) (src, dst *formattest.Host, f *Format, tw *twin) {
	t.Helper()
	f, tw = New(), newTwin()
	f.now = tw.clock
	src = formattest.NewHost(f, formattest.HostOptions{Data: tw, Resolver: proceedResolver{}, Class: formats.Local})
	dst = formattest.NewHost(f, formattest.HostOptions{
		Data: tw, Resolver: proceedResolver{}, Class: formats.Local, RepoKey: "conda-release", RepoID: 2, FirstID: 1 << 20,
	})
	for _, s := range specs {
		if err := uploaded(s)(src); err != nil {
			t.Fatal(err)
		}
	}
	return src, dst, f, tw
}

// copyVersion copies a version of acme-lib from src into dst as the platform does: its files linked (copyEvent), then the target's copier
// in dst's transaction. change alters what the copier is given.
func copyVersion(ctx context.Context, t *testing.T, src, dst *formattest.Host, tw *twin, version string, change ...func(*formats.CopyEvent)) error {
	t.Helper()
	ev := copyEvent(ctx, t, src, dst, tw, version)
	for _, c := range change {
		c(&ev)
	}
	return dst.WriteCopy(ctx, copyRequest(ctx, t, dst), func(tx formats.Tx, w formats.PackageWriter) error {
		ev.Packages = w
		return copierOf(t, src).OnItemsCopied(ctx, tx, ev)
	})
}

func copierOf(t *testing.T, h *formattest.Host) formats.ItemsCopier {
	t.Helper()
	copier := formats.CapabilitiesOf(h.Format()).ItemsCopier
	if copier == nil {
		t.Fatalf("a Conda repository takes no copy: %s", h.Format().Descriptor().NoCopy)
	}
	return copier
}

// copyRequest is the request a copy into dst is bound to.
func copyRequest(ctx context.Context, t *testing.T, dst *formattest.Host) *formats.Request {
	t.Helper()
	rq, err := dst.NewRequest(ctx, http.MethodPut, noarch+"/acme-lib-1.0-h0_0.conda", nil)
	if err != nil {
		t.Fatal(err)
	}
	return rq
}

// copyVersions copies versions of acme-lib from src into dst as one act of the platform: in one transaction, each in a savepoint, and calls
// after with the transaction once the last one ran. It returns what each version was refused with, and how the transaction ended.
func copyVersions(ctx context.Context, t *testing.T, src, dst *formattest.Host, tw *twin, versions []string, after func(tx formats.Tx) error) ([]error, error) {
	t.Helper()
	var evs []formats.CopyEvent
	for _, v := range versions {
		evs = append(evs, copyEvent(ctx, t, src, dst, tw, v))
	}
	var refused []error
	err := dst.WriteCopy(ctx, copyRequest(ctx, t, dst), func(tx formats.Tx, w formats.PackageWriter) error {
		for _, ev := range evs {
			ev.Packages = w
			refused = append(refused, dst.Savepoint(tx, func() error { return copierOf(t, src).OnItemsCopied(ctx, tx, ev) }))
		}
		if after != nil {
			return after(tx)
		}
		return nil
	})
	return refused, err
}

// copyEvent links the files of a version of acme-lib from src into dst on the same bytes, one dst holds with them already unchanged, and is what dst's copier is given of them, without the writer.
func copyEvent(ctx context.Context, t *testing.T, src, dst *formattest.Host, tw *twin, version string) formats.CopyEvent {
	t.Helper()
	sp, sv, ok := src.VersionRows("acme-lib", version)
	if !ok {
		t.Fatalf("the source holds no version %s", version)
	}
	ev := formats.CopyEvent{
		Source: src.Ref(), Target: dst.Ref(), Package: "acme-lib", Version: version, TargetPackage: "acme-lib", TargetVersion: version,
		SourceVersion: sv, SourcePackage: sp, Data: tw,
	}
	held := dst.LiveItems("")
	paths := src.LiveVersionFiles(sv.ID)
	slices.Sort(paths)
	for _, p := range paths {
		it, _, err := src.Items().Stat(ctx, src.Ref(), formats.Path{Path: p})
		if err != nil {
			t.Fatal(err)
		}
		r, err := get(src, p)
		must(t, r, err, http.StatusOK)
		sum := sha256.Sum256(r.Body.Bytes())
		ci := formats.CopiedItem{Source: it.Ref, Version: sv.ID, SHA256: sum[:], Size: int64(r.Body.Len())}
		if have, ok := held[p]; ok && have == sum {
			cur, _, _ := dst.Items().Stat(ctx, dst.Ref(), formats.Path{Path: p})
			ci.Target, ci.Unchanged = cur.Ref, true
		} else {
			ci.Target = dst.PutItem(p, MediaType, r.Body.Bytes())
		}
		ev.Items = append(ev.Items, ci)
	}
	return ev
}

// lib is a build of acme-lib; each has its own facts.
func lib(version, build, subdir string) condatest.Spec {
	return condatest.Spec{Name: "acme-lib", Version: version, Build: build, Subdir: subdir, About: `{"summary":"` + build + ` of ` + subdir + `"}`}
}

func pathOf(s condatest.Spec) string { return s.Subdir + "/" + condatest.FileName(s) }

// TestR_CONDA_001_ACopyIsListedAsItsUploadWouldBe: a version of two subdirs copied into an empty channel is listed there at once, by the
// same shards as the source's; the target's version leads with the copy of the source's lead and tells what the source's newest file
// tells; one package.published per file names the source, the name's claim once; the copy raises the target's index revision once. The
// same copy again changes nothing, and a copy after a further build adds that build alone. Unit tier, the twin, three packages of under
// a kilobyte, milliseconds.
func TestR_CONDA_001_ACopyIsListedAsItsUploadWouldBe(t *testing.T) {
	linux, arm := lib("1.0", "h1_0", "linux-64"), lib("1.0", "h1_0", "osx-arm64")
	src, dst, _, tw := copyHosts(t, linux, arm, lib("2.0", "h0_0", "linux-64"))
	if err := copyVersion(t.Context(), t, src, dst, tw, "1.0"); err != nil {
		t.Fatal(err)
	}
	if got, want := shardIndex(t, dst, "osx-arm64").Shards, shardIndex(t, src, "osx-arm64").Shards; len(got) != 1 || got["acme-lib"] != want["acme-lib"] {
		t.Errorf("the target's shards of osx-arm64 are %x, the source's %x", got, want)
	}
	if recs, _ := tw.NameRecords(t.Context(), nil, 2, "linux-64", "acme-lib"); len(recs) != 1 || recs[0].File != condatest.FileName(linux) {
		t.Errorf("the target lists %+v in linux-64, want the copied build alone", recs)
	}
	sv := versionNamed(src, "1.0")
	if v := dst.StoredVersions(); len(v) != 1 || v[0].Version != "1.0" || v[0].LeadPath != pathOf(linux) || string(v[0].Attributes) != string(sv.Attributes) {
		t.Errorf("the target's versions are %+v, want the source's %+v", v, sv)
	}
	published := func() (out []rows.Published) {
		for _, p := range tw.published {
			if p.CopiedFrom != "" {
				out = append(out, p)
			}
		}
		return out
	}
	pubs := published()
	if len(pubs) != 2 || pubs[0].Claim == "" || pubs[1].Claim != "" {
		t.Fatalf("the copy published %+v, want its two files with one claim", pubs)
	}
	for _, p := range pubs {
		if p.CopiedFrom != src.Ref().Name.String() || p.RepoKey != dst.Ref().Name.String() || p.Name != "acme-lib" || p.Version != "1.0" || p.Size == 0 {
			t.Errorf("package.published of the copy is %+v", p)
		}
	}

	if err := copyVersion(t.Context(), t, src, dst, tw, "1.0"); err != nil {
		t.Fatal(err)
	}
	if rev := tw.revs[2].Revision; rev != 1 || len(published()) != 2 {
		t.Errorf("the same copy again: revision %d and %d events, want 1 and 2", rev, len(published()))
	}
	if err := uploaded(lib("1.0", "h2_0", "linux-64"))(src); err != nil {
		t.Fatal(err)
	}
	if err := copyVersion(t.Context(), t, src, dst, tw, "1.0"); err != nil {
		t.Fatal(err)
	}
	if got := len(published()); got != 3 || len(dst.StoredVersions()) != 1 || dst.StoredVersions()[0].LeadPath != pathOf(linux) {
		t.Errorf("after a further build: %d events, versions %+v", got, dst.StoredVersions())
	}
}

// TestR_CONDA_001_ACopyTakesTheFilesOfItsVersionAlone: a file whose path in the target names another package, another version or no
// package file is 409 conflict, and the target keeps no record and no version of the unit. Unit tier, the twin, two packages, milliseconds.
func TestR_CONDA_001_ACopyTakesTheFilesOfItsVersionAlone(t *testing.T) {
	for _, path := range []string{
		"linux-64/acme-other-1.0-h1_0.conda", "linux-64/acme-lib-2.0-h1_0.conda", "linux-64/" + FileRepodata, "acme-lib-1.0-h1_0.conda",
	} {
		t.Run(path, func(t *testing.T) {
			src, dst, _, tw := copyHosts(t, lib("1.0", "h1_0", "linux-64"), lib("1.0", "h1_0", "osx-arm64"))
			err := copyVersion(t.Context(), t, src, dst, tw, "1.0", func(e *formats.CopyEvent) { e.Items[0].Target.Path = path })
			if e, ok := errs.As(err); !ok || e.Kind != errs.Conflict || e.Code != errs.CodeConflict || !strings.Contains(e.Detail, path+" is none of them") {
				t.Fatalf("the copy answers %v, want 409 conflict that names the path", err)
			}
			if n := recordsOf(tw, 2); n != 0 || len(dst.StoredVersions()) != 0 {
				t.Errorf("the refused copy left %d records and the versions %+v", n, dst.StoredVersions())
			}
		})
	}
}

// TestR_CONDA_001_ACopyTellsOnlyOfTheFilesItBrought: a copier given one of a version's two files, the other the newest with facts of its
// own, declares in the target what the file it was given tells. Unit tier, the twin, two packages, milliseconds.
func TestR_CONDA_001_ACopyTellsOnlyOfTheFilesItBrought(t *testing.T) {
	given, left := lib("1.0", "h1_0", "linux-64"), lib("1.0", "h1_0", "osx-arm64")
	src, dst, _, tw := copyHosts(t, given, left)
	if a := string(versionNamed(src, "1.0").Attributes); !strings.Contains(a, "h1_0 of osx-arm64") {
		t.Fatalf("the source's version tells %s, want its newest file's summary", a)
	}
	err := copyVersion(t.Context(), t, src, dst, tw, "1.0", func(e *formats.CopyEvent) {
		e.Items = slices.DeleteFunc(e.Items, func(it formats.CopiedItem) bool { return it.Target.Path == pathOf(left) })
	})
	if err != nil {
		t.Fatal(err)
	}
	if a := string(versionNamed(dst, "1.0").Attributes); !strings.Contains(a, "h1_0 of linux-64") || strings.Contains(a, "osx-arm64") {
		t.Errorf("the target's version tells %s, want the copied file's summary alone", a)
	}
}

// recordsOf counts a repository's records.
func recordsOf(tw *twin, repo int64) (n int) {
	for _, r := range tw.records {
		if r.RepoID == repo {
			n++
		}
	}
	return n
}

// versionNamed is the live version of a host.
func versionNamed(h *formattest.Host, version string) formattest.StoredVersion {
	for _, v := range h.StoredVersions() {
		if v.Version == version {
			return v
		}
	}
	return formattest.StoredVersion{}
}

// TestR_CONDA_009_ACopyIsRefusedWhereAnUploadIs: a copy onto a file the target holds with other bytes or has in the trash is 409
// conda_file_exists, one into a full name 409 conda_name_full, one of a file the source keeps no live record of 409 conflict, one of a
// file whose record an upload is refused for, for a member's content or for its depth, 422 upload_would_be_refused with the file and the
// upload's sentence, and one on a replica without room for the name's records 503 server_busy; each leaves the target without a record, a version, an event or a new shard of
// the unit. Unit tier, the twin, packages of under a kilobyte, milliseconds.
func TestR_CONDA_009_ACopyIsRefusedWhereAnUploadIs(t *testing.T) {
	one, two := lib("1.0", "h1_0", "linux-64"), lib("1.0", "h2_0", "linux-64")
	other := two
	other.Data = "other bytes\n"
	for _, c := range []struct {
		name, code string
		prepare    func(t *testing.T, dst *formattest.Host, f *Format, tw *twin) context.Context
		why        string
	}{
		{"other bytes at the path of the second file", errs.CodeCondaFileExists, func(t *testing.T, dst *formattest.Host, _ *Format, _ *twin) context.Context {
			if err := uploaded(other)(dst); err != nil {
				t.Fatal(err)
			}
			return t.Context()
		}, ""},
		{"the second file in the trash", errs.CodeCondaFileExists, func(t *testing.T, dst *formattest.Host, _ *Format, _ *twin) context.Context {
			if err := uploaded(two)(dst); err != nil {
				t.Fatal(err)
			}
			rq, err := dst.NewRequest(t.Context(), http.MethodGet, pathOf(two), nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := dst.Remove(t.Context(), rq, "trash", pathOf(two)); err != nil {
				t.Fatal(err)
			}
			return t.Context()
		}, ""},
		{"a full name", errs.CodeCondaNameFull, func(t *testing.T, _ *formattest.Host, f *Format, _ *twin) context.Context {
			f.bounds.Shard = untrusted.Limits{DocumentBytes: 450} // one build fits, two do not
			return t.Context()
		}, ""},
		{"a file without a live record in the source", errs.CodeConflict, func(t *testing.T, _ *formattest.Host, _ *Format, tw *twin) context.Context {
			for id, r := range tw.records {
				if r.RepoID == 1 && r.File == condatest.FileName(two) {
					_, _, _ = tw.TrashRecord(t.Context(), nil, 1, id)
				}
			}
			return t.Context()
		}, ""},
		{"a record an upload is refused for", errs.CodeUploadWouldBeRefused, func(t *testing.T, _ *formattest.Host, _ *Format, tw *twin) context.Context {
			for id, r := range tw.records {
				if r.RepoID == 1 && r.File == condatest.FileName(two) {
					r.JSON = append([]byte(`{"noarch":"Python",`), r.JSON[1:]...)
					tw.records[id] = r
				}
			}
			return t.Context()
		}, `the noarch of info/index.json is "Python", not "python".`},
		{"a record nested deeper than an upload's", errs.CodeUploadWouldBeRefused, func(t *testing.T, _ *formattest.Host, _ *Format, tw *twin) context.Context {
			for id, r := range tw.records {
				if r.RepoID == 1 && r.File == condatest.FileName(two) {
					r.JSON = append([]byte(`{"acme":`+strings.Repeat("[", 62)+"1"+strings.Repeat("]", 62)+","), r.JSON[1:]...)
					tw.records[id] = r
				}
			}
			return t.Context()
		}, "its record, info/index.json with info/run_exports.json as a member, is nested deeper than 62 levels."},
		{"no room for the name's records", errs.CodeServerBusy, func(t *testing.T, _ *formattest.Host, _ *Format, tw *twin) context.Context {
			files, size, err := tw.NameSize(t.Context(), nil, 1, "linux-64", "acme-lib")
			if err != nil {
				t.Fatal(err)
			}
			return workmem.With(t.Context(), &chargeLog{refuse: shardCharge(files, size)})
		}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			src, dst, f, tw := copyHosts(t, one, two)
			ctx := c.prepare(t, dst, f, tw)
			had, versions, events := recordsOf(tw, 2), len(dst.StoredVersions()), len(tw.published)
			err := copyVersion(ctx, t, src, dst, tw, "1.0")
			if e, ok := errs.As(err); !ok || e.Code != c.code {
				t.Fatalf("the copy answers %v, want %s", err, c.code)
			}
			if e, _ := errs.As(err); c.why != "" && e.Detail != "An upload of "+pathOf(two)+" would be refused: The file is not a conda package Quader reads: "+c.why {
				t.Errorf("the refusal says %q, want the file and the upload's sentence", e.Detail)
			}
			if recordsOf(tw, 2) != had || len(dst.StoredVersions()) != versions || len(tw.published) != events {
				t.Errorf("the refused copy left %d records, %d versions, %d events; before it %d, %d, %d", recordsOf(tw, 2), len(dst.StoredVersions()),
					len(tw.published), had, versions, events)
			}
		})
	}
}

// TestR_CONDA_005_ACopyReadsItsRecordsTogether: a version of three files is copied with one read of their records for the upload's check,
// beside the one question per file whether the target has it. Unit tier, the twin, three packages of under a kilobyte, milliseconds.
func TestR_CONDA_005_ACopyReadsItsRecordsTogether(t *testing.T) {
	src, dst, _, tw := copyHosts(t, lib("1.0", "h1_0", "linux-64"), lib("1.0", "h2_0", "linux-64"), lib("1.0", "h1_0", "osx-arm64"))
	tw.asked = 0
	if err := copyVersion(t.Context(), t, src, dst, tw, "1.0"); err != nil {
		t.Fatal(err)
	}
	if tw.asked != 3 || tw.copied != 1 || recordsOf(tw, 2) != 3 {
		t.Errorf("the copy of three files asked for %d paths and read their records %d times, and recorded %d; want 3, 1 and 3", tw.asked, tw.copied, recordsOf(tw, 2))
	}
}

// TestR_CONDA_008_ACopysShardIsCharged: a copy charges what it holds of the name's records for each subdir's shard, one after the other,
// without waiting for room while it holds the transaction, and gives each back. A name whose records may pass the bound is charged twice:
// for the shard made to see whether it fits, and for the one that is written. Unit tier, the twin, two packages, milliseconds.
func TestR_CONDA_008_ACopysShardIsCharged(t *testing.T) {
	for _, near := range []bool{false, true} {
		src, dst, f, tw := copyHosts(t, lib("1.0", "h1_0", "linux-64"), lib("1.0", "h1_0", "osx-arm64"))
		if near {
			f.bounds.Shard = untrusted.Limits{DocumentBytes: 1000} // the shard fits; what its records make at most does not
		}
		var l chargeLog
		if err := copyVersion(workmem.With(t.Context(), &l), t, src, dst, tw, "1.0"); err != nil {
			t.Fatal(err)
		}
		var want []int64
		for _, sub := range []string{"linux-64", "osx-arm64"} {
			files, size, err := tw.NameSize(t.Context(), nil, 2, sub, "acme-lib")
			if err != nil || files != 1 {
				t.Fatalf("%d files, %v", files, err)
			}
			want = append(want, shardCharge(files, size))
		}
		if near {
			want = append(want, want...)
		}
		if !slices.Equal(l.charges, want) || l.held != 0 || l.waiting != 0 {
			t.Errorf("near the bound %v: charged %v, %d with a context that waits, %d still held; want %v", near, l.charges, l.waiting, l.held, want)
		}
	}
}
