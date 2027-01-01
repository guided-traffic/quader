package conda

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/workmem"
)

// TestR_CONDA_017_ANameFromTheFirstMemberThatHasIt: the choice of a virtual repository's linux-64 over two members (Q-CONDA-14). A name
// both list comes from the first; a name in the first member's noarch keeps the second's linux-64 builds out and is listed in linux-64 by
// no member; a name a claim keeps from the first comes from the second; a name of the second alone comes from it. The claims are asked
// only of a member that holds the name, once. Microseconds; names and hashes only.
func TestR_CONDA_017_ANameFromTheFirstMemberThatHasIt(t *testing.T) {
	h := func(b byte) [32]byte { return [32]byte{b} }
	parts := []vpart{
		{sub: map[string][32]byte{"both": h(1), "claimed": h(2)}, arch: map[string]bool{"arch-first": true}},
		{sub: map[string][32]byte{"both": h(3), "claimed": h(4), "arch-first": h(5), "second": h(6)}, arch: map[string]bool{}},
	}
	asked := map[decisionKey]int{}
	away := func(i int, name string) (bool, error) {
		asked[decisionKey{member: i, name: name}]++
		return i == 0 && name == "claimed", nil // a claim of the second member keeps the first away
	}
	names := map[string]bool{"both": true, "claimed": true, "arch-first": true, "second": true}
	got, err := pick(names, parts, away)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]vpick{
		"both":       {member: 0, inSub: true, hash: h(1)},
		"claimed":    {member: 1, inSub: true, hash: h(4)},
		"arch-first": {member: 0},
		"second":     {member: 1, inSub: true, hash: h(6)},
	}
	if len(got) != len(want) {
		t.Fatalf("picks %+v, want %+v", got, want)
	}
	for n, w := range want {
		if got[n] != w {
			t.Errorf("%s: %+v, want %+v", n, got[n], w)
		}
	}
	for k, n := range asked {
		if n != 1 || !parts[k.member].holds(k.name) {
			t.Errorf("the claims were asked %d times of %+v", n, k)
		}
	}
	if asked[decisionKey{member: 1, name: "both"}] != 0 {
		t.Error("the claims were asked of the second member for a name the first serves")
	}

	c := &vchoice{picks: got}
	body, err := c.index(workmem.NewMeter(t.Context(), 1), "linux-64", func(member int, name string) bool { return name != "second" }, c.changed)
	if err != nil {
		t.Fatal(err)
	}
	read, err := repodata.ReadShardIndex(t.Context(), body, shardLimits())
	if err != nil {
		t.Fatal(err)
	}
	if ix := read.Shards; len(ix) != 2 || ix["both"] != h(1) || ix["claimed"] != h(4) {
		t.Errorf("the shard index a caller who may not read second sees lists %v, want both from the first and claimed from the second", read.Shards)
	}
}
