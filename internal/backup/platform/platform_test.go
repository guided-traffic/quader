package platform_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/backup/platform"
	"github.com/guided-traffic/quader/internal/blob/s3"
)

type fakeBucket struct {
	status     string
	statusErr  error
	rules      []s3.NoncurrentExpiry
	lifecycleE error
}

func (f fakeBucket) VersioningStatus(context.Context) (string, error) { return f.status, f.statusErr }

func (f fakeBucket) NoncurrentExpiries(context.Context) ([]s3.NoncurrentExpiry, error) {
	return f.rules, f.lifecycleE
}

func mode(m string, err error) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return m, err }
}

// one is the bucket of the one connection default.
func one(b platform.Bucket) []platform.ConnectionBucket {
	return []platform.ConnectionBucket{{Connection: "default", Bucket: b}}
}

// TestR_HA_023_TheBucketChecksReportEachConnection (R-HA-023, backup-and-restore.md R-BAK-030): the versioning and lifecycle of
// every connection's bucket is a result of its own with the connection named, and the gauge carries the label connection.
func TestR_HA_023_TheBucketChecksReportEachConnection(t *testing.T) {
	rep, err := platform.Checker{
		ArchiveMode: mode("on", nil),
		Buckets: []platform.ConnectionBucket{
			{Connection: "default", Bucket: fakeBucket{status: "Enabled"}},
			{Connection: "secondary", Bucket: fakeBucket{status: "Suspended"}},
		},
		Settings: platform.Settings{ObjectVersioning: true},
	}.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]platform.Status{}
	for _, r := range rep.Results {
		got[r.Check+"/"+r.Connection] = r.Status
		if r.Check == platform.CheckObjectVersioning && !strings.HasPrefix(r.Detail, "connection "+r.Connection+": ") {
			t.Errorf("detail %q does not name the connection", r.Detail)
		}
	}
	if len(got) != 2 || got["object_versioning/default"] != platform.StatusOK || got["object_versioning/secondary"] != platform.StatusFailed {
		t.Fatalf("results = %v", got)
	}
	g := prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "quader_backup_check_ok"}, []string{"check", "connection"})
	platform.Export(g, rep)
	if v, ok := gather(t, g)["object_versioning/secondary"]; !ok || v != 0 {
		t.Errorf("object_versioning{connection=secondary} = %v, want 0", v)
	}
}

func run(t *testing.T, c platform.Checker) map[string]platform.Status {
	t.Helper()
	c.Now = func() time.Time { return time.Unix(1000, 0) }
	rep, err := c.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]platform.Status{}
	for _, r := range rep.Results {
		if r.Detail == "" {
			t.Errorf("%s has no detail", r.Check)
		}
		out[r.Check] = r.Status
	}
	return out
}

const day = 24 * time.Hour

// TestR_HA_023_PlatformChecks (R-HA-023): the checks report what the operator declared and nothing else.
func TestR_HA_023_PlatformChecks(t *testing.T) {
	t.Run("nothing declared, nothing checked: the gauge has no series", func(t *testing.T) {
		got := run(t, platform.Checker{ArchiveMode: mode("off", nil), Buckets: one(fakeBucket{}), Settings: platform.Settings{GracePeriod: day}})
		if len(got) != 0 {
			t.Errorf("results = %v", got)
		}
	})

	t.Run("archive_mode on passes, off fails, always passes", func(t *testing.T) {
		s := platform.Settings{RecoveryWindow: day, GracePeriod: day}
		for m, want := range map[string]platform.Status{"on": platform.StatusOK, "always": platform.StatusOK, "off": platform.StatusFailed} {
			if got := run(t, platform.Checker{ArchiveMode: mode(m, nil), Settings: s})[platform.CheckArchiveMode]; got != want {
				t.Errorf("archive_mode %s = %s, want %s", m, got, want)
			}
		}
	})

	t.Run("with archiving on, base backups are unknown, the detail names the chart's alerts, and the gauge has no series", func(t *testing.T) {
		rep, err := platform.Checker{ArchiveMode: mode("on", nil), Settings: platform.Settings{RecoveryWindow: day, GracePeriod: day}}.Run(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(rep.Results, func(r platform.Result) bool { return r.Check == platform.CheckBaseBackup })
		if i < 0 || rep.Results[i].Status != platform.StatusUnknown {
			t.Fatalf("results = %+v, want base_backup unknown", rep.Results)
		}
		for _, alert := range []string{"QuaderDatabaseBaseBackupStale", "QuaderDatabaseRecoveryWindowShort", "QuaderDatabaseBaseBackupUnwatched"} {
			if !strings.Contains(rep.Results[i].Detail, alert) {
				t.Errorf("detail %q does not name %s", rep.Results[i].Detail, alert)
			}
		}
		g := prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "quader_backup_check_ok"}, []string{"check", "connection"})
		platform.Export(g, rep)
		if got := gather(t, g); len(got) != 2 || got[platform.CheckArchiveMode] != 1 || got[platform.CheckGracePeriod] != 1 {
			t.Errorf("series = %v, want archive_mode and grace_period alone", got)
		}
		for name, c := range map[string]platform.Checker{
			"archiving off": {ArchiveMode: mode("off", nil), Settings: platform.Settings{RecoveryWindow: day, GracePeriod: day}},
			"no window":     {ArchiveMode: mode("on", nil), Settings: platform.Settings{GracePeriod: day}},
		} {
			if st, ok := run(t, c)[platform.CheckBaseBackup]; ok {
				t.Errorf("%s: base_backup = %s, want no result", name, st)
			}
		}
	})

	t.Run("the grace period must cover the window, or the bucket must be versioned", func(t *testing.T) {
		short := platform.Settings{RecoveryWindow: 7 * day, GracePeriod: day}
		if got := run(t, platform.Checker{ArchiveMode: mode("on", nil), Settings: short})[platform.CheckGracePeriod]; got != platform.StatusFailed {
			t.Errorf("grace 1d, window 7d = %s, want failed", got)
		}
		short.ObjectVersioning = true
		got := run(t, platform.Checker{ArchiveMode: mode("on", nil), Buckets: one(fakeBucket{status: "Enabled"}), Settings: short})
		if got[platform.CheckGracePeriod] != platform.StatusOK {
			t.Errorf("with versioning = %s, want ok", got[platform.CheckGracePeriod])
		}
		if got := run(t, platform.Checker{ArchiveMode: mode("on", nil), Settings: platform.Settings{RecoveryWindow: day, GracePeriod: day}})[platform.CheckGracePeriod]; got != platform.StatusOK {
			t.Errorf("grace equal to window = %s, want ok", got)
		}
	})

	t.Run("object_versioning: Enabled passes, Suspended and never-enabled fail, a denied read is unknown", func(t *testing.T) {
		s := platform.Settings{ObjectVersioning: true}
		for status, want := range map[string]platform.Status{"Enabled": platform.StatusOK, "Suspended": platform.StatusFailed, "": platform.StatusFailed} {
			if got := run(t, platform.Checker{Buckets: one(fakeBucket{status: status}), Settings: s})[platform.CheckObjectVersioning]; got != want {
				t.Errorf("versioning %q = %s, want %s", status, got, want)
			}
		}
		denied := fakeBucket{statusErr: fmt.Errorf("GetBucketVersioning: %w", s3.ErrProtectionUnknown)}
		if got := run(t, platform.Checker{Buckets: one(denied), Settings: s})[platform.CheckObjectVersioning]; got != platform.StatusUnknown {
			t.Errorf("denied = %s, want unknown", got)
		}
	})

	t.Run("noncurrent expiry must reach the window; no rule keeps everything", func(t *testing.T) {
		s := platform.Settings{ObjectVersioning: true, RecoveryWindow: 7 * day, GracePeriod: day}
		cases := []struct {
			b    fakeBucket
			want platform.Status
		}{
			{fakeBucket{status: "Enabled"}, platform.StatusOK},
			{fakeBucket{status: "Enabled", rules: []s3.NoncurrentExpiry{{Days: 7}}}, platform.StatusOK},
			{fakeBucket{status: "Enabled", rules: []s3.NoncurrentExpiry{{Days: 30}}}, platform.StatusOK},
			{fakeBucket{status: "Enabled", rules: []s3.NoncurrentExpiry{{Days: 3}}}, platform.StatusFailed},
			{fakeBucket{status: "Enabled", lifecycleE: s3.ErrProtectionUnknown}, platform.StatusUnknown},
		}
		for i, c := range cases {
			if got := run(t, platform.Checker{ArchiveMode: mode("on", nil), Buckets: one(c.b), Settings: s})[platform.CheckNoncurrentExpiry]; got != c.want {
				t.Errorf("case %d = %s, want %s", i, got, c.want)
			}
		}
	})

	t.Run("a rule for a prefix counts when it reaches the connection's blobs or journal, and the detail names the prefix", func(t *testing.T) {
		s := platform.Settings{ObjectVersioning: true, RecoveryWindow: 7 * day, GracePeriod: day}
		const blobs, keyed, jrn = "quader/sha256/", "quader/keyed/", "quader/_journal/"
		cases := []struct {
			name, prefix string
			rules        []s3.NoncurrentExpiry
			want         platform.Status
			detail       string
		}{
			{"another application's prefix", "quader", []s3.NoncurrentExpiry{{Prefix: "logs/", Days: 1}}, platform.StatusOK, "no lifecycle rule"},
			{"a name that only begins like the connection's", "quader", []s3.NoncurrentExpiry{{Prefix: "quader-old/", Days: 1}}, platform.StatusOK, "no lifecycle rule"},
			{"staging objects and probes", "quader", []s3.NoncurrentExpiry{{Prefix: "quader/_uploads/", Days: 1}, {Prefix: "quader/_probe/", Days: 1}}, platform.StatusOK, "no lifecycle rule"},
			{"the blobs", "quader", []s3.NoncurrentExpiry{{Prefix: blobs, Days: 1}}, platform.StatusFailed, "below " + blobs},
			{"the keyed blobs", "quader", []s3.NoncurrentExpiry{{Prefix: keyed, Days: 1}}, platform.StatusFailed, "below " + keyed},
			{"the journal", "quader", []s3.NoncurrentExpiry{{Prefix: jrn, Days: 1}}, platform.StatusFailed, "below " + jrn},
			{"a part of the blobs", "quader", []s3.NoncurrentExpiry{{Prefix: blobs + "ab/", Days: 1}}, platform.StatusFailed, "below " + blobs + "ab/"},
			{"a part of the connection's prefix", "quader", []s3.NoncurrentExpiry{{Prefix: "qua", Days: 1}}, platform.StatusFailed, "below qua"},
			{"a short rule beside a long one for the whole bucket", "quader", []s3.NoncurrentExpiry{{Days: 30}, {Prefix: blobs, Days: 1}}, platform.StatusFailed, "after 1 days"},
			{"a short rule elsewhere beside a long one for the whole bucket", "quader", []s3.NoncurrentExpiry{{Prefix: "logs/", Days: 1}, {Days: 30}}, platform.StatusOK, "after 30 days"},
			{"a connection at the bucket's root", "", []s3.NoncurrentExpiry{{Prefix: "sha256/", Days: 1}}, platform.StatusFailed, "below sha256/"},
		}
		for _, c := range cases {
			rep, err := platform.Checker{ArchiveMode: mode("on", nil), Settings: s, Buckets: []platform.ConnectionBucket{
				{Connection: "default", Prefix: c.prefix, Bucket: fakeBucket{status: "Enabled", rules: c.rules}},
			}}.Run(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(rep.Results, func(r platform.Result) bool { return r.Check == platform.CheckNoncurrentExpiry })
			if i < 0 || rep.Results[i].Status != c.want || !strings.Contains(rep.Results[i].Detail, c.detail) {
				t.Errorf("%s: results %+v, want %s with %q", c.name, rep.Results, c.want, c.detail)
			}
		}
	})

	t.Run("a read that fails for another reason is an error and stores nothing", func(t *testing.T) {
		boom := errors.New("connection reset")
		if _, err := (platform.Checker{ArchiveMode: mode("", boom), Settings: platform.Settings{RecoveryWindow: day}}).Run(t.Context()); err == nil {
			t.Error("archive_mode failure was swallowed")
		}
		if _, err := (platform.Checker{Buckets: one(fakeBucket{statusErr: boom}), Settings: platform.Settings{ObjectVersioning: true}}).Run(t.Context()); err == nil {
			t.Error("versioning failure was swallowed")
		}
	})
}

// gather returns the value of every series of g by its check label.
func gather(t *testing.T, g *prometheus.GaugeVec) map[string]float64 {
	t.Helper()
	reg := prometheus.NewRegistry()
	reg.MustRegister(g)
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]float64{}
	for _, mf := range mfs {
		for _, m := range mf.GetMetric() {
			key := m.GetLabel()[0].GetValue()
			if c := m.GetLabel()[1].GetValue(); c != "" {
				key += "/" + c
			}
			out[key] = m.GetGauge().GetValue()
		}
	}
	return out
}

// TestR_HA_023_ExportsTheGauge (R-HA-023, R-OPS-008): quader_backup_check_ok{check} is 1, 0, or absent.
func TestR_HA_023_ExportsTheGauge(t *testing.T) {
	g := prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "quader_backup_check_ok"}, []string{"check", "connection"})
	platform.Export(g, platform.Report{Results: []platform.Result{
		{Check: platform.CheckArchiveMode, Status: platform.StatusOK},
		{Check: platform.CheckObjectVersioning, Status: platform.StatusFailed},
		{Check: platform.CheckNoncurrentExpiry, Status: platform.StatusUnknown},
	}})
	got := gather(t, g)
	if len(got) != 2 || got[platform.CheckArchiveMode] != 1 || got[platform.CheckObjectVersioning] != 0 {
		t.Errorf("series = %v, want archive_mode 1 and object_versioning 0 and none for the unknown check", got)
	}
	platform.Export(g, platform.Report{})
	if got := gather(t, g); len(got) != 0 {
		t.Errorf("series = %v after an empty report: a check that is no longer declared must leave the gauge", got)
	}
}

// TestR_HA_023_TheArchiveOutcomeIsTheNewestAttempt: with archive_mode on, the check archive_outcome fails when the archive
// command's newest attempt failed, passes when it succeeded, and is unknown before the first attempt; a reading error fails the run.
func TestR_HA_023_TheArchiveOutcomeIsTheNewestAttempt(t *testing.T) {
	day := 24 * time.Hour
	t0 := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	before, after := t0.Add(-time.Hour), t0.Add(time.Hour)
	stats := func(a platform.Archiver, err error) func(context.Context) (platform.Archiver, error) {
		return func(context.Context) (platform.Archiver, error) { return a, err }
	}
	s := platform.Settings{RecoveryWindow: day, GracePeriod: day}
	for _, c := range []struct {
		name string
		a    platform.Archiver
		want platform.Status
	}{
		{"the newest attempt failed", platform.Archiver{LastArchivedAt: &before, LastFailedAt: &t0}, platform.StatusFailed},
		{"it never succeeded and failed", platform.Archiver{LastFailedAt: &t0}, platform.StatusFailed},
		{"it failed once and succeeded since", platform.Archiver{LastArchivedAt: &after, LastFailedAt: &t0}, platform.StatusOK},
		{"nothing was attempted yet", platform.Archiver{}, platform.StatusUnknown},
	} {
		got := run(t, platform.Checker{ArchiveMode: mode("on", nil), Archiver: stats(c.a, nil), Settings: s})[platform.CheckArchiveOutcome]
		if got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if _, ok := run(t, platform.Checker{ArchiveMode: mode("off", nil), Archiver: stats(platform.Archiver{LastFailedAt: &t0}, nil), Settings: s})[platform.CheckArchiveOutcome]; ok {
		t.Error("archive_outcome is checked although archive_mode is off")
	}
	if _, err := (platform.Checker{ArchiveMode: mode("on", nil), Archiver: stats(platform.Archiver{}, errors.New("boom")), Settings: s}).Run(t.Context()); err == nil {
		t.Error("a failed read of pg_stat_archiver passed")
	}
}
