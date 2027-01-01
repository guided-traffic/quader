package untrusted

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash/crc32"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

// Streams the tools wrote of "Package: hello\n" 68 times (1,020 bytes), read from a pipe: xz 5.8.5 and zstd 1.6.0. The dictionary of
// xz -9 and the window of zstd --ultra -21 are 64 MiB, the bound; --ultra -22 declares 128 MiB. xz -9 -T1 states no size in its block
// header, as xz does with one thread, -T0 states both.
const (
	xz9 = "fd377a585a000004e6d6b446020021011c00000010cf58cce003fb001b5d0028184866dbda3085fe16e55ca878f95dfbb6efd648c0fa85f7d4000000" +
		"97b35b48ca1fde66000137fc070000002d6639cab1c467fb020000000004595a"
	xz9Threads = "fd377a585a000004e6d6b44604c023fc0721011c0000000000000000bc526b1be003fb001b5d0028184866dbda3085fe16e55ca878f95dfbb6efd648" +
		"c0fa85f7d400000097b35b48ca1fde6600013ffc0700000040e46a26b1c467fb020000000004595a"
	zstdHead = "28b52ffd04"
	zstdTail = "b50000785061636b6167653a2068656c6c6f0a0100eaa59a7565d34382"
	zstd19   = zstdHead + "68" + zstdTail
	zstd21   = zstdHead + "80" + zstdTail
	zstd22   = zstdHead + "88" + zstdTail
)

func fromHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// xzOfBlocks writes an xz stream without checks of one block per element of data, each one stored LZMA2 chunk, whose header declares
// the dictionary of the code dict (28 is 64 MiB, 40 is 4 GiB) and states the block's uncompressed size when stated is set.
func xzOfBlocks(dict byte, stated bool, data ...string) []byte {
	le32 := func(b []byte) []byte { return binary.LittleEndian.AppendUint32(nil, crc32.ChecksumIEEE(b)) }
	pad := func(b []byte) []byte { return append(b, make([]byte, (4-len(b)%4)%4)...) }
	flags := []byte{0, 0}
	out := append([]byte{0xFD, '7', 'z', 'X', 'Z', 0}, append(flags, le32(flags)...)...)
	index := binary.AppendUvarint([]byte{0}, uint64(len(data)))
	for _, d := range data {
		head := []byte{0, 0}
		if stated {
			head[1] = 0x80
			head = binary.AppendUvarint(head, uint64(len(d)))
		}
		head = pad(append(head, 0x21, 1, dict))
		head[0] = byte(len(head) / 4)
		head = append(head, le32(head)...)
		block := append(head, 0x01, byte((len(d)-1)>>8), byte(len(d)-1))
		block = append(append(block, d...), 0)
		index = binary.AppendUvarint(binary.AppendUvarint(index, uint64(len(block))), uint64(len(d)))
		out = append(out, pad(block)...)
	}
	index = pad(index)
	index = append(index, le32(index)...)
	foot := append(binary.LittleEndian.AppendUint32(nil, uint32(len(index)/4-1)), flags...)
	return append(append(append(append(out, index...), le32(foot)...), foot...), 'Y', 'Z')
}

type opener struct {
	name string
	open func(io.Reader) (io.Reader, error)
}

var (
	xzOpeners = []opener{
		{"NewXZReader", func(r io.Reader) (io.Reader, error) { return NewXZReader(context.Background(), r, Limits{}) }},
		{"NewXZReaderMax", func(r io.Reader) (io.Reader, error) { return NewXZReaderMax(context.Background(), r, 4<<30) }},
	}
	zstdOpeners = []opener{
		{"NewZstdReader", func(r io.Reader) (io.Reader, error) { return NewZstdReader(context.Background(), r, Limits{}) }},
		{"NewZstdReaderMax", func(r io.Reader) (io.Reader, error) { return NewZstdReaderMax(context.Background(), r, 4<<30) }},
	}
)

func (o opener) read(r io.Reader) (string, error) {
	x, err := o.open(r)
	if err != nil {
		return "", err
	}
	b, err := io.ReadAll(x)
	return string(b), err
}

// R-ARCH-028, formats/debian.md R-DEB-034, formats/rpm.md R-RPM-016: a stream decodes with a dictionary or window of at most MaxWindow,
// whatever its header declares, so a stream of a few bytes never makes the decoder allocate gigabytes; what the tools write up to
// xz -9 and zstd -21 is read. Unit; milliseconds; streams under 200 bytes.
func TestR_ARCH_028_ADeclaredWindowPastTheBoundIsRefusedBeforeItIsAllocated(t *testing.T) {
	const halfGiB = "\x00\x00\x00\x20"
	refused := []struct {
		name    string
		openers []opener
		stream  []byte
	}{
		{"an xz block that declares 4 GiB", xzOpeners, xzOfBlocks(40, false, "x")},
		{"an xz block that declares 4 GiB and states one byte", xzOpeners, xzOfBlocks(40, true, "x")},
		{"an xz block that declares 96 MiB", xzOpeners, xzOfBlocks(29, false, "x")},
		{"a second xz stream that declares 4 GiB", xzOpeners, append(xzOfBlocks(0, false, "x"), xzOfBlocks(40, false, "x")...)},
		{"a Zstandard frame with a window of 512 MiB", zstdOpeners, []byte("\x28\xb5\x2f\xfd\x00\x98\x09\x00\x00x")},
		{"a Zstandard frame of zstd --ultra -22", zstdOpeners, fromHex(t, zstd22)},
	}
	for _, c := range refused {
		for _, o := range c.openers {
			t.Run(o.name+" refuses "+c.name, func(t *testing.T) {
				if _, err := o.read(bytes.NewReader(c.stream)); !IsTooLarge(err) || !errors.Is(err, ErrWindow) {
					t.Fatalf("%v, want TooLarge under ErrWindow", err)
				}
			})
		}
	}
	// A frame of one segment declares its content's size in place of a window. The module decodes a small *bytes.Buffer whole, into a
	// slice of that size, before a read.
	segment := "\x28\xb5\x2f\xfd\xa0" + halfGiB + "\x09\x00\x00x"
	for name, r := range map[string]io.Reader{"a stream": strings.NewReader(segment), "a buffer": bytes.NewBufferString(segment)} {
		t.Run("NewZstdReaderMax refuses a frame of one segment of 512 MiB in "+name, func(t *testing.T) {
			if _, err := zstdOpeners[1].read(r); !IsTooLarge(err) || !errors.Is(err, ErrWindow) {
				t.Fatalf("%v, want TooLarge under ErrWindow", err)
			}
		})
	}

	text := strings.Repeat("Package: hello\n", 68)
	for _, c := range []struct {
		name    string
		openers []opener
		stream  string
	}{
		{"xz -9 -T1", xzOpeners, xz9},
		{"xz -9 -T0", xzOpeners, xz9Threads},
		{"zstd -19", zstdOpeners, zstd19},
		{"zstd --ultra -21", zstdOpeners, zstd21},
	} {
		for _, o := range c.openers {
			t.Run(o.name+" reads "+c.name, func(t *testing.T) {
				if got, err := o.read(bytes.NewReader(fromHex(t, c.stream))); err != nil || got != text {
					t.Fatalf("%d bytes, %v", len(got), err)
				}
			})
		}
	}
}

// R-ARCH-028: every block of an xz stream gets a dictionary of its own, so the dictionaries together are bounded by what the stream
// decompresses to; a block that states its size gets no larger one. Unit; milliseconds; a stream of 6 KiB.
func TestR_ARCH_028_TheDictionariesOfAnXZStreamAreBoundedTogether(t *testing.T) {
	blocks := make([]string, 200)
	for i := range blocks {
		blocks[i] = "x"
	}
	for _, o := range append(xzOpeners,
		opener{"NewXZBlocksReader", func(r io.Reader) (io.Reader, error) { return NewXZBlocksReader(context.Background(), r, 1<<20, 64<<20) }},
		opener{"NewXZStreamsReader", func(r io.Reader) (io.Reader, error) {
			return NewXZStreamsReader(context.Background(), r, 1<<20, 64<<20)
		}},
	) {
		t.Run(o.name, func(t *testing.T) {
			if got, err := o.read(bytes.NewReader(xzOfBlocks(28, false, blocks...))); !IsTooLarge(err) || !errors.Is(err, ErrWindow) {
				t.Fatalf("200 blocks of a byte that declare 64 MiB each: %d bytes, %v", len(got), err)
			}
			if got, err := o.read(bytes.NewReader(xzOfBlocks(28, true, blocks...))); err != nil || got != strings.Join(blocks, "") {
				t.Fatalf("200 blocks that state their byte: %d bytes, %v", len(got), err)
			}
		})
	}
	t.Run("a block that decompresses to more than it states is refused", func(t *testing.T) {
		lie := xzOfBlocks(28, true, "xx")
		lie[14] = 1 // the stated size, and the header's CRC32 with it
		binary.LittleEndian.PutUint32(lie[20:], crc32.ChecksumIEEE(lie[12:20]))
		if _, err := xzOpeners[0].read(bytes.NewReader(lie)); !IsRefused(err) {
			t.Fatal(err)
		}
	})
}

// R-ARCH-028, formats/debian.md R-DEB-034: the xz readers verify the check of every block, and a failure of the source is the source's
// error and not a refusal of the content: a job tries the first again and gives the second up. Unit; microseconds; 100 bytes.
func TestR_ARCH_028_AnXZReaderVerifiesTheChecksAndKeepsTheSourcesError(t *testing.T) {
	stream := fromHex(t, xz9)
	broken := bytes.Clone(stream)
	broken[len(broken)-29] ^= 1 // the last byte of the block's CRC64
	lost := errors.New("the store is gone")
	for _, o := range xzOpeners {
		if _, err := o.read(bytes.NewReader(broken)); !IsRefused(err) {
			t.Errorf("%s: a wrong block check: %v", o.name, err)
		}
		for _, at := range []int{0, 5, 20, 50, len(stream) - 30, len(stream) - 5, len(stream)} {
			if _, err := o.read(io.MultiReader(bytes.NewReader(stream[:at]), iotest.ErrReader(lost))); !errors.Is(err, lost) {
				t.Errorf("%s: the source fails after %d bytes: %v", o.name, at, err)
			}
		}
	}
}
