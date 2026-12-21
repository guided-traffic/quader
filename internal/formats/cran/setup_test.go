package cran

import (
	"bytes"
	"strings"
	"testing"
	"text/template"

	"github.com/guided-traffic/quader/internal/formats"
)

// renderSetup runs a template with the identity quoting functions of the API and its hostname, the URL's host without its port.
func renderSetup(t *testing.T, tpl formats.SetupTemplate, d formats.SetupData) string {
	t.Helper()
	id := func(v string) string { return v }
	host := func(v string) string {
		return strings.Split(strings.Split(strings.TrimPrefix(v, "https://"), "/")[0], ":")[0]
	}
	tm, err := template.New(tpl.ID).Option("missingkey=error").Funcs(template.FuncMap{"shell": id, "hostname": host}).Funcs(formats.SetupFuncs()).Parse(tpl.Template)
	if err != nil {
		t.Fatalf("%s: %v", tpl.ID, err)
	}
	var b bytes.Buffer
	if err := tm.Execute(&b, d); err != nil {
		t.Fatalf("%s: %v", tpl.ID, err)
	}
	return b.String()
}

// TestR_CRAN_023_Snippets renders the templates each class shows for the key cran-all, against R-CRAN-023's forms (Q-CRAN-35,
// Q-CRAN-90, Q-CRAN-91): the netrc line appended by printf for every client, R's and renv's repository named CRAN with options(netrc),
// renv's download method, pak's address with the user and no password and its three options, the install of each client, the upload of
// a local and a virtual; a public repository and the credential mode none get no netrc line and no option that names it, and a public
// repository's upload writes the line first. No snippet holds the token in an address, an R file or a command's argument other than
// printf's: the token's reference stands only in the netrc lines. Strings, under a millisecond.
func TestR_CRAN_023_Snippets(t *testing.T) {
	const url = "https://q-1.example.com:8443/api/cran/acme/cran-all/"
	const netrc = "touch ~/.netrc && chmod 600 ~/.netrc\nprintf 'machine %s login quader password %s\\n' q-1.example.com \"${QUADER_TOKEN}\" >>~/.netrc\n"
	const upload = "curl --fail-with-body --netrc -T acmehello_1.0.0.tar.gz https://q-1.example.com:8443/api/cran/acme/cran-all/src/contrib/\n"
	want := func(class formats.Class, credential, public bool) map[string]string {
		line, opt, renviron, user := "", "", "", ""
		if credential {
			line, opt, renviron, user = netrc, `, netrc = path.expand("~/.netrc")`, "RENV_DOWNLOAD_METHOD=libcurl\n", "quader@"
		}
		repos := `options(repos = c(CRAN = "` + strings.TrimSuffix(url, "/") + `")` + opt + ")\n"
		pak := "options(\n  repos = c(CRAN = \"https://" + user + "q-1.example.com:8443/api/cran/acme/cran-all\"),\n" +
			"  pkg.use_bioconductor = FALSE,\n  pkg.cran_metadata_url = \"" + url + "\",\n  pkg.sysreqs_db_update = FALSE\n)\n"
		install := ".install"
		if class == formats.Remote {
			install = ".remote.install"
		}
		f := map[string]string{
			"r.netrc.configure": line, "r.rprofile.configure": repos, "r" + install: `Rscript -e 'remotes::install_version("<package>")'` + "\n",
			"renv.netrc.configure": line, "renv.renviron.configure": renviron, "renv.rprofile.configure": repos,
			"renv" + install:      `Rscript -e 'renv::install("<package>")'` + "\n",
			"pak.netrc.configure": line, "pak.rprofile.configure": pak, "pak" + install: `Rscript -e 'pak::pkg_install("<package>")'` + "\n",
		}
		if class != formats.Remote {
			up := upload
			if public {
				up = netrc + upload
			}
			for _, c := range []string{"r", "renv", "pak"} {
				f[c+".curl.publish"] = up
			}
		}
		return f
	}
	f := New()
	for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
		for _, mode := range []struct {
			name              string
			public, anonymous bool
		}{{"private", false, false}, {"public", true, false}, {"credential mode none", false, true}} {
			d := formats.SetupData{RegistryURL: url, Repository: "acme/cran-all", Project: "acme", Key: "cran-all", RequiresAuth: !mode.public && !mode.anonymous, Anonymous: mode.anonymous}
			left := want(class, !mode.public && !mode.anonymous, mode.public)
			for _, tpl := range formats.SetupTemplatesOf(f, class) {
				got := renderSetup(t, tpl, d)
				w, ok := left[tpl.ID]
				if !ok || got != w {
					t.Errorf("%s, %s: %s =\n%s\nwant (%v)\n%s", class, mode.name, tpl.ID, got, ok, w)
				}
				delete(left, tpl.ID)
				// The token's reference stands in the netrc lines alone, as printf's argument; never in an address or an R file.
				for _, l := range strings.Split(got, "\n") {
					if strings.Contains(l, formats.SetupTokenRef) && !strings.HasPrefix(l, "printf 'machine ") {
						t.Errorf("%s, %s: %s holds the token outside the netrc line: %q", class, mode.name, tpl.ID, l)
					}
				}
				if strings.Contains(got, "://quader:") || (tpl.Lang == "text" && strings.Contains(got, formats.SetupTokenRef)) {
					t.Errorf("%s, %s: %s names a password in an address or an R file:\n%s", class, mode.name, tpl.ID, got)
				}
			}
			for id := range left {
				t.Errorf("%s, %s: %s is not shown", class, mode.name, id)
			}
		}
	}
	// Each client's install places the package and, on a version's page, the version: remotes takes it as its second argument, renv and
	// pak after "@" (R-CRAN-024).
	for _, tpl := range formats.SetupTemplatesOf(f, formats.Local) {
		if tpl.Section != "install" {
			continue
		}
		spec := tpl.VersionSpec
		if spec == "" {
			spec = "@" + formats.SetupVersionRef
		}
		got := strings.ReplaceAll(tpl.Template, formats.SetupPackageRef, "acmehello"+strings.ReplaceAll(spec, formats.SetupVersionRef, "1.0-2"))
		w := map[string]string{
			"r.install":    `Rscript -e 'remotes::install_version("acmehello", "1.0-2")'` + "\n",
			"renv.install": `Rscript -e 'renv::install("acmehello@1.0-2")'` + "\n",
			"pak.install":  `Rscript -e 'pak::pkg_install("acmehello@1.0-2")'` + "\n",
		}[tpl.ID]
		if got != w {
			t.Errorf("%s with a version = %q, want %q", tpl.ID, got, w)
		}
	}
}

// TestR_CRAN_023_TheGuideGivesACIJobItsLines renders the guide's authentication: the CI lines write ~/.netrc from the CI's secret with
// the host and the user pak's address names, make it the owner's alone, set renv's download method, restore and upload; a public
// repository says that reads need no credential. Strings, a millisecond.
func TestR_CRAN_023_TheGuideGivesACIJobItsLines(t *testing.T) {
	render := func(id string, class formats.Class, client string, anonymous bool) string {
		for _, s := range New().Guide() {
			if s.ID != id {
				continue
			}
			out, err := formats.ExecuteGuide(s, formats.GuideData{
				SetupData: formats.SetupData{RegistryURL: "https://quader.example.com:8443/api/cran/acme/cran-all/", Key: "cran-all", RequiresAuth: !anonymous, Anonymous: anonymous},
				Class:     class, Client: client, TokenEnvVar: "QUADER_TOKEN",
			})
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		t.Fatalf("no section %s", id)
		return ""
	}
	out := render("cran.authenticate", formats.Virtual, ClientR, false)
	for _, w := range []string{
		`install -m 600 /dev/null "$HOME/.netrc"`,
		`printf 'machine %s login quader password %s\n' quader.example.com "$QUADER_TOKEN" >> "$HOME/.netrc"`,
		"RENV_DOWNLOAD_METHOD=libcurl", "renv::restore()", "curl --fail-with-body --netrc -T *.tar.gz https://quader.example.com:8443/api/cran/acme/cran-all/src/contrib/",
		"QUADER_TOKEN: ${{ secrets.QUADER_TOKEN }}",
	} {
		if !strings.Contains(out, w) {
			t.Errorf("the guide's CI lines lack %q:\n%s", w, out)
		}
	}
	if out := render("cran.authenticate", formats.Remote, ClientR, true); strings.Contains(out, "printf") || !strings.Contains(out, "without a credential") {
		t.Errorf("a public repository's guide asks for a credential:\n%s", out)
	}
	if out := render("cran.configure", formats.Virtual, ClientRenv, false); !strings.Contains(out, "RENV_DOWNLOAD_METHOD=libcurl") || !strings.Contains(out, "~/.curlrc") {
		t.Errorf("renv's configure section does not name its download method:\n%s", out)
	}
	if out := render("cran.configure", formats.Virtual, ClientPak, false); !strings.Contains(out, "pkg.sysreqs_db_update = FALSE") {
		t.Errorf("pak's configure section does not name its options:\n%s", out)
	}
}
