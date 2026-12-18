package v1

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven"
	"github.com/guided-traffic/quader/internal/formats/nuget"
	"github.com/guided-traffic/quader/internal/formats/oci"
)

// TestR_API_030_TheSnippetsNameTheReadersParts: every snippet names the parts that are the reader's (ADR-208), by the
// credential mode and the template's examples, and the OCI pull without a package names the image its push names (Q-UI-802).
func TestR_API_030_TheSnippetsNameTheReadersParts(t *testing.T) {
	data := formats.SetupData{
		RegistryURL: "https://quader.example.com/v2/web/images/", ImagePrefix: "quader.example.com/web/images", Repository: "web/images",
		Project: "web", Key: "images", RequiresAuth: true,
	}
	tpls := (&oci.Format{}).SetupTemplates()
	render := func(creds, pkg string) map[string]snippet {
		t.Helper()
		ss, err := renderSnippets(setupInput{Templates: tpls, Client: oci.ClientDocker, Credentials: creds, TokenEnvVar: "QUADER_TOKEN", Data: data, Package: pkg, MayPublish: true})
		if err != nil {
			t.Fatal(err)
		}
		return byID(ss)
	}
	image := snippetMark{Text: "myapp:1.0", Kind: markValue}
	for _, c := range []struct {
		creds string
		id    string
		want  []snippetMark
	}{
		{credEnv, "docker.configure.shell", []snippetMark{{Text: "${QUADER_TOKEN}", Kind: markToken}}},
		{credPlaceholder, "docker.configure.shell", []snippetMark{{Text: "{{token}}", Kind: markToken}}},
		{credNone, "docker.configure.shell", []snippetMark{}},
		{credEnv, "docker.install", []snippetMark{image}},
		{credEnv, "docker.publish", []snippetMark{image}},
		{credEnv, "docker.publish.buildx", []snippetMark{image}},
	} {
		sn := render(c.creds, "")[c.id]
		got := append([]snippetMark{}, sn.Marks...)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %s: marks %+v, want %+v (content %q)", c.creds, c.id, got, c.want, sn.Content)
		}
	}
	if got := render(credEnv, "")["docker.install"].Content; got != "docker pull quader.example.com/web/images/myapp:1.0\n" {
		t.Errorf("pull without a package: %q", got)
	}
	// A package asked for (the install panel) replaces the example, and nothing of it is the reader's any more.
	pull := render(credNone, "team/app")["docker.install"]
	if pull.Content != "docker pull quader.example.com/web/images/team/app\n" || len(pull.Marks) != 0 {
		t.Errorf("pull of team/app: %q, marks %+v", pull.Content, pull.Marks)
	}
}

// TestR_API_030_AMarkIsNamedOnceInTheOrderItStands: the placeholders of the core are marked where they stand, once each, in
// the order of their first place.
func TestR_API_030_AMarkIsNamedOnceInTheOrderItStands(t *testing.T) {
	tpl := formats.SetupTemplate{
		ID: "x.publish", Client: "x", Section: "publish", Lang: "shell",
		Template: "x push ./a.tgz --to <project>/<repository> --token " + formats.SetupTokenRef + " ./a.tgz\n", Examples: []string{"./a.tgz"},
	}
	ss, err := renderSnippets(setupInput{Templates: []formats.SetupTemplate{tpl}, Client: "x", Credentials: credEnv, TokenEnvVar: "T", MayPublish: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []snippetMark{{"./a.tgz", markValue}, {"<project>", markValue}, {"<repository>", markValue}, {"${T}", markToken}}
	if !reflect.DeepEqual(ss[0].Marks, want) {
		t.Errorf("marks %+v, want %+v", ss[0].Marks, want)
	}
}

// TestR_MVN_020_AnElementOfSettingsXMLIsNoReadersPart: Maven's `<repository>` element is part of the file, not the guide's
// placeholder of the repository; in the guide of a class the address stands with its placeholders as they read, `<project>` and
// `<repository>`, marked as one part (Q-UI-2182).
func TestR_MVN_020_AnElementOfSettingsXMLIsNoReadersPart(t *testing.T) {
	tpls := (&maven.Format{}).SetupTemplates()
	render := func(url string) snippet {
		t.Helper()
		data := formats.SetupData{RegistryURL: url, Project: "web", Key: "maven-local", RequiresAuth: true}
		ss, err := renderSnippets(setupInput{Templates: tpls, Client: maven.ClientMaven, Credentials: credEnv, TokenEnvVar: "QUADER_TOKEN", Data: data, MayPublish: true})
		if err != nil {
			t.Fatal(err)
		}
		return byID(ss)["maven.configure.settings"]
	}
	// The token as Maven 4 expands it, the property env.QUADER_TOKEN (Q-MVN-49).
	token := snippetMark{Text: "${env.QUADER_TOKEN}", Kind: markToken}
	if got := render("https://quader.example.com/api/maven/web/maven-local/").Marks; !reflect.DeepEqual(got, []snippetMark{token}) {
		t.Errorf("a repository's settings.xml: marks %+v, want the token alone", got)
	}
	guide := render("https://quader.example.com/api/maven/<project>/<repository>/")
	want := []snippetMark{token, {Text: "<project>/<repository>", Kind: markValue}}
	if !reflect.DeepEqual(guide.Marks, want) {
		t.Errorf("the guide of a class: marks %+v, want %+v", guide.Marks, want)
	}
	if !strings.Contains(guide.Content, "<url>https://quader.example.com/api/maven/<project>/<repository>/</url>") || strings.Contains(guide.Content, "&lt;") {
		t.Errorf("the guide of a class: the address does not read <project>/<repository>:\n%s", guide.Content)
	}
}

// TestR_MVN_030_TheSbtSnippetsInEveryCredentialMode: sbt's credentials file takes the token by the mode (the configured variable, the
// browser's placeholder) and is left out without a credential; a version page's line, asked with the mode none of a repository that asks
// for a credential, is the dependency by its group and artifact, which reads the credential the configure snippet wrote (ADR-749).
func TestR_MVN_030_TheSbtSnippetsInEveryCredentialMode(t *testing.T) {
	data := formats.SetupData{RegistryURL: "https://quader.example.com:8443/api/maven/web/maven-local/", Project: "web", Key: "maven-local", RequiresAuth: true, AsksCredential: true}
	render := func(creds, pkg, version string) map[string]snippet {
		t.Helper()
		ss, err := renderSnippets(setupInput{
			Templates: (&maven.Format{}).SetupTemplates(), Client: maven.ClientSbt, Credentials: creds, TokenEnvVar: "CI_QUADER",
			Data: data, Package: pkg, Version: version, MayPublish: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		return byID(ss)
	}
	for creds, want := range map[string]string{credEnv: "password=${CI_QUADER}\n", credPlaceholder: "password={{token}}\n"} {
		if c := render(creds, "", "")["sbt.configure.credentials"].Content; !strings.Contains(c, "host=quader.example.com\n") || !strings.Contains(c, want) {
			t.Errorf("%s: the credentials file\n%s\nwants the host without its port and %q", creds, c, want)
		}
	}
	page := render(credNone, "org.acme:lib_2.13", "1.0")
	if _, ok := page["sbt.configure.credentials"]; ok {
		t.Errorf("the mode none renders the credentials file")
	}
	if got := page["sbt.install"]; got.Content != `libraryDependencies += "org.acme" % "lib_2.13" % "1.0"`+"\n" || len(got.Marks) != 0 {
		t.Errorf("the version page's line: %q, marks %+v", got.Content, got.Marks)
	}
}

// TestR_NUGET_026_AClassGuidesNuGetConfigNamesTheAddressAsItReads: NuGet's nuget.config of a class guide names the service index with
// `<project>` and `<repository>` as the page names them, not escaped, marked as one part (Q-UI-2182).
func TestR_NUGET_026_AClassGuidesNuGetConfigNamesTheAddressAsItReads(t *testing.T) {
	data := formats.SetupData{RegistryURL: "https://quader.example.com/api/nuget/<project>/<repository>/", RequiresAuth: true}
	ss, err := renderSnippets(setupInput{Templates: (&nuget.Format{}).SetupTemplates(), Client: nuget.ClientDotnet, Credentials: credEnv, TokenEnvVar: "QUADER_TOKEN", Data: data})
	if err != nil {
		t.Fatal(err)
	}
	cfg := byID(ss)["dotnet.configure.nugetconfig"]
	if !strings.Contains(cfg.Content, `value="https://quader.example.com/api/nuget/<project>/<repository>/v3/index.json"`) || strings.Contains(cfg.Content, "&lt;") {
		t.Errorf("nuget.config: the address does not read <project>/<repository>:\n%s", cfg.Content)
	}
	if !slices.Contains(cfg.Marks, snippetMark{Text: "<project>/<repository>", Kind: markValue}) {
		t.Errorf("nuget.config: marks %+v, want <project>/<repository>", cfg.Marks)
	}
	// Every other character of a value is escaped as before.
	if got := xmlText(`https://h/a?b&c="<project>/<repository>/<x>`); got != `https://h/a?b&amp;c=&#34;<project>/<repository>/&lt;x&gt;` {
		t.Errorf("xmlText: %s", got)
	}
}
