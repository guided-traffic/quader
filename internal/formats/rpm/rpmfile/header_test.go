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
	for _, c := range []struct {
		name       string
		store      []byte
		typ, count uint32
		step       uint32
		ok         bool
	}{
		{"one string of 1 KiB named by every entry", append(bytes.Repeat([]byte("a"), 1<<10), 0), typeString, 1, 0, false},
		{"one array of 1,000 empty strings named by every entry", make([]byte, n), typeStringArray, n, 0, false},
		{"one range of bytes named by every entry", make([]byte, n), typeBin, n, 0, false},
		{"a string of its own for every entry", bytes.Repeat([]byte("a\x00"), n), typeString, 1, 2, true},
	} {
		var index []byte
		for i := range uint32(n) {
			for _, v := range []uint32{5000 + i, c.typ, c.step * i, c.count} {
				index = binary.BigEndian.AppendUint32(index, v)
			}
		}
		h := &header{part: "header", entries: map[uint32]entry{}, store: c.store}
		err := h.readIndex(index)
		if c.ok != (err == nil) || err != nil && !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %v", c.name, err)
		}
		if h.walked > 2*uint64(len(c.store)) {
			t.Errorf("%s: walked %d bytes of a store of %d", c.name, h.walked, len(c.store))
		}
	}
}
