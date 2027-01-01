package evaluate

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

type noRunner struct{ meta.Runner }

// TestR_VULN_009_AFormatOfSeveralEcosystemsMatchesEachRepositoryInTheOneOfItsUpstream (ADR-714, formats/rpm.md R-RPM-027): a format
// whose ecosystems each match the repositories of one upstream host, or of a setting, gives a repository the ecosystem these name, none to
// a repository no ecosystem names, and is covered while one of its ecosystems is imported; a format of one ecosystem keeps it for every
// repository. A repository whose settings name its ecosystem is matched whatever its host, unless it matches never (Q-RPM-85340).
func TestR_VULN_009_AFormatOfSeveralEcosystemsMatchesEachRepositoryInTheOneOfItsUpstream(t *testing.T) {
	host := func(h string) func(repository.Class, string, []byte) (bool, bool) {
		return func(c repository.Class, u string, document []byte) (matched, named bool) {
			if strings.Contains(string(document), `"distribution"`) {
				return h == "dl.rockylinux.org", true
			}
			return c == repository.Remote && hostOf(u) == h, false
		}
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
		format  string
		class   repository.Class
		url     string
		setting string
		want    string
	}{
		{"rpm", repository.Remote, "https://dl.rockylinux.org/pub/rocky/", "", "Rocky Linux"},
		{"rpm", repository.Remote, "https://repo.almalinux.org/almalinux/", "", "AlmaLinux"},
		{"rpm", repository.Remote, "https://dl.fedoraproject.org/pub/epel/", "", ""},
		{"rpm", repository.Local, "", "", ""},
		{"rpm", repository.Local, "", "rocky", "Rocky Linux"},
		{"rpm", repository.Remote, "https://mirror.internal/rocky/", "rocky", "Rocky Linux"},
		{"npm", repository.Local, "", "", "npm"},
		{"npm", repository.Remote, "https://mirror.internal/", "rocky", "npm"},
		{"generic", repository.Local, "", "", ""},
	} {
		config := `{"remote":{"url":"` + c.url + `"}}`
		if c.setting != "" {
			config = `{"remote":{"url":"` + c.url + `"},"rpm":{"distribution":"` + c.setting + `"}}`
		}
		row := store.RepoInputs{Format: c.format, Class: string(c.class), Config: config}
		e, named, ok := s.ecosystemFor(row)
		if e.Name != c.want || ok != (c.want != "") || named != (c.setting != "" && c.format == "rpm") {
			t.Errorf("ecosystemFor(%s, %s, %s) = %q, %v, %v; want %q", c.format, c.class, config, e.Name, named, ok, c.want)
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
	for _, c := range []struct {
		class, vulnerabilities string
		want                   Scope
	}{
		{"remote", "", ScopeMatched},
		{"local", "", ScopeMatched},
		{"remote", `,"vulnerabilities":{"enabled":true,"matchPublicAdvisories":"never"}`, ScopeNotCovered},
		{"local", `,"vulnerabilities":{"enabled":true,"matchPublicAdvisories":"never"}`, ScopeInternal},
	} {
		row.Class, row.Config = c.class, `{"remote":{"url":"https://mirror.example/rocky/"},"rpm":{"distribution":"rocky"}`+c.vulnerabilities+`}`
		rv, _, ok, err := s.viewOfInputs(row, true)
		if sc, decided := repositoryScope(nil, rv); err != nil || !ok || !decided || sc != c.want {
			t.Errorf("%s, %s: scope %v, decided %v, %v, %v; want %v", c.class, row.Config, sc, decided, ok, err, c.want)
		}
	}
}

// noAdapter is an adapter whose methods the tests above never call.
type noAdapter struct{}

func (noAdapter) Ecosystem() string                           { return "" }
func (noAdapter) AdvisoryName(string) (string, bool)          { return "", false }
func (noAdapter) AdvisoryVersion(string) (string, bool)       { return "", false }
func (noAdapter) CompareVersions(string, string) (int, error) { return 0, nil }
