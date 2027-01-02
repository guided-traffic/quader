package edge

import (
	"context"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/meta"
)

// Access is what a request holds to ask the decision point: the subject, whose
// endpoint selects the exposure ceiling of every question (R-EP-013), the index
// the request decides on, and the decider. The shared step of an entry point
// takes the index once with [Begin]; every later decision of the request, in the
// handler or in a domain call it makes, asks the same Access and so is answered
// on the same index (R-AUTHZ-015 `index.ForRequest`, Q-AUTHZ-159).
//
// The holder travels in the request context ([WithAccess], [AccessFrom]). That
// is a consistency property and not a security one: a handler that loses it
// begins a second index, which costs a possible disagreement between two
// decisions of one request and never a ceiling, because the ceiling travels in
// the Subject. A format receives the holder's parts in its request and needs no
// context.
//
// An Access is safe for concurrent use: the fan-out of a request (the members of
// a virtual repository) decides on one holder. The index moves only forward, in
// [Access.Know].
type Access struct {
	// Subject is the caller of the request with the endpoint it arrived on; it
	// does not change.
	Subject authz.Subject
	// D is the decision point.
	D authz.Decider

	idx atomic.Pointer[authz.Index]
}

// Begin takes the index a request decides on and returns the holder
// ([authz.Decider.Begin]): it waits for a confirmed index or for the epoch of
// Quader-Authz-Min-Epoch, and first makes keys known. The error is the refusal,
// 503 authz_stale or 412 authz_epoch_unknown.
func Begin(ctx context.Context, d authz.Decider, sub authz.Subject, names ...qname.Repo) (*Access, error) {
	idx, err := d.Begin(ctx, sub, names...)
	if err != nil {
		return nil, err
	}
	a := &Access{Subject: sub, D: d}
	a.idx.Store(idx)
	return a, nil
}

type accessKey struct{}

// WithAccess returns ctx carrying the holder of the request.
func WithAccess(ctx context.Context, a *Access) context.Context {
	return context.WithValue(ctx, accessKey{}, a)
}

// AccessFrom returns the holder the shared step stored, false for a context that
// carries none (a job, a command, a handler that runs without the step).
func AccessFrom(ctx context.Context) (*Access, bool) {
	a, ok := ctx.Value(accessKey{}).(*Access)
	return a, ok && a != nil
}

// Resolve returns the holder of the request: the one in ctx, brought up to keys
// the request has learned since, or a new one begun on sub when ctx carries none.
// A request that reaches a handler without the shared step still decides, on an
// index of its own.
func Resolve(ctx context.Context, d authz.Decider, sub authz.Subject, keys ...qname.Repo) (*Access, error) {
	a, ok := AccessFrom(ctx)
	if !ok {
		return Begin(ctx, d, sub, keys...)
	}
	for _, k := range keys {
		if err := a.Know(ctx, k); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// Index returns the index the request decides on.
func (a *Access) Index() *authz.Index { return a.idx.Load() }

// Epoch returns the epoch of that index, the value of Quader-Authz-Epoch
// (R-AUTHZ-032).
func (a *Access) Epoch() int64 { return a.Index().Epoch() }

// Know advances the request to a newer index when it learns a repository key the
// index does not hold ([authz.Decider.Know]); every later decision of the request
// uses it.
func (a *Access) Know(ctx context.Context, key qname.Repo) error {
	cur := a.Index()
	next, err := a.D.Know(ctx, cur, a.Subject, key)
	if err != nil {
		return err
	}
	// The index only moves forward: a concurrent Know that advanced further wins.
	for next != cur && next.Epoch() >= cur.Epoch() {
		if a.idx.CompareAndSwap(cur, next) {
			break
		}
		cur = a.Index()
	}
	return nil
}

// Decide decides every action of the coordinate ([authz.Decider.DecideOn]).
func (a *Access) Decide(ctx context.Context, c authz.Coordinate) authz.Decision {
	return a.D.DecideOn(ctx, a.Index(), a.Subject, c)
}

// Sees reports whether the decision point tells the subject that the repository exists: it may read there, or it is refused openly
// (403). A repository it hides, one the endpoint does not expose and one that does not exist are the same false. A question: nothing is
// audited or counted.
func (a *Access) Sees(ctx context.Context, key qname.Repo) bool {
	d := a.sight(ctx, key)
	return d == authz.Allow || d == authz.DenyVisible
}

// Hides reports whether the decision point hides the repository from the subject: its read is refused with the 404 of a repository that
// does not exist (R-AUTHZ-016). A caller whom the challenge answers (401) is not one of them. A question, as Sees; it does not apply the
// refusal of a renewed token whose scope is narrowed, which only a decision gives.
func (a *Access) Hides(ctx context.Context, key qname.Repo) bool {
	return a.sight(ctx, key) == authz.DenyHidden
}

// sight is the outcome of the subject's read of the repository, as a question.
func (a *Access) sight(ctx context.Context, key qname.Repo) authz.Outcome {
	// The populate question carries the read refusal as it is, and refuses a read it allows openly at most.
	return a.D.MayPopulateOn(ctx, a.Index(), a.Subject, authz.Coordinate{Repository: key, Kind: authz.KindMetadata, Actions: []authz.Action{authz.Read}}).Outcome
}

// Manages reports whether the subject holds manage at the coordinate, a repository or a package or a path of it, whatever action at
// names. It answers as Decide would for a repository, and for a path of it; a version is not part of the question, and a package without
// a path is asked at its document. A caller without a credential is answered no, and so is a question that fails or has no holder. It is
// the question of a read that only chooses what it shows: it records no authz.denied and counts no decision (R-AUTHZ-029). An act that
// needs manage decides it.
func (a *Access) Manages(ctx context.Context, at authz.CheckItem) bool {
	if a == nil || a.Know(ctx, at.Repository) != nil {
		return false
	}
	at.Action = authz.Manage
	ok, err := a.Check([]authz.CheckItem{at})
	return err == nil && len(ok) == 1 && ok[0]
}

// MayRead reports whether the subject may read what the coordinate names, as Decide of the same coordinate would: for an answer that
// says which acts the caller has. A question: nothing is audited or counted.
func (a *Access) MayRead(ctx context.Context, c authz.Coordinate) bool {
	read, _ := a.D.MemberUsableOn(ctx, a.Index(), a.Subject, c.Repository, c)
	return read
}

// TellsHolder reports whether the answer to the subject's read of addressed may name holder, the repository that holds the file, in a
// document that cannot be worded otherwise: Quader's own attestation (authz.HolderTeller, signatures.md R-SIG-054). A decision point that
// does not answer it tells none beyond what authz.Subject.Shown names.
func (a *Access) TellsHolder(addressed, holder qname.Repo) bool {
	if t, ok := a.D.(authz.HolderTeller); ok {
		return t.TellsHolder(a.Index(), a.Subject, addressed, holder)
	}
	return a.Subject.Shown(addressed, holder) == holder
}

// MayPopulateAct asks the populate check of an explicit act of the management API (remote-curation.md R-CUR-010, Q-CUR-27): a POST that
// needs the session's CSRF token is an act the person meant, not a navigation or an image, so the session cookie's refusal of
// R-AUTHZ-008 does not apply; read, the action of cacheFillAction and the endpoint's cache_fill decide as for a client. Nothing is
// audited: the act's own event records it.
func (a *Access) MayPopulateAct(ctx context.Context, c authz.Coordinate) authz.Decision {
	sub := a.Subject
	sub.SessionID, sub.AuthMethod = "", ""
	return a.D.MayPopulateOn(ctx, a.Index(), sub, c)
}

// MayPopulateOnView asks the populate check of a screen's read that renews a remote's stored page of a package it holds
// (repositories-and-proxy.md Q-REPO-625): read and the action of cacheFillAction, the endpoint's cache_fill and the refusal of an
// anonymous caller through a Bastion decide as for a client. The session cookie's refusal does not apply: it guards against a page of
// another site that makes the browser fill what the remote has not stored, and a refresh renews only a page the remote stores, at most
// once per period. Nothing is audited: the fill records its own populate event.
func (a *Access) MayPopulateOnView(ctx context.Context, c authz.Coordinate) authz.Decision {
	sub := a.Subject
	sub.SessionID, sub.AuthMethod = "", ""
	return a.D.MayPopulateOn(ctx, a.Index(), sub, c)
}

// AsLinkCreator returns a holder that decides as the creator of a link on the request's index: the creator's own decision, without the
// ceilings of the request (authz.LinkCreatorSubject, storage.md Q-STOR-645), which the list of links asks for the state of each link
// (R-API-088). ok is false for a creator that can hold no link's access.
func (a *Access) AsLinkCreator(c *authz.LinkCreator) (*Access, bool) {
	sub, ok := authz.LinkCreatorSubject(c)
	if !ok {
		return nil, false
	}
	out := &Access{Subject: sub, D: a.D}
	out.idx.Store(a.Index())
	return out, true
}

// Readable filters repository keys to those the subject may read.
func (a *Access) Readable(ctx context.Context, keys []qname.Repo) ([]qname.Repo, error) {
	return a.D.ReadableOn(ctx, a.Index(), a.Subject, keys)
}

// ReadableAnonymously filters repository keys to those a caller without a credential
// may read on the request's endpoint, on the request's index: whether a repository
// needs a credential (R-API-030). It is [AnonymousReadable] for the holder's subject.
func (a *Access) ReadableAnonymously(ctx context.Context, keys []qname.Repo) ([]qname.Repo, error) {
	return AnonymousReadable(ctx, a.D, a.Index(), a.Subject, keys)
}

// AnonymousReadable filters repository keys to those a caller without a credential may read on idx, on the endpoint of the request in
// ctx and through sub's Bastion: none where that endpoint admits no request without a credential (R-EP-010; a public level opens nothing
// there, R-AUTHZ-033 rule 5), otherwise the decision point's read for [AnonymousOf] sub, R-AUTHZ-009 rule 6 included. The endpoint's door
// is the authentication stage's, which the decision point does not see; outside a chain bound to an endpoint the decision point decides
// alone. A question: nothing is audited. The client setup, the guide and a format's document that tells its client whether to send a
// credential ask it (formats.Host.ReadableAnonymously).
func AnonymousReadable(ctx context.Context, d authz.Decider, idx *authz.Index, sub authz.Subject, keys []qname.Repo) ([]qname.Repo, error) {
	if ClosedToAnonymous(ctx) {
		return nil, nil
	}
	return d.ReadableOn(ctx, idx, AnonymousOf(sub), keys)
}

// ClosedToAnonymous reports whether the request in ctx came on an endpoint that admits none without a credential (R-EP-010 item 4). The
// decision point does not see the endpoint's door, so whoever decides for the anonymous subject asks it first: no level opens content
// there. False outside a chain bound to an endpoint.
func ClosedToAnonymous(ctx context.Context) bool {
	ep := httpserver.EndpointFrom(ctx)
	return ep != nil && !ep.AnonymousAllowed()
}

// AnonymousOf is the subject of a caller without a credential on the endpoint sub came on and through its Bastion (R-API-030, Cargo's
// auth-required): the endpoint's exposure and the Bastion's distribution apply as for any anonymous request.
func AnonymousOf(sub authz.Subject) authz.Subject {
	return authz.Subject{Anonymous: true, Endpoint: sub.Endpoint, CacheFill: sub.CacheFill, ExposureRules: sub.ExposureRules, Bastion: sub.Bastion}
}

// ReadableThrough filters repository keys to those the subject may read on another endpoint of the installation, whose address an answer
// names (endpoints.md Q-EP-64020), on the request's index: that endpoint's exposure and its cache-fill policy apply, as SubjectFrom sets
// them of the request's own. The answer is the keys alone: no caller holds a subject of an endpoint its request did not come on.
func (a *Access) ReadableThrough(ctx context.Context, e config.ResolvedEndpoint, keys []qname.Repo) ([]qname.Repo, error) {
	return a.D.ReadableOn(ctx, a.Index(), onEndpoint(a.Subject, e), keys)
}

// ReadableAnonymouslyThrough is [Access.ReadableThrough] for a caller without a credential: none where that endpoint admits no request
// without one (R-EP-010).
func (a *Access) ReadableAnonymouslyThrough(ctx context.Context, e config.ResolvedEndpoint, keys []qname.Repo) ([]qname.Repo, error) {
	if !e.Anonymous {
		return nil, nil
	}
	return a.D.ReadableOn(ctx, a.Index(), onEndpoint(AnonymousOf(a.Subject), e), keys)
}

func onEndpoint(sub authz.Subject, e config.ResolvedEndpoint) authz.Subject {
	sub.Endpoint, sub.CacheFill, sub.ExposureRules = e.Name, e.CacheFill, e.Exposure == config.ExposureRules
	return sub
}

// ReadableByCertificate filters repository keys to those a certificate subject on the named endpoint may read, on the request's index:
// whether the guide shows the way with a client certificate on that endpoint (formats/clamav.md R-CLAMAV-006, R-CLAMAV-010). The
// endpoint's exposure applies as for any request on it.
func (a *Access) ReadableByCertificate(ctx context.Context, endpoint string, keys []qname.Repo) ([]qname.Repo, error) {
	return a.D.ReadableOn(ctx, a.Index(), authz.Subject{Kind: principal.KindCertificate, Endpoint: endpoint}, keys)
}

// Exposed filters repository keys to those the subject's endpoint exposes.
func (a *Access) Exposed(keys []qname.Repo) []qname.Repo {
	return a.D.ExposedOn(a.Index(), a.Subject, keys)
}

// JobSubject is the subject of the request in the form a job carries it ([authz.JobSubjectOf]): the job reads what it holds again
// for every batch (Q-AUTHZ-260).
func (a *Access) JobSubject() authz.JobSubject { return authz.JobSubjectOf(a.Subject) }

// PathsAllowed decides one action for many paths of one repository, each on the
// coordinate classify gives it.
func (a *Access) PathsAllowed(ctx context.Context, base authz.Coordinate, act authz.Action, paths []string, classify authz.Classifier) ([]bool, error) {
	return a.D.PathsAllowedOn(ctx, a.Index(), a.Subject, base, act, paths, classify)
}

// Require checks a system capability for a management operation.
func (a *Access) Require(ctx context.Context, permission string) error {
	return a.D.RequireOn(ctx, a.Index(), a.Subject, permission)
}

// Holds reports whether the subject holds a permission, without an audit event.
func (a *Access) Holds(permission string) bool {
	return a.D.HoldsOn(a.Index(), a.Subject, permission)
}

// Memberships lists the projects the subject is a member of, with its role, on the
// request's index (Q-AUTHZ-207), as far as the credential's scope reaches them (Q-AUTHZ-215).
func (a *Access) Memberships() []authz.Membership {
	return a.D.MembershipsOn(a.Index(), a.Subject)
}

// Owns reports whether the subject may administer the project: an Owner of it through a
// session or a token with admin: true (Q-AUTHZ-208).
func (a *Access) Owns(project string) bool {
	return a.D.OwnsOn(a.Index(), a.Subject, project)
}

// ProjectWide is the set of actions the subject holds on every repository of the project, now and later (authz.Decider.ProjectWideOn).
func (a *Access) ProjectWide(project string) authz.ActionSet {
	return a.D.ProjectWideOn(a.Index(), a.Subject, project)
}

// Check evaluates the subject's own rights for the given coordinates.
func (a *Access) Check(items []authz.CheckItem) ([]bool, error) {
	return a.D.CheckOn(a.Index(), a.Subject, items)
}

// RecordRefused records a change that its service or its handler refused with 403 ([authz.Decider.RecordRefused]).
func (a *Access) RecordRefused(ctx context.Context, c audit.RefusedChange) {
	a.D.RecordRefused(ctx, a.Index(), a.Subject, c)
}

// RecordAllowed records an allowed write in the transaction of the change.
func (a *Access) RecordAllowed(ctx context.Context, tx meta.Tx, c authz.Coordinate, d authz.Decision) error {
	return a.D.RecordAllowed(ctx, tx, a.Subject, c, d)
}
