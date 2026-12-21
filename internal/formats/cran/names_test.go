package cran

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CRAN_019_TheShadowingCheckReadsTheSourceIndex: a remote that stores no source index answers unknown and queues the fill of its
// index; once it stores one, a name its index lists is served, a name that differs by case or that it does not list is not, and a name
// the remote holds a file of is served whatever the index says (R-CRAN-019, R-REPO-048, Q-CRAN-77). Milliseconds; an index of two entries.
func TestR_CRAN_019_TheShadowingCheckReadsTheSourceIndex(t *testing.T) {
	h := remoteHost(&formattest.MemRemote{})
	tw := h.FormatData(ID).(*twin)
	ra := h.Format().Remote().(remoteAdapter)
	ctx := context.Background()
	ask := func(name string) (bool, bool) {
		t.Helper()
		served, known, err := ra.ServesName(ctx, h, formats.NameQuery{Remote: h.Ref(), Name: name})
		if err != nil {
			t.Fatal(err)
		}
		return served, known
	}
	if served, known := ask(kitPackage); served || known || !slices.Equal(tw.fills, []int64{h.Ref().ID}) {
		t.Fatalf("a remote without an index: served %v known %v, fills %v, want unknown and one fill", served, known, tw.fills)
	}
	a, b := crantest.Source(kitPackage, kitKept), crantest.Source(kitOther, "2.0.0")
	doc := crantest.Index(crantest.Entry(a, crantest.Build(a), ""), crantest.Entry(b, crantest.Build(b), ""))
	tw.indexes[h.Ref().ID] = twinIndex{path: dirSources + "/" + FilePackages, body: doc}
	for name, want := range map[string]bool{kitPackage: true, kitOther: true, strings.ToUpper(kitPackage): false, "absent": false} {
		if served, known := ask(name); served != want || !known {
			t.Errorf("%s: served %v known %v, want served %v and known", name, served, known, want)
		}
	}
	if len(tw.fills) != 1 {
		t.Errorf("fills %v, want none past the first", tw.fills)
	}
	held := rows.File{
		ItemID: 99, RepoID: h.Ref().ID, Dir: dirSources, File: "heldonly_1.0.tar.gz", Name: "heldonly", Version: "1.0",
		Canon: "1.0", State: rows.StateLive,
	}
	if err := tw.PutFile(ctx, nil, held); err != nil {
		t.Fatal(err)
	}
	if served, known := ask(held.Name); !served || !known {
		t.Errorf("a name the remote holds a file of: served %v known %v, want served", served, known)
	}
}

// mirrorUpstream is the upstream a mirror pass hands the format: Document reads the upstream's index files.
type mirrorUpstream struct{ docs map[string][]byte }

var _ discover.Upstream = mirrorUpstream{}

func (u mirrorUpstream) Base() *url.URL            { b, _ := url.Parse(kitUpstream); return b }
func (u mirrorUpstream) Settings() json.RawMessage { return nil }
func (u mirrorUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return &discover.Response{Status: 404}, nil
}

func (u mirrorUpstream) Document(_ context.Context, path, _ string) ([]byte, bool, error) {
	d, ok := u.docs[path]
	return d, ok, nil
}

func (u mirrorUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, nil
}

// TestR_CRAN_019_TheMirrorFetchesTheNamedSourcePackages: a pass offers names alone; its names are the include's literal package names the
// scope admits, sorted, a page at a time, and never a pattern with a wildcard; a name's plan is each source package the index lists of it,
// newest first, from PACKAGES where PACKAGES.gz is missing, and empty for a name it does not list (R-CRAN-019, R-REPO-051, Q-CRAN-26).
// Milliseconds; an index of three entries.
func TestR_CRAN_019_TheMirrorFetchesTheNamedSourcePackages(t *testing.T) {
	ctx := context.Background()
	ra := New().Remote().(remoteAdapter)
	if m, err := ra.MirrorMethods(ctx, nil); err != nil || !slices.Equal(m, []discover.Method{discover.MethodNames}) {
		t.Fatalf("methods %v %v, want names alone", m, err)
	}
	scope := discover.Scope{
		Include: []string{"zeta", "tinystub", "data.table*", "not a name", "tinystub", "hidden"},
		Admits:  func(n string) bool { return n != "hidden" },
	}
	var names []string
	var cursor discover.Cursor
	for range 5 {
		p, err := ra.MirrorNames(ctx, nil, discover.PageRequest{Method: discover.MethodNames, Scope: scope, Cursor: cursor, Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, p.Names...)
		if p.Done {
			break
		}
		cursor = p.Cursor
	}
	if !slices.Equal(names, []string{"tinystub", "zeta"}) {
		t.Errorf("names %v, want tinystub and zeta", names)
	}
	if _, err := ra.MirrorNames(ctx, nil, discover.PageRequest{Method: discover.MethodNames, Scope: scope, Cursor: discover.Cursor("{")}); err == nil {
		t.Error("a cursor this format did not write was taken")
	}

	newer, older, other := crantest.Source(kitPackage, kitKept), crantest.Source(kitPackage, kitRefused), crantest.Source(kitOther, "2.0.0")
	doc := crantest.Index(crantest.Entry(older, crantest.Build(older), ""), crantest.Entry(other, crantest.Build(other), ""),
		crantest.Entry(newer, crantest.Build(newer), ""))
	u := mirrorUpstream{docs: map[string][]byte{dirSources + "/" + FilePackages: doc}}
	plan, err := ra.MirrorPlan(ctx, u, kitPackage)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range plan.Items {
		got = append(got, it.Version+" "+it.Path)
	}
	want := []string{kitKept + " " + kitFile(kitKept), kitRefused + " " + kitFile(kitRefused)}
	if !slices.Equal(got, want) {
		t.Errorf("plan %v, want %v", got, want)
	}
	if plan, err := ra.MirrorPlan(ctx, u, "absent"); err != nil || len(plan.Items) != 0 {
		t.Errorf("a name the index does not list: %+v %v, want an empty plan", plan, err)
	}
	if plan, err := ra.MirrorPlan(ctx, mirrorUpstream{}, kitPackage); err != nil || len(plan.Items) != 0 {
		t.Errorf("an upstream without an index: %+v %v, want an empty plan", plan, err)
	}
}
