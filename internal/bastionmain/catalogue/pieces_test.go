package catalogue_test

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue/cataloguetest"
)

// versionsAPI is fakeAPI with n versions of the package, 1.0.0 to 1.0.<n-1>, each answering as 1.0.0 does. It notes every read in
// events; a read of refuse fails.
type versionsAPI struct {
	*fakeAPI
	n      int
	refuse string
	events *[]string
	// during runs once, before the read of the target that ends in at is answered.
	at     string
	during func()
}

func (a *versionsAPI) Get(ctx context.Context, bastion, base, target string) (catalogue.Answer, error) {
	if a.events != nil {
		*a.events = append(*a.events, "read "+target)
	}
	if a.during != nil && strings.HasSuffix(target, a.at) {
		do := a.during
		a.during = nil
		do()
	}
	if a.refuse != "" && strings.Contains(target, a.refuse) {
		return catalogue.Answer{}, errors.New("refused")
	}
	if strings.HasPrefix(target, "/api/v1/packages/"+pkgID+"/versions?") && !strings.Contains(target, "group=") {
		u, err := url.Parse(target)
		if err != nil {
			return catalogue.Answer{}, err
		}
		from, _ := strconv.Atoi(u.Query().Get("cursor")) // the first page has none
		limit, _ := strconv.Atoi(u.Query().Get("limit"))
		to, next := min(from+limit, a.n), "null"
		if to < a.n {
			next = `"` + strconv.Itoa(to) + `"`
		}
		var rows []string
		for i := from; i < to; i++ {
			rows = append(rows, `{"version":"1.0.`+strconv.Itoa(i)+`"}`)
		}
		return catalogue.Answer{
			Status: http.StatusOK, ContentType: "application/json", Body: []byte(`{"items":[` + strings.Join(rows, ",") + `],"nextCursor":` + next + `}`),
		}, nil
	}
	at := "/api/v1/packages/" + pkgID + "/versions/"
	if rest, ok := strings.CutPrefix(target, at); ok {
		version, sub, _ := strings.Cut(rest, "/")
		if sub != "" {
			sub = "/" + sub
		}
		ans, err := a.fakeAPI.Get(ctx, bastion, base, at+"1.0.0"+sub)
		ans.Body = []byte(strings.ReplaceAll(string(ans.Body), "1.0.0", version))
		return ans, err
	}
	return a.fakeAPI.Get(ctx, bastion, base, target)
}

// kept is one write a store took: its paths and the raw bytes of its documents.
type kept struct {
	unit  string
	paths []string
	raw   int
}

// writesStore is the store in memory with its writes noted; the write number fail of unit, counted from 1, fails.
type writesStore struct {
	*cataloguetest.Memory
	writes []kept
	events *[]string
	unit   string
	fail   int
}

func (s *writesStore) note(unit string, put []catalogue.Doc) error {
	k := kept{unit: unit}
	for _, d := range put {
		k.paths, k.raw = append(k.paths, d.Path), k.raw+d.Size
	}
	s.writes = append(s.writes, k)
	if s.events != nil {
		*s.events = append(*s.events, "write "+unit)
	}
	if unit == s.unit {
		if s.fail--; s.fail == 0 {
			return errors.New("the write failed")
		}
	}
	return nil
}

func (s *writesStore) Put(ctx context.Context, id, unit string, put []catalogue.Doc, del []string, last int64) (int64, error) {
	if err := s.note(unit, put); err != nil {
		return 0, err
	}
	return s.Memory.Put(ctx, id, unit, put, del, last)
}

func (s *writesStore) Write(ctx context.Context, id, unit string, put []catalogue.Doc, del []string, last int64, u *catalogue.Unit) (bool, error) {
	if err := s.note(unit, put); err != nil {
		return false, err
	}
	return s.Memory.Write(ctx, id, unit, put, del, last, u)
}

func (s *writesStore) of(unit string) []kept {
	return slices.DeleteFunc(slices.Clone(s.writes), func(k kept) bool { return k.unit != unit })
}

// TestR_BAS_105_AUnitIsWrittenInPieces: a package of six versions and a repository of two files are written in several pieces, none above
// the size of a piece but one that is a single document, and the lists that name the rest stand in the last write; the catalogue is the
// one a single piece leaves. Unit, milliseconds, a piece of 1 KiB.
func TestR_BAS_105_AUnitIsWrittenInPieces(t *testing.T) {
	const piece = 1 << 10
	build := func(size int) *writesStore {
		api := &versionsAPI{fakeAPI: newFake(), n: 6}
		api.second = true
		store := &writesStore{Memory: cataloguetest.New()}
		b := catalogue.New(catalogue.Options{Store: store, Renderer: api, Main: []string{mainOrigin, otherBase, bastionURL}, Workers: 1, PieceBytes: size})
		if rep := run(t, b, reg(true, true)); rep.Failed != 0 {
			t.Fatalf("%+v", rep)
		}
		return store
	}
	small, whole := build(piece), build(0)
	for unit, lists := range map[string][]string{
		pkgID:              {"packages/" + pkgID, "packages/" + pkgID + "/versions", "packages/" + pkgID + "/vulnerabilities"},
		"files/acme/files": {"files/acme/files/folder", "files/acme/files/folder/lib"},
	} {
		writes := small.of(unit)
		if len(writes) < 2 {
			t.Errorf("%s: %d writes, want several", unit, len(writes))
			continue
		}
		for i, w := range writes[:len(writes)-1] {
			if w.raw > piece && len(w.paths) > 1 {
				t.Errorf("%s: write %d holds %d bytes in %d documents, above a piece of %d", unit, i, w.raw, len(w.paths), piece)
			}
		}
		last := writes[len(writes)-1].paths
		for _, l := range lists {
			if !slices.Contains(last, l) {
				t.Errorf("%s: the last write has not %s: %q", unit, l, last)
			}
		}
		if n := len(whole.of(unit)); n != 1 {
			t.Errorf("%s: %d writes below the size of a piece, want one", unit, n)
		}
	}
	a, b := small.Raw(regID), whole.Raw(regID)
	delete(a, "state")
	delete(b, "state")
	if !maps.EqualFunc(a, b, func(x, y []byte) bool { return string(x) == string(y) }) {
		t.Errorf("the catalogue in pieces is not the one of a single write: %q against %q", keys(a), keys(b))
	}
}

// TestR_BAS_105_AUnitWhoseWritesEndedIsRenderedAgain: after a write that failed between two pieces the unit counts as failed and its
// next attempt completes it; it does so too when the unit's facts are again the ones it was last rendered at, so no document of the render that
// ended stays. Unit, milliseconds, a piece of 2 KiB.
func TestR_BAS_105_AUnitWhoseWritesEndedIsRenderedAgain(t *testing.T) {
	key := catalogue.PackageKey{Format: "npm", Name: "left-pad"}
	for _, c := range []struct {
		name, facts string
		versions    int
	}{{"the same change", "f2", 6}, {"the facts before", "f1", 1}} {
		api := &versionsAPI{fakeAPI: newFake(), n: 1}
		store := &writesStore{Memory: cataloguetest.New()}
		store.Packages[key] = catalogue.Facts{Content: "f1"}
		now := time.Date(2026, 12, 1, 14, 5, 0, 0, time.UTC)
		b := catalogue.New(catalogue.Options{
			Store: store, Renderer: api, Main: []string{mainOrigin}, Workers: 1, PieceBytes: 2 << 10, Now: func() time.Time { return now },
		})
		run(t, b, reg(true, true))

		api.n, store.Packages[key], store.unit, store.fail = 6, catalogue.Facts{Content: "f2"}, pkgID, 3
		if rep := run(t, b, reg(true, true)); rep.Failed != 1 || rep.Rendered != 0 {
			t.Fatalf("%s: the run whose write failed: %+v", c.name, rep)
		}
		units, err := store.Units(t.Context(), regID)
		if f := units[pkgID].Failure; err != nil || f == nil || f.Reason != catalogue.ReasonStoreFailed {
			t.Errorf("%s: the failure kept: %+v, %v", c.name, f, err)
		}
		now = now.Add(time.Minute)
		api.n, store.Packages[key] = c.versions, catalogue.Facts{Content: c.facts}
		if rep := run(t, b, reg(true, true)); rep.Failed != 0 || rep.Rendered != 1 {
			t.Errorf("%s: the run after it: %+v, want the unit rendered", c.name, rep)
		}
		held := 0
		for p := range store.Raw(regID) {
			if strings.HasPrefix(p, "packages/"+pkgID+"/versions/") && strings.HasSuffix(p, "/state") {
				held++
			}
		}
		if held != c.versions {
			t.Errorf("%s: the catalogue holds %d versions, want %d", c.name, held, c.versions)
		}
	}
}

// TestR_BAS_105_LossesAreCounted: a list above the bound of a document is left out and counted, the versions it would name are held; a
// unit whose render fails is counted; a run that loses nothing says so, which starts the series. Unit, milliseconds, a bound of 4 KiB.
func TestR_BAS_105_LossesAreCounted(t *testing.T) {
	type loss struct{ failed, lists int }
	for _, c := range []struct {
		name   string
		n      int
		refuse string
		want   loss
		list   bool
	}{
		{"nothing", 1, "", loss{}, true},
		{"a list of several pages above the bound", 250, "", loss{lists: 1}, false},
		{"a unit that fails", 1, "/versions/1.0.0/signatures", loss{failed: 1}, false},
	} {
		store := cataloguetest.New()
		got := map[string]loss{}
		calls := 0
		b := catalogue.New(catalogue.Options{
			Store: store, Renderer: &versionsAPI{fakeAPI: newFake(), n: c.n, refuse: c.refuse}, Main: []string{mainOrigin}, Workers: 1, DocumentBytes: 4 << 10,
			Losses: func(bastion string, failed map[string]int, lists int) {
				calls++
				l := got[bastion]
				for _, reason := range catalogue.LossReasons() {
					n, ok := failed[reason]
					if !ok || n > 0 && reason != catalogue.ReasonAnswerFailed {
						t.Errorf("%s: %q counts %d, %v", c.name, reason, n, ok)
					}
					l.failed += n
				}
				got[bastion] = loss{l.failed, l.lists + lists}
			},
		})
		rep := run(t, b, reg(true, true))
		if l := got["partners"]; l != c.want || calls == 0 || len(got) != 1 || rep.Failed != c.want.failed {
			t.Errorf("%s: counted %+v in %d calls, want %+v; the run: %+v", c.name, got, calls, c.want, rep)
		}
		docs := store.Raw(regID)
		if _, ok := docs["packages/"+pkgID+"/versions"]; ok != c.list {
			t.Errorf("%s: the list of versions is held: %v, want %v", c.name, ok, c.list)
		}
		for v := range c.n {
			if _, ok := docs["packages/"+pkgID+"/versions/1.0."+strconv.Itoa(v)]; ok == (c.refuse != "") {
				t.Errorf("%s: the version %d is held: %v", c.name, v, ok)
			}
		}
	}
}

// TestR_BAS_105_WhatIsGoneIsDeletedBeforeARender: a run deletes the documents of a package that left the public index before it renders
// another one. Unit, milliseconds.
func TestR_BAS_105_WhatIsGoneIsDeletedBeforeARender(t *testing.T) {
	var events []string
	key := catalogue.PackageKey{Format: "npm", Name: "left-pad"}
	api := &versionsAPI{fakeAPI: newFake(), n: 1, events: &events}
	api.copies = 2
	store := &writesStore{Memory: cataloguetest.New(), events: &events}
	store.Packages[key] = catalogue.Facts{Content: "f1"}
	b := catalogue.New(catalogue.Options{Store: store, Renderer: api, Main: []string{mainOrigin}, Workers: 1})
	run(t, b, reg(true, true))

	events, api.copies, store.Packages[key] = nil, 0, catalogue.Facts{Content: "f2"}
	run(t, b, reg(true, true))
	gone := slices.Index(events, "write "+pkgID+"1")
	render := slices.Index(events, "read /api/v1/packages/"+pkgID)
	if gone < 0 || render < 0 || gone > render {
		t.Errorf("the package gone is deleted at %d, the first render reads at %d: %q", gone, render, events)
	}
}

// TestR_BAS_105_AUnitAnotherBuilderWroteHasNoFingerprint: where another builder writes into a unit while this one renders it, before or after
// this one's first piece, the unit counts as failed and keeps no fingerprint; the next run deletes what only the other one wrote. Unit,
// milliseconds, bytes.
func TestR_BAS_105_AUnitAnotherBuilderWroteHasNoFingerprint(t *testing.T) {
	const stray = "packages/" + pkgID + "/versions/0.9.0"
	key := catalogue.PackageKey{Format: "npm", Name: "left-pad"}
	for _, c := range []struct {
		name, at string
		piece    int
	}{
		{"before the only write", "/versions/1.0.2", 0},
		{"before the first piece", "/versions/1.0.1", 1 << 10},
		{"between two pieces", "/versions/1.0.2", 1 << 10},
	} {
		api := &versionsAPI{fakeAPI: newFake(), n: 1}
		store := cataloguetest.New()
		store.Packages[key] = catalogue.Facts{Content: "f1"}
		b := catalogue.New(catalogue.Options{Store: store, Renderer: api, Main: []string{mainOrigin}, Workers: 1, PieceBytes: c.piece})
		run(t, b, reg(true, true))

		store.Packages[key] = catalogue.Facts{Content: "f2"}
		api.n, api.at = 3, c.at
		api.during = func() {
			doc, err := catalogue.NewDoc(stray, []byte(`{"version":"0.9.0"}`))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.Put(t.Context(), regID, pkgID, []catalogue.Doc{doc}, nil, store.Seq(regID)); err != nil {
				t.Fatal(err)
			}
		}
		if rep := run(t, b, reg(true, true)); rep.Failed != 1 || rep.Rendered != 0 {
			t.Errorf("%s: the run beside another builder's: %+v, want the unit failed", c.name, rep)
		}
		units, err := store.Units(t.Context(), regID)
		if err != nil || len(units[pkgID].Fingerprint) != 0 {
			t.Errorf("%s: the unit's fingerprint is %x, want none: %v", c.name, units[pkgID].Fingerprint, err)
		}
		if rep := run(t, b, reg(true, true)); rep.Failed != 0 || rep.Rendered != 1 {
			t.Errorf("%s: the run after it: %+v, want the unit rendered", c.name, rep)
		}
		if _, ok := store.Raw(regID)[stray]; ok {
			t.Errorf("%s: the other builder's document stays", c.name)
		}
	}
}

// TestR_BAS_105_AnIndexPageIsWithinTheBoundOfADocument: a page of the index of packages that would pass the bound of a document is cut into
// pages of fewer rows, without a gap in their numbers; a row above the bound alone is left out and counted. Unit, milliseconds, a bound of
// 4 KiB.
func TestR_BAS_105_AnIndexPageIsWithinTheBoundOfADocument(t *testing.T) {
	const bound = 4 << 10
	for _, c := range []struct {
		name, listed string
		packages     int
		lists        int
	}{
		{"every row fits", "", 6, 0},
		{"one row does not", strings.Repeat("n", bound), 5, 4},
	} {
		api := newFake()
		api.copies, api.latest, api.listed = 6, strings.Repeat("9", 1500), c.listed
		store := cataloguetest.New()
		b := catalogue.New(catalogue.Options{Store: store, Renderer: api, Main: []string{mainOrigin}, Workers: 1, DocumentBytes: bound})
		rep := run(t, b, reg(true, true))
		if rep.Failed != 0 || rep.ListsLeftOut != c.lists {
			t.Errorf("%s: %+v, want %d rows left out, one of each index", c.name, rep, c.lists)
		}
		docs := store.Raw(regID)
		listed := 0
		for n := 0; ; n++ {
			raw, ok := docs["index/"+strconv.Itoa(n)]
			if !ok {
				break
			}
			if len(raw) > bound {
				t.Errorf("%s: page %d holds %d bytes", c.name, n, len(raw))
			}
			listed += strings.Count(string(raw), `"id":`)
		}
		if listed != c.packages {
			t.Errorf("%s: the pages of the index name %d packages, want %d", c.name, listed, c.packages)
		}
	}
}

// TestR_BAS_105_ARepositoryNoLongerPublicLeavesTheCatalogueFirst: a run stores what the public set lost, and deletes the set-ups and the
// indexes of a repository that left it, before it renders a unit, so a run that ends early has done it too; what the set gained comes
// with the end of a run, and the next run is still a whole render. Two repositories, one package. Unit, milliseconds.
func TestR_BAS_105_ARepositoryNoLongerPublicLeavesTheCatalogueFirst(t *testing.T) {
	both, files := "acme/files acme/npm-local+wiki", "acme/files"
	for _, c := range []struct {
		name, first, end string
		before, after    func(*setAPI)
	}{
		{name: "a repository leaves", before: func(*setAPI) {}, after: func(a *setAPI) { a.disabled = true }, first: files, end: files},
		{name: "a wiki is closed", before: func(*setAPI) {}, after: func(a *setAPI) { a.closed = true }, first: "acme/files acme/npm-local", end: "acme/files acme/npm-local"},
		{name: "a repository comes", before: func(a *setAPI) { a.disabled = true }, after: func(a *setAPI) { a.disabled = false }, first: files, end: both},
	} {
		store, api := &refusing{Memory: cataloguetest.New()}, &setAPI{versionsAPI: versionsAPI{fakeAPI: newFake(), n: 1}}
		c.before(api)
		b := catalogue.New(catalogue.Options{Store: store, Renderer: api, Main: []string{mainOrigin}, Workers: 1})
		run(t, b, reg(true, true))

		c.after(api)
		set, paths := "", []string(nil)
		api.at, api.during = "/api/v1/packages/"+pkgID, func() {
			set, paths = publicOf(t, store), keys(store.Raw(regID))
			store.refuse = true
		}
		if _, err := b.Run(t.Context(), []catalogue.Registration{reg(true, true)}, nil); err == nil {
			t.Fatalf("%s: the run whose writes are refused ended well", c.name)
		}
		if after := publicOf(t, store); set != c.first || after != c.first {
			t.Errorf("%s: the set at the first render is %q and after the run %q, want %q", c.name, set, after, c.first)
		}
		// The set-up of a package's version is the package's own document.
		held := slices.Contains(paths, "setup/acme/npm-local/npm") || slices.Contains(paths, "repositories/acme/npm-local/index/0")
		if want := c.name == "a wiki is closed"; held != want || !slices.Contains(paths, "projects/acme/index/0") {
			t.Errorf("%s: the repository's set-up and index are held: %v, want %v: %q", c.name, held, want, paths)
		}

		store.refuse = false
		if rep := run(t, b, reg(true, true)); rep.Failed != 0 || publicOf(t, store) != c.end {
			t.Errorf("%s: the next run %+v leaves the set %q, want %q", c.name, rep, publicOf(t, store), c.end)
		}
	}
}

// setAPI is versionsAPI whose npm repository can close its wiki.
type setAPI struct {
	versionsAPI
	closed bool
}

func (a *setAPI) Get(ctx context.Context, bastion, base, target string) (catalogue.Answer, error) {
	ans, err := a.versionsAPI.Get(ctx, bastion, base, target)
	if a.closed && strings.HasPrefix(target, "/api/v1/projects/acme/repositories?") {
		ans.Body = bytes.ReplaceAll(ans.Body, []byte(`"wiki":"public"`), []byte(`"wiki":"private"`))
	}
	return ans, err
}

// publicOf are the repositories of the stored public set, each with its wiki where that is public.
func publicOf(t *testing.T, store catalogue.Reader) string {
	t.Helper()
	pub, err := store.Public(t.Context(), regID)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range pub.Repositories {
		name := r.Name
		if r.Wiki {
			name += "+wiki"
		}
		out = append(out, name)
	}
	return strings.Join(out, " ")
}
