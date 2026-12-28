package nuget

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
	"github.com/guided-traffic/quader/internal/formats/nuget/symbols"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// member is one file of a test's archive.
type member struct {
	name string
	body []byte
}

func archive(t *testing.T, files ...member) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range append([]member{{"Acme.nuspec", []byte("<package/>")}}, files...) {
		w, err := zw.Create(f.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(f.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// indexing is the job's surroundings without a database and an object store: the stored archives by their first byte, a spool that takes one
// file at a time, and the paths published.
type indexing struct {
	t         *testing.T
	spool     *blob.Spool
	budget    int64
	stored    map[byte]io.ReaderAt
	open      *items.Spooled
	spooled   int
	published []string
}

func (x *indexing) ReaderAt(_ context.Context, sha256 []byte, _ int64) io.ReaderAt {
	return x.stored[sha256[0]]
}

func (x *indexing) Spool(ctx context.Context, body io.Reader, o items.IngestOptions) (*items.Spooled, error) {
	if x.open.Readable() {
		x.t.Error("a second file is spooled while the run holds one")
	}
	x.spooled++
	sp, err := x.spool.Ingest(ctx, body, blob.IngestOptions{ContentLength: o.ContentLength, MaxSize: o.MaxSize})
	x.open = sp
	return sp, err
}

func (x *indexing) Publish(_ context.Context, _ items.RepoRef, files []items.GeneratedFile, _ []repository.Cleaned, _ func(context.Context, meta.Tx) error) error {
	for _, f := range files {
		x.published = append(x.published, f.Path.Path)
	}
	return nil
}

// run extracts the symbol package sym of the package pkg and returns the reason it ends with, empty for none.
func (x *indexing) run(pkg, sym io.ReaderAt, pkgSize, symSize int64) (string, error) {
	x.t.Helper()
	x.stored, x.open, x.spooled, x.published = map[byte]io.ReaderAt{1: pkg, 2: sym}, nil, 0, nil
	size := func(n int64) pgtype.Int8 { return pgtype.Int8{Int64: n, Valid: true} }
	job := &Indexer{Store: &Store{o: Options{Blobs: x}}, SpoolBudget: x.budget}
	_, err := job.extract(context.Background(), x, indexTarget{row: q.NuGetSymbolPackageForIndexRow{
		BlobSha256: []byte{2}, Size: size(symSize), PackageSha256: []byte{1}, PackageSize: size(pkgSize), LowerID: "acme", LowerVersion: "1.0.0",
	}})
	var fail *errIndexFailed
	if errors.As(err, &fail) {
		return fail.reason, nil
	}
	return "", err
}

func newIndexing(t *testing.T) *indexing {
	t.Helper()
	sp, err := blob.NewSpool(config.StorageSpool{Dir: t.TempDir(), MaxBytes: 1 << 20, MemoryThreshold: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	return &indexing{t: t, spool: sp, budget: 4096}
}

// portable is a Portable PDB whose ID begins with n, and its index: the metadata root with the one stream #Pdb.
func portable(t *testing.T, n byte) (pdb []byte, index string) {
	t.Helper()
	pdb = []byte("BSJB\x01\x00\x01\x00\x00\x00\x00\x00\x04\x00\x00\x00v1\x00\x00\x00\x00\x01\x00\x28\x00\x00\x00\x14\x00\x00\x00#Pdb\x00\x00\x00\x00")
	pdb = append(pdb, n)
	pdb = append(pdb, make([]byte, 19)...)
	id, err := symbols.Identify(context.Background(), bytes.NewReader(pdb), int64(len(pdb)))
	if err != nil {
		t.Fatal(err)
	}
	return pdb, id.Index
}

// TestR_NUGET_021_APdbIsPublishedOnlyIfAnAssemblyOfItsPackageNamesIt: the job over crafted archives of a few hundred bytes. A .pdb is
// published when the assembly at its own path names it, which is then the only one read, or another assembly of the package; one that none
// names, or whose assembly cannot be read, ends the symbol package. At no time does the run hold two spooled files.
func TestR_NUGET_021_APdbIsPublishedOnlyIfAnAssemblyOfItsPackageNamesIt(t *testing.T) {
	x := newIndexing(t)
	pdb, index := portable(t, 1)
	second, secondIndex := portable(t, 2)
	names := nugettest.Assembly(index)
	other := nugettest.Assembly("497b72f6390a44fc878e5a2d63b6cc4bffffffff")
	large := append(slices.Clone(names), make([]byte, 4096)...)
	damaged := archive(t, member{"lib/A.dll", names})
	at := bytes.Index(damaged, []byte("lib/A.dll")) + len("lib/A.dll")
	for i := range 8 {
		damaged[at+i] ^= 0xff // the start of the deflated assembly
	}
	one := archive(t, member{"lib/A.pdb", pdb})

	for _, c := range []struct {
		name      string
		pkg, sym  []byte
		reason    string
		published string
		spooled   int
	}{
		{"its own path", archive(t, member{"a/0.dll", other}, member{"lib/A.dll", names}), one, "", "lib/A.pdb", 2},
		{"its own path in another case, an .exe", archive(t, member{"a/0.dll", other}, member{"lib/a.EXE", names}), one, "", "lib/A.pdb", 2},
		{"a .winmd", archive(t, member{"lib/A.winmd", names}), one, "", "lib/A.pdb", 2},
		{"another path, after one that names another PDB", archive(t, member{"lib/A.dll", other}, member{"a/0.dll", other}, member{"b/1.dll", names}, member{"c/2.dll", other}), one, "", "lib/A.pdb", 5},
		{"two PDBs, one assembly read once", archive(t, member{"b/1.dll", nugettest.Assembly(index, secondIndex)}), archive(t, member{"lib/A.pdb", pdb}, member{"lib/B.pdb", second}), "", "lib/A.pdb lib/B.pdb", 4},
		{"another build's assembly", archive(t, member{"lib/A.dll", other}), one, ReasonNoAssembly, "", 2},
		{"no assembly", archive(t, member{"lib/A.txt", names}), one, ReasonNoAssembly, "", 1},
		{"one PDB of two that none names", archive(t, member{"lib/A.dll", names}), archive(t, member{"lib/A.pdb", pdb}, member{"lib/B.pdb", second}), ReasonNoAssembly, "lib/A.pdb", 3},
		{"a damaged assembly", damaged, one, ReasonNoAssembly, "", 2},
		{"an assembly the spool cannot take", archive(t, member{"lib/A.dll", large}), one, ReasonTooLarge, "", 0},
		{"a package that is no archive", []byte("no archive"), one, ReasonUnparseable, "", 0},
	} {
		reason, err := x.run(bytes.NewReader(c.pkg), bytes.NewReader(c.sym), int64(len(c.pkg)), int64(len(c.sym)))
		got := strings.ReplaceAll(strings.Join(x.published, " "), "acme/1.0.0/.symbols/", "")
		if err != nil || reason != c.reason || got != c.published || x.spooled != c.spooled {
			t.Errorf("%s: reason %q (%v), published %q, %d files spooled; want %q, %q, %d", c.name, reason, err, got, x.spooled, c.reason, c.published, c.spooled)
		}
	}
}

// failingAfter fails every read after the first few, as an object store that goes away while the job runs.
type failingAfter struct {
	r    io.ReaderAt
	left int
	err  error
}

func (f *failingAfter) ReadAt(p []byte, off int64) (int, error) {
	if f.left--; f.left < 0 {
		return 0, f.err
	}
	return f.r.ReadAt(p, off)
}

// TestR_NUGET_021_AReadTheStoreFailedDecidesNothing: an object store that goes away at any read of the package fails the attempt with its
// own error. The archive reader calls such an archive damaged; no symbol package ends with an index_error for it. The package holds
// 300 KiB of zeros between its entries, more than one ranged read fetches.
func TestR_NUGET_021_AReadTheStoreFailedDecidesNothing(t *testing.T) {
	x := newIndexing(t)
	pdb, index := portable(t, 1)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range []member{{"lib/A.dll", nugettest.Assembly(index)}, {"zeros", make([]byte, 300<<10)}, {"Acme.nuspec", []byte("<package/>")}} {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(f.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	pkg, sym := buf.Bytes(), archive(t, member{"lib/A.pdb", pdb})
	away := errors.New("the object store is away")
	for reads := 0; ; reads++ {
		reason, err := x.run(&failingAfter{bytes.NewReader(pkg), reads, away}, bytes.NewReader(sym), int64(len(pkg)), int64(len(sym)))
		if err == nil && reason == "" && len(x.published) == 1 {
			if reads < 4 || reads > 8 {
				t.Errorf("the job read the package with %d requests", reads)
			}
			return
		}
		if !errors.Is(err, away) || len(x.published) != 0 {
			t.Fatalf("the store away after %d reads: reason %q, %v, published %v", reads, reason, err, x.published)
		}
	}
}

// TestR_NUGET_021_TheAssembliesOfAPackageNameABoundedNumberOfPdbs: what a run keeps of the assemblies' names is bounded.
func TestR_NUGET_021_TheAssembliesOfAPackageNameABoundedNumberOfPdbs(t *testing.T) {
	_, first := portable(t, 1)
	_, second := portable(t, 2)
	raw := archive(t, member{"a.dll", nil}, member{"b.dll", nil})
	pkg, err := openStored(context.Background(), bytes.NewReader(raw), int64(len(raw)), nupkg.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	asm := newAssemblies(pkg.Archive, func(context.Context, nupkg.Entry) ([]string, error) { return []string{first, second}, nil })
	if named, err := asm.find(context.Background(), second); err != nil || !named || asm.next != 2 {
		t.Errorf("within the bound: named %t, %v, at entry %d", named, err, asm.next)
	}
	asm = newAssemblies(pkg.Archive, asm.read)
	asm.max = 1
	var fail *errIndexFailed
	if _, err := asm.find(context.Background(), second); !errors.As(err, &fail) || fail.reason != ReasonTooLarge {
		t.Errorf("above the bound: %v", err)
	}
}
