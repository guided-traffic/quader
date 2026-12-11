package sync

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/vuln/match"
)

// resultRun records what a run sets as its result.
type resultRun struct{ result any }

func (*resultRun) LoadCheckpoint(any) (bool, error)                            { return false, nil }
func (*resultRun) SaveCheckpoint(context.Context, any) error                   { return nil }
func (*resultRun) SaveProgress(context.Context, int64, int64, jobs.Unit) error { return nil }
func (r *resultRun) SetResult(v any) error                                     { r.result = v; return nil }

// R-OPS-019, Q-OPS-187: the result of vuln-sync-osv is a JSON object, as that of every job kind, so that the jobs API answers it.
func TestR_OPS_019_TheResultOfTheOSVSyncIsAnObject(t *testing.T) {
	cfg := config.Vulnerabilities{Enabled: true}
	s := &Service{o: Options{Config: cfg, Adapters: func() map[string]match.Adapter { return nil }}}
	run := &resultRun{}
	if err := s.RunOSV(context.Background(), run, Params{}, false); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(run.result)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || string(obj["ecosystems"]) != "[]" {
		t.Fatalf("%s: %v", raw, err)
	}
}

// R-VULN-057: each tool's database task skips in an installation of the other tool, and touches no row: Trivy's task finds no image of its
// database in Grype's repository, and would otherwise record a failure every sixth hour.
func TestR_VULN_057_TheOtherToolsDatabaseTaskSkips(t *testing.T) {
	for _, c := range []struct{ tool, other string }{{"grype", "trivy"}, {"trivy", "grype"}} {
		cfg := config.Vulnerabilities{Enabled: true}
		cfg.Images.Enabled = true
		cfg.Images.Scanner.Tool = c.tool
		s := &Service{o: Options{Config: cfg}}
		run := &resultRun{}
		var err error
		if c.other == "trivy" {
			err = s.RunTrivyDB(context.Background(), run, "job")
		} else {
			err = s.RunGrypeDB(context.Background(), run)
		}
		got, _ := run.result.(map[string]string)
		if err != nil || got["skipped"] != "the image scanning runs "+c.tool {
			t.Fatalf("%s's task with the tool %s: %v %v", c.other, c.tool, run.result, err)
		}
	}
}
