//go:build integration

package debremote

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/test/debstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// reposPath is the management API's collection of the default project.
const reposPath = "/api/v1/projects/" + project + "/repositories"

// api sends a request to the management API as the administrator.
func (e *denv) api(method, path string, body any, hdr ...string) (status int, doc map[string]any, raw []byte) {
	e.t.Helper()
	a := e.st.Do(e.r, method, path, e.admin, body, hdr...)
	var m map[string]any
	_ = json.Unmarshal(a.Body, &m) //nolint:errcheck // an answer that is no object leaves the map empty
	return a.Status, m, a.Body
}

// createRemote creates a remote Debian repository through the service, so that the creation validates the keys and stores their
// fingerprints. ttl is the metadata period in seconds.
func (e *denv) createRemote(key, keys string, ttl int) {
	e.t.Helper()
	deb := map[string]any{}
	if keys != "" {
		deb["upstreamKeys"] = keys
	}
	st, _, raw := e.api(http.MethodPost, reposPath, map[string]any{
		"key": key, "class": "remote", "format": "deb",
		"remote": map[string]any{"url": e.srv.URL + "/debian/", "cache": map[string]any{"metadataTtlSeconds": ttl}},
		"deb":    deb,
	})
	if st != http.StatusCreated {
		e.t.Fatalf("create %s: %d %s", key, st, raw)
	}
}

// setKeys replaces deb.upstreamKeys of a repository.
func (e *denv) setKeys(key, keys string) (int, []byte) {
	e.t.Helper()
	st, _, raw := e.api(http.MethodPatch, reposPath+"/"+key, map[string]any{"deb": map[string]any{"upstreamKeys": keys}},
		"Content-Type", "application/merge-patch+json", "If-Match", "*")
	return st, raw
}

func (e *denv) fingerprint(name string) string {
	e.t.Helper()
	k, ok := e.stub.Key(name)
	if !ok {
		e.t.Fatalf("no key %s", name)
	}
	return k.Fingerprint
}

func (e *denv) verifiedBy(key string) string {
	e.t.Helper()
	return e.st.Text(`SELECT COALESCE(verified_by, '') FROM deb_remote_releases WHERE repo_id = $1 AND document = 'InRelease'`, e.repoID(key))
}

func TestR_DEB_020_TheKeysAreCheckedWhenTheyAreSavedAndTheirFingerprintsShown(t *testing.T) {
	e := newEnv(t)
	// The file as an archive publishes it: text before the block, an expired key beside the current ones (Q-RPM-1870).
	ring, err := e.stub.Keyring("a", "b", "d")
	if err != nil {
		t.Fatal(err)
	}
	ring = append([]byte("pub   vendor\n"), ring...)
	st, doc, raw := e.api(http.MethodPost, reposPath, map[string]any{
		"key": "keys-ok", "class": "remote", "format": "deb", "remote": map[string]any{"url": e.srv.URL + "/debian/"},
		"deb": map[string]any{"upstreamKeys": string(ring)},
	})
	if st != http.StatusCreated {
		t.Fatalf("%d %s", st, raw)
	}
	// Each key listed read-only with its fingerprint, its user ID and its creation time, in the block's order (Q-UI-2064).
	list, _ := doc["deb"].(map[string]any)["upstreamKeyList"].([]any)
	fp := func(i int) any { k, _ := list[i].(map[string]any); return k["fingerprint"] }
	if len(list) != 3 || fp(0) != e.fingerprint("a") || fp(1) != e.fingerprint("b") || fp(2) != e.fingerprint("d") {
		t.Errorf("keys = %v", list)
	} else if k, _ := list[0].(map[string]any); k["userId"] == "" || k["created"] == nil {
		t.Errorf("the first key names no user ID or creation time: %v", k)
	}
	// A block that is no key, and a file whose only key has expired, answer 422 with the reason at the keys' pointer.
	expired, err := e.stub.Keyring("d")
	if err != nil {
		t.Fatal(err)
	}
	for bad, reason := range map[string]string{"not a key": "public_key", string(expired): "expired"} {
		st, _, raw := e.api(http.MethodPost, reposPath, map[string]any{
			"key": "keys-bad", "class": "remote", "format": "deb", "remote": map[string]any{"url": e.srv.URL + "/debian/"},
			"deb": map[string]any{"upstreamKeys": bad},
		})
		if st != http.StatusUnprocessableEntity || !strings.Contains(string(raw), "/deb/upstreamKeys") || !strings.Contains(string(raw), `"`+reason+`"`) {
			t.Errorf("%.20q: %d %s", bad, st, raw)
		}
	}
	// The connection test of such a form runs and names the expired key in its stage Signature, as a saved remote's does whose key expired
	// since; with a valid key the archive's address holds nothing to verify (Q-RPM-1873, Q-DEB-1321).
	listing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<a href="dists/">dists/</a>`))
	}))
	t.Cleanup(listing.Close)
	testAt := func(url, keys, path string) (int, string) {
		body := map[string]any{"format": "deb", "remote": map[string]any{"url": url}, "settings": map[string]any{"upstreamKeys": keys}}
		if path != "" {
			body["path"] = path
		}
		st, _, raw := e.api(http.MethodPost, "/api/v1/projects/"+project+"/upstream-tests", body)
		return st, string(raw)
	}
	test := func(keys string) string {
		st, raw := testAt(listing.URL+"/", keys, "")
		if st != http.StatusOK {
			t.Errorf("the connection test: %d %s", st, raw)
		}
		return raw
	}
	const namesExpired = `"facts":[{"name":"upstreamKeys","value":"1"},{"name":"expiredKey","value":`
	if got := test(string(expired)); !strings.Contains(got, namesExpired) || !strings.Contains(got, `"name":"signature","reason":"upstream_keys_expired","state":"failed"`) {
		t.Errorf("the connection test of an expired key: %s", got)
	}
	if got := test(string(ring)); !strings.Contains(got, `"name":"signature","reason":"nothing_signed_asked","state":"skipped"`) || !strings.Contains(got, `"passed":true`) {
		t.Errorf("the connection test of a valid key: %s", got)
	}
	// With a suite named its release is asked and checked with the keys: the archive's key passes, another valid one fails (Q-DEB-76160).
	const release = suitePath + "Release"
	if st, got := testAt(e.srv.URL+"/debian/", e.keyA, release); st != http.StatusOK || !strings.Contains(got, `"passed":true`) || !strings.Contains(got, `"signedBy"`) ||
		!strings.Contains(got, `{"name":"file","value":"`+release+`"}`) {
		t.Errorf("the connection test of a suite with the archive's key: %d %s", st, got)
	}
	if st, got := testAt(e.srv.URL+"/debian/", e.keyB, release); st != http.StatusOK || !strings.Contains(got, `"name":"signature","reason":"deb_upstream_signature_invalid","state":"failed"`) {
		t.Errorf("the connection test of a suite with another key: %d %s", st, got)
	}
	if st, got := testAt(e.srv.URL+"/debian/", e.keyA, "dists/no suite/Release"); st != http.StatusUnprocessableEntity || !strings.Contains(got, `"pointer":"/path"`) {
		t.Errorf("the connection test of what is no suite: %d %s", st, got)
	}
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(jsonb_set(config, '{deb,upstreamKeys}', to_jsonb($1::text)), '{remote,url}', to_jsonb($2::text))
		WHERE key = 'keys-ok'`, string(expired), listing.URL+"/")
	if st, _, raw := e.api(http.MethodPost, reposPath+"/keys-ok/upstream-test", nil); st != http.StatusOK || !strings.Contains(string(raw), namesExpired) {
		t.Errorf("the connection test of the saved remote: %d %s", st, raw)
	}
	// A remote without keys carries the warning of R-DEB-020.
	st, doc, raw = e.api(http.MethodPost, reposPath, map[string]any{
		"key": "keys-none", "class": "remote", "format": "deb", "remote": map[string]any{"url": e.srv.URL + "/debian/"},
	})
	if st != http.StatusCreated || !strings.Contains(string(raw), "deb_upstream_unverified") {
		t.Errorf("without keys: %d %s", st, raw)
	}
	_ = doc
}

func TestR_DEB_020_ARemoteThatIsAMirrorNeedsKeys(t *testing.T) {
	e := newEnv(t)
	st, _, raw := e.api(http.MethodPost, reposPath, map[string]any{
		"key": "mirror-nokeys", "class": "remote", "format": "deb",
		"remote": map[string]any{"url": e.srv.URL + "/debian/", "mode": "mirror"},
	})
	// A mirror hands its upstream's content on and needs keys to verify it; it names its suites as well.
	if st != http.StatusUnprocessableEntity || !strings.Contains(string(raw), `{"pointer":"/deb/upstreamKeys","code":"required"`) {
		t.Fatalf("a mirror without keys: %d %s, want 422 required at /deb/upstreamKeys", st, raw)
	}
}

// TestR_DEB_020_ThePatchOfNullRemovesTheKeysUnlessTheRemoteIsAMirrorOrAVirtualMember: `deb.upstreamKeys: null`, sent on the role api
// as the settings' Remove the keys sends it (Q-UI-2097), takes the keys out of a pull-through remote: the document lists none and carries
// the warning deb_upstream_unverified, the release the key verified is no longer recorded as verified by it, the removal of its
// fingerprint is journaled, and the stored release is served for the client's own keyring to verify. A mirror and a remote a Debian
// virtual repository merges answer 422 at /deb/upstreamKeys and keep their keys. In process, one release document of the stub, about
// 1 s past the stack.
func TestR_DEB_020_ThePatchOfNullRemovesTheKeysUnlessTheRemoteIsAMirrorOrAVirtualMember(t *testing.T) {
	e := newEnv(t)
	api := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	patchNull := func(key string) (int, map[string]any, []byte) {
		t.Helper()
		a := e.st.Do(api, http.MethodPatch, reposPath+"/"+key, e.admin, map[string]any{"deb": map[string]any{"upstreamKeys": nil}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
		var doc map[string]any
		_ = json.Unmarshal(a.Body, &doc) //nolint:errcheck // an answer that is no object leaves the map empty
		return a.Status, doc, a.Body
	}
	keyList := func(key string) []any {
		t.Helper()
		st, doc, raw := e.api(http.MethodGet, reposPath+"/"+key, nil)
		if st != http.StatusOK {
			t.Fatalf("GET %s: %d %s", key, st, raw)
		}
		deb, _ := doc["deb"].(map[string]any)
		list, _ := deb["upstreamKeyList"].([]any)
		return list
	}

	e.createRemote("kn-pull", e.keyA, 300)
	if a := e.get("kn-pull", suitePath+"InRelease"); a.Status != http.StatusOK {
		t.Fatalf("the release through the remote: %d %s", a.Status, a.Body)
	}
	fp := e.fingerprint("a")
	if v := e.verifiedBy("kn-pull"); v != fp {
		t.Fatalf("the release is verified by %q, want the key a", v)
	}
	st, doc, raw := patchNull("kn-pull")
	if st != http.StatusOK {
		t.Fatalf("the removal of the keys: %d %s", st, raw)
	}
	if deb, _ := doc["deb"].(map[string]any); deb["upstreamKeys"] != nil || deb["upstreamKeyList"] != nil {
		t.Errorf("the answer still holds keys: %v", deb)
	}
	if !strings.Contains(string(raw), "deb_upstream_unverified") {
		t.Errorf("the answer carries no warning deb_upstream_unverified: %s", raw)
	}
	if list := keyList("kn-pull"); len(list) != 0 {
		t.Errorf("the stored document lists keys after the removal: %v", list)
	}
	if v := e.verifiedBy("kn-pull"); v != "" {
		t.Errorf("the release is still recorded as verified by %s", v)
	}
	n := 0
	for _, j := range e.st.Journal(t, "repository.narrowed") {
		if s := string(j.Raw); strings.Contains(s, "upstreamKeysRemoved") && strings.Contains(s, fp) {
			n++
		}
	}
	if n != 1 {
		t.Errorf("journal entries of the removal = %d, want 1", n)
	}
	// The replica that serves the read applies the removal at its change note or its next poll (Q-REPO-606); until then it holds
	// the keys while the stored release is no longer marked verified, and refuses the release with 502 for a few milliseconds.
	eventually(t, 5*time.Second, "the release of a remote without keys served for the client to verify", func() bool {
		return e.get("kn-pull", suitePath+"InRelease").Status == http.StatusOK
	})

	// A mirror, and a remote a Debian virtual repository merges, keep their keys.
	if st, _, raw := e.api(http.MethodPost, reposPath, map[string]any{
		"key": "kn-mirror", "class": "remote", "format": "deb",
		"remote": map[string]any{"url": e.srv.URL + "/debian/", "mode": "mirror"},
		"deb":    map[string]any{"upstreamKeys": e.keyA, "mirror": map[string]any{"suites": []string{"stable"}}},
	}); st != http.StatusCreated {
		t.Fatalf("create the mirror: %d %s", st, raw)
	}
	e.createRemote("kn-member", e.keyA, 300)
	if st, _, raw := e.api(http.MethodPost, reposPath, map[string]any{
		"key": "kn-virtual", "class": "virtual", "format": "deb",
		"deb":     map[string]any{"suites": []string{"stable"}, "components": []string{"main"}, "architectures": []string{"amd64"}},
		"virtual": map[string]any{"members": []string{"kn-member"}},
	}); st != http.StatusCreated {
		t.Fatalf("create the virtual repository: %d %s", st, raw)
	}
	// A mirror needs its keys (required); a member of a Debian virtual repository keeps them while it is one (the reason in_use).
	for key, rule := range map[string]string{"kn-mirror": `"code":"required"`, "kn-member": `"reason":"in_use"`} {
		st, _, raw := patchNull(key)
		if st != http.StatusUnprocessableEntity || !strings.Contains(string(raw), rule) || !strings.Contains(string(raw), "/deb/upstreamKeys") {
			t.Errorf("the removal of %s's keys: %d %s, want 422 %s at /deb/upstreamKeys", key, st, raw, rule)
		}
		if list := keyList(key); len(list) != 1 {
			t.Errorf("%s lists %d keys after the refused removal, want the key a", key, len(list))
		}
	}
}

// TestR_DEB_020_ARemoteToldToAcceptExpiredKeysServesAnArchiveThatNoLongerChanges: a release whose only signature is of a key that has
// expired since, dated while the key was valid, is refused with 502 as long as the remote is told nothing. With deb.acceptExpiredKeys the
// same release is served, verified by that key, the remote carries the warning and a Debian virtual repository takes it as a member. Without
// the setting again the stored release is no longer verified and is refused. In process, two release documents of the stub, about 1 s
// past the stack.
func TestR_DEB_020_ARemoteToldToAcceptExpiredKeysServesAnArchiveThatNoLongerChanges(t *testing.T) {
	e := newEnv(t)
	if err := e.stub.SetMode(debstub.Mode{SignWith: []string{"d"}}); err != nil {
		t.Fatal(err)
	}
	ring, err := e.stub.Keyring("b", "d")
	if err != nil {
		t.Fatal(err)
	}
	accept := func(on bool) string {
		t.Helper()
		st, _, raw := e.api(http.MethodPatch, reposPath+"/kc-archive", map[string]any{"deb": map[string]any{"acceptExpiredKeys": on}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
		if st != http.StatusOK {
			t.Fatalf("acceptExpiredKeys %t: %d %s", on, st, raw)
		}
		return string(raw)
	}
	refused := func() bool {
		a := e.get("kc-archive", suitePath+"InRelease")
		return a.Status == http.StatusBadGateway && strings.Contains(string(a.Body), "deb_upstream_signature_invalid")
	}

	e.createRemote("kc-archive", string(ring), 300)
	if !refused() {
		t.Fatal("a release an expired key signed is not refused with 502 deb_upstream_signature_invalid")
	}
	if raw := accept(true); !strings.Contains(raw, "deb_expired_keys_accepted") {
		t.Errorf("the answer carries no warning deb_expired_keys_accepted: %s", raw)
	}
	// The replica that serves the read applies the change at its change note or its next poll (Q-REPO-606).
	eventually(t, 5*time.Second, "the release served", func() bool { return e.get("kc-archive", suitePath+"InRelease").Status == http.StatusOK })
	if v := e.verifiedBy("kc-archive"); v != e.fingerprint("d") {
		t.Errorf("the release is verified by %q, want the expired key", v)
	}
	if st, _, raw := e.api(http.MethodPost, reposPath, map[string]any{
		"key": "kc-merged", "class": "virtual", "format": "deb",
		"deb":     map[string]any{"suites": []string{"stable"}, "components": []string{"main"}, "architectures": []string{"amd64"}},
		"virtual": map[string]any{"members": []string{"kc-archive"}},
	}); st != http.StatusCreated {
		t.Fatalf("create the virtual repository: %d %s", st, raw)
	}
	eventually(t, 30*time.Second, "the member's packages in the virtual repository's index", func() bool {
		a := e.get("kc-merged", suitePath+packages+".gz")
		if a.Status != http.StatusOK {
			return false
		}
		zr, err := gzip.NewReader(bytes.NewReader(a.Body))
		if err != nil {
			t.Fatal(err)
		}
		index, err := io.ReadAll(zr)
		return err == nil && bytes.Contains(index, []byte("Filename: members/"))
	})

	accept(false)
	if v := e.verifiedBy("kc-archive"); v != "" {
		t.Errorf("without the setting the release is still recorded as verified by %s", v)
	}
	eventually(t, 5*time.Second, "the stored release refused without the setting", refused)
}

// Removing a key re-verifies the releases it verified from their stored bytes, with no request to the upstream, when another key of
// the new set verifies them (R-DEB-020, Q-DEB-42).
func TestR_DEB_020_AReleaseAnotherKeyAlsoVerifiesIsVerifiedAgainByTheJobWithoutARequest(t *testing.T) {
	e := newEnv(t)
	ring, _ := e.stub.Keyring("a", "b")
	if err := e.stub.SetMode(debstub.Mode{SignWith: []string{"a", "b"}}); err != nil {
		t.Fatal(err)
	}
	e.createRemote("kc-cosigned", string(ring), 300)
	if a := e.get("kc-cosigned", suitePath+"InRelease"); a.Status != http.StatusOK {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	first := e.verifiedBy("kc-cosigned")
	if first == "" {
		t.Fatal("the release is not verified")
	}
	// Remove the key that verified it.
	remaining, other := "b", e.fingerprint("b")
	if first == e.fingerprint("b") {
		remaining, other = "a", e.fingerprint("a")
	}
	keep, _ := e.stub.Keyring(remaining)
	e.stub.Reset()
	if st, raw := e.setKeys("kc-cosigned", string(keep)); st != http.StatusOK {
		t.Fatalf("%d %s", st, raw)
	}
	eventually(t, 30*time.Second, "the job to verify the release again", func() bool { return e.verifiedBy("kc-cosigned") == other })
	if n := e.stub.Counts().Total(); n != 0 {
		t.Errorf("the re-verification sent the stub %d requests: %+v", n, e.stub.Counts().Entries)
	}
	// The removal is journaled as a part of repository.narrowed; the replica's shipper may have moved the entry to the store by now.
	n := 0
	for _, j := range e.st.Journal(t, "repository.narrowed") {
		if s := string(j.Raw); strings.Contains(s, "upstreamKeysRemoved") && strings.Contains(s, first) {
			n++
		}
	}
	if n != 1 {
		t.Errorf("journal entries of the removal = %d", n)
	}
}

// A release the remaining keys do not verify stays unverified, nothing is served from its directory, and its next revalidation is sent
// without validators so that the upstream's body is verified (the upstream's 304 never marks a release verified).
func TestR_DEB_020_AReleaseNoKeyOfTheNewSetVerifiesIsFetchedAgainWithoutValidators(t *testing.T) {
	e := newEnv(t)
	ring, _ := e.stub.Keyring("a", "b")
	e.createRemote("kc-single", string(ring), 2)
	if a := e.get("kc-single", suitePath+"InRelease"); a.Status != http.StatusOK {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	if e.verifiedBy("kc-single") != e.fingerprint("a") {
		t.Fatalf("verified by %s", e.verifiedBy("kc-single"))
	}
	keepB, _ := e.stub.Keyring("b")
	if st, raw := e.setKeys("kc-single", string(keepB)); st != http.StatusOK {
		t.Fatalf("%d %s", st, raw)
	}
	if v := e.verifiedBy("kc-single"); v != "" {
		t.Fatalf("verified_by = %s after the removal of the key that verified it", v)
	}
	// Nothing is served from the directory while its release is unverified: no index, and no release document either, though the stored
	// InRelease is still fresh (R-DEB-020).
	if a := e.get("kc-single", suitePath+packages+".gz"); a.Status == http.StatusOK {
		t.Errorf("an index was served from an unverified directory")
	}
	for _, doc := range []string{"InRelease", "Release", "Release.gpg"} {
		if a := e.get("kc-single", suitePath+doc); a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "deb_upstream_signature_invalid") {
			t.Errorf("%s of an unverified directory = %d %s, want 502 deb_upstream_signature_invalid", doc, a.Status, a.Body[:min(len(a.Body), 200)])
		}
	}
	// The upstream now signs with the key b; the next revalidation, sent without validators, verifies the new body.
	if err := e.stub.SetMode(debstub.Mode{SignWith: []string{"b"}}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2500 * time.Millisecond)
	e.stub.Reset()
	if a := e.get("kc-single", suitePath+"InRelease"); a.Status != http.StatusOK {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	c := e.stub.Counts()
	if c.Conditional("release") != 0 {
		t.Errorf("%d conditional requests for the release, want none: %+v", c.Conditional("release"), c.Entries)
	}
	if c.Delivered("release") != 1 {
		t.Errorf("%d deliveries of the release, want 1", c.Delivered("release"))
	}
	if v := e.verifiedBy("kc-single"); v != e.fingerprint("b") {
		t.Errorf("verified_by = %q, want the fingerprint of b", v)
	}

	// Q-DEB-133: a fetch that began under [a] and is stored after the change to [b] committed is checked against [b]. The stub holds
	// the release's answer for two seconds; the change is made while it is open. The fill refuses what only a signed, and records
	// nothing: no removed key vouches for a release fetched across its removal.
	t.Run("a fetch that spans the change", func(t *testing.T) {
		e := e.at(t)
		keepA, _ := e.stub.Keyring("a")
		e.createRemote("kc-inflight", string(keepA), 300)
		if err := e.stub.SetMode(debstub.Mode{DelayMS: map[string]int{debstub.ClassRelease: 2000}}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = e.stub.SetMode(debstub.Mode{}) })
		e.stub.Reset()
		answer := make(chan testenv.Answer, 1)
		go func() { answer <- e.get("kc-inflight", suitePath+"InRelease") }()
		testenv.WaitFor(t, "the release request to reach the stub", 30*time.Second, func() bool { return e.stub.Inflight().Open > 0 })
		if st, raw := e.setKeys("kc-inflight", string(keepB)); st != http.StatusOK {
			t.Fatalf("%d %s", st, raw)
		}
		if open := e.stub.Inflight().Open; open == 0 {
			t.Fatal("the change of the keys answered after the stub had answered the release: the fetch did not span the change")
		}
		a := <-answer
		if a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "deb_upstream_signature_invalid") {
			t.Errorf("the release fetched across the change = %d %s, want 502 deb_upstream_signature_invalid", a.Status, a.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM deb_remote_releases WHERE repo_id = $1 AND verified_by IS NOT NULL AND verified_by <> ''`,
			e.repoID("kc-inflight")); n != 0 {
			t.Errorf("%d releases recorded as verified by a key the change removed", n)
		}
	})
}

// The replay of the journaled removal takes the fingerprints out of the restored document again, and fails closed for a remote that
// would be left without keys while it is a mirror or a member of a virtual repository.
func TestR_DEB_032_TheReplayOfARemovalTakesTheFingerprintsOutOfTheRestoredDocument(t *testing.T) {
	e := newEnv(t)
	ring, _ := e.stub.Keyring("a", "b")
	e.createRemote("kc-replay", string(ring), 300)
	id := e.repoID("kc-replay")
	h, ok := journal.HandlerFor(audit.EventRepositoryNarrowed)
	if !ok {
		t.Fatal("no replay handler for repository.narrowed")
	}
	apply := func(removed ...string) journal.Result {
		entry, _ := json.Marshal(map[string]any{"repositoryId": strconv.FormatInt(id, 10), "key": project + "/kc-replay", "upstreamKeysRemoved": removed})
		o := journal.Object{V: journal.Version, ID: "11111111-2222-4333-8444-555555555555", At: time.Now().Add(-time.Minute).UTC(), Event: audit.EventRepositoryNarrowed, Entry: entry}
		if err := o.Validate(); err != nil {
			t.Fatal(err)
		}
		db, err := postgres.Open(context.Background(), e.st.DatabaseConfig(), "debremote", meta.RoleWeb, testenv.Quiet())
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var res journal.Result
		if err := db.InTx(context.Background(), func(tx meta.Tx) error {
			var err error
			res, err = h.Apply(context.Background(), tx, journal.Env{Now: time.Now(), RestoredTo: time.Now().Add(-time.Hour)}, o)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := apply(e.fingerprint("a")); res.Outcome != journal.Applied {
		t.Fatalf("outcome = %s", res.Outcome)
	}
	keys := e.st.Text(`SELECT config -> 'deb' ->> 'upstreamKeys' FROM repositories WHERE id = $1`, id)
	certs, err := openpgp.ParseStoredCertificates([]byte(keys), openpgp.Limits{})
	if err != nil || len(certs) != 1 || certs[0].Fingerprint != e.fingerprint("b") {
		t.Errorf("the document holds %d certificates after the replay: %v", len(certs), err)
	}
	// A second replay finds the document as it is.
	if res := apply(e.fingerprint("a")); res.Outcome != journal.AlreadyInEffect {
		t.Errorf("second replay = %s", res.Outcome)
	}
}
