package downloads_test

import (
	"errors"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/downloads"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/config"
)

// usageRows are n rows of a few bytes, each of its own count.
func usageRows(n int) []iface.UsageRow {
	rows := make([]iface.UsageRow, n)
	for i := range rows {
		rows[i] = iface.UsageRow{Subject: "user:u1", Repository: "web/npm-all", Requests: int64(i + 1)}
	}
	return rows
}

func stateOnly() iface.ReplicaStatus {
	return iface.ReplicaStatus{Replica: "replica-a", SharedState: iface.SharedState{State: iface.SharingPerReplica, Replicas: 1}}
}

// TestR_LIM_045_EveryFlushSendsTheUsageAndTheStateAlsoWithoutDownloads: while downloads are not recorded every flush still sends a
// batch with the usage and the replica's state and no event; a flush without usage sends the state alone. A usage the main installation
// did not answer for is sent again as it was, with its stream and number, and what was counted meanwhile waits for the next cut.
// Rows of bytes, milliseconds.
func TestR_LIM_045_EveryFlushSendsTheUsageAndTheStateAlsoWithoutDownloads(t *testing.T) {
	cuts := 0
	e := newEnv(t, func(_ *config.BastionAudit, o *downloads.ReporterOptions) {
		o.Usage = func() iface.UsageReport {
			cuts++
			if cuts == 3 {
				return iface.UsageReport{BucketSeconds: 300}
			}
			return iface.UsageReport{BucketSeconds: 300, Rows: []iface.UsageRow{{Subject: "user:u1", Repository: "web/npm-all", Requests: int64(cuts)}}}
		}
		o.Status = stateOnly
	})
	var lost iface.DownloadsRequest
	e.snd.lose = func(n int, req iface.DownloadsRequest) error {
		if n == 1 {
			lost = req // taken, and the answer never came
			return errors.New("the connection was cut")
		}
		return nil
	}
	for range 4 {
		downloads.Flush(t.Context(), e.r)
	}
	all := e.snd.all()
	if len(all) != 3 || cuts != 3 {
		t.Fatalf("%d batches answered for, %d cuts; want 3 and 3", len(all), cuts)
	}
	for i, b := range all {
		if err := b.Usage.Validate(); err != nil || len(b.Events) != 0 || b.Status.Replica != "replica-a" {
			t.Fatalf("batch %d %+v: %v", i, b, err)
		}
	}
	if lost.Stream == "" || all[0].Stream != lost.Stream || all[0].Sequence != lost.Sequence || !reflect.DeepEqual(all[0].Usage, lost.Usage) {
		t.Fatalf("sent again as %+v, want it unchanged: %+v", all[0], lost)
	}
	if b := all[1]; b.Stream != lost.Stream || b.Sequence != lost.Sequence+1 || b.Usage.Rows[0].Requests != 2 {
		t.Fatalf("the next cut %+v", b)
	}
	if b := all[2]; !b.Usage.Empty() || b.Stream != "" {
		t.Fatalf("a flush without usage sent %+v", b)
	}
	other := newEnv(t, func(_ *config.BastionAudit, o *downloads.ReporterOptions) {
		o.Usage = func() iface.UsageReport { return iface.UsageReport{Rows: usageRows(1)} }
	})
	downloads.Flush(t.Context(), other.r)
	if b := other.snd.all()[0]; b.Stream == lost.Stream || b.Sequence != 1 {
		t.Fatalf("another start of the process took the stream %q, number %d", b.Stream, b.Sequence)
	}
}

// TestR_LIM_045_OnlyTheFirstBatchOfAFlushCarriesTheReport: five events in batches of two send the state once.
func TestR_LIM_045_OnlyTheFirstBatchOfAFlushCarriesTheReport(t *testing.T) {
	reports := 0
	e := newEnv(t, func(c *config.BastionAudit, o *downloads.ReporterOptions) {
		c.BatchSize, c.FlushInterval = 2, time.Hour
		o.Usage = func() iface.UsageReport { return iface.UsageReport{} }
		o.Status = func() iface.ReplicaStatus { reports++; return stateOnly() }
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
// three batches of 10,000, 10,000 and 5,000 rows, numbered in order, the state and the overflow with the first. The part the main
// installation did not answer for and the parts after it go with the next flush under their numbers, never one it took; a part it
// refused for good is lost alone. Rows of a few bytes, under a second.
func TestR_LIM_045_AFlushSendsItsUsageInBatchesOfAtMostMaxUsageRows(t *testing.T) {
	type part struct {
		rows     int
		sequence int64
	}
	flush := func(t *testing.T, fail func(n int) error) (parts []part, again []part) {
		t.Helper()
		cuts := 0
		e := newEnv(t, func(c *config.BastionAudit, o *downloads.ReporterOptions) {
			c.BatchSize, c.FlushInterval = 2, time.Hour
			o.Usage = func() iface.UsageReport {
				if cuts++; cuts > 1 {
					return iface.UsageReport{}
				}
				return iface.UsageReport{BucketSeconds: 300, Rows: usageRows(25_000), Overflow: []iface.UsageOverflow{{SubjectKind: "anonymous", Repository: "web/npm-all", Subjects: 3}}}
			}
			o.Status = stateOnly
		})
		e.snd.fail = fail
		e.r.SetEnabled(true)
		for i := range 3 {
			e.r.Add(ev(i))
		}
		downloads.Flush(t.Context(), e.r)
		first := len(e.snd.all())
		for i, b := range e.snd.all() {
			if isFirst := i == 0; (b.Status.Replica == "replica-a") != isFirst || (len(b.Usage.Overflow) == 1) != isFirst {
				t.Errorf("batch %d: state %q, %d overflow rows; only the first carries them", i+1, b.Status.Replica, len(b.Usage.Overflow))
			}
		}
		downloads.Flush(t.Context(), e.r)
		for i, b := range e.snd.all() {
			p := part{len(b.Usage.Rows), b.Sequence}
			switch {
			case i < first:
				parts = append(parts, p)
			case p.rows > 0:
				again = append(again, p)
			}
		}
		return parts, again
	}
	away := errors.New("the main installation is away")
	for _, tc := range []struct {
		name         string
		second       error // what the second batch meets
		parts, again []part
	}{
		{"three batches", nil, []part{{10_000, 1}, {10_000, 2}, {5_000, 3}}, nil},
		{"the second batch was not answered", away, []part{{10_000, 1}}, []part{{10_000, 2}, {5_000, 3}}},
		{"the second batch was refused for good", &mainclient.AnswerError{Status: http.StatusUnprocessableEntity}, []part{{10_000, 1}, {5_000, 3}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parts, again := flush(t, func(n int) error {
				if n == 2 {
					return tc.second
				}
				return nil
			})
			if !slices.Equal(parts, tc.parts) || !slices.Equal(again, tc.again) {
				t.Fatalf("sent %v, then %v; want %v, then %v", parts, again, tc.parts, tc.again)
			}
		})
	}
}

// TestR_BAS_010_ADrainSaysGoodbyeAndNothingFollowsIt: the state of an ordinary flush says nothing of leaving, the drain's does, and no
// flush after it sends a state that would read as a replica that runs; while the main installation is unreachable nothing is sent. No
// data.
func TestR_BAS_010_ADrainSaysGoodbyeAndNothingFollowsIt(t *testing.T) {
	state := func(_ *config.BastionAudit, o *downloads.ReporterOptions) {
		o.Status, o.Usage = stateOnly, func() iface.UsageReport { return iface.UsageReport{BucketSeconds: 300} }
	}
	e := newEnv(t, state)
	downloads.Flush(t.Context(), e.r)
	if err := e.r.Drain(t.Context()); err != nil {
		t.Fatal(err)
	}
	downloads.Flush(t.Context(), e.r)
	all := e.snd.all()
	if len(all) != 2 || all[0].Status.Leaving || !all[1].Status.Leaving {
		t.Fatalf("%d states sent: %+v; want an ordinary one and the goodbye", len(all), all)
	}
	alone := newEnv(t, state)
	alone.reachable.Store(false)
	if err := alone.r.Drain(t.Context()); err != nil || alone.snd.tries() != 0 {
		t.Fatalf("a drain without the main installation tried to send %d times (%v)", alone.snd.tries(), err)
	}
}
