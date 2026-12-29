package formathost

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// NameIndexAbsentCacheName is the registered name of the note of the index sets an upstream lacks (R-ARCH-032, Q-REPO-8170).
const NameIndexAbsentCacheName = "name_index_absent"

// nameIndexAbsentEntries bounds that note; nameIndexAbsentTTL is the longest notFoundTtlSeconds of a remote (R-REPO-028): a note carries
// its own end, which is no later.
const (
	nameIndexAbsentEntries = 4096
	nameIndexAbsentTTL     = 24 * time.Hour
)

// nameIndexSetsAtOnce is how many index sets of one question are asked of the upstream at a time.
const nameIndexSetsAtOnce = 4

// nameIndexes asks a remote member's upstream for the index sets a [formats.NameIndexer] names (R-REPO-048, ADR-945).
type nameIndexes struct {
	// remotes asks the upstream and has the member store an index; nil leaves every set open.
	remotes virtual.Remotes
	// offline says that a remote may not contact its upstream now.
	offline func(repository.Repository) bool
	// absent notes the end of the time for which a set counts as one the upstream lacks. It is the replica's own observation: what
	// Valkey holds admits no write (R-ARCH-030).
	absent *cache.Cache[setKey, time.Time]
	// asking joins the questions for one set that run at the same time.
	asking flights[setKey, setAnswer]
	log    *slog.Logger
}

// setKey is an index set of a remote as it is configured: the remote, its config_version and the set's first path.
type setKey struct {
	remote  int64
	version int64
	first   string
}

func keyOfSet(r repository.Repository, set []formats.Path) setKey {
	return setKey{remote: r.NumericID(), version: r.Version, first: set[0].Path}
}

// setAnswer is what the upstream said of a set: Served, the remote stores an index of it now; NotServed, it has none; Undetermined.
type setAnswer struct {
	outcome virtual.ProbeOutcome
	retry   time.Duration
}

func newNameIndexes(remotes virtual.Remotes, offline func(repository.Repository) bool, caches *cache.Registry, log *slog.Logger) *nameIndexes {
	a := &nameIndexes{remotes: remotes, offline: offline, log: log}
	if caches != nil {
		a.absent = cache.Register(caches, NameIndexAbsentCacheName, cache.Options[setKey, time.Time]{
			MaxEntries: nameIndexAbsentEntries, SafetyTTL: nameIndexAbsentTTL,
		})
	}
	return a
}

// noted is the answer the note gives for a set.
func (a *nameIndexes) noted(k setKey) (setAnswer, bool) {
	if a.absent == nil {
		return setAnswer{}, false
	}
	end, ok := a.absent.Get(k)
	return setAnswer{outcome: virtual.NotServed}, ok && time.Now().Before(end)
}

// note keeps that the upstream of r lacks a set, for the remote's notFoundTtlSeconds. A remote that is offline now may have answered
// without its upstream, which says nothing about it.
func (a *nameIndexes) note(r repository.Repository) func(setKey, setAnswer) {
	return func(k setKey, v setAnswer) {
		s, ok := r.Remote()
		if a.absent == nil || v.outcome != virtual.NotServed || !ok || s.Cache.NotFoundTTLSeconds <= 0 || a.offline(r) {
			return
		}
		a.absent.Set(k, time.Now().Add(time.Duration(s.Cache.NotFoundTTLSeconds)*time.Second))
	}
}

// unsettled are the sets the upstream may have: those neither the note nor this question's own absent holds as absent.
func (a *nameIndexes) unsettled(r repository.Repository, sets [][]formats.Path, absent map[setKey]bool) [][]formats.Path {
	var out [][]formats.Path
	for _, set := range sets {
		k := keyOfSet(r, set)
		if _, ok := a.noted(k); !ok && !absent[k] {
			out = append(out, set)
		}
	}
	return out
}

// ask asks the upstream of a remote member for index sets the remote stores none of, for a publish of name (R-REPO-048). A name the
// member's delivery rules do not deliver is NotServed and asks nobody. Else each set is asked once, those of questions that run at the
// same time together, and what the upstream lacks is added to absent. Served says that every set is settled, not that one lists the
// name: the format's rows decide that. Undetermined is a set in doubt, with the longest wait an answer named, or an answer still out at
// end. The error is the end of ctx, or errs.ErrUpstreamElsewhere of a replica that contacts no upstream.
func (a *nameIndexes) ask(ctx context.Context, x virtual.Exposure, name string, sets [][]formats.Path, end time.Time, absent map[setKey]bool,
) (virtual.ProbeResult, error) {
	open := virtual.ProbeResult{Outcome: virtual.Undetermined, RetryAfter: nameServersRetry}
	if a.remotes == nil {
		return open, nil
	}
	_, err := a.remotes.Cached(ctx, virtual.RemoteCall{Remote: x.Remote, Addressed: x.Virtual, Path: sets[0][0].Path, Package: name})
	switch {
	case ctx.Err() != nil:
		return open, ctx.Err()
	case errs.IsRuleRefusal(err):
		return virtual.ProbeResult{Outcome: virtual.NotServed}, nil
	case err != nil:
		return open, nil //nolint:nilerr // a stored-state read that fails decides nothing: undetermined
	}
	answers, failed := a.askSets(ctx, x, sets, end)
	settled := true
	for i, set := range sets {
		switch err := failed[i]; {
		case ctx.Err() != nil:
			return open, ctx.Err()
		case err != nil && !errors.Is(err, context.Canceled):
			return open, err
		case err != nil || answers[i].outcome == virtual.Undetermined:
			settled = false
			open.RetryAfter = max(open.RetryAfter, answers[i].retry)
		case answers[i].outcome == virtual.NotServed:
			absent[keyOfSet(x.Remote, set)] = true
		}
	}
	if !settled {
		return open, nil
	}
	return virtual.ProbeResult{Outcome: virtual.Served}, nil
}

// askSets is the answer, or the error, for each of sets, asked nameIndexSetsAtOnce at a time until end.
func (a *nameIndexes) askSets(ctx context.Context, x virtual.Exposure, sets [][]formats.Path, end time.Time) ([]setAnswer, []error) {
	// A cancellation and no deadline: the remote engine counts no request its caller ended toward the circuit (R-REPO-029).
	asking, stop := context.WithCancel(ctx)
	defer stop()
	defer time.AfterFunc(time.Until(end), stop).Stop()
	answers, failed := make([]setAnswer, len(sets)), make([]error, len(sets))
	var wg sync.WaitGroup
	turns := make(chan struct{}, nameIndexSetsAtOnce)
	for i, set := range sets {
		turns <- struct{}{}
		wg.Add(1)
		panics.Go(a.log, "a question of the shadowing check for a directory's indexes", func() {
			answers[i], failed[i] = a.asking.load(asking, "question for a directory's indexes", keyOfSet(x.Remote, set), a.noted, a.note(x.Remote),
				func(ctx context.Context) (setAnswer, error) { return a.askSet(ctx, x, set) })
		}, func(err error) {
			if err != nil {
				failed[i] = errs.Wrap(err, "formathost.names")
			}
			<-turns
			wg.Done()
		})
	}
	wg.Wait()
	return answers, failed
}

// askSet asks the upstream for the indexes of one set (ADR-945): the engine's probe of each in turn, which stores nothing and reads no
// negative entry, and of the first that is there the engine's fetch, which verifies, bounds and stores it. The probe names no package,
// since the answer holds for every name. The fetch is the system's, as every index fill of the check is: the publisher needs no
// cache-fill right for it and pays nothing. The error is the end of ctx or errs.ErrUpstreamElsewhere.
func (a *nameIndexes) askSet(ctx context.Context, x virtual.Exposure, set []formats.Path) (setAnswer, error) {
	for _, p := range set {
		call := virtual.RemoteCall{Remote: x.Remote, Addressed: x.Virtual, Path: p.Path}
		if ctx.Err() != nil {
			return setAnswer{}, ctx.Err()
		}
		pr, err := a.remotes.Probe(ctx, call)
		switch {
		case ctx.Err() != nil:
			return setAnswer{}, ctx.Err()
		case errs.IsUpstreamElsewhere(err):
			return setAnswer{}, err
		case err == nil && pr.Outcome == virtual.NotServed:
			continue
		case err != nil || pr.Outcome != virtual.Served:
			return setAnswer{outcome: virtual.Undetermined, retry: pr.RetryAfter}, nil //nolint:nilerr // a request that failed decides nothing
		}
		call.Subject, call.MayFill = mirrorSubject, true
		if _, err := a.remotes.Metadata(limits.WithCharge(ctx, nil), call); err != nil {
			return setAnswer{outcome: virtual.Undetermined}, ctx.Err()
		}
		return setAnswer{outcome: virtual.Served}, nil
	}
	return setAnswer{outcome: virtual.NotServed}, nil
}
