package downloads_test

import (
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/downloads"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/config"
)

// TestR_LIM_045_EveryFlushSendsTheUsageAndTheStateAlsoWithoutDownloads: while downloads are not recorded every flush still sends a
// batch with the usage and the replica's state and no event, and a usage the main installation did not take is handed back. Rows
// of bytes, a flush of 20 ms.
func TestR_LIM_045_EveryFlushSendsTheUsageAndTheStateAlsoWithoutDownloads(t *testing.T) {
	var mu sync.Mutex
	var restored []iface.UsageReport
	calls := 0
	e := newEnv(t, func(c *config.BastionAudit, o *downloads.ReporterOptions) {
		c.BatchSize = 2
		o.Report = func() (iface.UsageReport, iface.ReplicaStatus) {
			mu.Lock()
			defer mu.Unlock()
			calls++
			return iface.UsageReport{BucketSeconds: 300, Rows: []iface.UsageRow{{Subject: "user:u1", Repository: "web/npm-all", Requests: int64(calls)}}},
				iface.ReplicaStatus{Replica: "replica-a", At: time.Now()}
		}
		o.Restore = func(u iface.UsageReport) { mu.Lock(); restored = append(restored, u); mu.Unlock() }
	})
	failOnce := true
	e.snd.fail = func(int) error {
		if failOnce {
			failOnce = false
			return errors.New("the main installation is away")
		}
		return nil
	}
	e.run(t)
	eventually(t, "two batches without downloads", func() bool { return len(e.snd.all()) >= 2 })
	for _, b := range e.snd.all()[:2] {
		if len(b.Events) != 0 || b.Status.Replica != "replica-a" || len(b.Usage.Rows) != 1 {
			t.Fatalf("a batch without downloads %+v", b)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(restored) == 0 || restored[0].Rows[0].Requests != 1 {
		t.Fatalf("the usage of the failed send was not handed back: %+v", restored)
	}
}

// TestR_LIM_045_OnlyTheFirstBatchOfAFlushCarriesTheReport: five events in batches of two send the report once.
func TestR_LIM_045_OnlyTheFirstBatchOfAFlushCarriesTheReport(t *testing.T) {
	reports := 0
	e := newEnv(t, func(c *config.BastionAudit, o *downloads.ReporterOptions) {
		c.BatchSize, c.FlushInterval = 2, time.Hour
		o.Report = func() (iface.UsageReport, iface.ReplicaStatus) {
			reports++
			return iface.UsageReport{}, iface.ReplicaStatus{Replica: "replica-a"}
		}
	})
	e.r.SetEnabled(true)
	for i := range 5 {
		e.r.Add(ev(i))
	}
	if err := e.r.Drain(t.Context()); err != nil {
		t.Fatal(err)
	}
	all := e.snd.all()
	if len(all) != 3 || reports != 1 || all[0].Status.Replica != "replica-a" || all[1].Status.Replica != "" || all[2].Status.Replica != "" {
		t.Fatalf("%d batches, %d reports: %+v", len(all), reports, all)
	}
}

// TestR_LIM_045_AFlushSendsItsUsageInBatchesOfAtMostMaxUsageRows (Q-BAS-552): 25,000 rows and three events in batches of two go as
// three batches of 10,000, 10,000 and 5,000 rows, the state and the overflow with the first. A batch the main installation could not
// take hands back its part and the parts after it, never one it took; a batch it refused for good loses its part alone. Rows of a few
// bytes, under a second.
func TestR_LIM_045_AFlushSendsItsUsageInBatchesOfAtMostMaxUsageRows(t *testing.T) {
	const total = 25_000
	type outcome struct {
		sent     []int // rows per batch the main installation took
		restored int   // rows handed back
	}
	flush := func(t *testing.T, fail func(n int) error) outcome {
		t.Helper()
		var out outcome
		e := newEnv(t, func(c *config.BastionAudit, o *downloads.ReporterOptions) {
			c.BatchSize, c.FlushInterval = 2, time.Hour
			o.Report = func() (iface.UsageReport, iface.ReplicaStatus) {
				rows := make([]iface.UsageRow, total)
				for i := range rows {
					rows[i] = iface.UsageRow{Subject: "user:u1", Repository: "web/npm-all", Requests: int64(i + 1)}
				}
				return iface.UsageReport{BucketSeconds: 300, Rows: rows, Overflow: []iface.UsageOverflow{{SubjectKind: "anonymous", Repository: "web/npm-all", Subjects: 3}}},
					iface.ReplicaStatus{Replica: "replica-a"}
			}
			o.Restore = func(u iface.UsageReport) { out.restored += len(u.Rows) }
		})
		e.snd.fail = fail
		e.r.SetEnabled(true)
		for i := range 3 {
			e.r.Add(ev(i))
		}
		if err := e.r.Drain(t.Context()); err != nil {
			t.Fatal(err)
		}
		for i, b := range e.snd.all() {
			out.sent = append(out.sent, len(b.Usage.Rows))
			if first := i == 0; (b.Status.Replica == "replica-a") != first || (len(b.Usage.Overflow) == 1) != first {
				t.Errorf("batch %d: state %q, %d overflow rows; only the first carries them", i+1, b.Status.Replica, len(b.Usage.Overflow))
			}
			if len(b.Usage.Rows) > iface.MaxUsageRows {
				t.Errorf("batch %d carries %d rows", i+1, len(b.Usage.Rows))
			}
		}
		return out
	}

	t.Run("three batches", func(t *testing.T) {
		out := flush(t, nil)
		if len(out.sent) != 3 || out.sent[0] != 10_000 || out.sent[1] != 10_000 || out.sent[2] != 5_000 || out.restored != 0 {
			t.Fatalf("rows per batch %v, %d handed back; want [10000 10000 5000], 0", out.sent, out.restored)
		}
	})
	t.Run("the second batch could not be sent", func(t *testing.T) {
		out := flush(t, func(n int) error {
			if n == 2 {
				return errors.New("the main installation is away")
			}
			return nil
		})
		if len(out.sent) != 1 || out.sent[0] != 10_000 || out.restored != 15_000 {
			t.Fatalf("rows per batch %v, %d handed back; want [10000], 15000", out.sent, out.restored)
		}
	})
	t.Run("the second batch was refused for good", func(t *testing.T) {
		out := flush(t, func(n int) error {
			if n == 2 {
				return &mainclient.AnswerError{Status: http.StatusUnprocessableEntity}
			}
			return nil
		})
		if len(out.sent) != 2 || out.sent[0] != 10_000 || out.sent[1] != 5_000 || out.restored != 0 {
			t.Fatalf("rows per batch %v, %d handed back; want [10000 5000], 0", out.sent, out.restored)
		}
	})
}
