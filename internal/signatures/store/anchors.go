package store

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// AnchorRemovedEntry is the journal entry of signature.anchor.removed (Q-SIG-42): the anchor of the id, scope and key goes again. The
// project's key is the one of the time of the change, for the line of a replay ([anchorSubject]).
type AnchorRemovedEntry struct {
	ID           int64    `json:"id"`
	Scope        string   `json:"scope"`
	Key          string   `json:"key"`
	ProjectID    string   `json:"projectId,omitempty"`
	ProjectKey   string   `json:"projectKey,omitempty"`
	Fingerprints []string `json:"fingerprints"`
}

// AnchorState is an anchor's switch and its material, the two members a restore must not widen.
type AnchorState struct {
	Enabled  bool            `json:"enabled"`
	Material json.RawMessage `json:"material"`
}

// AnchorUpdatedEntry is the journal entry of signature.anchor.updated: the state after a change that did more than add ([onlyAdds],
// Q-SIG-8420). The project's key is the one of the time of the change, as in [AnchorRemovedEntry].
type AnchorUpdatedEntry struct {
	ID         int64       `json:"id"`
	Scope      string      `json:"scope"`
	Key        string      `json:"key"`
	ProjectID  string      `json:"projectId,omitempty"`
	ProjectKey string      `json:"projectKey,omitempty"`
	Kind       string      `json:"kind"`
	After      AnchorState `json:"after"`
}

// Anchors lists anchors (R-SIG-034): of every scope of the installation but project (q.Scope ""), of one scope, of every project
// (ScopeProject), or of one project (q.ProjectID), in scope order and then by title.
func (s *Store) Anchors(ctx context.Context, aq signatures.AnchorQuery) ([]signatures.AnchorRecord, error) {
	var out []signatures.AnchorRecord
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		var err error
		out, err = s.anchorRecords(ctx, qs, 0, aq.Scope, aq.ProjectID)
		return err
	})
	return out, err
}

// Anchor answers one anchor, NotFound when there is none.
func (s *Store) Anchor(ctx context.Context, id int64) (signatures.AnchorRecord, error) {
	var out signatures.AnchorRecord
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		var err error
		out, err = s.anchorRecord(ctx, qs, id)
		return err
	})
	return out, err
}

func (s *Store) anchorRecord(ctx context.Context, qs *q.Queries, id int64) (signatures.AnchorRecord, error) {
	recs, err := s.anchorRecords(ctx, qs, id, "", "")
	if err != nil {
		return signatures.AnchorRecord{}, err
	}
	if len(recs) == 0 {
		return signatures.AnchorRecord{}, errs.E(errs.NotFound, errs.CodeNotFound, "No trust anchor has this ID.")
	}
	return recs[0], nil
}

func (s *Store) anchorRecords(ctx context.Context, qs *q.Queries, id int64, scope, project string) ([]signatures.AnchorRecord, error) {
	st, err := qs.SignatureEpoch(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := qs.SignatureAnchors(ctx, q.SignatureAnchorsParams{ID: id, Scope: scope, ProjectID: project})
	if err != nil {
		return nil, err
	}
	out := make([]signatures.AnchorRecord, 0, len(rows))
	for _, r := range rows {
		rec := signatures.AnchorRecord{
			ID: r.ID, Scope: r.Scope, ProjectKey: r.ProjectKey, Key: r.Key, Title: r.Title, Kind: r.Kind,
			Material: r.Material, Enabled: r.Enabled, Note: r.Note, Version: r.Version,
			CreatedAt: timeOf(r.CreatedAt.Valid, r.CreatedAt.Time), UpdatedAt: timeOf(r.UpdatedAt.Valid, r.UpdatedAt.Time),
			SuspendedAt: timeOf(r.SuspendedAt.Valid, r.SuspendedAt.Time), CreatedBy: r.CreatedByName, Fingerprints: fingerprintsOf(r.Kind, storedMaterial(r.Material)), Signatures: r.Signatures,
			Applied: r.Enabled && (r.Scope != anchors.ScopeProject || st.ProjectAnchors),
		}
		rec.ProjectID = r.ProjectID
		out = append(out, rec)
	}
	// In scope order, and within a scope by the title in any case (ha-and-helm.md Q-HA-511), then by id as the statement read them.
	slices.SortStableFunc(out, func(a, b signatures.AnchorRecord) int {
		return cmp.Or(cmp.Compare(anchorScopeRank(a.Scope), anchorScopeRank(b.Scope)),
			strings.Compare(textfold.Fold(a.Title), textfold.Fold(b.Title)))
	})
	return out, nil
}

// anchorScopeRank is the order of the scopes in a list of anchors: shipped, configuration, installation, then project.
func anchorScopeRank(scope string) int {
	switch scope {
	case "shipped":
		return 0
	case "configuration":
		return 1
	case "installation":
		return 2
	}
	return 3
}

// CreateAnchor validates and stores an anchor of scope installation or project (R-SIG-015, R-SIG-019): a refused member is Invalid
// (validation_failed) with the member's pointer and a field code of R-API-009 or secret_material; a taken key Conflict (anchor_exists); a
// project's anchor beyond maxProjectAnchors Conflict (anchor_limit_reached); a project anchor while the switch is off Forbidden
// (project_anchors_disabled). It records signature.anchor.created and, for an anchor that is on, raises the anchor epoch and wakes the
// trust job: one that is off counts nowhere.
func (s *Store) CreateAnchor(ctx context.Context, actor audit.Actor, in signatures.AnchorInput) (signatures.AnchorRecord, error) {
	var fe fieldErrors
	project := in.ProjectID
	switch {
	case in.Scope == anchors.ScopeInstallation && project != "":
		fe.add(errs.InvalidValue("/scope", errs.ReasonNotForKind, "An anchor of the installation names no project."))
	case in.Scope == anchors.ScopeProject && !uuidText.MatchString(project):
		fe.add(errs.InvalidValue("/scope", errs.ReasonNeedsOther, "A project anchor names its project."))
	case in.Scope != anchors.ScopeInstallation && in.Scope != anchors.ScopeProject:
		fe.add(errs.NotOneOf("/scope", anchors.ScopeInstallation, anchors.ScopeProject).Saying("Only anchors of the installation and of a project are created through the API."))
	}
	checkAnchorTexts(&fe, &in.Key, &in.Title, &in.Note)
	if !anchors.KindValid(in.Kind) {
		fe.add(errs.NotOneOf("/kind", anchors.KindCA, anchors.KindOpenPGP, anchors.KindPublicKey, anchors.KindSigstore))
	}
	var material json.RawMessage
	if len(fe) == 0 {
		m, bad := decodeMaterial(in.Material)
		if bad != nil {
			fe = append(fe, *bad)
		} else if s.validateMaterial(&fe, in.Kind, m) != nil {
			var err error
			if material, err = savedMaterial(&fe, in.Key, in.Kind, m); err != nil {
				return signatures.AnchorRecord{}, err
			}
		}
	}
	if err := fe.err(); err != nil {
		return signatures.AnchorRecord{}, err
	}
	enabled := in.Enabled == nil || *in.Enabled
	var out signatures.AnchorRecord
	err := s.in(ctx, func(qs *q.Queries, tx meta.Tx) error {
		if in.Scope == anchors.ScopeProject {
			if err := projectAnchorsOn(ctx, qs); err != nil {
				return err
			}
		}
		if err := asField(agreesWithPublicRoot(ctx, qs, in.Kind, material)); err != nil {
			return err
		}
		ids, err := qs.SignatureAnchorInsert(ctx, q.SignatureAnchorInsertParams{
			Scope: in.Scope, ProjectID: project, Key: in.Key, Title: in.Title, Kind: in.Kind, Material: material, Enabled: enabled,
			Note: in.Note, Actor: principalOf(actor),
		})
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return errs.E(errs.Conflict, errs.CodeAnchorExists, "An anchor with this key exists in the scope.")
		}
		if in.Scope == anchors.ScopeProject {
			if err := projectAnchorsFit(ctx, qs, project); err != nil {
				return err
			}
		}
		if out, err = s.anchorRecord(ctx, qs, ids[0]); err != nil {
			return err
		}
		if err := s.o.Audit.RecordTx(ctx, tx, createdEvent(actor, out)); err != nil || !enabled {
			return err
		}
		if _, err = s.changed(ctx, qs, tx); err != nil || !addsPublicKey(in.Kind, false, enabled, nil, material) {
			return err
		}
		return s.recheckRefuted(ctx, qs, tx, in.Scope, project)
	})
	if err != nil {
		return signatures.AnchorRecord{}, err
	}
	return out, nil
}

func createdEvent(actor audit.Actor, a signatures.AnchorRecord) audit.Event {
	det := map[string]any{
		"id": a.ID, "scope": a.Scope, "kind": a.Kind, "title": a.Title, "fingerprints": a.Fingerprints,
		"narrows": addsAuthority(anchorRow{}, anchorRow{Kind: a.Kind, Enabled: a.Enabled, Material: a.Material}),
	}
	if a.ProjectKey != "" {
		det["project"] = a.ProjectKey
	}
	return audit.Event{
		Type: audit.EventSignatureAnchorCreated, Actor: actor, Outcome: audit.Success, Project: a.ProjectKey,
		Subject: audit.Subject{Kind: "signature_anchor", ID: idText(a.ID), Name: a.Key}, Details: details(det),
	}
}

// projectAnchorsOn answers Forbidden (project_anchors_disabled) while the switch is off (R-SIG-019); it locks the settings row, so a
// switch turned off meanwhile waits for the write.
func projectAnchorsOn(ctx context.Context, qs *q.Queries) error {
	st, err := lockSettings(ctx, qs)
	if err != nil {
		return err
	}
	if !st.ProjectAnchors {
		return errs.E(errs.Forbidden, errs.CodeProjectAnchorsDisabled,
			"An administrator has not allowed project owners to add trust anchors for their project.")
	}
	return nil
}

// projectAnchorsFit answers Conflict (anchor_limit_reached) when the project holds more than maxProjectAnchors with the one just stored
// (R-SIG-019, Q-SIG-28260). The settings row projectAnchorsOn locked makes two concurrent writes count one after the other.
func projectAnchorsFit(ctx context.Context, qs *q.Queries, project string) error {
	n, err := qs.SignatureProjectAnchorCount(ctx, project)
	if err != nil {
		return err
	}
	if n > maxProjectAnchors {
		return errs.E(errs.Conflict, errs.CodeAnchorLimitReached,
			fmt.Sprintf("The project holds %d trust anchors, the most a project holds; remove one first.", maxProjectAnchors))
	}
	return nil
}

// UpdateAnchor changes an anchor under its version (0: no check) (R-SIG-016, R-SIG-034): a shipped anchor takes only Enabled, an anchor
// of the Helm values nothing (Conflict anchor_managed); a project anchor while the switch is off is Forbidden. It records
// signature.anchor.updated, journaled unless the change only adds ([onlyAdds], R-SIG-039), and raises the anchor epoch and wakes the trust
// job when the switch or the material changed: no judgement reads a title or a note. Where it may bring a key that made a signature a named
// key refuted, that signature is checked again (recheckRefuted).
func (s *Store) UpdateAnchor(ctx context.Context, actor audit.Actor, id int64, p signatures.AnchorPatch, version int64) (signatures.AnchorRecord, error) {
	var out signatures.AnchorRecord
	err := s.in(ctx, func(qs *q.Queries, tx meta.Tx) error {
		cur, err := lockAnchor(ctx, qs, id)
		if err != nil {
			return err
		}
		if version != 0 && version != cur.Version {
			return errs.Stale("The trust anchor", cur.Version)
		}
		if err := patchAllowed(ctx, qs, cur, p); err != nil {
			return err
		}
		next, err := s.patched(cur, p)
		if err != nil {
			return err
		}
		if p.Material != nil {
			if err := asField(agreesWithPublicRoot(ctx, qs, cur.Kind, next.Material)); err != nil {
				return err
			}
		}
		if next.Title == cur.Title && next.Note == cur.Note && next.Enabled == cur.Enabled && string(next.Material) == string(cur.Material) {
			out, err = s.anchorRecord(ctx, qs, id)
			return err
		}
		if _, err := qs.SignatureAnchorUpdate(ctx, q.SignatureAnchorUpdateParams{
			ID: id, Title: next.Title, Kind: cur.Kind, Material: next.Material, Enabled: next.Enabled, Note: next.Note, Decided: true,
		}); err != nil {
			return err
		}
		if out, err = s.anchorRecord(ctx, qs, id); err != nil {
			return err
		}
		next.SuspendedAt = out.SuspendedAt
		if err := s.o.Audit.RecordTx(ctx, tx, updatedEvent(actor, cur, next, out.ProjectKey)); err != nil {
			return err
		}
		if next.Enabled == cur.Enabled && string(next.Material) == string(cur.Material) {
			return nil
		}
		epoch, err := s.changed(ctx, qs, tx)
		if err != nil {
			return err
		}
		if err := markNarrowed(ctx, qs, cur.ID, epoch, cur.Enabled, next.Enabled, cur.Material, next.Material); err != nil {
			return err
		}
		switch {
		case cur.Scope != anchors.ScopeProject && narrowsForGate(cur.Enabled, next.Enabled, cur.Material, next.Material):
			return s.recheckInvalid(ctx, qs, tx)
		case addsPublicKey(cur.Kind, cur.Enabled, next.Enabled, cur.Material, next.Material):
			return s.recheckRefuted(ctx, qs, tx, cur.Scope, cur.ProjectID)
		}
		return nil
	})
	if err != nil {
		return signatures.AnchorRecord{}, err
	}
	return out, nil
}

// markNarrowed records on an anchor the epoch of a write that narrowed it for the gate of stage 3 (R-SIG-066): it was switched off, or
// its material changed in any way. A change of the material counts whole, as a removal, because the gate cannot tell without
// cryptography which signers the new material still knows (fail closed until the trust job computed the rows again).
func markNarrowed(ctx context.Context, qs *q.Queries, id, epoch int64, wasOn, isOn bool, before, after json.RawMessage) error {
	if !narrowsForGate(wasOn, isOn, before, after) {
		return nil
	}
	return qs.SignatureAnchorNarrowed(ctx, q.SignatureAnchorNarrowedParams{ID: id, Epoch: epoch})
}

// narrowsForGate reports whether a write narrows an anchor for the gate: it was on, and it is switched off or its material changed.
func narrowsForGate(wasOn, isOn bool, before, after json.RawMessage) bool {
	return wasOn && (!isOn || string(before) != string(after))
}

// addsPublicKey reports whether a write may give an anchor's scope a public key it did not hold: the anchor is of the kind public-key and
// on, and was off or held another material.
func addsPublicKey(kind string, wasOn, isOn bool, before, after json.RawMessage) bool {
	return kind == anchors.KindPublicKey && isOn && (!wasOn || string(before) != string(after))
}

// invalidRechecker is the statement recheckInvalid runs; *q.Queries implements it.
type invalidRechecker interface {
	SignatureRecheckInvalid(ctx context.Context) (int64, error)
}

// recheckInvalid makes due again the invalid verdicts an anchor's material of the installation may have decided, in the transaction of a
// write that took such material away (R-SIG-016), and wakes the job signature-verify in it when it made any due: only that job takes a
// due row, and without the wake the verdict waited for the task's next scheduled run. A project's anchor makes nothing invalid, so taking
// its material away needs none; a key a write adds is recheckRefuted's.
func (s *Store) recheckInvalid(ctx context.Context, qs invalidRechecker, tx meta.Tx) error {
	n, err := qs.SignatureRecheckInvalid(ctx)
	if err != nil || n == 0 || s.o.Wake == nil {
		return err
	}
	return s.o.Wake(ctx, tx)
}

// refutedRechecker are the statements recheckRefuted runs; *q.Queries implements them.
type refutedRechecker interface {
	invalidRechecker
	SignatureRecheckMismatch(ctx context.Context, arg q.SignatureRecheckMismatchParams) (int64, error)
}

// recheckRefuted makes due again, in the transaction of a write that gave a scope a public key, the signatures a named key refuted that
// this key may have made, and wakes the job signature-verify when it made any due (R-SIG-016, Q-SIG-95520): a key of the installation is
// asked about every one (recheckInvalid), a project's about those of the Sigstore family its project reaches. An empty project names every
// project that holds a public-key anchor.
func (s *Store) recheckRefuted(ctx context.Context, qs refutedRechecker, tx meta.Tx, scope, project string) error {
	if scope != anchors.ScopeProject {
		return s.recheckInvalid(ctx, qs, tx)
	}
	n, err := qs.SignatureRecheckMismatch(ctx, q.SignatureRecheckMismatchParams{Project: project, UpstreamKey: wellknown.ProjectKey})
	if err != nil || n == 0 || s.o.Wake == nil {
		return err
	}
	return s.o.Wake(ctx, tx)
}

// RecheckAddedMembers makes due again, in tx, the signatures a named key refuted that project starts to reach because its virtual
// repository now lists members, repositories of the project upstream it did not list before, and that a public key of the project's anchors
// may have made (R-SIG-016, Q-SIG-95520), and wakes the job signature-verify in it when it made any due. The run that computes the
// project's rows of what it reaches now is queued in tx too (R-SIG-012); while project anchors are off, neither happens. The caller has
// written the members and takes no further lock: a check's write holds its package rows before the signature's. It answers how many it made
// due.
func (s *Store) RecheckAddedMembers(ctx context.Context, tx meta.Tx, project string, virtualID int64, members []int64) (int64, error) {
	qs, err := queries(tx)
	if err != nil {
		return 0, err
	}
	var on bool
	if err := postgres.RepositoryWait("The trust anchors or the public Sigstore root are being changed").Take(ctx, func() (err error) {
		on, err = qs.SignatureHoldProjectAnchors(ctx)
		return err
	}); err != nil || !on {
		return 0, err
	}
	n, err := qs.SignatureRecheckMismatchMembers(ctx, q.SignatureRecheckMismatchMembersParams{
		Project: project, UpstreamKey: wellknown.ProjectKey, VirtualID: virtualID, MemberIds: members,
	})
	if err != nil {
		return 0, fmt.Errorf("make the signatures of a virtual repository's new members due: %w", err)
	}
	if err := s.wakeFor(ctx, tx, n); err != nil || s.o.WakeTrustReach == nil {
		return n, err
	}
	return n, s.o.WakeTrustReach(ctx, tx, project, false)
}

// RecheckReached makes due again, in a transaction of its own, the signatures a named key refuted that project reaches and that a public key
// of its anchors may have made, and wakes the job signature-verify in it when it made any due (R-SIG-016): what a repository moved into the
// project brings. The settings row is held first, as a save of members holds it, so a new anchor is ordered with it.
func (s *Store) RecheckReached(ctx context.Context, project string) error {
	return s.in(ctx, func(qs *q.Queries, tx meta.Tx) error {
		on, err := qs.SignatureHoldProjectAnchors(ctx)
		if err != nil || !on {
			return err
		}
		return s.recheckRefuted(ctx, qs, tx, anchors.ScopeProject, project)
	})
}

// anchorRow is an anchor as a change reads it.
type anchorRow struct {
	ID        int64
	Scope     string
	ProjectID string
	Key       string
	Title     string
	Kind      string
	Material  json.RawMessage
	Enabled   bool
	Note      string
	Version   int64
	// SuspendedAt is the mark a restore left on it, zero without one (R-SIG-041).
	SuspendedAt time.Time
}

func lockAnchor(ctx context.Context, qs *q.Queries, id int64) (anchorRow, error) {
	rows, err := postgres.TakeRows(ctx, postgres.ChangeWait(postgres.WaitedForTrustAnchor, "The trust anchor is being changed"), func() ([]q.SignatureAnchorLockRow, error) {
		return qs.SignatureAnchorLock(ctx, id)
	})
	if err != nil {
		return anchorRow{}, err
	}
	if len(rows) == 0 {
		return anchorRow{}, errs.E(errs.NotFound, errs.CodeNotFound, "No trust anchor has this ID.")
	}
	r := rows[0]
	return anchorRow{
		ID: r.ID, Scope: r.Scope, ProjectID: r.ProjectID, Key: r.Key, Title: r.Title, Kind: r.Kind, Material: r.Material,
		Enabled: r.Enabled, Note: r.Note, Version: r.Version, SuspendedAt: timeOf(r.SuspendedAt.Valid, r.SuspendedAt.Time),
	}, nil
}

// patchAllowed refuses what the anchor's scope does not let the API change (R-SIG-016, R-SIG-019).
func patchAllowed(ctx context.Context, qs *q.Queries, cur anchorRow, p signatures.AnchorPatch) error {
	managed := errs.E(errs.Conflict, errs.CodeAnchorManaged,
		"The anchor is shipped with Quader or declared in the Helm configuration: only a shipped anchor's switch can be changed.")
	other := p.Title != nil || p.Note != nil || p.Material != nil
	switch cur.Scope {
	case anchors.ScopeConfiguration:
		if other || p.Enabled != nil {
			return managed
		}
	case anchors.ScopeShipped:
		if other {
			return managed
		}
	case anchors.ScopeProject:
		return projectAnchorsOn(ctx, qs)
	}
	return nil
}

// patched is the anchor after the patch, its members validated.
func (s *Store) patched(cur anchorRow, p signatures.AnchorPatch) (anchorRow, error) {
	next := cur
	var fe fieldErrors
	checkAnchorTexts(&fe, nil, p.Title, p.Note)
	if p.Title != nil {
		next.Title = *p.Title
	}
	if p.Note != nil {
		next.Note = *p.Note
	}
	if p.Enabled != nil {
		next.Enabled = *p.Enabled
	}
	if p.Material != nil {
		m, bad := decodeMaterial(p.Material)
		if bad != nil {
			fe = append(fe, *bad)
		} else if s.validateMaterial(&fe, cur.Kind, m) != nil {
			b, err := savedMaterial(&fe, cur.Key, cur.Kind, m)
			if err != nil {
				return anchorRow{}, err
			}
			next.Material = b
		}
	}
	if err := fe.err(); err != nil {
		return anchorRow{}, err
	}
	return next, nil
}

// maxEventKeyIDs is the most key IDs a state of the event signature.anchor.updated shows.
const maxEventKeyIDs = 256

// eventState is an anchor before or after a change as the event shows it: its texts, its switch, the fingerprints and what its material
// restricts, each where it is set; KeyIDs are an OpenPGP anchor's, its subkeys' among them.
type eventState struct {
	Title        string                `json:"title"`
	Enabled      bool                  `json:"enabled"`
	Note         string                `json:"note"`
	Fingerprints []anchors.Fingerprint `json:"fingerprints"`
	// SuspendedAt is the mark a restore left: the row does not hold it after the change that ends it (Q-SIG-66850).
	SuspendedAt     time.Time         `json:"suspendedAt,omitzero"`
	Use             string            `json:"use,omitempty"`
	Subject         map[string]string `json:"subject,omitempty"`
	SubjectAltNames []string          `json:"subjectAltNames,omitempty"`
	KeyIDs          []string          `json:"keyIds,omitempty"`
}

// eventStateOf is the state of a; one whose material does not read shows no restriction and no key ID.
func eventStateOf(a anchorRow) eventState {
	out := eventState{Title: a.Title, Enabled: a.Enabled, Note: a.Note, SuspendedAt: a.SuspendedAt.UTC()}
	c := readAnchor(a.Kind, a.Material)
	if c == nil {
		out.Fingerprints = fingerprintsOf(a.Kind, storedMaterial(a.Material))
		return out
	}
	out.Fingerprints = c.parsed.Describes
	if ca := c.material.CA; ca != nil {
		out.Use, out.Subject, out.SubjectAltNames = ca.Use, ca.Subject, ca.SubjectAltNames
	}
	for _, cert := range c.parsed.OpenPGP {
		out.KeyIDs = append(out.KeyIDs, cert.KeyIDs...)
	}
	return out
}

// boundKeyIDs leaves the key IDs out of both states where one has more than maxEventKeyIDs: a part of them, or one side alone, would read as
// a difference.
func boundKeyIDs(before, after *eventState) {
	if max(len(before.KeyIDs), len(after.KeyIDs)) > maxEventKeyIDs {
		before.KeyIDs, after.KeyIDs = nil, nil
	}
}

// updatedEvent is the event of a change of an anchor. One comparison, [onlyAdds], decides whether the change is journaled and, of an anchor
// that was on, whether it narrows, which the Bastion's feed reads. A change that brings a timestamping authority into force narrows too.
func updatedEvent(actor audit.Actor, cur, next anchorRow, projectKey string) audit.Event {
	before, after := eventStateOf(cur), eventStateOf(next)
	boundKeyIDs(&before, &after)
	journaled := AnchorState{Enabled: next.Enabled, Material: next.Material}
	adds := onlyAdds(cur.Kind, AnchorState{Enabled: cur.Enabled, Material: cur.Material}, journaled)
	ev := audit.Event{
		Type: audit.EventSignatureAnchorUpdated, Actor: actor, Outcome: audit.Success, Project: projectKey,
		Subject: audit.Subject{Kind: "signature_anchor", ID: idText(cur.ID), Name: cur.Key},
		Details: details(map[string]any{"id": cur.ID, "before": before, "after": after, "narrows": cur.Enabled && !adds || addsAuthority(cur, next)}),
	}
	if !adds {
		ev.Journal = details(AnchorUpdatedEntry{
			ID: cur.ID, Scope: cur.Scope, Key: cur.Key, ProjectID: cur.ProjectID, ProjectKey: projectKey, Kind: cur.Kind, After: journaled,
		})
	}
	return ev
}

// DeleteAnchor removes an anchor of scope installation or project (R-SIG-016; Conflict anchor_managed for the others). An
// administrator removes a project anchor whatever the switch says; the caller decides who may. It records signature.anchor.removed
// with its journal entry, raises the anchor epoch and wakes the trust job.
func (s *Store) DeleteAnchor(ctx context.Context, actor audit.Actor, id int64) error {
	return s.in(ctx, func(qs *q.Queries, tx meta.Tx) error {
		cur, err := lockAnchor(ctx, qs, id)
		if err != nil {
			return err
		}
		if cur.Scope == anchors.ScopeShipped || cur.Scope == anchors.ScopeConfiguration {
			return errs.E(errs.Conflict, errs.CodeAnchorManaged,
				"The anchor is shipped with Quader or declared in the Helm configuration and cannot be removed through the API.")
		}
		rec, err := s.anchorRecord(ctx, qs, id)
		if err != nil {
			return err
		}
		if _, err := qs.SignatureAnchorDelete(ctx, id); err != nil {
			return err
		}
		if err := s.o.Audit.RecordTx(ctx, tx, removedEvent(actor, cur, rec.ProjectKey)); err != nil {
			return err
		}
		if _, err = s.changed(ctx, qs, tx); err != nil || cur.Scope == anchors.ScopeProject {
			return err
		}
		return s.recheckInvalid(ctx, qs, tx)
	})
}

func removedEvent(actor audit.Actor, cur anchorRow, projectKey string) audit.Event {
	fps := fingerprintsOf(cur.Kind, storedMaterial(cur.Material))
	det := map[string]any{"id": cur.ID, "scope": cur.Scope, "fingerprints": fps}
	if projectKey != "" {
		det["project"] = projectKey
	}
	return audit.Event{
		Type: audit.EventSignatureAnchorRemoved, Actor: actor, Outcome: audit.Success, Project: projectKey,
		Subject: audit.Subject{Kind: "signature_anchor", ID: idText(cur.ID), Name: cur.Key},
		Details: details(det),
		Journal: details(AnchorRemovedEntry{
			ID: cur.ID, Scope: cur.Scope, Key: cur.Key, ProjectID: cur.ProjectID, ProjectKey: projectKey,
			Fingerprints: slices.Clip(fingerprintValues(fps)),
		}),
	}
}
