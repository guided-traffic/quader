package xet

import (
	"errors"
	"io"
)

// The bounds of a xorb (xet-core constants.rs MAX_XORB_CHUNKS, MAX_XORB_BYTES).
const (
	// MaxXorbChunks is the most chunks a xorb holds.
	MaxXorbChunks = 8 << 10
	// MaxXorbBytes is the most its chunks decode to together.
	MaxXorbBytes = 64 << 20
)

// Chunk is where one chunk of a xorb lies: the offset of its header in the xorb, and the header.
type Chunk struct {
	Offset int64
	Header ChunkHeader
}

// Xorb is the index of a read xorb: its chunks in order. The bytes stay where the caller keeps them.
type Xorb struct {
	Chunks []Chunk
	// Size is the length of the chunks in the xorb, headers included; a footer after them is not counted.
	Size int64
	// UncompressedBytes is what the chunks decode to together.
	UncompressedBytes int64
}

// ReadXorb reads a xorb's chunks from r up to its end or its footer (`XETBLOB`; xet-core 1.8.2 uploads a xorb without one, and
// what follows a footer is not read), decodes each to check it, and returns their index. It refuses a cut chunk, a header that
// ParseChunkHeader refuses, a payload that does not decode to its declared length, more than MaxXorbChunks chunks or more than
// MaxXorbBytes in all, and a xorb without a chunk. It holds one chunk at a time.
func ReadXorb(r io.Reader) (*Xorb, error) {
	x := &Xorb{}
	var head [ChunkHeaderSize]byte
	payload := make([]byte, 0, MaxCompressedChunkBytes)
	for {
		n, err := io.ReadFull(r, head[:])
		if errors.Is(err, io.EOF) {
			break
		}
		if n >= len(footerIdent) && string(head[:len(footerIdent)]) == footerIdent {
			break
		}
		if err != nil {
			return nil, cut(err, "a chunk header")
		}
		h, err := ParseChunkHeader(head[:])
		if err != nil {
			return nil, err
		}
		if len(x.Chunks) == MaxXorbChunks {
			return nil, malformed("a xorb holds at most %d chunks", MaxXorbChunks)
		}
		payload = payload[:h.CompressedLen]
		if _, err := io.ReadFull(r, payload); err != nil {
			return nil, cut(err, "a chunk's payload")
		}
		if _, err := DecodeChunk(h, payload); err != nil {
			return nil, err
		}
		x.UncompressedBytes += int64(h.UncompressedLen)
		if x.UncompressedBytes > MaxXorbBytes {
			return nil, malformed("a xorb decodes to more than %d bytes", MaxXorbBytes)
		}
		x.Chunks = append(x.Chunks, Chunk{Offset: x.Size, Header: h})
		x.Size += ChunkHeaderSize + int64(h.CompressedLen)
	}
	if len(x.Chunks) == 0 {
		return nil, malformed("a xorb holds no chunk")
	}
	return x, nil
}

func cut(err error, what string) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return malformed("%s is cut", what)
	}
	return err
}

// WriteChunks writes the decoded bytes of the chunks start to end (end exclusive) of the xorb x indexes, read from ra, which holds
// the xorb's bytes, to w and returns how many it wrote. A range outside the xorb is refused, and so is a chunk whose header in ra
// differs from the index or that does not decode to its declared length.
func (x *Xorb) WriteChunks(w io.Writer, ra io.ReaderAt, start, end uint32) (int64, error) {
	if start >= end || int64(end) > int64(len(x.Chunks)) {
		return 0, malformed("chunks %d to %d are not within the xorb's %d", start, end, len(x.Chunks))
	}
	var written int64
	buf := make([]byte, ChunkHeaderSize+MaxCompressedChunkBytes)
	for _, c := range x.Chunks[start:end] {
		b := buf[:ChunkHeaderSize+int(c.Header.CompressedLen)]
		if _, err := ra.ReadAt(b, c.Offset); err != nil {
			return written, cut(err, "a chunk")
		}
		h, err := ParseChunkHeader(b[:ChunkHeaderSize])
		if err != nil {
			return written, err
		}
		if h != c.Header {
			return written, malformed("the chunk at %d differs from the xorb's index", c.Offset)
		}
		data, err := DecodeChunk(h, b[ChunkHeaderSize:])
		if err != nil {
			return written, err
		}
		n, err := w.Write(data)
		written += int64(n)
		if err != nil {
			return written, err
		}
	}
	return written, nil
}

// WriteSegment writes the bytes a shard's segment names of the xorb x indexes, read from ra, to w. It refuses a segment of another
// xorb's hash than named, a chunk range past the xorb's end, and a range that decodes to another length than the segment declares.
func (x *Xorb) WriteSegment(w io.Writer, ra io.ReaderAt, hash Hash, s Segment) error {
	if s.Xorb != hash {
		return malformed("the segment names xorb %s, not %s", s.Xorb, hash)
	}
	if s.Start >= s.End {
		return malformed("the segment's chunks %d to %d are empty", s.Start, s.End)
	}
	if int64(s.End) > int64(len(x.Chunks)) {
		return malformed("the segment ends at chunk %d, past the xorb's %d", s.End, len(x.Chunks))
	}
	var want int64
	for _, c := range x.Chunks[s.Start:s.End] {
		want += int64(c.Header.UncompressedLen)
	}
	if want != int64(s.Bytes) {
		return malformed("the segment declares %d bytes, its chunks hold %d", s.Bytes, want)
	}
	_, err := x.WriteChunks(w, ra, s.Start, s.End)
	return err
}
