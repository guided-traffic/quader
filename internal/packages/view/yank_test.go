package view

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/repository"
)

// yankAdapter yanks the version "1.0.0" with a reason and "1.1.0" without one, and records the fields it is asked for.
type yankAdapter struct {
	fakeAdapter
	asked *[]Fields
}

func (y yankAdapter) Describe(_ context.Context, vs []Version, want Fields, _ func(string) bool) (map[int64]Data, error) {
	*y.asked = append(*y.asked, want)
	out := map[int64]Data{}
	for _, v := range vs {
		switch v.Version {
		case "1.0.0":
			out[v.ID] = Data{Yanked: &Yank{Reason: "broken build"}}
		case "1.1.0":
			out[v.ID] = Data{Yanked: &Yank{}}
		}
	}
	return out, nil
}

// TestR_API_085_TheVersionListMarksYankedVersionsInOneSummaryRead: every page of the version list carries each version's yank, its reason
// possibly empty, from the format's summary, read once for the page and without the details nobody asked for; a version that is not
// yanked carries none.
func TestR_API_085_TheVersionListMarksYankedVersionsInOneSummaryRead(t *testing.T) {
	var asked []Fields
	repo := repoOf("pypi-a", repository.Local)
	sc := Scope{topo: NewTopology([]repository.Repository{repo})}
	rows := rowsOf("1.0.0", "1.1.0", "1.2.0")
	groupOf := map[string]versionGroup{
		"1.0.0": {version: "1.0.0", rows: rows[:1]},
		"1.1.0": {version: "1.1.0", rows: rows[1:2]},
		"1.2.0": {version: "1.2.0", rows: rows[2:3]},
	}
	page := []VersionSummary{{Version: "1.0.0"}, {Version: "1.1.0"}, {Version: "1.2.0"}}
	if err := (&Service{}).fillFromMetadata(context.Background(), sc, yankAdapter{asked: &asked}, "pypi", groupOf, page, VersionFilter{}); err != nil {
		t.Fatal(err)
	}
	if y := page[0].Yanked; y == nil || y.Reason != "broken build" {
		t.Errorf("1.0.0 = %+v", page[0])
	}
	if y := page[1].Yanked; y == nil || y.Reason != "" {
		t.Errorf("1.1.0 = %+v", page[1])
	}
	if page[2].Yanked != nil || page[0].Deprecation != nil || page[0].Unlisted {
		t.Errorf("1.2.0 = %+v, 1.0.0 = %+v", page[2], page[0])
	}
	if len(asked) != 1 || asked[0] != FieldSummary {
		t.Errorf("the adapter was asked %v, want the summary once", asked)
	}
}
