package view

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/rowfilter"
)

// TestR_CUR_015_ThePackageViewWithholdsWhatAnExaminationStored: of a remote the caller does not decide, the listing, the search and
// the package pages leave out what a request's examination stored and the rules do not deliver (Q-CUR-283): a repository read whole is
// decided row by row with that factor, one decided with a filter keeps its own factors and gets this one. A package none of whose stored
// versions is delivered goes whole; of another, only the withheld versions, compared without case. Unit, microseconds, the rows
// evaluated by rowfilter's evaluator, which the database's row_readable answers alike.
func TestR_CUR_015_ThePackageViewWithholdsWhatAnExaminationStored(t *testing.T) {
	deliver := func(name, version string) bool { return name == "@acme/b" && version == "0.9.0" }
	w := rc.NewWithheld([]string{"@acme/b", "@acme/typo", "@acme/c"},
		map[string][]string{"@acme/b": {"0.9.0", "1.0.0-RC1"}, "@acme/c": {"2.0.0"}}, deliver).SetContent(func(context.Context) (map[string][]string, error) {
		t.Error("the package view read what no delivered version holds, which it does not show")
		return nil, nil
	})
	own := rowfilter.All().And([]rowfilter.Set{{NameExclude: "^internal-"}})
	sc := Scope{whole: []int64{1, 3}, compiled: []int64{2}, readable: rowfilter.Filter{2: own}}
	sc.withhold(map[int64]rc.Withheld{1: w, 2: w})

	if !slices.Equal(sc.whole, []int64{3}) || !slices.Equal(sc.compiled, []int64{1, 2}) {
		t.Fatalf("whole %v, compiled %v: the repository read whole is decided row by row once something is withheld in it", sc.whole, sc.compiled)
	}
	for _, id := range []int64{1, 2} {
		f := sc.readable[id]
		for _, row := range []struct {
			name, version string
			shown         bool
		}{
			{"@acme/b", "1.0.0-rc1", false}, // the examined version, in another case
			{"@acme/b", "1.0.0-RC1", false},
			{"@acme/b", "0.9.0", true}, // delivered
			{"@acme/b", "", true},      // the package, which a delivered version shows
			{"@acme/c", "2.0.0", false},
			{"@acme/c", "", false}, // a package none of whose stored versions is delivered
			{"left-pad", "1.3.0", true},
		} {
			if got := f.Allows(row.name, row.version); got != row.shown {
				t.Errorf("repository %d: %s %q shown %v, want %v", id, row.name, row.version, got, row.shown)
			}
		}
	}
	if sc.readable[2].Allows("internal-x", "1.0.0") {
		t.Error("the filter's own exclude was lost when the withheld factor was added")
	}
	if !sc.readable[1].Versioned() || !sc.readable[2].Versioned() {
		t.Error("a filter that withholds versions does not say it compares versions: the statements would decide it per package")
	}

	typo := Scope{whole: []int64{1}, readable: rowfilter.Filter{}}
	typo.withhold(map[int64]rc.Withheld{1: rc.NewWithheld([]string{"@acme/typo"}, nil, deliver)})
	if f := typo.readable[1]; f.Allows("@acme/typo", "") || !f.Allows("left-pad", "1.3.0") {
		t.Error("a pending name the repository holds no delivered version of is not held back as a package, or more is")
	}
}

// scopedReader reads the packages of a name prefix, compiled for the statements.
type scopedReader struct {
	allReadable
	prefix string
}

func (r scopedReader) Shape(qname.Repo) authz.ReadShape { return authz.ReadRows }
func (r scopedReader) MayRead(_ qname.Repo, pkg, _ string) bool {
	return strings.HasPrefix(pkg, r.prefix)
}

func (r scopedReader) CompileRows(qname.Repo) (rowfilter.Repo, bool) {
	return rowfilter.All().And([]rowfilter.Set{{NameInclude: "^" + r.prefix}}), true
}

// TestR_CUR_015_ThePagesOfAPackageWithheldWholeHoldNoVersion: the statements that page through the versions of one package (the version
// list, the order of its page, its images) read nothing of a package withheld whole for a caller who does not decide the remote, and
// every version for one who does; another package of the same remote, and the name in another repository, are read whole by both. A
// caller who reads the repository in part is answered alike within that part. Unit, microseconds, no statement runs.
func TestR_CUR_015_ThePagesOfAPackageWithheldWholeHoldNoVersion(t *testing.T) {
	topo := NewTopology([]repository.Repository{repoOf("npm-a", repository.Local), repoOf("npm-remote", repository.Remote)})
	local, remote := idOf(topo, "npm-a"), idOf(topo, "npm-remote")
	s := &Service{examined: func(_ context.Context, ids []int64) (map[int64]rc.Withheld, error) {
		out := map[int64]rc.Withheld{}
		for _, id := range ids {
			out[id] = rc.NewWithheld([]string{"acme-asked"}, nil, func(string, string) bool { return false })
		}
		return out, nil
	}}
	for who, rs := range map[string]authz.ReadScope{"whole": allReadable{}, "in part": scopedReader{prefix: "acme-"}} {
		for _, decides := range []bool{false, true} {
			sc, err := s.Scope(t.Context(), rs, topo, nil, ScopeRequest{Decides: func(int64) bool { return decides }})
			if err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct {
				repo int64
				name string
				want bool
			}{
				{remote, "acme-asked", decides}, {remote, "acme-kit", true}, {remote, "left-pad", who == "whole"}, {local, "acme-asked", true},
			} {
				k := keysetQueryOf(sc, q.PackageViewHoldersRow{RepoID: tc.repo}, tc.name, nil, VersionOrder{})
				if got := k.whole || len(k.allowed) > 0 || string(k.readable) != "{}"; got != tc.want {
					t.Errorf("reads %s, decides %v: %s of %s read %v, want %v", who, decides, tc.name, topo.Name(tc.repo), got, tc.want)
				}
			}
		}
	}
}
