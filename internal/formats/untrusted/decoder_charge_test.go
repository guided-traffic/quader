package untrusted

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"runtime"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/workmem"
)

// ticket stands in for a request's ticket of the memory guard; with refuse set it has no room.
type ticket struct {
	charged, held int64
	refuse        bool
}

func (g *ticket) ChargeWork(_ context.Context, n int64) (func(), error) {
	if g.refuse {
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy, "no room")
	}
	g.charged += n
	g.held += n
	return func() { g.held -= n }, nil
}

// R-ARCH-028, R-ARCH-005 step 4 (architecture.md Q-ARCH-219300): a decoder a format opens alone charges what the header of its stream makes
// it allocate before it allocates it, a later block or frame what it needs more, and gives it back at the stream's end and at its first
// error. A guard without room ends the read with its own refusal and nothing allocated, and without a guard the stream reads the same.
// Unit; milliseconds; streams under 2 KB, the largest dictionary 1 MiB where one is allocated.
func TestR_ARCH_028_ADecoderChargesWhatItAllocates(t *testing.T) {
	const text, mib = "Package: hello\n", int64(1 << 20)
	xz := func(ctx context.Context, r io.Reader) (io.Reader, error) { return NewXZReader(ctx, r, Limits{}) }
	xzMax := func(ctx context.Context, r io.Reader) (io.Reader, error) { return NewXZReaderMax(ctx, r, mib) }
	xzBlocks := func(ctx context.Context, r io.Reader) (io.Reader, error) {
		return NewXZBlocksReader(ctx, r, mib, MaxWindow)
	}
	xzStreams := func(ctx context.Context, r io.Reader) (io.Reader, error) {
		return NewXZStreamsReader(ctx, r, mib, MaxWindow)
	}
	xzHead := func(ctx context.Context, r io.Reader) (io.Reader, error) {
		return NewXZHeadReader(ctx, r, mib, MaxWindow)
	}
	lzip := func(ctx context.Context, r io.Reader) (io.Reader, error) {
		return NewLzipReader(ctx, bufio.NewReader(r), mib), nil
	}
	declared := func(ctx context.Context, r io.Reader) (io.Reader, error) { return NewZstdReader(ctx, r, Limits{}) }
	byNeed := func(ctx context.Context, r io.Reader) (io.Reader, error) {
		return NewZstdReaderByNeed(ctx, r, mib, MaxWindow)
	}

	bzip := func(ctx context.Context, r io.Reader) (io.Reader, error) { return NewBzip2Reader(ctx, r, mib) }

	raw := func(log int) []byte { return frame(log, rawBlock([]byte(text), true)) }
	// The frame states the 300 bytes of its content beside the window it declares.
	long := strings.Repeat(text, 20)
	stated := func(log int) []byte {
		head := binary.LittleEndian.AppendUint16([]byte("\x28\xb5\x2f\xfd\x40"+string([]byte{byte(log-10) << 3})), uint16(len(long)-256))
		return append(head, rawBlock([]byte(long), true)...)
	}
	bz2 := fromHex(t, "425a68393141592653597f1cbfef000001db0000104000001040002acca000220019040d0343a3228e02e0ef278bb9229c28483f8e5ff780") // of Python's bz2
	const small, large, huge = 8, 16, 24                                                                                                  // the codes of the dictionaries 64 KiB, 1 MiB and 16 MiB
	for _, c := range []struct {
		name string
		open func(context.Context, io.Reader) (io.Reader, error)
		// stream is read with room and past one of 16 MiB, which the same header declares, with none.
		stream, without []byte
		want            string
		first, all      int64 // charged at the first byte and at the end
	}{
		{"an xz block", xz, xzOfBlocks(large, false, text), xzOfBlocks(huge, false, text), text, mib, mib},
		{"an xz block read up to a bound of its own", xzMax, xzOfBlocks(large, false, text), xzOfBlocks(huge, false, text), text, mib, mib},
		{"an xz block that states its size", xz, xzOfBlocks(huge, true, text), xzOfBlocks(huge, true, text), text, 4 << 10, 4 << 10},
		{"a larger block after a smaller one", xzBlocks, xzOfBlocks(small, false, text, text), xzOfBlocks(huge, false, text), text + text, 64 << 10, 64 << 10},
		{
			"a larger stream after a smaller one", xzStreams, append(xzOfBlocks(small, false, text), xzOfBlocks(large, false, text)...),
			xzOfBlocks(huge, false, text), text + text, 64 << 10, mib,
		},
		{"the head of an xz stream", xzHead, xzOfBlocks(huge, false, text), xzOfBlocks(huge, false, text), text, 4 << 10, 4 << 10},
		{"an lzip member", lzip, []byte(lzipOf(t, text, 20)), []byte(lzipOf(t, text, 24)), text, mib, mib},
		{"a bzip2 stream", bzip, bz2, bz2, text, bzip2Memory, bzip2Memory},
		{"a Zstandard frame", declared, raw(20), raw(24), text, 2 * mib, 2 * mib},
		{"a Zstandard frame that states its size", declared, stated(24), stated(24), long, 256 << 10, 256 << 10},
		{"a larger frame after a smaller one", declared, append(raw(16), raw(20)...), raw(24), text + text, 128 << 10, 2 * mib},
		{"a Zstandard frame read by need", byNeed, raw(24), raw(24), text, 256 << 10, 256 << 10},
	} {
		t.Run(c.name, func(t *testing.T) {
			// What a Zstandard reader looks at ahead of its decoder is charged too, a few KiB.
			about := func(got, want int64) bool { return got >= want && got <= want+8<<10 }
			var g ticket
			r, err := c.open(workmem.With(t.Context(), &g), bytes.NewReader(c.stream))
			if err != nil {
				t.Fatal(err)
			}
			b := make([]byte, 1)
			if _, err := io.ReadFull(r, b); err != nil || !about(g.charged, c.first) || g.held != g.charged {
				t.Errorf("at the first byte %d bytes charged, %d held, %v, want %d", g.charged, g.held, err, c.first)
			}
			rest, err := io.ReadAll(r)
			if got := string(b) + string(rest); err != nil || got != c.want || !about(g.charged, c.all) || g.held != 0 {
				t.Errorf("read %d bytes, %v; %d bytes charged, want %d, and %d still held", len(got), err, g.charged, c.all, g.held)
			}

			readAll := func(ctx context.Context, stream []byte) (string, error) {
				r, err := c.open(ctx, bytes.NewReader(stream))
				if err != nil {
					return "", err
				}
				b, err := io.ReadAll(r)
				return string(b), err
			}
			g = ticket{}
			if r, err = c.open(workmem.With(t.Context(), &g), bytes.NewReader(c.stream)); err == nil {
				_, err = io.ReadFull(r, b)
			}
			if CloseDecoder(r); err != nil || g.charged == 0 || g.held != 0 {
				t.Errorf("left after its first byte: %d bytes still held of %d, %v", g.held, g.charged, err)
			}

			g = ticket{}
			_, err = readAll(workmem.With(t.Context(), &g), c.stream[:len(c.stream)*2/3])
			if err == nil && c.name != "the head of an xz stream" || g.held != 0 {
				t.Errorf("a stream that breaks off: %v, %d bytes still held", err, g.held)
			}

			full := ticket{refuse: true}
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			got, err := readAll(workmem.With(t.Context(), &full), c.without)
			runtime.ReadMemStats(&after)
			if !NoRoom(err) || got != "" {
				t.Errorf("without room: read %q, %v", got, err)
			}
			if n := after.TotalAlloc - before.TotalAlloc; n > 4<<20 {
				t.Errorf("without room the reader allocated %d bytes", n)
			}

			if got, err := readAll(context.Background(), c.stream); err != nil || got != c.want {
				t.Errorf("without a guard: %d bytes, %v", len(got), err)
			}
		})
	}
	t.Run("the frames of one decoder", func(t *testing.T) {
		var g ticket
		z, err := NewZstdPieces(workmem.With(t.Context(), &g), nil, MaxWindow)
		if err != nil {
			t.Fatal(err)
		}
		for i, want := range []int64{128 << 10, 2 * mib, 2 * mib} {
			r, err := z.Piece(bytes.NewReader(stated([]int{16, 20, 18}[i])), int64(len(long)))
			if err != nil || g.held != want {
				t.Fatalf("frame %d: %d bytes held, want %d, %v", i, g.held, want, err)
			}
			if b, err := io.ReadAll(r); err != nil || string(b) != long {
				t.Fatalf("frame %d: %q, %v", i, b, err)
			}
		}
		g.refuse = true
		if _, err := z.Piece(bytes.NewReader(stated(24)), int64(len(long))); !NoRoom(err) {
			t.Errorf("without room: %v", err)
		}
		if z.Close(); g.held != 0 {
			t.Errorf("%d bytes held after Close", g.held)
		}
	})
	t.Run("a run that ended", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		r, err := NewXZReader(ctx, bytes.NewReader(xzOfBlocks(small, false, text)), Limits{})
		if err == nil {
			_, err = io.ReadAll(r)
		}
		if !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	})
}
