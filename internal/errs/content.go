package errs

import (
	"strings"
	"time"
)

// The answers for a stored file without a readable copy (storage.md R-STOR-012, Q-STOR-846, Q-STOR-847). They live here, beside the
// codes, so that the item store, the remote engine and the format kit's check 17, which may not import the item store (R-ARCH-008),
// build the one answer and no copy of its sentence can drift from it.

// ContentMissingRetryAfter is the Retry-After of [ContentMissing]: the interval after which a read of a blob marked missing asks the
// object store again (blob.MissingRecheckInterval is this value, storage.md Q-STOR-153), so that the client that retries is the one
// whose read looks.
const ContentMissingRetryAfter = 30 * time.Second

// How the answer for a file without a readable stored copy begins: what went wrong, which an answer of a remote's lost file completes with
// why it was not fetched again (repositories-and-proxy.md Q-REPO-701).
const (
	CopiesMissing = "No stored copy of this file is in Quader's storage just now"
	CopiesDamaged = "Every stored copy of this file is damaged in Quader's storage"
)

// ContentMissing is the answer for a file none of whose stored copies is there (R-STOR-012, R-STOR-055): 503 content_unavailable with
// [ContentMissingRetryAfter], in one sentence that says what went wrong, whose it is and what helps, ending with the request ID
// ([WithRequestRef] of requestID, Q-STOR-847). cause is logged, never answered.
func ContentMissing(requestID string, cause error) *Error {
	return E(Unavailable, CodeContentUnavailable,
		CopiesMissing+", through no fault of the client or of an upstream; retry later, "+
			"a restore or a repair can bring it back.",
		WithRequestRef(requestID), WithRetryAfter(ContentMissingRetryAfter), WithCause(cause))
}

// BlobUnreadable is the answer for a file whose every stored copy is damaged (Q-STOR-846): 500 blob_unreadable, whose sentence the
// caller reads in its format's error shape ([WithShownDetail]): what went wrong, whose it is, what helps, and the request ID, by
// which an administrator finds the log line with the copies. No retry helps, so there is no Retry-After. It names no connection,
// bucket, key or path. cause is logged, never answered.
func BlobUnreadable(requestID string, cause error) *Error {
	return E(Internal, CodeBlobUnreadable,
		CopiesDamaged+", through no fault of the client or of an upstream; "+
			"an administrator of the installation restores it, or it is uploaded again.",
		WithRequestRef(requestID), WithShownDetail(), WithCause(cause))
}

// WithRequestRef ends the detail's sentence with " (request ID <id>)", and leaves it without an ID (outside a request): it lets a client's
// reader name the request to an administrator in a format whose error shape has no member for it (storage.md Q-STOR-847). The ID is the
// X-Request-Id of the answer and the trace_id of the request's log lines.
func WithRequestRef(requestID string) Option {
	return func(e *Error) {
		e.Detail, e.Ref, e.refs = withRef(e.Detail, requestID), requestID, true
	}
}

// withRef is the sentence detail, whose full stop follows the reference to the request.
func withRef(detail, requestID string) string {
	if requestID == "" {
		return detail
	}
	return strings.TrimSuffix(detail, ".") + refOf(requestID) + "."
}

func refOf(requestID string) string { return " (request ID " + requestID + ")" }

// ForRequest is err as the answer of the request requestID, for one that waited for another request's work and shares its error: a detail
// made to end with a request ID ([WithRequestRef]) ends with this one, and nothing else of the error differs. Any other error is returned as
// it is. err itself, which others read, is not changed.
func ForRequest(err error, requestID string) error {
	e, ok := As(err)
	if !ok || !e.refs || e.Ref == requestID {
		return err
	}
	c := *e
	if e.Ref != "" {
		c.Detail = strings.TrimSuffix(e.Detail, refOf(e.Ref)+".") + "."
	}
	c.Detail, c.Ref = withRef(c.Detail, requestID), requestID
	if err == error(e) { //nolint:errorlint // whether err is the error itself and no wrapper around it
		return &c
	}
	return &forRequest{e: &c, err: err}
}

// forRequest is a wrapped error whose [Error] reads as e: every other reader of the chain sees err.
type forRequest struct {
	e   *Error
	err error
}

func (f *forRequest) Error() string { return f.e.Error() }
func (f *forRequest) Unwrap() error { return f.err }

func (f *forRequest) As(target any) bool {
	t, ok := target.(**Error)
	if ok {
		*t = f.e
	}
	return ok
}
