package formats

import (
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// hiddenUnderRules are the headers no answer of a format route carries on an endpoint with exposure rules: what the addressed
// repository proxies and holds (Q-EP-60), which member of a virtual repository answered (R-REPO-019, R-EP-018), and which members a
// written package stands in front of (Q-REPO-219780).
var hiddenUnderRules = []string{"Cache-Status", "Quader-Resolved-From", repository.InFrontHeader}

// answersForMembers reports whether the errors of the request's route are worded as the addressed repository's: the request came
// through an endpoint with exposure rules and addresses a virtual repository, whose members' answers name the members.
func answersForMembers(rq *Request) bool {
	return rq.Endpoint.Rules && rq.Repo != nil && rq.Repo.Class == Virtual
}

// ofRequest reports whether the error speaks of the client's own request and of no member, so that its sentence stays: it says what to
// change in the request, or that no such operation is served there (a 501). A write on an endpoint with exposure rules is refused so for
// every repository.
func ofRequest(e *errs.Error) bool {
	switch e.Kind {
	case errs.Invalid, errs.Unauthenticated, errs.MethodNotAllowed, errs.PreconditionFailed, errs.RangeNotSatisfiable, errs.NotImplemented:
		return true
	}
	return e.Code == errs.CodeEndpointReadOnly
}

// addressedAnswer is the error of a virtual repository's route on an endpoint with exposure rules as its caller reads it (R-EP-018,
// Q-EP-56): the one 404 for a missing item, a refusal of the request itself as it is, everything else as the addressed repository's
// answer ([errs.AsAddressed]). err stays the cause. The replica logs a 4xx at debug level only, so one line at level info holds the
// sentence that was replaced, for the administrator; of a 404 only where its code says why a member lacks the item, an item that is
// plainly missing being the everyday answer.
func addressedAnswer(rq *Request, err error) error {
	e, ok := errs.As(err)
	if !ok || ofRequest(e) {
		return err
	}
	var out error
	if e.Kind == errs.NotFound {
		missing := errs.E(errs.NotFound, errs.CodeNotFound, errs.DetailNotFound, errs.WithCause(err))
		missing.Absent, missing.Headers = e.Absent, e.Headers
		if e.Code != errs.CodeNotCachedOffline {
			return missing
		}
		out = missing
	} else {
		out = errs.AsAddressed(err, rq.Repo.Name.String())
	}
	requestLog(rq).Info("an answer was worded as the addressed repository's", "repository", rq.Repo.Name.String(),
		"format", rq.Repo.Format, "route", rq.Route.Name, "status", e.Status(), "code", e.Code, "cause", err.Error())
	return out
}
