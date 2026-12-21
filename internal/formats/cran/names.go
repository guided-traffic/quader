package cran

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// The shadowing check of a remote member (repositories-and-proxy.md R-REPO-048, formats/cran.md R-CRAN-019, R-CRAN-021): a repository
// root has no document per package. A remote that holds a file of the name serves it; whether its stored source index lists a name it
// holds no file of is the check over the source index of R-CRAN-019, and until then the answer is undetermined: an upload of a first
// version by a publisher without manage answers 503 shadow_check_unavailable, never a shadowing let through (H-4574).

var _ formats.NameServer = remoteAdapter{}

// ServesName implements [formats.NameServer]. A name is compared as written (R-CRAN-003).
func (remoteAdapter) ServesName(ctx context.Context, h formats.Host, q formats.NameQuery) (served, known bool, err error) {
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return false, false, err
	}
	held, err := st.StoredVersions(ctx, q.Remote.ID, q.Name, 1)
	if err != nil || len(held) > 0 {
		return len(held) > 0, err == nil, err
	}
	return false, false, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
		"Whether the CRAN remote's source index lists the name is not read yet.")
}
