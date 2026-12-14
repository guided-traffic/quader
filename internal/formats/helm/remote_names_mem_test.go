package helm

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The twin's charts by name (RemoteStore): the search, the mirror and the shadowing check over the entries, as the statements of
// internal/meta/postgres/queries/helm_remote.sql read them. indexStored stands for the stored upstream index, fills counts the queued
// fills of the index.

func (t *twin) entryNames(keep func(rows.RemoteEntry) bool, after string, limit int) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for _, e := range t.entries {
		if e.Name > after && !slices.Contains(out, e.Name) && keep(e) {
			out = append(out, e.Name)
		}
	}
	slices.Sort(out)
	return out[:min(len(out), limit)]
}

func (t *twin) RemoteChartNames(_ context.Context, _ int64, after string, limit int) ([]string, error) {
	return t.entryNames(func(rows.RemoteEntry) bool { return true }, after, limit), nil
}

func (t *twin) RemoteSearch(_ context.Context, _ int64, words []string, namesOnly bool, after string, limit int) ([]string, error) {
	return t.entryNames(func(e rows.RemoteEntry) bool {
		var m chart.Metadata
		_ = json.Unmarshal(e.Chart, &m)
		text := textfold.Fold(e.Name)
		if !namesOnly {
			text += "\x00" + textfold.Fold(m.Description) + "\x00" + textfold.Fold(strings.Join(m.Keywords, "\x00"))
		}
		for _, w := range words {
			if !strings.Contains(text, textfold.Fold(w)) {
				return false
			}
		}
		return true
	}, after, limit), nil
}

func (t *twin) RemoteServesName(_ context.Context, repoID int64, name string) (served, known bool, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k := range t.entries {
		served = served || k.Name == name
	}
	for k, v := range t.versions {
		served = served || (k.repo == repoID && k.name == name && v.State == rows.StateLive)
	}
	return served, t.indexStored, nil
}

func (t *twin) QueueIndexFill(context.Context, int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.fills++
	return nil
}
