package files

import (
	"bytes"
	"context"
	"io"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// defaultSidecarTTL is storage.sidecars.pending_ttl's default, for a service built without one.
const defaultSidecarTTL = time.Hour

// SidecarOutcome is what the upload of a checksum file did (storage.md R-STOR-010): it is no item, so DeployResult.Item is the file
// it was checked against, or the zero item while it waits for its file (Pending).
type SidecarOutcome struct {
	File      string
	Algorithm sidecar.Algorithm
	// Pending says that no file lived at File: the declaration waits until the file's upload, at most TTL.
	Pending bool
	TTL     time.Duration
}

// SidecarTTL is storage.sidecars.pending_ttl: how long a checksum file uploaded before its file waits for it (R-STOR-010).
func (s *Service) SidecarTTL() time.Duration { return s.sidecarTTL }

// sidecars says whether the repository's format answers checksum files beside its files (catalog.Facts.ChecksumSidecars); without
// a seam every repository is the generic format's, which does.
func (s *Service) sidecars(repo repository.Repository) bool {
	return s.formats == nil || s.formats.ChecksumSidecars(repo)
}

// sidecarRead resolves a read of a path that holds no item as the checksum file of a file, where the repository's format answers
// them (R-STOR-010): the caller was allowed `read` at the path itself, and now needs it on the file, whose path the repository's
// patterns must admit. ok is false when the path is no checksum file's or no file lives at the file's path; the caller then answers
// its 404. The checksum is the file's metadata, as its description is: the gates of a download do not apply and no download counts
// (R-STOR-015). A remote's delivery rules do: the checksum of a file they refuse is the 404 of no file (R-CUR-003, Q-CUR-440).
func (s *Service) sidecarRead(ctx context.Context, c Caller, repoKey qname.Repo, repo repository.Repository, p repository.Cleaned) (Resolved, bool, error) {
	if p.Folder || !s.sidecars(repo) {
		return Resolved{}, false, nil
	}
	file, alg, ok := sidecar.Split(p.Path)
	if !ok {
		return Resolved{}, false, nil
	}
	class := s.classify(repo, file, false)
	if _, err := c.decide(ctx, repoKey, file, class, authz.KindMetadata, authz.Read); err != nil {
		return Resolved{}, false, err
	}
	if !admits(repo, file, false, class) {
		return Resolved{}, false, nil
	}
	// The checksum of a file that is kept from the caller is none either (kept).
	it, found, err := s.keptFrom(c, repo, nil, serves).live(ctx, items.RepoOf(repo), file)
	if err != nil || !found || it.Kind != items.KindFile {
		return Resolved{}, false, err
	}
	if s.rulesRefusal(c, repo, it, class) != nil {
		// An allow makes it an answer: no Bastion keeps the 404 as an absence (R-BAS-013).
		bastionmain.NoteUnknown(ctx)
		return Resolved{}, false, nil //nolint:nilerr // a refused file has no checksum: the caller answers its 404
	}
	return Resolved{Repo: repo, Item: it, Sidecar: alg}, true, nil
}

// SidecarBody is the answer to the read Stat resolved as a checksum file: the file's digest of the algorithm in lowercase hex.
func SidecarBody(res Resolved) []byte {
	it := res.Item
	return sidecar.Body(res.Sidecar, sidecar.Digests{SHA256: it.Digest[:], SHA512: it.SHA512, SHA1: it.SHA1, MD5: it.MD5})
}

// sidecarPath reports whether a deploy is the upload of a checksum file: the repository's format answers them, the path ends in an
// algorithm's suffix, and no item lives at the path itself (an item stored there is replaced as any file is). The UI's upload
// (DeployRequest.Literal) is never one. The lookup runs after the deploy at the path was decided.
func (s *Service) sidecarPath(ctx context.Context, repo repository.Repository, req DeployRequest) (file string, alg sidecar.Algorithm, ok bool, err error) {
	p := req.Path
	if p.Folder || req.Literal || !s.sidecars(repo) {
		return "", "", false, nil
	}
	if file, alg, ok = sidecar.Split(p.Path); !ok {
		return "", "", false, nil
	}
	_, found, err := s.items.Live(ctx, items.RepoOf(repo), p.Path)
	if err != nil || found {
		return "", "", false, err
	}
	return file, alg, true, nil
}

// deploySidecar takes the upload of a checksum file (R-STOR-010): `deploy` on the file as well as on the request's path, the file's
// path admitted, the body read up to sidecar.MaxBody and parsed before anything is written, the decision made again once it
// arrived (R-AUTHZ-015), and the declaration recorded in one transaction with the allowed write: checked against the file and kept as
// its declared digest, or kept for the file's upload. A digest that differs from the file's is 409 checksum_mismatch.
func (s *Service) deploySidecar(ctx context.Context, c Caller, repo repository.Repository, req DeployRequest, file string, alg sidecar.Algorithm) (DeployResult, error) {
	class := s.classify(repo, file, false)
	if _, err := c.decide(ctx, req.Repo, file, class, authz.KindWrite, authz.Deploy); err != nil {
		return DeployResult{}, err
	}
	if !admits(repo, file, false, class) {
		return DeployResult{}, errs.E(errs.Forbidden, errs.CodeNotAdmitted, "The path of the checksum file's file is not admitted by the include and exclude patterns of the repository.")
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, sidecar.MaxBody+1))
	if err != nil {
		return DeployResult{}, errs.E(errs.Invalid, errs.CodeInvalid, "The checksum file's body could not be read.", errs.WithCause(err))
	}
	if len(body) > sidecar.MaxBody {
		return DeployResult{}, errs.E(errs.TooLarge, errs.CodeTooLarge, "A checksum file holds a digest and at most a file name: its body exceeds 4096 bytes.")
	}
	digest, err := sidecar.Parse(alg, file, bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")))
	if err != nil {
		return DeployResult{}, err
	}
	if c, err = c.afterBody(ctx, req.Repo); err != nil {
		return DeployResult{}, err
	}
	dec, err := c.decide(ctx, req.Repo, file, class, authz.KindWrite, authz.Deploy)
	if err != nil {
		return DeployResult{}, err
	}
	if req.BeginCommit != nil {
		req.BeginCommit()
	}
	res, err := s.items.DeclareSidecar(ctx, items.SidecarSpec{
		Repo: repo, File: file, Algorithm: alg, Digest: digest, Uploader: items.UploaderOf(c.Subject.UploaderKey()), TTL: s.sidecarTTL,
		Extra: c.recorder(req.Repo, file, class, dec, authz.Deploy),
	})
	if err != nil {
		return DeployResult{}, err
	}
	out := &SidecarOutcome{File: file, Algorithm: alg, Pending: res.Pending, TTL: s.sidecarTTL}
	return DeployResult{Created: true, Item: res.Item, Sidecar: out}, nil
}

// applySidecars is the part of a file's commit that checks the checksum files its uploader sent before it (R-STOR-010), in the
// commit's transaction; nothing for a repository whose format answers none.
func (s *Service) applySidecars(repo repository.Repository, c Caller, sp *items.Spooled) func(ctx context.Context, tx meta.Tx, it items.Ref) error {
	if !s.sidecars(repo) {
		return func(context.Context, meta.Tx, items.Ref) error { return nil }
	}
	uploader := items.UploaderOf(c.Subject.UploaderKey())
	return func(ctx context.Context, tx meta.Tx, it items.Ref) error {
		return s.items.ApplyPendingSidecars(ctx, tx, it, uploader, s.sidecarTTL, sp)
	}
}
