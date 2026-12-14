package xet

import (
	"io"
	"strconv"
	"strings"
)

// Synthesized xorbs (formats/huggingface.md R-HF-034, Q-HF-67): Quader serves a stored file to hf_xet as xorbs it builds from the file's
// bytes, never chunked or stored. The file is cut into chunks of [SynthChunkBytes], the last shorter, each written with scheme 0 behind
// its header; xorb n holds chunks [SynthXorbChunks]·n to [SynthXorbChunks]·n + 999, so every offset is arithmetic. The main installation
// and a Bastion (bastion.md R-BAS-054, Q-BAS-570) build the same bytes from the same file with these functions.
//
//	file      | c0 | c1 | … | c999 | c1000 | …        chunks of 65,536 bytes
//	xorb 0    [h c0][h c1] … [h c999]                h: the 8-byte header, scheme 0
//	xorb 1    [h c1000] …
const (
	// SynthChunkBytes is the length of a full chunk of a synthesized xorb: within hf_xet's 128 KiB.
	SynthChunkBytes = 65536
	// SynthXorbChunks is how many chunks a synthesized xorb holds: 65,544,000 bytes at most, within hf_xet's 64 MiB.
	SynthXorbChunks = 1000
	// SynthChunkSpan is a full chunk in a synthesized xorb, its header included.
	SynthChunkSpan = SynthChunkBytes + ChunkHeaderSize
)

// SynthXorbCount is how many xorbs a file of size bytes has.
func SynthXorbCount(size int64) int64 {
	chunks := (size + SynthChunkBytes - 1) / SynthChunkBytes
	return (chunks + SynthXorbChunks - 1) / SynthXorbChunks
}

// SynthXorbSpan is where xorb n of a file of size bytes lies in the file (offset, length) and how long it is with its chunks' headers.
func SynthXorbSpan(size, n int64) (offset, length, xorbBytes int64) {
	offset = n * SynthXorbChunks * SynthChunkBytes
	length = min(size-offset, SynthXorbChunks*SynthChunkBytes)
	chunks := (length + SynthChunkBytes - 1) / SynthChunkBytes
	return offset, length, length + chunks*ChunkHeaderSize
}

// SynthFileRange is the one range of the file whose bytes stand within bytes first to last of xorb n: from the first chunk byte at or
// after first to the last at or before last. length is 0 when the range holds headers alone.
func SynthFileRange(size, n, first, last int64) (offset, length int64) {
	base, _, _ := SynthXorbSpan(size, n)
	from, to := int64(-1), int64(-1)
	for k := first / SynthChunkSpan; k <= last/SynthChunkSpan; k++ {
		ds := k*SynthChunkSpan + ChunkHeaderSize
		l := synthChunkLen(size, n, k)
		a, b := max(first, ds), min(last, ds+l-1)
		if a > b {
			continue
		}
		if from < 0 {
			from = base + k*SynthChunkBytes + (a - ds)
		}
		to = base + k*SynthChunkBytes + (b - ds)
	}
	if from < 0 {
		return 0, 0
	}
	return from, to - from + 1
}

// synthChunkLen is the length of chunk k of xorb n of a file of size bytes.
func synthChunkLen(size, n, k int64) int64 {
	off := (n*SynthXorbChunks + k) * SynthChunkBytes
	return min(SynthChunkBytes, size-off)
}

// WriteSynthXorb writes bytes first to last of xorb n of a file of size bytes to w: each chunk's 8-byte header of scheme 0 and its bytes,
// read in order from body, which holds the file's bytes of [SynthFileRange].
func WriteSynthXorb(w io.Writer, body io.Reader, size, n, first, last int64) error {
	for k := first / SynthChunkSpan; k <= last/SynthChunkSpan; k++ {
		hs := k * SynthChunkSpan
		l := synthChunkLen(size, n, k)
		head := ChunkHeader{CompressedLen: uint32(l), Scheme: SchemeNone, UncompressedLen: uint32(l)}.Append(nil) //nolint:gosec // G115: at most 65,536
		if a, b := max(first, hs), min(last, hs+ChunkHeaderSize-1); a <= b {
			if _, err := w.Write(head[a-hs : b-hs+1]); err != nil {
				return err
			}
		}
		ds := hs + ChunkHeaderSize
		if a, b := max(first, ds), min(last, ds+l-1); a <= b {
			if _, err := io.CopyN(w, body, b-a+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// OneRange reads one byte range of RFC 9110 section 14.1.2 against a body of size bytes, its last byte cut at the end: bytes=a-b,
// bytes=a- or bytes=-n. Several ranges, another unit and a first byte at or past the end are not one range (ok false), which a xorb
// link and a reconstruction answer 416 (R-HF-034).
func OneRange(header string, size int64) (first, last int64, ok bool) {
	spec, found := strings.CutPrefix(strings.TrimSpace(header), "bytes=")
	if !found || strings.Contains(spec, ",") || size <= 0 {
		return 0, 0, false
	}
	a, b, found := strings.Cut(strings.TrimSpace(spec), "-")
	if !found {
		return 0, 0, false
	}
	if a == "" {
		n, err := strconv.ParseInt(b, 10, 64)
		if err != nil || n <= 0 {
			return 0, 0, false
		}
		return max(size-n, 0), size - 1, true
	}
	first, err := strconv.ParseInt(a, 10, 64)
	if err != nil || first < 0 || first >= size {
		return 0, 0, false
	}
	last = size - 1
	if b != "" {
		l, err := strconv.ParseInt(b, 10, 64)
		if err != nil || l < first {
			return 0, 0, false
		}
		last = min(l, size-1)
	}
	return first, last, true
}
