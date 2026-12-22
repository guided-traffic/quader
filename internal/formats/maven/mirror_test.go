package maven

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// planUpstream is an upstream of a plan over maps: a document or an artifact it does not hold is not there, Get is never asked. It keeps
// the version bounds and the maven member a pass is handed.
type planUpstream struct {
	docs, files map[string][]byte
	member      json.RawMessage
	maxVersions int
	pre         bool
	read        []string
}

var _ discover.Bounded = (*planUpstream)(nil)

func (u *planUpstream) Base() *url.URL            { b, _ := url.Parse(kitUpstream); return b }
func (u *planUpstream) Settings() json.RawMessage { return u.member }
func (u *planUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return nil, errors.New("a plan of Maven asks no address")
}

func (u *planUpstream) Document(_ context.Context, p, _ string) ([]byte, bool, error) {
	b, ok := u.docs[p]
	return b, ok, nil
}

func (u *planUpstream) Artifact(_ context.Context, p string, _ int64) ([]byte, bool, error) {
	u.read = append(u.read, p)
	b, ok := u.files[p]
	return b, ok, nil
}

func (u *planUpstream) VersionBounds() discover.Bounds {
	return discover.Bounds{MaxVersions: u.maxVersions, IncludePrereleases: u.pre, Prerelease: discover.PrereleaseRule{Number: viewAdapter{}.Prerelease}}
}

// pomWith is a POM of the kit's artifact whose project element holds the extra lines (a packaging, a property) and the comment.
func pomWith(v, comment string, extra ...string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  ` + comment + `
  <modelVersion>4.0.0</modelVersion>
  <groupId>org.acme</groupId>
  <artifactId>kit</artifactId>
  <version>` + v + `</version>
  ` + strings.Join(extra, "\n  ") + `
</project>
`)
}

// paths are the items' paths.
func paths(items []discover.Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Path
	}
	return out
}

// TestR_MVN_015_AVersionsDownloadIsItsPOMAndTheFilesThePOMNames: a download ahead stores a version's POM, the main file of its packaging
// (none for pom, the war of a war, a jar where the packaging is left out or a property), the .module where the POM carries Gradle's
// marker, of a snapshot the newest build's; a POM that is not stored yet (the decision's cache-only upstream) or does not read plans
// itself alone (R-MVN-015, Q-MVN-34). Microseconds; POMs of a few hundred bytes.
func TestR_MVN_015_AVersionsDownloadIsItsPOMAndTheFilesThePOMNames(t *testing.T) {
	const marker = "<!-- do_not_remove: published-with-gradle-metadata -->"
	build := "org/acme/kit/2.0-SNAPSHOT/kit-2.0-20261213.101500-4"
	cases := []struct {
		name, v, pom string
		body         []byte
		want         []string
	}{
		{"a jar", "1.0", kitFile("1.0", "pom"), pomWith("1.0", ""), []string{kitFile("1.0", "pom"), kitFile("1.0", "jar")}},
		{"a pom", "1.0", kitFile("1.0", "pom"), pomWith("1.0", "", "<packaging>pom</packaging>"), []string{kitFile("1.0", "pom")}},
		{"a war", "1.0", kitFile("1.0", "pom"), pomWith("1.0", "", "<packaging>war</packaging>"), []string{kitFile("1.0", "pom"), kitFile("1.0", "war")}},
		{
			"a plugin by its property", "1.0", kitFile("1.0", "pom"), pomWith("1.0", "", "<packaging>${p}</packaging>", "<properties><p>maven-plugin</p></properties>"),
			[]string{kitFile("1.0", "pom"), kitFile("1.0", "jar")},
		},
		{
			"an aar Gradle published", "1.0", kitFile("1.0", "pom"), pomWith("1.0", marker, "<packaging>aar</packaging>"),
			[]string{kitFile("1.0", "pom"), kitFile("1.0", "aar"), kitFile("1.0", "module")},
		},
		{"a snapshot's build", "2.0-SNAPSHOT", build + ".pom", pomWith("2.0-SNAPSHOT", ""), []string{build + ".pom", build + ".jar"}},
		{"a packaging that is no extension", "1.0", kitFile("1.0", "pom"), pomWith("1.0", "", "<packaging>a/b</packaging>"), []string{kitFile("1.0", "pom")}},
		{"a POM that does not read", "1.0", kitFile("1.0", "pom"), []byte("<html>not a POM</html>"), []string{kitFile("1.0", "pom")}},
		{"a POM not stored yet", "1.0", kitFile("1.0", "pom"), nil, []string{kitFile("1.0", "pom")}},
	}
	for _, c := range cases {
		u := &planUpstream{files: map[string][]byte{}}
		if c.body != nil {
			u.files[c.pom] = c.body
		}
		items, err := New().Remote().ProbeContent(context.Background(), u, formats.Probe{Name: kitPackage, Version: c.v, Files: []formats.Path{{Path: c.pom}}})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := paths(items); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
		for _, it := range items {
			if it.Version != c.v {
				t.Errorf("%s: %s is planned as a file of %q", c.name, it.Path, it.Version)
			}
		}
	}
}

// TestR_MVN_015_AMirrorPassReadsTheVersionsTheEngineKeeps: a pass discovers by names alone, the include's groupId:artifactId the scope
// admits, sorted and paged; its plan of an artifact reads the POM of the newest versions the bounds keep and of the kind the repository
// takes, and nothing of the others (R-MVN-015, R-REPO-051, R-REPO-052). Microseconds.
func TestR_MVN_015_AMirrorPassReadsTheVersionsTheEngineKeeps(t *testing.T) {
	ctx := context.Background()
	ra := New().Remote().(remoteAdapter)
	if ms, err := ra.MirrorMethods(ctx, nil); err != nil || !slices.Equal(ms, []discover.Method{discover.MethodNames}) {
		t.Fatalf("methods %v %v, want names alone", ms, err)
	}
	scope := discover.Scope{
		Include: []string{"org.acme:kit", "org.acme:*", "com.example:b", "no-artifact", "org.acme:refused", "com.example:b"},
		Admits:  func(n string) bool { return n != "org.acme:refused" },
	}
	var got []string
	var cursor discover.Cursor
	for range 3 {
		page, err := ra.MirrorNames(ctx, nil, discover.PageRequest{Method: discover.MethodNames, Scope: scope, Limit: 1, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, page.Names...)
		if page.Done {
			break
		}
		cursor = page.Cursor
	}
	if want := []string{"com.example:b", "org.acme:kit"}; !slices.Equal(got, want) {
		t.Errorf("names %v, want %v", got, want)
	}
	if _, err := ra.MirrorNames(ctx, nil, discover.PageRequest{Method: discover.MethodListing, Scope: scope}); !errors.Is(err, discover.ErrMethodUnavailable) {
		t.Errorf("a listing: %v, want unavailable", err)
	}

	versions := []string{"1.0", "1.1", "2.0-beta-1", "2.0-SNAPSHOT"}
	u := &planUpstream{
		docs: map[string][]byte{kitDocument: kitDocumentOf(versions...)}, files: map[string][]byte{},
		member: json.RawMessage(`{"versionPolicy":"releases"}`), maxVersions: 1,
	}
	for _, v := range versions[:3] {
		u.files[kitFile(v, "pom")] = pomWith(v, "")
	}
	plan, err := ra.MirrorPlan(ctx, u, kitPackage)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{kitFile("1.1", "pom"), kitFile("1.1", "jar")}; !slices.Equal(paths(plan.Items), want) || !slices.Equal(u.read, want[:1]) {
		t.Errorf("one release kept: plan %v reading %v, want %v reading its POM alone", paths(plan.Items), u.read, want)
	}
	u.maxVersions, u.pre, u.read = 0, true, nil
	if plan, err = ra.MirrorPlan(ctx, u, kitPackage); err != nil {
		t.Fatal(err)
	}
	if want := []string{kitFile("2.0-beta-1", "pom"), kitFile("1.1", "pom"), kitFile("1.0", "pom")}; !slices.Equal(u.read, want) || len(plan.Items) != 6 {
		t.Errorf("every release: plan %v reading %v, want the three releases newest first, never the snapshot", paths(plan.Items), u.read)
	}
	if plan, err = ra.MirrorPlan(ctx, u, "org.acme:absent"); err != nil || len(plan.Items) != 0 {
		t.Errorf("an artifact the upstream does not have: %v %v, want an empty plan", plan, err)
	}
}
