package rpm

import (
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// The names of the routes: "rpm.<resource>.<operation>" (R-RPM-014).
const (
	routePackageGet    = "rpm.package.get"
	routePackagePut    = "rpm.package.put"
	routePackageDelete = "rpm.package.delete"
	routeRepoMDGet     = "rpm.repomd.get"
	routeRepoMDKeyGet  = "rpm.repomd_key.get"
	routeRepodataGet   = "rpm.repodata.get"
	routeSigningKeyGet = "rpm.signing_key.get"
	routeMemberGet     = "rpm.member.get"
	routeFileGet       = "rpm.file.get"
	routeDocumentGet   = "rpm.document.get"
	routeDocumentPut   = "rpm.document.put"
	routeDocumentDel   = "rpm.document.delete"
)

// matchKind matches the paths of the kinds named; match narrows a repodata path by its file.
func matchKind(match func(rpmPath) bool, kinds ...pathKind) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		p, ok := decoded(escaped)
		if !ok {
			return nil, false
		}
		rp, ok := parsePath(p)
		if !ok || !slices.Contains(kinds, rp.kind) || (match != nil && !match(rp)) {
			return nil, false
		}
		return formats.Params{}, true
	}
}

// The files of a root's repodata/ folder, by the route that serves them.
func isRepoMD(p rpmPath) bool {
	return p.kind == kindRepodata && (p.file == RepoMD || p.file == RepoMDSig)
}
func isRepoMDKey(p rpmPath) bool { return p.kind == kindRepodata && p.file == RepoMDKey }
func isMetadataFile(p rpmPath) bool {
	return p.kind == kindRepodata && p.file != RepoMD && p.file != RepoMDSig && p.file != RepoMDKey
}

// location is the path of a file of repodata/ below its root, as its repomd.xml names it.
func (p rpmPath) location() string { return DirRepodata + "/" + p.file }

// buildRoutes is the whole endpoint map of R-RPM-014, written once for every class. A route serves the classes its Classes name; a route
// of a class the format does not register yet is left out (forClasses), so the table grows with the class files without an edit.
//
// The writes take a repodata/ path too, so that a write into Quader's metadata answers 409 generated_item and not 405 (R-RPM-002).
// The writes serve the class local: a remote answers 405 and the dispatcher sends a write to a virtual repository to its deploy target,
// 405 no_deploy_target without one (R-REPO-021, R-RPM-022).
func (f *Format) buildRoutes() []formats.Route {
	const (
		read   = formats.ActionRead
		deploy = formats.ActionDeploy
		del    = formats.ActionDelete
		hash   = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	)
	local, remote, virtual := formats.Local, formats.Remote, formats.Virtual
	packages := []string{
		"hello-1.0-1.el10.noarch.rpm", "el10/x86_64/quader-hello-1.0-1.el10.x86_64.rpm", "el10/src/quader-hello-1.0-1.el10.src.rpm",
		"vendor/google-chrome-stable_current_x86_64.rpm", "f43/x86_64/foo-2%5E20240101git1-1.fc43.x86_64.rpm",
	}
	// The attached documents of a root (R-RPM-011): a local repository's own, a file of the upstream's tree in a remote (RPM-6).
	documents := []string{"comps.xml", "el10/x86_64/comps.xml", "el10/x86_64/modules.yaml", "el10/x86_64/updateinfo.xml"}
	all := []formats.Route{
		{
			Name: routePackageGet, Method: http.MethodGet, Template: "/{path...}.rpm", Action: read, Kind: formats.Download,
			Examples: packages, Match: matchKind(nil, kindPackage), Handler: f.handlePackage,
		},
		{
			Name: routePackagePut, Method: http.MethodPut, Template: "/{path...}.rpm", Action: deploy, Kind: formats.Upload,
			Classes: []formats.Class{local}, Examples: packages, Match: matchKind(nil, kindPackage, kindRepodata),
			Handler: f.handlePut,
		},
		{
			Name: routePackageDelete, Method: http.MethodDelete, Template: "/{path...}.rpm", Action: del, Kind: formats.Delete,
			Classes: []formats.Class{local}, Examples: packages, Match: matchKind(nil, kindPackage, kindRepodata),
			Handler: f.handleDelete,
		},
		{
			Name: routeRepoMDGet, Method: http.MethodGet, Template: "/{root...}/repodata/repomd.xml", Action: read, Kind: formats.Metadata,
			Examples: []string{"repodata/" + RepoMD, "el10/x86_64/repodata/" + RepoMD, "el10/x86_64/repodata/" + RepoMDSig},
			Match:    matchKind(isRepoMD, kindRepodata), Handler: f.handleRepoMD,
			// The cut of an endpoint's or a caller's root is made of the root's stored lists, and its repomd.xml names their digests.
			ContentAsDocument: formats.ContentAsDocument{What: "the published lists of the root, for the repomd.xml of their cut", Decided: "Q-RPM-93"},
		},
		{
			Name: routeRepoMDKeyGet, Method: http.MethodGet, Template: "/{root...}/repodata/repomd.xml.key", Action: read,
			Kind: formats.Computed, Examples: []string{"repodata/" + RepoMDKey, "el10/x86_64/repodata/" + RepoMDKey},
			Match: matchKind(isRepoMDKey, kindRepodata), Handler: f.handleKey,
		},
		{
			Name: routeRepodataGet, Method: http.MethodGet, Template: "/{root...}/repodata/{file}", Action: read, Kind: formats.Download,
			Examples: []string{"repodata/" + hash + "-primary.xml.zst", "el10/x86_64/repodata/" + hash + "-filelists.xml.zst"},
			Match:    matchKind(isMetadataFile, kindRepodata), Handler: f.handleRepodata,
		},
		{
			Name: routeDocumentGet, Method: http.MethodGet, Template: "/{root...}/{document}", Action: read, Kind: formats.Metadata,
			Examples: documents, Match: matchKind(nil, kindDocument), Handler: f.handleDocument,
		},
		{
			Name: routeDocumentPut, Method: http.MethodPut, Template: "/{root...}/{document}", Action: deploy, Kind: formats.Upload,
			Classes: []formats.Class{local}, Examples: documents, Match: matchKind(nil, kindDocument), Handler: f.handleDocumentPut,
		},
		{
			Name: routeDocumentDel, Method: http.MethodDelete, Template: "/{root...}/{document}", Action: del, Kind: formats.Delete,
			Classes: []formats.Class{local}, Examples: documents, Match: matchKind(nil, kindDocument), Handler: f.handleDocumentDelete,
		},
		{
			Name: routeSigningKeyGet, Method: http.MethodGet, Template: "/" + SigningKeyFile, Action: read, Kind: formats.Computed,
			Examples: []string{SigningKeyFile}, Match: matchKind(nil, kindKey), Handler: f.handleKey,
		},
		{
			// A member path below a root, as the merged primary names it (R-RPM-019, Q-RPM-66); of a remote, one the upstream's
			// primary names, where the upstream is another Quader's virtual repository (R-RPM-015).
			Name: routeMemberGet, Method: http.MethodGet, Template: "/{root...}/members/{member}/{href...}", Action: read, Kind: formats.Download,
			Classes:  []formats.Class{remote, virtual},
			Examples: []string{"el10/x86_64/members/0123456789abcdef/quader-hello-1.0-1.el10.x86_64.rpm", "members/0123456789abcdef/hello-1.0-1.noarch.rpm"},
			Match:    matchKind(nil, kindMember), Handler: f.handleMember,
		},
		{
			// Every class: a remote's key files, .treeinfo and .discinfo (Q-RPM-680); any other path, and every one of a local, is the
			// format's 404 (zypper's media.1/media, R-RPM-014).
			Name: routeFileGet, Method: http.MethodGet, Template: "/{path...}", Action: read, Kind: formats.Metadata,
			Examples: []string{"RPM-GPG-KEY-Rocky-10", "10/BaseOS/x86_64/os/.treeinfo"}, Match: matchKind(nil, kindOther), Handler: f.handleFile,
		},
	}
	return f.forClasses(all)
}

// forClasses keeps the routes of the classes the format registers and narrows their Classes to those; a route none of whose classes is
// registered is left out.
func (f *Format) forClasses(all []formats.Route) []formats.Route {
	var out []formats.Route
	for _, r := range all {
		if len(r.Classes) > 0 {
			var kept []formats.Class
			for _, c := range r.Classes {
				if slices.Contains(f.classes, c) {
					kept = append(kept, c)
				}
			}
			if len(kept) == 0 {
				continue
			}
			r.Classes = kept
		}
		out = append(out, r)
	}
	return out
}

// Match resolves a method and the escaped repository-relative path to one route (R-RPM-014). A path outside the layout answers 404
// rpm_not_found; a write to a path that only a read serves keeps the platform's 405.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	r, p, err := formats.MatchRoutes(f.routes, method, escapedPath)
	if err != nil && errs.KindOf(err) == errs.NotFound {
		return nil, nil, errs.E(errs.NotFound, errs.CodeRPMNotFound, "The path is not one of this RPM repository.")
	}
	return r, p, err
}

// Classify says how a path behaves (R-RPM-014): a package file is content, which never changes (R-RPM-010), of the package and version
// its name says, since a package is stored under the name rpm gives it (Q-RPM-42; the epoch is no part of a file name); a root's
// repomd.xml and its signature are documents of the root, generated in a local and a virtual repository and fetched with the remote's
// period otherwise (R-RPM-016); a metadata file whose name carries its SHA-256 is content; the keys are Quader's own; an attached
// document (R-RPM-011) is a document a new upload replaces; a member path is what the member's path is, at any depth; any other file of a remote's
// tree is a document of the period (Q-RPM-680).
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	if p.Folder {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	rp, ok := parsePath(p.Path)
	for ok && rp.kind == kindMember {
		rp, ok = parsePath(rp.rest)
	}
	switch {
	case !ok:
		return formats.PathInfo{Kind: formats.PathMetadata}
	case rp.kind == kindPackage:
		info := formats.PathInfo{Kind: formats.Content}
		if name, v, r, _, ok := fileForm(rp.file); ok {
			info.Package, info.Version = name, v+"-"+r
		}
		return info
	case rp.kind == kindKey, isRepoMDKey(rp):
		return formats.PathInfo{Kind: formats.PathComputed}
	case rp.kind == kindRepodata && hashedName(rp.file):
		return formats.PathInfo{Kind: formats.Content}
	}
	return formats.PathInfo{Kind: formats.PathMetadata}
}

// PackageDocumentPath reports ok false for every name: an RPM repository has no document per package, only the metadata of its roots
// (R-RPM-001).
func (f *Format) PackageDocumentPath(string) (formats.Path, bool) { return formats.Path{}, false }
