package files

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// treeStore is an item store whose repositories hold the given paths (a path that ends in "/" is a folder). Its listing is the real
// store's contract over them: the untrashed rows below the folder in byte order after the cursor, the rows the visibility admits, a
// page of the limit with Next its last path, and, with scan set, a page that read scan rows and found too few ends at a sealed
// position of the last row read, which a later page opens again.
type treeStore struct {
	store
	paths map[int64][]string
	scan  int
	// asked counts the listings per repository.
	asked map[int64]int
}

const fakeSeal = "\x00sealed:"

func (s *treeStore) Live(_ context.Context, ref items.RepoRef, path string) (items.Item, bool, error) {
	for _, p := range s.paths[ref.ID] {
		if strings.TrimSuffix(p, "/") == path {
			kind := items.KindFile
			if strings.HasSuffix(p, "/") {
				kind = items.KindFolder
			}
			return items.Item{Repository: ref.Name, Path: path, Kind: kind, Digest: s.stored.SHA256}, true, nil
		}
	}
	return items.Item{}, false, nil
}

func (s *treeStore) LiveAll(ctx context.Context, ref items.RepoRef, keys []items.LiveKey) (map[string]items.Item, error) {
	return liveAll(ctx, s.Live, ref, keys)
}

func (s *treeStore) Children(ctx context.Context, ref items.RepoRef, cq items.ChildrenQuery, visible items.Visibility) (items.ChildrenPage, error) {
	if s.asked == nil {
		s.asked = map[int64]int{}
	}
	s.asked[ref.ID]++
	prefix := ""
	if cq.Path != "" {
		prefix = cq.Path + "/"
	}
	after := cq.After
	if pos, ok := strings.CutPrefix(after, fakeSeal); ok {
		rid, path, _ := strings.Cut(pos, ":")
		if rid != itoa(ref.ID) {
			return items.ChildrenPage{}, errs.E(errs.Invalid, errs.CodeInvalidCursor, "foreign position")
		}
		after = path
	} else if strings.ContainsRune(after, 0) {
		return items.ChildrenPage{}, errs.E(errs.Invalid, errs.CodeInvalidCursor, "no path")
	}
	var rows []items.Child
	for _, p := range s.paths[ref.ID] {
		abs := strings.TrimSuffix(p, "/")
		rest, below := strings.CutPrefix(abs, prefix)
		if !below || rest == "" || abs <= after || !cq.Recursive && strings.Contains(rest, "/") {
			continue
		}
		kind := items.KindFile
		if strings.HasSuffix(p, "/") {
			kind = items.KindFolder
			if !cq.Folders {
				continue
			}
		}
		rows = append(rows, items.Child{Abs: abs, Kind: kind})
	}
	slices.SortFunc(rows, func(a, b items.Child) int { return strings.Compare(a.Abs, b.Abs) })
	if s.scan > 0 && len(rows) > s.scan {
		rows = rows[:s.scan]
	}
	ok, err := visible(ctx, rows)
	if err != nil {
		return items.ChildrenPage{}, err
	}
	page := items.ChildrenPage{Items: []items.Child{}, After: after}
	for i, r := range rows {
		if ok[i] {
			r.Path = strings.TrimPrefix(r.Abs, prefix)
			page.Items = append(page.Items, r)
		}
	}
	switch {
	case len(page.Items) > cq.Limit:
		page.Items = page.Items[:cq.Limit]
		page.Next = page.Items[cq.Limit-1].Abs
	case s.scan > 0 && len(rows) == s.scan && len(s.paths[ref.ID]) > 0:
		last := rows[len(rows)-1].Abs
		page.Next, page.Reached = fakeSeal+itoa(ref.ID)+":"+last, last
	}
	return page, nil
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// codeOf is the code of a problem, "" for an error that is none.
func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}

// grants allows every decision except a read of the repositories and the paths it hides.
type grants struct {
	access
	hiddenRepos map[string]bool
	hiddenPaths map[string]bool
}

func (g *grants) PathsAllowed(_ context.Context, base authz.Coordinate, _ authz.Action, paths []string, _ authz.Classifier) ([]bool, error) {
	out := make([]bool, len(paths))
	for i, p := range paths {
		out[i] = !g.hiddenRepos[base.Repository.Key] && !g.hiddenPaths[base.Repository.Key+":"+p]
	}
	return out, nil
}

// filesCatalog registers a format whose protocol is /files/ and one with a protocol of its own.
func filesCatalog() *catalog.Registry {
	r := catalog.NewRegistry()
	classes := []catalog.Class{catalog.Local, catalog.Remote, catalog.Virtual}
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "filesfmt", Classes: classes, Layout: "filesfmt", ProtocolBasePath: qname.FilesProtocol, PatternSubject: catalog.SubjectPath,
	}})
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "pathfmt", Classes: classes, Layout: "pathfmt", ProtocolBasePath: "/api/pathfmt/{project}/{key}/", PatternSubject: catalog.SubjectPath,
	}})
	return r
}

func member(id int64, key, format string, class repository.Class) repository.Repository {
	return repository.Repository{
		ID: itoa(id), Name: qr(key), Class: class, Format: format, Lifecycle: repository.Active, HideExistence: "inherit",
	}
}

// mergedFixture is R-GENERIC-029's example: a/x and a/y in a local member, a/y and a/z stored by a remote member listed before it,
// and a local member of another format with a/w; the virtual repository "all" of the /files/ format over the three.
func mergedFixture(t *testing.T) (*treeStore, *Service) {
	t.Helper()
	remote := member(1, "files-remote", "filesfmt", repository.Remote)
	local := member(2, "files-local", "filesfmt", repository.Local)
	other := member(3, "path-local", "pathfmt", repository.Local)
	all := repository.Assemble(member(9, "all", "filesfmt", repository.Virtual), []repository.Repository{remote, local, other}, nil, 0)
	own := repository.Assemble(member(8, "path-all", "pathfmt", repository.Virtual), []repository.Repository{other}, nil, 0)
	st := &treeStore{paths: map[int64][]string{
		1: {"a/", "a/y", "a/z", "b/"},
		2: {"a/", "a/x", "a/y", "a/sub/", "a/sub/deep"},
		3: {"a/", "a/w"},
		8: {"a/", "a/own"},
	}}
	svc, err := New(Options{Items: st, Catalog: filesCatalog(), Repos: repos{
		"files-remote": remote, "files-local": local, "path-local": other, "all": all, "path-all": own,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return st, svc
}

type listed struct{ path, from string }

func entries(p items.ChildrenPage) []listed {
	out := make([]listed, len(p.Items))
	for i, c := range p.Items {
		out[i] = listed{c.Path, c.ResolvedFrom}
	}
	return out
}

func TestR_STOR_017_AFilesVirtualRepositoryListsItsMembersFoldersMerged(t *testing.T) {
	ctx := context.Background()
	everyone := caller2(&grants{access: access{allow: true}})
	folderA := ChildrenQuery{Path: "a", Folders: true, Limit: 100, Strict: true}

	t.Run("R-GENERIC-029 a name stands once, from the local member before the remote one, every entry naming its member", func(t *testing.T) {
		_, svc := mergedFixture(t)
		page, err := svc.Children(ctx, everyone, qr("all"), folderA)
		if err != nil {
			t.Fatal(err)
		}
		want := []listed{{"sub", "files-local"}, {"w", "path-local"}, {"x", "files-local"}, {"y", "files-local"}, {"z", "files-remote"}}
		if got := entries(page); !slices.Equal(got, want) || page.Next != "" {
			t.Fatalf("got %v next %q, want %v", got, page.Next, want)
		}
		if m := page.Items[4].Member; m != qr("files-remote") {
			t.Errorf("member = %v", m)
		}
	})

	t.Run("R-GENERIC-029 pages follow the byte order of the path and the cursor is the last path", func(t *testing.T) {
		_, svc := mergedFixture(t)
		var got []listed
		cq := folderA
		cq.Limit = 2
		var cursors []string
		for range 10 {
			page, err := svc.Children(ctx, everyone, qr("all"), cq)
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, entries(page)...)
			if page.Next == "" {
				break
			}
			cursors = append(cursors, page.Next)
			cq.After = page.Next
		}
		want := []listed{{"sub", "files-local"}, {"w", "path-local"}, {"x", "files-local"}, {"y", "files-local"}, {"z", "files-remote"}}
		if !slices.Equal(got, want) || !slices.Equal(cursors, []string{"a/w", "a/y"}) {
			t.Fatalf("got %v over the cursors %q, want %v", got, cursors, want)
		}
	})

	t.Run("R-GENERIC-029 a caller lists only the members and the entries it may read", func(t *testing.T) {
		_, svc := mergedFixture(t)
		c := caller2(&grants{access: access{allow: true}, hiddenRepos: map[string]bool{"files-remote": true}, hiddenPaths: map[string]bool{"files-local:a/y": true}})
		page, err := svc.Children(ctx, c, qr("all"), folderA)
		if err != nil {
			t.Fatal(err)
		}
		// a/y hidden in the local member is no entry of it; the remote member that holds it is not readable either.
		want := []listed{{"sub", "files-local"}, {"w", "path-local"}, {"x", "files-local"}}
		if got := entries(page); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		c = caller2(&grants{access: access{allow: true}, hiddenPaths: map[string]bool{"files-local:a/y": true}})
		page, err = svc.Children(ctx, c, qr("all"), folderA)
		if err != nil {
			t.Fatal(err)
		}
		if got := entries(page); !slices.Contains(got, listed{"y", "files-remote"}) {
			t.Fatalf("a path the local member hides from the caller comes from the remote member that serves it: %v", got)
		}
		c = caller2(&grants{access: access{allow: true}, hiddenPaths: map[string]bool{"all:a/x": true}})
		if page, err = svc.Children(ctx, c, qr("all"), folderA); err != nil || slices.Contains(entries(page), listed{"x", "files-local"}) {
			t.Fatalf("an entry the virtual repository's grants hide is listed: %v %v", entries(page), err)
		}
	})

	t.Run("R-GENERIC-029 a member that is disabled or holds no such folder adds nothing; a folder no member holds is the 404", func(t *testing.T) {
		st, svc := mergedFixture(t)
		page, err := svc.Children(ctx, everyone, qr("all"), ChildrenQuery{Path: "b", Folders: true, Limit: 100, Strict: true})
		if err != nil || len(page.Items) != 0 || st.asked[2] != 0 || st.asked[1] != 1 {
			t.Fatalf("b/: %v err %v asked %v", entries(page), err, st.asked)
		}
		if _, err := svc.Children(ctx, everyone, qr("all"), ChildrenQuery{Path: "nowhere", Limit: 100}); errs.KindOf(err) != errs.NotFound {
			t.Fatalf("a folder no member holds: %v", err)
		}
		local := member(2, "files-local", "filesfmt", repository.Local)
		local.Disabled = true
		svc.repos.(repos)["all"] = repository.Assemble(member(9, "all", "filesfmt", repository.Virtual), []repository.Repository{local}, nil, 0)
		if _, err := svc.Children(ctx, everyone, qr("all"), folderA); errs.KindOf(err) != errs.NotFound {
			t.Fatalf("the folder only a disabled member holds: %v", err)
		}
	})

	t.Run("R-GENERIC-029 recursive=true merges the members' subtrees alike", func(t *testing.T) {
		_, svc := mergedFixture(t)
		cq := folderA
		cq.Recursive = true
		page, err := svc.Children(ctx, everyone, qr("all"), cq)
		if err != nil {
			t.Fatal(err)
		}
		want := []listed{{"sub", "files-local"}, {"sub/deep", "files-local"}, {"w", "path-local"}, {"x", "files-local"}, {"y", "files-local"}, {"z", "files-remote"}}
		if got := entries(page); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("R-STOR-017 a virtual repository of a format with a protocol of its own lists the items it holds itself", func(t *testing.T) {
		st, svc := mergedFixture(t)
		page, err := svc.Children(ctx, everyone, qr("path-all"), folderA)
		if err != nil {
			t.Fatal(err)
		}
		if got := entries(page); !slices.Equal(got, []listed{{"own", ""}}) || st.asked[3] != 0 {
			t.Fatalf("got %v asked %v", got, st.asked)
		}
	})

	t.Run("R-GENERIC-029 a member's page that ends at the scan limit ends the merged page there, and the cursor names no hidden row", func(t *testing.T) {
		st, svc := mergedFixture(t)
		st.scan = 2
		// The remote member's rows are a/y and a/z; the caller may read neither in it, so its page reads both and ends sealed at a/z.
		st.paths[1] = []string{"a/", "a/b", "a/c", "a/q"}
		st.paths[2] = []string{"a/", "a/a", "a/d"}
		c := caller2(&grants{access: access{allow: true}, hiddenPaths: map[string]bool{"files-remote:a/b": true, "files-remote:a/c": true}})
		cq := ChildrenQuery{Path: "a", Folders: true, Limit: 10, Strict: true}
		var got []listed
		for range 10 {
			page, err := svc.Children(ctx, c, qr("all"), cq)
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, entries(page)...)
			if strings.Contains(page.Next, "a/c") && !strings.HasPrefix(page.Next, memberPosition) {
				t.Fatalf("the cursor names the hidden row: %q", page.Next)
			}
			if page.Next == "" {
				break
			}
			cq.After = page.Next
		}
		want := []listed{{"a", "files-local"}, {"d", "files-local"}, {"q", "files-remote"}, {"w", "path-local"}}
		if !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("R-STOR-017 a forged or foreign cursor is 400 invalid_cursor", func(t *testing.T) {
		_, svc := mergedFixture(t)
		for _, after := range []string{
			memberPosition + "7" + memberPosition + fakeSeal + "7:a/x", // no member of the listing
			memberPosition + "2" + memberPosition + fakeSeal + "1:a/x", // sealed for another member
			"\x00sealed:2:a/x", // a position of one repository's listing
			memberPosition + "2",
		} {
			cq := folderA
			cq.After = after
			if _, err := svc.Children(ctx, everyone, qr("all"), cq); codeOf(err) != errs.CodeInvalidCursor {
				t.Errorf("%q: %v", after, err)
			}
		}
	})
}
