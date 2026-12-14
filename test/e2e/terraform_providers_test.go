//go:build e2e

package e2e

// The provider journey of formats/terraform.md R-TF-014, run by the setup snippets the API renders for the set's repository (R-TF-012),
// unchanged: the publish snippet uploads the release directory of a two-platform provider with curl, and each client installs it with
// `init` from the bound host. The release is the snippet's own example, acme/inventory 0.3.0 in dist, so not a word of the snippet is
// replaced. Each client verifies the SHA256SUMS Quader writes against the signature Quader makes with the repository's key (R-TF-008),
// names that key's ID, and writes both platforms' zh: hashes and the h1: hash of the package it unpacked into its lock file (R-TF-007).

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

const (
	tfProvider        = "acme/inventory"
	tfProviderVersion = "0.3.0"
	tfProviderMarker  = "inventory-of-the-e2e-set"
)

// tfProviderPlatforms are the platforms of the release: the kind cluster's nodes run one of the two, on a runner amd64, on an Apple
// machine arm64, so each client installs one and locks both.
var tfProviderPlatforms = []string{"linux_amd64", "linux_arm64"}

// tfProviderZip is the zip of one platform of a version: a shell script named as the provider's executable, which `init` verifies and
// unpacks but never runs (formats/terraform.md, Test plan). Its text names the marker and the platform, so the two zips' hashes differ and
// the unpacked file shows which one the client chose: about 200 bytes.
func tfProviderZip(t testing.TB, version, marker, platform string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	h := &zip.FileHeader{Name: "terraform-provider-inventory_v" + version, Method: zip.Deflate}
	h.SetMode(0o755)
	w, err := zw.CreateHeader(h)
	if err == nil {
		_, err = fmt.Fprintf(w, "#!/bin/sh\necho %s %s\n", marker, platform)
	}
	if err == nil {
		err = zw.Close()
	}
	if err != nil {
		t.Fatalf("the zip of %s: %v", platform, err)
	}
	return b.Bytes()
}

// tfProviderRelease is the script that writes the release directory of a version the publish snippet reads (its example dist): the two
// zips and the manifest that names the plugin protocol, as goreleaser names them. The publisher's own SHA256SUMS and signature are left
// out, which the snippet allows: Quader writes and signs its own.
func tfProviderRelease(t testing.TB, version, marker string) string {
	t.Helper()
	files := map[string][]byte{
		"terraform-provider-inventory_" + version + "_manifest.json": []byte(`{"version":1,"metadata":{"protocol_versions":["5.0"]}}`),
	}
	for _, p := range tfProviderPlatforms {
		files["terraform-provider-inventory_"+version+"_"+p+".zip"] = tfProviderZip(t, version, marker, p)
	}
	script := "mkdir dist\n"
	for name, body := range files {
		script += "printf %s " + base64.StdEncoding.EncodeToString(body) + " | base64 -d >dist/" + name + "\n"
	}
	return script
}

// tfPublished is the answer of the provider's publish (R-TF-006): the key that signed it and each platform's hashes.
type tfPublished struct {
	Protocols []string `json:"protocols"`
	KeyID     string   `json:"keyId"`
	Platforms []struct {
		OS   string `json:"os"`
		Arch string `json:"arch"`
		ZH   string `json:"zh"`
		H1   string `json:"h1"`
	} `json:"platforms"`
}

// TestTerraformProviders: the publish snippet uploads the two-platform provider; each client installs it from the bound host with the
// snippets of its own setup, verified by the repository's key.
//
// e2e, set terraform: one upload of under 1 KB and three `init` of one provider each; a few seconds per client beyond the fixture.
func TestTerraformProviders(t *testing.T) {
	fx := tfFx(t)
	fx.repo(t, tfRepo)
	start := time.Now()

	var pub tfPublished
	t.Run("R-TF-006 R-TF-012 the publish snippet uploads a provider's release directory with curl", func(t *testing.T) {
		publish := fx.setupSnippets(t, tfRepo, tfTerraform.cli, tfProvider, tfProviderVersion)["terraform.publish.provider"]
		if want := "upload/providers/" + tfProvider + "/" + tfProviderVersion; !strings.Contains(publish, want) {
			t.Fatalf("the publish snippet does not name %s:\n%s", want, publish)
		}
		out := fx.must(t, tfTerraform, "set -e\n"+tfProviderRelease(t, tfProviderVersion, tfProviderMarker)+publish)
		if i := strings.IndexByte(out, '{'); i < 0 || json.Unmarshal([]byte(out[i:]), &pub) != nil {
			t.Fatalf("the publish printed no answer of the expected shape:\n%s", tailLines(out, 20))
		}
		if len(pub.Platforms) != len(tfProviderPlatforms) || strings.Join(pub.Protocols, ",") != "5.0" || pub.KeyID == "" {
			t.Fatalf("the publish answered %+v, want two platforms, the protocol 5.0 and the key's ID", pub)
		}
		// the key the answer names is the repository's primary key, which its panel lists (R-TF-008)
		var keys struct {
			Keys []struct {
				KeyID string `json:"keyId"`
				State string `json:"state"`
			} `json:"keys"`
		}
		fx.adm.get(repoAPI(tfRepo)+"/terraform/signing-keys").want(t, "the signing keys of "+tfRepo, 200).JSON(t, &keys)
		if len(keys.Keys) != 1 || keys.Keys[0].KeyID != pub.KeyID || keys.Keys[0].State != "primary" {
			t.Errorf("the repository's keys are %+v, the publish names %s", keys.Keys, pub.KeyID)
		}
	})
	if t.Failed() {
		return
	}

	for _, tc := range tfProviderClients {
		t.Run("R-TF-007 R-TF-008 R-TF-014 "+tc.img.name+" installs the provider from the bound host, verified by the repository's key", func(t *testing.T) {
			caseStart := time.Now()
			script := fx.installScript(t, tc, tfProviderVersion) +
				"echo \"platform: $(uname -m)\"\n" +
				"cat .terraform/providers/" + tfBoundHost + "/" + tfProvider + "/" + tfProviderVersion + "/linux_*/terraform-provider-inventory_v" + tfProviderVersion + "\n" +
				"cat .terraform.lock.hcl\n"
			out := tfPlain(fx.must(t, tc.img, script))

			// each client reports the signer once it has verified the signature with the key of the download answer
			t.Logf("%s: %s", tc.img.name, firstLineWith(out, "Installed "))
			if !strings.Contains(out, "signed, key ID "+pub.KeyID+")") {
				t.Errorf("%s does not name the repository's key %s as the signer:\n%s", tc.img.name, pub.KeyID, tailLines(out, 30))
			}
			installed := map[string]string{"x86_64": "linux_amd64", "aarch64": "linux_arm64"}[strings.TrimPrefix(firstLineWith(out, "platform: "), "platform: ")]
			if !strings.Contains(out, tfProviderMarker+" "+installed) {
				t.Errorf("%s did not unpack the zip of its platform %q:\n%s", tc.img.name, installed, tailLines(out, 30))
			}
			for _, p := range pub.Platforms {
				if !strings.Contains(out, `"`+p.ZH+`"`) {
					t.Errorf("the lock file of %s does not hold %s of %s_%s", tc.img.name, p.ZH, p.OS, p.Arch)
				}
				if p.OS+"_"+p.Arch == installed && !strings.Contains(out, `"`+p.H1+`"`) {
					t.Errorf("the lock file of %s does not hold %s of the package it unpacked", tc.img.name, p.H1)
				}
			}
			t.Logf("%s: the case took %s", tc.img.name, time.Since(caseStart).Round(100*time.Millisecond))
		})
	}
	t.Logf("terraform: the provider cases took %s beyond the fixture of the set", time.Since(start).Round(100*time.Millisecond))
}

// tfProviderClient is one client of the provider cases with the configure snippet it is set up with.
type tfProviderClient struct {
	img       tfImage
	configure string // the id of the configure snippet
}

// tfProviderClients are the three clients, each with the configure snippet of its own setup.
var tfProviderClients = []tfProviderClient{
	{tfTerraform15, "terraform.configure.token-env"},
	{tfTerraform, "terraform.configure.token-env"},
	{tfTofu, "tofu.configure.tofurc"},
}

// installScript is the script that installs a version of the provider with the snippets of the client's setup, unchanged: configure,
// versions.tf and init.
func (fx *tfFixture) installScript(t testing.TB, c tfProviderClient, version string) string {
	t.Helper()
	snippets := fx.setupSnippets(t, tfRepo, c.img.cli, tfProvider, version)
	configure, provider, init := snippets[c.configure], snippets[c.img.cli+".install.provider"], snippets[c.img.cli+".install.init"]
	for id, s := range map[string]string{c.configure: configure, "install.provider": provider, "install.init": init} {
		if s == "" {
			t.Fatalf("the setup of %s for %s has no snippet %s: %v", tfRepo, c.img.cli, id, snippets)
		}
	}
	return "set -e\n" + configure + "printf %s " + shellQuoteWord(provider) + " >versions.tf\n" + init
}
