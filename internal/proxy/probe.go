package proxy

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
)

// Probe answers whether a remote repository serves a package, for the shadowing check
// of a first publish (R-REPO-048 steps 3 to 5). The caller has read the stored
// entries before ([Engine.EntryState], steps 1 and 2), decides without regard to the
// caller and without the cache-fill check, and no database transaction is open.
//
//   - A repository that is offline serves nothing: NotServed, no request.
//   - An open circuit is Undetermined, with the time it stays open, and no request.
//   - Otherwise one GET of the package document through the repository's client, with
//     its egress rules, TLS verification, credentials, redirect rules, limits and
//     fetch slots. 2xx is Served, 404 and 410 are NotServed, and every other outcome
//     is Undetermined. A document the format names no upstream address for (its
//     adapter answers NotFound without a request) is NotServed. The outcome counts toward the circuit like any upstream
//     request. The probe stores nothing, neither an entry nor a negative entry (but for
//     the discovery document of a format whose addressing follows one, which it resolves
//     like any request does, as the system: the address of the package document is
//     unknown without it), and reads no negative entry: a value from Valkey may make quader refuse, never admit
//     a write (R-ARCH-030).
//   - A format whose package document's status says nothing ([ShadowProbeReader], ADR-731) names the document the GET asks in its
//     place and decides by the answer's status and a bounded body; whatever it cannot decide, a document it names no address for and a
//     body that cannot be read are Undetermined, never NotServed.
//   - A format whose upstream lists a name's versions on a page of its preset's catalogue host ([ShadowListReader], ADR-758) has that
//     page read where the document's answer was NotServed: one more GET under the same fetch slot, without the credential on a
//     catalogue host, outside the circuit (probeList).
func (e *Engine) Probe(ctx context.Context, rem Remote, path string, a Adapter) (ProbeResult, error) {
	if e.offline(rem) {
		return ProbeResult{Outcome: NotServed}, nil
	}
	open, retry, err := e.circuitPeek(ctx, rem)
	if err != nil {
		return ProbeResult{}, err
	}
	if open {
		return ProbeResult{Outcome: Undetermined, RetryAfter: retry}, nil
	}
	f := &fetcher{
		e: e, rq: Request{Remote: rem, Path: path, Kind: Metadata, Adapter: a, Caller: CallerFacts{Principal: "system"}},
		st: &reqState{role: roleProbe}, fl: &flight{done: make(chan struct{})},
	}
	if err := f.discover(ctx); err != nil {
		return ProbeResult{Outcome: Undetermined, RetryAfter: retryOf(flightResult{err: err})}, nil //nolint:nilerr // an unknown address decides nothing
	}
	reader, maxBody := f.shadowProbe()
	cl, err := e.o.Clients.For(ctx, rem.Repo, rem.Settings)
	if err != nil {
		return ProbeResult{Outcome: Undetermined}, nil //nolint:nilerr // an unusable credential is an upstream failure for the check
	}
	f.cl = cl
	hold, wait, err := e.slots.acquire(ctx, rem.id, rem.Settings.Limits.MaxConcurrentFetches, e.o.Config.QueueTimeout())
	e.m.queueWait.WithLabelValues(rem.Repo.Name.String()).Observe(wait.Seconds())
	if err != nil {
		if ee, ok := errs.As(err); ok && ee.Code == errs.CodeFetchQueueTimeout {
			return ProbeResult{Outcome: Undetermined, RetryAfter: 5 * time.Second}, nil
		}
		return ProbeResult{}, err
	}
	defer hold.release()
	f.wait, f.hasWait = wait, true
	res, err := e.probeDocument(ctx, f, rem, reader, maxBody)
	if err != nil || res.Outcome != NotServed {
		return res, err
	}
	return e.probeList(ctx, rem, cl, path, a)
}

// probeDocument is the GET of the package document (or of the document a [ShadowProbeReader] names) under the probe's fetch slot, its
// answer counted toward the circuit.
func (e *Engine) probeDocument(ctx context.Context, f *fetcher, rem Remote, reader ShadowProbeReader, maxBody int64) (ProbeResult, error) {
	adm, err := e.circuitAdmit(ctx, rem)
	if err != nil {
		return ProbeResult{}, err
	}
	if adm.open {
		return ProbeResult{Outcome: Undetermined, RetryAfter: adm.retryAfter}, nil
	}
	defer adm.release()
	req, err := f.request(ctx)
	switch {
	case err != nil && reader != nil:
		return ProbeResult{Outcome: Undetermined}, nil //nolint:nilerr // the format's own probe document without an address decides nothing
	case errs.KindOf(err) == errs.NotFound:
		// The format names no upstream address for the document: the upstream cannot serve the name (a Terraform remote asked for
		// a local provider's name, or for a module when its upstream names no modules.v1, formats/terraform.md R-TF-020).
		return ProbeResult{Outcome: NotServed}, nil
	case err != nil:
		return ProbeResult{Outcome: Undetermined}, nil //nolint:nilerr // a request the engine refuses to send decides nothing
	}
	pctx, cancel := context.WithTimeout(ctx, time.Duration(rem.Settings.ConnectTimeoutMs+rem.Settings.ReadTimeoutMs)*time.Millisecond+5*time.Second)
	defer cancel()
	resp, rcancel, _, err := f.send(pctx, req)
	if err != nil {
		res := f.transportFailure(pctx, err, false)
		return ProbeResult{Outcome: Undetermined, RetryAfter: retryOf(res)}, nil
	}
	defer rcancel()
	defer func() { _ = resp.Body.Close() }()
	if reader != nil {
		return f.readShadowProbe(ctx, rem, resp, reader, maxBody), nil
	}
	switch s := resp.StatusCode; {
	case s >= 200 && s < 300:
		e.circuitSuccess(ctx, rem)
		return ProbeResult{Outcome: Served}, nil
	case s == http.StatusNotFound || s == http.StatusGone:
		return ProbeResult{Outcome: NotServed}, nil
	}
	if missing, _, ok := f.readRefusal(resp); ok {
		// The format's reading of a 401 or 403 (R-REPO-078 rule 3): missing is not served; its own refusal decides nothing.
		if missing {
			return ProbeResult{Outcome: NotServed}, nil
		}
		return ProbeResult{Outcome: Undetermined}, nil
	}
	res := f.failed(ctx, classifyStatus(rem, resp))
	return ProbeResult{Outcome: Undetermined, RetryAfter: retryOf(res)}, nil
}

// retryOf is the Retry-After an error carries, 0 for none.
func retryOf(r flightResult) time.Duration {
	if ee, ok := errs.As(r.err); ok {
		return ee.RetryAfter
	}
	return 0
}

// ShadowListReader is an optional interface of an [Adapter] (formats.ShadowLister, ADR-758), for an upstream whose registry lists no
// versions of a name while a catalogue host of its preset does. ShadowList names the page the probe reads after the package document
// was not served, with the hosts besides the upstream's it may be read at (the preset's catalogue hosts, which receive no credential);
// ok is false where no page lists the name's versions. ReadShadowList decides by the page's status and body; every outcome but Served
// and NotServed is Undetermined.
type ShadowListReader interface {
	ShadowList(ctx context.Context, path string) (ListPage, bool)
	ReadShadowList(path string, status int, body []byte) ProbeOutcome
}

// ListPage is the page a [ShadowListReader] names: its address, the Accept of its request, the most bytes of its body and the hosts
// besides the upstream's and its extraHosts that it may be read at, without the repository's credential.
type ListPage struct {
	URL     *url.URL
	Accept  string
	MaxBody int64
	Hosts   []string
}

// probeList reads the page that lists a name's versions where the package document was not served (ADR-758): a NotServed stands for an
// adapter without one and a path the format names no page for. The page is one GET through the remote's client under
// the probe's slot and timeouts, on the upstream's hosts or the page's own hosts, which get no credential and no handshake; another host
// is not asked. It counts nothing toward the circuit, whose upstream it need not be. A page that cannot be read (a refused host, a
// transport failure, a rate limit, a body past the bound) is Undetermined, as is every verdict but Served and NotServed.
func (e *Engine) probeList(ctx context.Context, rem Remote, cl *upstream.Client, path string, a Adapter) (ProbeResult, error) {
	notServed := ProbeResult{Outcome: NotServed}
	r, ok := a.(ShadowListReader)
	if !ok {
		return notServed, nil
	}
	page, ok := r.ShadowList(ctx, path)
	if !ok || page.URL == nil || page.MaxBody <= 0 {
		return notServed, nil
	}
	viaMirror, err := cl.AllowedMirror(page.URL, page.Hosts)
	if err != nil {
		return ProbeResult{Outcome: Undetermined}, nil //nolint:nilerr // a page on a host the remote may not reach decides nothing
	}
	pctx, cancel := context.WithTimeout(ctx, time.Duration(rem.Settings.ConnectTimeoutMs+rem.Settings.ReadTimeoutMs)*time.Millisecond+5*time.Second)
	defer cancel()
	res, err := e.get(pctx, Get{Remote: rem, URL: page.URL, Accept: page.Accept, Max: page.MaxBody, MirrorHosts: page.Hosts, role: roleProbe}, cl, viaMirror, 0)
	switch {
	case err != nil && ctx.Err() != nil:
		return ProbeResult{}, ctx.Err()
	case err != nil:
		return ProbeResult{Outcome: Undetermined, RetryAfter: retryOf(flightResult{err: err})}, nil
	}
	switch out := r.ReadShadowList(path, res.Status, res.Body); out {
	case Served, NotServed:
		return ProbeResult{Outcome: out}, nil
	}
	return ProbeResult{Outcome: Undetermined}, nil
}

// roleProbe is the flight_role of the shadowing probe's upstream requests.
const roleProbe = "probe"

// ShadowProbeReader is an optional interface of an [Adapter] (formats.ShadowProber, ADR-731), for an upstream whose answer to a package
// document's request does not say by its status whether it serves the name. ShadowProbe names the document the probe asks in place of
// path and the most bytes of its body the format reads; ok is false for a path whose own answer's status decides. ReadShadowProbe
// decides by the answer's status and body (cut: the body was longer than maxBody); every outcome but Served and NotServed is
// Undetermined.
type ShadowProbeReader interface {
	ShadowProbe(path string) (probe string, maxBody int64, ok bool)
	ReadShadowProbe(probe string, status int, body []byte, cut bool) ProbeOutcome
}

// shadowProbe points the probe at the document the format names for its package document and returns the reader of its answer; nil
// for a probe decided by the status of the package document's own answer.
func (f *fetcher) shadowProbe() (ShadowProbeReader, int64) {
	r, ok := f.rq.Adapter.(ShadowProbeReader)
	if !ok {
		return nil, 0
	}
	probe, maxBody, ok := r.ShadowProbe(f.rq.Path)
	if !ok || maxBody <= 0 {
		return nil, 0
	}
	f.rq.Path = probe
	return r, maxBody
}

// readShadowProbe hands the format the status and at most maxBody bytes of the probe's answer. The answer counts toward the circuit as
// any probe's does: a 2xx is a success, a 404 or 410 nothing, every other status a failure whose Retry-After an undetermined outcome
// carries.
func (f *fetcher) readShadowProbe(ctx context.Context, rem Remote, resp *http.Response, r ShadowProbeReader, maxBody int64) ProbeResult {
	var retry time.Duration
	switch s := resp.StatusCode; {
	case s >= 200 && s < 300:
		f.e.circuitSuccess(ctx, rem)
	case s != http.StatusNotFound && s != http.StatusGone:
		retry = retryOf(f.failed(ctx, classifyStatus(rem, resp)))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return ProbeResult{Outcome: Undetermined, RetryAfter: retry}
	}
	cut := int64(len(body)) > maxBody
	if cut {
		body = body[:maxBody]
	}
	switch out := r.ReadShadowProbe(f.rq.Path, resp.StatusCode, body, cut); out {
	case Served, NotServed:
		return ProbeResult{Outcome: out}
	}
	return ProbeResult{Outcome: Undetermined, RetryAfter: retry}
}
