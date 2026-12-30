package proxy

import (
	"strconv"

	"github.com/prometheus/client_golang/prometheus"
)

// The metrics of the remote engine (R-OPS-009, R-REPO-047). Every one is per
// replica; the repository key is the label where the table of the specification
// has `repo`.
type metrics struct {
	lookups      *prometheus.CounterVec
	upstreamReqs *prometheus.CounterVec
	upstreamDur  *prometheus.HistogramVec
	upstreamUp   *prometheus.GaugeVec
	collapsed    *prometheus.CounterVec
	sourceNet    *prometheus.CounterVec
	bypass       *prometheus.CounterVec
	queueWait    *prometheus.HistogramVec
	slotRefusals *prometheus.CounterVec
	// The turns of the paced remotes (pace.go).
	paced        *prometheus.CounterVec
	paceWait     *prometheus.HistogramVec
	integrity    *prometheus.CounterVec
	egressDenied *prometheus.CounterVec
	fillRefused  *prometheus.CounterVec
	tokens       *prometheus.CounterVec
	stagedBytes  prometheus.Gauge
	stagedRefuse *prometheus.CounterVec
	// The continuation of cut fills (resume.go).
	stagedContinued    prometheus.Counter
	stagedRestarted    *prometheus.CounterVec
	stagedResumedBytes prometheus.Counter
	stagedWindow       *prometheus.CounterVec
	// The take-overs of background fetches by clients (takeover.go).
	takeovers    *prometheus.CounterVec
	takeoverLost prometheus.Counter
}

func newMetrics(reg prometheus.Registerer) *metrics {
	m := &metrics{
		lookups: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_remote_cache_lookups_total",
			Help: "Pull-through cache outcomes of remote repositories.",
		}, []string{"repo", "kind", "result"}),
		upstreamReqs: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_remote_upstream_requests_total",
			Help: "Requests sent to an upstream, by status code or error.",
		}, []string{"repo", "code"}),
		upstreamDur: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "quader_remote_upstream_request_duration_seconds",
			Help:    "Upstream response time including the body.",
			Buckets: []float64{.01, .05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60, 120, 300},
		}, []string{"repo"}),
		upstreamUp: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "quader_remote_upstream_up",
			Help: "1 while the upstream counts as reachable, 0 while the circuit is open.",
		}, []string{"repo"}),
		collapsed: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_remote_collapsed_requests_total",
			Help: "Cache misses that waited for an in-flight fetch instead of fetching, on this replica or another.",
		}, []string{"repo"}),
		sourceNet: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_remote_source_network_unavailable_total",
			Help: "Fetches answered 502 source_network_unavailable: this replica has no address in the remote's sourceNetwork.",
		}, []string{"repo"}),
		bypass: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_flight_lock_bypass_total",
			Help: "Fetches that went ahead without the cross-replica lock; holder_long: beside another replica's, which said that it goes on, for a client that asks for the whole file.",
		}, []string{"reason"}),
		queueWait: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "quader_remote_fetch_queue_wait_seconds",
			Help:    "Time a fetch waited for a free fetch slot.",
			Buckets: []float64{.001, .01, .05, .1, .5, 1, 2.5, 5, 10},
		}, []string{"repo"}),
		slotRefusals: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_remote_fetch_slot_refusals_total",
			Help: "Fetches answered 503 fetch_queue_timeout, by what was short: the replica's slots (replica), the repository's share of them or its queries' (repository), or the caller's part alone (caller) (R-REPO-040).",
		}, []string{"repo", "bound"}),
		paced: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_remote_paced_requests_total",
			Help: "Upstream requests of a remote with limits.maxUpstreamRequestsPerMinute, by outcome: sent at once (admitted) or after a wait (waited); not sent, the client got the stored document (stale), 503 upstream_paced (refused), or the background request repeats later (deferred) (R-REPO-3270).",
		}, []string{"repo", "outcome"}),
		paceWait: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "quader_remote_pace_wait_seconds",
			Help:    "Time an upstream request waited for its turn under limits.maxUpstreamRequestsPerMinute.",
			Buckets: []float64{.1, .5, 1, 2.5, 5, 10, 30, 60},
		}, []string{"repo"}),
		integrity: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_remote_integrity_failures_total",
			Help: "Upstream artifacts refused or kept apart because of a digest.",
		}, []string{"repo", "reason"}),
		egressDenied: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_remote_egress_denied_total",
			Help: "Upstream requests refused by the egress address policy.",
		}, []string{"repo"}),
		fillRefused: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_endpoint_cache_fill_refused_total",
			Help: "Upstream contacts the endpoint's cache-fill policy prevented.",
		}, []string{"endpoint"}),
		tokens: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_oci_upstream_token_requests_total",
			Help: "Requests to the token service of a remote repository's upstream in the token handshake, by outcome: ok, denied, failed (R-OCI-034).",
		}, []string{"repo", "outcome"}),
		stagedBytes: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "quader_remote_staged_fill_bytes",
			Help: "Bytes the remote fills this replica stages in the object store have reserved of proxy.staged_fills.max_bytes (R-STOR-118).",
		}),
		stagedRefuse: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_remote_staged_fill_refusals_total",
			Help: "Remote fills refused because the replica's staged fills (replica), the caller's share of them (caller) or a fill larger than the share (too_large) left no room (R-STOR-118).",
		}, []string{"reason"}),
		stagedContinued: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "quader_remote_staged_fills_continued_total",
			Help: "Remote fills that went on behind the bytes a cut fill of the same file had staged (R-STOR-118).",
		}),
		stagedRestarted: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_remote_staged_fills_restarted_total",
			Help: "Remote fills that dropped the stage of a cut fill and fetched the file from its first byte, by reason: the upstream ignored the range (range_ignored) or refused it (range_refused), the file changed (changed), the address or the account changed (source_changed), the stage was older than proxy.staged_fills.stage_max_age (too_old) (R-STOR-118).",
		}, []string{"reason"}),
		stagedResumedBytes: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "quader_remote_staged_fill_resumed_bytes_total",
			Help: "Bytes continued remote fills found staged and did not fetch again (R-STOR-118).",
		}),
		stagedWindow: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_remote_staged_window_readers_total",
			Help: "Requests for a file that arrived staged in the object store, without that of the first client the window waits for, by outcome: served by the window its fetch keeps in the spool for as long as the fetch ran (read), or let go by the window before the file was stored, after their first byte (continued) or before it (stored); none counts the fills the spool had no room for a window for (R-STOR-118).",
		}, []string{"outcome"}),
		takeovers: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_remote_takeovers_total",
			Help: "Background fetches whose file a client asked for while it arrived, on the replica that ran them: cut at once (cut), almost done and waited for (finished), waited for in vain and cut (overdue), or waited for and ended without the file for another reason (failed) (R-REPO-078).",
		}, []string{"outcome"}),
		takeoverLost: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "quader_remote_takeover_discarded_bytes_total",
			Help: "Bytes background fetches had received and lost when a client took their file over (R-REPO-078).",
		}),
	}
	if reg != nil {
		reg.MustRegister(m.takeovers, m.takeoverLost, m.stagedContinued, m.stagedRestarted, m.stagedResumedBytes, m.stagedWindow, m.lookups, m.upstreamReqs, m.upstreamDur, m.upstreamUp, m.collapsed, m.sourceNet,
			m.bypass, m.queueWait, m.slotRefusals, m.paced, m.paceWait, m.integrity, m.egressDenied, m.fillRefused, m.tokens, m.stagedBytes, m.stagedRefuse)
	}
	for _, r := range []string{bypassValkey, bypassWaitTimeout, bypassDraining, bypassHolderLong} {
		m.bypass.WithLabelValues(r) // visible from the first scrape
	}
	for _, r := range []string{stagedFullReplica, stagedFullCaller, stagedTooLarge} {
		m.stagedRefuse.WithLabelValues(r)
	}
	for _, o := range []string{takeoverCut, takeoverFinished, takeoverOverdue, takeoverFailed} {
		m.takeovers.WithLabelValues(o)
	}
	for _, o := range []string{windowRead, windowContinued, windowStored, windowNone} {
		m.stagedWindow.WithLabelValues(o)
	}
	for _, r := range RestartReasons() {
		m.stagedRestarted.WithLabelValues(r)
	}
	return m
}

// forget deletes every series of the repository name from the families with a repo label.
func (m *metrics) forget(name string) {
	l := prometheus.Labels{"repo": name}
	m.lookups.DeletePartialMatch(l)
	m.upstreamReqs.DeletePartialMatch(l)
	m.upstreamDur.DeletePartialMatch(l)
	m.upstreamUp.DeletePartialMatch(l)
	m.collapsed.DeletePartialMatch(l)
	m.sourceNet.DeletePartialMatch(l)
	m.queueWait.DeletePartialMatch(l)
	m.slotRefusals.DeletePartialMatch(l)
	m.paced.DeletePartialMatch(l)
	m.paceWait.DeletePartialMatch(l)
	m.integrity.DeletePartialMatch(l)
	m.egressDenied.DeletePartialMatch(l)
	m.tokens.DeletePartialMatch(l)
}

// The outcomes of quader_remote_staged_window_readers_total (arriving.go).
const (
	windowRead      = "read"
	windowContinued = "continued"
	windowStored    = "stored"
	windowNone      = "none"
)

// windowReader counts an answer from a window that came to its end, or that the window let go before its first byte: by whether the window
// let the reader go before the file was stored. One without a byte when the window ended with the stored file is an ordinary stored answer.
func (m *metrics) windowReader(r *arrivingReader) {
	switch {
	case r.failed && r.lagged:
		m.stagedWindow.WithLabelValues(windowStored).Inc()
	case r.broke != nil || r.off == 0 || r.off < r.end:
	case r.lagged:
		m.stagedWindow.WithLabelValues(windowContinued).Inc()
	default:
		m.stagedWindow.WithLabelValues(windowRead).Inc()
	}
}

// The outcomes of quader_oci_upstream_token_requests_total (R-OCI-034).
const (
	tokenOK     = "ok"
	tokenDenied = "denied"
	tokenFailed = "failed"
)

// tokenRequest counts one request to an upstream's token service in the handshake; a token the replica holds costs none.
func (m *metrics) tokenRequest(repo, outcome string) {
	m.tokens.WithLabelValues(repo, outcome).Inc()
}

// The lookup results of quader_remote_cache_lookups_total.
const (
	resultHit      = "hit"
	resultMiss     = "miss"
	resultStale    = "stale"
	resultNegative = "negative_hit"
	resultRefused  = "refused_hit" // a refusal the replica remembers (refused.go)
)

func (m *metrics) lookup(repo string, k Kind, result string) {
	kind := "metadata"
	if k == Artifact {
		kind = "artifact"
	}
	m.lookups.WithLabelValues(repo, kind, result).Inc()
}

// request counts an upstream request: status is the HTTP status, 0 for a transport
// error.
func (m *metrics) request(repo string, status int) {
	code := "error"
	if status > 0 {
		code = strconv.Itoa(status)
	}
	m.upstreamReqs.WithLabelValues(repo, code).Inc()
}
