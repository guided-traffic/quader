package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"hash"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// What a replica remembers of a file it refused (R-REPO-040, Q-REPO-744). A client asks again after a 502, and every fetch is a whole
// transfer that ends the same, so a client's next requests for the path get the refusal without asking the upstream, for five minutes
// or until something that can change it changed. The note lives in the replica's memory alone: a release that relaxes a rule starts
// without any, and nobody else can write one.
//
//	refused ──▶ Quader's own rule, reader or bound on the bytes ──────────────────▶ holds
//	        └─▶ integrity, invalid, not the package asked ──▶ the same bytes again ─▶ holds
//	        └─▶ integrity by the format's check, no digest announced ──────▶ nothing is noted
//	        └─▶ anything that may pass, no 502, no byte read ─▶ nothing is noted

// CacheRefusals is the name of the registered cache of the refusals a replica remembers.
const CacheRefusals = "proxy_refusals"

// refusalHold is how long a refusal is remembered, from when it was decided: the period of an item whose fill could not restore it
// (unrepairedBackoff, Q-REPO-205), for the same reason.
const refusalHold = 5 * time.Minute

type refusalKey struct {
	repo          int64
	path, variant string
}

// refusal is what is remembered of one.
type refusal struct {
	// err is the answer without its headers and its Retry-After, its cause a reader's refusal alone; side is whose failure it was.
	err  *errs.Error
	side remotecuration.FailureSide
	// sentAt is when the refused fetch sent its request (what an invalidation ends), decidedAt when Quader refused the answer.
	sentAt, decidedAt time.Time
	// version is the repository's config_version and want the digests the request announced: with others the upstream is asked.
	version int64
	want    Digests
	// got is the SHA-256 of the refused bytes, zero for a body that was not read whole.
	got [32]byte
	// holds: the refusal answers. False for one that may pass, until the same bytes are refused again.
	holds bool
}

// heldRefusal is the cause of a remembered refusal's answer; reader is what a reader of Quader's refused, nil for any other refusal.
type heldRefusal struct {
	side   remotecuration.FailureSide
	reader error
}

func (h *heldRefusal) Unwrap() error { return h.reader }

func (*heldRefusal) Error() string {
	return "proxy: the replica remembers that it refused what the upstream sent, and did not ask it again"
}

// heldRefusalOf finds the mark of a remembered refusal in err.
func heldRefusalOf(err error) (*heldRefusal, bool) {
	var h *heldRefusal
	return h, errors.As(err, &h)
}

func registerRefusals(r *cache.Registry) *cache.Cache[refusalKey, refusal] {
	return cache.Register(r, CacheRefusals, cache.Options[refusalKey, refusal]{MaxEntries: 4096, SafetyTTL: refusalHold})
}

func refusalKeyOf(rq Request) refusalKey {
	return refusalKey{repo: rq.Remote.id, path: rq.Path, variant: rq.Variant}
}

// refusedBefore is the answer of a client's request for a path whose bytes this replica refused, nil when the upstream is to be asked.
// A background request always asks: a person's Retry, a bulk and a mirror's pass are how a repaired file is found.
func (e *Engine) refusedBefore(rq Request) error {
	if e.refusals == nil || rq.background() {
		return nil
	}
	n, ok := e.refusals.Get(refusalKeyOf(rq))
	if !ok || !n.holds || !e.refusalCounts(rq, n) {
		return nil
	}
	ago := max(e.now().Sub(n.decidedAt).Truncate(time.Second), time.Second)
	says := "This is the answer of a fetch " + spoken(ago) + " ago; Quader asks the upstream again in " + spoken(refusalHold-ago) + "."
	c := *n.err
	c.Detail = follow(c.Detail, says)
	if c.ForwardDetail != "" {
		c.ForwardDetail = follow(c.ForwardDetail, says)
	}
	c.Err = &heldRefusal{side: n.side, reader: n.err.Err}
	return &c
}

// refusalCounts says that nothing that can change the refusal n happened since: the hold, the repository's settings, the announced
// digests and the invalidations, as for a negative entry (R-REPO-028, R-REPO-045).
func (e *Engine) refusalCounts(rq Request, n refusal) bool {
	return e.now().Sub(n.decidedAt) < refusalHold && n.version == rq.Remote.Repo.Version && n.want.equal(rq.Expected) &&
		(e.o.Invalid == nil || e.o.Invalid.NegativeValid(rq.Remote.id, rq.Path, n.sentAt))
}

func (d Digests) equal(o Digests) bool {
	return bytes.Equal(d.SHA256, o.SHA256) && bytes.Equal(d.SHA512, o.SHA512) && bytes.Equal(d.SHA1, o.SHA1) && bytes.Equal(d.MD5, o.MD5)
}

// refuse ends a fetch whose bytes Quader read and refused with err: a client's failed download (R-CUR-011), and what the replica
// remembers. got is the SHA-256 of the bytes, zero where the body was not read whole.
func (f *fetcher) refuse(ctx context.Context, err error, got [32]byte, status int) flightResult {
	if ownShare(err) {
		return f.shareHeld(err) // a request the format's reading made for the leader met the leader's share: the bytes are not refused
	}
	f.clientFailure(ctx, err)
	f.noteRefusal(ctx, err, got)
	return flightResult{err: err, status: status}
}

// noteRefusal remembers a refusal another attempt repeats (R-CUR-034): Quader's own rule or bound on the bytes at once, one of the
// upstream's kind when the same bytes are refused again. Nothing else speaks about the bytes: an answer that is no 502, a secret or a
// quota (no settings version tells that it is back), a cut or cancelled fetch, a refusal that rests on another file's remembered one, a
// digest only the format's check knows (Request.FormatChecked): no announced digest tells when the metadata name another.
func (f *fetcher) noteRefusal(ctx context.Context, err error, got [32]byte) {
	e, rq := f.e, f.rq
	ee, ok := errs.As(err)
	if e.refusals == nil || !ok || ee.Kind != errs.UpstreamFailed || ctx.Err() != nil || f.cutOff() ||
		errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return
	}
	if _, held := heldRefusalOf(err); held {
		return
	}
	why := Describe(ctx, err)
	if why.Class == remotecuration.ClassIntegrity && rq.FormatChecked && rq.Expected.equal(Digests{}) {
		return
	}
	n := refusal{
		err: bare(ee), side: why.Side, sentAt: f.sentAt, decidedAt: e.now(), version: rq.Remote.Repo.Version, want: rq.Expected, got: got,
	}
	key := refusalKeyOf(rq)
	switch why.Class {
	case remotecuration.ClassContentRefused, remotecuration.ClassBound:
		n.holds = true
	case remotecuration.ClassIntegrity, remotecuration.ClassUpstreamInvalid, remotecuration.ClassUpstreamUnexpected:
		prev, found := e.refusals.Get(key)
		n.holds = found && got != [32]byte{} && prev.got == got && e.refusalCounts(rq, prev)
	default:
		return
	}
	e.refusals.Set(key, n)
}

// bare is what is kept of a refusal's answer: its cause chain may hold a request, its Retry-After would invite the attempt that repeats
// it. The bound that refused it and the words of the reader that did stay, since the failure's class rests on them.
func bare(ee *errs.Error) *errs.Error {
	c := *ee
	if b, ok := errs.BoundOf(ee); ok {
		c.Bound = &b
	}
	c.Err, c.RetryAfter, c.Headers = nil, 0, nil
	if r, ok := errs.RefusalOf(ee); ok && r != ee {
		c.Err = errs.E(r.Kind, r.Code, r.Detail, errs.WithOwnRule())
	}
	return &c
}

// forgetRefusal ends what the replica remembers of the path: a fetch took what the upstream serves now.
func (e *Engine) forgetRefusal(rq Request) {
	if e.refusals != nil {
		e.refusals.Remove(refusalKeyOf(rq))
	}
}

// refusedStatus is the status of a remembered refusal: answered without asking.
func refusedStatus() CacheStatus { return CacheStatus{Hit: true, Detail: detailRefused} }

// failedStatus is the status of a request whose fetch failed with err: the upstream's status, or none asked for a remembered refusal.
func failedStatus(err error, status int) CacheStatus {
	if _, held := heldRefusalOf(err); held {
		return refusedStatus()
	}
	if isPaced(err) {
		return CacheStatus{} // nothing was forwarded
	}
	return CacheStatus{Forwarded: "uri-miss", FwdStatus: status}
}

// follow appends a sentence to a detail.
func follow(detail, sentence string) string {
	detail = strings.TrimSpace(detail)
	if detail == "" {
		return sentence
	}
	if !strings.HasSuffix(detail, ".") {
		detail += "."
	}
	return detail + " " + sentence
}

// spoken is a duration of whole seconds in words: "40 s", "4 min", "4 min 20 s".
func spoken(d time.Duration) string {
	m, s := int(d/time.Minute), int(d%time.Minute/time.Second)
	switch {
	case m == 0:
		return strconv.Itoa(s) + " s"
	case s == 0:
		return strconv.Itoa(m) + " min"
	}
	return strconv.Itoa(m) + " min " + strconv.Itoa(s) + " s"
}

// readBody hashes a body that a format's reader wraps, so that a refusal at its end can name the bytes it refused, and keeps the failure
// of the transfer, which is no refusal whatever the format says of it.
type readBody struct {
	io.ReadCloser
	n     int64
	h     hash.Hash
	whole bool
	err   error
}

func (b *readBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.n += int64(n)
	b.h.Write(p[:n])
	switch {
	case err == io.EOF:
		b.whole = true
	case err != nil && b.err == nil:
		b.err = err
	}
	return n, err
}

// sum is the SHA-256 of a body read whole, zero for any other and for none.
func (b *readBody) sum() (d [32]byte) {
	if b != nil && b.whole {
		b.h.Sum(d[:0])
	}
	return d
}

// accept asks the format whether it takes the answer (Adapter.AcceptResponse). A body the format reads, or wraps in a reader of its own,
// is hashed from its first byte; one it leaves alone is not. read says that the format took bytes of it.
func (f *fetcher) accept(resp *http.Response) (read bool, err error) {
	body := resp.Body
	under := &readBody{ReadCloser: body, h: sha256.New()}
	resp.Body, f.read = under, nil
	err = f.rq.Adapter.AcceptResponse(f.rq.Path, resp)
	if read = under.n > 0; read || resp.Body != io.ReadCloser(under) {
		f.read = under
	} else {
		resp.Body = body
	}
	return read, err
}
