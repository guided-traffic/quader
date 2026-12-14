package terraform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/openpgp"
)

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_TF_006_AProviderVersionIsPublishedInOneRequest: the multipart publish answers 201 with the protocols and, per platform, the zip,
// its zh: and Terraform's h1: hash; the same zips again answer 200, other bytes 409, a deleted number 409; an uploaded SHA256SUMS that
// leaves a zip out answers 422 terraform_checksums_mismatch and a zip without the executable 422 terraform_invalid_archive, and neither
// stores anything (R-TF-003, R-TF-006). Milliseconds; the two fixture zips.
func TestR_TF_006_AProviderVersionIsPublishedInOneRequest(t *testing.T) {
	h := formattest.NewHost(Format{}, formattest.HostOptions{Data: newMem(), RepoKey: "tf-local", Resolver: noShadow{}})
	r, err := providerUpload{ver: "0.3.0", publisher: true}.send(h)
	if err != nil || r.Code != http.StatusCreated {
		t.Fatalf("publish: %v %d %s", err, r.Code, r.Body.String())
	}
	var got providerUploadAnswer
	if err := json.Unmarshal(r.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	linux := sha256.Sum256(readFile(t, linuxZip))
	if got.Version != "0.3.0" || len(got.Protocols) != 1 || got.Protocols[0] != "6.0" || len(got.Platforms) != 2 || got.KeyID != memKeyFingerprint[24:] {
		t.Fatalf("answer %s", r.Body.String())
	}
	if p := got.Platforms[1]; p.OS != "linux" || p.Arch != "amd64" || p.ZH != "zh:"+hex.EncodeToString(linux[:]) || p.H1 != fixtureH1 ||
		p.Filename != "terraform-provider-inventory_0.3.0_linux_amd64.zip" {
		t.Errorf("the linux platform %+v", p)
	}

	again, _ := providerUpload{ver: "0.3.0"}.send(h)
	if again.Code != http.StatusOK {
		t.Errorf("the same zips again: %d %s", again.Code, again.Body.String())
	}
	other := craftZip(t, zipEntry{name: "terraform-provider-inventory_v0.3.0", body: "other", mode: 0o755})
	exists, _ := providerUpload{ver: "0.3.0", zips: map[string][]byte{"linux_amd64": other}}.send(h)
	if exists.Code != http.StatusConflict || problemCode(t, exists) != CodeVersionExists {
		t.Errorf("other bytes: %d %s", exists.Code, exists.Body.String())
	}

	noExe := craftZip(t, zipEntry{name: "README.md", body: "no executable"})
	bad, _ := providerUpload{ver: "0.4.0", zips: map[string][]byte{"darwin_arm64": noExe}}.send(h)
	if bad.Code != http.StatusUnprocessableEntity || problemCode(t, bad) != CodeInvalidArchive {
		t.Errorf("a zip without the executable: %d %s", bad.Code, bad.Body.String())
	}
	parts, err := providerUpload{ver: "0.4.0", publisher: true}.parts()
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range parts {
		if strings.HasSuffix(p.file, "_SHA256SUMS") {
			parts[i].body = strings.Join(strings.SplitAfter(p.body, "\n")[1:], "")
		}
	}
	body, ct, err := encodeParts(parts)
	if err != nil {
		t.Fatal(err)
	}
	mismatch, _ := h.Serve(context.Background(), http.MethodPut, "upload/providers/acme/inventory/0.4.0", strings.NewReader(string(body)), false,
		func(r *http.Request) { r.Header.Set("Content-Type", ct) })
	if mismatch.Code != http.StatusUnprocessableEntity || problemCode(t, mismatch) != CodeChecksumsMismatch {
		t.Errorf("a SHA256SUMS without a zip: %d %s", mismatch.Code, mismatch.Body.String())
	}
	if nf, _ := h.Serve(context.Background(), http.MethodGet, "v1/providers/acme/inventory/0.4.0/download/linux/amd64", nil, false); nf.Code != http.StatusNotFound {
		t.Errorf("a refused publish stored a version: %d", nf.Code)
	}

	ctx := context.Background()
	rq, err := h.NewRequest(ctx, http.MethodGet, "v1/providers/acme/inventory/versions", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Remove(ctx, rq, "delete", ProviderFilePath(providerPkg, "0.3.0", "terraform-provider-inventory_0.3.0_linux_amd64.zip")); err != nil {
		t.Fatal(err)
	}
	deleted, _ := providerUpload{ver: "0.3.0"}.send(h)
	if deleted.Code != http.StatusConflict || problemCode(t, deleted) != CodeVersionDeleted {
		t.Errorf("a deleted number: %d %s", deleted.Code, deleted.Body.String())
	}
}

// TestR_TF_007_TheProviderDocumentsAndTheSignature: the version list names the protocols and both platforms; the download answer carries
// the three URLs with the host's grant and exactly the key of the version's signature; SHA256SUMS is Quader's rendering byte for byte and
// its signature verifies with that key, while the publisher's signature is kept below publisher/ and is not what the protocol serves;
// signing-key.asc is the same key (R-TF-007, R-TF-008). Milliseconds; the two fixture zips and the fixture key.
func TestR_TF_007_TheProviderDocumentsAndTheSignature(t *testing.T) {
	ctx := context.Background()
	h := formattest.NewHost(Format{}, formattest.HostOptions{Data: newMem(), RepoKey: "tf-local", Resolver: noShadow{}, Grants: grantOf{}})
	if err := publishProvider("0.3.0", true)(h); err != nil {
		t.Fatal(err)
	}
	get := func(path string) *formattest.Response {
		t.Helper()
		r, err := h.Serve(ctx, http.MethodGet, path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	vs := get("v1/providers/Acme/Inventory/versions")
	const wantVersions = `{"versions":[{"version":"0.3.0","protocols":["6.0"],"platforms":[{"os":"darwin","arch":"arm64"},{"os":"linux","arch":"amd64"}]}]}`
	if vs.Code != http.StatusOK || vs.Body.String() != wantVersions {
		t.Fatalf("versions: %d %s", vs.Code, vs.Body.String())
	}
	d := get("v1/providers/acme/inventory/0.3.0/download/linux/amd64")
	var answer providerDownloadJSON
	if err := json.Unmarshal(d.Body.Bytes(), &answer); err != nil || d.Code != http.StatusOK {
		t.Fatalf("download: %d %s", d.Code, d.Body.String())
	}
	base := formattest.DefaultBaseURL + "/api/terraform/it/tf-local/v1/providers/acme/inventory/0.3.0/"
	if answer.DownloadURL != base+"terraform-provider-inventory_0.3.0_linux_amd64.zip?qdr_sig=test" ||
		answer.ShasumsURL != base+"terraform-provider-inventory_0.3.0_SHA256SUMS?qdr_sig=test" ||
		answer.ShasumsSignatureURL != base+"terraform-provider-inventory_0.3.0_SHA256SUMS.sig?qdr_sig=test" {
		t.Errorf("the URLs %+v", answer)
	}
	keys := answer.SigningKeys.GPGPublicKeys
	if len(keys) != 1 || keys[0].KeyID != memKeyFingerprint[24:] {
		t.Fatalf("the keys %+v", keys)
	}
	rel := providerRelease{Type: "inventory", Version: "0.3.0"}
	sums := get("v1/" + ProviderFilePath(providerPkg, "0.3.0", rel.SumsName()))
	linux, darwin := sha256.Sum256(readFile(t, linuxZip)), sha256.Sum256(readFile(t, darwinZip))
	want := renderSHA256SUMS(map[string][]byte{rel.ZipName("linux", "amd64"): linux[:], rel.ZipName("darwin", "arm64"): darwin[:]})
	if sums.Body.String() != string(want) {
		t.Fatalf("SHA256SUMS %q, want %q", sums.Body.String(), want)
	}
	sig := get("v1/" + ProviderFilePath(providerPkg, "0.3.0", rel.SumsSigName()))
	certs, err := openpgp.ParseCertificates([]byte(keys[0].ASCIIArmor), time.Now(), openpgp.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if signer, err := openpgp.VerifyDetached(sums.Body.Bytes(), sig.Body.Bytes(), certs, time.Now(), openpgp.Limits{}); err != nil || signer != memKeyFingerprint {
		t.Fatalf("the served signature: %q %v", signer, err)
	}
	pub, err := publisherSignature(want)
	if err != nil {
		t.Fatal(err)
	}
	if sig.Body.String() == string(pub) {
		t.Error("the protocol serves the publisher's signature")
	}
	if kept, found := h.LiveItems(ProviderFilePath(providerPkg, "0.3.0", dirPublisher+"/"))[ProviderFilePath(providerPkg, "0.3.0", dirPublisher+"/"+rel.SumsSigName())]; !found ||
		kept != sha256.Sum256(pub) {
		t.Error("the publisher's signature is not kept below publisher/")
	}
	if r, err := h.Serve(ctx, http.MethodGet, "v1/"+ProviderFilePath(providerPkg, "0.3.0", dirPublisher+"/"+rel.SumsSigName()), nil, false); err == nil && r.Code != http.StatusNotFound {
		t.Errorf("the publisher's signature by the protocol: %d", r.Code)
	}
	if k := get(SigningKeyPath); k.Code != http.StatusOK || k.Body.String() != keys[0].ASCIIArmor || k.Header().Get("Content-Type") != "application/pgp-keys" {
		t.Errorf("signing-key.asc: %d %v", k.Code, k.Header())
	}
	if nf := get("v1/providers/acme/inventory/0.3.0/download/windows/amd64"); nf.Code != http.StatusNotFound {
		t.Errorf("a platform the version lacks: %d", nf.Code)
	}
}

// TestR_STOR_071_OnlyAProviderZipReachesTheDeclaringRoute: a platform's zip reaches terraform.provider.zip, the one route of the format
// that declares that its clients check a digest, and SHA256SUMS and its signatures reach terraform.provider.file, which declares none,
// because no digest the clients know before covers them (formats/terraform.md R-TF-007). Kit check 20 shows that the zip route serves the
// stored blob; it does not show which files reach it. Microseconds, no data.
func TestR_STOR_071_OnlyAProviderZipReachesTheDeclaringRoute(t *testing.T) {
	const v = "v1/providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_"
	for path, want := range map[string]string{
		v + "linux_amd64.zip":                 RouteProviderZip,
		v + "darwin_arm64.zip":                RouteProviderZip,
		v + "SHA256SUMS":                      RouteProviderFile,
		v + "SHA256SUMS.sig":                  RouteProviderFile,
		v + "SHA256SUMS.F31B10CF819D2DA4.sig": RouteProviderFile,
	} {
		rt, _, err := (Format{}).Match(http.MethodGet, path)
		if err != nil || rt.Name != want {
			t.Errorf("GET %s: %v %v, want %s", path, rt, err, want)
			continue
		}
		if rt.ClientDigest.Checks != (want == RouteProviderZip) {
			t.Errorf("GET %s: route %s declares ClientDigest.Checks %v", path, rt.Name, rt.ClientDigest.Checks)
		}
	}
	for _, path := range []string{v + "manifest.json", "v1/providers/acme/inventory/0.3.0/publisher/terraform-provider-inventory_0.3.0_SHA256SUMS"} {
		if rt, _, err := (Format{}).Match(http.MethodGet, path); err == nil {
			t.Errorf("GET %s matched %s", path, rt.Name)
		}
	}
}
