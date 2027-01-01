package bastionmain

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

var errNotPostgres = errors.New("bastionmain: the transaction does not come from the PostgreSQL store")

var (
	sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
	uuidPattern   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// IntakeOptions configure [NewIntake].
type IntakeOptions struct {
	// DB resolves the kinds of the principals the events name.
	DB Reader
	// Audit receives the events; nil discards them.
	Audit audit.Recorder
	// MaxBatch and MaxAge are bastions.downloads.max_batch and bastions.downloads.max_age.
	MaxBatch int
	MaxAge   time.Duration
	// Record is audit.record_downloads. Off, the intake answers and records nothing (R-BAS-016).
	Record bool
	// Events charges a batch to its registration by its events (Q-BAS-117); nil charges nothing.
	Events EventBudget
	// Unit names the unit of a reported item as the main installation's own download event names it (operations-and-observability.md
	// R-OPS-054): the package, the version and the key of the audit log's rows (R-OPS-055), "" each where the repository or its
	// format is not known here; nil names none.
	Unit func(ctx context.Context, repository, path string) (pkg, version, key string)
	// Usage stores the usage and the state a batch reports (R-LIM-045); its zero value stores neither.
	Usage UsageOptions
	// Links counts a download through a link for its publisher (storage.md R-STOR-113, R-BAS-139); nil counts none.
	Links interface{ NoteUse(id string) }
	// Spooled keeps the IDs of spooled events once (R-BAS-039, Q-BAS-546), so a spool line delivered again records nothing; nil
	// keeps none and records every event.
	Spooled SpooledIDs
	// Batches keeps the number of the last batch taken per start of a replica (Q-BAS-30161), so a batch sent again after an answer that
	// was lost counts nothing; nil keeps none and takes every batch.
	Batches meta.Runner
	// Served is the database the downloads a Bastion served from its cache move the items' statistics in (R-BAS-140); nil moves none.
	Served meta.Runner
	Now    func() time.Time
}

// details is the data of the event of one reported download: the item, the Bastion, the replica that served it, and the unit
// its item belongs to where the repository's format names one.
func (in *Intake) details(ctx context.Context, e iface.DownloadEvent, rec Recognition) json.RawMessage {
	d := map[string]any{"path": e.Path, "sha256": e.SHA256, "origin": "bastion", "bastion": rec.Bastion, "replica": e.Replica}
	if in.o.Unit != nil {
		if pkg, version, key := in.o.Unit(ctx, e.Repository, e.Path); pkg != "" {
			d["package"] = pkg
			if version != "" {
				d["version"] = version
			}
			if key != "" {
				d["unit"] = key
			}
		}
	}
	return mustJSON(d)
}

// EventBudget charges events download events of the registration bastionID and reports whether the budget
// holds them, and otherwise after how long it would (Q-BAS-117). The composition root passes a cluster limiter
// of R-ARCH-034 (bastions.downloads.events_per_second and events_burst), so the budget is the registration's
// across the replicas of the main installation.
type EventBudget func(ctx context.Context, bastionID string, events int) (ok bool, retryAfter time.Duration)

// Intake accepts the download events a Bastion served from its cache (R-BAS-016), and the usage and the state it reports with them
// (R-LIM-045).
type Intake struct {
	o IntakeOptions

	mu       sync.Mutex
	prunedAt time.Time
	// streamsPrunedAt is when this replica last dropped the numbers of replicas that fell silent.
	streamsPrunedAt time.Time
}

// NewIntake returns the intake.
func NewIntake(o IntakeOptions) *Intake {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	return &Intake{o: o}
}

// Records reports audit.record_downloads: whether the intake records the events it accepts. The handshake tells
// the Bastion, which then does not send (R-BAS-010).
func (in *Intake) Records() bool { return in.o.Record }

// Outcome says what became of a batch.
type Outcome struct {
	// Recorded events were handed to the audit writer as artifact.downloaded.
	Recorded int
	// Expired events were older than bastions.downloads.max_age, Invalid ones violated the contract of the
	// event (no repository or path, a zero time, a SHA-256 that is no digest); both count as dropped.
	Expired, Invalid int
	// Disabled is true when audit.record_downloads is off: no event was recorded.
	Disabled bool
	// UsageDropped are the usage rows and overflow rows that broke a rule of R-LIM-045 (a subject, credential or repository that does
	// not read, a time older than max_age) and were not stored.
	UsageDropped int
	// BatchRepeated is true for a batch whose number the intake took before (Q-BAS-30161): a resend after a lost answer. Its events, its
	// dropped count and its usage are not counted again.
	BatchRepeated bool
	// Repeated events were taken before: those of a repeated batch, and those with the ID of a spooled event the intake took (Q-BAS-546), a
	// spool line delivered again. They are not recorded, not counted for a link and not counted as dropped.
	Repeated int
	// Served is what the batch's report of served downloads did (R-BAS-140).
	Served ServedOutcome
}

// Accept records the events of a batch (R-BAS-016) and stores its usage and state (R-LIM-045). A batch above max_batch is refused as
// a whole (422), and so is one whose usage counts more than one bucket of a Bastion can hold (422, [boundedUsage]) and one whose
// events the registration's budget does not hold (429 with Retry-After; nothing is recorded or
// stored, the Bastion keeps the batch and sends it again, Q-BAS-117); an event whose time lies in the future is recorded at the time
// of receipt, one older than max_age or one that breaks the contract of the event is dropped and counted. A batch that reports lost
// events, or loses events here, writes one bastion.downloads.dropped with the total, so the loss is in the audit trail itself. The
// usage and the state are stored whether or not downloads are recorded, after every refusal was decided, so a batch sent again after
// a refusal is never counted twice; one sent again after an answer that was lost is not either, by its number (Q-BAS-30161). A spooled
// event whose ID the intake took before is a repeat and changes nothing (Q-BAS-546). A batch has a number or events with IDs, never
// both, and the one it has is kept by the last step that can fail, so a batch refused or failed here is taken whole when it is sent
// again. A report of
// served downloads (R-BAS-140) that breaks its contract refuses the batch (422); one with rows costs the budget one unit; it moves the
// items' statistics after every refusal was decided, whatever audit.record_downloads says, and its ID makes a resend count nothing twice.
func (in *Intake) Accept(ctx context.Context, rec Recognition, req iface.DownloadsRequest) (Outcome, error) {
	if err := req.Usage.Validate(); err != nil {
		return Outcome{}, errs.E(errs.Invalid, errs.CodeValidation, "The batch's usage breaks a rule of the interface.",
			errs.WithFields(errs.InvalidValue("/usage", errs.ReasonSyntax, err.Error())))
	}
	if err := boundedUsage(req.Usage); err != nil {
		return Outcome{}, err
	}
	if err := req.Status.Validate(); err != nil {
		return Outcome{}, errs.E(errs.Invalid, errs.CodeValidation, "The batch's status breaks a rule of the interface.",
			errs.WithFields(errs.InvalidValue("/status", errs.ReasonSyntax, err.Error())))
	}
	if err := req.ValidateNumber(); err != nil {
		return Outcome{}, errs.E(errs.Invalid, errs.CodeValidation, "The batch's number breaks a rule of the interface.",
			errs.WithFields(errs.InvalidValue("/sequence", errs.ReasonSyntax, err.Error())))
	}
	if err := validServed(req.Served); err != nil {
		return Outcome{}, err
	}
	if in.o.Record || len(req.Events) > 0 || servedCharge(req.Served) > 0 {
		if err := in.admit(ctx, rec, req); err != nil {
			return Outcome{}, err
		}
	}
	now := in.o.Now()
	if err := in.acceptStatus(ctx, rec, req.Status, now); err != nil {
		return Outcome{}, err
	}
	// The served downloads move the statistics after every refusal was decided; a batch that fails after them is sent again with the
	// report's ID, which counts nothing twice (R-BAS-140).
	served, err := in.acceptServed(ctx, rec, req.Served, now)
	if err != nil {
		return Outcome{}, err
	}
	var kinds map[string]string
	if in.o.Record {
		var err error
		if kinds, err = in.kinds(ctx, req.Events); err != nil {
			return Outcome{}, err
		}
	}
	// From here on the batch is taken, and a request that ends leaves nothing of it out.
	ctx, done := taking(ctx)
	defer done()
	events, repeated, err := in.once(ctx, req.Events, now)
	if err != nil {
		return Outcome{}, err
	}
	// The last step that can fail: a batch refused or failed before it is sent again with a number that still counts.
	fresh, err := in.takeBatch(ctx, rec, req, now)
	if err != nil {
		return Outcome{}, err
	}
	ctx, counted := taking(ctx)
	defer counted()
	if !fresh {
		return Outcome{BatchRepeated: true, Repeated: len(req.Events), Disabled: !in.o.Record, Served: served}, nil
	}
	out := Outcome{Repeated: repeated, Served: served, UsageDropped: in.acceptUsage(ctx, rec, req.Usage, now)}
	in.noteLinks(events, now)
	if !in.o.Record {
		out.Disabled = true
		return out, nil
	}
	return in.record(ctx, rec, req, events, kinds, now, out), nil
}

// once leaves out the events whose ID the ledger held before, a spool line delivered again, and the second of one ID in the batch, and
// returns the rest with the count it left out (Q-BAS-546). An event without an ID, one that is dropped anyway (it breaks its contract or
// is older than max_age) and one that changes nothing (recording off, no link) asks the ledger nothing.
func (in *Intake) once(ctx context.Context, events []iface.DownloadEvent, now time.Time) ([]iface.DownloadEvent, int, error) {
	if in.o.Spooled == nil {
		return events, 0, nil
	}
	asks := func(e iface.DownloadEvent) bool {
		return e.ID != "" && validEvent(e) && now.Sub(e.At) <= in.o.MaxAge && (in.o.Record || e.LinkID != "")
	}
	first := map[string]int{} // ID -> the index of its first event
	var ids []string
	var until []time.Time
	for i, e := range events {
		if !asks(e) {
			continue
		}
		if _, ok := first[e.ID]; ok {
			continue
		}
		first[e.ID] = i
		ids = append(ids, e.ID)
		until = append(until, keepUntil(e.At, now, in.o.MaxAge))
	}
	if len(ids) == 0 {
		return events, 0, nil
	}
	fresh, err := in.o.Spooled.Fresh(ctx, ids, until)
	if err != nil {
		return nil, 0, err
	}
	out := make([]iface.DownloadEvent, 0, len(events))
	for i, e := range events {
		if j := first[e.ID]; asks(e) && (j != i || !fresh[e.ID]) {
			continue
		}
		out = append(out, e)
	}
	return out, len(events) - len(out), nil
}

// takeBatch reports whether a batch is to be counted (Q-BAS-30161): it has no number, or its number is above the last one the intake took
// of the replica's stream. A batch taken before, whose answer was lost, is not. Where the database's answer to the commit is lost, the
// stream's row tells whether the number is this batch's. Now and then the streams silent for max_age go. A batch sent again later is taken
// as a new one: it stores nothing, since its events and rows are too old, and its loss and its expired events are told in one more
// bastion.downloads.dropped.
func (in *Intake) takeBatch(ctx context.Context, rec Recognition, req iface.DownloadsRequest, now time.Time) (bool, error) {
	if req.Sequence == 0 || in.o.Batches == nil {
		return true, nil
	}
	in.mu.Lock()
	prune := now.Sub(in.streamsPrunedAt) >= spooledPruneInterval
	if prune {
		in.streamsPrunedAt = now
	}
	in.mu.Unlock()
	var stored []string
	err := in.o.Batches.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errNotPostgres
		}
		qs := q.New(ptx)
		var err error
		stored, err = qs.BastionUsageReportTake(ctx, q.BastionUsageReportTakeParams{BastionID: rec.BastionID, Stream: req.Stream, Sequence: req.Sequence})
		if err == nil && prune {
			_, err = qs.BastionUsageReportPrune(ctx, in.o.MaxAge.Seconds())
		}
		return err
	})
	switch {
	case err != nil && !errors.Is(err, postgres.ErrOutcomeUnknown):
		return false, err
	case len(stored) == 0:
		return false, nil
	case err != nil:
		return true, in.storedBatch(ctx, rec, req, stored[0], err)
	}
	return true, nil
}

// storedBatch returns nil when the stream's row holds the number of req with the time at, the one this delivery stored, and lost, the error
// of the commit without an answer, otherwise. The time tells it from another delivery of the same batch that stored the number meanwhile.
func (in *Intake) storedBatch(ctx context.Context, rec Recognition, req iface.DownloadsRequest, at string, lost error) error {
	ctx, done := taking(ctx)
	defer done()
	own := false
	if err := in.o.Batches.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errNotPostgres
		}
		rows, err := q.New(ptx).BastionUsageReportStored(ctx, q.BastionUsageReportStoredParams{
			BastionID: rec.BastionID, Stream: req.Stream, Sequence: req.Sequence, StoredAt: at,
		})
		own = len(rows) == 1
		return err
	}); err != nil || !own {
		return lost
	}
	return nil
}

// takeWithin bounds each step of the intake that stores or counts a batch once it is taken.
const takeWithin = 15 * time.Second

// taking is the context of such a step: the values of ctx and [takeWithin], not the end of the request.
func taking(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), takeWithin)
}

// keepUntil is how long the ledger keeps a spooled event's ID: until the event is older than maxAge, when a delivery of it again is
// dropped as expired anyway. A time ahead of now counts at most maxAge ahead, so no row is kept beyond twice maxAge.
func keepUntil(at, now time.Time, maxAge time.Duration) time.Time {
	if limit := now.Add(maxAge); at.After(limit) {
		at = limit
	}
	return at.Add(maxAge)
}

// admit refuses a batch of events the intake does not take (R-BAS-016, Q-BAS-117): above max_batch, a negative count of dropped
// events, or more than the registration's budget holds.
func (in *Intake) admit(ctx context.Context, rec Recognition, req iface.DownloadsRequest) error {
	if len(req.Events) > in.o.MaxBatch {
		return errs.E(errs.Invalid, errs.CodeValidation, "The batch holds more events than bastions.downloads.max_batch allows.",
			errs.WithFields(errs.AtMost("/events", int64(in.o.MaxBatch), errs.UnitEntries)))
	}
	if req.Dropped < 0 {
		return errs.E(errs.Invalid, errs.CodeValidation, "The count of dropped events is negative.",
			errs.WithFields(errs.AtLeast("/dropped", 0, errs.UnitNumber)))
	}
	if charge := len(req.Events) + servedCharge(req.Served); in.o.Events != nil && charge > 0 {
		if ok, retry := in.o.Events(ctx, rec.BastionID, charge); !ok {
			return errs.E(errs.RateLimited, errs.CodeRateLimited,
				"The registration reported more download events than bastions.downloads.events_per_second allows; send the batch again later.",
				errs.WithRetryAfter(retry))
		}
	}
	return nil
}

// servedCharge is what a report of served downloads costs the registration's budget, in events (R-BAS-140): a report with rows or a
// loss costs one unit of the limiter (config.DownloadEventsPerUnit events), whatever its rows; one that only says the replica reported
// costs nothing. A replica sends one a minute, so the budget bounds only a Bastion that sends more.
func servedCharge(s *iface.ServedReport) int {
	if s == nil || (len(s.Rows) == 0 && s.Lost == 0) {
		return 0
	}
	return config.DownloadEventsPerUnit
}

// record writes the events of an admitted batch as artifact.downloaded, and bastion.downloads.dropped for what was lost; events are
// the batch's without its repeats, kinds the principals' kinds.
func (in *Intake) record(ctx context.Context, rec Recognition, req iface.DownloadsRequest, events []iface.DownloadEvent, kinds map[string]string,
	now time.Time, out Outcome,
) Outcome {
	for _, e := range events {
		switch {
		case !validEvent(e):
			out.Invalid++
			continue
		case now.Sub(e.At) > in.o.MaxAge:
			out.Expired++
			continue
		}
		at := e.At
		if at.After(now) {
			at = now
		}
		ev := audit.Event{
			Type: audit.EventArtifactDownloaded, Outcome: audit.Success, At: at,
			Actor:      downloadActor(e, kinds),
			Source:     audit.Source{ClientAddr: rec.CallerAddress(e.ClientAddress), UserAgent: e.UserAgent},
			Repository: e.Repository, Path: e.Path,
			Details: in.details(ctx, e, rec),
		}
		in.o.Audit.Record(ctx, ev)
		out.Recorded++
	}
	if lost := req.Dropped + out.Expired + out.Invalid; lost > 0 {
		d := map[string]any{"count": lost, "reported": req.Dropped, "expired": out.Expired, "invalid": out.Invalid, "replica": rec.Replica}
		if req.DroppedSince != nil && req.Dropped > 0 {
			d["since"] = req.DroppedSince.UTC().Format(time.RFC3339)
		}
		in.o.Audit.Record(ctx, audit.Event{
			Type: audit.EventBastionDownloadsDropped, Outcome: audit.Success,
			Actor:   BastionActor(rec),
			Subject: audit.Subject{Kind: "bastion", ID: rec.BastionID, Name: rec.Bastion},
			Details: mustJSON(d),
		})
	}
	return out
}

// noteLinks counts the downloads through links a Bastion served from its cache for the links' publishers (R-BAS-139, storage.md
// R-STOR-113), whether or not downloads are recorded: the events a Bastion sends while recording is off are those of links only. An
// event that breaks the contract, is older than max_age or names no link by an ID counts nothing.
func (in *Intake) noteLinks(events []iface.DownloadEvent, now time.Time) {
	if in.o.Links == nil {
		return
	}
	for _, e := range events {
		if e.LinkID != "" && uuidPattern.MatchString(e.LinkID) && validEvent(e) && now.Sub(e.At) <= in.o.MaxAge {
			in.o.Links.NoteUse(e.LinkID)
		}
	}
}

// validEvent reports whether the event keeps the contract of R-BAS-016: a time, a repository, a path, the
// digest of the bytes served, and no ID or a UUID in its canonical form (Q-BAS-546).
func validEvent(e iface.DownloadEvent) bool {
	return !e.At.IsZero() && e.Repository != "" && e.Path != "" && sha256Pattern.MatchString(e.SHA256) && len(e.Repository) <= 1024 &&
		(e.ID == "" || uuidPattern.MatchString(e.ID))
}

// kinds resolves the principals the batch names to their kinds, one query for the batch. A principal that no
// longer exists has no entry.
func (in *Intake) kinds(ctx context.Context, events []iface.DownloadEvent) (map[string]string, error) {
	var ids []string
	for _, e := range events {
		if uuidPattern.MatchString(e.PrincipalID) && !slices.Contains(ids, e.PrincipalID) {
			ids = append(ids, e.PrincipalID)
		}
	}
	out := map[string]string{}
	if len(ids) == 0 || in.o.DB == nil {
		return out, nil
	}
	err := in.o.DB.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).BastionPrincipalKinds(ctx, ids)
		if err != nil {
			return err
		}
		clear(out)
		for _, r := range rows {
			out[r.ID] = r.Kind
		}
		return nil
	})
	return out, err
}

// downloadActor is the actor of a download the Bastion served: the caller, by the principal and token the
// Bastion reports, or anonymous. The kind comes from the principal table; a principal that is gone was a
// user or a service account, and the event keeps its ID.
func downloadActor(e iface.DownloadEvent, kinds map[string]string) audit.Actor {
	if e.LinkID != "" {
		// A download through a link: the actor is the link by its ID, as at the main installation (R-OPS-016, R-BAS-139).
		return audit.Actor{Kind: "link", TokenID: e.LinkID, AuthMethod: "link"}
	}
	if e.PrincipalID == "" && e.TokenID == "" {
		return audit.Actor{Kind: "anonymous"}
	}
	kind := "user"
	switch kinds[e.PrincipalID] {
	case "service_account":
		kind = "service_account"
	case "ci_mapping":
		kind = "ci"
	}
	return audit.Actor{Kind: kind, ID: e.PrincipalID, TokenID: e.TokenID, AuthMethod: "bearer"}
}
