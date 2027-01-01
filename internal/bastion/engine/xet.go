package engine

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/huggingface/xet"
)

// Xet reads at a Bastion (R-BAS-019, R-BAS-021, Q-BAS-570, formats/huggingface.md R-HF-034). The token route and both
// reconstructions are forwarded as every volatile read is: the main installation verifies the Xet token, counts the download and
// renders each xorb's link on the Bastion's host with a download grant of its own. A xorb's link carries that grant alone; the
// Bastion forwards it with the ask for the source (iface.HeaderSource), keeps the stored file the main installation answers with
// under the file's SHA-256, and synthesizes the xorb from it as the main installation does (xet.WriteSynthXorb). Every further xorb
// of the file costs the main installation one conditional request, in which it verifies that xorb's grant and answers 304. The
// Bastion mints no token and no grant.
//
// The paths are the Hugging Face format's (routes_l3.go): the Bastion links no format code (R-BAS-001), so they are named here
// and held equal to the routes' templates by TestR_HF_034_TheXetReadPathsAreTheFormatsRoutes. The synthesis is the format's own
// leaf package, which holds no state and imports the standard library and lz4 only.
const (
	// xetFormat is the format whose Xet reads a Bastion serves.
	xetFormat = "huggingface"
	// xetReadPrefix starts every Xet read below a repository's address: api/xet/read/{model}/{commit}/…
	xetReadPrefix = "api/xet/read/"
	// xorbSegment names a xorb's link: …/{commit}/xorbs/{sha256}/{n}.
	xorbSegment = "xorbs"
	// xetSourceMark begins the cache target of a file a Bastion keeps as the source of its xorbs (xorbTarget): no path holds a NUL
	// byte, so no request's own target is ever the same.
	xetSourceMark = "\x00xet/"
)

// xorbView is a xorb request the Bastion answers from the file it keeps (Q-BAS-570): n is the number of the xorb in the file.
type xorbView struct {
	n int64
	// alone is set when the forward asked for the xorb and not for its file, for which the spool had no room (sourceAsk).
	alone bool
}

// xetRest is the part of a request's path below its repository's address when it is a Xet read of a Hugging Face repository,
// "api/xet/read/…"; ok is false for every other path.
func xetRest(q *rq) (rest string, ok bool) {
	if q.fam != forwardable.FamilyAPI || q.format != xetFormat || q.repo == "" {
		return "", false
	}
	rest, ok = strings.CutPrefix(q.r.URL.EscapedPath(), "/api/"+xetFormat+"/"+q.repo+"/")
	return rest, ok && strings.HasPrefix(rest, xetReadPrefix)
}

// xetToken reads the Xet token of a reconstruction (R-BAS-019, R-BAS-052, Q-BAS-570): on a Xet read of a Hugging Face repository,
// a Bearer value of the form of a registry token whose unverified claims mark a Xet token (iface.RegistryTokenXet). It is checked by
// its form and its expiry only (stepCredentials), forwarded unchanged and verified by the main installation on every use, and none of
// its answers is kept: a Xet token is one caller's for 900 s. ok is false on every other path and for every other value, which
// parseCredential has read: a registry token that is no Xet token stays a token of unknown prefix there, as the main installation
// accepts no other registry token on a Xet route.
func xetToken(h http.Header, xetPath bool) (credential, bool) {
	if !xetPath {
		return credential{}, false
	}
	token, method, _ := authorization(h)
	if method != "bearer" || !strings.HasPrefix(token, iface.RegistryTokenPrefix) || !iface.RegistryTokenWellFormed(token) ||
		!iface.RegistryTokenXet(token) {
		return credential{}, false
	}
	return credential{token: token, key: credentialKey(token), hint: token[:hintLength], method: method, registry: true, xet: true}, true
}

// xorbOf reads the xorb of a Xet read's rest: …/xorbs/{sha256}/{n} with a lower-case SHA-256 and a decimal n of the digits 0 to 9
// alone, the rule of the main installation's route. ok is false for every other rest.
func xorbOf(rest string) (sha string, n int64, ok bool) {
	seg := strings.Split(rest, "/")
	if len(seg) < 4 || seg[len(seg)-3] != xorbSegment {
		return "", 0, false
	}
	sha, num := seg[len(seg)-2], seg[len(seg)-1]
	if contentAddress(`"`+sha+`"`) != sha || num == "" || len(num) > 18 || (len(num) > 1 && num[0] == '0') {
		return "", 0, false
	}
	for i := range len(num) {
		if num[i] < '0' || num[i] > '9' {
			return "", 0, false
		}
	}
	n, err := strconv.ParseInt(num, 10, 64)
	return sha, n, err == nil
}

// readXet reads what a Xet read of a Hugging Face repository makes of the request once its credential is read (readPath): the
// Xet token of a reconstruction, and for a GET of a xorb's link with its grant the view the Bastion answers it by, kept under the
// file's SHA-256 (xorbTarget).
func readXet(q *rq) {
	rest, ok := xetRest(q)
	if !ok {
		return
	}
	if !q.credOK {
		if c, ok := xetToken(q.r.Header, true); ok {
			q.cred, q.credOK = c, true
		}
	}
	if !q.cred.grant || q.r.Method != http.MethodGet {
		return
	}
	if sha, n, ok := xorbOf(rest); ok {
		q.xorb = &xorbView{n: n}
		q.target = xorbTarget(q.repo, sha)
	}
}

// xorbTarget is the cache target of the file whose SHA-256 is sha in the repository repo (Q-BAS-570): one per file and repository,
// whatever model, commit, xorb or grant names it, so every xorb of the file and every reader of it share the one copy, each after the
// conditional request in which the main installation verifies its own grant.
func xorbTarget(repo, sha string) string {
	return "/api/" + xetFormat + "/" + repo + "/" + xetSourceMark + sha
}

// sourceAsk is the ask for the source a xorb's forward carries (Q-BAS-570): the largest file the cache keeps, none for every other
// request. A file above it is answered with the xorb, which is passed through. While the spool has no room for the file and nothing
// of it is kept or on its way, the ask is one byte, so that a xorb is not read from the start of a file nobody keeps.
func (e *engine) sourceAsk(q *rq, bl *baseline) (iface.SourceAsk, string) {
	if q.xorb == nil {
		return iface.SourceAsk{}, ""
	}
	size := int64(e.cfg.Cache.MaxObjectBytes)
	q.xorb.alone = e.foundNoRoom(q.cacheKey) && (bl == nil || bl.ent == nil && bl.run == nil)
	if q.xorb.alone {
		size = 1
	}
	return iface.SourceAsk{MaxSize: size}, q.r.Header.Get("Range")
}

// serveXorb answers a xorb request from the file of size bytes the Bastion keeps (Q-BAS-570), as the main installation answers it
// (formats/huggingface.md R-HF-034): the one range of the caller's Range with 206, or the whole xorb with 200, the headers between
// its chunks written here and the chunks' bytes read by one range of the file through open. No tail is
// withheld, as for the main installation's own xorb: what open yields leaves at once, unverified from a running fill, segment by
// segment verified from a kept file (Q-BAS-572, Q-BAS-60700). It returns false, with nothing written, when the bytes cannot be opened,
// so the caller treats the copy as gone.
func (e *engine) serveXorb(q *rq, size int64, open func(ctx context.Context, off, length int64) (io.ReadCloser, error), label string, cached bool) bool {
	n := q.xorb.n
	if n >= xet.SynthXorbCount(size) {
		// The main installation verified the xorb's number against the file's listing; a copy of another length is not its file.
		e.problem(q, errs.E(errs.NotFound, errs.CodeNotFound, "The xorb does not exist."))
		return true
	}
	_, _, xorbBytes := xet.SynthXorbSpan(size, n)
	first, last, partial := int64(0), xorbBytes-1, false
	if h := q.r.Header.Get("Range"); h != "" {
		var ok bool
		if first, last, ok = xet.OneRange(h, xorbBytes); !ok {
			q.w.Header().Set("Content-Range", "bytes */"+strconv.FormatInt(xorbBytes, 10))
			q.w.Header().Set("Cache-Control", "no-store")
			e.problem(q, errs.E(errs.RangeNotSatisfiable, errs.CodeRangeNotSatisfiable, "The range is not one range within the xorb."))
			return true
		}
		partial = true
	}
	if !e.admitTransfer(q, cached) {
		return true
	}
	off, length := xet.SynthFileRange(size, n, first, last)
	body := io.NopCloser(strings.NewReader(""))
	if length > 0 {
		rc, err := open(q.ctx(), off, length)
		if err != nil {
			return false
		}
		body = rc
	}
	defer body.Close()
	h := q.w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Accept-Ranges", "bytes")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.FormatInt(last-first+1, 10))
	status := http.StatusOK
	if partial {
		status = http.StatusPartialContent
		h.Set("Content-Range", "bytes "+strconv.FormatInt(first, 10)+"-"+strconv.FormatInt(last, 10)+"/"+strconv.FormatInt(xorbBytes, 10))
	}
	q.w.WriteHeader(status)
	q.out.source = label
	if err := xet.WriteSynthXorb(q.out, body, size, n, first, last); err != nil {
		// The status line is out: the transfer is cut, never a short body taken for a whole one.
		panic(http.ErrAbortHandler)
	}
	return true
}

// serveXorbEntry answers a xorb request from the kept file (a hit, or after the main installation's 304) by a verified ranged read
// (R-BAS-032). A file found to be replaced before the first byte is false, as one whose bytes are gone: the caller fetches it again.
func (e *engine) serveXorbEntry(q *rq, ent cache.Entry, result string) bool {
	open := func(ctx context.Context, off, length int64) (io.ReadCloser, error) {
		rc, err := e.d.Cache.OpenRange(ctx, q.cacheKey, ent, off, length)
		if err != nil {
			return nil, err
		}
		e.d.Cache.Touch(ctx, ent)
		return rc, nil
	}
	if !e.serveXorb(q, ent.Size, open, metrics.SourceCache, true) {
		return false
	}
	q.finish(metrics.ClassArtifact, result)
	return true
}

// serveXorbFill answers a xorb request from a fill of the file that runs on this replica (R-BAS-054): the range of the file as it
// is written, without waiting for the fill's end.
func (e *engine) serveXorbFill(q *rq, r *fillRun, label string, cached bool) {
	open := func(ctx context.Context, off, length int64) (io.ReadCloser, error) {
		return io.NopCloser(&spoolRange{ctx: ctx, r: r, off: off, end: off + length}), nil
	}
	if !e.serveXorb(q, r.size, open, label, cached) {
		panic(http.ErrAbortHandler)
	}
}

// passXorb answers a xorb request from the main installation's answer of the source when the cache took no fill of it: the range
// of the file read from the body as it arrives, at the pace of every pass-through (R-BAS-025).
func (e *engine) passXorb(q *rq, resp *mainclient.Response, pre []byte) {
	size := contentLength(resp.Header)
	if size < 0 {
		e.fail(q, mainclient.ErrBadAnswer)
		return
	}
	q.finish(metrics.ClassArtifact, metrics.ResultMiss)
	body := io.MultiReader(bytes.NewReader(pre), resp.Body)
	open := func(_ context.Context, off, length int64) (io.ReadCloser, error) {
		n, err := io.CopyN(io.Discard, body, off)
		if q.charge != nil {
			q.charge.Served(q.ctx(), false, n) // read for the caller, who receives none of it (R-BAS-096)
		}
		if err != nil {
			return nil, err
		}
		q.out.floor = e.newFloor(q.out, resp, 0) // from here on the client's pace decides how long the budget slot is held
		return io.NopCloser(io.LimitReader(body, length)), nil
	}
	if !e.serveXorb(q, size, open, metrics.SourceMain, false) {
		e.fail(q, mainclient.ErrBadAnswer)
	}
}

// spoolRange reads the bytes [off, end) of a fill's spool as they are written: it waits for bytes the fill has not written yet,
// and fails when the fill failed or the caller went away.
type spoolRange struct {
	ctx      context.Context
	r        *fillRun
	off, end int64
}

func (s *spoolRange) Read(p []byte) (int, error) {
	for {
		if s.off >= s.end {
			return 0, io.EOF
		}
		written, st, ch := s.r.snapshot()
		if st == fillFailed {
			return 0, errFillFailed
		}
		if avail := min(written, s.end); s.off < avail {
			n, err := s.r.fill.Reader().ReadAt(p[:min(int64(len(p)), avail-s.off)], s.off)
			s.off += int64(n)
			if n > 0 {
				return n, nil
			}
			if err != nil && !errors.Is(err, io.EOF) {
				return 0, err
			}
		}
		if st == fillOK {
			return 0, errFillFailed // the spool holds fewer bytes than the committed fill
		}
		select {
		case <-ch:
		case <-s.ctx.Done():
			return 0, s.ctx.Err()
		}
	}
}

// errFillFailed ends a read of a fill that failed.
var errFillFailed = errors.New("engine: the fill failed")
