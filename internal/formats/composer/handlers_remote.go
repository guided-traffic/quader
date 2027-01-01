package composer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The answers of a remote (R-COMPOSER-015 to R-COMPOSER-017): a package's documents rendered from the stored upstream document and the
// remote's version rows, and an archive fetched once from the address its document names.
//
//	p2/<name>.json ─▶ read scope ─▶ Metadata(the document) ─▶ 404 remembered │ entries + held rows ─▶ rules, grants ─▶ minified, cached
//	dist/<…>       ─▶ the version the address names, its entry the stored document's, else the fetched one's ─▶ rules ─▶ Artifact

// handleRemoteMetadata is GET and HEAD of a package's document on a remote (R-COMPOSER-015, R-COMPOSER-017): the upstream's document
// brought up to date through the engine (fresh 600 s, an absence remembered 600 s), its entries rewritten, the versions the remote stored
// that it no longer lists appended from their rows, less what the repository's delivery rules hold back and what the caller may not read.
// The upstream's 404 of the tagged versions' document is the package's absence unless the remote holds a version of it; its 404 of the dev
// versions' document is an empty list where the tagged versions' document is there. A caller who reads the whole repository is served
// the rendition cache's copy, one per revision of the package's rows, upstream document and rules; any other caller's document is
// rendered for the part it reads.
func (f *Format) handleRemoteMetadata(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, dev := rq.Params.Get(paramName), rq.Params.Get(paramDev) == "1"
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	if err := formats.Undelivered(rq, name, "", rules.KindDocument); err != nil {
		return err
	}
	if view := formats.DocumentView(rq); view != nil && !view.Package(name) {
		return notFound("package " + name)
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	all, err := readsAll(ctx, rq)
	if err != nil {
		return err
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: documentPath(name, dev)}, "")
	if err != nil {
		return err
	}
	if doc.Status.Header != "" {
		w.Header().Set("Cache-Status", doc.Status.Header)
	}
	_, rev, err := rq.Host.Packages().Versions(ctx, rq.RepoRef(), name)
	if err != nil {
		return err
	}
	base := rq.Host.Links(rq).Repository()
	variant := "tagged"
	if dev {
		variant = "dev"
	}
	key := formats.RenditionKey{
		Repo: rq.RepoRef(), Package: name, RevSeq: rev, Variant: "remote-" + variant, Encoding: encodingIdentity, BaseURL: base,
		Endpoint: rq.Endpoint.Name, Exposure: formats.DocumentFingerprint(rq), Settings: strconv.FormatInt(rq.Repo.Serving, 10),
		RenderVersion: renderVersion,
	}
	mem := newMeter(ctx)
	defer mem.Release() // the document is sent and, where it has room, in the rendition cache
	text := f.text(mem.Add)
	var body []byte
	switch {
	case doc.Status.Negative:
		// Nothing upstream: the held versions alone, rendered per request from the rows; none is the package's absence.
		if body, err = f.renderAbsent(ctx, text, rq, st, name, dev, base, all); err != nil {
			return err
		}
		sum := sha256.Sum256(body)
		key.Variant += "@absent@" + hex.EncodeToString(sum[:])
	case all:
		key.Variant += "@" + hex.EncodeToString(doc.Digest[:])
		if body, err = rq.Host.Renditions().Load(ctx, key, func(ctx context.Context) ([]byte, error) {
			b, _, err := f.renderStored(ctx, text, rq, st, doc, name, dev, base, true)
			return b, err
		}); err != nil {
			return err
		}
	default:
		var kept []string
		if body, kept, err = f.renderStored(ctx, text, rq, st, doc, name, dev, base, false); err != nil {
			return err
		}
		key.Variant += "@" + hex.EncodeToString(doc.Digest[:]) + "@" + digestOf(kept)
	}
	gz := key
	gz.Encoding = encodingGzip
	return f.writeDoc(ctx, w, rq, body, base, &gz)
}

// readsAll reports whether the caller reads every package and version of the request's repository (its read scope's ReadAll): only then
// is a document the same for every such caller and kept in the rendition cache.
func readsAll(ctx context.Context, rq *formats.Request) (bool, error) {
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, []qname.Repo{rq.Repo.Name})
	if err != nil {
		return false, err
	}
	return scope.Shape(rq.Repo.Name) == formats.ReadAll, nil
}

// renderStored renders a package's document from the stored upstream document (R-COMPOSER-015) and returns the versions it lists. What it
// reads is charged until it returns, the document it writes to text by the caller.
func (f *Format) renderStored(ctx context.Context, text *documentText, rq *formats.Request, st Store, doc *formats.RemoteDocument,
	name string, dev bool, base string, all bool,
) ([]byte, []string, error) {
	b, err := doc.Bytes(ctx)
	if err != nil {
		return nil, nil, err
	}
	mem := newMeter(ctx)
	defer mem.Release()
	up, err := readDocument(ctx, mem, b, name, dev, f.limits())
	if err != nil {
		return nil, nil, err
	}
	return f.renderWithHeld(ctx, mem, text, rq, st, name, dev, up, base, all)
}

// renderAbsent answers a document the upstream does not have (R-COMPOSER-017): the versions the remote stored of the stability, a list
// without them where the dev versions' document is asked and the tagged versions' is there, else 404, the package's absence.
func (f *Format) renderAbsent(ctx context.Context, text *documentText, rq *formats.Request, st Store, name string, dev bool, base string,
	all bool,
) ([]byte, error) {
	mem := newMeter(ctx)
	defer mem.Release()
	body, kept, err := f.renderWithHeld(ctx, mem, text, rq, st, name, dev, &upstreamDocument{}, base, all)
	if err != nil || len(kept) > 0 {
		return body, err
	}
	if dev {
		tagged, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: documentPath(name, false)}, "")
		if err != nil {
			return nil, err
		}
		if !tagged.Status.Negative {
			return body, nil
		}
	}
	return nil, notFound("package " + name)
}

// renderWithHeld renders the upstream's entries and, after them, the versions of the same stability the remote stored that they do not
// list (R-REPO-079), each kept only where the caller reads it (keepReadable); a stored archive's entry states its SHA-1 (Q-COMPOSER-21).
func (f *Format) renderWithHeld(ctx context.Context, mem *workmem.Meter, text *documentText, rq *formats.Request, st Store, name string, dev bool,
	up *upstreamDocument, base string, all bool,
) ([]byte, []string, error) {
	entries, _, stored, err := withHeld(ctx, mem, st, rq.RepoRef().ID, name, dev, up.entries, f.limits())
	if err != nil {
		return nil, nil, err
	}
	kept, err := keepReadable(ctx, rq, name, entries, all, func(e remoteEntry) (string, string) {
		return e.version, e.path()
	})
	if err != nil {
		return nil, nil, err
	}
	body, err := renderRemote(text, name, kept, up.filter, base, stored)
	if err != nil {
		return nil, nil, err
	}
	versions := make([]string, len(kept))
	for i, e := range kept {
		versions[i] = e.version
	}
	return body, versions, nil
}

// handleRemoteDist is GET and HEAD of a remote's archive (R-COMPOSER-016): the stored item, or one fetch from the address its document
// names, checked against the entry's shasum (BeforeArtifact). The address names its version (Q-COMPOSER-55), whose entry is read before
// anything is asked of the upstream where the remote knows it (the stored item's version, the stored document's entry), so that a version
// the delivery rules hold back is refused 403 without an upstream request (R-COMPOSER-015); an archive of no document the remote stored
// reads its document first. A HEAD names its version without fetching more of it: a probe (R-REPO-065).
func (f *Format) handleRemoteDist(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	addr := distAddrOf(rq.Params)
	name, p := addr.name, formats.Path{Path: rq.Path.Path}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: p.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	version, normalized, err := f.distVersion(ctx, rq, p, addr)
	if err != nil {
		return err
	}
	if err := formats.Undelivered(rq, name, version, rules.KindArtifact); err != nil {
		return err
	}
	if !visibleVersion(formats.DocumentView(rq), name, version) {
		return notFound("archive " + p.Path)
	}
	if err := rq.Host.Remote().Artifact(ctx, rq, p, formats.Digests{}, immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead {
		// The probe names the version in the canon the catalogue's downloads are queued by (versionCanon).
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: name, Version: semver.Display(normalized), Files: []formats.Path{p}})
	}
	return nil
}

// distVersion reads the version of a remote's archive, as written and normalized: the version of the stored item, else of the entry the
// stored document names at the address, else of the entry its document names there once the engine read it. The address names the
// version (Q-COMPOSER-55): an entry of another version at the same upstream archive is never the one read. An archive no document names
// is 404. A stored archive whose object is lost is read as one that is not stored, for the engine to fetch it again (Q-REPO-202); where
// its version cannot be read, the answer stays its own.
func (f *Format) distVersion(ctx context.Context, rq *formats.Request, p formats.Path, addr distAddr) (string, string, error) {
	it, found, lost := rq.Host.Remote().Cached(ctx, rq, p)
	if lost != nil && !errs.ContentLost(lost) {
		return "", "", lost
	}
	if found && it.Version != 0 {
		vs, _, err := rq.Host.Packages().Versions(ctx, rq.RepoRef(), addr.name)
		if err != nil {
			return "", "", err
		}
		for _, v := range vs {
			if v.ID == it.Version {
				return v.Version, normalizedOf(v.Version), nil
			}
		}
	}
	version, normalized, err := f.listedVersion(ctx, rq, p, addr)
	if err != nil && lost != nil {
		err = errs.LostUnfilled(lost, err, !rq.CacheView)
	}
	return version, normalized, err
}

// listedVersion reads the version of a remote's archive from the package's document: the stored one, else the one the engine reads now.
func (f *Format) listedVersion(ctx context.Context, rq *formats.Request, p formats.Path, addr distAddr) (string, string, error) {
	name := addr.name
	st, err := hostPort(rq.Host)
	if err != nil {
		return "", "", err
	}
	doc, _, found, err := st.StoredDocument(ctx, rq.RepoRef().ID, documentPath(name, addr.dev), MaxDocumentBytes)
	if err != nil {
		return "", "", err
	}
	if found {
		if e, ok, err := f.entryIn(ctx, doc, addr); err != nil || ok {
			return e.version, e.normalized, err
		}
	}
	fetched, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: documentPath(name, addr.dev)}, "")
	if err != nil {
		return "", "", err
	}
	if !fetched.Status.Negative {
		b, err := fetched.Bytes(ctx)
		if err != nil {
			return "", "", err
		}
		if e, ok, err := f.entryIn(ctx, b, addr); err != nil || ok {
			return e.version, e.normalized, err
		}
	}
	return "", "", notFound("archive " + p.Path)
}

// entryIn finds the entry of the version an archive's address names in a document; ok is false where the document does not read or
// names no such archive. An error is no word on the document: the replica has no room to read it, or the request ended.
func (f *Format) entryIn(ctx context.Context, doc []byte, addr distAddr) (e remoteEntry, ok bool, err error) {
	mem := newMeter(ctx)
	defer mem.Release()
	up, err := readDocument(ctx, mem, doc, addr.name, addr.dev, f.limits())
	switch {
	case errs.KindOf(err) == errs.UpstreamFailed:
		return remoteEntry{}, false, nil
	case err != nil:
		return remoteEntry{}, false, err
	}
	e, ok = up.archive(addr)
	return e, ok, nil
}

// normalizedOf is a version normalized, the version as written where it does not normalize.
func normalizedOf(v string) string {
	if n, err := semver.Normalize(strings.TrimSpace(v)); err == nil && n != "" {
		return n
	}
	return v
}
