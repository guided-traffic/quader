package pypi

import "github.com/guided-traffic/quader/internal/formats"

// The client IDs (R-PYPI-020, Q-PYPI-35): pip installs and Twine publishes, so the two are one client of the setup, as the packaging
// guide pairs them; uv and Poetry each do both.
const (
	ClientPip    = "pip"
	ClientUV     = "uv"
	ClientPoetry = "poetry"
)

// clients are the native clients of the format (R-PYPI-001, R-PYPI-019). The tested versions join with the e2e set (R-PYPI-025).
func clients() []formats.Client {
	return []formats.Client{
		{ID: ClientPip, DisplayName: "pip and Twine"},
		{ID: ClientUV, DisplayName: "uv"},
		{ID: ClientPoetry, DisplayName: "Poetry"},
	}
}

// The names the templates spell although they read like a credential (kit check 8): the user name of every token, uv's and Twine's
// variables and the netrc keyword. None is a value; the longer names stand before the word they hold, so the kit strips them whole.
const (
	tokenUser   = "__token__"
	uvIndexUser = "UV_INDEX_QUADER_USERNAME"
	uvIndexPass = "UV_INDEX_QUADER_PASSWORD" //nolint:gosec // the name of an environment variable, not a credential
	twinePass   = "TWINE_PASSWORD"           //nolint:gosec // the name of an environment variable, not a credential
)

func optionNames() []string {
	return []string{uvIndexPass, twinePass, tokenUser, "password"}
}

// indexURL is the expression of the index URL (R-PYPI-002): `simple/` below the repository URL, which ends in its slash.
const indexURL = `{{.RegistryURL}}simple/`

// exampleDist is the files a publish names where the reader names theirs (R-API-030): what `python -m build` writes.
const exampleDist = "dist/*"

// SetupTemplates are the client setup snippets of R-PYPI-020 (Q-PYPI-20): how pip, uv and Poetry read the index, where each keeps the
// token, how a package is installed, and how Twine, uv and Poetry publish. The token is never in pip.conf, pyproject.toml or a command a
// shell's history keeps: pip reads it from ~/.netrc, which a command writes, because netrc expands no variable; uv and Twine from their
// variables (uv's of the index, which `uv publish --index` reads the index and uploads with, R-PYPI-019); Poetry from its credential
// store, which asks for it at a prompt. A template sees [formats.SetupData] and never a token: the
// credential is the reference the shell expands, in a line the API drops for a reader who asked for snippets without one.
//
// A publish goes to the repository URL itself, Twine's, uv's and Poetry's upload URL (Q-PYPI-1); the API shows it only to a caller who
// may deploy there, so a remote never shows it. uv keeps its publish URL in pyproject.toml beside the index, so a remote's pyproject.toml
// names the index alone.
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	pipConf := "[global]\nindex-url = " + indexURL + "\n"
	netrc := `{{if .RequiresAuth}}touch ~/.netrc && chmod 600 ~/.netrc
printf 'machine %s login ` + tokenUser + ` password %s\n' {{hostname .RegistryURL}} "` + formats.SetupTokenRef + `" >>~/.netrc
{{end}}`
	pypirc := `[distutils]
index-servers =
    quader

[quader]
repository = {{.RegistryURL}}
username = ` + tokenUser + "\n"
	twine := twinePass + `="` + formats.SetupTokenRef + `" \
  twine upload -r quader ` + exampleDist + "\n"
	// SetupData has no class: the two forms of uv's pyproject.toml are two templates of their classes.
	uvIndex := func(publish bool) string {
		s := "[[tool.uv.index]]\nname = \"quader\"\nurl = \"" + indexURL + "\"\n"
		if publish {
			s += "publish-url = \"{{.RegistryURL}}\"\n"
		}
		return s + "default = true\n"
	}
	uvCreds := `export ` + uvIndexUser + `=` + tokenUser + `
export ` + uvIndexPass + `="` + formats.SetupTokenRef + `"
`
	uvEnv := `{{if .RequiresAuth}}` + uvCreds + `{{end}}`
	// The publish needs the credential the configure snippet sets only for a repository that is not open to anonymous readers.
	uvPublishCmd := `{{if and (not .RequiresAuth) (not .Anonymous)}}` + uvCreds + `{{end}}uv publish --index quader` + "\n"
	poetrySource := `poetry source add --priority=primary quader {{shell (printf "%ssimple/" .RegistryURL)}}
{{if .RequiresAuth}}poetry config http-basic.quader ` + tokenUser + `
{{end}}`
	poetryPublish := `poetry config repositories.quader {{shell .RegistryURL}}
poetry publish -r quader
`
	writable := []formats.Class{formats.Local, formats.Virtual}
	const exact = "==" + formats.SetupVersionRef
	return []formats.SetupTemplate{
		{ID: "pip.pipconf.configure", Client: ClientPip, Section: "configure", Lang: "ini", File: "pip.conf", FileIs: formats.FileWhole, Template: pipConf},
		{ID: "pip.netrc.configure", Client: ClientPip, Section: "configure", Lang: "shell", Template: netrc},
		{ID: "pip.install", Client: ClientPip, Section: "install", Lang: "shell", Template: "pip install " + formats.SetupPackageRef + "\n", VersionSpec: exact},
		{ID: "pip.pypirc.publish", Client: ClientPip, Section: "publish", Lang: "ini", File: "~/.pypirc", FileIs: formats.FileWhole, Template: pypirc},
		{ID: "pip.twine.publish", Client: ClientPip, Section: "publish", Lang: "shell", Template: twine, Examples: []string{exampleDist}},

		{ID: "uv.pyproject.configure", Client: ClientUV, Section: "configure", Lang: "ini", File: "pyproject.toml", FileIs: formats.FilePart, Template: uvIndex(true), Classes: writable},
		{ID: "uv.pyproject-read.configure", Client: ClientUV, Section: "configure", Lang: "ini", File: "pyproject.toml", FileIs: formats.FilePart, Template: uvIndex(false), Classes: []formats.Class{formats.Remote}},
		{ID: "uv.token-env.configure", Client: ClientUV, Section: "configure", Lang: "shell", Template: uvEnv},
		{ID: "uv.install", Client: ClientUV, Section: "install", Lang: "shell", Template: "uv add " + formats.SetupPackageRef + "\n", VersionSpec: exact},
		{ID: "uv.publish", Client: ClientUV, Section: "publish", Lang: "shell", Template: uvPublishCmd},

		{ID: "poetry.source.configure", Client: ClientPoetry, Section: "configure", Lang: "shell", Template: poetrySource},
		{ID: "poetry.install", Client: ClientPoetry, Section: "install", Lang: "shell", Template: "poetry add " + formats.SetupPackageRef + "\n", VersionSpec: exact},
		{ID: "poetry.publish", Client: ClientPoetry, Section: "publish", Lang: "shell", Template: poetryPublish},
	}
}
