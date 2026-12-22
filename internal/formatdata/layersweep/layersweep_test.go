package layersweep

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
)

// fakeSource holds one layer per name; asking for the manifests of the name broken fails, and those in lost have no row.
type fakeSource struct {
	names  []string
	broken string
	lost   map[string][]Manifest
}

func (f fakeSource) UnnamedLayers(_ context.Context, _ int64, _ time.Time, after string, limit int) ([]Layer, error) {
	var out []Layer
	for _, n := range f.names {
		if n > after && len(out) < limit {
			out = append(out, Layer{Name: n, Path: n})
		}
	}
	return out, nil
}

func (f fakeSource) Unrecorded(_ context.Context, _ meta.Tx, _ int64, name string, _ bool) ([]Manifest, error) {
	if name == f.broken {
		return nil, errors.New("the rows are broken")
	}
	return f.lost[name], nil
}

func (f fakeSource) StillUnnamed(context.Context, meta.Tx, int64, Layer, time.Time) (bool, error) {
	return true, nil
}

// TestR_OCI_019_ANameThatFailsKeepsNoOtherFromTheSweep: the names before and after one that fails are swept, also those of a later
// batch; the sweep fails at its end and says which name it was.
func TestR_OCI_019_ANameThatFailsKeepsNoOtherFromTheSweep(t *testing.T) {
	for _, broken := range []string{"a", "b", "c", "d"} {
		src := fakeSource{names: []string{"a", "b", "c", "d"}, broken: broken}
		res, err := Sweep{Source: src, Holds: &Holds{Source: src}, Batch: 2}.Run(t.Context(), items.RepoRef{}, time.Now(), true)
		if err == nil || !strings.HasPrefix(err.Error(), broken+": ") || res.Scanned != 4 || res.Removed != 3 {
			t.Errorf("%s fails: %+v, %v", broken, res, err)
		}
	}
}

// TestR_OCI_019_TheSweepReadsAManifestWithoutItsRowAgain: the live manifests that made the run leave a name are handed to the format, one in
// the trash can is not; the result names the names a person must act on, and says so when the next run does the rest.
func TestR_OCI_019_TheSweepReadsAManifestWithoutItsRowAgain(t *testing.T) {
	lost := func() map[string][]Manifest {
		return map[string][]Manifest{
			"live":    {{Path: "live/1"}, {Path: "live/1", Trashed: true}},
			"trashed": {{Path: "trashed/1", Trashed: true}},
			"broken":  {{Path: "broken/1"}},
		}
	}
	for _, c := range []struct {
		names []string
		want  string
	}{
		{[]string{"live"}, "below live: a manifest stored there had no row. Its row is written again"},
		{[]string{"live", "trashed"}, "below trashed: a manifest stored there has no row"},
		{[]string{"live", "trashed", "broken"}, "below 2 names, the first of them broken: a manifest stored there has no row"},
	} {
		var asked []string
		h := &Holds{Source: fakeSource{lost: lost()}, Log: slog.New(slog.DiscardHandler), Record: func(_ context.Context, _ items.RepoRef, path string) error {
			asked = append(asked, path)
			if strings.HasPrefix(path, "broken") {
				return errors.New("no manifest")
			}
			return nil
		}}
		for _, n := range c.names {
			if held, err := h.Check(t.Context(), nil, n, true); err != nil || !held {
				t.Fatalf("%s: held %v, %v", n, held, err)
			}
		}
		h.Heal(t.Context())
		if got := h.Held(); len(got) != 1 || !strings.Contains(got[0].Reason, c.want) || slices.Contains(asked, "trashed/1") || !slices.Contains(asked, "live/1") {
			t.Errorf("%v: %+v, asked %v", c.names, got, asked)
		}
	}
}
