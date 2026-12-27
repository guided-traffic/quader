package app

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/repository"
	sgate "github.com/guided-traffic/quader/internal/signatures/gate"
	"github.com/guided-traffic/quader/internal/virtual"
)

// judgingStore is the signature gate's store where only a judgement of an artifact begins: it notes that one did.
type judgingStore struct {
	sgate.Store
	judged bool
}

func (s *judgingStore) GateSnapshot(context.Context) (*sgate.Snapshot, error) {
	s.judged = true
	return &sgate.Snapshot{}, nil
}

func (s *judgingStore) GateRows(context.Context, string, []int64, [][32]byte) ([]sgate.Row, error) {
	return nil, nil
}

func (s *judgingStore) GateReleased(context.Context, int64, [][32]byte) (map[[32]byte]bool, error) {
	return nil, nil
}

// TestR_SIG_063_EveryRoleAsksTheFormatWhatTheGateJudges: every role that builds the signature gate binds the classification of the format
// host it has, whichever of its areas builds that host (Q-SIG-20770): a layer of an image, which is no artifact of its own, passes and is
// not judged. The worker builds its host at the first question, so without infrastructure its gate answers why it cannot. The steps run as
// the role enables them, over areas that hold nothing; milliseconds, no data.
func TestR_SIG_063_EveryRoleAsksTheFormatWhatTheGateJudges(t *testing.T) {
	repo := sgate.Repo{ID: 1, Class: "local", Format: "oci", Setting: sgate.Setting{OnlyVerified: true}}
	layer := sgate.Download{Addressed: repo, Holder: repo, Path: "app/blobs/sha256/" + strings.Repeat("0a", 32)}
	for role := range roleTable() {
		if !appFor(t, role).sub.Has(AreaSignatures) {
			continue // the role scanner serves no file
		}
		t.Run(role, func(t *testing.T) {
			a := appFor(t, role)
			a.cfg = loadCfg(t, "web", baseEnv(t, nil)).Config
			caches, err := cache.NewRegistry(nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			st := &judgingStore{}
			sg := signaturesArea{gate: sgate.New(sgate.Options{Store: st, Enabled: true})}
			in, repos := infra{db: &postgres.DB{}, caches: caches}, repositoryArea{reader: &repository.SnapshotReader{}}
			az, ve := authzArea{engine: &authz.Engine{}}, virtualEngineArea{engine: &virtual.Resolver{}}
			fa := filesArea{items: &items.Store{}, decider: az.engine, standing: &auth.JobStanding{}}
			var fh formatHostArea
			if a.sub.Has(AreaFormatHost) {
				fh, err = a.wireFormatHost(t.Context(), in, formatsArea{}, repos, exposureArea{ceiling: &authz.ExposureCeiling{}}, fa,
					proxyEngineArea{}, ve, vulnArea{}, malwareArea{}, sg, downloadLinksArea{})
				if err != nil {
					t.Fatal(err)
				}
			}
			if a.sub.Has(AreaManagementHost) {
				if _, err := a.wireManagementHost(t.Context(), in, repos, az, formatsArea{}, fa, sg, ve, fh); err != nil {
					t.Fatal(err)
				}
			}
			if a.sub.Has(AreaMirrorEngine) {
				area, err := a.wireMirrorEngine(t.Context(), infra{}, proxyArea{}, invalidationArea{}, filesArea{}, virtualArea{}, vulnArea{},
					malwareArea{}, sg, formatsArea{}, repositoryArea{}, proxyEngineArea{}, fh)
				if err != nil {
					t.Fatal(err)
				}
				a.parts.put(reflect.ValueOf(area))
			}

			v, err := sg.gate.Decide(t.Context(), layer)
			switch {
			case st.judged:
				t.Fatalf("the gate judged a layer as an artifact (%v): the role binds no classification", v.Reason)
			case role == "worker":
				if err == nil || !strings.Contains(err.Error(), "which this process has not wired") {
					t.Fatalf("%v, want the cause the worker's host cannot be built for", err)
				}
			case err != nil || v.Outcome != sgate.Pass:
				t.Fatalf("a layer: %+v %v, want a pass", v, err)
			}
		})
	}
}
