// Package registry reads, writes, signs and verifies the files of a Hex repository's registry v2 (R-HEX-004, R-HEX-016 of
// docs/spec/formats/hex.md): names, versions and packages/<name>, each a gzipped Signed message whose payload is a Names, Versions
// or Package message, and the key lists keys/intermediate and keys/signing of a repository that signs with root keys.
//
// The messages are read and written with protowire, without generated code, by the field numbers of hex_core 0.22.0's
// proto/hex_pb_{signed,names,versions,package}.proto (commit e15d3a2e3ad6). A field the package does not know is kept as the bytes
// it came in and written again after the known fields, so a file of an upstream that adds a field loses nothing (Q-HEX-44).
//
// A repository that signs with one key (Quader's own, Q-HEX-3) signs the payload's SHA-512 with RSA PKCS#1 v1.5 into Signed's
// signature field, as hex_core's hex_registry:sign/2 does. A repository that signs with root keys (hex.pm) is verified as the
// specifications' registry-signing-keys.md says and hex_registry.erl does: the intermediate key list through the root keys and
// their threshold, the signing key list through an intermediate key, a file through a signing key, and the x-hex-freshness header
// through a freshness key (Q-HEX-21, Q-HEX-45). The package is a leaf: the standard library, protowire, errs and
// internal/formats/untrusted only.
package registry

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Limits bound what the package reads of a file before and after its signature is checked (Q-HEX-46).
type Limits struct {
	// Bytes is the largest decompressed file: hex_core's registry_max_uncompressed_size, 16 MiB, which a client applies too.
	Bytes int64
	// Values is the most fields one message may hold, its nested messages' included: what a decoder builds from the bytes is
	// many times their size, and a file of tiny fields would build millions of values.
	Values int
	// Charge says that the reader is about to hold n more bytes: what a file unpacks to, and what a decode that answers a whole message
	// builds of it (Q-HEX-170). Its error ends the read and is answered as it is, by Charge(0) too, as workmem.Meter.Add answers it. Nil
	// charges nothing.
	Charge func(n int64) error
}

// Refused is the error Charge ended a read with, nil when it ended none.
func (l Limits) Refused() error {
	if l.Charge == nil {
		return nil
	}
	return l.Charge(0)
}

// fieldCost is what a decoded field is charged beside the bytes that are copied of it: its share of the message it stands in and of the
// room its slice grew by.
const fieldCost = 96

// budget is what the decode of one payload may still take: the fields of Limits.Values, and memory charged as it is built.
type budget struct {
	values int
	charge func(n int64) error
}

func (l Limits) budget() *budget { return &budget{values: l.Values, charge: l.Charge} }

// field takes one field.
func (b *budget) field() error {
	if b.values--; b.values < 0 {
		return ErrTooManyValues
	}
	return b.hold(fieldCost)
}

// hold charges n bytes that are copied out of the payload.
func (b *budget) hold(n int) error {
	if b.charge == nil {
		return nil
	}
	return b.charge(int64(n))
}

// DefaultLimits are the bounds of a registry file: 16 MiB decompressed and 2,000,000 fields. hex.pm's versions, its largest
// file, held 1,818,843 bytes and 250,196 fields (23,944 packages) on 2026-12-21.
func DefaultLimits() Limits { return Limits{Bytes: 16 << 20, Values: 2_000_000} }

// EnvelopeBytes is the room a signed file needs beside its payload: the signature of the longest key a repository takes, 1,024 bytes
// (repokeys.RSAMaxBits, to which the data port's test holds the room), and the fields' headers, under 16.
const EnvelopeBytes = 2 << 10

// MaxPayload is the longest payload whose signed file is read within l: l bounds the decompressed file, its envelope included.
func MaxPayload(l Limits) int64 { return l.Bytes - EnvelopeBytes }

// keyListBytes is the largest decompressed key list file a client reads (registry-signing-keys.md, "File size").
const keyListBytes = KeyListBytes

// KeyListBytes is the largest key list file, compressed and decompressed: what a remote reads and keeps of one.
const KeyListBytes = 64 << 10

// maxSignatures is the most signatures entries a message may carry, counted on the encoded bytes before it is decoded; a message
// with more is signed by nothing (registry-signing-keys.md, "Terms").
const maxSignatures = 16

var (
	// ErrMalformed is returned for bytes that are no message of its kind: a cut field, a wire type the field does not have, a
	// group, a field that is no repeated field written twice, or a required field left out.
	ErrMalformed = errors.New("the bytes are no registry message")
	// ErrTooManyValues is returned for a message past Limits.Values.
	ErrTooManyValues = errors.New("the registry message holds more fields than the reader reads")
	// ErrBadSignature is returned for a file that is not signed by a key it is checked against, also for a file that cannot be
	// decoded or that carries more than 16 signatures entries: hex_core's bad_signature and untrusted_signature.
	ErrBadSignature = errors.New("the registry file is not signed by a trusted key")
	// ErrUntrustedKeyList is returned for a key list that the keys trusted for it did not sign, or too few root keys signed, or
	// that cannot be decoded, or that names a root key of an ECDSA algorithm in another encoding, or that no longer marks a
	// configured root key revoked that the stored list marks so.
	ErrUntrustedKeyList = errors.New("the key list is not signed by the keys trusted for it")
	// ErrKeyListRollback is returned for a key list whose version is below the stored one's, below RootKeys.MinVersion, or, for
	// the signing key list, below the intermediate key list's min_signing_keys_version.
	ErrKeyListRollback = errors.New("the key list is older than one already seen")
	// ErrKeyListConflict is returned for a key list with the stored one's version and other contents.
	ErrKeyListConflict = errors.New("the key list has the version of the stored one and other contents")
	// ErrKeyListExpired is under an *ExpiryError for a key list whose expires_at has passed.
	ErrKeyListExpired = errors.New("the key list has expired")
	// ErrKeyListExpiryTooFar is under an *ExpiryError for a signing key list that expires more than 60 days ahead, or an
	// intermediate key list more than 400 days ahead.
	ErrKeyListExpiryTooFar = errors.New("the key list expires further ahead than a client accepts")
	// ErrUntrustedFreshness is returned for a response without an x-hex-freshness header, or whose header has no entry a usable
	// freshness key signed for the payload.
	ErrUntrustedFreshness = errors.New("the response carries no freshness signed by the repository")
	// ErrFreshnessExpired is under an *ExpiryError for a response whose valid freshness entries have all expired.
	ErrFreshnessExpired = errors.New("the freshness of the response has expired")
)

// ExpiryError is the error of an expiry: a key list or a freshness entry expired, or a key list valid too long. It names the
// expiry, because a wrong clock gives the same error.
type ExpiryError struct {
	Err error     // ErrKeyListExpired, ErrKeyListExpiryTooFar or ErrFreshnessExpired
	At  time.Time // the expiry the file states
}

func (e *ExpiryError) Error() string {
	return fmt.Sprintf("%v: expires %s", e.Err, e.At.UTC().Format(time.RFC3339))
}

func (e *ExpiryError) Unwrap() error { return e.Err }

func expiry(err error, unix int64) error { return &ExpiryError{Err: err, At: time.Unix(unix, 0)} }

// Gunzip decompresses a registry file of at most max bytes decompressed. A file past the bound is untrusted's TooLarge error, a
// file that is no gzip stream an errs.Unprocessable; both are read before any signature is checked, so the bound applies to
// unauthenticated bytes.
func Gunzip(file []byte, max int64) ([]byte, error) { return gunzip(file, Limits{Bytes: max}) }

// gunzip is Gunzip within lim.Bytes, what it unpacks charged before it is held.
func gunzip(file []byte, lim Limits) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(file))
	if err != nil {
		return nil, untrusted.Refused("The registry file is not a gzip stream.", errs.WithCause(err))
	}
	out, err := readCharged(untrusted.Limit(zr, lim.Bytes), lim)
	if err != nil {
		if untrusted.IsTooLarge(err) || lim.Refused() != nil {
			return nil, err
		}
		return nil, untrusted.Refused("The registry file is not a gzip stream.", errs.WithCause(err))
	}
	return out, nil
}

// readCharged reads r, which ends within lim.Bytes or fails, into a buffer that doubles up to that bound, the room it grows by charged
// before it grows.
func readCharged(r io.Reader, lim Limits) ([]byte, error) {
	var out []byte
	for {
		if len(out) == cap(out) {
			grown := int(min(max(4<<10, 2*int64(cap(out))), lim.Bytes+1)) // one byte more, to see the end
			if lim.Charge != nil {
				if err := lim.Charge(int64(grown - cap(out))); err != nil {
					return nil, err
				}
			}
			out = append(make([]byte, 0, grown), out...)
		}
		n, err := r.Read(out[len(out):cap(out)])
		out = out[:len(out)+n]
		switch {
		case errors.Is(err, io.EOF):
			return out, nil
		case err != nil:
			return nil, err
		}
	}
}

// Gzip compresses an encoded message as a registry file.
func Gzip(msg []byte) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write(msg) // a bytes.Buffer does not fail
	_ = zw.Close()
	return buf.Bytes()
}
