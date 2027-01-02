package bastionmain

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
	"github.com/guided-traffic/quader/internal/cluster"
)

const partnersID = "0192f1c4-0000-7000-8000-0000000000b1" // fakeTokens' registration

// signRig is a watch over a clock, a store and an installation that a test sets, behind the recognition stage.
type signRig struct {
	t     *testing.T
	clock *testClock
	book  *signBook
	w     *Watch
	// replicas are the main installation's, known the names with a handshake, off the switches that are off; each error fails its read.
	replicas           []cluster.ReplicaInfo
	known              map[string]bool
	off                map[OffSwitch]time.Time
	replicaErr, askErr error
}

func newSignRig(t *testing.T) *signRig {
	r := &signRig{t: t, clock: newTestClock(), book: &signBook{}, known: map[string]bool{}, off: map[OffSwitch]time.Time{}}
	r.replicas = []cluster.ReplicaInfo{r.replica("1.0.0", time.Hour, 0), r.replica("1.0.0", 6*time.Minute, 0)}
	r.w = NewWatch(WatchOptions{
		Signs: r.book, Now: r.clock.now,
		Replicas: func(context.Context) ([]cluster.ReplicaInfo, error) { return r.replicas, r.replicaErr },
		Known: func(_ context.Context, _ string, names []string) (known []string, err error) {
			if len(names) > maxAskedNames {
				t.Errorf("asked for %d names at once", len(names))
			}
			for _, n := range names {
				if r.known[n] {
					known = append(known, n)
				}
			}
			return known, r.askErr
		},
		OffSince: func(_ string, sw OffSwitch) (time.Time, bool) { at, ok := r.off[sw]; return at, ok },
	})
	return r
}

// replica is one of the main installation's that started age ago and whose own clock is skewed.
func (r *signRig) replica(release string, age, skew time.Duration) cluster.ReplicaInfo {
	now := r.clock.now()
	return cluster.ReplicaInfo{
		Version: release, Revision: "r-" + release, StartedAt: now.Add(skew - age), HeartbeatAt: now,
		Runtime: &cluster.ReplicaRuntime{SampledAt: now.Add(skew)},
	}
}

// send serves a request of the replica name through the stage.
func (r *signRig) send(o RecognizeOptions, req *http.Request, name string) {
	r.t.Helper()
	o.Tokens, o.Watch = &fakeTokens{}, r.w
	req.Header.Set(iface.HeaderReplica, name)
	run(r.t, o, req)
}

// tick is one turn of the writer.
func (r *signRig) tick() {
	ctx := context.Background()
	r.w.judgeCallers(ctx)
	r.w.judgeHeld(ctx)
	r.w.write(ctx, false)
}

// signs are the cases written of a rule.
func (r *signRig) signs(rule SignRule) (out []Cases) {
	for _, c := range r.book.raised {
		if c.Rule == rule {
			out = append(out, c)
		}
	}
	return out
}

// TestR_BAS_9350_AForbiddenCallIsASign: a refusal that no release answers otherwise is a sign at once; a path or a POST only while the
// main installation has run one release for five minutes, and not where some binding of the host allows it. What a healthy installation
// is refused for is none.
func TestR_BAS_9350_AForbiddenCallIsASign(t *testing.T) {
	const npm = "/api/npm/web/npm-all/lodash"
	cookie := http.Header{"Cookie": {forwardable.SessionCookie + "=x"}}
	fw := func(method, path string) func() *http.Request {
		return func() *http.Request { return aForward(method, path, nil) }
	}
	otherVersion := func() *http.Request {
		q := aForward(http.MethodGet, "/api/v1/projects", nil)
		q.Header.Set(iface.HeaderInterface, "1")
		return q
	}
	notServed := RecognizeOptions{Serves: func(string) bool { return false }}
	disabled := RecognizeOptions{Disabled: disabledSource(map[string]iface.DisableMode{partnersID: iface.DisableSoft})}
	bound := RecognizeOptions{Binding: bindingOf(forwardable.Bind("web/images", "oci", maintest.Formats()))}

	steady := func(*signRig) {}
	twoReleases := func(r *signRig) { r.replicas = append(r.replicas, r.replica("1.1.0", time.Hour, 0)) }
	young := func(skew time.Duration) func(*signRig) {
		return func(r *signRig) { r.replicas[1] = r.replica("1.0.0", 4*time.Minute, skew) }
	}
	for name, c := range map[string]struct {
		o    RecognizeOptions
		r    func() *http.Request
		at   func(*signRig)
		want string // what the sign saw, "" for none
	}{
		"a path of the interface that is no route":   {RecognizeOptions{}, func() *http.Request { return interfaceCall(http.MethodGet, "/api/v1/bastion/unknown") }, twoReleases, "interfaceRoute interface GET"},
		"another method of an interface route":       {RecognizeOptions{}, func() *http.Request { return interfaceCall(http.MethodDelete, iface.PathHandshake) }, twoReleases, "interfaceMethod interface DELETE"},
		"a write":                                    {RecognizeOptions{}, fw(http.MethodPut, npm), twoReleases, "method api PUT"},
		"a method of nobody":                         {RecognizeOptions{}, fw("BREW", npm), twoReleases, "method api OTHER"},
		"a session cookie":                           {RecognizeOptions{}, func() *http.Request { return aForward(http.MethodGet, npm, cookie) }, twoReleases, "credential api GET"},
		"a write, not served":                        {notServed, fw(http.MethodPut, npm), twoReleases, "method api PUT"},
		"a path":                                     {RecognizeOptions{}, fw(http.MethodGet, "/api/v1/projects"), steady, "path api GET"},
		"a path outside the families":                {RecognizeOptions{}, fw(http.MethodGet, "/metrics"), steady, "path other GET"},
		"a path of the registry under no binding":    {RecognizeOptions{}, fw(http.MethodGet, "/v2/a/../b"), steady, "path registry GET"},
		"a well-known path of no format":             {RecognizeOptions{}, fw(http.MethodGet, "/.well-known/other"), steady, "path other GET"},
		"a POST":                                     {RecognizeOptions{}, fw(http.MethodPost, npm), steady, "method api POST"},
		"a path beside a lost replica":               {RecognizeOptions{}, fw(http.MethodGet, "/metrics"), func(r *signRig) { twoReleases(r); r.replicas[2].Lost = true }, "path other GET"},
		"a path, a replica's clock an hour ahead":    {RecognizeOptions{}, fw(http.MethodGet, "/metrics"), func(r *signRig) { r.replicas[1] = r.replica("1.0.0", 6*time.Minute, time.Hour) }, "path other GET"},
		"a path while two releases run":              {RecognizeOptions{}, fw(http.MethodGet, "/metrics"), twoReleases, ""},
		"a POST while two releases run":              {RecognizeOptions{}, fw(http.MethodPost, npm), twoReleases, ""},
		"a path at a release four minutes old":       {RecognizeOptions{}, fw(http.MethodGet, "/metrics"), young(0), ""},
		"the same, its clock an hour behind":         {RecognizeOptions{}, fw(http.MethodGet, "/metrics"), young(-time.Hour), ""},
		"a path while a replica has not reported":    {RecognizeOptions{}, fw(http.MethodGet, "/metrics"), func(r *signRig) { r.replicas[0].Runtime = nil }, ""},
		"a path while the replicas cannot be read":   {RecognizeOptions{}, fw(http.MethodGet, "/metrics"), func(r *signRig) { r.replicaErr = errors.New("no database") }, ""},
		"a registry path another binding allows":     {RecognizeOptions{}, fw(http.MethodGet, "/v2/app/manifests/1"), steady, ""},
		"a registry path that is no name when bound": {bound, fw(http.MethodPost, "/v2/_token/x"), steady, "method registry POST"},
		"a well-known path another binding allows":   {RecognizeOptions{}, fw(http.MethodGet, "/.well-known/terraform.json"), steady, ""},
		"a family this replica does not serve":       {notServed, fw(http.MethodGet, npm), steady, ""},
		"a call of another interface version":        {RecognizeOptions{}, otherVersion, steady, ""},
		"a forward of a disabled registration":       {disabled, fw(http.MethodGet, npm), steady, ""},
		"a served forward":                           {RecognizeOptions{}, fw(http.MethodGet, npm), steady, ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := newSignRig(t)
			c.at(r)
			r.send(c.o, c.r(), "edge-0")
			r.tick()
			got := ""
			for _, s := range r.signs(SignForbiddenCall) {
				got = fmt.Sprintf("%s %s %s", s.Seen.What, s.Seen.Family, s.Seen.Method)
				if s.Bastion != "partners" || s.BastionID != partnersID || s.Replica != "edge-0" || s.Count != 1 {
					t.Errorf("the case %+v", s)
				}
			}
			if got != c.want || len(r.book.raised) > 1 {
				t.Errorf("saw %q, want %q; written %d", got, c.want, len(r.book.raised))
			}
		})
	}
}

// TestR_BAS_9350_ACheckOfAValueNoBastionSendsCountsAtOneRelease: a release can add a form of credential that a Bastion checks, so the check
// of a value no Bastion sends is a sign only while the main installation has run one release for five minutes.
func TestR_BAS_9350_ACheckOfAValueNoBastionSendsCountsAtOneRelease(t *testing.T) {
	rec := Recognition{Bastion: "partners", BastionID: partnersID, Replica: "edge-0", Route: true}
	for name, c := range map[string]struct {
		at   func(*signRig)
		want int
	}{
		"one release":                {func(*signRig) {}, 1},
		"two releases":               {func(r *signRig) { r.replicas = append(r.replicas, r.replica("1.1.0", time.Hour, 0)) }, 0},
		"a release four minutes old": {func(r *signRig) { r.replicas[1] = r.replica("1.0.0", 4*time.Minute, 0) }, 0},
	} {
		t.Run(name, func(t *testing.T) {
			r := newSignRig(t)
			c.at(r)
			r.w.CheckCredential(rec)
			r.tick()
			got := r.signs(SignForbiddenCall)
			if len(got) != c.want {
				t.Fatalf("written %+v, want %d", got, c.want)
			}
			if c.want > 0 && got[0].Seen != (SignSeen{What: seenCheckCredential, Family: "interface", Method: http.MethodPost}) {
				t.Errorf("saw %+v", got[0].Seen)
			}
		})
	}
	(*Watch)(nil).CheckCredential(rec)
}

// TestR_BAS_9350_ARolloutLeavesNoSignBehind: a path refused in a rollout is dropped with the look at the replicas, and what is refused in
// the five minutes after the last look at two releases is no sign either, however old the replicas left are.
func TestR_BAS_9350_ARolloutLeavesNoSignBehind(t *testing.T) {
	r := newSignRig(t)
	steady := r.replicas
	r.replicas = append(slices.Clone(steady), r.replica("0.9.0", time.Hour, 0))
	call := func(after time.Duration) {
		r.clock.add(after)
		for i := range r.replicas {
			r.replicas[i].HeartbeatAt = r.replicas[i].HeartbeatAt.Add(after)
			r.replicas[i].Runtime = &cluster.ReplicaRuntime{SampledAt: r.replicas[i].Runtime.SampledAt.Add(after)}
		}
		r.send(RecognizeOptions{}, aForward(http.MethodGet, "/metrics", nil), "edge-0")
		r.tick()
	}
	call(0)
	r.replicas = r.replicas[:2]
	call(30 * time.Second) // waits for the next look
	call(31 * time.Second)
	call(3 * time.Minute)
	if got := r.signs(SignForbiddenCall); len(got) != 0 {
		t.Fatalf("a rollout raised %+v", got)
	}
	call(2 * time.Minute)
	if got := r.signs(SignForbiddenCall); len(got) != 1 {
		t.Fatalf("five minutes after the rollout: %+v", got)
	}
}

// TestR_BAS_9350_ANameWithoutAHandshake: a name that works on for three minutes after it was first missed, or more than 256 names within an
// hour, is a sign. A handshake in between, a statement or a write that fails, and a name that called no more are none.
func TestR_BAS_9350_ANameWithoutAHandshake(t *testing.T) {
	feed := func(r *signRig, name string) {
		r.send(RecognizeOptions{}, interfaceCall(http.MethodGet, iface.PathFeed), name)
	}
	// work calls every ten seconds for d, with a turn of the writer after each.
	work := func(r *signRig, name string, d time.Duration) {
		for range int(d / watchFlush) {
			feed(r, name)
			r.clock.add(watchFlush)
			r.tick()
		}
	}
	for name, c := range map[string]struct {
		do   func(*signRig)
		want string
	}{
		"a name that works on":  {func(r *signRig) { work(r, "x", 4*time.Minute) }, "x"},
		"a call without a name": {func(r *signRig) { work(r, "", 4*time.Minute) }, unknownReplica},
		"a refused forward counts as a call": {func(r *signRig) {
			feed(r, "x")
			r.tick()
			r.clock.add(4 * time.Minute)
			r.send(RecognizeOptions{}, aForward(http.MethodGet, "/api/v1/x", nil), "x")
			r.tick()
		}, "x"},
		"a replica that made its handshake": {func(r *signRig) { r.known["x"] = true; work(r, "x", 30*time.Minute) }, ""},
		"a handshake two minutes late":      {func(r *signRig) { work(r, "x", 2*time.Minute); r.known["x"] = true; work(r, "x", 10*time.Minute) }, ""},
		"a handshake at this replica": {func(r *signRig) {
			work(r, "x", 2*time.Minute)
			r.send(RecognizeOptions{}, interfaceCall(http.MethodGet, iface.PathHandshake), "x")
			work(r, "x", 5*time.Minute)
		}, ""},
		"another method of the handshake": {func(r *signRig) {
			work(r, "x", 2*time.Minute)
			r.send(RecognizeOptions{}, interfaceCall(http.MethodPost, iface.PathHandshake), "x")
			work(r, "x", 2*time.Minute)
		}, "x"},
		"a name that called no more": {func(r *signRig) { work(r, "x", time.Minute); r.clock.add(time.Hour); r.tick() }, ""},
		"the names cannot be read":   {func(r *signRig) { r.askErr = errors.New("no database"); work(r, "x", 10*time.Minute) }, ""},
		"they could not for a moment": {func(r *signRig) {
			work(r, "x", 2*time.Minute)
			r.askErr = errors.New("no database")
			work(r, "x", watchFlush)
			r.askErr = nil
			work(r, "x", 2*time.Minute)
		}, ""},
		"two hundred replicas in an hour":               {func(r *signRig) { manyNames(r, feed, maxReplicasPerBastion) }, ""},
		"more names than replicas can be":               {func(r *signRig) { manyNames(r, feed, maxReplicasPerBastion+1) }, "257 names"},
		"more of them, each calling once":               {func(r *signRig) { onceEach(r, feed, maxReplicasPerBastion+1) }, "257 names"},
		"as many as replicas can be, each calling once": {func(r *signRig) { onceEach(r, feed, maxReplicasPerBastion) }, ""},
		"more of them, each calling once, the names unreadable for a moment": {func(r *signRig) {
			for i := range maxReplicasPerBastion + 1 {
				feed(r, fmt.Sprint("n", i))
			}
			r.tick()
			r.askErr = errors.New("no database")
			r.tick()
			r.askErr = nil
			turns(r, maxReplicasPerBastion+1)
		}, "257 names"},
		"as many names that made a handshake": {func(r *signRig) {
			for i := range 300 {
				r.known[fmt.Sprint("n", i)] = true
			}
			manyNames(r, feed, 300)
			onceEach(r, feed, 300)
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := newSignRig(t)
			c.do(r)
			got := r.signs(SignNoHandshake)
			if (len(got) > 0) != (c.want != "") {
				t.Fatalf("written %+v, want %q", got, c.want)
			}
			if c.want == "" {
				return
			}
			saw := got[0].Replica
			if got[0].Seen.Names > 0 {
				saw = fmt.Sprint(got[0].Seen.Names, " names")
			}
			if saw != c.want || got[0].Expected.HandshakeWithinSeconds != 60 || got[0].Seen.Names == 0 && got[0].Seen.Calls == 0 {
				t.Errorf("written %+v, want %q", got[0], c.want)
			}
		})
	}

	// Once more names called than are kept, the calls under a further one are cases of the same sign, and those of a further name that made
	// its handshake while the names were not judged yet are none.
	cases := func(r *signRig) (n int64) {
		for _, s := range r.signs(SignNoHandshake) {
			n += s.Count
		}
		return n
	}
	r := newSignRig(t)
	onceEach(r, feed, maxReplicasPerBastion+1)
	before := cases(r)
	work(r, "later", 4*time.Minute)
	r.clock.add(time.Minute) // a sign is written again after a minute at the earliest
	r.tick()
	if got := cases(r) - before; before == 0 || got != int64(4*time.Minute/watchFlush) {
		t.Errorf("%d cases of the names, then %d of a further name's %d calls", before, got, 4*time.Minute/watchFlush)
	}
	r = newSignRig(t)
	for i := range maxReplicasPerBastion + 1 {
		r.known[fmt.Sprint("n", i)] = true
		feed(r, fmt.Sprint("n", i))
	}
	r.known["later"] = true
	feed(r, "later")
	turns(r, maxReplicasPerBastion+1)
	onceEach(r, feed, maxReplicasPerBastion)
	if got := r.signs(SignNoHandshake); len(got) != 0 {
		t.Errorf("a further name of a Bastion whose replicas made their handshakes: %+v", got)
	}

	// A database that answers but takes no write takes no contact either: a sign that was not written waits for its time anew.
	r = newSignRig(t)
	r.book.err = errors.New("read-only")
	work(r, "x", 10*time.Minute)
	r.book.err = nil
	work(r, "x", 2*time.Minute)
	if got := r.signs(SignNoHandshake); len(got) != 0 {
		t.Errorf("after a database that took no write: %+v", got)
	}

	// Many names that called once each are written once it takes writes again.
	r = newSignRig(t)
	r.book.err = errors.New("read-only")
	onceEach(r, feed, maxReplicasPerBastion+1)
	r.book.err = nil
	turns(r, maxReplicasPerBastion+1)
	if got := r.signs(SignNoHandshake); len(got) == 0 || got[0].Seen.Names != maxReplicasPerBastion+1 {
		t.Errorf("many names after a database that took no write: %+v", got)
	}
}

// manyNames lets n names call twice, ten a second, each time with turns of the writer until every name was looked at.
func manyNames(r *signRig, call func(*signRig, string), n int) {
	for range 2 {
		for i := range n {
			call(r, fmt.Sprint("n", i))
		}
		turns(r, n)
	}
}

// onceEach lets n names call once.
func onceEach(r *signRig, call func(*signRig, string), n int) {
	for i := range n {
		call(r, fmt.Sprint("n", i))
	}
	turns(r, n)
}

// turns are the turns of the writer in which n names are looked at.
func turns(r *signRig, n int) {
	for range n/maxAskedNames + 2 {
		r.clock.add(watchFlush)
		r.tick()
	}
}

// TestR_BAS_9350_UseOfWhatIsSwitchedOff: a name that goes on for three minutes to use what was switched off more than five minutes ago is a
// sign. The first calls of a Bastion that was cut off or restarted are none, and neither is a switch that went on again or a database
// that does not answer.
func TestR_BAS_9350_UseOfWhatIsSwitchedOff(t *testing.T) {
	offer := func(r *signRig) {
		q := aForward(http.MethodGet, "/api/npm/web/npm-all/lodash", nil)
		iface.HandoverOffer{MaxSize: 1 << 20}.Set(q.Header)
		r.send(RecognizeOptions{}, q, "x")
	}
	disabled := func(r *signRig) {
		r.send(RecognizeOptions{Disabled: disabledSource(map[string]iface.DisableMode{partnersID: iface.DisableSoft})},
			aForward(http.MethodGet, "/api/npm/web/npm-all/lodash", nil), "x")
	}
	use := func(r *signRig, call func(*signRig), d time.Duration) {
		for range int(d/watchFlush) + 1 {
			call(r)
			r.tick()
			r.clock.add(watchFlush)
		}
	}
	for name, c := range map[string]struct {
		do   func(*signRig)
		want OffSwitch
	}{
		"direct reads": {func(r *signRig) {
			r.off[OffHandover] = r.clock.now()
			r.clock.add(6 * time.Minute)
			use(r, offer, 3*time.Minute)
		}, OffHandover},
		"a disabled registration": {func(r *signRig) {
			r.off[OffDisabled] = r.clock.now()
			r.clock.add(6 * time.Minute)
			use(r, disabled, 3*time.Minute)
		}, OffDisabled},
		"the first four minutes":   {func(r *signRig) { r.off[OffHandover] = r.clock.now(); use(r, offer, 4*time.Minute) }, ""},
		"direct reads that are on": {func(r *signRig) { use(r, offer, 10*time.Minute) }, ""},
		"a Bastion that comes back": {func(r *signRig) {
			r.off[OffHandover] = r.clock.now()
			r.clock.add(time.Hour)
			use(r, offer, time.Minute)
		}, ""},
		"one that comes back twice": {func(r *signRig) {
			r.off[OffHandover] = r.clock.now()
			r.clock.add(time.Hour)
			use(r, offer, time.Minute)
			r.clock.add(3 * time.Minute)
			use(r, offer, time.Minute)
		}, ""},
		"switched on and off again meanwhile": {func(r *signRig) {
			r.off[OffHandover] = r.clock.now()
			r.clock.add(6 * time.Minute)
			use(r, offer, 2*time.Minute)
			r.off[OffHandover] = r.clock.now()
			use(r, offer, 5*time.Minute)
		}, ""},
		"a database that does not answer": {func(r *signRig) {
			r.askErr = errors.New("no database")
			r.off[OffHandover] = r.clock.now()
			r.clock.add(6 * time.Minute)
			use(r, offer, 10*time.Minute)
			r.askErr = nil
			use(r, offer, 2*time.Minute)
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := newSignRig(t)
			r.known["x"] = true
			c.do(r)
			got := r.signs(SignSwitchedOff)
			if (len(got) > 0) != (c.want != "") {
				t.Fatalf("written %+v, want %q", got, c.want)
			}
			if len(got) > 0 && (got[0].Seen.Switch != string(c.want) || got[0].Seen.Calls == 0 || got[0].Expected.WithinSeconds != 300 ||
				got[0].Expected.Since == nil || got[0].Replica != "x") {
				t.Errorf("written %+v", got[0])
			}
			if n := len(r.book.raised); n != len(got) {
				t.Errorf("%d signs of other rules", n-len(got))
			}
		})
	}
}

// TestR_BAS_9350_TheSnapshotKnowsSinceWhenASwitchIsOff: what the first load finds off is off since then, a switch keeps its time over the
// loads and gets a new one when it goes off again, and a registration whose configuration cannot be told names none.
func TestR_BAS_9350_TheSnapshotKnowsSinceWhenASwitchIsOff(t *testing.T) {
	clock := newTestClock()
	s := newRegistrationSnapshot(nil, nil, nil)
	s.now = clock.now
	row := func(sw iface.Switches, mode iface.DisableMode) SnapshotRow {
		return SnapshotRow{ID: "a", Handover: sw.Handover, Disabled: mode, Configuration: iface.Configuration{Switches: sw}}
	}
	want := func(step string, sw OffSwitch, at time.Time) {
		t.Helper()
		if got, off := s.OffSince("a", sw); off != !at.IsZero() || !got.Equal(at) {
			t.Errorf("%s: %s is off since %v (%v), want %v", step, sw, got, off, at)
		}
	}
	first := clock.now()
	s.set([]SnapshotRow{row(iface.Switches{GUI: true}, "")})
	want("the first load", OffDocs, first)
	want("the first load", OffHandover, first)
	want("the first load", OffGUI, time.Time{})
	want("the first load", OffDisabled, time.Time{})
	clock.add(time.Minute)
	second := clock.now()
	s.set([]SnapshotRow{row(iface.Switches{Handover: true}, iface.DisableSoft)})
	want("the second load", OffDocs, first)
	want("the second load", OffHandover, time.Time{})
	want("the second load", OffGUI, second)
	want("the second load", OffDisabled, second)
	clock.add(time.Minute)
	s.set([]SnapshotRow{row(iface.Switches{}, iface.DisableHard)})
	want("the third load", OffHandover, clock.now())
	want("the third load", OffDisabled, second)
	broken := row(iface.Switches{}, iface.DisableHard)
	broken.ConfigurationErr = errors.New("a value it cannot read")
	s.set([]SnapshotRow{broken})
	want("a configuration that cannot be told", OffDisabled, time.Time{})
	if _, off := (*RegistrationSnapshot)(nil).OffSince("a", OffGUI); off {
		t.Error("a nil snapshot names a switch")
	}
}

// TestR_BAS_9350_TheSnapshotKnowsWhenARegistrationChanged: also of one whose configuration cannot be built, which has no limits; not of one
// that is disabled or that it does not hold.
func TestR_BAS_9350_TheSnapshotKnowsWhenARegistrationChanged(t *testing.T) {
	s, at := newRegistrationSnapshot(nil, nil, nil), newTestClock().now()
	s.set([]SnapshotRow{
		{ID: "healthy", RevisionAt: at},
		{ID: "broken", RevisionAt: at, ConfigurationErr: errors.New("a value it cannot read")},
		{ID: "disabled", RevisionAt: at, Disabled: iface.DisableSoft},
	})
	for id, want := range map[string]struct{ changed, limits bool }{"healthy": {true, true}, "broken": {true, false}, "disabled": {}, "gone": {}} {
		got, ok := s.Changed(id)
		if _, _, limits := s.Limits(id); ok != want.changed || ok && !got.Equal(at) || limits != want.limits {
			t.Errorf("%s: changed %s (%v), limits %v", id, got, ok, limits)
		}
	}
	if _, ok := (*RegistrationSnapshot)(nil).Changed("healthy"); ok {
		t.Error("a nil snapshot knows a registration")
	}
}

// identifies answers a lookup by the token.
type identifies func(raw string) (BastionToken, error)

func (f identifies) Identify(_ context.Context, raw string, _ AuthRequest) (BastionToken, error) {
	return f(raw)
}

// TestR_BAS_9350_AnOrdinaryUseOfTheTokenIsLookedUpAside: a presented token that names a registration is a sign with the route and the
// address, any other is none, and what waits for its lookup is bounded and never blocks.
func TestR_BAS_9350_AnOrdinaryUseOfTheTokenIsLookedUpAside(t *testing.T) {
	looked := 0
	w := NewWatch(WatchOptions{Signs: &signBook{}, Tokens: identifies(func(raw string) (BastionToken, error) {
		looked++
		switch raw {
		case tokValid:
			return BastionToken{Name: "partners", BastionID: partnersID}, nil
		case tokRevoked:
			return BastionToken{}, ErrTokenInvalid
		}
		return BastionToken{}, ErrThrottled
	})})
	at := AuthRequest{ClientAddr: "192.0.2.9"}
	for _, tok := range []string{tokRevoked, "qdr_bst_throttled"} {
		w.lookUp(context.Background(), Presented{Token: tok, Request: at, Route: "/api/npm/", Method: http.MethodGet})
	}
	if len(w.tally) != 0 {
		t.Fatal("a token that names no registration is a sign")
	}
	w.lookUp(context.Background(), Presented{Token: tokValid, Request: at, Route: "/api/npm/", Method: "BREW"})
	got := w.tally[signKey{partnersID, SignTokenElsewhere}]
	if got == nil || got.c.Seen != (SignSeen{Route: "/api/npm/", Method: "OTHER"}) || got.c.Address.String() != "192.0.2.9" || got.c.Bastion != "partners" {
		t.Fatalf("the case %+v", got)
	}
	looked = 0
	for range 10 * maxLookups {
		w.TokenElsewhere(Presented{Token: tokValid}) // nobody looks up: none of them waits
	}
	if len(w.presented) != maxLookups || looked != 0 {
		t.Fatalf("%d wait, %d looked up on the request", len(w.presented), looked)
	}
	(*Watch)(nil).TokenElsewhere(Presented{Token: tokValid})
}
