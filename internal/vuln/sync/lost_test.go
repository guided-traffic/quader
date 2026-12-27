package sync

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/match"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// R-VULN-004 "Failure": the failure of a run whose worker died belongs to the first ecosystem its checkpoint does not list as done, in the
// order the run takes them; a source with one row carries it there, and a source that is off, or a run that was done, carries none.
func TestR_VULN_004_TheFailureOfALostRunBelongsToTheFirstEcosystemThatIsNotDone(t *testing.T) {
	var cfg config.Vulnerabilities
	cfg.Enabled, cfg.Images.Enabled, cfg.Images.Scanner.Tool = true, true, store.SourceGrype
	cfg.Sources.OSV.Mode, cfg.Sources.KEV.Mode, cfg.Sources.EOL.Mode, cfg.Sources.EPSS.Mode = "online", "online", "online", "off"
	s := &Service{o: Options{Config: cfg, Adapters: func() map[string]match.Adapter {
		return map[string]match.Adapter{"npm": testAdapter{}, "NuGet": testAdapter{}, "PyPI": testAdapter{}}
	}}}
	for _, tt := range []struct {
		name, kind, checkpoint string
		want                   []syncRow
	}{
		{"no checkpoint", vuln.KindSyncOSV, ``, []syncRow{{"osv", "NuGet", "incremental"}, {"osv", "PyPI", "incremental"}, {"osv", "npm", "incremental"}}},
		{"one done", vuln.KindSyncOSVFull, `{"done":["NuGet"]}`, []syncRow{{"osv", "PyPI", "full"}, {"osv", "npm", "full"}}},
		{"in the batches of a full sync", vuln.KindSyncOSV, `{"done":["NuGet"],"ecosystem":"PyPI","batches":2}`, []syncRow{{"osv", "PyPI", "full"}, {"osv", "npm", "incremental"}}},
		{"all done", vuln.KindSyncOSV, `{"done":["NuGet","PyPI","npm"]}`, nil},
		{"a checkpoint that does not parse", vuln.KindSyncOSVFull, `7`, []syncRow{{"osv", "NuGet", "full"}, {"osv", "PyPI", "full"}, {"osv", "npm", "full"}}},
		{"the catalog", vuln.KindSyncKEV, ``, []syncRow{{"kev", "", "full"}}},
		{"the end of life data", vuln.KindSyncEOL, ``, []syncRow{{"eol", "", "full"}}},
		{"a source that is off", vuln.KindSyncEPSS, ``, nil},
		{"the database of the tool in use", vuln.KindSyncGrypeDB, ``, []syncRow{{"grype", "OCI", "full"}}},
		{"the database of the other tool", vuln.KindSyncTrivyDB, ``, nil},
		{"another kind", vuln.KindEvaluate, ``, nil},
	} {
		if got := s.lostRows(jobs.Job{Kind: tt.kind, Checkpoint: json.RawMessage(tt.checkpoint)}); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
	s.o.Config.Enabled = false
	if got := s.lostRows(jobs.Job{Kind: vuln.KindSyncOSV}); got != nil {
		t.Errorf("with the scanning off: %v", got)
	}
}

// R-VULN-004 "Failure": one attempt has one failure: a row whose last write is a recorded failure of the lost run is passed over, a row a
// newer run has attempted stays as it is, and every other row takes the failure, that of a run before this one included.
func TestR_VULN_004_AFailureTheLostRunRecordedItselfIsNotRecordedAgain(t *testing.T) {
	started := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	ended := started.Add(10 * time.Minute)
	failed := func(at time.Time) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"code":"upstream_timeout","at":"2026-12-01T10:01:00Z","attemptedAt":%q}`, at.Format("2006-01-02T15:04:05.999999-07:00")))
	}
	during := started.Add(time.Minute + 123456*time.Microsecond)
	for _, tt := range []struct {
		name string
		prev store.SyncState
		want verdict
	}{
		{"never attempted", store.SyncState{}, notRecorded},
		{"attempted by the run", store.SyncState{AttemptedAt: during}, notRecorded},
		{"attempted by the run, after a failure of the run before", store.SyncState{AttemptedAt: during, LastError: failed(started.Add(-time.Hour))}, notRecorded},
		{"attempted again after a failure of this run", store.SyncState{AttemptedAt: during, LastError: failed(started.Add(time.Second))}, notRecorded},
		{"not reached, failed in the run before", store.SyncState{AttemptedAt: started.Add(-time.Hour), LastError: failed(started.Add(-time.Hour))}, notRecorded},
		{"failed in this run", store.SyncState{AttemptedAt: during, LastError: failed(during)}, recorded},
		{"attempted by a newer run", store.SyncState{AttemptedAt: ended.Add(time.Second)}, attemptedSince},
		{"failed in a newer run", store.SyncState{AttemptedAt: ended.Add(time.Second), LastError: failed(ended.Add(time.Second))}, attemptedSince},
	} {
		if got := lostVerdict(tt.prev, started, ended); got != tt.want {
			t.Errorf("%s: verdict %d, want %d", tt.name, got, tt.want)
		}
	}
}
