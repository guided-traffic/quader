package maintenance

import (
	"context"
	"errors"
	"testing"

	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/meta"
)

// failRunner fails the test when the pause touches the database.
type failRunner struct{ t *testing.T }

func (f failRunner) InTx(context.Context, func(tx meta.Tx) error) error {
	f.t.Error("the database was opened")
	return errors.New("unexpected transaction")
}

// TestR_HA_025_PauseDeletionsNeedsAReason: a pause without a reason is refused before any transaction, so a pause always says why
// it was set. The paths that change the state are tested against PostgreSQL in test/integration/restoreversions and, with an
// administrator's resume and a restore's record, in test/integration/backup.
func TestR_HA_025_PauseDeletionsNeedsAReason(t *testing.T) {
	d := New(Options{DB: failRunner{t}})
	if _, err := d.Pause(context.Background(), ""); err == nil {
		t.Fatal("a pause without a reason was accepted")
	}
}

// TestR_HA_025_PausedGauge: the gauge of the pause has no series while deletions run, the time the pause was set while it is set, and
// 0 for a pause whose stored time is not RFC 3339, so that QuaderDeletionsPaused fires at once for it rather than never.
func TestR_HA_025_PausedGauge(t *testing.T) {
	value := func(p Pause) []float64 {
		t.Helper()
		ms, err := GaugeSource(func(context.Context) (Pause, error) { return p, nil }).Collect(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		var out []float64
		for _, m := range ms {
			var d dto.Metric
			if err := m.Write(&d); err != nil {
				t.Fatal(err)
			}
			out = append(out, d.GetGauge().GetValue())
		}
		return out
	}
	if got := value(Pause{}); len(got) != 0 {
		t.Errorf("not paused: %v, want no series", got)
	}
	if got := value(Pause{Set: true, At: "2026-12-07T09:12:40.500000Z"}); len(got) != 1 || got[0] != 1796634760.5 {
		t.Errorf("paused: %v", got)
	}
	if got := value(Pause{Set: true, At: "2026-12-07 09:12:40+00"}); len(got) != 1 || got[0] != 0 {
		t.Errorf("paused with an unreadable time: %v, want 0", got)
	}
}
