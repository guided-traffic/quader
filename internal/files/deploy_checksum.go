package files

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strconv"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
)

// ChecksumMode is how a deploy names its content by its SHA-256 instead of sending it (storage.md R-STOR-008).
type ChecksumMode int

const (
	// ChecksumNone is an upload of the body.
	ChecksumNone ChecksumMode = iota
	// ChecksumExplicit is Quader-Deploy-By-Checksum: ?1 with Repr-Digest and an empty body: the file is linked to stored content, or
	// the deploy answers 404 content_not_found and the client uploads the bytes.
	ChecksumExplicit
	// ChecksumTransparent is an upload with Expect: 100-continue and a SHA-256 in Repr-Digest: the file is linked before the body is
	// read when it can be, else the body is uploaded as without it.
	ChecksumTransparent
)

// defaultCandidates is storage.deploy_by_checksum.max_candidates when the options leave it 0.
const defaultCandidates = 100

// contentNotFound is the one answer of a deploy by checksum that links nothing: unknown content, content no file the caller may read
// holds, and content the caller may read but not download now answer alike, so the answer tells nothing of what others store.
func contentNotFound() error {
	return errs.E(errs.NotFound, errs.CodeContentNotFound,
		"No content you may read has this SHA-256. Upload the file with its body.")
}

// checkExplicit refuses an explicit deploy by checksum that cannot name content: a folder, no SHA-256 in Repr-Digest, a body. It reads
// at most one byte of the body, as a folder's deploy does.
func checkExplicit(req DeployRequest) error {
	switch {
	case req.Path.Folder:
		return errs.E(errs.Invalid, errs.CodeInvalid, "A folder is not deployed by checksum.")
	case len(req.Expect.SHA256) != 32:
		return errs.E(errs.Invalid, errs.CodeInvalidHeader, "Quader-Deploy-By-Checksum needs Repr-Digest with a sha-256 member.")
	case req.ContentLength == 0:
		return nil
	}
	var one [1]byte
	if n, err := io.ReadFull(req.Body, one[:]); n > 0 || (err != nil && !errors.Is(err, io.EOF)) {
		return errs.E(errs.Invalid, errs.CodeInvalid, "A deploy by checksum carries no body.")
	}
	return nil
}

// deployLinked is the deploy by checksum of R-STOR-008 into the local repository repo, decided with dec on the path class pc, before a
// byte of the body is read: the file is linked to the stored blob of the announced SHA-256 when one of at most max_candidates files that
// hold it is one the caller may list and download now (linkable), with every rule of a plain deploy (the quota, the upload limit, the
// fine check of overwrite, the commit's audit). linked is false when the transparent form finds nothing to link; the explicit form
// answers 404 content_not_found then.
func (s *Service) deployLinked(ctx context.Context, c Caller, repo repository.Repository, req DeployRequest, pc PathClass,
	dec authz.Decision,
) (DeployResult, bool, error) {
	nothing := func() (DeployResult, bool, error) {
		if req.ByChecksum == ChecksumExplicit {
			return DeployResult{}, false, contentNotFound()
		}
		return DeployResult{}, false, nil
	}
	if !s.byChecksum.Enabled || len(req.Expect.SHA256) != 32 {
		return nothing()
	}
	var sha [32]byte
	copy(sha[:], req.Expect.SHA256)
	d, refs, found, err := s.items.Referrers(ctx, sha, s.byChecksum.MaxCandidates)
	switch {
	case err != nil:
		return DeployResult{}, false, err
	case !found, len(req.Expect.SHA512) > 0 && !bytes.Equal(req.Expect.SHA512, d.SHA512[:]):
		return nothing()
	case req.ByChecksum == ChecksumTransparent && req.ContentLength >= 0 && req.ContentLength != d.Size:
		// The body announces other content than the digest: it is uploaded, and its check answers the client.
		return nothing()
	}
	ok, err := s.linkable(ctx, c, refs)
	if err != nil || !ok {
		if err != nil {
			return DeployResult{}, false, err
		}
		return nothing()
	}
	limit, err := maxUpload(repo)
	if err != nil {
		return DeployResult{}, false, err
	}
	if limit > 0 && d.Size > limit {
		return DeployResult{}, false, errs.E(errs.TooLarge, errs.CodeTooLarge,
			"The content exceeds the repository's upload limit of "+strconv.FormatInt(limit, 10)+" bytes.")
	}
	// The content counts against the target's quota as its upload would (R-STOR-029).
	if err := s.quota.Admit(ctx, repository.QuotaTarget(repo), d.Size); err != nil {
		return DeployResult{}, false, err
	}
	spec, err := s.commitSpec(ctx, c, repo, req, pc, dec, &items.Spooled{Digests: d})
	if err != nil {
		return DeployResult{}, false, err
	}
	res, err := s.items.CommitLinked(ctx, spec, d)
	if errs.KindOf(err) == errs.NotFound {
		// The blob was collected or damaged since it was read: nothing to link, as if it had never been stored.
		return nothing()
	}
	out, err := deployed(ctx, c, req, pc, res, err)
	return out, true, err
}

// linkable reports whether one of the files that hold the content is one the caller may list and download now (storage.md Q-STOR-783):
// its repository addressable, the path listed for the caller as the file search lists it (KindMetadata with Listing, never a fetch by
// path, which a level admits on an unlisted repository), admitted by the repository's patterns, not hidden by its format, and served by
// every gate of a download (malware, the vulnerability block, signatures, the delivery rules) without a wait. Nothing is recorded: the
// caller asks about content, not about a file.
func (s *Service) linkable(ctx context.Context, c Caller, refs []items.Referrer) (bool, error) {
	var order []int64
	byRepo := map[int64][]string{}
	for _, r := range refs {
		if _, seen := byRepo[r.RepoID]; !seen {
			order = append(order, r.RepoID)
		}
		byRepo[r.RepoID] = append(byRepo[r.RepoID], r.Path)
	}
	for _, id := range order {
		repo, err := s.repos.ByID(ctx, id)
		if errs.KindOf(err) == errs.NotFound {
			continue
		}
		if err != nil {
			return false, err
		}
		if repo.Lifecycle == repository.Deleting || repo.Disabled || repo.Upstream.Closed() {
			continue
		}
		paths := byRepo[id]
		base := authz.Coordinate{Repository: repo.Name, Kind: authz.KindMetadata, Listing: true}
		allowed, err := c.Access.PathsAllowed(ctx, base, authz.Read, paths, s.classifier(repo))
		if err != nil {
			return false, err
		}
		for j, p := range paths {
			if j >= len(allowed) || !allowed[j] {
				continue
			}
			if ok, err := s.servable(ctx, c, repo, p); err != nil || ok {
				return ok, err
			}
		}
	}
	return false, nil
}

// servable reports whether a download of the file at the path would be served to the caller now, by the checks of Stat after its
// decision: the repository's patterns, what is kept from the caller (kept), the format's serve check and the gates, asked without a wait and without a record (Hold).
func (s *Service) servable(ctx context.Context, c Caller, repo repository.Repository, path string) (bool, error) {
	class := s.classify(repo, path, false)
	if !admits(repo, path, false, class) {
		return false, nil
	}
	ref := items.RepoOf(repo)
	ref.Vuln = s.enforce.PolicyOf(repo)
	if s.formats != nil {
		ref.Facts = s.formats.ServeFactsKey(repo, path)
	}
	it, found, err := s.keptFrom(c, repo, nil, serves).live(ctx, ref, path)
	if err != nil || !found || it.Kind != items.KindFile {
		return false, err
	}
	// A file its format hides or refuses is not one the caller may download; the refusal is an answer, not a failure.
	if hidden := s.formats != nil && s.formats.ServeCheck(ctx, repo, it) != nil; hidden {
		return false, nil
	}
	code, err := s.serveOf(ctx, c, repo.Name, repo, repo, it, class).Hold(ctx)
	return err == nil && code == "", err
}
