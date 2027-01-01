package engine

import (
	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver/content"
)

// answerConstant answers a path whose format gives every caller of every repository name one answer (R-BAS-019, Q-BAS-151980), after
// the limits and before the credential is looked at: the bytes and headers of the main installation, from the same function, whether
// the repository exists, is private or is missing. A route that leads to a page of the main installation's web interface is 404: a
// Bastion has pages of the public catalogue alone, and no constant names one (TestR_BAS_019_NoConstantNamesAPageOfTheBastion). Before
// its first handshake a replica does not know what the main installation's endpoint admits, and decides the path as any other.
func (e *engine) answerConstant(q *rq) bool {
	if q.fam != forwardable.FamilyAPI || len(q.facts.ConstantRoutes) == 0 || !e.d.Link.State().Handshaken {
		return false
	}
	c, ok := q.facts.ConstantRoute(q.r.Method, q.r.URL.EscapedPath())
	if !ok {
		return false
	}
	if c.Page != "" {
		e.refuse(q, errs.E(errs.NotFound, errs.CodeNotFound, "This endpoint names no page of the web interface."), metrics.RefusedNotServed)
		return true
	}
	q.finish(metrics.ClassPass, metrics.ResultHit)
	content.Constant(content.Wrap(q.w, content.Document, "", false), q.r, c.ContentType, c.Body)
	return true
}
