// Package generic is the generic format (R-GENERIC-001 to R-GENERIC-010, R-GENERIC-021 to R-GENERIC-030): repositories that store
// files of any kind at free-form paths. It has no package names and no client protocol beyond PUT, GET and DELETE on /files/. The
// classes are local, remote and virtual.
//
// A local repository has no route: /files/ is its protocol, which the generic layer (internal/files, internal/api/rawfiles) serves for
// every repository (Q-GENERIC-7). A remote and a virtual repository need the remote engine and the virtual resolver, which serve a
// format's routes, so the format declares one route, a file's GET of those two classes, which the raw handler of /files/ hands over
// (R-GENERIC-020, Q-GENERIC-20): no /api/generic/ prefix exists. What the contract asks besides is the classification of a path, which gives a /files/ request its coordinate (R-EP-014),
// its exposure facts, and the setup snippets and the guide of its clients, curl, wget and PowerShell (R-GENERIC-016, R-GENERIC-017).
package generic

import (
	"errors"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// ID is the format name.
const ID formats.ID = "generic"

// Layout is the name of the flat layout (R-GENERIC-003).
const Layout = "generic"

// PresetGitHub is the id of the format's default upstream preset (R-GENERIC-026, Q-GENERIC-41), the key of its well-known repository in the
// project upstream.
const PresetGitHub = "github"

// The preset of the Flutter SDK's own downloads (R-GENERIC-026, Q-GENERIC-11750): its id, its address, which is the one the SDK reads
// without FLUTTER_STORAGE_BASE_URL, and the file its connection test asks, the list of Flutter's releases for Linux. The SDK appends the
// name of a storage bucket to the address, so the address is the storage's root, and the preset delivers the two folders the SDK reads
// below it (flutterFolders, H-5186).
const (
	PresetFlutterSDK  = "flutter-sdk"
	FlutterStorageURL = "https://storage.googleapis.com/"
	flutterFolder     = "flutter_infra_release/"
	flutterProbePath  = flutterFolder + "releases/releases_linux.json"
)

// flutterFolders are what the preset flutter-sdk delivers: the folders the SDK reads below FLUTTER_STORAGE_BASE_URL, read in its source at
// 3.38.5 and 3.50.4. A folder a later SDK reads is a rule an administrator adds (R-GENERIC-026).
func flutterFolders() []string { return []string{flutterFolder + "**", "download.flutter.io/**"} }

// Format implements formats.Format for the generic format. The zero value serves every class; only New's remembers which stored files of
// a remote are not due to be compared with their upstream's.
type Format struct {
	formats.Base
	notes *notes
}

// New is the format as a replica registers it.
func New() Format { return Format{notes: &notes{}} }

var _ formats.Format = Format{}

// Descriptor returns the catalog entry of R-GENERIC-001.
func (Format) Descriptor() formats.Descriptor {
	metadata, notFound := 3600, 1800
	return formats.Descriptor{
		Facts: catalog.Facts{
			// curl prints a refusal's body as it is: problem details, the core's shape of /files/ (R-BAS-095).
			Bastion:          catalog.BastionFacts{ErrorShape: catalog.ShapeProblem},
			ID:               ID,
			DisplayName:      "Generic",
			Classes:          []formats.Class{formats.Local, formats.Remote, formats.Virtual},
			Layout:           Layout,
			ProtocolBasePath: catalog.FilesBasePath,
			// GitHub's release downloads, the most common source of tool binaries, as the one-click upstream (Q-GENERIC-41). No extra
			// host: an asset's download redirects to release-assets.githubusercontent.com, which is followed without the credential
			// (R-REPO-039). Beside it the Flutter SDK's own downloads, which are plain files below one address (Q-GENERIC-11750); the
			// setup of that remote has the line that points the SDK at it (SetupFacts).
			UpstreamPresets: []catalog.UpstreamPreset{
				{ID: PresetGitHub, DisplayName: "GitHub releases", URL: "https://github.com/", Default: true},
				{ID: PresetFlutterSDK, DisplayName: "Flutter SDK", URL: FlutterStorageURL, ProbePath: flutterProbePath, DeliverOnly: flutterFolders()},
			},
			// The format has no metadata documents of its own: its metadata period is how long a remote keeps the upstream's name of a
			// path (Q-GENERIC-42) and leaves a stored file uncompared (Q-GENERIC-3800); a missing file is remembered for half an hour
			// (R-GENERIC-021). No artifact limit of its own: the system's applies (Q-GENERIC-25).
			DefaultMetadataTTLSeconds: &metadata,
			DefaultNotFoundTTLSeconds: &notFound,
			PatternSubject:            formats.SubjectPath,
			// curl, wget and PowerShell fetch a file by its address and read no listing, so a repository may be unlisted (R-GENERIC-018).
			Unlistable: true,
			// curl, wget, PowerShell and the build tools that deploy raw files fetch and upload <file>.sha256 and its kind beside a
			// file (R-STOR-010, R-GENERIC-019).
			ChecksumSidecars: true,
			PassThrough:      true, // a file is answered from the remote engine's answer, never read back from the store (R-REPO-044)
			// generic.moduleLayout names the layout the version-oriented functions read modules by (R-GENERIC-012).
			SettingsSchema: settingsSchema,
		},
		Clients: []formats.Client{
			{ID: ClientCurl, DisplayName: "curl"},
			{ID: ClientWget, DisplayName: "wget"},
			{ID: ClientPowerShell, DisplayName: "PowerShell (Invoke-WebRequest)"},
		},
		ContractVersion: formats.ContractVersion,
		// The one document is the name of a path a redirect gave (Q-GENERIC-42).
		MaxDocumentBytes: maxNameBytes,
		// A HEAD names one file without fetching it (R-REPO-065, Q-GENERIC-26); a GET fetches.
		Probes: []formats.ProbeRoute{{Route: RouteGet, Method: http.MethodHead, What: "a HEAD of a file", File: true}},
		// Every file a client fetches is one download: the format has no versions to group them by (R-OPS-049).
		DownloadUnit: formats.DownloadUnitFile,
	}
}

// Classify describes a /files/ path (R-GENERIC-003). Every stored file is
// immutable content, so no path is metadata; a folder or the root is the
// directory index quader renders. The format has no package names, so the
// identity is empty.
func (Format) Classify(p formats.Path) formats.PathInfo {
	if p.Folder || p.Path == "" {
		return formats.PathInfo{Kind: formats.PathComputed}
	}
	return formats.PathInfo{Kind: formats.Content}
}

// PackageDocumentPath: the format has no package names.
func (Format) PackageDocumentPath(string) (formats.Path, bool) { return formats.Path{}, false }

// Exposure returns the paths-only adapter: generic repositories are exposed on an
// endpoint through paths alone (R-EP-014), as they have no package names,
// versions or tags to narrow.
func (Format) Exposure() formats.ExposureAdapter { return pathsOnly{} }

// pathsOnly is the exposure adapter of a format without dimensions.
type pathsOnly struct{}

var errNoVersions = errors.New("the generic format has no versions")

func (pathsOnly) ValidateRange(string) error             { return errNoVersions }
func (pathsOnly) InRange(string, string) bool            { return false }
func (pathsOnly) Dimensions() formats.ExposureDimensions { return formats.ExposureDimensions{} }
