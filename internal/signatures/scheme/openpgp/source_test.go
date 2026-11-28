package openpgp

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

// cutBlobs serves one archive whose stream ends after cut bytes: with err, or cleanly when err is io.EOF.
type cutBlobs struct {
	data []byte
	cut  int64
	err  error
}

func (b cutBlobs) Content(context.Context, [32]byte) (scheme.Content, error) { return b, nil }
func (b cutBlobs) Size() int64                                               { return int64(len(b.data)) }
func (b cutBlobs) Bytes(int64) ([]byte, error)                               { return b.data, nil }
func (b cutBlobs) ReaderAt() (io.ReaderAt, error)                            { return bytes.NewReader(b.data), nil }

func (b cutBlobs) Reader() (io.ReadCloser, error) {
	return io.NopCloser(io.MultiReader(io.LimitReader(bytes.NewReader(b.data), b.cut), errReader{b.err})), nil
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

// A stream of the object store that breaks off inside a collection archive is a check that could not run and is tried again, never a
// malformed signature; an archive that is itself cut short stays malformed (artifact-signatures.md H-1203).
func TestR_SIG_031_AStoreThatBreaksOffInsideACollectionIsTriedAgain(t *testing.T) {
	plugin := []byte("def run(): pass\n")
	archive := buildCollection(t, plugin, sha256Hex(plugin)).archive
	in := func(b cutBlobs) scheme.Input {
		return scheme.Input{ContentBlob: sha256.Sum256(archive), Blobs: b, Limits: scheme.DefaultLimits()}
	}
	if _, err := readCollection(context.Background(), in(cutBlobs{data: archive, cut: int64(len(archive)), err: io.EOF})); err != nil {
		t.Fatalf("the whole archive: %v", err)
	}
	for cut := int64(0); cut < int64(len(archive)); cut += 11 {
		for _, cause := range []error{errStore, io.ErrUnexpectedEOF, io.EOF} {
			if _, err := readCollection(context.Background(), in(cutBlobs{data: archive, cut: cut, err: cause})); !errors.Is(err, scheme.ErrTransient) {
				t.Fatalf("cut at %d of %d with %v: %v, want a check that could not run", cut, len(archive), cause, err)
			}
		}
	}
	short := archive[:len(archive)/2]
	if _, err := readCollection(context.Background(), in(cutBlobs{data: short, cut: int64(len(short)), err: io.EOF})); err == nil ||
		errors.Is(err, scheme.ErrTransient) {
		t.Fatalf("an archive stored cut short: %v, want malformed", err)
	}
}
