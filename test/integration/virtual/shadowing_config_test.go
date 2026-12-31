//go:build integration

package virtual

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// shadowEvents keeps the repository.remote_package_shadowed events the repository service records.
type shadowEvents struct {
	audit.Nop
	mu     sync.Mutex
	events []map[string]any
}

func (s *shadowEvents) RecordTx(_ context.Context, _ meta.Tx, ev audit.Event) error {
	if ev.Type != audit.EventRepositoryRemotePackageShadowed {
		return nil
	}
	var d map[string]any
	if err := json.Unmarshal(ev.Details, &d); err != nil {
		return err
	}
	d["repository"] = ev.Repository
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, d)
	return nil
}

func (s *shadowEvents) take() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.events
	s.events = nil
	return out
}

// patchDoc changes a repository's stored document with fn, with the confirmation token of a refusal or none.
func (r *replica) patchDoc(key, token string, fn func(doc map[string]any)) error {
	r.t.Helper()
	c := caller
	c.ConfirmShadowing = token
	_, err := r.svc.Patch(context.Background(), c, qr(key), repository.MatchAny(), func(cur []byte) ([]byte, error) {
		var doc map[string]any
		if err := json.Unmarshal(cur, &doc); err != nil {
			return nil, err
		}
		fn(doc)
		return json.Marshal(doc)
	})
	return err
}

// confirmPatch sends the change, reads the confirmation of its refusal and sends it again with it.
func (r *replica) confirmPatch(key string, fn func(doc map[string]any)) error {
	r.t.Helper()
	err := r.patchDoc(key, "", fn)
	e, ok := errs.As(err)
	if !ok || e.Code != errs.CodeShadowingUnconfirmed {
		return err
	}
	return r.patchDoc(key, e.Extensions["confirmation"].(string), fn)
}

func setMembers(members ...string) func(map[string]any) {
	return func(doc map[string]any) { doc["virtual"].(map[string]any)["members"] = members }
}

// unconfirmed reads the refusal shadowing_unconfirmed: the names it lists as shadowed and as unchecked.
func unconfirmed(t *testing.T, err error) (shadowed, unchecked []string) {
	t.Helper()
	e, ok := errs.As(err)
	if !ok || e.Code != errs.CodeShadowingUnconfirmed || e.Status() != 409 {
		t.Fatalf("want 409 shadowing_unconfirmed, got %v", err)
	}
	names := func(k string) []string {
		v, _ := e.Extensions[k].([]string)
		return v
	}
	return names("shadowed"), names("unchecked")
}

func errToken(t *testing.T, err error) string {
	t.Helper()
	e, _ := errs.As(err)
	token, _ := e.Extensions["confirmation"].(string)
	if len(token) < 64 {
		t.Fatalf("no confirmation in %v", err)
	}
	return token
}

func membersOf(t *testing.T, r *replica, key string) []string {
	t.Helper()
	st, err := r.svc.Get(context.Background(), qr(key))
	if err != nil {
		t.Fatal(err)
	}
	return st.Document.Virtual.Members
}

// TestR_REPO_048_ConfigurationChangesThatShadowAskFirst is the shadowing check of a configuration change (Q-REPO-502): each
// trigger of H-10 answers 409 with the names and stores nothing, goes through when the names shown are confirmed, and audits each
// name; the confirmation of another set confirms nothing. Two or three
// one-version names per local repository; the remote member is the fake engine.
func TestR_REPO_048_ConfigurationChangesThatShadowAskFirst(t *testing.T) {
	e := newEnv(t)
	remote := vt.NewRemote()
	rec := &shadowEvents{}
	a := e.newReplica("virt-a", replicaOpts{grants: standardGrants(), remote: remote, recorder: rec})
	a.create("team-local", "local", `"local":{"autoClaim":false}`)
	a.create("upstream", "remote", "")
	remote.Register(a.repo("upstream"))
	for _, n := range []string{"lodash", "left-pad", "internal-x"} {
		a.publish("team-local", n, "1.0.0")
	}
	// The remote member stores the document of lodash, serves left-pad when asked, and does not know internal-x.
	remote.SetPathState("upstream", "lodash", virtual.EntryState{Stored: true})
	remote.SetPathProbe("upstream", "left-pad", virtual.ProbeResult{Outcome: virtual.Served})
	remote.OnProbe = func(virtual.RemoteCall) {
		if n := a.runner.open.Load(); n != 0 {
			t.Errorf("%d transactions were open while a probe of a configuration change ran", n)
		}
	}
	a.create("all", "virtual", `"virtual":{"members":["upstream"]}`)

	t.Run("R-REPO-048 a local repository added to a virtual repository with a remote member asks first and names what it shadows", func(t *testing.T) {
		a := a.at(t)
		probes := remote.Count("probe:")
		err := a.patchDoc("all", "", setMembers("team-local", "upstream"))
		shadowed, unchecked := unconfirmed(t, err)
		if !slices.Equal(shadowed, []string{"left-pad", "lodash"}) || len(unchecked) != 0 {
			t.Fatalf("shadowed %v unchecked %v", shadowed, unchecked)
		}
		// lodash is answered by the stored document; left-pad and internal-x are probed.
		if got := remote.Count("probe:") - probes; got != 2 {
			t.Fatalf("%d probes, want 2: %v", got, remote.Calls())
		}
		if m := membersOf(t, a, "all"); !slices.Equal(m, []string{"upstream"}) || len(rec.take()) != 0 {
			t.Fatalf("the refused change stored members %v or audited", m)
		}
		// The confirmation covers the names shown: once the upstream serves internal-x as well, it is asked for.
		token := errToken(t, err)
		remote.SetPathProbe("upstream", "internal-x", virtual.ProbeResult{Outcome: virtual.Served})
		again := a.patchDoc("all", token, setMembers("team-local", "upstream"))
		if shadowed, _ := unconfirmed(t, again); !slices.Equal(shadowed, []string{"internal-x", "left-pad", "lodash"}) || errToken(t, again) == token {
			t.Fatalf("a stale confirmation: shadowed %v", shadowed)
		}
		if m := membersOf(t, a, "all"); !slices.Equal(m, []string{"upstream"}) || len(rec.take()) != 0 {
			t.Fatalf("a stale confirmation stored members %v or audited", m)
		}
		remote.SetPathProbe("upstream", "internal-x", virtual.ProbeResult{Outcome: virtual.NotServed})
		if err := a.confirmPatch("all", setMembers("team-local", "upstream")); err != nil {
			t.Fatal(err)
		}
		evs := rec.take()
		if len(evs) != 2 || evs[0]["package"] != "left-pad" || evs[1]["package"] != "lodash" || evs[0]["change"] != "it/all" ||
			evs[0]["repository"] != "it/team-local" {
			t.Fatalf("events %v", evs)
		}
		exp, _ := evs[1]["exposure"].([]any)
		if len(exp) != 1 || exp[0].(map[string]any)["remote"] != "it/upstream" || exp[0].(map[string]any)["virtual"] != "it/all" {
			t.Fatalf("exposure %v", evs[1]["exposure"])
		}
	})

	t.Run("R-REPO-048 a local repository whose first publishes claimed their names asks too: its claim leaves the remote member out", func(t *testing.T) {
		a := a.at(t)
		a.create("claimed-local", "local", `"local":{"autoClaim":true}`)
		a.publish("claimed-local", "lodash", "2.0.0")
		if err := a.db.InTx(context.Background(), func(tx meta.Tx) error {
			_, err := a.routing.AutoClaim(context.Background(), tx, a.repo("claimed-local"), "lodash", repository.OwnName, caller, a.checked("claimed-local", "lodash"))
			return err
		}); err != nil {
			t.Fatal(err)
		}
		a.create("all3", "virtual", `"virtual":{"members":["upstream"]}`)
		shadowed, _ := unconfirmed(t, a.patchDoc("all3", "", setMembers("claimed-local", "upstream")))
		if !slices.Equal(shadowed, []string{"lodash"}) {
			t.Fatalf("shadowed %v", shadowed)
		}
	})

	t.Run("R-REPO-048 a virtual repository created over a local repository that holds names asks each remote member once and names what it shadows", func(t *testing.T) {
		// A rolled-back create gives the repository a new id on its next run: the answers must still be found.
		probes := remote.Count("probe:")
		body := []byte(`{"key":"all4","class":"virtual","format":"` + vt.Format + `","virtual":{"members":["team-local","upstream"]}}`)
		_, err := a.svc.Create(context.Background(), caller, "it", body)
		shadowed, _ := unconfirmed(t, err)
		if !slices.Equal(shadowed, []string{"left-pad", "lodash"}) {
			t.Fatalf("shadowed %v", shadowed)
		}
		if got := remote.Count("probe:") - probes; got != 2 {
			t.Fatalf("%d probes for one create, want 2 (each open name once): %v", got, remote.Calls())
		}
		c := caller
		c.ConfirmShadowing = errToken(t, err)
		if _, err := a.svc.Create(context.Background(), c, "it", body); err != nil {
			t.Fatalf("the confirmed create: %v", err)
		}
		if evs := rec.take(); len(evs) != 2 || evs[0]["change"] != "it/all4" {
			t.Fatalf("events %v", evs)
		}
	})

	t.Run("R-REPO-048 a change that shadows nothing needs no confirmation", func(t *testing.T) {
		a := a.at(t)
		a.create("plain-local", "local", `"local":{"autoClaim":false}`)
		a.publish("plain-local", "internal-y", "1.0.0")
		if err := a.patchDoc("all", "", setMembers("team-local", "plain-local", "upstream")); err != nil {
			t.Fatalf("a change that shadows nothing was refused: %v", err)
		}
	})

	t.Run("R-REPO-048 a remote member added beside a local one, and switched on again, asks first", func(t *testing.T) {
		a := a.at(t)
		a.create("all2", "virtual", `"virtual":{"members":["team-local"]}`)
		shadowed, _ := unconfirmed(t, a.patchDoc("all2", "", setMembers("team-local", "upstream")))
		if !slices.Equal(shadowed, []string{"left-pad", "lodash"}) {
			t.Fatalf("added: shadowed %v", shadowed)
		}
		if err := a.confirmPatch("all2", setMembers("team-local", "upstream")); err != nil {
			t.Fatal(err)
		}
		rec.take()
		// Switching the remote member off asks nothing; switching it on again shadows in both virtual repositories.
		if err := a.patchDoc("upstream", "", func(d map[string]any) { d["disabled"] = true }); err != nil {
			t.Fatalf("switching off: %v", err)
		}
		shadowed, _ = unconfirmed(t, a.patchDoc("upstream", "", func(d map[string]any) { d["disabled"] = false }))
		if !slices.Equal(shadowed, []string{"left-pad", "lodash"}) {
			t.Fatalf("switched on: shadowed %v", shadowed)
		}
		if err := a.confirmPatch("upstream", func(d map[string]any) { d["disabled"] = false }); err != nil {
			t.Fatal(err)
		}
		evs := rec.take()
		if len(evs) != 2 {
			t.Fatalf("events %v", evs)
		}
		if exp, _ := evs[0]["exposure"].([]any); len(exp) != 3 || evs[0]["change"] != "it/upstream" {
			t.Fatalf("switched on: the event names %v by %v, want all, all2 and all4", exp, evs[0]["change"])
		}
	})

	t.Run("R-REPO-048 a virtual repository switched on asks as one created with its members", func(t *testing.T) {
		a := a.at(t)
		rec.take()
		probes := remote.Count("probe:")
		a.create("all5", "virtual", `"disabled":true,"virtual":{"members":["team-local","upstream"]}`)
		if got := remote.Count("probe:") - probes; got != 0 || len(rec.take()) != 0 {
			t.Fatalf("a virtual repository created disabled sent %d probes or audited", got)
		}
		off, on := func(d map[string]any) { d["disabled"] = true }, func(d map[string]any) { d["disabled"] = false }
		asks := func(when string) {
			t.Helper()
			if shadowed, unchecked := unconfirmed(t, a.patchDoc("all5", "", on)); !slices.Equal(shadowed, []string{"left-pad", "lodash"}) || len(unchecked) != 0 {
				t.Fatalf("%s: shadowed %v unchecked %v", when, shadowed, unchecked)
			}
			if st, err := a.svc.Get(context.Background(), qr("all5")); err != nil || !st.Document.Disabled || len(rec.take()) != 0 {
				t.Fatalf("%s: the refused change was stored or audited: %v", when, err)
			}
		}
		asks("switched on")
		if err := a.confirmPatch("all5", on); err != nil {
			t.Fatal(err)
		}
		if evs := rec.take(); len(evs) != 2 || evs[0]["change"] != "it/all5" || evs[1]["change"] != "it/all5" {
			t.Fatalf("events %v", evs)
		}
		if err := a.patchDoc("all5", "", off); err != nil {
			t.Fatalf("switching off: %v", err)
		}
		if err := a.patchDoc("all5", "", setMembers("upstream", "team-local")); err != nil {
			t.Fatalf("a change that leaves it off: %v", err)
		}
		asks("switched on again")
	})

	t.Run("R-REPO-048 another address of a remote member that takes part asks first", func(t *testing.T) {
		a := a.at(t)
		a.create("moved-local", "local", `"local":{"autoClaim":false}`)
		a.create("moved", "remote", "")
		remote.Register(a.repo("moved"))
		a.create("moved-all", "virtual", `"virtual":{"members":["moved-local","moved"]}`)
		a.publish("moved-local", "acme-tool", "1.0.0")
		rec.take()
		version := func() int64 {
			t.Helper()
			st, err := a.svc.Get(context.Background(), qr("moved"))
			if err != nil {
				t.Fatal(err)
			}
			return st.Repository.Version
		}
		before, calls := version(), len(remote.Calls())
		set := func(member string, value any) func(map[string]any) {
			return func(d map[string]any) { d["remote"].(map[string]any)[member] = value }
		}
		elsewhere := set("url", "https://elsewhere.example.test/npm/")
		err := a.patchDoc("moved", "", elsewhere)
		shadowed, unchecked := unconfirmed(t, err)
		if e, _ := errs.As(err); len(shadowed) != 0 || !slices.Equal(unchecked, []string{"acme-tool"}) || e.Extensions["uncheckedUnsaved"] != 1 {
			t.Fatalf("shadowed %v unchecked %v, %v of them unsaved", shadowed, unchecked, e.Extensions["uncheckedUnsaved"])
		}
		if now := version(); now != before || len(rec.take()) != 0 {
			t.Fatalf("the refused change moved the version from %d to %d or audited", before, now)
		}
		confirmed := errToken(t, err)
		if err := a.confirmPatch("moved", elsewhere); err != nil {
			t.Fatal(err)
		}
		evs := rec.take()
		if len(evs) != 1 || evs[0]["package"] != "acme-tool" || evs[0]["repository"] != "it/moved-local" || evs[0]["change"] != "it/moved" {
			t.Fatalf("events %v", evs)
		}
		if pairs, _ := evs[0]["unchecked"].([]any); len(pairs) != 1 || pairs[0].(map[string]any)["remote"] != "it/moved" || pairs[0].(map[string]any)["virtual"] != "it/moved-all" {
			t.Fatalf("unchecked %v", evs[0]["unchecked"])
		}
		before = version()
		shadowed, unchecked = unconfirmed(t, a.patchDoc("moved", confirmed, set("url", "https://third.example.test/npm/")))
		if now := version(); len(shadowed) != 0 || !slices.Equal(unchecked, []string{"acme-tool"}) || now != before || len(rec.take()) != 0 {
			t.Fatalf("a third address with the confirmation of the second: shadowed %v unchecked %v, version %d to %d, or audited", shadowed, unchecked, before, now)
		}
		if err := a.patchDoc("moved", "", set("connectTimeoutMs", 4000)); err != nil {
			t.Fatalf("another timeout asked: %v", err)
		}
		if got := remote.Calls(); len(got) != calls || len(rec.take()) != 0 {
			t.Fatalf("the remote member was asked or read %v, or another timeout audited", got[calls:])
		}
	})

	t.Run("R-REPO-048 a confirmation counts in front of the remote member its names were shown in front of", func(t *testing.T) {
		a := a.at(t)
		a.create("tools-local", "local", `"local":{"autoClaim":false}`)
		a.publish("tools-local", "acme-kit", "1.0.0")
		for _, key := range []string{"tools-one", "tools-two"} {
			a.create(key, "remote", "")
			remote.Register(a.repo(key))
			remote.SetPathProbe(key, "acme-kit", virtual.ProbeResult{Outcome: virtual.Served})
		}
		a.create("tools", "virtual", `"virtual":{"members":["tools-local"]}`)
		one, two := setMembers("tools-local", "tools-one"), setMembers("tools-local", "tools-one", "tools-two")
		confirmed := errToken(t, a.patchDoc("tools", "", one))
		if err := a.patchDoc("tools", confirmed, one); err != nil {
			t.Fatal(err)
		}
		rec.take()
		err := a.patchDoc("tools", confirmed, two)
		if shadowed, _ := unconfirmed(t, err); !slices.Equal(shadowed, []string{"acme-kit"}) {
			t.Fatalf("a second remote member with the confirmation of the first: shadowed %v", shadowed)
		}
		if m := membersOf(t, a, "tools"); !slices.Equal(m, []string{"tools-local", "tools-one"}) || len(rec.take()) != 0 {
			t.Fatalf("the refused change stored members %v or audited", m)
		}
		if err := a.patchDoc("tools", errToken(t, err), two); err != nil {
			t.Fatal(err)
		}
		rec.take()
	})

	t.Run("R-REPO-048 an upstream that cannot be asked leaves the name unchecked, which the change confirms too", func(t *testing.T) {
		a := a.at(t)
		a.create("third-local", "local", `"local":{"autoClaim":false}`)
		a.publish("third-local", "flaky", "1.0.0")
		remote.SetPathProbe("upstream", "flaky", virtual.ProbeResult{Outcome: virtual.Undetermined})
		shadowed, unchecked := unconfirmed(t, a.patchDoc("all2", "", setMembers("team-local", "third-local", "upstream")))
		if len(shadowed) != 0 || !slices.Equal(unchecked, []string{"flaky"}) {
			t.Fatalf("shadowed %v unchecked %v", shadowed, unchecked)
		}
	})

	t.Run("R-REPO-048 a local repository whose exact claim joins a virtual repository where another repository's prefix claim decided asks first", func(t *testing.T) {
		a := a.at(t)
		a.create("team-acme", "local", `"local":{"autoClaim":false}`)
		if _, err := a.svc.PutClaims(context.Background(), caller, qr("team-acme"), repository.MatchAny(),
			repository.ClaimInput{Claims: []repository.ClaimEntry{{Pattern: "acme-*"}}}, allowGlobal); err != nil {
			t.Fatal(err)
		}
		a.create("sandbox", "local", `"local":{"autoClaim":true}`)
		a.publish("sandbox", "acme-util", "1.0.0")
		// The first publish into a repository in no virtual repository claims the name exactly (R-REPO-023).
		if err := a.db.InTx(context.Background(), func(tx meta.Tx) error {
			res, err := a.routing.AutoClaim(context.Background(), tx, a.repo("sandbox"), "acme-util", repository.OwnName, caller, a.checked("sandbox", "acme-util"))
			if err == nil && !res.Created {
				t.Errorf("auto claim: %v", res)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		a.create("acme-all", "virtual", `"virtual":{"members":["team-acme","upstream"]}`)
		probes := remote.Count("probe:")
		shadowed, _ := unconfirmed(t, a.patchDoc("acme-all", "", setMembers("sandbox", "team-acme", "upstream")))
		if !slices.Equal(shadowed, []string{"acme-util"}) {
			t.Fatalf("shadowed %v", shadowed)
		}
		if remote.Count("probe:") != probes {
			t.Fatalf("a name a claim decides was probed: %v", remote.Calls())
		}
		if err := a.confirmPatch("acme-all", setMembers("sandbox", "team-acme", "upstream")); err != nil {
			t.Fatal(err)
		}
		evs := rec.take()
		if len(evs) != 1 {
			t.Fatalf("events %v", evs)
		}
		by, _ := evs[0]["claimedBy"].([]any)
		if len(by) != 1 || by[0].(map[string]any)["repository"] != "it/team-acme" || evs[0]["repository"] != "it/sandbox" {
			t.Fatalf("claimedBy %v", evs[0])
		}
	})
}

// upstreamCall is a request a stub got: the stub's name, the package, and what a remote's settings put into it.
type upstreamCall struct{ stub, pkg, account, team string }

// upstreamCalls keeps the requests of several stubs, each of which serves version 2.0.0 of every npm package, or with empty none.
type upstreamCalls struct {
	empty bool
	mu    sync.Mutex
	calls []upstreamCall
}

func (u *upstreamCalls) stub(t *testing.T, name string) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, _ := r.BasicAuth()
		pkg := strings.TrimPrefix(r.URL.Path, "/")
		u.mu.Lock()
		u.calls = append(u.calls, upstreamCall{name, pkg, user + ":" + password, r.Header.Get("X-Team")})
		u.mu.Unlock()
		if u.empty {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"` + pkg + `","dist-tags":{"latest":"2.0.0"},"versions":{"2.0.0":{"name":"` + pkg + `","version":"2.0.0",` +
			`"dist":{"tarball":"http://` + r.Host + `/` + pkg + `/-/` + pkg + `-2.0.0.tgz","shasum":"da39a3ee5e6b4b0d3255bfef95601890afd80709"}}}}`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// take returns the requests since the last take.
func (u *upstreamCalls) take() []upstreamCall {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := u.calls
	u.calls = nil
	return out
}

// asksWithStoredSettings enables a remote member beside a local one that holds a name, over the management API. A change that brings an
// address, a header, a proxy or a password (the stored one too) as well, in the same request or in an earlier entry of its batch, sends
// nothing to any upstream and lists the name as not checked, with what to store first. The enabling alone asks the stored address with the
// stored account and header, and once another address is stored, that one (Q-REPO-8370). About a second; one npm package of about 200
// bytes, two upstreams and a proxy that count.
func asksWithStoredSettings(t *testing.T, st *testenv.Stack, r *testenv.Replica, token string) {
	const name, project = "acme-tool", "/api/v1/projects/" + testenv.DefaultProject + "/repositories"
	type doc = map[string]any
	var up upstreamCalls
	first, second, proxy := up.stub(t, "first"), up.stub(t, "second"), up.stub(t, "proxy")
	ok := func(what string, a testenv.Answer) {
		t.Helper()
		if a.Status != http.StatusOK && a.Status != http.StatusCreated {
			t.Fatalf("%s: %d %s", what, a.Status, a.Body)
		}
	}
	patch := func(repo string, change doc) testenv.Answer {
		t.Helper()
		return st.Do(r, http.MethodPatch, project+"/"+repo, token, change, "Content-Type", "application/merge-patch+json", "If-Match", "*")
	}
	members := func(keys ...string) doc { return doc{"virtual": doc{"members": keys}} }
	account := func(password string) doc { return doc{"value": password} }
	header := func(team string) []doc { return []doc{{"name": "X-Team", "value": team}} }

	ok("define the proxy", st.Do(r, http.MethodPost, "/api/v1/system/outbound-proxies", token, doc{"name": "egress", "proxyUrl": proxy}))
	st.CreateRepository(r, token, doc{"key": "own", "class": "local", "format": "npm", "local": doc{"autoClaim": false}})
	st.CreateRepository(r, token, doc{"key": "up", "class": "remote", "format": "npm", "disabled": true, "remote": doc{
		"url": first + "/", "authMode": "basic", "username": "reader", "password": account("stored"), "headers": header("stored"),
		"outboundProxy": doc{"mode": "direct"},
	}})
	st.CreateRepository(r, token, doc{"key": "both", "class": "virtual", "format": "npm", "virtual": doc{"members": []string{"own", "up"}}})
	ok("publish", st.Do(r, http.MethodPut, "/api/npm/"+testenv.DefaultProject+"/own/"+name, token, npmPublish(t, name), "Content-Type", "application/json"))

	refused := func(what string, a testenv.Answer, shadowed, unchecked []string, want ...upstreamCall) {
		t.Helper()
		var got struct {
			shadowRefusal
			Detail string `json:"detail"`
		}
		if err := json.Unmarshal(a.Body, &got); err != nil {
			t.Fatal(err)
		}
		if a.Status != http.StatusConflict || got.Code != "shadowing_unconfirmed" || !slices.Equal(got.Shadowed, shadowed) || !slices.Equal(got.Unchecked, unchecked) ||
			strings.Contains(got.Detail, "Store those settings first") != (len(unchecked) > 0) {
			t.Errorf("%s: %d %s, want 409 shadowing_unconfirmed with %v shadowed, %v unchecked and what to store first for those", what, a.Status, a.Body, shadowed, unchecked)
		}
		if calls := up.take(); !slices.Equal(calls, want) {
			t.Errorf("%s: the upstreams got %+v, want %+v", what, calls, want)
		}
	}
	held, none := []string{name}, []string{}
	elsewhere := doc{"url": second + "/", "password": account("another")}
	for what, change := range map[string]doc{
		"another address":                elsewhere,
		"another header":                 {"headers": header("another")},
		"another password":               {"password": account("another")},
		"the stored password sent again": {"password": account("stored")},
		"a proxy in front of it":         {"outboundProxy": doc{"mode": "named", "name": "egress"}},
	} {
		refused("enabled with "+what, patch("up", doc{"disabled": false, "remote": change}), none, held)
	}
	// In a batch the entry before the asking one brings the address.
	ok("take the remote out of the virtual repository", patch("both", members("own")))
	ok("enable it there", patch("up", doc{"disabled": false}))
	refused("another address and the member in one batch", st.Do(r, http.MethodPost, project+"/batch-update", token, doc{"updates": []doc{
		{"key": "up", "ifMatch": "*", "patch": doc{"remote": elsewhere}}, {"key": "both", "ifMatch": "*", "patch": members("own", "up")},
	}}), none, held)
	ok("disable it again", patch("up", doc{"disabled": true}))
	ok("make it a member again", patch("both", members("own", "up")))

	refused("enabled alone", patch("up", doc{"disabled": false}), held, none, upstreamCall{"first", name, "reader:stored", "stored"})
	ok("store another address", patch("up", doc{"remote": elsewhere}))
	if calls := up.take(); len(calls) != 0 {
		t.Errorf("storing the address of a disabled remote sent %+v", calls)
	}
	refused("enabled after its address was stored", patch("up", doc{"disabled": false}), held, none, upstreamCall{"second", name, "reader:another", "stored"})
}

// asksForEveryEntryOfABatchAtOnce sends batches whose entries let a local package answer in front of a remote member, over the management
// API: a batch with a refused entry asks no upstream and for no confirmation, one that goes through asks each upstream once, a remote
// repository the batch creates is not asked, an answer counts for the remote member as it was asked, and a batch-delete asks for all its
// keys and answers each. About two seconds; three npm packages of about 200 bytes, upstreams that serve none of them and count.
func asksForEveryEntryOfABatchAtOnce(t *testing.T, st *testenv.Stack, r *testenv.Replica, token string) {
	const project = "/api/v1/projects/" + testenv.DefaultProject + "/repositories"
	type doc = map[string]any
	type refusal struct {
		shadowRefusal
		Detail string `json:"detail"`
		Errors []struct {
			Pointer string `json:"pointer"`
		} `json:"errors"`
	}
	up := upstreamCalls{empty: true}
	groups := []string{"one", "two", "three"}
	name := func(group string) string { return "acme-" + group }
	batch := func(op string, body doc, headers ...string) testenv.Answer {
		t.Helper()
		return st.Do(r, http.MethodPost, project+"/batch-"+op, token, body, headers...)
	}
	// answered checks the status, the entries the refusal points into, and the stubs that were asked, each once.
	answered := func(what string, a testenv.Answer, status int, pointers []string, asked ...string) (got refusal) {
		t.Helper()
		var at, stubs []string
		if a.Status >= 400 {
			if err := json.Unmarshal(a.Body, &got); err != nil {
				t.Fatal(err)
			}
			for _, e := range got.Errors {
				at = append(at, e.Pointer)
			}
		}
		for _, c := range up.take() {
			stubs = append(stubs, c.stub)
		}
		slices.Sort(stubs)
		slices.Sort(asked)
		if a.Status != status || !slices.Equal(at, pointers) || !slices.Equal(stubs, asked) {
			t.Errorf("%s: %d %s\nthe upstreams asked: %v; want %d at %v and %v asked", what, a.Status, a.Body, stubs, status, pointers, asked)
		}
		return got
	}
	unchecked := func(what string, got refusal, pkg string) {
		t.Helper()
		if got.Code != "shadowing_unconfirmed" || len(got.Shadowed) != 0 || !slices.Equal(got.Unchecked, []string{pkg}) || got.Unsaved != 1 {
			t.Errorf("%s: %+v, want %s unchecked for a remote member that was not asked", what, got, pkg)
		}
	}
	for _, g := range groups {
		st.CreateRepository(r, token, doc{"key": "own-" + g, "class": "local", "format": "npm", "local": doc{"autoClaim": false}})
		st.CreateRepository(r, token, doc{"key": "up-" + g, "class": "remote", "format": "npm", "disabled": true, "remote": doc{"url": up.stub(t, g) + "/"}})
		st.CreateRepository(r, token, doc{"key": "all-" + g, "class": "virtual", "format": "npm", "virtual": doc{"members": []string{"own-" + g, "up-" + g}}})
		if a := st.Do(r, http.MethodPut, "/api/npm/"+testenv.DefaultProject+"/own-"+g+"/"+name(g), token, npmPublish(t, name(g)), "Content-Type", "application/json"); a.Status >= 300 {
			t.Fatalf("publish: %d %s", a.Status, a.Body)
		}
	}
	enable := func(versions ...string) doc {
		updates := make([]doc, len(groups))
		for i, g := range groups {
			updates[i] = doc{"key": "up-" + g, "ifMatch": versions[i], "patch": doc{"disabled": false}}
		}
		return doc{"updates": updates}
	}
	answered("three remotes enabled, the last with a stale version", batch("update", enable("*", "*", "999")),
		http.StatusPreconditionFailed, []string{"/updates/2"})
	answered("three remotes enabled, the first and the last with a stale version", batch("update", enable("999", "*", "999")),
		http.StatusPreconditionFailed, []string{"/updates/0", "/updates/2"})
	answered("three remotes enabled", batch("update", enable("*", "*", "*")), http.StatusOK, nil, groups...)
	if n := st.Number(`SELECT count(*) FROM repositories WHERE key LIKE 'up-%' AND coalesce(config->>'disabled', 'false') = 'false'`); n != 3 {
		t.Errorf("%d of the three remotes are enabled", n)
	}

	// The remote repository a batch creates has no stored settings to be asked with; the stored one beside it is asked.
	fresh := doc{"key": "fresh", "class": "remote", "format": "npm", "remote": doc{"url": up.stub(t, "fresh") + "/"}}
	listing := func(key string, members ...string) doc {
		return doc{"key": key, "class": "virtual", "format": "npm", "virtual": doc{"members": members}}
	}
	refused := answered("a new remote, a virtual repository that asks for a confirmation and one that is refused",
		batch("create", doc{"repositories": []doc{fresh, listing("merged", "own-one", "fresh"), listing("none", "nowhere")}}),
		http.StatusUnprocessableEntity, []string{"/repositories/2/virtual/members/0"})
	if refused.Code == "shadowing_unconfirmed" || refused.Confirmation != "" {
		t.Errorf("a refused batch asks for a confirmation: %+v", refused)
	}
	create := doc{"repositories": []doc{fresh, listing("merged", "own-one", "up-one", "fresh")}}
	got := answered("a new remote and a virtual repository that lists it", batch("create", create, "Idempotency-Key", "batch-merged"),
		http.StatusConflict, []string{"/repositories/1"}, "one")
	unchecked("a new remote", got, name("one"))
	if !strings.Contains(got.Detail, "a new remote repository by creating it alone") {
		t.Errorf("the answer does not say what to do: %s", got.Detail)
	}
	answered("the same request again", batch("create", create, "Idempotency-Key", "batch-merged"), http.StatusConflict, []string{"/repositories/1"})
	if n := st.Number(`SELECT count(*) FROM repositories WHERE key IN ('fresh', 'merged')`); n != 0 {
		t.Errorf("%d repositories of the unconfirmed batch are stored", n)
	}
	create["confirmShadowing"] = doc{"merged": got.Confirmation}
	answered("the confirmed batch", batch("create", create), http.StatusCreated, nil, "one")

	// The first entry asks the remote as it is stored; its answer says nothing about the address the second entry gives it.
	st.CreateRepository(r, token, listing("later", "own-two"))
	got = answered("a member and its other address in one batch", batch("update", doc{"updates": []doc{
		{"key": "later", "ifMatch": "*", "patch": doc{"virtual": doc{"members": []string{"own-two", "up-two"}}}},
		{"key": "up-two", "ifMatch": "*", "patch": doc{"remote": doc{"url": up.stub(t, "elsewhere") + "/"}}},
	}}), http.StatusConflict, []string{"/updates/1"}, "two")
	unchecked("another address", got, name("two"))

	// Repositories whose claims keep the names, deleted together: each key has its own confirmation and its own result.
	keys := make([]string, len(groups))
	for i, g := range groups {
		keys[i] = "kept-" + g
		st.CreateRepository(r, token, doc{"key": keys[i], "class": "local", "format": "npm"})
		if a := st.Do(r, http.MethodPut, project+"/"+keys[i]+"/claims", token, doc{"claims": []doc{{"pattern": name(g), "scope": "members"}}}, "If-Match", "*"); a.Status != http.StatusOK {
			t.Fatalf("claim: %d %s", a.Status, a.Body)
		}
		a := st.Do(r, http.MethodPatch, project+"/all-"+g, token, doc{"virtual": doc{"members": []string{"own-" + g, "up-" + g, keys[i]}}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
		answered("list the holder of the claim", a, http.StatusOK, nil)
	}
	remove := func(confirm doc, statuses ...int) []string {
		t.Helper()
		a := batch("delete", doc{"keys": keys, "detach": true, "confirmShadowing": confirm})
		answered("the holders deleted", a, http.StatusAccepted, nil, groups...)
		var out struct {
			Results []struct {
				Status  int           `json:"status"`
				Problem shadowRefusal `json:"problem"`
			} `json:"results"`
		}
		if err := json.Unmarshal(a.Body, &out); err != nil || len(out.Results) != len(keys) {
			t.Fatalf("%v %s", err, a.Body)
		}
		confirmations := make([]string, len(keys))
		for i, res := range out.Results {
			if res.Status != statuses[i] || res.Status == http.StatusConflict && !slices.Equal(res.Problem.Shadowed, []string{name(groups[i])}) {
				t.Fatalf("%s: %s, want %v", keys[i], a.Body, statuses)
			}
			confirmations[i] = res.Problem.Confirmation
		}
		return confirmations
	}
	confirmations := remove(nil, http.StatusConflict, http.StatusConflict, http.StatusConflict)
	remove(doc{keys[0]: confirmations[0], keys[2]: confirmations[2]}, http.StatusAccepted, http.StatusConflict, http.StatusAccepted)
}
