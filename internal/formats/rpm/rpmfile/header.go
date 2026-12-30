package rpmfile

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"iter"
	"slices"
)

// The data types of an index entry (rpm's rpmTagType).
const (
	typeChar        = 1
	typeInt8        = 2
	typeInt16       = 3
	typeInt32       = 4
	typeInt64       = 5
	typeString      = 6
	typeBin         = 7
	typeStringArray = 8
	typeI18NString  = 9
)

const headerMagic = "\x8e\xad\xe8\x01"

// The region tags (HEADERIMAGE, HEADERSIGNATURES, HEADERIMMUTABLE): they say where a part of the header ends and are no value of it.
const (
	firstRegionTag = 61
	lastRegionTag  = 63
)

// entry is one index entry of a header: its type, the offset of its data in the store and its count.
type entry struct {
	typ, offset, count uint32
	// end is the offset just past the entry's data, computed and checked against the store when the header is read.
	end uint32
}

// header is a header structure of rpm (the signature header or the header): its entries by tag and its data store.
type header struct {
	part    string
	entries map[uint32]entry
	store   []byte
	// walked is the sum of the checked entries' data, in bytes: what readIndex has walked of the store.
	walked uint64
}

// readHeader reads one header structure from r: the 16 bytes of its intro, the index and the data store, refusing a header whose
// declared size passes maxBytes before it reads or allocates anything of it. charge, when set, takes the declared size before that. It
// returns the header and the bytes it took.
func readHeader(r io.Reader, part string, maxBytes int64, charge func(n int64) error) (*header, int64, error) {
	var intro [16]byte
	if err := readFull(r, intro[:], part); err != nil {
		return nil, 0, err
	}
	if string(intro[:4]) != headerMagic {
		return nil, 0, malformed(part, "the magic is not that of an rpm header")
	}
	nindex := uint64(binary.BigEndian.Uint32(intro[8:12]))
	hsize := uint64(binary.BigEndian.Uint32(intro[12:16]))
	if nindex == 0 {
		return nil, 0, malformed(part, "the header has no index entries")
	}
	if nindex > MaxIndexEntries {
		return nil, 0, malformed(part, fmt.Sprintf("the header declares %d index entries, more than %d", nindex, MaxIndexEntries))
	}
	total := 16 + 16*nindex + hsize
	if total > uint64(maxBytes) { //nolint:gosec // G115: maxBytes is one of the package's positive constants
		return nil, 0, malformed(part, fmt.Sprintf("the header declares %d bytes, more than %d", total, maxBytes))
	}
	if charge != nil {
		if err := charge(int64(total)); err != nil { //nolint:gosec // G115: total is at most maxBytes
			return nil, 0, err
		}
	}
	buf, err := readN(r, int64(total-16), part) //nolint:gosec // G115: total is at most maxBytes
	if err != nil {
		return nil, 0, err
	}
	h := &header{part: part, entries: make(map[uint32]entry, nindex), store: buf[16*nindex:]}
	if err := h.readIndex(buf[:16*nindex]); err != nil {
		return nil, 0, err
	}
	return h, int64(total), nil //nolint:gosec // G115: total is at most maxBytes
}

// readIndex checks the entries of index and keeps them by tag. Entries that do not overlap can never hold more data than the store has,
// so it refuses the entry that takes their sum past it: it walks less than twice the store, whatever the index names.
//
// An entry that repeats an earlier one of its tag, its type, its count and the bytes of its data, is read once: no reader finds two
// values in it. It names the first's data, or it has data of its own, which are checked, walked and kept apart from every other entry's.
// A tag with two values and a region tag that stands twice are refused (Q-RPM-60580).
func (h *header) readIndex(index []byte) error {
	var repeated []entry
	for raw := range slices.Chunk(index, 16) {
		tag := binary.BigEndian.Uint32(raw[0:4])
		e := entry{typ: binary.BigEndian.Uint32(raw[4:8]), offset: binary.BigEndian.Uint32(raw[8:12]), count: binary.BigEndian.Uint32(raw[12:16])}
		first, again := h.entries[tag]
		if again && tag >= firstRegionTag && tag <= lastRegionTag {
			return malformed(h.part, fmt.Sprintf("the region tag %d is in the index twice", tag))
		}
		if again && (e.typ != first.typ || e.count != first.count) {
			return h.twoValues(tag)
		}
		if again && e.offset == first.offset {
			continue
		}
		end, err := h.check(tag, e)
		if err != nil {
			return malformed(h.part, fmt.Sprintf("the tag %d: %s", tag, err))
		}
		e.end = end
		if h.walked += uint64(end - e.offset); h.walked > uint64(len(h.store)) {
			return h.overlap()
		}
		switch {
		case !again:
			h.entries[tag] = e
		case bytes.Equal(h.store[e.offset:e.end], h.store[first.offset:first.end]):
			repeated = append(repeated, e)
		default:
			return h.twoValues(tag)
		}
	}
	return h.checkOverlap(repeated)
}

func (h *header) twoValues(tag uint32) error {
	return malformed(h.part, fmt.Sprintf("the tag %d is in the index twice with different content", tag))
}

// check holds one entry to its type: a known type, a count of at least one, an offset aligned as rpm aligns the type and data that
// end inside the store; a string ended by a NUL and, but for a script's text, at most MaxStringBytes long. It returns the offset past
// the entry's data.
func (h *header) check(tag uint32, e entry) (uint32, error) {
	size := uint64(len(h.store))
	off := uint64(e.offset)
	if e.count == 0 {
		return 0, errors.New("the count is 0")
	}
	if e.count > MaxIndexEntries && e.typ != typeBin {
		return 0, fmt.Errorf("the count is larger than %d", MaxIndexEntries)
	}
	if off > size {
		return 0, errors.New("the offset is outside the data store")
	}
	var width uint64
	switch e.typ {
	case typeChar, typeInt8, typeBin:
		width = 1
	case typeInt16:
		width = 2
	case typeInt32:
		width = 4
	case typeInt64:
		width = 8
	case typeString, typeStringArray, typeI18NString:
		if e.typ == typeString && e.count != 1 {
			return 0, errors.New("a string has a count other than 1")
		}
		longest := uint64(MaxStringBytes)
		if isScriptText(tag) {
			longest = size
		}
		return h.checkStrings(off, uint64(e.count), longest)
	default:
		return 0, fmt.Errorf("the type %d is not one of rpm's", e.typ)
	}
	if off%width != 0 {
		return 0, errors.New("the offset is not aligned for its type")
	}
	end := off + width*uint64(e.count)
	if end > size {
		return 0, errors.New("the data run past the data store")
	}
	return uint32(end), nil //nolint:gosec // G115: end is at most the store's size, which fits 32 bits
}

// checkStrings walks count NUL-ended strings from off, each at most longest bytes long.
func (h *header) checkStrings(off, count, longest uint64) (uint32, error) {
	size := uint64(len(h.store))
	if count > size-off {
		return 0, errors.New("the count of strings is larger than the data store left")
	}
	for range count {
		rest := h.store[off:]
		if uint64(len(rest)) > longest+1 {
			rest = rest[:longest+1]
		}
		n := bytes.IndexByte(rest, 0)
		if n < 0 {
			if uint64(len(rest)) > longest {
				return 0, fmt.Errorf("a string is longer than %d bytes", longest)
			}
			return 0, errors.New("a string runs past the data store")
		}
		off += uint64(n) + 1
	}
	return uint32(off), nil //nolint:gosec // G115: off is at most the store's size
}

// checkOverlap refuses entries whose data overlap, those of a repeated entry included: a string that runs into another entry's data
// would read differently in another reader.
func (h *header) checkOverlap(repeated []entry) error {
	spans := make([][2]uint32, 0, len(h.entries)+len(repeated))
	for _, e := range repeated {
		spans = append(spans, [2]uint32{e.offset, e.end})
	}
	for _, e := range h.entries {
		spans = append(spans, [2]uint32{e.offset, e.end})
	}
	slices.SortFunc(spans, func(a, b [2]uint32) int { return cmp.Compare(a[0], b[0]) })
	for i := 1; i < len(spans); i++ {
		if spans[i][0] < spans[i-1][1] {
			return h.overlap()
		}
	}
	return nil
}

func (h *header) overlap() error { return malformed(h.part, "the data of two tags overlap") }

// listCost is what the values of the header take once read beside their bytes: a string's slot in the list it is read into and in the
// dependency or file made of it, a number's as well. A header of 28 MiB that is all empty strings reads into 400 MiB (Q-RPM-207).
func (h *header) listCost() int64 {
	var n int64
	for _, e := range h.entries {
		switch e.typ {
		case typeStringArray:
			n += 2 * 16 * int64(e.count)
		case typeInt16, typeInt32, typeInt64:
			n += 2 * 8 * int64(e.count)
		}
	}
	return n
}

// has reports whether the header holds tag.
func (h *header) has(tag uint32) bool {
	_, ok := h.entries[tag]
	return ok
}

// typed returns tag's entry when the header holds it with one of the types rpmtag.h declares for it, and an error when it holds it
// with another.
func (h *header) typed(tag uint32, types ...uint32) (entry, bool, error) {
	e, ok := h.entries[tag]
	if !ok {
		return entry{}, false, nil
	}
	for _, t := range types {
		if e.typ == t {
			return e, true, nil
		}
	}
	return entry{}, false, malformed(h.part, fmt.Sprintf("the tag %d has the type %d, not the type rpm declares", tag, e.typ))
}

// views yields the strings of a STRING, STRING_ARRAY or I18NSTRING entry as they lie in the store, not copied.
func (h *header) views(e entry) iter.Seq[[]byte] {
	return func(yield func([]byte) bool) {
		off := e.offset
		for range e.count {
			n := uint32(bytes.IndexByte(h.store[off:], 0)) //nolint:gosec // G115: check found the NUL inside the store
			if !yield(h.store[off : off+n]) {
				return
			}
			off += n + 1
		}
	}
}

// strs returns copies of the strings of a STRING, STRING_ARRAY or I18NSTRING entry.
func (h *header) strs(e entry) []string {
	out := make([]string, 0, e.count)
	for b := range h.views(e) {
		out = append(out, string(b))
	}
	return out
}

// str returns the string of tag: a STRING, or the first (untranslated) string of an I18NSTRING when i18n is set.
func (h *header) str(tag uint32, i18n bool) (string, error) {
	types := []uint32{typeString}
	if i18n {
		types = append(types, typeI18NString)
	}
	e, ok, err := h.typed(tag, types...)
	if !ok {
		return "", err
	}
	return h.strs(entry{typ: e.typ, offset: e.offset, count: 1})[0], nil
}

// strArray returns the strings of a STRING_ARRAY tag.
func (h *header) strArray(tag uint32) ([]string, error) {
	e, ok, err := h.typed(tag, typeStringArray)
	if !ok {
		return nil, err
	}
	return h.strs(e), nil
}

// ints returns the numbers of an INT16, INT32 or INT64 tag of one of the given types.
func (h *header) ints(tag uint32, types ...uint32) ([]uint64, error) {
	e, ok, err := h.typed(tag, types...)
	if !ok {
		return nil, err
	}
	out := make([]uint64, e.count)
	for i := range out {
		switch e.typ {
		case typeInt16:
			out[i] = uint64(binary.BigEndian.Uint16(h.store[e.offset+2*uint32(i):])) //nolint:gosec // G115: i < count
		case typeInt32:
			out[i] = uint64(binary.BigEndian.Uint32(h.store[e.offset+4*uint32(i):])) //nolint:gosec // G115: i < count
		default:
			out[i] = binary.BigEndian.Uint64(h.store[e.offset+8*uint32(i):]) //nolint:gosec // G115: i < count
		}
	}
	return out, nil
}

// number returns the first number of an integer tag and whether the header holds it.
func (h *header) number(tag uint32, types ...uint32) (uint64, bool, error) {
	n, err := h.ints(tag, types...)
	if err != nil || len(n) == 0 {
		return 0, false, err
	}
	return n[0], true, nil
}

// bin returns the bytes of a BIN tag.
func (h *header) bin(tag uint32) ([]byte, error) {
	e, ok, err := h.typed(tag, typeBin)
	if !ok {
		return nil, err
	}
	return bytes.Clone(h.store[e.offset:e.end]), nil
}

// readN reads n bytes into a buffer that grows with what arrives, so a short file that declares a large header costs what it holds.
func readN(r io.Reader, n int64, part string) ([]byte, error) {
	var buf bytes.Buffer
	buf.Grow(int(min(n, 64<<10)))
	if _, err := io.CopyN(&buf, r, n); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, malformed(part, "the file ends inside it")
		}
		return nil, err
	}
	return buf.Bytes(), nil
}

func readFull(r io.Reader, p []byte, part string) error {
	if _, err := io.ReadFull(r, p); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return malformed(part, "the file ends inside it")
		}
		return err
	}
	return nil
}
