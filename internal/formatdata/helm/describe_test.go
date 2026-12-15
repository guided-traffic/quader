package helm

import (
	"context"
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
)

// TestR_HELM_021_TheDescriptionTriesAgainOnlyWhatASecondReadCanChange: the job helm-describe gives up on a stored archive that is lost or
// refused, which a second read does not change, and tries again after a blob store that is unavailable, an error nobody classified and a
// cancelled read (Q-HELM-42); arguments that do not read and a replica that reads no blob are permanent. Unit, microseconds, no data.
func TestR_HELM_021_TheDescriptionTriesAgainOnlyWhatASecondReadCanChange(t *testing.T) {
	for name, c := range map[string]struct {
		err       error
		permanent bool
	}{
		"a lost blob":           {errs.E(errs.NotFound, "blob_missing", "lost"), true},
		"a refused blob":        {errs.E(errs.Invalid, "digest_mismatch", "refused"), true},
		"an unavailable store":  {errs.E(errs.Unavailable, "unavailable", "down"), false},
		"an unclassified error": {errors.New("the object store failed"), false},
		"a cancelled read":      {context.Canceled, false},
	} {
		if got := jobs.IsPermanent(describeErr(c.err)); got != c.permanent {
			t.Errorf("%s: permanent %v, want %v", name, got, c.permanent)
		}
	}
	if err := DescribeHandler(&Store{})(context.Background(), &jobs.Run{Args: []byte("no json")}); !jobs.IsPermanent(err) {
		t.Errorf("arguments that do not read: %v", err)
	}
	if err := (&Store{}).Describe(context.Background(), 1, "web", "1.0.0"); !jobs.IsPermanent(err) {
		t.Errorf("a replica that reads no blob: %v", err)
	}
}
