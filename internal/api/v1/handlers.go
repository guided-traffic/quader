package v1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"runtime"
	"sort"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/buildinfo"
	"github.com/guided-traffic/quader/internal/clientcerts"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/filelinks"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/legaltext"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outboundproxies"
	"github.com/guided-traffic/quader/internal/properties/sets"
	"github.com/guided-traffic/quader/internal/proxy/offline"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/quota"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/statusbadge"
	badgestore "github.com/guided-traffic/quader/internal/statusbadge/store"
	"github.com/guided-traffic/quader/internal/sysstate"
)

// PermissionSystemRead is the capability that admits the installation facts and
// the replica registry (R-API-038): settings:read of R-AUTHZ-010, called
// system.read in M0.
const PermissionSystemRead = string(authz.SettingsRead)

// Identity names the replica that answers.
type Identity struct {
	Replica string // the instance ID (pod name)
	Role    string // web, worker or all
}

// Access decides whether the caller holds a permission. The authorization step
// (authorize.go) calls it before the handler of every operation declared
// {permission: <name>}. The authentication stage of the chain has already
// turned credentials into a principal; the identity packages replace the M0
// implementation in the composition root.
type Access interface {
	// Require returns nil, or an *errs.Error: Unauthenticated for an anonymous
	// caller who needs credentials, Forbidden for a caller without the permission.
	Require(ctx context.Context, permission string) error
}

// Prober is the optional second method of an [Access]: Holds answers whether the
// caller holds a permission without recording a refusal (authz.Prober). Use
// [Holds] to ask any Access.
type Prober interface {
	Holds(ctx context.Context, permission string) (bool, error)
}

// Holds reports whether the caller holds a permission. A refusal (401, 403) is
// "no"; any other error, such as an unavailable authorization state, is
// returned. An Access with a [Prober] is asked without an audit event; one
// without is asked with Require, which is all a stand-in has.
func Holds(ctx context.Context, a Access, permission string) (bool, error) {
	if a == nil {
		return false, nil
	}
	if p, ok := a.(Prober); ok {
		return p.Holds(ctx, permission)
	}
	err := a.Require(ctx, permission)
	if err == nil {
		return true, nil
	}
	if e, ok := errs.As(err); ok && (e.Kind == errs.Forbidden || e.Kind == errs.Unauthenticated) {
		return false, nil
	}
	return false, err
}

// ReplicaLister lists the replica registry (R-OPS-003).
type ReplicaLister interface {
	Replicas(ctx context.Context) ([]gen.Replica, error)
}

// Facts are the installation facts the composition root knows and this package
// cannot derive: they come from system_state, the configuration and the
// infrastructure clients (R-OPS-004). A block that is not available is nil.
type Facts struct {
	InstallationID *string
	Incarnation    *string
	Database       *gen.DatabaseFacts
	Valkey         gen.ValkeyFacts
	ObjectStore    gen.ObjectStoreFacts
	Tracing        bool
	Webhooks       bool
	ConfigAsCode   bool
	Formats        []string
	MemoryLimit    int64
	// VulnerabilityData is the advisory data's state (R-VULN-024); nil where the scanning is not wired on this replica.
	VulnerabilityData *gen.VulnerabilityDataFacts
}

// FactSource supplies Facts.
type FactSource interface {
	Facts(ctx context.Context) (Facts, error)
}

// Options configure the handlers.
type Options struct {
	Document *Document
	Identity Identity
	// Ready reports whether the replica serves requests: ready, or draining after it
	// was ready (R-OPS-002, Q-OPS-30); ping answers from it.
	Ready func() bool
	// PublicVersion is system.public_version.
	PublicVersion bool
	Access        Access
	Replicas      ReplicaLister
	// Scanners lists the kinds of scanner and the scanner replicas (R-OPS-048); nil answers the operation with 503.
	Scanners ScannerLister
	// UpstreamDownloads reads the downloads from the upstreams of remote repositories (R-OPS-052); nil answers the two operations with
	// 503. UpstreamDownloadInterval is proxy.upstream_downloads.publish_interval: the answer's pollSeconds and the freshness rule.
	UpstreamDownloads        UpstreamDownloadReader
	UpstreamDownloadInterval time.Duration
	// Workers reads what the workers run now (system_workers_api.go); nil answers the two operations with 503.
	Workers WorkerLoadReader
	// UpstreamTests is the budget of upstream tests per principal (LimiterUpstreamTests); nil admits every test.
	UpstreamTests UpstreamTestLimiter
	Facts         FactSource
	// Formats is the list of served package formats, from the format registry.
	Formats []string

	// >>> M1 audit
	// AuditStore reads the audit trail for the query and export operations
	// (R-OPS-017); nil answers them with 503.
	AuditStore *audit.Store
	// <<< M1 audit

	// Managed reads the marker of what a provisioning pipeline wrote (managed.go, terraform-provider.md R-TFP-013); nil answers
	// the reads without the member managedBy.
	Managed *managed.Reader

	// >>> M1 authz
	// Authz holds the services behind the permission operations
	// (R-AUTHZ-021 to R-AUTHZ-023); a nil member answers 503.
	Authz AuthzServices
	// <<< M1 authz

	// >>> M1 api
	// API holds the services of the conventions and the system operations of
	// M1: store, job queue, key ring, audit (services.go).
	API Services
	// <<< M1 api

	// >>> M1 identity
	// Auth holds the services of the identity and login operations: users,
	// groups, service accounts, tokens, sessions, login options, the runtime
	// authentication settings and the user preferences (auth_services.go).
	Auth AuthServices
	// Avatars is the avatar store behind the avatar operations (R-API-055); nil
	// answers them with 503.
	Avatars AvatarService
	// <<< M1 identity
	// >>> M4 ci
	// CI holds the services of the CI federation's operations (ci_services.go);
	// a nil member answers its operations with 503.
	CI CIServices
	// <<< M4 ci

	// >>> M1 endpoints
	// Endpoints holds the configured endpoints and the exposure-rule service of
	// the endpoint operations (endpoints_api.go).
	Endpoints EndpointServices
	// <<< M1 endpoints

	// >>> M1 repository
	// Repositories are the services of the repository operations
	// (repositories_api.go): the write side of the repository model and the
	// decision point for the operations whose answer depends on what the caller
	// may read.
	Repositories RepositoryServices
	// <<< M1 repository

	// >>> W-26 limits
	// Limits holds the services of the download limits and the usage overview (limits_api.go, usage_api.go); without a
	// store their operations answer 503.
	Limits LimitsServices
	// <<< W-26 limits

	// >>> M6b mirror
	// Mirror holds the services of the mirror's status and run operations (mirror_api.go); the zero value reads
	// and writes through API.Store.
	Mirror MirrorServices
	// <<< M6b mirror

	// >>> T-24 downloads
	// RemoteDownloads holds the services of the download queue of a remote repository (remote_downloads_api.go); a nil queue answers
	// their operations with 503.
	RemoteDownloads RemoteDownloadsServices
	// <<< T-24 downloads
	// >>> T-24 catalogue
	// UpstreamCatalogue holds the services of the upstream catalogue of a remote repository (upstream_catalogue_api.go); a nil engine
	// answers its operations with 503.
	UpstreamCatalogue UpstreamCatalogueServices
	// <<< T-24 catalogue
	// >>> T-24 rules
	// DeliveryRules holds the services of the delivery rules of a remote repository (delivery_rules_api.go); a nil member answers
	// their operations with 503.
	DeliveryRules DeliveryRulesServices
	// Cleanup are the services of the cleanup rules (cleanup_api.go, storage.md R-STOR-037 to R-STOR-042).
	Cleanup CleanupServices
	// Quota is the service of the storage quotas (storage_quota_api.go, storage.md R-STOR-029); nil answers a project's quota with 503.
	Quota *quota.Service
	// StorageSettings is the item store that keeps the storage settings' revision and trash member (storage_settings_api.go,
	// storage.md R-STOR-022); nil answers the storage settings with 503.
	StorageSettings *items.Store
	// PropertySets is the service of the administrator's property sets (properties_api.go, storage.md R-STOR-021); nil answers
	// their operations with 503.
	PropertySets *sets.Service
	// Agent holds the assistant's setting and its runner (agent_api.go, agent.md); a nil store answers their operations with 503.
	Agent AgentServices
	// OutboundProxies is the store of the named outbound proxies (outbound_proxies_api.go, repositories-and-proxy.md R-REPO-037);
	// nil answers their operations with 503.
	OutboundProxies *outboundproxies.Store
	// ClientCertificates is the store of the named client certificates (client_certificates_api.go, repositories-and-proxy.md
	// R-REPO-034); nil answers their operations with 503.
	ClientCertificates *clientcerts.Store
	// ProxyOffline is the global offline switch of remote repositories (system_proxy_offline_api.go, repositories-and-proxy.md
	// R-REPO-031); nil answers its operations with 503.
	ProxyOffline *offline.Switch
	// <<< T-24 rules
	// >>> T-24 requests
	// DeliveryRequests holds the services of the requests for an allow and of the discard of what was fetched for examination
	// (delivery_requests_api.go); a nil member answers their operations with 503.
	DeliveryRequests DeliveryRequestsServices
	// <<< T-24 requests

	// Withheld reads what the requests' examinations keep from a caller who does not decide a remote's requests (remote-curation.md
	// Q-CUR-283), for the malware finds and the lists of the signatures (malware_scope_kept.go); nil withholds nothing.
	Withheld remotecuration.WithheldReader

	// >>> M2 packages
	// Packages are the services of the package operations (packages_api.go); a
	// zero value answers them with 503.
	Packages PackageServices
	// <<< M2 packages

	// >>> status badges
	// StatusBadges keeps the status badges of public packages (status_badges_api.go, R-API-087); without its store the address answers
	// 503.
	StatusBadges StatusBadgeServices
	// <<< status badges

	// IndexStates reads the index state of each format that builds its index, by format ID (index_state.go, R-API-090); nil answers the
	// read with 503, and a format without a service answers it with 422 not_applicable. The catalog names them (FormatDescriptor
	// indexState).
	IndexStates map[string]IndexStateService

	// UpstreamSignatures reads what a remote repository of a format stored of its upstream's signatures that no key checks, by format ID
	// (upstream_signatures.go, api-and-ui.md Q-UI-2379); nil answers the read with 503, and a format without a service answers it with
	// 422 not_applicable. The catalog names them (FormatDescriptor upstreamSignatures).
	UpstreamSignatures map[string]UpstreamSignatureService

	// >>> T-17 deb
	// Deb holds the services of the Debian (APT) operations (deb_coordinates.go); a nil member answers its operation with 503.
	Deb DebServices
	// <<< T-17 deb

	// SystemState is the store of the banner and the read-only maintenance mode (system_state_api.go); nil answers their operations
	// with 503, shows the mode `normal` and refuses nothing.
	SystemState *sysstate.Store
	// Logging is the replica's logging, whose registered components and configured levels GET /api/v1/system/log-levels shows
	// (system_log_levels_api.go, R-OPS-012); nil answers it with 503.
	Logging *observability.Logging
	// Locks reads the advisory locks of the lock diagnostics (system_locks_api.go, R-OPS-026); nil answers them with 503.
	Locks LockReader

	// Deletions is the deletion pause (system_deletions_api.go, ha-and-helm.md R-HA-025); nil answers its operations with 503.
	Deletions DeletionPause

	// CacheFlush is the installation-wide cache flush (system_caches_api.go, operations-and-observability.md R-OPS-047); nil answers
	// it with 503.
	CacheFlush CacheFlusher

	// SupportBundles are the support bundles (system_support_bundles_api.go, operations-and-observability.md R-OPS-027); nil answers
	// their operations with 503.
	SupportBundles SupportBundles

	// Storage holds the list of damaged blobs and the recheck of one blob (storage_damaged_api.go, storage.md R-STOR-027).
	Storage StorageServices

	// >>> M1 files
	// Files is the files service behind the items operations (items_api.go); nil
	// disables them with 503.
	Files *files.Service
	// FilesDecider is the decision point the items operations begin their index on
	// when the shared step stored no holder in the request (edge.Resolve, R-AUTHZ-015).
	FilesDecider authz.Decider
	// ContentTypes is the table of content types (operations-and-observability.md R-OPS-034) by which an item's description and a file
	// search hit name the type a raw download serves the file with; nil is Quader's own part alone.
	ContentTypes *items.ContentTypes
	// FileNames names the files whose upstream names them by a content address (file_labels.go, R-UI-283); nil names none.
	FileNames FileNamer
	// FolderVersions names the folders named by a commit by its branches, tags and time (file_labels.go, R-UI-283); nil names none.
	FolderVersions FolderVersioner
	// FolderTimes tells the folders named by a revision's hash apart by its time (file_labels.go, R-UI-283); nil gives none a time.
	FolderTimes FolderTimer
	// FileLinks keeps the links to one stored file (file_links_api.go, storage.md R-STOR-112); nil disables their operations with 503.
	FileLinks *filelinks.Service
	// FileLinkCreators is the principal cache the list of links reads each creator from, whose access decides a link's state
	// (Q-STOR-647); nil answers the list with 503.
	FileLinkCreators principal.Store
	// <<< M1 files

	// >>> M2 proxy
	// Cache holds the services of the cache operations of remote and virtual
	// repositories (cache_api.go); a nil member answers them with 503.
	Cache CacheServices
	// <<< M2 proxy

	// >>> M2 virtual
	// Resolution is the virtual engine behind the resolution explanation
	// (resolution_api.go); nil disables the operation with 503.
	Resolution ResolutionExplainer
	// <<< M2 virtual

	// Legal are the imprint and the privacy notice of ui.legal, rendered at start (legal_api.go, R-UI-225); nil answers both pages
	// null, as an installation without texts does.
	Legal *legaltext.Pages

	// >>> M13 bastion
	// Bastions is the registration service behind /api/v1/bastions (R-BAS-004); nil answers its operations
	// with 503.
	Bastions *bastionmain.Registrations
	// BastionSigns acknowledges the signs on them (R-BAS-9350); nil answers 503.
	BastionSigns BastionSigns
	// >>> package 2
	// Bastion holds the services of the operations of the Bastion interface (bastion_services.go); a
	// member that is nil answers them with 503.
	Bastion BastionServices
	// <<< package 2
	// <<< M13 bastion

	// >>> M5 backup
	// Backup holds the sources of the backup operations and of the backup block of the system information
	// (backups_api.go); a zero value answers the operations with 503 and the block with null.
	Backup BackupServices
	// <<< M5 backup

	// >>> M4b vulnerabilities
	// Vuln holds the services of the vulnerability scanning's operations (vulnerabilities_api.go); a zero value answers them
	// with 503.
	Vuln VulnServices
	// <<< M4b vulnerabilities

	// >>> malware
	// Malware holds the services of the malware scanning's operations and of the member malware of a stored file
	// (malware_api.go); without a store the operations answer 503 and no answer carries the member.
	Malware MalwareServices
	// <<< malware

	// >>> download-links
	// DownloadLinks holds the services of the operations of the delivery by signed links (download_links_api.go); without its store
	// and the replica's side the operations answer 503.
	DownloadLinks DownloadLinksServices
	// <<< download-links

	// OCISettings is the installation's retention of untagged images (oci_settings_api.go); without it the operations answer 503.
	OCISettings OCISettingsStore

	// >>> signatures
	// Signatures holds the services of the operations of signatures on artifacts and of the member signatures of a stored file and
	// of a version (signatures_api.go, signatures_views.go, signatures_findings.go); without a store the operations answer 503 and no
	// answer carries the member.
	Signatures SignatureServices
	// <<< signatures

	// >>> signing
	// Signing holds the services of the operations of Quader's signing identity (signing_api.go); without a store they answer 503.
	Signing SigningServices
	// <<< signing

	// >>> T-17 deb
	// SigningKeys is the custody of the signing keys behind the key operations of every format that signs its index (signing_keys.go,
	// R-API-089); nil answers them with 503.
	SigningKeys SigningKeyCustody
	// TerraformKeys is the data port's read of the Terraform signing keys (terraform_keys.go); nil answers it with 503.
	TerraformKeys TerraformKeyStore
	// TerraformDocs is the data port's read of a provider version's documentation (terraform_docs.go); nil answers it with 503.
	TerraformDocs TerraformDocStore
	// OllamaRemoteKeys is the data port's read of an Ollama remote's own key (ollama_remote_key.go); nil answers it with 503.
	OllamaRemoteKeys OllamaRemoteKeyStore
	// Ansible is the data port's management group behind the Ansible Galaxy operations (ansible_stub.go); nil answers them with 503.
	Ansible AnsibleStore
	// AnsibleHost returns the Host of the management operations a format decides, through which a signature posted to a virtual
	// repository is decided as a publish through it (ansible_signatures.go, R-SIG-031); nil, or a nil Host, answers such a post 503.
	AnsibleHost func() formats.Host
	// NPMHost returns the Host of the management operations a format decides, through which the build tool's lookup of an npm version
	// is decided for the caller (npm_versions.go, R-NPM-039); nil, or a nil Host, answers the lookup 503.
	NPMHost func() formats.Host
	// AnsibleDocsReads counts the three documentation operations in quader_ansible_docs_read_total (R-ANS-045); nil counts nothing.
	AnsibleDocsReads DocsReadCounter
	// DebContents is the Debian data port's reads of what the reader of a package file's data archive kept (deb_contents.go,
	// R-DEB-039); nil answers the operation with 503.
	DebContents DebContentsStore
	// PackageScripts reads the scripts the package files of a version carry (package_scripts.go, R-UI-221); nil answers the operation with
	// 503.
	PackageScripts PackageScriptReader
	// Reindexers are the formats with a job-built index by format ID (reindex.go); a format not listed answers the reindex with 405.
	Reindexers map[string]Reindexer
	// PackageState holds what the deprecation of a version or a package and the yank of a version need (deprecation_api.go,
	// yank_api.go, R-API-085); without its host the operations answer 503.
	PackageState PackageStateServices
	// <<< T-17 deb

	// >>> upstream
	// Upstream holds what the operations of the well-known repositories need beyond the repository service
	// (upstream_repositories_api.go).
	Upstream UpstreamServices
	// <<< upstream
}

// Server implements gen.ServerInterface.
type Server struct {
	o    Options
	idem *Idempotency
	// overview is this replica's cache of GET /api/v1/system/overview
	// (overview_api.go).
	overview overviewCache
	// badgeNotFound are the status badges' pictures "not found", rendered once (status_badges_api.go).
	badgeNotFound badgestore.Pictures
	// badgeLive is a status badge's live read (liveBadge); the package's tests count it.
	badgeLive func(r *http.Request, repo qname.Repo, a badgeAddr) ([]statusbadge.State, error)
	// remoteOf loads the remote repository an operation of the download queue addresses (downloadRemote); the package's tests give one.
	remoteOf func(ctx context.Context, key qname.Repo) (downloadTarget, error)
	// router is the router Register mounted the operations on: the assistant's read tools are served through it (agent_api.go).
	router http.Handler
}

var _ gen.ServerInterface = (*Server)(nil)

// New returns the handlers.
func New(o Options) *Server {
	s := &Server{o: o, badgeNotFound: notFoundBadges()}
	s.badgeLive, s.remoteOf = s.liveBadge, s.downloadRemote
	if o.API.Store != nil {
		s.idem = NewIdempotency(o.API.Store, o.API.Config.IdempotencyRetention)
	}
	return s
}

// Register mounts the operations on the router, each behind the authorization
// step of its x-quader-permission declaration (authorize.go). The caller then
// runs Document.CheckRoutes over Router.Patterns() once every route is
// registered.
func (s *Server) Register(r *httpserver.Router) {
	s.router = r
	gen.HandlerWithOptions(s, gen.StdHTTPServerOptions{
		BaseRouter:       authorizingMux{r: r, s: s},
		ErrorHandlerFunc: bindError,
	})
	// The refusals of the SCIM routes, the chain's 401 and 429 among them, in SCIM's error shape (RFC 7644 section 3.12), which an
	// identity provider's provisioning log reads (R-AUTH-039).
	r.HandleErrorShape(scimPathPrefix, writeSCIMError)
}

// bindError renders a parameter binding failure of the generated wrapper. A
// missing If-Match is not a malformed request but the 428 of R-API-012: the
// document marks the header required on PUT and PATCH, and the wrapper checks
// that before any handler runs. A required parameter that is missing is the
// 422 of a missing member and one that cannot be read the 400 of a value of
// another type; both name the parameter as the pointer (Q-ARCH-1518).
func bindError(w http.ResponseWriter, r *http.Request, err error) {
	var missing *gen.RequiredHeaderError
	if errors.As(err, &missing) && missing.ParamName == "If-Match" {
		httpserver.Problem(w, r, Precondition{}.Require())
		return
	}
	var required *gen.RequiredParamError
	if errors.As(err, &required) {
		httpserver.Problem(w, r, errs.E(errs.Unprocessable, errs.CodeValidation, "The parameter "+strconv.Quote(required.ParamName)+" is required.", errs.WithCause(err),
			errs.WithFields(errs.Required(required.ParamName, "The parameter is required."))))
		return
	}
	var format *gen.InvalidParamFormatError
	if errors.As(err, &format) {
		httpserver.Problem(w, r, errs.E(errs.Invalid, errs.CodeInvalid, "A request parameter is malformed.", errs.WithBadRequest(), errs.WithCause(err),
			errs.WithFields(errs.InvalidValue(format.ParamName, errs.ReasonSyntax, "The parameter cannot be read."))))
		return
	}
	httpserver.Problem(w, r, errs.E(errs.Invalid, errs.CodeInvalid, "A request parameter is malformed.", errs.WithCause(err)))
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.writeJSON"))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(append(b, '\n'))
}

func writeText(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(text))
}

// GetPing implements GET /api/v1/system/ping (R-OPS-002).
func (s *Server) GetPing(w http.ResponseWriter, _ *http.Request) {
	if s.o.Ready != nil && !s.o.Ready() {
		writeText(w, http.StatusServiceUnavailable, "UNAVAILABLE")
		return
	}
	writeText(w, http.StatusOK, "OK")
}

// GetVersion implements GET /api/v1/system/version (R-OPS-002, Q-OPS-3). Its
// declaration (authenticated, public with system.public_version) is enforced
// before it runs.
func (s *Server) GetVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, r, http.StatusOK, s.version())
}

func (s *Server) version() gen.Version {
	bi := buildinfo.Get()
	formats := s.o.Formats
	if formats == nil {
		formats = []string{}
	}
	return gen.Version{Version: bi.Version, Revision: bi.Commit, BuildTime: bi.Date, GoVersion: bi.GoVersion, Formats: formats}
}

// GetSystemInfo implements GET /api/v1/system/info (R-OPS-004); settings:read is
// enforced before it runs.
func (s *Server) GetSystemInfo(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	facts, err := s.o.Facts.Facts(ctx)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.systemInfo"))
		return
	}
	replicas, err := s.listedReplicas(ctx)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.systemInfo"))
		return
	}
	info := httpserver.InfoFrom(ctx)
	bi := buildinfo.Get()

	var out gen.SystemInfo
	out.InstallationId, out.Incarnation = facts.InstallationID, facts.Incarnation
	out.AnsweredBy.Replica, out.AnsweredBy.Role = s.o.Identity.Replica, gen.SystemInfoAnsweredByRole(s.o.Identity.Role)
	out.Version.Version, out.Version.Revision, out.Version.BuildTime, out.Version.GoVersion = bi.Version, bi.Commit, bi.Date, bi.GoVersion
	out.BaseUrl, out.BaseUrlSource = info.BaseURL, gen.SystemInfoBaseUrlSource(info.BaseURLSource)
	// R-OPS-004 fixes the member: the read-only mode of R-OPS-024 (Q-OPS-156); the screen shows a row only while it is not normal.
	out.MaintenanceMode = sysstate.ModeNormal
	if s.o.SystemState != nil {
		m, err := s.o.SystemState.Maintenance(ctx)
		if err != nil {
			httpserver.Problem(w, r, errs.Wrap(err, "api.systemInfo"))
			return
		}
		out.MaintenanceMode = m.Mode
	}
	out.Replicas = Summarise(replicas)
	out.Database, out.Valkey, out.ObjectStore = facts.Database, facts.Valkey, facts.ObjectStore
	if out.Valkey.DegradedReplicas == nil {
		n := 0
		for _, rep := range replicas {
			if !rep.Lost && rep.Valkey != nil && rep.Valkey.State == gen.ValkeyViewStateDegraded {
				n++
			}
		}
		out.Valkey.DegradedReplicas = &n
	}
	out.Features.Tracing, out.Features.Webhooks, out.Features.ConfigAsCode = facts.Tracing, facts.Webhooks, facts.ConfigAsCode
	out.Formats = facts.Formats
	if out.Formats == nil {
		out.Formats = []string{}
	}
	out.Runtime.Goos, out.Runtime.Goarch, out.Runtime.Gomaxprocs = runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0)
	out.Runtime.MemoryLimitBytes = facts.MemoryLimit
	out.VulnerabilityData = facts.VulnerabilityData
	out.Backup = s.backupInfo(ctx)
	writeJSON(w, r, http.StatusOK, out)
}

// Summarise folds the replica list into the per-installation summary of
// R-OPS-004. A lost replica is neither live nor ready.
func Summarise(replicas []gen.Replica) gen.ReplicaSummary {
	sum := gen.ReplicaSummary{Versions: map[string]int{}, Roles: map[string]gen.RoleSummary{}}
	nodes := map[string]map[string]bool{}
	for _, rep := range replicas {
		if rep.Lost {
			continue
		}
		sum.Live++
		ready := rep.State == gen.Ready
		if ready {
			sum.Ready++
		}
		sum.Versions[rep.Version]++
		// A replica has one role; the members of the role summary are keyed by its name (Q-ARCH-341).
		if len(rep.Roles) == 0 {
			continue
		}
		role := string(rep.Roles[0])
		rs := sum.Roles[role]
		rs.Live++
		if ready {
			rs.Ready++
		}
		if len(rep.Degraded) > 0 {
			rs.Degraded++
		}
		if rep.Node != nil {
			if nodes[role] == nil {
				nodes[role] = map[string]bool{}
			}
			nodes[role][*rep.Node] = true
		}
		rs.Nodes = len(nodes[role])
		sum.Roles[role] = rs
	}
	return sum
}

// ListReplicas implements GET /api/v1/system/replicas (R-OPS-003);
// settings:read is enforced before it runs.
func (s *Server) ListReplicas(w http.ResponseWriter, r *http.Request) {
	items, err := s.listedReplicas(r.Context())
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listReplicas"))
		return
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	if items == nil {
		items = []gen.Replica{}
	}
	writeJSON(w, r, http.StatusOK, gen.ReplicaList{Items: items})
}

// GetOpenApiJson implements GET /api/v1/openapi.json (R-API-002).
func (s *Server) GetOpenApiJson(w http.ResponseWriter, r *http.Request) {
	b, err := s.o.Document.JSON(httpserver.InfoFrom(r.Context()).BaseURL)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.openapi"))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = b.WriteTo(w)
}

// GetOpenApiYaml implements GET /api/v1/openapi.yaml (R-API-002).
func (s *Server) GetOpenApiYaml(w http.ResponseWriter, r *http.Request) {
	b := s.o.Document.YAML(httpserver.InfoFrom(r.Context()).BaseURL)
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = b.WriteTo(w)
}

// GetProblemType implements GET /api/v1/problems/{code} (R-API-009).
func (s *Server) GetProblemType(w http.ResponseWriter, r *http.Request, code string) {
	info, ok := errs.Lookup(code)
	if !ok {
		httpserver.Problem(w, r, errs.E(errs.NotFound, errs.CodeNotFound, "No problem code has this name."))
		return
	}
	status := errs.E(info.Kind, info.Code, "").Status()
	w.Header().Set("Cache-Control", "public, max-age=3600")
	writeJSONKeepCache(w, r, http.StatusOK, gen.ProblemType{Code: info.Code, Title: info.Title, Status: status, Description: info.Detail})
}

// writeJSONKeepCache is writeJSON for answers that may be cached.
func writeJSONKeepCache(w http.ResponseWriter, r *http.Request, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.writeJSON"))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(b, '\n'))
}
