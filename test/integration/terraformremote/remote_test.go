//go:build integration

package terraformremote

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/terraformstub"
)

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// versionsOf reads index.json of a provider from a repository.
func (e *tenv) versionsOf(r *testenv.Replica, repo, p string) []string {
	e.t.Helper()
	a := e.get(r, repo, e.mirror(p)+"index.json")
	if a.Status != http.StatusOK {
		e.t.Fatalf("index.json of %s: %d %s", p, a.Status, a.Body)
	}
	var doc struct {
		Versions map[string]json.RawMessage `json:"versions"`
	}
	if err := json.Unmarshal(a.Body, &doc); err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for v := range doc.Versions {
		out = append(out, v)
	}
	slices.Sort(out)
	return out
}

// zipSum is the stub's SHA-256 of a platform's zip of a version of hashicorp/null.
func (e *tenv) zipSum(ver string, pl terraformstub.Platform) string {
	e.t.Helper()
	rel, err := e.stub.Release(provider, ver)
	if err != nil {
		e.t.Fatal(err)
	}
	return rel.SHA256[terraformstub.ZipName("null", ver, pl)]
}

// zipPath is the path of a platform's zip of a version of hashicorp/null below a repository, as the version document names it.
func (e *tenv) zipPath(ver string, pl terraformstub.Platform) string {
	return e.mirror(provider) + ver + "/" + terraformstub.ZipName("null", ver, pl)
}

// Integration, area terraformremote: the stub's corpus, three zips of a few hundred bytes per version; one zip fetched.
func TestR_TF_015_TheMirrorServesAVersionVerifiedAndFetchedOnce(t *testing.T) {
	e := newEnv(t)
	r := e.start()
	repo := e.fresh()

	if got := e.versionsOf(r, repo, provider); !slices.Equal(got, []string{older, newer}) {
		t.Fatalf("index.json lists %v, want %s and %s", got, older, newer)
	}
	zip, hashes := e.archiveOf(r, repo, provider, newer, linux)
	want := e.zipSum(newer, linux)
	if !slices.Equal(hashes, []string{"zh:" + want}) {
		t.Errorf("before the zip is stored the version document names %v, want zh: of the verified SHA256SUMS alone", hashes)
	}
	if e.zips() != 0 {
		t.Errorf("the version document fetched %d zips", e.zips())
	}
	for i := range 2 {
		a := e.get(r, repo, zip)
		if a.Status != http.StatusOK || sum(a.Body) != want {
			t.Fatalf("the zip, request %d: %d, SHA-256 %s, want %s", i+1, a.Status, sum(a.Body), want)
		}
	}
	if n := e.zips(); n != 1 {
		t.Errorf("the stub served the zip %d times for two requests, want 1", n)
	}
	_, hashes = e.archiveOf(r, repo, provider, newer, linux)
	if len(hashes) != 2 || !strings.HasPrefix(hashes[0], "h1:") || hashes[1] != "zh:"+want {
		t.Errorf("once the zip is stored the version document names %v, want h1: and then zh:", hashes)
	}
	id := e.repoID(repo)
	if got := e.st.Text(`SELECT kind || ' ' || coalesce(signed_by, '-') FROM tf_versions WHERE repo_id = $1 AND name = $2 AND version = $3`,
		id, e.pkg(provider), newer); got != "provider "+terraformstub.UpstreamFingerprint {
		t.Errorf("the version's row: %q, want the provider signed by the upstream key", got)
	}
	if items, files := e.stored(repo); items != 1 || files != 1 {
		t.Errorf("%d zips stored with %d rows of tf_files, want 1 and 1", items, files)
	}
}

// Integration, area terraformremote: one case per failure the stub switches on, each a version document or a zip of a few hundred bytes;
// the refused case stores nothing.
func TestR_TF_016_AVersionThatDoesNotVerifyStoresNothing(t *testing.T) {
	e := newEnv(t)
	r := e.start()
	zip := e.zipPath(newer, linux)
	for _, c := range []struct {
		name string
		mode terraformstub.Mode
		// verified is whether SHA256SUMS still verifies: the zip is refused only when its bytes are fetched.
		verified bool
	}{
		{"an altered zip", terraformstub.Mode{AlteredZip: []string{provider}}, true},
		{"an altered SHA256SUMS", terraformstub.Mode{AlteredSums: []string{provider}}, false},
		{"a signature by a key the upstream does not return", terraformstub.Mode{UnknownKey: []string{provider}}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := e.at(t)
			e.stub.SetMode(c.mode)
			t.Cleanup(func() { e.stub.SetMode(terraformstub.Mode{}) })
			repo := e.fresh()
			doc := e.get(r, repo, e.mirror(provider)+newer+".json")
			if c.verified != (doc.Status == http.StatusOK) || (!c.verified && !refused(doc)) {
				t.Errorf("the version document: %d %s", doc.Status, doc.Body)
			}
			a := e.get(r, repo, zip)
			if a.Status != http.StatusBadGateway {
				t.Errorf("the zip: %d %s, want 502", a.Status, a.Body)
			}
			if !c.verified && !refused(a) {
				t.Errorf("the zip of a version that did not verify: %s, want terraform_upstream_unverified", a.Body)
			}
			if !c.verified && e.zips() != 0 {
				t.Errorf("the stub served %d zips of a version that did not verify", e.zips())
			}
			if items, files := e.stored(repo); items != 0 || files != 0 {
				t.Errorf("%d zips and %d rows of tf_files stored after a refusal", items, files)
			}
			if !c.verified {
				if n := e.st.Number(`SELECT count(*) FROM tf_versions WHERE repo_id = $1`, e.repoID(repo)); n != 0 {
					t.Errorf("%d versions recorded after a refusal", n)
				}
			}
			e.stub.Reset()
		})
	}

	t.Run("an upstream that returns no keys", func(t *testing.T) {
		e := e.at(t)
		e.stub.SetMode(terraformstub.Mode{NoKeys: []string{provider}})
		t.Cleanup(func() { e.stub.SetMode(terraformstub.Mode{}) })
		repo := e.fresh()
		if a := e.get(r, repo, zip); a.Status != http.StatusOK || sum(a.Body) != e.zipSum(newer, linux) {
			t.Fatalf("the zip: %d", a.Status)
		}
		if got := e.st.Text(`SELECT coalesce(signed_by, '-') FROM tf_versions WHERE repo_id = $1 AND version = $2`, e.repoID(repo), newer); got != "-" {
			t.Errorf("a version without keys is signed by %q, want no signer", got)
		}
		if n := e.stub.Counts().OfKind(terraformstub.KindSumsSig, http.MethodGet); n != 0 {
			t.Errorf("the signature was fetched %d times though the answer returned no key", n)
		}
	})
}

// Integration, area terraformremote: one zip of a few hundred bytes, the upstream's list changed once.
func TestR_TF_016_AVersionTheRemoteHoldsStaysListedAfterTheUpstreamDroppedIt(t *testing.T) {
	e := newEnv(t)
	r := e.start()
	repo := e.fresh()
	if a := e.get(r, repo, e.zipPath(older, linux)); a.Status != http.StatusOK {
		t.Fatalf("the zip of %s: %d %s", older, a.Status, a.Body)
	}
	if err := e.stub.DropVersion(provider, older); err != nil {
		t.Fatal(err)
	}
	e.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 hour', validated_at = now() - interval '2 hours'
	             WHERE repo_id = $1 AND kind = 'metadata'`, e.repoID(repo))
	before := e.stub.Counts().OfKind(terraformstub.KindProviderVersions, http.MethodGet)
	if got := e.versionsOf(r, repo, provider); !slices.Equal(got, []string{older, newer}) {
		t.Errorf("index.json after the upstream dropped %s lists %v, want it held", older, got)
	}
	if after := e.stub.Counts().OfKind(terraformstub.KindProviderVersions, http.MethodGet); after != before+1 {
		t.Errorf("the stale version list was read %d times from the upstream, want once", after-before)
	}
	if _, hashes := e.archiveOf(r, repo, provider, older, linux); len(hashes) != 2 {
		t.Errorf("the held version's document names %v, want h1: and zh:", hashes)
	}
	if a := e.get(r, repo, e.zipPath(older, linux)); a.Status != http.StatusOK {
		t.Errorf("the held zip: %d", a.Status)
	}
}

// Integration, area terraformremote: one zip of a few hundred bytes downloaded by the background job.
func TestR_REPO_065_AHeadOfAZipDownloadsItInTheBackground(t *testing.T) {
	e := newEnv(t)
	r := e.start()
	repo := e.fresh()
	if a := e.do(r, http.MethodHead, repo, e.zipPath(newer, linux)); a.Status != http.StatusOK {
		t.Fatalf("the probe: %d %s", a.Status, a.Body)
	}
	testenv.WaitFor(t, "the background download of the zip", 60*time.Second, func() bool {
		items, _ := e.stored(repo)
		return items == 1
	})
	testenv.WaitFor(t, "the probe's row done", 30*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM remote_download WHERE repo_id = $1 AND origin = 'probe' AND name = $2 AND version = $3
			AND state = 'done'`, e.repoID(repo), e.pkg(provider), newer) == 1
	})
	if n := e.zips(); n != 1 {
		t.Errorf("the stub served the zip %d times, want 1", n)
	}
}

// Integration, area terraformremote: the discovery document and one zip, over a repository with a bearer token.
func TestR_TF_018_TheTokenOfARemoteReachesTheRegistryAndNoReleaseHost(t *testing.T) {
	e := newEnv(t)
	r := e.start()

	res := e.st.Do(r, http.MethodPost, "/api/v1/projects/"+project+"/upstream-tests", e.admin,
		map[string]any{"format": "terraform", "remote": map[string]any{"url": e.run.URL + "/"}})
	if res.Status != http.StatusOK {
		t.Fatalf("the connection test: %d %s", res.Status, res.Body)
	}
	// The test's stream ends in the event done with the whole result (R-UI-288).
	if _, done, _ := strings.Cut(string(res.Body), "event: done\ndata: "); !strings.Contains(done, `"passed":true`) {
		t.Errorf("the connection test: %s", res.Body)
	}
	if n := e.stub.Counts().Requests(http.MethodGet, "/.well-known/terraform.json"); n != 1 {
		t.Errorf("the connection test read the discovery document %d times, want once", n)
	}

	if a := e.get(r, rToken, e.zipPath(newer, linux)); a.Status != http.StatusOK {
		t.Fatalf("the zip through the remote with a token: %d %s", a.Status, a.Body)
	}
	c := e.stub.Counts()
	if c.WithAuth(terraformstub.RegistryLoopbackHost, "Bearer") == 0 {
		t.Error("the registry received no bearer token")
	}
	if n := c.WithAuth(terraformstub.DefaultReleaseHost, "Bearer"); n != 0 || c.OnHost(terraformstub.DefaultReleaseHost) == 0 {
		t.Errorf("the release host received the token %d times of %d requests, want never", n, c.OnHost(terraformstub.DefaultReleaseHost))
	}
}
