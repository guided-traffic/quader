package bastionmain

import (
	"errors"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/bastion/forwardable"
)

// The metric names of the main installation's side (R-BAS-008, INV-16). The bastion label is the registration's
// name, bounded by bastions.max_registrations. The Bastion's own metrics are internal/bastion/metrics.
const (
	MetricInterfaceRequests = "quader_bastion_interface_requests_total"
	MetricForwardedRequests = "quader_bastion_forwarded_requests_total"
	MetricForwardedBytes    = "quader_bastion_forwarded_bytes_total"
	MetricRefusedRequests   = "quader_bastion_refused_requests_total"
)

// The class label of quader_bastion_forwarded_bytes_total: on whose behalf the Bastion forwarded the request, the classes of the
// Bastion's budget (R-BAS-025, R-BAS-090). It is the caller's, not the marking's class of quader_bastion_forwarded_requests_total.
const (
	CallerAnonymous     = "anonymous"
	CallerAuthenticated = "authenticated"
)

// The egress label of quader_bastion_forwarded_requests_total: whether the Bastion connected from a network its registration lists
// (Recognition.FromEgress). An unlisted forward pools its callers under the Bastion's address (R-BAS-017), which the alert
// QuaderBastionCallersPooled reports.
const (
	EgressListed   = "listed"
	EgressUnlisted = "unlisted"
)

// The outcome label of quader_bastion_interface_requests_total.
const (
	OutcomeOK        = "ok"
	OutcomeInvalid   = "invalid_token"
	OutcomeMismatch  = "interface_mismatch"
	OutcomeRefused   = "refused"
	OutcomeError     = "error"
	OutcomeNotServed = "not_implemented"
)

// RefusalReason is the reason label of quader_bastion_refused_requests_total: what the main installation refused a request of a
// recognized Bastion for.
type RefusalReason string

// The reasons. The first three are the classification's own (internal/bastion/forwardable) for a forward; an interface call counts under
// the first two for a path that is no route of the interface and for another method of one.
const (
	RefusedPath       = RefusalReason(forwardable.ReasonPath)
	RefusedMethod     = RefusalReason(forwardable.ReasonMethod)
	RefusedCredential = RefusalReason(forwardable.ReasonCredential)
	// RefusedDisabled is a request of a disabled registration (R-BAS-133), RefusedVersion one of another interface version (R-BAS-009).
	RefusedDisabled RefusalReason = "disabled"
	RefusedVersion  RefusalReason = "version"
	// RefusedNotServed is a forward of a route family that the endpoint or this replica's role does not serve, and that a Bastion sends as
	// far as its path, its method and its credentials say.
	RefusedNotServed RefusalReason = "not_served"
	// RefusedSwitchedOff is a read of the public catalogue while the web interface is off, or a batch that names documentation while the
	// documentation is off (R-BAS-102).
	RefusedSwitchedOff RefusalReason = "switched_off"
)

// Metrics are the counters of the main installation's side of the Bastion. Work package 2 increments
// Interface for every operation of the interface; the marking stage increments Forwarded for every recognized forwarded request
// with the class of the marking (iface.Class) and whether it came from a listed network (EgressListed, EgressUnlisted), and adds
// the body bytes of every recognized forward to ForwardedBytes (R-BAS-090).
type Metrics struct {
	// Interface counts the interface requests by registration, operation (iface.Operation*) and outcome.
	Interface *prometheus.CounterVec
	// Forwarded counts the forwarded requests by registration, class and egress.
	Forwarded *prometheus.CounterVec
	// ForwardedBytes counts the body bytes written to forwarded requests by registration and the caller's class
	// (CallerAnonymous, CallerAuthenticated).
	ForwardedBytes *prometheus.CounterVec
	// Refused counts the requests of a recognized Bastion that were refused before a handler did its work, by registration and
	// RefusalReason. What a stage behind the recognition answers a forward is no refusal of it.
	Refused *prometheus.CounterVec
}

// CountRefusal counts one refused request of the registration named bastion; nil metrics count nothing.
func (m *Metrics) CountRefusal(bastion string, reason RefusalReason) {
	if m != nil {
		m.Refused.WithLabelValues(bastion, string(reason)).Inc()
	}
}

// NewMetrics creates the metrics and registers them on reg; a nil reg creates them unregistered.
func NewMetrics(reg prometheus.Registerer) (*Metrics, error) {
	m := &Metrics{
		Interface: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: MetricInterfaceRequests,
			Help: "Requests of the Bastion interface by registration, operation (handshake, check, feed, downloads, catalogue) and outcome (R-BAS-008).",
		}, []string{"bastion", "operation", "outcome"}),
		Forwarded: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: MetricForwardedRequests,
			Help: "Forwarded requests of Bastions by registration, class of the marking and whether the Bastion connected from a network its registration lists (egress listed, unlisted) (R-BAS-008, R-BAS-013, R-BAS-017).",
		}, []string{"bastion", "class", "egress"}),
		ForwardedBytes: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: MetricForwardedBytes,
			Help: "Body bytes the main installation wrote to forwarded requests of Bastions, by registration and the caller's class (anonymous, authenticated) (R-BAS-090).",
		}, []string{"bastion", "class"}),
		Refused: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: MetricRefusedRequests,
			Help: "Requests of a recognized Bastion that the main installation refused before a handler, by registration and reason (path, method, credential, disabled, version, not_served, switched_off) (R-BAS-008).",
		}, []string{"bastion", "reason"}),
	}
	if reg == nil {
		return m, nil
	}
	for _, c := range []prometheus.Collector{m.Interface, m.Forwarded, m.ForwardedBytes, m.Refused} {
		if err := reg.Register(c); err != nil {
			var are prometheus.AlreadyRegisteredError
			if errors.As(err, &are) {
				return nil, errors.New("bastionmain: metrics are already registered on this registerer")
			}
			return nil, err
		}
	}
	return m, nil
}
