package conan

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
)

// headerSHA1 carries the SHA-1 of an uploaded file as the client read it (R-CONAN-011).
const headerSHA1 = "X-Checksum-Sha1"

// commitRounds is how often a commit that finds the revision changed since it was read is decided again.
const commitRounds = 3

// retryMoved is the wait a client is told when other uploads kept changing its revision.
const retryMoved = time.Second

// errMoved is the commit hook's answer when the revision changed between the checks and the commit: another request stored a file of it,
// completed it or removed it. The transaction wrote nothing and the upload decides again.
var errMoved = errors.New("conan: the revision changed while the upload ran")

// uploading is one uploaded file on its way: where it belongs, and what the checks before its commit found.
type uploading struct {
	f      *Format
	rq     *formats.Request
	st     Store
	l      location
	kind   fileKind
	target formats.Target
	sp     formats.Spooled
}

func (u *uploading) repo() formats.RepoRef { return u.rq.RepoRef() }
func (u *uploading) key() rows.Key         { return u.l.key(u.repo().ID) }

// handleUpload is PUT of a file of a recipe revision or of a package revision (R-CONAN-011 to R-CONAN-013): 201 with an empty body. A file
// before the manifest is stored as a pending file of its revision; the manifest completes the revision (complete.go); a file of a complete
// revision is the same bytes again, or one below metadata/. Every refusal of the format is a 400 whose sentence the client prints. Through a
// virtual repository the upload goes to its deploy target (R-CONAN-022).
func (f *Format) handleUpload(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	rq, err := writeTarget(ctx, rq)
	if err != nil {
		return err
	}
	u, err := f.newUpload(ctx, rq)
	if err != nil {
		return err
	}
	if err := u.admit(ctx); err != nil {
		return err
	}
	o := f.IngestOptions(rq)
	o.Length = rq.ContentLength
	if u.sp, err = rq.Host.Ingest().Spool(ctx, rq, rq.Body, o); err != nil {
		return ioError(err)
	}
	if sent := rq.Header.Get(headerSHA1); sent != "" && !strings.EqualFold(sent, hex.EncodeToString(u.sp.Digests().SHA1)) {
		return damaged()
	}
	if err := u.store(ctx); err != nil {
		return ioError(err)
	}
	w.Header().Set("Content-Length", "0")
	w.WriteHeader(http.StatusCreated)
	return nil
}

// newUpload reads what the request names and decides deploy on it, before anything else is said about the repository's content.
func (f *Format) newUpload(ctx context.Context, rq *formats.Request) (*uploading, error) {
	l, err := locate(rq.Params)
	if err != nil {
		return nil, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	u := &uploading{f: f, rq: rq, st: st, l: l, kind: l.kind(), target: formats.Target{
		Package: l.ref.Name, Version: l.ref.VersionText(), Path: l.stored(l.file), Actions: []formats.Action{formats.ActionDeploy},
	}}
	if err := rq.Host.Authorize(ctx, rq, u.target); err != nil {
		return nil, err
	}
	if u.kind == fileUnknown {
		return nil, unknownFile(l)
	}
	return u, nil
}

// admit refuses before the body is read what no body could make good: a binary whose recipe revision the repository does not hold
// (Q-CONAN-15), a name another owner holds, and, at the first file of a name the repository has no own version of, a name a remote serves
// (R-REPO-048). The shadowing check runs again with the manifest, whose commit records what it found.
func (u *uploading) admit(ctx context.Context) error {
	if !u.l.isRecipe() {
		if r, found, err := u.st.Revision(ctx, nil, u.key().Recipe()); err != nil {
			return err
		} else if !found || !r.Held {
			return noRecipe()
		}
	}
	live, _, err := u.rq.Host.Packages().Versions(ctx, u.repo(), u.l.ref.Name)
	if err != nil {
		return err
	}
	if err := u.owned(ctx, live); err != nil || formats.OwnVersions(live) > 0 || u.kind == fileManifest {
		return err
	}
	if _, started, err := u.st.Revision(ctx, nil, u.key()); err != nil || started {
		return err
	}
	_, _, err = u.shadowCheck(ctx, live)
	return err
}

// owned is the ownership check of a write to the name (R-AUTHZ-018); the completion claims the name in its transaction.
func (u *uploading) owned(ctx context.Context, live []formats.VersionRow) error {
	return u.rq.Host.CheckOwnership(ctx, u.rq, u.target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0})
}

// store stores the spooled file where the revision takes it, deciding again when the revision changed meanwhile.
func (u *uploading) store(ctx context.Context) error {
	for range commitRounds {
		err := u.storeOnce(ctx)
		if !errors.Is(err, errMoved) {
			return err
		}
	}
	return errs.E(errs.Unavailable, errs.CodeUnavailable,
		"Other uploads changed the revision "+u.l.revision()+" while this one ran; try again.", errs.WithRetryAfter(retryMoved))
}

func (u *uploading) storeOnce(ctx context.Context) error {
	r, _, err := u.st.Revision(ctx, nil, u.key())
	switch {
	case err != nil:
		return err
	case r.Held:
		return u.again(ctx)
	case u.kind == fileManifest:
		return u.complete(ctx, r)
	}
	// A pending file is replaced with deploy alone: an interrupted upload's retry (R-CONAN-014).
	return u.commit(ctx, &pendingFile{l: u.l}, true)
}

// again is a file of a complete revision (R-CONAN-013): the same bytes are stored already; a file below metadata/ is added, and replaced
// with overwrite; other bytes of any other file are refused.
func (u *uploading) again(ctx context.Context) error {
	it, found, err := u.rq.Host.Items().Stat(ctx, u.repo(), formats.Path{Path: u.target.Path})
	if err != nil {
		return err
	}
	same := found && !it.Folder && string(it.Digests.SHA256) == string(u.sp.Digests().SHA256)
	switch {
	case same:
		return nil
	case u.kind != fileMetadata:
		return revisionComplete(u.l)
	case found:
		over := u.target
		over.Actions = []formats.Action{formats.ActionOverwrite}
		if err := u.rq.Host.Authorize(ctx, u.rq, over); err != nil {
			return err
		}
	}
	return u.commit(ctx, &metadataFile{l: u.l}, found)
}

// commit stores the spooled file at its path with the payload its hook reads.
func (u *uploading) commit(ctx context.Context, payload any, mayOverwrite bool) error {
	done, err := u.rq.Host.Ingest().Commit(ctx, u.rq, u.sp, formats.Commit{
		Path: formats.Path{Path: u.target.Path}, MediaType: mediaType(u.l.file), MayOverwrite: mayOverwrite, Payload: payload,
		Inspection: &formats.Inspection{Package: u.l.ref.Name, Version: u.l.ref.VersionText()},
	})
	if err != nil || !done.Identical {
		return err
	}
	if _, pending := payload.(*pendingFile); pending {
		return u.arrived(ctx)
	}
	if u.kind != fileManifest {
		return nil
	}
	// The path held this manifest, so no hook ran: another upload of the revision completed it since it was read, or a restore brought the
	// revision back (Q-CONAN-53).
	if r, _, err := u.st.Revision(ctx, nil, u.key()); err != nil || r.Held {
		return err
	}
	return errMoved // removed again since
}

// arrived notes the arrival of a pending file the path held already, for whose bytes no hook ran, so that the sweep of unfinished uploads
// leaves an upload that goes on (R-CONAN-014); errMoved when the revision completed or lost the file since.
func (u *uploading) arrived(ctx context.Context) error {
	return u.rq.Host.Write(ctx, u.rq, func(tx formats.Tx, _ formats.PackageWriter) error {
		r, err := u.st.TakeRevision(ctx, tx, u.key())
		if err != nil {
			return err
		}
		if r.Held {
			return errMoved
		}
		files, err := u.st.Files(ctx, tx, r.ID)
		if err != nil {
			return err
		}
		sum := [32]byte(u.sp.Digests().SHA256)
		if !slices.ContainsFunc(files, func(f rows.File) bool { return f.Path == u.l.file && f.SHA256 == sum }) {
			return errMoved
		}
		return nil
	})
}

// shadowing is what the shadowing check found of a first version, for the audit event of the completion.
type shadowing struct {
	undetermined bool
	shadowed     []rows.ShadowPair
}

// shadowCheck is the shadowing check of a package's first own version (R-REPO-048). It runs with no transaction open. skipped says that
// the repository held one, so nothing was asked: the commit must not find the upload to be the first one then.
func (u *uploading) shadowCheck(ctx context.Context, live []formats.VersionRow) (found shadowing, skipped bool, err error) {
	if formats.OwnVersions(live) > 0 {
		return shadowing{}, true, nil
	}
	out, err := u.rq.Host.Resolver().ShadowCheck(ctx, u.rq, u.l.ref.Name)
	if err != nil {
		return shadowing{}, false, err
	}
	if !out.Proceed {
		if out.Refusal != nil {
			return shadowing{}, false, out.Refusal
		}
		return shadowing{}, false, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			"Whether the package is served by a remote repository could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
	}
	s := shadowing{undetermined: out.Undetermined}
	for _, x := range out.Shadowed {
		s.shadowed = append(s.shadowed, rows.ShadowPair{Virtual: x.Virtual, Remote: x.Remote})
	}
	return s, false, nil
}
