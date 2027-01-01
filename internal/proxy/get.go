package proxy

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/workmem"
)

// DiscoveryDocumentMaxBytes bounds the body of a discovery request that names no bound of its own (Q-REPO-152): the largest page
// a format's discovery reads is a few MiB (an npm key range of 10,000 names, a NuGet search of 1,000 packages with their
// versions), so 32 MiB leaves room and still stops an upstream that streams without end.
const DiscoveryDocumentMaxBytes = 32 << 20

// Get is one discovery request of a mirror's pass: a GET without a body through the repository's upstream client
// (R-REPO-051, Q-REPO-151).
type Get struct {
	Remote Remote
	URL    *url.URL
	// Method is GET ("" too) or HEAD; a HEAD's answer has no body.
	Method string
	// Accept is the Accept header, "" for none.
	Accept string
	// IfNoneMatch and IfModifiedSince make the request conditional, "" for none: the validators of a copy the caller keeps, which the
	// upstream answers 304 Not Modified while it is current (the catalogue's kept documents, remote-curation.md Q-CUR-296).
	IfNoneMatch, IfModifiedSince string
	// Max bounds the body; 0 is [DiscoveryDocumentMaxBytes].
	Max int64
	// StatusOnly leaves the body of a 200 unread, for a caller that asks only whether the upstream serves the document.
	StatusOnly bool
	// MirrorHosts are the hosts besides the upstream's and the extraHosts entries that the request may reach, and that never
	// receive a credential.
	MirrorHosts []string
	// Auth is the format's handshake with the upstream (R-OCI-021); nil leaves a 401 as the result. The handshake is not run for
	// a request to a mirror host: no credential and no token goes there.
	Auth Authenticator
	// Exchange is the format's exchange of the repository's credential at a single-sign-on realm (R-ANS-019): a request to the
	// upstream's origin is sent with the exchanged token, as a fetch is. Nil sends the request with the credential as it is.
	Exchange CredentialExchanger
	// Ceiling, JobID and IgnoresYield are those of the pass, as on a [Request].
	Ceiling      int
	JobID        string
	IgnoresYield bool
	// role is the flight_role of the request's upstream log record; "" is a pass's (roleMirror). The shadowing probe's read of a list
	// page is the probe's (Engine.Probe).
	role string
}

// GetResult is an answer of the upstream to a [Get] that is not a rate limit.
type GetResult struct {
	Status int
	Header http.Header
	Body   []byte
}

// Get sends the request of a discovery as a background request: the egress rules, the TLS verification and the redirect rules of
// the repository's client apply; the credential goes where it goes for clients (the upstream's origin and the extraHosts entries
// with sendCredentials) and never to a host of MirrorHosts; the request takes a background slot within the ceiling and a client
// fetch can pre-empt it. The host of the URL must be the upstream's, an extraHosts entry or a mirror host, else the answer is 502
// foreign_host_denied and nothing is sent.
//
// The outcomes are those of a background request (background.go): a rate-limit answer is a [*upstream.RateLimitError]; an open
// circuit is a [*BackgroundWait] and nothing is sent; a pre-emption is ErrPreempted. Any other status is a result for the format to
// judge, and none of the outcomes moves or resets the circuit. A transport failure is the classified error of R-REPO-029.
func (e *Engine) Get(ctx context.Context, g Get) (*GetResult, error) {
	rem := g.Remote
	if g.URL == nil || (g.URL.Scheme != "http" && g.URL.Scheme != "https") {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "proxy: a discovery request needs an http or https URL")
	}
	if g.Method != "" && g.Method != http.MethodGet && g.Method != http.MethodHead {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "proxy: a discovery request is a GET or a HEAD")
	}
	if rem.Repo.Disabled {
		return nil, errs.E(errs.NotFound, errs.CodeRepositoryDisabled, "The repository is disabled.")
	}
	cl, err := e.o.Clients.For(ctx, rem.Repo, rem.Settings)
	if err != nil {
		return nil, err
	}
	viaMirror, err := cl.AllowedMirror(g.URL, g.MirrorHosts)
	if err != nil {
		return nil, err
	}
	if e.offline(rem) {
		return nil, offlineMiss(rem)
	}
	circuit, err := e.circuitPeek(ctx, rem)
	if err != nil {
		return nil, err
	}
	if circuit.open {
		return nil, circuit.wait()
	}
	budget := rem.Settings.Limits.MaxConcurrentFetches
	ceiling := g.Ceiling
	if ceiling <= 0 {
		ceiling = BackgroundShare(budget, rem.Settings.Mirror.Concurrency)
	}
	ctx, hold, err := e.slots.acquireBackgroundJoined(ctx, rem.id, budget, ceiling, nil, g.IgnoresYield)
	if err != nil {
		return nil, err
	}
	defer hold.release()
	res, err := e.get(ctx, g, cl, viaMirror, hold.wait)
	if err != nil && errors.Is(context.Cause(ctx), ErrPreempted) {
		return nil, ErrPreempted
	}
	return res, err
}

// request is the HTTP request of g, without a credential.
func (g Get) request(ctx context.Context) (*http.Request, error) {
	method := http.MethodGet
	if g.Method == http.MethodHead {
		method = http.MethodHead
	}
	req, err := http.NewRequestWithContext(ctx, method, g.URL.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	if g.Accept != "" {
		req.Header.Set("Accept", g.Accept)
	}
	if g.IfNoneMatch != "" {
		req.Header.Set("If-None-Match", g.IfNoneMatch)
	}
	if g.IfModifiedSince != "" {
		req.Header.Set("If-Modified-Since", g.IfModifiedSince)
	}
	req.Header.Set("Accept-Encoding", "identity")
	return req, nil
}

func (e *Engine) get(ctx context.Context, g Get, cl *upstream.Client, viaMirror bool, slotWait time.Duration) (*GetResult, error) {
	rem := g.Remote
	// The epoch of the global offline switch ends the request and its body wherever they are (Q-REPO-606).
	cut := e.o.OfflineCut()
	if cut.Err() != nil {
		return nil, offlineCut(rem)
	}
	// Only a mirror host carries the mark: the credential policy of the client decides for every other host.
	rctx, rcancel := underCut(ctx, cut)
	defer rcancel()
	if viaMirror {
		rctx = outbound.WithSameHostRedirects(outbound.WithoutCredentials(rctx))
	}
	role := g.role
	if role == "" {
		role = roleMirror
	}
	// A turn of the remote's pace, when the request goes to the upstream's own host: there is one, or the pass repeats the request later.
	if _, err := e.turn(ctx, rem, cl, g.URL, turnAsk{background: true}); err != nil {
		var u *unsentError
		if errors.As(err, &u) {
			err = u.err
		}
		return nil, err
	}
	call := outbound.Call{Repo: rem.Repo.Name.String(), FlightRole: role, JobID: g.JobID, SlotWait: outbound.NewSlotWait(slotWait)}
	if rem.Settings.Limits.MaxUpstreamRequestsPerMinute != nil {
		call.PaceWait = outbound.NewSlotWait(0)
	}
	rctx = outbound.WithCall(rctx, call)
	req, err := g.request(rctx)
	if err != nil {
		return nil, err
	}
	f := &fetcher{
		e: e, rq: Request{Remote: rem, Path: g.URL.Path, Priority: PriorityBackground, JobID: g.JobID}, st: &reqState{role: role},
		fl: &flight{done: make(chan struct{})}, cl: cl, target: g.URL, cut: cut,
	}
	start := time.Now()
	// The handshake of a format (R-REPO-033, Q-OCI-82) is run for a request to the upstream's own hosts: a mirror host never
	// receives a credential or a token. The request after the first reports no slot wait (Q-REPO-236).
	var h *handshake
	if g.Auth != nil && !viaMirror {
		h = &handshake{cl: cl, rem: rem, auth: g.Auth, jobID: g.JobID, background: true}
	}
	send := func(c context.Context) (*http.Response, context.CancelFunc, *atomic.Bool, error) {
		r, err := cl.HTTP().Do(req.Clone(c)) //nolint:bodyclose // the caller closes it through the idle body below
		if err != nil {
			e.m.request(rem.Repo.Name.String(), 0)
			return nil, nil, nil, err
		}
		e.m.request(rem.Repo.Name.String(), r.StatusCode)
		return r, func() {}, nil, nil
	}
	// A repository whose credential is exchanged at a realm sends the exchanged token, as a fetch does (Q-ANS-51); the exchange covers
	// the request to the upstream's origin and never a mirror host.
	var resp *http.Response
	exchanged := false
	if g.Exchange != nil && !viaMirror {
		c := exchangeCall{cl: cl, rem: rem, x: g.Exchange, jobID: g.JobID, background: true}
		var handled bool
		resp, _, _, handled, err = e.sendExchangedVia(rctx, c, req, send) //nolint:bodyclose // closed through the idle body below
		if handled {
			if err != nil {
				return nil, f.failureOf(ctx, err)
			}
			exchanged = true
		}
	}
	if !exchanged {
		var used *attempt
		first := rctx
		if h != nil {
			if used = e.preemptive(ctx, h, req); used != nil {
				first = outbound.WithAuthorization(rctx, used.value)
			}
		}
		resp, _, _, err = send(first) //nolint:bodyclose // closed through the idle body below
		if err != nil {
			if used != nil && ctx.Err() == nil {
				e.dropToken(used.key, used.value)
			}
			return nil, f.failureOf(ctx, err)
		}
		if resp.StatusCode == http.StatusUnauthorized && h != nil {
			later := func(c context.Context) (*http.Response, context.CancelFunc, *atomic.Bool, error) {
				c = outbound.WithCall(c, outbound.Call{Repo: rem.Repo.Name.String(), FlightRole: role, JobID: g.JobID, SlotWait: outbound.NewSlotWait(0)})
				return send(c)
			}
			resp, _, _, err = e.authenticate(rctx, h, req, resp, func() {}, nil, later, used) //nolint:bodyclose // closed through the idle body below
			if err != nil {
				return nil, f.failureOf(ctx, err)
			}
		}
	}
	idle := new(atomic.Bool)
	keepHead(resp)
	resp.Body = recordAnswer(ctx, req.Method, g.URL, resp, start) // the attempt's record of what it saw (R-CUR-034)
	body := newIdleBody(resp.Body, time.Duration(rem.Settings.ReadTimeoutMs)*time.Millisecond, rcancel, idle, func() {
		e.m.upstreamDur.WithLabelValues(rem.Repo.Name.String()).Observe(time.Since(start).Seconds())
	})
	defer func() { _ = body.Close() }()
	if g.StatusOnly && resp.StatusCode == http.StatusOK {
		return &GetResult{Status: resp.StatusCode, Header: resp.Header}, nil
	}
	limit := g.Max
	if limit <= 0 {
		limit = DiscoveryDocumentMaxBytes
	}
	// What is held of the answer is charged to the work that asks, before it is held, and stays charged when it is handed out: until that
	// work is handed the next, or ends (workmem.Take, architecture.md Q-ARCH-192350).
	room := workmem.NewMeter(ctx, 1)
	data, err := room.ReadAll(&limitReader{r: body, max: limit}, announcedLength(req, resp, limit))
	kept := false
	defer func() {
		if !kept {
			room.Release()
		}
	}()
	switch {
	case isServerBusy(err):
		return nil, err // the replica's memory: nothing about the upstream
	case errors.Is(err, errTooLargeBody):
		return nil, withExchange(sizeLimit{bytes: limit, of: limitFormat}.refusal(rem, false, -1),
			Exchange{Step: remotecuration.StepBody, Address: addressOf(g.URL), Status: resp.StatusCode})
	case err != nil:
		return nil, f.transportFailure(ctx, err, idle.Load()).err
	case f.cutOff():
		return nil, offlineCut(rem) // the switch took hold during the transfer: the pass plans nothing from what arrived (Q-REPO-606)
	}
	if rl, ok := upstream.RateLimitOf(resp.StatusCode, resp.Header, data[:min(len(data), upstream.SlowDownSniffBytes)], e.now()); ok {
		rl.Address, rl.Body = answeredAddress(resp, g.URL), bytes.Clone(data[:min(len(data), excerptBytes)])
		return nil, &upstream.RateLimitError{RateLimit: rl, Repo: rem.Repo.Name.String()}
	}
	kept = true
	return &GetResult{Status: resp.StatusCode, Header: resp.Header, Body: data}, nil
}

// announcedLength is the length the upstream states for the body that arrives, 0 for a HEAD, whose answer has none, and below 0 where it
// states none or the length is past limit, where the read ends at it.
func announcedLength(req *http.Request, resp *http.Response, limit int64) int64 {
	switch {
	case req.Method == http.MethodHead:
		return 0
	case resp.ContentLength > limit:
		return -1
	}
	return resp.ContentLength
}

// failureOf is the error a background request of a pass returns for err: the mirror's own outcome (a rate limit of the token
// service) or the classified failure.
func (f *fetcher) failureOf(ctx context.Context, err error) error {
	r := f.transportFailure(ctx, err, false)
	if r.own != nil {
		return r.own
	}
	return r.err
}
