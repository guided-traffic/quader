package untrusted

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"testing"
)

var errStore = errors.New("the object store broke off")

// failingAt is a ReaderAt over data whose call number fail fails: with err, or, for io.EOF, with half the bytes asked for.
type failingAt struct {
	data  []byte
	fail  int
	err   error
	calls int
}

func (f *failingAt) ReadAt(p []byte, off int64) (int, error) {
	f.calls++
	if f.calls == f.fail {
		if errors.Is(f.err, io.EOF) {
			n, _ := bytes.NewReader(f.data).ReadAt(p[:len(p)/2], off)
			return n, io.EOF
		}
		return 0, f.err
	}
	return bytes.NewReader(f.data).ReadAt(p, off)
}

func smallZip(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range []string{"a.txt", "b.txt"} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(bytes.Repeat([]byte(name), 40)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// openAndRead opens the archive and reads every entry, as a scheme reads its signature entry.
func openAndRead(ra io.ReaderAt, size int64) error {
	z, err := NewZip(context.Background(), ra, size, Limits{})
	if err != nil {
		return err
	}
	for _, e := range z.Entries() {
		if _, err := z.ReadEntry(e, 0); err != nil {
			return err
		}
	}
	return nil
}

// A read of the store that fails anywhere inside the zip reader is answered as that failure, never as a damaged archive (artifact-
// signatures.md H-1203, R-ARCH-028); a damaged archive stays refused.
func TestR_ARCH_028_AZipReadThatBreaksOffIsTheStoresFailure(t *testing.T) {
	data := smallZip(t)
	counter := &failingAt{data: data}
	if err := openAndRead(counter, int64(len(data))); err != nil {
		t.Fatalf("the whole archive: %v", err)
	}
	for _, cause := range []error{errStore, io.EOF, io.ErrUnexpectedEOF} {
		for n := 1; n <= counter.calls; n++ {
			err := openAndRead(&failingAt{data: data, fail: n, err: cause}, int64(len(data)))
			if err == nil || IsRefused(err) || IsTooLarge(err) {
				t.Fatalf("call %d of %d fails with %v: answered %v", n, counter.calls, cause, err)
			}
			if errors.Is(cause, errStore) && !errors.Is(err, errStore) {
				t.Fatalf("call %d: %v does not carry the store's error", n, err)
			}
		}
	}
	damaged := bytes.Clone(data)
	damaged[len(damaged)-30] ^= 0xff // inside the central directory
	if err := openAndRead(bytes.NewReader(damaged), int64(len(damaged))); !IsRefused(err) {
		t.Fatalf("a damaged archive: %v, want refused", err)
	}
}

func smallTarGz(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range []string{"a.txt", "b.txt"} {
		body := bytes.Repeat([]byte(name), 40)
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// breaking streams data and fails after cut bytes: with err, or ends cleanly for io.EOF.
type breaking struct {
	r   io.Reader
	err error
}

func (b *breaking) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if errors.Is(err, io.EOF) {
		return n, b.err
	}
	return n, err
}

func readTar(r io.Reader, opts ...TarOption) error {
	tr := NewTarGz(context.Background(), r, Limits{}, opts...)
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if !e.Dir {
			if _, err := tr.ReadEntry(0); err != nil {
				return err
			}
		}
	}
}

// A stream of the store that fails inside the tar reader is answered as that failure; an end before the size the store recorded is one
// too. A stream that is simply short, with no size named, stays a refused archive (artifact-signatures.md H-1203, R-ARCH-028).
func TestR_ARCH_028_ATarStreamThatBreaksOffIsTheStoresFailure(t *testing.T) {
	data := smallTarGz(t)
	size := int64(len(data))
	if err := readTar(bytes.NewReader(data), SourceSize(size)); err != nil {
		t.Fatalf("the whole archive: %v", err)
	}
	for cut := int64(1); cut < size; cut += 7 {
		part := func() io.Reader { return io.LimitReader(bytes.NewReader(data), cut) }
		if err := readTar(&breaking{r: part(), err: errStore}); !errors.Is(err, errStore) || IsRefused(err) {
			t.Fatalf("cut at %d by an error: %v", cut, err)
		}
		if err := readTar(&breaking{r: part(), err: io.ErrUnexpectedEOF}); err == nil || IsRefused(err) {
			t.Fatalf("cut at %d by an unexpected end: %v", cut, err)
		}
		if err := readTar(part(), SourceSize(size)); err == nil || IsRefused(err) {
			t.Fatalf("cut at %d of a source of %d bytes: %v", cut, size, err)
		}
		if err := readTar(part()); !IsRefused(err) {
			t.Fatalf("an archive of %d bytes cut at %d, no size named: %v, want refused", size, cut, err)
		}
	}
}
