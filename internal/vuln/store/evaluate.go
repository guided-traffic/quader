package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
)

// The data access of the evaluation (work package B, queries/vuln_evaluate.sql): the affected entries of names, the stored
// versions, the findings and their events, the claimed-name matches, the request of a full evaluation and the queue of changed
// advisories. Every method runs on the transaction it was made for.

// Eval is the evaluation's view of one transaction.
type Eval struct {
	qs *q.Queries
	tx q.Tx
}

// EvalOf returns the evaluation's access to a transaction of the PostgreSQL store.
func EvalOf(tx meta.Tx) (*Eval, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errors.New("vuln store: the transaction does not come from the PostgreSQL store")
	}
	return &Eval{qs: q.New(ptx), tx: ptx}, nil
}

// Pipeline runs the reads of several steps in one round trip (Q-VULN-82): each step calls the methods of the Eval it is given
// and keeps their results. The rules of [q.Pipeline] hold: a step is a pure function of its arguments, issues the same
// statements whatever the answers, and none of its statements depends on the result of another step of the same pipeline.
func (e *Eval) Pipeline(ctx context.Context, steps ...func(*Eval) error) error {
	if e.tx == nil {
		return errors.New("vuln store: a pipeline cannot start inside a step of a pipeline")
	}
	qsteps := make([]func(*q.Queries) error, len(steps))
	for i, step := range steps {
		qsteps[i] = func(qs *q.Queries) error { return step(&Eval{qs: qs}) }
	}
	return q.Pipeline(ctx, e.tx, qsteps...)
}

// NewFindingID returns the id of a new finding, a UUIDv7 (RFC 9562) greater than every id this process made before, also within one
// millisecond (R-VULN-020): the list orders findings that tie by their ids, and an evaluation makes its findings in a fixed order, so
// the same data evaluated in one run lists alike on every installation. With random bits after the millisecond the findings of one
// millisecond stood in a random order.
func NewFindingID() string {
	return uuid.Must(uuid.NewV7()).String()
}

// NoScore is the CVSS score of an advisory without one, in the rows of this file.
const NoScore = -1.0

// AffectedRow is one affected entry of one record of an ecosystem, with what the evaluation needs of the advisory.
type AffectedRow struct {
	// Name is the entry's package name; RecordID the record as published, CanonicalID the identifier findings carry.
	Name, RecordID, CanonicalID string
	// Modified is the record's `modified` (the canonical record's when it is stored), in microseconds since the epoch.
	ModifiedUs int64
	Withdrawn  bool
	Kind       advisory.Kind
	Severity   advisory.Severity
	// CVSS is the score, NoScore when there is none.
	CVSS           float64
	KnownExploited bool
	// Entry is the entry as the matcher takes it.
	Entry advisory.Affected
	// RangesInvalid is true when the stored ranges do not decode; the evaluation counts the entry as one unevaluable range.
	RangesInvalid bool
}

// AffectedForNames returns the affected entries that name any of the names, withdrawn records included.
func (e *Eval) AffectedForNames(ctx context.Context, ecosystem string, names []string) ([]AffectedRow, error) {
	rows, err := e.qs.VulnAffectedForNames(ctx, q.VulnAffectedForNamesParams{Ecosystem: ecosystem, Names: names})
	if err != nil {
		return nil, fmt.Errorf("affected entries: %w", err)
	}
	return affectedRows(rows), nil
}

// AffectedForItem returns the affected entries that name the package of an item's version, withdrawn records included: the
// commit hook asks before it knows the name (Q-VULN-82). No entry for an item that belongs to no version.
func (e *Eval) AffectedForItem(ctx context.Context, ecosystem string, itemID int64) ([]AffectedRow, error) {
	rows, err := e.qs.VulnAffectedForItem(ctx, q.VulnAffectedForItemParams{Ecosystem: ecosystem, ItemID: itemID})
	if err != nil {
		return nil, fmt.Errorf("affected entries: %w", err)
	}
	named := make([]q.VulnAffectedForNamesRow, len(rows))
	for i, r := range rows {
		named[i] = q.VulnAffectedForNamesRow(r)
	}
	return affectedRows(named), nil
}

func affectedRows(rows []q.VulnAffectedForNamesRow) []AffectedRow {
	out := make([]AffectedRow, len(rows))
	for i, r := range rows {
		a := AffectedRow{
			Name: r.Name, RecordID: r.RecordID, CanonicalID: r.CanonicalID, ModifiedUs: r.ModifiedUs, Withdrawn: r.Withdrawn,
			Kind: advisory.Kind(r.Kind), Severity: advisory.Severity(r.Severity), CVSS: r.CvssScore, KnownExploited: r.KnownExploited,
			Entry: advisory.Affected{Name: r.Name, Versions: r.Versions, EveryVersion: r.EveryVersion, Fixed: r.Fixed},
		}
		if len(r.Ranges) > 0 {
			if err := json.Unmarshal(r.Ranges, &a.Entry.Ranges); err != nil {
				a.Entry.Ranges, a.RangesInvalid = nil, true
			}
		}
		out[i] = a
	}
	return out
}

// StoredVersion is one stored version: a row of package_versions with its package and repository.
type StoredVersion struct {
	RepoID, PackageID, VersionID int64
	Name, Version                string
	// LeadItemID is the version's live lead item, 0 for none or one in the trash can; set by ItemVersion only.
	LeadItemID int64
	// Fetched marks a version of a local repository that a copy brought files of out of a remote (package_versions.fetched, R-VULN-010).
	Fetched bool
}

// StoredVersions returns the stored versions of the names in the repositories of the formats, in one repository when repoID is
// not zero.
func (e *Eval) StoredVersions(ctx context.Context, formats, names []string, repoID int64) ([]StoredVersion, error) {
	rows, err := e.qs.VulnStoredVersions(ctx, q.VulnStoredVersionsParams{Names: names, Formats: formats, RepoID: repoID})
	if err != nil {
		return nil, fmt.Errorf("stored versions: %w", err)
	}
	out := make([]StoredVersion, len(rows))
	for i, r := range rows {
		out[i] = StoredVersion{RepoID: r.RepoID, PackageID: r.PackageID, VersionID: r.VersionID, Name: r.Name, Version: r.Version, Fetched: r.Fetched}
	}
	return out, nil
}

// ClaimedPackages returns, by id, the packages of the formats' local repositories that have one of the names or start with one of the
// prefixes.
func (e *Eval) ClaimedPackages(ctx context.Context, formats, names, prefixes []string) ([]int64, error) {
	ids, err := e.qs.VulnClaimedPackages(ctx, q.VulnClaimedPackagesParams{Names: nonNil(names), Prefixes: nonNil(prefixes), Formats: nonNil(formats)})
	if err != nil {
		return nil, fmt.Errorf("claimed packages: %w", err)
	}
	return ids, nil
}

// ClaimableVersionsPage returns up to limit live versions of the packages after the version id, in the order of their ids; without those a
// copy brought out of a remote, which no claim concerns.
func (e *Eval) ClaimableVersionsPage(ctx context.Context, packageIDs []int64, after int64, limit int) ([]StoredVersion, error) {
	rows, err := e.qs.VulnClaimableVersionsPage(ctx, q.VulnClaimableVersionsPageParams{PackageIds: packageIDs, After: after, MaxRows: int32(limit)}) //nolint:gosec // a page size
	if err != nil {
		return nil, fmt.Errorf("versions of claimed packages: %w", err)
	}
	out := make([]StoredVersion, len(rows))
	for i, r := range rows {
		out[i] = StoredVersion{RepoID: r.RepoID, PackageID: r.PackageID, VersionID: r.VersionID, Name: r.Name, Version: r.Version}
	}
	return out, nil
}

// PackageNamesPage returns up to limit distinct package names after the cursor, in byte order.
func (e *Eval) PackageNamesPage(ctx context.Context, formats []string, repoID int64, after string, limit int) ([]string, error) {
	return e.qs.VulnPackageNamesPage(ctx, q.VulnPackageNamesPageParams{After: after, Formats: formats, RepoID: repoID, MaxRows: int32(limit)}) //nolint:gosec // a page size
}

// CountStoredVersions counts the stored versions of the formats, in one repository when repoID is not zero.
func (e *Eval) CountStoredVersions(ctx context.Context, formats []string, repoID int64) (int64, error) {
	return e.qs.VulnCountStoredVersions(ctx, q.VulnCountStoredVersionsParams{Formats: formats, RepoID: repoID})
}

// ItemVersion returns the version an item belongs to; false for an item of no live version.
func (e *Eval) ItemVersion(ctx context.Context, itemID int64) (StoredVersion, bool, error) {
	rows, err := e.qs.VulnItemVersion(ctx, itemID)
	if err != nil || len(rows) == 0 {
		return StoredVersion{}, false, err
	}
	r := rows[0]
	return StoredVersion{
		PackageID: r.PackageID, VersionID: r.VersionID, Name: r.Name, Version: r.Version, LeadItemID: r.LeadItemID, Fetched: r.Fetched,
	}, true, nil
}

// Finding is a row of vuln_finding as the evaluation reads it.
type Finding struct {
	ID                string
	RepoID            int64
	Name, Version     string
	AdvisoryID        string
	PackageID         int64
	VersionID         int64
	Kind              advisory.Kind
	Severity          advisory.Severity
	CVSS              float64
	KnownExploited    bool
	FixAvailable      bool
	FixedVersions     []string
	Status            vuln.Status
	BeforeResolution  vuln.Status
	ResolvedReason    vuln.ResolvedReason
	AdvisoryModifiedU int64
	// Revision is the finding's revision as read: a status change of the evaluation holds only while it is still current.
	Revision int64
	// BeforeDismissal is the status the finding had before it was dismissed, and DismissalOver whether its dismissal's end has passed
	// (R-VULN-031): a dismissed finding that resolved and is re-detected after the end returns as the end returns it.
	BeforeDismissal vuln.Status
	DismissalOver   bool
}

// FindingsForNames returns every finding of the names of an ecosystem, in every repository, resolved ones too.
func (e *Eval) FindingsForNames(ctx context.Context, ecosystem string, names []string) ([]Finding, error) {
	rows, err := e.qs.VulnFindingsForNames(ctx, q.VulnFindingsForNamesParams{Ecosystem: ecosystem, Names: names})
	if err != nil {
		return nil, fmt.Errorf("findings of names: %w", err)
	}
	out := make([]Finding, len(rows))
	for i, r := range rows {
		out[i] = findingOf(q.VulnFindingsOfRepoNamesRow(r))
	}
	return out, nil
}

// FindingsOfRepoNames returns the findings of the names in one repository, resolved ones too.
func (e *Eval) FindingsOfRepoNames(ctx context.Context, repoID int64, ecosystem string, names []string) ([]Finding, error) {
	rows, err := e.qs.VulnFindingsOfRepoNames(ctx, q.VulnFindingsOfRepoNamesParams{RepoID: repoID, Ecosystem: ecosystem, Names: names})
	if err != nil {
		return nil, fmt.Errorf("findings of a repository: %w", err)
	}
	out := make([]Finding, len(rows))
	for i, r := range rows {
		out[i] = findingOf(r)
	}
	return out, nil
}

func findingOf(r q.VulnFindingsOfRepoNamesRow) Finding {
	return Finding{
		ID: r.ID, RepoID: r.RepoID, Name: r.PackageName, Version: r.Version, AdvisoryID: r.AdvisoryID, PackageID: r.PackageID,
		VersionID: r.VersionID, Kind: advisory.Kind(r.Kind), Severity: advisory.Severity(r.Severity), CVSS: r.CvssScore,
		KnownExploited: r.KnownExploited, FixAvailable: r.FixAvailable, FixedVersions: r.FixedVersions, Status: vuln.Status(r.Status),
		BeforeResolution: vuln.Status(r.StatusBeforeResolution), ResolvedReason: vuln.ResolvedReason(r.ResolvedReason),
		AdvisoryModifiedU: r.AdvisoryModifiedUs, Revision: r.Revision,
		BeforeDismissal: vuln.Status(r.StatusBeforeDismissal), DismissalOver: r.DismissalOver,
	}
}

// NewFinding is a finding to insert; its status is needs_triage.
type NewFinding struct {
	ID                string
	RepoID            int64
	Ecosystem         string
	Name, Version     string
	AdvisoryID        string
	PackageID         int64
	VersionID         int64
	Kind              advisory.Kind
	Severity          advisory.Severity
	CVSS              float64
	KnownExploited    bool
	FixAvailable      bool
	FixedVersions     []string
	AdvisoryModifiedU int64
	// Components is the JSON of the affected packages inside an image; nil for a package format.
	Components json.RawMessage
}

// InsertFinding inserts a finding; it reports whether this call wrote the row. A finding of the same identity that exists is
// left as it is and false is returned: the caller reads it with [Eval.FindingByIdentity].
func (e *Eval) InsertFinding(ctx context.Context, f NewFinding) (bool, error) {
	ids, err := e.qs.VulnInsertFinding(ctx, q.VulnInsertFindingParams{
		ID: f.ID, RepoID: f.RepoID, Ecosystem: f.Ecosystem, PackageName: f.Name, PackageFold: PackageFold(f.Name), Version: f.Version,
		AdvisoryID: f.AdvisoryID, PackageID: f.PackageID, VersionID: f.VersionID, Kind: string(f.Kind), Severity: string(f.Severity),
		SeverityRank: int16(f.Severity.Rank()), //nolint:gosec // a rank is 0 to 5
		CvssScore:    f.CVSS, KnownExploited: f.KnownExploited, FixAvailable: f.FixAvailable,
		FixedVersions: nonNil(f.FixedVersions), AdvisoryModifiedUs: f.AdvisoryModifiedU, Components: componentsOf(f.Components),
	})
	return len(ids) > 0, err
}

// componentsOf is the column value for a finding: an empty list for a package format.
func componentsOf(c json.RawMessage) json.RawMessage {
	if len(c) == 0 {
		return json.RawMessage(`[]`)
	}
	return c
}

// FindingsOfRepoItem returns the findings of the package of an item's version in one repository, resolved ones too: the commit hook
// asks before it knows the name (Q-VULN-82).
func (e *Eval) FindingsOfRepoItem(ctx context.Context, repoID int64, ecosystem string, itemID int64) ([]Finding, error) {
	rows, err := e.qs.VulnFindingsOfRepoItem(ctx, q.VulnFindingsOfRepoItemParams{RepoID: repoID, Ecosystem: ecosystem, ItemID: itemID})
	if err != nil {
		return nil, fmt.Errorf("findings of a repository: %w", err)
	}
	out := make([]Finding, len(rows))
	for i, r := range rows {
		out[i] = findingOf(q.VulnFindingsOfRepoNamesRow(r))
	}
	return out, nil
}

// FindingByIdentity reads the finding of one identity; false when there is none.
func (e *Eval) FindingByIdentity(ctx context.Context, repoID int64, ecosystem, name, version, advisoryID string) (Finding, bool, error) {
	rows, err := e.qs.VulnFindingsByIdentity(ctx, q.VulnFindingsByIdentityParams{
		RepoID: repoID, Ecosystem: ecosystem, PackageName: name, Version: version, AdvisoryID: advisoryID,
	})
	if err != nil || len(rows) == 0 {
		return Finding{}, false, err
	}
	return findingOf(q.VulnFindingsOfRepoNamesRow(rows[0])), true, nil
}

// FindingByID reads one finding; false when it is gone.
func (e *Eval) FindingByID(ctx context.Context, id string) (Finding, bool, error) {
	rows, err := e.qs.VulnFindingByID(ctx, id)
	if err != nil || len(rows) == 0 {
		return Finding{}, false, err
	}
	return findingOf(q.VulnFindingsOfRepoNamesRow(rows[0])), true, nil
}

// AnyRevision is the revision of a caller that holds the package of the version it links: no other transaction stores another row of the
// version meanwhile, so the link moves whatever else was written to the finding.
const AnyRevision int64 = -1

// RefreshFinding stores the advisory's facts as the evaluation last saw them, and the version the finding points to where that version is
// stored and the finding still carries the revision the caller read: the link never moves to a row in the trash can or one that is gone, and
// a finding another transaction wrote meanwhile keeps its link (R-VULN-011). A caller whose transaction holds the version's package passes
// [AnyRevision].
func (e *Eval) RefreshFinding(ctx context.Context, id string, revision int64, f NewFinding) error {
	return e.qs.VulnRefreshFinding(ctx, q.VulnRefreshFindingParams{
		ID: id, ReadRevision: revision, Kind: string(f.Kind), Severity: string(f.Severity), SeverityRank: int16(f.Severity.Rank()), //nolint:gosec // a rank is 0 to 5
		CvssScore:      f.CVSS,
		KnownExploited: f.KnownExploited, FixAvailable: f.FixAvailable, FixedVersions: nonNil(f.FixedVersions),
		AdvisoryModifiedUs: f.AdvisoryModifiedU, PackageID: f.PackageID, VersionID: f.VersionID,
	})
}

// SetStatus is quader's own status change: a re-detection or a reopen. It clears the resolution. It holds only while the finding
// still has the status and the revision the caller read, and reports whether it did: a finding that a triage changed meanwhile is
// left as it is.
func (e *Eval) SetStatus(ctx context.Context, id string, expect vuln.Status, revision int64, status vuln.Status) (bool, error) {
	n, err := e.qs.VulnSetFindingStatus(ctx, q.VulnSetFindingStatusParams{
		ID: id, Status: string(status), ExpectStatus: string(expect), ExpectRevision: revision,
	})
	return n > 0, err
}

// TouchModified stores the modification time of the advisory's record without a revision or a history entry.
func (e *Eval) TouchModified(ctx context.Context, id string, modifiedUs int64) error {
	return e.qs.VulnTouchFindingModified(ctx, q.VulnTouchFindingModifiedParams{ID: id, AdvisoryModifiedUs: modifiedUs})
}

// MergeInto moves the history of a finding to another one of the same version and deletes it while it has the revision the caller read. It
// reports whether it did: a finding that was written meanwhile stays, and the caller reads it again.
func (e *Eval) MergeInto(ctx context.Context, from string, revision int64, to string) (bool, error) {
	if err := e.qs.VulnMoveFindingEvents(ctx, q.VulnMoveFindingEventsParams{FromID: from, ToID: to}); err != nil {
		return false, err
	}
	n, err := e.qs.VulnDeleteFinding(ctx, q.VulnDeleteFindingParams{ID: from, ExpectRevision: revision})
	return n > 0, err
}

// RecentEvent is one of the last events of a finding with its age.
type RecentEvent struct {
	Seq        int64
	Change     vuln.Change
	AgeSeconds float64
}

// RecentEvents returns the last events of a finding, newest first.
func (e *Eval) RecentEvents(ctx context.Context, findingID string, limit int) ([]RecentEvent, error) {
	rows, err := e.qs.VulnRecentFindingEvents(ctx, q.VulnRecentFindingEventsParams{FindingID: findingID, MaxRows: int32(limit)}) //nolint:gosec // a small count
	if err != nil {
		return nil, err
	}
	out := make([]RecentEvent, len(rows))
	for i, r := range rows {
		out[i] = RecentEvent{Seq: r.Seq, Change: vuln.Change(r.Change), AgeSeconds: r.AgeSeconds}
	}
	return out, nil
}

// DeleteEvent deletes one event of a finding's history.
func (e *Eval) DeleteEvent(ctx context.Context, findingID string, seq int64) error {
	return e.qs.VulnDeleteFindingEvent(ctx, q.VulnDeleteFindingEventParams{FindingID: findingID, Seq: seq})
}

// Rekey moves a finding to the new canonical identifier of its advisory group.
func (e *Eval) Rekey(ctx context.Context, id, advisoryID string) error {
	return e.qs.VulnRekeyFinding(ctx, q.VulnRekeyFindingParams{ID: id, AdvisoryID: advisoryID})
}

// Resolved is a finding quader resolved, with the status it had.
type Resolved struct {
	ID  string
	Old vuln.Status
}

// ReadFinding is a finding at the revision its reader decided on.
type ReadFinding struct {
	ID       string
	Revision int64
}

// Resolve resolves with a reason the findings that are not resolved yet, still have the revision that was read, and point to no stored version
// or to the one the caller evaluated as it read it, with fetched files or without (the zero value for none); the findings it changed are
// returned.
func (e *Eval) Resolve(ctx context.Context, read []ReadFinding, v StoredVersion, reason vuln.ResolvedReason) ([]Resolved, error) {
	if len(read) == 0 {
		return nil, nil
	}
	ids, revisions := make([]string, len(read)), make([]int64, len(read))
	for i, f := range read {
		ids[i], revisions[i] = f.ID, f.Revision
	}
	rows, err := e.qs.VulnResolveFindings(ctx, q.VulnResolveFindingsParams{
		Ids: ids, Revisions: revisions, VersionID: v.VersionID, Fetched: v.Fetched, Reason: string(reason),
	})
	if err != nil {
		return nil, fmt.Errorf("resolve findings: %w", err)
	}
	out := make([]Resolved, len(rows))
	for i, r := range rows {
		out[i] = Resolved{ID: r.ID, Old: vuln.Status(r.OldStatus)}
	}
	return out, nil
}

// RaiseOpenFindings raises the revision of the open findings of the versions, so that an evaluation that read one before does not resolve it
// (Q-VULN-15570).
func (e *Eval) RaiseOpenFindings(ctx context.Context, ecosystem string, versionIDs []int64) error {
	return e.qs.VulnRaiseOpenFindings(ctx, q.VulnRaiseOpenFindingsParams{Ecosystem: ecosystem, VersionIds: versionIDs})
}

// FindingsOfVersions returns the ids of the findings of the versions, resolved ones too.
func (e *Eval) FindingsOfVersions(ctx context.Context, versionIDs []int64) ([]string, error) {
	ids, err := e.qs.VulnFindingsOfVersions(ctx, versionIDs)
	if err != nil {
		return nil, fmt.Errorf("findings of versions: %w", err)
	}
	return ids, nil
}

// LockPackages takes the rows of a repository's packages by their names, in name order, which a removal, a restore and a publish of their
// versions hold; a name without a row is no error.
func (e *Eval) LockPackages(ctx context.Context, repoID int64, names []string) error {
	if _, err := e.qs.LockPackagesOfNames(ctx, q.LockPackagesOfNamesParams{RepoID: repoID, Names: names}); err != nil {
		return fmt.Errorf("lock the packages: %w", err)
	}
	return nil
}

// ResolveRemovedVersions resolves, of the findings of ids and those of the versions, the ones that are open and whose version is not stored
// any more, with version_removed.
func (e *Eval) ResolveRemovedVersions(ctx context.Context, ids []string, versionIDs []int64) ([]Resolved, error) {
	rows, err := e.qs.VulnResolveRemovedVersions(ctx, q.VulnResolveRemovedVersionsParams{Ids: ids, VersionIds: versionIDs})
	if err != nil {
		return nil, fmt.Errorf("resolve removed versions: %w", err)
	}
	out := make([]Resolved, len(rows))
	for i, r := range rows {
		out[i] = Resolved{ID: r.ID, Old: vuln.Status(r.OldStatus)}
	}
	return out, nil
}

// ResolveRepo resolves every finding of a repository that is not resolved, with scanning_disabled.
func (e *Eval) ResolveRepo(ctx context.Context, repoID int64) ([]Resolved, error) {
	rows, err := e.qs.VulnResolveRepoFindings(ctx, repoID)
	if err != nil {
		return nil, fmt.Errorf("resolve a repository's findings: %w", err)
	}
	out := make([]Resolved, len(rows))
	for i, r := range rows {
		out[i] = Resolved{ID: r.ID, Old: vuln.Status(r.OldStatus)}
	}
	return out, nil
}

// ResolveRepoOutside resolves with scanning_disabled every open finding of the repository in another ecosystem than the one given: the
// repository's upstream moved it into another ecosystem of its format (ADR-714).
func (e *Eval) ResolveRepoOutside(ctx context.Context, repoID int64, ecosystem string) ([]Resolved, error) {
	rows, err := e.qs.VulnResolveRepoFindingsOutside(ctx, q.VulnResolveRepoFindingsOutsideParams{RepoID: repoID, Ecosystem: ecosystem})
	if err != nil {
		return nil, fmt.Errorf("resolve a repository's findings of another ecosystem: %w", err)
	}
	out := make([]Resolved, len(rows))
	for i, r := range rows {
		out[i] = Resolved{ID: r.ID, Old: vuln.Status(r.OldStatus)}
	}
	return out, nil
}

// AddEvent appends a row to the history of a finding; details is any JSON-encodable value or nil.
func (e *Eval) AddEvent(ctx context.Context, findingID string, change vuln.Change, from, to vuln.Status, reason string, details any) error {
	var d string
	if details != nil {
		b, err := json.Marshal(details)
		if err != nil {
			return fmt.Errorf("finding event details: %w", err)
		}
		d = string(b)
	}
	return e.qs.VulnInsertFindingEvent(ctx, q.VulnInsertFindingEventParams{
		FindingID: findingID, Change: string(change), FromStatus: string(from), ToStatus: string(to), Reason: reason, Details: d,
	})
}

// DeleteResolved deletes up to limit findings that resolved longer ago than the retention, with their events; it returns how
// many.
func (e *Eval) DeleteResolved(ctx context.Context, retention time.Duration, limit int) (int64, error) {
	return e.qs.VulnDeleteResolvedFindings(ctx, q.VulnDeleteResolvedFindingsParams{RetentionSeconds: retention.Seconds(), MaxRows: int32(limit)}) //nolint:gosec // a batch size
}

// InsertClaimedMatch records that an advisory names a claimed name; it reports whether the match is new.
func (e *Eval) InsertClaimedMatch(ctx context.Context, ecosystem, advisoryID, name string, kind advisory.Kind) (bool, error) {
	n, err := e.qs.VulnInsertClaimedMatch(ctx, q.VulnInsertClaimedMatchParams{Ecosystem: ecosystem, AdvisoryID: advisoryID, Name: name, Kind: string(kind)})
	return n > 0, err
}

// PruneClaimedMatches removes the matches of the names that are not among the pairs (keepNames[i], keepIDs[i]).
func (e *Eval) PruneClaimedMatches(ctx context.Context, ecosystem string, names, keepNames, keepIDs []string) error {
	keep := make([]string, len(keepNames))
	for i := range keepNames {
		keep[i] = keepNames[i] + "\n" + keepIDs[i]
	}
	return e.qs.VulnPruneClaimedMatches(ctx, q.VulnPruneClaimedMatchesParams{Ecosystem: ecosystem, Names: nonNil(names), Keep: keep})
}

// ClaimedForItem is what [Eval.ClaimedMatchesForItem] wrote and found for the name of a committed item (Q-VULN-384).
type ClaimedForItem struct {
	// Name is the item's name when a claim may make it internal; "" when none can, and then the statement wrote nothing.
	Name string
	// Live are the canonical advisories with a non-withdrawn entry for the name, with their kind: the matches the statement keeps.
	Live map[string]advisory.Kind
	// Inserted are the advisories of Live whose row is new in the transaction.
	Inserted map[string]bool
	// Stale is true when the name has a match of an advisory outside Live, which the prune removes.
	Stale bool
}

// ClaimedMatchesForItem inserts the claimed-name matches of the item's name when a claim may make it internal, in the commit hook's
// round trip of reads (Q-VULN-384). Its condition is wider than the claims rule of R-VULN-010: the caller decides with the rule,
// keeps the rows when the rule and the advisories it read agree, and removes them with [Eval.DeleteClaimedMatches] otherwise.
func (e *Eval) ClaimedMatchesForItem(ctx context.Context, ecosystem string, repoID, itemID int64, formats, pending []string) (ClaimedForItem, error) {
	row, err := e.qs.VulnClaimedMatchesForItem(ctx, q.VulnClaimedMatchesForItemParams{
		Ecosystem: ecosystem, RepoID: repoID, ItemID: itemID, Formats: nonNil(formats), Pending: nonNil(pending),
	})
	if err != nil {
		return ClaimedForItem{}, fmt.Errorf("claimed-name matches of an item: %w", err)
	}
	if len(row.AdvisoryIds) != len(row.Kinds) {
		return ClaimedForItem{}, fmt.Errorf("claimed-name matches of an item: %d advisories and %d kinds", len(row.AdvisoryIds), len(row.Kinds))
	}
	out := ClaimedForItem{Name: row.Name, Live: make(map[string]advisory.Kind, len(row.AdvisoryIds)), Inserted: make(map[string]bool, len(row.Inserted)), Stale: row.Stale}
	for i, id := range row.AdvisoryIds {
		out.Live[id] = advisory.Kind(row.Kinds[i])
	}
	for _, id := range row.Inserted {
		out.Inserted[id] = true
	}
	return out, nil
}

// DeleteClaimedMatches removes the matches of the name with the advisories: the rows [Eval.ClaimedMatchesForItem] inserted where the
// caller's decision differs.
func (e *Eval) DeleteClaimedMatches(ctx context.Context, ecosystem, name string, ids []string) error {
	return e.qs.VulnDeleteClaimedMatches(ctx, q.VulnDeleteClaimedMatchesParams{Ecosystem: ecosystem, Name: name, Ids: nonNil(ids)})
}

// FullRequest is a requested full evaluation of an ecosystem (Q-VULN-18).
type FullRequest struct {
	Ecosystem   string
	RequestedUs int64
}

// FullEvaluations returns the ecosystems whose full evaluation is requested.
func (e *Eval) FullEvaluations(ctx context.Context) ([]FullRequest, error) {
	rows, err := e.qs.VulnSourceFullEvaluations(ctx)
	if err != nil {
		return nil, fmt.Errorf("full evaluation requests: %w", err)
	}
	out := make([]FullRequest, len(rows))
	for i, r := range rows {
		out[i] = FullRequest{Ecosystem: r.Ecosystem, RequestedUs: r.RequestedUs}
	}
	return out, nil
}

// ClearFullEvaluation clears the request when it still holds the value read at the run's start; it reports whether it did.
func (e *Eval) ClearFullEvaluation(ctx context.Context, r FullRequest) (bool, error) {
	n, err := e.qs.VulnClearFullEvaluation(ctx, q.VulnClearFullEvaluationParams{Ecosystem: r.Ecosystem, RequestedUs: r.RequestedUs})
	return n > 0, err
}

// DataGate is what a commit's evaluation reads of an ecosystem's advisory data: Complete (an import has finished,
// R-VULN-011) and NotSyncedSinceRestore as [advisory.DataState] says it. Every evaluation that may resolve a finding reads it.
type DataGate struct{ Complete, NotSyncedSinceRestore bool }

// DataGate reads both facts in one statement, from PostgreSQL.
func (e *Eval) DataGate(ctx context.Context, ecosystem string) (DataGate, error) {
	r, err := e.qs.VulnDataGate(ctx, ecosystem)
	return DataGate{Complete: r.Complete, NotSyncedSinceRestore: r.NotSyncedSinceRestore}, err
}

// PendingCount counts the queued advisories of the ecosystems.
func (e *Eval) PendingCount(ctx context.Context, ecosystems []string) (int64, error) {
	return e.qs.VulnPendingCount(ctx, nonNil(ecosystems))
}

// Pending is a queued advisory with the time it was queued.
type Pending struct {
	Ecosystem, AdvisoryID string
	EnqueuedUs            int64
}

// PendingBatch returns the oldest queued advisories of the ecosystems; a row of another ecosystem stays queued for a build
// that can evaluate it.
func (e *Eval) PendingBatch(ctx context.Context, ecosystems []string, limit int) ([]Pending, error) {
	rows, err := e.qs.VulnPendingBatch(ctx, q.VulnPendingBatchParams{Ecosystems: nonNil(ecosystems), MaxRows: int32(limit)}) //nolint:gosec // a batch size
	if err != nil {
		return nil, fmt.Errorf("pending evaluation: %w", err)
	}
	out := make([]Pending, len(rows))
	for i, r := range rows {
		out[i] = Pending{Ecosystem: r.Ecosystem, AdvisoryID: r.AdvisoryID, EnqueuedUs: r.EnqueuedUs}
	}
	return out, nil
}

// DeletePending removes the queued advisories of a batch that still hold the time they were read with.
func (e *Eval) DeletePending(ctx context.Context, batch []Pending) error {
	var eco, ids []string
	var at []int64
	for _, p := range batch {
		eco, ids, at = append(eco, p.Ecosystem), append(ids, p.AdvisoryID), append(at, p.EnqueuedUs)
	}
	return e.qs.VulnDeletePending(ctx, q.VulnDeletePendingParams{Ecosystems: nonNil(eco), Ids: nonNil(ids), EnqueuedUs: nonNilInt(at)})
}

// GroupNames returns the names the alias groups of the advisories name now.
func (e *Eval) GroupNames(ctx context.Context, ecosystem string, ids []string) ([]string, error) {
	return e.qs.VulnGroupNames(ctx, q.VulnGroupNamesParams{Ecosystem: ecosystem, Ids: nonNil(ids)})
}

// CanonicalOf returns the canonical identifier of each stored record among the ids.
func (e *Eval) CanonicalOf(ctx context.Context, ecosystem string, ids []string) (map[string]string, error) {
	rows, err := e.qs.VulnCanonicalOfRecords(ctx, q.VulnCanonicalOfRecordsParams{Ecosystem: ecosystem, Ids: nonNil(ids)})
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.CanonicalID
	}
	return out, nil
}

// FindingNamesForAdvisories returns the names that findings of the advisories exist for.
func (e *Eval) FindingNamesForAdvisories(ctx context.Context, ecosystem string, ids []string) ([]string, error) {
	return e.qs.VulnFindingNamesForAdvisories(ctx, q.VulnFindingNamesForAdvisoriesParams{Ecosystem: ecosystem, Ids: nonNil(ids)})
}

// RekeyTargets returns, for each identifier that is the id or an alias of a stored record, the canonical identifier of that
// record's group.
func (e *Eval) RekeyTargets(ctx context.Context, ecosystem string, ids []string) (map[string]string, error) {
	rows, err := e.qs.VulnRekeyTargets(ctx, q.VulnRekeyTargetsParams{Ecosystem: ecosystem, Ids: nonNil(ids)})
	if err != nil {
		return nil, err
	}
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	out := map[string]string{}
	for _, r := range rows {
		if want[r.ID] {
			out[r.ID] = r.CanonicalID
		}
		for _, a := range r.Aliases {
			if want[a] {
				out[a] = r.CanonicalID
			}
		}
	}
	return out, nil
}

// ClaimHolder is one claim of a local repository with the holder's configuration document, as the commit's transaction reads it.
type ClaimHolder struct {
	RepoID  int64
	Key     string
	Config  string
	Pattern string
	Scope   string
	Source  string
	// SharesVirtual is true when the holder shares a virtual repository of the format with the evaluated repository.
	SharesVirtual bool
}

// ClaimHolders returns the claims of the local repositories of the format that can cover the normalized name, from PostgreSQL in
// the transaction, each with its reach to the evaluated repository repoID. The query narrows by the name; the caller matches the
// patterns.
func (e *Eval) ClaimHolders(ctx context.Context, format, name string, repoID int64) ([]ClaimHolder, error) {
	rows, err := e.qs.VulnClaimHolders(ctx, q.VulnClaimHoldersParams{Format: format, Name: name, RepoID: repoID})
	if err != nil {
		return nil, fmt.Errorf("claims of %s: %w", format, err)
	}
	out := make([]ClaimHolder, len(rows))
	for i, r := range rows {
		out[i] = ClaimHolder{RepoID: r.RepoID, Key: r.Key, Config: r.Config, Pattern: r.Pattern, Scope: r.Scope, Source: r.Source, SharesVirtual: r.SharesVirtual}
	}
	return out, nil
}

// ClaimHoldersForItem is [Eval.ClaimHolders] for the name of an item's version: the commit hook asks before it knows the name
// (Q-VULN-82).
func (e *Eval) ClaimHoldersForItem(ctx context.Context, format string, itemID, repoID int64) ([]ClaimHolder, error) {
	rows, err := e.qs.VulnClaimHoldersForItem(ctx, q.VulnClaimHoldersForItemParams{Format: format, ItemID: itemID, RepoID: repoID})
	if err != nil {
		return nil, fmt.Errorf("claims of %s: %w", format, err)
	}
	out := make([]ClaimHolder, len(rows))
	for i, r := range rows {
		out[i] = ClaimHolder{RepoID: r.RepoID, Key: r.Key, Config: r.Config, Pattern: r.Pattern, Scope: r.Scope, Source: r.Source, SharesVirtual: r.SharesVirtual}
	}
	return out, nil
}

// RepoInputs is a repository row as a rescan reads it.
type RepoInputs struct {
	ID                                    int64
	Key, Class, Format, Lifecycle, Config string
}

// RepositoryInputs reads a repository row; false for a repository that does not exist.
func (e *Eval) RepositoryInputs(ctx context.Context, id int64) (RepoInputs, bool, error) {
	rows, err := e.qs.VulnRepositoryInputs(ctx, id)
	if err != nil || len(rows) == 0 {
		return RepoInputs{}, false, err
	}
	r := rows[0]
	return RepoInputs{ID: r.ID, Key: r.Key, Class: r.Class, Format: r.Format, Lifecycle: r.Lifecycle, Config: r.Config}, true, nil
}

func nonNilInt(s []int64) []int64 {
	if s == nil {
		return []int64{}
	}
	return s
}
