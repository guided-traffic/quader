package engine

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/bastion/answers"
	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// refreshShape refreshes the shape answer a request used when it is in the last fifth of its period
// (R-BAS-020): one collapsed check in the background, so a caller in steady use never waits for the main
// installation to renew its answer.
func (e *engine) refreshShape(q *rq, shape *answerVal) {
	if e.now().Sub(shape.ObtainedAt) < e.cfg.Answers.Period/5*4 {
		return
	}
	e.checkInBackground(q)
}

// learnShape learns the caller's shape on the request's repository in the background after the main installation answered a
// forward or a conditional request of a caller without a usable shape answer, and the answer taught none: a refusal is marked
// without a shape, since the decision point refused before it computed one (R-BAS-022, Q-BAS-544). The caller had its answer
// after one round trip whether its path was cached or not; the check that follows makes a later read of a caller whose shape is
// none a refusal without a request, for a cached and an uncached path alike. A link is never decided by a shape (R-BAS-139); a
// credential the answer did not accept gets no check (recordAnswers keeps that answer), and neither does an answer that says
// nothing about rights (a limit's 429, a failure), nor one whose marking carried the shape (recordAnswers kept it); a marking that
// names another caller carried none of this one's (Q-BAS-15530). A 401 to a request the Bastion sent without a credential is the
// anonymous caller's, whatever subject its marking states (R-BAS-013): its check answers the anonymous shape on the repository, and a
// none answers the challenge of the request's address at the Bastion from then on (keepShape, Q-BAS-560).
func (e *engine) learnShape(q *rq, status int, m iface.Marking) {
	accepted := m.Subject.Kind == iface.SubjectToken || m.Subject.Kind == iface.SubjectAnonymous || anonymousRefusal(q, status)
	if q.repo == "" || q.fam == forwardable.FamilyLink || status == http.StatusTooManyRequests || status >= http.StatusInternalServerError ||
		!accepted || (m.Read.Valid() && m.Repository == q.repo && !q.otherCaller) {
		return
	}
	e.checkInBackground(q)
}

// anonymousRefusal reports whether a 401 answers a request the Bastion sent without a credential: the main installation asks the
// anonymous caller to sign in, which says nothing about any credential (Q-BAS-560).
func anonymousRefusal(q *rq, status int) bool {
	return status == http.StatusUnauthorized && q.cred.anonymous
}

// checkInBackground sends one check for the caller's credential and the request's repository in the background, collapsed per
// credential and repository (checkOwner), unless the shape answer kept now is usable and not in the last fifth of its period: a refresh or
// learn that ended meanwhile stored it (R-BAS-020). The token string outlives its request for the duration of that check only
// (H-447).
func (e *engine) checkInBackground(q *rq) {
	if (q.cred.anonymous && !e.anonymousReads()) || !q.cred.keeps() || !e.d.Link.Reachable() || !e.shapeDue(q) {
		return
	}
	key := "refresh|" + e.checkOwner(q) + "|" + q.repo
	c, leader := e.checks.join(key)
	if !leader {
		return
	}
	// The shape this request saw may be older than the answer a check that ended meanwhile stored: the request read it before
	// that check stored its result and reaches this point after the check left the collapse. Only the current answer decides
	// whether a check is due.
	if !e.shapeDue(q) {
		e.checks.finish(key, c)
		return
	}
	cred, repo, addr, client, class := q.cred, q.repo, q.addr, q.clientText, e.budgetClass(q)
	if !e.background(func() {
		defer e.checks.finish(key, c)
		// The check waits for a slot as a request does, with the configuration applied when it starts; of an anonymous answer
		// it takes from the anonymous ceiling as well (R-BAS-094), in the budget of its class.
		ctx, cancel := context.WithTimeout(context.Background(), e.cfg.Main.ResponseHeaderTimeout+e.d.Link.Configuration().Current().Slots.QueueTimeout)
		defer cancel()
		req := iface.CheckRequest{ClientAddress: client, Repository: repo}
		if !cred.anonymous {
			t := cred.token
			req.Credential = &t
		}
		sent := e.now()
		ans, err := e.d.Main.Check(ctx, class, req)
		if err != nil {
			return
		}
		// The check asks no package: package answers come with the markings and renew by use (Q-BAS-248).
		e.recordCheck(ctx, cred, repo, addr, checkResult{answer: ans, sentAt: sent})
	}) {
		e.checks.finish(key, c)
	}
}

// checkOwner is whose check of the request's repository one check in the background is: the credential's, and for an anonymous caller
// the address's own unless the anonymous callers share a usable answer on the repository, which one check renews for them all.
func (e *engine) checkOwner(q *rq) string {
	if q.cred.anonymous && e.answers.shape(context.Background(), q.cred.key, q.repo) == nil {
		return anonymousAt(q.addr)
	}
	return q.cred.key
}

// shapeDue reports whether the caller has no usable shape answer on the request's repository, or one in the last fifth of its
// period.
func (e *engine) shapeDue(q *rq) bool {
	cur := e.shapeFor(context.Background(), q)
	return cur == nil || e.now().Sub(cur.ObtainedAt) >= e.cfg.Answers.Period/5*4
}

// recordCheck keeps what a check answered for a credential and a repository: the credential answer and the shape answer, or
// the invalid statement. It returns the shape answer.
func (e *engine) recordCheck(ctx context.Context, cred credential, repo, addr string, r checkResult) (shape *answerVal) {
	sub := r.answer.Subject
	switch sub.Kind {
	case iface.SubjectInvalid:
		if !cred.anonymous {
			inv := iface.Subject{Kind: iface.SubjectInvalid}
			if e.answers.putInvalid(ctx, cred.key, &answerVal{Answer: answerBase(answers.Credential, r.sentAt, inv, ""), Subject: inv}) {
				e.d.Guard.FailedAuth(ctx, addr)
			}
		}
		return nil
	case iface.SubjectToken, iface.SubjectAnonymous:
	default:
		return nil
	}
	if !cred.anonymous {
		e.answers.put(ctx, answers.Credential, cred.key, &answerVal{Answer: answerBase(answers.Credential, r.sentAt, sub, ""), Subject: sub})
	}
	rr := iface.RepositoryRead{Read: iface.ReadNone, Status: 404}
	if got := r.answer.Repository; got != nil && got.Read.Valid() {
		rr = *got
	}
	rr.Read = capRead(cred, rr.Read)
	shape = &answerVal{Answer: answerBase(answers.Shape, r.sentAt, sub, repo), Read: rr.Read, Status: rr.Status}
	e.keepShape(ctx, cred, addr, repo, shape)
	return shape
}
