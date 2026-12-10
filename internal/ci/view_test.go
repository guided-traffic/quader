package ci

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The CI view's grouping and lists (R-CI-036) without PostgreSQL: the mappings and the newest exchanges come as rows, the
// grants from a fake of the index.

// fakeGrants answers every holder from a table by principal ID; the internal repositories are fixed.
type fakeGrants struct {
	by       map[string][]authz.HeldGrant
	internal []authz.RepositoryFact
	asked    int
}

func (f *fakeGrants) GrantsOf(hs []authz.GrantHolder) [][]authz.HeldGrant {
	f.asked++
	out := make([][]authz.HeldGrant, len(hs))
	for i, h := range hs {
		out[i] = f.by[h.PrincipalID]
	}
	return out
}

func (f *fakeGrants) RepositoriesAt(authz.Level) []authz.RepositoryFact { return f.internal }

func fact(name, class string, level authz.Level) authz.RepositoryFact {
	r, err := qname.ParseRepo(name)
	if err != nil {
		panic(err)
	}
	return authz.RepositoryFact{Name: r, Format: "npm", Class: repository.Class(class), Artifacts: level}
}

func held(kind authz.GrantSourceKind, policy string, acts authz.ActionSet, repos ...authz.RepositoryFact) authz.HeldGrant {
	return authz.HeldGrant{Kind: kind, Policy: policy, Actions: acts, Repositories: repos}
}

func lit(v string) json.RawMessage { b, _ := json.Marshal(v); return b }

func allOf(leaves ...claims.Node) claims.Node { return claims.Node{All: leaves} }

func eq(claim, v string) claims.Node { return claims.Node{Claim: claim, Equals: lit(v)} }

func in(claim string, vs ...string) claims.Node {
	n := claims.Node{Claim: claim}
	for _, v := range vs {
		n.In = append(n.In, lit(v))
	}
	return n
}

func viewMapping(issuerID, issuer, tier, name string, match claims.Node) Mapping {
	m := mappingOf(tier, 10, name, match, claims.Spec{})
	m.IssuerID, m.Issuer, m.PrincipalID = issuerID, issuer, "p-"+name
	return m
}

var (
	read        = authz.SetOf(authz.Read)
	readDeploy  = authz.SetOf(authz.Read, authz.Deploy)
	npmInternal = fact("web/npm-internal", "local", authz.LevelPrivate)
	npmAll      = fact("web/npm-all", "virtual", authz.LevelPrivate)
	npmShared   = fact("shop/npm-shared", "local", authz.LevelInternal)
)

// viewFixture: a GitLab issuer and a GitHub issuer; two GitLab mappings pin the same project and branch (one row), one pins
// the group, one a project's path, one nothing; the GitHub mapping pins a repository ID with in. The newest exchange names
// the GitLab project.
func viewFixture() (map[string]Issuer, []Mapping, []q.CiViewLastExchangesRow, *fakeGrants) {
	issuers := map[string]Issuer{
		"i-gl": {ID: "i-gl", Name: "gitlab-internal", Kind: KindGitLab},
		"i-gh": {ID: "i-gh", Name: "github-acme", Kind: KindGitHub, PublicIssuer: true},
	}
	ms := []Mapping{
		viewMapping("i-gl", "gitlab-internal", TierSystem, "web-main-read", allOf(eq("project_id", "4711"), eq("ref", "main"), eq("ref_protected", "true"))),
		viewMapping("i-gl", "gitlab-internal", "project:web", "web-main-deploy", allOf(eq("ref", "main"), eq("project_id", "4711"))),
		viewMapping("i-gl", "gitlab-internal", TierSystem, "acme-group-reads", allOf(eq("namespace_id", "88"), eq("ref_protected", "true"))),
		viewMapping("i-gl", "gitlab-internal", TierSystem, "by-path", allOf(eq("project_path", "acme/tools"))),
		viewMapping("i-gl", "gitlab-internal", TierSystem, "anything-protected", allOf(eq("ref_protected", "true"))),
		viewMapping("i-gh", "github-acme", TierSystem, "cli-release", allOf(in("repository_id", "901", "900"), eq("environment", "release"))),
	}
	last := []q.CiViewLastExchangesRow{
		{IssuerID: "i-gl", RepositoryID: "4711", IssuedUs: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC).UnixMicro(), RepositoryPath: "acme/portal/web"},
		{IssuerID: "i-gh", RepositoryID: "900", IssuedUs: time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC).UnixMicro(), RepositoryPath: "acme/cli"},
	}
	g := &fakeGrants{by: map[string][]authz.HeldGrant{
		"p-web-main-read":      {held(authz.SourcePolicy, "read-all", read, npmAll, npmInternal)},
		"p-web-main-deploy":    {held(authz.SourceInline, "", readDeploy, npmInternal, npmAll)},
		"p-acme-group-reads":   {held(authz.SourceGroup, "shared-readers", read|authz.SetOf(authz.Manage), npmShared)},
		"p-cli-release":        {held(authz.SourceInline, "", authz.SetOf(authz.Deploy), npmInternal)},
		"p-anything-protected": {{Kind: authz.SourceInline, Actions: readDeploy, Templated: true, Selectors: []string{"web/{{ project_path }}"}}},
	}, internal: []authz.RepositoryFact{npmShared, fact("shop/docs", "local", authz.LevelInternal)}}
	return issuers, ms, last, g
}

func keysOf(ps []Pipeline) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Issuer+":"+p.Pin.Kind+":"+pipelineLabel(p))
	}
	return out
}

// R-CI-036: mappings that pin the same repository, ref and environment of an issuer are one pipeline, whatever their
// tier and the order of their leaves; the pin is the repository ID, else the path, else the tenant, else none, and the
// newest exchange names a pipeline pinned by its ID.
func TestR_CI_036_MappingsGroupIntoThePipelinesTheyPin(t *testing.T) {
	issuers, ms, last, g := viewFixture()
	ps := buildPipelines(issuers, ms, last, g)
	if g.asked != 1 {
		t.Errorf("the index was asked %d times, want once for every mapping", g.asked)
	}
	byName := map[string]Pipeline{}
	for _, p := range ps {
		byName[pipelineLabel(p)] = p
	}
	web := byName["acme/portal/web"]
	if len(web.Mappings) != 2 || !slices.Equal(web.Ref, []string{"main"}) || web.Pin.Claim != "project_id" || web.LastExchange == nil {
		t.Fatalf("the web pipeline is %+v", web)
	}
	if !web.Writes {
		t.Error("the web pipeline deploys through its project mapping's inline grant")
	}
	// The virtual repository is read only, though the inline grant lists deploy (R-AUTHZ-009).
	if got := web.reach[npmAll.Name].actions; got != read {
		t.Errorf("web/npm-all = %v, want read", got.Strings())
	}
	if got := web.reach[npmInternal.Name].actions; got != readDeploy {
		t.Errorf("web/npm-internal = %v, want read, deploy", got.Strings())
	}
	group := byName["88"]
	if group.Pin.Kind != PinTenant || group.Writes || group.reach[npmShared.Name].actions != read {
		t.Errorf("the group pipeline is %+v (manage is never a CI token's)", group)
	}
	if p := byName["acme/tools"]; p.Pin.Kind != PinRepository || p.Pin.Claim != "project_path" || p.LastExchange != nil {
		t.Errorf("the path pipeline is %+v", p)
	}
	if p := byName[""]; p.Pin.Kind != PinNone || !p.Writes {
		t.Errorf("the unpinned pipeline is %+v (its templated grant deploys)", p)
	}
	cli := byName["900, 901"]
	if !slices.Equal(cli.Pin.Values, []string{"900", "901"}) || !slices.Equal(cli.Environment, []string{"release"}) || cli.LastExchange == nil {
		t.Errorf("the GitHub pipeline is %+v: one of two IDs exchanged, so it keeps its IDs as its name", cli)
	}
	if web.Mappings[0].Mapping.Unconfirmed != claims.Confirmed || cli.Mappings[0].Mapping.Unconfirmed != claims.Confirmed {
		t.Error("GitLab and GitHub confirm protection: no note of R-CI-032")
	}
}

// R-CI-036: the list is sorted by issuer, then repository pins before tenant pins before none, then by name; the filters
// narrow it, and a page continues after the sort key of the last row.
func TestR_CI_036_ThePipelineListSortsFiltersAndPages(t *testing.T) {
	issuers, ms, last, g := viewFixture()
	all := buildPipelines(issuers, ms, last, g)
	list := func(f ViewFilter) []Pipeline { return pipelinePage(all, f).Items }
	want := []string{
		"github-acme:repository:900, 901", "gitlab-internal:repository:acme/portal/web", "gitlab-internal:repository:acme/tools",
		"gitlab-internal:tenant:88", "gitlab-internal:none:",
	}
	if got := keysOf(list(ViewFilter{})); !slices.Equal(got, want) {
		t.Fatalf("order = %q, want %q", got, want)
	}
	for _, tc := range []struct {
		f    ViewFilter
		want []string
	}{
		{ViewFilter{Issuer: "github-acme"}, want[:1]},
		{ViewFilter{WritesOnly: true}, []string{want[0], want[1], want[4]}},
		{ViewFilter{Repository: "shop/npm-shared"}, want[3:4]},
		{ViewFilter{Project: "web"}, []string{want[0], want[1]}},
		{ViewFilter{Text: "SHARED-readers"}, want[3:4]},
		{ViewFilter{Text: "web/npm-all"}, want[1:2]},
	} {
		if got := keysOf(list(tc.f)); !slices.Equal(got, tc.want) {
			t.Errorf("%+v: %q, want %q", tc.f, got, tc.want)
		}
	}
	first := pipelinePage(all, ViewFilter{Limit: 2})
	if !first.More || !slices.Equal(keysOf(first.Items), want[:2]) {
		t.Fatalf("first page = %q, more %v", keysOf(first.Items), first.More)
	}
	next := pipelinePage(all, ViewFilter{Limit: 2, After: PipelineSortKey(first.Items[1])})
	third := pipelinePage(all, ViewFilter{Limit: 2, After: PipelineSortKey(next.Items[1])})
	if !slices.Equal(keysOf(next.Items), want[2:4]) || !next.More || !slices.Equal(keysOf(third.Items), want[4:]) || third.More {
		t.Errorf("pages = %q, %q", keysOf(next.Items), keysOf(third.Items))
	}
}

// R-CI-036: the view by repository lists each repository a pipeline reaches with the pipelines and their actions there, and
// the internal repositories every token of a private issuer reads (R-AUTHZ-030), except under writes only. Asked about the public
// issuer alone, or with every issuer public, it lists no internal repository for every token (Q-AUTHZ-268).
func TestR_CI_036_TheRepositoryListNamesThePipelinesAndEveryPrivateCIToken(t *testing.T) {
	issuers, ms, last, g := viewFixture()
	svc := &ViewService{o: ViewOptions{Grants: g}}
	rows := svc.repositoryRows(buildPipelines(issuers, ms, last, g), issuers, ViewFilter{})
	var names []string
	for _, r := range rows {
		names = append(names, r.Repository.Name.String())
	}
	if !slices.Equal(names, []string{"shop/docs", "shop/npm-shared", "web/npm-all", "web/npm-internal"}) {
		t.Fatalf("repositories = %q", names)
	}
	if !rows[0].EveryPrivateCIToken || rows[0].PipelineCount != 0 || !rows[1].EveryPrivateCIToken || rows[1].PipelineCount != 1 {
		t.Errorf("the internal rows are %+v and %+v", rows[0], rows[1])
	}
	if internal := rows[3]; internal.PipelineCount != 2 || internal.Actions != authz.SetOf(authz.Read, authz.Deploy) {
		t.Errorf("web/npm-internal = %+v", internal)
	}
	writes := svc.repositoryRows(buildPipelines(issuers, ms, last, g), issuers, ViewFilter{WritesOnly: true})
	if len(writes) != 1 || writes[0].Repository.Name != npmInternal.Name || writes[0].PipelineCount != 2 {
		t.Errorf("writes only = %+v", writes)
	}
	for name, f := range map[string]ViewFilter{"the public issuer": {Issuer: "github-acme"}, "every issuer public": {}} {
		is := issuers
		if f.Issuer == "" {
			is = map[string]Issuer{"i-gh": issuers["i-gh"]}
		}
		rows := svc.repositoryRows(buildPipelines(issuers, ms, last, g), is, f)
		if len(rows) == 0 {
			t.Errorf("%s: no repository", name)
		}
		for _, r := range rows {
			if r.EveryPrivateCIToken || r.PipelineCount == 0 {
				t.Errorf("%s: %s is listed for every token: %+v", name, r.Repository.Name, r)
			}
		}
	}
}

// R-CI-036, R-CI-038: the picker's labels name a pipeline before its newest exchange, a tenant's too; a pin without a label for
// every value keeps the exchange's path or its values.
func TestR_CI_036_ThePickersLabelsNameAPipeline(t *testing.T) {
	issuers, ms, last, g := viewFixture()
	ms[1].Labels = map[string]string{"4711": "acme/portal/web-picked"}
	ms[2].Labels = map[string]string{"88": "acme"}
	ms[5].Labels = map[string]string{"900": "acme/cli"} // 901 has none
	byKind := map[string][]string{}
	for _, p := range buildPipelines(issuers, ms, last, g) {
		byKind[p.Pin.Kind] = append(byKind[p.Pin.Kind], p.Name)
	}
	if !slices.Contains(byKind[PinRepository], "acme/portal/web-picked") || !slices.Contains(byKind[PinTenant], "acme") ||
		slices.Contains(byKind[PinRepository], "acme/cli") {
		t.Errorf("names %v", byKind)
	}
}

// R-CI-036, R-CI-039: the issuer's every-job mapping is a row of its own that heads its issuer's group, whatever its condition.
func TestR_CI_036_TheEveryJobMappingHeadsItsIssuersGroup(t *testing.T) {
	issuers, ms, last, g := viewFixture()
	every := viewMapping("i-gl", "gitlab-internal", TierEveryJob, EveryJobName, claims.Node{EveryJob: true})
	g.by[every.PrincipalID] = []authz.HeldGrant{held(authz.SourceInline, "", read, npmInternal)}
	all := buildPipelines(issuers, append(ms, every), last, g)
	got := keysOf(pipelinePage(all, ViewFilter{Issuer: "gitlab-internal"}).Items)
	if len(got) != 5 || got[0] != "gitlab-internal:every-job:" {
		t.Fatalf("order = %q, want the every-job row first", got)
	}
}
