package repository

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// Members, the deploy target and the pin rules as rows (R-REPO-017, R-REPO-021,
// R-REPO-023): the part of a virtual repository's write that needs PostgreSQL.
// The document-only rules are in validate_virtual.go.

// resolveVirtual checks the references of a virtual document against the other
// repositories and returns them as rows to write. It adds the violations of
// R-REPO-008 that only the database can decide to v: a member that is missing,
// being deleted, of another format (unless the virtual repository's format takes
// members of every format, AnyFormatMembers; a virtual member is always of its own
// format), a virtual member that closes a cycle or nests too deep (R-REPO-018,
// checkNesting), a member of the project upstream that is no preset repository of
// its format or is retired (R-REPO-071), and a deploy target that is not local. id is
// the virtual repository's, 0 on a create. The members
// are locked FOR SHARE in id order, both projects in one statement, so a
// concurrent deletion of a member, or a switch of a member of upstream, waits for
// this transaction instead of changing the repository after it was checked
// (Q-REPO-234). The members and the pin members are written as MemberRef writes
// them: bare keys of project and upstream/<key>; the deploy target is a bare key of
// project (Q-AUTHZ-206, amended by Q-REPO-371). cur is the stored document of an
// update, nil on a create: a member of upstream it lists that has been retired
// since stays (R-REPO-071). Before the members' rows, the repository locks of the
// members the save adds are taken exclusively (lockAddedMembers, Q-REPO-624); held
// has them for an entry of a batch.
func (s *Service) resolveVirtual(ctx context.Context, tx meta.Tx, qs *q.Queries, held *heldLocks, v *validation, project string, id int64, d *Document, cur *Document) (*virtualRel, error) {
	if d.Class != Virtual || d.Virtual == nil {
		return nil, nil
	}
	vs := d.Virtual
	added, err := lockAddedMembers(ctx, tx, qs, held, project, d, cur)
	if err != nil {
		return nil, err
	}
	byRef, err := lockMembers(ctx, qs, project, id, d)
	if err != nil {
		return nil, err
	}
	if err := added.held(byRef); err != nil {
		return nil, err
	}
	if len(vs.Members) > s.maxMembers {
		v.put(errs.AtMost("/virtual/members", int64(s.maxMembers), errs.UnitEntries))
	}
	var listed []string
	if cur != nil && cur.Virtual != nil {
		listed = cur.Virtual.Members
	}
	info, _ := s.cat.Lookup(d.Format)
	anyFormat := AnyFormatMembers(info.Facts)
	rel := &virtualRel{}
	ref := func(k string) relRef { return relRef{id: byRef[k].ID, key: k} }
	var edges []memberEdge
	for i, k := range vs.Members {
		ptr := "/virtual/members/" + strconv.Itoa(i)
		if k == "" || k == d.Key || (strings.Contains(k, "/") && !isUpstreamRef(k)) {
			continue // reported with the document rules
		}
		row, found := byRef[k]
		c := s.checkMember(memberCheck{format: d.Format, anyFormat: anyFormat, ref: k, row: row, found: found, listed: slices.Contains(listed, k)})
		if c.reason != (errs.Reason{}) {
			v.add(ptr, c.reason, c.detail)
			continue
		}
		if c.warning != "" {
			v.warnings = append(v.warnings, Warning{Code: WarningMemberInactive, Pointer: ptr, Detail: c.warning})
		}
		rel.members = append(rel.members, ref(k))
		edges = append(edges, memberEdge{id: row.ID, key: k, virtual: Class(row.Class) == Virtual})
	}
	if err := s.checkNesting(ctx, qs, v, id, edges); err != nil {
		return nil, err
	}
	if vs.DeployTarget != nil {
		if row, found := byRef[*vs.DeployTarget]; found && !row.Upstream && slices.Contains(vs.Members, *vs.DeployTarget) {
			if Class(row.Class) != Local {
				v.add("/virtual/deployTarget", errs.ReasonDeployTarget, "the deployment target must be a local repository")
			} else {
				t := ref(*vs.DeployTarget)
				rel.target = &t
			}
		}
	}
	for _, r := range vs.Pinning.Rules {
		pin := relPin{patterns: slices.Clone(r.Packages)}
		for _, k := range r.Members {
			if _, found := byRef[k]; found && slices.Contains(vs.Members, k) {
				pin.members = append(pin.members, ref(k))
			}
		}
		rel.pins = append(rel.pins, pin)
	}
	if anyFormat {
		// Neither a pin rule nor a claim acts in such a virtual repository (Q-GENERIC-33): the warning would name remedies it has not.
		return rel, nil
	}
	return rel, s.warnUnprotected(ctx, qs, v, rel, byRef)
}

// addedMembers are the members a save adds to a virtual repository, as written, and the ids whose repository locks it took for them.
type addedMembers struct {
	refs   []string
	locked []int64
}

// lockAddedMembers takes the repository locks of the members the document lists and the stored one cur does not (every member on a
// create) exclusively, in one call, before the members' rows (Q-REPO-624): the pre-commit step of a first publish into a repository
// below such a member shares the member's lock, and read the virtual repositories above it without the saved one, so it committed
// before the save's check reads its package, or waits for the save's commit and reads the new membership. The ids are read without
// a lock; held checks them against the rows lockMembers locked. A deploy target and a pin member are members as well, so the members
// cover them.
func lockAddedMembers(ctx context.Context, tx meta.Tx, qs *q.Queries, held *heldLocks, project string, d, cur *Document) (addedMembers, error) {
	a, err := readAddedMembers(ctx, qs, project, d, cur)
	if err != nil {
		return a, err
	}
	return a, held.lockRepositories(ctx, tx, a.locked, "A repository this change adds as a member, or one served together with it, is being written to")
}

// readAddedMembers reads the members of lockAddedMembers and their ids without a lock.
func readAddedMembers(ctx context.Context, qs *q.Queries, project string, d, cur *Document) (addedMembers, error) {
	var listed []string
	if cur != nil && cur.Virtual != nil {
		listed = cur.Virtual.Members
	}
	var a addedMembers
	for _, k := range d.Virtual.Members {
		if !slices.Contains(listed, k) {
			a.refs = append(a.refs, k)
		}
	}
	keys, upstreamKeys := namedKeys(d, a.refs)
	if len(keys)+len(upstreamKeys) == 0 {
		return a, nil
	}
	ids, err := qs.RepositoryIDsByKeys(ctx, q.RepositoryIDsByKeysParams{
		Project: project, Keys: keys, UpstreamProject: wellknown.ProjectKey, UpstreamKeys: upstreamKeys,
	})
	a.locked = ids
	return a, err
}

// held reports a member the save adds whose row lockMembers locked under another id than the one whose repository lock it took: the
// repository was deleted and created again in between, and the runner runs the save again (meta.ErrConcurrentChange).
func (a addedMembers) held(byRef map[string]q.LockRepositoriesByKeysRow) error {
	for _, k := range a.refs {
		if row, ok := byRef[k]; ok && !slices.Contains(a.locked, row.ID) {
			return errConcurrent("A member of the virtual repository was deleted and created again while it was saved; try again.")
		}
	}
	return nil
}

// namedKeys are the keys of the repositories refs name as a virtual document d writes them: the bare keys of the own project and
// the keys of the members written upstream/<key>. A name the document rules refuse is left out.
func namedKeys(d *Document, refs []string) (keys, upstreamKeys []string) {
	for _, k := range refs {
		if uk, ok := upstreamMemberKey(k); ok {
			if !slices.Contains(upstreamKeys, uk) {
				upstreamKeys = append(upstreamKeys, uk)
			}
			continue
		}
		if k != "" && k != d.Key && !strings.Contains(k, "/") && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	return keys, upstreamKeys
}

// lockMembers locks the repositories a virtual document names, its members, its deploy target and its pin members, FOR SHARE in
// one statement and in id order, and returns their rows by the member's written form: the bare key for a repository of project,
// upstream/<key> for a repository of the built-in project (MemberRef). A name the document rules refuse is not looked up. The
// statement locks as well, and returns under no key, the effective members of the virtual repository self (0 on a create), of
// every virtual repository that contains it and of every virtual repository the document names (R-REPO-018, Q-REPO-589): a save
// can change what each of those resolves. A first publish into one of them confirms its exposure under the repository lock of the
// saved virtual repository, of one above it or of a member the save adds, which the save holds exclusively and the publish's
// pre-commit step shares (lockVirtualSave, lockAddedMembers, Q-REPO-624).
func lockMembers(ctx context.Context, qs *q.Queries, project string, self int64, d *Document) (map[string]q.LockRepositoriesByKeysRow, error) {
	vs := d.Virtual
	refs := slices.Clone(vs.Members)
	if vs.DeployTarget != nil {
		refs = append(refs, *vs.DeployTarget)
	}
	for _, r := range vs.Pinning.Rules {
		refs = append(refs, r.Members...)
	}
	keys, upstreamKeys := namedKeys(d, refs)
	byRef := map[string]q.LockRepositoriesByKeysRow{}
	if len(keys)+len(upstreamKeys) == 0 && self == 0 {
		return byRef, nil
	}
	rows, err := postgres.TakeRows(ctx, memberChanging(qname.Repo{Project: project, Key: d.Key}), func() ([]q.LockRepositoriesByKeysRow, error) {
		return qs.LockRepositoriesByKeys(ctx, q.LockRepositoriesByKeysParams{
			Self: self, UpstreamProject: wellknown.ProjectKey, Project: project, Keys: keys, UpstreamKeys: upstreamKeys,
		})
	})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if !r.Named {
			continue
		}
		ref := r.Key
		if r.Upstream && !wellknown.IsProject(project) {
			ref = MemberRef(project, qname.Repo{Project: wellknown.ProjectKey, Key: r.Key})
		}
		byRef[ref] = r
	}
	return byRef, nil
}

// isUpstreamRef reports whether a member is written upstream/<key>.
func isUpstreamRef(k string) bool {
	_, ok := upstreamMemberKey(k)
	return ok
}

// memberCheck is what checkMember decides one member on: the virtual repository's format and whether it takes members of every
// format (AnyFormatMembers), the member as written, its row (when found) and whether the stored document of an update lists it
// already.
type memberCheck struct {
	format    string
	anyFormat bool
	ref       string
	row       q.LockRepositoriesByKeysRow
	found     bool
	listed    bool
}

// memberVerdict is the outcome of checkMember: a violation (reason and detail), or the detail of the warning member_inactive of
// an accepted member of upstream that is not active, or neither.
type memberVerdict struct {
	reason  errs.Reason
	detail  string
	warning string
}

// checkMember applies the rules of R-REPO-008 and R-REPO-071 that need the member's row. A member of the project upstream is a
// preset repository of the virtual repository's format that is not retired; a retired one the document listed before stays
// (R-REPO-071), and one that is not active is accepted with member_inactive, which names it and its state, so a team lists it
// before an administrator switches it on (Q-REPO-372). A virtual repository that takes members of every format accepts a member
// of any format; the Debian check of a remote member's upstream keys is a Debian virtual repository's alone, the one that signs
// what it merges (Q-REPO-543).
func (s *Service) checkMember(c memberCheck) memberVerdict {
	row := c.row
	otherFormat := row.Format != c.format && !c.anyFormat
	unverified := c.format == debFormat && debMemberUnverified(row.Format, row.Class, row.Config)
	if isUpstreamRef(c.ref) {
		facts := s.memberFacts(row)
		switch {
		case !c.found:
			return memberVerdict{reason: errs.ReasonUnknown, detail: c.ref + " is no repository of the project upstream"}
		case facts.System():
			return memberVerdict{reason: errs.ReasonSystemOnly, detail: c.ref + " is used by Quader only and is never a member of a virtual repository"}
		case otherFormat:
			return memberVerdict{reason: errs.ReasonOtherFormat, detail: c.ref + " is of another format: " + row.Format + ", not " + c.format}
		case facts.Retired() && !c.listed:
			return memberVerdict{reason: errs.ReasonUnknown, detail: c.ref + " is no longer offered by Quader"}
		case unverified:
			return memberVerdict{reason: errs.ReasonNeedsOther, detail: c.ref + " carries no deb.upstreamKeys, so it cannot be a member: the virtual repository signs what it merges with its own key and would hand on content nobody checked"}
		}
		if facts.State != wellknown.StateActive {
			return memberVerdict{warning: inactiveDetail(c.ref, facts.State)}
		}
		return memberVerdict{}
	}
	switch {
	case !c.found:
		return memberVerdict{reason: errs.ReasonUnknown, detail: "the project has no repository with the key " + strconv.Quote(c.ref)}
	case Lifecycle(row.Lifecycle) == Deleting:
		return memberVerdict{reason: errs.ReasonUnknown, detail: "the repository is being deleted"}
	case otherFormat:
		return memberVerdict{reason: errs.ReasonOtherFormat, detail: "the repository has the format " + row.Format + ", not " + c.format}
	case Class(row.Class) == Virtual && row.Format != c.format:
		// A virtual repository that takes members of every format nests only virtual repositories of its own format (R-REPO-018).
		return memberVerdict{reason: errs.ReasonOtherFormat, detail: "a virtual member is of the virtual repository's own format: " + row.Format + ", not " + c.format}
	case unverified:
		return memberVerdict{reason: errs.ReasonNeedsOther, detail: "a remote Debian repository without deb.upstreamKeys cannot be a member: the virtual repository signs what it merges with its own key and would hand on content nobody checked"}
	}
	return memberVerdict{}
}

// memberFacts derives the kind and the state of a member of the project upstream from its locked row (Q-REPO-375), nil for any
// other row: disabled is read from the stored document as every read of the repository reads it, so a document that does not
// load counts as off.
func (s *Service) memberFacts(row q.LockRepositoriesByKeysRow) *UpstreamFacts {
	if !row.Upstream || row.UpstreamKind == "" {
		return nil
	}
	r, _ := toRepository(q.Repository{ID: row.ID, Key: row.Key, Class: row.Class, Format: row.Format, Config: row.Config}, wellknown.ProjectKey, s.cat)
	kind := wellknown.Kind(row.UpstreamKind)
	return &UpstreamFacts{Kind: kind, State: wellknown.StateOf(kind, r.Disabled, row.SwitchedOnBefore, row.Retired)}
}

// inactiveDetail is the detail of the warning member_inactive: the member, its state and what it means (R-REPO-071).
func inactiveDetail(ref string, state wellknown.State) string {
	switch state {
	case wellknown.StateSwitchedOff:
		return ref + " is " + string(state) + ": it takes no part until an administrator of Quader switches it on again"
	case wellknown.StateRetired:
		return ref + " is " + string(state) + ": Quader no longer offers it and it takes no part; remove it from the members"
	}
	return ref + " is " + string(state) + ": it takes no part until an administrator of Quader switches it on"
}

// warnUnprotected raises dependency_confusion_unprotected (R-REPO-023): the
// virtual repository has local and remote members, no pin rule, and none of its
// local members claims anything automatically or by a claim of its own. A member
// of the project upstream is a remote member, active or not (R-REPO-071).
func (s *Service) warnUnprotected(ctx context.Context, qs *q.Queries, v *validation, rel *virtualRel,
	byRef map[string]q.LockRepositoriesByKeysRow,
) error {
	if len(rel.pins) > 0 {
		return nil
	}
	var locals []int64
	remotes := false
	for _, m := range rel.members {
		row := byRef[m.key]
		switch Class(row.Class) {
		case Local:
			locals = append(locals, m.id)
			if r, err := toRepository(q.Repository{ID: row.ID, Key: row.Key, Class: row.Class, Format: row.Format, Config: row.Config}, "", s.cat); err == nil && r.autoClaim {
				return nil
			}
		case Remote:
			remotes = true
		}
	}
	if len(locals) == 0 || !remotes {
		return nil
	}
	claiming, err := qs.ListClaimingRepositories(ctx, locals)
	if err != nil {
		return err
	}
	if len(claiming) > 0 {
		return nil
	}
	v.warnings = append(v.warnings, Warning{
		Code: warningUnprotected, Pointer: "/virtual",
		Detail: "the virtual repository has local and remote members, no pin rule, and its local members claim no names (local.autoClaim is off and no claim exists): a public package can shadow an internal name that is not published yet",
	})
	return nil
}

// writeVirtual replaces the rows of a virtual repository with rel. It writes
// only the parts that differ from old (nil on a create) and reports whether the
// member list or deploy target and whether the pin rules changed.
func writeVirtual(ctx context.Context, qs *q.Queries, id int64, rel, old *virtualRel) (membersChanged, pinsChanged bool, err error) {
	if old == nil {
		old = &virtualRel{}
	}
	sameRef := func(a, b relRef) bool { return a.id == b.id }
	if !slices.EqualFunc(old.members, rel.members, sameRef) {
		membersChanged = true
		if err = qs.DeleteVirtualMembers(ctx, id); err != nil {
			return
		}
		for i, m := range rel.members {
			if err = qs.InsertVirtualMember(ctx, q.InsertVirtualMemberParams{VirtualID: id, Position: int32(i), MemberID: m.id}); err != nil { //nolint:gosec // bounded by max_virtual_members
				return
			}
		}
	}
	if (old.target == nil) != (rel.target == nil) || (rel.target != nil && old.target.id != rel.target.id) {
		membersChanged = true
		if err = qs.DeleteVirtualDeployTarget(ctx, id); err != nil {
			return
		}
		if rel.target != nil {
			if err = qs.InsertVirtualDeployTarget(ctx, q.InsertVirtualDeployTargetParams{VirtualID: id, TargetID: rel.target.id}); err != nil {
				return
			}
		}
	}
	if !pinsEqual(old.pins, rel.pins) {
		pinsChanged = true
		if err = qs.DeleteVirtualPinRules(ctx, id); err != nil {
			return
		}
		for i, p := range rel.pins {
			if err = qs.InsertVirtualPinRule(ctx, q.InsertVirtualPinRuleParams{VirtualID: id, Position: int32(i), PackagePatterns: p.patterns}); err != nil { //nolint:gosec // bounded by MaxPinRules
				return
			}
			for _, m := range p.members {
				if err = qs.InsertVirtualPinMember(ctx, q.InsertVirtualPinMemberParams{VirtualID: id, Position: int32(i), MemberID: m.id}); err != nil { //nolint:gosec // bounded by MaxPinRules
					return
				}
			}
		}
	}
	return membersChanged, pinsChanged, nil
}

// pinsEqual compares two pin lists; the members of a rule compare as sets,
// because a read returns them in the order of the member list.
func pinsEqual(a, b []relPin) bool {
	return slices.EqualFunc(a, b, func(x, y relPin) bool {
		if !slices.Equal(x.patterns, y.patterns) || len(x.members) != len(y.members) {
			return false
		}
		for _, m := range x.members {
			if !slices.ContainsFunc(y.members, func(o relRef) bool { return o.id == m.id }) {
				return false
			}
		}
		return true
	})
}

// saveVirtual is writeVirtual for a save: where the member list changes, the names of the claims it brings into effect or takes out of
// it are evaluated again (R-VULN-010).
func (s *Service) saveVirtual(ctx context.Context, tx meta.Tx, qs *q.Queries, row q.Repository, rel, old *virtualRel) (pinsChanged bool, err error) {
	var reach *claimReach
	if old == nil || !slices.EqualFunc(old.members, rel.members, func(a, b relRef) bool { return a.id == b.id }) {
		if reach, err = s.claimReachBefore(ctx, qs, row.Format, row.ID); err != nil {
			return false, err
		}
	}
	if _, pinsChanged, err = writeVirtual(ctx, qs, row.ID, rel, old); err != nil {
		return false, err
	}
	return pinsChanged, s.reevaluateReach(ctx, tx, qs, reach)
}

// virtualSaved is the last step of a save: it tells the replicas of changed pin rules and calls the hook of further members of upstream.
func (s *Service) virtualSaved(ctx context.Context, tx meta.Tx, row q.Repository, saved Repository, pinsChanged bool, rel, old *virtualRel) error {
	if pinsChanged {
		if err := s.notifyPins(tx, saved); err != nil {
			return err
		}
	}
	return s.upstreamMembersAdded(ctx, tx, row, rel, old)
}

// upstreamMembersAdded calls the hook of further members of the project upstream inside the transaction of a save, as its last step; rel
// and old are the relational parts after and before it, nil for a repository that is not virtual and for none.
func (s *Service) upstreamMembersAdded(ctx context.Context, tx meta.Tx, row q.Repository, rel, old *virtualRel) error {
	hook := s.remoteDeps().OnUpstreamMembersAdded
	if hook == nil || rel == nil {
		return nil
	}
	var added []int64
	for _, m := range rel.members {
		if isUpstreamRef(m.key) && (old == nil || !slices.ContainsFunc(old.members, func(o relRef) bool { return o.id == m.id })) {
			added = append(added, m.id)
		}
	}
	if len(added) == 0 {
		return nil
	}
	return hook(ctx, tx, row.ProjectID.String(), row.ID, added)
}

// notifyPins tells the replicas that pin rules changed. They are part of the
// repository snapshot, which the repo_config change of the update drops; the
// area claims carries them as well (R-REPO-023), so that everything that routes
// reads one area.
func (s *Service) notifyPins(tx meta.Tx, r Repository) error {
	return s.notif.Notify(tx, cluster.AreaClaims, 1, claimsPayload{ID: r.ID, Key: r.Name.String(), Op: "pins"})
}

// detachReferences handles the virtual repositories that list a repository when
// it is deleted (R-REPO-013). Without detach the delete answers 409
// repository_referenced naming them. With detach the same transaction removes
// the repository from every member list, deploy target and pin rule, moves the
// ETag of each virtual repository, records an update of it and calls the hooks of
// an update for it, so a format that builds its index in a job is asked for the
// next build. The other hooks compare settings a detach leaves as they are (the
// access settings, the scanning inputs, the interval of a remote's syncs) and
// write nothing. The names whose claims go with the member are evaluated again
// by reevaluateReach.
func (s *Service) detachReferences(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, row q.Repository, project string, detach bool,
	locked lockedDelete,
) error {
	refs, err := lockReferencing(ctx, qs, row.ID, qname.Repo{Project: project, Key: row.Key})
	if err != nil {
		return err
	}
	if len(refs) == 0 {
		return nil
	}
	keys := make([]string, len(refs))
	for i, r := range refs {
		keys[i] = r.Key
	}
	if !detach {
		return errs.E(errs.Conflict, errs.CodeRepositoryReferenced,
			"The repository is referenced by the virtual repositories "+strings.Join(keys, ", ")+"; delete with detach=true or remove the references first.")
	}
	ids := make([]int64, len(refs))
	for i, r := range refs {
		ids[i] = r.ID
	}
	if err := locked.check(ids...); err != nil {
		return err
	}
	before, err := s.referencing(ctx, qs, ids, project)
	if err != nil {
		return err
	}
	reach, err := s.claimReachBefore(ctx, qs, row.Format, row.ID)
	if err != nil {
		return err
	}
	if err := qs.DetachMember(ctx, row.ID); err != nil {
		return err
	}
	if err := s.reevaluateReach(ctx, tx, qs, reach); err != nil {
		return err
	}
	if err := qs.DetachDeployTarget(ctx, row.ID); err != nil {
		return err
	}
	if err := qs.DetachPinMember(ctx, row.ID); err != nil {
		return err
	}
	if err := qs.TouchConfigVersions(ctx, ids); err != nil {
		return err
	}
	after, err := s.referencing(ctx, qs, ids, project)
	if err != nil {
		return err
	}
	for i, v := range after {
		details := eventDetails{Class: v.Class, Format: v.Format, Changes: []string{"virtual"}, Project: v.Name.Project}
		if err := s.recordAndNotify(ctx, tx, c, EventUpdated, v, details, strings.TrimPrefix(EventUpdated, "repository.")); err != nil {
			return err
		}
		if s.hooks != nil {
			if err := s.hooks.OnUpdated(ctx, tx, c, before[i], v); err != nil {
				return err
			}
		}
	}
	return s.notif.Notify(tx, cluster.AreaClaims, 1, claimsPayload{ID: strconv.FormatInt(row.ID, 10), Key: project + "/" + row.Key, Op: "detach"})
}

// referencing reads the virtual repositories ids, whose rows the caller has locked, with their member lists, in the order of ids. One
// whose stored configuration does not load is returned disabled, so that it keeps no member from being deleted.
func (s *Service) referencing(ctx context.Context, qs *q.Queries, ids []int64, project string) ([]Repository, error) {
	rels, err := loadVirtualRels(ctx, qs, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Repository, len(ids))
	for i, id := range ids {
		rows, err := qs.GetRepositoryByID(ctx, id)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return nil, fmt.Errorf("repository: the locked virtual repository %d has no row", id)
		}
		out[i], _ = toRepository(rows[0], project, s.cat)
		if v := out[i].virt; v != nil {
			v.settings = rels[id].settings(*v.settings.MergedMetadataTTLSeconds)
		}
	}
	return out, nil
}
