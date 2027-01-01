package nupkg

import (
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"math"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// R-NUGET-005: a package whose headers disagree about a file is refused, by the rule of the shared zip reader, whose own tests hold every
// form of a header and of a data descriptor.
func TestR_NUGET_005_TheHeadersOfAnEntryAgree(t *testing.T) {
	const later = 0x8 // a data descriptor follows the content
	body := []byte("the content of the file")
	n := uint32(len(body))
	descriptor := func(size uint32) []byte {
		b := binary.LittleEndian.AppendUint32(nil, 0x08074b50)
		b = binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(body))
		return binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(b, n), size)
	}
	zip64 := func(size uint64) []byte {
		b := binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint16(nil, 0x0001), 16)
		return binary.LittleEndian.AppendUint64(binary.LittleEndian.AppendUint64(b, size), uint64(n))
	}
	for _, tc := range []struct {
		name   string
		flags  uint16 // of both headers
		local  func(*localHead)
		reason error
		says   string
	}{
		{name: "another size", local: func(h *localHead) { h.usize-- }, reason: ErrLocalMismatch, says: "another size in its local header"},
		{name: "another compressed size", local: func(h *localHead) { h.csize-- }, reason: ErrLocalMismatch, says: "another size in its local header"},
		{name: "another size in the zip64 field", local: func(h *localHead) {
			h.usize, h.csize, h.extra = math.MaxUint32, math.MaxUint32, zip64(uint64(n)-1)
		}, reason: ErrLocalMismatch, says: "another size in its local header"},
		{name: "another method", local: func(h *localHead) { h.method = 8 }, reason: ErrLocalMismatch, says: "stored another way in its local header"},
		{name: "another size in the data descriptor", flags: later, local: func(h *localHead) {
			h.usize, h.csize, h.after = 0, 0, descriptor(n-1)
		}, reason: ErrLocalMismatch, says: "another size or checksum in its data descriptor"},
		{name: "encrypted by the local header alone", local: func(h *localHead) { h.flags = 0x1 }, reason: ErrEncrypted, says: "is encrypted"},
		{name: "masked header values", flags: 0x2000, reason: ErrEncrypted, says: "is encrypted"},

		{name: "no size yet, with a data descriptor", flags: later, local: func(h *localHead) {
			h.usize, h.csize, h.after = 0, 0, descriptor(n)
		}},
		{name: "the sizes in the zip64 field", local: func(h *localHead) {
			h.usize, h.csize, h.extra = math.MaxUint32, math.MaxUint32, zip64(uint64(n))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := mustBytes(t, good().with(ent{name: "lib/a.txt", body: body, stored: true, flags: tc.flags, local: tc.local}))
			res, err := inspect(t, data, Limits{})
			if tc.reason == nil {
				if err != nil {
					t.Fatal(err)
				}
				e, _ := res.Archive.Lookup("lib/a.txt")
				if got, err := res.Archive.Read(context.Background(), e, 0); err != nil || string(got) != string(body) {
					t.Fatalf("read %q, %v", got, err)
				}
				return
			}
			if !errors.Is(err, tc.reason) || !IsRefusal(err) {
				t.Fatalf("answered %v, want the refusal %v", err, tc.reason)
			}
			if e, _ := errs.As(err); !strings.Contains(e.Detail, `entry "lib/a.txt"`) || !strings.Contains(e.Detail, tc.says) {
				t.Errorf("says %q, want the entry and %q", e.Detail, tc.says)
			}
		})
	}
}
