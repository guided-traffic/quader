package server

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/guard"
	"github.com/guided-traffic/quader/internal/bastion/handover"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	bmetrics "github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/bastion/settings"
	"github.com/guided-traffic/quader/internal/bastion/shared"
	"github.com/guided-traffic/quader/internal/bastion/throughput"
	"github.com/guided-traffic/quader/internal/bastion/usage"
)

// TestR_LIM_045_TheStatusCarriesTheCacheTheThroughputAndTheBlocksByTheirCodes: the state a replica reports reads its cache's gauges
// and its requests, its throughput, and lists the blocks it set as canonical prefixes with a reason of the closed list; it passes
// the interface's bounds. No data beyond counters.
func TestR_LIM_045_TheStatusCarriesTheCacheTheThroughputAndTheBlocksByTheirCodes(t *testing.T) {
	m, err := bmetrics.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	st := shared.NewLocal(1, nil)
	g, err := guard.New(guard.Options{State: st, Metrics: m})
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	ctx := context.Background()
	for range 20 {
		g.FailedAuth(ctx, "203.0.113.9")
	}
	holder := settings.New(settings.Options{})
	m.CacheBytes.WithLabelValues(bmetrics.AreaArtifacts).Set(1000)
	m.CacheCapacity.WithLabelValues(bmetrics.AreaArtifacts).Set(5000)
	m.Requests.WithLabelValues(bmetrics.ClassArtifact, bmetrics.ResultHit).Add(3)
	m.Requests.WithLabelValues(bmetrics.ClassArtifact, bmetrics.ResultMiss).Add(1)
	r := &reporting{
		replica: "bastion-0", m: m, usage: usage.New(0), guard: g, state: st, now: time.Now,
		pacer: throughput.New(throughput.Options{Bytes: st.Bytes, Figures: holder.Current, Metrics: m}),
	}
	s := r.status()
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if s.Replica != "bastion-0" || s.Cache.Bytes != 1000 || s.Cache.CapacityBytes != 5000 || s.Cache.Hits != 3 || s.Cache.Misses != 1 {
		t.Fatalf("the status %+v", s)
	}
	if len(s.Blocks) != 1 || s.Blocks[0].Address != "203.0.113.9/32" || s.Blocks[0].Reason != bmetrics.BlockFailedAuth || s.Blocked != 1 {
		t.Fatalf("the blocks %+v (blocked %d)", s.Blocks, s.Blocked)
	}
}

// TestR_BAS_137_TheStatusCarriesTheSharedStatesWordAndTheReplicas: the status says each of the four words the shared state gives,
// with bastion.replicas, and passes the interface's bounds; a replica without Valkey reports per_replica from its local state. No data.
func TestR_BAS_137_TheStatusCarriesTheSharedStatesWordAndTheReplicas(t *testing.T) {
	m, err := bmetrics.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	local := &reporting{replica: "bastion-0", m: m, usage: usage.New(0), state: shared.NewLocal(2, nil), replicas: 2, now: time.Now}
	if got := local.status().SharedState; !reflect.DeepEqual(got, iface.SharedState{State: iface.SharingPerReplica, Replicas: 2}) {
		t.Errorf("without Valkey: %+v", got)
	}
	for _, word := range []shared.Sharing{shared.SharingShared, shared.SharingPerReplica, shared.SharingUnavailable, shared.SharingRefused} {
		r := &reporting{replica: "bastion-0", m: m, usage: usage.New(0), replicas: 3, sharing: func() shared.Sharing { return word }, now: time.Now}
		s := r.status()
		if !reflect.DeepEqual(s.SharedState, iface.SharedState{State: word, Replicas: 3}) {
			t.Errorf("%s: the status says %+v", word, s.SharedState)
		}
		if err := s.Validate(); err != nil {
			t.Errorf("%s: %v", word, err)
		}
	}
	if got := (&reporting{replica: "bastion-0", m: m, usage: usage.New(0), now: time.Now}).status().SharedState; got.Replicas != 1 || got.State != iface.SharingPerReplica {
		t.Errorf("no state and no replicas configured: %+v", got)
	}
}

// TestR_BAS_075_TheStatusCarriesTheHandoversOfEachConnection: a replica's status carries the engine's account of the handovers per
// connection as it stands, none before a handover and none without a link client. No data.
func TestR_BAS_075_TheStatusCarriesTheHandoversOfEachConnection(t *testing.T) {
	m, err := bmetrics.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	account := handover.NewOutcomes(time.Now)
	r := &reporting{replica: "bastion-0", m: m, usage: usage.New(0), state: shared.NewLocal(1, nil), replicas: 1, now: time.Now, handovers: account}
	if got := r.status().Handovers; got == nil || len(got) != 0 {
		t.Fatalf("before a handover: %+v", got)
	}
	account.Read("default")
	account.Failed("archive", iface.HandoverFallback, errors.New("the store could not be reached"))
	s := r.status()
	if len(s.Handovers) != 2 || s.Handovers[0].Connection != "archive" || s.Handovers[0].Failure == nil || s.Handovers[1].LastRead == nil {
		t.Fatalf("the status's handovers: %+v", s.Handovers)
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	r.handovers = nil
	if got := r.status().Handovers; len(got) != 0 {
		t.Fatalf("without a link client: %+v", got)
	}
}

// TestR_LIM_045_TheStatusSaysWhetherItsCacheIsTheBastions: a replica on the bucket backend reports its cache's figures as the whole
// Bastion's (shared), one on the volume backend as its own, so that a reader adds the second and takes the first once (Q-BAS-480).
// Gauges only.
func TestR_LIM_045_TheStatusSaysWhetherItsCacheIsTheBastions(t *testing.T) {
	m, err := bmetrics.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	m.CacheBytes.WithLabelValues(bmetrics.AreaDocuments).Set(700)
	for _, bucket := range []bool{false, true} {
		r := &reporting{replica: "bastion-1", m: m, usage: usage.New(0), sharedCache: bucket, now: time.Now}
		s := r.status()
		if s.Cache.Shared != bucket || s.Cache.Bytes != 700 {
			t.Errorf("bucket backend %v: the cache %+v", bucket, s.Cache)
		}
		if err := s.Validate(); err != nil {
			t.Fatal(err)
		}
	}
}

// counted is a shared state's counts that say what a test gives them.
type counted struct{ blocked, limited *int64 }

func (counted) Blocked(context.Context, string, time.Time) {}
func (counted) Limited(context.Context, string)            {}
func (counted) Refresh(context.Context)                    {}
func (c counted) Now() (blocked, limited *int64)           { return c.blocked, c.limited }

// TestR_BAS_137_TheStatusCarriesTheSharedCountsAndTheReplicasShare: while the replicas share their state the status carries their
// counts, "not counted" as null, and beside every other word none; the share of the throughput is the deployment's while they share it,
// its part of the replicas while one counts alone, that of its deployment of two, and null for unlimited; the minimum 0 is null; the
// revision is that of the configuration in force, 0 on the built-in one. No data.
func TestR_BAS_137_TheStatusCarriesTheSharedCountsAndTheReplicasShare(t *testing.T) {
	m, err := bmetrics.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	n := func(v int64) *int64 { return &v }
	applied := func(perSecond *int64, deployments int) *settings.Applied {
		c := settings.Builtin()
		c.Revision, c.Deployments, c.Limits.Throughput.BytesPerSecond = 7, deployments, perSecond
		a, err := settings.FromConfiguration(c, settings.SourceMain)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	builtin := settings.New(settings.Options{}).Current()
	for _, c := range []struct {
		name           string
		word           shared.Sharing
		counts         shared.Counts
		min            int
		a              *settings.Applied
		blocked, limit *int64
		share          *int64
		revision       int64
	}{
		{"shared", shared.SharingShared, counted{n(3), n(0)}, 2, applied(n(100), 1), n(3), n(0), n(100), 7},
		{"shared, one not counted", shared.SharingShared, counted{nil, n(1)}, 0, applied(n(100), 1), nil, n(1), n(100), 7},
		{"Valkey lost", shared.SharingUnavailable, counted{n(3), n(1)}, 2, applied(n(100), 1), nil, nil, n(50), 7},
		{"without Valkey", shared.SharingPerReplica, nil, 2, applied(n(1), 1), nil, nil, n(1), 7},
		{"two deployments", shared.SharingPerReplica, nil, 2, applied(n(100), 2), nil, nil, n(25), 7},
		{"unlimited", shared.SharingShared, counted{}, 2, applied(nil, 1), nil, nil, nil, 7},
		{"the built-in configuration", shared.SharingShared, nil, 2, builtin, nil, nil, shareOf(builtin.Throughput.BytesPerSecond, iface.SharedState{State: shared.SharingShared, Replicas: 2}), 0},
	} {
		st := shared.NewLocal(2, nil)
		st.Counts = c.counts
		r := &reporting{
			replica: "bastion-0", m: m, usage: usage.New(0), state: st, replicas: 2, minReplicas: c.min, now: time.Now,
			sharing: func() shared.Sharing { return c.word }, applied: func() *settings.Applied { return c.a },
		}
		s := r.status()
		if err := s.Validate(); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		want := iface.SharedState{State: c.word, Replicas: 2, Blocked: c.blocked, Limited: c.limit}
		if c.min > 0 {
			want.MinReplicas = &c.min
		}
		if !reflect.DeepEqual(s.SharedState, want) {
			t.Errorf("%s: the shared state %+v, want %+v", c.name, s.SharedState, want)
		}
		if !reflect.DeepEqual(s.Throughput.ShareBytesPerSecond, c.share) || s.Configuration.Revision != c.revision || s.Leaving {
			t.Errorf("%s: share %v, revision %d, leaving %v", c.name, s.Throughput.ShareBytesPerSecond, s.Configuration.Revision, s.Leaving)
		}
	}
}
