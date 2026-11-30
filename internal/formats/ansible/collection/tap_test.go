package collection_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection/collectiontest"
)

type recordingTap struct {
	max   int64
	wants string
	took  map[string]string
	// sizes are the sizes Wants was told, spare the bytes a taken slice had beyond its length.
	sizes map[string]int64
	spare int
}

func (t *recordingTap) Wants(path string, size int64) (int64, bool) {
	if t.sizes != nil {
		t.sizes[path] = size
	}
	return t.max, strings.HasSuffix(path, t.wants)
}

func (t *recordingTap) Take(path string, body []byte) {
	t.took[path] = string(body)
	t.spare += cap(body) - len(body)
}

// TestR_ANS_034_TheTapSeesTheFirstBytesOfAWantedMember: the reader hands a tap the first bytes of the members it wants, cut at the bound
// it named, and the digests of the archive stay complete, so the archive is accepted as it is without a tap.
func TestR_ANS_034_TheTapSeesTheFirstBytesOfAWantedMember(t *testing.T) {
	s := spec()
	s.Files["docs/long.md"] = strings.Repeat("0123456789", 100)
	data := collectiontest.Build(s)
	tap := &recordingTap{max: 25, wants: ".md", took: map[string]string{}}
	a, err := collection.ReadArchive(context.Background(), bytes.NewReader(data), collection.DefaultLimits(), collection.WithTap(tap))
	if err != nil {
		t.Fatal(err)
	}
	if got := tap.took["docs/long.md"]; got != strings.Repeat("0123456789", 100)[:25] {
		t.Errorf("docs/long.md = %q, want its first 25 bytes", got)
	}
	if got := tap.took["README.md"]; got != "# tools\n" {
		t.Errorf("README.md = %q", got)
	}
	if _, ok := tap.took["plugins/modules/x.py"]; ok {
		t.Error("the tap received a member it did not want")
	}
	plain, err := read(t, data)
	if err != nil || plain.Files != a.Files {
		t.Errorf("without a tap: %v, %d files, with one %d", err, plain.Files, a.Files)
	}
	if _, err := collection.ReadArchive(context.Background(), bytes.NewReader(data), collection.DefaultLimits(), collection.WithTap(nil)); err != nil {
		t.Errorf("a nil tap: %v", err)
	}
}

// TestR_ANS_034_ATapIsToldTheSizeAndKeepsAnExactSlice: the tap learns a member's declared size before a byte is read, so it can count what it
// will keep, and the slice it receives has no room beyond what it holds, whether the member was cut or not; what the reader and the tap
// keep together is the one bound of an ingest (R-ARCH-028). Bytes, milliseconds.
func TestR_ANS_034_ATapIsToldTheSizeAndKeepsAnExactSlice(t *testing.T) {
	s := spec()
	s.Files["docs/long.md"] = strings.Repeat("0123456789", 100)
	tap := &recordingTap{max: 25, wants: ".md", took: map[string]string{}, sizes: map[string]int64{}}
	if _, err := collection.ReadArchive(context.Background(), bytes.NewReader(collectiontest.Build(s)), collection.DefaultLimits(), collection.WithTap(tap)); err != nil {
		t.Fatal(err)
	}
	if tap.sizes["docs/long.md"] != 1000 || tap.sizes["README.md"] != int64(len("# tools\n")) || tap.spare != 0 {
		t.Fatalf("sizes %v, %d spare bytes", tap.sizes, tap.spare)
	}
	lim := collection.DefaultLimits()
	if got := collection.TapBytes(lim) + collection.MaxManifestBytes + collection.MaxFilesBytes + collection.MaxRuntimeBytes; got != lim.UncompressedBytes {
		t.Fatalf("the reader and its tap keep %d bytes, the bound of an ingest is %d", got, lim.UncompressedBytes)
	}
}
