package terraform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// fixtureRelease is the upstream's release of acme/inventory 0.3.0 for linux_amd64 as the fake upstream serves it: its parsed download
// answer, SHA256SUMS and signature.
func fixtureRelease(t *testing.T) (dl upstreamDownload, sums, sig []byte) {
	t.Helper()
	docs, _ := upstreamRelease(upstreamKept, true)
	rel := upstreamProviderAddr.Release(upstreamKept)
	dl, err := parseUpstreamDownload(docs[MirrorDownloadPath(upstreamPkg, upstreamKept, "linux", "amd64")], nil, rel, "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	return dl, docs[MirrorFilePath(upstreamPkg, upstreamKept, rel.SumsName())], docs[MirrorFilePath(upstreamPkg, upstreamKept, rel.SumsSigName())]
}

// TestR_TF_016_AVerifiedReleaseNamesItsSigner: a SHA256SUMS signed by a key of the download answer, whose line of the zip is the answer's
// shasum, verifies and names the key; an upstream that returns no keys has its SHA256SUMS taken alone, without a signer (Q-TF-14).
// Milliseconds, a few kilobytes.
func TestR_TF_016_AVerifiedReleaseNamesItsSigner(t *testing.T) {
	dl, sums, sig := fixtureRelease(t)
	v, err := verifyRelease(dl, sums, sig, openpgptest.RSACreated.Add(24*time.Hour))
	if err != nil || v.SignedBy != openpgptest.RSAFingerprint || len(v.Sums) != 1 {
		t.Fatalf("verified %+v, %v", v, err)
	}
	dl.Keys = nil
	if v, err = verifyRelease(dl, sums, nil, openpgptest.RSACreated.Add(24*time.Hour)); err != nil || v.SignedBy != "" {
		t.Fatalf("without keys: %+v, %v", v, err)
	}
}

// TestR_TF_016_AReleaseThatDoesNotVerifyIsRefused: an altered SHA256SUMS, a signature by a key the answer does not return, a shasum the
// SHA256SUMS does not give, a SHA256SUMS that does not name the zip and one that is no SHA256SUMS each refuse the version with 502
// terraform_upstream_unverified and say why (Q-TF-14). Milliseconds; one Ed25519 key generated for the stray signature.
func TestR_TF_016_AReleaseThatDoesNotVerifyIsRefused(t *testing.T) {
	dl, sums, sig := fixtureRelease(t)
	now := openpgptest.RSACreated.Add(24 * time.Hour)
	strayArmored, _, _, err := openpgp.Generate("Stray", openpgptest.RSACreated)
	if err != nil {
		t.Fatal(err)
	}
	stray, err := openpgp.ParseSecret(strayArmored, nil, openpgptest.RSACreated.Add(time.Hour), openpgp.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	straySig, err := openpgp.DetachSignBinary(sums, []*openpgp.Key{stray}, openpgptest.RSACreated.Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	other := sha256.Sum256([]byte("other"))
	otherLine := hex.EncodeToString(other[:]) + "  other.zip\n"
	otherShasum := dl
	otherShasum.Shasum = other[:]
	noKeys := dl
	noKeys.Keys = nil
	for _, tc := range []struct {
		name      string
		dl        upstreamDownload
		sums, sig []byte
		reason    string
	}{
		{"an altered SHA256SUMS", dl, append(append([]byte(nil), sums...), otherLine...), sig, "does not verify"},
		{"a signature by a key the answer does not return", dl, sums, straySig, "does not verify"},
		{"no signature beside the keys", dl, sums, nil, "does not verify"},
		{"a shasum the SHA256SUMS does not give", otherShasum, sums, sig, "another SHA-256"},
		{"a SHA256SUMS without the zip", noKeys, []byte(otherLine), nil, "does not name"},
		{"no SHA256SUMS", noKeys, []byte("<html>"), nil, "is not"},
	} {
		_, err := verifyRelease(tc.dl, tc.sums, tc.sig, now)
		e, ok := errs.As(err)
		switch {
		case !ok || e.Code != errs.CodeTerraformUpstreamUnverified || e.Status() != http.StatusBadGateway:
			t.Errorf("%s: %v, want 502 %s", tc.name, err, errs.CodeTerraformUpstreamUnverified)
		case !strings.Contains(e.Detail, tc.reason):
			t.Errorf("%s: %q does not say %q", tc.name, e.Detail, tc.reason)
		}
		if b, bounded := errs.BoundOf(err); bounded {
			t.Errorf("%s: a release that does not verify carries the bound %+v; it is the upstream's (R-CUR-034)", tc.name, b)
		}
	}
	// R-CUR-034: a SHA256SUMS of more lines than Quader reads, and a signature larger than it reads, are Quader's bounds: integrity is
	// not what refused them.
	_, err = parseSums([]byte(strings.Repeat(hex.EncodeToString(other[:])+"  a.zip\n", maxSumsLines+1)))
	if b, ok := errs.BoundOf(err); !ok || b.Limit != maxSumsLines || b.Value != maxSumsLines+1 {
		t.Errorf("a SHA256SUMS of %d lines: %v, the bound %+v (%t)", maxSumsLines+1, err, b, ok)
	}
	sigPath := formats.Path{Path: "mirror/registry.upstream.test/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_SHA256SUMS.sig"}
	big := make([]byte, maxSignatureBytes+1)
	_, err = remoteAdapter{}.PrepareFill(context.Background(), formats.RemoteContext{}, sigPath, "", bytes.NewReader(big), int64(len(big)))
	if b, ok := errs.BoundOf(err); !ok || b.Limit != maxSignatureBytes || b.Value != maxSignatureBytes+1 {
		t.Errorf("a signature of %d bytes: %v, the bound %+v (%t)", len(big), err, b, ok)
	}
}

// TestR_TF_016_ADownloadAnswerNamesTheRequestedZip: the answer's URLs are resolved against its own address; an answer of another
// platform, of a zip named otherwise than R-TF-006 names it, without a SHA-256 or with a URL that is no http or https URL is refused
// before anything is fetched. Milliseconds.
func TestR_TF_016_ADownloadAnswerNamesTheRequestedZip(t *testing.T) {
	rel := upstreamProviderAddr.Release(upstreamKept)
	good := map[string]any{
		"os": "linux", "arch": "amd64", "filename": rel.ZipName("linux", "amd64"), "shasum": strings.Repeat("ab", 32),
		"download_url": releasesOrigin + "/z.zip", "shasums_url": "/s", "shasums_signature_url": "s.sig",
	}
	base, err := url.Parse(upstreamOrigin + "/v1/providers/acme/inventory/0.3.0/download/linux/amd64")
	if err != nil {
		t.Fatal(err)
	}
	dl, err := parseUpstreamDownload(jsonOf(t, good), base, rel, "linux", "amd64")
	if err != nil || dl.ShasumsURL.String() != upstreamOrigin+"/s" ||
		dl.ShasumsSignatureURL.String() != upstreamOrigin+"/v1/providers/acme/inventory/0.3.0/download/linux/s.sig" {
		t.Fatalf("the answer: %+v, %v", dl, err)
	}
	for name, change := range map[string]func(m map[string]any){
		"another platform":     func(m map[string]any) { m["arch"] = "arm64" },
		"another name":         func(m map[string]any) { m["filename"] = "evil.zip" },
		"no SHA-256":           func(m map[string]any) { m["shasum"] = "abc" },
		"a file URL":           func(m map[string]any) { m["download_url"] = "file:///etc/passwd" },
		"a URL with user info": func(m map[string]any) { m["shasums_url"] = "https://u:p@registry.upstream.test/s" },
		"no JSON object":       func(m map[string]any) { clear(m) },
	} {
		m := map[string]any{}
		for k, v := range good {
			m[k] = v
		}
		change(m)
		doc := jsonOf(t, m)
		if len(m) == 0 {
			doc = []byte("[]")
		}
		_, err := parseUpstreamDownload(doc, base, rel, "linux", "amd64")
		if e, ok := errs.As(err); !ok || e.Status() != http.StatusBadGateway {
			t.Errorf("%s: %v, want 502", name, err)
		}
	}
}

// TestR_TF_015_TheMirrorDocuments: index.json lists each version with an empty object; a version document names each platform's zip as
// fileURL makes it, with h1: first where the zip is stored and zh: from the verified SHA256SUMS (R-TF-015). Milliseconds.
func TestR_TF_015_TheMirrorDocuments(t *testing.T) {
	idx, err := renderMirrorIndex([]string{"3.2.4", "3.2.3"})
	if err != nil || string(idx) != `{"versions":{"3.2.3":{},"3.2.4":{}}}` {
		t.Fatalf("index.json %s, %v", idx, err)
	}
	sum := sha256.Sum256([]byte("zip"))
	zh := `"zh:` + hex.EncodeToString(sum[:]) + `"`
	doc, err := renderMirrorVersion([]mirrorPlatform{
		{OS: "linux", Arch: "amd64", File: "a.zip", SHA256: sum[:], H1: "h1:x"},
		{OS: "darwin", Arch: "arm64", File: "b.zip", SHA256: sum[:]},
	}, func(f string) string { return "3.2.4/" + f + "?g" })
	want := `{"archives":{"darwin_arm64":{"url":"3.2.4/b.zip?g","hashes":[` + zh + `]},"linux_amd64":{"url":"3.2.4/a.zip?g","hashes":["h1:x",` + zh + `]}}}`
	if err != nil || string(doc) != want {
		t.Fatalf("version document\n%s\nwant\n%s", doc, want)
	}
}

// TestR_TF_016_AVersionThatDoesNotVerifyAnswers502: the version document of a version whose SHA256SUMS the upstream altered answers 502
// terraform_upstream_unverified, and no row of the version is written (Q-TF-14). Milliseconds, over the kit's fake upstream.
func TestR_TF_016_AVersionThatDoesNotVerifyAnswers502(t *testing.T) {
	up := upstream()
	p := MirrorFilePath(upstreamPkg, upstreamKept, upstreamProviderAddr.Release(upstreamKept).SumsName())
	up.Docs[p] = append(append([]byte(nil), up.Docs[p]...), strings.Repeat("0", 64)+"  x.zip\n"...)
	st := newMem()
	h := formattest.NewHost(Format{}, formattest.HostOptions{Data: st, Class: formats.Remote, RemoteURL: upstreamOrigin + "/", Remote: up})
	resp, err := h.Serve(context.Background(), http.MethodGet, upstreamMirror+upstreamKept+".json", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Code != http.StatusBadGateway || !strings.Contains(resp.Body.String(), errs.CodeTerraformUpstreamUnverified) {
		t.Fatalf("%d %s", resp.Code, resp.Body.String())
	}
	if len(st.versions) != 0 {
		t.Fatalf("rows after a refusal: %+v", st.versions)
	}
}

// TestR_TF_019_AMirroredProviderIsNamedByItsOriginAddress: the package name of a remote's provider is "<hostname>/<ns>/<type>" in lower
// case, the hostname with the port the clients write, never one without a "." or a port; a registry URL gives the hostname without
// the scheme's default port. Milliseconds.
func TestR_TF_019_AMirroredProviderIsNamedByItsOriginAddress(t *testing.T) {
	for in, want := range map[string]string{
		"registry.terraform.io/hashicorp/null":       "registry.terraform.io/hashicorp/null",
		"Registry.Terraform.IO/HashiCorp/Null":       "registry.terraform.io/hashicorp/null",
		"registry.localhost:8443/acme/tiny":          "registry.localhost:8443/acme/tiny",
		"registry.terraform.io:0/hashicorp/null":     "",
		"registry.terraform.io:08443/hashicorp/null": "",
		"registry..terraform.io/hashicorp/null":      "",
		"-registry.terraform.io/hashicorp/null":      "",
		"registry.terraform.io/hashicorp/null/extra": "",
	} {
		got, ok := names{}.Normalize(in)
		if (want != "") != ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v, want %q", in, got, ok, want)
		}
	}
	if _, ok := ParseMirrorProvider("localhost", "acme", "tiny"); ok {
		t.Error("a hostname without a \".\" or a port was taken")
	}
	for raw, want := range map[string]string{
		"https://registry.terraform.io/":    "registry.terraform.io",
		"https://Registry.Example:443/":     "registry.example",
		"https://registry.example:8443/v1/": "registry.example:8443",
		"http://registry.example:80/":       "registry.example",
	} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := UpstreamHostname(u); !ok || got != want {
			t.Errorf("UpstreamHostname(%s) = %q, %v, want %q", raw, got, ok, want)
		}
	}
}

func jsonOf(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// R-TF-016: a SHA256SUMS of 2 MB of line feeds is refused by the count of its lines, before anything is allocated per line; one of as
// many lines as Quader reads is read. Milliseconds; the 2 MB are made here.
func TestR_TF_016_TooManySumsAreCountedBeforeTheyAreTakenApart(t *testing.T) {
	data := bytes.Repeat([]byte("\n"), 2_000_000)
	var err error
	used := crafted.Allocated(func() { _, err = parseSums(data) })
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeTerraformUpstreamUnverified || !strings.Contains(e.Detail, "has more than 1024 lines") {
		t.Fatalf("%v, want 502 terraform_upstream_unverified", err)
	}
	if b, ok := errs.BoundOf(err); !ok || b != (errs.Bound{Key: errs.BoundSumsLines, Limit: maxSumsLines, Value: 2_000_000}) {
		t.Errorf("the bound %+v (%t)", b, ok)
	}
	if used > 2*uint64(len(data)) {
		t.Errorf("parseSums allocated %d bytes to refuse %d", used, len(data))
	}
	var at strings.Builder
	for i := range maxSumsLines {
		fmt.Fprintf(&at, "%064x  %d.zip\r\n", i, i)
	}
	if sums, err := parseSums([]byte(at.String())); err != nil || len(sums) != maxSumsLines {
		t.Errorf("a SHA256SUMS of %d lines: %d read, %v", maxSumsLines, len(sums), err)
	}
}

// TestR_TF_016_AProviderVersionLeavesTheListsWithItsLastCachedZip: a version a remote cached for two platforms stays listed while one zip is
// cached and leaves with the last, its verified row staying for the next fetch. Unit, the two zips of testdata/provider, a few hundred
// bytes each.
func TestR_TF_016_AProviderVersionLeavesTheListsWithItsLastCachedZip(t *testing.T) {
	ctx, st := t.Context(), newMem()
	h := formattest.NewHost(Format{}, formattest.HostOptions{Data: st, Class: formats.Remote, RemoteURL: upstreamOrigin + "/", Remote: upstream()})
	if err := cacheZip(upstreamKept)(h); err != nil {
		t.Fatal(err)
	}
	rel := upstreamProviderAddr.Release(upstreamKept)
	linux := MirrorFilePath(upstreamPkg, upstreamKept, rel.ZipName("linux", "amd64"))
	darwin := MirrorFilePath(upstreamPkg, upstreamKept, rel.ZipName("darwin", "arm64"))
	stored, _ := ParseMirrorPath(darwin)
	if _, err := h.Fill(ctx, formats.Path{Path: darwin}, "application/zip", readFile(t, darwinZip), &formats.Inspection{
		Package: upstreamPkg, Version: upstreamKept, Payload: &mirrorZip{stored: stored},
	}); err != nil {
		t.Fatal(err)
	}
	if err := h.Remove(ctx, nil, "delete", linux); err != nil {
		t.Fatal(err)
	}
	if left := h.StoredVersions(); len(left) != 1 || left[0].LeadPath != darwin {
		t.Fatalf("with one zip cached the remote lists %+v, want the version led by %s", left, darwin)
	}
	if err := h.Remove(ctx, nil, "delete", darwin); err != nil {
		t.Fatal(err)
	}
	if left := h.StoredVersions(); len(left) != 0 {
		t.Errorf("without a cached zip the remote lists %+v", left)
	}
	if found, err := st.PutRemoteFile(ctx, nil, h.Ref().ID, upstreamPkg, upstreamKept, rows.File{Name: rel.ZipName("linux", "amd64")}); err != nil || !found {
		t.Errorf("the version's verified row: %t %v, want it kept", found, err)
	}
}
