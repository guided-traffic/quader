package rpm

import (
	"regexp"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// The client IDs (R-RPM-023, R-RPM-025): dnf and yum read one .repo file, yum being a link to the system's dnf, so they are one client;
// zypper reads its own .repo file and its credentials from credentials.d.
const (
	ClientDNF    = "dnf"
	ClientZypper = "zypper"
)

// clients are the tested clients of the format (R-RPM-023): dnf 4 of RHEL 8, 9 and 10 and their rebuilds, dnf5 of Fedora, and zypper of
// openSUSE Leap 16.
func clients() []formats.Client {
	return []formats.Client{
		{ID: ClientDNF, DisplayName: "DNF (dnf, yum)", Versions: []string{"4.7", "4.14", "4.20", "5.4"}},
		{ID: ClientZypper, DisplayName: "zypper", Versions: []string{"1.14"}},
	}
}

// The names the snippets derive from the repository, per project and repository so that two repositories of one host never share one
// (R-RPM-025): the section of the .repo file, its file for dnf and for zypper, zypper's credential file and the key file. The project and
// the key are the SetupData's.
const (
	tplName    = `quader-{{or .Project "<project>"}}-{{or .Key "<repository>"}}`
	tplKeyFile = `/etc/pki/rpm-gpg/RPM-GPG-KEY-` + tplName
	tplDNFRepo = `/etc/yum.repos.d/` + tplName + `.repo`
	tplZypRepo = `/etc/zypp/repos.d/` + tplName + `.repo`
	tplZypAuth = `/etc/zypp/credentials.d/` + tplName
	tplUser    = `{{if .Username}}{{shell .Username}}{{else}}quader{{end}}`
	tplKeyURL  = `{{shell (printf "%ssigning-key.asc" .RegistryURL)}}`
	// tplRoot is the folder the client reads the repository at, with its slash: the one the reader picked, else the format's choice
	// (setupFacts); a repository whose folder the reader has to name and has not shows rootExample.
	tplRoot = `{{with index .Facts "root"}}{{.}}{{else}}{{if index .Facts "rooted"}}` + rootExample + `{{end}}{{end}}`
	// tplBaseURL is the client's address of the root, in a .repo file: dnf's variables stand as they are.
	tplBaseURL = `{{.RegistryURL}}` + tplRoot
	// tplPublishURL is the address a package is uploaded into: the root, unless it holds a client's variable, which only the client
	// expands; then the reader names the folder.
	tplPublishURL = `{{shell (printf "%s%s" .RegistryURL (or (index .Facts "publish") (index .Facts "root")))}}`
	// tplName in a name= line: the repository as people read it.
	tplTitle = `quader {{or .Project "<project>"}}/{{or .Key "<repository>"}}`
	// The key file of the repository, fetched once with curl (Q-RPM-29): the credential reaches curl as configuration on standard input,
	// never as an argument (Q-UI-1336); printf is a builtin of the shell.
	tplFetchKey = `{{if .RequiresAuth}}printf 'user = "%s:%s"\n' ` + tplUser + ` "` + formats.SetupTokenRef + `" | sudo curl -fsS --config - -o ` + tplKeyFile + ` ` + tplKeyURL + `
{{else}}sudo curl -fsS -o ` + tplKeyFile + ` ` + tplKeyURL + `
{{end}}`
	// tplDNFCredentials appends the credential to the .repo file, which only root can read (Q-RPM-29).
	tplDNFCredentials = `{{if .RequiresAuth}}printf 'username=%s\npassword=%s\n' ` + tplUser + ` "` + formats.SetupTokenRef + `" | sudo tee -a ` + tplDNFRepo + ` >/dev/null
{{end}}`
	// tplZypCredentials writes zypper's credential file, which only root can read (Q-RPM-30).
	tplZypCredentials = `{{if .RequiresAuth}}sudo install -m 0600 /dev/null ` + tplZypAuth + `
printf 'username=%s\npassword=%s\n' ` + tplUser + ` "` + formats.SetupTokenRef + `" | sudo tee ` + tplZypAuth + ` >/dev/null
{{end}}`
	// tplUnchecked and tplUnknown say what a remote without upstream keys rests on (Q-RPM-27620), as comments of the shell before the
	// commands, so that no file of a client holds them: its upstream signs, or the remote has read nothing yet and cannot say.
	tplUnchecked = `# The upstream signs its metadata, but this repository holds no key to check it with: the metadata rests on TLS alone.
# The packages are still checked. An administrator can add the upstream's key to the repository's upstream keys.
`
	tplUnknown = `# This repository holds no key of its upstream. If the upstream signs its metadata, nothing checks that signature: the metadata rests on TLS alone.
# The packages are still checked. An administrator can add the upstream's key to the repository's upstream keys.
`
	tplMetadataNote = `{{with index .Facts "metadata"}}{{if eq . "unchecked"}}` + tplUnchecked + `{{else}}` + tplUnknown + `{{end}}{{end}}`
	tplZypCredRef   = `{{if .RequiresAuth}}?credentials=` + tplName + `{{end}}`
)

// rootExample is what a snippet writes for the folder of a repository whose clients read it at a folder the reader has not named: a
// local repository with a folder depth and no package yet, a virtual one with no folder, a remote of no preset whose reader named none.
const rootExample = "<folder>/"

// publishStem is the name, version and release of the package file a publish snippet uploads; its release's dist tag and its
// architecture follow the folder (tplPublishFile).
const publishStem = "hello-1.0-1"

// tplPublishFile is the package file a publish snippet uploads, named as rpm names it for the folder it goes to (Q-RPM-80): the
// release's dist tag of the folder's first segment and the architecture of its last (publishTags), noarch where the folder names none.
const tplPublishFile = publishStem + `{{with index .Facts "release"}}.{{.}}{{end}}.{{or (index .Facts "arch") "noarch"}}` + packageExt

// archFolder reports whether a folder is named after an architecture rpm writes into a package's file name.
func archFolder(s string) bool {
	switch s {
	case "noarch", "src", "nosrc", "x86_64", "aarch64", "i686", "i586", "i386", "ppc64le", "ppc64", "s390x", "armv7hl", "riscv64", "loongarch64":
		return true
	}
	return false
}

// distFolder is a folder named after a release's dist tag: Enterprise Linux's el10, Fedora's fc45.
var distFolder = regexp.MustCompile(`^(el|fc)[1-9][0-9]*$`)

// publishTags are the dist tag and the architecture a package uploaded into root is named with (Q-RPM-80): the dist tag where the root's
// first segment names a release, the architecture where its last names one; "" for what the root does not say.
func publishTags(root string) (release, arch string) {
	segs := strings.Split(strings.Trim(root, "/"), "/")
	if distFolder.MatchString(segs[0]) {
		release = segs[0]
	}
	if last := segs[len(segs)-1]; archFolder(last) {
		arch = last
	}
	return release, arch
}

// SetupTemplates are the client setup snippets of R-RPM-025 and R-UI-018: for dnf and for zypper, how to trust the repository's key, the
// .repo file with the folder its address names and the credential in a file only root can read, how to install and how to upload. A
// template sees [formats.SetupData] and never a credential: the credential is a reference to the environment variable that the shell
// expands itself, in a line the API drops when the reader asked for snippets without one. The .repo file is written through a quoted
// here-document, so dnf's variables ($releasever, $basearch) stay as they are; the credential is appended by printf.
//
// A local or virtual repository is checked by Quader's signature of its metadata, which names every package's SHA-256: repo_gpgcheck=1
// and gpgcheck=0 (Q-RPM-29). A remote with upstream keys is checked by those keys, its metadata and its packages; a remote without them
// by the distribution's own keys on each machine (setupFacts). No snippet puts a credential in a URL.
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	stored := []formats.Class{formats.Local, formats.Virtual}
	remote := []formats.Class{formats.Remote}
	install := []formats.SetupTemplate{
		{ID: "dnf.install", Client: ClientDNF, Section: "install", Lang: "shell", Template: "sudo dnf install " + formats.SetupPackageRef + "\n", VersionSpec: "-" + formats.SetupVersionRef},
		{ID: "zypper.install", Client: ClientZypper, Section: "install", Lang: "shell", Template: "sudo zypper install " + formats.SetupPackageRef + "\n", VersionSpec: "=" + formats.SetupVersionRef},
	}
	// An upload names the folder: curl appends the file's name to an address that ends in a slash (R-RPM-009).
	publish := `printf 'user = "%s:%s"\n' ` + tplUser + ` "` + formats.SetupTokenRef + `" | curl -fsS --config - --upload-file ./` + tplPublishFile + ` ` + tplPublishURL + `
`
	out := []formats.SetupTemplate{
		{ID: "dnf.shell.configure", Client: ClientDNF, Section: "configure", Lang: "shell", Template: dnfConfigure(false), Classes: stored, Examples: []string{rootExample}},
		{ID: "dnf.remote.configure", Client: ClientDNF, Section: "configure", Lang: "shell", Template: dnfConfigure(true), Classes: remote, Examples: []string{rootExample}},
		{ID: "zypper.shell.configure", Client: ClientZypper, Section: "configure", Lang: "shell", Template: zypperConfigure(false), Classes: stored, Examples: []string{rootExample}},
		{ID: "zypper.remote.configure", Client: ClientZypper, Section: "configure", Lang: "shell", Template: zypperConfigure(true), Classes: remote, Examples: []string{rootExample}},
		{ID: "dnf.curl.publish", Client: ClientDNF, Section: "publish", Lang: "shell", Template: publish, Classes: stored, Examples: []string{publishStem}},
		{ID: "zypper.curl.publish", Client: ClientZypper, Section: "publish", Lang: "shell", Template: publish, Classes: stored, Examples: []string{publishStem}},
	}
	return append(out, install...)
}

// dnfConfigure is dnf's configure snippet: the key file once, then the .repo file (Q-RPM-29). A remote's is checked by its upstream keys,
// which it serves as signing-key.asc, metadata and packages both; a remote without them by the distribution's key on each machine, its
// metadata unchecked by the client (Fedora and EPEL sign none, H-4001), which the snippet says where the upstream signs them.
func dnfConfigure(remote bool) string {
	checks := `repo_gpgcheck=1
gpgcheck=0
gpgkey=file://` + tplKeyFile + `
`
	fetch := tplFetchKey
	if remote {
		checks = `{{if eq (index .Facts "keys") "distribution"}}repo_gpgcheck=0
gpgcheck=1
{{with index .Facts "distributionKey"}}gpgkey={{.}}
{{end}}{{else}}repo_gpgcheck=1
gpgcheck=1
gpgkey=file://` + tplKeyFile + `
{{end}}`
		fetch = tplMetadataNote + `{{if ne (index .Facts "keys") "distribution"}}` + tplFetchKey + `{{end}}`
	}
	return fetch + `sudo install -m 0600 /dev/null ` + tplDNFRepo + `
sudo tee ` + tplDNFRepo + ` >/dev/null <<'REPO'
[` + tplName + `]
name=` + tplTitle + `
baseurl=` + tplBaseURL + `
` + checks + `skip_if_unavailable=0
metadata_expire=300
REPO
` + tplDNFCredentials
}

// zypperConfigure is zypper's configure snippet: the key imported into rpm's database, which zypper trusts, the credential file and the
// .repo file that names it (Q-RPM-30). openSUSE and SUSE have no /etc/pki/rpm-gpg, so the snippet makes the key file's folder first
// (Q-RPM-78). A remote without upstream keys is checked by the keys each machine trusts already: its packages, and its metadata only where
// the preset's distribution signs them with such a key (openSUSE), since zypper refuses unsigned metadata and metadata by a key rpm's
// database lacks under repo_gpgcheck=1 (Q-RPM-79).
func zypperConfigure(remote bool) string {
	importKey := `sudo install -d -m 0755 /etc/pki/rpm-gpg
` + tplFetchKey + `sudo rpm --import ` + tplKeyFile + `
`
	checks := `repo_gpgcheck=1
pkg_gpgcheck=0
gpgkey=file://` + tplKeyFile + `
`
	if remote {
		importKey = `{{if not (index .Facts "signedMetadata")}}` + tplMetadataNote + `{{end}}{{if ne (index .Facts "keys") "distribution"}}` + importKey + `{{end}}`
		checks = `{{if eq (index .Facts "keys") "distribution"}}repo_gpgcheck={{if index .Facts "signedMetadata"}}1{{else}}0{{end}}
pkg_gpgcheck=1
{{else}}repo_gpgcheck=1
pkg_gpgcheck=1
gpgkey=file://` + tplKeyFile + `
{{end}}`
	}
	return importKey + tplZypCredentials + `sudo tee ` + tplZypRepo + ` >/dev/null <<'REPO'
[` + tplName + `]
name=` + tplTitle + `
enabled=1
autorefresh=1
type=rpm-md
baseurl=` + tplBaseURL + tplZypCredRef + `
` + checks + `REPO
`
}

// optionNames are the client options a template spells although their names contain "password" (kit check 8): the field of the .repo
// file and of zypper's credential file, never a value.
func optionNames() []string { return []string{"password"} }

// rootVariable is a variable of dnf and zypper in a folder ($releasever, ${basearch}).
var rootVariable = regexp.MustCompile(`\$[a-z_]+|\$\{[a-z_]+\}`)

// rootSegment is a folder's segment once its variables are taken out: the characters of a path's segment (Q-RPM-41).
var rootSegment = regexp.MustCompile(`^[A-Za-z0-9._+~^-]*$`)

// SetupRoot implements [formats.SetupFacter]: a folder a request names is at most 16 segments and 1,024 bytes, each segment of the
// characters of a path (Q-RPM-41) and of the clients' variables, none of them "." or ".."; a leading and a trailing slash are dropped.
func (f *Format) SetupRoot(root string) bool {
	root = strings.Trim(root, "/")
	if root == "" || len(root) > maxPathBytes {
		return root == ""
	}
	segs := strings.Split(root, "/")
	if len(segs) > maxDirs {
		return false
	}
	for _, s := range segs {
		if s == "" || s == "." || s == ".." || len(s) > maxSegmentBytes || !rootSegment.MatchString(rootVariable.ReplaceAllString(s, "")) {
			return false
		}
	}
	return true
}

// presetSetup is what the setup of a remote of a preset offers: the folders of its tree, the distribution's key file, whether the
// distribution signs its metadata with a key its machines trust already (zypper's repo_gpgcheck, Q-RPM-79), and whether it signs none.
type presetSetup struct {
	roots    []string
	key      string
	signed   bool
	unsigned bool
}

// presetRoots are the folders of a preset's tree a remote of it offers (R-RPM-025): each a root of every release and architecture the
// tree holds, by the clients' variables, so that one .repo file serves every host; and the key file the distribution's release package
// installs, for a remote that carries no upstream keys. False for an ID of no preset.
func presetRoots(id string) (presetSetup, bool) {
	el := func(release string) []string {
		return []string{release + "/BaseOS/$basearch/os", release + "/AppStream/$basearch/os", release + "/CRB/$basearch/os"}
	}
	switch id {
	case "rocky", "almalinux":
		return presetSetup{roots: el("$releasever")}, true
	case "centos-stream":
		return presetSetup{roots: el("$stream")}, true
	case "fedora":
		return presetSetup{
			roots: []string{"releases/$releasever/Everything/$basearch/os", "updates/$releasever/Everything/$basearch"},
			key:   "file:///etc/pki/rpm-gpg/RPM-GPG-KEY-fedora-$releasever-$basearch", unsigned: true,
		}, true
	case "epel":
		return presetSetup{roots: []string{"$releasever/Everything/$basearch"}, key: "file:///etc/pki/rpm-gpg/RPM-GPG-KEY-EPEL-$releasever", unsigned: true}, true
	case "opensuse":
		return presetSetup{roots: []string{"tumbleweed/repo/oss", "distribution/leap/$releasever/repo/oss"}, signed: true}, true
	}
	return presetSetup{}, false
}

// SetupFacts implements [formats.SetupFacter] (R-RPM-025, Q-RPM-72): the folder a client's address names and, for a remote, which keys
// check it.
//
//   - A local repository of folder depth 0 is one root, its address; one of a depth offers the roots it has, and the reader names one
//     until it has any.
//   - A virtual repository offers its roots: those its last builds published and those its setting rpm.paths lists.
//   - A remote of a preset offers the preset's roots; a remote of another upstream the reader names one, or its address is a root itself.
//     A remote with upstream keys is checked by them (keys ""); one without by the distribution's own keys (keys "distribution") and,
//     for Fedora and EPEL, the key file their release package installs (distributionKey); openSUSE's metadata by the key every openSUSE
//     machine trusts (signedMetadata). metadata says what the metadata of one without keys rest on (metadataRest).
//   - The publish snippet's file carries the dist tag (release) and the architecture (arch) the folder names (publishTags).
func (f *Format) SetupFacts(repo formats.SetupRepo) formats.SetupFacts {
	set := SettingsOf(repo.Config)
	var roots []string
	keys, distKey, metadata, signed := "", "", "", false
	switch repo.Class {
	case formats.Local:
		if set.Depth == 0 {
			return formats.SetupFacts{Facts: map[string]string{}}
		}
		roots = withoutTop(repo.Units)
	case formats.Virtual:
		roots = withoutTop(append(slices.Clone(repo.Units), set.Paths...))
	case formats.Remote:
		roots = []string{}
		p, ok := presetOf(repo.URL)
		if ok {
			roots, distKey, signed = slices.Clone(p.roots), p.key, p.signed
		}
		if strings.TrimSpace(set.UpstreamKeys) == "" {
			keys, metadata = "distribution", metadataRest(repo, p.unsigned)
		}
	}
	root := strings.Trim(repo.Root, "/")
	if root == "" && len(roots) > 0 {
		root = roots[0]
	}
	facts := map[string]string{"rooted": "yes"}
	if keys != "" {
		facts["keys"] = keys
	}
	if metadata != "" {
		facts["metadata"] = metadata
	}
	if distKey != "" {
		facts["distributionKey"] = distKey
	}
	if signed && keys != "" {
		facts["signedMetadata"] = "yes"
	}
	if root != "" {
		facts["root"] = root + "/"
		if rootVariable.MatchString(root) {
			facts["publish"] = rootExample
		}
		release, arch := publishTags(root)
		if release != "" {
			facts["release"] = release
		}
		if arch != "" {
			facts["arch"] = arch
		}
	} else if repo.Class == formats.Remote || slices.Contains(repo.Units, "") {
		// A remote of another upstream is read at its address when the reader names no folder: its URL may be a root itself.
		// A virtual whose local member has depth 0 has the top as a root.
		delete(facts, "rooted")
	}
	return formats.SetupFacts{Roots: roots, Root: root, Facts: facts}
}

// metadataRest says what the snippets of a remote without upstream keys tell its reader of the metadata (Q-RPM-27620): "unchecked" where the
// remote stored a signature a key could check, "unknown" while it holds nothing of its upstream, and "" where the upstream signs none, which
// what the remote holds shows, or its preset (unsigned) before the first request.
func metadataRest(repo formats.SetupRepo, unsigned bool) string {
	switch {
	case len(repo.Unchecked) > 0:
		return "unchecked"
	case len(repo.Units) == 0 && !unsigned:
		return "unknown"
	}
	return ""
}

var _ formats.SetupFacter = (*Format)(nil)

// withoutTop is the distinct folders of a list, in its order, without the top ("" for the depth 0), which a screen offers as the empty
// field.
func withoutTop(units []string) []string {
	out := []string{}
	for _, u := range units {
		if u = strings.Trim(u, "/"); u != "" && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

// presetOf is the preset whose tree a remote's upstream URL is, compared without a trailing slash.
func presetOf(url string) (presetSetup, bool) {
	url = strings.TrimSuffix(url, "/")
	for _, p := range upstreamPresets() {
		if strings.TrimSuffix(p.URL, "/") == url {
			return presetRoots(p.ID)
		}
	}
	return presetSetup{}, false
}
