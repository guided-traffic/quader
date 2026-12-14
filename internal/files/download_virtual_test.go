package files

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
)

// refusingSeam is the package seam whose format refuses, at its serve check, every item of one repository (npm's tombstoned tarball).
type refusingSeam struct {
	packageSeam
	refused string
}

func (s *refusingSeam) ServeCheck(_ context.Context, repo repository.Repository, _ items.Item) error {
	if repo.Name.Key == s.refused {
		return notFound()
	}
	return nil
}

// throughGrants are grants that record the coordinates of the reads decided without an audit event.
type throughGrants struct {
	grants
	asked []authz.Coordinate
}

func (g *throughGrants) PathsAllowed(ctx context.Context, base authz.Coordinate, a authz.Action, paths []string, c authz.Classifier) ([]bool, error) {
	g.asked = append(g.asked, base)
	return g.grants.PathsAllowed(ctx, base, a, paths, c)
}

// packageVirtualFixture is a virtual repository "pkg-all" of a format with a protocol of its own over a remote member listed first and a
// local member: both hold left-pad's 1.0.0, the remote alone stores 2.0.0, the local member holds a folder where the remote stores
// nothing, a disabled local member holds 3.0.0, and the virtual repository holds one generated item of its own.
func packageVirtualFixture(t *testing.T, seam Formats) *Service {
	t.Helper()
	remote := member(1, "pkg-remote", "pkgfmt", repository.Remote)
	local := member(2, "pkg-local", "pkgfmt", repository.Local)
	off := member(3, "pkg-off", "pkgfmt", repository.Local)
	off.Disabled = true
	all := repository.Assemble(member(9, "pkg-all", "pkgfmt", repository.Virtual), []repository.Repository{remote, local, off}, nil, 0)
	st := &treeStore{paths: map[int64][]string{
		1: {"left-pad/-/left-pad-1.0.0.tgz", "left-pad/-/left-pad-2.0.0.tgz"},
		2: {"left-pad/-/left-pad-1.0.0.tgz", "left-pad/docs/"},
		3: {"left-pad/-/left-pad-3.0.0.tgz"},
		9: {"dists/index"},
	}}
	svc, err := New(Options{Items: st, Formats: seam, Repos: repos{"pkg-remote": remote, "pkg-local": local, "pkg-off": off, "pkg-all": all}})
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

// TestR_STOR_012_AFilesReadOfAVirtualRepositoryResolvesThroughItsMembers: GET /files/ of a virtual repository of a format with a
// protocol of its own serves the file its members store: a generated item of its own first, then the local members in their order and
// the remote members' stored files, the first whose file the caller may read, named by Quader-Resolved-From; a member the caller may
// not read, a disabled member and a member that holds a folder at the path are passed over, and a path no readable member stores is the
// 404 of a missing file. Each member's read is decided as an artifact read through the virtual repository (R-AUTHZ-009 rule 2), and a
// refusal of the serving member's own format ends the resolution (R-ARCH-008). Unit tier, over the fake tree store, no bodies,
// milliseconds.
func TestR_STOR_012_AFilesReadOfAVirtualRepositoryResolvesThroughItsMembers(t *testing.T) {
	ctx := context.Background()
	file := func(p string) repository.Cleaned { return repository.Cleaned{Path: p} }
	for _, c := range []struct {
		name, path, want, from string
		hidden                 map[string]bool
	}{
		{"a local member before a remote one listed first", "left-pad/-/left-pad-1.0.0.tgz", "pkg-local", "pkg-local", nil},
		{"a remote member's stored file", "left-pad/-/left-pad-2.0.0.tgz", "pkg-remote", "pkg-remote", nil},
		{
			"a member whose file the caller may not read is passed over", "left-pad/-/left-pad-1.0.0.tgz", "pkg-remote", "pkg-remote",
			map[string]bool{"pkg-local:left-pad/-/left-pad-1.0.0.tgz": true},
		},
		{"the virtual repository's own generated item first", "dists/index", "pkg-all", "", nil},
	} {
		t.Run("R-STOR-012 "+c.name, func(t *testing.T) {
			svc := packageVirtualFixture(t, &packageSeam{})
			res, err := svc.Stat(ctx, caller2(&grants{access: access{allow: true}, hiddenPaths: c.hidden}), qr("pkg-all"), file(c.path))
			if err != nil || res.IsFolder || res.Repo.Name != qr(c.want) || res.Item.Repository != qr(c.want) || res.ResolvedFrom != c.from {
				t.Fatalf("got %v (item of %v, from %q, folder %v), err %v; want the file of %s from %q",
					res.Repo.Name, res.Item.Repository, res.ResolvedFrom, res.IsFolder, err, c.want, c.from)
			}
		})
	}
	for _, c := range []struct {
		name, path string
		hidden     map[string]bool
	}{
		{"a path no member stores", "left-pad/-/left-pad-9.0.0.tgz", nil},
		{"a file only a member the caller may not read stores", "left-pad/-/left-pad-2.0.0.tgz", map[string]bool{"pkg-remote:left-pad/-/left-pad-2.0.0.tgz": true}},
		{"a file only a disabled member holds", "left-pad/-/left-pad-3.0.0.tgz", nil},
		{"a folder a member holds is no file", "left-pad/docs", nil},
	} {
		t.Run("R-AUTHZ-016 "+c.name+" is the 404 of a missing file", func(t *testing.T) {
			svc := packageVirtualFixture(t, &packageSeam{})
			_, err := svc.Stat(ctx, caller2(&grants{access: access{allow: true}, hiddenPaths: c.hidden}), qr("pkg-all"), file(c.path))
			if errs.KindOf(err) != errs.NotFound {
				t.Fatalf("got %v, want the 404", err)
			}
		})
	}
	t.Run("R-AUTHZ-009 a member's read is decided as an artifact read through the virtual repository", func(t *testing.T) {
		svc := packageVirtualFixture(t, &packageSeam{})
		g := &throughGrants{grants: grants{access: access{allow: true}}}
		if _, err := svc.Stat(ctx, caller2(g), qr("pkg-all"), file("left-pad/-/left-pad-2.0.0.tgz")); err != nil {
			t.Fatal(err)
		}
		if len(g.asked) != 2 {
			t.Fatalf("asked %d members, want the local one and then the remote one: %+v", len(g.asked), g.asked)
		}
		for _, a := range g.asked {
			if a.Kind != authz.KindArtifact || a.Addressed != qr("pkg-all") || a.Listing || a.Package != "left-pad" {
				t.Errorf("asked %+v, want an artifact read of left-pad through pkg-all", a)
			}
		}
	})
	t.Run("R-ARCH-008 the serving member's format refusal ends the resolution", func(t *testing.T) {
		svc := packageVirtualFixture(t, &refusingSeam{refused: "pkg-local"})
		_, err := svc.Stat(ctx, caller2(&grants{access: access{allow: true}}), qr("pkg-all"), file("left-pad/-/left-pad-1.0.0.tgz"))
		if errs.KindOf(err) != errs.NotFound {
			t.Fatalf("got %v, want the format's 404 and not the remote member's file", err)
		}
	})
	t.Run("R-STOR-016 a description through the virtual repository is the item it serves", func(t *testing.T) {
		svc := packageVirtualFixture(t, &packageSeam{})
		everyone := caller2(&grants{access: access{allow: true}})
		if it, err := svc.ItemInfo(ctx, everyone, qr("pkg-all"), "dists/index"); err != nil || it.Repository != qr("pkg-all") {
			t.Fatalf("own item: got %v, err %v", it.Repository, err)
		}
		if it, err := svc.ItemInfo(ctx, everyone, qr("pkg-all"), "left-pad/docs"); err != nil || it.Repository != qr("pkg-local") || it.Kind != items.KindFolder {
			t.Fatalf("a member's folder: got %v %v, err %v", it.Repository, it.Kind, err)
		}
	})
}
