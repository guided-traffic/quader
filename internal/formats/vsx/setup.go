package vsx

import "github.com/guided-traffic/quader/internal/formats"

// The clients of the format (R-VSX-004): the editors and tools whose gallery or registry URL Quader's setup can name without a change
// to the installed program. VS Code is none of them (R-VSX-005, Q-VSX-5).
const (
	ClientVSCodium   = "vscodium"
	ClientCodeServer = "code-server"
	ClientKiro       = "kiro"
	ClientDevin      = "devin-desktop"
	ClientTheia      = "theia"
	ClientOVSX       = "ovsx"
)

// clients are the clients of the format, each with the major of the build run against a stand-in gallery on 2026-12-20 (formats/vsx.md,
// the table of client behaviour [V-run] and [V-doc]). Devin Desktop names no major: its settings are read from its page, never run
// (H-4443), and the setup marks it as not tested by Quader (R-VSX-024, Q-VSX-71).
func clients() []formats.Client {
	return []formats.Client{
		{ID: ClientVSCodium, DisplayName: "VSCodium", Versions: []string{"1"}},
		{ID: ClientCodeServer, DisplayName: "code-server", Versions: []string{"4"}},
		{ID: ClientKiro, DisplayName: "Kiro", Versions: []string{"1"}},
		{ID: ClientDevin, DisplayName: "Devin Desktop"},
		{ID: ClientTheia, DisplayName: "Theia", Versions: []string{"1"}},
		{ID: ClientOVSX, DisplayName: "ovsx", Versions: []string{"1"}},
	}
}

// headerTokenMember is the member of code-server's gallery whose value it sends as `Authorization: Bearer` (R-VSX-004): it reads like a
// credential to kit check 8 and is a name.
const headerTokenMember = "authorizationHeaderToken" //nolint:gosec // the name of a JSON member, not a credential

// exampleVSIX is the file of the publish's example, which the reader replaces with their own.
const exampleVSIX = "acme.hello-1.0.0.vsix"

// The names of the CI systems' ID token the publish of a pipeline spells (Q-VSX-108): GitHub's permission, GitLab's keyword and the variable
// ovsx reads the token from. Each is a name, never a value.
const (
	githubIDTokenPermission = "id-token"
	gitlabIDTokens          = "id_tokens"
	ovsxIDTokenVariable     = "OVSX_ID_TOKEN" //nolint:gosec // the name of an environment variable, not a credential
)

func optionNames() []string {
	return []string{headerTokenMember, githubIDTokenPermission, gitlabIDTokens, ovsxIDTokenVariable}
}

// The addresses of the gallery below the repository (R-VSX-002, R-VSX-024): the service, an extension's page, the newest version of an
// extension, a file of a version, and the control manifest. A template prints each from RegistryURL, which ends in a slash.
const (
	setupGallery  = `(print .RegistryURL "vscode/gallery")`
	setupItem     = `(print .RegistryURL "vscode/item")`
	setupLatest   = `(print .RegistryURL "vscode/gallery/{publisher}/{name}/latest")`
	setupResource = `(print .RegistryURL "vscode/unpkg/{publisher}/{name}/{version}/{path}")`
	setupControl  = `(print .RegistryURL "vscode/control")`
)

// galleryJSON is product.json's `extensionsGallery` with the five members, each line indented by indent; first is a line that stands
// before them (code-server's token), "" for none.
func galleryJSON(indent, first string) string {
	return "{\n" + first +
		indent + `"serviceUrl": "{{` + setupGallery + `}}",` + "\n" +
		indent + `"itemUrl": "{{` + setupItem + `}}",` + "\n" +
		indent + `"extensionUrlTemplate": "{{` + setupLatest + `}}",` + "\n" +
		indent + `"resourceUrlTemplate": "{{` + setupResource + `}}",` + "\n" +
		indent + `"controlUrl": "{{` + setupControl + `}}"` + "\n"
}

// SetupTemplates are the setup snippets of R-VSX-024 (Q-VSX-71). A template sees [formats.SetupData] and never a token.
//
//	VSCodium     the five VSCODE_GALLERY_* variables; in a fold the same as the user's product.json
//	code-server  EXTENSIONS_GALLERY, a JSON of the five members, with authorizationHeaderToken from the token's variable on a repository
//	             that is not readable without one; the token's line is the first member, so the mode none drops it and the JSON holds
//	Kiro         the policy ExtensionGalleryServiceUrl in /etc/kiro/policy.json (https only, Kiro's rule)
//	Devin        the two user settings, then a restart; not tested by Quader (H-4443)
//	Theia        VSX_REGISTRY_URL of its backend
//	ovsx         OVSX_REGISTRY_URL, and `ovsx get <id> --registryUrl <repo>`; on a local and a virtual repository the publish, with the
//	             token in OVSX_PAT from the reader's variable and never on the command line, which a process list shows (R-VSX-034); the
//	             API leaves it out where the caller has nothing to publish to, a virtual without a deploy target among them. Beside it
//	             the publish of a pipeline without a token, by trusted publishing (R-VSX-027, Q-VSX-108): a GitHub Actions job that may
//	             request an ID token, with OVSX_OIDC_AUDIENCE, and a GitLab CI job whose id_tokens names OVSX_ID_TOKEN, each for the
//	             audience of SetupData.CIAudience; both render nothing where the exchange is off
//
// The install of VSCodium and code-server is their CLI's `--install-extension <id>[@<version>]`, which reads the gallery they are set up
// with [V-run]; Kiro's CLI ignores the policy and asks open-vsx.org [V-run], and Devin Desktop and Theia have no CLI that installs from
// a gallery, so their install is the extension's ID to search the Extensions view for. A version page offers the CLI clients alone (the
// web's clientsOfKind). No snippet holds a token's value or a credential in a URL, and none changes a program's installation (Q-VSX-4).
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	codeServer := "EXTENSIONS_GALLERY=$(cat <<EOF\n" +
		galleryJSON("  ", "{{if .RequiresAuth}}  \""+headerTokenMember+"\": \""+formats.SetupTokenRef+"\",\n{{end}}") + "}\nEOF\n)\nexport EXTENSIONS_GALLERY\n"
	return []formats.SetupTemplate{
		{
			ID: "vscodium.env.configure", Client: ClientVSCodium, Section: "configure", Lang: "shell",
			Template: "export VSCODE_GALLERY_SERVICE_URL={{shell " + setupGallery + "}}\n" +
				"export VSCODE_GALLERY_ITEM_URL={{shell " + setupItem + "}}\n" +
				"export VSCODE_GALLERY_EXTENSION_URL_TEMPLATE={{shell " + setupLatest + "}}\n" +
				"export VSCODE_GALLERY_RESOURCE_URL_TEMPLATE={{shell " + setupResource + "}}\n" +
				"export VSCODE_GALLERY_CONTROL_URL={{shell " + setupControl + "}}\n",
		},
		{
			ID: "vscodium.product.configure", Client: ClientVSCodium, Section: "configure", Lang: "text", File: "product.json", FileIs: formats.FileWhole,
			Template: "{\n  \"extensionsGallery\": " + galleryJSON("    ", "") + "  }\n}\n",
		},
		{ID: "vscodium.install", Client: ClientVSCodium, Section: "install", Lang: "shell", Template: "codium --install-extension " + formats.SetupPackageRef + "\n"},
		{ID: "code-server.env.configure", Client: ClientCodeServer, Section: "configure", Lang: "shell", Template: codeServer},
		{ID: "code-server.install", Client: ClientCodeServer, Section: "install", Lang: "shell", Template: "code-server --install-extension " + formats.SetupPackageRef + "\n"},
		{
			ID: "kiro.policy.configure", Client: ClientKiro, Section: "configure", Lang: "text", File: "/etc/kiro/policy.json", FileIs: formats.FileWhole,
			Template: "{\n  \"ExtensionGalleryServiceUrl\": \"{{" + setupGallery + "}}\"\n}\n",
		},
		{ID: "kiro.install", Client: ClientKiro, Section: "install", Lang: "text", Template: formats.SetupPackageRef + "\n"},
		{
			ID: "devin-desktop.settings.configure", Client: ClientDevin, Section: "configure", Lang: "text", File: "settings.json", FileIs: formats.FilePart,
			Template: "\"devin.marketplaceExtensionGalleryServiceURL\": \"{{" + setupGallery + "}}\",\n" +
				"\"devin.marketplaceGalleryItemURL\": \"{{" + setupItem + "}}\"\n",
		},
		{ID: "devin-desktop.install", Client: ClientDevin, Section: "install", Lang: "text", Template: formats.SetupPackageRef + "\n"},
		{ID: "theia.env.configure", Client: ClientTheia, Section: "configure", Lang: "shell", Template: "export VSX_REGISTRY_URL={{shell (trimslash .RegistryURL)}}\n"},
		{ID: "theia.install", Client: ClientTheia, Section: "install", Lang: "text", Template: formats.SetupPackageRef + "\n"},
		{ID: "ovsx.env.configure", Client: ClientOVSX, Section: "configure", Lang: "shell", Template: "export OVSX_REGISTRY_URL={{shell (trimslash .RegistryURL)}}\n"},
		{
			// ovsx 1.5.0's get takes the version as --versionRange, "an exact version or a version range" [V-doc] main.js.
			ID: "ovsx.install", Client: ClientOVSX, Section: "install", Lang: "shell", VersionSpec: " --versionRange " + formats.SetupVersionRef,
			Template: "ovsx get " + formats.SetupPackageRef + " --registryUrl {{shell (trimslash .RegistryURL)}}\n",
		},
		{
			ID: "ovsx.publish", Client: ClientOVSX, Section: "publish", Lang: "shell", Classes: []formats.Class{formats.Local, formats.Virtual},
			Template: "export OVSX_PAT=\"" + formats.SetupTokenRef + "\"\nnpx ovsx@1.5.0 publish " + exampleVSIX + " --registryUrl {{shell (trimslash .RegistryURL)}}\n",
			Examples: []string{exampleVSIX},
		},
		{
			// ovsx asks GitHub for an ID token of OVSX_OIDC_AUDIENCE, posts it to the repository's exchange and publishes with the token
			// it gets [V-doc] trusted-publishing.ts, oidc.ts; the audience is named, because the constant api/version names none (Q-VSX-111)
			// and ovsx then asks for the registry URL, which no issuer's default allows.
			ID: "ovsx.github-actions.publish", Client: ClientOVSX, Section: "publish", Lang: "yaml", File: ".github/workflows/publish.yml", FileIs: formats.FilePart,
			Classes: []formats.Class{formats.Local, formats.Virtual},
			Template: "{{if .CIAudience}}" + `jobs:
  publish:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      id-token: write
    steps:
      - uses: actions/checkout@v7
      - run: npx ovsx@1.5.0 publish ` + exampleVSIX + ` --registryUrl {{shell (trimslash .RegistryURL)}} --trusted-publishing
        env:
          OVSX_OIDC_AUDIENCE: {{.CIAudience}}
{{end}}`,
			Examples: []string{exampleVSIX},
		},
		{
			// GitLab puts the ID token of id_tokens into the variable it names; ovsx reads OVSX_ID_TOKEN [V-doc] util.ts, oidc.ts.
			ID: "ovsx.gitlab-ci.publish", Client: ClientOVSX, Section: "publish", Lang: "yaml", File: ".gitlab-ci.yml", FileIs: formats.FilePart,
			Classes: []formats.Class{formats.Local, formats.Virtual},
			Template: "{{if .CIAudience}}" + `publish-extension:
  image: node:24-bookworm
  id_tokens:
    OVSX_ID_TOKEN:
      aud: {{.CIAudience}}
  script:
    - npx ovsx@1.5.0 publish ` + exampleVSIX + ` --registryUrl {{shell (trimslash .RegistryURL)}} --trusted-publishing
  rules:
    - if: $CI_COMMIT_TAG && $CI_COMMIT_REF_PROTECTED == "true"
{{end}}`,
			Examples: []string{exampleVSIX},
		},
	}
}
