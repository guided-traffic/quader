package s3target

import (
	"errors"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/blob/object"
)

// R-BAK-032 item 8: a write the store refuses by policy (access denied, an object lock) is target.ErrWriteRefused, so that the backup
// tells a refused write over a damaged pool object from a failure; anything else stays as it was.
func TestR_BAK_032_AWriteTheStoreRefusesIsErrWriteRefused(t *testing.T) {
	for _, c := range []struct {
		code    string
		status  int
		refused bool
	}{
		{"AccessDenied", http.StatusForbidden, true},
		{"ObjectLocked", http.StatusConflict, true},
		{"InvalidObjectState", http.StatusBadRequest, true},
		{"", http.StatusForbidden, true},
		{"InternalError", http.StatusInternalServerError, false},
		{"SlowDown", http.StatusServiceUnavailable, false},
	} {
		err := werr(&object.StoreError{Op: "PutObject", Key: "pool/sha256/ab/cd/abcd", Code: c.code, Status: c.status, Err: errors.New("answer")})
		if got := errors.Is(err, target.ErrWriteRefused); got != c.refused {
			t.Errorf("%s %d: refused = %v, want %v (%v)", c.code, c.status, got, c.refused, err)
		}
		var se *object.StoreError
		if !errors.As(err, &se) || se.Code != c.code {
			t.Errorf("%s %d: the store's answer is lost: %v", c.code, c.status, err)
		}
	}
	if werr(nil) != nil {
		t.Error("no error is no refusal")
	}
	if !errors.Is(werr(object.ErrNotFound), target.ErrNotFound) {
		t.Error("a missing object is still target.ErrNotFound")
	}
}
