package v1

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/remotecuration/catalogue"
	"github.com/guided-traffic/quader/internal/repository"
)

// policySource is askSource with a policy more: "other", the auditor, reads the files of left-pad.
type policySource struct{ askSource }

func (s policySource) Snapshot(ctx context.Context) (*authz.Snapshot, error) {
	snap, err := s.askSource.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	snap.Policies = []q.AuthzBuildPoliciesRow{{ID: "pads", Name: "pads", ResourceType: "repository"}}
	snap.Selectors = []q.AuthzBuildSelectorsRow{{PolicyID: "pads", Kind: "key", RepositoryID: 1}}
	snap.Patterns = []q.AuthzBuildPatternsRow{{PolicyID: "pads", Dimension: "package", Mode: "include", Pattern: "left-pad"}}
	snap.Entries = []q.AuthzBuildEntriesRow{{PolicyID: "pads", PrincipalID: queueUsers["other"], PrincipalKind: "user", PrincipalName: "other", Actions: []string{"read"}}}
	return snap, nil
}

// TestR_CUR_009_ThePackageSaysWhetherItsFilesMayBeDownloaded: mayDownload of a package's answer is the read an ask for the package is
// decided on, per caller and per name: no for who reads the metadata alone, yes for a reader, and for one narrowed to some names yes for
// those alone; of a package the rules hide too, which is asked for by its name. It is a question: with every read audited, it writes no
// event. The real decision point, a fake format and engine; milliseconds, no data.
func TestR_CUR_009_ThePackageSaysWhetherItsFilesMayBeDownloaded(t *testing.T) {
	eng, err := catalogue.New(catalogue.Options{
		Catalogues: func(string) (discover.Catalogue, bool) { return everyPackage{}, true }, Lender: &countingLender{},
		Settings: func() catalogue.Settings { return catalogue.Settings{Timeout: time.Second} },
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, caller, pkg string
		source            authz.Source
		want              bool
	}{
		{"an auditor", "other", "left-pad", askSource{}, false},
		{"a reader", "mia", "left-pad", askSource{}, true},
		{"an auditor who reads left-pad, left-pad", "other", "left-pad", policySource{}, true},
		{"an auditor who reads left-pad, another package", "other", "express", policySource{}, false},
	} {
		t.Run("R-CUR-009 "+tc.name, func(t *testing.T) {
			rec := &captureRecorder{}
			e, err := authz.New(authz.Options{
				Source: tc.source, Changes: noChanges{}, Formats: catalog.Default(), Recorder: rec,
				Config: config.Authz{
					HideExistence: true, Cache: config.AuthzCache{MaxStaleness: 10 * time.Second}, Audit: config.AuthzAudit{Reads: config.AuthzReadsAll},
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := e.Refresh(t.Context()); err != nil {
				t.Fatal(err)
			}
			s := queueServer(t, &memQueue{})
			s.o.Repositories.Authz = e
			s.o.UpstreamCatalogue = UpstreamCatalogueServices{Engine: eng, Decider: deliversOnly{}}
			key := queueRemotes[0].Key
			ctx, acc, err := s.downloadAccess(httpcaller.WithPrincipal(t.Context(), queueCaller(t, tc.caller, false)), key)
			if err != nil {
				t.Fatal(err)
			}
			for _, mode := range []string{"allExceptBlocked", "onlyAllowed"} {
				repo, err := repository.Build(1, 1, key, repository.Remote, "npm",
					[]byte(`{"remote":{"url":"https://registry.example/","delivery":{"mode":"`+mode+`"}}}`), nil)
				if err != nil {
					t.Fatal(err)
				}
				c, err := s.catalogueCallOf(ctx, acc, key, repo)
				if err != nil {
					t.Fatal(err)
				}
				rec.events = nil
				out, err := s.upstreamPackage(c, tc.pkg, discover.VersionsRequest{})
				if err != nil {
					t.Fatal(err)
				}
				if hidden := out["note"] == noteNotAllowed; hidden != (mode == "onlyAllowed") {
					t.Fatalf("in mode %s the answer's note is %v", mode, out["note"])
				}
				if out["mayDownload"] != tc.want {
					t.Errorf("in mode %s mayDownload is %v, want %v", mode, out["mayDownload"], tc.want)
				}
				if len(rec.events) != 0 {
					t.Errorf("in mode %s the answer wrote %d audit events, the first %+v", mode, len(rec.events), rec.events[0])
				}
			}
			if asks := readsSubject(ctx, acc, key)(tc.pkg, "") == nil; asks != tc.want {
				t.Errorf("an ask is decided %v, the answer says %v", asks, tc.want)
			}
		})
	}
}
