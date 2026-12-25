package untrusted

import (
	"bytes"
	"context"
	"hash/crc32"
	"math"
	"testing"
)

// localSizes is one stored member whose directory states size bytes, twice, and whose local header states what a case gives it.
type localSizes struct {
	flags        uint16
	csize, usize uint32
	extra        []byte
}

const localMember = "member.txt"

func (l localSizes) archive(body []byte) []byte {
	b := le.AppendUint32(nil, sigLocal)
	b = le.AppendUint16(b, 45)
	b = le.AppendUint16(b, l.flags)
	b = append(b, make([]byte, 6)...) // stored, no time
	b = le.AppendUint32(b, crc32.ChecksumIEEE(body))
	b = le.AppendUint32(le.AppendUint32(b, l.csize), l.usize)
	b = le.AppendUint16(le.AppendUint16(b, uint16(len(localMember))), uint16(len(l.extra)))
	b = append(append(append(b, localMember...), l.extra...), body...)
	if l.flags&0x8 != 0 { // the data descriptor
		b = le.AppendUint32(le.AppendUint32(b, 0x08074b50), crc32.ChecksumIEEE(body))
		b = le.AppendUint32(le.AppendUint32(b, uint32(len(body))), uint32(len(body)))
	}
	at := len(b)
	b = le.AppendUint32(b, sigCentral)
	b = le.AppendUint16(le.AppendUint16(b, 45), 45)
	b = le.AppendUint16(b, l.flags)
	b = append(b, make([]byte, 6)...)
	b = le.AppendUint32(b, crc32.ChecksumIEEE(body))
	b = le.AppendUint32(le.AppendUint32(b, uint32(len(body))), uint32(len(body)))
	b = le.AppendUint16(b, uint16(len(localMember)))
	b = append(b, make([]byte, 16)...) // no extra field, no comment, the first disk, no attributes, offset 0
	b = append(b, localMember...)
	return endRecordOf(b, 1, uint32(len(b)-at), uint32(at), 0)
}

// zip64Sizes is the zip64 field of a local header.
func zip64Sizes(usize, csize uint64) []byte {
	b := le.AppendUint16(le.AppendUint16(nil, 0x0001), 16)
	return le.AppendUint64(le.AppendUint64(b, usize), csize)
}

// R-ARCH-028: a member has one size. What its local header states, in its own fields or in the zip64 field, is what the directory states;
// a header written before the size was known (a data descriptor follows the content) states none.
func TestR_ARCH_028_AZipMemberHasOneSize(t *testing.T) {
	body := []byte("the content of the member")
	const (
		later = 0x8 // the sizes follow the content
		ones  = math.MaxUint32
	)
	n := uint32(len(body))
	for _, c := range []struct {
		name  string
		local localSizes
		read  bool
	}{
		{"the directory's", localSizes{csize: n, usize: n}, true},
		{"the directory's, in the zip64 field", localSizes{csize: ones, usize: ones, extra: zip64Sizes(uint64(n), uint64(n))}, true},
		{"none yet", localSizes{flags: later}, true},
		{"none yet, in the zip64 field", localSizes{flags: later, csize: ones, usize: ones, extra: zip64Sizes(0, 0)}, true},
		{"the content's alone, the compressed one not yet", localSizes{flags: later, usize: n}, true},
		{"another compressed size", localSizes{csize: n - 1, usize: n}, false},
		{"another size", localSizes{csize: n, usize: n - 1}, false},
		{"another size in the zip64 field", localSizes{csize: ones, usize: ones, extra: zip64Sizes(uint64(n), uint64(n)-1)}, false},
		{"another size though one follows", localSizes{flags: later, csize: n - 1, usize: n - 1}, false},
		{"no size though none follows", localSizes{}, false},
		{"the zip64 field named and missing", localSizes{csize: ones, usize: ones}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := c.local.archive(body)
			z, err := NewZip(context.Background(), bytes.NewReader(data), int64(len(data)), Limits{})
			if !c.read {
				if !IsRefused(err) {
					t.Fatalf("answered %v, want refused", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got, err := z.ReadEntry(z.Entries()[0], 0); err != nil || !bytes.Equal(got, body) {
				t.Fatalf("read %q, %v", got, err)
			}
		})
	}
}
