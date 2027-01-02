package v1

import (
	"context"

	"github.com/guided-traffic/quader/internal/audit"
)

// lacks is err, the refusal of a change of of, with the permission its caller lacks as the cause that recordRefused reads. Anything but a
// 403 comes back as it is (audit.Refuse).
func lacks(err error, permission string, of ...audit.Changed) error {
	return audit.Refuse(err, audit.RefusedChange{Of: of, Permission: permission})
}

// recordRefused records the change that err refuses, as the decision point records its own refusals (Q-AUTHZ-15550); any other error, and
// nil, is none. A handler calls it once, where it answers the error. The roads whose service gets a repository.Caller record through it.
func (s *Server) recordRefused(ctx context.Context, err error) {
	c, ok := audit.RefusedBy(err)
	if !ok {
		return
	}
	if _, acc, herr := requestHolder(ctx, s.o.Repositories.Authz); herr == nil && acc != nil {
		acc.RecordRefused(ctx, c)
	}
}
