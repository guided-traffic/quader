package engine

import (
	"bytes"
	"errors"
	"io"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/bastion/guard"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
)

// write is the flow of a method other than GET and HEAD (R-BAS-095). A read route that takes a body, as the format table's
// readWithBody lists it, is forwarded with its body and the caller's credential. Every other request is a write: the Bastion
// refuses it itself, 403 read_only in the format's error shape, before it reads a byte of the body or looks at the credential,
// and asks the main installation nothing (Q-BAS-336). The anonymous token request of the registry root never comes here: the
// Bastion answers it before (R-BAS-094).
func (e *engine) write(q *rq) {
	if !q.facts.ReadsWithBody(q.r.Method, q.r.URL.EscapedPath()) {
		e.refuse(q, errReadOnly(), metrics.RefusedReadOnly)
		return
	}
	if max := int64(e.cfg.Main.MaxForwardedBody); q.r.ContentLength > max {
		e.refuse(q, errTooLarge(), metrics.RefusedReadOnly)
		return
	}
	// The steps of a GET, in its order: what the Bastion refuses itself costs the main installation nothing (R-BAS-096, R-BAS-036).
	if !e.stepCredentials(q) || !e.stepBudget(q) || !e.stepKeptInvalid(q) {
		return
	}
	if !e.d.Link.Reachable() {
		e.unreachable(q)
		return
	}
	e.forwardWithBody(q)
}

// forwardWithBody forwards a read route that takes a body (R-BAS-095): the caller's credential and the body, at most
// max_forwarded_body. The miss is admitted and charged before a byte of the body is read, so a refused one costs no memory. The
// answer is pass: nothing of it is kept but what its marking says of the credential (recordSubject). Its shape and package are not
// kept, because a refusal's status may differ between this method and a GET (Q-BAS-598).
func (e *engine) forwardWithBody(q *rq) {
	if v := e.d.Guard.Miss(q.ctx(), q.addr, guard.Credentialed(!q.cred.anonymous)); !v.Allowed {
		e.refuseVerdict(q, v)
		return
	}
	if !e.chargeUpstream(q) {
		return
	}
	fr := e.forwardRequest(q)
	fr.Method = q.r.Method
	body, length, release, fault := e.requestBody(q, int64(e.cfg.Main.MaxForwardedBody))
	defer release()
	switch fault {
	case bodyTooLarge:
		e.refuse(q, errTooLarge(), metrics.RefusedReadOnly)
		return
	case bodyBusy:
		e.refuse(q, errBusy(), metrics.RefusedBusy)
		return
	}
	fr.ContentLength = length
	sent := e.now()
	resp, err := e.d.Main.Do(q.ctx(), mainclient.Forward{
		Request: fr, Class: e.budgetClass(q), Kind: mainclient.KindForward, ClientAddress: q.clientText, Body: body,
	})
	if err != nil {
		e.mainError(q, err)
		return
	}
	defer resp.Body.Close()
	q.mainRequestID = resp.Header.Get("X-Request-Id")
	if !resp.Marked && resp.Status >= 500 {
		e.fail(q, mainclient.ErrUnreachable)
		return
	}
	if err := e.locationError(resp.Header); err != nil {
		e.mainError(q, err)
		return
	}
	if resp.Marked {
		e.recordSubject(q, resp, sent)
	}
	e.passThrough(q, resp, nil, metrics.ClassPass, metrics.ResultMiss)
}

// chunkedBodyShare is how many times max_forwarded_body a replica holds at most for the chunked bodies of all its requests
// together. A constant, not a key: it only has to bound the sum (R-BAS-095).
const chunkedBodyShare = 4

type bodyFault int

const (
	bodyOK bodyFault = iota
	bodyTooLarge
	bodyBusy
)

var errBodyBusy = errors.New("the replica holds its bound of chunked bodies")

// requestBody returns the caller's body for the real request: streamed when its length is known, held in memory when it is not,
// up to limit per request and chunkedBodyShare × limit across the replica's requests. release gives the held bytes back.
func (e *engine) requestBody(q *rq, limit int64) (r io.Reader, length int64, release func(), fault bodyFault) {
	release = func() {}
	if q.form != nil {
		return bytes.NewReader(q.form), int64(len(q.form)), release, bodyOK
	}
	if q.r.ContentLength >= 0 {
		return io.LimitReader(q.r.Body, q.r.ContentLength), q.r.ContentLength, release, bodyOK
	}
	h := &heldReader{r: q.r.Body, held: &e.bodyHeld, max: chunkedBodyShare * limit}
	release = h.release
	b, err := io.ReadAll(io.LimitReader(h, limit+1))
	switch {
	case errors.Is(err, errBodyBusy):
		return nil, 0, release, bodyBusy
	case err != nil || int64(len(b)) > limit:
		return nil, 0, release, bodyTooLarge
	}
	return bytes.NewReader(b), int64(len(b)), release, bodyOK
}

// heldReader charges every byte it reads to the replica's count of held body bytes and fails once the count passes max.
type heldReader struct {
	r    io.Reader
	held *atomic.Int64
	max  int64
	n    int64
}

func (h *heldReader) Read(p []byte) (int, error) {
	n, err := h.r.Read(p)
	if n > 0 {
		h.n += int64(n)
		if h.held.Add(int64(n)) > h.max {
			return n, errBodyBusy
		}
	}
	return n, err
}

func (h *heldReader) release() { h.held.Add(-h.n) }
