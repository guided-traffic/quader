package v1

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/catalogue"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
	"github.com/guided-traffic/quader/internal/repository"
)

// heldTexts is what a repository holds: per package the versions as the repository writes them.
type heldTexts map[string]map[string]int64

func (h heldTexts) Versions(context.Context, int64, []string) (map[string]map[string]int64, error) {
	return h, nil
}

// TestR_CUR_009_AVersionHeldUnderAnotherSpellingCountsAsStored: a version the repository holds as its upstream writes it has, under the
// canonical form the catalogue names it by, the verdict stored, counts as stored in the preview of a download, and gives a row of the
// queue its stored version (Q-CUR-92810). In process over the formats' own canons; microseconds, no data.
func TestR_CUR_009_AVersionHeldUnderAnotherSpellingCountsAsStored(t *testing.T) {
	for name, c := range map[string]struct {
		format, asked string
		stored        map[string]int64
		want          int64 // 0 for a version not held
	}{
		"Pub's leading zero":              {"pub", "0.0.1", map[string]int64{"0.0.01": 1}, 1},
		"Composer's v":                    {"composer", "1.2.0", map[string]int64{"v1.2.0": 2}, 2},
		"Cargo's build metadata":          {"cargo", "1.0.0", map[string]int64{"1.0.0+b1": 3}, 3},
		"the text as stored wins":         {"pub", "0.0.1", map[string]int64{"0.0.01": 1, "0.0.1": 4, "0.00.1": 5}, 4},
		"the first of two other texts":    {"pub", "0.0.1", map[string]int64{"0.0.01": 1, "0.0.001": 6}, 6},
		"another version is not held":     {"pub", "0.0.2", map[string]int64{"0.0.01": 1}, 0},
		"nothing stored is nothing held":  {"pub", "0.0.1", nil, 0},
		"no version beside one unchanged": {"pub", "0.0.1", map[string]int64{"nightly": 7, "0.0.1": 8}, 8},
	} {
		t.Run("R-CUR-009 "+name, func(t *testing.T) {
			stored := heldTexts{"pad": c.stored}
			s := &Server{}
			s.o.UpstreamCatalogue.Stored = stored
			repo := repository.Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "r"}, Class: repository.Remote, Format: c.format}
			call := catalogueCall{
				ctx: t.Context(), repo: repo, reads: everyName, rules: repo.Delivery(), manager: true,
				t: catalogue.Target{RepoID: 7, Repo: "it/r", Format: c.format},
			}
			out, err := s.verdicts(call, "pad", []string{c.asked})
			if err != nil {
				t.Fatal(err)
			}
			rows, _ := out["versions"].([]map[string]any)
			if len(rows) != 1 || rows[0]["stored"] != (c.want != 0) || (rows[0]["verdict"] == "stored") != (c.want != 0) {
				t.Errorf("R-CUR-009 the verdict of %s beside the stored %v = %v, want stored %t", c.asked, c.stored, rows, c.want != 0)
			}

			target := downloadTarget{ID: 7, Key: repo.Name, Format: c.format, Rules: rc.DeliverAll{}}
			want := 0
			if c.want != 0 {
				want = 1
			}
			if _, held, refused := previewCounts(target, "pad", []discover.VersionFacts{{Version: c.asked}}, c.stored); held != want || refused != 0 {
				t.Errorf("R-CUR-010 the preview of %s counts %d stored and %d refused, want %d and 0", c.asked, held, refused, want)
			}
			if got := queuedUnits(target, []queue.Row{{Name: "pad", Version: c.asked}}, stored); got[0].id != c.want {
				t.Errorf("R-MAL-039 the queue's row of %s names the stored version %d, want %d", c.asked, got[0].id, c.want)
			}
		})
	}
}

// TestR_MAL_039_AQueuesRowFindsItsStoredVersionAsTyped: a row that names its version as a request was typed finds the version stored
// under its canonical form; a text that is no version of the format finds the version of that text, and a row of no version none.
func TestR_MAL_039_AQueuesRowFindsItsStoredVersionAsTyped(t *testing.T) {
	target := downloadTarget{Key: qname.Repo{Project: "it", Key: "r"}, Format: "pub"}
	got := queuedUnits(target, []queue.Row{{Name: "pad", Version: "0.0.01"}, {Name: "pad", Version: "nightly"}, {Name: "pad"}, {Name: "other", Version: "0.0.1"}},
		map[string]map[string]int64{"pad": {"0.0.1": 1, "nightly": 2}})
	for i, want := range []int64{1, 2, 0, 0} {
		if got[i].id != want || got[i].repo != target.Key {
			t.Errorf("R-MAL-039 row %d names the version %d of %v, want %d of %v", i, got[i].id, got[i].repo, want, target.Key)
		}
	}
}
