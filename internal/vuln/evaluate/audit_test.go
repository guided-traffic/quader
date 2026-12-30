package evaluate

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// fakeRoutes are the members a virtual repository leaves for a name, by name; a name without an entry is not admitted.
type fakeRoutes map[string][]repository.Repository

func (f fakeRoutes) Route(_ context.Context, _ repository.Repository, req repository.RouteRequest) (repository.Route, error) {
	ms, ok := f[req.Name]
	return repository.Route{Admitted: ok, Members: ms}, nil
}

// fakeCopies answers its rows for the holders asked and records these.
type fakeCopies struct {
	rows  []store.CopiedVersion
	asked *[]store.Candidate
}

func (f fakeCopies) CopiedVersions(_ context.Context, holders []store.Candidate) ([]store.CopiedVersion, error) {
	if len(holders) == 0 {
		return nil, nil
	}
	*f.asked = append(*f.asked, holders...)
	var out []store.CopiedVersion
	for _, r := range f.rows {
		if slices.ContainsFunc(holders, func(h store.Candidate) bool { return h.RepoID == r.RepoID && h.Package == r.Name }) {
			out = append(out, r)
		}
	}
	return out, nil
}

// TestR_VULN_010_TheCopiesOfAnAuditAreThoseOfTheHoldersThatServeTheName: the copies an audit does not withhold are asked of the local
// repositories that serve the name through the audited one and in the order they serve it, not of every member and not of a local whose own
// patterns do not admit the name; a repository that matches no public advisories holds none, and a remote or a removed repository asks
// nothing. Unit, microseconds.
func TestR_VULN_010_TheCopiesOfAnAuditAreThoseOfTheHoldersThatServeTheName(t *testing.T) {
	cat := catalog.NewRegistry()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "npm", Classes: []catalog.Class{catalog.Local, catalog.Remote, catalog.Virtual}, Layout: "plain", ProtocolBasePath: "/api/npm/{project}/{key}/",
		PatternSubject: catalog.SubjectName,
	}, Ecosystem: "npm"})
	build := func(id int64, key string, class repository.Class, config string) repository.Repository {
		t.Helper()
		r, err := repository.Build(id, 1, qr(key), class, "npm", []byte(config), cat)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	a, b := build(1, "npm-a", repository.Local, `{}`), build(2, "npm-b", repository.Local, `{}`)
	never := build(3, "npm-never", repository.Local, `{"vulnerabilities":{"matchPublicAdvisories":"never"}}`)
	excludes := build(6, "npm-excludes", repository.Local, `{"excludePatterns":["ui"]}`)
	includes := build(7, "npm-includes", repository.Local, `{"includePatterns":["web-*"]}`)
	remote := build(4, "npm-remote", repository.Remote, `{"remote":{"url":"https://registry.npmjs.org/"}}`)
	all := repository.Assemble(build(5, "npm-all", repository.Virtual, `{}`), []repository.Repository{a, b, never, remote}, nil, 60)
	copied := func(repo int64, name, version string, upstream bool) store.CopiedVersion {
		return store.CopiedVersion{RepoID: repo, Name: name, Version: version, Upstream: upstream}
	}
	rows := []store.CopiedVersion{
		copied(1, "ui", "1.0.0", true), copied(1, "ui", "2.0.0", true), copied(2, "ui", "2.0.0", false), copied(3, "ui", "3.0.0", true),
		copied(6, "ui", "1.0.0", true), copied(7, "ui", "1.0.0", true), copied(7, "web-kit", "1.0.0", true),
	}
	for _, c := range []struct {
		name, through, format string
		names                 []string
		routes                fakeRoutes
		want                  []string // repository@version, + for a copy
		asked                 int
	}{
		{"a local repository", "npm-a", "npm", []string{"ui"}, nil, []string{"npm-a@1.0.0+", "npm-a@2.0.0+"}, 1},
		{
			"a virtual one, its second member first", "npm-all", "npm",
			[]string{"ui"},
			fakeRoutes{"ui": {b, a, remote}},
			[]string{"npm-a@1.0.0+", "npm-b@2.0.0", "npm-a@2.0.0+"},
			2,
		},
		{"a virtual one whose claims leave the other member", "npm-all", "npm", []string{"ui"}, fakeRoutes{"ui": {b}}, []string{"npm-b@2.0.0"}, 1},
		{"a virtual one that does not admit the name", "npm-all", "npm", []string{"ui"}, fakeRoutes{}, nil, 0},
		{"a holder that matches no public advisories", "npm-never", "npm", []string{"ui"}, nil, []string{"npm-never@3.0.0"}, 1},
		{"a local repository whose exclude pattern takes the name", "npm-excludes", "npm", []string{"ui"}, nil, nil, 0},
		{"a local repository whose include patterns leave the name out", "npm-includes", "npm", []string{"ui", "web-kit"}, nil, []string{"npm-includes@1.0.0+"}, 1},
		{"a remote", "npm-remote", "npm", []string{"ui"}, nil, nil, 0},
		{"another format's audit", "npm-a", "nuget", []string{"ui"}, nil, nil, 0},
		{"a removed repository", "gone", "npm", []string{"ui"}, nil, nil, 0},
		{"no names", "npm-a", "npm", nil, nil, nil, 0},
	} {
		var asked []store.Candidate
		rule := AuditRule{
			ClaimRule: ClaimRule{Repos: fakeRepos{"npm-a": a, "npm-b": b, "npm-never": never, "npm-excludes": excludes, "npm-includes": includes, "npm-remote": remote, "npm-all": all}},
			Router:    c.routes, Copies: fakeCopies{rows, &asked},
		}
		held, err := rule.HeldCopies(context.Background(), c.format, qr(c.through), c.names)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		var got []string
		for _, h := range held {
			s := h.Repo.Key + "@" + h.Version
			if h.Upstream {
				s += "+"
			}
			got = append(got, s)
		}
		if !slices.Equal(got, c.want) || len(asked) != c.asked {
			t.Errorf("%s: %v of %d holders, want %v of %d", c.name, got, len(asked), c.want, c.asked)
		}
	}
	// What cannot be read is an error, never "no copies".
	var asked []store.Candidate
	unreadable := AuditRule{ClaimRule: ClaimRule{Repos: fakeRepos{}}, Router: fakeRoutes{}, Copies: fakeCopies{asked: &asked}}
	if _, err := unreadable.HeldCopies(context.Background(), "npm", qr("broken"), []string{"ui"}); err == nil {
		t.Error("an unreadable snapshot answered")
	}
	failing := AuditRule{ClaimRule: ClaimRule{Repos: fakeRepos{"npm-a": a}}, Copies: failingCopies{}}
	if _, err := failing.HeldCopies(context.Background(), "npm", qr("npm-a"), []string{"ui"}); err == nil {
		t.Error("a failed statement answered")
	}
}

type failingCopies struct{}

func (failingCopies) CopiedVersions(context.Context, []store.Candidate) ([]store.CopiedVersion, error) {
	return nil, errors.New("the database is away")
}
