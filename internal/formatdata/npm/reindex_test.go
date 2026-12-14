package npm

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"io"
	"reflect"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/npm/tarball"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// reindexTarball is a tarball of acme@1.2.0 with an install script, a shrinkwrap and a README: four files.
func reindexTarball(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, f := range []struct{ name, body string }{
		{"package/package.json", `{"name":"acme","version":"1.2.0","scripts":{"postinstall":"node setup.js"}}`},
		{"package/README.md", "# Acme\n"},
		{"package/npm-shrinkwrap.json", `{}`},
		{"package/index.js", "module.exports = 1;\n"},
	} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func integrityOf(b []byte) string {
	sum := sha512.Sum512(b)
	return "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
}

type failingBlob struct{ err error }

func (b failingBlob) Open(context.Context, [32]byte, int64) (io.ReadCloser, error) { return nil, b.err }

func readStored(ctx context.Context, r io.Reader) (*tarball.Result, error) {
	return tarball.Validate(ctx, r, tarball.Limits{})
}

// TestR_NPM_035_TheRebuildOfOneVersion: the reindex reads a version's stored tarball as a publish does and compares it with the row. A
// row whose file count was cleared, in the column and in the stored manifest, is written again with the publish's values, the README
// not among them because its digest is the same; the row as a publish wrote it is left alone; bytes that are not those of the version's
// integrity are damaged, a package.json that names another version is refused, and a blob store that is unavailable is tried again
// while one without a readable copy is damaged. Unit, a tarball of about 300 bytes, milliseconds.
func TestR_NPM_035_TheRebuildOfOneVersion(t *testing.T) {
	ctx := context.Background()
	tgz := reindexTarball(t)
	blobSum := sha256.Sum256(tgz)
	readme := sha256.Sum256([]byte("# Acme\n"))
	stored := q.NPMReindexVersionsRow{
		VersionID: 7, Version: "1.2.0", Integrity: integrityOf(tgz), FileCount: 4, HasInstallScript: true, HasShrinkwrap: true,
		ReadmeSha256: readme[:], ReadmeFilename: "README.md", ManifestFileCount: "4", ManifestInstallScript: "true", ManifestShrinkwrap: "true",
		Sha256: blobSum[:], Size: int64(len(tgz)),
	}
	s := &Store{o: Options{Blobs: docBlob(tgz)}}
	f, outcome, err := s.rereadVersion(ctx, "acme", stored, readStored)
	if err != nil || outcome != versionRead {
		t.Fatalf("reread: outcome %d, err %v", outcome, err)
	}
	if want := (versionFacts{fileCount: 4, unpackedSize: f.unpackedSize, installScript: true, shrinkwrap: true, readme: "# Acme\n", readmeFilename: "README.md"}); f != want || f.unpackedSize == 0 {
		t.Fatalf("facts %+v, want %+v with the unpacked size", f, want)
	}
	asPublished := stored
	asPublished.UnpackedSize, asPublished.ManifestUnpackedSize = f.unpackedSize, strconv.FormatInt(f.unpackedSize, 10)
	if _, changed := rewriteOf(asPublished, f); changed {
		t.Error("a row as the publish wrote it is written again")
	}

	cleared := asPublished
	cleared.FileCount, cleared.ManifestFileCount = 0, ""
	w, changed := rewriteOf(cleared, f)
	want := q.NPMReindexWriteVersionParams{
		VersionID: 7, Integrity: stored.Integrity, FileCount: 4, UnpackedSize: f.unpackedSize, HasInstallScript: true, HasShrinkwrap: true,
		ReadmeFilename: "README.md",
	}
	if !changed || !reflect.DeepEqual(w, want) {
		t.Errorf("the cleared row: changed %v, write %+v, want %+v", changed, w, want)
	}
	noReadme := asPublished
	noReadme.ReadmeSha256 = make([]byte, 32)
	if w, changed := rewriteOf(noReadme, f); !changed || !w.SetReadme || w.Readme != "# Acme\n" {
		t.Errorf("a README that differs is not written: changed %v, %+v", changed, w)
	}

	damaged := asPublished
	damaged.Integrity = integrityOf(append([]byte{0}, tgz...))
	if _, outcome, err := s.rereadVersion(ctx, "acme", damaged, readStored); err != nil || outcome != versionDamaged {
		t.Errorf("bytes of another integrity: outcome %d, err %v, want damaged", outcome, err)
	}
	if _, outcome, err := s.rereadVersion(ctx, "acme", q.NPMReindexVersionsRow{Version: "1.2.0"}, readStored); err != nil || outcome != versionDamaged {
		t.Errorf("a version without its tarball: outcome %d, err %v, want damaged", outcome, err)
	}
	other := asPublished
	other.Version = "1.3.0"
	if _, outcome, err := s.rereadVersion(ctx, "acme", other, readStored); err != nil || outcome != versionRefused {
		t.Errorf("a package.json of another version: outcome %d, err %v, want refused", outcome, err)
	}

	down := &Store{o: Options{Blobs: failingBlob{errs.E(errs.Unavailable, errs.CodeUnavailable, "the object store is down")}}}
	if _, _, err := down.rereadVersion(ctx, "acme", asPublished, readStored); errs.KindOf(err) != errs.Unavailable {
		t.Errorf("an unavailable blob store: %v, want the error back", err)
	}
	lost := &Store{o: Options{Blobs: failingBlob{errors.New("no present copy")}}}
	if _, outcome, err := lost.rereadVersion(ctx, "acme", asPublished, readStored); err != nil || outcome != versionDamaged {
		t.Errorf("a blob without a readable copy: outcome %d, err %v, want damaged", outcome, err)
	}
}

// TestR_NPM_035_TheCheckpointFollowsEveryStep: the walk at a batch of two packages saves its checkpoint, the last package ID of the step,
// after each step, and a run resumed from it asks for nothing before it; the tags rule keeps a tag on a live version and gives a package
// its latest. Unit, microseconds.
func TestR_NPM_035_TheCheckpointFollowsEveryStep(t *testing.T) {
	ids := []int64{11, 12, 13, 14, 15}
	var asked []int64
	step := func(_ context.Context, after int64) (ReindexStep, error) {
		asked = append(asked, after)
		var out ReindexStep
		out.Next = after
		for _, id := range ids {
			if id > after && out.Packages < 2 {
				out.Packages++
				out.Next = id
			}
		}
		out.Done = out.Packages < 2
		return out, nil
	}
	var saved []int64
	save := func(c reindexCheckpoint) error { saved = append(saved, c.After); return nil }
	progress := func(int64) error { return nil }
	cp := reindexCheckpoint{}
	if err := reindexPass(context.Background(), step, &cp, save, progress); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(saved, []int64{12, 14, 15}) || cp.Packages != 5 || !cp.Done {
		t.Errorf("checkpoints %v, packages %d, done %v; want 12, 14, 15 and 5", saved, cp.Packages, cp.Done)
	}
	asked = nil
	resumed := reindexCheckpoint{After: 12, ReindexResult: ReindexResult{Packages: 2}}
	if err := reindexPass(context.Background(), step, &resumed, save, progress); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(asked, []int64{12, 14}) || resumed.Packages != 5 {
		t.Errorf("the resumed run asked after %v and counts %d packages, want 12, 14 and 5", asked, resumed.Packages)
	}

	got := repairedTags(map[string]string{"next": "2.0.0-rc.1", "old": "0.9.0"}, []string{"1.0.0", "1.1.0", "2.0.0-rc.1"})
	if !reflect.DeepEqual(got, map[string]string{"latest": "1.1.0", "next": "2.0.0-rc.1"}) {
		t.Errorf("tags %v", got)
	}
}
