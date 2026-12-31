package hex

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// lent is the upstream a pass or the catalogue lends, over documents by path; asked is what was read of it. kept answers in place of a
// stored document what the upstream serves now (discover.Keeping), for the catalogue.
type lent struct {
	discover.Upstream
	settings string
	docs     map[string][]byte
	kept     map[string][]byte
	asked    []string
}

func (u *lent) Base() *url.URL            { b, _ := url.Parse(kitUpstream); return b }
func (u *lent) Settings() json.RawMessage { return []byte(u.settings) }

func (u *lent) Document(_ context.Context, path, _ string) ([]byte, bool, error) {
	u.asked = append(u.asked, path)
	b, ok := u.docs[path]
	return b, ok, nil
}

func (u *lent) Kept(ctx context.Context, path, _ string, parse discover.KeepParse) (any, bool, error) {
	b, ok := u.kept[path]
	if !ok {
		return nil, false, nil
	}
	v, _, err := parse(ctx, b)
	return v, err == nil, err
}

// rootedUpstream is the kit's upstream with root keys, as the remote stored its files.
func rootedUpstream() *lent {
	s, now := kitSigner(), time.Now()
	pkg := upstreamPackage("1.0.0-rc.1", kitKept, kitRefused)
	return &lent{settings: `{"upstreamRootKeys":` + jsonText(s.RootKeysPEM()) + `}`, docs: map[string][]byte{
		pathKeysIntermediate:    s.IntermediateList(4, now.Add(300*24*time.Hour)),
		pathKeysSigning:         s.SigningList(7, now.Add(30*24*time.Hour)),
		pathNames:               append([]byte(registry.FreshnessHeader+": \n"), s.File(registry.ResourceNames, kitNames())...),
		PackagePath(kitPackage): s.File(registry.ResourcePackage, pkg.Marshal()),
	}}
}

// all admits every name but the ones given.
func all(but ...string) func(string) bool {
	return func(n string) bool { return !slices.Contains(but, n) }
}

// TestR_HEX_018_AMirrorListsTheUpstreamsVerifiedNames: a listing pass answers the names of the upstream's signed list that the scope admits,
// sorted and in pages, and goes on after the cursor; a scope of exact names reads no list; a list another key signed ends the page with
// its reason and no name; an upstream without names offers no listing. Three names, no network.
func TestR_HEX_018_AMirrorListsTheUpstreamsVerifiedNames(t *testing.T) {
	ctx, a := context.Background(), remoteAdapter{}
	u := rootedUpstream()
	page := func(u *lent, m discover.Method, c discover.Cursor, sc discover.Scope) (discover.Page, error) {
		return a.MirrorNames(ctx, u, discover.PageRequest{Method: m, Kind: discover.PassFull, Cursor: c, Limit: 2, Scope: sc})
	}
	first, err := page(u, discover.MethodListing, nil, discover.Scope{Admits: all()})
	if err != nil || first.Done || !slices.Equal(first.Names, []string{"acme_kit", kitPackage}) {
		t.Fatalf("the first page: %+v, %v", first, err)
	}
	if u.asked[0] != pathKeysIntermediate || u.asked[1] != pathKeysSigning {
		t.Errorf("the pass read %v, want the key lists before the names they verify", u.asked)
	}
	// A new package before the cursor's name changes nothing of the pages after it.
	if next, err := page(u, discover.MethodListing, first.Cursor, discover.Scope{Admits: all()}); err != nil || !next.Done || !slices.Equal(next.Names, []string{"kit_extra"}) {
		t.Errorf("the page after the cursor: %+v, %v", next, err)
	}
	if p, err := page(u, discover.MethodListing, nil, discover.Scope{Include: []string{"kit_*"}, Admits: all("acme_kit")}); err != nil || !p.Done ||
		!slices.Equal(p.Names, []string{kitPackage, "kit_extra"}) {
		t.Errorf("a scope with a pattern: %+v, %v", p, err)
	}
	u.asked = nil
	exact := discover.Scope{Include: []string{"kit_extra", kitPackage, "Not A Name"}, Admits: all()}
	if p, err := page(u, discover.MethodListing, nil, exact); err != nil || !p.Done || len(p.Names)+len(u.asked) != 0 {
		t.Errorf("a listing of exact names: %+v, %v, read %v; want nothing read, the engine adds them", p, err, u.asked)
	}
	if p, err := page(u, discover.MethodNames, nil, exact); err != nil || !p.Done || !slices.Equal(p.Names, []string{kitPackage, "kit_extra"}) || len(u.asked) != 0 {
		t.Errorf("the scope's exact names: %+v, %v", p, err)
	}
	if _, err := page(u, discover.MethodFeed, nil, exact); !errors.Is(err, discover.ErrMethodUnavailable) {
		t.Errorf("a feed: %v", err)
	}
	u.docs[pathNames] = hextest.NewSigner().File(registry.ResourceNames, kitNames())
	if p, err := page(u, discover.MethodListing, nil, discover.Scope{Admits: all()}); err == nil || len(p.Names) != 0 || !strings.Contains(err.Error(), "not signed") {
		t.Errorf("names another key signed: %+v, %v", p, err)
	}
	delete(u.docs, pathNames)
	if _, err := page(u, discover.MethodListing, nil, discover.Scope{Admits: all()}); !errors.Is(err, discover.ErrMethodUnavailable) {
		t.Errorf("an upstream without names: %v", err)
	}
}

// TestR_HEX_018_AMirrorsPlanIsAPackagesTarballs: the plan of a package is the tarball of every release its verified Package lists, the
// newest first by Elixir's order, none marked a pre-release (the engine marks them, Q-ARCH-1509); a package the upstream does not have plans nothing. No network.
func TestR_HEX_018_AMirrorsPlanIsAPackagesTarballs(t *testing.T) {
	ctx := context.Background()
	plan, err := remoteAdapter{}.MirrorPlan(ctx, rootedUpstream(), kitPackage)
	want := []discover.Item{
		{Version: kitRefused, Path: TarballPath(kitPackage, kitRefused)},
		{Version: kitKept, Path: TarballPath(kitPackage, kitKept)},
		{Version: "1.0.0-rc.1", Path: TarballPath(kitPackage, "1.0.0-rc.1")},
	}
	if err != nil || !slices.Equal(plan.Items, want) {
		t.Errorf("the plan %+v, %v; want %+v", plan.Items, err, want)
	}
	for _, name := range []string{"kit_absent", "Kit Core"} {
		if p, err := (remoteAdapter{}).MirrorPlan(ctx, rootedUpstream(), name); err != nil || len(p.Items) != 0 {
			t.Errorf("the plan of %q: %+v, %v", name, p, err)
		}
	}
}

// TestR_HEX_018_TheSearchReadsTheUpstreamsVerifiedNames: a search answers the packages whose name holds the text, the exact one first, then
// those it begins, whatever its case and with a "-" for a "_"; where the key lists the remote stored no longer verify the upstream's names,
// the upstream's own of now do; names another key signed answer the refusal. Names of a test's keys, no network.
func TestR_HEX_018_TheSearchReadsTheUpstreamsVerifiedNames(t *testing.T) {
	ctx, a, s, now := context.Background(), remoteAdapter{}, kitSigner(), time.Now()
	list := registry.Names{Repository: repoName}
	for _, n := range []string{"ex_phoenix", "jason", "phoenix", "phoenix_html", "a phoenix"} {
		list.Packages = append(list.Packages, registry.NamesPackage{Name: n, UpdatedAt: &registry.Timestamp{Seconds: 1796119200}})
	}
	u := rootedUpstream()
	u.kept = map[string][]byte{
		pathNames:            s.File(registry.ResourceNames, list.Marshal()),
		pathKeysIntermediate: u.docs[pathKeysIntermediate], pathKeysSigning: u.docs[pathKeysSigning],
	}
	search := func(text string) ([]string, error) {
		p, err := a.Search(ctx, u, discover.SearchQuery{Text: text})
		var out []string
		for _, h := range p.Hits {
			out = append(out, h.Name)
			if !h.Updated.Equal(time.Unix(1796119200, 0)) {
				t.Errorf("%s was changed at %v", h.Name, h.Updated)
			}
		}
		return out, err
	}
	for text, want := range map[string][]string{
		" Phoenix ": {"phoenix", "phoenix_html", "ex_phoenix"}, "phoenix-html": {"phoenix_html"}, "absinthe": nil,
	} {
		if got, err := search(text); err != nil || !slices.Equal(got, want) {
			t.Errorf("the search for %q: %v, %v; want %v", text, got, err, want)
		}
	}
	u.docs[pathKeysSigning] = s.SigningList(6, now.Add(-time.Hour))
	if got, err := search("jason"); err != nil || len(got) != 1 {
		t.Errorf("a search with an expired list stored: %v, %v; want the upstream's list of now", got, err)
	}
	u.kept[pathNames] = hextest.NewSigner().File(registry.ResourceNames, list.Marshal())
	if got, err := search("jason"); err == nil || len(got) != 0 {
		t.Errorf("a search over names another key signed: %v, %v", got, err)
	}
}

// TestR_HEX_018_ALookupOfACopyWhoseKeyIsGoneReadsTheUpstream: a stored package that no key of the upstream signs any more is read anew from
// the upstream, and refused where the upstream's own file is no better. One package, no network.
func TestR_HEX_018_ALookupOfACopyWhoseKeyIsGoneReadsTheUpstream(t *testing.T) {
	u := rootedUpstream()
	path := PackagePath(kitPackage)
	good, pkg := u.docs[path], upstreamPackage(kitKept)
	u.docs[path] = hextest.NewSigner().File(registry.ResourcePackage, pkg.Marshal())
	u.kept = map[string][]byte{path: good, pathKeysIntermediate: u.docs[pathKeysIntermediate], pathKeysSigning: u.docs[pathKeysSigning]}
	info, err := remoteAdapter{}.Package(context.Background(), u, kitPackage, discover.VersionsRequest{})
	if err != nil || !info.Found || info.Total != 3 {
		t.Errorf("the lookup: %+v, %v; want the three releases the upstream lists now", info, err)
	}
	u.kept[path] = u.docs[path]
	if info, err := (remoteAdapter{}).Package(context.Background(), u, kitPackage, discover.VersionsRequest{}); err == nil || info.Found {
		t.Errorf("the lookup of a package no key of the upstream signs: %+v, %v", info, err)
	}
}
