package helm

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/formats/helm/names"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
)

// The names of the routes: "helm.<resource>.<operation>" (R-HELM-002).
const (
	routeIndexGet     = "helm.index.get"
	routeChartGet     = "helm.chart.get"
	routeProvGet      = "helm.prov.get"
	routeUploadChart  = "helm.upload.chart"
	routeUploadProv   = "helm.upload.prov"
	routeChartDelete  = "helm.chart.delete"
	paramName         = "name"
	paramArchive      = "archive"
	paramVersion      = "version"
	fileIndex         = "index.yaml"
	dirCharts         = "charts"
	suffixArchive     = ".tgz"
	suffixProvenance  = ".prov"
	pathUploadCharts  = "api/charts"
	pathUploadProv    = "api/prov"
	pathDeletePrefix  = pathUploadCharts + "/"
	archiveNameLength = names.MaxLength + 1 + version.MaxLength + len(suffixArchive)
)

// ArchivePath is the canonical path of a chart version's archive: `charts/<name>/<name>-<version>.tgz`, the version as its Chart.yaml
// writes it (Q-HELM-2).
func ArchivePath(name, version string) string {
	return dirCharts + "/" + name + "/" + chart.ArchiveName(name, version)
}

func (f *Format) buildRoutes() []formats.Route {
	const read, deploy, remove = formats.ActionRead, formats.ActionDeploy, formats.ActionDelete
	route := func(name, method, tmpl string, kind formats.RouteKind, action formats.Action, match func(string) (formats.Params, bool),
		examples []string, h formats.HandlerFunc,
	) formats.Route {
		r := formats.Route{
			Name: name, Method: method, Template: tmpl, Examples: examples, Action: action, Kind: kind, Match: match, Handler: h,
		}
		if strings.Contains(tmpl, "{name}") {
			r.PackageParam = paramName
		}
		if action != read {
			r.Classes = []formats.Class{formats.Local}
		}
		return r
	}
	// A removal through a virtual repository reaches the handler, which refuses it, instead of the dispatcher's redirect to the deploy target
	// that every other write takes (R-HELM-018): the version an index shows may be another member's.
	removal := route(routeChartDelete, http.MethodDelete, "/"+pathDeletePrefix+"{name}/{version}", formats.Delete, remove, matchDelete,
		[]string{"api/charts/ingress-gateway/1.4.0", "api/charts/app/0.1.0+build.7"}, f.handleDelete)
	removal.Classes = []formats.Class{formats.Local, formats.Virtual}
	return []formats.Route{
		route(routeIndexGet, http.MethodGet, "/"+fileIndex, formats.Computed, read, matchExact(fileIndex), []string{fileIndex},
			f.handleIndex),
		route(routeChartGet, http.MethodGet, "/charts/{name}/{archive}", formats.Download, read, matchArchive(false),
			[]string{"charts/ingress-gateway/ingress-gateway-1.4.0.tgz", "charts/cert-manager/cert-manager-v1.22.0-beta.0.tgz", "charts/app/app-0.1.0+build.7.tgz"},
			f.handleArchive),
		route(routeProvGet, http.MethodGet, "/charts/{name}/{archive}.prov", formats.Download, read, matchArchive(true),
			[]string{"charts/ingress-gateway/ingress-gateway-1.4.0.tgz.prov"}, f.handleProv),
		route(routeUploadChart, http.MethodPost, "/"+pathUploadCharts, formats.Upload, deploy, matchExact(pathUploadCharts),
			[]string{pathUploadCharts}, f.handleUpload),
		route(routeUploadProv, http.MethodPost, "/"+pathUploadProv, formats.Upload, deploy, matchExact(pathUploadProv),
			[]string{pathUploadProv}, f.handleProvUpload),
		removal,
	}
}

// archiveCacheControl is the caching of an archive (R-HELM-008): it never changes under its name (R-HELM-010).
const archiveCacheControl = "private, max-age=31536000, immutable"

// handleArchive serves a chart archive of a local repository as stored (R-HELM-008): the caller's read of the chart, the version and the
// path, then the item with its digest's ETag, Range and conditional requests as every stored file. A remote's comes through the engine
// (handleRemoteFile).
func (f *Format) handleArchive(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, file := rq.Params.Get(paramName), rq.Params.Get(paramArchive)
	a, ok := parseArchive(name, file)
	if !ok {
		return notFound(file)
	}
	p := dirCharts + "/" + name + "/" + file
	target := formats.Target{Package: name, Version: canonical(a.version), Path: p, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	switch rq.RepoRef().Class {
	case formats.Remote:
		return handleRemoteFile(ctx, rq, w, a, p)
	case formats.Virtual:
		return f.handleVirtualFile(ctx, rq, w, a, p)
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: p})
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notFound(file)
	}
	return rq.Host.Items().Serve(ctx, rq, immutableWriter{w}, it, formats.ServeStored)
}

// immutableWriter sets the caching of an archive on the answers that carry or confirm it.
type immutableWriter struct{ http.ResponseWriter }

func (w immutableWriter) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified:
		w.Header().Set("Cache-Control", archiveCacheControl)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w immutableWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func notFound(file string) error {
	return errs.NotFoundBecause("the repository holds no chart archive " + file)
}

// matchExact matches one path of the repository, with or without a leading slash.
func matchExact(p string) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		return formats.Params{}, strings.TrimPrefix(escaped, "/") == p
	}
}

// matchArchive matches `charts/<name>/<archive>` of an archive of the chart, or with prov its provenance file
// `charts/<name>/<archive>.prov`. The archive's name is decoded: a client may escape the "+" of build metadata.
func matchArchive(prov bool) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		rest, ok := strings.CutPrefix(strings.TrimPrefix(escaped, "/"), dirCharts+"/")
		if !ok {
			return nil, false
		}
		name, file, ok := strings.Cut(rest, "/")
		if !ok {
			return nil, false
		}
		file, err := url.PathUnescape(file)
		if err != nil {
			return nil, false
		}
		if prov {
			if file, ok = strings.CutSuffix(file, suffixProvenance); !ok {
				return nil, false
			}
		}
		if _, ok := parseArchive(name, file); !ok {
			return nil, false
		}
		return formats.Params{paramName: name, paramArchive: file}, true
	}
}

// matchDelete matches `api/charts/<name>/<version>`, ChartMuseum's removal of a version (R-HELM-012).
func matchDelete(escaped string) (formats.Params, bool) {
	rest, ok := strings.CutPrefix(strings.TrimPrefix(escaped, "/"), pathDeletePrefix)
	if !ok {
		return nil, false
	}
	name, ver, ok := strings.Cut(rest, "/")
	if !ok || names.Check(name) != nil {
		return nil, false
	}
	ver, err := url.PathUnescape(ver)
	if err != nil {
		return nil, false
	}
	if _, err := version.Parse(ver); err != nil {
		return nil, false
	}
	return formats.Params{paramName: name, paramVersion: ver}, true
}

// archive is a chart archive's place in the layout: the chart's name, the file's name and the version as the file name writes it.
type archive struct {
	name, file, version string
}

// parseArchive reads the file name of an archive of the chart name: `<name>-<version>.tgz` with a version Helm reads. The name fixes
// where the version starts, so a name with a hyphen is read without guessing.
func parseArchive(name, file string) (archive, bool) {
	if names.Check(name) != nil || len(file) > archiveNameLength || strings.Contains(file, "/") {
		return archive{}, false
	}
	v, ok := strings.CutPrefix(file, name+"-")
	if !ok {
		return archive{}, false
	}
	if v, ok = strings.CutSuffix(v, suffixArchive); !ok {
		return archive{}, false
	}
	if _, err := version.Parse(v); err != nil {
		return archive{}, false
	}
	return archive{name: name, file: file, version: v}, true
}

// archiveOf reads a canonical path of the layout: an archive `charts/<name>/<archive>`; ok is false for anything else, a provenance file
// included.
func archiveOf(p string) (archive, bool) {
	rest, ok := strings.CutPrefix(p, dirCharts+"/")
	if !ok {
		return archive{}, false
	}
	name, file, ok := strings.Cut(rest, "/")
	if !ok {
		return archive{}, false
	}
	return parseArchive(name, file)
}

// deployAt is the coordinate of a deploy of the archive, or of its provenance file, at the path p.
func (a archive) deployAt(p string) formats.Target {
	return formats.Target{Package: a.name, Version: canonical(a.version), Path: p, Actions: []formats.Action{formats.ActionDeploy}}
}

// provOf reads the canonical path of a provenance file and returns the archive it belongs to.
func provOf(p string) (archive, bool) {
	a, ok := strings.CutSuffix(p, suffixProvenance)
	if !ok {
		return archive{}, false
	}
	return archiveOf(a)
}

// Classify says how a canonical path behaves (R-HELM-002): an archive and its provenance file are content of their chart and version,
// which never changes (R-HELM-010); the index is computed from the rows and lists each caller the charts it reads (R-HELM-006,
// Q-HELM-43). Any other path below `charts/<name>/`, and that folder itself, lies inside the chart, so that a path pattern of grants
// that names some of a chart's files is told from one that names the chart (R-AUTHZ-005).
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	if a, ok := archiveOf(p.Path); ok {
		return formats.PathInfo{Kind: formats.Content, Package: a.name, Version: canonical(a.version)}
	}
	if a, ok := provOf(p.Path); ok {
		return formats.PathInfo{Kind: formats.Content, Package: a.name, Version: canonical(a.version)}
	}
	if p.Path == fileIndex && !p.Folder {
		return formats.PathInfo{Kind: formats.PathComputed, NameFiltered: true}
	}
	if rest, ok := strings.CutPrefix(p.Path, dirCharts+"/"); ok {
		name, _, below := strings.Cut(rest, "/")
		if (below || p.Folder) && names.Check(name) == nil {
			return formats.PathInfo{Kind: formats.PathMetadata, Package: name}
		}
	}
	return formats.PathInfo{Kind: formats.PathMetadata}
}

// PackageDocumentPath reports that no chart has a document of its own: one index names every chart (R-HELM-001).
func (f *Format) PackageDocumentPath(string) (formats.Path, bool) { return formats.Path{}, false }

// canonical is the canonical form of a version the layout's parse accepted.
func canonical(v string) string {
	pv, _ := version.Parse(v)
	return pv.Canonical()
}
