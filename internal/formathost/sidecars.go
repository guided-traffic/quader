package formathost

import (
	"bytes"
	"context"
	"io"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// DeclareChecksum implements [formats.Ingestor]: the upload of a checksum file on a route of a format that declares
// catalog.Facts.ChecksumSidecars (storage.md R-STOR-010, formats/maven.md Q-MVN-29), by the steps /files/ takes for one
// (files.Service.deploySidecar): deploy on the file's path, the body read and parsed before anything is written, the write decided again
// after it (R-AUTHZ-015), and the declaration with the request's write decisions in one transaction.
func (i ingestor) DeclareChecksum(ctx context.Context, rq *formats.Request, p formats.Path, body io.Reader) (bool, error) {
	h := i.h
	f, known := h.o.lookup(rq.Repo.Format)
	if !known || !f.Descriptor().ChecksumSidecars || h.o.Sidecars == nil {
		return false, errs.E(errs.Internal, errs.CodeInternal, "The repository's format takes no checksum files on its routes.")
	}
	file, alg, ok := sidecar.Split(p.Path)
	if p.Folder || !ok {
		return false, errs.E(errs.Internal, errs.CodeInternal, "The path "+p.Path+" names no checksum file.")
	}
	st := stateOf(rq)
	if st == nil {
		return false, errs.E(errs.Internal, errs.CodeInternal, "The request was not prepared by the format dispatcher.")
	}
	info := f.Classify(formats.Path{Path: file})
	target := formats.Target{Package: info.Package, Version: info.Version, Path: file, Actions: []formats.Action{formats.ActionDeploy}}
	if err := h.Authorize(ctx, rq, target); err != nil {
		return false, err
	}
	raw, err := io.ReadAll(io.LimitReader(body, sidecar.MaxBody+1))
	if err != nil {
		return false, errs.E(errs.Invalid, errs.CodeInvalid, "The checksum file's body could not be read.", errs.WithCause(err))
	}
	if len(raw) > sidecar.MaxBody {
		return false, errs.E(errs.TooLarge, errs.CodeTooLarge, "A checksum file holds a digest and at most a file name: its body exceeds 4096 bytes.")
	}
	digest, err := sidecar.Parse(alg, file, bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))
	if err != nil {
		return false, err
	}
	if err := h.recheck(ctx, rq); err != nil {
		return false, err
	}
	res, err := h.o.Sidecars.DeclareSidecar(ctx, items.SidecarSpec{
		Repo: *rq.Repo, File: file, Algorithm: alg, Digest: digest, Uploader: items.UploaderOf(rq.Subject.UploaderKey()), TTL: h.sidecarTTL(),
		Extra: func(ctx context.Context, tx meta.Tx) error { return st.record(ctx, tx, h.o.Decider, rq.Subject) },
	})
	if err != nil {
		return false, err
	}
	return res.Pending, nil
}

// pendingChecksums is the part of a commit that checks the checksum files the uploader sent for the lead's path before it (R-STOR-010),
// in the commit's transaction; nothing for a format that declares none or a host without the sidecars.
func (h *Host) pendingChecksums(rq *formats.Request, s *items.Spooled) func(ctx context.Context, tx meta.Tx, ref items.Ref) error {
	f, known := h.o.lookup(rq.Repo.Format)
	if !known || !f.Descriptor().ChecksumSidecars || h.o.Sidecars == nil {
		return nil
	}
	uploader := items.UploaderOf(rq.Subject.UploaderKey())
	return func(ctx context.Context, tx meta.Tx, ref items.Ref) error {
		return h.o.Sidecars.ApplyPendingSidecars(ctx, tx, ref, uploader, h.sidecarTTL(), s)
	}
}

// sidecarTTL is storage.sidecars.pending_ttl, its default for a host built without it.
func (h *Host) sidecarTTL() time.Duration {
	if h.o.SidecarTTL > 0 {
		return h.o.SidecarTTL
	}
	return time.Hour
}
