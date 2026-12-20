package conan

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
)

// The names of the routes: "conan.<resource>.<operation>" (R-CONAN-002).
const (
	routePing             = "conan.ping.get"
	routeAuthenticate     = "conan.users.authenticate"
	routeCheckLogin       = "conan.users.check"
	routeSearch           = "conan.search.get"
	routeLatest           = "conan.recipe.latest"
	routeRevisions        = "conan.recipe.revisions"
	routeBinaries         = "conan.recipe.binaries"
	routeRecipeDelete     = "conan.recipe.delete"
	routeRecipeFiles      = "conan.recipe.files"
	routeRecipeFile       = "conan.recipe.file"
	routeRecipeUpload     = "conan.recipe.upload"
	routeRevisionBinaries = "conan.revision.binaries"
	routeBinariesDelete   = "conan.packages.delete"
	routePackageLatest    = "conan.package.latest"
	routePackageRevisions = "conan.package.revisions"
	routePackageDelete    = "conan.package.delete"
	routePackageFiles     = "conan.package.files"
	routePackageFile      = "conan.package.file"
	routePackageUpload    = "conan.package.upload"
)

// The params of a matched route: the parts of the reference as the path spells them, the revisions, and a file's path in its revision.
const (
	paramName    = "name"
	paramVersion = "version"
	paramUser    = "user"
	paramChannel = "channel"
	paramRRev    = "rrev"
	paramPkgID   = "pkgid"
	paramPRev    = "prev"
	paramFile    = "file"
)

// The paths and segments of Conan's server API v2 below the remote (R-CONAN-002).
const (
	pathPing         = "v1/ping"
	pathAuthenticate = "v2/users/authenticate"
	pathCheckLogin   = "v2/users/check_credentials"
	pathConans       = "v2/conans"
	pathSearch       = pathConans + "/" + segSearch

	segSearch    = "search"
	segLatest    = "latest"
	segRevisions = "revisions"
	segFiles     = "files"
	segPackages  = "packages"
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

// resource is what a path below v2/conans/<name>/<version>/<user>/<channel>/ addresses, whatever the method.
type resource int

const (
	resNone resource = iota
	resLatest
	resRevisions
	resBinaries
	resRecipe
	resRecipeFiles
	resRecipeFile
	resRevisionBinaries
	resPackages
	resPackageLatest
	resPackageRevisions
	resPackage
	resPackageFiles
	resPackageFile
)

// parseClient reads a path below v2/conans/<ref>/ (R-CONAN-002): what it addresses and its params. The reference's parts are taken as they
// stand, so that a handler refuses an invalid one with Conan's rule (R-CONAN-003); a revision or a package ID of another form than
// R-CONAN-005's is no route.
func parseClient(escaped string) (resource, formats.Params) {
	parts, ok := segments(escaped)
	if !ok || len(parts) < 7 || parts[0]+"/"+parts[1] != pathConans {
		return resNone, nil
	}
	p := formats.Params{paramName: parts[2], paramVersion: parts[3], paramUser: parts[4], paramChannel: parts[5]}
	head, tail := parts[6], parts[7:]
	if len(tail) == 0 {
		switch head {
		case segLatest:
			return resLatest, p
		case segRevisions:
			return resRevisions, p
		case segSearch:
			return resBinaries, p
		}
		return resNone, nil
	}
	if head != segRevisions || !recipeRevision(tail[0]) {
		return resNone, nil
	}
	p[paramRRev] = tail[0]
	return parseRecipe(tail[1:], p)
}

// parseRecipe reads what follows …/revisions/<rrev>.
func parseRecipe(tail []string, p formats.Params) (resource, formats.Params) {
	if len(tail) == 0 {
		return resRecipe, p
	}
	switch tail[0] {
	case segFiles:
		return filesOf(tail[1:], p, resRecipeFiles, resRecipeFile)
	case segSearch:
		if len(tail) == 1 {
			return resRevisionBinaries, p
		}
	case segPackages:
		if len(tail) == 1 {
			return resPackages, p
		}
		if len(tail) > 2 && packageID(tail[1]) {
			p[paramPkgID] = tail[1]
			return parsePackage(tail[2:], p)
		}
	}
	return resNone, nil
}

// parsePackage reads what follows …/packages/<pkgid>.
func parsePackage(tail []string, p formats.Params) (resource, formats.Params) {
	switch {
	case len(tail) == 1 && tail[0] == segLatest:
		return resPackageLatest, p
	case len(tail) == 1 && tail[0] == segRevisions:
		return resPackageRevisions, p
	case tail[0] != segRevisions || len(tail) < 2 || !packageRevision(tail[1]):
		return resNone, nil
	}
	p[paramPRev] = tail[1]
	switch {
	case len(tail) == 2:
		return resPackage, p
	case tail[2] == segFiles:
		return filesOf(tail[3:], p, resPackageFiles, resPackageFile)
	}
	return resNone, nil
}

// filesOf reads what follows …/files: the list, or a file by its path.
func filesOf(tail []string, p formats.Params, list, file resource) (resource, formats.Params) {
	if len(tail) == 0 {
		return list, p
	}
	p[paramFile] = strings.Join(tail, "/")
	return file, p
}

// matches is the matcher of the routes that address want.
func matches(want resource) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		got, p := parseClient(escaped)
		return p, got == want
	}
}

// locate is the revision, and the file, the params name; a reference outside Conan's rule is 400 conan_invalid_reference (R-CONAN-003).
func locate(p formats.Params) (location, error) {
	ref, err := refs.FromPath(p.Get(paramName), p.Get(paramVersion), p.Get(paramUser), p.Get(paramChannel))
	if err != nil {
		return location{}, err
	}
	return location{ref: ref, rrev: p.Get(paramRRev), pkgid: p.Get(paramPkgID), prev: p.Get(paramPRev), file: p.Get(paramFile)}, nil
}

// The examples of the routes: a recipe revision by its manifest's hash and one in scm mode, a reference with a user and one with user and
// channel.
const (
	exRRev   = "cac0f6daea041b0ccf42934163defb20"
	exCommit = "9f2c1d0b7a6e5d4c3b2a19080716253443526170"
	exPkgID  = "da39a3ee5e6b4b0d3255bfef95601890afd80709"
	exPRev   = "33cfeacc1d2e3f405162738495a6b7c8"

	exPlain   = pathConans + "/zlib/1.3.1/_/_"
	exUser    = pathConans + "/hello/1.0.0/acme/_"
	exChannel = pathConans + "/hello/1.0.0/acme/stable"
)

func (f *Format) buildRoutes() []formats.Route {
	const (
		read, deploy, del = formats.ActionRead, formats.ActionDeploy, formats.ActionDelete
		ref               = "/" + pathConans + "/{name}/{version}/{user}/{channel}"
		rrev              = ref + "/revisions/{rrev}"
		binary            = rrev + "/packages/{pkgid}"
		prev              = binary + "/revisions/{prev}"
	)
	below := func(suffix string) []string {
		return []string{exPlain + suffix, exUser + suffix, exChannel + suffix}
	}
	rev := func(suffix string) []string {
		return []string{exPlain + "/revisions/" + exRRev + suffix, exChannel + "/revisions/" + exCommit + suffix}
	}
	// The writes are a local repository's, and a virtual repository's through its deploy target (R-CONAN-022).
	writable := []formats.Class{formats.Local, formats.Virtual}
	return []formats.Route{
		{
			Name: routePing, Method: http.MethodGet, Template: "/" + pathPing, Action: read, Kind: formats.Computed,
			Examples: []string{pathPing}, Handler: f.handlePing,
		},
		{
			Name: routeAuthenticate, Method: http.MethodGet, Template: "/" + pathAuthenticate, Action: read, Kind: formats.Volatile,
			Identity: true, Examples: []string{pathAuthenticate}, Handler: f.handleAuthenticate,
		},
		{
			Name: routeCheckLogin, Method: http.MethodGet, Template: "/" + pathCheckLogin, Action: read, Kind: formats.Volatile,
			Examples: []string{pathCheckLogin}, Handler: f.handleCheckCredentials,
		},
		{
			Name: routeSearch, Method: http.MethodGet, Template: "/" + pathSearch, Action: read, Kind: formats.Volatile,
			Examples: []string{pathSearch}, Handler: f.handleSearch,
		},
		{
			Name: routeLatest, Method: http.MethodGet, Template: ref + "/latest", Action: read, Kind: formats.Metadata,
			Examples: below("/latest"), Match: matches(resLatest), PackageParam: paramName, Handler: f.handleLatest,
		},
		{
			Name: routeRevisions, Method: http.MethodGet, Template: ref + "/revisions", Action: read, Kind: formats.Metadata,
			Examples: below("/revisions"), Match: matches(resRevisions), PackageParam: paramName, Handler: f.handleRevisions,
		},
		{
			Name: routeBinaries, Method: http.MethodGet, Template: ref + "/search", Action: read, Kind: formats.Metadata,
			Examples: below("/search"), Match: matches(resBinaries), PackageParam: paramName, Handler: f.handleBinaries,
		},
		{
			Name: routeRecipeDelete, Method: http.MethodDelete, Template: rrev, Action: del, Kind: formats.Delete, Classes: writable,
			Examples: rev(""), Match: matches(resRecipe), PackageParam: paramName, Handler: f.handleDelete,
		},
		{
			Name: routeRecipeFiles, Method: http.MethodGet, Template: rrev + "/files", Action: read, Kind: formats.Metadata,
			Examples: rev("/files"), Match: matches(resRecipeFiles), PackageParam: paramName, Handler: f.handleFiles,
		},
		{
			Name: routeRecipeFile, Method: http.MethodGet, Template: rrev + "/files/{file...}", Action: read, Kind: formats.Download,
			Examples: rev("/files/conanfile.py"), Match: matches(resRecipeFile), PackageParam: paramName, Handler: f.handleFile,
		},
		{
			Name: routeRecipeUpload, Method: http.MethodPut, Template: rrev + "/files/{file...}", Action: deploy, Kind: formats.Upload,
			Classes: writable, Examples: append(rev("/files/conan_sources.tgz"), rev("/files/metadata/logs/build.log")...),
			Match: matches(resRecipeFile), PackageParam: paramName, Handler: f.handleUpload,
		},
		{
			Name: routeRevisionBinaries, Method: http.MethodGet, Template: rrev + "/search", Action: read, Kind: formats.Metadata,
			Examples: rev("/search"), Match: matches(resRevisionBinaries), PackageParam: paramName, Handler: f.handleBinaries,
		},
		{
			Name: routeBinariesDelete, Method: http.MethodDelete, Template: rrev + "/packages", Action: del, Kind: formats.Delete,
			Classes: writable, Examples: rev("/packages"), Match: matches(resPackages), PackageParam: paramName, Handler: f.handleDelete,
		},
		{
			Name: routePackageLatest, Method: http.MethodGet, Template: binary + "/latest", Action: read, Kind: formats.Metadata,
			Examples: rev("/packages/" + exPkgID + "/latest"), Match: matches(resPackageLatest), PackageParam: paramName, Handler: f.handleLatest,
		},
		{
			Name: routePackageRevisions, Method: http.MethodGet, Template: binary + "/revisions", Action: read, Kind: formats.Metadata,
			Examples: rev("/packages/" + exPkgID + "/revisions"), Match: matches(resPackageRevisions), PackageParam: paramName,
			Handler: f.handleRevisions,
		},
		{
			Name: routePackageDelete, Method: http.MethodDelete, Template: prev, Action: del, Kind: formats.Delete, Classes: writable,
			Examples: rev("/packages/" + exPkgID + "/revisions/" + exPRev), Match: matches(resPackage), PackageParam: paramName,
			Handler: f.handleDelete,
		},
		{
			Name: routePackageFiles, Method: http.MethodGet, Template: prev + "/files", Action: read, Kind: formats.Metadata,
			Examples: rev("/packages/" + exPkgID + "/revisions/" + exPRev + "/files"), Match: matches(resPackageFiles), PackageParam: paramName,
			Handler: f.handleFiles,
		},
		{
			Name: routePackageFile, Method: http.MethodGet, Template: prev + "/files/{file...}", Action: read, Kind: formats.Download,
			Examples: rev("/packages/" + exPkgID + "/revisions/" + exPRev + "/files/conan_package.tgz"), Match: matches(resPackageFile),
			PackageParam: paramName, Handler: f.handleFile,
		},
		{
			Name: routePackageUpload, Method: http.MethodPut, Template: prev + "/files/{file...}", Action: deploy, Kind: formats.Upload,
			Classes: writable, Examples: rev("/packages/" + exPkgID + "/revisions/" + exPRev + "/files/conaninfo.txt"),
			Match: matches(resPackageFile), PackageParam: paramName, Handler: f.handleUpload,
		},
	}
}

// Classify says how a path behaves (R-CONAN-005, R-CONAN-029): a file of a revision is the content of its version and never changes, since
// its path carries the revision; a file below metadata/ may change without a new revision, so it is a document. The document that stands
// for a package is its recipe search ([Format.PackageDocumentPath]); the recipe search itself is a document of many names, which each
// caller gets with the references it may read. Any other path names no stored file.
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	if p.Folder {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	if l, ok := parseStored(p.Path); ok {
		info := formats.PathInfo{Kind: formats.Content, Package: l.ref.Name, Version: l.ref.VersionText()}
		if l.kind() == fileMetadata {
			info.Kind = formats.PathMetadata
		}
		return info
	}
	if p.Path == pathSearch {
		return formats.PathInfo{Kind: formats.PathVolatile, NameFiltered: true}
	}
	if name, ok := strings.CutPrefix(p.Path, pathSearch+"/"); ok && validName(name) {
		return formats.PathInfo{Kind: formats.PathMetadata, Package: name}
	}
	return classifyClient(p.Path)
}

// classifyClient gives the documents of a reference its package and version: every JSON answer is one.
func classifyClient(p string) formats.PathInfo {
	escaped := (&url.URL{Path: p}).EscapedPath()
	res, params := parseClient(escaped)
	if res == resNone {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	l, err := locate(params)
	if err != nil {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	return formats.PathInfo{Kind: formats.PathMetadata, Package: l.ref.Name, Version: l.ref.VersionText()}
}

// PackageDocumentPath is the path that stands for a package as a whole: its recipe search, v2/conans/search/<name>. Conan has no document
// of a name; what a client asks of a name is the search q=<name>/*, which names no path of its own (R-CONAN-019).
func (f *Format) PackageDocumentPath(name string) (formats.Path, bool) {
	if !validName(name) {
		return formats.Path{}, false
	}
	return formats.Path{Path: pathSearch + "/" + name}, true
}

// StoredPath implements formats.StoredPather: the stored path of the file a client's path asks for (R-CONAN-005), and the path of a JSON
// answer itself. ok is false for the ping, the login, the search, the deletes' paths and a reference outside Conan's rule.
func (f *Format) StoredPath(escaped string) (string, bool) {
	res, p := parseClient(escaped)
	if res == resNone || res == resRecipe || res == resPackages || res == resPackage {
		return "", false
	}
	l, err := locate(p)
	if err != nil {
		return "", false
	}
	path := strings.TrimPrefix(escaped, "/")
	if l.file != "" {
		if l.kind() == fileUnknown {
			return "", false
		}
		path = (&url.URL{Path: l.stored(l.file)}).EscapedPath()
	}
	return path, true
}

// DownloadPath implements formats.DownloadPather: the path a client downloads a stored file at (R-CONAN-002).
func (f *Format) DownloadPath(stored string) (string, bool) {
	l, ok := parseStored(stored)
	if !ok {
		return "", false
	}
	return l.client(l.file), true
}

// notFound is the 404 of what the repository does not hold, or that the caller may not read.
func notFound(what string) error { return errs.NotFoundBecause("the repository holds no " + what) }
