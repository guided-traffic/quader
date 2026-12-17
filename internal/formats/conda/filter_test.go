package conda

import (
	"maps"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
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
