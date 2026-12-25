package helm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// copyPair is a source and a target repository over one data port, as the platform's two repositories share it.
func copyPair(t *testing.T) (src, dst *formattest.Host) {
	t.Helper()
	o := hostOptions()
	src = formattest.NewHost(New(), o)
	o.RepoKey, o.RepoID, o.FirstID = "helm-release", 2, 1<<20
	return src, formattest.NewHost(New(), o)
}

// copyChart copies the version ver of name from src into dst as the platform does: each item of the version is linked at its own path
// in dst on the same bytes (Unchanged where dst holds those bytes there, Replaced where it held others), then OnItemsCopied runs in dst's
// transaction for the copy's caller.
func copyChart(t *testing.T, src, dst *formattest.Host, name, ver string) error {
	t.Helper()
	ctx := context.Background()
	sp, sv, ok := src.VersionRows(name, ver)
	if !ok {
		t.Fatalf("the source holds no %s %s", name, ver)
	}
	ev := formats.CopyEvent{
		Source: src.Ref(), Target: dst.Ref(), Package: name, Version: ver, TargetPackage: name, TargetVersion: ver,
		SourcePackage: sp, SourceVersion: sv, Actor: "alice", Data: dst.FormatData(ID),
	}
	archive := ArchivePath(name, sv.DisplayVersion)
	for _, p := range []string{archive, archive + suffixProvenance} {
		it, ok, err := src.Items().Stat(ctx, src.Ref(), formats.Path{Path: p})
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			continue
		}
		rc, err := src.Items().Open(ctx, it)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		twinOf(dst).holdBlob(data)
		ci := formats.CopiedItem{Source: it.Ref, Version: it.Version, SHA256: it.Digests.SHA256, Size: it.Size}
		held, ok, err := dst.Items().Stat(ctx, dst.Ref(), formats.Path{Path: p})
		switch {
		case err != nil:
			t.Fatal(err)
		case ok && bytes.Equal(held.Digests.SHA256, it.Digests.SHA256):
			ci.Target, ci.Unchanged = held.Ref, true
		case ok:
			ci.Replaced, ci.Target = held.Digests.SHA256, dst.PutItem(p, it.MediaType, data)
		default:
			ci.Target = dst.PutItem(p, it.MediaType, data)
		}
		ev.Items = append(ev.Items, ci)
	}
	rq, err := dst.NewRequest(ctx, http.MethodPost, pathUploadCharts, nil)
	if err != nil {
		t.Fatal(err)
	}
	return dst.WriteCopy(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		ev.Packages = w
		return New().OnItemsCopied(ctx, tx, ev)
	})
}

// TestR_HELM_012_ACopyIsDecidedAsAnUploadOfTheSameArchive: a signed chart version copied into another repository is listed by its
// index with the source's digest, its provenance file joins the version, and package.published names the source; the same copy again
// changes nothing; a provenance file the source gained later joins the target's version on the next copy, and one the target holds
// otherwise is refused (helm_provenance_exists); a version the target holds with other bytes is refused (helm_version_exists); and after
// a move the version comes back into the source by its tombstone (R-HELM-010, Q-HELM-38, Q-HELM-39). Milliseconds; chart archives of a
// few hundred bytes, one Ed25519 key.
func TestR_HELM_012_ACopyIsDecidedAsAnUploadOfTheSameArchive(t *testing.T) {
	ctx := context.Background()
	src, dst := copyPair(t)
	for _, s := range []func(*formattest.Host) error{pushSigned("nginx", "1.0.0"), push("nginx", "1.1.0")} {
		if err := s(src); err != nil {
			t.Fatal(err)
		}
	}
	tw := twinOf(dst)
	published := len(tw.published)
	if err := copyChart(t, src, dst, "nginx", "1.0.0"); err != nil {
		t.Fatalf("the copy into an empty repository: %v", err)
	}
	_, dv, ok := dst.VersionRows("nginx", "1.0.0")
	prov, provOK, _ := dst.Items().Stat(ctx, dst.Ref(), formats.Path{Path: ArchivePath("nginx", "1.0.0") + suffixProvenance})
	if !ok || !provOK || prov.Version != dv.ID {
		t.Fatalf("the target's version %v, its provenance file %v linked to %d", ok, provOK, prov.Version)
	}
	_, doc := getIndex(t, dst)
	src1, _, _ := tw.Version(ctx, nil, 1, "nginx", "1.0.0")
	if es := doc.Entries["nginx"]; len(es) != 1 || es[0].Digest != hex.EncodeToString(src1.SHA256[:]) {
		t.Fatalf("the target's index lists %+v, want 1.0.0 with the source's digest", es)
	}
	if got := tw.published[published:]; len(got) != 1 || got[0].CopiedFrom != src.Ref().Name.String() || got[0].RepoKey != dst.Ref().Name.String() {
		t.Fatalf("package.published of the copy: %+v", got)
	}
	if err := copyChart(t, src, dst, "nginx", "1.0.0"); err != nil || len(tw.published) != published+1 {
		t.Fatalf("the same copy again: %v, %d events", err, len(tw.published)-published)
	}

	// 1.1.0 is copied unsigned; its provenance file, uploaded to the source afterwards, joins the target's version on the next copy.
	if err := copyChart(t, src, dst, "nginx", "1.1.0"); err != nil {
		t.Fatal(err)
	}
	r, err := postProv(src, provFor("nginx", "1.1.0", chartOf("nginx", "1.1.0", "1.1.0")))
	wantAnswer(t, r, err, http.StatusCreated, "")
	if err := copyChart(t, src, dst, "nginx", "1.1.0"); err != nil {
		t.Fatalf("the copy that brings the provenance file: %v", err)
	}
	_, dv11, _ := dst.VersionRows("nginx", "1.1.0")
	if p, ok, _ := dst.Items().Stat(ctx, dst.Ref(), formats.Path{Path: ArchivePath("nginx", "1.1.0") + suffixProvenance}); !ok || p.Version != dv11.ID {
		t.Fatalf("the late provenance file: %v, linked to %d, want %d", ok, p.Version, dv11.ID)
	}

	// The target's own 2.0.0 and provenance file differ from the source's.
	if err := pushSigned("nginx", "2.0.0")(dst); err != nil {
		t.Fatal(err)
	}
	other := chartOf("nginx", "2.0.0", "other bytes")
	if r, err := pushForm(src, "nginx-2.0.0.tgz", other); err != nil || r.Code != http.StatusCreated {
		t.Fatalf("push 2.0.0 into the source: %v %d", err, r.Code)
	}
	if err := copyChart(t, src, dst, "nginx", "2.0.0"); !hasCode(err, errs.CodeHelmVersionExists) {
		t.Fatalf("a version the target holds with other bytes: %v", err)
	}

	// A move: the source's removal (reason move) leaves the tombstone, which takes the same archive back.
	rq, err := src.NewRequest(ctx, http.MethodGet, fileIndex, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := src.Remove(ctx, rq, "move", ArchivePath("nginx", "1.0.0")); err != nil {
		t.Fatal(err)
	}
	if row, _, _ := tw.Version(ctx, nil, 1, "nginx", "1.0.0"); row.State != "deleted" {
		t.Fatalf("the moved version's row in the source is %q, want its tombstone", row.State)
	}
	if err := copyChart(t, dst, src, "nginx", "1.0.0"); err != nil {
		t.Fatalf("the move back: %v", err)
	}
	if _, _, ok := src.VersionRows("nginx", "1.0.0"); !ok {
		t.Fatal("the move back stored no version")
	}
}

// TestR_HELM_012_ACopiedProvenanceFileThatReplacedAnotherIsRefused: a copy whose provenance file replaced the target's own of a version
// the target holds with the same archive is refused with helm_provenance_exists (Q-HELM-39). Milliseconds.
func TestR_HELM_012_ACopiedProvenanceFileThatReplacedAnotherIsRefused(t *testing.T) {
	src, dst := copyPair(t)
	archive := chartOf("nginx", "1.0.0", "1.0.0")
	if err := pushSigned("nginx", "1.0.0")(src); err != nil {
		t.Fatal(err)
	}
	if r, err := pushForm(dst, "nginx-1.0.0.tgz", archive); err != nil || r.Code != http.StatusCreated {
		t.Fatalf("push into the target: %v %d", err, r.Code)
	}
	// Another provenance file of the same archive: the target's metadata carries a comment the source's does not.
	sum := sha256.Sum256(archive)
	r, err := postProv(dst, signText(chartYAML("nginx", "1.0.0")+"# signed again\n...\nfiles:\n  nginx-1.0.0.tgz: sha256:"+hex.EncodeToString(sum[:])+"\n"))
	wantAnswer(t, r, err, http.StatusCreated, "")
	if err := copyChart(t, src, dst, "nginx", "1.0.0"); !hasCode(err, errs.CodeHelmProvenanceExists) {
		t.Fatalf("a provenance file that replaced the target's: %v", err)
	}
}

// TestR_HELM_023_ACopiedProvenanceFileSignsTheArchiveBesideIt: a provenance file a copy brings is held to its archive as an upload's is,
// for a version the target lacks and for one it holds with the same archive: one that signs another chart, that names another digest or
// that is no signed message refuses the copy with upload_would_be_refused and the upload's reason, and nothing of it reaches the target;
// so does one of more than 64 KiB. The matching file's copy is TestR_HELM_012_ACopyIsDecidedAsAnUploadOfTheSameArchive. Milliseconds;
// archives and files of a few hundred bytes, one of 64 KiB.
func TestR_HELM_023_ACopiedProvenanceFileSignsTheArchiveBesideIt(t *testing.T) {
	archive := chartOf("nginx", "1.0.0", "1.0.0")
	for name, c := range map[string]struct {
		prov []byte
		says string
	}{
		"another chart's": {provFor("redis", "1.0.0", chartOf("redis", "1.0.0", "1.0.0")), "The provenance file signs redis-1.0.0.tgz, not nginx-1.0.0.tgz."},
		"another build's": {provFor("nginx", "1.0.0", chartOf("nginx", "1.0.0", "other bytes")), "The provenance file names sha256:"},
		"no signed text":  {[]byte("signed, honestly"), "The provenance file is refused: "},
		"too large":       {bytes.Repeat([]byte("a"), chartarchive.MaxProvenanceBytes+1), "It is larger than 64 KiB"},
	} {
		for _, held := range []bool{false, true} {
			src, dst := copyPair(t)
			for _, h := range []*formattest.Host{src, dst} {
				if h == dst && !held {
					continue
				}
				if r, err := pushForm(h, "nginx-1.0.0.tgz", archive); err != nil || r.Code != http.StatusCreated {
					t.Fatalf("push: %v %d", err, r.Code)
				}
			}
			// The source keeps a file its remote stored beside the archive, which nothing read.
			src.PutItem(ArchivePath("nginx", "1.0.0")+suffixProvenance, mediaProvenance, c.prov)
			err := copyChart(t, src, dst, "nginx", "1.0.0")
			e, ok := errs.As(err)
			if !ok || e.Code != errs.CodeUploadWouldBeRefused || !strings.HasPrefix(e.Detail, "An upload of nginx-1.0.0.tgz.prov would be refused: "+c.says) {
				t.Errorf("%s, a version the target holds %v: %v, want the upload's reason", name, held, err)
			}
			if _, _, ok := dst.VersionRows("nginx", "1.0.0"); ok != held {
				t.Errorf("%s: the target holds the version %v, want %v", name, ok, held)
			}
		}
	}
}

// TestR_HELM_012_ACopyOutOfARemoteFetchesTheProvenanceFileItLacks: of the paths a version unit holds, the format names the .prov beside
// an archive that has none, and nothing for a unit that holds it or for a path that is no archive; a fetch that failed otherwise than
// with 404 refuses the version with helm_provenance_unavailable, naming the file and the failure (Q-HELM-41). Microseconds, no data.
func TestR_HELM_012_ACopyOutOfARemoteFetchesTheProvenanceFileItLacks(t *testing.T) {
	f := New()
	a := ArchivePath("nginx", "1.0.0")
	for _, tc := range []struct {
		paths, want []string
	}{
		{[]string{a}, []string{a + suffixProvenance}},
		{[]string{a, a + suffixProvenance}, nil},
		{[]string{a + suffixProvenance}, nil},
		{[]string{fileIndex, "charts/nginx/README.md"}, nil},
	} {
		if got := f.CopyFetches(tc.paths); !slices.Equal(got, tc.want) {
			t.Errorf("%v: %v, want %v", tc.paths, got, tc.want)
		}
	}
	err := f.CopyFetchFailed(a+suffixProvenance, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream answered 503."))
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeHelmProvenanceUnavailable || !strings.Contains(e.Detail, "nginx-1.0.0.tgz.prov") ||
		!strings.Contains(e.Detail, "The upstream answered 503") {
		t.Errorf("the refusal: %v", err)
	}
}
