package formathost

import (
	"context"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/properties"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// decidedItems is an item store that spools nothing, holds one file to link and keeps what was committed.
type decidedItems struct {
	ItemOps
	commits []items.CommitSpec
}

func (*decidedItems) Spool(context.Context, io.Reader, items.IngestOptions) (*items.Spooled, error) {
	return blob.Hashed(blob.Digests{Size: 1}), nil
}

func (*decidedItems) Live(_ context.Context, _ items.RepoRef, path string) (items.Item, bool, error) {
	return items.Item{ID: 5, Path: path, Kind: items.KindFile, Size: 1, ContentStatus: "ok"}, true, nil
}

func (s *decidedItems) Commit(ctx context.Context, spec items.CommitSpec) (items.CommitResult, error) {
	s.commits = append(s.commits, spec)
	return items.CommitResult{Created: true}, spec.Extra(ctx, nil, items.Ref{})
}

func (s *decidedItems) CommitLinked(ctx context.Context, spec items.CommitSpec, _ blob.Digests) (items.CommitResult, error) {
	return s.Commit(ctx, spec)
}

// packageDecider allows every deploy, and annotate on the repository and on the packages of annotate alone.
type packageDecider struct {
	fakeDecider
	annotate []string
}

func (d *packageDecider) DecideOn(_ context.Context, _ *authz.Index, _ authz.Subject, c authz.Coordinate) authz.Decision {
	if slices.Contains(c.Actions, authz.Annotate) && c.Package != "" && !slices.Contains(d.annotate, c.Package) {
		return authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonNoGrant, Missing: authz.Annotate}
	}
	return authz.Decision{Outcome: authz.Allow}
}

func newDecidedHost(t *testing.T, d authz.Decider) (*Host, *decidedItems) {
	t.Helper()
	its := &decidedItems{}
	own := repository.Repository{ID: "42", Name: qr("key"), Class: repository.Local, Format: "probe"}
	h, err := New(Options{
		Runner: openRunner{}, Decider: d, Items: its, Packages: mustPackages(t),
		Repos: linkRepos{by: map[qname.Repo]repository.Repository{own.Name: own}},
		Deps:  Deps{Formats: func(string) (formats.Format, bool) { return namedFormat{}, true }},
	})
	if err != nil {
		t.Fatal(err)
	}
	return h, its
}

// TestR_AUTHZ_015_AFormatStoresOnlyWhatItAskedToWrite: a commit and a link store a file only where the request holds an allowed deploy
// decision on its path or its package, each companion as well, and any other write needs an allowed write decision of the request on its
// repository; without one the format is at fault, the answer is an internal error and nothing is stored. Unit, in memory, bytes, under a
// millisecond a case.
func TestR_AUTHZ_015_AFormatStoresOnlyWhatItAskedToWrite(t *testing.T) {
	ctx := context.Background()
	on := func(pkg, path string, a ...formats.Action) formats.Target {
		return formats.Target{Package: pkg, Path: path, Actions: a}
	}
	const deploy, annotate = formats.ActionDeploy, formats.ActionAnnotate
	for _, tc := range []struct {
		name      string
		asked     []formats.Target
		elsewhere bool // the decisions were made on another repository, as for a virtual's member
		path      string
		companion string
		stored    bool
	}{
		{name: "no decision", path: "a/x"},
		{name: "annotate alone", asked: []formats.Target{on("a", "a/x", annotate)}, path: "a/x"},
		{name: "delete of the very path", asked: []formats.Target{on("a", "a/x", formats.ActionDelete)}, path: "a/x"},
		{name: "deploy on another package", asked: []formats.Target{on("b", "b/x", deploy)}, path: "a/x"},
		{name: "deploy on the repository, a path without a package", asked: []formats.Target{on("", "", deploy)}, path: "loose.txt"},
		{name: "deploy on the path in another repository", asked: []formats.Target{on("a", "a/x", deploy)}, elsewhere: true, path: "a/x"},
		{name: "a companion of another package", asked: []formats.Target{on("a", "a/x", deploy)}, path: "a/x", companion: "b/x"},
		{name: "deploy on the path", asked: []formats.Target{on("", "loose.txt", deploy)}, path: "loose.txt", stored: true},
		{name: "deploy on another file of the package", asked: []formats.Target{on("a", "a/doc", deploy)}, path: "a/x", stored: true},
		{name: "a companion of the package", asked: []formats.Target{on("a", "a/x", deploy)}, path: "a/x", companion: "a/x.sig", stored: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prepared := func() (*Host, *decidedItems, *formats.Request) {
				h, its := newDecidedHost(t, &packageDecider{annotate: []string{"a"}})
				rq := testRequest(formats.Upload)
				at := *rq
				if tc.elsewhere {
					at.Repo = &repository.Repository{ID: "43", Name: qr("other"), Class: repository.Local, Format: "probe"}
				}
				for _, a := range tc.asked {
					if err := h.Authorize(ctx, &at, a); err != nil {
						t.Fatal(err)
					}
				}
				return h, its, rq
			}
			check := func(what string, its *decidedItems, err error) {
				t.Helper()
				if tc.stored && (err != nil || len(its.commits) != 1) {
					t.Errorf("%s: %v, %d stored; want the file stored", what, err, len(its.commits))
				}
				if !tc.stored && (errs.KindOf(err) != errs.Internal || len(its.commits) != 0) {
					t.Errorf("%s: %v, %d stored; want an internal error and nothing stored", what, err, len(its.commits))
				}
			}
			c := formats.Commit{Path: formats.Path{Path: tc.path}}
			if tc.companion == "" {
				h, its, rq := prepared()
				_, err := h.Ingest().Link(ctx, rq, formats.SourceRef{Repo: qr("key"), Path: "a/held"}, c)
				check("the link", its, err)
			} else {
				c.Companions = []formats.Companion{{Path: formats.Path{Path: tc.companion}, Spooled: &spooled{}}}
			}
			h, its, rq := prepared()
			_, err := h.Ingest().Commit(ctx, rq, &spooled{}, c)
			check("the commit", its, err)
		})
	}
	for _, tc := range []struct {
		name  string
		asked []formats.Target
		runs  bool
	}{
		{"no decision", nil, false},
		{"annotate alone", []formats.Target{on("a", "a/x", annotate)}, false},
		{"a delete", []formats.Target{on("a", "a/x", formats.ActionDelete)}, true},
	} {
		t.Run("a write transaction after "+tc.name, func(t *testing.T) {
			h, _ := newDecidedHost(t, &packageDecider{annotate: []string{"a"}})
			opened := &countingRunner{}
			h.o.Runner = opened
			rq := testRequest(formats.Admin)
			for _, a := range tc.asked {
				if err := h.Authorize(ctx, rq, a); err != nil {
					t.Fatal(err)
				}
			}
			err := h.Write(ctx, rq, func(formats.Tx, formats.PackageWriter) error { return nil })
			if (opened.n == 1) != tc.runs || (err == nil) != tc.runs || !tc.runs && errs.KindOf(err) != errs.Internal {
				t.Errorf("err = %v, %d transactions opened", err, opened.n)
			}
		})
	}
}

// TestR_STOR_009_PropertiesNeedAnnotateOnThePackageStored: a format that reads the body before it knows the package decides annotate for
// the properties on the package and path it stores, not on the repository alone: 403 and nothing stored where the caller's annotate is
// another package's; else the transaction records the decision on the stored file and none on the repository, also for a file that the
// decision on another file of the package covers. The same for a link. Unit, in memory, bytes, under a millisecond a case.
func TestR_STOR_009_PropertiesNeedAnnotateOnThePackageStored(t *testing.T) {
	ctx := context.Background()
	stores := map[string]func(*Host, *formats.Request, formats.Spooled, formats.Commit) error{
		"a commit": func(h *Host, rq *formats.Request, sp formats.Spooled, c formats.Commit) error {
			_, err := h.Ingest().Commit(ctx, rq, sp, c)
			return err
		},
		"a link": func(h *Host, rq *formats.Request, _ formats.Spooled, c formats.Commit) error {
			_, err := h.Ingest().Link(ctx, rq, formats.SourceRef{Repo: qr("key"), Path: "a/held"}, c)
			return err
		},
	}
	for name, store := range stores {
		for _, pkg := range []string{"a", "b"} {
			t.Run(name+" of package "+pkg, func(t *testing.T) {
				d := &packageDecider{annotate: []string{"a"}}
				h, its := newDecidedHost(t, d)
				rq := testRequest(formats.Upload)
				rq.Header.Set(properties.HeaderName, `team="core"`)
				sp, err := h.Ingest().Spool(ctx, rq, http.NoBody, formats.IngestOptions{})
				if err != nil {
					t.Fatalf("the first decision, on the repository, refuses: %v", err)
				}
				if err := h.Authorize(ctx, rq, formats.Target{Package: pkg, Path: pkg + "/doc", Actions: []formats.Action{formats.ActionDeploy}}); err != nil {
					t.Fatal(err)
				}
				err = store(h, rq, sp, formats.Commit{Path: formats.Path{Path: pkg + "/x"}})
				if pkg == "b" {
					if errs.KindOf(err) != errs.Forbidden || len(its.commits) != 0 {
						t.Fatalf("err = %v, %d stored; want 403 and nothing stored", err, len(its.commits))
					}
					return
				}
				if err != nil || len(its.commits) != 1 || !slices.Equal(its.commits[0].Properties["team"], []string{"core"}) {
					t.Fatalf("err = %v, stored %+v", err, its.commits)
				}
				var annotated []string
				for _, c := range d.recorded {
					if slices.Contains(c.Actions, authz.Annotate) {
						annotated = append(annotated, c.Package+" "+c.Version+" "+c.Path)
					}
				}
				if !slices.Equal(annotated, []string{"a 1.0.0 a/x"}) {
					t.Errorf("the transaction records annotate on %q", annotated)
				}
			})
		}
	}
}
