//go:build integration

package terraformvirtual

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// moduleVersions reads a module's version list from a repository.
func (e *venv) moduleVersions(t *testing.T, repo, mod string) (int, []string) {
	t.Helper()
	a := e.get(e.carol, repo, "v1/modules/"+mod+"/versions")
	var doc struct {
		Modules []struct {
			Versions []struct{ Version string } `json:"versions"`
		} `json:"modules"`
	}
	var out []string
	if a.Status == http.StatusOK && json.Unmarshal(a.Body, &doc) == nil && len(doc.Modules) == 1 {
		for _, v := range doc.Modules[0].Versions {
			out = append(out, v.Version)
		}
	}
	return a.Status, out
}

// fetchGranted fetches an absolute URL of an answer, with its grant and without a credential.
func (e *venv) fetchGranted(t *testing.T, raw string) testenv.Answer {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() || u.Query().Get("qdr_sig") == "" {
		t.Fatalf("%q is no absolute URL with a grant", raw)
	}
	return e.st.Do(e.r, http.MethodGet, u.RequestURI(), "", nil)
}

// TestR_TF_020_AVirtualRepository runs the acceptance rules of R-TF-020 on one installation, one case each.
//
// Integration, area terraformvirtual: the module archives and provider zips of the format's unit tests (a few hundred bytes each), two
// RSA-3072 keys made at the members' creation, one zip of the stub's corpus; measured in the report of the change.
func TestR_TF_020_AVirtualRepository(t *testing.T) {
	e := newEnv(t)
	t.Run("the module lists are merged and each version comes from the first member that holds it", e.merge)
	t.Run("a provider version is served with the key of the member it comes from", e.winningKey)
	t.Run("the network mirror serves each host from its members", e.mirrorByHost)
	t.Run("a publish goes to the deploy target through the virtual repository's gate, and a claim keeps a name to its member", e.upload)
	t.Run("a remote member that serves modules", e.remoteModules)
	t.Run("a provider version's documentation is read from the member it comes from", e.memberDocs)
}

// merge: tf-a holds acme/compute/aws 1.0.0 as a tar.gz, tf-b 1.0.0 as a zip and 1.1.0. The virtual repository lists both versions,
// newest first; 1.0.0 is tf-a's, whose archive the download answer names at the virtual repository's address and which a client
// fetches through its grant, and 1.1.0 is tf-b's. Discovery names both protocols at the virtual repository's address.
func (e *venv) merge(t *testing.T) {
	tgz, zip := fixture(t, "module.tar.gz"), fixture(t, "module.zip")
	e.mustPublish(t, rA, module, "1.0.0", tgz)
	e.mustPublish(t, rB, module, "1.0.0", zip)
	e.mustPublish(t, rB, module, "1.1.0", zip)

	if status, vs := e.moduleVersions(t, rVirtual, module); status != http.StatusOK || !slices.Equal(vs, []string{"1.1.0", "1.0.0"}) {
		t.Fatalf("the virtual repository's versions: %d %v, want [1.1.0 1.0.0]", status, vs)
	}
	for _, c := range []struct {
		ver, archive string
		body         []byte
	}{{"1.0.0", "archive.tar.gz", tgz}, {"1.1.0", "archive.zip", zip}} {
		d := e.get(e.carol, rVirtual, "v1/modules/"+module+"/"+c.ver+"/download")
		loc := d.Header.Get("X-Terraform-Get")
		if d.Status != http.StatusNoContent || !strings.Contains(loc, base(rVirtual)+"v1/modules/"+module+"/"+c.ver+"/"+c.archive) {
			t.Errorf("the download of %s: %d %q, want the virtual repository's %s", c.ver, d.Status, loc, c.archive)
			continue
		}
		if a := e.fetchGranted(t, loc); a.Status != http.StatusOK || sum(a.Body) != sum(c.body) {
			t.Errorf("the archive of %s through the grant: %d, %d bytes, want the member's %d", c.ver, a.Status, len(a.Body), len(c.body))
		}
	}
	var disc struct {
		Modules   string `json:"modules.v1"`
		Providers string `json:"providers.v1"`
	}
	d := e.get(e.carol, rVirtual, ".well-known/terraform.json")
	if d.Status != http.StatusOK || json.Unmarshal(d.Body, &disc) != nil || disc.Modules != base(rVirtual)+"v1/modules/" ||
		disc.Providers != base(rVirtual)+"v1/providers/" {
		t.Errorf("discovery of the virtual repository: %d %s", d.Status, d.Body)
	}
}

// providerDownload reads the download answer of acme/inventory 0.3.0 for linux_amd64 from the virtual repository.
type providerDownload struct {
	DownloadURL         string `json:"download_url"`
	ShasumsURL          string `json:"shasums_url"`
	ShasumsSignatureURL string `json:"shasums_signature_url"`
	SigningKeys         struct {
		GPGPublicKeys []struct {
			KeyID      string `json:"key_id"`
			ASCIIArmor string `json:"ascii_armor"`
		} `json:"gpg_public_keys"`
	} `json:"signing_keys"`
}

func (e *venv) providerDownload(t *testing.T) providerDownload {
	t.Helper()
	a := e.get(e.carol, rVirtual, "v1/providers/"+provider+"/0.3.0/download/linux/amd64")
	var d providerDownload
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &d) != nil || len(d.SigningKeys.GPGPublicKeys) != 1 {
		t.Fatalf("the download answer of the virtual repository: %d %s", a.Status, a.Body)
	}
	return d
}

// winningKey: acme/inventory 0.3.0 in tf-b alone is served with tf-b's key; published to tf-a as well, with tf-a's, the first member.
// The answer's three URLs name the virtual repository, and SHA256SUMS.sig fetched through them verifies with the key the answer names.
// The virtual repository holds no key of its own: signing-key.asc is no route of it.
func (e *venv) winningKey(t *testing.T) {
	e.publishProvider(t, rB)
	if d := e.providerDownload(t); d.SigningKeys.GPGPublicKeys[0].KeyID != e.keyID(t, rB) {
		t.Errorf("with tf-b alone the answer names the key %s, want tf-b's %s", d.SigningKeys.GPGPublicKeys[0].KeyID, e.keyID(t, rB))
	}
	e.publishProvider(t, rA)
	d := e.providerDownload(t)
	key := d.SigningKeys.GPGPublicKeys[0]
	if key.KeyID != e.keyID(t, rA) {
		t.Fatalf("with both members the answer names the key %s, want tf-a's %s", key.KeyID, e.keyID(t, rA))
	}
	got := map[string][]byte{}
	for _, raw := range []string{d.DownloadURL, d.ShasumsURL, d.ShasumsSignatureURL} {
		if !strings.Contains(raw, base(rVirtual)+"v1/providers/"+provider+"/0.3.0/") {
			t.Errorf("the URL %q does not name the virtual repository", raw)
		}
		a := e.fetchGranted(t, raw)
		if a.Status != http.StatusOK {
			t.Fatalf("%s through its grant: %d %s", raw, a.Status, a.Body)
		}
		got[raw] = a.Body
	}
	certs, err := openpgp.ParseCertificates([]byte(key.ASCIIArmor), time.Now(), openpgp.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if signer, err := openpgp.VerifyDetached(got[d.ShasumsURL], got[d.ShasumsSignatureURL], certs, time.Now(), openpgp.DefaultLimits()); err != nil ||
		!strings.HasSuffix(signer, key.KeyID) {
		t.Errorf("SHA256SUMS.sig: signer %q, %v; want the key %s", signer, err, key.KeyID)
	}
	if a := e.get(e.carol, rVirtual, "signing-key.asc"); a.Status == http.StatusOK {
		t.Errorf("signing-key.asc of the virtual repository: %d, want no key", a.Status)
	}
}

// indexOf reads index.json of a provider through the mirror and returns its versions, sorted.
func indexOf(t *testing.T, a testenv.Answer) []string {
	t.Helper()
	var doc struct {
		Versions map[string]json.RawMessage `json:"versions"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &doc) != nil {
		return nil
	}
	var out []string
	for v := range doc.Versions {
		out = append(out, v)
	}
	slices.Sort(out)
	return out
}

// mirrorByHost: the stub registry's hashicorp/null comes through the virtual repository's mirror from the remote member, its zip fetched
// once from the stub. acme/inventory, a local member's provider, is served under the host bound to the virtual repository through the
// endpoint that binds it, with its zip by the version document's relative URL, and under no other host: not under the stub's, whose
// remote member does not have it, and not under the bound host through an endpoint that binds no host.
func (e *venv) mirrorByHost(t *testing.T) {
	mirror := "mirror/v1/" + e.run.Host + "/hashicorp/null/"
	if vs := indexOf(t, e.get(e.carol, rVirtual, mirror+"index.json")); !slices.Equal(vs, []string{"3.2.3", "3.2.4"}) {
		t.Errorf("index.json of the stub's provider through the virtual repository: %v", vs)
	}
	zipPath, _ := e.archiveOf(t, func(p string) testenv.Answer { return e.get(e.carol, rVirtual, p) }, mirror, "3.2.4")
	if a := e.get(e.carol, rVirtual, zipPath); a.Status != http.StatusOK || len(a.Body) == 0 {
		t.Errorf("the stub's zip through the virtual repository: %d", a.Status)
	}

	local := "mirror/v1/" + boundHost + "/" + provider + "/"
	if vs := indexOf(t, e.bound(e.carol, base(rVirtual)+local+"index.json")); !slices.Equal(vs, []string{"0.3.0"}) {
		t.Errorf("index.json of the local provider under the bound host: %v, want [0.3.0]", vs)
	}
	zipPath, hashes := e.archiveOf(t, func(p string) testenv.Answer { return e.bound(e.carol, base(rVirtual)+p) }, local, "0.3.0")
	want := fixture(t, "provider/terraform-provider-inventory_0.3.0_linux_amd64.zip")
	if a := e.st.DoAt(e.r.Addr("tf"), boundHost, http.MethodGet, base(rVirtual)+zipPath, "", nil); a.Status != http.StatusOK || sum(a.Body) != sum(want) {
		t.Errorf("the local zip by the version document's grant: %d, %d bytes", a.Status, len(a.Body))
	}
	if len(hashes) != 2 || !strings.HasPrefix(hashes[0], "h1:") || !strings.HasPrefix(hashes[1], "zh:") {
		t.Errorf("the local version's hashes %v, want h1: and zh:", hashes)
	}
	for what, a := range map[string]testenv.Answer{
		"under the stub's host":                   e.get(e.carol, rVirtual, "mirror/v1/"+e.run.Host+"/"+provider+"/index.json"),
		"under the bound host, no endpoint binds": e.get(e.carol, rVirtual, local+"index.json"),
		"under another host":                      e.bound(e.carol, base(rVirtual)+"mirror/v1/other.quader.test/"+provider+"/index.json"),
	} {
		if a.Status != http.StatusNotFound {
			t.Errorf("index.json of the local provider %s: %d %s, want 404", what, a.Status, a.Body)
		}
	}
}

// archiveOf reads a version document through get and returns the path below the repository of the linux_amd64 zip, which the document
// names relative to itself, with its grant, and the zip's hashes.
func (e *venv) archiveOf(t *testing.T, get func(p string) testenv.Answer, mirror, ver string) (string, []string) {
	t.Helper()
	a := get(mirror + ver + ".json")
	var doc struct {
		Archives map[string]struct {
			URL    string   `json:"url"`
			Hashes []string `json:"hashes"`
		} `json:"archives"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &doc) != nil {
		t.Fatalf("the version document %s%s.json: %d %s", mirror, ver, a.Status, a.Body)
	}
	arc, ok := doc.Archives["linux_amd64"]
	u, err := url.Parse(arc.URL)
	if !ok || err != nil || u.IsAbs() {
		t.Fatalf("the version document names no relative linux_amd64 zip: %s", a.Body)
	}
	out := path.Join(path.Dir(mirror+ver+".json"), u.Path)
	if u.RawQuery != "" {
		out += "?" + u.RawQuery
	}
	return out, arc.Hashes
}

// upload: alice publishes through the virtual repository and the version lands in its deploy target tf-a; carol, who may only read,
// is refused. With tf-a's claim of corp/** for the members of the virtual repositories it is in, tf-b's corp/db/aws is
// kept out of the virtual repository, which tf-b still serves when addressed (R-AUTHZ-018, R-REPO-023).
func (e *venv) upload(t *testing.T) {
	tgz := fixture(t, "module.tar.gz")
	if a := e.publish(e.alice, rVirtual, "acme/storage/aws", "2.0.0", tgz); a.Status != http.StatusCreated {
		t.Fatalf("the publish through the virtual repository: %d %s", a.Status, a.Body)
	}
	if status, vs := e.moduleVersions(t, rA, "acme/storage/aws"); status != http.StatusOK || !slices.Equal(vs, []string{"2.0.0"}) {
		t.Errorf("the deploy target after the publish: %d %v", status, vs)
	}
	if a := e.publish(e.carol, rVirtual, "acme/storage/aws", "2.1.0", tgz); a.Status != http.StatusForbidden {
		t.Errorf("carol's publish through the virtual repository: %d %s, want 403", a.Status, a.Body)
	}

	// The claim is written through the management API on the replica of the role api.
	if a := e.st.Do(e.api, http.MethodPut, "/api/v1/projects/"+project+"/repositories/"+rA+"/claims", e.admin,
		map[string]any{"claims": []any{map[string]any{"pattern": "corp/**", "scope": "members"}}}, "If-Match", "*"); a.Status != http.StatusOK {
		t.Fatalf("the claim of tf-a: %d %s", a.Status, a.Body)
	}
	e.mustPublish(t, rB, "corp/db/aws", "1.0.0", tgz)
	if status, _ := e.moduleVersions(t, rB, "corp/db/aws"); status != http.StatusOK {
		t.Errorf("tf-b's corp/db/aws addressed directly: %d", status)
	}
	// The claim reaches the replica of the role all through the change feed, within a moment.
	deadline := time.Now().Add(10 * time.Second)
	for {
		status, vs := e.moduleVersions(t, rVirtual, "corp/db/aws")
		if status == http.StatusNotFound {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("tf-b's corp/db/aws through the virtual repository: %d %v, want 404 under tf-a's claim", status, vs)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
