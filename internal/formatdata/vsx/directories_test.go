package vsx

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsix"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

// countedRanges answers the ranged reads of the archives it holds and counts the bytes read.
type countedRanges struct {
	files map[string][]byte
	read  int64
}

type countedReader struct {
	r *countedRanges
	*bytes.Reader
}

func (c countedReader) ReadAt(p []byte, off int64) (int, error) {
	n, err := c.Reader.ReadAt(p, off)
	c.r.read += int64(n)
	return n, err
}

func (r *countedRanges) ReaderAt(_ context.Context, sum []byte, _ int64) io.ReaderAt {
	return countedReader{r: r, Reader: bytes.NewReader(r.files[string(sum)])}
}

// TestR_VSX_025_ThePageReadsAStoredVSIXsDirectoryOnce: the package page reads the readme of a stored .vsix; the second time only the
// manifest and the readme are read, as the replica keeps the directory. Unit: one archive of two kilobytes.
func TestR_VSX_025_ThePageReadsAStoredVSIXsDirectoryOnce(t *testing.T) {
	caches, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	file := vsxtest.VSIX(vsxtest.Spec{Namespace: "acme", Name: "hello", Version: "1.0.0", Readme: "# Hello\n"})
	sum := sha256.Sum256(file)
	ranges := &countedRanges{files: map[string][]byte{string(sum[:]): file}}
	s := &Store{o: Options{Ranges: ranges}, directories: newDirectories(caches)}
	page := func() int64 {
		t.Helper()
		ranges.read = 0
		as, err := s.ViewAssets(context.Background(), rows.ViewFile{SHA256: sum[:], Size: int64(len(file))}, untrusted.DefaultLimits(),
			map[string]int64{vsix.AssetDetails: 1 << 10})
		if err != nil || string(as[vsix.AssetDetails].Data) != "# Hello\n" {
			t.Fatalf("the readme %+v, %v", as, err)
		}
		return ranges.read
	}
	first, second := page(), page()
	if second >= first/2 {
		t.Errorf("the second page read %d bytes, the first %d: the directory was read again", second, first)
	}
}

// TestR_VSX_008_TheDirectoriesAReplicaKeepsAreBounded: directories past the bound go, those not read for longest first, and what the cache
// says it holds is what the directories hold. Unit: directories of 10,000 names of 200 bytes, about 2.8 MB each.
func TestR_VSX_008_TheDirectoriesAReplicaKeepsAreBounded(t *testing.T) {
	caches, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for i := range 10_000 {
		if _, err := w.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("extension/%0190d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	z, err := untrusted.NewZip(context.Background(), bytes.NewReader(buf.Bytes()), int64(buf.Len()), untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	d := z.Directory()
	s := &Store{directories: newDirectories(caches)}
	key := func(i int) []byte { return bytes.Repeat([]byte{byte(i)}, 32) }
	for i := range 20 {
		s.KeepDirectory(key(i), d)
	}
	st := caches.Stats()[0]
	if st.Name != CacheDirectories || st.Bytes > directoriesBytes || st.Entries != int(directoriesBytes/(d.Bytes()+32)) {
		t.Errorf("the replica keeps %+v of 20 directories of %d bytes, want at most %d bytes", st, d.Bytes(), directoriesBytes)
	}
	if _, ok := s.Directory(key(0)); ok {
		t.Error("the directory not read for longest is still kept")
	}
	if _, ok := s.Directory(key(19)); !ok {
		t.Error("the newest directory is not kept")
	}
	(&Store{}).KeepDirectory(key(1), d) // a restore's store has no registry and keeps none
	if _, ok := (&Store{}).Directory(key(1)); ok {
		t.Error("a store without a registry kept a directory")
	}
}
