package vsx

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"text/template"

	"github.com/guided-traffic/quader/internal/formats"
)

// renderSetup runs a template with the identity quoting functions of the API.
func renderSetup(t *testing.T, tpl formats.SetupTemplate, d formats.SetupData) string {
	t.Helper()
	id := func(v string) string { return v }
	tm, err := template.New(tpl.ID).Option("missingkey=error").Funcs(template.FuncMap{"shell": id}).Funcs(formats.SetupFuncs()).Parse(tpl.Template)
	if err != nil {
		t.Fatalf("%s: %v", tpl.ID, err)
	}
	var b bytes.Buffer
	if err := tm.Execute(&b, d); err != nil {
		t.Fatalf("%s: %v", tpl.ID, err)
	}
	return b.String()
}

// TestR_VSX_024_EverySnippetWithAPublicAndAPrivateRepository renders every template of a remote for a public and a private repository
// against R-VSX-024's forms (Q-VSX-71): VSCodium's five variables and the same as its product.json, code-server's EXTENSIONS_GALLERY with
// authorizationHeaderToken from the token's reference only where the repository is not public, Kiro's policy, Devin Desktop's two settings,
// Theia's and ovsx's registry URL, and the installs. The JSON of code-server, VSCodium and Kiro parses once the token's line is dropped
// (the mode none) or filled. No snippet holds a credential but code-server's reference. Strings, under a millisecond.
func TestR_VSX_024_EverySnippetWithAPublicAndAPrivateRepository(t *testing.T) {
	const repo = "https://q-1.example.com:8443/api/vsx/acme/open-vsx/"
	const base = "https://q-1.example.com:8443/api/vsx/acme/open-vsx"
	members := `"serviceUrl": "` + repo + `vscode/gallery",` + "\n" +
		`"itemUrl": "` + repo + `vscode/item",` + "\n" +
		`"extensionUrlTemplate": "` + repo + `vscode/gallery/{publisher}/{name}/latest",` + "\n" +
		`"resourceUrlTemplate": "` + repo + `vscode/unpkg/{publisher}/{name}/{version}/{path}",` + "\n" +
		`"controlUrl": "` + repo + `vscode/control"` + "\n"
	indent := func(s, by string) string {
		return by + strings.ReplaceAll(strings.TrimSuffix(s, "\n"), "\n", "\n"+by) + "\n"
	}
	want := func(public bool) map[string]string {
		token := "  \"" + headerTokenMember + "\": \"" + formats.SetupTokenRef + "\",\n"
		if public {
			token = ""
		}
		return map[string]string{
			"vscodium.env.configure": "export VSCODE_GALLERY_SERVICE_URL=" + repo + "vscode/gallery\n" +
				"export VSCODE_GALLERY_ITEM_URL=" + repo + "vscode/item\n" +
				"export VSCODE_GALLERY_EXTENSION_URL_TEMPLATE=" + repo + "vscode/gallery/{publisher}/{name}/latest\n" +
				"export VSCODE_GALLERY_RESOURCE_URL_TEMPLATE=" + repo + "vscode/unpkg/{publisher}/{name}/{version}/{path}\n" +
				"export VSCODE_GALLERY_CONTROL_URL=" + repo + "vscode/control\n",
			"vscodium.product.configure":       "{\n  \"extensionsGallery\": {\n" + indent(members, "    ") + "  }\n}\n",
			"vscodium.install":                 "codium --install-extension <package>\n",
			"code-server.env.configure":        "EXTENSIONS_GALLERY=$(cat <<EOF\n{\n" + token + indent(members, "  ") + "}\nEOF\n)\nexport EXTENSIONS_GALLERY\n",
			"code-server.install":              "code-server --install-extension <package>\n",
			"kiro.policy.configure":            "{\n  \"ExtensionGalleryServiceUrl\": \"" + repo + "vscode/gallery\"\n}\n",
			"kiro.install":                     "<package>\n",
			"devin-desktop.settings.configure": "\"devin.marketplaceExtensionGalleryServiceURL\": \"" + repo + "vscode/gallery\",\n\"devin.marketplaceGalleryItemURL\": \"" + repo + "vscode/item\"\n",
			"devin-desktop.install":            "<package>\n",
			"theia.env.configure":              "export VSX_REGISTRY_URL=" + base + "\n",
			"theia.install":                    "<package>\n",
			"ovsx.env.configure":               "export OVSX_REGISTRY_URL=" + base + "\n",
			"ovsx.install":                     "ovsx get <package> --registryUrl " + base + "\n",
		}
	}
	f := New()
	for _, public := range []bool{false, true} {
		d := formats.SetupData{RegistryURL: repo, Repository: "acme/open-vsx", Project: "acme", Key: "open-vsx", RequiresAuth: !public, Anonymous: public}
		left := want(public)
		for _, tpl := range formats.SetupTemplatesOf(f, formats.Remote) {
			got := renderSetup(t, tpl, d)
			if w, ok := left[tpl.ID]; !ok || got != w {
				t.Errorf("public %v: %s =\n%s\nwant (%v)\n%s", public, tpl.ID, got, ok, w)
			}
			delete(left, tpl.ID)
			if strings.Contains(got, formats.SetupTokenRef) != (tpl.ID == "code-server.env.configure" && !public) {
				t.Errorf("public %v: %s holds the token's reference: %v", public, tpl.ID, strings.Contains(got, formats.SetupTokenRef))
			}
			if strings.Contains(got, "@") {
				t.Errorf("public %v: %s puts a user in a URL:\n%s", public, tpl.ID, got)
			}
			if body, ok := jsonOf(tpl, got); ok && !json.Valid([]byte(body)) {
				t.Errorf("public %v: %s writes JSON that does not parse:\n%s", public, tpl.ID, body)
			}
		}
		for id := range left {
			t.Errorf("public %v: no template %s", public, id)
		}
	}
}

// TestR_VSX_034_ALocalAndAVirtualArePublishedToWithOvsx holds the setup of a local and a virtual repository (R-VSX-034): the snippets of a
// remote, and ovsx's publish with the token from the environment and never by --pat, against the repository's own URL; a remote has none.
// The guide for a virtual asks that the repository and every member be public, names --skip-duplicate, and the claim of a publisher's name.
// Strings, under a millisecond.
func TestR_VSX_034_ALocalAndAVirtualArePublishedToWithOvsx(t *testing.T) {
	f := New()
	d := formats.SetupData{RegistryURL: "https://q-1.example.com:8443/api/vsx/acme/tools/", Repository: "acme/tools", Project: "acme", Key: "tools", Anonymous: true}
	want := "export OVSX_PAT=\"" + formats.SetupTokenRef + "\"\nnpx ovsx@1.5.0 publish acme.hello-1.0.0.vsix --registryUrl https://q-1.example.com:8443/api/vsx/acme/tools\n"
	remote := len(formats.SetupTemplatesOf(f, formats.Remote))
	for _, class := range []formats.Class{formats.Local, formats.Virtual, formats.Remote} {
		var publishes []string
		tpls := formats.SetupTemplatesOf(f, class)
		for _, tpl := range tpls {
			if got := renderSetup(t, tpl, d); tpl.Section == "publish" && strings.TrimSpace(got) != "" {
				publishes = append(publishes, tpl.ID+"\n"+got)
			}
		}
		if class == formats.Remote {
			if len(publishes) != 0 {
				t.Errorf("a remote offers a publish: %q", publishes)
			}
			continue
		}
		// The publish of a pipeline renders nothing where the CI exchange names no audience (TestR_VSX_034_APipelinePublishesWithoutAToken).
		if len(tpls) != remote+3 || len(publishes) != 1 || publishes[0] != "ovsx.publish\n"+want {
			t.Errorf("%s: %d snippets (a remote has %d), publish %q, want %q", class, len(tpls), remote, publishes, want)
		}
	}
	guide := func(class formats.Class, client string) string {
		var b strings.Builder
		for _, s := range f.Guide() {
			if len(s.Classes) > 0 && !slices.Contains(s.Classes, class) {
				continue
			}
			out, err := formats.ExecuteGuide(s, formats.GuideData{SetupData: d, Class: class, Client: client, TokenEnvVar: "QUADER_TOKEN"})
			if err != nil {
				t.Fatalf("%s, %s: %v", class, client, err)
			}
			b.WriteString(out)
		}
		return b.String()
	}
	for _, client := range []string{ClientVSCodium, ClientOVSX} {
		g := guide(formats.Virtual, client)
		for _, part := range []string{"the level of every member must be **Public**", "`--skip-duplicate`", "claims `<publisher>.*`", "Do not pass the token with `--pat`"} {
			if !strings.Contains(g, part) {
				t.Errorf("a virtual's guide for %s does not say %q", client, part)
			}
		}
	}
	if g := guide(formats.Local, ClientOVSX); !strings.Contains(g, "**No signature**") || strings.Contains(g, "every member") {
		t.Errorf("a local's guide: %s", g)
	}
}

// jsonOf is the JSON a rendered snippet writes, with the token's reference filled by a value and its line dropped by the mode none alike:
// a file's content, or code-server's heredoc; false for a snippet that writes none.
func jsonOf(tpl formats.SetupTemplate, got string) (string, bool) {
	switch {
	case tpl.File == "product.json" || tpl.File == "/etc/kiro/policy.json":
		return got, true
	case tpl.Client == ClientCodeServer && tpl.Section == "configure":
		body := strings.TrimSuffix(strings.TrimPrefix(got, "EXTENSIONS_GALLERY=$(cat <<EOF\n"), "EOF\n)\nexport EXTENSIONS_GALLERY\n")
		return strings.ReplaceAll(body, formats.SetupTokenRef, "x"), true
	}
	return "", false
}

// TestR_VSX_024_TheInstallTakesAVersion holds the version forms of the CLI installs: VSCodium and code-server append "@<version>" (the
// API's default, `--install-extension <id>@<version>` [V-run]), ovsx names it with --versionRange [V-doc]. Strings, under a millisecond.
func TestR_VSX_024_TheInstallTakesAVersion(t *testing.T) {
	want := map[string]string{"vscodium.install": "", "code-server.install": "", "ovsx.install": " --versionRange <version>"}
	for _, tpl := range New().SetupTemplates() {
		if w, ok := want[tpl.ID]; ok && tpl.VersionSpec != w {
			t.Errorf("%s: VersionSpec %q, want %q", tpl.ID, tpl.VersionSpec, w)
		}
	}
}

// TestR_VSX_005_TheSetupNamesNoVSCodeConfiguration holds R-VSX-005 (Q-VSX-5): no client is VS Code, no snippet writes its setting
// `extensions.gallery.serviceUrl`, runs its CLI `code`, or names Microsoft's Marketplace; the guide names VS Code in one paragraph for every
// client. Strings, under a millisecond.
func TestR_VSX_005_TheSetupNamesNoVSCodeConfiguration(t *testing.T) {
	f := New()
	for _, c := range f.Descriptor().Clients {
		if strings.Contains(strings.ToLower(c.ID+c.DisplayName), "vs code") || c.ID == "code" || c.ID == "vscode" {
			t.Errorf("client %s (%s) is VS Code", c.ID, c.DisplayName)
		}
	}
	d := formats.SetupData{RegistryURL: "https://q.example.com/api/vsx/acme/open-vsx/", RequiresAuth: true}
	for _, tpl := range f.SetupTemplates() {
		got := renderSetup(t, tpl, d)
		for _, bad := range []string{"extensions.gallery", "marketplace.visualstudio.com", "\ncode ", "code --install-extension"} {
			if strings.Contains("\n"+got, bad) && !strings.Contains(got, "code-server --install-extension") {
				t.Errorf("%s names VS Code's configuration %q:\n%s", tpl.ID, bad, got)
			}
		}
	}
	for _, c := range f.Descriptor().Clients {
		for _, s := range f.Guide() {
			if s.Topic != formats.GuideConfigure {
				continue
			}
			out, err := formats.ExecuteGuide(s, formats.GuideData{SetupData: d, Class: formats.Remote, Client: c.ID, TokenEnvVar: "QUADER_TOKEN"})
			if err != nil || !strings.Contains(out, "VS Code itself is not offered") {
				t.Errorf("the configure section for %s does not name VS Code (%v):\n%s", c.ID, err, out)
			}
		}
	}
}

// TestR_VSX_034_APipelinePublishesWithoutAToken holds the publish of a pipeline by trusted publishing beside the token's (R-VSX-034,
// Q-VSX-108): a GitHub Actions job that may request an ID token and names the exchange's audience in OVSX_OIDC_AUDIENCE, and a GitLab CI
// job whose id_tokens puts a token of that audience into OVSX_ID_TOKEN; neither holds a credential, and both render nothing where the
// CI exchange is off. Strings, under a millisecond.
func TestR_VSX_034_APipelinePublishesWithoutAToken(t *testing.T) {
	f := New()
	d := formats.SetupData{
		RegistryURL: "https://q-1.example.com:8443/api/vsx/acme/tools/", Repository: "acme/tools", Project: "acme", Key: "tools",
		CIAudience: "https://quader.example.com",
	}
	want := map[string]string{
		"ovsx.github-actions.publish": `jobs:
  publish:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      id-token: write
    steps:
      - uses: actions/checkout@v7
      - run: npx ovsx@1.5.0 publish acme.hello-1.0.0.vsix --registryUrl https://q-1.example.com:8443/api/vsx/acme/tools --trusted-publishing
        env:
          OVSX_OIDC_AUDIENCE: https://quader.example.com
`,
		"ovsx.gitlab-ci.publish": `publish-extension:
  image: node:24-bookworm
  id_tokens:
    OVSX_ID_TOKEN:
      aud: https://quader.example.com
  script:
    - npx ovsx@1.5.0 publish acme.hello-1.0.0.vsix --registryUrl https://q-1.example.com:8443/api/vsx/acme/tools --trusted-publishing
  rules:
    - if: $CI_COMMIT_TAG && $CI_COMMIT_REF_PROTECTED == "true"
`,
	}
	for _, class := range []formats.Class{formats.Local, formats.Virtual} {
		seen := 0
		for _, tpl := range formats.SetupTemplatesOf(f, class) {
			w, ok := want[tpl.ID]
			if !ok {
				continue
			}
			seen++
			if got := renderSetup(t, tpl, d); got != w {
				t.Errorf("%s %s:\n%s\nwant\n%s", class, tpl.ID, got, w)
			}
			off := d
			off.CIAudience = ""
			if got := renderSetup(t, tpl, off); strings.TrimSpace(got) != "" {
				t.Errorf("%s %s without the exchange: %q", class, tpl.ID, got)
			}
		}
		if seen != len(want) {
			t.Errorf("%s: %d of the pipeline's templates", class, seen)
		}
	}
}
