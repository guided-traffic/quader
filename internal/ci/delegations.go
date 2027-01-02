package ci

import (
	"context"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
)

// Delegated mapping management (R-CI-023, Q-CI-94 to Q-CI-96). A system administrator delegates the mappings of some CI
// repositories or tenants of one issuer to a user or a group: the delegation names the IDs a mapping of its tier must pin,
// the repositories it may grant on, the actions and a lifetime bound. The delegate manages the mappings of the tier
// "delegation:<id>" through the issuer's mapping routes with ?tier=delegation:<id>; every save of such a mapping is
// bounded by the delegation (check, claims.CheckDelegated). Tiers combine by union (R-CI-009), so a delegate's mapping
// only adds within its bounds and neither shadows nor reduces what another tier gives.
//
// Every write takes the issuer row FOR UPDATE first, as a mapping write does, then the delegation's row: a change of the
// bounds and a save of one of its mappings run one after the other. A change that does not only widen is refused while a
// mapping of the tier would fall outside the new bounds (409 mappings_outside_delegation), so every stored delegated
// mapping is within its delegation and so is every token issued through one. Deleting a delegation deletes its mappings,
// each with its ci.mapping.deleted and the revocation of its tokens, then the delegation.

// Delegation is a delegation of an issuer's mappings (R-CI-023) as the API and the services read it.
type Delegation struct {
	ID       string
	IssuerID string
	Issuer   string
	// Delegate is the delegate's reference, "user:<name>" or "group:<name>"; DelegateKind and DelegateID its kind and ID.
	// Delegate and DelegateID are "" once the user or group was deleted: the delegation stays, and nobody manages it.
	Delegate     string
	DelegateKind string
	DelegateID   string
	// AllowedRepositoryIDs and AllowedTenantIDs are the CI repository and tenant IDs of the issuer's profile (R-CI-031) a
	// delegated mapping pins.
	AllowedRepositoryIDs []string
	AllowedTenantIDs     []string
	// AllowedRepositories are the instance selectors a delegated mapping's inline grants stay within.
	AllowedRepositories []string
	AllowedActions      []claims.Action
	MaxTTLSeconds       *int64
	Description         string
	Version             int64
	CreatedBy           string
	CreatedAt           time.Time
	UpdatedAt           time.Time
	// MappingCount is the number of mappings of the delegation's tier.
	MappingCount int
}

// Tier is the delegation's tier, "delegation:<id>".
func (d Delegation) Tier() string { return DelegationTier(d.ID) }

// Bounds are the delegation's bounds as the claim engine applies them.
func (d Delegation) Bounds() claims.Bounds {
	return claims.Bounds{
		RepositoryIDs: d.AllowedRepositoryIDs, TenantIDs: d.AllowedTenantIDs, Repositories: d.AllowedRepositories,
		Actions: d.AllowedActions, MaxTTLSeconds: d.MaxTTLSeconds,
	}
}

// DelegationInput is the request body of POST and PUT of a delegation: the full representation.
type DelegationInput struct {
	Delegate             string
	AllowedRepositoryIDs []string
	AllowedTenantIDs     []string
	AllowedRepositories  []string
	AllowedActions       []claims.Action
	MaxTTLSeconds        *int64
	Description          string
}

// DelegationRef names a delegation whose delegate a caller is: the issuer and the ID.
type DelegationRef struct {
	Issuer string
	ID     string
}

// Delegations is the management of delegations and of the mappings of their tiers (R-CI-023). MappingService implements
// it. The handler admits a delegate only on the routes of its own delegation (the declaration's ciDelegation); the service
// applies the bounds to every save, whoever makes it.
type Delegations interface {
	// ListDelegations returns the delegations of an issuer, oldest first.
	ListDelegations(ctx context.Context, issuer string) ([]Delegation, error)
	// GetDelegation returns one delegation of the issuer; one of another issuer is 404.
	GetDelegation(ctx context.Context, issuer, id string) (Delegation, error)
	// CreateDelegation creates a delegation and records ci.delegation.created.
	CreateDelegation(ctx context.Context, actor Actor, issuer string, in DelegationInput) (Delegation, error)
	// ReplaceDelegation replaces it under If-Match; 409 mappings_outside_delegation when a mapping of its tier would
	// fall outside the new bounds.
	ReplaceDelegation(ctx context.Context, actor Actor, issuer, id string, expected int64, in DelegationInput) (Delegation, error)
	// DeleteDelegation deletes its mappings (each ci.mapping.deleted, their tokens revoked) and the delegation.
	DeleteDelegation(ctx context.Context, actor Actor, issuer, id string, expected int64) error
	// DelegationsOf lists the delegations whose delegate is in the subject's set (its user and its groups), for a
	// credential that may act as a delegate (authz.MayDelegate): the admission of the routes and /authz/me.
	DelegationsOf(ctx context.Context, sub Actor) ([]DelegationRef, error)

	// The mappings of a delegation's tier: the operations of R-CI-019 with ?tier=delegation:<id>.
	ListDelegated(ctx context.Context, issuer, id string) ([]Mapping, error)
	GetDelegated(ctx context.Context, issuer, id, name string) (Mapping, error)
	CreateDelegated(ctx context.Context, actor Actor, issuer, id string, in MappingInput) (MappingResult, error)
	// CreateDelegatedTx is CreateDelegated in the caller's transaction, for the idempotent create of R-API-014.
	CreateDelegatedTx(ctx context.Context, tx meta.Tx, actor Actor, issuer, id string, in MappingInput) (MappingResult, error)
	ReplaceDelegated(ctx context.Context, actor Actor, issuer, id, name string, expected int64, in MappingInput) (MappingResult, error)
	DeleteDelegated(ctx context.Context, actor Actor, issuer, id, name string, expected int64) error
	// EvaluateDelegated is the dry run over the delegation's tier only.
	EvaluateDelegated(ctx context.Context, issuer, id string, req EvaluateRequest) (EvaluateResult, error)
}

var _ Delegations = (*MappingService)(nil)

func delegationNotFound(issuer, id string) error {
	return errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("The delegation %q of the CI issuer %q does not exist.", id, issuer))
}

func toDelegation(r q.CiDelegationListRow) Delegation {
	d := Delegation{
		ID: r.ID, IssuerID: r.IssuerID, Issuer: r.Issuer,
		DelegateKind: r.PrincipalKind, DelegateID: r.PrincipalID,
		AllowedRepositoryIDs: orNone(r.AllowedRepositoryIds), AllowedTenantIDs: orNone(r.AllowedTenantIds),
		AllowedRepositories: orNone(r.AllowedRepositories), Description: r.Description, Version: r.Version, CreatedBy: r.CreatedBy,
		CreatedAt: time.UnixMicro(r.CreatedUs).UTC(), UpdatedAt: time.UnixMicro(r.UpdatedUs).UTC(), MappingCount: int(r.MappingCount),
	}
	for _, a := range r.AllowedActions {
		d.AllowedActions = append(d.AllowedActions, claims.Action(a))
	}
	if r.PrincipalID != "" {
		d.Delegate = r.PrincipalKind + ":" + r.PrincipalName
	}
	if r.MaxTtlSecs > 0 {
		v := r.MaxTtlSecs
		d.MaxTTLSeconds = &v
	}
	return d
}

// delegationByID reads one delegation of the issuer; ok is false when the issuer has none of the ID.
func delegationByID(ctx context.Context, qs *q.Queries, issuer, id string) (Delegation, bool, error) {
	rows, err := qs.CiDelegationByID(ctx, q.CiDelegationByIDParams{Issuer: issuer, ID: id})
	if err != nil || len(rows) == 0 {
		return Delegation{}, false, err
	}
	return toDelegation(q.CiDelegationListRow(rows[0])), true, nil
}

// waitDelegation is the wait for a delegation's row.
var waitDelegation = postgres.ChangeWait(postgres.WaitedForCIDelegation, "The delegation is being changed, or a mapping of it is being saved")

// delegationShareTx reads the delegation of a delegated mapping's save FOR SHARE, in the save's transaction under the
// issuer's lock; a delegation of another issuer, or none, is 404.
func delegationShareTx(ctx context.Context, qs *q.Queries, is Issuer, id string) (Delegation, error) {
	ids, err := postgres.TakeRows(ctx, waitDelegation, func() ([]string, error) {
		return qs.CiDelegationShare(ctx, q.CiDelegationShareParams{ID: id, IssuerID: is.ID})
	})
	if err != nil {
		return Delegation{}, err
	}
	if len(ids) == 0 {
		return Delegation{}, delegationNotFound(is.Name, id)
	}
	d, ok, err := delegationByID(ctx, qs, is.Name, id)
	if err == nil && !ok {
		err = delegationNotFound(is.Name, id)
	}
	return d, err
}

// The bounds of a delegation's lists. A repository ID has at most [claims.MaxIDBytes], as the exchange takes it (Q-CI-22090).
const (
	maxDelegationIDs       = 256
	maxDelegationSelectors = 256
	maxDelegationTenantID  = 256
	// maxDelegationRecord is the most bytes a delegation takes as its audit events carry it: an event holds the record before and after a
	// change, beside a few hundred bytes of its own (Q-CI-22310).
	maxDelegationRecord = (audit.MaxDocument - 4096) / 2
)

// delegationBytes is the length of a delegation's record in its audit events, as written or as the scrubber leaves it, whichever is longer.
func delegationBytes(in DelegationInput) int {
	record := mustJSON(recordOfDelegation(&Delegation{
		Delegate: in.Delegate, AllowedRepositoryIDs: in.AllowedRepositoryIDs, AllowedTenantIDs: in.AllowedTenantIDs,
		AllowedRepositories: in.AllowedRepositories, AllowedActions: in.AllowedActions, MaxTTLSeconds: in.MaxTTLSeconds, Description: in.Description,
	}))
	n := len(record)
	if kept, err := observability.ScrubJSON(record); err == nil {
		n = max(n, len(kept))
	}
	return n
}

// delegationFields are the violations of a delegation input that need no database: the delegate's reference, the lists
// and their length together, the actions, the lifetime and the description.
func (s *MappingService) delegationFields(in DelegationInput) []errs.FieldError {
	var fe []errs.FieldError
	if ref, err := authz.ParseRef(in.Delegate); err != nil || (ref.Kind != principal.KindUser && ref.Kind != principal.KindGroup) {
		fe = append(fe, errs.InvalidValue("/delegate", errs.ReasonPrincipal, "The delegate is a user or a group: user:<name> or group:<name>."))
	}
	if len(in.AllowedRepositoryIDs)+len(in.AllowedTenantIDs) == 0 {
		fe = append(fe, errs.Required("/allowedRepositoryIds", "A delegation names at least one repository or tenant ID of the issuer's CI system."))
	}
	for _, l := range []struct {
		ptr    string
		list   []string
		length func(string) int
		max    int64
		unit   errs.Unit
	}{
		{"/allowedRepositoryIds", in.AllowedRepositoryIDs, func(id string) int { return len(id) }, claims.MaxIDBytes, errs.UnitBytes},
		{"/allowedTenantIds", in.AllowedTenantIDs, utf8.RuneCountInString, maxDelegationTenantID, errs.UnitCharacters},
	} {
		if len(l.list) > maxDelegationIDs {
			fe = append(fe, errs.AtMost(l.ptr, maxDelegationIDs, errs.UnitEntries))
			continue
		}
		for i, id := range l.list {
			at := fmt.Sprintf("%s/%d", l.ptr, i)
			if n := int64(l.length(id)); n < 1 || n > l.max {
				fe = append(fe, errs.Between(at, 1, l.max, l.unit))
			} else if slices.Index(l.list, id) != i {
				fe = append(fe, errs.Duplicate(at, "An ID stands once."))
			}
		}
	}
	switch n := len(in.AllowedRepositories); {
	case n == 0:
		fe = append(fe, errs.Required("/allowedRepositories", "A delegation names the repositories its mappings may grant on."))
	case n > maxDelegationSelectors:
		fe = append(fe, errs.AtMost("/allowedRepositories", maxDelegationSelectors, errs.UnitEntries))
	}
	for i, sel := range in.AllowedRepositories {
		if _, err := qname.ParseSelector(sel, qname.Context{}); err != nil {
			fe = append(fe, field(fmt.Sprintf("/allowedRepositories/%d", i), errs.ReasonPattern, "invalid repository selector: "+err.Error()))
		}
	}
	if len(in.AllowedActions) == 0 {
		fe = append(fe, errs.Required("/allowedActions", "A delegation names the actions its mappings may grant."))
	}
	for i, a := range in.AllowedActions {
		if !a.Valid() {
			fe = append(fe, named(fmt.Sprintf("/allowedActions/%d", i), reason.ActionNotAllowed,
				"The actions are read, annotate, deploy, overwrite and delete; a CI token never holds manage."))
		}
	}
	if in.MaxTTLSeconds != nil {
		limit := int64(s.o.Config.Token.MaxTTL.Seconds())
		floor := max(int64(s.o.Config.Token.MinTTL.Seconds()), 1)
		if *in.MaxTTLSeconds < floor || *in.MaxTTLSeconds > limit {
			fe = append(fe, errs.Between("/maxTtlSeconds", floor, limit, errs.UnitSeconds).Saying(
				fmt.Sprintf("maxTtlSeconds is between ci.token.min_ttl (%d seconds) and ci.token.max_ttl (%d seconds).", floor, limit)))
		}
	}
	if utf8.RuneCountInString(in.Description) > maxDescription {
		fe = append(fe, errs.AtMost("/description", 1024, errs.UnitCharacters))
	}
	if len(fe) == 0 && delegationBytes(in) > maxDelegationRecord {
		fe = append(fe, errs.AtMost("/allowedRepositoryIds", maxDelegationRecord, errs.UnitBytes).Saying("The lists of a delegation are too long together."))
	}
	return fe
}

// delegateOf resolves the delegate's reference to its kind and principal ID in the write's transaction; 422
// with the reason unknown for a user or group that does not exist.
func delegateOf(ctx context.Context, qs *q.Queries, ref string) (kind, id string, err error) {
	r, err := authz.ParseRef(ref)
	if err != nil {
		return "", "", err
	}
	kind = string(r.Kind)
	ids, err := qs.CiDelegationPrincipal(ctx, q.CiDelegationPrincipalParams{Kind: kind, Name: r.Name})
	if err != nil {
		return "", "", err
	}
	if len(ids) == 0 {
		return "", "", mappingViolation([]errs.FieldError{field("/delegate", errs.ReasonUnknown, fmt.Sprintf("The %s %q does not exist.", kind, r.Name))})
	}
	return kind, ids[0], nil
}

func actionsText(as []claims.Action) []string {
	out := make([]string, len(as))
	for i, a := range as {
		out[i] = string(a)
	}
	return out
}

// delegationRecord is the delegation as its audit events carry it: the members of the API.
type delegationRecord struct {
	ID                   string   `json:"id"`
	Issuer               string   `json:"issuer"`
	Delegate             string   `json:"delegate"`
	AllowedRepositoryIDs []string `json:"allowedRepositoryIds"`
	AllowedTenantIDs     []string `json:"allowedTenantIds"`
	AllowedRepositories  []string `json:"allowedRepositories"`
	AllowedActions       []string `json:"allowedActions"`
	MaxTTLSeconds        *int64   `json:"maxTtlSeconds"`
	Description          string   `json:"description"`
	Version              int64    `json:"version"`
}

func recordOfDelegation(d *Delegation) *delegationRecord {
	if d == nil {
		return nil
	}
	return &delegationRecord{
		ID: d.ID, Issuer: d.Issuer, Delegate: d.Delegate, AllowedRepositoryIDs: d.AllowedRepositoryIDs, AllowedTenantIDs: d.AllowedTenantIDs,
		AllowedRepositories: d.AllowedRepositories, AllowedActions: actionsText(d.AllowedActions), MaxTTLSeconds: d.MaxTTLSeconds,
		Description: d.Description, Version: d.Version,
	}
}

// delegationEvent is the event of a change of a delegation: the record before and after.
func delegationEvent(name string, actor audit.Actor, before, after *Delegation, mappings int) audit.Event {
	subj := after
	if subj == nil {
		subj = before
	}
	details := map[string]any{
		"id": subj.ID, "issuer": subj.Issuer, "delegate": subj.Delegate, "version": subj.Version,
		"before": recordOfDelegation(before), "after": recordOfDelegation(after),
	}
	if name == audit.EventCIDelegationDeleted {
		details["mappings"] = mappings
	}
	return audit.Event{
		Type: name, Actor: actor, Outcome: audit.Success,
		Subject: audit.Subject{Kind: "ci_delegation", ID: subj.ID, Name: subj.Issuer + "/" + DelegationTier(subj.ID)}, Details: mustJSON(details),
	}
}

// ListDelegations returns the delegations of an issuer, oldest first.
func (s *MappingService) ListDelegations(ctx context.Context, issuer string) ([]Delegation, error) {
	out := []Delegation{}
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		if _, ok, err := issuerIDByName(ctx, qs, issuer); err != nil || !ok {
			if err == nil {
				err = notFound(issuer)
			}
			return err
		}
		rows, err := qs.CiDelegationList(ctx, issuer)
		for _, r := range rows {
			out = append(out, toDelegation(r))
		}
		return err
	})
	return out, err
}

// GetDelegation returns one delegation of the issuer.
func (s *MappingService) GetDelegation(ctx context.Context, issuer, id string) (Delegation, error) {
	var out Delegation
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		d, ok, err := delegationByID(ctx, qs, issuer, id)
		if err == nil && !ok {
			if _, found, e := issuerIDByName(ctx, qs, issuer); e != nil {
				return e
			} else if !found {
				return notFound(issuer)
			}
			return delegationNotFound(issuer, id)
		}
		out = d
		return err
	})
	return out, err
}

// CreateDelegation creates a delegation of the issuer's mappings.
func (s *MappingService) CreateDelegation(ctx context.Context, caller Actor, issuer string, in DelegationInput) (Delegation, error) {
	if err := mappingViolation(s.delegationFields(in)); err != nil {
		return Delegation{}, err
	}
	var out Delegation
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		lock, err := lockIssuer(ctx, qs, issuer, errs.AnyRevision)
		if err != nil {
			return err
		}
		kind, pid, err := delegateOf(ctx, qs, in.Delegate)
		if err != nil {
			return err
		}
		id, err := qs.CiDelegationInsert(ctx, q.CiDelegationInsertParams{
			ID: newID(), IssuerID: lock.ID, PrincipalKind: kind, PrincipalID: pid,
			AllowedRepositoryIds: orNone(in.AllowedRepositoryIDs), AllowedTenantIds: orNone(in.AllowedTenantIDs),
			AllowedRepositories: in.AllowedRepositories, AllowedActions: actionsText(in.AllowedActions),
			MaxTtlSecs: derefInt(in.MaxTTLSeconds), Description: in.Description, CreatedBy: mappingLabel(caller),
		})
		if err != nil {
			return err
		}
		d, _, err := delegationByID(ctx, qs, issuer, id)
		if err != nil {
			return err
		}
		out = d
		return s.o.Recorder.RecordTx(ctx, tx, delegationEvent(audit.EventCIDelegationCreated, actorOf(caller), nil, &d, 0))
	})
	return out, err
}

// lockDelegation takes the issuer row FOR UPDATE, then the delegation's, and reads the delegation at the version the
// client expects (errs.AnyRevision for none).
func lockDelegation(ctx context.Context, qs *q.Queries, issuer, id string, expected int64) (Issuer, Delegation, error) {
	lock, err := lockIssuer(ctx, qs, issuer, errs.AnyRevision)
	if err != nil {
		return Issuer{}, Delegation{}, err
	}
	is, _, err := loadByID(ctx, qs, lock.ID)
	if err != nil {
		return Issuer{}, Delegation{}, err
	}
	rows, err := postgres.TakeRows(ctx, waitDelegation, func() ([]q.CiDelegationLockRow, error) {
		return qs.CiDelegationLock(ctx, q.CiDelegationLockParams{ID: id, IssuerID: is.ID})
	})
	if err != nil {
		return Issuer{}, Delegation{}, err
	}
	if len(rows) == 0 {
		return Issuer{}, Delegation{}, delegationNotFound(issuer, id)
	}
	if expected != errs.AnyRevision && expected != rows[0].Version {
		return Issuer{}, Delegation{}, errs.Stale("The delegation", rows[0].Version)
	}
	d, _, err := delegationByID(ctx, qs, issuer, id)
	return is, d, err
}

// delegatedMappings reads the mappings of the delegation's tier inside a write.
func delegatedMappings(ctx context.Context, qs *q.Queries, d Delegation) ([]Mapping, error) {
	rows, err := qs.CiMappingListOfTier(ctx, q.CiMappingListOfTierParams{Issuer: d.Issuer, Tier: d.Tier()})
	if err != nil {
		return nil, err
	}
	return readMappings(ctx, qs, listRows(rows))
}

// ReplaceDelegation replaces a delegation under If-Match (R-CI-002's concurrency): the bounds are lists replaced whole, so
// a stale write could restore an ID another administrator removed. A change that does not only widen is refused while a
// mapping of the tier would fall outside the new bounds (Q-CI-96); the delegate may change, its mappings stay.
func (s *MappingService) ReplaceDelegation(ctx context.Context, caller Actor, issuer, id string, expected int64, in DelegationInput) (Delegation, error) {
	if err := mappingViolation(s.delegationFields(in)); err != nil {
		return Delegation{}, err
	}
	var out Delegation
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		is, before, err := lockDelegation(ctx, qs, issuer, id, expected)
		if err != nil {
			return err
		}
		kind, pid, err := delegateOf(ctx, qs, in.Delegate)
		if err != nil {
			return err
		}
		next := before
		next.AllowedRepositoryIDs, next.AllowedTenantIDs = orNone(in.AllowedRepositoryIDs), orNone(in.AllowedTenantIDs)
		next.AllowedRepositories, next.AllowedActions, next.MaxTTLSeconds = in.AllowedRepositories, in.AllowedActions, in.MaxTTLSeconds
		if !claims.BoundsWiden(before.Bounds(), next.Bounds()) {
			if err := mappingsWithin(ctx, qs, is, next); err != nil {
				return err
			}
		}
		if err := qs.CiDelegationUpdate(ctx, q.CiDelegationUpdateParams{
			ID: id, PrincipalKind: kind, PrincipalID: pid, AllowedRepositoryIds: next.AllowedRepositoryIDs,
			AllowedTenantIds: next.AllowedTenantIDs, AllowedRepositories: next.AllowedRepositories,
			AllowedActions: actionsText(next.AllowedActions), MaxTtlSecs: derefInt(next.MaxTTLSeconds), Description: in.Description,
		}); err != nil {
			return err
		}
		after, _, err := delegationByID(ctx, qs, issuer, id)
		if err != nil {
			return err
		}
		out = after
		return s.o.Recorder.RecordTx(ctx, tx, delegationEvent(audit.EventCIDelegationUpdated, actorOf(caller), &before, &after, 0))
	})
	return out, err
}

// mappingsWithin is the 409 mappings_outside_delegation of a delegation change that would leave a mapping of its tier
// outside the new bounds; the problem names every such mapping by its principal name.
func mappingsWithin(ctx context.Context, qs *q.Queries, is Issuer, next Delegation) error {
	ms, err := delegatedMappings(ctx, qs, next)
	if err != nil {
		return err
	}
	names := []string{}
	for _, m := range ms {
		if len(claims.CheckDelegated(is.Profile().Roles, next.Bounds(), m.Match, m.Grants, m.MaxTTLSeconds)) > 0 {
			names = append(names, m.PrincipalName())
		}
	}
	if len(names) == 0 {
		return nil
	}
	return errs.E(errs.Conflict, errs.CodeMappingsOutsideDelegation,
		fmt.Sprintf("The change would leave %d mappings of the delegation outside its bounds; change or delete them first.", len(names)),
		errs.WithExtension("mappings", names))
}

// DeleteDelegation deletes the delegation's mappings, each with ci.mapping.deleted and the end of its tokens' share, then
// the delegation (R-CI-023), in one transaction.
func (s *MappingService) DeleteDelegation(ctx context.Context, caller Actor, issuer, id string, expected int64) error {
	actor := actorOf(caller)
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		is, d, err := lockDelegation(ctx, qs, issuer, id, expected)
		if err != nil {
			return err
		}
		ms, err := delegatedMappings(ctx, qs, d)
		if err != nil {
			return err
		}
		for _, m := range ms {
			if err := s.revokeTokens(ctx, tx, qs, caller, m); err != nil {
				return err
			}
			if err := s.remove(ctx, tx, qs, actor, m); err != nil {
				return err
			}
			if err := s.o.Recorder.RecordTx(ctx, tx, mappingEvent(audit.EventCIMappingDeleted, actor, &m, nil, true)); err != nil {
				return err
			}
		}
		if len(ms) > 0 {
			if err := s.bump(ctx, tx, qs, is.ID); err != nil {
				return err
			}
		}
		if err := qs.CiDelegationDelete(ctx, id); err != nil {
			return err
		}
		return s.o.Recorder.RecordTx(ctx, tx, delegationEvent(audit.EventCIDelegationDeleted, actor, &d, nil, len(ms)))
	})
}

// delegatePrincipals is the set a delegate acts with: its user and its groups, for a credential that may act as a
// delegate (a UI session or a token with admin: true, as for every delegated administration, Q-AUTHZ-215).
func delegatePrincipals(sub Actor) []string {
	if !authz.MayDelegate(sub) {
		return nil
	}
	var ids []string
	if sub.ID != "" {
		ids = append(ids, sub.ID)
	}
	for _, g := range sub.Groups {
		if g.ID != "" {
			ids = append(ids, g.ID)
		}
	}
	return ids
}

// DelegationsOf lists the delegations whose delegate is in the subject's set.
func (s *MappingService) DelegationsOf(ctx context.Context, sub Actor) ([]DelegationRef, error) {
	out := []DelegationRef{}
	ids := delegatePrincipals(sub)
	if len(ids) == 0 {
		return out, nil
	}
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).CiDelegationsOfPrincipals(ctx, ids)
		for _, r := range rows {
			out = append(out, DelegationRef{Issuer: r.Issuer, ID: r.ID})
		}
		return err
	})
	return out, err
}

// ListDelegated returns the mappings of the delegation's tier in priority order.
func (s *MappingService) ListDelegated(ctx context.Context, issuer, id string) ([]Mapping, error) {
	var out []Mapping
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		d, ok, err := delegationByID(ctx, qs, issuer, id)
		if err != nil {
			return err
		}
		if !ok {
			return delegationNotFound(issuer, id)
		}
		if out, err = delegatedMappings(ctx, qs, d); err != nil {
			return err
		}
		return fillUnconfirmed(ctx, qs, out)
	})
	return out, err
}

// GetDelegated returns one mapping of the delegation's tier.
func (s *MappingService) GetDelegated(ctx context.Context, issuer, id, name string) (Mapping, error) {
	return s.get(ctx, issuer, DelegationTier(id), name)
}

// CreateDelegated creates a mapping of the delegation's tier within its bounds.
func (s *MappingService) CreateDelegated(ctx context.Context, caller Actor, issuer, id string, in MappingInput) (MappingResult, error) {
	return s.create(ctx, caller, issuer, delegationTier(id), in)
}

// CreateDelegatedTx is [MappingService.CreateDelegated] in the caller's transaction.
func (s *MappingService) CreateDelegatedTx(ctx context.Context, tx meta.Tx, caller Actor, issuer, id string, in MappingInput) (MappingResult, error) {
	return s.createIn(ctx, tx, caller, issuer, delegationTier(id), in)
}

// ReplaceDelegated replaces a mapping of the delegation's tier under If-Match, within its bounds.
func (s *MappingService) ReplaceDelegated(ctx context.Context, caller Actor, issuer, id, name string, expected int64, in MappingInput) (MappingResult, error) {
	return s.replace(ctx, caller, issuer, name, DelegationTier(id), nil, false, expected, in)
}

// DeleteDelegated deletes a mapping of the delegation's tier, revokes its tokens and deletes its principal.
func (s *MappingService) DeleteDelegated(ctx context.Context, caller Actor, issuer, id, name string, expected int64) error {
	return s.deleteOf(ctx, caller, issuer, DelegationTier(id), name, nil, false, expected)
}

// EvaluateDelegated is the dry run over the delegation's tier only: a delegate sees the trace of no other tier.
func (s *MappingService) EvaluateDelegated(ctx context.Context, issuer, id string, req EvaluateRequest) (EvaluateResult, error) {
	if _, err := s.GetDelegation(ctx, issuer, id); err != nil {
		return EvaluateResult{}, err
	}
	return s.evaluate(ctx, issuer, "", DelegationTier(id), req)
}
