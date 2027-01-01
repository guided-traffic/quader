//go:build integration

package terraformvirtual

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/membertag"
	"github.com/guided-traffic/quader/test/stubkit"
	"github.com/guided-traffic/quader/test/terraformstub"
)

// remoteModules runs the cases of a virtual repository whose remote member serves modules (R-TF-017, R-TF-020) in their order: tf-mods
// over tf-c and tf-modules, the stub as registry.terraform.io; tf-all, whose tf-remote reaches the stub on its own port. The first publish of the stub's module into tf-c is the first case's, and the merge's local version builds on it.
func (e *venv) remoteModules(t *testing.T) {
	t.Run("R-REPO-048 a first version of a module the remote member's upstream serves needs manage", e.shadowsRemote)
	t.Run("R-STOR-023 a restore of a module the remote member's upstream serves needs manage", e.restoreShadowsRemote)
	t.Run("R-STOR-023 a restore claims the name of the module it brings back", e.restoreClaims)
	t.Run("R-TF-020 the lists of a local and a remote member are merged, the local member's version first", e.localAndRemote)
	t.Run("R-TF-017 a version only the remote member has is its stored archive at the virtual repository's address", e.remoteArchive)
	t.Run("R-TF-017 no location of the remote member's upstream reaches the client", e.noLocationPassed)
	t.Run("R-TF-020 the archive comes from the member whose download answer named it, not from a later member's cache", e.answeringMember)
}

// upstreamAsked counts the stub's requests on registry.terraform.io for a path.
func (e *venv) upstreamAsked(path string) int {
	return e.stub.Counts().Sum(func(x stubkit.Entry) bool { return stubkit.HostName(x.Host) == modUpstream && x.Path == path })
}

// problemCode is the code of a problem answer.
func problemCode(body []byte) string {
	var p struct{ Code string }
	_ = json.Unmarshal(body, &p)
	return p.Code
}

// shadowsRemote: alice, a developer, publishes the stub's module through tf-mods; the shadowing check of the first version asks
// tf-modules' upstream once, stores nothing, and refuses with 403 shadows_remote_package naming tf-mods (Q-REPO-538 no longer applies to
// a module once the upstream's discovery names modules.v1). mia, a maintainer, publishes it: the check lets the holder of manage through
// and the commit records repository.remote_package_shadowed with the pair (tf-mods, tf-modules).
func (e *venv) shadowsRemote(t *testing.T) {
	tgz := fixture(t, "module.tar.gz")
	listPath := "/v1/modules/" + stubModule + "/versions"
	before := e.upstreamAsked(listPath)
	a := e.publish(e.alice, rMods, stubModule, "0.9.0", tgz)
	if a.Status != http.StatusForbidden || problemCode(a.Body) != "shadows_remote_package" ||
		!strings.Contains(string(a.Body), `"virtualRepositories":["`+project+`/`+rMods+`"]`) {
		t.Fatalf("a developer's first publish: %d %s, want 403 shadows_remote_package naming %s", a.Status, a.Body, rMods)
	}
	if n := e.upstreamAsked(listPath) - before; n != 1 {
		t.Errorf("the check asked the upstream's version list %d times, want one probe", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM remote_cache_entries c JOIN repositories r ON r.id = c.repo_id WHERE r.key = $1 AND c.path LIKE 'modules/%'`,
		rModules); n != 0 {
		t.Errorf("the probe stored %d entries of the module", n)
	}
	if status, vs := e.moduleVersions(t, rC, stubModule); status != http.StatusNotFound {
		t.Errorf("tf-c after the refusal: %d %v, want 404", status, vs)
	}

	if a := e.publish(e.mia, rMods, stubModule, "0.9.0", tgz); a.Status != http.StatusCreated {
		t.Fatalf("a maintainer's first publish: %d %s", a.Status, a.Body)
	}
	details := e.st.Text(`SELECT COALESCE(string_agg(details::text, ' '), '') FROM audit_event WHERE action = 'repository.remote_package_shadowed' AND repository = $1`,
		project+"/"+rC)
	if !strings.Contains(details, `"virtual": "`+project+`/`+rMods+`"`) || !strings.Contains(details, `"remote": "`+project+`/`+rModules+`"`) {
		t.Errorf("repository.remote_package_shadowed of tf-c: %q", details)
	}
}

// trash deletes a file or a folder of a repository into the trash can as mia and answers how a person restores it.
func (e *venv) trash(t *testing.T, repo, file string) func(token string) string {
	t.Helper()
	if a := e.st.Do(e.r, http.MethodDelete, "/files/"+project+"/"+repo+"/"+file, e.mia, nil); a.Status != http.StatusNoContent {
		t.Fatalf("the deletion of %s: %d %s", file, a.Status, a.Body)
	}
	return func(token string) string {
		t.Helper()
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", token,
			map[string]any{"source": map[string]string{"repository": project + "/" + repo, "path": file}})
		if a.Status != http.StatusOK {
			t.Fatalf("the restore of %s: %d %s", file, a.Status, a.Body)
		}
		return string(a.Body)
	}
}

// restoreShadowsRemote: tf-c's one version of the stub's module is restored from the trash can. The restore of alice, who holds deploy and
// delete and no manage, skips the archive with shadows_remote_package, as her first publish is refused; mia's brings the version back.
func (e *venv) restoreShadowsRemote(t *testing.T) {
	restore := e.trash(t, rC, "modules/"+stubModule+"/0.9.0/archive.tar.gz")
	if body := restore(e.alice); !strings.Contains(body, "shadows_remote_package") {
		t.Errorf("a developer's restore: %s, want shadows_remote_package", body)
	}
	if status, vs := e.moduleVersions(t, rC, stubModule); status != http.StatusNotFound {
		t.Fatalf("tf-c after the refused restore: %d %v, want 404", status, vs)
	}
	body := restore(e.mia)
	if status, vs := e.moduleVersions(t, rC, stubModule); status != http.StatusOK || !slices.Equal(vs, []string{"0.9.0"}) {
		t.Fatalf("tf-c after a maintainer's restore: %d %v, want 0.9.0: %s", status, vs, body)
	}
}

// restoreClaims: tf-claims claims its names by itself. The restore of its two versions of a module whose claim was removed, two entries of
// one name beside a remote member that does not serve it, claims the name once, and the listing shows the claim as an automatic one.
func (e *venv) restoreClaims(t *testing.T) {
	const mod = "acme/restored/aws"
	for _, ver := range []string{"1.0.0", "1.1.0"} {
		e.mustPublish(t, rClaims, mod, ver, fixture(t, "module.tar.gz"))
	}
	restore := e.trash(t, rClaims, "modules/"+mod)
	e.st.Exec(`DELETE FROM namespace_claims WHERE pattern = $1`, mod)
	body := restore(e.mia)
	if status, vs := e.moduleVersions(t, rClaims, mod); status != http.StatusOK || !slices.Equal(vs, []string{"1.1.0", "1.0.0"}) {
		t.Fatalf("tf-claims after the restore: %d %v, want both versions: %s", status, vs, body)
	}
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+rClaims+"/claims?include=auto", e.mia, nil)
	var got struct {
		Claims []struct{ Pattern, Source string }
	}
	if err := json.Unmarshal(a.Body, &got); err != nil || a.Status != http.StatusOK {
		t.Fatalf("the claims of tf-claims: %d %s", a.Status, a.Body)
	}
	if len(got.Claims) != 1 || got.Claims[0].Pattern != mod || got.Claims[0].Source != "auto" {
		t.Errorf("the claims after the restore: %+v, want %s as automatic: %s", got.Claims, mod, body)
	}
}

// localAndRemote: tf-c holds 0.9.0 and 1.0.0, the upstream 1.0.0 and 1.1.0. tf-mods lists the three, newest first; 1.0.0 is tf-c's,
// whose download answer names tf-mods' archive address and whose archive is tf-c's bytes, without asking the upstream for 1.0.0.
func (e *venv) localAndRemote(t *testing.T) {
	tgz := fixture(t, "module.tar.gz")
	if a := e.publish(e.mia, rC, stubModule, "1.0.0", tgz); a.Status != http.StatusCreated {
		t.Fatalf("publish 1.0.0 to tf-c: %d %s", a.Status, a.Body)
	}
	if status, vs := e.moduleVersions(t, rMods, stubModule); status != http.StatusOK || !slices.Equal(vs, []string{"1.1.0", "1.0.0", "0.9.0"}) {
		t.Fatalf("tf-mods' versions: %d %v, want [1.1.0 1.0.0 0.9.0]", status, vs)
	}
	d := e.get(e.carol, rMods, "v1/modules/"+stubModule+"/1.0.0/download")
	loc := d.Header.Get("X-Terraform-Get")
	if d.Status != http.StatusNoContent || !strings.Contains(loc, base(rMods)+"v1/modules/"+stubModule+"/1.0.0/archive.tar.gz?") {
		t.Fatalf("the download answer of 1.0.0: %d %q, want tf-mods' archive", d.Status, loc)
	}
	if a := e.fetchGranted(t, loc); a.Status != http.StatusOK || sum(a.Body) != sum(tgz) {
		t.Errorf("the archive of 1.0.0: %d, %d bytes, want tf-c's %d", a.Status, len(a.Body), len(tgz))
	}
	if n := e.upstreamAsked("/v1/modules/" + stubModule + "/1.0.0/download"); n != 0 {
		t.Errorf("the upstream was asked %d times for the download answer of 1.0.0, which tf-c holds", n)
	}
}

// remoteArchive: 1.1.0 is tf-modules' alone. Each of two download answers through tf-mods names tf-mods' own archive address with a grant
// of the reader's token, neither tf-modules' address nor GitHub's; through the grants, without a credential, both serve the archive
// without GitHub's top directory (main.tf at its root, Q-TF-61), the same bytes tf-modules serves addressed directly, fetched from the
// codeload route once.
func (e *venv) remoteArchive(t *testing.T) {
	codeload := e.stub.Counts().OfKind(terraformstub.KindCodeload, http.MethodGet)
	var bodies [][]byte
	for i := range 2 {
		d := e.get(e.carol, rMods, "v1/modules/"+stubModule+"/1.1.0/download")
		loc := d.Header.Get("X-Terraform-Get")
		u, err := url.Parse(loc)
		if d.Status != http.StatusNoContent || err != nil || u.Path != base(rMods)+"v1/modules/"+stubModule+"/1.1.0/archive.tar.gz" ||
			u.Query().Get("qdr_sig") == "" {
			t.Fatalf("download answer %d of 1.1.0: %d %q, want tf-mods' archive with a grant", i+1, d.Status, loc)
		}
		a := e.fetchGranted(t, loc)
		if a.Status != http.StatusOK || !firstEntry(a.Body, "main.tf") {
			t.Fatalf("the archive through grant %d: %d %.200s", i+1, a.Status, a.Body)
		}
		bodies = append(bodies, a.Body)
	}
	if n := e.stub.Counts().OfKind(terraformstub.KindCodeload, http.MethodGet) - codeload; n != 1 {
		t.Errorf("the codeload route was asked %d times for two downloads, want once", n)
	}
	direct := e.get(e.carol, rModules, "v1/modules/"+stubModule+"/1.1.0/download")
	if a := e.fetchGranted(t, direct.Header.Get("X-Terraform-Get")); a.Status != http.StatusOK || !bytes.Equal(a.Body, bodies[0]) ||
		!bytes.Equal(bodies[0], bodies[1]) {
		t.Errorf("tf-modules' own archive: %d, %d bytes; tf-mods served %d and %d bytes", a.Status, len(a.Body), len(bodies[0]), len(bodies[1]))
	}
}

// noLocationPassed: tf-all's local members hold no version of the stub's module, and tf-remote's upstream answers it with the stub's
// GitHub address on the stub's port, a Git repository over HTTPS on a host tf-remote may not reach. tf-all and tf-remote each answer
// their own archive address, never the upstream's location; tf-remote's archive answers 502 foreign_host_denied, and neither the stub's
// GitHub host nor its codeload host is asked (R-TF-017, R-TF-020, the owner's rule of 2026-12-15, Q-TF-100).
func (e *venv) noLocationPassed(t *testing.T) {
	before := e.stub.Counts().Sum(func(x stubkit.Entry) bool {
		h := stubkit.HostName(x.Host)
		return h == "github.com" || h == "codeload.github.com"
	})
	for _, repo := range []string{rVirtual, rRemote} {
		d := e.get(e.carol, repo, "v1/modules/"+stubModule+"/1.0.0/download")
		loc := d.Header.Get("X-Terraform-Get")
		if u, err := url.Parse(loc); d.Status != http.StatusNoContent || err != nil || u.Path != base(repo)+"v1/modules/"+stubModule+"/1.0.0/archive.tar.gz" {
			t.Fatalf("%s's download answer: %d %q, want its own archive address", repo, d.Status, loc)
		}
		if repo == rRemote {
			if a := e.fetchGranted(t, loc); a.Status != http.StatusBadGateway || problemCode(a.Body) != "foreign_host_denied" {
				t.Errorf("tf-remote's archive: %d %s, want 502 foreign_host_denied", a.Status, a.Body)
			}
		}
	}
	after := e.stub.Counts().Sum(func(x stubkit.Entry) bool {
		h := stubkit.HostName(x.Host)
		return h == "github.com" || h == "codeload.github.com"
	})
	if after != before {
		t.Errorf("the stub's GitHub and codeload hosts were asked %d times", after-before)
	}
}

// answeringMember (Q-TF-87): tf-twin lists tf-first before tf-modules, which holds 1.1.0's archive since remoteArchive and
// tf-first nothing. tf-first answers the download, so the archive address carries tf-first's tag; through the grant, tf-first fetches the archive
// from the codeload route and stores the version, where the engine's cache tier would have served tf-modules' copy. The address without
// its tag answers 404.
func (e *venv) answeringMember(t *testing.T) {
	held := func(repo string) int64 {
		return e.st.Number(`SELECT count(*) FROM tf_versions v JOIN repositories r ON r.id = v.repo_id WHERE r.key = $1 AND v.name = $2 AND v.version = '1.1.0'`,
			repo, stubModule)
	}
	if held(rFirst) != 0 || held(rModules) != 1 {
		t.Fatalf("before: tf-first holds %d, tf-modules %d rows of 1.1.0, want 0 and 1", held(rFirst), held(rModules))
	}
	codeload := e.stub.Counts().OfKind(terraformstub.KindCodeload, http.MethodGet)
	d := e.get(e.carol, rTwin, "v1/modules/"+stubModule+"/1.1.0/download")
	loc := d.Header.Get("X-Terraform-Get")
	u, err := url.Parse(loc)
	if d.Status != http.StatusNoContent || err != nil || u.Path != base(rTwin)+"v1/modules/"+stubModule+"/1.1.0/archive.tar.gz" ||
		u.Query().Get("qdr_member") != membertag.Of(e.st.Number(`SELECT id FROM repositories WHERE key = $1`, rFirst)) {
		t.Fatalf("tf-twin's download answer of 1.1.0: %d %q, want its archive with the tag of %s", d.Status, loc, rFirst)
	}
	if a := e.fetchGranted(t, loc); a.Status != http.StatusOK || !firstEntry(a.Body, "main.tf") {
		t.Fatalf("the archive: %d %.200s", a.Status, a.Body)
	}
	if n := e.stub.Counts().OfKind(terraformstub.KindCodeload, http.MethodGet) - codeload; n != 1 || held(rFirst) != 1 {
		t.Errorf("codeload asked %d times and tf-first holds %d rows of 1.1.0, want 1 and 1: the archive came from another member", n, held(rFirst))
	}
	q := u.Query()
	q.Del("qdr_member")
	u.RawQuery = q.Encode()
	if a := e.fetchGranted(t, u.String()); a.Status != http.StatusNotFound {
		t.Errorf("the archive address without its member: %d %.200s, want 404", a.Status, a.Body)
	}
}

// firstEntry reports whether b is a gzip-compressed tar archive whose first entry is name.
func firstEntry(b []byte, name string) bool {
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return false
	}
	h, err := tar.NewReader(gz).Next()
	return err == nil && h.Name == name
}
