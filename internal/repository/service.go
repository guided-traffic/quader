package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/textfold"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// The audit event types of this area (R-OPS-016), registered in
// internal/audit/events_repository.go.
const (
	EventCreated = "repository.created"
	EventUpdated = "repository.updated"
	EventDeleted = "repository.deleted"
)

// Notifier attaches a change of a change area to the writing transaction
// (R-ARCH-018 step 1). *cluster.Changes implements it.
type Notifier interface {
	Notify(tx meta.Tx, area string, version int, payload any) error
}

// JobEnqueuer enqueues a job in the caller's transaction. *jobs.Queue implements
// it.
type JobEnqueuer interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
}

// Hooks lets another area write in the transaction of a repository update or
// deletion. The authorization area uses OnUpdated to record
// authz.settings.changed when cacheFillAction, packageOwnership, hideExistence or a
// visibility level changed (R-AUTHZ-031, R-AUTHZ-036), and OnDelete to
// record the exposure rules that the removal of the row takes with it (Q-EP-25).
// A hook runs in the same transaction as the write, its audit event and its
// change-log row; an error fails the whole transaction.
type Hooks interface {
	OnUpdated(ctx context.Context, tx meta.Tx, caller Caller, before, after Repository) error
	// OnDelete runs in the transaction that removes the repository row, just
	// before the row goes: what refers to the row by a cascading foreign key is
	// still readable. The caller of a deletion that ran as a job is the actor
	// stored with the job (no source).
	OnDelete(ctx context.Context, tx meta.Tx, caller Caller, r Repository) error
}

// MarkHooks is an optional part of a [Hooks]: OnMarkedDeleting runs in the transaction that marks a repository with content
// deleting, before the deletion job removes its content and, last, its row. The identity area revokes the tokens of the
// repository's service accounts there, so they stop authenticating while the job runs (R-AUTH-046).
type MarkHooks interface {
	OnMarkedDeleting(ctx context.Context, tx meta.Tx, caller Caller, r Repository) error
}

// RemovedHooks is an optional part of a [Hooks]: OnRemoved runs in the transaction that removes a repository's row, after the
// removal, when the writes that name the repository by a foreign key have ended. A hook that clears rows no foreign key removes
// with the repository clears them here.
type RemovedHooks interface {
	OnRemoved(ctx context.Context, tx meta.Tx, caller Caller, r Repository) error
}

// MultiHooks runs several hooks in order and stops at the first error.
func MultiHooks(hooks ...Hooks) Hooks { return multiHooks(hooks) }

type multiHooks []Hooks

func (m multiHooks) OnUpdated(ctx context.Context, tx meta.Tx, c Caller, before, after Repository) error {
	for _, h := range m {
		if err := h.OnUpdated(ctx, tx, c, before, after); err != nil {
			return err
		}
	}
	return nil
}

func (m multiHooks) OnDelete(ctx context.Context, tx meta.Tx, c Caller, r Repository) error {
	for _, h := range m {
		if err := h.OnDelete(ctx, tx, c, r); err != nil {
			return err
		}
	}
	return nil
}

// OnMarkedDeleting runs the hooks that implement [MarkHooks].
func (m multiHooks) OnMarkedDeleting(ctx context.Context, tx meta.Tx, c Caller, r Repository) error {
	for _, h := range m {
		if mh, ok := h.(MarkHooks); ok {
			if err := mh.OnMarkedDeleting(ctx, tx, c, r); err != nil {
				return err
			}
		}
	}
	return nil
}

// OnRemoved runs the hooks that implement [RemovedHooks].
func (m multiHooks) OnRemoved(ctx context.Context, tx meta.Tx, c Caller, r Repository) error {
	for _, h := range m {
		if rh, ok := h.(RemovedHooks); ok {
			if err := rh.OnRemoved(ctx, tx, c, r); err != nil {
				return err
			}
		}
	}
	return nil
}

// Options configure [NewService].
type Options struct {
	Runner meta.Runner
	// Catalog is the format catalog the model validates against (R-REPO-003);
	// nil is catalog.Default.
	Catalog  *catalog.Registry
	Recorder audit.Recorder
	Notifier Notifier
	Jobs     JobEnqueuer
	// Hooks is optional.
	Hooks Hooks
	Log   *slog.Logger
	// PublicAvailable reports whether the default endpoint admits requests without a credential (R-EP-010): while it does not, a
	// write that opens a part of a repository to public answers 409 public_not_allowed (R-AUTHZ-033 rule 5). Nil means it does not.
	PublicAvailable func() bool
	// DeleteBatch is the number of items one transaction of the deletion job
	// removes (storage.delete.batch_size, R-STOR-018); zero means 5000.
	DeleteBatch int
	// Remote holds the key ring and the upstream prober of remote repositories
	// (secrets_store.go); the composition root may bind them later (Bind).
	Remote RemoteDeps

	// >>> M2 virtual

	// MaxVirtualMembers is repositories.max_virtual_members (R-REPO-017); zero
	// means DefaultMaxVirtualMembers.
	MaxVirtualMembers int
	// MaxVirtualDepth is repositories.max_virtual_depth (R-REPO-018); zero means DefaultMaxVirtualDepth.
	MaxVirtualDepth int

	// <<< M2 virtual

	// BatchLimit is repositories.batch_limit (R-REPO-014): the most entries one batch operation names; zero means
	// DefaultBatchLimit.
	BatchLimit int

	// UpstreamAccounts are the accounts of the project upstream that the replica's configuration declares (R-REPO-077,
	// repositories.upstream_accounts): the item shows them read-only, and the account's writes refuse them.
	UpstreamAccounts ConfiguredAccounts
	// ReadFile reads a declared account's file for the item's state; nil is ReadSecretFile. A test's seam.
	ReadFile func(string) ([]byte, error)
	// MalwareEnabled is malware.enabled (R-MAL-001): while it is on, a write that turns pass-through on reads the installation's switch
	// (Q-REPO-598).
	MalwareEnabled bool
	// RequestCut returns when the request of a context is cut off, false for none: the shadowing check of a configuration change ends its
	// asking before that (Q-REPO-45760). Nil is a service whose writes are never cut.
	RequestCut func(context.Context) (time.Time, bool)
	// ClaimKeys finds the advisories a change of a claim queues where they name a key of the stored package (claimreach.go). Nil is a
	// service that writes no claim of such a format.
	ClaimKeys ClaimKeys
}

// Service is the write and management-read side of the repository model:
// create, read, update, list and delete of R-REPO-009 to R-REPO-013 as domain
// functions. The HTTP layer authorizes first and calls these; it adds only the
// headers and the paging (merge patch and If-Match are inputs here, so a handler
// is thin). Reads here come from PostgreSQL (Q-API-12); the per-request lookup
// uses the snapshot of [Reader].
type Service struct {
	run   meta.Runner
	cat   *catalog.Registry
	rec   audit.Recorder
	notif Notifier
	jobs  JobEnqueuer
	hooks Hooks
	log   *slog.Logger
	batch int
	// remote is set once by Bind or NewService, read by every request.
	remote atomic.Pointer[RemoteDeps]

	// maxMembers bounds the member list of a virtual repository (R-REPO-017).
	maxMembers int
	// maxDepth bounds the virtual repositories that stand inside each other (R-REPO-018).
	maxDepth int
	// batchLimit bounds the entries of a batch operation (R-REPO-014).
	batchLimit int
	// publicOK is Options.PublicAvailable.
	publicOK func() bool
	// accounts and readFile are Options.UpstreamAccounts and Options.ReadFile.
	accounts ConfiguredAccounts
	readFile func(string) ([]byte, error)
	// guard answers the shadowing check of a configuration change (BindShadowGuard).
	guard atomic.Pointer[ShadowGuard]
	// allowSection writes the rules of a create's sections (BindSectionAllower).
	allowSection atomic.Pointer[SectionAllower]
	// malwareEnabled is Options.MalwareEnabled.
	malwareEnabled bool
	// claimKeys is Options.ClaimKeys.
	claimKeys ClaimKeys
	// requestCut is Options.RequestCut.
	requestCut func(context.Context) (time.Time, bool)
}

// NewService creates the service.
func NewService(o Options) (*Service, error) {
	switch {
	case o.Runner == nil:
		return nil, errors.New("repository: no transaction runner")
	case o.Notifier == nil:
		return nil, errors.New("repository: no change notifier")
	}
	if o.Recorder == nil {
		o.Recorder = audit.Nop{}
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.DeleteBatch <= 0 {
		o.DeleteBatch = 5000
	}
	if o.MaxVirtualMembers <= 0 {
		o.MaxVirtualMembers = DefaultMaxVirtualMembers
	}
	if o.MaxVirtualDepth <= 0 {
		o.MaxVirtualDepth = DefaultMaxVirtualDepth
	}
	if o.BatchLimit <= 0 {
		o.BatchLimit = DefaultBatchLimit
	}
	if o.ReadFile == nil {
		o.ReadFile = ReadSecretFile
	}
	s := &Service{
		run: o.Runner, cat: catalog.Or(o.Catalog), rec: o.Recorder, notif: o.Notifier, jobs: o.Jobs,
		hooks: o.Hooks, log: o.Log, batch: o.DeleteBatch, maxMembers: o.MaxVirtualMembers, maxDepth: o.MaxVirtualDepth, batchLimit: o.BatchLimit, publicOK: o.PublicAvailable,
		accounts: o.UpstreamAccounts, readFile: o.ReadFile, malwareEnabled: o.MalwareEnabled, requestCut: o.RequestCut,
		claimKeys: o.ClaimKeys,
	}
	s.Bind(o.Remote)
	return s, nil
}

// Caller is who acts and from where; it goes into the audit event and, as the
// principal id, into created_by and updated_by. Endpoint is the endpoint the
// request arrived on, for the events a hook records on the way (the audit
// recorder fills the column from the event alone); empty outside a request.
type Caller struct {
	Actor    audit.Actor
	Source   audit.Source
	Endpoint string
	// Restricted is set by the API layer for a write that is allowed by the role owner of the repository's project and not by
	// repositories:write-config (R-AUTHZ-026): the upstream rules of Q-REPO-127, Q-REPO-128, Q-REPO-142 and Q-REPO-193 apply
	// (remoteWriteRules), and the member vulnerabilities may not be weakened (Q-VULN-69) unless MayWeakenVulnerabilities. For a delete it
	// is set for a provisioning choice narrowed to projects too: a claim of scope global holds in every project (claimsOfDelete).
	Restricted bool
	// MayWeakenVulnerabilities is set for a caller who holds vulnerabilities:triage (Q-VULN-69).
	MayWeakenVulnerabilities bool
	// RaiseGate is set by the API layer. A write that raises a level or widens (R-AUTHZ-033 rule 4, widening.go) calls it, in the
	// transaction of the write, before anything is stored; it returns the refusal that asks the caller to authenticate again (R-API-007). Nil
	// asks nothing.
	RaiseGate func(context.Context) error
	// MayChooseRestricted is set by the API layer for an administrator, a caller who holds security-settings:write
	// (Q-AUTHZ-283): it may choose a level the installation restricts (R-AUTHZ-037). Everyone else keeps and lowers such a
	// level but does not choose it anew.
	MayChooseRestricted bool
	// ConfirmShadowing is the request's confirmation of the shadowing a configuration change makes (confirmShadowing, R-REPO-048,
	// Q-REPO-502): the confirmation of the refusal shadowing_unconfirmed whose names the caller was shown. A change that lists a name
	// it does not cover answers 409 again (confirmShadowing, Q-REPO-53370); nothing is stored.
	ConfirmShadowing string
	// Told is set by the API layer: whether the caller is told the name that the local repository holds, which it reads there or whose
	// repository it administers (R-REPO-048, Q-REPO-15350). A change that shadows a name the caller is not told answers 403
	// shadowing_withheld whatever ConfirmShadowing holds (checkShadowing). It is asked inside the transaction of the write, so it MUST
	// decide from memory. Nil, a caller that is no request, is told everything.
	Told func(ctx context.Context, local qname.Repo, name string) bool
	// Learn is set with Told: it brings what Told decides from up to these repositories, outside every transaction (WithShadowing). One it
	// cannot learn stays not told.
	Learn func(ctx context.Context, locals []qname.Repo)
	// Refused is set by the API layer: it records a change that ended with an audit.RefusedChange, once for the answer of the request and after
	// its transaction rolled back (WithShadowing, RecordRefused). Nil records nothing.
	Refused func(ctx context.Context, change audit.RefusedChange)
	// TermsAccepted is the request's confirmation of the terms a preset's provider attaches to the upstream the write lets a remote use
	// (termsAccepted, R-REPO-062, Q-REPO-652): their version, as the refusal upstream_terms_required names it.
	TermsAccepted string

	// shadow are the guard's answers that the next run of the write decides with (Service.WithShadowing).
	shadow map[ShadowKey]ShadowAnswer
	// shadowLast is set on the last run of the write: it asks nothing more, and an open question is unchecked.
	shadowLast bool
	// shadowCut says that the asking before this run left questions out for its bound (shadowBatch.hold).
	shadowCut bool
	// learned is set once Learn ran for the repositories whose names Told withheld: the next run of the write decides.
	learned bool
	// batch is set on the caller of an entry of a batch: its shadowing check leaves there what the end of the run answers (shadowBatch).
	batch *shadowBatch
	// serial is set on the runs of a write whose shadowing check compares the routing: it takes the lock of virtual membership first.
	serial bool

	// product is set by this package for a write of the product itself in the project upstream: the reconcile and the
	// operations of R-REPO-073 (upstream_ops.go). The refusals of R-REPO-069 hold for every other write.
	product productWrite
}

// productWrite is what a write of the product carries into its events (R-REPO-067, R-REPO-068, R-REPO-073).
type productWrite struct {
	on bool
	// reason is the reason of repository.updated and repository.disabled: catalog, switched_on, switched_off, retired.
	reason string
	// bulkID is the ID of a bulk operation that every event of it carries (Q-API-361).
	bulkID string
	// accountRemoved marks a write of the reconcile that removes the account (Q-REPO-377).
	accountRemoved bool
	// level is the level an absent member of the reconcile's create takes instead of the installation's default (a preset's
	// internal, Q-REPO-388); empty for every other write.
	level string
	// clients marks the write of the switch "ClamAV definition updates" (R-REPO-075): repository.updated names the member clients
	// among its changes, and the write raises config_version even where the level stays.
	clients bool
	// account marks a write of quader migrate that applies a declared account (R-REPO-077): repository.updated carries it, and the
	// write raises config_version and invalidates as an account write does, even where the document stays.
	account *accountChange
}

// principalID returns the actor id when it is a uuid and "" otherwise (a break-glass
// or admin-cli actor has none).
func (c Caller) principalID() string { return principal.IDOrEmpty(c.Actor.ID) }

// Stored is a repository as the management API returns it: the read model, the
// full document and the warnings of the write that produced it.
type Stored struct {
	Repository Repository
	Document   Document
	Warnings   []Warning
	// Terms is the latest confirmation of the terms a remote's provider attaches to its upstream (R-REPO-062), nil without one. The read
	// of one repository and the answer of its write carry it, a list does not.
	Terms *TermsConfirmation
}

// Precondition is the If-Match of an update (R-REPO-011): either a config_version
// or the explicit blind write "*". The zero value is invalid; the handler answers
// 428 precondition_required before it calls the service.
type Precondition struct {
	Version int64
	Any     bool
}

// MatchVersion requires the stored config_version to equal v.
func MatchVersion(v int64) Precondition { return Precondition{Version: v} }

// MatchAny is If-Match: *, which passes for a repository that exists.
func MatchAny() Precondition { return Precondition{Any: true} }

// stale is the 412 of a mismatching config_version (R-REPO-011).
func stale(current int64) error { return errs.Stale("The repository", current) }

// Create implements R-REPO-009: validate, then write the row, the audit event and
// the change-log row in one transaction. The repository is created in project.
// Create is never an upsert: a key that is taken in the project, also by a
// repository being deleted, answers 409 already_exists.
func (s *Service) Create(ctx context.Context, c Caller, project string, body []byte) (Stored, error) {
	var out Stored
	err := s.WithShadowing(ctx, c, func(c Caller) error {
		ctx, give, err := HoldCreate(body)(ctx)
		if err != nil {
			return err
		}
		defer give()
		return s.run.InTx(ctx, func(tx meta.Tx) error {
			var err error
			out, err = s.CreateTx(ctx, tx, c, project, body)
			return err
		})
	})
	if err != nil {
		return Stored{}, err
	}
	return out, nil
}

// CreateTx is Create in a transaction the caller owns: the management API runs it
// inside the transaction of an Idempotency-Key (R-API-014), so the stored outcome
// and the repository commit together. A validation failure is returned before
// anything is written. ctx carries what [HoldCreate] reserved before the
// transaction opened; without it the creation of a repository whose key is made
// in a place of its own fails.
func (s *Service) CreateTx(ctx context.Context, tx meta.Tx, c Caller, project string, body []byte) (Stored, error) {
	d, err := DecodeDocument(body)
	if err != nil {
		return Stored{}, err
	}
	return s.createTx(ctx, tx, c, project, d, "")
}

// createTx creates the repository of d in project. kind is the kind of a well-known repository the reconcile creates, with its row
// of upstream_repository; nothing else is created in the project upstream (R-REPO-069: 409 managed_by_product).
func (s *Service) createTx(ctx context.Context, tx meta.Tx, c Caller, project string, d Document, kind wellknown.Kind) (Stored, error) {
	if wellknown.IsProject(project) && (!c.product.on || kind == "") {
		return Stored{}, managedByProduct("Nothing is created in the project upstream: its repositories are the ones Quader declares.")
	}
	v, terms, err := s.createRules(c, project, &d)
	if err != nil {
		return Stored{}, err
	}
	qs, err := queries(tx)
	if err != nil {
		return Stored{}, err
	}
	projectID, projectLevel, err := lockForCreate(ctx, tx, qs, project, d.Class)
	if err != nil {
		return Stored{}, err
	}
	levels, err := s.resolveLevels(ctx, qs, v, c, projectLevel, nil, &d)
	if err != nil {
		return Stored{}, err
	}
	// >>> M2 virtual
	rel, err := s.resolveVirtual(ctx, tx, qs, nil, v, project, 0, &d, nil)
	if err != nil {
		return Stored{}, err
	}
	// <<< M2 virtual
	if err := s.checkInTx(ctx, qs, v, project, nil, &d); err != nil {
		return Stored{}, err
	}
	if err := v.err(); err != nil {
		return Stored{}, err
	}
	cfg, err := d.marshalConfig()
	if err != nil {
		return Stored{}, err
	}
	rows, err := qs.InsertRepository(ctx, q.InsertRepositoryParams{
		Key: d.Key, Format: d.Format, Class: string(d.Class), Config: string(cfg), ProjectID: projectID, Actor: c.principalID(),
		VisibilityArtifacts: levels.Artifacts, VisibilityWiki: levels.Wiki,
	})
	if err != nil {
		return Stored{}, err
	}
	if len(rows) == 0 {
		return Stored{}, errs.E(errs.Conflict, errs.CodeAlreadyExists,
			"The project "+strconv.Quote(project)+" has a repository with the key "+strconv.Quote(d.Key)+", or one that is still being deleted; a key stays taken until the deletion job completes.")
	}
	if err := CheckProjectLimit(ctx, qs, projectID, ""); err != nil {
		return Stored{}, err
	}
	if err := managed.MarkTx(ctx, qs, managed.Repository(strconv.FormatInt(rows[0].ID, 10))); err != nil {
		return Stored{}, err
	}
	if d.Class == Remote {
		tx.SetValue(createdKey{rows[0].ID}, true)
		if err := s.writeSecrets(ctx, tx, rows[0].ID, d.pending); err != nil {
			return Stored{}, err
		}
		if err := s.startCeiling(ctx, tx, qs, c, rows[0].ID, qname.Repo{Project: project, Key: d.Key}, nil, d); err != nil {
			return Stored{}, err
		}
	}
	if kind != "" {
		if err := qs.InsertUpstreamRepository(ctx, q.InsertUpstreamRepositoryParams{RepositoryID: rows[0].ID, Kind: string(kind)}); err != nil {
			return Stored{}, err
		}
	}
	// >>> M2 virtual
	if rel != nil {
		if _, err := s.saveVirtual(ctx, tx, qs, rows[0], rel, nil); err != nil {
			return Stored{}, err
		}
		// A new virtual repository puts its local members in front of its remote members (R-REPO-048, Q-REPO-502).
		if err := s.shadowAfter(ctx, tx, qs, c, createBaseline(c, d.Class, rel), rows[0].ID); err != nil {
			return Stored{}, err
		}
	}
	// <<< M2 virtual
	if err := s.createBastions(ctx, tx, qs, c, rows[0], project, d.Bastions); err != nil {
		return Stored{}, err
	}
	out, err := s.stored(ctx, qs, rows[0], project, v.warnings)
	if err != nil {
		return Stored{}, err
	}
	// The rows a format's data port adds in the creating transaction (Q-REPO-273): a Debian repository's first signing key.
	if err := runCreateHooks(ctx, tx, CreatedRepo{ID: rows[0].ID, Name: qname.Repo{Project: project, Key: d.Key}, Format: d.Format}, string(d.Class)); err != nil {
		return Stored{}, err
	}
	if err := s.recordAndNotify(ctx, tx, c, EventCreated, out.Repository, createDetails(out.Repository, &d), strings.TrimPrefix(EventCreated, "repository.")); err != nil {
		return Stored{}, err
	}
	if err := s.writeSections(ctx, tx, c, out.Repository, d.sections); err != nil {
		return Stored{}, err
	}
	if err := s.recordTerms(ctx, tx, qs, c, &out, terms); err != nil {
		return Stored{}, err
	}
	// >>> M2 virtual
	if err := s.virtualSaved(ctx, tx, rows[0], out.Repository, rel != nil && len(rel.pins) > 0, rel, nil); err != nil {
		return Stored{}, err
	}
	// <<< M2 virtual
	return out, nil
}

// createRules runs the rules of a create that need no database: the document's validation, the system-only formats, the project of
// the address, a remote's write rules, its provider's terms (R-REPO-062) and the vulnerability blocks. A field error is collected in
// the returned validation; a refusal of its own is the error.
func (s *Service) createRules(c Caller, project string, d *Document) (*validation, *termsUse, error) {
	info, v := validate(s.cat, d, true)
	if info.SystemOnly && !c.product.on {
		// Only the product declares a repository of a system-only format (R-CLAMAV-001, ADR-225).
		v.add("/format", errs.ReasonSystemOnly, fmt.Sprintf("the %s format has one repository, which Quader declares in the project upstream", info.ID))
	}
	if d.Project != "" && d.Project != project {
		v.add("/project", errs.ReasonFixedValue, "the project is the one of the address; a repository changes it only by a move")
	}
	d.Project = project
	remoteWriteRules(v, c, nil, d)
	terms, err := s.checkTerms(c, nil, d)
	if err != nil {
		return nil, nil, err
	}
	// A create is checked against the defaults (Q-VULN-69): otherwise deleting and re-creating a repository would lift
	// the blocks an Owner may not lift by an update. A document with field errors answers those, as it does before the rule of the levels:
	// its key may be none.
	if len(v.fields) > 0 {
		return v, terms, nil
	}
	if err := restrictedVulnerabilities(c, &Document{}, d); err != nil {
		return nil, nil, err
	}
	return v, terms, nil
}

// Get implements R-REPO-010: the stored document, read from PostgreSQL. A
// repository being deleted is returned with Lifecycle Deleting; the handler shows
// it only to holders of repositories:read-config.
func (s *Service) Get(ctx context.Context, name qname.Repo) (Stored, error) {
	var out Stored
	err := s.run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err := qs.GetRepositoryByName(ctx, q.GetRepositoryByNameParams{Project: name.Project, Key: name.Key})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return notFound(name)
		}
		out, err = s.stored(ctx, qs, rows[0], name.Project, nil)
		return err
	})
	if err != nil {
		return Stored{}, err
	}
	return out, nil
}

// Replace implements PUT of R-REPO-011: the body is a complete document and
// omitted settings revert to their defaults. Key, class and format must equal the
// stored ones (422 validation_failed with the field code immutable otherwise).
func (s *Service) Replace(ctx context.Context, c Caller, name qname.Repo, pre Precondition, body []byte) (Stored, error) {
	if wellknown.IsProject(name.Project) {
		// The document of a well-known repository is not the caller's to replace (R-REPO-069, Q-REPO-386).
		return Stored{}, managedByProduct("The document of a repository of the project upstream is the product's: change what an administrator may change with a merge patch or the operations of /api/v1/upstream-repositories.")
	}
	return s.update(ctx, c, name, pre, func(Document) (Document, error) { return DecodeDocument(body) })
}

// Patcher applies a client's patch to the stored document: the current document
// as JSON in, the patched document as JSON out. The management API passes its
// RFC 7396 merge (Q-API-157), so the service owns the row lock and the version
// precondition and the API owns how a patch reads.
type Patcher func(current []byte) ([]byte, error)

// Patch implements PATCH of R-REPO-011: apply is the client's patch, run on the
// stored document under the row lock. The result is read strictly like a
// document of a PUT, so a patch cannot introduce an unknown member.
func (s *Service) Patch(ctx context.Context, c Caller, name qname.Repo, pre Precondition, apply Patcher) (Stored, error) {
	return s.update(ctx, c, name, pre, func(cur Document) (Document, error) { return patchedDocument(cur, apply) })
}

// patchedDocument is the document apply makes of cur, read strictly like a document of a PUT.
func patchedDocument(cur Document, apply Patcher) (Document, error) {
	// A patch merges into the members of an object: a new value without a version must not meet the stored one's (R-REPO-033).
	unversioned := cur
	var err error
	if unversioned.Remote, err = withoutSecretVersions(cur.Remote); err != nil {
		return Document{}, err
	}
	base, err := json.Marshal(unversioned)
	if err != nil {
		return Document{}, err
	}
	merged, err := apply(base)
	if err != nil {
		return Document{}, err
	}
	d, err := DecodeDocument(merged)
	if err != nil {
		return Document{}, err
	}
	if err := keepNoLimit(&d, cur); err != nil {
		return Document{}, err
	}
	return d, nil
}

// keepNoLimit writes the limits a patch took out of a remote's as null: no largest file but the installation's (R-REPO-040), no pace
// (R-REPO-3270). A merge patch says null by removing the member (R-API-013), and a missing one is a default: the format's largest file,
// the pace of the preset on the upstream's host. A patch that removes the limits as a whole asks for their defaults and gets them.
func keepNoLimit(d *Document, cur Document) error {
	limits := objectMembers(objectMembers(d.Remote)["limits"])
	if limits == nil {
		return nil
	}
	before := objectMembers(objectMembers(cur.Remote)["limits"])
	taken := false
	for _, k := range []string{"maxArtifactBytes", "maxUpstreamRequestsPerMinute"} { // the members whose null differs from their absence (present)
		_, had := before[k]
		if _, has := limits[k]; had && !has {
			limits[k], taken = json.RawMessage("null"), true
		}
	}
	if !taken {
		return nil
	}
	return setRemote(d, map[string]any{"limits": limits})
}

func (s *Service) update(ctx context.Context, c Caller, name qname.Repo, pre Precondition,
	build func(cur Document) (Document, error),
) (Stored, error) {
	var out Stored
	err := s.WithShadowing(ctx, c, func(c Caller) error {
		return s.run.InTx(ctx, func(tx meta.Tx) error {
			var err error
			out, err = s.updateTx(ctx, tx, c, name, pre, build)
			return err
		})
	})
	if err != nil {
		return Stored{}, err
	}
	return out, nil
}

// updateTx is the update of R-REPO-011 in a transaction the caller owns: the product's writes of the project upstream run several
// in one transaction (the reconcile, a bulk operation, Q-API-361) and add the rows of upstream_repository to it.
func (s *Service) updateTx(ctx context.Context, tx meta.Tx, c Caller, name qname.Repo, pre Precondition,
	build func(cur Document) (Document, error),
) (Stored, error) {
	return s.updateHeldTx(ctx, tx, nil, c, name, pre, build)
}

// updateHeldTx is updateTx; held has the locks for an entry of a batch.
func (s *Service) updateHeldTx(ctx context.Context, tx meta.Tx, held *heldLocks, c Caller, name qname.Repo, pre Precondition,
	build func(cur Document) (Document, error),
) (Stored, error) {
	if !pre.Any && pre.Version < 1 {
		return Stored{}, errors.New("repository: an update needs a precondition")
	}
	qs, err := queries(tx)
	if err != nil {
		return Stored{}, err
	}
	row, projectLevel, err := s.lockForWrite(ctx, tx, qs, held, c, name, pre)
	if err != nil {
		return Stored{}, err
	}
	cur, curRel, err := s.document(ctx, qs, row, name.Project)
	if err != nil {
		return Stored{}, fmt.Errorf("repository: stored document of %q: %w", name, err)
	}
	before, _ := toRepository(row, name.Project, s.cat)
	nd, v, rel, err := s.updatedDocument(ctx, tx, qs, held, c, row.ID, name.Project, projectLevel, &cur, build)
	if err != nil {
		return Stored{}, err
	}
	terms, err := s.checkTerms(c, &cur, &nd)
	if err != nil {
		return Stored{}, err
	}
	bastionIDs, err := allowedBastions(ctx, qs, row.ProjectID.String(), nd.Bastions)
	if err != nil {
		return Stored{}, err
	}
	if err := c.askIfWider(ctx, &cur, &nd); err != nil {
		return Stored{}, err
	}
	newCfg, err := nd.marshalConfig()
	if err != nil {
		return Stored{}, err
	}
	changes, err := updateChanges(&cur, &nd)
	if err != nil {
		return Stored{}, err
	}
	if c.product.clients {
		changes = append(changes, "clients")
		sort.Strings(changes)
	}
	if c.product.account != nil && !slices.Contains(changes, "remote") {
		changes = append(changes, "remote")
		sort.Strings(changes)
	}
	// A pipeline's write marks the repository also when it changes nothing: its code declares it (R-TFP-013).
	if err := managed.MarkTx(ctx, qs, managed.Repository(strconv.FormatInt(row.ID, 10))); err != nil {
		return Stored{}, err
	}
	if len(changes) == 0 {
		return s.stored(ctx, qs, row, name.Project, v.warnings) // nothing to write: same version, no event
	}
	// The shadowing check compares the routing before the write with the routing after it (R-REPO-048, Q-REPO-502).
	shadowBase, err := s.shadowBaseline(ctx, tx, qs, c, before.Class, changes, row.ID, s.widerScope(&cur, &nd),
		!nd.Disabled && anotherAddress(&cur, &nd))
	if err != nil {
		return Stored{}, err
	}
	updated, err := qs.UpdateRepositoryConfig(ctx, q.UpdateRepositoryConfigParams{
		ID: row.ID, Version: row.ConfigVersion, Config: string(newCfg), Actor: c.principalID(), Serves: changesServing(changes),
		VisibilityArtifacts: nd.Visibility.Artifacts, VisibilityWiki: nd.Visibility.Wiki,
	})
	if err != nil {
		return Stored{}, err
	}
	if len(updated) == 0 {
		return Stored{}, errors.New("repository: the update matched no row although the row was locked")
	}
	if err := s.writeBastions(ctx, tx, c, before, cur.Bastions, nd.Bastions, bastionIDs); err != nil {
		return Stored{}, err
	}
	if nd.Class == Remote {
		if nd.replaced, err = s.remoteUpdated(ctx, tx, qs, c, row.ID, cur, nd, before); err != nil {
			return Stored{}, err
		}
	}
	// >>> M2 virtual
	pinsChanged := false
	if rel != nil {
		if pinsChanged, err = s.saveVirtual(ctx, tx, qs, row, rel, curRel); err != nil {
			return Stored{}, err
		}
	}
	if err := s.shadowAfter(ctx, tx, qs, c, shadowBase, row.ID); err != nil {
		return Stored{}, err
	}
	// <<< M2 virtual
	out, err := s.stored(ctx, qs, updated[0], name.Project, v.warnings)
	if err != nil {
		return Stored{}, err
	}
	if err := s.recordUpdate(ctx, tx, c, out.Repository, changes, &cur, &nd, curRel, rel); err != nil {
		return Stored{}, err
	}
	if err := s.recordTerms(ctx, tx, qs, c, &out, terms); err != nil {
		return Stored{}, err
	}
	if err := s.updatedHooks(ctx, tx, qs, c, row, before, out.Repository); err != nil {
		return Stored{}, err
	}
	// >>> M2 virtual
	if err := s.virtualSaved(ctx, tx, row, out.Repository, pinsChanged, rel, curRel); err != nil {
		return Stored{}, err
	}
	// <<< M2 virtual
	return out, nil
}

// updatedHooks runs, in the update's transaction, what follows a changed document: the names of a claim holder whose claims begin or
// end to make names internal, and the hooks of the other areas.
func (s *Service) updatedHooks(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, row q.Repository, before, after Repository) error {
	if err := s.reevaluateHolder(ctx, tx, qs, row, before, after); err != nil {
		return err
	}
	if s.hooks == nil {
		return nil
	}
	return s.hooks.OnUpdated(ctx, tx, c, before, after)
}

// lockForUpdate locks the repository an update writes and returns its row and its project's level. The project is locked FOR
// SHARE before the repository, as a create does and as the lowering of a project's level orders its locks: a repository is never
// written above a level that is being lowered (R-AUTHZ-033 rule 3, Q-AUTHZ-282). A repository being deleted answers 409, and a
// version precondition that does not hold answers stale.
func (s *Service) lockForUpdate(ctx context.Context, tx meta.Tx, qs *q.Queries, held *heldLocks, name qname.Repo, pre Precondition) (q.Repository, string, error) {
	shares, err := shareProject(ctx, qs, name.Project)
	if err != nil {
		return q.Repository{}, "", err
	}
	rows, err := lockRow(ctx, tx, qs, held, name, nil)
	if err != nil {
		return q.Repository{}, "", err
	}
	if len(rows) == 0 || len(shares) == 0 {
		return q.Repository{}, "", notFound(name)
	}
	row := rows[0]
	if Lifecycle(row.Lifecycle) == Deleting {
		return q.Repository{}, "", errs.E(errs.Conflict, errs.CodeConflict, "the repository is being deleted")
	}
	if !pre.Any && pre.Version != row.ConfigVersion {
		return q.Repository{}, "", stale(row.ConfigVersion)
	}
	return row, shares[0].Visibility, nil
}

// updatedDocument builds the document an update stores from the stored one, cur, and checks it: the identity stays as stored,
// the levels are resolved against the project's level (R-AUTHZ-033), the rules of a restricted caller hold, and the rows of a
// virtual repository are resolved. It returns the document, the validation with its warnings and those rows, nil for another
// class; a document that does not validate answers the validation's error.
func (s *Service) updatedDocument(ctx context.Context, tx meta.Tx, qs *q.Queries, held *heldLocks, c Caller, id int64, project, projectLevel string, cur *Document,
	build func(cur Document) (Document, error),
) (Document, *validation, *virtualRel, error) {
	nd, err := build(*cur)
	if err != nil {
		return Document{}, nil, nil, err
	}
	var managed []errs.FieldError
	if wellknown.IsProject(project) {
		if managed, err = s.managedMembers(ctx, qs, c, id, cur, &nd); err != nil {
			return Document{}, nil, nil, err
		}
	}
	nd, v := s.checkUpdate(*cur, nd)
	if wellknown.IsProject(project) {
		v.fields = append(v.fields, managed...)
	}
	levels, err := s.resolveLevels(ctx, qs, v, c, projectLevel, &cur.Visibility, &nd)
	if err != nil {
		return Document{}, nil, nil, err
	}
	nd.Visibility = levels
	remoteWriteRules(v, c, cur, &nd)
	if err := restrictedVulnerabilities(c, cur, &nd); err != nil {
		return Document{}, nil, nil, err
	}
	// >>> M2 virtual
	rel, err := s.resolveVirtual(ctx, tx, qs, held, v, project, id, &nd, cur)
	if err != nil {
		return Document{}, nil, nil, err
	}
	// <<< M2 virtual
	if err := s.checkDebKeysKept(ctx, qs, v, id, cur, &nd); err != nil {
		return Document{}, nil, nil, err
	}
	if err := s.checkInTx(ctx, qs, v, project, cur, &nd); err != nil {
		return Document{}, nil, nil, err
	}
	if err := warnReservationsInert(ctx, qs, v, id, cur, &nd); err != nil {
		return Document{}, nil, nil, err
	}
	if err := warnClaimsOverlap(ctx, qs, v, id, cur, &nd); err != nil {
		return Document{}, nil, nil, err
	}
	if err := v.err(); err != nil {
		return Document{}, nil, nil, err
	}
	return nd, v, rel, nil
}

// updateChanges lists the members an update changes, sorted. What changed is read from the complete documents, the rows of a
// virtual repository included, since the stored configuration lacks them; a new secret value counts as a change of remote,
// and new levels as a change of visibility, which are columns of the row.
func updateChanges(cur, nd *Document) ([]string, error) {
	newFull, err := nd.marshalFull()
	if err != nil {
		return nil, err
	}
	oldFull, err := cur.marshalFull()
	if err != nil {
		return nil, err
	}
	changes := changedMembers(oldFull, newFull)
	changes = withSecretChange(changes, *nd)
	if nd.Visibility != cur.Visibility {
		changes = append(changes, "visibility")
		sort.Strings(changes)
	}
	if bastionsChanged(cur, nd) {
		changes = append(changes, "bastions")
		sort.Strings(changes)
	}
	return changes, nil
}

// checkUpdate puts the stored identity back into the new document, collecting
// immutable violations for the members the caller changed, and validates
// the rest in the same pass (R-REPO-008).
func (s *Service) checkUpdate(cur, nd Document) (Document, *validation) {
	var imm []errs.FieldError
	for _, f := range []struct {
		ptr       string
		got, want string
	}{{"/project", nd.Project, cur.Project}, {"/key", nd.Key, cur.Key}, {"/class", string(nd.Class), string(cur.Class)}, {"/format", nd.Format, cur.Format}} {
		if f.got != "" && f.got != f.want { // an omitted identity member means "unchanged"
			imm = append(imm, errs.InvalidValue(f.ptr, errs.ReasonFixedValue, "project, key, class and format are fixed at creation; the project changes only by a move"))
		}
	}
	nd.Project, nd.Key, nd.Class, nd.Format = cur.Project, cur.Key, cur.Class, cur.Format
	nd.keysStand = sameArchiveKeys(&cur, &nd)
	nd.keptVersions = secretVersions(cur.Remote)
	_, v := validate(s.cat, &nd, false)
	v.fields = append(imm, v.fields...)
	return nd, v
}

// changedMembers lists the top-level members whose value differs between two
// stored configurations, sorted.
func changedMembers(a, b []byte) []string {
	var ma, mb map[string]json.RawMessage
	_ = json.Unmarshal(a, &ma)
	_ = json.Unmarshal(b, &mb)
	set := map[string]bool{}
	for k, v := range ma {
		if w, ok := mb[k]; !ok || string(w) != string(v) {
			set[k] = true
		}
	}
	for k := range mb {
		if _, ok := ma[k]; !ok {
			set[k] = true
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// stored renders a row as the management API shows it. The members, the deploy
// target and the pin rules of a virtual repository are read from their rows
// through qs (M2 virtual), and so are the facts of a repository of the project
// upstream.
func (s *Service) stored(ctx context.Context, qs *q.Queries, row q.Repository, project string, warnings []Warning) (Stored, error) {
	var rel *virtualRel
	var effective []EffectiveMember
	if Class(row.Class) == Virtual {
		rels, err := loadVirtualRels(ctx, qs, []int64{row.ID})
		if err != nil {
			return Stored{}, err
		}
		rel = rels[row.ID]
		if effective, err = effectiveMembers(ctx, qs, row.ID); err != nil {
			return Stored{}, err
		}
	}
	var facts map[int64]q.UpstreamRepository
	if wellknown.IsProject(project) {
		var err error
		if facts, err = upstreamFactsOf(ctx, qs, row.ID); err != nil {
			return Stored{}, err
		}
	}
	bastions, err := loadBastions(ctx, qs, row.ID)
	if err != nil {
		return Stored{}, err
	}
	out, err := s.storedRel(row, project, rel, facts, warnings)
	out.Document.Bastions = orNone(bastions[row.ID])
	if out.Document.Virtual != nil {
		out.Document.Virtual.EffectiveMembers = effective
	}
	if err == nil && Class(row.Class) == Remote {
		out.Terms, err = termsConfirmation(ctx, qs, row.ID)
	}
	return out, err
}

func (s *Service) storedRel(row q.Repository, project string, rel *virtualRel, facts map[int64]q.UpstreamRepository, warnings []Warning) (Stored, error) {
	r, err := toRepository(row, project, s.cat)
	if err != nil {
		s.log.Warn("repository: stored configuration does not load", "name", r.Name.String(), "error", err)
	}
	withUpstream(&r, facts)
	d, derr := toDocument(row, s.cat)
	if derr != nil {
		return Stored{}, fmt.Errorf("repository: stored document of %q: %w", r.Name.String(), derr)
	}
	d.Project = project
	d.renderVirtual(rel)
	if r.virt != nil && d.Virtual != nil {
		r.virt.settings = d.Virtual.clone()
	}
	return Stored{Repository: r, Document: d, Warnings: warnings}, nil
}

// document reads the stored document of a row with the rows of its virtual
// section, and those rows as they are (nil for another class).
func (s *Service) document(ctx context.Context, qs *q.Queries, row q.Repository, project string) (Document, *virtualRel, error) {
	var rel *virtualRel
	if Class(row.Class) == Virtual {
		rels, err := loadVirtualRels(ctx, qs, []int64{row.ID})
		if err != nil {
			return Document{}, nil, err
		}
		rel = rels[row.ID]
	}
	d, err := toDocument(row, s.cat)
	if err != nil {
		return Document{}, nil, err
	}
	d.Project = project
	d.renderVirtual(rel)
	bastions, err := loadBastions(ctx, qs, row.ID)
	d.Bastions = orNone(bastions[row.ID])
	return d, rel, err
}

// changePayload is the payload of a repo_config change: the repository id and the
// config_version the write left, never a grant (R-REPO-008). A write that leaves the
// version, as one of a delivery rule does, sends the version it found. A cache keyed by
// the version drops only the entries of older versions (Q-NUGET-94); the version says
// which of them are gone, never that nothing changed.
type changePayload struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Op      string `json:"op"`
	Version int64  `json:"version"`
}

// The ops of a repo_config change that end a repository: the first transaction of a
// deletion and the removal of the row (R-REPO-013). The other ops are the event names
// without "repository.", such as "created" and "updated".
const (
	ChangeOpDeleting = "deleting"
	ChangeOpDeleted  = "deleted"
)

// ChangeEviction reads a repo_config payload (a changePayload, R-REPO-008) for a cache keyed by
// the repository id and its config_version: the repository, and which of its configuration
// versions the change has made gone. A replica applies every change twice, at once and again
// with the change-log poll (R-ARCH-018), so an entry of the version the change produced must
// survive both. older reports true for the versions below the one the change left, and for every
// version on a deletion, whatever version it carries. ok is false for a payload that does not
// name a repository, or, where it is no deletion, a version: the cache answers it by flushing
// (Q-NUGET-94).
func ChangeEviction(payload json.RawMessage) (id int64, older func(version int64) bool, ok bool) {
	var p changePayload
	if json.Unmarshal(payload, &p) != nil {
		return 0, nil, false
	}
	id, err := strconv.ParseInt(p.ID, 10, 64)
	if err != nil {
		return 0, nil, false
	}
	if p.Op == ChangeOpDeleting || p.Op == ChangeOpDeleted {
		return id, func(int64) bool { return true }, true
	}
	if p.Version <= 0 {
		return 0, nil, false
	}
	return id, func(v int64) bool { return v < p.Version }, true
}

// eventDetails is the data of the repository.* events (R-OPS-016). Project is the
// key of the repository's project, absent for a repository of none (R-AUTHZ-026), as
// the events of a project service account carry it.
type eventDetails struct {
	Class   Class    `json:"class"`
	Format  string   `json:"format"`
	Changes []string `json:"changes"`
	Phase   string   `json:"phase,omitempty"`
	Project string   `json:"project,omitempty"`
	// Block is "lifted" when the write weakens the member `vulnerabilities` and so may lift download blocks of the
	// repository, and Weakened names the members (R-VULN-002, Q-VULN-69): one audit filter finds every such write.
	Block    string   `json:"block,omitempty"`
	Weakened []string `json:"weakened,omitempty"`
	// Reason, BulkID and AccountRemoved are those of a write of the product in the project upstream (R-REPO-067, R-REPO-068,
	// Q-API-361): catalog, switched_on, switched_off or retired; the bulk operation's ID; the account the reconcile removed.
	Reason         string `json:"reason,omitempty"`
	BulkID         string `json:"bulkId,omitempty"`
	AccountRemoved bool   `json:"accountRemoved,omitempty"`
	// Account is where the account of a well-known repository comes from after a write of quader migrate that applies
	// repositories.upstream_accounts, and its authMode (R-REPO-077); never a value or a digest of one.
	Account *accountChange `json:"account,omitempty"`
	// MembersAdded are the qualified names of the repositories an update added to a virtual repository, at most [audit.MaxArrayItems] of
	// them: what a Bastion keeps about its callers then goes (bastion.md R-BAS-015).
	MembersAdded []string `json:"membersAdded,omitempty"`
	// AnotherAddress says that an update gave a remote another upstream address, all a Bastion's feed reads of it: a change of the section
	// remote that leaves the address, a secret sent again among them, ends nothing a Bastion keeps about its callers (R-BAS-015).
	AnotherAddress bool `json:"anotherAddress,omitempty"`
	// Upstream names the servers of that change, and the server of a remote that was created.
	Upstream *upstreamChange `json:"upstream,omitempty"`
}

// membersAdded lists the members next has and cur lacks, compared by repository ID, so another order of the same members adds none. Both
// are nil for a repository of another class.
func membersAdded(project string, cur, next *virtualRel) []string {
	if cur == nil || next == nil {
		return nil
	}
	added := lostRefs(project, next.members, cur.members)
	var out []string
	for _, m := range added[:min(len(added), audit.MaxArrayItems)] {
		out = append(out, m.Key)
	}
	return out
}

// withSecretChange adds "remote" to the changes of a write that sends a new secret value. A new secret value reads like the old
// one ({"set": true}); it is still a change, and it moves config_version so that the clients built with the old value are
// replaced.
func withSecretChange(changes []string, nd Document) []string {
	if hasSecretWrites(nd.pending) && !slices.Contains(changes, "remote") {
		changes = append(changes, "remote")
		sort.Strings(changes)
	}
	return changes
}

// updateDetails is the audit details of an update: what changed, the server of a remote that has another upstream address, and, for a write that
// weakens the member `vulnerabilities`, `block: lifted` (Q-VULN-69).
func updateDetails(r Repository, changes []string, cur, nd *Document) eventDetails {
	d := eventDetails{
		Class: r.Class, Format: r.Format, Changes: changes, Project: r.Name.Project, AnotherAddress: anotherAddress(cur, nd),
	}
	if d.AnotherAddress {
		d.Upstream = changedUpstream(cur, nd)
	}
	if weak := weakenedVulnerabilities(cur, nd); len(weak) > 0 {
		d.Block, d.Weakened = "lifted", weak
	}
	// Another distribution, or none, lifts the blocks of the advisories the repository was matched against (R-RPM-027).
	if weakenedDistribution(cur, nd) {
		d.Block = "lifted"
		d.Weakened = append(d.Weakened, "rpm.distribution")
	}
	// Switching malware.onlyChecked off may serve content the gate held or refused (R-MAL-020): the same filter finds it.
	if weakenedMalware(cur, nd) {
		d.Block = "lifted"
		d.Weakened = append(d.Weakened, "malware.onlyChecked")
	}
	// A weakening of the gate of signatures serves what it refused (R-SIG-061): the same filter finds it.
	if weakenedSignatures(cur, nd) {
		d.Block = "lifted"
		d.Weakened = append(d.Weakened, "signatures")
	}
	return d
}

// createDetails is the audit details of a created repository, with the server of a remote.
func createDetails(r Repository, d *Document) eventDetails {
	return eventDetails{
		Class: r.Class, Format: r.Format, Changes: []string{"key", "class", "format"}, Project: r.Name.Project, Upstream: createdUpstream(d),
	}
}

// recordAndNotify records the event and the change-log row of a write in the writer's transaction; r.Name.Project names the project in
// the event. repository.deleted, of either phase, carries the
// journal entry of R-AUTHZ-031: a deletion ends every access to the repository, and a restore to a point before it brings
// the repository back, which the replay disables (Q-AUTHZ-239).
func (s *Service) recordAndNotify(ctx context.Context, tx meta.Tx, c Caller, event string, r Repository,
	d eventDetails, op string,
) error {
	if d.Changes == nil {
		d.Changes = []string{}
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	ev := audit.Event{
		Type: event, Actor: c.Actor, Outcome: audit.Success, Source: c.Source,
		Subject: audit.Subject{Kind: "repository", ID: r.ID, Name: r.Name.String()}, Project: r.Name.Project, Details: raw,
	}
	if event == EventDeleted {
		ev.Journal = journalEntry(r)
	}
	if err := s.rec.RecordTx(ctx, tx, ev); err != nil {
		return err
	}
	return s.notif.Notify(tx, cluster.AreaRepoConfig, 1, changePayload{ID: r.ID, Key: r.Name.String(), Op: op, Version: r.Version})
}

// recordUpdate records repository.updated and its change-log row, repository.narrowed when the update narrowed what the
// repository serves (R-REPO-061), and repository.disabled when the update set disabled. curRel and rel are the rows of a
// virtual repository before and after, nil for another class.
func (s *Service) recordUpdate(ctx context.Context, tx meta.Tx, c Caller, r Repository, changes []string, cur, nd *Document,
	curRel, rel *virtualRel,
) error {
	details := updateDetails(r, changes, cur, nd)
	details.Reason, details.BulkID, details.AccountRemoved = c.product.reason, c.product.bulkID, c.product.accountRemoved
	details.Account = c.product.account
	details.MembersAdded = membersAdded(r.Name.Project, curRel, rel)
	if err := s.recordAndNotify(ctx, tx, c, EventUpdated, r, details, strings.TrimPrefix(EventUpdated, "repository.")); err != nil {
		return err
	}
	narrowed := s.narrowing(r, cur, nd, curRel, rel)
	// Switching the clients of upstream/clamav off narrows who reads it (R-REPO-075): journaled, so a restore keeps it off.
	narrowed.ClientsOff = c.product.clients && c.product.reason == ReasonClientsOff
	narrowed.SettingsTightened = narrowed.SettingsTightened.recorded(c, nd.replaced)
	if err := s.recordNarrowed(ctx, tx, c, r, narrowed); err != nil {
		return err
	}
	distrusted := debKeysDistrusted(cur, nd, narrowed.UpstreamKeysRemoved)
	if err := runKeysRemovedHooks(ctx, tx, CreatedRepo{ID: r.NumericID(), Name: r.Name, Format: r.Format}, distrusted); err != nil {
		return err
	}
	if cur.Disabled || !nd.Disabled {
		return nil
	}
	return s.recordDisabled(ctx, tx, c, r)
}

// recordDisabled records repository.disabled for an update that set disabled (R-REPO-004), next to repository.updated:
// the repository takes no part in resolution, download or deploy any more, and the entry keeps it disabled across a
// restore to a point before the update (R-AUTHZ-031, Q-AUTHZ-238). An update that clears disabled narrows nothing and
// records only repository.updated.
func (s *Service) recordDisabled(ctx context.Context, tx meta.Tx, c Caller, r Repository) error {
	d := map[string]any{"class": string(r.Class), "format": r.Format}
	if r.Name.Project != "" {
		d["project"] = r.Name.Project
	}
	if c.product.reason != "" {
		d["reason"] = c.product.reason
	}
	if c.product.bulkID != "" {
		d["bulkId"] = c.product.bulkID
	}
	if wellknown.IsProject(r.Name.Project) {
		// Switching a well-known repository off names the virtual repositories that list it (R-REPO-068, Q-REPO-383).
		names, total, err := listedBy(ctx, tx, r.NumericID())
		if err != nil {
			return err
		}
		d["listedBy"], d["listedByCount"] = names, total
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return s.rec.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventRepositoryDisabled, Actor: c.Actor, Outcome: audit.Success, Source: c.Source,
		Subject: audit.Subject{Kind: "repository", ID: r.ID, Name: r.Name.String()}, Project: r.Name.Project, Details: raw,
		Journal: journalEntry(r),
	})
}

// journalEntry is the journal entry of repository.disabled and repository.deleted: the repository's ID, which the replay
// acts on, and its qualified name for display (R-AUTHZ-031).
func journalEntry(r Repository) json.RawMessage {
	raw, _ := json.Marshal(map[string]string{"repositoryId": r.ID, "key": r.Name.String()}) // two strings always marshal
	return raw
}

// ListFilter selects repositories (R-REPO-012). Class and format values are
// spelled as in documents; Query matches key and description case-insensitively.
type ListFilter struct {
	Classes, Formats []string
	Query            string
	// Similar matches Query with the names that are like it (textfold.Likeness) instead of those that hold it (Q-API-7501).
	Similar bool
	// State "inactive" keeps disabled repositories. Offline and circuit-open remote
	// repositories (R-REPO-029) are inactive too once remote repositories exist.
	State string
	// Projects keeps the repositories assigned to the projects with these keys; an unknown
	// key keeps none (R-REPO-012, Q-REPO-22). Empty keeps every project.
	Projects []string
	// Visibility keeps the repositories whose artifacts level is one of these (R-API-057); empty keeps every level.
	Visibility []string
	// Names keeps the named repositories (R-API-063); empty keeps every one.
	Names []qname.Repo
	// IncludeDeleting adds repositories being deleted, for holders of
	// repositories:read-config.
	IncludeDeleting bool
	// After is the keyset cursor: the last name of the previous page, by project key
	// and key. Limit 0 means no limit.
	After qname.Repo
	Limit int
}

// ListResult is one page.
type ListResult struct {
	Items   []Stored
	HasMore bool
}

// List implements the data side of R-REPO-012, sorted by key. The caller filters
// the result through authorization (a listing contains only what the caller may
// read) and pages with a cursor; the filter here narrows by the request's
// parameters. The number of repositories of an installation is small, so the
// filter runs over one read of the table.
func (s *Service) List(ctx context.Context, f ListFilter) (ListResult, error) {
	sr, err := readSnapshot(ctx, s.run)
	if err != nil {
		return ListResult{}, err
	}
	rows, rels, projects := sr.rows, sr.rels, sr.projects
	bastions, err := loadAllBastions(ctx, s.run)
	if err != nil {
		return ListResult{}, err
	}
	matches := queryFilter(f)
	graph := graphOfRels(rels, rows)
	var res ListResult
	for _, row := range rows {
		project := projects[row.ProjectID.String()]
		if !f.After.IsZero() && !afterRepo(project, row.Key, f.After) {
			continue
		}
		if Lifecycle(row.Lifecycle) == Deleting && !f.IncludeDeleting {
			continue
		}
		if len(f.Classes) > 0 && !slices.Contains(f.Classes, row.Class) {
			continue
		}
		if len(f.Formats) > 0 && !slices.Contains(f.Formats, row.Format) {
			continue
		}
		if len(f.Projects) > 0 && !slices.Contains(f.Projects, project) {
			continue
		}
		if len(f.Visibility) > 0 && !slices.Contains(f.Visibility, row.VisibilityArtifacts) {
			continue
		}
		if len(f.Names) > 0 && !slices.Contains(f.Names, qname.Repo{Project: project, Key: row.Key}) {
			continue
		}
		st, err := s.storedRel(row, project, rels[row.ID], sr.upstream, nil)
		if err != nil {
			return ListResult{}, err
		}
		if st.Document.Virtual != nil {
			st.Document.Virtual.EffectiveMembers = graph.expand(row.ID)
		}
		st.Document.Bastions = orNone(bastions[row.ID])
		if !matches(project, row.Key, st.Document.Description) {
			continue
		}
		if f.State == "inactive" && !st.Repository.Disabled {
			continue
		}
		if f.Limit > 0 && len(res.Items) == f.Limit {
			res.HasMore = true
			break
		}
		res.Items = append(res.Items, st)
	}
	return res, nil
}

// LogicalBytes is the gross size of each of the repositories, by ID (R-REPO-012, storage.md R-STOR-049): the folded counter
// repository_usage.logical_bytes, every untrashed file in full however often the blob store keeps its content. One statement by
// primary key for the repositories of one page of the list; a repository without a counter row holds no file and is absent (0).
func (s *Service) LogicalBytes(ctx context.Context, repos []Repository) (map[string]int64, error) {
	ids := make([]int64, 0, len(repos))
	for _, r := range repos {
		ids = append(ids, r.rid)
	}
	out := make(map[string]int64, len(repos))
	if len(ids) == 0 {
		return out, nil
	}
	err := s.run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err := qs.RepositoryLogicalBytes(ctx, ids)
		for _, r := range rows {
			out[strconv.FormatInt(r.RepoID, 10)] = r.LogicalBytes
		}
		return err
	})
	return out, err
}

// queryFilter is the filter q of a list: queryMatches, or with f.Similar the likeness of <project>/<key> to it.
func queryFilter(f ListFilter) func(project, key, description string) bool {
	needle := textfold.Fold(f.Query)
	if f.Similar {
		like := textfold.NewLikeness(needle)
		return func(project, key, _ string) bool { return like.Of(project+"/"+key) > 0 }
	}
	return func(project, key, description string) bool { return queryMatches(needle, project, key, description) }
}

// queryMatches is the filter q of the list (R-REPO-012, Q-API-279): a case-insensitive substring of <project>/<key>, which
// holds the key, or of the description. needle is folded (textfold.Fold, Q-HA-511); "" matches every repository.
func queryMatches(needle, project, key, description string) bool {
	return needle == "" || strings.Contains(textfold.Fold(project+"/"+key), needle) ||
		strings.Contains(textfold.Fold(description), needle)
}

// afterRepo reports whether the repository (project, key) sorts after the cursor, byte by byte as the
// list's order is (project key, then key).
func afterRepo(project, key string, cursor qname.Repo) bool {
	if project != cursor.Project {
		return project > cursor.Project
	}
	return key > cursor.Key
}
