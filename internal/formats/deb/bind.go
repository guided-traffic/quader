package deb

import (
	"context"
	"strings"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/observability"
)

// replica is what the format keeps per replica: the metric families the remote class exports (R-DEB-033) and the gate's parses. The
// format is one value for the process; the composition root binds it to each Host it builds (Bind), and a request finds its replica by
// its Host. What a replica remembers stays with it: a process that builds several installations, as the integration tests do, holds
// one memory per installation, whose repository ids may be the same.
type replica struct {
	met *metrics
	// indexReads lets maxIndexReads reads of a listed index outside the cache hold their bodies in memory at a time (R-DEB-021); nil for
	// a Host nobody bound.
	indexReads chan struct{}
	// parses are the waits of package files' gates for the parse of their indexes, one per scope; parsed remembers the scopes whose
	// parse ran to its end, which the gate does not parse again within the not-found period (remote_reparse.go, Q-DEB-160, Q-DEB-163).
	parses flights
	parsed parsedScopes
}

// maxIndexReads bounds the reads of a listed index outside the cache that hold their bodies in memory at once in one replica: two
// indexes at the format's 128 MiB, a few MiB for the indexes real archives list in the window (R-DEB-021).
const maxIndexReads = 2

// metrics are the families the remote class exports. The label that R-OPS-007 calls repository is "repo", capped by the repository
// limit of the metrics section.
type metrics struct {
	repos       *observability.CappedLabels
	rollbacks   *prometheus.CounterVec
	sigFailures *prometheus.CounterVec
	unverified  *prometheus.CounterVec
}

// The names of the families of metrics.
const (
	metricRollbacks         = "quader_deb_release_rollbacks_total"
	metricSignatureFailures = "quader_deb_upstream_signature_failures_total"
	metricUnverifiedFills   = "quader_deb_unverified_fills_total"
)

func newMetrics(m *observability.Metrics) *metrics {
	met := &metrics{
		repos: m.Repos(),
		rollbacks: m.NewCounterVec(metricRollbacks,
			"Fetched release documents older than the newest release verified for the directory, which were not stored (R-DEB-019).", "repo"),
		sigFailures: m.NewCounterVec(metricSignatureFailures,
			"Release documents of a remote that failed the verification against deb.upstreamKeys, by reason (R-DEB-020).", "repo", "reason"),
		unverified: m.NewCounterVec(metricUnverifiedFills,
			"Package files stored without a digest to verify them against because no parsed index lists the path (R-DEB-022).", "repo"),
	}
	met.repos.DeleteOnForget(met.rollbacks, met.sigFailures, met.unverified)
	return met
}

func (m *metrics) rollback(repo string) {
	if m != nil {
		m.rollbacks.WithLabelValues(m.repos.Value(metricRollbacks, repo)).Inc()
	}
}

func (m *metrics) signatureFailed(repo, reason string) {
	if m != nil {
		m.sigFailures.WithLabelValues(m.repos.Value(metricSignatureFailures, repo), reason).Inc()
	}
}

func (m *metrics) unverifiedFill(repo string) {
	if m != nil {
		m.unverified.WithLabelValues(m.repos.Value(metricUnverifiedFills, repo)).Inc()
	}
}

// Bind binds the format to the Host a replica built and to the metrics registry of the replica. It registers the metric families on m
// and must be called once per Host, before the replica serves. The data port of the Host is remembered for the parts of a fill that
// have no Host (the revalidation of a release, which asks whether the stored one is verified), and it is given the replica's counter of
// failed verifications, which the jobs of the remote class count in (R-DEB-020).
func (f *Format) Bind(h formats.Host, _ *config.Config, m *observability.Metrics) {
	r := &replica{indexReads: make(chan struct{}, maxIndexReads)}
	if m != nil {
		r.met = newMetrics(m)
	}
	f.replicas.Store(h, r)
	if d := h.FormatData(ID); d != nil {
		f.ports.Store(d, r)
		f.port.Store(&portBox{d})
		if st, ok := d.(RemoteStore); ok && r.met != nil {
			st.BindSignatureCounter(r.met.signatureFailed)
		}
	}
}

type portBox struct{ v any }

// replicaOf finds the replica of a request's Host. A Host nobody bound (a unit test's) gets one without metrics on its first request,
// which keeps the gate's parses from one request to the next.
func (f *Format) replicaOf(h formats.Host) *replica {
	r, ok := f.replicas.Load(h)
	if !ok {
		r, _ = f.replicas.LoadOrStore(h, &replica{})
	}
	return r.(*replica) //nolint:forcetypeassert // only Bind and this store, and they store a *replica
}

// replicaOfPort finds the replica a data port was bound for.
func (f *Format) replicaOfPort(port any) *replica {
	if port != nil {
		if r, ok := f.ports.Load(port); ok {
			return r.(*replica) //nolint:forcetypeassert // only Bind stores, and it stores a *replica
		}
	}
	return &replica{}
}

// remoteStoreOfBound is the remote part of the data port bound to this process, nil before Bind.
func (f *Format) remoteStoreOfBound() RemoteStore {
	if b := f.port.Load(); b != nil {
		if st, ok := b.v.(Store); ok {
			return st
		}
	}
	return nil
}

// mirrorStoreOfBound is the mirror part of the data port bound to this process, nil before Bind.
func (f *Format) mirrorStoreOfBound() MirrorStore {
	if b := f.port.Load(); b != nil {
		if st, ok := b.v.(Store); ok {
			return st
		}
	}
	return nil
}

// unverified says that the release document at p is stored and no key of the remote's set verifies it now (R-DEB-020, Q-DEB-42).
func (f *Format) unverified(ctx context.Context, rc formats.RemoteContext, p formats.Path) bool {
	rp := analyzeRemote(p.Path)
	if rp.kind != rkRelease || rp.doc == FileReleaseGPG || SettingsOf(rc.Settings).UpstreamKeys == "" {
		return false
	}
	st := f.remoteStoreOfBound()
	if st == nil || rc.Repo == nil {
		return false
	}
	rel, found, err := st.Release(ctx, rc.Repo.NumericID(), rp.dir)
	return err == nil && found && rel.VerifiedBy == "" && strings.EqualFold(rel.Document, rp.doc)
}
