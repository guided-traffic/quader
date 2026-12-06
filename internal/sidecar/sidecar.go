// Package sidecar is the checksum file of a stored file (storage.md R-STOR-010): `<file>.sha256`, `.sha512`, `.sha1` and `.md5`
// beside a file, which build tools fetch to check what they downloaded and upload to state what they deployed. A format opts in
// with the catalogue fact catalog.Facts.ChecksumSidecars; its protocol then answers a sidecar path that no item has from the
// digests Quader computed of the file itself, and checks an uploaded sidecar against them. The generic layer answers /files/
// with these functions, and a path-shaped format calls the same ones from its route.
//
// It is a leaf: the standard library and the error kinds only, so the generic layer, a format and the conformance kit spell one
// rule. The pending declarations of a sidecar uploaded before its file are rows of the item store (internal/items).
package sidecar

import (
	"bytes"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// Algorithm is the digest a sidecar holds, spelled as the suffix of its path without the dot.
type Algorithm string

// The algorithms of R-STOR-010, the four digests every blob carries (R-STOR-002).
const (
	SHA256 Algorithm = "sha256"
	SHA512 Algorithm = "sha512"
	SHA1   Algorithm = "sha1"
	MD5    Algorithm = "md5"
)

// Algorithms are the four, in the order the spec names them.
var Algorithms = [...]Algorithm{SHA256, SHA512, SHA1, MD5}

// Size is the length of the algorithm's digest in bytes; 0 for no algorithm of R-STOR-010.
func (a Algorithm) Size() int {
	switch a {
	case SHA256:
		return 32
	case SHA512:
		return 64
	case SHA1:
		return 20
	case MD5:
		return 16
	}
	return 0
}

// Suffix is the end of a sidecar's path: ".sha256".
func (a Algorithm) Suffix() string { return "." + string(a) }

// MaxPending is how many sidecars one principal may have uploaded before their files in one repository at a time: a constant, as
// generous as a build that uploads every checksum first needs (a release of 2,500 files with four sidecars each), and a bound on
// what one caller can leave in the table until storage.sidecars.pending_ttl removes it.
const MaxPending = 10_000

// MaxBody is the most of a sidecar's upload that is read: a digest in hex, with a file name after it as sha256sum writes it.
const MaxBody = 4096

// Split reads a path as the sidecar of a file: the file's path and the algorithm. ok is false for a path that ends in no
// algorithm's suffix, or in nothing but one (".sha1" names no file), and for a folder's path.
func Split(path string) (file string, a Algorithm, ok bool) {
	if strings.HasSuffix(path, "/") {
		return "", "", false
	}
	for _, alg := range Algorithms {
		file, found := strings.CutSuffix(path, alg.Suffix())
		if !found {
			continue
		}
		if file == "" || strings.HasSuffix(file, "/") {
			return "", "", false
		}
		return file, alg, true
	}
	return "", "", false
}

// Digests are a file's digests, raw bytes. The zero value holds none.
type Digests struct {
	SHA256, SHA512, SHA1, MD5 []byte
}

// Of is the digest of the algorithm, nil when the set does not hold it.
func (d Digests) Of(a Algorithm) []byte {
	switch a {
	case SHA256:
		return d.SHA256
	case SHA512:
		return d.SHA512
	case SHA1:
		return d.SHA1
	case MD5:
		return d.MD5
	}
	return nil
}

// With returns the set with the algorithm's digest set to v.
func (d Digests) With(a Algorithm, v []byte) Digests {
	switch a {
	case SHA256:
		d.SHA256 = v
	case SHA512:
		d.SHA512 = v
	case SHA1:
		d.SHA1 = v
	case MD5:
		d.MD5 = v
	}
	return d
}

// Body is the answer to a read of a sidecar: the lowercase hex of the digest, nothing else, as the build tools that fetch it
// expect (R-STOR-010). The answer is text/plain.
func Body(a Algorithm, d Digests) []byte {
	return []byte(hex.EncodeToString(d.Of(a)))
}

// ContentType is the media type of a sidecar's answer.
const ContentType = "text/plain; charset=utf-8"

// Parse reads the body of an uploaded sidecar: its first token is the digest in hex of the algorithm's length, upper or lower
// case. The rest is ignored: sha256sum and the like write the file's name after it. Anything else is 400 checksum_invalid,
// naming what was expected.
func Parse(a Algorithm, file string, body []byte) ([]byte, error) {
	fields := bytes.Fields(body)
	want := 2 * a.Size()
	if len(fields) == 0 {
		return nil, invalid(a, file, "the body is empty")
	}
	tok := fields[0]
	if len(tok) != want {
		return nil, invalid(a, file, "its first word has "+strconv.Itoa(len(tok))+" characters, not "+strconv.Itoa(want))
	}
	raw := make([]byte, a.Size())
	if _, err := hex.Decode(raw, tok); err != nil {
		return nil, invalid(a, file, "its first word is not hexadecimal")
	}
	return raw, nil
}

func invalid(a Algorithm, file, why string) error {
	return errs.E(errs.Invalid, errs.CodeChecksumInvalid,
		"The checksum file of "+file+" must hold its "+string(a)+" digest as "+strconv.Itoa(2*a.Size())+" hexadecimal characters; "+why+".",
		errs.WithExtension("path", file), errs.WithExtension("algorithm", string(a)))
}

// Mismatch is the refusal of a declared digest that differs from the one Quader computed of the file: 409 checksum_mismatch, with
// the file, the algorithm and both digests, so the client sees which of its files or checksums is wrong. pending says that the
// declaration was a sidecar uploaded before its file, which the file's upload is then refused for.
func Mismatch(a Algorithm, file string, declared, computed []byte, pending bool) error {
	detail := "The " + string(a) + " checksum declared for " + file + " is " + hex.EncodeToString(declared) +
		"; the file's content has " + hex.EncodeToString(computed) + "."
	if pending {
		detail += " The checksum file was uploaded before the file; nothing was stored. Upload the file again with its checksum file corrected, or wait until the declaration expires."
	} else {
		detail += " The file is kept as it is; the checksum file is not stored."
	}
	return errs.E(errs.Conflict, errs.CodeChecksumMismatch, detail,
		errs.WithExtension("path", file), errs.WithExtension("algorithm", string(a)),
		errs.WithExtension("declared", hex.EncodeToString(declared)), errs.WithExtension("computed", hex.EncodeToString(computed)))
}

// PendingLimit is the refusal of a sidecar uploaded before its file when the caller holds [MaxPending] such declarations in the
// repository: 429 pending_checksums_limit, with the bound and the time after which the oldest has expired.
func PendingLimit(file string, retry time.Duration) error {
	return errs.E(errs.RateLimited, errs.CodePendingChecksumsLimit,
		"The checksum file of "+file+" was uploaded before its file, and you hold "+strconv.Itoa(MaxPending)+
			" such checksums in this repository already. Upload the files they belong to, or retry after the oldest has expired.",
		errs.WithRetryAfter(retry), errs.WithExtension("path", file), errs.WithExtension("limit", MaxPending))
}
