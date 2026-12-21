package formattest

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// TestR_CUR_034_TheKitsIntegrityCodesAreTheQueues: the codes check 28 takes for a refusal of other bytes under a file's name are the codes
// the download queue classifies integrity, every one of them and no other (the kit cannot import the engine). Every registered code is
// described once as a format would raise it, with no answer recorded. Milliseconds; no data.
func TestR_CUR_034_TheKitsIntegrityCodesAreTheQueues(t *testing.T) {
	var queue []string
	for _, c := range errs.Codes() {
		if proxy.Describe(context.Background(), errs.E(c.Kind, c.Code, "")).Class == remotecuration.ClassIntegrity {
			queue = append(queue, c.Code)
		}
	}
	kit := slices.Clone(integrityCodes())
	slices.Sort(queue)
	slices.Sort(kit)
	if !slices.Equal(queue, kit) {
		t.Errorf("the queue classifies integrity %v, the kit %v", queue, kit)
	}
	if integrity(errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "", errs.WithBound(errs.BoundUpstreamDocumentBytes, 1, 2))) {
		t.Error("a refusal that carries a bound of Quader's is integrity to the kit; the queue classifies it bound")
	}
}
