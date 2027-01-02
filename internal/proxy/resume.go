package proxy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/uploads"
)

// A staged fill that was cut is continued by the next fill of its item (storage.md R-STOR-118, Q-STOR-851 to Q-STOR-856): a drain, a
// killed replica, a pre-emption, the end of an attempt's time or a connection that broke costs at most the part in flight.
//
//	FindStages ──▶ judge (age, address and account, digest) ──▶ ClaimStage ──▶ GET Range: bytes=<staged>- , If-Range
//	    │ none         │ no: drop, say why                                        │
//	    ▼              ▼                                       206 of that offset and that file ──▶ the rest is staged behind it
//	  GET of the whole file ◀──────── drop, say why ◀───────── 200, 416, another file
//
// The pipeline behind the answer (the checks before the first byte, the verification, the commit) sees a 206 as the 200 of the whole
// file whose first bytes are staged already. The parts of an unfinished multipart upload cannot be read back (Q-STOR-856): a client that
// asks for the first bytes waits for the stored file, the leader's included; one that asks for a part behind them reads it as it arrives
// ([fetcher.offerWindow]).

// The reasons a stage was dropped and its file fetched from the first byte: the label of quader_remote_staged_fills_restarted_total,
// the member restarted of a download's progress and of a failure.
const (
	RestartRangeIgnored  = "range_ignored"
	RestartRangeRefused  = "range_refused"
	RestartChanged       = "changed"
	RestartSourceChanged = "source_changed"
	RestartTooOld        = "too_old"
)

// RestartReasons lists them, for the metric's series and the API's document.
func RestartReasons() []string {
	return []string{RestartRangeIgnored, RestartRangeRefused, RestartChanged, RestartSourceChanged, RestartTooOld}
}

// stagePoll is how often a fill looks at a stage another fill's claim holds.
const stagePoll = time.Second

// resumption is what a fetch does with the stage of its item. The zero value fetches the file from its first byte.
type resumption struct {
	// stage is the claimed stage; held says that this fetch still has to give its claim back or drop it.
	stage uploads.Stage
	held  bool
	// from are the bytes the stage holds once the fetch goes on behind them, 0 for a fetch of the whole file.
	from int64
	// restarted is why a stage was dropped, "" for none.
	restarted string
}

// continuing says that the body the fetch reads is the rest of the file behind the staged bytes.
func (r *resumption) continuing() bool { return r.from > 0 }

// mayStage says that the fetch's artifact may be staged at all ([fetcher.stages] decides it for an answer's length).
func (f *fetcher) mayStage() bool {
	return f.e.o.Stager != nil && f.rq.Kind == Artifact && !passesThrough(f.rq) && hookTakesStaged(f.rq)
}

// foundStage is what the look-up of the item's stage found; the zero value says that nobody looked yet.
type foundStage struct {
	sought bool
	// free says that stage may be claimed.
	stage uploads.Stage
	free  bool
}

// seeksStage says that the fetch continues a stage of its item where there is one. A fetch beside another replica's does not: the lock
// says that the other fill runs, and the client reads this one from its first byte, which no continued fill can send it (Q-STOR-856).
func (f *fetcher) seeksStage() bool { return f.mayStage() && !f.st.beside }

// seekStageFirst is [fetcher.seekStage] of a client's fetch before it takes its slot. The request a claimed stage is judged by sends nothing
// and is not kept: the one that is sent reads its address under the slot. One that cannot be built ends the fetch. A pass's request holds
// its background slot from its beginning and looks under it.
func (f *fetcher) seekStageFirst(ctx context.Context) error {
	if !f.seeksStage() {
		return nil
	}
	return f.seekStage(ctx, func() (*http.Request, error) { return f.buildRequest(ctx) })
}

// seekStage looks for the stage of the item, once a fetch, and waits for one whose filler may have died. A failure of the look-up fetches
// the whole file: a stage only ever saves work. An error is the end of the fetch's context, or request's.
func (f *fetcher) seekStage(ctx context.Context, request func() (*http.Request, error)) (err error) {
	if !f.found.sought {
		f.found.sought = true
		f.found.stage, f.found.free, err = f.freeStage(ctx, request)
	}
	return err
}

// resume claims the stage the look-up found and makes req the request of the rest. One that was claimed since is not waited for: the whole
// file is fetched.
func (f *fetcher) resume(ctx context.Context, req *http.Request) error {
	if !f.seeksStage() {
		return nil
	}
	if err := f.seekStage(ctx, func() (*http.Request, error) { return req, nil }); err != nil || !f.found.free {
		return err
	}
	st := f.found.stage
	reason := f.judge(st, req)
	st, ok, err := f.e.o.Stager.ClaimStage(ctx, st)
	if err != nil {
		f.e.log.Warn("the stage of a cut fill cannot be continued now; the file is fetched whole", "repo", f.rq.Remote.Repo.Name, "path", f.rq.Path, "error", err)
		return ctx.Err()
	}
	if !ok && reason != RestartTooOld { // no claim is given on a stage past its age, and none can hold it
		return nil
	}
	f.res.stage, f.res.held = st, true
	if reason != "" {
		f.dropStage(ctx, reason)
		return nil
	}
	if st.Whole {
		return nil
	}
	req.Header.Set("Range", "bytes="+strconv.FormatInt(st.Received, 10)+"-")
	if v := ifRange(st.Facts); v != "" {
		req.Header.Set("If-Range", v)
	}
	return nil
}

// freeStage is the item's stage with the most bytes once no fill holds it. A claim that only runs out belongs to a fill whose replica
// died: the fetch waits for the end of its lease (storage.uploads.writer_lease), never less. A claim that is renewed belongs to a fill
// that runs, which happens where the flight lock could not be asked or the wait for its holder reached its bound: ok is false, and the
// file is fetched without the stage. request builds, once, what a claimed stage is judged by.
func (f *fetcher) freeStage(ctx context.Context, request func() (*http.Request, error)) (st uploads.Stage, ok bool, err error) {
	var req *http.Request
	left := time.Duration(-1)
	for {
		found, err := f.e.o.Stager.FindStages(ctx, f.rq.Remote.id, f.rq.Path)
		if err != nil {
			f.e.log.Warn("looking for the stage of a cut fill failed; the file is fetched whole", "repo", f.rq.Remote.Repo.Name, "path", f.rq.Path, "error", err)
			return st, false, ctx.Err()
		}
		if len(found) == 0 {
			return st, false, nil
		}
		st = found[0]
		if st.Claimed <= 0 {
			return st, true, nil
		}
		if req == nil {
			if req, err = request(); err != nil {
				return st, false, err
			}
		}
		if f.judge(st, req) != "" || (left >= 0 && st.Claimed > left) {
			return st, false, nil
		}
		left = st.Claimed
		select {
		case <-ctx.Done():
			return st, false, ctx.Err()
		case <-time.After(min(stagePoll, st.Claimed+time.Millisecond)):
		}
	}
}

// judge is why the stage is not continued whatever the upstream answers, "" when it may be.
func (f *fetcher) judge(st uploads.Stage, req *http.Request) string {
	switch digest := boundDigest(f.rq); {
	case st.Age >= f.e.o.Stager.StageMaxAge():
		return RestartTooOld
	case st.Facts.Source != sourceKey(f.rq.Remote.Settings, req.URL):
		return RestartSourceChanged
	case digest != "" && st.Facts.Digest != "" && digest != st.Facts.Digest:
		return RestartChanged
	}
	return ""
}

// ranged reads the upstream's answer to the request of the rest. A 206 of exactly the rest of the same file becomes the 200 of the whole
// file that the pipeline reads (f.res.from set). A 200 is the whole file: the stage is dropped and the body read from its first byte.
// again says that the answer is of no use and the request is to be sent again without its range. Any other answer is the upstream's
// refusal or failure: it is handled as ever, and the stage stays unless the file is gone.
func (f *fetcher) ranged(ctx context.Context, resp *http.Response) (again bool) {
	if !f.res.held {
		return false
	}
	st := f.res.stage
	switch s := resp.StatusCode; {
	case s == http.StatusPartialContent:
		if !f.sameFile(st.Facts, resp.Header) {
			f.dropStage(ctx, RestartChanged)
			return true
		}
		if from, to, total, ok := contentRange(resp.Header.Get("Content-Range")); !ok || from != st.Received || to != total-1 || total != st.Facts.Length {
			f.dropStage(ctx, RestartRangeRefused)
			return true
		}
		f.res.from = st.Received
		resp.StatusCode, resp.Status, resp.ContentLength = http.StatusOK, "200 OK", st.Facts.Length
		resp.Header.Set("Content-Length", strconv.FormatInt(st.Facts.Length, 10))
		resp.Header.Del("Content-Range")
	case s >= 200 && s < 300:
		reason := RestartRangeIgnored
		if !f.sameFile(st.Facts, resp.Header) || (resp.ContentLength >= 0 && resp.ContentLength != st.Facts.Length) {
			reason = RestartChanged
		}
		f.dropStage(ctx, reason)
	case s == http.StatusRequestedRangeNotSatisfiable:
		f.dropStage(ctx, RestartRangeRefused)
		return true
	case s == http.StatusNotFound || s == http.StatusGone:
		f.res.held = false
		f.e.o.Stager.DropStage(ctx, st) // the upstream has the file no more: nothing starts again
	}
	return false
}

// staged is the answer of a stage that holds every byte: the first answer's facts and no body. Nothing is asked of the upstream.
func (f *fetcher) staged() *http.Response {
	facts := f.res.stage.Facts
	f.res.from = f.res.stage.Received
	h := http.Header{"Content-Length": {strconv.FormatInt(facts.Length, 10)}}
	for k, v := range map[string]string{"Content-Type": facts.MediaType, "Etag": facts.ETag, "Last-Modified": facts.LastModified} {
		if v != "" {
			h.Set(k, v)
		}
	}
	resp := &http.Response{Status: "200 OK", StatusCode: http.StatusOK, Header: h, ContentLength: facts.Length, Body: http.NoBody}
	if u, err := url.Parse(facts.URL); err == nil {
		resp.Request = &http.Request{Method: http.MethodGet, URL: u}
	}
	return resp
}

// dropStage ends the claimed stage and notes why the file is fetched from its first byte: once in the log, in the metric, and for the
// download's progress and a failure's details.
func (f *fetcher) dropStage(ctx context.Context, reason string) {
	st := f.res.stage
	f.res.held, f.res.restarted = false, reason
	f.e.o.Stager.DropStage(ctx, st)
	f.e.m.stagedRestarted.WithLabelValues(reason).Inc()
	AttemptLogOf(ctx).resumed(0, reason)
	f.e.log.Info("a cut remote fill starts again from the first byte", "repo", f.rq.Remote.Repo.Name, "path", f.rq.Path, "reason", reason, "offset", st.Received)
}

// leaveStage gives the claim of a stage back that the fetch neither continued nor dropped: the upstream failed, and the next fill tries.
func (f *fetcher) leaveStage(ctx context.Context) {
	if f.res.held {
		f.res.held = false
		f.e.o.Stager.ReleaseStage(context.WithoutCancel(ctx), f.res.stage)
	}
}

// ingestStaged stages the body: behind the stage's bytes when the fetch continues one, else from the first part on. A fill that is cut
// and keeps its stage says so once in the log.
func (f *fetcher) ingestStaged(ctx context.Context, body io.Reader, resp *http.Response) (stagedFill, error) {
	o := uploads.FillOptions{
		Path: f.rq.Path, Declared: resp.ContentLength, Facts: f.stageFacts(resp),
		Refused:  func(err error) bool { return errors.Is(err, errTooLargeBody) },
		Recorded: func(n int64) { AttemptLogOf(ctx).staged(n); f.transfer.keep(n) },
		ReadOn:   f.tee != nil || f.arriving != nil, // a client reads the body, from the fetch or from its window (Q-REPO-15340)
	}
	var (
		fill stagedFill
		err  error
	)
	if resp.ContentLength < 0 { // its room and its share of the spool follow what arrives (Q-STOR-28720, Q-STOR-28730)
		o.Room, o.Caller = f.stagedRoom, f.rq.spoolKey()
	}
	if f.res.continuing() {
		o.Facts = &f.res.stage.Facts
	}
	if o.Facts != nil { // a fill nobody could continue has nothing to end early for
		o.Stop = f.stopsStaging
		f.e.staging.Add(1)
		defer f.e.staging.Add(-1)
	}
	if f.res.continuing() {
		f.res.held = false // the stager gives the claim back from here on
		AttemptLogOf(ctx).resumed(f.res.from, "")
		f.e.m.stagedContinued.Inc()
		f.e.m.stagedResumedBytes.Add(float64(f.res.from))
		f.e.log.Info("a cut remote fill continues", "repo", f.rq.Remote.Repo.Name, "path", f.rq.Path, "offset", f.res.from, "size", resp.ContentLength)
	}
	switch {
	case f.e.stageFill != nil:
		fill, err = f.e.stageFill(ctx, body, o)
	case f.res.continuing():
		fill, err = f.e.o.Stager.ContinueStage(ctx, f.res.stage, body, o)
	default:
		fill, err = f.e.o.Stager.StageFill(ctx, f.rq.Remote.id, body, o)
	}
	var cut *uploads.CutError
	if errors.As(err, &cut) {
		f.kept = cut.Kept
		reason := cut.Err
		if cause := context.Cause(ctx); cause != nil {
			reason = cause // who cut it, not that it was cut
		}
		f.e.log.Info("a remote fill was cut; the next fill of the file continues it", "repo", f.rq.Remote.Repo.Name, "path", f.rq.Path, "offset", cut.Kept,
			"size", resp.ContentLength, "reason", reason)
	}
	if errors.Is(err, uploads.ErrStopped) {
		return nil, errShuttingDown
	}
	return fill, err
}

// stopsStaging says that a staged fill ends at the part boundary it reached because its replica shuts down (R-ARCH-024): a background
// fill nobody waits for at once, any other one when the shutdown's time runs out ([Engine.Quiesce]).
func (f *fetcher) stopsStaging() bool {
	return f.e.stopStaging.Load() || (f.e.draining.Load() && f.rq.background() && f.fl.joined.Load() == 0)
}

// stageFacts are what a later fill checks before it continues this one, nil when the answer gives nothing to check a continuation by
// (Q-STOR-854): the length must be announced, the bytes sent as they are, and the file fixed by a strong ETag, by a Last-Modified that is
// a strong validator (RFC 9110 section 8.8.2.2: a second or more before the answer's Date) of an answer that sent no ETag, or by its own
// digest of SHA-256 or stronger that the format knows and the remote's policy holds the bytes to.
func (f *fetcher) stageFacts(resp *http.Response) *uploads.StageFacts {
	h := resp.Header
	enc := h.Get("Content-Encoding")
	if resp.ContentLength < 0 || (enc != "" && !strings.EqualFold(enc, "identity")) || strings.EqualFold(h.Get("Accept-Ranges"), "none") || f.plain == nil {
		return nil
	}
	facts := &uploads.StageFacts{
		Source: sourceKey(f.rq.Remote.Settings, f.plain.URL), ETag: h.Get("ETag"), Length: resp.ContentLength, Digest: boundDigest(f.rq),
		MediaType: h.Get("Content-Type"), URL: f.finalAddress(resp),
	}
	if lm := lastModified(h); !f.tagDropped && !lm.IsZero() && strongDate(h, lm) {
		facts.LastModified = h.Get("Last-Modified")
	}
	if ifRange(*facts) == "" && facts.Digest == "" {
		return nil
	}
	return facts
}

// strongDate says that a Last-Modified is a strong validator: the answer's Date is at least a second later.
func strongDate(h http.Header, lm time.Time) bool {
	date, err := http.ParseTime(h.Get("Date"))
	return err == nil && date.Sub(lm) >= time.Second
}

// ifRange is the validator the request of the rest carries, "" when only the file's digest holds the parts together. RFC 9110 section
// 13.1.5 takes a strong ETag, and a date only of a file that has no ETag.
func ifRange(facts uploads.StageFacts) string {
	switch {
	case facts.ETag == "":
		return facts.LastModified
	case strings.HasPrefix(facts.ETag, "W/"):
		return ""
	}
	return facts.ETag
}

// sameFile says that an answer's validators are those of the staged bytes; one the answer leaves out says nothing. An entity tag that was
// dropped ([keepHead]) is another tag than the one kept.
func (f *fetcher) sameFile(facts uploads.StageFacts, h http.Header) bool {
	if f.tagDropped && facts.ETag != "" {
		return false
	}
	etag, lm := h.Get("ETag"), h.Get("Last-Modified")
	return (etag == "" || facts.ETag == "" || etag == facts.ETag) && (lm == "" || facts.LastModified == "" || lm == facts.LastModified)
}

// boundDigest is the file's own digest where the format knows one of SHA-256 or stronger before the fetch and the remote's policy holds the
// bytes to it, "" otherwise.
func boundDigest(rq Request) string {
	if !binding(rq.Remote.Settings.Integrity.ChecksumPolicy, rq.AlwaysVerify) {
		return ""
	}
	switch {
	case len(rq.Expected.SHA256) > 0:
		return "sha256:" + hex.EncodeToString(rq.Expected.SHA256)
	case len(rq.Expected.SHA512) > 0:
		return "sha512:" + hex.EncodeToString(rq.Expected.SHA512)
	}
	return ""
}

// sourceKey names the address of the file and the account it is fetched with (Q-STOR-854): another upstream URL, user, secret reference,
// client certificate or header starts the file again. It holds nothing derived from a secret's value: a password that is rotated in
// place keeps the account and the stage.
func sourceKey(s repository.RemoteSettings, u *url.URL) string {
	bare := *u
	bare.User = nil
	b, err := json.Marshal([]any{bare.String(), s.AuthMode, s.Username, s.Password, s.ClientCertificate, s.Headers})
	if err != nil {
		return "" // no settings value fails to marshal; an empty key equals no recorded one that has bytes
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// settleStaging is the shutdown's word to the staged fills that still run (R-ARCH-024 step 4): each ends at its current part and keeps its
// stage. It returns when none runs, after most, or with ctx; what still runs then is cancelled and loses the part in flight.
func (e *Engine) settleStaging(ctx context.Context, most time.Duration) {
	e.stopStaging.Store(true)
	if d, ok := ctx.Deadline(); ok {
		most = min(most, time.Until(d)*3/5)
	}
	end := time.NewTimer(most)
	defer end.Stop()
	for e.staging.Load() > 0 {
		select {
		case <-ctx.Done():
			return
		case <-end.C:
			return
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// stageSettle is the most of the shutdown's last seconds the staged fills get to end their part before the fetches are cancelled.
const stageSettle = 3 * time.Second

// stagingState is the engine's part of the shutdown of staged fills.
type stagingState struct {
	// staging counts the staged fills that read their body and can be continued; stopStaging tells them to end at their current part.
	staging     atomic.Int64
	stopStaging atomic.Bool
}
