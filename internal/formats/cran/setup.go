package cran

import "github.com/guided-traffic/quader/internal/formats"

// The clients of the format's setup (R-CRAN-022, R-CRAN-023), each with the major the e2e set runs (R-CRAN-028): R with its own
// install.packages and remotes' install_version, renv and pak. An upload is curl's PUT of the file, a publish snippet of each client and
// not a client of its own, as none of the three uploads (Q-CRAN-13).
const (
	ClientR    = "r"
	ClientRenv = "renv"
	ClientPak  = "pak"
)

func clients() []formats.Client {
	return []formats.Client{
		{ID: ClientR, DisplayName: "R", Versions: []string{"4"}},
		{ID: ClientRenv, DisplayName: "renv", Versions: []string{"1"}},
		{ID: ClientPak, DisplayName: "pak", Versions: []string{"0"}},
	}
}

// The names the templates spell although they read like a credential (kit check 8): the netrc keyword and R's option of the same name.
// Neither is a value.
func optionNames() []string { return []string{"password"} }

// loginUser is the user name of Basic: Quader reads the token as the password whatever the name (R-CRAN-006). pak's repository address
// names it, and pak takes the password of that user and host from ~/.netrc (Q-CRAN-35), so the netrc line names the same user.
const loginUser = "quader"

// The examples of the snippets, the reader's to replace (R-API-030): a package of the organization's own, a public one a remote of CRAN
// serves, and the source package an upload sends.
const (
	examplePackage = "acmehello"
	examplePublic  = "ggplot2"
	exampleFile    = "acmehello_1.0.0.tar.gz"
)

// SetupTemplates are the client setup snippets of R-CRAN-023 (Q-CRAN-11, Q-CRAN-35, Q-CRAN-90, Q-CRAN-91):
//
//	every client      the token in ~/.netrc: the line appended by printf, a shell builtin, to a file only its owner reads
//	the address       without its trailing slash, as CRAN names a mirror: remotes joins the repository and src/contrib/Meta/archive.rds
//	                  with a slash of its own, and an empty segment is no path of Quader's
//	R                 ~/.Rprofile: the repository as the one named CRAN, and options(netrc), which R 4.6's libcurl reads
//	renv              the same in the project's .Rprofile, and RENV_DOWNLOAD_METHOD=libcurl in ~/.Renviron, so that renv downloads
//	                  with R's libcurl, which reads the netrc file, and not with a curl program, which would not (R-CRAN-023)
//	pak               ~/.Rprofile: the address with the user pak looks the netrc line up by, and pak's three options that keep every
//	                  request of pak inside Quader
//	install           Rscript -e with remotes::install_version for R (Q-CRAN-91), renv::install and pak::pkg_install with
//	                  <package>@<version>: a command of the terminal, as every install step is; the package and the version stand in
//	                  a string of R inside the shell's quotes (InString)
//	local, virtual    curl's PUT of a source package to src/contrib/; a public repository's upload writes the netrc line first
//
// A template sees [formats.SetupData] and never a token: the credential is the reference the shell expands, in a line the API drops for
// a reader who asked for snippets without one. A repository open to anonymous readers, and a reader who asked for no credential, get no
// netrc line and no option that names it. The netrc line names the host without its port: libcurl and pak look a machine up by its
// host name. The API shows the publish only to a caller who may deploy there, and a virtual repository's reaches its deploy target
// (R-CRAN-021).
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	const authed = "{{if and .RequiresAuth (not .Anonymous)}}"
	netrcLines := `touch ~/.netrc && chmod 600 ~/.netrc
printf 'machine %s login ` + loginUser + ` password %s\n' {{shell (hostname .RegistryURL)}} "` + formats.SetupTokenRef + `" >>~/.netrc
`
	netrc := authed + netrcLines + "{{end}}"
	repos := `options(repos = c(CRAN = "{{trimslash .RegistryURL}}")` + authed + `, netrc = path.expand("~/.netrc"){{end}})` + "\n"
	renviron := authed + "RENV_DOWNLOAD_METHOD=libcurl\n{{end}}"
	pakRepos := `options(` + "\n" +
		`  repos = c(CRAN = "` + authed + `{{userinfo (trimslash .RegistryURL) "` + loginUser + `"}}{{else}}{{trimslash .RegistryURL}}{{end}}"),` + "\n" +
		`  pkg.use_bioconductor = FALSE,` + "\n" +
		`  pkg.cran_metadata_url = "{{.RegistryURL}}",` + "\n" +
		`  pkg.sysreqs_db_update = FALSE` + "\n" +
		`)` + "\n"
	// A public repository's reads need no netrc line, its upload does: the publish writes it first.
	publish := "{{if and (not .RequiresAuth) (not .Anonymous)}}" + netrcLines + "{{end}}" +
		`curl --fail-with-body --netrc -T ` + exampleFile + ` {{shell (printf "%ssrc/contrib/" .RegistryURL)}}` + "\n"
	writable, remote := []formats.Class{formats.Local, formats.Virtual}, []formats.Class{formats.Remote}
	var out []formats.SetupTemplate
	for _, c := range []struct {
		client, install, versionSpec string
		configure                    []formats.SetupTemplate
	}{
		{
			ClientR, `Rscript -e 'remotes::install_version("` + formats.SetupPackageRef + `")'` + "\n", `", "` + formats.SetupVersionRef,
			[]formats.SetupTemplate{{ID: "r.rprofile.configure", Lang: "text", File: "~/.Rprofile", FileIs: formats.FilePart, Template: repos}},
		},
		{
			ClientRenv, `Rscript -e 'renv::install("` + formats.SetupPackageRef + `")'` + "\n", "",
			[]formats.SetupTemplate{
				{ID: "renv.renviron.configure", Lang: "text", File: "~/.Renviron", FileIs: formats.FilePart, Template: renviron},
				{ID: "renv.rprofile.configure", Lang: "text", File: ".Rprofile", FileIs: formats.FilePart, Template: repos},
			},
		},
		{
			ClientPak, `Rscript -e 'pak::pkg_install("` + formats.SetupPackageRef + `")'` + "\n", "",
			[]formats.SetupTemplate{{ID: "pak.rprofile.configure", Lang: "text", File: "~/.Rprofile", FileIs: formats.FilePart, Template: pakRepos}},
		},
	} {
		out = append(out, formats.SetupTemplate{ID: c.client + ".netrc.configure", Client: c.client, Section: "configure", Lang: "shell", Template: netrc})
		for _, t := range c.configure {
			t.Client, t.Section = c.client, "configure"
			out = append(out, t)
		}
		out = append(out,
			formats.SetupTemplate{
				ID: c.client + ".install", Client: c.client, Section: "install", Lang: "shell", InString: true, Template: c.install,
				VersionSpec: c.versionSpec, PackageExample: examplePackage, Classes: writable,
			},
			formats.SetupTemplate{
				ID: c.client + ".remote.install", Client: c.client, Section: "install", Lang: "shell", InString: true, Template: c.install,
				VersionSpec: c.versionSpec, PackageExample: examplePublic, Classes: remote,
			},
			formats.SetupTemplate{
				ID: c.client + ".curl.publish", Client: c.client, Section: "publish", Lang: "shell", Template: publish,
				Examples: []string{exampleFile}, Classes: writable,
			},
		)
	}
	return out
}
