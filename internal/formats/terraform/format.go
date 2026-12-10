// Package terraform is the format of the Terraform and OpenTofu registries (formats/terraform.md): a local repository takes module
// archives through PUT upload/modules/<ns>/<name>/<system>/<version> and answers the module registry protocol below
// /api/terraform/{project}/{key}/v1/modules/ and the service discovery document .well-known/terraform.json (R-TF-001 to R-TF-005).
//
// A package is a module, "<ns>/<name>/<system>" in lower case; a version is a semantic version 2.0.0 without build metadata. A version is
// one archive, stored byte for byte at modules/<ns>/<name>/<system>/<version>/archive.<zip|tar.gz>; the side tables tf_versions, tf_files
// and tf_tombstones keep its row, its file and the number of a deleted version through the data port (internal/formatdata/terraform).
// The version list is rendered from the generic version rows; the download answer is 204 with X-Terraform-Get naming the archive
// (Q-TF-5). The HCL is not parsed (Q-TF-16).
package terraform

import (
	"net/http"
	"reflect"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ID is the format name.
const ID formats.ID = "terraform"

// Layout is the name of the format's one layout.
const Layout = "terraform"

// The clients (R-TF-001, Q-TF-4).
const (
	ClientTerraform = "terraform"
	ClientTofu      = "tofu"
)

// The route names (R-TF-002, R-TF-004, R-TF-005).
const (
	RouteDiscovery      = "terraform.discovery.get"
	RouteModuleVersions = "terraform.module.versions"
	RouteModuleDownload = "terraform.module.download"
	RouteModuleArchive  = "terraform.module.archive"
	RouteModuleUpload   = "terraform.module.upload"
)

// The route parameters.
const (
	paramNamespace = "namespace"
	paramName      = "name"
	paramSystem    = "system"
	paramVersion   = "version"
	paramArchive   = "archive"
)

// DiscoveryPath is the path of the service discovery document below the repository (R-TF-002); a host bound to the repository serves
// it at its root.
const DiscoveryPath = ".well-known/terraform.json"

// Format implements formats.Format for the Terraform registries.
type Format struct{ formats.Base }

var _ formats.Format = Format{}

// Descriptor returns the catalog entry of R-TF-001.
func (Format) Descriptor() formats.Descriptor {
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID:               ID,
			DisplayName:      "Terraform",
			Classes:          []formats.Class{formats.Local},
			Layout:           Layout,
			ProtocolBasePath: "/api/terraform/{project}/{key}/",
			PatternSubject:   formats.SubjectName,
			PackageNames:     true,
			// A claim of acme covers acme's modules (R-TF-003, authorization.md R-AUTHZ-018).
			Namespaces: &catalog.NamespaceRule{Kind: catalog.NamespaceNamespace, Separator: "/"},
			// A local repository holds package ownership enforced until its document says otherwise (R-AUTHZ-018).
			OwnershipDefault: catalog.OwnershipEnforce,
			// The clients show the status of a refusal; the body is problem details for a person who asks with curl (R-TF-010).
			Bastion: catalog.BastionFacts{ErrorShape: catalog.ShapeProblem},
			// Service discovery is read at the root of a host bound to the repository (R-TF-002, endpoints.md R-EP-006); the route of
			// the same template answers it there and by path below the repository's address.
			BoundPaths: []string{"/" + DiscoveryPath},
		},
		ContractVersion: formats.ContractVersion,
		Names:           names{},
		Clients: []formats.Client{
			{ID: ClientTerraform, DisplayName: "Terraform"},
			{ID: ClientTofu, DisplayName: "OpenTofu"},
		},
		PropertyPrefix: "terraform.",
		DataPort:       reflect.TypeFor[Store](),
		// A fetch of a version is the fetch of its archive (R-API-079); the version list and the download answer are documents.
		VersionFetch: formats.FetchLeadFile,
		// A module is small: a pass over its entries inflates at most 1 GiB, and no entry is read into memory.
		Limits: untrusted.Limits{Entries: 10_000, Ratio: 100, StreamBytes: 1 << 30},
	}
}

// Routes are the requests of the module registry protocol and of the publish (R-TF-002, R-TF-004, R-TF-005). A HEAD reaches the GET
// route of its path.
func (f Format) Routes() []formats.Route {
	return []formats.Route{
		{
			Name: RouteDiscovery, Method: http.MethodGet, Template: "/.well-known/terraform.json", Examples: []string{DiscoveryPath},
			Action: formats.ActionRead, Kind: formats.Computed, Handler: f.discovery,
		},
		{
			Name: RouteModuleVersions, Method: http.MethodGet, Template: "/v1/modules/{namespace}/{name}/{system}/versions",
			Examples: []string{"v1/modules/acme/network/aws/versions", "v1/modules/Acme/Network/aws/versions"},
			Action:   formats.ActionRead, Kind: formats.Metadata, Handler: f.versions, Match: matchModule(fileVersions, false),
		},
		{
			Name: RouteModuleDownload, Method: http.MethodGet, Template: "/v1/modules/{namespace}/{name}/{system}/{version}/download",
			Examples: []string{"v1/modules/acme/network/aws/1.2.0/download"},
			Action:   formats.ActionRead, Kind: formats.Volatile, Handler: f.download, Match: matchModule(fileDownload, true),
		},
		{
			Name: RouteModuleArchive, Method: http.MethodGet, Template: "/v1/modules/{namespace}/{name}/{system}/{version}/{archive}",
			Examples: []string{"v1/modules/acme/network/aws/1.2.0/archive.tar.gz", "v1/modules/acme/network/aws/1.2.0/archive.zip"},
			Action:   formats.ActionRead, Kind: formats.Download, Handler: f.archive, Match: matchArchive,
			// The clients fetch the URL of X-Terraform-Get without a credential (R-TF-005, endpoints.md R-EP-021).
			DownloadGrant: true,
		},
		{
			Name: RouteModuleUpload, Method: http.MethodPut, Template: "/upload/modules/{namespace}/{name}/{system}/{version}",
			Examples: []string{"upload/modules/acme/network/aws/1.2.0", "upload/modules/acme/network/aws/v1.3.0"},
			Action:   formats.ActionDeploy, Kind: formats.Upload, Handler: f.upload, Match: matchUpload,
		},
	}
}

// Match resolves a request to one of the routes.
func (f Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.Routes(), method, escapedPath)
}

// moduleParams reads v1/modules/<ns>/<name>/<system>[/<version>]/<last> with the grammars of R-TF-003. The path is still escaped: a
// segment that holds a percent sign is outside every grammar, so it matches nothing.
func moduleParams(escaped string, withVersion bool) (formats.Params, string, bool) {
	rest, ok := strings.CutPrefix(escaped, protocolV1+dirModules+"/")
	if !ok {
		return nil, "", false
	}
	seg := strings.Split(rest, "/")
	want := 4
	if withVersion {
		want = 5
	}
	if len(seg) != want {
		return nil, "", false
	}
	if _, ok := ParseModule(seg[0], seg[1], seg[2]); !ok {
		return nil, "", false
	}
	p := formats.Params{paramNamespace: seg[0], paramName: seg[1], paramSystem: seg[2]}
	if withVersion {
		if !version.Valid(seg[3]) {
			return nil, "", false
		}
		p[paramVersion] = seg[3]
	}
	return p, seg[len(seg)-1], true
}

func matchModule(last string, withVersion bool) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		p, got, ok := moduleParams(escaped, withVersion)
		return p, ok && got == last
	}
}

func matchArchive(escaped string) (formats.Params, bool) {
	p, last, ok := moduleParams(escaped, true)
	if !ok {
		return nil, false
	}
	switch last {
	case archiveFile(ArchiveZip):
		p[paramArchive] = ArchiveZip
	case archiveFile(ArchiveTarGz):
		p[paramArchive] = ArchiveTarGz
	default:
		return nil, false
	}
	return p, true
}

// matchUpload takes any four plain segments after upload/modules/: the handler checks them against the grammars and answers 422 with
// the rule (R-TF-004). A segment that is no plain word (a percent sign, a dot segment) matches nothing.
func matchUpload(escaped string) (formats.Params, bool) {
	rest, ok := strings.CutPrefix(escaped, "upload/"+dirModules+"/")
	if !ok {
		return nil, false
	}
	seg := strings.Split(rest, "/")
	if len(seg) != 4 {
		return nil, false
	}
	for _, s := range seg {
		if !plainSegment(s) {
			return nil, false
		}
	}
	return formats.Params{paramNamespace: seg[0], paramName: seg[1], paramSystem: seg[2], paramVersion: seg[3]}, true
}

// plainSegment is a segment of ASCII letters, digits, ".", "-", "_" and "+" that is no dot segment, at most 128 bytes: a version with
// build metadata reaches the handler, which names the rule it breaks.
func plainSegment(s string) bool {
	if s == "" || s == "." || s == ".." || len(s) > version.MaxLength {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; !alnum(c) && c != '.' && c != '-' && c != '_' && c != '+' {
			return false
		}
	}
	return true
}

// Classify says what a canonical path is (R-TF-004, R-TF-005): an archive of the layout is content of its module and version, a version
// list is the metadata of its module, a download answer is volatile, the discovery document and the root are computed; every other
// path is metadata of no package, which costs a refetch and never freezes a list.
func (Format) Classify(p formats.Path) formats.PathInfo {
	if s, ok := ParsePath(p.Path); ok && !p.Folder {
		switch {
		case s.Archive != "":
			return formats.PathInfo{Kind: formats.Content, Package: s.Package, Version: s.Version}
		case s.Document == fileDownload:
			return formats.PathInfo{Kind: formats.PathVolatile, Package: s.Package, Version: s.Version}
		default:
			return formats.PathInfo{Kind: formats.PathMetadata, Package: s.Package}
		}
	}
	if p.Path == "" || p.Path == DiscoveryPath {
		return formats.PathInfo{Kind: formats.PathComputed}
	}
	pkg, ver := folderOf(p.Path)
	return formats.PathInfo{Kind: formats.PathMetadata, Package: pkg, Version: ver}
}

// folderOf is the module and the version a path below modules/ lies in, folder or not: modules/<ns>/<name>/<system> is the module's
// folder, a segment after it that is a version is that version's folder. A pattern that names a version's folder or a file in it is
// refused as a path inside a package (R-AUTHZ-005).
func folderOf(p string) (pkg, ver string) {
	seg := strings.Split(p, "/")
	if len(seg) < 4 || seg[0] != dirModules {
		return "", ""
	}
	m, ok := SplitPackage(strings.Join(seg[1:4], "/"))
	if !ok {
		return "", ""
	}
	if len(seg) > 4 && version.Valid(seg[4]) {
		ver = seg[4]
	}
	return m.Package(), ver
}

// PackageDocumentPath is the version list of a module (R-REPO-029): the document a client reads first.
func (Format) PackageDocumentPath(name string) (formats.Path, bool) {
	if _, ok := SplitPackage(name); !ok {
		return formats.Path{}, false
	}
	return formats.Path{Path: VersionsDocumentPath(name)}, true
}

// PackageDocumentRewrite implements formats.DocumentRewriter: PackageDocumentPath as the rule a statement of the database applies.
func (Format) PackageDocumentRewrite() []catalog.Rewrite {
	return []catalog.Rewrite{
		{Pattern: `(?s)^([0-9a-z][0-9a-z_-]{0,62}[0-9a-z]|[0-9a-z])/([0-9a-z][0-9a-z_-]{0,62}[0-9a-z]|[0-9a-z])/([0-9a-z]{1,64})$`, Replacement: dirModules + `/\1/\2/\3/` + fileVersions},
	}
}

// IngestOptions: an archive is stored as it came, with no digest announced beforehand.
func (Format) IngestOptions(*formats.Request) formats.IngestOptions {
	return formats.IngestOptions{MediaType: MediaTypeOf(ArchiveTarGz)}
}

// MediaTypeOf is the media type stored with an archive.
func MediaTypeOf(typ string) string {
	if typ == ArchiveZip {
		return "application/zip"
	}
	return "application/gzip"
}
