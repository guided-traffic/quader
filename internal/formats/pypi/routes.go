package pypi

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
	"github.com/guided-traffic/quader/internal/formats/pypi/names"
)

// The names of the routes: "pypi.<resource>.<operation>" (R-PYPI-002).
const (
	routeIndexGet        = "pypi.index.get"
	routeProjectGet      = "pypi.project.get"
	routeProjectRedirect = "pypi.project.redirect"
	routeFileGet         = "pypi.file.get"
	routeMetadataGet     = "pypi.metadata.get"
	routeProvenanceGet   = "pypi.provenance.get"
	routeUpload          = "pypi.upload"
)

// The route parameters.
const (
	paramProject = "project"
	paramFile    = "file"
)

// The directories of the layout, and the suffixes of a wheel's core metadata (PEP 658) and of a file's provenance (PEP 740).
const (
	dirSimple        = "simple"
	dirPackages      = "packages"
	suffixMetadata   = ".metadata"
	suffixProvenance = ".provenance"
)

// FilePath is the canonical path of a distribution file: `packages/<project>/<file>`, the project normalized (R-PYPI-002).
func FilePath(project, file string) string { return dirPackages + "/" + project + "/" + file }

// MetadataPath is the canonical path of a wheel's core metadata beside it (R-PYPI-008).
func MetadataPath(project, file string) string { return FilePath(project, file) + suffixMetadata }

// ProvenancePath is the canonical path of a file's provenance beside it (R-PYPI-027).
func ProvenancePath(project, file string) string { return FilePath(project, file) + suffixProvenance }

// ProjectPath is the path of a project's page, `simple/<project>/`.
func ProjectPath(project string) string { return dirSimple + "/" + project + "/" }

func (f *Format) buildRoutes() []formats.Route {
	const read, deploy = formats.ActionRead, formats.ActionDeploy
	route := func(name, method, tmpl string, kind formats.RouteKind, action formats.Action, match func(string) (formats.Params, bool),
		examples []string, h formats.HandlerFunc,
	) formats.Route {
		r := formats.Route{
			Name: name, Method: method, Template: tmpl, Examples: examples, Action: action, Kind: kind, Match: match, Handler: h,
		}
		if strings.Contains(tmpl, "{project}") {
			r.PackageParam = paramProject
		}
		if action != read {
			r.Classes = []formats.Class{formats.Local}
		}
		return r
	}
	return []formats.Route{
		route(routeIndexGet, http.MethodGet, "/simple/", formats.Metadata, read, matchIndex, []string{"simple/"}, f.handlePages),
		route(routeProjectGet, http.MethodGet, "/simple/{project}/", formats.Metadata, read, matchProject,
			[]string{"simple/six/", "simple/zope-interface/"}, f.handlePages),
		route(routeProjectRedirect, http.MethodGet, "/simple/{name}", formats.Volatile, read, matchRedirect,
			[]string{"simple", "simple/six", "simple/Zope.Interface/", "simple/zope_interface"}, f.handleRedirect),
		route(routeFileGet, http.MethodGet, "/packages/{project}/{file}", formats.Download, read, matchFile(""),
			[]string{"packages/six/six-1.17.0-py2.py3-none-any.whl", "packages/six/six-1.17.0.tar.gz", "packages/foo-bar/Foo.Bar-1.0.zip"}, f.handleFile),
		route(routeMetadataGet, http.MethodGet, "/packages/{project}/{file}.metadata", formats.Download, read, matchFile(suffixMetadata),
			[]string{"packages/six/six-1.17.0-py2.py3-none-any.whl.metadata"}, f.handleFile),
		route(routeProvenanceGet, http.MethodGet, "/packages/{project}/{file}.provenance", formats.Download, read, matchFile(suffixProvenance),
			[]string{"packages/six/six-1.17.0-py2.py3-none-any.whl.provenance", "packages/six/six-1.17.0.tar.gz.provenance"}, f.handleFile),
		route(routeUpload, http.MethodPost, "/", formats.Upload, deploy, matchUpload, []string{""}, f.handleUpload),
	}
}

// matchIndex matches the project list `simple/`.
func matchIndex(escaped string) (formats.Params, bool) {
	return formats.Params{}, strings.TrimPrefix(escaped, "/") == dirSimple+"/"
}

// matchProject matches `simple/<project>/` of a normalized project name; any other spelling is the redirect's.
func matchProject(escaped string) (formats.Params, bool) {
	name, ok := strings.CutPrefix(strings.TrimPrefix(escaped, "/"), dirSimple+"/")
	if !ok {
		return nil, false
	}
	name, ok = strings.CutSuffix(name, "/")
	if !ok || !names.Valid(name) || names.Normalize(name) != name {
		return nil, false
	}
	return formats.Params{paramProject: name}, true
}

// matchRedirect matches what is answered with 301 to a page (R-PYPI-002): `simple` without its slash, `simple/<name>` without its
// slash, and `simple/<name>/` whose name is not the normalized one. The name must be a project name: anything else is no page.
func matchRedirect(escaped string) (formats.Params, bool) {
	p := strings.TrimPrefix(escaped, "/")
	if p == dirSimple {
		return formats.Params{}, true
	}
	name, ok := strings.CutPrefix(p, dirSimple+"/")
	if !ok {
		return nil, false
	}
	trailing := strings.HasSuffix(name, "/")
	name = strings.TrimSuffix(name, "/")
	if !names.Valid(name) || (trailing && names.Normalize(name) == name) {
		return nil, false
	}
	return formats.Params{paramProject: names.Normalize(name)}, true
}

// matchFile matches `packages/<project>/<file>` of a normalized project name and a file name that is a distribution of it, or with a
// companion's suffix `packages/<project>/<wheel>.metadata` and `packages/<project>/<file>.provenance`. The file name is decoded: a client
// may escape the "+" of a local version.
func matchFile(suffix string) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		rest, ok := strings.CutPrefix(strings.TrimPrefix(escaped, "/"), dirPackages+"/")
		if !ok {
			return nil, false
		}
		project, file, ok := strings.Cut(rest, "/")
		if !ok || !names.Valid(project) || names.Normalize(project) != project {
			return nil, false
		}
		file, err := url.PathUnescape(file)
		if err != nil || strings.Contains(file, "/") {
			return nil, false
		}
		if suffix != "" {
			if file, ok = strings.CutSuffix(file, suffix); !ok {
				return nil, false
			}
		}
		d, err := dist.ParseFor(file, project)
		if err != nil || (suffix == suffixMetadata && d.Kind != dist.Wheel) {
			return nil, false
		}
		return formats.Params{paramProject: project, paramFile: file}, true
	}
}

// matchUpload matches the repository URL itself, with or without its slash: the dispatcher hands both as the empty path (R-PYPI-002).
func matchUpload(escaped string) (formats.Params, bool) {
	return formats.Params{}, strings.TrimPrefix(escaped, "/") == ""
}

// fileOf reads a canonical path of the layout: a distribution file `packages/<project>/<file>`; ok is false for anything else, a
// wheel's metadata and a provenance included.
func fileOf(p string) (dist.File, bool) {
	rest, ok := strings.CutPrefix(p, dirPackages+"/")
	if !ok {
		return dist.File{}, false
	}
	project, file, ok := strings.Cut(rest, "/")
	if !ok || !names.Valid(project) || names.Normalize(project) != project || strings.Contains(file, "/") {
		return dist.File{}, false
	}
	d, err := dist.ParseFor(file, project)
	return d, err == nil
}

// metadataOf reads the canonical path of a wheel's core metadata and returns the wheel it belongs to.
func metadataOf(p string) (dist.File, bool) {
	wheel, ok := strings.CutSuffix(p, suffixMetadata)
	if !ok {
		return dist.File{}, false
	}
	d, ok := fileOf(wheel)
	return d, ok && d.Kind == dist.Wheel
}

// provenanceOf reads the canonical path of a file's provenance and returns the file it belongs to.
func provenanceOf(p string) (dist.File, bool) {
	file, ok := strings.CutSuffix(p, suffixProvenance)
	if !ok {
		return dist.File{}, false
	}
	return fileOf(file)
}

// companionOf reads the canonical path of a file's companion, a wheel's core metadata or a file's provenance, and returns the path of
// the file it belongs to.
func companionOf(p string) (file string, d dist.File, ok bool) {
	if d, ok := metadataOf(p); ok {
		return strings.TrimSuffix(p, suffixMetadata), d, true
	}
	if d, ok := provenanceOf(p); ok {
		return strings.TrimSuffix(p, suffixProvenance), d, true
	}
	return "", dist.File{}, false
}

// Classify says how a canonical path behaves (R-PYPI-002): a distribution file and its companions (a wheel's core metadata, a file's
// provenance) are content of their project and version, which never changes (R-PYPI-010); the project list `simple/` and a project's page `simple/<project>/` are metadata, of
// the project for a page; what is redirected to a page (`simple`, `simple/<name>`, `simple/<Name>/`) is volatile, of the project it
// names. A page and its redirect share the path and differ in the trailing slash, which the canonical path keeps as Folder. Any other
// path below `packages/<project>/`, and that folder itself, lies inside the project, so that a path pattern of grants that names some
// of a project's files is told from one that names the project (R-AUTHZ-005).
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	if d, ok := fileOf(p.Path); ok {
		return formats.PathInfo{Kind: formats.Content, Package: d.Project, Version: d.Version.Canonical()}
	}
	if _, d, ok := companionOf(p.Path); ok {
		return formats.PathInfo{Kind: formats.Content, Package: d.Project, Version: d.Version.Canonical()}
	}
	if rest, ok := strings.CutPrefix(p.Path, dirPackages+"/"); ok {
		name, _, below := strings.Cut(rest, "/")
		if (below || p.Folder) && name == names.Normalize(name) && names.Valid(name) {
			return formats.PathInfo{Kind: formats.PathMetadata, Package: name}
		}
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	if p.Path == dirSimple && !p.Folder {
		return formats.PathInfo{Kind: formats.PathVolatile}
	}
	if name, ok := strings.CutPrefix(p.Path, dirSimple+"/"); ok && names.Valid(name) {
		project := names.Normalize(name)
		if p.Folder && project == name {
			return formats.PathInfo{Kind: formats.PathMetadata, Package: project}
		}
		return formats.PathInfo{Kind: formats.PathVolatile, Package: project}
	}
	return formats.PathInfo{Kind: formats.PathMetadata}
}

// PackageDocumentPath is a project's page `simple/<project>/`, the document that stands for the project upstream (R-REPO-029,
// R-REPO-048).
func (f *Format) PackageDocumentPath(name string) (formats.Path, bool) {
	return formats.Path{Path: dirSimple + "/" + name, Folder: true}, true
}

// handleRedirect answers 301 to the page of the normalized name, relative to the request's own path, as pypi.org does (R-PYPI-002):
// `simple` to `simple/`, `simple/<name>` to `<project>/`, `simple/<Name>/` to `../<project>/`. The redirect names the project, so it is
// decided as a read of its page: a caller who may not read the project learns nothing of its spelling.
func (f *Format) handleRedirect(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	p := strings.TrimPrefix(rq.Escaped, "/")
	project := rq.Params.Get(paramProject)
	if project != "" {
		target := formats.Target{Package: project, Path: dirSimple + "/" + project, Actions: []formats.Action{formats.ActionRead}}
		if err := rq.Host.Authorize(ctx, rq, target); err != nil {
			return err
		}
	}
	var loc string
	switch {
	case p == dirSimple:
		loc = dirSimple + "/"
	case strings.HasSuffix(p, "/"):
		loc = "../" + project + "/"
	default:
		loc = project + "/"
	}
	h := w.Header()
	h.Set("Location", loc)
	h.Set("Content-Length", "0")
	w.WriteHeader(http.StatusMovedPermanently)
	return nil
}

// handleFile answers GET and HEAD of a stored distribution file, a wheel's core metadata or a file's provenance from the item store,
// with the platform's content headers, validators and ranges, and the Cache-Control of immutable content (R-PYPI-008, R-PYPI-027). A
// name the repository does not hold is 404. A remote's file goes through the remote engine (handleRemoteFile, R-PYPI-013), a virtual's
// through its members (virtualFile); a remote's provenance is its upstream's, a document (handleRemoteProvenance), and a virtual's is
// the one of the member its page takes the file from (virtualProvenance, R-PYPI-029).
func (f *Format) handleFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	project, file := rq.Params.Get(paramProject), rq.Params.Get(paramFile)
	d, err := dist.ParseFor(file, project)
	if err != nil {
		return notFound(file)
	}
	path := FilePath(project, file)
	switch rq.Route.Name {
	case routeMetadataGet:
		path = MetadataPath(project, file)
	case routeProvenanceGet:
		path = ProvenancePath(project, file)
		switch rq.Repo.Class {
		case formats.Remote:
			return f.handleRemoteProvenance(ctx, rq, w, d, path)
		case formats.Virtual:
			return f.virtualProvenance(ctx, rq, w, d, path)
		}
	}
	switch rq.Repo.Class {
	case formats.Remote:
		return f.handleRemoteFile(ctx, rq, w, d, path)
	case formats.Virtual:
		return f.virtualFile(ctx, rq, w, d, path)
	}
	target := formats.Target{Package: project, Version: d.Version.Canonical(), Path: path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: path})
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notFound(file)
	}
	return rq.Host.Items().Serve(ctx, rq, immutableWriter{w}, it, formats.ServeStored)
}

func notFound(file string) error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no file "+file+".")
}
