package maven

import (
	"bytes"
	"encoding/xml"
	"html"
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
		"shell": id, "powershell": id, "cmd": id, "xml": html.EscapeString, "schemeless": id, "registryhost": id, "hostname": id, "trimslash": id,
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
