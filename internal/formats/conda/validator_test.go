package conda

import (
	"bytes"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// datedAt checks the times an index states: Last-Modified and, of a shard index that was sent, created_at. The zero time is none.
func datedAt(t *testing.T, what, name string, h http.Header, body []byte, want time.Time) {
	t.Helper()
	text := ""
	if !want.IsZero() {
		text = want.Format(http.TimeFormat)
	}
	if got := h.Get("Last-Modified"); got != text {
		t.Errorf("%s: Last-Modified %q, want %q", what, got, text)
	}
	if name != FileShardIndex || len(body) == 0 {
		return
	}
	ix, err := repodata.ReadShardIndex(t.Context(), body, shardLimits())
	if err != nil {
		t.Fatal(err)
	}
	if !ix.Info.CreatedAt.Equal(want) {
		t.Errorf("%s: created_at %s, want %s", what, ix.Info.CreatedAt, want)
	}
}

// TestR_CONDA_010_AnIndexIsNamedAndDatedByWhatItShows: the validator and the dates of a local repository's index, for a caller who reads
// some of its names, are of what it lists. A change of another name moves neither, and the earlier validator is answered 304; a change of a
// name shown moves both; a removal gives a new validator while the date steps back to the newest shard left. An index that lists nothing
// states no date; one past the held bound is dated and has no validator. A caller who reads the whole repository gets the revision's.
// Unit tier, five packages of a few hundred bytes, milliseconds.
func TestR_CONDA_010_AnIndexIsNamedAndDatedByWhatItShows(t *testing.T) {
	const mine, second, other = "acme-shown", "acme-second", "acme-other"
	for _, name := range indexNames {
		t.Run(name, func(t *testing.T) {
			var shown []string // nil: the whole repository
			o := hostOptions()
			o.Allow = func(g formats.Target) error {
				if cp, ok := parsePath(g.Path); shown != nil && ok && cp.kind == kindFile && !slices.Contains(shown, cp.file.Name) {
					return notFound(g.Path)
				}
				return nil
			}
			f := New()
			h := formattest.NewHost(f, o)
			tw := twinOf(h)
			f.now = tw.clock
			hour := func(n int) time.Time { return time.Date(2026, 1, 2, 3+n, 4, 5, 0, time.UTC) }
			at := hour(0)
			tw.now = func() time.Time { return at }
			spec := func(pkg, version string) condatest.Spec {
				return condatest.Spec{Name: pkg, Version: version, Build: "h0_0", Subdir: "linux-64"}
			}
			upload := func(pkg, version string, when int) {
				t.Helper()
				at = hour(when)
				if err := uploaded(spec(pkg, version))(h); err != nil {
					t.Fatal(err)
				}
			}
			ask := func(what, path, etag string, want int, date time.Time, reads ...string) string {
				t.Helper()
				shown = reads
				defer func() { shown = nil }()
				r, err := get(h, path, revalidate(etag))
				must(t, r, err, want)
				datedAt(t, what, name, r.Header(), r.Body.Bytes(), date)
				return r.Header().Get("ETag")
			}
			path := "linux-64/" + name

			upload(mine, "1.0", 0)
			upload(other, "1.0", 1)
			first := ask("the first index", path, "", http.StatusOK, hour(0), mine)
			upload(other, "2.0", 2)
			upload(second, "1.0", 3)
			if again := ask("another name changed", path, first, http.StatusNotModified, hour(0), mine); again != first || first == "" {
				t.Errorf("the validator %q became %q", first, again)
			}
			upload(mine, "2.0", 4)
			if again := ask("the name changed", path, first, http.StatusOK, hour(4), mine); again == first {
				t.Error("a change of a name shown left the validator")
			}

			whole := ask("the whole repository", path, "", http.StatusOK, hour(4))
			ask("the whole repository again", path, whole, http.StatusNotModified, hour(4))

			both := ask("two names", path, "", http.StatusOK, hour(4), mine, second)
			at = hour(5)
			gone := []string{"linux-64/" + condatest.FileName(spec(mine, "1.0")), "linux-64/" + condatest.FileName(spec(mine, "2.0"))}
			rq, err := h.NewRequest(t.Context(), http.MethodGet, gone[0], nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := h.Remove(t.Context(), rq, "delete", gone...); err != nil {
				t.Fatal(err)
			}
			if again := ask("the newer name is gone", path, both, http.StatusOK, hour(3), mine, second); again == both {
				t.Error("a removal left the validator")
			}
			ask("nothing shown", noarch+"/"+name, "", http.StatusOK, time.Time{}, mine)

			if name == FileShardIndex {
				return
			}
			f.bounds.HeldIndex = 16
			if etag := ask("past the held bound", path, "", http.StatusOK, hour(3), second); etag != "" {
				t.Errorf("an index sent while it is written has the validator %s", etag)
			}
		})
	}
}

// TestR_CONDA_017_AnIndexMadeForOneRequestStatesNoTime: an index of a virtual repository made for the request of a caller who is shown a part
// of a member states no time: a change of a local member that touches no name shown leaves its bytes and its validator, and neither a 200, a
// 304 nor a HEAD has a Last-Modified. A change of what it is shown moves the validator. An index kept for a read set, and that of a caller
// who reads every member whole, are dated. Unit tier, packages of a few hundred bytes, milliseconds.
func TestR_CONDA_017_AnIndexMadeForOneRequestStatesNoTime(t *testing.T) {
	x := newViewFixture(t, heldIndexBytes)
	alone := viewCaller{local: only("acme-hello"), remote: only("acme-other")}
	x.caller = alone
	etag := x.get(FileShardIndex, "", http.StatusOK).Header().Get("ETag")

	// A name the caller is not shown changes in the local member: its revision rises, and with it the member's time.
	x.tw.now = func() time.Time { return time.Date(2036, 1, 2, 3, 4, 5, 0, time.UTC) }
	if _, err := x.tw.RaiseRevision(t.Context(), nil, 10); err != nil {
		t.Fatal(err)
	}
	if got := x.get(FileShardIndex, etag, http.StatusNotModified); got.Header().Get("ETag") != etag {
		t.Errorf("the validator %s became %s", etag, got.Header().Get("ETag"))
	} else {
		datedAt(t, "304", FileShardIndex, got.Header(), nil, time.Time{})
	}
	for _, name := range indexNames {
		w := x.get(name, "", http.StatusOK)
		datedAt(t, "GET "+name, name, w.Header(), w.Body.Bytes(), time.Time{})
		head, err := x.send(http.MethodHead, "", noarch+"/"+name, "")
		if err != nil || head.Code != http.StatusOK {
			t.Fatal(head.Code, err)
		}
		datedAt(t, "HEAD "+name, name, head.Header(), nil, time.Time{})
		for what, c := range map[string]viewCaller{"kept for a read set": {remote: only("acme-other"), set: "other"}, "every member whole": {}} {
			x.caller = c
			if w := x.get(name, "", http.StatusOK); w.Header().Get("Last-Modified") == "" {
				t.Errorf("%s: the index %s is without a date", name, what)
			}
		}
		x.caller = alone
	}
	x.caller.local = among("acme-hello", "acme-tool")
	x.get(FileShardIndex, etag, http.StatusOK)
}

// TestR_CONDA_015_AFilteredIndexWithoutAReadSetStatesNoTime: a remote's classic index filtered for a caller whose read has no read set is
// sent without a validator and without a time; one kept for a read set has both. Unit tier, the kit's upstream of two packages, milliseconds.
func TestR_CONDA_015_AFilteredIndexWithoutAReadSetStatesNoTime(t *testing.T) {
	for _, ruled := range []bool{false, true} {
		who := formattest.Reader{Reads: only(kitPackage)}
		h, up := viewHost(t, ruled, heldIndexBytes, &who)
		up.fetched = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		for _, name := range indexNames[1:] {
			for _, set := range []string{"", "kit"} {
				who.Set = set
				r, err := get(h, noarch+"/"+name)
				got := must(t, r, err, http.StatusOK).Header()
				if kept := set != ""; (got.Get("Last-Modified") != "") != kept || (got.Get("ETag") != "") != kept {
					t.Errorf("%s, rules %v, read set %q: %v", name, ruled, set, got)
				}
			}
		}
	}
}

// TestR_CONDA_010_AnIndexMadeForOneCallerIsNamedByItsBytes: the index of a local and of a remote repository for a caller who reads one of two
// names has one validator for one set of bytes: a change of the repository's settings and a new version of the other name leave it, and it is
// answered 304. Unit tier, packages of a few hundred bytes, milliseconds.
func TestR_CONDA_010_AnIndexMadeForOneCallerIsNamedByItsBytes(t *testing.T) {
	current := func(t *testing.T, h *formattest.Host, path string, changes map[string]func()) {
		t.Helper()
		r, err := get(h, path)
		first := must(t, r, err, http.StatusOK)
		etag := first.Header().Get("ETag")
		for what, change := range changes {
			change()
			r, err := get(h, path)
			if again := must(t, r, err, http.StatusOK); !bytes.Equal(again.Body.Bytes(), first.Body.Bytes()) || again.Header().Get("ETag") != etag {
				t.Errorf("%s, %s: the validator %q became %q, the same bytes: %v", path, what, etag, again.Header().Get("ETag"),
					bytes.Equal(again.Body.Bytes(), first.Body.Bytes()))
			}
			if r, err := get(h, path, revalidate(etag)); err != nil || r.Code != http.StatusNotModified {
				t.Errorf("%s, %s: the revalidation: %d, %v, want 304", path, what, r.Code, err)
			}
		}
	}
	spec := func(pkg, version string) condatest.Spec {
		return condatest.Spec{Name: pkg, Version: version, Build: "h0_0", Subdir: "linux-64"}
	}
	for _, name := range indexNames {
		t.Run("local "+name, func(t *testing.T) {
			o := hostOptions()
			o.Allow = func(g formats.Target) error {
				if cp, ok := parsePath(g.Path); ok && cp.kind == kindFile && cp.file.Name == "acme-other" && slices.Contains(g.Actions, formats.ActionRead) {
					return notFound(g.Path)
				}
				return nil
			}
			h := formattest.NewHost(New(), o)
			for _, s := range []condatest.Spec{spec("acme-shown", "1.0"), spec("acme-other", "1.0")} {
				if err := uploaded(s)(h); err != nil {
					t.Fatal(err)
				}
			}
			current(t, h, "linux-64/"+name, map[string]func(){
				"the settings changed": func() { h.SetPatterns(t, nil, nil) },
				"another name's new version": func() {
					if err := uploaded(spec("acme-other", "2.0"))(h); err != nil {
						t.Fatal(err)
					}
				},
			})
		})
	}
	t.Run("remote", func(t *testing.T) {
		who := formattest.Reader{Reads: only(kitPackage)}
		h, up := viewHost(t, false, heldIndexBytes, &who)
		path := noarch + "/" + FileShardIndex
		current(t, h, path, map[string]func(){
			"the settings changed": func() { h.SetPatterns(t, nil, nil) },
			"another name's new version": func() {
				ix, err := repodata.ReadShardIndex(t.Context(), up.Docs[path], shardLimits())
				if err != nil {
					t.Fatal(err)
				}
				ix.Shards["acme-other"] = [32]byte{1}
				if up.Docs[path], err = repodata.WriteShardIndex(ix); err != nil {
					t.Fatal(err)
				}
			},
		})
	})
}
