package virtual

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/repository"
)

// The bounds of the shadowing check of a configuration change (R-REPO-048 "Configuration changes", Q-REPO-502). A local
// repository can hold thousands of names; the stored state of the remote members answers first, and only what it leaves open is
// probed. What a bound leaves unasked is unchecked, which the change confirms like a served name. The time of the asking is the
// caller's bound (ShadowAnswers). A format whose indexes stand beside its packages has the upstream asked for the index sets the held names
// need, each of which is a probe (Q-REPO-8360).
const (
	// ConfigShadowStoredReads is the most (remote member, name) pairs whose stored state one asking reads: a package's stored
	// document, or the index a format's name server answers from.
	ConfigShadowStoredReads = repository.MaxShadowPairs
	// ConfigShadowProbes is the most probes one change makes; the wait for one index that is unread or due counts as one, and so does each
	// index set that is asked of an upstream, for the first time or since its stored index is due.
	ConfigShadowProbes = 50
	// configShadowParallel is how many probes, or reads of an index, run at once.
	configShadowParallel = 8
)

var _ repository.ShadowGuard = (*Resolver)(nil)

// shadowQuestion is one question of a configuration change: whether the remote member of the pair serves the name. A format with
// a package document asks each remote member once per name, however many virtual repositories contain it; a format whose
// remote members answer by a name server asks per pair, in the scope of the virtual repository (Q-REPO-270). x holds the remote
// member as it is stored, never as the change leaves it (repository.ShadowCandidate.AsStored, Q-REPO-8370), and the virtual repository
// as the change would make it. A question to a remote member that is not asked is answered from the start: nothing is read for it.
type shadowQuestion struct {
	x       Exposure
	name    string
	docPath string
	// scope is the candidate's (repository.ShadowCandidate.Scope).
	scope string
	// former is the virtual repository as it was before a change that widens its scope, with that scope (repository.ShadowCandidate.Former);
	// without one its Scope is "".
	former repository.FormerScope
	keys   []repository.ShadowKey
	// locals are the local members of the virtual repository that hold the name.
	locals []repository.Repository
	// answer is 0 while the question is open.
	answer repository.ShadowAnswer
}

// shadowTask is what one probe answers: one name of a format with a package document, or the names of one pair of a virtual
// repository and a remote member whose index the remote has not read or has to renew, which one wait settles together. For a format whose indexes stand
// beside its packages it is the names of a pair as well: held asks for the index sets they need, and of holds the question of each of its
// names.
type shadowTask struct {
	qs   []*shadowQuestion
	held HeldQuestion
	of   []*shadowQuestion
	// probes is how many of the change's probes the task may make.
	probes int
}

// ShadowAnswers implements [repository.ShadowGuard]: the shadowing check of a configuration change, which runs outside every transaction.
// Each question is answered as a first publish answers it (R-REPO-048 "Whether R serves n"), with three bounds: the stored state of at
// most ConfigShadowStoredReads questions is read, at most ConfigShadowProbes of what it leaves open is probed, configShadowParallel at
// once, and the asking ends at end (Q-REPO-45760). A question beyond a count and a replica without the remote engine answer
// ShadowUnchecked, an undetermined probe ShadowLate or ShadowFailed by its reason. One without an answer at end is ShadowLate where a
// remote member was waited for on its account, ShadowUnsettled where the index a job reads was, ShadowUnread where nothing got to it; the end of ctx itself fails the check. A probe stores nothing; an index set that is found is
// stored through the remote member, as at a publish, and its event names by, the caller of the change. A name served where the change widens the scope of the virtual repository is looked up
// in the scope before it (dropFormer), which is no probe and counts among no bound but the end.
func (r *Resolver) ShadowAnswers(ctx context.Context, by repository.Caller, cands []repository.ShadowCandidate, end time.Time) (map[repository.ShadowKey]repository.ShadowAnswer, error) {
	since, c := time.Now(), Caller{AskedBy: authz.AskedBy{Principal: by.Actor, TraceID: by.Source.TraceID}}
	asking, stop := askUntil(ctx, end)
	defer stop()
	qs := r.shadowQuestions(cands)
	open, err := r.askStored(asking, c, qs)
	if err == nil {
		err = r.probeAll(ctx, asking, c, allot(open), Asking{Mode: AskUntil, Since: since, End: end})
	}
	if err == nil {
		err = r.dropFormer(asking, qs)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	out := map[repository.ShadowKey]repository.ShadowAnswer{}
	for _, q := range qs {
		if q.answer == 0 {
			q.answer = repository.ShadowUnread // whatever another question waited for
		}
		for _, k := range q.keys {
			out[k] = q.answer
		}
	}
	return out, nil
}

// allot gives the tasks their probes, ConfigShadowProbes in all, in the order of the questions, and returns those that run. A document
// without one is unchecked; the names of a pair are read all the same, and what is stored decides them.
func allot(open []*shadowTask) []*shadowTask {
	left := ConfigShadowProbes
	return slices.DeleteFunc(open, func(t *shadowTask) bool {
		want := 1
		if t.held != nil {
			want = t.held.Sets()
		}
		t.probes = min(want, left)
		left -= t.probes
		if t.probes == 0 && t.qs[0].docPath != "" {
			t.settle(repository.ShadowUnchecked)
			return true
		}
		return false
	})
}

// askUntil is the context of the asking of one change, which ends at end. The remote engine counts no request its caller ended toward a
// circuit (R-REPO-029), so the bound of a check opens no remote's circuit.
func askUntil(ctx context.Context, end time.Time) (context.Context, context.CancelFunc) {
	asking, cancel := context.WithCancel(ctx)
	left := time.Until(end)
	if left <= 0 {
		cancel()
		return asking, cancel
	}
	t := time.AfterFunc(left, cancel)
	return asking, func() {
		t.Stop()
		cancel()
	}
}

// settle gives the open questions of the task the answer.
func (t *shadowTask) settle(a repository.ShadowAnswer) {
	for _, q := range t.qs {
		if q.answer == 0 {
			q.answer = a
		}
	}
}

// askStored answers from what Quader holds and returns what that leaves open, in the order of the questions: a name whose document is
// not stored, and a pair whose index the remote has not read or has to renew before a name counts as not served. A question the end of asking left unread stays open and is in no task.
func (r *Resolver) askStored(asking context.Context, c Caller, qs []*shadowQuestion) ([]*shadowTask, error) {
	var tasks []*shadowTask
	pairs := map[string]*shadowTask{}
	stored := 0
	for _, q := range qs {
		switch {
		case q.answer != 0:
			continue
		case stored >= ConfigShadowStoredReads, q.docPath == "" && r.o.Names == nil, q.docPath != "" && r.o.Remotes == nil:
			q.answer = repository.ShadowUnchecked
			continue
		}
		stored++
		if q.docPath == "" {
			pair := q.x.Virtual.Name.String() + "\x00" + q.x.Remote.Name.String() + "\x00" + q.scope
			t, ok := pairs[pair]
			if !ok {
				t = &shadowTask{}
				pairs[pair] = t
				tasks = append(tasks, t)
			}
			t.qs = append(t.qs, q)
			continue
		}
		if asking.Err() != nil {
			continue
		}
		st, err := r.o.Remotes.EntryState(asking, repoID(q.x.Remote), q.docPath)
		switch {
		case asking.Err() != nil:
		case err != nil:
			return nil, err
		case st.Stored:
			// A stored document is served, also one the upstream deleted, as at a publish (R-REPO-029, Q-REPO-494).
			q.answer = repository.ShadowServed
		default:
			tasks = append(tasks, &shadowTask{qs: []*shadowQuestion{q}})
		}
	}
	var open []*shadowTask
	for _, t := range tasks {
		if t.qs[0].docPath == "" {
			if err := r.readNames(asking, c, t); err != nil {
				return nil, err
			}
			beside := r.o.Names.Directories(t.qs[0].x.Remote.Format)
			t.qs = slices.DeleteFunc(t.qs, func(q *shadowQuestion) bool {
				if beside && q.answer == repository.ShadowNotServed {
					q.answer = 0 // of the stored indexes alone: the directories the name needs may be unread
				}
				return q.answer != 0
			})
			if beside && len(t.qs) > 0 {
				if err := r.hold(asking, c, t); err != nil {
					return nil, err
				}
			}
		}
		if len(t.qs) > 0 {
			open = append(open, t)
		}
	}
	return open, nil
}

// hold makes the question of a pair whose format's indexes stand beside its packages, for the names the stored indexes left open: each with
// the first file every local member of the virtual repository holds of it (Q-REPO-8360).
func (r *Resolver) hold(asking context.Context, c Caller, t *shadowTask) error {
	var locals []repository.Repository
	names := map[int64][]string{}
	for _, q := range t.qs {
		for _, l := range q.locals {
			if len(names[repoID(l)]) == 0 {
				locals = append(locals, l)
			}
			names[repoID(l)] = append(names[repoID(l)], q.name)
		}
	}
	first := map[int64]map[string]string{}
	for _, l := range locals {
		paths, err := r.o.Locals.FirstFiles(asking, l, names[repoID(l)])
		if asking.Err() != nil {
			t.qs = nil // in no task, and answered as unread
			return nil //nolint:nilerr // a question the end of asking cut off stays open
		}
		if err != nil {
			return err
		}
		first[repoID(l)] = paths
	}
	var held []HeldName
	for _, q := range t.qs {
		for _, l := range q.locals {
			held, t.of = append(held, HeldName{Name: q.name, Path: first[repoID(l)][q.name]}), append(t.of, q)
		}
	}
	t.held = r.o.Names.Held(asking, c, t.qs[0].x, held)
	return nil
}

// askHeld asks the question of a pair of held names. A name several local members hold is served where one of its answers says so, and not
// served where all do; failed outranks late.
func (t *shadowTask) askHeld(ctx context.Context, end time.Time) {
	for i, a := range t.held.Ask(ctx, t.probes, end) {
		q := t.of[i]
		switch {
		case a.Outcome == Served:
			q.answer = repository.ShadowServed
		case q.answer == repository.ShadowServed:
		case a.Outcome == NotServed:
			q.answer = max(q.answer, repository.ShadowNotServed)
		case a.Why == WhyFailed:
			q.answer = repository.ShadowFailed
		case q.answer == repository.ShadowFailed:
		case a.Why == WhyLate:
			q.answer = repository.ShadowLate
		case a.Unread && q.answer != repository.ShadowLate:
			q.answer = repository.ShadowUnread
		case q.answer != repository.ShadowLate && q.answer != repository.ShadowUnread:
			q.answer = repository.ShadowUnchecked
		}
	}
}

// dropFormer answers "not served" for a name that is served now and that a row of the remote member lists in the scope of the virtual
// repository before the change: the local name stood in front of it there already (Q-REPO-205360). It goes by the rows there are and starts
// nothing, and only a name they list is taken off, so a former scope that was never read, a read that fails and the end of the asking leave
// the name served.
func (r *Resolver) dropFormer(asking context.Context, qs []*shadowQuestion) error {
	var wider []*shadowQuestion
	for _, q := range qs {
		if q.answer == repository.ShadowServed && q.former.Scope != "" && q.docPath == "" {
			wider = append(wider, q)
		}
	}
	return inParallel(asking, r.o.Log, wider, func(q *shadowQuestion) error {
		x := Exposure{Virtual: q.former.Virtual, Remote: q.x.Remote}
		if res, err := r.o.Names.ServesName(asking, Caller{}, x, q.name, Asking{Mode: AskRows}); err == nil && res.Outcome == Served {
			q.answer = repository.ShadowNotServed
		}
		return nil
	})
}

// uncheckedBy is the answer for a name whose remote member's probe is undetermined.
func uncheckedBy(w Why) repository.ShadowAnswer {
	switch w {
	case WhyLate:
		return repository.ShadowLate
	case WhyFailed:
		return repository.ShadowFailed
	}
	return repository.ShadowUnchecked
}

// readNames asks the format's name server for the names of a pair without waiting. The first name alone shows whether the remote has
// read the index and need not renew it; the first open answer ends the reads, and probeAll waits once for all names left.
func (r *Resolver) readNames(asking context.Context, c Caller, t *shadowTask) error {
	var unread atomic.Bool
	read := func(q *shadowQuestion) error {
		if unread.Load() {
			return nil
		}
		if answered, _ := r.askName(asking, c, q, Asking{Mode: AskLook}); !answered {
			unread.Store(true)
		}
		return nil
	}
	if err := inParallel(asking, r.o.Log, t.qs[:1], read); err != nil || unread.Load() {
		return err
	}
	return inParallel(asking, r.o.Log, t.qs[1:], read)
}

// askName asks the format's name server for one name, as the asking allows, and reports whether it answered: false leaves the question open,
// for an index still unread or due, or the end of asking, and why says that the upstream did not give what the answer lacks. A server that
// fails answers unchecked.
func (r *Resolver) askName(asking context.Context, c Caller, q *shadowQuestion, as Asking) (answered bool, why Why) {
	res, err := r.o.Names.ServesName(asking, c, q.x, q.name, as)
	switch {
	case err == nil && res.Outcome == Served:
		q.answer = repository.ShadowServed
	case err == nil && res.Outcome == NotServed:
		q.answer = repository.ShadowNotServed
	case err != nil && asking.Err() == nil:
		q.answer = repository.ShadowUnchecked
	default:
		return false, res.Why
	}
	return true, 0
}

// askPair answers the names of a pair whose index is unread or due. The first name waits for it, the others find it read. A pair without a
// probe waits for nothing and goes by what is stored.
func (r *Resolver) askPair(asking context.Context, c Caller, t *shadowTask, as Asking) {
	if t.probes == 0 {
		as = Asking{Mode: AskStored}
	}
	for i, q := range t.qs {
		if asking.Err() != nil {
			if i == 0 {
				t.settle(repository.ShadowUnsettled)
			}
			return
		}
		answered, why := r.askName(asking, c, q, as)
		switch {
		case answered:
		case asking.Err() == nil && why != 0:
			q.answer = uncheckedBy(why) // the index of this name was asked for in vain, which is remembered for the others
		case as.Mode == AskStored, asking.Err() == nil && time.Now().Before(as.End):
			t.settle(repository.ShadowUnchecked) // no wait helps
			return
		case i == 0:
			t.settle(repository.ShadowUnsettled) // one wait for all names of the pair
			return
		default:
			return
		}
	}
}

// shadowQuestions turns the candidates into questions, in the order of the candidates, each asked once. A candidate whose remote member
// may be asked shares no question with one whose may not.
func (r *Resolver) shadowQuestions(cands []repository.ShadowCandidate) []*shadowQuestion {
	var out []*shadowQuestion
	at := map[string]*shadowQuestion{}
	for _, cd := range cands {
		for _, rem := range cd.Remotes {
			path, asks, former := "", false, cd.Former[rem.NumericID()]
			if r.o.Documents != nil {
				path, asks = r.o.Documents(rem.Format, cd.Name)
			}
			id := rem.Name.String() + "\x00" + cd.Name
			if path == "" {
				// Two entries of a batch can hold the virtual repository in two scopes, or widen it from two.
				id += "\x00" + cd.Virtual.Name.String() + "\x00" + cd.Scope + "\x00" + former.Scope
			}
			as := cd.StoredAs(rem)
			if as.Row == nil {
				// An entry of a batch can ask the member as it is stored and another one change its settings: no answer is for both.
				id += "\x00unasked " + strconv.Itoa(int(as.Unasked))
			}
			q, ok := at[id]
			if !ok {
				q = &shadowQuestion{x: Exposure{Virtual: cd.Virtual}, name: cd.Name, docPath: path, scope: cd.Scope, former: former}
				switch {
				case r.o.Documents == nil:
					q.answer = repository.ShadowUnchecked
				case !asks:
					q.answer = repository.ShadowNotServed // a format with neither a document nor a name server shadows nothing
				case as.Row == nil:
					q.answer = max(as.Unasked, repository.ShadowUnchecked) // not asked, with the answer that says why
				default:
					q.x.Remote = *as.Row
				}
				at[id] = q
				out = append(out, q)
			}
			q.keys = append(q.keys, cd.Key(rem))
			if !slices.ContainsFunc(q.locals, func(l repository.Repository) bool { return repoID(l) == repoID(cd.Local) }) {
				q.locals = append(q.locals, cd.Local)
			}
		}
	}
	return out
}

// probeAll answers what the stored state left open, configShadowParallel at once, until asking ends at end. A failure that is no answer
// of the upstream is unchecked; a probe that asking's end cut off is late, a wait for an index a job reads that it cut off is unsettled,
// whatever the job met, and what it left unasked stays open. ctx is the request's own, which the question of a pair of held names takes: it ends its asking at end itself, and holds the sets
// without an answer then.
func (r *Resolver) probeAll(ctx, asking context.Context, c Caller, open []*shadowTask, as Asking) error {
	return inParallel(asking, r.o.Log, open, func(t *shadowTask) error {
		if t.held != nil {
			t.askHeld(ctx, as.End)
			return nil
		}
		if t.qs[0].docPath == "" {
			r.askPair(asking, c, t, as)
			return nil
		}
		q := t.qs[0]
		res := r.serves(asking, c, q.x, q.name, q.docPath)
		switch {
		case res.err == nil && res.outcome == Served:
			q.answer = repository.ShadowServed
		case res.err == nil && res.outcome == NotServed:
			q.answer = repository.ShadowNotServed
		case asking.Err() != nil:
			q.answer = repository.ShadowLate
		case res.err != nil:
			return res.err
		default:
			q.answer = uncheckedBy(res.why)
		}
		return nil //nolint:nilerr // a probe the end of asking cut off is late, no failure
	})
}

// inParallel runs fn for each item, configShadowParallel at once, starts none after asking ended, and returns the first error. A panic,
// the format's code included, is an error and never ends the replica (R-ARCH-028).
func inParallel[T any](asking context.Context, log *slog.Logger, items []T, fn func(T) error) error {
	sem := make(chan struct{}, configShadowParallel)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var first error
	fail := func(err error) {
		mu.Lock()
		defer mu.Unlock()
		if first == nil {
			first = err
		}
	}
	for _, it := range items {
		select {
		case sem <- struct{}{}:
		case <-asking.Done():
		}
		if asking.Err() != nil {
			break
		}
		wg.Add(1)
		panics.Go(log, "a question of the shadowing check of a configuration change", func() {
			if err := fn(it); err != nil {
				fail(err)
			}
		}, func(err error) {
			if err != nil {
				fail(errs.Wrap(err, "virtual.shadow"))
			}
			<-sem
			wg.Done()
		})
	}
	wg.Wait()
	return first
}
