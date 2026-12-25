package conda

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// replayed is the format as the replay of a backup's journal restores in it.
type replayed struct{ *Format }

func (r replayed) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	e.Replay = true
	return r.Format.OnItemsRestored(ctx, tx, e)
}

// TestR_CONDA_008_R_CONDA_011_AFullName: a name whose shard holds as much as Quader reads of one takes no further build, by an upload nor
// by a restore: 409 conda_name_full with the name, the subdir and the limit, and the shard stays as it was. Another subdir and another
// name are not full with it. A removal, a reindex and a restore a backup's replay repeats are held to no bound. Unit tier, the twin, the
// bound lowered to what two builds of under a kilobyte weigh, milliseconds.
func TestR_CONDA_008_R_CONDA_011_AFullName(t *testing.T) {
	build := func(name, b, subdir string) condatest.Spec {
		return condatest.Spec{Name: name, Version: "1.0", Build: b, Subdir: subdir}
	}
	one, two, three := build("acme-a", "h0_0", "linux-64"), build("acme-a", "h1_0", "linux-64"), build("acme-a", "h2_0", "linux-64")
	path := func(s condatest.Spec) string { return s.Subdir + "/" + condatest.FileName(s) }
	// host holds the first two builds, and its bound is what their shard weighs.
	host := func(t *testing.T, f *Format, as formats.Format) (*formattest.Host, *twin, int64) {
		t.Helper()
		h := formattest.NewHost(as, hostOptions())
		for _, s := range []condatest.Spec{one, two} {
			if err := uploaded(s)(h); err != nil {
				t.Fatal(err)
			}
		}
		tw := twinOf(h)
		limit := int64(len(plainOf(t, FileRepodataZst, tw.shards[len(tw.shards)-1].Body)))
		f.bounds.Shard = untrusted.Limits{DocumentBytes: limit}
		return h, tw, limit
	}
	trash := func(t *testing.T, h *formattest.Host, s condatest.Spec) {
		t.Helper()
		rq, err := h.NewRequest(context.Background(), http.MethodGet, path(s), nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.Remove(context.Background(), rq, "trash", path(s)); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("an upload", func(t *testing.T) {
		f := New()
		h, _, limit := host(t, f, f)
		before := shardIndex(t, h, "linux-64")
		r, err := put(h, path(three), condatest.Build(three))
		must(t, r, err, http.StatusConflict)
		var p struct {
			Code, Detail, Name, Subdir string
			Limit                      int64
		}
		if err := json.Unmarshal(r.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		if p.Code != errs.CodeCondaNameFull || p.Name != "acme-a" || p.Subdir != "linux-64" || p.Limit != limit ||
			!strings.Contains(p.Detail, "Nothing was stored") || !strings.Contains(p.Detail, "Quader's own") {
			t.Errorf("the refusal is %s", r.Body)
		}
		if after := shardIndex(t, h, "linux-64"); !maps.Equal(after.Shards, before.Shards) {
			t.Error("the refused upload changed the shard index")
		}
		for _, s := range []condatest.Spec{build("acme-a", "h2_0", "linux-aarch64"), build("acme-b", "h2_0", "linux-64")} {
			if err := uploaded(s)(h); err != nil {
				t.Error(err)
			}
		}
	})

	t.Run("a restore, and one a replay repeats", func(t *testing.T) {
		for _, replay := range []bool{false, true} {
			f := New()
			var as formats.Format = f
			if replay {
				as = replayed{f}
			}
			h, _, limit := host(t, f, as)
			trash(t, h, one)
			f.bounds.Shard.DocumentBytes = limit - 1
			err := h.Restore(context.Background(), nil, path(one))
			refused, _ := errs.As(err)
			if replay && err != nil || !replay && (refused == nil || refused.Code != errs.CodeCondaNameFull) {
				t.Errorf("a restore with the replay %v: %v", replay, err)
			}
		}
	})

	t.Run("a removal and a reindex", func(t *testing.T) {
		f := New()
		h, tw, _ := host(t, f, f)
		f.bounds.Shard.DocumentBytes = 1
		trash(t, h, one)
		if err := RunIndex(context.Background(), tw, hostSource{h}, h.Ref().ID, nil, true, time.Minute); err != nil {
			t.Error(err)
		}
		if n := len(shardIndex(t, h, "linux-64").Shards); n != 1 {
			t.Errorf("the shard index lists %d names", n)
		}
	})
}
