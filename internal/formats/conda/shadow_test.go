package conda

import (
	"bytes"
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// portHost is the Host the shadowing check hands a NameServer: the data ports, the reading cache and nothing else.
type portHost struct {
	formats.Host
	st       Store
	readings formattest.Readings
}

func (h *portHost) FormatData(formats.ID) any      { return h.st }
func (h *portHost) Readings() formats.ReadingCache { return &h.readings }

// shardIndexOf is a subdir's shard index that lists names.
func shardIndexOf(t *testing.T, subdir string, names ...string) []byte {
	t.Helper()
	shards := map[string][32]byte{}
	for i, n := range names {
		shards[n] = [32]byte{byte(i + 1)}
	}
	ix, err := repodata.WriteShardIndex(repodata.ShardIndex{Info: repodata.IndexInfo{Subdir: subdir}, Shards: shards})
	if err != nil {
		t.Fatal(err)
	}
	return ix
}

// TestR_CONDA_016_TheShadowingCheckReadsTheStoredIndexes: a remote serves a name its stored shard index lists, one a subdir's classic index
// lists where the remote stores no shard index of that subdir, and one it holds a version of; it does not serve a name none of them names,
// nor one only a subdir's classic index lists beside that subdir's shard index, and a question that names no path is never open
// (R-CONDA-016, Q-CONDA-49). Indexes of a few hundred bytes.
func TestR_CONDA_016_TheShadowingCheckReadsTheStoredIndexes(t *testing.T) {
	const repo = int64(7)
	tw := newTwin()
	classic := func(subdir string, files ...string) []byte {
		var b bytes.Buffer
		w := repodata.NewWriter(&b, subdir)
		for _, f := range files {
			if err := w.Add(condapkg.Conda, f, []byte(`{"name":"x"}`)); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		z, err := repodata.Compress(b.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		return z
	}
	tw.storeDocument(repo, "noarch/"+FileShardIndex, shardIndexOf(t, noarch, "acme-sharded"))
	tw.storeDocument(repo, "noarch/"+FileRepodataZst, classic(noarch, "acme-classic-only-1.0-0.conda"))
	tw.storeDocument(repo, "linux-64/"+FileRepodataZst, classic("linux-64", "acme-tool-2.0-h0_0.conda"))
	if err := tw.PutRecord(context.Background(), nil, rows.Record{
		ItemID: 1, RepoID: repo, Subdir: noarch, File: "acme-held-1.0-0.conda", Name: "acme-held", Version: "1.0", Build: "0",
		State: rows.StateLive,
	}); err != nil {
		t.Fatal(err)
	}
	tw.order = append(tw.order, 1)
	h := &portHost{st: tw}
	for _, c := range []struct {
		name   string
		served bool
	}{
		{"acme-sharded", true}, {"acme-tool", true}, {"acme-held", true}, {"acme-classic-only", false}, {"acme-none", false},
	} {
		served, known, err := remoteAdapter{}.ServesName(context.Background(), h, formats.NameQuery{
			Remote: formats.RepoRef{ID: repo}, Name: c.name,
		})
		if err != nil || !known || served != c.served {
			t.Errorf("%s: served %v, known %v, %v; want served %v and known", c.name, served, known, err, c.served)
		}
	}
	served, known, err := remoteAdapter{}.ServesName(context.Background(), h, formats.NameQuery{
		Remote: formats.RepoRef{ID: repo + 1}, Name: "acme-sharded",
	})
	if err != nil || !known || served {
		t.Errorf("a remote that stores no index: served %v, known %v, %v; want known and not served", served, known, err)
	}
}

// TestR_CONDA_016_AnUploadsSubdirWithoutAStoredIndexIsUnread: the shadowing check of an upload leaves a name open while the remote stores
// no index of the upload's subdir, and names the subdir's indexes to ask for in the order a client's request reads them; any one of them
// settles it, as do a name another subdir lists, an offline remote and a question that names no path (R-CONDA-016, R-REPO-048). A stored
// shard index is read once for all checks. Milliseconds, indexes of under a kilobyte.
func TestR_CONDA_016_AnUploadsSubdirWithoutAStoredIndexIsUnread(t *testing.T) {
	const repo, upload = int64(7), "linux-64/mine-1.0-0.conda"
	ra := remoteAdapter{}
	ask := func(t *testing.T, h formats.Host, q formats.NameQuery) (served, known bool) {
		t.Helper()
		q.Remote = formats.RepoRef{ID: repo}
		served, known, err := ra.ServesName(t.Context(), h, q)
		if err != nil {
			t.Fatal(err)
		}
		return served, known
	}
	tw := newTwin()
	tw.storeDocument(repo, "noarch/"+FileShardIndex, shardIndexOf(t, noarch, "acme-lib"))
	h := &portHost{st: tw}
	for what, c := range map[string]struct {
		q             formats.NameQuery
		served, known bool
	}{
		"a subdir without an index":          {formats.NameQuery{Name: "mine", Path: upload}, false, false},
		"a name another subdir lists":        {formats.NameQuery{Name: "acme-lib", Path: upload}, true, true},
		"a subdir whose index is stored":     {formats.NameQuery{Name: "mine", Path: "noarch/mine-1.0-0.conda"}, false, true},
		"a remote that is offline":           {formats.NameQuery{Name: "mine", Path: upload, Offline: true}, false, true},
		"a configuration change, of no path": {formats.NameQuery{Name: "mine"}, false, true},
	} {
		if served, known := ask(t, h, c.q); served != c.served || known != c.known {
			t.Errorf("%s: served %v, known %v; want %v, %v", what, served, known, c.served, c.known)
		}
	}
	if n, _ := h.readings.Held(readingShardIndex); n != 1 {
		t.Errorf("%d readings of the one stored shard index are kept, want 1", n)
	}

	unread := func(p string) [][]formats.Path {
		t.Helper()
		sets, err := ra.NameIndexes(t.Context(), h, formats.NameQuery{Remote: formats.RepoRef{ID: repo}, Name: "mine", Path: p})
		if err != nil {
			t.Fatal(err)
		}
		return sets
	}
	want := []formats.Path{{Path: "linux-64/" + FileShardIndex}, {Path: "linux-64/" + FileRepodataZst}, {Path: "linux-64/" + FileRepodata}}
	for _, p := range []string{upload, "linux-64/mine-1.0-0.tar.bz2"} {
		if got := unread(p); len(got) != 1 || !slices.Equal(got[0], want) {
			t.Errorf("the unread indexes of %s: %v, want the set %v", p, got, want)
		}
	}
	for _, p := range []string{"", FileTerms, "linux-64/" + FileRepodata, "elsewhere/mine-1.0-0.conda"} {
		if got := unread(p); len(got) != 0 {
			t.Errorf("the unread indexes of %q, which is no package file: %v, want none", p, got)
		}
	}

	for _, ix := range []struct {
		file string
		body []byte
	}{
		{FileShardIndex, shardIndexOf(t, "linux-64", "acme-tool")},
		{FileRepodata, []byte(`{"info":{"subdir":"linux-64"},"packages":{},"packages.conda":{"acme-tool-1.0-0.conda":{"name":"acme-tool"}}}`)},
	} {
		tw := newTwin()
		tw.storeDocument(repo, "linux-64/"+ix.file, ix.body)
		for name, want := range map[string]bool{"mine": false, "acme-tool": true} {
			if served, known := ask(t, &portHost{st: tw}, formats.NameQuery{Name: name, Path: upload}); served != want || !known {
				t.Errorf("%s with the subdir's %s stored: served %v, known %v; want %v and known", name, ix.file, served, known, want)
			}
		}
	}
}
