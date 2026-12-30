package ollama

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Pulling and pushing manifests (R-OLL-003, R-OLL-004, R-OLL-009).

// blobContentType is the type a blob is stored and served with (R-OLL-003).
const blobContentType = "application/octet-stream"

// digestOf is "sha256:<hex>" of a stored item's digest.
func digestOf(sha256 []byte) string { return "sha256:" + hex.EncodeToString(sha256) }

// validatorWriter sets the validators of a stored item as the registry spells them when the status line goes out: the digest in
// Docker-Content-Digest and the ETag as "sha256:<hex>". contentType, when set, replaces the stored media type (a blob is octet-stream);
// location, when set, is the Location of a 200 (R-OLL-007). An error answer carries none of them.
type validatorWriter struct {
	http.ResponseWriter
	digest      string
	contentType string
	location    string
}

func (w validatorWriter) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified:
		h := w.Header()
		h.Set("Docker-Content-Digest", w.digest)
		h.Set("ETag", `"`+w.digest+`"`)
		if w.contentType != "" && code != http.StatusNotModified {
			h.Set("Content-Type", w.contentType)
		}
		if w.location != "" && code == http.StatusOK {
			h.Set("Location", w.location)
		}
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w validatorWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// storedValidators turns the entity tags of the request from the form the registry hands out ("sha256:<hex>") into the form the item
// store compares ("<hex>"), so that an If-None-Match of what a client was given answers 304.
func storedValidators(rq *formats.Request) *formats.Request {
	keys := []string{"If-None-Match", "If-Match", "If-Range"}
	hit := false
	for _, k := range keys {
		hit = hit || strings.Contains(rq.Header.Get(k), `"sha256:`)
	}
	if !hit {
		return rq
	}
	r2 := rq.Clone(rq.Context())
	for _, k := range keys {
		vs := r2.Header.Values(k)
		for i, v := range vs {
			vs[i] = strings.ReplaceAll(v, `"sha256:`, `"`)
		}
	}
	c := *rq
	c.Request = r2
	return &c
}

// serveStored serves the item at a canonical path of the request's repository, or answers missing() when it holds none.
func serveStored(ctx context.Context, rq *formats.Request, w http.ResponseWriter, path, contentType string, missing func() error) error {
	return serveStoredAt(ctx, rq, w, path, contentType, "", missing)
}

// serveStoredAt is serveStored whose 200 carries the Location, when one is given.
func serveStoredAt(ctx context.Context, rq *formats.Request, w http.ResponseWriter, path, contentType, location string, missing func() error) error {
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: path})
	if err != nil {
		return err
	}
	if !found || it.Folder || len(it.Digests.SHA256) != 32 {
		return missing()
	}
	vw := validatorWriter{ResponseWriter: w, digest: digestOf(it.Digests.SHA256), contentType: contentType, location: location}
	return rq.Host.Items().Serve(ctx, storedValidators(rq), vw, it, formats.ServeStored)
}

// serveTag serves the manifest a tag names in the request's repository, unless it embeds content the caller may not read (refuseEmbedded).
func serveTag(ctx context.Context, rq *formats.Request, w http.ResponseWriter, name, tag string) error {
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: TagPath(name, tag)})
	if err != nil {
		return err
	}
	if !found || it.Folder || len(it.Digests.SHA256) != 32 {
		return errManifestUnknown()
	}
	digest := digestOf(it.Digests.SHA256)
	if err := refuseEmbedded(ctx, rq, name, digest, func() ([]byte, string, error) {
		body, err := readItem(ctx, rq, it)
		return body, it.MediaType, err
	}); err != nil {
		return err
	}
	return rq.Host.Items().Serve(ctx, storedValidators(rq), validatorWriter{ResponseWriter: w, digest: digest}, it, formats.ServeStored)
}

// refuseEmbedded decides the GET of a tag whose manifest may carry the content of a blob it names for a caller who may not read the manifest
// by its digest, as one who reads metadata alone may not (R-OLL-003, formats/oci.md Q-OCI-47190): the refusal is the one the GET of the
// first embedded blob answers. read gives the manifest's bytes and type, and nothing is read for any other caller or for a HEAD. A manifest
// that cannot be read here is refused as its digest is.
func refuseEmbedded(ctx context.Context, rq *formats.Request, name, digest string, read func() ([]byte, string, error)) error {
	if rq.Method != http.MethodGet {
		return nil
	}
	byDigest := ManifestPath(name, digest)
	file := *rq
	file.Route = &formats.Route{Name: rq.Route.Name, Method: rq.Route.Method, Kind: formats.Download}
	may, err := rq.Host.PathsAllowed(ctx, &file, formats.ActionRead, []string{byDigest})
	if err != nil || len(may) == 1 && may[0] {
		return err
	}
	body, mediaType, err := read()
	if err != nil {
		return err
	}
	release, err := chargeParse(ctx, body)
	if err != nil {
		return err
	}
	defer release()
	paths := []string{byDigest}
	if m, err := Parse(body, mediaType); err == nil {
		paths = paths[:0]
		for _, d := range m.Embedded() {
			paths = append(paths, BlobPath(name, d))
		}
	}
	for _, p := range paths {
		if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: p, Actions: []formats.Action{formats.ActionRead}}); err != nil {
			return err
		}
	}
	return nil
}

// handleManifestGet is GET and HEAD of a manifest by tag or by digest (R-OLL-003): the stored bytes with their type, whatever Accept
// says, so that the digest Ollama computes of the body is the stored one. A tag or a digest outside the grammar names no manifest. A
// remote repository answers from its upstream (remote_handlers.go), a virtual one from its members (virtual.go).
func (f *Format) handleManifestGet(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.Repo.Class {
	case formats.Remote:
		return f.remoteManifestGet(ctx, rq, w)
	case formats.Virtual:
		return f.virtualManifestGet(ctx, rq, w)
	}
	name, ref := rq.Params.Get(paramName), rq.Params.Get(paramReference)
	var path, version string
	if strings.Contains(ref, ":") {
		if !ValidDigest(ref) {
			return errManifestUnknown()
		}
		path = ManifestPath(name, ref)
	} else {
		tag, ok := FoldTag(ref)
		if !ok {
			return errManifestUnknown()
		}
		version, path = tag, TagPath(name, tag)
	}
	target := formats.Target{Package: name, Version: version, Path: path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if version != "" {
		return serveTag(ctx, rq, w, name, version)
	}
	return serveStored(ctx, rq, w, path, "", errManifestUnknown)
}

// pushed is what a push of a manifest hands the storage hooks (R-OLL-009).
type pushed struct {
	name string
	// tag is the tag of a push by tag, "" for a push by digest.
	tag string
	m   *Manifest
	// contents are what the manifest brings with it, read before the commit.
	*contents
	// linked says the tag item is committed as a link to the stored manifest, which the hook checks again in the transaction.
	linked bool
	// replay says a backup's replay links the tag again (CommitEvent.Replay): nothing is claimed or published.
	replay bool
	// shadowSkipped says that the shadowing check asked nothing because the name held an own version; a commit that finds the push
	// to be the name's first own version then asks the client to retry (R-REPO-048).
	shadowSkipped bool
	shadow        formats.ShadowOutcome
	// again says that the tag named this very manifest when the push was checked: it gives the name nothing new.
	again bool
}

// tagCommit is the payload of the tag item, the lead of a push by tag; manifestCommit the payload of the manifest item, the companion of
// a push by tag or the lead of a push by digest.
type (
	tagCommit      struct{ *pushed }
	manifestCommit struct{ *pushed }
)

// manifestRef reads the reference of a push: a digest, or a tag folded to lower case. Outside the grammar it is the push's refusal.
func manifestRef(ref string) (tag string, byDigest bool, err error) {
	if strings.Contains(ref, ":") {
		if !ValidDigest(ref) {
			return "", true, errDigestInvalid(digestRule)
		}
		return "", true, nil
	}
	tag, ok := FoldTag(ref)
	if !ok {
		return "", false, errManifestInvalid("A tag is 1 to 80 letters, digits, _, . and -, starting with a letter, a digit or _.")
	}
	return tag, false, nil
}

// handleManifestPut is PUT of a model or a list by tag or by digest (R-OLL-009, R-OCI-013 items 1 and 3 to 8). The body is read once
// into the spool, read and checked against the repository outside any transaction; the hooks check the references again on rows held
// until the commit ends. A push by tag commits the tag item as the lead and the manifest item as its companion, or links the tag to the
// stored manifest; a push by digest has the manifest as the lead. Through a virtual repository the push is decided and committed on its
// deploy target (rq; addr is the request the client addressed, which the Location names), after the blobs the target lacks are linked in
// from the members (R-OLL-015).
func (f *Format) handleManifestPut(ctx context.Context, addr *formats.Request, w http.ResponseWriter) error {
	rq, err := writeRequest(ctx, addr)
	if err != nil {
		return err
	}
	name, ref := rq.Params.Get(paramName), rq.Params.Get(paramReference)
	tag, byDigest, err := manifestRef(ref)
	if err != nil {
		return err
	}
	mt, err := MediaTypeOf(rq.Header.Get("Content-Type"))
	if err != nil {
		return err
	}
	path := ManifestPath(name, ref)
	if !byDigest {
		path = TagPath(name, tag)
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	// deploy and the ownership of the name are decided before the body is read.
	target := formats.Target{Package: name, Version: tag, Path: path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	repo := rq.RepoRef()
	live, _, err := rq.Host.Packages().Versions(ctx, repo, name)
	if err != nil {
		return err
	}
	// A tag that exists is moved or pushed again, which is never a publish; a new tag and a manifest by digest add content.
	publish := true
	if !byDigest {
		if _, found, err := rq.Host.Items().Stat(ctx, repo, formats.Path{Path: path}); err != nil {
			return err
		} else if found {
			publish = false
		}
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: publish, FirstVersion: len(live) == 0}); err != nil {
		return err
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{MediaType: mt, MaxSize: MaxManifestBytes, Length: rq.ContentLength})
	if err != nil {
		return ioError(err)
	}
	data, err := readSpool(sp)
	if err != nil {
		return err
	}
	m, err := parseCharged(ctx, data, mt)
	if err != nil {
		return err
	}
	if byDigest && ref != m.Digest {
		return errDigestInvalid("The digest of the manifest is " + m.Digest + ", not the one in the request.")
	}
	c, err := readPushed(ctx, addr, rq, st, name, m)
	if err != nil {
		return err
	}
	defer c.release()
	if err := checkReferences(ctx, st, nil, repo.ID, name, c.refs); err != nil {
		return err
	}
	probed := tag
	if byDigest {
		probed = ref
	}
	own, again := formats.OwnVersions(live), false
	if own == 0 && len(live) > 0 {
		// The push of what a copy of the upstream's model brought stores nothing: it is no first version.
		it, found, err := rq.Host.Items().Stat(ctx, repo, formats.Path{Path: path})
		if err != nil {
			return err
		}
		if again = found && !it.Folder && bytes.Equal(it.Digests.SHA256, m.Sum[:]); again {
			own = len(live)
		}
	}
	skipped, shadow, err := shadowCheck(ctx, rq, name, probed, own)
	if err != nil {
		return err
	}
	p := &pushed{name: name, tag: tag, m: m, contents: c, shadowSkipped: skipped, shadow: shadow, again: again && !byDigest}
	if byDigest {
		var done formats.Committed
		done, err = rq.Host.Ingest().Commit(ctx, rq, sp, formats.Commit{Path: formats.Path{Path: path}, MediaType: m.MediaType, Payload: &manifestCommit{p}})
		if err == nil && done.Identical {
			err = f.recordStored(ctx, rq, st, p)
		}
	} else {
		err = f.commitTag(ctx, rq, st, sp, p)
	}
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Docker-Content-Digest", m.Digest)
	h.Set("Location", addr.Host.Links(addr).Path(apiRoot+"/"+name+"/manifests/"+m.Digest))
	h.Set("Content-Length", "0")
	w.WriteHeader(http.StatusCreated)
	return nil
}

// maxTagAttempts bounds the rounds of a push by tag that a concurrent push of the same tag disturbs.
const maxTagAttempts = 3

// commitTag commits the tag item of a push by tag. A new tag, or one that names the same digest, needs deploy; one that names another
// digest also overwrite (R-OLL-003). A concurrent push of the same tag can make the decision stale between the read and the commit; the
// item store then refuses the overwrite the decision did not cover, and the tag is read and decided again.
func (f *Format) commitTag(ctx context.Context, rq *formats.Request, st Store, sp formats.Spooled, p *pushed) error {
	repo, m := rq.RepoRef(), p.m
	tagPath, mPath := TagPath(p.name, p.tag), ManifestPath(p.name, m.Digest)
	// The tag of a manifest that is stored is linked to it, without a second copy.
	linkable := false
	if it, found, err := rq.Host.Items().Stat(ctx, repo, formats.Path{Path: mPath}); err != nil {
		return err
	} else if found && !it.Folder {
		if err := f.recordStored(ctx, rq, st, p); err != nil {
			return err
		}
		linkable = true
	}
	var last error
	for range maxTagAttempts {
		cur, found, err := rq.Host.Items().Stat(ctx, repo, formats.Path{Path: tagPath})
		if err != nil {
			return err
		}
		moving := found && !bytes.Equal(cur.Digests.SHA256, m.Sum[:])
		actions := []formats.Action{formats.ActionDeploy}
		if moving {
			actions = append(actions, formats.ActionOverwrite)
		}
		if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: p.name, Version: p.tag, Path: tagPath, Actions: actions}); err != nil {
			return err
		}
		if found && !moving && !linkable {
			// The tag names this digest already but the manifest item is gone: the identical tag commits nothing, so the manifest is
			// committed on its own, as a push by digest would, to make the tag pullable again.
			if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: p.name, Path: mPath, Actions: []formats.Action{formats.ActionDeploy}}); err != nil {
				return err
			}
			_, err := rq.Host.Ingest().Commit(ctx, rq, sp, formats.Commit{Path: formats.Path{Path: mPath}, MediaType: m.MediaType, Payload: &manifestCommit{p}})
			return err
		}
		c := formats.Commit{Path: formats.Path{Path: tagPath}, MediaType: m.MediaType, MayOverwrite: moving, Payload: &tagCommit{p}}
		if linkable {
			p.linked = true
			_, err = rq.Host.Ingest().Link(ctx, rq, formats.SourceRef{Repo: rq.Repo.Name, Path: mPath}, c)
			if errs.KindOf(err) == errs.NotFound {
				// The manifest went away meanwhile: commit it with the tag.
				linkable, p.linked, last = false, false, err
				continue
			}
		} else {
			if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: p.name, Path: mPath, Actions: []formats.Action{formats.ActionDeploy}}); err != nil {
				return err
			}
			c.Companions = []formats.Companion{{Spooled: sp, Path: formats.Path{Path: mPath}, MediaType: m.MediaType, Payload: &manifestCommit{p}}}
			_, err = rq.Host.Ingest().Commit(ctx, rq, sp, c)
		}
		if err == nil {
			return nil
		}
		if e, ok := errs.As(err); ok && e.Kind == errs.Forbidden && e.Code == errs.CodeForbidden && !moving {
			last = err
			continue
		}
		return err
	}
	return last
}

// recordStored writes the row of a stored manifest that has none, and those of a list's children (Q-OLL-80). A commit of the bytes that are
// stored changes no item and runs no hook, so the push of such a model answered 201 and left files no manifest names. Where every row is
// there, nothing is written.
func (f *Format) recordStored(ctx context.Context, rq *formats.Request, st Store, p *pushed) error {
	repo, path := rq.RepoRef(), ManifestPath(p.name, p.m.Digest)
	need := map[[32]byte]bool{p.m.Sum: true}
	for _, c := range p.children {
		need[c.Sum] = true
	}
	have, err := st.ManifestsAmong(ctx, nil, repo.ID, p.name, slices.Collect(maps.Keys(need)))
	if err != nil || len(have) == len(need) {
		return err
	}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: p.name, Path: path, Actions: []formats.Action{formats.ActionDeploy}}); err != nil {
		return err
	}
	return rq.Host.Write(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		if err := f.commitManifestItem(ctx, tx, formats.CommitEvent{
			Origin: formats.OriginUpload, Repo: repo, Path: formats.Path{Path: path}, Actor: rq.Subject.ID, Packages: w, Data: st,
		}, p); err != nil {
			return err
		}
		live, err := st.ExistingItems(ctx, tx, repo.ID, []string{path})
		if err == nil && len(live) == 0 {
			err = errs.E(errs.Unavailable, errs.CodeUnavailable, "The manifest was removed while this push ran; try again.", errs.WithRetryAfter(time.Second))
		}
		return err
	})
}

// manifestReader reads a small file of the request's repository; found is false for one that is not there or larger than a manifest.
func manifestReader(rq *formats.Request) fileReader {
	return func(ctx context.Context, path string) ([]byte, bool, error) {
		it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: path})
		if err != nil || !found || it.Folder || it.Size > MaxManifestBytes {
			return nil, false, err
		}
		body, err := readItem(ctx, rq, it)
		return body, true, err
	}
}

// readPushed reads what the manifest of a push brings with it, each model of a list once. Through a virtual repository the deploy target first
// takes from the members what it lacks of what the manifest names, then of what the models of a list name.
func readPushed(ctx context.Context, addr, rq *formats.Request, st Store, name string, m *Manifest) (*contents, error) {
	virtual := addr.Repo.Class == formats.Virtual
	if virtual {
		named, err := namedBy(m)
		if err == nil {
			err = linkFromMembers(ctx, addr, rq, st, name, named.list)
		}
		if err != nil {
			return nil, err
		}
	}
	c, err := readContents(ctx, name, m, pushBounds, manifestReader(rq))
	if err != nil {
		return nil, err
	}
	if virtual && m.IsList() {
		if err := linkFromMembers(ctx, addr, rq, st, name, c.refs); err != nil {
			c.release()
			return nil, err
		}
	}
	return c, nil
}

func readItem(ctx context.Context, rq *formats.Request, it formats.Item) ([]byte, error) {
	r, err := rq.Host.Items().Open(ctx, it)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return untrusted.ReadAll(r, MaxManifestBytes)
}

// shadowCheck is the shadowing check of the first own version of a name (R-REPO-048), with no transaction open. No registry lists a name's
// tags, so a remote member is asked for the tag or the digest the push names (ref) and, while that is not served, for `latest`
// (Q-OLL-51), whose round at the preset `ollama` also reads the model's tags page (Q-OLL-69): the name is served when any of them serves
// it. A check that a holder of manage passes on a served or undetermined name decides. skipped says that the repository held an own
// version, so nothing was asked.
func shadowCheck(ctx context.Context, rq *formats.Request, name, ref string, own int) (skipped bool, out formats.ShadowOutcome, err error) {
	if own > 0 {
		return true, formats.ShadowOutcome{}, nil
	}
	refs := []string{ref}
	if ref != lookedUpTag {
		refs = append(refs, lookedUpTag)
	}
	for _, r := range refs {
		out, err = rq.Host.Resolver().ShadowCheck(withShadowRef(ctx, r), rq, name)
		if err != nil {
			return false, formats.ShadowOutcome{}, err
		}
		if !out.Proceed {
			if out.Refusal != nil {
				return false, out, out.Refusal
			}
			return false, out, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
				"Whether the model is served by a remote repository could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
		}
		if out.Undetermined || len(out.Shadowed) > 0 {
			break
		}
	}
	return false, out, nil
}

// readSpool reads the spooled body, which the spool bounded at the manifest limit.
func readSpool(sp formats.Spooled) ([]byte, error) {
	r, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	data, err := untrusted.ReadAll(r, MaxManifestBytes+1)
	if err != nil {
		if untrusted.IsTooLarge(err) {
			return nil, tooLarge(errs.WithCause(err))
		}
		return nil, err
	}
	return data, nil
}

// ioError classifies what a read of the body returned that is no refusal of the content: a cancelled or expired request is a failure
// to retry, a body shorter than its length a bad request.
func ioError(err error) error {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the push was complete.", errs.WithCause(err))
	case errors.Is(err, io.ErrUnexpectedEOF):
		return errManifestInvalid("The body ended before its declared length.")
	}
	return err
}
