# Architecture of a replica

What runs where, how a request travels through the HTTP shell, and in which order a replica starts and
stops. Requirements: [R-ARCH-001](../spec/architecture.md), [R-ARCH-005](../spec/architecture.md),
[R-ARCH-006](../spec/architecture.md), [R-ARCH-024](../spec/architecture.md),
[R-OPS-001](../spec/operations-and-observability.md), [R-OPS-002](../spec/operations-and-observability.md).

## The deployment at a glance

Quader is one Go binary with an embedded Angular UI, deployed with a Helm chart in three roles, `api`, `packages` and `worker`.
`api` replicas answer the UI and the management API, `packages` replicas the package protocols and raw files; the edge splits each
host by path between their Services, which spread requests at random, without session affinity. `worker` replicas run
background jobs; the pods of `vuln-scanner-grype` (or `vuln-scanner-trivy`, the installation's tool) and `malware-scanner-clamav` run the third-party scanners for them and are left out
of the diagram. No replica keeps state between requests. PostgreSQL is the system of record; Valkey with Sentinel holds shared
ephemeral state. Every connection can run TLS, Quader's own listeners included, and certificates are reloaded without a
restart.

```mermaid
flowchart LR
  cl["Clients<br/>browser, npm, dotnet, docker, apt, ansible-galaxy, curl"]
  subgraph k8s["Kubernetes (Helm chart)"]
    edge["Ingress controller<br/>HAProxy Ingress, HTTPS to the backend"]
    sapi["Service quader-api<br/>api pods"]
    spkg["Service quader-packages<br/>packages pods"]
    api["api Deployment<br/>quader serve --role api"]
    pkg["packages Deployment<br/>quader serve --role packages"]
    wrk["worker Deployment<br/>quader serve --role worker"]
    mig["migrate Job<br/>quader migrate up"]
  end
  pg[("PostgreSQL<br/>CloudNativePG, system of record")]
  vk[("Valkey with Sentinel<br/>shared ephemeral state")]
  s3[("S3-compatible storage<br/>blob store: package and file content")]

  cl -->|TLS| edge
  edge -->|TLS| sapi --> api
  edge -->|TLS| spkg --> pkg
  api -->|TLS| pg
  pkg -->|TLS| pg
  wrk -->|TLS| pg
  api -->|TLS| vk
  pkg -->|TLS| vk
  wrk -->|TLS| vk
  mig -->|TLS| pg
  api -.->|TLS| s3
  pkg -.->|TLS| s3
  wrk -.->|TLS| s3
```

## Packages of the shell

| Package | Responsibility |
|---|---|
| [cmd/quader/serve.go](../../cmd/quader/serve.go) | Loads the configuration, turns `SIGTERM`/`SIGINT` into a context, calls `app.RunWith`. A second signal ends the process at once |
| [internal/app](../../internal/app) | Composition root: role subsystems, start order, shutdown sequence, wiring of every infrastructure client |
| [internal/httpserver](../../internal/httpserver) | Listeners and their TLS (`ListenerTLS`), `Router` (ServeMux wrapper), the middleware `Chain`, client address, `PrefersHTML` (`accept.go`: whether `Accept` ranks `text/html` above JSON, for the raw files' index and the error page of `/docs/`), in-flight limit and memory guard (`memory.go`), gzip of JSON answers (`compress.go`) and the bound of a synchronous handler (`bound.go`; `BoundDeadline` gives a handler the time of its cut), which `v1.AnswerStage` applies by the document's marks, route-table rules, graceful shutdown (`server.go`; `linger*.go` holds a closing connection while the peer takes its last bytes, ends the hold when the peer reset the connection or nothing moved for 5 s, and resets a cut one, Q-ARCH-187; `unread_body.go` sends the answer to a request with an unread body and then discards the rest within a bound, so the close is a FIN and not an RST, Q-ARCH-446), and the endpoint model (`Endpoint`, host check, surface), see [endpoints.md](endpoints.md) |
| [internal/httpserver/caller](../../internal/httpserver/caller) | The caller of a request: `Principal`, its context (`PrincipalFrom`, `WithPrincipal`, `WithPrincipalNote`, `WithBastion`), `Stage` (stage 6, the chain's `Authenticate`), `SourceFrom` (the source of an audit event) and `ContentWriterFor`. The core chain does not import it, so a chain without authentication (the Bastion's) carries no identity model |
| [internal/tlsfiles](../../internal/tlsfiles) | Reloadable TLS material of every listener and client (leaf package), see [tls.md](tls.md) |
| [internal/syncwrite](../../internal/syncwrite) | `Copy` and `Writer`, the write of a large local file flushed every 32 MiB (leaf package): the scanner units (Q-VULN-225), the upload spool, the Bastion's fills, the offline tool and the importer (Q-STOR-486) write through it |
| [internal/flushslot](../../internal/flushslot) | `Slot`: the turn of a write-only buffer's flushes, held from before a flush takes its batch until the batch is written, dropped or back; every buffer of [R-ARCH-032](../spec/architecture.md#r-arch-032--no-state-between-requests-on-one-replica-inv-18) has one ([Q-ARCH-48830](../spec/architecture.md#q-arch-48830--a-flush-of-any-write-only-buffer-waits-for-the-one-that-is-writing)) (leaf package, standard library only) |
| [internal/clientnet](../../internal/clientnet) | `Of` and `Text`: the network a client address counts as, an IPv4 address alone, an IPv6 address as its `/64`; under every counter per client address: `auth.AddressBucket`, the starts of a command-line login, `limits.AddressPrefix`, `guard.AddressKey` of a Bastion, the documentation search's limiter (leaf package) |
| [internal/bidi](../../internal/bidi) | `IsControl`, `Contains` and `Strip`: the bidirectional controls (U+061C, U+200E, U+200F, U+202A to U+202E, U+2066 to U+2069) that display a name in another order than its characters have; `CleanPath`, the item paths of the API, the mirror's paths, the npm name rules, the Debian `Filename` of an upstream and the display names refuse them, an identity provider's display name loses them ([architecture.md](../spec/architecture.md) R-ARCH-005) (leaf package) |
| [internal/malware/picklename](../../internal/malware/picklename) | `Pattern` and `Matches`: the one rule of a path that names a pickle ([malware-scanning.md](../spec/malware-scanning.md) R-MAL-044), which the malware scanning and the Hugging Face format's Xet read ask (leaf package) |
| [internal/termtext](../../internal/termtext) | `Quote`: a text Quader did not write, as a command's plain output shows it: unchanged when printable, quoted otherwise (Q-BAK-900) (leaf package) |
| [internal/hopmark](../../internal/hopmark) | The loop mark of a remote's upstream requests: `Of` (the pseudonym of the incarnation), `Parse` and `TooMany` (what the chain's `RefuseLoops` reads and refuses), `Value` (the `Via` the outbound factory's remote clients send), `Join` (the `Via` a Bastion passes on), `Self` (the mark once system_state is read) and `Self.Refuse` (the own mark, refused by the remote engine before a flight and by the remote clients before a send) ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-025) (leaf package, `errs` and the standard library) |
| [internal/upstreamurl](../../internal/upstreamurl) | `Join`, `Dir` and `Path`: the one builder of an upstream address below a remote's URL, each segment encoded once with `url.PathEscape` and an empty, dot, NUL or backslash segment refused; the engine (`UpstreamBase`) and every format's remote adapter use it, none concatenates a path ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-025). `WithinOrigin`: the requests of an answer's redirects that stayed in the upstream's origin, from which a format reads that a name moved (R-REPO-039) (leaf package) |
| [internal/hostpattern](../../internal/hostpattern) | `Normalize`, `Check` and `Match`: the one rule of a host pattern, a remote's `extraHosts`, a client certificate's hosts and the `client_dns_names` of a listener (lower case, `*` and `?`, no port or path); the repository's validation and the client certificates' store refuse by it ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-024, R-REPO-034) (leaf package) |
| [internal/workmem](../../internal/workmem) | `Charge`: the work memory of a request, a remote's fetch or a job, a manifest's parse or an avatar's decode, charged to its ticket of the memory guard, which rides in its context as a `Charger`; `ChargeFor`: the same in the name of a holder, whose charges hold a share together (Q-BAS-37540); `Meter`: the same in steps, for a reader that learns its size while it reads, with `Err` for who runs one and has to tell the guard's refusal from its verdict; `AtOnce`: a context whose charges do not wait, for a decoder opened in a transaction (Q-ARCH-219300); `Scope`: a step of a long run, whose charges end with it ([Q-ARCH-1080](../spec/architecture.md#q-arch-1080--the-work-memory-of-a-request-is-charged-to-the-guard-before-the-work-starts)) (leaf package, standard library only) |
| [internal/panics](../../internal/panics) | `Go`, `Try` and `Contain`: the one way to run code off a request's or a job's goroutine; a panic is logged with its stack and comes back as an error (`errs.Wrap` makes it the 500 of a handler's panic), never the end of the process ([R-ARCH-028](../spec/architecture.md#r-arch-028--resource-limits-for-untrusted-package-content)) (leaf package, standard library only) |
| [internal/rowfilter](../../internal/rowfilter) | `Repo` and `Filter`: the row decision of a listing as alternatives of factors of pattern sets with the rules of a name's document path and other spelling, as the JSON the statements' `row_readable` applies; `Allows` is the same evaluation in Go ([api-and-ui.md](../spec/api-and-ui.md) Q-API-489); `Fingerprint` names a filter by what it states; the format host makes the key of a kept document from it (`readSet`, [architecture.md](../spec/architecture.md) Q-ARCH-80570, Q-ARCH-88660) (leaf package) |
| [internal/textfold](../../internal/textfold) | `Fold` (NFC, then simple case folding), `Words`, `PrefixQuery` and `Pattern`: the one case fold of text, which the writers of a folded column, every search's question and the migration Job's fill use; the database never folds ([ha-and-helm.md](../spec/ha-and-helm.md) Q-HA-511) (leaf package) |
| [internal/storedtext](../../internal/storedtext) | `Clean`, `Cut` and `JSON` (what the database refuses in foreign text becomes U+FFFD, a number outside `numeric` `null`), `Text` and `Storable` (whether a `text` column takes a text, `jsonb` a document, as it stands), see [database.md](database.md#how-to-add-a-migration) rule 9 ([architecture.md](../spec/architecture.md) Q-ARCH-1564) (leaf package, standard library only) |
| [internal/observability/health](../../internal/observability/health) | Readiness checks with debounce, the liveness watchdog, the probe handlers |
| [internal/api/v1](../../internal/api/v1) | Management API handlers and the OpenAPI document, see [http-api.md](http-api.md) |

| File in `internal/app` | Content |
|---|---|
| [app.go](../../internal/app/app.go) | `Options`, `Run`, `RunWith`, `New`, `Start`, `bootstrap`, `Shutdown` |
| [shutdown.go](../../internal/app/shutdown.go) | `shutdownBudget` and `planShutdown`: the absolute times of every shutdown phase |
| [warnings.go](../../internal/app/warnings.go) | The standing configuration warning (unset `server.base_url`): at start and every hour |
| [component.go](../../internal/app/component.go) | `Component` and the optional shutdown phases `Drainer`, `Settler`, `Quiescer`, `Flusher` |
| [roles.go](../../internal/app/roles.go) | `SubsystemsFor(role)`: the table of R-ARCH-001 as data; a role's wiring `Area`s are the steps of the list that run in it (`areasFor`); the explicit shell profile (`Subsystems.shell`) |
| [steps.go](../../internal/app/steps.go) | The wiring framework: `step`, `newStep`, `wiringSteps` (the list, in start order, with the roles each step runs in), `planSteps` (checked in `New`), `runSteps`, `part[T]`, `requireInputs`, `late[T]` |
| [areas.go](../../internal/app/areas.go) | The typed results of the steps: `keysArea`, `postgresArea`, `auditArea`, `blobArea`, `valkeyArea`, `coordArea`, the bundle `infra` that every domain step takes, and the domain areas (`repositoryArea`, `identityArea`, `authzArea`, `filesArea`, ...); an area added later declares its own result type in its own file |
| [identity.go](../../internal/app/identity.go) | Instance name (`QUADER_POD_NAME`, `POD_NAME`, `HOSTNAME` in Kubernetes, else `hostname-pid`), random instance UID, node name |
| [wire_observability.go](../../internal/app/wire_observability.go), [wire_keys.go](../../internal/app/wire_keys.go), [wire_postgres.go](../../internal/app/wire_postgres.go), [wire_audit.go](../../internal/app/wire_audit.go), [wire_blob.go](../../internal/app/wire_blob.go), [wire_valkey.go](../../internal/app/wire_valkey.go), [wire_coordination.go](../../internal/app/wire_coordination.go) | One file per infrastructure area: the step (`wireKeys`, `wirePostgres`, `wireAudit`, `wireBlob`, `wireValkey`, `wireCoordination`, `wireInfra`) and its component |
| [wire_tls.go](../../internal/app/wire_tls.go) | `startTLS`: one `ListenerTLS` per listener of the role (every endpoint listener included), the `tls` first-readiness check |
| [wire_endpoints.go](../../internal/app/wire_endpoints.go) | The endpoints this process serves, their TLS, chain and listener; see [endpoints.md](endpoints.md) |
| [access.go](../../internal/app/access.go) | `managedAccess`: the permission check of the management API, the decision point of the authz area; without one (the shell profile) nobody holds a permission |
| [facts.go](../../internal/app/facts.go) | System information from the configuration (the format list is the catalog's); the replica list from the replica registry |
| [fixture_on.go](../../internal/app/fixture_on.go) / [fixture_off.go](../../internal/app/fixture_off.go) | The `drainfixture` test build |

## The role bastion

The Bastion is a binary of its own, [cmd/quader-bastion](../../cmd/quader-bastion/main.go): it loads the Bastion's tree and runs
[internal/bastion/server](../../internal/bastion/server) without `internal/app`, so it links none of the main installation's subsystems
(the archtest's `CheckBastionBinary`, `CheckBastionModules`; [bastion.md](bastion.md#what-to-have-in-your-head-first)). It is the one
binary of the image `guidedtraffic/quader-bastion` (the [Containerfile](../../Containerfile)'s target `bastion`, `make image-bastion`),
which the chart `quader-bastion` runs with no arguments; the product's binary has no role `bastion` and no path to the Bastion's server
(the reverse rule `CheckProductHoldsNoBastion`). The server builds the same shell as the other roles (the TLS reloaders of `internal/httpserver`, the request log and metrics of
`internal/observability`, the health registry, the client address resolver) around two listeners, `:8443` and `:8081`, and enables none of the main
installation's subsystems: no PostgreSQL, no object store of the main installation, no jobs, no formats, no API, no UI. The client
listener's chain is stages 1 to 5, then the engine for every path (`Router.SetFallback`, so the engine sees the path as received); there is no
authentication stage and no rate-limit stage, because the engine's guard owns both. A path outside the mirrored families
is `404 not_found`; the server builds and runs the link, the cache, the shared state, the guard and the download buffer around the engine. [bastion.md](bastion.md) has the packages, the seams and the flows. On the main installation the chain gets a stage
between the client address and the authentication (`Chain.Bastion`, only on the default endpoint) that recognizes a Bastion request and marks its response;
for a recognized request from one of the networks its registration lists (`egress`, read from the replica's snapshot of the registrations)
it resolves the client address and the base URL again with those networks trusted (`httpserver.WithResolved`),
and it refuses a forward outside `/api/<format>/` and `/files/` before the authentication.

## What runs where

`SubsystemsFor` ([roles.go](../../internal/app/roles.go)) encodes the table of R-ARCH-001 for the roles `api`, `packages`, `worker`,
`scanner`, `web` and `all`. `api`, `packages` and `web` have a client and an ops listener, the main pool, Valkey, the change poll and the registry;
`worker` has no client listener, plus the lease pool and the job loops; `all` is both and logs a warning, and `web` (`api` and
`packages` in one process, the replica of the integration tests, never rendered by the chart) logs one too. A `worker` has no socket on `:8080`; a test proves it (`R-ARCH-001 a worker replica opens no
client socket`). `Subsystems.Families` is the list of route families the role serves (`config.RoleFamilies`).

A role also has wiring **areas** (`Subsystems.Areas`), which are the steps of the list that run in it; the step list gives each step a
role set (`roleSet` in [steps.go](../../internal/app/steps.go): `onAPI`, `onPackages`, `onWeb`, `onAll`, `onWorker`, `onShell` and the unions
`everyRole`, `withListener`, `onFilling`, `onManagement`). Every serving role has the infrastructure areas (`keys`, `postgres`, `audit`,
`blob`, `valkey`, `coordination`, `infra`) and the domain areas of its jobs (`keyring`, `formatports` (the data ports of the formats and the
view adapters over them, before `exposure` because the rule service takes the adapters as its source of stored versions, Q-ARCH-253),
`exposure`, `repository`, `virtual`, `invalidation`, `proxy`, `identity`, `authz`, `ownership`, `ci`, `vuln`, `formats`, `files`, `support`
(every replica writes its own part of a support bundle, [observability.md](observability.md#support-bundles-r-ops-027))). The areas
of the client listener are split by route family:

| Role | Route families | Listener areas it builds | Listener areas it does not build |
|---|---|---|---|
| `api` | `ui`, `api`, `ci_exchange`, `scim` | `limits`, `virtual-engine` (the explanation only, over `proxy.View`, a read-only view of the remote members), `management-host` (a Host of its own, Q-ARCH-1070), `packages-api`, `vuln-api`, `status-badges` (the store and the cache of the badges), `sessions`, `login`, `ui-assets` (the UI's shared asset store, [web-ui.md](web-ui.md#the-shared-asset-store)), `auth` (with sessions), `endpoints`, `api`, `ci_exchange` | `proxy-engine`, `formathost` |
| `packages` | `packages`, `files`, the exchanges of npm and ovsx below a registry URL | `limits`, `proxy-engine`, `virtual-engine`, `formathost`, `auth` (tokens only), `endpoints`, `api`, `ci_exchange` (whose router keeps only those exchanges) | `sessions`, `login`, `ui-assets`, `packages-api`, `vuln-api`, `status-badges` |
| `web`, `all` | all | the union | none |
| `worker` | none | `packages-api` and `vuln-api` (for the renderer of the Bastions' public catalogue, [bastion.md](bastion.md#the-public-catalogues-builder-package-p6)), `bastion-catalogue`, `status-badges` (the job and its trigger, [status-badges.md](status-badges.md)) | all the others |
| `scanner` | none | the area `scanner` alone: no infrastructure area at all | everything else |

The area `mirror` (the mirror's counters and gauges and, at the first job of a process that claims one, the engine, [mirror.md](mirror.md)) is on every role: its gauges are what the alerts read (Q-OPS-171). The area `mirror-engine` (the remote engine and the format host behind `mirror.Host` and the upstream catalogue's lent upstream: the client path's in `web` and `all`, an engine of its own in `worker` and `api`, built at its first use) is built on every role but `packages`: the roles with job loops (Q-ARCH-316) and the roles of the management API, whose catalogue reads an upstream through it ([remote-curation.md](../spec/remote-curation.md) Q-CUR-60).

Which format host a process has, and who asks it ([Q-ARCH-26810](../spec/architecture.md#q-arch-26810--a-workers-jobs-ask-the-one-format-host-the-worker-has)):

| Role | `App.host` is set by | The files seam and the attestations of the signing (`App.seamHost`) get |
|---|---|---|
| `packages`, `web`, `all` | `wireFormatHost`, at the start | that host |
| `api` | `wireManagementHost`, at the start; no remote engine | that host; what would need an upstream answers `errs.ErrUpstreamElsewhere`, and the files layer enqueues the job ([Q-ARCH-33160](../spec/architecture.md#q-arch-33160--what-api-would-have-to-ask-an-upstream-for-becomes-its-job)) |
| `worker` | `mirrorHostBuilder.buildHost`, at the first question of a job, a pass, an attestation or the signature gate | the builder's host, or the cause it cannot be built for |

A process binds one host: `Bind` registers a format's metrics.

A `worker` therefore runs the deletion, token and fold jobs on the same services an `api` replica has, and builds no session store, login
or limiter. The test `TestR_ARCH_001_RoleTableIsData` ([roles_table_test.go](../../internal/app/roles_table_test.go)) holds the table as
data and compares `SubsystemsFor` with it. The **shell profile** (`Options.SkipInfrastructure`, the `drainfixture` build) is
`Subsystems.shell()`: the listeners, the `keys` area and the `shell` area (the authentication stage over an empty token store), no
PostgreSQL, Valkey or object store; it keeps the role's families. It is a named profile, not what is left when a step finds a nil component
(Q-ARCH-209). `New` checks the step list against the role (`planSteps`), so a role whose steps cannot be satisfied does not start.

**Optional inputs** (Q-ARCH-300). A step may mark an input optional with `withOptional(zero)` in the step list. `auth` takes `sessionsArea`
optionally (`packages` has no `sessions` area: the stage is built over tokens only and ignores a session cookie), `virtual-engine` takes
`proxyEngineArea` optionally (`api` has no `proxy-engine` area: the engine is built over the read-only view). The step requires the part
exactly when the role enables its area (`a.sub.Has(...)`), so the role decides, not a nil check; `planSteps` keeps the order check for a
role that enables both. `requireServing` (step 9) asks for the parts of the areas the role enables, not for every part.

**What `api` has instead of a format host** (Q-ARCH-301, Q-ARCH-1070). Only the explanation of a resolution reaches an engine on `api`.
The area `management-host` ([wire_management_host.go](../../internal/app/wire_management_host.go)) builds there, after the virtual engine,
a `formathost.Host` with the item store, the package store, the decision point and the virtual engine as its Resolver, without remote
engine and dispatcher: the format's `ServeCheck` reads its stored marks through it, the signature gate classifies through it
([Q-SIG-20770](../spec/signatures.md#q-sig-20770--every-role-that-holds-the-gate-binds-the-classification-to-the-format-host-it-builds)),
and an operation of the management API that a format decides (the deprecation, R-API-085) writes through it. On `web` and `all` the area is
the format host. An operation of that kind adds its needs to the table `managementNeeds` of
[roles_wiring_test.go](../../internal/app/roles_wiring_test.go), and its integration case sends it to a replica of the role `api`. **Unserved families** (Q-ARCH-302,
Q-ARCH-306): every path rule of a chain stage asks `httpserver.Endpoint.ServesRequest` first, so a request of a family the process does not
serve is the request to `/does-not-exist`, before and after authentication. The authentication stage is given `EndpointRules.Served` and
its rules read the paths of `rulePaths` ([stage.go](../../internal/auth/stage.go)): `""` for an unserved family, which no rule matches (no
exchange, no always-open route, no public operation, no session-cookie path rule, no hard limit of `/api/v1`, the challenge of an unknown
path). Of a served family, the limiting rules read the unescaped path the router routes by and the opening rules the escaped path as
received (R-AUTH-037). The preflight and stage 7 ask `familyServed` ([ratelimit.go](../../internal/api/v1/ratelimit.go)): no header of the management API,
no CORS answer, no rate-limit class. A new path rule in a stage asks the same question; `TestR_ARCH_001_AFamilyOfTheOtherRoleIsAnUnknownPath`
([roles_test.go](../../test/integration/roles/roles_test.go)) compares status, header and body of every unserved family with
`/does-not-exist` and fails on a rule that does not.

A client listener exists per **endpoint** (R-EP-002): the default endpoint on `server.listen` and every entry of
`server.endpoints` that belongs to the process's pool (`QUADER_POOL_NAME`) and whose surface holds a family of the role
(`servesEndpoint`, [wire_endpoints.go](../../internal/app/wire_endpoints.go)). A process in a pool no endpoint names opens those without a
pool, `all` opens every one, a `worker` none. The endpoint's effective surface on the process is its configured surface intersected with
the role's families (`httpserver.ForRoleFamilies`, Q-ARCH-298). Each endpoint has its own `http.Server`, router (built from its surface),
chain instance and TLS block; the sections below describe the chain once, [endpoints.md](endpoints.md) says what differs per endpoint.

The limiters' fallback count (`replicaCount`) is the live replicas of the role in the pool plus the `all` replicas (Q-ARCH-303). The fetch share does not use it: the proxy engine divides by `cluster.FillCount`, the live replicas that fill client misses
(`packages`, `web`, `all`, pools included; [wire_proxy_engine.go](../../internal/app/wire_proxy_engine.go), Q-ARCH-297, Q-OPS-165).
The content routes of `api` (`/api/v1/projects/{projectKey}/repositories/{repoKey}/content/{path}`, R-API-025, Q-UI-106) are registered with `/files/`
in [wire_files.go](../../internal/app/wire_files.go) and dropped by family from the router of `packages`; the files service
behind them reaches the format's serve check through the host of the area `management-host`.

A `worker` claims the queues of `jobs.queues`, or all but `jobs.exclude_queues` (R-ARCH-016, built:
[coordination.md](coordination.md#queues-and-the-queues-a-process-claims)); the advisory sync runs on the queue `vuln`.

**The role `scanner`** (R-ARCH-036, ADR-212) is the one role without data credentials: `SubsystemsFor("scanner")` has the area `scanner`
(the step `wireScanner`, `onScanner|onAll`, which builds nothing in `all`), the ops listener and the
scanner's listener on `server.listen`, and no main pool, Valkey, registry row or client listener. Its configuration load resolves no secret
file and validates only the keys it reads (`config.ScannerReads`, Q-ARCH-527). It is the first seam between roles: the worker calls it
over mutual TLS, and it pulls from the scan listener that `packages`, `web` and `all` open on `server.scan_listen` (the reserved endpoint
`scan`, R-ARCH-037). The role `all` builds no scanner of any kind and opens the scan listener only when `server.scan_listen` names it
(Q-ARCH-563). A pod of `vuln-scanner-grype` or `vuln-scanner-trivy` runs a second process of the role, the loader of the kind `grype-db` or `trivy-db`, which opens no listener
but its operations listener (Q-ARCH-564). The request path and the files are in [vulnerabilities.md](vulnerabilities.md#the-role-scanner); the TLS of the links is
[TLS between Quader's pods](#tls-between-quaders-pods) below.

## Request path (client listener)

```text
capListener ── at most 4 × max_in_flight open connections; at the cap the oldest idle one is closed, else Accept waits (conncap.go)
net/http server ── track (stall deadlines, active-request registry for the shutdown)
  └─ 1 recovery        panic -> 500 problem "internal"; logger into context; r.Pattern resolved; Connection: close while draining
     └─ 2 trace        observability Tracer.Middleware (traceparent, trace ID)   [injected]
        └─ 2 request ID  X-Request-Id = trace ID (minted if no trace stage); X-Quader-Replica for replica_header=always; OnRequest hook names the handler
           └─ 3 request log + metrics   observability.RequestLog               [injected]
              └─ 4 in-flight limit, then the replica's memory guard (slots, heap gate, kernel share)   503 server_busy + Retry-After: 1
                 └─ 5 client address    Resolver: peer, trusted proxies, base URL; Annotate hook; per endpoint: effective host, host check (421), binding
                    └─ preflight  CORS preflight of an allowed origin, answered before authentication (Q-API-138)
                       └─ 6 authentication (caller.Stage) principal or anonymous (bearer token or session cookie); invalid credential -> 401; X-Quader-Replica for authenticated callers
                       └─ 7 rate limits: api_read, api_write, api_anonymous, api_image classes (cluster-wide in Valkey, per-replica share as fallback; ADR-102)
                          └─ 8 Router (ServeMux): API operations, /ui/, ... ; unmatched -> 404 problem, wrong method -> 405 + Allow
                                                  (404 where the route hides its methods from the caller, Router.HideMethods)
```

`track` ([server.go](../../internal/httpserver/server.go)) bounds a peer that stops moving bytes, never the server's own work (Q-ARCH-403): body chunks move the read and write deadline, both deadlines are released when the body ends (and none is set for a request without a body; over HTTP/2 each is a running stream timer), `stallWriter` arms the write deadline before every response write and clears it after one that succeeded, and the handler's return arms it once more for what net/http still has buffered. A deadline a handler sets through `http.ResponseController` reaches `stallWriter`, which takes it for the next write where it is the earlier one; no handler clears one itself. `HTTP2Config.WriteByteTimeout` bounds the connection of the streams. A test of these deadlines must not depend on wall-clock gaps over a socket: `TestStallTimeout` records the deadlines set on the connection instead.

`capListener` ([conncap.go](../../internal/httpserver/conncap.go)) takes a place for each connection it accepts, at most
`httpserver.ConnectionCap` of the endpoint's in-flight limit, and one of the process's `ConnectionBudget`, which every client listener
shares and `startMemoryGuard` sizes from the Go memory limit
([Q-ARCH-40690](../spec/architecture.md#q-arch-40690--the-connections-of-a-process-share-a-tenth-of-its-go-memory-limit)). One listener at a time takes a place of the budget (`turn`), so the place of a connection
it closed goes to its own. At the cap it calls `Server.closeOldestIdle`, which closes the
connection idle longest from `Server.idle`, the idle connections in the order `connState` saw them turn idle (net/http calls it
after the answer is written, so a client's read of its answer does not settle that order); it evicts only after a
connection has arrived, because net/http calls `Accept` again at once. Without an idle connection it waits for a place or for
`connState`'s wake of a connection that turns idle. It logs once when it starts to wait and once when an accept finds room again
([Q-ARCH-1081](../spec/architecture.md#q-arch-1081--a-client-listener-holds-at-most-four-connections-per-request-of-its-in-flight-limit-and-the-oldest-idle-one-makes-room)).
The ops listener and a scanner's listener have no cap.

[chain.go](../../internal/httpserver/chain.go) builds this in one function; a test records the order
(`R-ARCH-005 stages run in the fixed order`). The route label of the log and the metrics is
`r.Pattern`, resolved by the outermost stage with `Router.Pattern`, because every stage that copies the
request would otherwise hide the mux's own pattern from the log stage.

The ops listener ([ops.go](../../internal/httpserver/ops.go)) serves `GET /healthz`, `/readyz`,
`/metrics` through the same recovery and request-ID stages and an optional request log. It has no
in-flight limit and no memory guard, so a probe is never refused because the request pool is busy.

### From the caller to the decision

```text
stage 6  caller.Stage(authenticate(rt)) ── endpointRules ──► auth.Authenticator.Authenticate(r, rules)
           1. NuGet API key (on a route that declares it)      2. Authorization: Bearer | Basic -> token.Validator
           3. session cookie -> session.Validator (+ CSRF)     4. none -> anonymous, if allowed
           a present credential that is invalid -> 401, never the next source
         principalFromResult(res) ──► caller.Principal in the context
handler  management API: authorization step -> v1.Access.Require   (v1.NewAccess(decider), one index per request)
         files, formats: edge.SubjectFrom(r) -> Decider.DecideOn(ctx, idx, subject, Coordinate) -> Decision
                         Allow | DenyUnauthenticated 401 | DenyHidden 404 | DenyVisible 403 | DenyStale 503 | DenyEpochUnknown 412
```

- **Two types, two converters.** The edge's value is `caller.Principal`, the domain's are `auth.Result` and `authz.Subject`. Only
  `principalFromResult` ([m1_convert.go](../../internal/app/m1_convert.go)) and `edge.SubjectFrom`
  ([subject.go](../../internal/api/edge/subject.go)) convert between them; a field added to one side is added there.
- **No domain package imports `httpserver`**, and `authz` imports `auth/principal` and `auth/token`, never `auth`
  ([internal/archtest](../../internal/archtest/layers.go) holds the layers).
- **The principal carries no administrator flag.** `authz` decides a capability from role bindings, the token's scope and the kind of the
  principal (the local administrator holds `admin` without a binding, R-AUTHZ-010). Its groups are resolved at request time (R-AUTHZ-002);
  a token carries none.
- **Hidden and missing are the same bytes.** Authorization runs before the lookup, and a missing resource answers `authz.NotFound()`.

### Stage 4 and the memory guard

[memory.go](../../internal/httpserver/memory.go) holds `MemoryGuard`, which every endpoint's chain of a replica shares
(`Chain.Memory`); [internal/app/memory.go](../../internal/app/memory.go) builds it at `Start` (R-ARCH-005,
[Q-ARCH-240](../spec/architecture.md#q-arch-240--a-replica-admits-what-its-memory-holds-memory-slots-and-a-heap-gate-in-step-4)).

1. `Runtime.ApplyGoMemoryLimit` ([runtime.go](../../internal/config/runtime.go), which the Bastion's `server.New` calls too) sets the Go memory limit of R-HA-036: `runtime.memory_limit_ratio` × `runtime.memory_limit_bytes`, unless
   `GOMEMLIMIT` is in the environment. No limit known means no guard (`NewMemoryGuard` returns nil, which admits everything), and a
   warning.
2. `requestMemory` is what a download of a large object holds, the request bytes: `blob.DownloadBufferBytes` (the verified
   download's buffer, rounded to its pool class) + `storage.object_store.http.receive_window` + `requestOverhead` (128 KiB; 100 downloads of
   5 and 8 MiB held open hold 623 to 642 KiB of live heap and stacks each, `TestHeldDownloadCost`, which measures 5 and 8 MiB
   because a Linux loopback send buffer autotunes up to 4 MiB and then takes a whole 1 or 2 MiB file). The guard counts bytes
   ([Q-ARCH-328](../spec/architecture.md#q-arch-328--admission-charges-the-bytes-a-request-holds-and-the-caches-hold-now-not-a-worst-case-per-request-and-the-caches-budgets)):
   `Admit` adds the request bytes to `used` in a compare-and-swap loop and refuses with `memory_slots` when `used` would pass
   0.8 × limit less the caches' bytes (`App.cacheBytes`, the sum of `cache.Registry.Stats()` read with every heap sample), unless
   nothing else is held. The caches' byte budgets (`cacheBudgets`, the bounds in the registry's stats, Q-ARCH-243) are not subtracted; they are the floor
   that the chart checks, and `checkCacheBudgets` logs an error where they reach the low-water mark, once every part has registered its caches.
   `Admit` returns a `Ticket`; `Chain.inflightStage` puts it in the request's context. `blob.Store.Open` (option
   `blob.WithMemory(httpserver.SettleMemory)`) calls `Ticket.Settle(blob.DownloadCost(size))` (`blob.RangeCost` for a range), which lowers the charge to the
   overhead plus the buffer class of that size plus `min(size, window)` and returns an undo that the reader's `Close` calls
   (a failed open calls it at once; [Q-ARCH-330](../spec/architecture.md#q-arch-330--the-charge-of-a-request-is-the-overhead-and-the-readers-it-has-open-now)).
   The charge is the overhead plus the readers open now, so objects read one after the other never pass the admission charge.
   A released ticket settles nothing. `proxy.Options.Detach` (`MemoryGuard.Flight`) gives a remote's flight a ticket of its own
   ([Q-ARCH-1566](../spec/architecture.md#q-arch-1566--what-a-remotes-fetch-reads-counts-against-the-replicas-memory)): no admission charge, settles
   nothing, charges work through `chargeFlight`, which lets one flight at a time (`pass`) go past the free share, and waits up to
   `FlightWait`, 30 s; `Engine.runFlight` ends it before the waiters read. `formathost.Options.Detach` gives the same to the renewal of a
   remote's page a screen read ([view_refresh.go](../../internal/formathost/view_refresh.go)). `jobRunWrap`
   ([wire_coordination.go](../../internal/app/wire_coordination.go)) gives every run of a job such a ticket and ends it with the run
   ([Q-ARCH-179560](../spec/architecture.md#q-arch-179560--every-process-that-runs-jobs-has-a-memory-guard)). A process with workers and no client endpoint gets its
   guard from `startJobGuard`: charges and heap gate, no door, no liveness watch. Within a run, `workmem.Scope(ctx)` returns a context whose
   charges end with the step (`Ticket.ChargeScope`, a ticket `within` the run's): `mirror` opens one per request, a reindex one per
   archive, `signature-verify` one per check. What a run's upstream hands out outlives such a step: `workmem.Take` charges it to the run until the
   run asks for the next ([last.go](../../internal/workmem/last.go), [Q-ARCH-192350](../spec/architecture.md#q-arch-192350--what-a-job-is-handed-is-charged-until-it-asks-for-the-next)). `workmem.Waited` tells how long a step's own charges took, one that still waits included. Nothing is refused half way. The ticket rides in the context as the `workmem.Charger` of
   [internal/workmem](../../internal/workmem/workmem.go); `Ticket.ChargeWork` charges a request's own work (a manifest's parse,
   an avatar's decode) on top, through `chargeWork` with the request's own charges counted as its own, and waits on `workRoom` (closed
   by a release, a sample whose caches fell and a heap gate that opens, only while `waiting` is above zero) up to `WorkWait`, 2 s; then
   it returns the refusal `Chain.shed` answers (`503 server_busy`, `Retry-After: 1`), which the handler renders in its path's shape, and
   calls the chain's `OnShed`. `Ticket.ChargeWorkNow` (`workmem.ChargeNow`) refuses without the wait and counts the same. `Ticket.ChargeWorkFor` does the same in a holder's name: `hold` keeps what each holder's charges hold and lets
   them take `budget / WorkShare` together, one request alone always (`work_share`, Q-BAS-37540)
   ([Q-ARCH-1080](../spec/architecture.md#q-arch-1080--the-work-memory-of-a-request-is-charged-to-the-guard-before-the-work-starts)). `Slots()` is (0.8 × limit − caches) ÷ request bytes and `InUse()`
   the charges in the same unit, rounded up: the two gauges keep their names.
3. `Run` reads `/gc/heap/live:bytes` + `/memory/classes/heap/stacks:bytes` every 50 ms (`/metrics`: `go_gc_heap_live_bytes`, which
   `observability.NewMetrics` adds to the Go collector's series, and `go_memstats_stack_inuse_bytes`). At 80 % of the limit the gate closes
   (`Admit` refuses with `heap`) until the value is below 70 %. Why not the allocated heap: near the Go limit it is high by design.
   A closed gate that sees `/gc/cycles/total:gc-cycles` unchanged for a second calls `runtime.GC` (Q-ARCH-242): an idle replica
   would otherwise keep the last cycle's high value for two minutes. While the closed gate's heap less the charges stays at the 70 %
   mark, `HeapGateProgress` returns when that began, and the watchdog's entry `memory.heap_gate` (`watchHeapGate`) fails liveness after
   `HeapGateStuck`, 5 minutes ([Q-ARCH-40700](../spec/architecture.md#q-arch-40700--a-replica-whose-heap-gate-stays-closed-on-retained-memory-reports-itself-not-live)).
4. The kernel's share ([Q-ARCH-500](../spec/architecture.md#q-arch-500--the-kernels-share-of-the-container-holds-the-send-buffers-of-the-requests-and-the-guard-charges-and-reads-it)):
   `kernelGate` asks `httpserver.KernelMemory` ([cgroup.go](../../internal/httpserver/cgroup.go)) for a reader of `sock` + `kernel`
   of the replica's cgroup v2 (`/proc/self/cgroup`, then `/sys/fs/cgroup/<path>/memory.stat`), which it returns only when the
   cgroup's `memory.max` is `runtime.memory_limit_bytes`; otherwise the start logs why there is none (on macOS, and in the
   integration tests, whose processes share the CI job's cgroup). The budget is `runtime.memory_limit_bytes` − the Go limit.
   `Chain.inflightStage` wraps the response writer of every admitted request in a `kernelWriter`
   ([kernelwriter.go](../../internal/httpserver/kernelwriter.go)): its first `WriteHeader` (not a 1xx), `Write`, `ReadFrom` or
   `Flush` calls `Ticket.waitKernel`, which charges `kernelRequestMemory` (twice `server.send_buffer`, the `SO_SNDBUF` that
   `lingerListener.Accept` sets on every client connection; with `0` the third value of `net.ipv4.tcp_wmem`) against 0.8 × the
   budget less `kernExtra`, what the kernel held beyond the charges at the last sample. While it does not fit, the response
   waits on `kernelRoom`, a channel that a released charge or a sample whose `kernExtra` fell closes; the request's context
   ending stops the wait and the response writes nothing. A request that never writes (one waiting for the database) holds no
   kernel charge. Each sample also moves the kernel gate: closed at 80 % of the budget, open below 70 %, refusing with
   `kernel`. `Slots()` is the Go count, `Writers()` the kernel's (logged at start as `kernel_writers`). The forced
   reproduction that measured why (a container of 1 GiB, clients that stop reading) is described in Q-ARCH-500; it needs Docker
   and the integration stack and is not part of a test tier.
5. `Chain.shed` answers every refusal the same way, `503 server_busy` with `Retry-After: 1`, rendered through the path's error
   shape, and calls `OnShed(reason)`, which the composition root counts in `quader_http_requests_shed_total{endpoint,reason}`.

The endpoint's `max_in_flight` is asked first and its slot released if the guard refuses. The charges are what makes a burst safe:
admission happens before the request allocates, so the heap gate alone would admit a whole burst inside one GC cycle, and the
kernel gate alone a burst whose send queues fill after its sample; a response takes its kernel charge before its first byte, so
no burst of responses passes the kernel's mark either. What they do not see is a cache that grows after the
admission (H-539): that is the heap gate's; and the queued bytes of responses that have ended, which the next sample subtracts.

Every route of a listener is registered through `httpserver.Router`. The generated API operations, the
UI and later the format dispatcher all use `Router.Handle`, so `Router.Patterns()` is the whole route
table. At start-up the composition root runs two checks over it: `Document.CheckRoutes` (API routes and
`api/openapi.yaml` agree in both directions) and `httpserver.CheckRouter` (below `/v2/` nothing but the one pattern mounted
through the registry's enforcement point and its uncleaned prefix, below `/.well-known/` nothing but the bound paths the formats
declare (`Dispatcher.BoundPaths`), no wildcard first segment, no pattern a scratch ServeMux serves a path of `/v2/` with, no fallback handler, R-HA-041,
R-EP-006, Q-ARCH-390). A violation stops start-up and names the pattern. Every endpoint has its own router and the checks run over each: `CheckSurface`
(no route of a family outside the endpoint's surface) and `CheckRouteTable`, which now also reserves `/.well-known/`
(R-EP-006). The `Document.CheckRoutes` comparison runs for the endpoints that serve `api`.

### Client address and base URL

[clientaddr.go](../../internal/httpserver/clientaddr.go) is the only place that reads `Forwarded`,
`X-Forwarded-*` and `Host` (R-ARCH-006). The client is the TCP peer unless the peer lies in
`server.trusted_proxies`; then it is the right-most address of the forwarding header that is not itself
trusted. An entry that is not an address stops the walk and leaves the proxy as the client.

`server.forwarded_header` (`x-forwarded-for` # default, or `forwarded`) names the **one** header family
the edge rewrites. The resolver reads that family for the client address, the scheme and the host, and
**never falls back to the other**: a client can send both, and the edge appends its observation to
only one, so a fallback (or a preference for the other) lets a client choose its own address. The
`forwarded` family is `Forwarded: for=`, `proto=`, `host=` of RFC 7239; the `x-forwarded-for` family is
`X-Forwarded-For`, `-Proto`, `-Host`, `-Port`. A prefix that covers every address (`0.0.0.0/0`, `::/0`) is
refused in `server.trusted_proxies`, by the config loader and again by `NewResolver`. Forwarded scheme and
host change the base URL only from a trusted peer and only when the origin is one of
`server.additional_base_urls` (or `server.base_url` itself). Handlers read `httpserver.InfoFrom(ctx)`.

Every response of both listeners carries `X-Content-Type-Options: nosniff`, set once by the outermost
stage of the chain ([chain.go](../../internal/httpserver/chain.go)).

## TLS on the listeners

Both listeners serve TLS when their block has certificates (R-ARCH-035): the client listener from `server.tls`, the
ops listener from `server.ops_tls` (`inherit: true`, the default, takes `server.tls`'s pairs, `min_version` and
`reload_interval` without client certificates; `inherit: false` is its own block). Without certificates a listener is
plain HTTP; a TLS client listener beside a plain ops listener is refused by the configuration.

```text
startTLS (step 2)                        per handshake
  NewListenerTLS("ops", OpsListenerTLS)    GetConfigForClient ── one *tls.Config per material generation
  NewListenerTLS("client", server.tls)       GetCertificate ── SNI: exact name, wildcard, else the first pair
  AddReadiness("tls", Loaded…, first)        ClientAuth + ClientCAs (client_auth, client_ca_file)
                                             VerifyConnection ── client_dns_names, client_crl_file, a link's name
Serve
  ListenerTLS.Run ── poll every reload_interval, swap on content change, keep the old pair on a bad one
```

`httpserver.NewListenerTLS` never fails on a file: a pair that does not load at start lets the listener bind and refuse
handshakes, and the `tls` check holds the first readiness until it loads (no restart). A rotation that does not load
keeps the previous pair, counts `quader_tls_reload_errors_total` and logs an error; readiness does not change. TLS 1.2
offers ECDHE AEAD suites only, ALPN offers `h2` and `http/1.1`. Each further endpoint listener takes its own block
the same way, with the reloader label `client:<endpoint>` (R-EP-004, [endpoints.md](endpoints.md#tls)). Details, rotation and
tests: [tls.md](tls.md).

### TLS between Quader's pods

The two links of the image scanning (R-ARCH-038) are mutual TLS with the pair of `server.tls` on both sides and the trust anchor
`server.internal_tls.ca_file`, which no other connection reads:

| Side | Built by | What it does |
|---|---|---|
| the scanner's listener (`scanner`, `all`), the scan listener (`packages`, `web`, `all`) | `httpserver.NewLinkListenerTLS` ([link_tls.go](../../internal/httpserver/link_tls.go)) | serves the pair, requires a client certificate that chains to the internal CA and lists one of the names it admits exactly (`HasName`, `PeerName`: no wildcard, no common name; the scanner's listener `vulnerabilities.images.scanner.client_name`, the scan listener `server.scan_clients`, a list with an entry per kind of scanner; empty in the role `all`), whatever `server.tls.client_auth` says; reloads like every listener |
| the worker's client to the scanner, the scanner's client to the scan listener | `httpserver.NewLinkTLS` and `outbound.LinkClient` ([outbound/link.go](../../internal/outbound/link.go)) | presents the first pair of `server.tls`, verifies the far end against the internal CA under the link's `server_name` (else the URL's host) and, for a DNS name, requires it listed exactly (`VerifyConnection`); follows no redirect; one connection per call; the reloader's kind is `client` |

`httpserver.ClientAuthFit` checks that the pair allows client authentication (the extended key usage `client auth`, or none): the worker
at start and before each call, logging the reason once per loaded pair; the scanner in its readiness, so a scanner whose pair does not stays
not ready (R-HA-063). Without `server.tls` both links are
plain HTTP (the chart's `tls.enabled: false`, H-1043). The only place that dials is still the outbound package (R-ARCH-022).

## Start-up

`App.Start` returns after step 2; `bootstrap` runs the rest in the background so a replica that cannot
reach PostgreSQL stays alive and unready.

| Step (R-ARCH-024) | Where |
|---|---|
| 1 configuration | `config.Load` in `serve.go` |
| 2 logging, metrics (with the TLS families), tracing; the listeners' TLS and the `tls` check (`startTLS`); ops listener; readiness 503, liveness 200 | `Start`, [wire_tls.go](../../internal/app/wire_tls.go) |
| 3 PostgreSQL pools, schema gate, `system_state` facts (an unreachable database or a schema that is behind is retried with backoff, readiness stays 503; a configuration error, a failed preflight or a schema floor above this binary ends the process; the component closes the pools it opened on every error or cancel return, because `startComponent` records a component only after `Start` succeeded) | `wirePostgres`, `postgresComponent` ([wire_postgres.go](../../internal/app/wire_postgres.go)) |
| 4 audit: retention check, `audit_maintain_partitions()` until the current and next month exist, the recorder | `wireAudit` ([wire_audit.go](../../internal/app/wire_audit.go)) |
| 5 key ring; `outbound.New` with its `Err()` as a first-readiness check (the first step of the list, a configuration check) | `wireKeys` ([wire_keys.go](../../internal/app/wire_keys.go)) |
| 6 object store: wait while `outbound.Err()` reports a problem (a CA file of `proxy.outbound.tls.ca_files` that loads later clears it without a restart), `config.ResolveConnections` (the `_file` keys of each connection), per connection `s3.NewFromFactory` (a `ca_file` that does not load is a configuration error) and `blob.NewGuard`, `blob.NewConnections`, `blob.New`, `RecordConnections` (retried while PostgreSQL does not answer; a changed fixed property ends the process), `blob.AwaitConnections` (the start check of every connection; ready once one without drain passed and every such connection answered once, a configuration error ends the process, Q-STOR-252), the `objectStore` check (reported, gating with `health.require_object_store`), the garbage collector on `worker` and `all` (handed to the `gc` job kinds through `late[*blob.Collector]`) | `wireBlob` ([wire_blob.go](../../internal/app/wire_blob.go)) |
| 7 Valkey in the background with `kv.WithKeyspaceID`; signals; change log and cache registry (`invalidation` check); replica registry; on `worker` and `all` the lease manager and the job worker (worker first, then leases), on `web` only the `jobs.Queue` | `wireValkey`, `wireCoordination` ([wire_valkey.go](../../internal/app/wire_valkey.go), [wire_coordination.go](../../internal/app/wire_coordination.go)); `wireInfra` ([wire_keys.go](../../internal/app/wire_keys.go)) bundles the results into the `infra` value and refuses a nil member by name |
| 8 the domain areas, in the order of the list: the key-ring canary (`wireKeyRing`), the exposure ceiling and rule service (`wireExposure`), the repository snapshot and service (`wireRepository`), the routing of virtual repositories (`wireVirtual`), the cache invalidation (`wireInvalidation`), the upstream clients with the binding of the remote settings (`wireProxy`), the identity stores (`wireIdentity`), the grant index (`wireAuthz`), package ownership (`wireOwnership`), the CI issuer and key service (`wireCI`), the format contract (`wireFormats`: data-port bindings, storage hooks and the files seam), the item store and files service (`wireFiles`); on a replica with a client listener the proxy and virtual engines (`wireProxyEngine`, `wireVirtualEngine`, which takes the item store from `filesArea`), the format Host and dispatcher (`wireFormatHost`, which requires the virtual engine), on `api`, `web` and `all` the Host of the management operations a format decides (`wireManagementHost`: the format host, or on `api` a Host with the virtual engine as its Resolver, Q-ARCH-1070), the package screens' services (`wirePackagesAPI`), the limiter set (`wireLimits`), the sessions (`wireSessions`), the OIDC and local administrator login (`wireLogin`), on `api`, `web` and `all` the UI's shared asset store, which publishes the build's hashed files before the replica turns ready (at most a minute, then without them) and starts the keeper (`wireUIAssets`, Q-HA-123), the authentication stage (`wireAuth`), the endpoints' rate-limit classes (`wireEndpoints`), the API stage (`wireAPI`) and the CI token exchange over the limiters of `wireLimits` (`wireCIExchange`); the shell profile has `wireShell` instead. Then `requireServing` refuses to open the client listener when an area it serves is missing | [steps.go](../../internal/app/steps.go) (`wiringSteps`), [wire_repository.go](../../internal/app/wire_repository.go), [wire_virtual.go](../../internal/app/wire_virtual.go), [wire_invalidation.go](../../internal/app/wire_invalidation.go), [wire_proxy.go](../../internal/app/wire_proxy.go), [wire_identity.go](../../internal/app/wire_identity.go), [wire_login.go](../../internal/app/wire_login.go), [wire_api.go](../../internal/app/wire_api.go), [wire_authz.go](../../internal/app/wire_authz.go), [wire_files.go](../../internal/app/wire_files.go), [wire_management_host.go](../../internal/app/wire_management_host.go), [wire_ownership.go](../../internal/app/wire_ownership.go), [wire_ci.go](../../internal/app/wire_ci.go), [wire_formats.go](../../internal/app/wire_formats.go), [wire_exposure.go](../../internal/app/wire_exposure.go), [wire_ui_assets.go](../../internal/app/wire_ui_assets.go) |
| 9 client listeners (`web`, `all`): one per endpoint of the process, all bound before the replica can be ready | `startClient`, [wire_endpoints.go](../../internal/app/wire_endpoints.go) |
| 10 `startup` check passes | `bootstrap` sets the flag and refreshes the checks |

At start, and again every hour while the replica runs, `standingWarnings` logs at WARN level a `server.base_url`
unset on a replica with a client listener (R-OPS-005: URLs then come from the request's `Host`).

Before serving, `freezeRegistries` freezes the sealed columns, the revision columns and the table registry; the job
registry ([wire_jobs.go](../../internal/app/wire_jobs.go)) is frozen where it is built: the kinds other packages put in
`jobs.Default`, the coordination kinds, and `gc` / `gc-full` with their tasks (schedules from `maintenance.tasks`,
fallback `*/30 * * * *` and `0 2 * * 0`, dedup key `gc`), the storage tasks of the several connections (`orphan-sweep`,
[wire_storage_sweep.go](../../internal/app/wire_storage_sweep.go)) and the other domains' kinds. It is a registry per replica, not `jobs.Default` itself, so
several replicas in one test process do not collide.

Readiness: `startup`, `database`, `schema`, `invalidation`, `outbound` gate; `tls` (when a listener serves TLS) gates the
first readiness only: every listener pair and client CA has loaded once (until then the ops listener answers with a
temporary certificate, `/healthz` 200 and `/readyz` 503, so HTTPS probes do not restart the container, Q-ARCH-36); `objectStore` gates the first readiness only
unless `health.require_object_store`; `valkey` is reported and holds back the first readiness only on a configuration
error (Q-HA-13). Step 10 (`bootstrap` in [app.go](../../internal/app/app.go)) waits for the Valkey client's first answer,
accepted or refused, for at most `valkey.startup_answer_timeout` before the `startup` check passes; meanwhile that check's
reason is `waiting_for_valkey` (`startupCheck`, `awaitValkeyAnswer` in [wire_valkey.go](../../internal/app/wire_valkey.go),
[Q-HA-330](../spec/ha-and-helm.md#q-ha-330--step-10-waits-for-valkeys-first-answer-and-the-startup-check-names-the-wait)).
`/readyz?verbose=1` shows Valkey only through the fixed reason codes `connecting`,
`no_sentinel`, `timeout`, `auth_failed`, `circuit_open`, `probe_failed`, `unsupported`, `config_error`, `closed`
([wire_valkey.go](../../internal/app/wire_valkey.go), `valkeyCheck`); the free text with addresses
stays in the log and in the authenticated replica list. Checks are cached and debounced (`health.failure_threshold`, `health.success_threshold`); probes never
run a check. A cached result carries the duration of the check's last run (`health.CheckResult.Latency`), which the heartbeat of
the replica registry stores as `durationMs` ([coordination.md](coordination.md#replica-registry), Q-OPS-175); for `valkey`, which reads the client's state, it is the round trip of the client's last probe. `database` and `schema` carry `health.WithGrace(health.database_outage_grace)` and wrap their error with
`markOutage` ([wire_postgres.go](../../internal/app/wire_postgres.go)): once the replica has been ready, a failure
that is `health.Transient` (a connectivity failure, `postgres.IsOutage`; a check that timed out counts) shows as
`degraded` and does not gate until it has lasted the grace (Q-OPS-31); a schema that is behind gates after the debounce.
The run of failures starts at its first failing answer and ends only when the check passes again; one answer that is
not transient ends the grace for the rest of the run, and the first readiness never gets a grace. `invalidation`
carries the same grace: `Changes.Check` reports a stale poll whose last error is an outage as transient, so it cannot gate
before `database` does (Q-OPS-34).
`Health.Serving()` is what `GET /api/v1/system/ping` answers from: no gating check other than `draining` fails, and a
draining replica had been ready (Q-OPS-30), so the drain delay answers every request; `Ready()` stays the readiness. A loop registers with the watchdog through `health.Loop(name, bound)`, calls `Beat()` per iteration and
`Stop()` when it ends on purpose.

Metrics beyond the observability package: [wire_gauges.go](../../internal/app/wire_gauges.go) exports
`quader_db_pool_connections`, `quader_db_pool_max_connections`, `quader_db_pool_empty_acquires_total`,
`quader_db_pool_canceled_acquires_total` and `quader_db_pool_connections_opened_total` (read from the pools at scrape time) and the
background gauges `quader_jobs_queued{kind}`, `quader_jobs_oldest_queued_age_seconds{kind}` (both from the `JobQueueGauges` query) and
`quader_valkey_primary_views` (the `ValkeyPrimaryViews` query over the replica registry). The database layer records what the pools'
counters cannot give in [metrics.go](../../internal/meta/postgres/metrics.go): `quader_db_retries_total{kind}`,
`quader_db_retries_exhausted_total`, `quader_db_commit_unknown_total` and the histogram `quader_db_pool_acquire_duration_seconds{db_pool}`, which the pool tracer
(`stmtTracer`, a `pgxpool.AcquireTracer`) fills for the pools `request`, `control` and `lease`; `postgres.WithMetrics` hands them to `Open`.
The same tracer, as a `pgx.QueryTracer`, times every statement: `quader_db_slow_queries_total{query}` counts those slower than
`metrics.slow_query_threshold` (0 counts none), and `quader_db_query_duration_seconds{query}` exists only with `metrics.db_query_histograms`.
`query` is the sqlc name of the `-- name:` header, `unnamed` for inline SQL, and a pipeline's batch is one `pipeline` sample (Q-OPS-188);
the text of a statement is never a label. A statement is timed from its start until its result is closed, so a streamed cursor counts for as
long as it is read (the backup's referenced-blob stream is named `BackupReferencedBlobs` for that reason); `CopyFrom` and the raw `COPY`
of the backup bypass the tracer and are not recorded. pgx's own `begin`, `commit` and `rollback` are labelled by their verb.
The blob store exports `quader_spool_used_bytes{kind}`, `quader_spool_free_bytes` and `quader_gc_last_success_timestamp_seconds`
([internal/blob/metrics.go](../../internal/blob/metrics.go)); the image scanner, which has no blob store, exports the two spool gauges of its
own spool through `blob.NewSpoolMetrics` and `blob.WithSpoolRoom` ([wire_scanner.go](../../internal/app/wire_scanner.go), Q-OPS-237). Not exported: `quader_db_pool_resets_total` (no mechanism resets a pool
yet), the inventory gauges and every `quader_backup_*` and `quader_revocation_journal_pending` (the backup and the revocation journal are
phase 7). The PrometheusRule of the chart reads these names ([helm-chart.md](helm-chart.md#the-prometheusrule), Q-HA-135).

## Shutdown

`App.Shutdown` (R-ARCH-024). `server.shutdown_timeout` is derived by the config loader when it is
unset (`0s`): `runtime.termination_grace_period - health.shutdown_drain_delay - 5 s` (R-HA-011), or
25 s when the grace period is unknown. The chart passes the grace period as
`QUADER_RUNTIME_TERMINATION_GRACE_PERIOD`, so a worker with 300 s and a 15 s drain gets 280 s. The source of the
value shows as `derived` in `quader admin config validate`. An explicit value that does not fit
(`drain + timeout + 5 s > grace`), or a grace period that leaves less than 1 s, is a start-up error
([finalize.go](../../internal/config/finalize.go)).

All phases work against one plan, computed once at the start of `Shutdown`
([shutdown.go](../../internal/app/shutdown.go), `planShutdown`). The times are absolute, so a phase that
runs long shortens the ones after it and never moves the end:

```text
start ──drain──▶ ReleaseAt ─▶ QuiesceAt ─▶ ServerBy ──commit grace──▶ CommitBy ──▶ CloseBy ──ops──▶ ExitBy < start + grace
        (web only)  CloseBy-15 s  ServerBy-5 s  start+drain+timeout    ≤ 3 s          flush+stop   0.5 s   ServerBy + 5 s - 0.5 s
```

1. `SetDraining`: `/readyz` turns 503 at once, `Drain` of every component (a worker stops claiming). The drainers run side by
   side against one context that ends at `shutdownPlan.DrainBy` (`start + max(drain delay, shutdownBudget.Drain)`, 2 s for a
   worker); one that has not returned by then is named in the log (`components were still draining ...`) and the shutdown goes on
   ([Q-ARCH-460](../spec/architecture.md#q-arch-460--the-drain-step-of-the-shutdown-is-bounded-by-the-plan)).
2. `web`/`all`: keep serving for `health.shutdown_drain_delay`, counted from the start of the shutdown, not from the end of step 1;
   responses carry `Connection: close`, which `net/http` sends on HTTP/2 as `GOAWAY` (the Bastion's and the worker's kept
   connections move with it). `worker`: no delay.
3. `Server.ShutdownBy` until `ServerBy`: the listener closes, in-flight requests finish; `Settle` of
   every component runs alongside.
4. `ReleaseAt` (`CloseBy - jobs.SettleDeadline`, 15 s, so `ServerBy - 11 s`; not before the drain ends, not after `QuiesceAt`): the components that
   quiesce first (the job worker) are cancelled, and their handlers' jobs get their release writes with the whole settle deadline
   ([Q-ARCH-329](../spec/architecture.md#q-arch-329--the-job-worker-is-cancelled-early-enough-that-the-release-writes-of-its-jobs-get-their-whole-settle-deadline)).
   `QuiesceAt` (`ServerBy - 5 s`, later when the worker is still returning): `Quiesce` of the others cancels what still runs. On a
   replica without client listeners (`worker`) the pause between the two ends as soon as step 3 is over, because nothing the engines
   serve is left running (`waitForTheRest`,
   [Q-ARCH-502](../spec/architecture.md#q-arch-502--a-worker-stops-when-its-jobs-are-released-and-says-what-it-waits-for)). In the dev
   profile (worker grace 60 s, drain delay 15 s, timeout 40 s) `ReleaseAt` is 29 s and `QuiesceAt` 35 s after the signal: the 35.0 s
   stops were a worker that waited for running jobs until the release and then for the engines' instant.
   When step 3 ends, `Shutdown` stops the timer of this step, or waits for a callback that has started, up to `CloseBy`
   ([Q-ARCH-331](../spec/architecture.md#q-arch-331--the-quiesce-of-the-shutdown-is-stopped-when-the-server-phase-ends-or-waited-for)).
5. At `ServerBy` the remaining requests are cut by closing their connections and counted in
   `quader_http_transfers_cut_total{direction}`, with one exception: a request that is **committing** runs
   on until `CommitBy`. A handler marks itself with `httpserver.BeginCommit(ctx)` right before the step
   that must not be interrupted; the arrival of the complete request body is the fallback signal. The cut waits for the answer, not only the handler: a committing request whose handler has returned keeps its connection in a flushing set until `net/http` has written the response (`ConnState` idle or closed), so a commit that went through is never reported to the client as a broken connection.
   Every other HTTP/1 request is in the set too: nothing waits for it, and one still there at the cut is counted
   ([Q-ARCH-150080](../spec/architecture.md#q-arch-150080--an-answer-cut-after-its-handler-returned-is-a-cut-request)). The
   grace is `min(4 s, margin - close reserve - ops reserve - slack)`, i.e. 3 s with the default 5 s margin
   (the spec text says 4 s: the margin cannot carry 4 s plus the close budget).
   A connection that closed in steps 3 to 5 with bytes its peer has not acknowledged is held until `CommitBy` at most
   (`flushLingering`); the log line `connections held open until the peer acknowledged their last bytes` counts how each hold ended:

   | Field | The hold ended because |
   |---|---|
   | `acknowledged` | the send queue is empty |
   | `closed_by_peer` | the socket is `TCP_CLOSE`: the peer reset it (an idle HTTP/2 connection after `GOAWAY`) |
   | `reset_stalled` | the queue did not shrink for `lingerStall` (5 s): a peer gone, unreachable or behind a zero window |
   | `reset_at_bound` | the queue still drained at `CommitBy` |
6. `Flush` (reverse start order), then `Stop`: **signals first** (pending signals are published before the
   leases go), then job worker and leases, replica row, change log, Valkey, pools; until `CloseBy`. A component
   that ignores its context is abandoned 250 ms after `CloseBy` and reported (`close phase overran`). The loops on the control
   connection (heartbeat, change-log poll, `FillCount`) stop between two statements and let the one in flight finish, so a healthy
   stop cuts no statement; with the integration setting the close phase begins 0.2 s after the stop, at the end of the drain delay
   (`loopLife`, [Q-ARCH-503](../spec/architecture.md#q-arch-503--a-control-loop-stops-between-two-statements-and-a-healthy-stop-cuts-none)).
   Then `shutdownTail` runs the ops listener, the wait for the background goroutines and the tracer, each for at most the ops
   reserve (`shutdownPlan.opsBy`) and never past `ExitBy`; a connection still open on the ops listener at its bound is reset and a
   goroutine that does not end is left to the exit, both logged with a dump of the goroutines (`health.GoroutineDump`: every
   goroutine with its state and stack, and above 256 KiB the stacks grouped with their counts so that none is missing,
   [Q-ARCH-461](../spec/architecture.md#q-arch-461--the-goroutine-dump-of-an-overrun-names-every-stack-and-the-log-carries-the-pool-counts)).
   The log of an overrun also carries `pools`, the counts of the three database pools (`App.poolCounts`)
   ([Q-ARCH-456](../spec/architecture.md#q-arch-456--the-steps-after-the-close-phase-each-wait-at-most-the-ops-reserve-and-log-what-they-abandon-with-the-goroutines)).
   `Registry.Drain` marks the row `draining` in step 1, on the request pool like the deletion in step 6
   ([Q-HA-283](../spec/ha-and-helm.md#q-ha-283--the-registry-row-is-marked-draining-on-the-request-pool)); both retry within their
   step ([Q-HA-307](../spec/ha-and-helm.md#q-ha-307--the-registry-rows-shutdown-writes-are-retried-within-their-step)).

The budget constants (`defaultBudget`: margin 5 s from `config.ShutdownMargin`, slack 0.5 s, close reserve
1 s, ops reserve 0.5 s) are a struct on the `App` so tests scale them down
(`R-HA-011 a worker with the derived timeout quiesces its jobs ...`).

## Wiring steps

The wiring of steps 3 to 8 is a list of typed steps (`wiringSteps` in [steps.go](../../internal/app/steps.go)). A step
is a method of `App` with the shape `func (a *App) wireX(ctx context.Context, in1 T1, in2 T2) (XArea, error)`: its
inputs are the typed results of earlier steps, its result is the typed result of its area. `newStep(area, roles, method)`
reads the types off the method, so the list needs no repeated signature, and panics on any other shape; `roles` says which
roles run the step (`everyRole`, `withListener`, `onShell`). The list is the only place that says which role has which
area: `SubsystemsFor` asks it (`areasFor`).

- **Checked in `New`.** `planSteps` takes the list and the role's `Areas` and refuses the role, with an error that
  names the step, the missing type, the area that builds it and the role, when a step the role runs needs a type that no
  enabled step builds, that is built later in the list, or that two steps build. A web replica without the authz area is
  refused because the files area needs a decision point (`area files needs authzArea from area authz, which role web does
  not enable`). The shell profile runs `keys` and `shell` only.
- **Checked when it runs.** `requireInputs(area, given("database", db), ...)` returns `area: no database, no blob store`
  for every nil member, so a step that was handed an incomplete bundle stops the start-up by name instead of building a
  part that answers `503` later (`files: no authorizer`).
- **Checked before the listener opens.** `requireServing` names the areas a client listener serves (the authentication
  stage, the decision point, the repository reader, the files service, the login handler, the exposure rule service, the
  API stage, the audit store, the invalidation set, the proxy and virtual engines, the package services). A role that plans without one of them, because no other step needs
  its result, stops here with `client listener: no files service`.
- **Job handlers.** The job registry is built, and frozen, before the areas are wired. A handler therefore reads its service
  through a `late[T]` that the step sets once (`a.gc`, `a.auditStore`, `a.repoSvc`, `a.itemStore`, `a.tokenSvc`, `a.folder`,
  `a.reseal`): a job claimed before the step ran fails with a retryable error that names what is missing; one claimed
  after finds the value. A step that needs a result of another reads it as a typed input, never from a `late` (the virtual engine
  takes the item store from `filesArea`). The one request-time reader of a `late` is the Host that the files seam asks (`a.host`),
  because the Host is built from the item store, which is built with the seam (Q-ARCH-231).
- **Reading a result.** Everything that serves a request reads the results through `part[T](a.parts)`; the zero value of
  an area has nil members, which is how code reads an area the role does not build. A nil pointer must not become a
  non-nil interface: `decider()`, `Repositories()` and `Authorizer()` answer an untyped nil.
- **No other goroutine reads `a.parts` during the wiring.** `a.parts` is a plain map the bootstrap goroutine writes until
  `runSteps` returns. A request reads it after (the listeners open later), and so does a job handler (the worker claims only once the
  `startup` check passes). A component a step starts runs before that: its goroutines, timers, cache `OnChange` callbacks and signal
  subscriptions work with what the step was handed as typed inputs or resolved before `Start`, never with `part[T](a.parts)` or an
  `App` method that reads it, because a read beside a `put` ends the process (`fatal error: concurrent map read and map write`).
  The trigger of the public catalogue takes the registrations over its `infra` and `identityArea` inputs for that reason
  (`catalogueRegistrations`, [wire_bastion_catalogue.go](../../internal/app/wire_bastion_catalogue.go)); its test puts parts while the
  trigger's first comparison runs and fails under `-race` if it reads one.

### Wiring order

The order is that of `wiringSteps()`. After the infrastructure the exposure ceiling comes first, because a deleted repository takes its rules with it; then the
repository snapshot and service, the identity stores and the grant index, which needs both; the item store and the files service, which
need the decision point; and on a replica with a client listener the limiters, the sessions, the login, the authentication stage and last
the API stage.

### How to add a wiring step

One new file and one line in the list.

1. Write `wire_foo.go`. In it: the area's name (`const AreaFoo Area = "foo"`), its result type (`type fooArea struct{ ... }`,
   by value), and the step `func (a *App) wireFoo(ctx context.Context, in infra, ...) (fooArea, error)`. Take `infra` and
   the areas you build on as inputs, start `Component`s with `a.startComponent`, register readiness checks, and call
   `requireInputs(AreaFoo, given("...", x), ...)` first so a nil part fails the start-up by name. A part that is
   only unreachable is retried, as steps 3 to 7 are; a part the wiring does not provide is an error. A binding the
   area owes another one (the data port of a format, the remote settings of the repository service) is made in the
   step and fails the step when it cannot be made; a missing or wrong binding is a start-up error, never a nil that a
   request finds.
2. Add `newStep(AreaFoo, everyRole, (*App).wireFoo),` to `wiringSteps` after the steps it needs. The role set says where
   it runs: `everyRole` (`api`, `packages`, `worker`, `web`, `all`), `withListener` (all but `worker`), `onFilling` (`packages`,
   `web`, `all`: the remote engine and the format host), `onManagement` (`api`, `web`, `all`: sessions, login and
   the services of the management API). A part of another area that a role may leave out is an optional input:
   `newStep(..., withOptional(otherArea{}))` (Q-ARCH-300), and the step requires it with `a.sub.Has(AreaOther)`. Add the area to the
   column of the right roles in `roleTable()` of [roles_table_test.go](../../internal/app/roles_table_test.go) and to the table of
   R-ARCH-001. That is the only edit outside the new file.
3. A job kind of the area registers in the job registry before the step runs: keep the service in a `late[*foo.Service]`
   field of `App`, `set` it in the step, and build the handler with `handler(what, fn)`. Registering the kind is a line
   in `jobRegistry` ([wire_jobs.go](../../internal/app/wire_jobs.go)).
4. What the client listener needs of the area (a route, a `v1.Options` member) is read with `part[fooArea](a.parts)` in
   `startClient`; add the area to `requireServing` when a listener cannot serve without it.
5. Test it in the style of `TestR_ARCH_024_AMissingPrerequisiteIsAStartupError`: a role without the area it needs is
   refused by name, and the step refuses its nil inputs.

## Extending

- A new infrastructure client: a wiring step, see "How to add a wiring step"; register its checks with `AddReadiness` /
  `AddReported`.
- A background loop: `health.Loop`, `Beat` per iteration, a deadline on every call shorter than
  `health.watchdog_timeout`.
- Work that must finish or be released at shutdown: implement `Drainer`/`Settler`/`Quiescer`/`Flusher`.
- The context `Component.Start` gets ends with the first act of a shutdown, before the drain. A loop the replica needs while it still
  serves runs without that cancellation (`context.WithoutCancel`) and ends in `Stop`
  ([Q-LIM-24840](../spec/usage-and-limits.md#q-lim-24840--the-loops-of-the-download-limits-run-until-they-are-stopped)).
- A buffer requests write and a loop flushes: a `flushslot.Slot`, taken before the batch.

## Integration test

[test/integration/server](../../test/integration/server) builds the binary and runs `migrate up`, `serve --role all`, `web` and
`worker` side by side against the integration stack, then SIGTERM under load. Its `worker` names a scanner at `http://127.0.0.1:1`,
which a worker needs while the image scanning is on (R-VULN-041): nothing answers there and the area runs no image scan, so the worker
starts and is ready. Run it with
`set -a; . .dev/integration/env; set +a; go test -tags integration -race ./test/integration/server/...`.
[test/integration/tls](../../test/integration/tls) builds the binary as well and runs `serve --role all` with TLS on both
listeners and the listener's CA as `server.internal_tls.ca_file`, which a TLS start needs for its links, rotating the certificate under load (E0.15 at process level, [tls.md](tls.md#how-to-test)).
[test/integration/overload](../../test/integration/overload) seeds an installation through `testenv.NewStack` and runs the binary
(`Stack.Environ`) with `QUADER_RUNTIME_MEMORY_LIMIT_BYTES` of 256 MiB: 1,000 downloads whose clients read nothing, the memory
guard's slots and `503`s, and the memory the runtime holds, sampled from `/metrics` ([Stage 4 and the memory guard](#stage-4-and-the-memory-guard)).
`TestBurstBesideEmptyCaches` offers 300 held downloads to a 1 GiB replica with the default caches (none is shed, where the
budgets would have left one slot; the replica runs with the product's `database.retry.max_elapsed` of 30 s, since the 300 queue for
the harness's five connections, which a loaded host can make longer than its 3 s), and `TestHeldDownloadCost` measures what a held download of 5 and 8 MiB costs (live heap,
stacks, resident set per download, logged with `-v`): the basis of the request bytes in Q-ARCH-328. It reads the live heap as the
lowest of five GC cycles on each side, since a single reading of the heap in use carries megabytes of garbage and background
buffers ([Q-ARCH-1072](../spec/architecture.md#q-arch-1072--the-charge-of-a-held-download-stays-640-kib-its-live-cost-is-within-it-and-the-garbage-is-the-go-limits)).
A memory limit is per process, which is why this suite cannot use the in-process harness.

## Test builds

`go build -tags drainfixture` starts the HTTP shell without PostgreSQL and Valkey and adds
`/test-fixture/hold` and `/test-fixture/stream`. [serve_process_test.go](../../cmd/quader/serve_process_test.go)
compiles it and sends a real `SIGTERM` while a request is in flight. No release build contains it. The test compiles it with
the race detector, coverage mode and cgo setting of its own test binary, so in the unit job only `internal/app` and the main
package are compiled again and every other package comes from the job's own build.

## Known gaps

- The registration of each cache on `App.Caches()` is not checked at step 8. The trash purge and the upload-session expiry that
  R-STOR-025 puts at the start of a collection run are not part of the `gc` handler yet.
- A shell started without infrastructure (`SkipInfrastructure`, the drain fixture) lists only itself as replica.
- The UI locales are constants in [misc.go](../../internal/app/misc.go) until a `ui` configuration section exists.
