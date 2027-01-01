package formathost

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// nameServersRetry is how long a caller is told to wait when the scope of a remote member did not settle within nameServersWait: the
// format enqueued the fetch and the parse through the background path, and a retry decides once they ended (R-DEB-023, Q-DEB-41).
const nameServersRetry = 10 * time.Second

// nameServersWait bounds how long the check waits for the fill a format's NameServer queued when it found the scope unread (R-REPO-048,
// Q-REPO-270): the first publish waits for one fill of the remote's index, as a format with a package document waits for its one probe,
// instead of answering shadow_check_unavailable, on which a first helm cm-push failed. A fill that has not ended by then (an
// upstream that hangs, no replica claiming the job) answers as before.
const nameServersWait = 10 * time.Second

// nameServersPoll is the first pause between two questions while the check waits; each pause doubles up to nameServersPollMax, so a fill
// of a small index is seen within a few hundredths of a second and a long one costs a question a second.
const (
	nameServersPoll    = 50 * time.Millisecond
	nameServersPollMax = time.Second
)

// nameServers is the virtual engine's NameServers (Q-REPO-270): it asks the format's NameServer of the remote member for the name in
// the scope of the virtual repository of the pair. A format without one (every format whose upstream has a document per package) is
// asked by the engine's probe and never reaches this.
type nameServers struct {
	h formats.Host
	// of is the NameServer of a format, nil for one without; the registry's in the product.
	of func(formats.ID) formats.NameServer
	// indexes is the NameIndexer of a format, nil for one without; the registry's in the product.
	indexes func(formats.ID) formats.NameIndexer
	// renewals is the NameRenewer of a format, nil for one without; the registry's in the product.
	renewals func(formats.ID) formats.NameRenewer
	// upstream asks a remote member's upstream for the index sets of a NameIndexer, has it renew a stored index that is due, and says how
	// those stand.
	upstream *nameIndexes
	// wait bounds a publish's wait for an unread scope's fill, or for the upstream's answers (nameServersWait in the product).
	wait time.Duration
	// globalOffline says that no remote repository may contact its upstream now (R-REPO-031, the remote engine's GlobalOffline); nil
	// is never.
	globalOffline func() bool
}

// bindingHost is the Host a NameServer is handed when the shadowing check runs: the data ports of the formats, the reading cache and nothing else. The
// check runs inside the virtual engine, which is built before the format host (the host's Resolver is the engine); a NameServer reads
// the rows of its format's data port through FormatData, keeps what it parsed through Readings, and every other method of the contract is absent here and panics if called.
type bindingHost struct {
	formats.Host
	b *Bindings
}

func (h bindingHost) FormatData(id formats.ID) any { return h.b.Get(id) }

func (h bindingHost) Readings() formats.ReadingCache { return h.b.Readings() }

// NewNameServers returns the virtual engine's name servers over the data ports of the formats. globalOffline is the remote engine's
// global offline mode (R-REPO-031), which the question passes on as NameQuery.Offline with a remote's own offline mode. remotes asks the
// upstream of a member for the index sets a formats.NameIndexer names; caches holds the note of those the upstream lacks and the note of
// those that could not be settled, and nil keeps none.
func NewNameServers(b *Bindings, remotes virtual.Remotes, globalOffline func() bool, caches *cache.Registry, log *slog.Logger) virtual.NameServers {
	n := nameServers{
		h: bindingHost{b: b}, of: registeredNameServer, indexes: registeredNameIndexer, renewals: registeredNameRenewer, wait: nameServersWait,
		globalOffline: globalOffline,
	}
	n.upstream = newNameIndexes(remotes, n.offline, caches, log)
	return n
}

func registeredNameIndexer(id formats.ID) formats.NameIndexer {
	return formats.RemoteCapabilities(id).NameIndexes
}

func registeredNameRenewer(id formats.ID) formats.NameRenewer {
	return formats.RemoteCapabilities(id).NameRenewals
}

func registeredNameServer(id formats.ID) formats.NameServer {
	return formats.RemoteCapabilities(id).Names
}

// ServesName implements [virtual.NameServers]. A scope the remote has not read yet is asked again until the fill the format queued has
// settled it, for nameServersWait at a publish and until its end at a configuration change (R-REPO-048, Q-REPO-270). A remote whose format has no
// NameServer, whose answer fails, or whose scope is still unread then is undetermined: a publisher without manage gets 503
// shadow_check_unavailable, and a configuration change confirms the name unchecked (Q-REPO-45760). The
// question says whether the remote is offline (step 3, Q-ARCH-1470): it serves only what it stores, and no fill would ever settle its
// scope. It carries the remote's own settings and its upstream's address, from which a format reads the directories the remote names
// (ADR-946). A stored index that is due is renewed before it answers that the name is not served (rowsQuestion). A format whose indexes
// stand beside the packages queues no fill and is not waited for (besidePackages).
func (n nameServers) ServesName(ctx context.Context, c virtual.Caller, x virtual.Exposure, name string, as virtual.Asking) (virtual.ProbeResult, error) {
	ns := n.of(formats.ID(x.Remote.Format))
	if ns == nil {
		return virtual.ProbeResult{Outcome: virtual.Undetermined}, nil
	}
	q := n.query(x)
	q.Name, q.Path = name, c.Publish
	if as.Mode == virtual.AskRows {
		return n.rowsAlone(ctx, ns, q)
	}
	ix := n.indexer(x.Remote)
	switch {
	case ix == nil:
		return n.byRows(ctx, c.AskedBy, ns, x, q, as)
	case as.Mode == virtual.AskPublish:
		return n.besidePackages(ctx, c.AskedBy, ns, ix, x, q)
	}
	// A configuration change has the directories asked by Held; here it takes the names a stored index lists.
	a, err := ns.ServesName(ctx, n.h, q)
	switch {
	case err != nil || !a.Served && !a.Known:
		return undecided(), err
	case a.Served:
		return virtual.ProbeResult{Outcome: virtual.Served}, nil
	}
	return virtual.ProbeResult{Outcome: virtual.NotServed}, nil
}

// rowsAlone is the answer of the rows there are (virtual.AskRows): the format queues nothing, and a name they do not list is undetermined.
func (n nameServers) rowsAlone(ctx context.Context, ns formats.NameServer, q formats.NameQuery) (virtual.ProbeResult, error) {
	q.StoredOnly = true
	a, err := ns.ServesName(ctx, n.h, q)
	if err != nil || !a.Served {
		return undecided(), err
	}
	return virtual.ProbeResult{Outcome: virtual.Served}, nil
}

// query is the question to the format of the pair x, without a name and a path.
func (n nameServers) query(x virtual.Exposure) formats.NameQuery {
	return formats.NameQuery{
		Remote: repoRef(x.Remote), RemoteSettings: memberOf(x.Remote.Config, x.Remote.Format), Upstream: upstreamOf(x.Remote),
		Via: repoRef(x.Virtual), ViaSettings: memberOf(x.Virtual.Config, x.Virtual.Format), Offline: n.offline(x.Remote),
	}
}

// indexer is the NameIndexer of a remote's format, nil for one without.
func (n nameServers) indexer(r repository.Repository) formats.NameIndexer {
	if n.indexes == nil {
		return nil
	}
	return n.indexes(formats.ID(r.Format))
}

// besidePackages is ServesName for a format whose indexes stand beside the packages (R-REPO-048, ADR-945): the rows decide once every
// index set the publish has to have read is stored and current, or is one the upstream lacks. The upstream is asked for the sets that are
// neither, each at most once, and then sets and rows are read once more: a set that is still unread then, or a scope unread for another
// reason, is undetermined at once, since no fill is queued that a wait could see end.
// What a reading decides is look's to say; one that decides nothing and names no set is made once more, since a reading that finds a stored
// index lost names it only then. nameServersWait begins when the upstream is first asked: reading what is stored takes none of it.
func (n nameServers) besidePackages(ctx context.Context, by authz.AskedBy, ns formats.NameServer, ix formats.NameIndexer, x virtual.Exposure, q formats.NameQuery,
) (virtual.ProbeResult, error) {
	got, end := map[setKey]setAnswer{}, time.Time{}
	for again := false; ; {
		r, err := n.look(ctx, ns, ix, x, q, got, n.upstream.states(x.Remote), false)
		switch {
		case err != nil:
			return undecided(), err
		case r.outcome != virtual.Undetermined:
			return virtual.ProbeResult{Outcome: r.outcome}, nil
		case len(r.open) > 0 || len(r.left) == 0 && again || n.upstream.remotes == nil:
			return undecided(r.open...), nil
		case len(r.left) == 0:
			again = true // what is stored changed while it was read, or the scope is unread for another reason
			continue
		}
		again = false
		if end.IsZero() {
			end = time.Now().Add(n.wait)
		}
		answers, delivered, err := n.upstream.ask(ctx, by, x, q.Name, r.left, end)
		switch {
		case err != nil || answers == nil && delivered:
			return undecided(), err
		case !delivered:
			return virtual.ProbeResult{Outcome: virtual.NotServed}, nil
		}
		maps.Copy(got, answers)
	}
}

// nameReading is what one reading of the store says of a name: its outcome, and of an undetermined one the sets the upstream may be asked for
// (left) and the answers of those that were asked in vain or are held in doubt (open). Without either, what is stored changed meanwhile, or
// the scope is unread for another reason.
type nameReading struct {
	outcome virtual.ProbeOutcome
	left    []askedSet
	open    []setAnswer
}

// look is one reading of what the remote stores for a name, without a request: served where a row lists it; not served where every index
// set the format names is one the upstream lacks or has a stored index that decides (need); else undetermined. got are the answers of the
// sets this question asked, and last says that it asks for no more.
//
// "Not served" is answered only on a reading that stayed the same. The sets and how their indexes stand are read before the rows, so that a
// set another publish stores between the two reads is one the rows are read again for, and no index counts as current that was renewed after
// its rows were read; and the sets once more after the rows where every one that is unread is one the upstream lacks, so that a set that was
// stored or removed meanwhile is seen.
func (n nameServers) look(ctx context.Context, ns formats.NameServer, ix formats.NameIndexer, x virtual.Exposure, q formats.NameQuery, got map[setKey]setAnswer,
	states *indexStates, last bool,
) (nameReading, error) {
	r := nameReading{outcome: virtual.Undetermined}
	sets, err := ix.NameIndexes(ctx, n.h, q)
	if err != nil {
		return r, err
	}
	stored, err := states.of(ctx, storedOf(sets))
	if err != nil {
		return r, err
	}
	a, err := ns.ServesName(ctx, n.h, q)
	switch {
	case err != nil:
		return r, err
	case a.Served:
		return nameReading{outcome: virtual.Served}, nil
	}
	lacking, changed := 0, false
	for _, set := range sets {
		if set.Stored == "" && a.Known { // stored after the sets were read
			changed = true
			continue
		}
		switch need, s, v := n.upstream.need(x.Remote, set, stored[set.Stored], got, last); need {
		case needAsking:
			r.left = append(r.left, s)
		case needAnswer:
			r.open = append(r.open, v)
		case needReading:
			changed = true
		case needNone:
			lacking++
		case needMet:
		}
	}
	switch {
	case len(r.left) > 0 || len(r.open) > 0 || changed:
	case a.Known:
		r.outcome = virtual.NotServed
	case lacking == 0: // the scope is unread for another reason
	default:
		// What is unread the upstream does not have.
		after, err := ix.NameIndexes(ctx, n.h, q)
		if err != nil {
			return r, err
		}
		if sameSets(sets, after) {
			r.outcome = virtual.NotServed
		}
	}
	return r, nil
}

// storedOf are the paths of the stored indexes of sets.
func storedOf(sets []formats.IndexSet) []string {
	var out []string
	for _, s := range sets {
		if s.Stored != "" {
			out = append(out, s.Stored)
		}
	}
	return out
}

// setNeed is what an index set needs before a name counts as not served.
type setNeed uint8

const (
	needMet     setNeed = iota // nothing: its stored index decides
	needNone                   // nothing: the upstream has no index of it
	needAsking                 // the upstream's answer
	needAnswer                 // an answer it was asked for in vain, or that is held in doubt
	needReading                // another reading: its index was removed since the sets were read
)

// need says what a set still needs, st being the state of its stored index, got the answers of this question and last that it asks for no
// more. A stored index decides while it is current, or where this question renewed it. One past its period decides as it is once its
// renewal failed, is held in doubt or is not to be asked for; one an invalidation covers never does (R-REPO-048).
func (a *nameIndexes) need(r repository.Repository, set formats.IndexSet, st virtual.IndexState, got map[setKey]setAnswer, last bool) (setNeed, askedSet, setAnswer) {
	s := askedSet{paths: set.Paths}
	if set.Stored != "" {
		s = renewalOf(set.Stored)
		switch {
		case !st.Stored:
			return needReading, s, setAnswer{}
		case st.Current:
			return needMet, s, setAnswer{}
		}
	}
	v, asked := got[keyOfSet(r, s)]
	held, noted := setAnswer{}, false
	if !asked {
		held, noted = a.noted(r, s)
	}
	switch {
	case set.Stored != "" && !st.Voided && (asked || noted || last):
		return needMet, s, setAnswer{}
	case set.Stored == "" && (v.outcome == virtual.NotServed || held.outcome == virtual.NotServed):
		return needNone, s, setAnswer{}
	case asked && v.outcome == virtual.Served:
		return needAnswer, s, setAnswer{retry: nameServersRetry} // not what the remote stores
	case asked:
		return needAnswer, s, v
	case last:
		return needAnswer, s, held
	}
	return needAsking, s, setAnswer{}
}

// heldAtOnce is how many held names a replica reads at a time, whatever the number of pairs and of changes: each takes a connection to the
// database. heldReadShare is the part of the time of an asking, one in so many, that is kept for reading the names once the upstream was
// asked, so that a set without an answer leaves the names of the others decided.
const (
	heldAtOnce    = 8
	heldReadShare = 10
)

// Directories implements [virtual.NameServers].
func (n nameServers) Directories(format string) bool {
	return n.indexer(repository.Repository{Format: format}) != nil
}

// heldQuestion implements [virtual.HeldQuestion]: the names of one pair of a configuration change with the index sets they need, each set
// once, in the order of the names (Q-REPO-8360).
type heldQuestion struct {
	n     nameServers
	by    authz.AskedBy
	ns    formats.NameServer
	ix    formats.NameIndexer
	x     virtual.Exposure
	names []heldName
	sets  []askedSet
	// stored are the stored indexes the names go by.
	stored []string
}

// heldName is a held name: its question, the sets its path names, those of them the upstream may be asked for, and whether the member's
// delivery rules keep it away.
type heldName struct {
	q           formats.NameQuery
	sets        []formats.IndexSet
	left        []askedSet
	undelivered bool
}

// Held implements [virtual.NameServers] for a format whose indexes stand beside its packages. A read that fails, or that ctx ends, leaves
// its name without a set, and Ask reads it again. A set the replica holds in doubt is not one to ask, except a refused one that
// has no proof yet (setDoubt).
func (n nameServers) Held(ctx context.Context, c virtual.Caller, x virtual.Exposure, names []virtual.HeldName) virtual.HeldQuestion {
	h := &heldQuestion{n: n, by: c.AskedBy, ns: n.of(formats.ID(x.Remote.Format)), ix: n.indexer(x.Remote), x: x, names: make([]heldName, len(names))}
	q := n.query(x)
	for i, name := range names {
		h.names[i].q = q
		h.names[i].q.Name, h.names[i].q.Path = name.Name, name.Path
	}
	if n.upstream.remotes == nil {
		return h
	}
	h.each(ctx, func(hn *heldName, _ int) {
		if sets, err := h.ix.NameIndexes(ctx, n.h, hn.q); err == nil {
			hn.sets = sets
		}
	})
	seen := map[string]bool{"": true}
	for _, hn := range h.names {
		for _, set := range hn.sets {
			if !seen[set.Stored] {
				seen[set.Stored] = true
				h.stored = append(h.stored, set.Stored)
			}
		}
	}
	states, err := n.upstream.states(x.Remote).of(ctx, h.stored)
	if err != nil {
		return h // every name is read again, and nothing is asked for it
	}
	h.each(ctx, func(hn *heldName, _ int) {
		var left []askedSet
		for _, set := range hn.sets {
			if need, s, _ := n.upstream.need(x.Remote, set, states[set.Stored], nil, false); need == needAsking {
				left = append(left, s)
			}
		}
		if len(left) == 0 {
			return
		}
		if x.Remote.Delivery().Restricts() { // the reads of a member without delivery rules are spared
			delivered, err := n.upstream.delivers(ctx, x, hn.q.Name, left[0])
			if hn.undelivered = err == nil && !delivered; !delivered {
				return
			}
		}
		hn.left = left
	})
	asked := map[setKey]bool{}
	for _, hn := range h.names {
		for _, set := range hn.left {
			k := keyOfSet(x.Remote, set)
			if a, noted := n.upstream.noted(x.Remote, set); (!noted || !a.refusedAt.IsZero()) && !asked[k] {
				h.sets = append(h.sets, set)
			}
			asked[k] = true
		}
	}
	return h
}

// Sets implements [virtual.HeldQuestion].
func (h *heldQuestion) Sets() int { return len(h.sets) }

// Ask implements [virtual.HeldQuestion]. The sets are asked as a publish's are (nameIndexes.settle), and what the upstream answered is
// remembered for all names of the pair. Then each name is read once (look), for which a part of the time is kept; no set is asked for a
// second time, and a stored index past its period that was not renewed decides as it is. A name the reading does not reach is late or
// failed where a set of its own is, else unread.
func (h *heldQuestion) Ask(ctx context.Context, most int, end time.Time) []virtual.HeldAnswer {
	got := map[setKey]setAnswer{}
	// Asking until a time that has passed would hold every set without a request.
	if sets := h.sets[:min(most, len(h.sets))]; len(sets) > 0 && time.Now().Before(end) {
		// A failure that is no answer of the upstream, a replica that contacts none, leaves its sets open.
		if answers, _ := h.n.upstream.settle(ctx, h.by, h.x, sets, end.Add(-time.Until(end)/heldReadShare)); answers != nil {
			got = answers
		}
	}
	out := make([]virtual.HeldAnswer, len(h.names))
	for i, hn := range h.names { // what holds for a name the reading does not reach
		var why virtual.Why
		open := false
		for _, set := range hn.left {
			v, asked := got[keyOfSet(h.x.Remote, set)]
			if !asked {
				v, asked = h.n.upstream.noted(h.x.Remote, set)
			}
			if asked && v.outcome == virtual.Undetermined {
				why, open = max(why, v.why), true
			}
		}
		out[i] = virtual.HeldAnswer{Outcome: virtual.Undetermined, Why: why, Unread: !open}
	}
	reading, stop := context.WithDeadline(ctx, end)
	defer stop()
	// How the indexes stand now, for all names, before their rows are read. A read that fails is made again for a name.
	states := h.n.upstream.states(h.x.Remote)
	_, _ = states.of(reading, h.stored)
	h.each(reading, func(hn *heldName, i int) {
		if hn.undelivered {
			out[i] = virtual.HeldAnswer{Outcome: virtual.NotServed}
			return
		}
		r, err := h.n.look(reading, h.ns, h.ix, h.x, hn.q, got, states, true)
		if err != nil {
			if reading.Err() == nil {
				out[i] = virtual.HeldAnswer{Outcome: virtual.Undetermined}
			}
			return
		}
		if r.outcome == virtual.NotServed && hn.q.Path == "" && !hn.q.Offline {
			r.outcome = virtual.Undetermined // no file says which directory to compare the name with
		}
		out[i] = virtual.HeldAnswer{Outcome: r.outcome}
		for _, v := range r.open {
			out[i].Why = max(out[i].Why, v.why)
		}
	})
	return out
}

// each runs fn for every name, heldAtOnce at a time in the replica, and starts none after ctx ended. A panic, the format's code included, leaves the name
// as it was and never ends the replica (R-ARCH-028).
func (h *heldQuestion) each(ctx context.Context, fn func(hn *heldName, i int)) {
	turns := h.n.upstream.reading
	var wg sync.WaitGroup
	defer wg.Wait()
	for i := range h.names {
		select {
		case turns <- struct{}{}:
		case <-ctx.Done():
			return
		}
		wg.Add(1)
		panics.Go(h.n.upstream.log, "a held name of the shadowing check of a configuration change", func() {
			if ctx.Err() == nil {
				fn(&h.names[i], i)
			}
		}, func(error) {
			<-turns
			wg.Done()
		})
	}
}

// offline reports whether the remote may not contact its upstream now, as the remote engine decides it (R-REPO-030, R-REPO-031).
func (n nameServers) offline(r repository.Repository) bool {
	if s, ok := r.Remote(); ok && s.Availability.Mode == repository.AvailabilityOffline {
		return true
	}
	return n.globalOffline != nil && n.globalOffline()
}

// upstreamOf is the address of a remote's upstream (remote.url), "" for a repository without the section.
func upstreamOf(r repository.Repository) string {
	s, _ := r.Remote()
	return s.URL
}

// memberOf is the member of a repository's stored document that holds the settings of a format ("deb" for the Debian format).
func memberOf(config []byte, format string) json.RawMessage {
	var doc map[string]json.RawMessage
	if json.Unmarshal(config, &doc) != nil {
		return nil
	}
	return doc[format]
}
