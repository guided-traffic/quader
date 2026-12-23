package conda

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
)

// What the remote decides without a stack: where a shard index sends a client and the remote, what a classic index and a shard are held
// to, and the gate's hand-off to its fetch. The integration area condaremote shows the same through the engine.

func TestR_CONDA_012_ShardIndexBasesResolveBelowTheUpstream(t *testing.T) {
	up, _ := url.Parse("https://conda.example.test/acme/")
	for _, c := range []struct{ base, want string }{
		{"", "https://conda.example.test/acme/noarch/a.conda"},
		{"../pkgs/noarch/", "https://conda.example.test/acme/pkgs/noarch/a.conda"},
		{"https://cdn.example.test/acme/noarch/", "https://cdn.example.test/acme/noarch/a.conda"},
		{"ftp://cdn.example.test/", ""},
		{"https:///noarch/", ""},
	} {
		got, err := belowBase(up, "noarch", c.base, "a.conda")
		switch {
		case c.want == "" && err == nil:
			t.Errorf("the base %q gave %s, want a refusal", c.base, got)
		case c.want == "":
			if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed {
				t.Errorf("the base %q: %v, want a 502", c.base, err)
			}
		case err != nil || got.String() != c.want:
			t.Errorf("the base %q gave %v, %v; want %s", c.base, got, err, c.want)
		}
	}
}

func TestR_CONDA_012_AServedShardIndexNamesNoBase(t *testing.T) {
	spec := condatest.Spec{Name: "acme-a", Version: "1.0", Build: "py_0", Noarch: "python"}
	based := condatest.NewChannel([]condatest.Spec{spec}, condatest.ChannelOptions{
		BaseURL: "https://cdn.example.test/pkgs/", ShardsBaseURL: "https://cdn.example.test/shards/",
	}).Docs["noarch/repodata_shards.msgpack.zst"]
	out, err := rewriteIndex(based)
	if err != nil {
		t.Fatal(err)
	}
	ix, err := repodata.ReadShardIndex(out, shardLimits())
	if err != nil {
		t.Fatal(err)
	}
	if ix.Info.BaseURL != "" || ix.Info.ShardsBaseURL != "" {
		t.Errorf("the rewritten index names %q and %q", ix.Info.BaseURL, ix.Info.ShardsBaseURL)
	}
	orig, _ := repodata.ReadShardIndex(based, shardLimits())
	if ix.Shards[spec.Name] != orig.Shards[spec.Name] {
		t.Errorf("the rewrite changed a shard's hash")
	}
	plain := condatest.NewChannel([]condatest.Spec{spec}, condatest.ChannelOptions{}).Docs["noarch/repodata_shards.msgpack.zst"]
	if out, err := rewriteIndex(plain); err != nil || !bytes.Equal(out, plain) {
		t.Errorf("an index without bases was not served as stored: %v", err)
	}
}

func TestR_CONDA_012_AClassicIndexWithABaseIsRefused(t *testing.T) {
	based := []byte(`{"info":{"subdir":"noarch","base_url":"https://cdn.example.test/pkgs/"},"packages":{},"packages.conda":{}}`)
	plain := []byte(`{"info":{"subdir":"noarch"},"packages":{},"packages.conda":{}}`)
	zst, err := repodata.Compress(based)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		doc   []byte
		zst   bool
		taken bool
	}{{"plain with a base", based, false, false}, {".zst with a base", zst, true, false}, {"without a base", plain, false, true}} {
		err := checkClassic(context.Background(), bytes.NewReader(c.doc), c.zst)
		if c.taken != (err == nil) {
			t.Errorf("%s: %v", c.name, err)
		}
		if err != nil && !strings.Contains(err.Error(), "H-4103") {
			t.Errorf("%s: the refusal does not name its gap: %v", c.name, err)
		}
	}
}

func TestR_CONDA_014_AShardHoldsItsOwnNamesRecordsOnly(t *testing.T) {
	own := condatest.Spec{Name: "acme-own", Version: "1.0", Build: "py_0", Noarch: "python"}
	other := condatest.Spec{Name: "acme-other", Version: "9.0", Build: "py_0", Noarch: "python"}
	ch := condatest.NewChannel([]condatest.Spec{own}, condatest.ChannelOptions{Foreign: map[string]condatest.Spec{"noarch/" + own.Name: other}})
	if _, err := holdShard(ch.Shards[ch.ShardPath("noarch", own.Name)], own.Name); err == nil {
		t.Fatal("a shard that lists a record of another name was held")
	} else if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamPackageMismatch {
		t.Errorf("the refusal is %v, want %s", err, errs.CodeUpstreamPackageMismatch)
	}
	ok := condatest.NewChannel([]condatest.Spec{own}, condatest.ChannelOptions{})
	s, err := holdShard(ok.Shards[ok.ShardPath("noarch", own.Name)], own.Name)
	if err != nil || len(s.Conda) != 1 {
		t.Errorf("the shard of its own name: %d records, %v", len(s.Conda), err)
	}
}

func TestR_CONDA_014_AFileIsHeldToItsClassicRecord(t *testing.T) {
	sum := sha256.Sum256([]byte("x"))
	hexSum := hex.EncodeToString(sum[:])
	for _, c := range []struct {
		record string
		want   fileRecord
	}{
		{`{"sha256":"` + hexSum + `","size":12}`, fileRecord{listed: true, sha256: sum, size: 12}},
		{`{"sha256":"` + hexSum + `"}`, fileRecord{listed: true, sha256: sum, size: -1}},
		{`{"md5":"00","size":12}`, fileRecord{size: 12}},
		{`{"sha256":"zz","size":12}`, fileRecord{size: 12}},
		{`{"sha256":"` + hexSum + `","SHA256":"zz","Size":1}`, fileRecord{listed: true, sha256: sum, size: -1}}, // a client reads sha256
		{`{"sha256":1,"size":12}`, fileRecord{}},
		{`not json`, fileRecord{}},
	} {
		if got := classicFacts([]byte(c.record)); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.record, got, c.want)
		}
	}
}

func TestR_CONDA_014_TheGateHandsItsReadToTheFetch(t *testing.T) {
	var p pendingFetches
	f := fetch{base: "https://cdn.example.test/", record: fileRecord{listed: true, size: 3}}
	p.put("repo-1", "noarch/a.conda", f)
	if got, ok := p.get("repo-1", "noarch/a.conda"); !ok || got.base != f.base || got.record != f.record {
		t.Errorf("the fetch read %+v, %v", got, ok)
	}
	if _, ok := p.get("repo-2", "noarch/a.conda"); ok {
		t.Error("another remote read the gate's entry")
	}
	p.m[pendingKey{"repo-1", "noarch/old.conda"}] = pendingEntry{f: f, at: time.Now().Add(-pendingTTL - time.Minute)}
	if _, ok := p.get("repo-1", "noarch/old.conda"); ok {
		t.Error("an entry older than its time was read")
	}
	for i := range maxPending + 5 {
		p.put("repo-1", "noarch/"+strconv.Itoa(i)+".conda", f)
	}
	if n := len(p.m); n > maxPending {
		t.Errorf("%d entries kept, want at most %d", n, maxPending)
	}
	var none *pendingFetches
	none.put("repo-1", "noarch/a.conda", f)
	if _, ok := none.get("repo-1", "noarch/a.conda"); ok {
		t.Error("a format without a registry read an entry")
	}
}
