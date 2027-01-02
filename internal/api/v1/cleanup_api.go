package v1

import (
	"context"
	"encoding/csv"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cleanup"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The cleanup rules (storage.md R-STOR-037 to R-STOR-042): a repository's rules below its address, decided here on `manage` (to read)
// and `manage` and `delete` (to write, run and execute) on the repository, which the system role admin holds everywhere; the
// instance-wide rules below /api/v1/cleanup-rules, which the declaration gives to the system role admin; the runs and the marks by their
// ids, decided on the scope of their rule.

// CleanupServices are the services of the cleanup rules' operations; a nil Service answers them with 503.
type CleanupServices struct {
	Service *cleanup.Service
	// Reader is the replica's snapshot of the repositories.
	Reader repository.Reader
}

func (s *Server) cleanupSvc() (*cleanup.Service, repository.Reader, error) {
	c := s.o.Cleanup
	if c.Service == nil || c.Reader == nil {
		return nil, nil, unavailable("The cleanup rules")
	}
	return c.Service, c.Reader, nil
}

// cleanupDecide decides actions on a repository for the cleanup rules; a repository hidden from the caller answers 404.
func (s *Server) cleanupDecide(ctx context.Context, key qname.Repo, actions ...authz.Action) error {
	ctx, acc, err := requestHolder(ctx, s.o.Repositories.Authz, key)
	if err != nil {
		return err
	}
	if acc == nil {
		return errNoDecisionPoint()
	}
	for _, a := range actions {
		c := authz.Coordinate{Repository: key, Kind: authz.KindWrite, Actions: []authz.Action{a}}
		if err := hiddenOr(ctx, acc, key, acc.Decide(ctx, c).Err()); err != nil {
			return err
		}
	}
	return nil
}

// cleanupIsAdmin reports whether the caller holds the system role admin.
func (s *Server) cleanupIsAdmin(ctx context.Context) (bool, error) {
	return s.holds(ctx, authz.RolePermission(authz.RoleAdmin))
}

func cleanupCaller(r *http.Request) cleanup.Caller {
	ctx := r.Context()
	return cleanup.Caller{Actor: edge.ActorFrom(httpcaller.PrincipalFrom(ctx)), Source: auditSource(r), PrincipalID: callerID(ctx)}
}

// cleanupRepo loads a repository a caller may address with the actions; writing needs manage and delete, reading manage.
func (s *Server) cleanupRepo(ctx context.Context, project, key string, write bool) (repository.Repository, error) {
	_, rd, err := s.cleanupSvc()
	if err != nil {
		return repository.Repository{}, err
	}
	name := qname.Repo{Project: project, Key: key}
	actions := []authz.Action{authz.Manage}
	if write {
		actions = append(actions, authz.Delete)
	}
	if err := s.cleanupDecide(ctx, name, actions...); err != nil {
		return repository.Repository{}, err
	}
	return rd.ByName(ctx, name)
}

// cleanupRuleBody is the body of a rule's create and replace (CleanupRuleInput).
type cleanupRuleBody struct {
	Key         string           `json:"key"`
	Description *string          `json:"description"`
	Enabled     *bool            `json:"enabled"`
	Lifetime    string           `json:"lifetime"`
	Schedule    *string          `json:"schedule"`
	RunAt       *time.Time       `json:"runAt"`
	Action      *string          `json:"action"`
	Execute     *cleanup.Execute `json:"execute"`
	Spec        cleanup.Spec     `json:"spec"`
}

func (s *Server) cleanupReadRuleBody(w http.ResponseWriter, r *http.Request) (cleanup.Input, error) {
	in, _, err := s.cleanupReadRuleBodyRaw(w, r)
	return in, err
}

// cleanupReadRuleBodyRaw is cleanupReadRuleBody that also returns the body as read, which an idempotent create
// fingerprints (R-API-014).
func (s *Server) cleanupReadRuleBodyRaw(w http.ResponseWriter, r *http.Request) (cleanup.Input, []byte, error) {
	if err := requireJSON(r, MediaJSON); err != nil {
		return cleanup.Input{}, nil, err
	}
	body, err := readOptionalBody(w, r, s.bodyLimit())
	if err != nil {
		return cleanup.Input{}, nil, err
	}
	if body == nil {
		return cleanup.Input{}, nil, errs.E(errs.Invalid, errs.CodeInvalid, "The request needs a body: the cleanup rule.")
	}
	in, err := cleanupInputOf(body)
	return in, body, err
}

func cleanupInputOf(body []byte) (cleanup.Input, error) {
	var b cleanupRuleBody
	if err := StrictUnmarshal(body, &b); err != nil {
		return cleanup.Input{}, err
	}
	in := cleanup.Input{Key: b.Key, Enabled: b.Enabled, Lifetime: b.Lifetime, RunAt: b.RunAt, Spec: b.Spec}
	if b.Description != nil {
		in.Description = *b.Description
	}
	if b.Schedule != nil {
		in.Schedule = *b.Schedule
	}
	if b.Action != nil {
		in.Action = *b.Action
	}
	if b.Execute != nil {
		in.Execute = *b.Execute
	}
	return in, nil
}

// cleanupWarningRep is a CleanupWarning.
type cleanupWarningRep struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// cleanupRuleRep is a CleanupRule.
type cleanupRuleRep struct {
	ID          string              `json:"id"`
	Key         string              `json:"key"`
	Scope       string              `json:"scope"`
	Repository  *string             `json:"repository"`
	Description string              `json:"description"`
	Enabled     bool                `json:"enabled"`
	Lifetime    string              `json:"lifetime"`
	Schedule    *string             `json:"schedule"`
	RunAt       *time.Time          `json:"runAt"`
	Action      string              `json:"action"`
	Execute     cleanup.Execute     `json:"execute"`
	Spec        cleanup.Spec        `json:"spec"`
	NextRunAt   *time.Time          `json:"nextRunAt"`
	Revision    int64               `json:"revision"`
	CreatedAt   time.Time           `json:"createdAt"`
	UpdatedAt   time.Time           `json:"updatedAt"`
	CreatedBy   *string             `json:"createdBy"`
	UpdatedBy   *string             `json:"updatedBy"`
	Marks       int64               `json:"marks"`
	LastRun     *cleanupRunRep      `json:"lastRun"`
	ReadOnly    bool                `json:"readOnly"`
	Warnings    []cleanupWarningRep `json:"warnings"`
}

// cleanupRunErr is a CleanupRunError.
type cleanupRunErr struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// cleanupRunRep is a CleanupRun.
type cleanupRunRep struct {
	ID           string         `json:"id"`
	RuleID       *string        `json:"ruleId"`
	RuleKey      string         `json:"ruleKey"`
	Scope        string         `json:"scope"`
	Repository   *string        `json:"repository"`
	Kind         string         `json:"kind"`
	Trigger      string         `json:"trigger"`
	Status       string         `json:"status"`
	QueuedAt     time.Time      `json:"queuedAt"`
	StartedAt    *time.Time     `json:"startedAt"`
	FinishedAt   *time.Time     `json:"finishedAt"`
	Evaluated    int64          `json:"evaluated"`
	Selected     int64          `json:"selected"`
	Marked       int64          `json:"marked"`
	Unmarked     int64          `json:"unmarked"`
	Removed      int64          `json:"removed"`
	Unmatched    int64          `json:"unmatched"`
	Failed       int64          `json:"failed"`
	Kept         int64          `json:"kept"`
	KeptUnlisted int64          `json:"keptUnlisted"`
	Bytes        int64          `json:"bytes"`
	BytesFreed   int64          `json:"bytesFreed"`
	Error        *cleanupRunErr `json:"error"`
	Rule         any            `json:"rule"`
}

// cleanupRepoName is the qualified name of a repository by its id, nil when it is gone.
func cleanupRepoName(ctx context.Context, rd repository.Reader, id int64) *string {
	if id == 0 || rd == nil {
		return nil
	}
	repo, err := rd.ByID(ctx, id)
	if err != nil {
		return nil
	}
	n := repo.Name.String()
	return &n
}

func (s *Server) cleanupRunRep(ctx context.Context, run cleanup.Run) cleanupRunRep {
	_, rd, _ := s.cleanupSvc()
	out := cleanupRunRep{
		ID: run.ID, RuleID: run.RuleID, RuleKey: run.RuleKey, Scope: run.Scope, Kind: run.Kind, Trigger: run.Trigger, Status: run.Status,
		QueuedAt: run.QueuedAt, StartedAt: run.StartedAt, FinishedAt: run.FinishedAt, Evaluated: run.Evaluated, Selected: run.Selected,
		Marked: run.Marked, Unmarked: run.Unmarked, Removed: run.Removed, Unmatched: run.Unmatched, Failed: run.Failed, Kept: run.Kept,
		KeptUnlisted: run.KeptUnlisted, Bytes: run.Bytes, BytesFreed: run.BytesFreed, Rule: run.Snapshot,
	}
	if run.RepoID != nil {
		out.Repository = cleanupRepoName(ctx, rd, *run.RepoID)
	}
	if run.ErrorCode != nil {
		e := cleanupRunErr{Code: *run.ErrorCode}
		if run.ErrorDetail != nil {
			e.Detail = *run.ErrorDetail
		}
		out.Error = &e
	}
	return out
}

// cleanupStoredRule is a rule as it is stored, without what is read beside it. listed is the form of an instance-wide rule in a
// repository's list (R-STOR-037): what the rule does to that repository, so the selectors, which name other repositories, and the
// administrators who wrote it are left out, for every caller. Who wrote an instance-wide rule is told where names is set
// (internalCaller); a repository's own rule names its writers to whoever reads it (Q-API-15270).
func cleanupStoredRule(r cleanup.Rule, listed, names bool) cleanupRuleRep {
	if listed {
		r.Spec.Repositories = nil
	}
	if listed || (r.RepoID == 0 && !names) {
		r.CreatedBy, r.UpdatedBy = "", ""
	}
	out := cleanupRuleRep{
		ID: r.ID, Key: r.Key, Scope: r.Scope(), Description: r.Description, Enabled: r.Enabled, Lifetime: r.Lifetime, RunAt: r.RunAt,
		Action: r.Action, Execute: r.Execute, Spec: r.Spec, NextRunAt: r.NextRunAt, Revision: r.Revision, CreatedAt: r.CreatedAt,
		UpdatedAt: r.UpdatedAt, ReadOnly: listed, Warnings: []cleanupWarningRep{},
	}
	if r.Schedule != "" {
		out.Schedule = &r.Schedule
	}
	if r.CreatedBy != "" {
		out.CreatedBy = &r.CreatedBy
	}
	if r.UpdatedBy != "" {
		out.UpdatedBy = &r.UpdatedBy
	}
	return out
}

func cleanupWarningReps(ws []cleanup.Warning) []cleanupWarningRep {
	out := make([]cleanupWarningRep, 0, len(ws))
	for _, w := range ws {
		out = append(out, cleanupWarningRep{Code: w.Code, Detail: w.Detail})
	}
	return out
}

// cleanupListedRule is an instance-wide rule in the list of the repository repoID: its marks and its warnings are that repository's, and
// its last run, whose counts are the installation's, is not told.
func (s *Server) cleanupListedRule(ctx context.Context, r cleanup.Rule, repoID int64) (cleanupRuleRep, error) {
	svc, rd, err := s.cleanupSvc()
	if err != nil {
		return cleanupRuleRep{}, err
	}
	out := cleanupStoredRule(r, true, false)
	repo, _ := rd.ByID(ctx, repoID)
	out.Warnings = cleanupWarningReps(cleanup.WarningsAt(repo))
	out.Marks, err = svc.MarkCount(ctx, r.ID, repoID)
	return out, err
}

func (s *Server) cleanupRuleRep(ctx context.Context, r cleanup.Rule) (cleanupRuleRep, error) {
	svc, rd, err := s.cleanupSvc()
	if err != nil {
		return cleanupRuleRep{}, err
	}
	out := cleanupStoredRule(r, false, internalCaller(ctx))
	var repo repository.Repository
	if r.RepoID != 0 {
		out.Repository = cleanupRepoName(ctx, rd, r.RepoID)
		repo, _ = rd.ByID(ctx, r.RepoID)
	}
	out.Warnings = cleanupWarningReps(cleanup.Warnings(r, repo))
	if out.Marks, err = svc.MarkCount(ctx, r.ID, 0); err != nil {
		return cleanupRuleRep{}, err
	}
	runs, err := svc.Runs(ctx, r.ID, cleanup.RunCursor{}, 1)
	if err != nil {
		return cleanupRuleRep{}, err
	}
	if len(runs) > 0 {
		lr := s.cleanupRunRep(ctx, runs[0])
		out.LastRun = &lr
	}
	return out, nil
}

func (s *Server) cleanupWriteRule(w http.ResponseWriter, r *http.Request, status int, rule cleanup.Rule) {
	rep, err := s.cleanupRuleRep(r.Context(), rule)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	SetETag(w, rule.Revision, "")
	writeJSON(w, r, status, rep)
}

// cleanupRepoRule loads a repository's rule the caller may address.
func (s *Server) cleanupRepoRule(ctx context.Context, project, key, ruleKey string, write bool) (repository.Repository, cleanup.Rule, error) {
	repo, err := s.cleanupRepo(ctx, project, key, write)
	if err != nil {
		return repository.Repository{}, cleanup.Rule{}, err
	}
	svc, _, err := s.cleanupSvc()
	if err != nil {
		return repository.Repository{}, cleanup.Rule{}, err
	}
	rule, err := svc.Get(ctx, repo.NumericID(), ruleKey)
	return repo, rule, err
}

// cleanupInstanceRule loads an instance-wide rule (the declaration admitted the administrator).
func (s *Server) cleanupInstanceRule(ctx context.Context, ruleKey string) (cleanup.Rule, error) {
	svc, _, err := s.cleanupSvc()
	if err != nil {
		return cleanup.Rule{}, err
	}
	return svc.Get(ctx, 0, ruleKey)
}

// cleanupListRules answers a page of rules of a scope.
func (s *Server) cleanupListRules(w http.ResponseWriter, r *http.Request, repoID int64) {
	ctx := r.Context()
	svc, _, err := s.cleanupSvc()
	var lq ListQuery
	if err == nil {
		lq, err = ParseList(r, ListSpec{}, s.o.API.Paging)
	}
	var after cleanup.ListCursor
	if err == nil && lq.After != nil {
		if len(lq.After) != 2 {
			err = invalidCursor()
		} else {
			after = cleanup.ListCursor{Instance: lq.After[0] == "1", Key: lq.After[1]}
		}
	}
	var rules []cleanup.Rule
	if err == nil {
		rules, err = svc.List(ctx, repoID, repoID != 0, after, lq.FetchLimit())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	page := NewPage(lq, rules, func(rule cleanup.Rule) []string {
		inst := "0"
		if rule.RepoID == 0 {
			inst = "1"
		}
		return []string{inst, rule.Key}
	})
	out := Page[cleanupRuleRep]{Items: make([]cleanupRuleRep, 0, len(page.Items)), NextCursor: page.NextCursor}
	for _, rule := range page.Items {
		var rep cleanupRuleRep
		if repoID != 0 && rule.RepoID == 0 {
			rep, err = s.cleanupListedRule(ctx, rule, repoID)
		} else {
			rep, err = s.cleanupRuleRep(ctx, rule)
		}
		if err != nil {
			httpserver.Problem(w, r, err)
			return
		}
		out.Items = append(out.Items, rep)
	}
	WritePage(w, r, out)
}

func (s *Server) cleanupCreateRule(w http.ResponseWriter, r *http.Request, t cleanup.Target) {
	svc, _, err := s.cleanupSvc()
	var in cleanup.Input
	var body []byte
	if err == nil {
		in, body, err = s.cleanupReadRuleBodyRaw(w, r)
	}
	if err == nil && s.idem == nil {
		err = unavailable("The idempotency store")
	}
	if err == nil {
		// Idempotent with Idempotency-Key (R-API-014).
		c := cleanupCaller(r)
		err = s.idem.Do(w, r, body, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
			rule, err := svc.CreateTx(ctx, tx, t, c, in)
			if err != nil {
				return Outcome{}, err
			}
			rep, err := s.cleanupRuleRep(ctx, rule)
			if err != nil {
				return Outcome{}, err
			}
			return Outcome{Status: http.StatusCreated, Body: rep, Header: map[string]string{"ETag": ETag(rule.Revision, "")}}, nil
		}})
	}
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

func (s *Server) cleanupReplaceRule(w http.ResponseWriter, r *http.Request, t cleanup.Target, cur cleanup.Rule) {
	svc, _, err := s.cleanupSvc()
	var p Precondition
	if err == nil {
		p, err = ParseIfMatch(r)
	}
	if err == nil {
		err = p.Require()
	}
	var in cleanup.Input
	if err == nil {
		in, err = s.cleanupReadRuleBody(w, r)
	}
	var rule cleanup.Rule
	if err == nil {
		rule, err = svc.Update(r.Context(), cur, t, cleanupCaller(r), in, expectedRevision(p))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupWriteRule(w, r, http.StatusOK, rule)
}

func (s *Server) cleanupDeleteRule(w http.ResponseWriter, r *http.Request, cur cleanup.Rule) {
	svc, _, err := s.cleanupSvc()
	var p Precondition
	if err == nil {
		p, err = ParseIfMatch(r)
	}
	if err == nil {
		err = svc.Delete(r.Context(), cur, cleanupCaller(r), expectedRevision(p))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// cleanupRunBody is a CleanupRunInput.
type cleanupRunBody struct {
	DryRun bool `json:"dryRun"`
}

func (s *Server) cleanupTriggerRule(w http.ResponseWriter, r *http.Request, cur cleanup.Rule, execute bool) {
	svc, _, err := s.cleanupSvc()
	kind := cleanup.KindExecute
	if err == nil && !execute {
		kind = cleanup.KindApply
		var body []byte
		body, err = readOptionalBody(w, r, s.bodyLimit())
		if err == nil && body != nil {
			if err = requireJSON(r, MediaJSON); err == nil {
				var b cleanupRunBody
				if err = StrictUnmarshal(body, &b); err == nil && b.DryRun {
					kind = cleanup.KindPreview
				}
			}
		}
	}
	var run cleanup.Run
	if err == nil {
		run, err = svc.Trigger(r.Context(), cur, cleanupCaller(r), kind)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusAccepted, s.cleanupRunRep(r.Context(), run))
}

func (s *Server) cleanupListRuns(w http.ResponseWriter, r *http.Request, ruleID string) {
	ctx := r.Context()
	svc, _, err := s.cleanupSvc()
	var lq ListQuery
	if err == nil {
		lq, err = ParseList(r, ListSpec{}, s.o.API.Paging)
	}
	var after cleanup.RunCursor
	if err == nil && lq.After != nil {
		after, err = cleanupTimeCursor(lq.After, func(t time.Time, id string) cleanup.RunCursor { return cleanup.RunCursor{At: t, ID: id} })
	}
	var runs []cleanup.Run
	if err == nil {
		runs, err = svc.Runs(ctx, ruleID, after, lq.FetchLimit())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	page := NewPage(lq, runs, func(run cleanup.Run) []string { return []string{run.QueuedAt.Format(time.RFC3339Nano), run.ID} })
	WritePage(w, r, MapPage(page, func(run cleanup.Run) cleanupRunRep { return s.cleanupRunRep(ctx, run) }))
}

// cleanupTimeCursor reads a cursor of a time and an id.
func cleanupTimeCursor[T any](after []string, mk func(time.Time, string) T) (T, error) {
	var zero T
	if len(after) != 2 {
		return zero, invalidCursor()
	}
	t, err := time.Parse(time.RFC3339Nano, after[0])
	if err != nil {
		return zero, invalidCursor()
	}
	return mk(t, after[1]), nil
}

// cleanupMarkRep is a CleanupMark.
type cleanupMarkRep struct {
	ID         string     `json:"id"`
	Repository string     `json:"repository"`
	Package    string     `json:"package"`
	Version    string     `json:"version"`
	RevisedAt  *time.Time `json:"revisedAt"`
	MarkedAt   time.Time  `json:"markedAt"`
	ExecuteAt  *time.Time `json:"executeAt"`
}

func (s *Server) cleanupListMarks(w http.ResponseWriter, r *http.Request, ruleID string) {
	ctx := r.Context()
	svc, rd, err := s.cleanupSvc()
	var lq ListQuery
	if err == nil {
		lq, err = ParseList(r, ListSpec{}, s.o.API.Paging)
	}
	var after cleanup.MarkCursor
	if err == nil && lq.After != nil {
		after, err = cleanupTimeCursor(lq.After, func(t time.Time, id string) cleanup.MarkCursor { return cleanup.MarkCursor{At: t, ID: id} })
	}
	var marks []cleanup.Mark
	if err == nil {
		marks, err = svc.Marks(ctx, ruleID, 0, after, lq.FetchLimit())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	page := NewPage(lq, marks, func(m cleanup.Mark) []string { return []string{m.MarkedAt.Format(time.RFC3339Nano), m.ID} })
	WritePage(w, r, MapPage(page, func(m cleanup.Mark) cleanupMarkRep {
		rep := cleanupMarkRep{ID: m.ID, Package: m.Package, Version: m.Version, RevisedAt: m.RevisedAt, MarkedAt: m.MarkedAt, ExecuteAt: m.ExecuteAt}
		if n := cleanupRepoName(ctx, rd, m.RepoID); n != nil {
			rep.Repository = *n
		}
		return rep
	}))
}

// cleanupExceptionRep is a CleanupException.
type cleanupExceptionRep struct {
	ID         string     `json:"id"`
	Repository string     `json:"repository"`
	Package    string     `json:"package"`
	Version    string     `json:"version"`
	RevisedAt  *time.Time `json:"revisedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
	CreatedBy  *string    `json:"createdBy"`
}

// cleanupException is an exception of a rule without the name of its repository; names as in cleanupStoredRule.
func cleanupException(rule cleanup.Rule, e cleanup.Exception, names bool) cleanupExceptionRep {
	return cleanupExceptionRep{
		ID: e.ID, Package: e.Package, Version: e.Version, RevisedAt: e.RevisedAt, CreatedAt: e.CreatedAt,
		CreatedBy: nameFor(names || rule.RepoID != 0, e.CreatedBy),
	}
}

func (s *Server) cleanupListExceptions(w http.ResponseWriter, r *http.Request, rule cleanup.Rule) {
	ctx := r.Context()
	svc, rd, err := s.cleanupSvc()
	var lq ListQuery
	if err == nil {
		lq, err = ParseList(r, ListSpec{}, s.o.API.Paging)
	}
	var after cleanup.MarkCursor
	if err == nil && lq.After != nil {
		after, err = cleanupTimeCursor(lq.After, func(t time.Time, id string) cleanup.MarkCursor { return cleanup.MarkCursor{At: t, ID: id} })
	}
	var exs []cleanup.Exception
	if err == nil {
		exs, err = svc.Exceptions(ctx, rule.ID, after, lq.FetchLimit())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	page := NewPage(lq, exs, func(e cleanup.Exception) []string { return []string{e.CreatedAt.Format(time.RFC3339Nano), e.ID} })
	WritePage(w, r, MapPage(page, func(e cleanup.Exception) cleanupExceptionRep {
		rep := cleanupException(rule, e, internalCaller(ctx))
		if n := cleanupRepoName(ctx, rd, e.RepoID); n != nil {
			rep.Repository = *n
		}
		return rep
	}))
}

func (s *Server) cleanupDeleteException(w http.ResponseWriter, r *http.Request, cur cleanup.Rule, id string) {
	svc, _, err := s.cleanupSvc()
	if err == nil {
		err = svc.DeleteException(r.Context(), cur, id, cleanupCaller(r))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListRepositoryCleanupRules implements GET …/cleanup-rules.
func (s *Server) ListRepositoryCleanupRules(w http.ResponseWriter, r *http.Request, projectKey string, repoKey string, _ gen.ListRepositoryCleanupRulesParams) {
	repo, err := s.cleanupRepo(r.Context(), projectKey, repoKey, false)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupListRules(w, r, repo.NumericID())
}

// CreateRepositoryCleanupRule implements POST …/cleanup-rules.
func (s *Server) CreateRepositoryCleanupRule(w http.ResponseWriter, r *http.Request, projectKey string, repoKey string, _ gen.CreateRepositoryCleanupRuleParams) {
	repo, err := s.cleanupRepo(r.Context(), projectKey, repoKey, true)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupCreateRule(w, r, cleanup.Target{Repo: repo})
}

// GetRepositoryCleanupRule implements GET …/cleanup-rules/{ruleKey}.
func (s *Server) GetRepositoryCleanupRule(w http.ResponseWriter, r *http.Request, projectKey string, repoKey string, ruleKey string) {
	_, rule, err := s.cleanupRepoRule(r.Context(), projectKey, repoKey, ruleKey, false)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupWriteRule(w, r, http.StatusOK, rule)
}

// ReplaceRepositoryCleanupRule implements PUT …/cleanup-rules/{ruleKey}.
func (s *Server) ReplaceRepositoryCleanupRule(w http.ResponseWriter, r *http.Request, projectKey string, repoKey string, ruleKey string, _ gen.ReplaceRepositoryCleanupRuleParams) {
	repo, rule, err := s.cleanupRepoRule(r.Context(), projectKey, repoKey, ruleKey, true)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupReplaceRule(w, r, cleanup.Target{Repo: repo}, rule)
}

// DeleteRepositoryCleanupRule implements DELETE …/cleanup-rules/{ruleKey}.
func (s *Server) DeleteRepositoryCleanupRule(w http.ResponseWriter, r *http.Request, projectKey string, repoKey string, ruleKey string, _ gen.DeleteRepositoryCleanupRuleParams) {
	_, rule, err := s.cleanupRepoRule(r.Context(), projectKey, repoKey, ruleKey, true)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupDeleteRule(w, r, rule)
}

// ListRepositoryCleanupRuleRuns implements GET …/cleanup-rules/{ruleKey}/runs.
func (s *Server) ListRepositoryCleanupRuleRuns(w http.ResponseWriter, r *http.Request, projectKey string, repoKey string, ruleKey string, _ gen.ListRepositoryCleanupRuleRunsParams) {
	_, rule, err := s.cleanupRepoRule(r.Context(), projectKey, repoKey, ruleKey, false)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupListRuns(w, r, rule.ID)
}

// RunRepositoryCleanupRule implements POST …/cleanup-rules/{ruleKey}/runs.
func (s *Server) RunRepositoryCleanupRule(w http.ResponseWriter, r *http.Request, projectKey string, repoKey string, ruleKey string) {
	_, rule, err := s.cleanupRepoRule(r.Context(), projectKey, repoKey, ruleKey, true)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupTriggerRule(w, r, rule, false)
}

// ExecuteRepositoryCleanupRule implements POST …/cleanup-rules/{ruleKey}/execute.
func (s *Server) ExecuteRepositoryCleanupRule(w http.ResponseWriter, r *http.Request, projectKey string, repoKey string, ruleKey string) {
	_, rule, err := s.cleanupRepoRule(r.Context(), projectKey, repoKey, ruleKey, true)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupTriggerRule(w, r, rule, true)
}

// ListRepositoryCleanupRuleMarks implements GET …/cleanup-rules/{ruleKey}/marks.
func (s *Server) ListRepositoryCleanupRuleMarks(w http.ResponseWriter, r *http.Request, projectKey string, repoKey string, ruleKey string, _ gen.ListRepositoryCleanupRuleMarksParams) {
	_, rule, err := s.cleanupRepoRule(r.Context(), projectKey, repoKey, ruleKey, false)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupListMarks(w, r, rule.ID)
}

// ListRepositoryCleanupRuleExceptions implements GET …/cleanup-rules/{ruleKey}/exceptions.
func (s *Server) ListRepositoryCleanupRuleExceptions(w http.ResponseWriter, r *http.Request, projectKey string, repoKey string, ruleKey string, _ gen.ListRepositoryCleanupRuleExceptionsParams) {
	_, rule, err := s.cleanupRepoRule(r.Context(), projectKey, repoKey, ruleKey, false)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupListExceptions(w, r, rule)
}

// DeleteRepositoryCleanupRuleException implements DELETE …/cleanup-rules/{ruleKey}/exceptions/{exceptionId}.
func (s *Server) DeleteRepositoryCleanupRuleException(w http.ResponseWriter, r *http.Request, projectKey string, repoKey string, ruleKey string, exceptionID gen.CleanupExceptionId) {
	_, rule, err := s.cleanupRepoRule(r.Context(), projectKey, repoKey, ruleKey, true)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupDeleteException(w, r, rule, exceptionID.String())
}

// ListCleanupRules implements GET /api/v1/cleanup-rules.
func (s *Server) ListCleanupRules(w http.ResponseWriter, r *http.Request, _ gen.ListCleanupRulesParams) {
	s.cleanupListRules(w, r, 0)
}

// CreateCleanupRule implements POST /api/v1/cleanup-rules.
func (s *Server) CreateCleanupRule(w http.ResponseWriter, r *http.Request, _ gen.CreateCleanupRuleParams) {
	s.cleanupCreateRule(w, r, cleanup.Target{})
}

// DisableAllCleanupRules implements POST /api/v1/cleanup-rules/disable-all: every enabled rule is disabled, every open run stopped.
func (s *Server) DisableAllCleanupRules(w http.ResponseWriter, r *http.Request) {
	svc, _, err := s.cleanupSvc()
	var d cleanup.Disabled
	if err == nil {
		d, err = svc.DisableAll(r.Context(), cleanupCaller(r))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, gen.CleanupRulesDisabled{Disabled: int(d.Rules), Stopped: int(d.Runs)})
}

// GetCleanupRule implements GET /api/v1/cleanup-rules/{ruleKey}.
func (s *Server) GetCleanupRule(w http.ResponseWriter, r *http.Request, ruleKey string) {
	rule, err := s.cleanupInstanceRule(r.Context(), ruleKey)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupWriteRule(w, r, http.StatusOK, rule)
}

// ReplaceCleanupRule implements PUT /api/v1/cleanup-rules/{ruleKey}.
func (s *Server) ReplaceCleanupRule(w http.ResponseWriter, r *http.Request, ruleKey string, _ gen.ReplaceCleanupRuleParams) {
	rule, err := s.cleanupInstanceRule(r.Context(), ruleKey)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupReplaceRule(w, r, cleanup.Target{}, rule)
}

// DeleteCleanupRule implements DELETE /api/v1/cleanup-rules/{ruleKey}.
func (s *Server) DeleteCleanupRule(w http.ResponseWriter, r *http.Request, ruleKey string, _ gen.DeleteCleanupRuleParams) {
	rule, err := s.cleanupInstanceRule(r.Context(), ruleKey)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupDeleteRule(w, r, rule)
}

// ListCleanupRuleRuns implements GET /api/v1/cleanup-rules/{ruleKey}/runs.
func (s *Server) ListCleanupRuleRuns(w http.ResponseWriter, r *http.Request, ruleKey string, _ gen.ListCleanupRuleRunsParams) {
	rule, err := s.cleanupInstanceRule(r.Context(), ruleKey)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupListRuns(w, r, rule.ID)
}

// RunCleanupRule implements POST /api/v1/cleanup-rules/{ruleKey}/runs.
func (s *Server) RunCleanupRule(w http.ResponseWriter, r *http.Request, ruleKey string) {
	rule, err := s.cleanupInstanceRule(r.Context(), ruleKey)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupTriggerRule(w, r, rule, false)
}

// ExecuteCleanupRule implements POST /api/v1/cleanup-rules/{ruleKey}/execute.
func (s *Server) ExecuteCleanupRule(w http.ResponseWriter, r *http.Request, ruleKey string) {
	rule, err := s.cleanupInstanceRule(r.Context(), ruleKey)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupTriggerRule(w, r, rule, true)
}

// ListCleanupRuleMarks implements GET /api/v1/cleanup-rules/{ruleKey}/marks.
func (s *Server) ListCleanupRuleMarks(w http.ResponseWriter, r *http.Request, ruleKey string, _ gen.ListCleanupRuleMarksParams) {
	rule, err := s.cleanupInstanceRule(r.Context(), ruleKey)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupListMarks(w, r, rule.ID)
}

// ListCleanupRuleExceptions implements GET /api/v1/cleanup-rules/{ruleKey}/exceptions.
func (s *Server) ListCleanupRuleExceptions(w http.ResponseWriter, r *http.Request, ruleKey string, _ gen.ListCleanupRuleExceptionsParams) {
	rule, err := s.cleanupInstanceRule(r.Context(), ruleKey)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupListExceptions(w, r, rule)
}

// DeleteCleanupRuleException implements DELETE /api/v1/cleanup-rules/{ruleKey}/exceptions/{exceptionId}.
func (s *Server) DeleteCleanupRuleException(w http.ResponseWriter, r *http.Request, ruleKey string, exceptionID gen.CleanupExceptionId) {
	rule, err := s.cleanupInstanceRule(r.Context(), ruleKey)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupDeleteException(w, r, rule, exceptionID.String())
}

// ListCleanupRuns implements GET /api/v1/cleanup-runs.
func (s *Server) ListCleanupRuns(w http.ResponseWriter, r *http.Request, _ gen.ListCleanupRunsParams) {
	s.cleanupListRuns(w, r, "")
}

// cleanupRun loads a run the caller may address: a run of a repository's rule with manage (and delete to write) on its repository, any
// other run with the system role admin. A run the caller may not read answers 404.
func (s *Server) cleanupRun(ctx context.Context, id string, write bool) (cleanup.Run, error) {
	svc, rd, err := s.cleanupSvc()
	if err != nil {
		return cleanup.Run{}, err
	}
	run, err := svc.GetRun(ctx, id)
	if err != nil {
		return cleanup.Run{}, err
	}
	admin, err := s.cleanupIsAdmin(ctx)
	if err != nil || admin {
		return run, err
	}
	if run.Scope == cleanup.ScopeRepository && run.RepoID != nil {
		if repo, err := rd.ByID(ctx, *run.RepoID); err == nil {
			actions := []authz.Action{authz.Manage}
			if write {
				actions = append(actions, authz.Delete)
			}
			if err := s.cleanupDecide(ctx, repo.Name, actions...); err != nil {
				return cleanup.Run{}, err
			}
			return run, nil
		}
	}
	return cleanup.Run{}, errs.E(errs.NotFound, errs.CodeNotFound, "The cleanup run does not exist.")
}

// GetCleanupRun implements GET /api/v1/cleanup-runs/{runId}.
func (s *Server) GetCleanupRun(w http.ResponseWriter, r *http.Request, runID gen.CleanupRunId) {
	run, err := s.cleanupRun(r.Context(), runID.String(), false)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, s.cleanupRunRep(r.Context(), run))
}

// cleanupRunItemRep is a CleanupRunItem.
type cleanupRunItemRep struct {
	Seq              int64      `json:"seq"`
	Repository       string     `json:"repository"`
	Package          string     `json:"package"`
	Version          string     `json:"version"`
	Path             string     `json:"path"`
	Status           string     `json:"status"`
	SizeBytes        int64      `json:"sizeBytes"`
	BytesFreed       int64      `json:"bytesFreed"`
	CreatedAt        *time.Time `json:"createdAt"`
	LastDownloadedAt *time.Time `json:"lastDownloadedAt"`
	// RevisedAt is the time of the revision the item is, null for every other unit.
	RevisedAt *time.Time `json:"revisedAt"`
	Message   *string    `json:"message"`
	// Reasons are why a kept item was kept (Q-STOR-790); empty for every other status.
	Reasons []cleanupReasonRep `json:"reasons"`
}

// cleanupReasonRep is a CleanupKeptReason.
type cleanupReasonRep struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

// cleanupItemRep is a run's item as the API answers it.
func cleanupItemRep(it cleanup.RunItem) cleanupRunItemRep {
	out := cleanupRunItemRep{
		Seq: it.Seq, Repository: it.Repository, Package: it.Package, Version: it.Version, Path: it.Path, Status: it.Status,
		SizeBytes: it.Size, BytesFreed: it.BytesFreed, CreatedAt: it.CreatedAt, LastDownloadedAt: it.LastDownloadAt, RevisedAt: it.RevisedAt, Message: it.Message,
		Reasons: make([]cleanupReasonRep, len(it.Reasons)),
	}
	for i, r := range it.Reasons {
		out.Reasons[i] = cleanupReasonRep{Kind: r.Kind, Detail: r.Detail}
	}
	return out
}

// ListCleanupRunItems implements GET /api/v1/cleanup-runs/{runId}/items.
func (s *Server) ListCleanupRunItems(w http.ResponseWriter, r *http.Request, runID gen.CleanupRunId, _ gen.ListCleanupRunItemsParams) {
	ctx := r.Context()
	run, err := s.cleanupRun(ctx, runID.String(), false)
	var lq ListQuery
	if err == nil {
		lq, err = ParseList(r, ListSpec{Filters: []string{"status"}}, s.o.API.Paging)
	}
	var after int64
	if err == nil && lq.After != nil {
		if len(lq.After) != 1 {
			err = invalidCursor()
		} else if after, err = strconv.ParseInt(lq.After[0], 10, 64); err != nil {
			err = invalidCursor()
		}
	}
	var items []cleanup.RunItem
	if err == nil {
		svc, _, _ := s.cleanupSvc()
		items, err = svc.RunItems(ctx, run.ID, lq.First("status"), after, lq.FetchLimit())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	page := NewPage(lq, items, func(it cleanup.RunItem) []string { return []string{strconv.FormatInt(it.Seq, 10)} })
	WritePage(w, r, MapPage(page, cleanupItemRep))
}

// csvSafeRow is a row with every cell defused (csvSafe): a package's name, a path and a message come from whoever deployed.
func csvSafeRow(row []string) []string {
	out := make([]string, len(row))
	for i, v := range row {
		out[i] = csvSafe(v)
	}
	return out
}

// GetCleanupRunReport implements GET /api/v1/cleanup-runs/{runId}/report: the run's items as CSV, streamed.
func (s *Server) GetCleanupRunReport(w http.ResponseWriter, r *http.Request, runID gen.CleanupRunId) {
	ctx := r.Context()
	run, err := s.cleanupRun(ctx, runID.String(), false)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	svc, _, _ := s.cleanupSvc()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="cleanup-run-`+run.ID+`.csv"`)
	cw := csv.NewWriter(w)
	cw.UseCRLF = true
	if err := svc.Report(ctx, run.ID, func(row []string) error { return cw.Write(csvSafeRow(row)) }); err != nil {
		httpserver.Logger(ctx).Warn("the cleanup run's report was cut short", "run", run.ID, "error", err)
	}
	cw.Flush()
}

// StopCleanupRun implements POST /api/v1/cleanup-runs/{runId}/stop.
func (s *Server) StopCleanupRun(w http.ResponseWriter, r *http.Request, runID gen.CleanupRunId) {
	ctx := r.Context()
	run, err := s.cleanupRun(ctx, runID.String(), true)
	if err == nil {
		svc, _, _ := s.cleanupSvc()
		run, err = svc.Stop(ctx, run.ID, cleanupCaller(r))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusAccepted, s.cleanupRunRep(ctx, run))
}

// KeepCleanupMark implements POST /api/v1/cleanup-marks/{markId}/keep: `delete` on the marked version (its package and lead file), or
// on the marked file; a mark of a version the caller cannot read answers 404.
func (s *Server) KeepCleanupMark(w http.ResponseWriter, r *http.Request, markID gen.CleanupRunId) {
	ctx := r.Context()
	svc, _, err := s.cleanupSvc()
	var m cleanup.MarkTarget
	found := false
	if err == nil {
		m, found, err = svc.Mark(ctx, markID.String())
	}
	if err == nil && !found {
		err = errs.E(errs.NotFound, errs.CodeNotFound, "The mark does not exist.")
	}
	if err == nil {
		err = s.cleanupDecideKeep(ctx, m)
	}
	var id string
	if err == nil {
		id, err = svc.Keep(ctx, m, cleanupCaller(r))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]string{"exceptionId": id})
}

// cleanupDecideKeep decides delete on the version a mark names.
func (s *Server) cleanupDecideKeep(ctx context.Context, m cleanup.MarkTarget) error {
	ctx, acc, err := requestHolder(ctx, s.o.Repositories.Authz, m.Repo.Name)
	if err != nil {
		return err
	}
	if acc == nil {
		return errNoDecisionPoint()
	}
	c := authz.Coordinate{
		Repository: m.Repo.Name, Format: m.Repo.Format, Kind: authz.KindWrite, Package: m.Package, Version: m.Version,
		Path: m.Path, Actions: []authz.Action{authz.Delete},
	}
	return hiddenOr(ctx, acc, m.Repo.Name, acc.Decide(ctx, c).Err())
}

// scheduledDeletion is the member cleanup of a unit's read: the first of the unit's marks, which come in the order of their time (the
// earliest deletion first, one the button executes last); nil without one.
func scheduledDeletion(marks []cleanup.UnitMark) *gen.ScheduledDeletion {
	if len(marks) == 0 {
		return nil
	}
	m := marks[0]
	id, err := uuid.Parse(m.MarkID)
	if err != nil {
		return nil
	}
	out := &gen.ScheduledDeletion{
		Scheduled: true, MarkId: id, Rule: m.RuleKey, Scope: gen.ScheduledDeletionScope(m.Scope), Repository: m.Repo.String(),
		MarkedAt: m.MarkedAt, ExecuteAt: m.ExecuteAt,
	}
	if v := m.Version; v != nil {
		out.Version = &gen.ScheduledDeletionVersion{Format: v.Format, Key: v.Package, Name: v.DisplayName, Version: v.Version}
	}
	return out
}

// markShown names the repository of a mark that a read of the addressed repository answered as the caller is told it: a virtual
// repository's member not on an endpoint with exposure rules (R-EP-018).
func markShown(d *gen.ScheduledDeletion, sub authz.Subject, addressed qname.Repo) {
	if d != nil && sub.ExposureRules {
		d.Repository = addressed.String()
	}
}

// earliestMark is the mark of a repository's rows that is deleted first (storage.md Q-STOR-798): of their first marks, the earliest
// time, one the button executes after every timed one, the earlier mark between equals.
func earliestMark(ids []int64, marks map[int64][]cleanup.UnitMark) []cleanup.UnitMark {
	var out []cleanup.UnitMark
	for _, id := range ids {
		ms := marks[id]
		if len(ms) == 0 {
			continue
		}
		if len(out) == 0 || markBefore(ms[0], out[0]) {
			out = ms[:1]
		}
	}
	return out
}

// markBefore reports whether a is deleted before b: a time before none, an earlier time, then the earlier mark.
func markBefore(a, b cleanup.UnitMark) bool {
	switch {
	case a.ExecuteAt != nil && b.ExecuteAt == nil:
		return true
	case a.ExecuteAt == nil && b.ExecuteAt != nil:
		return false
	case a.ExecuteAt != nil && !a.ExecuteAt.Equal(*b.ExecuteAt):
		return a.ExecuteAt.Before(*b.ExecuteAt)
	}
	return a.MarkedAt.Before(b.MarkedAt)
}

// addVersionListCleanup sets the member cleanup of a page of versions (R-STOR-041): one statement for the page's rows, each entry the
// mark of the row whose date it shows (the filtered repository's in a narrowed list). A replica without the engine sets none.
func (s *Server) addVersionListCleanup(ctx context.Context, page []view.VersionSummary, out []gen.PackageVersionSummary) error {
	svc := s.o.Cleanup.Service
	if svc == nil {
		return nil
	}
	ids := make([]int64, 0, len(page))
	for _, v := range page {
		// A remote OCI repository's cached tag is named by the negative id of its cache entry (formats/oci.md Q-OCI-342).
		if v.ShownID != 0 {
			ids = append(ids, v.ShownID)
		}
	}
	marks, err := svc.MarksOfVersions(ctx, ids)
	if err != nil {
		return err
	}
	for i, v := range page {
		out[i].Cleanup = scheduledDeletion(marks[v.ShownID])
	}
	return nil
}

// addVersionCleanup sets the member cleanup of a version's page and of each repository that holds it (R-STOR-041, Q-STOR-798), one
// statement for every row the caller sees, and revisionCleanup of the revisions of the row the version is described by, whose revisions the
// read lists, one statement for a format that has them.
func (s *Server) addVersionCleanup(ctx context.Context, d view.VersionDetail, out *gen.PackageVersion) error {
	svc := s.o.Cleanup.Service
	if svc == nil {
		return nil
	}
	ids := []int64{}
	if d.VersionID != 0 {
		ids = append(ids, d.VersionID)
	}
	for _, r := range d.Repositories {
		ids = append(ids, r.VersionIDs...)
	}
	marks, err := svc.MarksOfVersions(ctx, ids)
	if err != nil {
		return err
	}
	versionCleanups(d, marks, out)
	if d.VersionID == 0 {
		return nil
	}
	revisions, err := svc.MarksOfRevisions(ctx, d.Format, []int64{d.VersionID})
	if err != nil {
		return err
	}
	var of []gen.RevisionScheduledDeletion
	for _, r := range revisions[d.VersionID] {
		if c := scheduledDeletion([]cleanup.UnitMark{r.Mark}); c != nil {
			of = append(of, gen.RevisionScheduledDeletion{Revision: r.Revision, Cleanup: *c})
		}
	}
	if of != nil {
		out.RevisionCleanup = &of
	}
	return nil
}

// versionCleanups sets the members cleanup of a version's read from its rows' marks: the version's of the row it is described by, each
// physical repository's the earliest of its rows'; a virtual repository's entry carries none, as it holds no row (Q-STOR-798).
// out.Repositories are d.Repositories in their order.
func versionCleanups(d view.VersionDetail, marks map[int64][]cleanup.UnitMark, out *gen.PackageVersion) {
	out.Cleanup = scheduledDeletion(marks[d.VersionID])
	for i, r := range d.Repositories {
		if i >= len(out.Repositories) {
			break
		}
		out.Repositories[i].Cleanup = scheduledDeletion(earliestMark(r.VersionIDs, marks))
	}
}

// itemMarks reads the marks that delete files (*cleanup.Service): one statement for every file asked.
type itemMarks interface {
	MarksOfItems(ctx context.Context, ids []int64) (map[int64][]cleanup.UnitMark, error)
}

// itemMarksOf is the engine's reader of files' marks, nil on a replica without the engine.
func (s *Server) itemMarksOf() itemMarks {
	if s.o.Cleanup.Service == nil {
		return nil
	}
	return s.o.Cleanup.Service
}

// itemCleanup is the member cleanup of a file's read (Q-STOR-798, Q-STOR-803): the file's own mark, which a rule of a format without
// versions sets (R-STOR-039), or its version's, with the version (Q-STOR-803); nil for a folder, without a mark and on a replica
// without the engine.
func itemCleanup(ctx context.Context, svc itemMarks, it items.Item) (*gen.ScheduledDeletion, error) {
	if svc == nil || it.Kind != items.KindFile || it.ID <= 0 {
		return nil, nil
	}
	marks, err := svc.MarksOfItems(ctx, []int64{it.ID})
	if err != nil {
		return nil, err
	}
	return scheduledDeletion(marks[it.ID]), nil
}

// childrenCleanup sets the member cleanup of each file of a folder's page (Q-STOR-798, Q-STOR-803): one statement for the page's files,
// a file of a package version carrying its version's mark. A replica without the engine sets none.
func childrenCleanup(ctx context.Context, svc itemMarks, reps []childRep) error {
	if svc == nil {
		return nil
	}
	ids := make([]int64, 0, len(reps))
	for _, c := range reps {
		if c.Kind == items.KindFile && c.ID > 0 {
			ids = append(ids, c.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	marks, err := svc.MarksOfItems(ctx, ids)
	if err != nil {
		return err
	}
	childCleanups(reps, marks)
	return nil
}

// childCleanups sets each file's member cleanup of a folder's page from the files' marks; a folder carries none.
func childCleanups(reps []childRep, marks map[int64][]cleanup.UnitMark) {
	for i, c := range reps {
		if c.Kind == items.KindFile {
			reps[i].Cleanup = scheduledDeletion(marks[c.ID])
		}
	}
}

// cleanupDraftPreviewRep is the answer of the preview of an unsaved rule (CleanupDraftPreview).
type cleanupDraftPreviewRep struct {
	Status     string              `json:"status"`
	Evaluated  int64               `json:"evaluated"`
	Selected   int64               `json:"selected"`
	Bytes      int64               `json:"bytes"`
	BytesFreed int64               `json:"bytesFreed"`
	Items      []cleanupRunItemRep `json:"items"`
	More       bool                `json:"more"`
	Kept       int64               `json:"kept"`
	KeptItems  []cleanupRunItemRep `json:"keptItems"`
	Error      *cleanupRunErr      `json:"error"`
	Warnings   []cleanupWarningRep `json:"warnings"`
}

// cleanupPreviewDraft answers the preview of an unsaved rule in its target (Q-STOR-554): nothing is stored, no event is written.
func (s *Server) cleanupPreviewDraft(w http.ResponseWriter, r *http.Request, t cleanup.Target) {
	svc, _, err := s.cleanupSvc()
	var in cleanup.Input
	if err == nil {
		in, err = s.cleanupReadRuleBody(w, r)
	}
	var p cleanup.DraftPreview
	if err == nil {
		p, err = svc.PreviewDraft(r.Context(), t, in)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, cleanupDraftRep(p))
}

// cleanupDraftRep is the answer of an unsaved rule's preview: its counts, its first selected and its first kept units, its warnings.
func cleanupDraftRep(p cleanup.DraftPreview) cleanupDraftPreviewRep {
	out := cleanupDraftPreviewRep{
		Status: p.Status, Evaluated: p.Evaluated, Selected: p.Selected, Bytes: p.Bytes, BytesFreed: p.BytesFreed, More: p.More,
		Kept: p.Kept, Items: make([]cleanupRunItemRep, 0, len(p.Items)), KeptItems: make([]cleanupRunItemRep, 0, len(p.KeptItems)),
		Warnings: make([]cleanupWarningRep, 0, len(p.Warnings)),
	}
	for _, it := range p.Items {
		out.Items = append(out.Items, cleanupItemRep(it))
	}
	for _, it := range p.KeptItems {
		out.KeptItems = append(out.KeptItems, cleanupItemRep(it))
	}
	for _, wr := range p.Warnings {
		out.Warnings = append(out.Warnings, cleanupWarningRep{Code: wr.Code, Detail: wr.Detail})
	}
	if p.Code != "" {
		out.Error = &cleanupRunErr{Code: p.Code, Detail: p.Detail}
	}
	return out
}

// PreviewRepositoryCleanupRule implements POST …/cleanup-rules/preview: what an unsaved rule of the repository would select. It needs
// what a create needs (manage and delete, or admin).
func (s *Server) PreviewRepositoryCleanupRule(w http.ResponseWriter, r *http.Request, projectKey string, repoKey string) {
	repo, err := s.cleanupRepo(r.Context(), projectKey, repoKey, true)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.cleanupPreviewDraft(w, r, cleanup.Target{Repo: repo})
}

// PreviewCleanupRule implements POST /api/v1/cleanup-rules/preview: what an unsaved instance-wide rule would select (role admin).
func (s *Server) PreviewCleanupRule(w http.ResponseWriter, r *http.Request) {
	s.cleanupPreviewDraft(w, r, cleanup.Target{})
}
