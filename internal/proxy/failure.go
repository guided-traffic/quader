package proxy

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// The failure of an exchange with an upstream in the words of R-CUR-011 (Q-CUR-20): where the attempt failed (the step), the address
// asked without its query, the upstream's status, the first bytes of its answer and its Retry-After. The engine attaches them to the
// error of a failed exchange as the error's cause ([Exchange]); [Describe] turns any error of a fill into a [remotecuration.Failure]
// with its class and code. A client never sees them: the cause of an *errs.Error stays in the process (R-ARCH-023).

// excerptBytes is the length of an answer's excerpt (R-CUR-011).
const excerptBytes = 512

// Exchange is what a failed exchange with the upstream told: the cause of the engine's error.
type Exchange struct {
	Step remotecuration.FailureStep
	// Address is scheme, host, port and path of the request; the query is dropped (a signed address of a CDN carries a credential).
	Address string
	// Status is the upstream's status, 0 when no answer came.
	Status int
	// Excerpt is the first 512 bytes of a non-success answer's body, cleaned (R-CUR-011).
	Excerpt string
	// RetryAfter is the upstream's Retry-After, 0 when it named none.
	RetryAfter time.Duration
	cause      error
}

func (x *Exchange) Error() string {
	s := "proxy: the exchange with " + x.Address + " failed at " + string(x.Step)
	if x.Status != 0 {
		s += " with status " + strconv.Itoa(x.Status)
	}
	if x.cause != nil {
		s += ": " + x.cause.Error()
	}
	return s
}

// Unwrap returns the error the engine classified.
func (x *Exchange) Unwrap() error { return x.cause }

// addressOf is an address of a failure: without its query, its fragment and its user information (Q-CUR-20), in the stricter form of
// R-OPS-013 rule 7 (observability.ScrubURLPath, Q-OPS-426).
func addressOf(u *url.URL) string { return observability.ScrubURLPath(u) }

// answeredAddress is the address an answer came from, after redirects, in that form; fallback where the answer does not say.
func answeredAddress(resp *http.Response, fallback *url.URL) string {
	if resp != nil && resp.Request != nil && resp.Request.URL != nil {
		return addressOf(resp.Request.URL)
	}
	return addressOf(fallback)
}

// binaryMedia reports whether a declared media type is no text: an excerpt of it is not taken.
func binaryMedia(contentType string) bool {
	if contentType == "" {
		return false
	}
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	switch {
	case strings.HasPrefix(mt, "text/"), strings.HasSuffix(mt, "+json"), strings.HasSuffix(mt, "+xml"):
		return false
	case mt == "application/json", mt == "application/xml", mt == "application/problem+json", mt == "application/javascript":
		return false
	}
	return true
}

// cleanExcerpt cuts b at 512 bytes and replaces every byte outside printable ASCII and line ends by '?' (R-CUR-011), cuts the query
// of every address in it to "?…" (R-CUR-035), then scrubs it as free text: an upstream's error page or a refused document that names a
// signed address or echoes a credential keeps neither (R-OPS-013).
func cleanExcerpt(b []byte) string {
	if len(b) > excerptBytes {
		b = b[:excerptBytes]
	}
	out := make([]byte, len(b))
	for i, c := range b {
		switch {
		case c == '\n' || c == '\r' || c == '\t' || (c >= 0x20 && c < 0x7f):
			out[i] = c
		default:
			out[i] = '?'
		}
	}
	// The scrub reads the mark "…" as a query and redacts it; the second cut writes the mark again.
	return cutQueries(observability.Scrub(cutQueries(string(out))))
}

// cutQueries cuts the query and the fragment of every address in s to "?…" (R-CUR-035): an address runs from its "://" (or a JSON
// writer's ":\/\/") to the next blank, quote, angle bracket or backtick. A query is cut whatever its parameters are called, so a
// signature under a name no scrubber knows does not pass.
func cutQueries(s string) string {
	var b strings.Builder
	for {
		i, sep := strings.Index(s, "://"), 3
		if j := strings.Index(s, `:\/\/`); j >= 0 && (i < 0 || j < i) {
			i, sep = j, len(`:\/\/`)
		}
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		end := i + sep
		for end < len(s) && !strings.ContainsRune(" \t\r\n\"'<>`", rune(s[end])) {
			end++
		}
		if q := strings.IndexAny(s[i+sep:end], "?#"); q >= 0 {
			b.WriteString(s[:i+sep+q])
			b.WriteString("?…")
		} else {
			b.WriteString(s[:end])
		}
		s = s[end:]
	}
}

// excerptOf reads the excerpt of a non-success answer: sniffed are bytes of the body read before (the background throttle's sniff).
// An answer the upstream declared as binary has none.
func excerptOf(resp *http.Response, sniffed []byte) string {
	if resp == nil || binaryMedia(resp.Header.Get("Content-Type")) {
		return ""
	}
	b := sniffed
	if len(b) < excerptBytes && resp.Body != nil {
		more, _ := io.ReadAll(io.LimitReader(resp.Body, int64(excerptBytes-len(b))))
		b = append(append([]byte(nil), b...), more...)
	}
	return cleanExcerpt(b)
}

// stepOf is the step of a transport error (R-CUR-011): a name that does not resolve, a connection that is not made, a TLS handshake
// or certificate, a body that stopped arriving (idle), else the request.
func stepOf(err error, idle bool) remotecuration.FailureStep {
	var (
		dns    *net.DNSError
		op     *net.OpError
		unk    x509.UnknownAuthorityError
		host   x509.HostnameError
		inval  x509.CertificateInvalidError
		verify *tls.CertificateVerificationError
		rec    tls.RecordHeaderError
		alert  tls.AlertError
	)
	switch {
	case idle, errors.Is(err, io.ErrUnexpectedEOF):
		return remotecuration.StepBody
	case errors.As(err, &dns):
		return remotecuration.StepResolve
	case errors.As(err, &verify), errors.As(err, &unk), errors.As(err, &host), errors.As(err, &inval), errors.As(err, &rec),
		errors.As(err, &alert):
		return remotecuration.StepTLS
	case errors.Is(err, outbound.ErrEgressDenied), errors.Is(err, outbound.ErrSourceNetworkUnavailable), errors.Is(err, syscall.ECONNREFUSED):
		return remotecuration.StepConnect
	case errors.As(err, &op) && op.Op == "dial":
		return remotecuration.StepConnect
	}
	return remotecuration.StepRequest
}

// withExchange returns a copy of the engine's error whose cause carries what the exchange told.
func withExchange(e *errs.Error, x Exchange) *errs.Error {
	if e == nil {
		return nil
	}
	c := *e
	x.cause = e.Err
	c.Err = &x
	return &c
}

// Describe is the failure of R-CUR-011 and R-CUR-034 for an error of a background fill or of a client's fetch (Q-CUR-20): its class,
// whose it is (side), its step, its code and Quader's English sentence for a script and an administrator (a screen writes its own from
// the code, Q-CUR-169), where an exchange failed the address without its query, the status, the excerpt and the Retry-After, where
// Quader refused an address the upstream named, that address as the target, and where a bound of Quader's refused it, the bound.
//
// The class comes, in this order, from a bound mark anywhere in the error's cause chain (errs.WithBound: always Quader's bound), the
// row of the error's code ([codeRows]), and for a code that says only that something of the upstream failed (upstream_error,
// upstream_failed, an error of no shape of Quader's) from the attempt's last answer in ctx's [AttemptLog] (Q-CUR-311): a success the
// format refused is upstream_invalid at parse, any other status the class of its status. The caller sets the file, the attempt, the
// time and the retry decision.
//
// The failure keeps what the attempt saw (R-CUR-035): the exchanges of ctx's [AttemptLog] and the trace ID of ctx, the job's run's
// span or the client's request.
func Describe(ctx context.Context, err error) remotecuration.Failure {
	f := describe(ctx, err)
	f.Exchanges = AttemptLogOf(ctx).Exchanges()
	f.Trace = observability.RequestID(ctx)
	return f
}

// describe is [Describe] without what the attempt saw besides its last answer.
func describe(ctx context.Context, err error) remotecuration.Failure {
	f := remotecuration.Failure{Class: remotecuration.ClassInternal, Step: remotecuration.StepPlan, Code: errs.CodeInternal}
	if err == nil {
		return sided(f)
	}
	var x *Exchange
	exchanged := errors.As(err, &x)
	if exchanged {
		f.Step, f.Address, f.Status, f.Excerpt = x.Step, x.Address, x.Status, x.Excerpt
		f.RetryAfter = int(x.RetryAfter / time.Second)
	}
	var target *upstream.RefusedTarget
	if errors.As(err, &target) {
		f.Target = target.Address
	}
	if w, ok := describeWait(f, err); ok {
		return w
	}
	last, seen := AttemptLogOf(ctx).Last()
	ee, ok := errs.As(err)
	if ok {
		f.Code = ee.Code
	}
	engine := ""
	switch b, bounded := errs.BoundOf(err); {
	case bounded:
		// Quader's own bound refused what the upstream sent, whatever code a format's wrapper gave it (R-CUR-034): the wrapper's words
		// are the client's and are not repeated.
		f.Class, f.Step, f.Bound = remotecuration.ClassBound, remotecuration.StepBody, &remotecuration.FailureBound{Name: b.Name, Limit: b.Limit, Value: b.Value}
		if seen && last.Success() {
			f.Step = remotecuration.StepParse // counted in a document the format read
			answerFacts(&f, last)
		}
	case !ok:
		if !seen || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			f.Detail = "The download failed inside Quader: " + truncate(observability.Scrub(err.Error()), 300)
			return sided(f)
		}
		// An error of no shape of Quader's after an answer: the engine gives a format's such error the code upstream_error.
		f.Code = errs.CodeUpstreamError
		fromAnswer(&f, last)
	default:
		row, known := codeRows()[ee.Code]
		f.Class, f.Step = classOf(ee, f.Step)
		switch {
		case row.unspecific && !exchanged && seen:
			fromAnswer(&f, last)
		case !known && (ee.Kind == errs.Invalid || ee.Kind == errs.Unprocessable) && seen && last.Success():
			// A format's reader refused the document the upstream sent (a manifest that does not parse).
			f.Class, f.Step = remotecuration.ClassUpstreamInvalid, remotecuration.StepParse
			answerFacts(&f, last)
			refusedExcerpt(&f, last)
		case ee.Code == errs.CodeUpstreamBodyShort && seen:
			answerFacts(&f, last)
		case f.Class == remotecuration.ClassUpstreamInvalid && !exchanged && seen && last.Success():
			// A format's own code of a document it refused (npm_invalid_upstream_document): the answer it refused (R-CUR-035).
			answerFacts(&f, last)
			refusedExcerpt(&f, last)
		}
		if ee.RetryAfter > 0 && f.RetryAfter == 0 && f.Class == remotecuration.ClassUpstreamRateLimited {
			f.RetryAfter = int(ee.RetryAfter / time.Second)
		}
		engine = ee.Detail
		if f.Target != "" {
			engine = refusedSentence(f.Code)
		}
	}
	f = sided(f)
	f.Detail = describeDetail(f, engine)
	return f
}

// describeWait is the failure of an attempt that waited instead of failing: the circuit or the spool, the upstream's rate limit, a
// client's pre-emption. ok is false for any other error.
func describeWait(f remotecuration.Failure, err error) (remotecuration.Failure, bool) {
	var wait *BackgroundWait
	if errors.As(err, &wait) {
		f.Class, f.Step, f.Code, f.RetryAfter = remotecuration.ClassCircuitOpen, remotecuration.StepRequest, "circuit_open", int(wait.After/time.Second)
		if wait.Reason == WaitSpoolBusy {
			f.Class, f.Step, f.Code = remotecuration.ClassStorage, remotecuration.StepStore, "spool_busy"
		}
		f = sided(f)
		f.Detail = describeDetail(f, "")
		return f, true
	}
	if rl, ok := discover.AsRateLimited(err); ok {
		f.Class, f.Code = remotecuration.ClassUpstreamRateLimited, errs.CodeUpstreamRateLimited
		if f.Step == remotecuration.StepPlan {
			f.Step = remotecuration.StepStatus
		}
		if d, ok := rl.RetryAfter(); ok && d > 0 {
			f.RetryAfter = int(d / time.Second)
		}
		var answer *upstream.RateLimitError
		if errors.As(err, &answer) {
			limitAnswer(&f, answer.RateLimit)
		}
		f = sided(f)
		f.Detail = describeDetail(f, "")
		return f, true
	}
	if errors.Is(err, ErrPreempted) {
		f.Class, f.Step, f.Code = remotecuration.ClassUpstreamRateLimited, remotecuration.StepRequest, "preempted"
		f = sided(f)
		f.Detail = "A client's fetch took the repository's background slot; the next attempt goes on."
		return f, true
	}
	return f, false
}

// sided sets whose the failure is, from its class (R-CUR-034).
func sided(f remotecuration.Failure) remotecuration.Failure {
	f.Side = f.Class.Side()
	return f
}

// fromAnswer classifies an unspecific failure by the attempt's last answer (Q-CUR-311): a success the format refused is upstream_invalid
// at parse; any other status takes the class of its status (R-REPO-029's classifyStatus).
func fromAnswer(f *remotecuration.Failure, a Answer) {
	f.Step = remotecuration.StepStatus
	switch s := a.Status; {
	case a.Success():
		f.Class, f.Step = remotecuration.ClassUpstreamInvalid, remotecuration.StepParse
		refusedExcerpt(f, a)
	case s == http.StatusUnauthorized || s == http.StatusForbidden:
		f.Class = remotecuration.ClassUpstreamAuth
	case s == http.StatusNotFound || s == http.StatusGone:
		f.Class = remotecuration.ClassUpstreamNotFound
	case s == http.StatusTooManyRequests:
		f.Class = remotecuration.ClassUpstreamRateLimited
	case s == http.StatusInternalServerError, s == http.StatusBadGateway, s == http.StatusServiceUnavailable, s == http.StatusGatewayTimeout:
		f.Class = remotecuration.ClassUpstreamError
	default:
		f.Class = remotecuration.ClassUpstreamUnexpected
	}
	answerFacts(f, a)
}

// refusedExcerpt keeps the excerpt of a success the format refused (R-CUR-035), where no exchange named one: the first 512 bytes of a
// body not declared binary, cleaned as an error's.
func refusedExcerpt(f *remotecuration.Failure, a Answer) {
	if f.Excerpt == "" && len(a.head) > 0 {
		f.Excerpt = cleanExcerpt(a.head)
	}
}

// answerFacts adds what the attempt measured of an answer to its failure: the address and the status where no exchange named them,
// the bytes read and those announced.
func answerFacts(f *remotecuration.Failure, a Answer) {
	if f.Address == "" {
		f.Address = a.Address
	}
	if f.Status == 0 {
		f.Status = a.Status
	}
	f.Received = a.Received
	if a.Expected >= 0 {
		f.Expected = a.Expected
	}
}

// refusedSentence is the sentence of an address the upstream named and Quader refused, in place of the engine's, which names it: the
// address is the upstream's word and travels as the target, which the API gives only to whom may read what the upstream wrote, while
// every reader of the queue reads the sentence (remote-curation.md Q-CUR-268).
func refusedSentence(code string) string {
	if code == errs.CodeInsecureRedirect {
		return "The upstream named a cleartext address, and an https upstream is never left for cleartext; the failure's target is that address."
	}
	return "The upstream named a host that is neither its own nor one of the repository's extraHosts, so no request went there; the failure's target is that host."
}

// limitAnswer adds what a rate-limit answer told to its failure (R-CUR-011, Q-CUR-174): its status, the address asked without its
// query, the excerpt of its body (none for a body the upstream declared binary) and the headers of the limit, where the exchange did
// not name them already.
func limitAnswer(f *remotecuration.Failure, rl upstream.RateLimit) {
	if f.Status == 0 {
		f.Status = rl.Status
	}
	if f.Address == "" {
		f.Address = rl.Address
	}
	if f.Excerpt == "" && len(rl.Body) > 0 && !binaryMedia(rl.ContentType) {
		f.Excerpt = cleanExcerpt(rl.Body)
	}
	f.Headers = rl.Headers
}

// codeRow is the class of a code and its step where no exchange named one (R-CUR-034 "Every code has its row").
type codeRow struct {
	class remotecuration.FailureClass
	step  remotecuration.FailureStep
	// fixed: the step is the row's whatever an exchange named.
	fixed bool
	// unspecific: the code says only that something of the upstream failed; the attempt's last answer decides (Q-CUR-311).
	unspecific bool
}

// codeRows is the classification of every code the engine or a format raises with an upstream kind, and of the engine's own refusals
// (R-CUR-011, R-CUR-034). TestR_CUR_034_EveryUpstreamCodeHasItsClass fails a code raised with an upstream kind that has no row. A
// function, not a variable: no package state outside the allowed packages (R-ARCH-032); it is read only when a download failed.
func codeRows() map[string]codeRow {
	return map[string]codeRow{
		errs.CodeNotFound:            {class: remotecuration.ClassUpstreamNotFound, step: remotecuration.StepStatus},
		errs.CodeUpstreamAuthFailed:  {class: remotecuration.ClassUpstreamAuth, step: remotecuration.StepStatus},
		errs.CodeUpstreamRateLimited: {class: remotecuration.ClassUpstreamRateLimited, step: remotecuration.StepStatus},
		errs.CodeUpstreamError:       {class: remotecuration.ClassUpstreamError, step: remotecuration.StepStatus, unspecific: true},
		errs.CodeUpstreamFailed:      {class: remotecuration.ClassUpstreamError, step: remotecuration.StepRequest, unspecific: true},
		// Raised where a copy reads its source repository, never by a download's attempt: they keep the upstream's error.
		errs.CodeHelmProvenanceUnavailable: {class: remotecuration.ClassUpstreamError, step: remotecuration.StepRequest},
		errs.CodePyPIPageStale:             {class: remotecuration.ClassUpstreamError, step: remotecuration.StepRequest},

		errs.CodeUpstreamUnexpectedStatus: {class: remotecuration.ClassUpstreamUnexpected, step: remotecuration.StepStatus},
		errs.CodeTooManyRedirects:         {class: remotecuration.ClassUpstreamUnexpected, step: remotecuration.StepStatus},
		errs.CodeInsecureRedirect:         {class: remotecuration.ClassUpstreamUnexpected, step: remotecuration.StepStatus},
		errs.CodeForeignHostDenied:        {class: remotecuration.ClassUpstreamUnexpected, step: remotecuration.StepStatus},
		errs.CodeUpstreamPackageMismatch:  {class: remotecuration.ClassUpstreamUnexpected, step: remotecuration.StepStatus},

		errs.CodeNPMInvalidUpstreamDocument:   {class: remotecuration.ClassUpstreamInvalid, step: remotecuration.StepParse},
		errs.CodeNuGetInvalidUpstreamDocument: {class: remotecuration.ClassUpstreamInvalid, step: remotecuration.StepParse},
		errs.CodeDebReleaseInvalid:            {class: remotecuration.ClassUpstreamInvalid, step: remotecuration.StepParse},

		errs.CodeUpstreamUnreachable:      {class: remotecuration.ClassNetwork, step: remotecuration.StepConnect},
		errs.CodeUpstreamTimeout:          {class: remotecuration.ClassNetwork, step: remotecuration.StepConnect},
		errs.CodeSourceNetworkUnavailable: {class: remotecuration.ClassNetwork, step: remotecuration.StepConnect},
		errs.CodeUpstreamBodyShort:        {class: remotecuration.ClassNetwork, step: remotecuration.StepBody},

		errs.CodeTLSUntrusted:              {class: remotecuration.ClassTLS, step: remotecuration.StepTLS},
		errs.CodeUpstreamTLSFailed:         {class: remotecuration.ClassTLS, step: remotecuration.StepTLS},
		errs.CodeUpstreamSSHHostKeyRefused: {class: remotecuration.ClassTLS, step: remotecuration.StepTLS},

		errs.CodeEgressDenied: {class: remotecuration.ClassEgressDenied, step: remotecuration.StepConnect},

		errs.CodeUpstreamSecretUnavailable: {class: remotecuration.ClassConfiguration, step: remotecuration.StepRequest},
		errs.CodeUpstreamLoop:              {class: remotecuration.ClassConfiguration, step: remotecuration.StepRequest},
		errs.CodeCertificateHostRefused:    {class: remotecuration.ClassConfiguration, step: remotecuration.StepRequest},

		errs.CodeUpstreamIntegrityMismatch:   {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeUpstreamDigestMissing:       {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeOCIDigestInvalid:            {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeOCISizeInvalid:              {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeDebUpstreamSignatureInvalid: {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeAPKUpstreamSignatureInvalid: {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeAPKIdentityMismatch:         {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeRPMUpstreamSignatureInvalid: {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeVSXUpstreamSignatureInvalid: {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeDebIndexMismatch:            {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeTerraformUpstreamUnverified: {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},

		errs.CodeUpstreamContentTypeBlocked:   {class: remotecuration.ClassContentRefused, step: remotecuration.StepVerify},
		errs.CodeContentRefused:               {class: remotecuration.ClassContentRefused, step: remotecuration.StepVerify},
		errs.CodeTerraformModuleSourceRefused: {class: remotecuration.ClassContentRefused, step: remotecuration.StepVerify},

		errs.CodeVulnerabilityBlocked:     {class: remotecuration.ClassGateRefused, step: remotecuration.StepGate, fixed: true},
		errs.CodeVulnerabilityDataMissing: {class: remotecuration.ClassGateRefused, step: remotecuration.StepGate, fixed: true},
		errs.CodePopulateNotPermitted:     {class: remotecuration.ClassGateRefused, step: remotecuration.StepGate, fixed: true},

		errs.CodeUpstreamItemTooLarge:    {class: remotecuration.ClassBound, step: remotecuration.StepBody},
		errs.CodeTooLarge:                {class: remotecuration.ClassBound, step: remotecuration.StepBody},
		errs.CodeNPMTooLarge:             {class: remotecuration.ClassBound, step: remotecuration.StepBody},
		errs.CodeCatalogueAnswerTooLarge: {class: remotecuration.ClassBound, step: remotecuration.StepBody},

		errs.CodeObjectStoreUnavail: {class: remotecuration.ClassStorage, step: remotecuration.StepStore, fixed: true},
		errs.CodeDatabaseTimeout:    {class: remotecuration.ClassStorage, step: remotecuration.StepStore, fixed: true},
		errs.CodeQuotaExceeded:      {class: remotecuration.ClassStorage, step: remotecuration.StepStore, fixed: true},

		errs.CodeNotCachedOffline:       {class: remotecuration.ClassCircuitOpen, step: remotecuration.StepRequest},
		errs.CodeUpstreamAssumedOffline: {class: remotecuration.ClassCircuitOpen, step: remotecuration.StepRequest},
		errs.CodeNotCachedOnlyIfCached:  {class: remotecuration.ClassCircuitOpen, step: remotecuration.StepRequest},
	}
}

// classOf maps the engine's code to the class of R-CUR-011 and, where no exchange named it, the step; a code without a row takes the
// class of its kind (an error of a reader's or of Quader's own kind is internal, bound or storage).
func classOf(ee *errs.Error, step remotecuration.FailureStep) (remotecuration.FailureClass, remotecuration.FailureStep) {
	at := func(s remotecuration.FailureStep) remotecuration.FailureStep {
		if step == remotecuration.StepPlan {
			return s
		}
		return step
	}
	if row, ok := codeRows()[ee.Code]; ok {
		if row.fixed {
			return row.class, row.step
		}
		return row.class, at(row.step)
	}
	switch ee.Kind {
	case errs.UpstreamFailed:
		return remotecuration.ClassUpstreamError, at(remotecuration.StepRequest)
	case errs.UpstreamTimeout:
		return remotecuration.ClassNetwork, at(remotecuration.StepRequest)
	case errs.InsufficientStorage:
		return remotecuration.ClassStorage, remotecuration.StepStore
	case errs.TooLarge:
		return remotecuration.ClassBound, at(remotecuration.StepBody) // a reader's size bound of a document is Quader's
	}
	return remotecuration.ClassInternal, step
}

// describeDetail is Quader's sentence for a person (R-CUR-011, R-CUR-034): what failed, whose it was (the upstream, the connection or
// Quader itself), and what helps or whether another attempt can end otherwise. A refusal of Quader's never reads as the upstream's.
func describeDetail(f remotecuration.Failure, engine string) string {
	where := f.Address
	if u, err := url.Parse(f.Address); err == nil && u.Host != "" {
		where = u.Host
	}
	s := classSentence(f, where)
	if engine != "" {
		s += " " + engine
	}
	switch f.Recourse(false) {
	case remotecuration.RetryMayPass:
		if f.Class != remotecuration.ClassUpstreamRateLimited && f.Class != remotecuration.ClassCircuitOpen && f.Class != remotecuration.ClassStorage {
			s += " A later attempt may succeed."
		}
	case remotecuration.RetryRepeats:
		if f.Code != remotecuration.CodeDownloadTimeout {
			s += " Another attempt ends the same."
		}
	}
	if f.Address != "" {
		s += " The address asked was " + f.Address + " (a query is never shown)."
	}
	return s
}

// classSentence is the first sentence of a failure: what failed and whose it was.
func classSentence(f remotecuration.Failure, where string) string {
	status := ""
	if f.Status != 0 {
		status = " (status " + strconv.Itoa(f.Status) + ")"
	}
	switch f.Class {
	case remotecuration.ClassUpstreamNotFound:
		return orUpstream(where) + " does not have the file."
	case remotecuration.ClassUpstreamAuth:
		return orUpstream(where) + " refused the repository's credentials" + status + "; check the remote's credentials."
	case remotecuration.ClassUpstreamRateLimited:
		s := orUpstream(where) + " is rate limiting Quader" + status
		if f.RetryAfter > 0 {
			s += " and asked to wait " + strconv.Itoa(f.RetryAfter) + " s"
		}
		return s + "; Quader asks again after the wait, and the wait is no failed attempt of the file."
	case remotecuration.ClassUpstreamError:
		return orUpstream(where) + " answered with an error of its own" + status + "."
	case remotecuration.ClassUpstreamUnexpected:
		return orUpstream(where) + " answered in a way Quader does not act on" + status + "."
	case remotecuration.ClassUpstreamInvalid:
		return orUpstream(where) + " answered with a success" + status + ", and what it sent" + bytesOf(f) + " is not what the format's protocol says."
	case remotecuration.ClassIntegrity:
		return orUpstream(where) + " sent bytes that do not match what they are checked against."
	case remotecuration.ClassNetwork:
		if f.Code == errs.CodeUpstreamBodyShort {
			return "The connection to " + orTheUpstream(where) + " ended before the whole answer arrived" + bytesOf(f) + "."
		}
		return "The connection to " + orTheUpstream(where) + " failed at the step " + string(f.Step) + "; check the address, the network and the proxy settings."
	case remotecuration.ClassTLS:
		if f.Code == errs.CodeTLSUntrusted {
			return "The TLS certificate of " + orTheUpstream(where) + " is not trusted by this installation; add its CA to proxy.outbound.tls.ca_files."
		}
		return "The secure connection to " + orTheUpstream(where) + " failed."
	case remotecuration.ClassEgressDenied:
		return "Quader's egress address policy refuses the address of " + orTheUpstream(where) + " (proxy.outbound.address_policy)."
	case remotecuration.ClassConfiguration:
		return "The remote's own configuration stops the request; a Maintainer or an administrator corrects it in the repository's settings."
	case remotecuration.ClassContentRefused:
		return "Quader refuses what " + orTheUpstream(where) + " sent for this file."
	case remotecuration.ClassGateRefused:
		return "A gate of Quader refused the file before it was fetched."
	case remotecuration.ClassCircuitOpen:
		return "Quader holds the upstream as unavailable for now (its circuit is open or the repository is offline); the next attempt waits for it."
	case remotecuration.ClassBound:
		if b := f.Bound; b != nil {
			return "Quader does not take this: " + thousands(b.Value) + " " + b.Name + ", more than the " + thousands(b.Limit) + " it reads."
		}
		return "Quader stopped the download at a bound of its own."
	case remotecuration.ClassStorage:
		return "Quader could not store the file."
	}
	return "The download failed inside Quader at the step " + string(f.Step) + "."
}

// bytesOf is " (100 of 300 bytes)", " (300 bytes)" or "" for a failure that counted none.
func bytesOf(f remotecuration.Failure) string {
	switch {
	case f.Expected > 0:
		return " (" + thousands(f.Received) + " of " + thousands(f.Expected) + " bytes)"
	case f.Received > 0:
		return " (" + thousands(f.Received) + " bytes)"
	}
	return ""
}

// thousands writes n with a comma between each group of three digits: 12,000.
func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		return "-" + s
	}
	return s
}

func orTheUpstream(host string) string {
	if host == "" {
		return "the upstream"
	}
	return host
}

func orUpstream(host string) string {
	if host == "" {
		return "The upstream"
	}
	return host
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// ClientFailures is the recorder of clients' failed fetches (R-CUR-011, Q-CUR-19): internal/remotecuration/queue implements it, at
// most one write per repository and file per replica and minute.
type ClientFailures interface {
	ClientFailure(ctx context.Context, repoID int64, name, version, file string, f remotecuration.Failure)
}

// clientFailure records the failure of a client's fetch; a background request's failure is its run's, and a 404 is the negative
// cache's (R-REPO-028).
func (f *fetcher) clientFailure(ctx context.Context, err error) {
	rec := f.e.o.ClientFailures
	if rec == nil || err == nil || f.rq.background() || f.rq.Remote.ID() == 0 {
		return
	}
	if ee, ok := errs.As(err); ok && (ee.Code == errs.CodeShuttingDown || ee.Kind == errs.NotFound) {
		return
	}
	rec.ClientFailure(context.WithoutCancel(ctx), f.rq.Remote.ID(), f.rq.Package, f.rq.Version, f.rq.Path, Describe(ctx, err))
}
