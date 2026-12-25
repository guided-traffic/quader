package ollama

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
)

// Pushing blobs (R-OLL-008): the GGUF path of `ollama push` (a session, PATCHes with Content-Range, a bodyless PUT), the tensor path
// (POST ?digest= without a body), a monolithic POST ?digest= with the body, and mounts. Every session is one of the platform
// (Host.Uploads(), R-STOR-011): the handlers hold the protocol and nothing of a session. Every call passes the folded name of the path as
// the session's binding, and the host answers 404 BLOB_UPLOAD_UNKNOWN for a session of another principal, repository or name, a finished
// or expired one, and a deploy that is gone. Through a virtual repository (R-OLL-015) every decision and commit acts on the deploy
// target (writeRequest), while the sessions are called with the request the client addressed (addr), whose session records both, and
// every Location names the addressed repository.

// uploadGone is the answer for a session id that names no session of this request: the platform's code of a session that does not
// exist, as the host answers it (BLOB_UPLOAD_UNKNOWN on the wire, codeOf).
func uploadGone() error {
	return errs.E(errs.NotFound, errs.CodeUploadUnknown, "The upload does not exist.")
}

// uploadInvalid refuses a part whose length or range the format cannot read: the platform's code of a part out of order, as 400
// (BLOB_UPLOAD_INVALID on the wire, codeOf).
func uploadInvalid(detail string) error {
	return errs.E(errs.Invalid, errs.CodeUploadInvalid, detail)
}

// sessionRefOf is the session of the path under the name of the path. An id that is no UUID names no session.
func sessionRefOf(rq *formats.Request) (formats.SessionRef, error) {
	id, err := uuid.Parse(rq.Params.Get(paramSession))
	if err != nil {
		return formats.SessionRef{}, uploadGone()
	}
	return formats.SessionRef{ID: id, Binding: rq.Params.Get(paramName)}, nil
}

// rangeOf is the Range header of a session: "0-<received-1>", and "0-0" for none.
func rangeOf(received int64) string {
	if received <= 0 {
		return "0-0"
	}
	return "0-" + strconv.FormatInt(received-1, 10)
}

// sessionLocation is the absolute URL a client continues the session at: Ollama parses it and sends the next request to it.
func sessionLocation(rq *formats.Request, name string, id uuid.UUID) string {
	return rq.Host.Links(rq).Path(apiRoot + "/" + name + "/" + wordBlobs + "/" + wordUploads + "/" + id.String())
}

// setSession sets the headers every answer about a session carries. Ollama reads Docker-Upload-Location first and Location after it,
// after the start and after every PATCH, so both name the session.
func setSession(w http.ResponseWriter, rq *formats.Request, name string, id uuid.UUID, received int64) {
	h := w.Header()
	loc := sessionLocation(rq, name, id)
	h.Set("Location", loc)
	h.Set("Docker-Upload-Location", loc)
	h.Set("Range", rangeOf(received))
	h.Set("Docker-Upload-UUID", id.String())
}

// blobCreated answers 201 for a stored blob, with its Location and its digest.
func blobCreated(w http.ResponseWriter, rq *formats.Request, name, digest string) error {
	h := w.Header()
	h.Set("Location", rq.Host.Links(rq).Path(apiRoot+"/"+name+"/"+wordBlobs+"/"+digest))
	h.Set("Docker-Content-Digest", digest)
	h.Set("Content-Length", "0")
	w.WriteHeader(http.StatusCreated)
	return nil
}

// blobDigest parses the digest of a blob upload.
func blobDigest(digest string) ([32]byte, error) {
	if digest == "" {
		return [32]byte{}, errDigestInvalid("The request names no digest: a blob is finished with ?digest=sha256:<hex>.")
	}
	sum, ok := ParseDigest(digest)
	if !ok {
		return [32]byte{}, errDigestInvalid(digestRule)
	}
	return sum, nil
}

// checkOwnership is the ownership rule of R-AUTHZ-018 asked before an upload, before a body is read: a blob is a write to the name. It
// claims nothing; the manifest push does. It is the first version of the name while the repository holds no live version of it.
func checkOwnership(ctx context.Context, rq *formats.Request, name, path string) error {
	live, _, err := rq.Host.Packages().Versions(ctx, rq.RepoRef(), name)
	if err != nil {
		return err
	}
	return rq.Host.CheckOwnership(ctx, rq,
		formats.Target{Package: name, Path: path, Actions: []formats.Action{formats.ActionDeploy}}, formats.OwnershipWrite{FirstVersion: len(live) == 0})
}

// mayDeploy is deploy and the ownership of the name decided on a path, deploy first, so that a caller a path grant refuses never learns
// that the name has an owner.
func mayDeploy(ctx context.Context, rq *formats.Request, name, path string) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: path, Actions: []formats.Action{formats.ActionDeploy}}); err != nil {
		return err
	}
	return checkOwnership(ctx, rq, name, path)
}

// handleUploadStart is POST <name>/blobs/uploads/: a mount (?mount=), the tensor path or a monolithic upload (?digest=), or a session.
func (f *Format) handleUploadStart(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, q := rq.Params.Get(paramName), rq.URL.Query()
	switch {
	case q.Has("mount"):
		return f.handleMount(ctx, rq, w, name, q.Get("mount"), q.Get("from"))
	case q.Has("digest") && bodyless(rq):
		return f.handleHeld(ctx, rq, w, name, q.Get("digest"))
	case q.Has("digest"):
		return f.handleMonolithic(ctx, rq, w, name, q.Get("digest"))
	}
	return f.startSession(ctx, rq, w, name)
}

// bodyless reports a request that carries no body: no length, or a length of zero. A body of unknown length (chunked) is a body.
func bodyless(rq *formats.Request) bool {
	return rq.ContentLength == 0 || rq.Body == nil || rq.Body == http.NoBody
}

// declaredLength is the blob's length the tensor path's POST announces in X-Content-Length, 0 when the request carries none. A value
// that is no decimal length is 400 BLOB_UPLOAD_INVALID.
func declaredLength(rq *formats.Request) (int64, error) {
	v := rq.Header.Get("X-Content-Length")
	if v == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return 0, uploadInvalid("X-Content-Length is the length of the blob in decimal.")
	}
	return n, nil
}

// startSession opens a session of the name and answers 202. A session has no blob yet: deploy and the ownership are decided on the
// name's document path. The length the request declares is the session's: a length above the session's bound is refused 413 before
// the session exists, and the session takes no byte beyond it (R-OLL-010, R-STOR-117).
func (f *Format) startSession(ctx context.Context, addr *formats.Request, w http.ResponseWriter, name string) error {
	declared, err := declaredLength(addr)
	if err != nil {
		return err
	}
	rq, err := writeRequest(ctx, addr)
	if err != nil {
		return err
	}
	if err := mayDeploy(ctx, rq, name, TagsPath(name)); err != nil {
		return err
	}
	sess, err := addr.Host.Uploads().Start(ctx, addr, rq.RepoRef(), name, declared)
	if err != nil {
		return err
	}
	setSession(w, addr, name, sess.ID, 0)
	w.Header().Set("Content-Length", "0")
	w.WriteHeader(http.StatusAccepted)
	return nil
}

// handleHeld is the tensor path's POST ?digest=<d> without a body (Q-OLL-7): 201 when the name already holds the blob and the caller may
// read it, nothing read; a session (202) otherwise, so that the answer tells a caller who may not read the name nothing about it.
// X-Content-Length declares the session's length (startSession). Through a virtual repository a blob the deploy
// target lacks is linked in from the member that holds it for the caller, as a mount from the virtual repository (R-OLL-015).
func (f *Format) handleHeld(ctx context.Context, addr *formats.Request, w http.ResponseWriter, name, digest string) error {
	if _, err := blobDigest(digest); err != nil {
		return err
	}
	rq, err := writeRequest(ctx, addr)
	if err != nil {
		return err
	}
	path := BlobPath(name, digest)
	if err := mayDeploy(ctx, rq, name, path); err != nil {
		return err
	}
	if rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: path, Actions: []formats.Action{formats.ActionRead}}) == nil {
		it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: path})
		if err != nil {
			return err
		}
		if found && !it.Folder {
			return blobCreated(w, addr, name, digest)
		}
	}
	if addr != rq {
		return f.linkBlob(ctx, addr, rq, w, name, path, digest)
	}
	return f.startSession(ctx, addr, w, name)
}

// linkBlob links the blob at path of the source repository into the request's target (201), or opens a session (202) when the source does
// not hold it for the caller: one answer, which says nothing about the source. The host's Link decides, as the caller, that the caller may
// read the source and that its item is a live file whose blob is served.
func (f *Format) linkBlob(ctx context.Context, addr, rq *formats.Request, w http.ResponseWriter, name, path, digest string) error {
	_, err := rq.Host.Ingest().Link(ctx, rq, formats.SourceRef{Repo: addr.Repo.Name, Path: path},
		formats.Commit{Path: formats.Path{Path: BlobPath(name, digest)}, MediaType: blobContentType})
	if err == nil {
		return blobCreated(w, addr, name, digest)
	}
	if errs.KindOf(err) == errs.NotFound {
		return f.startSession(ctx, addr, w, name)
	}
	return err
}

// handleMonolithic is POST ?digest=<d> with the whole blob as the body: one request through the upload pipeline (R-STOR-004), no
// session. A difference between the digest and the computed one is 400 DIGEST_INVALID and nothing is stored.
func (f *Format) handleMonolithic(ctx context.Context, addr *formats.Request, w http.ResponseWriter, name, digest string) error {
	sum, err := blobDigest(digest)
	if err != nil {
		return err
	}
	rq, err := writeRequest(ctx, addr)
	if err != nil {
		return err
	}
	path := BlobPath(name, digest)
	if err := mayDeploy(ctx, rq, name, path); err != nil {
		return err
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{MediaType: blobContentType, Length: rq.ContentLength})
	if err != nil {
		return ioError(err)
	}
	if string(sp.Digests().SHA256) != string(sum[:]) {
		return errDigestInvalid("The digest of the content differs from the digest the request names.")
	}
	if _, err := rq.Host.Ingest().Commit(ctx, rq, sp, formats.Commit{Path: formats.Path{Path: path}, MediaType: blobContentType}); err != nil {
		return err
	}
	return blobCreated(w, addr, name, digest)
}

// MountSource reads the `from` of a mount: the folded name of the addressed repository it names. The registry root checks a registry
// token's grant on it (Q-OCI-102) and handleMount links from it, so both read one source. ok is false for a `from` that is no name, such
// as the file path of a layer.
func MountSource(from string, repo qname.Repo) (source qname.Repo, name string, cache, ok bool) {
	if name, ok = FoldName(from); !ok {
		return qname.Repo{}, "", false, false
	}
	return repo, name, false, true
}

// handleMount is POST ?mount=<d>&from=<ns>/<model>. The blob is linked from the name `from` of the same repository through the host's
// Link, which decides, as the caller, that the caller may read the source and that it is a live file whose blob is served (201). A
// `from` that is no name (Ollama copies a layer's `from`, which can be a file path of the machine that created the model), a source that
// does not hold the blob, or one the caller may not read opens a session (202): one answer, which says nothing about the source. Through a
// virtual repository the source is the name in the virtual repository, resolved as a pull of it is, and the blob is linked into the
// deploy target.
func (f *Format) handleMount(ctx context.Context, addr *formats.Request, w http.ResponseWriter, name, digest, from string) error {
	if !ValidDigest(digest) {
		return errDigestInvalid(digestRule)
	}
	_, src, _, ok := MountSource(from, addr.Repo.Name)
	if !ok {
		return f.startSession(ctx, addr, w, name)
	}
	if src == name {
		return f.handleHeld(ctx, addr, w, name, digest)
	}
	rq, err := writeRequest(ctx, addr)
	if err != nil {
		return err
	}
	if err := mayDeploy(ctx, rq, name, BlobPath(name, digest)); err != nil {
		return err
	}
	return f.linkBlob(ctx, addr, rq, w, name, BlobPath(src, digest), digest)
}

// chunkStart reads the Content-Range of a chunk, "<start>-<end>" as Ollama writes it (no "bytes "). It returns the start, or -1 for a
// request without the header (the chunk goes to the end of what the session holds). A header that is not that form, ends before it
// starts, or does not match the Content-Length is 400 BLOB_UPLOAD_INVALID.
func chunkStart(rq *formats.Request) (int64, error) {
	v := rq.Header.Get("Content-Range")
	if v == "" {
		return -1, nil
	}
	bad := func() error {
		return uploadInvalid("Content-Range is <start>-<end> in decimal, and covers as many bytes as the body holds.")
	}
	a, b, ok := strings.Cut(v, "-")
	if !ok {
		return 0, bad()
	}
	start, err1 := strconv.ParseInt(a, 10, 64)
	end, err2 := strconv.ParseInt(b, 10, 64)
	if err1 != nil || err2 != nil || start < 0 || end < start || a != strconv.FormatInt(start, 10) || b != strconv.FormatInt(end, 10) {
		return 0, bad()
	}
	if n := rq.ContentLength; n >= 0 && end-start+1 != n {
		return 0, bad()
	}
	return start, nil
}

// outOfOrder renders the 416 of a chunk the session cannot take with the bytes received as Range and the session's Location. Any other
// error passes unchanged.
func outOfOrder(err error, rq *formats.Request, name string, id uuid.UUID, received int64) error {
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.RangeNotSatisfiable {
		return err
	}
	loc := sessionLocation(rq, name, id)
	return errs.E(e.Kind, e.Code, e.Detail, errs.WithCause(e),
		errs.WithHeader("Range", rangeOf(received)),
		errs.WithHeader("Location", loc),
		errs.WithHeader("Docker-Upload-Location", loc),
		errs.WithHeader("Docker-Upload-UUID", id.String()))
}

// handleUploadPatch is PATCH <session>: a part at the start its Content-Range names, which must be the length received (416 otherwise).
// X-Redirect-Uploads is ignored: Quader takes the bytes itself and never answers 307.
func (f *Format) handleUploadPatch(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if _, err := writeRequest(ctx, rq); err != nil {
		return err
	}
	ref, err := sessionRefOf(rq)
	if err != nil {
		return err
	}
	offset, err := chunkStart(rq)
	if err != nil {
		return err
	}
	received, err := rq.Host.Uploads().Append(ctx, rq, ref, offset, rq.Body)
	if err != nil {
		return outOfOrder(err, rq, ref.Binding, ref.ID, received)
	}
	setSession(w, rq, ref.Binding, ref.ID, received)
	w.Header().Set("Content-Length", "0")
	w.WriteHeader(http.StatusAccepted)
	return nil
}

// handleUploadPut is PUT <session>?digest=<d>, without a body as Ollama sends it or with the last bytes: it finishes the session and
// commits the blob as `<name>/_blobs/<digest>`. The query's etag, which Ollama adds, is ignored. A digest other than the computed one is
// 400 DIGEST_INVALID, and nothing is stored.
func (f *Format) handleUploadPut(ctx context.Context, addr *formats.Request, w http.ResponseWriter) error {
	rq, err := writeRequest(ctx, addr)
	if err != nil {
		return err
	}
	ref, err := sessionRefOf(rq)
	if err != nil {
		return err
	}
	digest := rq.URL.Query().Get("digest")
	sum, err := blobDigest(digest)
	if err != nil {
		return err
	}
	start, err := chunkStart(rq)
	if err != nil {
		return err
	}
	// The finish asks what the start asked, with the body still unread. A refusal is the answer for a session the caller may not
	// continue: 404 BLOB_UPLOAD_UNKNOWN, so that a session id tells a caller nothing about the name's owners or its grants.
	path := BlobPath(ref.Binding, digest)
	if err := mayDeploy(ctx, rq, ref.Binding, path); err != nil {
		if k := errs.KindOf(err); k == errs.Forbidden || k == errs.NotFound || k == errs.Unauthenticated {
			return uploadGone()
		}
		return err
	}
	if bodyless(rq) {
		start = -1
	}
	done, err := addr.Host.Uploads().Finalize(ctx, addr, ref, start, sum, rq.Body, formats.Commit{
		Path: formats.Path{Path: path}, MediaType: blobContentType,
	})
	if err != nil {
		return outOfOrder(err, addr, ref.Binding, ref.ID, done.Received)
	}
	return blobCreated(w, addr, ref.Binding, digest)
}
