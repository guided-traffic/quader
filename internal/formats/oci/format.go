// Package oci is the OCI and Docker registry format (R-OCI-001 to R-OCI-035): the distribution API below
// /v2/<projectKey>/<repoKey>/, the grammars of keys, names, tags and digests, the storage layout of manifests, tags and blobs,
// the settings of a repository and the native error shape. One format, `oci`, serves Docker image manifests and OCI content
// alike (Q-OCI-1). It is the format that declares the registry root: its client address is the root of a host, and the three
// repository-less routes below /v2/ (the version check, the catalog and the token endpoint) belong to the core (Q-OCI-4).
//
// Like every format it imports the format contract and almost nothing else (R-ARCH-008): its tables are reached through the
// [Store] port and its generic package rows through the PackageWriter of the hook. The leaf package rows holds the values of the
// data port.
//
// The format registers the classes local, remote and virtual: the local handlers (manifests, blobs, uploads and the mount, the
// tags list, referrers, deletes), the remote adapter with its token handshake, revalidation and mirror lister, and the virtual
// adapter that walks the members. docs/developer/oci.md is the contributor's map of the package.
package oci

import (
	"reflect"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ID is the format name.
const ID formats.ID = "oci"

// DefaultMaxArtifactBytes is the artifact limit of a new remote (R-OCI-051, Q-OCI-305): 150 GiB, the bound of an upload session
// (storage.uploads.max_size), so a model's layer that one Quader takes, another's remote of it fetches. It stands in the field of the
// remote's settings, where an operator lowers it for a remote of images.
const DefaultMaxArtifactBytes int64 = 150 << 30

// Layout is the name of the one layout of the format (R-OCI-007): manifests, tags and blobs live on the canonical paths of its
// storage layout and nowhere else.
const Layout = "oci"

// dockerHubAnonymousPerHour is the anonymous ceiling a remote of Docker Hub starts with while it has no account (usage-and-limits.md
// Q-LIM-17251): half of the 100 pulls Docker Hub allows such an address in six hours, 50, at the 46 upstream requests a first pull
// of an image of 40 layers costs (R-LIM-042), an hour's part of it: 50 × 46 ÷ 6, rounded down.
const dockerHubAnonymousPerHour = 380

// upstreamPresets are the four public registries the owner named (R-OCI-001, R-REPO-062, Q-REPO-321), Docker Hub the default.
// Docker Hub's and GitLab's token services live on a host of their own, which receives the repository's credential (R-OCI-021);
// Quay's and ghcr.io's are on the registry's origin. The host Docker Hub redirects blob downloads to
// (production.cloudfront.docker.com, seen on 2026-11-08 with an anonymous request) is not listed: a redirect is followed whatever
// extraHosts says and carries no credential (R-REPO-039), so listing it would only widen the hosts a realm may name (Q-OCI-125).
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{
		{
			ID: "docker-hub", DisplayName: "Docker Hub", URL: "https://registry-1.docker.io/", Default: true,
			ExtraHosts: []catalog.PresetHost{{Pattern: "auth.docker.io", SendCredentials: true}},
			// Docker Hub counts pulls without an account per public address and allows an account more (Q-UI-1160).
			AccountRaisesLimit: true, AnonymousRequestsPerHour: dockerHubAnonymousPerHour,
			// The Hub API answers the search, a namespace's images and a tag's facts (remote-curation.md R-CUR-008, R-OCI-038); it gets no
			// credential.
			CatalogueHosts: []catalog.PresetHost{{Pattern: hubAPI}},
		},
		{ID: "quay", DisplayName: "Quay", URL: "https://quay.io/"},
		{ID: "ghcr", DisplayName: "GitHub (ghcr.io)", URL: "https://ghcr.io/"},
		{
			ID: "gitlab", DisplayName: "GitLab", URL: "https://registry.gitlab.com/",
			ExtraHosts: []catalog.PresetHost{{Pattern: "gitlab.com", SendCredentials: true}},
			// The project API lists a public project's images (R-OCI-038); the catalogue sends it no credential, whether a registry
			// credential is accepted there was not tried.
			CatalogueHosts: []catalog.PresetHost{{Pattern: gitlabAPI}},
		},
	}
}

// MaxDocumentBytes bounds a manifest, a tags list or a catalog held in memory (R-OCI-020).
const MaxDocumentBytes = MaxManifestBytes

// Format implements formats.Format for OCI.
type Format struct {
	formats.Base
	routes   []formats.Route
	exposure *exposure
}

var _ formats.Format = (*Format)(nil)

// New creates the format.
func New() *Format {
	f := &Format{exposure: newExposure()}
	f.routes = f.buildRoutes()
	return f
}

// Descriptor returns the catalog entry of R-OCI-001 and the contract facts.
//
// The format registers the classes local, remote and virtual. The facts that only a remote repository reads (the upstream, the extra
// hosts, the periods) were declared from the start, so the catalog answers for the whole format.
func (f *Format) Descriptor() formats.Descriptor {
	metadataTTL, notFoundTTL, maxArtifact := 300, 300, DefaultMaxArtifactBytes
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID:               ID,
			DisplayName:      "OCI (Docker)",
			Classes:          []formats.Class{formats.Local, formats.Remote, formats.Virtual},
			Layout:           Layout,
			ProtocolBasePath: catalog.RegistryRootBasePath,
			RegistryRoot:     true,
			// A Helm chart's README, read from its content layer, is wiki content (R-OCI-042, R-AUTHZ-034); a registry serves no
			// documentation apart from the blobs.
			Wiki:            true,
			UpstreamPresets: upstreamPresets(),
			// The upstream test requests /v2/, the version check of the distribution API; a registry answers it 401 with a Bearer
			// challenge, which reads as reachable (R-REPO-024).
			ProbePath:                 "v2/",
			ProbeChallengeReachable:   true,
			DefaultMetadataTTLSeconds: &metadataTTL,
			DefaultNotFoundTTLSeconds: &notFoundTTL,
			DefaultMaxArtifactBytes:   &maxArtifact,
			ChecksumAlwaysVerified:    true,
			PatternSubject:            formats.SubjectName,
			PackageNames:              true,
			// Every path prefix of an image, "team" and "team/app" of "team/app/image", has a page of its own (R-UI-220, Q-UI-1290).
			Namespaces:      &catalog.NamespaceRule{Kind: catalog.NamespacePath, Separator: "/", Nested: true},
			PriorityMembers: true,
			PinsAndClaims:   true,
			// Writes pass the ownership check with the image name as the package (R-OCI-006).
			OwnershipDefault: catalog.OwnershipEnforce,
			SettingsSchema:   settingsSchema,
			// A Bastion's cached answer replays the registry's own headers (bastion.md R-BAS-053): the digest a HEAD of a tag
			// resolves, the API version every answer below /v2/ names (R-OCI-003), the filter a referrers list applied and the
			// Link of the next page of a tags list. Canonical names, as net/http writes them (Q-BAS-182).
			// The refusals are the distribution's error list, which docker and podman print the message of (R-OCI-008). The token
			// service's POST is the registry root's read route with a body, which the handshake's table adds for the format that
			// declares the registry root; no route of the format itself reads with a body.
			Bastion: catalog.BastionFacts{
				ReplayHeaders: []string{"Docker-Content-Digest", "Docker-Distribution-Api-Version", "Oci-Filters-Applied", "Link"},
				ErrorShape:    catalog.ShapeDistribution,
			},
			// A blob and a manifest by digest are answered from the remote engine's answer, so the remote can pass them through; a tag's
			// manifest stays stored as metadata (R-REPO-044, Q-OCI-352).
			PassThrough: true,
		},
		ContractVersion: formats.ContractVersion,
		// A tag is copied under another image name and tag: the closure names the renamed tag item (R-OCI-059, Q-STOR-771).
		CopyRenames: true,
		// A pull fetches a tag's manifest by the tag or, after a HEAD, by its digest (R-API-079, Q-OCI-222).
		VersionFetch: formats.FetchDocument,
		// The manifest of a tag, a HEAD by digest and a HEAD of a blob name one image or file without fetching it (R-REPO-065,
		// Q-OCI-224); probe.go.
		Probes: probes(),
		// The upstream catalogue (remote-curation.md R-CUR-007, formats/oci.md R-OCI-038): the operators' APIs of the presets (Docker Hub,
		// Quay, GitLab), the tags list of every registry and the catalog of one without a preset (catalogue.go). The levels are a
		// namespace (Docker Hub, Quay) or a project (GitLab), whichever the repository's preset has.
		Catalogue:        formats.CatalogueDeclaration{Lookup: true, Search: true, Levels: []string{"namespace"}},
		VersionCanon:     versionCanon{},
		DownloadUnit:     formats.DownloadUnitImage, // an image with everything that belongs to it (R-OPS-049)
		Names:            names{},
		PropertyPrefix:   "oci.",
		Clients:          clients(),
		MaxDocumentBytes: MaxDocumentBytes,
		// Every digest is the SHA-256 of the bytes it names, so a fill verifies whatever the checksum policy says (R-REPO-041).
		VerifyAnnouncedDigests: true,
		// A manifest is read within 4 MiB, 32 levels of nesting and 100,000 JSON values (R-OCI-020).
		Limits:   untrusted.Limits{JSONDepth: 32, JSONMembers: 100_000},
		DataPort: reflect.TypeFor[Store](),
		// The tag or the manifest a push, a copy or a move was about is journaled; its layers are found from it (linker.go, Q-OCI-358).
		StoredJournal: true,
	}
}

// versionCanon is the canonical form of an OCI version (R-CUR-006, Q-CUR-10): the version is the tag, taken as given; a digest is
// no version.
type versionCanon struct{}

func (versionCanon) Canonical(v string) (string, bool) { return v, ValidTag(v) }

// Routes returns the endpoint map of R-OCI-009 to R-OCI-018.
func (f *Format) Routes() []formats.Route { return f.routes }

// Match resolves a method and the escaped repository-relative path to one route.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.routes, method, escapedPath)
}
