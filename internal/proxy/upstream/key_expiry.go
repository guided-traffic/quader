package upstream

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/repository"
)

// MetricKeysExpiry is the gauge of the end of a remote's upstream keys (Q-DEB-76180).
const MetricKeysExpiry = "quader_upstream_keys_expiry_timestamp_seconds"

// KeyExpiryInterval is how often the end of the remotes' upstream keys is read from the replica's snapshot.
const KeyExpiryInterval = time.Minute

// KeyExpiry exports, for every enabled remote whose release is checked with OpenPGP keys of its own settings, when the last valid one of
// them ends: an alert fires while there is time to put the archive's new key beside the old one. A remote with a key without an end, and
// one that accepts expired keys, has no series. The keys are read again only where a repository's configuration changed.
type KeyExpiry struct {
	repos RepositoryLister
	gauge *prometheus.GaugeVec
	log   *slog.Logger
	now   func() time.Time

	known  map[int64]keysEnd
	cancel context.CancelFunc
	done   chan struct{}
}

// keysEnd is what the last pass read of a repository's configuration.
type keysEnd struct {
	version      int64
	format, name string
	end          time.Time
	ends         bool
}

// NewKeyExpiry builds the export over the replica's snapshot of the repositories and registers the gauge on metrics; nil registers nothing.
func NewKeyExpiry(repos RepositoryLister, metrics prometheus.Registerer, log *slog.Logger) *KeyExpiry {
	x := &KeyExpiry{
		repos: repos, log: log, now: time.Now, known: map[int64]keysEnd{},
		gauge: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: MetricKeysExpiry,
			Help: "When the last valid upstream key of a remote repository ends, by format and repository. No series for a remote with a key without an end.",
		}, []string{"format", "repo"}),
	}
	if metrics != nil {
		metrics.MustRegister(x.gauge)
	}
	return x
}

// Name implements the composition root's component.
func (x *KeyExpiry) Name() string { return "upstream-key-expiry" }

// Start begins the passes in the background and returns at once.
func (x *KeyExpiry) Start(ctx context.Context) error {
	lctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	x.cancel, x.done = cancel, make(chan struct{})
	panics.Go(x.log, "the read of the upstream keys' ends", func() {
		t := time.NewTicker(KeyExpiryInterval)
		defer t.Stop()
		for {
			x.Pass(lctx)
			select {
			case <-lctx.Done():
				return
			case <-t.C:
			}
		}
	}, func(error) { close(x.done) })
	return nil
}

// Stop ends the passes.
func (x *KeyExpiry) Stop(context.Context) error {
	if x.cancel != nil {
		x.cancel()
		<-x.done
	}
	return nil
}

// Forget drops the series of a repository name that left the snapshot (R-OPS-007).
func (x *KeyExpiry) Forget(name string) { x.gauge.DeletePartialMatch(prometheus.Labels{"repo": name}) }

// Pass sets the gauge to exactly the remotes of the snapshot that have a series.
func (x *KeyExpiry) Pass(ctx context.Context) {
	repos, err := x.repos.List(ctx)
	if err != nil {
		if ctx.Err() == nil {
			x.log.Debug("upstream: the ends of the upstream keys were not read, for the repositories could not be listed; the next pass tries again", "error", err)
		}
		return
	}
	next := make(map[int64]keysEnd, len(x.known))
	for _, r := range repos {
		id, err := strconv.ParseInt(r.ID, 10, 64)
		if err != nil || r.Class != repository.Remote || r.Disabled || r.Lifecycle != repository.Active {
			continue
		}
		e, ok := x.known[id]
		if !ok || e.version != r.Version {
			e = keysEnd{version: r.Version, format: r.Format}
			e.end, e.ends = r.UpstreamKeysEnd(x.now())
		}
		e.name = r.Name.String()
		next[id] = e
	}
	for id, old := range x.known {
		if e, ok := next[id]; !ok || !e.ends || e.name != old.name {
			x.Forget(old.name)
		}
	}
	x.known = next
	for _, e := range next {
		if e.ends {
			x.gauge.WithLabelValues(e.format, e.name).Set(float64(e.end.Unix()))
		}
	}
}
