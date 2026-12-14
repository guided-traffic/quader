package huggingface

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface/xet"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The CAS write routes of a Xet upload (R-HF-030, R-HF-031), below <repo URL>/api/xet/write/{org}/{name}/{session}, taken by the Xet
// token of push on the model alone (Route.XetToken). Each xorb is an upload session of its own, held under the grouped binding of the
// model, the session and the xorb's hash (ADR-541, Q-HF-108): the sessions of one upload count once toward max_open_sessions, a
// principal finds only its own, and the xorb's bytes are checked by the xorb reader before they are kept. A shard's files are read back
// from those xorbs into the held session of each file's SHA-256, which the commit's lfsFile line takes as an LFS upload's (R-HF-028).

// The bounds of a CAS write's body (R-HF-030): a xorb is at most 64 MiB of chunks plus their headers, a shard about 64 MiB.
const (
	maxXorbBody  = 65 << 20
	maxShardBody = 128 << 20
)

// The paths below a Xet upload's session.
const (
	xetChunkPath     = "v1/chunks/default/"
	xetGrantPath     = "v1/xorb-grants/default/"
	xetXorbPath      = "v1/xorbs/default/"
	xetShardPath     = "v1/shards"
	xetShardPathNext = "v2/shards"
)

// xorbCacheSize is how many xorbs a shard's reassembly keeps spooled at once: a file's segments run through its xorbs in order, so
// one xorb is read once per file in the common case, and a few cover a segment that returns to the xorb before (a repeated block).
const xorbCacheSize = 4

// xorbReloads bounds how often a shard's reassembly reads its xorbs from their sessions, beyond once each: twice each and a few more.
// A shard whose segments return to more xorbs in turn than the cache holds would read up to 65 MiB again for each segment of a few bytes
// (H-3637); it is refused instead.
func xorbReloads(distinct int) int { return 2*distinct + 2*xorbCacheSize }

// xetWriteGet is GET below a Xet upload: the chunk lookup answers 404 always (Q-HF-65), so the client uploads its xorbs; any other path
// is 404 as well.
func (f Format) xetWriteGet(ctx context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	if _, err := xetWriteAccess(ctx, rq); err != nil {
		return err
	}
	return errs.NotFoundBecause("a Xet upload looks up no chunk (Q-HF-65)")
}

// xetWritePost is POST below a Xet upload: a xorb, a shard, and the answers that make the client post the xorb itself (xorb grants,
// 404) and send the shard by v1 (v2, 501).
func (f Format) xetWritePost(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	u, err := xetWriteAccess(ctx, rq)
	if err != nil {
		return err
	}
	rest := rq.Params.Get(paramXetRest)
	switch {
	case strings.HasPrefix(rest, xetXorbPath):
		return u.xorb(ctx, w, strings.TrimPrefix(rest, xetXorbPath))
	case rest == xetShardPath:
		return u.shard(ctx, w)
	case rest == xetShardPathNext:
		return errs.E(errs.NotImplemented, errs.CodeNotImplemented, "Quader takes shards by v1.")
	case strings.HasPrefix(rest, xetGrantPath):
		return errs.NotFoundBecause("a Xet upload grants no xorb: the client posts it")
	}
	return errs.NotFoundBecause("no route below a Xet upload's session")
}

// xetUpload is a request into one Xet upload: the model and the session its casUrl names.
type xetUpload struct {
	rq          *formats.Request
	id, session string
}

// xetWriteAccess admits a request into a Xet upload, which the dispatcher admitted with the Xet token of push on the model alone
// (xetCeiling): a session ID drawn for the caller and the model (anything else is 404, as an unknown session) and `deploy` on the model;
// create_pr is refused first, as on every write (R-HF-021).
func xetWriteAccess(ctx context.Context, rq *formats.Request) (xetUpload, error) {
	if err := refusePullRequest(rq); err != nil {
		return xetUpload{}, err
	}
	u := xetUpload{rq: rq, id: rq.Params.Get(paramModel), session: rq.Params.Get(paramSession)}
	if !xetSessionOwned(rq, u.id, u.session) {
		return xetUpload{}, errs.NotFoundBecause("the Xet upload's session was drawn for another caller or model")
	}
	if err := authorizeModel(ctx, rq, u.id, rq.Route.Action); err != nil {
		return xetUpload{}, err
	}
	return u, nil
}

// binding is the grouped binding of a xorb of the upload (ADR-541).
func (u xetUpload) binding(h xet.Hash) string {
	return formats.GroupedBinding(u.id, u.session, h.String())
}

// xorb is POST v1/xorbs/default/{hash}: the body spooled, read by the xorb reader, and assembled into the xorb's held session.
func (u xetUpload) xorb(ctx context.Context, w http.ResponseWriter, hashText string) error {
	hash, err := xet.ParseHash(hashText)
	if err != nil {
		return errs.NotFoundBecause("a xorb is named by its hash")
	}
	up, binding := u.rq.Host.Uploads(), u.binding(hash)
	if s, found, err := up.FindBound(ctx, u.rq, binding); err != nil || (found && s.Assembled) {
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, map[string]bool{"was_inserted": false})
	}
	if u.rq.ContentLength > maxXorbBody {
		return errs.E(errs.TooLarge, errs.CodeTooLarge, fmt.Sprintf("A xorb has at most %d bytes.", maxXorbBody))
	}
	sp, err := u.rq.Host.Ingest().Spool(ctx, u.rq, bodyOf(u.rq), formats.IngestOptions{MaxSize: maxXorbBody, Length: u.rq.ContentLength})
	if err != nil {
		return err
	}
	defer u.rq.Host.Ingest().Close(sp)
	if _, err := readSpooledXorb(sp); err != nil {
		return err
	}
	inserted, err := u.hold(ctx, binding, sp)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]bool{"was_inserted": inserted})
}

// hold assembles the spooled xorb into its held session, continuing a session a cut request left; false when it was assembled already.
func (u xetUpload) hold(ctx context.Context, binding string, sp formats.Spooled) (bool, error) {
	up := u.rq.Host.Uploads()
	sum, ok := sha256Of(sp.Digests().SHA256)
	if !ok {
		return false, errs.E(errs.Internal, errs.CodeInternal, "huggingface: a spooled xorb has no SHA-256")
	}
	s, err := up.Hold(ctx, u.rq, u.rq.RepoRef(), binding, sum, sp.Size())
	if err != nil || s.Assembled {
		return false, err
	}
	rc, err := sp.Open()
	if err != nil {
		return false, err
	}
	defer func() { _ = rc.Close() }()
	if _, err := io.CopyN(io.Discard, rc, s.Received); err != nil {
		return false, err
	}
	// the session admits the bytes it lacks, not the request's (R-STOR-117)
	u.rq.ContentLength = sp.Size() - s.Received
	if _, err := up.Assemble(ctx, u.rq, formats.SessionRef{ID: s.ID, Binding: binding}, s.Received, sum, rc); err != nil {
		return false, err
	}
	return true, nil
}

// sha256Of is a digest's 32 bytes.
func sha256Of(b []byte) ([32]byte, bool) {
	var d [32]byte
	if len(b) != len(d) {
		return d, false
	}
	copy(d[:], b)
	return d, true
}

// readSpooledXorb reads a spooled xorb's index; a body that is no xorb is a 400.
func readSpooledXorb(sp formats.Spooled) (*xet.Xorb, error) {
	rc, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	x, err := xet.ReadXorb(bufio.NewReader(rc))
	if errors.Is(err, xet.ErrMalformed) {
		return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The body is not a xorb: "+err.Error())
	}
	return x, err
}

// shard is POST v1/shards: the shard read within its bound, every xorb it names found in the upload, each file reassembled into the held
// session of its SHA-256, and then the upload's xorbs it read removed.
func (u xetUpload) shard(ctx context.Context, w http.ResponseWriter) error {
	sh, release, err := u.readShard(ctx)
	if err != nil {
		return err
	}
	defer release()
	xorbs, err := u.shardXorbs(ctx, sh)
	if err != nil {
		return err
	}
	cache := &xorbCache{u: u, refs: xorbs, loads: xorbReloads(len(xorbs))}
	defer cache.close()
	for i := range sh.Files {
		if err := u.reassemble(ctx, &sh.Files[i], cache); err != nil {
			return err
		}
	}
	// the files are held: the xorbs they came from are no longer needed (Q-HF-108)
	for _, ref := range xorbs {
		if err := u.rq.Host.Uploads().Abort(ctx, u.rq, ref); err != nil && errs.KindOf(err) != errs.NotFound {
			return err
		}
	}
	return writeJSON(w, http.StatusOK, map[string]int{"result": 1})
}

// readShard reads the request's shard, charged to the request's work memory by its length: the reader holds about its file section.
func (u xetUpload) readShard(ctx context.Context) (*xet.Shard, func(), error) {
	n := u.rq.ContentLength
	if n > maxShardBody {
		return nil, nil, errs.E(errs.TooLarge, errs.CodeTooLarge, fmt.Sprintf("A shard has at most %d bytes.", maxShardBody))
	}
	if n < 0 {
		n = maxShardBody
	}
	release, err := workmem.Charge(ctx, n)
	if err != nil {
		return nil, nil, err
	}
	sh, err := xet.ReadShard(bodyOf(u.rq), maxShardBody)
	if err != nil {
		release()
		if errors.Is(err, xet.ErrMalformed) {
			return nil, nil, errs.E(errs.Invalid, errs.CodeInvalid, "The body is not a shard: "+err.Error())
		}
		return nil, nil, err
	}
	for _, f := range sh.Files {
		if !f.HasSHA256 {
			release()
			return nil, nil, errs.E(errs.Invalid, errs.CodeInvalid, "Each file of a shard carries its SHA-256; file "+f.Hash.String()+" does not.")
		}
	}
	return sh, release, nil
}

// shardXorbs finds the held session of every xorb the shard's files name, in this upload: a xorb it lacks is a 400 naming it, and no
// xorb is looked for outside the upload (Q-HF-65).
func (u xetUpload) shardXorbs(ctx context.Context, sh *xet.Shard) (map[xet.Hash]formats.SessionRef, error) {
	refs := map[xet.Hash]formats.SessionRef{}
	for _, f := range sh.Files {
		for _, seg := range f.Segments {
			if _, ok := refs[seg.Xorb]; ok {
				continue
			}
			binding := u.binding(seg.Xorb)
			s, found, err := u.rq.Host.Uploads().FindBound(ctx, u.rq, binding)
			if err != nil {
				return nil, err
			}
			if !found || !s.Assembled {
				return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The shard names xorb "+seg.Xorb.String()+", which this upload does not hold.")
			}
			refs[seg.Xorb] = formats.SessionRef{ID: s.ID, Binding: binding}
		}
	}
	return refs, nil
}

// reassemble writes a file of the shard into the held session of its SHA-256 (R-HF-031), unless the model stores it or its session is
// assembled already: the session continues at the bytes it holds, so a shard cut by a drain continues when it is sent again. Bytes that
// are not the file's SHA-256, and a segment its xorb does not hold, end the file's session with a 400.
func (u xetUpload) reassemble(ctx context.Context, f *xet.File, cache *xorbCache) error {
	sum, size := f.SHA256.Digest(), f.Size()
	st, err := localStore(u.rq)
	if err != nil {
		return err
	}
	if _, _, stored, err := modelStores(ctx, u.rq, st, u.id, sum); err != nil || stored {
		return err
	}
	up := u.rq.Host.Uploads()
	s, err := up.Hold(ctx, u.rq, u.rq.RepoRef(), u.id, sum, size)
	if err != nil || s.Assembled {
		return err
	}
	ref := formats.SessionRef{ID: s.ID, Binding: u.id}
	pr, pw := io.Pipe()
	done := make(chan struct{})
	var werr error
	panics.Go(observability.LoggerFrom(ctx), "the reassembly of a Hugging Face file from its xorbs", func() {
		werr = cache.writeFile(ctx, &skipWriter{w: pw, skip: s.Received}, f)
	}, func(panicked error) {
		if panicked != nil {
			werr = panicked
		}
		_ = pw.CloseWithError(werr)
		close(done)
	})
	// the session admits the bytes it lacks, not the shard's (R-STOR-117)
	u.rq.ContentLength = size - s.Received
	_, err = up.Assemble(ctx, u.rq, ref, s.Received, sum, pr)
	_ = pr.CloseWithError(errReassemblyEnded)
	<-done
	return u.refuseFile(ctx, ref, f, werr, err)
}

// errReassemblyEnded ends the writer of a file whose session stopped reading.
var errReassemblyEnded = errors.New("huggingface: the file's session ended")

// refuseFile turns the outcome of a file's reassembly into the answer: a segment its xorb does not hold, or bytes that are not the file's
// SHA-256, end the file's session with a 400; any other error is returned as it is.
func (u xetUpload) refuseFile(ctx context.Context, ref formats.SessionRef, f *xet.File, werr, aerr error) error {
	var detail string
	switch e, _ := errs.As(aerr); {
	case errors.Is(werr, xet.ErrMalformed):
		detail = "File " + f.SHA256.String() + " of the shard does not read back from its xorbs: " + werr.Error()
	case e != nil && e.Code == errs.CodeUploadDigestInvalid:
		detail = "File " + f.SHA256.String() + " of the shard reads back to other bytes than its SHA-256."
	case aerr != nil:
		return aerr
	case werr != nil && !errors.Is(werr, errReassemblyEnded):
		return werr
	default:
		return nil
	}
	if err := u.rq.Host.Uploads().Abort(ctx, u.rq, ref); err != nil && errs.KindOf(err) != errs.NotFound {
		return err
	}
	return errs.E(errs.Invalid, errs.CodeInvalid, detail)
}

// skipWriter drops the first skip bytes written to it: those of a file its session holds already.
type skipWriter struct {
	w    io.Writer
	skip int64
}

func (s *skipWriter) Write(p []byte) (int, error) {
	n := len(p)
	if s.skip >= int64(n) {
		s.skip -= int64(n)
		return n, nil
	}
	p = p[s.skip:]
	s.skip = 0
	if _, err := s.w.Write(p); err != nil {
		return 0, err
	}
	return n, nil
}

// xorbCache holds the xorbs a shard's reassembly reads, spooled from their sessions with their index, the most recent first.
type xorbCache struct {
	u    xetUpload
	refs map[xet.Hash]formats.SessionRef
	held []*spooledXorb
	// loads is how many more xorbs the reassembly may read from their sessions (xorbReloads).
	loads int
}

// spooledXorb is a xorb read from its session into the spool.
type spooledXorb struct {
	hash xet.Hash
	sp   formats.Spooled
	ra   io.ReaderAt
	x    *xet.Xorb
}

// writeFile writes the bytes of f's segments, in order, to w.
func (c *xorbCache) writeFile(ctx context.Context, w io.Writer, f *xet.File) error {
	for _, seg := range f.Segments {
		x, err := c.get(ctx, seg.Xorb)
		if err != nil {
			return err
		}
		if err := x.x.WriteSegment(w, x.ra, seg.Xorb, seg); err != nil {
			return err
		}
	}
	return nil
}

// get is the xorb of hash, read from its session once while it stays among the most recent.
func (c *xorbCache) get(ctx context.Context, hash xet.Hash) (*spooledXorb, error) {
	for i, x := range c.held {
		if x.hash == hash {
			copy(c.held[1:i+1], c.held[:i])
			c.held[0] = x
			return x, nil
		}
	}
	x, err := c.load(ctx, hash)
	if err != nil {
		return nil, err
	}
	if len(c.held) == xorbCacheSize {
		c.u.rq.Host.Ingest().Close(c.held[len(c.held)-1].sp)
		c.held = c.held[:len(c.held)-1]
	}
	c.held = append([]*spooledXorb{x}, c.held...)
	return x, nil
}

// load spools the xorb of hash from its session and reads its index.
func (c *xorbCache) load(ctx context.Context, hash xet.Hash) (*spooledXorb, error) {
	ref, ok := c.refs[hash]
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "huggingface: a segment names a xorb the shard's check did not find")
	}
	if c.loads == 0 {
		return nil, fmt.Errorf("%w: its segments return to more xorbs in turn than Quader reads again; upload it with HF_HUB_DISABLE_XET=1", xet.ErrMalformed)
	}
	c.loads--
	rc, err := c.u.rq.Host.Uploads().Read(ctx, c.u.rq, ref)
	if err != nil {
		return nil, err
	}
	sp, err := c.u.rq.Host.Ingest().Spool(ctx, c.u.rq, rc, formats.IngestOptions{MaxSize: maxXorbBody})
	_ = rc.Close()
	if err != nil {
		return nil, err
	}
	x := &spooledXorb{hash: hash, sp: sp}
	if x.x, err = readSpooledXorb(sp); err == nil {
		x.ra, err = sp.ReaderAt()
	}
	if err != nil {
		c.u.rq.Host.Ingest().Close(sp)
		return nil, err
	}
	return x, nil
}

// close removes the spooled xorbs.
func (c *xorbCache) close() {
	for _, x := range c.held {
		c.u.rq.Host.Ingest().Close(x.sp)
	}
	c.held = nil
}
