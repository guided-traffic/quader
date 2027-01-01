package manifest

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
)

// What the first bytes of a layer say of it (signatures.md R-SIG-063): a layer's media type is the pusher's word, so under an
// image's config its bytes decide. A signature, an attestation and an SBOM are JSON, XML or text documents, none of which begins as an
// archive.

// LayerHeadBytes is how much of a layer decides whether it begins as an archive: one block of a tar.
const LayerHeadBytes = 512

// MaxAttachmentLayers bounds the layers that are read of a manifest under an image's config. One with more, or with none, is no attachment.
const MaxAttachmentLayers = 128

// Stream is the compressed stream a layer begins as. The image scanning decompresses by the same list (internal/vuln/imagescan).
type Stream int

const (
	// StreamNone is a layer that begins as none of the streams: a plain tar or no archive.
	StreamNone Stream = iota
	StreamGzip
	StreamZstd
	// StreamZstdSkippable is a Zstandard stream whose first frame is a skippable one.
	StreamZstdSkippable
	StreamBzip2
	StreamXZ
)

// StreamOf names the compressed stream that begins with head, of which ten bytes decide.
func StreamOf(head []byte) Stream {
	magic := string(head[:min(len(head), 10)])
	switch {
	case strings.HasPrefix(magic, "\x1f\x8b"):
		return StreamGzip
	case strings.HasPrefix(magic, "\x28\xb5\x2f\xfd"):
		return StreamZstd
	case len(head) >= 4 && binary.LittleEndian.Uint32(head)&0xFFFFFFF0 == 0x184D2A50:
		return StreamZstdSkippable
	case beginsBzip2(magic):
		return StreamBzip2
	case strings.HasPrefix(magic, "\xfd7zXZ\x00"):
		return StreamXZ
	}
	return StreamNone
}

// beginsBzip2 reports whether a layer begins with all a bzip2 reader asks for: BZh, the level and the mark of a block or of the stream's
// end. A tar whose first file is named BZh… begins with the first three bytes alone and is a plain tar.
func beginsBzip2(magic string) bool {
	return len(magic) >= 10 && strings.HasPrefix(magic, "BZh") && magic[3] >= '1' && magic[3] <= '9' &&
		(magic[4:10] == "\x31\x41\x59\x26\x53\x59" || magic[4:10] == "\x17\x72\x45\x38\x50\x90")
}

// BeginsAsArchive reports whether a layer whose first LayerHeadBytes bytes are head (all of a shorter one) begins as an archive: a
// compressed stream, a tar header, which is a block whose checksum field holds the block's sum, or a block of zero bytes, a tar's end. An
// empty layer counts as one: it is no document.
func BeginsAsArchive(head []byte) bool {
	if len(head) == 0 || StreamOf(head) != StreamNone {
		return true
	}
	if len(head) < LayerHeadBytes {
		return false
	}
	block := head[:LayerHeadBytes]
	return tarHeader(block) || len(bytes.Trim(block, "\x00")) == 0
}

// The checksum field of a tar header: octal digits, counted as spaces in the sum.
const (
	tarSumAt  = 148
	tarSumEnd = 156
)

// tarHeader reports whether the checksum field of a block holds the block's sum, over its bytes unsigned or signed: readers take both.
func tarHeader(block []byte) bool {
	var want int64
	digits := 0
	for _, c := range bytes.TrimLeft(block[tarSumAt:tarSumEnd], " \x00") {
		if c < '0' || c > '7' {
			break
		}
		want, digits = want<<3|int64(c-'0'), digits+1
	}
	if digits == 0 {
		return false
	}
	var unsigned, signed int64
	for i, c := range block {
		if i >= tarSumAt && i < tarSumEnd {
			c = ' '
		}
		unsigned += int64(c)
		signed += int64(int8(c)) //nolint:gosec // the signed sum is the point
	}
	return want == unsigned || want == signed
}

// Layers is what is known of the layers of a manifest under an image's config.
type Layers int

const (
	// LayersUnread are layers of which one was not read and none read is an archive: a remote's manifest is stored before them.
	LayersUnread Layers = iota
	// LayersDocuments are layers that were all read, none of which begins as an archive.
	LayersDocuments
	// LayersArchive are layers of which one begins as an archive.
	LayersArchive
)

// ReadLayers reads the head of each of n layers, in order, up to the first that begins as an archive. head gives the first
// LayerHeadBytes bytes of layer i, or read false for one that cannot be read now.
func ReadLayers(n int, head func(i int) (b []byte, read bool)) Layers {
	out := LayersDocuments
	for i := range n {
		b, read := head(i)
		switch {
		case !read:
			out = LayersUnread
		case BeginsAsArchive(b):
			return LayersArchive
		}
	}
	return out
}

// ReadLayerHead reads the first LayerHeadBytes bytes of a layer and closes it.
func ReadLayerHead(r io.ReadCloser) ([]byte, error) {
	defer func() { _ = r.Close() }()
	b := make([]byte, LayerHeadBytes)
	n, err := io.ReadFull(r, b)
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		err = nil
	}
	return b[:n], err
}
