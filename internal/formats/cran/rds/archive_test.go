package rds

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"reflect"
	"strconv"
	"testing"
)

// script writes a stream item by item as R does: a symbol in full where it is first named, a reference after that.
type script struct {
	items []any
	syms  map[string]int
}

func (s *script) put(items ...any) { s.items = append(s.items, items...) }

func (s *script) str(v string) { s.put(9|maskASCII<<levelShift, len(v), v) }

func (s *script) strs(vs ...string) {
	s.put(int(Character), len(vs))
	for _, v := range vs {
		s.str(v)
	}
}

func (s *script) sym(name string) {
	if i, seen := s.syms[name]; seen {
		s.put(i<<8 | sxpRef)
		return
	}
	if s.syms == nil {
		s.syms = map[string]int{}
	}
	s.syms[name] = len(s.syms) + 1
	s.put(int(Symbol))
	s.str(name)
}

func (s *script) doubles(fs ...float64) {
	s.put(int(Double), len(fs))
	for _, f := range fs {
		s.put(string(binary.BigEndian.AppendUint64(nil, math.Float64bits(f))))
	}
}

// altrep writes an ALTREP object up to its state.
func (s *script) altrep(class string, t Type) {
	s.put(sxpAltrep, sxpPair)
	s.sym(class)
	s.put(sxpPair)
	s.sym("base")
	s.put(sxpPair, int(Integer), 1, int(t), sxpNil)
}

// compact is the double vector 1, 2, …, n as R writes a sequence, in some 60 bytes whatever n is.
func (s *script) compact(n int) {
	s.altrep("compact_realseq", Double)
	s.doubles(float64(n), 1, 1)
	s.put(sxpNil)
}

// frame is a data frame of one archived file with the column mtime and a column of cells doubles that the archive does not keep.
func (s *script) frame(path string, cells int) {
	s.put(int(List)|flagObject|flagAttr, 2)
	s.doubles(1)
	s.compact(cells)
	for _, a := range []struct{ name, first, second string }{{"names", "mtime", "junk"}, {"class", "data.frame", ""}, {"row.names", path, ""}} {
		s.put(sxpPair | flagTag)
		s.sym(a.name)
		if a.second != "" {
			s.strs(a.first, a.second)
		} else {
			s.strs(a.first)
		}
	}
	s.put(sxpNil)
}

func (s *script) names(ns ...string) {
	s.put(sxpPair | flagTag)
	s.sym("names")
	s.strs(ns...)
	s.put(sxpNil)
}

func (s *script) bytes() []byte { return stream(s.items...) }

// till notes what a read is charged and refuses what passes its limit, when it has one.
type till struct{ paid, limit int64 }

var errRoom = errors.New("no room")

func (m *till) charge(n int64) error {
	if m.limit > 0 && m.paid+n > m.limit {
		return errRoom
	}
	m.paid += n
	return nil
}

// TestR_CRAN_018_AnArchiveIsReadFrameByFrame: an upstream's archive.rds is read one data frame at a time (Q-CRAN-121). What a read is
// charged is what it keeps and its largest frame, not the sum of the frames, and a compact sequence before it is built; the refusal of a
// charge ends the read. The files, and the bytes of their paths and their packages' names, have bounds of their own; a list R wrote through
// a wrapper reads as the list. Unit, milliseconds; streams of up to 20 KB.
func TestR_CRAN_018_AnArchiveIsReadFrameByFrame(t *testing.T) {
	const packages, cells = 100, 20_000
	var s script
	var names []string
	s.put(int(List)|flagAttr, packages)
	for i := range packages {
		n := "p" + strconv.Itoa(i)
		names = append(names, n)
		s.frame(n+"/"+n+"_1.0.tar.gz", cells)
	}
	s.names(names...)

	t.Run("frames that together hold hundreds of times the kept part are charged for the largest and the kept part", func(t *testing.T) {
		var m till
		a, err := ReadArchive(t.Context(), bytes.NewReader(s.bytes()), Limits{}, m.charge)
		if err != nil || len(a) != packages || a[99].Name != "p99" || a[99].Files[0].Path != "p99/p99_1.0.tar.gz" {
			t.Fatalf("read %d packages: %v", len(a), err)
		}
		if m.paid < 8*cells || m.paid > 8*cells+400*packages {
			t.Errorf("%d bytes charged for %d frames of %d bytes, want one of them and what is kept", m.paid, packages, 8*cells)
		}
	})
	t.Run("a compact sequence is charged before it is built, and the refusal of the charge is the read's error", func(t *testing.T) {
		var one script
		one.put(int(List)|flagAttr, 1)
		one.frame("p/p_1.0.tar.gz", 30<<20) // 240 MiB within the byte bound, in a stream of 400 bytes
		m := till{limit: 1 << 20}
		if _, err := ReadArchive(t.Context(), bytes.NewReader(one.bytes()), Limits{}, m.charge); !errors.Is(err, errRoom) || m.paid > 4<<10 {
			t.Errorf("%v after %d bytes, want the refusal of the sequence's charge", err, m.paid)
		}
	})
	t.Run("one file and one byte of the paths and names past their bounds are refused, the bounds themselves are read", func(t *testing.T) {
		archive := fixture(t, "archive.rds") // three files of 94 bytes of paths, two names of 17
		if _, err := readArchive(archive, Limits{Files: 3, TextBytes: 111}); err != nil {
			t.Errorf("an archive at its bounds: %v", err)
		}
		_, err := readArchive(archive, Limits{Files: 2})
		wantTooLarge(t, err, ErrFiles)
		for _, most := range []int64{93, 110} { // crossed by a path and by a name
			_, err = readArchive(archive, Limits{TextBytes: most})
			wantTooLarge(t, err, ErrText)
		}
	})
	t.Run("a wrapped list reads as the list, by the wrapper's names", func(t *testing.T) {
		var w script
		w.altrep("wrap_list", List)
		w.put(sxpPair, int(List)|flagAttr, 1)
		w.frame("p/p_1.0.tar.gz", 1)
		w.names("inner")
		w.put(int(Integer), 2, 0, 0)
		w.names("p")
		a, err := readArchive(w.bytes(), Limits{})
		if want := (Archive{{Name: "p", Files: []ArchivedFile{{Path: "p/p_1.0.tar.gz", Mode: 0o644, MTime: 1, CTime: 1, ATime: 1}}}}); err != nil ||
			!reflect.DeepEqual(a, want) {
			t.Errorf("read %+v %v, want %+v", a, err, want)
		}
	})
}

// TestR_CRAN_018_AnArchiveOfTheMostFilesIsWithinTheNodes: an archive of as many files as a read keeps, six a package as CRAN's has, is within
// its nodes too, each bound a thousandth of its default: the bound of the files is the one such an archive reaches (Q-CRAN-45670). Unit, 60 KB.
func TestR_CRAN_018_AnArchiveOfTheMostFilesIsWithinTheNodes(t *testing.T) {
	const each = 6
	d := DefaultLimits()
	lim := Limits{Files: d.Files / 1000, Nodes: d.Nodes / 1000}
	var written Archive
	for i := range lim.Files {
		if i%each == 0 {
			written = append(written, ArchivedPackage{Name: "p" + strconv.Itoa(i/each)})
		}
		p := &written[len(written)-1]
		p.Files = append(p.Files, ArchivedFile{Path: p.Name + "/" + p.Name + "_1." + strconv.Itoa(i%each) + ".tar.gz", Size: 1, Mode: 0o644})
	}
	v, err := written.Value()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Write(&out, v); err != nil {
		t.Fatal(err)
	}
	read, err := ReadArchive(t.Context(), &out, lim, nil)
	if err != nil || len(read) != len(written) {
		t.Errorf("an archive of %d files within %d nodes: %d of %d packages, %v", lim.Files, lim.Nodes, len(read), len(written), err)
	}
}
