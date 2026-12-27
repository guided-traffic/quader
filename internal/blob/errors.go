package blob

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
)

// Sentinel causes of the *errs.Error values the pipeline returns, so that a
// caller can tell the cases apart with errors.Is while the HTTP status follows
// from the error's kind.
var (
	// ErrTooLarge: the body is above the effective maximum upload size (413).
	ErrTooLarge = errors.New("upload exceeds the maximum size")
	// ErrSpoolFull: the spool budget or the spool volume cannot take the upload
	// (503 with Retry-After).
	ErrSpoolFull = errors.New("spool has no room for the upload")
	// ErrSpoolShare: the caller's own bodies hold its share of the spool (503 with Retry-After); also [ErrSpoolFull].
	ErrSpoolShare = fmt.Errorf("%w: the caller's bodies hold its share", ErrSpoolFull)
	// ErrBeyondSpool: the body is larger than the replica's whole spool budget, which no wait changes (413, R-STOR-114); its cause
	// is a [*BeyondSpoolError], which is also [ErrTooLarge].
	ErrBeyondSpool = errors.New("body is larger than the whole spool")
	// ErrLengthMismatch: the body is not as long as Content-Length said (400).
	ErrLengthMismatch = errors.New("body length differs from the declared length")
	// ErrDigestMismatch: a declared digest differs from the computed one (409).
	ErrDigestMismatch = errors.New("declared digest differs from the content")
	// ErrBlobBusy: the blob row stayed in state deleting longer than
	// storage.upload.blob_wait_timeout (503 with Retry-After).
	ErrBlobBusy = errors.New("blob is being deleted")
	// ErrCommitAttempts: the commit protocol did not settle within
	// storage.upload.commit_attempts rounds (503 with Retry-After).
	ErrCommitAttempts = errors.New("commit did not settle")
	// ErrCorrupt: a download failed verification; the held-back bytes were not
	// released (R-STOR-013).
	ErrCorrupt = errors.New("stored object failed verification")
	// ErrSpoolChanged: the spool yielded other bytes to a write than the upload's hashing pass read (Q-STOR-1380). Every connection
	// would read the same spool, so no other one takes the write, and the request answers 500 as for a spool that cannot be read.
	ErrSpoolChanged = errors.New("the spool no longer holds the uploaded bytes")
	// ErrBlobNotFound: no blob row has the digest.
	ErrBlobNotFound = errors.New("blob not found")
	// ErrFault is returned by Collector.Run when a test fault hook killed it.
	ErrFault = errors.New("fault injected")
	// ErrHandedOver is returned by Collector.Run when the replica began its shutdown while the run waited for its deleted rows to
	// settle: the wait is handed to the next run, which finishes the rows once delete_settle has passed (Q-STOR-217).
	ErrHandedOver = errors.New("garbage collection run handed over at the shutdown during its settle wait")
)

const retryAfter = 5 * time.Second

func tooLarge(max int64) error {
	return errs.E(errs.TooLarge, errs.CodeTooLarge, "the upload exceeds the maximum size of "+strconv.FormatInt(max, 10)+" bytes", errs.WithCause(ErrTooLarge))
}

// BeyondSpoolError is the cause of the refusal of a body the replica's spool can never hold (R-STOR-114, Q-STOR-701): what it
// declared, or -1 for a body of unknown length that grew past the budget, the budget, and the chart's value that sizes it.
type BeyondSpoolError struct {
	Size    int64
	Budget  int64
	Setting string // [WithBudgetSetting]; empty outside the chart
}

func (e *BeyondSpoolError) Error() string {
	if e.Size < 0 {
		return fmt.Sprintf("a body of unknown length grew past this replica's whole spool budget of %d bytes", e.Budget)
	}
	return fmt.Sprintf("a body of %d bytes is larger than this replica's whole spool budget of %d bytes", e.Size, e.Budget)
}

// Is makes the refusal both [ErrBeyondSpool] and [ErrTooLarge]: a caller that ends a too large body ends this one too.
func (e *BeyondSpoolError) Is(target error) bool {
	return target == ErrBeyondSpool || target == ErrTooLarge
}

// Raise is what an operator raises for a larger body: storage.spool.max_bytes, and the chart's value that sets it.
func (e *BeyondSpoolError) Raise() string {
	if e.Setting == "" {
		return "storage.spool.max_bytes"
	}
	return "storage.spool.max_bytes (the chart: " + e.Setting + ", or spool.ephemeral.size with spool.type ephemeral, minus spool.headroom)"
}

func beyondSpool(size, budget int64, setting string) error {
	be := &BeyondSpoolError{Size: size, Budget: budget, Setting: setting}
	return errs.E(errs.TooLarge, errs.CodeTooLarge, be.Error()+" and is never admitted; an operator raises "+be.Raise(), errs.WithCause(be))
}

func spoolFull(detail string) error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, detail, errs.WithRetryAfter(retryAfter), errs.WithCause(ErrSpoolFull))
}

// spoolShare refuses a body whose caller's other bodies hold held of its share.
func spoolShare(held, share int64) error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, fmt.Sprintf("The files you are fetching and uploading hold your share of this replica's spool "+
		"(%d of %d bytes, storage.spool.max_principal_percent); retry once one of them has ended.", held, share),
		errs.WithRetryAfter(retryAfter), errs.WithCause(ErrSpoolShare))
}

func lengthMismatch(detail string) error {
	return errs.E(errs.Invalid, errs.CodeInvalid, detail, errs.WithCause(ErrLengthMismatch))
}

func digestMismatch(algorithm string) error {
	return errs.E(errs.Conflict, errs.CodeConflict, "the declared "+algorithm+" digest differs from the content", errs.WithCause(ErrDigestMismatch))
}

// circuitOpenError is ErrCircuitOpen with the Retry-After of R-HA-010: the circuit's open duration rounded up to whole
// seconds, at least five.
type circuitOpenError struct{ retry time.Duration }

func (e *circuitOpenError) Error() string        { return object.ErrCircuitOpen.Error() }
func (e *circuitOpenError) Is(target error) bool { return target == object.ErrCircuitOpen }

// retryHintError is a transient store failure that left the circuit open: the Retry-After of the circuit goes with it.
type retryHintError struct {
	err   error
	retry time.Duration
}

func (e *retryHintError) Error() string { return e.err.Error() }
func (e *retryHintError) Unwrap() error { return e.err }

func circuitRetryAfter(openFor time.Duration) time.Duration {
	return max(retryAfter, (openFor+time.Second-1)/time.Second*time.Second)
}

// storeFull maps a write the object store refused as full or over its quota (KindFull) to the 507 of R-STOR-036: quota_exceeded
// with the scope object-store, the connection and the store's code, and no Retry-After, since only freeing space helps. err is a
// StoreError of KindFull.
func storeFull(err error) error {
	var se *object.StoreError
	_ = errors.As(err, &se)
	conn, code := se.Connection, se.Code
	if code == "" {
		code = "HTTP " + strconv.Itoa(se.Status)
	}
	detail := "The object store of connection " + strconv.Quote(conn) + " refuses the write because it is full or over its quota (" + code +
		"); nothing was stored. An administrator of the installation has to free space in the store or raise its quota."
	return errs.E(errs.InsufficientStorage, errs.CodeQuotaExceeded, detail,
		errs.WithExtension("scope", "object-store"), errs.WithExtension("connection", conn), errs.WithExtension("storeCode", code),
		errs.WithCause(err))
}

// storeUnavailable maps an object-store failure to the 503 of R-STOR-036. While the circuit is open its Retry-After is
// the circuit's open duration (R-HA-010).
func storeUnavailable(err error) error {
	after := retryAfter
	var open *circuitOpenError
	var hint *retryHintError
	switch {
	case errors.As(err, &open):
		after = open.retry
	case errors.As(err, &hint):
		after = hint.retry
	}
	return errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "the object store is unavailable; retry", errs.WithRetryAfter(after), errs.WithCause(err))
}
