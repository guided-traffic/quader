// Package terraform is the format of the Terraform and OpenTofu registries (formats/terraform.md): a local repository takes module
// archives through PUT upload/modules/<ns>/<name>/<system>/<version> and provider releases through PUT
// upload/providers/<ns>/<type>/<version>, and answers the module and provider registry protocols below
// /api/terraform/{project}/{key}/v1/, the service discovery document .well-known/terraform.json and the repository's public signing keys
// at signing-key.asc (R-TF-001 to R-TF-008).
//
// A package is a module, "<ns>/<name>/<system>", or a provider, "<ns>/<type>", in lower case; a version is a semantic version 2.0.0
// without build metadata. A module version is one archive, stored byte for byte at modules/<ns>/<name>/<system>/<version>/archive.<zip|tar.gz>;
// the download answer is 204 with X-Terraform-Get naming it (Q-TF-5). A provider version is its zips, the SHA256SUMS Quader renders from
// its own digests and the signature the repository's key makes over it, stored at providers/<ns>/<type>/<version>/, with the publisher's
// own files kept below publisher/ and never served (Q-TF-8). The side tables tf_versions, tf_files, tf_tombstones and tf_signing_keys keep
// the rows, the files, the number of a deleted version and the key through the data port (internal/formatdata/terraform). The version
// lists and the download answers are rendered from the generic version rows. The HCL is not parsed (Q-TF-16).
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

	RouteProviderVersions = "terraform.provider.versions"
	RouteProviderDownload = "terraform.provider.download"
	RouteProviderFile     = "terraform.provider.file"
	RouteProviderUpload   = "terraform.provider.upload"
	RouteSigningKey       = "terraform.signing_key.get"
)

// The route parameters.
const (
	paramNamespace = "namespace"
	paramName      = "name"
	paramSystem    = "system"
	paramVersion   = "version"
	paramArchive   = "archive"
	paramType      = "type"
	paramOS        = "os"
	paramArch      = "arch"
	paramFile      = "file"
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
		{
			Name: RouteProviderVersions, Method: http.MethodGet, Template: "/v1/providers/{namespace}/{type}/versions",
			Examples: []string{"v1/providers/acme/inventory/versions", "v1/providers/Acme/Inventory/versions"},
			Action:   formats.ActionRead, Kind: formats.Metadata, Handler: f.providerVersions, Match: matchProviderVersions,
		},
		{
			Name: RouteProviderDownload, Method: http.MethodGet, Template: "/v1/providers/{namespace}/{type}/{version}/download/{os}/{arch}",
			Examples: []string{"v1/providers/acme/inventory/0.3.0/download/linux/amd64"},
			Action:   formats.ActionRead, Kind: formats.Volatile, Handler: f.providerDownload, Match: matchProviderDownload,
		},
		{
			Name: RouteProviderFile, Method: http.MethodGet, Template: "/v1/providers/{namespace}/{type}/{version}/{file}",
			Examples: []string{
				"v1/providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_linux_amd64.zip",
				"v1/providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_SHA256SUMS",
				"v1/providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_SHA256SUMS.sig",
				"v1/providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_SHA256SUMS.F31B10CF819D2DA4.sig",
			},
			Action: formats.ActionRead, Kind: formats.Download, Handler: f.serveProviderFile, Match: matchProviderFile,
			// The clients fetch the three URLs of the download answer without a credential (R-TF-007, endpoints.md R-EP-021).
			DownloadGrant: true,
		},
		{
			Name: RouteProviderUpload, Method: http.MethodPut, Template: "/upload/providers/{namespace}/{type}/{version}",
			Examples: []string{"upload/providers/acme/inventory/0.3.0", "upload/providers/acme/inventory/v0.4.0"},
			Action:   formats.ActionDeploy, Kind: formats.Upload, Handler: f.providerUpload, Match: matchProviderUpload,
		},
		{
			Name: RouteSigningKey, Method: http.MethodGet, Template: "/" + SigningKeyPath, Examples: []string{SigningKeyPath},
			Action: formats.ActionRead, Kind: formats.Computed, Handler: f.signingKey,
		},
	}
}

// providerParams reads v1/providers/<ns>/<type>/<rest…> with the grammars of R-TF-003: the parameters and the segments after the type.
func providerParams(escaped string) (formats.Params, []string, bool) {
	rest, ok := strings.CutPrefix(escaped, protocolV1+dirProviders+"/")
	if !ok {
		return nil, nil, false
	}
	seg := strings.Split(rest, "/")
	if len(seg) < 3 {
		return nil, nil, false
	}
	if _, ok := ParseProvider(seg[0], seg[1]); !ok {
		return nil, nil, false
	}
	return formats.Params{paramNamespace: seg[0], paramType: seg[1]}, seg[2:], true
}

func matchProviderVersions(escaped string) (formats.Params, bool) {
	p, rest, ok := providerParams(escaped)
	return p, ok && len(rest) == 1 && rest[0] == fileVersions
}

func matchProviderDownload(escaped string) (formats.Params, bool) {
	p, rest, ok := providerParams(escaped)
	if !ok || len(rest) != 4 || !version.Valid(rest[0]) || rest[1] != fileDownload ||
		!providerPlatformWord.MatchString(rest[2]) || !providerPlatformWord.MatchString(rest[3]) {
		return nil, false
	}
	p[paramVersion], p[paramOS], p[paramArch] = rest[0], rest[2], rest[3]
	return p, true
}

// matchProviderFile takes a zip, SHA256SUMS and its signature of a version, spelled as the stored names are; the publisher's files
// below publisher/ are no route's.
func matchProviderFile(escaped string) (formats.Params, bool) {
	p, rest, ok := providerParams(escaped)
	if !ok || len(rest) != 2 || !version.Valid(rest[0]) {
		return nil, false
	}
	pr := Provider{Namespace: p.Get(paramNamespace), Type: p.Get(paramType)}
	if _, keyed := resignedKeyID(pr.Release(rest[0]), rest[1]); !keyed {
		s, ok := ParseProviderPath(ProviderFilePath(pr.Package(), rest[0], rest[1]))
		if !ok || s.File == "" || s.Publisher {
			return nil, false
		}
	}
	p[paramVersion], p[paramFile] = rest[0], rest[1]
	return p, true
}

// matchProviderUpload takes any three plain segments after upload/providers/: the handler checks them and answers 422 with the rule.
func matchProviderUpload(escaped string) (formats.Params, bool) {
	rest, ok := strings.CutPrefix(escaped, "upload/"+dirProviders+"/")
	if !ok {
		return nil, false
	}
	seg := strings.Split(rest, "/")
	if len(seg) != 3 {
		return nil, false
	}
	for _, s := range seg {
		if !plainSegment(s) {
			return nil, false
		}
	}
	return formats.Params{paramNamespace: seg[0], paramType: seg[1], paramVersion: seg[2]}, true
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
	if s, ok := ParseProviderPath(p.Path); ok && !p.Folder {
		switch {
		case s.File != "":
			return formats.PathInfo{Kind: formats.Content, Package: s.Package, Version: s.Version}
		case s.Document == fileDownload:
			return formats.PathInfo{Kind: formats.PathVolatile, Package: s.Package, Version: s.Version}
		default:
			return formats.PathInfo{Kind: formats.PathMetadata, Package: s.Package}
		}
	}
	if p.Path == "" || p.Path == DiscoveryPath || p.Path == SigningKeyPath {
		return formats.PathInfo{Kind: formats.PathComputed}
	}
	pkg, ver := folderOf(p.Path)
	if pkg == "" {
		pkg, ver = providerFolderOf(p.Path)
	}
	// A rotation's signature (R-TF-021) is the content of its version as the version's own signature is, though no item holds it.
	if seg := strings.Split(p.Path, "/"); ver != "" && len(seg) == 5 && !p.Folder {
		if pr, ok := SplitProvider(pkg); ok {
			if _, keyed := resignedKeyID(pr.Release(ver), seg[4]); keyed {
				return formats.PathInfo{Kind: formats.Content, Package: pkg, Version: ver}
			}
		}
	}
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

// PackageDocumentPath is the version list of a module or a provider (R-REPO-029): the document a client reads first.
func (Format) PackageDocumentPath(name string) (formats.Path, bool) {
	if _, ok := SplitPackage(name); ok {
		return formats.Path{Path: VersionsDocumentPath(name)}, true
	}
	if _, ok := SplitProvider(name); ok {
		return formats.Path{Path: ProviderVersionsPath(name)}, true
	}
	return formats.Path{}, false
}

// PackageDocumentRewrite implements formats.DocumentRewriter: PackageDocumentPath as the rule a statement of the database applies.
func (Format) PackageDocumentRewrite() []catalog.Rewrite {
	return []catalog.Rewrite{
		{Pattern: `(?s)^([0-9a-z][0-9a-z_-]{0,62}[0-9a-z]|[0-9a-z])/([0-9a-z][0-9a-z_-]{0,62}[0-9a-z]|[0-9a-z])/([0-9a-z]{1,64})$`, Replacement: dirModules + `/\1/\2/\3/` + fileVersions},
		// A provider: the grammar's "no --" is left to the names, which never store one; the pattern only tells the two kinds apart.
		{Pattern: `(?s)^([0-9a-z][0-9a-z_-]{0,62}[0-9a-z]|[0-9a-z])/([0-9a-z][0-9a-z-]{0,62}[0-9a-z]|[0-9a-z])$`, Replacement: dirProviders + `/\1/\2/` + fileVersions},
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
