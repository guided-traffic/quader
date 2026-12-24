package v1

import (
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

func testData() formats.SetupData {
	return formats.SetupData{
		RegistryURL: "https://quader.example.com/api/npm/npm-all/", Repository: "npm-all", Endpoint: "default",
		RequiresAuth: true,
	}
}

func fakeTemplates() []formats.SetupTemplate {
	return []formats.SetupTemplate{
		{
			ID: "x.conf.configure", Client: "x", Section: "configure", Lang: "ini", File: "x.conf",
			Template: "{{if .Variant}}@{{.Variant}}:{{end}}registry={{.RegistryURL}}\n{{schemeless .RegistryURL}}:token=" + formats.SetupTokenRef + "\n{{if .RequiresAuth}}always=true\n{{end}}",
		},
		{ID: "x.install", Client: "x", Section: "install", Lang: "shell", Template: "x add " + formats.SetupPackageRef + "\n"},
		{ID: "x.xml.install", Client: "x", Section: "install", Lang: "xml", Template: `<Add Include="` + formats.SetupPackageRef + `" Repo="{{xml .Repository}}" />` + "\n"},
		{ID: "x.publish", Client: "x", Section: "publish", Lang: "shell", Template: "x publish --to {{shell .Repository}}\n"},
		{ID: "y.install", Client: "y", Section: "install", Lang: "shell", Template: "y add\n"},
	}
}

func byID(ss []snippet) map[string]snippet {
	out := map[string]snippet{}
	for _, s := range ss {
		out[s.ID] = s
	}
	return out
}

func TestR_API_030_CredentialModes(t *testing.T) {
	in := setupInput{Templates: fakeTemplates(), Client: "x", TokenEnvVar: "MY_TOKEN", Data: testData()}
	for _, tc := range []struct {
		mode string
		want string
	}{
		{credPlaceholder, "registry=https://quader.example.com/api/npm/npm-all/\n//quader.example.com/api/npm/npm-all/:token={{token}}\nalways=true\n"},
		{credEnv, "registry=https://quader.example.com/api/npm/npm-all/\n//quader.example.com/api/npm/npm-all/:token=${MY_TOKEN}\nalways=true\n"},
		// Without a credential there is nothing for an always-auth switch to send.
		{credNone, "registry=https://quader.example.com/api/npm/npm-all/\n"},
	} {
		in.Credentials = tc.mode
		ss, err := renderSnippets(in)
		if err != nil {
			t.Fatal(err)
		}
		if got := byID(ss)["x.configure.conf"].Content; got != tc.want {
			t.Errorf("%s:\n%q\nwant\n%q", tc.mode, got, tc.want)
		}
		for _, s := range ss {
			if strings.Contains(s.Content, formats.SetupTokenRef) {
				t.Errorf("%s: %s still holds the template's reference: %q", tc.mode, s.ID, s.Content)
			}
		}
	}
}

func TestR_API_030_SnippetIDsFollowTheContract(t *testing.T) {
	in := setupInput{Templates: fakeTemplates(), Client: "x", Credentials: credEnv, Data: testData(), Scope: "acme"}
	ss, err := renderSnippets(in)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, s := range ss {
		ids = append(ids, s.ID+"/"+s.Tab+"/"+s.Language)
	}
	want := "x.configure.conf/configure/ini x.configure.conf-scoped/configure/ini x.install/install/shell x.install.xml/install/xml"
	if got := strings.Join(ids, " "); got != want {
		t.Fatalf("%s\nwant\n%s", got, want)
	}
	if got := byID(ss)["x.configure.conf-scoped"].Content; !strings.HasPrefix(got, "@acme:registry=") {
		t.Errorf("scoped variant: %q", got)
	}
	if got := byID(ss)["x.configure.conf"].FileName; got != "x.conf" {
		t.Errorf("file name %q", got)
	}
	if got := byID(ss)["x.install"].FileName; got != "" {
		t.Errorf("a command has a file name: %q", got)
	}
}

func TestR_API_030_PublishSnippetsNeedTheDeployRight(t *testing.T) {
	in := setupInput{Templates: fakeTemplates(), Client: "x", Credentials: credNone, Data: testData()}
	ss, _ := renderSnippets(in)
	if _, ok := byID(ss)["x.publish"]; ok {
		t.Fatal("a publish snippet for a caller who may not deploy")
	}
	in.MayPublish = true
	ss, _ = renderSnippets(in)
	if got := byID(ss)["x.publish"]; got.Tab != "publish" || got.Content != "x publish --to npm-all\n" {
		t.Fatalf("%+v", got)
	}
}

func TestR_API_030_ClientsAreTheOnesTheTemplatesServe(t *testing.T) {
	if got := strings.Join(setupClients(fakeTemplates()), ","); got != "x,y" {
		t.Fatal(got)
	}
}

func TestR_API_030_ShellValuesAreQuoted(t *testing.T) {
	for in, want := range map[string]string{
		"left-pad":              "left-pad",
		"@team-a/ui@1.4.0":      "@team-a/ui@1.4.0",
		"a_b.c+d:e=f":           "a_b.c+d:e=f",
		"a(b)@1.0.0":            "'a(b)@1.0.0'",
		"it's":                  `'it'\''s'`,
		"a b":                   "'a b'",
		"$(id)":                 "'$(id)'",
		"`id`":                  "'`id`'",
		"a;b":                   "'a;b'",
		"a!b*c":                 "'a!b*c'",
		"~/x":                   "'~/x'",
		"\"q\"":                 `'"q"'`,
		"back\\slash":           `'back\slash'`,
		"":                      "''",
		"a\nb":                  "'a\nb'",
		"x@1.0.0-beta.1+build5": "x@1.0.0-beta.1+build5",
		// Q-NPM-50: a value that starts with "-" never stands bare in a command.
		"-g":                        "'-g'",
		"--registry=https://x.test": "'--registry=https://x.test'",
		"a-b":                       "a-b",
	} {
		if got := shellQuote(in); got != want {
			t.Errorf("shellQuote(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestR_API_030_PackageSubstitutionIsQuotedForTheLanguage(t *testing.T) {
	in := setupInput{Templates: fakeTemplates(), Client: "x", Credentials: credNone, Data: testData(), Package: `a<b>&"c'`, Version: "1.0.0"}
	ss, err := renderSnippets(in)
	if err != nil {
		t.Fatal(err)
	}
	m := byID(ss)
	if got := m["x.install"].Content; got != `x add 'a<b>&"c'\''@1.0.0'`+"\n" {
		t.Errorf("shell: %q", got)
	}
	if got := m["x.install.xml"].Content; got != `<Add Include="a&lt;b&gt;&amp;&#34;c&#39;@1.0.0" Repo="npm-all" />`+"\n" {
		t.Errorf("xml: %q", got)
	}
	in.Package, in.Version = "", "1.0.0"
	ss, _ = renderSnippets(in)
	if got := byID(ss)["x.install"].Content; got != "x add <package>\n" {
		t.Errorf("without a package: %q", got)
	}
}

// TestR_API_030_APackagesHeadAndLeafAreWrittenApart: an install template that names a package by its parts gets the part before the
// last "/" or ":" and the part after it, quoted for its language, or the parts of its example when the request names no package, and
// the example's parts are the reader's (architecture.md Q-ARCH-1380).
func TestR_API_030_APackagesHeadAndLeafAreWrittenApart(t *testing.T) {
	for pkg, want := range map[string][2]string{
		"org.acme:http-client":                {"org.acme", "http-client"},
		"hashicorp/aws":                       {"hashicorp", "aws"},
		"registry.terraform.io/hashicorp/aws": {"registry.terraform.io/hashicorp", "aws"},
		"localhost:8443/hashicorp/aws":        {"localhost:8443/hashicorp", "aws"},
		"left-pad":                            {"", "left-pad"},
	} {
		if head, leaf := packageParts(pkg); head != want[0] || leaf != want[1] {
			t.Errorf("packageParts(%q) = %q, %q, want %q, %q", pkg, head, leaf, want[0], want[1])
		}
	}
	parts := formats.SetupPackageHeadRef + " " + formats.SetupPackageLeafRef
	tpls := []formats.SetupTemplate{
		{
			ID: "x.sbt.install", Client: "x", Section: "install", Lang: "text", PackageExample: "org.acme:http-client",
			Template: `dep += "` + formats.SetupPackageHeadRef + `" % "` + formats.SetupPackageLeafRef + `" % "` + formats.SetupVersionRef + `"` + "\n",
		},
		{ID: "x.install", Client: "x", Section: "install", Lang: "shell", Template: "x add " + parts + "\n"},
		{ID: "x.xml.install", Client: "x", Section: "install", Lang: "xml", Template: `<Add Group="` + formats.SetupPackageHeadRef + `" Name="` + formats.SetupPackageLeafRef + `" />` + "\n"},
	}
	render := func(pkg, version string, tpls ...formats.SetupTemplate) map[string]snippet {
		t.Helper()
		ss, err := renderSnippets(setupInput{Templates: tpls, Client: "x", Credentials: credNone, Data: testData(), Package: pkg, Version: version})
		if err != nil {
			t.Fatal(err)
		}
		return byID(ss)
	}
	m := render("org.acme:http-client", "1.0", tpls...)
	if got := m["x.install.sbt"]; got.Content != `dep += "org.acme" % "http-client" % "1.0"`+"\n" || len(got.Marks) != 0 {
		t.Errorf("a named package: %q, marks %+v", got.Content, got.Marks)
	}
	m = render(`a b:c'd`, "", tpls[1:]...) // sbt's string refuses such a name (setup_values_test.go)
	if got := m["x.install"].Content; got != `x add 'a b' 'c'\''d'`+"\n" {
		t.Errorf("shell: %q", got)
	}
	if got := m["x.install.xml"].Content; got != `<Add Group="a b" Name="c&#39;d" />`+"\n" {
		t.Errorf("xml: %q", got)
	}
	if got := render("left-pad", "", tpls...)["x.install"].Content; got != "x add '' left-pad\n" {
		t.Errorf("a name without a separator: %q", got)
	}
	// Without a package the example stands by its parts, each the reader's; without an example the placeholders stand.
	sbt := render("", "", tpls...)["x.install.sbt"]
	want := []snippetMark{{"org.acme", markValue}, {"http-client", markValue}, {formats.SetupVersionRef, markValue}}
	if sbt.Content != `dep += "org.acme" % "http-client" % "<version>"`+"\n" || !reflect.DeepEqual(sbt.Marks, want) {
		t.Errorf("the example: %q, marks %+v, want %+v", sbt.Content, sbt.Marks, want)
	}
	plain := render("", "", tpls...)["x.install"]
	want = []snippetMark{{formats.SetupPackageHeadRef, markValue}, {formats.SetupPackageLeafRef, markValue}}
	if plain.Content != "x add "+parts+"\n" || !reflect.DeepEqual(plain.Marks, want) {
		t.Errorf("no example: %q, marks %+v, want %+v", plain.Content, plain.Marks, want)
	}
}

func TestR_API_030_XMLValuesOfTheRepositoryAreEscaped(t *testing.T) {
	d := testData()
	d.Repository = `r"><x/>`
	in := setupInput{Templates: fakeTemplates(), Client: "x", Credentials: credNone, Data: d, Package: "p"}
	ss, _ := renderSnippets(in)
	got := byID(ss)["x.install.xml"].Content
	if strings.Contains(got, `"><x/>`) || !strings.Contains(got, "&lt;x/&gt;") {
		t.Fatalf("%q", got)
	}
}

func TestR_API_030_ATemplateCannotReachForACredential(t *testing.T) {
	in := setupInput{Templates: []formats.SetupTemplate{
		{ID: "z.install", Client: "z", Section: "install", Lang: "shell", Template: "{{.Token}}"},
	}, Client: "z", Credentials: credEnv, Data: testData()}
	if _, err := renderSnippets(in); err == nil {
		t.Fatal("a template that names a field SetupData does not have rendered")
	}
}

func TestR_API_030_TokenShape(t *testing.T) {
	for _, s := range []string{"qdr_pat_abc", "x qdr_sat_y", "qdr_cit_"} {
		if !holdsTokenShape(s) {
			t.Errorf("%q is not recognized", s)
		}
	}
	for _, s := range []string{"{{token}}", "${QUADER_TOKEN}", "qdr_xyz_abc", "quader_pat_x", ""} {
		if holdsTokenShape(s) {
			t.Errorf("%q is taken for a token", s)
		}
	}
}

// TestR_API_030_AnEmptySnippetIsDropped: a template that renders nothing but white space for the reader and the target, or whose every
// line held the credential a reader without one does not get, yields no snippet: an empty window would be a step with nothing to do.
func TestR_API_030_AnEmptySnippetIsDropped(t *testing.T) {
	in := setupInput{
		Templates: []formats.SetupTemplate{
			{ID: "x.empty.configure", Client: "x", Section: "configure", Lang: "shell", Template: "{{if .Bastion}}\n{{else}}x login\n{{end}}"},
			{ID: "x.token.configure", Client: "x", Section: "configure", Lang: "shell", Template: "x token " + formats.SetupTokenRef + "\n"},
			{ID: "x.install", Client: "x", Section: "install", Lang: "shell", Template: "x add " + formats.SetupPackageRef + "\n"},
		},
		Client: "x", Credentials: credEnv, TokenEnvVar: "MY_TOKEN", Data: testData(),
	}
	ids := func() []string {
		ss, err := renderSnippets(in)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, s := range ss {
			out = append(out, s.ID)
		}
		return out
	}
	if got := ids(); strings.Join(got, ",") != "x.configure.empty,x.configure.token,x.install" {
		t.Errorf("at the main installation with a credential: %v", got)
	}
	in.Data.Bastion = true
	in.Credentials = credNone
	if got := ids(); strings.Join(got, ",") != "x.install" {
		t.Errorf("at a Bastion without a credential: %v", got)
	}
}
