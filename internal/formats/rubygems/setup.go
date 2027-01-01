package rubygems

import (
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// The clients of the format (R-GEMS-022, Q-GEMS-26): Bundler installs a project's gems from its Gemfile, gem installs, pushes and yanks.
// The tested releases join with the e2e set (R-GEMS-028, package GEMS-11).
const (
	ClientBundler = "bundler"
	ClientGem     = "gem"
)

func clients() []formats.Client {
	return []formats.Client{{ID: ClientBundler, DisplayName: "Bundler"}, {ID: ClientGem, DisplayName: "RubyGems (gem)"}}
}

// basicUser is the user name of the Basic credential gem and Bundler send: any name is read, the token is the password (R-GEMS-008).
// The snippets spell it before the token ("token:<token>"), which reads like a credential to kit check 8 and is none.
const basicUser = "token:"

func optionNames() []string { return []string{basicUser} }

// The examples the reader replaces: the team's gem of the guide and the renders, its .gem as gem build names it and its gemspec.
const (
	exampleGem      = "acme-billing"
	exampleGemFile  = "acme-billing-2.4.0.gem"
	exampleGemspec  = "acme-billing.gemspec"
	rubygemsOrg     = "https://rubygems.org"
	factOtherSource = "otherUpstream"
)

// SetupTemplates are the client setup snippets of R-GEMS-023 (Q-GEMS-26). A template sees [formats.SetupData] and never a token: the
// credential is the reference the shell expands, in a line the API drops for a reader who asked for snippets without one, and a
// repository open to anonymous readers (RequiresAuth false) gets none for its reads.
//
//	Bundler  remote, virtual: the Gemfile's source; a virtual (and a remote of rubygems.org) also as Bundler's mirror of rubygems.org,
//	         which keeps `source "https://rubygems.org"` in every Gemfile; local: a source block for the team's gems beside rubygems.org
//	         every class: the credential by host in Bundler's configuration, or as BUNDLE_<HOST> (Bundler never writes it into
//	         Gemfile.lock); bundle add, with --source for a local repository
//	gem      every class: gem sources --add with the token as the URL's password, the only form gem reads (H-4230); remote and virtual
//	         also drop rubygems.org from the sources; gem install
//	         local, virtual: the gemspec's allowed_push_host and gem push --host after GEM_HOST_API_KEY in a line of its own; a virtual's
//	         push reaches its deploy target (R-GEMS-021)
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	const credential = "token:" + formats.SetupTokenRef
	bundleConfig := `{{if .RequiresAuth}}bundle config set --global {{bundlehost .RegistryURL}} "` + credential + "\"\n{{end}}"
	bundleEnv := `{{if .RequiresAuth}}export {{bundlevar .RegistryURL}}="` + credential + "\"\n{{end}}"
	mirror := "{{if not (index .Facts \"" + factOtherSource + "\")}}bundle config set --global mirror." + rubygemsOrg + " {{shell .RegistryURL}}\n{{end}}"
	localGemfile := "source \"" + rubygemsOrg + "\"\n\nsource \"{{.RegistryURL}}\" do\n  gem \"" + exampleGem + "\"\nend\n"
	gemSources := `gem sources --add {{if .RequiresAuth}}"{{userinfo .RegistryURL "` + credential + `"}}"{{else}}{{shell .RegistryURL}}{{end}}` + "\n"
	// The key in its own line, which the API drops for a reader who asked for no credential: the push line stands alone on the
	// repository's page (R-GEMS-024).
	push := `export GEM_HOST_API_KEY="` + formats.SetupTokenRef + "\"\ngem push " + exampleGemFile + " --host {{shell (gemhost .RegistryURL)}}\n"
	gemspec := "spec.metadata[\"allowed_push_host\"] = \"{{gemhost .RegistryURL}}\"\n"
	local := []formats.Class{formats.Local}
	writable := []formats.Class{formats.Local, formats.Virtual}
	throughQuader := []formats.Class{formats.Remote, formats.Virtual}
	const version = " --version " + formats.SetupVersionRef
	return []formats.SetupTemplate{
		{ID: "bundler.gemfile.configure", Client: ClientBundler, Section: "configure", Lang: "text", File: "Gemfile", FileIs: formats.FilePart, Template: "source \"{{.RegistryURL}}\"\n", Classes: throughQuader},
		{ID: "bundler.gemfile-local.configure", Client: ClientBundler, Section: "configure", Lang: "text", File: "Gemfile", FileIs: formats.FilePart, Template: localGemfile, Classes: local, Examples: []string{exampleGem}},
		{ID: "bundler.mirror.configure", Client: ClientBundler, Section: "configure", Lang: "shell", Template: mirror, Classes: throughQuader},
		{ID: "bundler.config.configure", Client: ClientBundler, Section: "configure", Lang: "shell", Template: bundleConfig},
		{ID: "bundler.env.configure", Client: ClientBundler, Section: "configure", Lang: "shell", Template: bundleEnv},
		{ID: "bundler.install", Client: ClientBundler, Section: "install", Lang: "shell", Template: "bundle add " + formats.SetupPackageRef + "\n", VersionSpec: version, Classes: throughQuader},
		{
			ID: "bundler.local.install", Client: ClientBundler, Section: "install", Lang: "shell", Classes: local,
			Template: "bundle add " + formats.SetupPackageRef + " --source {{shell .RegistryURL}}\n", VersionSpec: version,
		},
		{ID: "gem.sources.configure", Client: ClientGem, Section: "configure", Lang: "shell", Template: gemSources, Classes: local},
		{
			ID: "gem.sources-replace.configure", Client: ClientGem, Section: "configure", Lang: "shell", Classes: throughQuader,
			Template: gemSources + "gem sources --remove " + rubygemsOrg + "/\n",
		},
		{ID: "gem.install", Client: ClientGem, Section: "install", Lang: "shell", Template: "gem install " + formats.SetupPackageRef + "\n", VersionSpec: version},
		{ID: "gem.gemspec.publish", Client: ClientGem, Section: "publish", Lang: "text", File: exampleGemspec, FileIs: formats.FilePart, Template: gemspec, Classes: writable},
		{ID: "gem.publish", Client: ClientGem, Section: "publish", Lang: "shell", Template: push, Classes: writable, Examples: []string{exampleGemFile}},
	}
}

var _ formats.SetupFacter = (*Format)(nil)

// SetupFacts implements [formats.SetupFacter] (R-GEMS-023): Bundler's mirror of rubygems.org fits a virtual repository and a remote of
// rubygems.org, not a remote of another source, which serves other gems under rubygems.org's names. The fact otherUpstream marks that
// remote; a guide of the class, which names no repository, offers the mirror.
func (f *Format) SetupFacts(repo formats.SetupRepo) formats.SetupFacts {
	if repo.Class != formats.Remote || isRubygemsOrg(repo.URL) {
		return formats.SetupFacts{}
	}
	return formats.SetupFacts{Facts: map[string]string{factOtherSource: "true"}}
}

// SetupRoot implements [formats.SetupFacter]: a client reads a RubyGems repository at its address alone, so a request names no folder.
func (f *Format) SetupRoot(string) bool { return false }

// isRubygemsOrg reports an upstream of rubygems.org, by its own host or by the host of its compact index (Q-GEMS-17).
func isRubygemsOrg(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "rubygems.org" || h == "index.rubygems.org"
}
