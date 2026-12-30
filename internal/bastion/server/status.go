package server

import (
	"context"
	"sort"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/bastion/budget"
	"github.com/guided-traffic/quader/internal/bastion/guard"
	"github.com/guided-traffic/quader/internal/bastion/handover"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	bmetrics "github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/bastion/settings"
	"github.com/guided-traffic/quader/internal/bastion/shared"
	"github.com/guided-traffic/quader/internal/bastion/throughput"
	"github.com/guided-traffic/quader/internal/bastion/usage"
)

// reporting is what a replica reports with every flush of its download buffer (R-LIM-045): the usage its budgets counted and its
// state. Each figure of the state is the replica's own, except where its comment says it is the Bastion's (R-BAS-096's table of
// the status, Q-BAS-474).
type reporting struct {
	replica string
	m       *bmetrics.Metrics
	usage   *usage.Buffer
	budgets *budget.Budgets
	pacer   *throughput.Pacer
	guard   *guard.Instance
	state   *shared.State
	// replicas is bastion.replicas, the divisor of each figure while the replica counts alone (R-BAS-137).
	replicas int
	// minReplicas is bastion.min_replicas, 0 where it is not known.
	minReplicas int
	// applied is the configuration in force (settings.Holder.Current); nil reports the built-in one.
	applied func() *settings.Applied
	// sharing says how the replica counts its limits; nil reads the state's word.
	sharing func() shared.Sharing
	// sharedCache is the bucket backend: the cache's figures are the whole Bastion's, which every replica reports alike (Q-BAS-480).
	sharedCache bool
	now         func() time.Time
	// operation is the engine's account of the disable (R-BAS-133); nil reports none.
	operation func() iface.Operation
	// handovers is the engine's account of the handovers per connection (R-BAS-075); nil reports none.
	handovers *handover.Outcomes
}

// status is the replica's state now (R-LIM-045, R-UI-240).
func (r *reporting) status() iface.ReplicaStatus {
	st := iface.ReplicaStatus{Replica: r.replica, At: r.now().UTC()}
	if r.operation != nil {
		st.Operation = r.operation()
	}
	st.Cache.Shared = r.sharedCache
	// How the replica counts its limits now, the word of quader_bastion_shared_state (R-BAS-137).
	sharing := r.state.Sharing
	if r.sharing != nil {
		sharing = r.sharing
	}
	st.SharedState = r.sharedState(sharing())
	// What the replica met reading each connection's handovers: the Bastions screen shows it per connection (R-BAS-075).
	st.Handovers = r.handovers.States()
	m := r.m
	// The cache: what the replica's view of its backend holds and may hold, and what of it is protected (the Bastion's own figure
	// with the bucket backend, which every replica reports alike, the replica's own with a volume); hits, misses and evictions are
	// this replica's since its start.
	for _, a := range []string{bmetrics.AreaArtifacts, bmetrics.AreaDocuments} {
		st.Cache.Bytes += int64(gaugeValue(m.CacheBytes.WithLabelValues(a)))
		st.Cache.CapacityBytes += int64(gaugeValue(m.CacheCapacity.WithLabelValues(a)))
		st.Cache.ProtectedBytes += int64(gaugeValue(m.CacheProtected.WithLabelValues(a)))
	}
	for _, c := range []string{bmetrics.ClassArtifact, bmetrics.ClassShared, bmetrics.ClassPrivate, bmetrics.ClassAbsent, bmetrics.ClassPass} {
		st.Cache.Hits += int64(counterValue(m.Requests.WithLabelValues(c, bmetrics.ResultHit)) + counterValue(m.Requests.WithLabelValues(c, bmetrics.ResultChecked)))
		st.Cache.Misses += int64(counterValue(m.Requests.WithLabelValues(c, bmetrics.ResultMiss)))
	}
	for _, e := range []string{bmetrics.EvictSize, bmetrics.EvictStale, bmetrics.EvictMissing} {
		st.Cache.Evictions += int64(counterValue(m.CacheEvictions.WithLabelValues(e)))
	}
	if r.pacer != nil {
		st.Throughput = r.pacer.Status()
	}
	if r.applied != nil {
		a := r.applied()
		if a.Source != settings.SourceBuiltin {
			st.Configuration.Revision = a.Configuration.Revision
		}
		st.Throughput.ShareBytesPerSecond = shareOf(a.Throughput.BytesPerSecond, st.SharedState)
	}
	var blocks []iface.StatusBlock
	if r.budgets != nil {
		st.Limited = r.budgets.Limited()
		blocks = append(blocks, r.budgets.Blocks()...)
	}
	if r.guard != nil {
		blocks = append(blocks, r.guard.Blocks()...)
	}
	sort.Slice(blocks, func(i, j int) bool { return blocks[i].Until.After(blocks[j].Until) })
	st.Blocks = blocks[:min(len(blocks), iface.MaxStatusBlocks)]
	st.Blocked = int64(len(blocks))
	if r.state != nil && r.state.Blocks != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		if n, err := r.state.Blocks.Size(ctx); err == nil {
			st.Blocked = max(st.Blocked, int64(n))
		}
		cancel()
	}
	return st
}

// sharedState is the word how the replica counts and, while it shares, what the replicas hold together; a number beside another word
// would be a count nobody shares.
func (r *reporting) sharedState(word shared.Sharing) iface.SharedState {
	s := iface.SharedState{State: word, Replicas: max(r.replicas, 1)}
	if r.minReplicas > 0 {
		s.MinReplicas = &r.minReplicas
	}
	if word == iface.SharingShared && r.state != nil && r.state.Counts != nil {
		s.Blocked, s.Limited = r.state.Counts.Now()
	}
	return s
}

// shareOf is what one replica reads at most of the deployment's bytes a second: all of them while the replicas count together, its
// part while it counts alone (R-BAS-137); nil for unlimited.
func shareOf(bytesPerSecond int64, s iface.SharedState) *int64 {
	if bytesPerSecond <= 0 {
		return nil
	}
	if s.State != iface.SharingShared {
		bytesPerSecond = settings.Share(bytesPerSecond, s.Replicas)
	}
	return &bytesPerSecond
}

func gaugeValue(g prometheus.Gauge) float64 {
	var d dto.Metric
	if g.Write(&d) != nil || d.Gauge == nil {
		return 0
	}
	return d.Gauge.GetValue()
}

func counterValue(c prometheus.Counter) float64 {
	var d dto.Metric
	if c.Write(&d) != nil || d.Counter == nil {
		return 0
	}
	return d.Counter.GetValue()
}
