package avatar

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/workmem"
)

// jpegFrame is a JPEG whose markers say: SOI, a frame header of the given type, size and component count, and the given number
// of scans, each a scan header followed by a few bytes of entropy-coded data (with a stuffed byte and a restart marker, which
// the walk must step over), then EOI. It is not decodable; it is what the marker walk and the header checks read.
func jpegFrame(sof byte, w, h uint16, components, scans int) []byte {
	frame := []byte{8, byte(h >> 8), byte(h), byte(w >> 8), byte(w), byte(components)}
	for i := range components {
		frame = append(frame, byte(i+1), 0x11, 0)
	}
	b := append([]byte{0xFF, 0xD8}, segment(sof, frame)...)
	for range scans {
		b = append(b, segment(0xDA, []byte{1, 1, 0, 1, 63, 0})...)
		b = append(b, 0x12, 0xFF, 0x00, 0x34, 0xFF, 0xD0, 0x56)
	}
	return append(b, 0xFF, 0xD9)
}

func TestR_API_055_RefusesAJPEGWithManyScans(t *testing.T) {
	t.Run("R-API-055 the walk counts the scans and steps over entropy-coded data", func(t *testing.T) {
		sh, err := walkJPEG(jpegFrame(0xC2, 1024, 1024, 3, 10))
		if err != nil || sh.scans != 10 || !sh.progressive || sh.components != 3 {
			t.Fatalf("shape %+v, err %v", sh, err)
		}
		sh, err = walkJPEG(jpegFrame(0xC0, 64, 64, 1, 1))
		if err != nil || sh.scans != 1 || sh.progressive || sh.components != 1 {
			t.Fatalf("shape %+v, err %v", sh, err)
		}
	})
	t.Run("R-API-055 the limit is MaxScans", func(t *testing.T) {
		if _, err := walkJPEG(jpegFrame(0xC2, 512, 512, 3, MaxScans)); err != nil {
			t.Fatalf("%d scans: %v", MaxScans, err)
		}
		if _, err := walkJPEG(jpegFrame(0xC2, 512, 512, 3, MaxScans+1)); !errors.Is(err, ErrComplex) {
			t.Fatalf("%d scans: %v, want ErrComplex", MaxScans+1, err)
		}
	})
	t.Run("R-API-055 a 1024 x 1024 progressive JPEG with 65,000 scans is refused before a slot or a decode", func(t *testing.T) {
		bomb := jpegFrame(0xC2, 1024, 1024, 3, 65000)
		// 65,000 scans of 17 bytes are about 1 MiB: the upload limit does not stop it, the scan limit does.
		if len(bomb) > MaxUpload {
			bomb = bomb[:MaxUpload]
		}
		p := newProcessor(1, time.Minute)
		p.slots <- struct{}{} // no free slot: a request that reached the slot would wait for it
		start := cpuTime()
		_, err := p.Process(context.Background(), "image/jpeg", bomb, CentreCut())
		if !errors.Is(err, ErrComplex) {
			t.Fatalf("err = %v", err)
		}
		if took := cpuTime() - start; took > time.Second {
			t.Fatalf("the refusal took %s of CPU time", took)
		}
	})
	t.Run("R-API-055 a truncated marker structure ends the walk without a panic", func(t *testing.T) {
		full := jpegFrame(0xC2, 64, 64, 3, 3)
		for i := range full {
			_, _ = walkJPEG(full[:i])
		}
	})
}

// strayBefore puts one zero byte before the n-th (from 0) segment of a marker: a byte between two segments, which image/jpeg
// skips.
func strayBefore(t *testing.T, jpg []byte, marker byte, n int) []byte {
	t.Helper()
	at := 0
	for range n + 1 {
		i := bytes.Index(jpg[at:], []byte{0xFF, marker})
		if i < 0 {
			t.Fatalf("the JPEG has no segment %d of marker %#x", n, marker)
		}
		at += i + 2
	}
	return slices.Insert(slices.Clone(jpg), at-2, 0)
}

func TestR_API_055_CountsWhatFollowsAStrayByteInAJPEG(t *testing.T) {
	t.Run("R-API-055 a byte before a scan does not hide the scans after it", func(t *testing.T) {
		// Between the frame header and the first scan; right after a scan the byte would belong to that scan's data.
		in := strayBefore(t, jpegFrame(0xC2, 512, 512, 3, MaxScans+1), 0xDA, 0)
		if _, err := proc().Process(context.Background(), "image/jpeg", in, CentreCut()); !errors.Is(err, ErrComplex) {
			t.Fatalf("err = %v, want ErrComplex", err)
		}
	})
	t.Run("R-API-055 a byte after a segment between two scans does not hide the next scan", func(t *testing.T) {
		in := jpegFrame(0xC2, 512, 512, 3, MaxScans+1)
		last := bytes.LastIndex(in, []byte{0xFF, 0xDA})
		in = slices.Insert(in, last, segment(0xFE, []byte("x"))...)
		if _, err := walkJPEG(strayBefore(t, in, 0xDA, MaxScans)); !errors.Is(err, ErrComplex) {
			t.Fatalf("err = %v, want ErrComplex", err)
		}
	})
	t.Run("R-API-055 a byte before the frame header does not hide it from the memory estimate", func(t *testing.T) {
		// A comment stands first: the sniffer wants 0xFF right after the SOI.
		in := slices.Insert(jpegFrame(0xC2, 1024, 1024, 4, 10), 2, segment(0xFE, []byte("x"))...)
		in = strayBefore(t, in, 0xC2, 0)
		sh, err := walkJPEG(in)
		if err != nil || !sh.progressive || sh.components != 4 || sh.scans != 10 {
			t.Errorf("shape %+v, err %v", sh, err)
		}
		if _, err := proc().Process(context.Background(), "image/jpeg", in, CentreCut()); !errors.Is(err, ErrDimensions) {
			t.Errorf("err = %v, want ErrDimensions", err)
		}
	})
	t.Run("R-API-055 the decoder skips the byte, so the picture is the same with it", func(t *testing.T) {
		clean := encodeJPEG(t, quadrant(64, 64))
		want, err := proc().Process(context.Background(), "image/jpeg", clean, CentreCut())
		if err != nil {
			t.Fatal(err)
		}
		got, err := proc().Process(context.Background(), "image/jpeg", strayBefore(t, clean, 0xC0, 0), CentreCut())
		if err != nil || !bytes.Equal(got.Source, want.Source) {
			t.Fatalf("err = %v, the same picture: %v", err, bytes.Equal(got.Source, want.Source))
		}
	})
}

func TestR_API_055_StopsADecodeAtItsDeadline(t *testing.T) {
	in := encodePNG(t, quadrant(256, 256))
	t.Run("R-API-055 an expired deadline stops the decode at its next read", func(t *testing.T) {
		parent, cancel := context.WithCancel(context.Background())
		defer cancel()
		ctx, stop := context.WithTimeout(parent, time.Nanosecond)
		defer stop()
		time.Sleep(time.Millisecond)
		// decode derives its own context from the one it is given; a context that is already done ends it at once.
		if _, err := decode(ctx, formatPNG, in, context.WithCancel); err == nil {
			t.Fatal("a decode with an expired context succeeded")
		}
	})
	t.Run("R-API-055 the end of the request is the request's error, not a refusal of the image", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := decode(ctx, formatPNG, in, context.WithCancel); !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	})
	t.Run("R-API-055 the deadline of the decode alone is a busy server, not a refusal of the image", func(t *testing.T) {
		r := &ctxReader{ctx: expired(t), r: bytes.NewReader(in)}
		if _, err := r.Read(make([]byte, 8)); err == nil {
			t.Fatal("a read after the deadline succeeded")
		}
		if err := decodeStopped(context.Background(), context.DeadlineExceeded); !errors.Is(err, ErrBusy) || errors.Is(err, ErrComplex) {
			t.Fatalf("err = %v, want ErrBusy", err)
		}
	})
}

func expired(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	t.Cleanup(cancel)
	time.Sleep(time.Millisecond)
	return ctx
}

// shapeOf is the shape the walk reads of a JPEG of w x h pixels whose components are sampled as the bytes of sampling say (the
// horizontal factor in the high four bits).
func shapeOf(t testing.TB, sof byte, w, h int, sampling ...byte) jpegShape {
	t.Helper()
	sh, err := walkJPEG(append([]byte{0xFF, 0xD8}, frameSegment(sof, w, h, sampling...)...))
	if err != nil {
		t.Fatal(err)
	}
	return sh
}

// frameSegment is a frame header segment: 8 bits, w x h pixels, one component for every byte of sampling.
func frameSegment(sof byte, w, h int, sampling ...byte) []byte {
	frame := []byte{8, byte(h >> 8), byte(h), byte(w >> 8), byte(w), byte(len(sampling))}
	for i, s := range sampling {
		frame = append(frame, byte(i+1), s, 0)
	}
	return segment(sof, frame)
}

// The samplings of the tests, one byte a component.
var (
	gray    = []byte{0x11}
	rgb444  = []byte{0x11, 0x11, 0x11}
	rgb420  = []byte{0x22, 0x11, 0x11}
	rgb4x1  = []byte{0x41, 0x41, 0x41}
	cmyk444 = []byte{0x11, 0x11, 0x11, 0x11}
)

// flatJPEG is a JPEG of one flat colour that image/jpeg decodes: one scan a component in which every code is a zero bit, so a
// megapixel is some tens of kilobytes. sof is 0xC0 (baseline) or 0xC2 (progressive, the DC coefficients alone). Three components are
// marked as RGB, for which the decoder makes a second image.
func flatJPEG(t testing.TB, sof byte, w, h int, sampling ...byte) []byte {
	t.Helper()
	out := append([]byte{0xFF, 0xD8}, segment(0xDB, append([]byte{0}, bytes.Repeat([]byte{1}, 64)...))...)
	if len(sampling) >= 3 {
		out = append(out, segment(0xEE, []byte("Adobe\x00\x64\x00\x00\x00\x00\x00"))...)
	}
	out = append(out, frameSegment(sof, w, h, sampling...)...)
	// Both tables have one code of one bit, 0: the DC category 0 and the end of the block.
	for _, table := range []byte{0x00, 0x10} {
		out = append(out, segment(0xC4, append([]byte{table, 1}, make([]byte, 16)...))...)
	}
	bits, last := ceilDiv(int64(w), 8)*ceilDiv(int64(h), 8), byte(0)
	if sof == 0xC0 {
		bits, last = 2*bits, 63
	}
	for i := range sampling {
		out = append(out, segment(0xDA, []byte{1, byte(i + 1), 0x00, 0, last, 0})...)
		out = append(out, make([]byte, bits/8)...)
		out = append(out, byte(0xFF)>>(bits%8))
	}
	return append(out, 0xFF, 0xD9)
}

func TestR_API_055_BoundsTheMemoryOfADecodeFromTheHeader(t *testing.T) {
	const side, px = 1024, int64(MaxPixels)
	// What every square of the full area needs beside the decoder: the upright copy, the source's PNG with its rows, the scaler, the rest.
	const work = 4*px + (4*px + side + 64<<10) + 32*side + OutputSide*side*32 + workBytes
	config := func(m color.Model) image.Config { return image.Config{Width: side, Height: side, ColorModel: m} }
	jpegOf := func(sof byte, sampling []byte) jpegShape { return shapeOf(t, sof, side, side, sampling...) }

	cases := []struct {
		name       string
		f          format
		cfg        image.Config
		sh         jpegShape
		interlaced bool
		decoder    int64 // bytes a pixel
		refused    bool
	}{
		{"PNG, 8 bits", formatPNG, config(color.NRGBAModel), jpegShape{}, false, 4, false},
		{"PNG, 16 bits", formatPNG, config(color.NRGBA64Model), jpegShape{}, false, 8, false},
		{"PNG, 8 bits, interlaced", formatPNG, config(color.NRGBAModel), jpegShape{}, true, 8, false},
		{"PNG, 16 bits, interlaced", formatPNG, config(color.NRGBA64Model), jpegShape{}, true, 16, false},
		{"WebP", formatWebP, config(color.NRGBAModel), jpegShape{}, false, 8, false},
		{"baseline JPEG, 1 component", formatJPEG, config(color.GrayModel), jpegOf(0xC0, gray), false, 1, false},
		{"baseline JPEG, 3 components, 4:4:4", formatJPEG, config(color.YCbCrModel), jpegOf(0xC0, rgb444), false, 7, false},
		{"baseline JPEG, 3 components, 4:2:0", formatJPEG, config(color.YCbCrModel), jpegOf(0xC0, rgb420), false, 7, false},
		{"baseline JPEG, 4 components", formatJPEG, config(color.CMYKModel), jpegOf(0xC0, cmyk444), false, 8, false},
		{"progressive JPEG, 1 component", formatJPEG, config(color.GrayModel), jpegOf(0xC2, gray), false, 5, false},
		{"progressive JPEG, 3 components", formatJPEG, config(color.YCbCrModel), jpegOf(0xC2, rgb444), false, 19, false},
		{"progressive JPEG, 4 components", formatJPEG, config(color.CMYKModel), jpegOf(0xC2, cmyk444), false, 24, true},
	}
	for _, c := range cases {
		t.Run("R-API-055 the estimate for "+c.name, func(t *testing.T) {
			got := decodeCost(c.f, c.cfg, c.sh, c.interlaced)
			if want := c.decoder*px + work; got != want {
				t.Errorf("cost = %d, want %d", got, want)
			}
			if (got > MaxDecodeBytes) != c.refused {
				t.Errorf("%.1f MiB of %d MiB, want refused: %v", float64(got)/(1<<20), MaxDecodeBytes>>20, c.refused)
			}
		})
	}
	t.Run("R-API-055 what a browser writes is inside the bound at every width", func(t *testing.T) {
		for w := MinSide; w <= MaxPixels/MinSide; w++ {
			h := MaxPixels / w
			cfg := image.Config{Width: w, Height: h, ColorModel: color.NRGBAModel}
			if got := decodeCost(formatPNG, cfg, jpegShape{}, false); got > MaxDecodeBytes {
				t.Fatalf("PNG %d x %d: %d", w, h, got)
			}
			for _, sampling := range [][]byte{rgb444, rgb420} {
				if got := decodeCost(formatJPEG, cfg, shapeOf(t, 0xC0, w, h, sampling...), false); got > MaxDecodeBytes {
					t.Fatalf("JPEG %x %d x %d: %d", sampling, w, h, got)
				}
			}
		}
	})
	t.Run("R-API-055 two pictures at the bound are 80 MiB, the number the documents give", func(t *testing.T) {
		if MaxConcurrent*MaxDecodeBytes != 80<<20 {
			t.Errorf("%d MiB", MaxConcurrent*MaxDecodeBytes>>20)
		}
	})
	t.Run("R-API-055 a source is never above the bound of its row", func(t *testing.T) {
		if largest := sourceCap(MinSide, MaxPixels/MinSide); largest > MaxSource {
			t.Errorf("%d bytes, the row holds %d", largest, MaxSource)
		}
	})
	t.Run("R-API-055 Process refuses by the header what is above the bound and takes what is below it", func(t *testing.T) {
		// No JFIF marker: DecodeConfig reports the size at the first scan, which the frame has.
		over := jpegFrame(0xC2, 1024, 1024, 4, 10)
		if _, err := proc().Process(context.Background(), "image/jpeg", over, CentreCut()); !errors.Is(err, ErrDimensions) {
			t.Fatalf("1024 x 1024 progressive CMYK: %v, want ErrDimensions", err)
		}
		below := jpegFrame(0xC2, 700, 700, 4, 10)
		if _, err := proc().Process(context.Background(), "image/jpeg", below, CentreCut()); !errors.Is(err, ErrCorrupt) {
			t.Fatalf("700 x 700 progressive CMYK: %v, want ErrCorrupt from the decoder", err)
		}
	})
}

// allocated is the number of bytes f allocates.
func allocated(f func()) int64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return int64(after.TotalAlloc - before.TotalAlloc)
}

func TestR_API_055_TheEstimateCoversWhatAPictureAllocates(t *testing.T) {
	// The blocks of a strip 33 pixels wide are padded to 64 when a component is sampled four times across, and three RGB components make
	// the decoder build a second image: the shape that took more than its estimate before the padding was counted.
	const w, h = 33, MaxPixels / 33
	t.Run("R-API-055 the decode of a progressive RGB strip sampled 4 x 1, which is refused", func(t *testing.T) {
		in := flatJPEG(t, 0xC2, w, h, rgb4x1...)
		sh, err := walkJPEG(in)
		if err != nil {
			t.Fatal(err)
		}
		got := allocated(func() { _, err = jpeg.Decode(bytes.NewReader(in)) })
		if err != nil {
			t.Fatal(err)
		}
		// The tables and the read buffer of the decoder are part of workBytes.
		cfg := image.Config{Width: w, Height: h}
		if want := decoderCost(formatJPEG, cfg, sh, false) + 64<<10; got > want {
			t.Errorf("the decode allocated %d bytes, the estimate is %d", got, want)
		}
		if _, err := proc().Process(context.Background(), "image/jpeg", in, CentreCut()); !errors.Is(err, ErrDimensions) {
			t.Errorf("err = %v, want ErrDimensions", err)
		}
	})
	t.Run("R-API-055 the whole of a baseline CMYK picture of the full area", func(t *testing.T) {
		in := flatJPEG(t, 0xC0, 1024, 1024, cmyk444...)
		c := &charger{}
		var err error
		got := allocated(func() { _, err = proc().Process(workmem.With(t.Context(), c), "image/jpeg", in, CentreCut()) })
		if err != nil || len(c.asked) != 1 {
			t.Fatalf("err %v, charged %v", err, c.asked)
		}
		if got > c.asked[0] {
			t.Errorf("%d bytes were allocated, %d were charged", got, c.asked[0])
		}
	})
}

func TestR_API_055_CountsTheBlocksTheDecoderVisits(t *testing.T) {
	dc := func(components ...byte) []byte {
		seg := []byte{byte(len(components))}
		for _, c := range components {
			seg = append(seg, c, 0)
		}
		return append(seg, 0, 0, 0)
	}
	refinement := []byte{1, 1, 0, 1, 63, 0x10}
	cases := []struct {
		name     string
		w, h     int
		sampling []byte
		scan     []byte
		want     int64
	}{
		// 33 x 40 pixels are 5 x 5 blocks; 4:2:0 pads them to 3 x 3 units of 4 + 1 + 1 blocks, 4 x 1 to 2 x 5 units of 4 + 4 + 4.
		{"one component of several is not padded", 33, 40, rgb420, dc(1), 25},
		{"an interleaved scan of 4:2:0", 33, 40, rgb420, dc(1, 2, 3), 54},
		{"an interleaved scan sampled 4 x 1", 33, 40, rgb4x1, dc(1, 2, 3), 120},
		{"a refinement counts twice", 33, 40, rgb420, refinement, 50},
		{"a component the frame does not name counts as the largest", 33, 40, rgb420, dc(1, 9), 72},
		{"a single component is taken as 1 x 1 whatever it says", 33, 40, []byte{0x44}, dc(1), 25},
	}
	for _, c := range cases {
		t.Run("R-API-055 "+c.name, func(t *testing.T) {
			sh := shapeOf(t, 0xC2, c.w, c.h, c.sampling...)
			if err := sh.scan(c.scan); err != nil || sh.visits != c.want {
				t.Fatalf("%d visits, err %v, want %d", sh.visits, err, c.want)
			}
		})
	}
}
