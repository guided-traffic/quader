package formats

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"text/template"

	"golang.org/x/net/idna"
)

// Client is a native client of a format and the majors tested against it
// (FMT-002, FMT-003).
type Client struct {
	// ID is "npm", "pnpm", "yarn", "yarn-classic", "dotnet", "nuget".
	ID          string
	DisplayName string
	// Versions are the tested majors (R-NPM-045).
	Versions []string
}

// FileContent says what a snippet is of the file it names ([SetupTemplate.FileIs]); "" stands on a command.
type FileContent string

const (
	// FileWhole is a text that, saved under the file's name, is a file the client reads as it is.
	FileWhole FileContent = "whole"
	// FilePart is a text for a file the reader's project or home has already, or one that is no valid file alone.
	FilePart FileContent = "part"
)

// SetupTemplate is one client setup snippet (api-and-ui.md R-API-030).
type SetupTemplate struct {
	// ID is stable: "npm.npmrc.configure".
	ID     string
	Client string
	// Section is "configure", "publish" or "install".
	Section string
	// Lang is "shell" (a POSIX shell), "powershell", "cmd", "ini", "xml", "yaml", "python" (a Python script) or "text" (a line of a
	// script or a file that is none of them: a C# directive, a Cake directive). It fixes how the API writes the package and the
	// version of a request into an install template (api-and-ui.md R-API-030): in shell, powershell and cmd as one quoted word, in xml
	// escaped, and in every other language, one added later too, as in a string of the template's own ([SetupTemplate.InString]).
	Lang string
	// InString says that an install template of a shell writes the package and the version inside quotes of its own
	// (`Rscript -e 'renv::install("<package>")'`), where the quotes of one word would end the template's. The API then writes the two
	// as they are and refuses with 422 a value that is not plain: letters, marks, decimal digits, connector punctuation and
	// @ / . + : = ~ ^ - (Q-API-634). For an install template of Lang shell that places the package only (kit check 8); a template of
	// ini, yaml, python or text is such a string without it.
	InString bool
	// File is the target file when the snippet is file content: ".npmrc".
	File string
	// FileIs says whether the snippet is the whole file File names or a part that the reader adds to it (api-and-ui.md R-UI-121): a part
	// is copied, a whole file can be downloaded too. It is set exactly where File is (kit check 8).
	FileIs FileContent
	// Template is text/template over [SetupData]; it never receives a token
	// (R-API-030). The functions shell, powershell, cmd and xml quote a value for a
	// command of that shell and for an XML text or attribute (R-API-030); a value of
	// SetupData that a template places in such a context goes through them. The
	// function schemeless drops the scheme of a URL ("https://host/p/" becomes
	// "//host/p/"): the form in which npm and pnpm bind a credential to a registry
	// (R-NPM-041), so a template derives that key from RegistryURL and the core
	// carries no field for it. The function hostname gives a URL's host name alone (trimslash is one of [SetupFuncs]). The function
	// registryhost gives the host and port an image reference starts with, the part of ImagePrefix before its first slash, for a
	// client that signs in to a registry host and not to a path (Helm's `helm registry login`, formats/oci.md R-OCI-042).
	//
	// The credential is one of the literals of [SetupTokenRefs], the one the syntax of
	// the file or shell the template writes expands, and the placeholder of the package to install is [SetupPackageRef], or
	// [SetupPackageHeadRef] and [SetupPackageLeafRef] for a client that names the package by its two parts.
	// The API rewrites them after the template ran, by the credential mode of the
	// request and by the package asked for, so that no template implements the three
	// modes or the quoting.
	Template string
	// VersionSpec is how an install template attaches the version to the package when
	// the request names one: the text that replaces [SetupPackageRef] after the quoted
	// package, with [SetupVersionRef] standing for the quoted version. "" is
	// "@<version>" (npm: pkg@1.2.3); dotnet writes " --version <version>". A request
	// that names no version leaves the package alone. VersionSpec is meaningful for an
	// install template only (kit check 8). An install template that writes [SetupVersionRef] in its
	// own text places the version itself (`#r "nuget: <package>, <version>"`, a second line that names
	// the package without it) and has no VersionSpec: the API replaces each placeholder by its quoted
	// value, and keeps the version's placeholder when the request names no version.
	VersionSpec string
	// PackageExample is what an install template shows in place of
	// [SetupPackageRef] when the request names no package: an example the reader
	// replaces, the same one the format's other snippets write ("myapp:1.0" for an
	// image), and its parts in place of [SetupPackageHeadRef] and [SetupPackageLeafRef].
	// "" keeps the placeholders. Meaningful for an install template that places the
	// package only (kit check 8).
	PackageExample string
	// Packages is the prefix of the normalized names an install template is for ("role/" for an Ansible role,
	// ansible.md R-ANS-056), "" for every package. For a package a prefixed install template of the client claims,
	// the client's install templates without a prefix are left out and the package is written by its display name,
	// the name the client knows it by, or by the template's PackageExample when it has none; for any other package, and
	// when the request names none, the prefixed ones are left out.
	Packages string
	// Kind is the kind of package an install template is for, in the format's words: the kind its view adapter sends as the member
	// `kind` of a version's metadata (NuGet's "dotnet-tool", "template" and "msbuild-sdk", formats/nuget.md R-NUGET-037, and
	// "powershell-module", "powershell-script" and "chocolatey", R-NUGET-048). "" is a package of no kind (a NuGet library). A request that names a kind gets the client's install templates of that kind, none when the
	// client has none for it; a request that names none gets those without a kind. A client may have several install templates of one
	// kind: each is a form of installing the package (nuget.org's tabs), in the order a person meets them most, the first the default.
	Kind string
	// Examples are the literal values of the template that the reader replaces with
	// their own: a file to publish, an image name, a path. The API names each one
	// that stands in a rendered snippet, so that a screen can mark it (R-API-030);
	// every example stands in the template's text (kit check 8).
	Examples []string
	// WildcardNameTemplate replaces Template for an install template when the name a download is saved under
	// ([SetupFileNameRef]) holds "[" or "]": the form for a client that reads the path it writes to as a wildcard pattern
	// and offers no literal one (Invoke-WebRequest -OutFile of Windows PowerShell 5.1, formats/generic.md Q-GENERIC-19).
	// It places the same examples. "" keeps Template for every name.
	WildcardNameTemplate string
	// Classes are the classes of repository the template is for, as GuideSection.Classes: empty for every class. A remote Terraform
	// repository's providers are installed through its network mirror, which a local one does not serve, and a local one is published
	// to, which a remote is not (formats/terraform.md R-TF-012).
	Classes []Class
}

// SetupTemplatesOf are the setup templates of a format for a repository of a class: those that name the class or none.
func SetupTemplatesOf(f Format, c Class) []SetupTemplate {
	all := f.SetupTemplates()
	out := make([]SetupTemplate, 0, len(all))
	for _, t := range all {
		if len(t.Classes) == 0 || slices.Contains(t.Classes, c) {
			out = append(out, t)
		}
	}
	return out
}

// SetupTokenRef is how a setup template spells the reference to the token, exactly:
// the environment variable the client expands itself. The API replaces it by the
// reference of the configured variable (credentials=env), by the placeholder the
// browser fills in (credentials=placeholder), or drops the line that holds it
// (credentials=none).
const SetupTokenRef = "${QUADER_TOKEN}" //nolint:gosec // a reference to an environment variable, not a credential

// SetupTokenRefWin is the reference to the token where the syntax is that of Windows:
// a NuGet.Config value, which NuGet expands itself, and a cmd command. The API
// rewrites it like [SetupTokenRef], to "%<variable>%" for credentials=env.
const SetupTokenRefWin = "%QUADER_TOKEN%" //nolint:gosec // a reference to an environment variable, not a credential

// SetupTokenRefPS is the reference to the token in a PowerShell command. The API
// rewrites it like [SetupTokenRef], to "$env:<variable>" for credentials=env.
const SetupTokenRefPS = "$env:QUADER_TOKEN" //nolint:gosec // a reference to an environment variable, not a credential

// SetupTokenRefProp is the reference to the token in a file that expands properties
// and knows an environment variable only as the property "env.<variable>": Maven's
// settings.xml, where Maven 4 leaves a bare "${NAME}" as text (formats/maven.md
// Q-MVN-49). The API rewrites it like [SetupTokenRef], to "${env.<variable>}" for
// credentials=env.
const SetupTokenRefProp = "${env.QUADER_TOKEN}" //nolint:gosec // a reference to an environment variable, not a credential

// SetupTokenRefs are all the spellings of the token reference, in the order the API
// looks for them. A template spells exactly one per credential line.
func SetupTokenRefs() []string {
	return []string{SetupTokenRef, SetupTokenRefWin, SetupTokenRefPS, SetupTokenRefProp}
}

// SetupVersionRef stands for the version in [SetupTemplate.VersionSpec].
const SetupVersionRef = "<version>"

// SetupPackageRef is how an install template spells the package to install. The
// API replaces it by the quoted name and version when the request names a package,
// and leaves it in place otherwise.
const SetupPackageRef = "<package>"

// SetupPackageLeafRef is how an install template spells the last segment of the package's name, after its last "/" or ":": the
// name a configuration knows the package by (a Terraform provider's local name in required_providers, formats/terraform.md
// R-TF-012), or the artifact of a client that writes a package's parts apart (sbt's "<group>" % "<artifact>", formats/maven.md
// R-MVN-030). The API replaces it where it replaces [SetupPackageRef], by the segment of the package the request names, quoted for
// the template's language, or of the template's PackageExample. A template that writes it places [SetupPackageRef] or
// [SetupPackageHeadRef] too (kit check 8).
const SetupPackageLeafRef = "<package-leaf>"

// SetupPackageHeadRef is how an install template spells the package's name before its last "/" or ":", "" for a name with
// neither: sbt's group in "<package-head>" % "<package-leaf>" (formats/maven.md R-MVN-030). The API replaces it where it replaces
// [SetupPackageLeafRef], by the part of the package the request names, quoted for the template's language, or of the template's
// PackageExample. Only an install template that writes [SetupPackageLeafRef] writes it, and such a template places the package
// by the two (kit check 8, architecture.md Q-ARCH-1380).
const SetupPackageHeadRef = "<package-head>"

// SetupPathRef is how an install or publish template of a format whose items are paths (the generic format,
// [SubjectPath]) spells the path of a file below RegistryURL, inside a double-quoted address. When the request names a
// path (formats/generic.md R-GENERIC-017), the API replaces it by the path with every byte outside RFC 3986's unreserved
// characters percent-encoded, segment by segment, so that nothing of a file's name is read by the shell; for a folder by
// the folder's path, a slash and [SetupFileRef]. Without a path it stays in place for the reader.
const SetupPathRef = "<path>"

// SetupFileNameRef is how an install template spells the local name a download is saved under. With a path it becomes the
// path's last segment, quoted as one argument of the template's language, and with "./" before it when it starts with "-".
const SetupFileNameRef = "<name>"

// SetupFileRef is how a publish template spells the local file to upload; it always stays the reader's.
const SetupFileRef = "<file>"

// SetupSHA256Ref is how an install template spells the hexadecimal SHA-256 a download is checked against; the API
// replaces it by the SHA-256 a request names with its path.
const SetupSHA256Ref = "<sha256>"

// SetupData is the only data a setup template sees. It has no credential field,
// so a template that names one fails to execute (kit check 8).
type SetupData struct {
	// RegistryURL is the registry URL of the repository, with its trailing slash.
	RegistryURL string
	// ImagePrefix is "<host>/<projectKey>/<repoKey>" for the format that declares the registry root (the form an
	// image reference starts with, which a template cannot derive from RegistryURL because the address has the
	// "/v2" prefix, R-OCI-030); "" for every other format.
	ImagePrefix string
	Repository  string
	// Project and Key are the project key and the repository key of Repository ("web/apt" is Project "web", Key "apt"): a template that
	// derives a file name from the repository (the Debian format's keyring and source files, R-DEB-029) cannot cut Repository, which is
	// the qualified name. Both are "" in a guide that names no repository (Q-ARCH-420).
	Project  string
	Key      string
	Endpoint string
	// Variant names the variant of a configure snippet the request asked for, in the
	// words of the format: for npm the scope without its "@" ("acme"). "" is the
	// default variant, the one that binds the whole client to the registry.
	Variant  string
	Username string
	// RequiresAuth is true when the repository is not anonymously readable: a
	// snippet then makes the client send its credential without waiting for a
	// challenge (always-auth, npmAlwaysAuth).
	RequiresAuth bool
	// AsksCredential is true when the repository is not anonymously readable, whatever the credential mode: RequiresAuth before the
	// mode none cleared it (ADR-749). A read command that names a credential a configure snippet defines, which holds no token itself
	// (PSResourceGet's `-Credential $cred`), and a form whose client cannot read such a repository at all (PowerShellGet's) branch on it,
	// so a version page's command, which is rendered without a credential, still fits the repository (formats/nuget.md R-NUGET-048).
	AsksCredential bool
	// Anonymous is the credential mode none (R-API-030): the snippets send no credential, as for a reader who is not signed in, and
	// a guide's sections leave out what needs one. A template whose credential is one line needs nothing of it, because the API drops
	// that line; a template whose shape differs without a credential branches on it (wget's function then runs wget without a
	// configuration file, formats/generic.md Q-GENERIC-14).
	Anonymous bool
	// TokenVariable is the name of the environment variable the snippets read the token from, in the credential mode env alone
	// (ui.client_setup.token_env_var): for a client that keeps the variable's name and reads its value itself, whose command names the
	// variable and expands nothing (`dart pub token add --env-var`, formats/pub.md R-PUB-025). "" in the modes placeholder and none, where
	// such a client asks for the token or needs none. It is a name, not a credential; a guide reads [GuideData.TokenEnvVar].
	TokenVariable string
	// Bastion is true when the snippets are for a quader Bastion (R-BAS-007): a read-only
	// cache in front of the installation, which a lockfile written against another host
	// must resolve through. A configure template may add what the client needs for that.
	Bastion bool
	// BoundHost is the host the clients' endpoint binds to the repository (endpoints.md R-EP-005, R-EP-006, host_roots), as a client's
	// address names it: "tf.example.com", or "tf.example.com:8443" when that host's base URL has a port other than its scheme's
	// default. "" when no host of the endpoint is bound to the repository, in a guide that names no repository and for a Bastion. A
	// client that finds its registry at the root of a host reads it there (formats/terraform.md R-TF-012).
	BoundHost string
	// BoundHostPrivate is true when BoundHost resolves, on the server, to an address that is not public (loopback, a private or a
	// link-local range, shared address space): Ollama reads a model's files from such a host only through a proxy (formats/ollama.md
	// R-OLL-019). The API resolves the host only for a format whose templates or guide name this field; false otherwise and
	// when the name does not resolve.
	BoundHostPrivate bool
	// CodeLogin is true when the endpoint the addresses lie on offers the authorization code login (identity-and-authentication.md
	// R-AUTH-036), the login a client starts itself and a person approves in the browser. False for a Bastion, which offers no login; true
	// in a guide that names no repository, as no host is named there either.
	CodeLogin bool
	// LocalPrefixes are the prefixes, as the format cuts them ([PackagePrefixer]), of the packages the repository's local members hold
	// that the reader may read: the repository's own for a local repository, its local members' for a virtual one (formats/go.md
	// R-GO-018: GONOSUMDB). Distinct, in the order of the packages' names, at most the format's maximum. The API reads them only for a
	// format whose templates name this field; empty for a remote repository, for a repository whose locals hold none and in a guide.
	LocalPrefixes []string
	// UpstreamOn names, by key, the format's preset repositories of the project upstream (repositories-and-proxy.md R-REPO-066) that
	// are switched on (R-REPO-068) and that the client the snippets set up may read: the reader with the credential the snippets give,
	// anyone without one when they give none (formats/conda.md R-CONDA-021, Q-CONDA-73). A snippet points a client at a preset only
	// where it is named here, so it works on an installation whose presets are off, as a new installation's are. A template reads
	// one with `index .UpstreamOn "<key>"`, false for a preset not named. The API reads them only for a format whose templates or
	// guide name this field; empty for a Bastion, whose project upstream is the installation's, and in a guide that names no
	// repository.
	UpstreamOn map[string]bool
	// PublicKey is the PEM of the repository's primary signing key (R-REPO-080), for a format whose client takes the key's text in its
	// configuration (formats/hex.md R-HEX-022: rebar3's repo_public_key). The API reads it only for a format whose templates or guide
	// name this field; "" in a guide that names no repository, for a repository without a primary key and for a format without keys.
	PublicKey string
	// CIAudience is the audience a CI job's ID token names for the CI exchange of Quader (ci-federation.md R-CI-001): server.base_url,
	// the first default audience of a CI issuer, while the exchange is on; "" where it is off, in a guide and for a Bastion, which
	// exchanges nothing. A publish template of a client's trusted publishing renders nothing without it (formats/vsx.md R-VSX-034).
	CIAudience string
	// Facts are what the format's [SetupFacter] read of the repository the snippets are for, by the format's own names (formats/rpm.md
	// R-RPM-025): the folder a client reads the repository at, and what the repository's settings make its clients do. A template reads
	// one with `index .Facts "<name>"`, which is "" for a fact not set: for every fact of a format without the capability and in the
	// guide of a class, which names no repository.
	Facts map[string]string
}

// SetupFacter is a format whose setup snippets depend on more of the repository than its address (formats/rpm.md R-RPM-025, ADR-707):
// the folder below the repository a client reads it at, picked from the folders the repository offers, and what its settings make the
// client check. The API asks it for the client setup and the guide of a repository and passes its facts as [SetupData.Facts].
type SetupFacter interface {
	// SetupFacts reads a repository: the folders a reader picks from, and the facts of the folder the request names (SetupRepo.Root),
	// or of the format's choice when it names none.
	SetupFacts(repo SetupRepo) SetupFacts
	// SetupRoot reports whether a folder a request names is one a snippet can write; the API refuses any other before SetupFacts.
	SetupRoot(root string) bool
}

// SetupRepo is what a [SetupFacter] reads of a repository.
type SetupRepo struct {
	Class Class
	// URL is a remote repository's upstream URL, "" for another class.
	URL string
	// Config is the repository document as stored (R-REPO-004), without secrets: the format reads its own member.
	Config json.RawMessage
	// Units are the units of the repository's index in the order its index state lists them (R-API-090): an RPM repository's roots, for a
	// remote the roots it holds of its upstream. A virtual repository that keeps no index of its own has those of its local members the
	// reader may read (formats/alpine.md Q-APK-37450). None for a format without an index state.
	Units []string
	// Unchecked are the units of a remote repository whose stored upstream signature no key checks, because the repository holds none
	// (api-and-ui.md Q-UI-2379). None for another class and for a format whose remotes store no signature.
	Unchecked []string
	// Root is the folder the request names, which SetupRoot accepted; "" when it names none.
	Root string
	// Allowed are the patterns of a remote repository's delivery rules that allow a section, sorted (remote-curation.md R-CUR-001). None
	// for another class.
	Allowed []string
	// Members are the local and remote members of a virtual repository that have its format and that the reader may read, in their order,
	// one below a virtual member too, each once: Class, URL, Config and Allowed of each. None for another class.
	Members []SetupRepo
}

// SetupFacts is what a [SetupFacter] answers.
type SetupFacts struct {
	// Roots are the folders the reader picks from, in the order a screen offers them; nil for a repository whose clients read it at its
	// address alone, empty for one whose folder the reader names without a choice.
	Roots []string
	// Root is the folder the snippets name, "" for the repository itself.
	Root string
	// Facts become [SetupData.Facts].
	Facts map[string]string
}

// PackagePrefixer is a format whose setup names the prefixes of the packages a repository's local members hold ([SetupData.LocalPrefixes]):
// a Go module path's organization, which GONOSUMDB takes (formats/go.md R-GO-018).
type PackagePrefixer interface {
	// PackagePrefix cuts a normalized package name to its prefix.
	PackagePrefix(name string) string
	// MaxPackagePrefixes is the number of prefixes a snippet names at most.
	MaxPackagePrefixes() int
}

// HostVariable is the name of the environment variable a client reads the token of a host from, in the form Terraform and OpenTofu
// read (TF_TOKEN_<host>, formats/terraform.md R-TF-009): prefix, then the host in lower case with each "-" written "__" and each "."
// written "_", a label outside ASCII in its punycode form. "" for an empty host, a host with a port (the form has none) and a name
// that is no host. The setup templates and the guides call it as hostvar: {{hostvar "TF_TOKEN_" .BoundHost}}.
func HostVariable(prefix, host string) string {
	if host == "" || strings.Contains(host, ":") {
		return ""
	}
	ascii, err := idna.Lookup.ToASCII(strings.TrimSuffix(host, "."))
	if err != nil || ascii == "" {
		return ""
	}
	return prefix + strings.NewReplacer("-", "__", ".", "_").Replace(strings.ToLower(ascii))
}

// SetupFuncs are the template functions of [SetupTemplate.Template] and [GuideSection.Markdown] that do not quote: the quoting
// functions are the API's (shell, powershell, cmd, xml), the address functions too (schemeless, hostname, trimslash, registryhost).
// hostport gives a URL's host with its port, the form in which Terraform and OpenTofu name the host of a credentials block
// (formats/terraform.md R-TF-012); a value that is no URL gives itself. registryname and envname are registryName and envName,
// formatbase is formatBase; bundlehost, bundlevar, userinfo and gemhost are bundleHost, bundleVariable, withUserinfo and gemHost, the
// forms RubyGems and Bundler name a source by (formats/rubygems.md R-GEMS-023). trimslash drops one trailing slash of a URL, for a client
// that joins the base and a path with a slash of its own (freshclam's PrivateMirror, formats/clamav.md Q-CLAMAV-16; a Conan remote,
// formats/conan.md R-CONAN-025), in a guide as in a snippet. lines is factLines: the entries of a fact that holds several, one a line
// (the directories of an apk repository, formats/alpine.md Q-APK-37450).
func SetupFuncs() template.FuncMap {
	return template.FuncMap{
		"hostvar": HostVariable, "hostport": HostPort, "registryname": registryName, "envname": envName, "formatbase": formatBase,
		"bundlehost": bundleHost, "bundlevar": bundleVariable, "userinfo": withUserinfo, "gemhost": gemHost, "trimslash": trimSlash,
		"lines": factLines,
	}
}

// factLines are the lines of a fact ([SetupFacts.Facts]) that holds several values, a few by its format's bound; none for a fact
// not set.
func factLines(fact string) []string {
	if fact == "" {
		return nil
	}
	return slices.Collect(strings.SplitSeq(fact, "\n"))
}

// trimSlash drops one trailing slash of a URL.
func trimSlash(u string) string { return strings.TrimSuffix(u, "/") }

// bundleHost is the key under which Bundler finds the credentials of a source (formats/rubygems.md R-GEMS-023): the URL's host name in
// lower case, without its port, as `bundle config set <host> <user>:<token>` writes it and Bundler's Settings#credentials_for reads it
// back for every address on that host. A value that is no http or https URL gives itself.
func bundleHost(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return rawURL
	}
	return strings.ToLower(u.Hostname())
}

// bundleVariable is the environment variable Bundler reads the same credentials from (Settings.key_for): "BUNDLE_" and the host key with
// each "." written "__" and each "-" written "___", in upper case ("BUNDLE_Q___1__EXAMPLE__COM" of q-1.example.com:8443).
func bundleVariable(rawURL string) string {
	key := strings.ReplaceAll(strings.ReplaceAll(bundleHost(rawURL), ".", "__"), "-", "___")
	return "BUNDLE_" + strings.ToUpper(key)
}

// withUserinfo is a URL with user information before its host ("https://token:<ref>@host/path/"): the form in which gem sends a source's
// credentials, the only one it reads (formats/rubygems.md H-4230). A value that is no URL with a host gives itself.
func withUserinfo(rawURL, info string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return rawURL
	}
	return u.Scheme + "://" + info + "@" + strings.TrimPrefix(rawURL, u.Scheme+"://")
}

// gemHost is the address `gem push --host` and a gemspec's allowed_push_host name a source by: the URL without its trailing slash, as
// gem's credentials file keys the API key by it (formats/rubygems.md R-GEMS-023).
func gemHost(rawURL string) string { return strings.TrimSuffix(rawURL, "/") }

// formatBase is the address a repository's address lies under with the project's and the repository's keys: the URL without its
// trailing slash and its last two path segments ("https://q.example/api/conda" of "https://q.example/api/conda/p/r/"), for a client
// setting that names the repositories of another project by their key (conda's custom_channels, formats/conda.md R-CONDA-021). A value
// that is no URL or has fewer than two path segments gives itself without its trailing slash.
func formatBase(registryURL string) string {
	u, err := url.Parse(registryURL)
	if err != nil || u.Host == "" {
		return strings.TrimSuffix(registryURL, "/")
	}
	segs := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
	if len(segs) < 2 {
		return strings.TrimSuffix(registryURL, "/")
	}
	return u.Scheme + "://" + u.Host + strings.TrimSuffix("/"+strings.Join(segs[:len(segs)-2], "/"), "/")
}

// registryName is the name a client's configuration knows a repository by, made of its key (formats/cargo.md R-CARGO-022,
// Q-CARGO-62): each character other than an ASCII letter, a digit, "-" and "_" written "-" ("cargo.all" is "cargo-all"), and
// "quader-" before a key that starts with a digit, which Cargo refuses as a registry name's first character. "quader" for no key, in a
// guide that names no repository. A name of these characters needs no quoting in a shell or a TOML key.
func registryName(key string) string {
	if key == "" {
		return "quader"
	}
	b := []byte(key)
	for i, c := range b {
		if !isASCIIAlnum(c) && c != '-' && c != '_' {
			b[i] = '-'
		}
	}
	if b[0] >= '0' && b[0] <= '9' {
		return "quader-" + string(b)
	}
	return string(b)
}

// envName is a name as a part of an environment variable's name, in the form Cargo derives from a registry's name
// (CARGO_REGISTRIES_<NAME>_TOKEN, formats/cargo.md R-CARGO-022): upper case, each "-" written "_".
func envName(name string) string {
	return strings.ReplaceAll(strings.ToUpper(name), "-", "_")
}

func isASCIIAlnum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// HostPort is the host of a URL with its port, as the URL writes it ("quader.example.com:8443"); a value without a host is returned as
// it is.
func HostPort(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	return u.Host
}
