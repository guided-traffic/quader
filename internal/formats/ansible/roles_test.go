package ansible

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/ansibletest"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

func hasCode(err error, code string) bool {
	e, ok := errs.As(err)
	return ok && e.Code == code
}

func roleFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "roles", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_ANS_056_TheFactsOfARoleAreReadFromTheLookup: the lookup the public Galaxy answered (testdata/roles) gives the owner, the name,
// the description, the tags, the GitHub repository, the commit and the upstream's download count; a role without a usable id, owner or
// name is left out, and the upstream's text is bounded.
func TestR_ANS_056_TheFactsOfARoleAreReadFromTheLookup(t *testing.T) {
	got, err := parseRoleFacts(roleFixture(t, "lookup.json"))
	if err != nil || len(got) != 1 {
		t.Fatalf("roles = %+v, %v", got, err)
	}
	r := got[0]
	if r.ID != "10923" || r.Owner != "geerlingguy" || r.Name != "docker" || r.Description != "Docker for Linux." ||
		r.GitHubUser != "geerlingguy" || r.GitHubRepo != "ansible-role-docker" || r.GitHubBranch != "master" ||
		r.Downloads != 30832123 || len(r.Commit) != 40 || r.Imported.IsZero() || len(r.Dependencies) != 0 {
		t.Errorf("role = %+v", r)
	}
	if want := []string{"web", "system", "containers", "docker", "orchestration", "compose", "server"}; !reflect.DeepEqual(r.Tags, want) {
		t.Errorf("tags = %v", r.Tags)
	}

	odd := `{"results":[
		{"id":"x","username":"a","name":"b"},
		{"id":7,"username":"a b","name":"c"},
		{"id":8,"summary_fields":{"namespace":{"name":"acme"},"tags":["ok",3,"","` + strings.Repeat("t", 65) + `"],
		 "dependencies":["acme.base",{"name":"acme.other"},7]},"name":"web","description":"` + strings.Repeat("d", 5000) + `",
		 "github_user":"acme\u0000","download_count":-3}
	]}`
	got, err = parseRoleFacts([]byte(odd))
	if err != nil || len(got) != 1 {
		t.Fatalf("roles of the odd lookup = %+v", got)
	}
	r = got[0]
	if r.Owner != "acme" || r.Name != "web" || len([]rune(r.Description)) != maxRoleDescription || r.GitHubUser != "" || r.Downloads != -1 ||
		!reflect.DeepEqual(r.Tags, []string{"ok"}) || !reflect.DeepEqual(r.Dependencies, []string{"acme.base", "acme.other"}) {
		t.Errorf("odd role = %+v", r)
	}
}

// TestR_ANS_056_TheREADMEIsTheContentsHTML: the content document gives the README as the upstream's HTML and the file's name; a role
// without one, a README above the bound and a document that is no object are told apart.
func TestR_ANS_056_TheREADMEIsTheContentsHTML(t *testing.T) {
	c, err := parseRoleContent(roleFixture(t, "content.json"))
	if err != nil || c.File != "README.md" || !strings.HasPrefix(c.HTML, "<h1>Ansible Role: Docker</h1>") {
		t.Errorf("content = %+v %v", c, err)
	}
	if c, err := parseRoleContent([]byte(`{"readme":"","readme_html":null}`)); err != nil || c.HTML != "" {
		t.Errorf("a role without a README: %+v %v", c, err)
	}
	huge, _ := json.Marshal(map[string]string{"readme_html": strings.Repeat("x", rows.MaxRoleReadmeBytes+1)}) //nolint:errcheck // a map of strings
	if _, err := parseRoleContent(huge); !hasCode(err, errs.CodeUpstreamItemTooLarge) {
		t.Errorf("a README above the bound: %v", err)
	}
	if _, err := parseRoleContent([]byte(`[]`)); errs.KindOf(err) != errs.UpstreamFailed {
		t.Errorf("a document that is no object: %v", err)
	}
}

// TestR_ARCH_028_ARolesTextIsStorable: U+0000 of a role's description and of its README becomes U+FFFD, and the README is measured as it is
// stored, since its column counts bytes. Unit, the bound of a README, microseconds.
func TestR_ARCH_028_ARolesTextIsStorable(t *testing.T) {
	got, err := parseRoleFacts([]byte(`{"results":[{"id":7,"username":"acme","name":"web","description":"a\u0000b"}]}`))
	if err != nil || len(got) != 1 || got[0].Description != "a\uFFFDb" {
		t.Errorf("facts = %+v", got)
	}
	readme := func(size int) []byte {
		return []byte(`{"readme":"README.md","readme_html":"\u0000` + strings.Repeat("x", size-len("\uFFFD")) + `"}`)
	}
	if c, err := parseRoleContent(readme(rows.MaxRoleReadmeBytes)); err != nil || len(c.HTML) != rows.MaxRoleReadmeBytes || !strings.HasPrefix(c.HTML, "\uFFFDx") {
		t.Errorf("a README at the bound: %d bytes, %v", len(c.HTML), err)
	}
	if _, err := parseRoleContent(readme(rows.MaxRoleReadmeBytes + 1)); !hasCode(err, errs.CodeUpstreamItemTooLarge) {
		t.Errorf("a README past the bound once it is cleaned: %v", err)
	}
}

// TestR_ANS_056_ARoleSearchPassesTheClientsWordsInTheirBounds: the parameters ansible-galaxy sends pass, the others are dropped, and a
// value outside its bound is 400.
func TestR_ANS_056_ARoleSearchPassesTheClientsWordsInTheirBounds(t *testing.T) {
	q, _ := url.ParseQuery("&autocomplete=docker&tags_autocomplete=web+db&page_size=1000&order_by=-download_count&foo=bar") //nolint:errcheck // a literal
	got, err := roleSearchParams(q)
	if err != nil || got.Encode() != "autocomplete=docker&page_size=1000&tags_autocomplete=web+db" {
		t.Errorf("params = %q %v", got.Encode(), err)
	}
	for _, bad := range []string{"page_size=1001", "page=0", "page=x", "autocomplete=" + strings.Repeat("a", 129), "username_autocomplete=a%00b"} {
		q, _ := url.ParseQuery(bad) //nolint:errcheck // a literal
		if _, err := roleSearchParams(q); errs.KindOf(err) != errs.Invalid {
			t.Errorf("%s: %v, want 400", bad, err)
		}
	}
}

// TestR_ANS_056_ARoleSearchAnswerKeepsWhatTheCallerMaySee: the answer the public Galaxy gave keeps the roles keep admits, each with its
// addresses on the repository and without a download_url, a github_user or a github_repo (R-ANS-020), the count less the roles left out,
// and its next link on the repository's search with the parameters that passed (the upstream's own is an http address of the Galaxy).
func TestR_ANS_056_ARoleSearchAnswerKeepsWhatTheCallerMaySee(t *testing.T) {
	const repo = "https://quader.example/api/ansible/p/remote/"
	doc := roleFixture(t, "search.json")
	params := url.Values{"autocomplete": {"docker"}, "page_size": {"3"}}
	out, err := renderRoleSearch(doc, repo, params, func(pkg string) bool { return pkg != "role/50" }, false)
	if err != nil {
		t.Fatal(err)
	}
	var page struct {
		Count   int              `json:"count"`
		Next    string           `json:"next"`
		Results []map[string]any `json:"results"`
	}
	if err := json.Unmarshal(out, &page); err != nil {
		t.Fatal(err)
	}
	if page.Count != 1589 || len(page.Results) != 1 || page.Results[0]["id"] != float64(57) {
		t.Fatalf("count %d, results %v", page.Count, page.Results)
	}
	if page.Results[0]["url"] != repo+"v1/roles/57/" || page.Results[0]["username"] != "0x646e78" {
		t.Errorf("hit = %v", page.Results[0])
	}
	for _, k := range []string{"download_url", "github_user", "github_repo"} {
		if v, ok := page.Results[0][k]; ok {
			t.Errorf("a hit names %s %v", k, v)
		}
	}
	if page.Next != repo+"v1/search/roles/?autocomplete=docker&page=2&page_size=3" {
		t.Errorf("next = %q", page.Next)
	}
	if strings.Contains(string(out), "galaxy.ansible.com/api/v1") {
		t.Errorf("the answer names an address of the upstream's API: %s", out)
	}
	// A page whose every hit is left out counts none: ansible-galaxy fails on hits it is promised and not given.
	out, err = renderRoleSearch(doc, repo, params, func(string) bool { return false }, false)
	if err != nil || !strings.Contains(string(out), `"count":0`) {
		t.Errorf("a page left empty: %s %v", out, err)
	}
	if _, err := renderRoleSearch([]byte(`[]`), repo, params, func(string) bool { return true }, false); errs.KindOf(err) != errs.UpstreamFailed {
		t.Errorf("an answer that is no object: %v", err)
	}
}

// TestR_ANS_056_ARolesPageShowsItsFacts: a version of a role is described by its facts; the GitHub repository is a link built from its
// names, never taken from the upstream as an address, and none is built from a name GitHub does not allow.
func TestR_ANS_056_ARolesPageShowsItsFacts(t *testing.T) {
	v := rows.RoleView{VersionID: 3, Package: "role/16", Role: rows.Role{
		ID: "16", Owner: "geerlingguy", Name: "pip", Description: "Pip.", GitHubUser: "geerlingguy", GitHubRepo: "ansible-role-pip",
		Tags: []string{"python"}, Dependencies: []string{"geerlingguy.repo-epel"}, Downloads: 12,
		Readme: rows.RoleReadme{State: rows.RoleReadmeAvailable, File: "README.md", HTML: "<h1>pip</h1>"},
	}}
	d := describeRole(v)
	role, _ := d.Metadata["role"].(map[string]any)
	if d.Description != "Pip." || !reflect.DeepEqual(d.Keywords, []string{"python"}) || !d.HasReadme || !d.ReadmeHTML || d.Readme != "<h1>pip</h1>" ||
		d.Metadata["repositoryUrl"] != "https://github.com/geerlingguy/ansible-role-pip" || role["packageName"] != "role/16" ||
		role["owner"] != "geerlingguy" || role["upstreamDownloads"] != int64(12) {
		t.Errorf("view = %+v", d)
	}
	for _, bad := range [][2]string{{"javascript:x", "r"}, {"a", "b/c"}, {"", "r"}, {"a", "-r"}, {"a b", "r"}} {
		if u := roleRepositoryURL(bad[0], bad[1]); u != "" {
			t.Errorf("%q %q: %q", bad[0], bad[1], u)
		}
	}
	v.Readme, v.Downloads = rows.RoleReadme{State: rows.RoleReadmeUnavailable, Reason: rows.DocReasonTooLarge}, -1
	d = describeRole(v)
	role, _ = d.Metadata["role"].(map[string]any)
	if d.HasReadme || role["readme"] != rows.RoleReadmeUnavailable || role["readmeReason"] != rows.DocReasonTooLarge || role["upstreamDownloads"] != nil {
		t.Errorf("a role whose README failed: %+v", d)
	}
}

// TestR_ANS_056_TheREADMEIsAskedForOncePerCommitOfARoleWithAPage: the README is queued only for a role whose package exists, once while
// it is queued, and again when the lookup names another commit than the one it was fetched for.
func TestR_ANS_056_TheREADMEIsAskedForOncePerCommitOfARoleWithAPage(t *testing.T) {
	ctx := context.Background()
	st := &ansibletest.Store{}
	role := rows.Role{ID: "16", Owner: "geerlingguy", Name: "pip", Commit: "aaa"}
	if err := st.PutRoles(ctx, nil, 1, "", []rows.Role{role}); err != nil {
		t.Fatal(err)
	}
	if err := queueRoleReadme(ctx, nil, st, 1, "16", true); err != nil || len(st.RoleJobs) != 0 {
		t.Fatalf("a role without a page: %v %v", st.RoleJobs, err)
	}
	st.MarkPackaged(1, "16")
	if err := queueRoleReadme(ctx, nil, st, 1, "16", false); err != nil || len(st.RoleJobs) != 0 {
		t.Fatalf("a repository that fetches no documentation: %v %v", st.RoleJobs, err)
	}
	for range 2 {
		if err := queueRoleReadme(ctx, nil, st, 1, "16", true); err != nil {
			t.Fatal(err)
		}
	}
	if len(st.RoleJobs) != 1 {
		t.Fatalf("jobs = %v, want one while it is queued", st.RoleJobs)
	}
	if err := st.SetRoleReadme(ctx, nil, 1, "16", rows.RoleReadme{State: rows.RoleReadmeAvailable, HTML: "<p>x</p>"}); err != nil {
		t.Fatal(err)
	}
	if err := queueRoleReadme(ctx, nil, st, 1, "16", true); err != nil || len(st.RoleJobs) != 1 {
		t.Fatalf("a README of the role's commit is asked for again: %v %v", st.RoleJobs, err)
	}
	role.Commit = "bbb"
	if err := st.PutRoles(ctx, nil, 1, "", []rows.Role{role}); err != nil {
		t.Fatal(err)
	}
	if err := queueRoleReadme(ctx, nil, st, 1, "16", true); err != nil || len(st.RoleJobs) != 2 {
		t.Errorf("another commit: %v %v", st.RoleJobs, err)
	}
}

// TestR_ANS_056_TheRoleContentIsAMetadataDocumentOfTheRolesPackage: the content document is classified as the role's metadata, is
// fetched from the v1 API's content address.
func TestR_ANS_056_TheRoleContentIsAMetadataDocumentOfTheRolesPackage(t *testing.T) {
	f := New()
	p := formats.Path{Path: RoleContentDocumentPath("16")}
	if info := f.Classify(p); info.Kind != formats.PathMetadata || info.Package != "role/16" {
		t.Errorf("Classify = %+v", info)
	}
	tg, err := parseTarget(p)
	if err != nil || tg.kind != kindRoleContent || tg.pkg() != "role/16" {
		t.Fatalf("target = %+v %v", tg, err)
	}
	root, _ := url.Parse("https://galaxy.example/api/") //nolint:errcheck // a literal
	u, err := upstreamURL(root, &discovery{v3: "v3/", v1: "v1/"}, tg, documentVariant)
	if err != nil || u.String() != "https://galaxy.example/api/v1/roles/16/content/" {
		t.Errorf("upstream = %v %v", u, err)
	}
}

// TestR_ANS_020_ARolesDocumentIsThatOfTheNumberAskedFor: the document of a role gives its facts; one of another number is refused, as is a
// body that is no role document, and words that are no role's give no facts. The role document the public Galaxy answered, microseconds.
func TestR_ANS_020_ARolesDocumentIsThatOfTheNumberAskedFor(t *testing.T) {
	doc := roleFixture(t, "role.json")
	if got, err := checkRoleDocument(doc, "10923"); err != nil || len(got) != 1 || got[0].ID != "10923" || got[0].Owner != "geerlingguy" || got[0].Name != "docker" {
		t.Errorf("the document of the role = %+v, %v", got, err)
	}
	if _, err := checkRoleDocument(doc, "16"); errs.KindOf(err) != errs.UpstreamFailed {
		t.Errorf("the document of another role: %v", err)
	}
	for _, bad := range []string{"[]", "{}", `{"id":"x"}`, "<html>"} {
		if _, err := checkRoleDocument([]byte(bad), "16"); errs.KindOf(err) != errs.UpstreamFailed {
			t.Errorf("%s: %v", bad, err)
		}
	}
	if read, err := fillRoleOfSize(t, maxRoleDocument+1); read || !hasCode(err, errs.CodeUpstreamItemTooLarge) {
		t.Errorf("a document above the bound: %v", err)
	}
	if got, err := checkRoleDocument([]byte(`{"id":16,"username":"a b","name":"c"}`), "16"); err != nil || len(got) != 0 {
		t.Errorf("words that are no role's = %+v, %v", got, err)
	}
}

// roleUpstream answers the stored documents of a role by path and variant.
type roleUpstream struct {
	galaxy
	docs  map[string]string
	hosts []string
}

func (u *roleUpstream) ExtraHosts() []string { return u.hosts }

func (u *roleUpstream) Document(_ context.Context, path, variant string) ([]byte, bool, error) {
	d, ok := u.docs[path+" "+variant]
	return []byte(d), ok, nil
}

// TestR_ANS_056_TheTabUpstreamListsARolesVersionsByTheNameTheRulesSee: the catalogue looks up "role/<id>" as the refusal of a rule
// names it, with the versions of every page of the role's list, newest first by their date; a download from the tab names the archive of
// the version. A version whose archive is neither on the upstream's origin nor on a host of the repository's extraHosts is neither listed
// nor probed (ADR-319, Q-ANS-56140). Two pages of two and three versions.
func TestR_ANS_056_TheTabUpstreamListsARolesVersionsByTheNameTheRulesSee(t *testing.T) {
	u := &roleUpstream{hosts: []string{"github.com"}, docs: map[string]string{
		"roles/16/versions.json page=1": `{"count":4,"next_link":"/api/v1/roles/16/versions/?page=2","results":[
			{"name":"1.0.0","download_url":"https://github.com/a/b/archive/1.0.0.tar.gz","commit_date":"2026-01-01T00:00:00Z"},
			{"name":"bad ref","download_url":"https://github.com/a/b/archive/x.tar.gz","commit_date":"2026-01-02T00:00:00Z"}]}`,
		"roles/16/versions.json page=2": `{"count":4,"next_link":null,"results":[
			{"name":"2.0.0","download_url":"https://github.com/a/b/archive/2.0.0.tar.gz","release_date":"2026-03-01T00:00:00Z"},
			{"name":"1.5.0","download_url":"https://galaxy.ansible.com/api/v1/roles/archives/16/1.5.0.tar.gz","release_date":"2026-02-01T00:00:00Z"},
			{"name":"3.0.0","download_url":"https://git.example.org/a/b/3.0.0.tar.gz","release_date":"2026-04-01T00:00:00Z"}]}`,
	}}
	info, err := (remoteAdapter{f: New()}).Package(context.Background(), u, "role/16", discover.VersionsRequest{Limit: 10})
	if err != nil || !info.Found || info.Name != "role/16" || len(info.Versions) != 3 || info.Versions[0].Version != "2.0.0" || info.Versions[1].Version != "1.5.0" {
		t.Fatalf("package = %+v %v", info, err)
	}
	p, ok, err := (remoteAdapter{}).VersionProbe(context.Background(), u, "role/16", "1.0.0")
	if err != nil || !ok || p.Name != "role/16" || len(p.Files) != 1 || p.Files[0].Path != "roles/16/1.0.0.tar.gz" {
		t.Errorf("probe = %+v %v %v", p, ok, err)
	}
	if _, ok, err := (remoteAdapter{}).VersionProbe(context.Background(), u, "role/16", "3.0.0"); err != nil || ok {
		t.Errorf("a version on a host the repository does not allow was probed: %v %v", ok, err)
	}
	if info, err := (remoteAdapter{}).Package(context.Background(), u, "role/17", discover.VersionsRequest{Limit: 10}); err != nil || info.Found {
		t.Errorf("a role the upstream does not have: %+v %v", info, err)
	}
}

// TestR_CUR_007_ALookupOfARolesNameFindsTheRole: Galaxy answers the version list of a collection it does not have empty; the name
// ansible-galaxy installs a role by, <owner>.<name>, is then looked up through the role lookup and answers the role's package with its
// versions, named as a person knows the role, geerlingguy.docker, with the role's own description (Q-CUR-293, Q-ANS-169). The role
// lookup the public Galaxy answered (testdata/roles); milliseconds, a few kilobytes.
func TestR_CUR_007_ALookupOfARolesNameFindsTheRole(t *testing.T) {
	u := &roleUpstream{hosts: []string{"github.com"}, docs: map[string]string{
		VersionsDocumentPath("geerlingguy", "docker") + " " + offsetVariant(0): `{"meta":{"count":0},"links":{},"data":[]}`,
		RoleLookupDocument + " owner=geerlingguy&name=docker":                  string(roleFixture(t, "lookup.json")),
		"roles/10923/versions.json page=1": `{"count":1,"next_link":null,"results":[
			{"name":"7.4.1","download_url":"https://github.com/a/b/archive/7.4.1.tar.gz","commit_date":"2026-01-01T00:00:00Z"}]}`,
	}}
	info, err := (remoteAdapter{f: New()}).Package(context.Background(), u, "geerlingguy.docker", discover.VersionsRequest{Limit: 10})
	if err != nil || !info.Found || info.Name != "role/10923" || info.DisplayName != "geerlingguy.docker" || len(info.Versions) != 1 ||
		info.Description != "Docker for Linux." {
		t.Fatalf("Package(geerlingguy.docker) = %+v, %v; want role/10923 named geerlingguy.docker with 7.4.1", info, err)
	}
	if info, err := (remoteAdapter{f: New()}).Package(context.Background(), u, "geerlingguy.absent", discover.VersionsRequest{Limit: 10}); err != nil || info.Found {
		t.Errorf("Package(geerlingguy.absent) = %+v, %v; want not found", info, err)
	}
}

// TestR_ANS_056_ARoleLookedUpByTheNameTheRulesSeeIsNamedAsAPersonKnowsIt: the package role/<id> a rule's refusal names reads the role's
// document of the API v1 at the address the API root announces, one request, and answers the role named <owner>.<name> as the Galaxy
// spells it, with its description (Q-ANS-169); a role document that does not answer leaves the versions without a display name, and
// words that are no role's never become one. The role document the public Galaxy answered (testdata/roles/role.json); milliseconds,
// a few kilobytes.
func TestR_ANS_056_ARoleLookedUpByTheNameTheRulesSeeIsNamedAsAPersonKnowsIt(t *testing.T) {
	const roleURL = "https://galaxy.ansible.com/api/v1/roles/10923/"
	versions := `{"count":1,"next_link":null,"results":[
		{"name":"8.0.1","download_url":"https://github.com/a/b/archive/8.0.1.tar.gz","commit_date":"2026-11-15T00:00:00Z"}]}`
	upstream := func(role *discover.Response) *roleUpstream {
		u := &roleUpstream{galaxy: galaxy{t: t, answers: map[string]discover.Response{}}, hosts: []string{"github.com"}, docs: map[string]string{
			RootDocument + " " + documentVariant: string(recordedGalaxy(t, "gal-root.json")),
			"roles/10923/versions.json page=1":   versions,
		}}
		if role != nil {
			u.answers[roleURL] = *role
		}
		return u
	}
	read := func(t *testing.T, u *roleUpstream) discover.PackageInfo {
		t.Helper()
		info, err := (remoteAdapter{f: New()}).Package(context.Background(), u, "role/10923", discover.VersionsRequest{Limit: 10})
		if err != nil || !info.Found || info.Name != "role/10923" || len(info.Versions) != 1 {
			t.Fatalf("Package(role/10923) = %+v, %v", info, err)
		}
		return info
	}
	t.Run("R-ANS-056 the role document names it", func(t *testing.T) {
		u := upstream(&discover.Response{Status: http.StatusOK, Body: roleFixture(t, "role.json")})
		if info := read(t, u); info.DisplayName != "geerlingguy.docker" || info.Description != "Docker for Linux." || !slices.Equal(u.asked, []string{roleURL}) {
			t.Errorf("display name %q, description %q, asked %v", info.DisplayName, info.Description, u.asked)
		}
	})
	t.Run("R-ANS-056 no role document: the versions without a name", func(t *testing.T) {
		if info := read(t, upstream(nil)); info.DisplayName != "" {
			t.Errorf("display name %q, want none", info.DisplayName)
		}
	})
	t.Run("R-ANS-056 words that are no role's are no name", func(t *testing.T) {
		body := []byte(`{"id":10923,"username":"geerling guy","name":"<docker>","description":"x"}`)
		if info := read(t, upstream(&discover.Response{Status: http.StatusOK, Body: body})); info.DisplayName != "" {
			t.Errorf("display name %q, want none", info.DisplayName)
		}
	})
}

// TestR_CUR_029_AnAnsibleLookupReadsAnsibleGalaxyAndGalaxysPage: what Galaxy's pages and a README show to copy reads as the collection
// or the role and the version it pins; a text of no such name is the shape error.
func TestR_CUR_029_AnAnsibleLookupReadsAnsibleGalaxyAndGalaxysPage(t *testing.T) {
	for _, c := range []struct{ in, name, version string }{
		{"Community.General", "community.general", ""},
		{"community.general:10.1.0", "community.general", "10.1.0"},
		{"ansible-galaxy collection install community.general", "community.general", ""},
		{"ansible-galaxy collection install 'community.general:==10.1.0' -p ./collections", "community.general", "10.1.0"},
		{"ansible-galaxy collection install community.general:>=10.0.0", "community.general", ""},
		{"ansible-galaxy role install geerlingguy.docker", "geerlingguy.docker", ""},
		{"ansible-galaxy install geerlingguy.docker,7.4.1", "geerlingguy.docker", "7.4.1"},
		{"https://galaxy.ansible.com/ui/repo/published/community/general/", "community.general", ""},
		{"https://galaxy.ansible.com/ui/standalone/roles/geerlingguy/docker/", "geerlingguy.docker", ""},
		{"dev-sec.ssh-hardening", "dev-sec.ssh-hardening", ""},
		{"role/16", "role/16", ""},
	} {
		got, err := (remoteAdapter{}).ReadLookup(nil, c.in)
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%q) = %+v, %v; want %s %q", c.in, got, err, c.name, c.version)
		}
	}
	for _, in := range []string{"community", "ansible-galaxy collection install", "community general"} {
		if _, err := (remoteAdapter{}).ReadLookup(nil, in); err == nil {
			t.Errorf("ReadLookup(%q) read a name; want the shape error", in)
		}
	}
}

// zeros is a document of zero bytes that notes whether it was read.
type zeros struct{ read bool }

func (z *zeros) ReadAt(p []byte, _ int64) (int, error) {
	z.read = true
	clear(p)
	return len(p), nil
}

// fillRoleOfSize fills the document of a role with size bytes and reports whether they were read.
func fillRoleOfSize(t *testing.T, size int64) (read bool, err error) {
	t.Helper()
	var doc zeros
	_, err = remoteAdapter{}.PrepareFill(t.Context(), formats.RemoteContext{}, formats.Path{Path: RoleDocumentPath("16")}, documentVariant, &doc, size)
	return doc.read, err
}
