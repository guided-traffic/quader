package proxy

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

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
	mt := mediaType(contentType)
	switch {
	case mt == "": // names no type: nothing says that it is binary
		return false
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
	)
	_, alerted := outbound.RemoteAlert(err)
	switch {
	case idle, errors.Is(err, io.ErrUnexpectedEOF):
		return remotecuration.StepBody
	case errors.As(err, &dns):
		return remotecuration.StepResolve
	case errors.As(err, &verify), errors.As(err, &unk), errors.As(err, &host), errors.As(err, &inval), errors.As(err, &rec),
		alerted:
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
// The class comes, in this order, from a bound mark anywhere in the error's cause chain (errs.WithBound: always Quader's bound), from
// what a reader of Quader's refused under the code of a format's wrapper (errs.RefusalOf, Q-CUR-46470: always Quader's), from the row
// of the error's code ([codeRows]), and for a code that says only that something of the upstream failed (upstream_error,
// upstream_failed, an error of no shape of Quader's) from the attempt's last answer in ctx's [AttemptLog] (Q-CUR-311): a success the
// format refused is upstream_invalid at parse, any other status the class of its status. The caller sets the file, the attempt, the
// time and the retry decision.
//
// The failure keeps what the attempt saw (R-CUR-035): the exchanges of ctx's [AttemptLog] and the trace ID of ctx, the job's run's
// span or the client's request. A background fetch that should restore a stored copy Quader could not read begins its sentence with
// that cause, as a client's does (refetchError, Q-REPO-702).
func Describe(ctx context.Context, err error) remotecuration.Failure {
	f := describe(ctx, err)
	if re := (*refetchError)(nil); errors.As(err, &re) {
		f.Detail = strings.TrimSpace(remotecuration.RefetchCause(re.damage) + " " + f.Detail) // why the upstream was asked (Q-REPO-702)
	}
	log := AttemptLogOf(ctx)
	f.Exchanges = log.Exchanges()
	f.ContinuedFrom, f.Restarted = log.resumption()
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
		raised := b.Raised()
		f.Class, f.Bound = remotecuration.ClassBound, &remotecuration.FailureBound{
			Key: b.Key.String(), Limit: b.Limit, Value: b.Value, RaisedBy: raised.By, Setting: raised.Setting,
		}
		if !exchanged {
			f.Step = boundStep(b.Key, seen && last.Success())
		}
		if seen && last.Success() && b.Key != errs.BoundUpstreamHeadBytes {
			answerFacts(&f, last)
		}
		if b.Entry != "" { // the upstream's word: in the detail alone, never in the plain sentence nor in the bound
			engine = remotecuration.AtEntry(observability.Scrub(b.Entry))
		}
	case ok && !exchanged && refusedByReader(&f, ee, err):
		if seen && last.Success() {
			answerFacts(&f, last)
			if row, known := codeRows()[ee.Code]; !known || row.unspecific {
				refusedExcerpt(&f, last)
			}
		}
		engine = f.Detail
	case !ok:
		if !seen || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			f.Detail = "The download failed inside Quader: " + truncate(observability.Scrub(err.Error()), 300)
			return sided(f)
		}
		// An error of no shape of Quader's after an answer: the engine gives a format's such error the code upstream_error.
		f.Code = errs.CodeUpstreamError
		fromAnswer(&f, last)
	default:
		byCode(&f, ee, exchanged, last, seen)
		engine = ee.Detail
		if f.Target != "" {
			engine = refusedSentence(f.Code)
		}
	}
	f = sided(f)
	f.Detail = describeDetail(f, engine)
	return f
}

// refusedByReader gives f the class of what a reader of Quader's refused of the answer (errs.RefusalOf, Q-CUR-46470), with the reader's
// own words as f's detail, and reports whether it did: where the code of the format's answer says only that something of the upstream
// failed, names another package, or has no row and is a reader's. A code with a row of its own (an integrity check, a gate, a format's
// invalid document) keeps it.
func refusedByReader(f *remotecuration.Failure, ee *errs.Error, err error) bool {
	row, known := codeRows()[ee.Code]
	switch {
	case known && !row.unspecific && ee.Code != errs.CodeUpstreamPackageMismatch && ee.Code != errs.CodeContentRefused:
		return false
	case !known && ee.Kind != errs.Invalid && ee.Kind != errs.Unprocessable:
		return false
	}
	refusal, ok := errs.RefusalOf(err)
	if !ok {
		return false
	}
	f.Class, f.Step, f.Code = remotecuration.ClassContentRefused, remotecuration.StepParse, errs.CodeContentRefused
	f.Detail = readerSays(refusal.Detail)
	return true
}

// readerSays is a reader's refusal as a sentence after another: a reader words it as a sentence, or as a clause without a capital letter
// and without a full stop.
func readerSays(detail string) string {
	detail = strings.TrimSpace(observability.Scrub(detail))
	if detail == "" {
		return ""
	}
	if !strings.HasSuffix(detail, ".") {
		detail += "."
	}
	if r, _ := utf8.DecodeRuneInString(detail); !unicode.IsUpper(r) {
		detail = "The reason: " + detail
	}
	return detail
}

// boundStep is the step of a refusal at a bound that no exchange names. answered says that the attempt's last answer was a success.
func boundStep(key errs.BoundKey, answered bool) remotecuration.FailureStep {
	switch key {
	case errs.BoundUpstreamHeadBytes:
		return remotecuration.StepRequest // the request got no answer: one seen before is another request's
	case errs.BoundRepositoryArtifactBytes, errs.BoundInstallationArtifactBytes, errs.BoundSpoolBytes, errs.BoundStagedFillBytes,
		errs.BoundStagedFillPartsBytes, errs.BoundRoleArchiveBytes:
		return remotecuration.StepBody // the size of the file, whoever reads it
	}
	if answered || key.OfArchive() { // an archive's also of a refusal the replica remembers and answers without asking (Q-REPO-744)
		return remotecuration.StepParse // counted in what the format read
	}
	return remotecuration.StepBody
}

// byCode gives f the class and the step of its error's code, and where the code or the class rests on the attempt's last answer, that
// answer's facts.
func byCode(f *remotecuration.Failure, ee *errs.Error, exchanged bool, last Answer, seen bool) {
	row, known := codeRows()[ee.Code]
	f.Class, f.Step = classOf(ee, f.Step)
	switch {
	case row.unspecific && !exchanged && seen:
		fromAnswer(f, last)
	case !known && (ee.Kind == errs.Invalid || ee.Kind == errs.Unprocessable) && seen && last.Success():
		// A format's reader refused the document the upstream sent (a manifest that does not parse).
		f.Class, f.Step = remotecuration.ClassUpstreamInvalid, remotecuration.StepParse
		answerFacts(f, last)
		refusedExcerpt(f, last)
	case ee.Kind == errs.Forbidden && ee.Code == errs.CodeForbidden && !exchanged && seen:
		// A format read a refusal of access in the answer, from its status or from its document, and answers it as its own 403
		// (R-REPO-078 rule 3): the upstream gives the repository's account no access, and another attempt ends the same.
		f.Class, f.Step = remotecuration.ClassUpstreamAuth, remotecuration.StepStatus
		if last.Success() {
			f.Step = remotecuration.StepParse
		}
		answerFacts(f, last)
	case ee.Code == errs.CodeUpstreamBodyShort && seen, ee.Code == errs.CodeUpstreamMoved && seen,
		ee.Code == errs.CodeUpstreamPackageRenamed && seen:
		answerFacts(f, last)
	case (f.Class == remotecuration.ClassIntegrity || ee.Code == errs.CodeUpstreamPackageMismatch) && !exchanged && seen && last.Success():
		answerFacts(f, last) // the answer whose bytes do not hold
	case f.Class == remotecuration.ClassUpstreamInvalid && !exchanged && seen && last.Success():
		// A format's own code of a document it refused (npm_invalid_upstream_document): the answer it refused (R-CUR-035).
		answerFacts(f, last)
		refusedExcerpt(f, last)
	}
	if ee.RetryAfter > 0 && f.RetryAfter == 0 && f.Class == remotecuration.ClassUpstreamRateLimited {
		f.RetryAfter = int(ee.RetryAfter / time.Second)
	}
}

// describeWait is the failure of an attempt that waited instead of failing: the circuit, the pause the upstream asked for, the remote's pace, the spool or the replica's
// memory, the upstream's rate limit, a client's pre-emption. ok is false for any other error.
func describeWait(f remotecuration.Failure, err error) (remotecuration.Failure, bool) {
	var wait *BackgroundWait
	if errors.As(err, &wait) {
		f.Class, f.Step, f.Code, f.RetryAfter = remotecuration.ClassCircuitOpen, remotecuration.StepRequest, "circuit_open", int(wait.After/time.Second)
		switch wait.Reason {
		case WaitUpstreamPause:
			f.Code = errs.CodeUpstreamPause
		case WaitSpoolBusy:
			f.Class, f.Step, f.Code = remotecuration.ClassStorage, remotecuration.StepStore, "spool_busy"
		case WaitServerBusy:
			f.Class, f.Step, f.Code = remotecuration.ClassInternal, remotecuration.StepParse, errs.CodeServerBusy
		case WaitPace:
			f.Class, f.Code = remotecuration.ClassBound, errs.CodeUpstreamPaced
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
		f.Class, f.Step, f.Code = remotecuration.ClassInternal, remotecuration.StepRequest, remotecuration.CodePreempted
		f = sided(f)
		f.Detail = describeDetail(f, "")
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

		errs.CodeUpstreamUnexpectedStatus: {class: remotecuration.ClassUpstreamUnexpected, step: remotecuration.StepStatus},
		errs.CodeTooManyRedirects:         {class: remotecuration.ClassUpstreamUnexpected, step: remotecuration.StepStatus},
		errs.CodeInsecureRedirect:         {class: remotecuration.ClassUpstreamUnexpected, step: remotecuration.StepStatus},
		errs.CodeForeignHostDenied:        {class: remotecuration.ClassUpstreamUnexpected, step: remotecuration.StepStatus},
		errs.CodeUpstreamPackageMismatch:  {class: remotecuration.ClassUpstreamUnexpected, step: remotecuration.StepStatus},
		errs.CodeUpstreamMoved:            {class: remotecuration.ClassUpstreamUnexpected, step: remotecuration.StepStatus},
		errs.CodeUpstreamPackageRenamed:   {class: remotecuration.ClassUpstreamUnexpected, step: remotecuration.StepStatus},

		errs.CodeNPMInvalidUpstreamDocument:   {class: remotecuration.ClassUpstreamInvalid, step: remotecuration.StepParse},
		errs.CodeNuGetInvalidUpstreamDocument: {class: remotecuration.ClassUpstreamInvalid, step: remotecuration.StepParse},
		errs.CodeDebReleaseInvalid:            {class: remotecuration.ClassUpstreamInvalid, step: remotecuration.StepParse},

		errs.CodeUpstreamUnreachable:      {class: remotecuration.ClassNetwork, step: remotecuration.StepConnect},
		errs.CodeUpstreamTimeout:          {class: remotecuration.ClassNetwork, step: remotecuration.StepConnect},
		errs.CodeSourceNetworkUnavailable: {class: remotecuration.ClassNetwork, step: remotecuration.StepConnect},
		errs.CodeUpstreamBodyShort:        {class: remotecuration.ClassNetwork, step: remotecuration.StepBody},

		errs.CodeTLSUntrusted:              {class: remotecuration.ClassTLS, step: remotecuration.StepTLS},
		errs.CodeUpstreamTLSFailed:         {class: remotecuration.ClassTLS, step: remotecuration.StepTLS},
		errs.CodeOutboundProxyTLSFailed:    {class: remotecuration.ClassTLS, step: remotecuration.StepTLS},
		errs.CodeUpstreamSSHHostKeyRefused: {class: remotecuration.ClassTLS, step: remotecuration.StepTLS},

		errs.CodeEgressDenied: {class: remotecuration.ClassEgressDenied, step: remotecuration.StepConnect},

		errs.CodeUpstreamSecretUnavailable: {class: remotecuration.ClassConfiguration, step: remotecuration.StepRequest},
		errs.CodeUpstreamLoop:              {class: remotecuration.ClassConfiguration, step: remotecuration.StepRequest},
		errs.CodeCertificateHostRefused:    {class: remotecuration.ClassConfiguration, step: remotecuration.StepRequest},

		errs.CodeUpstreamIntegrityMismatch:   {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeOCIDigestInvalid:            {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeOCISizeInvalid:              {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeDebUpstreamSignatureInvalid: {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeAPKUpstreamSignatureInvalid: {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeAPKIdentityMismatch:         {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeRPMUpstreamSignatureInvalid: {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeVSXUpstreamSignatureInvalid: {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeVSXUpstreamKeyUntrusted:     {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeHexUpstreamUnverified:       {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeDebIndexMismatch:            {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},
		errs.CodeTerraformUpstreamUnverified: {class: remotecuration.ClassIntegrity, step: remotecuration.StepVerify},

		errs.CodeUpstreamContentTypeBlocked:   {class: remotecuration.ClassContentRefused, step: remotecuration.StepVerify},
		errs.CodeContentRefused:               {class: remotecuration.ClassContentRefused, step: remotecuration.StepParse},
		errs.CodeTerraformModuleSourceRefused: {class: remotecuration.ClassContentRefused, step: remotecuration.StepVerify},

		errs.CodeVulnerabilityBlocked:     {class: remotecuration.ClassGateRefused, step: remotecuration.StepGate, fixed: true},
		errs.CodeVulnerabilityDataMissing: {class: remotecuration.ClassGateRefused, step: remotecuration.StepGate, fixed: true},
		errs.CodePopulateNotPermitted:     {class: remotecuration.ClassGateRefused, step: remotecuration.StepGate, fixed: true},
		// The repository's checksum policy, decided before the file is asked for: no byte of the upstream's was compared (R-REPO-041).
		errs.CodeUpstreamDigestMissing: {class: remotecuration.ClassGateRefused, step: remotecuration.StepGate, fixed: true},

		errs.CodeUpstreamItemTooLarge:    {class: remotecuration.ClassBound, step: remotecuration.StepBody},
		errs.CodeTooLarge:                {class: remotecuration.ClassBound, step: remotecuration.StepBody},
		errs.CodeNPMTooLarge:             {class: remotecuration.ClassBound, step: remotecuration.StepBody},
		errs.CodeCatalogueAnswerTooLarge: {class: remotecuration.ClassBound, step: remotecuration.StepBody},
		errs.CodeUpstreamPaced:           {class: remotecuration.ClassBound, step: remotecuration.StepRequest},

		errs.CodeObjectStoreUnavail: {class: remotecuration.ClassStorage, step: remotecuration.StepStore, fixed: true},
		errs.CodeDatabaseTimeout:    {class: remotecuration.ClassStorage, step: remotecuration.StepStore, fixed: true},
		errs.CodeChangeInProgress:   {class: remotecuration.ClassStorage, step: remotecuration.StepStore, fixed: true},
		errs.CodeRepositoryBusy:     {class: remotecuration.ClassStorage, step: remotecuration.StepStore, fixed: true},
		errs.CodeQuotaExceeded:      {class: remotecuration.ClassStorage, step: remotecuration.StepStore, fixed: true},

		errs.CodeNotCachedOffline:       {class: remotecuration.ClassCircuitOpen, step: remotecuration.StepRequest},
		errs.CodeUpstreamAssumedOffline: {class: remotecuration.ClassCircuitOpen, step: remotecuration.StepRequest},
		errs.CodeUpstreamPause:          {class: remotecuration.ClassCircuitOpen, step: remotecuration.StepRequest},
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

// describeDetail is Quader's sentence for a person (R-CUR-011, R-CUR-034): [remotecuration.Failure.Sentence] with the host asked, then
// the address asked without its query.
func describeDetail(f remotecuration.Failure, engine string) string {
	where := f.Address
	if u, err := url.Parse(f.Address); err == nil && u.Host != "" {
		where = u.Host
	}
	s := f.Sentence(where, engine)
	if f.Address != "" {
		s += " The address asked was " + f.Address + " (a query is never shown)."
	}
	return s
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
// cache's (R-REPO-028). A replica without room in its memory (server_busy, architecture.md Q-ARCH-1566) and the shutdown, also where it
// ended a format's read, are Quader's own and no failed download. A fetch that should restore a stored copy Quader could not read says
// so first: the damaged or missing copy is why the upstream was asked (Q-REPO-701).
func (f *fetcher) clientFailure(ctx context.Context, err error) {
	rec := f.e.o.ClientFailures
	if rec == nil || err == nil || f.rq.background() || f.rq.Remote.ID() == 0 {
		return
	}
	if ee, ok := errs.As(err); ok && (ee.Code == errs.CodeShuttingDown || ee.Code == errs.CodeServerBusy || ee.Kind == errs.NotFound) {
		return
	}
	if ctx.Err() != nil && errors.Is(err, context.Canceled) {
		return
	}
	fl := Describe(ctx, err)
	if f.st != nil && f.st.damage != "" {
		fl.Detail = remotecuration.RefetchCause(f.st.damage) + " " + fl.Detail
	}
	rec.ClientFailure(context.WithoutCancel(ctx), f.rq.Remote.ID(), f.rq.Package, f.rq.Version, f.rq.Path, fl)
}

// DownloadRefused records a client's download that the format refused itself after the upstream answered
// (formats.RemoteFetcher.DownloadRefused, api-and-ui.md R-UI-299): every exchange before the refusal ended well, so no fetch recorded a failure.
func (e *Engine) DownloadRefused(ctx context.Context, rq Request, err error) {
	(&fetcher{e: e, rq: rq}).clientFailure(ctx, err)
}

// refetchError is the failure of a background request's fetch that should restore a stored copy Quader could not read (damage, its
// blob's content state): a mirror's pass or a row of the download queue, which [Describe] begins with that cause as a client's failure
// begins with it (Q-REPO-702). It is err for every other reader.
type refetchError struct {
	damage string
	err    error
}

func (e *refetchError) Error() string { return e.err.Error() }
func (e *refetchError) Unwrap() error { return e.err }

// refetching marks err as the failure of a fetch that should restore a lost item (damage, its blob's content state, not empty); any
// other err stays.
func refetching(damage string, err error) error {
	if damage == "" || err == nil {
		return err
	}
	return &refetchError{damage: damage, err: err}
}
