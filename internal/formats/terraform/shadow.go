package terraform

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// The guards of a first version (R-TF-020, repositories-and-proxy.md R-REPO-023 and R-REPO-048, authorization.md R-AUTHZ-018): before a
// local repository takes the first version of a module or a provider name, the request asks whether a remote member of a virtual
// repository that lists it serves the name, outside any transaction; the commit then claims the name for the repository (the auto
// claim) and records both outcomes in package.published. A publish through a virtual repository reaches here on its deploy target.

// publishGuard is what the request of a publish found before its commit.
type publishGuard struct {
	// checked says that the repository held no own version of the name and the shadowing check ran.
	checked bool
	shadow  formats.ShadowOutcome
}

// checkShadowing is the shadowing check of a first publish of a name; own is the number of own versions the
// request read (formats.OwnVersions). A refusal is the 403 shadows_remote_package or the 503 the check built.
func checkShadowing(ctx context.Context, rq *formats.Request, name string, own int) (publishGuard, error) {
	if own > 0 {
		return publishGuard{}, nil
	}
	out, err := rq.Host.Resolver().ShadowCheck(ctx, rq, name)
	if err != nil {
		return publishGuard{}, err
	}
	if !out.Proceed {
		if out.Refusal != nil {
			return publishGuard{}, out.Refusal
		}
		return publishGuard{}, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			"Whether a remote repository serves "+name+" could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
	}
	return publishGuard{checked: true, shadow: out}, nil
}

// firstVersion decides, under the package row lock of the commit, whether the version is the name's first own one; a name that lost
// its last own version after the request read it was not checked, and the client's next attempt runs the check.
func (g publishGuard) firstVersion(own int, display string) (bool, error) {
	if own > 0 {
		return false, nil
	}
	if !g.checked {
		return true, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			display+" lost its last version while this publish ran; try again.", errs.WithRetryAfter(time.Second))
	}
	return true, nil
}

// guards completes package.published of a first version with the auto claim's outcome and what the shadowing check found.
func (g publishGuard) guards(p *rows.Published, claim string, first bool) {
	if !first {
		return
	}
	p.Claim, p.ShadowUndetermined = claim, g.shadow.Undetermined
	for _, x := range g.shadow.Shadowed {
		p.Shadowed = append(p.Shadowed, rows.ShadowPair{Virtual: x.Virtual, Remote: x.Remote})
	}
}
