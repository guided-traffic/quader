package formathost

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"path"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// NameIndexAbsentCacheName is the registered name of the note of the indexes an upstream lacks (R-ARCH-032, Q-REPO-8170).
const NameIndexAbsentCacheName = "name_index_absent"

// nameIndexAbsentEntries bounds that note; nameIndexAbsentTTL is the longest notFoundTtlSeconds of a remote (R-REPO-028): a note carries
// its own end, which is no later.
const (
	nameIndexAbsentEntries = 12288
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
	// absent notes the end of the time for which a file counts as one the upstream lacks (404, 410), and a set it refused as one it lacks
	// by the proof (setKey.refused, Q-REPO-153590). It is the replica's own observation: what Valkey holds admits no write (R-ARCH-030).
	absent *cache.Cache[setKey, time.Time]
	// doubt notes until when a set that was asked for and not settled is not asked for again, and why it was not settled (Q-REPO-8240).
	// It only refuses: a set in doubt is undetermined, and no answer that lets a publish pass reads it.
	doubt *cache.Cache[setKey, setDoubt]
	// asking joins the questions for one set that run at the same time.
	asking flights[setKey, setAnswer]
	// reading bounds how many held names of configuration changes are read at a time (heldAtOnce).
	reading chan struct{}
	log     *slog.Logger
}

// setKey is a file of a remote as it is configured: the remote, its config_version and the path; an index set goes by its first path.
// refused marks the note of a set as a whole, of which the upstream refused a file.
type setKey struct {
	remote  int64
	version int64
	path    string
	refused bool
}

func keyOfFile(r repository.Repository, p formats.Path) setKey {
	return setKey{remote: r.NumericID(), version: r.Version, path: p.Path}
}

func keyOfSet(r repository.Repository, set []formats.Path) setKey { return keyOfFile(r, set[0]) }

// refusedSet is the key of the note that the set of the key k is one the upstream lacks by the proof.
func refusedSet(k setKey) setKey {
	k.refused = true
	return k
}

// setAnswer is what the upstream said of a set: Served, the remote stores an index of it now; NotServed, it has none; Undetermined, with the
// wait and the reason. The times are of this replica's clock and compared by its monotonic part.
type setAnswer struct {
	outcome virtual.ProbeOutcome
	retry   time.Duration
	why     virtual.Why
	// refusedAt is when the last 403 came to an undetermined set of which every file is missing or refused, one at least refused; zero for
	// every other set. refused is the path of that 403. refusedSets decides the set.
	refusedAt time.Time
	refused   string
	// read is the index of the set that the upstream answered 2xx, whatever became of it, and readAt when; "" for none.
	read   string
	readAt time.Time
}

// setDoubt is a set that is not settled: its answer, and when it may be asked for again. One that was refused and has no proof yet
// (setAnswer.refusedAt) is not asked for by a question that meets it either: the question goes on with the proof.
type setDoubt struct {
	end time.Time
	v   setAnswer
}

func newNameIndexes(remotes virtual.Remotes, offline func(repository.Repository) bool, caches *cache.Registry, log *slog.Logger) *nameIndexes {
	a := &nameIndexes{remotes: remotes, offline: offline, reading: make(chan struct{}, heldAtOnce), log: log}
	if caches != nil {
		a.absent = cache.Register(caches, NameIndexAbsentCacheName, cache.Options[setKey, time.Time]{
			MaxEntries: nameIndexAbsentEntries, SafetyTTL: nameIndexAbsentTTL,
		})
		a.doubt = cache.Register(caches, NameIndexDoubtCacheName, cache.Options[setKey, setDoubt]{
			MaxEntries: nameIndexDoubtEntries, SafetyTTL: nameIndexDoubtMax,
		})
	}
	return a
}

// lacks says that the upstream of r is noted to have none of a set: each of its files is missing, or the set is refused with the proof.
func (a *nameIndexes) lacks(r repository.Repository, set []formats.Path) bool {
	return a.missing(refusedSet(keyOfSet(r, set))) ||
		!slices.ContainsFunc(set, func(p formats.Path) bool { return !a.missing(keyOfFile(r, p)) })
}

// missing says that the note of k holds.
func (a *nameIndexes) missing(k setKey) bool {
	if a.absent == nil {
		return false
	}
	end, ok := a.absent.Get(k)
	return ok && time.Now().Before(end)
}

// noted is the answer the replica gives for a set without a request: NotServed for one the upstream lacks, Undetermined with the rest of
// the time and the reason for one held in doubt.
func (a *nameIndexes) noted(r repository.Repository, set []formats.Path) (setAnswer, bool) {
	if a.lacks(r, set) {
		return setAnswer{outcome: virtual.NotServed}, true
	}
	if a.doubt == nil {
		return setAnswer{}, false
	}
	d, ok := a.doubt.Get(keyOfSet(r, set))
	d.v.retry = time.Until(d.end)
	return d.v, ok && d.v.retry > 0
}

// inDoubt holds a set with its answer v for v.retry, nameServersRetry at least and nameIndexDoubtMax at most.
func (a *nameIndexes) inDoubt(k setKey, v setAnswer) {
	if a.doubt != nil {
		a.doubt.Set(k, setDoubt{end: time.Now().Add(min(max(v.retry, nameServersRetry), nameIndexDoubtMax)), v: v})
	}
}

// noteMissing keeps for the notFoundTtlSeconds of r that its upstream lacks what k names. A remote that is offline now may have answered
// without its upstream, which says nothing about what that has.
func (a *nameIndexes) noteMissing(r repository.Repository, k setKey) {
	s, ok := r.Remote()
	if a.absent == nil || !ok || s.Cache.NotFoundTTLSeconds <= 0 || a.offline(r) {
		return
	}
	a.absent.Set(k, time.Now().Add(time.Duration(s.Cache.NotFoundTTLSeconds)*time.Second))
}

// unsettled are the sets the upstream may have: those neither the note nor this question's own absent holds as absent.
func (a *nameIndexes) unsettled(r repository.Repository, sets [][]formats.Path, absent map[setKey]bool) [][]formats.Path {
	var out [][]formats.Path
	for _, set := range sets {
		if !absent[keyOfSet(r, set)] && !a.lacks(r, set) {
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
// sets and why: failed where one of them is, else late. The error is the end of ctx, or errs.ErrUpstreamElsewhere of a replica that contacts no upstream.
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
	if len(waits) > 0 {
		var wait time.Duration // the longest of the sets that are not settled
		var why virtual.Why
		for _, w := range waits {
			wait, why = max(wait, w.retry), max(why, w.why)
		}
		return virtual.ProbeResult{Outcome: virtual.Undetermined, RetryAfter: (wait + time.Second - 1).Truncate(time.Second), Why: why}, nil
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
// until it is asked again and the reason. The error is the end of ctx, or the first failure that is no answer of the upstream.
func (a *nameIndexes) settle(ctx context.Context, x virtual.Exposure, sets [][]formats.Path, end time.Time, absent map[setKey]bool) (map[setKey]setAnswer, error) {
	// A cancellation and no deadline: the remote engine counts no request its caller ended toward the circuit (R-REPO-029).
	asking, stop := context.WithCancel(ctx)
	defer stop()
	defer time.AfterFunc(time.Until(end), stop).Stop()
	answers, failed := a.askSets(ctx, asking, x, sets)
	first := a.refusedSets(ctx, asking, x, sets, answers)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	waits := map[setKey]setAnswer{}
	for i, set := range sets {
		k := keyOfSet(x.Remote, set)
		switch err := failed[i]; {
		case err != nil && !errors.Is(err, context.Canceled):
			first = cmp.Or(first, err)
		case err != nil:
			waits[k] = setAnswer{outcome: virtual.Undetermined, retry: nameServersRetry, why: virtual.WhyLate}
		case answers[i].outcome == virtual.Undetermined:
			answers[i].retry = max(answers[i].retry, time.Second)
			waits[k] = answers[i]
		case answers[i].outcome == virtual.NotServed:
			absent[k] = true
		}
	}
	return waits, first
}

// refusedSets decides the sets of an asking of which the upstream refused a file and has none, once all its sets ended (Q-REPO-153590): a set
// is one the upstream lacks where the remote read the upstream after the last 403 of the asking, by the index of another set or else by one
// control probe, and the upstream refuses the set's file again after that. Every other set stays undetermined.
// The error is the first failure that is no answer of the upstream.
func (a *nameIndexes) refusedSets(ctx, asking context.Context, x virtual.Exposure, sets [][]formats.Path, answers []setAnswer) error {
	var read, last setAnswer // the last read of the asking, and the set that was refused last
	for _, v := range answers {
		if v.readAt.After(read.readAt) {
			read = v
		}
		if v.refusedAt.After(last.refusedAt) {
			last = v
		}
	}
	if last.refusedAt.IsZero() {
		return nil
	}
	control, err := setAnswer{outcome: virtual.Served}, error(nil)
	if !read.readAt.After(last.refusedAt) {
		control, err = a.control(asking, x, sets, read.read)
	}
	var again []int // the refused sets, after a read that is later than each one's last 403
	for i, v := range answers {
		switch {
		case v.refusedAt.IsZero():
		case control.outcome == virtual.Served:
			again = append(again, i)
		default:
			answers[i] = control
			a.decided(ctx, x.Remote, keyOfSet(x.Remote, sets[i]), control, err)
		}
	}
	failed := make([]error, len(again))
	a.atOnce(len(again), func(n int) {
		i := again[n]
		answers[i], failed[n] = a.refusedAgain(asking, x, answers[i].refused)
		a.decided(ctx, x.Remote, keyOfSet(x.Remote, sets[i]), answers[i], failed[n])
	}, func(n int, err error) { failed[n] = err })
	return cmp.Or(err, cmp.Or(failed...))
}

// refusedAgain asks the upstream once more for the file it refused last of a set, after the remote read the upstream: NotServed where it
// refuses it again, which makes the set one the upstream lacks; undetermined at every other answer, since the 403 before did not last.
func (a *nameIndexes) refusedAgain(asking context.Context, x virtual.Exposure, file string) (setAnswer, error) {
	late := setAnswer{outcome: virtual.Undetermined, retry: nameServersRetry, why: virtual.WhyLate}
	if asking.Err() != nil {
		return late, nil //nolint:nilerr // the end of the asking
	}
	pr, err := a.remotes.Probe(asking, virtual.RemoteCall{Remote: x.Remote, Addressed: x.Virtual, Path: file})
	switch {
	case asking.Err() != nil:
		return late, nil //nolint:nilerr // the end of the asking
	case err != nil:
		return setAnswer{outcome: virtual.Undetermined, retry: nameServersRetry}, err
	case pr.Outcome == virtual.Undetermined && pr.Refused:
		return setAnswer{outcome: virtual.NotServed}, nil
	}
	late.retry, late.why = max(late.retry, pr.RetryAfter), max(late.why, pr.Why)
	return late, nil
}

// decided puts the answer v of the refused set k in place of what askSets held: the note of one the upstream lacks, the hold of one that
// stays undetermined, and nothing where err, which is no answer of the upstream, kept it from one. A caller that left (ctx) leaves the
// refusal held, and the next question goes on with the proof.
func (a *nameIndexes) decided(ctx context.Context, r repository.Repository, k setKey, v setAnswer, err error) {
	switch {
	case v.outcome == virtual.NotServed:
		a.noteMissing(r, refusedSet(k)) // before the hold goes, so that no question between the two asks anew
	case ctx.Err() != nil:
		return
	case err == nil:
		a.inDoubt(k, v)
		return
	}
	if a.doubt != nil {
		a.doubt.Remove(k)
	}
}

// control asks the upstream whether the remote reads it now: one probe of the index at read, one this asking read before, or else of an index
// the remote stores. Served is the proof; everything else is undetermined with its reason, and so is a remote that stores none. The probe
// names no package and stores nothing.
func (a *nameIndexes) control(asking context.Context, x virtual.Exposure, sets [][]formats.Path, read string) (setAnswer, error) {
	open := setAnswer{outcome: virtual.Undetermined, retry: nameServersRetry}
	late, failed := open, open
	late.why, failed.why = virtual.WhyLate, virtual.WhyFailed
	if read == "" {
		stored, ok, err := a.remotes.StoredIndex(asking, x.Remote.NumericID(), indexNames(sets))
		switch {
		case asking.Err() != nil:
			return late, nil //nolint:nilerr // the end of the asking
		case err != nil:
			return open, err
		case !ok:
			return failed, nil
		}
		read = stored
	}
	if asking.Err() != nil {
		return late, nil //nolint:nilerr // the end of the asking
	}
	pr, err := a.remotes.Probe(asking, virtual.RemoteCall{Remote: x.Remote, Addressed: x.Virtual, Path: read})
	switch {
	case err == nil && pr.Outcome == virtual.Served:
		return setAnswer{outcome: virtual.Served}, nil // sent after the last 403
	case asking.Err() != nil:
		return late, nil //nolint:nilerr // the end of the asking
	case err != nil:
		return open, err
	case pr.Outcome == virtual.Undetermined:
		return setAnswer{outcome: virtual.Undetermined, retry: max(pr.RetryAfter, nameServersRetry), why: pr.Why}, nil
	}
	return failed, nil
}

// indexNames are the last segments of the sets' paths, each once.
func indexNames(sets [][]formats.Path) []string {
	var out []string
	for _, set := range sets {
		for _, p := range set {
			if n := path.Base(p.Path); !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return out
}

// atOnce runs do for each number below n, nameIndexSetsAtOnce at a time, and returns when all ended; failed takes the error of one that
// panicked.
func (a *nameIndexes) atOnce(n int, do func(i int), failed func(i int, err error)) {
	var wg sync.WaitGroup
	turns := make(chan struct{}, nameIndexSetsAtOnce)
	for i := range n {
		turns <- struct{}{}
		wg.Add(1)
		panics.Go(a.log, "a question of the shadowing check for a directory's indexes", func() { do(i) }, func(err error) {
			if err != nil {
				failed(i, errs.Wrap(err, "formathost.names"))
			}
			<-turns
			wg.Done()
		})
	}
	wg.Wait()
}

// askSets is the answer, or the error, for each of sets, asked nameIndexSetsAtOnce at a time until asking ends. A set that is not settled is
// held in doubt, one the upstream refused with its refusal (refusedSets decides it) and one whose answer is out at the end as late; one
// whose caller left (ctx) is not, since that says nothing about the upstream.
func (a *nameIndexes) askSets(ctx, asking context.Context, x virtual.Exposure, sets [][]formats.Path) ([]setAnswer, []error) {
	answers, failed := make([]setAnswer, len(sets)), make([]error, len(sets))
	hold := func(k setKey, v setAnswer) {
		if v.outcome == virtual.Undetermined {
			a.inDoubt(k, v)
		}
	}
	a.atOnce(len(sets), func(i int) {
		set, k := sets[i], keyOfSet(x.Remote, sets[i])
		answers[i], failed[i] = a.asking.load(asking, "question for a directory's indexes", k,
			func(setKey) (setAnswer, bool) { return a.noted(x.Remote, set) }, hold,
			func(asking context.Context) (setAnswer, error) {
				v, err := a.askSet(asking, x, set)
				if errors.Is(err, context.Canceled) && ctx.Err() == nil {
					// Before the flight ends, so that a question that joined it meets the hold.
					a.inDoubt(k, setAnswer{outcome: virtual.Undetermined, why: virtual.WhyLate})
				}
				return v, err
			})
	}, func(i int, err error) { failed[i] = err })
	return answers, failed
}

// askSet asks the upstream for the indexes of one set (ADR-945): the engine's probe of each in turn, which stores nothing and reads no
// negative entry, and of the first that is there the engine's fetch, which verifies, bounds and stores it. A file the upstream lacks is noted
// at once and one that is noted is not asked for; one it refuses does not end the asking (setAnswer.refusedAt), every other answer does. The
// probe names no package, since the answer holds for every name. The fetch is the system's, as every index fill of the check is: the
// publisher needs no cache-fill right for it and pays nothing. The error is the end of ctx or errs.ErrUpstreamElsewhere.
func (a *nameIndexes) askSet(ctx context.Context, x virtual.Exposure, set []formats.Path) (setAnswer, error) {
	refused := setAnswer{outcome: virtual.Undetermined, retry: nameServersRetry, why: virtual.WhyFailed}
	for _, p := range set {
		k := keyOfFile(x.Remote, p)
		if a.missing(k) {
			continue
		}
		call := virtual.RemoteCall{Remote: x.Remote, Addressed: x.Virtual, Path: p.Path}
		if ctx.Err() != nil {
			return setAnswer{}, ctx.Err()
		}
		pr, err := a.remotes.Probe(ctx, call)
		now := time.Now()
		switch {
		case ctx.Err() != nil:
			return setAnswer{}, ctx.Err()
		case errs.IsUpstreamElsewhere(err):
			return setAnswer{}, err
		case err == nil && pr.Outcome == virtual.NotServed:
			a.noteMissing(x.Remote, k)
			continue
		case err == nil && pr.Outcome == virtual.Undetermined && pr.Refused:
			refused.refusedAt, refused.refused = now, p.Path
			continue
		case err != nil || pr.Outcome != virtual.Served:
			return setAnswer{outcome: virtual.Undetermined, retry: max(pr.RetryAfter, nameServersRetry), why: pr.Why}, nil //nolint:nilerr // a request that failed decides nothing
		}
		v := setAnswer{outcome: virtual.Served, read: p.Path, readAt: now}
		call.Subject, call.MayFill = mirrorSubject, true
		if _, err := a.remotes.Metadata(limits.WithCharge(ctx, nil), call); err != nil {
			v.outcome, v.retry, v.why = virtual.Undetermined, nameServersRetry, whyOf(proxy.WhyOf(err))
			return v, ctx.Err()
		}
		return v, nil
	}
	if !refused.refusedAt.IsZero() {
		return refused, nil
	}
	return setAnswer{outcome: virtual.NotServed}, nil
}
