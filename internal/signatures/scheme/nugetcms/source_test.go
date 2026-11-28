package nugetcms

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/signatures/scheme"
)

var errStore = errors.New("the object store broke off")

// breakingBlobs serves one package whose ReaderAt fails on its call number fail: with errStore, or with a short read for io.EOF.
type breakingBlobs struct {
	data  []byte
	fail  int
	err   error
	calls int
}

func (b *breakingBlobs) Content(context.Context, [32]byte) (scheme.Content, error) { return b, nil }
func (b *breakingBlobs) Size() int64                                               { return int64(len(b.data)) }
func (b *breakingBlobs) Bytes(int64) ([]byte, error)                               { return b.data, nil }
func (b *breakingBlobs) Reader() (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(b.data)), nil
}
func (b *breakingBlobs) ReaderAt() (io.ReaderAt, error) { return b, nil }

func (b *breakingBlobs) ReadAt(p []byte, off int64) (int, error) {
	b.calls++
	if b.calls == b.fail {
		if errors.Is(b.err, io.EOF) {
			n, _ := bytes.NewReader(b.data).ReadAt(p[:len(p)/2], off)
			return n, io.EOF
		}
		return 0, b.err
	}
	return bytes.NewReader(b.data).ReadAt(p, off)
}

// A read of the object store that breaks off inside the package, in the signature entry's read or in the hash of the unsigned bytes, is
// a check that could not run and is tried again, never a malformed or an invalid signature (artifact-signatures.md H-1203).
func TestR_SIG_006_AStoreThatBreaksOffInsideAPackageIsTriedAgain(t *testing.T) {
	pkg := insertEntry(t, unsignedPackage(t), 1, signatureEntry, []byte("a signature of some bytes"))
	in := func(b *breakingBlobs) scheme.Input {
		return scheme.Input{ItemBlob: sha256.Sum256(pkg), Locator: signatureLocator, Blobs: b, Limits: scheme.DefaultLimits()}
	}
	reads := map[string]func(scheme.Input) error{
		"the signature entry": func(i scheme.Input) error { _, err := signatureBytes(context.Background(), i); return err },
		"the unsigned bytes":  func(i scheme.Input) error { return hashUnsigned(context.Background(), i, i.ItemBlob, sha256.New()) },
	}
	for name, read := range reads {
		whole := &breakingBlobs{data: pkg}
		if err := read(in(whole)); err != nil {
			t.Fatalf("%s of the whole package: %v", name, err)
		}
		for _, cause := range []error{errStore, io.EOF} {
			for n := 1; n <= whole.calls; n++ {
				if err := read(in(&breakingBlobs{data: pkg, fail: n, err: cause})); !errors.Is(err, scheme.ErrTransient) {
					t.Fatalf("%s, call %d of %d fails with %v: %v, want a check that could not run", name, n, whole.calls, cause, err)
				}
			}
		}
	}
}
