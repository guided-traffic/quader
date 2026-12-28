package symbols_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
	"github.com/guided-traffic/quader/internal/formats/nuget/symbols"
)

const (
	portableIndex = "497b72f6390a44fc878e5a2d63b6cc4bffffffff"
	windowsIndex  = "497b72f6390a44fc878e5a2d63b6cc4b72"
)

// TestR_NUGET_021_AnAssemblyNamesThePdbADebuggerAsksFor: the assembly a .NET 10 SDK built names the PDB of its symbol package, in the form
// the parser of the .pdb gives it; a crafted one names each PDB of its entries, a Windows PDB by its age.
func TestR_NUGET_021_AnAssemblyNamesThePdbADebuggerAsksFor(t *testing.T) {
	dll, err := os.ReadFile("testdata/Acme.Symbols.dll")
	if err != nil {
		t.Fatal(err)
	}
	snupkg, err := os.ReadFile("testdata/Acme.Symbols.1.0.0.snupkg")
	if err != nil {
		t.Fatal(err)
	}
	_, pdb := pdbOf(t, snupkg)
	id, err := symbols.Identify(context.Background(), bytes.NewReader(pdb), int64(len(pdb)))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		file []byte
		want []string
	}{
		{"the SDK's assembly", dll, []string{id.Index}},
		{"two entries", nugettest.Assembly(portableIndex, windowsIndex), []string{portableIndex, windowsIndex}},
	} {
		got, err := symbols.AssemblyIndexes(bytes.NewReader(c.file), int64(len(c.file)))
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s names %v (%v), want %v", c.name, got, err, c.want)
		}
	}
}

// largestRead fails a test whose reader asks for more than the bounds of the layout, whatever the file states.
type largestRead struct {
	r   io.ReaderAt
	max int
}

func (l *largestRead) ReadAt(p []byte, off int64) (int, error) {
	l.max = max(l.max, len(p))
	return l.r.ReadAt(p, off)
}

// TestR_NUGET_021_ABrokenAssemblyNamesNothing: a file that breaks the layout of a PE image names no PDB, with no error, no read outside the
// file and no buffer of a size the file states; an error of the reader is not the file's and is returned.
func TestR_NUGET_021_ABrokenAssemblyNamesNothing(t *testing.T) {
	const pe, optional, section, body = 64, 64 + 24, 64 + 24 + 224, 512
	good := nugettest.Assembly(portableIndex)
	set16 := func(off int, v uint16) []byte {
		c := slices.Clone(good)
		binary.LittleEndian.PutUint16(c[off:], v)
		return c
	}
	set32 := func(off int, v uint32) []byte {
		c := slices.Clone(good)
		binary.LittleEndian.PutUint32(c[off:], v)
		return c
	}
	for _, c := range []struct {
		name string
		file []byte
	}{
		{"an empty file", nil},
		{"a DOS header cut short", good[:40]},
		{"no PE file", []byte("this is a text that is longer than the header of a DOS program, which has 64 bytes")},
		{"the PE header outside the file", set32(60, 0xFFFFFFF0)},
		{"another signature", set16(pe, 0)},
		{"more sections than an image has", set16(pe+6, 0xFFFF)},
		{"a section table outside the file", set16(pe+6, 20)},
		{"an optional header without the directories", set16(pe+20, 96)},
		{"an unknown optional header", set16(optional, 0x107)},
		{"fewer directories than the debug directory's place", set32(optional+92, 6)},
		{"no debug directory", set32(optional+96+6*8+4, 0)},
		{"more debug entries than a build writes", set32(optional+96+6*8+4, 28*65)},
		{"a debug directory in no section", set32(optional+96+6*8, 0x9000)},
		{"a debug directory beyond its section", set32(section+16, 20)},
		{"a section outside the file", set32(section+20, 0xFFFFFFF0)},
		{"an entry of another type", set32(body+12, 16)},
		{"a record too short for a GUID and an age", set32(body+16, 23)},
		{"a record outside the file", set32(body+24, 0xFFFFFFF0)},
		{"a record of another signature", set32(body+28, 0x3031424e)},
		{"a record cut short by the file's end", good[:body+28+20]},
		{"a Windows PDB of the age kept for a Portable one", func() []byte {
			c := set16(body+10, 0)
			binary.LittleEndian.PutUint32(c[body+28+20:], 0xFFFFFFFF)
			return c
		}()},
	} {
		r := &largestRead{r: bytes.NewReader(c.file)}
		got, err := symbols.AssemblyIndexes(r, int64(len(c.file)))
		if err != nil || len(got) != 0 || r.max > 96*40 {
			t.Errorf("%s: names %v (%v), the largest read %d bytes", c.name, got, err, r.max)
		}
	}
	broken := errors.New("the disk")
	if _, err := symbols.AssemblyIndexes(failingAt{broken}, 4096); !errors.Is(err, broken) {
		t.Errorf("the reader's error: %v", err)
	}
}

type failingAt struct{ err error }

func (f failingAt) ReadAt([]byte, int64) (int, error) { return 0, f.err }
