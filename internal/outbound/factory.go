package outbound

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strings"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/buildinfo"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/hopmark"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/tlsfiles"
)

// Purposes of outbound clients. They are the kind label of the outbound metrics
// and the purpose field of the upstream log (R-OPS-011).
const (
	PurposeRemote        = "remote"
	PurposeWebhook       = "webhook"
	PurposeOIDCDiscovery = "oidc_discovery"
	PurposeJWKS          = "jwks"
	PurposeObjectStore   = "objectstore"
	// PurposeSignatureTrustRoot is the task signature-trust-root's read of the Sigstore TUF repository (signatures.md R-SIG-017).
	PurposeSignatureTrustRoot = "signature_trust_root"
	// PurposeCIProvider is a call to a provider connection of ci.providers: the token exchange and revocation of a connected
	// account and its user endpoint (identity-and-authentication.md R-AUTH-047), later the browsing of R-CI-038.
	PurposeCIProvider = "ci_provider"
	// PurposeAgentModel is the assistant's model endpoint (agent.md R-AGENT-001): a turn's calls and the endpoint test.
	PurposeAgentModel = "agent_model"
	// PurposeDocsSearch is the assistant's MCP client of the manual's search (agent.md R-AGENT-020).
	PurposeDocsSearch = "docs_search"
	// PurposeReleaseCheck is the daily look at the public chart repository's index for the newest released version of Quader
	// (operations-and-observability.md R-OPS-1080). Its caller sets the User-Agent, which names no version.
	PurposeReleaseCheck = "release_check"
)

// Errors of the redirect policy; the proxy engine maps them to 502
// too_many_redirects and insecure_redirect (R-REPO-039).
var (
	ErrTooManyRedirects = errors.New("too many redirects")
	ErrInsecureRedirect = errors.New("redirect from https to http refused")
	// ErrForeignRedirect is a redirect to another host of a request marked by [WithSameHostRedirects].
	ErrForeignRedirect = errors.New("redirect to another host refused")
	// ErrResponseHeadTooLarge is an answer whose status line and headers are larger than [MaxResponseHeadBytes] (R-ARCH-028).
	ErrResponseHeadTooLarge = errors.New("the head of the answer is larger than Quader reads")
)

// MaxResponseHeadBytes is the most of an answer's status line and headers a client reads, whatever it calls (R-ARCH-028, Q-ARCH-1594):
// a registry's head is a few KiB, the longest parts of it a Link header or a redirect to a presigned address. Go's own default is
// 10 MiB.
const MaxResponseHeadBytes = 256 << 10

// Option configures a Factory.
type Option func(*Factory)

// WithTracer propagates trace context to upstreams (when tracing.propagate_to_upstreams
// is set) and records a client span per request.
func WithTracer(t *observability.Tracer) Option { return func(f *Factory) { f.tracer = t } }

// WithUpstreamLog enables the log=upstream records of R-OPS-011 on the logger.
func WithUpstreamLog(l *slog.Logger) Option {
	return func(f *Factory) { f.upstreamLog = l.With("log", observability.StreamUpstream) }
}

// Metrics are the outbound families: quader_outbound_requests_total, quader_outbound_request_duration_seconds and
// quader_outbound_egress_denied_total, each by purpose. A registry holds them once, so every factory of a process shares one
// value built by NewMetrics.
type Metrics struct {
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	denied   *prometheus.CounterVec
}

// NewMetrics registers the outbound families on m; call it once per registry.
func NewMetrics(m *observability.Metrics) *Metrics {
	return &Metrics{
		requests: m.NewCounterVec("quader_outbound_requests_total", "Requests sent to other systems by purpose.", "kind", "code"),
		duration: m.NewHistogramVec("quader_outbound_request_duration_seconds",
			"Time of an outbound request including the body, by purpose.", observability.HTTPBuckets(), "kind"),
		denied: m.NewCounterVec("quader_outbound_egress_denied_total", "Connections refused by the egress address policy, by purpose.", "kind"),
	}
}

// WithMetrics counts the factory's requests in m; nil counts nothing.
func WithMetrics(m *Metrics) Option {
	return func(f *Factory) {
		if m != nil {
			f.requests, f.duration, f.denied = m.requests, m.duration, m.denied
		}
	}
}

// WithVersion sets the version in the User-Agent; the default is the build version.
func WithVersion(v string) Option { return func(f *Factory) { f.version = v } }

// WithDialOverride makes every client of the factory connect to another address than the one the URL names: the keys are
// "host:port" as the dialer is asked for them (the host name of the URL and its port, 443 for https), the values the
// "host:port" to connect to. It is a test seam: an integration test points a remote whose URL is the public registry at a
// stub on a loopback port, without binding a privileged port or resolving a real name. Only the destination of the
// connection changes: the egress address policy is applied to the address that is connected to, so the test has to allow
// it as any operator would, and the TLS server name, the Host header and every rule that reads the URL stay those of the
// URL. Production passes no override.
func WithDialOverride(to map[string]string) Option {
	return func(f *Factory) { f.dialAs = to }
}

// WithResolver makes the clients resolve names with r: the dialer and the egress check of a target behind a proxy. It is a test seam
// (a resolver stub that answers a name as unknown); production passes none and resolves with the system's resolver.
func WithResolver(r *net.Resolver) Option { return func(f *Factory) { f.resolver = r } }

// WithHopMark makes every request of the clients of purpose remote carry the installation's loop mark in Via, after the marks
// of the client request in its context (hopmark, repositories-and-proxy.md R-REPO-025), and refuses to send one whose client
// request carries that mark already: it came back from a remote's upstream, and this request would go upstream again. Nil, or a
// Self without a mark, sends and refuses none.
func WithHopMark(s *hopmark.Self) Option { return func(f *Factory) { f.hop = s } }

// Factory builds the outbound clients of the process.
type Factory struct {
	hop        *hopmark.Self     // WithHopMark
	dialAs     map[string]string // WithDialOverride
	resolver   *net.Resolver     // WithResolver; nil is the system's
	cfg        config.Outbound
	trust      *tlsfiles.Reloader // system roots plus proxy.outbound.tls.ca_files
	trustEvery time.Duration
	minVersion uint16
	policy     addressPolicy
	// setupErr is what no reload can fix: the policy lists, a trust store with
	// neither system roots nor files. A CA file that does not load yet is the
	// trust store's own state (Err reports both).
	setupErr    error
	tracer      *observability.Tracer
	upstreamLog *slog.Logger
	log         *slog.Logger
	tlsMetrics  *tlsfiles.Metrics
	version     string
	proxies     proxySourceHolder // UseProxies
	certs       certSourceHolder  // UseCertificates
	scrub       *observability.Scrubber

	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	denied   *prometheus.CounterVec
}

// New builds the factory. Problems with the trust store or the address policy
// do not fail New; they are reported by Err, and every client of a failed
// factory fails each request with that error rather than connecting with a
// weaker setup. The composition root calls Err at start-up. A CA file that does
// not load at start fails the clients until it does: the trust store is read
// again at most every DefaultTrustCheckEvery, and a file that becomes valid
// later is used without a restart (R-ARCH-022, R-REPO-035).
func New(cfg config.Outbound, opts ...Option) *Factory {
	f := &Factory{
		cfg: cfg, version: buildinfo.Get().Version, scrub: observability.NewScrubber(observability.DefaultQueryParams()),
		trustEvery: DefaultTrustCheckEvery,
	}
	for _, o := range opts {
		o(f)
	}
	var errs []error
	f.minVersion = tls.VersionTLS12
	if cfg.TLS.MinVersion == "1.3" {
		f.minVersion = tls.VersionTLS13
	}
	if !cfg.TLS.UseSystemRoots && len(cfg.TLS.CAFiles) == 0 {
		errs = append(errs, errors.New("proxy.outbound.tls: use_system_roots is false and ca_files is empty: no upstream certificate could verify"))
	}
	f.trust = tlsfiles.New(tlsfiles.Spec{CAFiles: cfg.TLS.CAFiles, SystemRoots: cfg.TLS.UseSystemRoots},
		tlsfiles.Labels{Kind: tlsfiles.KindOutbound}, f.reloaderOptions()...)
	var err error
	f.policy.private = privatePrefixes()
	if f.policy.deny, err = parsePrefixes(cfg.AddressPolicy.DenyCIDRs); err != nil {
		errs = append(errs, fmt.Errorf("proxy.outbound.address_policy.deny_cidrs: %w", err))
	}
	if f.policy.allow, err = parsePrefixes(cfg.AddressPolicy.AllowCIDRs); err != nil {
		errs = append(errs, fmt.Errorf("proxy.outbound.address_policy.allow_cidrs: %w", err))
	}
	if f.policy.nat64, err = parseNAT64Prefixes(cfg.AddressPolicy.NAT64Prefixes); err != nil {
		errs = append(errs, fmt.Errorf("proxy.outbound.address_policy.nat64_prefixes: %w", err))
	}
	f.setupErr = errors.Join(errs...)
	return f
}

// Err reports a problem with the trust store or the address policy. Nil means
// every client verifies certificates against the configured roots and enforces
// the policy. A CA file that never loaded is reported until it does; Err looks
// at the files again at most every DefaultTrustCheckEvery, so a readiness check
// that calls it sees a file that became valid.
func (f *Factory) Err() error {
	f.trust.Refresh(f.trustEvery)
	if err := f.trust.Loaded(); err != nil {
		return errors.Join(f.setupErr, fmt.Errorf("proxy.outbound.tls.ca_files: %w", err))
	}
	return f.setupErr
}

// TrustPending reports a trust store that has not loaded yet (a CA file of
// proxy.outbound.tls.ca_files that is missing or unreadable): the part of Err a
// later reload can clear. Everything else Err reports is fixed for the life of
// the process.
func (f *Factory) TrustPending() error {
	f.trust.Refresh(f.trustEvery)
	return f.trust.Loaded()
}

// CheckAddr applies the egress address policy to one address.
func (f *Factory) CheckAddr(a netip.Addr) error { return f.policy.check(a) }

// ClientOption adjusts one client.
type ClientOption func(*clientSettings)

type clientSettings struct {
	overall        time.Duration
	connect        time.Duration
	tlsHandshake   time.Duration
	responseHeader time.Duration
	idleConn       time.Duration
	maxIdlePerHost int
	maxRedirects   int
	redirectCheck  func(req *http.Request, via []*http.Request) error
	proxy          func(*http.Request) (*url.URL, error)
	named          string // WithNamedProxy
	direct         bool
	clientCert     []tls.Certificate
	namedCert      string // WithNamedClientCertificate
	fixedProxy     *Proxy // WithProxy
	egress         bool
	logAttrs       []slog.Attr
	trust          *tlsfiles.Reloader // WithRootCAs; nil means the factory's
	local          *localBinder       // WithLocalPrefix
	hop            HopPolicy          // WithHopPolicy
	noPrivate      bool               // WithoutPrivateAddresses
	streamWindow   int                // WithStreamReceiveWindow; 0 keeps the transport's 4 MiB
	contact        func(*url.URL) string
}

// WithTimeout sets the client's overall timeout including the body. The default
// is 30 s for oidc_discovery, jwks and webhook and none for remote and
// objectstore, whose transfers are bounded by their own stall detection.
func WithTimeout(d time.Duration) ClientOption { return func(s *clientSettings) { s.overall = d } }

// WithConnectTimeout bounds dialing.
func WithConnectTimeout(d time.Duration) ClientOption {
	return func(s *clientSettings) { s.connect = d }
}

// WithResponseHeaderTimeout bounds the wait for response headers.
func WithResponseHeaderTimeout(d time.Duration) ClientOption {
	return func(s *clientSettings) { s.responseHeader = d }
}

// WithSocketTimeout maps a remote repository's socket timeout (RMT-015) to the
// connect and the response-header timeout.
func WithSocketTimeout(d time.Duration) ClientOption {
	return func(s *clientSettings) { s.connect, s.responseHeader = d, d }
}

// WithMaxRedirects sets the redirect limit (default 5).
func WithMaxRedirects(n int) ClientOption { return func(s *clientSettings) { s.maxRedirects = n } }

// WithRedirectCheck adds a check that every redirect target must pass, for
// example the host restriction of a format.
func WithRedirectCheck(f func(req *http.Request, via []*http.Request) error) ClientOption {
	return func(s *clientSettings) { s.redirectCheck = f }
}

// WithProxyURL sends requests through an outbound proxy, except for target
// hosts that match a bypass pattern (path.Match syntax, e.g. "*.corp.example").
// User information in proxyURL becomes Proxy-Authorization toward the proxy
// only.
func WithProxyURL(proxyURL *url.URL, bypassHosts ...string) ClientOption {
	return func(s *clientSettings) {
		s.proxy = func(r *http.Request) (*url.URL, error) {
			h := r.URL.Hostname()
			for _, p := range bypassHosts {
				if ok, _ := path.Match(p, h); ok {
					return nil, nil
				}
			}
			return proxyURL, nil
		}
	}
}

// WithProxy sends the client's requests through p, except to the hosts its bypass patterns match: a proxy of the operator's
// configuration, such as the object store's storage.object_store.http (storage.md R-STOR-034). Its credential (Proxy.Credential or
// Proxy.Username and Proxy.Password) is read at every request and goes as Proxy-Authorization: Basic to the proxy alone.
func WithProxy(p Proxy) ClientOption { return func(s *clientSettings) { s.fixedProxy = &p } }

// WithStreamReceiveWindow bounds what an HTTP/2 server may send on one stream
// ahead of the reader, which is what a response body read slowly holds in
// memory.
func WithStreamReceiveWindow(n int) ClientOption {
	return func(s *clientSettings) { s.streamWindow = n }
}

// WithoutPrivateAddresses makes the client refuse the private ranges (10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16,
// 100.64.0.0/10, fc00::/7, their IPv4-mapped and NAT64 forms) beside the address policy, where the policy checks: in the dialer's
// Control hook and for the target behind an outbound proxy. allow_cidrs does not lift it. It is the client of a remote of a format
// without package names whose remote.privateAddresses is off (formats/generic.md R-GENERIC-033).
func WithoutPrivateAddresses() ClientOption { return func(s *clientSettings) { s.noPrivate = true } }

// WithDirect forbids any proxy for this client: a named proxy, the default of its scope and proxy_from_environment.
func WithDirect() ClientOption { return func(s *clientSettings) { s.direct = true } }

// WithClientCertificate presents a client certificate to upstreams.
func WithClientCertificate(c tls.Certificate) ClientOption {
	return func(s *clientSettings) { s.clientCert = append(s.clientCert, c) }
}

// WithContact names a contact address in Quader's own User-Agent, as "quader/<version> (mailto=<address>)", on each request for whose
// URL contact answers one; "" adds nothing (repositories-and-proxy.md R-REPO-11280). It is asked for every hop of a redirect with that
// hop's URL. A request that carries a User-Agent already keeps it. The address must have the form sysstate.ValidContactAddress accepts.
func WithContact(contact func(*url.URL) string) ClientOption {
	return func(s *clientSettings) { s.contact = contact }
}

// WithLogAttrs adds fixed fields to the upstream log records of this client,
// for example slog.String("repo", key).
func WithLogAttrs(attrs ...slog.Attr) ClientOption {
	return func(s *clientSettings) { s.logAttrs = append(s.logAttrs, attrs...) }
}

func (f *Factory) defaults(purpose string) clientSettings {
	s := clientSettings{
		connect: 10 * time.Second, tlsHandshake: 10 * time.Second, responseHeader: 30 * time.Second,
		idleConn: 90 * time.Second, maxIdlePerHost: 16, maxRedirects: 5, egress: true,
	}
	switch purpose {
	case PurposeOIDCDiscovery, PurposeJWKS, PurposeWebhook, PurposeCIProvider, PurposeDocsSearch, PurposeReleaseCheck:
		s.overall = 30 * time.Second
	case PurposeAgentModel:
		// A turn streams for up to its own bound (R-AGENT-003), which its context carries; the first byte of a long prompt may come
		// late.
		s.responseHeader = 120 * time.Second
	case PurposeObjectStore:
		// The object store endpoint is operator configuration, not input that a
		// repository administrator or an upstream document can choose, and in
		// development it is a local service. The address policy guards the
		// destinations that other people can name.
		s.egress = false
	}
	return s
}

// Client returns an HTTP client for the purpose. The client owns a connection
// pool: build one per purpose (or per remote repository) at start-up or when
// the remote's settings change, and keep it. The client sends
// User-Agent: quader/<version> (WithContact adds an address), does not decompress responses (Accept-Encoding
// is the caller's choice), and verifies TLS against the factory's trust store.
func (f *Factory) Client(purpose string, opts ...ClientOption) *http.Client {
	s := f.defaults(purpose)
	for _, o := range opts {
		o(&s)
	}
	rt := &roundTripper{f: f, purpose: purpose, attrs: s.logAttrs, hop: s.hop, contact: s.contact, base: f.base(purpose, s)}
	// What a connection test reads of the client (conntest.go): a fresh copy with the same options, the address check its dialer
	// applies, its trust store and whether it holds a client certificate.
	rt.again = func() *http.Client { return f.Client(purpose, opts...) }
	if s.egress {
		rt.check = f.policy.checker(s.noPrivate)
	}
	rt.trust, rt.withCert = f.trust, len(s.clientCert) > 0 || s.namedCert != ""
	if s.trust != nil {
		rt.trust = s.trust
	}
	// A client whose certificate is presented to some requests only keeps a second pool for the others (certChoice, Q-REPO-594).
	policy, scoped := s.hop.(ClientCertPolicy)
	if s.namedCert != "" || (scoped && len(s.clientCert) > 0) {
		bare := s
		bare.clientCert, bare.namedCert = nil, ""
		rt.bare = f.base(purpose, bare)
		rt.cert = &certChoice{f: f, named: s.namedCert}
		if scoped {
			rt.cert.policy = policy
		}
	}
	c := &http.Client{Transport: rt, Timeout: s.overall}
	maxHops, extra := s.maxRedirects, s.redirectCheck
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if credentialInBody(req) || (len(via) > 0 && redirectsWithinOrigin(req) && !SameOrigin(req.URL, via[0].URL)) {
			return http.ErrUseLastResponse
		}
		if hopOf(req) > maxHops { // the hops of the whole chain, also one FollowPastOrigin continues
			return fmt.Errorf("%w: more than %d hops", ErrTooManyRedirects, maxHops)
		}
		if len(via) > 0 && via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme == "http" {
			return ErrInsecureRedirect
		}
		if len(via) > 0 && sameHostRedirects(req) && !strings.EqualFold(req.URL.Hostname(), via[0].URL.Hostname()) {
			return fmt.Errorf("%w: %s", ErrForeignRedirect, req.URL.Hostname())
		}
		if extra != nil {
			return extra(req, via)
		}
		return nil
	}
	return c
}

// base is the transport of a client's pool: one per generation of its trust store, or the failure of a factory whose setup failed.
func (f *Factory) base(purpose string, s clientSettings) http.RoundTripper {
	if f.setupErr != nil {
		return failing{err: fmt.Errorf("outbound client unavailable: %w", f.setupErr)}
	}
	trust, what := f.trust, "proxy.outbound.tls.ca_files"
	if s.trust != nil {
		trust, what = s.trust, "the client's CA bundle"
	}
	return &trustedTransport{
		trust: trust, every: f.trustEvery, what: what,
		build: func(roots *x509.CertPool) *http.Transport { return f.transport(purpose, s, roots) },
	}
}

// transport builds the transport of one client for one generation of its trust
// store.
func (f *Factory) transport(purpose string, s clientSettings, roots *x509.CertPool) *http.Transport {
	var onDeny func()
	if f.denied != nil {
		c := f.denied.WithLabelValues(purpose)
		onDeny = c.Inc
	}
	check := f.policy.checker(s.noPrivate)
	dialer := &net.Dialer{Timeout: s.connect, KeepAlive: 30 * time.Second, Resolver: f.resolver}
	if s.egress {
		dialer.Control = control(check, onDeny)
	}
	base := s.dialFor(dialer)
	// A client that refuses private addresses still reaches the outbound proxy a request takes on one: the refusal is about the targets a
	// repository's document names, and the target behind the proxy is checked with it (checkedProxy). The address policy applies to the
	// proxy's address as to every other.
	toProxy := base
	if s.noPrivate && s.egress {
		pd := &net.Dialer{Timeout: s.connect, KeepAlive: 30 * time.Second, Control: control(f.policy.checker(false), onDeny), Resolver: f.resolver}
		toProxy = s.dialFor(pd)
	}
	as := f.dialAs
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		proxy, err := routeFrom(ctx).leg(addr)
		if err != nil {
			return nil, err
		}
		d := base
		if proxy != nil {
			d = toProxy
		}
		if to, ok := as[addr]; ok {
			addr = to
		}
		conn, err := d(ctx, network, addr)
		if err != nil || proxy == nil || !proxy.tls {
			return conn, err
		}
		return f.dialProxyTLS(ctx, conn, proxy, roots, s.tlsHandshake)
	}
	tr := &http.Transport{
		DialContext:           dial,
		TLSHandshakeTimeout:   s.tlsHandshake,
		ResponseHeaderTimeout: s.responseHeader,
		IdleConnTimeout:       s.idleConn,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   s.maxIdlePerHost,
		ExpectContinueTimeout: time.Second,
		ForceAttemptHTTP2:     true,
		DisableCompression:    true,

		MaxResponseHeaderBytes: MaxResponseHeadBytes,
		TLSClientConfig: &tls.Config{
			RootCAs:      roots,
			MinVersion:   f.minVersion,
			Certificates: s.clientCert,
		},
		// The proxy's answer to CONNECT, for a connection test (conntest.go); the transport decides on it as before.
		OnProxyConnectResponse: func(ctx context.Context, _ *url.URL, _ *http.Request, res *http.Response) error {
			if p := probeFrom(ctx); p != nil {
				p.connectAnswer(res)
			}
			return nil
		},
	}
	if len(s.clientCert) > 0 {
		tr.TLSClientConfig.Certificates = nil
		tr.TLSClientConfig.GetClientCertificate = presentingFirstFit(s.clientCert)
	}
	if s.streamWindow > 0 {
		tr.HTTP2 = &http.HTTP2Config{MaxReceiveBufferPerStream: s.streamWindow}
	}
	if purpose == PurposeRemote {
		// Git over SSH, for a source a remote's upstream names (formats/terraform.md Q-TF-105): dialed as every connection of the client.
		tr.RegisterProtocol("ssh", &sshTransport{dial: dial, timeout: s.responseHeader})
	}
	if s.namedCert != "" {
		tr.TLSClientConfig.Certificates = nil
		tr.TLSClientConfig.GetClientCertificate = f.namedCertGetter(s.namedCert)
	}
	var proxy func(*http.Request) (*url.URL, error)
	switch {
	case s.fixedProxy != nil:
		p := *s.fixedProxy
		proxy = func(r *http.Request) (*url.URL, error) { return use(r, p) }
	case s.proxy != nil:
		proxy = s.proxy
	case !s.direct:
		proxy = f.selector(purpose, s.named)
	}
	if proxy != nil {
		tr.Proxy = f.checkedProxy(proxy, s.egress, check, onDeny)
	}
	return tr
}

// dialFor is the dial of d, bound to the client's source network where it has one (WithLocalPrefix).
func (s clientSettings) dialFor(d *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if s.local != nil {
		return s.local.dialFunc(d)
	}
	return d.DialContext
}

// checkedProxy wraps a proxy selector so that the request's route records the proxy it takes (route), and the target behind a proxy is
// resolved and checked by quader itself before the request goes out; the proxy
// connects on its own and quader cannot see that connection (H-6).
func (f *Factory) checkedProxy(sel func(*http.Request) (*url.URL, error), egress bool, check func(netip.Addr) error, onDeny func()) func(*http.Request) (*url.URL, error) {
	return func(r *http.Request) (*url.URL, error) {
		p, err := sel(r)
		pr := probeFrom(r.Context())
		if pr != nil && err == nil {
			pr.proxyTaken(p)
		}
		if err != nil {
			return nil, err
		}
		way := routeFrom(r.Context())
		if way == nil {
			if p == nil {
				return nil, nil
			}
			return nil, errNoRoute
		}
		p = way.take(p)
		if p == nil || !egress {
			return p, nil
		}
		host := r.URL.Hostname()
		if a, perr := netip.ParseAddr(host); perr == nil {
			err := check(a)
			if pr != nil {
				pr.verdict(a, err)
			}
			return p, f.denyWrap(err, onDeny)
		}
		start := time.Now()
		resolver := f.resolver
		if resolver == nil {
			resolver = net.DefaultResolver
		}
		ips, rerr := resolver.LookupNetIP(unobserved{r.Context()}, "ip", host)
		if pr != nil {
			pr.resolvedForPolicy(host, start, rerr)
		}
		if rerr != nil {
			return nil, fmt.Errorf("resolve %s for the egress check: %w", host, rerr)
		}
		var denied error
		for _, a := range ips {
			err := check(a)
			if pr != nil {
				pr.verdict(a.Unmap(), err)
			}
			if err != nil && denied == nil {
				denied = err
			}
		}
		if denied != nil {
			return nil, f.denyWrap(denied, onDeny)
		}
		return p, nil
	}
}

// unobserved is a request's context without its values, so that the request's trace does not take the egress check's own lookup of a
// target behind a proxy for the connection's: the connection test counted the lookup in the stages Address and DNS, and its time was
// missing in the protocol's stage. The request's end still ends the lookup.
type unobserved struct{ context.Context }

// Value holds no value of the request.
func (unobserved) Value(any) any { return nil }

func (f *Factory) denyWrap(err error, onDeny func()) error {
	if err != nil && onDeny != nil {
		onDeny()
	}
	return err
}

// failing is the transport of a factory whose setup failed.
type failing struct{ err error }

func (f failing) RoundTrip(*http.Request) (*http.Response, error) { return nil, f.err }

// Call carries facts about the caller into the upstream log of the requests made
// with the returned context (R-OPS-011, R-REPO-047).
type Call struct {
	OnBehalfOf string // principal whose request caused the call; "" means system
	Attempt    int    // attempt number of a retried call; 0 means 1
	// Repo is the remote repository key; it replaces the repo field of
	// WithLogAttrs when set.
	Repo string
	// FlightRole is the role of the request in a fetch flight: leader,
	// follower, waiter, or probe for a shadowing check. It is logged for
	// purpose remote only; "" logs null.
	FlightRole string
	// CollapsedWaiters returns how many concurrent misses on this replica the
	// fetch served. It is read when the request completes, because waiters join
	// while the body streams; nil logs null.
	CollapsedWaiters func() int
	// CacheStatus returns the Cache-Status value of the response to the client,
	// read when the request completes; logged for purpose remote only, nil or ""
	// logs null.
	CacheStatus func() string
	// JobID is the id of the job whose pass sent a background request of a mirror (R-REPO-057); it is logged as job_id for
	// purpose remote when set and left out otherwise.
	JobID string
	// SlotWait is how long the request waited for its fetch slot before it was sent (R-REPO-047, R-OPS-011); it is logged as
	// slot_wait_ms for purpose remote, with the precision of duration_ms. Nil means the request took no slot and logs null.
	SlotWait *SlotWait
	// PaceWait is how long the request waited for its turn under the remote's pace (R-REPO-3270); it is logged as pace_wait_ms for
	// purpose remote, as SlotWait is. Nil means the remote has no pace and logs null.
	PaceWait *SlotWait
	// Quiet reports, from the request's status (0 on a transport error) and error, whether its record is logged at DEBUG instead
	// of INFO: a readiness probe's own request that passed (Q-OPS-492). A request the egress policy refused stays a WARN. Nil
	// logs every record at its level.
	Quiet func(status int, err error) bool
}

// SlotWait is a wait for a fetch slot, or for a turn of a remote's pace, that the upstream log reports once. A request that follows
// redirects is one request: the record of its first hop carries the wait and every later hop logs 0.
type SlotWait struct {
	d     time.Duration
	taken atomic.Bool
}

// NewSlotWait returns the wait d.
func NewSlotWait(d time.Duration) *SlotWait { return &SlotWait{d: d} }

func (s *SlotWait) take() time.Duration {
	if s.taken.Swap(true) {
		return 0
	}
	return s.d
}

type callKey struct{}

// WithCall attaches the call facts to ctx.
func WithCall(ctx context.Context, c Call) context.Context {
	return context.WithValue(ctx, callKey{}, c)
}

func callFrom(ctx context.Context) Call {
	c, _ := ctx.Value(callKey{}).(Call)
	if c.OnBehalfOf == "" {
		c.OnBehalfOf = "system"
	}
	if c.Attempt < 1 {
		c.Attempt = 1
	}
	return c
}

// userAgent returns the User-Agent every client sends; roundTripper.userAgent adds the contact address where one is asked for.
func (f *Factory) userAgent() string {
	return "quader/" + strings.TrimPrefix(f.version, "v")
}
