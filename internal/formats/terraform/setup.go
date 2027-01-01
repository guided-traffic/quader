package terraform

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// tokenPrefix is the prefix of the variable both clients read the token of a registry's host from (R-TF-009): TF_TOKEN_<host>, the
// host written by the template function hostvar.
const tokenPrefix = "TF_TOKEN_" //nolint:gosec // the prefix of an environment variable's name, not a credential

// optionNames are what the templates spell although it reads like a credential (kit check 8): the variable's prefix and the key of the
// CLI configuration's credentials block. Neither is a value.
func optionNames() []string { return []string{tokenPrefix, "token = "} }

// The examples the snippets write where the reader writes their own module or provider (R-API-030): a module's address, the archive
// and the directory it is packed from, and a version; a provider's address, the directory its release's files are in (goreleaser's
// dist, as the provider scaffolding builds a release) and a version.
const (
	exampleModule          = "acme/network/aws"
	exampleArchive         = "network.tar.gz"
	exampleDir             = "./network"
	exampleVersion         = "1.2.0"
	exampleProvider        = "acme/inventory"
	exampleReleaseDir      = "dist"
	exampleProviderVersion = "0.3.0"
)

// unboundNote is what the install step says of a repository the endpoint of the page binds to no host, in place of the module, the
// provider and the init: a module address starts with the host of its registry, and the clients read a registry only at the root of a host (R-TF-002,
// R-TF-012). Nothing is to configure then, so the page shows this and the publish. Its lines are short: a window of the page is narrow.
const unboundNote = "# No host is bound to this repository. Terraform and OpenTofu read a\n" +
	"# registry at the root of a host: an operator binds one to this\n" +
	"# repository in endpoints.<name>.hostRoots of the installation's values.\n" +
	"# Publishing works without one.\n"

// classNote is what the install step of a class's guide says, which names no repository and so no host: where the host comes from.
const classNote = "# Terraform and OpenTofu read a registry at the root of a host: a module\n" +
	"# address starts with the host an operator binds to the repository,\n" +
	"# which the repository's setup page names.\n"

// unboundTemplate is the install step of a page whose endpoint binds no host to the repository: the note of a repository, or of a class's
// guide.
const unboundTemplate = `{{if not .BoundHost}}{{if .Repository}}` + unboundNote + `{{else}}` + classNote + `{{end}}{{end}}`

// tokenEnv sets the token of the bound host in the variable both clients read (R-TF-009): one line per shell, with the reference the
// API rewrites by the credential mode. The variable's name has no form for a port, so a host with one renders nothing here and the
// credentials block below is the way; a repository open to anonymous readers needs no token, which the shell's form says once. Without a
// bound host it renders nothing: the install step says why.
func tokenEnv(set, ref, comment string, sayNotes bool) string {
	notes := ""
	if sayNotes {
		notes = `{{else if .BoundHost}}` + comment + ` {{.BoundHost}} answers anonymous readers: installing needs no credential.
`
	}
	return `{{if and .BoundHost .RequiresAuth}}{{with hostvar "` + tokenPrefix + `" .BoundHost}}` + set + `{{.}}` + ref + `
{{end}}` + notes + `{{end}}`
}

// loginTemplate is the second way to the token of the bound host (R-TF-009, Q-TF-93): the client's own login, which opens the approval page
// in the browser and stores the token it is handed in its credentials file (R-AUTH-036). It needs no token the reader created first; a
// repository open to anonymous readers needs none at all, without a bound host there is nothing to log in to, and a host whose endpoint
// does not offer the login names none in its discovery document (Q-TF-91, Q-TF-35560).
func loginTemplate(client string) string {
	return `{{if and .BoundHost .RequiresAuth .CodeLogin}}` + client + ` login {{.BoundHost}}
{{end}}`
}

// credentialsFile appends the credentials block of the CLI configuration file for the bound host (R-TF-009): the file expands no
// variable, so the shell writes the block and expands the token's reference itself; the file is the reader's alone. It is the way for
// a host with a port, which no TF_TOKEN_<host> names, and the one OpenTofu's e2e case takes.
func credentialsFile(file string) string {
	return `{{if and .BoundHost .RequiresAuth}}touch ` + file + ` && chmod 600 ` + file + `
cat >>` + file + ` <<EOF
credentials "{{.BoundHost}}" {
  token = "` + formats.SetupTokenRef + `"
}
EOF
{{end}}`
}

// moduleBlock is the module call of a configuration (R-TF-012 item 2): the address on the bound host and the version, which the API
// writes when the request names them.
const moduleBlock = `{{if .BoundHost}}module "network" {
  source  = "{{.BoundHost}}/` + formats.SetupPackageRef + `"
  version = "` + formats.SetupVersionRef + `"
}
{{end}}`

// providerBlock is the provider requirement of a configuration (R-TF-012 item 3): the provider's type as its local name, its address on
// the bound host and the version, which the API writes when the request names them.
const providerBlock = `{{if .BoundHost}}terraform {
  required_providers {
    ` + formats.SetupPackageLeafRef + ` = {
      source  = "{{.BoundHost}}/` + formats.SetupPackageRef + `"
      version = "` + formats.SetupVersionRef + `"
    }
  }
}
{{end}}`

// publishTemplate uploads a module's archive with one request (R-TF-004, R-TF-012 item 4); it needs no bound host. The token reaches curl on
// its standard input, never as an argument the process list shows (Q-UI-1336).
const publishTemplate = `tar -czf ` + exampleArchive + ` -C ` + exampleDir + ` .
curl -fsS --config - -T ` + exampleArchive + ` "{{.RegistryURL}}upload/modules/` + exampleModule + `/` + exampleVersion + `" <<EOF
header = "Authorization: Bearer ` + formats.SetupTokenRef + `"
EOF
`

// providerPublishTemplate uploads every file of a provider's release with one multipart request (R-TF-006, R-TF-012 item 4): the zips,
// the manifest, and the publisher's SHA256SUMS, its signature and the archive of the documentation (R-TF-023) where the release has
// them; each part is named by its file, and curl sends a file's own name. A file the release does not have is left out. Like the module's, it needs no bound host and reads the token
// from its standard input.
const providerPublishTemplate = `set --
for f in ` + exampleReleaseDir + `/*.zip ` + exampleReleaseDir + `/*_manifest.json ` + exampleReleaseDir + `/*_SHA256SUMS ` + exampleReleaseDir + `/*_SHA256SUMS.sig ` + exampleReleaseDir + `/*_docs.tar.gz; do
  if [ -e "$f" ]; then set -- "$@" -F "file=@$f"; fi
done
curl -fsS --config - -X PUT "$@" "{{.RegistryURL}}upload/providers/` + exampleProvider + `/` + exampleProviderVersion + `" <<EOF
header = "Authorization: Bearer ` + formats.SetupTokenRef + `"
EOF
`

// mirrorTemplate appends the provider_installation block of a remote repository to the CLI configuration file (R-TF-012 item 5,
// R-TF-015): the clients install every provider through the remote's network mirror, under its origin address, and the credentials
// block of the mirror's host (with its port, which no TF_TOKEN_<host> names) goes with the mirror's documents. The file expands no
// variable, so the shell writes it and expands the token's reference itself; the file is the reader's alone. A configuration whose
// providers come from several places adds a direct block with an exclude of its own.
func mirrorTemplate(file string) string {
	return `touch ` + file + ` && chmod 600 ` + file + `
cat >>` + file + ` <<EOF
provider_installation {
  network_mirror {
    url = "{{.RegistryURL}}mirror/v1/"
  }
}
{{if .RequiresAuth}}credentials "{{hostport .RegistryURL}}" {
  token = "` + formats.SetupTokenRef + `"
}
{{end}}EOF
`
}

// mirrorProviderBlock is the requirement of a provider of a remote's upstream (R-TF-012, R-TF-019): its origin address is its package
// name, so the configuration names it unchanged, and the mirror serves it.
const mirrorProviderBlock = `terraform {
  required_providers {
    ` + formats.SetupPackageLeafRef + ` = {
      source  = "` + formats.SetupPackageRef + `"
      version = "` + formats.SetupVersionRef + `"
    }
  }
}
`

// exampleMirrorProvider is the provider the snippets of a remote write where the reader writes their own: one of the Terraform
// Registry, the default upstream of the format.
const exampleMirrorProvider = "registry.terraform.io/hashicorp/null"

// SetupTemplates are the snippets of the clients terraform and tofu (R-TF-012). A local repository: the token of the bound host in the
// variable of each shell or in the credentials block of the CLI configuration file, the module call and the init that installs it,
// and the publish; without a bound host the install step says how a host is bound, and the token, the module and the init are left
// out. A remote repository: the provider_installation block of its network mirror with the credentials of its host, a provider's
// requirement under its origin address, and the init.
func (Format) SetupTemplates() []formats.SetupTemplate {
	local, remote := []formats.Class{formats.Local, formats.Virtual}, []formats.Class{formats.Remote}
	// A virtual repository (R-TF-020) is configured both ways: by its bound host, as a local one, and by its network mirror for the
	// providers of its remote members, as a remote one. Its init is the local one's, which runs once a host is bound.
	mirror := []formats.Class{formats.Remote, formats.Virtual}
	var out []formats.SetupTemplate
	for _, c := range []struct{ client, rc string }{{ClientTerraform, "~/.terraformrc"}, {ClientTofu, "~/.tofurc"}} {
		rc := "terraformrc"
		if c.client == ClientTofu {
			rc = "tofurc"
		}
		out = append(out,
			formats.SetupTemplate{
				ID: c.client + ".token-env.configure", Client: c.client, Section: "configure", Lang: "shell", Classes: local,
				Template: tokenEnv("export ", `="`+formats.SetupTokenRef+`"`, "#", true),
			},
			formats.SetupTemplate{
				ID: c.client + ".token-env-powershell.configure", Client: c.client, Section: "configure", Lang: "powershell", Classes: local,
				Template: tokenEnv("$env:", ` = "`+formats.SetupTokenRefPS+`"`, "#", false),
			},
			formats.SetupTemplate{
				ID: c.client + ".token-env-cmd.configure", Client: c.client, Section: "configure", Lang: "cmd", Classes: local,
				Template: tokenEnv("set ", "="+formats.SetupTokenRefWin, "REM", false),
			},
			formats.SetupTemplate{
				ID: c.client + ".login.configure", Client: c.client, Section: "configure", Lang: "shell", Classes: local,
				Template: loginTemplate(c.client),
			},
			formats.SetupTemplate{
				ID: c.client + "." + rc + ".configure", Client: c.client, Section: "configure", Lang: "shell", Classes: local,
				Template: credentialsFile(c.rc),
			},
			formats.SetupTemplate{
				ID: c.client + ".mirror.configure", Client: c.client, Section: "configure", Lang: "shell", Classes: mirror,
				Template: mirrorTemplate(c.rc),
			},
			formats.SetupTemplate{
				ID: c.client + ".module.install", Client: c.client, Section: "install", Lang: "text", File: "main.tf", FileIs: formats.FilePart, Classes: local,
				Template: moduleBlock, PackageExample: exampleModule,
			},
			formats.SetupTemplate{
				ID: c.client + ".provider.install", Client: c.client, Section: "install", Lang: "text", File: "versions.tf", FileIs: formats.FilePart, Classes: local,
				Template: providerBlock, PackageExample: exampleProvider,
			},
			formats.SetupTemplate{
				ID: c.client + ".mirror-provider.install", Client: c.client, Section: "install", Lang: "text", File: "versions.tf", FileIs: formats.FilePart,
				Classes: mirror, Template: mirrorProviderBlock, PackageExample: exampleMirrorProvider,
			},
			formats.SetupTemplate{
				ID: c.client + ".init.install", Client: c.client, Section: "install", Lang: "shell", Classes: local,
				Template: `{{if .BoundHost}}` + c.client + " init\n{{end}}",
			},
			formats.SetupTemplate{
				ID: c.client + ".mirror-init.install", Client: c.client, Section: "install", Lang: "shell", Classes: remote,
				Template: c.client + " init\n",
			},
			formats.SetupTemplate{
				ID: c.client + ".unbound.install", Client: c.client, Section: "install", Lang: "shell", Classes: local,
				Template: unboundTemplate,
			},
			// The install of one provider version, which its page asks for by the kind its details name (rows.KindProvider): the
			// requirement alone. A module version's page names the kind module, which no template has, and gets the module call above.
			formats.SetupTemplate{
				ID: c.client + ".required-providers.install", Client: c.client, Section: "install", Lang: "text", File: "versions.tf", FileIs: formats.FilePart,
				Kind: rows.KindProvider, Classes: local, Template: providerBlock, PackageExample: exampleProvider,
			},
			formats.SetupTemplate{
				ID: c.client + ".provider-unbound.install", Client: c.client, Section: "install", Lang: "shell", Kind: rows.KindProvider,
				Classes: local, Template: unboundTemplate,
			},
			formats.SetupTemplate{
				ID: c.client + ".mirror-required-providers.install", Client: c.client, Section: "install", Lang: "text", File: "versions.tf", FileIs: formats.FilePart,
				Kind: rows.KindProvider, Classes: remote, Template: mirrorProviderBlock, PackageExample: exampleMirrorProvider,
			},
			formats.SetupTemplate{
				ID: c.client + ".module.publish", Client: c.client, Section: "publish", Lang: "shell", Template: publishTemplate, Classes: local,
				Examples: []string{exampleArchive, exampleDir, exampleModule, exampleVersion},
			},
			formats.SetupTemplate{
				ID: c.client + ".provider.publish", Client: c.client, Section: "publish", Lang: "shell", Template: providerPublishTemplate,
				Classes: local, Examples: []string{exampleReleaseDir, exampleProvider, exampleProviderVersion},
			},
		)
	}
	return out
}

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of both clients (R-TF-012, api-and-ui.md R-UI-049): what the repository is, the host a module's and a provider's
// address names, the token, the init, the publish and the answers a client may meet. The token's section is one per client, so that its
// heading names the client the reader chose; its text is the same for both. A remote has sections of its own (R-TF-015): the clients
// reach it through the network mirror of their CLI configuration, not by a host in an address. A virtual repository (R-TF-020) is
// read both ways, so it has the sections of a local repository, the mirror's configuration and a "what" of its own.
func (Format) Guide() []formats.GuideSection {
	local := []formats.Class{formats.Local, formats.Virtual}
	remote := []formats.Class{formats.Remote}
	mirror := []formats.Class{formats.Remote, formats.Virtual}
	return []formats.GuideSection{
		{ID: "terraform.what", Topic: formats.GuideWhat, Title: "What this repository is", Markdown: guideText("what"), Classes: []formats.Class{formats.Local}},
		{ID: "terraform.virtual.what", Topic: formats.GuideWhat, Title: "What a virtual repository is", Markdown: guideText("virtual-what"), Classes: []formats.Class{formats.Virtual}},
		{ID: "terraform.configure", Topic: formats.GuideConfigure, Title: "Name the registry's host in an address", Markdown: guideText("configure"), Classes: local},
		{ID: "terraform.authenticate", Topic: formats.GuideAuthenticate, Title: "Give Terraform a token", Markdown: guideText("authenticate"), Classes: local, Clients: []string{ClientTerraform}},
		{ID: "terraform.authenticate-tofu", Topic: formats.GuideAuthenticate, Title: "Give OpenTofu a token", Markdown: guideText("authenticate"), Classes: local, Clients: []string{ClientTofu}},
		{ID: "terraform.install", Topic: formats.GuideInstall, Title: "Install a module or a provider", Markdown: guideText("install"), Classes: local},
		{ID: "terraform.publish", Topic: formats.GuidePublish, Title: "Publish a module or a provider", Markdown: guideText("publish"), Classes: local},
		{ID: "terraform.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting"), Classes: local},
		{ID: "terraform.remote.what", Topic: formats.GuideWhat, Title: "What a remote repository is", Markdown: guideText("remote-what"), Classes: remote},
		{ID: "terraform.remote.configure", Topic: formats.GuideConfigure, Title: "Point the clients at the mirror", Markdown: guideText("remote-configure"), Classes: mirror},
		{ID: "terraform.remote.authenticate", Topic: formats.GuideAuthenticate, Title: "Give the client a token", Markdown: guideText("remote-authenticate"), Classes: remote},
		{ID: "terraform.remote.install", Topic: formats.GuideInstall, Title: "Install a provider", Markdown: guideText("remote-install"), Classes: remote},
		{ID: "terraform.remote.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("remote-troubleshooting"), Classes: remote},
	}
}

// guideText is the template of one section; a missing file is a defect of the build, which the kit reports as a required topic that
// says nothing.
func guideText(name string) string {
	b, err := guideFiles.ReadFile("guide/" + name + ".md")
	if err != nil {
		return ""
	}
	return string(b)
}
