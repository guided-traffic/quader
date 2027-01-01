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

	"github.com/guided-traffic/quader/internal/authz"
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

// nameIndexes asks a remote member's upstream for the index sets a [formats.NameIndexer] names, and for the stored indexes that are due,
// whichever format they are of (R-REPO-048, ADR-945).
type nameIndexes struct {
	// remotes asks the upstream and has the member store an index; nil leaves every set open.
	remotes virtual.Remotes
	// offline says that a remote may not contact its upstream now.
	offline func(repository.Repository) bool
	// absent notes the end of the time for which a file counts as one the upstream lacks (404, 410), and a set it refused as one it lacks
	// by the proof (refusedKey, Q-REPO-153590). It is the replica's own observation: what Valkey holds admits no write (R-ARCH-030).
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

// setKey is a file of a remote as it is configured: the remote, its config_version and the path; an index set goes by its first path. mark
// says what else a note is of.
type setKey struct {
	remote  int64
	version int64
	path    string
	mark    keyMark
}

// keyMark is what a note of a path is of.
type keyMark uint8

const (
	fileKey    keyMark = iota // the file, or the set whose first file it is
	refusedKey                // a set as a whole, of which the upstream refused a file
	renewalKey                // the renewal of the stored index at the path
	queuedKey                 // the renewal a publish queued for documents of a scope (formats.NameRenewer)
)

func keyOfFile(r repository.Repository, p formats.Path) setKey {
	return setKey{remote: r.NumericID(), version: r.Version, path: p.Path}
}

func keyOfSet(r repository.Repository, s askedSet) setKey {
	k := keyOfFile(r, s.paths[0])
	if s.renew {
		k.mark = renewalKey
	}
	return k
}

// refusedSet is the key of the note that the set of the key k is one the upstream lacks by the proof.
func refusedSet(k setKey) setKey {
	k.mark = refusedKey
	return k
}

// askedSet is what an asking asks the upstream for: the indexes of a directory of which the remote stores none, in the order they are asked,
// or, with renew, the one stored index that is due.
type askedSet struct {
	paths []formats.Path
	renew bool
}

// renewalOf is the asking for the stored index at path again.
func renewalOf(path string) askedSet {
	return askedSet{paths: []formats.Path{{Path: path}}, renew: true}
}

// setAnswer is what the upstream said of a set: Served, the remote stores an index of it now, or a due one is renewed; NotServed, it has
// none; Undetermined, with the wait and the reason. The times are of this replica's clock and compared by its monotonic part.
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

// lacks says that the upstream of r is noted to have none of a set: each of its files is missing, or the set is refused with the proof. A
// stored index is none it lacks: what is gone upstream is marked in the store.
func (a *nameIndexes) lacks(r repository.Repository, set askedSet) bool {
	return !set.renew && (a.missing(refusedSet(keyOfSet(r, set))) ||
		!slices.ContainsFunc(set.paths, func(p formats.Path) bool { return !a.missing(keyOfFile(r, p)) }))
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
func (a *nameIndexes) noted(r repository.Repository, set askedSet) (setAnswer, bool) {
	if a.lacks(r, set) {
		return setAnswer{outcome: virtual.NotServed}, true
	}
	return a.held(keyOfSet(r, set))
}

// held is the answer of what is held in doubt under k, with the rest of the time.
func (a *nameIndexes) held(k setKey) (setAnswer, bool) {
	if a.doubt == nil {
		return setAnswer{}, false
	}
	d, ok := a.doubt.Get(k)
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

// sameSets says that two reads of what r stores named the same sets with the same stored indexes, in whatever order; no two sets share a
// first path.
func sameSets(a, b []formats.IndexSet) bool {
	if len(a) != len(b) {
		return false
	}
	named := make(map[string]string, len(a))
	for _, set := range a {
		named[set.Paths[0].Path] = set.Stored
	}
	for _, set := range b {
		if stored, ok := named[set.Paths[0].Path]; !ok || stored != set.Stored {
			return false
		}
	}
	return true
}

// indexStates reads how the stored indexes of one remote stand, each once for a question.
type indexStates struct {
	a  *nameIndexes
	r  repository.Repository
	mu sync.Mutex
	// read are the states read so far; a path without a stored document is in it as the zero state.
	read map[string]virtual.IndexState
}

func (a *nameIndexes) states(r repository.Repository) *indexStates {
	return &indexStates{a: a, r: r, read: map[string]virtual.IndexState{}}
}

// of are the states of the indexes at paths, those not read yet in one statement. Without the remote engine every index is as current as
// can be known.
func (s *indexStates) of(ctx context.Context, paths []string) (map[string]virtual.IndexState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out, missing := make(map[string]virtual.IndexState, len(paths)), []string(nil)
	for _, p := range paths {
		if _, ok := s.read[p]; !ok {
			missing = append(missing, p)
		}
	}
	switch {
	case len(missing) == 0:
	case s.a.remotes == nil:
		for _, p := range missing {
			s.read[p] = virtual.IndexState{Stored: true, Current: true}
		}
	default:
		states, err := s.a.remotes.IndexStates(ctx, s.r, missing)
		if err != nil {
			return nil, err
		}
		for _, p := range missing {
			s.read[p] = states[p]
		}
	}
	for _, p := range paths {
		out[p] = s.read[p]
	}
	return out, nil
}

// undecided is the answer of a question some sets left open: the longest wait of them, in whole seconds, and why, failed where one of them
// failed, else late; without one, the wait of a scope that did not settle.
func undecided(open ...setAnswer) virtual.ProbeResult {
	var wait time.Duration
	var why virtual.Why
	for _, v := range open {
		wait, why = max(wait, v.retry), max(why, v.why)
	}
	if wait <= 0 {
		wait = nameServersRetry
	}
	return virtual.ProbeResult{Outcome: virtual.Undetermined, RetryAfter: (wait + time.Second - 1).Truncate(time.Second), Why: why}
}

// ask asks the upstream of a remote member for index sets, for a publish of name or a name a configuration change finds held (R-REPO-048).
// A name the member's delivery rules do not deliver asks nobody (delivered false), and one that could not be decided is an answer without
// sets. Else each set is asked once, those of questions that run at the same time together (settle). by is whose act the check is for: the event of an index that is stored
// names the one whose question asked for it. The error is the end of ctx, or
// errs.ErrUpstreamElsewhere of a replica that contacts no upstream.
func (a *nameIndexes) ask(ctx context.Context, by authz.AskedBy, x virtual.Exposure, name string, sets []askedSet, end time.Time,
) (answers map[setKey]setAnswer, delivered bool, err error) {
	delivered, err = a.delivers(ctx, x, name, sets[0])
	switch {
	case ctx.Err() != nil:
		return nil, true, ctx.Err()
	case err != nil:
		return nil, true, nil //nolint:nilerr // a stored-state read that fails decides nothing: undetermined
	case !delivered:
		return nil, false, nil
	}
	answers, err = a.settle(ctx, by, x, sets, end)
	return answers, true, err
}

// delivers says whether the remote member's delivery rules deliver a name: no set is asked for the sake of one they do not. set is one the
// name needs. The error is a stored-state read that failed.
func (a *nameIndexes) delivers(ctx context.Context, x virtual.Exposure, name string, set askedSet) (bool, error) {
	_, err := a.remotes.Cached(ctx, virtual.RemoteCall{Remote: x.Remote, Addressed: x.Virtual, Path: set.paths[0].Path, Package: name})
	if errs.IsRuleRefusal(err) {
		return false, nil
	}
	return err == nil, err
}

// settle asks the upstream for the sets until end and returns the answer of each, one that is not settled with the time until it is asked
// again and the reason. The error is the end of ctx, or the first failure that is no answer of the upstream, whose set has none.
func (a *nameIndexes) settle(ctx context.Context, by authz.AskedBy, x virtual.Exposure, sets []askedSet, end time.Time) (map[setKey]setAnswer, error) {
	// A cancellation and no deadline: the remote engine counts no request its caller ended toward the circuit (R-REPO-029).
	asking, stop := context.WithCancel(ctx)
	defer stop()
	defer time.AfterFunc(time.Until(end), stop).Stop()
	answers, failed := a.askSets(ctx, asking, by, x, sets)
	first := a.refusedSets(ctx, asking, x, sets, answers)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	out := make(map[setKey]setAnswer, len(sets))
	for i, set := range sets {
		k := keyOfSet(x.Remote, set)
		switch err := failed[i]; {
		case err != nil && !errors.Is(err, context.Canceled):
			first = cmp.Or(first, err)
		case err != nil:
			out[k] = setAnswer{outcome: virtual.Undetermined, retry: nameServersRetry, why: virtual.WhyLate}
		case answers[i].outcome == virtual.Undetermined:
			answers[i].retry = max(answers[i].retry, time.Second)
			out[k] = answers[i]
		default:
			out[k] = answers[i]
		}
	}
	return out, first
}

// refusedSets decides the sets of an asking of which the upstream refused a file and has none, once all its sets ended (Q-REPO-153590): a set
// is one the upstream lacks where the remote read the upstream after the last 403 of the asking, by the index of another set or else by one
// control probe, and the upstream refuses the set's file again after that. Every other set stays undetermined.
// The error is the first failure that is no answer of the upstream.
func (a *nameIndexes) refusedSets(ctx, asking context.Context, x virtual.Exposure, sets []askedSet, answers []setAnswer) error {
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
func (a *nameIndexes) control(asking context.Context, x virtual.Exposure, sets []askedSet, read string) (setAnswer, error) {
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
func indexNames(sets []askedSet) []string {
	var out []string
	for _, set := range sets {
		for _, p := range set.paths {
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
func (a *nameIndexes) askSets(ctx, asking context.Context, by authz.AskedBy, x virtual.Exposure, sets []askedSet) ([]setAnswer, []error) {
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
				ask := a.askSet
				if set.renew {
					ask = a.renew
				}
				v, err := ask(asking, by, x, set)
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
// publisher needs no cache-fill right for it and pays nothing; its event names them (by). The error is the end of ctx or errs.ErrUpstreamElsewhere.
func (a *nameIndexes) askSet(ctx context.Context, by authz.AskedBy, x virtual.Exposure, set askedSet) (setAnswer, error) {
	refused := setAnswer{outcome: virtual.Undetermined, retry: nameServersRetry, why: virtual.WhyFailed}
	for _, p := range set.paths {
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
		call.Subject, call.MayFill, call.AskedBy = mirrorSubject, true, by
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

// renew has the remote renew the stored index of set, which is due, as a client's read of it does: one conditional request, whose answer is
// verified, bounded and stored alike, by the system as every index fill of the check. Served is an index the upstream confirmed or replaced,
// or no longer has: what the remote stores then is what it serves. The answer decides and not the index's period, which can be zero. It is
// undetermined where the remote answers with what it had, for a refusal, a failure, an open circuit or its pace.
func (a *nameIndexes) renew(ctx context.Context, by authz.AskedBy, x virtual.Exposure, set askedSet) (setAnswer, error) {
	p := set.paths[0]
	doc, err := a.remotes.Metadata(limits.WithCharge(ctx, nil), virtual.RemoteCall{
		Remote: x.Remote, Addressed: x.Virtual, Path: p.Path, Subject: mirrorSubject, MayFill: true, AskedBy: by,
	})
	failed := setAnswer{outcome: virtual.Undetermined, retry: nameServersRetry}
	switch {
	case ctx.Err() != nil:
		return setAnswer{}, ctx.Err()
	case errs.IsUpstreamElsewhere(err):
		return setAnswer{}, err
	case errs.KindOf(err) == errs.NotFound || err == nil && doc.Gone:
		// Of a directory with another index, that one is asked for next.
		a.noteMissing(x.Remote, keyOfFile(x.Remote, p))
	case err != nil:
		failed.retry, failed.why = max(failed.retry, errs.RetryAfterOf(err)), whyOf(proxy.WhyOf(err))
		return failed, nil
	case doc.Stale:
		failed.retry, failed.why = max(failed.retry, doc.RetryAfter), doc.Why
		return failed, nil
	}
	return setAnswer{outcome: virtual.Served}, nil
}
