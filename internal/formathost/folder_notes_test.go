package formathost

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk"
	"github.com/guided-traffic/quader/internal/formats/conda"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/virtual"
)

// folderTree is a remote of several folders of a format, each with one of three forms of an index, in the order they are read.
type folderTree struct {
	format func() formats.Format
	// settings is the repository's document with a %d for its notFoundTtlSeconds.
	settings       string
	folders, forms []string
	// serves is the form the tree's folders have, which names the package acme.
	serves string
}

func folderTrees() map[string]folderTree {
	return map[string]folderTree{
		"conda": {
			format:   func() formats.Format { return conda.New() },
			settings: `{"remote":{"url":"https://channel.example.org/acme/","mode":"proxy","cache":{"notFoundTtlSeconds":%d}}}`,
			folders:  []string{"noarch", "linux-64", "linux-aarch64", "linux-ppc64le", "osx-64", "osx-arm64", "win-64"},
			forms:    []string{conda.FileShardIndex, conda.FileRepodataZst, conda.FileRepodata},
			serves:   conda.FileRepodata,
		},
		"apk": {
			format: func() formats.Format {
				f := apk.New()
				f.Bind(apkData{}, nil, nil)
				return f
			},
			settings: `{"remote":{"url":"https://apk.example.org/","mode":"proxy","cache":{"notFoundTtlSeconds":%d}},"apk":{"directories":["v3/main/x86_64","v3/community/x86_64","v3/testing/x86_64"],"mirror":{"directories":["v3/main/x86_64","v3/community/x86_64","v3/testing/x86_64"]}}}`,
			folders:  []string{"v3/main/x86_64", "v3/community/x86_64", "v3/testing/x86_64"},
			forms:    []string{apk.IndexV2, apk.IndexV3, apk.IndexOpenWrt},
			serves:   apk.IndexV2,
		},
	}
}

// paths are those of every form of the folders, in the order they are read.
func (x folderTree) paths(folders ...string) []string {
	var out []string
	for _, d := range folders {
		for _, f := range x.forms {
			out = append(out, d+"/"+f)
		}
	}
	return out
}

// refused are the paths of every form of the folders.
func (x folderTree) refused(folders ...string) map[string]bool {
	out := map[string]bool{}
	for _, p := range x.paths(folders...) {
		out[p] = true
	}
	return out
}

// reading are the paths a call asks for to read a folder of which nothing is stored: up to the form the tree serves.
func (x folderTree) reading(folder string) []string {
	return x.paths(folder)[:slices.Index(x.forms, x.serves)+1]
}

// index is a folder's index, which names acme.
func index(folder string) string {
	return `{"info":{"subdir":"` + folder + `"},"packages":{},"packages.conda":{"acme-1-0.conda":{"name":"acme","version":"1","build":"0","build_number":0}}}`
}

// docs are the indexes of the folders in the form the tree serves.
func (x folderTree) docs(folders ...string) map[string]string {
	out := map[string]string{}
	for _, d := range folders {
		out[d+"/"+x.serves] = index(d)
	}
	return out
}

// folderRemote is a remote of a tree over an engine, asked by calls that are each lent an upstream of their own.
type folderRemote struct {
	folderTree
	f   formats.Format
	h   *Host
	m   *MirrorHost
	eng *folderEngine
	// caches hold the notes.
	caches *cache.Registry
}

// over is a remote of x over eng that remembers an absence for ttl seconds.
func (x folderTree) over(t *testing.T, eng *folderEngine, ttl int) *folderRemote {
	t.Helper()
	r := &folderRemote{folderTree: x, f: x.format(), eng: eng, caches: reg2(t)}
	r.h, r.m = remoteOver(t, r.f, fmt.Sprintf(x.settings, ttl), eng)
	notes, err := NewFolderNotes(r.caches)
	if err != nil {
		t.Fatal(err)
	}
	r.h.o.Bindings.KeepFolderNotes(notes)
	return r
}

// ask is a search or a lookup of name: whether it is found, and the paths the call asked the upstream for.
func (r *folderRemote) ask(t *testing.T, call, name string, lend CatalogueLend) (found bool, asked []string, err error) {
	t.Helper()
	u, err := r.m.CatalogueUpstream(t.Context(), 7, lend)
	if err != nil {
		t.Fatal(err)
	}
	cat, before := r.f.Remote().(formats.Catalogue), len(r.eng.requested)
	if call == "lookup" {
		var p discover.PackageInfo
		p, err = cat.Package(t.Context(), u, name, discover.VersionsRequest{})
		found = p.Found
	} else {
		var p discover.SearchPage
		p, err = cat.Search(t.Context(), u, discover.SearchQuery{Text: name})
		found = slices.ContainsFunc(p.Hits, func(h discover.Hit) bool { return h.Name == name })
	}
	return found, r.eng.requested[before:], err
}

// eachCall runs fn for a search and a lookup of each tree.
func eachCall(t *testing.T, fn func(t *testing.T, x folderTree, call string)) {
	t.Helper()
	for format, x := range folderTrees() {
		for _, call := range []string{"search", "lookup"} {
			t.Run(format+"/"+call, func(t *testing.T) { fn(t, x, call) })
		}
	}
}

// inFolders are the paths of asked that lie in one of folders.
func inFolders(asked, folders []string) []string {
	var out []string
	for _, p := range asked {
		if slices.ContainsFunc(folders, func(d string) bool { return strings.HasPrefix(p, d+"/") }) {
			out = append(out, p)
		}
	}
	return out
}

// TestR_CUR_008_AFolderTheUpstreamHasNotIsAskedForOnce: a search or a lookup asks for no index of a folder that an earlier one found refused
// or missing in every form; the folders read stay readable, and the refusal stays the answer where every folder is refused. Unit tier,
// indexes of under 200 bytes.
func TestR_CUR_008_AFolderTheUpstreamHasNotIsAskedForOnce(t *testing.T) {
	for name, c := range map[string]struct {
		has, refused func(x folderTree) []string
		found        bool
	}{
		"every folder refused":           {refused: func(x folderTree) []string { return x.folders }},
		"the others missing":             {has: func(x folderTree) []string { return x.folders[:2] }, found: true},
		"one read, the others refused":   {has: func(x folderTree) []string { return x.folders[:1] }, refused: func(x folderTree) []string { return x.folders[1:] }, found: true},
		"the first refused, others lack": {has: func(x folderTree) []string { return x.folders[2:] }, refused: func(x folderTree) []string { return x.folders[:1] }, found: true},
	} {
		t.Run(name, func(t *testing.T) {
			eachCall(t, func(t *testing.T, x folderTree, call string) {
				eng := &folderEngine{}
				has := []string{}
				if c.has != nil {
					has = c.has(x)
					eng.has = x.docs(has...)
				}
				if c.refused != nil {
					eng.refused = x.refused(c.refused(x)...)
				}
				unread := slices.DeleteFunc(slices.Clone(x.folders), func(d string) bool { return slices.Contains(has, d) })
				r := x.over(t, eng, 300)
				for i := range 3 {
					found, asked, err := r.ask(t, call, "acme", CatalogueLend{})
					if found != c.found || c.found != (err == nil) || !c.found && !errs.IsUpstreamForbidden(err) {
						t.Errorf("call %d: found %t, %v", i+1, found, err)
					}
					if e, ok := errs.As(err); ok { // the refusal is each caller's own: whoever passes it on may complete it
						if e.Op != "" {
							t.Errorf("call %d got the error of another call", i+1)
						}
						e.Op = "test"
					}
					switch again := inFolders(asked, unread); {
					case i == 0 && len(again) != 3*len(unread):
						t.Errorf("the first call asked for %v, want every form of %v", again, unread)
					case i > 0 && len(again) != 0:
						t.Errorf("call %d asked again for %v", i+1, again)
					}
				}
			})
		})
	}
}

// TestR_CUR_008_ACallTheBudgetEndsIsGoneOnFrom: a call stopped by its budget keeps what it learned: the next one starts with the folder it
// was stopped in, and the calls end in the refusal, or in the empty answer, which then costs nothing. Unit tier, no data.
func TestR_CUR_008_ACallTheBudgetEndsIsGoneOnFrom(t *testing.T) {
	spent := errs.E(errs.RateLimited, errs.CodeCatalogueBudgetExhausted, "The budget is spent.")
	for _, refused := range []bool{true, false} {
		t.Run(map[bool]string{true: "refused", false: "missing"}[refused], func(t *testing.T) {
			eachCall(t, func(t *testing.T, x folderTree, call string) {
				eng := &folderEngine{}
				if refused {
					eng.refused = x.refused(x.folders...)
				}
				r := x.over(t, eng, 300)
				ask := func() ([]string, error) {
					paid := 0
					_, asked, err := r.ask(t, call, "other", CatalogueLend{Spend: func(context.Context) error {
						if paid++; paid > 7 {
							return spent
						}
						return nil
					}})
					return asked, err
				}
				settled := 0
				for range x.folders {
					asked, err := ask()
					if len(asked) == 0 || asked[0] != x.folders[settled]+"/"+x.forms[0] {
						t.Fatalf("after %d settled folders it asked for %v", settled, asked)
					}
					settled += len(asked) / len(x.forms)
					if !errors.Is(err, spent) {
						break
					}
				}
				asked, err := ask()
				if settled != len(x.folders) || len(asked) != 0 || errs.IsUpstreamForbidden(err) != refused || !refused && err != nil {
					t.Errorf("%d folders settled; then it asked for %v: %v", settled, asked, err)
				}
			})
		})
	}
}

// TestR_APK_017_AStoredIndexIsTheDirectorys: a search and a lookup send no request for a directory of which one index is stored, whichever of
// the three. Unit tier, documents of a few bytes.
func TestR_APK_017_AStoredIndexIsTheDirectorys(t *testing.T) {
	x := folderTrees()["apk"]
	for _, form := range x.forms {
		for _, call := range []string{"search", "lookup"} {
			t.Run(form+"/"+call, func(t *testing.T) {
				stored := map[string]string{}
				for _, d := range x.folders {
					stored[d+"/"+form] = "index"
				}
				found, asked, err := x.over(t, &folderEngine{stored: stored, has: maps.Clone(stored)}, 300).ask(t, call, "acme", CatalogueLend{})
				if !found || err != nil || len(asked) != 0 {
					t.Errorf("found %t, %v, asked for %v", found, err, asked)
				}
			})
		}
	}
}

// TestR_CUR_008_WhatANoteOfAFolderHoldsAndWhatEndsIt: the second of two calls, by what the first one found and what changed between them.
// A note holds for notFoundTtlSeconds from its first time and ends with a change of the remote or a flush; a stored copy goes before it; a
// noted refusal needs the proof of the reading, as a fresh one does; a folder is noted only when the upstream's answers settled it. Unit
// tier, indexes of under 200 bytes, a fake clock.
func TestR_CUR_008_WhatANoteOfAFolderHoldsAndWhatEndsIt(t *testing.T) {
	const ttl = 300
	none := func(folderTree) []string { return nil }
	everything := func(x folderTree) []string { return x.paths(x.folders...) }
	first := func(x folderTree) []string { return x.reading(x.folders[0]) }
	allRefused := func(x folderTree) *folderEngine { return &folderEngine{refused: x.refused(x.folders...)} }
	allMissing := func(folderTree) *folderEngine { return &folderEngine{} }
	storedFirst := func(x folderTree) *folderEngine {
		return &folderEngine{stored: x.docs(x.folders[0]), stale: map[string]bool{}, refused: x.refused(x.folders[1:]...)}
	}
	answers := func(status int, header http.Header) func(x folderTree) *folderEngine {
		return func(x folderTree) *folderEngine {
			return &folderEngine{refused: x.refused(x.folders[0]), fails: map[string]*proxy.GetResult{
				x.folders[1] + "/" + x.forms[0]: {Status: status, Header: header},
			}}
		}
	}
	stopped := func(x folderTree) []string { return x.paths(x.folders[1])[:1] }
	const found, empty, denied, fails = "found", "empty", "the refusal", "another error"
	for _, c := range []struct {
		name string
		// apk marks a case of Alpine's directories alone.
		apk    bool
		eng    func(x folderTree) *folderEngine
		noTTL  bool
		change func(t *testing.T, r *folderRemote, call string)
		// absent asks for a name no folder lists.
		absent bool
		// asked are the paths of the second call, and want is its answer; lookup is a lookup's where it differs from a search's.
		asked        func(x folderTree) []string
		want, lookup string
	}{
		{name: "past the period", eng: allRefused, change: func(_ *testing.T, r *folderRemote, _ string) {
			r.eng.refused, r.eng.has = r.refused(r.folders[1:]...), r.docs(r.folders[0])
			time.Sleep(ttl * time.Second)
		}, asked: func(x folderTree) []string { return slices.Concat(x.reading(x.folders[0]), x.paths(x.folders[1:]...)) }, want: found},
		{name: "a call in between", eng: allRefused, change: func(t *testing.T, r *folderRemote, call string) {
			time.Sleep((ttl - 1) * time.Second)
			if _, asked, err := r.ask(t, call, "acme", CatalogueLend{}); len(asked) != 0 || !errs.IsUpstreamForbidden(err) {
				t.Errorf("within the period it asked for %v: %v", asked, err)
			}
			time.Sleep(time.Second)
		}, asked: everything, want: denied},
		{name: "notFoundTtlSeconds 0", eng: allRefused, noTTL: true, asked: everything, want: denied},
		{name: "another configuration", eng: allRefused, change: func(_ *testing.T, r *folderRemote, _ string) {
			repo := r.h.o.Repos.(byIDReader).repo
			repo.Version++
			r.h.o.Repos = byIDReader{repo: repo}
		}, asked: everything, want: denied},
		{
			name: "a flush", eng: allMissing, change: func(_ *testing.T, r *folderRemote, _ string) { r.caches.FlushAll(cache.ReasonAdmin) },
			absent: true, asked: everything, want: empty,
		},
		{name: "an index of a refused folder stored meanwhile", eng: allRefused, change: func(_ *testing.T, r *folderRemote, _ string) {
			r.eng.stored = r.docs(r.folders[1])
		}, asked: none, want: found},
		{name: "an index of a missing folder stored meanwhile", eng: allMissing, change: func(_ *testing.T, r *folderRemote, _ string) {
			r.eng.stored = r.docs(r.folders[1])
		}, asked: none, want: found},
		{name: "the read folder past its period, 304", eng: storedFirst, change: func(_ *testing.T, r *folderRemote, _ string) {
			r.eng.stale[r.folders[0]+"/"+r.serves], r.eng.control = true, http.StatusNotModified
		}, asked: first, want: found},
		{name: "the read folder past its period, 403", eng: storedFirst, change: func(_ *testing.T, r *folderRemote, _ string) {
			r.eng.stale[r.folders[0]+"/"+r.serves], r.eng.control = true, http.StatusForbidden
		}, asked: first, want: denied},
		{name: "every folder missing", eng: allMissing, absent: true, asked: none, want: empty},
		{
			name: "some refused, the rest missing", eng: func(x folderTree) *folderEngine { return &folderEngine{refused: x.refused(x.folders[1])} },
			asked: none, want: denied,
		},
		{name: "a name the read folder does not list, beside refused ones", eng: func(x folderTree) *folderEngine {
			return &folderEngine{has: x.docs(x.folders[0]), refused: x.refused(x.folders[1:]...)}
		}, absent: true, asked: first, want: empty, lookup: denied},
		{name: "a name the read folder does not list, beside missing ones", eng: func(x folderTree) *folderEngine {
			return &folderEngine{has: x.docs(x.folders[0])}
		}, absent: true, asked: first, want: empty},
		{name: "one form refused, the others missing", eng: func(x folderTree) *folderEngine {
			refused := map[string]bool{}
			for _, d := range x.folders {
				refused[d+"/"+x.forms[1]] = true
			}
			return &folderEngine{refused: refused}
		}, asked: none, want: denied},
		{name: "the last form found, the others refused", eng: func(x folderTree) *folderEngine {
			d := x.folders[0]
			return &folderEngine{has: map[string]string{d + "/" + x.forms[2]: index(d)}, refused: map[string]bool{d + "/" + x.forms[0]: true, d + "/" + x.forms[1]: true}}
		}, asked: func(x folderTree) []string { return x.paths(x.folders[0]) }, want: found},
		{name: "the last form found, the others missing", eng: func(x folderTree) *folderEngine {
			return &folderEngine{has: map[string]string{x.folders[0] + "/" + x.forms[2]: index(x.folders[0])}}
		}, asked: func(x folderTree) []string { return x.paths(x.folders[0]) }, want: found},
		{name: "a 401", eng: answers(http.StatusUnauthorized, http.Header{}), asked: stopped, want: fails},
		{name: "a 403 with Retry-After", eng: answers(http.StatusForbidden, http.Header{"Retry-After": {"5"}}), asked: stopped, want: fails},
		{name: "a 500", eng: answers(http.StatusInternalServerError, http.Header{}), asked: stopped, want: fails},

		{name: "the second index there", apk: true, eng: func(x folderTree) *folderEngine {
			return &folderEngine{has: map[string]string{x.folders[0] + "/" + x.forms[1]: "index"}}
		}, asked: func(x folderTree) []string { return x.paths(x.folders[0])[:2] }, want: found},
		{name: "a later index within its period beside one past it", apk: true, eng: func(x folderTree) *folderEngine {
			main := x.paths(x.folders[0])
			return &folderEngine{stored: map[string]string{main[0]: "v2", main[1]: "v3"}, stale: map[string]bool{main[0]: true}, refused: x.refused(x.folders[1])}
		}, asked: none, want: found},
		{name: "a later index within its period beside a deleted one", apk: true, eng: func(x folderTree) *folderEngine {
			main := x.paths(x.folders[0])
			return &folderEngine{stored: map[string]string{main[0]: "v2", main[2]: "adb"}, deleted: map[string]bool{main[0]: true}, refused: x.refused(x.folders[1])}
		}, asked: none, want: found},
		{name: "two indexes past their period", apk: true, eng: func(x folderTree) *folderEngine {
			main := x.paths(x.folders[0])
			return &folderEngine{
				stored: map[string]string{main[0]: "larger", main[1]: "small"}, stale: map[string]bool{main[0]: true, main[1]: true},
				control: http.StatusNotModified, refused: x.refused(x.folders[1]),
			}
		}, asked: func(x folderTree) []string { return x.paths(x.folders[0])[1:2] }, want: found},
		{name: "stored indexes of an upstream that answers 500", apk: true, eng: func(x folderTree) *folderEngine {
			e := &folderEngine{stored: x.docs(x.folders...), fails: map[string]*proxy.GetResult{}}
			for _, p := range x.paths(x.folders...) {
				e.fails[p] = &proxy.GetResult{Status: http.StatusInternalServerError, Header: http.Header{}}
			}
			return e
		}, asked: none, want: found},
	} {
		t.Run(c.name, func(t *testing.T) {
			eachCall(t, func(t *testing.T, x folderTree, call string) {
				if c.apk && x.forms[0] != apk.IndexV2 {
					t.Skip("a case of Alpine's directories")
				}
				synctest.Test(t, func(t *testing.T) {
					seconds, name := ttl, "acme"
					if c.noTTL {
						seconds = 0
					}
					if c.absent {
						name = "other"
					}
					r := x.over(t, c.eng(x), seconds)
					_, _, _ = r.ask(t, call, name, CatalogueLend{}) // the second call's answer is what is judged
					if c.change != nil {
						c.change(t, r, call)
					}
					there, asked, err := r.ask(t, call, name, CatalogueLend{})
					got := map[bool]string{true: found, false: empty}[there]
					switch {
					case errs.IsUpstreamForbidden(err):
						got = denied
					case err != nil:
						got = fails
					}
					want := c.want
					if call == "lookup" && c.lookup != "" {
						want = c.lookup
					}
					if got != want || !slices.Equal(asked, c.asked(x)) {
						t.Errorf("%s (%v) after asking for %v; want %s after %v", got, err, asked, want, c.asked(x))
					}
				})
			})
		})
	}
}

// TestR_CUR_008_ANotFoundOfQuadersOwnNotesNoFolder: an Alpine directory is noted as missing where the upstream answered 404 to its indexes,
// not where Quader itself did not ask: for a path the format does not request, and of a disabled remote, whose stored rows stay the answer.
// Unit tier, no data.
func TestR_CUR_008_ANotFoundOfQuadersOwnNotesNoFolder(t *testing.T) {
	x := folderTrees()["apk"]
	for _, call := range []string{"search", "lookup"} {
		t.Run("a path the format does not ask for/"+call, func(t *testing.T) {
			x := x
			own := "v3/main/-x"
			x.settings = strings.Replace(x.settings, x.folders[1], own, 1)
			r := x.over(t, &folderEngine{}, 300)
			for i, want := range [][]string{x.paths(x.folders[0], own, x.folders[2]), x.paths(own)} {
				if _, asked, err := r.ask(t, call, "other", CatalogueLend{}); err != nil || !slices.Equal(asked, want) {
					t.Errorf("call %d asked for %v, %v; want %v", i+1, asked, err, want)
				}
			}
		})
		t.Run("a disabled remote/"+call, func(t *testing.T) {
			r := x.over(t, &folderEngine{}, 300)
			disable := func(disabled bool) {
				repo := r.h.o.Repos.(byIDReader).repo
				repo.Disabled = disabled
				r.h.o.Repos = byIDReader{repo: repo}
			}
			disable(true)
			if found, asked, err := r.ask(t, call, "acme", CatalogueLend{}); !found || err != nil || len(asked) != 0 {
				t.Errorf("disabled: found %t, %v, asked for %v", found, err, asked)
			}
			disable(false)
			if _, asked, err := r.ask(t, call, "acme", CatalogueLend{}); err != nil || !slices.Equal(asked, x.paths(x.folders...)) {
				t.Errorf("enabled it asked for %v, %v; want every index", asked, err)
			}
		})
	}
}

// TestR_CUR_008_AWithheldCallMeetsNoNote: a call the search guard withholds is refused by its spender beside noted folders, not answered with
// the upstream's refusal, and notes nothing; one over Alpine's stored indexes answers what they list. Unit tier, no data.
func TestR_CUR_008_AWithheldCallMeetsNoNote(t *testing.T) {
	withheld := CatalogueLend{Withheld: true, Spend: func(context.Context) error { return discover.ErrWithheld }}
	eachCall(t, func(t *testing.T, x folderTree, call string) {
		r := x.over(t, &folderEngine{refused: x.refused(x.folders...)}, 300)
		if _, _, err := r.ask(t, call, "acme", CatalogueLend{}); !errs.IsUpstreamForbidden(err) {
			t.Fatal(err)
		}
		if _, asked, err := r.ask(t, call, "acme", withheld); !errors.Is(err, discover.ErrWithheld) || len(asked) != 0 {
			t.Errorf("beside noted folders: %v, asked for %v", err, asked)
		}
		u, err := r.m.CatalogueUpstream(t.Context(), 7, withheld)
		if err != nil {
			t.Fatal(err)
		}
		r.caches.FlushAll(cache.ReasonAdmin)
		u.(discover.Noting).NoteFolder(x.folders[0], nil)
		if _, asked, _ := r.ask(t, call, "acme", CatalogueLend{}); len(asked) != len(x.paths(x.folders...)) {
			t.Errorf("after a withheld call it asked for %v, want every folder", asked)
		}
		if x.forms[0] != apk.IndexV2 {
			return // a Conda subdir's stored index is read after its other forms were asked for
		}
		r.eng.stored = x.docs(x.folders...)
		if found, asked, err := r.ask(t, call, "acme", withheld); !found || err != nil || len(asked) != 0 {
			t.Errorf("over stored indexes: found %t, %v, asked for %v", found, err, asked)
		}
	})
}

// TestR_CUR_008_ABackgroundRunAsksPastTheNotes: a download's plan and a mirror pass ask the upstream for the folders the catalogue noted, and
// for every index of an Alpine directory. Unit tier, indexes of under 200 bytes.
func TestR_CUR_008_ABackgroundRunAsksPastTheNotes(t *testing.T) {
	for format, x := range folderTrees() {
		t.Run(format, func(t *testing.T) {
			r := x.over(t, &folderEngine{has: x.docs(x.folders[0])}, 300)
			if found, _, err := r.ask(t, "search", "acme", CatalogueLend{}); !found || err != nil {
				t.Fatalf("found %t, %v", found, err)
			}
			run, err := r.h.BackgroundUpstream(t.Context(), formats.RepoRef{ID: 7})
			if err != nil {
				t.Fatal(err)
			}
			every := x.paths(x.folders...)
			if _, found, err := r.f.Remote().(formats.Catalogue).VersionProbe(t.Context(), run, "acme", map[string]string{"conda": "1", "apk": "1-r0"}[format]); !found || err != nil {
				t.Errorf("a download's plan: found %t, %v", found, err)
			}
			if !slices.Equal(r.eng.fetched, every) {
				t.Errorf("a download's plan asked for %v, want %v", r.eng.fetched, every)
			}
			lister, ok := r.f.Remote().(discover.Lister)
			if !ok {
				return
			}
			repo := r.h.o.Repos.(byIDReader).repo
			rem, err := proxy.NewRemote(repo)
			if err != nil {
				t.Fatal(err)
			}
			pass, err := r.m.newPassUpstream(repo, rem, mirror.Pass{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			r.eng.fetched = nil
			if _, err := lister.MirrorNames(t.Context(), pass, discover.PageRequest{Method: discover.MethodListing}); err != nil || !slices.Equal(r.eng.fetched, every) {
				t.Errorf("a mirror pass asked for %v, %v, want %v", r.eng.fetched, err, every)
			}
		})
	}
}

// TestR_REPO_048_TheCheckReadsNoNoteOfTheCatalogue: a note of the upstream catalogue lets no first publish pass: the shadowing check asks the
// upstream for the directory's indexes all the same. Unit tier, no data.
func TestR_REPO_048_TheCheckReadsNoNoteOfTheCatalogue(t *testing.T) {
	for name, refusal := range map[string]*errs.Error{"missing": nil, "refused": errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "refused")} {
		t.Run(name, func(t *testing.T) {
			u, caches := &dirUpstream{s: &dirNameServer{}, has: map[string]virtual.ProbeOutcome{"a/v2": virtual.Undetermined}}, reg2(t)
			notes, err := NewFolderNotes(caches)
			if err != nil {
				t.Fatal(err)
			}
			notes.put(folderKey{remote: 7, version: 1, folder: "a"}, folderNote{end: time.Now().Add(time.Hour), refusal: refusal})
			n := dirServersOn(u, nil, caches)
			pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "a"}, dirExposure(t, 1, 600), "mine", virtual.Asking{})
			if err != nil || pr.Outcome != virtual.Undetermined || len(u.paths()) != 1 {
				t.Errorf("%+v, %v after asking for %v; want the upstream's own answer", pr, err, u.paths())
			}
		})
	}
}
