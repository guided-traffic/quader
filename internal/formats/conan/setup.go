package conan

import "github.com/guided-traffic/quader/internal/formats"

// ClientConan is the one client of the format (R-CONAN-023): conan reads, uploads and removes through one remote.
const ClientConan = "conan"

// clients are the clients of the format: Conan 2, the major of the e2e set's client image (R-CONAN-023, R-CONAN-030).
func clients() []formats.Client {
	return []formats.Client{{ID: ClientConan, DisplayName: "Conan", Versions: []string{"2"}}}
}

// passwordVariable is the start of the variable conan reads the password of a remote from (CONAN_PASSWORD_<REMOTE>): it reads like a
// credential to kit check 8 and is a name.
const passwordVariable = "CONAN_PASSWORD_" //nolint:gosec // the start of an environment variable's name, not a credential

func optionNames() []string { return []string{passwordVariable} }

// The expressions of the remote's name and of the end of its variables (Q-CONAN-35): the repository key as Conan takes a remote's name
// (registryname of formats.SetupFuncs: every character but a letter, a digit, "-" and "_" written "-"), "quader" in a guide that names no
// repository; the variables write it in upper case with "-" as "_", as conan reads them.
const (
	remoteName = "{{registryname .Key}}"
	remoteEnv  = "{{envname (registryname .Key)}}"
)

// exampleReference is the recipe the upload snippet names, which the reader replaces with their own.
const exampleReference = "acme-hello/1.0.0"

// login gives conan the token (Q-CONAN-35): in the credential mode env (SetupData.TokenVariable) the two variables conan reads, the
// password as a reference to the variable the token stands in, then `conan remote auth`, which trades it for the token conan keeps
// (R-CONAN-008); otherwise `conan remote login` with the user, and the token typed at conan's hidden prompt. The token stands in no
// command, URL or file a snippet writes; the user name is free (R-CONAN-008 reads none), the reader's own where it is known.
const login = "{{if .TokenVariable}}" +
	"export CONAN_LOGIN_USERNAME_" + remoteEnv + "=" + user + "\n" +
	"export " + passwordVariable + remoteEnv + "=\"${{.TokenVariable}}\"\n" +
	"conan remote auth " + remoteName + "\n" +
	"{{else}}conan remote login " + remoteName + " " + user + "\n{{end}}"

const user = "{{if .Username}}{{shell .Username}}{{else}}quader{{end}}"

// SetupTemplates are the client setup snippets of R-CONAN-025 (Q-CONAN-35, Q-CONAN-71). A template sees [formats.SetupData] and never a
// token.
//
//	remote, virtual  conan remote add <name> <url> --index 0, conan remote disable conancenter: every request goes to Quader
//	local            conan remote add <name> <url>: the repository serves the team's own recipes beside the client's other remotes
//	every class      conan remote login, or the variables and conan remote auth in the credential mode env; none for a public repository
//	                 conan install --requires=<package>/<version>, and the same through a lockfile
//	local, virtual   conan upload, which logs in first on a public repository; a virtual's upload reaches its deploy target (R-CONAN-022)
//
// conan joins its routes to the remote's URL with a slash of its own, so the URL is written without its trailing slash.
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	local := []formats.Class{formats.Local}
	writable := []formats.Class{formats.Local, formats.Virtual}
	throughQuader := []formats.Class{formats.Remote, formats.Virtual}
	add := "conan remote add " + remoteName + " {{shell (trimslash .RegistryURL)}}"
	requires := "--requires=" + formats.SetupPackageRef + "/" + formats.SetupVersionRef + " -r " + remoteName
	return []formats.SetupTemplate{
		{ID: "conan.remote.configure", Client: ClientConan, Section: "configure", Lang: "shell", Classes: throughQuader, Template: add + " --index 0\nconan remote disable conancenter\n"},
		{ID: "conan.remote-local.configure", Client: ClientConan, Section: "configure", Lang: "shell", Classes: local, Template: add + "\n"},
		{ID: "conan.login.configure", Client: ClientConan, Section: "configure", Lang: "shell", Template: "{{if .RequiresAuth}}" + login + "{{end}}"},
		{ID: "conan.install", Client: ClientConan, Section: "install", Lang: "shell", Template: "conan install " + requires + "\n"},
		{
			// A lockfile pins each recipe revision with its time (R-CONAN-024); the install from it reads the pinned revisions again.
			ID: "conan.lockfile.install", Client: ClientConan, Section: "install", Lang: "shell",
			Template: "conan lock create " + requires + "\nconan install " + requires + " --lockfile=conan.lock\n",
		},
		{
			// A repository open to anonymous readers got no login among the configure snippets; an upload always needs one.
			ID: "conan.upload.publish", Client: ClientConan, Section: "publish", Lang: "shell", Classes: writable, Examples: []string{exampleReference},
			Template: "{{if and (not .RequiresAuth) (not .Anonymous)}}" + login + "{{end}}conan upload \"" + exampleReference + "\" -r " + remoteName + " -c\n",
		},
	}
}
