package nuget

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
)

// failingAt answers err for every read that begins at the offset at.
type failingAt struct {
	io.ReaderAt
	at  int64
	err error
}

func (f failingAt) ReadAt(p []byte, off int64) (int, error) {
	if off == f.at {
		return 0, f.err
	}
	return f.ReaderAt.ReadAt(p, off)
}

// R-NUGET-024, R-NUGET-005: a file of a stored package is read within the nuget.archive limits the package was accepted with, whether they
// are above the reader's defaults or below.
func TestR_NUGET_024_AStoredPackageIsOpenedWithinTheConfiguredLimits(t *testing.T) {
	pkg := archive(t, member{"icon.png", []byte("icon")}, member{"lib/a.dll", []byte("a")}, member{"lib/b.dll", []byte("b")})
	for _, c := range []struct {
		name string
		lim  nupkg.Limits
		read bool
	}{
		{"as many entries as are allowed", nupkg.Limits{MaxEntries: 4}, true},
		{"more entries than are allowed", nupkg.Limits{MaxEntries: 3}, false},
		{"more bytes than are allowed", nupkg.Limits{MaxUncompressedBytes: 10}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := &Store{o: Options{Blobs: &indexing{stored: map[byte]io.ReaderAt{1: bytes.NewReader(pkg)}}, Limits: c.lim}}
			icon, err := s.EmbeddedFile(context.Background(), []byte{1}, int64(len(pkg)), "icon.png", 100)
			if err != nil || (string(icon) == "icon") != c.read {
				t.Errorf("the icon reads %q, %v, want it read: %v", icon, err, c.read)
			}
			spec, err := s.StoredNuspec(context.Background(), []byte{1}, int64(len(pkg)), 100)
			if err != nil || (string(spec) == "<package/>") != c.read {
				t.Errorf("the .nuspec reads %q, %v, want it read: %v", spec, err, c.read)
			}
		})
	}
}

// R-NUGET-024: an object store that fails while the package is opened or its file is read is an error, never a package without the file.
func TestR_NUGET_024_AFailingObjectStoreIsNoMissingFile(t *testing.T) {
	pkg := archive(t, member{"icon.png", bytes.Repeat([]byte("icon"), 10)})
	down := errors.New("the object store does not answer")
	entry := int64(bytes.Index(pkg, []byte("icon.png"))) - 30
	for name, at := range map[string]int64{"the end record": 0, "a local header": entry, "a local header's name": entry + 30} {
		t.Run(name, func(t *testing.T) {
			s := &Store{o: Options{Blobs: &indexing{stored: map[byte]io.ReaderAt{1: failingAt{bytes.NewReader(pkg), at, down}}}}}
			if b, err := s.EmbeddedFile(context.Background(), []byte{1}, int64(len(pkg)), "icon.png", 100); !errors.Is(err, down) {
				t.Errorf("the icon reads %q, %v, want the failure", b, err)
			}
			if b, err := s.StoredNuspec(context.Background(), []byte{1}, int64(len(pkg)), 100); !errors.Is(err, down) {
				t.Errorf("the .nuspec reads %q, %v, want the failure", b, err)
			}
		})
	}
}
