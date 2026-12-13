package terraform

import (
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// twoPlatforms is version 0.3.0 of acme/inventory with a zip for linux_amd64 and one for darwin_arm64.
func twoPlatforms() providerVersionDoc {
	return providerVersionDoc{
		Version: "0.3.0", Protocols: []string{"6.0"},
		Platforms: []providerPlatformDoc{
			{OS: "linux", Arch: "amd64", File: zipLinux, SHA256: sha("linux")},
			{OS: "darwin", Arch: "arm64", File: zipDarwin, SHA256: sha("darwin")},
		},
	}
}

// grantURL stands for the URL of a file with a download grant (R-EP-021).
func grantURL(file string) string {
	return "https://quader.example.com/api/terraform/infra/tf-local/v1/providers/acme/inventory/0.3.0/" + file + "?qdr_exp=1&qdr_tid=t&qdr_sig=v1.s"
}

func TestR_TF_007_TheVersionsOfAProvider(t *testing.T) {
	older := providerVersionDoc{Version: "0.2.0", Protocols: []string{"5.0"}, Platforms: []providerPlatformDoc{{OS: "linux", Arch: "amd64"}}}
	got, err := renderProviderVersions([]providerVersionDoc{twoPlatforms(), older})
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"versions":[` +
		`{"version":"0.3.0","protocols":["6.0"],"platforms":[{"os":"darwin","arch":"arm64"},{"os":"linux","arch":"amd64"}]},` +
		`{"version":"0.2.0","protocols":["5.0"],"platforms":[{"os":"linux","arch":"amd64"}]}]}`
	if string(got) != want {
		t.Errorf("versions =\n%s\nwant\n%s", got, want)
	}
	if got, _ := renderProviderVersions(nil); string(got) != `{"versions":[]}` {
		t.Errorf("no versions = %s", got)
	}
}

func TestR_TF_007_TheDownloadAnswerOfAPlatform(t *testing.T) {
	key := providerSigningKey{KeyID: "8A8662EDBF94A643", ASCIIArmor: "-----BEGIN PGP PUBLIC KEY BLOCK-----\n…"}
	got, err := renderProviderDownload(twoPlatforms(), inventory, "darwin", "arm64", grantURL, key)
	if err != nil {
		t.Fatal(err)
	}
	const base = "https://quader.example.com/api/terraform/infra/tf-local/v1/providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_"
	const grant = "?qdr_exp=1&qdr_tid=t&qdr_sig=v1.s"
	want := `{"protocols":["6.0"],"os":"darwin","arch":"arm64","filename":"terraform-provider-inventory_0.3.0_darwin_arm64.zip",` +
		`"download_url":"` + base + `darwin_arm64.zip` + grant + `",` +
		`"shasums_url":"` + base + `SHA256SUMS` + grant + `",` +
		`"shasums_signature_url":"` + base + `SHA256SUMS.sig` + grant + `",` +
		`"shasum":"26ce1a1580f693873b6268fef54c5f0d0607f2896cad02ce2894c0c899a11575",` +
		`"signing_keys":{"gpg_public_keys":[{"key_id":"8A8662EDBF94A643","ascii_armor":"-----BEGIN PGP PUBLIC KEY BLOCK-----\n…"}]}}`
	if string(got) != want {
		t.Errorf("download =\n%s\nwant\n%s", got, want)
	}

	_, err = renderProviderDownload(twoPlatforms(), inventory, "windows", "amd64", grantURL, key)
	if e, ok := errs.As(err); !ok || e.Kind != errs.NotFound || e.Detail != errs.DetailNotFound || !strings.Contains(e.Error(), "windows_amd64") {
		t.Errorf("a platform the version lacks = %v, want the 404 problem", err)
	}
}

// R-TF-007, R-TF-008: what a client does with the answer. It takes the keys of the download answer, checks the signature at
// shasums_signature_url over the SHA256SUMS at shasums_url, and finds the zip's SHA-256 in its line and in shasum.
func TestR_TF_008_TheServedSignatureVerifiesWithTheKeyOfTheDownloadAnswer(t *testing.T) {
	k := openpgptest.RSAKey(t)
	v := twoPlatforms()
	digests := map[string][]byte{}
	for _, p := range v.Platforms {
		digests[p.File] = p.SHA256
	}
	sums := renderSHA256SUMS(digests)
	sig, err := openpgp.DetachSignBinary(sums, []*openpgp.Key{k}, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	served := map[string][]byte{grantURL(inventory.SumsName()): sums, grantURL(inventory.SumsSigName()): sig}

	doc, err := renderProviderDownload(v, inventory, "linux", "amd64", grantURL, signingKeyOf(k.Certificate()))
	if err != nil {
		t.Fatal(err)
	}
	var answer providerDownloadJSON
	if err := json.Unmarshal(doc, &answer); err != nil {
		t.Fatal(err)
	}
	keys := answer.SigningKeys.GPGPublicKeys
	if len(keys) != 1 || keys[0].KeyID != openpgptest.RSAFingerprint[24:] {
		t.Fatalf("signing_keys = %+v, want exactly the signing key", answer.SigningKeys)
	}
	certs, err := openpgp.ParseCertificates([]byte(keys[0].ASCIIArmor), time.Now(), openpgp.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	signer, err := openpgp.VerifyDetached(served[answer.ShasumsURL], served[answer.ShasumsSignatureURL], certs, time.Now(), openpgp.Limits{})
	if err != nil || signer != openpgptest.RSAFingerprint {
		t.Fatalf("the served signature: signer %q, %v", signer, err)
	}
	line := answer.Shasum + "  " + answer.Filename + "\n"
	if !strings.Contains(string(served[answer.ShasumsURL]), line) || answer.Shasum != hex.EncodeToString(sha("linux")) {
		t.Errorf("the zip's line %q is not in the signed SHA256SUMS", line)
	}
}
