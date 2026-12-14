package clientcerts

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The replica's snapshot of the table (R-REPO-034): the TLS handshake of a remote repository asks it, so no handshake costs a query,
// and the change area client_certificates reloads it within the propagation bound of R-ARCH-018. A failed reload keeps the last
// snapshot; the first load must succeed for the replica to start (Start). Every load sets the expiry gauge.

// Reload is the snapshot's safety period: a lost change is read again after it.
const Reload = time.Minute

// ExpiryMetric is the gauge of every certificate's end of validity, in seconds since the epoch, by name: an alert fires before an
// upstream refuses the certificate.
const ExpiryMetric = "quader_client_certificate_expiry_timestamp_seconds"

// NewExpiryGauge registers the gauge on m; call it once per registry.
func NewExpiryGauge(m *observability.Metrics) *prometheus.GaugeVec {
	return m.NewGaugeVec(ExpiryMetric, "The end of the validity of a client certificate for upstreams (notAfter of its leaf), by name.", "name")
}

// SnapshotOptions configure [NewSnapshot].
type SnapshotOptions struct {
	DB     Database
	Ring   *secrets.KeyRing
	Caches *cache.Registry
	// Expiry is the gauge of ExpiryMetric; nil exports nothing.
	Expiry *prometheus.GaugeVec
	Log    *slog.Logger
}

// Snapshot holds the certificates as the handshakes use them; it implements outbound.CertificateSource.
type Snapshot struct {
	o     SnapshotOptions
	state atomic.Pointer[map[string]entry]
	kick  chan struct{}

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// entry is one certificate of the snapshot: the pair with its subject and hosts, or why this replica cannot present it.
type entry struct {
	cert outbound.NamedCertificate
	err  error
}

var _ outbound.CertificateSource = (*Snapshot)(nil)

// NewSnapshot builds the snapshot and registers its cache on o.Caches, which a change of the area reloads; a nil registry reloads it
// only at the safety period.
func NewSnapshot(o SnapshotOptions) *Snapshot {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	x := &Snapshot{o: o, kick: make(chan struct{}, 1)}
	empty := map[string]entry{}
	x.state.Store(&empty)
	if o.Caches != nil {
		cache.Register(o.Caches, "client_certificates", cache.Options[struct{}, struct{}]{
			MaxEntries: 1, SafetyTTL: Reload, Areas: []string{cluster.AreaClientCertificates},
			OnChange: func(*cache.Cache[struct{}, struct{}], string, int, json.RawMessage) { x.Reload() },
			OnFlush:  func(string) { x.Reload() },
		})
	}
	return x
}

// Certificate implements outbound.CertificateSource. A name the snapshot does not hold asks for a reload, so a certificate stored on
// another replica a moment ago is there for the next request, and fails this one with 502 upstream_secret_unavailable.
func (x *Snapshot) Certificate(name string) (outbound.NamedCertificate, error) {
	e, ok := (*x.state.Load())[name]
	switch {
	case !ok:
		x.Reload()
		return outbound.NamedCertificate{}, unavailable(name, fmt.Errorf("this replica holds no client certificate of the name"))
	case e.err != nil:
		return outbound.NamedCertificate{}, unavailable(name, e.err)
	}
	return e.cert, nil
}

// Reload asks the loop to read the table now.
func (x *Snapshot) Reload() {
	select {
	case x.kick <- struct{}{}:
	default:
	}
}

// Name implements the composition root's Component.
func (x *Snapshot) Name() string { return "client-certificates" }

// Start loads the table once and runs the loop. A first load that fails fails the start: a replica without the snapshot would fail
// the handshakes of every repository that names a certificate.
func (x *Snapshot) Start(ctx context.Context) error {
	if err := x.load(ctx); err != nil {
		return fmt.Errorf("client certificates: the first read of the table failed: %w", err)
	}
	lctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	x.cancel = cancel
	x.wg.Add(1)
	go func() {
		defer x.wg.Done()
		t := time.NewTicker(Reload)
		defer t.Stop()
		for {
			select {
			case <-lctx.Done():
				return
			case <-t.C:
			case <-x.kick:
			}
			x.Load(lctx)
		}
	}()
	return nil
}

// Stop ends the loop.
func (x *Snapshot) Stop(context.Context) error {
	if x.cancel != nil {
		x.cancel()
	}
	x.wg.Wait()
	return nil
}

// Load reads the table and replaces the snapshot; a failed read keeps the last one.
func (x *Snapshot) Load(ctx context.Context) {
	if err := x.load(ctx); err != nil && ctx.Err() == nil {
		x.o.Log.Warn("the client certificates were not read; the last snapshot stays", "error", err)
	}
}

// load is [Snapshot.Load] with its error.
func (x *Snapshot) load(ctx context.Context) error {
	lctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var rows []q.ListClientCertificatesRow
	err := x.o.DB.Read(lctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).ListClientCertificates(lctx, "")
		return err
	})
	if err != nil {
		return err
	}
	x.apply(rows)
	return nil
}

// apply replaces the snapshot with rows and sets the expiry gauge to exactly their names.
func (x *Snapshot) apply(rows []q.ListClientCertificatesRow) {
	st := make(map[string]entry, len(rows))
	for _, r := range rows {
		e := x.entryOf(r)
		if e.err != nil {
			// A certificate the replica cannot present fails the handshakes that name it; the others stay usable.
			x.o.Log.Warn("a client certificate cannot be used on this replica; the requests that present it fail until it can",
				"certificate", r.Name, "error", e.err)
		}
		st[r.Name] = e
	}
	x.state.Store(&st)
	if x.o.Expiry != nil {
		x.o.Expiry.Reset()
		for _, r := range rows {
			x.o.Expiry.WithLabelValues(r.Name).Set(float64(r.NotAfter.Time.Unix()))
		}
	}
}

// entryOf opens a row's key and pairs it with its chain.
func (x *Snapshot) entryOf(r q.ListClientCertificatesRow) entry {
	if x.o.Ring == nil {
		return entry{err: fmt.Errorf("no key ring to open the sealed key")}
	}
	key, err := x.o.Ring.Open(KeyColumn, secrets.Row(r.Name), r.PrivateKey)
	if err != nil {
		return entry{err: fmt.Errorf("the sealed key does not open: %w", err)}
	}
	pair, err := tls.X509KeyPair([]byte(r.CertificatePem), key)
	if err != nil {
		return entry{err: fmt.Errorf("the stored chain and key do not pair: %w", err)}
	}
	return entry{cert: outbound.NamedCertificate{Certificate: &pair, Subject: r.Subject, Hosts: r.Hosts}}
}

// unavailable is the 502 upstream_secret_unavailable of a certificate the replica cannot present: the request is not sent.
func unavailable(name string, cause error) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamSecretUnavailable,
		"The client certificate "+name+" cannot be used on this replica.", errs.WithCause(cause))
}
