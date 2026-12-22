// Package ansible is the Ansible Galaxy format (R-ANS-001 to R-ANS-032): the Galaxy API v3 below /api/ansible/<projectKey>/<repoKey>/
// as far as `ansible-galaxy collection install`, `collection publish`, `role install` and a requirements.yml call it, the grammars of
// collection names and versions, the classification of paths, the route table of all classes, the settings of a repository, the error
// shape of the Galaxy and the data port. One format, `ansible`, serves collections as the stored artifact and roles by translation
// from a remote (Q-ANS-6).
//
// Like every format it imports the format contract and almost nothing else (R-ARCH-008): its tables are reached through the [Store]
// port and its generic package rows through the PackageWriter of the hook. The leaf packages hold the parts that need no host: version
// (semantic versioning and its sort key), collection (the archive reader), galaxydoc (the documents) and rows (the values of the data
// port).
//
// The route table (routes.go) is complete and frozen: every route is declared once with the classes that serve it, and the handler of a
// route is looked up by class and route name (handlers.go), so a class joins the format by adding a class_*.go file that registers
// itself and its handlers, and no existing file changes. A handler that no class file registered answers 501 ansible_not_implemented.
// The local class is class_local.go; the remote and virtual classes register their adapters in class_remote.go and class_virtual.go.
package ansible

import (
	"net/http"
	"reflect"
	"slices"
	"sync"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ID is the format name.
const ID formats.ID = "ansible"

// Layout is the name of the one layout of the format (R-ANS-002): an archive lives on its canonical path
// collections/<ns>/<name>/<ns>-<name>-<version>.tar.gz, the stored upstream documents beside it, and nothing else.
const Layout = "ansible"

// MaxDocumentBytes bounds an upstream document held in memory (R-ANS-031): the largest version document seen is 0.85 MB.
const MaxDocumentBytes = 16 << 20

// classes holds the classes that class_*.go files registered, with the setup that gives the format what the class needs (its
// adapter). A file registers its class in init, so a class joins the format by adding a file and no existing file changes.
var classes = struct {
	mu sync.Mutex
	by map[formats.Class]func(*Format)
}{by: map[formats.Class]func(*Format){}}

// registerClass registers a class of the format; setup may be nil. Registering a class twice panics.
func registerClass(c formats.Class, setup func(*Format)) {
	classes.mu.Lock()
	defer classes.mu.Unlock()
	if _, dup := classes.by[c]; dup {
		panic("ansible: the class " + string(c) + " is registered twice")
	}
	classes.by[c] = setup
}

// Format implements formats.Format for the Ansible Galaxy.
type Format struct {
	formats.Base
	classes []formats.Class
	routes  []formats.Route
	remote  formats.RemoteAdapter
	virtual formats.VirtualAdapter
	view    formats.ViewAdapter
	// replicas holds the replica of each Host the composition root bound (bind.go); ports the same replica by the Host's data port, for
	// the hooks and the fill, which meet the format without a Host.
	replicas, ports sync.Map
}

var _ formats.Format = (*Format)(nil)

// New creates the format with the classes registered by the class_*.go files, in the order local, remote, virtual.
func New() *Format {
	f := &Format{}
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

// Classes returns the classes the format registers.
func (f *Format) Classes() []formats.Class { return slices.Clone(f.classes) }

// Descriptor returns the catalog entry of R-ANS-001 and the contract facts. The facts that only a remote repository reads (the
// upstream, the periods, the extra hosts) are declared from the start, so the catalog answers for the whole format whichever classes
// are registered.
func (f *Format) Descriptor() formats.Descriptor {
	metadataTTL, notFoundTTL := 600, 300
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID:          ID,
			DisplayName: "Ansible Galaxy",
			// The documentation of a collection is the wiki of the repository (R-ANS-037, R-AUTHZ-034).
			Wiki:             true,
			Classes:          f.Classes(),
			Layout:           Layout,
			ProtocolBasePath: "/api/ansible/{project}/{key}/",
			// The public Galaxy is the one preset, an API root (R-ANS-001, R-ANS-016, R-REPO-062); its GitHub hosts serve role
			// archives, without the credential (R-ANS-020). The upstream test requests the API root itself, which answers the
			// discovery document: there is no probe path.
			UpstreamPresets: []catalog.UpstreamPreset{
				{
					ID: "galaxy", DisplayName: "Ansible Galaxy", URL: "https://galaxy.ansible.com/api/", Default: true,
					ExtraHosts: []catalog.PresetHost{{Pattern: "github.com"}, {Pattern: "codeload.github.com"}},
				},
			},
			DefaultMetadataTTLSeconds: &metadataTTL,
			DefaultNotFoundTTLSeconds: &notFoundTTL,
			// The archive digest is part of the protocol: a remote compares the SHA-256 its version document announces with the
			// bytes it fetched whatever the policy says (R-ANS-018), so the policies ignore and pass-through are refused.
			ChecksumAlwaysVerified: true,
			// Canonical paths are lower case (R-ANS-002), so a path pattern is compared in lower case (Q-AUTHZ-254).
			LowerCasePaths: true,
			PatternSubject: formats.SubjectName,
			PackageNames:   true,
			// A collection's namespace, the part before the dot, has a page of its own (R-UI-220, Q-UI-1290).
			Namespaces:      &catalog.NamespaceRule{Kind: catalog.NamespaceNamespace, Separator: "."},
			PriorityMembers: true,
			PinsAndClaims:   true,
			// A local repository holds package ownership enforced until its document says otherwise (R-AUTHZ-018).
			OwnershipDefault: catalog.OwnershipEnforce,
			SettingsSchema:   settingsSchema,
			// A Bastion's own refusals tell a Galaxy client at most the wait WriteError tells it (R-ANS-007, R-BAS-058), in the
			// Galaxy's error list: ansible-galaxy reads no problem details (measured 2026-11-26, Q-BAS-337). A rate limit answers
			// 503, as WriteError renders it: ansible-galaxy retries a 429 of a document it caches and then reads the empty entry
			// its first attempt left in its response cache, which 2.17 ends with exit 250 (measured 2026-11-26, Q-BAS-451).
			Bastion: catalog.BastionFacts{RetryAfterMax: maxRetryAfter, ErrorShape: catalog.ShapeGalaxy, RateLimitedStatus: http.StatusServiceUnavailable},
			// A collection's archive is answered from the remote engine's answer and never read back from the store, so the remote can pass
			// it through (R-REPO-044, Q-REPO-595).
			PassThrough: slices.Contains(f.classes, formats.Remote),
		},
		ContractVersion: formats.ContractVersion,
		VersionFetch:    formats.FetchLeadFile, // the collection archive (R-API-079)
		// The requests that name one version without fetching its archive (R-REPO-065, Q-ANS-80). The collection document and the
		// version lists name every version, a role's version list every version of the role, and are none.
		Probes: []formats.ProbeRoute{
			{Route: routeVersion, Method: http.MethodGet, What: "the version document of a collection"},
			{Route: routeVersion, Method: http.MethodHead, What: "a HEAD of the version document"},
			{Route: routeArtifact, Method: http.MethodHead, What: "a HEAD of a collection's archive"},
			{Route: routeRoleArchive, Method: http.MethodHead, What: "a HEAD of a role's archive"},
		},
		// The upstream catalogue (remote-curation.md R-CUR-007, formats/ansible.md R-ANS-047): the keyword search, the namespaces and
		// a namespace's collections, a collection's version list (catalogue.go).
		Catalogue:              formats.CatalogueDeclaration{Lookup: true, Search: true, Levels: []string{"namespace"}},
		VersionCanon:           versionCanon{},
		DownloadUnit:           formats.DownloadUnitVersion, // a version's files one caller fetches at once (R-OPS-049)
		Names:                  names{},
		Clients:                clients(),
		PropertyPrefix:         "ansible.",
		MaxDocumentBytes:       MaxDocumentBytes,
		VerifyAnnouncedDigests: true,
		// The bounds of R-ANS-031 that the core's reader enforces are its defaults (10,000 entries, 2 GiB inflated, a ratio of
		// 100:1): a format may lower them and not raise them (Q-ANS-30). The three documents of an archive are read with bounds of
		// their own (internal/formats/ansible/collection).
		Limits:   untrusted.Limits{Ratio: 100},
		DataPort: reflect.TypeFor[Store](),
		// The archives follow the platform's journal, the stored ones too, since a deleted archive can be published again once its number
		// is free (Q-ANS-172); ansible.version.deleted and ansible.tombstone.cleared mirror the numbers alone (R-ANS-029).
		StoredJournal: true,
		// A remote fill stores a document without raising a package row, so it signals the early eviction of merged documents
		// itself (R-REPO-020).
		NotifyAreas: []string{catalog.MetadataChangedArea},
		// A remote's fill records a collection's deprecation flag, a version's digest and documentation and the facts of the roles a
		// lookup found; the cache cleanup takes them with the document (storage.md R-STOR-045, remote_rows.go DropDocumentRows).
		DocumentRows: true,
	}
}

// versionCanon is the canonical form of an Ansible Galaxy version (R-CUR-006, R-ANS-047): the SemVer text as given.
type versionCanon struct{}

func (versionCanon) Canonical(v string) (string, bool) { return v, version.Valid(v) }

// Routes returns the endpoint map of R-ANS-003 to R-ANS-009 and R-ANS-020.
func (f *Format) Routes() []formats.Route { return f.routes }

// Remote returns the remote adapter, nil until the remote class registers (class_remote.go).
func (f *Format) Remote() formats.RemoteAdapter { return f.remote }

// Virtual returns the virtual adapter, nil until the virtual class registers (class_virtual.go).
func (f *Format) Virtual() formats.VirtualAdapter { return f.virtual }

// View returns the package screens' adapter, nil until the local class provides it (R-ANS-026).
func (f *Format) View() formats.ViewAdapter { return f.view }

// ScreenPublish is the client's publish route an upload on the screen sends a collection archive to (R-ANS-061, Q-ANS-140), relative
// to the repository's protocol base path; Galaxy has no symbol package.
func (f *Format) ScreenPublish() (pkg, symbols string) { return "v3/artifacts/collections/", "" }
