package virtual

import (
	"context"
	"sync"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/repository"
)

// The bounds of the shadowing check of a configuration change (R-REPO-048 "Configuration changes", Q-REPO-502). A local
// repository can hold thousands of names; the stored state of the remote members answers first, and only what it leaves open is
// probed. What a bound leaves unasked is unchecked, which the change confirms like a served name.
const (
	// ConfigShadowStoredReads is the most (remote member, name) pairs whose stored state one change reads.
	ConfigShadowStoredReads = 10000
	// ConfigShadowProbes is the most probes (and questions to a format's name server) one change makes.
	ConfigShadowProbes = 50
	// configShadowParallel is how many of them run at once.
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
	answer  repository.ShadowAnswer
	err     error
}

// ShadowAnswers implements [repository.ShadowGuard]: the shadowing check of a configuration change, which runs outside every
// transaction. Each question is answered as a first publish answers it (R-REPO-048 "Whether R serves n"), with two bounds: the
// stored state of at most ConfigShadowStoredReads questions is read, and at most ConfigShadowProbes of the questions it leaves open
// are probed, configShadowParallel at once. A question beyond a bound, an undetermined probe and a replica without the remote
// engine answer ShadowUnchecked. A probe stores nothing.
func (r *Resolver) ShadowAnswers(ctx context.Context, cands []repository.ShadowCandidate) (map[repository.ShadowKey]repository.ShadowAnswer, error) {
	qs := r.shadowQuestions(cands)
	var open []*shadowQuestion
	stored := 0
	for _, q := range qs {
		switch {
		case q.answer != 0:
		case q.docPath == "":
			open = append(open, q)
		case stored >= ConfigShadowStoredReads || r.o.Remotes == nil:
			q.answer = repository.ShadowUnchecked
		default:
			stored++
			st, err := r.o.Remotes.EntryState(ctx, repoID(q.x.Remote), q.docPath)
			switch {
			case err != nil:
				return nil, err
			case st.Stored:
				// A stored document is served, also one the upstream deleted, as at a publish (R-REPO-029, Q-REPO-494).
				q.answer = repository.ShadowServed
			default:
				open = append(open, q)
			}
		}
	}
	for i, q := range open {
		if i >= ConfigShadowProbes {
			q.answer = repository.ShadowUnchecked
		}
	}
	if err := r.probeAll(ctx, open[:min(len(open), ConfigShadowProbes)]); err != nil {
		return nil, err
	}
	out := map[repository.ShadowKey]repository.ShadowAnswer{}
	for _, q := range qs {
		for _, k := range q.keys {
			out[k] = q.answer
		}
	}
	return out, nil
}

// shadowQuestions turns the candidates into questions, in the order of the candidates, each asked once.
func (r *Resolver) shadowQuestions(cands []repository.ShadowCandidate) []*shadowQuestion {
	var out []*shadowQuestion
	at := map[string]*shadowQuestion{}
	for _, cd := range cands {
		for _, rem := range cd.Remotes {
			key := repository.ShadowKey{Virtual: repoID(cd.Virtual), Remote: repoID(rem), Name: cd.Name}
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

// probeAll answers the questions the stored state left open, configShadowParallel at once. A failure that is no answer of the
// upstream is unchecked; a cancelled request and a panic fail the check.
func (r *Resolver) probeAll(ctx context.Context, open []*shadowQuestion) error {
	sem := make(chan struct{}, configShadowParallel)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, q := range open {
		wg.Add(1)
		sem <- struct{}{}
		panics.Go(r.o.Log, "a probe of the shadowing check of a configuration change", func() {
			res := r.serves(ctx, Caller{}, q.x, q.name, q.docPath)
			mu.Lock()
			q.err = res.err
			switch res.outcome {
			case Served:
				q.answer = repository.ShadowServed
			case NotServed:
				q.answer = repository.ShadowNotServed
			default:
				q.answer = repository.ShadowUnchecked
			}
			mu.Unlock()
		}, func(err error) {
			if err != nil {
				mu.Lock()
				q.err = errs.Wrap(err, "virtual.shadow")
				mu.Unlock()
			}
			<-sem
			wg.Done()
		})
	}
	wg.Wait()
	for _, q := range open {
		if q.err != nil {
			return q.err
		}
	}
	return nil
}
