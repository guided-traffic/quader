package conda

import (
	"context"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// lostShard is a host whose remote holds the shards without their objects: the cache tier says so where marked is set, and the read of the
// object elsewhere.
type lostShard struct {
	formats.Host
	marked bool
}

func (h lostShard) Remote() formats.RemoteFetcher { return lostShardRemote{h.Host.Remote(), h.marked} }
func (h lostShard) Items() formats.ItemStore      { return lostShardItems{h.Host.Items()} }

type lostShardRemote struct {
	formats.RemoteFetcher
	marked bool
}

func (r lostShardRemote) Cached(context.Context, *formats.Request, formats.Path) (formats.Item, bool, error) {
	if r.marked {
		return formats.Item{}, false, errs.ContentMissing("", nil)
	}
	return formats.Item{}, true, nil
}

type lostShardItems struct{ formats.ItemStore }

func (lostShardItems) Open(context.Context, formats.Item) (io.ReadCloser, error) {
	return nil, errs.ContentMissing("", nil)
}

// TestR_REPO_025_ALostShardIsFetchedAgain: a shard the format reads for itself whose stored object is lost is fetched as one that is not
// stored, whether the loss was noticed before or by this read, and where the fetch cannot restore it, its answer is the format's. Unit tier, a
// channel of one package in memory.
func TestR_REPO_025_ALostShardIsFetchedAgain(t *testing.T) {
	spec := condatest.Spec{Name: "acme-hello", Version: "1.0", Build: "py_0", Noarch: "python"}
	c := condatest.NewChannel([]condatest.Spec{spec}, condatest.ChannelOptions{})
	shard := c.ShardPath(noarch, spec.Name)
	cp, ok := parsePath(shard)
	if !ok {
		t.Fatalf("no path of a shard: %s", shard)
	}
	for name, marked := range map[string]bool{"marked before": true, "noticed by the read": false} {
		for _, restored := range []bool{true, false} {
			up := &formattest.MemRemote{Docs: c.Docs, Artifacts: c.Shards}
			var remote formats.RemoteFetcher = up
			if !restored {
				remote = ownFails{up, errs.ContentMissing("", nil)}
			}
			f := New()
			h := channelRemote(f, remote, 600)
			rq, err := h.NewRequest(t.Context(), http.MethodGet, shard, nil)
			if err != nil {
				t.Fatal(err)
			}
			rq.Host = lostShard{rq.Host, marked}
			got, err := f.shardBytes(t.Context(), rq, noarch, cp.hash, spec.Name)
			switch {
			case restored && (err != nil || !slices.Equal(got, c.Shards[shard]) || !slices.Equal(up.Asked(), []string{"own " + shard})):
				t.Errorf("%s: %d bytes, %v, asked %q; want the shard after one fetch", name, len(got), err, up.Asked())
			case !restored && !errs.ContentLost(err):
				t.Errorf("%s, not restored: %v, want the lost copy's answer", name, err)
			}
		}
	}
}
