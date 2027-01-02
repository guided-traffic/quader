// Package errs is the error model every component uses (R-ARCH-023).
//
// A component returns an *Error with a Kind, a stable Code and a Detail that is
// safe to show a caller. Only an *Error is rendered to a client; any other
// error becomes Internal with the generic code "internal". Cause and Op are
// for logs and never leave the process.
package errs

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Kind classifies an error and fixes its HTTP status.
type Kind uint8

// The kinds of R-ARCH-023. Internal is the zero value on purpose: an error
// nobody classified is an internal error.
const (
	Internal             Kind = iota
	Invalid                   // 400; 422 when the body parsed but failed validation
	Unauthenticated           // 401 + WWW-Authenticate
	Forbidden                 // 403
	NotFound                  // 404
	MethodNotAllowed          // 405 + Allow
	Conflict                  // 409
	PreconditionFailed        // 412
	TooLarge                  // 413
	Unsupported               // 415
	RateLimited               // 429 + Retry-After
	InsufficientStorage       // 507
	Unavailable               // 503 + Retry-After
	UpstreamFailed            // 502
	UpstreamTimeout           // 504
	Misdirected               // 421: the request's host is not one this endpoint answers for (R-EP-003)
	Unprocessable             // 422 without field errors: a state or name rule refused a well-formed request (R-API-014, R-API-004)
	PreconditionRequired      // 428: the operation needs If-Match (R-API-012)
	RangeNotSatisfiable       // 416 + Content-Range: bytes */size, set by the caller (R-STOR-012)
	NotImplemented            // 501: the protocol defines the operation and this server does not implement it (R-NPM-001)
)

// StatusClientClosed is the status logged for a request whose client went away.
// It is never sent: a cancelled client context is not an error (R-ARCH-023).
const StatusClientClosed = 499

// ClientLeft reports whether the client of the request ctx belongs to has gone: the server ends the context of a connection that closed
// without a cause. A deadline, and a stage that ended the context with a cause of its own, is not the client's leaving.
func ClientLeft(ctx context.Context) bool {
	return ctx.Err() != nil && errors.Is(context.Cause(ctx), context.Canceled)
}

// String returns the lower-case kind name used in logs.
func (k Kind) String() string {
	switch k {
	case Internal:
		return "internal"
	case Invalid:
		return "invalid"
	case Unauthenticated:
		return "unauthenticated"
	case Forbidden:
		return "forbidden"
	case NotFound:
		return "not_found"
	case MethodNotAllowed:
		return "method_not_allowed"
	case Conflict:
		return "conflict"
	case PreconditionFailed:
		return "precondition_failed"
	case TooLarge:
		return "too_large"
	case Unsupported:
		return "unsupported"
	case RateLimited:
		return "rate_limited"
	case InsufficientStorage:
		return "insufficient_storage"
	case Unavailable:
		return "unavailable"
	case UpstreamFailed:
		return "upstream_failed"
	case UpstreamTimeout:
		return "upstream_timeout"
	case Misdirected:
		return "misdirected"
	case Unprocessable:
		return "unprocessable"
	case PreconditionRequired:
		return "precondition_required"
	case RangeNotSatisfiable:
		return "range_not_satisfiable"
	case NotImplemented:
		return "not_implemented"
	default:
		return fmt.Sprintf("kind(%d)", uint8(k))
	}
}

// FieldError names one invalid input by JSON pointer.
type FieldError struct {
	Pointer string    `json:"pointer"`
	Code    FieldCode `json:"code"`
	Detail  string    `json:"detail"`
	// Repository is the repository whose packages have no path, `<projectKey>/<repoKey>`, on an entry of invalid_value with the reason pattern
	// that refuses a path pattern for that reason (authorization.md Q-AUTHZ-343); absent on every other entry. The screens say the
	// refusal in their own language with it.
	Repository string `json:"repository,omitempty"`
	// Allowed are the values the member takes, on an entry of not_one_of ([NotOneOf]); absent on every other entry.
	Allowed []string `json:"allowed,omitempty"`
	// Min and Max are the bounds of an entry of out_of_range ([Between], [AtMost], [AtLeast]), in Unit; either may be absent.
	Min  *int64 `json:"min,omitempty"`
	Max  *int64 `json:"max,omitempty"`
	Unit Unit   `json:"unit,omitzero"`
	// Reason is the rule an entry of invalid_value names, a key of [Reasons] ([InvalidValue]); absent on every other entry.
	Reason Reason `json:"reason,omitzero"`
	// Problem is the problem code of a member refused as a whole, on an entry of invalid_value with the reason refused ([Refused]);
	// absent on every other entry.
	Problem string `json:"problem,omitempty"`
	// Names are the user IDs of the keys that have expired, on an entry of invalid_value with the reason expired that refuses a key file
	// ([FieldError.Naming]); absent on every other entry.
	Names []string `json:"names,omitempty"`
	// answers is the problem code a validator answers with when this entry is among its refusals ([FieldError.Answering]).
	answers string
}

// Error is the one error type that is rendered to clients.
type Error struct {
	Kind       Kind
	Code       string // stable snake_case code, part of the API contract
	Detail     string // safe for the caller
	Fields     []FieldError
	RetryAfter time.Duration
	Challenge  string   // WWW-Authenticate value of an Unauthenticated error
	Allow      []string // Allow methods of a MethodNotAllowed error
	// Extensions are further members of the problem body (R-API-009): currentEtag
	// of a 412, tokenId of a replayed token creation, job of a 409 on a task.
	// Values are plain JSON values; a key never replaces a standard member.
	Extensions map[string]any
	// Headers are further response headers of the answer, set after the headers
	// of the kind: the Cache-Status of a remote repository's refusal (R-REPO-047).
	Headers map[string]string
	// Cookies are Set-Cookie lines of the answer, one header each: the clearing of
	// an ended session's cookies by the 401 of whoami asked to forget them (Q-AUTH-410).
	Cookies []*http.Cookie
	// Absent marks a NotFound that says the item is missing for every subject: the upstream of a remote
	// repository answered 404 or 410, or its negative entry stands for that. It is not set for a hidden item, a
	// refusal, a serve-time check or a cache that merely does not hold the item. Only the core's lookups read
	// it, to tell the marking of a Bastion request that a negative entry may stand for the answer (R-BAS-013).
	Absent bool
	// Asked is when the upstream was asked for the item it does not have ([WithAsked]); it never leaves the process.
	Asked time.Time
	// ForwardDetail, when set, is the detail a caller of a Bastion reads instead of Detail ([WithForwardDetail], bastion.md
	// R-BAS-114): the text where it is made says what it says without the installation's own names, so one error answers a
	// forward and an ordinary caller at once.
	ForwardDetail string
	// Bound is the bound of Quader's own that refused what an upstream sent ([WithBound], remote-curation.md R-CUR-034): nil for every
	// other error. It is found through any wrapper that keeps the cause ([BoundOf]) and never leaves the process.
	Bound *Bound
	// ownRule marks the refusal of an upstream's answer by a rule of Quader's ([WithOwnRule]). It is found through any wrapper that keeps
	// the cause ([RefusalOf]) and never leaves the process.
	ownRule bool
	// awaitsScan marks a refusal that the scan of the image ends ([WithAwaitsScan]). It is found through any wrapper that keeps the cause
	// ([AwaitsScan]) and never leaves the process.
	awaitsScan bool
	// record writes a refusal that nobody recorded yet ([WithUnrecorded]). It never leaves the process.
	record func()
	// heldBack marks a member's refusal of an item it stores that a check it cannot make here would end ([WithHeldBack]).
	heldBack bool
	// memberFailure marks an answer that says nothing of the item, only that the member could not tell ([WithMemberFailure]).
	memberFailure bool
	// installationOnly are the extension members a caller of a Bastion does not read ([WithInstallationExtension]).
	installationOnly map[string]bool
	// Ref is the request ID the detail ends with ([WithRequestRef]), "" for a detail that names none; it is never rendered by itself.
	// [ForRequest] reads it.
	Ref string
	// refs says that the detail ends with the ID of the request it answers, where that has one ([WithRequestRef]).
	refs bool
	// shown says that the detail of an Internal error is written for its caller ([WithShownDetail]).
	shown bool
	// reason is why a 401 or 403 was refused, as a short code of the code's own ([WithReason]). It is for the request record alone:
	// ProblemFor hands it to the request's observer ([WithRefusalObserver]) and no answer holds it.
	reason string
	// status, when set, replaces the status of the kind. It exists for the one
	// case the kind cannot express: a 400 that lists the offending member of an
	// unparsable body (R-API-003).
	status int
	Op     string // where it happened; logged, never rendered
	Err    error  // cause; logged, never rendered
}

// Option adjusts an Error under construction.
type Option func(*Error)

// E builds an *Error.
func E(kind Kind, code, detail string, opts ...Option) *Error {
	e := &Error{Kind: kind, Code: code, Detail: detail}
	for _, o := range opts {
		o(e)
	}
	return e
}

// RefusedField is the refusal of one value a request can be read with (Q-ARCH-1518): 422 validation_failed with the entry f, whose detail is
// the sentence of the answer.
func RefusedField(f FieldError, opts ...Option) *Error {
	e := E(Unprocessable, CodeValidation, f.Detail, WithFields(f))
	for _, o := range opts {
		o(e)
	}
	return e
}

// WithCause records the underlying error for logs.
func WithCause(err error) Option { return func(e *Error) { e.Err = err } }

// WithOp records where the error happened, for logs.
func WithOp(op string) Option { return func(e *Error) { e.Op = op } }

// WithFields attaches per-field validation errors.
func WithFields(f ...FieldError) Option { return func(e *Error) { e.Fields = append(e.Fields, f...) } }

// RetryAfterOf is the Retry-After hint of err, zero for an error without one.
func RetryAfterOf(err error) time.Duration {
	if e, ok := As(err); ok {
		return e.RetryAfter
	}
	return 0
}

// WithRetryAfter sets the Retry-After hint of RateLimited and Unavailable errors.
func WithRetryAfter(d time.Duration) Option { return func(e *Error) { e.RetryAfter = d } }

// WithChallenge sets the WWW-Authenticate value of an Unauthenticated error.
func WithChallenge(c string) Option { return func(e *Error) { e.Challenge = c } }

// WithBadRequest keeps an Invalid error at 400 although it lists fields: the
// body could not be read as the resource at all (unknown or duplicate member,
// wrong JSON type), as opposed to a well-formed body whose values are invalid
// (422, R-API-003, R-API-009).
func WithBadRequest() Option { return func(e *Error) { e.status = 400 } }

// WithExtension adds one extension member to the problem body (R-API-009). The
// names type, title, status, detail, instance, code, requestId and errors are
// the standard members and are ignored.
func WithExtension(name string, value any) Option {
	return func(e *Error) {
		if e.Extensions == nil {
			e.Extensions = map[string]any{}
		}
		e.Extensions[name] = value
	}
}

// WithForwardDetail sets the detail a forward of a Bastion reads instead of the error's own ([Error.ForwardDetail], bastion.md
// R-BAS-114, Q-BAS-385): the same sentence without what names this installation (a repository the caller did not address, a page
// of its web interface, a host). It also vouches for a text of a 5xx that names only what the caller addressed, which a forward
// would otherwise read as the neutral text of its status (Q-BAS-386).
func WithForwardDetail(detail string) Option { return func(e *Error) { e.ForwardDetail = detail } }

// WithInstallationExtension adds an extension member that names something of this installation only (a finding's ID): its own
// callers read it, a caller of a Bastion does not (bastion.md R-BAS-114, Q-BAS-387).
func WithInstallationExtension(name string, value any) Option {
	return func(e *Error) {
		WithExtension(name, value)(e)
		if e.installationOnly == nil {
			e.installationOnly = map[string]bool{}
		}
		e.installationOnly[name] = true
	}
}

// WithShownDetail answers the detail of an Internal error to its caller instead of [DetailInternal] (architecture.md Q-ARCH-1475):
// the error is no fault of the code but a state of the installation that Quader recognised and can say in a sentence written for
// the caller, such as a file whose stored copies are all damaged (storage.md Q-STOR-846). A forward of a Bastion still reads
// DetailInternal, and the sentence names nothing of the installation's storage: no connection, bucket, key or path.
func WithShownDetail() Option { return func(e *Error) { e.shown = true } }

// WithHeader adds a response header to the answer of the error. The headers the
// writer sets for the problem itself (Content-Type, X-Content-Type-Options) cannot
// be replaced.
func WithHeader(name, value string) Option {
	return func(e *Error) {
		if e.Headers == nil {
			e.Headers = map[string]string{}
		}
		e.Headers[name] = value
	}
}

// WithCookies adds Set-Cookie lines to the answer of the error, one header per
// cookie, in order.
func WithCookies(c ...*http.Cookie) Option {
	return func(e *Error) { e.Cookies = append(e.Cookies, c...) }
}

// Bound is a bound Quader sets and an upstream's answer crossed (remote-curation.md R-CUR-034, Q-CUR-311): the key of what is counted
// ([BoundKey]), the most Quader takes and what the answer had. A failure that carries one is Quader's refusal, not the upstream's, and
// another attempt ends the same. Entry is the archive's entry a reader stood at, "" where none is known: an upstream's word, which goes
// into the detail of a failure alone. Raise says who raises this bound where that differs from its key ([Bound.Raised]).
type Bound struct {
	Key   BoundKey
	Limit int64
	Value int64
	Entry string
	Raise Raised
}

// Raised is who raises the bound: what the mark says, else its key ([BoundKey.Raised]).
func (b Bound) Raised() Raised {
	if b.Raise != (Raised{}) {
		return b.Raise
	}
	return b.Key.raised
}

// BoundOption adjusts the mark of [WithBound].
type BoundOption func(*Bound)

// AtEntry names the archive's entry the reader stood at.
func AtEntry(name string) BoundOption { return func(b *Bound) { b.Entry = name } }

// RaisedBy says who raises this bound, instead of its key: a format whose limit is a setting.
func RaisedBy(by Raiser, setting string) BoundOption {
	return func(b *Bound) { b.Raise = Raised{By: by, Setting: setting} }
}

// WithBound marks the error as the refusal of a bound of Quader's own (see [Bound]): the download queue classifies it bound wherever
// the error is wrapped, as long as the wrapper keeps it as the cause. What a client of the format reads is unchanged.
func WithBound(key BoundKey, limit, value int64, opts ...BoundOption) Option {
	b := Bound{Key: key, Limit: limit, Value: value}
	for _, o := range opts {
		o(&b)
	}
	return func(e *Error) { e.Bound = &b }
}

// WithOwnRule marks the refusal of an upstream's answer by a rule of Quader's that no reader's error under it says (remote-curation.md
// R-CUR-034, [RefusalOf]): a format's own check of what it read, or a reader whose errors are none of this package. What a client of the
// format reads is unchanged.
func WithOwnRule() Option { return func(e *Error) { e.ownRule = true } }

// WithAwaitsScan marks the refusal of an image that is not scanned yet and that its scan ends (vulnerability-scanning.md R-VULN-015,
// Q-VULN-3850): a remote repository then starts the download of what the scan reads. What a client reads is unchanged.
func WithAwaitsScan() Option { return func(e *Error) { e.awaitsScan = true } }

// AwaitsScan reports whether an error of the cause chain of err carries the mark of [WithAwaitsScan].
func AwaitsScan(err error) bool {
	for e, ok := As(err); ok; e, ok = As(e.Err) {
		if e.awaitsScan {
			return true
		}
	}
	return false
}

// WithUnrecorded marks a refusal that is neither counted nor recorded yet, because its caller may find another answer (formats/oci.md
// Q-OCI-70660): the caller that lets it stand calls record ([Unrecorded]). What a client reads is unchanged.
func WithUnrecorded(record func()) Option { return func(e *Error) { e.record = record } }

// Unrecorded returns what records the refusal err when it stands, nil for every error that carries no mark of [WithUnrecorded].
func Unrecorded(err error) func() {
	for e, ok := As(err); ok; e, ok = As(e.Err) {
		if e.record != nil {
			return e.record
		}
	}
	return nil
}

// WithHeldBack marks the refusal of a stored item that a check of its repository's format has to pass first and that this road cannot
// have made: the walk of a virtual read goes on past the member ([IsHeldBack]). What a client reads is unchanged.
func WithHeldBack() Option { return func(e *Error) { e.heldBack = true } }

// WithMemberFailure marks the answer of a repository that could not tell whether it has the item, where the code alone does not say so: a
// full object store answers with the code of a project's quota. The walk of a virtual repository goes on past such a member
// ([IsMemberFailure]). What a client reads is unchanged.
func WithMemberFailure() Option { return func(e *Error) { e.memberFailure = true } }

// WithReason names why a 401 or 403 was refused, for the request record (operations-and-observability.md R-OPS-010): a constant of the
// code such as a deny.* code of a permission decision, never a text, a name or a part of a credential. No answer holds it. A refusal
// that answers as if the resource were missing carries none.
func WithReason(reason string) Option { return func(e *Error) { e.reason = reason } }

// BoundOf finds the first bound mark in the cause chain of err (every *Error and every wrapper, a joined error's branches included);
// ok is false when no error in it carries one.
func BoundOf(err error) (Bound, bool) {
	for err != nil {
		if e, ok := err.(*Error); ok && e.Bound != nil { //nolint:errorlint // the walk visits every error of the chain itself
			return *e.Bound, true
		}
		switch u := err.(type) { //nolint:errorlint // the walk visits every error of the chain itself
		case interface{ Unwrap() []error }:
			for _, b := range u.Unwrap() {
				if bd, ok := BoundOf(b); ok {
					return bd, true
				}
			}
			return Bound{}, false
		case interface{ Unwrap() error }:
			err = u.Unwrap()
		default:
			return Bound{}, false
		}
	}
	return Bound{}, false
}

// BoundIs is the bound mark [BoundOf] finds in err where its key is one of keys: a reader that says in its own words what was crossed asks
// for the bound it means, and passes any other on with its mark.
func BoundIs(err error, keys ...BoundKey) (Bound, bool) {
	b, ok := BoundOf(err)
	if !ok || !slices.Contains(keys, b.Key) {
		return Bound{}, false
	}
	return b, true
}

// RefusalOf finds what a reader of Quader's refused of an upstream's answer, whatever code the wrappers above it give their client
// (remote-curation.md R-CUR-034, Q-CUR-46470): the first error in the cause chain of err (every wrapper, a joined error's branches included)
// that has the code content_refused, carries the mark of [WithOwnRule], or lies below another *Error and is of the kind Invalid or
// Unprocessable. A crossed bound is found by its own mark ([BoundOf]). ok is false when there is none, and for an answer that only names the file's
// other path ([ErrUpstreamMoved]).
func RefusalOf(err error) (*Error, bool) {
	if errors.Is(err, ErrUpstreamMoved) {
		return nil, false
	}
	return refusalIn(err, false)
}

func refusalIn(err error, below bool) (*Error, bool) {
	for err != nil {
		if e, ok := err.(*Error); ok { //nolint:errorlint // the walk visits every error of the chain itself
			if e.Code == CodeContentRefused || e.ownRule || below && (e.Kind == Invalid || e.Kind == Unprocessable) {
				return e, true
			}
			below = true
		}
		switch u := err.(type) { //nolint:errorlint // the walk visits every error of the chain itself
		case interface{ Unwrap() []error }:
			for _, b := range u.Unwrap() {
				if e, ok := refusalIn(b, below); ok {
					return e, true
				}
			}
			return nil, false
		case interface{ Unwrap() error }:
			err = u.Unwrap()
		default:
			return nil, false
		}
	}
	return nil, false
}

// WithAsked says when the upstream was asked for the item a NotFound says it does not have: a negative entry may have answered since
// (R-REPO-028). The zero time says nothing.
func WithAsked(at time.Time) Option { return func(e *Error) { e.Asked = at } }

// AskedAt is the time of [WithAsked], zero for an error that has none.
func AskedAt(err error) time.Time {
	if e, ok := As(err); ok {
		return e.Asked
	}
	return time.Time{}
}

// WithAbsent marks a NotFound as "missing for every subject" (see [Error.Absent]).
func WithAbsent() Option { return func(e *Error) { e.Absent = true } }

// ErrUpstreamMissing is the cause of [UpstreamMissing]: what the log keeps and no caller reads.
var ErrUpstreamMissing = errors.New("the upstream does not have the item: its 404 or 410, or the negative entry that stands for one")

// UpstreamMissing is the 404 of an item the upstream of a remote repository does not have (R-REPO-028). A caller reads the one answer
// of a missing or hidden resource, code and detail (R-AUTHZ-016), so it cannot tell an item the upstream lacks from one hidden from it
// (an endpoint's exposure rules, the repository's include and exclude patterns); the cause [ErrUpstreamMissing] is logged. The error is
// marked [WithAbsent].
func UpstreamMissing(opts ...Option) *Error {
	return E(NotFound, CodeNotFound, DetailNotFound, append([]Option{WithAbsent(), WithCause(ErrUpstreamMissing)}, opts...)...)
}

// ErrUpstreamMoved is the cause of a format's refusal of an answer that only says that the file lies at another path of the upstream:
// the format's handler asks for it there, so the refusal is no failure of a download (formats/generic.md R-GENERIC-013).
var ErrUpstreamMoved = errors.New("the upstream moved the path to another of its paths")

// ErrUpstreamElsewhere is the cause of an answer that only says that this replica contacts no upstream (architecture.md R-ARCH-001, the
// role api): the question is one for a replica that does, so who asked hands the operation to a job (files.Service.Copy, RestoreTrash).
var ErrUpstreamElsewhere = errors.New("the upstream is asked by a replica that contacts upstreams, not by this one")

// UpstreamElsewhere is the 503 around [ErrUpstreamElsewhere]. No client reads it from a replica that hands the operation over; in a job it
// says that the replica that runs jobs contacts no upstream either, and the attempt is repeated.
func UpstreamElsewhere() *Error {
	return E(Unavailable, CodeUnavailable, "This replica of Quader does not contact upstreams; the operation runs as a job on a worker.",
		WithCause(ErrUpstreamElsewhere))
}

// IsUpstreamElsewhere reports whether err says that this replica contacts no upstream ([ErrUpstreamElsewhere]).
func IsUpstreamElsewhere(err error) bool { return errors.Is(err, ErrUpstreamElsewhere) }

// DocumentTries is how often a fill or a copy is made in all where a stored document it read before its transaction was another one inside
// it (architecture.md R-ARCH-019, Q-ARCH-150040).
const DocumentTries = 3

// ErrDocumentChanged is the cause of [DocumentChanged].
var ErrDocumentChanged = errors.New("a stored document was replaced between its read and the transaction")

// DocumentChanged is the error by which a format's hook gives up a transaction: the stored document that its inspection or its closure read
// before the transaction is not the one the repository stores now. Who opened the transaction has the document read again and repeats
// it, [DocumentTries] in all; the last one is the answer, a 503 of Quader's own, with nothing stored.
func DocumentChanged() *Error {
	return E(Unavailable, CodeUnavailable, "A document of the upstream's that Quader stores was replaced while a file it describes was being stored; retry.",
		WithRetryAfter(time.Second), WithCause(ErrDocumentChanged))
}

// IsDocumentChanged reports whether err says that a stored document was replaced before the transaction ([ErrDocumentChanged]).
func IsDocumentChanged(err error) bool { return errors.Is(err, ErrDocumentChanged) }

// ErrUpstreamForbidden is the cause of the 502 for an upstream's 403 to one path ([ForbidsPath]): the credential, or the path alone. A
// format that knows another path with the same content may read it (formats/conda.md R-CONDA-012, formats/alpine.md R-APK-015).
var ErrUpstreamForbidden = errors.New("the upstream refused the path")

// IsUpstreamForbidden reports whether err says that the upstream refused the path ([ErrUpstreamForbidden]).
func IsUpstreamForbidden(err error) bool { return errors.Is(err, ErrUpstreamForbidden) }

// ForbidsPath reports whether an upstream's answer refuses the path asked for: a 403 without a Retry-After, whatever that says. A 401
// asks for a credential and a 403 with a Retry-After for patience, so neither says anything of the path (R-REPO-029).
func ForbidsPath(status int, header http.Header) bool {
	return status == http.StatusForbidden && len(header.Values("Retry-After")) == 0
}

// ErrUpstreamNotServed is the cause of the 502 upstream_unexpected_status for an answer that refuses the request itself, a 4xx or a 501,
// or leads nowhere, a 3xx: the upstream does not serve the request, and nothing says that the upstream is in trouble. A format that reads
// the same facts from another document may ask for that one (formats/nuget.md Q-NUGET-66240).
var ErrUpstreamNotServed = errors.New("the upstream does not serve the request")

// IsUpstreamNotServed reports whether err says that the upstream does not serve the request ([ErrUpstreamNotServed]).
func IsUpstreamNotServed(err error) bool { return errors.Is(err, ErrUpstreamNotServed) }

// NotFoundBecause is the 404 of an item a caller may read and that is not there: the one answer of a missing or hidden resource, code
// and detail (R-AUTHZ-016), so that a caller cannot tell why an item is missing, nor a missing item from a hidden one. why is the
// cause, which the log keeps for an operator.
func NotFoundBecause(why string, opts ...Option) *Error {
	return E(NotFound, CodeNotFound, DetailNotFound, append([]Option{WithCause(errors.New(why))}, opts...)...)
}

// IsAbsent reports whether err is, or wraps, a NotFound marked [WithAbsent].
func IsAbsent(err error) bool {
	e, ok := As(err)
	return ok && e.Kind == NotFound && e.Absent
}

// WithAllow sets the Allow methods of a MethodNotAllowed error.
func WithAllow(methods ...string) Option { return func(e *Error) { e.Allow = methods } }

// Error renders the error for logs: code, detail, operation and cause.
func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString(e.Code)
	if e.Detail != "" {
		b.WriteString(": ")
		b.WriteString(e.Detail)
	}
	if e.Op != "" {
		b.WriteString(" (")
		b.WriteString(e.Op)
		b.WriteString(")")
	}
	if e.Err != nil {
		b.WriteString(": ")
		b.WriteString(e.Err.Error())
	}
	return b.String()
}

// Unwrap returns the cause.
func (e *Error) Unwrap() error { return e.Err }

// Status returns the HTTP status of the error.
func (e *Error) Status() int {
	if e.status != 0 {
		return e.status
	}
	switch e.Kind {
	case Invalid:
		if len(e.Fields) > 0 {
			return 422
		}
		return 400
	case Unauthenticated:
		return 401
	case Forbidden:
		return 403
	case NotFound:
		return 404
	case MethodNotAllowed:
		return 405
	case Conflict:
		return 409
	case PreconditionFailed:
		return 412
	case TooLarge:
		return 413
	case Unsupported:
		return 415
	case RateLimited:
		return 429
	case InsufficientStorage:
		return 507
	case Unavailable:
		return 503
	case UpstreamFailed:
		return 502
	case UpstreamTimeout:
		return 504
	case Misdirected:
		return 421
	case Unprocessable:
		return 422
	case PreconditionRequired:
		return 428
	case RangeNotSatisfiable:
		return 416
	case NotImplemented:
		return 501
	default:
		return 500
	}
}

// As finds the first *Error in the chain of err.
func As(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}

// KindOf returns the kind of the first *Error in the chain, Internal otherwise.
func KindOf(err error) Kind {
	if e, ok := As(err); ok {
		return e.Kind
	}
	return Internal
}

// IsUpstreamNotFound tells the upstream's 404 from a 404 that says nothing of the upstream: an offline remote's miss
// (not_cached_offline), whose upstream was not asked.
func IsUpstreamNotFound(err error) bool {
	e, ok := As(err)
	return ok && e.Kind == NotFound && e.Code != CodeNotCachedOffline
}

// Wrap returns err as an *Error. An *Error in the chain is returned unchanged
// except that an empty Op is filled; any other error becomes Internal and keeps
// err as its cause. Wrap(nil) is nil.
func Wrap(err error, op string) *Error {
	if err == nil {
		return nil
	}
	if e, ok := As(err); ok {
		if e.Op == "" {
			e.Op = op
		}
		return e
	}
	return E(Internal, CodeInternal, "", WithOp(op), WithCause(err))
}
