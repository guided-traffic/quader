package v1

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// TestR_API_027_ACopysRequestAndItsJobAnswerAFailedFetchAlike: the member fetch of a copy's messages and version results is the same
// JSON in the answer of the request and in the result of its job, which is stored as internal/items writes it, both with every member set
// and with those absent that have nothing to say (Q-STOR-21860). Unit tier, no data, microseconds.
func TestR_API_027_ACopysRequestAndItsJobAnswerAFailedFetchAlike(t *testing.T) {
	retry := func(r remotecuration.RetryReason) items.CopyFetchRetry {
		return items.CopyFetchRetry{Decision: remotecuration.RetryNone, Reason: r}
	}
	for _, f := range []*items.CopyFetchFailure{
		{
			Class: remotecuration.ClassUpstreamRateLimited, Side: remotecuration.SideUpstream, Step: remotecuration.StepStatus, Code: errs.CodeUpstreamRateLimited,
			Status: 429, RetryAfter: 30, Retry: retry(remotecuration.RetryMayPass), Bound: &remotecuration.FailureBound{Key: "token_bytes", Limit: 1, Value: 2, RaisedBy: errs.RaisedByNobody}, Trace: "t1",
		},
		{
			Class: remotecuration.ClassCircuitOpen, Side: remotecuration.SideQuader, Step: remotecuration.StepRequest, Code: errs.CodeNotCachedOffline,
			Retry: retry(remotecuration.RetryRepeats),
		},
	} {
		res := items.CopyResult{
			Messages: []items.CopyMessage{{Level: "error", Path: "a", Code: errs.CodeConanNotCached, Text: "why", Fetch: f}},
			Versions: []items.CopyVersionResult{{Package: "a", Version: "1", Outcome: items.VersionRefused, Code: errs.CodeConanNotCached, Text: "why", Fetch: f, Files: 1}},
		}
		var job, request struct {
			Messages, Versions []struct{ Fetch map[string]any }
		}
		for v, into := range map[any]any{&res: &job, ptr(copyResultRep(res)): &request} {
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(b, into); err != nil {
				t.Fatal(err)
			}
		}
		if len(job.Messages) != 1 || len(job.Versions) != 1 || job.Messages[0].Fetch["code"] != f.Code || !reflect.DeepEqual(job, request) {
			t.Errorf("the job answers\n%+v, the request\n%+v", job, request)
		}
	}
}
