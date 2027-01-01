package untrusted

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// R-CUR-034: every limit of a document reader names itself: the refusal carries the key of what was counted, the most Quader takes and
// what it met, so a failed download says that Quader refused the file and at which limit. Unit; milliseconds; documents and streams of
// at most 256 KiB.
func TestR_CUR_034_EveryLimitOfADocumentReaderNamesItself(t *testing.T) {
	const mib = 1 << 20
	read := func(r io.Reader, err error) error {
		if err == nil {
			_, err = io.Copy(io.Discard, r)
		}
		return err
	}
	far, _ := farMatch(t)
	later := append(frame(12, rawBlock([]byte("hello"), true)), fromHex(t, zstd22)...)
	for _, c := range []struct {
		name         string
		err          error
		key          errs.BoundKey
		limit, value int64
	}{
		{"the bytes read at once", func() error { _, err := ReadAll(strings.NewReader("abcd"), 3); return err }(), errs.BoundReadBytes, 3, 4},
		{"the depth of a JSON document", CheckJSON([]byte(`[[[1]]]`), Limits{JSONDepth: 2}), errs.BoundUpstreamDocumentDepth, 2, 3},
		{"the depth of an XML document", CheckXML([]byte(`<a><b><c/></b></a>`), Limits{XMLDepth: 2}), errs.BoundUpstreamDocumentDepth, 2, 3},
		{"the bytes of a MessagePack document", CheckMsgpack([]byte("\x93\x01\x02\x03"), Limits{DocumentBytes: 3}), errs.BoundReadBytes, 3, 4},
		{"the values of a MessagePack document", CheckMsgpack([]byte("\x93\x01\x02\x03"), Limits{JSONMembers: 2}), errs.BoundUpstreamDocumentValues, 2, 4},
		{"the depth of a MessagePack document", CheckMsgpack([]byte("\x91\x91\x91\x01"), Limits{JSONDepth: 2}), errs.BoundUpstreamDocumentDepth, 2, 3},
		{"the bytes of a line", WalkText([]byte("ab\nabcd"), "\n", 9, func([]byte) error { return nil }, PieceBytes(3)), errs.BoundUpstreamDocumentLineBytes, 3, 4},
		{
			"the bytes of a signature", func() error { _, err := OpenPGPSignatures(make([]byte, MaxOpenPGPInput+1)); return err }(),
			errs.BoundSignatureBytes, MaxOpenPGPInput, MaxOpenPGPInput + 1,
		},
		{"the packets of a signature", func() error {
			_, err := OpenPGPSignatures(bytes.Repeat([]byte{0xC2, 0}, MaxOpenPGPPackets+1))
			return err
		}(), errs.BoundSignaturePackets, MaxOpenPGPPackets, MaxOpenPGPPackets + 1},
		{"the content of a Zstandard stream", read(NewZstdReaderWindow(t.Context(), bytes.NewReader(append([]byte("\x28\xb5\x2f\xfd\xa0\x00\x00\x02\x00"),
			runBlock('x', zstdBlock, true)...)), 100<<10, MaxWindow)), errs.BoundReadBytes, 100 << 10, 100<<10 + 1},
		{"the size a Zstandard frame states", read(NewZstdReaderByNeed(t.Context(), bytes.NewReader(append([]byte("\x28\xb5\x2f\xfd\xa0\x00\x00\x02\x00"),
			runBlock('x', zstdBlock, true)...)), 100<<10, MaxWindow)), errs.BoundReadBytes, 100 << 10, 100<<10 + 1},
		{"the dictionary of an xz block", read(NewXZReader(t.Context(), bytes.NewReader(xzOfBlocks(29, false, "x")), Limits{})), errs.BoundDecoderWindowBytes, MaxWindow, 96 * mib},
		{
			"the dictionaries of an xz stream", read(NewXZReader(t.Context(), bytes.NewReader(xzOfBlocks(28, false, "x", "x", "x")), Limits{})),
			errs.BoundDecoderWindowBytes, MaxWindow + dictPerByte, 128 * mib,
		},
		{
			"the dictionaries of an lzip stream", read(NewLzipReader(t.Context(), bufio.NewReader(strings.NewReader(strings.Repeat(lzipOf(t, "", 26), 2))), mib), nil),
			errs.BoundDecoderWindowBytes, MaxWindow, 128 * mib,
		},
		{
			"the dictionary of an lzip member", read(NewLzipReader(t.Context(), bufio.NewReader(strings.NewReader(lzipOf(t, "", 27))), mib), nil),
			errs.BoundDecoderWindowBytes, MaxWindow, 128 * mib,
		},
		{"the window of a Zstandard frame", read(NewZstdReader(t.Context(), bytes.NewReader(fromHex(t, zstd22)), Limits{})), errs.BoundDecoderWindowBytes, MaxWindow, MaxWindow + 1},
		{"the window the content needs", func() error { _, _, err := byNeed(far, zstdBlock); return err }(), errs.BoundDecoderWindowBytes, zstdBlock, 0},
		{"the window of a later frame", func() error { _, _, err := byNeed(later, MaxWindow); return err }(), errs.BoundDecoderWindowBytes, MaxWindow, 128 * mib},
		{"the window of a container's piece", func() error {
			z, err := NewZstdPieces(t.Context(), nil, zstdBlock)
			if err != nil {
				return err
			}
			defer z.Close()
			_, err = z.Piece(strings.NewReader("\x28\xb5\x2f\xfd\xa0\x00\x00\x04\x00"), 4*zstdBlock/2)
			return err
		}(), errs.BoundDecoderWindowBytes, zstdBlock, 2 * zstdBlock},
	} {
		b, ok := errs.BoundOf(c.err)
		if c.value == 0 && b.Value > b.Limit { // how far back the content reaches is the stream's
			c.value = b.Value
		}
		if want := (errs.Bound{Key: c.key, Limit: c.limit, Value: c.value}); !IsTooLarge(c.err) || !ok || b != want {
			t.Errorf("R-CUR-034 %s: %v with the bound %+v (%t), want %+v", c.name, c.err, b, ok, want)
		}
		if b.Key == errs.BoundDecoderWindowBytes && !errors.Is(c.err, ErrWindow) {
			t.Errorf("R-CUR-034 %s: %v is not under ErrWindow", c.name, c.err)
		}
	}

	// A list past its bound names the entries, a document nested past its bound the levels: a reader asks for the one it means.
	many := WalkArray(json.NewDecoder(strings.NewReader("[1,2,3]")), 2, func() error { return nil })
	deep := CheckJSON([]byte(`[[[1]]]`), Limits{JSONDepth: 2})
	is := func(err error, keys ...errs.BoundKey) bool { _, ok := errs.BoundIs(err, keys...); return ok }
	if !is(many, errs.BoundUpstreamListEntries) || is(deep, errs.BoundUpstreamListEntries, errs.BoundUpstreamDocumentLines) ||
		!is(deep, errs.BoundUpstreamDocumentLines, errs.BoundUpstreamDocumentDepth) || is(nil, errs.BoundReadBytes) {
		t.Errorf("R-CUR-034 BoundIs takes one bound for another: %v, %v", many, deep)
	}
}
