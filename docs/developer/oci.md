# OCI and Docker registry

The OCI format serves container images and every other kind of OCI content through the OCI distribution API below `/v2/`, for the
Docker CLI with Buildx, Podman, containerd and Kubernetes (R-OCI-001 to R-OCI-035). This page is the contributor's map of it, in the
order a request meets the code: the registry root that mounts `/v2/` and matches every path once, the token service and the registry
tokens, manifests and the push path, the upload sessions and the blob uploads over them, removal with the sweep and the replay, the
remote class, the mirror and the virtual class, then the configuration, the tests, the conformance suite and the counting stub
registry. The specification is [formats/oci.md](../spec/formats/oci.md); the decision for the contract is
[ADR-161](../decisions.md#adr-161--the-format-contract-gains-the-registry-root-the-upstream-handshake-head-revalidation-and-upload-sessions).
The user's and the administrator's view is the manual page [Container images (OCI)](../manual/formats/container-images.md); the security views are the `oci-*.md` pages of
[docs/security](../security/README.md). Everything below is built; [What is built and what is not](#what-is-built-and-what-is-not)
names what is missing.

## What has to be in your head first

- **One format, `oci`, for Docker and OCI content** (Q-OCI-1). The address is the root of a host: `/v2/<projectKey>/<repoKey>/<name>/…`.
  The format declares `catalog.Facts.RegistryRoot`, so its `ProtocolBasePath` is `catalog.RegistryRootBasePath`
  (`/v2/{project}/{key}/`), and at most one format may declare it. The three repository-less routes below `/v2/` (the version check, the
  catalog, the token endpoint) belong to the core, not to the format (Q-OCI-4).
- **The dispatcher serves a registry-root format at `/v2/`, not at `/api/oci/`.** `dispatch.New` skips it for the `/api/<format>/`
  prefixes, so `/api/oci/…` answers nothing; `Dispatcher.RegistryHandler` serves it below the one pattern `/v2/{rest...}` that
  `registry.Register` mounts through the enforcement point (Q-OCI-100). Every read of a `/v2/` path goes through the dispatcher's
  `registryMatch`.
- **Keys are OCI name components.** Every repository key and project key, for every format, follows the component grammar of the
  distribution specification (Q-OCI-3): [qname.go](../../internal/qname/qname.go) `ValidKey` and `ValidProjectKey`, the database
  checks of migration 00056, the OpenAPI patterns and the UI patterns. `TestR_REPO_002_TheKeyGrammarsEqualTheirRegularExpressions` compares the
  hand-written functions with the expressions over every string of a small alphabet.
- **Nothing is stored twice.** A manifest and a blob are items, a tag is an item whose bytes are the manifest's (R-OCI-007); the two tables
  hold the graph and carry no blob column.

## Files

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/oci/format.go) | `Format`, `Descriptor` (the facts: registry root, upstream, extra and credential hosts, periods, limits, data port), `New`, `Match` |
| [names.go](../../internal/formats/oci/names.go) | The grammars of image names, tags and digests (`ValidName`, `ValidFullName`, `ValidTag`, `ValidDigest`) and the package-name rule `names` (a name is never folded; a pattern is left alone) |
| [paths.go](../../internal/formats/oci/paths.go) | The storage layout (`ManifestPath`, `TagPath`, `TaglistPath`, `BlobPath`), `Classify`, `PackageDocumentPath` (a tag is a version, decided as its image on the tags list's path, Q-AUTHZ-255), `StoredPath` (a client's path to the layout's, Q-REPO-689) |
| [routes.go](../../internal/formats/oci/routes.go) | The route table of R-OCI-009 to R-OCI-018 with its matchers (the image name has slashes, so the operation is read from the end of the path); every operation has a handler |
| [errors.go](../../internal/formats/oci/errors.go) | `WriteError`: the distribution specification's error list `{"errors":[{"code":…}]}` for every row of R-OCI-008; a conflict is `409 DENIED` |
| [handlers_manifest.go](../../internal/formats/oci/handlers_manifest.go) | The pull of a manifest and the push by tag or by digest: the order of the checks, the tag decision (`commitTag`), the reference check (`checkReferences`), the validator translation |
| [handlers_blob.go](../../internal/formats/oci/handlers_blob.go) | The pull of a blob of a name (local class) |
| [embedded.go](../../internal/formats/oci/embedded.go) | Content a document embeds (`data`): the decision at the `GET` of a tag, and a remote's referrers without it (Q-OCI-47190) |
| [remote.go](../../internal/formats/oci/remote.go) | The remote adapter: `UpstreamRequest` (namespace prefix, `Accept`), `UpstreamQuery`, `AcceptResponse`, `PrepareFill`, `OnFill`, `InspectFill`, `BeforeArtifact`, `SharedSource`, `Rewrite`; see [the remote class](#the-remote-class-r-oci-021-to-r-oci-025) |
| [remote_auth.go](../../internal/formats/oci/remote_auth.go), [remote_revalidate.go](../../internal/formats/oci/remote_revalidate.go) | The `Authenticator` (challenge parser, scope from the request, token document) and the `Revalidator` (the `HEAD` and its digest) |
| [remote_handlers.go](../../internal/formats/oci/remote_handlers.go) | What a client sees of a remote repository: manifests, blobs, the tags list window, referrers; the `library/` mapping |
| [probe.go](../../internal/formats/oci/probe.go) | The probes and the content of a probed image (Q-OCI-224); `bringHeldTag` and `bringHeldDigest` hand the host the image of a read the missing-data rule refused until it is scanned, from the three places that call `refuseBlockedImage` for a remote (Q-REPO-8570); `heldDigest` first fetches a digest the cache does not hold with `FetchOwn` and asks the gate again (Q-OCI-70660) |
| [mirror.go](../../internal/formats/oci/mirror.go), [mirror_listing.go](../../internal/formats/oci/mirror_listing.go), [mirror_tags.go](../../internal/formats/oci/mirror_tags.go), [mirror_plan.go](../../internal/formats/oci/mirror_plan.go) | The mirror lister (`discover.Lister`) on the remote adapter: the methods and the exact names, the catalog, the tags list and the tag selection, the plan of an image; see [the mirror](#the-mirror-r-oci-026) |
| [hooks.go](../../internal/formats/oci/hooks.go) | `OnCommit`: the package row, the claim, the version of a tag and the manifest rows, in the commit transaction |
| [copy.go](../../internal/formats/oci/copy.go) | The copy of a tag (R-OCI-059, Q-OCI-323): `VersionClosure` walks the manifest graph through the data port (children, config and layers, referrers, attachment tags; a remote's tag is its cached document, an item it lacks a `Refusal` with `oci_not_cached`, Q-OCI-336) and leaves out a referrer or an attachment tag's manifest that is marked as Quader's receipt (Q-OCI-57110); `OnItemsCopied` refuses a digest the target withholds, copies the rows (`Store.CopyManifests`, Q-OCI-337), gives the target tag its version as `commitTagItem` does and records `package.published` with `copiedFrom` |
| [view.go](../../internal/formats/oci/view.go) | The package view adapter: the tag order for versions and `NotVersion` for every other tag (Q-OCI-269), the exposure's tags newest push first, the platform table of an index |
| [file_names.go](../../internal/formats/oci/file_names.go) | The words for a manifest's file, its tags or a tag of its index and the platform (`formats.FileNamer`, Q-UI-158560): one statement (`OCIManifestTags`) for a page of manifests, 20 tags of each, and further rounds for a manifest with more tags and fewer than three names; at most 1,000 tags of a manifest and 4,000 in all; of them only those the caller is listed name it |
| [view_facts.go](../../internal/formats/oci/view_facts.go) | An image's facts on the screens (R-OCI-039 to R-OCI-041): the keys `org.opencontainers.image.*` of the annotations, then of the first platform, then of its labels (`annotationFacts`, `labelFacts`); the word for the kind (`artifactKind`: an image to scan first, `build-cache` by the cache config of either form, `wasm` by either WebAssembly config); `describeFacts`, which names the configurations and the labels' facts as content of the config blobs |
| [view_latest.go](../../internal/formats/oci/view_latest.go) | The format's `ViewLatestNamer` (R-OCI-053, Q-OCI-357): for a build cache's tag or a commit tag the image's other tags, so that neither is the latest while another tag is (`NamedLatest` of the data port, one statement) |
| [manifest/wasm.go](../../internal/formats/oci/manifest/wasm.go), [wasm-facts.ts](../../web/src/app/views/packages/wasm-facts.ts) | WebAssembly (R-OCI-054): the media types of both layouts, `IsWasm`, the bounded reader of the CNCF config (target world, exports, imports, `os`, author, created); the page's block of those facts and the word "component" or "module" |
| [image-facts.ts](../../web/src/app/views/packages/image-facts.ts), [image-details.ts](../../web/src/app/views/packages/image-details.ts) | The web application's reading of an image's and a chart's metadata (the parts, the configuration, the history matched to its layers, the chart's facts and values) and the details of one image opened from its platform's row; `clientsOfKind` of [clients.ts](../../web/src/app/features/setup/clients.ts) offers Helm for a chart only (Q-UI-1250) |
| [manifest/chart.go](../../internal/formats/oci/manifest/chart.go), [chartarchive](../../internal/formats/chartarchive/chartarchive.go) | A Helm chart (R-OCI-042): its Chart.yaml read from the config blob, its README and values read once from its package by the reader of chart archives the format `helm` shares and kept in `oci_manifests.chart_files` (`readStoredChart` at the push, the job `oci-describe` for a layer stored later; `chartDocs` in `view_facts.go` reads the row, Q-OCI-348), and the client `helm` of `setup.go` |
| [chart_provenance.go](../../internal/formats/oci/chart_provenance.go) | A chart's provenance layer as a publisher's OpenPGP signature of its manifest, held to its chart layer (R-OCI-060) |
| [image_facts.go](../../internal/formats/oci/image_facts.go), [manifest/config.go](../../internal/formats/oci/manifest/config.go) | Reading an image's configuration, and a build cache's config (`readStoredCacheConfig`, [manifest/cacheconfig.go](../../internal/formats/oci/manifest/cacheconfig.go), Q-OCI-5740): before a push commits (`readStoredConfig`); every other stored config is read by the data port's job `oci-describe` that the blob's commit queues (Q-OCI-271); the bounded strict reader (`ReadConfig`, Q-OCI-272) and its stored forms (`ReadStoredConfig`, `ImageBlobs` of [manifest/stored.go](../../internal/formats/oci/manifest/stored.go)), a leaf the data port shares |
| [layer_files_api.go](../../internal/api/v1/layer_files_api.go), [layer-files.ts](../../web/src/app/views/packages/layer-files.ts) | The files in an uncompressed tar layer (R-OCI-041, Q-OCI-21020): the operation decides as a download of the layer and reads a page with `modelcheck.ListTar`; the component stands below the table of the tab Files |
| [handlers_upload.go](../../internal/formats/oci/handlers_upload.go) | The blob upload protocol over the host's session port: start, monolithic `POST`, `PATCH`, `PUT`, status, abort; `chunkStart` (the strict `Content-Range`), `outOfOrder` (the headers of a 416) |
| [virtual.go](../../internal/formats/oci/virtual.go) | The virtual adapter: `Strategy` (the tags list is the one merged document), `Merge` (the union of the members' tags lists, each tag attributed to the member the tier resolution picks; a `Restricted` member gives only its stored tags, Q-EP-97) |
| [virtual_read.go](../../internal/formats/oci/virtual_read.go) | What a client reads through a virtual repository: the plan (`members`), the `walk` over the members, a manifest by tag, a manifest and a blob by digest in three tiers, the tags list and the referrers as unions |
| [virtual_write.go](../../internal/formats/oci/virtual_write.go) | `writeRequest` (the request a write is decided and committed on), the link step of a manifest push (`linkFromMembers`), the refusal of a delete |
| [handlers_mount.go](../../internal/formats/oci/handlers_mount.go) | The cross-repository mount (`handleMount`) and `MountSource`, the one parser of `from` |
| [manifest/](../../internal/formats/oci/manifest/manifest.go) | The manifest parser: the four media types, the strict JSON reader (`tree.go`), descriptors, references, the row annotations |
| [tagorder/](../../internal/formats/oci/tagorder/tagorder.go) | The order of tags (Q-OCI-17, Q-OCI-64) |
| [inspect.go](../../internal/formats/oci/inspect.go) | `Inspect`: a manifest at the path of a manifest or a tag item is read by the manifest parser within the limits (4 MiB, 32 levels, 100,000 values, 10,000 descriptors) |
| [settings.go](../../internal/formats/oci/settings.go), [settings.schema.json](../../internal/formats/oci/settings.schema.json) | The `oci` member of the repository document: `oci.mirror.tags`, `excludeTags`, `platforms` (remote repositories only) |
| [store.go](../../internal/formats/oci/store.go) | `Store`, the data port: manifest rows, references, referrers, tags, catalog and sweep candidates, the earlier images of a tag |
| [rows](../../internal/formats/oci/rows/rows.go) | The values that cross the port; a leaf (`internal/formats/<id>/rows` imports only `errs` and the standard library) |
| [../formatdata/oci](../../internal/formatdata/oci/store.go) | The implementation of `Store` and the registration of the tables (`tables.go`); linked by the composition root ([wire_formats.go](../../internal/app/wire_formats.go)) and by `cmd/quader/registry.go` |
| [oci.sql](../../internal/meta/postgres/queries/oci.sql), [oci_manifests.sql](../../internal/meta/postgres/queries/oci_manifests.sql) | The statements of the port as sqlc; `oci_manifests.sql` is the push path and the view reads ([store_manifests.go](../../internal/formatdata/oci/store_manifests.go)) |
| [handlers_tags.go](../../internal/formats/oci/handlers_tags.go), [handlers_referrers.go](../../internal/formats/oci/handlers_referrers.go) | The tags list (`n`, `last`, the `Link`, 404 for a name that holds nothing) and the referrers API (the index answer, the `artifactType` filter, paging by the last digest, 4 MiB per page). The tags list is decided on `<name>/_taglist`, referrers on the subject's manifest path, each tag and referrer on its own (Q-OCI-140); it is in byte order (R-OCI-015) and does not use `tagorder`, whose rank order is the package view's and the mirror's (Q-OCI-64) |
| [handlers_delete.go](../../internal/formats/oci/handlers_delete.go), [hooks_remove.go](../../internal/formats/oci/hooks_remove.go) | `DELETE` of a tag, a manifest and a blob (authorization, existence, ownership, then the item store), and `OnItemsRemoved`: the refusals, the cascade and the deletion event of every road of removal |
| [servecheck.go](../../internal/formats/oci/servecheck.go) | The serve-facts kind `oci_local` (the manifest row), read by the item lookup in one statement; `ServeCheck` refuses a manifest or a tag without its row |
| [linker.go](../../internal/formats/oci/linker.go) | `ItemLinker`: which files of a push the journal names, what a tag points at, and every file an image names (Q-OCI-358) |
| [setup.go](../../internal/formats/oci/setup.go), [guide.go](../../internal/formats/oci/guide.go), [guide/](../../internal/formats/oci/guide) | The clients `docker` and `podman`, their setup snippets (login, the Kubernetes image pull secret, pull, push, Buildx) and the guide (R-OCI-030); the client `helm`, its snippets and its sections of the guide (`helm-install.md`, `helm-publish.md`, its branch of `configure.md`, R-OCI-042); the four model clients `docker-model`, `modctl`, `kit` and `oras` (`modelTemplates`, the guide's part "Models", R-OCI-050); Buildx's two forms of a build cache's install (`cacheTemplates`, the part "Build caches", R-OCI-053); the client `wkg` (`wkgTemplates`, the part "WebAssembly", R-OCI-054); the part "Promote an image" (the copy of a tag and the client-side copies, R-OCI-059) |
| [../formatdata/oci](../../internal/formatdata/oci/store.go), further files | `store_lists.go`: tags, referrers, holds, catalog names, the reads of the removal hook and the deletion event; `store_removal.go`: `RemoveManifest` (with the manifest's row of `signature_fetches`, Q-SIG-106), `ReferencedBy` and `SharedBlob`; `store_signatures.go`: `TagTargets` and `EnqueueSignatureFetch`; `store_sweep.go`: the sweep's statements; `sweep.go`: the job `oci-sweep`; `untagged.go`, `sweep_untagged.go`: its manifest phase; `store_settings.go`: the installation's retention of untagged manifests; `store_leftovers.go`: what an examination alone fetched; `store_tag_history.go`: the earlier images of a tag (R-OCI-058) |
| [oci_lists.sql](../../internal/meta/postgres/queries/oci_lists.sql) | The statements of the lists, the cascade and the sweep (sqlc) |
| [exposure.go](../../internal/formats/oci/exposure.go), [../formatdata/oci/exposed.go](../../internal/formatdata/oci/exposed.go), [oci_exposure.sql](../../internal/meta/postgres/queries/oci_exposure.sql) | The exposure adapter and what an endpoint with rules exposes of a name; see [exposure rules](#exposure-rules-r-oci-057) |

## The contract additions

[ADR-161](../decisions.md#adr-161--the-format-contract-gains-the-registry-root-the-upstream-handshake-head-revalidation-and-upload-sessions)
lists them; the blocks of R-ARCH-008 and R-ARCH-009 in [architecture.md](../spec/architecture.md) and
[testdata/contract.txt](../../internal/formats/testdata/contract.txt) hold them. Where they live in code:

| Addition | Code | Production host |
|---|---|---|
| `Facts.RegistryRoot`, `Facts.DefaultCredentialHosts` (since contract version 4 the hosts of each `Facts.UpstreamPresets` entry, ADR-198) | [catalog.go](../../internal/formats/catalog/catalog.go) (checked at `Register`) | — |
| `Refusal.Registry()` reads the base path from the catalog by `Format` (no field) | [route.go](../../internal/formats/route.go) | — |
| `LinkBuilder` renders the base path of the format; `ClientName`; `EndpointFacts.Bound` | [links.go](../../internal/formathost/links.go); the dispatcher sets `Bound` with the mount of bound hosts | yes |
| `Route.PackageParam` | [route.go](../../internal/formats/route.go); set to `name` by every OCI route | — |
| `ItemsEvent.Cascade` | [hooks.go](../../internal/formathost/hooks.go) (`Hooks.cascade`), wired through `Deps.Remover`; the system actor `removal` when the removal had no request | yes |
| `SetupData.ImagePrefix` | [setup.go](../../internal/formats/setup.go); filled by `imagePrefix` in [packages_api.go](../../internal/api/v1/packages_api.go) | yes |
| `Authenticator` (`TokenRequest` gets the answered request), `Revalidator`, `RemoteCaps.Auth`, `RemoteCaps.Revalidate` | [remote.go](../../internal/formats/remote.go), found by `CapabilitiesOf` | yes: [formathost/remote.go](../../internal/formathost/remote.go) adapts them to `proxy.Authenticator` and `proxy.Revalidator`, the engine runs them ([proxy.md](proxy.md) "The token handshake and the revalidation request", ADR-165); the OCI adapter implements them in [remote_auth.go](../../internal/formats/oci/remote_auth.go) and [remote_revalidate.go](../../internal/formats/oci/remote_revalidate.go) |
| `RemoteDocument.MediaType`, `Prepared.Aliases` | `remote_cache_entries.media_type` (migration 00055); [metadata.go](../../internal/proxy/metadata.go) (`enterAliases`, in the fill transaction, through `items.Store.LinkIn`, which hands the storage hook the fill's spooled document: the blob it links may be written in that same transaction, which a read of the object store on another connection cannot see, and the signatures' detector then lost an image index's attestation entries and a referrer's subject on the digest path, signatures.md R-SIG-004; `TestR_SIG_004_TheHookOfAnAliasReadsTheDocumentItsFillStored`, area `proxy`) | yes |
| `Host.Uploads()`, `UploadSessions`, `UploadSession`, `SessionRef` | [host.go](../../internal/formats/host.go) | [uploads.go](../../internal/formathost/uploads.go) over [internal/uploads](../../internal/uploads/): decides principal, binding and `deploy` on the target on every call ([Upload sessions](#upload-sessions-r-stor-011)); a host built without the service answers `not_implemented` |
| `Ingestor.Link(from SourceRef)` | [host.go](../../internal/formats/host.go) | [ingest.go](../../internal/formathost/ingest.go) (`linkSource`: resolves the repository by name, a virtual one through its members; live, served, not blocked, readable), `items.Store.CommitLinked` and `blob.Store.LinkExisting`; the in-memory host implements it |
| `discover.Upstream.Artifact`, the optional `discover.Bounded` and `discover.Delivering` | [discover.go](../../internal/mirror/discover/discover.go) | [mirror_host.go](../../internal/formathost/mirror_host.go): `Artifact` on the same `fillPath` as `Fill`, `passUpstream.VersionBounds`, `passUpstream.Delivers` ([the mirror](#the-mirror-r-oci-026)) |

A push by tag commits the tag item as the lead and the manifest item as its companion (a companion goes with a lead that changed), or links the
tag with `Ingestor.Link` when the manifest is stored; a push by digest has the manifest as the lead (R-OCI-013).

## The registry root and the mount of `/v2/`

R-OCI-001 (the mount), R-OCI-003, R-OCI-017 and R-OCI-029; decisions Q-OCI-100 to Q-OCI-102 and ADR-173. The files are in the table of
[Registry tokens and the token service](#registry-tokens-and-the-token-service) (`internal/api/registry`, `internal/api/dispatch/registry*.go`,
`internal/httpserver/routetable.go`, `internal/app/wire_registry.go`).

[wire_registry.go](../../internal/app/wire_registry.go) does, per endpoint whose surface holds `packages` and on a replica with a
format host:

1. **One enforcer** (`registry.NewEnforcer` with the dispatcher as the `Matcher` and the format's `WriteError`), set as `rt.registry`; the
   start-up check `httpserver.CheckRouter` admits exactly `rt.registry.Patterns()` and `UncleanedPrefixes()` below `/v2/` and none
   while it is nil (an endpoint without `packages` has none).
2. **Two patterns, one handler** (`registry.Register`): `/v2` and `/v2/{rest...}`, every method, mounted with `enforcer.Mount(router, patterns, h, routes...)` together with every route of the
   format (`RepositoryRoutes(format.Routes(), "/v2/web/docker-local/")`: its name, action and first example) and the three core routes
   (`route.NameVersion` as `GET /v2/`, `NameCatalog`, `NameToken`). The handler is `Dispatcher.RegistryHandler`: it calls `registryMatch`
   once and serves what that names. Do not add a further pattern below `/v2/` (the route table refuses it) and do not parse a
   `/v2/` path anywhere else: a new reader of the path calls `registryMatch` (or `RegistryTarget`), never `Format.Match` on its own.
3. **The token service** (`registry.NewToken`): `Signer` from the auth area, the decision point, the repository reader, `Format: "oci"`,
   `ValidName`, the shared metrics (`registryTokenMetrics`), the audit recorder, the format's `WriteError`, `Bound` (`disp.BoundRepository` for the registry root's format)
   and `Authenticate: registryTokenAuth` (`AuthenticateTokenRequest` with `credentialRules(rt)` inside `withMinEpoch`, then
   `recordPrincipal`, so the request log names the caller). `Bound` is mandatory: the token service has no default that reads the
   context.
4. **The stage's scope**: `auth.Options.RegistryScope = a.registryScope`, which asks the enforcer of the request's endpoint
   (`Enforcer.Scope`): `repository:<name>:<action>` for a repository route, `registry:catalog:*` for the catalog, none for the rest.
5. **The version check** is the handler's own 401 for an anonymous request without a registry token (the stage lets it through where
   anonymous access is on); **the catalog** takes the data port's page by a type assertion to `registry.CatalogStore` (`*ocidata.Store` satisfies it, checked at
   compile time in `wire_registry.go`; start-up fails if the port does not).
6. **The route table**: the check runs per endpoint in `startClient` after the registry is mounted.

The source of a cross-repository mount is checked by the enforcer, not by the handler: `EnforcerOptions.MountSources`, a parser of `from` per
route that takes a mount, make it drop `mount` and `from` from a registry token's request that lacks pull on the source, so the handler's
own fallback (202 and a session) answers (Q-OCI-102, Q-OCI-920); `wire_registry.go` passes `ociformat.MountSource` for `oci.upload.start`
and `ollamaformat.MountSource` for `ollama.upload.start`, the parsers the handlers use, and the challenge of a
mount names the source's pull as well (Q-OCI-212). [mount_test.go](../../test/integration/registry/mount_test.go) proves it with a positive control
(pull on the source: 201) and the bound-host case.

The catalog's page is `Store.CatalogNames` of the data port. A registry request on a bound host reaches the handler with `Endpoint.Bound` set from the match (`routed.bound`), never from the raw binding.

**The walk (the end-to-end proof).** `registrytest.Walk{Enforcer, Handler, Patterns, Format, Repo, Mint, Prepare, Served, Bound}.Run(t)`
with the endpoint's whole handler. The integration test ([registry_test.go](../../test/integration/registry/registry_test.go)) uses
`App.EndpointHandler`, `EndpointRouter` and `RegistryEnforcer`, mints tokens at the token service with a real Quader token, and reads
which route served a request from the `quader_http_requests_total{handler=…}` series the replica counts (the dispatcher's label).
`Bound` makes the walk one of a bound-host endpoint. It fails for a route of the format that is not mounted, a `/v2/` pattern around
the enforcer, an example whose route the format's `Match` names differently or another route serves, a route an empty grant passes, and
a route that a grant of every other action passes or a grant of exactly its action does not.

## Registry tokens and the token service

R-OCI-004 to R-OCI-006 and R-OCI-034; decisions Q-OCI-50 to Q-OCI-57 and
[ADR-163](../decisions.md#adr-163--registry-tokens-are-bound-to-their-quader-token-by-the-hash-of-its-secret-and-verified-through-the-token-cache);
the security view is [security/oci-registry.md](../security/oci-registry.md).

What has to be in your head:

- **A registry token is its Quader token narrowed.** The claims name the Quader token by its ID, its type and the SHA-256 of its
  secret; the stage verifies the MAC without a lookup and then asks the token cache with the hash
  (`token.Service.CheckSecretHash`), and both paths share `Stage.accept`, so revocation, the freshness gate, the throttle and the
  endpoint's rules are the Quader token's. Claims that span more than `oci.token_lifetime` or are issued more than a minute ahead are
  refused.
- **The chain does not authenticate `/v2/_token`.** The stage returns the anonymous result for that path whatever the request
  carries; the token service takes the one credential (`auth.PresentedFrom` for the header of a `GET`, `auth.PresentedForm` for the
  form of a `POST`) and hands it to `Stage.AuthenticateTokenRequest`. A registry token is no credential there.
- **The grant is a ceiling, enforced in one place.** The token service grants per scope entry by the coarse check, asked with
  `PathsAllowed` (no audit event) and the image name as the package. `registry.Enforcer` wraps the whole mount of `/v2/` and refuses a
  registry token on every route that is not registered with it or whose grant lacks the route's action (Q-OCI-56); then the decision
  point decides every request again.
- **`internal/auth` does not depend on the decision point.** `registrytoken` holds the form, the keys, the scope grammar, the grant and
  the challenge; the grant decision and the action mapping (`ActionOf`) are the registry root's (`internal/api/registry`).
  `go list -deps ./internal/auth | grep authz` prints nothing.

| File | Responsibility |
|---|---|
| [registrytoken/token.go](../../internal/auth/registrytoken/token.go) | `Signer` (`NewSigner(ring, incarnation, lifetime)` derives the MAC keys with info `quader registry token v3 <incarnation>`, the sealing keys with `quader registry token seal v3 <incarnation>`, and the opaque key IDs, Q-OCI-282; `Issue` writes payload version 3, `Verify` reads it alone, Q-OCI-283), `Claims`, `Binding`, the form `qdr_rgt_` + base64url(`3:<opaque key id>:<readable JSON>:<sealed>`) + `.` + MAC (R-BAS-115, Q-BAS-388), the limits (`MaxLength` 4 KiB, `MaxEntries` 16, `MaxLifetime` 1 h, `MaxClockSkew` 1 min) |
| [registrytoken/grant.go](../../internal/auth/registrytoken/grant.go) | `Actions` (`Pull`, `Push`, `Delete`), `Entry`, `Grant.Allows`, `Grant.Add`, `FullName` |
| [registrytoken/scope.go](../../internal/auth/registrytoken/scope.go) | `ParseScopes`: the scope grammar of the distribution token protocol, 16 entries at most, unknown entries skipped, the bound host's short names, a cache view under its base repository; `RepositoryScope` for a challenge |
| [registrytoken/challenge.go](../../internal/auth/registrytoken/challenge.go) | `TokenPath`, `Realm` (realm and service of a base URL; `("", "")` without one), `Challenge` (the `WWW-Authenticate` of R-OCI-004 step 1), `ErrorInvalidToken`, `ErrorInsufficientScope` |
| [registrytoken/metrics.go](../../internal/auth/registrytoken/metrics.go) | `quader_oci_registry_tokens_total{outcome}` |
| [stage.go](../../internal/auth/stage.go) | `byRegistryToken`, `anonymousRegistry`, `accept` (shared with `byToken`), `AuthenticateTokenRequest`, `Presented` (renders its kind only); the registry challenge below `/v2/` (`Options.RegistryRealm`, `Options.RegistryScope`); no session cookie below `/v2/` |
| [api/registry/token.go](../../internal/api/registry/token.go) | `Token` (`NewToken`, `TokenOptions`): reads the `GET` and the `POST` form, checks `service`, authenticates through the hook, grants, signs, answers; the 400 body of Q-OCI-52; `auth.registry_token.denied` and the metric |
| [api/registry/grantor.go](../../internal/api/registry/grantor.go) | `Grantor.Grant` over an `Asker` (`*edge.Access`) and a repository reader: the coarse check per entry and action, then only repositories of the format that are served; `ActionOf` |
| [api/registry/enforce.go](../../internal/api/registry/enforce.go) | `Enforcer` (`NewEnforcer`, `Mount`, `Routes`, `Patterns`, `UncleanedPrefixes`, `Scope`, `Check`, `Also`), `Route`, `RouteKind`, `RepositoryRoutes`: the enforcement point of Q-OCI-56; `Mount` also registers the uncleaned prefix of a subtree pattern; `Scope` is the stage's `RegistryScope` |
| [api/registry/route/route.go](../../internal/api/registry/route/route.go) | The leaf the dispatcher and the registry root share: `Target`, `Matcher`, the core route names `NameVersion`, `NameCatalog`, `NameToken`; standard library and `qname` only, so the dispatcher depends on neither the registry root nor the authentication stage (archtest `moduleBans`, transitive) |
| [api/registry/register.go](../../internal/api/registry/register.go) | `Register`, `RegisterOptions`, `Pattern` (`/v2/{rest...}`), `BarePattern` (`/v2`), `ExampleRepo`: mounts the dispatcher's handler for everything below `/v2/` through the enforcer with every route of the format and the three core routes, and the format's error shape for `/v2/` |
| [api/registry/ping.go](../../internal/api/registry/ping.go), [challenge.go](../../internal/api/registry/challenge.go) | `NewVersion`: `GET` and `HEAD` of `/v2/` (200 `{}`; 401 with its own challenge for an anonymous caller without a registry token, Q-OCI-20); `Challenge`: that refusal |
| [api/registry/catalog.go](../../internal/api/registry/catalog.go) | `Catalog` (`NewCatalog`, `CatalogOptions`, `CatalogStore`): the readable repositories in the order of their name prefix, names from the data port's `CatalogNames` in pages of 500, each decided with the listing form of the decision point, `n`/`last`/`Link` (Q-OCI-101) |
| [api/registry/registrytest/walk.go](../../internal/api/registry/registrytest/walk.go) | `Walk.Run`: the proof through the endpoint's whole handler, with minted registry tokens; its own expectation from the format's `Match`, the served route from the `Served` probe, `Bound` for a bound-host endpoint |
| [api/dispatch/registry_target.go](../../internal/api/dispatch/registry_target.go) | `registryMatch`: the dispatcher's one match below `/v2/` (core routes, the format's `Match`, the cache view, the bound host, the clean path) returning the target, the format, the route and its parameters; `RegistryTarget` is it reduced to the target; `RegistryFormat`. `BoundRepository(r, f)`, the binding of the host root for a repository of the format only (Q-EP-80), is in [bound.go](../../internal/api/dispatch/bound.go) |
| [api/dispatch/registry.go](../../internal/api/dispatch/registry.go) | `RegistryHandler(CoreRoutes)`: the one handler of everything below `/v2/`; matches with `registryMatch`, calls the core handler the match names or `serveRoute` (the tail of the `/api/<format>/` path: Bastion marking, coarse check, repository lifecycle and class, handler) |
| [httpserver/routetable.go](../../internal/httpserver/routetable.go), [router.go](../../internal/httpserver/router.go) | `CheckRouter` (patterns, probe of each pattern in a scratch mux, uncleaned prefixes, fallback), `HandleUncleaned` (panics at or below `/v2`), `HandleRegistryUncleaned`, `UncleanedPrefixes`, `HasFallback` |
| [app/wire_registry.go](../../internal/app/wire_registry.go) | `registerRegistry` (per endpoint: enforcer, token service, version check, catalog, `Register`; sets `rt.registry`), `registryTokenAuth` (the stage for the token service with `withMinEpoch` and `recordPrincipal`), `registryScope` (the stage's `RegistryScope`), `registryTokenMetrics` (once for all endpoints) |
| [app.go](../../internal/app/app.go), [wire_endpoints.go](../../internal/app/wire_endpoints.go) | `endpointRuntime.registry`; the route-table check admits exactly its patterns below `/v2/` (the second list of `CheckRouteTable`; the third, the formats' host-root patterns below `/.well-known/`, is empty until a format registers a discovery document) |
| [events_registry_token.go](../../internal/audit/events_registry_token.go), [dedup.go](../../internal/audit/dedup.go) | The event and its deduplication per client address, endpoint, reason and credential |
| [m1_convert.go](../../internal/app/m1_convert.go) | `registryGrant`: `auth.Credential.Registry` to `caller.Credential.Registry` (`RegistryGrant.Allows`), for anonymous registry tokens too |
| [wire_identity.go](../../internal/app/wire_identity.go) | `wireAuth` builds the `Signer` from the key ring and `oci.token_lifetime` and gives it and `registryRealm` to the stage; `authArea.registry` holds the signer for the token service; `credentialRules(rt)` are the endpoint's rules for the chain's stage and the token service |

Rate limits: the chain sees every token request as anonymous (Q-OCI-51). `Token.charge` charges it to the caller the service
authenticated, before `grant`: `httplimit.MoveEndpointClass` moves the endpoint's class (Q-EP-6670), `Charge.Retarget` takes the block and
the request figures (Q-LIM-4171), and a refusal of the figures gives the class its unit back. `Charge.CountDeferred` counts a request
refused before a caller is known at the address. The error a limit returns is rendered in the registry's shape and is no `denied` in the
token metric.

## Manifests, pulls and the push path

R-OCI-009, R-OCI-010, R-OCI-013 and R-OCI-031;
[ADR-164](../decisions.md#adr-164--the-oci-push-path-is-one-transaction-with-its-reference-check-under-row-locks-and-the-formats-data-port-reads-items).
The local class serves `GET`/`HEAD` of manifests and blobs and `PUT` of manifests here; the uploads, the lists and the deletes, and the remote and
virtual classes are the sections below. The security view is [oci-manifests.md](../security/oci-manifests.md).

**Pull** ([handlers_manifest.go](../../internal/formats/oci/handlers_manifest.go) `handleManifestGet`, [handlers_blob.go](../../internal/formats/oci/handlers_blob.go)).
The tag or digest is validated, the read is decided for the name (and the tag), the item is looked up and served by the core
(`Items().Serve`: serve check, conditionals, ranges, verifying reader, statistics). The `GET` of a tag first asks `refuseEmbedded`
([embedded.go](../../internal/formats/oci/embedded.go), Q-OCI-47190), which reads the body only for a caller who may not read the manifest by its
digest. The response is the stored bytes whatever `Accept` says.
`validatorWriter` sets `Docker-Content-Digest` and the `ETag` `"sha256:<hex>"` on a status line that carries the item, and
`storedValidators` turns the request's `If-None-Match`, `If-Match` and `If-Range` into the hex form the item store compares (Q-OCI-62).
A blob is `application/octet-stream` and is found only under the name that holds its item.

**Push** (`handleManifestPut`). The order is fixed because each step is cheaper than the next and refuses more:

1. names, tag or digest, the query (`?tag=` and a `digest-algorithm` other than sha256 are `UNSUPPORTED`), the `Content-Type` (`manifest.MediaTypeOf`);
2. `Authorize` deploy for the name and tag and the ownership pre-check, before the body is read;
3. `Spool` (4 MiB), `manifest.Parse` under its charge to the memory guard (`parseCharged`: 600 bytes for each value and twice the body, `workmem.JSONCost`, Q-ARCH-1080; every other parse of a manifest is charged the same way, and its refusal, `untrusted.NoRoom`, is passed on as it is), the digest against the URL, the withheld mark (`409 DENIED`), `checkReferences` (each required target stored under the name at the size its descriptor declares), all outside a transaction;
4. the shadowing check while the name has no live version;
5. the commit: by digest the manifest item is the lead; by tag `commitTag` reads the tag, authorizes `deploy` (and `overwrite` when the tag
   points at another digest, `moveDecision`), then either links the tag to a stored manifest or commits the tag item (lead) with the manifest item (companion).
   A concurrent push of the same tag makes the item store refuse the overwrite the decision did not cover; the tag is read and decided again (at most three rounds).

   | The tag | Needs | The commit may replace |
   |---|---|---|
   | new, or holds the pushed digest | `deploy` | nothing |
   | an attachment tag whose new manifest `manifest.Extends` the stored one (R-OCI-055) | `deploy` | only the content read (`Commit.MayReplace`) |
   | moved otherwise | `deploy` and `overwrite` | any content (`MayOverwrite`) |

**The hook** ([hooks.go](../../internal/formats/oci/hooks.go)). `OnCommit` runs in the commit transaction. The tag item's hook locks the
package row (`EnsureLocked`), claims the name, creates the version of a new tag (a version whose tag item is gone is replaced; a moved tag keeps
its version) and raises the revision. The manifest item's hook, after it, checks the references again with `ExistingItems` in the transaction
(which holds the rows `FOR SHARE`), writes the manifest row and its references (`PutManifest`) and raises the revision. Where the manifest is the lead
(a push by digest) it also claims the name. A blob item passes; a manifest or tag item without a push payload is refused.

**The parser** ([manifest/](../../internal/formats/oci/manifest/manifest.go)). `Parse(data, contentType, limits)` bounds the document, scans it
(`untrusted.CheckJSON`), reads it with its own tree reader (`tree.go`: duplicate keys, case-folded lookalikes, non-UTF-8 and trailing data are refused),
checks the shape of the type, every descriptor (digest, size as a plain integer and the same wherever the digest is named, media type, `urls`, `data`, `platform`) and computes the digest over the exact
bytes. `References()` lists each target once with its kind and first platform, every one a target the repository must hold: an index entry is a manifest only
when `IsManifestType` says so, else a blob without a platform (a build cache's layers and config, R-OCI-053). A descriptor whose `Descriptor.Foreign`
(the media type alone, never `urls`) holds makes `Parse` refuse with `ForeignLayerError` (R-OCI-056); a stored row is checked at the serve, copy and
restore by `foreignRefusal` and `refuseForeignImage` of [foreign.go](../../internal/formats/oci/foreign.go) through the data port's `ServeFacts`, which also says whether the manifest waits for its layers (`readBeforeServe` of [attachment_layers.go](../../internal/formats/oci/attachment_layers.go)); the fixtures of BuildKit's two cache forms are [testdata/buildcache](../../internal/formats/oci/manifest/testdata/buildcache/README.md). `RowAnnotations` cuts the annotations to
the bound of the column (sums are saturated; the text is counted as jsonb prints it, to the byte, so the database's `CHECK` holds at exactly 65,536 bytes: the integration test stores the boundary).
Fuzz targets: `FuzzR_OCI_020_Parse`, `FuzzR_ARCH_028_Inspect`, `FuzzR_OCI_031_Compare`.

**The view** ([view.go](../../internal/formats/oci/view.go)): `Stored` lists the tags of a local repository newest push first, `Withheld` the tags of
withheld manifests, `Describe` the digest, media type, size and (for an index) the platform table, `Compare` is `tagorder.Compare` for the tags
that are versions; a tag that is no version (`latest`, `sha-5ccfd1a`) is no version of the format (`isVersion`, its `SortKey` of the class
`versionkey.NotVersion`), so the lists put it below the versions, newest first by push or fetch time (Q-OCI-269, api-and-ui.md Q-API-431).
`Prerelease` is `tagorder.Prerelease` for a tag that is a version (`2.0.0-rc.1`; not `1.25-alpine`, not `latest`), the answer the mirror's
tag selection reads through `discover.Bounds` (Q-REPO-730), so an image's latest tag is its highest release (Q-OCI-270); a remote's tag entries carry the same answer in the
generated column `tag_prerelease` (`oci_tag_prerelease`, migration 00126), which the SQL-against-Go table of
`TestR_API_010_APageOfARemotesTagsReadsNoTagPastItsLimit` holds equal.
The format's fetch rule is the document, so its versions name a content: a local tag's version row stores its manifest's digest
(`document_sha256`, ADR-280) and a remote tag's cache entry has it, and the version list's `group=content` lists one entry per manifest led
by its first tag with the others as `aliases` (api-and-ui.md Q-API-432, [packages.md](packages.md#the-list-by-content-q-api-432)); the
format writes nothing for it.
The format also implements the optional `formats.ViewSizer` (`Format.ViewSizes`, ADR-177, ADR-205): the package view asks it, once for a page of the
version list and once for the details, for the `sizeBytes` of a tag, a `formats.ViewSize`. `Store.TagSizes` reads, in one statement for a page, the
content size of the tag's manifest (an image manifest's config and layers) and, for an index, how many children it names, how many the repository
holds and their summed content size, once over all children and once over those that are no attestation (`unknown/unknown`). `imageSize` turns that
into the size: an image's is known; an index's is the sum over the platforms held, `Partial` while some are missing and `Unknown` while none is
(Q-OCI-221). The sum is read at read time and not from the index's own `content_size`, which `OCISetIndexContentSize` writes once, when the index is
stored: in a remote the platforms arrive later, one per client pull. `TagViews` counts the children the same way (`rows.TagSize`) for
`metadata.size` and `sizePartial`, lists at most `maxPlatforms` of them (Q-OCI-86080) and marks each platform `stored`. The blobs are not linked to a version, on purpose.

**What a pull counts** (`VersionFetch: FetchDocument`, R-API-079, Q-OCI-222): the package view counts a tag's downloads on the tag item and the item
of its manifest under `<name>/_manifests/<digest>` (a pull by digest). A remote tag has no item: `remoteManifestGet` answers it from the metadata
entry and `recordTagFetch` counts the `GET` (not a `HEAD`, not a `304`) on the manifest item the fill entered beside it, through
`ItemStore.RecordDownload`, before `writeStoredDocument` writes the `200`, so that the host's note of the count reaches the marking of a
Bastion's forward ([bastion.md](../spec/bastion.md) R-BAS-059, Q-BAS-186). `oci_remote_tags` (migration 00079) lists a remote tag once
that item has a download, or the repository is a mirror. The host counts neither for a caller who reads metadata alone (`Host.countsDownload`,
Q-AUTHZ-42960).

## Upload sessions (R-STOR-011)

A blob that a client sends over several requests is a session of [internal/uploads](../../internal/uploads/): a row of `upload_sessions`, the
rows of its parts and tail segments and, from its first full part, one S3 multipart upload of `<prefix>/_uploads/<session-id>/data`. Any replica continues it, none keeps anything of it between
requests, and Valkey is not involved (R-OCI-032: with Valkey stopped an upload goes on, because no step reads or writes it;
`TestR_OCI_032_TheSessionServiceReachesNoValkeyClient` pins the imports). The security view is
[upload-sessions.md](../security/upload-sessions.md); the decisions are [ADR-162](../decisions.md#adr-162--the-upload-session-service-is-a-domain-package-under-the-host-and-a-staged-blob-commits-through-the-commit-protocol-with-a-server-side-copy)
and Q-STOR-170 to Q-STOR-172.

| File | Responsibility |
|---|---|
| [service.go](../../internal/uploads/service.go) | `Service`, `Scope`, `Session`; `Start`, `Lookup`, `Get`, `Abort`; the fault hook; `unknown()` (404 `BLOB_UPLOAD_UNKNOWN`) and `outOfOrder()` (416 `BLOB_UPLOAD_INVALID`) |
| [append.go](../../internal/uploads/append.go) | `Append`, the claim, and `stream`: the body, read first through the hash states into segments; the segment that completes a part is joined with the recorded tail segments (`joinTails`, the only place they are read), sent under a renewed claim (`sendPart`) and recorded; what is left is written as one more tail segment (`endOfBody`, merged when there are 32) |
| [finalize.go](../../internal/uploads/finalize.go) | `Finalize`: the digest check and the move to `completing` (`closeOpen`), then `assemble` (`tailAsPart` under a short claim, `completeSmall` for a blob of less than a part, `CompleteMultipartUpload`) and the commit (`complete`); it returns a `Result` whose `Replayed` says that the session was done and the item is the recorded one |
| [rows.go](../../internal/uploads/rows.go) | the `rows` seam and its sqlc implementation (one transaction per method), the states |
| [fill.go](../../internal/uploads/fill.go) | `StageFill` and `Fill`: a remote's fill above one part, written as a session of `origin` `fill` without a principal, verified by the engine and finalized by `Fill.Commit`, aborted by `Fill.Close` (R-STOR-118); [proxy.md](proxy.md#the-fill) |
| [unstored.go](../../internal/uploads/unstored.go) | `readOn`: a write the object store does not take ends the staging of a fill a client reads, and the body is hashed to its end (`FillOptions.ReadOn`, `Fill.Unstored`, Q-REPO-15340); after an outage the caller says `Fill.Keep` for a body it accepted, once the client has it, and `Close` aborts any other stage |
| [stage.go](../../internal/uploads/stage.go) | the stage a cut fill leaves: `FindStages` by repository and path, `ClaimStage`, `ContinueStage` (the parts behind the recorded ones, the digests restored), `ReleaseStage`, `DropStage`; `StageFacts`, `CutError`; `keepClaim` renews the claim while the body arrives |
| [hashstate.go](../../internal/uploads/hashstate.go) | the four hash functions of the digest set, marshalled into `hash_state` and restored by the next request |
| [held.go](../../internal/uploads/held.go) | the session held for a later commit (ADR-537, Hugging Face's LFS objects): `Admit` (the part size and the bound ahead of a session), `Hold` and `Find` (one live session per scope and declared SHA-256), `Assemble` (finalize steps 1 and 2), `Held` and `HeldBlob` (the blob for another request's commit, which ends the session with `End`; `Done` removes the staging objects); `FindBound` and `Read` (a session of a group found by its binding and read back, ADR-541, Hugging Face's xorbs), `GroupOf` |
| [uploads.go](../../internal/formathost/uploads.go) | the host's `formats.UploadSessions` over the service: the scope from the request, the target (the repository, or a virtual repository's deployment target), the `deploy` decision, the commit callback |

How a format's handler uses the port (the handlers are [handlers_upload.go](../../internal/formats/oci/handlers_upload.go)):

1. `POST …/blobs/uploads/`: `Uploads().Start(ctx, rq, target, imageName, 0)` returns the session (OCI's `POST` declares no length; Ollama
   passes its `X-Content-Length`, R-STOR-117). `UploadSession.PartSize` is the value of the
   header `OCI-Chunk-Min-Length`; the id goes into the `Location` and `Docker-Upload-UUID`. For a virtual repository `target` is the deployment
   target (`Resolver().DeployTarget`); the host refuses any other repository.
2. `PATCH <location>`: `Append(ctx, rq, SessionRef{ID, imageName}, offset, body)` with `offset < 0` for a request without `Content-Range`. The returned
   `received` is the `Range: 0-<received-1>` of the 202 and of a 416, the error of which is an `*errs.Error` of kind `RangeNotSatisfiable`
   with code `upload_invalid`.
3. `PUT <location>?digest=<d>`: `Finalize(ctx, rq, ref, sha256, lastBytes, commit)` with the item `<name>/_blobs/<digest>` in `commit`; the host decides `deploy` on that path as well. A digest that
   differs is `upload_digest_invalid` and keeps the session open; a repeated request after a cut continues at the recorded state and does not read its body; one on a session that is done answers from the record (`Committed.Identical`, the recorded item id) and commits nothing.
4. `GET <location>` is `Get`, `DELETE <location>` is `Abort`. Every refusal of a session is `errs.NotFound` with the code `upload_unknown`:
   a session of another principal, repository or image name, a finished or expired one, and a `deploy` that is no longer allowed.

The fault points of `Service.Fault` (a test sets the field; a returned error ends the request as a killed process would, with no release of the
claim and no clean-up, and `errors.Is(err, blob.ErrFault)`; a hook may block to hold a request at the point):

| Point | Where |
|---|---|
| `append.claimed` | right after the claim of an append |
| `append.part_uploaded` | after `UploadPart`, before the part is recorded |
| `append.body_ended` | after the body ended, before the tail object is written (a request held here until its lease expired is the zombie writer of the acceptance criteria) |
| `append.tail_written` | after the tail object, before the record |
| `append.before_record` | after the stream, before the end of the body is recorded |
| `finalize.claimed`, `finalize.completing_recorded` | after the claim of a closing request; after the digest and the state `completing` were recorded |
| `finalize.completing`, `finalize.after_complete` | start of the step `completing`; after `CompleteMultipartUpload`, before the state `assembled` is recorded |
| `finalize.committed` | after the commit, before the staging objects are removed |

**The upload-session contract.** The enforcement point checks a registry token's grant against the image name of the
path. An upload session is continued (`PATCH`), finished (`PUT`), queried (`GET`) and cancelled (`DELETE`) by its ID under that path, so
the grant of `push` on image A must never reach a session of image B: every call of `formats.UploadSessions` (`Get`, `Append`,
`Finalize`, `Abort`) passes the `SessionRef` with the binding the format names (the image name of the path) and the addressed repository,
and the host answers 404 `BLOB_UPLOAD_UNKNOWN` unless the session belongs to that repository, that image name and the request's principal
(R-STOR-011, Q-OCI-26). A session handler that reads the session by its ID alone, or takes the image name from the session instead of the
path, lets a registry token push into an image its grant does not name.

## Blob uploads and the mount (R-OCI-011, R-OCI-012)

The handlers hold the protocol and nothing of a session: the state is the host's session port ([Upload sessions](#upload-sessions-r-stor-011)),
so any replica continues a session and none keeps anything of it. The routes serve the classes local and virtual (ADR-180): the handlers act on the request's
repository, or through `writeRequest` on the deployment target of the virtual repository the client addressed, and the session records both.
Decisions: [ADR-175](../decisions.md#adr-175--the-upload-and-mount-handlers-hold-the-protocol-and-the-host-holds-the-session-and-the-link),
Q-OCI-110 to Q-OCI-114. The security view is [oci-uploads.md](../security/oci-uploads.md).

| Request | Handler | What it does |
|---|---|---|
| `POST …/blobs/uploads/` | `handleUploadStart` | `?mount=` is the mount, `?digest=` a monolithic upload, else `Uploads().Start` with the image name as the binding: 202, `Location`, `Range: 0-0`, `OCI-Chunk-Min-Length` (the session's part size), `Docker-Upload-UUID` |
| `POST …?digest=<d>` | `handleMonolithic` | `Authorize` deploy on the blob path, `Ingest().Spool`, the computed SHA-256 against the named one (400 `DIGEST_INVALID`, nothing stored), `Ingest().Commit` of `<name>/_blobs/<d>`: 201, no session |
| `PATCH <location>` | `handleUploadPatch` | `chunkStart` reads `Content-Range` (`-1` without it), `Append`; 202 with `Range: 0-<received-1>`; the 416 of an offset mismatch gets `Range`, `Location` and `Docker-Upload-UUID` from the typed `received` (`outOfOrder`) |
| `PUT <location>?digest=<d>` | `handleUploadPut` | a `Content-Range` on the last bytes is checked against `Get().Received` (416), then `Finalize` with the blob path; 201, `Location` of the blob, `Docker-Content-Digest`; a wrong digest keeps the session |
| `GET`/`DELETE <location>` | `handleUploadStatus`, `handleUploadCancel` | `Get` (204 with `Range`, `Location`, `OCI-Chunk-Min-Length`), `Abort` (204) |
| `POST …?mount=<d>&from=<src>` | `handleMount` | below |

Every session call passes `SessionRef{ID, Binding: <image name of the path>}`; an id that is no UUID is 404 `BLOB_UPLOAD_UNKNOWN` without a call. The
handlers never read a session by its id alone, and never take the image name from the session (the contract above).

**The mount.** `handleMount` validates the digest (400 `DIGEST_INVALID`), parses `from` with `MountSource` (the shared host:
`<projectKey>/<repoKey>/<name>`; a bound host, `rq.Endpoint.Bound`: an image name of the addressed repository; a key with `~cache` is the base
repository of a remote's cache view and `cache` is true), decides `deploy` on the target blob path, asks the ownership rule without a publish (`checkOwnership`, Q-OCI-115), and calls
`Ingest().Link(rq, SourceRef{repo, BlobPath(srcName, digest), Mount: true}, Commit{...})`; `Mount` has `Link` record the read at the source once the blob is stored (Q-OCI-57050). The host ([linkSource](../../internal/formathost/ingest.go)) resolves the repository by name and
refuses one of another format than the target's; decides the read as a read is decided (`Host.Authorize` on a request derived for the source: the decision, the repository's include and exclude
patterns, the refusal of a claimed name for a remote; for a virtual source the routing, `SourceRouter`, and `MemberUsableOn` per routed member); and checks that the item is a live file whose blob is served
and that no finding blocks it. It does not run the format's serve check. Every failure of that is `errs.NotFound`, and `handleMount` answers a `NotFound`, a `from` that names no image, and a `mount` without `from` the same way:
`startSession`, 202. Anything else (the target's deploy gone, a store failure) is the error it is. The commit hook refuses, as defence in depth,
a blob item whose content is not the digest of its path, whose name is no digest or whose commit carries no SHA-256 (`OnCommit`, 409 `DENIED`, Q-OCI-113).

`oci.MountSource` is exported for the registry root: the enforcement point (`Enforcer.withoutUnreadableMount`, `internal/app/wire_registry.go` passes `ociformat.MountSource` for the route) checks the grant of a registry token on the source
(`pull` there) before the handler runs, with the repository and the name this function returns, and drops `mount` and `from` of a request whose grant lacks it, so the handler opens a plain session (Q-OCI-102). Both read the
first value of a repeated parameter, and `from` against the bound repository the match read: `EndpointFacts.BoundRepo`, set by the dispatcher's `serveRoute` from the match (for a host bound to a virtual repository it is the
virtual one, while the request `writeRequest` makes for a write acts on the deployment target). See [The grant on the source](../security/oci-uploads.md#the-grant-on-the-source); the end-to-end test is
[mount_test.go](../../test/integration/registry/mount_test.go).

The `Finalize` of the port takes the offset of the last bytes as `Append` does (-1 appends at the end), decided under the session's claim, and returns the received count with a 416 in `Committed.Received` (ADR-178, contract version 3);
`handleUploadPut` passes the `Content-Range` start (-1 for none or an empty body). It asks `deploy` and then the ownership rule before the body is read, as the start of a session, a monolithic upload and a mount do
(`checkOwnership`: no publish, `FirstVersion` from the live versions of the name, Q-OCI-115); a session is decided on `<name>/_taglist` (Q-OCI-116).

**Tests.** Unit: [handlers_upload_test.go](../../internal/formats/oci/handlers_upload_test.go) (`TestR_OCI_011_…`, `TestR_OCI_012_…`) over the kit's in-memory host
and a session port that enforces the binding: the headers, chunks with and without `Content-Range`, the 416 and its `Range`, the strict header, the wrong
digest, the binding and non-UUID ids on every method, abort, the monolithic upload, the mount (201, the fallback shapes compared field by field, deploy on the
target, a source of the wrong content, a withheld manifest digest, a bound host, `MountSource` table). Integration, on the production host with three replicas
(each its own blob store, spool and session service, requests pinned per replica) against PostgreSQL and S3:
[oci_upload_test.go](../../test/integration/files/oci_upload_test.go) (`make test-integration`; the format is mounted at `/api/oci/` as in
[oci_fixture_test.go](../../test/integration/files/oci_fixture_test.go); the protocol criteria of the push run over `/v2/` in [test/integration/oci](../../test/integration/oci)).

## Removal, the sweep and the replay

One hook holds the rules of every removal: [hooks_remove.go](../../internal/formats/oci/hooks_remove.go) `OnItemsRemoved`. The `DELETE`
routes do not remove anything themselves; they decide authorization (`delete` on the image name, with the tag as the version), look the
item up for the 404, take the lock of the name's package and the ownership claim, and call `PackageWriter.DeleteItems`, so the item store removes and the hook
runs in the same transaction. A raw delete through `/files/`, the items API, a retention run and the sweep take the same road.

| A removed item | What the hook does |
|---|---|
| `<name>/_tags/<tag>` | Deletes the version row the tag led (`TrashOrDeleteVersion`); the manifest stays |
| `<name>/_manifests/<digest>` | Refuses (conflict, 409 `DENIED`) when an index of the name lists it and is not removed by the same event; else reads its tags, referrers and children, removes its row (the references go with it), cascades (`ItemsEvent.Cascade`) to the tags, to the referrers no index lists and to the children no other manifest and no tag names, and records `oci.manifest.deleted`; the hook runs again for what was cascaded |
| `<name>/_blobs/<digest>` | Refuses while a manifest of the name references it and is not removed by the same event |
| any item of a remote repository's `_manifests/` | Removes the manifest rows (Q-OCI-34); no event, no cascade |

An event with the reason `trash` cascades as a delete does and refuses the same, but keeps the rows; it records `oci.manifest.deleted`, which the purge does not repeat (storage.md Q-STOR-760);
a manifest an earlier step of the same chain of cascades took counts as removed (`withRemoved`), since its references stay. A purge leaves
the rows of a path that holds another item, live or of another deletion (`stillHeld` with `ItemsEvent.Held`), and a permanent removal those of a manifest whose
earlier deletion lies in the trash can (`removeRow`) ([Q-STOR-744](../spec/storage.md#q-stor-744--a-cascade-follows-the-reason-of-its-removal)). A blob removal changes no row of the format and raises no revision;
everything else raises the package's `rev_seq`.

A move takes the same road with the reason `move`: Quader's receipt of a manifest that goes is a referrer nothing lists, so the cascade takes
it, for good and in the move's transaction. `followers` counts it among what goes, in the hook and in `KeptByMove`
([move.go](../../internal/formats/oci/move.go)), so a config or a layer that only it names beside the image does not stay in the source
([Q-OCI-57110](../spec/formats/oci.md#q-oci-57110--a-copy-leaves-quaders-receipt-behind-and-the-target-gets-its-own)).

The sweep ([sweep.go](../../internal/formatdata/oci/sweep.go)) is built by `startOCISweep` in [wire_formats.go](../../internal/app/wire_formats.go) on a
replica that claims jobs and handed the item store late (`a.itemStore`), like the job that deletes a subtree; the kind `oci-sweep` and
its hourly task are registered in `registerFormatJobs`. The blob phase is the frame
[layersweep](../../internal/formatdata/layersweep/layersweep.go), which `ollama-sweep` shares (Q-ARCH-1545); OCI gives it `UnnamedLayers`,
`StillUnnamed` and `Unrecorded` of [store_sweep.go](../../internal/formatdata/oci/store_sweep.go). Both phases ask one `layersweep.Holds` per
repository, which leaves a name whole where a manifest has no row (`OCIUnrecordedManifests`), logs it once and gives the run's `held`. At the
end of a repository `Holds.Heal` hands each live one to `SweepOptions.Record`, which `App.RecordStored` builds over `formathost.Hooks.RecordStored`:
the bytes from the item store, a transaction with a hook's writer, and the format's `RecordStored`, which parses as a push does and calls the
commit hook's `putManifest` ([Q-OCI-362](../spec/formats/oci.md#q-oci-362--the-sweep-writes-the-row-a-stored-manifest-lost)). Both phases ask the deletion pause in each transaction
(`layersweep.Paused`). The blobs of a batch that belong to one name are removed in one transaction, with one
journal entry (`RemoveSpec.Journal`, Q-OCI-359); a refusal sends each to a transaction of its own. The transaction locks the package row
of the name when it has one (a name that holds only blobs has none and gets none: the blob rows arbitrate, a push holds them `FOR SHARE`)
and asks `OCIBlobStillUnreferenced` again (references and unfinished upload sessions), then calls the item store's `RemoveIn` as the
system actor `removal`; a blob the hook refuses because a push committed a reference meanwhile (`oci_referenced`) is counted as kept. The scan (`OCIUnreferencedBlobs`) walks the blob items of a repository in path order and has no index of its
own (Q-OCI-71).

Before the blob phase the same run removes untagged manifests (R-OCI-018,
[Q-OCI-281](../spec/formats/oci.md#q-oci-281--an-untagged-manifest-goes-when-its-mark-and-its-last-pull-are-older-than-the-window)):
[sweep_untagged.go](../../internal/formatdata/oci/sweep_untagged.go) walks the names `OCIUntaggedNames` lists (a mark, or a manifest no
non-attachment tag item names directly), and per name, in transactions of at most 100 removals under `LockPackage`, reads the graph
(`OCIUntaggedManifests`, `OCIUntaggedEdges`, `OCIUntaggedTags` in [oci_untagged.sql](../../internal/meta/postgres/queries/oci_untagged.sql)),
asks `planUntagged` in [untagged.go](../../internal/formatdata/oci/untagged.go) (no database: reachability, the marks to set and clear,
the roots whose whole unreachable closure is due) and writes the marks (`oci_manifests.unreachable_since`) and the removals through
`RemoveIn`. The window is the repository's `oci.untaggedManifestRetentionDays` (`OCIUntaggedRepositories`), else `Store.UntaggedRetention`
([store_settings.go](../../internal/formatdata/oci/store_settings.go)): the declared `oci.untagged_manifest_retention`, else the
`system_state` key `oci_untagged_manifest_retention`, else 90 days. `MaxManifestsPerRun` (10,000) bounds a run; `{"dryRun": true}`
(`SweepArgs`, decoded by `TaskArgs` in [wire_api.go](../../internal/app/wire_api.go)) counts and writes nothing. A name without a package
row is marked and nothing of it is removed. Each removing transaction reads the window again (`untaggedRepo.unchanged`: the lock of the
repository's settings shared, then `OCIUntaggedSetting`, and for a repository without a value of its own `OCIUntaggedInstallation`, which
shares the row of the installation's value; a declared value is not read again); where it changed the phase leaves the repository, which
the result names under `held` ([Q-ARCH-114060](../spec/architecture.md#q-arch-114060--a-saved-retention-holds-for-the-next-removal-of-a-run)).
A run that is not dry stores the default where nothing was saved yet (`keepUntaggedRetention`), so there is a row to share; a save takes
the row alone before it writes (`lockUntaggedRetention`), so a wait that runs out says `change_in_progress`.

`ExaminationLeftovers` ([store_leftovers.go](../../internal/formatdata/oci/store_leftovers.go)) answers the examination retention which
of an examined tag's manifests and layers only the examination fetched (Q-CUR-140): it reuses `readGraph` and `reachable` with the
remote's tag entries (`OCIRemoteTagEntries`) other than the discarded tags as the roots, keeps what a staying manifest lists or
references and what a client downloaded (`OCIItemsDownloaded`).

**After a restore** the item store replays the platform's journal ([items.md](items.md)) through these hooks, with `Replay` set
([Q-OCI-358](../spec/formats/oci.md#q-oci-358--an-images-files-follow-the-platforms-journal-and-a-push-is-journaled-by-the-file-it-was-about), [Q-OCI-359](../spec/formats/oci.md#q-oci-359--a-replayed-removal-is-refused-by-nothing-and-a-withheld-image-takes-its-layers-with-it)):

| Entry | What the format does |
|---|---|
| a removal | `OnItemsRemoved` refuses nothing. It cascades to what still names a file (`onLocalRemoved`, `replayedRemoval`) and to the layers no live manifest names (`withholdLayers`), to no child and no referrer: the entry names those that went |
| a restore, a push by digest | `NamedBy` lists what the files name, from the references the trash keeps; the item store brings all of it back or nothing |
| a push by tag | `PointsAt` names the manifest; the item store brings it back when it lies in the trash can and links the tag; `OnCommit` gives it a version and raises the revision, without a claim and without `package.published` |

A manifest is never live over a missing file: `restoredWhole` refuses the unit. The security view is
[docs/security/oci-content.md](../security/oci-content.md).

## The remote class (R-OCI-021 to R-OCI-025)

The engine owns the request path, the freshness, the flights, the negative cache, the circuit, the handshake's I/O and the redirects; the format
([remote.go](../../internal/formats/oci/remote.go) and its neighbours) answers four questions of it. The routes are the local class's: the four
read handlers of the local class hand a request addressed to a remote repository to `remoteManifestGet`, `remoteBlobGet`, `remoteTagsList` and `remoteReferrers`
([remote_handlers.go](../../internal/formats/oci/remote_handlers.go)); a write answers 405 because the route is `Classes: local`.

| Resource | Kind | Canonical path | Upstream request | Stored as |
|---|---|---|---|---|
| Manifest by tag | metadata (`Metadata`) | `<name>/_tags/<tag>` | `GET /v2/<prefix/name>/manifests/<tag>`, `Accept` the four manifest types | the cache entry, with the upstream's `Content-Type` in `media_type`, and the alias item `<name>/_manifests/<digest>` for the same blob |
| Manifest by digest | content (`Artifact`) | `<name>/_manifests/<digest>` | the same URL with the digest | an item; verified against the digest of the path (`BeforeArtifact`) |
| Blob | content (`Artifact`) | `<name>/_blobs/<digest>` | `GET /v2/<prefix/name>/blobs/<digest>`, redirects followed by the engine | an item; verified against the digest of the path |
| Tags list | metadata | `<name>/_taglist` | `GET …/tags/list?n=10000` | the cache entry |
| A window of the tags list beyond the stored one, referrers | pass-through (`Query`) | `<name>/tags/list`, `<name>/referrers/<digest>` | `UpstreamQuery` | the engine's per-replica answer cache, for the metadata period |

- **The namespace prefix** is the path of `remote.url`: `registryURL` puts it between `/v2/` and the image name, and `scopeOf` names the prefixed
  name in the token scope. The `library/` mapping is the handler's (`remoteName`): the name, the canonical path, the cache entry and the package are
  `library/<n>`, so the adapter never sees the unmapped name.
- **What a response is checked for.** `AcceptResponse` sees the headers and not the body, `PrepareFill` and `InspectFill` the body and not the
  headers. Two checks need both: the digest a tag announces in `Docker-Content-Digest` is checked by a reader `AcceptResponse` puts around the
  body (`digestBody`: the SHA-256 of what passed against the header, failing at the end of the body with `upstream_integrity_mismatch`, so nothing
  is stored; the engine raises the integrity event and counter for it in `bodyFailure`; the verdict is given when the body ends, which the spool's reads reach,
  `TestTheDigestOfATagIsCheckedWhicheverWayTheBodyIsRead`), and the cut of a tags list is recorded by a reader that adds the member
  `x-quader-truncated` (`truncatedBody`), which makes the body longer than the length the upstream announced, so `AcceptResponse` sets `ContentLength` to -1 and
  deletes the header (Q-OCI-126). A manifest is bounded before it is spooled (`boundedBody`, and the announced length). The media type of a
  fetched manifest is the document's own `mediaType` member, and for a document without one an index when it has `manifests` and an image manifest
  otherwise (`fetchedMediaType`). Schema 1 is refused by type in `AcceptResponse` and by `schemaVersion` in `readFetched`. Everything the parser
  refuses is 502 with `MANIFEST_INVALID` in the detail.
- **Where the rows come from.** A tag's manifest is parsed in `PrepareFill` (outside any transaction) and its rows are written by `OnFill`, unless the
  stored entry was fetched later (R-REPO-026); the engine then enters the alias item and its artifact entry. A manifest fetched by digest is parsed
  by `InspectFill` before it is stored and its rows are written by `OnCommit` (`remoteCommit` in [hooks.go](../../internal/formats/oci/hooks.go)),
  from the inspection. Both raise the revision of the image name's package. The alias item commit carries no inspection and writes no row; removing it
  removes the rows (`onCacheRemoved`, Q-OCI-34).
- **A shared blob is linked, not fetched** (Q-OCI-280). `SharedSource` (the contract's `SharedContent`) names, for a blob of a name whose recorded
  manifests name the digest (`ReferencedBy`), the first live item of another name of the remote that holds it (`SharedBlob`, `OCISharedBlob` on
  `items_blob`); the engine links it before a fetch sends anything ([proxy.md](proxy.md), `linkShared`). Without such a manifest the blob is fetched.
- **The handshake.** `TokenRequest` reads the Bearer challenge's realm and service and builds `GET <realm>?service=…&scope=repository:<prefixed name>:pull`
  from `orig` and the path (`registry:catalog:*` for the catalog); the key is `scope=<scope>`, to which the engine adds the repository, the
  configuration version, the token service and the credential. A Basic challenge or none is `ok` false. `ReadToken` accepts `token` or
  `access_token`, refuses a token above 16 KiB or with a character that is no header value, and returns `expires_in`.
- **Revalidation.** `RevalidationRequest` clones the engine's `GET` into a `HEAD` (same URL and `Accept`) for a tag; `Unchanged` compares
  `Docker-Content-Digest` with the stored digest (and the type, when the `HEAD` names one). The tags list is revalidated by the engine's conditional `GET`.
- **The tags list.** `remoteTagsList` fills the page from a `tagSource`: the stored document's window after `last` (byte order, deduplicated, tags outside the
  grammar dropped), decided in chunks with the listing-form check until `n` readable tags and one more are found (the `Link` names the last tag listed, never a hidden one;
  the scan budget is the local class's), and, when the stored list was cut, the upstream's pages after the last tag taken (`pass`, `n` 1,000, passed through as
  queries). The upstream's `Link` does not reach the format, so the `Link` is Quader's: set only if that further
  tag was found or a budget ended first (Q-OCI-47280); a page that is empty ends the list. When the upstream cannot be asked (`unreachable`: offline, the circuit open, a caller who may not fill) the stored
  window answers; referrers answer 404 (Q-OCI-128).
- **The upstream test** requests `/v2/` at the root of the host (Q-REPO-281); a `401` with a Bearer challenge is reachable, and the token service's answer is
  what the stage Credential judges (`catalog.Facts.ProbeChallengeReachable`, Q-REPO-280, R-REPO-064), unless `authMode` is `bearer`: the credential is
  accepted or `credential_refused`, and without a credential the stage passes with the token service named, never a failure (Q-REPO-628). `Register` refuses the fact without the class remote, a probe path and a
  remote adapter that implements `Authenticator`.
- **A stood `401`.** `StoodMissing` (the optional `formats.StoodChallengeReader` of the `Authenticator`) reads a Bearer challenge with
  `error="insufficient_scope"` as a missing image: the engine answers it as a 404 with a negative entry and keeps the remembered challenge (Q-OCI-127).
- **Docker Hub.** The default extra host is `auth.docker.io` (a credential host). The blob host Docker Hub answered with on 2026-11-08
  (`production.cloudfront.docker.com`) is not listed: `extraHosts` do not gate redirects (Q-OCI-125). `libraryName` maps only a URL without a namespace prefix. `gateRemote` and
  `readable` decide a read once, on `library/<n>`; `NameSpellings` gives the catalog the two spellings, which the decision point, the repository model and the
  registry match a rule on (Q-OCI-279); `SourceSpellings` gives a mount's source the other path to look up (Q-OCI-129). A virtual repository decides
  every one of its rules in the names of the member it is about (Q-OCI-29060, Q-OCI-37920): `namesIn` of [index.go](../../internal/authz/index.go), `AdmitsFor` of [repository.go](../../internal/repository/repository.go), `ruleFor` of [ruling.go](../../internal/repository/ruling.go).

Tests: [remote_test.go](../../internal/formats/oci/remote_test.go) (the adapter and the handlers over the kit's in-memory engine) and
[test/integration/ociremote](../../test/integration/ociremote) (the whole application against the stub registry, below).

### Testing the remote class through the application

[env_test.go](../../test/integration/ociremote/env_test.go) sends its requests to `/v2/<project>/<key>/` of a running replica with the registry token the token
service issues to the Quader token for the scope of the image (`registryToken`, cached for a minute), as a container client does, so the enforcement point and the grant
check are in the path. Everything is the application's: the engine, the egress rules, the storage hooks, the data port,
the repository validation. The stub runs in the test process on TLS; `Running.DialOverride()` reaches its three names (`registry.localhost`,
`auth.localhost`, `cdn.localhost`) and a second stub answers as Docker Hub's three (`registry-1.docker.io`, `auth.docker.io`,
`production.cloudfront.docker.com`), so no name is resolved.

### The listing of a remote with very many tags (H-829), measured

Measured on 2026-11-23, a measurement and not a test (it is not in the repository): the integration stack (instance 1, PostgreSQL of
test/integration/compose.yaml), one replica, the remote `oci-anon` of [test/integration/ociremote](../../test/integration/ociremote) after one pull
of `library/alpine:3.19`, and 100,000 more tag entries of that image written by one `INSERT … SELECT … generate_series` into
`remote_cache_entries` (paths `library/alpine/_tags/m000001` …, the pulled tag's manifest digest, `background_sha256` set so that each is listed,
insert 3 to 4 s), then `ANALYZE`. The rows were deleted after each run, and the test's database dropped. The machine has 20 cores and runs other
builders beside it; the load average stands beside each set. The plans come from a second replica of the same run with `auto_explain`
(`log_analyze`, `log_buffers`) on the test's database, whose instrumentation makes each statement slower than in the timings.

| Request (as the reader, `GET`) | Before, median of 3 (12:05 to 12:07, load 49 to 23) | After Q-API-417, Q-API-428, Q-OCI-267, median of 3 (14:59, load 19) |
|---|---|---|
| `/api/v1/packages?limit=50&repository=it/oci-anon` (the package list) | 11.0 s | 0.99 s |
| `/api/v1/packages/{id}/versions?limit=50&…` (the first page of the tags) | 16.6 s | 43 ms (30 to 59) |
| the same with the cursor of the 50,000th tag (a page in the middle) | 16.7 s | 40 ms |
| the first page with `limit=500` | 17.5 s (one run) | 35 ms |
| `/api/v1/packages/{id}/versions/m050000` (one tag's detail) | not measured | 36 ms |

The steps between, each measured with the same set-up: the keyset statement through the view and the service's paging gone, 1.7 s a page
(load 18), the planner still sorting every tag of the name; the stored `tag_name` and `tag` with their index, 0.33 s (load 13), of which
0.26 s was the JIT compilation of `PackageViewCandidates`; the view's statements without JIT, 26 ms.

The statements before, from the plans of the first run (11:51 to 11:52, load average about 19 to 25):

| Statement | Request | Time | What the plan does |
|---|---|---|---|
| `PackageViewVersions` | both | 2.3 to 2.8 s | No keyset, no limit: all 100,001 rows of the image (`Index Scan using remote_cache_entries_blob`, the tag filter `path ~~ '%/\_tags/%' AND regexp_match(…) IS NOT NULL` on each), two subplans per row (size, downloads), `Sort Method: external merge Disk: 11168kB`; the top node estimated at 1 row where 100,001 came, and a JIT compile of 0.51 s |
| `PackageViewList` | package list | 2.3 s | the same rows to count the versions, `GroupAggregate` after an external sort (13 MB); its top node also estimated at 1 row, and also a JIT compile of 0.51 s |
| `OCITagSizes`, `SignatureVersionBlobs` | tags | 1.3 s, 1.5 s | the page's 50 tags by `t.id = ANY(…)`, the view's id being `-e.id`: no index serves it, so all 100,001 entries are read through the blob index and filtered; that scan alone takes 0.8 to 1.2 s of each statement |
| `PackageViewCandidates` | both | 0.25 to 0.33 s | the triples of the repository with patterns; almost all of it JIT |

The statements after (plans of the last run, 14:59, load average 19): a page of tags is `PackageViewTagPageDesc`, `Index Scan Backward
using remote_cache_entries_tag_time` with `Index Cond: ((repo_id = …) AND (tag_name = …) AND (ROW(fetched_at, tag) < …))`, 64 rows read for
a page of 64, 1.1 ms; `PackageViewVersions` for the page's versions 4.6 ms; `OCITagSizes` 2.6 ms; no statement of a tag page above 5 ms.
The package list's `PackageViewList` (0.74 s) and `PackageViewVersionNames` (0.42 s) still read every tag row of the image
([H-829](../spec/formats/oci.md#h-829--the-package-list-of-a-remote-reads-every-tag-entry-of-an-image-to-count-it), [api-and-ui.md](../spec/api-and-ui.md)
H-1683). Not measured that day: tags that point at 100,000 different manifests (here every tag names one manifest), and a local package with as
many versions; both were measured on 2026-11-24 (below, and [packages.md](packages.md#a-package-with-100000-versions-h-1683-measured)).

**100,000 tags that point at 100,000 different manifests** (2026-11-24, the same stack and remote after the pull of `library/alpine:3.19`):
100,000 rows of `oci_manifests` (the pulled manifest's row with the digest `sha256('m<g>')`), as many live `blobs` rows and 100,000 tag entries
`library/alpine/_tags/0.<g/1000>.<g%1000>` that name them (`background_sha256` set, fetched `g` seconds before the pulled tag), inserted in 5 to 7 s,
then `ANALYZE`; the median of three requests as the reader.

| Request (as the reader, `GET`) | Before (03:10, load 21) | After Q-API-429 (03:53, load 11 to 16) |
|---|---|---|
| `/api/v1/packages?limit=50&repository=it/oci-anon` (the package list) | 1.24 s | 414 ms |
| `/api/v1/packages/{id}` (the image) | 1.25 s | 412 ms |
| `/api/v1/packages/{id}/versions?limit=50` (the first page of the tags) | 21 ms | 32 ms |
| the same with `include=digest` | 50 ms | 32 ms |
| `…&sort=-version` (the order of the tags) | 581 ms | 23 ms |
| `/api/v1/packages/{id}/versions/0.50.1` (one tag) | 26 ms | 24 ms |

The difference to the set of one manifest is the join of the view `oci_remote_tags` with `oci_manifests`: 100,001 manifest rows read and a probe of
the cache entries per manifest. After [Q-API-429](../spec/api-and-ui.md#q-api-429--the-order-of-a-formats-versions-is-a-sort-key-stored-with-every-version-row)
the latest tag is `PackageViewLatest`, the first visible entry of `remote_cache_entries_tag_key` (0.1 ms, one entry), the order of the tags is
`PackageViewTagKeyDesc` (51 entries a page), and the downloads of the page's images come from the files that were downloaded, not from a second read
of the tags. `PackageViewList` took 0.49 s under `EXPLAIN ANALYZE`: 0.27 s reading the 100,001 tag entries with their listing rules, 0.18 s sorting
them for the count (an external merge of 6.5 MB), 0.2 ms the downloads. The count is what is left ([H-829](../spec/formats/oci.md#h-829--the-package-list-of-a-remote-reads-every-tag-entry-of-an-image-to-count-it)).

### The list by content of an image with 100,000 tags (Q-API-432, H-1900), measured

Measured on 2026-11-25, a measurement and not a test (it is not in the repository): the integration stack (instance 1), one replica, the
remote `oci-anon` of [test/integration/ociremote](../../test/integration/ociremote) after one pull of `library/alpine:3.19` from the
stub (no public registry asked), the tags written by one `INSERT … SELECT … generate_series` each (3.6 to 7.8 s), then `ANALYZE` of the
cache entries, the version rows, `oci_manifests`, `blobs`, `packages` and `items`. Requests as the administrator, `limit=50`; the first page
the median of three; then the list by content read to its end. The machine has 20 cores and ran other builders: load average 7 to 10
over the minute.

| Shape | Per tag, first page | By content, first page | By content to its end |
|---|---|---|---|
| **one manifest**: 100,000 version tags `0.<g/1000>.<g%1000>` on the pulled manifest | 26 ms | 133 ms (one entry, the budget's cursor) | 98 requests, 1 image, 97 short pages; a page 108 ms median (66 to 184 ms), 10.9 s in all |
| **100,000 manifests**, one version tag each | 24 ms | 36 ms | 2,001 requests, 100,001 images, no short page; median 26 ms, the middle request 24 ms, max 126 ms |
| **CI**: 50,000 manifests with a version tag and a `sha-` tag each | 25 ms | 33 ms | 1,049 requests, 50,001 images, 48 short pages at the end (the 50,000 commit tags); median 26 ms, the short pages 178 to 231 ms |
| **CI, local**: the same as version rows of a local repository | 53 ms | 59 ms | 1,048 requests, 50,000 images, 47 short pages; median 49 ms, the middle 45 ms, max 296 ms |

A page of images whose tags each lead their own manifest costs about what the plain page costs (one batch of the walk, one lead check of
64 probes, one read of the page's aliases and downloads). The tags that lead nothing cost one request per 1,024 of them, 100 to 230 ms each:
16 batches of 64, each a keyset batch, a lead check and a read of siblings without a key, in their own short transactions
([H-1900](../spec/api-and-ui.md#h-1900--the-end-of-a-list-by-content-whose-versions-lead-no-image-costs-a-request-per-1024-of-them)).
Two defects the measurement found were repaired before it was taken again: the lead check took the candidates by subscripting the four
arrays per row (55 ms for 64 candidates; joined unnests now, 0.7 ms), and a page the budget ended before any image led read every
version of the package for its summaries (`PackageViewVersions` reads every version when it is asked for none; about 1 s a page). A first
run also left `oci_manifests` without statistics, and the plain per-tag page then took 562 ms: the numbers hold for a database whose
statistics are current, as autovacuum keeps them.

## The mirror (R-OCI-026)

A remote repository in mode `mirror` keeps the images its settings select. The engine is the mirror's ([mirror.md](mirror.md)); the format contributes the lister, in four
files, and sends no request of its own: the catalog and the tags lists go through `Upstream.Get` (egress rules, token handshake, background slot, throttling), the tag
documents through `Upstream.Document`, the manifests an index names through `Upstream.Artifact`. Every call is idempotent; nothing is kept between calls.

| Step | Where | What |
|---|---|---|
| Methods | `MirrorMethods` | `listing` when `GET /v2/_catalog?n=1` answers 200 with a `repositories` array; `names` always; no feed |
| Names | `mirrorListing`, `mirrorExactNames` | The catalog in pages of 1,000 by `last` (the `Link` is read for its `last` only; the next request is built here, on the upstream origin), each name below the namespace prefix, checked by `Scope.Admits`; or the include patterns without a wildcard, as written (`nginx` stays `nginx`, Q-OCI-183) |
| Tags | `readTags`, `selectTags` | The tags list in pages of 1,000, at most 100,000; the tags `oci.mirror.tags` matches and `excludeTags` does not; wildcard matches newest first by [tagorder](../../internal/formats/oci/tagorder/tagorder.go), then the exact tags, `Pinned` (Q-OCI-180) |
| Bounds | `MirrorPlan`, `discover.BoundsOf`, `discover.DeliveredBy` | A tag the engine would drop is not read (Q-OCI-182; a pre-release by `Bounds.LeavesOut`, Q-REPO-730), nor one the delivery rules do not deliver (a tag outside the range of the image's allow, R-CUR-026, Q-CUR-226) |
| Items | `tagItems`, `itemBuilder` | The tag document (`Document`, a `HEAD` when stored); a single image gives its config and layers; an index gives its blob entries whatever the platforms (`indexBlobs`) and the selected child manifests (`selectChildren`, `platformSelected`, attestations by `vnd.docker.reference.digest`), read through `Artifact`, and their config and layers; a manifest with a foreign layer fails its read, so its tag is skipped and an index's child left out, and no `urls` fetched; the probe (`probeTag`, `ProbeContent`) uses the same builder; every item carries the tag as its `Version` and the size its descriptor announces |

The host side is format-neutral: [mirror_host.go](../../internal/formathost/mirror_host.go) `fillPath` is `Fill` and `Artifact` (the gate, the engine's fill, the populate event of the system);
`Artifact` reads the stored bytes back through the item store and reports a fill it made to the package's tally with `mirror.ReportStored` (the engine counts it as an item and in `maxBytes`,
[fill.go](../../internal/mirror/fill.go) `plan`); `passUpstream.VersionBounds` implements `discover.Bounded`. The engine counts versions, not items
([policy.go](../../internal/mirror/policy.go) `SelectItems`), and fills a path once per attempt (`fillPackage`). The APT builders reuse `Artifact` and `Bounded` for their indexes.
The Owner rule for `oci.mirror` is [validate_mirror.go](../../internal/repository/validate_mirror.go) `checkDelegatedFormatMirror`.

What a pass costs on Docker Hub: a first pass of n kept tags is about n manifest `GET` requests plus one per kept child manifest (the only requests Docker Hub counts); a later pass is
one `HEAD` per kept tag. The platform filter matches `os/arch` against every variant and the stub's `acme/b` carries `linux/arm64/v8`.

Tests: [mirror_test.go](../../internal/formats/oci/mirror_test.go) (the lister over a fake `Upstream`: tag choice and order, the plan, platforms and attestations, a schema 1 tag, an unknown name,
the tags list in pages and its bound, the catalog and the exact names, the bounds), [versions_test.go](../../internal/mirror/versions_test.go) (versions, the shared path, the tally),
[mirror_format_test.go](../../internal/repository/mirror_format_test.go) (the Owner rule), and [test/integration/mirror/oci_test.go](../../test/integration/mirror/oci_test.go): the whole stack, two worker processes that
claim the queue `mirror`, a client-serving process and the counting stub (a catalog pass with the tag bound and a pull with the stub stopped, the exact-name pass, the platform filter, a second pass and a moved tag,
the byte bound, a Docker Hub mirror with the quota answer). The e2e rows (a pass while real clients pull, the drain) are in [e2e.md](e2e.md#the-oci-tests) (`TestOCIMirror_R_REPO_055_APassRunsWhileClientsPull`, `TestOCILong_R_REPO_058_DrainOfTheNodeOfAMirrorPass`).

## The virtual class (R-OCI-027, R-OCI-028)

The virtual engine ([internal/virtual](../../internal/virtual)) plans a request: the repository's patterns, the pin rules and claims for the image name, the members the caller
may read, and for each whether it may fill the member's cache. The OCI format does not use the engine's tiers or its merged-metadata cache (Q-OCI-160): it walks the plan itself and
calls the handler of a direct request on a request made for each member (`Request.Member`), so a member answers as it does when addressed and every decision it makes still names the
virtual repository as the addressed one.

| Request | Where | How |
|---|---|---|
| Manifest by tag | `virtualManifestGet` | `walk` over the local members, then the remote members, in member order; each through `handleManifestGet` (a remote through the remote request path) |
| Manifest or blob by digest | `virtualByDigest`, `digestSteps` | three passes: the local members; the caches of the remote members (`serveCached`, `Remote().Cached`, no upstream); the remote members the caller may fill |
| Tags list | `virtualTagsList` | each member's readable tags (`localMemberTags`, `remoteMemberTags`; of a remote member the caller may not fill, the stored tags `HeldTags` names, as `CachedVersions`), merged by `virtualAdapter.Merge`, read again on the virtual repository (`pageVisible`), paged |
| Referrers | `virtualReferrers` | each local member's page after `last`, each remote member's list (`remoteReferrerList`), deduplicated by digest, without Quader's attestation referrers where a member holds an older cosign tag of the digest (`withoutHidingAttestations`, `Store.AttestationReferrers`, R-SIG-054), read again on the virtual repository (`pageReferrers`) |
| Catalog | the registry root | not answered for a virtual repository (R-OCI-017) |

`walk` ([virtual_read.go](../../internal/formats/oci/virtual_read.go)) is the one rule for a miss and a failure (Q-OCI-162): a member that has not got the item, refuses the caller or may not be
filled is a miss; a member that cannot be asked, or whose object is lost, is remembered and is the answer when nothing serves; an error after the first byte ends the request. It puts
`Quader-Resolved-From` on the answer of the member that serves, when the status line goes out.

When every member said "not found", the answer is the format's own (`MANIFEST_UNKNOWN`, `BLOB_UNKNOWN`, `NAME_UNKNOWN` for the tags list and the referrers), passed through
`formats.VirtualPlan.Unknown` of the plan `members` returns: where a member of the built-in project `upstream` that is not switched on would have been asked and the caller would
read it, the message is the sentence that names it and its state (R-REPO-072, `docker pull` prints it after the code), the code and the status stay
([virtual.md](virtual.md#a-placeholder-in-the-engine); `TestR_REPO_072_APlaceholdersSentenceIsTheMessageOfTheRegistrysCode` in
[errors_test.go](../../internal/formats/oci/errors_test.go)).

**Writes.** The write routes serve the class virtual (ADR-180). A handler that writes starts with `writeRequest`: the request itself for a local repository, a request made for the deployment
target (`Request.WriteTarget`) for a virtual one. Decisions, the ownership rule, the package rows and the commit act on that request; the upload sessions are called with the addressed
request (`rq.Host.Uploads().Start(ctx, addr, target, name, 0)`), and every `Location` is built for the addressed one. A new write route must do the same. The DELETE handlers answer 405 for the class.

**The link step** ([virtual_write.go](../../internal/formats/oci/virtual_write.go) `linkFromMembers`) runs in `handleManifestPut` before the reference check when the addressed repository is
virtual: `Ingestor.Link` with the virtual repository as the source, by name, for each blob and manifest the target lacks; an index's child is read with `memberManifest` (a `GET` of the manifest
through the first two tiers into memory), parsed, and linked after its own blobs with the payload of a push by digest.

**Tests.** Unit: [virtual_test.go](../../internal/formats/oci/virtual_test.go) (the walk, the merge, the refusals of a write and a delete) and the merge cases of the conformance kit
([conformance_test.go](../../internal/formats/oci/conformance_test.go)). Application: [test/integration/ocivirtual](../../test/integration/ocivirtual): a virtual repository over `docker-local` and a remote repository on the stub, with registry tokens from the token service; the push is a chunked upload of every blob
and the manifest, as a client sends it. [mirror_test.go](../../test/integration/ocivirtual/mirror_test.go) sends the requests of a Docker Engine mirror on a host bound to the
virtual repository, and of containerd's and Podman's mirrors with a path (R-OCI-029); Podman itself pulls through one in `TestOCIVirtual` (H-3923). [env_test.go](../../test/integration/ocivirtual/env_test.go) builds the installation (two stubs whose `app:1` differ, claims, a virtual repository without
a deployment target); a writer holds `manage` unless the test says `plain`, because a first push of `app` is a shadowing decision (R-REPO-048), and `docker-local` does not auto-claim unless
the test asks (`autoClaim`). The security view is [oci-virtual.md](../security/oci-virtual.md).

## Configuration

| Key | Default | Rule |
|---|---|---|
| `oci.token_lifetime` | `300s` | 60 s to 3600 s (R-OCI-005); the token service never issues a token beyond the expiry of the Quader token that requested it |
| `oci.unreferenced_blob_grace` | `24h` | at least 1 m and above `storage.uploads.session_max_age` (R-OCI-019); `validateOCICoupling` in [oci.go](../../internal/config/oci.go) |
| `oci.untagged_manifest_retention` | `0s` | `0s` declares nothing and the administrator's setting applies (`PUT /api/v1/settings/oci`, 90 days until changed, kept in `system_state`); else a whole number of days, 24h to 87600h, read-only in the UI and the API (R-OCI-018); the repository's `oci.untaggedManifestRetentionDays` wins over both |
| `storage.uploads.max_size` | `150GiB` | the largest blob of a session, at most 10,000 parts of `part_size`; a chunk or a closing `PUT` whose `Content-Length` would cross it answers 413 `SIZE_INVALID` before its body, naming this key (R-STOR-117); `storage.upload.max_size` bounds the single-request `POST …?digest=` only |
| `storage.uploads.part_size`, `writer_lease`, `session_ttl`, `session_max_age`, `max_open_sessions` | `16MiB` (5MiB to 5GiB), `60s`, `4h`, `20h`, `100` | `max_open_sessions` is the cap per principal, an anonymous caller's address (Q-STOR-8790), and repository (429 at `Start`, Q-STOR-176); `writer_lease` stays below `session_ttl` and above the time a part takes (a part must be sendable at 32 MiB/s within three quarters of it); `session_max_age` must stay below `storage.orphans.multipart_max_age` (R-STOR-011) |
| `storage.uploads.max_staged_bytes` | `256GiB` | the bytes the live sessions of one principal stage across every repository; at or above it a start and a `PATCH` answer 429 `upload_staging_limit` (`TOOMANYREQUESTS`), a finalize never (R-STOR-011, Q-STOR-561); at least `storage.uploads.max_size` |

## Tests

| Test | What it pins |
|---|---|
| [service_test.go](../../internal/uploads/service_test.go) (`TestR_STOR_011_…`) | The state machine against a simulation of the tables ([memrows_test.go](../../internal/uploads/memrows_test.go)) and the in-memory store: three replicas, whole parts, every blob shape, 416, concurrent requests, the zombie writer, a cut finalize at each point, overlapping finalizes, the scope, the age, the size limit, a damaged tail, a drain |
| [uploads_test.go](../../internal/formathost/uploads_test.go) | The host's port: the decision before every call, the scope, the target of a virtual repository, the commit in the end-of-session transaction |
| [uploads_test.go](../../test/integration/uploads/uploads_test.go) (`make test-integration`) | The same acceptance criteria against PostgreSQL and the S3 store, with three replicas of their own: chunks through three replicas, 100 chunks making whole parts, concurrent requests, the zombie writer, the cut finalize, expiry by the collection run, the orphan sweep's staging step against the bucket (R-STOR-026) |
| `TestR_ARCH_010_Conformance` ([conformance_test.go](../../internal/formats/oci/conformance_test.go)) | The conformance kit over the format; every skip names its reason, and the kit refuses a skip the format contradicts |
| [format_test.go](../../internal/formats/oci/format_test.go) | The descriptor, the registry root in the catalog, the route matchers, `501` in the native shape, `WriteError` per row of R-OCI-008, `Inspect` on crafted manifests |
| [names_test.go](../../internal/formats/oci/names_test.go) | The grammars against the distribution specification's expressions over every string of a small alphabet, the layout, the `oci.mirror` schema |
| `TestR_ARCH_008_OciSettingsSchemaEqualsTheOpenAPIMember` | The JSON schema and `OciSettings` in `api/openapi.yaml` say the same |
| [authenticator_test.go](../../internal/proxy/authenticator_test.go), [handshake_test.go](../../test/integration/proxy/handshake_test.go) | The engine's side of R-OCI-021 and R-OCI-022 against the generic test upstream (no OCI knowledge): the handshake, the credential hosts, the token cache, the `HEAD` revalidation. Their names carry `R-REPO-033`, `R-REPO-027`, `R-REPO-054` and `R-ARCH-032`, the requirements the engine side builds; the `R-OCI-…` IDs are for the adapter that implements the handshake |
| [manifest_test.go](../../internal/formats/oci/manifest/manifest_test.go) | Valid documents written after the image specification's examples, ~70 refusals (duplicate and lookalike keys, digests, sizes, `data`, platforms), crafted bounds, the grammars against their expressions, the fuzz target |
| [handlers_manifest_test.go](../../internal/formats/oci/handlers_manifest_test.go) with the in-memory twin [twin_test.go](../../internal/formats/oci/twin_test.go) | Pulls, pushes, refusals, tag moves, concurrent pushes, the failed transaction, the first-version check, the view, through the kit's in-memory host |
| [copy_test.go](../../internal/formats/oci/copy_test.go) | The closure of a signed index and of an image with Quader's receipt, a remote's refusals (`oci_not_cached`), the target's rows, version, claim, `package.published` and tag history (R-OCI-059) |
| [store_test.go](../../test/integration/oci/store_test.go), [lists_test.go](../../test/integration/oci/lists_test.go) | The data port's statements against PostgreSQL, without a replica: rows, references, `FOR SHARE`, the annotation bound against the column, the view reads, 2,500 tags in pages, the referrers, the catalog page |
| [linker_test.go](../../internal/formats/oci/linker_test.go), [replay_test.go](../../test/integration/ocilocal/replay_test.go) | What the journal names and an image names, a replayed removal and a replayed tag (unit); `quader admin post-restore` on a copy of the database, every sequence of R-OCI-033 as a client sees it |
| [oci_upload_test.go](../../test/integration/files/oci_upload_test.go), [handlers_upload_test.go](../../internal/formats/oci/handlers_upload_test.go) | The upload protocol and the mount: see [Blob uploads and the mount](#blob-uploads-and-the-mount-r-oci-011-r-oci-012) |
| `TestR_OCI_02[1-5]_…` ([remote_test.go](../../internal/formats/oci/remote_test.go)) | The upstream request per kind and prefix, the four `Accept` types, the `HEAD` derived from the `GET`, schema 1 by type and by content, the announced digest against the bytes, the alias of a tag, the inspection of a manifest by digest, the token request (scope from the request, realm and service from the challenge, Basic is no handshake, a bad realm), the token document, the cut tags list, the tags list windows and the pass-through, referrers with the filter and 404 |
| `TestR_OCI_02[1-5]_…` ([test/integration/ociremote](../../test/integration/ociremote)) | Against the stack and the stub: the credential only to the realm of a credential host and the token only to the registry, a foreign realm refused, one challenged request per replica, tokens reused and not shared, one manifest `GET` per tag, `HEAD` revalidation and a moved tag, the digest of a fetched tag without a request, a wrong digest and its security event, a missing tag, a layer of two names fetched once and nothing sent to the CDN, tags list windows, referrers, `library/` |
| [test/integration/files/oci_fixture_test.go](../../test/integration/files/oci_fixture_test.go) | The seams for the OCI tests of the area `files` that stage what a replica cannot (a removal holding the package lock, the delete job's guard, a standing session): the real dispatcher, item store, hooks and S3 with the format mounted at `/api/oci/` through a wrapper. The protocol criteria that used to run here run over `/v2/` in `test/integration/oci` ([Q-OCI-214](../spec/formats/oci.md#q-oci-214--the-protocol-criteria-run-in-testintegrationoci-against-replicas-of-the-whole-application)) |
| [test/integration/oci](../../test/integration/oci) | The protocol criteria and the conformance suite: see [The protocol tests and the conformance suite](#the-protocol-tests-and-the-conformance-suite) |
| `TestR_OCI_015_…`, `TestR_OCI_016_…`, `TestR_OCI_018_…` and the setup tests ([handlers_lists_test.go](../../internal/formats/oci/handlers_lists_test.go), [handlers_delete_test.go](../../internal/formats/oci/handlers_delete_test.go), [hooks_remove_test.go](../../internal/formats/oci/hooks_remove_test.go), [setup_test.go](../../internal/formats/oci/setup_test.go), [setup_models_test.go](../../internal/formats/oci/setup_models_test.go)) | The lists, the deletion routes, the cascade and the refusals of the hook against an in-memory twin of the data port ([store_twin_test.go](../../internal/formats/oci/store_twin_test.go)), and the setup snippets |
| [test/integration/ocilocal](../../test/integration/ocilocal) | Against the stack: a raw delete of an index through a running replica (cascade, events, journal entries), the sweep (grace, sessions, the lock against a push, a manifest without its row, the job on a worker), the untagged-manifest retention and `GET`/`PUT /api/v1/settings/oci` ([untagged_test.go](../../test/integration/ocilocal/untagged_test.go)), the examination's leftovers at a discard (Q-CUR-140), the task `remote-cache-cleanup` (R-STOR-045). But for the replay's case, the state is what a push leaves (items committed through the item store, the rows by SQL), so the sweep and a raw delete can be staged exactly |
| [oci_test.go](../../test/integration/postgres/oci_test.go) | The tables, their export classes, the phases of the three migrations and the key grammar at the database (`make test-integration`) |
| [registrytoken/*_test.go](../../internal/auth/registrytoken) | `TestRegistryTokenForm` (round trip, every character flipped, expiry, another endpoint, another key, unknown key, malformed values, the scanner pattern), `TestRegistryTokenClaimsRules` (with the configured lifetime and the issue time ahead), `TestR_ARCH_021_RegistryTokenKeyRingRotation`, `TestScopeGrammar` (with the cache view), `TestChallenge` (with no base URL), `TestGrantAllows`, `TestTokenServiceMetrics`, `TestTheLogScrubberHidesARegistryToken` |
| [stage_registry_test.go](../../internal/auth/stage_registry_test.go) | The stage: a registry token below `/v2/` only, as `Bearer` only and not on an escaped path, refusals without a token lookup, a revoked Quader token, a claims mismatch (ID, owner, type), the endpoint's token types, bindings and `principal_disabled` (`TestR_EP_011_TheQuaderTokensRulesReachItsRegistryToken`), a forged token that counts nothing on the throttle (`TestR_AUTH_038_ARegistryTokenRefusedByItsMACCountsNothing`), anonymous registry tokens, no session cookie below `/v2/`, the challenge, `AuthenticateTokenRequest`, `Presented` never printing its secret (`TestR_AUTH_001_…`) |
| [api/registry/*_test.go](../../internal/api/registry) | The token service (`TestTokenService`, `TestTokenServiceForm`: `GET` and `POST` with containerd's content type, the grant of read and deploy, the lifetime cap, the Quader token that expires within the second, 400 in both shapes, the grant beyond 4 KiB, 405, the catalog, the cache view, a bound host; the `service` check; anonymous with and without anonymous requests; the event with its endpoint column and the metric; the request never printing its credential), `TestGrantIsTheCoarseCheck`, `TestActionOf`, the enforcement point through a whole handler with the real stage, signer, dispatcher and OCI routes (`TestTheEnforcementPointThroughTheWholeHandler` with `Walk`, the route table, the cache view, the own error code; `TestTheWalkCatchesAWrongMount`: a route left out, a matcher that resolves a push to the pull route, the version check off `/v2/`; `TestMountRefusesWhatItCannotEnforce`; `TestAlsoChecksTheMountsSourceActionByAction`); `TestTheRegistryMatchIsTheDispatchers` in [dispatch](../../internal/api/dispatch/registry_target_test.go) |
| [api/dispatch/registry_test.go](../../internal/api/dispatch/registry_test.go) | The registry handler with the real OCI format and fakes: the 404 `NAME_UNKNOWN` shapes (`TestAPathThatNamesNoReadableRepositoryIsNameUnknown`), the unclean path before the decision point, a core route served by its match only (the escaped spellings reach none), `TestTheRouteServedIsTheRouteMatched` (the label equals `RegistryTarget` for a list of requests), the bound host (`TestEndpointFactsBoundIsTheMatchsReading`: `Endpoint.Bound` comes from the match; `TestABoundHostIsTheDistributionAPIOfItsRepository`: a repository of another format or a missing one is no binding, a failed lookup), 405 for a class |
| [api/registry/root_test.go](../../internal/api/registry/root_test.go) | The version check per credential, the catalog's paging over repositories in byte order with fakes (`n`, `last`, bound, virtual, 501), `Enforcer.Scope`, `Register` |
| [httpserver/routecheck_test.go](../../internal/httpserver/routecheck_test.go) | `CheckRouteTable`'s probe (`/v%32/{rest...}`, host-only patterns), `HandleUncleaned` and `HandleRegistryUncleaned`, `CheckRouter`'s uncleaned prefixes and fallback |
| [test/integration/registry](../../test/integration/registry) | Against the stack with a full replica and a bound-host endpoint: the walk through the real handler on both endpoints, the version check, the 404 shapes (hidden and missing give the same bytes), the bound host, the catalog on the real decision point with a package-scoped token and a stand-in for the data port |
| [registrytoken_test.go](../../test/integration/identity/registrytoken_test.go) | Against the stack, two replicas with Valkey running and stopped (`TestRegistryTokensAgainstTheRealStores`): a token issued on one works on the other, a forged, tampered, expired or foreign token runs no statement (a tracer on the replica's pools counts the statements of the marked request, with a positive control), a revoked PAT stops its registry token within the bound; `TestAnonymousRegistryTokenAgainstTheRealStores` with and without `auth.anonymous` and after the switch is turned off; `TestR_ARCH_021_RegistryTokenKeyRingRotationAcrossReplicas` |
| [dedup_registry_test.go](../../internal/audit/dedup_registry_test.go) | `auth.registry_token.denied` collapses per address, endpoint, reason and credential |

The tests of the contract additions carry no `R-OCI-…` in their names. A test name carries a requirement ID only when the test proves a whole acceptance criterion of it
([Q-OCI-213](../spec/formats/oci.md#q-oci-213--a-test-name-carries-the-id-of-a-requirement-when-it-proves-a-whole-acceptance-criterion-of-it), finding F-88); a test of a mechanism names the
requirement in a comment that says which criteria the requirement has and where they are proven ("Mechanism of R-OCI-0nn, not a proof of its criteria: …"). R-OCI-014 and R-OCI-030
have criteria that run real clients, so no test of the integration tier carries those IDs; the end-to-end rows prove them. `go run ./internal/tools/coverage -check` reads the names.

## The protocol tests and the conformance suite

[test/integration/oci](../../test/integration/oci) holds the data port's tests ([store_test.go](../../test/integration/oci/store_test.go)) and, built on real listeners, the protocol criteria of
R-OCI-035. Why this area and not `ocilocal` or a new one: [Q-OCI-214](../spec/formats/oci.md#q-oci-214--the-protocol-criteria-run-in-testintegrationoci-against-replicas-of-the-whole-application).

| File | What it pins |
|---|---|
| [proto_env_test.go](../../test/integration/oci/proto_env_test.go) | `newProto`: one installation (PostgreSQL, Valkey with Sentinel, S3), the repositories `oci-local`, `oci-other`, `oci-secret`, `oci-owned` (ownership enforced) and the virtual `oci-virtual` (member and deployment target `oci-local`), a person per grant (`reader` read; `pusher` read and deploy; `deployonly`; `mover` with overwrite; `deleter`; `nobody`), N replicas started with `app.New`; `proto.do` sends a request to the replica the test names, `proto.next` is the scatter dispatcher; `registryToken` and `grantOf` read the token service and the grant a token carries. People a test needs are made in `protoOptions.setup`, before the replicas start (a policy created later is not in their caches) |
| [protocol_test.go](../../test/integration/oci/protocol_test.go), [paths_test.go](../../test/integration/oci/paths_test.go), [buildcache_test.go](../../test/integration/oci/buildcache_test.go), [foreign_test.go](../../test/integration/oci/foreign_test.go) | `TestProtocol`: one subtest per criterion, named with the requirement it proves (`R-OCI-011_a_chunked_upload_over_three_replicas_and_the_416_form`): names, tags and digests that are none; the version check and the paths that reach no core route; the token service, the direct credential, the pull-only token on an upload; overwrite and delete; one object for a tag and its manifest; pull headers and the Docker media type; ranges; the three-chunk upload over three replicas; the mount by the source's grant; push refusals, artifacts and concurrent tags; an index and its platforms; a push by digest; a tag push against a digest push; tags paging; concurrent referrers with the filter; the catalog; the delete of an index; crafted manifests with the heap sampled; a withheld manifest; BuildKit's two cache forms; a layer with `urls` that must be uploaded, a foreign layer refused at the push and a stored one at the pull, and no URL requested; the path patterns on the protocol routes |
| [actionmap_test.go](../../test/integration/oci/actionmap_test.go) | `TestR_AUTHZ_007_OCIActionMap`: the rows of the OCI table of R-AUTHZ-007 that need the token service, an upload session or a second repository (the version check, the catalog, a session that belongs to its starter, the mount, the moved tag's `overwrite`, ownership); the pull, the manifest push, the delete of a tag, a manifest and a blob and the upload session's routes are check 13 of the kit |
| [valkey_test.go](../../test/integration/oci/valkey_test.go) | `TestRegistryWorksWithValkeyStopped`: token service, chunked and monolithic push, pulls, tags list and catalog through a local and a virtual repository on three replicas whose Sentinel answers nothing. "Stopped" is configuration (`testenv.StackOptions.Valkey` false), so the stack's Valkey is not touched and no failover lock is needed |
| [conformance_run_test.go](../../test/integration/oci/conformance_run_test.go) | `TestOCIConformance` (build tag `ociconformance`): runs the compiled suite twice, reads the JUnit, fails on a failed or an undocumented skipped specification |

The conformance suite is run by `make oci-conformance` ([build-and-test.md](build-and-test.md#targets)):

1. `oci-conformance-build` resolves `OCI_CONFORMANCE_TAG` (the pin, `v1.1.1`) to its commit with `git ls-remote`, downloads
   `github.com/opencontainers/distribution-spec/conformance` at that commit into `.out/oci-conformance/mod` (a module cache of its own) and compiles its test package with the repository's Go
   (`GOTOOLCHAIN=local`) to `.out/oci-conformance/conformance.test` ([Q-OCI-210](../spec/formats/oci.md#q-oci-210--the-conformance-suite-is-fetched-at-the-commit-its-tag-points-at)).
2. `TestOCIConformance` starts one replica whose base URL and listen address are one loopback address (the suite follows the token realm), creates the person `conformance` (read, deploy,
   overwrite and delete on the three repositories) and runs the binary with the variables of R-OCI-035 in `.out/oci-conformance/local` (namespace `it/oci-local/conformance`) and `.out/oci-conformance/virtual`
   (`it/oci-virtual/conformance`). Each directory holds `junit.xml`, `report.html` and `output.txt`.
3. The virtual run switches content management off: a delete through a virtual repository is refused by design ([Q-OCI-211](../spec/formats/oci.md#q-oci-211--the-conformance-suite-runs-all-four-categories-through-the-local-address-and-pull-push-and-discovery-through-the-virtual-address),
   gap [H-755](../security/oci-virtual.md#what-this-does-not-cover)). The skips the runner accepts are the ones that decision lists, nothing else.

CI runs it in shard c of the `integration` job after `make test-integration` and uploads the reports as the artifact `oci-conformance-junit`. The first run found that the challenge of a mount did not
name the source ([Q-OCI-212](../spec/formats/oci.md#q-oci-212--the-challenge-of-a-mount-names-the-sources-pull-as-well-as-the-targets-push)); to run one specification or a category while working, set the
`OCI_TEST_*` variables by hand and run `.out/oci-conformance/conformance.test` against a replica of your own.

## The counting stub registry

[test/ocistub](../../test/ocistub) is the upstream of the OCI tests (R-OCI-035): the remote and virtual criteria of R-OCI-021 to R-OCI-025, the
mirror criteria of [Mirror discovery](../spec/formats/oci.md#mirror-discovery) and the e2e sets read what it counted. Like the npm and NuGet stubs it
is a Go package (used in-process), a container and a pod of the dev cluster, all the same code; it reaches no network and answers TLS only. The
image set is generated in code (no recorded response of a public registry), with no clock and no random source, so two starts, and two builds of the
set, produce the same digests (`TestCorpusIsDeterministic`; `TestCorpusPinnedDigests` pins three of them, and the change that
moves the generator on purpose updates the pins). It serves reads only: a write answers 405 `UNSUPPORTED`.

| File | Responsibility |
|---|---|
| [stub.go](../../test/ocistub/stub.go) | `Config`, `Server`: state under one mutex (counters, mode, a copy of the corpus), the three hosts (`derive`), `MoveTag`, `SetTag`, `DeleteTag`, `RevokeTokens`, `Image`, `SetMode`, `Reset`, `ResetAll` |
| [serve.go](../../test/ocistub/serve.go) | the request path: count, host check, gate, authorize, dispatch; tags and catalog pages, manifests (`negotiate` applies the `Accept` rules of distribution), blobs and their redirect, the CDN, referrers |
| [auth.go](../../test/ocistub/auth.go) | the challenge, the realm (`/token`), the signed token (scopes, expiry, revocation epoch), the check of the registry |
| [corpus.go](../../test/ocistub/corpus.go) | the image set (`Default`): layers, configurations, manifests, indexes, attestation manifests, referrers; `recipe`, which a moved tag regenerates |
| [info.go](../../test/ocistub/info.go) | `ImageInfo`: a manifest with the manifests and blobs below it, for a test that needs the digests |
| [route.go](../../test/ocistub/route.go) | path to kind, repository name and reference (the name has slashes: the operation is read from the end) |
| [mode.go](../../test/ocistub/mode.go) | the switches (`Mode`) and their classes |
| [throttle.go](../../test/ocistub/throttle.go) | the throttling modes of R-REPO-059 with Docker Hub's answer |
| [counts.go](../../test/ocistub/counts.go) | the counters and their readers |
| [control.go](../../test/ocistub/control.go) | the control API below `/-/stub/` |
| [inflight.go](../../test/ocistub/inflight.go) | the requests being served at once and their maximum since the last reset (R-REPO-055) |
| [tls.go](../../test/ocistub/tls.go) | `Start` (TLS or nothing), a throwaway CA, a certificate reloaded when its files change |
| [cmd/ocistub](../../test/ocistub/cmd/ocistub), [Containerfile](../../test/ocistub/Containerfile) | the binary (`-listen`, `-tls-cert`, `-tls-key` or `-self-signed`, `-public-url`, `-realm-url`, `-cdn-url`, `-control-token-file`, `-service`, `-page-size`) and the image (`make oci-stub-image`) |

### The three hosts

A large public registry spreads one pull over three hosts, and the rules of R-OCI-021 and R-OCI-023 (the realm host, `extraHosts`, credentials that
never go to a redirect target) are about the differences between them. The stub keeps the three apart by the `Host` header and answers 404 to a path on
the wrong one:

| Host | Serves | Reached as |
|---|---|---|
| registry | `/v2/…` | `Config.PublicURL` / `-public-url`, in the cluster `ocistub.<ns>.svc` |
| realm | `/token` | `Config.RealmURL` / `-realm-url`, in the cluster `ocistub-auth.<ns>.svc` |
| blob CDN | `/cdn/<digest>?repo=&sig=` | `Config.CDNURL` / `-cdn-url`, in the cluster `ocistub-cdn.<ns>.svc` |

Without the URLs a request under a loopback name (`127.0.0.1`, `localhost`, `::1` or `*.localhost`) gets the registry `registry.localhost`, the realm
`auth.localhost` and the CDN `cdn.localhost` on the same port (`LoopbackRegistryHost`, `LoopbackRealmHost`, `LoopbackCDNHost`): three names for one
listener, which is how a Go test runs three hosts. The choice follows what Quader can name and reach: the `extraHosts` grammar of a remote
(`^[a-z0-9*?.\-_]{1,253}$`) cannot name an IPv6 literal such as `[::1]`, `127.0.0.2` needs an alias on macOS, and `*.localhost` names are not resolved by Go itself (it hands them to the system resolver only when `nsswitch.conf` lists `myhostname`;
otherwise it sends a DNS query, which a public resolver answers `no such host`). So the names are never resolved: `Running.DialOverride()` maps
`registry.localhost:<port>`, `auth.localhost:<port>` and `cdn.localhost:<port>` (port 443 when a configured URL has none) to the listener, for
Quader's seam `app.Options.DialOverride` (`outbound.WithDialOverride`), and `Running.DialContext` is the `DialContext` of a test's `http.Transport`.
The TLS server name, the `Host` header and the host rules stay the names. A client that dials the listener
under `127.0.0.1` has the wrong `Host` for the API and gets 404. The test certificate is `NewSelfSigned(LoopbackHosts...)`. Any other `Host` is
used for all three. A blob `GET` or `HEAD` on the registry answers `307` with a signed CDN URL (HMAC over repository and digest), as distribution
does with a storage driver that redirects (the S3 driver presigns `HEAD` too); `Mode.HeadDirect` lets the registry answer the `HEAD` itself and
`Mode.BlobsDirect` serves both from the registry. The CDN never asks for a token, as a signed URL does not, and the counters record the
credential scheme every request carried, so "the CDN host recorded no `Authorization`" is `AuthSchemes(host)` of the CDN host equal to `["none"]`;
the CDN also refuses a request that has one with 400, as an object store does for a signed URL (`Mode.CDNAcceptAuth` lets it through).

### What it serves

| Resource | Notes |
|---|---|
| `GET /v2/` | `{}` with `Docker-Distribution-API-Version`, behind the challenge |
| manifests by tag and by digest, `HEAD` too | `Content-Type` is the stored media type, `Docker-Content-Digest` and a strong `ETag` carry the digest, `If-None-Match` gives 304. The `Accept` rules are those of distribution v3.1.1 (`registry/handlers/manifests.go`): all `Accept` lines are read, split at commas and parsed with `mime.ParseMediaType`; there is no wildcard. An OCI manifest or index is served only to a client that lists its type, else 404 `MANIFEST_UNKNOWN` (so a request with no `Accept` header gets neither); a Docker manifest list requested **by tag** and not accepted is replaced by its `linux/amd64` manifest, and that needs the schema 2 type, else 400 `MANIFEST_INVALID`; nothing is rewritten by digest; a Docker schema 2 manifest is served to everyone |
| blobs | only those the repository holds (a layer shared by two repositories is held by both); `Range` works |
| `GET /v2/<name>/tags/list` | sorted by bytes, `n` and `last`, `Link: <…>; rel="next"` (relative, as distribution writes it). Every page is capped to `Config.PageSize` (default 700) whatever `n` a client asks, so `bulk/tags` comes in four pages: 700, 700, 700, 400; `n=0` is an empty list; a bad `n` is 400 `PAGINATION_NUMBER_INVALID` |
| `GET /v2/_catalog` | only with `Mode.Catalog` (404 otherwise, as distribution does when its catalog is disabled); the same paging; its scope is `registry:catalog:*` |
| `GET /v2/<name>/referrers/<digest>` | only with `Mode.Referrers` (404 otherwise); an image index of the referrers with `artifactType` and annotations, `?artifactType=` filters and sets `OCI-Filters-Applied`; a digest with no referrers is an empty index. The tag schema fallback (`sha256-<hex>`) is always there for `acme/signed:1.0` and answers the same bytes |

The set (`Default`; see the comment there for the exact shapes):

| Repository | Tags | Shape |
|---|---|---|
| `library/busybox` | `latest`, `1.36`; `1.35` | Docker manifest list (`linux/amd64`, `linux/arm64/v8`); Docker manifest, `linux/amd64` |
| `library/alpine` | `3`, `3.20`, `latest`; `3.19` | OCI index of both platforms and an attestation manifest of each (BuildKit's shape: platform `unknown/unknown`, `vnd.docker.reference.type: attestation-manifest`, `vnd.docker.reference.digest` naming the child, one `application/vnd.in-toto+json` layer); OCI manifest |
| `library/nginx` | `1`, `1.27`, `latest` | Docker manifest list |
| `acme/a` | `1.0`, `1.1`, `1.2`, `2.0`, `latest` | OCI manifests, five distinct images (the tags of the mirror criteria) |
| `acme/b` | `1.0`, `latest` | OCI indexes with both platforms and two attestation manifests (the `platforms` criterion) |
| `other/c` | `1.0` | OCI manifest (the repository a mirror with `acme/*` must never ask for) |
| `app`, `library/app` | `1` | one OCI image under both names: `app:1` as a local repository holds it and `library/app:1` as a Docker Hub mode remote asks for it (R-OCI-025, R-OCI-027) |
| `acme/tool` | `1` | OCI manifest that only the stub has (the claim criterion of R-OCI-027) |
| `acme/signed` | `1.0`, `sha256-<hex of 1.0>` | OCI manifest with a signature and an SBOM as referrers |
| `bulk/tags` | `latest`, `t0001` to `t2499` | 2,500 tags on ten images |

The arm64 platform of every index is `linux/arm64/v8`, as Docker Hub writes it; a criterion that filters on `linux/arm64` meets the variant.

Layers are real gzip-compressed tar archives (stored, not deflated, so the bytes do not depend on the compressor of a Go release) and each
configuration's `diff_ids` are the digests of the uncompressed tars, so `docker`, `podman` and `containerd` can pull and unpack them. They do not run: a layer holds one data file and no `/bin/sh`. Every image of a platform
shares one base layer (8 KiB of content, 9,753 bytes as a layer) and has a layer of its own (4 KiB of content, 5,657 bytes); a single-platform image is about 16 KiB with its configuration and manifest, so a `maxBytes` of a few KiB is below it. A moved tag (`MoveTag`) is a new revision of the same image
(other layers, so other digests); the earlier manifest stays and is served by its digest, as in a registry.

### The handshake

`Mode.Auth` is `anonymous` (the default), `basic` or `none`. In the first two every `/v2/` request without a valid token is answered 401 with
`WWW-Authenticate: Bearer realm="<realm>/token",service="<service>",scope="repository:<name>:pull"` (no scope for `/v2/`, `registry:catalog:*` for
the catalog; `error="invalid_token"` or `"insufficient_scope"` when a token was sent). The realm issues a signed token to a client with no
credentials in `anonymous`, requires `Config.Username`/`Config.Password` (defaults `hub-user`/`hub-pass`) as Basic in `basic`, and in both refuses wrong
credentials with 401. It grants only the `pull` action whatever is asked, drops the scopes of `Mode.PrivateRepos` for a client with no credentials (a
token without access, as Docker Hub issues), and answers a request for another `service` 400. The token carries the scopes, the expiry (`expires_in`,
`Mode.TokenTTLSeconds`, default 300; `Mode.TokenOmitExpiry` leaves it out) and the revocation epoch; `RevokeTokens` makes every token issued so far
invalid and `Mode.StaticToken` is a bearer token accepted for everything with no handshake (`authMode: bearer`).

### Counting

Every request except the control API is counted by method, `Host`, path as sent, query, conditionality and credential scheme (never the credential),
with the repository and reference it addressed (for the CDN, the repository the signed URL names) and the number of answers by status. A request a
switch refuses is counted too; one the stub cut counts under status `0`. The readers on `Counts`:

| Reader | Use |
|---|---|
| `ManifestGets(name, ref)`, `ManifestHeads(name, ref)` | "one `GET` of the tag manifest", "one `HEAD` and no `GET`" (R-OCI-022); an empty `ref` sums the references. A request answered with a 401 challenge is not counted (the handshake sends a request twice), so a correct client has one; `OfKind` and `WithStatus` give the raw numbers |
| `ManifestEntries(name, ref, method)` | the counter entries with the `Accept` media types (`Entry.Accept`, sorted, no `q`) each request carried: the proof of which types a client asked for |
| `BlobFetches(digest)` | `GET` requests for a blob that delivered bytes (200 or 206), on the registry or the CDN host; the redirect is no fetch ("each layer once", R-OCI-023). A request Quader cut after the answer began counts too, so a test that wants "once" beside a client that probes turns `downloadOnProbe` off (Q-OCI-361) |
| `BlobRequests(name, digest, method)`, `CDNRequests(digest)` | the requests of one host kind |
| `TokenRequests(scheme)` | requests the realm saw, by credential scheme ("the realm records `Basic`", "a second pull sends no token request") |
| `AuthSchemes(host)`, `OnHost(host)`, `Hosts()` | which credential schemes reached which host |
| `TagLists(name)`, `Catalogs()`, `ReferrersRequests(name)`, `RepositoryRequests(name)`, `OfKind(kind, method)`, `Requests(method, path)`, `WithStatus(code)` | the rest |
| `Violations(maxManifests, maxBlobs)` | no manifest `GET` more than `maxManifests` times per repository and reference, no blob fetched more than `maxBlobs` times |

### Switches

`Mode` replaces the previous mode as a whole (`{}` clears it). A "class" is one of `base`, `catalog`, `tags`,
`manifest`, `blob` (registry host), `referrers`, `token`, `cdn`, `other` and, in the delay and failure maps, `all` (added to the class's own). Entries
of `wrong_digest` and `wrong_blob` are `name` (all of the repository), `name:tag` or `name@sha256:…`.

| Field | Effect |
|---|---|
| `down` | `503`, `reset` (connection cut) or `hang` (held until the client gives up, at most two minutes), on all three hosts. Stopping the listener itself is `Running.Close` |
| `delay_ms` | by class: `{"manifest": 2000}` |
| `fail_status` | by class, a 5xx status instead of the content: `{"blob": 502}` |
| `auth`, `private_repos`, `static_token`, `token_ttl_seconds`, `token_omit_expiry` | the handshake, above |
| `refuse_token` | the realm answers this status (400 to 599) instead of a token |
| `blobs_direct`, `head_direct`, `cdn_accept_auth` | blobs from the registry host; only the `HEAD` from the registry host; the CDN serves a request that has credentials (it refuses one by default) |
| `catalog`, `referrers` | the two optional endpoints (off by default) |
| `not_found` | repositories that answer 404 `NAME_UNKNOWN` |
| `wrong_digest` | manifests whose bytes are not the bytes of their `Docker-Content-Digest` (the stub appends a newline) |
| `wrong_blob` | blobs whose bytes are not the bytes of their digest, on the registry and the CDN |

The throttle is a switch of its own (`SetThrottle`, `/-/stub/throttle`), the one of the other stubs from [test/stubkit](../../test/stubkit/throttle.go): the modes `429` and `429-date` (with
`Retry-After`), `503`, `503-slowdown` (the S3 body, no `Retry-After`), `403-quota` and `429-quota` (`X-RateLimit-Remaining: 0`), each for the n-th request
(`nth`, with `count` in a row or `for_ms` from it) or for a period (`for_ms`) counted from the moment it is set, and a delay. Two additions: `429-hub` answers as Docker Hub
does (R-OCI-025: `RateLimit-Limit: 100;w=21600`, `RateLimit-Remaining: 0;w=21600`, `TOOMANYREQUESTS`, no `Retry-After`), (it never throttles or counts a `HEAD`, as Docker Hub counts `GET`) and `class` narrows the throttle
to one class, so that `{"mode": "429-hub", "class": "manifest"}` throttles manifests only and counts only them.

### Control API

Below `/-/stub/` on any host, with `Authorization: Bearer <token>` (`Config.ControlToken`; without it the API does not exist). It is not counted.

| Request | Effect |
|---|---|
| `GET counts`, `GET inflight` | the counters (`Counts` as JSON); the requests open now and the most open at once since the last reset |
| `POST reset[?all=true]` | zero the counters; with `all` also the mode, the throttle, the revocation and the changes to the set |
| `GET`/`POST mode`, `GET`/`POST throttle` | the switches (a body that names an unknown field is 400) |
| `GET repositories`, `GET tags?name=`, `GET image?name=&reference=` | the set as it is now: names, tags with digests, and a manifest with the manifests and blobs below it (`ImageInfo`), so that an e2e test can name the digests a pull must have fetched |
| `POST move-tag` `{"name","tag"}` | the tag points at a new revision of its image; answers `{"digest"}` |
| `POST set-tag` `{"name","tag","digest"}`, `POST delete-tag` `{"name","tag"}` | point a tag at a manifest the repository holds (to move it back); remove a tag, the manifest stays |
| `POST revoke-tokens` | every token issued so far is invalid; the next request is challenged again |

The same operations are Go methods for in-process tests (`Counts`, `SetMode`, `SetThrottle`, `MoveTag`, `SetTag`, `DeleteTag`, `RevokeTokens`, `Image`,
`Digest`, `Tags`, `Repositories`, `Inflight`). An in-process test starts it like this:

```go
stub, _ := ocistub.New(ocistub.Config{})
ss, _ := ocistub.NewSelfSigned(ocistub.LoopbackHosts...)
run, _ := stub.Start("127.0.0.1:0", ss.ServerConfig())
defer run.Close()
// run.URL (https://registry.localhost:<port>), run.RealmURL (auth.localhost), run.CDNURL (cdn.localhost); ss.CAPEM is the CA to trust
```

### In the cluster

[deploy/dev/ocistub.yaml](../../deploy/dev/ocistub.yaml): the Services `ocistub` (registry), `ocistub-auth` (realm) and `ocistub-cdn` (blob CDN) on 443
in front of one pod (the counters are in memory), a certificate of the dev CA for the three names, the control token in Secret `quader-ocistub` (key
`control-token`), TCP probes (an HTTP probe would be counted). The remote repository under test names `ocistub-auth.<ns>.svc` in `extraHosts` (with
`sendCredentials` when it pulls with credentials) and `ocistub-cdn.<ns>.svc` without. `make oci-stub-image` builds the image;
`deploy/dev/e2e.sh` builds it, loads it into kind and applies the
manifest when `QUADER_E2E_OCISTUB=1` is set, as the sets `oci`, `oci-closing` and `oci-long` do.

### Not covered by the stub

It serves no writes (no push, no `DELETE`), no schema 1 manifest, no manifest under the other type of its family, and
no pull quota that counts (Docker Hub's quota answer is the throttle `429-hub`); it keeps no per-client accounting. The signed CDN URL has no
expiry. Whether a client asks the realm for the scope of the repository it is about to read is checked only through the result: a token that does not
cover the repository is answered 401 `insufficient_scope`. The stub is not a conformance reference: the conformance suite of R-OCI-035 runs against
Quader, not against the stub.

## Signatures on the wire (signatures.md R-SIG-023 to R-SIG-027)

What OCI does with the signatures package 1's detector names ([signatures.go](../../internal/formats/oci/signatures.go)); the store and
the job are [signatures.md](signatures.md)'s.

| What | Where |
|---|---|
| A new tag, and the first manifest of a name pushed by its digest, write `package.published` with the guards of the name's first version (`audit.PublishGuards`) and, when it shadows a remote member's name, `repository.remote_package_shadowed` (R-REPO-048, Q-REPO-431) | [hooks.go](../../internal/formats/oci/hooks.go) `recordPublished`, [published.go](../../internal/formatdata/oci/published.go) |
| An attachment tag (`sha256-<hex>`, `.sig`, `.att`, `.sbom`) is no version and no version of a mirror's plan | [hooks.go](../../internal/formats/oci/hooks.go) `commitTagItem`, [mirror_tags.go](../../internal/formats/oci/mirror_tags.go) `selectTags` |
| An attachment tag moves with `deploy` when the new manifest keeps every layer or entry, each equal in every field, in order (cosign's second signature, R-OCI-055) | [handlers_manifest.go](../../internal/formats/oci/handlers_manifest.go) `moveDecision`, [manifest/extends.go](../../internal/formats/oci/manifest/extends.go) `Extends` |
| A remote lists no attachment tag, also once a client fetched it or in a mirror, and the upstream catalogue offers none (Q-OCI-268): the view `oci_remote_tags` and the statements that restate its rules check the grammar per entry | migration [00122](../../internal/meta/postgres/migrations/00122_oci_attachment_tags_unlisted.sql), [package_view.sql](../../internal/meta/postgres/queries/package_view.sql), [upstream_catalogue.sql](../../internal/meta/postgres/queries/upstream_catalogue.sql), [catalogue.go](../../internal/formats/oci/catalogue.go) `Package`, `hubTags`, `quayTags` |
| The removal of a local manifest takes its attachment tags and the manifests they point at unless another tag or a kept manifest names them (R-SIG-025); `Store.TagTargets` reads a tag's manifest from the items or a remote's tag document | [hooks_remove.go](../../internal/formats/oci/hooks_remove.go) `attachmentsOf`, `heldElsewhere`; [store_signatures.go](../../internal/formatdata/oci/store_signatures.go) |
| The removal of a remote's manifest item takes the alias items of its referrers and of its attachment tags' manifests (Q-SIG-101) | [hooks_remove.go](../../internal/formats/oci/hooks_remove.go) `cachedAttachments` |
| The background fetch of a remote image's signatures: referrers, `HEAD` of `.sig` and `.att`, the referrers tag only without the API, at most four manifests and their layers, a Helm chart's provenance layer; what it stores queues no fetch (`storesSignatures`) until a client asks for it by its digest (`readDigestBeforeServe`) (R-SIG-026, Q-SIG-98, R-OCI-060) | [signatures_fetch.go](../../internal/formats/oci/signatures_fetch.go) `fetchImageSignatures`, `FetchSignatures` |
| A fill of a tag's manifest, and of a manifest by digest that no stored index lists, queues the fetch through the data port; a client's revalidated tag queues a refresh (Q-SIG-100) | [remote.go](../../internal/formats/oci/remote.go) `OnFill`, `remoteCommit`; [remote_handlers.go](../../internal/formats/oci/remote_handlers.go) `refreshSignatures` |
| The mirror's plan runs the same fetch for every kept tag (Q-SIG-99) | [mirror_plan.go](../../internal/formats/oci/mirror_plan.go) `tagItems` |
| The fetch and a client store a signature manifest before its layer: the commit of a blob names the manifests of its name that name it (`formats.SignatureCarriers`, one read of `ReferencedBy`), whose checks that found the layer missing are due again (Q-SIG-474) | [signatures.go](../../internal/formats/oci/signatures.go) `Carriers` |
| A referrers tag names each listed manifest unread, by its descriptor's artifact type (a Notation referrer `notation-jws`, a DSSE attestation `unknown`), before the fetch stores it: the job defers the check until the manifest's commit makes it due (Q-SIG-496), and that commit renames the object by its layer (`cosign-legacy`, `notation-cose`), which the store checks anew (Q-SIG-497); the stub's `PutReferrer` serves such a tag without the referrers API | [signatures.go](../../internal/formats/oci/signatures.go) `referrersTagCandidates`, `descriptorKind`; [artifact.go](../../test/ocistub/artifact.go) `PutReferrer` |
| BuildKit's attestation entries stand under `attestations` of the version's data, not under `platforms` (R-SIG-024) | [view.go](../../internal/formats/oci/view.go) `tagMetadata` |
| The image scanning selects what the format recorded as an image, never an attachment (Q-SIG-104, revised), and a manifest that only calls itself a model, a chart or an SBOM as the image it holds; the kind shown reads the same column first (`artifactKind`, Q-OCI-364, Q-OCI-2590); a config leaves a manifest out by its bytes (Q-OCI-5740) | [signatures_gate.go](../../internal/formats/oci/signatures_gate.go) `IsImage`; [vuln_image.sql](../../internal/meta/postgres/queries/vuln_image.sql) `VulnImageDiscover` |

The kit's OCI signature cases set `RemoveSubject`: the DELETE of the image takes each of them. Tests: unit
[signatures_fetch_test.go](../../internal/formats/oci/signatures_fetch_test.go), [signatures_follow_test.go](../../internal/formats/oci/signatures_follow_test.go);
integration `ocilocal` [signatures_test.go](../../test/integration/ocilocal/signatures_test.go), `ociremote`
[signatures_test.go](../../test/integration/ociremote/signatures_test.go) (a worker replica runs the job) and `ocivirtual`
[signatures_test.go](../../test/integration/ocivirtual/signatures_test.go) (R-SIG-027: a signature `cosign sign` leaves in the local member
of an image the remote member serves, in the referrers' union, the version's entry, its gate and a pull's, for a caller who reads that
member and for one who does not).

## An image's facts (R-OCI-039 to R-OCI-041)

An image manifest's row keeps its config and layers in the manifest's order (`oci_manifests.blobs`), the digest of an image's
configuration (`config_digest`) and what the reader read of it (`config_facts`, migration 00133). A push reads the config from the
repository before it commits (`pushed.config`, written by `manifestInput`); a remote's fill writes the row with the configuration unread,
and the commit of the config blob, whatever stores it (a fill, a mirror's download, a download ahead, a mount), queues the data port's
job `oci-describe` for the manifests that wait for it (`OnCommit` → `QueueBlobReads`, one read each of the partial indexes
`oci_manifests_config_unread`, `oci_manifests_chart_unread`, `oci_manifests_cache_config_unread` and `oci_manifests_layers_unread`); `PutManifest` queues it for a manifest whose config is stored already. The job
([describe.go](../../internal/formatdata/oci/describe.go)) reads the repository's own item of the config (`manifest.ReadStoredConfig`,
`OCIPutConfigFacts`); `readsConfig` decides whether one is left. The task `describe` queues it for every manifest left (`QueueUndescribed`, `OCIUndescribedManifests`, by the id of the
manifest's item). `OCIPutManifest` takes a configuration another row of the name read already, and a row recorded again keeps what it holds
and takes a configuration's facts it lacks. A configuration not read shows `not-read` while its blob is stored and `not-stored` while it is not
(`ManifestFacts.ConfigStored`).

The same job ends the wait of a build cache whose manifest came before its config (`cache_config_unread`, `describeCacheConfig`,
`OCIPutCacheConfigRead`): it reads the names of the config's top level (`manifest.ReadStoredCacheConfig`), clears the mark and sets `image`
false when they name no root filesystem. The flag never goes the other way (R-OCI-053, Q-OCI-5740).

And it settles a manifest of a signature's media types under an image's config (`layers_unread`, `describeLayers`, `OCISettleLayers`) whose
layers came without a client's request: [signatures.md](signatures.md#an-attachment-under-an-images-config-r-sig-063) has the whole road.
The job reads a layer's first 512 bytes by a ranged read.

A Helm chart's README and values take the same road (Q-OCI-348): `chart_layer` names the content layer, `chart_files` holds
`chartarchive.Docs` as JSON. The push reads the layer the repository holds (`pushed.chart`, `readStoredChart`), the job reads one stored
later (`describeChart`, `OCIPutChartFiles`; `readsChart` decides), `OCIPutManifest` takes the text over from a row of the name with the same
layer, and `CopyManifests` carries it and queues the job for a copy its source had not read (`OCIUnreadAmong`). The view never opens the
layer; a row not read shows neither, until the task `describe` reads it (Q-OCI-349).

The view reads the facts with `TagFacts`: for a list's summary the description of the tag's manifest and of its first platform (4,096 characters, cut in the statement), and with
`full` every annotation, the blobs and the configurations for the version's page (`formats.ViewFacts`), of what the repository holds of the
first `maxPlatforms` children, the ones `TagViews` lists (Q-OCI-86080). The full read asks `OCITagFactsBytes` first and charges the
request's memory with it (`workmem.Hold`); `TagViews` charges `childCost` for each child it is about to list, from the counts of
`OCITagViews`. Both hold the difference where the read brought more. The members `configs` and `labeled` are content of the config blobs (`ContentMetadata`,
`ContentPaths`): `Service.Version` drops them unless `authz.PathReader.MayReadPath` allows the read of every config blob's path. The
security view is [oci-image-facts.md](../security/oci-image-facts.md).

## Who depends on a Helm chart (R-API-086)

A chart's dependency at an `oci://` address of this installation is a row of `package_dependencies` under the image name it leads to
(Q-OCI-13060). `Store.PutDependencies` of [dependencies.go](../../internal/formatdata/oci/dependencies.go) writes the rows of the versions
that hold a manifest, from `config_facts`; every caller holds the lock of the package's row:

| Caller | Why there |
|---|---|
| `settleTag` ([hooks.go](../../internal/formats/oci/hooks.go)) | Every tag that is a version, also an image's: a moved tag loses the rows of the chart it held |
| `putManifest`, for a chart's config | A push by tag records its manifest after the tag's item |
| `OnItemsCopied` ([copy.go](../../internal/formats/oci/copy.go)) | The target's tag, a new one or one the copy moved |
| `describeConfig` ([describe.go](../../internal/formatdata/oci/describe.go)) | The configuration came after the manifest; it locks the package's row first, so that no tag given meanwhile is missed |
| `dependents.Fill`, the task `describe` | Versions without a mark: a restore's replay has no `Options.Registry` and writes nothing |

`Registry` tells a host of the installation and the repository `host_roots` binds it to (`App.ociRegistry` of
[wire_endpoints.go](../../internal/app/wire_endpoints.go), over every endpoint of the configuration). `RangeHolds`
([dependencies.go](../../internal/formats/oci/dependencies.go)) reads a dependency's version against a tag; the kit's `Ranges` hold what
Helm 4.3.3 did.

## A Helm chart's images and provenance (R-OCI-060)

| What | Where |
|---|---|
| The images: the annotation `artifacthub.io/images` of the chart's facts, read by `chartarchive.ImagesOf` into the member `images` (`list`, `omitted`, `invalid`), content of the config blob; a cut annotation keeps its whole entries and counts one more as omitted | [view_facts.go](../../internal/formats/oci/view_facts.go) `chartImagesOf` |
| The provenance layer: a candidate of role `publisher`, subject the chart's manifest, signed content `provenance:sha256:<chart layer>` | [chart_provenance.go](../../internal/formats/oci/chart_provenance.go) `chartProvenanceCandidates` |
| The binding: the signed text names the chart layer's SHA-256, else `invalid`, `digest_mismatch` (Q-SIG-473) | [content.go](../../internal/signatures/scheme/openpgp/content.go) `provenanceText` |
| A remote's layer: the background fetch and a mirror's plan store each provenance layer of at most 64 KiB, read from the stored manifest (the plan's own document) | [signatures_fetch.go](../../internal/formats/oci/signatures_fetch.go) `fetchChartProvenance` |
| Before the read: a layer not stored is a check that could not run, which the job tells from the due row's `ObjectStored` before the scheme reads (Q-SIG-496); one above 64 KiB `malformed`, `limits_exceeded`; the layer's commit makes the row due (`BlobArrived`, Q-OCI-335) | [job.go](../../internal/signatures/job/job.go) `waitsForObject`, [content.go](../../internal/signatures/scheme/openpgp/content.go) `provenanceBound`, [store.go](../../internal/signatures/store/store.go) |
| The blocks **Images** and **Provenance** of the version page, shared with the format `helm` | [image-facts.ts](../../web/src/app/views/packages/image-facts.ts) `chartImages`, `chartProvenanceStored` |

Tests: `TestR_OCI_060_*` of `internal/formats/oci` and `internal/signatures/scheme/openpgp` (unit), the kit's case "provenance file",
`TestR_OCI_060_AChartsProvenanceLayerIsCheckedAndGated` (integration, [chart_test.go](../../test/integration/oci/chart_test.go)),
`TestR_OCI_060_ARemoteFetchesAChartsProvenanceWithItsSignatures` (integration,
[chart_provenance_test.go](../../test/integration/ociremote/chart_provenance_test.go)).

## Exposure rules (R-OCI-057)

A tag is a version: the decision point decides it by the rules' globs, the adapter's range (`parseRange`, `InRange` over
[tagorder](../../internal/formats/oci/tagorder/tagorder.go)) and the pre-release; a tag that is no version (`latest`) passes the
pre-release stage through the catalog's `VersionCanon` (Q-OCI-331) and is matched by globs alone. Everything that names no version is
decided by reach:

| What | Decided by |
|---|---|
| Tag that is a version (`1.0`, `latest`) | `Host.Authorize`; a refusal of the tag alone in an exposed name becomes `MANIFEST_UNKNOWN` (`unexposedTag`) |
| Manifest by digest, blob, referrer | `hiddenDigest`: in the reach of the name? |
| Attachment tag (`sha256-<hex>`, `.sig`, `.att`, `.sbom`) | `Classify` gives no version; `hiddenTag`: its subject reached? |
| Tags list, referrers list | `exposedMask` after `PathsAllowed`; a hidden subject lists no referrer |
| Quader's own referrer (`GraphManifest.Receipt`) and its bundle | `reachOf` leaves it out where `tellsHolder` says no: a member read through another repository without a rule of the endpoint on it |
| Catalog | the core's catalog, names a rule admits (Q-OCI-332) |
| Stored files (`/files/`, items operations) | `Unexposed`: the layout's digest or attachment tag in the reach; `_taglist` never (Q-EP-119) |

```mermaid
flowchart LR
  RQ["request on an endpoint with rules"] --> RI["endpointView.reach"]
  FI["page of stored paths (Unexposed)"] --> RI
  RI -->|"key: repo, name, rev_seq, addressed repo, endpoint, fingerprint"| RC{"rendition cache"}
  RC -->|miss| EG["Store.ExposureGraph<br/>3 reads, 100,000 rows each"] --> RO["reachOf: BFS from the exposed tags"] --> RC
  RC -->|hit| HAS["reach.has(digest)"]
```

`reachOf` walks from the tags the view admits along the references (children, configs, layers), the referrers by subject and the
attachment tags by subject; the result is a sorted list of digests with a flag for a cut read. A member of a virtual repository is asked
with the virtual repository's rules (the variant names the addressed repository, and `receipts` where Quader's own referrers are in the
reach: a rule on the member does not move the virtual repository's fingerprint). The mark is set by `commitAttestationReferrer`, which
raises the name's revision too and refuses an image that is gone, and in a local repository by `RecordStored`, which knows Quader's
referrer by its predicate (`isReceipt`). The bound and its measurement are H-3341; a remote's
referrer counts once it is stored (R-OCI-057). Tests: `TestR_OCI_057_*` (unit), kit checks 29 and 35, `TestProtocol/R-OCI-057_…`
(integration, a rule on the local repository and one on the virtual over it,
[exposure_test.go](../../test/integration/oci/exposure_test.go), the endpoint `customers` of `proto_env_test.go`).

## A tag's earlier images (R-OCI-058)

The item store hands the hooks the content a commit replaced (`CommitEvent.ReplacedSHA256`, read from the path's row under its lock in
`linkFile` of [items/commit.go](../../internal/items/commit.go)), so the earlier digest is the one the commit overwrote, never one read
before it. Two hooks record, in the commit's transaction, through `Store.RecordTagReplaced`
([store_tag_history.go](../../internal/formatdata/oci/store_tag_history.go), table of migration 00254,
[database.md](database.md#a-tags-earlier-images-00254)):

| Event | Hook | Records |
|---|---|---|
| A push moves a tag of a local repository | `recordMoved` in `commitTagItem` ([hooks.go](../../internal/formats/oci/hooks.go)) | the replaced digest, with the pusher; an attachment tag and a push of the same digest record nothing |
| A tag is deleted or moved to the trash | `recordRemovedTag` in `onLocalRemoved` ([hooks_remove.go](../../internal/formats/oci/hooks_remove.go)) | the digest the tag named; nothing when the same event removes that manifest |

The version page reads them with `Store.EarlierImages` from `earlierImages` of [view.go](../../internal/formats/oci/view.go), only for
`ViewDetails|ViewFacts`, as `metadata.earlier` (the 100 newest; without `replacedBy` in `OutsideMetadata`, Q-SIG-2251) and `metadata.earlierCount`; "kept until" is the retention's own rule
(the later of the mark, else the replacement, and the last pull by digest, else the creation, plus the window), none while a tag or an
index a tag names holds the digest. The block is [earlier-images.ts](../../web/src/app/views/packages/earlier-images.ts); the guide's part
"Set a tag back" is [guide/set-back.md](../../internal/formats/oci/guide/set-back.md). The renders seed 150 rows by SQL
([web/e2e/renders/earlier-images.ts](../../web/e2e/renders/earlier-images.ts)).

## What is built and what is not

Built: the contract additions and their production host; the three migrations, the key grammar of every format and the configuration
keys; the descriptor, the grammars, the storage layout, the error shape, the route table and the settings schema (`oci.mirror`); the
registry root (the mount of `/v2/`, the one match, the enforcement point, the version check, the catalog, the bound host); the registry
tokens and the token service; the manifest parser, the pulls and the pushes, the package view and the tag order; the upload sessions,
the blob uploads and the mount; the tags list, the referrers, the deletes with the cascade, the sweep `oci-sweep`, the replay
through the trash can; the earlier images of a tag; the setup snippets and the guide of `docker` and `podman`; the remote class, the mirror and
the virtual class; the protocol tests, the conformance suite (v1.1.1, all four categories through a local address, pull, push and
discovery through a virtual one), the counting stub registry, and the end-to-end rows with real clients on several replicas
(`docker`, `podman`, Buildx, Kubernetes with an image pull secret, the Docker Engine mirror on a bound host, the drain during a push;
[e2e.md](e2e.md#the-oci-tests)).

Built since OC-6: the exposure rules ([above](#exposure-rules-r-oci-057)). The
redirect of a blob download to a signed link of the object store is built at the core's serve point ([download-links.md](download-links.md)).

## What this page does not cover

A mirror's pass asks for the signatures of each kept tag (above, R-SIG-025); the platforms' own signatures stay pull-through (Q-SIG-33). The
platform's trash can, which drives the hook's trash of an attachment with its image, is not built (R-STOR-022). The children of an index inside an index are not read. The end-to-end rows with real clients on several replicas are described
in [e2e.md](e2e.md#the-oci-tests).
