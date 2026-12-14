package xet

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

// shardTag opens every shard (xet-core shard_format.rs MDB_SHARD_HEADER_TAG).
var shardTag = [32]byte{
	'H', 'F', 'R', 'e', 'p', 'o', 'M', 'e', 't', 'a', 'D', 'a', 't', 'a', 0, 85, 105, 103, 69, 106, 123,
	129, 87, 131, 165, 189, 217, 92, 205, 209, 74, 169,
}

const (
	// shardVersion is the header version xet-core 1.8.2 writes (MDB_SHARD_HEADER_VERSION).
	shardVersion = 2
	// entrySize is the length of every entry of a shard's sections: a header, a segment, a verification entry, the metadata
	// extension, and the CAS section's entries alike.
	entrySize = 48
	// The flags of a file entry's header (file_structs.rs).
	flagVerification = 1 << 31
	flagMetadataExt  = 1 << 30
)

// Shard is what a shard says of its files.
type Shard struct {
	Files []File
}

// File is one file entry of a shard: its segments in order, the file read back by joining their bytes.
type File struct {
	// Hash is Xet's hash of the file, which Quader does not check (Q-HF-66).
	Hash     Hash
	Segments []Segment
	// Verification holds one range hash per segment when the file carries them, else nothing.
	Verification []Hash
	// SHA256 is the file's SHA-256 from the metadata extension (Hash.Digest gives the bytes) when HasSHA256 is set;
	// huggingface_hub always passes it.
	SHA256    Hash
	HasSHA256 bool
}

// Size is the length of the file: the sum of its segments' bytes.
func (f *File) Size() int64 {
	var n int64
	for _, s := range f.Segments {
		n += int64(s.Bytes)
	}
	return n
}

// Segment names a range of a xorb's chunks: Start to End, End exclusive, decoding to Bytes bytes.
type Segment struct {
	Xorb  Hash
	Flags uint32
	Bytes uint32
	Start uint32
	End   uint32
}

// ReadShard reads a shard of at most maxBytes from r: the header, the file entries up to the bookend that ends them, and the CAS
// section up to its bookend, whose entries it skips. What follows (the lookup tables and the footer of a shard written to disk;
// xet-core 1.8.2 uploads a shard without them) is not read. It refuses another tag or header version, a cut entry, a segment whose
// chunk range is empty or past MaxXorbChunks or whose bytes are above MaxXorbBytes, and a shard longer than maxBytes before its
// CAS section ends. What it holds is about as long as the file section it read.
func ReadShard(r io.Reader, maxBytes int64) (*Shard, error) {
	sr := &shardReader{r: io.LimitReader(r, maxBytes), left: maxBytes}
	head, err := sr.next(entrySize)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(head[:32], shardTag[:]) {
		return nil, malformed("not a shard: the tag differs")
	}
	if v := binary.LittleEndian.Uint64(head[32:]); v != shardVersion {
		return nil, malformed("shard header version %d; 2 is read", v)
	}
	s := &Shard{}
	for {
		f, end, err := sr.file()
		if err != nil {
			return nil, err
		}
		if end {
			break
		}
		s.Files = append(s.Files, f)
	}
	if err := sr.skipCAS(); err != nil {
		return nil, err
	}
	return s, nil
}

type shardReader struct {
	r    io.Reader
	left int64
	buf  [entrySize]byte
}

// next reads the next n bytes of at most one entry.
func (sr *shardReader) next(n int) ([]byte, error) {
	if int64(n) > sr.left {
		return nil, malformed("the shard is longer than its bound")
	}
	if _, err := io.ReadFull(sr.r, sr.buf[:n]); err != nil {
		return nil, cut(err, "a shard entry")
	}
	sr.left -= int64(n)
	return sr.buf[:n], nil
}

// file reads one file entry; end reports the bookend that closes the section.
func (sr *shardReader) file() (File, bool, error) {
	b, err := sr.next(entrySize)
	if err != nil {
		return File{}, false, err
	}
	f := File{Hash: Hash(b[:32])}
	if f.Hash.bookend() {
		return File{}, true, nil
	}
	flags := binary.LittleEndian.Uint32(b[32:])
	n := binary.LittleEndian.Uint32(b[36:])
	// The entries that follow must fit in what is left of the shard, so no count is trusted beyond the bytes there.
	if int64(n)*entrySize > sr.left {
		return File{}, false, malformed("a file declares %d segments, more than the shard holds", n)
	}
	for range n {
		if b, err = sr.next(entrySize); err != nil {
			return File{}, false, err
		}
		seg := Segment{
			Xorb:  Hash(b[:32]),
			Flags: binary.LittleEndian.Uint32(b[32:]),
			Bytes: binary.LittleEndian.Uint32(b[36:]),
			Start: binary.LittleEndian.Uint32(b[40:]),
			End:   binary.LittleEndian.Uint32(b[44:]),
		}
		if err := checkSegment(seg); err != nil {
			return File{}, false, err
		}
		f.Segments = append(f.Segments, seg)
	}
	if flags&flagVerification != 0 {
		for range n {
			if b, err = sr.next(entrySize); err != nil {
				return File{}, false, err
			}
			f.Verification = append(f.Verification, Hash(b[:32]))
		}
	}
	if flags&flagMetadataExt != 0 {
		if b, err = sr.next(entrySize); err != nil {
			return File{}, false, err
		}
		f.SHA256, f.HasSHA256 = Hash(b[:32]), true
	}
	return f, false, nil
}

func checkSegment(s Segment) error {
	switch {
	case s.Start >= s.End:
		return malformed("a segment's chunks %d to %d are empty", s.Start, s.End)
	case s.End > MaxXorbChunks:
		return malformed("a segment ends at chunk %d, past a xorb's %d", s.End, MaxXorbChunks)
	case s.Bytes > MaxXorbBytes:
		return malformed("a segment declares %d bytes, above a xorb's %d", s.Bytes, MaxXorbBytes)
	}
	return nil
}

// skipCAS skips the CAS section: a header naming its count of entries, the entries, up to the bookend.
func (sr *shardReader) skipCAS() error {
	for {
		b, err := sr.next(entrySize)
		if err != nil {
			return err
		}
		if Hash(b[:32]).bookend() {
			return nil
		}
		skip := int64(binary.LittleEndian.Uint32(b[36:])) * entrySize
		if skip > sr.left {
			return malformed("a CAS entry declares more than the shard holds")
		}
		n, err := io.CopyN(io.Discard, sr.r, skip)
		sr.left -= n
		if err != nil {
			if errors.Is(err, io.EOF) {
				return malformed("the CAS section is cut")
			}
			return err
		}
	}
}
