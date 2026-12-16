//go:build integration

package ociremote

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ocistub"
)

// TestR_OCI_038_AnAllowedTagsManifestIsServedByItsDigestAndAReferrersTagFollowsItsSubject: with the tag 1.0 of acme/a allowed in mode
// onlyAllowed (the version is the tag, Q-CUR-10), the tag's manifest is served by its digest as well, a decision that reads the stored
// tags of the running store, and a referrers tag follows its subject (remote-curation.md R-CUR-003, R-OCI-038, Q-CUR-160). What every
// format shows of the rules (the tags list names the allowed tag only, another tag and an image without a rule answer the refusal without
// an upstream request) is check 23 of the conformance kit (internal/formats/oci TestR_ARCH_010_Conformance). Data: the stub's corpus,
// one platform manifest of a few hundred bytes.
func TestR_OCI_038_AnAllowedTagsManifestIsServedByItsDigestAndAReferrersTagFollowsItsSubject(t *testing.T) {
	e := newEnv(t, options{})
	const only = "oci-only"
	e.repo(only, e.run.URL, "none", 300,
		map[string]any{"pattern": ocistub.LoopbackRealmHost, "sendCredentials": false}, map[string]any{"pattern": ocistub.LoopbackCDNHost, "sendCredentials": false})
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{remote,delivery}', '{"mode":"onlyAllowed"}') WHERE key = $1`, only)
	e.st.DeliveryRule(only, testenv.VersionRule("acme/a", "1.0", "allow"))
	reader := testenv.Person{ID: e.st.Text(`SELECT id::text FROM principal WHERE kind = 'user' AND name = 'reader'`), Name: "reader", Kind: "user"}
	e.st.Policy("only-readers", []string{"read"}, []string{only}, reader)
	rep := e.start(1)[0]
	refused := func(t *testing.T, a testenv.Answer, what string) {
		t.Helper()
		if a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), `"DENIED"`) || a.Header.Get("Cache-Control") != "no-store" ||
			!strings.Contains(string(a.Body), "is not allowed in it/"+only) {
			t.Errorf("%s: %d %q %s, want the rules' 403 DENIED", what, a.Status, a.Header.Get("Cache-Control"), a.Body)
		}
	}

	t.Run("R-CUR-003 R-OCI-038 the allowed tag's manifest is served by its digest too", func(t *testing.T) {
		e := e.at(t)
		// A client pulls an image by its tag and then its platform manifests by digest: such a manifest is delivered when a delivered tag's
		// stored document names it (Q-CUR-10), a decision that reads the stored tags outside any transaction.
		d := e.get(rep, only, "acme/a/manifests/1.0").Header.Get("Docker-Content-Digest")
		if !strings.HasPrefix(d, "sha256:") {
			t.Fatalf("the tag's manifest has the digest %q", d)
		}
		if a := e.get(rep, only, "acme/a/manifests/"+d); a.Status != http.StatusOK {
			t.Fatalf("the manifest by its digest: %d %.300s", a.Status, a.Body)
		}
	})
	t.Run("R-OCI-038 the referrers tag follows its subject: the allowed tag's is asked upstream, another manifest's is refused", func(t *testing.T) {
		e := e.at(t)
		// Docker with the containerd image store asks for the referrers tag `sha256-<hex>` of every manifest it pulls when the referrers API
		// answers 404, and fails the pull on a 403: the tag is no version and follows its subject (Q-CUR-160).
		d := e.get(rep, only, "acme/a/manifests/1.0").Header.Get("Docker-Content-Digest")
		if a := e.get(rep, only, "acme/a/manifests/sha256-"+strings.TrimPrefix(d, "sha256:")); a.Status != http.StatusNotFound {
			t.Errorf("the referrers tag of the allowed tag's manifest: %d %.300s, want the upstream's 404", a.Status, a.Body)
		}
		refused(t, e.get(rep, only, "acme/a/manifests/sha256-"+strings.Repeat("0", 64)), "the referrers tag of a manifest no allowed tag names")
	})
}
