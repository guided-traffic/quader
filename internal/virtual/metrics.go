package virtual

import (
	"errors"
	"fmt"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/qname"
)

// The sources of quader_virtual_resolutions_total (R-REPO-047).
const (
	sourceLocal    = "local"
	sourceCache    = "cache"
	sourceUpstream = "upstream"
	sourceNone     = "none"
)

// The outcomes of quader_shadow_checks_total (R-REPO-048).
const (
	OutcomeNoExposure          = "no-exposure"
	OutcomeClear               = "clear"
	OutcomeShadowingApproved   = "shadowing-approved"
	OutcomeRefused             = "refused"
	OutcomeUndeterminedAllowed = "undetermined-approved"
	OutcomeUnavailable         = "unavailable"
)

type metrics struct {
	resolutions *prometheus.CounterVec
	shadow      *prometheus.CounterVec
}

func newMetrics(reg prometheus.Registerer) (*metrics, error) {
	m := &metrics{
		resolutions: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_virtual_resolutions_total",
			Help: "Resolutions of artifacts and metadata documents through a virtual repository, by the tier that served them (local, cache, upstream) or none (R-REPO-047).",
		}, []string{"repo", "source"}),
		shadow: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_shadow_checks_total",
			Help: "Shadowing checks of first publishes by the local repository and their outcome (R-REPO-048).",
		}, []string{"repo", "outcome"}),
	}
	if reg == nil {
		return m, nil
	}
	for _, c := range []prometheus.Collector{m.resolutions, m.shadow} {
		if err := reg.Register(c); err != nil {
			var are prometheus.AlreadyRegisteredError
			if errors.As(err, &are) {
				return nil, fmt.Errorf("virtual: metrics are already registered on this registerer: %w", err)
			}
			return nil, err
		}
	}
	return m, nil
}

// Forget deletes the series of a repository name that left the snapshot (deleted, or renamed by a move; R-OPS-007). The
// composition root registers it with CappedLabels.OnForget.
func (r *Resolver) Forget(name string) {
	l := prometheus.Labels{"repo": name}
	r.m.resolutions.DeletePartialMatch(l)
	r.m.shadow.DeletePartialMatch(l)
}

func (m *metrics) resolved(repo, source string) { m.resolutions.WithLabelValues(repo, source).Inc() }

// Resolved counts a resolution through the virtual repository repo that a format walked itself (OCI's walk over the Plan's members,
// R-REPO-047); a source that is not one of the four counts nothing.
func (r *Resolver) Resolved(repo qname.Repo, source string) {
	switch source {
	case sourceLocal, sourceCache, sourceUpstream, sourceNone:
		r.m.resolved(repo.String(), source)
	}
}

func (m *metrics) checked(repo, outcome string) { m.shadow.WithLabelValues(repo, outcome).Inc() }
