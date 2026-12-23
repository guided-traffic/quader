package avatar

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/workmem"
)

// beforeEOI puts a segment before the EOI of a JPEG.
func beforeEOI(jpg, seg []byte) []byte {
	return slices.Insert(slices.Clone(jpg), len(jpg)-2, seg...)
}

func TestR_API_055_RefusesAJPEGWithASecondFrameHeader(t *testing.T) {
	// Progressive, four components, the full area: refused by the estimate, which a later header must not lower.
	first := jpegFrame(0xC2, 1024, 1024, 4, 1)
	seconds := []struct {
		name string
		seg  []byte
	}{
		{"a baseline header with one component", frameSegment(0xC0, 1024, 1024, gray...)},
		{"an extended sequential header", frameSegment(0xC1, 64, 64, gray...)},
		{"a progressive header", frameSegment(0xC2, 64, 64, rgb444...)},
		{"a lossless header, which the decoder does not know", frameSegment(0xC3, 1024, 1024, gray...)},
		{"an arithmetic header, which the decoder does not know", frameSegment(0xC9, 1024, 1024, gray...)},
		{"an empty segment of a frame marker", segment(0xC0, nil)},
	}
	for _, c := range seconds {
		t.Run("R-API-055 the walk refuses "+c.name+" after the first, whose shape stays", func(t *testing.T) {
			sh, err := walkJPEG(beforeEOI(first, c.seg))
			if !errors.Is(err, ErrCorrupt) {
				t.Fatalf("err = %v, want ErrCorrupt", err)
			}
			if !sh.progressive || sh.components != 4 || sh.width != 1024 || sh.scans != 1 {
				t.Fatalf("shape %+v, want the first header's: progressive, four components, 1024 wide, one scan", sh)
			}
		})
	}
	// Refused with the only slot taken (a request that reached it would be told the replica is busy) and with nothing charged.
	refusedEarly := func(t *testing.T, in []byte) {
		t.Helper()
		p := newProcessor(1, 10*time.Millisecond)
		p.slots <- struct{}{}
		c := &charger{}
		if _, err := p.Process(workmem.With(t.Context(), c), "image/jpeg", in, CentreCut()); !errors.Is(err, ErrCorrupt) {
			t.Fatalf("err = %v, want ErrCorrupt", err)
		}
		if len(c.asked) != 0 {
			t.Fatalf("charged %v", c.asked)
		}
	}
	t.Run("R-API-055 Process refuses it before a slot is taken and charges nothing", func(t *testing.T) {
		refusedEarly(t, beforeEOI(first, seconds[0].seg))
	})
	t.Run("R-API-055 a second frame header before the first scan is refused too", func(t *testing.T) {
		// Behind a JFIF marker DecodeConfig answers at the first frame header and does not read the second.
		in := append([]byte{0xFF, 0xD8}, segment(0xE0, []byte("JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00"))...)
		in = append(in, frameSegment(0xC2, 1024, 1024, cmyk444...)...)
		in = append(in, frameSegment(0xC0, 1024, 1024, gray...)...)
		refusedEarly(t, append(in, 0xFF, 0xD9))
	})
	t.Run("R-API-055 a table segment after the frame header is not a frame header", func(t *testing.T) {
		in := beforeEOI(jpegFrame(0xC2, 64, 64, 3, 2), segment(0xC4, append([]byte{0x00, 1}, make([]byte, 16)...)))
		if sh, err := walkJPEG(in); err != nil || sh.components != 3 || sh.scans != 2 {
			t.Fatalf("shape %+v, err %v", sh, err)
		}
	})

	clean := encodeJPEG(t, quadrant(64, 64))
	want, err := proc().Process(context.Background(), "image/jpeg", clean, CentreCut())
	if err != nil {
		t.Fatal(err)
	}
	t.Run("R-API-055 a second picture after the end of the first is not read (a camera's multi-picture file)", func(t *testing.T) {
		got, err := proc().Process(context.Background(), "image/jpeg", slices.Concat(clean, encodeJPEG(t, quadrant(32, 32))), CentreCut())
		if err != nil || !bytes.Equal(got.Source, want.Source) {
			t.Fatalf("err = %v, the first picture: %v", err, bytes.Equal(got.Source, want.Source))
		}
	})
	t.Run("R-API-055 the frame header of a thumbnail inside the Exif segment is not a second one", func(t *testing.T) {
		thumb := segment(0xE1, append([]byte(exifHeader), encodeJPEG(t, quadrant(32, 32))...))
		got, err := proc().Process(context.Background(), "image/jpeg", slices.Insert(slices.Clone(clean), 2, thumb...), CentreCut())
		if err != nil || !bytes.Equal(got.Source, want.Source) {
			t.Fatalf("err = %v, the same picture: %v", err, bytes.Equal(got.Source, want.Source))
		}
	})
	t.Run("R-API-055 the decoder refuses every second frame header too, so no picture is lost to the rule", func(t *testing.T) {
		for m := byte(0xC0); m <= 0xCF; m++ {
			if !isFrameHeader(m) {
				continue
			}
			for name, seg := range map[string][]byte{"full": frameSegment(m, 64, 64, rgb444...), "empty": segment(m, nil)} {
				in := beforeEOI(clean, seg)
				if _, err := jpeg.Decode(bytes.NewReader(in)); err == nil {
					t.Errorf("image/jpeg accepts a second frame header %#x, %s", m, name)
				}
				if _, err := walkJPEG(in); !errors.Is(err, ErrCorrupt) {
					t.Errorf("%s: err = %v, want ErrCorrupt", fmt.Sprintf("%#x, %s", m, name), err)
				}
			}
		}
	})
}
