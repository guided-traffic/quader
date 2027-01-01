package authz

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/profile"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The effective read (R-AUTHZ-024, GET /api/v1/authz/effective): who holds actions on a coordinate or on the names of a namespace,
// and who of them may publish there. The holders are HoldersOn on the request's index; one read-only transaction adds the name's
// ownership rows, the reservation that covers it, whether it holds a version, the CI mappings' inline grants, the principals' rows
// and the memberships of the holders in an owning group. The read is answered to a holder of policies:read, or of manage on the
// coordinate (a namespace: on the repository), and audits nothing, as no read of the policies does.

// The publish verdicts of a holder (R-AUTHZ-024 `publish`): what R-AUTHZ-018 and a reservation make of what the principal holds,
// for the next version of the name, or a new name of the namespace.
const (
	// PublishBypass: a system role gives content:bypass.
	PublishBypass = "bypass"
	// PublishManage: deploy and manage on the coordinate.
	PublishManage = "manage"
	// PublishOwner: deploy, and an owner of the name, or of the reservation that decides a name without owners; a CI mapping also
	// through the CI projects its jobs can come from.
	PublishOwner = "owner"
	// PublishFree: deploy on a name nobody owns or reserves, or where ownership is not checked for the principal.
	PublishFree = "free"
	// PublishNotOwner: deploy, but the name has other owners, lies under a reservation of others, or needs manage (claimed without
	// owners, or versions without a claim).
	PublishNotOwner = "not-owner"
	// PublishNone: no deploy.
	PublishNone = "none"
)

// EffectiveQuery is what the effective read is asked: a repository and a package, a path, or a namespace as the page of a name
// names it (R-UI-220: "@acme", "acme", "team/app"); none of the three asks the repository itself. A path is decided on the package
// the format gives it, which the API completes (Package).
type EffectiveQuery struct {
	Repository    qname.Repo
	Package, Path string
	Namespace     string
}

// EffectiveReservation is the reservation that decides a name without owners (R-AUTHZ-018 rule 1): its pattern and its owners.
type EffectiveReservation struct {
	Pattern string
	Owners  []Owner
}

// EffectiveOwnership is what ownership makes of the coordinate.
type EffectiveOwnership struct {
	// Checked says that ownership decides a publish here: a local repository of a format with package names whose
	// packageOwnership is enforce, and a coordinate with a name or a namespace. A holder that binds (Holder.Binds) is judged by the
	// owners where it is false too.
	Checked bool
	// State, Owners and Versions are the name's: claimed, released or unclaimed, its owners, and whether it holds a live version.
	// "", nil and false for a namespace and where ownership is not checked.
	State    string
	Owners   []Owner
	Versions bool
	// Reservation is the reservation that decides the name, or a new name of the namespace (the most specific reserved claim that
	// covers every name of it); nil for none.
	Reservation *EffectiveReservation

	// spelling is the claimed other spelling whose state and owners these are, "" for the name's own; withheld says that the caller may
	// not read it, so Owners is nil and no verdict rests on them.
	spelling string
	withheld bool
}

// EffectivePrincipal is one holder as the read shows it.
type EffectivePrincipal struct {
	// Ref is the principal reference (R-AUTHZ-002); Kind user, group, service_account or ci_mapping; Name the stored name.
	Ref, Kind, Name string
	// ID, DisplayName and AvatarSHA256 are a user's: the seed of its generated avatar, its display name and its avatar's digest
	// (R-API-077). Project is the project of a project's service account.
	ID, DisplayName, AvatarSHA256, Project string
	Actions                                ActionSet
	Sources                                []HolderSource
	// Covers is set for a namespace (Holder.Covers).
	Covers      string
	Conditional bool
	// Publish is the verdict for a local repository, "" for a remote or a virtual one and where it rests on withheld owners.
	Publish string
	// OwnerIdentities are the CI projects a CI mapping is PublishOwner through (ci:<issuer>:repo:<id>): only their jobs publish. Nil for
	// every other principal and for a mapping that is an owner itself.
	OwnerIdentities []string
}

// Effective is the answer of the effective read.
type Effective struct {
	Repository qname.Repo
	Format     string
	Class      repository.Class
	// Package is the normalized name; Namespace as asked.
	Package, Path, Namespace string
	// Visibility is the level of the repository's artifacts (R-AUTHZ-033): internal reads for every internal subject, public for
	// every request, besides the principals listed.
	Visibility Level
	Epoch      int64
	Ownership  EffectiveOwnership
	Principals []EffectivePrincipal
}

// Effective answers the effective read on the request's index. A caller without policies:read gets the refusal of a read of the
// coordinate first (404 where the repository hides, R-AUTHZ-016) and then the 403 naming manage.
func (o *Ownership) Effective(ctx context.Context, idx *Index, sub Subject, eq EffectiveQuery) (Effective, error) {
	if sub.Anonymous {
		return Effective{}, Unauthenticated()
	}
	r := idx.repo(eq.Repository)
	if r != nil && eq.Package != "" {
		if names := o.e.namesOf(r.Format); names != nil {
			if n, ok := names.Normalize(eq.Package); ok {
				eq.Package = n
			}
		}
	}
	if err := o.mayReadEffective(ctx, idx, sub, eq); err != nil {
		return Effective{}, err
	}
	if r == nil {
		return Effective{}, NotFound()
	}
	hq := HoldersQuery{Repository: r.Name, Package: eq.Package, Path: eq.Path}
	if eq.Namespace != "" {
		e, _ := catalog.Or(o.e.o.Formats).Lookup(r.Format)
		prefix, ok := e.Namespaces.Prefix(strings.ToLower(eq.Namespace))
		if !ok {
			return Effective{}, errs.E(errs.NotFound, errs.CodeNotFound, "The format has no such namespace.")
		}
		hq = HoldersQuery{Repository: r.Name, Namespace: prefix, Deep: e.Namespaces.Nested}
	}
	out := Effective{
		Repository: r.Name, Format: r.Format, Class: r.Class, Package: eq.Package, Path: eq.Path, Namespace: eq.Namespace,
		Visibility: r.artifacts, Epoch: idx.Epoch(),
	}
	err := o.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		mappings, origins, err := effectiveMappings(ctx, qs, r)
		if err != nil {
			return err
		}
		hs, _ := o.e.HoldersOn(idx, hq, mappings)
		binds := slices.ContainsFunc(hs, func(h Holder) bool { return h.Binds })
		own, err := o.effectiveOwnership(ctx, qs, r, hq, binds)
		if err != nil {
			return err
		}
		if own.spelling != "" && !o.e.HoldsOn(idx, sub, string(PoliciesRead)) &&
			!o.e.readsPackage(idx, sub, ExplainCoordinate{Repository: r.Name, Package: own.spelling}) {
			own.Owners, own.withheld = nil, true
		}
		if own.Checked {
			out.Ownership = own // where it is not checked, the answer names no owner but in a binding mapping's verdict
		}
		out.Principals, err = effectivePrincipals(ctx, qs, r, hs, own, origins)
		return err
	})
	return out, err
}

// mayReadEffective is the gate of R-AUTHZ-024: policies:read, or manage on the coordinate, a namespace's on the repository. A
// caller who may not read the coordinate gets its refusal, so the answer never tells a hidden repository from a missing one.
func (o *Ownership) mayReadEffective(ctx context.Context, idx *Index, sub Subject, eq EffectiveQuery) error {
	if o.e.HoldsOn(idx, sub, string(PoliciesRead)) {
		return nil
	}
	c := Coordinate{Repository: eq.Repository}
	if eq.Namespace == "" {
		c.Package, c.Path = eq.Package, eq.Path
	}
	read := c
	read.Kind, read.Actions = KindMetadata, []Action{Read}
	if d := o.e.DecideOn(ctx, idx, sub, o.e.atPackage(idx, read)); d.Outcome != Allow {
		return d.Err()
	}
	c.Kind, c.Actions = KindWrite, []Action{Manage}
	if d := o.e.DecideOn(ctx, idx, sub, o.e.atPackage(idx, c)); d.Outcome != Allow {
		return d.Err()
	}
	return nil
}

// effectiveOwnership reads what ownership makes of the query: for a name its state, owners, versions and the reservation that
// covers it when it has no owners; for a namespace the reservation that covers every name of it. Where the repository does not check
// ownership it reads them only for a holder that binds, and Checked is false.
func (o *Ownership) effectiveOwnership(ctx context.Context, qs *q.Queries, r *repoInfo, hq HoldersQuery, binds bool) (EffectiveOwnership, error) {
	var out EffectiveOwnership
	enforced := r.ownership == OwnershipEnforce
	if r.Class != repository.Local || !enforced && !binds || o.e.namesOf(r.Format) == nil || o.e.systemOnly(r.Format) {
		return out, nil
	}
	if hq.Namespace != "" {
		out.Checked = enforced
		patterns, err := qs.ReservedClaimPatterns(ctx, r.ID)
		if err != nil {
			return out, err
		}
		pattern := repository.CoveringAll(patterns, hq.Namespace, hq.Deep)
		if pattern == "" {
			return out, nil
		}
		owners, err := reservationOwnersOf(ctx, qs, r.ID, pattern)
		out.Reservation = &EffectiveReservation{Pattern: pattern, Owners: owners}
		return out, err
	}
	if hq.Package == "" {
		return out, nil
	}
	out.Checked = enforced
	k := o.key(r, hq.Package)
	var err error
	if out.Versions, err = qs.OwnershipHasVersions(ctx, q.OwnershipHasVersionsParams{RepoID: r.ID, PackageName: hq.Package}); err != nil {
		return out, err
	}
	state, owners, res, err := readCheckState(ctx, qs, k, !out.Versions, false)
	if err != nil {
		return out, err
	}
	out.State, out.Owners, out.Reservation = shownOwnership(state, owners, res)
	if res != nil {
		out.spelling = res.spelling
	}
	return out, nil
}

// shownOwnership is the ownership of a name as the effective read and the explanation show it: a name decided as the claimed name of
// another spelling shows that name's state and owners, every other one its own and the reservation that covers it.
func shownOwnership(state string, owners []Owner, res *reservation) (string, []Owner, *EffectiveReservation) {
	switch {
	case res == nil:
		return state, owners, nil
	case res.spelling != "":
		return StateClaimed, res.owners, nil
	}
	return state, owners, &EffectiveReservation{Pattern: res.pattern, Owners: res.owners}
}

// reservationOwnersOf reads the owners of one reserved pattern of a repository.
func reservationOwnersOf(ctx context.Context, qs *q.Queries, repoID int64, pattern string) ([]Owner, error) {
	res, err := readReservationOwners(ctx, qs, repoID, pattern)
	if err != nil {
		return nil, err
	}
	return res.owners, nil
}

// jobOrigin is where the jobs of a CI mapping can come from: its issuer, the claim that names a job's project there and the mapping's
// condition.
type jobOrigin struct {
	issuerID string
	project  claims.ClaimRef
	match    claims.Node
}

// originOf is the origin of a mapping's jobs, nil where its condition does not parse: it admits no job.
func originOf(issuerID, issuerKind, issuerRecipe string, repositoryClaim []string, match []byte) *jobOrigin {
	cond, err := claims.ParseCondition(match)
	if err != nil {
		return nil
	}
	roles := profile.Of(issuerKind, issuerRecipe, nil, repositoryClaim, nil, nil).Roles
	return &jobOrigin{issuerID: issuerID, project: roles.RepositoryID, match: cond}
}

// effectiveMappings reads the inline grants of the CI mappings that may reach a repository of r's project, and by principal ID where
// their jobs can come from. A stored specification that does not parse grants nothing (fail closed), a condition that does not parse
// admits no job.
func effectiveMappings(ctx context.Context, qs *q.Queries, r *repoInfo) ([]CIMappingGrants, map[string]*jobOrigin, error) {
	rows, err := qs.AuthzEffectiveCIMappings(ctx, r.projectID)
	if err != nil {
		return nil, nil, err
	}
	out := make([]CIMappingGrants, 0, len(rows))
	origins := map[string]*jobOrigin{}
	for _, row := range rows {
		var spec claims.Spec
		if json.Unmarshal(row.Grants, &spec) != nil || len(spec.Inline) == 0 {
			continue
		}
		out = append(out, CIMappingGrants{PrincipalID: row.PrincipalID, ProjectID: row.ProjectID, ProjectKey: row.ProjectKey, Inline: spec.Inline})
		origins[row.PrincipalID] = originOf(row.IssuerID, row.IssuerKind, row.IssuerRecipe, row.RepositoryClaim, row.Match)
	}
	return out, origins, nil
}

// effectivePrincipals turns the holders into the answer's rows: a principal that is not active (a disabled user, a disabled CI
// mapping) holds no working credential and is left out, as is the local administrator; each row gets its publish verdict, a CI
// mapping's with where its jobs come from (origins, by principal ID).
func effectivePrincipals(ctx context.Context, qs *q.Queries, r *repoInfo, hs []Holder, own EffectiveOwnership, origins map[string]*jobOrigin) ([]EffectivePrincipal, error) {
	ids := make([]string, len(hs))
	for i, h := range hs {
		ids[i] = h.PrincipalID
	}
	rows, err := qs.AuthzEffectivePrincipals(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]q.AuthzEffectivePrincipalsRow, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	member, err := ownerMemberships(ctx, qs, hs, own)
	if err != nil {
		return nil, err
	}
	out := make([]EffectivePrincipal, 0, len(hs))
	for _, h := range hs {
		row, ok := byID[h.PrincipalID]
		if !ok || row.Status != "active" || row.BreakGlass {
			continue
		}
		p := EffectivePrincipal{
			Ref: refOfRow(row.Kind, row.Name), Kind: row.Kind, Name: row.Name, Project: row.ProjectKey,
			Actions: h.Actions, Sources: h.Sources, Covers: h.Covers, Conditional: h.Conditional,
		}
		if row.Kind == dbUser {
			p.ID, p.DisplayName, p.AvatarSHA256 = row.ID, row.DisplayName, row.AvatarSha256
		}
		if r.Class == repository.Local {
			p.Publish, p.OwnerIdentities = publishVerdict(h, own, member[h.PrincipalID], origins[h.PrincipalID])
		}
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b EffectivePrincipal) int {
		if c := strings.Compare(kindOrder(a.Kind), kindOrder(b.Kind)); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, nil
}

// kindOrder orders the rows: users, groups, service accounts, CI mappings, as the principal lookup ranks them (R-API-077).
func kindOrder(kind string) string {
	switch kind {
	case dbUser:
		return "0"
	case dbGroup:
		return "1"
	case dbServiceAcct:
		return "2"
	}
	return "3" + kind
}

// ownerMemberships maps each holder that is a user or a service account to the owning groups it is a member of: the owners of the
// name, or of the reservation that decides it. One query, and none where no group owns.
func ownerMemberships(ctx context.Context, qs *q.Queries, hs []Holder, own EffectiveOwnership) (map[string]map[string]bool, error) {
	var groups []string
	for _, ow := range deciding(own) {
		if ow.principalID != "" {
			groups = append(groups, ow.principalID)
		}
	}
	if len(groups) == 0 || len(hs) == 0 {
		return nil, nil
	}
	members := make([]string, len(hs))
	for i, h := range hs {
		members[i] = h.PrincipalID
	}
	rows, err := qs.AuthzEffectiveMemberships(ctx, q.AuthzEffectiveMembershipsParams{MemberIds: members, GroupIds: groups})
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]bool{}
	for _, row := range rows {
		if out[row.MemberID] == nil {
			out[row.MemberID] = map[string]bool{}
		}
		out[row.MemberID][row.GroupID] = true
	}
	return out, nil
}

// deciding are the owners that decide the next publish: the name's, or for a name without owners the reservation's.
func deciding(own EffectiveOwnership) []Owner {
	if len(own.Owners) > 0 || own.Reservation == nil {
		return own.Owners
	}
	return own.Reservation.Owners
}

// publishVerdict applies R-AUTHZ-018 and the reservation to what the holder holds, in judge's order: content:bypass; no deploy;
// manage; ownership not checked for the holder (a mapping that binds is always checked, keyFor); owners withheld from the caller, which
// give no verdict; a name with owners; a name without owners and versions that a reservation decides; a free name;
// every other name without owners needs manage (rule 3, rule 6). inGroups are the owning groups the holder is a member of, origin is
// where a CI mapping's jobs come from, nil for every other holder. identities are the CI projects the verdict PublishOwner rests on, nil
// where the holder is an owner itself.
func publishVerdict(h Holder, own EffectiveOwnership, inGroups map[string]bool, origin *jobOrigin) (verdict string, identities []string) {
	switch {
	case h.Bypass:
		return PublishBypass, nil
	case !h.Actions.Has(Deploy):
		return PublishNone, nil
	case h.Actions.Has(Manage):
		return PublishManage, nil
	case !own.Checked && !h.Binds:
		return PublishFree, nil
	case own.withheld:
		return "", nil
	case len(own.Owners) > 0:
		return ownerOr(h, own.Owners, inGroups, origin)
	case own.State == StateClaimed || own.Versions:
		return PublishNotOwner, nil
	case own.Reservation != nil:
		return ownerOr(h, own.Reservation.Owners, inGroups, origin)
	}
	return PublishFree, nil
}

// ownerOr is PublishOwner when the holder, or an owning group it is a member of, is one of the owners, or when a CI project its jobs can
// come from is (ownerIdentitiesOf), else PublishNotOwner.
func ownerOr(h Holder, owners []Owner, inGroups map[string]bool, origin *jobOrigin) (verdict string, identities []string) {
	for _, ow := range owners {
		if ow.principalID != "" && (ow.principalID == h.PrincipalID || inGroups[ow.principalID]) {
			return PublishOwner, nil
		}
	}
	if ids := ownerIdentitiesOf(origin, owners); len(ids) > 0 {
		return PublishOwner, ids
	}
	return PublishNotOwner, nil
}

// ownerIdentitiesOf are the CI projects among the owners that jobs of the mapping can come from (Q-AUTHZ-17000): those of its issuer that
// its condition does not exclude. A job of one publishes whatever the ownership mode of the grant is (ciOwnFacts.owns).
func ownerIdentitiesOf(origin *jobOrigin, owners []Owner) []string {
	if origin == nil {
		return nil
	}
	var out []string
	for _, ow := range owners {
		if ow.ciIssuerID != "" && ow.ciIssuerID == origin.issuerID && origin.match.MayAdmit(origin.project, ow.ciRepositoryID) {
			out = append(out, ow.Owner)
		}
	}
	return out
}
