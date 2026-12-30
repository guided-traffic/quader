package v1

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/requests"
	"github.com/guided-traffic/quader/internal/remotecuration/retention"
	"github.com/guided-traffic/quader/internal/remotecuration/rules/store"
	"github.com/guided-traffic/quader/internal/repository"
)

// askSource is queueSource with npm-remote private and two readers of it: "other" holds the role auditor, which reads the metadata of
// every repository and no artifact, and "mia" is a Reader of the project.
type askSource struct{ queueSource }

func (s askSource) Snapshot(ctx context.Context) (*authz.Snapshot, error) {
	snap, err := s.queueSource.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	snap.Repositories[0].VisibilityArtifacts = "private"
	snap.Bindings = []q.AuthzBuildBindingsRow{{Role: string(authz.RoleAuditor), PrincipalID: queueUsers["other"]}}
	for _, name := range []string{"mia", "pia"} {
		snap.ProjectMembers = append(snap.ProjectMembers,
			q.AuthzBuildProjectMembersRow{ProjectID: "p1", PrincipalID: queueUsers[name], PrincipalKind: "user", PrincipalName: name, Role: "reader"})
	}
	return snap, nil
}

// askRemote is npm-remote in the mode onlyAllowed.
type askRemote struct{ repository.Reader }

func (askRemote) ByName(_ context.Context, name qname.Repo) (repository.Repository, error) {
	return repository.WithRules(repository.Repository{ID: "1", Name: name, Class: repository.Remote, Format: "npm"}, rc.OnlyAllowed, nil,
		repository.DeliveryCanon(nil, "npm"))
}

// askWrites counts the transactions of an ask, in which its entry and its examination's row are written.
type askWrites struct {
	Store
	n int
}

func (w *askWrites) InTx(_ context.Context, fn func(meta.Tx) error) error {
	w.n++
	return fn(&memMetaTx{})
}

// TestR_CUR_005_AnAskNeedsReadOfTheArtifactAskedFor: a reader of metadata alone (the role auditor) sees the repository and asks for
// nothing in it, and a token that reads one name asks for that name and for no other: refused as what does not exist, before anything is
// written or fetched. A reader asks for a version, and for a package without one. The entry itself is the database's, which this test has
// not: an ask that may is seen by its transaction. The handler over the real decision point; milliseconds, no data.
func TestR_CUR_005_AnAskNeedsReadOfTheArtifactAskedFor(t *testing.T) {
	e, err := authz.New(authz.Options{
		Source: askSource{}, Changes: noChanges{}, Formats: catalog.Default(),
		Config: config.Authz{HideExistence: true, Cache: config.AuthzCache{MaxStaleness: 10 * time.Second}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	m, writes := &memQueue{}, &askWrites{}
	o := queueServer(t, m).o
	o.Authz.Engine, o.Repositories.Authz, o.API.Store = e, e, writes
	o.DeliveryRules.Reader = askRemote{}
	o.DeliveryRequests.Retention = &retention.Service{}
	o.DeliveryRequests.Requests, err = requests.New(requests.Options{
		Runner: writes, Recorder: audit.Nop{}, Rules: &store.Store{}, Queue: o.RemoteDownloads.Queue, Retention: &retention.Service{},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := New(o)
	key := qname.Repo{Project: "it", Key: "npm-remote"}
	for _, c := range []struct {
		name, caller string
		narrowed     bool
		body         string
		asks         bool
	}{
		{"an auditor, a version", "other", false, `{"name":"left-pad","version":"1.0.0"}`, false},
		{"an auditor, a package", "other", false, `{"name":"left-pad"}`, false},
		{"a reader of left-pad, another package", "pia", true, `{"name":"express"}`, false},
		{"a reader of left-pad, a version of it", "pia", true, `{"name":"left-pad","version":"1.0.0"}`, true},
		{"a reader of the repository, a package", "mia", false, `{"name":"express"}`, true},
	} {
		t.Run("R-CUR-005 "+c.name, func(t *testing.T) {
			p := queueCaller(t, c.caller, c.narrowed)
			writes.n = 0
			a := askQueue(t, p, http.MethodPost, c.body, func(w http.ResponseWriter, r *http.Request) {
				ctx, acc, err := s.downloadAccess(r.Context(), key)
				if err != nil {
					t.Fatal(err)
				}
				if err := downloadReader(ctx, acc, key, false); err != nil {
					t.Fatalf("the caller does not see the repository: %v", err)
				}
				s.AskDeliveryRequest(w, r, "it", "npm-remote", gen.AskDeliveryRequestParams{})
			})
			if !c.asks && (a.status != http.StatusNotFound || a.doc["code"] != "not_found" || writes.n != 0) {
				t.Errorf("%d %v with %d transactions, want 404 not_found and none", a.status, a.doc, writes.n)
			}
			if c.asks && writes.n != 1 {
				t.Errorf("%d %v with %d transactions, want the ask to be written", a.status, a.doc, writes.n)
			}
			if len(m.rows) != 0 {
				t.Errorf("the queue holds %d rows, want none", len(m.rows))
			}
		})
	}
}
