package proxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
)

// AppendOnly is what the engine needs of a format whose upstream only appends to some of its documents between rewrites of its own
// (RubyGems' compact index `versions`, formats/rubygems.md R-GEMS-016): such a stored document is refreshed by its tail
// (repositories-and-proxy.md R-REPO-027, ADR-741). internal/formathost adapts a formats.AppendOnlyDocuments to it.
type AppendOnly interface {
	// AppendsOnly says that the upstream only appends to the document at path and variant.
	AppendsOnly(path, variant string) bool
}

// errOverlap ends the read of an appended document whose tail does not begin with the stored document's last byte: the upstream's
// file is not the stored one with lines added (it was rewritten), and the document is fetched whole.
var errOverlap = errors.New("proxy: the upstream's tail does not start with the stored document's last byte")

// storedReadError is a failure to read the stored document an append starts from: the document is fetched whole.
type storedReadError struct{ err error }

func (e *storedReadError) Error() string {
	return "proxy: reading the stored document to append to: " + e.err.Error()
}
func (e *storedReadError) Unwrap() error { return e.err }

// appendTail refreshes an expired stored document the adapter names append-only by its tail, as a RubyGems client refreshes its copy
// of `versions` (R-REPO-027, ADR-741):
//
//	GET, Range: bytes=<size-1>-, If-None-Match ──304──▶ renewed (notModified)
//	                                          ──206──▶ the stored bytes, then the tail after the overlapping byte, spooled; the SHA-256
//	                                                    of the whole equals Repr-Digest (or Digest) ──▶ stored as the new version
//	                                          ──200──▶ the whole document, stored as the GET's answer is
//	                                          ──416, a 206 without a digest, of another range, with another first byte or digest──▶
//	                                                    done false: the GET that follows fetches it whole, without validators
//	                                          ──any other status──▶ read as the GET's answer is (gone, a failure, a refusal)
//
// done is true when the answer is the fetch's result.
func (f *fetcher) appendTail(ctx context.Context) (res flightResult, done bool) {
	rq := f.rq
	ao, ok := rq.Adapter.(AppendOnly)
	if !ok || rq.Kind != Metadata || !f.haveStored || f.stored.moved || f.stored.Damaged() || f.stored.Size < 1 || f.unconditional ||
		!ao.AppendsOnly(rq.Path, rq.Variant) {
		return flightResult{}, false
	}
	req, err := f.request(ctx) // the GET with the stored copy's validators: a 304 renews it
	if err != nil {
		return flightResult{err: err}, true
	}
	req.Header.Set("Range", tailRange(f.stored.Size))
	resp, rcancel, idle, err := f.send(ctx, req)
	if err != nil {
		return f.transportFailure(ctx, err, false), true
	}
	defer rcancel()
	defer func() { _ = resp.Body.Close() }()
	step, want, why := tailDecision(resp.StatusCode, resp.Header, f.stored.Size)
	switch step {
	case tailRead:
		return f.respond(ctx, resp, idle), true
	case tailAppend:
		if res, done := f.appended(ctx, resp, idle, want); done {
			return res, true
		}
		why = "the appended document is not the upstream's"
	}
	f.e.log.Debug("an append-only document is fetched whole", "repo", rq.Remote.Repo.Name, "path", rq.Path, "reason", why)
	f.unconditional, f.conditional = true, false
	return flightResult{}, false
}

// tailRange is the Range of a tail refresh: from the stored document's last byte, so that the range is never empty and the answer's
// first byte shows whether the stored document is still the upstream's beginning.
func tailRange(size int64) string { return "bytes=" + strconv.FormatInt(size-1, 10) + "-" }

// tailStep is what the answer to a tail refresh makes the engine do.
type tailStep int

const (
	// tailRead: the answer is read as the GET's is: a 304 renews the stored document, a 200 is the whole document, every other status
	// is gone, a failure or a refusal.
	tailRead tailStep = iota
	// tailAppend: the 206's tail is appended to the stored document and the result held to the SHA-256 the answer announced.
	tailAppend
	// tailWhole: the document is fetched whole, without validators.
	tailWhole
)

// tailDecision reads the status and headers of the answer to a tail refresh of a stored document of size bytes: the step, for an append
// the SHA-256 the whole document must have, and for a whole fetch why.
func tailDecision(status int, h http.Header, size int64) (step tailStep, want []byte, why string) {
	switch status {
	case http.StatusPartialContent:
	case http.StatusRequestedRangeNotSatisfiable:
		return tailWhole, nil, "the upstream's document is shorter than the stored one"
	default:
		return tailRead, nil, ""
	}
	first, last, complete, ok := contentRange(h.Get("Content-Range"))
	switch {
	case !ok:
		return tailWhole, nil, "the answer names no single byte range"
	case first != size-1 || (complete >= 0 && last != complete-1):
		return tailWhole, nil, "the answer is another range than the tail"
	}
	want, ok = announcedSHA256(h)
	if !ok {
		return tailWhole, nil, "the answer announces no SHA-256 of the document"
	}
	return tailAppend, want, ""
}

// appended stores the stored document with the 206's tail appended, when the whole has the SHA-256 the answer announced (want). done is
// false when it is not the upstream's document: the tail does not begin with the stored last byte, the digest differs, or the stored
// document cannot be read; the caller then fetches the document whole. The caller closes resp's body.
func (f *fetcher) appended(ctx context.Context, resp *http.Response, idle *atomic.Bool, want []byte) (res flightResult, done bool) {
	size := f.stored.Size
	// The checks before the first byte are those of the whole document's answer: the format's, the media type, the limit and the spool's
	// admission of the length the result will have.
	whole := *resp
	if resp.ContentLength >= 0 {
		whole.ContentLength = size - 1 + resp.ContentLength
	}
	if res, ok := f.admitBody(ctx, &whole); !ok {
		return res, true
	}
	fetchedUs, err := f.e.dbNow(ctx)
	if err != nil {
		return flightResult{err: err}, true
	}
	stored, err := f.e.openOf(ctx, f.stored.Digest, size)
	if err != nil {
		return flightResult{}, false
	}
	defer func() { _ = stored.Close() }()
	f.box.set(CacheStatus{Forwarded: "stale", FwdStatus: resp.StatusCode, Stored: true}.Header())
	tail, tailDone := f.bodyReader(ctx, resp, nil)
	sp, err := f.spool(ctx, &limitReader{r: appendTo(stored, size, tail), max: f.limit()}, whole.ContentLength)
	tailDone()
	var sre *storedReadError
	switch {
	case errors.Is(err, errOverlap), errors.As(err, &sre):
		return flightResult{}, false
	case err != nil:
		return f.bodyFailure(ctx, err, idle), true
	}
	defer func() { _ = sp.Close() }()
	if !bytes.Equal(sp.SHA256[:], want) {
		return flightResult{}, false
	}
	f.exchanged() // the tail is read: the upstream's share ends (Q-REPO-235)
	f.success(ctx)
	return f.fillDocument(ctx, resp, sp, fetchedUs), true
}

// appendTo reads the stored document of size bytes and then the tail of the upstream's, which begins with the stored last byte: the
// stored bytes but the last, the overlapping byte once both agree, the rest of the tail. A tail that begins with another byte, or none,
// ends the read with errOverlap; a failure of the stored read is a *storedReadError.
func appendTo(stored io.Reader, size int64, tail io.Reader) io.Reader {
	return &appendReader{stored: stored, left: size - 1, tail: tail}
}

type appendReader struct {
	stored io.Reader
	left   int64 // the stored bytes still to pass before the last one
	tail   io.Reader
	joined bool
}

func (a *appendReader) Read(p []byte) (int, error) {
	if a.left > 0 {
		if int64(len(p)) > a.left {
			p = p[:a.left]
		}
		n, err := a.stored.Read(p)
		a.left -= int64(n)
		switch {
		case errors.Is(err, io.EOF) && a.left > 0:
			return n, &storedReadError{io.ErrUnexpectedEOF}
		case err != nil && !errors.Is(err, io.EOF):
			return n, &storedReadError{err}
		}
		return n, nil
	}
	if !a.joined {
		var last, first [1]byte
		if _, err := io.ReadFull(a.stored, last[:]); err != nil {
			return 0, &storedReadError{err}
		}
		if _, err := io.ReadFull(a.tail, first[:]); err != nil {
			if errors.Is(err, io.EOF) {
				return 0, errOverlap // a tail without the overlapping byte
			}
			return 0, err
		}
		if last != first {
			return 0, errOverlap
		}
		a.joined = true
		if len(p) == 0 {
			return 0, nil
		}
		p[0] = last[0] // the overlapping byte, once
		return 1, nil
	}
	return a.tail.Read(p)
}

// contentRange reads a Content-Range of one byte range, `bytes <first>-<last>/<complete>`; complete is -1 for `*`.
func contentRange(v string) (first, last, complete int64, ok bool) {
	rest, found := strings.CutPrefix(strings.TrimSpace(v), "bytes ")
	if !found {
		return 0, 0, 0, false
	}
	span, total, found := strings.Cut(rest, "/")
	if !found {
		return 0, 0, 0, false
	}
	a, b, found := strings.Cut(span, "-")
	if !found {
		return 0, 0, 0, false
	}
	first, err1 := strconv.ParseInt(a, 10, 64)
	last, err2 := strconv.ParseInt(b, 10, 64)
	if err1 != nil || err2 != nil || first < 0 || last < first {
		return 0, 0, 0, false
	}
	if total == "*" {
		return first, last, -1, true
	}
	complete, err := strconv.ParseInt(total, 10, 64)
	if err != nil || complete <= last {
		return 0, 0, 0, false
	}
	return first, last, complete, true
}

// announcedSHA256 is the SHA-256 of the whole representation an answer announces, as a RubyGems client reads it: the member sha-256 of
// Repr-Digest (RFC 9530, a byte sequence `:<base64>:`, or `"<base64>"`), else of Digest (RFC 3230, `sha-256=<base64>`). A 206's
// Repr-Digest and Digest are the whole document's, not the range's. ok is false when neither names 32 bytes.
func announcedSHA256(h http.Header) (sum []byte, ok bool) {
	for _, field := range []string{"Repr-Digest", "Digest"} {
		for _, line := range h.Values(field) {
			for _, member := range strings.Split(line, ",") {
				name, val, found := strings.Cut(strings.TrimSpace(member), "=")
				if !found || !strings.EqualFold(strings.TrimSpace(name), "sha-256") {
					continue
				}
				if i := strings.IndexByte(val, ';'); i >= 0 { // parameters are ignored
					val = val[:i]
				}
				if b, ok := sha256Value(strings.TrimSpace(val)); ok {
					return b, true
				}
			}
		}
	}
	return nil, false
}

// sha256Value decodes a digest's value: base64 with or without padding, bare or as a byte sequence (`:…:`) or a string (`"…"`).
func sha256Value(v string) ([]byte, bool) {
	for _, q := range []string{":", `"`} {
		if strings.HasPrefix(v, q) {
			inner, ok := strings.CutSuffix(v[1:], q)
			if !ok {
				return nil, false
			}
			v = inner
			break
		}
	}
	b, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		b, err = base64.RawStdEncoding.DecodeString(v)
	}
	if err != nil || len(b) != 32 {
		return nil, false
	}
	return b, true
}
