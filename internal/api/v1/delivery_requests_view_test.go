package v1

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/catalogue"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
	"github.com/guided-traffic/quader/internal/remotecuration/requests"
)

// TestR_CUR_015_TheExaminationIsTheDecidersAlone: what each kind of caller reads of a request whose examination ran (Q-CUR-283). A
// decider reads the examination's row, the versions it stored and why it did not start; the asker and any other reader read null and []
// in every state of the examination (stored, failed upstream_not_found, refused), and the request's own state, its decision and the
// reason of a decline. The queue's rows and bulks of origin request are the deciders' alone too, and so is a version they stored in the
// catalogue's answer. Unit, microseconds, no database.
func TestR_CUR_015_TheExaminationIsTheDecidersAlone(t *testing.T) {
	const asker, other = "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e11", "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e12"
	s := New(Options{})
	target := downloadTarget{ID: 7, Key: qname.Repo{Project: "p", Key: "npm-remote"}, Format: "npm"}
	refused := "Your download budget of npm-remote is spent until 14:00."
	reason := "Not for production use."
	version := "1.0.0"
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	examinations := map[string]requests.View{
		"stored": {
			Entry:       requests.Entry{ID: "e1", Name: "@acme/b", State: rc.RequestOpen, Askers: 1, FirstAt: now, LastAt: now},
			Examination: &queue.Row{ID: "row", Name: "@acme/b", Version: version, Origin: rc.OriginRequest, State: rc.StateDone, StartedBy: asker},
			Examined:    []requests.Examined{{Version: version, FetchedAt: now, Files: 1}},
		},
		"failed upstream_not_found": {
			Entry: requests.Entry{ID: "e2", Name: "@acme/typo", State: rc.RequestOpen, Askers: 1, FirstAt: now, LastAt: now},
			Examination: &queue.Row{
				ID: "row2", Name: "@acme/typo", Version: version, Origin: rc.OriginRequest, State: rc.StateFailed, StartedBy: asker,
				Failure: &rc.Failure{Class: rc.ClassUpstreamNotFound, Code: "upstream_not_found", Status: 404},
			},
		},
		"refused": {
			Entry: requests.Entry{ID: "e3", Name: "@acme/c", State: rc.RequestOpen, Askers: 1, FirstAt: now, LastAt: now, ExaminationRefused: &refused},
		},
		"declined": {
			Entry:    requests.Entry{ID: "e4", Name: "@acme/d", State: rc.RequestDeclined, Askers: 1, FirstAt: now, LastAt: now, DeclineReason: &reason},
			Examined: []requests.Examined{{Version: version, FetchedAt: now, Files: 1}},
		},
	}
	for _, caller := range []struct {
		name    string
		id      string
		decides bool
	}{
		{"a decider", other, true},
		{"the asker", asker, false},
		{"another reader", other, false},
	} {
		ctx := httpcaller.WithPrincipal(context.Background(), httpcaller.Principal{ID: caller.id, Name: "mia"})
		acc, err := edge.Begin(ctx, rowRights{manage: caller.decides}, authz.Subject{Name: "mia"})
		if err != nil {
			t.Fatal(err)
		}
		for state, v := range examinations {
			v.Askers = []requests.Asker{{ID: asker, Name: "dev", AskedAt: now}}
			t.Run("R-CUR-015 "+caller.name+", an examination "+state, func(t *testing.T) {
				got := s.requestView(ctx, acc, target, caller.decides, v)
				shown := got["examination"] != nil || len(got["examined"].([]map[string]any)) > 0 || got["examinationRefused"] != nil
				if shown != caller.decides {
					t.Errorf("examination %v, examined %v, examinationRefused %v: shown %v, want %v",
						got["examination"], got["examined"], got["examinationRefused"], shown, caller.decides)
				}
				if got["state"] != v.State || got["declineReason"] != v.DeclineReason {
					t.Errorf("state %v, declineReason %v: every caller of the list reads the request's own state and the decider's reason", got["state"], got["declineReason"])
				}
			})
		}

		t.Run("R-CUR-015 "+caller.name+", the queue's rows and bulks of a request", func(t *testing.T) {
			row := queue.Row{ID: "row", Name: "@acme/b", Version: version, Origin: rc.OriginRequest, StartedBy: asker}
			if hidden := s.rowHidden(ctx, acc, target, row); hidden == caller.decides {
				t.Errorf("a request's row hidden %v, want %v", hidden, !caller.decides)
			}
			if hidden := bulkHidden(ctx, acc, target.Key, queue.Bulk{ID: "b", Origin: rc.OriginRequest}); hidden == caller.decides {
				t.Errorf("a request's bulk hidden %v, want %v", hidden, !caller.decides)
			}
			person := queue.Row{ID: "row3", Name: "left-pad", Version: version, Origin: rc.OriginPerson, StartedBy: other}
			if s.rowHidden(ctx, acc, target, person) || bulkHidden(ctx, acc, target.Key, queue.Bulk{ID: "b2", Origin: rc.OriginBulk}) {
				t.Error("a person's row or bulk is hidden: only a request's examination is the deciders'")
			}
			if want := map[bool]string{true: "", false: "request"}[caller.decides]; hiddenOrigin(caller.decides) != want {
				t.Errorf("the list and its counts leave out %q, want %q", hiddenOrigin(caller.decides), want)
			}
		})

		t.Run("R-CUR-015 "+caller.name+", the catalogue's stored versions", func(t *testing.T) {
			withheld := func(context.Context, []int64) (map[int64]rc.Withheld, error) {
				w := rc.NewWithheld([]string{"@acme/b"}, map[string][]string{"@acme/b": {version, "0.9.0"}},
					func(_, v string) bool { return v == "0.9.0" })
				return map[int64]rc.Withheld{7: w}, nil
			}
			cs := New(Options{UpstreamCatalogue: UpstreamCatalogueServices{Stored: fixedStored{"@acme/b": {version: 11, "0.9.0": 12}}, Withheld: withheld}})
			c := catalogueCall{ctx: ctx, acc: acc, manager: caller.decides, t: catalogue.Target{RepoID: 7}}
			got, err := cs.storedOf(c, []string{"@acme/b"})
			if err != nil {
				t.Fatal(err)
			}
			if _, held := got["@acme/b"][version]; held != caller.decides {
				t.Errorf("the examined %s reads stored %v, want %v", version, held, caller.decides)
			}
			if _, held := got["@acme/b"]["0.9.0"]; !held {
				t.Error("the delivered 0.9.0 reads not stored: only what the rules do not deliver is withheld")
			}
		})
	}
}

// fixedStored is the stored versions of a repository: name, version, id.
type fixedStored map[string]map[string]int64

func (f fixedStored) Versions(_ context.Context, _ int64, names []string) (map[string]map[string]int64, error) {
	out := map[string]map[string]int64{}
	for _, n := range names {
		out[n] = map[string]int64{}
		for v, id := range f[n] {
			out[n][v] = id
		}
	}
	return out, nil
}
