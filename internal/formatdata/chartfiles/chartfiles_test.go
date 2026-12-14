package chartfiles_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/formatdata/chartfiles"
	helmdata "github.com/guided-traffic/quader/internal/formatdata/helm"
	ocidata "github.com/guided-traffic/quader/internal/formatdata/oci"
	"github.com/guided-traffic/quader/internal/meta"
)

// chart is a chart archive as `helm package` writes it: files below the chart's directory, gzip-compressed.
func chart(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: "web/" + name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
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

// blobs is the blob store of the tests: the archives by digest, the opens counted; fail makes the next stream fail after its first byte.
type blobs struct {
	mu    sync.Mutex
	data  map[[32]byte][]byte
	opens int
	fail  bool
}

func (b *blobs) put(data []byte) [32]byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.data == nil {
		b.data = map[[32]byte][]byte{}
	}
	sum := sha256.Sum256(data)
	b.data[sum] = data
	return sum
}

func (b *blobs) Open(_ context.Context, sum [32]byte, _ int64) (io.ReadCloser, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.opens++
	data, ok := b.data[sum]
	if !ok {
		return nil, errors.New("no blob")
	}
	if b.fail {
		b.fail = false
		return io.NopCloser(io.MultiReader(bytes.NewReader(data[:1]), failing{})), nil
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (b *blobs) opened() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.opens
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, errors.New("the object store failed") }

func registry(t *testing.T) *cache.Registry {
	t.Helper()
	r, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func entries(r *cache.Registry) (int, int64) {
	for _, s := range r.Stats() {
		if s.Name == chartfiles.CacheName {
			return s.Entries, s.Bytes
		}
	}
	return -1, -1
}

// TestR_OCI_042_AChartsFilesAreReadOncePerDigest: the first view of a chart reads its archive, every later one the files kept for its
// digest; another chart is a miss of its own. Unit, milliseconds, two archives of a few hundred bytes.
func TestR_OCI_042_AChartsFilesAreReadOncePerDigest(t *testing.T) {
	ctx := context.Background()
	st := &blobs{}
	a := chart(t, map[string]string{"Chart.yaml": "name: web\n", "README.md": "# web\n", "values.yaml": "replicas: 1\n"})
	b := chart(t, map[string]string{"README.md": "# api\n"})
	sa, sb := st.put(a), st.put(b)
	reg := registry(t)
	r := chartfiles.New(reg, st)
	for i := range 3 {
		f, ok, err := r.Read(ctx, sa, int64(len(a)))
		if err != nil || !ok || f.Readme != "# web\n" || f.ReadmeName != "README.md" || f.Values != "replicas: 1\n" || !f.HasValues {
			t.Fatalf("read %d: %+v %v %v", i, f, ok, err)
		}
	}
	if st.opened() != 1 {
		t.Fatalf("three views opened the archive %d times, want once", st.opened())
	}
	if f, _, _ := r.Read(ctx, sb, int64(len(b))); f.Readme != "# api\n" || f.HasValues || st.opened() != 2 {
		t.Fatalf("another chart: %+v after %d opens", f, st.opened())
	}
	if n, _ := entries(reg); n != 2 {
		t.Fatalf("%d entries, want 2", n)
	}
}

// TestR_HELM_021_AChartPushedToAnOCIAndAHelmRepositoryIsReadOnce: the data ports of both formats read through one reader, so the Helm
// page of a chart whose archive an OCI page read already reads no blob. Unit, milliseconds, one archive of a few hundred bytes.
func TestR_HELM_021_AChartPushedToAnOCIAndAHelmRepositoryIsReadOnce(t *testing.T) {
	ctx := context.Background()
	st := &blobs{}
	a := chart(t, map[string]string{"README.md": "# web\n", "values.yaml": "replicas: 1\n"})
	sum := st.put(a)
	r := chartfiles.New(registry(t), st)
	oci, err := ocidata.New(ocidata.Options{DB: noDB{}, Recorder: audit.Nop{}, Charts: r})
	if err != nil {
		t.Fatal(err)
	}
	helm, err := helmdata.New(helmdata.Options{DB: noDB{}, Charts: r})
	if err != nil {
		t.Fatal(err)
	}
	fo, ok, err := oci.ChartFiles(ctx, sum, int64(len(a)))
	if err != nil || !ok || fo.Readme != "# web\n" {
		t.Fatalf("the OCI page: %+v %v %v", fo, ok, err)
	}
	fh, ok, err := helm.ChartFiles(ctx, sum, int64(len(a)))
	if err != nil || !ok || fh.Readme != fo.Readme || fh.Values != fo.Values {
		t.Fatalf("the Helm page: %+v %v %v", fh, ok, err)
	}
	if st.opened() != 1 {
		t.Fatalf("the archive was opened %d times, want once", st.opened())
	}
	// A port without a reader, as a restore builds it, reads none.
	bare, _ := helmdata.New(helmdata.Options{DB: noDB{}})
	if _, ok, err := bare.ChartFiles(ctx, sum, int64(len(a))); ok || err != nil {
		t.Fatalf("a port without a reader: %v %v", ok, err)
	}
}

// TestR_OCI_042_TheChartFilesCacheIsBoundedByEntriesAndBytes: the least recently read chart goes first once either bound is crossed,
// and an entry larger than the bytes is never kept and still answers, read again on each view. Unit, milliseconds, archives of bytes to
// a few KiB.
func TestR_OCI_042_TheChartFilesCacheIsBoundedByEntriesAndBytes(t *testing.T) {
	ctx := context.Background()
	t.Run("entries", func(t *testing.T) {
		st := &blobs{}
		reg := registry(t)
		r := chartfiles.NewBounded(reg, st, 2, 1<<20)
		var sums [][32]byte
		var sizes []int64
		for _, name := range []string{"a", "b", "c"} {
			data := chart(t, map[string]string{"README.md": name})
			sums, sizes = append(sums, st.put(data)), append(sizes, int64(len(data)))
		}
		for i := range sums {
			_, _, _ = r.Read(ctx, sums[i], sizes[i])
		}
		if n, _ := entries(reg); n != 2 {
			t.Fatalf("%d entries under a bound of 2", n)
		}
		opens := st.opened()
		_, _, _ = r.Read(ctx, sums[2], sizes[2])
		if st.opened() != opens {
			t.Fatal("the chart read last was not kept")
		}
		_, _, _ = r.Read(ctx, sums[0], sizes[0])
		if st.opened() != opens+1 {
			t.Fatal("the chart read first was kept beyond the bound")
		}
	})
	t.Run("bytes", func(t *testing.T) {
		st := &blobs{}
		reg := registry(t)
		r := chartfiles.NewBounded(reg, st, 100, 3000)
		small := chart(t, map[string]string{"README.md": strings.Repeat("s", 1000)})
		other := chart(t, map[string]string{"README.md": strings.Repeat("o", 1000)})
		third := chart(t, map[string]string{"README.md": strings.Repeat("t", 1000)})
		for _, data := range [][]byte{small, other, third} {
			_, _, _ = r.Read(ctx, st.put(data), int64(len(data)))
		}
		if n, b := entries(reg); n != 2 || b > 3000 {
			t.Fatalf("%d entries of %d bytes under a bound of 3,000 bytes", n, b)
		}
		huge := chart(t, map[string]string{"README.md": strings.Repeat("h", 4000), "values.yaml": "a: 1\n"})
		sum := st.put(huge)
		opens := st.opened()
		for range 2 {
			f, ok, err := r.Read(ctx, sum, int64(len(huge)))
			if err != nil || !ok || len(f.Readme) != 4000 || f.Values != "a: 1\n" {
				t.Fatalf("an entry larger than the cache: %d bytes of README, %v %v", len(f.Readme), ok, err)
			}
		}
		if st.opened() != opens+2 {
			t.Fatalf("an entry larger than the cache: %d opens for two views, want 2", st.opened()-opens)
		}
	})
}

// TestR_OCI_042_AFailedReadOfTheBlobIsNotKept: an archive whose stream failed is answered as before and read again by the next view; a
// broken archive, a fact of its content, is kept with its verdict. Unit, milliseconds, bytes.
func TestR_OCI_042_AFailedReadOfTheBlobIsNotKept(t *testing.T) {
	ctx := context.Background()
	st := &blobs{}
	data := chart(t, map[string]string{"README.md": "# web\n"})
	sum := st.put(data)
	r := chartfiles.New(registry(t), st)
	st.fail = true
	if f, ok, err := r.Read(ctx, sum, int64(len(data))); err != nil || !ok || f.Err == nil || f.Readme != "" {
		t.Fatalf("a failed stream: %+v %v %v", f, ok, err)
	}
	if f, _, _ := r.Read(ctx, sum, int64(len(data))); f.Readme != "# web\n" || st.opened() != 2 {
		t.Fatalf("after a failed stream: %+v, %d opens", f, st.opened())
	}
	broken := []byte("no gzip at all")
	bsum := st.put(broken)
	for range 2 {
		if f, ok, _ := r.Read(ctx, bsum, int64(len(broken))); !ok || f.Err == nil {
			t.Fatalf("a broken archive: %+v", f)
		}
	}
	if st.opened() != 3 {
		t.Fatalf("a broken archive was read %d times, want once", st.opened()-2)
	}
	if _, ok, err := r.Read(ctx, [32]byte{1}, 1); ok || err == nil {
		t.Fatalf("a blob that cannot be opened: %v %v", ok, err)
	}
	// Without a registry (a restore) every view reads the archive.
	plain := chartfiles.New(nil, st)
	opens := st.opened()
	_, _, _ = plain.Read(ctx, sum, int64(len(data)))
	_, _, _ = plain.Read(ctx, sum, int64(len(data)))
	if st.opened() != opens+2 {
		t.Fatalf("a reader without a cache: %d opens for two views", st.opened()-opens)
	}
}

type noDB struct{}

func (noDB) InTx(context.Context, func(meta.Tx) error) error { return nil }
