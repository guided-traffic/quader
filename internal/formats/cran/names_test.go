package cran

import (
	"context"
	"encoding/json"
	"errors"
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
		served, known, err := formattest.NameFacts(ra.ServesName(ctx, h, formats.NameQuery{Remote: h.Ref(), Name: name}))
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
	tw.indexes[h.Ref().ID] = []twinIndex{{path: dirSources + "/" + FilePackages, body: doc}}
	for name, want := range map[string]bool{kitPackage: true, kitOther: true, strings.ToUpper(kitPackage): false, "absent": false} {
		if served, known := ask(name); served != want || !known {
			t.Errorf("%s: served %v known %v, want served %v and known", name, served, known, want)
		}
	}
	if len(tw.fills) != 1 {
		t.Errorf("fills %v, want none past the first", tw.fills)
	}
	answer, err := ra.ServesName(ctx, h, formats.NameQuery{Remote: h.Ref(), Name: "absent"})
	if want := []formats.Path{{Path: dirSources + "/" + FilePackages}}; err != nil || !slices.Equal(answer.Rests, want) {
		t.Errorf("the answer rests on %v, %v; want %v", answer.Rests, err, want)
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

// failingUpstream is an upstream that cannot be reached: every document fails.
type failingUpstream struct{ mirrorUpstream }

func (failingUpstream) Document(context.Context, string, string) ([]byte, bool, error) {
	return nil, false, errors.New("dial tcp: connection refused")
}

// TestR_CRAN_019_AnOfflineRemoteServesOnlyWhatItStores: an offline remote that stores no source index does not serve a name and queues
// no fill, one that holds a file of the name or stores an index that lists it does; an online remote whose upstream cannot be reached
// stays unknown, its fill failing, so the check fails closed (R-CRAN-019, R-REPO-048 step 3, Q-CRAN-77, H-4591). Milliseconds; an index
// of one entry.
func TestR_CRAN_019_AnOfflineRemoteServesOnlyWhatItStores(t *testing.T) {
	h := remoteHost(&formattest.MemRemote{})
	tw := h.FormatData(ID).(*twin)
	ra := h.Format().Remote().(remoteAdapter)
	ctx := context.Background()
	ask := func(name string, offline bool) (bool, bool) {
		t.Helper()
		served, known, err := formattest.NameFacts(ra.ServesName(ctx, h, formats.NameQuery{Remote: h.Ref(), Name: name, Offline: offline}))
		if err != nil {
			t.Fatal(err)
		}
		return served, known
	}
	if served, known := ask(kitPackage, true); served || !known || len(tw.fills) != 0 {
		t.Fatalf("offline without an index: served %v known %v, fills %v, want not served, known and no fill", served, known, tw.fills)
	}
	if err := FillIndex(ctx, failingUpstream{}, []string{dirSources}); err == nil {
		t.Fatal("a fill through an upstream that cannot be reached succeeded")
	}
	if served, known := ask(kitPackage, false); served || known || len(tw.fills) != 1 {
		t.Fatalf("online, the upstream unreachable: served %v known %v, fills %v, want unknown and the fill queued", served, known, tw.fills)
	}
	held := rows.File{
		ItemID: 99, RepoID: h.Ref().ID, Dir: dirSources, File: "heldonly_1.0.tar.gz", Name: "heldonly", Version: "1.0",
		Canon: "1.0", State: rows.StateLive,
	}
	if err := tw.PutFile(ctx, nil, held); err != nil {
		t.Fatal(err)
	}
	if served, known := ask(held.Name, true); !served || !known {
		t.Errorf("offline, a name the remote holds a file of: served %v known %v, want served", served, known)
	}
	a := crantest.Source(kitPackage, kitKept)
	tw.indexes[h.Ref().ID] = []twinIndex{{path: dirSources + "/" + FilePackages, body: crantest.Index(crantest.Entry(a, crantest.Build(a), ""))}}
	for name, want := range map[string]bool{kitPackage: true, "absent": false} {
		if served, known := ask(name, true); served != want || !known {
			t.Errorf("offline with a stored index, %s: served %v known %v, want served %v and known", name, served, known, want)
		}
	}
	if len(tw.fills) != 1 {
		t.Errorf("fills %v, want only the online question's", tw.fills)
	}
}

// TestR_CRAN_019_TheShadowingCheckReadsEveryStoredList: a name that stands in a stored list of built packages alone is served, whether or
// not the source list is stored and online or offline, and no fill is queued for it; a name no stored list has is not served where the
// source list is stored, and unknown where it is not. A list that cannot be read never makes a name another list has "not served", nor a
// name no readable list has: that is an error, and the check stays open (R-CRAN-019, R-REPO-048, Q-CRAN-77). Milliseconds; lists of an entry.
func TestR_CRAN_019_TheShadowingCheckReadsEveryStoredList(t *testing.T) {
	entry := func(sp crantest.Spec) []byte { return crantest.Index(crantest.Entry(sp, crantest.Build(sp), "")) }
	source := twinIndex{path: dirSources + "/" + FilePackages, body: entry(crantest.Source(kitOther, "2.0.0"))}
	windows := twinIndex{path: "bin/windows/contrib/4.6/" + FilePackagesGz, body: crantest.Gzip(entry(crantest.Windows("builtonly", "1.0.0", "4.6.0")))}
	damaged := twinIndex{path: "bin/windows/contrib/4.5/" + FilePackagesGz, body: []byte("not gzip")}
	damagedSource := twinIndex{path: dirSources + "/" + FilePackagesGz, body: []byte("not gzip")}
	for _, c := range []struct {
		name          string
		lists         []twinIndex
		offline       bool
		ask           string
		served, known bool
		fails         bool
		fills         int
	}{
		{name: "beside a source list that lacks it", lists: []twinIndex{source, windows}, ask: "builtonly", served: true, known: true},
		{name: "without a source list", lists: []twinIndex{windows}, ask: "builtonly", served: true, known: true},
		{name: "offline without a source list", lists: []twinIndex{windows}, offline: true, ask: "builtonly", served: true, known: true},
		{name: "in no list", lists: []twinIndex{source, windows}, ask: "absent", known: true},
		{name: "in no list, no source list stored", lists: []twinIndex{windows}, ask: "absent", fills: 1},
		{name: "offline, in no list, no source list stored", lists: []twinIndex{windows}, offline: true, ask: "absent", known: true},
		{name: "beside a damaged list", lists: []twinIndex{source, damaged, windows}, ask: "builtonly", served: true, known: true},
		{name: "beside a damaged source list", lists: []twinIndex{damagedSource, windows}, ask: "builtonly", served: true, known: true},
		{name: "in no list that can be read", lists: []twinIndex{source, damaged, windows}, ask: "absent", fails: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := remoteHost(&formattest.MemRemote{})
			tw := h.FormatData(ID).(*twin)
			tw.indexes[h.Ref().ID] = c.lists
			served, known, err := formattest.NameFacts(h.Format().Remote().(remoteAdapter).ServesName(t.Context(), h, formats.NameQuery{Remote: h.Ref(), Name: c.ask, Offline: c.offline}))
			if served != c.served || known != c.known || (err != nil) != c.fails || len(tw.fills) != c.fills {
				t.Errorf("served %v known %v, %v, fills %v; want served %v known %v, an error %v, %d fills", served, known, err, tw.fills, c.served, c.known, c.fails, c.fills)
			}
		})
	}
}

// TestR_CRAN_019_ALostListIsFetchedAgain: where a stored list's bytes are lost and no other list has the name, the check is unknown
// without an error and queues the fill, and once the list is stored again it answers; an offline remote, which fetches nothing, answers
// the read's error, and so does a list that is not lost and does not read. A lost list hides no other list's name, and one that the
// upstream deleted as well counts as not stored, while the list beside it that takes its place is read (R-CRAN-019, R-REPO-048,
// Q-CRAN-77). Milliseconds; lists of an entry.
func TestR_CRAN_019_ALostListIsFetchedAgain(t *testing.T) {
	entry := func(sp crantest.Spec) []byte { return crantest.Index(crantest.Entry(sp, crantest.Build(sp), "")) }
	const windowsDir = "bin/windows/contrib/4.6/"
	source := twinIndex{path: dirSources + "/" + FilePackages, body: entry(crantest.Source(kitOther, "2.0.0"))}
	windows := twinIndex{path: windowsDir + FilePackagesGz, body: crantest.Gzip(entry(crantest.Windows("builtonly", "1.0.0", "4.6.0")))}
	plain := twinIndex{path: windowsDir + FilePackages, body: entry(crantest.Windows("plainonly", "1.0.0", "4.6.0"))}
	damaged := twinIndex{path: "bin/windows/contrib/4.5/" + FilePackagesGz, body: []byte("not gzip")}
	lost := func(x twinIndex) twinIndex { x.lost = true; return x }
	gone := func(x twinIndex) twinIndex { x.lost, x.gone = true, true; return x }
	for _, c := range []struct {
		name          string
		lists         []twinIndex
		stored        []twinIndex // the lists after the fill; none where none is queued
		offline       bool
		ask           string
		served, known bool
		fails         bool
	}{
		{name: "a lost list of built packages", lists: []twinIndex{source, lost(windows)}, stored: []twinIndex{source, windows}, ask: "absent"},
		{name: "a lost source list", lists: []twinIndex{lost(source), windows}, stored: []twinIndex{source, windows}, ask: "absent"},
		{name: "a lost list beside a damaged one", lists: []twinIndex{source, lost(windows), damaged}, stored: []twinIndex{source, windows}, ask: "absent"},
		{name: "a name another list has", lists: []twinIndex{source, lost(windows)}, ask: kitOther, served: true, known: true},
		{name: "offline", lists: []twinIndex{source, lost(windows)}, offline: true, ask: "absent", fails: true},
		{name: "not lost", lists: []twinIndex{source, damaged}, ask: "absent", fails: true},
		{name: "lost and gone", lists: []twinIndex{source, gone(windows)}, ask: "absent", known: true},
		{name: "a source list lost and gone", lists: []twinIndex{gone(source), windows}, stored: []twinIndex{source, windows}, ask: "absent"},
		{name: "a source list lost and gone, offline", lists: []twinIndex{gone(source), windows}, offline: true, ask: "absent", known: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := remoteHost(&formattest.MemRemote{})
			tw := h.FormatData(ID).(*twin)
			ask := func() (served, known bool, err error) {
				return formattest.NameFacts(h.Format().Remote().(remoteAdapter).ServesName(t.Context(), h, formats.NameQuery{Remote: h.Ref(), Name: c.ask, Offline: c.offline}))
			}
			tw.indexes[h.Ref().ID] = c.lists
			fills := 0
			if c.stored != nil {
				fills = 1
			}
			served, known, err := ask()
			if served != c.served || known != c.known || (err != nil) != c.fails || len(tw.fills) != fills {
				t.Fatalf("served %v known %v, %v, fills %v; want served %v known %v, an error %v, %d fills", served, known, err, tw.fills, c.served, c.known, c.fails, fills)
			}
			if c.stored == nil {
				return
			}
			tw.indexes[h.Ref().ID] = c.stored
			if served, known, err := ask(); served || !known || err != nil || len(tw.fills) != 1 {
				t.Errorf("the list stored again: served %v known %v, %v, fills %v; want not served, known and no further fill", served, known, err, tw.fills)
			}
		})
	}
	t.Run("the list that takes the place of one lost and gone is read", func(t *testing.T) {
		h := remoteHost(&formattest.MemRemote{})
		tw := h.FormatData(ID).(*twin)
		tw.indexes[h.Ref().ID], tw.beside = []twinIndex{source, gone(windows)}, []twinIndex{plain}
		served, known, err := formattest.NameFacts(h.Format().Remote().(remoteAdapter).ServesName(t.Context(), h, formats.NameQuery{Remote: h.Ref(), Name: "plainonly"}))
		if !served || !known || err != nil || len(tw.fills) != 0 {
			t.Errorf("served %v known %v, %v, fills %v; want served", served, known, err, tw.fills)
		}
	})
}

// TestR_CRAN_019_TheCheckKeepsTheNamesOfAListNotTheList: each stored list is read once, however many names are asked, and only its names are
// kept; they are the names the list has an entry R reads for, one without a file included and one without a version not; a list that could
// not be read is read again at the next question (R-CRAN-019, Q-CRAN-30940). Milliseconds; five lists of up to three entries.
func TestR_CRAN_019_TheCheckKeepsTheNamesOfAListNotTheList(t *testing.T) {
	h := remoteHost(&formattest.MemRemote{})
	tw := h.FormatData(ID).(*twin)
	ask := func(name string) (served, known bool, err error) {
		return formattest.NameFacts(h.Format().Remote().(remoteAdapter).ServesName(t.Context(), h, formats.NameQuery{Remote: h.Ref(), Name: name}))
	}
	other := crantest.Source(kitOther, "2.0.0")
	lists := []twinIndex{{path: dirSources + "/" + FilePackages, body: crantest.Index(crantest.Entry(other, crantest.Build(other), ""))}}
	for _, v := range []string{"4.3", "4.4", "4.5"} {
		s := crantest.Windows("builtfor"+v, "1.0.0", v+".0")
		lists = append(lists, twinIndex{path: "bin/windows/contrib/" + v + "/" + FilePackages, body: crantest.Index(crantest.Entry(s, crantest.Build(s), ""))})
	}
	// A directory of a custom binary type, whose entries name no file.
	lists = append(lists, twinIndex{path: "bin/linux/noble/contrib/4.6/" + FilePackages, body: []byte(
		"Package: fileless\nVersion: 1.0\n\nPackage: versionless\n\nPackage: unreadable\nVersion: one\n")})
	tw.indexes[h.Ref().ID] = lists

	for name, want := range map[string]bool{"absent": false, "fileless": true, "versionless": false, "unreadable": false, "builtfor4.4": true} {
		if served, known, err := ask(name); served != want || !known || err != nil {
			t.Errorf("%s: served %v known %v, %v; want served %v and known", name, served, known, err, want)
		}
	}
	if len(tw.opened) != len(lists) {
		t.Errorf("the lists opened: %q, want each once", tw.opened)
	}
	r := h.Readings().(*formattest.Readings)
	if n, _ := r.Held(readingIndex); n != 0 {
		t.Errorf("%d parsed lists are kept, want none", n)
	}
	if n, bytes := r.Held(readingIndexNames); n != len(lists) || bytes != 5*nameBytes+int64(len(kitOther)+3*len("builtfor4.4")+len("fileless")) {
		t.Errorf("the names of %d lists are kept with %d bytes", n, bytes)
	}

	r.Forget()
	tw.opened, lists[1].lost = nil, true
	for range 2 {
		if served, known, err := ask("absent"); served || known || err != nil {
			t.Errorf("a lost list: served %v known %v, %v; want unknown", served, known, err)
		}
	}
	if len(tw.opened) != len(lists)+1 {
		t.Errorf("the lists opened: %q, want the lost one at each question and the others once", tw.opened)
	}
}

// documents is an upstream that notes the documents asked of it: failing has the one that fails, docs those it has.
type documents struct {
	mirrorUpstream
	failing string
	asked   *[]string
}

func (u documents) Document(ctx context.Context, path, variant string) ([]byte, bool, error) {
	*u.asked = append(*u.asked, path)
	if path == u.failing {
		return nil, false, errors.New("dial tcp: connection refused")
	}
	return u.mirrorUpstream.Document(ctx, path, variant)
}

// TestR_CRAN_019_TheFillAsksTheDirectoriesItIsGiven: the job's work asks each directory for PACKAGES.gz, else PACKAGES, and no other; one
// that fails hides no other and its error is returned; one the upstream has neither file of ends quietly (R-CRAN-019). No data.
func TestR_CRAN_019_TheFillAsksTheDirectoriesItIsGiven(t *testing.T) {
	const failing, plain, none = "bin/windows/contrib/4.5", "bin/windows/contrib/4.6", "bin/windows/contrib/4.7"
	var got []string
	up := documents{failing: failing + "/" + FilePackagesGz, asked: &got, mirrorUpstream: mirrorUpstream{docs: map[string][]byte{plain + "/" + FilePackages: nil}}}
	if err := FillIndex(t.Context(), up, []string{failing, plain, none}); err == nil {
		t.Error("the failure of a directory is not returned")
	}
	want := []string{failing + "/" + FilePackagesGz, plain + "/" + FilePackagesGz, plain + "/" + FilePackages, none + "/" + FilePackagesGz, none + "/" + FilePackages}
	if !slices.Equal(got, want) {
		t.Errorf("asked %q, want %q", got, want)
	}
	if err := FillIndex(t.Context(), up, []string{plain, none}); err != nil {
		t.Errorf("a directory the upstream has no index of: %v", err)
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
// Milliseconds; an index of four entries, one of them twice.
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
		crantest.Entry(newer, crantest.Build(newer), ""), crantest.Entry(older, crantest.Build(older), "")) // older twice: planned once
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
