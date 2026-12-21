package vsx

import (
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

// What a caller is shown of a remote's versions (R-VSX-021, R-VSX-022). The delivery rules over IDs and publishers decide at every place
// that names an extension or a version, before the upstream is asked: formats.Undelivered refuses a package or a version a rule does not
// deliver (403 not_allowed_in_repository), and formats.DocumentView, the delivery rules joined with the endpoint's exposure, leaves out of
// an answer what it does not list. A pack and a dependency are decided as what they are, extensions of their own: each request of the
// editor for a member is decided alone, and the version that names them names every member as its upstream wrote it (Q-VSX-63).
// versionFilter adds the minimum release age (releaseage.go).
//
//	answer (gallery, REST, search) ─▶ the caller's right ─▶ DocumentView.Package ─▶ per version: DocumentView.Version ∧ versionFilter
//	file (.vsix, document, member)  ─▶ the caller's right ─▶ Undelivered ─▶ DocumentView ─▶ not stored: objectHeldBack before the fetch

// versionFilter is the filter of one request's versions: false for a version the minimum release age holds back at the request's clock.
func versionFilter(rq *formats.Request) func(rows.Version) bool {
	age := releaseAge(rq)
	if age == 0 {
		return func(rows.Version) bool { return true }
	}
	now := time.Now()
	return func(v rows.Version) bool { return !heldBack(age, v, now) }
}
