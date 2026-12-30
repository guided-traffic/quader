package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
)

// The mirror's status and run operations (R-REPO-056, work package D of docs/developer/mirror.md). The status is read from
// PostgreSQL by whichever replica answers, so it is the same on every replica; the run records a request in the columns
// pass_requested_* of mirror_state and enqueues one job of the kind mirror.KindPass, both in the transaction that also
// writes the audit event mirror.pass_requested. No operation here writes another column of mirror_state: the engine owns
// them, and a pass started by the run reads the request when it claims the repository.
//
// Neither operation can be declared as one permission or one repository action, because each allows a disjunction the
// declaration forms cannot express (repositories:read-config, manage on the repository, or the role Owner in its project), so both declare only that the caller is authenticated and decide
// here, as the cache entry list does (Q-OPS-155, Q-API-199).

// MirrorServices are the services of the mirror operations; the zero value reads and writes through Services.Store.
type MirrorServices struct {
	// State reads the status row and records a request. Nil: the PostgreSQL implementation over Services.Store.
	State MirrorState
	// Repositories looks a repository up with its remote section. Nil: Repositories.Service.
	Repositories MirrorRepositories
}

// MirrorTarget is the repository a mirror operation addresses: its numeric ID, its class and, for a remote one, the
// effective remote section (R-REPO-050).
type MirrorTarget struct {
	ID       int64
	Key      qname.Repo
	Class    repository.Class
	Settings repository.RemoteSettings
	// Unbounded is the URL of the well-known upstream of a mirror that has no bound of R-REPO-052 (repository.UnboundedMirror),
	// empty when it has one or is no mirror (Q-CUR-43).
	Unbounded string
}

// MirrorRepositories looks a repository up by key; 404 repository_not_found when there is none.
type MirrorRepositories interface {
	Target(ctx context.Context, key qname.Repo) (MirrorTarget, error)
}

// serviceTargets implements MirrorRepositories over the repository service.
type serviceTargets struct{ svc *repository.Service }

func (t serviceTargets) Target(ctx context.Context, key qname.Repo) (MirrorTarget, error) {
	st, err := t.svc.Get(ctx, key)
	if err != nil {
		return MirrorTarget{}, err
	}
	id, err := parseRepositoryID(st.Repository.ID)
	if err != nil {
		return MirrorTarget{}, err
	}
	out := MirrorTarget{ID: id, Key: st.Repository.Name, Class: st.Repository.Class}
	if out.Class != repository.Remote {
		return out, nil
	}
	rs, ok := st.Repository.Remote()
	if !ok {
		return MirrorTarget{}, errs.E(errs.Internal, errs.CodeInternal, "The remote section of the repository could not be read.")
	}
	out.Settings = rs
	out.Unbounded, _ = repository.UnboundedMirror(nil, st.Repository)
	return out, nil
}

// MirrorState is the database access of the mirror operations.
type MirrorState interface {
	// Status reads the row of one repository, whether or not the dispatch has created its mirror_state row yet.
	Status(ctx context.Context, repoID int64) (MirrorRow, error)
	// RequestPass records a request of the run operation in tx: the columns pass_requested_* and no other.
	RequestPass(ctx context.Context, tx meta.Tx, repoID int64, requestedBy string, full bool) error
	// Failures reads up to limit of the repository's pending names that keep a failure, the latest first, after the one after
	// names (nil: from the first), R-REPO-086.
	Failures(ctx context.Context, repoID int64, after *MirrorFailure, limit int) ([]MirrorFailure, error)
	// Skipped reads up to limit of the versions the repository's passes left out, by package and version, after the one after names
	// (zero: from the first), Q-REPO-69110.
	Skipped(ctx context.Context, repoID int64, after MirrorSkipped, limit int) ([]MirrorSkipped, error)
}

// MirrorSkipped is a version a pass left out (Q-REPO-69110): the reason of the format's contract (discover.SkipReason) and its sentence.
type MirrorSkipped struct {
	Name, Version, Reason, Detail string
	At                            time.Time
}

// MirrorFailure is a pending name of a mirror that keeps a failure (R-REPO-086): the attempts of the current pass, the failure in
// the download queue's form and its time, the order of the list.
type MirrorFailure struct {
	Name     string
	Attempts int
	Failure  remotecuration.Failure
	At       time.Time
}

// MirrorRow is what the status reads: the mirror_state row (HasState false: none yet, every other member zero), the job
// that owns the pass in progress, the pending names and the repository's usage.
type MirrorRow struct {
	HasState bool

	NextPassAt     *time.Time
	LastFullPassAt *time.Time
	// LastPass is the stored summary of the last complete pass, a JSON object of the members of the schema MirrorPassSummary.
	LastPass []byte

	PassStartedAt     *time.Time
	PassKind          string
	PassMethod        string
	PassJobID         string
	PassDiscoveryDone bool
	PassNames         int64
	PassPackagesDone  int64
	PassPackagesFail  int64
	PassItemsStored   int64
	PassBytesStored   int64
	// PassIndexesRead of PassIndexesTotal package indexes are read; the total is 0 while the pass reads none.
	PassIndexesRead  int
	PassIndexesTotal int

	ConsecutiveFailures int
	LastErrorAt         *time.Time
	LastErrorCode       string
	LastError           string

	RateLimitedUntil    *time.Time
	RateLimitWaits      int64
	RateLimitWaitSecs   int64
	LastRateLimitAt     *time.Time
	LastRateLimitStatus *int

	BoundReached   string
	BoundReachedAt *time.Time

	// JobKind and JobState describe the job of PassJobID; empty when the row of the job is gone.
	JobKind  string
	JobState string

	Pending   int64
	UsedBytes int64
	// VersionsSkipped are the versions the passes left out, as Skipped lists them.
	VersionsSkipped int64
}

// pgMirrorState is the PostgreSQL implementation of MirrorState.
type pgMirrorState struct{ store Store }

// timeOf is the UTC time of a nullable timestamp, nil when it is NULL. The driver's types stay out of this package
// (R-ARCH-026), so the caller passes the two members.
func timeOf(valid bool, t time.Time) *time.Time {
	if !valid {
		return nil
	}
	u := t.UTC()
	return &u
}

func (p pgMirrorState) Status(ctx context.Context, repoID int64) (MirrorRow, error) {
	var r q.MirrorStatusReadRow
	err := p.store.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).MirrorStatusRead(ctx, q.MirrorStatusReadParams{RepoID: repoID, MaxAttempts: mirror.MaxPackageAttempts})
		if err != nil {
			return err
		}
		if len(rows) != 1 {
			return errors.New("the mirror status read returned no row")
		}
		r = rows[0]
		return nil
	})
	if err != nil {
		return MirrorRow{}, err
	}
	row := MirrorRow{
		HasState:          r.HasState,
		NextPassAt:        timeOf(r.NextPassAt.Valid, r.NextPassAt.Time),
		LastFullPassAt:    timeOf(r.LastFullPassAt.Valid, r.LastFullPassAt.Time),
		LastPass:          r.LastPass,
		PassStartedAt:     timeOf(r.PassStartedAt.Valid, r.PassStartedAt.Time),
		PassKind:          r.PassKind.String,
		PassMethod:        r.PassMethod.String,
		PassDiscoveryDone: r.PassDiscoveryDone.Bool,
		PassNames:         r.PassNames.Int64,
		PassPackagesDone:  r.PassPackagesDone.Int64,
		PassPackagesFail:  r.PassPackagesFailed.Int64,
		PassItemsStored:   r.PassItemsStored.Int64,
		PassBytesStored:   r.PassBytesStored.Int64,
		PassIndexesRead:   int(r.PassIndexesRead.Int32),
		PassIndexesTotal:  int(r.PassIndexesTotal.Int32),

		ConsecutiveFailures: int(r.ConsecutiveFailures.Int32),
		LastErrorAt:         timeOf(r.LastErrorAt.Valid, r.LastErrorAt.Time),
		LastErrorCode:       r.LastErrorCode.String,
		LastError:           r.LastError.String,

		RateLimitedUntil:  timeOf(r.RateLimitedUntil.Valid, r.RateLimitedUntil.Time),
		RateLimitWaits:    r.RateLimitWaits.Int64,
		RateLimitWaitSecs: r.RateLimitWaitSeconds.Int64,
		LastRateLimitAt:   timeOf(r.LastRateLimitAt.Valid, r.LastRateLimitAt.Time),

		BoundReached:   r.BoundReached.String,
		BoundReachedAt: timeOf(r.BoundReachedAt.Valid, r.BoundReachedAt.Time),

		JobKind: r.JobKind.String, JobState: r.JobState,
		Pending: r.Pending, UsedBytes: r.UsedBytes, VersionsSkipped: r.VersionsSkipped,
	}
	if r.LastRateLimitStatus.Valid {
		st := int(r.LastRateLimitStatus.Int32)
		row.LastRateLimitStatus = &st
	}
	if r.PassJobID.Valid {
		row.PassJobID = r.PassJobID.String()
	}
	return row, nil
}

func (pgMirrorState) RequestPass(ctx context.Context, tx meta.Tx, repoID int64, requestedBy string, full bool) error {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return errors.New("the mirror request needs a transaction of internal/meta/postgres")
	}
	return q.New(ptx).MirrorRequestPass(ctx, q.MirrorRequestPassParams{RepoID: repoID, RequestedBy: requestedBy, FullPass: full})
}

func (pgMirrorState) failuresParams(repoID int64, after *MirrorFailure, limit int) q.MirrorFailuresListParams {
	arg := q.MirrorFailuresListParams{RepoID: repoID, CursorAt: "1970-01-01T00:00:00Z", RowLimit: int32(max(limit, 1))} //nolint:gosec // a page size, bounded by the caller
	if after != nil {
		arg.HasCursor, arg.CursorAt, arg.CursorName = true, after.At.UTC().Format(time.RFC3339Nano), after.Name
	}
	return arg
}

func (p pgMirrorState) Failures(ctx context.Context, repoID int64, after *MirrorFailure, limit int) ([]MirrorFailure, error) {
	var out []MirrorFailure
	err := p.store.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).MirrorFailuresList(ctx, p.failuresParams(repoID, after, limit))
		if err != nil {
			return err
		}
		out = make([]MirrorFailure, 0, len(rows))
		for _, r := range rows {
			f := MirrorFailure{Name: r.Name, Attempts: int(r.Attempts), At: r.FailedAt.Time.UTC()}
			if err := json.Unmarshal(r.Failure, &f.Failure); err != nil {
				return fmt.Errorf("the failure of the pending name %q does not read: %w", r.Name, err)
			}
			out = append(out, f)
		}
		return nil
	})
	return out, err
}

func (p pgMirrorState) Skipped(ctx context.Context, repoID int64, after MirrorSkipped, limit int) ([]MirrorSkipped, error) {
	var out []MirrorSkipped
	err := p.store.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).MirrorSkippedList(ctx, q.MirrorSkippedListParams{
			RepoID: repoID, CursorName: after.Name, CursorVersion: after.Version, RowLimit: int32(max(limit, 1)), //nolint:gosec // a page size, bounded by the caller
		})
		if err != nil {
			return err
		}
		out = make([]MirrorSkipped, 0, len(rows))
		for _, r := range rows {
			out = append(out, MirrorSkipped{Name: r.Name, Version: r.Version, Reason: r.Reason, Detail: r.Detail, At: r.SkippedAt.Time.UTC()})
		}
		return nil
	})
	return out, err
}

func (s *Server) mirrorState() (MirrorState, error) {
	if st := s.o.Mirror.State; st != nil {
		return st, nil
	}
	if s.o.API.Store == nil {
		return nil, unavailable("The mirror status")
	}
	return pgMirrorState{store: s.o.API.Store}, nil
}

// requireMirrorReader decides who reads the status: a holder of repositories:read-config, an administrator of the
// repository's project, or a caller with manage on the repository (R-REPO-056, as the full configuration read of
// R-REPO-010). The exposure ceiling of the request's endpoint binds a configuration reader like everyone (R-EP-013), and
// a repository hidden from a caller with neither answers 404 (R-AUTHZ-016) through the decision on manage.
func (s *Server) requireMirrorReader(ctx context.Context, key qname.Repo) (context.Context, *edge.Access, error) {
	ctx, acc, err := requestHolder(ctx, s.o.Repositories.Authz, key)
	if err != nil {
		return ctx, nil, err
	}
	if acc == nil {
		return ctx, nil, errNoDecisionPoint()
	}
	cfg, err := s.readsConfig(ctx, key.Project)
	if err != nil {
		return ctx, nil, err
	}
	if cfg {
		return ctx, acc, exposed(acc, key)
	}
	return ctx, acc, hiddenOr(ctx, acc, key, acc.Decide(ctx, manageCoordinate(key)).Err())
}

// mirrorUpstreamReader reports whether a reader of the mirror's status also reads what an upstream wrote into a package's failure
// (R-REPO-086, Q-REPO-696): a holder of manage on the repository (its project's Owner and Maintainers included) or of the system
// role admin, and a holder of repositories:write-config, who may change the remote. A pass has no starter.
func (s *Server) mirrorUpstreamReader(ctx context.Context, acc *edge.Access, key qname.Repo) (bool, error) {
	if downloadManager(ctx, acc, key) {
		return true, nil
	}
	return s.holds(ctx, capabilityWriteConfig)
}

func manageCoordinate(key qname.Repo) authz.Coordinate {
	return authz.Coordinate{Repository: key, Kind: authz.KindWrite, Actions: []authz.Action{authz.Manage}}
}

// hiddenOr turns the refusal of manage into the answer of R-AUTHZ-016: 404 where the caller cannot even read the
// repository and the repository hides its existence, otherwise the refusal itself. The decision on manage alone cannot say
// it, because the table of R-AUTHZ-016 answers a refused manage with 403 whatever else the caller holds; the read decides
// whether the repository is visible. It returns nil for a nil refusal.
func hiddenOr(ctx context.Context, acc *edge.Access, key qname.Repo, refusal error) error {
	if refusal == nil {
		return nil
	}
	if d := acc.Decide(ctx, authz.Coordinate{Repository: key, Kind: authz.KindMetadata, Actions: []authz.Action{authz.Read}}); d.Outcome == authz.DenyHidden {
		return d.Err()
	}
	return refusal
}

// requireMirrorWriter decides who requests a pass: a holder of repositories:write-config, an Owner of the repository's
// project, or a caller with manage on the repository (R-REPO-056, as an update of R-REPO-011). The role Owner is the
// project's administration (R-AUTHZ-026); the Owner of a project is admitted by the first of the two ways that fits, a run
// changes no configuration (Q-API-199). A caller that none of these fits is answered 403, or 404 where the repository is hidden from it
// (R-AUTHZ-016); a holder of repositories:read-config sees every repository and is answered 403.
func (s *Server) requireMirrorWriter(ctx context.Context, key qname.Repo) error {
	ctx, acc, err := requestHolder(ctx, s.o.Repositories.Authz, key)
	if err != nil {
		return err
	}
	if acc == nil {
		return errNoDecisionPoint()
	}
	held, err := s.holds(ctx, capabilityWriteConfig)
	if err != nil {
		return err
	}
	if held {
		return exposed(acc, key)
	}
	if pa, ok := s.o.Access.(ProjectAccess); ok {
		if owns, err := pa.Owns(ctx, key.Project); err != nil {
			return err
		} else if owns {
			return exposed(acc, key)
		}
	}
	refusal := acc.Decide(ctx, manageCoordinate(key)).Err()
	if refusal == nil {
		return nil
	}
	cfg, err := s.readsConfig(ctx, key.Project)
	if err != nil {
		return err
	}
	if cfg {
		return refusal
	}
	return hiddenOr(ctx, acc, key, refusal)
}

// exposed answers 404 for a repository the endpoint of the request does not expose (R-EP-013, R-EP-014).
func exposed(acc *edge.Access, key qname.Repo) error {
	if len(acc.Exposed([]qname.Repo{key})) == 0 {
		return authz.NotFound()
	}
	return nil
}

// mirrorRemote loads the repository and answers 422 not_applicable for a class other than remote.
func (s *Server) mirrorRemote(ctx context.Context, key qname.Repo) (MirrorTarget, error) {
	repos := s.o.Mirror.Repositories
	if repos == nil {
		svc, err := s.repositoryService()
		if err != nil {
			return MirrorTarget{}, err
		}
		repos = serviceTargets{svc: svc}
	}
	t, err := repos.Target(ctx, key)
	if err != nil {
		return MirrorTarget{}, err
	}
	if t.Class != repository.Remote {
		return MirrorTarget{}, errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"Only a remote repository has a mirror; "+strconv.Quote(key.String())+" is a "+string(t.Class)+" repository.")
	}
	return t, nil
}

// GetRepositoryMirror implements GET /api/v1/repositories/{key}/mirror (R-REPO-056).
func (s *Server) GetRepositoryMirror(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string) {
	key := qname.Repo{Project: projectKey, Key: repoKeyText}
	ctx := r.Context()
	state, err := s.mirrorState()
	if err == nil {
		ctx, _, err = s.requireMirrorReader(ctx, key)
	}
	var t MirrorTarget
	if err == nil {
		t, err = s.mirrorRemote(ctx, key)
	}
	var row MirrorRow
	if err == nil {
		row, err = state.Status(ctx, t.ID)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getRepositoryMirror"))
		return
	}
	writeJSON(w, r, http.StatusOK, buildMirrorStatus(t, row))
}

// ListRepositoryMirrorFailures implements GET …/mirror/failures (R-REPO-086): the mirror's pending names that keep a failure, the
// latest first, to the readers of the status; the failure in the download queue's form through the same view, so the line of what
// an upstream wrote is drawn once (failureView), without the earlier attempts the pending row counts itself.
func (s *Server) ListRepositoryMirrorFailures(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, _ gen.ListRepositoryMirrorFailuresParams) {
	key := qname.Repo{Project: projectKey, Key: repoKeyText}
	ctx := r.Context()
	var acc *edge.Access
	state, err := s.mirrorState()
	if err == nil {
		ctx, acc, err = s.requireMirrorReader(ctx, key)
	}
	var t MirrorTarget
	if err == nil {
		t, err = s.mirrorRemote(ctx, key)
	}
	var lq ListQuery
	if err == nil {
		lq, err = ParseList(r, ListSpec{}, s.o.API.Paging)
	}
	var after *MirrorFailure
	if err == nil && lq.After != nil {
		after, err = mirrorFailureCursor(lq.After)
	}
	var rows []MirrorFailure
	if err == nil {
		rows, err = state.Failures(ctx, t.ID, after, lq.FetchLimit())
	}
	var upstream bool
	if err == nil {
		upstream, err = s.mirrorUpstreamReader(ctx, acc, key)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listRepositoryMirrorFailures"))
		return
	}
	page := NewPage(lq, rows, func(f MirrorFailure) []string { return []string{f.At.UTC().Format(time.RFC3339Nano), f.Name} })
	WritePage(w, r, MapPage(page, func(f MirrorFailure) map[string]any { return mirrorFailureView(f, upstream) }))
}

// ListRepositoryMirrorSkipped implements GET …/mirror/skipped (R-REPO-056, Q-REPO-69110): the versions the mirror's passes left out, by
// package and version, to the readers of the status. The detail is the format's sentence, which every reader gets, as a failure's detail.
func (s *Server) ListRepositoryMirrorSkipped(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, _ gen.ListRepositoryMirrorSkippedParams) {
	key := qname.Repo{Project: projectKey, Key: repoKeyText}
	ctx := r.Context()
	state, err := s.mirrorState()
	if err == nil {
		ctx, _, err = s.requireMirrorReader(ctx, key)
	}
	var t MirrorTarget
	if err == nil {
		t, err = s.mirrorRemote(ctx, key)
	}
	var lq ListQuery
	if err == nil {
		lq, err = ParseList(r, ListSpec{}, s.o.API.Paging)
	}
	var after MirrorSkipped
	if err == nil && lq.After != nil {
		if len(lq.After) == 2 {
			after.Name, after.Version = lq.After[0], lq.After[1]
		} else {
			err = invalidCursor()
		}
	}
	var rows []MirrorSkipped
	if err == nil {
		rows, err = state.Skipped(ctx, t.ID, after, lq.FetchLimit())
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listRepositoryMirrorSkipped"))
		return
	}
	page := NewPage(lq, rows, func(v MirrorSkipped) []string { return []string{v.Name, v.Version} })
	WritePage(w, r, MapPage(page, func(v MirrorSkipped) gen.MirrorSkippedVersion {
		return gen.MirrorSkippedVersion{Name: v.Name, Version: v.Version, Reason: gen.MirrorSkippedVersionReason(v.Reason), Detail: v.Detail, At: v.At}
	}))
}

// mirrorFailureView is a failed package as the list answers it (R-REPO-086): permanent where the failure is one every attempt
// repeats, which the pass does not retry (Q-REPO-697).
func mirrorFailureView(f MirrorFailure, upstream bool) map[string]any {
	// Every reader of the status reads the remote's configuration or manages it (requireMirrorReader), so the addresses go to every
	// reader of the failures (Q-CUR-325).
	v := failureView(&f.Failure, failureReader{upstream: upstream, addresses: true}, true)
	delete(v, "earlier") // the pending row counts the attempts of the pass
	permanent := f.Failure.Retry != nil && f.Failure.Retry.Reason == remotecuration.RetryRepeats
	return map[string]any{"name": f.Name, "attempts": f.Attempts, "permanent": permanent, "failure": v, "at": f.At.UTC()}
}

// mirrorFailureCursor reads the keyset position of the list: the last row's failure time and name.
func mirrorFailureCursor(key []string) (*MirrorFailure, error) {
	if len(key) != 2 {
		return nil, invalidCursor()
	}
	at, err := time.Parse(time.RFC3339Nano, key[0])
	if err != nil {
		return nil, invalidCursor()
	}
	return &MirrorFailure{At: at, Name: key[1]}, nil
}

// buildMirrorStatus is the status document of R-REPO-056 from the repository's remote section and the row read.
func buildMirrorStatus(t MirrorTarget, row MirrorRow) gen.MirrorStatus {
	rs := t.Settings
	out := gen.MirrorStatus{
		Mode:           gen.MirrorStatusMode(modeOf(rs)),
		State:          mirrorStateOf(t, row),
		NextPassAt:     row.NextPassAt,
		LastFullPassAt: row.LastFullPassAt,
		Errors: gen.MirrorErrors{
			ConsecutiveFailures: row.ConsecutiveFailures, LastAt: row.LastErrorAt,
			LastCode: mirrorErrorCode(row.LastErrorCode), LastMessage: strPtr(row.LastError),
		},
		RateLimit: gen.MirrorRateLimit{
			Waits: row.RateLimitWaits, WaitSeconds: row.RateLimitWaitSecs, LastAt: row.LastRateLimitAt,
			LastStatus: row.LastRateLimitStatus, Until: aheadOf(row.RateLimitedUntil, time.Now()),
		},
		Bound: gen.MirrorBound{At: row.BoundReachedAt, MaxBytes: rs.Mirror.MaxBytes, UsedBytes: row.UsedBytes},

		VersionsSkipped: row.VersionsSkipped,
	}
	if row.BoundReached != "" {
		k := gen.MirrorBoundKind(row.BoundReached)
		out.Bound.Reached = &k
	}
	if row.PassStartedAt != nil {
		p := gen.MirrorPass{
			Kind: gen.MirrorPassKind(row.PassKind), StartedAt: *row.PassStartedAt, NamesDiscovered: row.PassNames,
			PackagesDone: row.PassPackagesDone, PackagesPending: row.Pending, PackagesFailed: row.PassPackagesFail,
			ItemsStored: row.PassItemsStored, BytesStored: row.PassBytesStored, DiscoveryDone: row.PassDiscoveryDone,
		}
		if row.PassIndexesTotal > 0 {
			p.ReadingIndexes = &gen.MirrorIndexProgress{Read: row.PassIndexesRead, Total: row.PassIndexesTotal}
		}
		if row.PassMethod != "" {
			m := gen.MirrorMethod(row.PassMethod)
			p.Method = &m
		}
		if row.PassJobID != "" && row.JobKind != "" {
			ref := jobReference(row.PassJobID, row.JobKind, row.JobState)
			p.Job = &ref
		}
		out.Pass = &p
	}
	out.LastCompletePass = decodeLastPass(row.LastPass)
	return out
}

func modeOf(rs repository.RemoteSettings) string {
	if rs.Mirrored() {
		return repository.ModeMirror
	}
	return repository.ModePullThrough
}

// aheadOf returns t only while it lies ahead of now: a wait that is over is no rate limit of the status (R-REPO-056).
func aheadOf(t *time.Time, now time.Time) *time.Time {
	if t == nil || !t.After(now) {
		return nil
	}
	return t
}

// mirrorErrorCode is the API's code of a failed pass attempt (one of mirror.Codes(), R-UI-214); nil when none failed.
func mirrorErrorCode(s string) *gen.MirrorErrorsLastCode {
	if s == "" {
		return nil
	}
	c := gen.MirrorErrorsLastCode(s)
	return &c
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// mirrorStateOf derives the state of R-REPO-056. The first that holds wins: off (mode pullThrough), paused, unbounded (a mirror
// of a well-known upstream without a bound, which does not run, Q-CUR-43), failing (three or more failures in a row),
// bound_reached, running (a pass in progress whose job runs), waiting (a pass in progress and no job that runs it), scheduled
// (Q-API-196).
func mirrorStateOf(t MirrorTarget, row MirrorRow) gen.MirrorStatusState {
	rs := t.Settings
	switch {
	case !rs.Mirrored():
		return gen.MirrorStatusStateOff
	case rs.Mirror.Paused:
		return gen.MirrorStatusStatePaused
	case t.Unbounded != "":
		return gen.MirrorStatusStateUnbounded
	case row.ConsecutiveFailures >= mirror.FailingFailures:
		return gen.MirrorStatusStateFailing
	case row.BoundReached != "":
		return gen.MirrorStatusStateBoundReached
	case row.PassStartedAt == nil:
		return gen.MirrorStatusStateScheduled
	case row.JobState == string(gen.JobStateRunning) || row.JobState == string(gen.JobStateCancelling):
		return gen.MirrorStatusStateRunning
	default:
		return gen.MirrorStatusStateWaiting
	}
}

// decodeLastPass reads the summary the engine stored for the last complete pass. A missing, null or unreadable summary is
// no last pass: the status must not fail for a document it only shows (Q-API-197).
func decodeLastPass(raw []byte) *gen.MirrorPassSummary {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	var sum gen.MirrorPassSummary
	if err := json.Unmarshal(raw, &sum); err != nil || sum.Outcome == "" {
		return nil
	}
	sum.StartedAt, sum.FinishedAt = sum.StartedAt.UTC(), sum.FinishedAt.UTC()
	return &sum
}

// RunRepositoryMirror implements POST /api/v1/repositories/{key}/mirror/run (R-REPO-056).
func (s *Server) RunRepositoryMirror(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, _ gen.RunRepositoryMirrorParams) {
	key := qname.Repo{Project: projectKey, Key: repoKeyText}
	ctx := r.Context()
	state, err := s.mirrorState()
	if err == nil && (s.idem == nil || s.o.API.Queue == nil) {
		err = unavailable("The mirror run")
	}
	if err == nil {
		err = s.requireMirrorWriter(ctx, key)
	}
	var in gen.MirrorRunRequest
	var body []byte
	if err == nil {
		body, err = readOptionalBody(w, r, s.bodyLimit())
	}
	if err == nil && body != nil {
		if err = requireJSON(r, MediaJSON); err == nil {
			err = StrictUnmarshal(body, &in)
		}
	}
	var t MirrorTarget
	if err == nil {
		t, err = s.mirrorRemote(ctx, key)
	}
	switch {
	case err != nil:
	case !t.Settings.Mirrored():
		err = errs.E(errs.Conflict, errs.CodeMirrorOff, "The repository "+strconv.Quote(key.String())+" runs in mode pullThrough and has no mirror; set remote.mode to mirror first.")
	case t.Settings.Mirror.Paused:
		err = errs.E(errs.Conflict, errs.CodeMirrorPaused, "The mirror of "+strconv.Quote(key.String())+" is paused; set remote.mirror.paused to false first.")
	case t.Unbounded != "":
		err = errs.E(errs.Unprocessable, errs.CodeMirrorUnbounded, "The mirror of "+strconv.Quote(key.String())+" reads "+t.Unbounded+
			" and has no bound, so it does not run; set remote.mirror.include with patterns that each have a literal prefix, or remote.mirror.maxBytes, first.")
	default:
		var exempt bool
		if exempt, err = s.holds(ctx, capabilityWriteConfig); err == nil {
			err = mirrorRunRefusal(ctx, state, t, time.Now(), exempt)
		}
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.runRepositoryMirror"))
		return
	}
	full := in.Full != nil && *in.Full
	err = s.idem.Do(w, r, body, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
		return s.enqueueMirrorPass(ctx, r, tx, state, t, full)
	}})
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// enqueueMirrorPass enqueues the pass first, so that a pass that is queued or running answers 409 before anything is
// written (a refusal outcome commits with the idempotency row), then records the request and the audit event in the same
// transaction.
func (s *Server) enqueueMirrorPass(ctx context.Context, r *http.Request, tx meta.Tx, state MirrorState, t MirrorTarget, full bool) (Outcome, error) {
	res, err := s.o.API.Queue.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: mirror.KindPass, Args: mirror.PassArgs{Repository: t.Key, RepositoryID: t.ID, Full: full}, DedupKey: mirror.PassKey(t.ID),
		TargetKind: "repository", TargetKey: t.Key.String(), CreatedBy: callerID(ctx),
	})
	if err != nil {
		return Outcome{}, err
	}
	ref := jobReference(res.Job.ID, res.Job.Kind, res.Job.State)
	if !res.Created {
		return Outcome{}, errs.E(errs.Conflict, errs.CodeMirrorPassRunning,
			"A pass of the mirror of "+strconv.Quote(t.Key.String())+" was queued or running when this one was asked for: job "+res.Job.ID+".", errs.WithExtension("job", ref))
	}
	if err := state.RequestPass(ctx, tx, t.ID, callerID(ctx), full); err != nil {
		return Outcome{}, err
	}
	details, _ := json.Marshal(map[string]any{"full": full, "job": res.Job.ID})
	if err := s.recorder().RecordTx(ctx, tx, audit.Event{
		Type: audit.EventMirrorPassRequested, Actor: ActorFrom(httpcaller.PrincipalFrom(ctx)), Outcome: audit.Success, Source: auditSource(r),
		Subject: audit.Subject{Kind: "repository", ID: strconv.FormatInt(t.ID, 10), Name: t.Key.String()}, Repository: t.Key.String(), Details: details,
	}); err != nil {
		return Outcome{}, err
	}
	return Outcome{
		Status: http.StatusAccepted,
		Header: map[string]string{"Location": jobLocation(r, res.Job.ID)},
		Body:   gen.JobReferenceEnvelope{Job: ref},
	}, nil
}

// MirrorRunInterval is the time after the end of a mirror's last pass, complete or failed, before a caller without
// repositories:write-config may request the next one (R-REPO-056, Q-REPO-492): a Maintainer cannot keep an upstream busy with
// back-to-back passes, full ones included.
const MirrorRunInterval = 10 * time.Minute

// mirrorRunRefusal answers 409 mirror_rate_limited while the upstream's wait lies ahead: a pass that is started now would be
// skipped until it is over (R-REPO-054, Q-REPO-187); and, unless exempt, 409 mirror_pass_too_soon while the last pass ended less
// than MirrorRunInterval ago. Both name their end in the extension until.
func mirrorRunRefusal(ctx context.Context, state MirrorState, t MirrorTarget, now time.Time, exempt bool) error {
	row, err := state.Status(ctx, t.ID)
	if err != nil {
		return err
	}
	if until := aheadOf(row.RateLimitedUntil, now); until != nil {
		return errs.E(errs.Conflict, errs.CodeMirrorRateLimited,
			"The upstream of "+strconv.Quote(t.Key.String())+" asked the mirror to wait until "+until.UTC().Format(time.RFC3339)+"; request the pass again after it.",
			errs.WithExtension("until", until.UTC().Format(time.RFC3339)))
	}
	if exempt {
		return nil
	}
	ended := lastPassEnd(row)
	if ended.IsZero() || now.Sub(ended) >= MirrorRunInterval {
		return nil
	}
	until := ended.Add(MirrorRunInterval).UTC().Truncate(time.Second).Add(time.Second)
	return errs.E(errs.Conflict, errs.CodeMirrorPassTooSoon,
		"The last pass of the mirror of "+strconv.Quote(t.Key.String())+" ended less than 10 minutes ago; request the next pass after "+until.Format(time.RFC3339)+".",
		errs.WithExtension("until", until.Format(time.RFC3339)))
}

// lastPassEnd is when the mirror's last pass ended: the later of the last complete pass's end and the last failure.
func lastPassEnd(row MirrorRow) time.Time {
	var ended time.Time
	if sum := decodeLastPass(row.LastPass); sum != nil {
		ended = sum.FinishedAt
	}
	if row.LastErrorAt != nil && row.LastErrorAt.After(ended) {
		ended = *row.LastErrorAt
	}
	return ended
}
