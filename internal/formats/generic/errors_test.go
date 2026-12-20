package generic

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_AUTHZ_016_AChecksumNoMemberServesAnswersAsAHiddenOne: the 404 of a virtual repository's checksum file whose file no member
// serves is the problem of a hidden item, code and detail, with its cause for the log. Unit, microseconds.
func TestR_AUTHZ_016_AChecksumNoMemberServesAnswersAsAHiddenOne(t *testing.T) {
	problem := func(err error) string {
		t.Helper()
		p, _ := errs.ProblemOf(err, "", "")
		b, jerr := json.Marshal(p)
		if jerr != nil {
			t.Fatal(jerr)
		}
		return string(b)
	}
	err := notFound()
	if got, hidden := problem(err), problem(authz.NotFound()); got != hidden {
		t.Errorf("no member's checksum answers %s, a hidden item %s", got, hidden)
	}
	if e, _ := errs.As(err); e == nil || e.Err == nil {
		t.Errorf("the 404 lost its cause: %v", err)
	}
}
