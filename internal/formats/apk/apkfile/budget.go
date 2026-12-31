package apkfile

import (
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// MaxDecodedBytes is what the decode of one index, or of one v3 package's info, may build (formats/alpine.md R-APK-015, Q-APK-82).
const MaxDecodedBytes = 256 << 20

// What the decoders spend on what they build, beside the bytes they copy: a value twice, since the list that holds it grows by copying,
// and with an Info the identity and the commit, which are values of their own (TestR_APK_015_WhatADecodeBuildsIsSpentInFull).
const (
	InfoSize        = 352 // an Info alone, without what its texts and lists hold
	InfoBytes       = 2*InfoSize + MaxDigestBytes + 2*MaxDigestBytes
	DependencyBytes = 2 * 40
	TextBytes       = 2 * 16
)

// MaxDigestBytes bounds an identity and a commit of a v3 file: the longest digest apk knows, a SHA-512 (apk-tools' APK_DIGEST_LENGTH_MAX).
const MaxDigestBytes = 64

// Budget is what a decode may build in bytes, spent before it builds: a file can name one value many times, or hold very many small
// ones, so its size says little about what it decodes to. What is spent is charged as well where the caller has whom to charge
// (workmem.Meter.Add). A budget is for one goroutine.
type Budget struct {
	max, spent int64
	charge     func(n int64) error
	err        error
}

// NewBudget returns a budget of max bytes that charges what is spent with charge; nil charges nobody.
func NewBudget(max int64, charge func(n int64) error) *Budget {
	return &Budget{max: max, charge: charge}
}

// Spend says that the decoder is about to build n more bytes. It returns 413 once more than the budget would be spent, and the error of
// the charge as it is; every later Spend returns the same error.
func (b *Budget) Spend(n int64) error {
	switch {
	case b.err != nil:
	case n > b.max-b.spent:
		b.err = untrusted.TooLarge(fmt.Sprintf("what the file lists decodes to more than %d bytes", b.max),
			errs.WithBound(errs.BoundAPKDecodedBytes, b.max, b.spent+n))
	default:
		b.spent += n
		if b.charge != nil {
			b.err = b.charge(n)
		}
	}
	return b.err
}

// Charge charges n more bytes that a bound of their own holds, a package's scripts, and spends nothing: they refuse no file. The error is
// the charge's.
func (b *Budget) Charge(n int64) error {
	if b.err == nil && b.charge != nil {
		b.err = b.charge(n)
	}
	return b.err
}

// Err is what ended the budget, nil while there is some left: an entry that failed for it is no entry that does not read.
func (b *Budget) Err() error { return b.err }

// Refusal is the error a decode that failed with err ends with: the budget's own where it ended the decode, else what refuse makes of err.
func (b *Budget) Refusal(err error, refuse func(detail string) *errs.Error) error {
	if b.err != nil {
		return b.err
	}
	return refuse(err.Error())
}
