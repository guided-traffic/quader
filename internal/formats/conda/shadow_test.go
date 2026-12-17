package conda

import (
	"bytes"
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
)

// portHost is the Host the shadowing check hands a NameServer: the data ports and nothing else.
type portHost struct {
	formats.Host
	st Store
}

func (h portHost) FormatData(formats.ID) any { return h.st }

// TestR_CONDA_016_TheShadowingCheckReadsTheStoredIndexes: a remote serves a name its stored shard index lists, one a subdir's classic index
// lists where the remote stores no shard index of that subdir, and one it holds a version of; it does not serve a name none of them names,
// nor one only a subdir's classic index lists beside that subdir's shard index, and it is never unknown (R-CONDA-016, Q-CONDA-49). Indexes
// of a few hundred bytes.
func TestR_CONDA_016_TheShadowingCheckReadsTheStoredIndexes(t *testing.T) {
	const repo = int64(7)
	tw := newTwin()
	ix, err := repodata.WriteShardIndex(repodata.ShardIndex{
		Info: repodata.IndexInfo{Subdir: noarch}, Shards: map[string][32]byte{"acme-sharded": {1}},
	})
	if err != nil {
		t.Fatal(err)
	}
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
	tw.storeDocument(repo, "noarch/"+FileShardIndex, ix)
	tw.storeDocument(repo, "noarch/"+FileRepodataZst, classic(noarch, "acme-classic-only-1.0-0.conda"))
	tw.storeDocument(repo, "linux-64/"+FileRepodataZst, classic("linux-64", "acme-tool-2.0-h0_0.conda"))
	if err := tw.PutRecord(context.Background(), nil, rows.Record{
		ItemID: 1, RepoID: repo, Subdir: noarch, File: "acme-held-1.0-0.conda", Name: "acme-held", Version: "1.0", Build: "0",
		State: rows.StateLive,
	}); err != nil {
		t.Fatal(err)
	}
	tw.order = append(tw.order, 1)
	h := portHost{st: tw}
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
