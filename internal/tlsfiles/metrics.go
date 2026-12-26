package tlsfiles

import (
	"errors"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Metric families of the TLS material. Their labels are bounded by the
// configuration: kind is one of the Kind constants, listener is client, ops or
// empty, name is the configured file path of the piece.
const (
	// FamilyExpiry is the notAfter of the served certificate of a pair, or the
	// earliest notAfter of the certificates of a bundle, as a Unix timestamp.
	FamilyExpiry = "quader_tls_certificate_expiry_timestamp_seconds"
	// FamilyReloads counts content changes that were loaded and swapped in after
	// the first load.
	FamilyReloads = "quader_tls_reloads_total"
	// FamilyReloadErrors counts content that did not load; the previous content of
	// the piece stays in service. One distinct content counts once.
	FamilyReloadErrors = "quader_tls_reload_errors_total"
	// FamilyTemporary is 1 while a listener answers handshakes with its temporary
	// self-generated certificate because its configured pair has not loaded, and 0
	// once the configured pair serves. Only a listener that may use one has the
	// series (the ops listener, R-ARCH-035).
	FamilyTemporary = "quader_tls_temporary_certificate"
	// FamilyNextUpdate is the earliest next update stated by the revocation lists in use of a file, as a Unix timestamp; a file whose
	// lists state none has no series. A list past it stays in use (R-ARCH-035).
	FamilyNextUpdate = "quader_tls_revocation_list_next_update_timestamp_seconds"
	// FamilyClientRefused counts the client certificates a listener refused in the handshake, by reason (one of the Refused constants).
	// Every listener that asks for a client certificate has each reason's series.
	FamilyClientRefused = "quader_tls_client_certificates_refused_total"
)

// Reasons of FamilyClientRefused.
const (
	// RefusedNone is a client without a certificate on a listener that requires one.
	RefusedNone = "none"
	// RefusedExpired is a certificate that has expired or is not valid yet.
	RefusedExpired = "expired"
	// RefusedUnknownCA is a certificate no CA of the bundle issued.
	RefusedUnknownCA = "unknown_ca"
	// RefusedUsage is a certificate whose key usages do not allow client authentication.
	RefusedUsage = "usage"
	// RefusedInvalid is every other failed verification.
	RefusedInvalid = "invalid"
	// RefusedName is a certificate without a DNS name the listener admits.
	RefusedName = "name"
	// RefusedRevoked is a certificate that a revocation list of its issuer lists, or whose chain holds one.
	RefusedRevoked = "revoked"
	// RefusedRevocationList is any certificate while the listener's revocation lists have never loaded.
	RefusedRevocationList = "revocation_list"
)

// refusedReasons are the values of the reason label.
func refusedReasons() []string {
	return []string{
		RefusedNone, RefusedExpired, RefusedUnknownCA, RefusedUsage, RefusedInvalid, RefusedName, RefusedRevoked, RefusedRevocationList,
	}
}

// Kinds of material: the value of the kind label. A listener's material also
// carries the listener label.
const (
	KindListener    = "listener"
	KindDatabase    = "database"
	KindValkey      = "valkey"
	KindObjectStore = "objectstore"
	KindOutbound    = "outbound"
	// KindTracing is the CA file the trace exporter verifies its collector against (tracing.ca_file).
	KindTracing = "tracing"
	// KindClient is the pair a process presents and the CA it verifies against on a link between quader's pods (R-ARCH-038);
	// the listener label names the link's far end: vuln-scanner-trivy, malware-scanner-clamav or scan.
	KindClient = "client"
)

// Metrics are the families, registered once per process and shared by
// every Reloader. A nil *Metrics records nothing.
type Metrics struct {
	expiry  *prometheus.GaugeVec
	reloads *prometheus.CounterVec
	errors  *prometheus.CounterVec
	temp    *prometheus.GaugeVec
	next    *prometheus.GaugeVec
	refused *prometheus.CounterVec
}

func labelNames() []string { return []string{"kind", "listener", "name"} }

// NewMetrics registers the families on reg. A registry that already holds them
// (a second call in the same process) gives back the registered collectors.
func NewMetrics(reg prometheus.Registerer) (*Metrics, error) {
	m := &Metrics{
		expiry: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: FamilyExpiry,
			Help: "Expiry (notAfter) of the served TLS certificate of a pair, or the earliest of a CA bundle, as a Unix timestamp.",
		}, labelNames()),
		reloads: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: FamilyReloads,
			Help: "Changed TLS material that was loaded and is served from the next handshake or connection on.",
		}, labelNames()),
		errors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: FamilyReloadErrors,
			Help: "TLS material that did not load; the previous material stays in service. Counted once per distinct content.",
		}, labelNames()),
	}
	m.temp = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: FamilyTemporary,
		Help: "1 while the listener serves its temporary self-generated certificate because its configured pair has not loaded.",
	}, []string{"listener"})
	m.next = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: FamilyNextUpdate,
		Help: "Earliest next update stated by the revocation lists in use of a file, as a Unix timestamp; past it the lists stay in use.",
	}, labelNames())
	m.refused = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: FamilyClientRefused,
		Help: "Client certificates a listener refused in the TLS handshake, by reason; none is a client that presented none.",
	}, []string{"listener", "reason"})
	var err error
	if m.expiry, err = register(reg, m.expiry); err != nil {
		return nil, err
	}
	if m.reloads, err = register(reg, m.reloads); err != nil {
		return nil, err
	}
	if m.errors, err = register(reg, m.errors); err != nil {
		return nil, err
	}
	if m.temp, err = register(reg, m.temp); err != nil {
		return nil, err
	}
	if m.next, err = register(reg, m.next); err != nil {
		return nil, err
	}
	if m.refused, err = register(reg, m.refused); err != nil {
		return nil, err
	}
	return m, nil
}

// InitClientRefused exports every reason of the listener at 0.
func (m *Metrics) InitClientRefused(listener string) {
	if m == nil {
		return
	}
	for _, reason := range refusedReasons() {
		m.refused.WithLabelValues(listener, reason)
	}
}

// ClientRefused counts one refused client certificate of the listener.
func (m *Metrics) ClientRefused(listener, reason string) {
	if m != nil {
		m.refused.WithLabelValues(listener, reason).Inc()
	}
}

// SetTemporary records whether the listener serves its temporary certificate.
func (m *Metrics) SetTemporary(listener string, on bool) {
	if m == nil {
		return
	}
	v := 0.0
	if on {
		v = 1
	}
	m.temp.WithLabelValues(listener).Set(v)
}

func register[C prometheus.Collector](reg prometheus.Registerer, c C) (C, error) {
	err := reg.Register(c)
	var already prometheus.AlreadyRegisteredError
	switch {
	case err == nil:
		return c, nil
	case errors.As(err, &already):
		if existing, ok := already.ExistingCollector.(C); ok {
			return existing, nil
		}
	}
	return c, err
}

// series are the label values of one piece.
type series struct{ kind, listener, name string }

func (m *Metrics) init(s series) {
	if m == nil {
		return
	}
	m.reloads.WithLabelValues(s.kind, s.listener, s.name)
	m.errors.WithLabelValues(s.kind, s.listener, s.name)
}

func (m *Metrics) reloaded(s series) {
	if m != nil {
		m.reloads.WithLabelValues(s.kind, s.listener, s.name).Inc()
	}
}

func (m *Metrics) failed(s series) {
	if m != nil {
		m.errors.WithLabelValues(s.kind, s.listener, s.name).Inc()
	}
}

func (m *Metrics) setNextUpdate(s series, t time.Time) {
	switch {
	case m == nil:
	case t.IsZero():
		m.next.DeleteLabelValues(s.kind, s.listener, s.name)
	default:
		m.next.WithLabelValues(s.kind, s.listener, s.name).Set(float64(t.Unix()))
	}
}

func (m *Metrics) setExpiry(s series, unix float64) {
	if m != nil {
		m.expiry.WithLabelValues(s.kind, s.listener, s.name).Set(unix)
	}
}
