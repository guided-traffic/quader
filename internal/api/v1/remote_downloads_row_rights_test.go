package v1

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
)

// rowRights answers manage and the populate right as the caller holds them now.
type rowRights struct {
	authz.Decider
	manage, populate bool
}

func (rowRights) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return nil, nil
}

func (d rowRights) DecideOn(_ context.Context, _ *authz.Index, _ authz.Subject, c authz.Coordinate) authz.Decision {
	if len(c.Actions) == 1 && c.Actions[0] == authz.Manage && d.manage {
		return authz.Decision{Outcome: authz.Allow}
	}
	return authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonNoGrant}
}

func (d rowRights) MayPopulateOn(context.Context, *authz.Index, authz.Subject, authz.Coordinate) authz.Decision {
	if d.populate {
		return authz.Decision{Outcome: authz.Allow}
	}
	return authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonNoGrant}
}

// deliversOnly delivers the versions it names.
type deliversOnly map[string]bool

func (d deliversOnly) Decide(_ context.Context, _, name, version string) remotecuration.Decision {
	return remotecuration.Decision{Delivered: d[name+"@"+version]}
}

func (d deliversOnly) Package(context.Context, string, string) remotecuration.Decision {
	return remotecuration.Decision{}
}

// TestR_CUR_005_ARetryAsksTheRightAStartAsks: the rows of a bulk carry the bulk's starter, so a starter who lost manage (a Maintainer
// made Reader) kept retrying every row of a bulk it started, versions the rules do not deliver included, as system work charged to
// nobody. A retry fetches again: the starter retries a row only while it holds the right a start of that row asks now (the populate
// right for a version the rules deliver, manage otherwise); a cancel only stops work and keeps the starter's path. Unit, microseconds,
// no data.
func TestR_CUR_005_ARetryAsksTheRightAStartAsks(t *testing.T) {
	const me, other = "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e01", "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e02"
	s := New(Options{RemoteDownloads: RemoteDownloadsServices{Decider: deliversOnly{"x@1.0.0": true}}})
	ctx := httpcaller.WithPrincipal(context.Background(), httpcaller.Principal{ID: me, Name: "mia"})
	target := downloadTarget{ID: 7, Key: qname.Repo{Project: "p", Key: "r"}}
	row := func(version, by string, origin remotecuration.Origin) queue.Row {
		return queue.Row{ID: "row", Name: "x", Version: version, StartedBy: by, Origin: origin, BulkID: "bulk"}
	}
	cases := []struct {
		name          string
		rights        rowRights
		row           queue.Row
		retry, cancel bool
	}{
		{"a manager, a row of another's bulk the rules do not deliver", rowRights{manage: true}, row("2.0.0", other, remotecuration.OriginPerson), true, true},
		{"the starter who still manages, a version the rules do not deliver", rowRights{manage: true}, row("2.0.0", me, remotecuration.OriginPerson), true, true},
		{"the starter made Reader, a version the rules do not deliver", rowRights{populate: true}, row("2.0.0", me, remotecuration.OriginPerson), false, true},
		{"the starter made Reader, a delivered version it may still download", rowRights{populate: true}, row("1.0.0", me, remotecuration.OriginPerson), true, true},
		{"the starter without the populate right, a delivered version", rowRights{}, row("1.0.0", me, remotecuration.OriginPerson), false, true},
		{"a reader, another person's row of a delivered version", rowRights{populate: true}, row("1.0.0", other, remotecuration.OriginPerson), false, false},
		{"a reader, a client's row of a delivered version", rowRights{populate: true}, row("1.0.0", "", remotecuration.OriginClient), true, true},
		{"a reader, a client's row of a version the rules do not deliver", rowRights{populate: true}, row("2.0.0", "", remotecuration.OriginClient), false, false},
	}
	for _, tc := range cases {
		t.Run("R-CUR-005 "+tc.name, func(t *testing.T) {
			acc, err := edge.Begin(ctx, tc.rights, authz.Subject{Name: "mia"})
			if err != nil {
				t.Fatal(err)
			}
			if err := s.mayActOnRow(ctx, acc, target, tc.row, true); (err == nil) != tc.retry {
				t.Errorf("retry: %v, want allowed %v", err, tc.retry)
			}
			if err := s.mayActOnRow(ctx, acc, target, tc.row, false); (err == nil) != tc.cancel {
				t.Errorf("cancel: %v, want allowed %v", err, tc.cancel)
			}
		})
	}
}

// TestR_CUR_011_AReadOfTheIndexThatFailedLatelyAnswers409WithItsRow: a start of a level whose read of the index failed within the hour is
// answered 409 index_read_failed with the failed row, as already_queued names a waiting one, with retryAt and Retry-After, so the screen
// shows that failure and starts no other row (remote-curation.md Q-CUR-301). Unit, microseconds, no data.
func TestR_CUR_011_AReadOfTheIndexThatFailedLatelyAnswers409WithItsRow(t *testing.T) {
	const me = "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e01"
	s := New(Options{})
	ctx := httpcaller.WithPrincipal(context.Background(), httpcaller.Principal{ID: me, Name: "mia"})
	acc, err := edge.Begin(ctx, rowRights{populate: true}, authz.Subject{Name: "mia"})
	if err != nil {
		t.Fatal(err)
	}
	finished := time.Now().Add(-10 * time.Minute)
	row := queue.Row{
		ID: "row", Name: "10/CRB/x86_64/os", Probe: &queue.Probe{Index: true}, StartedBy: me, Origin: remotecuration.OriginPerson,
		State: remotecuration.StateFailed, FinishedAt: &finished,
		Failure: &remotecuration.Failure{Class: remotecuration.ClassUpstreamNotFound, Status: 404},
	}
	until := finished.Add(queue.IndexFailureHold)
	err = s.downloadError(ctx, acc, downloadTarget{ID: 7, Key: qname.Repo{Project: "p", Key: "r"}}, &queue.IndexFailedError{Row: row, Until: until})
	e, ok := errs.As(err)
	if !ok || e.Status() != 409 || e.Code != errs.CodeIndexReadFailed || e.Extensions["retryAt"] != until.UTC() ||
		e.RetryAfter < 49*time.Minute || e.RetryAfter > 51*time.Minute {
		t.Fatalf("the answer: %v; want 409 index_read_failed, retryAt %s and Retry-After of about 50 minutes", err, until)
	}
	if v, _ := e.Extensions["download"].(map[string]any); v["id"] != "row" || v["state"] != remotecuration.StateFailed || v["index"] != true ||
		v["failure"] == nil {
		t.Errorf("the answer's download: %v; want the failed row with its failure", e.Extensions["download"])
	}
}
