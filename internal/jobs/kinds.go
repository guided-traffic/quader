package jobs

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"sync"
	"time"
)

// DedupMode is how an enqueue treats a job with the same key (R-ARCH-016).
type DedupMode string

const (
	// NoDedup has no key.
	NoDedup DedupMode = ""
	// Exclusive allows no new job while one with the same key is queued or
	// running; a conflicting enqueue returns the existing job.
	Exclusive DedupMode = "exclusive"
	// Coalesce allows at most one waiting job while another runs, so work that
	// arrives during a run is not lost. Jobs with one key never run together.
	Coalesce DedupMode = "coalesce"
)

// Handler runs one attempt of a job. It must be idempotent (delivery is at
// least once) and stop when ctx ends; context.Cause(ctx) tells why: a lost
// lease, a cancellation, a release for shutdown or a timeout. A handler that
// returns an error because of a release has its job released, not failed.
type Handler func(ctx context.Context, r *Run) error

// KindSpec registers one job kind, or declares it without the handler and the reaped hook ([DeclareKind]).
type KindSpec struct {
	// Handler is required in a registration and absent from a declaration.
	Handler Handler
	// Reaped is told of a job of the kind whose worker died on its last attempt: the reaper has ended it failed, and no handler will say
	// what became of the run. The replica whose reaper ended the job calls it once, after the job's row is written, with the row and
	// within the time of a reaper pass. It is best effort: an error is the hook's to log, and a replica that dies between
	// the two calls nothing. It must not run long: the reaper waits for it.
	Reaped func(ctx context.Context, j Job)
	// Queue defaults to "default". Its worker slots come from jobs.workers.
	Queue string
	// Timeout bounds one attempt; zero means none.
	Timeout time.Duration
	// MaxAttempts defaults to 10.
	MaxAttempts int
	// DedupMode is the enqueue mode of the kind. With a mode, an enqueue without
	// an explicit key uses the kind's name as the key.
	DedupMode DedupMode
	// HandsOver lets a job of the kind that ends superseded give its checkpoint to the job that waits behind it, which goes on from it. A
	// kind says so only when a job can tell from its own reads that a checkpoint still holds for what it was enqueued for.
	HandsOver bool
	// Waits says of a failed attempt's error whether it is the installation's and not the job's, so that the job waits for it to end and
	// spends no attempt ([Wait]); the zero Wait lets the attempt count. Nil for a kind whose work something else starts again. It only
	// reads the error, so a declaration carries it. It is not asked about a permanent error or a run that reached its timeout.
	Waits func(err error) Wait
	// Priority defaults to 100; lower runs first.
	Priority int
}

// Wait is how a job waits after an attempt that failed for a reason outside the job: it returns to queued with the attempts it had, after
// a quarter of the time it has waited, at least 15 s and at most 10 min, and at least four times as long as the attempt ran.
type Wait struct {
	// Reason is what the job waits for, as its error names it ("store_full"); empty when the attempt counts.
	Reason string
	// AtMost bounds the time since the first such failure, after which the attempts count again; zero means no bound.
	AtMost time.Duration
}

// TaskSpec registers a periodic task (R-ARCH-016, R-OPS-019). The scheduler
// enqueues the task's latest due slot as a job of Kind with dedup key = the task
// name unless the spec names another, in the kind's dedup mode (Exclusive for a
// kind without one, Q-ARCH-1361). maintenance.tasks.<name> in
// the configuration overrides Enabled and Schedule.
type TaskSpec struct {
	// Kind is the job kind to enqueue; defaults to the task's name, because a
	// kind that a maintenance task enqueues carries the task's name.
	Kind string
	// Schedule is the default five-field cron expression (UTC).
	Schedule string
	// Disabled makes the task off unless the configuration enables it.
	Disabled bool
	// Args is the job's args, any JSON-encodable value.
	Args any
	// DedupKey overrides the default key (the task name), for tasks that share
	// one key, such as gc and gc-full.
	DedupKey string
	// ManualOnly marks a task without a schedule: the scheduler never enqueues
	// it and it runs only through POST /api/v1/system/tasks/{name}/run
	// (R-OPS-019, for example secrets-reencrypt). Schedule must be empty, and a
	// maintenance.tasks.<name> entry for it is a configuration error.
	ManualOnly bool
	// Mutating marks a task that deletes or rewrites content or caches (garbage collection, sweeps, the fold of cache
	// invalidations). The scheduler enqueues none of them while the installation is in read-only maintenance mode (R-OPS-024); a run
	// already in progress finishes, and a missed slot is not caught up.
	Mutating bool
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_.:-]{0,62}$`)

// Registry holds the kinds and tasks of a process. It is filled at
// initialisation and frozen before the replica serves; registering afterwards
// panics. [Default] is the process-wide registry; tests use their own.
type Registry struct {
	mu     sync.RWMutex
	kinds  map[string]KindSpec
	tasks  map[string]TaskSpec
	frozen bool
}

// NewRegistry creates an empty registry.
func NewRegistry() *Registry {
	return &Registry{kinds: map[string]KindSpec{}, tasks: map[string]TaskSpec{}}
}

// Default is the process-wide registry that RegisterKind and RegisterTask fill.
var Default = NewRegistry()

// RegisterKind registers a kind in [Default].
func RegisterKind(kind string, spec KindSpec) { Default.RegisterKind(kind, spec) }

// RegisterTask registers a task in [Default].
func RegisterTask(name string, spec TaskSpec) { Default.RegisterTask(name, spec) }

// Freeze freezes [Default]; the composition root calls it before it serves.
func Freeze() { Default.Freeze() }

// normalize fills the defaults of a kind's spec: the queue "default", ten attempts and priority 100. RegisterKind and DeclareKind
// store the result.
func normalize(spec KindSpec) KindSpec {
	if spec.Queue == "" {
		spec.Queue = "default"
	}
	if spec.MaxAttempts == 0 {
		spec.MaxAttempts = 10
	}
	if spec.Priority == 0 {
		spec.Priority = 100
	}
	return spec
}

// checked is the spec with its defaults, after the checks a registration and a declaration share; it panics on a bad name, an unknown
// dedup mode or fewer than one attempt.
func checked(kind string, spec KindSpec) KindSpec {
	if !namePattern.MatchString(kind) {
		panic(kindError(kind, "invalid name"))
	}
	switch spec.DedupMode {
	case NoDedup, Exclusive, Coalesce:
	default:
		panic(kindError(kind, "unknown dedup mode %q", spec.DedupMode))
	}
	spec = normalize(spec)
	if spec.MaxAttempts < 1 {
		panic(kindError(kind, "MaxAttempts %d", spec.MaxAttempts))
	}
	return spec
}

// sameSpec reports whether two specs agree in every member but the handler and the reaped hook: what a job's row and its run take from
// the kind. Of Waits it compares that both have one or none, as functions have no equality.
func sameSpec(a, b KindSpec) bool {
	return a.Queue == b.Queue && a.Timeout == b.Timeout && a.MaxAttempts == b.MaxAttempts && a.DedupMode == b.DedupMode &&
		a.HandsOver == b.HandsOver && (a.Waits == nil) == (b.Waits == nil) && a.Priority == b.Priority
}

func describe(s KindSpec) string {
	return fmt.Sprintf("queue %s, mode %q, hands over %v, waits %v, %d attempts, priority %d, timeout %s", s.Queue, s.DedupMode, s.HandsOver, s.Waits != nil,
		s.MaxAttempts, s.Priority, s.Timeout)
}

// Kind is a job kind declared by the package that owns it: its name and its spec without the handler (R-ARCH-016, Q-ARCH-1392). A
// kind that is enqueued outside the replica's registry, by [EnqueueTx] or through a registry of its own, is declared, as a package
// variable (an archtest holds every declaration to that), so every row of it comes from the one spec: EnqueueTx takes only a Kind, [Registry.Register] adds only the handler, and [Registry.RegisterKind]
// refuses the declared name with another spec.
type Kind struct {
	name string
	spec KindSpec
}

// Name is the kind's name.
func (k Kind) Name() string { return k.name }

// Spec is the declared spec with its defaults, without a handler.
func (k Kind) Spec() KindSpec { return k.spec }

// declarations are the declared kinds of the process by name, written at initialisation and read by every registration.
var declarations = struct {
	mu    sync.RWMutex
	kinds map[string]KindSpec
}{kinds: map[string]KindSpec{}}

// DeclareKind declares a kind. A package declares it as a package variable, so that the declaration stands before any registry is
// filled. It panics on a programming error: a bad name, a handler, an unknown dedup mode, fewer than one attempt, or a second
// declaration of the name with another spec; a second one with the same spec is the same kind.
func DeclareKind(name string, spec KindSpec) Kind {
	if spec.Handler != nil || spec.Reaped != nil {
		panic(kindError(name, "a declaration carries no handler and no reaped hook; the registration adds them"))
	}
	spec = checked(name, spec)
	declarations.mu.Lock()
	defer declarations.mu.Unlock()
	if prev, ok := declarations.kinds[name]; ok && !sameSpec(prev, spec) {
		panic(kindError(name, "declared with %s and again with %s", describe(prev), describe(spec)))
	}
	declarations.kinds[name] = spec
	return Kind{name: name, spec: spec}
}

// declaredKind is the declared kind of a name.
func declaredKind(name string) (Kind, bool) {
	declarations.mu.RLock()
	defer declarations.mu.RUnlock()
	spec, ok := declarations.kinds[name]
	return Kind{name: name, spec: spec}, ok
}

// Declared lists the declared kinds of the process, sorted by name.
func Declared() []Kind {
	declarations.mu.RLock()
	defer declarations.mu.RUnlock()
	out := make([]Kind, 0, len(declarations.kinds))
	for name, spec := range declarations.kinds {
		out = append(out, Kind{name: name, spec: spec})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

// Register registers a declared kind with its handler.
func (r *Registry) Register(k Kind, h Handler) {
	spec := k.spec
	spec.Handler = h
	r.RegisterKind(k.name, spec)
}

// RegisterKind registers a kind. It panics on a programming error: a bad or
// duplicate name, a missing handler, an unknown dedup mode, a declared kind
// with another spec than its declaration, or a registration after Freeze.
func (r *Registry) RegisterKind(kind string, spec KindSpec) {
	if spec.Handler == nil {
		panic(kindError(kind, "no handler"))
	}
	spec = checked(kind, spec)
	declarations.mu.RLock()
	d, isDeclared := declarations.kinds[kind]
	declarations.mu.RUnlock()
	if isDeclared && !sameSpec(d, spec) {
		panic(kindError(kind, "is declared with %s and registered with %s: a job written without the registry would differ from the registry's",
			describe(d), describe(spec)))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.frozen {
		panic(kindError(kind, "registered after the registry was frozen"))
	}
	if _, dup := r.kinds[kind]; dup {
		panic(kindError(kind, "registered twice"))
	}
	r.kinds[kind] = spec
}

// RegisterTask registers a periodic task. It panics on a bad name, a duplicate,
// an invalid default schedule or a registration after Freeze.
func (r *Registry) RegisterTask(name string, spec TaskSpec) {
	if !namePattern.MatchString(name) {
		panic(fmt.Sprintf("jobs: invalid task name %q", name))
	}
	if spec.ManualOnly {
		if spec.Schedule != "" {
			panic(fmt.Sprintf("jobs: task %q is manual-only and has a schedule", name))
		}
	} else if _, err := ParseSchedule(spec.Schedule); err != nil {
		panic(fmt.Sprintf("jobs: task %q: %v", name, err))
	}
	if spec.Kind == "" {
		spec.Kind = name
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.frozen {
		panic(fmt.Sprintf("jobs: task %q registered after the registry was frozen", name))
	}
	if _, dup := r.tasks[name]; dup {
		panic(fmt.Sprintf("jobs: task %q registered twice", name))
	}
	r.tasks[name] = spec
}

// Freeze ends registration.
func (r *Registry) Freeze() {
	r.mu.Lock()
	r.frozen = true
	r.mu.Unlock()
}

// Kind returns a registered kind.
func (r *Registry) Kind(kind string) (KindSpec, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.kinds[kind]
	return s, ok
}

// Kinds lists the registered kind names, sorted.
func (r *Registry) Kinds() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.kinds))
	for k := range r.kinds {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// handingOver lists the registered kinds whose superseded job hands its checkpoint over ([KindSpec.HandsOver]), never nil.
func (r *Registry) handingOver() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := []string{}
	for k, s := range r.kinds {
		if s.HandsOver {
			out = append(out, k)
		}
	}
	return out
}

// Tasks returns a copy of the registered tasks.
func (r *Registry) Tasks() map[string]TaskSpec {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string]TaskSpec, len(r.tasks))
	for k, v := range r.tasks {
		out[k] = v
	}
	return out
}
