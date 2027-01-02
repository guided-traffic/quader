package blob

import (
	"context"
	"crypto/md5" //nolint:gosec // Content-MD5 payload checksum for stores without additional checksums (R-STOR-006)
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/blob/blobcrypt"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/panics"
)

const (
	maxParts = 10000
	mib      = 1 << 20
)

// writeObjects writes the content of sp to the first storage.replication.min_copies writable connections in parallel
// (R-STOR-053, R-STOR-006): one request up to storage.object_store.multipart.threshold, a multipart upload from the spool
// file above it, each with its connection's payload checksum. A write that fails with a transient error or meets an open
// circuit is repeated on the next writable connection within the same request, while the spool still holds the bytes
// (Q-STOR-229). Fewer than min_copies successful writes are an error with the 503 of R-STOR-036; the objects that were
// written are returned with it, for the caller to leave to the orphan sweep.
func (s *Store) writeObjects(ctx context.Context, sp *Spooled) ([]copyWrite, error) {
	if sp.staged != "" {
		return s.putStaged(ctx, sp)
	}
	return s.writeTo(ctx, sp, s.conns.Writable(), s.minCopies())
}

// writeTo writes sp to need of the candidates, in their order, falling over to the next on a transient failure. A write that panicked fails
// the request with the internal error, and no other connection is tried for it (R-ARCH-028).
func (s *Store) writeTo(ctx context.Context, sp *Spooled, cands []*Connection, need int) ([]copyWrite, error) {
	if len(cands) < need {
		s.metrics.uploadUnavailable(s.firstRejecting(), CodeCircuitOpen, sp.Size)
		return nil, s.notEnoughConnections(nil)
	}
	wctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type result struct {
		w   copyWrite
		err error
	}
	results := make(chan result, len(cands))
	next, inflight := 0, 0
	start := func() {
		c := cands[next]
		next++
		inflight++
		var r result
		panics.Go(s.log, "the write of an upload to a connection", func() { r.w, r.err = s.putOn(wctx, c, sp) }, func(p error) {
			if p != nil {
				r = result{w: copyWrite{conn: c}, err: errs.Wrap(p, "blob.write")}
			}
			results <- r
		})
	}
	for inflight < need && next < len(cands) {
		start()
	}
	var (
		writes   []copyWrite
		lastErr  error
		lastConn string // the connection of the last write that fell over
		fatal    error
	)
	for inflight > 0 {
		r := <-results
		inflight--
		switch {
		case r.err == nil:
			writes = append(writes, r.w)
		case fallsOver(r.err):
			lastErr, lastConn = r.err, r.w.conn.ID()
			s.metrics.writeFellOver(lastConn, FailureCode(r.err))
			s.log.Warn("a write to a connection failed; the next writable connection takes it", "connection", r.w.conn.ID(), "sha256", sp.SHA256.Hex(), "error", r.err)
			if fatal == nil && next < len(cands) && len(writes)+inflight < need {
				start()
			}
		default:
			if fatal == nil {
				fatal = r.err
				cancel()
				s.metrics.UploadRefused(r.w.conn.ID(), fatal, sp.Size)
				if errors.Is(r.err, ErrSpoolChanged) {
					s.log.Error("the spool no longer holds the bytes that were uploaded, so nothing is stored; check the volume of the spool",
						"connection", r.w.conn.ID(), "sha256", sp.SHA256.Hex(), "error", r.err)
				}
			}
		}
	}
	slices.SortFunc(writes, func(a, b copyWrite) int { return a.conn.Position() - b.conn.Position() })
	switch {
	case fatal != nil:
		return writes, mapStoreErr(fatal)
	case len(writes) < need:
		s.metrics.uploadUnavailable(lastConn, FailureCode(lastErr), sp.Size)
		return writes, s.notEnoughConnections(lastErr)
	}
	return writes, nil
}

// firstRejecting is the first connection without drain whose circuit is open on this replica: the one an upload that found too few
// writable connections is counted on (R-STOR-110); empty when there is none.
func (s *Store) firstRejecting() string {
	for _, c := range s.conns.Targets() {
		if _, rejecting := c.Rejecting(); rejecting {
			return c.ID()
		}
	}
	return ""
}

// fallsOver reports a write failure that the next writable connection takes over (Q-STOR-229): a transient error or an open
// circuit. Any other failure fails the request.
func fallsOver(err error) bool {
	return object.IsTransient(err) || errors.Is(err, object.ErrCircuitOpen)
}

// notEnoughConnections is the 503 of a commit that reached fewer than min_copies connections (R-STOR-053), with the
// Retry-After of the circuit that will probe first.
func (s *Store) notEnoughConnections(cause error) error {
	if cause != nil {
		return storeUnavailable(cause)
	}
	if err := s.RejectUpload(); err != nil {
		return err
	}
	return storeUnavailable(&circuitOpenError{retry: retryAfter})
}

// putOn writes the content of sp to its key on one connection (R-STOR-006) and returns the copy row the write makes; an encrypted
// connection gets the stored format with its record (R-STOR-080, putSealed).
func (s *Store) putOn(ctx context.Context, c *Connection, sp *Spooled) (copyWrite, error) {
	if c.Encrypted() {
		return s.putSealed(ctx, c, sp)
	}
	w := copyWrite{conn: c, key: c.ObjectKey(sp.SHA256), storedSize: sp.Size, verified: c.Verifies()}
	var err error
	if sp.Size <= int64(s.cfg.ObjectStore.Multipart.Threshold) {
		err = c.Objects().Put(ctx, w.key, sp.Reader(), sp.Size, wholeChecksum(c, sp), nil)
	} else {
		err = s.putMultipart(ctx, c, w.key, sp, nil)
	}
	w.at = s.now()
	return w, err
}

// mapStoreErr turns a store failure into the error a request answers with. The
// original error stays the cause.
func mapStoreErr(err error) error {
	switch {
	case err == nil:
		return nil
	case object.IsFull(err):
		return storeFull(err)
	case errors.Is(err, object.ErrCircuitOpen), object.IsTransient(err), object.IsConfig(err):
		// before the context cases: a deadline that ended a call inside the transport (a dial that timed out) arrives as a
		// transient StoreError wrapping context.DeadlineExceeded, and the client is owed the 503 of R-STOR-036
		return storeUnavailable(err)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	}
	return err
}

// wholeChecksum is the payload checksum of a single request on a connection. SHA-256 and MD5 of the whole content are known
// from the hashing pass.
func wholeChecksum(c *Connection, sp *Spooled) object.Checksum {
	switch c.PayloadChecksum() {
	case "sha256":
		return object.Checksum{Algorithm: "sha256", Value: sp.SHA256[:]}
	case "md5":
		return object.Checksum{Algorithm: "md5", Value: sp.MD5[:]}
	}
	return object.Checksum{}
}

// PartSize is the part size of a multipart upload of size bytes: the configured
// size, raised so that the content fits into 10,000 parts, rounded up to whole
// MiB (R-STOR-006).
func PartSize(size, configured int64) int64 {
	ps := configured
	if need := (size + maxParts - 1) / maxParts; need > ps {
		ps = (need + mib - 1) / mib * mib
	}
	return ps
}

// putMultipart writes sp as a multipart upload from the spool file: in parts of the plaintext, each stored as it is (sl nil) or as its
// segments under the write's data key, the last part with the final segment, and the record on the upload (R-STOR-080). The parts'
// checksums are taken here, one after the other in their order, since one SHA-256 over the whole plaintext runs with them; it is compared
// with the upload's before the last part goes out (Q-STOR-1380). The requests run in parallel. The completed object is confirmed with
// HeadObject: its size, and on an encrypted connection the storage key its record names.
func (s *Store) putMultipart(ctx context.Context, c *Connection, key string, sp *Spooled, sl *sealing) error {
	objects := c.Objects()
	algorithm := c.PayloadChecksum()
	if algorithm == "none" {
		algorithm = ""
	}
	partSize := PartSize(sp.Size, int64(s.cfg.ObjectStore.Multipart.PartSize))
	n := int((sp.Size + partSize - 1) / partSize)
	var md object.Metadata
	want := sp.Size // stage 1 stores the blob's bytes, so the stored size is its size
	if sl != nil {
		if partSize%blobcrypt.SegmentSize != 0 {
			return fmt.Errorf("connection %s: a part of %d bytes holds no whole segments (R-STOR-075)", c.ID(), partSize)
		}
		md, want = sl.md, sl.stored
	}

	id, err := objects.CreateMultipart(ctx, key, algorithm, md)
	if err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			s.abortUpload(ctx, c, key, id)
		}
	}()

	parts := make([]object.Part, n)
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
	)
	read := newPlainSum()
	local := make(chan struct{}, max(1, s.cfg.ObjectStore.Multipart.Concurrency))
	fail := func(e error) {
		mu.Lock()
		if firstErr == nil {
			firstErr = e
			cancel()
		}
		mu.Unlock()
	}
launch:
	for i := 0; i < n; i++ {
		select {
		case local <- struct{}{}:
		case <-pctx.Done():
			break launch
		}
		select {
		case s.parts <- struct{}{}:
		case <-pctx.Done():
			<-local
			break launch
		}
		off := int64(i) * partSize
		var body partBody
		perr := panics.Try(s.log, "the preparation of a part", func() (err error) {
			body, err = preparePart(sp, off, min(partSize, sp.Size-off), algorithm, sl, i == n-1, read)
			return err
		})
		if perr != nil {
			if p := (*panics.Error)(nil); errors.As(perr, &p) {
				perr = errs.Wrap(perr, "blob.write")
			}
			fail(fmt.Errorf("connection %s: part %d: %w", c.ID(), i+1, perr))
			<-s.parts
			<-local
			break launch
		}
		wg.Add(1)
		panics.Go(s.log, "the upload of a part", func() {
			p, perr := objects.UploadPart(pctx, key, id, i+1, body.body, body.size, body.sum)
			if perr != nil {
				fail(perr)
				return
			}
			p.Number, p.Size, p.Checksum = i+1, body.size, body.sum
			parts[i] = p
		}, func(p error) {
			defer wg.Done()
			defer func() { <-s.parts; <-local }()
			if p != nil {
				fail(errs.Wrap(p, "blob.write"))
			}
		})
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := objects.CompleteMultipart(ctx, key, id, parts); err != nil {
		return err
	}
	info, err := objects.Head(ctx, key)
	if err != nil {
		return err
	}
	if info.Size >= 0 && info.Size != want { // -1: the store did not say
		// The completed object is not what was sent. It is not deleted here: a
		// concurrent uploader may have written the right bytes to the same key.
		return fmt.Errorf("object %s on connection %s has %d bytes after the multipart upload, expected %d", key, c.ID(), info.Size, want)
	}
	if sl != nil && info.Metadata[blobcrypt.MetaKey] != sl.keyID {
		// the record is not the one written (R-STOR-080): the commit falls over to the next connection, the object is the orphan sweep's
		return fmt.Errorf("object %s on connection %s carries the record of storage key %q after the multipart upload, %s was written",
			key, c.ID(), info.Metadata[blobcrypt.MetaKey], sl.keyID)
	}
	done = true
	return nil
}

// abortTimeout bounds the abort of a multipart upload that failed.
const abortTimeout = 30 * time.Second

// abortUpload aborts a multipart upload that did not come to its end, by an error or a panic. ctx may be what failed: the abort has a time
// of its own.
func (s *Store) abortUpload(ctx context.Context, c *Connection, key, id string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), abortTimeout)
	defer cancel()
	if err := c.Objects().AbortMultipart(ctx, key, id); err != nil {
		s.log.Warn("could not abort a multipart upload; the orphan sweep will", "connection", c.ID(), "key", key, "upload_id", id, "error", err)
	}
}

// partBody is a part, or the whole of a single request, ready to be sent: its bytes as stored, at their start, and their payload checksum.
type partBody struct {
	body io.ReadSeeker
	size int64
	sum  object.Checksum
}

// preparePart makes the body of the plain bytes [off, off+size) of the spool: as they are, or with sl their segments under the write's data
// key, encrypted as they are read (the final segment after the last part's). With an algorithm it takes the payload checksum of what will
// be sent in a first pass, and read hashes the plaintext of that same pass: what the store then accepts is what was compared. After the
// last part read must be the upload's content, else the error is [ErrSpoolChanged]. Without an algorithm there is no first pass, nothing
// is compared, and the copy is not verified (R-STOR-052).
func preparePart(sp *Spooled, off, size int64, algorithm string, sl *sealing, last bool, read *plainSum) (partBody, error) {
	b := partBody{body: sp.Section(off, size), size: size}
	var plain io.Writer = read
	if sl != nil {
		src := &passReader{src: readerAt(b.body), base: off, read: read}
		sec, err := sl.section(src, off, size, last)
		if err != nil {
			return b, fmt.Errorf("seal: %w", err)
		}
		defer func() { src.read = nil }() // the request reads the spool again
		b.body, b.size, plain = sec, sec.Size(), nil
	}
	if algorithm == "" {
		return b, nil
	}
	var err error
	if b.sum, err = sendChecksum(algorithm, b.body, plain); err != nil {
		return b, fmt.Errorf("hash: %w", err)
	}
	if read.n != off+size {
		return b, fmt.Errorf("the checksum pass read %d plain bytes, the content has %d so far", read.n, off+size)
	}
	if last && read.sum() != sp.SHA256 {
		return b, fmt.Errorf("sha256 %s: %w", sp.SHA256.Hex(), ErrSpoolChanged)
	}
	return b, nil
}

// plainSum is the SHA-256 of the plaintext the checksum passes of one write read, in the order of the content.
type plainSum struct {
	h hash.Hash
	n int64
}

func newPlainSum() *plainSum { return &plainSum{h: sha256.New()} }

func (s *plainSum) Write(p []byte) (int, error) {
	s.n += int64(len(p))
	return s.h.Write(p)
}

func (s *plainSum) sum() Digest { return Digest(s.h.Sum(nil)) }

// passReader is the spool's section [base, …) as a sealed part's checksum pass reads it: every range goes to read, and one that is not the
// next of the content fails, so that nothing is left out of the hash. With read nil it reads the section alone.
type passReader struct {
	src  io.ReaderAt
	base int64
	read *plainSum
}

func (r *passReader) ReadAt(p []byte, off int64) (int, error) {
	n, err := r.src.ReadAt(p, off)
	if r.read != nil {
		if r.base+off != r.read.n {
			return 0, fmt.Errorf("blob: the checksum pass read the plaintext at %d, %d is next", r.base+off, r.read.n)
		}
		_, _ = r.read.Write(p[:n]) // a hash never fails
	}
	return n, err
}

// sendChecksum is the payload checksum of the bytes body yields, in algorithm ("sha256", "md5" or none), taken in a first pass, which
// writes them to also as well when it is not nil; body is back at its start afterwards, for the request that sends it.
func sendChecksum(algorithm string, body io.ReadSeeker, also io.Writer) (object.Checksum, error) {
	var h hash.Hash
	switch algorithm {
	case "sha256":
		h = sha256.New()
	case "md5":
		h = md5.New() //nolint:gosec // see imports
	default:
		return object.Checksum{}, nil
	}
	var w io.Writer = h
	if also != nil {
		w = io.MultiWriter(h, also)
	}
	if _, err := io.Copy(w, body); err != nil {
		return object.Checksum{}, err
	}
	if _, err := body.Seek(0, io.SeekStart); err != nil {
		return object.Checksum{}, err
	}
	return object.Checksum{Algorithm: algorithm, Value: h.Sum(nil)}, nil
}
