package virtual

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/repository"
)

// The bounds of the shadowing check of a configuration change (R-REPO-048 "Configuration changes", Q-REPO-502). A local
// repository can hold thousands of names; the stored state of the remote members answers first, and only what it leaves open is
// probed. What a bound leaves unasked is unchecked, which the change confirms like a served name. The time of the asking is the
// caller's bound (ShadowAnswers).
const (
	// ConfigShadowStoredReads is the most (remote member, name) pairs whose stored state one change reads: a package's stored
	// document, or the index a format's name server answers from.
	ConfigShadowStoredReads = 10000
	// ConfigShadowProbes is the most probes one change makes; the wait for one unread index counts as one.
	ConfigShadowProbes = 50
	// configShadowParallel is how many probes, or reads of an index, run at once.
	configShadowParallel = 8
)

var _ repository.ShadowGuard = (*Resolver)(nil)

// shadowQuestion is one question of a configuration change: whether the remote member of the pair serves the name. A format with
// a package document asks each remote member once per name, however many virtual repositories contain it; a format whose
// remote members answer by a name server asks per pair, in the scope of the virtual repository (Q-REPO-270).
type shadowQuestion struct {
	x       Exposure
	name    string
	docPath string
	keys    []repository.ShadowKey
	// answer is 0 while the question is open.
	answer repository.ShadowAnswer
}

// shadowTask is what one probe answers: one name of a format with a package document, or the names of one pair of a virtual
// repository and a remote member whose index the remote has not read, which one wait settles together.
type shadowTask struct{ qs []*shadowQuestion }

// ShadowAnswers implements [repository.ShadowGuard]: the shadowing check of a configuration change, which runs outside every
// transaction. Each question is answered as a first publish answers it (R-REPO-048 "Whether R serves n"), with three bounds: the
// stored state of at most ConfigShadowStoredReads questions is read, at most ConfigShadowProbes of what it leaves open is probed,
// configShadowParallel at once, and the asking ends at end (Q-REPO-45760). A question beyond a count, an undetermined probe and a
// replica without the remote engine answer ShadowUnchecked, one without an answer at end ShadowLate; the end of ctx itself fails the
// check. A probe stores nothing.
func (r *Resolver) ShadowAnswers(ctx context.Context, cands []repository.ShadowCandidate, end time.Time) (map[repository.ShadowKey]repository.ShadowAnswer, error) {
	asking, stop := askUntil(ctx, end)
	defer stop()
	qs := r.shadowQuestions(cands)
	open, err := r.askStored(asking, qs)
	if err == nil {
		err = r.probeAll(asking, open[:min(len(open), ConfigShadowProbes)], end)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	for _, t := range open[min(len(open), ConfigShadowProbes):] {
		t.settle(repository.ShadowUnchecked)
	}
	out := map[repository.ShadowKey]repository.ShadowAnswer{}
	for _, q := range qs {
		if q.answer == 0 {
			q.answer = repository.ShadowLate
		}
		for _, k := range q.keys {
			out[k] = q.answer
		}
	}
	return out, nil
}

// askUntil is the context of the asking of one change: it ends at end, by a plain cancel, neither a deadline nor a cancel with a cause.
// The engine counts a request its caller cancelled toward no circuit, and every other end as the upstream's failure: the bound of a
// check must not open a remote's circuit for its readers.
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
// not stored, and a pair whose index the remote has not read. A question the end of asking left unread stays open and is in no task.
func (r *Resolver) askStored(asking context.Context, qs []*shadowQuestion) ([]*shadowTask, error) {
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
			pair := q.x.Virtual.Name.String() + "\x00" + q.x.Remote.Name.String()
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
			if err := r.readNames(asking, t); err != nil {
				return nil, err
			}
			t.qs = slices.DeleteFunc(t.qs, func(q *shadowQuestion) bool { return q.answer != 0 })
		}
		if len(t.qs) > 0 {
			open = append(open, t)
		}
	}
	return open, nil
}

// readNames asks the format's name server for the names of a pair without waiting. The first name alone shows whether the remote has
// read the index; the first unread answer ends the reads, and the format has queued the fill that settles the names left.
func (r *Resolver) readNames(asking context.Context, t *shadowTask) error {
	var unread atomic.Bool
	read := func(q *shadowQuestion) error {
		if !unread.Load() && !r.askName(asking, q, time.Now()) {
			unread.Store(true)
		}
		return nil
	}
	if err := inParallel(asking, r.o.Log, t.qs[:1], read); err != nil || unread.Load() {
		return err
	}
	return inParallel(asking, r.o.Log, t.qs[1:], read)
}

// askName asks the format's name server for one name, an unread index again until end, and reports whether it answered: false is an
// index still unread, or the end of asking, and leaves the question open. A server that fails answers unchecked.
func (r *Resolver) askName(asking context.Context, q *shadowQuestion, end time.Time) bool {
	res, err := r.o.Names.ServesName(asking, Caller{}, q.x, q.name, end)
	switch {
	case err == nil && res.Outcome == Served:
		q.answer = repository.ShadowServed
	case err == nil && res.Outcome == NotServed:
		q.answer = repository.ShadowNotServed
	case err != nil && asking.Err() == nil:
		q.answer = repository.ShadowUnchecked
	default:
		return false
	}
	return true
}

// shadowQuestions turns the candidates into questions, in the order of the candidates, each asked once.
func (r *Resolver) shadowQuestions(cands []repository.ShadowCandidate) []*shadowQuestion {
	var out []*shadowQuestion
	at := map[string]*shadowQuestion{}
	for _, cd := range cands {
		for _, rem := range cd.Remotes {
			key := repository.ShadowKey{Virtual: cd.Virtual.Name, Remote: repoID(rem), Name: cd.Name}
			path, asks := "", false
			if r.o.Documents != nil {
				path, asks = r.o.Documents(rem.Format, cd.Name)
			}
			id := rem.Name.String() + "\x00" + cd.Name
			if path == "" {
				id += "\x00" + cd.Virtual.Name.String()
			}
			q, ok := at[id]
			if !ok {
				q = &shadowQuestion{x: Exposure{Virtual: cd.Virtual, Remote: rem}, name: cd.Name, docPath: path}
				switch {
				case r.o.Documents == nil:
					q.answer = repository.ShadowUnchecked
				case !asks:
					q.answer = repository.ShadowNotServed // a format with neither a document nor a name server shadows nothing
				}
				at[id] = q
				out = append(out, q)
			}
			q.keys = append(q.keys, key)
		}
	}
	return out
}

// probeAll answers what the stored state left open, configShadowParallel at once, until asking ends at end. A failure that is no answer
// of the upstream is unchecked; a question asking's end cut off stays open.
func (r *Resolver) probeAll(asking context.Context, open []*shadowTask, end time.Time) error {
	return inParallel(asking, r.o.Log, open, func(t *shadowTask) error {
		if t.qs[0].docPath == "" {
			// The first name waits for the index, the others find it read.
			for _, q := range t.qs {
				if asking.Err() != nil || !r.askName(asking, q, end) {
					break
				}
			}
			if asking.Err() == nil && time.Now().Before(end) {
				t.settle(repository.ShadowUnchecked) // no wait helps: the format has no name server
			}
			return nil
		}
		q := t.qs[0]
		res := r.serves(asking, Caller{}, q.x, q.name, q.docPath)
		switch {
		case res.err == nil && res.outcome == Served:
			q.answer = repository.ShadowServed
		case res.err == nil && res.outcome == NotServed:
			q.answer = repository.ShadowNotServed
		case asking.Err() != nil: // cut off
		case res.err != nil:
			return res.err
		default:
			q.answer = repository.ShadowUnchecked
		}
		return nil //nolint:nilerr // a question the end of asking cut off stays open and is answered as late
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
