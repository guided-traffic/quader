package upstream

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The codes of Classify, stable like the other codes of the API (R-ARCH-025).
const (
	CodeDNSError          = "dns_error"
	CodeConnectionRefused = "connection_refused"
	// CodeConnectTimeout is a connection that was not established within connectTimeoutMs (Q-REPO-499); CodeTimeout is every
	// other timeout: the TLS handshake, the response headers, a deadline that ends the request after its connection.
	CodeConnectTimeout    = "connect_timeout"
	CodeTimeout           = "timeout"
	CodeTLSUntrusted      = "tls_untrusted"
	CodeTooManyRedirects  = "too_many_redirects"
	CodeInsecureRedirect  = "insecure_redirect"
	CodeRequestFailed     = "request_failed"
	CodeEgressDenied      = errs.CodeEgressDenied
	CodeSourceNetwork     = errs.CodeSourceNetworkUnavailable
	CodeSecretUnavailable = errs.CodeUpstreamSecretUnavailable
	CodeForeignHostDenied = errs.CodeForeignHostDenied
	// CodeTLSFailed is an upstream that ended the TLS handshake with an alert: one that requires a client certificate the repository
	// does not present, or refuses the one it presents (R-REPO-034).
	CodeTLSFailed = errs.CodeUpstreamTLSFailed
)

const (
	maxProbeBody = 64 << 10
	// signatureBound bounds the stage Signature: the format's verification of an answer it reads in full.
	signatureBound = 10 * time.Second
	probeSlack     = 5 * time.Second
	// probeRequests is how many times the time of one request a stage that asks several files has: each request has its own.
	probeRequests   = 4
	probeFlightRole = "probe"
	// probeWorkStep is the step in which a test charges what it holds to the replica's memory guard (workmem.Meter).
	probeWorkStep = 256 << 10
)

// Classify names the reason a request to an upstream failed, as the stable code
// the engine maps to its answers. It does not
// decide what counts toward the circuit (R-REPO-029). A nil error has no code.
func Classify(err error) string {
	var (
		dns    *net.DNSError
		unk    x509.UnknownAuthorityError
		host   x509.HostnameError
		inval  x509.CertificateInvalidError
		verify *tls.CertificateVerificationError
		ne     net.Error
	)
	_, alerted := outbound.RemoteAlert(err)
	switch {
	case err == nil:
		return ""
	case errors.Is(err, outbound.ErrEgressDenied):
		return CodeEgressDenied
	case errors.Is(err, outbound.ErrSourceNetworkUnavailable):
		return CodeSourceNetwork
	case errors.Is(err, outbound.ErrTooManyRedirects):
		return CodeTooManyRedirects
	case errors.Is(err, outbound.ErrInsecureRedirect):
		return CodeInsecureRedirect
	case errors.Is(err, outbound.ErrForeignRedirect):
		return CodeForeignHostDenied
	case hasCode(err, errs.CodeUpstreamSecretUnavailable):
		return CodeSecretUnavailable
	case errors.As(err, &dns):
		return CodeDNSError
	case errors.As(err, &verify), errors.As(err, &unk), errors.As(err, &host), errors.As(err, &inval):
		return CodeTLSUntrusted
	case alerted:
		return CodeTLSFailed
	case errors.Is(err, syscall.ECONNREFUSED):
		return CodeConnectionRefused
	case connectTimeout(err):
		return CodeConnectTimeout
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return CodeTimeout
	}
	return CodeRequestFailed
}

// connectTimeout reports a dial that timed out, to the upstream or to the outbound proxy (whose *net.OpError "proxyconnect"
// wraps the dial's).
func connectTimeout(err error) bool {
	for {
		var op *net.OpError
		if !errors.As(err, &op) {
			return false
		}
		if op.Op == "dial" {
			return op.Timeout()
		}
		err = op.Err
	}
}

func hasCode(err error, code string) bool {
	e, ok := errs.As(err)
	return ok && e.Code == code
}

// The upstream test's own stages after the connection's (R-REPO-024, api-and-ui.md R-UI-288): HTTP, the probe's answer; Credential,
// how the repository's credential was carried and what the upstream or its token service said of it (R-REPO-064); Format, what the
// format reads in the probe's answer (ADR-329); Signature, only for a format that verifies what its remote fetches with keys of its
// settings, whether those keys verify the probe's answer (Q-ARCH-1335, formats/alpine.md R-APK-017).
const (
	StageHTTP       = "http"
	StageCredential = "credential"
	StageFormat     = "format"
	StageSignature  = "signature"
)

// The reasons of the upstream test, beside outbound's and the formats' hint codes (ADR-329), which fail the stage Format by their
// own code. A reason of the stage Address is a probe that never left this replica.
const (
	ReasonOffline                = "offline"
	ReasonSecretUnavailable      = errs.CodeUpstreamSecretUnavailable
	ReasonUpstreamServerError    = "upstream_server_error"
	ReasonTooManyRedirects       = errs.CodeTooManyRedirects
	ReasonInsecureRedirect       = errs.CodeInsecureRedirect
	ReasonForeignRedirect        = "foreign_redirect"
	ReasonLoginRequired          = "login_required"
	ReasonCredentialRefused      = "credential_refused"  //nolint:gosec // G101: the name of a reason, not a credential
	ReasonCredentialWithheld     = "credential_withheld" //nolint:gosec // G101: the name of a reason, not a credential
	ReasonTokenServiceInvalid    = "token_service_invalid"
	ReasonTokenServiceNotAllowed = "token_service_not_allowed"
	ReasonTokenServiceInsecure   = "token_service_insecure"
	ReasonTokenServiceFailed     = "token_service_failed"
	ReasonProbeNotFound          = "probe_not_found"
	ReasonProbeError             = "probe_error"
	ReasonResponseTooLarge       = "response_too_large"
	// ReasonServerBusy is a replica without room in its memory for what the test reads (ADR-939): Quader's own refusal.
	ReasonServerBusy = errs.CodeServerBusy
	// ReasonNothingSigned skips the stage Signature of a test that asked the upstream's address, no file it signs (Q-DEB-1321).
	ReasonNothingSigned = "nothing_signed_asked"
	// ReasonHostNotAllowed is an address a format's stage asks on a host the repository may not reach (Q-ARCH-33800): the code every fetch
	// of the remote from there fails with.
	ReasonHostNotAllowed = errs.CodeForeignHostDenied
)

// TestSaved tests a saved remote repository in stages: the same client, egress rules, proxy, client certificate, credentials and
// source network a real fetch uses (R-REPO-024), on a fresh connection. It never reads or writes the circuit state. path is the file
// the probe asks in place of the format's probe resource, "" for none (Q-REPO-546). Each stage goes to progress as it is decided.
func (c *Clients) TestSaved(ctx context.Context, r repository.Repository, s repository.RemoteSettings, path string, progress outbound.Progress) outbound.TestResult {
	stages := c.testStages(r.Format)
	if reason, detail, off := c.offline(s); off {
		return c.refused(s, stages, reason, detail, progress)
	}
	cl, err := c.For(ctx, r, s)
	if err != nil {
		return c.refusedBuild(s, stages, err, progress)
	}
	return c.probe(ctx, cl, probeOf{format: r.Format, file: path, settings: memberOf(r.Config, r.Format)}, progress)
}

// TestUnsaved tests a section that is not saved in stages. The inline secret is used for this test and dropped with the client.
func (c *Clients) TestUnsaved(ctx context.Context, p repository.UnsavedProbe, progress outbound.Progress) outbound.TestResult {
	stages := c.testStages(p.Format)
	if reason, detail, off := c.offline(p.Settings); off {
		return c.refused(p.Settings, stages, reason, detail, progress)
	}
	cl, err := c.ephemeral("upstream-test", p.Format, p.Settings, p.Password, p.Headers)
	if err != nil {
		return c.refusedBuild(p.Settings, stages, err, progress)
	}
	defer cl.Close()
	return c.probe(ctx, cl, probeOf{format: p.Format, file: p.Path, settings: p.FormatSettings}, progress)
}

// offline says why no probe is sent for a repository whose upstream traffic is stopped: the mode offline of the repository or the
// global offline mode, by the configuration or the runtime switch (R-REPO-030, R-REPO-031). The probe is upstream traffic.
func (c *Clients) offline(s repository.RemoteSettings) (reason, detail string, off bool) {
	switch {
	case c.o.Proxy.GlobalOffline:
		return ReasonOffline, "proxy.global_offline is on: no remote repository contacts its upstream", true
	case c.o.Offline != nil && c.o.Offline():
		return ReasonOffline, "the global offline mode is on: no remote repository contacts its upstream", true
	case s.Availability.Mode == repository.AvailabilityOffline:
		return ReasonOffline, "the repository is offline: set availability.mode to online to test the upstream", true
	}
	return "", "", false
}

// refusedBuild is the test of a client that could not be built: a credential that cannot be unsealed or resolved on this replica, a
// repository whose configuration changed since the test read it (Q-REPO-8400), or an address that is no URL. The error's text is not shown: it may hold the URL with its user information.
func (c *Clients) refusedBuild(s repository.RemoteSettings, stages []string, err error, progress outbound.Progress) outbound.TestResult {
	if hasCode(err, errs.CodeUpstreamSecretUnavailable) {
		return c.refused(s, stages, ReasonSecretUnavailable, "the credential of the repository cannot be unsealed or resolved on this replica", progress)
	}
	if errors.Is(err, ErrVersionNotStored) {
		return c.refused(s, stages, outbound.ReasonRequestFailed, "the repository was changed while the test started; start it again", progress)
	}
	return c.refused(s, stages, outbound.ReasonRequestFailed, "the upstream URL cannot be used", progress)
}

// refused is a test whose stage Address fails before any request: nothing is sent.
func (c *Clients) refused(s repository.RemoteSettings, stages []string, reason, detail string, progress outbound.Progress) outbound.TestResult {
	t := outbound.NewConnectionTest(c.o.Factory.Client(outbound.PurposeRemote), stages, outbound.WithProgress(progress))
	defer t.Close()
	if u, err := url.Parse(s.URL); err == nil && u.Host != "" {
		t.AddressFacts(outbound.Fact{Name: "url", Value: addressOf(u)})
	}
	t.AddressFacts(settingsFacts(s)...)
	t.RefuseAddress(reason, detail)
	return t.Result()
}

// testStages are the upstream test's stages after the connection's for a format: Signature for a format that verifies its upstream's
// answer with keys of its settings, then the format's own stages (Q-ARCH-1462).
func (c *Clients) testStages(format string) []string {
	out := []string{StageHTTP, StageCredential, StageFormat}
	e, ok := c.cat.Lookup(format)
	if !ok {
		return out
	}
	if e.Verify != nil {
		out = append(out, StageSignature)
	}
	// The format's own stages follow (Q-ARCH-1462).
	return append(out, e.Stages...)
}

// memberOf is the format's member of a stored repository document, nil without one.
func memberOf(config []byte, format string) json.RawMessage {
	var doc map[string]json.RawMessage
	if json.Unmarshal(config, &doc) != nil {
		return nil
	}
	return doc[format]
}

// probeOf is what a test asks: the format whose probe it sends, the file asked in place of the format's probe resource ("" for none,
// Q-REPO-546), and the format's member of the repository's settings, which the stage Signature and the format's own stages read.
type probeOf struct {
	format   string
	file     string
	settings json.RawMessage
}

// settingsFacts are what the remote's settings say of its connection, for the stage Address: whether it reaches private addresses
// (R-GENERIC-033), the source network it binds in (R-REPO-024) and the client certificate it presents (R-REPO-034). The outbound proxy
// it takes (R-REPO-037) and the address policy's verdict are the recorder's.
func settingsFacts(s repository.RemoteSettings) []outbound.Fact {
	var out []outbound.Fact
	if s.PrivateAddresses != nil {
		out = append(out, outbound.Fact{Name: "privateAddresses", Value: yesNo(*s.PrivateAddresses)})
	}
	if s.SourceNetwork != nil {
		out = append(out, outbound.Fact{Name: "sourceNetwork", Value: s.SourceNetwork.String()})
	}
	if s.ClientCertificate != nil {
		out = append(out, outbound.Fact{Name: "clientCertificateName", Value: *s.ClientCertificate})
	}
	return out
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// probeURL is the probe resource of a format below the upstream URL: its probe
// path, or the URL itself. For the format that declares the registry root the probe
// resource is at the root of the host: the path of the URL is a namespace prefix of
// image names there (R-OCI-021), not a base of the API, and the version check is
// /v2/ (Q-REPO-281). A probe path with a query sends that query in place of the URL's,
// as the format's own requests of that resource do (formats/vsx.md Q-VSX-109).
func probeURL(base *url.URL, probePath string, registryRoot bool) *url.URL {
	u := *base
	if probePath == "" {
		return &u
	}
	if p, query, ok := strings.Cut(probePath, "?"); ok {
		probePath, u.RawQuery = p, query
	}
	if registryRoot {
		u.Path = "/" + strings.TrimPrefix(probePath, "/")
	} else {
		u.Path = strings.TrimSuffix(u.Path, "/") + "/" + strings.TrimPrefix(probePath, "/")
	}
	u.RawPath = ""
	return &u
}

// probeCheck carries what one stage of an upstream test learns to the next.
type probeCheck struct {
	t      *outbound.ConnectionTest
	cl     *Client
	target *url.URL
	asked  string // the target as the test names it (addressOf)
	sent   bool   // the probe carried the repository's credential
	// The format's reading of the probe (catalog.Entry).
	probePath          string
	file               string
	challengeReachable bool
	hint               func(catalog.ProbeAnswer) (catalog.ProbeHint, bool)
	facts              func(catalog.ProbeAnswer) []catalog.ProbeFact
	verify             func(catalog.ProbeAnswer, json.RawMessage) catalog.ProbeVerdict
	verifyBytes        int64
	signatureSuffix    string // the detached signature beside the probe's file the stage Signature also asks (Q-ARCH-1339)
	keySuffix          string // the key file beside it the stage asks where wantsKey says so (Q-REPO-678)
	wantsKey           func(catalog.ProbeAnswer, json.RawMessage) bool
	member             string // the format's member of the repository document, the only one an offer may name
	settings           json.RawMessage
	fallback           string             // the path asked when the probe path answers 404 or 410 (Q-ARCH-1462), "" for none
	candidates         []string           // the files asked in order in place of the one probe path (catalog.Entry.ProbePaths), nil for none
	tried              []catalog.ProbeTry // those asked, the last the one that answered
	signedFile         string             // the file beside the probe's file, with its signature within, asked when that one does (Q-DEB-76160), "" for none
	inline             bool               // the probe's answer is signedFile's
	stages             []string
	stageBytes         int64
	stage              func(context.Context, string, catalog.ProbeRun) catalog.ProbeVerdict
	carry              any // what the format's last stage handed on

	// The probe's answer, read by the stages after HTTP.
	status     int
	statusLine string
	header     http.Header
	body       []byte
	cut        bool
	whole      []byte         // the body up to verifyBytes or stageBytes, for the stage Signature and the format's own stages
	wholeLen   int            // the body's bytes read, up to one past the larger bound
	reached    string         // the address the answer came from after a redirect, "" for none
	work       *workmem.Meter // what the test holds of the body, until it ends
	exchange   *outbound.Exchange
	challenged bool // the answer's Bearer challenge led to the registry's token service, whose stage judged the credential
}

// probe runs the stages of a test on a fresh pool of the client's own outbound client, which puts the repository's credential on
// the hosts the hop policy names (R-REPO-033). file is a file below the URL that the probe asks in place of the format's probe
// resource (a format without package names, Q-REPO-546), "" for none.
func (c *Clients) probe(ctx context.Context, cl *Client, q probeOf, progress outbound.Progress) outbound.TestResult {
	t := outbound.NewConnectionTest(cl.base, c.testStages(q.format), outbound.WithProgress(progress), outbound.WithSecrets(encodedForms(cl.credentialValues())...))
	defer t.Close()
	s := cl.settings
	t.AddressFacts(settingsFacts(s)...)
	file := q.file
	pc := &probeCheck{t: t, cl: cl, target: cl.origin, file: file, settings: q.settings, work: workmem.NewMeter(ctx, probeWorkStep)}
	defer pc.work.Release()
	var registryRoot bool
	if e, ok := c.cat.Lookup(q.format); ok {
		// The file the settings name, a preset's probe path where the format's is not on that registry (Q-MVN-33), or the format's.
		pc.probePath, pc.challengeReachable, registryRoot, pc.hint = e.ProbePathOf(s.URL, q.settings), e.ProbeChallengeReachable, e.RegistryRoot, e.Hint
		pc.verify, pc.verifyBytes, pc.signatureSuffix, pc.facts = e.Verify, e.VerifyBodyBytes, e.VerifySignatureSuffix, e.ProbeFacts
		pc.keySuffix, pc.wantsKey, pc.member, pc.signedFile = e.VerifyKeySuffix, e.VerifyWantsKey, "/"+q.format+"/", e.ProbeSignedFile
		pc.stages, pc.stageBytes, pc.stage = e.Stages, e.StageBodyBytes, e.Stage
		// A preset's own probe path is the only one asked of that registry.
		if pc.probePath == e.ProbePath {
			pc.fallback = e.ProbeFallbackPath
		}
		if e.ProbePaths != nil && file == "" {
			if paths := e.ProbePaths(s.URL, q.settings); len(paths) > 0 {
				pc.probePath, pc.fallback, pc.candidates = paths[0], "", paths
			}
		}
	}
	pc.target = probeURL(cl.origin, pc.probePath, registryRoot)
	if file != "" {
		u, err := upstreamurl.Path(cl.origin, file)
		if err != nil {
			t.AddressFacts(outbound.Fact{Name: "url", Value: addressOf(cl.origin)})
			t.RefuseAddress(outbound.ReasonRequestFailed, "the file to try cannot be sent to the upstream")
			return t.Result()
		}
		pc.target, pc.fallback = u, ""
	}
	pc.asked = addressOf(pc.target)
	// The guard of the fetches (client.go) fails a request whose credential cannot be resolved; the test's client has none, so it
	// asks once here, and sends nothing without the credential.
	if err := cl.cred.check(cl.key); err != nil {
		t.AddressFacts(outbound.Fact{Name: "url", Value: pc.asked})
		t.RefuseAddress(ReasonSecretUnavailable, "the credential of the repository cannot be unsealed or resolved on this replica")
		return t.Result()
	}
	// The hop policy puts the repository's credential on the request to the upstream's origin (R-REPO-033).
	pc.sent = cl.cred.headers().Get("Authorization") != ""
	bound := time.Duration(s.ConnectTimeoutMs+s.ReadTimeoutMs)*time.Millisecond + probeSlack
	t.RunEach(ctx, StageHTTP, bound, probeRequests*bound, pc.http)
	t.Run(ctx, StageCredential, bound, pc.credential)
	t.Run(ctx, StageFormat, time.Second, pc.format)
	if pc.verify != nil {
		t.Run(ctx, StageSignature, signatureBound, pc.signature)
	}
	for _, name := range pc.stages {
		t.RunEach(ctx, name, bound, probeRequests*bound, func(ctx context.Context, st *outbound.Step) error { return pc.own(ctx, st, name) })
	}
	return t.Result()
}

// http sends the probe: any answer passes but a server's error (5xx). With a source network the address the replica bound is a fact
// of the stage Address.
func (p *probeCheck) http(ctx context.Context, s *outbound.Step) error {
	ctx = outbound.WithCall(ctx, outbound.Call{Repo: p.cl.key, FlightRole: probeFlightRole})
	var local atomic.Pointer[string]
	if p.cl.settings.SourceNetwork != nil {
		ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(i httptrace.GotConnInfo) {
			if a, ok := i.Conn.LocalAddr().(*net.TCPAddr); ok {
				ip := a.IP.String()
				local.Store(&ip)
			}
		}})
	}
	whole := max(p.verifyBytes, p.stageBytes)
	resp, body, err := p.answer(ctx, s, local.Load, max(maxProbeBody, whole)+1) //nolint:bodyclose // answer closes the body
	if err != nil {
		return noRoom(err)
	}
	p.cut = len(body) > maxProbeBody
	p.body = body[:min(len(body), maxProbeBody)]
	p.wholeLen = len(body)
	p.whole = body[:min(int64(len(body)), whole)]
	if u := resp.Request.URL; u.String() != p.target.String() {
		p.reached = addressOf(u)
	}
	p.status, p.statusLine, p.header = resp.StatusCode, resp.Status, resp.Header
	s.Fact("protocol", resp.Proto)
	if v := resp.Header.Get("Server"); v != "" {
		s.Fact("server", v)
	}
	if resp.StatusCode >= http.StatusInternalServerError {
		return outbound.Failed(ReasonUpstreamServerError, "GET "+p.asked+" answered "+resp.Status)
	}
	return nil
}

// answer sends the probe and reads at most limit bytes of its answer's body, which is closed when it returns. Of a format's candidates the
// first that answers is the probe's: one that is not there or is refused goes on to the next, and its body is not read, but for the first
// one's start, which is the answer where no candidate has one.
func (p *probeCheck) answer(ctx context.Context, s *outbound.Step, local func() *string, limit int64) (resp *http.Response, body []byte, err error) {
	read := func(limit int64) (*http.Response, []byte, error) {
		defer func() { _ = resp.Body.Close() }()
		b, err := readProbe(resp.Body, limit, p.work.Add)
		return resp, b, err
	}
	if len(p.candidates) == 0 {
		if resp, err = p.send(ctx, s, local); err != nil {
			return nil, nil, err
		}
		if absent(resp) && p.other() {
			_ = resp.Body.Close()
			if resp, err = p.send(ctx, s, local); err != nil {
				return nil, nil, err
			}
		}
		return read(limit)
	}
	var first *http.Response
	restore := func() {}
	for i, path := range p.candidates {
		p.aim(path)
		if resp, err = p.send(ctx, s, local); err != nil {
			return nil, nil, err
		}
		refused := errs.ForbidsPath(resp.StatusCode, resp.Header)
		p.tried = append(p.tried, catalog.ProbeTry{Path: path, Status: resp.StatusCode, Refused: refused})
		if !absent(resp) && !refused {
			return read(limit)
		}
		if i > 0 {
			_ = resp.Body.Close()
			continue
		}
		if first, body, err = read(maxProbeBody + 1); err != nil {
			return nil, nil, err
		}
		restore = outbound.KeepExchange(ctx)
	}
	restore()
	p.aim(p.candidates[0])
	return first, body, nil
}

// aim turns the probe to a file below the upstream URL.
func (p *probeCheck) aim(path string) {
	p.target, p.probePath = probeURL(p.cl.origin, path, false), path
	p.asked = addressOf(p.target)
}

// absent reports an answer that says nothing is at the address asked.
func absent(resp *http.Response) bool {
	return resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone
}

// other turns the probe to the document the format's clients read where the one asked is missing, and reports whether there is one: the
// second probe path (Q-ARCH-1462), or the file beside the one asked that carries its signature within (Q-DEB-76160). The address itself has
// no file beside it.
func (p *probeCheck) other() bool {
	switch {
	case p.fallback != "":
		p.aim(p.fallback)
	case p.signedFile != "" && !p.bare():
		u := *p.target
		u.Path, u.RawPath = p.signedFileBeside(u.Path), ""
		p.target, p.inline = &u, true
		if p.file != "" {
			p.file = p.signedFileBeside(p.file)
		} else {
			p.probePath = p.signedFileBeside(p.probePath)
		}
	default:
		return false
	}
	p.asked = addressOf(p.target)
	return true
}

// bare reports a test that asked the upstream's address itself: neither the format, its preset or the settings name a file, nor the person.
func (p *probeCheck) bare() bool { return p.probePath == "" && p.file == "" }

// readProbe reads at most limit bytes of an answer's body; a body that breaks off is what came of it. Its first buffer holds what every
// test reads (maxProbeBody and the byte past it), part of what an admitted request is charged already; each larger one is charged before
// it is made. An error is the charge's.
func readProbe(r io.Reader, limit int64, charge func(int64) error) ([]byte, error) {
	buf := make([]byte, 0, min(limit, maxProbeBody+1))
	for {
		if len(buf) == cap(buf) {
			if int64(len(buf)) == limit {
				return buf, nil
			}
			room := min(2*int64(cap(buf)), limit)
			if err := charge(room); err != nil {
				return nil, err
			}
			buf = append(make([]byte, 0, room), buf...)
		}
		n, err := r.Read(buf[len(buf):cap(buf)])
		buf = buf[:len(buf)+n]
		if err != nil {
			return buf, nil //nolint:nilerr // the stages judge what came
		}
	}
}

// noRoom fails a stage for a charge the memory guard refused, by Quader's own reason; the end of the test's time or of its request is worded
// by the test.
func noRoom(err error) error {
	if e, ok := errs.As(err); ok && e.Code == errs.CodeServerBusy {
		return outbound.Failed(ReasonServerBusy, e.Detail)
	}
	return err
}

// send asks the probe's target and names the request and its status on the stage; with a source network the address the replica bound
// is a fact of the stage Address.
func (p *probeCheck) send(ctx context.Context, s *outbound.Step, local func() *string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.target.String(), nil)
	if err != nil {
		return nil, outbound.Failed(outbound.ReasonRequestFailed, "the probe request cannot be built from the upstream URL")
	}
	resp, err := p.t.Client().Do(req) //nolint:gosec // G704: the upstream an administrator tests; the client checks every address against the egress policy (R-REPO-038)
	if a := local(); a != nil {
		p.t.AddressFacts(outbound.Fact{Name: "sourceAddress", Value: *a})
	}
	if err != nil {
		return nil, redirectFailure(err)
	}
	s.Fact("request", "GET "+p.asked)
	s.Fact("status", resp.Status)
	return resp, nil
}

// redirectFailure names a refused redirect of the probe; any other error is the connection's or the time's, which the recorder words.
func redirectFailure(err error) error {
	switch {
	case errors.Is(err, outbound.ErrTooManyRedirects):
		return outbound.Failed(ReasonTooManyRedirects, "the upstream redirected more often than proxy.max_redirects allows")
	case errors.Is(err, outbound.ErrInsecureRedirect):
		return outbound.Failed(ReasonInsecureRedirect, "the upstream redirected from https to http, which Quader refuses")
	case errors.Is(err, outbound.ErrForeignRedirect):
		at := "a host"
		if t := (*RefusedTarget)(nil); errors.As(err, &t) {
			at = "the host " + t.Host() + ","
		}
		return outbound.Failed(ReasonForeignRedirect, "the upstream redirected to "+at+" the repository may not reach")
	}
	return err
}

// credential says how the probe carried the credential and judges the answer: the 401 of a registry's Bearer challenge is the login
// at its token service (R-REPO-064); any other 401 or 403 refuses the credential sent, or asks for one.
func (p *probeCheck) credential(ctx context.Context, s *outbound.Step) error {
	p.exchange = p.t.Exchange()
	s.Answer(p.exchange)
	mode := repository.AuthNone
	if p.sent {
		mode = p.cl.settings.AuthMode
	}
	s.Fact("credential", mode)
	if p.status == http.StatusUnauthorized && p.challengeReachable && p.cl.settings.AuthMode != repository.AuthBearer {
		if realm, service, ok := bearerParams(p.header); ok {
			// A registry's 401 with a Bearer challenge asks for the token handshake: the credential is judged by the token service the
			// challenge names. A repository with authMode bearer runs no handshake and sends its stored token as it is: the same answer
			// says the registry refused that token.
			p.challenged = true
			return p.tokenLogin(ctx, s, realm, service)
		}
	}
	if p.status == http.StatusUnauthorized || p.status == http.StatusForbidden {
		if p.sent {
			return outbound.Failed(ReasonCredentialRefused, "GET "+p.asked+" answered "+p.statusLine+" to the credential sent")
		}
		return outbound.Failed(ReasonLoginRequired, "GET "+p.asked+" answered "+p.statusLine+", and the repository has no credential")
	}
	return nil
}

// tokenLogin is the login of R-REPO-064 for a Bearer challenge: it names the token service, refuses one the repository may not reach
// and asks nothing there, and asks an allowed one once without a scope, as a client's login does, when the repository has a Basic
// credential and the token service's host receives it. Without a credential the login is not asked, and the stage passes: the
// registry works, and whether it lets one in without an account is not tested.
func (p *probeCheck) tokenLogin(ctx context.Context, s *outbound.Step, realm, service string) error {
	u, err := url.Parse(realm)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return outbound.Failed(ReasonTokenServiceInvalid, "the registry names a token service that is no URL")
	}
	host := strings.ToLower(u.Hostname())
	s.Fact("tokenService", host)
	s.Fact("realm", addressOf(u))
	if service != "" {
		s.Fact("service", service)
	}
	if err := p.cl.Allowed(u); err != nil {
		s.Fact("tokenServiceAllowed", "no")
		if e, ok := errs.As(err); ok && e.Code == errs.CodeInsecureRedirect {
			return outbound.Failed(ReasonTokenServiceInsecure, "the registry's token service on "+host+" is reached over plain http, which an https upstream never is")
		}
		return outbound.Failed(ReasonTokenServiceNotAllowed, "the registry's token service is on "+host+
			", which is neither the upstream nor one of the repository's further hosts; Quader did not ask it")
	}
	s.Fact("tokenServiceAllowed", "yes")
	if x := p.cl.extraHostOf(u); x != nil {
		s.Fact("extraHost", *x)
	}
	receives := p.cl.CredentialHost(u)
	s.Fact("receivesCredential", yesNo(receives))
	switch {
	case !p.sent:
		return nil
	case !receives:
		return outbound.Failed(ReasonCredentialWithheld, "the token service on "+host+" does not receive the repository's credential: the registry is used without it")
	case p.cl.settings.AuthMode != repository.AuthBasic:
		return nil
	}
	q := u.Query()
	if service != "" {
		q.Set("service", service)
	}
	u.RawQuery, u.Fragment = q.Encode(), ""
	ctx = outbound.WithCredentialsOnTheFirstHopOnly(outbound.WithCall(ctx, outbound.Call{Repo: p.cl.key, FlightRole: probeFlightRole}))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return outbound.Failed(outbound.ReasonRequestFailed, "the request to the token service cannot be built")
	}
	resp, err := p.t.Client().Do(req) //nolint:gosec // G704: the host was checked with Client.Allowed above and every address is checked against the egress policy (R-REPO-038)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusOK {
		// The answer holds the token: a failure shows the answer's head only.
		s.Conceal()
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxProbeBody+1))
	s.Fact("login", resp.Status)
	verdict, why := tokenVerdict(resp.StatusCode, body, err)
	switch {
	case verdict == nil:
		return outbound.Failed(ReasonTokenServiceFailed, "the token service on "+host+" "+why)
	case !*verdict:
		return outbound.Failed(ReasonCredentialRefused, "the token service on "+host+" refused the credential: "+resp.Status)
	}
	return nil
}

// format names what the probe asked of the format and reads the answer for what it says of the address (ADR-329): a hint of the
// format fails the stage with its code, and so does an answer that found nothing at the probe's address.
func (p *probeCheck) format(_ context.Context, s *outbound.Step) error {
	s.Answer(p.exchange)
	switch {
	case p.file != "":
		s.Fact("file", p.file)
	case p.probePath != "":
		s.Fact("probePath", p.probePath)
	default:
		s.Fact("probePath", "none")
	}
	ct := p.header.Get("Content-Type")
	if ct != "" {
		s.Fact("contentType", ct)
	}
	// A Bearer challenge the stage Credential followed to its token service is the registry's API answering, whatever page it
	// carries: Quay answers /v2/ with 401, the challenge and a text/html body [V-live 2026-12-17]. The hint reads the other answers.
	if p.hint != nil && !p.challenged {
		a := catalog.ProbeAnswer{
			Address: p.asked, Status: p.status, ContentType: ct, Header: p.header, Body: p.body, Cut: p.cut,
			// The host rule of every fetch of the repository (Q-ARCH-1384): an address the answer names is reached as a fill reaches it.
			MayReach: func(u *url.URL) bool { return p.cl.Allowed(u) == nil },
		}
		if h, ok := p.hint(a); ok {
			return outbound.Failed(h.Code, h.Message)
		}
		if p.facts != nil && p.status/100 == 2 {
			for _, f := range p.facts(a) {
				s.Fact(f.Name, f.Value)
			}
		}
	}
	switch {
	case p.challenged || p.status < http.StatusBadRequest:
		return nil
	case p.status == http.StatusNotFound || p.status == http.StatusGone:
		return outbound.Failed(ReasonProbeNotFound, "GET "+p.asked+" answered "+p.statusLine+": the upstream has nothing at this address")
	}
	return outbound.Failed(ReasonProbeError, "GET "+p.asked+" answered "+p.statusLine)
}

// signature judges the probe's whole answer with the format's member of the repository's settings (Q-ARCH-1335): the format's
// verdict passes the stage, or fails it with the format's code. It follows a passed stage Format, so the answer is no error; an answer
// larger than the format reads fails, and so does one that is not 2xx, which holds nothing the format signs. A format whose upstream
// signs the file beside it is handed that answer too (Q-ARCH-1339): its request and status are facts of the stage, and a failure shows
// it as the stage's last request and answer. A file that carries its signature within is handed over alone, also in place of a file whose
// detached signature is missing (Q-DEB-76160).
func (p *probeCheck) signature(ctx context.Context, s *outbound.Step) error {
	s.Answer(p.exchange)
	// The address itself is no file its upstream signs in a file beside it: the format judges the settings alone, and there is no
	// signature to verify (Q-DEB-1321).
	bare := p.signatureSuffix != "" && p.bare()
	switch {
	case bare:
	case p.status < http.StatusOK || p.status >= http.StatusMultipleChoices:
		return outbound.Failed(ReasonProbeError, "GET "+p.asked+" answered "+p.statusLine+", which holds nothing to verify")
	case int64(p.wholeLen) > p.verifyBytes:
		return p.tooLarge(p.asked)
	}
	a := catalog.ProbeAnswer{Address: p.asked, Status: p.status, ContentType: p.header.Get("Content-Type")}
	if !bare {
		a.Body = p.whole[:min(int64(len(p.whole)), p.verifyBytes)]
	}
	if p.signatureSuffix != "" && !bare && !p.inline {
		if err := p.signedBeside(ctx, s, &a); err != nil {
			return err
		}
	}
	if p.keySuffix != "" && a.Signature != nil && p.wantsKey(a, p.settings) {
		key, err := p.beside(ctx, s, p.target.Path+p.keySuffix, "the key file", maxProbeBody)
		if err != nil {
			return err
		}
		a.Key = key
	}
	work := workmem.NewMeter(ctx, probeWorkStep)
	defer work.Release()
	a.Charge = work.Add
	v := p.verify(a, p.settings)
	if err := work.Err(); err != nil {
		return noRoom(err)
	}
	for _, f := range v.Facts {
		s.Fact(f.Name, f.Value)
	}
	p.offer(s, v.Offer)
	switch {
	case v.Code != "":
		return outbound.Failed(v.Code, v.Message)
	case bare:
		s.Skip(ReasonNothingSigned, "GET "+p.asked+" asks the upstream's address and no file it signs, so there is no signature to verify")
	}
	return nil
}

// offer puts the value a verdict of the format offers for a setting of its member into the stage; nil offers none.
func (p *probeCheck) offer(s *outbound.Step, o *catalog.ProbeOffer) {
	if o == nil || !strings.HasPrefix(o.Setting, p.member) {
		return
	}
	offer := outbound.Offer{Setting: o.Setting, Value: o.Value, Values: o.Values}
	for _, f := range o.Facts {
		offer.Facts = append(offer.Facts, outbound.Fact{Name: f.Name, Value: f.Value})
	}
	s.Offer(offer)
}

// signedBeside gives the answer a of the probe's file its detached signature. Where the upstream has none and the format names a file that
// carries its signature within, and the upstream has that one, a becomes that file's answer: a fetch reads either (Q-DEB-76160).
func (p *probeCheck) signedBeside(ctx context.Context, s *outbound.Step, a *catalog.ProbeAnswer) (err error) {
	if a.Signature, err = p.beside(ctx, s, p.target.Path+p.signatureSuffix, "the signature", maxProbeBody); err != nil {
		return err
	}
	if p.signedFile == "" || (a.Signature.Status != http.StatusNotFound && a.Signature.Status != http.StatusGone) {
		return nil
	}
	within, err := p.beside(ctx, s, p.signedFileBeside(p.target.Path), "the file that carries its signature", p.verifyBytes)
	switch {
	case err != nil:
		return err
	case within.Status/100 != 2:
		return nil
	case within.Cut:
		return p.tooLarge(within.Address)
	}
	*a = *within
	return nil
}

// signedFileBeside is the path of the format's file that carries its signature within, beside file.
func (p *probeCheck) signedFileBeside(file string) string {
	return file[:strings.LastIndexByte(file, '/')+1] + p.signedFile
}

// tooLarge fails the stage Signature for an answer past the format's bound.
func (p *probeCheck) tooLarge(asked string) error {
	return outbound.Failed(ReasonResponseTooLarge, "GET "+asked+" answered more than the "+strconv.FormatInt(p.verifyBytes>>20, 10)+" MiB the test reads to verify it")
}

// beside asks a file beside the probe's file, at path on the probe's host: the detached signature (Q-ARCH-1339), the key file (Q-REPO-678)
// or the file that carries its signature within (Q-DEB-76160), through the test's client and with the repository's credential as the probe
// was. It reads at most limit bytes of the answer. Any answer is the caller's to judge; a request that fails fails the stage.
func (p *probeCheck) beside(ctx context.Context, s *outbound.Step, path, what string, limit int64) (*catalog.ProbeAnswer, error) {
	u := *p.target
	u.Path, u.RawPath = path, ""
	asked := addressOf(&u)
	ctx = outbound.WithCall(ctx, outbound.Call{Repo: p.cl.key, FlightRole: probeFlightRole})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, outbound.Failed(outbound.ReasonRequestFailed, "the request for "+what+" cannot be built from the probe's address")
	}
	resp, err := p.t.Client().Do(req) //nolint:gosec // G704: beside the probe's file on the upstream an administrator tests; the client checks every address against the egress policy (R-REPO-038)
	if err != nil {
		return nil, redirectFailure(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := readProbe(resp.Body, limit+1, p.work.Add)
	if err != nil {
		return nil, noRoom(err)
	}
	s.Fact("request", "GET "+asked)
	s.Fact("status", resp.Status)
	return &catalog.ProbeAnswer{
		Address: asked, Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), Body: body[:min(int64(len(body)), limit)],
		Cut: int64(len(body)) > limit,
	}, nil
}

// addressOf is an address as a test names it: scheme, host, port and path, without the query, the user information and the
// fragment, which may carry a credential (a signed address carries one in its query); the stricter form of R-OPS-013 rule 7
// (observability.ScrubURLPath, Q-OPS-426).
func addressOf(u *url.URL) string { return observability.ScrubURLPath(u) }

// maxChallengeBytes bounds a WWW-Authenticate value the test reads; a longer one reads as no challenge.
const maxChallengeBytes = 8 << 10

// tokenVerdict reads the answer of a token service to a login: 200 with a token accepts the credential, 401 and 403 refuse it,
// anything else is no verdict and the reason. The token is dropped: the test keeps nothing.
func tokenVerdict(status int, body []byte, readErr error) (*bool, string) {
	yes, no := true, false
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return &no, ""
	case status != http.StatusOK:
		return nil, "answered " + http.StatusText(status) + " (" + strconv.Itoa(status) + ")."
	case readErr != nil:
		return nil, "did not finish its answer."
	case len(body) > maxProbeBody:
		return nil, "answered with more than 64 KiB."
	}
	var tok struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if json.Unmarshal(body, &tok) != nil || (tok.Token == "" && tok.AccessToken == "") {
		return nil, "answered 200 without a token."
	}
	return &yes, ""
}

// bearerParams finds the Bearer challenge of an answer and returns its realm and service (RFC 9110 11.6.1: a scheme, then
// comma-separated name=value parameters whose value is a token or a quoted string).
func bearerParams(h http.Header) (realm, service string, ok bool) {
	for _, v := range h.Values("Www-Authenticate") {
		if len(v) > maxChallengeBytes {
			continue
		}
		scheme, rest, _ := strings.Cut(strings.TrimSpace(v), " ")
		if !strings.EqualFold(scheme, "bearer") {
			continue
		}
		params := challengeParams(rest)
		if params["realm"] != "" {
			return params["realm"], params["service"], true
		}
	}
	return "", "", false
}

// challengeParams reads the name=value parameters of a challenge; the first value of a name counts.
func challengeParams(s string) map[string]string {
	out := map[string]string{}
	for i := 0; i < len(s); {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == ',') {
			i++
		}
		eq := strings.IndexByte(s[i:], '=')
		if eq <= 0 {
			break
		}
		name := strings.ToLower(strings.TrimSpace(s[i : i+eq]))
		i += eq + 1
		var val strings.Builder
		if i < len(s) && s[i] == '"' {
			for i++; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' && i+1 < len(s) {
					i++
				}
				val.WriteByte(s[i])
			}
			i++
		} else {
			for ; i < len(s) && s[i] != ','; i++ {
				val.WriteByte(s[i])
			}
		}
		if _, set := out[name]; !set {
			out[name] = strings.TrimSpace(val.String())
		}
	}
	return out
}
