package claims

import (
	"slices"
	"strings"
)

// ClaimRef names the value a role reads: one member is a top-level claim, more members a path through nested
// objects (Kubernetes' `kubernetes.io` → `namespace`). Members are never split at dots: a claim name may hold one
// (CircleCI's `oidc.circleci.com/org-id`).
type ClaimRef []string

// IsZero reports whether the reference names nothing: the token of the profile carries no such role.
func (r ClaimRef) IsZero() bool { return len(r) == 0 }

// Top is the top-level claim the reference reads, "" for none.
func (r ClaimRef) Top() string {
	if len(r) == 0 {
		return ""
	}
	return r[0]
}

// String is the reference for a reader: the members joined with dots (display only, never parsed back).
func (r ClaimRef) String() string { return strings.Join(r, ".") }

// Value is the first normalised value the reference addresses in a claim set, "" and false when it is absent
// (R-CI-010 "Value normalization").
func (r ClaimRef) Value(c Claims) (string, bool) {
	if len(r) == 0 {
		return "", false
	}
	vals, ok := c.Normalized(r[0], r[1:])
	if !ok || len(vals) == 0 {
		return "", false
	}
	return vals[0], true
}

// Roles map the claims of one CI system to the things Quader itself reads of a job (R-CI-031): who the tenant is,
// which repository and ref the code comes from, whether the system confirms the ref's protection, the run, the
// job, the actor and the event. A mapping condition never reads a role: it names the claims the provider
// documents. A zero reference is a role the system's token does not carry.
type Roles struct {
	TenantID       ClaimRef `json:"tenantId,omitempty"`
	RepositoryID   ClaimRef `json:"repositoryId,omitempty"`
	RepositoryPath ClaimRef `json:"repositoryPath,omitempty"`
	Ref            ClaimRef `json:"ref,omitempty"`
	RefType        ClaimRef `json:"refType,omitempty"`
	// Protection is the claim that is the string or boolean true when the CI system confirms the ref is protected
	// (R-CI-011); zero where the system asserts no protection (R-CI-032).
	Protection  ClaimRef `json:"protection,omitempty"`
	Environment ClaimRef `json:"environment,omitempty"`
	RunID       ClaimRef `json:"runId,omitempty"`
	JobID       ClaimRef `json:"jobId,omitempty"`
	ActorID     ClaimRef `json:"actorId,omitempty"`
	ActorLogin  ClaimRef `json:"actorLogin,omitempty"`
	// SubjectActor is the word of `sub` whose next part names the person who started the job ("user" of CircleCI); "" where `sub` holds
	// no such word. A project sees `*` for that part (Q-CI-37750).
	SubjectActor string   `json:"subjectActor,omitempty"`
	Event        ClaimRef `json:"event,omitempty"`
	Workflow     ClaimRef `json:"workflow,omitempty"`
	SHA          ClaimRef `json:"sha,omitempty"`
	// Identity are the claims that name the job's identity where the token names no repository and no branch
	// (Azure DevOps via Entra, Kubernetes service accounts): a write mapping pins each of them with equals
	// (R-CI-032, the owner's D4).
	Identity []ClaimRef `json:"identity,omitempty"`
	// Fork are the top-level claims that name a project; two that differ mark a fork's pipeline (R-CI-012).
	// Empty where the system has no such claim.
	Fork []string `json:"fork,omitempty"`
	// ForkEvents are the values of the Event role whose job runs code a fork may control under the base's identity
	// (GitHub's and Forgejo's pull_request_target); a token with one is a fork's pipeline (R-CI-012).
	ForkEvents []string `json:"forkEvents,omitempty"`
	// Mutable are claims a user of the CI system can change; a condition on one is warned (R-CI-010).
	Mutable []string `json:"mutable,omitempty"`
	// Job are further top-level claims that name the job or its code: the issuance record keeps them (R-CI-020), and a project sees them
	// (Q-CI-37750).
	Job []string `json:"job,omitempty"`
	// Extra are further top-level claims the issuance record keeps for the administrator alone: the runner's.
	Extra []string `json:"extra,omitempty"`
}

// MaxIDBytes is the longest claim Quader takes as the repository or the job of an identity (R-CI-004, Q-STOR-207270). Both stand in the
// keys of the issuance record, the repository also in those of the usage, of a package's owner and of a limit rule. They are numbers and
// UUIDs; the longest text is a job's URL.
const MaxIDBytes = 1024

// NameableID reports whether an administrator can name the repository of an identity by its ID, as the owner of a package (R-AUTHZ-019)
// and in a limit rule (R-LIM-011): 1 to [MaxIDBytes] visible ASCII characters, a number (GitLab, GitHub), a UUID in braces (Bitbucket) or a
// URL (Jenkins).
func NameableID(id string) bool {
	return id != "" && len(id) <= MaxIDBytes && !strings.ContainsFunc(id, func(r rune) bool { return r < '!' || r > '~' })
}

// Identity is the normalised identity of one verified job (R-CI-031): the roles' values, computed once per
// exchange. Quader's own uses read it (the issuance record, the package owner, a signature's origin, the CI view);
// conditions never do.
type Identity struct {
	TenantID       string
	RepositoryID   string
	RepositoryPath string
	Ref            string
	RefType        string
	// RefProtected is "true" or "false" as the protection claim says, "" where the profile has none or the token
	// does not carry it.
	RefProtected string
	Environment  string
	RunID        string
	JobID        string
	ActorID      string
	ActorLogin   string
	Event        string
	Workflow     string
	SHA          string
}

// Of computes the normalised identity of a claim set.
func (r Roles) Of(c Claims) Identity {
	v := func(ref ClaimRef) string { s, _ := ref.Value(c); return s }
	id := Identity{
		TenantID: v(r.TenantID), RepositoryID: v(r.RepositoryID), RepositoryPath: v(r.RepositoryPath), Ref: v(r.Ref),
		RefType: v(r.RefType), Environment: v(r.Environment), RunID: v(r.RunID), JobID: v(r.JobID), ActorID: v(r.ActorID),
		ActorLogin: v(r.ActorLogin), Event: v(r.Event), Workflow: v(r.Workflow), SHA: v(r.SHA),
	}
	if p := v(r.Protection); p == "true" || p == "false" {
		id.RefProtected = p
	}
	return id
}

// ForkPipeline classifies a token before mapping evaluation (R-CI-012): true when two of the profile's fork claims
// are both present and differ, or when the Event role holds one of the profile's ForkEvents. A present fork claim
// that is not one scalar cannot be compared and classifies the token as a fork's: a fork's token is refused, so the
// odd shape fails closed. A profile without fork claims and fork events never classifies a token as a fork's.
func (r Roles) ForkPipeline(c Claims) bool {
	if ev, ok := r.Event.Value(c); ok && slices.Contains(r.ForkEvents, ev) {
		return true
	}
	var seen []string
	for _, name := range r.Fork {
		v, ok := c.lookup(name, nil)
		if !ok {
			continue
		}
		s, isScalar := scalar(v)
		if !isScalar {
			return true
		}
		seen = append(seen, s)
	}
	for _, s := range seen[min(1, len(seen)):] {
		if s != seen[0] {
			return true
		}
	}
	return false
}

// standardClaims are kept by every issuance record (R-CI-020).
func standardClaims() []string { return []string{"iss", "aud", "exp", "iat", "nbf", "jti", "sub"} }

// SnapshotNames are the top-level claims the issuance record keeps (R-CI-020): the registered claims, every role's
// claim, the fork claims and the profile's lists Job and Extra. A claim outside it is dropped, so the record cannot grow
// without bound from a hostile token.
func (r Roles) SnapshotNames() []string {
	out := standardClaims()
	add := func(name string) {
		if name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	for _, ref := range append(r.jobRefs(), r.ActorID, r.ActorLogin) {
		add(ref.Top())
	}
	for _, name := range slices.Concat(r.Fork, r.Job, r.Extra) {
		add(name)
	}
	return out
}

// jobRefs are the references of the roles that name the job: every role but the actor's.
func (r Roles) jobRefs() []ClaimRef {
	return append([]ClaimRef{
		r.TenantID, r.RepositoryID, r.RepositoryPath, r.Ref, r.RefType, r.Protection, r.Environment,
		r.RunID, r.JobID, r.Event, r.Workflow, r.SHA,
	}, r.Identity...)
}

// Snapshot returns the claim snapshot an issuance record stores (R-CI-020): the claims of SnapshotNames, each value
// as the token carried it.
func (r Roles) Snapshot(c Claims) map[string]any {
	names := r.SnapshotNames()
	out := make(map[string]any, len(names))
	for _, name := range names {
		if v, ok := c[name]; ok {
			out[name] = v
		}
	}
	return out
}

// ProjectView returns what a project sees of a claim snapshot (Q-CI-37750): the registered claims without the token's ID, the claims of
// the roles that name the job, the fork claims and the list Job; of a nested claim only the member a role reads. A claim none of them names
// is left out, and a person in `sub` is a `*` (withoutActor). The snapshot is not changed.
func (r Roles) ProjectView(snapshot map[string]any) map[string]any {
	c, out := Claims(snapshot), map[string]any{}
	keep := func(path ClaimRef) {
		v, ok := c[path.Top()]
		if len(path) > 1 {
			v, ok = c.lookup(path[0], path[1:])
		}
		if !ok {
			return
		}
		at := out
		for _, member := range path[:len(path)-1] {
			in, isObject := at[member].(map[string]any)
			if !isObject {
				in = map[string]any{}
				at[member] = in
			}
			at = in
		}
		at[path[len(path)-1]] = v
	}
	for _, name := range slices.Concat(standardClaims(), r.Fork, r.Job) {
		if name != "jti" {
			keep(ClaimRef{name})
		}
	}
	for _, ref := range r.jobRefs() {
		if !ref.IsZero() && ref.Top() != "jti" {
			keep(ref)
		}
	}
	if sub, ok := out["sub"].(string); ok {
		out["sub"] = r.withoutActor(sub)
	}
	return out
}

// withoutActor is sub with `*` for every part after the word SubjectActor or after the name of a claim the actor's roles read, which a CI
// system that lets its users choose the claims of `sub` writes before the claim's value. The parts are separated by the first of `:` and
// `/` the sub holds.
func (r Roles) withoutActor(sub string) string {
	at := strings.IndexAny(sub, ":/")
	if at < 0 {
		return sub
	}
	sep := sub[at : at+1]
	words := []string{r.SubjectActor, r.ActorID.Top(), r.ActorLogin.Top()}
	parts := strings.Split(sub, sep)
	shown := slices.Clone(parts)
	for i, part := range parts[:len(parts)-1] {
		if part != "" && slices.Contains(words, part) {
			shown[i+1] = "*"
		}
	}
	return strings.Join(shown, sep)
}

// UnconfirmedCase is the case of R-CI-032 an issuer is in for its writes.
type UnconfirmedCase string

// The cases of R-CI-032.
const (
	// Confirmed: the profile names a protection claim, so R-CI-011's unprotected_write applies.
	Confirmed UnconfirmedCase = ""
	// UnconfirmedBranch: the token names a repository and a branch but no protection (D3).
	UnconfirmedBranch UnconfirmedCase = "branch"
	// UnconfirmedIdentity: the token names no repository or branch, only an identity (D4).
	UnconfirmedIdentity UnconfirmedCase = "identity"
	// UnconfirmedUnnamed: the issuer names neither a repository and a ref nor an identity, so no write can be pinned.
	UnconfirmedUnnamed UnconfirmedCase = "unnamed"
)

// Unconfirmed is the case of R-CI-032 the roles put an issuer in.
func (r Roles) Unconfirmed() UnconfirmedCase {
	switch {
	case !r.Protection.IsZero():
		return Confirmed
	case !r.RepositoryID.IsZero() && !r.Ref.IsZero():
		return UnconfirmedBranch
	case len(r.Identity) > 0:
		return UnconfirmedIdentity
	}
	return UnconfirmedUnnamed
}

// WritePins are the references a write mapping pins with equals on an issuer without a protection claim (R-CI-032):
// the repository, the ref and the environment where the profile names one (D3), or the identity (D4); nil for the
// confirmed and the unnamed case.
func (r Roles) WritePins() []ClaimRef {
	switch r.Unconfirmed() {
	case UnconfirmedBranch:
		out := []ClaimRef{r.RepositoryID, r.Ref}
		if !r.Environment.IsZero() {
			out = append(out, r.Environment)
		}
		return out
	case UnconfirmedIdentity:
		return slices.Clone(r.Identity)
	}
	return nil
}
