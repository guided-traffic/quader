package errs

import (
	"strings"
	"testing"
)

// TestR_STOR_055_TheAnswersOfAFileWithoutAReadableCopyAreBuiltOnce: the item store, the remote engine and the format kit's check 17
// build these two answers with the same constructors (storage.md Q-STOR-846, Q-STOR-847), so the kit's copy cannot drift from the
// product's: the status, the code, the Retry-After, the sentence that the caller reads with the request ID at its end, and none outside
// a request.
func TestR_STOR_055_TheAnswersOfAFileWithoutAReadableCopyAreBuiltOnce(t *testing.T) {
	const id = "4bf92f3577b34da6a3ce929d0e0e4736"
	for _, c := range []struct {
		name, code, detail string
		e                  *Error
		status             int
		retry              bool
	}{
		{
			"R-STOR-012 every copy missing", CodeContentUnavailable,
			"No stored copy of this file is in Quader's storage just now, through no fault of the client or of an upstream; retry later, " +
				"a restore or a repair can bring it back (request ID " + id + ").",
			ContentMissing(id, nil), 503, true,
		},
		{
			"R-STOR-055 every copy damaged", CodeBlobUnreadable,
			"Every stored copy of this file is damaged in Quader's storage, through no fault of the client or of an upstream; " +
				"an administrator of the installation restores it, or it is uploaded again (request ID " + id + ").",
			BlobUnreadable(id, nil), 500, false,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.e.Status() != c.status || c.e.Code != c.code || (c.e.RetryAfter == ContentMissingRetryAfter) != c.retry || !ContentLost(c.e) {
				t.Fatalf("%d %s Retry-After %s", c.e.Status(), c.e.Code, c.e.RetryAfter)
			}
			if p, _ := ProblemOf(c.e, id, "/x"); p.Detail != c.detail {
				t.Fatalf("the caller reads %q,\nwant        %q", p.Detail, c.detail)
			}
		})
	}
	if got := BlobUnreadable("", nil).Detail; strings.Contains(got, "request ID") || !strings.HasSuffix(got, "uploaded again.") {
		t.Fatalf("outside a request: %q", got)
	}
}
