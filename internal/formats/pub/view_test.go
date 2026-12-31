package pub

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
)

// netSpec is a version of a pubspec with the facts the screens show: links, topics, a Flutter constraint, a dependency of each of the
// four kinds and two forms of the hosted one, a dev dependency, and a README, a CHANGELOG and a LICENSE in its archive.
var netSpec = pubtest.Spec{
	Name: "acme_net", Version: "1.4.0",
	Pubspec: []string{
		"  flutter: '>=3.24.0'",
		"homepage: https://acme.example/net",
		"repository: https://git.example/acme/net",
		"issue_tracker: https://git.example/acme/net/issues",
		"topics: [network, http]",
		"dependencies:",
		"  http: ^1.2.0",
		"  meta:",
		"  collection: {version: '>=1.18.0 <2.0.0'}",
		"  acme_private:",
		"    hosted: https://pub.acme.example",
		"    version: ^2.0.0",
		"  acme_git:",
		"    git: {url: https://git.example/acme/git.git, ref: v1, path: pkg}",
		"  acme_path: {path: ../acme_path}",
		"  flutter: {sdk: flutter}",
		"dev_dependencies:",
		"  test: ^1.25.0",
	},
	Readme: "# acme_net\n\nNetworking for the tests.\n",
	Extra:  map[string]string{"CHANGELOG.md": "## 1.4.0\n\n- First.\n", "LICENSE": "MIT License\n"},
}

// describeNet publishes netSpec, edits its rows, and describes it with the fields.
func describeNet(t *testing.T, edit func(tw *twin), want formats.ViewFields) formats.ViewData {
	t.Helper()
	h := formattest.NewHost(New(), hostOptions())
	if err := published(netSpec)(h); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(h.FormatData(ID).(*twin))
	}
	_, row, ok := h.VersionRows(netSpec.Name, netSpec.Version)
	if !ok {
		t.Fatal("no version row")
	}
	vv := formats.ViewVersion{ID: row.ID, Repo: h.Ref(), Package: netSpec.Name, Version: netSpec.Version}
	got, err := New().View().Describe(context.Background(), h, []formats.ViewVersion{vv}, want, nil)
	if err != nil {
		t.Fatal(err)
	}
	return got[row.ID]
}

// TestR_PUB_021_AVersionIsDescribedByItsPubspecAndTheTextsOfItsArchive is the view data of R-PUB-021 that R-PUB-026's pages show: the
// summary is the description and the topics with the retraction and the discontinuation the rows hold (R-PUB-012); the details add the
// package's links and constraints, every dependency with its source in the pubspec's order and the dev dependencies apart, the SHA-256 as
// a detail and the content key; the facts add the CHANGELOG and the license; the README is read only with ViewReadme. One archive of about
// a kilobyte per case, milliseconds.
func TestR_PUB_021_AVersionIsDescribedByItsPubspecAndTheTextsOfItsArchive(t *testing.T) {
	sum := describeNet(t, nil, formats.ViewSummary)
	if sum.Description != "The package acme_net of the tests." || !slices.Equal(sum.Keywords, []string{"network", "http"}) ||
		sum.Metadata != nil || sum.Yanked != nil || sum.Deprecation != nil || sum.HasReadme {
		t.Fatalf("summary = %+v", sum)
	}

	marked := describeNet(t, func(tw *twin) {
		tw.mu.Lock()
		defer tw.mu.Unlock()
		tw.versions[0].Retracted, tw.versions[0].RetractReason = true, "Breaks TLS."
		tw.packages[0].Discontinued, tw.packages[0].ReplacedBy = true, "acme_net2"
	}, formats.ViewSummary)
	if marked.Yanked == nil || marked.Yanked.Reason != "Breaks TLS." || marked.Deprecation == nil || !marked.Deprecation.Package ||
		marked.Deprecation.Alternate == nil || marked.Deprecation.Alternate.Package != "acme_net2" {
		t.Errorf("a retracted version of a discontinued package: yank %+v, deprecation %+v", marked.Yanked, marked.Deprecation)
	}

	d := describeNet(t, nil, formats.ViewSummary|formats.ViewDetails|formats.ViewFacts)
	sha := pubtest.SHA256(pubtest.Archive(netSpec))
	if !d.HasReadme || d.Readme != "" || d.ContentKey != "sha256 "+sha {
		t.Fatalf("details: README %v %q, content key %q", d.HasReadme, d.Readme, d.ContentKey)
	}
	got, err := json.Marshal(d.Metadata)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"changelog":{"file":"CHANGELOG.md","text":"## 1.4.0\n\n- First.\n","size":19},` +
		`"dependencies":[` +
		`{"name":"http","kind":"dependencies","source":"hosted","constraint":"^1.2.0"},` +
		`{"name":"meta","kind":"dependencies","source":"hosted"},` +
		`{"name":"collection","kind":"dependencies","source":"hosted","constraint":"\u003e=1.18.0 \u003c2.0.0"},` +
		`{"name":"acme_private","kind":"dependencies","source":"hosted","constraint":"^2.0.0","hosted":"https://pub.acme.example"},` +
		`{"name":"acme_git","kind":"dependencies","source":"git","url":"https://git.example/acme/git.git","ref":"v1","path":"pkg"},` +
		`{"name":"acme_path","kind":"dependencies","source":"path","path":"../acme_path"},` +
		`{"name":"flutter","kind":"dependencies","source":"sdk","sdk":"flutter"},` +
		`{"name":"test","kind":"dev_dependencies","source":"hosted","constraint":"^1.25.0"}],` +
		`"kind":"pub-package",` +
		`"license":{"file":"LICENSE","text":"MIT License\n","size":12},` +
		`"package":{"name":"acme_net","version":"1.4.0","homepage":"https://acme.example/net","repository":"https://git.example/acme/net",` +
		`"issueTracker":"https://git.example/acme/net/issues","sdk":"^3.5.0","flutter":"\u003e=3.24.0"},` +
		`"sha256":"` + sha + `"}`
	if string(got) != want {
		t.Errorf("metadata =\n%s\nwant\n%s", got, want)
	}

	list := describeNet(t, nil, formats.ViewSummary|formats.ViewDetails)
	if _, ok := list.Metadata[memberChangelog]; ok || !list.HasReadme {
		t.Errorf("a list's details read the texts: %+v", list.Metadata)
	}
	rd := describeNet(t, nil, formats.ViewDetails|formats.ViewReadme)
	if rd.Readme != netSpec.Readme || rd.ReadmeFile != "README.md" || rd.ReadmeText {
		t.Errorf("README %q from %q (text %v)", rd.Readme, rd.ReadmeFile, rd.ReadmeText)
	}
}

// TestR_PUB_021_TheSearchFindsADescriptionAndATopicNotTheReadme: the attributes a publish writes for the search hold the description and
// the topics, without a NUL character, which the database's JSON may not hold; the README is wiki content and never part of them.
func TestR_PUB_021_TheSearchFindsADescriptionAndATopicNotTheReadme(t *testing.T) {
	got := string(versionAttributes([]byte(`{"name":"a","description":"Fast\u0000 HTTP","topics":["http","","net\u0000"],"version":"1.0.0"}`), nil))
	if want := `{"description":"Fast HTTP","topics":["http","net"]}`; got != want {
		t.Errorf("attributes %s, want %s", got, want)
	}
	if b := versionAttributes([]byte(`{"name":"a","version":"1.0.0"}`), nil); b != nil {
		t.Errorf("a pubspec without either has attributes %s", b)
	}
	if strings.Contains(string(versionAttributes([]byte(pubtest.JSON(netSpec)), nil)), "Networking") {
		t.Error("the attributes hold the README")
	}
}
