//go:build integration

package bastion

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	npmdata "github.com/guided-traffic/quader/internal/formatdata/npm"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub/corpus"
)

// offered is what the anonymous answer of a version, which the builder renders, says of a repository: whether a client gets the version
// through it, and why not.
func (w *world) offered(name, version, repo string) string {
	w.t.Helper()
	a := w.api("GET", "/api/v1/packages/"+url.PathEscape(view.ID("npm", name))+"/versions/"+version, "", nil)
	var v struct {
		Repositories []struct {
			Key               string `json:"key"`
			Available         bool   `json:"available"`
			UnavailableReason string `json:"unavailableReason"`
		} `json:"repositories"`
	}
	if err := json.Unmarshal(a.Body, &v); a.Status != http.StatusOK || err != nil {
		w.t.Fatalf("%s %s: %d %v %s", name, version, a.Status, err, a.Body)
	}
	for _, r := range v.Repositories {
		switch {
		case r.Key != repo:
		case r.Available:
			return "available"
		default:
			return r.UnavailableReason
		}
	}
	return "not listed"
}

// theRulesOfARemoteReachTheCatalogue (R-BAS-105): a rule that stops delivering a stored version of a public remote changes the version's
// anonymous answer and the package's fingerprint, by which the next run renders it, though nothing of the package changed; its removal
// brings both back. A rule and a request of one name change that package's fingerprint and no other's, a rule of a section every package's of
// its repository. Two packages of the npm stub, two tarballs; no run of the builder.
func (w *world) theRulesOfARemoteReachTheCatalogue() {
	w.t.Helper()
	start := time.Now()
	var found []*corpus.Package
	for _, p := range corpus.Default().Packages {
		if !strings.HasPrefix(p.Name, "@") && len(p.Versions) < 30 && len(found) < 2 {
			found = append(found, p)
		}
	}
	p, other := found[0], found[1]
	version := p.Versions[0].Version
	for _, f := range [][2]string{{p.Name, version}, {other.Name, other.Versions[0].Version}} {
		if a := w.api("GET", "/api/npm/"+npmRemote+"/"+f[0]+"/-/"+corpus.TarballFile(f[0], f[1]), w.admin, nil); a.Status != http.StatusOK {
			w.t.Fatalf("%s %s: %d %s", f[0], f[1], a.Status, a.Body)
		}
	}
	content := func(name string) string { return w.st.CatalogueContent(w.t, "npm", name) }
	said := func(want string) {
		w.t.Helper()
		testenv.WaitFor(w.t, "the version's answer "+want, 10*time.Second, func() bool { return w.offered(p.Name, version, npmRemote) == want })
	}
	said("available")
	// A job describes each cached version after its fetch, which changes the package once more (R-NPM-050).
	testenv.WaitFor(w.t, "the two versions described", 30*time.Second, func() bool {
		return w.st.Number(`SELECT count(*) FROM npm_versions nv JOIN package_versions pv ON pv.id = nv.version_id
			JOIN packages pk ON pk.id = pv.package_id WHERE pk.name = ANY($1)`, []string{p.Name, other.Name}) == 2
	})
	w.st.WaitJobsOfKind(w.t, npmdata.DescribeJobKind)
	mine, others := content(p.Name), content(other.Name)
	changes := func(what string, both bool) {
		w.t.Helper()
		if content(p.Name) == mine || (content(other.Name) != others) != both {
			w.t.Errorf("R-BAS-105 %s: the package's fingerprint changed %t, the other package's %t", what, content(p.Name) != mine, content(other.Name) != others)
		}
	}
	put := func(r testenv.Rule) (remove func()) {
		id := w.st.MustPutDeliveryRule(w.main, w.admin, npmRemote, r)
		return func() {
			w.mustAPI("DELETE", "/api/v1/projects/"+testenv.DefaultProject+"/repositories/npm-remote/delivery-rules/"+id, http.StatusNoContent, nil)
		}
	}

	remove := put(testenv.VersionRule(p.Name, version, "block"))
	said("blocked")
	changes("a rule of one version", false)
	remove()
	said("available")
	if content(p.Name) != mine {
		w.t.Error("R-BAS-105 without the rule the package has another fingerprint than before it")
	}

	w.st.Exec(`INSERT INTO remote_delivery_requests (id, repo_id, name, state, askers)
		SELECT gen_random_uuid(), r.id, $2, 'open', 1 FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key || '/' || r.key = $1`,
		npmRemote, p.Name)
	changes("a request of one package", false)
	w.st.Exec(`DELETE FROM remote_delivery_requests WHERE name = $1`, p.Name)

	remove = put(testenv.SectionRule("no-such-*", "block"))
	changes("a rule of a section", true)
	remove()
	w.t.Logf("the rules reached the catalogue's fingerprints in %s", time.Since(start).Round(10*time.Millisecond))
}
