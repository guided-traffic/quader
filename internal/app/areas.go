package app

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/login"
	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/oidc"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/history"
	storagekeys "github.com/guided-traffic/quader/internal/blob/keys"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/ci/account"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/filelinks"
	"github.com/guided-traffic/quader/internal/files"
	ocidata "github.com/guided-traffic/quader/internal/formatdata/oci"
	ollamadata "github.com/guided-traffic/quader/internal/formatdata/ollama"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/project"
	"github.com/guided-traffic/quader/internal/proxy/offline"
	"github.com/guided-traffic/quader/internal/repokeys"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/scim"
	"github.com/guided-traffic/quader/internal/secrets"
	"github.com/guided-traffic/quader/internal/sysstate"
	"github.com/guided-traffic/quader/internal/visibility"
)

// The typed results of the wiring steps (steps.go). Each is the product of one
// area and is handed by value to the steps that need it; none is read by a step
// that did not list it as an input.

// keysArea is the key ring, what is derived from it for the lists of every endpoint, and the outbound factory (R-ARCH-021). All are pure
// configuration: the shell profile has them too.
type keysArea struct {
	ring   *secrets.KeyRing
	paging edge.Paging
	// readSets are the ring's keys of the read sets' fingerprints (formathost.ReadSetKeyInfo).
	readSets formathost.ReadSetKeys
	out      *outbound.Factory
}

// postgresArea is the connected database and the system facts read from it once
// (R-ARCH-030).
type postgresArea struct {
	db    *postgres.DB
	facts postgres.SystemFacts
}

// auditArea is the recorder every writer records through and the store that reads
// and maintains the trail.
type auditArea struct {
	rec   audit.Recorder
	store *audit.Store
}

// blobArea is the blob store; gc is the collector and nil on a replica that
// claims no jobs.
type blobArea struct {
	store       *blob.Store
	gc          *blob.Collector
	storageKeys *storagekeys.Holder // the keys of the encrypted connections (wire_storage_keys.go)
	history     *history.Recorder   // the replica's recorder of the history of the stored content (wire_blob.go)
	metrics     *blob.Metrics       // the storage's metrics; the quotas count their refusals in its upload rejections (wire_quota.go)
}

// valkeyArea is the Valkey client; it never blocks on an unreachable Valkey
// (degraded mode, Q-HA-13).
type valkeyArea struct{ vk *kv.Valkey }

// coordArea is the coordination of the replica: signals, the change log, the
// registry of in-process caches, the job queue and, on a replica that claims
// jobs, the lease manager (nil elsewhere). vk is the client the bus runs on.
type coordArea struct {
	signals *cluster.Signals
	changes *cluster.Changes
	caches  *cache.Registry
	queue   *jobs.Queue
	leases  *cluster.Leases
	// worker is the job worker, nil on a role that claims no jobs.
	worker *jobs.Worker
	vk     *kv.Valkey
}

// infra is what every domain area takes: the shared components, all non-nil on a
// replica that has infrastructure. A role without the infra area (the shell
// profile) builds no domain area, so a domain step never sees a nil member.
type infra struct {
	db      *postgres.DB
	facts   postgres.SystemFacts
	changes *cluster.Changes
	caches  *cache.Registry
	signals *cluster.Signals
	queue   *jobs.Queue
	blobs   *blob.Store
	vk      *kv.Valkey
	ring    *secrets.KeyRing
	// readSets are the keys every format host's resolver makes the read sets' fingerprints with (keysArea).
	readSets formathost.ReadSetKeys
	out      *outbound.Factory
	rec      audit.Recorder
	// sys is the banner and the read-only maintenance mode (R-OPS-024, R-OPS-025), the one store every enforcement point asks.
	sys *sysstate.Store
	// offline is the global offline mode of remote repositories, the configuration's key and the runtime switch (R-REPO-031), which
	// the remote engine, the mirror passes and the upstream test ask per request.
	offline *offline.Switch
	// contact is the installation's contact address in force for the public registries that ask for one (R-REPO-11280).
	contact *sysstate.UpstreamContactFollower
}

// The results of the domain steps. A member is nil only in a type that a role
// does not build at all; inside a built area every member is set.

// keyRingArea is the result of the key-ring canary: the ring matches the
// database. It carries nothing; a step that needs the ring checked takes it.
type keyRingArea struct{}

// formatPortsArea is the data ports of the formats, bound and checked against the
// registry, and the view adapters over them: the package screens read through the
// adapters and the exposure check lists stored versions through them.
type formatPortsArea struct {
	bindings *formathost.Bindings
	views    *formathost.ViewAdapters
	scripts  *formathost.PackageScripts
	// oci is the OCI data port, which holds the installation's retention of untagged manifests (GET and PUT /api/v1/settings/oci).
	oci *ocidata.Store
	// ollama is the Ollama data port, which the requests ask what no delivered tag holds (Q-CUR-108150), as they ask oci.
	ollama *ollamadata.Store
	// keys is the custody of the repositories' signing keys (R-REPO-080).
	keys *repokeys.Custody
}

// exposureArea is the exposure ceiling the decision point applies and the rule
// service of the endpoint operations (R-EP-013, R-EP-016).
type exposureArea struct {
	ceiling *authz.ExposureCeiling
	rules   *authz.ExposureService
}

// repositoryArea is the snapshot reader (R-ARCH-011) and the write side
// (R-REPO-009 to R-REPO-013).
type repositoryArea struct {
	reader repository.Reader
	// snapshot is the same reader as the concrete type the routing is built on.
	snapshot *repository.SnapshotReader
	service  *repository.Service
}

// identityArea is the stores and services of the identity area.
type identityArea struct {
	metrics     *principal.Metrics
	principals  principal.Store
	manager     *principal.Manager
	provisioner principal.Provisioner
	tokens      *token.Service
	settings    *token.SettingsStore
	// recent are the markers of credentials validated a short time ago (R-AUTH-038): the tokens', the links' and the sessions'.
	recent *kv.TokenSeen
	// links are the links to one stored file (storage.md R-STOR-112): the stage resolves a link from its route's path.
	links *filelinks.Service
	// scim serves the SCIM routes (R-AUTH-039), answering them as switched off while auth.scim.enabled is false.
	scim *scim.Service
}

// authzArea is the decision point and the policy service. The engine is the
// authz.Decider the request paths decide on.
type authzArea struct {
	engine  *authz.Engine
	service *authz.Service
	// projects is the project service (R-AUTHZ-026); WP-B implements it.
	projects project.Service
	// visibility holds the installation's default level (R-API-056).
	visibility *visibility.Service
}

// filesArea is the item store, the generic layer over it and the decider the
// entry points of the files transfer begin their requests' indexes on, and the
// standing a write's credential is authenticated again with when its body has
// arrived (Q-AUTH-612), by /files/ and by the format hosts.
type filesArea struct {
	items    *items.Store
	service  *files.Service
	decider  authz.Decider
	standing *auth.JobStanding
}

// ownershipArea is the package ownership service behind the owner operations of
// the management API (R-AUTHZ-018, R-AUTHZ-019).
type ownershipArea struct{ service *authz.Ownership }

// limitsArea is the cluster limiter set of a replica with a client listener, the
// live-replica count its fallback divides by and the two limiters of the
// identity area (R-AUTH-038).
type limitsArea struct {
	set        *kv.LimiterSet
	replicas   *replicaCount
	failures   auth.FailureLimiter
	flowStarts *kv.Limiter
	// tokenRevocations is auth.token_revocations, the revocation by value's own budget per address (R-AUTH-038).
	tokenRevocations *kv.Limiter
	// flowCallbacks is auth.flow_callbacks, the login callback's own budget per address (R-AUTH-038).
	flowCallbacks *kv.Limiter
	// deviceCodes is auth.device_code_failures, the wrong user codes of the device grant per user (R-AUTH-036).
	deviceCodes *kv.Limiter
	// ciAddress and ciSubject are the exchange's limiters (R-CI-021), taken by wireCIExchange.
	ciAddress, ciSubject *kv.Limiter
	// bastionEvents charges the download events of a Bastion registration (R-BAS-016, Q-BAS-117).
	bastionEvents *kv.Limiter
	// upstreamTests is the budget of upstream tests per principal (R-REPO-024, v1.LimiterUpstreamTests).
	upstreamTests *kv.Limiter
}

// sessionsArea is the session store: the session.Validator of the authentication
// stage and EndForPrincipal for disabling a user (R-AUTH-016).
type sessionsArea struct{ store *session.Store }

// loginArea is the OIDC and break-glass login and the handler of its browser
// routes, which every endpoint's router mounts.
type loginArea struct {
	service *oidc.Service
	handler *login.Handler
	// accounts is the connected accounts at CI providers (R-AUTH-047): the connect routes of the handler, the revocation at logout
	// and the operations of the management API.
	accounts *account.Service
}

// authArea is the authentication stage of the client listeners' chains and the
// patterns of the management API operations that are public.
type authArea struct {
	stage     auth.Authenticator
	publicOps map[string]bool
	// ignoredOps are the patterns of the operations that ignore credentials (x-quader-credentials: ignored, R-API-087).
	ignoredOps map[string]bool
	// registry signs and verifies the registry tokens of the OCI token service (R-OCI-005); the stage verifies with it,
	// the token service of the registry root issues with it. Nil in the shell, which serves no registry.
	registry *registrytoken.Signer
}

// shellArea is the authentication stage of the shell profile over an empty token
// store, so the shell has one authentication code path as well.
type shellArea struct{ auth authArea }

// endpointsArea is the rate-limit stage of each endpoint that names a class
// (R-EP-015), by endpoint name.
type endpointsArea struct {
	limits map[string]func(http.Handler) http.Handler
}

// apiArea is stage 7 of the chain and the CORS preflight (R-API-016, R-API-018).
type apiArea struct {
	rateLimit func(http.Handler) http.Handler
	preflight func(http.Handler) http.Handler
	// agent is the assistant's setting and runner, one per replica for every endpoint (wire_agent.go).
	agent v1.AgentServices
}
