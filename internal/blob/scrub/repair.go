package scrub

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // the payload checksum a connection with payload_checksum: md5 asks for, not a digest of trust
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
)

// errSource is a source copy that a read showed damaged, and why: the repair marks it and tries the next source.
type errSource struct{ status, reason string }

func (e *errSource) Error() string { return "the source copy is " + e.status }

// repair replaces a copy of d on target that this run marked missing or corrupt with the bytes of a present copy on another
// connection (R-STOR-027, Q-STOR-265): the sources in the order of a reconciliation's (verified before not verified, then by
// list order), each read to its end and checked against the digest while it is written; then the written object is read back
// whole, and only a match records the copy present and verified, and only while its row is still the one found damaged. A
// source found damaged on the way is marked and the next one tried. It returns the outcome ("" when nothing was to be done: the
// copy was repaired or claimed by someone else meanwhile) and the bytes it moved. No guarantee rests on a conditional write.
func (s *Scrubber) repair(ctx context.Context, target *blob.Connection, d blob.Digest, th *throttle) (string, int64) {
	copies, found, err := s.o.Ledger.Copies(ctx, d)
	if err != nil || !found {
		if err != nil {
			s.o.Log.Warn("the scrub could not read the copies of a damaged blob; the reconciliation repairs it", "sha256", d.Hex(), "error", err)
			return RepairFailed, 0
		}
		return "", 0
	}
	var tgt *CopyRow
	var sources []CopyRow
	for i := range copies {
		cp := copies[i]
		switch {
		case cp.Connection == target.ID():
			tgt = &copies[i]
		case cp.State == blob.CopyPresent && !cp.Retired:
			if c, ok := s.o.Connections.Get(cp.Connection); ok {
				if _, rejecting := c.Rejecting(); !rejecting {
					sources = append(sources, cp)
				}
			}
		}
	}
	if tgt == nil || (tgt.State != blob.CopyMissing && tgt.State != blob.CopyCorrupt) {
		return "", 0
	}
	if len(sources) == 0 {
		s.o.Log.Warn("a damaged copy has no whole copy on another connection to be replaced from", "connection", target.ID(), "sha256", d.Hex())
		return RepairNoSource, 0
	}
	slices.SortStableFunc(sources, func(a, b CopyRow) int {
		if av, bv := !a.VerifiedAt.IsZero(), !b.VerifiedAt.IsZero(); av != bv {
			if av {
				return -1
			}
			return 1
		}
		ca, _ := s.o.Connections.Get(a.Connection)
		cb, _ := s.o.Connections.Get(b.Connection)
		return ca.Position() - cb.Position()
	})
	var moved int64
	for _, src := range sources {
		from, _ := s.o.Connections.Get(src.Connection)
		w, err := s.write(ctx, from, src.Copy, target, tgt.ObjectKey, d, th)
		moved += w.moved
		var bad *errSource
		switch {
		case errors.As(err, &bad):
			s.o.Ledger.Damaged(ctx, d, src.Copy, bad.status, blob.Damage{Source: blob.DamageScrub, Reason: bad.reason})
			continue
		case err != nil:
			s.o.Log.Warn("the scrub could not replace a damaged copy; the reconciliation repairs it", "connection", target.ID(), "source", src.Connection,
				"sha256", d.Hex(), "error", err)
			return RepairFailed, moved
		}
		back := blob.Copy{Connection: target.ID(), ObjectKey: tgt.ObjectKey, StoredSize: w.stored}
		out, n2, rerr := readWhole(ctx, target, back, d, th)
		moved += n2
		if out != outcomeOK {
			// A store that applies an overwrite with a delay may still serve the damaged bytes: the copy stays marked and queued.
			s.o.Log.Warn("a replaced copy did not read back whole; it stays marked for the reconciliation", "connection", target.ID(), "sha256", d.Hex(), "error", rerr)
			return RepairFailed, moved
		}
		if _, err := s.o.Ledger.Whole(ctx, d, target.ID(), tgt.State, tgt.StateChangedUs, w.stored, w.keyID, true); err != nil {
			s.o.Log.Warn("a replaced copy could not be recorded; the reconciliation records it", "connection", target.ID(), "sha256", d.Hex(), "error", err)
			return RepairFailed, moved
		}
		s.o.Log.Info("a damaged copy was replaced from another connection", "connection", target.ID(), "source", src.Connection, "sha256", d.Hex())
		return RepairDone, moved
	}
	return RepairNoSource, moved
}

// written is what a repair's write did: the bytes it moved, and the copy row of the object it wrote, its stored size and, on an
// encrypted connection, the storage key of its new data key.
type written struct {
	moved  int64
	stored int64
	keyID  string
}

// write streams the blob's bytes from a source copy to key on target, checking the source against the digest on the way: on a plain
// target an object up to one part in one PutObject, a larger one as a multipart upload of parts read with ranged reads; on an
// encrypted target through the connection's writer with a new data key, under the same name, which depends on the digest and the
// name key only (R-STOR-087). It holds one part in memory. The source is read through its connection's reader, bound to the digest:
// on an encrypted source decrypted and authenticated. A source that is gone, has another length or digest, or whose record or
// segments a reason that marks refuses is an *errSource.
func (s *Scrubber) write(ctx context.Context, from *blob.Connection, src blob.Copy, target *blob.Connection, key string, d blob.Digest, th *throttle) (written, error) {
	size, err := plainSize(from, src)
	if err != nil {
		return written{}, &errSource{status: blob.CopyCorrupt, reason: blob.DamageReason(blob.CopyCorrupt, err, blob.ReasonSize)}
	}
	if target.Encrypted() {
		return s.writeSealed(ctx, from, src, target, key, d, size, th)
	}
	part := blob.PartSize(size, s.o.PartSize)
	if size <= part {
		data, err := readSource(ctx, from, src, d, size, nil, size, th)
		if err != nil {
			return written{moved: int64(len(data))}, err
		}
		if blob.Digest(sha256.Sum256(data)) != d {
			return written{moved: size}, &errSource{status: blob.CopyCorrupt, reason: blob.ReasonDigest}
		}
		return written{moved: size, stored: size}, target.Objects().Put(ctx, key, bytes.NewReader(data), size, payloadChecksum(target, data, d), nil)
	}
	moved, err := s.writeParts(ctx, from, src, target, key, d, size, part, th)
	return written{moved: moved, stored: size}, err
}

// writeSealed is write onto an encrypted target: the source read whole, throttled, into the target's writer, which hashes it, seals
// it under a new data key and completes nothing of a stream that is not the blob (Q-STOR-308, Q-STOR-440).
func (s *Scrubber) writeSealed(ctx context.Context, from *blob.Connection, src blob.Copy, target *blob.Connection, key string, d blob.Digest,
	size int64, th *throttle,
) (written, error) {
	body, _, err := from.ReadBlob(ctx, d, size, src, nil, true)
	if err != nil {
		return written{}, sourceErr(ctx, err)
	}
	defer func() { _ = body.Close() }()
	cr := &countingReader{r: &throttled{ctx: ctx, r: body, th: th}}
	cw, err := target.WriteSealedStream(ctx, d, size, cr, s.o.PartSize)
	var se *blob.StreamSourceError
	switch {
	case errors.As(err, &se) && errors.Is(se.Err, blob.ErrStreamNotBlob):
		return written{moved: cr.n}, &errSource{status: blob.CopyCorrupt, reason: blob.ReasonDigest}
	case errors.As(err, &se):
		return written{moved: cr.n}, sourceErr(ctx, se.Err)
	case err != nil:
		return written{moved: cr.n}, err
	case cw.Key != key:
		return written{moved: cr.n}, fmt.Errorf("connection %s names the blob %s, its copy row %s", target.ID(), cw.Key, key)
	}
	return written{moved: cr.n, stored: cw.StoredSize, keyID: cw.StorageKeyID}, nil
}

// sourceErr is a failure of reading a repair's source: evidence about the source copy (no such object, a reason of the stored format
// that marks) as an *errSource, anything else as it is.
func sourceErr(ctx context.Context, err error) error {
	switch judge(ctx, err) {
	case outcomeMissing:
		return &errSource{status: blob.CopyMissing, reason: blob.ReasonNotFound}
	case outcomeCorrupt:
		return &errSource{status: blob.CopyCorrupt, reason: blob.DamageReason(blob.CopyCorrupt, err, blob.ReasonDigest)}
	}
	return err
}

// countingReader counts the bytes read through it.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func (s *Scrubber) writeParts(ctx context.Context, from *blob.Connection, src blob.Copy, target *blob.Connection, key string, d blob.Digest,
	size, part int64, th *throttle,
) (moved int64, err error) {
	objects := target.Objects()
	algorithm := target.PayloadChecksum()
	if algorithm == "none" {
		algorithm = ""
	}
	id, err := objects.CreateMultipart(ctx, key, algorithm, nil)
	if err != nil {
		return 0, err
	}
	defer func() {
		if err == nil {
			return
		}
		actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if aerr := objects.AbortMultipart(actx, key, id); aerr != nil {
			s.o.Log.Warn("could not abort a multipart upload of a repair; the orphan sweep will", "connection", target.ID(), "key", key, "error", aerr)
		}
	}()
	whole := sha256.New()
	var parts []object.Part
	for off, number := int64(0), 1; off < size; off, number = off+part, number+1 {
		n := min(part, size-off)
		data, rerr := readSource(ctx, from, src, d, size, &object.ByteRange{Offset: off, Length: n}, n, th)
		moved += int64(len(data))
		if rerr != nil {
			return moved, rerr
		}
		whole.Write(data)
		sum := partChecksum(algorithm, data)
		p, perr := objects.UploadPart(ctx, key, id, number, bytes.NewReader(data), n, sum)
		if perr != nil {
			return moved, perr
		}
		p.Number, p.Size, p.Checksum = number, n, sum
		parts = append(parts, p)
	}
	if blob.Digest(whole.Sum(nil)) != d {
		return moved, &errSource{status: blob.CopyCorrupt, reason: blob.ReasonDigest}
	}
	return moved, objects.CompleteMultipart(ctx, key, id, parts)
}

// readSource reads n bytes of the blob d of size bytes from a source copy (all of it when rng is nil) into memory, through the
// connection's reader bound to the digest. A source the store does not have, or whose stored format a reason that marks refuses, is
// an *errSource; a whole read of another length is one too; a cut ranged read is an error, not evidence.
func readSource(ctx context.Context, from *blob.Connection, src blob.Copy, d blob.Digest, size int64, rng *object.ByteRange, n int64, th *throttle) ([]byte, error) {
	body, _, err := from.ReadBlob(ctx, d, size, src, rng, rng == nil)
	if err != nil {
		return nil, sourceErr(ctx, err)
	}
	defer func() { _ = body.Close() }()
	buf := bytes.NewBuffer(make([]byte, 0, n))
	if _, err := io.Copy(buf, &throttled{ctx: ctx, r: io.LimitReader(body, n+1), th: th}); err != nil {
		return buf.Bytes(), sourceErr(ctx, err)
	}
	if int64(buf.Len()) != n {
		if rng == nil {
			return buf.Bytes(), &errSource{status: blob.CopyCorrupt, reason: blob.ReasonDigest}
		}
		return buf.Bytes(), fmt.Errorf("a ranged read of the source returned %d bytes, want %d", buf.Len(), n)
	}
	return buf.Bytes(), nil
}

// throttled is a reader that waits on the throttle after each read.
type throttled struct {
	ctx context.Context //nolint:containedctx // the reader's calls carry no context of their own
	r   io.Reader
	th  *throttle
}

func (t *throttled) Read(p []byte) (int, error) {
	n, err := t.r.Read(p)
	if werr := t.th.wait(t.ctx, n); werr != nil && err == nil {
		err = werr
	}
	return n, err
}

// payloadChecksum is the payload checksum of a whole write on target (R-STOR-006): the blob's digest for sha256, the MD5 of the
// bytes for md5.
func payloadChecksum(target *blob.Connection, data []byte, d blob.Digest) object.Checksum {
	switch target.PayloadChecksum() {
	case "sha256":
		return object.Checksum{Algorithm: "sha256", Value: d[:]}
	case "md5":
		sum := md5.Sum(data) //nolint:gosec // see the import
		return object.Checksum{Algorithm: "md5", Value: sum[:]}
	}
	return object.Checksum{}
}

func partChecksum(algorithm string, data []byte) object.Checksum {
	var h hash.Hash
	switch algorithm {
	case "sha256":
		h = sha256.New()
	case "md5":
		h = md5.New() //nolint:gosec // see the import
	default:
		return object.Checksum{}
	}
	h.Write(data)
	return object.Checksum{Algorithm: algorithm, Value: h.Sum(nil)}
}
