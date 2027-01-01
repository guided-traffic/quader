//go:build integration

package ansibleremote

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/ansiblestub"
	"github.com/guided-traffic/quader/test/ansiblestub/ansiblegen"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func roleNames(t *testing.T, doc map[string]any) []string {
	t.Helper()
	var out []string
	for _, v := range list(doc["results"]) {
		out = append(out, obj(v)["name"].(string))
	}
	return out
}

func TestR_ANS_020_ARoleIsInstalledByTranslationFromTheGitHubArchive(t *testing.T) {
	e := newEnv(t, options{})
	r := e.start(1)[0]
	repo := e.fresh()

	look := e.get(r, repo, "v1/roles/?owner__username=geerlingguy&name=pip")
	if look.Status != http.StatusOK {
		t.Fatalf("lookup: %d %s", look.Status, look.Body)
	}
	ld := look.JSON(t)
	role := obj(list(ld["results"])[0])
	if role["id"] != float64(16) || role["name"] != "pip" || role["url"] != baseURL+base(repo)+"v1/roles/16/" {
		t.Errorf("role = %v", role)
	}
	// The lookup names no GitHub repository: ansible-galaxy would download a version Quader's list lacks from it (Q-ANS-165).
	if _, named := role["github_user"]; named || role["github_repo"] != nil {
		t.Errorf("the lookup names the role's GitHub repository: %v", role)
	}
	// Only the owner and the name pass to the upstream: another parameter changes nothing and costs no request.
	e.get(r, repo, "v1/roles/?owner__username=geerlingguy&name=pip&page_size=1000&foo=bar")
	if got := e.stub.Counts().Query(http.MethodGet, "/api/v1/roles/", "owner__username=geerlingguy&name=pip"); got != 1 {
		t.Errorf("the stub saw the lookup %d times, want 1", got)
	}

	vs := e.get(r, repo, "v1/roles/16/versions/?page_size=50")
	if vs.Status != http.StatusOK {
		t.Fatalf("versions: %d %s", vs.Status, vs.Body)
	}
	vd := vs.JSON(t)
	if got := strings.Join(roleNames(t, vd), " "); got != "1.0.0 1.1.0 2.0.0" {
		t.Fatalf("versions = %s", got)
	}
	var url string
	for _, v := range list(vd["results"]) {
		if obj(v)["name"] == "2.0.0" {
			url = obj(v)["download_url"].(string)
		}
		if d := obj(v)["download_url"].(string); !strings.HasPrefix(d, baseURL+base(repo)+"v1/roles/archives/16/") {
			t.Errorf("download_url %q is not on the repository", d)
		}
	}

	// The archive comes from the GitHub stand-in through its redirect, once, whatever the number of installs.
	want, err := ansiblegen.Role(ansiblegen.RoleSpec{User: "geerlingguy", Repo: "ansible-role-pip", Tag: "2.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		a := e.get(r, repo, e.follow(repo, url))
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, want) {
			t.Fatalf("role archive: %d, %d bytes (want %d)", a.Status, len(a.Body), len(want))
		}
	}
	c := e.stub.Counts()
	if github, code := c.Requests(http.MethodGet, "/geerlingguy/ansible-role-pip/archive/2.0.0.tar.gz"), c.Requests(http.MethodGet, "/geerlingguy/ansible-role-pip/tar.gz/2.0.0"); github != 1 || code != 1 {
		t.Errorf("two installs made %d requests to the GitHub stand-in and %d to its redirect target, want 1 and 1", github, code)
	}
	if n := e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path = 'roles/16/2.0.0.tar.gz' AND trashed_at IS NULL`, e.repoID(repo)); n != 1 {
		t.Errorf("%d items for the role archive, want 1", n)
	}
}

func TestR_ANS_020_ARolesVersionListIsPagedAndAVersionOnAnUnlistedHostIsDropped(t *testing.T) {
	e := newEnv(t, options{})
	r := e.start(1)[0]
	repo := e.fresh()

	// 60 tags are two pages of 50, joined by next_link on the repository's address.
	if id := obj(list(e.get(r, repo, "v1/roles/?owner__username=many&name=tags").JSON(t)["results"])[0])["id"]; id != float64(18) {
		t.Fatalf("role id = %v", id)
	}
	p1 := e.get(r, repo, "v1/roles/18/versions/?page_size=50").JSON(t)
	next, _ := p1["next_link"].(string)
	if len(list(p1["results"])) != 50 || !strings.HasPrefix(next, baseURL+base(repo)+"v1/roles/18/versions/?") {
		t.Fatalf("first page: %d results, next_link %q", len(list(p1["results"])), next)
	}
	p2 := e.get(r, repo, e.follow(repo, next)).JSON(t)
	if len(list(p2["results"])) != 10 || p2["next_link"] != nil {
		t.Errorf("second page: %d results, next_link %v", len(list(p2["results"])), p2["next_link"])
	}

	// acme.rolex has a version on a host the repository does not list: it is not offered and not fetched, and the metric counts it.
	e.get(r, repo, "v1/roles/?owner__username=acme&name=rolex")
	vd := e.get(r, repo, "v1/roles/17/versions/?page_size=50").JSON(t)
	if got := strings.Join(roleNames(t, vd), " "); got != "1.0.0" {
		t.Errorf("versions of a role with a version on an unlisted host = %q, want 1.0.0 alone", got)
	}
	if a := e.get(r, repo, "v1/roles/archives/17/0.9.0.tar.gz"); a.Status != http.StatusNotFound {
		t.Errorf("the archive of the dropped version: %d", a.Status)
	}
	if n := e.stub.Counts().OnHost(ansiblestub.DefaultUnlistedHost); n != 0 {
		t.Errorf("the stub's unlisted host saw %d requests", n)
	}
	eventually(t, 10*time.Second, "the dropped-versions metric", func() bool {
		return strings.Contains(r.Metrics(t), `quader_ansible_role_versions_dropped_total{repo="`+project+`/`+repo+`"} 1`)
	})

	// A repository whose extra hosts do not hold the GitHub hosts offers no version of a GitHub role.
	e.get(r, rNoRoles, "v1/roles/?owner__username=geerlingguy&name=pip")
	vd = e.get(r, rNoRoles, "v1/roles/16/versions/?page_size=50").JSON(t)
	if len(list(vd["results"])) != 0 {
		t.Errorf("versions offered without a GitHub host: %v", roleNames(t, vd))
	}
}

func TestR_ANS_020_ALookupNeedsAnOwnerAndAName(t *testing.T) {
	e := newEnv(t, options{})
	r := e.start(1)[0]
	repo := e.fresh()
	for _, q := range []string{"", "?name=pip", "?owner__username=geerlingguy", "?owner__username=a/b&name=pip", "?owner__username=x&name=" + strings.Repeat("n", 65)} {
		a := e.get(r, repo, "v1/roles/"+q)
		if a.Status != http.StatusBadRequest || a.JSON(t)["default"] == nil {
			t.Errorf("lookup %q: %d %s", q, a.Status, a.Body)
		}
	}
	if a := e.get(r, repo, "v1/roles/archives/16/bad%20ref.tar.gz"); a.Status != http.StatusBadRequest {
		t.Errorf("a version name with a space: %d", a.Status)
	}
	if got := e.stub.Counts().Total(); got != 0 {
		t.Errorf("malformed requests made %d requests to the stub", got)
	}
}

func TestR_ANS_020_ARoleArchiveAnnouncesNoDigestAndARequiringRepositoryRefusesIt(t *testing.T) {
	e := newEnv(t, options{})
	r := e.start(1)[0]
	e.get(r, rRequire, "v1/roles/?owner__username=geerlingguy&name=pip")
	e.get(r, rRequire, "v1/roles/16/versions/")
	a := e.get(r, rRequire, "v1/roles/archives/16/2.0.0.tar.gz")
	if a.Status != http.StatusServiceUnavailable || !strings.Contains(string(a.Body), "digest") {
		t.Errorf("checksumPolicy require: %d %s", a.Status, a.Body)
	}
}

// TestR_ANS_020_ARemoteThatDeliversAllowedRolesAsksForThoseAlone: in mode onlyAllowed with a rule for role/16 the upstream is asked for that
// role by its number, once within the metadata period, and gets a lookup of its owner and name; a lookup of another name is answered with no
// role and does not reach the upstream (Q-ANS-30180). After the period the number is asked for again, once, and so it is under another
// address of the repository, whose numbers are its own (Q-REPO-206370). Integration, about 1 s beside the stack: two of the stub's roles, a
// few hundred bytes.
func TestR_ANS_020_ARemoteThatDeliversAllowedRolesAsksForThoseAlone(t *testing.T) {
	e := newEnv(t, options{})
	repo := e.fresh()
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{remote,delivery}', '{"mode":"onlyAllowed"}') WHERE key = $1`, repo)
	e.st.DeliveryRule(repo, testenv.PackageRule("role/16", "allow"))
	r := e.start(1)[0]
	const allowed, other = "owner__username=geerlingguy&name=pip", "owner__username=acme&name=rolex"
	step := func(what, query string, roles, byNumber int) {
		t.Helper()
		a := e.get(r, repo, "v1/roles/?"+query)
		if a.Status != http.StatusOK || len(list(a.JSON(t)["results"])) != roles {
			t.Errorf("%s: %d %s, want %d role", what, a.Status, a.Body, roles)
		}
		if n := e.requests("/api/v1/roles/16/"); n != byNumber {
			t.Errorf("%s: the stub was asked for the role by its number %d times, want %d", what, n, byNumber)
		}
	}
	step("another name", other, 0, 1)
	if n := e.requests("/api/v1/roles/"); n != 0 {
		t.Errorf("the stub saw %d lookups after another name, want none", n)
	}
	step("the allowed role", allowed, 1, 1)
	if a := e.get(r, repo, "v1/roles/16/versions/?page_size=50"); a.Status != http.StatusOK {
		t.Errorf("the versions of the allowed role: %d %s", a.Status, a.Body)
	}
	e.expire(repo)
	e.st.Exec(`UPDATE ansible_roles SET recorded_at = now() - interval '2 hours' WHERE repo_id = $1`, e.repoID(repo))
	step("another name after the period", other, 0, 2)
	step("another name again", other, 0, 2)
	c := e.stub.Counts()
	if all, sent := c.Requests(http.MethodGet, "/api/v1/roles/"), c.Query(http.MethodGet, "/api/v1/roles/", allowed); all != 1 || sent != 1 {
		t.Errorf("the stub saw %d lookups, %d of the allowed role; want 1 and 1", all, sent)
	}
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{remote,url}', to_jsonb(rtrim(config #>> '{remote,url}', '/'))),
		config_version = config_version + 1 WHERE key = $1`, repo) // another address, which the same stub answers
	r = e.start(1)[0] // reads the repository as it is now
	step("another name at another address", other, 0, 3)
	step("another name there again", other, 0, 3)
}

// TestR_ANS_020_ARemoteOfAnotherQuadersVirtualRepositoryServesItsRoles: the upstream answers as a virtual repository does, a role's id a
// text with its member's tag and the archives on its own origin, which the remote takes without a further host. The lookup keeps the id, the versions and the archive are asked under it, and
// the role is the package role/<id>, which a grant for the number alone does not name. Integration, under 1 s beside the stack: one archive
// of a few hundred bytes.
func TestR_ANS_020_ARemoteOfAnotherQuadersVirtualRepositoryServesItsRoles(t *testing.T) {
	e := newEnv(t, options{})
	const repo, tag, id = "ans-quader", "0123456789abcdef", "0123456789abcdef-16"
	if err := e.stub.SetMode(ansiblestub.Mode{MemberTag: tag}); err != nil {
		t.Fatal(err)
	}
	e.repo(repo, "verify-if-available")
	readers := map[string]string{}
	for name, pkg := range map[string]string{"by-number": "role/16", "by-id": "role/" + id} {
		who := e.st.User(name)
		e.st.Policy(name, []string{"read"}, []string{repo}, who)
		e.st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern) SELECT id, 'package', 'include', $2 FROM authz_policy WHERE name = $1`, name, pkg)
		readers[name] = e.st.Token(who, scope.Default())
	}
	r := e.start(1)[0]

	look := e.get(r, repo, "v1/roles/?owner__username=geerlingguy&name=pip")
	found := list(look.JSON(t)["results"])
	if look.Status != http.StatusOK || len(found) != 1 || obj(found[0])["id"] != id || obj(found[0])["url"] != baseURL+base(repo)+"v1/roles/"+id+"/" {
		t.Fatalf("lookup: %d %s", look.Status, look.Body)
	}
	versions := e.get(r, repo, "v1/roles/"+id+"/versions/?page_size=50")
	if got := strings.Join(roleNames(t, versions.JSON(t)), " "); versions.Status != http.StatusOK || got != "1.0.0 1.1.0 2.0.0" {
		t.Fatalf("versions: %d %s", versions.Status, versions.Body)
	}
	link, _ := obj(list(versions.JSON(t)["results"])[2])["download_url"].(string)
	want, err := ansiblegen.Role(ansiblegen.RoleSpec{User: "geerlingguy", Repo: "ansible-role-pip", Tag: "2.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if a := e.get(r, repo, e.follow(repo, link)); a.Status != http.StatusOK || !bytes.Equal(a.Body, want) {
			t.Fatalf("archive at %s: %d, %d bytes (want %d)", link, a.Status, len(a.Body), len(want))
		}
	}
	if n := e.requests("/api/v1/roles/archives/" + id + "/2.0.0.tar.gz"); n != 1 {
		t.Errorf("two installs made %d requests for the archive, want 1", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM packages p JOIN ansible_roles r ON r.repo_id = p.repo_id AND p.name = ('role/' || r.role_id) COLLATE "default"
		WHERE p.repo_id = $1 AND r.role_id = $2 AND r.owner = 'geerlingguy'`, e.repoID(repo), id); n != 1 {
		t.Errorf("%d packages with the facts of role/%s, want 1", n, id)
	}
	for name, want := range map[string]int{"by-number": http.StatusNotFound, "by-id": http.StatusOK} {
		if a := e.st.Do(r, http.MethodGet, base(repo)+"v1/roles/"+id+"/versions/?page_size=50", readers[name], nil); a.Status != want {
			t.Errorf("the versions for the caller %s: %d, want %d", name, a.Status, want)
		}
	}
	if a := e.get(r, repo, "v1/roles/"+tag+"-016/versions/"); a.Status != http.StatusBadRequest {
		t.Errorf("another spelling of the id: %d %s, want 400", a.Status, a.Body)
	}
}
