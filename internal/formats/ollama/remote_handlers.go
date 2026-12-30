package ollama

import (
	"cmp"
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// What a client sees of a remote repository (R-OLL-012, R-OLL-013). The routes are the local class's; handleManifestGet and
// handleBlobGet hand a request addressed to a remote repository to these. A manifest by tag is a metadata document of the engine, a
// manifest by digest and a blob are artifacts it fills once.

// missing turns what the engine answers for an upstream that does not have the resource into the registry's code for it, and keeps the
// headers the engine put on the refusal (Cache-Status).
func missing(err error, mk func() error) error {
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.NotFound {
		return err
	}
	out := mk()
	if oe, ok := errs.As(out); ok && len(e.Headers) > 0 {
		if oe.Headers == nil {
			oe.Headers = map[string]string{}
		}
		for k, v := range e.Headers {
			oe.Headers[k] = v
		}
	}
	return out
}

// gateRemote decides a read of a remote repository: the decision point on the target, then the repository's delivery rules (R-CUR-004).
func gateRemote(ctx context.Context, rq *formats.Request, target formats.Target, delivered func() error) error {
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	return delivered()
}

// remoteManifestGet is GET and HEAD of a manifest of a remote repository (R-OLL-012): a tag is the stored metadata document, fresh for
// the metadata period and revalidated by a GET; a digest is content, filled once and verified against the digest.
func (f *Format) remoteManifestGet(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, ref := rq.Params.Get(paramName), rq.Params.Get(paramReference)
	ctx = withSpelling(ctx, rq)
	read := []formats.Action{formats.ActionRead}
	if strings.Contains(ref, ":") {
		if !ValidDigest(ref) {
			return errManifestUnknown()
		}
		path := ManifestPath(name, ref)
		delivered := func() error { return digestUndelivered(ctx, rq, name, ref, rules.KindArtifact) }
		if err := gateRemote(ctx, rq, formats.Target{Package: name, Path: path, Actions: read}, delivered); err != nil {
			return err
		}
		vw := validatorWriter{ResponseWriter: w, digest: ref}
		if err := rq.Host.Remote().Artifact(ctx, storedValidators(rq), formats.Path{Path: path}, formats.Digests{}, vw); err != nil {
			return missing(err, errManifestUnknown)
		}
		return nil
	}
	tag, ok := FoldTag(ref)
	if !ok {
		return errManifestUnknown()
	}
	path := TagPath(name, tag)
	delivered := func() error { return formats.Undelivered(rq, name, tag, rules.KindDocument) }
	if err := gateRemote(ctx, rq, formats.Target{Package: name, Version: tag, Path: path, Actions: read}, delivered); err != nil {
		return err
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: path}, "")
	if err != nil {
		return missing(err, errManifestUnknown)
	}
	if doc.Status.Negative {
		return missing(errs.E(errs.NotFound, errs.CodeNotFound, "", errs.WithHeader("Cache-Status", doc.Status.Header)), errManifestUnknown)
	}
	body, err := doc.Bytes(ctx)
	if err != nil {
		return err
	}
	if err := refuseEmbedded(ctx, rq, name, DigestText(doc.Digest), func() ([]byte, string, error) {
		return body, cmp.Or(doc.MediaType, documentType(body)), nil
	}); err != nil {
		return err
	}
	recordTagFetch(ctx, rq, name, doc.Digest)
	if err := writeStoredDocument(rq, w, doc, body); err != nil {
		return err
	}
	probeTag(ctx, rq, name, tag, doc.Digest, body, doc.MediaType)
	return nil
}

// digestUndelivered decides a manifest by digest under the delivery rules (R-CUR-004): delivered while the name is; where the rules narrow
// the name's tags, only while a held tag the rules deliver names the manifest itself or as a list's child, since a digest is no version.
func digestUndelivered(ctx context.Context, rq *formats.Request, name, ref string, kind rules.RefusalKind) error {
	set := formats.Delivery(rq)
	if set == nil {
		return nil
	}
	if err := formats.Undelivered(rq, name, "", kind); err != nil || !set.NarrowsVersions(name) {
		return err
	}
	sum, _ := ParseDigest(ref)
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	held, err := st.HeldTags(ctx, rq.RepoRef().ID, name, maxHeld)
	if err != nil {
		return err
	}
	for _, h := range held {
		if !set.Decide(name, h.Tag).Delivered {
			continue
		}
		if h.Digest == sum {
			return nil
		}
		refs, err := st.References(ctx, nil, rq.RepoRef().ID, name, h.Digest)
		if err != nil {
			return err
		}
		for _, r := range refs {
			if r.Target == sum && r.Kind == rows.KindChild {
				return nil
			}
		}
	}
	return formats.RefusalOf(rq, set, name, ref, set.EmptyReason(name), kind)
}

// recordTagFetch counts the GET of a tag as a download of the tag (R-API-079): the tag's document is a metadata entry and no item, so the
// download is counted on the item that holds the same manifest under its digest, which the fill entered beside the tag. A HEAD and a 304
// are no downloads (R-STOR-015).
func recordTagFetch(ctx context.Context, rq *formats.Request, name string, digest [32]byte) {
	d := DigestText(digest)
	if rq.Method != http.MethodGet || matchesETag(rq.Header.Get("If-None-Match"), d) {
		return
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: ManifestPath(name, d)})
	if err != nil || !found {
		return
	}
	rq.Host.Items().RecordDownload(ctx, rq, it)
}

// writeStoredDocument answers with a stored manifest as it is stored: its bytes and the type the fill stored (Q-OLL-12), the digest and
// the entity tag the registry hands out, and the engine's Cache-Status. A conditional request that matches is answered 304.
func writeStoredDocument(rq *formats.Request, w http.ResponseWriter, doc *formats.RemoteDocument, body []byte) error {
	d := DigestText(doc.Digest)
	mt := doc.MediaType
	if mt != TypeModel && mt != TypeList {
		mt = documentType(body)
	}
	h := w.Header()
	h.Set("Content-Type", mt)
	h.Set("Docker-Content-Digest", d)
	h.Set("ETag", `"`+d+`"`)
	h.Set("Cache-Control", "no-cache")
	if doc.Status.Header != "" {
		h.Set("Cache-Status", doc.Status.Header)
	}
	if matchesETag(rq.Header.Get("If-None-Match"), d) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err := w.Write(body)
	return err
}

// matchesETag reports whether an If-None-Match value names the digest as the registry hands it out, or is the wildcard.
func matchesETag(header, d string) bool {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimPrefix(strings.TrimSpace(part), "W/")
		if part == "*" || strings.Trim(part, `"`) == d {
			return true
		}
	}
	return false
}

// remoteBlobGet is GET and HEAD of a blob of a remote repository (R-OLL-013): filled once under the engine's flight through the
// upstream's redirects, verified against its digest, served with ranges and conditional requests from the stored item, with the
// discovery's Location on the bound host as a local blob has it (R-OLL-007). A blob names no tag: it is delivered while the name is.
func (f *Format) remoteBlobGet(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, digest := rq.Params.Get(paramName), rq.Params.Get(paramDigest)
	if !ValidDigest(digest) {
		return errBlobUnknown()
	}
	ctx = withSpelling(ctx, rq)
	path := BlobPath(name, digest)
	delivered := func() error { return formats.Undelivered(rq, name, "", rules.KindArtifact) }
	if err := gateRemote(ctx, rq, formats.Target{Package: name, Path: path, Actions: []formats.Action{formats.ActionRead}}, delivered); err != nil {
		return err
	}
	location, err := discoveryLocation(rq)
	if err != nil {
		return err
	}
	vw := validatorWriter{ResponseWriter: w, digest: digest, contentType: blobContentType, location: location}
	if err := rq.Host.Remote().Artifact(ctx, storedValidators(rq), formats.Path{Path: path}, formats.Digests{}, vw); err != nil {
		return missing(err, errBlobUnknown)
	}
	return nil
}
