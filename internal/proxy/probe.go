package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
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
//     is Undetermined, with its reason (ProbeResult.Why, Refused). A document the format names no upstream address for (its
//     adapter answers NotFound without a request) is NotServed. The outcome counts toward the circuit like any upstream
//     request. The probe stores nothing, neither an entry nor a negative entry (but for
//     the discovery document of a format whose addressing follows one, which it resolves
//     like any request does, as the system: the address of the package document is
//     unknown without it), and reads no negative entry: a value from Valkey may make quader refuse, never admit
//     a write (R-ARCH-030).
//   - A format whose package document's status says nothing ([ShadowProbeReader], ADR-731) names the document the GET asks in its
//     place and decides by the answer's status and a bounded body; whatever it cannot decide, a document it names no address for and a
//     body that cannot be read are Undetermined, never NotServed.
func (e *Engine) Probe(ctx context.Context, rem Remote, path string, a Adapter) (ProbeResult, error) {
	if e.offline(rem) {
		return ProbeResult{Outcome: NotServed}, nil
	}
	circuit, err := e.circuitPeek(ctx, rem)
	if err != nil {
		return ProbeResult{}, err
	}
	if circuit.open {
		return ProbeResult{Outcome: Undetermined, RetryAfter: circuit.retryAfter, Why: WhyLate}, nil
	}
	f := &fetcher{
		e: e, rq: Request{Remote: rem, Path: path, Kind: Metadata, Adapter: a, Caller: CallerFacts{Principal: "system"}},
		st: &reqState{role: roleProbe}, fl: &flight{done: make(chan struct{})},
	}
	if err := f.discover(ctx); err != nil {
		return undetermined(err), nil // an unknown address decides nothing
	}
	reader, maxBody := f.shadowProbe()
	cl, err := e.o.Clients.For(ctx, rem.Repo, rem.Settings)
	if err != nil {
		return undetermined(err), nil // an unusable credential is an upstream failure for the check
	}
	f.cl = cl
	hold, err := e.clientSlot(ctx, rem, slotAsk{}) // the installation's own request counts on no caller
	if err != nil {
		if ee, ok := errs.As(err); ok && ee.Code == errs.CodeFetchQueueTimeout {
			return ProbeResult{Outcome: Undetermined, RetryAfter: 5 * time.Second, Why: WhyLate}, nil
		}
		return ProbeResult{}, err
	}
	defer hold.release()
	f.wait, f.hasWait = hold.wait, true
	return e.probeDocument(ctx, f, rem, reader, maxBody)
}

// probeDocument is the GET of the package document (or of the document a [ShadowProbeReader] names) under the probe's fetch slot, its
// answer counted toward the circuit.
func (e *Engine) probeDocument(ctx context.Context, f *fetcher, rem Remote, reader ShadowProbeReader, maxBody int64) (ProbeResult, error) {
	adm, err := e.circuitAdmit(ctx, rem)
	if err != nil {
		return ProbeResult{}, err
	}
	if adm.open {
		return ProbeResult{Outcome: Undetermined, RetryAfter: adm.retryAfter, Why: WhyLate}, nil
	}
	defer adm.release()
	req, err := f.request(ctx)
	switch {
	case err != nil && reader != nil:
		return undetermined(err), nil // the format's own probe document without an address decides nothing
	case errs.KindOf(err) == errs.NotFound:
		// The format names no upstream address for the document: the upstream cannot serve the name (a Terraform remote asked for
		// a local provider's name, or for a module when its upstream names no modules.v1, formats/terraform.md R-TF-020).
		return ProbeResult{Outcome: NotServed}, nil
	case err != nil:
		return undetermined(err), nil // a request the engine refuses to send decides nothing
	}
	pctx, cancel := context.WithTimeout(ctx, time.Duration(rem.Settings.ConnectTimeoutMs+rem.Settings.ReadTimeoutMs)*time.Millisecond+5*time.Second)
	defer cancel()
	resp, rcancel, idle, err := f.send(pctx, req)
	if err != nil {
		res := f.transportFailure(ctx, err, false) // not pctx: the probe's own time is a bound for the upstream
		return undetermined(res.err), nil
	}
	defer rcancel()
	defer func() { _ = resp.Body.Close() }()
	if reader != nil {
		return f.readShadowProbe(ctx, rem, resp, idle, reader, maxBody), nil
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
		return ProbeResult{Outcome: Undetermined, Why: whyOfAnswer(resp)}, nil
	}
	return f.undeterminedBy(ctx, rem, resp), nil
}

// undeterminedBy is the undetermined result of an answer whose status decides nothing, which counts toward the circuit as any request's.
func (f *fetcher) undeterminedBy(ctx context.Context, rem Remote, resp *http.Response) ProbeResult {
	err := f.failed(ctx, classifyStatus(rem, resp)).err
	r := undetermined(err)
	r.Why, r.Refused = whyOfAnswer(resp), errs.IsUpstreamForbidden(err)
	return r
}

// whyOfAnswer is why an upstream's answer whose status decides nothing leaves a probe undetermined: late where it asks for patience.
func whyOfAnswer(resp *http.Response) ProbeWhy {
	if resp.StatusCode == http.StatusTooManyRequests || len(resp.Header.Values("Retry-After")) > 0 {
		return WhyLate
	}
	return WhyFailed
}

// undetermined is the result of a probe that ended with err, with the wait err names and its reason.
func undetermined(err error) ProbeResult {
	r := ProbeResult{Outcome: Undetermined, Why: WhyOf(err)}
	if ee, ok := errs.As(err); ok {
		r.RetryAfter = ee.RetryAfter
	}
	return r
}

// WhyOf is why a request to the upstream that ended with err decided nothing, zero where err is a failure of Quader's own.
func WhyOf(err error) ProbeWhy {
	ee, ok := errs.As(err)
	if !ok {
		return 0
	}
	if x := (*Exchange)(nil); errors.As(err, &x) && x.RetryAfter > 0 {
		return WhyLate
	}
	switch ee.Kind {
	case errs.UpstreamTimeout:
		return WhyLate
	case errs.UpstreamFailed, errs.Unprocessable:
		return WhyFailed
	}
	switch ee.Code {
	case errs.CodeUpstreamAssumedOffline, errs.CodeUpstreamPause, errs.CodeUpstreamRateLimited, errs.CodeUpstreamPaced, errs.CodeFetchQueueTimeout:
		return WhyLate
	}
	return 0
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
func (f *fetcher) readShadowProbe(ctx context.Context, rem Remote, resp *http.Response, idle *atomic.Bool, r ShadowProbeReader, maxBody int64) ProbeResult {
	open := ProbeResult{Outcome: Undetermined, Why: WhyFailed} // an answer the format decides nothing by
	switch s := resp.StatusCode; {
	case s >= 200 && s < 300:
		f.e.circuitSuccess(ctx, rem)
	case s != http.StatusNotFound && s != http.StatusGone:
		open = f.undeterminedBy(ctx, rem, resp)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		if idle.Load() || upstream.Classify(err) == upstream.CodeTimeout {
			open.Why = WhyLate
		}
		return open
	}
	cut := int64(len(body)) > maxBody
	if cut {
		body = body[:maxBody]
	}
	switch out := r.ReadShadowProbe(f.rq.Path, resp.StatusCode, body, cut); out {
	case Served, NotServed:
		return ProbeResult{Outcome: out}
	}
	return open
}
