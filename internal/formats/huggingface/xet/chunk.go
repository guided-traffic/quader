package xet

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"

	"github.com/pierrec/lz4/v4"
)

// The bounds of a chunk (xet-core xorb_chunk_format.rs, constants.rs).
const (
	// ChunkHeaderSize is the length of a chunk's header.
	ChunkHeaderSize = 8
	// MaxChunkBytes is the most a chunk holds uncompressed: MAX_CHUNK_SIZE, twice the target of 64 KiB.
	MaxChunkBytes = 128 << 10
	// MaxCompressedChunkBytes is the most a chunk's payload may declare: twice MaxChunkBytes, as xet-core's header check.
	MaxCompressedChunkBytes = 2 * MaxChunkBytes
)

// Scheme is how a chunk's payload is stored.
type Scheme uint8

// The schemes of xet-core 1.8.2 (compression_scheme.rs). Its "auto" (99) is a choice of the writer and never stands in a header.
const (
	// SchemeNone stores the bytes as they are; the only scheme Quader writes (R-HF-034).
	SchemeNone Scheme = 0
	// SchemeLZ4 stores one or more LZ4 frames.
	SchemeLZ4 Scheme = 1
	// SchemeBG4LZ4 splits the bytes into four groups by their position modulo 4, joins the groups and stores that as LZ4 frames.
	SchemeBG4LZ4 Scheme = 2
)

// ChunkHeader is a chunk's 8-byte header: version 0, the payload's length (3 bytes, little-endian), the scheme, and the length of
// the bytes it decodes to (3 bytes, little-endian).
type ChunkHeader struct {
	CompressedLen   uint32
	Scheme          Scheme
	UncompressedLen uint32
}

// footerIdent opens a xorb's footer where the next chunk header would stand; a header never begins with it.
const footerIdent = "XETBLOB"

// ParseChunkHeader reads the header in b, which holds ChunkHeaderSize bytes, and refuses a version other than 0, an unknown
// scheme and a length above its bound.
func ParseChunkHeader(b []byte) (ChunkHeader, error) {
	if len(b) != ChunkHeaderSize {
		return ChunkHeader{}, malformed("a chunk header has %d bytes, not %d", ChunkHeaderSize, len(b))
	}
	if b[0] != 0 {
		return ChunkHeader{}, malformed("chunk header version %d; only 0 is defined", b[0])
	}
	h := ChunkHeader{
		CompressedLen:   uint32(b[1]) | uint32(b[2])<<8 | uint32(b[3])<<16,
		Scheme:          Scheme(b[4]),
		UncompressedLen: uint32(b[5]) | uint32(b[6])<<8 | uint32(b[7])<<16,
	}
	switch {
	case h.Scheme > SchemeBG4LZ4:
		return ChunkHeader{}, malformed("chunk scheme %d is not 0, 1 or 2", h.Scheme)
	case h.CompressedLen > MaxCompressedChunkBytes:
		return ChunkHeader{}, malformed("a chunk declares %d stored bytes, above %d", h.CompressedLen, MaxCompressedChunkBytes)
	case h.UncompressedLen > MaxChunkBytes:
		return ChunkHeader{}, malformed("a chunk declares %d bytes, above %d", h.UncompressedLen, MaxChunkBytes)
	case h.Scheme == SchemeNone && h.CompressedLen != h.UncompressedLen:
		return ChunkHeader{}, malformed("a chunk of scheme 0 declares %d stored and %d bytes", h.CompressedLen, h.UncompressedLen)
	}
	return h, nil
}

// Append appends the header's 8 bytes to dst: the version 0 below the compressed length, the scheme below the uncompressed one,
// each length in the 3 bytes above its neighbour.
func (h ChunkHeader) Append(dst []byte) []byte {
	dst = binary.LittleEndian.AppendUint32(dst, h.CompressedLen<<8)
	return binary.LittleEndian.AppendUint32(dst, h.UncompressedLen<<8|uint32(h.Scheme))
}

// AppendChunk appends data as one chunk of scheme 0, its header and its bytes, to dst. A chunk holds at most MaxChunkBytes.
func AppendChunk(dst, data []byte) ([]byte, error) {
	if len(data) > MaxChunkBytes {
		return dst, malformed("a chunk holds at most %d bytes, not %d", MaxChunkBytes, len(data))
	}
	n := uint32(len(data)) //nolint:gosec // G115: at most MaxChunkBytes, checked above
	dst = ChunkHeader{CompressedLen: n, Scheme: SchemeNone, UncompressedLen: n}.Append(dst)
	return append(dst, data...), nil
}

// DecodeChunk decodes a chunk's payload, which holds exactly h.CompressedLen bytes, and refuses it unless it decodes to exactly
// h.UncompressedLen bytes. An LZ4 frame is stopped at the first byte past the declared length.
func DecodeChunk(h ChunkHeader, payload []byte) ([]byte, error) {
	if len(payload) != int(h.CompressedLen) {
		return nil, malformed("a chunk's payload has %d bytes, its header declares %d", len(payload), h.CompressedLen)
	}
	switch h.Scheme {
	case SchemeNone:
		return payload, nil
	case SchemeLZ4:
		return decodeLZ4(payload, int(h.UncompressedLen))
	case SchemeBG4LZ4:
		grouped, err := decodeLZ4(payload, int(h.UncompressedLen))
		if err != nil {
			return nil, err
		}
		return regroup(grouped), nil
	}
	return nil, malformed("chunk scheme %d is not 0, 1 or 2", h.Scheme)
}

// errPastDeclared stops the LZ4 decoder at the first byte past the declared length.
var errPastDeclared = errors.New("past the declared length")

// bounded collects at most max bytes and fails the write that would cross it.
type bounded struct {
	buf []byte
	max int
}

func (b *bounded) Write(p []byte) (int, error) {
	if len(b.buf)+len(p) > b.max {
		return 0, errPastDeclared
	}
	b.buf = append(b.buf, p...)
	return len(p), nil
}

// decodeLZ4 decodes the LZ4 frames of payload, as lz4_flex's FrameDecoder reads them one after another, into exactly n bytes.
// The decoder holds at most one block of the frame's declared block size (4 MiB at most) beside the n bytes.
func decodeLZ4(payload []byte, n int) ([]byte, error) {
	out := &bounded{buf: make([]byte, 0, n), max: n}
	if _, err := io.Copy(out, lz4.NewReader(bytes.NewReader(payload))); err != nil {
		if errors.Is(err, errPastDeclared) {
			return nil, malformed("a chunk decodes past its declared %d bytes", n)
		}
		return nil, malformed("a chunk's LZ4 frame: %v", err)
	}
	if len(out.buf) != n {
		return nil, malformed("a chunk decodes to %d bytes, its header declares %d", len(out.buf), n)
	}
	return out.buf, nil
}

// regroup undoes xet-core's bg4_split: the bytes at positions 4i, 4i+1, 4i+2 and 4i+3 were stored as four groups one after
// another, the first groups one byte longer when the length is not a multiple of 4.
func regroup(g []byte) []byte {
	n := len(g)
	split, rem := n/4, n%4
	var start [4]int
	for k := 1; k < 4; k++ {
		size := split
		if rem > k-1 {
			size++
		}
		start[k] = start[k-1] + size
	}
	out := make([]byte, n)
	for i := range out {
		out[i] = g[start[i%4]+i/4]
	}
	return out
}
