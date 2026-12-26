package maven

import (
	"context"
	"errors"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/metadata"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// The answers of a remote repository (R-MVN-014). The engine refuses a document of a package the delivery rules refuse whole and a file
// or document of a version they refuse before the upstream is asked (remote-curation.md R-CUR-003); a rendered document leaves a refused
// version out (Q-MVN-31).

// handleRemoteFile answers a file of the layout, its signature and their checksum files on a remote (R-MVN-014): the stored item, or one
// fetch from the upstream checked against its `.sha1` (BeforeArtifact) and kept for good. A HEAD of a file names its version: a probe
// (R-REPO-065).
func (f *Format) handleRemoteFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, lp layout.Path) error {
	p, file := lp.String(), lp.String()
	if lp.Checksum != "" {
		file = strings.TrimSuffix(p, "."+lp.Checksum)
	}
	target := formats.Target{Package: lp.File.Package(), Version: lp.File.Version, Path: file, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if !settingsOf(rq.Repo.Config).takes(lp.File.Version) {
		return notFound()
	}
	if lp.Checksum != "" {
		return f.remoteChecksum(ctx, rq, w, file, sidecar.Algorithm(lp.Checksum))
	}
	if err := rq.Host.Remote().Artifact(ctx, rq, formats.Path{Path: p}, formats.Digests{}, w); err != nil {
		return err
	}
	if rq.Method == http.MethodHead {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{
			Name: lp.File.Package(), Version: lp.File.Version, Files: []formats.Path{{Path: leadPOM(lp.File)}},
		})
	}
	return nil
}

// remoteChecksum answers a checksum file of a file on a remote (R-MVN-012, R-MVN-014): Quader's digest of the stored file, as a local
// answers it; before the file is stored, the digest the upstream's own checksum file names, read as a document of the metadata period.
// An upstream without one, or with one that names no digest, answers 404. A file the delivery rules refuse answers their refusal, stored
// or not (Q-CUR-440).
func (f *Format) remoteChecksum(ctx context.Context, rq *formats.Request, w http.ResponseWriter, file string, alg sidecar.Algorithm) error {
	if err := f.undelivered(rq, file); err != nil {
		return err
	}
	it, found, err := rq.Host.Remote().Cached(ctx, rq, formats.Path{Path: file})
	if err != nil {
		return err
	}
	if found {
		writeDigest(rq, w, alg, it.Digests)
		return nil
	}
	sum, err := upstreamSum(ctx, rq.Host, rq, file, alg)
	if err != nil {
		return err
	}
	if sum == nil {
		return notFound()
	}
	sd := sidecar.Digests{}.With(alg, sum)
	writeDigest(rq, w, alg, formats.Digests{SHA256: sd.SHA256, SHA512: sd.SHA512, SHA1: sd.SHA1, MD5: sd.MD5})
	return nil
}

// undelivered is the refusal of the repository's delivery rules for a file of the layout, nil when they deliver it.
func (f *Format) undelivered(rq *formats.Request, file string) error {
	fp := formats.Path{Path: file}
	return formats.UndeliveredFile(rq, fp, f.Classify(fp), formats.ServeFacts{}, false, rules.KindArtifact)
}

// handleRemoteDocument answers a maven-metadata.xml and its checksum files on a remote (R-MVN-014, Q-MVN-31):
//
//	the upstream's document (600 s) ─▶ a snapshot version's level?  ─▶ its bytes as the upstream wrote them
//	                                 ─▶ else the artifact's and the group's levels rendered: the upstream's versions ∪ the versions held,
//	                                    each the rules deliver and the caller may read; the plugins the caller may read
//
// A checksum file is the digest of the same bytes. A level with nothing to list is 404.
func (f *Format) handleRemoteDocument(ctx context.Context, rq *formats.Request, w http.ResponseWriter, lp layout.Path) error {
	p := lp.String()
	target := formats.Target{Package: rq.Params.Get(paramPackage), Version: lp.Document.Snapshot.Version, Path: p, Actions: []formats.Action{formats.ActionRead}}
	d, err := authorizeDocument(ctx, rq, lp.Document, target)
	if err != nil {
		return err
	}
	docPath := p
	if lp.Checksum != "" {
		docPath = strings.TrimSuffix(p, "."+lp.Checksum)
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: docPath}, "")
	if err != nil {
		return err
	}
	var raw []byte
	var up *metadata.Upstream
	if !doc.Status.Negative {
		if raw, err = documentBytes(ctx, doc, docPath); err != nil {
			return err
		}
		if up, err = metadata.Read(raw, f.documentLimits()); err != nil {
			return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's "+docPath+" is no Maven metadata document.", errs.WithCause(err))
		}
	}
	var body []byte
	switch {
	case up != nil && up.Snapshot != nil:
		if !settingsOf(rq.Repo.Config).takes(d.Snapshot.Version) {
			return notFound()
		}
		body = raw
	default:
		if body, err = renderRemote(ctx, rq, d, up, doc.FetchedAt); err != nil {
			return err
		}
	}
	if doc.Status.Header != "" {
		w.Header().Set("Cache-Status", doc.Status.Header)
	}
	if lp.Checksum != "" {
		writeDigest(rq, w, sidecar.Algorithm(lp.Checksum), digestsOf(body))
		return nil
	}
	return writeDocument(w, rq, body)
}

// renderRemote renders the artifact's and the group's levels of a remote's document (Q-MVN-31): the versions the upstream lists and the
// versions the remote holds that it no longer lists (repositories-and-proxy.md Q-REPO-494), less the versions the request's view refuses
// (the delivery rules, an endpoint's exposure), the kind the repository does not take (R-MVN-005) and those whose POM the caller may not
// read; and the upstream's plugins whose artifact's document the caller may read. A version the upstream lists is dated by the
// document's lastUpdated (else by its fetch), a held one by its row.
func renderRemote(ctx context.Context, rq *formats.Request, d layout.Document, up *metadata.Upstream, fetched time.Time) ([]byte, error) {
	var doc metadata.Document
	if a := d.Artifact; a.ArtifactID != "" {
		vs, err := remoteVersions(ctx, rq, a, up, fetched)
		if err != nil {
			return nil, err
		}
		doc.Artifact = &metadata.Artifact{GroupID: a.GroupID, ArtifactID: a.ArtifactID, Versions: vs}
	}
	if d.Group != "" && up != nil {
		ps, err := remotePlugins(ctx, rq, d.Group, up.Plugins)
		if err != nil {
			return nil, err
		}
		doc.Plugins = ps
	}
	body, err := metadata.Render(doc)
	switch {
	case errors.Is(err, metadata.ErrEmpty):
		return nil, notFound()
	case err != nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "maven: the upstream's document renders no document", errs.WithCause(err))
	}
	return body, nil
}

// remoteVersions are the versions of an artifact's level on a remote, each once, filtered as renderRemote says.
func remoteVersions(ctx context.Context, rq *formats.Request, a layout.Coordinates, up *metadata.Upstream, fetched time.Time) ([]metadata.Version, error) {
	pkg := a.GroupID + ":" + a.ArtifactID
	view := formats.DocumentView(rq)
	if view != nil && !view.Package(pkg) {
		return nil, nil
	}
	var all []metadata.Version
	seen := map[string]bool{}
	if up != nil {
		updated := up.LastUpdated
		if updated.IsZero() {
			updated = fetched
		}
		for _, v := range up.Versions {
			seen[v] = true
			all = append(all, metadata.Version{Version: v, Updated: updated})
		}
	}
	held, _, err := rq.Host.Packages().Versions(ctx, rq.RepoRef(), pkg)
	if err != nil {
		return nil, err
	}
	for _, h := range held {
		if !seen[h.Version] {
			seen[h.Version] = true
			all = append(all, metadata.Version{Version: h.Version, Updated: h.CreatedAt})
		}
	}
	policy := settingsOf(rq.Repo.Config)
	all = slices.DeleteFunc(all, func(v metadata.Version) bool { return !policy.takes(v.Version) })
	return readableVersions(ctx, rq, a, all)
}

// remotePlugins are the upstream's plugin prefixes of a group whose artifact the request's view lets through and whose artifact's
// document the caller may read.
func remotePlugins(ctx context.Context, rq *formats.Request, group string, ps []metadata.Plugin) ([]metadata.Plugin, error) {
	view := formats.DocumentView(rq)
	kept := make([]metadata.Plugin, 0, len(ps))
	paths := make([]string, 0, len(ps))
	for _, p := range ps {
		if view != nil && !view.Package(group+":"+p.ArtifactID) {
			continue
		}
		if !documentText(p.Name) {
			p.Name = ""
		}
		kept = append(kept, p)
		paths = append(paths, strings.ReplaceAll(group, ".", "/")+"/"+p.ArtifactID+"/"+layout.MetadataName)
	}
	if len(kept) == 0 {
		return nil, nil
	}
	allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
	if err != nil {
		return nil, err
	}
	out := kept[:0]
	for i, p := range kept {
		if allowed[i] {
			out = append(out, p)
		}
	}
	return out, nil
}

// remoteSnapshotName answers a snapshot's base-version name and its checksum files on a remote (R-MVN-008, Q-MVN-31): the build the
// upstream's snapshot document names for the classifier and extension, and that build's file, fetched once and kept as every file is.
// No document is stored for the name itself, so a JAR is never held as a document. A snapshot version the upstream's document names no
// such build of is 404.
func (f *Format) remoteSnapshotName(ctx context.Context, rq *formats.Request, w http.ResponseWriter, lp layout.Path) error {
	file, p := lp.File, lp.String()
	target := formats.Target{Package: file.Package(), Version: file.Version, Path: p, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if !settingsOf(rq.Repo.Config).takes(file.Version) {
		return notFound()
	}
	docPath := path.Join(file.Folder(), layout.MetadataName)
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: docPath}, "")
	if err != nil {
		return err
	}
	if doc.Status.Negative {
		return notFound()
	}
	raw, err := documentBytes(ctx, doc, docPath)
	if err != nil {
		return err
	}
	up, err := metadata.Read(raw, f.documentLimits())
	if err != nil {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's "+docPath+" is no Maven metadata document.", errs.WithCause(err))
	}
	ext := file.Extension
	if lp.Signature {
		ext += ".asc"
	}
	b, ok := up.SnapshotBuild(file.Classifier, ext)
	if !ok {
		return notFound()
	}
	built := file
	built.Build = b
	bp := layout.Path{Kind: layout.KindFile, File: built, Signature: lp.Signature}.String()
	// The build's file is what is answered, so its own path is authorized too (R-AUTHZ-005).
	target.Path = bp
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if lp.Checksum != "" {
		return f.remoteChecksum(ctx, rq, w, bp, sidecar.Algorithm(lp.Checksum))
	}
	return rq.Host.Remote().Artifact(ctx, rq, formats.Path{Path: bp}, formats.Digests{}, w)
}
