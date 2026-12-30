package bastionmain

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The four rules of R-BAS-9350. forbidden_call and token_elsewhere are decided on the call; the other two need calls over a time, which
// each replica judges by itself. Every rule leaves out what a healthy Bastion does while something else is wrong: a rollout of the main
// installation, a database that does not answer, a Bastion that was cut off or started again.

const (
	// steadyFor is how long every replica of the main installation runs one release before a path, a POST or a check's value counts: two
	// releases of one interface version may read a format's table or a form of credential differently, and a Bastion follows the one its
	// last handshake reached.
	steadyFor = 5 * time.Minute
	// handshakeWithin is how often a replica of a Bastion makes its handshake; signNoHandshakeAfter how long a name works on without one.
	handshakeWithin      = time.Minute
	signNoHandshakeAfter = 3 * time.Minute
	// callerKnownFor is how long a name that made a handshake is not asked for again.
	callerKnownFor = 10 * time.Minute
	// callerIdle forgets a name that called no more; names without a handshake count together within it.
	callerIdle = time.Hour
	// maxAskedNames bounds the names of a registration one statement asks for.
	maxAskedNames = 64
	// offWithin is how long a Bastion may go on using what was switched off; signOffFor how long it then goes on before it is a sign,
	// since one that was cut off or restarted reads on until its next handshake; offGap how long a pause in it may be.
	offWithin  = 5 * time.Minute
	signOffFor = 3 * time.Minute
	offGap     = 2 * time.Minute
	// maxLookups bounds the Bastion tokens of ordinary routes that wait for their lookup.
	maxLookups = 64
)

// What of a forbidden call no Bastion sends ([SignSeen].What).
const (
	seenPath            = "path"
	seenMethod          = "method"
	seenCredential      = "credential"
	seenInterfaceRoute  = "interfaceRoute"
	seenInterfaceMethod = "interfaceMethod"
	seenCheckCredential = "checkCredential" //nolint:gosec // G101: what a sign saw, not a credential
)

// caseOf is a case of a rule about the recognized call.
func caseOf(rec Recognition, rule SignRule) Case {
	replica := rec.Replica
	if replica == "" {
		replica = unknownReplica
	}
	return Case{Bastion: rec.Bastion, BastionID: rec.BastionID, TokenID: rec.TokenID, Rule: rule, Replica: replica, Address: rec.From}
}

// seenMethodOf is a method as a sign names it: one of the nine standard ones or OTHER.
func seenMethodOf(m string) string {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodConnect,
		http.MethodOptions, http.MethodTrace:
		return m
	}
	return "OTHER"
}

// seenFamilyOf is the family of an escaped path as a sign names it.
func seenFamilyOf(escaped string) string {
	switch {
	case forwardable.BelowRegistryRoot(escaped):
		return "registry"
	case strings.HasPrefix(escaped, iface.LinkPrefix):
		return "link"
	case strings.HasPrefix(escaped, "/files/"):
		return "files"
	case interfacePath(routingSegments(escaped)):
		return "interface"
	case strings.HasPrefix(escaped, "/api/"):
		return "api"
	}
	return "other"
}

// refusedCall takes a recognized call the stage refused. sendable reports whether a Bastion sends it under any binding of its host.
func (w *Watch) refusedCall(rec Recognition, r *http.Request, reason RefusalReason, sendable func() bool) {
	if w == nil {
		return
	}
	c := caseOf(rec, SignForbiddenCall)
	c.Seen = SignSeen{Family: seenFamilyOf(r.URL.EscapedPath()), Method: seenMethodOf(r.Method)}
	switch {
	case reason == RefusedDisabled:
		w.SwitchedOff(rec, OffDisabled)
	case rec.Route && reason == RefusedPath: // a change of the routes raises the interface version
		c.Seen.What = seenInterfaceRoute
		w.Note(c)
	case rec.Route && reason == RefusedMethod:
		c.Seen.What = seenInterfaceMethod
		w.Note(c)
	case reason == RefusedCredential:
		c.Seen.What = seenCredential
		w.Note(c)
	case reason == RefusedMethod && r.Method != http.MethodPost: // every read route with a body is a POST (formattest)
		c.Seen.What = seenMethod
		w.Note(c)
	case (reason == RefusedPath || reason == RefusedMethod) && !sendable():
		c.Seen.What = string(reason)
		w.hold(c)
	}
}

// CheckCredential takes a check of a value that no Bastion of this release lets leave; one of another release can know its form.
func (w *Watch) CheckCredential(rec Recognition) {
	if w == nil || rec.BastionID == "" {
		return
	}
	c := caseOf(rec, SignForbiddenCall)
	c.Seen = SignSeen{What: seenCheckCredential, Family: "interface", Method: http.MethodPost}
	w.hold(c)
}

// waiting are the cases of a registration that count only while the main installation runs one release.
type waiting struct {
	c    Case
	n    int64
	last time.Time
}

// hold keeps a case until the writer knows the replicas; the first one wakes it.
func (w *Watch) hold(c Case) {
	c.At = w.o.Now()
	w.mu.Lock()
	h, ok := w.held[c.BastionID]
	if !ok {
		h = &waiting{c: c}
		w.held[c.BastionID] = h
	}
	h.n++
	h.last = c.At
	w.mu.Unlock()
	if !ok {
		w.wakeUp()
	}
}

// judgeHeld decides the held cases by the replicas, read at most once a minute and only while a case waits. A case counts when every
// live replica had run one release for steadyFor before it; a read that fails, or finds two releases, drops what waits.
func (w *Watch) judgeHeld(ctx context.Context) {
	now := w.o.Now()
	w.mu.Lock()
	n := len(w.held)
	w.mu.Unlock()
	if n == 0 || now.Sub(w.replicasAt) < signWriteEvery {
		return
	}
	w.replicasAt = now
	steady, ok := w.steady(ctx)
	now = w.o.Now()
	if !ok {
		w.unsteadyAt = now
	}
	w.mu.Lock()
	held := w.held
	w.held = map[string]*waiting{}
	w.mu.Unlock()
	for _, h := range held {
		if ok && h.c.At.Sub(w.unsteadyAt) > steadyFor && steady-now.Sub(h.c.At) > steadyFor {
			w.add(h.c, h.n, h.last)
		}
	}
}

// steady asks how long the main installation has run one release.
func (w *Watch) steady(ctx context.Context) (time.Duration, bool) {
	if w.o.Replicas == nil {
		return 0, false
	}
	rctx, cancel := context.WithTimeout(ctx, signWriteTimeout)
	defer cancel()
	replicas, err := w.o.Replicas(rctx)
	if err != nil {
		w.o.Log.Warn("the replicas could not be read; a Bastion's refused calls are not judged", "error", err)
		return 0, false
	}
	return OneReleaseFor(replicas)
}

// OneReleaseFor is how long every live replica has run the same release, measured from the start of the youngest; false while two
// releases run, and while a replica has not told its clock yet. No clocks are compared: a replica's start is placed by the distance
// between its own two times, and now is the newest heartbeat the database stamped.
func OneReleaseFor(replicas []cluster.ReplicaInfo) (time.Duration, bool) {
	var now, youngest time.Time
	var first *cluster.ReplicaInfo
	for i := range replicas {
		r := &replicas[i]
		if r.Lost {
			continue
		}
		if first == nil {
			first = r
		}
		if r.Runtime == nil || r.Version != first.Version || r.Revision != first.Revision {
			return 0, false
		}
		if r.HeartbeatAt.After(now) {
			now = r.HeartbeatAt
		}
		if started := r.HeartbeatAt.Add(-r.Runtime.SampledAt.Sub(r.StartedAt)); started.After(youngest) {
			youngest = started
		}
	}
	return now.Sub(youngest), first != nil
}

// callers is what the watch holds of one registration's calls: the names that made a handshake, those not known to have, and the uses
// of what is switched off. Each is bounded.
type callers struct {
	known   map[string]time.Time
	unknown map[string]*unknownCaller
	off     map[offUse]*usedOff
	// further are the calls under names that unknown has no room for, the last one's case, while they were not judged.
	further unknownCaller
}

// unknownCaller is a name that calls: missedAt is when the database first said that it made no handshake, zero before.
type unknownCaller struct {
	c           Case
	missedAt    time.Time
	last        time.Time
	calls       int64
	calledSince bool // it called since the database was asked last
}

// offUse is a switch that is off and the name that uses it, since the switching that it goes on after.
type offUse struct {
	replica string
	sw      OffSwitch
}

type usedOff struct {
	c           Case
	since       time.Time
	first, last time.Time
	calls       int64
	calledSince bool
}

func (w *Watch) callersOf(bastionID string) *callers {
	g, ok := w.callers[bastionID]
	if !ok {
		g = &callers{known: map[string]time.Time{}, unknown: map[string]*unknownCaller{}, off: map[offUse]*usedOff{}}
		w.callers[bastionID] = g
	}
	return g
}

// Handshake takes the handshake of a replica: its name is known.
func (w *Watch) Handshake(rec Recognition) {
	if w == nil {
		return
	}
	name := caseOf(rec, SignNoHandshake).Replica
	w.mu.Lock()
	defer w.mu.Unlock()
	w.callersOf(rec.BastionID).knows(name, w.o.Now())
}

func (g *callers) knows(name string, now time.Time) {
	if len(g.known) >= maxReplicasPerBastion {
		clear(g.known)
	}
	g.known[name] = now
	delete(g.unknown, name)
}

// Called takes any other call of a Bastion of this interface version.
func (w *Watch) Called(rec Recognition) {
	if w == nil || w.o.Known == nil {
		return
	}
	c := caseOf(rec, SignNoHandshake)
	now := w.o.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	g := w.callersOf(rec.BastionID)
	if at, ok := g.known[c.Replica]; ok && now.Sub(at) < callerKnownFor {
		return
	}
	u, ok := g.unknown[c.Replica]
	if !ok {
		if len(g.unknown) > maxReplicasPerBastion {
			u = &g.further // enough for the sign of many names; a further one is not kept, and its calls are cases of that sign
		} else {
			u = &unknownCaller{}
			g.unknown[c.Replica] = u
		}
	}
	c.At = now
	u.c, u.last, u.calledSince = c, now, true
	u.calls++
}

// SwitchedOff takes a call that uses what sw names: it is looked at only once it was off for offWithin.
func (w *Watch) SwitchedOff(rec Recognition, sw OffSwitch) {
	if w == nil || w.o.Known == nil || w.o.OffSince == nil {
		return
	}
	since, off := w.o.OffSince(rec.BastionID, sw)
	now := w.o.Now()
	if !off || now.Sub(since) <= offWithin {
		return
	}
	c := caseOf(rec, SignSwitchedOff)
	c.At = now
	key := offUse{c.Replica, sw}
	w.mu.Lock()
	defer w.mu.Unlock()
	g := w.callersOf(rec.BastionID)
	u, ok := g.off[key]
	if !ok && len(g.off) >= maxReplicasPerBastion {
		return
	}
	if !ok || now.Sub(u.last) > offGap { // offWithin is longer, so a switch that went off again starts anew too
		u = &usedOff{since: since, first: now}
		g.off[key] = u
	}
	u.c, u.last, u.calledSince = c, now, true
	u.calls++
}

// judgeCallers decides the two rules that need a time, for each registration that called since the last look. The statement says which
// names made a handshake; it is asked for the uses of a switch too, because a Bastion learns a switch from a main installation whose
// database answers. A statement that fails judges nothing and starts both clocks anew.
func (w *Watch) judgeCallers(ctx context.Context) {
	w.mu.Lock()
	ids := slices.Sorted(maps.Keys(w.callers))
	w.mu.Unlock()
	for _, id := range ids {
		names, ok := w.askedNames(id)
		if !ok {
			continue
		}
		kctx, cancel := context.WithTimeout(ctx, signWriteTimeout)
		known, err := w.o.Known(kctx, id, names)
		cancel()
		if err != nil {
			w.o.Log.Warn("the replicas of a Bastion could not be read; its calls are not judged", "bastion_id", id, "error", err)
			w.restart(id)
			continue
		}
		w.judge(id, names, known)
	}
}

// askedNames returns the names of the registration that called since the last look and made no known handshake, at most maxAskedNames,
// those not looked at for the longest first; false when nothing is to be judged. It forgets what has been idle.
func (w *Watch) askedNames(id string) ([]string, bool) {
	now := w.o.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	g := w.callers[id]
	maps.DeleteFunc(g.known, func(_ string, at time.Time) bool { return now.Sub(at) >= callerKnownFor })
	maps.DeleteFunc(g.unknown, func(_ string, u *unknownCaller) bool { return now.Sub(u.last) >= callerIdle })
	maps.DeleteFunc(g.off, func(_ offUse, u *usedOff) bool { return now.Sub(u.last) > offGap })
	if len(g.known)+len(g.unknown)+len(g.off) == 0 {
		delete(w.callers, id)
		return nil, false
	}
	names := []string{}
	for name, u := range g.unknown {
		if u.calledSince {
			names = append(names, name)
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(g.unknown[a].missedAt.Compare(g.unknown[b].missedAt), cmp.Compare(a, b))
	})
	names = names[:min(len(names), maxAskedNames)]
	used := g.further.calls > 0
	for _, u := range g.off {
		used = used || u.calledSince
	}
	return names, used || len(names) > 0
}

// restart starts the clocks of a registration anew: every name without a handshake is asked for again, also one that called once.
func (w *Watch) restart(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if g, ok := w.callers[id]; ok {
		for _, u := range g.unknown {
			u.missedAt, u.calledSince = time.Time{}, true
		}
		clear(g.off)
	}
}

// judge applies the answer of the statement to the registration's calls.
func (w *Watch) judge(id string, asked, known []string) {
	now := w.o.Now()
	var out []*tally
	w.mu.Lock()
	g := w.callers[id]
	for _, name := range known {
		g.knows(name, now)
	}
	first := map[string]bool{}
	for _, name := range asked {
		if u, ok := g.unknown[name]; ok && u.missedAt.IsZero() {
			u.missedAt, first[name] = now, true
		}
	}
	recent := int64(0)
	for _, u := range g.unknown {
		if !u.missedAt.IsZero() && now.Sub(u.missedAt) < callerIdle {
			recent++
		}
	}
	for _, name := range asked {
		u, ok := g.unknown[name]
		if !ok {
			continue // it is known now
		}
		u.calledSince = false
		switch {
		case recent > maxReplicasPerBastion: // together they are the case, whether or not one calls again
			u.c.Seen = SignSeen{Names: recent}
		case first[name]:
			u.calls = 0
			continue
		case u.last.Sub(u.missedAt) >= signNoHandshakeAfter:
			u.c.Seen = SignSeen{Calls: u.calls}
		default:
			continue
		}
		u.c.Expected = SignExpected{HandshakeWithinSeconds: int(handshakeWithin.Seconds())}
		out = append(out, &tally{c: u.c, n: max(u.calls, 1), last: u.last}) // 0 after a sign that was not written
		u.calls = 0
	}
	switch u := &g.further; {
	case recent > maxReplicasPerBastion && u.calls > 0:
		u.c.Seen, u.c.Expected = SignSeen{Names: recent}, SignExpected{HandshakeWithinSeconds: int(handshakeWithin.Seconds())}
		out = append(out, &tally{c: u.c, n: u.calls, last: u.last})
		g.further = unknownCaller{}
	case len(g.unknown) <= maxReplicasPerBastion: // there is room again: the next call under such a name is asked for as any other
		g.further = unknownCaller{}
	}
	for key, u := range g.off {
		if !u.calledSince {
			continue
		}
		u.calledSince = false
		since, off := w.o.OffSince(id, key.sw)
		if !off || !since.Equal(u.since) {
			delete(g.off, key)
			continue
		}
		if u.last.Sub(u.first) < signOffFor {
			continue
		}
		at := since.UTC()
		u.c.Seen = SignSeen{Switch: string(key.sw), Calls: u.calls}
		u.c.Expected = SignExpected{Since: &at, WithinSeconds: int(offWithin.Seconds())}
		out = append(out, &tally{c: u.c, n: u.calls, last: u.last})
		u.calls = 0
	}
	w.mu.Unlock()
	for _, t := range out {
		w.add(t.c, t.n, t.last)
	}
}

// Presented is a well-formed Bastion token that was presented as the credential of an ordinary request.
type Presented struct {
	Token string
	// Request is what the lookup needs of the request, as the recognition gives it.
	Request AuthRequest
	// Route is the pattern of the route and Method the request's.
	Route, Method string
}

// TokenElsewhere takes a presented Bastion token for the lookup that names its registration. The lookup runs after the request was
// answered as every unknown token is, and its number is bounded: it never makes a request wait.
func (w *Watch) TokenElsewhere(p Presented) {
	if w == nil || w.o.Tokens == nil {
		return
	}
	select {
	case w.presented <- p:
	default:
	}
}

// lookUp names the registration of a presented token. A token that is none, and an address that is throttled, is no case: the lookup
// counts it on a budget of its own (ElsewhereScope).
func (w *Watch) lookUp(ctx context.Context, p Presented) {
	lctx, cancel := context.WithTimeout(ctx, signWriteTimeout)
	defer cancel()
	tok, err := w.o.Tokens.Identify(lctx, p.Token, p.Request)
	if err != nil {
		return
	}
	addr, _ := netip.ParseAddr(p.Request.ClientAddr)
	w.Note(Case{
		Bastion: tok.Name, BastionID: tok.BastionID, TokenID: tok.TokenID, Rule: SignTokenElsewhere, Address: addr,
		Seen: SignSeen{Route: p.Route, Method: seenMethodOf(p.Method)},
	})
}

// ReplicasKnown is the statement of [WatchOptions].Known over db.
func ReplicasKnown(db Reader) func(ctx context.Context, bastionID string, names []string) ([]string, error) {
	return func(ctx context.Context, bastionID string, names []string) (known []string, err error) {
		err = db.Read(ctx, func(tx q.DBTX) error {
			known, err = q.New(tx).BastionContactKnown(ctx, q.BastionContactKnownParams{BastionID: bastionID, Names: names})
			return err
		})
		return known, err
	}
}
