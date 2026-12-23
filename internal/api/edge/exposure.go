package edge

import (
	"context"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
)

// Ceiling is the part of the endpoint exposure an entry point reads: the fingerprint of the exposure rules of an endpoint for a
// repository and the view a format filters with (R-EP-018). *authz.ExposureCeiling implements it.
type Ceiling interface {
	ExposureFingerprint(x *authz.Index, endpoint string, repoKey qname.Repo) string
	View(x *authz.Index, endpoint string, repoKey qname.Repo) *authz.ExposureView
}

// ExposureOf is what the endpoint of the request exposes of the addressed repository, for the dispatcher and for the raw view of the
// files alike (Q-EP-119): nil when it does not restrict. The view and the fingerprint come from one index: a filtered document and its
// validator name the same rules.
//
// The listener's endpoint decides whether there is either: one in mode all hands no view and the fingerprint "", one rendition for every
// endpoint that does not restrict, also the scan listener's built-in endpoint, which the ceiling does not know and would answer with a
// view that exposes nothing (R-EP-002). An endpoint with rules whose rules cannot be read exposes nothing (fail closed, R-EP-012).
func ExposureOf(ctx context.Context, ceiling Ceiling, x *authz.Index, endpoint string, addressed qname.Repo) (view *authz.ExposureView, fingerprint string) {
	ep := httpserver.EndpointFrom(ctx)
	rules := ep != nil && ep.ExposureMode() == config.ExposureRules
	if ceiling != nil && endpoint != "" && (ep == nil || rules) {
		fingerprint = ceiling.ExposureFingerprint(x, endpoint, addressed)
		view = ceiling.View(x, endpoint, addressed)
	}
	if rules && view == nil {
		view = &authz.ExposureView{}
	}
	return view, fingerprint
}
