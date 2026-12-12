package files

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_STOR_016_TheItemThroughAVirtualRepositoryIsTheServingMembers: the item information of a path through a virtual repository is the
// item of the member a read through it is served from (the local members in order, then the remote members' stored items), named by
// its repository; a member the caller may not read is passed over as a read passes it, and a path no readable member holds is the 404
// of a missing item (R-STOR-016, R-AUTHZ-016). It holds for a virtual repository of every format. Unit tier, over the fake store of the
// merged folder (mergedFixture), no bodies.
func TestR_STOR_016_TheItemThroughAVirtualRepositoryIsTheServingMembers(t *testing.T) {
	ctx := context.Background()
	everyone := caller2(&grants{access: access{allow: true}})
	for _, c := range []struct {
		name, repo, path, want string
		hidden                 map[string]bool
	}{
		{"a local member before a remote one", "all", "a/y", "files-local", nil},
		{"a remote member's stored item", "all", "a/z", "files-remote", nil},
		{"a member of another format", "all", "a/w", "path-local", nil},
		{"a folder", "all", "a/sub", "files-local", nil},
		{"a member whose item the caller may not read is passed over", "all", "a/y", "files-remote", map[string]bool{"files-local:a/y": true}},
		{"a virtual repository of a format with a protocol of its own", "path-all", "a/w", "path-local", nil},
	} {
		t.Run("R-STOR-016 "+c.name, func(t *testing.T) {
			_, svc := mergedFixture(t)
			cl := everyone
			if c.hidden != nil {
				cl = caller2(&grants{access: access{allow: true}, hiddenPaths: c.hidden})
			}
			it, err := svc.ItemInfo(ctx, cl, qr(c.repo), c.path)
			if err != nil || it.Repository != qr(c.want) || it.Path != c.path {
				t.Fatalf("got %v %q, err %v, want the item of %s", it.Repository, it.Path, err, c.want)
			}
		})
	}
	t.Run("R-AUTHZ-016 a path no member the caller may read holds is the 404 of a missing item", func(t *testing.T) {
		_, svc := mergedFixture(t)
		hidden := caller2(&grants{access: access{allow: true}, hiddenRepos: map[string]bool{"path-local": true}})
		for _, p := range []string{"a/q", "a/own"} {
			if _, err := svc.ItemInfo(ctx, everyone, qr("all"), p); errs.KindOf(err) != errs.NotFound {
				t.Errorf("%s: %v", p, err)
			}
		}
		if _, err := svc.ItemInfo(ctx, hidden, qr("all"), "a/w"); errs.KindOf(err) != errs.NotFound {
			t.Errorf("a/w of a member the caller may not read: %v", err)
		}
	})
	t.Run("R-STOR-016 the root is the virtual repository's own", func(t *testing.T) {
		_, svc := mergedFixture(t)
		if it, err := svc.ItemInfo(ctx, everyone, qr("all"), ""); err != nil || it.Repository != qr("all") {
			t.Fatalf("got %v, err %v", it.Repository, err)
		}
	})
}

// TestR_GENERIC_029_AFolderAskedWithoutItsSlash: the question of a read that found no file is whether the path names a folder the caller
// may list: a folder of a local repository, the same folder of a member of a virtual repository whose listing merges its members; a
// file, a missing path, a folder only an unreadable member holds and a folder the caller may not list at the virtual repository answer
// no (R-GENERIC-029, R-STOR-017, R-GENERIC-018). Unit tier, over the fake store of the merged folder, no bodies.
func TestR_GENERIC_029_AFolderAskedWithoutItsSlash(t *testing.T) {
	ctx := context.Background()
	everyone := caller2(&grants{access: access{allow: true}})
	_, svc := mergedFixture(t)
	for _, c := range []struct {
		name, repo, path string
		hidden           *grants
		want             bool
	}{
		{"a folder two members hold", "all", "a", nil, true},
		{"a folder only the remote member stores", "all", "b", nil, true},
		{"a folder below", "all", "a/sub", nil, true},
		{"a file", "all", "a/x", nil, false},
		{"a missing path", "all", "nowhere", nil, false},
		{"the root", "all", "", nil, false},
		{"a folder only an unreadable member holds", "all", "b", &grants{access: access{allow: true}, hiddenRepos: map[string]bool{"files-remote": true}}, false},
		{"a folder the caller may not list at the virtual repository", "all", "a", &grants{access: access{allow: true}, hiddenPaths: map[string]bool{"all:a": true}}, false},
		{"a folder of a local repository", "files-local", "a/sub", nil, true},
		{"a file of a local repository", "files-local", "a/x", nil, false},
	} {
		t.Run("R-GENERIC-029 "+c.name, func(t *testing.T) {
			cl := everyone
			if c.hidden != nil {
				cl = caller2(c.hidden)
			}
			if got, err := svc.Folder(ctx, cl, qr(c.repo), c.path); err != nil || got != c.want {
				t.Fatalf("Folder = %v, %v; want %v", got, err, c.want)
			}
		})
	}
}
