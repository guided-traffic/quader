package errs

import "time"

// The answers for a stored file without a readable copy (storage.md R-STOR-012, Q-STOR-846, Q-STOR-847). They live here, beside the
// codes, so that the item store, the remote engine and the format kit's check 17, which may not import the item store (R-ARCH-008),
// build the one answer and no copy of its sentence can drift from it.

// ContentMissingRetryAfter is the Retry-After of [ContentMissing]: the interval after which a read of a blob marked missing asks the
// object store again (blob.MissingRecheckInterval is this value, storage.md Q-STOR-153), so that the client that retries is the one
// whose read looks.
const ContentMissingRetryAfter = 30 * time.Second

// ContentMissing is the answer for a file none of whose stored copies is there (R-STOR-012, R-STOR-055): 503 content_unavailable with
// [ContentMissingRetryAfter], in one sentence that says what went wrong, whose it is and what helps, ending with the request ID
// ([RequestRef] of requestID, Q-STOR-847). cause is logged, never answered.
func ContentMissing(requestID string, cause error) *Error {
	return E(Unavailable, CodeContentUnavailable,
		"No stored copy of this file is in Quader's storage just now, through no fault of the client or of an upstream; retry later, "+
			"a restore or a repair can bring it back"+RequestRef(requestID)+".",
		WithRetryAfter(ContentMissingRetryAfter), WithCause(cause))
}

// BlobUnreadable is the answer for a file whose every stored copy is damaged (Q-STOR-846): 500 blob_unreadable, whose sentence the
// caller reads in its format's error shape ([WithShownDetail]): what went wrong, whose it is, what helps, and the request ID, by
// which an administrator finds the log line with the copies. No retry helps, so there is no Retry-After. It names no connection,
// bucket, key or path. cause is logged, never answered.
func BlobUnreadable(requestID string, cause error) *Error {
	return E(Internal, CodeBlobUnreadable,
		"Every stored copy of this file is damaged in Quader's storage, through no fault of the client or of an upstream; "+
			"an administrator of the installation restores it, or it is uploaded again"+RequestRef(requestID)+".",
		WithShownDetail(), WithCause(cause))
}

// RequestRef is " (request ID <id>)", or "" without an ID (outside a request): a sentence that ends with it lets a client's reader
// name the request to an administrator in a format whose error shape has no member for it (storage.md Q-STOR-847). The ID is the
// X-Request-Id of the answer and the trace_id of the request's log lines.
func RequestRef(requestID string) string {
	if requestID == "" {
		return ""
	}
	return " (request ID " + requestID + ")"
}
