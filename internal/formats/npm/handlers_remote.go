package npm

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/document"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/npm/remote"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The documents of remote and virtual repositories (R-NPM-024, R-NPM-025, R-NPM-027,
// R-NPM-030, flows F3 and F4). Both are served from one full document: the stored
// document of the upstream, or the merge of the members' documents. The abbreviated
// document, the single-version document and the dist-tags are derived from it, and the
// tarball addresses are rewritten onto the repository that serves the response, after
// the merged-metadata cache, from the request's base URL (R-REPO-043).

// form is the form of a document a request asks for.
type form string

const (
	formFull        form = "full"
	formAbbreviated form = "abbreviated"
	formVersion     form = "version"
	formTags        form = "tags"
)

// fullSource is the full document a response is derived from, with what identifies its
// content (the validator and the cache key of a rendition are functions of it).
type fullSource struct {
	form form
	// ref is the version number or the dist-tag of a single-version request.
	ref string
	// kind is "remote", "cache" (the cache view) or "virtual"; it is part of the key, so
	// the same package served by different roads never shares a validator.
	kind string
	// servingKey is the key the links name: the repository's, or <key>~cache.
	servingKey qname.Repo
	repoID     int64
	// content is hex of what the document is a function of: the digest of the stored
	// document, or the fingerprint of the merge.
	content string
	bytes   func(ctx context.Context) ([]byte, error)
	// status is the Cache-Status of the response, "" for none.
	status string
	// rev is the synthetic _rev of a merged document.
	rev string
	// wikiFp and wikiOf are the answer of the wiki check for the README (R-AUTHZ-034, Q-NPM-87): the fingerprint joins the variant
	// of a full document, so the key and the validator tell the callers apart, and wikiOf says whether the member that supplied the
	// README ("" for a document that is not merged) may be read. A source without wikiOf leaves the README out.
	wikiFp string
	wikiOf func(supplier string) bool
	// external are the generic remotes that serve the tarball URL dependencies of a virtual repository's document (R-NPM-034); their
	// fingerprint is part of content.
	external []externalRemote
}

// serveFull answers a request for a form of the document of a package from its full
// document: validator first (a match is a 304 without a read of the document), then the
// replica's rendition cache, then a rendering. The inputs of the validator and of the
// key are the same and hold nothing that is per replica (R-NPM-013).
func (f *Format) serveFull(ctx context.Context, rq *formats.Request, w http.ResponseWriter, n name.Name, src fullSource) error {
	rep := f.replicaOf(rq.Host)
	if src.form == formTags {
		return f.serveTags(ctx, w, rq, n, src)
	}
	links := rq.Host.Links(rq)
	variant := src.kind + "/" + string(src.form)
	contentType := "application/json"
	if src.form == formAbbreviated {
		contentType = document.Abbreviated.ContentType()
	}
	if src.form == formVersion {
		variant += "/" + src.ref
	}
	if src.form == formFull || src.form == formVersion {
		variant += "#wiki=" + src.wikiFp // the README is wiki content: the answer is part of the key and of the validator
	}
	if rq.Repo.Class == formats.Virtual && src.form != formAbbreviated {
		variant += uploadersPart(rq) // who published a local member's version is told to some callers only (Q-NPM-1830)
	}
	settings := fmt.Sprintf("%d/%t/%s", rq.Repo.Serving, rep.cfg.AbbreviatedTime, src.content)
	// The key and the validator name what filters the document: the endpoint's exposure and a remote's delivery rules (R-NPM-049,
	// R-CUR-003), so a change of either is never answered with a rendition filtered by the old ones.
	filter := formats.DocumentFingerprint(rq)
	inputs := document.Inputs{
		Repo: src.repoID, Variant: variant, BaseURL: links.Base(), Endpoint: rq.Endpoint.Name,
		Exposure: filter, Settings: settings,
	}
	etag := inputs.ETag()
	maxAge := int64(rep.cfg.DocumentMaxAge / time.Second)
	h := w.Header()
	head := func() {
		h.Set("ETag", etag)
		h.Set("Vary", "Accept, Accept-Encoding")
		h.Set("Cache-Control", "private, max-age="+strconv.FormatInt(maxAge, 10)+", must-revalidate")
		if src.status != "" {
			h.Set("Cache-Status", src.status)
		}
	}
	if document.IfNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		head()
		w.WriteHeader(http.StatusNotModified)
		return nil
	}

	gzip := document.AcceptsGzip(rq.Header.Get("Accept-Encoding"))
	key := formats.RenditionKey{
		Repo: rq.RepoRef(), Package: n.String(), Variant: variant, Encoding: encodingOf(gzip), BaseURL: links.Base(),
		Endpoint: rq.Endpoint.Name, Exposure: filter, Settings: settings, RenderVersion: document.RenderVersion,
	}
	entry, hit := rq.Host.Renditions().Get(key)
	if !hit && gzip {
		if plain, ok := rq.Host.Renditions().Get(withEncoding(key, false)); ok && len(plain) >= modifiedBytes {
			entry, hit = append(append([]byte(nil), plain[:modifiedBytes]...), document.Gzip(plain[modifiedBytes:])...), true
			rq.Host.Renditions().Put(key, entry)
		}
	}
	if !hit {
		full, err := src.bytes(ctx)
		if err != nil {
			return err
		}
		if int64(len(full)) > MaxDocumentBytes {
			return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The package document is larger than the limit of documents held in memory.",
				errs.WithBound(errs.BoundUpstreamDocumentBytes, MaxDocumentBytes, int64(len(full))))
		}
		prefix := remote.TarballPrefix(links.Registry(src.servingKey), n.String())
		p, err := f.exposedDocument(ctx, rq, n, full, prefix, src.rev)
		if err != nil {
			return err
		}
		rewriteExternal(p, strings.TrimSuffix(links.Registry(src.servingKey), "/")+"/", src.external)
		supplier := takeReadmeMember(p)
		if src.wikiOf == nil || !src.wikiOf(supplier) {
			dropReadme(p)
		}
		var body []byte
		switch src.form {
		case formFull:
			body, err = p.Full(n.String(), prefix, src.rev)
		case formAbbreviated:
			body, err = p.Abbreviated(n.String(), prefix, rep.cfg.AbbreviatedTime)
		default:
			var ok bool
			if body, ok, err = p.Version(n.String(), prefix, src.ref); err == nil && !ok {
				return notFound()
			}
		}
		if err != nil {
			return err
		}
		plain := stampOrNone(p.Modified(), body)
		rq.Host.Renditions().Put(withEncoding(key, false), plain)
		entry = plain
		if gzip {
			entry = stampOrNone(p.Modified(), document.Gzip(body))
			rq.Host.Renditions().Put(key, entry)
		}
	}
	if len(entry) < modifiedBytes {
		return errs.E(errs.Internal, errs.CodeInternal, "A cached rendition is shorter than its stamp.")
	}
	head()
	if nano := int64(binary.BigEndian.Uint64(entry)); nano != 0 { //nolint:gosec // written by stampOrNone
		h.Set("Last-Modified", time.Unix(0, nano).UTC().Format(http.TimeFormat))
	}
	body := entry[modifiedBytes:]
	h.Set("Content-Type", contentType)
	if gzip {
		h.Set("Content-Encoding", "gzip")
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err := w.Write(body)
	return err
}

// stampOrNone is stamp for a document that may have no time.modified: the stamp is then 0
// and no Last-Modified is sent.
func stampOrNone(modified time.Time, body []byte) []byte {
	if modified.IsZero() {
		out := make([]byte, modifiedBytes+len(body))
		copy(out[modifiedBytes:], body)
		return out
	}
	return stamp(modified, body)
}

// serveTags answers the dist-tags of a package from its full document. Like the tags of
// a local repository they are no resource a validator is made for (R-NPM-016).
func (f *Format) serveTags(ctx context.Context, w http.ResponseWriter, rq *formats.Request, n name.Name, src fullSource) error {
	full, err := src.bytes(ctx)
	if err != nil {
		return err
	}
	if viewOf(rq) != nil || rulesViewOf(rq) != nil {
		// The tags are read from the filtered document, because only that one knows where
		// latest moved (R-NPM-048, R-NPM-049).
		p, err := f.exposedDocument(ctx, rq, n, full, "", "")
		if err != nil {
			return err
		}
		if full, err = p.Full(n.String(), "", ""); err != nil {
			return err
		}
	}
	tags, err := remote.TagsOf(full)
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Cache-Control", "private, no-cache")
	if src.status != "" {
		h.Set("Cache-Status", src.status)
	}
	return writeJSON(w, http.StatusOK, tags)
}

// remoteSource reads the stored document of a remote repository through the engine
// (R-REPO-025): fresh, refreshed, stale, or the last one stored of a package the upstream
// deleted (R-REPO-029). A negative entry is the 404 of an unknown package. With
// serveRemovedVersions (the default, Q-REPO-494) the versions the upstream no longer lists
// that the repository holds stay in it: they are read with every request, and what they add
// is part of the content, so the validator changes with them. With the switch false the
// document is the upstream's, and a deleted package's is missing (R-NPM-026).
func (f *Format) remoteSource(ctx context.Context, rq *formats.Request, n name.Name, fm form, ref string) (fullSource, error) {
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: n.String()}, documentVariant)
	if err != nil {
		return fullSource{}, err
	}
	if doc.Status.Negative {
		return fullSource{}, errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.", errs.WithHeader("Cache-Status", doc.Status.Header))
	}
	var held []remote.Held
	heldFp := ""
	if settingsOf(rq.Repo.Config).ServeRemovedVersions {
		if held, heldFp, err = heldOf(ctx, rq.Host, rq.RepoRef().ID, n.String()); err != nil {
			return fullSource{}, err
		}
	} else if !doc.GoneAt.IsZero() {
		// A repository that refuses removed versions answers the document of a package the upstream deleted as missing, its
		// stored copy included (R-NPM-026).
		return fullSource{}, errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.", errs.WithHeader("Cache-Status", doc.Status.Header))
	}
	src := fullSource{
		form: fm, ref: ref, kind: "remote", servingKey: rq.Repo.Name, repoID: rq.RepoRef().ID,
		content: hex.EncodeToString(doc.Digest[:]) + heldFp, bytes: withHeldBytes(doc.Bytes, held), status: doc.Status.Header,
	}
	if rq.CacheView {
		src.kind, src.servingKey = "cache", rq.Repo.Name
		src.servingKey.Key += "~cache"
	}
	readable := wikiReadableOf(ctx, rq, n)
	src.wikiFp, src.wikiOf = wikiBit(readable), func(string) bool { return readable }
	return src, nil
}

// heldOf reads the versions of a package that a remote repository holds although the upstream's document no longer lists them
// (R-NPM-026, Q-REPO-494), and a fingerprint of what they add to the document: "" when there are none, else "+" and the hex of
// their digest.
func heldOf(ctx context.Context, h formats.Host, repoID int64, pkg string) ([]remote.Held, string, error) {
	st, err := storeOf(h.FormatData(ID))
	if err != nil {
		return nil, "", err
	}
	rs, err := st.HeldRemoved(ctx, repoID, pkg)
	if err != nil || len(rs) == 0 {
		return nil, "", err
	}
	sum := sha256.New()
	out := make([]remote.Held, len(rs))
	for i, r := range rs {
		out[i] = remote.Held{Version: r.Version, Manifest: r.Manifest, Integrity: r.Integrity, Shasum: r.Shasum, Published: r.Published}
		for _, s := range []string{r.Version, r.Manifest, r.Integrity, r.Shasum, r.Published} {
			_ = binary.Write(sum, binary.BigEndian, uint64(len(s)))
			sum.Write([]byte(s))
		}
	}
	return out, "+" + hex.EncodeToString(sum.Sum(nil)), nil
}

// withHeldBytes reads a stored document with the held versions it does not list (remote.WithHeld).
func withHeldBytes(read func(context.Context) ([]byte, error), held []remote.Held) func(context.Context) ([]byte, error) {
	if len(held) == 0 {
		return read
	}
	return func(ctx context.Context) ([]byte, error) {
		b, err := read(ctx)
		if err != nil {
			return nil, err
		}
		return remote.WithHeld(b, held)
	}
}

// remoteDocument serves a form of the package document of a remote repository.
func (f *Format) remoteDocument(ctx context.Context, rq *formats.Request, w http.ResponseWriter, n name.Name, fm form, ref string) error {
	if err := rq.Host.Authorize(ctx, rq, documentTarget(n, "", formats.ActionRead)); err != nil {
		return err
	}
	if version, ok := canonicalVersion(ref); ok && fm == formVersion && hiddenVersion(rq, n, version) == nil {
		// The single-version document of a version the rules refuse answers their refusal before the stored document is read or
		// the upstream asked (R-NPM-049, R-CUR-003 point 1); a version the endpoint hides stays the filter's 404.
		if err := formats.Undelivered(rq, n.String(), version, rules.KindDocument); err != nil {
			return err
		}
	}
	src, err := f.remoteSource(ctx, rq, n, fm, ref)
	if err != nil {
		return err
	}
	if err := f.serveFull(ctx, rq, w, n, src); err != nil {
		return err
	}
	if fm == formVersion {
		f.probeVersion(ctx, rq, n, ref, src)
	}
	return nil
}

// probeVersion tells the host of a probe (repositories-and-proxy.md R-REPO-065, Q-NPM-89): the version document of a remote names
// exactly one version, by its number or a dist-tag, and fetches none of its content, the tarball. A dist-tag is read from the stored
// document the answer was cut from; a version the endpoint hides is no probe.
func (f *Format) probeVersion(ctx context.Context, rq *formats.Request, n name.Name, ref string, src fullSource) {
	version, ok := canonicalVersion(ref)
	if !ok {
		full, err := src.bytes(ctx)
		if err != nil {
			return
		}
		tags, err := remote.TagsOf(full)
		if err != nil {
			return
		}
		if version, ok = canonicalVersion(tags[ref]); !ok {
			return
		}
	}
	if hiddenVersion(rq, n, version) != nil {
		return
	}
	if formats.Undelivered(rq, n.String(), version, rules.KindDocument) != nil {
		// A dist-tag of the stored document that names a version the rules refuse: the filtered document moved it, so the version is
		// not the one served, and a version that is not delivered is no probe (R-NPM-049).
		return
	}
	rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: n.String(), Version: version, Files: []formats.Path{{Path: TarballPath(n, version)}}})
}

// remoteTarball serves a tarball of a remote repository: the cached item, or one fetch
// under the collapsing protocol, verified against the digests the document announced,
// after the format's gate applied the marks and revalidated a stale document
// (R-NPM-025, R-NPM-026).
func (f *Format) remoteTarball(ctx context.Context, rq *formats.Request, w http.ResponseWriter, n name.Name, version string) error {
	if err := rq.Host.Authorize(ctx, rq, tarballTarget(n, version, formats.ActionRead)); err != nil {
		return err
	}
	if err := hiddenVersion(rq, n, version); err != nil {
		return err
	}
	path := formats.Path{Path: TarballPath(n, version)}
	if err := rq.Host.Remote().Artifact(ctx, rq, path, formats.Digests{}, immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead {
		// A HEAD of the tarball names the version's one file and fetches none of it: a probe (R-REPO-065, Q-NPM-89).
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: n.String(), Version: version, Files: []formats.Path{path}})
	}
	return nil
}

// nonLocalDocument serves the package document of a remote or virtual repository in the
// form the Accept header negotiates; ?write=true on a virtual repository reads the
// deployment target (R-NPM-029), and on a remote repository changes nothing: there is
// nothing to write to.
func (f *Format) nonLocalDocument(ctx context.Context, rq *formats.Request, w http.ResponseWriter, n name.Name) error {
	if rq.Repo.Class == formats.Virtual && rq.URL.Query().Get("write") == "true" {
		if rq.Endpoint.Rules {
			return readOnly(ctx, rq, n.String())
		}
		return f.virtualWriteDocument(ctx, rq, w, n)
	}
	fm := formFull
	if document.Negotiate(rq.Header.Get("Accept")) == document.Abbreviated {
		fm = formAbbreviated
	}
	return f.nonLocalDocumentOf(ctx, rq, w, n, fm, "")
}

// nonLocalDocumentOf serves one form of the package document by the class.
func (f *Format) nonLocalDocumentOf(ctx context.Context, rq *formats.Request, w http.ResponseWriter, n name.Name, fm form, ref string) error {
	if rq.Repo.Class == formats.Virtual {
		return f.virtualDocument(ctx, rq, w, n, fm, ref)
	}
	return f.remoteDocument(ctx, rq, w, n, fm, ref)
}

// exposedDocument parses a full document for a response. On an endpoint with exposure
// rules, or of a remote repository with delivery rules, it is rewritten for the serving
// repository, filtered to what the endpoint exposes of it and what the rules deliver
// (versions, time, tags, latest among what is left, R-NPM-048, R-NPM-049, H-295) and
// parsed again. Nothing exposed is the 404 of a missing package; nothing delivered of
// what the endpoint exposes is the refusal of R-CUR-004. The endpoint filters first, so
// a package it hides stays a 404 whatever the rules say. Before either, the names a
// caller is not told leave a merged document (readablePublishers).
func (f *Format) exposedDocument(ctx context.Context, rq *formats.Request, n name.Name, full []byte, prefix, rev string) (*remote.Parsed, error) {
	p, err := remote.Parse(full)
	if err != nil {
		return nil, err
	}
	if err := readablePublishers(rq, p); err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	view, delivery := viewOf(rq), rulesViewOf(rq)
	if view == nil && delivery == nil {
		return p, nil
	}
	doc, err := p.Full(n.String(), prefix, rev)
	if err != nil {
		return nil, err
	}
	path := formats.Path{Path: n.String()}
	if view != nil {
		if doc, err = f.exposure.filterDocument(ctx, path, doc, view); err != nil {
			return nil, err
		}
	}
	if delivery != nil {
		if err := formats.Undelivered(rq, n.String(), "", rules.KindDocument); err != nil {
			return nil, err
		}
		filtered, err := f.exposure.filterDocument(ctx, path, doc, delivery)
		if errs.KindOf(err) == errs.NotFound {
			// The package is delivered, yet none of its versions is: a version rule allows one the upstream does not hold.
			return nil, noDeliveredVersion(rq, n.String())
		}
		if err != nil {
			return nil, err
		}
		doc = filtered
	}
	return remote.Parse(doc)
}

// hiddenVersion is the 404 of a version the endpoint does not expose, decided before
// any lookup or fetch (R-NPM-048, R-EP-013): a tarball is served exactly when a
// filtered document lists its version.
func hiddenVersion(rq *formats.Request, n name.Name, version string) error {
	if view := viewOf(rq); view != nil && !view.Version(n.String(), version) {
		return notFound()
	}
	return nil
}
