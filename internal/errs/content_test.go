package errs

import (
	"errors"
	"fmt"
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

// TestR_STOR_012_AnErrorThatIsSharedNamesTheRequestThatAnswersIt: an error another request met is answered with the ID of the request that
// answers it, wherever the error is wrapped, and with nothing else changed, also where who met it had no ID; the shared error, which others
// read, stays as it was. An error whose sentence has no place for a request's ID is the same value.
func TestR_STOR_012_AnErrorThatIsSharedNamesTheRequestThatAnswersIt(t *testing.T) {
	first, second := strings.Repeat("a", 32), strings.Repeat("b", 32)
	cause := errors.New("the object is gone")
	shared := ContentMissing(first, cause)
	for name, err := range map[string]error{
		"the error itself": shared, "wrapped": fmt.Errorf("the document: %w", shared), "marked as its request's own": Own(shared),
	} {
		for id, end := range map[string]string{second: " (request ID " + second + ").", "": "can bring it back."} {
			got := ForRequest(err, id)
			e, ok := As(got)
			if !ok || !strings.HasSuffix(e.Detail, end) || strings.Contains(e.Detail+got.Error(), first) || e.Ref != id {
				t.Errorf("%s, for %q: %v", name, id, got)
				continue
			}
			if e.Status() != 503 || e.RetryAfter != ContentMissingRetryAfter || !ContentLost(got) || !errors.Is(got, cause) || !errors.Is(got, shared) && name != "the error itself" || IsOwn(got) != IsOwn(err) {
				t.Errorf("%s, for %q: something else of the error changed: %v", name, id, got)
			}
		}
		if got := ForRequest(err, first); !errors.Is(got, shared) {
			t.Errorf("%s: its own request reads another error: %v", name, got)
		}
	}
	if !strings.HasSuffix(shared.Detail, " (request ID "+first+").") {
		t.Errorf("the shared error became %q", shared.Detail)
	}
	nameless := ContentMissing("", nil)
	if e, ok := As(ForRequest(nameless, second)); !ok || e.Detail != ContentMissing(second, nil).Detail || strings.Contains(nameless.Detail, "request ID") {
		t.Errorf("met outside a request: %v, and the shared error %q", e, nameless.Detail)
	}
	if got := ForRequest(nameless, ""); !errors.Is(got, nameless) {
		t.Errorf("met and answered outside a request: %v", got)
	}
	for _, err := range []error{nil, cause, E(Conflict, CodeConflict, "Taken.")} {
		if got := ForRequest(err, second); !errors.Is(got, err) {
			t.Errorf("%v became %v", err, got)
		}
	}
}
