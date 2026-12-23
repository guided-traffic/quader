package pypi

import (
	"context"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// remotePage is the model of `simple/<project>/` of a remote repository (R-PYPI-006, R-PYPI-013, R-PYPI-015): the upstream's page as
// the remote stored it (fresh, revalidated, or the last one stored), the files the remote holds that the page no longer lists
// (repositories-and-proxy.md Q-REPO-494), less the versions the delivery rules hold back and the files the caller may not read. A
// project the rules do not deliver answers their refusal before the upstream is asked; one the upstream does not have, or of which
// nothing is left, is 404.
func remotePage(ctx context.Context, rq *formats.Request, st Store, project string) (index.Page, string, error) {
	target := formats.Target{Package: project, Path: dirSimple + "/" + project, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return index.Page{}, "", err
	}
	if err := formats.Undelivered(rq, project, "", rules.KindDocument); err != nil {
		return index.Page{}, "", err
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, pagePath(project), "")
	if err != nil {
		return index.Page{}, "", err
	}
	if doc.Status.Negative {
		return index.Page{}, "", errs.NotFoundBecause("the upstream has no project "+project,
			errs.WithHeader("Cache-Status", doc.Status.Header))
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return index.Page{}, "", err
	}
	pg, _, err := upstreamPage(b, project, rq.Host.Links(rq))
	if err != nil {
		return index.Page{}, "", err
	}
	held, err := st.ProjectFiles(ctx, nil, rq.RepoRef().ID, project)
	if err != nil {
		return index.Page{}, "", err
	}
	pg = withHeld(pg, project, held)
	if pg, err = deliveredFiles(ctx, rq, pg, project); err != nil {
		return index.Page{}, "", err
	}
	if len(pg.Files) == 0 {
		return index.Page{}, "", errs.NotFoundBecause("the repository serves no file of the project "+project,
			errs.WithHeader("Cache-Status", doc.Status.Header))
	}
	return pg, doc.Status.Header, nil
}

// withHeld adds the files the remote holds that the upstream's page does not list (Q-REPO-494): a cached file is served whatever the
// upstream deleted since, so a lock file that names it installs. Their entries carry what the remote recorded of them: hash and size.
func withHeld(pg index.Page, project string, held []rows.File) index.Page {
	if len(held) == 0 {
		return pg
	}
	files, versions := make(map[string]bool, len(pg.Files)), make(map[string]bool, len(pg.Versions))
	for _, f := range pg.Files {
		files[f.Filename] = true
	}
	for _, v := range pg.Versions {
		versions[v] = true
	}
	for _, r := range held {
		if files[r.Filename] {
			continue
		}
		d, err := dist.ParseFor(r.Filename, project)
		if err != nil {
			continue
		}
		files[r.Filename] = true
		pg.Files = append(pg.Files, index.File{
			Filename: r.Filename, URL: index.FileURL(project, r.Filename), SHA256: hex.EncodeToString(r.SHA256[:]), Size: r.Size,
			UploadTime: r.UploadedAt,
		})
		if v := d.Version.String(); !versions[v] {
			versions[v] = true
			pg.Versions = append(pg.Versions, v)
		}
	}
	return pg
}

// deliveredFiles keeps the files of a remote's page whose version the delivery rules deliver (R-PYPI-015, R-CUR-003) and that the caller
// may read, and the versions that keep a file.
func deliveredFiles(ctx context.Context, rq *formats.Request, pg index.Page, project string) (index.Page, error) {
	set := formats.Delivery(rq)
	kept := pg.Files[:0:0]
	for _, f := range pg.Files {
		if set == nil || set.Decide(project, canonicalOf(project, f.Filename)).Delivered {
			kept = append(kept, f)
		}
	}
	paths := make([]string, len(kept))
	for i, f := range kept {
		paths[i] = FilePath(project, f.Filename)
	}
	allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
	if err != nil {
		return index.Page{}, err
	}
	out := index.Page{Name: pg.Name, Files: kept[:0:0]}
	versions := map[string]bool{}
	for i, f := range kept {
		if !allowed[i] {
			continue
		}
		out.Files = append(out.Files, f)
		if d, err := dist.ParseFor(f.Filename, project); err == nil {
			versions[d.Version.String()] = true
		}
	}
	for _, v := range pg.Versions {
		if versions[v] {
			out.Versions = append(out.Versions, v)
		}
	}
	return out, nil
}

// handleRemoteFile answers GET and HEAD of a remote's distribution file or core metadata (R-PYPI-008, R-PYPI-013): the stored item, or
// one fetch from the address the project's page names, checked against its SHA-256 (BeforeArtifact). A HEAD of a distribution file
// names its version's one file without fetching it: a probe (R-PYPI-014, Q-PYPI-15).
func (f *Format) handleRemoteFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, d dist.File, path string) error {
	target := formats.Target{Package: d.Project, Version: d.Version.Canonical(), Path: path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	p := formats.Path{Path: path}
	if err := rq.Host.Remote().Artifact(ctx, rq, p, formats.Digests{}, immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead && rq.Route.Name == routeFileGet {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: d.Project, Version: d.Version.Canonical(), Files: versionFiles(ctx, rq, d, p)})
	}
	return nil
}

// handleRemoteProvenance answers GET and HEAD of a remote's `<file>.provenance` (R-PYPI-029): decided as a read of the file, held back
// with its version by the delivery rules, and asked of the upstream only when the project's page names a provenance for the file, at the
// address the page's entry names (the URL map's row its fill recorded). The provenance is a document of the page's period, revalidated
// when a client asks after it, since an index may add attestations later; it is served as stored, whatever the worker reads of it.
func (f *Format) handleRemoteProvenance(ctx context.Context, rq *formats.Request, w http.ResponseWriter, d dist.File, path string) error {
	target := formats.Target{Package: d.Project, Version: d.Version.Canonical(), Path: path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	return serveRemoteProvenance(ctx, rq, w, d, path)
}

// serveRemoteProvenance answers a remote's `<file>.provenance` once the read is decided, on the remote's own request or on a virtual
// repository's request made for the remote member that serves the file (virtualProvenance), whose engine asks the upstream only for a
// caller who may fill the member (R-AUTHZ-008).
func serveRemoteProvenance(ctx context.Context, rq *formats.Request, w http.ResponseWriter, d dist.File, path string) error {
	if err := formats.Undelivered(rq, d.Project, d.Version.Canonical(), rules.KindArtifact); err != nil {
		return err
	}
	file := pathBase(strings.TrimSuffix(path, suffixProvenance))
	named, err := pageNamesProvenance(ctx, rq, d.Project, file)
	if err != nil {
		return err
	}
	if !named {
		return notFound(file + suffixProvenance)
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: path}, "")
	if err != nil {
		return err
	}
	if doc.Status.Negative || doc.Bytes == nil {
		return notFound(file + suffixProvenance)
	}
	body, err := doc.Bytes(ctx)
	if err != nil {
		return err
	}
	etag := index.ETag(body)
	h := w.Header()
	if doc.Status.Header != "" {
		h.Set("Cache-Status", doc.Status.Header)
	}
	h.Set("ETag", etag)
	h.Set("Cache-Control", pageCacheControl)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Type", mediaProvenance)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, err = w.Write(body)
	}
	return err
}

// pageNamesProvenance reads the project's page through the engine (fresh, revalidated or fetched) and reports whether its entry of the
// file names a provenance: a file without one asks the upstream nothing more.
func pageNamesProvenance(ctx context.Context, rq *formats.Request, project, file string) (bool, error) {
	doc, err := rq.Host.Remote().Metadata(ctx, rq, pagePath(project), "")
	if err != nil {
		return false, err
	}
	if doc.Status.Negative || doc.Bytes == nil {
		return false, nil
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return false, err
	}
	return namesProvenance(b, file), nil
}

// namesProvenance reports whether a stored upstream page names a provenance for the file.
func namesProvenance(page []byte, file string) bool {
	pg, _, err := index.Parse(page)
	if err != nil {
		return false
	}
	for _, e := range pg.Files {
		if e.Filename == file {
			return e.Provenance != ""
		}
	}
	return false
}

// versionFiles are the files of a probed file's version that its project's page lists, with each wheel's announced core metadata, as
// VersionProbe names them: the version is the unit of a download (R-OPS-049). The page is the one the HEAD was just checked against; where it cannot be read, the file alone.
func versionFiles(ctx context.Context, rq *formats.Request, d dist.File, p formats.Path) []formats.Path {
	doc, err := rq.Host.Remote().Metadata(ctx, rq, pagePath(d.Project), "")
	if err != nil || doc.Status.Negative {
		return []formats.Path{p}
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return []formats.Path{p}
	}
	pg, _, err := upstreamPage(b, d.Project, nil)
	if err != nil {
		return []formats.Path{p}
	}
	canon := d.Version.Canonical()
	out := []formats.Path{p}
	for _, f := range pg.Files {
		if canonicalOf(d.Project, f.Filename) != canon {
			continue
		}
		for _, fp := range entryPaths(d.Project, f) {
			if fp.Path != p.Path {
				out = append(out, fp)
			}
		}
	}
	return out
}
