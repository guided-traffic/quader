package terraformstub

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/test/stubkit"
)

type harness struct {
	t    *testing.T
	stub *Server
	run  *Running
	c    *http.Client
}

// at is the harness as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (h *harness) at(t *testing.T) *harness {
	if h == nil {
		return nil
	}
	c := *h
	c.t = t
	return &c
}

func start(t *testing.T) *harness {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("terraformstub", LoopbackHosts...)
	if err != nil {
		t.Fatal(err)
	}
	stub, err := New(Config{ControlToken: "ctl"})
	if err != nil {
		t.Fatal(err)
	}
	run, err := stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	tr := &http.Transport{TLSClientConfig: ss.ClientConfig(), DialContext: run.DialContext}
	t.Cleanup(tr.CloseIdleConnections)
	c := &http.Client{Transport: tr, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &harness{t: t, stub: stub, run: run, c: c}
}

func (h *harness) get(url string, hdr ...string) (int, http.Header, []byte) {
	h.t.Helper()
	req, err := http.NewRequestWithContext(h.t.Context(), http.MethodGet, url, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := h.c.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		h.t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, body
}

func (h *harness) download(provider, ver, platform string) downloadDoc {
	h.t.Helper()
	os, arch, _ := strings.Cut(platform, "_")
	status, _, body := h.get(h.run.URL + "/v1/providers/" + provider + "/" + ver + "/download/" + os + "/" + arch)
	if status != http.StatusOK {
		h.t.Fatalf("download answer: %d %s", status, body)
	}
	var d downloadDoc
	if err := json.Unmarshal(body, &d); err != nil {
		h.t.Fatal(err)
	}
	return d
}

// verified reports whether the SHA256SUMS and the signature the download answer names verify with the keys it returns, and whether the
// zip's SHA-256 is its line of SHA256SUMS and its shasum: the checks a remote makes at the fill (formats/terraform.md R-TF-016).
func (h *harness) verified(d downloadDoc) (sigOK, zipOK bool) {
	h.t.Helper()
	_, _, sums := h.get(d.ShasumsURL)
	_, _, sig := h.get(d.ShasumsSignatureURL)
	var armored []byte
	for _, k := range d.SigningKeys.GPGPublicKeys {
		armored = append(armored, k.ASCIIArmor...)
	}
	if len(armored) > 0 {
		certs, err := openpgp.ParseCertificates(armored, time.Now(), openpgp.Limits{})
		if err != nil {
			h.t.Fatal(err)
		}
		signer, err := openpgp.VerifyDetached(sums, sig, certs, time.Now(), openpgp.Limits{})
		sigOK = err == nil && KeyID(signer) == d.SigningKeys.GPGPublicKeys[0].KeyID
	}
	_, _, zip := h.get(d.DownloadURL)
	sum := sha256.Sum256(zip)
	line := hex.EncodeToString(sum[:]) + "  " + d.Filename + "\n"
	zipOK = hex.EncodeToString(sum[:]) == d.Shasum && strings.Contains(string(sums), line)
	return sigOK, zipOK
}

// TestR_TF_016_TheStubServesAProviderReleaseARemoteCanVerify: the stub's discovery, version list and download answer have the shape
// of registry.terraform.io, and the files they name verify as a client would verify them; each switch breaks exactly its check.
func TestR_TF_016_TheStubServesAProviderReleaseARemoteCanVerify(t *testing.T) {
	h := start(t)
	if status, _, body := h.get(h.run.URL + "/.well-known/terraform.json"); status != http.StatusOK ||
		string(body) != `{"modules.v1":"/v1/modules/","providers.v1":"/v1/providers/"}` {
		t.Fatalf("discovery: %d %s", status, body)
	}
	status, _, body := h.get(h.run.URL + "/v1/providers/hashicorp/null/versions")
	var list struct {
		Versions []versionDoc `json:"versions"`
	}
	if err := json.Unmarshal(body, &list); status != http.StatusOK || err != nil || len(list.Versions) != 2 || list.Versions[1].Version != "3.2.4" ||
		len(list.Versions[1].Platforms) != 3 {
		t.Fatalf("versions: %d %s", status, body)
	}
	d := h.download("hashicorp/null", "3.2.4", "linux_amd64")
	if d.Filename != "terraform-provider-null_3.2.4_linux_amd64.zip" || !strings.HasPrefix(d.DownloadURL, h.run.ReleaseURL+"/hashicorp/null/3.2.4/") ||
		len(d.SigningKeys.GPGPublicKeys) != 1 || d.SigningKeys.GPGPublicKeys[0].KeyID != "F3EB354268F2991A" {
		t.Fatalf("download answer: %+v", d)
	}
	if sig, zip := h.verified(d); !sig || !zip {
		t.Fatalf("the original release: signature %v, zip %v", sig, zip)
	}

	cases := []struct {
		name     string
		mode     Mode
		sig, zip bool
		keys     int
	}{
		{"an altered zip", Mode{AlteredZip: []string{"hashicorp/null"}}, true, false, 1},
		{"an altered SHA256SUMS", Mode{AlteredSums: []string{"hashicorp/null"}}, false, true, 1},
		{"a signature by an unreturned key", Mode{UnknownKey: []string{"hashicorp/null"}}, false, true, 1},
		{"another key", Mode{OtherKey: []string{"hashicorp/null"}}, true, true, 1},
		{"no keys", Mode{NoKeys: []string{"hashicorp/null"}}, false, true, 0},
		{"a switch for another provider", Mode{AlteredZip: []string{"acme/tiny"}}, true, true, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := h.at(t)
			h.stub.SetMode(c.mode)
			defer h.stub.SetMode(Mode{})
			d := h.download("hashicorp/null", "3.2.4", "linux_amd64")
			if len(d.SigningKeys.GPGPublicKeys) != c.keys {
				t.Errorf("%d keys, want %d", len(d.SigningKeys.GPGPublicKeys), c.keys)
			}
			if sig, zip := h.verified(d); sig != c.sig || zip != c.zip {
				t.Errorf("signature %v, zip %v; want %v, %v", sig, zip, c.sig, c.zip)
			}
		})
	}
}

// TestR_TF_014_TheStubCountsAndChangesWhatItLists: the counting mode, a version the upstream adds and one it drops, the 503 of Down and
// the control API.
func TestR_TF_014_TheStubCountsAndChangesWhatItLists(t *testing.T) {
	h := start(t)
	h.get(h.run.URL + "/v1/providers/acme/tiny/versions")
	h.get(h.run.URL + "/v1/providers/acme/tiny/versions")
	d := h.download("acme/tiny", "0.1.0", "linux_arm64")
	h.get(d.DownloadURL)
	c := h.stub.Counts()
	if c.OfKind(KindProviderVersions, http.MethodGet) != 2 || c.OfKind(KindProviderDownload, "") != 1 || c.OfKind(KindZip, "") != 1 ||
		c.OnHost(DefaultReleaseHost) != 1 || c.Total() != 4 {
		t.Fatalf("counts: %+v", c)
	}
	h.stub.Reset()
	if n := h.stub.Counts().Total(); n != 0 {
		t.Fatalf("%d requests after the reset", n)
	}

	if err := h.stub.AddVersion("acme/tiny", "0.2.0", Platform{"linux", "amd64"}); err != nil {
		t.Fatal(err)
	}
	if err := h.stub.DropVersion("acme/tiny", "0.1.0"); err != nil {
		t.Fatal(err)
	}
	_, _, body := h.get(h.run.URL + "/v1/providers/acme/tiny/versions")
	if !strings.Contains(string(body), `"0.2.0"`) || strings.Contains(string(body), `"0.1.0"`) {
		t.Fatalf("versions after the change: %s", body)
	}
	if status, _, _ := h.get(d.DownloadURL); status != http.StatusNotFound {
		t.Errorf("a dropped version's zip: %d", status)
	}
	if err := h.stub.DropVersion("acme/tiny", "9.9.9"); err == nil {
		t.Error("dropping an unknown version succeeded")
	}

	if status, _, _ := h.get(h.run.URL + "/-/stub/counts"); status != http.StatusUnauthorized {
		t.Errorf("the control API without its token: %d", status)
	}
	if status, _, body := h.get(h.run.URL+"/-/stub/counts", "Authorization", "Bearer ctl"); status != http.StatusOK || !strings.Contains(string(body), "entries") {
		t.Errorf("the control API: %d %s", status, body)
	}
	h.stub.SetMode(Mode{Down: true})
	if status, _, _ := h.get(h.run.URL + "/.well-known/terraform.json"); status != http.StatusServiceUnavailable {
		t.Errorf("down: %d", status)
	}
	h.stub.ResetAll()
	if status, _, _ := h.get(h.run.URL + "/v1/providers/acme/tiny/0.1.0/download/linux/amd64"); status != http.StatusOK {
		t.Errorf("after ResetAll the corpus is not back: %d", status)
	}
}

// TestR_TF_017_TheStubsModuleLocationLeadsToItsArchive: the module protocol answers 204 with a Git location pinned to a commit on the
// GitHub host, which redirects to the codeload route that serves the archive with one top directory (for TF-7's translation); a version
// the upstream removed answers 404 in both.
func TestR_TF_017_TheStubsModuleLocationLeadsToItsArchive(t *testing.T) {
	h := start(t)
	status, _, body := h.get(h.run.URL + "/v1/modules/acme/network/aws/versions")
	if status != http.StatusOK || !strings.Contains(string(body), `{"version":"1.1.0"}`) {
		t.Fatalf("module versions: %d %s", status, body)
	}
	status, hdr, _ := h.get(h.run.URL + "/v1/modules/acme/network/aws/1.1.0/download")
	loc := hdr.Get("X-Terraform-Get")
	prefix := "git::" + h.run.GitHubURL + "/acme/terraform-aws-network?ref="
	if status != http.StatusNoContent || !strings.HasPrefix(loc, prefix) || len(loc) != len(prefix)+40 {
		t.Fatalf("module download: %d %q", status, loc)
	}
	ref := strings.TrimPrefix(loc, prefix)
	status, hdr, _ = h.get(h.run.GitHubURL + "/acme/terraform-aws-network/archive/" + ref + ".tar.gz")
	if status != http.StatusFound || hdr.Get("Location") != h.run.CodeloadURL+"/acme/terraform-aws-network/tar.gz/"+ref {
		t.Fatalf("GitHub archive: %d %q", status, hdr.Get("Location"))
	}
	status, _, archive := h.get(hdr.Get("Location"))
	if status != http.StatusOK || len(archive) == 0 || len(archive) > 2048 {
		t.Fatalf("codeload: %d, %d bytes", status, len(archive))
	}
	_, _, again := h.get(hdr.Get("Location"))
	if string(again) != string(archive) {
		t.Error("the archive differs between two requests")
	}
	// The module of a subdirectory names it after "//", and its repository's archive holds it with its sibling.
	status, hdr, _ = h.get(h.run.URL + "/v1/modules/acme/subnet/aws/2.0.0/download")
	loc = hdr.Get("X-Terraform-Get")
	prefix = "git::" + h.run.GitHubURL + "/acme/terraform-aws-platform//" + SubnetDir + "?ref="
	if status != http.StatusNoContent || !strings.HasPrefix(loc, prefix) || len(loc) != len(prefix)+40 {
		t.Fatalf("module download of a subdirectory: %d %q", status, loc)
	}
	codeload := h.run.CodeloadURL + "/acme/terraform-aws-platform/tar.gz/" + strings.TrimPrefix(loc, prefix)
	status, _, archive = h.get(codeload)
	names, err := tarNames(archive)
	if status != http.StatusOK || err != nil || !slices.Contains(names, SubnetDir+"/main.tf") || !slices.Contains(names, "modules/shared/main.tf") {
		t.Fatalf("codeload of a subdirectory's repository: %d %v %v", status, names, err)
	}
	// A dropped module version answers 404 in its download answer and its archive.
	if err := h.stub.DropModuleVersion("acme/subnet/aws", "2.0.0"); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{h.run.URL + "/v1/modules/acme/subnet/aws/2.0.0/download", codeload} {
		if status, _, _ := h.get(u); status != http.StatusNotFound {
			t.Errorf("%s of a dropped version: %d, want 404", u, status)
		}
	}
	if err := h.stub.DropModuleVersion("acme/subnet/aws", "2.0.0"); err == nil {
		t.Error("dropping a version twice succeeded")
	}
}

// tarNames are the names of a codeload archive's entries below its top directory.
func tarNames(b []byte) ([]string, error) {
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	var names []string
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return names, nil
		}
		if err != nil {
			return nil, err
		}
		if _, rest, ok := strings.Cut(h.Name, "/"); ok && rest != "" {
			names = append(names, rest)
		}
	}
}

// TestR_TF_017_TheStubsArchiveAndGitModules: the module of an HTTPS archive answers its archive on the registry's host, a PAX global
// header first and the tree at the archive's root; the module of a Git repository answers the repository at the version's tag, whose ls-refs names the tag; after
// DropModuleVersion both answer as unknown.
func TestR_TF_017_TheStubsArchiveAndGitModules(t *testing.T) {
	h := start(t)
	status, hdr, _ := h.get(h.run.URL + "/v1/modules/" + ArchiveModule + "/3.0.0/download")
	archive := h.run.URL + "/archives/" + ArchiveModule + "/3.0.0.tar.gz"
	if loc := hdr.Get("X-Terraform-Get"); status != http.StatusNoContent || loc != archive {
		t.Fatalf("download of the archive's module: %d %q, want %q", status, loc, archive)
	}
	status, _, body := h.get(archive)
	if gz, err := gzip.NewReader(bytes.NewReader(body)); status != http.StatusOK || err != nil {
		t.Fatalf("archive: %d %v", status, err)
	} else {
		tr := tar.NewReader(gz)
		global, err := tr.Next()
		if err != nil || global.Typeflag != tar.TypeXGlobalHeader {
			t.Fatalf("archive's header: %v %v, want the PAX global header of a forge's archive", global, err)
		}
		if first, err := tr.Next(); err != nil || first.Name != "main.tf" {
			t.Fatalf("archive's first entry: %v %v, want main.tf at the root", first, err)
		}
	}

	status, hdr, _ = h.get(h.run.URL + "/v1/modules/" + GitModule + "/4.0.0/download")
	repo := h.run.GitURL + "/acme/terraform-aws-dns.git"
	if loc := hdr.Get("X-Terraform-Get"); status != http.StatusNoContent || loc != "git::"+repo+"?ref=v4.0.0" {
		t.Fatalf("download of the Git module: %d %q", status, loc)
	}
	lsRefs := func() (int, string) {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, repo+"/git-upload-pack",
			strings.NewReader("0014command=ls-refs\n00010020ref-prefix refs/tags/v4.0.0\n0000"))
		req.Header.Set("Git-Protocol", "version=2")
		resp, err := h.c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if status, refs := lsRefs(); status != http.StatusOK || !strings.Contains(refs, " refs/tags/v4.0.0") {
		t.Fatalf("ls-refs: %d %q", status, refs)
	}

	for _, m := range []string{ArchiveModule, GitModule} {
		ver := map[string]string{ArchiveModule: "3.0.0", GitModule: "4.0.0"}[m]
		if err := h.stub.DropModuleVersion(m, ver); err != nil {
			t.Fatal(err)
		}
		if status, _, _ := h.get(h.run.URL + "/v1/modules/" + m + "/" + ver + "/download"); status != http.StatusNotFound {
			t.Errorf("download of %s after the drop: %d", m, status)
		}
	}
	if status, _, _ := h.get(archive); status != http.StatusNotFound {
		t.Errorf("archive after the drop: %d", status)
	}
	if status, _ := lsRefs(); status != http.StatusNotFound {
		t.Errorf("Git repository after the drop: %d", status)
	}
}
