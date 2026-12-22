package pypi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/pypi/index"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// mirrorUpstream is the upstream a pass lends the lister: the index's project list at its URL and the stored pages by path; it records
// every Get.
type mirrorUpstream struct {
	base   *url.URL
	status int
	list   string
	pages  map[string]string
	gets   []string
}

func newMirrorUpstream(list string) *mirrorUpstream {
	u, _ := url.Parse("https://pypi.example.test/simple/")
	return &mirrorUpstream{base: u, status: http.StatusOK, list: list, pages: map[string]string{}}
}

func (u *mirrorUpstream) Base() *url.URL            { b := *u.base; return &b }
func (u *mirrorUpstream) Settings() json.RawMessage { return nil }

func (u *mirrorUpstream) Get(_ context.Context, target *url.URL, accept string, max int64) (*discover.Response, error) {
	u.gets = append(u.gets, target.String()+" "+strings.SplitN(accept, ",", 2)[0])
	if target.String() != u.base.String() || max != MaxListBytes {
		return &discover.Response{Status: http.StatusNotFound}, nil
	}
	return &discover.Response{Status: u.status, Header: http.Header{}, Body: []byte(u.list)}, nil
}

func (u *mirrorUpstream) Document(_ context.Context, path, _ string) ([]byte, bool, error) {
	doc, ok := u.pages[path]
	return []byte(doc), ok, nil
}

func (u *mirrorUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, errors.New("a plan reads no artifact")
}

// scopeOf is a scope of include patterns whose check admits a name a pattern names or whose literal prefix it starts with, in lower case,
// as the engine's does for these.
func scopeOf(include ...string) discover.Scope {
	return discover.Scope{Include: include, Admits: func(n string) bool {
		for _, p := range include {
			prefix, wildcard := discover.LiteralPrefix(p)
			if prefix = strings.ToLower(prefix); n == prefix || wildcard && strings.HasPrefix(n, prefix) {
				return true
			}
		}
		return false
	}}
}

// The same list in both forms: spellings PEP 503 folds to one name, a name PEP 508 refuses, and names the scope s* and d* refuses.
const (
	listJSON = `{"meta":{"api-version":"1.4","_last-serial":1},"projects":[{"name":"Six"},{"name":"requests"},{"name":"six"},
{"name":"Django"},{"name":"setup_tools.x"},{"name":"-bad-"},{"name":"sampleproject"}]}`
	listHTML = `<!DOCTYPE html><html><head><meta name="pypi:repository-version" content="1.4"></head><body>
<a href="/simple/six/">Six</a><a href="/simple/requests/">requests</a><a href="/simple/six/">six</a><a href="/simple/django/">Django</a>
<a href="/simple/setup-tools-x/">setup_tools.x</a><a href="/simple/bad/">-bad-</a><a href="/simple/sampleproject/"></a></body></html>`
)

// TestR_PYPI_016_TheListIsReadWithinItsBoundAndPagedByTheScope: a listing reads the index URL's list once a page, JSON asked first and
// at most 128 MiB, in either form, and returns the names the scope admits, normalized, once, sorted, at most Limit a page after its
// cursor; a scope of exact names reads no list; a list the index does not have is the method unavailable, and a body that is no list,
// or one of an API version above 1, fails. Lists of seven names; milliseconds.
func TestR_PYPI_016_TheListIsReadWithinItsBoundAndPagedByTheScope(t *testing.T) {
	ctx := context.Background()
	ra := remoteAdapter{}
	want := []string{"django", "sampleproject", "setup-tools-x", "six"}
	for form, list := range map[string]string{"JSON": listJSON, "HTML": listHTML} {
		t.Run("a list in "+form+" paged two names at a time", func(t *testing.T) {
			u := newMirrorUpstream(list)
			rq := discover.PageRequest{Method: discover.MethodListing, Kind: discover.PassFull, Scope: scopeOf("s*", "d*"), Limit: 2}
			var got []string
			for range 3 {
				pg, err := ra.MirrorNames(ctx, u, rq)
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, pg.Names...)
				if pg.Done {
					break
				}
				rq.Cursor = pg.Cursor
			}
			if !slices.Equal(got, want) {
				t.Errorf("the pages named %v, want %v", got, want)
			}
			if len(u.gets) != 2 || u.gets[0] != "https://pypi.example.test/simple/ "+index.MediaJSON {
				t.Errorf("the list was asked %v, want twice at the index URL, JSON first", u.gets)
			}
		})
	}

	t.Run("a scope of exact names reads no list", func(t *testing.T) {
		u := newMirrorUpstream(listJSON)
		pg, err := ra.MirrorNames(ctx, u, discover.PageRequest{Method: discover.MethodListing, Scope: scopeOf("six", "Django")})
		if err != nil || !pg.Done || len(pg.Names) != 0 || len(u.gets) != 0 {
			t.Errorf("the page %+v %v after %d requests, want done and none", pg, err, len(u.gets))
		}
		pg, err = ra.MirrorNames(ctx, u, discover.PageRequest{Method: discover.MethodNames, Scope: scopeOf("six", "Django", "Six", "s*", "Zope.Interface")})
		if err != nil || !pg.Done || !slices.Equal(pg.Names, []string{"django", "six"}) {
			t.Errorf("the method names gave %+v %v, want django and six (zope-interface is not admitted)", pg, err)
		}
	})

	t.Run("what is refused", func(t *testing.T) {
		rq := discover.PageRequest{Method: discover.MethodListing, Scope: scopeOf("s*")}
		u := newMirrorUpstream(listJSON)
		u.status = http.StatusNotFound
		if _, err := ra.MirrorNames(ctx, u, rq); !errors.Is(err, discover.ErrMethodUnavailable) {
			t.Errorf("a list answered 404: %v, want the method unavailable", err)
		}
		u.status = http.StatusBadGateway
		if _, err := ra.MirrorNames(ctx, u, rq); err == nil {
			t.Error("a list answered 502 is read")
		}
		refused := []string{
			`{"meta":{"api-version":"2.0"},"projects":[{"name":"six"}]}`,
			`{"meta":{"api-version":"1.0"}}`,
			`not a list`,
			`<html><head><meta name="pypi:repository-version" content="2.0"></head><body><a href="/simple/six/">six</a></body></html>`,
		}
		for _, body := range refused {
			if _, err := ra.MirrorNames(ctx, newMirrorUpstream(body), rq); err == nil {
				t.Errorf("%q is read as a list", body)
			}
		}
		if _, err := ra.MirrorNames(ctx, newMirrorUpstream(listJSON), discover.PageRequest{Method: discover.MethodListing, Scope: scopeOf("s*"), Cursor: []byte(`[1]`)}); err == nil {
			t.Error("a cursor the format did not write is read")
		}
		if _, err := ra.MirrorNames(ctx, newMirrorUpstream(listJSON), discover.PageRequest{Method: discover.MethodFeed, Scope: scopeOf("s*")}); !errors.Is(err, discover.ErrMethodUnavailable) {
			t.Errorf("a feed: %v, want the method unavailable", err)
		}
		if m, _ := ra.MirrorMethods(ctx, newMirrorUpstream(listJSON)); !slices.Equal(m, []discover.Method{discover.MethodListing, discover.MethodNames}) {
			t.Errorf("the methods are %v", m)
		}
	})
}

// TestR_PYPI_016_ThePlanOfAProjectIsItsPagesFiles: the plan of a project is every wheel and sdist its page lists, a yanked one included,
// newest version first by PEP 440 (none marked a pre-release: the engine marks it, Q-ARCH-1509), each with the page's size, and after a wheel its core metadata where the page
// announces it with a SHA-256, of unknown size; an sdist's announcement, one without a digest, an egg and another project's file are no
// item; a project the upstream does not have, or a name that is none, is an empty plan. One page of seven entries; milliseconds.
func TestR_PYPI_016_ThePlanOfAProjectIsItsPagesFiles(t *testing.T) {
	ctx := context.Background()
	ra := remoteAdapter{}
	file := func(name string, size int, extra string) string {
		return `{"filename":"` + name + `","url":"https://files.example.test/x/` + name + `","hashes":{"sha256":"` + strings.Repeat("ab", 32) +
			`"},"size":` + strings.Repeat("1", size) + extra + `}`
	}
	u := newMirrorUpstream("")
	u.pages["simple/six"] = `{"meta":{"api-version":"1.4"},"name":"six","files":[` + strings.Join([]string{
		file("six-1.9.0.tar.gz", 1, `,"core-metadata":{"sha256":"`+strings.Repeat("ef", 32)+`"}`),
		file("six-1.9.0-py3-none-any.whl", 2, `,"core-metadata":{"sha256":"`+strings.Repeat("cd", 32)+`"}`),
		file("six-1.10.0-py3-none-any.whl", 3, `,"yanked":"a broken build","core-metadata":true`),
		file("six-2.0rc1.tar.gz", 1, ""),
		file("six-1.8-py2.7.egg", 1, ""),
		file("other-1.0.tar.gz", 1, ""),
		file("six-1.10.tar.gz", 2, ""),
	}, ",") + `]}`

	plan, err := ra.MirrorPlan(ctx, u, "Six")
	if err != nil {
		t.Fatal(err)
	}
	want := []discover.Item{
		{Version: "2rc1", Path: "packages/six/six-2.0rc1.tar.gz", Size: 1},
		{Version: "1.10", Path: "packages/six/six-1.10.0-py3-none-any.whl", Size: 111},
		{Version: "1.10", Path: "packages/six/six-1.10.tar.gz", Size: 11},
		{Version: "1.9", Path: "packages/six/six-1.9.0.tar.gz", Size: 1},
		{Version: "1.9", Path: "packages/six/six-1.9.0-py3-none-any.whl", Size: 11},
		{Version: "1.9", Path: "packages/six/six-1.9.0-py3-none-any.whl.metadata"},
	}
	if plan.Name != "six" || !slices.Equal(plan.Items, want) || len(plan.Skipped) != 0 {
		t.Errorf("the plan is %s %+v, want six %+v", plan.Name, plan.Items, want)
	}
	for _, name := range []string{"absent", "-bad-"} {
		if plan, err := ra.MirrorPlan(ctx, u, name); err != nil || len(plan.Items) != 0 {
			t.Errorf("the plan of %s: %+v %v, want empty", name, plan, err)
		}
	}
	if len(u.gets) != 0 {
		t.Errorf("a plan sent %v, want its page through the remote alone", u.gets)
	}
}
