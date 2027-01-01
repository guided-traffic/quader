package remotecuration

import (
	"context"
	"encoding/json"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
)

// Mode is a remote repository's delivery mode, the member remote.delivery.mode of its document (R-CUR-001, Q-CUR-2).
type Mode string

// The delivery modes.
const (
	// AllExceptBlocked delivers every package and version unless a rule blocks it; the default.
	AllExceptBlocked Mode = "allExceptBlocked"
	// OnlyAllowed delivers nothing unless a rule allows it.
	OnlyAllowed Mode = "onlyAllowed"
)

// Valid reports whether m is one of the two modes.
func (m Mode) Valid() bool { return m == AllExceptBlocked || m == OnlyAllowed }

// RuleKind is the subject of a delivery rule (R-CUR-001): the narrowest kind that matches decides.
type RuleKind string

// The rule kinds, from the widest to the narrowest.
const (
	// KindSection holds a name pattern of R-AUTHZ-005 that matches package names.
	KindSection RuleKind = "section"
	// KindPackage holds one normalized package name: every version, future ones included.
	KindPackage RuleKind = "package"
	// KindVersion holds a name and a version in the format's canonical form (R-CUR-006).
	KindVersion RuleKind = "version"
)

// Effect is what a rule does.
type Effect string

// The effects. At equal width a block wins (R-CUR-001 step 2).
const (
	Allow Effect = "allow"
	Block Effect = "block"
)

// Reason says why the rules do not deliver a version: the listing's unavailableReason and the catalogue's delivery state (R-CUR-009,
// R-CUR-014, R-API-081).
type Reason string

// The reasons.
const (
	// ReasonNone: delivered.
	ReasonNone Reason = ""
	// ReasonBlocked: a rule with the effect block decided.
	ReasonBlocked Reason = "blocked"
	// ReasonNotAllowed: no rule matched and the mode is onlyAllowed.
	ReasonNotAllowed Reason = "notAllowed"
	// ReasonOutsideRange: the package's allow carries a range of versions, and the version lies outside it (R-CUR-026, Q-CUR-222).
	ReasonOutsideRange Reason = "outsideRange"
)

// DecidedBy names what made a decision, as delivery-rules/check answers it (R-CUR-006): a rule (its kind, its subject and its effect),
// or the mode when no rule matched (Kind empty, Mode set). Range is the range of versions of a package's allow that decided (R-CUR-026),
// nil for any other rule.
type DecidedBy struct {
	Kind    RuleKind
	Subject string
	Effect  Effect
	Mode    Mode
	Range   *Range
}

// Decision is the answer of the rules for a package name and, where one is asked, a version (R-CUR-001).
type Decision struct {
	Delivered bool
	Reason    Reason
	By        DecidedBy
}

// Delivered is the decision of a repository without rules in the mode allExceptBlocked: what the stub answers.
func Delivered() Decision {
	return Decision{Delivered: true, By: DecidedBy{Mode: AllExceptBlocked}}
}

// Decider looks up a repository's delivery rules as the replica's snapshot holds them (R-CUR-003), for the areas that hold a repository's
// ID and not the loaded repository: the download queue, the upstream catalogue and the requests (Q-CUR-110). A caller asks once per
// request or step and decides everything on what it got, so its answers follow one state of the rules. repoID is the repository's ID as
// the repository model spells it. repository.Decider implements it (R2); [DeliverAll] answers where none is wired.
type Decider interface {
	// Rules are the repository's rules. An error says that they could not be read, never that they deliver: the caller passes it on, so
	// that a request answers it and a job's step is retried.
	Rules(ctx context.Context, repoID string) (Rules, error)
}

// Rules are the decisions of R-CUR-001 on one repository's rules; *rules.Set implements it. name is the package name and version the
// version, each in any form the format reads, folded by the format's rules (catalog.Names, the version canon) before it is compared.
type Rules interface {
	// Decide decides one version of a package: steps 1 to 3 of R-CUR-001.
	Decide(name, version string) Decision
	// Package decides a package as a whole, for a request that names no version (a package document, a version or tag list):
	// delivered when the package level allows it or a version rule of the package allows (R-CUR-001, "the package's decision").
	Package(name string) Decision
	// NarrowsVersions reports whether the rules decide the package's versions apart from the package: a rule for a version, or a range of
	// the package's allow. Without one every version is decided as the package is.
	NarrowsVersions(name string) bool
}

// DeliverAll is the stub [Decider] and its [Rules]: every package and version is delivered, as a repository without rules in the default
// mode.
type DeliverAll struct{}

// Rules answers itself.
func (d DeliverAll) Rules(context.Context, string) (Rules, error) { return d, nil }

// Decide answers delivered.
func (DeliverAll) Decide(string, string) Decision { return Delivered() }

// Package answers delivered.
func (DeliverAll) Package(string) Decision { return Delivered() }

// NarrowsVersions answers that no version is decided apart from its package.
func (DeliverAll) NarrowsVersions(string) bool { return false }

// State is the state of a row of a repository's download queue (R-CUR-011).
type State string

// The states of a row.
const (
	StateWaiting   State = "waiting"
	StateRunning   State = "running"
	StateDone      State = "done"
	StateFailed    State = "failed"
	StateCancelled State = "cancelled"
)

// Active reports whether a row in the state takes the repository's one active row of its version (remote_download_one_active).
func (s State) Active() bool { return s == StateWaiting || s == StateRunning }

// Origin is what caused a row of the queue (R-CUR-011).
type Origin string

// The origins, in the order the queue runs waiting rows: a person's and a request's before a bulk's and a probe's.
const (
	OriginPerson  Origin = "person"
	OriginRequest Origin = "request"
	OriginAllow   Origin = "allow"
	OriginBulk    Origin = "bulk"
	// OriginSync is a row of a sync's run (R-CUR-027): system work whose fill asks the delivery rules (Q-CUR-243).
	OriginSync   Origin = "sync"
	OriginProbe  Origin = "probe"
	OriginClient Origin = "client"
)

// Outcome is how a done row ended (R-CUR-011).
type Outcome string

// The outcomes of a done row.
const (
	OutcomeCompleted Outcome = "completed"
	OutcomeBounded   Outcome = "bounded"
	OutcomeRefused   Outcome = "refused"
	OutcomeSkipped   Outcome = "skipped"
)

// FailureClass is the closed list of the member class of a row's failure (R-CUR-011, Q-CUR-20).
type FailureClass string

// The failure classes.
const (
	ClassUpstreamNotFound    FailureClass = "upstream_not_found"
	ClassUpstreamAuth        FailureClass = "upstream_auth"
	ClassUpstreamRateLimited FailureClass = "upstream_rate_limited"
	ClassUpstreamError       FailureClass = "upstream_error"
	ClassUpstreamUnexpected  FailureClass = "upstream_unexpected"
	// ClassUpstreamInvalid: the upstream answered with a success, and what it sent is not what the protocol says (R-CUR-034).
	ClassUpstreamInvalid FailureClass = "upstream_invalid"
	ClassNetwork         FailureClass = "network"
	ClassTLS             FailureClass = "tls"
	ClassEgressDenied    FailureClass = "egress_denied"
	ClassIntegrity       FailureClass = "integrity"
	ClassContentRefused  FailureClass = "content_refused"
	ClassGateRefused     FailureClass = "gate_refused"
	ClassCircuitOpen     FailureClass = "circuit_open"
	ClassBound           FailureClass = "bound"
	ClassStorage         FailureClass = "storage"
	ClassInternal        FailureClass = "internal"
	// ClassConfiguration: the remote's own configuration stops the request: its secret, a URL that loops back, a client certificate
	// whose hosts exclude the upstream (R-CUR-034).
	ClassConfiguration FailureClass = "configuration"
)

// FailureClasses lists the classes in the order of R-CUR-011, for the API's filter and its document.
func FailureClasses() []FailureClass {
	return []FailureClass{
		ClassUpstreamNotFound, ClassUpstreamAuth, ClassUpstreamRateLimited, ClassUpstreamError, ClassUpstreamUnexpected,
		ClassUpstreamInvalid, ClassNetwork, ClassTLS, ClassEgressDenied, ClassIntegrity, ClassContentRefused, ClassGateRefused,
		ClassCircuitOpen, ClassBound, ClassStorage, ClassInternal, ClassConfiguration,
	}
}

// FailureSide says whose a failure is (R-CUR-034): the upstream's answer, the connection to it, or Quader's own decision.
type FailureSide string

// The sides of a failure.
const (
	// SideUpstream: the upstream answered, and its answer is the cause.
	SideUpstream FailureSide = "upstream"
	// SideConnection: no answer came: the name, the connection, TLS, a body cut short.
	SideConnection FailureSide = "connection"
	// SideQuader: Quader decided: a bound, a policy, a gate, the remote's configuration, the storage, the circuit, an error of its own.
	SideQuader FailureSide = "quader"
)

// Side is whose a failure of the class is (R-CUR-034). A refusal by Quader is never the upstream's.
func (c FailureClass) Side() FailureSide {
	switch c {
	case ClassUpstreamNotFound, ClassUpstreamAuth, ClassUpstreamRateLimited, ClassUpstreamError, ClassUpstreamUnexpected,
		ClassUpstreamInvalid, ClassIntegrity:
		return SideUpstream
	case ClassNetwork, ClassTLS:
		return SideConnection
	}
	return SideQuader
}

// RetryDecision is what follows a failed attempt (R-CUR-034, Q-CUR-312).
type RetryDecision string

// The decisions.
const (
	// RetryAgain: another attempt follows at the retry's time.
	RetryAgain RetryDecision = "retry"
	// RetryNone: the row ends failed.
	RetryNone RetryDecision = "none"
	// RetryHeld: the row waits and the attempt is not counted: the upstream's rate limit holds the repository's queue, or the run ended
	// while it waited for its turn.
	RetryHeld RetryDecision = "held"
)

// RetryReason says why a decision was taken (R-CUR-034).
type RetryReason string

// The reasons.
const (
	// RetryMayPass: the upstream failed or no answer came; another attempt may pass.
	RetryMayPass RetryReason = "may_pass"
	// RetryProgress: the attempt ran out of time but stored a file or staged a part of one; the next one goes on from it.
	RetryProgress RetryReason = "progress"
	// RetryRepeats: the same request meets the same answer, decision or bound.
	RetryRepeats RetryReason = "repeats"
	// RetryAttemptsSpent: another attempt might pass, but the row's attempts are spent.
	RetryAttemptsSpent RetryReason = "attempts_spent"
	// RetryLimitHolds: the upstream's rate limit holds the queue.
	RetryLimitHolds RetryReason = "limit_holds"
	// RetryTurnWaits: no turn was free under the remote's own pace, or a client's fetch went first ([Failure.AwaitsTurn]).
	RetryTurnWaits RetryReason = "turn_waits"
)

// Retry is the retry decision of a failed attempt, the member retry of its failure (R-CUR-034): At is the next attempt's time, the end of
// the limit that holds the queue among them; nil when no attempt follows.
type Retry struct {
	Decision RetryDecision `json:"decision"`
	Reason   RetryReason   `json:"reason"`
	At       *time.Time    `json:"at,omitempty"`
}

// CodeDownloadTimeout is the code of an attempt that ran out of the job's time (R-CUR-011).
const CodeDownloadTimeout = "download_timeout"

// CodePreempted is the code of an attempt that a client's fetch ended, which took the repository's background slot (R-REPO-055): Quader's
// own doing, class internal (Q-CUR-94100).
const CodePreempted = "preempted"

// AwaitsTurn reports a run that ended while it waited for its turn and had failed at nothing (R-CUR-011): the remote's own pace had none
// free, or a client's fetch went first. The row waits again and its attempt is not counted, but for a run that only waited through the job's
// time (queue.Result.TimedOut).
func (f Failure) AwaitsTurn() bool {
	return f.Code == errs.CodeUpstreamPaced || f.Code == CodePreempted
}

// Recourse is whether another attempt can end otherwise than f (R-CUR-034, Q-CUR-312): RetryMayPass where the upstream failed or no
// answer came (upstream_error, network, circuit_open, storage but quota_exceeded, internal with a pre-empted attempt, a rate limit that
// is not the upstream's limit of the queue, a turn of the remote's pace that did not come, and a file the reader did not get through in
// its time, which a less busy replica may), RetryProgress for a download_timeout of an attempt that stored something
// (progress), and RetryRepeats for every other failure. The caller decides from it with the row's attempts and the queue's limit.
func (f Failure) Recourse(progress bool) RetryReason {
	switch f.Class {
	case ClassUpstreamError, ClassNetwork, ClassCircuitOpen, ClassInternal, ClassUpstreamRateLimited:
		return RetryMayPass
	case ClassStorage:
		if f.Code == errs.CodeQuotaExceeded { // a quota or the capacity holds until an administrator acts
			return RetryRepeats
		}
		return RetryMayPass
	case ClassBound:
		if f.Code == errs.CodeUpstreamPaced || f.Bound.ofTime() { // the turns come back by themselves, and the next read may be quicker
			return RetryMayPass
		}
		if f.Code == CodeDownloadTimeout && progress {
			return RetryProgress
		}
	}
	return RetryRepeats
}

// FailureBound is the bound of Quader's own a failure names (R-CUR-034): the key of what is counted (errs.BoundKey, Q-CUR-330), the
// most Quader takes and what the answer had, and who raises it with which setting (errs.Raised), "" where nobody does.
type FailureBound struct {
	Key      string      `json:"key"`
	Limit    int64       `json:"limit"`
	Value    int64       `json:"value"`
	RaisedBy errs.Raiser `json:"raisedBy"`
	Setting  string      `json:"setting,omitempty"`
}

// ofTime says that the reader's time refused the file, not what the file holds.
func (b *FailureBound) ofTime() bool { return b != nil && b.Key == errs.BoundReadSeconds.String() }

// FailureStep is the closed list of the member step of a row's failure: where the attempt failed (R-CUR-011).
type FailureStep string

// The steps of an attempt, in their order.
const (
	StepPlan    FailureStep = "plan"
	StepResolve FailureStep = "resolve"
	StepConnect FailureStep = "connect"
	StepTLS     FailureStep = "tls"
	StepRequest FailureStep = "request"
	StepStatus  FailureStep = "status"
	StepBody    FailureStep = "body"
	// StepParse: the format read the upstream's success and refused what it sent (R-CUR-034).
	StepParse  FailureStep = "parse"
	StepVerify FailureStep = "verify"
	StepGate   FailureStep = "gate"
	StepStore  FailureStep = "store"
)

// Failure is the failure of a row's attempt as the column remote_download.failure and the API hold it, every member a script can
// filter on (R-CUR-011, Q-CUR-20). Address has no query: a signed address of a CDN carries a credential in it; Target is the address
// the upstream named and Quader refused to ask (foreign_host_denied, insecure_redirect), without its query as well. Excerpt is at
// most 512 bytes of printable ASCII. Detail is an English sentence for a script and an administrator; a screen writes its own
// sentence from Code and the other members (Q-CUR-169). Side, Retry and Bound say whose the failure is, what follows it and which of
// Quader's bounds refused it; Received and Expected are the bytes of the failing body and those it announced, 0 where unknown
// (R-CUR-034). Exchanges, Trace, Job and Earlier are what the attempt saw and the attempts before it (R-CUR-035, Q-CUR-313); [Failure.Fit]
// keeps the whole within FailureMaxBytes.
type Failure struct {
	Class      FailureClass  `json:"class"`
	Side       FailureSide   `json:"side,omitempty"`
	Step       FailureStep   `json:"step"`
	Code       string        `json:"code"`
	Retry      *Retry        `json:"retry,omitempty"`
	Bound      *FailureBound `json:"bound,omitempty"`
	Received   int64         `json:"received,omitempty"`
	Expected   int64         `json:"expected,omitempty"`
	File       string        `json:"file,omitempty"`
	Address    string        `json:"address,omitempty"`
	Target     string        `json:"target,omitempty"`
	Status     int           `json:"status,omitempty"`
	Excerpt    string        `json:"excerpt,omitempty"`
	RetryAfter int           `json:"retryAfter,omitempty"`
	// ContinuedFrom is the byte the attempt went on from in a file an earlier attempt had staged up to there, 0 for one read from its first
	// byte; Restarted is why the attempt dropped the staged bytes and started again (proxy.RestartReasons), "" for none (storage.md
	// R-STOR-118).
	ContinuedFrom int64  `json:"continuedFrom,omitempty"`
	Restarted     string `json:"restarted,omitempty"`
	// Headers are the headers of a rate-limit answer that say the limit (Retry-After, RateLimit-*, X-RateLimit-*; Q-CUR-174); nil for
	// another failure.
	Headers map[string]string `json:"headers,omitempty"`
	Detail  string            `json:"detail"`
	Attempt int               `json:"attempt"`
	At      time.Time         `json:"at"`
	// Exchanges are the plan's last answer and the failing file's, at most two, oldest first (R-CUR-035).
	Exchanges []FailureExchange `json:"exchanges,omitempty"`
	// Trace is the trace ID of the run (a job's span, R-OPS-018) or of the client's request; Job the ID of the run's job.
	Trace string `json:"trace,omitempty"`
	Job   string `json:"job,omitempty"`
	// Earlier are the attempts before this one, newest first, at most FailureMaxEarlier ([Failure.Follow]).
	Earlier []EarlierAttempt `json:"earlier,omitempty"`
}

// Brief is the failure as a list of downloads keeps it beside its row (the top bar's downloads, R-OPS-051, Q-CUR-331): every member a
// sentence or a filter reads, without what the upstream wrote in its answer (the excerpt, the limit's headers) and the earlier attempts,
// which the row on the tab Downloads holds. The exchanges stay, so that the API knows every address the sentence may name when it
// withholds them (Q-CUR-325). File is path where the failure names none.
func (f Failure) Brief(path string) Failure {
	f.Excerpt, f.Headers, f.Earlier = "", nil, nil
	if f.File == "" {
		f.File = path
	}
	return f
}

// The bounds of what a failure keeps (R-CUR-035, Q-CUR-313).
const (
	// FailureMaxBytes bounds a failure as JSON.
	FailureMaxBytes = 8 << 10
	// FailureMaxEarlier bounds the earlier attempts a failure carries.
	FailureMaxEarlier = 10
	// failureMaxText bounds a free text member (an address, the file, the sentence) where the excerpt and the earlier attempts gone do
	// not bring a failure within FailureMaxBytes.
	failureMaxText = 512
)

// ExchangeRole says which request of an attempt an exchange was (R-CUR-035).
type ExchangeRole string

// The roles of an exchange.
const (
	// ExchangePlan: the last document the plan read to name the files.
	ExchangePlan ExchangeRole = "plan"
	// ExchangeFile: the request of the file that failed (of a client's fetch, the file the client asked for).
	ExchangeFile ExchangeRole = "file"
)

// FailureExchange is what an attempt measured of one answer of the upstream (R-CUR-035): never a header, a cookie, a token or a body.
// Address has no query; ContentType is at most 100 bytes; AnsweredHost is the host a redirect ended at, without path and query, ""
// where the host asked answered.
type FailureExchange struct {
	Role         ExchangeRole `json:"role"`
	Method       string       `json:"method"`
	Address      string       `json:"address"`
	Status       int          `json:"status"`
	ContentType  string       `json:"contentType,omitempty"`
	Received     int64        `json:"received"`
	Expected     int64        `json:"expected,omitempty"`
	Ms           int64        `json:"ms"`
	AnsweredHost string       `json:"answeredHost,omitempty"`
}

// EarlierAttempt is an attempt before the failure's, as short as the list of attempts shows it (R-CUR-035).
type EarlierAttempt struct {
	Attempt int          `json:"attempt"`
	At      time.Time    `json:"at"`
	Class   FailureClass `json:"class"`
	Step    FailureStep  `json:"step"`
	Code    string       `json:"code"`
	Status  int          `json:"status,omitempty"`
	Side    FailureSide  `json:"side,omitempty"`
	// ContinuedFrom and Restarted are the failure's.
	ContinuedFrom int64  `json:"continuedFrom,omitempty"`
	Restarted     string `json:"restarted,omitempty"`
}

// Follow carries the attempts before f from prev, the failure of the attempt before it (R-CUR-035): prev itself, newest first, then
// prev's own earlier ones, at most FailureMaxEarlier. A failure that was held is no attempt (its attempt is not counted, Q-CUR-170,
// Q-CUR-94110) and is not carried itself; its earlier ones are. A nil prev carries nothing.
func (f *Failure) Follow(prev *Failure) {
	if prev == nil {
		f.Earlier = nil
		return
	}
	out := make([]EarlierAttempt, 0, FailureMaxEarlier)
	if prev.Retry == nil || prev.Retry.Decision != RetryHeld {
		out = append(out, EarlierAttempt{
			Attempt: prev.Attempt, At: prev.At, Class: prev.Class, Step: prev.Step, Code: prev.Code, Status: prev.Status, Side: prev.Side,
			ContinuedFrom: prev.ContinuedFrom, Restarted: prev.Restarted,
		})
	}
	for _, e := range prev.Earlier {
		if len(out) == FailureMaxEarlier {
			break
		}
		out = append(out, e)
	}
	if len(out) == 0 {
		out = nil
	}
	f.Earlier = out
}

// Fit keeps f within FailureMaxBytes as JSON (R-CUR-035): beyond it the excerpt goes first, then the earlier attempts from the
// oldest; a failure still too large (addresses of kilobytes) has its free texts cut to 512 bytes.
func (f *Failure) Fit() {
	if f == nil || f.size() <= FailureMaxBytes {
		return
	}
	f.Excerpt = ""
	for len(f.Earlier) > 0 && f.size() > FailureMaxBytes {
		f.Earlier = f.Earlier[:len(f.Earlier)-1]
	}
	if len(f.Earlier) == 0 {
		f.Earlier = nil
	}
	if f.size() <= FailureMaxBytes {
		return
	}
	for _, s := range []*string{&f.File, &f.Address, &f.Target, &f.Detail} {
		*s = cutText(*s)
	}
	for i := range f.Exchanges {
		f.Exchanges[i].Address = cutText(f.Exchanges[i].Address)
	}
	for k, v := range f.Headers {
		f.Headers[k] = cutText(v)
	}
}

// size is the length of f as JSON.
func (f *Failure) size() int {
	b, err := json.Marshal(f)
	if err != nil {
		return 0
	}
	return len(b)
}

// cutText cuts s to failureMaxText bytes, at a rune's start, ending it with "…".
func cutText(s string) string {
	if len(s) <= failureMaxText {
		return s
	}
	n := failureMaxText - len("…")
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// QueuedDownload is what a row that waits or runs tells about the version it fetches: the catalogue's state queued of a version
// (R-CUR-009) and the examination of a request (R-CUR-015).
type QueuedDownload struct {
	ID          string
	Version     string
	State       State
	Origin      Origin
	Attempts    int
	MaxAttempts int
	// NextAttemptAt is the row's not_before; zero when it waits for a free place only.
	NextAttemptAt time.Time
}

// FailedDownload is what a failed row tells about the version it fetched: the catalogue's state failed of a version (Q-CUR-306), with
// the row's failure (brief, Q-CUR-331) and who started it, so that the API draws the queue's line of what a caller reads of it
// (Q-CUR-268, Q-CUR-325).
type FailedDownload struct {
	ID        string
	Origin    Origin
	StartedBy string
	Failure   Failure
	At        time.Time
}

// FailedIndex is a level whose read of the index failed lately (Q-CUR-9860): a lookup passes over it and names it, and a start of its read
// answers that failure until RetryAt.
type FailedIndex struct {
	Level   string
	RetryAt time.Time
	FailedDownload
}

// Queue answers which versions of a package have a row that waits or runs in a repository's queue (R-CUR-011), and which failed lately.
// versions are canonical (R-CUR-006); an answer holds an entry per version that has such a row, keyed by the version ("" for a file of
// no version). The queue package implements it (R4); until then [NoQueue] answers.
type Queue interface {
	Active(ctx context.Context, repoID, name string, versions []string) (map[string]QueuedDownload, error)
	// Failed returns the newest failure of each version whose download failed within the last day.
	Failed(ctx context.Context, repoID, name string, versions []string) (map[string]FailedDownload, error)
}

// NoQueue is the stub [Queue]: nothing waits, runs or failed.
type NoQueue struct{}

// Failed answers nothing.
func (NoQueue) Failed(context.Context, string, string, []string) (map[string]FailedDownload, error) {
	return map[string]FailedDownload{}, nil
}

// Active answers nothing.
func (NoQueue) Active(context.Context, string, string, []string) (map[string]QueuedDownload, error) {
	return map[string]QueuedDownload{}, nil
}

// RequestState is the state of a request entry (R-CUR-015).
type RequestState string

// The states of a request entry.
const (
	RequestOpen      RequestState = "open"
	RequestAllowed   RequestState = "allowed"
	RequestDeclined  RequestState = "declined"
	RequestWithdrawn RequestState = "withdrawn"
)

// OpenRequest is what an open request entry tells about its subject: the catalogue's state request of a package or a version
// (R-CUR-009).
type OpenRequest struct {
	ID string
	// Version is "" for the package with its future versions.
	Version  string
	Askers   int
	Refusals int64
}

// Requests answers which subjects of a package have an open request entry in a repository (R-CUR-015): an entry per subject, keyed by
// the version, "" for the package. versions are canonical (R-CUR-006); the package's own entry is answered whatever versions holds.
// requests.Service implements it (R2b); [NoRequests] answers where none is wired.
type Requests interface {
	Open(ctx context.Context, repoID, name string, versions []string) (map[string]OpenRequest, error)
}

// NoRequests is the stub [Requests]: nothing is requested.
type NoRequests struct{}

// Open answers nothing.
func (NoRequests) Open(context.Context, string, string, []string) (map[string]OpenRequest, error) {
	return map[string]OpenRequest{}, nil
}
