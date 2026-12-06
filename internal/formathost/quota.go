package formathost

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repository"
)

// admitQuota asks the storage quota of the repository an upload writes to and of its project before the body is read (storage.md
// R-STOR-029). declared is the length of what is about to be stored, or a negative number when unknown; the request's own
// Content-Length bounds every part of its body, so a part of unknown length (an npm attachment decoded from the publish document)
// is admitted with it, which refuses such an upload slightly early at the quota's edge. One request is admitted once: the parts of
// one body are one upload. A host without the service admits everything.
func (h *Host) admitQuota(ctx context.Context, rq *formats.Request, target repository.Repository, declared int64) error {
	if h.o.Quota == nil {
		return nil
	}
	st := stateOf(rq)
	if st != nil {
		st.mu.Lock()
		done := st.admitted
		st.mu.Unlock()
		if done {
			return nil
		}
	}
	if declared <= 0 && rq != nil && rq.Request != nil && rq.ContentLength > 0 {
		declared = rq.ContentLength
	}
	if err := h.o.Quota.Admit(ctx, repository.QuotaTarget(target), declared); err != nil {
		return err
	}
	if st != nil {
		st.mu.Lock()
		st.admitted = true
		st.mu.Unlock()
	}
	return nil
}
