package authz

import (
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The link subject (R-AUTHZ-044, storage.md R-STOR-113): a request on /files/-/<link>/<name>, whose credential is the link in its path.
// Like the certificate subject it is never a row of the principal table, a grant, a role, a membership or an owner record, and never
// internal or external. The decision point decides it by one fixed rule that no binding, policy or level widens: read of the artifact at
// the one path of the one local repository the link names, while the link's creator may read and deploy there, and nothing else: no listing, no
// description of an item, no other path, no write, no capability, no fill of a remote. Every ceiling that binds a caller binds it: the
// endpoint's exposure (R-EP-013) here, a Bastion's distribution (R-AUTHZ-043) before every rule of a subject, and the checks of a stored
// file (patterns, the format's serve-time check, the malware gate, the vulnerability block, the signature gate) and the limits after the
// decision, as for every download.

// The creator (storage.md R-STOR-112, Q-STOR-645, Q-STOR-70150): the link opens its file only while whoever created it is an active user
// whose own decision allows read of the artifact and deploy on the file's path (no action implies another), decided at every request on the index of the request. The creator's own decision is its
// grants, its project roles and its capabilities: no token scope, no endpoint's exposure and no Bastion's distribution, which belong to a
// request and not to a person. A creator who is not a user (a service account, a CI mapping) or is no longer active opens nothing; the
// list of links decides the same question with LinkCreatorSubject (R-API-088).

// LinkCreator is who created a link, as the authentication stage read it at the request: the principal with its status, its external
// flag and its groups.
type LinkCreator struct {
	ID       string
	Kind     principal.Kind
	Name     string
	Active   bool
	External bool
	Groups   []principal.GroupRef
}

// LinkCreatorSubject is the subject whose own decision is a link creator's access: the person without a credential's ceiling. ok is
// false for a creator that can hold no link's access: none, not a user, or not active.
func LinkCreatorSubject(c *LinkCreator) (Subject, bool) {
	if c == nil || !c.Active || (c.Kind != principal.KindUser && c.Kind != principal.KindBreakGlass) {
		return Subject{}, false
	}
	return Subject{Kind: c.Kind, ID: c.ID, Name: c.Name, Groups: c.Groups, External: c.External}, true
}

// creatorMayShare reports whether the link's creator may both deploy to the coordinate the link reads and read the artifact there: the
// same path, package and version, asked twice.
func (e *Engine) creatorMayShare(idx *Index, l *LinkTarget, c Coordinate) bool {
	sub, ok := LinkCreatorSubject(l.Creator)
	if !ok {
		return false
	}
	w := c // the path, the package and the version the format gave the read
	w.Kind, w.Actions, w.Listing, w.Part, w.Addressed = KindWrite, []Action{Deploy}, false, PartArtifacts, qname.Repo{}
	if e.evaluate(idx, sub, w).Outcome != Allow {
		return false
	}
	w.Kind, w.Actions = KindArtifact, []Action{Read}
	return e.evaluate(idx, sub, w).Outcome == Allow
}

// isLink reports whether the subject is the link subject.
func isLink(sub Subject) bool { return sub.Kind == principal.KindLink }

// linkReads is the fixed rule of the link subject on one action of a coordinate: read of the artifact at the link's path in the link's
// repository, a local one the index knows. A link that opens nothing reads nothing.
func linkReads(sub Subject, r *repoInfo, a Action, c Coordinate) bool {
	l := sub.Link
	switch {
	case l == nil, r == nil, a != Read, c.Kind != KindArtifact, c.Part == PartWiki, c.Listing:
		return false
	case !c.Addressed.IsZero() && c.Addressed != c.Repository:
		return false // through no virtual repository: the link names the file where it is stored
	}
	return c.Repository == l.Repo && r.Name == l.Repo && c.Path == l.Path && r.Class == repository.Local
}

// decideLink is the decision on a coordinate of the link subject: the endpoint's exposure first, as for every subject (R-EP-013), then
// its rule for every action. A refusal is the 404 of a repository the caller cannot see (R-AUTHZ-016); the route answers every refusal
// of a link alike (R-STOR-113).
func (e *Engine) decideLink(idx *Index, sub Subject, c Coordinate, actions []Action, epoch int64) Decision {
	if d, refused := e.ceilingRefuses(idx, sub, c, actions, epoch); refused {
		return d
	}
	r := idx.repo(c.Repository)
	for _, a := range actions {
		if !linkReads(sub, r, a, c) {
			return Decision{Outcome: DenyHidden, Reason: ReasonNoGrant, Missing: a, Target: targetOf(c), Epoch: epoch}
		}
	}
	if !e.creatorMayShare(idx, sub.Link, c) {
		return Decision{Outcome: DenyHidden, Reason: ReasonNoGrant, Missing: Read, Target: targetOf(c), Epoch: epoch}
	}
	return Decision{Outcome: Allow, Reason: ReasonAllowLink, Epoch: epoch, Target: targetOf(c), Sources: []string{sourceLink}}
}

// sourceLink is the decision source of the link subject's rule (R-AUTHZ-015, R-AUTHZ-029).
const sourceLink = "link"
