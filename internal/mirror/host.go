package mirror

import (
	"context"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
)

// Host is what the engine needs from the remote engine (internal/proxy) and the format host (internal/formathost) for the
// passes of one process (Q-ARCH-288, docs/developer/mirror.md). The composition root builds it; the engine's tests use a
// fake. Every request it sends is a background request (proxy.PriorityBackground): it takes a background slot of the
// replica within the share B of R-REPO-055 that Pass.Ceiling carries, a client fetch may pre-empt it, its outcomes neither
// move nor reset the circuit of R-REPO-029, and its upstream log record carries flight_role mirror and the pass's job
// (R-REPO-057).
//
// The errors of Upstream's methods and of Fill tell the engine what to do with the request:
//
//   - an error for which discover.AsRateLimited reports true: a rate-limit answer (R-REPO-054), the engine waits, halves its
//     window and repeats the request;
//   - an error wrapping ErrPreempted: a client took the slot (R-REPO-055), the item is fetched again later and is neither a
//     failure nor a rate limit;
//   - a *WaitError: the request was not sent (the circuit is open, the spool refused admission); the engine waits After
//     and repeats it without counting a failure; so it does, after memoryWait, with the refusal of the replica's memory guard, 503
//     server_busy, of a charge the format's reading made (Q-ARCH-179560);
//   - a *RefusedError: the artifact cannot be stored by a background fill until something outside the pass changes (the
//     upstream does not have it, the vulnerability scanning blocks the version, the format's gate or the populate check
//     refuses it); the engine counts it and goes on with the next item, and the package is not a failure;
//   - a *PermanentError: the artifact came back wrong (a digest that does not match the announced one, none to compare it
//     with) and a retry of the pass would fetch it wrong again: the item and the package fail at once, with the reason, and the
//     next pass tries again;
//   - an error wrapping ErrRepositoryChanged: the request was not sent, because another version of the repository is stored than the
//     one it was asked for; the engine reads the repository again and repeats the request with the stored one, or stops as the
//     repository's new state says, and counts no failure;
//   - an error wrapping ErrShuttingDown: the process is shutting down and cancelled the request; the pass stops as if its
//     own context had ended and writes nothing (R-REPO-053, drain);
//   - any other error: a failure of the item (R-REPO-053).
type Host interface {
	// Ready reports whether the host can serve passes in this process. An error is the cause the dispatch and the pass
	// report (logged, the job's error) instead of skipping the repositories; a later call tries again.
	Ready(ctx context.Context) error
	// Lister returns the lister of a format's remote adapter, false when the format does not discover (the catalog fact
	// Mirror, R-REPO-050).
	Lister(format string) (discover.Lister, bool)
	// Admits returns the name check of discover.Scope for one pass: the repository's include and exclude patterns
	// (R-REPO-005), the claims that refuse a name at the remote (R-REPO-023, R-REPO-025 step 2) and the format's name
	// rule, applied to a name the format normalized.
	Admits(ctx context.Context, repo repository.Repository) (func(name string) bool, error)
	// Upstream lends a format the repository's upstream for one pass (discover.Upstream): Get and Document as background
	// requests of the pass.
	Upstream(repo repository.Repository, pass Pass) (discover.Upstream, error)
	// Fill stores one artifact of a plan through the format's artifact gate (BeforeArtifact, the integrity of R-REPO-041)
	// and the remote engine (R-REPO-025 steps 4 to 10) as a background request of the pass. An artifact that is stored
	// already costs no upstream request and answers Present. The fill writes the populate event of a cache fill with the
	// system actor and reason mirror in its transaction (R-REPO-057, Q-REPO-145). It starts a file's step of the attempt's record
	// of exchanges in ctx (Describer.Attempt), so that its failure is told by its own answers, not by the plan's (R-REPO-086).
	Fill(ctx context.Context, repo repository.Repository, pass Pass, item discover.Item) (FillResult, error)
}

// Describer says the failure of a package's attempt in the download queue's words (R-REPO-086, remote-curation.md R-CUR-034 and
// R-CUR-035): Attempt gives the attempt a context in which the remote engine records its exchanges with the upstream, and Describe
// reads them with the error: the class, whose it is, the step, the code, the address without its query, the status, the exchanges
// and the trace. proxy.Attempts implements it; the engine does not import the remote engine (R-ARCH-002).
type Describer interface {
	Attempt(ctx context.Context) context.Context
	Describe(ctx context.Context, err error) remotecuration.Failure
}

// Pass names the pass a background request belongs to.
type Pass struct {
	// JobID is the id of the job that runs the pass: the upstream log record names it (R-REPO-057).
	JobID string
	// Ceiling is the background share B of R-REPO-055 for the repository (proxy.BackgroundShare): the most background
	// fetches of the repository the replica runs at a time.
	Ceiling int
	// IgnoresYield makes the requests ignore the signal mirror_yield (proxy.Request.IgnoresYield): set for a run a client's download
	// waits for, the background fetch of a remote's signatures (Q-SIG-501), never for a pass.
	IgnoresYield bool
}

type tallyKey struct{}

// withStoredTally gives the context of a package's plan the function that counts an artifact the plan stored itself.
func withStoredTally(ctx context.Context, f func(FillResult)) context.Context {
	return context.WithValue(ctx, tallyKey{}, f)
}

// ReportStored counts an artifact that a format's plan caused to be stored while it read it (discover.Upstream.Artifact): one item
// stored, its bytes in the pass's totals and in the byte bound (R-REPO-051, R-REPO-052). The host calls it with the context it
// was given by the plan, and only for an artifact it stored: one that was present already costs nothing and is not reported. A
// context that is not a plan's (a test of a format) reports nothing.
func ReportStored(ctx context.Context, res FillResult) {
	if f, ok := ctx.Value(tallyKey{}).(func(FillResult)); ok && !res.Present {
		f(res)
	}
}

// FillResult is the outcome of a Fill that did not fail.
type FillResult struct {
	// Present is true when the artifact was stored already and no upstream request was sent.
	Present bool
	// Bytes is the size of the artifact the fill stored; 0 when Present.
	Bytes int64
}

// ErrPreempted is wrapped by the error of a background request that a client fetch pre-empted (R-REPO-055): its upstream
// request was cancelled and nothing was stored.
var ErrPreempted = errors.New("mirror: the background fetch was pre-empted by a client fetch")

// ErrRepositoryChanged is wrapped by the error of a background request that was not sent because the version of the repository it was
// asked for is not the stored one (Q-REPO-8400): its holder reads the repository again (repository.ReadStored).
var ErrRepositoryChanged = errors.New("mirror: the repository was changed; it is read again")

// WaitError says that a background request was not sent and can be repeated after a wait that is neither a failure nor a
// rate limit: the circuit of the repository is open (R-REPO-054, Q-REPO-139: the pass reads it and never probes), the
// pace of the remote has no turn to spare (R-REPO-3270), or the spool refused admission or the replica's memory had no room
// (R-REPO-052: retried after 5 s).
type WaitError struct {
	// After is how long the engine waits before it repeats the request.
	After time.Duration
	// Reason is circuit_open, upstream_pause, spool_busy, server_busy or upstream_pace.
	Reason string
}

func (e *WaitError) Error() string { return "mirror: background request deferred: " + e.Reason }

// memoryWait is how long the engine waits before it repeats a request whose reading found no room in the replica's memory, beside the time
// the charge waited itself.
const memoryWait = 5 * time.Second

// waitOf is how long the engine waits before it repeats the request that ended with err, for an error that is a wait: a *WaitError, or the
// memory guard's refusal of a charge (Host).
func waitOf(err error) (after time.Duration, ok bool) {
	var w *WaitError
	if errors.As(err, &w) {
		return w.After, true
	}
	if e, is := errs.As(err); is && e.Kind == errs.Unavailable && e.Code == errs.CodeServerBusy {
		return memoryWait, true
	}
	return 0, false
}

// The reasons of a WaitError.
const (
	WaitCircuitOpen   = "circuit_open"
	WaitUpstreamPause = "upstream_pause"
	WaitSpoolBusy     = "spool_busy"
	WaitServerBusy    = "server_busy"
	WaitPace          = "upstream_pace"
)

// RefusedError says that a background fill cannot store the artifact, and will not until something outside the pass
// changes: the engine counts it in quader_mirror_items_total{result="refused"} and goes on with the next item of the plan.
type RefusedError struct {
	// Reason is one of the Refused constants.
	Reason string
}

func (e *RefusedError) Error() string { return "mirror: background fill refused: " + e.Reason }

// PermanentError says that a background fill failed in a way the attempts of the pass do not change: the package is counted
// failed after this attempt instead of after MaxPackageAttempts, so a tampered upstream does not keep a pass busy.
type PermanentError struct {
	// Cause is the engine's error; its message is what the package records.
	Cause error
}

func (e *PermanentError) Error() string {
	return "mirror: background fill failed permanently: " + e.Cause.Error()
}

func (e *PermanentError) Unwrap() error { return e.Cause }

// The reasons of a RefusedError.
const (
	// RefusedNotFound: the upstream does not have the artifact (404, 410, a negative entry, gone).
	RefusedNotFound = "not_found"
	// RefusedBlocked: the vulnerability scanning blocks the version (R-VULN-015).
	RefusedBlocked = "blocked"
	// RefusedGate: the format's artifact gate refuses it (a removed version, an integrity mismatch it announces).
	RefusedGate = "gate_refused"
	// RefusedPopulate: the populate check refuses the fill (R-AUTHZ-008).
	RefusedPopulate = "populate_denied"
	// RefusedPatterns: the repository's include and exclude patterns do not admit the artifact's package or path (R-REPO-005): a
	// background fill keeps them as a client's fetch does (R-REPO-065).
	RefusedPatterns = "not_admitted"
	// RefusedInvalidPath: the path breaks the rules of a client's path (R-ARCH-005), the code a client's request with it is answered
	// (repositories-and-proxy.md Q-REPO-602).
	RefusedInvalidPath = "invalid_path"
)

// ErrShuttingDown is wrapped by the error of a background request that the process's shutdown cancelled: the pass stops
// and writes nothing, so that the job is released with its attempt unchanged (R-REPO-053, R-ARCH-024).
var ErrShuttingDown = errors.New("mirror: the process is shutting down")

// WithStoredTally gives a context the function that counts an artifact a format's reading of a version stored through
// Upstream.Artifact (ReportStored): the background download of a probe counts the manifests it read to find the content
// (repositories-and-proxy.md R-REPO-065) as a pass counts what its plan stored.
func WithStoredTally(ctx context.Context, f func(FillResult)) context.Context {
	return withStoredTally(ctx, f)
}
