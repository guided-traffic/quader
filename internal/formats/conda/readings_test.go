package conda

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unsafe"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_CONDA_012_AKeptShardIndexWeighsItsBytes: a remote's shard index is kept with what it holds as its weight, its own structure where
// it lists no name; two remotes that store the same index read it once, charged to the memory guard and given back (Q-CONDA-28080).
// Milliseconds; indexes of under a kilobyte.
func TestR_CONDA_012_AKeptShardIndexWeighsItsBytes(t *testing.T) {
	const base = "https://conda.example.com/files/"
	for _, c := range []struct {
		name   string
		shards map[string][32]byte
		want   int64
	}{
		{"no name", map[string][32]byte{}, readingBytes + int64(len(base))},
		{"two names", map[string][32]byte{"acme": {1}, "acme-tool": {2}}, readingBytes + int64(len(base)) + 2*indexNameBytes + int64(len("acme"+"acme-tool"))},
	} {
		doc, err := repodata.WriteShardIndex(repodata.ShardIndex{Info: repodata.IndexInfo{Subdir: noarch, BaseURL: base}, Shards: c.shards})
		if err != nil {
			t.Fatal(err)
		}
		h := &classicHost{MemRemote: &formattest.MemRemote{Docs: map[string][]byte{noarch + "/" + FileShardIndex: doc}, NegativeMisses: true}}
		var work formattest.WorkLedger
		read := func(repo string) int64 {
			before := work.Charged
			ix, found, err := New().storedIndex(work.In(t.Context()), &formats.Request{Host: h, Repo: &repository.Repository{ID: repo}}, noarch)
			if err != nil || !found || len(ix.shards) != len(c.shards) {
				t.Fatalf("%s: %+v, %t, %v", c.name, ix, found, err)
			}
			return work.Charged - before
		}
		if n := read("7"); n < int64(len(doc)) || work.Held != 0 {
			t.Errorf("%s: %d bytes charged for a document of %d, %d not given back", c.name, n, len(doc), work.Held)
		}
		if n := read("8"); n != 0 {
			t.Errorf("%s: a second remote of the same content read it again, %d bytes charged", c.name, n)
		}
		if n, bytes := h.readings.Held(readingShardIndex); n != 1 || bytes != c.want {
			t.Errorf("%s: %d readings of %d bytes, want one of %d", c.name, n, bytes, c.want)
		}
	}
	if n := unsafe.Sizeof(listedFile{}); n != listedFileBytes {
		t.Errorf("a file of a classic index takes %d bytes and weighs %d", n, listedFileBytes)
	}
}

// TestR_CONDA_017_AChoiceIsBoundedAndCharged: the choice of a virtual repository holds at most its bound of names, all members together;
// past it the answer is a 503 with the merge's sentence that blames no upstream. Making one charges the memory guard and gives all back,
// and a guard without room is the guard's 503 (Q-CONDA-28090). Milliseconds; two local members of three names, no file.
func TestR_CONDA_017_AChoiceIsBoundedAndCharged(t *testing.T) {
	tw := newTwin()
	for repo, names := range map[int64][]string{1: {"acme", "both"}, 2: {"both", "other"}} {
		for i, n := range names {
			tw.shards = append(tw.shards, twinShard{Shard: rows.Shard{RepoID: repo, Subdir: noarch, Name: n, SHA256: [32]byte{byte(repo), byte(i)}}})
		}
	}
	v := &vview{subdir: noarch, ms: []*vmember{
		{pm: formats.PlannedMember{Tier: formats.TierLocal, Member: formats.RepoRef{ID: 1}}},
		{pm: formats.PlannedMember{Tier: formats.TierLocal, Member: formats.RepoRef{ID: 2}}},
	}}
	choose := func(ctx context.Context, most int) (*vchoice, error) {
		return choice(ctx, tw, v, [32]byte{}, most, func(context.Context, *vmember, string) (bool, error) { return false, nil })
	}
	var room formattest.WorkLedger
	c, err := choose(room.In(t.Context()), 3)
	if err != nil || len(c.picks) != 3 || c.picks["both"].member != 0 || c.picks["other"].member != 1 {
		t.Fatalf("a choice at its bound: %+v, %v", c, err)
	}
	if room.Charged < 3*choosingNameBytes+4*choosingPartBytes || room.Held != 0 {
		t.Errorf("%d bytes charged for three names of four entries, %d not given back", room.Charged, room.Held)
	}
	if n := c.bytes(); n < 3*choiceNameBytes+int64(len(c.body)) {
		t.Errorf("the choice weighs %d bytes", n)
	}
	_, err = choose(t.Context(), 2)
	if e, ok := errs.As(err); !ok || e.Kind != errs.Unavailable || !strings.Contains(e.Detail, mergeTooLarge) || !errors.Is(err, repodata.ErrMergeTooLarge) {
		t.Errorf("a choice past its bound: %v, want the merge's sentence as a 503", err)
	}
	full := formattest.WorkLedger{Refuse: true}
	_, err = choose(full.In(t.Context()), 3)
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy {
		t.Errorf("a guard without room: %v, want its 503", err)
	}
}
