package repository

import (
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"io"
	"slices"
	"strings"
)

// The confirmation of a configuration change that shadows (R-REPO-048 "Configuration changes", Q-REPO-53370): one opaque string,
//
//	<digest of the two lists> [ "." base64url( <key of the candidates> <covered names, one bit each, deflated> ) ]
//
// It covers names, not the two lists of one moment: every name its answer listed, and every name the confirmation sent with that
// request covered. A name's bit is its position among the change's candidates, which every send computes from stored rows, so a name
// that is listed only next time has its position already. Nothing signs the value: who may confirm may make the change, and what is
// stored and audited is the check of the storing request.

const (
	// maxShadowConfirmation bounds the encoded value, which travels in a URL and in a Terraform configuration. It holds the bits of
	// 10,000 candidates whatever their pattern, as many names as one check reads the stored state of; a longer value is left out and
	// the confirmation is the digest of the two lists alone.
	maxShadowConfirmation = 2048
	// shadowKeyBytes is the length of the candidates' key.
	shadowKeyBytes = 16
)

// confirmShadowing reports whether the confirmation a request sent covers every name its own check lists, and where it does not, the
// confirmation of the refusal. Over the candidates it was made for, a value covers the names of its bits; over others (a package came
// or went beside the change), exactly the two lists of its answer.
func confirmShadowing(sent string, cands []ShadowCandidate, shadowed, unchecked []string) (bool, string) {
	if len(sent) > maxShadowConfirmation {
		sent = ""
	}
	digest := shadowDigest(shadowed, unchecked)
	sentDigest, sentCover, _ := strings.Cut(sent, ".")
	// Compared in constant time, as every presented value is (R-AUTH-023).
	if subtle.ConstantTimeCompare([]byte(sentDigest), []byte(digest)) == 1 {
		return true, ""
	}
	names := candidateNames(cands)
	key := candidatesKey(names)
	covered := decodeCover(sentCover, key, len(names))
	all := true
	for _, list := range [][]string{shadowed, unchecked} {
		for _, n := range list {
			i, _ := slices.BinarySearch(names, n)
			at, bit := i/8, byte(1)<<(i%8)
			all = all && covered[at]&bit != 0
			covered[at] |= bit
		}
	}
	if all {
		return true, ""
	}
	if next := digest + "." + base64.RawURLEncoding.EncodeToString(append(key, deflated(covered)...)); len(next) <= maxShadowConfirmation {
		return false, next
	}
	return false, digest
}

// shadowDigest is the SHA-256 of the names of the two lists, each list in order, in hex.
func shadowDigest(shadowed, unchecked []string) string {
	h := sha256.New()
	for _, n := range shadowed {
		_, _ = h.Write([]byte("s\x00" + n + "\x00"))
	}
	for _, n := range unchecked {
		_, _ = h.Write([]byte("u\x00" + n + "\x00"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// candidateNames are the names of the candidates, listed or not, sorted and without repeats: the positions of the covered names.
func candidateNames(cands []ShadowCandidate) []string {
	names := make([]string, len(cands))
	for i, c := range cands {
		names[i] = c.Name
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// candidatesKey is the start of the SHA-256 of the candidates' names: a value's bits count only over the names they were made for.
func candidatesKey(names []string) []byte {
	h := sha256.New()
	for _, n := range names {
		_, _ = h.Write([]byte(n + "\x00"))
	}
	return h.Sum(nil)[:shadowKeyBytes]
}

// decodeCover reads the covered names of a confirmation over n candidates of this key, one bit each. A value of another key, of another
// encoding or of another length covers none; the inflate ends one byte past the length n asks for.
func decodeCover(cover string, key []byte, n int) []byte {
	none := make([]byte, (n+7)/8)
	raw, err := base64.RawURLEncoding.DecodeString(cover)
	if err != nil || len(raw) < len(key) || subtle.ConstantTimeCompare(raw[:len(key)], key) != 1 {
		return none
	}
	in := bytes.NewReader(raw[len(key):])
	bits, err := io.ReadAll(io.LimitReader(flate.NewReader(in), int64(len(none))+1))
	if err != nil || len(bits) != len(none) || in.Len() != 0 {
		return none
	}
	return bits
}

// deflated is the compressed form of the covered names' bits.
func deflated(bits []byte) []byte {
	var b bytes.Buffer
	w, _ := flate.NewWriter(&b, flate.BestCompression) // fails only for a level that does not exist
	_, _ = w.Write(bits)                               // a bytes.Buffer takes every write
	_ = w.Close()
	return b.Bytes()
}
