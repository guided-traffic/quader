package support

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The store of the support bundles (00269_support_bundles): the one door to support_bundle and support_bundle_part.

// CollectKind is the job that writes the cluster part of a bundle and waits for the others (R-OPS-027 step 3).
const CollectKind = "support-bundle-collect"

// ExpiryTask is the task that deletes the bundles past their expiry (R-OPS-019).
const ExpiryTask = "support-bundle-expiry"

// ExpirySchedule is the default schedule of ExpiryTask: daily at 04:00 UTC.
const ExpirySchedule = "0 4 * * *"

// DB is the database the store reads and writes: the request pool with the retry of internal/meta/postgres.
type DB interface {
	Read(ctx context.Context, fn func(q.DBTX) error) error
	InTx(ctx context.Context, fn func(meta.Tx) error) error
}

// Enqueuer enqueues the collection job in the creating transaction; *jobs.Queue implements it.
type Enqueuer interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
}

// Notifier writes the change of the area support in the creating transaction; *cluster.Changes implements it.
type Notifier interface {
	Notify(tx meta.Tx, area string, version int, payload any) error
}

// StoreOptions configure [NewStore].
type StoreOptions struct {
	DB DB
	// Queue and Changes are needed by Create only: a replica that serves no management API leaves them nil.
	Queue   Enqueuer
	Changes Notifier
	// Blobs holds the parts; the download reads them from it.
	Blobs Blobs
	// Recorder records the events of R-OPS-016; nil discards them.
	Recorder audit.Recorder
	// Support is the section support of the configuration; System bounds which replicas the registry shows live.
	Support config.Support
	System  config.System
	// Installation returns the installation's ID for the manifest; nil leaves it empty.
	Installation func(context.Context) string
}

// Store reads and writes the bundles.
type Store struct{ o StoreOptions }

// NewStore returns the store.
func NewStore(o StoreOptions) (*Store, error) {
	if o.DB == nil {
		return nil, errors.New("support: the store needs a database")
	}
	if o.Recorder == nil {
		o.Recorder = audit.Nop{}
	}
	return &Store{o: o}, nil
}

// Caller is who asks: the actor and source of the event.
type Caller struct {
	Actor  audit.Actor
	Source audit.Source
}

// Bundle is one bundle as the list and the read show it.
type Bundle struct {
	ID, Name, Description, State, CreatedBy string
	CreatedAt, CollectUntil, ExpiresAt      time.Time
	CompletedAt                             *time.Time
	SizeBytes                               int64
	// Include, ExpectedParts and Parts are set by Get only.
	Include       Include
	ExpectedParts []string
	Parts         []Part
}

// Part states of the part list.
const (
	PartCollected = "collected"
	PartPending   = "pending"
	PartMissing   = "missing"
)

// Part is one part of a bundle: collected, pending while the bundle collects, or missing once it ended without it.
type Part struct {
	Name        string
	State       string
	SizeBytes   int64
	SHA256      []byte
	CollectedAt *time.Time
	Items       []Item
}

// Created is the answer of Create.
type Created struct {
	Bundle Bundle
	Job    jobs.Job
}

// collectArgs are the arguments of the collection job.
type collectArgs struct {
	Bundle string `json:"bundle"`
}

// changePayload is the change of the area support.
type changePayload struct {
	Bundle string `json:"bundle"`
}

// Create writes the bundle's row with the part of every replica the registry shows live, the collection job and the change of the
// area support, with system.support_bundle_created, in one transaction (R-OPS-027 step 1).
func (s *Store) Create(ctx context.Context, c Caller, r Request) (Created, error) {
	if s.o.Queue == nil || s.o.Changes == nil {
		return Created{}, errors.New("support: this replica cannot create a bundle")
	}
	in, err := r.Resolve(s.o.Support.MaxCPUProfileSeconds)
	if err != nil {
		return Created{}, err
	}
	params, err := json.Marshal(in)
	if err != nil {
		return Created{}, err
	}
	id := uuid.Must(uuid.NewV7()).String()
	var out Created
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("support: the transaction is not one of internal/meta/postgres")
		}
		expected, err := liveParts(ctx, ptx, s.o.System)
		if err != nil {
			return err
		}
		qs := q.New(ptx)
		if err := qs.SupportBundleInsert(ctx, q.SupportBundleInsertParams{
			ID: id, Name: r.Name, Description: r.Description, Parameters: params, ExpectedParts: expected, CreatedBy: c.Actor.ID,
			CollectSecs: s.o.Support.CollectTimeout.Seconds(), RetentionDays: int32(s.o.Support.BundleRetentionDays), //nolint:gosec // at most 90
		}); err != nil {
			return err
		}
		res, err := s.o.Queue.Enqueue(ctx, tx, jobs.EnqueueSpec{
			Kind: CollectKind, Args: collectArgs{Bundle: id}, DedupKey: CollectKind + ":" + id,
			TargetKind: "support_bundle", TargetKey: id, CreatedBy: c.Actor.ID,
		})
		if err != nil {
			return err
		}
		if err := s.o.Changes.Notify(tx, cluster.AreaSupport, 1, changePayload{Bundle: id}); err != nil {
			return err
		}
		if err := s.record(ctx, tx, audit.EventSupportBundleCreated, c, id, r.Name, in); err != nil {
			return err
		}
		out.Job = res.Job
		rows, err := qs.SupportBundleGet(ctx, id)
		if err != nil || len(rows) == 0 {
			return errors.Join(err, errors.New("support: the bundle just written is not there"))
		}
		out.Bundle = bundleOf(rows[0])
		out.Bundle.Include, out.Bundle.ExpectedParts = in, expected
		return nil
	})
	if err != nil {
		return Created{}, fmt.Errorf("create the support bundle: %w", err)
	}
	return out, nil
}

// liveParts names the part of every replica the registry shows live in the transaction, sorted.
func liveParts(ctx context.Context, db q.DBTX, sys config.System) ([]string, error) {
	reps, err := cluster.ListReplicas(ctx, db, sys)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(reps))
	for _, r := range reps {
		if !r.Lost {
			out = append(out, ReplicaPart(r.Name))
		}
	}
	sort.Strings(out)
	return out, nil
}

// record writes one event of a bundle.
func (s *Store) record(ctx context.Context, tx meta.Tx, event string, c Caller, id, name string, in Include) error {
	details, err := json.Marshal(map[string]any{"bundle_id": id, "include": in})
	if err != nil {
		return err
	}
	return s.o.Recorder.RecordTx(ctx, tx, audit.Event{
		Type: event, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
		Subject: audit.Subject{Kind: "support_bundle", ID: id, Name: name}, Details: details,
	})
}

// ErrNotFound is an ID that names no bundle.
var ErrNotFound error = errs.E(errs.NotFound, errs.CodeNotFound, "No support bundle has this ID.")

// validID reports whether s is a UUID, so that a malformed ID answers 404 without a statement.
func validID(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil && len(s) == 36
}

// List returns every bundle, newest first.
func (s *Store) List(ctx context.Context) ([]Bundle, error) {
	var rows []q.SupportBundleListRow
	err := s.o.DB.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).SupportBundleList(ctx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list the support bundles: %w", err)
	}
	out := make([]Bundle, 0, len(rows))
	for _, r := range rows {
		out = append(out, Bundle{
			ID: r.ID, Name: r.Name, Description: r.Description, State: r.State, CreatedBy: r.CreatedBy,
			CreatedAt: r.CreatedAt.Time.UTC(), CollectUntil: r.CollectUntil.Time.UTC(), ExpiresAt: r.ExpiresAt.Time.UTC(),
			CompletedAt: timeOf(r.CompletedAt.Time, r.CompletedAt.Valid), SizeBytes: r.SizeBytes,
		})
	}
	return out, nil
}

// Get returns one bundle with its parameters and its part list.
func (s *Store) Get(ctx context.Context, id string) (Bundle, error) {
	if !validID(id) {
		return Bundle{}, ErrNotFound
	}
	var b Bundle
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		b, err = getBundle(ctx, q.New(db), id)
		return err
	})
	if err != nil && !errors.Is(err, ErrNotFound) {
		err = fmt.Errorf("read the support bundle: %w", err)
	}
	return b, err
}

func getBundle(ctx context.Context, qs *q.Queries, id string) (Bundle, error) {
	rows, err := qs.SupportBundleGet(ctx, id)
	if err != nil {
		return Bundle{}, err
	}
	if len(rows) == 0 {
		return Bundle{}, ErrNotFound
	}
	b := bundleOf(rows[0])
	if err := json.Unmarshal(rows[0].Parameters, &b.Include); err != nil {
		return Bundle{}, fmt.Errorf("the parameters of bundle %s: %w", id, err)
	}
	parts, err := qs.SupportBundleParts(ctx, id)
	if err != nil {
		return Bundle{}, err
	}
	b.Parts, b.SizeBytes, err = partList(b.State, rows[0].ExpectedParts, parts)
	return b, err
}

func bundleOf(r q.SupportBundleGetRow) Bundle {
	return Bundle{
		ID: r.ID, Name: r.Name, Description: r.Description, State: r.State, CreatedBy: r.CreatedBy,
		CreatedAt: r.CreatedAt.Time.UTC(), CollectUntil: r.CollectUntil.Time.UTC(), ExpiresAt: r.ExpiresAt.Time.UTC(),
		CompletedAt: timeOf(r.CompletedAt.Time, r.CompletedAt.Valid), ExpectedParts: r.ExpectedParts,
	}
}

// partList is the part cluster and every expected part, in that order, each collected, pending (while the bundle collects) or missing.
func partList(state string, expected []string, rows []q.SupportBundlePartsRow) ([]Part, int64, error) {
	have := make(map[string]q.SupportBundlePartsRow, len(rows))
	for _, r := range rows {
		have[r.Name] = r
	}
	absent := PartMissing
	if state == StateCollecting {
		absent = PartPending
	}
	var size int64
	out := make([]Part, 0, len(expected)+1)
	for _, name := range append([]string{ClusterPart}, expected...) {
		r, ok := have[name]
		if !ok {
			out = append(out, Part{Name: name, State: absent})
			continue
		}
		p := Part{Name: name, State: PartCollected, SizeBytes: r.SizeBytes, SHA256: r.BlobSha256, CollectedAt: timeOf(r.CollectedAt.Time, r.CollectedAt.Valid)}
		if err := json.Unmarshal(r.Items, &p.Items); err != nil {
			return nil, 0, fmt.Errorf("the items of part %s: %w", name, err)
		}
		size += r.SizeBytes
		out = append(out, p)
	}
	return out, size, nil
}

func timeOf(t time.Time, valid bool) *time.Time {
	if !valid {
		return nil
	}
	u := t.UTC()
	return &u
}

// Delete deletes a bundle with system.support_bundle_deleted; its parts follow, and their blobs once garbage collection finds them
// unreferenced (R-STOR-024). An unknown ID is ErrNotFound.
func (s *Store) Delete(ctx context.Context, c Caller, id string) error {
	if !validID(id) {
		return ErrNotFound
	}
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("support: the transaction is not one of internal/meta/postgres")
		}
		qs := q.New(ptx)
		b, err := getBundle(ctx, qs, id)
		if err != nil {
			return err
		}
		if _, err := qs.SupportBundleDelete(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, tx, audit.EventSupportBundleDeleted, c, id, b.Name, b.Include)
	})
	if err != nil && !errors.Is(err, ErrNotFound) {
		err = fmt.Errorf("delete the support bundle: %w", err)
	}
	return err
}

// Expire deletes the bundles whose expiry passed and returns how many (the task support-bundle-expiry); their blobs follow after the
// grace period of the garbage collection.
func (s *Store) Expire(ctx context.Context) (int, error) {
	var n int
	err := s.write(ctx, func(qs *q.Queries) error {
		ids, err := qs.SupportBundleExpire(ctx)
		n = len(ids)
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("expire the support bundles: %w", err)
	}
	return n, nil
}

// putPart links a part's blob in the commit of the blob store (blob.LinkFunc) and turns the bundle ready when it was the last part.
// It reports false when the bundle no longer collects: the part came too late, and its blob stays unreferenced for the collector.
func putPart(ctx context.Context, tx meta.Tx, id, name string, sha []byte, size int64, items []Item) (bool, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return false, errors.New("support: the transaction is not one of internal/meta/postgres")
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return false, err
	}
	qs := q.New(ptx)
	n, err := qs.SupportBundlePartUpsert(ctx, q.SupportBundlePartUpsertParams{BundleID: id, Name: name, BlobSha256: sha, SizeBytes: size, Items: raw})
	if err != nil || n == 0 {
		return false, err
	}
	_, err = qs.SupportBundleCompleteIfReady(ctx, id)
	return true, err
}

// complete turns a collecting bundle ready if every part is there. Two replicas that link the last parts at the same time each see only
// their own part in their transaction, so neither turns the bundle ready; the job's wait asks again.
func (s *Store) complete(ctx context.Context, id string) error {
	return s.write(ctx, func(qs *q.Queries) error {
		_, err := qs.SupportBundleCompleteIfReady(ctx, id)
		return err
	})
}

// finish ends a collecting bundle with a state; false when it no longer collects.
func (s *Store) finish(ctx context.Context, id, state string) (bool, error) {
	var n int64
	err := s.write(ctx, func(qs *q.Queries) (err error) {
		n, err = qs.SupportBundleFinish(ctx, q.SupportBundleFinishParams{ID: id, State: state})
		return err
	})
	return n > 0, err
}

// write runs fn in a transaction of its own.
func (s *Store) write(ctx context.Context, fn func(*q.Queries) error) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("support: the transaction is not one of internal/meta/postgres")
		}
		return fn(q.New(ptx))
	})
}

// awaiting lists the collecting bundles that wait for the part of a replica.
func (s *Store) awaiting(ctx context.Context, part string) ([]string, error) {
	var ids []string
	err := s.o.DB.Read(ctx, func(db q.DBTX) (err error) {
		ids, err = q.New(db).SupportBundleAwaiting(ctx, part)
		return err
	})
	return ids, err
}
