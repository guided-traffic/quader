package vsx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// cannedUpstream answers Get by the URL the format sends and Document by path; every other address is 404. It holds the pass's version
// bounds, delivery rule and settings.
type cannedUpstream struct {
	base        *url.URL
	answers     map[string]*discover.Response
	docs        map[string][]byte
	settings    json.RawMessage
	maxVersions int
	pre         bool
	refused     string
	asked       []string
}

var (
	_ discover.Upstream   = (*cannedUpstream)(nil)
	_ discover.Bounded    = (*cannedUpstream)(nil)
	_ discover.Delivering = (*cannedUpstream)(nil)
)

func (u *cannedUpstream) Base() *url.URL            { return u.base }
func (u *cannedUpstream) Settings() json.RawMessage { return u.settings }

func (u *cannedUpstream) Get(_ context.Context, target *url.URL, _ string, _ int64) (*discover.Response, error) {
	u.asked = append(u.asked, target.String())
	if a, ok := u.answers[target.String()]; ok {
		return a, nil
	}
	return &discover.Response{Status: http.StatusNotFound, Header: http.Header{}}, nil
}

func (u *cannedUpstream) Document(_ context.Context, path, _ string) ([]byte, bool, error) {
	u.asked = append(u.asked, path)
	d, ok := u.docs[path]
	return d, ok, nil
}

func (u *cannedUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, nil
}

func (u *cannedUpstream) VersionBounds() discover.Bounds {
	return discover.Bounds{MaxVersions: u.maxVersions, IncludePrereleases: u.pre, Prerelease: discover.PrereleaseRule{Declared: true, Number: viewAdapter{}.Prerelease}}
}

func (u *cannedUpstream) Delivers(_, v string) bool { return v != u.refused }

const catalogueBase = "https://open-vsx.example.com/"

// at is a version's spec and when the upstream says it was published.
type at struct {
	spec      vsxtest.Spec
	published string
}

// newCanned is an upstream with the extension acme.tool, whose versions are the specs given, each published when its name says.
func newCanned(t *testing.T, specs []at) *cannedUpstream {
	t.Helper()
	base, _ := url.Parse(catalogueBase)
	u := &cannedUpstream{base: base, answers: map[string]*discover.Response{}, docs: map[string][]byte{}, pre: true}
	e := extension{ns: "acme", name: "tool"}
	var objects []map[string]any
	for _, v := range specs {
		objects = append(objects, vsxtest.Object(catalogueBase, v.spec, nil, v.published))
	}
	if len(objects) > 0 {
		u.docs[e.document()] = vsxtest.Document(objects[0])
		u.docs[e.page(0)] = vsxtest.Page(0, len(objects), objects...)
	}
	return u
}

// searchAnswer is an answer of api/-/search whose hits are the IDs given, of total in all.
func searchAnswerOf(total int, ids ...string) *discover.Response {
	hits := []map[string]any{}
	for _, id := range ids {
		ns, name, _ := cutID(id)
		hits = append(hits, map[string]any{"namespace": ns, "name": name, "version": "1.0.0", "timestamp": "2026-01-02T03:04:05Z"})
	}
	body, _ := json.Marshal(map[string]any{"offset": 0, "totalSize": total, "extensions": hits})
	return &discover.Response{Status: http.StatusOK, Header: http.Header{}, Body: body}
}

func cutID(id string) (string, string, bool) {
	for i := range id {
		if id[i] == '.' {
			return id[:i], id[i+1:], true
		}
	}
	return id, "", false
}

// TestR_VSX_018_TheSearchPinsTheExactIDAndTellsTheSizes: the search asks api/-/search's first page of 50 and answers an extension the
// text names by its exact ID first, from its document where the page does not name it; a registry without the route is unavailable;
// the lookup's versions carry the sum of their platforms' downloadSizes. Unit, a fake upstream, answers of a few hundred bytes.
func TestR_VSX_018_TheSearchPinsTheExactIDAndTellsTheSizes(t *testing.T) {
	ctx := context.Background()
	u := newCanned(t, []at{
		{vsxtest.Spec{Namespace: "acme", Name: "tool", Version: "1.0.0"}, "2026-01-01T00:00:00Z"},
		{vsxtest.Spec{Namespace: "acme", Name: "tool", Version: "1.1.0"}, "2026-02-01T00:00:00Z"},
		{vsxtest.Spec{Namespace: "acme", Name: "tool", Version: "1.1.0", Platform: "linux-x64"}, "2026-02-01T00:00:00Z"},
	})
	u.answers[catalogueBase+"api/-/search?includeAllVersions=false&offset=0&query=acme.tool&size=50"] = searchAnswerOf(2, "other.tool", "acme.helper")

	page, err := remoteAdapter{}.Search(ctx, u, discover.SearchQuery{Text: "acme.tool", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, h := range page.Hits {
		got = append(got, h.Name)
	}
	if want := []string{"acme.tool", "other.tool", "acme.helper"}; !slices.Equal(got, want) || page.Total != 3 || !page.Done {
		t.Fatalf("hits %v, total %d, done %v; want %v, 3, done", got, page.Total, page.Done, want)
	}

	if _, err := (remoteAdapter{}).Search(ctx, u, discover.SearchQuery{Text: "nothing"}); !errors.As(err, new(*discover.UnavailableError)) {
		t.Fatalf("a registry without api/-/search answers %v, want an UnavailableError", err)
	}

	info, err := remoteAdapter{}.Package(ctx, u, "acme.tool", discover.VersionsRequest{Limit: 10})
	if err != nil || len(info.Versions) != 2 {
		t.Fatalf("lookup %+v, %v", info, err)
	}
	one := int64(len(vsxtest.VSIX(vsxtest.Spec{Namespace: "acme", Name: "tool", Version: "1.0.0"})))
	if info.Versions[0].Version != "1.1.0" || info.Versions[0].Size <= one || info.Versions[1].Size != one {
		t.Fatalf("versions %+v, want 1.1.0 with two platforms' sizes, then 1.0.0 with %d", info.Versions, one)
	}
}

// TestR_VSX_018_TheMirrorNamesLiteralIDsThenThePatternsSearch: a pass names the literal IDs first, sorted, then expands each pattern
// with a wildcard by the upstream's search of its prefix, page by page, the scope checking every ID, and stops at maxMirrorSearched hits
// with a note; a registry without the search ends the patterns with a note. Unit, a fake upstream.
func TestR_VSX_018_TheMirrorNamesLiteralIDsThenThePatternsSearch(t *testing.T) {
	ctx := context.Background()
	base, _ := url.Parse(catalogueBase)
	u := &cannedUpstream{base: base, answers: map[string]*discover.Response{
		catalogueBase + "api/-/search?includeAllVersions=false&offset=0&query=redhat&size=2": searchAnswerOf(3, "redhat.java", "other.redhat-theme"),
		catalogueBase + "api/-/search?includeAllVersions=false&offset=2&query=redhat&size=2": searchAnswerOf(3, "redhat.vscode-yaml"),
	}}
	scope := discover.Scope{
		Include: []string{"zeta.one", "redhat.*", "Alpha.Two"},
		Admits:  func(id string) bool { return id != "other.redhat-theme" },
	}
	rq := discover.PageRequest{Method: discover.MethodNames, Scope: scope, Limit: 2}
	var names []string
	for i := 0; i < 10; i++ {
		page, err := remoteAdapter{}.MirrorNames(ctx, u, rq)
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, page.Names...)
		if page.Done {
			if page.Truncated {
				t.Fatalf("a pass within the bound is truncated: %q", page.Note)
			}
			break
		}
		rq.Cursor = page.Cursor
	}
	if want := []string{"alpha.two", "zeta.one", "redhat.java", "redhat.vscode-yaml"}; !slices.Equal(names, want) {
		t.Fatalf("names %v, want %v", names, want)
	}

	bounded, _ := json.Marshal(mirrorCursor{Searching: true, Pattern: 1, Searched: maxMirrorSearched})
	page, err := remoteAdapter{}.MirrorNames(ctx, u, discover.PageRequest{Method: discover.MethodNames, Scope: scope, Cursor: bounded})
	if err != nil || !page.Done || !page.Truncated || page.Note == "" {
		t.Fatalf("past the bound: %+v, %v; want done, truncated, a note", page, err)
	}

	none := &cannedUpstream{base: base}
	start, _ := json.Marshal(mirrorCursor{Searching: true, Pattern: 1})
	page, err = remoteAdapter{}.MirrorNames(ctx, none, discover.PageRequest{Method: discover.MethodNames, Scope: scope, Cursor: start})
	if err != nil || !page.Done || !page.Truncated || page.Note == "" {
		t.Fatalf("without a search: %+v, %v; want done, truncated, a note", page, err)
	}

	if _, err := (remoteAdapter{}).MirrorNames(ctx, u, discover.PageRequest{Method: discover.MethodListing}); !errors.Is(err, discover.ErrMethodUnavailable) {
		t.Fatalf("the listing answers %v, want ErrMethodUnavailable", err)
	}
}

// TestR_VSX_018_ThePlanIsTheNewestDeliveredVersionOfEveryPlatform: the plan holds the newest version the delivery rules, the pre-release
// bound (by the upstream's flag or by the number, the bounds' answer, Q-REPO-730) and the release age let through, the .vsix of each of its platforms with its size; maxVersionsPerPackage 2 widens it to two
// versions. Unit, a fake upstream.
func TestR_VSX_018_ThePlanIsTheNewestDeliveredVersionOfEveryPlatform(t *testing.T) {
	ctx := context.Background()
	old := time.Now().Add(-30 * day).UTC().Format(time.RFC3339)
	fresh := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	u := newCanned(t, []at{
		{vsxtest.Spec{Namespace: "acme", Name: "tool", Version: "1.0.0"}, old},
		{vsxtest.Spec{Namespace: "acme", Name: "tool", Version: "1.1.0"}, old},
		{vsxtest.Spec{Namespace: "acme", Name: "tool", Version: "1.1.0", Platform: "linux-x64"}, old},
		{vsxtest.Spec{Namespace: "acme", Name: "tool", Version: "1.2.0"}, old},                   // refused by the rules
		{vsxtest.Spec{Namespace: "acme", Name: "tool", Version: "1.3.0", PreRelease: true}, old}, // a pre-release
		{vsxtest.Spec{Namespace: "acme", Name: "tool", Version: "1.3.5-beta.1"}, old},            // a pre-release by its number alone
		{vsxtest.Spec{Namespace: "acme", Name: "tool", Version: "1.4.0"}, fresh},                 // held back by the release age of 7 days
		{vsxtest.Spec{Namespace: "acme", Name: "tool", Version: "1.4.0", Platform: "win32-x64"}, fresh},
		{vsxtest.Spec{Namespace: "acme", Name: "tool", Version: "1.0.0", Platform: "darwin-arm64"}, old},
	})
	u.refused, u.pre = "1.2.0", false

	plan, err := remoteAdapter{}.MirrorPlan(ctx, u, "acme.tool")
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, it := range plan.Items {
		if it.Version != "1.1.0" || it.Size <= 0 {
			t.Fatalf("item %+v, want 1.1.0 with a size", it)
		}
		paths = append(paths, it.Path)
	}
	if len(paths) != 2 {
		t.Fatalf("plan %v, want 1.1.0's two platforms", paths)
	}

	u.maxVersions, u.settings = 2, json.RawMessage(`{"minimumReleaseAge":0}`)
	plan, err = remoteAdapter{}.MirrorPlan(ctx, u, "acme.tool")
	if err != nil {
		t.Fatal(err)
	}
	var versions []string
	for _, it := range plan.Items {
		if !slices.Contains(versions, it.Version) {
			versions = append(versions, it.Version)
		}
	}
	if want := []string{"1.4.0", "1.1.0"}; !slices.Equal(versions, want) || len(plan.Items) != 4 {
		t.Fatalf("versions %v of %d items, want %v of 4", versions, len(plan.Items), want)
	}

	if plan, err := (remoteAdapter{}).MirrorPlan(ctx, u, "acme.absent"); err != nil || len(plan.Items) != 0 {
		t.Fatalf("an absent extension plans %+v, %v", plan, err)
	}
}
