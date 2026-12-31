package marshal

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The expected bytes are Ruby 4.0.10's Marshal.dump of the gems of ../gemfile/testdata (testdata/README.md).

var gems = []string{"quaderdemo-0.1.0", "quaderdemo-0.2.0.rc1-x86_64-linux", "quaderdemo-0.3.0", "Acme_Tools-1.0"}

func spec(t *testing.T, full string) gemfile.Spec {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "gemfile", "testdata", full+".gem"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gemfile.Read(context.Background(), f, untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	return g.Spec
}

func inflate(t *testing.T, name string, open func(io.Reader) (io.ReadCloser, error)) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	r, err := open(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func unzlib(r io.Reader) (io.ReadCloser, error) { return zlib.NewReader(r) }
func gunzip(r io.Reader) (io.ReadCloser, error) { return gzip.NewReader(r) }

// same fails with the first byte where got and want part.
func same(t *testing.T, what string, got, want []byte) {
	t.Helper()
	if bytes.Equal(got, want) {
		return
	}
	i := 0
	for i < len(got) && i < len(want) && got[i] == want[i] {
		i++
	}
	from := max(0, i-16)
	t.Fatalf("%s parts at byte %d of %d (Ruby %d):\n got %s\nwant %s", what, i, len(got), len(want),
		hex.EncodeToString(got[from:min(len(got), i+24)]), hex.EncodeToString(want[from:min(len(want), i+24)]))
}

func TestR_GEMS_006_TheRZOfAVersionIsRubys(t *testing.T) {
	for _, full := range gems {
		t.Run(full, func(t *testing.T) {
			s := spec(t, full)
			same(t, full+".gemspec.rz", DumpSpec(s), inflate(t, full+".gemspec.rz", unzlib))
			r, err := zlib.NewReader(bytes.NewReader(SpecRZ(s)))
			if err != nil {
				t.Fatal(err)
			}
			got, _ := io.ReadAll(r)
			same(t, "SpecRZ inflated", got, DumpSpec(s))
		})
	}
}

func TestR_GEMS_006_TheSpecsFilesAreRubys(t *testing.T) {
	var release, pre []Tuple
	for _, full := range []string{"Acme_Tools-1.0", "quaderdemo-0.1.0", "quaderdemo-0.2.0.rc1-x86_64-linux"} {
		s := spec(t, full)
		tuple := Tuple{Name: s.Name, Version: s.Version, Platform: s.Platform}
		if s.Version.Prerelease() {
			pre = append(pre, tuple)
		} else {
			release = append(release, tuple)
		}
	}
	for file, tuples := range map[string][]Tuple{"specs.4.8.gz": release, "latest_specs.4.8.gz": release, "prerelease_specs.4.8.gz": pre} {
		same(t, file, DumpSpecs(tuples), inflate(t, file, gunzip))
		r, err := gzip.NewReader(bytes.NewReader(SpecsGz(tuples)))
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(r)
		same(t, "SpecsGz inflated", got, DumpSpecs(tuples))
	}
}

func TestR_GEMS_006_ObjectsMetAgainAreLinked(t *testing.T) {
	v := gemver.MustParse("1.0")
	got := DumpSpecs([]Tuple{{"a", v, "ruby"}, {"a", gemver.MustParse("1.0"), "ruby"}, {"b", gemver.MustParse("2.0"), "java"}})
	// Objects: 0 the list, 1 a tuple, 2 "a", 3 the Gem::Version, 4 its array, 5 "1.0", 6 "ruby", 7 the second tuple, whose three
	// entries are links to 2, 3 and 6 (written n+5).
	if !bytes.Contains(got, []byte{0x5b, 0x08, '@', 0x07, '@', 0x08, '@', 0x0b}) {
		t.Fatalf("the second tuple is not three links: %x", got)
	}
	for _, n := range []int64{0, 1, 122, 123, 255, 256, 65535, 65536, -1, -123, -124, -256, -257, 1 << 30} {
		e := newEncoder()
		e.long(n)
		if back := readLong(e.bytes()[2:]); back != n {
			t.Errorf("long(%d) reads back as %d: %x", n, back, e.bytes()[2:])
		}
	}
}

// TestR_GEMS_006_ASpecsFileIsWrittenTupleByTuple: the writer's dump is the one its tuples make at once, in parts, with a name, a version and a
// platform shared across gems; a list of none is an empty list; a count that is not the number of tuples is an error, not a file.
func TestR_GEMS_006_ASpecsFileIsWrittenTupleByTuple(t *testing.T) {
	var tuples []Tuple
	for i := range 3_000 {
		tuples = append(tuples, Tuple{"gem" + strconv.Itoa(i/3), gemver.MustParse("1." + strconv.Itoa(i%40)), []string{"ruby", "java"}[i%2]})
	}
	var parts partsWriter
	w := NewSpecsWriter(&parts)
	w.Begin(len(tuples))
	for _, x := range tuples {
		if err := w.Add(x); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Add(tuples[0]); err == nil {
		t.Error("a tuple past the count was taken")
	}
	if err := w.End(); err != nil {
		t.Fatal(err)
	}
	// The object numbers follow the tuples: a list, and per tuple its array, with four objects for a new version, one for a new text.
	if w.Kept() != 1_000+40+2 || w.e.objects != 1+3_000+1_000+3*40+2 || parts.n < 2 {
		t.Errorf("%d texts kept, %d objects, %d parts", w.Kept(), w.e.objects, parts.n)
	}
	same(t, "the parts", parts.Bytes(), DumpSpecs(tuples))
	same(t, "an empty list", DumpSpecs(nil), []byte{4, 8, '[', 0})

	short := NewSpecsWriter(io.Discard)
	short.Begin(2)
	if err := errors.Join(short.Add(tuples[0]), short.End()); err == nil {
		t.Error("a list of fewer tuples than it was begun with was ended")
	}
}

// partsWriter counts the writes it takes.
type partsWriter struct {
	bytes.Buffer
	n int
}

func (w *partsWriter) Write(p []byte) (int, error) { w.n++; return w.Buffer.Write(p) }

// readLong is marshal.c's r_long, to check long against.
func readLong(b []byte) int64 {
	c := int64(int8(b[0]))
	switch {
	case c == 0:
		return 0
	case c > 0 && c > 4:
		return c - 5
	case c < 0 && c < -4:
		return c + 5
	case c > 0:
		var x int64
		for i := range c {
			x |= int64(b[1+i]) << (8 * i)
		}
		return x
	}
	x := int64(-1)
	for i := range -c {
		x &= ^(0xff << (8 * i))
		x |= int64(b[1+i]) << (8 * i)
	}
	return x
}
