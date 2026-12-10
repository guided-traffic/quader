package terraform

import (
	"embed"

	"github.com/guided-traffic/quader/internal/formats"
)

// tokenPrefix is the prefix of the variable both clients read the token of a registry's host from (R-TF-009): TF_TOKEN_<host>, the
// host written by the template function hostvar.
const tokenPrefix = "TF_TOKEN_" //nolint:gosec // the prefix of an environment variable's name, not a credential

// optionNames are what the templates spell although it reads like a credential (kit check 8): the variable's prefix and the key of the
// CLI configuration's credentials block. Neither is a value.
func optionNames() []string { return []string{tokenPrefix, "token = "} }

// The examples the snippets write where the reader writes their own module (R-API-030): its address, the archive and the directory it
// is packed from, and a version.
const (
	exampleModule  = "acme/network/aws"
	exampleArchive = "network.tar.gz"
	exampleDir     = "./network"
	exampleVersion = "1.2.0"
)

// unboundNote is what the install step says of a repository the endpoint of the page binds to no host, in place of the module and the
// init: a module address starts with the host of its registry, and the clients read a registry only at the root of a host (R-TF-002,
// R-TF-012). Nothing is to configure then, so the page shows this and the publish. Its lines are short: a window of the page is narrow.
const unboundNote = "# No host is bound to this repository. Terraform and OpenTofu read a\n" +
	"# registry at the root of a host: an operator binds one to this\n" +
	"# repository in endpoints.<name>.hostRoots of the installation's values.\n" +
	"# Publishing works without one.\n"

// classNote is what the install step of a class's guide says, which names no repository and so no host: where the host comes from.
const classNote = "# Terraform and OpenTofu read a registry at the root of a host: a module\n" +
	"# address starts with the host an operator binds to the repository,\n" +
	"# which the repository's setup page names.\n"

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

// publishTemplate uploads a module's archive with one request (R-TF-004, R-TF-012 item 4); it needs no bound host. The token reaches curl on
// its standard input, never as an argument the process list shows (Q-UI-1336).
const publishTemplate = `tar -czf ` + exampleArchive + ` -C ` + exampleDir + ` .
curl -fsS --config - -T ` + exampleArchive + ` "{{.RegistryURL}}upload/modules/` + exampleModule + `/` + exampleVersion + `" <<EOF
header = "Authorization: Bearer ` + formats.SetupTokenRef + `"
EOF
`

// SetupTemplates are the snippets of the clients terraform and tofu (R-TF-012): the token of the bound host in the variable of each
// shell or in the credentials block of the CLI configuration file, the module call and the init that installs it, and the publish.
// Without a bound host the install step says how a host is bound, and the token, the module and the init are left out.
func (Format) SetupTemplates() []formats.SetupTemplate {
	var out []formats.SetupTemplate
	for _, c := range []struct{ client, rc string }{{ClientTerraform, "~/.terraformrc"}, {ClientTofu, "~/.tofurc"}} {
		rc := "terraformrc"
		if c.client == ClientTofu {
			rc = "tofurc"
		}
		out = append(out,
			formats.SetupTemplate{
				ID: c.client + ".token-env.configure", Client: c.client, Section: "configure", Lang: "shell",
				Template: tokenEnv("export ", `="`+formats.SetupTokenRef+`"`, "#", true),
			},
			formats.SetupTemplate{
				ID: c.client + ".token-env-powershell.configure", Client: c.client, Section: "configure", Lang: "powershell",
				Template: tokenEnv("$env:", ` = "`+formats.SetupTokenRefPS+`"`, "#", false),
			},
			formats.SetupTemplate{
				ID: c.client + ".token-env-cmd.configure", Client: c.client, Section: "configure", Lang: "cmd",
				Template: tokenEnv("set ", "="+formats.SetupTokenRefWin, "REM", false),
			},
			formats.SetupTemplate{
				ID: c.client + "." + rc + ".configure", Client: c.client, Section: "configure", Lang: "shell",
				Template: credentialsFile(c.rc),
			},
			formats.SetupTemplate{
				ID: c.client + ".module.install", Client: c.client, Section: "install", Lang: "text", File: "main.tf",
				Template: moduleBlock, PackageExample: exampleModule,
			},
			formats.SetupTemplate{
				ID: c.client + ".init.install", Client: c.client, Section: "install", Lang: "shell",
				Template: `{{if .BoundHost}}` + c.client + " init\n{{end}}",
			},
			formats.SetupTemplate{
				ID: c.client + ".unbound.install", Client: c.client, Section: "install", Lang: "shell",
				Template: `{{if not .BoundHost}}{{if .Repository}}` + unboundNote + `{{else}}` + classNote + `{{end}}{{end}}`,
			},
			formats.SetupTemplate{
				ID: c.client + ".module.publish", Client: c.client, Section: "publish", Lang: "shell", Template: publishTemplate,
				Examples: []string{exampleArchive, exampleDir, exampleModule, exampleVersion},
			},
		)
	}
	return out
}

// guideFiles are the Markdown templates of the guide, one file per section.
//
//go:embed guide/*.md
var guideFiles embed.FS

// Guide is the guide of both clients (R-TF-012, api-and-ui.md R-UI-049): what the repository is, the host a module address names, the
// token, the init, the publish and the answers a client may meet.
func (Format) Guide() []formats.GuideSection {
	return []formats.GuideSection{
		{ID: "terraform.what", Topic: formats.GuideWhat, Title: "What this repository is", Markdown: guideText("what")},
		{ID: "terraform.configure", Topic: formats.GuideConfigure, Title: "Name the registry's host in a module address", Markdown: guideText("configure")},
		{ID: "terraform.authenticate", Topic: formats.GuideAuthenticate, Title: "Give Terraform a token", Markdown: guideText("authenticate")},
		{ID: "terraform.install", Topic: formats.GuideInstall, Title: "Install a module", Markdown: guideText("install")},
		{ID: "terraform.publish", Topic: formats.GuidePublish, Title: "Publish a module", Markdown: guideText("publish"), Classes: []formats.Class{formats.Local}},
		{ID: "terraform.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Markdown: guideText("troubleshooting")},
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
