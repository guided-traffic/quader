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
	"github.com/guided-traffic/quader/internal/formats/terraform/moduledoc"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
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
	RouteProviderZip      = "terraform.provider.zip"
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
	metadataTTL, notFoundTTL := 600, 300
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID:          ID,
			DisplayName: "Terraform",
			Classes:     []formats.Class{formats.Local, formats.Remote, formats.Virtual},
			// A virtual repository orders its members and protects a name with pin rules and namespace claims, applied to module and
			// provider names alike (R-TF-020, repositories-and-proxy.md R-REPO-022, R-REPO-023).
			PriorityMembers: true,
			PinsAndClaims:   true,
			// The documentation a provider publish carries is wiki content (R-TF-023, R-AUTHZ-034); the protocol serves none of it.
			Wiki: true,
			// A remote fetches a module's source where the upstream's download answer points: over SSH and from S3 and GCS with the
			// access of remote.sources (R-TF-017, Q-TF-105 to Q-TF-107).
			SourceAccess: true,
			// The public registries as one-click choices (R-TF-018): the hosts their download answers name for the zips, SHA256SUMS
			// and its signature (releases.hashicorp.com, github.com), and codeload.github.com, where a remote fetches a module whose
			// location names a GitHub repository. None receives the credential of the remote. The host a GitHub release redirects to is
			// not listed: no answer names it, and a redirect is followed without the credential (R-REPO-039, Q-TF-8650). The Terraform Registry's terms bound it to a cache of what
			// is installed (Q-TF-13); no format of Quader mirrors a provider registry whole.
			UpstreamPresets: []catalog.UpstreamPreset{
				{
					ID: PresetTerraformRegistry, DisplayName: "Terraform Registry", URL: "https://registry.terraform.io/", Default: true,
					ExtraHosts: []catalog.PresetHost{
						{Pattern: "releases.hashicorp.com"},
						{Pattern: "github.com"},
						{Pattern: "codeload.github.com"},
					},
				},
				{
					// api.opentofu.org serves the registry's provider documentation, which a remote fetches (R-TF-024).
					ID: PresetOpenTofuRegistry, DisplayName: "OpenTofu Registry", URL: "https://registry.opentofu.org/",
					ExtraHosts: []catalog.PresetHost{
						{Pattern: "api.opentofu.org"},
						{Pattern: "github.com"},
						{Pattern: "codeload.github.com"},
					},
				},
			},
			// The connection test reads the upstream's service discovery document (R-TF-018).
			ProbePath: DiscoveryPath,
			// 600 s for the discovery document, the version lists and the download answers, 300 s for a version the upstream does not
			// have (Q-TF-42).
			DefaultMetadataTTLSeconds: &metadataTTL,
			DefaultNotFoundTTLSeconds: &notFoundTTL,
			// A zip is compared with the SHA-256 of the verified SHA256SUMS whatever integrity.checksumPolicy says (Q-TF-14).
			ChecksumAlwaysVerified: true,
			Layout:                 Layout,
			ProtocolBasePath:       "/api/terraform/{project}/{key}/",
			PatternSubject:         formats.SubjectName,
			PackageNames:           true,
			// A claim of acme covers acme's modules (R-TF-003, authorization.md R-AUTHZ-018).
			Namespaces: &catalog.NamespaceRule{Kind: catalog.NamespaceNamespace, Separator: "/"},
			// A local repository holds package ownership enforced until its document says otherwise (R-AUTHZ-018).
			OwnershipDefault: catalog.OwnershipEnforce,
			// The clients show the status of a refusal; the body is problem details for a person who asks with curl (R-TF-010).
			Bastion: catalog.BastionFacts{ErrorShape: catalog.ShapeProblem},
			// Service discovery is read at the root of a host bound to the repository (R-TF-002, endpoints.md R-EP-006); the route of
			// the same template answers it there and by path below the repository's address.
			BoundPaths: []string{"/" + DiscoveryPath},
			// A provider's archive and a module's package are answered from the remote engine's answer, so the remote can pass them through
			// (R-REPO-044, Q-REPO-595).
			PassThrough: true,
		},
		ContractVersion: formats.ContractVersion,
		Names:           names{},
		Clients: []formats.Client{
			{ID: ClientTerraform, DisplayName: "Terraform"},
			{ID: ClientTofu, DisplayName: "OpenTofu"},
		},
		// The discovery document, a list of versions, a download answer, SHA256SUMS with its signature and the provider documentation.
		MaxDocumentBytes: maxUpstreamDocument,
		PropertyPrefix:   "terraform.",
		// A provider zip's platform and h1: hash, and the subdirectory of a remote's module archive, are the file's own; the version shows
		// kind, namespace and type (Q-UI-2065, Q-TF-99).
		FileProperties: []string{"terraform.arch", "terraform.h1", "terraform.os", rows.PropertySubdirectory},
		DataPort:       reflect.TypeFor[Store](),
		// A fetch of a version is the fetch of its archive (R-API-079); the version list and the download answer are documents.
		VersionFetch: formats.FetchLeadFile,
		// A module is small: a pass over its entries inflates at most 1 GiB, and no entry but its README is read into memory; the reindex
		// reads a stored archive with the same bounds (R-TF-022).
		Limits: moduledoc.Limits,
		// A remote's zip is fetched against the SHA-256 its verified SHA256SUMS names (R-TF-016).
		VerifyAnnouncedDigests: true,
		// A HEAD of a zip names one platform's file and fetches none of it (R-REPO-065). The version document names every platform of a
		// version and is read before every install, so it is no probe: a background download of all platforms would follow each.
		Probes: []formats.ProbeRoute{{Route: RouteMirrorArchive, Method: http.MethodHead, What: "a HEAD of a provider zip", File: true}},
		// The upstream catalogue (remote-curation.md R-CUR-007): the lookup of a package's versions by its address; the registry
		// protocols have neither a search nor levels.
		Catalogue: formats.CatalogueDeclaration{
			Lookup:   true,
			NoSearch: "The registry protocols have no search; enter an address, such as registry.terraform.io/hashicorp/null.",
			NoLevels: "An address names its host, namespace and type at once; enter all three.",
		},
		VersionCanon: versionCanon{},
		// One platform's zip is what a person asked for (R-OPS-049).
		DownloadUnit: formats.DownloadUnitFile,
	}
}

// The ids of the upstream presets (R-TF-018), the keys of their well-known repositories in the project upstream (R-REPO-066).
const (
	PresetTerraformRegistry = "terraform-registry"
	PresetOpenTofuRegistry  = "opentofu-registry"
)

// versionCanon is the canonical form of a version (R-CUR-006): the semantic version as the protocol writes it, a leading "v" dropped.
type versionCanon struct{}

func (versionCanon) Canonical(v string) (string, bool) {
	v = strings.TrimPrefix(v, "v")
	return v, version.Valid(v)
}

// Routes are the requests of the module registry protocol and of the publish (R-TF-002, R-TF-004, R-TF-005). A HEAD reaches the GET
// route of its path.
func (f Format) Routes() []formats.Route {
	routes := []formats.Route{
		{
			Name: RouteDiscovery, Method: http.MethodGet, Template: "/.well-known/terraform.json", Examples: []string{DiscoveryPath},
			Action: formats.ActionRead, Kind: formats.Computed, Handler: f.discovery, AnswersAnonymous: true,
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
			Name: RouteProviderZip, Method: http.MethodGet, Template: "/v1/providers/{namespace}/{type}/{version}/{file}",
			Examples: []string{"v1/providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_linux_amd64.zip"},
			Action:   formats.ActionRead, Kind: formats.Download, Handler: f.serveProviderFile, Match: matchProviderFile(true),
			// The clients fetch the three URLs of the download answer without a credential (R-TF-007, endpoints.md R-EP-021).
			DownloadGrant: true,
			ClientDigest: formats.ClientDigest{
				Checks:  true,
				Against: "shasum of the download answer and the zip's line of SHA256SUMS, whose signature the clients verify with the answer's key",
				Evidence: "both clients authenticate the zip before they unpack it, its SHA-256 against shasum and against its line of the " +
					"verified SHA256SUMS (formats/terraform.md R-TF-007, the install flow); Terraform 1.5.7, the newest Terraform and the newest " +
					"OpenTofu refuse a zip altered in the bucket (TestTerraformProviders of the e2e set terraform)",
			},
		},
		{
			Name: RouteProviderFile, Method: http.MethodGet, Template: "/v1/providers/{namespace}/{type}/{version}/{file}",
			Examples: []string{
				"v1/providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_SHA256SUMS",
				"v1/providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_SHA256SUMS.sig",
				"v1/providers/acme/inventory/0.3.0/terraform-provider-inventory_0.3.0_SHA256SUMS.F31B10CF819D2DA4.sig",
			},
			Action: formats.ActionRead, Kind: formats.Download, Handler: f.serveProviderFile, Match: matchProviderFile(false),
			// SHA256SUMS and its signatures: no digest the clients know before covers them, so the route declares none (R-STOR-071).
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
	// Every class answers the service discovery, which names what the repository serves. The module protocol is every class's: a remote
	// serves its upstream's modules through it (R-TF-017). The provider protocol is a local and a virtual repository's, the publish and
	// the signing key a local one's: a publish to a virtual repository goes to its deploy target (R-REPO-021), and a virtual repository
	// holds no key (R-TF-020). A remote serves its upstream's providers through the network mirror, as they keep the upstream's host in
	// their address (R-TF-015, Q-TF-11), and so does a virtual one by the provider's host.
	for i := range routes {
		switch routes[i].Name {
		case RouteDiscovery:
		case RouteModuleVersions, RouteModuleDownload, RouteModuleArchive:
			routes[i].Classes = []formats.Class{formats.Local, formats.Remote, formats.Virtual}
		case RouteModuleUpload, RouteProviderUpload, RouteSigningKey:
			routes[i].Classes = []formats.Class{formats.Local}
		default:
			routes[i].Classes = []formats.Class{formats.Local, formats.Virtual}
		}
	}
	return append(routes, f.mirrorRoutes()...)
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

// matchProviderFile takes a version's files, spelled as the stored names are: with zip a platform's zip, the one file whose clients
// check a digest (R-STOR-071), without it SHA256SUMS and its signatures. The publisher's files below publisher/ are no route's.
func matchProviderFile(zip bool) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		p, rest, ok := providerParams(escaped)
		if !ok || len(rest) != 2 || !version.Valid(rest[0]) {
			return nil, false
		}
		pr := Provider{Namespace: p.Get(paramNamespace), Type: p.Get(paramType)}
		if _, keyed := resignedKeyID(pr.Release(rest[0]), rest[1]); keyed {
			if zip {
				return nil, false
			}
		} else {
			s, ok := ParseProviderPath(ProviderFilePath(pr.Package(), rest[0], rest[1]))
			if !ok || s.File == "" || s.Publisher || (s.Kind == providerFileZip) != zip {
				return nil, false
			}
		}
		p[paramVersion], p[paramFile] = rest[0], rest[1]
		return p, true
	}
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
			// a version list; a remote's stored download answer is metadata of its version (R-TF-017)
			return formats.PathInfo{Kind: formats.PathMetadata, Package: s.Package, Version: s.Version}
		}
	}
	if s, ok := ParseMirrorPath(p.Path); ok && !p.Folder {
		// A remote's zip is content; the upstream's documents are metadata of their provider, a version's of its version (R-TF-016).
		if s.Kind == providerFileZip {
			return formats.PathInfo{Kind: formats.Content, Package: s.Package, Version: s.Version}
		}
		return formats.PathInfo{Kind: formats.PathMetadata, Package: s.Package, Version: s.Version}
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
	if pkg == "" {
		pkg, ver = mirrorFolderOf(p.Path)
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
	if _, ok := SplitMirrorProvider(name); ok {
		return formats.Path{Path: MirrorVersionsPath(name)}, true
	}
	return formats.Path{}, false
}

// PackageDocumentRewrite implements formats.DocumentRewriter: PackageDocumentPath as the rule a statement of the database applies.
func (Format) PackageDocumentRewrite() []catalog.Rewrite {
	return []catalog.Rewrite{
		{Pattern: `(?s)^([0-9a-z][0-9a-z_-]{0,62}[0-9a-z]|[0-9a-z])/([0-9a-z][0-9a-z_-]{0,62}[0-9a-z]|[0-9a-z])/([0-9a-z]{1,64})$`, Replacement: dirModules + `/\1/\2/\3/` + fileVersions},
		// A provider: the grammar's "no --" is left to the names, which never store one; the pattern only tells the two kinds apart.
		{Pattern: `(?s)^([0-9a-z][0-9a-z_-]{0,62}[0-9a-z]|[0-9a-z])/([0-9a-z][0-9a-z-]{0,62}[0-9a-z]|[0-9a-z])$`, Replacement: dirProviders + `/\1/\2/` + fileVersions},
		// A provider of a remote: its first segment holds a "." or a ":", which no module namespace holds (R-TF-019).
		{Pattern: `(?s)^([0-9a-z.-]*[.:][0-9a-z.:-]*)/([0-9a-z][0-9a-z_-]{0,62}[0-9a-z]|[0-9a-z])/([0-9a-z][0-9a-z-]{0,62}[0-9a-z]|[0-9a-z])$`, Replacement: dirMirror + `/\1/\2/\3/` + fileVersions},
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

// StoredPath implements formats.StoredPather (R-TF-003): a module or a provider route below v1/ addresses the layout's path with the
// address in lower case, a network mirror's index.json the mirror's version list and its zip itself below mirror/, the discovery
// document and the signing key themselves; an upload addresses no path before its archive is read, and a mirror's version document is
// rendered from several stored documents and stands for none. A path of no read route has none.
func (f Format) StoredPath(escaped string) (string, bool) {
	if _, _, err := f.Match(http.MethodGet, escaped); err != nil {
		return "", false
	}
	if escaped == DiscoveryPath || escaped == SigningKeyPath {
		return escaped, true
	}
	if strings.HasPrefix(escaped, mirrorV1) {
		return mirrorStoredPath(escaped)
	}
	rest, ok := strings.CutPrefix(escaped, protocolV1)
	if !ok {
		return "", false
	}
	seg := strings.Split(rest, "/")
	last := 3
	if seg[0] == dirProviders {
		last = 2
	}
	if len(seg) <= last {
		return rest, true
	}
	for i := 1; i <= last; i++ {
		seg[i] = strings.ToLower(seg[i])
	}
	return strings.Join(seg, "/"), true
}

// mirrorStoredPath is the stored path of a network mirror route: index.json is the version list, a zip itself below mirror/, both with
// the address in lower case; a version document stands for none.
func mirrorStoredPath(escaped string) (string, bool) {
	rest, ok := strings.CutPrefix(escaped, mirrorV1)
	if !ok {
		return "", false
	}
	seg := strings.Split(rest, "/")
	if len(seg) < 4 {
		return "", false
	}
	pkg := strings.ToLower(strings.Join(seg[:3], "/"))
	switch {
	case len(seg) == 4 && seg[3] == fileIndexJSON:
		return MirrorVersionsPath(pkg), true
	case len(seg) == 5:
		return MirrorFilePath(pkg, seg[3], seg[4]), true
	}
	return "", false
}
