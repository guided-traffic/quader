package evaluate

import (
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

type noRunner struct{ meta.Runner }

// TestR_VULN_009_AFormatOfSeveralEcosystemsMatchesEachRepositoryInTheOneOfItsUpstream (ADR-714, formats/rpm.md R-RPM-027): a format
// whose ecosystems each match the repositories of one upstream host gives a repository the ecosystem its upstream names, none to a
// repository no ecosystem names, and is covered while one of its ecosystems is imported; a format of one ecosystem keeps it for every
// repository.
func TestR_VULN_009_AFormatOfSeveralEcosystemsMatchesEachRepositoryInTheOneOfItsUpstream(t *testing.T) {
	host := func(h string) func(repository.Class, string) bool {
		return func(c repository.Class, u string) bool { return c == repository.Remote && hostOf(u) == h }
	}
	s, err := New(Options{
		Runner: noRunner{}, Repos: fakeRepos{}, Enabled: true, Imports: vuln.ImportsOf([]string{"AlmaLinux", "npm"}, false),
		Ecosystems: []Ecosystem{
			{Name: "Rocky Linux", Formats: []string{"rpm"}, Adapter: nil, Repositories: host("dl.rockylinux.org")},
			{Name: "AlmaLinux", Formats: []string{"rpm"}, Adapter: nil, Repositories: host("repo.almalinux.org")},
			{Name: "npm", Formats: []string{"npm"}, Adapter: nil},
		},
	})
	if err == nil || s != nil {
		t.Fatal("an ecosystem without an adapter was taken")
	}
	ad := noAdapter{}
	s, err = New(Options{
		Runner: noRunner{}, Repos: fakeRepos{}, Enabled: true, Imports: vuln.ImportsOf([]string{"AlmaLinux", "npm"}, false),
		Ecosystems: []Ecosystem{
			{Name: "Rocky Linux", Formats: []string{"rpm"}, Adapter: ad, Repositories: host("dl.rockylinux.org"), Keys: RPMKeys},
			{Name: "AlmaLinux", Formats: []string{"rpm"}, Adapter: ad, Repositories: host("repo.almalinux.org"), Keys: RPMKeys},
			{Name: "npm", Formats: []string{"npm"}, Adapter: ad},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		format string
		class  repository.Class
		url    string
		want   string
	}{
		{"rpm", repository.Remote, "https://dl.rockylinux.org/pub/rocky/", "Rocky Linux"},
		{"rpm", repository.Remote, "https://repo.almalinux.org/almalinux/", "AlmaLinux"},
		{"rpm", repository.Remote, "https://dl.fedoraproject.org/pub/epel/", ""},
		{"rpm", repository.Local, "", ""},
		{"npm", repository.Local, "", "npm"},
		{"npm", repository.Remote, "https://mirror.internal/", "npm"},
		{"generic", repository.Local, "", ""},
	} {
		e, ok := s.ecosystemFor(c.format, c.class, c.url)
		if e.Name != c.want || ok != (c.want != "") {
			t.Errorf("ecosystemFor(%s, %s, %s) = %q, %v; want %q", c.format, c.class, c.url, e.Name, ok, c.want)
		}
	}
	if !s.perRepository("rpm") || s.perRepository("npm") {
		t.Error("perRepository")
	}
	// Covered while one of its ecosystems is imported: AlmaLinux is, Rocky Linux is not.
	if !s.Covers("rpm") || !s.Covers("npm") || s.Covers("generic") {
		t.Error("Covers")
	}
	// A rescan reads the ecosystem from the repository's row; one its format matches in none has the view of ecosystem "".
	row := store.RepoInputs{ID: 7, Key: "rocky", Class: "remote", Format: "rpm", Lifecycle: "active", Config: `{"remote":{"url":"https://dl.rockylinux.org/pub/rocky/"}}`}
	if rv, e, ok, err := s.viewOfInputs(row, true); err != nil || !ok || rv.Ecosystem != "Rocky Linux" || e.Name != "Rocky Linux" || rv.UpstreamHost != "dl.rockylinux.org" {
		t.Errorf("viewOfInputs = %+v, %q, %v, %v", rv, e.Name, ok, err)
	}
	row.Config = `{"remote":{"url":"https://mirror.example/rocky/"}}`
	if _, _, ok, err := s.viewOfInputs(row, true); err != nil || ok {
		t.Errorf("a remote of another host is evaluated: %v, %v", ok, err)
	}
}

// noAdapter is an adapter whose methods the tests above never call.
type noAdapter struct{}

func (noAdapter) Ecosystem() string                           { return "" }
func (noAdapter) AdvisoryName(string) (string, bool)          { return "", false }
func (noAdapter) AdvisoryVersion(string) (string, bool)       { return "", false }
func (noAdapter) CompareVersions(string, string) (int, error) { return 0, nil }
