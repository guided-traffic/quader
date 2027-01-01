package oci

import (
	"bytes"
	"cmp"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// Pulling and pushing manifests (R-OCI-009, R-OCI-013, R-OCI-014). Both handlers serve the local class; the remote and the virtual
// class join with their adapters, which answer through the same routes.

func errDigestInvalid(detail string) error {
	return errs.E(errs.Invalid, errs.CodeOCIDigestInvalid, detail)
}

func errTagInvalid() error {
	return errs.E(errs.Invalid, errs.CodeOCITagInvalid, "A tag matches [a-zA-Z0-9_][a-zA-Z0-9._-]{0,127}.")
}

func errUnsupported(detail string) error {
	return errs.E(errs.Invalid, errs.CodeOCIUnsupported, detail)
}

// storeOf is the data port of the format as the host binds it.
func storeOf(h formats.Host) (Store, error) { return portOf(h.FormatData(ID)) }

// parseLimits are the limits a manifest is read under (R-OCI-020): the defaults of untrusted content, tightened by the descriptor of
// the format (nesting, values) and bounded by the document size.
func (f *Format) parseLimits() untrusted.Limits {
	return untrusted.DefaultLimits().Tighten(f.Descriptor().Limits).Tighten(untrusted.Limits{DocumentBytes: MaxDocumentBytes})
}

// chargeParse charges the parse of a manifest to the request's memory guard, by the values it holds (workmem.JSONCost, Q-ARCH-1080): the
// parse builds a node for each. release is called when the parse returns, since the tree it built is garbage then and the manifest it
// returns a small part of it. A charge that finds no room is the request's refusal, 503 with Retry-After.
func chargeParse(ctx context.Context, data []byte) (release func(), err error) {
	return workmem.Charge(ctx, workmem.JSONCost(data))
}

// parseCharged parses a manifest under its charge (chargeParse).
func (f *Format) parseCharged(ctx context.Context, data []byte, mediaType string) (*manifest.Manifest, error) {
	release, err := chargeParse(ctx, data)
	if err != nil {
		return nil, err
	}
	defer release()
	return manifest.Parse(data, mediaType, f.parseLimits())
}

// digestHex is "sha256:<hex>" of a stored item's digest.
func digestOf(sha256 []byte) string { return "sha256:" + hex.EncodeToString(sha256) }

// validatorWriter presents the validators of a stored item the way the registry API spells them (R-OCI-008): the digest in
// Docker-Content-Digest and the ETag as "sha256:<hex>". Headers of a response that carries the item are set when its status line
// goes out, so an error answer carries neither. contentType, when set, replaces the stored media type (a blob is octet-stream).
type validatorWriter struct {
	http.ResponseWriter
	digest      string
	contentType string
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
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w validatorWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// validatorHeaders are the request headers that carry entity tags.
func validatorHeaders() [3]string { return [3]string{"If-None-Match", "If-Match", "If-Range"} }

// storedValidators turns the entity tags of the request from the form the registry hands out ("sha256:<hex>") into the form the item
// store compares ("<hex>"), so If-None-Match of a client that sends back what it was given answers 304.
func storedValidators(rq *formats.Request) *formats.Request {
	hit := false
	for _, k := range validatorHeaders() {
		if strings.Contains(rq.Header.Get(k), `"sha256:`) {
			hit = true
		}
	}
	if !hit {
		return rq
	}
	r2 := rq.Clone(rq.Context())
	for _, k := range validatorHeaders() {
		vs := r2.Header.Values(k)
		for i, v := range vs {
			vs[i] = strings.ReplaceAll(v, `"sha256:`, `"`)
		}
	}
	c := *rq
	c.Request = r2
	return &c
}

// serveStored serves the item at a canonical path of the addressed repository, or answers missing() when it holds none.
func serveStored(ctx context.Context, rq *formats.Request, w http.ResponseWriter, path, contentType string, missing func() error) error {
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: path})
	if err != nil {
		return err
	}
	if !found || it.Folder || len(it.Digests.SHA256) != 32 {
		return missing()
	}
	vw := validatorWriter{ResponseWriter: w, digest: digestOf(it.Digests.SHA256), contentType: contentType}
	return rq.Host.Items().Serve(ctx, storedValidators(rq), vw, it, formats.ServeStored)
}

// handleManifestGet is GET and HEAD of a manifest by tag or by digest (R-OCI-009): the stored bytes with their media type, whatever
// Accept says, so the digest stays the one the client verifies (Q-OCI-8). A manifest that names a foreign layer is refused (R-OCI-056),
// then one the scanning blocks; the item read once serves (Q-OCI-346).
func (f *Format) handleManifestGet(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.Repo.Class {
	case formats.Remote:
		return f.remoteManifestGet(ctx, rq, w)
	case formats.Local:
	default:
		return f.virtualManifestGet(ctx, rq, w)
	}
	name, ref := rq.Params.Get("name"), rq.Params.Get("reference")
	var path, version string
	if strings.Contains(ref, ":") {
		if !ValidDigest(ref) {
			return errDigestInvalid("A digest is sha256: followed by 64 lower-case hexadecimal digits.")
		}
		path = ManifestPath(name, ref)
	} else {
		if !ValidTag(ref) {
			return errManifestUnknown()
		}
		version = tagVersion(ref)
		path = TagPath(name, ref)
	}
	// The coordinate is the item the request reads: the path decides the grants and the repository's patterns that are scoped by path
	// (R-AUTHZ-005), the name the grants scoped by package. A pull by digest and an attachment tag name no version: the exposure of an
	// endpoint decides them by what its exposed tags reach (R-OCI-057), and one that none reaches answers as what does not exist.
	target := formats.Target{Package: name, Version: version, Path: path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return unexposedTag(ctx, rq, name, version, err)
	}
	if hidden, err := viewOf(rq).hiddenReference(ctx, name, ref); err != nil || hidden {
		return cmp.Or(err, errManifestUnknown())
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: path})
	if err != nil {
		return err
	}
	if !found || it.Folder || len(it.Digests.SHA256) != 32 {
		return errManifestUnknown()
	}
	ctx = withLayerReader(ctx, rq, false)
	if err := readBeforeServe(ctx, rq, name, [32]byte(it.Digests.SHA256)); err != nil {
		return err
	}
	if err := refuseBlockedImage(ctx, rq, name, [32]byte(it.Digests.SHA256)); err != nil {
		return err
	}
	dgst := digestOf(it.Digests.SHA256)
	if path != ManifestPath(name, dgst) {
		if err := f.refuseEmbedded(ctx, rq, name, dgst, func() ([]byte, string, error) {
			body, err := readItem(ctx, rq, it)
			return body, it.MediaType, err
		}); err != nil {
			return err
		}
	}
	vw := validatorWriter{ResponseWriter: w, digest: dgst}
	return rq.Host.Items().Serve(ctx, storedValidators(rq), vw, it, formats.ServeStored)
}

// refuseBlockedImage asks the scanning whether the manifest about to be served is blocked (R-VULN-015); the refusal is rendered by
// [Format.WriteError] as the registry's DENIED, the shape of R-VULN-016. Its answer stands: a refusal the scanning left unrecorded, of a
// manifest without a row, is recorded here (errs.Unrecorded). Only heldDigest asks without letting the first answer stand.
func refuseBlockedImage(ctx context.Context, rq *formats.Request, name string, digest [32]byte) error {
	err := askImageBlock(ctx, rq, name, digest)
	if record := errs.Unrecorded(err); record != nil {
		record()
	}
	return err
}

// askImageBlock is the question of refuseBlockedImage alone.
func askImageBlock(ctx context.Context, rq *formats.Request, name string, digest [32]byte) error {
	return rq.Host.Vulnerabilities().RefuseImage(ctx, rq, rq.RepoRef(), name, digest)
}

// pushed is what a push of a manifest hands the storage hooks (R-OCI-013 step 8).
type pushed struct {
	name string
	// tag is the tag of a push by tag, "" for a push by digest.
	tag string
	m   *manifest.Manifest
	// linked says the tag item is committed as a link to the stored manifest, which the hook of the tag then checks again in the
	// transaction.
	linked bool
	// replay says that a backup's replay links the tag again (formats.CommitEvent.Replay, Q-OCI-358).
	replay bool
	// shadowSkipped says that the shadowing check asked nothing because the name held an own version when it ran; a commit that
	// then finds the push to be the name's first own version asks the client to retry, so that the check runs (R-REPO-048).
	shadowSkipped bool
	// shadow is what the shadowing check found when it asked (R-REPO-048): undetermined, or the remote members a first version
	// shadows on the strength of manage. The commit records it with the first version.
	shadow formats.ShadowOutcome
	// again says that the tag named this very manifest when the push was checked: it gives the name nothing new.
	again bool
	// config is the JSON of what the reader read of an image's configuration before the commit (R-OCI-040); nil when the manifest is
	// no image or its config could not be opened, which the next fetch of the config completes.
	config []byte
	// chart is the JSON of a Helm chart's README and values read from its content layer before the commit (chartarchive.Docs,
	// R-OCI-042, Q-OCI-348); nil for any other manifest and for a layer that could not be opened, which the job oci-describe reads.
	chart []byte
	// cache is what the reader read of a build cache's config before the commit (Q-OCI-5740).
	cache manifest.CacheConfig
	// layers is what the reader read of the layers of a manifest under an image's config before the commit (R-SIG-063).
	layers manifest.Layers
	// receipt says that the manifest is Quader's own attestation of an image, whose lost row is written again (RecordStored); a push
	// leaves it false (rows.Manifest.Receipt).
	receipt bool
}

// tagCommit is the payload of the tag item, the lead of a push by tag; manifestCommit the payload of the manifest item, the companion
// of a push by tag or the lead of a push by digest.
type (
	tagCommit      struct{ *pushed }
	manifestCommit struct{ *pushed }
)

// unsupportedQuery refuses the parameters of the distribution specification that this registry does not offer (R-OCI-002,
// R-OCI-013): extra tags in the query, and a digest algorithm other than sha256.
func unsupportedQuery(rq *formats.Request) error {
	q := rq.URL.Query()
	if _, ok := q["tag"]; ok {
		return errUnsupported("Extra tags in the query (?tag=) are not supported; push the manifest once per tag.")
	}
	for _, a := range q["digest-algorithm"] {
		if a != "sha256" {
			return errUnsupported("Only the digest algorithm sha256 is supported.")
		}
	}
	return nil
}

// handleManifestPut is PUT of a manifest by tag or by digest (R-OCI-013).
//
// The body is read once into the spool, parsed and checked against the repository outside any transaction; what makes the commit safe
// (the package row lock, the reference check on locked rows, the ownership claim) runs again in the commit transaction. A push by tag
// commits the tag item as the lead and the manifest item as its companion, or links the tag to the stored manifest; a push by digest
// has the manifest as the lead.
//
// Through a virtual repository the push is decided and committed on its deployment target (rq below is the request made for the target,
// addr the one the client addressed, which the Location is built for), and the blobs and manifests it names that the target lacks are
// linked in from the members first (R-OCI-028).
func (f *Format) handleManifestPut(ctx context.Context, addr *formats.Request, w http.ResponseWriter) error {
	rq, err := writeRequest(ctx, addr)
	if err != nil {
		return err
	}
	name, ref := rq.Params.Get("name"), rq.Params.Get("reference")
	byDigest := strings.Contains(ref, ":")
	switch {
	case byDigest && !ValidDigest(ref):
		return errDigestInvalid("A digest is sha256: followed by 64 lower-case hexadecimal digits.")
	case !byDigest && !ValidTag(ref):
		return errTagInvalid()
	}
	if err := unsupportedQuery(rq); err != nil {
		return err
	}
	mt, err := manifest.MediaTypeOf(rq.Header.Get("Content-Type"))
	if err != nil {
		return err
	}
	tag, path := "", ManifestPath(name, ref)
	if !byDigest {
		tag, path = ref, TagPath(name, ref)
	}
	st, err := storeOf(rq.Host)
	if err != nil {
		return err
	}
	// The caller holds deploy on the repository (the coarse check ran before the body is read); here it is decided for the name and
	// the tag, with the patterns of the repository and the ownership of an image name that has an owner, before the body is read.
	target := formats.Target{Package: name, Version: tag, Path: path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	repo := rq.RepoRef()
	live, _, err := rq.Host.Packages().Versions(ctx, repo, name)
	if err != nil {
		return err
	}
	// The pre-check says what the commit will: a tag that exists is moved or pushed again, which is a change by an owner or a writer
	// and never a publish; a new tag and a manifest by digest add content.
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
	m, err := f.parseCharged(ctx, data, mt)
	if err != nil {
		return err
	}
	if byDigest && ref != m.Digest {
		return errDigestInvalid("The digest of the manifest is " + m.Digest + ", not the one in the request.")
	}
	if addr.Repo.Class == formats.Virtual {
		if err := f.linkFromMembers(ctx, addr, rq, st, name, live, m, 0); err != nil {
			return err
		}
	}
	if err := checkReferences(ctx, st, nil, repo.ID, name, m); err != nil {
		return err
	}
	layers := readStoredLayers(ctx, rq, name, m)
	own, again, err := ownBefore(ctx, rq, path, tag, live, m, layers)
	if err != nil {
		return err
	}
	skipped, shadow, err := f.shadowCheck(ctx, rq, name, own)
	if err != nil {
		return err
	}
	p := &pushed{
		name: name, tag: tag, m: m, shadowSkipped: skipped, shadow: shadow, again: again && !byDigest,
		config: readStoredConfig(ctx, rq, name, m), chart: readStoredChart(ctx, rq, name, m), cache: readStoredCacheConfig(ctx, rq, name, m),
		layers: layers,
	}
	if byDigest {
		var done formats.Committed
		done, err = rq.Host.Ingest().Commit(ctx, rq, sp, formats.Commit{
			Path: formats.Path{Path: path}, MediaType: m.MediaType, Payload: &manifestCommit{p},
		})
		if err == nil && done.Identical {
			err = f.recordStored(ctx, rq, st, p)
		}
	} else {
		err = f.commitTag(ctx, rq, st, sp, p, data)
	}
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Docker-Content-Digest", m.Digest)
	h.Set("Location", addr.Host.Links(addr).Path(name+"/manifests/"+m.Digest))
	if m.Subject != nil {
		h.Set("OCI-Subject", m.Subject.Digest)
	}
	h.Set("Content-Length", "0")
	w.WriteHeader(http.StatusCreated)
	return nil
}

// maxTagAttempts bounds the rounds of a push by tag that a concurrent push of the same tag disturbs.
const maxTagAttempts = 3

// commitTag commits the tag item of a push by tag; data is the pushed manifest. The tag is decided from what it points at when the
// commit begins (moveDecision). A concurrent push of the same tag can make the decision stale between the read and the commit; the item
// store then refuses the overwrite the decision did not cover, and the tag is read and decided again.
func (f *Format) commitTag(ctx context.Context, rq *formats.Request, st Store, sp formats.Spooled, p *pushed, data []byte) error {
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
		overwrite, replaces, err := f.moveDecision(ctx, rq, p, data, cur, moving)
		if err != nil {
			return err
		}
		actions := []formats.Action{formats.ActionDeploy}
		if overwrite {
			actions = append(actions, formats.ActionOverwrite)
		}
		if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: p.name, Version: p.tag, Path: tagPath, Actions: actions}); err != nil {
			return err
		}
		if found && !moving && !linkable {
			// The tag is pushed again and holds this digest, but the manifest item is gone (a raw delete): the identical tag commits
			// nothing, so the manifest is committed on its own, as a push by digest would, to make the tag pullable again.
			if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: p.name, Path: mPath, Actions: []formats.Action{formats.ActionDeploy}}); err != nil {
				return err
			}
			_, err := rq.Host.Ingest().Commit(ctx, rq, sp, formats.Commit{Path: formats.Path{Path: mPath}, MediaType: m.MediaType, Payload: &manifestCommit{p}})
			return err
		}
		c := formats.Commit{Path: formats.Path{Path: tagPath}, MediaType: m.MediaType, MayOverwrite: overwrite, MayReplace: replaces, Payload: &tagCommit{p}}
		if linkable {
			p.linked = true
			_, err = rq.Host.Ingest().Link(ctx, rq, formats.SourceRef{Repo: rq.Repo.Name, Path: mPath}, c)
			if errs.KindOf(err) == errs.NotFound {
				// The manifest went away meanwhile, or the caller may not read it back: commit it with the tag.
				linkable, p.linked = false, false
				last = err
				continue
			}
		} else {
			// The manifest item is a companion of the tag item, in the same transaction; it is the same bytes, so the spool is shared.
			if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: p.name, Path: mPath, Actions: []formats.Action{formats.ActionDeploy}}); err != nil {
				return err
			}
			c.Companions = []formats.Companion{{
				Spooled: sp, Path: formats.Path{Path: mPath}, MediaType: m.MediaType, Payload: &manifestCommit{p},
			}}
			_, err = rq.Host.Ingest().Commit(ctx, rq, sp, c)
		}
		if err == nil {
			return nil
		}
		if e, ok := errs.As(err); ok && e.Kind == errs.Forbidden && e.Code == errs.CodeForbidden && !overwrite {
			last = err
			continue
		}
		return err
	}
	return last
}

// recordStored writes the row of a stored manifest that has none (Q-OCI-71). A commit of the bytes that are stored changes no item and runs no
// hook, so the push of such an image answered 201 and left it unknown to every pull. Where the row is there, nothing is written.
func (f *Format) recordStored(ctx context.Context, rq *formats.Request, st Store, p *pushed) error {
	repo, path := rq.RepoRef(), ManifestPath(p.name, p.m.Digest)
	if _, row, err := st.Manifest(ctx, repo.ID, p.name, p.m.Sum); err != nil || row {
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
		have, err := st.ExistingItems(ctx, tx, repo.ID, []string{path})
		if err == nil && len(have) == 0 {
			err = errs.E(errs.Unavailable, errs.CodeUnavailable, "The manifest was removed while this push ran; try again.", errs.WithRetryAfter(time.Second))
		}
		return err
	})
}

// moveDecision decides what a push by tag needs beyond deploy for the tag item cur it found (R-OCI-006, R-OCI-055): nothing for a new
// tag or one that holds the pushed digest; for a moved attachment tag whose pushed manifest extends the one the tag names
// (manifest.Extends: every layer or entry kept, in order, as a prefix) nothing either, and the commit may replace only that content
// (replaces), so a concurrent move to other content is refused and decided again; overwrite for every other move.
func (f *Format) moveDecision(ctx context.Context, rq *formats.Request, p *pushed, data []byte, cur formats.Item, moving bool) (overwrite bool, replaces []byte, err error) {
	if !moving {
		return false, nil, nil
	}
	if !IsAttachmentTag(p.tag) || cur.MediaType != p.m.MediaType {
		return true, nil, nil
	}
	prev, err := readItem(ctx, rq, cur)
	if err != nil {
		return false, nil, err
	}
	if prev == nil {
		return true, nil, nil
	}
	release, err := workmem.Charge(ctx, workmem.JSONCost(prev)+workmem.JSONCost(data))
	if err != nil {
		return false, nil, err
	}
	defer release()
	if !manifest.Extends(prev, cur.MediaType, data, p.m.MediaType, f.parseLimits()) {
		return true, nil, nil
	}
	return false, cur.Digests.SHA256, nil
}

// readItem reads a stored manifest's bytes, at most the manifest limit; nil when the item is larger.
func readItem(ctx context.Context, rq *formats.Request, it formats.Item) ([]byte, error) {
	if it.Size > MaxManifestBytes {
		return nil, nil
	}
	r, err := rq.Host.Items().Open(ctx, it)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	b, err := untrusted.ReadAll(r, MaxManifestBytes+1)
	if untrusted.IsTooLarge(err) {
		return nil, nil
	}
	return b, err
}

// checkReferences is R-OCI-013 step 4: everything the manifest names must be stored under the name at the size its descriptor
// declares, the subject excepted (an index entry of no manifest type is a blob, R-OCI-053; a foreign layer refused the parse, R-OCI-056).
// With a transaction the rows are held against a removal until it ends.
func checkReferences(ctx context.Context, st Store, tx formats.Tx, repoID int64, name string, m *manifest.Manifest) error {
	var paths []string
	required := m.References()
	for _, r := range required {
		if r.Kind == manifest.KindManifest {
			paths = append(paths, ManifestPath(name, r.Digest))
		} else {
			paths = append(paths, BlobPath(name, r.Digest))
		}
	}
	stored, err := st.ExistingItems(ctx, tx, repoID, paths)
	if err != nil {
		return err
	}
	missing := 0
	first := ""
	for _, p := range paths {
		if _, ok := stored[p]; !ok {
			if missing == 0 {
				first = p[strings.LastIndexByte(p, '/')+1:]
			}
			missing++
		}
	}
	if missing > 0 {
		return errs.E(errs.Invalid, errs.CodeOCIManifestBlobUnknown,
			"The manifest names "+strconv.Itoa(missing)+" blob or manifest that the repository does not hold under this image name; the first is "+first+".")
	}
	// The sizes the screens sum are the stored ones, never only the pusher's claim (R-OCI-013).
	for i, r := range required {
		if size := stored[paths[i]]; size != r.Size {
			return errs.E(errs.Invalid, errs.CodeOCIManifestInvalid,
				"The manifest declares "+strconv.FormatInt(r.Size, 10)+" bytes for "+r.Digest+", which is stored with "+strconv.FormatInt(size, 10)+" bytes.")
		}
	}
	return nil
}

// ownVersions is how many versions of its own the repository holds for a push of m, tag "" for one by digest (formats.OwnVersions). An
// attachment pushed beside an image, a signature or an SBOM, is a write to the name and no version of it: what it counts is every version.
func ownVersions(live []formats.VersionRow, tag string, m *manifest.Manifest, layers manifest.Layers) int {
	if IsAttachmentTag(tag) || tag == "" && IsAttachment(m, layers) {
		return len(live)
	}
	return formats.OwnVersions(live)
}

// ownBefore is ownVersions for a push of m to path. The push of what a copy of the upstream's image brought (again) stores nothing, so it
// is no first version: there every version counts.
func ownBefore(ctx context.Context, rq *formats.Request, path, tag string, live []formats.VersionRow, m *manifest.Manifest, layers manifest.Layers) (own int, again bool, err error) {
	if own = ownVersions(live, tag, m, layers); own > 0 || len(live) == 0 {
		return own, false, nil
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: path})
	if err != nil || !found || it.Folder || !bytes.Equal(it.Digests.SHA256, m.Sum[:]) {
		return 0, false, err
	}
	return len(live), true, nil
}

// shadowCheck is the shadowing check of the first own version of a name (R-OCI-006, R-REPO-048). It runs with no transaction open.
// skipped says that the repository held an own version, so nothing was asked: the commit must not find the push to be the first one
// then.
func (f *Format) shadowCheck(ctx context.Context, rq *formats.Request, name string, own int) (skipped bool, out formats.ShadowOutcome, err error) {
	if own > 0 {
		return true, formats.ShadowOutcome{}, nil
	}
	out, err = rq.Host.Resolver().ShadowCheck(ctx, rq, name)
	if err != nil {
		return false, formats.ShadowOutcome{}, err
	}
	if !out.Proceed {
		if out.Refusal != nil {
			return false, out, out.Refusal
		}
		return false, out, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			"Whether the image name is served by a remote repository could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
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
			return nil, errs.E(errs.TooLarge, errs.CodeOCISizeInvalid, "The manifest is larger than 4 MiB.")
		}
		return nil, err
	}
	return data, nil
}

// ioError classifies what a read of the body returned that is no refusal of the manifest: a cancelled or expired request is a failure
// to retry.
func ioError(err error) error {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the push was complete.", errs.WithCause(err))
	case errors.Is(err, io.ErrUnexpectedEOF):
		return errs.E(errs.Invalid, errs.CodeOCIManifestInvalid, "The body ended before its declared length.", errs.WithCause(err))
	}
	return err
}
