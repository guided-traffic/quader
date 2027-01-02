package outbound

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// probe is what the client of a connection test saw during one stage (api-and-ui.md R-UI-288): the httptrace events of the
// connection, the proxy its selector took, the address policy's verdicts, the client certificate a handshake presented and the last
// request with its answer. The transport, the proxy selector and the round tripper find it in the request's context and report to it;
// a request without one reports nothing. Its methods are safe for concurrent use: the dialer of a second address family reports
// beside the first.
type probe struct {
	mu sync.Mutex

	target *url.URL // the first request's URL

	proxy     *url.URL // the proxy taken, without user information; nil: direct
	proxyName string
	connectOK bool   // the proxy answered 200 to CONNECT
	connect   string // the proxy's status line to CONNECT
	verdicts  []verdict
	policyDur time.Duration // the selector's own resolution of the target behind a proxy

	dnsHost            string
	dnsStart, dnsDone  time.Time
	dnsAddrs           []netip.Addr
	dnsErr             error
	connStart          time.Time
	connDone           time.Time
	dialed             []dialed
	tlsBegin           time.Time            // the handshake begun last, ended or not
	tlsStart, tlsDone  time.Time            // the handshake that ended last
	tlsState           *tls.ConnectionState // of the last handshake that succeeded
	tlsErr             error                // of the handshake that ended last
	gotConn            bool
	clientCert         string // the subject of the client certificate a handshake presented
	clientCertAsked    bool
	exchange           *Exchange
	exchangeHead       http.Header // as it was sent; exchangeOf shows it
	exchangeBody       []byte
	exchangeBodyCut    bool
	firstByte, written time.Time
}

// verdict is the address policy's verdict on one address of the target.
type verdict struct {
	addr netip.Addr
	err  error
}

// dialed is one connection attempt: the address and how it ended.
type dialed struct {
	addr string
	err  error
}

type probeKey struct{}

func withProbe(ctx context.Context, p *probe) context.Context {
	ctx = context.WithValue(ctx, probeKey{}, p)
	return httptrace.WithClientTrace(ctx, p.trace())
}

func probeFrom(ctx context.Context) *probe {
	p, _ := ctx.Value(probeKey{}).(*probe)
	return p
}

func (p *probe) trace() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		DNSStart: func(i httptrace.DNSStartInfo) {
			p.mu.Lock()
			p.dnsHost, p.dnsStart = i.Host, time.Now()
			p.mu.Unlock()
		},
		DNSDone: func(i httptrace.DNSDoneInfo) {
			p.mu.Lock()
			defer p.mu.Unlock()
			p.dnsDone, p.dnsErr = time.Now(), i.Err
			for _, a := range i.Addrs {
				if ip, ok := netip.AddrFromSlice(a.IP); ok {
					p.dnsAddrs = append(p.dnsAddrs, ip.Unmap())
				}
			}
		},
		ConnectStart: func(_, _ string) {
			p.mu.Lock()
			if p.connStart.IsZero() {
				p.connStart = time.Now()
			}
			p.mu.Unlock()
		},
		ConnectDone: func(_, addr string, err error) {
			p.mu.Lock()
			p.dialed = append(p.dialed, dialed{addr: addr, err: err})
			if err == nil {
				p.connDone = time.Now()
			}
			p.mu.Unlock()
		},
		TLSHandshakeStart: func() {
			p.mu.Lock()
			// What the handshake before it learned stays: a stage of two requests has the transport open a second connection beside the
			// first, and its handshake may still run when the stage has its answer.
			p.tlsBegin = time.Now()
			p.mu.Unlock()
		},
		TLSHandshakeDone: func(st tls.ConnectionState, err error) {
			p.mu.Lock()
			p.tlsStart, p.tlsDone, p.tlsErr = p.tlsBegin, time.Now(), err
			if err == nil {
				p.tlsState = &st
			}
			p.mu.Unlock()
		},
		GotConn: func(httptrace.GotConnInfo) {
			p.mu.Lock()
			p.gotConn = true
			p.mu.Unlock()
		},
		WroteRequest: func(httptrace.WroteRequestInfo) {
			p.mu.Lock()
			p.written = time.Now()
			p.mu.Unlock()
		},
		GotFirstResponseByte: func() {
			p.mu.Lock()
			p.firstByte = time.Now()
			p.mu.Unlock()
		},
	}
}

// proxyTaken records the proxy the selector handed the transport, without its user information.
func (p *probe) proxyTaken(u *url.URL) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if u == nil {
		p.proxy = nil
		return
	}
	c := *u
	c.User = nil
	p.proxy = &c
}

func (p *probe) proxyNamed(name string) {
	p.mu.Lock()
	p.proxyName = name
	p.mu.Unlock()
}

func (p *probe) verdict(a netip.Addr, err error) {
	p.mu.Lock()
	p.verdicts = append(p.verdicts, verdict{addr: a, err: err})
	p.mu.Unlock()
}

// resolvedForPolicy records quader's own lookup of a target behind a proxy, which began at start: its time is the stage Address's. A name
// it does not find is the stage DNS's failure, as without a proxy.
func (p *probe) resolvedForPolicy(host string, start time.Time, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil {
		p.dnsHost, p.dnsStart, p.dnsDone, p.dnsErr = host, start, time.Now(), err
		return
	}
	p.policyDur = time.Since(start)
}

func (p *probe) connectAnswer(res *http.Response) {
	p.mu.Lock()
	p.connectOK, p.connect = res.StatusCode == http.StatusOK, res.Status
	p.mu.Unlock()
}

func (p *probe) presented(subject string) {
	p.mu.Lock()
	p.clientCert, p.clientCertAsked = subject, true
	p.mu.Unlock()
}

// sent records a request of the stage: the first one names the target; each one replaces the exchange the stage reports.
func (p *probe) sent(req *http.Request, shown string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.target == nil {
		u := *req.URL
		u.User = nil
		p.target = &u
	}
	p.exchange = &Exchange{Method: req.Method, URL: shown}
	p.exchangeHead, p.exchangeBody, p.exchangeBodyCut = nil, nil, false
}

// KeepExchange remembers the exchange the stage of ctx recorded last, whose answer the caller has read. What it returns makes that one the
// stage's again, for a stage that asked on and still judges the earlier answer; outside a test it does nothing.
func KeepExchange(ctx context.Context) (restore func()) {
	p := probeFrom(ctx)
	if p == nil {
		return func() {}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	ex, head, body, cut := p.exchange, p.exchangeHead, p.exchangeBody, p.exchangeBodyCut
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.exchange, p.exchangeHead, p.exchangeBody, p.exchangeBodyCut = ex, head, body, cut
	}
}

// answered records the answer's head and wraps its body so that the first ExchangeBodyLimit bytes the caller reads are kept. A
// redirect's body is not kept: it only repeats the target the head names, a relative one in a form no scrubber finds in text.
func (p *probe) answered(resp *http.Response) {
	p.mu.Lock()
	ex := p.exchange
	if ex != nil {
		ex.Status = resp.StatusCode
		p.exchangeHead = resp.Header.Clone()
	}
	p.mu.Unlock()
	if ex != nil && resp.Body != nil && resp.StatusCode/100 != 3 {
		resp.Body = &keptBody{ReadCloser: resp.Body, p: p, ex: ex}
	}
}

// ExchangeBodyLimit is how much of an answer's body a failed stage carries.
const ExchangeBodyLimit = 1 << 10

type keptBody struct {
	io.ReadCloser
	p  *probe
	ex *Exchange
}

func (b *keptBody) Read(buf []byte) (int, error) {
	n, err := b.ReadCloser.Read(buf)
	if n > 0 {
		b.p.mu.Lock()
		if b.p.exchange == b.ex {
			room := ExchangeBodyLimit - len(b.p.exchangeBody)
			if room > 0 {
				b.p.exchangeBody = append(b.p.exchangeBody, buf[:min(n, room)]...)
			}
			if n > room {
				b.p.exchangeBodyCut = true
			}
		}
		b.p.mu.Unlock()
	}
	return n, err
}

// sensitiveHeader reports a header whose value an exchange never shows: a credential or a session.
func sensitiveHeader(name string) bool {
	n := strings.ToLower(name)
	switch n {
	case "authorization", "proxy-authorization", "cookie", "set-cookie":
		return true
	}
	for _, part := range []string{"token", "secret", "key", "password", "session", "auth"} {
		if strings.Contains(n, part) && n != "www-authenticate" && n != "proxy-authenticate" {
			return true
		}
	}
	return false
}

// Redacted stands for the value of a sensitive header and for a secret found in an exchange.
const Redacted = "[redacted]"

// headFacts is an answer's head as an exchange shows it, each value through shown.
func headFacts(h http.Header, shown func(name, value string) string) []Fact {
	names := make([]string, 0, len(h))
	for k := range h {
		names = append(names, k)
	}
	slices.Sort(names)
	out := make([]Fact, 0, len(names))
	for _, k := range names {
		if sensitiveHeader(k) {
			out = append(out, Fact{Name: k, Value: Redacted})
			continue
		}
		values := make([]string, 0, len(h[k]))
		for _, v := range h[k] {
			values = append(values, shown(k, v))
		}
		out = append(out, Fact{Name: k, Value: strings.Join(values, ", ")})
	}
	return out
}

// timeOut reports an error of a time bound: the stage's own, or a dialer's or a handshake's timeout.
func timeOut(err error) bool {
	var ne net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout())
}

// leafOf is the server's leaf certificate of a failed verification, from the verification error.
func leafOf(err error) *x509.Certificate {
	var ce *tls.CertificateVerificationError
	if errors.As(err, &ce) && len(ce.UnverifiedCertificates) > 0 {
		return ce.UnverifiedCertificates[0]
	}
	var ua x509.UnknownAuthorityError
	if errors.As(err, &ua) && ua.Cert != nil {
		return ua.Cert
	}
	var ci x509.CertificateInvalidError
	if errors.As(err, &ci) && ci.Cert != nil {
		return ci.Cert
	}
	var he x509.HostnameError
	if errors.As(err, &he) && he.Certificate != nil {
		return he.Certificate
	}
	return nil
}
