package all

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// versioned is an item store that holds the files of its map, each with the version its row names.
type versioned struct {
	files.Items
	rows map[string]string
}

func (s versioned) Live(_ context.Context, _ items.RepoRef, path string) (items.Item, bool, error) {
	_, ok := s.rows[path]
	return items.Item{ID: 1, Path: path, Kind: items.KindFile}, ok, nil
}

func (s versioned) Usable(_ context.Context, it items.Item) (items.Item, error) { return it, nil }

func (s versioned) RowVersions(_ context.Context, _ items.RepoRef, paths []string) (map[string]string, error) {
	out := maps.Clone(s.rows)
	maps.DeleteFunc(out, func(p, v string) bool { return v == "" || !slices.Contains(paths, p) })
	return out, nil
}

func (s versioned) Children(ctx context.Context, _ items.RepoRef, _ items.ChildrenQuery, visible items.Visibility) (items.ChildrenPage, error) {
	var rows []items.Child
	for _, p := range slices.Sorted(maps.Keys(s.rows)) {
		rows = append(rows, items.Child{Abs: p, Path: p, Kind: items.KindFile})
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

// served is the seam to the formats with a serve check that finds nothing: it asks a host's ports, which the rules do not go by.
type served struct{ *formathost.FilesSeam }

func (served) ServeCheck(context.Context, repository.Repository, items.Item) error { return nil }

// one reads one repository.
type one struct {
	repository.Reader
	repo repository.Repository
}

func (o one) ByName(context.Context, qname.Repo) (repository.Repository, error) { return o.repo, nil }

// reader may read and not manage.
type reader struct{ files.Access }

func (reader) Decide(_ context.Context, c authz.Coordinate) authz.Decision {
	if slices.Contains(c.Actions, authz.Manage) {
		return authz.Decision{Outcome: authz.DenyVisible}
	}
	return authz.Decision{Outcome: authz.Allow}
}

func (reader) PathsAllowed(_ context.Context, _ authz.Coordinate, a authz.Action, paths []string, _ authz.Classifier) ([]bool, error) {
	return slices.Repeat([]bool{a != authz.Manage}, len(paths)), nil
}

func (reader) Index() *authz.Index { return nil }

// TestR_COMPOSER_027_AnArchiveUnderAHashIsDecidedByTheVersionOfItsRow: under /files/ a remote's archive whose address holds a hash in the
// version's place is the file of the version its stored row names: for the delivery rules, for what an examination keeps and for an
// endpoint's rules, as an archive whose address names the version is. A row that names none is refused by each. Milliseconds: the real
// format and seam over a store of four paths.
func TestR_COMPOSER_027_AnArchiveUnderAHashIsDecidedByTheVersionOfItsRow(t *testing.T) {
	token := strings.Repeat("0a", 20)
	hashed := func(digit string) string {
		return "dist/acme/held~dev/h-" + strings.Repeat(digit, 40) + "/" + token + ".zip"
	}
	named, allowed, blocked, unknown := "dist/acme/held/1.0.0/"+token+".zip", hashed("1"), hashed("2"), hashed("3")
	store := versioned{rows: map[string]string{named: "1.0.0", allowed: "dev-feature/a", blocked: "dev-feature/x", unknown: ""}}
	name, err := qname.ParseRepo("web/composer-remote")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := repository.Build(9, 1, name, repository.Remote, "composer", []byte(`{"remote":{"url":"https://upstream.example.org/"}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	version := func(v string) rules.Rule {
		return rules.Rule{Kind: rc.KindVersion, Name: "acme/held", Version: v, Effect: rc.Allow}
	}
	ruled, err := repository.WithRules(plain, rc.OnlyAllowed, []rules.Rule{version("1.0.0"), version("dev-feature/a")}, rules.Canon{})
	if err != nil {
		t.Fatal(err)
	}
	view := hiding("dev-feature/x")
	for _, c := range []struct {
		name string
		repo repository.Repository
		o    files.Options
		// status is the answer for blocked; unknown is a missing file wherever it is decided.
		status int
		// listed says that a listing names every file, whatever a read of it answers.
		listed bool
	}{
		{name: "the delivery rules", repo: ruled, status: http.StatusForbidden, listed: true},
		{name: "an examination", repo: plain, status: http.StatusNotFound, o: files.Options{
			Examined: func(context.Context, []int64) (map[int64]rc.Withheld, error) {
				return map[int64]rc.Withheld{9: rc.NewWithheld([]string{"acme/held"}, map[string][]string{"acme/held": {"dev-feature/x"}},
					func(_, v string) bool { return v == "" || v == "1.0.0" || v == "dev-feature/a" })}, nil
			},
		}},
		{name: "an endpoint's rules", repo: plain, status: http.StatusNotFound, o: files.Options{
			Exposure: func(_ context.Context, _ *authz.Index, _ string, addressed, _ qname.Repo) files.Exposure {
				return files.Exposure{Endpoint: "customers", Addressed: addressed, View: view}
			},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.o.Items, c.o.Repos = store, one{repo: c.repo}
			c.o.Formats = served{formathost.NewFilesSeam(nil, formathost.Deps{Formats: formats.Lookup})}
			svc, err := files.New(c.o)
			if err != nil {
				t.Fatal(err)
			}
			caller := files.Caller{Access: reader{}}
			for path, want := range map[string]int{named: 0, allowed: 0, blocked: c.status, unknown: http.StatusNotFound} {
				_, err := svc.Stat(t.Context(), caller, name, repository.Cleaned{Path: path})
				got := 0
				if e, ok := errs.As(err); ok {
					got = e.Status()
				}
				if got != want {
					t.Errorf("%s (%q): %d %v, want %d", path, store.rows[path], got, err, want)
				}
			}
			page, err := svc.Children(t.Context(), caller, name, files.ChildrenQuery{Recursive: true})
			if err != nil {
				t.Fatal(err)
			}
			var listed []string
			for _, r := range page.Items {
				listed = append(listed, r.Abs)
			}
			want := []string{named, allowed}
			if c.listed {
				want = append(want, blocked, unknown)
			}
			slices.Sort(want)
			if !slices.Equal(listed, want) {
				t.Errorf("listed %v, want %v", listed, want)
			}
		})
	}
}
