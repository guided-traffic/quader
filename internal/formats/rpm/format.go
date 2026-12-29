// Package rpm is the format of RPM repositories (formats/rpm.md R-RPM-001 to R-RPM-032): the packages dnf, yum and zypper install, the
// metadata roots at a repository's folder depth with their repodata/ folders, and the upload of a package by PUT, which a pipeline sends
// with curl (R-RPM-009).
//
//	curl -T hello.rpm ─▶ PUT <repo>/<path>/<file>.rpm           ─▶ the package stored, its row and frames (R-RPM-009, R-RPM-010)
//	dnf install       ─▶ GET <repo>/<root>/repodata/repomd.xml   ─▶ the root's signed metadata (R-RPM-005, R-RPM-006, package RPM-5)
//	                     GET <repo>/<root>/repodata/repomd.xml.key, <repo>/signing-key.asc ─▶ the repository's public keys (R-RPM-006)
//	                     GET <repo>/<path>/<file>.rpm           ─▶ the stored item
//	DELETE <repo>/<path>/<file>.rpm, the items API, /files/     ─▶ the package to the trash, its root marked changed (R-RPM-013)
//
// The leaves rpmfile, rpmver and repodata read a package, order versions and render the metadata as rpm and createrepo_c do. This
// package holds the descriptor of every class, the routes, the upload, the storage hooks (hooks.go) over the data port (store.go) that
// internal/formatdata/rpm implements, and the package view. A class joins the format when its class_*.go file registers it: the local
// class in class_local.go; the remote and the virtual class with their adapters (packages RPM-6 and RPM-8), whose facts the
// descriptor below already states.
package rpm

import (
	"net/http"
	"reflect"
	"slices"
	"sync"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ID is the format name (Q-RPM-1).
const ID formats.ID = "rpm"

// Layout is the name of the format's one layout: packages below the repository, a metadata root per directory at the folder depth
// (R-RPM-002).
const Layout = "rpm"

// MaxDocumentBytes bounds a document held in memory (R-RPM-001): an upstream's repomd.xml, and a group, module or update file a local
// repository takes (R-RPM-011).
const MaxDocumentBytes = 16 << 20

// The cache periods of a remote repository (R-RPM-001, Q-RPM-19): repomd.xml, its signature and every file whose name carries no
// digest, and a not found.
const (
	metadataTTLSeconds = 600
	notFoundTTLSeconds = 300
)

// classes holds the classes that class_*.go files registered, with the setup that gives the format what the class needs (its adapter).
// A file registers its class in init, so a class joins the format by adding a file and no existing file changes.
var classes = struct {
	mu sync.Mutex
	by map[formats.Class]func(*Format)
}{by: map[formats.Class]func(*Format){}}

// registerClass registers a class of the format; setup may be nil. Registering a class twice panics.
func registerClass(c formats.Class, setup func(*Format)) {
	classes.mu.Lock()
	defer classes.mu.Unlock()
	if _, dup := classes.by[c]; dup {
		panic("rpm: the class " + string(c) + " is registered twice")
	}
	classes.by[c] = setup
}

// Format implements formats.Format for RPM.
type Format struct {
	formats.Base
	classes []formats.Class
	routes  []formats.Route
	remote  formats.RemoteAdapter
	virtual formats.VirtualAdapter
	// cuts holds a slot for each cut of a root's metadata that runs (exposed.go). The format is one value of the process, whose heap the
	// slots bound.
	cuts chan struct{}
}

var _ formats.Format = (*Format)(nil)

// New creates the format with the classes registered by the class_*.go files, in the order local, remote, virtual.
func New() *Format {
	f := &Format{cuts: make(chan struct{}, maxCuts)}
	classes.mu.Lock()
	for _, c := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
		setup, ok := classes.by[c]
		if !ok {
			continue
		}
		f.classes = append(f.classes, c)
		if setup != nil {
			setup(f)
		}
	}
	classes.mu.Unlock()
	f.routes = f.buildRoutes()
	return f
}

// Descriptor returns the catalog entry of R-RPM-001 for every class. The facts that only a remote repository reads (its presets, its
// probe, its periods, pass-through, the probes, the catalogue, the download unit and the parsed rows) are stated once the class remote is
// registered, since the contract refuses them on a format without it; the presets are presets.go's, the clients setup.go's.
func (f *Format) Descriptor() formats.Descriptor {
	remote := slices.Contains(f.classes, formats.Remote)
	d := formats.Descriptor{
		Facts: catalog.Facts{
			// dnf and zypper print the status and the URL of a failed request and read no body; zypper sends its credentials only after a
			// Basic challenge (R-RPM-014, Q-RPM-31). No route reads with a body: the upload is a write a Bastion refuses (R-RPM-031).
			// A build, or a remote repository's take of its upstream, replaces repomd.xml and its signature in one step (Q-BAS-45060).
			Bastion: catalog.BastionFacts{ErrorShape: catalog.ShapeText, PairedDocuments: []catalog.DocumentPair{
				{Document: "repodata/repomd.xml", Signature: "repodata/repomd.xml.asc"},
			}},
			ID:               ID,
			DisplayName:      "RPM (YUM/DNF)",
			Classes:          slices.Clone(f.classes),
			Layout:           Layout,
			ProtocolBasePath: "/api/rpm/{project}/{key}/",
			PatternSubject:   formats.SubjectName,
			PackageNames:     true,
			// PackageDocumentPath reports ok false for every name, so a path pattern narrows no package (Q-AUTHZ-343).
			NoPackageDocument: "an RPM repository has no document per package: the metadata of a root list every package of it",
			// dnf reads the signed repomd.xml of the whole root before any package (Q-AUTHZ-457).
			WholeIndex:      true,
			PriorityMembers: true,
			PinsAndClaims:   true,
			// A local package name keeps remotes away from it: a write passes the ownership check with the header's name as the package
			// (R-RPM-001).
			OwnershipDefault: catalog.OwnershipEnforce,
			SettingsSchema:   settingsSchema,
			// An upload holds the folder depth its root was cut with from its body to its commit (Q-RPM-45).
			WritesHoldSettings: true,
		},
		ContractVersion: formats.ContractVersion,
		Names:           names{},
		Clients:         clients(),
		PropertyPrefix:  "rpm.",
		// A version has a file per architecture, a source package's included: the architecture and the source package are the file's
		// (R-RPM-004).
		FileProperties:   []string{"rpm.arch", "rpm.sourceRpm"},
		MaxDocumentBytes: MaxDocumentBytes,
		// The bounds of R-RPM-003 are the reader's own (rpmfile); the payload is never read, so nothing is decompressed. These are the
		// limits of an attached document (R-RPM-011): one entry of at most 16 MiB.
		Limits:       untrusted.Limits{Entries: 1, UncompressedBytes: MaxDocumentBytes, Ratio: 100, ManifestEntryBytes: rpmfile.MaxStringBytes},
		VersionFetch: formats.FetchAnyFile, // a version is one file per architecture (R-API-079)
		DataPort:     reflect.TypeFor[Store](),
		// A copy places a package into another repository's root, whose metadata then list it: it comes with the index build (RPM-5).
		NoCopy: "a copy of an RPM package comes with the index builds of its roots (formats/rpm.md R-RPM-012, package RPM-5)",
		// Every repomd.xml of a local or virtual repository is signed by the primary key alone; the next key is announced in the key file
		// before it is promoted (R-RPM-007, R-RPM-008, Q-RPM-8, Q-RPM-9).
		SigningKeys: &formats.SigningKeys{Kind: formats.KeyKindOpenPGP, Rotation: formats.RotationAnnounce},
	}
	if remote {
		metadataTTL, notFoundTTL := metadataTTLSeconds, notFoundTTLSeconds
		d.UpstreamPresets = upstreamPresets()
		// A delivery rule names a version in its canonical form (R-CUR-006); delivery rules are a remote's.
		d.VersionCanon = versionCanon{}
		// Every root of a tree has it, the top of a tree none: the test of such an address names a root (Q-RPM-27630).
		d.ProbePath, d.ProbeInFolders = DirRepodata+"/"+RepoMD, true
		d.DefaultMetadataTTLSeconds, d.DefaultNotFoundTTLSeconds = &metadataTTL, &notFoundTTL
		// A package and a metadata file are answered from the remote engine's answer (R-REPO-044).
		d.PassThrough = true
		// A HEAD of a package file names one version's file without its content; dnf reads the metadata of whole roots and fetches the
		// files itself, and a GET of a package downloads it (R-REPO-065).
		d.Probes = []formats.ProbeRoute{{Route: routePackageGet, Method: http.MethodHead, What: "a HEAD of a package file"}}
		if slices.Contains(f.classes, formats.Virtual) {
			d.Probes = append(d.Probes, formats.ProbeRoute{
				Route: routeMemberGet, Method: http.MethodHead, What: "a HEAD of a package file by the member path of a virtual repository's metadata",
			})
		}
		// The catalogue of a remote is the rows its parse read of primary (R-RPM-016).
		d.Catalogue = formats.CatalogueDeclaration{Lookup: true, Search: true, Levels: []string{levelRoot}}
		d.DownloadUnit = formats.DownloadUnitVersion // the files of one version one caller fetches at once (R-OPS-049)
		d.MarksUnread = true                         // a cached package whose header Quader does not read (remote_fill.go)
		d.DocumentRows = true                        // the rows of rpm_remote_packages go with their repomd.xml (R-RPM-016)
	}
	return d
}

// Classes returns the classes the format registers.
func (f *Format) Classes() []formats.Class { return slices.Clone(f.classes) }

// Routes returns the endpoint map of R-RPM-014.
func (f *Format) Routes() []formats.Route { return f.routes }

// Remote returns the remote adapter of the class remote, nil until it is registered.
func (f *Format) Remote() formats.RemoteAdapter { return f.remote }

// Virtual returns the virtual adapter of the class virtual, nil until it is registered.
func (f *Format) Virtual() formats.VirtualAdapter { return f.virtual }

// names is the format's name rule (R-RPM-004): a name is compared as written, rpm's names are case-sensitive, so nothing is folded; a
// string that is no package name is refused unless it holds a pattern character, which passes through as it stands.
type names struct{}

func (names) Normalize(name string) (string, bool) {
	if rpmver.ValidName(name) || hasPattern(name) {
		return name, true
	}
	return "", false
}

// hasPattern reports whether s holds one of the pattern characters of R-AUTHZ-005.
func hasPattern(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '*', '?', '[', ']', '{', '}', ',', '!', '\\':
			return true
		}
	}
	return false
}

// versionCanon is the canonical form of an RPM version (R-CUR-006, R-RPM-004): its <EVR> with the epoch written only when it is not 0,
// so that `0:1.0-1` and `1.0-1` meet. A string with a control character or a space is no version.
type versionCanon struct{}

func (versionCanon) Canonical(v string) (string, bool) {
	if v == "" || len(v) > maxSegmentBytes {
		return "", false
	}
	for i := 0; i < len(v); i++ {
		if c := v[i]; c <= ' ' || c == 0x7f {
			return "", false
		}
	}
	return rpmver.ParseEVR(v).String(), true
}
