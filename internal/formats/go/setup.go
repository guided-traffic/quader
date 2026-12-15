package gomod

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// ClientGo is the one client of the format (R-GO-017, R-GO-018): the go command reads; a publish is `git archive` and curl, a publish
// snippet of the go client and not a client of its own, as the go command has no publish (Q-GO-4).
const ClientGo = "go"

// clients are the clients of the format, with the release the e2e set runs: the toolchain of go.mod (R-GO-017). Every Go release since
// 1.13 speaks the protocol and the checksum database [I]; `GOAUTH`, which reads ~/.netrc by default, since Go 1.24.
func clients() []formats.Client {
	return []formats.Client{{ID: ClientGo, DisplayName: "Go (go command)", Versions: []string{"1"}}}
}

// The names the templates spell although they read like a credential (kit check 8): the netrc keyword. It is no value.
func optionNames() []string { return []string{"password"} }

// sumDBName is the checksum database GOSUMDB names (Q-GO-43): Go's own, the one the preset's remote relays; the go command knows its
// key, so the line needs no key. A remote of another database is the reader's to name in its place.
const sumDBName = "sum.golang.org"

// loginUser is the user name of Basic: Quader reads the token as the password whatever the name (R-AUTH-001, R-GO-002).
const loginUser = "quader"

// The examples of the snippets, the reader's to replace (R-API-030): the organization's module, its tag, the zip `git archive` writes,
// and the prefix of the organization's modules for GONOSUMDB when the repository's local members hold none.
const (
	exampleModule  = "git.example.com/acme/lib"
	exampleVersion = "v1.4.0"
	exampleZip     = "lib.zip"
	examplePrefix  = "git.example.com/acme"
	// examplePublic is the example of a remote's install: a public module, which a remote of proxy.golang.org serves.
	examplePublic = "golang.org/x/text"
)

// SetupTemplates are the client setup snippets of R-GO-018 (Q-GO-17): the token in ~/.netrc, which the go command reads for every
// https request to that host (`GOAUTH=netrc`, its default) and sends nowhere else; the repository as the only GOPROXY, without
// `,direct`; GOSUMDB naming sum.golang.org at the repository's relay, which the go command then reads in place of the database's own
// address and of the question `supported`, so that it never connects to the database itself (Q-GO-43); GONOSUMDB with the prefixes of
// the modules the repository's local members hold ([formats.SetupData.LocalPrefixes]), so that the go command never asks the checksum
// database for them; `go get`; and the publish of a tag by `git archive` and curl
// (R-GO-006). A template sees [formats.SetupData] and never a token: the credential is the reference the shell expands, in a line the API
// drops for a reader who asked for snippets without one; printf is a builtin, so the token stands in no process list, and curl reads its
// user from the configuration on standard input.
//
// The ~/.netrc line names the host with its port when the address has one: the go command looks a credential up by the address's host
// and port ([V-doc] auth.loadCredential). A repository open to anonymous readers, and a reader who asked for no credential, get no line.
// A remote alone gets no GONOSUMDB: a public module is checked against the database it is in. The API shows the publish only to a
// caller who may deploy there, so a remote never shows it, and a virtual repository's goes to its deploy target (R-GO-016).
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	netrc := `{{if and .RequiresAuth (not .Anonymous)}}touch ~/.netrc && chmod 600 ~/.netrc
printf 'machine %s login ` + loginUser + ` password %s\n' {{shell (hostport .RegistryURL)}} "` + formats.SetupTokenRef + `" >>~/.netrc
{{end}}`
	proxy := "go env -w GOPROXY={{shell (trimslash .RegistryURL)}}\n"
	sumDB := `go env -w GOSUMDB={{shell (printf "` + sumDBName + ` %ssumdb/` + sumDBName + `" .RegistryURL)}}` + "\n"
	noSumDB := `go env -w GONOSUMDB={{if .LocalPrefixes}}{{range $i, $p := .LocalPrefixes}}{{if $i}},{{end}}{{shell $p}}{{end}}{{else}}` +
		examplePrefix + "{{end}}\n"
	install := "go get " + formats.SetupPackageRef + "\n"
	zipPath := exampleModule + "/@v/" + exampleVersion + ".zip"
	publish := "git -c core.autocrlf=input -c core.eol=lf archive --format=zip --prefix=" + exampleModule + "@" + exampleVersion +
		"/ -o " + exampleZip + " " + exampleVersion + "\n" +
		`curl --fail-with-body --config - -T ` + exampleZip + ` {{shell (printf "%s` + zipPath + `" .RegistryURL)}} <<EOF
user = "` + loginUser + `:` + formats.SetupTokenRef + `"
EOF
`
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.SetupTemplate{
		{ID: "go.netrc.configure", Client: ClientGo, Section: "configure", Lang: "shell", Template: netrc},
		{ID: "go.proxy.configure", Client: ClientGo, Section: "configure", Lang: "shell", Template: proxy},
		{ID: "go.sumdb.configure", Client: ClientGo, Section: "configure", Lang: "shell", Template: sumDB},
		{ID: "go.nosumdb.configure", Client: ClientGo, Section: "configure", Lang: "shell", Template: noSumDB, Examples: []string{examplePrefix}, Classes: writable},
		{ID: "go.install", Client: ClientGo, Section: "install", Lang: "shell", Template: install, PackageExample: exampleModule, Classes: writable},
		{ID: "go.remote.install", Client: ClientGo, Section: "install", Lang: "shell", Template: install, PackageExample: examplePublic, Classes: []formats.Class{formats.Remote}},
		{ID: "go.zip.publish", Client: ClientGo, Section: "publish", Lang: "shell", Template: publish, Examples: []string{exampleModule, exampleVersion, exampleZip}},
	}
}

// maxPrefixes is the number of prefixes GONOSUMDB's line names at most (R-GO-018): a few organizations' paths, not a list of modules.
const maxPrefixes = 5

// PackagePrefix implements [formats.PackagePrefixer]: the first two elements of a module path, the organization's prefix GONOSUMDB takes
// (`git.example.com/acme` of `git.example.com/acme/lib/v2`); a path of one element is its own prefix.
func (f *Format) PackagePrefix(module string) string {
	first, rest, ok := strings.Cut(module, "/")
	if !ok {
		return module
	}
	second, _, _ := strings.Cut(rest, "/")
	return first + "/" + second
}

// MaxPackagePrefixes implements [formats.PackagePrefixer].
func (f *Format) MaxPackagePrefixes() int { return maxPrefixes }

var _ formats.PackagePrefixer = (*Format)(nil)
