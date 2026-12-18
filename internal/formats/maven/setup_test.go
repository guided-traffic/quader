package maven

import (
	"bytes"
	"encoding/xml"
	"html"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"text/template"

	"github.com/guided-traffic/quader/internal/formats"
)

// renderSetup runs a template with the API's XML quoting and the identity for the other functions, which these templates do not call.
func renderSetup(t *testing.T, tpl formats.SetupTemplate, d formats.SetupData) string {
	t.Helper()
	id := func(v string) string { return v }
	tm, err := template.New(tpl.ID).Option("missingkey=error").Funcs(template.FuncMap{
		"shell": id, "powershell": id, "cmd": id, "xml": html.EscapeString, "schemeless": id, "registryhost": id, "hostname": hostname, "trimslash": id,
	}).Funcs(formats.SetupFuncs()).Parse(tpl.Template)
	if err != nil {
		t.Fatalf("%s: %v", tpl.ID, err)
	}
	var b bytes.Buffer
	if err := tm.Execute(&b, d); err != nil {
		t.Fatalf("%s: %v", tpl.ID, err)
	}
	return b.String()
}

// hostname is the API's: a URL's host name without its port.
func hostname(v string) string {
	if u, err := url.Parse(v); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return v
}

// mavenSettings is what a test reads of a rendered settings.xml.
type mavenSettings struct {
	Servers []struct {
		ID       string `xml:"id"`
		Password string `xml:"password"`
	} `xml:"servers>server"`
	Mirrors []struct {
		ID       string `xml:"id"`
		MirrorOf string `xml:"mirrorOf"`
		URL      string `xml:"url"`
	} `xml:"mirrors>mirror"`
	Repositories []struct {
		ID        string `xml:"id"`
		URL       string `xml:"url"`
		Snapshots bool   `xml:"snapshots>enabled"`
	} `xml:"profiles>profile>repositories>repository"`
	Active []string `xml:"activeProfiles>activeProfile"`
}

// TestR_MVN_020_TheSnippetsOfEveryClass renders the snippets a repository of each class shows against R-MVN-020 (Q-MVN-45): settings.xml
// is XML Maven reads, with one server `quader` whose password is the token's reference as Maven 4 expands it, `${env.QUADER_TOKEN}`
// (Q-MVN-49); a remote and a virtual mirror every repository to
// the URL, a local adds itself in an active profile beside Maven Central, each with snapshots on; distributionManagement and Gradle's
// publication only where a deploy lands; an anonymous reader's snippets name no credential. Strings, milliseconds.
func TestR_MVN_020_TheSnippetsOfEveryClass(t *testing.T) {
	const url = "https://quader.example.com/api/maven/acme/maven-all/"
	signedIn := formats.SetupData{RegistryURL: url, Repository: "acme/maven-all", Project: "acme", Key: "maven-all", RequiresAuth: true}
	anonymous := signedIn
	anonymous.RequiresAuth, anonymous.Anonymous = false, true
	for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
		for _, d := range []formats.SetupData{signedIn, anonymous} {
			got := map[string]string{}
			for _, tpl := range formats.SetupTemplatesOf(New(), class) {
				got[tpl.ID] = renderSetup(t, tpl, d)
			}
			settingsID := "maven.settings-mirror.configure"
			if class == formats.Local {
				settingsID = "maven.settings.configure"
			}
			var s mavenSettings
			if err := xml.Unmarshal([]byte(got[settingsID]), &s); err != nil {
				t.Fatalf("%s, anonymous %v: settings.xml is no XML: %v\n%s", class, d.Anonymous, err, got[settingsID])
			}
			if d.Anonymous != (len(s.Servers) == 0) || (!d.Anonymous && (s.Servers[0].ID != "quader" || s.Servers[0].Password != formats.SetupTokenRefProp)) {
				t.Errorf("%s, anonymous %v: servers %+v, want one server quader with the token's reference unless anonymous", class, d.Anonymous, s.Servers)
			}
			wantMirror := class != formats.Local
			if (len(s.Mirrors) == 1) != wantMirror || (wantMirror && (s.Mirrors[0].MirrorOf != "*" || s.Mirrors[0].URL != url || s.Mirrors[0].ID != "quader")) {
				t.Errorf("%s: mirrors %+v, want a mirror of * to the URL: %v", class, s.Mirrors, wantMirror)
			}
			if len(s.Repositories) != 1 || s.Repositories[0].ID != "quader" || s.Repositories[0].URL != url || !s.Repositories[0].Snapshots || !slices.Equal(s.Active, []string{"quader"}) {
				t.Errorf("%s: profile repositories %+v active %v, want quader at the URL with snapshots, active", class, s.Repositories, s.Active)
			}
			_, deploys := got["maven.pom.publish"]
			_, publishes := got["gradle.publishing.publish"]
			if deploys != (class != formats.Remote) || publishes != deploys {
				t.Errorf("%s: distributionManagement %v, Gradle's publication %v, want both exactly where a deploy lands", class, deploys, publishes)
			}
			if deploys && !strings.Contains(got["maven.pom.publish"], "<snapshotRepository>\n    <id>quader</id>\n    <url>"+url+"</url>") {
				t.Errorf("%s: distributionManagement\n%s\nwants the snapshots at the same URL and server", class, got["maven.pom.publish"])
			}
			for id, text := range got {
				if d.Anonymous && (strings.Contains(text, formats.SetupTokenRef) || strings.Contains(text, formats.SetupTokenRefProp) || strings.Contains(text, "PasswordCredentials")) {
					t.Errorf("%s: %s names a credential for an anonymous reader:\n%s", class, id, text)
				}
			}
			if !d.Anonymous && !strings.Contains(got["gradle.repositories.configure"], "    maven {\n        name = 'quader'\n        url = '"+url+"'\n        credentials(PasswordCredentials)\n    }\n") {
				t.Errorf("%s: Gradle's repository block\n%s", class, got["gradle.repositories.configure"])
			}
		}
	}
}

// TestR_MVN_030_TheSbtSnippetsOfEveryClass renders sbt's snippets for each class against R-MVN-030 (Q-MVN-59, Q-MVN-60): the credentials
// file in every class, realm `Quader` and the host without its port, none for an anonymous reader; the repositories file with the
// override for a remote and a virtual, the resolver in build.sbt for a local; the dependency by the package's head and leaf; publishTo
// where a deploy lands. Strings, milliseconds.
func TestR_MVN_030_TheSbtSnippetsOfEveryClass(t *testing.T) {
	const url = "https://quader.example.com:8443/api/maven/acme/maven-all/"
	signedIn := formats.SetupData{RegistryURL: url, Repository: "acme/maven-all", Project: "acme", Key: "maven-all", RequiresAuth: true, AsksCredential: true}
	anonymous := signedIn
	anonymous.RequiresAuth, anonymous.Anonymous = false, true
	want := map[formats.Class][]string{
		formats.Local:   {"sbt.credentials.configure", "sbt.resolvers.configure", "sbt.install", "sbt.publish"},
		formats.Remote:  {"sbt.credentials.configure", "sbt.repositories.configure", "sbt.install"},
		formats.Virtual: {"sbt.credentials.configure", "sbt.repositories.configure", "sbt.install", "sbt.publish"},
	}
	for class, ids := range want {
		for _, d := range []formats.SetupData{signedIn, anonymous} {
			got := map[string]string{}
			var order []string
			for _, tpl := range formats.SetupTemplatesOf(New(), class) {
				if tpl.Client != ClientSbt {
					continue
				}
				if text := renderSetup(t, tpl, d); strings.TrimSpace(text) != "" {
					got[tpl.ID] = text
					order = append(order, tpl.ID)
				}
			}
			wantIDs := ids
			if d.Anonymous {
				wantIDs = ids[1:] // an anonymous reader's snippets write no credential
			}
			if !slices.Equal(order, wantIDs) {
				t.Errorf("%s, anonymous %v: snippets %v, want %v", class, d.Anonymous, order, wantIDs)
			}
			if c := got["sbt.credentials.configure"]; !d.Anonymous && (!strings.Contains(c, "realm=Quader\nhost=quader.example.com\nuser=quader\npassword="+formats.SetupTokenRef+"\n") ||
				!strings.Contains(c, "chmod 600 ~/.sbt/quader.credentials") || !strings.Contains(c, "~/.sbt/1.0/global.sbt ~/.config/sbt/2/global.sbt")) {
				t.Errorf("%s: the credentials file\n%s\nwants realm Quader, the host without its port, the token's reference, mode 600 and both global.sbt", class, c)
			}
			if r, ok := got["sbt.repositories.configure"]; ok && (!strings.Contains(r, "[repositories]\n  local\n  quader: "+url+"\n") || !strings.Contains(r, "-Dsbt.override.build.repos=true >>~/.config/sbt/sbtopts")) {
				t.Errorf("%s: the repositories file\n%s", class, r)
			}
			if r, ok := got["sbt.resolvers.configure"]; ok && r != `resolvers += "quader" at "`+url+"\"\n" {
				t.Errorf("%s: the resolver %q", class, r)
			}
			if i := got["sbt.install"]; i != `libraryDependencies += "<package-head>" % "<package-leaf>" % "<version>"`+"\n" {
				t.Errorf("%s: the dependency %q", class, i)
			}
			if p, ok := got["sbt.publish"]; ok && p != `publishTo := Some("quader" at "`+url+"\")\n" {
				t.Errorf("%s: publishTo %q", class, p)
			}
		}
	}
}

// TestR_MVN_030_TheSbtShellSnippetsWriteTheirFilesOnce runs sbt's two shell snippets twice in a POSIX shell against an empty home: the
// credentials file holds the token and is its owner's alone, each global.sbt and the options file hold their line once, and the
// repositories file names the repository after `local` (R-MVN-030, Q-MVN-59, Q-MVN-60). Files of bytes, milliseconds.
func TestR_MVN_030_TheSbtShellSnippetsWriteTheirFilesOnce(t *testing.T) {
	const url = "https://quader.example.com/api/maven/acme/maven-all/"
	d := formats.SetupData{RegistryURL: url, Repository: "acme/maven-all", Project: "acme", Key: "maven-all", RequiresAuth: true, AsksCredential: true}
	var script strings.Builder
	for _, tpl := range formats.SetupTemplatesOf(New(), formats.Virtual) {
		if tpl.Client == ClientSbt && tpl.Lang == "shell" {
			script.WriteString(renderSetup(t, tpl, d))
		}
	}
	home := t.TempDir()
	for range 2 {
		cmd := exec.Command("sh", "-c", script.String())
		cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "QUADER_TOKEN=" + "qdr_pat_" + "example"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("the snippets fail: %v\n%s\n%s", err, out, script.String())
		}
	}
	files := map[string]string{
		".sbt/quader.credentials":  "realm=Quader\nhost=quader.example.com\nuser=quader\npassword=qdr_pat_example\n",
		".sbt/1.0/global.sbt":      `credentials += Credentials(Path.userHome / ".sbt" / "quader.credentials")` + "\n",
		".config/sbt/2/global.sbt": `credentials += Credentials(Path.userHome / ".sbt" / "quader.credentials")` + "\n",
		".sbt/repositories":        "[repositories]\n  local\n  quader: " + url + "\n",
		".config/sbt/sbtopts":      "-Dsbt.override.build.repos=true\n",
	}
	for name, want := range files {
		b, err := os.ReadFile(filepath.Join(home, name))
		if err != nil || string(b) != want {
			t.Errorf("~/%s holds %q (%v), want %q", name, b, err, want)
		}
	}
	if fi, err := os.Stat(filepath.Join(home, ".sbt/quader.credentials")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("~/.sbt/quader.credentials: %v, %v, want mode 600", fi, err)
	}
}
