package files

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/items"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
)

// scopedSeam classifies "@<scope>/<name>/-/<name>-<version>.tgz" into the package "@<scope>/<name>" and its version, a path below
// "@<scope>/<name>/" into the package, and the folder "@<scope>" into none, as npm's paths are.
type scopedSeam struct{ packageSeam }

func (s *scopedSeam) Classify(_ repository.Repository, p repository.Cleaned) PathClass {
	parts := strings.SplitN(p.Path, "/", 3)
	if len(parts) < 2 {
		return PathClass{Kind: authz.KindArtifact, ByName: true}
	}
	pc := PathClass{Kind: authz.KindArtifact, ByName: true, Package: parts[0] + "/" + parts[1]}
	if len(parts) == 3 {
		if file, ok := strings.CutPrefix(parts[2], "-/"+parts[1]+"-"); ok {
			pc.Version = strings.TrimSuffix(file, ".tgz")
		}
	}
	return pc
}

// subtree is an item store whose listings answer the files given, each asked of the visibility the caller handed it.
type subtree struct {
	store
	files []string
}

func (s *subtree) Children(ctx context.Context, _ items.RepoRef, cq items.ChildrenQuery, visible items.Visibility) (items.ChildrenPage, error) {
	var rows []items.Child
	for _, f := range s.files {
		if cq.Path == "" || strings.HasPrefix(f, cq.Path+"/") {
			rows = append(rows, items.Child{Abs: f, Path: f, Kind: items.KindFile})
		}
	}
	ok, err := visible(ctx, rows)
	if err != nil {
		return items.ChildrenPage{}, err
	}
	var page items.ChildrenPage
	for i, r := range rows {
		if ok[i] {
			page.Items = append(page.Items, r)
		}
	}
	return page, nil
}

// manager answers manage as decides says, and allows every read.
type manager struct {
	*access
	decides bool
}

func (m *manager) Decide(ctx context.Context, c authz.Coordinate) authz.Decision {
	if slices.Contains(c.Actions, authz.Manage) && !m.decides {
		return authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonNoGrant}
	}
	return m.access.Decide(ctx, c)
}

// TestR_CUR_015_TheFilesViewWithholdsWhatAnExaminationStored: of a remote, a caller who may not decide its requests is not listed what
// a request's examination stored and the rules do not deliver (Q-CUR-283): the version's file, the folders of a package withheld whole,
// and the scope's folder that holds nothing else; a delivered version and a folder that holds one stay. A decider and a system subject
// are listed everything. Unit, microseconds, an item store of four paths.
func TestR_CUR_015_TheFilesViewWithholdsWhatAnExaminationStored(t *testing.T) {
	withheld := func(context.Context, []int64) (map[int64]rc.Withheld, error) {
		w := rc.NewWithheld([]string{"@acme/b", "@corp/c"}, map[string][]string{"@acme/b": {"1.0.0"}, "@corp/c": {"0.9.0", "1.0.0"}},
			func(name, version string) bool { return name == "@corp/c" && version == "0.9.0" })
		w.AddPaths("@acme/b", "1.0.0", []string{"@acme/b/-/b-1.0.0.tgz"})
		w.AddPaths("@corp/c", "1.0.0", []string{"@corp/c/-/c-1.0.0.tgz"})
		return map[int64]rc.Withheld{9: w}, nil
	}
	st := &subtree{files: []string{"@acme/b/-/b-1.0.0.tgz", "@corp/c/-/c-0.9.0.tgz", "@corp/c/-/c-1.0.0.tgz", "left-pad/-/left-pad-1.3.0.tgz"}}
	remote := repository.Repository{ID: "9", Name: qr("npm-remote"), Class: repository.Remote, Format: "pkgfmt"}
	svc, err := New(Options{Items: st, Formats: &scopedSeam{}, Repos: repos{"npm-remote": remote}, Examined: withheld})
	if err != nil {
		t.Fatal(err)
	}
	entries := []items.Child{
		{Abs: "@acme", Kind: items.KindFolder},
		{Abs: "@acme/b", Kind: items.KindFolder},
		{Abs: "@acme/b/-/b-1.0.0.tgz", Kind: items.KindFile},
		{Abs: "@corp", Kind: items.KindFolder},
		{Abs: "@corp/c", Kind: items.KindFolder},
		{Abs: "@corp/c/-/c-0.9.0.tgz", Kind: items.KindFile},
		{Abs: "@corp/c/-/c-1.0.0.tgz", Kind: items.KindFile},
		{Abs: "left-pad/-/left-pad-1.3.0.tgz", Kind: items.KindFile},
	}
	reader := []bool{false, false, false, true, true, true, false, true}
	for _, tc := range []struct {
		name string
		c    Caller
		want []bool
	}{
		{"a reader who may not decide", caller2(&manager{access: &access{allow: true}}), reader},
		{"a decider", caller2(&manager{access: &access{allow: true}, decides: true}), []bool{true, true, true, true, true, true, true, true}},
		{"a system subject", Caller{Access: &manager{access: &access{allow: true}}, Subject: authz.Subject{Kind: "system"}}, []bool{true, true, true, true, true, true, true, true}},
	} {
		t.Run("R-CUR-015 "+tc.name, func(t *testing.T) {
			got, err := svc.visibleRows(context.Background(), tc.c, remote, remote.Name, false, entries)
			if err != nil {
				t.Fatal(err)
			}
			for i, e := range entries {
				if got[i] != tc.want[i] {
					t.Errorf("%s listed %v, want %v", e.Abs, got[i], tc.want[i])
				}
			}
		})
	}

	t.Run("R-CUR-015 a read of a withheld path is a read of nothing", func(t *testing.T) {
		c := caller2(&manager{access: &access{allow: true}})
		for path, want := range map[string]bool{"@acme/b/-/b-1.0.0.tgz": true, "@acme": true, "@corp/c/-/c-0.9.0.tgz": false, "": false} {
			hidden, err := svc.hidesFor(context.Background(), c, remote, path, !strings.HasSuffix(path, ".tgz"))
			if err != nil || hidden != want {
				t.Errorf("%q hidden %v (%v), want %v", path, hidden, err, want)
			}
		}
	})
}
