package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/mirror/quota"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// The attempt's record of its exchanges with the upstream (remote-curation.md R-CUR-034, Q-CUR-311): a value in the context of one
// attempt of the download queue (or of one client's fetch) that the engine writes after each answer it receives, the fetch's and
// the discovery request's alike, and that [Describe] reads to classify an error whose code does not say what happened (a format's
// upstream_error after a success it could not read). It holds what Quader measured of the answer and nothing the upstream or Quader
// sent besides: the method, the address without its query, the status, the media type, the bytes, the time and the host that
// answered. Never a header, a cookie, a token or a body (docs/security/remote-curation.md). The circuit reads nothing of it.
//
//	attempt ──▶ WithAttemptLog(ctx) ──▶ engine: answer ──▶ recordAnswer (status, type, address) ──▶ body read ──▶ bytes, time, whole
//	                                                                                                   │
//	error of the attempt ──▶ Describe(ctx, err) ──▶ the bound mark, else the code's row, else the last answer ◀──┘

// contentTypeBytes bounds the media type an answer keeps (R-CUR-035).
const contentTypeBytes = 100

// Answer is what an attempt measured of one answer of the upstream.
type Answer struct {
	// Method is the request's method.
	Method string
	// Address is scheme, host, port and path of the request as Quader sent it, without its query (addressOf).
	Address string
	// Status is the answer's status.
	Status int
	// ContentType is the answer's media type as it declared it, at most 100 bytes.
	ContentType string
	// Received are the bytes of the body read; Expected those the answer announced, -1 for none.
	Received, Expected int64
	// Took is the time from sending the request to the last byte read of its answer.
	Took time.Duration
	// AnsweredHost is the host the answer came from after redirects, without path and query; "" where it is the host asked.
	AnsweredHost string
	// Whole reports that the body was read to its end (a HEAD's empty one included).
	Whole bool
	// head is the first 512 bytes of a body not declared binary, as read: the excerpt of a success the format refused (R-CUR-035).
	head []byte
}

// exchange is the answer as a failure keeps it (R-CUR-035), in the role of its request.
func (a Answer) exchange(role remotecuration.ExchangeRole) remotecuration.FailureExchange {
	x := remotecuration.FailureExchange{
		Role: role, Method: a.Method, Address: a.Address, Status: a.Status, ContentType: a.ContentType, Received: a.Received,
		Ms: a.Took.Milliseconds(), AnsweredHost: a.AnsweredHost,
	}
	if a.Expected > 0 {
		x.Expected = a.Expected
	}
	return x
}

// Success reports whether the answer's status is a success.
func (a Answer) Success() bool { return a.Status >= 200 && a.Status < 300 }

// AttemptLog is the record of an attempt's exchanges. Its methods are safe on a nil log, which records nothing.
type AttemptLog struct {
	mu   sync.Mutex
	last Answer
	has  bool
	// plan is the last answer before the first [AttemptLog.Begin]: the last document the plan read (R-CUR-035); begun reports that
	// the plan has ended.
	plan    Answer
	hasPlan bool
	begun   bool
	// gen counts the answers recorded, so that the body of an earlier answer still being read does not write into a later one.
	gen uint64
	// from and restarted are what the current step did with the stage of a cut fill (storage.md R-STOR-118): the byte it went on from, or
	// why the file starts again. kept are the bytes the attempt's staged fills recorded for a later fill to go on from.
	from      int64
	restarted string
	kept      int64
	// cut is why the engine cut an answer whose body had begun (http.ErrAbortHandler says nothing), nil for none.
	cut error
	// stale is why the engine answered a stored document past its period instead of a renewed one, nil for none. sent reports that a
	// request of the attempt went to an upstream.
	stale error
	sent  bool
	// unstored is the object store's error that left what was fetched unstored, nil for none.
	unstored error
}

type attemptLogKey struct{}

// WithAttemptLog returns ctx carrying a new, empty record of an attempt's exchanges; one in ctx already is shadowed.
func WithAttemptLog(ctx context.Context) context.Context {
	return context.WithValue(ctx, attemptLogKey{}, &AttemptLog{})
}

// AttemptLogOf is the record of the attempt ctx runs in; nil for none.
func AttemptLogOf(ctx context.Context) *AttemptLog {
	l, _ := ctx.Value(attemptLogKey{}).(*AttemptLog)
	return l
}

// Last is the attempt's last answer since its log began or [AttemptLog.Begin] was called; ok is false for none.
func (l *AttemptLog) Last() (Answer, bool) {
	if l == nil {
		return Answer{}, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.last, l.has
}

// Begin starts a new step of the attempt (the next file of a download, the file a client asked for): an error raised from here on is
// not classified by an answer of an earlier step. The first call ends the plan, whose last answer the log keeps as the plan's exchange.
func (l *AttemptLog) Begin() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.begun {
		l.begun, l.plan, l.hasPlan = true, l.last, l.has
	}
	l.has = false
	l.from, l.restarted = 0, ""
	l.gen++
}

// resumed notes that the step's file goes on from byte from, or that its stage was dropped for the reason restarted.
func (l *AttemptLog) resumed(from int64, restarted string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.from, l.restarted = from, restarted
}

// resumption is what [AttemptLog.resumed] noted for the current step.
func (l *AttemptLog) resumption() (from int64, restarted string) {
	if l == nil {
		return 0, ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.from, l.restarted
}

// staged counts bytes a staged fill recorded so that the next fill of the file does not fetch them again.
func (l *AttemptLog) staged(n int64) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.kept += n
}

// cutBy notes err as the reason of an answer the engine is about to cut: its body has begun, so no error can be answered.
func (l *AttemptLog) cutBy(err error) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cut = err
}

// Cut is why the engine cut the answer of the attempt with http.ErrAbortHandler after its body had begun, nil where it did not or the
// reason is unknown: a caller inside the process that runs a route (a copy's fetch, storage.md Q-STOR-21860) classifies it as the error
// an unbegun answer would have been.
func (l *AttemptLog) Cut() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.cut
}

// unrenewed notes err as the reason of a document that is answered without having been renewed.
func (l *AttemptLog) unrenewed(err error) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stale = err
}

// Unrenewed is why the document the engine answered the attempt with is not a renewed one in the cache: the remote is offline, the circuit
// is open, the refresh failed, or what the refresh brought could not be stored. The answer is no error, so a caller that needs the document
// renewed (a copy, formats/pypi.md Q-PYPI-7170) classifies this one. Nil where the document is current.
func (l *AttemptLog) Unrenewed() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stale
}

// leftUnstored notes err, the object store's, as the reason that what the attempt fetched is not stored; nil notes nothing.
func (l *AttemptLog) leftUnstored(err error) {
	if l == nil || err == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.unstored = err
}

// Unstored is the object store's error for which what the attempt fetched went to its reader alone and is not stored (repositories-and-proxy.md
// R-REPO-025); nil for none. The answer is no error, so a caller that needs the file stored (a copy's fetch) classifies this one.
func (l *AttemptLog) Unstored() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.unstored
}

// sending notes that a request of the attempt goes to an upstream now.
func (l *AttemptLog) sending() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sent = true
}

// Sent reports whether a request of the attempt went to an upstream: an attempt whose time ran out before one did waited inside Quader.
func (l *AttemptLog) Sent() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sent
}

// Kept are the bytes the attempt staged for a later one to go on from: the progress of an attempt that ran out of time and stored no
// file (remote-curation.md R-CUR-034).
func (l *AttemptLog) Kept() int64 {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.kept
}

// Exchanges are the answers a failure of the attempt keeps (R-CUR-035): the plan's last and the current step's last, at most two,
// oldest first; an answer of the plan while the plan runs is the plan's.
func (l *AttemptLog) Exchanges() []remotecuration.FailureExchange {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []remotecuration.FailureExchange
	if l.hasPlan {
		out = append(out, l.plan.exchange(remotecuration.ExchangePlan))
	}
	if l.has {
		role := remotecuration.ExchangePlan
		if l.begun {
			role = remotecuration.ExchangeFile
		}
		out = append(out, l.last.exchange(role))
	}
	return out
}

// noteQuota hands what the answer says is left of the upstream's rate limit to the mirror pass whose request of ctx it answers
// (repositories-and-proxy.md R-REPO-054, Q-REPO-38640).
func noteQuota(ctx context.Context, resp *http.Response) {
	if resp == nil || !quota.Noted(ctx) {
		return
	}
	if q, ok := upstream.QuotaOf(resp.Header, time.Now()); ok {
		quota.Note(ctx, q)
	}
}

// recordAnswer writes the answer resp to the request asked, sent at sent, into the attempt's record of ctx and returns the body that
// counts the bytes read of it; without a record in ctx the body is returned as it is. The answer's quota goes to the
// mirror pass that asked (noteQuota).
func recordAnswer(ctx context.Context, method string, asked *url.URL, resp *http.Response, sent time.Time) io.ReadCloser {
	noteQuota(ctx, resp)
	l := AttemptLogOf(ctx)
	if l == nil || resp == nil {
		if resp == nil {
			return nil
		}
		return resp.Body
	}
	a := Answer{
		Method: method, Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), Expected: resp.ContentLength,
		Took: time.Since(sent), Whole: method == http.MethodHead || resp.Body == nil || resp.Body == http.NoBody,
	}
	if len(a.ContentType) > contentTypeBytes {
		a.ContentType = a.ContentType[:contentTypeBytes]
	}
	if asked != nil {
		a.Address = addressOf(asked)
	}
	if resp.Request != nil && resp.Request.URL != nil && (asked == nil || resp.Request.URL.Host != asked.Host) {
		a.AnsweredHost = resp.Request.URL.Host
	}
	if a.Address == "" {
		a.Address = answeredAddress(resp, nil)
	}
	l.mu.Lock()
	l.gen++
	gen := l.gen
	l.last, l.has = a, true
	l.mu.Unlock()
	if resp.Body == nil {
		return nil
	}
	return &attemptBody{rc: resp.Body, l: l, gen: gen, sent: sent, text: !binaryMedia(a.ContentType)}
}

// attemptBody counts what is read of an answer's body into the record of its answer.
type attemptBody struct {
	rc   io.ReadCloser
	l    *AttemptLog
	gen  uint64
	sent time.Time
	// text: the answer is not declared binary, so its first bytes are kept for an excerpt.
	text bool
}

func (c *attemptBody) Read(p []byte) (int, error) {
	n, err := c.rc.Read(p)
	c.l.mu.Lock()
	if c.l.gen == c.gen && c.l.has {
		if room := excerptBytes - len(c.l.last.head); c.text && room > 0 && n > 0 {
			c.l.last.head = append(c.l.last.head, p[:min(n, room)]...)
		}
		c.l.last.Received += int64(n)
		c.l.last.Took = time.Since(c.sent)
		if errors.Is(err, io.EOF) {
			c.l.last.Whole = true
		}
	}
	c.l.mu.Unlock()
	return n, err
}

func (c *attemptBody) Close() error { return c.rc.Close() }

// Attempts is the download queue's describer of a bulk's step (queue.Describer): a record of exchanges per step, read by [Describe].
type Attempts struct{}

// Attempt returns ctx carrying a new record of exchanges.
func (Attempts) Attempt(ctx context.Context) context.Context { return WithAttemptLog(ctx) }

// Describe is [Describe].
func (Attempts) Describe(ctx context.Context, err error) remotecuration.Failure {
	return Describe(ctx, err)
}
