package pypi

import (
	"context"
	"encoding/hex"
	"net/http"
	"slices"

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
		return index.Page{}, "", errs.E(errs.NotFound, errs.CodeNotFound, "The upstream has no project "+project+".",
			errs.WithHeader("Cache-Status", doc.Status.Header))
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return index.Page{}, "", err
	}
	pg, _, err := upstreamPage(b, project)
	if err != nil {
		return index.Page{}, "", err
	}
	held, err := st.ProjectFiles(ctx, rq.RepoRef().ID, project)
	if err != nil {
		return index.Page{}, "", err
	}
	pg = withHeld(pg, project, held)
	if pg, err = deliveredFiles(ctx, rq, pg, project); err != nil {
		return index.Page{}, "", err
	}
	if len(pg.Files) == 0 {
		return index.Page{}, "", errs.E(errs.NotFound, errs.CodeNotFound, "The repository serves no file of the project "+project+".",
			errs.WithHeader("Cache-Status", doc.Status.Header))
	}
	return pg, doc.Status.Header, nil
}

// withHeld adds the files the remote holds that the upstream's page does not list (Q-REPO-494): a cached file is served whatever the
// upstream deleted since, so a lock file that names it installs. Their entries carry what the remote recorded of them: hash and size.
func withHeld(pg index.Page, project string, held []rows.File) index.Page {
	for _, r := range held {
		if slices.ContainsFunc(pg.Files, func(f index.File) bool { return f.Filename == r.Filename }) {
			continue
		}
		d, err := dist.ParseFor(r.Filename, project)
		if err != nil {
			continue
		}
		pg.Files = append(pg.Files, index.File{
			Filename: r.Filename, URL: index.FileURL(project, r.Filename), SHA256: hex.EncodeToString(r.SHA256[:]), Size: r.Size,
			UploadTime: r.UploadedAt,
		})
		if v := d.Version.String(); !slices.Contains(pg.Versions, v) {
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
	pg, _, err := upstreamPage(b, d.Project)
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
