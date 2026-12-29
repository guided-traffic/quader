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

// NameIndexDoubtCacheName is the registered name of the note of the index sets that were asked for and not settled (Q-REPO-8240).
const NameIndexDoubtCacheName = "name_index_doubt"

// nameIndexDoubtEntries bounds that note, and nameIndexDoubtMax is the longest a set is held.
const (
	nameIndexDoubtEntries = 4096
	nameIndexDoubtMax     = time.Minute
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
	// doubt notes the end of the time for which a set that was asked for and not settled is not asked for again (Q-REPO-8240). It only
	// refuses: a set in doubt is undetermined, and no answer that lets a publish pass reads it.
	doubt *cache.Cache[setKey, time.Time]
	// asking joins the questions for one set that run at the same time.
	asking flights[setKey, setAnswer]
	// reading bounds how many held names of configuration changes are read at a time (heldAtOnce).
	reading chan struct{}
	log     *slog.Logger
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
	a := &nameIndexes{remotes: remotes, offline: offline, reading: make(chan struct{}, heldAtOnce), log: log}
	if caches != nil {
		a.absent = cache.Register(caches, NameIndexAbsentCacheName, cache.Options[setKey, time.Time]{
			MaxEntries: nameIndexAbsentEntries, SafetyTTL: nameIndexAbsentTTL,
		})
		a.doubt = cache.Register(caches, NameIndexDoubtCacheName, cache.Options[setKey, time.Time]{
			MaxEntries: nameIndexDoubtEntries, SafetyTTL: nameIndexDoubtMax,
		})
	}
	return a
}

// lacks says that the upstream is noted to have none of a set.
func (a *nameIndexes) lacks(k setKey) bool {
	if a.absent == nil {
		return false
	}
	end, ok := a.absent.Get(k)
	return ok && time.Now().Before(end)
}

// noted is the answer the replica gives for a set without a request: NotServed for one the upstream lacks, Undetermined with the rest of
// the time for one held in doubt.
func (a *nameIndexes) noted(k setKey) (setAnswer, bool) {
	if a.lacks(k) {
		return setAnswer{outcome: virtual.NotServed}, true
	}
	if a.doubt == nil {
		return setAnswer{}, false
	}
	end, ok := a.doubt.Get(k)
	rest := time.Until(end)
	return setAnswer{outcome: virtual.Undetermined, retry: rest}, ok && rest > 0
}

// inDoubt holds a set for d, nameServersRetry at least and nameIndexDoubtMax at most.
func (a *nameIndexes) inDoubt(k setKey, d time.Duration) {
	if a.doubt != nil {
		a.doubt.Set(k, time.Now().Add(min(max(d, nameServersRetry), nameIndexDoubtMax)))
	}
}

// note keeps what the upstream of r answered for a set: one it lacks for the remote's notFoundTtlSeconds, one in doubt for the time the
// answer named. A remote that is offline now may have answered without its upstream, which says nothing about what that has.
func (a *nameIndexes) note(r repository.Repository) func(setKey, setAnswer) {
	return func(k setKey, v setAnswer) {
		if v.outcome == virtual.Undetermined {
			a.inDoubt(k, v.retry)
			return
		}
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
		if !a.lacks(k) && !absent[k] {
			out = append(out, set)
		}
	}
	return out
}

// sameSets says that two reads of what r stores none of named the same sets, in whatever order; no two sets share a first path.
func sameSets(r repository.Repository, a, b [][]formats.Path) bool {
	if len(a) != len(b) {
		return false
	}
	named := make(map[setKey]bool, len(a))
	for _, set := range a {
		named[keyOfSet(r, set)] = true
	}
	for _, set := range b {
		if !named[keyOfSet(r, set)] {
			return false
		}
	}
	return true
}

// ask asks the upstream of a remote member for index sets the remote stores none of, for a publish of name (R-REPO-048). A name the
// member's delivery rules do not deliver is NotServed and asks nobody. Else each set is asked once, those of questions that run at the
// same time together, and what the upstream lacks is added to absent. Served says that every set is settled, not that one lists the
// name: the format's rows decide that. Undetermined is a set in doubt or one whose answer was out at end, with the longest wait of those
// sets. The error is the end of ctx, or errs.ErrUpstreamElsewhere of a replica that contacts no upstream.
func (a *nameIndexes) ask(ctx context.Context, x virtual.Exposure, name string, sets [][]formats.Path, end time.Time, absent map[setKey]bool,
) (virtual.ProbeResult, error) {
	open := virtual.ProbeResult{Outcome: virtual.Undetermined, RetryAfter: nameServersRetry}
	if a.remotes == nil {
		return open, nil
	}
	delivered, err := a.delivers(ctx, x, name, sets[0])
	switch {
	case ctx.Err() != nil:
		return open, ctx.Err()
	case err != nil:
		return open, nil //nolint:nilerr // a stored-state read that fails decides nothing: undetermined
	case !delivered:
		return virtual.ProbeResult{Outcome: virtual.NotServed}, nil
	}
	waits, err := a.settle(ctx, x, sets, end, absent)
	if err != nil {
		return open, err
	}
	var wait time.Duration // the longest of the sets that are not settled
	for _, w := range waits {
		wait = max(wait, w)
	}
	if wait > 0 {
		return virtual.ProbeResult{Outcome: virtual.Undetermined, RetryAfter: (wait + time.Second - 1).Truncate(time.Second)}, nil
	}
	return virtual.ProbeResult{Outcome: virtual.Served}, nil
}

// delivers says whether the remote member's delivery rules deliver a name: no set is asked for the sake of one they do not. set is one the
// name needs. The error is a stored-state read that failed.
func (a *nameIndexes) delivers(ctx context.Context, x virtual.Exposure, name string, set []formats.Path) (bool, error) {
	_, err := a.remotes.Cached(ctx, virtual.RemoteCall{Remote: x.Remote, Addressed: x.Virtual, Path: set[0].Path, Package: name})
	if errs.IsRuleRefusal(err) {
		return false, nil
	}
	return err == nil, err
}

// settle asks the upstream for the sets until end, adds those it lacks to absent and returns those that are not settled, each with the time
// until it is asked again. The error is the end of ctx, or the first failure that is no answer of the upstream.
func (a *nameIndexes) settle(ctx context.Context, x virtual.Exposure, sets [][]formats.Path, end time.Time, absent map[setKey]bool) (map[setKey]time.Duration, error) {
	answers, failed := a.askSets(ctx, x, sets, end)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	waits := map[setKey]time.Duration{}
	var first error
	for i, set := range sets {
		k := keyOfSet(x.Remote, set)
		switch err := failed[i]; {
		case err != nil && !errors.Is(err, context.Canceled):
			if first == nil {
				first = err
			}
		case err != nil:
			waits[k] = nameServersRetry
		case answers[i].outcome == virtual.Undetermined:
			waits[k] = max(answers[i].retry, time.Second)
		case answers[i].outcome == virtual.NotServed:
			absent[k] = true
		}
	}
	return waits, first
}

// askSets is the answer, or the error, for each of sets, asked nameIndexSetsAtOnce at a time until end. A set whose answer is out at end
// is held in doubt; one whose caller left is not, since that says nothing about the upstream.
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
		k := keyOfSet(x.Remote, set)
		panics.Go(a.log, "a question of the shadowing check for a directory's indexes", func() {
			answers[i], failed[i] = a.asking.load(asking, "question for a directory's indexes", k, a.noted, a.note(x.Remote),
				func(asking context.Context) (setAnswer, error) {
					v, err := a.askSet(asking, x, set)
					if errors.Is(err, context.Canceled) && ctx.Err() == nil {
						a.inDoubt(k, nameServersRetry) // before the flight ends, so that a question that joined it meets the hold
					}
					return v, err
				})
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
			return setAnswer{outcome: virtual.Undetermined, retry: max(pr.RetryAfter, nameServersRetry)}, nil //nolint:nilerr // a request that failed decides nothing
		}
		call.Subject, call.MayFill = mirrorSubject, true
		if _, err := a.remotes.Metadata(limits.WithCharge(ctx, nil), call); err != nil {
			return setAnswer{outcome: virtual.Undetermined, retry: nameServersRetry}, ctx.Err()
		}
		return setAnswer{outcome: virtual.Served}, nil
	}
	return setAnswer{outcome: virtual.NotServed}, nil
}
