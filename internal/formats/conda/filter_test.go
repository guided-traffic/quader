package conda

import (
	"bytes"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// TestR_CONDA_015_ACallersFilterOverARemotesIndex: a caller whose read depends on the name gets a remote's shard index with the names it
// may read, each by the hash the index the remote serves names, and a classic index of the records of those names (R-CONDA-015,
// Q-CONDA-47). A fake index of three names.
func TestR_CONDA_015_ACallersFilterOverARemotesIndex(t *testing.T) {
	served, err := repodata.WriteShardIndex(repodata.ShardIndex{
		Info:   repodata.IndexInfo{Subdir: noarch},
		Shards: map[string][32]byte{"acme-a": {1}, "acme-b": {2}, "other": {3}},
	})
	if err != nil {
		t.Fatal(err)
	}
	mine := func(name string) bool { return name != "other" }
	body, err := filterIndex(served, mine)
	if err != nil {
		t.Fatal(err)
	}
	ix, err := repodata.ReadShardIndex(body, untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if got := slices.Sorted(maps.Keys(ix.Shards)); !slices.Equal(got, []string{"acme-a", "acme-b"}) || ix.Shards["acme-b"] != [32]byte{2} {
		t.Errorf("the caller's index lists %v with %x", got, ix.Shards["acme-b"])
	}
	if ix.Info.BaseURL != "" || ix.Info.ShardsBaseURL != "" || ix.Info.Subdir != noarch {
		t.Errorf("the caller's index's info is %+v", ix.Info)
	}

	if classicKeep(nil, nil) != nil {
		t.Error("a remote without rules read by a caller who reads it whole filters its classic index")
	}
	keep := classicKeep(nil, mine)
	for _, c := range []struct {
		file string
		want bool
	}{{"acme-a-1.0-0.conda", true}, {"other-1.0-0.tar.bz2", false}} {
		fn, err := condapkg.ParseFileName(c.file)
		if err != nil {
			t.Fatal(err)
		}
		if keep(fn) != c.want {
			t.Errorf("the classic index keeps %s: %v, want %v", c.file, !c.want, c.want)
		}
	}
}

// commitWhileRead makes the twin store, before the first page of the next classic index, version 2.0 of the package of repository repoID
// that has version 1.0, and returns its file name.
func commitWhileRead(t *testing.T, tw *twin, repoID int64, name string) string {
	t.Helper()
	r := storedRecord(t, tw, repoID, name)
	r.ItemID, r.Version = 1_000, "2.0"
	r.File = condatest.FileName(condatest.Spec{Name: name, Version: "2.0", Build: r.Build})
	r.JSON = bytes.ReplaceAll(r.JSON, []byte(`"1.0"`), []byte(`"2.0"`))
	tw.beforePage = func() {
		tw.beforePage, tw.records[r.ItemID] = nil, r
	}
	return r.File
}

func storedRecord(t *testing.T, tw *twin, repoID int64, name string) rows.Record {
	t.Helper()
	for _, r := range tw.records {
		if r.RepoID == repoID && r.Name == name {
			return r
		}
	}
	t.Fatalf("no record of %s", name)
	return rows.Record{}
}

// TestR_CONDA_010_AClassicIndexListsTheFilesItsFilterDecided: a file stored after the caller's filter read the subdir, and before the
// classic index reads its rows, is not in that index: of a local repository and of a virtual one's merge, for a caller whose read depends
// on the file, as under a grant with a path pattern. The next index is of the filter's new answer. Unit tier, packages of a few hundred bytes, milliseconds.
func TestR_CONDA_010_AClassicIndexListsTheFilesItsFilterDecided(t *testing.T) {
	old := condatest.Spec{Name: "acme-hello", Version: "1.0", Build: "py_0", Noarch: "python"}
	check := func(t *testing.T, body []byte, late string) {
		t.Helper()
		if !bytes.Contains(body, []byte(condatest.FileName(old))) || bytes.Contains(body, []byte(late)) {
			t.Errorf("the index lists %s: %v, and %s, which no filter decided: %v", condatest.FileName(old),
				bytes.Contains(body, []byte(condatest.FileName(old))), late, bytes.Contains(body, []byte(late)))
		}
	}
	for _, name := range indexNames[1:] {
		t.Run("local "+name, func(t *testing.T) {
			o := hostOptions()
			o.Allow = func(g formats.Target) error {
				if g.Version == "2.0" {
					return notFound(g.Path)
				}
				return nil
			}
			h := formattest.NewHost(New(), o)
			tw := twinOf(h)
			if err := uploaded(old)(h); err != nil {
				t.Fatal(err)
			}
			late := commitWhileRead(t, tw, h.Ref().ID, "acme-hello")
			r, err := get(h, noarch+"/"+name)
			check(t, plainOf(t, name, must(t, r, err, http.StatusOK).Body.Bytes()), late)
			if tw.beforePage != nil {
				t.Fatal("the file was not stored while the index was made")
			}
			// Its name is shown whole or not at all, and the caller may not read one of its files.
			r, err = get(h, noarch+"/"+name)
			if got := listed(t, name, must(t, r, err, http.StatusOK).Body.Bytes()); len(got) != 0 {
				t.Errorf("the next index lists %v", got)
			}
		})
		t.Run("virtual "+name, func(t *testing.T) {
			x := newViewFixture(t, heldIndexBytes)
			x.caller, x.unread = viewCaller{local: among("acme-hello"), remote: among("acme-other"), set: "other"}, "2.0"
			late := commitWhileRead(t, x.tw, 10, "acme-hello")
			check(t, plainOf(t, name, x.get(name, "", http.StatusOK).Body.Bytes()), late)
			if x.tw.beforePage != nil {
				t.Fatal("the file was not stored while the index was made")
			}
		})
	}
}

// heldAtWrite is an answer that notes what the request has charged when its bytes are written.
type heldAtWrite struct {
	*httptest.ResponseRecorder
	log  *chargeLog
	held int64
}

func (w *heldAtWrite) Write(p []byte) (int, error) {
	w.held = w.log.held
	return w.ResponseRecorder.Write(p)
}

// TestR_CONDA_010_WhatTheCallersFilterHoldsIsCharged: the files a caller's filter let pass are charged to the request until its answer ends,
// for an index of a local repository and of a virtual one; a replica without room answers 503 before the status line, and nothing stays
// charged. Unit tier, packages of under a kilobyte, milliseconds.
func TestR_CONDA_010_WhatTheCallersFilterHoldsIsCharged(t *testing.T) {
	f, h, _ := fiveHost(t, true)
	x := newViewFixture(t, heldIndexBytes)
	x.caller = viewCaller{local: among("acme-hello")}
	for _, c := range []struct {
		name, path string
		host       formats.Host
		f          *Format
		h          *formattest.Host
	}{{"local", "linux-64/" + FileShardIndex, h, f, h}, {"virtual", noarch + "/" + FileShardIndex, viewHostOf{x.h, x}, x.f, x.h}} {
		ask := func(refuse int64) (*heldAtWrite, error) {
			w := &heldAtWrite{ResponseRecorder: httptest.NewRecorder(), log: &chargeLog{refuse: refuse}}
			ctx := workmem.With(t.Context(), w.log)
			rq, err := c.h.NewRequest(ctx, http.MethodGet, c.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			rq.Host = c.host
			return w, c.f.handleShardIndex(ctx, rq, w)
		}
		if _, err := ask(0); err != nil { // the virtual repository's choice, charged on its own, is kept
			t.Fatal(err)
		}
		if w, err := ask(0); err != nil || w.held != classicChargeStep || w.log.held != 0 {
			t.Errorf("%s: %v, %d bytes charged while the answer is written, %d after it", c.name, err, w.held, w.log.held)
		}
		if w, err := ask(classicChargeStep); errs.KindOf(err) != errs.Unavailable || w.Body.Len() != 0 || len(w.Header()) != 0 || w.log.held != 0 {
			t.Errorf("%s, without room: %v, %d bytes sent, headers %v, %d bytes charged", c.name, err, w.Body.Len(), w.Header(), w.log.held)
		}
	}
}

// TestR_CONDA_017_AShardIsSentWithoutTheCallersFilter: what the caller's filter holds decides whether the caller sees a shard of a virtual
// repository, and is given back before the shard is sent, at its client's pace. Unit tier, a shard of under a kilobyte, milliseconds.
func TestR_CONDA_017_AShardIsSentWithoutTheCallersFilter(t *testing.T) {
	x := newViewFixture(t, heldIndexBytes)
	x.caller = viewCaller{local: among("acme-hello")}
	ix, err := repodata.ReadShardIndex(x.get(FileShardIndex, "", http.StatusOK).Body.Bytes(), shardLimits())
	if err != nil {
		t.Fatal(err)
	}
	w := &heldAtWrite{ResponseRecorder: httptest.NewRecorder(), log: &chargeLog{}, held: -1}
	ctx := workmem.With(t.Context(), w.log)
	rq, err := x.h.NewRequest(ctx, http.MethodGet, shardPath(noarch, ix.Shards["acme-hello"]), nil)
	if err != nil {
		t.Fatal(err)
	}
	rq.Host = viewHostOf{x.h, x}
	if err := x.f.handleShard(ctx, rq, w); err != nil || w.Body.Len() == 0 {
		t.Fatalf("the shard: %v, %d bytes", err, w.Body.Len())
	}
	if !slices.Contains(w.log.charges, int64(classicChargeStep)) || w.held != 0 || w.log.held != 0 {
		t.Errorf("charged %v, %d bytes while the shard is sent, %d after it", w.log.charges, w.held, w.log.held)
	}
}
