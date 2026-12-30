package rpmfile

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

// SR-016: an index whose entries name the same bytes again and again is refused before they are walked more than twice, whether the
// entries are many strings or many arrays; entries that fill the store to its last byte pass.
func TestR_RPM_003_AnIndexWalksItsStoreAtMostTwice(t *testing.T) {
	const n = 1000
	first := func(uint32) uint32 { return 0 }
	own := func(i uint32) uint32 { return 2 * i }
	kib := append(bytes.Repeat([]byte("a"), 1<<10), 0)
	for _, c := range []struct {
		name       string
		store      []byte
		typ, count uint32
		at         func(i uint32) uint32
		ok         bool
	}{
		{"one string of 1 KiB named by every entry", kib, typeString, 1, first, false},
		{"one array of 1,000 empty strings named by every entry", make([]byte, n), typeStringArray, n, first, false},
		{"one range of bytes named by every entry", make([]byte, n), typeBin, n, first, false},
		{"a string of its own for every entry", bytes.Repeat([]byte("a\x00"), n), typeString, 1, own, true},
	} {
		h := &header{part: "header", entries: map[uint32]entry{}, store: c.store}
		h.walks(t, c.name, n, func(i uint32) entry { return entry{typ: c.typ, offset: c.at(i), count: c.count} }, func(i uint32) uint32 { return 5000 + i }, c.ok)
	}
	// One tag in 10,000 entries: the first's bytes are walked once, a repeated entry's own bytes within the same bound.
	same := func(uint32) uint32 { return 5000 }
	for _, c := range []struct {
		name  string
		store []byte
		at    func(i uint32) uint32
		ok    bool
	}{
		{"every entry at the first's data", kib, first, true},
		{"every entry with data of its own", bytes.Repeat([]byte("a\x00"), 10*n), own, true},
		{"every later entry at the second's data", bytes.Repeat(kib, 2), func(i uint32) uint32 { return min(i, 1) * 1025 }, false},
	} {
		h := &header{part: "header", entries: map[uint32]entry{}, store: c.store}
		h.walks(t, c.name, 10*n, func(i uint32) entry { return entry{typ: typeString, offset: c.at(i), count: 1} }, same, c.ok)
	}
}

// walks reads an index of n entries and holds what it walked to twice the store.
func (h *header) walks(t *testing.T, name string, n uint32, at func(i uint32) entry, tag func(i uint32) uint32, ok bool) {
	t.Helper()
	var index []byte
	for i := range n {
		e := at(i)
		for _, v := range []uint32{tag(i), e.typ, e.offset, e.count} {
			index = binary.BigEndian.AppendUint32(index, v)
		}
	}
	err := h.readIndex(index)
	if ok != (err == nil) || err != nil && !errors.Is(err, ErrMalformed) {
		t.Errorf("%s: %v", name, err)
	}
	if h.walked > 2*uint64(len(h.store)) {
		t.Errorf("%s: walked %d bytes of a store of %d", name, h.walked, len(h.store))
	}
}
