// Package xet reads and writes Xet's objects by xet-core 1.8.2's definitions (R-HF-032): a chunk's 8-byte header and its payload,
// a xorb (its chunks one after another) and a shard (its file entries; the CAS section is skipped). Every object is untrusted:
// each read is bounded by the headers it meets, no chunk decompresses beyond its declared length, and a declared length above its
// bound refuses the object (R-ARCH-028). Nothing here hashes a chunk or a xorb or cuts a file into content-defined chunks
// (Q-HF-66, Q-HF-67): a file is checked by its SHA-256 alone, and the chunks Quader writes are cut by the caller.
//
// The package imports the standard library and github.com/pierrec/lz4/v4 (the LZ4 frame of schemes 1 and 2) only. Every refusal
// wraps [ErrMalformed].
package xet

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
)

// ErrMalformed is under every refusal of this package: a structure xet-core 1.8.2 would not write, a cut object, or a declared
// length above its bound.
var ErrMalformed = errors.New("xet: malformed object")

func malformed(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrMalformed}, args...)...)
}

// Hash is one of Xet's 32-byte hashes as an object carries it: four 64-bit words, each little-endian (xet-core's DataHash, written
// by write_hash). A xorb's hash, a file's hash, a verification entry and the SHA-256 of the metadata extension are all held so.
type Hash [32]byte

// String is xet-core's hexadecimal form (DataHash::hex), the one a URL names a xorb by: each word as 16 digits, most significant
// first. For the SHA-256 of a shard's metadata extension it is the file's SHA-256 as huggingface_hub passed it.
func (h Hash) String() string {
	var b [64]byte
	for w := range 4 {
		hex.Encode(b[16*w:16*w+16], binary.BigEndian.AppendUint64(nil, binary.LittleEndian.Uint64(h[8*w:])))
	}
	return string(b[:])
}

// Digest is the 32 bytes String spells: for the metadata extension, the file's SHA-256 as crypto/sha256 computes it.
func (h Hash) Digest() [32]byte {
	var d [32]byte
	for w := range 4 {
		binary.BigEndian.PutUint64(d[8*w:], binary.LittleEndian.Uint64(h[8*w:]))
	}
	return d
}

// HashOfDigest is the Hash whose Digest is d.
func HashOfDigest(d [32]byte) Hash {
	var h Hash
	for w := range 4 {
		binary.LittleEndian.PutUint64(h[8*w:], binary.BigEndian.Uint64(d[8*w:]))
	}
	return h
}

// ParseHash reads xet-core's hexadecimal form: 64 hexadecimal digits.
func ParseHash(s string) (Hash, error) {
	var d [32]byte
	if len(s) != 64 {
		return Hash{}, malformed("a hash has 64 hexadecimal digits, not %d", len(s))
	}
	if _, err := hex.Decode(d[:], []byte(s)); err != nil {
		return Hash{}, malformed("a hash is hexadecimal")
	}
	return HashOfDigest(d), nil
}

// bookend is the hash of the entry that ends a section of a shard: every bit set.
func (h Hash) bookend() bool {
	for _, b := range h {
		if b != 0xff {
			return false
		}
	}
	return true
}
