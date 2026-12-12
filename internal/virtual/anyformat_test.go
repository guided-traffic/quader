package virtual_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
)

// A virtual repository of a format whose protocol is /files/ takes members of every format, each decided by its own
// (repositories-and-proxy.md Q-REPO-543, formats/generic.md R-GENERIC-027). The engine knows no format: the bridge hands it the
// descriptor each member's format gives the path (virtual.ForMembers), and these tests stand for the bridge with a classification
// of their own: the test format (vt.Format) names a package in a tarball path, and "files" stands for a /files/ format.

const filesFormat = "files"

// The members of npm-all here: npm-local (the test format), files-remote (a remote of the /files/ format), npm-remote (a remote of
// the test format) and odd-local, of a format the replica does not know. Their ids are their places in anyFormatSpecs.
var (
	filesRemote = func() repository.Repository { r := vt.RemoteRepo(2, "files-remote"); r.Format = filesFormat; return r }()
	oddLocal    = func() repository.Repository { r := vt.LocalRepo(4, "odd-local"); r.Format = "odd"; return r }()
	npmRemote3  = vt.RemoteRepo(3, "npm-remote")
)

func anyFormatSpecs() []vt.RepoSpec {
	return []vt.RepoSpec{
		{Key: "npm-local", Class: "local"},
		{Key: "files-remote", Class: "remote"},
		{Key: "npm-remote", Class: "remote"},
		{Key: "odd-local", Class: "local"},
		{Key: "npm-all", Class: "virtual", Members: []string{"npm-local", "files-remote", "npm-remote", "odd-local"}},
	}
}

// coordinates records the coordinate each member was asked with, by member key.
type coordinates struct {
	*authz.Engine
	mu  sync.Mutex
	got map[string]authz.Coordinate
}

func (c *coordinates) MemberUsableOn(ctx context.Context, idx *authz.Index, sub authz.Subject, member qname.Repo, co authz.Coordinate) (bool, bool) {
	c.mu.Lock()
	c.got[member.Key] = co
	c.mu.Unlock()
	return c.Engine.MemberUsableOn(ctx, idx, sub, member, co)
}

// seen records the descriptor each tier was handed, "<tier>:<key>" to the descriptor.
type seen struct {
	*vt.Artifacts
	mu sync.Mutex
	d  map[string]virtual.Descriptor
}

func (s *seen) note(tier string, m virtual.Member, d virtual.Descriptor) {
	s.mu.Lock()
	s.d[tier+":"+m.Repo.Name.Key] = d
	s.mu.Unlock()
}

func (s *seen) Local(ctx context.Context, m virtual.Member, d virtual.Descriptor) (virtual.Hit, bool, error) {
	s.note("local", m, d)
	return s.Artifacts.Local(ctx, m, d)
}

func (s *seen) RemoteCached(ctx context.Context, m virtual.Member, d virtual.Descriptor) (virtual.Hit, bool, error) {
	s.note("cached", m, d)
	return s.Artifacts.RemoteCached(ctx, m, d)
}

// anyFormatWorld is npm-all as a virtual repository of the /files/ format over the four members, with alice reading everything.
func anyFormatWorld(t *testing.T) (*world, *coordinates, *virtual.Resolver) {
	t.Helper()
	members := []repository.Repository{local, filesRemote, npmRemote3, oddLocal}
	w := newWorld(t, func(o *worldOpts) {
		o.members, o.repos = members, anyFormatSpecs()
		o.grants = []vt.Grant{{Repos: []string{"npm-all", "npm-local", "files-remote", "npm-remote", "odd-local"}, Principal: vt.Alice, Actions: []string{"read"}}}
	})
	w.v.Format = filesFormat
	w.remote.Register(filesRemote)
	rec := &coordinates{Engine: w.authz, got: map[string]authz.Coordinate{}}
	r, err := virtual.New(virtual.Options{Router: w.router, Decider: rec, Locals: w.rows, Remotes: w.remote})
	if err != nil {
		t.Fatal(err)
	}
	return w, rec, r
}

const tarball = "left-pad/-/1.0.0.tgz"

// anyFormatDescriptor is what the bridge makes of the tarball path: the /files/ format names no package, the test format names
// left-pad 1.0.0 and serves only its stored files there, and the format odd is unknown.
func anyFormatDescriptor(v repository.Repository) virtual.Descriptor {
	d := virtual.Descriptor{Format: filesFormat, Path: tarball, Kind: catalog.KindArtifact}
	return virtual.ForMembers(d, v, func(format string) (virtual.Descriptor, bool) {
		if format != vt.Format {
			return virtual.Descriptor{}, false
		}
		md := artifactOf("left-pad", "1.0.0")
		md.StoredOnly = true
		return md, true
	})
}

func TestR_REPO_017_AVirtualRepositoryOfTheFilesProtocolDecidesEachMemberByItsOwnFormat(t *testing.T) {
	w, rec, r := anyFormatWorld(t)
	d := anyFormatDescriptor(w.v)
	p, err := r.Plan(t.Context(), w.caller(alice), w.v, d)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("R-REPO-019 the route is asked with each member format's own description of the path", func(t *testing.T) {
		req := w.router.Requests[len(w.router.Requests)-1]
		if req.Path != tarball || req.Name != "" || req.Members[vt.Format].Name != "left-pad" || req.Members[filesFormat].Path != tarball {
			t.Fatalf("route request = %+v", req)
		}
		if _, ok := req.Members["odd"]; ok {
			t.Fatal("an unknown format was described")
		}
	})

	t.Run("R-REPO-019 step 4 each member's read is asked with the coordinate of its own format", func(t *testing.T) {
		if c := rec.got["npm-local"]; c.Format != vt.Format || c.Package != "left-pad" || c.Version != "1.0.0" || c.Addressed != qr("npm-all") {
			t.Fatalf("npm-local asked with %+v", c)
		}
		if c := rec.got["files-remote"]; c.Format != filesFormat || c.Package != "" || c.Path != tarball {
			t.Fatalf("files-remote asked with %+v", c)
		}
	})

	t.Run("R-REPO-019 a member of a format the replica does not know takes no part and is not counted", func(t *testing.T) {
		if _, asked := rec.got["odd-local"]; asked {
			t.Fatal("odd-local was asked")
		}
		var keys []string
		for _, m := range p.Members {
			keys = append(keys, m.Repo.Name.Key)
		}
		if !slices.Equal(keys, []string{"npm-local", "files-remote", "npm-remote"}) || p.Unreadable != 0 {
			t.Fatalf("members %v, unreadable %d", keys, p.Unreadable)
		}
	})
}

func TestR_REPO_019_TheUpstreamTierAsksOnlyRemoteMembersOfTheFilesProtocol(t *testing.T) {
	serve := func(t *testing.T, arts *vt.Artifacts) (*httptest.ResponseRecorder, *seen, error) {
		t.Helper()
		w, _, r := anyFormatWorld(t)
		c := w.caller(alice)
		p, err := r.Plan(t.Context(), c, w.v, anyFormatDescriptor(w.v))
		if err != nil {
			t.Fatal(err)
		}
		s := &seen{Artifacts: arts, d: map[string]virtual.Descriptor{}}
		rec := httptest.NewRecorder()
		return rec, s, r.Artifact(t.Context(), c, p, s, rec)
	}

	t.Run("R-GENERIC-027 a remote member of another format gives its stored file, under its own descriptor", func(t *testing.T) {
		arts := vt.NewArtifacts()
		vt.Put(arts.CachedItems, "npm-remote", tarball, "cached tarball")
		vt.Put(arts.UpstreamItems, "files-remote", tarball, "file")
		rec, s, err := serve(t, arts)
		if err != nil || rec.Body.String() != "cached tarball" || rec.Header().Get(virtual.ResolvedFromHeader) != "npm-remote" {
			t.Fatalf("err %v body %q from %q", err, rec.Body.String(), rec.Header().Get(virtual.ResolvedFromHeader))
		}
		if d := s.d["local:npm-local"]; d.Package != "left-pad" || d.Format != vt.Format {
			t.Errorf("npm-local looked up with %+v", d)
		}
		if d := s.d["cached:files-remote"]; d.Package != "" || d.Format != filesFormat {
			t.Errorf("files-remote looked up with %+v", d)
		}
	})

	t.Run("R-GENERIC-027 a path only the upstream of another format's remote has is not found, and that upstream is not asked", func(t *testing.T) {
		arts := vt.NewArtifacts()
		vt.Put(arts.UpstreamItems, "npm-remote", tarball, "upstream tarball")
		_, _, err := serve(t, arts)
		if k, _ := kind(err); k != errs.NotFound {
			t.Fatalf("err = %v", err)
		}
		if slices.Contains(arts.Calls(), "fetch:npm-remote") {
			t.Fatalf("calls = %v", arts.Calls())
		}
	})

	t.Run("R-GENERIC-010 tier (c) fetches through the remote member of the /files/ protocol", func(t *testing.T) {
		arts := vt.NewArtifacts()
		vt.Put(arts.UpstreamItems, "npm-remote", tarball, "upstream tarball")
		vt.Put(arts.UpstreamItems, "files-remote", tarball, "file")
		rec, _, err := serve(t, arts)
		if err != nil || rec.Code != http.StatusOK || rec.Body.String() != "file" || rec.Header().Get(virtual.ResolvedFromHeader) != "files-remote" {
			t.Fatalf("err %v body %q from %q", err, rec.Body.String(), rec.Header().Get(virtual.ResolvedFromHeader))
		}
		want := []string{"local:npm-local", "cached:files-remote", "cached:npm-remote", "fetch:files-remote"}
		if got := arts.Calls(); !slices.Equal(got, want) {
			t.Fatalf("calls = %v, want %v", got, want)
		}
	})
}

func TestR_REPO_019_TheExplanationDecidesEachMemberByItsOwnFormat(t *testing.T) {
	w, _, r := anyFormatWorld(t)
	// Both remotes are offline: the upstream of the /files/ member would not be reached, the other one's is never asked.
	w.remote.SetState("files-remote", virtual.EntryState{Offline: true})
	w.remote.SetState("npm-remote", virtual.EntryState{Offline: true})
	w.rows.AddItem(idLocal, tarball)
	ex, err := r.Explain(t.Context(), w.caller(alice), w.v, anyFormatDescriptor(w.v))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, m := range ex.Members {
		got[m.Key] = m.Decision
	}
	// odd-local is not named to a caller without repositories:read-config: its read was never asked.
	want := map[string]string{"npm-local": "hit", "files-remote": "offline", "npm-remote": "miss"}
	if !mapsEqual(got, want) || ex.UnreadableMembers != 0 {
		t.Fatalf("decisions = %v (unreadable %d), want %v", got, ex.UnreadableMembers, want)
	}
}
