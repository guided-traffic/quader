package pubspec

import (
	"slices"
	"testing"
)

// TestR_PUB_021_TheFactsReadTheFourKindsOfDependency is the extractor of R-PUB-021's unit criterion: a pubspec's dependencies are read in
// their order with their source (hosted in its three forms and on another repository in its two, git in its two forms, path and sdk, a
// form pub does not read as other),
// dev_dependencies apart, the links, the topics and the environment; a member of another type reads as none, a text that is no object as
// no facts. Strings only, microseconds.
func TestR_PUB_021_TheFactsReadTheFourKindsOfDependency(t *testing.T) {
	raw := `{"name":"acme_net","description":" Networking. ","version":"1.4.0","homepage":"https://acme.example/net","repository":7,` +
		`"topics":["network",3,"","http"],"environment":{"sdk":"^3.5.0","flutter":">=3.24.0"},` +
		`"dependencies":{"http":"^1.2.0","meta":null,"collection":{"version":">=1.18.0 <2.0.0"},` +
		`"private":{"hosted":"https://pub.acme.example","version":"^2.0.0"},"older":{"hosted":{"name":"older","url":"https://old.example"}},` +
		`"plain_git":{"git":"https://git.example/a.git"},"full_git":{"git":{"url":"https://git.example/b.git","ref":"v1","path":"pkg"}},` +
		`"local":{"path":"../local"},"flutter":{"sdk":"flutter"},"odd":[1]},` +
		`"dev_dependencies":{"test":"^1.25.0"}}`
	f := ReadFacts([]byte(raw))
	if f.Description != "Networking." || f.Homepage != "https://acme.example/net" || f.Repository != "" ||
		!slices.Equal(f.Topics, []string{"network", "http"}) || f.SDK != "^3.5.0" || f.Flutter != ">=3.24.0" {
		t.Errorf("facts %+v", f)
	}
	want := []Dependency{
		{Name: "http", Source: SourceHosted, Constraint: "^1.2.0"},
		{Name: "meta", Source: SourceHosted},
		{Name: "collection", Source: SourceHosted, Constraint: ">=1.18.0 <2.0.0"},
		{Name: "private", Source: SourceHosted, Constraint: "^2.0.0", Hosted: "https://pub.acme.example"},
		{Name: "older", Source: SourceHosted, Hosted: "https://old.example"},
		{Name: "plain_git", Source: SourceGit, URL: "https://git.example/a.git"},
		{Name: "full_git", Source: SourceGit, URL: "https://git.example/b.git", Ref: "v1", Path: "pkg"},
		{Name: "local", Source: SourcePath, Path: "../local"},
		{Name: "flutter", Source: SourceSDK, SDK: "flutter"},
		{Name: "odd", Source: SourceOther},
	}
	if !slices.Equal(f.Dependencies, want) {
		t.Errorf("dependencies\n%+v\nwant\n%+v", f.Dependencies, want)
	}
	if !slices.Equal(f.DevDependencies, []Dependency{{Name: "test", Source: SourceHosted, Constraint: "^1.25.0"}}) {
		t.Errorf("dev_dependencies %+v", f.DevDependencies)
	}
	var defaults []string
	for _, d := range f.Dependencies {
		if d.Default() {
			defaults = append(defaults, d.Name)
		}
	}
	if !slices.Equal(defaults, []string{"http", "meta", "collection"}) {
		t.Errorf("the dependencies on the repository are %v", defaults)
	}
	for _, bad := range []string{"", "[]", `"x"`, "{", `{"dependencies":`} {
		if f := ReadFacts([]byte(bad)); f.Description != "" || f.Dependencies != nil {
			t.Errorf("%q reads as %+v", bad, f)
		}
	}
}
