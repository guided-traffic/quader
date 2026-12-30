package npm

import (
	"context"
	"crypto/sha1" //nolint:gosec // npm's shasum is a SHA-1; the test computes the value the lookup must answer
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/npm/npmtest"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// lookupScope reads every version, except in the repositories refuse names.
type lookupScope struct {
	formats.NoCompiledRows
	refuse map[qname.Repo]bool
}

func (s lookupScope) Shape(r qname.Repo) formats.ReadShape {
	if s.refuse[r] {
		return formats.ReadRows
	}
	return formats.ReadAll
}

func (s lookupScope) MayRead(r qname.Repo, _, _ string) bool { return !s.refuse[r] }

// lookupResolver plans the members a test gives, keeps the names of away, and reads by scope.
type lookupResolver struct {
	formats.Resolver
	plan  *formats.VirtualPlan
	scope lookupScope
	away  []string
	asked []string
}

func (r *lookupResolver) Plan(_ context.Context, _ *formats.Request, p formats.Path, _ formats.PathInfo) (*formats.VirtualPlan, error) {
	r.asked = append(r.asked, p.Path)
	return r.plan, nil
}

func (r *lookupResolver) ReadScope(context.Context, *formats.Request, []qname.Repo) (formats.ReadScope, error) {
	return r.scope, nil
}

func (r *lookupResolver) KeepsAway(_ context.Context, _ *formats.Request, _ formats.RepoRef, name string) (bool, error) {
	return slices.Contains(r.away, name), nil
}

// storedOf is the stored version of a tarball's bytes in a repository.
func storedOf(repo int64, tarball, by string) rows.StoredVersion {
	s512, s1, s256 := sha512.Sum512([]byte(tarball)), sha1.Sum([]byte(tarball)), sha256.Sum256([]byte(tarball)) //nolint:gosec // see the import
	return rows.StoredVersion{
		RepoID: repo, SHA512: s512[:], SHA1: s1[:], SHA256: s256[:], Size: int64(len(tarball)),
		PublishedAt: time.Date(2026, 12, 2, 9, 41, 7, 0, time.UTC), PublishedBy: by,
	}
}

func lookupOn(t *testing.T, h *formattest.Host, pkg, version string) (Lookup, error) {
	t.Helper()
	rq, err := h.NewRequest(context.Background(), http.MethodGet, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	return LookupVersion(context.Background(), rq, pkg, version)
}

// TestR_NPM_039_TheLookupAnswersWhatTheRepositoryStores: a local repository answers the digests of the stored tarball as npm writes
// them, its size, time and publisher; a version it does not store and a name that is no npm name are one 404.
func TestR_NPM_039_TheLookupAnswersWhatTheRepositoryStores(t *testing.T) {
	twin := npmtest.New()
	res := &lookupResolver{scope: lookupScope{}}
	h := formattest.NewHost(New(), formattest.HostOptions{RepoKey: "npm-local", RepoID: 7, Data: twin, Resolver: res})
	twin.SetStored("@acme/ui", "1.2.0", storedOf(7, "tarball bytes", "alice"))

	got, err := lookupOn(t, h, "@acme/ui", "1.2.0")
	if err != nil {
		t.Fatal(err)
	}
	s512, s1, s256 := sha512.Sum512([]byte("tarball bytes")), sha1.Sum([]byte("tarball bytes")), sha256.Sum256([]byte("tarball bytes")) //nolint:gosec // see the import
	want := Lookup{
		Repo: qr("npm-local"), Name: "@acme/ui", Integrity: "sha512-" + base64.StdEncoding.EncodeToString(s512[:]),
		Shasum: hex.EncodeToString(s1[:]), SHA256: hex.EncodeToString(s256[:]), Size: 13,
		PublishedAt: time.Date(2026, 12, 2, 9, 41, 7, 0, time.UTC), PublishedBy: "alice",
	}
	if got != want {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
	for _, c := range []struct{ name, pkg, version string }{
		{"a version the repository does not store", "@acme/ui", "1.3.0"},
		{"a string that is no npm name", "@Acme/../ui", "1.2.0"},
	} {
		if _, err := lookupOn(t, h, c.pkg, c.version); errs.KindOf(err) != errs.NotFound {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// TestR_NPM_039_TheRepositorysPatternsDecideTheLookupByThePackagesName: the include and exclude patterns of a repository match the names
// of npm's packages (R-REPO-005), so a stored version is looked up where they admit the package, as its tarball is served. The resolver keeps
// an excluded name away, as the repository's own does. Unit, no payload.
func TestR_NPM_039_TheRepositorysPatternsDecideTheLookupByThePackagesName(t *testing.T) {
	for _, pkg := range []string{"left-pad", "@acme/ui"} {
		for _, c := range []struct {
			name             string
			include, exclude []string
			found            bool
		}{
			{"no pattern", nil, nil, true},
			{"an include of the package", []string{pkg}, nil, true},
			{"an include of another one", []string{"react"}, nil, false},
			{"an exclude of the package", nil, []string{pkg}, false},
			{"an exclude of another one", nil, []string{"react"}, true},
		} {
			twin := npmtest.New()
			h := formattest.NewHost(New(), formattest.HostOptions{RepoKey: "npm-local", RepoID: 7, Data: twin, Resolver: &lookupResolver{away: c.exclude}})
			h.SetPatterns(t, c.include, c.exclude)
			twin.SetStored(pkg, "1.2.0", storedOf(7, "tarball bytes", ""))
			if _, err := lookupOn(t, h, pkg, "1.2.0"); (err == nil) != c.found || !c.found && errs.KindOf(err) != errs.NotFound {
				t.Errorf("%s with %s: %v, want it found: %v", pkg, c.name, err, c.found)
			}
		}
	}
}

// TestR_NPM_039_AVirtualRepositoryAnswersFromTheMemberTheTarballWouldComeFrom: through a virtual repository the lookup plans the
// version's tarball and answers from the first member that stores it, local members before remote ones (R-REPO-019 step 6), skipping a
// member the caller may not read the version in and a remote whose delivery rules refuse it; repository names the member.
func TestR_NPM_039_AVirtualRepositoryAnswersFromTheMemberTheTarballWouldComeFrom(t *testing.T) {
	twin := npmtest.New()
	member := func(id int64, key string, class formats.Class) formats.RepoRef {
		return formats.RepoRef{ID: id, Name: qr(key), Class: class, Format: ID}
	}
	remote, first, second := member(11, "npm-remote", formats.Remote), member(12, "npm-first", formats.Local), member(13, "npm-second", formats.Local)
	res := &lookupResolver{plan: &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{
		{Member: remote, Tier: formats.TierRemote, Position: 0},
		{Member: first, Tier: formats.TierLocal, Position: 1},
		{Member: second, Tier: formats.TierLocal, Position: 2},
	}}}
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Virtual, RepoKey: "npm-all", Data: twin, Resolver: res})
	blocked, err := repository.WithRules(
		repository.Repository{ID: "11", Name: remote.Name, Class: formats.Remote, Format: "npm", Lifecycle: repository.Active, Config: []byte(`{}`)},
		rc.AllExceptBlocked, []rules.Rule{{Kind: rc.KindVersion, Name: "left-pad", Version: "1.0.0", Effect: rc.Block}}, rules.Canon{})
	if err != nil {
		t.Fatal(err)
	}
	local := func(id, key string) repository.Repository {
		return repository.Repository{ID: id, Name: qr(key), Class: formats.Local, Format: "npm", Lifecycle: repository.Active, Config: []byte(`{}`)}
	}
	*h.Repo() = repository.Assemble(*h.Repo(), []repository.Repository{blocked, local("12", "npm-first"), local("13", "npm-second")}, nil, 60)
	for _, id := range []int64{11, 12, 13} {
		twin.SetStored("left-pad", "1.0.0", storedOf(id, "left-pad 1.0.0", ""))
		twin.SetStored("left-pad", "2.0.0", storedOf(id, "left-pad 2.0.0", ""))
	}

	repoOf := func(version string) qname.Repo {
		t.Helper()
		got, err := lookupOn(t, h, "left-pad", version)
		if err != nil {
			t.Fatalf("%s: %v", version, err)
		}
		return got.Repo
	}
	if got := repoOf("2.0.0"); got != first.Name {
		t.Errorf("every member stores it: %s, want the first local member", got)
	}
	if len(res.asked) != 1 || res.asked[0] != "left-pad/-/left-pad-2.0.0.tgz" {
		t.Errorf("the plan was asked for %v, want the version's tarball", res.asked)
	}
	res.scope = lookupScope{refuse: map[qname.Repo]bool{first.Name: true}}
	if got := repoOf("2.0.0"); got != second.Name {
		t.Errorf("the first local member is not readable: %s", got)
	}
	res.scope = lookupScope{refuse: map[qname.Repo]bool{first.Name: true, second.Name: true}}
	if got := repoOf("2.0.0"); got != remote.Name {
		t.Errorf("no local member is readable: %s", got)
	}
	if _, err := lookupOn(t, h, "left-pad", "1.0.0"); errs.KindOf(err) != errs.NotFound {
		t.Errorf("the remote's rules refuse the version and no other member is readable: %v", err)
	}
	res.plan = &formats.VirtualPlan{Admitted: false}
	res.scope = lookupScope{}
	if _, err := lookupOn(t, h, "left-pad", "2.0.0"); errs.KindOf(err) != errs.NotFound {
		t.Errorf("the virtual repository's patterns refuse the tarball: %v", err)
	}
}
