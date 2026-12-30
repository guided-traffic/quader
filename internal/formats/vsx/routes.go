package vsx

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/platform"
	"github.com/guided-traffic/quader/internal/formats/vsx/version"
)

// The names of the routes: "vsx.<resource>.<operation>" (R-VSX-002).
const (
	routeQuery            = "vsx.gallery.query"
	routeGalleryLatest    = "vsx.gallery.latest"
	routeGalleryVSCode    = "vsx.gallery.latest.vscode"
	routeItem             = "vsx.gallery.item"
	routeAsset            = "vsx.gallery.asset"
	routeAssetDocument    = "vsx.gallery.asset.document"
	routeAssetResource    = "vsx.gallery.asset.resource"
	routeUnpkg            = "vsx.gallery.unpkg"
	routeControl          = "vsx.control.get"
	routeExtension        = "vsx.extension.get"
	routeExtensionVersion = "vsx.extension.version"
	routeExtensionTarget  = "vsx.extension.platform"
	routeTargetVersion    = "vsx.extension.platform.version"
	routeVersions         = "vsx.extension.versions"
	routeTargetVersions   = "vsx.extension.platform.versions"
	routeFile             = "vsx.file.get"
	routeTargetFile       = "vsx.file.platform.get"
	routeFileDocument     = "vsx.file.document"
	routeTargetDocument   = "vsx.file.platform.document"
	routeSearch           = "vsx.search.get"
	routeQueryV1          = "vsx.query.get"
	routeQueryV2          = "vsx.query.v2"
	routePublicKey        = "vsx.publickey.get"
	routeVersion          = "vsx.version.get"
	routeSizeLimit        = "vsx.publish.size-limit"
	routePublish          = "vsx.extension.publish"
	routeDelete           = "vsx.extension.delete"
	routeNamespaceCreate  = "vsx.namespace.create"
)

// The params of a matched route: the extension's namespace and name as the path spells them, its ID (the package param), the version,
// the target platform, a file's name below file/, an asset's type and path, a path inside a .vsix, a key's ID.
const (
	paramNS       = "ns"
	paramExt      = "ext"
	paramID       = "id"
	paramVersion  = "version"
	paramPlatform = "platform"
	paramName     = "name"
	paramAsset    = "asset"
	paramPath     = "path"
	paramKey      = "key"
	// paramRefused names the part of an extension's path outside Open VSX's rule (refusedName, refusedPlatform, refusedVersion), which
	// the route answers 400 for (R-VSX-003); absent for a path whose parts hold.
	paramRefused = "refused"
)

// The parts paramRefused names.
const (
	refusedName     = "name"
	refusedPlatform = "platform"
	refusedVersion  = "version"
)

// The version aliases Open VSX takes in a path where a version stands [V-doc].
const (
	aliasLatest     = "latest"
	aliasPreRelease = "pre-release"
)

// segments unescapes the segments of an escaped repository path; ok is false for a malformed escape, an empty segment and one that
// decodes to a slash, which no path of the API holds.
func segments(escaped string) ([]string, bool) {
	parts := strings.Split(strings.TrimPrefix(escaped, "/"), "/")
	for i, s := range parts {
		d, err := url.PathUnescape(s)
		if err != nil || d == "" || strings.Contains(d, "/") {
			return nil, false
		}
		parts[i] = d
	}
	return parts, true
}

// resource is what a path addresses, whatever the method.
type resource int

const (
	resNone resource = iota
	resQuery
	resGalleryLatest
	resGalleryVSCode
	resItem
	resAsset
	resAssetDocument
	resAssetResource
	resUnpkg
	resControl
	resExtension
	resExtensionVersion
	resExtensionTarget
	resTargetVersion
	resVersions
	resTargetVersions
	resFile
	resTargetFile
	resFileDocument
	resTargetDocument
	resSearch
	resQueryV1
	resQueryV2
	resPublicKey
	resVersion
	resSizeLimit
	resPublish
	resNamespaceCreate
)

// literal is what a path of no extension addresses, resNone for any other.
func literal(path string) resource {
	switch path {
	case "vscode/gallery/extensionquery":
		return resQuery
	case "vscode/item":
		return resItem
	case pathControl:
		return resControl
	case pathSearch:
		return resSearch
	case pathQueryV1:
		return resQueryV1
	case pathQueryV2:
		return resQueryV2
	case pathVersion:
		return resVersion
	case pathSizeLimit:
		return resSizeLimit
	case pathPublish:
		return resPublish
	case pathNamespaceCreate:
		return resNamespaceCreate
	}
	return resNone
}

// parseClient reads a path of R-VSX-002's table: what it addresses and its params. A path of an extension's shape whose namespace, name,
// target platform or version Open VSX's rule refuses addresses its resource with paramRefused, so that its route answers 400 with the
// part's code (R-VSX-003); any other path is no route (404, R-VSX-011).
func parseClient(escaped string) (resource, formats.Params) {
	parts, ok := segments(escaped)
	if !ok {
		return resNone, nil
	}
	if res := literal(strings.Join(parts, "/")); res != resNone {
		return res, formats.Params{}
	}
	switch {
	case len(parts) == 4 && parts[0] == segAPI && parts[1] == segDash && parts[2] == segKey && validKeyID(parts[3]):
		return resPublicKey, formats.Params{paramKey: parts[3]}
	case len(parts) >= 3 && parts[0] == segAPI && parts[1] != segDash:
		return parseExtension(parts[1:])
	case len(parts) >= 5 && parts[0] == "vscode":
		return parseGallery(parts[1:])
	}
	return resNone, nil
}

// extensionParams are the params of an extension's path, refusedName where Open VSX refuses its namespace or name.
func extensionParams(ns, name string) formats.Params {
	p := formats.Params{paramNS: ns, paramExt: name, paramID: ns + "." + name}
	if _, ok := extensionOf(ns, name); !ok {
		p[paramRefused] = refusedName
	}
	return p
}

// refuse records the first part of a path that does not hold.
func refuse(p formats.Params, part string, holds bool) {
	if !holds && p[paramRefused] == "" {
		p[paramRefused] = part
	}
}

// parseExtension reads what follows api/: <ns>/<ext>, then a version or a platform, then file/<name>. A segment alone is a platform where
// Open VSX knows it, the list of the versions for versions and a version otherwise; before file/ it is a version; of two, the first is a
// platform.
func parseExtension(tail []string) (resource, formats.Params) {
	p := extensionParams(tail[0], tail[1])
	tail = tail[2:]
	switch {
	case len(tail) == 0:
		return resExtension, p
	case len(tail) == 1 && tail[0] == segVersions:
		return resVersions, p
	case len(tail) == 1 && platform.Known(tail[0]):
		p[paramPlatform] = tail[0]
		return resExtensionTarget, p
	case len(tail) == 1 || tail[1] == segFile:
		p[paramVersion] = tail[0]
		refuse(p, refusedVersion, versionSegment(tail[0]))
		return fileOrDocument(tail[1:], p, resExtensionVersion, resFile, resFileDocument)
	}
	p[paramPlatform] = tail[0]
	refuse(p, refusedPlatform, platform.Known(tail[0]))
	if len(tail) == 2 && tail[1] == segVersions {
		return resTargetVersions, p
	}
	p[paramVersion] = tail[1]
	refuse(p, refusedVersion, versionSegment(tail[1]))
	return fileOrDocument(tail[2:], p, resTargetVersion, resTargetFile, resTargetDocument)
}

// fileOrDocument reads what follows a version: nothing, or file/<name...>, a .vsix (the content of the version) or another file of it
// (a document: its .sha256, its .sigzip, a file read from the .vsix).
func fileOrDocument(tail []string, p formats.Params, document, vsixFile, otherFile resource) (resource, formats.Params) {
	switch {
	case len(tail) == 0:
		return document, p
	case len(tail) >= 2 && tail[0] == segFile:
		p[paramName] = strings.Join(tail[1:], "/")
		if strings.HasSuffix(strings.ToLower(p[paramName]), extVSIX) {
			return vsixFile, p
		}
		return otherFile, p
	}
	return resNone, nil
}

// parseGallery reads what follows vscode/: gallery/<ns>/<ext>/latest, gallery/vscode/<ns>/<ext>/latest (the form VS Code builds from
// the resource template of its gallery's manifest, Q-VSX-59), asset/<ns>/<ext>/<v>/<type>[/<path>], unpkg/<ns>/<ext>/<v>/<path>. The
// asset of the type VSIXPackage is the .vsix, a download; a path below WebResources is a member of the .vsix, and every other asset a
// document of the version (Q-VSX-64).
func parseGallery(tail []string) (resource, formats.Params) {
	if tail[0] == "gallery" && len(tail) == 5 && tail[1] == "vscode" && tail[4] == aliasLatest {
		return resGalleryVSCode, extensionParams(tail[2], tail[3])
	}
	p := extensionParams(tail[1], tail[2])
	switch {
	case tail[0] == "gallery" && len(tail) == 4 && tail[3] == aliasLatest:
		return resGalleryLatest, p
	case len(tail) < 5:
		return resNone, nil
	}
	p[paramVersion] = tail[3]
	refuse(p, refusedVersion, versionSegment(tail[3]))
	switch tail[0] {
	case "asset":
		p[paramAsset] = tail[4]
		p[paramPath] = strings.Join(tail[5:], "/")
		if p[paramAsset] == assetVSIX && p[paramPath] == "" {
			return resAsset, p
		}
		if p[paramAsset] == assetWebResources && p[paramPath] != "" {
			return resAssetResource, p
		}
		return resAssetDocument, p
	case "unpkg":
		p[paramPath] = strings.Join(tail[4:], "/")
		return resUnpkg, p
	}
	return resNone, nil
}

// versionSegment reports a segment where a version stands: a version Open VSX parses, or one of its aliases.
func versionSegment(s string) bool {
	if s == aliasLatest || s == aliasPreRelease {
		return true
	}
	_, err := version.Parse(s)
	return err == nil
}

// matches is the matcher of the routes that address want.
func matches(want resource) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		got, p := parseClient(escaped)
		return p, got == want
	}
}

// matchDelete is the matcher of an unpublish, POST api/<ns>/<ext>/delete, a path a GET reads as the document of a version.
func matchDelete(escaped string) (formats.Params, bool) {
	parts, ok := segments(escaped)
	if !ok || len(parts) != 4 || parts[0] != segAPI || parts[1] == segDash || parts[3] != segDelete {
		return nil, false
	}
	return extensionParams(parts[1], parts[2]), true
}

// refusing answers a path whose namespace, name, target platform or version Open VSX's rule refuses with 400 and the part's code
// (R-VSX-003), before the handler and so before any upstream request; it hands every other request to h.
func refusing(h formats.HandlerFunc) formats.HandlerFunc {
	return func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
		if err := refusal(rq.Params); err != nil {
			return err
		}
		return h(ctx, rq, w)
	}
}

// refusal is the 400 of the part paramRefused names, nil for none.
func refusal(p formats.Params) error {
	var err error
	switch p.Get(paramRefused) {
	case refusedName:
		if err = names.ValidNamespace(p.Get(paramNS)); err == nil {
			err = names.ValidName(p.Get(paramExt))
		}
	case refusedPlatform:
		_, err = platform.Parse(p.Get(paramPlatform))
	case refusedVersion:
		_, err = version.Parse(p.Get(paramVersion))
	}
	return err
}

// The examples of the routes: an extension of a namespace with a hyphen and a name in mixed case, as editors write them.
const (
	exNS   = "redhat"
	exExt  = "vscode-yaml"
	exV    = "1.15.0"
	exTP   = "linux-x64"
	exBase = "api/" + exNS + "/" + exExt
	exKey  = "14ccb407-4e79-41ed-be5a-6d608325c45a"
)

func (f *Format) buildRoutes() []formats.Route {
	const (
		read = formats.ActionRead
		ext  = "/api/{ns}/{ext}"
	)
	route := func(name, method, template string, kind formats.RouteKind, res resource, h formats.HandlerFunc, ex ...string) formats.Route {
		r := formats.Route{
			Name: name, Method: method, Template: template, Action: read, Kind: kind, Examples: ex, Match: matches(res), Handler: refusing(h),
		}
		if strings.Contains(template, "{ns}") {
			r.PackageParam = paramID
		}
		return r
	}
	// document is a route of a version's documents: a stored .vsix holds them, and their reads name the document (R-VSX-008, Q-VSX-57).
	document := func(r formats.Route) formats.Route {
		r.ContentAsDocument = formats.ContentAsDocument{What: "a document of the version, read out of its stored .vsix", Decided: "R-VSX-008"}
		return r
	}
	routes := []formats.Route{
		route(routeQuery, http.MethodPost, "/vscode/gallery/extensionquery", formats.Metadata, resQuery, f.handleQuery,
			"vscode/gallery/extensionquery"),
		route(routeGalleryLatest, http.MethodGet, "/vscode/gallery/{ns}/{ext}/latest", formats.Metadata, resGalleryLatest,
			f.handleGalleryLatest, "vscode/gallery/"+exNS+"/"+exExt+"/latest"),
		route(routeGalleryVSCode, http.MethodGet, "/vscode/gallery/vscode/{ns}/{ext}/latest", formats.Metadata, resGalleryVSCode,
			f.handleGalleryLatest, "vscode/gallery/vscode/"+exNS+"/"+exExt+"/latest"),
		route(routeItem, http.MethodGet, "/vscode/item", formats.Computed, resItem, f.handleItem, "vscode/item"),
		route(routeAsset, http.MethodGet, "/vscode/asset/{ns}/{ext}/{version}/"+assetVSIX, formats.Download, resAsset, f.handleAsset,
			"vscode/asset/"+exNS+"/"+exExt+"/"+exV+"/"+assetVSIX),
		document(route(routeAssetDocument, http.MethodGet, "/vscode/asset/{ns}/{ext}/{version}/{asset}/{path...}", formats.Metadata,
			resAssetDocument, f.handleAsset, "vscode/asset/"+exNS+"/"+exExt+"/"+exV+"/Microsoft.VisualStudio.Services.Content.Details")),
		route(routeAssetResource, http.MethodGet, "/vscode/asset/{ns}/{ext}/{version}/"+assetWebResources+"/{path...}", formats.Metadata,
			resAssetResource, f.handleAsset, "vscode/asset/"+exNS+"/"+exExt+"/"+exV+"/"+assetWebResources+"/extension/package.json"),
		route(routeUnpkg, http.MethodGet, "/vscode/unpkg/{ns}/{ext}/{version}/{path...}", formats.Metadata, resUnpkg, f.handleUnpkg,
			"vscode/unpkg/"+exNS+"/"+exExt+"/"+exV+"/extension/package.json"),
		route(routeControl, http.MethodGet, "/vscode/control", formats.Computed, resControl, f.handleControl, "vscode/control"),
		route(routeExtension, http.MethodGet, ext, formats.Metadata, resExtension, f.handleExtension, exBase),
		route(routeExtensionVersion, http.MethodGet, ext+"/{version}", formats.Metadata, resExtensionVersion, f.handleExtension,
			exBase+"/"+exV, exBase+"/latest"),
		route(routeExtensionTarget, http.MethodGet, ext+"/{platform}", formats.Metadata, resExtensionTarget, f.handleExtension,
			exBase+"/"+exTP),
		route(routeTargetVersion, http.MethodGet, ext+"/{platform}/{version}", formats.Metadata, resTargetVersion, f.handleExtension,
			exBase+"/"+exTP+"/"+exV),
		route(routeVersions, http.MethodGet, ext+"/"+segVersions, formats.Metadata, resVersions, f.handleVersions, exBase+"/"+segVersions),
		route(routeTargetVersions, http.MethodGet, ext+"/{platform}/"+segVersions, formats.Metadata, resTargetVersions, f.handleVersions,
			exBase+"/"+exTP+"/"+segVersions),
		route(routeFile, http.MethodGet, ext+"/{version}/file/{name...}", formats.Download, resFile, f.handleFile,
			exBase+"/"+exV+"/file/"+exNS+"."+exExt+"-"+exV+".vsix"),
		route(routeTargetFile, http.MethodGet, ext+"/{platform}/{version}/file/{name...}", formats.Download, resTargetFile, f.handleFile,
			exBase+"/"+exTP+"/"+exV+"/file/"+exNS+"."+exExt+"-"+exV+"@"+exTP+".vsix"),
		document(route(routeFileDocument, http.MethodGet, ext+"/{version}/file/{name...}", formats.Metadata, resFileDocument,
			f.handleFileDocument, exBase+"/"+exV+"/file/"+exNS+"."+exExt+"-"+exV+".sha256", exBase+"/"+exV+"/file/package.json")),
		document(route(routeTargetDocument, http.MethodGet, ext+"/{platform}/{version}/file/{name...}", formats.Metadata, resTargetDocument,
			f.handleFileDocument, exBase+"/"+exTP+"/"+exV+"/file/"+exNS+"."+exExt+"-"+exV+"@"+exTP+".sigzip")),
		route(routeSearch, http.MethodGet, "/"+pathSearch, formats.Volatile, resSearch, f.handleSearch, pathSearch),
		route(routeQueryV1, http.MethodGet, "/"+pathQueryV1, formats.Metadata, resQueryV1, f.handleQueryV1, pathQueryV1),
		route(routeQueryV2, http.MethodGet, "/"+pathQueryV2, formats.Metadata, resQueryV2, f.handleQueryV2, pathQueryV2),
		route(routePublicKey, http.MethodGet, "/"+pathKeyPrefix+"{key}", formats.Metadata, resPublicKey, f.handlePublicKey,
			pathKeyPrefix+exKey),
		{
			// ovsx reads api/version without a credential and sends its token in the query beside the header to a registry that does not
			// answer it with 1.3.0 or later: the same bytes for every caller of every repository name, before any lookup (Q-VSX-110).
			Name: routeVersion, Method: http.MethodGet, Template: "/" + pathVersion, Action: read, Kind: formats.Computed,
			Examples: []string{pathVersion}, Constant: &formats.ConstantAnswer{ContentType: mediaJSON, Body: versionAnswer},
		},
	}
	return append(routes, f.writeRoutes()...)
}

// writeRoutes are the routes of a publisher (R-VSX-027, R-VSX-029), which a local repository serves. A virtual repository serves the publish
// and its size limit itself, as their answers carry its own address; the dispatcher hands its other writes to its deploy target (R-VSX-032).
// The size limit is asked before a publish and changes nothing; its kind is a write's, so that a virtual decides it on its deploy target.
func (f *Format) writeRoutes() []formats.Route {
	local, target := []formats.Class{formats.Local}, []formats.Class{formats.Local, formats.Virtual}
	return []formats.Route{
		{
			Name: routeSizeLimit, Method: http.MethodGet, Template: "/" + pathSizeLimit, Action: formats.ActionDeploy, Kind: formats.Admin,
			Classes: target, Examples: []string{pathSizeLimit}, Match: matches(resSizeLimit), Handler: f.handleSizeLimit,
		},
		{
			Name: routePublish, Method: http.MethodPost, Template: "/" + pathPublish, Action: formats.ActionDeploy, Kind: formats.Upload,
			Classes: target, Examples: []string{pathPublish}, Match: matches(resPublish), Handler: f.handlePublish,
		},
		{
			Name: routeDelete, Method: http.MethodPost, Template: "/api/{ns}/{ext}/" + segDelete, Action: formats.ActionDelete,
			Kind: formats.Delete, Classes: local, Examples: []string{exBase + "/" + segDelete}, Match: matchDelete, PackageParam: paramID,
			Handler: refusing(f.handleDelete),
		},
		{
			Name: routeNamespaceCreate, Method: http.MethodPost, Template: "/" + pathNamespaceCreate, Action: formats.ActionDeploy,
			Kind: formats.Admin, Classes: local, Examples: []string{pathNamespaceCreate}, Match: matches(resNamespaceCreate),
			Handler: f.handleNamespaceCreate,
		},
	}
}

// Classify says how a stored path behaves (R-VSX-012, R-VSX-013): a .vsix is the content of its version and never changes, as Open VSX
// takes a version once; its .sha256 and .sigzip are documents of the version, an extension's document and its pages of versions documents
// of the extension, a key a document of no package. Any other path names no stored file.
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	if p.Folder {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	if l, ok := parseStored(p.Path); ok {
		info := formats.PathInfo{Kind: formats.Content, Package: l.ext.id(), Version: l.version}
		if l.kind != fileVSIX {
			info.Kind = formats.PathMetadata
		}
		return info
	}
	if e, ok := parseDocument(p.Path); ok {
		return formats.PathInfo{Kind: formats.PathMetadata, Package: e.id()}
	}
	if e, _, ok := parsePage(p.Path); ok {
		return formats.PathInfo{Kind: formats.PathMetadata, Package: e.id()}
	}
	if p.Path == pathSearch {
		return formats.PathInfo{Kind: formats.PathVolatile, NameFiltered: true}
	}
	return formats.PathInfo{Kind: formats.PathMetadata}
}

// PackageDocumentPath is the path that stands for an extension as a whole: its document, api/<ns>/<ext> (R-VSX-001).
func (f *Format) PackageDocumentPath(name string) (formats.Path, bool) {
	ns, ext, ok := strings.Cut(name, ".")
	if !ok {
		return formats.Path{}, false
	}
	e, ok := extensionOf(ns, ext)
	if !ok {
		return formats.Path{}, false
	}
	return formats.Path{Path: e.document()}, true
}

// The gallery's asset types answered from the .vsix itself (R-VSX-008): the file, and its members as the editor's web resources.
const (
	assetVSIX         = "Microsoft.VisualStudio.Services.VSIXPackage"
	assetWebResources = "Microsoft.VisualStudio.Code.WebResources"
)

// StoredPath implements formats.StoredPather: the stored path of the file a client's path is answered from (R-VSX-008, R-VSX-012), in the
// folded layout: a file route's .vsix, .sha256, .sigzip or document of the version (Q-VSX-57), and the gallery's .vsix asset, which is
// the universal .vsix of its version (a gallery request's targetPlatform travels in its query, which the handler reads). ok is false for
// every other path: a web resource and an unpkg member are read out of the stored .vsix and are no stored file (Q-VSX-64).
func (f *Format) StoredPath(escaped string) (string, bool) {
	res, p := parseClient(escaped)
	var l location
	ok := false
	switch res {
	case resFile, resTargetFile:
		l, ok = vsixOf(p)
	case resFileDocument, resTargetDocument:
		l, ok = fileOf(p)
	case resAsset:
		l, ok = versionVSIX(p)
	}
	if !ok {
		return "", false
	}
	return (&url.URL{Path: l.stored()}).EscapedPath(), true
}

// versionVSIX is the universal .vsix of the version a gallery route's params name; an alias names none.
func versionVSIX(p formats.Params) (location, bool) {
	e, ok := extensionOf(p.Get(paramNS), p.Get(paramExt))
	if !ok {
		return location{}, false
	}
	v := p.Get(paramVersion)
	if _, err := version.Parse(v); err != nil {
		return location{}, false
	}
	return location{ext: e, version: v, platform: platform.Universal}, true
}

// DownloadPath implements formats.DownloadPather: the path a client downloads a stored .vsix at, Open VSX's own.
func (f *Format) DownloadPath(stored string) (string, bool) {
	l, ok := parseStored(stored)
	if !ok || l.kind != fileVSIX {
		return "", false
	}
	return stored, true
}

// vsixOf is the location of the .vsix a file route's params name.
func vsixOf(p formats.Params) (location, bool) {
	l, ok := fileOf(p)
	return l, ok && l.kind == fileVSIX
}

// fileOf is the location of the file of a version a file route's params name: Open VSX's name of the version and platform's .vsix,
// .sha256 or .sigzip, or the name of one of its documents the files of its object give (Q-VSX-57), compared without case in the ID, as
// Open VSX finds a file. Any other name (Open VSX's own name of a file read from the .vsix, package.json) has none.
func fileOf(p formats.Params) (location, bool) {
	e, ok := extensionOf(p.Get(paramNS), p.Get(paramExt))
	if !ok {
		return location{}, false
	}
	v := p.Get(paramVersion)
	if _, err := version.Parse(v); err != nil {
		return location{}, false // an alias names no file
	}
	tp, err := platform.ParseParam(p.Get(paramPlatform))
	if err != nil {
		return location{}, false
	}
	l := location{ext: e, version: v, platform: tp}
	name := p.Get(paramName)
	if len(name) <= len(l.ext.id()) || !strings.EqualFold(name[:len(l.ext.id())], l.ext.id()) {
		return location{}, false
	}
	name = l.ext.id() + name[len(l.ext.id()):]
	for _, k := range fileKinds() {
		if name == l.as(k).fileName() {
			return l.as(k), true
		}
	}
	return location{}, false
}
