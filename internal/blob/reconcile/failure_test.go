package reconcile

import (
	"errors"
	"strings"
	"testing"
)

// TestR_STOR_056_AFailedCopyKeepsNoSecretOfTheStoresError: the last error a failed copy keeps holds the reason and the object store's
// error scrubbed before it is cut, so neither the user information nor a signed query of an address reaches the row, and a long error
// stays within its bound. Unit, microseconds.
func TestR_STOR_056_AFailedCopyKeepsNoSecretOfTheStoresError(t *testing.T) {
	cause := errors.New(`Get "https://key:s3cr3t@store.example/pool/ab?X-Amz-Signature=abc": EOF`)
	got := failureText("read", cause)
	if strings.Contains(got, "s3cr3t") || strings.Contains(got, "abc") || !strings.HasPrefix(got, "read: Get ") {
		t.Fatalf("failureText = %q", got)
	}
	long := failureText("write", errors.New(strings.Repeat("x", 2*lastErrorBytes)))
	if len(long) != lastErrorBytes {
		t.Fatalf("a long error kept %d bytes, want %d", len(long), lastErrorBytes)
	}
	if got := failureText("gone", nil); got != "gone" {
		t.Fatalf("failureText without a cause = %q", got)
	}
}
