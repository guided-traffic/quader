package v1

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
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

func (rowRights) Know(_ context.Context, idx *authz.Index, _ authz.Subject, _ qname.Repo) (*authz.Index, error) {
	return idx, nil
}

func (d rowRights) CheckOn(idx *authz.Index, sub authz.Subject, in []authz.CheckItem) ([]bool, error) {
	return askedAsDecided(d.DecideOn, idx, sub, in)
}

// askedAsDecided answers the questions of a fake as its decisions, the way the engine answers them.
func askedAsDecided(decide func(context.Context, *authz.Index, authz.Subject, authz.Coordinate) authz.Decision, idx *authz.Index,
	sub authz.Subject, in []authz.CheckItem,
) ([]bool, error) {
	out := make([]bool, len(in))
	for i, it := range in {
		out[i] = decide(context.Background(), idx, sub, authz.Coordinate{
			Repository: it.Repository, Package: it.Package, Path: it.Path, Actions: []authz.Action{it.Action},
		}).Allowed()
	}
	return out, nil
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

func (d deliversOnly) Rules(context.Context, string) (remotecuration.Rules, error) { return d, nil }

func (d deliversOnly) Decide(name, version string) remotecuration.Decision {
	return remotecuration.Decision{Delivered: d[name+"@"+version]}
}

func (d deliversOnly) Package(string) remotecuration.Decision {
	return remotecuration.Decision{}
}

func (d deliversOnly) NarrowsVersions(string) bool { return true }

// unreadableRules is a decider whose rules cannot be read, as a replica's whose snapshot is not there.
type unreadableRules struct{}

func (unreadableRules) Rules(context.Context, string) (remotecuration.Rules, error) {
	return nil, errs.E(errs.Unavailable, errs.CodeUnavailable, "this replica could not confirm the repository in time; retry", errs.WithRetryAfter(time.Second))
}

// TestR_CUR_005_ADownloadIsNotStartedOnRulesNobodyRead: whoever may only populate a remote starts a version the rules deliver, so rules that
// cannot be read start nothing: the request answers 503 (Q-CUR-110). Unit: the handler over a queue in memory, microseconds, no data.
func TestR_CUR_005_ADownloadIsNotStartedOnRulesNobodyRead(t *testing.T) {
	m := &memQueue{}
	s := queueServer(t, m)
	start := func() queueAnswer {
		return askQueue(t, queueCaller(t, "mia", false), http.MethodPost, `{"level":"version","name":"left-pad","version":"1.0.0"}`,
			func(w http.ResponseWriter, r *http.Request) {
				s.StartRemoteDownload(w, r, "it", "npm-remote", gen.StartRemoteDownloadParams{})
			})
	}
	s.o.RemoteDownloads.Decider = unreadableRules{}
	if a := start(); a.status != http.StatusServiceUnavailable || len(m.rows) != 0 {
		t.Fatalf("a start without rules: %d %v with %d rows, want 503 and none", a.status, a.doc, len(m.rows))
	}
	s.o.RemoteDownloads.Decider = deliversOnly{}
	if a := start(); a.status != http.StatusForbidden || len(m.rows) != 0 {
		t.Fatalf("a start of a version the rules refuse: %d %v with %d rows, want 403 and none", a.status, a.doc, len(m.rows))
	}
	s.o.RemoteDownloads.Decider = deliversOnly{"left-pad@1.0.0": true}
	if a := start(); a.status != http.StatusAccepted || len(m.rows) != 1 {
		t.Fatalf("a start of a delivered version: %d %v with %d rows, want 202 and one", a.status, a.doc, len(m.rows))
	}
}

// TestR_CUR_005_ARetryAsksTheRightAStartAsks: the rows of a bulk carry the bulk's starter, so a starter who lost manage (a Maintainer
// made Reader) kept retrying every row of a bulk it started, versions the rules do not deliver included, as system work charged to
// nobody. A retry fetches again: the starter retries a row only while it holds the right a start of that row asks now (the populate
// right for a version the rules deliver, manage otherwise); a cancel only stops work and keeps the starter's path. Unit, microseconds,
// no data.
func TestR_CUR_005_ARetryAsksTheRightAStartAsks(t *testing.T) {
	const me, other = "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e01", "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e02"
	s := New(Options{})
	ctx := httpcaller.WithPrincipal(context.Background(), httpcaller.Principal{ID: me, Name: "mia"})
	target := downloadTarget{ID: 7, Key: qname.Repo{Project: "p", Key: "r"}, Rules: deliversOnly{"x@1.0.0": true}}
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

// TestR_CUR_012_ARowSaysWhetherTheCallerMayActOnIt: mayAct of a row is what a press of its Retry or Cancel is answered: for a row of a
// client or a probe by the right to download that version, per caller and per name, so who reads the metadata alone is offered nothing; a
// done row offers none. It is a question: with every read audited, a row writes no event. The real decision point over seven rows;
// milliseconds, no data.
func TestR_CUR_012_ARowSaysWhetherTheCallerMayActOnIt(t *testing.T) {
	row := func(id, name, version, by string, origin remotecuration.Origin, state remotecuration.State) queue.Row {
		return queue.Row{ID: id, RepoID: 1, Name: name, Version: version, StartedBy: by, Origin: origin, State: state}
	}
	mia := queueUsers["mia"]
	rows := []queue.Row{
		row("client", "left-pad", "1.0.0", "", remotecuration.OriginClient, remotecuration.StateFailed),
		row("probe", "express", "1.0.0", "", remotecuration.OriginProbe, remotecuration.StateWaiting),
		row("held", "express", "2.0.0", "", remotecuration.OriginClient, remotecuration.StateCancelled),
		row("bulk", "express", "1.0.0", "", remotecuration.OriginBulk, remotecuration.StateFailed),
		row("runs", "express", "2.0.0", mia, remotecuration.OriginPerson, remotecuration.StateRunning),
		row("failed", "express", "2.0.0", mia, remotecuration.OriginPerson, remotecuration.StateFailed),
		row("done", "left-pad", "1.0.0", "", remotecuration.OriginClient, remotecuration.StateDone),
	}
	for _, tc := range []struct {
		name, caller string
		source       authz.Source
		want         []string
	}{
		{"an auditor", "other", askSource{}, nil},
		{"an auditor who reads left-pad", "other", policySource{}, []string{"client"}},
		{"a reader who started two rows", "mia", askSource{}, []string{"client", "probe", "runs"}},
		{"a manager", "lead", askSource{}, []string{"client", "probe", "held", "bulk", "runs", "failed"}},
	} {
		t.Run("R-CUR-012 "+tc.name, func(t *testing.T) {
			rec := &captureRecorder{}
			e, err := authz.New(authz.Options{
				Source: tc.source, Changes: noChanges{}, Formats: catalog.Default(), Recorder: rec,
				Config: config.Authz{
					HideExistence: true, Cache: config.AuthzCache{MaxStaleness: 10 * time.Second}, Audit: config.AuthzAudit{Reads: config.AuthzReadsAll},
				},
			})
			if err == nil {
				err = e.Refresh(t.Context())
			}
			if err != nil {
				t.Fatal(err)
			}
			s := queueServer(t, &memQueue{})
			s.o.Repositories.Authz = e
			target := queueRemotes[0]
			target.Rules = deliversOnly{"left-pad@1.0.0": true, "express@1.0.0": true}
			ctx, acc, err := s.downloadAccess(httpcaller.WithPrincipal(t.Context(), queueCaller(t, tc.caller, false)), target.Key)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rows {
				want := slices.Contains(tc.want, r.ID)
				rec.events = nil
				if says := s.downloadView(ctx, acc, target, r)["mayAct"]; says != want {
					t.Errorf("the row %s says %v, want %v", r.ID, says, want)
				}
				if len(rec.events) != 0 {
					t.Errorf("the row %s wrote %d audit events, the first %+v", r.ID, len(rec.events), rec.events[0])
				}
				if r.State == remotecuration.StateDone {
					continue
				}
				if err := s.mayActOnRow(ctx, acc, target, r, !r.State.Active()); (err == nil) != want {
					t.Errorf("the act on the row %s is answered %v, want allowed %v", r.ID, err, want)
				}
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
	err = s.downloadError(ctx, acc, downloadTarget{ID: 7, Key: qname.Repo{Project: "p", Key: "r"}, Rules: remotecuration.DeliverAll{}}, &queue.IndexFailedError{Row: row, Until: until})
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
