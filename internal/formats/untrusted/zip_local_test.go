package untrusted

import (
	"bytes"
	"compress/flate"
	"context"
	"hash/crc32"
	"math"
	"strings"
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
	m := saidTwice{flags: l.flags, recordFlags: l.flags, csize: l.csize, usize: l.usize, extra: l.extra, data: body, body: body}
	if l.flags&0x8 != 0 {
		n := uint32(len(body))
		m.after = descriptor32(crc32.ChecksumIEEE(body), n, n)
	}
	return m.archive()
}

// saidTwice is one member of an archive with what its local header, its directory record and the bytes behind its data state. The record
// always states the checksum and the length of body and the length of data.
type saidTwice struct {
	flags, recordFlags   uint16
	method, recordMethod uint16
	csize, usize         uint32 // of the local header
	extra                []byte // of the local header
	data, body           []byte // the member as it lies in the archive, and its content
	after                []byte // behind the data
}

func (m saidTwice) archive() []byte {
	sum := crc32.ChecksumIEEE(m.body)
	b := le.AppendUint32(nil, sigLocal)
	b = le.AppendUint16(le.AppendUint16(le.AppendUint16(b, 45), m.flags), m.method)
	b = le.AppendUint32(append(b, make([]byte, 4)...), sum) // no time
	b = le.AppendUint32(le.AppendUint32(b, m.csize), m.usize)
	b = le.AppendUint16(le.AppendUint16(b, uint16(len(localMember))), uint16(len(m.extra)))
	b = append(append(append(append(b, localMember...), m.extra...), m.data...), m.after...)
	at := len(b)
	b = le.AppendUint32(b, sigCentral)
	b = le.AppendUint16(le.AppendUint16(b, 45), 45)
	b = le.AppendUint16(le.AppendUint16(b, m.recordFlags), m.recordMethod)
	b = le.AppendUint32(append(b, make([]byte, 4)...), sum)
	b = le.AppendUint32(le.AppendUint32(b, uint32(len(m.data))), uint32(len(m.body)))
	b = le.AppendUint16(b, uint16(len(localMember)))
	b = append(b, make([]byte, 16)...) // no extra field, no comment, the first disk, no attributes, offset 0
	b = append(b, localMember...)
	return endRecordOf(b, 1, uint32(len(b)-at), uint32(at), 0)
}

// descriptor32 and descriptor64 are a data descriptor with its signature, the sizes in 32 or 64 bits.
func descriptor32(sum, csize, usize uint32) []byte {
	b := le.AppendUint32(le.AppendUint32(nil, 0x08074b50), sum)
	return le.AppendUint32(le.AppendUint32(b, csize), usize)
}

func descriptor64(sum uint32, csize, usize uint64) []byte {
	b := le.AppendUint32(le.AppendUint32(nil, 0x08074b50), sum)
	return le.AppendUint64(le.AppendUint64(b, csize), usize)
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

// R-ARCH-028: how a member is stored and how long it is reads the same in its directory record, in its local header and, where one follows,
// in its data descriptor; a member either header marks as encrypted is refused.
func TestR_ARCH_028_AZipMembersHeadersAgree(t *testing.T) {
	const later = 0x8 // a data descriptor follows the content
	body := []byte(strings.Repeat("the content of the member ", 8))
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.BestCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	packed := buf.Bytes()
	sum, n, c := crc32.ChecksumIEEE(body), uint32(len(body)), uint32(len(packed))

	stored := saidTwice{csize: n, usize: n, data: body, body: body}
	deflated := saidTwice{method: methodFlate, recordMethod: methodFlate, csize: c, usize: n, data: packed, body: body}
	with := func(m saidTwice, change func(*saidTwice)) []byte { change(&m); return m.archive() }
	described := func(m saidTwice, after []byte) []byte {
		return with(m, func(m *saidTwice) {
			m.flags, m.recordFlags, m.csize, m.usize, m.after = later, later, 0, 0, after
		})
	}
	flagged := func(local, record uint16) []byte {
		return with(stored, func(m *saidTwice) { m.flags, m.recordFlags = local, record })
	}
	// The record's length reaches into the end record: what is left behind the data is shorter than any descriptor.
	short := described(stored, nil)
	record := bytes.LastIndex(short, []byte{0x50, 0x4b, 0x01, 0x02})
	left := uint32(len(short) - localLen - len(localMember) - 8)
	le.PutUint32(short[record+20:], left)
	le.PutUint32(short[record+24:], left)
	past := bytes.Clone(short)
	le.PutUint32(past[record+20:], math.MaxUint32-1)
	le.PutUint32(past[record+24:], math.MaxUint32-1)

	const (
		otherMethod     = `entry "member.txt" is stored another way in its local header`
		encrypted       = `entry "member.txt" is encrypted`
		otherDescriptor = `entry "member.txt" has another size or checksum in its data descriptor`
	)
	for _, tc := range []struct {
		name    string
		data    []byte
		refused string
	}{
		{"stored in both", stored.archive(), ""},
		{"deflated in both", deflated.archive(), ""},
		{"stored in the local header alone", with(deflated, func(m *saidTwice) { m.method = methodStore }), otherMethod},
		{"deflated in the local header alone", with(stored, func(m *saidTwice) { m.method = methodFlate }), otherMethod},

		{"encrypted by the local header alone", flagged(0x1, 0), encrypted},
		{"encrypted by the record alone", flagged(0, 0x1), encrypted},
		{"strong encryption in the local header", flagged(0x40, 0), encrypted},
		{"strong encryption in the record", flagged(0, 0x40), encrypted},
		{"masked values in the local header", flagged(0x2000, 0), encrypted},
		{"masked values in the record", flagged(0, 0x2000), encrypted},
		{"the bit that says how a name is written, in the local header alone", flagged(0x800, 0), ""},

		{"a descriptor", described(deflated, descriptor32(sum, c, n)), ""},
		{"a descriptor without its signature", described(deflated, descriptor32(sum, c, n)[4:]), ""},
		{"a descriptor of 64 bits", described(deflated, descriptor64(sum, uint64(c), uint64(n))), ""},
		{"a descriptor of 64 bits without its signature", described(deflated, descriptor64(sum, uint64(c), uint64(n))[4:]), ""},
		{"a descriptor of 64 bits behind a zip64 field", with(deflated, func(m *saidTwice) {
			m.flags, m.recordFlags, m.csize, m.usize = later, later, math.MaxUint32, math.MaxUint32
			m.extra, m.after = zip64Sizes(0, 0), descriptor64(sum, uint64(c), uint64(n))
		}), ""},
		{"a descriptor behind a stored member", described(stored, descriptor32(sum, n, n)), ""},
		{"another compressed size in the descriptor", described(deflated, descriptor32(sum, c+1, n)), otherDescriptor},
		{"another size in the descriptor", described(deflated, descriptor32(sum, c, n-1)), otherDescriptor},
		{"another checksum in the descriptor", described(deflated, descriptor32(sum+1, c, n)), otherDescriptor},
		{"another size in a descriptor of 64 bits", described(deflated, descriptor64(sum, uint64(c), uint64(n)+1<<32)), otherDescriptor},
		{"no descriptor though one is announced", described(deflated, nil), otherDescriptor},
		{"the archive ends inside the descriptor", short, otherDescriptor},
		{"the archive ends before the descriptor", past, otherDescriptor},
	} {
		t.Run(tc.name, func(t *testing.T) {
			z, err := NewZip(context.Background(), bytes.NewReader(tc.data), int64(len(tc.data)), Limits{})
			if tc.refused != "" {
				if !IsRefused(err) || !strings.Contains(err.Error(), tc.refused) {
					t.Fatalf("answered %v, want refused: %s", err, tc.refused)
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

// R-ARCH-028: a data descriptor costs its member one read, and a member without one costs none more.
func TestR_ARCH_028_ADataDescriptorIsOneRead(t *testing.T) {
	body := []byte("the content of the member")
	n := uint32(len(body))
	reads := func(l localSizes) int {
		data := l.archive(body)
		src := &countingAt{Reader: bytes.NewReader(data)}
		recs := []cdRecord{{name: localMember, flags: l.flags, crc: crc32.ChecksumIEEE(body), usize: uint64(n), csize: uint64(n)}}
		if err := checkLocal(context.Background(), src, int64(len(data)), recs, newNameBudget(context.Background(), maxNameTotal)); err != nil {
			t.Fatal(err)
		}
		return src.calls
	}
	if without, with := reads(localSizes{csize: n, usize: n}), reads(localSizes{flags: 0x8}); without != 2 || with != 3 {
		t.Fatalf("%d reads without a descriptor and %d with one, want 2 and 3", without, with)
	}
}
