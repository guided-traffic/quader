// Package nuget is the NuGet v3 format (R-NUGET-001 to R-NUGET-034): the routes below
// /api/nuget/<projectKey>/<repoKey>/v3/, the classification of paths, the settings of a repository, the
// native error shape, the service index, and the write side: the push, the unlist, the relist
// and the delete of a version, the tombstones that keep a removed number from returning, and
// the serve check (handlers_publish.go, handlers_delete.go, hooks.go, hooks_remove.go,
// servecheck.go). The operations behind the other routes - package content, registrations,
// search and autocomplete, and the symbol server - have handler files of their own
// (handlers_*.go); every route of the table has its handler.
//
// Like every format it imports the format contract and almost nothing else (R-ARCH-008): its
// tables are reached through the [Store] port, its generic package rows through the
// PackageWriter of the hook, and the core through Host. The leaf packages hold the parts that
// need no host: id and version (R-NUGET-003), nuspec and nupkg (R-NUGET-005) and rows (the
// values of the data port).
//
// Two kinds of path meet here, and paths.go says which is which: the protocol path a client
// requests ("v3/flatcontainer/…") and the canonical path of an item ("{lower_id}/…").
package nuget

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
	nugetversion "github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ID is the format name.
const ID formats.ID = "nuget"

// Layout is the name of the one layout of the format (R-NUGET-005): a package lives on the
// canonical paths of its storage layout and nowhere else.
const Layout = "nuget"

// MaxDocumentBytes bounds an upstream document held in memory: a registration page of the
// largest package of nuget.org is a few megabytes, so this leaves a wide margin (R-ARCH-028).
const MaxDocumentBytes = 128 << 20

// Format implements formats.Format for NuGet.
type Format struct {
	formats.Base
	routes   []formats.Route
	replicas replicas
	ports    replicas
	exposure *exposure
}

var _ formats.Format = (*Format)(nil)

// New creates the format.
func New() *Format {
	f := &Format{exposure: newExposure()}
	f.routes = f.buildRoutes()
	return f
}

// Descriptor returns the catalog entry of R-NUGET-001 and the contract facts.
//
// The format registers the classes whose adapters exist: local and virtual (Q-NUGET-28,
// Q-NUGET-56); remote joins with its adapter, which is a work package of its own. The facts that only a remote repository
// reads (the upstream, the periods, the checksum rule) are declared now, so the catalog
// answers for the whole format from the start.
func (f *Format) Descriptor() formats.Descriptor {
	metadataTTL, notFoundTTL := 300, 1800
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID:               ID,
			DisplayName:      "NuGet",
			Wiki:             true, // the README is wiki content (R-NUGET-024, R-AUTHZ-034)
			Classes:          []formats.Class{formats.Local, formats.Remote, formats.Virtual},
			Layout:           Layout,
			ProtocolBasePath: "/api/nuget/{project}/{key}/",
			// nuget.org is the one preset of the remote class, with the host family it serves
			// search and symbols from (R-NUGET-014, R-REPO-062). The upstream test requests the
			// service index itself, so there is no probe path (R-REPO-024).
			UpstreamPresets: []catalog.UpstreamPreset{
				{
					ID: "nuget-org", DisplayName: "nuget.org", URL: "https://api.nuget.org/v3/index.json", Default: true,
					// nuget.org's symbol server redirects a found file to Azure's blob storage (measured on 2026-12-07), which a
					// remote of nuget.org must be allowed to follow without its credentials (R-NUGET-022, Q-NUGET-178).
					ExtraHosts: []catalog.PresetHost{{Pattern: "*.nuget.org"}, {Pattern: "*.blob.core.windows.net"}},
					// nuget.org's symbol server, on a host of the family above: a remote of nuget.org answers debuggers' symbol
					// requests from it (R-NUGET-022, Q-NUGET-178), and a remote of another upstream asks none until it is set.
					Settings: json.RawMessage(`{"symbolServerUrl":"` + NuGetOrgSymbolServer + `"}`),
				},
			},
			// 300 s for the service index, version lists, registrations and vulnerability
			// data; the not-found period stays the generic 1800 s (Q-NUGET-2).
			DefaultMetadataTTLSeconds: &metadataTTL,
			DefaultNotFoundTTLSeconds: &notFoundTTL,
			// NuGet v3 announces no content digest, so checksumPolicy: require could only
			// refuse every package (R-NUGET-015, Q-ARCH-269).
			ChecksumRequireUnsupported: true,
			// The layout stores lower_id and lower_version (R-NUGET-005), so a path pattern with an
			// upper-case letter is compared in lower case (Q-AUTHZ-254) and refused where it is written (Q-AUTHZ-253).
			LowerCasePaths:  true,
			PatternSubject:  formats.SubjectName,
			PackageNames:    true,
			PriorityMembers: true,
			PinsAndClaims:   true,
			// A local repository of NuGet holds package ownership enforced until its
			// document says otherwise (R-AUTHZ-018, Q-AUTHZ-2).
			OwnershipDefault: catalog.OwnershipEnforce,
			SettingsSchema:   settingsSchema,
			// A Bastion's own refusals tell a NuGet client at most the wait WriteError tells it (R-NUGET-002, R-BAS-058), in the
			// one line WriteError writes: dotnet prints the status and never a body (measured 2026-11-26), the line serves curl.
			Bastion: catalog.BastionFacts{RetryAfterMax: maxRetryAfter, ErrorShape: catalog.ShapeText, ReplayHeaders: []string{"X-Nuget-Warning"}},
			// A package is answered from the remote engine's answer, so the remote can pass it through; the files embedded in it are
			// answered only from a stored copy (R-REPO-044, Q-NUGET-137).
			PassThrough: true,
		},
		ContractVersion: formats.ContractVersion,
		VersionFetch:    formats.FetchLeadFile, // the .nupkg; the .nuspec and the symbol package beside it are none (R-API-079)
		// The requests that name one version without fetching its .nupkg (R-REPO-065, Q-NUGET-124). The registration index and its
		// pages and the flat container's version list name every version and are none.
		Probes: []formats.ProbeRoute{
			{Route: routeRegistrationLeaf, Method: http.MethodGet, What: "the registration leaf of a version"},
			{Route: routeRegistrationLeaf, Method: http.MethodHead, What: "a HEAD of the registration leaf"},
			{Route: routeNuspec, Method: http.MethodGet, What: "the .nuspec of a version"},
			{Route: routeNuspec, Method: http.MethodHead, What: "a HEAD of the .nuspec"},
			{Route: routeNupkg, Method: http.MethodHead, What: "a HEAD of the .nupkg"},
			{Route: routeV2Download, Method: http.MethodHead, What: "a HEAD of the .nupkg through the v2 feed"},
		},
		// The upstream catalogue (remote-curation.md R-CUR-007, formats/nuget.md R-NUGET-035): the search resource of the service index
		// and an ID's version list with its registration (catalogue.go); IDs have no levels.
		Catalogue: formats.CatalogueDeclaration{
			Lookup:   true,
			Search:   true,
			NoLevels: "NuGet IDs have no levels; search for a prefix with id:.",
		},
		VersionCanon:     versionCanon{},
		DownloadUnit:     formats.DownloadUnitVersion, // a version's files one caller fetches at once (R-OPS-049)
		Names:            names{},
		Clients:          clients(),
		PropertyPrefix:   "nuget.",
		MaxDocumentBytes: MaxDocumentBytes,
		// The bounds R-NUGET-005 and R-ARCH-028 give a .nuspec: 1 MiB and a compression ratio
		// of 100:1. The entry count and the declared sizes of the archive are the
		// nuget.archive settings, which the package reader enforces itself (Q-NUGET-23).
		Limits:         untrusted.Limits{ManifestEntryBytes: 1 << 20, Ratio: 100},
		DataPort:       reflect.TypeFor[Store](),
		RemovalJournal: "a version's publish and deletion are journaled as package.published and package.deleted; the replay writes the tombstone that keeps the version number out of use (R-NUGET-033)",
		// A remote fill replaces a stored document without raising a package row, so it
		// signals the early eviction of merged documents itself (R-REPO-020); every other
		// change of a package is signalled by the writer (Q-ARCH-259).
		NotifyAreas: []string{catalog.MetadataChangedArea},
	}
}

// versionCanon is the canonical form of a NuGet version (R-CUR-006, R-NUGET-035): the identity of R-NUGET-003, the URL form (the
// normalized version lowercased without build metadata), so that 1.0, 1.0.0.0 and 1.0.0, and 1.0.0-Beta and 1.0.0-beta, are one.
type versionCanon struct{}

func (versionCanon) Canonical(v string) (string, bool) {
	parsed, err := nugetversion.Parse(v)
	if err != nil {
		return "", false
	}
	return parsed.URLForm(), true
}

// Routes returns the endpoint map of R-NUGET-001.
func (f *Format) Routes() []formats.Route { return f.routes }

// Exposure returns the format's exposure adapter (R-NUGET-034, R-EP-018): NuGet repositories
// can be served on an endpoint with exposure rules.
func (f *Format) Exposure() formats.ExposureAdapter { return f.exposure }

// Inspect reads the identity of a package that enters the repository around the push route
// (FMT-008, R-NUGET-005 steps 1 to 4): the archive within the limits, the one .nuspec, the
// ID by the rule of a local repository, the version, the dependencies, and the refusal of a
// symbol package. The limits of the call tighten the bounds that are read into memory; the
// entry count and the declared sizes are the defaults of nuget.archive, because Inspect
// meets the package without its replica (the push route applies the settings).
//
// What the archive rules refuse as ambiguous or forbidden is content quader does not read,
// 422 content_refused, as for npm; the push answers 400 for the same rules (R-NUGET-005).
// A path that names another ID or version than the package declares is refused too.
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	got, err := readIncoming(ctx, in.Body, nupkg.Limits{
		MaxRatio: in.Limits.Ratio, MaxNuspecBytes: in.Limits.ManifestEntryBytes, Deadline: in.Limits.Deadline,
	})
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.Invalid {
			return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, e.Detail, errs.WithCause(err))
		}
		return nil, err
	}
	if info := f.Classify(in.Path); info.Kind == formats.Content && info.Package != "" &&
		(info.Package != got.lowerID || (info.Version != "" && info.Version != got.lowerVersion)) {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused,
			"The path names "+info.Package+" "+info.Version+", the package declares "+got.lowerID+" "+got.lowerVersion+".")
	}
	return &formats.Inspection{
		Package: got.lowerID, Version: got.lowerVersion,
		Properties: map[string]string{"nuget.id": got.lowerID, "nuget.version": got.lowerVersion},
		Payload:    got,
	}, nil
}
