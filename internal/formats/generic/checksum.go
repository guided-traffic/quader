package generic

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// checksumFile answers <file>.sha256, .sha512, .sha1 or .md5 of a remote (R-GENERIC-025, Q-GENERIC-28): a file stored at the checksum
// file's own path, else the upstream's checksum file, fetched and stored as a file of its own (the publisher's statement in its form),
// else, where the upstream does not have it and the file is stored, Quader's digest of the stored file as storage.md R-STOR-010 answers
// it for a local file. Where the file is not stored either, or the remote's delivery rules refuse it, the upstream's 404 stands. A checksum
// file whose own name or path is too long to be stored is not asked of the upstream (Q-GENERIC-21220).
//
//	t.bin.sha256 ──▶ stored at its path? ──yes──▶ served
//	                 └─no──▶ the upstream's t.bin.sha256 ──200──▶ stored and served
//	                         └─404──▶ t.bin stored and delivered by the rules? ──yes──▶ the hex of its digest
//	                                                                                   └─no──▶ 404
func checksumFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, p, file string, alg sidecar.Algorithm) error {
	err := notFound()
	if formats.CheckPath(p) == nil {
		err = serveFile(ctx, rq, w, p)
	}
	if err == nil || !errs.IsAbsent(err) {
		return err
	}
	if aerr := authorizeRead(ctx, rq, file); aerr != nil {
		return aerr
	}
	t, rerr := resolve(ctx, rq, file, false)
	if rerr != nil {
		return err
	}
	it, stored, cerr := currentFile(ctx, rq, formats.Path{Path: t.Target})
	if cerr != nil || !stored || undelivered(rq, Format{}, it) {
		return err
	}
	writeDigest(rq, w, alg, it.Digests)
	return nil
}

// currentFile is the stored file at p behind the gate every read of it passes: a file that is due is compared with the upstream's first,
// so that no digest of a file the upstream replaced is answered (R-GENERIC-021).
func currentFile(ctx context.Context, rq *formats.Request, p formats.Path) (formats.Item, bool, error) {
	it, stored, err := rq.Host.Remote().Cached(ctx, rq, p)
	if err != nil || !stored {
		return it, false, err
	}
	facts, err := rq.Host.Remote().GateWith(ctx, rq, p, it.Ref.Facts)
	if err != nil || !facts.Refreshed {
		return it, true, err
	}
	return rq.Host.Remote().Cached(ctx, rq, p)
}

// undelivered reports whether the delivery rules of the request's repository, whose format is f, refuse its stored file (Q-CUR-440).
func undelivered(rq *formats.Request, f formats.Format, it formats.Item) bool {
	p := formats.Path{Path: it.Ref.Path}
	return formats.UndeliveredFile(rq, p, f.Classify(p), it.Ref.Facts, true, rules.KindArtifact) != nil
}

// writeDigest answers a checksum file with Quader's digest of a stored file, as storage.md R-STOR-010 answers it for a local file.
func writeDigest(rq *formats.Request, w http.ResponseWriter, alg sidecar.Algorithm, d formats.Digests) {
	body := sidecar.Body(alg, sidecar.Digests{SHA256: d.SHA256, SHA512: d.SHA512, SHA1: d.SHA1, MD5: d.MD5})
	// The route serves downloads, whose answer a Bastion keeps by its content address (R-BAS-058): the text is the digest of an immutable
	// file, so its own SHA-256 addresses it for good.
	sum := sha256.Sum256(body)
	h := w.Header()
	h.Set("Content-Type", sidecar.ContentType)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	h.Set("ETag", `"`+hex.EncodeToString(sum[:])+`"`)
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, _ = w.Write(body) //nolint:gosec // G705: the hex of a digest Quader computed, written as text/plain with nosniff
	}
}
