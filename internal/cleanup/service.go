package cleanup

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// The job kind of a run and the task of the dispatch (R-STOR-040, R-OPS-019).
const (
	// JobKind runs one cleanup run: queue default, one attempt (a lost worker fails the run), exclusive per run.
	JobKind = "cleanup-run"
	// TaskDispatch starts the rules whose time came, the executions whose marks are due and the runs that wait, fails the runs whose
	// worker was lost and removes the history after its retention; every minute, mutating.
	TaskDispatch = "cleanup-dispatch"
	// DispatchSchedule is the task's default schedule.
	DispatchSchedule = "* * * * *"
)

// SystemActor is the actor of what the dispatch starts and of every removal a run makes (the item store's and the format's deletion
// events name it).
var SystemActor = audit.Actor{Kind: "system", Name: "cleanup"}

// Formats answers the engine's questions about a format.
type Formats interface {
	// Known reports whether the installation has the format.
	Known(format string) bool
	// Versioned reports whether the format's unit is the package version; false: the file (generic, R-STOR-039).
	Versioned(format string) bool
	// For returns the format's part; [NoFormat] where it has none.
	For(format string) Format
}

// Remover removes files in the caller's transaction; *items.Store implements it.
type Remover interface {
	RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error
}

// Enqueuer enqueues a job in the caller's transaction (*jobs.Queue).
type Enqueuer interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
}

// Metrics are the counters of the runs; a nil func counts nothing.
type Metrics struct {
	// RunFinished counts a run by its status.
	RunFinished func(status string)
	// Removed counts removed versions (or files) and the bytes their removal frees.
	Removed func(n int, freed int64)
	// Marked sets the number of marks of the installation.
	Marked func(n int64)
}

// Options configure [New].
type Options struct {
	Runner   meta.Runner
	Recorder audit.Recorder
	// Remover returns the item store, which is built after the engine; nil while there is none (a run then fails its attempt).
	Remover func() Remover
	Repos   repository.Reader
	Formats Formats
	// Jobs returns the replica's job queue; nil on a replica without one (a trigger answers 503).
	Jobs     func() Enqueuer
	Settings func() config.Cleanup
	Metrics  Metrics
	Now      func() time.Time
	Log      *slog.Logger
	// DispatchRules bounds the due rules, and the rules with due marks, one dispatch takes; 0 means 100.
	DispatchRules int
}

// Service is the engine.
type Service struct {
	o Options
}

// New returns the engine.
func New(o Options) (*Service, error) {
	if o.Runner == nil || o.Recorder == nil || o.Repos == nil || o.Formats == nil || o.Settings == nil || o.Log == nil {
		return nil, errors.New("cleanup: the engine needs a runner, a recorder, the repositories, the formats, the settings and a logger")
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Remover == nil {
		o.Remover = func() Remover { return nil }
	}
	if o.DispatchRules == 0 {
		o.DispatchRules = 100
	}
	if o.Jobs == nil {
		o.Jobs = func() Enqueuer { return nil }
	}
	return &Service{o: o}, nil
}

// Caller is who acts, as the events and the rows name them.
type Caller struct {
	Actor       audit.Actor
	Source      audit.Source
	PrincipalID string
}

func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errors.New("cleanup: the transaction is not one of internal/meta/postgres")
	}
	return q.New(ptx), nil
}

// inTx runs fn with the queries of a transaction.
func (s *Service) inTx(ctx context.Context, fn func(tx meta.Tx, qs *q.Queries) error) error {
	return s.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		return fn(tx, qs)
	})
}

func notFound(what string) error {
	return errs.E(errs.NotFound, errs.CodeNotFound, what+" does not exist.")
}

// one parses the only document of a statement's answer; found is false for none.
func one[T any](docs []string, parse func(string) (T, error)) (T, bool, error) {
	var zero T
	if len(docs) == 0 {
		return zero, false, nil
	}
	v, err := parse(docs[0])
	return v, err == nil, err
}

// Get reads a rule of a scope (repoID 0: instance-wide) by its key.
func (s *Service) Get(ctx context.Context, repoID int64, key string) (Rule, error) {
	var r Rule
	err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		docs, err := qs.CleanupRuleGet(ctx, q.CleanupRuleGetParams{RepoID: repoID, Key: key})
		if err != nil {
			return err
		}
		var found bool
		r, found, err = one(docs, parseRule)
		if err == nil && !found {
			err = notFound("The cleanup rule " + strconv.Quote(key))
		}
		return err
	})
	return r, err
}

// RuleByID reads a rule by its id.
func (s *Service) RuleByID(ctx context.Context, id string) (Rule, bool, error) {
	var r Rule
	var found bool
	err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		docs, err := qs.CleanupRuleByID(ctx, id)
		if err != nil {
			return err
		}
		r, found, err = one(docs, parseRule)
		return err
	})
	return r, found, err
}

// ListCursor is the position of a page of rules: the last rule's scope and key.
type ListCursor struct {
	Instance bool
	Key      string
}

// List reads a page of a scope's rules by key: a repository's (repoID), followed by the instance-wide ones with withInstance;
// repoID 0 lists the instance-wide ones.
func (s *Service) List(ctx context.Context, repoID int64, withInstance bool, after ListCursor, limit int) ([]Rule, error) {
	var out []Rule
	err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		docs, err := qs.CleanupRulesOfRepo(ctx, q.CleanupRulesOfRepoParams{
			RepoID: repoID, Instance: withInstance, AfterInstance: after.Instance, AfterKey: after.Key, MaxRows: int32(min(limit, 10000)), //nolint:gosec // bounded
		})
		if err != nil {
			return err
		}
		for _, d := range docs {
			r, err := parseRule(d)
			if err != nil {
				return err
			}
			if r.RepoID == 0 && repoID != 0 && !s.reaches(ctx, r, repoID) {
				continue // an instance-wide rule that does not reach the repository
			}
			out = append(out, r)
		}
		return nil
	})
	return out, err
}

// reaches reports whether an instance-wide rule reaches a repository.
func (s *Service) reaches(ctx context.Context, r Rule, repoID int64) bool {
	repo, err := s.o.Repos.ByID(ctx, repoID)
	if err != nil {
		return false
	}
	return selects(r.Spec, repo)
}

// nextRun is when an enabled rule runs next after now: a permanent rule's next fire time, a one-time rule's runAt (or now). nil for a
// disabled rule.
func nextRun(in Input, now time.Time) (*time.Time, error) {
	if in.Enabled != nil && !*in.Enabled {
		return nil, nil
	}
	if in.Lifetime == Once {
		if in.RunAt != nil {
			t := *in.RunAt
			return &t, nil
		}
		return &now, nil
	}
	sc, err := jobs.ParseScheduleAt(in.Schedule, now)
	if err != nil {
		return nil, err
	}
	t, ok := sc.Next(now)
	if !ok {
		return nil, nil
	}
	return &t, nil
}

// event records an event of a rule in tx.
func (s *Service) event(ctx context.Context, tx meta.Tx, c Caller, typ string, r Rule, details map[string]any) error {
	details["key"], details["scope"] = r.Key, r.Scope()
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	ev := audit.Event{
		Type: typ, Actor: c.Actor, Outcome: audit.Success, Source: c.Source, Details: raw,
		Subject: audit.Subject{Kind: "cleanup-rule", ID: r.ID, Name: r.Key},
	}
	if r.RepoID != 0 {
		if repo, err := s.o.Repos.ByID(ctx, r.RepoID); err == nil {
			ev.Subject = audit.Subject{Kind: "repository", ID: strconv.FormatInt(r.RepoID, 10), Name: repo.Name.String()}
			ev.Repository, ev.Project = repo.Name.String(), repo.Name.Project
		}
	}
	return s.o.Recorder.RecordTx(ctx, tx, ev)
}

// insertParams are the columns of an input.
func columns(in Input, next *time.Time) (q.CleanupRuleInsertParams, error) {
	spec, err := json.Marshal(in.Spec)
	if err != nil {
		return q.CleanupRuleInsertParams{}, err
	}
	return q.CleanupRuleInsertParams{
		Key: in.Key, Description: in.Description, Enabled: *in.Enabled, Lifetime: in.Lifetime, Schedule: in.Schedule,
		RunAtUs: micros(in.RunAt), Action: in.Action, ExecuteMode: in.Execute.Mode, ExecuteAtUs: micros(in.Execute.At),
		ExecuteAfterDays: int32(in.Execute.AfterDays), Spec: string(spec), NextRunUs: micros(next), //nolint:gosec // validated: 1..3650
	}, nil
}

// Create validates and stores a rule. A one-time rule that is due at once is queued in the same transaction.
func (s *Service) Create(ctx context.Context, t Target, c Caller, in Input) (Rule, error) {
	var r Rule
	err := s.o.Runner.InTx(ctx, func(tx meta.Tx) (err error) {
		r, err = s.CreateTx(ctx, tx, t, c, in)
		return err
	})
	return r, err
}

// CreateTx is [Service.Create] in the caller's transaction (the idempotent create of R-API-014).
func (s *Service) CreateTx(ctx context.Context, tx meta.Tx, t Target, c Caller, in Input) (Rule, error) {
	now := s.o.Now()
	in, err := validate(in, t, s.o.Formats, now, s.o.Settings().MinScheduleInterval)
	if err != nil {
		return Rule{}, err
	}
	next, err := nextRun(in, now)
	if err != nil {
		return Rule{}, err
	}
	p, err := columns(in, next)
	if err != nil {
		return Rule{}, err
	}
	p.ID, p.RepoID, p.Actor, p.NowUs = uuid.Must(uuid.NewV7()).String(), t.Repo.NumericID(), c.PrincipalID, now.UnixMicro()
	qs, err := queries(tx)
	if err != nil {
		return Rule{}, err
	}
	var r Rule
	err = func() error {
		docs, err := qs.CleanupRuleInsert(ctx, p)
		if err != nil {
			return err
		}
		var found bool
		if r, found, err = one(docs, parseRule); err != nil {
			return err
		}
		if !found {
			return errs.E(errs.Conflict, errs.CodeAlreadyExists, "A cleanup rule "+strconv.Quote(in.Key)+" exists in this scope already.")
		}
		if err := s.event(ctx, tx, c, audit.EventCleanupRuleCreated, r, map[string]any{"revision": r.Revision}); err != nil {
			return err
		}
		return s.startIfDue(ctx, tx, qs, &r, c, now)
	}()
	return r, err
}

// startIfDue queues the run of a one-time rule that is due at once, in the transaction that wrote it, and clears its next run.
func (s *Service) startIfDue(ctx context.Context, tx meta.Tx, qs *q.Queries, r *Rule, c Caller, now time.Time) error {
	if r.Lifetime != Once || !r.Enabled || r.NextRunAt == nil || r.NextRunAt.After(now) || s.o.Jobs() == nil {
		return nil
	}
	if _, err := s.enqueueRun(ctx, tx, qs, *r, KindApply, "person", c); err != nil {
		return err
	}
	r.NextRunAt = nil
	return qs.CleanupRuleSetNext(ctx, q.CleanupRuleSetNextParams{ID: r.ID})
}

// lockRule locks a rule and checks the expected revision (errs.AnyRevision for none) and that no run of it is open.
func (s *Service) lockRule(ctx context.Context, qs *q.Queries, id string, expected int64, needIdle bool) (Rule, error) {
	docs, err := postgres.TakeRows(ctx, postgres.ChangeWait(postgres.WaitedForCleanupRule, "The cleanup rule is being changed, or a run of it is starting"), func() ([]string, error) {
		return qs.CleanupRuleLock(ctx, id)
	})
	if err != nil {
		return Rule{}, err
	}
	r, found, err := one(docs, parseRule)
	if err != nil {
		return Rule{}, err
	}
	if !found {
		return Rule{}, notFound("The cleanup rule")
	}
	if expected != errs.AnyRevision && expected != r.Revision {
		return Rule{}, errs.Stale("The cleanup rule", r.Revision)
	}
	if needIdle {
		if err := activeRun(ctx, qs, r.ID); err != nil {
			return Rule{}, err
		}
	}
	return r, nil
}

// activeRun is the 409 of a rule with an open run, naming it.
func activeRun(ctx context.Context, qs *q.Queries, ruleID string) error {
	docs, err := qs.CleanupRunActiveOfRule(ctx, ruleID)
	if err != nil || len(docs) == 0 {
		return err
	}
	run, err := parseRun(docs[0])
	if err != nil {
		return err
	}
	return errs.E(errs.Conflict, errs.CodeCleanupRunActive, "A run of the cleanup rule is "+run.Status+"; wait for it to end, or stop it.",
		errs.WithExtension("run", run.ID))
}

// Update replaces a rule's configuration; the key and the scope stay. expected is the revision of If-Match (errs.AnyRevision: none).
func (s *Service) Update(ctx context.Context, cur Rule, t Target, c Caller, in Input, expected int64) (Rule, error) {
	now := s.o.Now()
	if in.Key == "" {
		in.Key = cur.Key
	}
	if in.Key != cur.Key {
		return Rule{}, errs.E(errs.Invalid, errs.CodeValidation, "The key of a cleanup rule does not change.",
			errs.WithFields(fieldErr("/key", errs.ReasonFixedValue, "The key of a cleanup rule does not change; create a rule under the new key instead.")))
	}
	in, err := validate(in, t, s.o.Formats, now, s.o.Settings().MinScheduleInterval)
	if err != nil {
		return Rule{}, err
	}
	next, err := nextRun(in, now)
	if err != nil {
		return Rule{}, err
	}
	p, err := columns(in, next)
	if err != nil {
		return Rule{}, err
	}
	var r Rule
	err = s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		old, err := s.lockRule(ctx, qs, cur.ID, expected, true)
		if err != nil {
			return err
		}
		if old.Spec.Conditions.revisions() != in.Spec.Conditions.revisions() {
			// The rule's unit changed between versions and revisions: no run of it reads the marks of the other unit again.
			if _, err := qs.CleanupMarksDeleteRule(ctx, cur.ID); err != nil {
				return err
			}
		}
		docs, err := qs.CleanupRuleUpdate(ctx, q.CleanupRuleUpdateParams{
			ID: cur.ID, Description: p.Description, Enabled: p.Enabled, Lifetime: p.Lifetime, Schedule: p.Schedule, RunAtUs: p.RunAtUs,
			Action: p.Action, ExecuteMode: p.ExecuteMode, ExecuteAtUs: p.ExecuteAtUs, ExecuteAfterDays: p.ExecuteAfterDays, Spec: p.Spec,
			NextRunUs: p.NextRunUs, Actor: c.PrincipalID, NowUs: now.UnixMicro(),
		})
		if err != nil {
			return err
		}
		if r, _, err = one(docs, parseRule); err != nil {
			return err
		}
		if err := s.event(ctx, tx, c, audit.EventCleanupRuleChanged, r, map[string]any{"revision": r.Revision}); err != nil {
			return err
		}
		return s.startIfDue(ctx, tx, qs, &r, c, now)
	})
	return r, err
}

// Delete removes a rule with its marks and exceptions; its runs stay.
func (s *Service) Delete(ctx context.Context, cur Rule, c Caller, expected int64) error {
	return s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		r, err := s.lockRule(ctx, qs, cur.ID, expected, true)
		if err != nil {
			return err
		}
		if _, err := qs.CleanupRuleDelete(ctx, r.ID); err != nil {
			return err
		}
		return s.event(ctx, tx, c, audit.EventCleanupRuleDeleted, r, map[string]any{"revision": r.Revision})
	})
}

// Disabled is the answer of [Service.DisableAll]: how many rules it disabled and how many open runs it stopped.
type Disabled struct {
	Rules int64
	Runs  int64
}

// DisableAll disables every enabled rule, of every scope, and stops every open run the way POST …/stop stops one (R-STOR-041,
// R-API-043): a queued run ends stopped at once, a running one before its next batch. The rules are disabled first, in the same
// transaction, so a run a trigger queued while the rule was locked is read and stopped too, and no new run of a disabled rule follows. The gate is
// locked before the runs' rows, as every transaction that takes both does: a run's end holds its own row while it starts another.
func (s *Service) DisableAll(ctx context.Context, c Caller) (Disabled, error) {
	var d Disabled
	err := s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		d = Disabled{}
		var err error
		if d.Rules, err = qs.CleanupRulesDisableAll(ctx, q.CleanupRulesDisableAllParams{Actor: c.PrincipalID, NowUs: s.o.Now().UnixMicro()}); err != nil {
			return err
		}
		if err := lockGate(ctx, qs); err != nil {
			return err
		}
		ids, err := qs.CleanupRunsOpen(ctx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			_, stopped, err := s.stopRun(ctx, tx, qs, id, c)
			if err != nil {
				return err
			}
			if stopped {
				d.Runs++
			}
		}
		raw, err := json.Marshal(map[string]any{"disabled": d.Rules, "stopped": d.Runs})
		if err != nil {
			return err
		}
		return s.o.Recorder.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventCleanupRulesDisabled, Actor: c.Actor, Outcome: audit.Success,
			Source: c.Source, Subject: audit.Subject{Kind: "cleanup-rule", Name: ReservedKey}, Details: raw,
		})
	})
	return d, err
}

// Trigger asks for a run of a rule by a person: a preview (allowed on a disabled rule), an apply of its action, or the execution of all
// its marks (the button). It answers the queued or started run.
func (s *Service) Trigger(ctx context.Context, cur Rule, c Caller, kind string) (Run, error) {
	if s.o.Jobs() == nil {
		return Run{}, errs.E(errs.Unavailable, errs.CodeUnavailable, "Cleanup runs need the job queue, which this replica does not have.")
	}
	var run Run
	err := s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		r, err := s.lockRule(ctx, qs, cur.ID, errs.AnyRevision, false)
		if err != nil {
			return err
		}
		if kind != KindPreview && !r.Enabled {
			return errs.E(errs.Conflict, errs.CodeRuleDisabled, "The cleanup rule "+strconv.Quote(r.Key)+" is disabled; enable it, or ask for a preview.")
		}
		run, err = s.enqueueRun(ctx, tx, qs, r, kind, "person", c)
		return err
	})
	return run, err
}

// queueFull is the answer when a project's waiting places are taken, or those of the instance-wide rules (project ""): a person's run
// answers 429, the dispatch tries the rule again at its next run.
func queueFull(project string, size int) error {
	whose := "of the project " + project
	if project == "" {
		whose = "of the instance-wide rules"
	}
	return errs.E(errs.RateLimited, errs.CodeCleanupQueueFull, "As many cleanup runs "+whose+" wait as cleanup.queue_size allows ("+strconv.Itoa(size)+
		"); try again once runs have ended.", errs.WithRetryAfter(time.Minute))
}

// isQueueFull reports whether err is [queueFull]'s.
func isQueueFull(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Code == errs.CodeCleanupQueueFull
}

// lockGate takes the gate's lock for a request (R-STOR-040).
func lockGate(ctx context.Context, qs *q.Queries) error {
	return postgres.ChangeWait(postgres.WaitedForCleanupRuns, "Cleanup runs are being started or ended").Take(ctx, func() error {
		_, err := qs.CleanupGateLock(ctx)
		return err
	})
}

// enqueueRun queues a run of the rule while its project has a waiting place (the instance-wide rules share places of their own) and
// starts the waiting runs a slot is free for, all under the gate's lock (R-STOR-040).
func (s *Service) enqueueRun(ctx context.Context, tx meta.Tx, qs *q.Queries, r Rule, kind, trigger string, c Caller) (Run, error) {
	if err := lockGate(ctx, qs); err != nil {
		return Run{}, err
	}
	places, err := qs.CleanupRunsWaiting(ctx, r.RepoID)
	if err != nil {
		return Run{}, err
	}
	if size := s.o.Settings().QueueSize; int(places.Waiting) >= size {
		return Run{}, queueFull(places.Project, size)
	}
	snap, err := json.Marshal(SnapshotOf(r))
	if err != nil {
		return Run{}, err
	}
	docs, err := qs.CleanupRunInsert(ctx, q.CleanupRunInsertParams{
		ID: uuid.Must(uuid.NewV7()).String(), RuleID: r.ID, Scope: r.Scope(), RepoID: r.RepoID, RuleKey: r.Key, Snapshot: string(snap),
		Kind: kind, Trigger: trigger, Actor: c.PrincipalID, NowUs: s.o.Now().UnixMicro(),
	})
	if err != nil {
		return Run{}, err
	}
	run, found, err := one(docs, parseRun)
	if err != nil {
		return Run{}, err
	}
	if !found {
		return Run{}, activeRun(ctx, qs, r.ID)
	}
	typ := audit.EventCleanupRunStarted
	if kind == KindExecute {
		typ = audit.EventCleanupMarksExecuted
	}
	if err := s.event(ctx, tx, c, typ, r, map[string]any{"run": run.ID, "kind": kind}); err != nil {
		return Run{}, err
	}
	if err := s.startQueued(ctx, tx, qs); err != nil {
		return Run{}, err
	}
	docs, err = qs.CleanupRunGet(ctx, run.ID)
	if err != nil {
		return Run{}, err
	}
	run, _, err = one(docs, parseRun)
	return run, err
}

// RunArgs are the arguments of a run's job.
type RunArgs struct {
	Run string `json:"run"`
}

// startQueued starts waiting runs, the projects in turns (CleanupRunsQueued), while fewer than cleanup.max_concurrent_runs run: each gets
// its job, in the transaction that holds the gate's lock. ended are the runs that ended in this transaction: their slots go to another
// project first when one waits (Q-STOR-869).
func (s *Service) startQueued(ctx context.Context, tx meta.Tx, qs *q.Queries, ended ...string) error {
	jq := s.o.Jobs()
	if jq == nil {
		return nil
	}
	if _, err := qs.CleanupGateLock(ctx); err != nil {
		return err
	}
	running, err := qs.CleanupRunsRunning(ctx)
	if err != nil {
		return err
	}
	free := s.o.Settings().MaxConcurrentRuns - int(running)
	if free <= 0 {
		return nil
	}
	ids, err := qs.CleanupRunsQueued(ctx, q.CleanupRunsQueuedParams{EndedIds: ended, MaxRows: int32(free)}) //nolint:gosec // bounded by max_concurrent_runs
	if err != nil {
		return err
	}
	for _, id := range ids {
		res, err := jq.Enqueue(ctx, tx, jobs.EnqueueSpec{
			Kind: JobKind, DedupKey: JobKind + ":" + id, Args: RunArgs{Run: id}, TargetKind: "cleanup-run", TargetKey: id,
		})
		if err != nil {
			return err
		}
		if _, err := qs.CleanupRunStart(ctx, q.CleanupRunStartParams{ID: id, JobID: res.Job.ID, NowUs: s.o.Now().UnixMicro()}); err != nil {
			return err
		}
	}
	return nil
}

// Stop stops a run: a waiting one ends at once, a running one after its batch (R-STOR-041).
func (s *Service) Stop(ctx context.Context, runID string, c Caller) (Run, error) {
	var run Run
	err := s.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		var err error
		run, _, err = s.stopRun(ctx, tx, qs, runID, c)
		return err
	})
	return run, err
}

// stopRun stops one run in the caller's transaction and records cleanup.run.stopped; stopped is false for a run that had ended
// already or stops already, which it answers as it is.
func (s *Service) stopRun(ctx context.Context, tx meta.Tx, qs *q.Queries, runID string, c Caller) (Run, bool, error) {
	docs, err := qs.CleanupRunStop(ctx, q.CleanupRunStopParams{ID: runID, NowUs: s.o.Now().UnixMicro()})
	if err != nil {
		return Run{}, false, err
	}
	run, found, err := one(docs, parseRun)
	if err != nil {
		return Run{}, false, err
	}
	if !found {
		docs, err := qs.CleanupRunGet(ctx, runID)
		if err != nil {
			return Run{}, false, err
		}
		if run, found, err = one(docs, parseRun); err != nil || !found {
			if err == nil {
				err = notFound("The cleanup run")
			}
			return Run{}, false, err
		}
		return run, false, nil // it ended already, or stops already: nothing to do
	}
	return run, true, s.runEvent(ctx, tx, c, audit.EventCleanupRunStopped, run)
}

// runEvent records an event of a run, of the rule its snapshot names.
func (s *Service) runEvent(ctx context.Context, tx meta.Tx, c Caller, typ string, run Run) error {
	r := Rule{Key: run.RuleKey}
	if run.RuleID != nil {
		r.ID = *run.RuleID
	}
	if run.RepoID != nil && run.Scope == ScopeRepository {
		r.RepoID = *run.RepoID
	}
	d := map[string]any{
		"run": run.ID, "kind": run.Kind, "status": run.Status, "errorCode": run.ErrorCode,
		"evaluated": run.Evaluated, "selected": run.Selected, "marked": run.Marked, "unmarked": run.Unmarked, "removed": run.Removed,
		"unmatched": run.Unmatched, "failed": run.Failed, "kept": run.Kept, "bytes": run.Bytes, "bytesFreed": run.BytesFreed,
	}
	return s.event(ctx, tx, c, typ, r, d)
}

// GetRun reads a run.
func (s *Service) GetRun(ctx context.Context, id string) (Run, error) {
	var run Run
	err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		docs, err := qs.CleanupRunGet(ctx, id)
		if err != nil {
			return err
		}
		var found bool
		run, found, err = one(docs, parseRun)
		if err == nil && !found {
			err = notFound("The cleanup run")
		}
		return err
	})
	return run, err
}

// RunCursor is the position of a page of runs.
type RunCursor struct {
	At time.Time
	ID string
}

// Runs reads a page of runs, newest first: of one rule, or every run (ruleID "").
func (s *Service) Runs(ctx context.Context, ruleID string, after RunCursor, limit int) ([]Run, error) {
	var out []Run
	err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		p := q.CleanupRunsPageParams{RuleID: ruleID, MaxRows: int32(min(limit, 10000))} //nolint:gosec // bounded
		if after.ID != "" {
			p.AfterUs, p.AfterID = after.At.UnixMicro(), after.ID
		}
		docs, err := qs.CleanupRunsPage(ctx, p)
		if err != nil {
			return err
		}
		for _, d := range docs {
			run, err := parseRun(d)
			if err != nil {
				return err
			}
			out = append(out, run)
		}
		return nil
	})
	return out, err
}

// RunItems reads a page of a run's items in their order, optionally of one status.
func (s *Service) RunItems(ctx context.Context, runID, status string, afterSeq int64, limit int) ([]RunItem, error) {
	var out []RunItem
	err := s.inTx(ctx, func(_ meta.Tx, qs *q.Queries) error {
		docs, err := qs.CleanupRunItemsPage(ctx, q.CleanupRunItemsPageParams{RunID: runID, AfterSeq: afterSeq, Status: status, MaxRows: int32(min(limit, 10000))}) //nolint:gosec // bounded
		if err != nil {
			return err
		}
		for _, d := range docs {
			var it RunItem
			if err := json.Unmarshal([]byte(d), &it); err != nil {
				return err
			}
			out = append(out, it)
		}
		return nil
	})
	return out, err
}
