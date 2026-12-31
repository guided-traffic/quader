package huggingface

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"slices"
	"strconv"

	"github.com/pjbgf/sha1cd"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The verification of a file (R-HF-007). The SHA-256 of an LFS file is the digest BeforeArtifact holds the download to, which the
// engine checks while the file arrives. A file in git has no SHA-256 the upstream names: the listing of its commit names its git blob
// SHA-1, the SHA-1 of "blob <size>\0" followed by the content, which the fill inspection computes over the spooled file before it is
// stored. A file whose digest or size differs from the listing's is refused with 502 and nothing is stored, and so is one whose content
// was made for a SHA-1 collision.

// InspectsFill declares the hook for every file of a commit: an LFS file is checked by the engine already, but its size is held to the
// listing's here as well, which costs no read of the content.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	s, ok := parseStored(p.Path)
	return ok && s.kind == kindFile
}

// StreamsFill: a file may be tens of gigabytes, so it reaches the client that leads the fetch while it arrives; the hook runs before the
// last bytes go out.
func (remoteAdapter) StreamsFill(formats.Path) bool { return true }

// InspectsStagedFill: the hook reads the size of an LFS file alone, so a fill above one part is staged (storage.md R-STOR-118). A file in
// git is read for its git blob digest, which a staged file cannot give; the Hub's documentation puts a file above 10 MB into LFS, below the
// default part size of 16 MiB, so a file in git is spooled whole unless an operator lowers the part size (H-3170).
func (remoteAdapter) InspectsStagedFill(formats.Path) bool { return true }

// InspectFill holds the spooled file to the entry of the commit's listing. The listing was read by BeforeArtifact of the same fetch,
// which runs in the same process before the fill on both roads (a client's request and a background download); fillListing takes it from
// the replica's cache of listings, or from the remote's stored pages when the cache dropped it while the file arrived.
func (remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	s, ok := parseStored(p.Path)
	if !ok || s.kind != kindFile {
		return nil, nil //nolint:nilnil // not a file of a commit: nothing to inspect
	}
	l, err := fillListing(ctx, rc, s)
	if err != nil {
		return nil, err
	}
	e, ok := l.Find(s.file)
	if !ok || !e.IsFile() {
		return nil, entryNotFound(s.commit, s.file)
	}
	if sp.Size() != e.FileSize() {
		return nil, mismatch(s, "is "+strconv.FormatInt(sp.Size(), 10)+" bytes, the listing names "+strconv.FormatInt(e.FileSize(), 10))
	}
	if e.LFS != nil {
		return inspection(ctx, rc, s), nil // the engine checked the SHA-256 the listing names
	}
	sum, err := spooledOID(ctx, sp)
	switch {
	case errors.Is(err, errMadeToCollide):
		return nil, madeToCollide(s)
	case err != nil:
		return nil, err
	}
	if sum != e.OID {
		return nil, mismatch(s, "has the git blob digest "+sum+", the listing names "+e.OID)
	}
	return inspection(ctx, rc, s), nil
}

// filledFile is the payload of a fetched file's inspection: where its commit came from, which the commit's version records with its first
// file (R-HF-014). It is nil for a commit the remote holds already, whose version is there.
type filledFile struct {
	origin formats.DocumentRead[versionAttributes]
}

// inspection is that of a file that is the one its commit's listing names. The documents that name the commit are read here and not in the
// commit's transaction (architecture.md R-ARCH-019).
func inspection(ctx context.Context, rc formats.RemoteContext, s stored) *formats.Inspection {
	out := &formats.Inspection{Package: s.id, Version: s.commit}
	st, ok := rc.Data.(Store)
	if !ok || st == nil || rc.Repo == nil || rc.PassesThrough {
		return out
	}
	repoID := rc.Repo.NumericID()
	if held, err := st.Stored(ctx, repoID, s.id, math.MaxInt); err == nil && slices.Contains(held, s.commit) {
		return out
	}
	var ff filledFile
	docs, sum, err := st.RepoDocuments(ctx, repoID, InfoPath(s.id), originDocument(s))
	if err != nil {
		err = unreadable(err)
	}
	if ff.origin.SHA256, ff.origin.Err = sum, err; err == nil {
		ff.origin.Value, ff.origin.Err = origin(ctx, docs, s.commit)
	}
	out.Payload = &ff
	return out
}

// fillListing is the listing a fetched file is held to. A transfer may outlast the listing in the replica's cache (its safety period, its
// budget, a flush), so a listing the cache dropped is read again from the pages the remote stores, without a request to the upstream
// (Q-HF-2440). A listing whose pages are not stored any more either refuses the fill as retryable: the next request fetches them.
func fillListing(ctx context.Context, rc formats.RemoteContext, s stored) (*Listing, error) {
	if st, ok := rc.Data.(Store); ok && rc.Repo != nil {
		key := listingKey(rc.Repo.ID, s.id, s.commit)
		if l, ok := cachedListing(st, key); ok {
			return l, nil
		}
		path := ListingPath(s.id, s.commit)
		docs, _, err := st.RepoDocuments(ctx, rc.Repo.NumericID(), path, pageOf(path))
		if err != nil {
			return nil, err
		}
		l, err := mergeStored(ctx, docs, s.commit)
		if err != nil {
			return nil, err
		}
		if l != nil {
			cacheListing(st, key, l)
			return l, nil
		}
	}
	return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
		"The listing of the commit "+s.commit+" is no longer at hand to verify "+quote(s.file)+"; ask again.")
}

// mismatch refuses a file that is not the one its commit's listing names.
func mismatch(s stored, detail string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch,
		"The upstream's file "+quote(s.file)+" of the commit "+s.commit+" "+detail+"; it is not stored.")
}

// madeToCollide refuses a file in git whose git blob SHA-1 may name another content too (Q-HF-25990): that it is the listing's says nothing.
func madeToCollide(s stored) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "Quader refuses the upstream's file "+quote(s.file)+" of the commit "+s.commit+
		": "+errMadeToCollide.Error()+". It is not stored.", errs.WithOwnRule())
}

// newGitHash makes the hash of Git's object ids: SHA-1 that also says whether what it hashed was made for a collision (Q-TF-15400). A
// variable so that a unit test needs no such content.
var newGitHash = func() sha1cd.CollisionResistantHash { return sha1cd.New().(sha1cd.CollisionResistantHash) }

// errMadeToCollide is the error of a content whose git blob SHA-1 may name another content as well.
var errMadeToCollide = errors.New("its content was made for a SHA-1 collision, so its Git hash cannot be trusted")

// gitBlobOID is the git blob SHA-1 of the size bytes r reads: SHA-1 over "blob <size>\0" and the content. A content made for a collision
// has none a caller could go on with: errMadeToCollide.
func gitBlobOID(r io.Reader, size int64) (string, error) {
	h := newGitHash()
	_, _ = io.WriteString(h, "blob "+strconv.FormatInt(size, 10)+"\x00")
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	sum, collision := h.CollisionResistantSum(nil)
	if collision {
		return "", errMadeToCollide
	}
	return hex.EncodeToString(sum), nil
}

// spooledOID is the git blob SHA-1 of a spooled file.
func spooledOID(ctx context.Context, sp formats.Spooled) (string, error) {
	rc, err := sp.Open()
	if err != nil {
		return "", err
	}
	defer func() { _ = rc.Close() }()
	return gitBlobOID(ctxReader{ctx: ctx, r: rc}, sp.Size())
}

// ctxReader ends a read once its context is done.
type ctxReader struct {
	ctx context.Context //nolint:containedctx // the reader is the context's for one copy
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// Inspect refuses every upload: a remote takes none (R-HF-001), and a local repository's file arrives only in its client's commit,
// whose route checks the commit's files itself (R-HF-020, R-HF-025); no route of the format reaches it.
func (Format) Inspect(context.Context, formats.InspectInput) (*formats.Inspection, error) {
	return nil, untrusted.Refused("A Hugging Face file arrives in a commit of its client, not as an upload of its own.")
}
