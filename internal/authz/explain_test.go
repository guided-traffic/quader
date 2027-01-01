package authz

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// explainFixture is the publishing side of the team example without ownership (TestR_AUTHZ_024_ExplainOwnership has its own, whose
// check reads the database) and with what the explanation's steps name: the repository's own service account on npm-internal,
// team-web a reader of the project, the auditor role, the remote npmjs public, and the endpoint customers exposing @web/* of
// npm-internal.
func explainFixture() *fixture {
	f := newFixture().
		repo("npm-internal", "local", "npm", "").
		repo("npm-loose", "local", "npm", "").
		repo("npmjs", "remote", "npm", "").
		repo("npm-all", "virtual", "npm", `{"virtual":{"members":["npm-internal","npmjs"],"deployTarget":"npm-internal"}}`)
	f.policy(policyDef{name: "readers", selectors: []string{"npm-internal", "npm-all"}, entries: map[string][]string{idDevs: {"read"}}})
	f.policy(policyDef{name: "team-web-publish", selectors: []string{"npm-internal"}, pkgInc: []string{"@web/*"}, entries: map[string][]string{idWeb: {"read", "deploy"}}})
	f.policy(policyDef{name: "lead", selectors: []string{"npm-internal"}, entries: map[string][]string{idCarol: {"read", "deploy", "manage"}}})
	f.bind(RoleAdmin, idOps).
		accountGrant("npm-internal", idRepoBot, "it/npm-internal/ci", "read", "deploy").
		member("project-it", idWeb, "reader").
		levels("npmjs", "public", "private").
		bind(RoleAuditor, idAudit)
	f.exposure(ruleDef{endpoint: "customers", name: "web-only", repo: "npm-internal", dims: ruleDims{Packages: PatternLists{Include: []string{"@web/*"}}}})
	return f
}

var (
	malloSub  = userSub("user-mallory", "mallory")
	auditSub  = userSub(idAudit, "auditor")
	explained = func(t *testing.T) (*Ownership, *Index) {
		t.Helper()
		e := newTestEngine(t, explainFixture(), func(o *Options) { o.Ceiling = exposureCeiling() })
		o, err := NewOwnership(OwnershipOptions{Engine: e})
		if err != nil {
			t.Fatal(err)
		}
		return o, e.Index()
	}
)

// stepOf is the first step of the check for the action ("" for any), nil for none.
func stepOf(x Explanation, check string, a Action) *ExplainStep {
	for i := range x.Steps {
		if x.Steps[i].Check == check && (a == "" || x.Steps[i].Action == a) {
			return &x.Steps[i]
		}
	}
	return nil
}

// decidingSteps are the steps that decide.
func decidingSteps(x Explanation) []ExplainStep {
	var out []ExplainStep
	for _, s := range x.Steps {
		if s.Decides {
			out = append(out, s)
		}
	}
	return out
}

func hasSource(s *ExplainStep, kind, name, via string) bool {
	return s != nil && slices.ContainsFunc(s.Sources, func(x ExplainSource) bool {
		return x.Kind == kind && (name == "" || x.Name == name || x.Role == name) && (via == "" || x.Via == via)
	})
}

// fakeWho resolves principals and tokens from maps; a nil fakeWho fails the test when it is asked, which a refused caller must
// never make it be.
type fakeWho struct {
	t          *testing.T
	principals map[string]Who
	tokens     map[string]Who
}

func (f *fakeWho) Principal(_ context.Context, ref Ref) (Who, error) {
	if f.principals == nil {
		f.t.Fatalf("the principal %s was resolved for a caller the gate refuses", ref)
	}
	w, ok := f.principals[ref.String()]
	if !ok {
		return Who{}, problemError([]ProblemField{field("/principal", errs.ReasonUnknown, "no such principal")})
	}
	return w, nil
}

func (f *fakeWho) Token(_ context.Context, id string) (Who, error) {
	w, ok := f.tokens[id]
	if !ok {
		return Who{}, NotFound()
	}
	return w, nil
}

func explainOf(t *testing.T, o *Ownership, idx *Index, caller Subject, eq ExplainQuery, who WhoResolver) Explanation {
	t.Helper()
	x, err := o.Explain(t.Context(), idx, caller, eq, who)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

// TestR_AUTHZ_024_ExplainTheWorkedTrace: the explanation names, per action, the checks R-AUTHZ-015 makes and marks the one that
// decided: a policy grant through a group, a role through the member that gave it, the token's scope (row 7 of the worked trace:
// deny.scope), content:bypass, a level, content:metadata-read, the gate and the deploy target of a virtual repository, the
// anonymous caller on a virtual repository that is not public throughout, an endpoint's exposure rule. Unit tier, an index fixture,
// no data, < 50 ms.
func TestR_AUTHZ_024_ExplainTheWorkedTrace(t *testing.T) {
	o, idx := explained(t)
	self := func(caller Subject, repo, pkg string, endpoint string, actions ...Action) Explanation {
		return explainOf(t, o, idx, caller, ExplainQuery{Repository: qr(repo), Package: pkg, Actions: actions, Endpoint: endpoint}, nil)
	}

	t.Run("a policy grant names the group of the set it came through, and a role the member that gave it", func(t *testing.T) {
		x := self(aliceSub, "npm-loose", "@web/x", "", Read)
		if x.Decision.Outcome != Allow || x.Status != 200 || x.Decision.Reason != ReasonAllowGrant {
			t.Fatalf("decision %+v %d", x.Decision, x.Status)
		}
		g := stepOf(x, CheckGrant, Read)
		if g == nil || !g.Decides || !hasSource(g, SourceKindRole, "reader", "group:team-web") {
			t.Fatalf("grant %+v", g)
		}
		if pr := x.Subject.ProjectRole; pr == nil || pr.Role != ProjectRoleReader || !slices.Equal(pr.Via, []string{"group:team-web"}) {
			t.Fatalf("project role %+v", pr)
		}
		x = self(aliceSub, "npm-internal", "@web/ui", "", Deploy)
		if g := stepOf(x, CheckGrant, Deploy); !hasSource(g, SourceKindPolicy, "team-web-publish", "group:team-web") {
			t.Fatalf("grant %+v", g)
		}
	})

	t.Run("row 7: a token's scope refuses what the principal holds, deny.scope", func(t *testing.T) {
		tok := tokenScop(aliceSub, scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/npm-internal"}, Actions: []string{"read"}}}})
		x := self(tok, "npm-internal", "@web/ui", "", Read, Deploy)
		s := stepOf(x, CheckScope, Deploy)
		if x.Decision.Reason != ReasonScope || x.Status != 403 || s == nil || s.Result != ResultDeny || !s.Decides {
			t.Fatalf("decision %+v, scope %+v", x.Decision, s)
		}
		if r := stepOf(x, CheckScope, Read); r == nil || r.Result != ResultAllow || r.Decides {
			t.Fatalf("read's scope %+v", r)
		}
		if g := stepOf(x, CheckGrant, Read); g == nil || !g.Decides {
			t.Fatalf("read's grant %+v", g)
		}
		if x.Subject.Scope == nil || len(decidingSteps(x)) != 2 {
			t.Fatalf("subject %+v, deciding %+v", x.Subject, decidingSteps(x))
		}
	})

	t.Run("content:bypass, a level and content:metadata-read each decide alone", func(t *testing.T) {
		if s := stepOf(self(adminSub, "npm-internal", "@pay/core", "", Manage), CheckBypass, Manage); s == nil || !s.Decides || !hasSource(s, SourceKindSystemRole, "admin", "") {
			t.Fatalf("bypass %+v", s)
		}
		x := explainOf(t, o, idx, auditSub, ExplainQuery{Principal: "anonymous", Repository: qr("npmjs"), Package: "left-pad", Actions: []Action{Read}}, &fakeWho{t: t})
		if s := stepOf(x, CheckLevel, Read); s == nil || !s.Decides || s.Level != "public" || x.Subject.Kind != "anonymous" {
			t.Fatalf("level %+v (%+v)", s, x.Subject)
		}
		x = self(auditSub, "npm-loose", "left-pad", "", Read)
		if s := stepOf(x, CheckMetadataRead, Read); s == nil || !s.Decides || x.Decision.Reason != ReasonAllowRole {
			t.Fatalf("metadata-read %+v", x.Steps)
		}
		if s := stepOf(x, CheckLevel, Read); s == nil || s.Result != ResultSkip {
			t.Fatalf("a private level is a step that does not read: %+v", s)
		}
	})

	t.Run("a virtual repository: its gate, and a write on its deploy target", func(t *testing.T) {
		x := self(aliceSub, "npm-all", "@web/ui", "", Read, Deploy)
		gates := 0
		for _, s := range x.Steps {
			if s.Check == CheckVirtualGate && s.Result == ResultAllow {
				gates++
			}
		}
		d := stepOf(x, CheckDeployTarget, Deploy)
		g := stepOf(x, CheckGrant, Deploy)
		if gates != 2 || d == nil || d.Repository != "it/npm-internal" || g == nil || g.Repository != "it/npm-internal" || !g.Decides {
			t.Fatalf("steps %+v", x.Steps)
		}
		if r := stepOf(x, CheckVirtualGate, Read); r == nil || !r.Decides {
			t.Fatalf("a read through the gate is decided by it: %+v", r)
		}
		x = explainOf(t, o, idx, auditSub, ExplainQuery{Principal: "anonymous", Repository: qr("npm-all"), Actions: []Action{Read}}, &fakeWho{t: t})
		if s := stepOf(x, CheckAnonymousVirtual, Read); s == nil || !s.Decides || x.Status != 401 {
			t.Fatalf("anonymous on a virtual repository %+v", x.Steps)
		}
	})

	t.Run("an endpoint's exposure: the rule that exposes, and a refusal before any grant", func(t *testing.T) {
		x := self(aliceSub, "npm-internal", "@web/ui", "customers", Read)
		if s := stepOf(x, CheckExposure, Read); s == nil || s.Rule != "web-only" || s.Exposure != ExposureExposed || s.Result != ResultAllow {
			t.Fatalf("exposure %+v", s)
		}
		x = self(aliceSub, "npm-internal", "@pay/core", "customers", Read, Deploy)
		s := stepOf(x, CheckExposure, Read)
		if s == nil || !s.Decides || s.Exposure == ExposureExposed || x.Decision.Reason != ReasonExposure || x.Status != 404 || stepOf(x, CheckGrant, Read) != nil {
			t.Fatalf("decision %+v, steps %+v", x.Decision, x.Steps)
		}
		if w := stepOf(x, CheckExposure, Deploy); w == nil || w.Reason != ReasonEndpointReadOnly {
			t.Fatalf("a write on an endpoint with rules %+v", w)
		}
		if x.Coordinate.Endpoint != "customers" || self(aliceSub, "npm-internal", "@web/ui", "", Read).Coordinate.Endpoint != "" {
			t.Fatal("the coordinate names the endpoint applied")
		}
	})
}

// TestR_AUTHZ_024_TheExplanationIsTheDecision: the trace never changes what it traces. Over random policies, memberships, account
// grants and token scopes on four repositories, for every subject, coordinate and action, the decision of the explanation is the
// decision of the request (evaluate, as POST /authz/check asks it), the steps that decide are exactly one refusal for a refused action
// and one allow for an allowed one, and an allow by grants names the same sources as the decision. Unit tier, 24 random fixtures of
// one to six policies, about 7,000 decisions, < 1 s.
func TestR_AUTHZ_024_TheExplanationIsTheDecision(t *testing.T) {
	rng := rand.New(rand.NewPCG(24, 15))
	pkgs := []string{"@web/ui", "@web/core", "@pay/core", "left-pad"}
	repos := []string{"npm-internal", "npm-loose", "npm-all", "npmjs"}
	pool := []string{idAlice, idBob, idDevs, idWeb, idBot}
	acts := []Action{Read, Annotate, Deploy, Overwrite, Delete, Manage}
	checked := 0
	for round := range 24 {
		f := newFixture().
			repo("npm-internal", "local", "npm", "").repo("npm-loose", "local", "npm", "").repo("npmjs", "remote", "npm", "").
			repo("npm-all", "virtual", "npm", `{"virtual":{"members":["npm-internal","npmjs"],"deployTarget":"npm-internal"}}`).
			accountGrant("npm-internal", idBot, "it/npm-internal/bot", "read", "deploy")
		for n := range 1 + rng.IntN(6) {
			def := policyDef{name: fmt.Sprintf("p%d", n), selectors: []string{repos[rng.IntN(len(repos))]}, entries: map[string][]string{}}
			if rng.IntN(2) == 0 {
				def.pkgInc = []string{[]string{"@web/*", "@pay/**", "left-*"}[rng.IntN(3)]}
			}
			if rng.IntN(4) == 0 {
				def.pkgExc = []string{"@web/core"}
			}
			for range 1 + rng.IntN(2) {
				var a []string
				for _, x := range acts {
					if rng.IntN(3) == 0 {
						a = append(a, string(x))
					}
				}
				if len(a) > 0 {
					def.entries[pool[rng.IntN(len(pool))]] = a
				}
			}
			f.policy(def)
		}
		if rng.IntN(2) == 0 {
			f.member("project-it", []string{idWeb, idDevs, idBob}[rng.IntN(3)], []string{"reader", "developer", "maintainer"}[rng.IntN(3)])
		}
		if rng.IntN(3) == 0 {
			f.levels(repos[rng.IntN(len(repos))], []string{"internal", "public"}[rng.IntN(2)], "private")
		}
		e := newTestEngine(t, f, nil)
		idx := e.Index()
		subs := []Subject{
			aliceSub, bobSub, carolSub, botSub, anonSub, adminSub,
			tokenScop(aliceSub, scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/" + repos[round%4]}, Actions: []string{"read", "deploy"}}}}),
		}
		for _, sub := range subs {
			for _, repo := range repos {
				for _, pkg := range pkgs {
					c := Coordinate{Repository: qr(repo), Package: pkg}
					for _, at := range e.traceActions(idx, sub, c, acts) {
						checked++
						want := e.evaluate(idx, sub, at.c)
						if at.d.Outcome != want.Outcome || at.d.Reason != want.Reason || at.d.Missing != want.Missing {
							t.Fatalf("round %d %s %s %s %s: explained %+v, decided %+v", round, sub.Name, repo, pkg, at.action, at.d, want)
						}
						if ok, _ := e.CheckOn(idx, sub, []CheckItem{{Repository: qr(repo), Package: pkg, Action: at.action}}); sub.Anonymous == false && ok[0] != (want.Outcome == Allow) {
							t.Fatalf("round %d: the check of %s %s %s says %v", round, sub.Name, repo, at.action, ok[0])
						}
						// A virtual repository's decision also names its gate's sources, which no grant step of the action holds.
						consistent(t, round, sub, at, want, repo != "npm-all")
					}
				}
			}
		}
	}
	t.Logf("%d decisions explained", checked)
}

// consistent holds the trace of one action against its decision.
func consistent(t *testing.T, round int, sub Subject, at actionTrace, want Decision, sources bool) {
	t.Helper()
	markDecides(&at)
	var deciding []ExplainStep
	for _, s := range at.steps {
		if s.Decides {
			deciding = append(deciding, s)
		}
	}
	what := fmt.Sprintf("round %d %s %s %s", round, sub.Name, at.c.Repository, at.action)
	if len(deciding) != 1 {
		t.Fatalf("%s: deciding steps %+v of %+v (decision %+v)", what, deciding, at.steps, want)
	}
	s := deciding[0]
	if (want.Outcome == Allow) != (s.Result == ResultAllow) {
		t.Fatalf("%s: decision %+v decided by %+v", what, want, s)
	}
	if sources && want.Outcome == Allow && want.Reason == ReasonAllowGrant && s.Check == CheckGrant {
		var got []string
		for _, src := range s.Sources {
			got = append(got, decisionSourceOf(src))
		}
		if !slices.Equal(dedupStrings(got), want.Sources) {
			t.Fatalf("%s: sources %v, decision %v", what, got, want.Sources)
		}
	}
}

// decisionSourceOf is a source as Decision.Sources names it.
func decisionSourceOf(s ExplainSource) string {
	switch s.Kind {
	case SourceKindAccount:
		return "account:sa:" + s.Name
	case SourceKindRole:
		return "role:" + s.Project + ":" + s.Role
	case SourceKindPolicy:
		if s.Project != "" {
			return s.Project + "/" + s.Name
		}
		return s.Name
	}
	return s.Kind + ":" + s.Name
}

// TestR_AUTHZ_024_ExplainOwnership: the ownership step of a publish names the verdict in the effective read's words, the owners and
// the reservation that decide it: the CI mapping's refusal by the owners of another project (the spec's example), the reservation of
// others, manage, a free name, an owner; a caller who explains itself and may not read the package sees no owner. Unit tier, the
// checks decided on the fixture without a database, < 50 ms.
func TestR_AUTHZ_024_ExplainOwnership(t *testing.T) {
	o, idx := newOwnershipEngine(t)
	c := publish("npm-internal", "@web/new-lib")
	k, _, _ := o.keyOf(idx, c)
	ciOwner := Owner{Owner: "ci:gitlab-internal:repo:4711", ciIssuerID: "issuer-1", ciRepositoryID: "4711"}
	web := Owner{Owner: "group:team-web", principalID: idWeb}
	reserved := &reservation{pattern: "@web/*", owners: []Owner{{Owner: "group:team-mobile", principalID: "group-team-mobile"}}}
	first, next := OwnershipWrite{Publish: true, FirstVersion: true}, OwnershipWrite{Publish: true}
	ci := Subject{Kind: principal.KindCI, Name: "gitlab-internal/acme", Mappings: []string{"ci:gitlab-internal/acme"}, CI: &claims.Frozen{
		Issuer: "gitlab-internal", IssuerID: "issuer-1", RepositoryID: "4712", Mappings: []string{"ci:gitlab-internal/acme"}, AuthzEpoch: 1 << 40,
		Contributions: []claims.FrozenMapping{{Ref: "ci:gitlab-internal/acme", Inline: []claims.InlineGrant{{
			Repositories: []string{"it/npm-internal"}, Packages: &claims.PatternSet{Include: []string{"@web/*"}},
			Actions: []claims.Action{claims.Read, claims.Deploy}, Ownership: claims.OwnershipBindProject,
		}}}},
	}}
	for _, tc := range []struct {
		name    string
		sub     Subject
		state   string
		owners  []Owner
		res     *reservation
		w       OwnershipWrite
		verdict string
		result  string
		source  string
	}{
		{"a CI token of another project: the owners of 4711 refuse it", ci, StateClaimed, []Owner{ciOwner}, nil, next, PublishNotOwner, ResultDeny, ""},
		{"an owner through its group", aliceSub, StateClaimed, []Owner{web}, nil, next, PublishOwner, ResultAllow, SourceKindOwnership},
		{"a reservation of others", aliceSub, StateUnclaimed, nil, reserved, first, PublishNotOwner, ResultDeny, ""},
		{"manage passes the reservation", carolSub, StateUnclaimed, nil, reserved, first, PublishManage, ResultAllow, SourceKindPolicy},
		{"a free name", aliceSub, StateUnclaimed, nil, nil, first, PublishFree, ResultAllow, ""},
		{"content:bypass", adminSub, StateClaimed, []Owner{ciOwner}, nil, next, PublishBypass, ResultAllow, SourceKindSystemRole},
	} {
		t.Run("R-AUTHZ-024 "+tc.name, func(t *testing.T) {
			chk := o.decide(OwnershipCheck{
				Applies: true, State: tc.state, Owners: tc.owners, reservation: tc.res, key: k, write: tc.w,
				facts: o.factsOf(idx, tc.sub, k, c), sub: tc.sub, c: c, epoch: idx.Epoch(),
			})
			s := ownershipStepOf(chk, !tc.w.FirstVersion, asked{})
			if s.Ownership.Verdict != tc.verdict || s.Result != tc.result || (tc.source != "" && !hasSource(&s, tc.source, "", "")) {
				t.Fatalf("step %+v, ownership %+v", s, s.Ownership)
			}
			if d := refusalOf(chk); (d != nil) != (tc.result == ResultDeny) || (d != nil && d.Reason != ReasonOwnership) {
				t.Fatalf("refusal %+v", d)
			}
			if tc.res != nil && (s.Ownership.Reservation == nil || s.Ownership.Reservation.Pattern != "@web/*") {
				t.Fatalf("reservation %+v", s.Ownership.Reservation)
			}
		})
	}

	t.Run("R-AUTHZ-024 a mapping without a job's token publishes what a project it admits owns, on that project's job", func(t *testing.T) {
		mapping := ci
		mapping.CI = &claims.Frozen{Mappings: ci.CI.Mappings, AuthzEpoch: 1 << 40, Contributions: ci.CI.Contributions}
		admits := func(project string) *jobOrigin {
			match, err := claims.ParseCondition([]byte(`{"claim": "project_id", "equals": "` + project + `"}`))
			if err != nil {
				t.Fatal(err)
			}
			return &jobOrigin{issuerID: "issuer-1", project: claims.ClaimRef{"project_id"}, match: match}
		}
		ofProject := &reservation{pattern: "@web/*", owners: []Owner{ciOwner}}
		for _, tc := range []struct {
			name            string
			state           string
			owners          []Owner
			res             *reservation
			w               OwnershipWrite
			origin          *jobOrigin
			verdict, result string
		}{
			{"the owning project is admitted", StateClaimed, []Owner{ciOwner, web}, nil, next, admits("4711"), PublishOwner, ResultConditional},
			{"another project alone is admitted", StateClaimed, []Owner{ciOwner}, nil, next, admits("4712"), PublishNotOwner, ResultDeny},
			{"no project among the owners", StateClaimed, []Owner{web}, nil, next, admits("4711"), PublishNotOwner, ResultDeny},
			{"a new name under the project's reservation", StateUnclaimed, nil, ofProject, first, admits("4711"), PublishOwner, ResultConditional},
			{"versions without a claim under it", StateUnclaimed, nil, ofProject, next, admits("4711"), PublishNotOwner, ResultDeny},
		} {
			chk := o.decide(OwnershipCheck{
				Applies: true, State: tc.state, Owners: tc.owners, reservation: tc.res, key: k, write: tc.w,
				facts: o.factsOf(idx, mapping, k, c), sub: mapping, c: c, epoch: idx.Epoch(),
			})
			s := ownershipStepOf(chk, !tc.w.FirstVersion, asked{full: true, mapping: &claims.Spec{}, origin: tc.origin})
			if s.Ownership.Verdict != tc.verdict || s.Result != tc.result || strings.Contains(s.Detail, "ci:gitlab-internal:repo:4711") != (tc.verdict == PublishOwner) {
				t.Errorf("%s: %s, %s: %s", tc.name, s.Ownership.Verdict, s.Result, s.Detail)
			}
		}
	})

	t.Run("R-AUTHZ-024 the owners are named only to a caller who may read the package", func(t *testing.T) {
		chk := o.decide(OwnershipCheck{
			Applies: true, State: StateClaimed, Owners: []Owner{web}, reservation: reserved, key: k, write: next,
			facts: o.factsOf(idx, malloSub, k, c), sub: malloSub, c: c, epoch: idx.Epoch(),
		})
		step := func() ExplainStep { return ownershipStepOf(chk, true, asked{}) }
		for _, tc := range []struct {
			who    Subject
			in     asked
			hidden bool
		}{{malloSub, asked{self: true}, true}, {bobSub, asked{self: true}, false}, {malloSub, asked{full: true}, false}} {
			x := Explanation{Coordinate: ExplainCoordinate{Repository: qr("npm-internal"), Package: "@web/new-lib"}}
			o.e.finish(idx, &x, tc.who, tc.in, []actionTrace{{action: Deploy, c: c, d: chk.Decision, steps: []ExplainStep{step()}}})
			own := x.Steps[0].Ownership
			if own.OwnersHidden != tc.hidden || (own.Owners == nil) != tc.hidden || (own.Reservation.Owners == nil) != tc.hidden {
				t.Fatalf("%s %+v: ownership %+v", tc.who.Name, tc.in, own)
			}
		}
		narrow := tokenScop(bobSub, scope.Scope{Repositories: []scope.Grant{{
			Repositories: []string{"it/npm-internal"}, Packages: scope.Patterns{Include: []string{"@web/*"}}, Actions: []string{"read", "deploy"},
		}}})
		for spelling, hidden := range map[string]bool{"@web/NewLib": false, "@secret/new-lib": true} {
			other := o.decide(OwnershipCheck{
				Applies: true, State: StateUnclaimed, reservation: &reservation{spelling: spelling, owners: []Owner{web}}, key: k, write: first,
				facts: o.factsOf(idx, narrow, k, c), sub: narrow, c: c, epoch: idx.Epoch(),
			})
			x := Explanation{Coordinate: ExplainCoordinate{Repository: qr("npm-internal"), Package: "@web/new-lib"}}
			o.e.finish(idx, &x, narrow, asked{self: true}, []actionTrace{{action: Deploy, c: c, d: other.Decision, steps: []ExplainStep{ownershipStepOf(other, false, asked{})}}})
			if own := x.Steps[0].Ownership; own.State != StateClaimed || own.OwnersHidden != hidden {
				t.Errorf("another spelling %s: ownership %+v, want its owners hidden %t", spelling, own, hidden)
			}
		}
	})
}

// TestR_AUTHZ_024_ExplainSources: the sources and subjects a decision has no words for. The repository's own service account
// (account it/npm-internal/ci); a CI token's inline grant by its ordinal with its ownership mode; a CI mapping without a token, whose
// templated grant is a conditional source; a group as what its membership gives; a disabled user and a revoked or expired token
// answer 401 with the one step that says why; a remote's populate step. Unit tier, the fixture and a fake resolver, < 50 ms.
func TestR_AUTHZ_024_ExplainSources(t *testing.T) {
	o, idx := explained(t)
	past := time.Now().Add(-time.Hour)
	who := &fakeWho{t: t, principals: map[string]Who{
		"sa:it/npm-internal/ci": {Kind: principal.KindServiceAccount, ID: idRepoBot, Name: "it/npm-internal/ci", Active: true},
		"group:team-web":        {Kind: principal.KindGroup, ID: idWeb, Name: "team-web", Active: true},
		"user:dave":             {Kind: principal.KindUser, ID: "user-dave", Name: "dave", Active: false},
	}, tokens: map[string]Who{
		"tok-revoked": {Kind: principal.KindUser, ID: idBob, Name: "bob", Active: true, Token: &WhoToken{ID: "tok-revoked", Type: "pat", Revoked: true}},
		"tok-expired": {Kind: principal.KindUser, ID: idBob, Name: "bob", Active: true, Token: &WhoToken{ID: "tok-expired", Type: "pat", ExpiresAt: &past, Scope: scope.Scope{Inherit: true}}},
		"tok-ci": {Kind: principal.KindCI, ID: idMapAcm, Name: "gitlab-internal/acme", Active: true, Token: &WhoToken{ID: "tok-ci", Type: "cit", CI: &claims.Frozen{
			Issuer: "gitlab-internal", IssuerID: "issuer-1", RepositoryID: "4712", Mappings: []string{"ci:gitlab-internal/acme"}, AuthzEpoch: 1 << 40,
			Contributions: []claims.FrozenMapping{{Ref: "ci:gitlab-internal/acme", Inline: []claims.InlineGrant{
				{Repositories: []string{"it/npm-loose"}, Actions: []claims.Action{claims.Read}},
				{Repositories: []string{"it/npm-loose"}, Packages: &claims.PatternSet{Include: []string{"@acme/*"}}, Actions: []claims.Action{claims.Deploy}, Ownership: claims.OwnershipBindProject},
			}}},
		}}},
	}}
	ask := func(eq ExplainQuery) Explanation { return explainOf(t, o, idx, auditSub, eq, who) }

	t.Run("the repository's own service account", func(t *testing.T) {
		x := ask(ExplainQuery{Principal: "sa:it/npm-internal/ci", Repository: qr("npm-loose"), Actions: []Action{Read}})
		if x.Decision.Outcome == Allow {
			t.Fatal("an account reaches no other repository")
		}
		x = ask(ExplainQuery{Principal: "sa:it/npm-internal/ci", Repository: qr("npm-internal"), Package: "@x/y", Actions: []Action{Read}})
		if g := stepOf(x, CheckGrant, Read); !hasSource(g, SourceKindAccount, "it/npm-internal/ci", "") || x.Subject.Principal != "sa:it/npm-internal/ci" {
			t.Fatalf("grant %+v, subject %+v", g, x.Subject)
		}
	})

	t.Run("a CI token: its inline grant by ordinal and ownership mode, its project identity", func(t *testing.T) {
		x := ask(ExplainQuery{TokenID: "tok-ci", Repository: qr("npm-loose"), Package: "@acme/tools", Actions: []Action{Deploy}})
		g := stepOf(x, CheckGrant, Deploy)
		if g == nil || len(g.Sources) != 1 || g.Sources[0].Kind != SourceKindCIInline || *g.Sources[0].Ordinal != 1 ||
			g.Sources[0].Ownership != string(claims.OwnershipBindProject) || g.Sources[0].Via != "ci:gitlab-internal/acme" {
			t.Fatalf("grant %+v", g)
		}
		if x.Subject.ProjectIdentity != "ci:gitlab-internal:repo:4712" || x.Subject.Token == nil || x.Subject.Token.ID != "tok-ci" {
			t.Fatalf("subject %+v", x.Subject)
		}
		if s := stepOf(ask(ExplainQuery{TokenID: "tok-ci", Repository: qr("npm-loose"), Actions: []Action{Manage}}), CheckCICaps, Manage); s == nil {
			t.Fatal("a CI token never holds manage, and the step says so")
		}
	})

	t.Run("a CI mapping without a token: a templated grant is conditional", func(t *testing.T) {
		in := asked{mapping: &claims.Spec{Inline: []claims.InlineGrant{
			{Repositories: []string{"it/npm-loose"}, Packages: &claims.PatternSet{Include: []string{"@acme/{{ project_path | segment -1 }}"}}, Actions: []claims.Action{claims.Deploy}},
		}}}
		at := actionTrace{action: Deploy, c: write("npm-loose", "@acme/ui", "", Deploy), d: Decision{Outcome: DenyVisible, Reason: ReasonNoGrant}, steps: []ExplainStep{{Check: CheckGrant, Action: Deploy, Result: ResultDeny, Reason: ReasonNoGrant}}}
		o.e.conditionalGrants(idx.repo(qr("npm-loose")), in, &at)
		s := at.steps[0]
		if s.Result != ResultConditional || len(s.Sources) != 1 || !s.Sources[0].Conditional || !slices.Contains(s.Sources[0].Template, "@acme/{{ project_path | segment -1 }}") {
			t.Fatalf("grant %+v", s)
		}
		x := Explanation{Coordinate: ExplainCoordinate{Repository: qr("npm-loose")}}
		o.e.finish(idx, &x, ciSub, in, []actionTrace{at})
		if !x.Conditional || x.Decision.Outcome == Allow {
			t.Fatalf("explanation %+v", x)
		}
	})

	t.Run("a group explains what its membership gives", func(t *testing.T) {
		x := ask(ExplainQuery{Principal: "group:team-web", Repository: qr("npm-internal"), Package: "@web/ui", Actions: []Action{Deploy}})
		if x.Decision.Outcome == DenyUnauthenticated || x.Subject.Kind != "group" || x.Subject.Principal != "group:team-web" || !x.Subject.Internal {
			t.Fatalf("subject %+v, decision %+v", x.Subject, x.Decision)
		}
		if g := stepOf(x, CheckGrant, Deploy); !hasSource(g, SourceKindPolicy, "team-web-publish", "group:team-web") {
			t.Fatalf("grant %+v", g)
		}
	})

	t.Run("no working credential: a disabled user, a revoked token, an expired token answer 401", func(t *testing.T) {
		for _, eq := range []ExplainQuery{
			{Principal: "user:dave", Repository: qr("npm-internal"), Actions: []Action{Read}},
			{TokenID: "tok-revoked", Repository: qr("npm-internal"), Actions: []Action{Read}},
			{TokenID: "tok-expired", Repository: qr("npm-internal"), Actions: []Action{Read}},
		} {
			x := ask(eq)
			if x.Status != 401 || x.Decision.Reason != ReasonUnauthenticated || len(x.Steps) != 1 || !x.Steps[0].Decides || x.Steps[0].Result != ResultDeny {
				t.Fatalf("%+v: %+v", eq, x)
			}
		}
	})

	t.Run("a read of a remote names its populate check, which decides nothing", func(t *testing.T) {
		x := explainOf(t, o, idx, bobSub, ExplainQuery{Repository: qr("npmjs"), Package: "left-pad", Actions: []Action{Read}}, nil)
		s := stepOf(x, CheckPopulate, Read)
		if s == nil || s.Decides || s.CacheFillAction != "read" || x.Decision.Outcome != Allow {
			t.Fatalf("populate %+v (%+v)", s, x.Steps)
		}
	})
}

// TestR_AUTHZ_024_ACIMappingIsExplainedWithTheGrantsAnExchangeFreezes: a CI mapping explained without a token holds what a job's token
// would. A project's mapping writes bare keys, read in its project; an instance's writes the project too. The source of an allowed
// deploy is the grant by its ordinal in the mapping, also behind a grant that renders from a job's claims. Unit tier, the fixture and
// a mapping's row, < 50 ms.
func TestR_AUTHZ_024_ACIMappingIsExplainedWithTheGrantsAnExchangeFreezes(t *testing.T) {
	o, idx := explained(t)
	grants := func(selectors ...string) claims.Spec {
		return claims.Spec{Inline: []claims.InlineGrant{{Repositories: selectors, Actions: []claims.Action{claims.Deploy}}}}
	}
	templated := grants("npm-loose")
	templated.Inline = append([]claims.InlineGrant{{
		Repositories: []string{"npm-loose"}, Packages: &claims.PatternSet{Include: []string{"@acme/{{ project_path | segment -1 }}"}},
		Actions: []claims.Action{claims.Deploy},
	}}, templated.Inline...)
	for _, tc := range []struct {
		name, project string
		spec          claims.Spec
		ordinal       int // of the one definite source; -1: the grants do not reach the repository
	}{
		{"a bare key in the project", "it", grants("npm-loose"), 0},
		{"@any in the project", "it", grants("@any"), 0},
		{"a key pattern in the project", "it", grants("npm-l*"), 0},
		{"behind a grant that renders from a job's claims", "it", templated, 1},
		{"a mapping of another project", "web", grants("npm-loose", "@any"), -1},
		{"an instance mapping that names the project", "", grants("it/npm-loose"), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stored, err := json.Marshal(tc.spec)
			if err != nil {
				t.Fatal(err)
			}
			row := q.AuthzExplainCIMappingRow{ID: "m-1", Tier: "system", Enabled: true, Grants: stored}
			if tc.project != "" {
				row.Tier, row.ProjectID, row.ProjectKey = "project:"+tc.project, "project-"+tc.project, tc.project
			}
			in := asked{full: true, who: &Who{Kind: principal.KindCI, ID: idMapAcm, Name: "gitlab-internal/acme", Active: true}}
			sub := in.who.subject("")
			frozenByMapping(&sub, &in, row)
			ats := o.e.traceActions(idx, sub, Coordinate{Repository: qr("npm-loose"), Package: "@acme/tools"}, []Action{Deploy})
			o.e.explainExtras(idx, sub, in, idx.repo(qr("npm-loose")), ats)
			var x Explanation
			o.e.finish(idx, &x, sub, in, ats)
			if (x.Decision.Outcome == Allow) != (tc.ordinal >= 0) {
				t.Fatalf("decision %+v, steps %+v", x.Decision, x.Steps)
			}
			var definite []int
			for _, s := range stepOf(x, CheckGrant, Deploy).Sources {
				if s.Kind == SourceKindCIInline && !s.Conditional {
					definite = append(definite, *s.Ordinal)
				}
			}
			if tc.ordinal < 0 && len(definite) != 0 || tc.ordinal >= 0 && !slices.Equal(definite, []int{tc.ordinal}) {
				t.Fatalf("the definite sources are the grants %v, want %d", definite, tc.ordinal)
			}
		})
	}
}

// TestR_AUTHZ_024_AGroupThatMarksItsMembersExternalIsExplainedForAnExternalMember: the explanation of `group:<name>` answers for a
// member as the member's own request is decided (Q-AUTHZ-451): a group whose switch marks its members external (R-AUTH-044) reads no
// repository of the level internal and its subject is not internal, while a group without the switch reads it. Unit tier, the fixture
// and a fake resolver, < 50 ms.
func TestR_AUTHZ_024_AGroupThatMarksItsMembersExternalIsExplainedForAnExternalMember(t *testing.T) {
	e := newTestEngine(t, explainFixture().levels("npm-loose", "internal", "internal"), func(o *Options) { o.Ceiling = exposureCeiling() })
	o, err := NewOwnership(OwnershipOptions{Engine: e})
	if err != nil {
		t.Fatal(err)
	}
	who := &fakeWho{t: t, principals: map[string]Who{
		"group:team-web":  {Kind: principal.KindGroup, ID: idWeb, Name: "team-web", Active: true},
		"group:suppliers": {Kind: principal.KindGroup, ID: "group-suppliers", Name: "suppliers", Active: true, External: true},
	}}
	for _, tc := range []struct {
		group    string
		internal bool
	}{{"group:team-web", true}, {"group:suppliers", false}} {
		x := explainOf(t, o, e.Index(), auditSub, ExplainQuery{Principal: tc.group, Repository: qr("npm-loose"), Actions: []Action{Read}}, who)
		if x.Subject.Internal != tc.internal || (x.Decision.Outcome == Allow) != tc.internal {
			t.Errorf("%s: subject internal %v, decision %+v; want internal and a read %v", tc.group, x.Subject.Internal, x.Decision, tc.internal)
		}
		s := stepOf(x, CheckLevel, Read)
		if s == nil || (s.Result == ResultAllow) != tc.internal {
			t.Errorf("%s: the level's step %+v", tc.group, s)
		}
	}
}

// TestR_AUTHZ_024_ExplainGate: who may ask about whom (Q-AUTHZ-401). Every signed-in caller explains itself and its own tokens (a
// narrowed token only itself); another principal needs policies:read and identities:read, refused before the reference is resolved;
// another's token needs tokens:read as well, and a caller without it gets the same 403 for a foreign token and for one that does not
// exist. A caller who explains itself on a repository it may not read gets the answer of a missing one, byte for byte. Unit tier, the
// fixture and a fake resolver, < 50 ms.
func TestR_AUTHZ_024_ExplainGate(t *testing.T) {
	o, idx := explained(t)
	mine := Who{Kind: principal.KindUser, ID: idAlice, Name: "alice", Active: true, Token: &WhoToken{ID: "tok-alice", Type: "pat", Scope: scope.Scope{Inherit: true}}}
	bobs := Who{Kind: principal.KindUser, ID: idBob, Name: "bob", Active: true, Token: &WhoToken{ID: "tok-bob", Type: "pat", Scope: scope.Scope{Inherit: true}}}
	tokens := &fakeWho{t: t, tokens: map[string]Who{"tok-alice": mine, "tok-bob": bobs}, principals: map[string]Who{"user:bob": {Kind: principal.KindUser, ID: idBob, Name: "bob", Active: true}}}
	q := func(eq ExplainQuery) ExplainQuery {
		eq.Repository, eq.Actions = qr("npm-loose"), []Action{Read}
		return eq
	}
	status := func(caller Subject, eq ExplainQuery, who WhoResolver) int {
		t.Helper()
		_, err := o.Explain(t.Context(), idx, caller, eq, who)
		if err == nil {
			return 200
		}
		e, _ := errs.As(err)
		return e.Status()
	}
	narrowed := tokenScop(aliceSub, scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/npm-loose"}, Actions: []string{"read"}}}})
	narrowed.TokenID = "tok-narrow"
	for _, tc := range []struct {
		name   string
		caller Subject
		eq     ExplainQuery
		who    WhoResolver
		want   int
	}{
		{"itself", aliceSub, q(ExplainQuery{}), nil, 200},
		{"no credential", anonSub, q(ExplainQuery{}), nil, 401},
		{"another principal without policies:read, never resolved", aliceSub, q(ExplainQuery{Principal: "user:bob"}), &fakeWho{t: t}, 403},
		{"another principal with policies:read and identities:read", auditSub, q(ExplainQuery{Principal: "user:bob"}), tokens, 200},
		{"a principal that does not exist", auditSub, q(ExplainQuery{Principal: "user:nobody"}), tokens, 422},
		{"authenticated is no principal", auditSub, q(ExplainQuery{Principal: "authenticated"}), tokens, 422},
		{"its own token", aliceSub, q(ExplainQuery{TokenID: "tok-alice"}), tokens, 200},
		{"another's token", aliceSub, q(ExplainQuery{TokenID: "tok-bob"}), tokens, 403},
		{"a token that does not exist, the same 403", aliceSub, q(ExplainQuery{TokenID: "tok-none"}), tokens, 403},
		{"a narrowed token asks about another of its owner's tokens", narrowed, q(ExplainQuery{TokenID: "tok-alice"}), tokens, 403},
		{"another's token with tokens:read", auditSub, q(ExplainQuery{TokenID: "tok-bob"}), tokens, 200},
		{"a token that does not exist, with tokens:read", auditSub, q(ExplainQuery{TokenID: "tok-none"}), tokens, 404},
		{"a principal and a token at once", auditSub, q(ExplainQuery{Principal: "user:bob", TokenID: "tok-bob"}), tokens, 422},
		{"an endpoint that is not configured", aliceSub, q(ExplainQuery{Endpoint: "nowhere"}), nil, 422},
		{"an action that is none", aliceSub, ExplainQuery{Repository: qr("npm-loose"), Actions: []Action{"publish"}}, nil, 422},
	} {
		t.Run("R-AUTHZ-024 "+tc.name, func(t *testing.T) {
			if got := status(tc.caller, tc.eq, tc.who); got != tc.want {
				t.Fatalf("status %d, want %d", got, tc.want)
			}
		})
	}

	t.Run("R-AUTHZ-016 a repository the caller may not read answers as a missing one", func(t *testing.T) {
		for _, acts := range [][]Action{{Read}, {Read, Deploy}, {Manage}} {
			hidden := explainOf(t, o, idx, malloSub, ExplainQuery{Repository: qr("npm-internal"), Package: "@web/ui", Actions: acts, Endpoint: "customers"}, nil)
			missing := explainOf(t, o, idx, malloSub, ExplainQuery{Repository: qr("npm-ghost"), Package: "@web/ui", Actions: acts, Endpoint: "customers"}, nil)
			missing.Coordinate.Repository = hidden.Coordinate.Repository
			if !reflect.DeepEqual(hidden, missing) {
				t.Fatalf("%v:\nhidden  %+v\nmissing %+v", acts, hidden, missing)
			}
			if hidden.Coordinate.Known || hidden.Subject.ProjectRole != nil || hidden.Decision.Reason == ReasonAllowGrant {
				t.Fatalf("%+v", hidden)
			}
		}
		x := explainOf(t, o, idx, malloSub, ExplainQuery{Repository: qr("npm-internal"), Path: "@web/ui/-/ui-1.0.0.tgz", PathPackage: "@web/ui", Actions: []Action{Read}}, nil)
		if x.Coordinate.Package != "" || x.Status != 404 || !strings.Contains(stepOf(x, CheckRepository, Read).Detail, "No repository") {
			t.Fatalf("a path's package is not named for a hidden repository: %+v", x)
		}
		if x := explainOf(t, o, idx, auditSub, ExplainQuery{Principal: "user:bob", Repository: qr("npm-internal"), Actions: []Action{Read}}, tokens); !x.Coordinate.Known {
			t.Fatal("a holder of policies:read explains every repository")
		}
	})
}

// TestR_AUTHZ_024_AnEndpointThatHidesARepositoryExplainsItAsMissing: on an endpoint with exposure rules a repository no rule exposes
// is explained as one that does not exist, whoever asks about whom and whatever endpoint the question names (Q-AUTHZ-472, R-EP-013,
// R-EP-014). The two answers are compared as wholes, the name asked apart, for a package the hidden repository's format spells
// another way and for a path its format gives a package. An endpoint without rules, and a repository a rule exposes, are explained as
// before. Unit tier, the fixture and a fake resolver, < 50 ms.
func TestR_AUTHZ_024_AnEndpointThatHidesARepositoryExplainsItAsMissing(t *testing.T) {
	e := newTestEngine(t, explainFixture().repo("nuget-internal", "local", "nuget", ""), func(o *Options) { o.Ceiling = exposureCeiling() })
	o, err := NewOwnership(OwnershipOptions{Engine: e})
	if err != nil {
		t.Fatal(err)
	}
	idx, inherit := e.Index(), scope.Scope{Inherit: true}
	bob := Who{Kind: principal.KindUser, ID: idBob, Name: "bob", Active: true}
	bobsToken, alicesToken := bob, Who{Kind: principal.KindUser, ID: idAlice, Name: "alice", Active: true, Groups: aliceSub.Groups}
	bobsToken.Token = &WhoToken{ID: "tok-bob", Type: "pat", Scope: inherit}
	alicesToken.Token = &WhoToken{ID: "tok-alice", Type: "pat", Scope: inherit}
	who := &fakeWho{t: t, principals: map[string]Who{"user:bob": bob}, tokens: map[string]Who{"tok-bob": bobsToken, "tok-alice": alicesToken}}

	for _, tc := range []struct {
		name   string
		caller Subject
		about  ExplainQuery
	}{
		{"a plain caller about itself", aliceSub, ExplainQuery{}},
		{"a plain caller about its own token", aliceSub, ExplainQuery{TokenID: "tok-alice"}},
		{"an administrator about itself", adminSub, ExplainQuery{}},
		{"a holder of policies:read and identities:read about another principal", auditSub, ExplainQuery{Principal: "user:bob"}},
		{"a holder of tokens:read about another's token", auditSub, ExplainQuery{TokenID: "tok-bob"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ask := func(endpoint, repo string, eq ExplainQuery) Explanation {
				t.Helper()
				eq.Principal, eq.TokenID, eq.Repository = tc.about.Principal, tc.about.TokenID, qr(repo)
				return explainOf(t, o, idx, onEP(tc.caller, endpoint), eq, who)
			}
			for _, named := range []string{"", "default", "partners", "customers"} {
				for _, eq := range []ExplainQuery{
					{Actions: []Action{Read}},
					{Actions: []Action{Read, Deploy}, Package: "Acme.Core"},
					{Actions: []Action{Deploy, Manage}, Path: "acme.core/1.0.0/acme.core.1.0.0.nupkg", PathPackage: "acme.core"},
				} {
					eq.Endpoint = named
					hidden := ask("customers", "nuget-internal", eq)
					// The API completes a path to its package only where the repository exists.
					eq.PathPackage = ""
					missing := ask("customers", "nuget-ghost", eq)
					missing.Coordinate.Repository = hidden.Coordinate.Repository
					if hidden.Coordinate.Known || !reflect.DeepEqual(hidden, missing) {
						t.Fatalf("endpoint %q, %+v:\nhidden  %+v\nmissing %+v", named, eq, hidden, missing)
					}
				}
			}
			for _, at := range []struct{ endpoint, repo string }{{"", "nuget-internal"}, {"partners", "nuget-internal"}, {"customers", "npm-internal"}} {
				if x := ask(at.endpoint, at.repo, ExplainQuery{Actions: []Action{Read}}); !x.Coordinate.Known || x.Coordinate.Format == "" {
					t.Fatalf("%s asked on the endpoint %q is explained as missing: %+v", at.repo, at.endpoint, x)
				}
			}
		})
	}
}

// TestR_AUTHZ_024_AnEndpointExplainsNoMoreOfAnExposedRepositoryThanItShows: inside a repository the endpoint exposes, a package or a path
// no rule exposes is explained with the exposure alone, whoever asks about whom and whatever endpoint the question names (Q-AUTHZ-472,
// R-EP-013): neither a grant nor the ownership is read, which the fixture has no database for. An exposed package, and every package
// on an endpoint without rules, are explained in full. Unit tier, the fixture and a fake resolver, < 50 ms.
func TestR_AUTHZ_024_AnEndpointExplainsNoMoreOfAnExposedRepositoryThanItShows(t *testing.T) {
	f := explainFixture().repo("npm-owned", "local", "npm", `{"local":{"packageOwnership":"enforce"}}`)
	f.policy(policyDef{name: "owned", selectors: []string{"npm-owned"}, entries: map[string][]string{idDevs: {"read", "deploy"}, idBob: {"read", "deploy"}}})
	f.exposure(ruleDef{endpoint: "customers", name: "sdk", repo: "npm-owned", dims: ruleDims{
		Packages: PatternLists{Include: []string{"@acme/sdk"}}, Versions: VersionLists{Range: ptr(">=2.0.0")},
	}})
	e := newTestEngine(t, f, func(o *Options) { o.Ceiling = exposureCeiling() })
	o, err := NewOwnership(OwnershipOptions{Engine: e})
	if err != nil {
		t.Fatal(err)
	}
	idx := e.Index()
	who := &fakeWho{t: t, principals: map[string]Who{"user:bob": {Kind: principal.KindUser, ID: idBob, Name: "bob", Active: true}}}

	for _, tc := range []struct {
		name   string
		caller Subject
		about  string
	}{
		{"a plain caller about itself", aliceSub, ""},
		{"an administrator about itself", adminSub, ""},
		{"a holder of policies:read and identities:read about another principal", auditSub, "user:bob"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, named := range []string{"", "default", "partners", "customers"} {
				for _, eq := range []ExplainQuery{
					{Package: "@pay/core"},
					{Path: "@pay/core/-/core-1.0.0.tgz", PathPackage: "@pay/core", PathVersion: "1.0.0"},
					{Path: "@acme/sdk/-/sdk-1.9.0.tgz", PathPackage: "@acme/sdk", PathVersion: "1.9.0"},
				} {
					eq.Principal, eq.Repository, eq.Endpoint, eq.Actions = tc.about, qr("npm-owned"), named, []Action{Read, Deploy, Manage}
					x := explainOf(t, o, idx, onEP(tc.caller, "customers"), eq, who)
					if !x.Coordinate.Known || x.Decision.Outcome != DenyHidden || x.Decision.Reason != ReasonExposure || x.Status != 404 || x.Conditional {
						t.Fatalf("endpoint %q, %+v: %+v", named, eq, x)
					}
					want := x.Steps[:1:1] // the principal's or the credential's
					for _, a := range eq.Actions {
						want = append(want, ExplainStep{
							Check: CheckExposure, Action: a, Result: ResultDeny, Decides: true, Reason: ReasonExposure,
							Detail: "The endpoint you ask on does not expose it.",
						})
					}
					if !reflect.DeepEqual(x.Steps, want) {
						t.Fatalf("endpoint %q, %+v:\nsteps %+v\nwant  %+v", named, eq, x.Steps, want)
					}
				}
			}
			ask := func(endpoint string, eq ExplainQuery) Explanation {
				t.Helper()
				eq.Principal, eq.Repository, eq.Actions = tc.about, qr("npm-owned"), []Action{Read}
				return explainOf(t, o, idx, onEP(tc.caller, endpoint), eq, who)
			}
			for _, x := range []Explanation{
				ask("customers", ExplainQuery{Package: "@acme/sdk"}),
				ask("customers", ExplainQuery{Path: "@acme/sdk/-/sdk-2.1.0.tgz", PathPackage: "@acme/sdk", PathVersion: "2.1.0"}),
				ask("partners", ExplainQuery{Package: "@pay/core"}),
				ask("", ExplainQuery{Package: "@pay/core"}),
			} {
				if x.Decision.Outcome != Allow || stepOf(x, CheckExposure, Read) != nil {
					t.Fatalf("%+v", x)
				}
			}
			// Such an endpoint takes no write: the ownership of a name is not read on it, whatever versions of the name it shows.
			eq := ExplainQuery{Principal: tc.about, Repository: qr("npm-owned"), Package: "@acme/sdk", Actions: []Action{Deploy}}
			x, err := o.Explain(t.Context(), idx, onEP(tc.caller, "customers"), eq, who)
			if err != nil {
				t.Fatal(err)
			}
			if s := stepOf(x, CheckOwnership, Deploy); s == nil || s.Result != ResultSkip || s.Ownership != nil || !strings.Contains(s.Detail, "takes no write") {
				t.Fatalf("the ownership on customers: %+v", x.Steps)
			}
			if _, err := o.Explain(t.Context(), idx, tc.caller, eq, who); err == nil || !strings.Contains(err.Error(), "transaction runner") {
				t.Fatalf("asked without an endpoint the ownership is read: %v", err)
			}
		})
	}
}

// TestR_AUTHZ_024_AnEndpointThatHidesADeploymentTargetDoesNotNameIt: a write on an exposed virtual repository is decided on its
// deployment target; where the endpoint the question is asked on does not show the package there, the answer keeps the decision and
// leaves out the target's name and every step decided on it. The step of the target then decides, conditional where a grant was. An endpoint that shows the package on the target names it. Unit tier, the fixture,
// < 50 ms.
func TestR_AUTHZ_024_AnEndpointThatHidesADeploymentTargetDoesNotNameIt(t *testing.T) {
	const hidden = "A write is decided on the deployment target, which this endpoint does not show."
	virtual := ruleDims{Packages: PatternLists{Include: []string{"@web/*"}}}
	explain := func(t *testing.T, caller Subject, target *ruleDims) (*Ownership, *Index, Explanation) {
		t.Helper()
		f := explainFixture().repo("npm-front", "virtual", "npm", `{"virtual":{"members":["npm-loose"],"deployTarget":"npm-loose"}}`)
		f.policy(policyDef{name: "front", selectors: []string{"npm-front"}, entries: map[string][]string{idDevs: {"read"}}})
		f.policy(policyDef{name: "npm-loose-writers", selectors: []string{"npm-loose"}, entries: map[string][]string{idAlice: {"deploy"}}})
		f.exposure(ruleDef{endpoint: "customers", name: "front", repo: "npm-front", dims: virtual})
		if target != nil {
			f.exposure(ruleDef{endpoint: "customers", name: "loose", repo: "npm-loose", dims: *target})
		}
		e := newTestEngine(t, f, func(o *Options) { o.Ceiling = exposureCeiling() })
		o, err := NewOwnership(OwnershipOptions{Engine: e})
		if err != nil {
			t.Fatal(err)
		}
		q := ExplainQuery{Repository: qr("npm-front"), Package: "@web/ui", Actions: []Action{Read, Deploy, Overwrite}}
		return o, e.Index(), explainOf(t, o, e.Index(), caller, q, nil)
	}
	names := func(x Explanation) bool { return strings.Contains(fmt.Sprintf("%+v", x.Steps), "npm-loose") }

	for _, tc := range []struct {
		name   string
		target *ruleDims
	}{
		{"no rule on the target", nil},
		{"a rule on the target that hides the package", &ruleDims{Packages: PatternLists{Include: []string{"@pay/*"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, x := explain(t, onEP(aliceSub, "customers"), tc.target)
			_, _, full := explain(t, aliceSub, tc.target)
			if names(x) || !names(full) {
				t.Fatalf("on customers %+v\nwithout an endpoint %+v", x.Steps, full.Steps)
			}
			if x.Status != full.Status || x.Decision.Outcome != full.Decision.Outcome || x.Decision.Reason != full.Decision.Reason {
				t.Fatalf("decision %+v, without an endpoint %+v", x.Decision, full.Decision)
			}
			deploy, overwrite := x.Steps[len(x.Steps)-3], x.Steps[len(x.Steps)-1]
			if deploy.Check != CheckDeployTarget || deploy.Action != Deploy || deploy.Result != ResultAllow || !deploy.Decides || deploy.Detail != hidden {
				t.Fatalf("deploy ends with %+v", deploy)
			}
			if overwrite.Check != CheckDeployTarget || overwrite.Result != ResultDeny || overwrite.Reason != ReasonNoGrant || !overwrite.Decides || overwrite.Detail != hidden {
				t.Fatalf("overwrite ends with %+v", overwrite)
			}
			if r := stepOf(x, CheckVirtualGate, Read); r == nil || !r.Decides {
				t.Fatalf("the read %+v", r)
			}
		})
	}

	t.Run("an endpoint that shows the package on the target names it", func(t *testing.T) {
		o, idx, x := explain(t, onEP(aliceSub, "customers"), &virtual)
		if s := stepOf(x, CheckDeployTarget, Deploy); s == nil || s.Repository != "it/npm-loose" || s.Decides || stepOf(x, CheckGrant, Deploy) == nil {
			t.Fatalf("steps %+v", x.Steps)
		}
		// Asked about the repository alone, the target is shown by its rule.
		x = explainOf(t, o, idx, onEP(aliceSub, "customers"), ExplainQuery{Repository: qr("npm-front"), Actions: []Action{Deploy}}, nil)
		if !names(x) {
			t.Fatalf("steps %+v", x.Steps)
		}
	})

	t.Run("a condition of the target stays without what it stands on", func(t *testing.T) {
		o, idx, _ := explain(t, onEP(aliceSub, "customers"), nil)
		c := Coordinate{Repository: qr("npm-front"), Package: "@web/ui"}
		for _, result := range []string{ResultDeny, ResultConditional} {
			at := actionTrace{action: Deploy, c: c, d: Decision{Outcome: DenyVisible, Reason: ReasonNoGrant}, steps: []ExplainStep{
				{Check: CheckVirtualGate, Action: Deploy, Result: ResultAllow},
				{Check: CheckDeployTarget, Action: Deploy, Result: ResultInfo, Repository: "it/npm-loose"},
				{Check: CheckGrant, Action: Deploy, Result: result, Repository: "it/npm-loose"},
				{Check: CheckShadowing, Action: Deploy, Result: ResultInfo},
			}}
			o.e.hideTarget(idx, onEP(aliceSub, "customers"), c, &at)
			want := ExplainStep{Check: CheckDeployTarget, Action: Deploy, Result: result, Reason: ReasonNoGrant, Exposure: ExposureHidden, Detail: hidden}
			if len(at.steps) != 2 || !reflect.DeepEqual(at.steps[1], want) {
				t.Fatalf("%s: %+v", result, at.steps)
			}
		}
	})
}
