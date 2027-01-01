package formathost

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/virtual"
)

// settledAge is how long after its confirmation an index counts as stored for every reader: longer than the transaction that stored it with
// its rows lasts. A younger one that is found current after the rows were read may have been stored in between, so the rows are read again.
const settledAge = time.Minute

// rowsQuestion is one question for a name to a format whose names lie in rows of stored indexes and which names no index sets (Helm, CRAN,
// Debian, RPM), with what it did so far (R-REPO-048):
//
//	the rows list the name                                   ─▶ served, whatever their age
//	every document the answer rests on is current            ─▶ not served
//	one is due, the format has no NameRenewer                ─▶ renewed here, one conditional request each, and the rows are read again
//	one is due, the format has one, a publish                ─▶ queued, once a minute; the rows there are decide
//	one is due, the format has one, a configuration change   ─▶ queued once and waited for; the rows decide where the time for it ends
//	one is due by an invalidation                            ─▶ never decides: waited for as an index never read, or why it failed
//	a renewed document's lists are not parsed yet            ─▶ the lists parsed before decide (formerHolds), a change waits for the parse
type rowsQuestion struct {
	n  nameServers
	by authz.AskedBy
	ns formats.NameServer
	x  virtual.Exposure
	q  formats.NameQuery
	as virtual.Asking
	// since is when an index has to be confirmed to be current whatever its period; end is when the question ends, and readBy, at a
	// configuration change, when it stops waiting for what the stored rows can decide without.
	since, readBy, end time.Time
	renewer            formats.NameRenewer
	// got are the answers of the documents this question had renewed, current the documents found current before the last reading of the rows.
	got     map[setKey]setAnswer
	current map[string]bool
	queued  bool
}

// byRows is ServesName for a format without a NameIndexer (rowsQuestion).
func (n nameServers) byRows(ctx context.Context, by authz.AskedBy, ns formats.NameServer, x virtual.Exposure, q formats.NameQuery, as virtual.Asking) (virtual.ProbeResult, error) {
	now := time.Now()
	w := &rowsQuestion{
		n: n, by: by, ns: ns, x: x, q: q, as: as, since: as.Since, end: as.End, got: map[setKey]setAnswer{}, current: map[string]bool{},
	}
	if as.Mode == virtual.AskPublish {
		w.since, w.end = now, now.Add(n.wait)
	}
	if w.since.IsZero() {
		w.since = now
	}
	w.readBy = w.end
	if as.Mode == virtual.AskUntil {
		w.readBy = w.end.Add(-w.end.Sub(w.since) / heldReadShare)
	}
	if n.renewals != nil {
		w.renewer = n.renewals(formats.ID(x.Remote.Format))
	}
	return w.answer(ctx)
}

func (w *rowsQuestion) answer(ctx context.Context) (virtual.ProbeResult, error) {
	notServed := virtual.ProbeResult{Outcome: virtual.NotServed}
	for pause := nameServersPoll; ; {
		a, err := w.ns.ServesName(ctx, w.n.h, w.q)
		if err != nil {
			return undecided(), err
		}
		if a.Served {
			return virtual.ProbeResult{Outcome: virtual.Served}, nil
		}
		s, err := w.weigh(ctx, a)
		if err != nil {
			return undecided(), err
		}
		if s.young {
			continue // each document once
		}
		switch w.as.Mode {
		case virtual.AskLook:
			if a.Known && s.decides && len(s.due) == 0 {
				return notServed, nil
			}
			return undecided(), nil
		case virtual.AskStored:
			if s.decides {
				return notServed, nil
			}
			return undecided(), nil
		}
		if again, res, err := w.renew(ctx, &s); again || res != nil || err != nil {
			if again {
				continue
			}
			return *res, err
		}
		waits, err := w.queue(ctx, s)
		if err != nil {
			return undecided(), err
		}
		if s.decides && !waits && (a.Known || w.as.Mode == virtual.AskPublish) {
			return notServed, nil
		}
		until := w.end
		if s.decides {
			until = w.readBy
		}
		left := time.Until(until)
		if left <= 0 {
			if s.decides {
				return notServed, nil
			}
			return undecided(), nil
		}
		t := time.NewTimer(min(pause, left))
		select {
		case <-ctx.Done():
			t.Stop()
			return undecided(), ctx.Err()
		case <-t.C:
		}
		pause = min(2*pause, nameServersPollMax)
	}
}

// weighed is what an answer that is not served is worth: the documents past their period (due) and those an invalidation covers (voided)
// among those it rests on, and whether the rows decide apart from the due ones (decides). young says that a document was found current that
// may have been stored after the rows were read.
type weighed struct {
	due, voided    []formats.Path
	decides, young bool
}

// weigh reads how the documents of the answer stand. Those of an offline remote are not looked at: what it stores decides (step 3).
func (w *rowsQuestion) weigh(ctx context.Context, a formats.NameAnswer) (weighed, error) {
	if w.q.Offline || w.n.upstream.remotes == nil {
		return weighed{decides: a.Known || w.q.Offline && len(a.Former) > 0}, nil
	}
	paths := make([]string, 0, len(a.Rests)+len(a.Former))
	for _, p := range a.Rests {
		paths = append(paths, p.Path)
	}
	for _, f := range a.Former {
		paths = append(paths, f.Path.Path)
	}
	elapsed := time.Since(w.since) // before the read, whose ages are of its own time
	states, err := w.n.upstream.states(w.x.Remote).of(ctx, paths)
	if err != nil {
		return weighed{}, err
	}
	out, removed := weighed{}, false
	for _, p := range a.Rests {
		st := states[p.Path]
		renewed := w.got[keyOfSet(w.x.Remote, renewalOf(p.Path))].outcome == virtual.Served || st.Age < elapsed
		switch {
		case !st.Stored:
			removed = true
		case st.Current || renewed && !st.Voided:
			out.young = out.young || !w.current[p.Path] && st.Age < settledAge
			w.current[p.Path] = true
		case st.Voided:
			out.voided = append(out.voided, p)
		default:
			out.due = append(out.due, p)
		}
	}
	out.decides = !removed && len(out.voided) == 0 && (a.Known || w.formerHolds(a, states))
	return out, nil
}

// formerHolds says that the names parsed before answer for the lists that are not parsed yet: the format names each of them, and none was
// read before the last invalidation of it or of a document the answer rests on, whose states are given.
func (w *rowsQuestion) formerHolds(a formats.NameAnswer, states map[string]virtual.IndexState) bool {
	id := w.x.Remote.NumericID()
	for _, f := range a.Former {
		for _, p := range append([]formats.Path{f.Path}, a.Rests...) {
			if f.ParsedAt.Before(states[p.Path].VoidedAt) || !w.n.upstream.remotes.IndexValid(id, p.Path, f.ParsedAt) {
				return false
			}
		}
	}
	return len(a.Former) > 0
}

// renew has the remote renew the documents that are not current, for a format without a NameRenewer, each at most once for this question.
// again says that one was asked for, so that the rows are read again; res is the answer where the question ends here. Of what is left, a
// document past its period whose renewal failed, is held in doubt or has no time left decides as it is and is due no more; one an
// invalidation covers leaves the name undetermined, with why.
func (w *rowsQuestion) renew(ctx context.Context, s *weighed) (again bool, res *virtual.ProbeResult, err error) {
	if w.renewer != nil || len(s.due)+len(s.voided) == 0 {
		return false, nil, nil
	}
	up, r := w.n.upstream, w.x.Remote
	var left []askedSet
	var open []setAnswer
	for _, p := range s.due {
		set := renewalOf(p.Path)
		_, asked := w.got[keyOfSet(r, set)]
		if _, held := up.noted(r, set); !asked && !held {
			left = append(left, set)
		}
	}
	for _, p := range s.voided {
		set := renewalOf(p.Path)
		if v, asked := w.got[keyOfSet(r, set)]; asked {
			open = append(open, v)
		} else {
			left = append(left, set)
		}
	}
	s.due = nil
	inTime := time.Now().Before(w.readBy)
	switch {
	case len(open) > 0:
		return false, new(undecided(open...)), nil
	case !inTime && len(s.voided) > 0:
		return false, new(undecided(setAnswer{why: virtual.WhyLate})), nil
	case !inTime || len(left) == 0:
		return false, nil, nil
	}
	answers, delivered, err := up.ask(ctx, w.by, w.x, w.q.Name, left, w.readBy)
	switch {
	case errs.IsUpstreamElsewhere(err) && w.as.Mode == virtual.AskUntil:
		// This replica renews nothing: the change goes by what is stored.
		for _, set := range left {
			w.got[keyOfSet(r, set)] = setAnswer{outcome: virtual.Undetermined}
		}
		return true, nil, nil
	case err != nil || answers == nil && delivered:
		return false, new(undecided()), err
	case !delivered:
		return false, new(virtual.ProbeResult{Outcome: virtual.NotServed}), nil
	}
	maps.Copy(w.got, answers)
	return true, nil, nil
}

// queue has the format queue the renewal of the documents that are not current (formats.NameRenewer) and reports whether the answer waits
// for it. A configuration change queues it once and waits. A publish queues it at most once a minute for the same documents and scope, and
// goes by the rows there are; where an invalidation covers one it queues it whenever it asks, and waits, since those rows decide nothing.
func (w *rowsQuestion) queue(ctx context.Context, s weighed) (waits bool, err error) {
	docs := append(slices.Clone(s.voided), s.due...)
	if w.renewer == nil || len(docs) == 0 {
		return false, nil
	}
	waits = w.as.Mode == virtual.AskUntil
	if w.queued || !time.Now().Before(w.readBy) {
		return waits, nil
	}
	w.queued = true
	if waits || len(s.voided) > 0 {
		return waits, w.renewer.RenewNames(ctx, w.n.h, w.q, docs)
	}
	k := keyOfFile(w.x.Remote, formats.Path{Path: string(w.q.ViaSettings)}) // the scope
	for _, d := range docs {
		k.path += "\n" + d.Path
	}
	k.mark = queuedKey
	if _, held := w.n.upstream.held(k); held {
		return false, nil
	}
	if err := w.renewer.RenewNames(ctx, w.n.h, w.q, docs); err != nil {
		return false, err
	}
	w.n.upstream.inDoubt(k, setAnswer{outcome: virtual.Undetermined, retry: nameIndexDoubtMax})
	return false, nil
}
