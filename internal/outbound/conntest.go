package outbound

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"github.com/guided-traffic/quader/internal/observability"
)

// A connection test shows its stages (api-and-ui.md R-UI-288): every test an administrator starts records them with a
// ConnectionTest. The stages of the connection (Address, DNS, TCP, TLS) are measured on the client that makes the real connection:
// the test runs on a fresh pool of the very client it is given (the same purpose, address policy, proxy choice, trust store and client
// certificate, NewConnectionTest), observed through net/http/httptrace and the factory's own hooks (the proxy selector, the CONNECT
// answer, the client certificate's choice, the round tripper). The protocol adds its own stages with Run; the first Run whose request
// reaches the network decides the connection's stages before its own. A failed stage carries its reason, its facts and its last
// request with the answer's head and the first KiB of its body, never a secret the test was given, a credential header's value or a
// query value; every stage after it is not reached.
//
//	t := outbound.NewConnectionTest(client, []string{"discovery", "keys"}, outbound.WithProgress(stream))
//	defer t.Close()
//	t.Run(ctx, "discovery", 15*time.Second, func(ctx context.Context, s *outbound.Step) error { … t.Client().Do(req.WithContext(ctx)) … })
//	t.Run(ctx, "keys", 15*time.Second, keys)
//	res := t.Result()

// The stages every connection test opens with, in the order a connection is made.
const (
	StageAddress = "address"
	StageDNS     = "dns"
	StageTCP     = "tcp"
	StageTLS     = "tls"
)

// StageState is how a stage ended.
type StageState string

// The states of a stage.
const (
	StagePassed     StageState = "passed"
	StageFailed     StageState = "failed"
	StageSkipped    StageState = "skipped"
	StageNotReached StageState = "not_reached"
)

// Fact is one thing a stage learned: a name the UI words and a value that is data (an address, a version, a name, a number, a date)
// or one of the words none, system, yes, no and not_asked.
type Fact struct {
	Name  string
	Value string
}

// Exchange is a failed stage's last request and its answer: the method, the URL without the values of its query, the status (0 when
// no answer came), the answer's head with the value of every credential or session header replaced by Redacted, and the first
// ExchangeBodyLimit bytes of its body as the test read them, none of a redirect and none of one that is no text (BodyBinary). An address the server handed back keeps no value of
// its query, in Location and Content-Location and wherever it stands in text, and the text passes the installation's scrubber
// (R-OPS-013); a challenge (WWW-Authenticate, Proxy-Authenticate) stays as it was sent.
type Exchange struct {
	Method     string
	URL        string
	Status     int
	Header     []Fact
	Body       string
	BodyCut    bool
	BodyBinary bool // the body is no text, a compressed one for example
}

// Stage is one stage of a test. Reason (a code the UI words) and Detail (the server's English sentence) say why it failed or was
// skipped. Offer is a value the stage offers for a setting of the form tested, nil for none.
type Stage struct {
	Name     string
	State    StageState
	Reason   string
	Detail   string
	Facts    []Fact
	Duration time.Duration
	Exchange *Exchange
	Offer    *Offer
}

// Offer is a value a stage learned that the form tested may take for one of its settings, on a person's act (repositories-and-proxy.md
// Q-REPO-678): Setting is the setting's JSON pointer, Value the value, Facts what the person compares before taking it. It is public
// data the upstream published, never a secret: a value that holds one of the test's secrets is not offered. Values are the entries for a
// setting that is a list, beside an empty Value.
type Offer struct {
	Setting string
	Value   string
	Values  []string
	Facts   []Fact
}

// TestResult is a whole test: passed when no stage failed, every stage in order, and the time of all of them.
type TestResult struct {
	Passed   bool
	Stages   []Stage
	Duration time.Duration
}

// StageError fails a stage with a reason the UI words and the server's sentence beside it.
type StageError struct {
	Reason string
	Detail string
}

func (e *StageError) Error() string { return e.Detail }

// Failed is the error a Run's function returns for a failure of the protocol's own: Failed("no_tool_call", "the model answered …").
func Failed(reason, detail string) error { return &StageError{Reason: reason, Detail: detail} }

// FailedBy is err with the protocol's own reason for the case that FailureReason finds none in it. The stage's detail is err's sentence,
// scrubbed as that of every error a Run's function returns.
func FailedBy(reason string, err error) error { return &reasonedError{reason: reason, err: err} }

type reasonedError struct {
	reason string
	err    error
}

func (e *reasonedError) Error() string { return e.err.Error() }
func (e *reasonedError) Unwrap() error { return e.err }

// TestOption configures a ConnectionTest.
type TestOption func(*ConnectionTest)

// Progress receives a test as it runs: the names of its stages once, then every stage as it is decided, in order. A streamed answer
// sends each on at once.
type Progress interface {
	Planned(names []string)
	Stage(s Stage)
}

// WithProgress hands the test's stages to p as they are decided; nil hands them to nobody.
func WithProgress(p Progress) TestOption { return func(t *ConnectionTest) { t.progress = p } }

// WithSecrets names values the test sends (a key, a password, a token): an exchange or a sentence that holds one shows Redacted.
func WithSecrets(secrets ...string) TestOption {
	return func(t *ConnectionTest) {
		for _, s := range secrets {
			if s != "" {
				t.secrets = append(t.secrets, s)
			}
		}
	}
}

// ConnectionTest records the stages of one test. It is not safe for concurrent use: a test runs its stages one after the other.
type ConnectionTest struct {
	client       *http.Client
	rt           *roundTripper
	planned      []string
	stages       []Stage
	progress     Progress
	secrets      []string
	start        time.Time
	connected    bool
	over         bool
	addressFacts []Fact
	last         *Exchange
}

// NewConnectionTest starts a test of the client's connection, followed by the protocol's stages named in protocol. A client of the
// Factory is copied with the options it was built with into a fresh pool, so that the test makes the connection it shows rather than
// reuse one a request before it opened; any other client is used as it is. A nil client is for a test that refuses its address before
// any request (RefuseAddress): one whose client cannot be built. Close the test when it ends.
func NewConnectionTest(client *http.Client, protocol []string, opts ...TestOption) *ConnectionTest {
	t := &ConnectionTest{client: client, start: time.Now()}
	if client != nil {
		if rt, ok := client.Transport.(*roundTripper); ok && rt.again != nil {
			t.client = rt.again()
			t.rt, _ = t.client.Transport.(*roundTripper)
		}
	}
	t.planned = append([]string{StageAddress, StageDNS, StageTCP, StageTLS}, protocol...)
	for _, o := range opts {
		o(t)
	}
	if t.progress != nil {
		t.progress.Planned(t.Planned())
	}
	return t
}

// Planned are the names of every stage of the test, in order.
func (t *ConnectionTest) Planned() []string { return append([]string(nil), t.planned...) }

// Client is the client every request of the test goes through, with the context a Run hands its function.
func (t *ConnectionTest) Client() *http.Client { return t.client }

// Close lets the test's connections go.
func (t *ConnectionTest) Close() {
	if t.client != nil {
		t.client.CloseIdleConnections()
	}
}

// AddressFacts adds facts of the protocol's own rule of the address to the stage Address (the assistant's scheme rule, for example).
func (t *ConnectionTest) AddressFacts(facts ...Fact) {
	t.addressFacts = append(t.addressFacts, facts...)
}

// RefuseAddress fails the stage Address by the protocol's own rule, before any request; every later stage is not reached.
func (t *ConnectionTest) RefuseAddress(reason, detail string) {
	if t.over || t.connected {
		return
	}
	t.over = true
	t.add(Stage{Name: StageAddress, State: StageFailed, Reason: reason, Detail: t.redact(detail), Facts: t.addressFacts})
}

// Skip records a protocol stage that does not apply, with why.
func (t *ConnectionTest) Skip(name, reason, detail string) {
	if t.over {
		return
	}
	t.add(Stage{Name: name, State: StageSkipped, Reason: reason, Detail: detail})
}

// Failed reports whether a stage failed.
func (t *ConnectionTest) Failed() bool { return t.over }

// Step is what a Run's function tells of its stage.
type Step struct {
	facts   []Fact
	answer  *Exchange
	conceal bool
	offer   *Offer
	skipped *StageError
}

// Fact adds what the stage learned.
func (s *Step) Fact(name, value string) { s.facts = append(s.facts, Fact{Name: name, Value: value}) }

// Offer gives the stage a value for a setting of the form tested (Q-REPO-678); the last call counts.
func (s *Step) Offer(o Offer) { s.offer = &o }

// Skip says that the stage had nothing to check, and why: a stage whose function returns nil is skipped, and the test goes on.
func (s *Step) Skip(reason, detail string) { s.skipped = &StageError{Reason: reason, Detail: detail} }

// Answer gives the stage the exchange an earlier stage received (ConnectionTest.Exchange), for a stage that judges that answer without
// a request of its own (an upstream's credential and its format, read from the probe's answer): a failure of the stage shows it.
func (s *Step) Answer(ex *Exchange) { s.answer = ex }

// Conceal keeps the body of the stage's answer out of its exchange: an answer that holds a secret the test cannot name (a token
// service's token). The head stays, a credential header's value redacted as always.
func (s *Step) Conceal() { s.conceal = true }

// Exchange is the last request and answer of the stage that ran last, as a failed stage shows it; nil when that stage sent none.
func (t *ConnectionTest) Exchange() *Exchange { return t.last }

// Run runs the stage name within bound. fn sends its requests through Client with the context it is handed; an error fails the stage
// (Failed for a reason of the protocol's own, any other is worded from what it is). The first Run whose request reaches the network
// decides the connection's stages first; a failure there leaves this stage not reached. It reports whether the stage passed; after a
// failure it runs nothing.
func (t *ConnectionTest) Run(ctx context.Context, name string, bound time.Duration, fn func(ctx context.Context, s *Step) error) bool {
	return t.run(ctx, name, bound, bound, fn)
}

// RunEach is Run for a stage that may ask one file after the other: bound is the time of each request fn sends through Client, until its
// body is read, and whole that of the stage. A request without an answer within bound fails the stage, as it does in Run.
func (t *ConnectionTest) RunEach(ctx context.Context, name string, bound, whole time.Duration, fn func(ctx context.Context, s *Step) error) bool {
	if t.client != nil && (t.client.Timeout == 0 || bound < t.client.Timeout) {
		untimed := t.client
		timed := *untimed
		timed.Timeout = bound
		t.client = &timed
		defer func() { t.client = untimed }()
	}
	return t.run(ctx, name, bound, whole, fn)
}

func (t *ConnectionTest) run(ctx context.Context, name string, bound, whole time.Duration, fn func(ctx context.Context, s *Step) error) bool {
	if t.over {
		return false
	}
	p := &probe{}
	sctx, cancel := context.WithTimeout(withProbe(ctx, p), whole)
	defer cancel()
	step := &Step{}
	begin := time.Now()
	err := fn(sctx, step)
	dur := time.Since(begin)
	if err != nil && errors.Is(sctx.Err(), context.DeadlineExceeded) {
		detail := "no answer within " + bound.String()
		if whole > bound {
			detail = "the requests of the stage took longer than " + whole.String() + " together"
		}
		err = &StageError{Reason: ReasonTimeout, Detail: detail}
	}
	if !t.connected {
		used, ok := t.connection(p, err, bound)
		if !ok {
			t.over = true
			return false
		}
		dur = max(dur-used, 0)
	}
	ex := t.exchangeOf(p)
	if ex != nil && step.conceal {
		ex.Body, ex.BodyCut, ex.BodyBinary = "", false, false
	}
	t.last = ex
	st := Stage{Name: name, State: StagePassed, Facts: step.facts, Duration: dur, Offer: t.offerOf(step.offer)}
	if skip := step.skipped; skip != nil && err == nil {
		st.State, st.Reason, st.Detail = StageSkipped, skip.Reason, skip.Detail
	}
	if err != nil {
		st.State = StageFailed
		st.Reason, st.Detail = t.reasonOf(err, bound)
		st.Exchange = ex
		if ex == nil {
			st.Exchange = step.answer
		}
		t.over = true
	}
	t.add(st)
	return err == nil
}

// Result is the test as it stands: every planned stage that did not run is not reached.
func (t *ConnectionTest) Result() TestResult {
	out := TestResult{Passed: !t.over, Stages: append([]Stage(nil), t.stages...), Duration: time.Since(t.start)}
	done := map[string]bool{}
	for _, s := range t.stages {
		done[s.Name] = true
	}
	for _, n := range t.planned {
		if !done[n] {
			out.Stages = append(out.Stages, Stage{Name: n, State: StageNotReached})
			out.Passed = false
		}
	}
	return out
}

func (t *ConnectionTest) add(s Stage) {
	t.stages = append(t.stages, s)
	if t.progress != nil {
		t.progress.Stage(s)
	}
}

// offerOf is the stage's offer, nil for none and for one whose value or facts hold a secret of the test: an upstream that echoes the
// credential it received into the file it offers gets nothing shown.
func (t *ConnectionTest) offerOf(o *Offer) *Offer {
	if o == nil {
		return nil
	}
	parts := append([]string{o.Setting, o.Value}, o.Values...)
	for _, f := range o.Facts {
		parts = append(parts, f.Value)
	}
	for _, p := range parts {
		if t.redact(p) != p {
			return nil
		}
	}
	return o
}

func (t *ConnectionTest) redact(s string) string {
	for _, secret := range t.secrets {
		s = strings.ReplaceAll(s, secret, Redacted)
	}
	return s
}

func (t *ConnectionTest) exchangeOf(p *probe) *Exchange {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.exchange == nil {
		return nil
	}
	ex := *p.exchange
	ex.URL = t.redact(ex.URL)
	ex.Header = headFacts(p.exchangeHead, t.headerValue)
	body, text := textOf(p.exchangeBody, p.exchangeHead.Get("Content-Type"))
	ex.Body, ex.BodyCut, ex.BodyBinary = t.redact(body), p.exchangeBodyCut, !text
	if ex.BodyCut {
		ex.Body = t.cutSecretStart(ex.Body)
	}
	ex.Body = t.scrubbed(ex.Body)
	return &ex
}

// textOf is the start of an answer's body as text, and false for one that is no text: a control character other than a tab and a line's
// end stands in it, or it is neither UTF-8 nor in the single-byte charset its head names (api-and-ui.md Q-UI-142850). A character the
// reading cut at the end is left out.
func textOf(body []byte, contentType string) (string, bool) {
	whole := body
	for i := 1; i < utf8.UTFMax && i <= len(body); i++ {
		if tail := body[len(body)-i:]; utf8.RuneStart(tail[0]) {
			if !utf8.FullRune(tail) {
				whole = body[:len(body)-i]
			}
			break
		}
	}
	if !utf8.Valid(whole) {
		_, params, _ := mime.ParseMediaType(contentType)
		switch strings.ToLower(params["charset"]) {
		case "iso-8859-1", "windows-1252":
			// Browsers read both names as windows-1252. Its decoder knows every byte, so it returns no error.
			whole, _ = charmap.Windows1252.NewDecoder().Bytes(body)
		default:
			return "", false
		}
	}
	if bytes.ContainsFunc(whole, func(r rune) bool { return unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' }) {
		return "", false
	}
	return string(whole), true
}

// headerValue is one value of an answer's header as an exchange shows it: the target of Location and Content-Location as a handed-back
// address, a challenge without the test's own secrets only (the scrubber would take its scheme and first parameter for a bearer token,
// and a challenge holds no credential), any other value scrubbed.
func (t *ConnectionTest) headerValue(name, value string) string {
	switch name {
	case "Location", "Content-Location":
		return t.handed(value)
	case "Www-Authenticate", "Proxy-Authenticate":
		return t.redact(value)
	}
	return t.scrubbed(value)
}

// scrubbed is text without the test's own secrets, then scrubbed by the installation's rules (R-OPS-013). The secrets go first: they
// stand whole only in the text as it was received.
func (t *ConnectionTest) scrubbed(s string) string {
	s = t.redact(s)
	if t.rt == nil {
		return observability.Scrub(s)
	}
	return t.rt.f.scrub.String(s)
}

// handed is an address the server handed back, a relative one too, without the values of its query (R-OPS-013 rule 7), and Redacted
// for text that is no address.
func (t *ConnectionTest) handed(raw string) string {
	u, err := url.Parse(t.redact(raw))
	switch {
	case err != nil:
		return Redacted
	case t.rt == nil:
		return observability.ScrubHandedURL(u)
	}
	return t.rt.f.scrub.HandedURL(u)
}

// quoted is a text an error quotes with %q.
var quoted = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)

// sentence is the text of err. Go's client quotes the target of a redirect it refuses as the server sent it, and a relative one is no
// address the scrubber finds in text: it is written through handed.
func sentence(err error, handed func(string) string) string {
	return quoted.ReplaceAllStringFunc(err.Error(), func(m string) string {
		text, uerr := strconv.Unquote(m)
		if uerr != nil || !strings.Contains(text, "?") {
			return m
		}
		if u, perr := url.Parse(text); perr == nil && u.IsAbs() {
			return m
		}
		return strconv.Quote(handed(text))
	})
}

// cutSecretStart drops the end of a body cut at ExchangeBodyLimit where it is the start of a secret the cut left whole neither in nor
// out: redact replaces only a secret that stands whole in the text.
func (t *ConnectionTest) cutSecretStart(body string) string {
	cut := 0
	for _, secret := range t.secrets {
		for k := min(len(secret)-1, len(body)); k > cut; k-- {
			if strings.HasSuffix(body, secret[:k]) {
				cut = k
				break
			}
		}
	}
	return body[:len(body)-cut]
}

// The reasons the recorder gives a failed or a skipped stage of the connection; a protocol adds its own with Failed and Skip.
const (
	ReasonEgressDenied        = "egress_denied"
	ReasonProxyUnknown        = "proxy_unknown"
	ReasonClientUnavailable   = "client_unavailable"
	ReasonIPAddress           = "ip_address"
	ReasonNameNotFound        = "name_not_found"
	ReasonResolverTimeout     = "resolver_timeout"
	ReasonResolverFailed      = "resolver_failed"
	ReasonConnectionRefused   = "connection_refused"
	ReasonUnreachable         = "unreachable"
	ReasonConnectFailed       = "connect_failed"
	ReasonProxyRefused        = "proxy_refused"
	ReasonPlainHTTP           = "plain_http"
	ReasonUnknownAuthority    = "certificate_unknown_authority"
	ReasonCertificateExpired  = "certificate_expired"
	ReasonNameMismatch        = "certificate_name_mismatch"
	ReasonTLSFailed           = "tls_failed"
	ReasonTimeout             = "timeout"
	ReasonRequestFailed       = "request_failed"
	ReasonCertificateRejected = "certificate_rejected"
	// ReasonProxyCertificateUntrusted is a certificate of an outbound proxy at an https address that Quader does not accept.
	ReasonProxyCertificateUntrusted = "proxy_certificate_untrusted"
	ReasonSourceNetwork             = "source_network_unavailable"
	// ReasonResponseHeadTooLarge is a bound of Quader's own ([MaxResponseHeadBytes]), not a fault of the connection.
	ReasonResponseHeadTooLarge = "response_head_too_large"
)

// reasonOf words a failure: the reason a StageError names, else one read from the error, with the error's sentence scrubbed of
// query values and secrets.
func (t *ConnectionTest) reasonOf(err error, bound time.Duration) (string, string) {
	var se *StageError
	switch {
	case err == nil:
		return ReasonRequestFailed, ""
	case errors.As(err, &se):
		return se.Reason, t.redact(se.Detail)
	}
	detail := t.scrubbed(sentence(err, t.handed))
	reason := FailureReason(err)
	var own *reasonedError
	if reason == ReasonRequestFailed && errors.As(err, &own) {
		reason = own.reason
	}
	switch reason {
	case ReasonTimeout:
		detail = "no answer within " + bound.String()
	case ReasonResponseHeadTooLarge:
		detail = "the head of the answer is larger than " + strconv.Itoa(MaxResponseHeadBytes) + " bytes, the most Quader reads of one"
	}
	return reason, detail
}

// FailureReason is the reason of a request that got no answer, read from its error: one of the reasons a failed connection stage has
// (api-and-ui.md R-UI-288), which the UI has a sentence for. An error none of them fits is ReasonRequestFailed.
func FailureReason(err error) string {
	var dns *net.DNSError
	switch {
	case errors.Is(err, ErrEgressDenied):
		return ReasonEgressDenied
	case errors.Is(err, ErrUnknownProxy):
		return ReasonProxyUnknown
	case errors.Is(err, ErrSourceNetworkUnavailable):
		return ReasonSourceNetwork
	case timeOut(err):
		return ReasonTimeout
	case errors.As(err, &dns):
		switch {
		case dns.IsNotFound:
			return ReasonNameNotFound
		case dns.IsTimeout:
			return ReasonResolverTimeout
		}
		return ReasonResolverFailed
	case errors.Is(err, syscall.ECONNREFUSED):
		return ReasonConnectionRefused
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		return ReasonUnreachable
	case errors.Is(err, ErrResponseHeadTooLarge):
		return ReasonResponseHeadTooLarge
	}
	if r := certificateReason(err); r != "" {
		return r
	}
	return ReasonRequestFailed
}

// certificateReason is the reason of a handshake that failed, or of an alert that ended the connection after it, or "".
func certificateReason(err error) string {
	var ua x509.UnknownAuthorityError
	var ci x509.CertificateInvalidError
	var he x509.HostnameError
	var proxy *ProxyTLSError
	var refused *tls.CertificateVerificationError
	alert, alerted := RemoteAlert(err)
	switch {
	case errors.As(err, &proxy) && errors.As(err, &refused):
		return ReasonProxyCertificateUntrusted // the proxy's certificate, not the server's
	case alerted && errors.As(err, &proxy):
		return ReasonProxyRefused // whatever the alert says, no server of the target's sent it
	case errors.As(err, &ua):
		return ReasonUnknownAuthority
	case errors.As(err, &ci) && ci.Reason == x509.Expired:
		return ReasonCertificateExpired
	case errors.As(err, &he):
		return ReasonNameMismatch
	case errors.As(err, &ci):
		return ReasonTLSFailed
	case alerted && refusesCertificate(alert):
		return ReasonCertificateRejected
	case alerted:
		return ReasonTLSFailed
	}
	var rec tls.RecordHeaderError
	if errors.As(err, &rec) {
		return ReasonTLSFailed
	}
	return ""
}

// refusesCertificate reports whether the alert is a server's word about the client certificate: bad, unsupported, revoked, expired,
// unknown, of an unknown CA, or none sent (RFC 8446 6.2). A server receives no certificate but the client's. handshake_failure (40) and
// access_denied (49) have other causes as well.
func refusesCertificate(alert tls.AlertError) bool {
	switch alert {
	case 42, 43, 44, 45, 46, 48, 116:
		return true
	}
	return false
}

// connection decides the stages Address, DNS, TCP and TLS from what the probe saw and the stage's error. It reports the time they
// took and whether the connection stood. A stage that sent nothing leaves them undecided.
func (t *ConnectionTest) connection(p *probe, err error, bound time.Duration) (time.Duration, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	noConn := p.dnsStart.IsZero() && len(p.dialed) == 0 && !p.gotConn && len(p.verdicts) == 0
	if noConn && err == nil {
		return 0, true
	}
	t.connected = true
	c := conn{t: t, p: p, err: err, bound: bound}
	stages := []func() (Stage, bool){c.address, c.dns, c.tcp, c.tls}
	var used time.Duration
	for _, s := range stages {
		st, ok := s()
		used += st.Duration
		if !ok {
			st.State = StageFailed
			if st.Detail == "" {
				st.Reason, st.Detail = t.reasonOf(err, bound)
			}
			st.Detail = t.redact(st.Detail)
			t.add(st)
			return used, false
		}
		t.add(st)
	}
	return used, true
}

// conn decides the connection's stages from one probe; p's lock is held.
type conn struct {
	t     *ConnectionTest
	p     *probe
	err   error
	bound time.Duration
}

func (c conn) host() string {
	if c.p.target == nil {
		return ""
	}
	return c.p.target.Hostname()
}

// address is the URL, the protocol's own facts, the outbound proxy taken and the address policy's verdict on each of the target's
// addresses: those the selector resolved behind a proxy, else those DNS found (or the address of the URL), as the client's own check
// judges them. It fails when the policy refused the connection, or when the request did not get as far as a connection.
func (c conn) address() (Stage, bool) {
	p := c.p
	st := Stage{Name: StageAddress, State: StagePassed, Duration: p.policyDur}
	if p.target != nil {
		u := *p.target
		u.RawQuery, u.Fragment = "", ""
		st.Facts = append(st.Facts, Fact{Name: "url", Value: c.t.redact(u.String())})
	}
	st.Facts = append(st.Facts, c.t.addressFacts...)
	verdicts := p.verdicts
	if p.proxy == nil && c.t.rt != nil && c.t.rt.check != nil {
		verdicts = nil
		addrs := p.dnsAddrs
		if a, err := netip.ParseAddr(c.host()); err == nil {
			addrs = []netip.Addr{a}
		}
		for _, a := range addrs {
			verdicts = append(verdicts, verdict{addr: a, err: c.t.rt.check(a)})
		}
	}
	var allowed, refused []string
	var denied error
	for _, v := range verdicts {
		if v.err != nil {
			refused = append(refused, v.err.Error())
			denied = v.err
		} else {
			allowed = append(allowed, v.addr.String())
		}
	}
	switch {
	case c.t.rt != nil && c.t.rt.check == nil:
		st.Facts = append(st.Facts, Fact{Name: "policy", Value: "none"})
	default:
		if len(allowed) > 0 {
			st.Facts = append(st.Facts, Fact{Name: "allowed", Value: listed(allowed)})
		}
		if len(refused) > 0 {
			st.Facts = append(st.Facts, Fact{Name: "refused", Value: strings.Join(refused, "; ")})
		}
	}
	proxy := "none"
	if p.proxy != nil {
		proxy = p.proxy.Host
	}
	st.Facts = append(st.Facts, Fact{Name: "proxy", Value: proxy})
	if p.proxyName != "" && p.proxy != nil {
		st.Facts = append(st.Facts, Fact{Name: "proxyName", Value: p.proxyName})
	}
	connected := false
	for _, d := range p.dialed {
		if d.err == nil {
			connected = true
		} else if errors.Is(d.err, ErrEgressDenied) && denied == nil {
			denied = d.err
		}
	}
	switch {
	case errors.Is(c.err, ErrEgressDenied) || (denied != nil && !connected && c.err != nil):
		st.Reason = ReasonEgressDenied
		if denied != nil {
			st.Detail = denied.Error()
		} else {
			st.Detail = c.err.Error()
		}
		return st, false
	case p.dnsStart.IsZero() && len(p.dialed) == 0 && !p.gotConn && c.err != nil:
		st.Reason, st.Detail = c.t.reasonOf(c.err, c.bound)
		if st.Reason == ReasonRequestFailed && !timeOut(c.err) {
			st.Reason = ReasonClientUnavailable
		}
		return st, false
	}
	return st, true
}

// dns is the lookup of the name the client dialled: the target's, or the proxy's, which resolves the target itself.
func (c conn) dns() (Stage, bool) {
	p := c.p
	st := Stage{Name: StageDNS, State: StagePassed}
	if p.dnsStart.IsZero() {
		name := c.host()
		if p.proxy != nil {
			name = p.proxy.Hostname()
		}
		st.State, st.Reason, st.Detail = StageSkipped, ReasonIPAddress, name+" is an address: nothing to resolve"
		st.Facts = []Fact{{Name: "name", Value: name}}
		if p.proxy != nil && name != c.host() {
			st.Facts = append(st.Facts, Fact{Name: "resolvedByProxy", Value: c.host()})
		}
		return st, true
	}
	st.Facts = []Fact{{Name: "name", Value: p.dnsHost}}
	if p.proxy != nil {
		st.Facts = append(st.Facts, Fact{Name: "resolvedByProxy", Value: c.host()})
	}
	if p.dnsDone.IsZero() {
		st.Duration = time.Since(p.dnsStart)
		st.Reason, st.Detail = ReasonResolverTimeout, "the resolver did not answer within "+c.bound.String()
		return st, false
	}
	st.Duration = p.dnsDone.Sub(p.dnsStart)
	if p.dnsErr != nil {
		st.Reason, st.Detail = c.t.reasonOf(p.dnsErr, c.bound)
		return st, false
	}
	shown := make([]string, 0, len(p.dnsAddrs))
	for _, a := range p.dnsAddrs {
		shown = append(shown, a.String())
	}
	st.Facts = append(st.Facts, Fact{Name: "addresses", Value: listed(shown)})
	return st, true
}

// tcp is the connection that answered (the proxy's, with its answer to CONNECT), and the attempts that failed before it.
func (c conn) tcp() (Stage, bool) {
	p := c.p
	st := Stage{Name: StageTCP, State: StagePassed}
	if !p.connStart.IsZero() {
		end := p.connDone
		if end.IsZero() {
			end = time.Now()
		}
		st.Duration = end.Sub(p.connStart)
	}
	var failed []string
	var last error
	answered := ""
	for _, d := range p.dialed {
		if d.err == nil {
			answered = d.addr
			continue
		}
		failed = append(failed, d.addr+" "+lastPart(d.err))
		last = d.err
	}
	if answered != "" {
		st.Facts = append(st.Facts, Fact{Name: "address", Value: answered})
	}
	if len(failed) > 0 {
		st.Facts = append(st.Facts, Fact{Name: "failedFirst", Value: strings.Join(failed, "; ")})
	}
	if p.connect != "" {
		st.Facts = append(st.Facts, Fact{Name: "proxyConnect", Value: p.connect})
	}
	switch {
	case answered == "" && last != nil:
		st.Reason, st.Detail = c.t.reasonOf(last, c.bound)
		if st.Reason == ReasonRequestFailed {
			st.Reason = ReasonConnectFailed
		}
		return st, false
	case answered == "":
		st.Reason, st.Detail = ReasonTimeout, "no connection within "+c.bound.String()
		if c.err != nil && !timeOut(c.err) {
			st.Reason, st.Detail = c.t.reasonOf(c.err, c.bound)
		}
		return st, false
	case p.connect != "" && !p.connectOK:
		st.Reason, st.Detail = ReasonProxyRefused, "the proxy "+p.proxy.Host+" answered "+p.connect+" to CONNECT"
		return st, false
	case c.unanswered():
		_, detail := c.t.reasonOf(c.err, c.bound)
		st.Reason, st.Detail = ReasonProxyRefused, "the proxy "+p.proxy.Host+" ended the connection before it answered CONNECT: "+detail
		return st, false
	}
	return st, true
}

// unanswered reports that the outbound proxy ended a connection that stood without an answer to CONNECT: one that insists on a client
// certificate, which Quader never gives a proxy, does so after the handshake with TLS 1.3. A handshake with the proxy that failed is
// the stage TLS's.
func (c conn) unanswered() bool {
	p := c.p
	return c.err != nil && p.proxy != nil && p.target != nil && p.target.Scheme == "https" && p.connect == "" && !p.gotConn &&
		p.tlsErr == nil && (p.proxy.Scheme != "https" || p.tlsState != nil) && !c.timedOut()
}

// tls is the handshake with the target: its version, the certificate and the trust store that verified it, a client certificate
// presented; skipped for plain http. Of several handshakes the one that ended last decides, unless the stage passed over an earlier one
// or ran out of time in a later one.
func (c conn) tls() (Stage, bool) {
	p := c.p
	st := Stage{Name: StageTLS, State: StagePassed}
	if p.target != nil && p.target.Scheme == "http" {
		st.State, st.Reason, st.Detail = StageSkipped, ReasonPlainHTTP, "plain http: no TLS"
		return st, true
	}
	if p.tlsBegin.IsZero() {
		if p.gotConn {
			return st, true
		}
		st.Reason, st.Detail = c.t.reasonOf(c.err, c.bound)
		return st, false
	}
	if p.tlsDone.IsZero() || (p.tlsBegin.After(p.tlsDone) && c.timedOut()) {
		st.Duration = time.Since(p.tlsBegin)
		st.Reason, st.Detail = ReasonTimeout, "no handshake within "+c.bound.String()
		return st, false
	}
	st.Duration = p.tlsDone.Sub(p.tlsStart)
	if p.tlsErr != nil && (c.err != nil || p.tlsState == nil) {
		st.Facts = append(st.Facts, certificateFacts(leafOf(p.tlsErr))...)
		st.Facts = append(st.Facts, Fact{Name: "trustStore", Value: c.t.trustStore()})
		st.Reason, st.Detail = c.t.reasonOf(p.tlsErr, c.bound)
		if certificateReason(p.tlsErr) == "" {
			st.Reason = ReasonTLSFailed
		}
		return st, false
	}
	s := p.tlsState
	st.Facts = append(st.Facts, Fact{Name: "version", Value: tls.VersionName(s.Version)})
	if s.NegotiatedProtocol != "" {
		st.Facts = append(st.Facts, Fact{Name: "alpn", Value: s.NegotiatedProtocol})
	}
	if len(s.PeerCertificates) > 0 {
		st.Facts = append(st.Facts, certificateFacts(s.PeerCertificates[0])...)
	}
	if len(s.VerifiedChains) > 0 && len(s.VerifiedChains[0]) > 0 {
		chain := s.VerifiedChains[0]
		st.Facts = append(st.Facts, Fact{Name: "verifiedBy", Value: c.t.verifiedBy(chain[len(chain)-1])})
	}
	if c.t.rt != nil && c.t.rt.withCert {
		v := "not_asked"
		if p.clientCertAsked {
			v = p.clientCert
			if v == "" {
				v = "none"
			}
		}
		st.Facts = append(st.Facts, Fact{Name: "clientCertificate", Value: v})
	}
	return st, true
}

// timedOut reports whether the stage ended at its bound.
func (c conn) timedOut() bool {
	if c.err == nil {
		return false
	}
	reason, _ := c.t.reasonOf(c.err, c.bound)
	return reason == ReasonTimeout
}

// certificateFacts are the names a certificate holds, its issuer and the day it ends.
func certificateFacts(c *x509.Certificate) []Fact {
	if c == nil {
		return nil
	}
	names := append([]string(nil), c.DNSNames...)
	for _, ip := range c.IPAddresses {
		names = append(names, ip.String())
	}
	if len(names) == 0 && c.Subject.CommonName != "" {
		names = []string{c.Subject.CommonName}
	}
	issuer := c.Issuer.CommonName
	if issuer == "" && len(c.Issuer.Organization) > 0 {
		issuer = c.Issuer.Organization[0]
	}
	out := []Fact{{Name: "names", Value: listed(names)}}
	if issuer != "" {
		out = append(out, Fact{Name: "issuer", Value: issuer})
	}
	return append(out, Fact{Name: "notAfter", Value: c.NotAfter.UTC().Format(time.DateOnly)})
}

// trustStore names the store the client verifies with: system for the system roots, then each CA file.
func (t *ConnectionTest) trustStore() string {
	if t.rt == nil || t.rt.trust == nil {
		return "system"
	}
	var parts []string
	if t.rt.trust.SystemRoots() {
		parts = append(parts, "system")
	}
	parts = append(parts, t.rt.trust.CAFiles()...)
	return strings.Join(parts, ", ")
}

// verifiedBy names the part of the store whose root the verified chain ends in: the CA file that holds it, or system.
func (t *ConnectionTest) verifiedBy(root *x509.Certificate) string {
	if t.rt != nil && t.rt.trust != nil {
		if f := t.rt.trust.CAFileOf(root); f != "" {
			return f
		}
	}
	return "system"
}

// maxListed is how many entries a fact lists; more are counted.
const maxListed = 6

func listed(items []string) string {
	if len(items) <= maxListed {
		return strings.Join(items, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(items[:maxListed], ", "), len(items)-maxListed)
}

// lastPart is the last part of a dial error ("connection refused").
func lastPart(err error) string {
	if errors.Is(err, ErrEgressDenied) {
		var e *EgressDeniedError
		if errors.As(err, &e) {
			return "refused by the address policy (" + e.Rule + ")"
		}
	}
	s := err.Error()
	if i := strings.LastIndex(s, ": "); i >= 0 {
		s = s[i+2:]
	}
	return s
}
