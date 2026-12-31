package v1

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
)

// TestR_CUR_035_TheStagesOfAFailedDownload: the API composes a failed download's five stages from the failure's step and file and the
// row's counters (remote-curation.md R-CUR-035, Q-CUR-316): the stages before the failed one passed with what they learned, the failed
// one carries the code and its exchange, the rest are not reached; a client's fetch skips the plan, a run whose files were all stored
// already skips the transfer and the verification, a done row that keeps a refusal says its counters. Unit, microseconds, no data.
func TestR_CUR_035_TheStagesOfAFailedDownload(t *testing.T) {
	exchanges := []remotecuration.FailureExchange{
		{Role: remotecuration.ExchangePlan, Method: "GET", Address: "https://registry.example/left-pad", Status: 200, Received: 900, Ms: 12},
		{
			Role: remotecuration.ExchangeFile, Method: "GET", Address: "https://registry.example/left-pad/-/left-pad-1.3.0.tgz", Status: 503,
			Received: 120, Ms: 30, AnsweredHost: "cdn.example",
		},
	}
	failed := func(step remotecuration.FailureStep, code, file string) *remotecuration.Failure {
		return &remotecuration.Failure{Class: remotecuration.ClassUpstreamError, Step: step, Code: code, File: file, Exchanges: exchanges}
	}
	const tgz = "left-pad/-/left-pad-1.3.0.tgz"
	cases := []struct {
		name   string
		row    queue.Row
		states [5]string
		// reason is the failed or skipped stage's reason, at the stage at.
		at     int
		reason string
	}{
		{
			"a document the plan reads",
			queue.Row{State: remotecuration.StateWaiting, Failure: failed(remotecuration.StepStatus, "upstream_error", "")},
			[5]string{stageFailed, stageNotReached, stageNotReached, stageNotReached, stageNotReached},
			0, "upstream_error",
		},
		{
			"a manifest above Quader's bound",
			queue.Row{State: remotecuration.StateFailed, Failure: &remotecuration.Failure{
				Class: remotecuration.ClassBound, Step: remotecuration.StepParse, Code: "ollama_manifest_invalid",
				Bound: &remotecuration.FailureBound{Key: "model_layers", Limit: 10000, Value: 12000, RaisedBy: errs.RaisedByNobody},
			}},
			[5]string{stageFailed, stageNotReached, stageNotReached, stageNotReached, stageNotReached},
			0, "ollama_manifest_invalid",
		},
		{
			"the gate refuses the file",
			queue.Row{State: remotecuration.StateFailed, Files: 1, Failure: &remotecuration.Failure{
				Class: remotecuration.ClassGateRefused, Step: remotecuration.StepGate, Code: "vulnerability_blocked", File: tgz,
			}},
			[5]string{stagePassed, stageFailed, stageNotReached, stageNotReached, stageNotReached},
			1, "vulnerability_blocked",
		},
		{
			"a file's 503",
			queue.Row{State: remotecuration.StateWaiting, Files: 2, Stored: 1, Bytes: 4096, Failure: failed(remotecuration.StepStatus, "upstream_error", tgz)},
			[5]string{stagePassed, stagePassed, stageFailed, stageNotReached, stageNotReached},
			2, "upstream_error",
		},
		{
			"a connection that fails at TLS",
			queue.Row{State: remotecuration.StateFailed, Files: 1, Failure: failed(remotecuration.StepTLS, "tls_untrusted", tgz)},
			[5]string{stagePassed, stagePassed, stageFailed, stageNotReached, stageNotReached},
			2, "tls_untrusted",
		},
		{
			"a digest that does not match",
			queue.Row{State: remotecuration.StateFailed, Files: 1, Failure: failed(remotecuration.StepVerify, "upstream_integrity_mismatch", tgz)},
			[5]string{stagePassed, stagePassed, stagePassed, stageFailed, stageNotReached},
			3, "upstream_integrity_mismatch",
		},
		{
			"a file the format refused",
			queue.Row{State: remotecuration.StateFailed, Files: 1, Failure: failed(remotecuration.StepParse, "upstream_error", tgz)},
			[5]string{stagePassed, stagePassed, stagePassed, stageFailed, stageNotReached},
			3, "upstream_error",
		},
		{
			"the object store",
			queue.Row{State: remotecuration.StateWaiting, Files: 1, Failure: failed(remotecuration.StepStore, "object_store_unavailable", tgz)},
			[5]string{stagePassed, stagePassed, stagePassed, stagePassed, stageFailed},
			4, "object_store_unavailable",
		},
		{
			"every file stored already, the mark fails",
			queue.Row{
				State: remotecuration.StateWaiting, Files: 3, Present: 3,
				Failure: failed(remotecuration.StepStore, "database_timeout", "left-pad"),
			},
			[5]string{stagePassed, stagePassed, stageSkipped, stageSkipped, stageFailed},
			2, reasonAlreadyStored,
		},
		{
			"the job's time with files begun",
			queue.Row{State: remotecuration.StateWaiting, Files: 2, Stored: 1, Bytes: 1 << 20, Failure: &remotecuration.Failure{
				Class: remotecuration.ClassBound, Step: remotecuration.StepBody, Code: remotecuration.CodeDownloadTimeout,
			}},
			[5]string{stagePassed, stagePassed, stageFailed, stageNotReached, stageNotReached},
			2, remotecuration.CodeDownloadTimeout,
		},
		{
			"a client's failed fetch",
			queue.Row{
				State: remotecuration.StateFailed, Origin: remotecuration.OriginClient,
				Failure: failed(remotecuration.StepStatus, "upstream_error", tgz),
			},
			[5]string{stageSkipped, stagePassed, stageFailed, stageNotReached, stageNotReached},
			0, reasonClientFetch,
		},
		{
			"a done row whose every file the gate refused",
			queue.Row{
				State: remotecuration.StateDone, Files: 2, Refused: 2,
				Failure: &remotecuration.Failure{Class: remotecuration.ClassGateRefused, Step: remotecuration.StepGate, Code: "vulnerability_blocked", File: tgz},
			},
			[5]string{stagePassed, stageFailed, stageNotReached, stageNotReached, stageNotReached},
			1, "vulnerability_blocked",
		},
		{
			"a done row that stored the rest",
			queue.Row{
				State: remotecuration.StateDone, Files: 3, Refused: 1, Stored: 2, Bytes: 4096,
				Failure: &remotecuration.Failure{Class: remotecuration.ClassGateRefused, Step: remotecuration.StepGate, Code: "vulnerability_blocked", File: tgz},
			},
			[5]string{stagePassed, stagePassed, stagePassed, stagePassed, stagePassed},
			-1, "",
		},
	}
	for _, tc := range cases {
		t.Run("R-CUR-035 "+tc.name, func(t *testing.T) {
			got := downloadStages(tc.row, failureReader{})
			if len(got) != 5 {
				t.Fatalf("%d stages, want 5", len(got))
			}
			for i, st := range got {
				if st.Stage != [5]string{stagePlan, stageGate, stageTransfer, stageVerify, stageStore}[i] || st.State != tc.states[i] {
					t.Errorf("stage %d: %s %s, want %s", i, st.Stage, st.State, tc.states[i])
				}
				if (st.State == stagePassed || st.State == stageNotReached) && st.Reason != nil {
					t.Errorf("%s %s has the reason %q", st.Stage, st.State, *st.Reason)
				}
			}
			if tc.at >= 0 && (got[tc.at].Reason == nil || *got[tc.at].Reason != tc.reason) {
				t.Errorf("%s: reason %v, want %q", got[tc.at].Stage, got[tc.at].Reason, tc.reason)
			}
		})
	}

	t.Run("R-CUR-035 the stages before say what they learned, the failed one its file and exchange", func(t *testing.T) {
		row := queue.Row{
			State: remotecuration.StateWaiting, Files: 3, Refused: 1, Stored: 1, Present: 0, Bytes: 4096,
			Failure: failed(remotecuration.StepStatus, "upstream_error", tgz),
		}
		got := downloadStages(row, failureReader{})
		want := map[string][]stageFact{
			stagePlan:     {{"files", "3"}},
			stageGate:     {{"admitted", "2"}, {"refused", "1"}},
			stageTransfer: {{"bytes", "4096"}, {"file", tgz}},
			stageVerify:   {},
			stageStore:    {},
		}
		for _, st := range got {
			if !slices.Equal(st.Facts, want[st.Stage]) {
				t.Errorf("%s facts %v, want %v", st.Stage, st.Facts, want[st.Stage])
			}
		}
		x := got[2].Exchange
		if x == nil || x["status"] != 503 || x["role"] != remotecuration.ExchangeFile || x["answeredHost"] != nil {
			t.Errorf("the transfer's exchange %v, want the file's 503 without the answered host for a reader", x)
		}
		if up := downloadStages(row, failureReader{upstream: true, addresses: true})[2].Exchange; up["answeredHost"] != "cdn.example" {
			t.Errorf("an upstream reader's exchange %v, want the answered host", up)
		}
		if got[0].Exchange != nil || got[1].Exchange != nil {
			t.Error("a passed stage carries an exchange")
		}
	})

	t.Run("R-CUR-035 a failed plan carries the plan's exchange, a bound its facts", func(t *testing.T) {
		row := queue.Row{State: remotecuration.StateFailed, Failure: &remotecuration.Failure{
			Class: remotecuration.ClassBound, Step: remotecuration.StepParse, Code: "ollama_manifest_invalid", Received: 316007,
			Bound: &remotecuration.FailureBound{Key: "model_layers", Limit: 10000, Value: 12000, RaisedBy: errs.RaisedByNobody}, Exchanges: exchanges[:1],
		}}
		got := downloadStages(row, failureReader{})[0]
		if got.Exchange == nil || got.Exchange["role"] != remotecuration.ExchangePlan {
			t.Errorf("the plan's exchange %v", got.Exchange)
		}
		want := []stageFact{{"files", "0"}, {"received", "316007"}, {"bound", "model_layers"}, {"limit", "10000"}, {"value", "12000"}}
		if !slices.Equal(got.Facts, want) {
			t.Errorf("facts %v, want %v", got.Facts, want)
		}
	})

	t.Run("R-CUR-035 a row without a failure has no stages", func(t *testing.T) {
		if got := downloadStages(queue.Row{State: remotecuration.StateDone, Files: 1, Stored: 1}, failureReader{upstream: true, addresses: true}); got != nil {
			t.Errorf("stages %v", got)
		}
	})
}
