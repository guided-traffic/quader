package gomod

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/go/version"
)

// The names of the routes: "go.<resource>.<operation>" (R-GO-002).
const (
	routeList   = "go.list.get"
	routeLatest = "go.latest.get"
	routeInfo   = "go.info.get"
	routeMod    = "go.mod.get"
	routeZip    = "go.zip.get"
	routeZipPut = "go.zip.put"
	routeSumDB  = "go.sumdb.get"

	paramModule  = "module"
	paramVersion = "version"
)

// The parts of a path of the module proxy protocol below a module's case-encoded path (R-GO-002).
const (
	dirVersions = "@v"
	fileList    = "list"
	fileLatest  = "@latest"
	suffixInfo  = ".info"
	suffixMod   = ".mod"
	suffixZip   = ".zip"
)

// fileKind is what a path below `<emodule>/` names.
type fileKind uint8

const (
	kindNone fileKind = iota
	kindList
	kindLatest
	kindInfo
	kindMod
	kindZip
	// kindOther is any other path below `<emodule>/@v/`: inside the module, of no route.
	kindOther
)

// coord is a path of the protocol read: the module path as written, its case-encoded form, the file and, for `.info`, `.mod` and
// `.zip`, the version as the path names it (unescaped, not yet checked).
type coord struct {
	module, emodule string
	kind            fileKind
	version         string
}

// ZipPath is the canonical path of a module version's zip, `<emodule>/@v/<version>.zip` (R-GO-005); ok is false for a module path or a
// version that has no encoded form.
func ZipPath(module, v string) (string, bool) { return filePath(module, v, suffixZip) }

// ModPath is the canonical path of a module version's .mod, `<emodule>/@v/<version>.mod` (R-GO-005).
func ModPath(module, v string) (string, bool) { return filePath(module, v, suffixMod) }

func filePath(module, v, suffix string) (string, bool) {
	e, err := modpath.Escape(module)
	if err != nil {
		return "", false
	}
	ev, err := modpath.EscapeVersion(v)
	if err != nil {
		return "", false
	}
	return e + "/" + dirVersions + "/" + ev + suffix, true
}

// listPath is the canonical path of a module's list, its package document (R-GO-001).
func listPath(module string) (string, bool) {
	e, err := modpath.Escape(module)
	if err != nil {
		return "", false
	}
	return e + "/" + dirVersions + "/" + fileList, true
}

// parse reads a canonical repository path: `<emodule>/@v/list`, `<emodule>/@latest`, `<emodule>/@v/<version>.info|.mod|.zip`, or any
// other path below `<emodule>/@v/`. A module path's elements hold no `@` (module.CheckPath), so the first `/@v/` or the last `/@latest`
// ends the module's part. ok is false for a path that names no module.
func parse(p string) (coord, bool) {
	p = strings.TrimPrefix(p, "/")
	if e, ok := strings.CutSuffix(p, "/"+fileLatest); ok {
		return withModule(e, coord{kind: kindLatest})
	}
	e, rest, ok := strings.Cut(p, "/"+dirVersions+"/")
	if !ok {
		return coord{}, false
	}
	c := coord{kind: kindOther}
	switch {
	case rest == fileList:
		c.kind = kindList
	case strings.Contains(rest, "/"):
	default:
		for _, s := range []struct {
			suffix string
			kind   fileKind
		}{{suffixInfo, kindInfo}, {suffixMod, kindMod}, {suffixZip, kindZip}} {
			if ev, ok := strings.CutSuffix(rest, s.suffix); ok {
				if v, err := modpath.UnescapeVersion(ev); err == nil && v != "" {
					c.kind, c.version = s.kind, v
				}
				break
			}
		}
	}
	return withModule(e, c)
}

func withModule(e string, c coord) (coord, bool) {
	m, err := modpath.Unescape(e)
	if err != nil {
		return coord{}, false
	}
	c.module, c.emodule = m, e
	return c, true
}

// canonical reports whether the coordinate's version is a canonical version of its module (R-GO-004).
func (c coord) canonical() bool { return c.version != "" && version.Check(c.module, c.version) == nil }

// decoded unescapes the segments of an escaped repository path; ok is false for a malformed escape and a segment that decodes to a
// slash, which no module path or version holds.
func decoded(escaped string) (string, bool) {
	parts := strings.Split(strings.TrimPrefix(escaped, "/"), "/")
	for i, s := range parts {
		d, err := url.PathUnescape(s)
		if err != nil || d == "" || strings.Contains(d, "/") {
			return "", false
		}
		parts[i] = d
	}
	return strings.Join(parts, "/"), true
}

// match is the matcher of the routes of one kind of file (R-GO-002): a module path has any number of segments, which no template
// states.
func match(kind fileKind) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		p, ok := decoded(escaped)
		if !ok {
			return nil, false
		}
		c, ok := parse(p)
		if !ok || c.kind != kind {
			return nil, false
		}
		ps := formats.Params{paramModule: c.module}
		if c.version != "" {
			ps[paramVersion] = c.version
		}
		return ps, true
	}
}

func (f *Format) buildRoutes() []formats.Route {
	const read, deploy = formats.ActionRead, formats.ActionDeploy
	route := func(name, method, tmpl string, kind formats.RouteKind, action formats.Action, file fileKind, examples []string, h formats.HandlerFunc) formats.Route {
		r := formats.Route{
			Name: name, Method: method, Template: tmpl, Examples: examples, Action: action, Kind: kind, Match: match(file),
			PackageParam: paramModule, Handler: h,
		}
		if action != read {
			r.Classes = []formats.Class{formats.Local}
		}
		return r
	}
	zips := []string{
		"git.example.com/acme/lib/@v/v1.4.0.zip", "github.com/!azure/azure-sdk/v2/@v/v2.0.0-rc.1.zip",
		"golang.org/x/text/@v/v0.0.0-20261213101500-0123456789ab.zip", "gopkg.in/yaml.v3/@v/v3.0.1.zip",
	}
	return []formats.Route{
		route(routeList, http.MethodGet, "/{module...}/@v/list", formats.Metadata, read, kindList,
			[]string{"git.example.com/acme/lib/@v/list", "github.com/!azure/azure-sdk/v2/@v/list"}, f.handleList),
		route(routeLatest, http.MethodGet, "/{module...}/@latest", formats.Metadata, read, kindLatest,
			[]string{"git.example.com/acme/lib/@latest", "gopkg.in/yaml.v3/@latest"}, f.handleLatest),
		route(routeInfo, http.MethodGet, "/{module...}/@v/{version}.info", formats.Metadata, read, kindInfo,
			[]string{"git.example.com/acme/lib/@v/v1.4.0.info", "github.com/!azure/azure-sdk/v2/@v/v2.0.0-!r!c1.info"}, f.handleInfo),
		route(routeMod, http.MethodGet, "/{module...}/@v/{version}.mod", formats.Download, read, kindMod,
			[]string{"git.example.com/acme/lib/@v/v1.4.0.mod", "github.com/!azure/azure-sdk/v2/@v/v2.0.0-rc.1.mod"}, f.handleFile),
		route(routeZip, http.MethodGet, "/{module...}/@v/{version}.zip", formats.Download, read, kindZip, zips, f.handleFile),
		route(routeZipPut, http.MethodPut, "/{module...}/@v/{version}.zip", formats.Upload, deploy, kindZip, zips, f.handlePut),
		{
			// The checksum database through a remote or a virtual repository's remote member (R-GO-014): passed through per request, never
			// stored. A local repository answers 404, which sends the go command to the database itself; another status would fail it.
			Name: routeSumDB, Method: http.MethodGet, Template: "/sumdb/{path...}", Action: read, Kind: formats.Volatile, Match: matchSumDB,
			Handler: f.handleSumDB,
			Examples: []string{
				"sumdb/sum.golang.org/supported", "sumdb/sum.golang.org/latest", "sumdb/sum.golang.org/lookup/golang.org/x/text@v0.3.0",
				"sumdb/sum.golang.org/tile/8/0/x001/234.p/5", "sumdb/sum.golang.org/tile/8/data/000",
			},
		},
	}
}

// Classify says how a canonical path behaves (R-GO-002): a version's zip and .mod are content of their module and version, which never
// changes (R-GO-007); its .info, the list and @latest are documents of the module rendered from the rows (R-GO-008). Any other path
// below `<emodule>/@v/` lies inside the module, so that a path pattern of grants that names some of a module's files is told from one
// that names the module (R-AUTHZ-005). A folder above `@v` names no module: a module path is also the prefix of others'. A path below
// `sumdb/` is the checksum database's, passed through (R-GO-014).
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	if info, ok := classifySumDB(p.Path); ok {
		return info
	}
	c, ok := parse(p.Path)
	if !ok {
		if e, found := strings.CutSuffix(strings.TrimSuffix(p.Path, "/"), "/"+dirVersions); found && p.Folder {
			if m, err := modpath.Unescape(e); err == nil {
				return formats.PathInfo{Kind: formats.PathMetadata, Package: m}
			}
		}
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	info := formats.PathInfo{Kind: formats.PathMetadata, Package: c.module}
	if p.Folder || !c.canonical() {
		return info
	}
	switch c.kind {
	case kindZip, kindMod:
		info.Kind, info.Version = formats.Content, c.version
	case kindInfo:
		info.Version = c.version
	}
	return info
}

// PackageDocumentPath is a module's list `<emodule>/@v/list`, the document that stands for the module upstream (R-GO-001,
// R-REPO-029, R-REPO-048).
func (f *Format) PackageDocumentPath(name string) (formats.Path, bool) {
	p, ok := listPath(name)
	if !ok {
		return formats.Path{}, false
	}
	return formats.Path{Path: p}, true
}
