package cran

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// The names of the routes: "cran.<resource>.<operation>" (R-CRAN-002).
const (
	routeIndexGet    = "cran.index.get"
	routeArchiveGet  = "cran.archive.get"
	routeFileGet     = "cran.file.get"
	routeArchivedGet = "cran.archived.get"
	routePathGet     = "cran.path.get"
	routeFilePut     = "cran.file.put"

	paramName = "name"
)

// The answers of a package file (R-CRAN-002): a file never changes once uploaded (Q-CRAN-15). A repository may be private, so nothing
// is marked for a shared cache.
const immutableCacheControl = "private, max-age=31536000, immutable"

// matchKind matches the paths of the kinds given; a path whose file name names a package version names its package.
func matchKind(kinds ...pathKind) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		p, ok := decoded(escaped)
		if !ok {
			return nil, false
		}
		l, ok := parsePath(p)
		if !ok {
			return nil, false
		}
		for _, k := range kinds {
			if l.kind == k {
				ps := formats.Params{}
				if l.name != "" {
					ps[paramName] = l.name
				}
				return ps, true
			}
		}
		return nil, false
	}
}

func (f *Format) buildRoutes() []formats.Route {
	const read, deploy = formats.ActionRead, formats.ActionDeploy
	files := []string{
		"src/contrib/acmehello_1.0.0.tar.gz", "bin/windows/contrib/4.6/acmehello_1.0.0.zip", "bin/macosx/contrib/4.5/acmehello_1.0-2.tgz",
		"bin/macosx/big-sur-arm64/contrib/4.6/acmehello_1.0.0.tgz", "bin/linux/noble-x86_64/contrib/4.6/acmehello_1.0.0_R_x86_64-pc-linux-gnu.tar.xz",
	}
	return []formats.Route{
		{
			Name: routeIndexGet, Method: http.MethodGet, Template: "/{dir}/{index}", Action: read, Kind: formats.Computed,
			Examples: []string{
				"src/contrib/" + FilePackages, "src/contrib/" + FilePackagesGz, "src/contrib/" + FilePackagesRDS,
				"bin/windows/contrib/4.6/" + FilePackagesGz, "bin/macosx/big-sur-arm64/contrib/4.6/" + FilePackagesRDS,
			},
			Match: matchKind(kindIndex), Handler: f.handleIndex,
		},
		{
			Name: routeArchiveGet, Method: http.MethodGet, Template: "/src/contrib/Meta/archive.rds", Action: read, Kind: formats.Computed,
			Examples: []string{"src/contrib/Meta/" + FileArchiveRDS}, Match: matchKind(kindArchiveIndex), Handler: f.handleIndex,
		},
		{
			Name: routeFileGet, Method: http.MethodGet, Template: "/{dir}/{file}", Action: read, Kind: formats.Download,
			Examples: files, Match: matchKind(kindFile), PackageParam: paramName, Handler: f.handleFile,
		},
		{
			Name: routeArchivedGet, Method: http.MethodGet, Template: "/src/contrib/Archive/{package}/{file}", Action: read,
			Kind: formats.Download, Examples: []string{"src/contrib/Archive/acmehello/acmehello_0.9.0.tar.gz"},
			Match: matchKind(kindArchived), PackageParam: paramName, Handler: f.handleArchived,
		},
		{
			Name: routePathGet, Method: http.MethodGet, Template: "/src/contrib/{path}/{file}", Action: read, Kind: formats.Download,
			Examples: []string{"src/contrib/a/acmehello_1.0.0.tar.gz", "src/contrib/3.5.0/Recommended/Matrix_1.7-4.tar.gz"},
			Match:    matchKind(kindNested), PackageParam: paramName, Handler: f.handleNested,
		},
		{
			// Every file path of the grammar takes the PUT, so that a file uploaded to the wrong one hears where it belongs (R-CRAN-010).
			Name: routeFilePut, Method: http.MethodPut, Template: "/{dir}/{file}", Action: deploy, Kind: formats.Upload,
			Classes: []formats.Class{formats.Local}, Examples: files, Match: matchKind(kindFile, kindArchived, kindNested),
			PackageParam: paramName, Handler: f.handlePut,
		},
	}
}

// Match resolves a method and the escaped repository-relative path to one route (R-CRAN-002): a path outside the grammar is 404, a
// method a route does not take 405 with Allow.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.routes, method, escapedPath)
}

// Classify says how a path behaves (R-CRAN-002): a package file is content of its package version, which never changes (Q-CRAN-15),
// below src/contrib/, a binary tree or a remote's Path alike; an archived path is a second address of a source package's version; the
// indexes and Meta/archive.rds are rendered (R-CRAN-005, R-CRAN-009). A folder and any other path name nothing.
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	if p.Folder {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	l, ok := parsePath(p.Path)
	switch {
	case !ok:
		return formats.PathInfo{Kind: formats.PathMetadata}
	case l.kind == kindIndex || l.kind == kindArchiveIndex:
		return formats.PathInfo{Kind: formats.PathComputed}
	case l.name == "":
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	return formats.PathInfo{Kind: formats.Content, Package: l.name, Version: l.version}
}

// PackageDocumentPath reports ok false for every name: a CRAN repository has no document per package at a path of its name; a contrib
// directory's index lists every package of it (R-CRAN-005).
func (f *Format) PackageDocumentPath(string) (formats.Path, bool) { return formats.Path{}, false }

// handleIndex is GET and HEAD of a contrib directory's index and of src/contrib/Meta/archive.rds: after the read check, 404 until the
// local's reads are built (package CRAN-5), so that an anonymous caller of a private repository hears the challenge (R-CRAN-006).
func (f *Format) handleIndex(ctx context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	return indexNotServed(rq.Path.Path)
}

// handleFile is GET and HEAD of a package file (R-CRAN-002): the stored item, as it was uploaded, with the ETag and the conditional
// answers of every download.
func (f *Format) handleFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	info := f.Classify(rq.Path)
	target := formats.Target{Package: info.Package, Version: info.Version, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), rq.Path)
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notServed(rq.Path.Path)
	}
	return rq.Host.Items().Serve(ctx, rq, fileWriter{ResponseWriter: w}, it, formats.ServeStored)
}

// handleArchived is GET and HEAD of src/contrib/Archive/<pkg>/<file>: after the read check, 404 until the local serves its archived
// versions there (R-CRAN-009, package CRAN-5).
func (f *Format) handleArchived(ctx context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	info := f.Classify(rq.Path)
	target := formats.Target{Package: info.Package, Version: info.Version, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	return indexNotServed(rq.Path.Path)
}

// handleNested is GET and HEAD of src/contrib/<path>/<file>, a remote's file below a directory its upstream's index names (R-CRAN-016):
// a local holds none, so after the read check it answers 404.
func (f *Format) handleNested(ctx context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	info := f.Classify(rq.Path)
	target := formats.Target{Package: info.Package, Version: info.Version, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	return notServed(rq.Path.Path)
}

// fileWriter gives a package file its media type and its caching on an answer with a body.
type fileWriter struct{ http.ResponseWriter }

func (w fileWriter) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent:
		w.Header().Set("Content-Type", MediaType)
		w.Header().Set("Cache-Control", immutableCacheControl)
	case http.StatusNotModified:
		w.Header().Set("Cache-Control", immutableCacheControl)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w fileWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
