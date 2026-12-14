package ci

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// The writes of a mapping (R-CI-009, R-CI-017, R-CI-019, R-CI-020). Every write runs in one READ COMMITTED
// transaction that takes the issuer row FOR UPDATE first (a project's create takes the project row before
// it), increments the issuer's mappings_version, notifies the change area ci_mappings, keeps the mapping's
// principal and the policies' principal lists in step, ends what the issued tokens hold of a mapping that is
// disabled, deleted or edited in any way but a pure widening (endGrants) and records its audit event, all in
// that transaction.

// tierRef is the tier a save addresses: the administrators', one project's or one delegation's.
type tierRef struct {
	tier    string
	project string // the key, "" for the system tier
	// delegation is the ID of a delegation's tier (R-CI-023), "" otherwise.
	delegation string
	// rights bound the save of a project's Maintainer by what it holds itself (R-CI-019, Q-CI-98); nil for an Owner of the
	// project, the holder of ci:write and every other tier.
	rights *claims.Rights
	// choice is set for the project's provisioning choice (R-CI-041): a mapping of the project's tier, saved under the rules of a
	// provisioning choice.
	choice bool
}

func systemTier() tierRef { return tierRef{tier: TierSystem} }

func projectTier(key string) tierRef { return tierRef{tier: ProjectTier(key), project: key} }

func delegationTier(id string) tierRef { return tierRef{tier: DelegationTier(id), delegation: id} }

// projectChoiceTier is the tier of a project's provisioning choice (R-CI-041): the project's tier, with the rules of a choice.
func projectChoiceTier(key string) tierRef {
	tr := projectTier(key)
	tr.choice = true
	return tr
}

// tierOf is the tier of a saved mapping.
func tierOf(m Mapping) tierRef {
	return tierRef{tier: m.Tier, project: m.Project, delegation: m.Delegation, choice: m.ProjectChoice()}
}

// segment is the middle part of the principal name of a mapping of the tier (Mapping.segment).
func (tr tierRef) segment() string {
	if tr.delegation != "" {
		return tr.tier
	}
	return tr.project
}

// mappingByName reads one mapping of the tier inside a write, with its policies; ok is false when there is none.
// A name is unique within the issuer's tier, so the tier is part of the address.
func mappingByName(ctx context.Context, qs *q.Queries, issuer, tier, name string) (Mapping, bool, error) {
	rows, err := qs.CiMappingByName(ctx, q.CiMappingByNameParams{Issuer: issuer, Tier: tier, Name: name})
	if err != nil || len(rows) == 0 {
		return Mapping{}, false, err
	}
	ms, err := readMappings(ctx, qs, listRows(rows[:1]))
	if err != nil {
		return Mapping{}, false, err
	}
	return ms[0], true, nil
}

func mappingByID(ctx context.Context, qs *q.Queries, id string) (Mapping, error) {
	rows, err := qs.CiMappingByID(ctx, id)
	if err != nil {
		return Mapping{}, err
	}
	if len(rows) == 0 {
		return Mapping{}, fmt.Errorf("ci: the mapping %s vanished inside its transaction", id)
	}
	ms, err := readMappings(ctx, qs, listRows(rows[:1]))
	if err != nil {
		return Mapping{}, err
	}
	return ms[0], nil
}

// saved is what the rules of a save come to: the checked mapping, its warnings and the bindings to write.
type saved struct {
	checked  claims.Checked
	warnings []claims.Warning
	grants   resolvedGrants
	enabled  bool
	// unconfirmed is the note of R-CI-032 the saved mapping carries.
	unconfirmed claims.UnconfirmedCase
	// maxTTL is the lifetime bound to store: the input's, or a delegation's own where the input of a delegated mapping
	// names none (R-CI-023, Q-CI-95).
	maxTTL *int64
}

// check applies every save-time rule to an input inside the transaction: the policies and groups exist
// and, in a project, are the project's; the rules of claims.Check with the actions the policies and groups
// give; the repositories of a project's inline grants are the project's; a delegation's mapping stays within the
// delegation's bounds (R-CI-023), whose row it reads FOR SHARE.
func (s *MappingService) check(ctx context.Context, qs *q.Queries, is Issuer, tr tierRef, projectID, principalID string, in MappingInput) (saved, error) {
	var bounds *claims.Bounds
	if tr.delegation != "" {
		d, err := delegationShareTx(ctx, qs, is, tr.delegation)
		if err != nil {
			return saved{}, err
		}
		b := d.Bounds()
		bounds = &b
		if len(in.Grants.Policies)+len(in.Grants.Groups) > 0 {
			return saved{}, outsideDelegation(claims.CheckDelegated(is.Profile().Roles, b, in.Match, claims.Spec{Policies: in.Grants.Policies, Groups: in.Grants.Groups}, in.MaxTTLSeconds)[:1])
		}
		if in.MaxTTLSeconds == nil {
			in.MaxTTLSeconds = b.MaxTTLSeconds
		}
	}
	sv, err := s.checkRules(ctx, qs, is, tr, projectID, principalID, in)
	if err == nil && tr.rights != nil {
		err = withinOwnRights(*tr.rights, in.Grants, sv.grants.actions, "")
	}
	if err != nil || bounds == nil {
		return sv, err
	}
	if v := claims.CheckDelegated(is.Profile().Roles, *bounds, in.Match, sv.checked.Grants, in.MaxTTLSeconds); len(v) > 0 {
		return saved{}, outsideDelegation(v)
	}
	return sv, nil
}

// outsideDelegation is the 403 outside_delegation of a delegated mapping's violations (R-CI-023), with every violation in
// errors[]: the save is well formed, and its author may not make it.
func outsideDelegation(v []*claims.Error) error {
	fields := make([]errs.FieldError, 0, len(v))
	for _, e := range v {
		fields = append(fields, errs.FieldError{Pointer: e.Pointer, Code: string(e.Reason), Detail: e.Detail})
	}
	return errs.E(errs.Forbidden, errs.CodeOutsideDelegation, fields[0].Detail, errs.WithFields(fields...))
}

// withinOwnRights is the 403 outside_own_rights of a Maintainer's mapping that grants beyond what the Maintainer holds itself
// (R-CI-019, Q-CI-98), with every member outside in errors[]; policyActions are what the mapping's policy entries give it. as names
// the state a refusal is about: "" for the body of the save, "as stored" for the mapping a replace or a delete changes.
func withinOwnRights(r claims.Rights, grants claims.Spec, policyActions []claims.Action, as string) error {
	r.PolicyActions = policyActions
	v := claims.CheckOwnRights(r, grants)
	if len(v) == 0 {
		return nil
	}
	fields := make([]errs.FieldError, 0, len(v))
	for _, e := range v {
		detail := e.Detail
		if as != "" {
			detail = as + ": " + detail
		}
		fields = append(fields, errs.FieldError{Pointer: e.Pointer, Code: string(e.Reason), Detail: detail})
	}
	lead := "The mapping grants beyond your own rights in the project: " + v[0].Detail + "."
	if as != "" {
		lead = "The mapping " + as + " grants beyond your own rights in the project, and you change only a mapping you could have written: " +
			v[0].Detail + "."
	}
	return errs.E(errs.Forbidden, errs.CodeOutsideOwnRights, lead, errs.WithFields(fields...))
}

// storedWithinOwnRights refuses a Maintainer's replace or delete of a mapping that, as stored, grants beyond what the Maintainer
// holds itself (Q-CI-98): an Owner's wider mapping stays the Owner's. The policy entries are read under the locks the write holds.
func storedWithinOwnRights(ctx context.Context, qs *q.Queries, rights *claims.Rights, m Mapping) error {
	if rights == nil {
		return nil
	}
	rows, err := qs.CiMappingPolicyBindings(ctx, []string{m.PrincipalID})
	if err != nil {
		return err
	}
	var acts []claims.Action
	for _, r := range rows {
		if r.Project != m.Project {
			continue
		}
		for _, a := range r.Actions {
			acts = append(acts, claims.Action(a))
		}
	}
	return withinOwnRights(*rights, m.Grants, acts, "as stored")
}

// checkRules is check without the bounds of a delegation.
func (s *MappingService) checkRules(ctx context.Context, qs *q.Queries, is Issuer, tr tierRef, projectID, principalID string, in MappingInput) (saved, error) {
	enabled, opts := withDefaults(in)
	rg, fields, err := s.resolveGrants(ctx, qs, tr, principalID, in.Grants)
	if err != nil {
		return saved{}, err
	}
	if err := mappingViolation(fields); err != nil {
		return saved{}, err
	}
	facts := is.Facts(tr.project)
	facts.EveryJob = tr.tier == TierEveryJob
	facts.Delegation = tr.delegation != ""
	facts.Provisioning = tr.tier == TierProvisioning || tr.choice
	checked, warnings, err := claims.Check(facts, claims.SaveInput{
		Name: in.Name, Match: in.Match, Grants: in.Grants, Options: opts, PolicyActions: rg.actions, LoginIssuer: s.loginIssuer(is),
	}, claims.DefaultLimits())
	if err != nil {
		if fe := fieldOfCheck(err); fe != nil {
			return saved{}, mappingViolation(fe)
		}
		return saved{}, err
	}
	if tr.project != "" {
		fe, err := outsideFields(ctx, qs, tr.project, projectID, checked.Grants)
		if err != nil {
			return saved{}, err
		}
		if err := mappingViolation(fe); err != nil {
			return saved{}, err
		}
	}
	unconfirmed := claims.Unconfirmed(facts, claims.SaveInput{Match: in.Match, Grants: checked.Grants, PolicyActions: rg.actions})
	return saved{checked: checked, warnings: warnings, grants: rg, enabled: enabled, unconfirmed: unconfirmed, maxTTL: in.MaxTTLSeconds}, nil
}

// Create creates a system-tier mapping and returns it with the warnings of the save.
func (s *MappingService) Create(ctx context.Context, caller Actor, issuer string, in MappingInput) (MappingResult, error) {
	return s.create(ctx, caller, issuer, systemTier(), in)
}

// CreateTx is [MappingService.Create] in the caller's transaction (the idempotent create of R-API-014).
func (s *MappingService) CreateTx(ctx context.Context, tx meta.Tx, caller Actor, issuer string, in MappingInput) (MappingResult, error) {
	return s.createIn(ctx, tx, caller, issuer, systemTier(), in)
}

// CreateIn creates a mapping of the project's tier on the issuer named by in.Issuer (Q-CI-26); rights bound the save of a
// Maintainer (R-CI-019, Q-CI-98), nil for an Owner and the holder of ci:write.
func (s *MappingService) CreateIn(ctx context.Context, caller Actor, project string, rights *claims.Rights, in MappingInput) (MappingResult, error) {
	tr, err := projectCreate(project, rights, in)
	if err != nil {
		return MappingResult{}, err
	}
	return s.create(ctx, caller, in.Issuer, tr, in)
}

// CreateInTx is [MappingService.CreateIn] in the caller's transaction (the idempotent create of R-API-014).
func (s *MappingService) CreateInTx(ctx context.Context, tx meta.Tx, caller Actor, project string, rights *claims.Rights, in MappingInput) (MappingResult, error) {
	tr, err := projectCreate(project, rights, in)
	if err != nil {
		return MappingResult{}, err
	}
	return s.createIn(ctx, tx, caller, in.Issuer, tr, in)
}

// projectCreate is the tier of a project mapping's create, after the checks that need no database.
func projectCreate(project string, rights *claims.Rights, in MappingInput) (tierRef, error) {
	if wellknown.IsProject(project) {
		return tierRef{}, errs.E(errs.Conflict, errs.CodeManagedByProduct, "The project upstream has no CI mappings (R-AUTHZ-041).")
	}
	if in.Issuer == "" {
		return tierRef{}, mappingViolation([]errs.FieldError{field("/issuer", "required", "A project's mapping names its issuer.")})
	}
	tr := projectTier(project)
	tr.rights = rights
	return tr, nil
}

func (s *MappingService) create(ctx context.Context, caller Actor, issuerName string, tr tierRef, in MappingInput) (MappingResult, error) {
	var out MappingResult
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) (err error) {
		out, err = s.createIn(ctx, tx, caller, issuerName, tr, in)
		return err
	})
	if err != nil {
		return MappingResult{}, err
	}
	return out, nil
}

// createIn creates a mapping of the tier in tx: the shape, the issuer's lock, the project's, the name's uniqueness, then
// createTx.
func (s *MappingService) createIn(ctx context.Context, tx meta.Tx, caller Actor, issuerName string, tr tierRef, in MappingInput) (MappingResult, error) {
	fields := s.shapeFields(in)
	if tr.tier == TierSystem && in.Name == EveryJobName {
		// R-CI-039: the every-job mapping's principal is "<issuer>/every-job", the one a system mapping of the name would have.
		fields = append(fields, field("/name", "invalid_name", "The name every-job is the issuer's every-job mapping's (PUT /api/v1/ci/issuers/{issuer}/every-job)."))
	}
	if err := mappingViolation(fields); err != nil {
		return MappingResult{}, err
	}
	var out MappingResult
	err := func() error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		projectID := ""
		if tr.project != "" {
			ids, err := qs.CiProjectLock(ctx, tr.project)
			if err != nil {
				return err
			}
			if len(ids) == 0 {
				return projectNotFound(tr.project)
			}
			projectID = ids[0]
		}
		lock, err := lockIssuer(ctx, qs, issuerName, errs.AnyRevision)
		if err != nil {
			return err
		}
		is, _, err := loadByID(ctx, qs, lock.ID)
		if err != nil {
			return err
		}
		if err := availableTo(is, tr); err != nil {
			return err
		}
		if _, exists, err := mappingByName(ctx, qs, is.Name, tr.tier, in.Name); err != nil {
			return err
		} else if exists {
			return errs.E(errs.Conflict, errs.CodeAlreadyExists, fmt.Sprintf("A mapping named %q exists on the CI issuer %q.", in.Name, is.Name))
		}
		out, err = s.createTx(ctx, tx, qs, caller, is, tr, projectID, in)
		return err
	}()
	if err != nil {
		return MappingResult{}, err
	}
	return out, nil
}

// createTx creates a mapping of the tier in the caller's transaction, which holds the issuer row FOR UPDATE (and the
// project's row for a project's tier) and has found no mapping of the name in the tier.
func (s *MappingService) createTx(ctx context.Context, tx meta.Tx, qs *q.Queries, caller Actor, is Issuer, tr tierRef, projectID string, in MappingInput) (MappingResult, error) {
	actor := actorOf(caller)
	var out MappingResult
	err := func() error {
		n, err := qs.CiMappingCount(ctx, is.ID)
		if err != nil {
			return err
		}
		if limit := s.o.Config.Mappings.MaxPerIssuer; limit > 0 && int(n) >= limit {
			return mappingViolation([]errs.FieldError{field("", errs.CodeMappingLimitReached, fmt.Sprintf("The issuer holds %d mappings, the limit ci.mappings.max_per_issuer.", limit))})
		}
		if err := s.checkProjectQuota(ctx, qs, is.ID, tr); err != nil {
			return err
		}
		sv, err := s.check(ctx, qs, is, tr, projectID, "", in)
		if err != nil {
			return err
		}
		id, principalID := newID(), newID()
		if err := s.checkPriority(ctx, qs, is.ID, tr.tier, in.Priority, id); err != nil {
			return err
		}
		if _, err := qs.CiMappingPrincipalInsert(ctx, q.CiMappingPrincipalInsertParams{ID: principalID, Name: principalNameOf(is.Name, tr.segment(), nameInTier(tr.tier, in.Name)), Actor: principal.IDOrEmpty(caller.ID)}); err != nil {
			return err
		}
		writer, err := token.IssuerOf(ctx, qs, actor)
		if err != nil {
			return err
		}
		rows, err := qs.CiMappingInsert(ctx, q.CiMappingInsertParams{
			ID: id, IssuerID: is.ID, PrincipalID: principalID, Tier: tr.tier, ProjectID: projectID, DelegationID: tr.delegation, Name: in.Name,
			Priority: int32(in.Priority), Enabled: sv.enabled, //nolint:gosec // 1 to 1000000, checked
			Match: conditionJSON(in.Match), Grants: storedGrants(sv.checked.Grants, sv.grants.groupIDs, sv.grants.accountIDs), MaxTtlSecs: derefInt(sv.maxTTL),
			Options: optionsJSON(sv.checked.Options), Labels: labelsJSON(in.Labels), Description: in.Description, CreatedBy: mappingLabel(caller),
			WrittenBy: writer.ID, WriterWasExternal: writer.WasExternal,
		})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return priorityTaken(in.Priority, tr.tier)
		}
		if err := managed.MarkTx(ctx, qs, managed.CIMapping(id)); err != nil {
			return err
		}
		if !sv.enabled {
			if err := qs.CiMappingPrincipalSetStatus(ctx, q.CiMappingPrincipalSetStatusParams{Status: "disabled", ID: principalID}); err != nil {
				return err
			}
		}
		if _, _, err := s.applyBindings(ctx, tx, qs, &actor, principalID, sv.grants); err != nil {
			return err
		}
		if err := s.bump(ctx, tx, qs, is.ID); err != nil {
			return err
		}
		if err := s.notifyMappingState(tx, id); err != nil {
			return err
		}
		after, err := mappingByID(ctx, qs, id)
		if err != nil {
			return err
		}
		out = MappingResult{Mapping: after, Warnings: sv.warnings}
		out.Mapping.Unconfirmed = sv.unconfirmed
		return s.o.Recorder.RecordTx(ctx, tx, mappingEvent(audit.EventCIMappingCreated, actor, nil, &after, false))
	}()
	if err != nil {
		return MappingResult{}, err
	}
	return out, nil
}

// availableTo is the 422 issuer_not_available of a create or a replace in a project's tier (R-CI-035): a project
// references only an issuer that an administrator made available to projects. The issuer row is locked, so the answer
// holds until the write commits. Whether the issuer is enabled does not count here: a disabled issuer already refuses
// every exchange, and its Owners may still narrow what they keep. A delete is never refused: it ends a reference.
func availableTo(is Issuer, tr tierRef) error {
	if tr.project == "" || is.AvailableToProjects {
		return nil
	}
	return mappingViolation([]errs.FieldError{field("/issuer", errs.CodeIssuerNotAvailable,
		fmt.Sprintf("The CI issuer %q is not available to projects; an administrator makes it available.", is.Name))})
}

// bump increments the issuer's mappings_version and notifies the change area ci_mappings (R-CI-009).
func (s *MappingService) bump(ctx context.Context, tx meta.Tx, qs *q.Queries, issuerID string) error {
	if _, err := qs.CiIssuerBumpMappings(ctx, issuerID); err != nil {
		return err
	}
	return s.notifyMappings(tx, issuerID)
}

// checkProjectQuota is the 422 of a project's tier that holds ci.mappings.max_per_project mappings of the issuer
// (Q-CI-49): every exchange of the issuer evaluates every tier, so one project's mappings must neither fill the
// issuer's limit nor make the exchanges of every other project's jobs expensive. The issuer row is locked, so the
// count holds until the write commits. A delegation's tier has the same bound, for the same reason (R-CI-023, Q-CI-95).
func (s *MappingService) checkProjectQuota(ctx context.Context, qs *q.Queries, issuerID string, tr tierRef) error {
	limit := s.o.Config.Mappings.MaxPerProject
	if (tr.project == "" && tr.delegation == "") || limit <= 0 {
		return nil
	}
	n, err := qs.CiMappingCountOfTier(ctx, q.CiMappingCountOfTierParams{IssuerID: issuerID, Tier: tr.tier})
	if err != nil {
		return err
	}
	if int(n) >= limit {
		holder := fmt.Sprintf("The project %q", tr.project)
		if tr.delegation != "" {
			holder = fmt.Sprintf("The delegation %s", tr.delegation)
		}
		return mappingViolation([]errs.FieldError{field("", errs.CodeMappingLimitReached,
			fmt.Sprintf("%s holds %d mappings of this issuer, the limit ci.mappings.max_per_project.", holder, limit))})
	}
	return nil
}

func priorityTaken(priority int, tier string) error {
	return errs.E(errs.Conflict, errs.CodePriorityTaken, fmt.Sprintf("Another mapping of the tier %q has the priority %d; priorities are unique per tier.", tier, priority))
}

// checkPriority is the 409 of a priority another mapping of the tier holds; the issuer row is locked, so
// nobody takes it between this read and the write.
func (s *MappingService) checkPriority(ctx context.Context, qs *q.Queries, issuerID, tier string, priority int, id string) error {
	holders, err := qs.CiMappingPriorityHolder(ctx, q.CiMappingPriorityHolderParams{IssuerID: issuerID, Tier: tier, Priority: int32(priority), ID: id}) //nolint:gosec // 1 to 1000000, checked
	if err != nil {
		return err
	}
	if len(holders) > 0 {
		return priorityTaken(priority, tier)
	}
	return nil
}

// widens reports whether a replace only widens the mapping: before grants no job anything after does not. It is the
// comparator of R-CI-020 read in reverse (mappingNarrower.Narrows(after, before)), so enabled, priority, subject
// kinds, the condition and the identifying fields are equal, and grants, lifetime bound and options differ only in
// the widening direction. A description-only edit widens; a disable, an enable and every change of the condition
// do not (R-CI-013, R-CI-017). A provisioning choice never widens (R-CI-040, R-CI-041): every replace ends its tokens, so a
// pipeline administers by the choice as it was when its token was exchanged and never by an edit made while the token lives.
func widens(before, after Mapping) bool {
	if before.Choice() {
		return false
	}
	return mappingNarrower{}.Narrows(
		mappingJournalState{Valid: true, Record: *recordOfMapping(&after)},
		mappingJournalState{Valid: true, Record: *recordOfMapping(&before)},
	)
}

// endGrants ends what the tokens already issued through a mapping hold of it, the way a disable does (R-CI-013,
// R-CI-017): it ends the mapping's contribution in every unexpired token that carries it, within the revocation bound
// (revokeTokens); it moves the mapping's grant version and notifies the change area authz in the transaction, so a
// grant index that knows the new version drops the old contribution too (the second line after a restore).
// m is the mapping as it was before the write: its IDs and tier are immutable.
func (s *MappingService) endGrants(ctx context.Context, tx meta.Tx, qs *q.Queries, caller Actor, m Mapping) error {
	if err := s.revokeTokens(ctx, tx, qs, caller, m); err != nil {
		return err
	}
	if err := qs.CiMappingEndGrants(ctx, m.ID); err != nil {
		return err
	}
	return s.notifyMappingState(tx, m.ID)
}

// revokeTokens ends the mapping's contribution in the unexpired tokens issued through it, in the caller's transaction:
// a token without another live contribution is revoked, the others live on without it (TokenRevoker.RevokeMappingTx,
// Q-CI-70). A mapping through which no token was ever issued has no issuance record and nothing to end; the revoker is
// asked only otherwise, so the service does not depend on it before the first exchange can happen.
func (s *MappingService) revokeTokens(ctx context.Context, tx meta.Tx, qs *q.Queries, caller Actor, m Mapping) error {
	rows, err := qs.CiMappingHasIssuances(ctx, q.CiMappingHasIssuancesParams{IssuerID: m.IssuerID, ID: m.ID})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	if s.o.Revoker == nil {
		return NotImplemented("W5")
	}
	_, err = s.o.Revoker.RevokeMappingTx(ctx, tx, caller, m, CauseMapping)
	return err
}

// lockMappingOf takes the issuer row FOR UPDATE and reads the mapping name of the tier under it: the same name in another tier
// is another mapping. expected is the version the client saw (errs.AnyRevision for none). The tiers are the system's, the
// every-job mapping's (R-CI-039), a delegation's (R-CI-023) and the projects'. In a project's tier choice addresses the project's
// provisioning choice (R-CI-041) and its absence every other mapping: each has routes of its own, and one never reaches the other.
func (s *MappingService) lockMappingOf(ctx context.Context, qs *q.Queries, issuer, tier, name string, choice bool, expected int64) (Issuer, Mapping, error) {
	lock, err := lockIssuer(ctx, qs, issuer, errs.AnyRevision)
	if err != nil {
		return Issuer{}, Mapping{}, err
	}
	is, _, err := loadByID(ctx, qs, lock.ID)
	if err != nil {
		return Issuer{}, Mapping{}, err
	}
	m, ok, err := mappingByName(ctx, qs, issuer, tier, name)
	if err != nil {
		return Issuer{}, Mapping{}, err
	}
	if !ok || (m.Project != "" && m.ProjectChoice() != choice) {
		return Issuer{}, Mapping{}, mappingOfAddressNotFound(issuer, tier, name, choice)
	}
	if expected != errs.AnyRevision && expected != m.Version {
		return Issuer{}, Mapping{}, errs.Stale("The CI mapping", m.Version)
	}
	return is, m, nil
}

// Replace is a full replacement under If-Match; name is immutable. One event, chosen by enabled. A mapping of
// a project's tier keeps the bounds of its tier when a system administrator replaces it. Every replacement that
// is not a pure widening (widens) ends the grants of the tokens already issued through the mapping (endGrants).
func (s *MappingService) Replace(ctx context.Context, caller Actor, issuer, name string, expected int64, in MappingInput) (MappingResult, error) {
	return s.replace(ctx, caller, issuer, name, TierSystem, nil, false, expected, in)
}

// ReplaceIn is the full replacement of a project's mapping under If-Match; name and issuer are immutable. rights bound a
// Maintainer's replace (Q-CI-98): the mapping as stored and after the change are within them.
func (s *MappingService) ReplaceIn(ctx context.Context, caller Actor, project string, rights *claims.Rights, issuer, name string, expected int64, in MappingInput) (MappingResult, error) {
	return s.replace(ctx, caller, issuer, name, ProjectTier(project), rights, false, expected, in)
}

func (s *MappingService) replace(ctx context.Context, caller Actor, issuer, name, tier string, rights *claims.Rights, choice bool, expected int64, in MappingInput) (MappingResult, error) {
	if in.Name == "" {
		in.Name = name
	}
	fields := s.shapeFields(in)
	if in.Name != name {
		fields = append(fields, field("/name", "immutable", "The member cannot be changed after the resource was created."))
	}
	if in.Issuer != "" && in.Issuer != issuer {
		fields = append(fields, field("/issuer", "immutable", "The member cannot be changed after the resource was created."))
	}
	if err := mappingViolation(uniqueFields(fields)); err != nil {
		return MappingResult{}, err
	}
	var out MappingResult
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		is, before, err := s.lockMappingOf(ctx, qs, issuer, tier, name, choice, expected)
		if err != nil {
			return err
		}
		out, err = s.replaceTx(ctx, tx, qs, caller, is, before, rights, in)
		return err
	})
	if err != nil {
		return MappingResult{}, err
	}
	return out, nil
}

// replaceTx replaces the mapping before in the caller's transaction, which holds the issuer row FOR UPDATE and has
// read before under it at the version the client expects.
func (s *MappingService) replaceTx(ctx context.Context, tx meta.Tx, qs *q.Queries, caller Actor, is Issuer, before Mapping, rights *claims.Rights, in MappingInput) (MappingResult, error) {
	actor := actorOf(caller)
	var out MappingResult
	err := func() error {
		tr := tierOf(before)
		tr.rights = rights
		if err := availableTo(is, tr); err != nil {
			return err
		}
		if err := storedWithinOwnRights(ctx, qs, rights, before); err != nil {
			return err
		}
		sv, err := s.check(ctx, qs, is, tr, before.ProjectID, before.PrincipalID, in)
		if err != nil {
			return err
		}
		if err := s.checkPriority(ctx, qs, is.ID, before.Tier, in.Priority, before.ID); err != nil {
			return err
		}
		if before.Enabled != sv.enabled {
			if err := s.setStatus(ctx, tx, qs, before.PrincipalID, sv.enabled); err != nil {
				return err
			}
			if err := s.notifyMappingState(tx, before.ID); err != nil {
				return err
			}
		}
		// The replace's caller is the mapping's writer from now on (Q-AUTHZ-430).
		writer, err := token.IssuerOf(ctx, qs, actor)
		if err != nil {
			return err
		}
		rows, err := qs.CiMappingUpdate(ctx, q.CiMappingUpdateParams{
			ID: before.ID, Priority: int32(in.Priority), Enabled: sv.enabled, //nolint:gosec // 1 to 1000000, checked
			Match: conditionJSON(in.Match), Grants: storedGrants(sv.checked.Grants, sv.grants.groupIDs, sv.grants.accountIDs), MaxTtlSecs: derefInt(sv.maxTTL),
			Options: optionsJSON(sv.checked.Options), Labels: labelsJSON(in.Labels), Description: in.Description,
			SetWriter: true, WrittenBy: writer.ID, WriterWasExternal: writer.WasExternal,
		})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return mappingNotFound(is.Name, before.Name)
		}
		if err := managed.MarkTx(ctx, qs, managed.CIMapping(before.ID)); err != nil {
			return err
		}
		if _, _, err := s.applyBindings(ctx, tx, qs, &actor, before.PrincipalID, sv.grants); err != nil {
			return err
		}
		if err := s.bump(ctx, tx, qs, is.ID); err != nil {
			return err
		}
		after, err := mappingByID(ctx, qs, before.ID)
		if err != nil {
			return err
		}
		if !widens(before, after) {
			if err := s.endGrants(ctx, tx, qs, caller, before); err != nil {
				return err
			}
			after.GrantVersion++
		}
		out = MappingResult{Mapping: after, Warnings: sv.warnings}
		out.Mapping.Unconfirmed = sv.unconfirmed
		return s.o.Recorder.RecordTx(ctx, tx, mappingEvent(mappingReplaceEvent(before, after), actor, &before, &after, false))
	}()
	if err != nil {
		return MappingResult{}, err
	}
	return out, nil
}

// setStatus mirrors enabled to the principal's status in the transaction (R-CI-017): token validation
// refuses every token of a disabled mapping with principal_disabled, also one that escaped the sweep.
func (s *MappingService) setStatus(ctx context.Context, tx meta.Tx, qs *q.Queries, principalID string, enabled bool) error {
	status := "disabled"
	if enabled {
		status = "active"
	}
	if err := qs.CiMappingPrincipalSetStatus(ctx, q.CiMappingPrincipalSetStatusParams{Status: status, ID: principalID}); err != nil {
		return err
	}
	return principal.NotifyPrincipals(s.o.Changes, tx, principal.ChangePrincipal, principalID)
}

// Delete deletes the mapping, revokes its tokens and deletes its principal. expected is optional.
func (s *MappingService) Delete(ctx context.Context, caller Actor, issuer, name string, expected int64) error {
	return s.deleteOf(ctx, caller, issuer, TierSystem, name, nil, false, expected)
}

// DeleteIn deletes a project's mapping, revokes its tokens and deletes its principal; rights bound a Maintainer's delete to a
// mapping within them as stored (Q-CI-98).
func (s *MappingService) DeleteIn(ctx context.Context, caller Actor, project string, rights *claims.Rights, issuer, name string, expected int64) error {
	return s.deleteOf(ctx, caller, issuer, ProjectTier(project), name, rights, false, expected)
}

// deleteOf deletes the mapping name of the tier, revokes its tokens and deletes its principal; choice addresses a project's
// provisioning choice (lockMappingOf).
func (s *MappingService) deleteOf(ctx context.Context, caller Actor, issuer, tier, name string, rights *claims.Rights, choice bool, expected int64) error {
	actor := actorOf(caller)
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		is, before, err := s.lockMappingOf(ctx, qs, issuer, tier, name, choice, expected)
		if err != nil {
			return err
		}
		if err := storedWithinOwnRights(ctx, qs, rights, before); err != nil {
			return err
		}
		if err := s.revokeTokens(ctx, tx, qs, caller, before); err != nil {
			return err
		}
		if err := s.remove(ctx, tx, qs, actor, before); err != nil {
			return err
		}
		if err := s.bump(ctx, tx, qs, is.ID); err != nil {
			return err
		}
		return s.o.Recorder.RecordTx(ctx, tx, mappingEvent(audit.EventCIMappingDeleted, actor, &before, nil, false))
	})
}

// remove deletes the mapping row and its principal; the policy entries, role bindings and owner entries
// of the principal go with it through their foreign keys (R-AUTHZ-002), and a mapping created later under
// the same name is a new principal.
func (s *MappingService) remove(ctx context.Context, tx meta.Tx, qs *q.Queries, actor audit.Actor, m Mapping) error {
	if err := s.releaseBindings(ctx, tx, qs, actor, m.PrincipalID); err != nil {
		return err
	}
	if err := qs.CiMappingDelete(ctx, m.ID); err != nil {
		return err
	}
	if err := qs.CiMappingPrincipalDelete(ctx, m.PrincipalID); err != nil {
		return err
	}
	if err := s.notifyMappingState(tx, m.ID); err != nil {
		return err
	}
	return principal.NotifyPrincipals(s.o.Changes, tx, principal.ChangePrincipal, m.PrincipalID)
}

// DeleteForIssuerTx deletes every mapping of an issuer and its principal in the caller's transaction, for
// the cascade of an issuer's deletion (R-CI-002): one ci.mapping.deleted per mapping with its journal entry.
// The mappings' tokens are left to the issuer's revocation in the same transaction, and the issuer row
// stays locked by the caller, so the service neither locks it nor bumps its mappings_version.
func (s *MappingService) DeleteForIssuerTx(ctx context.Context, tx meta.Tx, caller Actor, issuerID, _ string) (int, error) {
	qs, err := queriesOf(tx)
	if err != nil {
		return 0, err
	}
	rows, err := qs.CiMappingsOfIssuerID(ctx, issuerID)
	if err != nil {
		return 0, err
	}
	ms, err := readMappings(ctx, qs, listRows(rows))
	if err != nil {
		return 0, err
	}
	actor := actorOf(caller)
	for _, m := range ms {
		if err := s.remove(ctx, tx, qs, actor, m); err != nil {
			return 0, err
		}
		if err := s.o.Recorder.RecordTx(ctx, tx, mappingEvent(audit.EventCIMappingDeleted, actor, &m, nil, true)); err != nil {
			return 0, err
		}
	}
	return len(ms), nil
}
