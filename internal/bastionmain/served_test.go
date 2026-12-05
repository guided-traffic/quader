package bastionmain

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_BAS_140_AReportOfServedDownloadsIsCheckedChargedAndPlacedOnTheMainInstallationsClock: a report that breaks its contract refuses
// the batch 422 at /served before anything is stored; one with rows costs the registration's budget one unit of 100 events, one that only
// says the replica reported costs nothing and is taken whatever audit.record_downloads says; and a time of a report counts by its distance
// to the report's time of sending, placed back from the main installation's time of receipt, never after it.
func TestR_BAS_140_AReportOfServedDownloadsIsCheckedChargedAndPlacedOnTheMainInstallationsClock(t *testing.T) {
	var charged []int
	in := NewIntake(IntakeOptions{
		MaxBatch: 10, MaxAge: time.Hour, Now: func() time.Time { return now },
		Events: func(_ context.Context, _ string, events int) (bool, time.Duration) {
			charged = append(charged, events)
			return true, 0
		},
	})
	sha := strings.Repeat("a", 64)
	bastionClock := now.Add(-3 * time.Hour) // the replica's clock is three hours behind: no time may move by it
	row := iface.ServedRow{Repository: "web/npm-all", SHA256: sha, Count: 3, Last: bastionClock.Add(-90 * time.Second)}
	good := &iface.ServedReport{ID: "0192f1c4-0000-4000-8000-00000000c001", SentAt: bastionClock, Rows: []iface.ServedRow{row}}

	for name, bad := range map[string]*iface.ServedReport{
		"no id":          {SentAt: bastionClock, Rows: []iface.ServedRow{row}},
		"no sentAt":      {ID: good.ID, Rows: []iface.ServedRow{row}},
		"a zero count":   {ID: good.ID, SentAt: bastionClock, Rows: []iface.ServedRow{{Repository: "web/npm-all", SHA256: sha, Last: bastionClock}}},
		"no digest":      {ID: good.ID, SentAt: bastionClock, Rows: []iface.ServedRow{{Repository: "web/npm-all", SHA256: "x", Count: 1, Last: bastionClock}}},
		"twice":          {ID: good.ID, SentAt: bastionClock, Rows: []iface.ServedRow{row, row}},
		"a loss no time": {ID: good.ID, SentAt: bastionClock, Rows: []iface.ServedRow{}, Lost: 2},
		"too large":      {ID: good.ID, SentAt: bastionClock, Rows: []iface.ServedRow{{Repository: "web/npm-all", SHA256: sha, Count: iface.MaxServedCount + 1, Last: bastionClock}}},
	} {
		_, err := in.Accept(context.Background(), recogn, iface.DownloadsRequest{Served: bad})
		e, ok := errs.As(err)
		if !ok || e.Status() != 422 || len(e.Fields) != 1 || e.Fields[0].Pointer != "/served" {
			t.Errorf("%s: %v, want 422 at /served", name, err)
		}
	}
	if len(charged) != 0 {
		t.Fatalf("a refused report was charged: %v", charged)
	}

	if _, err := in.Accept(context.Background(), recogn, iface.DownloadsRequest{Served: good}); err != nil {
		t.Fatal(err)
	}
	beat := &iface.ServedReport{SentAt: bastionClock, Rows: []iface.ServedRow{}}
	if _, err := in.Accept(context.Background(), recogn, iface.DownloadsRequest{Served: beat}); err != nil {
		t.Fatal(err)
	}
	if len(charged) != 1 || charged[0] != config.DownloadEventsPerUnit {
		t.Fatalf("charged %v, want one unit for the report with rows and nothing for the one without", charged)
	}

	rows := servedRows(good, now)
	if len(rows) != 1 || rows[0].At != now.Add(-90*time.Second).UTC().Format(time.RFC3339Nano) || rows[0].N != 3 {
		t.Fatalf("rows %+v, want the last download 90 s before the receipt", rows)
	}
	ahead := &iface.ServedReport{SentAt: bastionClock, Rows: []iface.ServedRow{{Last: bastionClock.Add(time.Hour)}}}
	if got := placeBack(ahead, ahead.Rows[0].Last, now); !got.Equal(now) {
		t.Fatalf("a time after the sending was placed at %v, want the receipt %v", got, now)
	}
}
