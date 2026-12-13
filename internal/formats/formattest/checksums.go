package formattest

import (
	"bytes"
	"context"
	"io"
	"sync"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// checksums are the checksum files the in-memory Host took through Ingest().DeclareChecksum (storage.md R-STOR-010): the declared
// digests of a stored file, and those uploaded before their file, which its commit checks. One uploader: the Host serves one caller.
type checksums struct {
	mu       sync.Mutex
	pending  map[string]sidecar.Digests // by the file's path
	declared map[string]sidecar.Digests
}

// Declared are the digests the checksum files declared of the file at p, as the production host keeps them on the item.
func (h *Host) Declared(p string) sidecar.Digests {
	h.sums.mu.Lock()
	defer h.sums.mu.Unlock()
	return h.sums.declared[p]
}

// DeclareChecksum is [formats.Ingestor.DeclareChecksum] over the Host's items: deploy decided on the file's path, the body parsed, the
// digest checked against the live file or kept for its commit.
func (i ingestor) DeclareChecksum(ctx context.Context, rq *formats.Request, p formats.Path, body io.Reader) (bool, error) {
	h := i.h
	if !h.f.Descriptor().ChecksumSidecars {
		return false, errs.E(errs.Internal, errs.CodeInternal, "The format takes no checksum files on its routes.")
	}
	file, alg, ok := sidecar.Split(p.Path)
	if p.Folder || !ok {
		return false, errs.E(errs.Internal, errs.CodeInternal, "The path "+p.Path+" names no checksum file.")
	}
	info := h.f.Classify(formats.Path{Path: file})
	if err := h.Authorize(ctx, rq, formats.Target{Package: info.Package, Version: info.Version, Path: file, Actions: []formats.Action{formats.ActionDeploy}}); err != nil {
		return false, err
	}
	raw, err := io.ReadAll(io.LimitReader(body, sidecar.MaxBody+1))
	if err != nil {
		return false, err
	}
	if len(raw) > sidecar.MaxBody {
		return false, errs.E(errs.TooLarge, errs.CodeTooLarge, "A checksum file's body exceeds 4096 bytes.")
	}
	digest, err := sidecar.Parse(alg, file, raw)
	if err != nil {
		return false, err
	}
	h.mu.Lock()
	rec := h.items[file]
	var stored formats.Digests
	live := rec != nil && !rec.removed
	if live {
		stored = rec.digests
	}
	h.mu.Unlock()
	h.sums.mu.Lock()
	defer h.sums.mu.Unlock()
	if !live {
		if h.sums.pending == nil {
			h.sums.pending = map[string]sidecar.Digests{}
		}
		h.sums.pending[file] = h.sums.pending[file].With(alg, digest)
		return true, nil
	}
	computed := sidecar.Digests{SHA256: stored.SHA256, SHA512: stored.SHA512, SHA1: stored.SHA1, MD5: stored.MD5}.Of(alg)
	if !bytes.Equal(computed, digest) {
		return false, sidecar.Mismatch(alg, file, digest, computed, false)
	}
	if h.sums.declared == nil {
		h.sums.declared = map[string]sidecar.Digests{}
	}
	h.sums.declared[file] = h.sums.declared[file].With(alg, digest)
	return false, nil
}

// takePending checks the checksum files sent before the file at p against its content, as the production host's commit does, and
// keeps the equal ones as its declared digests; a difference refuses the commit with 409 checksum_mismatch.
func (h *Host) takePending(p string, d formats.Digests) error {
	if !h.f.Descriptor().ChecksumSidecars {
		return nil
	}
	h.sums.mu.Lock()
	defer h.sums.mu.Unlock()
	want, ok := h.sums.pending[p]
	if !ok {
		return nil
	}
	have := sidecar.Digests{SHA256: d.SHA256, SHA512: d.SHA512, SHA1: d.SHA1, MD5: d.MD5}
	for _, alg := range sidecar.Algorithms {
		if w := want.Of(alg); w != nil && !bytes.Equal(w, have.Of(alg)) {
			return sidecar.Mismatch(alg, p, w, have.Of(alg), true)
		}
	}
	delete(h.sums.pending, p)
	if h.sums.declared == nil {
		h.sums.declared = map[string]sidecar.Digests{}
	}
	h.sums.declared[p] = want
	return nil
}
