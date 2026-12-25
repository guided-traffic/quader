//go:build integration

package npm

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// lookupPath is the build tool's lookup of a version in a repository of the project it (R-NPM-039).
func lookupPath(repo, name, version string) string {
	return "/api/v1/projects/it/repositories/" + repo + "/npm/packages/" + url.PathEscape(name) + "/versions/" + url.PathEscape(version)
}

// TestR_NPM_039_TheLookupAnswersTheChecksumsOfAVersion: on a replica of the role api, the lookup answers a local version with the
// digests, the size and the publisher of its tarball; through a virtual repository the member the tarball comes from, a local member
// before the remote's cache; a version the remote has not cached is not found, and the upstream is not asked. The caller needs read on
// the member: a repository it may not see and a member it may not read answer 404.
func TestR_NPM_039_TheLookupAnswersTheChecksumsOfAVersion(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{})
	partner := r.st.User("partner")
	r.st.Exec("UPDATE app_user SET external = true WHERE principal_id = $1::uuid", partner.ID)
	r.st.Policy("partners", []string{"read"}, []string{rLocal, rRemote, rAll}, partner)
	tokP := r.st.Token(partner, scope.Default())
	rep := r.start(1)[0]
	apiRep := r.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	look := func(repo, name, version, token string) testenv.Answer {
		t.Helper()
		return r.st.Do(apiRep, http.MethodGet, lookupPath(repo, name, version), token, nil)
	}

	p := pkg{Name: "@acme/ui", Version: "1.2.0"}
	r.publishTo(rep, rLocal, r.tokA, p)
	tgz := tarballOf(t, p)
	integrity, shasum := digests(tgz)
	sum := sha256.Sum256(tgz)

	t.Run("a local version", func(t *testing.T) {
		a := look(rLocal, p.Name, p.Version, r.tokA)
		if a.Status != http.StatusOK {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		got := a.JSON(t)
		want := map[string]any{
			"repository": "it/" + rLocal, "name": p.Name, "version": p.Version, "integrity": integrity, "shasum": shasum,
			"sha256": hex.EncodeToString(sum[:]), "size": float64(len(tgz)), "publishedBy": "alice",
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s = %v, want %v", k, got[k], v)
			}
		}
		if at, err := time.Parse(time.RFC3339, got["publishedAt"].(string)); err != nil || time.Since(at) > time.Hour {
			t.Errorf("publishedAt %v", got["publishedAt"])
		}
		if a := look(rLocal, p.Name, "1.3.0", r.tokA); a.Status != http.StatusNotFound {
			t.Errorf("a version that does not exist: %d %s", a.Status, a.Body)
		}
	})

	t.Run("through a virtual repository, the member the tarball comes from", func(t *testing.T) {
		r := r.at(t)
		if got := look(rAll, p.Name, p.Version, r.tokA).JSON(t)["repository"]; got != "it/"+rLocal {
			t.Errorf("a local member's version: %v", got)
		}
		up := upstreamPackage(t, 2)
		doc := r.view(rep, rRemote, up.Name, r.tokA)
		if doc.Status != http.StatusOK {
			t.Fatalf("the upstream's document: %d", doc.Status)
		}
		cached, other := up.Versions[0].Version, up.Versions[1].Version
		a := r.install(rep, tarballsOf(t, doc)[cached], r.tokA)
		if a.Status != http.StatusOK {
			t.Fatalf("the tarball: %d", a.Status)
		}
		docs := r.upstreamDocs(up.Name)
		var got map[string]any
		testenv.WaitFor(t, "the cached version", 10*time.Second, func() bool {
			got = look(rAll, up.Name, cached, r.tokA).JSON(t)
			return got["repository"] != nil
		})
		if got["repository"] != "it/"+rRemote || got["integrity"] != integrityOf(a.Body) {
			t.Errorf("a version the remote cached: %v", got)
		}
		if a := look(rAll, up.Name, other, r.tokA); a.Status != http.StatusNotFound {
			t.Errorf("a version the remote has not cached: %d %s", a.Status, a.Body)
		}
		if n := r.upstreamDocs(up.Name); n != docs {
			t.Errorf("the lookups asked the upstream %d times", n-docs)
		}
	})

	// The merged document is cached for every caller, so the caller of the company asks first (Q-NPM-1830, Q-NPM-1832).
	t.Run("who published is told to people of the company alone", func(t *testing.T) {
		r := r.at(t)
		for _, c := range []struct {
			who, token string
			told       bool
		}{{"alice", r.tokA, true}, {"an external user", tokP, false}, {"alice again", r.tokA, true}} {
			for what, a := range map[string]testenv.Answer{
				"the package document":               r.view(rep, rLocal, "@acme%2fui", c.token),
				"the version's document":             r.get(rep, rLocal, "@acme%2fui/1.2.0", c.token),
				"the document read for a write":      r.view(rep, rLocal, "@acme%2fui?write=true", c.token),
				"the virtual repository's document":  r.view(rep, rAll, "@acme%2fui", c.token),
				"the virtual one's version document": r.get(rep, rAll, "@acme%2fui/1.2.0", c.token),
				"the search":                         r.get(rep, rAll, "-/v1/search?text=ui", c.token),
				"the lookup":                         look(rAll, p.Name, p.Version, c.token),
			} {
				if a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte("1.2.0")) {
					t.Errorf("%s as %s: %d %.200s", what, c.who, a.Status, a.Body)
				} else if bytes.Contains(a.Body, []byte("alice")) != c.told || bytes.Contains(a.Body, []byte("_quader")) {
					t.Errorf("%s as %s: names the publisher %v, want %v: %.600s", what, c.who, !c.told, c.told, a.Body)
				}
			}
		}
	})

	t.Run("read is required", func(t *testing.T) {
		// carol reads npm-all but not npm-local, its first member.
		if a := look(rLocal, p.Name, p.Version, r.tokC); a.Status != http.StatusNotFound {
			t.Errorf("a repository the caller may not see: %d %s", a.Status, a.Body)
		}
		if a := look(rAll, p.Name, p.Version, r.tokC); a.Status != http.StatusNotFound {
			t.Errorf("a member the caller may not read: %d %s", a.Status, a.Body)
		}
		if a := look(rLocal, p.Name, p.Version, ""); a.Status != http.StatusUnauthorized {
			t.Errorf("an anonymous caller: %d %s", a.Status, a.Body)
		}
	})
}
