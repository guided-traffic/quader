package composer

import (
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// ClientComposer is the one client of the format (R-COMPOSER-023, R-COMPOSER-024): Composer reads; an upload is curl's PUT of the archive,
// a publish snippet of Composer's and not a client of its own, as Composer has no publish command.
const ClientComposer = "composer"

// clients are the clients of the format: Composer 2, the major the plain path names (R-COMPOSER-023).
func clients() []formats.Client {
	return []formats.Client{{ID: ClientComposer, DisplayName: "Composer", Versions: []string{"2"}}}
}

// The names the guide spells although they read like a credential (kit check 8): the variable Composer reads auth.json's content from.
// It is no value.
func optionNames() []string { return []string{"COMPOSER_AUTH"} }

// loginUser is the user name of Basic: Quader reads the token as the password whatever the name (R-COMPOSER-007).
const loginUser = "quader"

// repoName is the template expression of the repository's name in composer.json (R-COMPOSER-024): the key with every character but a
// letter, a digit, "-" and "_" written "-" (registryname of formats.SetupFuncs), "quader" in a guide that names no repository.
const repoName = "{{registryname .Key}}"

// keepsPackagist is the fact of a remote whose upstream is not Packagist (SetupFacts, Q-COMPOSER-51): its snippets keep packagist.org,
// which serves what such an upstream does not (Drupal's repository serves drupal/* alone).
const keepsPackagist = "keepsPackagist"

// The examples of the snippets, the reader's to replace (R-API-030): a package of the organization's own and a public one a remote of
// Packagist serves, and the archive an upload sends with the path it goes to.
const (
	examplePackage = "acme/billing"
	examplePublic  = "monolog/monolog"
	exampleArchive = "acme-billing-1.3.0"
	exampleUpload  = "acme/billing/1.3.0"
)

// SetupTemplates are the client setup snippets of R-COMPOSER-024 (Q-COMPOSER-29, Q-COMPOSER-51):
//
//   - configure: `composer repo add` writes the repository into the project's composer.json; a virtual repository and a remote of
//     Packagist also disable packagist.org, so every package comes through Quader; a remote of another upstream keeps it.
//   - the credential: none in the configure snippets. Composer asks for a user and a hidden password at the first 401 and offers to store
//     them in its global auth.json; the guide's CI lines read the token from the CI's secret into COMPOSER_AUTH. No snippet writes the
//     token into a command's argument, a URL or a file.
//   - install: `composer require`, the version after a colon.
//   - publish (a local and a virtual repository): `composer archive` writes the zip, curl PUTs it to <name>/<version>.zip with its user
//     from the configuration on standard input, so the token stands in no process list; the line the API drops for a reader who asked
//     for snippets without a credential.
//
// The API shows the publish only to a caller who may deploy there, and a virtual repository's goes to its deploy target (R-COMPOSER-020).
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	add := "composer repo add " + repoName + " composer {{shell .RegistryURL}}\n"
	disable := "composer repo disable packagist.org\n"
	remote := add + `{{if not (index .Facts "` + keepsPackagist + `")}}` + disable + "{{end}}"
	publish := "composer archive --format=zip --file=" + exampleArchive + "\n" +
		"curl --fail-with-body --config - -T " + exampleArchive + ".zip {{shell (printf \"%s" + exampleUpload + ".zip\" .RegistryURL)}} <<EOF\n" +
		"user = \"" + loginUser + ":" + formats.SetupTokenRef + "\"\nEOF\n"
	const require = "composer require " + formats.SetupPackageRef + "\n"
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.SetupTemplate{
		{ID: "composer.repo.configure", Client: ClientComposer, Section: "configure", Lang: "shell", Template: add, Classes: []formats.Class{formats.Local}},
		{ID: "composer.repo-remote.configure", Client: ClientComposer, Section: "configure", Lang: "shell", Template: remote, Classes: []formats.Class{formats.Remote}},
		{ID: "composer.repo-virtual.configure", Client: ClientComposer, Section: "configure", Lang: "shell", Template: add + disable, Classes: []formats.Class{formats.Virtual}},
		{
			ID: "composer.install", Client: ClientComposer, Section: "install", Lang: "shell", Template: require,
			VersionSpec: ":" + formats.SetupVersionRef, PackageExample: examplePackage, Classes: writable,
		},
		{
			ID: "composer.remote.install", Client: ClientComposer, Section: "install", Lang: "shell", Template: require,
			VersionSpec: ":" + formats.SetupVersionRef, PackageExample: examplePublic, Classes: []formats.Class{formats.Remote},
		},
		{
			ID: "composer.curl.publish", Client: ClientComposer, Section: "publish", Lang: "shell", Template: publish,
			Examples: []string{exampleArchive, exampleUpload}, Classes: writable,
		},
	}
}

var _ formats.SetupFacter = (*Format)(nil)

// SetupRoot implements [formats.SetupFacter]: Composer reads a repository at its address alone, so a request names no folder.
func (f *Format) SetupRoot(root string) bool { return strings.Trim(root, "/") == "" }

// SetupFacts implements [formats.SetupFacter] (Q-COMPOSER-51): a remote whose upstream is not Packagist keeps packagist.org beside it
// (keepsPackagist); every other repository's snippets name nothing more than its address. No folders: Roots is nil.
func (f *Format) SetupFacts(repo formats.SetupRepo) formats.SetupFacts {
	facts := map[string]string{}
	if repo.Class == formats.Remote && !isPackagist(repo.URL) {
		facts[keepsPackagist] = "yes"
	}
	return formats.SetupFacts{Facts: facts}
}

// isPackagist reports whether an upstream URL is Packagist's repository (the preset's https://repo.packagist.org/, or packagist.org).
func isPackagist(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	switch strings.TrimSuffix(strings.ToLower(u.Hostname()), ".") {
	case "repo.packagist.org", "packagist.org":
		return true
	}
	return false
}
