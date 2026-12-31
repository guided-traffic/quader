# Roles and trust boundaries

Status: built. The roles `api` and `packages` are built in the binary (Q-ARCH-294, Q-ARCH-300 to Q-ARCH-303) and tested on the integration stack
(`test/integration/roles`); the chart renders neither `web` nor `all`. The listeners,
the client-address rule, the trace trust rule and the Valkey data path date from M0; how a principal is authenticated is on
[login-and-sessions.md](login-and-sessions.md) and [tokens-and-credentials.md](tokens-and-credentials.md), what it may do on
[permissions.md](permissions.md).

This page says which process plays which role, which party each boundary trusts and for what, and where a request or a
value crosses a boundary. The code that implements each rule is linked. Open gaps are at the end of the page.

## Roles

| Role | Process | Serves | Background work and leases | Chart |
|---|---|---|---|---|
| `api` | `quader serve --role api` | the route families `ui`, `api`, `ci_exchange`, `scim` on the endpoints whose surface holds them; the ops listener | none: no job loop, no lease pool; holds the session store, the OIDC client secrets and the local administrator's password ([roles.go](../../internal/app/roles.go), `SubsystemsFor`) | Deployment `<fullname>-api`, its path pools and endpoint pools |
| `packages` | `quader serve --role packages` | the route families `packages`, `files`, and of `ci_exchange` npm's exchange below a registry URL ([Q-HA-72](../spec/ha-and-helm.md)); tokens only, a session cookie counts as absent; the ops listener | none; builds no session store or login and reads no login secret | Deployment `<fullname>-packages`, its path pools and endpoint pools |
| `web` | `quader serve --role web` | every family: `api` and `packages` in one process | none; holds what `api` and `packages` hold ([H-518](#h-518--the-development-roles-web-and-all-hold-both-halves-of-the-cut)) | not rendered by the chart; the replica of the integration tests ([Q-HA-315](../spec/ha-and-helm.md#q-ha-315--the-charts-upgrade-bridge-across-the-cut-is-removed-the-binary-keeps-the-role-web-for-development-and-tests)) |
| `worker` | `quader serve --role worker` | the ops listener only | the job claim loop, scheduler and reaper; the lease pool. A large copy, move or restore runs here on the standing its subject has at that moment, decided by the checks and gates of the client path, and asks a remote's upstream where the request would ([Q-ARCH-26810](../spec/architecture.md#q-arch-26810--a-workers-jobs-ask-the-one-format-host-the-worker-has)); so does one of any size that `api` would have to ask an upstream for ([Q-ARCH-33160](../spec/architecture.md#q-arch-33160--what-api-would-have-to-ask-an-upstream-for-becomes-its-job)) | Deployment `<fullname>-worker` |
| `scanner` of the kind `grype` (the default) or `trivy` | `quader serve --role scanner` | `POST /scan/v1/analyses` and `POST /scan/v1/detections` to the worker on `:8080`, mutual TLS; the ops listener ([R-VULN-048](../spec/vulnerability-scanning.md#r-vuln-048--the-detection-in-the-scanner-a-call-that-carries-the-stored-analysis)) | none: no job loop, no lease, no database, Valkey or object-store connection, no key ring; holds the TLS pair, the internal CA and, for one call, a scan token and an image ([R-ARCH-036](../spec/architecture.md#r-arch-036--the-role-scanner-what-it-serves-builds-reads-and-holds)); also, read-only, the analyser's database and binary, and it is not dumpable | Deployment `<fullname>-vuln-scanner-grype` or `<fullname>-vuln-scanner-trivy`, the tool's, while the image scanning is on ([R-HA-065](../spec/ha-and-helm.md#r-ha-065--the-scanner-deployment)); Grype's program is in the release image, Trivy's comes through the init container `trivy` of its own image; and the container `database` ([R-HA-070](../spec/ha-and-helm.md#r-ha-070--the-analyser-from-its-own-image-and-the-database-in-the-scanner-pod)) |
| `scanner` of the kind `grype-db` or `trivy-db` | `quader serve --role scanner`, `process.scanner_kind: grype-db` or `trivy-db`, the container `database` of the scanner pod | no listener but the ops listener on `:8083` | the loader of the analyser's database: reads the scan listener's database routes with the scanner's pair and writes the database into the pod's volume `grype-db` or `trivy-db` (Grype's imported by `quader-grype import`), which the scanner's container mounts read-only; no database, Valkey or object-store connection, no key ring ([R-VULN-049](../spec/vulnerability-scanning.md#r-vuln-049--the-database-in-the-scanner-pod)) | a container of `<fullname>-vuln-scanner-grype` or `<fullname>-vuln-scanner-trivy` |
| `scanner` of the kind `clamav` | `quader serve --role scanner`, `process.scanner_kind: clamav`, with a container `clamd` beside it | `POST /scan/v1/malware` to the worker on `:8080`, mutual TLS; the ops listener | none: as the image scanner; holds the TLS pair, the internal CA, the loaded signature database and, for one call, a blob token and the blob's bytes ([malware-scanning.md](../spec/malware-scanning.md) R-MAL-007) | Deployment `<fullname>-malware-scanner-clamav`, while the malware scanning is on ([R-HA-068](../spec/ha-and-helm.md#r-ha-068--the-malware-scanner-deployment)) |
| `all` | `quader serve --role all` | both listeners | both sets | not rendered by the chart; for a local run outside the chart ([spec INV-2](../spec/README.md#design-invariants)) |
| migration | `quader migrate up` | nothing: no listener | none; after the schema steps it applies the role bindings of `authz.role_bindings` under the migration lock ([permissions](permissions.md#role-bindings-from-the-configuration)) | Job `<fullname>-migrate` ([migrate.yaml](../../deploy/helm/quader/templates/migrate.yaml)) |
| backup | `quader backup create --trigger schedule` | nothing: no listener (Q-BAK-85) | one run at a time, decided by the `backup_run` row (R-BAK-010) | CronJob `<fullname>-backup` ([backup.yaml](../../deploy/helm/quader/templates/backup.yaml)), with `backup.enabled` |
| backup verify | `quader backup verify --latest --trigger schedule` | nothing: no listener | reads the target, writes one `backup_verification` row with the replicas' database login, which the backup's own login cannot write (Q-BAK-85, H-555) | CronJob `<fullname>-backup-verify` ([backup.yaml](../../deploy/helm/quader/templates/backup.yaml)), with `backup.enabled` |
| restore | `quader backup restore <id>` | nothing | the restore of one backup into an empty installation; no replica runs meanwhile | Job `<fullname>-restore` ([restore.yaml](../../deploy/helm/quader/templates/restore.yaml)), with `restore.enabled` |
| post-restore | `quader admin post-restore --restored-to <time>` | nothing | the clean-up after a restore and the replay of the revocation journal | Job `<fullname>-post-restore-<hash>` ([post-restore.yaml](../../deploy/helm/quader/templates/post-restore.yaml)), with `postRestore.enabled` |

What the backup, restore and post-restore Jobs hold, and what each of them never holds, is on
[backup-and-restore.md](backup-and-restore.md#who-holds-what).

## Trust boundaries

```text
            clients, package managers, browsers
                          |
             +------------v-------------+
             | edge (ingress controller)|  trusted to set ONE forwarding header
             | TLS, backend verification|  family (server.forwarded_header) and
             +------------+-------------+  only from its own addresses
                          | HTTPS (tls.enabled), verified by the edge
   +----------------------v-----------------------+
   | api or packages pod                           |
   |  client listener :8080 (default endpoint)     |   host outside the endpoint: 421
   |  further endpoint listeners (own port each)   |
   |  ops listener :8081  (probes, metrics)  <-----+---- kubelet, monitoring
   +---+-----------+-----------+-------------------+      unauthenticated; the
       |           |           |                          NetworkPolicy is the fence
       v           v           v
   PostgreSQL   Valkey      object store    trace collector (OTLP)
   verify-full  TLS, data   https, no       SDK transport, not the
   + file creds nodes and   egress policy   outbound factory (H-53)
                Sentinels
```

| Boundary | Trusted party and for what | What it cannot do | Configured by | Code |
|---|---|---|---|---|
| Edge to client listener | the edge reports the client address and the forwarded host and scheme, in one header family | make a client's own entries count as the edge's | `server.trusted_proxies`, `server.forwarded_header`, per endpoint `trusted_proxies` | [clientaddr.go](../../internal/httpserver/clientaddr.go) |
| Client to an endpoint | the listener picks the endpoint; `Host` picks a host of that endpoint | reach another endpoint's content by a header | the listener of the endpoint, `endpoints.<name>.hosts` | [endpoint.go](../../internal/httpserver/endpoint.go) |
| Kubelet and monitoring to the ops listener | nothing: no authentication on `:8081` | (not enforced by Quader) | `server.ops_tls`, `metrics.auth`, the chart's NetworkPolicy | [ops.go](../../internal/httpserver/ops.go) |
| Client to trace context | a peer named in `tracing.trusted_peers` may continue its trace | a client choose the trace ID | `tracing.incoming_context`, `tracing.trusted_peers` | [tracing.go](../../internal/observability/tracing.go) |
| Replicas to PostgreSQL, Valkey, object store | the server's certificate, checked by the client | a plaintext connection unless named with `allow_insecure` | `database.ssl_mode`, `valkey.tls`, `storage.connections` | [transport-encryption.md](transport-encryption.md) |
| Replicas to Valkey data | the value a Valkey read returns | grant access or supply served content (INV-3) | the key families of [valkey.go](../../internal/cluster/kv/valkey_keys.go) | this page, below |
| Replicas to the identity provider | the IdP's signed ID token and its claims, after the checks of a login | sign in a user whose token fails a check or a claim gate | `auth.oidc.providers` | [login-and-sessions.md](login-and-sessions.md#parties-and-what-each-is-trusted-with) |
| Replicas to upstream registries | the bytes and documents an upstream answers, after the checks of the fill path | reach an address the egress policy refuses; grant access | the remote repository's settings, `proxy.outbound` | [remote-repositories.md](remote-repositories.md#who-is-trusted-with-what), [egress.md](egress.md) |
| Worker to scanner | the scanner answers the package list of the manifest the call names; the worker trusts it as untrusted input: decodes it under limits and writes it anew. With the detection in the scanner, it answers the report of a detection too, which the worker reads in Go under limits, and the worker keeps the analysis as answered after a bounded check | read anything but the image the call's token names; reach the worker, the database, Valkey or the object store; make an image read as clean; change the database or the analyser its pod detects with ([H-1181](image-scanning.md#h-1181--a-scanner-pod-whose-own-process-is-taken-over-answers-every-detection-it-serves) for a taken-over scanner process) | `vulnerabilities.images.scanner`, the internal CA, the ingress rule of the scanner | [image-scanning.md](image-scanning.md), [R-VULN-041](../spec/vulnerability-scanning.md#r-vuln-041--the-call-from-the-worker-to-the-scanner), [R-VULN-043](../spec/vulnerability-scanning.md#r-vuln-043--what-the-worker-keeps-of-an-analysis), [R-VULN-048](../spec/vulnerability-scanning.md#r-vuln-048--the-detection-in-the-scanner-a-call-that-carries-the-stored-analysis) |
| Scanner to the scan listener of `packages` | a scan token signed by a worker, for one manifest by its digest and the blobs of its name | read another manifest, a tag, the catalog or another repository; write; fill a remote; be counted as a download | `vulnerabilities.images.registry`, the internal CA, the ingress rule of `:8082` | [oci-registry.md](oci-registry.md#scan-tokens), [R-ARCH-037](../spec/architecture.md#r-arch-037--the-scan-listener-of-packages) |
| Worker to malware scanner | the scanner answers a verdict for the blob the call names; the worker writes it as it is | read anything but the blob the call's token names; reach the worker, the database, Valkey or the object store; release a blob | `malware.scanner`, the internal CA, the ingress rule of the malware scanner | [malware-scanning.md](malware-scanning.md), [R-MAL-005](../spec/malware-scanning.md#r-mal-005--the-call-from-the-worker-to-the-malware-scanner) |
| Malware scanner to the scan listener of `packages` | a blob token signed by a worker, for one digest through one repository that holds it; the malware scanner's certificate name for the database routes | read another blob; write; fill a remote; be counted as a download | `malware.scan_listener`, the internal CA, the ingress rule of `:8082` | [R-MAL-006](../spec/malware-scanning.md#r-mal-006--the-scanners-read-of-a-blob-the-route-on-the-scan-listener-and-its-token) |
| `freshclam` to ClamAV's network | signed signature files, in the updater `malware-updater-freshclam` since 2026-11-21 | decide the signatures without the publisher's key; reach a credential of Quader | the chart's `freshclam.conf` | [clamav-definitions.md](clamav-definitions.md), [R-HA-069](../spec/ha-and-helm.md#r-ha-069--the-updater-deployment-malware-updater-freshclam) |
| Worker to the updater | the files the updater lists; the worker stores a container only when ClamAV's signature verifies | make the worker store a container ClamAV did not sign, or one lower than the set in use; write to Quader | `malware.updater`, the internal CA, the ingress rule of the updater | [clamav-definitions.md](clamav-definitions.md#what-the-worker-trusts-of-the-updater), [R-MAL-033](../spec/malware-scanning.md#r-mal-033--verifying-a-container-before-it-is-stored) |

## The product, the administrators and the teams around the well-known repositories

Built ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-066 to R-REPO-073). The built-in project
`upstream` puts three parties around one set of repositories, each trusted with one decision:

```text
   release (catalog in the binary)        administrator (repositories:write-config)        team (Owner of project web)
            |                                       |                                            |
            | quader migrate: create, follow,       | switch on/off, level, address override,     | list upstream/<key> in its
            | retire (actor system:catalog)         | account, narrowing settings                 | virtual repositories; grant
            v                                       v                                            v  readers of those
   +------------------------------- project upstream (no members, no Owner) -------------------------------+
   |  upstream/docker-hub  upstream/npmjs  …  upstream/scanner-grype, -trivy (system: image scanning)      |
   +-------------------------------------------------------------------------------------------------------+
                         ^ read by its own level, directly or through web/npm-all (R-AUTHZ-009, R-AUTHZ-041)
```

| Boundary | Trusted party and for what | What it cannot do | Configured by |
|---|---|---|---|
| Release to installation | the catalog of the running binary decides which well-known repositories exist and their default address and keys, applied once per upgrade by `quader migrate` with the schema owner's login | switch one on, change a level, keep an account across a host change ([H-1024](egress.md#h-1024--a-release-moves-the-well-known-repositories-traffic-without-an-administrators-act)) | the release |
| Administrator to every project | decides what the installation reaches out to and who may read it | create, delete or rename one; give a team a role in `upstream` | the admin page, R-API-083 |
| Team to its virtual repositories | decides whether its builds resolve through a central repository, and whom it lets read them | keep a central repository on; change it; reach into another team's project | its virtual repositories' members and grants |

The reconcile is the declared-state step that already writes the role bindings and CI issuers of the configuration; it runs in the
migration Job, opens no connection to an upstream and is the only writer of the product's values.

## The cut into `api` and `packages`

A role is a unit of trust as well as of load ([architecture.md](../spec/architecture.md) R-ARCH-001, ADR-155). `api` serves humans and holds
their secrets; `packages` serves machine traffic with tokens. What the binary guarantees, and the test that holds it:

| Property | How | Test |
|---|---|---|
| `packages` builds no session store or login, and reads no OIDC or local administrator file | the areas `sessions`, `login` are not in its role set; the chart does not mount the files | `TestR_ARCH_001_RoleTableIsData`, `TestR_ARCH_001_ReplicasBuildTheAreasOfTheirRole` |
| of the CI exchange `packages` answers only npm's exchange below a registry URL, never `POST /api/v1/auth/oidc/token` | its router keeps that one pattern of `ci_exchange` (`servesExchangeBelowRegistry`) | `TestR_NPM_022_TheRolePackagesRegistersTheExchangeBelowARegistryURL`, `TestR_NPM_022_TrustedPublishingThroughBothExchangeRoutes` |
| a session cookie is ignored on `packages` | the authentication stage is built without a session validator (Q-ARCH-300) and the endpoint's surface lacks `ui` | `TestR_EP_010_PackagesIgnoresASessionCookie` |
| `api` serves no client's fetch and asks no upstream about a name a client chose | the areas `proxy-engine`, `formathost` are not built; the explanation reads the remote members through `proxy.View`, which has no method that fetches (Q-ARCH-301); a copy, a move or a restore that needs an upstream becomes its job ([Q-ARCH-33160](../spec/architecture.md#q-arch-33160--what-api-would-have-to-ask-an-upstream-for-becomes-its-job)) | `TestR_STOR_019_ACopyThatHasToAskAnUpstreamIsHandedOverByTheRoleAPI`, `TestR_REPO_048_TheRoleAPIHandsTheQuestionForANameToTheWorker`, `TestR_ARCH_001_ApiExplainsAVirtualRepositoryWithoutContactingTheUpstream`, `TestViewReadsWhatTheEngineStored` |
| a route of the other role's family answers like an unknown path, with or without a credential | the effective surface of the endpoint, and the stage's `Served` rule (Q-ARCH-302) | `TestR_ARCH_001_AFamilyOfTheOtherRoleIsAnUnknownPath` |

The cut does not narrow the data credentials: [H-517](../spec/architecture.md#h-517--the-cut-into-roles-separates-the-login-secrets-not-the-data-credentials).

## The scanner: the one role without data credentials

Built (owner, 2026-11-20, [ADR-212](../decisions.md#adr-212--the-image-analysis-runs-in-a-role-scanner-that-holds-no-secret);
[wire_scanner.go](../../internal/app/wire_scanner.go), [internal/vuln/scanner](../../internal/vuln/scanner/scanner.go)).
The analysis of container images moves out of the worker into a role that holds nothing of the database, the object store, Valkey or the
key ring, because the analyser is the largest parser of hostile input in the installation. It is the first network seam between Quader's
roles:

```text
   worker (job, database, detection)                      holds every data credential, the key ring and the worker's pair
      | HTTPS :8080, mutual TLS: the scanner admits         signs one scan token per call
      | the worker's name only, the worker the scanner's
      v
   scanner (analysis)                                     holds the scanner's pair, the internal CA, one call's token and image
      | HTTPS :8082, mutual TLS: the scan listener admits   no connection to PostgreSQL, Valkey, the object store
      | the scanner's name only; scan token
      v
   packages: scan listener (endpoint "scan")              accepts scan tokens only; reads, never fills
```

| Property | How | Test |
|---|---|---|
| the scanner builds no area that reaches a data store | its role enables the area `scanner` alone; its configuration load resolves no secret file | `TestR_ARCH_036_AScannerStartsWithoutTheInfrastructureAndServesItsOneRoute` (`internal/app`), `TestR_ARCH_036_TheScannerReadsOnlyTheKeysItUsesAndResolvesNoSecretFile` (`internal/config`) |
| the scanner's pod mounts no secret but its own TLS pair and the internal CA | the chart's volume list for the role; the shared extras do not reach it | `TestR_HA_065_*` (`test/chart`) |
| each link admits one kind: a certificate of the CA with another kind's name or a wildcard is refused on both ends | the exact name checks of the links | `TestR_ARCH_038_EachEndOfALinkRefusesACertificateOfTheCAWithAnotherKindsName` (`internal/httpserver`), `TestR_VULN_041_TheLinksRefuseAClientWithoutTheCertificateOfTheirKind` (`test/integration/vulnimage`) |
| a scan token reads one image and works only on the scan listener | the claims' rule, the endpoint `scan`, the digest pin of the enforcement point, the fixed rule of the decision point | `TestR_OCI_037_*` (`internal/auth/registrytoken`, `internal/api/registry`, `internal/authz`), `TestR_EP_010_TheScanListenerAcceptsAScanTokenAndNothingElse` (`internal/auth`) |
| what the scanner answers cannot steer the worker's analyser | the worker decodes it under limits and writes it anew | `TestR_VULN_043_*` (`internal/vuln/imagescan`) |

## Client address

The client address is the TCP peer, unless the peer is one of `server.trusted_proxies`. Then it is the right-most entry of
the one header family that `server.forwarded_header` selects (`x-forwarded-for`, the default, or `forwarded`, RFC 7239)
and that is not itself a trusted proxy. The other family is never read, not even as a fallback, because a client can
send both and only the edge's own family is the edge's ([clientaddr.go](../../internal/httpserver/clientaddr.go), `Resolve`
and `forwardedFor`).

- An entry that is not an address (`unknown`, an obfuscated identifier) stops the walk; the peer stays the client, so a
  client cannot make the log show an address of its choosing through a value the edge did not write.
- A prefix of length 0 (`0.0.0.0/0`, `::/0`) is refused at load and at start: it would trust every peer
  ([config/server.go](../../internal/config/server.go), `Validate`; [clientaddr.go](../../internal/httpserver/clientaddr.go),
  `NewResolver`).
- The forwarded scheme and host count only when the peer is trusted, and then only for an origin listed in
  `server.additional_base_urls` or equal to `server.base_url`. Every other case generates URLs from `server.base_url`.
- On an endpoint that checks hosts, a forwarded host counts only when it lies in the endpoint's host set. Otherwise it is
  ignored and counted in `quader_endpoint_forwarded_host_ignored_total`
  ([clientaddr.go](../../internal/httpserver/clientaddr.go), `resolveHost`).

The rule gives the right answer only when the edge appends the address it sees to the selected family. See
[H-62](#h-62--client-address-follows-the-header-the-edge-sends).

## Endpoint identification

The endpoint of a request is the one whose listener accepted the connection. Only the middleware chain of that listener
places it into the request context ([endpoint.go](../../internal/httpserver/endpoint.go), `EndpointFrom`). `Host` and the
forwarded host choose among that endpoint's own hosts. A host outside the set answers `421 Misdirected Request` with the
problem code `misdirected_request` and is counted in `quader_endpoint_misdirected_total`
([errs/codes.go](../../internal/errs/codes.go), [errs.go](../../internal/errs/errs.go)). The decision is
[ADR-128](../decisions.md#adr-128--endpoints-one-listener-each-identified-by-the-listener-with-exposure-rules-as-a-ceiling)
and [spec/endpoints.md](../spec/endpoints.md) Q-EP-1.

## Trace trust

`tracing.incoming_context` takes `trusted_peers` (the default), `all` or `none`
([config/trace.go](../../internal/config/trace.go)). With `trusted_peers`, an incoming `traceparent` is continued only when
the TCP peer lies in `tracing.trusted_peers`, which is empty by default; then no incoming context is continued
([tracing.go](../../internal/observability/tracing.go), `peerTrusted` and `continues`). A context that is not continued
becomes a span link, so the trace ID the client receives in `X-Request-Id` and the request log carry the Quader-generated ID.

- `tracing.trusted_peers` refuses a catch-all prefix (`0.0.0.0/0`, `::/0`) at load
  ([config/trace.go](../../internal/config/trace.go), `Validate`).
- `server.trusted_proxies` grants no trace trust. The edge forwards the client's own `traceparent` unchanged, so trusting
  the edge for trace context would let every client choose the ID that `X-Request-Id` and the logs carry (the
  rationale in the comment of [config/trace.go](../../internal/config/trace.go)). The decision is
  [spec/operations-and-observability.md](../spec/operations-and-observability.md) Q-OPS-32.
- A Bastion is no exception: its trace is continued only when its TCP address is listed. The networks of a Bastion's registration
  (`egress`) are not used for it, since they are compared with the resolved client address and not with the peer
  ([Q-BAS-126250](../spec/bastion.md#q-bas-126250--the-chart-names-the-trace-trust-of-a-bastion-and-never-fills-it)).

## Operations listener

The ops listener serves `/healthz`, `/readyz` and `/metrics` without authentication. `metrics.auth: static` protects
`/metrics` alone, and it reads its bearer token from a file on each check
([metrics.go](../../internal/observability/metrics.go), `authorized`). The readiness answer names checks and fixed reason
codes (`no_sentinel`, `circuit_open`, `probe_failed` and the others of [valkey_reason.go](../../internal/cluster/kv/valkey_reason.go)),
never an address or a raw error text. Reachability of the listener is the one fence, and it is described under
[H-41](../spec/operations-and-observability.md#h-41--ingress-enforcement-is-verified-on-one-cni-only).

## Installation facts need `settings:read`

The system information and the replica list (`GET /api/v1/system/info`, `GET /api/v1/system/replicas`) name the bucket, the
object-store endpoint, the Valkey mode and the replicas' topology. They need `settings:read` on every endpoint, also one that
admits anonymous requests; no switch opens them to an anonymous caller
([Q-AUTHZ-16](../spec/authorization.md#q-authz-16--the-dev-profile-bridge-systembootstrap_anonymous_read-in-the-new-engine),
`TestR_API_038_AnAnonymousCallerReadsNoSystemFacts`). The dev profile and its load test read them with the administrator's token.

## Valkey is a boundary of its own

Valkey holds shared ephemeral state: the coordination keys, the negative cache of remote repositories and the counters of the
rate limits ([api-edge.md](api-edge.md); [spec INV-3](../spec/README.md#design-invariants), [architecture.md](../spec/architecture.md) Q-ARCH-16). Nothing
Quader serves is read from it, and no positive authentication or authorization result is. A value read from Valkey can make
Quader refuse a request or fetch from an upstream again; it cannot grant access or supply content. Change messages on the
Valkey channel only evict caches early and never advance the applied epoch ([changelog.go](../../internal/cluster/changelog.go),
`handleMessage`), so a forged or lost message cannot suppress a change, because the poll applies every change again.

The write path of Valkey is therefore a denial-of-service boundary. Its exposure is recorded as
[H-49](../spec/architecture.md#h-49--write-access-to-valkey-denies-service). The credential side of the boundary is on
[privilege-footprint.md](privilege-footprint.md).

## The paths answered without a credential

A format route may carry a constant answer ([Q-ARCH-1500](../spec/architecture.md#q-arch-1500--a-format-declares-a-constant-answer-on-its-route),
[ADR-907](../decisions.md#adr-907--a-format-route-may-declare-a-constant-answer-given-before-the-repository-is-looked-up)). Three routes
declare one:

| Route | Answer | Why the client needs it |
|---|---|---|
| `GET`, `HEAD` `/api/hex/<repository>/installs/hex-1.x.csv` | an empty `text/csv` ([Q-REPO-725](../spec/repositories-and-proxy.md#q-repo-725--hex-alone-declares-a-constant-answer)) | Mix's daily check fails without it |
| `GET`, `HEAD` `/api/vsx/<repository>/api/version` | `{"version":"1.5.0"}` ([Q-VSX-110](../spec/formats/vsx.md#q-vsx-110--apiversion-is-one-constant-answer-for-every-repository-and-every-caller)) | ovsx reads it without a credential and, unless it names 1.3.0 or later, puts its token into the URL |
| `GET`, `HEAD` `/api/cargo/<repository>/me` | `303` to the token page of the endpoint's web interface, `404` on an endpoint that names no page ([Q-ARCH-1602](../spec/architecture.md#q-arch-1602--a-route-without-an-allowing-decision-answers-every-repository-name-alike-a-login-aside)) | `cargo login` prints the address, and a person opens it in a browser |

```mermaid
flowchart LR
  C[client] --> E[endpoint: limits, access log]
  E --> A{auth stage}
  A -- constant route: no credential read --> D[dispatcher: match]
  D --> K[constant answer: same bytes for every name]
  A -- any other route --> R[decision, repository lookup, format]
```

| Property | Why it reveals nothing |
|---|---|
| The answer is fixed in the binary | `Register` refuses a parameter, a pattern, a class, a handler or a credential on the route, and a page that is no address of a screen; archtest `CheckConstantAnswers` refuses a field that is no constant expression |
| Every repository name gets the same bytes | the dispatcher answers after the match, before the decision and the repository lookup: an existing private, an internal, a public, a hidden and a missing name are alike, and so is the time |
| No credential is read | the authentication stage skips the route (`Dispatcher.ConstantRoute`, [Q-REPO-723](../spec/repositories-and-proxy.md#q-repo-723--a-constant-answer-reads-no-credential)): a wrong or revoked token gets the same answer, no token lookup and no failed-login count |
| The fences stay | the endpoint's rate limit applies as to every anonymous caller, keyed by the client address prefix; the access log records the request; an endpoint with `auth.anonymous: false` answers `401` ([Q-REPO-724](../spec/repositories-and-proxy.md#q-repo-724--an-endpoint-that-admits-no-anonymous-request-refuses-the-constant-answer-too)) |

Two other kinds of route run without a decision that allowed the caller. One that answers an anonymous caller (`AnswersAnonymous`,
Terraform's discovery) does so on a bound host alone, where the caller names no repository ([terraform.md](terraform.md#discovery-on-a-bound-host)).
A client's login (`Identity`, npm and Conan) answers a caller without a credential the same for every name, before any lookup, and decides
the repository for a caller with one ([command-line-login.md](command-line-login.md#what-a-login-says-of-the-repository-in-its-address)).

Tests: `TestR_ARCH_008_AConstantAnswerIsTheSameForEveryRepositoryName`, `TestR_ARCH_008_AConstantPageIsTheSameForEveryRepositoryName`,
`TestR_ARCH_008_AnAnonymousAnswerIsGivenOnABoundHostOnly` and `TestR_ARCH_008_RegisterRefusesAConstantAnswerThatCouldVary`
(`internal/api/dispatch`), `TestR_ARCH_008_AConstantAnswerIsMadeOfConstantExpressions` (`internal/archtest`).

## What this does not cover

The gaps of these boundaries that the spec pages record:

- [H-1](../spec/architecture.md#h-1--format-code-runs-in-process-without-isolation): format code runs in the replica's process, with every credential the replica holds.
- [H-517](../spec/architecture.md#h-517--the-cut-into-roles-separates-the-login-secrets-not-the-data-credentials): the cut into roles separates the login secrets, not the data credentials.
- [H-41](../spec/operations-and-observability.md#h-41--ingress-enforcement-is-verified-on-one-cni-only): the ops listener is fenced by the ingress NetworkPolicy alone, and its enforcement is verified on one CNI.
- [H-49](../spec/architecture.md#h-49--write-access-to-valkey-denies-service): write access to Valkey denies service.
- [H-4673](#h-4673--behind-a-bastion-the-constant-answer-is-the-repositorys-read): behind a Bastion the constant answer is decided as a read of the repository.
- [H-4685](../spec/formats/vsx.md#h-4685--behind-a-bastion-and-on-a-closed-endpoint-ovsx-still-puts-its-token-into-the-url): behind a Bastion and on an endpoint without anonymous requests ovsx still puts its token into the URL.

The gaps of the scanner's boundary are on [image-scanning.md](image-scanning.md#what-this-does-not-cover): its egress
([H-1036](image-scanning.md#h-1036--the-chart-restricts-no-egress-of-the-scanner)), the scanner's own pair in its pod
([H-1035](image-scanning.md#h-1035--a-taken-over-analyser-holds-the-scanners-pair)) and its links without TLS
([H-1043](image-scanning.md#h-1043--with-tlsenabled-false-the-scanners-links-are-not-authenticated)).

### H-62 · Client address follows the header the edge sends

Stage: the client address of every request, which the request log records
([clientaddr.go](../../internal/httpserver/clientaddr.go), `Resolve`).

Live when an entry of `server.trusted_proxies` (or of an endpoint's `trusted_proxies`) is a proxy that does not append the
peer's address to the selected header family. The walk then takes the client's own entry, so the client chooses its logged
address. The chart default `trusted_proxies: []` keeps the rule at the TCP peer, which makes the gap dormant until an
operator names an edge. Subject: the client address in the request log, the per-address buckets of the rate limits
([api-edge.md](api-edge.md)) and the source address of every audit event ([audit/row.go](../../internal/audit/row.go)).

What makes it real: an edge that forwards a client's header unchanged, or sets none, listed as a trusted proxy. The edge's
configuration is outside Quader, and Quader cannot check it.

### H-518 · The development roles `web` and `all` hold both halves of the cut

Stage: the role table of R-ARCH-001, the roles `web` and `all` ([roles.go](../../internal/app/roles.go)).

Live wherever a process runs with `--role web` or `--role all`: on a developer's machine, in the local UI stack (`all`) and in the
integration tests (`web`). Dormant on every installation of the chart, which renders neither role
([Q-HA-315](../spec/ha-and-helm.md#q-ha-315--the-charts-upgrade-bridge-across-the-cut-is-removed-the-binary-keeps-the-role-web-for-development-and-tests));
the binary still accepts both, so an operator who starts it by hand outside the chart with one of them makes it live. Subject: the
session store, the OIDC client secrets and the local administrator's password, together with the package protocols and the fill path.

A `web` or `all` process builds every area of both roles, so the property of the cut does not hold in it: a flaw reachable through a package
protocol sits in the process that holds the session store and the login secrets, and a session cookie is evaluated on the same replica that
fills caches.

What makes it real: an exploitable flaw in a code path of the `packages` or `files` family in a `web` or `all` process that clients
reach. The binary logs a warning at start for either role, and the status screen lists such a replica under its role; nothing
refuses it.

### H-4673 · Behind a Bastion the constant answer is the repository's read

Stage: a Bastion in front of the main installation ([bastion.md](../spec/bastion.md)); subject: Mix's daily `installs/hex-1.x.csv` check
of a private or internal Hex repository read through it, ovsx's `api/version` of a VS Code extension repository published to through
it, and the page `cargo login` prints for a Cargo repository read through it.

Live wherever a Bastion serves Hex, VS Code extensions or Cargo. The Bastion's interface carries no constant routes, so the Bastion decides the
path as a read:
it answers an anonymous caller `401` itself while the main installation has no public repository (`anonymousReads`,
[R-BAS-019](../spec/bastion.md#r-bas-019--credentials-at-the-bastion)) and, once it has learned that the anonymous caller is refused,
answers the challenge of that client address for the answers' period ([Q-BAS-560](../spec/bastion.md#q-bas-560--the-anonymous-callers-401-is-learned-by-one-check-and-the-bastion-answers-the-challenge-from-then-on)).
Mix then prints its warning as before; a browser that opens Cargo's page shows the refusal; ovsx puts its token into the URL of its publish
([H-4685](../spec/formats/vsx.md#h-4685--behind-a-bastion-and-on-a-closed-endpoint-ovsx-still-puts-its-token-into-the-url)). No name
leaks: an existing private and a missing repository get the same `401`.

What ends it: the constant routes in the format facts of the Bastion's interface, so the Bastion answers them as the main installation
does.
