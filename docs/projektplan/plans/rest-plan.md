# The rest · Platform, operations, test machinery and docs outside the formats and M8

> **State (2026-12-13):** nothing of it is built. Planned on the owner's order of 2026-12-13 ("Alles was offen ist und nicht direkt
> einer neuen Registry zugeordnet werden kann aber im allgemeinen Scope ist, sollst du als Tasks planen und bearbeiten lassen") beside
> the formats' plan, which takes every item of a begun format. Twenty-five packages, 50 builder-days, four lanes, no question for the
> owner. M8 ([m8-plan.md](m8-plan.md)), UT-11, UT-12 and FU-7 are in work and not here. A package that lands is deleted here in the
> same commit.

Written by the development agent on 2026-12-13 against `main` at `5dafd90a1`. Marks: **[V]** read in this repository's code, spec or a
test; **[I]** computed or inferred. Builder-days and the seconds of tests to come are estimates [I]. Line numbers are those of
`5dafd90a1`.

**Read:** the 53 entries of [open.md](../open.md) §2 (22) and §3 (31), its §4, the 🟡 items of [FULL.md](../FULL.md) blocks A, C, E
and G (14), the status lines and "Not built" lines of the 19 spec pages outside `docs/spec/formats/` (81 requirement rows), the H-gaps
those lines and open.md track as work, and what the builders of FU-5 and FU-6 left. **Result:** 7 open.md entries and 36 requirement
rows become packages; 16 entries stay watches, 3 are the lander's nightly numbers, 1 is no work, 1 is the owner's, 11 are in work
(FU-7, UT-12, M8), 14 are the formats' plan's.

## Where the open items stand

### open.md §2 · Open work (22 entries)

| Entry | Read on 2026-12-13 | Verdict |
|---|---|---|
| FU-6's leftover: a file property outside the format's prefix is refused by `Validate` and a unit test, no kit check with a defect of `testformat` | true [V]: no `FileProperties` check in [formattest](../../../internal/formats/formattest); the kit's writer refuses an item property outside the prefix ([store.go](../../../internal/formats/formattest/store.go) line 383), nothing holds a format's file properties to it | **RS-23** |
| FU-6's leftover: the renders of the members screen do not open the remove dialog | true (the builder's report) | **RS-24** |
| FU-6's leftover: removing every upstream key of a Debian remote is a step of the API only | Debian's screen | the formats' plan |
| FU-6's leftover: H-3488 (the fixture of `tall-page`) | a documented fixture limit, live on no screen | stays a gap, no package |
| FU-7: the audit log names an Ollama key by its fingerprint; a model's Upstream tab drops relative images; `findName` repeats a wording | in work | — |
| Q-TF-38, H-3041, H-3048, H-3049, Q-TF-60, a module's READMEs | Terraform's | the formats' plan |
| H-3044: a restore of a backup older than a key's promotion brings the retired key back | true [V]: [backup-and-restore.md](../../manual/operate/backup-and-restore.md) of the manual says nothing of keys rotated after the backup; Debian promotes keys too ([debian.md](../../spec/formats/debian.md)) | **RS-9**, one runbook paragraph for every promoted signing key |
| A cleanup rule may remove the commit a stored ref of a Hugging Face remote names | needs a protection kind of the cleanup contract and Hugging Face's use of it | the formats' plan; the platform part is named [below](#platform-parts-the-formats-plan-needs) |
| The kit does not tell a probe of one file from a whole version (HF-12) | true [V]: the hand-off takes a probe that names a version (`p.Version` set) as a whole version ([checks_plan.go](../../../internal/formats/formattest/checks_plan.go) lines 640 to 680) | the formats' plan (it needs Hugging Face's probe too); platform part named below |
| A file that starts like a pickle is walked as one | a measurement on a real corpus first | watch |
| The model check holds a scanner slot until its walk ends | a measurement with one file of several GB first | watch |
| A failing model card marks the whole background download failed | needs an optional flag on `formats.Path` in the download-ahead engine and Hugging Face's use | the formats' plan; platform part named below |
| A search by a provider's resource name (Q-TF-82) | needs the package search to check R-AUTHZ-034 | the formats' plan; platform part named below |
| A compressed joblib file is judged by ClamAV alone | true [V]: [modelcheck](../../../internal/malware/modelcheck) has no decoder; `tar.go` reads an uncompressed tar only; the model check is the platform's (malware-scanning.md R-MAL-044) | **RS-23** |
| The Bastion names and dates no commit of a Hugging Face model | needs `committedAt` and refs in the Bastion's version list and Hugging Face's data | the formats' plan; platform part named below |
| A Rekor v2 log entry is refused as `log_entry_invalid` | not yet seen in a PyPI provenance | watch |
| `markDeprecated` takes the order's latest, not a format's named one | true and live [V]: [suggest.go](../../../internal/packages/view/suggest.go) lines 229 to 260 read `PackageViewLatest` and `latestOf`, not `namedLatest` ([latest.go](../../../internal/packages/view/latest.go) line 28); OCI names a latest ([view_latest.go](../../../internal/formats/oci/view_latest.go) line 17) and has deprecations ([view.go](../../../internal/formats/oci/view.go) line 192): a chart image whose order picks `buildcache` is marked by the cache [I: read, not run] | **RS-6** |

### open.md §3 · Findings of tests and CI (31 entries)

| Entry | Read on 2026-12-13 | Verdict |
|---|---|---|
| The run records 49145918810 with 49148441397, 49134807085, 49130110255, 49092609248 | their fixes landed; `requests.spec.ts`'s second failure is UT-11's | watch (4) |
| FU-7: 126 regions that scroll sideways; the select Failure at 1440 px; the column Replaced at 1024 px | in work | — (3) |
| `quader-it3` unhealthy | an operator's act (`locked.sh`), no code | watch |
| `covermerge`'s test failed once under load | not seen again | watch |
| The commit of a signature's content blob makes nothing due | no work [V]: `Open` turns a missing blob into a final `Malformed` ([read.go](../../../internal/signatures/scheme/rawkey/pki/read.go) lines 16 to 27); the six `SignedContent` sites name the subject, the object itself or a raw message (OCI's `chart_provenance.go` line 63, Ansible's `signatures.go` 110, Debian's 65, NuGet's 127, Helm's 67, npm's 160 as raw); the record waits while a content path is not stored ([formathost/signatures.go](../../../internal/formathost/signatures.go) lines 172 to 176) | closes (the lander) |
| The nightly minutes of `format-helm`, `format-pypi`, Ollama and Hugging Face are derived; `helmvirtual`'s 4 s | replaced by the first nightly; a quiet measurement | the lander (3) |
| A folder delete of a NuGet package may answer `409 generated_item` | NuGet's, and R-STOR-018's delete | the formats' plan; platform part named below |
| The database's 503 at a machine load of 40 | load, not code | watch |
| `TestR_OCI_040_…`, `TestR_BAS_015_…`, `TestMemoryAdmission`, `TestR_BAK_026_TargetSSE` | UT-12 | — (4) |
| An endpoint's exposure fingerprint is the ceiling's also where the listener does not restrict | true [V]: `ExposureFingerprint` returns `fingerprint("all")` in mode all ([exposure.go](../../../internal/authz/exposure.go) lines 471 to 484), set at [dispatcher.go](../../../internal/api/dispatch/dispatcher.go) line 543, while `EndpointFacts` promises `""` ([route.go](../../../internal/formats/route.go) line 449); an ETag's text before the first stable release costs nothing | **RS-6** |
| Step 4 of `backup`'s KillNine | an estimated flake under 1 %, not seen | watch |
| OCI behind an endpoint with exposure rules tested for a local repository only | OCI's test | the formats' plan |
| Code Linting's limit; four runs of `main` at once; PostgreSQL's SSL error | overload, not code | watch (2) |
| Every render pays at least five settles per state | true (the test builder, 2026-12-10) | **RS-25** |
| A Debian publish's commit step runs one at a time | left until a run at R-DEB-010's reference load (parked #101) | the formats' plan, a watch |
| The first publish's 503 `shadow_check_unavailable` | nothing failed | watch |
| The docs shot `cleanup-tab` on an instance older than a day | true (the lander, 2026-12-11) | **RS-24** |
| Measurements to repeat on a quiet host; seen once | measurements and single events | watch (2) |
| The runners' image lacks the browser libraries | the owner's runner image | the owner |

### FULL.md · the 🟡 items outside blocks D and F (14)

| Item | Read on 2026-12-13 | Verdict |
|---|---|---|
| A · import tooling: "Open: Ansible Galaxy …, and e2e rows with real clients" | the Galaxy import is built [V]: [import.md](../../spec/import.md) line 3, [ansible.go](../../../internal/importer/ansible.go); the e2e rows (import.md line 335) show nothing the integration rows do not: an imported version is a version published through the same deploy path, so the owner's rule of 2026-11-20 (once, at the cheapest tier) drops them | **RS-9** records it; FULL.md to 🟢 (the lander) |
| C · M6's four 🟡 items (npm search, R-NPM-034/035, NuGet's upstream vulnerability data, the tests) | npm's and NuGet's; open.md lists "the format-specific rest of M6" among the global features kept for later | not here (see the last table) |
| C · M7 and M8's copy and trash | M8 | — |
| C · M8 · search: the `property` filter (R-API-028, R-UI-015) | true [V]: no `property` in [search_items_api.go](../../../internal/api/v1/search_items_api.go); the properties are stored and edited (`internal/properties`, `item-properties.ts`) | **RS-12** |
| C · M10 · a delegated mapping's snippet (R-CI-027) | true [V]: [ci-federation.md](../../spec/ci-federation.md) line 7 | **RS-19** |
| C · M10 · npm trusted publishing (R-NPM-022) | npm's; kept for later | not here |
| C · M12 · further risk facts as curation conditions | waits for the curation policies (⚪, spec page to write) | not begun |
| E · signed links (R-STOR-014) | built [V]: `internal/downloadlinks`, [download_links_api.go](../../../internal/api/v1/download_links_api.go) | FULL.md to 🟢 (the lander) |
| E · several connections, reconciliation, scrub (R-STOR-050 to 063) | built [V]: `internal/blob/connections.go`, `reconcile/`, `scrub/` | FULL.md to 🟢 (the lander) |
| G · signature gates | built; provenance levels parked | — |

### Spec requirements outside `docs/spec/formats/` that are not built (81 rows read)

| Requirement | Read on 2026-12-13 | Verdict |
|---|---|---|
| R-REPO-037 named outbound proxies | not built [V]: refused at [validate_remote.go](../../../internal/repository/validate_remote.go) line 370; no table, no route; "the system outbound proxy is not built" ([vulnerability-scanning.md](../../spec/vulnerability-scanning.md) lines 4496, 4505) | **RS-1** |
| R-REPO-034 client certificates, R-REPO-036 custom headers | not built [V]: validate_remote.go lines 170, 173 | **RS-3** |
| R-STOR-034's `proxy_credentials_file` | refused at start [V]: [s3/client.go](../../../internal/blob/s3/client.go) line 109 ("the outbound layer cannot send a proxy credential read from a file") | **RS-3** |
| R-REPO-044 pass-through mode | not built [V]: validate_remote.go line 424 | **RS-4** |
| R-REPO-031's runtime switch, R-UI-034's offline section | not built [V]: no `proxy-offline` route or table; `proxy.global_offline` and the area `upstream_state` exist ([outbound.go](../../../internal/config/outbound.go) line 31, [areas.go](../../../internal/cluster/areas.go) line 258) | **RS-2** |
| R-REPO-046's metadata entries (H-2583) | true [V]: `last_used_at` is written at insert only ([proxy.sql](../../../internal/meta/postgres/queries/proxy.sql) lines 70 to 90) | **RS-5** |
| R-REPO-014 batch operations, R-API-023 | not built [V]: names reserved only (`x-quader-reserved-names`, [openapi.yaml](../../../api/openapi.yaml) line 17412) | **RS-7** |
| R-REPO-015 quick setup, R-UI-023 | the same | **RS-8** |
| R-REPO-018 nested virtual repositories | not built [V]: refused at [members.go](../../../internal/repository/members.go) line 208; not expanded at [routing.go](../../../internal/repository/routing.go) line 681 and [scope.go](../../../internal/vuln/evaluate/scope.go) line 171; `virtual_members` is read by eight query files | **RS-10**, **RS-11** |
| R-STOR-008 deploy by checksum, R-API-026 | not built though storage.md's status does not except it [V]: no `Quader-Deploy-By-Checksum` anywhere; `storage.deploy_by_checksum` ([storage.go](../../../internal/config/storage.go) line 19) is read by nothing; `Ingestor.Link` is a format protocol's path, not `/files/` ([host.go](../../../internal/formats/host.go) line 141) | **RS-12** |
| R-API-028 `property` | above | **RS-12** |
| R-OPS-026 lock diagnostics, R-OPS-012's API, R-API-045 | not built [V]: no route in openapi.yaml; the logger has `SetOverride` and levels per component ([logger.go](../../../internal/observability/logger.go) lines 57, 184) and nothing calls it from an API; the operations page's status does not except R-OPS-012 | **RS-13** |
| R-OPS-047 installation-wide cache flush; R-UI-011's control that invalidates a cache | not built [V]: no `/system/caches/flush`; the repository's invalidation API exists (openapi.yaml line 17202), the screen has no control | **RS-14** |
| R-API-017's compression and 30 s bound; R-OPS-034 content types | not built [V]: no compression and no bound in `internal/httpserver` or `internal/api`; no `content_types` configuration | **RS-15** |
| R-OPS-027 support bundle, R-OPS-019's `support-bundle-expiry`, R-API-045's rest | not built [V] | **RS-16** |
| R-HA-026's cross-site drill | not built [V]: no test names it but a comment of `test/integration/ci/replay_test.go` | **RS-18** |
| R-HA-053 Gateway, R-HA-044's Service values, R-HA-046 extension points; R-HA-014's start check of the backup role | not built [V]: `unbuiltPrefixes` of [values_reference_test.go](../../../test/chart/values_reference_test.go) lines 70 to 74; [backup_grants.go](../../../internal/meta/postgres/backup_grants.go) grants and revokes, nothing checks at start ([ha-and-helm.md](../../spec/ha-and-helm.md) line 2149) | **RS-17** |
| R-CI-041 a project's provisioning pipeline; R-CI-027's delegate snippet | not built [V]: ci-federation.md lines 3459 to 3466; R-CI-040 is built, so nothing waits | **RS-19** |
| R-UI-002's warning before a session expires; R-UI-032 | not built [V]: `openSessionDialog(kind: 'ended' \| 'reauth')` ([app.ts](../../../web/src/app/app.ts) line 283); whoami gives a session no expiry ([sessions_api.go](../../../internal/api/v1/sessions_api.go) line 59); the lock state and Unlock stand on `/admin/settings/auth` and the user page, `publicObjects` on the general settings; there is no `/admin/settings/sign-in` | **RS-20** |
| R-SIG-033's Bastion case | not built [V]: no `R_SIG_033` test; signatures.md line 1678 | **RS-22** |
| R-BAS-099 row 14: the anonymous `/v2/_catalog` | forwarded today [V]: [family.go](../../../internal/bastion/engine/family.go) line 51 classifies it `coreCatalog`; W-35's catalogue is built (bastion.md line 219) | **RS-22** |
| R-API-027, R-UI-013, R-UI-014, R-STOR-019, 022, 023, 119, R-UI-034's trash part | M8 | — |
| R-API-048, R-UI-028, R-SIG-028's cases | built [V]: #113 A4; commit `82fb06fec` (`explain-entry.ts`, `access-holders.ts`, `claim-tester.ts`); `TestR_SIG_028_…` of `test/integration/npm` | statuses corrected by **RS-9** |
| R-HA-013's PostgreSQL CI matrix; R-HA-022 background migrations; R-API-029's README cache | decided: Q-ARCH-219 (b), none before the first stable release, Q-API-167 | no package; RS-9 words the HA status as decided |
| R-API-024, R-OPS-022, R-REPO-016's npm and NuGet rebuild; R-API-036's PyPI JSON | the formats' | not here |
| Webhooks, configuration as code, build metadata, mail, the content origin (28 rows) | not begun | the last table |

### H-gaps tracked as work

| Gap | Taken | Why |
|---|---|---|
| H-2583 (storage.md) | **RS-5** | closed by the batched write of a document's use, the gap's own words |
| H-3000, H-3118 (bastion.md) | **RS-21** | dormant "until the format is built"; Terraform and Ollama are built, so both are live; the code is the Bastion's and the handshake's, no format code. Ollama's spec lists H-3118 as deferred (ollama.md line 822), against the owner's rule of 2026-11-22 that a Bastion serves every format |
| H-3044 (security/terraform.md) | **RS-9** | the runbook paragraph open.md asks for |
| The compressed joblib form (beside H-3062) | **RS-23** | open.md tracks it as work; the model check is the platform's |
| H-3041, H-3048, H-3049, H-3488 | not taken | the formats' plan, or a fixture limit |

## Packages

| ID | Content | Closes | Files it owns | Tests: tier, data, seconds [I] | Days [I] | Depends on |
|---|---|---|---|---|---|---|
| **RS-1** | Named outbound proxies: the table `outbound_proxies`, `/api/v1/system/outbound-proxies` with `409 proxy_in_use`, a sealed password, bypass hosts, one default per scope `repositories` and `system`. The outbound factory resolves the proxy per request: a remote's `outboundProxy.mode`, every other purpose (the vulnerability sync's `vuln_source`, CI discovery) the `system` default, else `proxy_from_environment`, so no caller changes; `Proxy-Authorization: Basic` to the proxy only; the egress rules check the target first as today. The screen **Outbound proxies** under Settings, linked from Settings › Storage | R-REPO-037; vulnerability-scanning.md's "the system outbound proxy is not built" | `internal/outbound` (the proxy choice), a store and its API (new, `internal/api/v1/outbound_proxies_api.go`), validate_remote.go (the `named` mode), `internal/config/outbound.go`, `web/src/app/features/settings/outbound-proxies*` (new), [settings.routes.ts](../../../web/src/app/features/settings/settings.routes.ts), [upstream-settings.ts](../../../web/src/app/features/repositories/upstream-settings.ts) | unit: the choice by mode and purpose, bypass, the credential to the proxy only, one default per scope (about 1 s); integration `proxy`: a remote through an in-process proxy stub that counts its tunnels, `proxy_in_use` (about 2 s, bytes); renders: the list and the form | 2.5 | — |
| **RS-2** | The runtime offline switch: the table `proxy_offline_switch`, `GET` and `PUT /api/v1/system/proxy-offline` with revision, `If-Match` and `409 offline_by_configuration`; `cluster.Notify("upstream_state", …)`; the engine's offline check reads both; its audit event. The section **Offline** of Settings › Storage, as a component of its own beside M8-P5's trash section | R-REPO-031's switch; R-UI-034's offline part | `internal/proxy` (the offline check), `internal/api/v1/system_proxy_offline_api.go` (new), a query file (new), `web/src/app/features/settings/storage/` (a new section component) | unit: the two switches, the config wins (about 0.3 s); integration `upstream`: on, a second replica answers from its cache within the poll, a miss answers offline (about 2 s); renders: the section, the confirmation | 1.5 | — ; lands before M8-P5 starts, or M8-P5 rebases (same page) |
| **RS-3** | Client certificates: `/api/v1/system/client-certificates` (a sealed key, R-API-017's PEM bounds), a remote names one, the outbound client presents it, `quader_client_certificate_expiry_timestamp_seconds`. Custom headers: `remote.headers` with the names the spec refuses. The object store's `proxy_credentials_file` sent by the layer RS-1 built; the chart mounts the file from a Secret. The remote's certificate and headers under **Advanced settings**; the list **Client certificates** under Settings | R-REPO-034, R-REPO-036, R-STOR-034 | `internal/outbound` (TLS client certificate, headers), a store and its API (new), validate_remote.go lines 170 and 173, `internal/blob/s3/client.go`, `internal/config/storage.go`, [deploy/helm](../../../deploy/helm) (the Secret's mount), upstream-settings.ts, `web/src/app/features/settings/client-certificates*` (new), settings.routes.ts | unit: parse, expiry metric, refused headers, the file's credential (about 1 s); integration `proxy`: an upstream stub that requires a client certificate generated in the test and records a header (about 1 s); chart: the mount (about 0.5 s); renders: the list, the advanced settings | 3 | RS-1 |
| **RS-26** | RS-3's rest (lane A, after RS-3): a stored client certificate names the hosts it is presented to (required at its creation, fixed with it); a remote whose upstream host is outside is refused at save and in the unsaved upstream test (`422 certificate_host_refused`); the outbound client never presents it to a host outside, redirect hops included, and sends the requests that must not present it on a transport of their own; the storage page links the client certificates; the chart alerts 14 days before a certificate ends | H-3589, H-3590 (the owner's option (a) of 2026-12-14) | `internal/clientcerts`, `internal/outbound` (certificates, transports), [outbound_proxy.go](../../../internal/repository/outbound_proxy.go), `web/src/app/features/settings/client-certificates*`, the storage page's hint, the chart's alert rule | unit: the host check, the two pools (about 0.5 s); integration `proxy`: an upstream stub with aliases and redirects (about 1 s); chart: the rule renders (about 0.3 s); renders: the certificate page with hosts, the storage hint | 1.5 | RS-3 |
| **RS-4** | Pass-through mode: `cache.storeArtifacts: false` streams and stores no item, metadata cached as usual, nothing collapsed. A descriptor facet says whether a format can pass through (default no: `422 not_applicable`); the test format and generic opt in. Decided in the package and recorded on repositories-and-proxy.md: a repository whose malware gate (R-MAL-020) or signature gate needs a stored copy refuses pass-through at save (recommended: an unstored artifact cannot be checked, and a gate that lets it through is no gate) | R-REPO-044 | validate_remote.go line 424, `internal/proxy` (the artifact path), `internal/formats` (the facet, contract.txt), the generic descriptor's one line (told to the formats' plan), [remote-cache.ts](../../../web/src/app/features/repositories/remote-cache.ts) | unit (about 0.5 s); kit: a format that opts in streams without an item (milliseconds per format); integration `genericremote`: R-REPO-044's acceptance with two downloads of one file, two upstream requests, no item (about 1 s); renders: the cache setting | 3 | RS-3; after M8-P3 for contract.txt |
| **RS-5** | A metadata entry's use is recorded per replica in memory and written in batches (one statement per flush and repository); the task `remote-cache-cleanup` removes entries unused past the period and keeps what an examination or the image scanning names, as for files | R-REPO-046's metadata entries; H-2583 | [proxy.sql](../../../internal/meta/postgres/queries/proxy.sql), `internal/proxy` (the use), the cleanup task | unit: the batch, the flush on shutdown (about 0.3 s); integration `cleanup`: a used entry stays, an unused one goes (about 1 s) | 1.5 | M8-P1 landed (its sweep of the query files) |
| **RS-6** | Small fixes I: `markDeprecated` reads the latest through `namedLatest`; the exposure fingerprint is `""` where the listener does not restrict, as `EndpointFacts` says (decided in the package: one rendition for every unrestricted endpoint; an ETag's text changes, no cost before the first stable release) | open.md: `markDeprecated`, the exposure fingerprint | [suggest.go](../../../internal/packages/view/suggest.go), [exposure.go](../../../internal/authz/exposure.go), [dispatcher.go](../../../internal/api/dispatch/dispatcher.go) | unit: an OCI-shaped namer with a deprecated named latest; the fingerprint per mode (about 0.2 s) | 1 | — |
| **RS-7** | Batch operations: `batch-create`, `batch-update`, `batch-get`, `batch-delete` of repositories, `repositories.batch_limit`, each item's outcome | R-REPO-014, R-API-023 | `internal/repository` (a new `batch.go`), `internal/api/v1/repositories_batch_api.go` (new), `internal/config` | unit (about 0.5 s); integration `repository`: three creates with one refused, the limit's 422 (about 1 s) | 2 | — |
| **RS-8** | Quick setup: a local, a remote of a well-known upstream (the one-click choices) and a virtual over both, in one transaction; the creation flow offers it first, the three keys under **Advanced**; the title names the format ("New npm repository set") | R-REPO-015, R-UI-023 | `internal/repository` (a new `quicksetup.go`), its API file (new), [repository-create.ts](../../../web/src/app/features/repositories/repository-create.ts) and its template | unit (about 0.3 s); integration `repository`: a set, a refused key rolls back all three (about 1 s); renders: the choice, the form | 1.5 | RS-7 |
| **RS-9** | Docs: the stale status lines of the table [below](#corrections-for-the-lander) on the spec pages; import.md's e2e rows dropped by the owner's rule, a decision block; the manual's restore runbook says to repeat every signing key's promotion made after the backup (Terraform, Debian) | H-3044; FULL.md A's import row | the spec pages' status lines, [import.md](../../spec/import.md), [backup-and-restore.md](../../manual/operate/backup-and-restore.md) | none (docs) | 1 | — |
| **RS-10** | Nested virtual repositories I: a virtual member of the same format; `effectiveMembers` by depth-first expansion with the chain; `virtual_cycle`, `virtual_too_deep`, `repositories.max_virtual_depth`; the lock `pg_advisory_xact_lock(4, 1)`; the member picker offers virtual repositories | R-REPO-018 (the model) | [members.go](../../../internal/repository/members.go), [virtual.sql](../../../internal/meta/postgres/queries/virtual.sql), `internal/config`, [virtual-members.ts](../../../web/src/app/features/repositories/virtual-members.ts), [member-picker.ts](../../../web/src/app/features/repositories/member-picker.ts) | unit: expansion, cycle, depth (about 0.3 s); integration `virtual`: R-REPO-018's two acceptance cases, the concurrent cycle among them (about 1.5 s); renders: the picker with a virtual member | 2.5 | — |
| **RS-11** | Nested virtual repositories II: every reader of `virtual_members` reads the effective list (`routing.go`, the vulnerability scope, `claims.sql`, `signature_trust.sql`, `upstream.sql`, `project.sql`, `bastion_feed.sql`, `bastion_downloads.sql`, `deb_virtual.sql`); a request reaches a member only if every virtual on its chain admits it and the caller passes each gate; each virtual's pins restrict its subtree; the requested virtual's deploy target and periods apply. A format whose virtual merges members (Debian's releases) merges the effective members; if one cannot, it goes to the owner (rules.md: a decision at one format holds for every format) | R-REPO-018 (resolution) | [routing.go](../../../internal/repository/routing.go), [pins.go](../../../internal/repository/pins.go), [scope.go](../../../internal/vuln/evaluate/scope.go), the eight query files named, `internal/virtual` (the engine's member list), a kit check | kit: a virtual nested in a virtual resolves as the flat list (milliseconds per format); integration `virtual`: a pattern, a gate and a pin of the inner virtual hold through the outer one (about 2 s) | 3 | RS-10; M8-P1 landed (its sweep of the query files) |
| **RS-12** | Deploy by checksum on `/files/`: the explicit form (`Quader-Deploy-By-Checksum: ?1`, `Repr-Digest`, `404 content_not_found` when no readable item references the blob, at most `max_candidates` checked) and the transparent form (`Expect: 100-continue` answered `201`); the search's `property=key=value` over `item_properties`, live rows only; the field in the Files search | R-STOR-008, R-API-026, R-API-028's `property`, R-UI-015's field | [deploy.go](../../../internal/files/deploy.go), `internal/files/search.go`, [search_items_api.go](../../../internal/api/v1/search_items_api.go), the search query file, the Files search screen | unit (about 0.5 s); integration `files`: both forms, an unreadable reference answers as unknown content, a property search (about 1.5 s, bytes); renders: the field | 2 | M8-P1 landed (`internal/files`, the sweep) |
| **RS-13** | Lock diagnostics: `GET /api/v1/system/locks` from `pg_locks` with `pg_stat_activity` in one transaction. The log-level override: `GET /api/v1/system/log-levels`, `PUT` and `DELETE …/override` stored in `system_state`, a change area, every replica applies it within the poll and reverts at `expiresAt`; `system.log_levels_changed` | R-OPS-026, R-OPS-012's API, R-API-045 (two thirds) | `internal/api/v1/system_locks_api.go`, `system_log_levels_api.go` (new), [logger.go](../../../internal/observability/logger.go) (reads the stored override), a query file (new), the audit event's file | unit: validation, expiry (about 0.5 s); integration `server`: a held lease is listed; an override reaches the second replica and reverts (about 3 s) | 2 | — |
| **RS-14** | The installation-wide cache flush `POST /api/v1/system/caches/flush` through the area `cache` (areas.go line 210), every registered in-process cache and every remote's negative entries, no Valkey key; **Invalidate cache** on a remote's page (the existing operation), scope and prefix under **Advanced** | R-OPS-047, R-UI-011's control | `internal/api/v1/system_caches_api.go` (new), the cache registry, remote-cache.ts | unit (about 0.3 s); integration `proxy`: a negative entry is gone on both replicas (about 1 s); renders: the action and its dialog | 1.5 | — ; before RS-4 (remote-cache.ts) |
| **RS-15** | Compression of JSON answers when accepted, never of an answer that carries a secret (token creation and rotation); the 30 s bound of a synchronous `/api/v1/` handler (event streams and length-dependent downloads exempt); the content types table of raw downloads | R-API-017's two parts, R-OPS-034 | `internal/httpserver` (the middleware), the handler chain of `internal/api`, the raw download's header code, `internal/config` | unit: compressed and secret-bearing answers, the bound with a slow handler, the table's lookup (about 0.5 s) | 1.5 | — |
| **RS-16** | Support bundles: the row and its job in one transaction, the area `support`, each live replica writes its part (ring-buffer logs, goroutine dumps and profiles, metrics, readiness, pools, Valkey client state, never credentials), the tar download, list, delete, the task `support-bundle-expiry`; `configExport` is absent until configuration as code exists, and the part list says so | R-OPS-027, R-OPS-019's task, R-API-045's rest | `internal/support` (new), `internal/api/v1/system_support_bundles_api.go` (new), the task's registration, a migration | unit: redaction, the part list, expiry (about 1 s); integration `server`: create, download from two replicas' parts, delete, expiry (about 3 s, kilobytes) | 3 | RS-13 (the system API files' neighbours, the lock list in the bundle) |
| **RS-17** | Chart breadth: the Gateway the chart creates (R-HA-053), the Service values (`externalTrafficPolicy`, dual-stack, source ranges), `initContainers`, `sidecars` and `lifecycle`; `unbuiltPrefixes` shrinks to what stays unbuilt; the preflight checks the backup role's grants as `quader backup create` does. Acceptance at the chart's render and schema tier, decided in the package against R-HA-038's run through a Gateway (a cluster leg would add a client-independent kind run per push) | R-HA-053, R-HA-044, R-HA-046, R-HA-014's check | [deploy/helm](../../../deploy/helm) templates, values and schema, [test/chart](../../../test/chart), the preflight in `internal/meta/postgres` | chart: render and kubeconform of each value (about 3 s); integration `backup`: a role without its grants is refused at start (about 1 s) | 2.5 | RS-3 landed (deploy/helm) |
| **RS-18** | R-HA-026: what Quader does in the lag window, tested in process (a database ahead of its bucket answers `503`, never `404`, for an item whose object has not arrived; fixed if it does not [I]); the drill with two kind clusters run once by the builder as a measurement, its RPO and RTO written into ha-and-helm.md; a decision block records that the drill is a measurement by the owner's rule of 2026-11-20 | R-HA-026 | the download path's missing-object answer, a test of the area `files` or `blob`, ha-and-helm.md | integration: the lag window (about 1 s, bytes); the drill: once, no CI time | 2 | — |
| **RS-19** | A project's provisioning pipeline: an Owner chooses, on an issuer available to projects, a pipeline that administers that project (`provisioning: {"projects": ["<key>"]}`), never more than the Owner's role, ending when the writer stops being an Owner; gate, guard and audit of R-CI-040. The snippet for the delegate who owns a mapping | R-CI-041, R-CI-027's snippet | `internal/ci`, `internal/api/v1/ci_*`, `web/src/app/features/ci`, the project's CI page under `web/src/app/features/projects` | unit (about 0.5 s); integration `ci`: R-CI-041's acceptance, a write in another project `403` (about 1.5 s); renders: the choice, the snippet | 3 | — |
| **RS-20** | The session's expiry in whoami and a non-modal dialog before it ("Sign in again"), WCAG 2.2.1; on `/admin/settings/auth` Unlock beside the lock state and the sentence that multi-factor authentication and password rules belong to the identity provider; R-UI-032's route row becomes that page (decided in the package: one page for sign-in settings) | R-UI-002's warning, R-UI-032 | sessions_api.go, the session package's expiry, [app.ts](../../../web/src/app/app.ts) and the session service, [auth-settings.html](../../../web/src/app/features/settings/auth-settings.html) | unit: the timer (about 0.2 s); integration `login`: whoami's expiry (about 0.3 s); renders: the dialog, the settings page | 2 | — |
| **RS-21** | A Bastion serves a bound format's declared paths and a bound `/v2/`: the handshake names each binding's format (Q-BAS-562 (b)), the Bastion classifies a declared path (Terraform's `/.well-known/terraform.json`) and a bound registry's `/v2/` (Ollama) as the bound repository, R-AUTH-050's token handshake passed to the main installation | H-3000, H-3118 | `internal/bastion`, [wire_bastion.go](../../../internal/app/wire_bastion.go), `internal/bastionmain` | integration `bastion`: a declared path and a bound `/v2/` through the Bastion, with the test format's facts where it can declare them [I], else Terraform's and Ollama's (about 2 s) | 2.5 | — |
| **RS-22** | The Bastion answers an anonymous `/v2/_catalog` from W-35's public catalogue (what it answers while the catalogue is off is decided in the package); R-SIG-033's case with the npm stub's signature documents in the Bastion's area | R-BAS-099 row 14, R-SIG-033 | `internal/bastion/engine` ([family.go](../../../internal/bastion/engine/family.go)), test/integration/bastion | integration `bastion`: the catalogue answer, the keys and an attestation cached once for two callers (about 1.5 s) | 1 | RS-21 |
| **RS-23** | Small fixes II: the model check reads joblib's compressed containers (zlib's `ZF`, gzip, bzip2, xz) within `max_uncompressed_size`; a container it cannot read stays `unscannable`; a kit check that a file property outside the format's prefix is refused, with a defect of `testformat` (formats.md step 5); since 2026-12-14 also the small findings of FC-23, RS-26, RS-4 and FC-41 that open.md §2 gives to RS-23 (a Bastion's card images and crawler text, the certificate picker's hosts and one host checker, the pass-through switch at save, Maven's release lines in the web capabilities, the module-layout select's width) | open.md: compressed joblib; FU-6's leftover; §2 | [joblib.go](../../../internal/malware/modelcheck/joblib.go) and a new reader beside it, a kit check file, `internal/formats/testformat`, `internal/bastion/gui`, `upstream-settings.ts`, `validate_remote.go` | unit: four tiny containers (bytes, about 0.3 s); kit: milliseconds per format; one render each for the Bastion's model and the picker | 2.5 | M8-P3 landed (the kit's check numbers) |
| **RS-24** | Renders and docs shots: `cleanup-tab` pins the rule's last run; `upstream-registries` stale on a fresh instance (cause to find); the members screen's renders open the remove dialog | open.md: `cleanup-tab`; FU-6's leftover; UT-5's `upstream-registries` | `web/e2e/renders` (those three), the seed | renders: one state more (about 10 s) | 1.5 | UT-11 and FU-7 landed |
| **RS-25** | One settle fewer per render state: a full render pass first, compared with the dark picture taken at the light picture's height, then the cut if every recorded field stays identical | open.md: five settles per state | the render harness's settle | renders: a full pass before and after (a measurement, written down) | 1.5 | RS-24 |
| **RS-27** | Leftovers I (the owner, 2026-12-13): the chart's own Gateway serves Quader only on its HTTPS listeners (H-3634); the chart refuses an API role's grace period the pod would refuse at start; an archtest ban on pprof labels keeps H-3631 dormant; `quader admin storage verify` ends an unreachable connection's checks and goes on with the others; the LFS batch's queries measured once | open.md §2 (RS-17, RS-6, RS-16, RS-18, FC-13 left them) | `deploy/helm/quader/templates/gateway.yaml`, `_validate.tpl`, `internal/archtest`, `cmd/quader/admin_storage.go`, the spec's measured numbers | chart: two cases (about 0.5 s); archtest (milliseconds); unit: a refusing store (about 0.1 s); the measurement written down | 1.5 | — |
| **RS-28** | A removed metadata document takes its rows: a hook of the format contract that the cache cleanup calls with a metadata entry's removal, built for npm (package and version rows), Helm (index entries) and Debian (index rows); the kit checks that a format that parses a document at the fill drops its rows | H-3627 ([storage.md](../../spec/storage.md#h-3627--the-cache-cleanup-leaves-the-rows-a-format-derived-from-a-removed-document)) | `internal/formats` (the contract and the kit), [cleanup.go](../../../internal/remotecache/cleanup.go), the three formats' remote stores | kit: one check (milliseconds per format); unit per format (about 0.3 s); integration `npmremote`: one entry removed and its package gone from the search (about 0.5 s) | 2 | — |
| **RS-29** | Leftovers II (the owner, 2026-12-13): the kit tells a probe of one file from a probe of a version; an optional file of a background download (a model card) fails no row; the package suggestions mark deprecation by a format's named latest; deploy by checksum's integration case runs in the area's shared stack; the property filter's query plan measured, its empty result rendered | open.md §2 (HF-12, HF-7, HF-LATEST, RS-12 left them) | the kit's probe checks, the background download engine and `formats.Path`, `internal/packages/view/suggest.go`, `test/integration/files/` | kit (milliseconds per format); unit (milliseconds); integration `files` (about 0.4 s instead of 3.1 s); one render state | 2.5 | — |
| **RS-30** | The package search finds a version by its wiki text only for a caller who may read that wiki: an optional view-adapter hook whose matches the view keeps where `MayReadWiki` answers yes, a kit check, and Terraform's provider found by a resource's name as its first user (FC-32 taken in, Q-TF-82 revised) | R-AUTHZ-034's search row, FC-32 | `internal/packages/view` (the search path), the hook in `internal/formats/view.go` and its kit check, Terraform's view adapter | kit (milliseconds per format with the hook); unit (milliseconds); integration `terraformlocal` (about 0.5 s) | 2 | — |
| **RS-31** | Leftovers III (the owner, 2026-12-13): a local or virtual Hugging Face setup's example names a model of the repository; the suggestions pass each version's repository and class; the German file search's chip row shows a chip before its "+n"; the Hugging Face kit fixture plans two files; a kit check that `Find` reads no wiki text (H-3656); the render pass's anonymous screens stay under the anonymous rate limit; a kit check of a file property outside the prefix; the members screen's remove dialog rendered; the German npm download buttons | open.md §2 (RS-29, RS-30, RS-25, FU-6, FU-7 left them) | `suggest.go`, the kit's checks and `testformat`, the render seed and states, the Hugging Face setup screen | kit (milliseconds per format); unit; render states | 2.5 | — |
| **RS-32** | The rest of H-3656: the description search's SQL of every format whose `Find` reads a table with wiki text held to finding no version by it; Ansible's in-memory `ViewFind` searches as its SQL does, so kit check 15 tests Ansible | H-3656 (RS-31 left it) | `test/integration/search/`, `internal/formats/ansible/ansibletest/` | integration `search` (seconds, one case per format with wiki content); kit (milliseconds) | 1 | — |
| **RS-33** | RS-32's findings: whether a caller without wiki permission reads a Hugging Face model card through any surface (R-AUTHZ-034 lists it as wiki content, the catalogue facts set no `Wiki`), fixed first if so; NuGet's in-memory port tied to the kit host, so check 15 searches NuGet | open.md §2 (RS-32) | Hugging Face's catalogue facts and wiki surfaces, `nugettest`, visibility.md | kit (milliseconds); one integration case only if a leak is found | 1.5 | — |
| **RS-34** | A Bastion engine test failed under load with a TempDir cleanup error: what writes after the test returns, fixed at its cause | FC-50's gate | `internal/bastion/engine/` (tests) | unit (milliseconds) | 0.5 | — |
| **RS-35** | A Bastion's catalogue asks for a version's documentation tree only where it exists (RS-33's `Wiki` for Hugging Face made every public model ask) | open.md §2 (RS-33) | `internal/bastionmain/catalogue/` | unit (milliseconds) | 0.5 | — |
| **RS-36** | The render harness's `standing()` waits for what an animation's end begins also when the animation ended during its quiet watch (WebKit, chain 17's run) | open.md §3 | `web/e2e/renders/settle.ts`, `requests.spec.ts`, build-and-test.md | the fixtures job (seconds) | 1 | — |
| **RS-37** | A Bastion's fill owns its request before the client can cancel it (RS-34's finding: `take` ignored its `ok`) | open.md §2 (RS-34) | `internal/bastion/engine/` | unit (milliseconds) | 1 | — |
| **RS-38** | Hugging Face's side tables after a restore and a journal replay; its lookup by SHA-256 and `ListChildFoldersDirect` measured with `EXPLAIN`, indexed only if they scan | open.md §2 (FC-12), §1 item 4 (M8-L2) | `internal/formats/huggingface/`, its queries, `files.sql` | integration `huggingfacelocal` (one case extended, seconds) | 1 | — |
| **RS-39** | The model check's scanner slot measured with model files of 1, 4 and 8 GB: the walk's throughput, how long it holds the slot, whether a second upload waits; a fix only if the numbers show one | open.md §2 (HF-6) | `internal/malware/` | a measurement, written down | 1 | — |
| **RS-40** | A cleanup rule's dry run and run report name why each version a rule matched was kept: latest, the format's protection with its detail, a person's exception | open.md §2 (FC-21) | `internal/cleanup/`, its API and screens | unit, API, component, renders | 2 | — |
| **RS-41** | A namespace block keeps the bare namespace, a level and the site link from the upstream (H-2470, H-2469, H-3485); the effective read's explanation of an external-marking group (H-2740) | the sweep (S2) | `internal/remotecuration/`, `internal/authz/explain_service.go` | unit (milliseconds) | 1.5 | — |

Builder-days [I]: lane A 12.5, lane B 12, lane C 12.5, lane D 13; 50 in all. The table lists the packages in lane order. Every package updates the developer page, the manual page and the spec text its change reaches in the same change,
and lands with its renders looked at in both schemes, wide and narrow.

## The order: four builders, no file owned twice at once

| Builder | Packages, days from 0 [I] | Waits for |
|---|---|---|
| A · the upstream path | RS-1 (0 to 2.5), RS-2 (2.5 to 4), RS-3 (4 to 7), RS-4 (7 to 10), RS-5 (10 to 11.5), RS-6 (11.5 to 12.5) | RS-2 before M8-P5; RS-4 after M8-P3; RS-5 after M8-P1 |
| B · the repository model and files | RS-7 (0 to 2), RS-8 (2 to 3.5), RS-9 (3.5 to 4.5), RS-10 (4.5 to 7), RS-11 (7 to 10), RS-12 (10 to 12) | RS-11 and RS-12 after M8-P1 |
| C · operations and the chart | RS-13 (0 to 2), RS-14 (2 to 3.5), RS-15 (3.5 to 5), RS-16 (5 to 8), RS-17 (8 to 10.5), RS-18 (10.5 to 12.5) | RS-17 after RS-3 |
| D · identity, Bastion, kit, renders | RS-19 (0 to 3), RS-20 (3 to 5), RS-21 (5 to 7.5), RS-22 (7.5 to 8.5), RS-23 (8.5 to 10), RS-24 (10 to 11.5), RS-25 (11.5 to 13) | RS-23 after M8-P3; RS-24 after UT-11 and FU-7 |

**The first four:** RS-1, RS-7, RS-13, RS-19. None waits for anything; none touches M8's, UT-11's, UT-12's or FU-7's files.

Where two lanes' packages run at the same time and meet [I]:

- RS-14 (C, days 2 to 3.5) and RS-4 (A, days 7 to 10) both change `remote-cache.ts`; the lanes keep them apart in time.
- RS-3 (A, days 4 to 7) changes `deploy/helm` before RS-17 (C) starts at day 8.
- RS-1 resolves the `system` proxy inside the outbound factory, so it changes nothing in `internal/ci` while RS-19 owns it, and nothing
  in `internal/vuln`.
- RS-2, RS-13, RS-14 and RS-16 each add a file of their own under `internal/api/v1`; RS-13 and RS-16 may add a constant to
  `internal/cluster/areas.go`, an append between its markers.

**Shared, merged by the lander:** [api/openapi.yaml](../../../api/openapi.yaml) and its embedded copy with the generated types,
`web/src/locale/messages.de.xlf`, the web's generated schema, `internal/config/schema.json`, the spec pages, the admin navigation,
`test/integration/weights.txt`, and the migrations, numbered at landing (RS-1, RS-2, RS-3, RS-16 and perhaps RS-10 add one).

## The tests and what they cost in CI

| Tier | This plan [I] | Every push gains [I] |
|---|---|---|
| Unit | about 9 s of package time over the packages | under 3 s of the unit job |
| Kit | three checks: nested resolution (RS-11), pass-through of a format that opts in (RS-4), a file property outside the prefix (RS-23); milliseconds per format | nothing measurable |
| Chart | the Gateway, the Service values, the extension points, the Secret's mount: about 3.5 s | about 3.5 s of the chart job |
| Integration | `proxy` about 4 s (RS-1 2, RS-3 1, RS-14 1), `upstream` 2, `genericremote` 1, `cleanup` 1, `repository` 2, `virtual` 3.5, `files` 2.5, `server` 6, `backup` 1, `ci` 1.5, `login` 0.3, `bastion` 3.5; payloads bytes to kilobytes, a test-made certificate | about 28 s summed, spread over the shards by `weights.txt`; the most one shard gains is `server`'s 6 s |
| e2e | none: a proxy, a certificate, a header, pass-through, the offline switch, a batch, nesting, compression and a Bastion's bound path are the same for every client and shown in process | 0 |
| Renders | about 18 new states, about 3 runner-minutes | only in the selection of a push that changes those screens; RS-25 then cuts one settle of every state |
| Nightly | nothing new; R-HA-026's drill is a measurement run once (RS-18) | 0 |

**With 25 formats:** nothing in this plan grows with the number of formats but the three kit checks (milliseconds each) and a
format's one-line opt-in to pass-through. No new set, no new leg, no client image.

## Screens

| Screen | Plain path | Details on demand | Package |
|---|---|---|---|
| Settings › Outbound proxies | the list (name, address, default for); **New outbound proxy**: address, user, password, default for | bypass hosts | RS-1 |
| A remote's upstream settings | the proxy as a value in the field: "Installation default" | a named proxy, a client certificate, custom headers under **Advanced settings** | RS-1, RS-3 |
| Settings › Client certificates | the list by name and expiry date; **New client certificate** | the fingerprint in the details, with a copy action (R-UI-283) | RS-3 |
| A remote's cache settings | **Store artifacts** on, as the field's value | pass-through, with the sentence of what stops working | RS-4 |
| Settings › Storage › Offline | the switch with a reason; the confirmation "every remote repository stops fetching" | — | RS-2 |
| New repository | **New npm repository set**: a local, a remote of a well-known upstream (one click), a virtual over both | the three keys | RS-8 |
| A virtual's members | virtual repositories of the format offered; the effective members with their chain | — | RS-10 |
| Files search | a property field `key=value` | — | RS-12 |
| A remote's page | **Invalidate cache** with a confirmation | prefix and scope | RS-14 |
| A project's CI | **Provisioning pipeline**: the Owner picks a pipeline | — | RS-19 |
| Every page | a non-modal dialog before the session expires: **Sign in again** | — | RS-20 |
| Settings › Authentication | the lock state with **Unlock** beside it; the sentence on what belongs to the identity provider | — | RS-20 |

Every list grows the page (R-UI-215), every load shows the spinner (R-UI-217), a view the server changes reads itself again
(R-UI-213), no hash names anything (R-UI-283), a title names the thing.

## Platform parts the formats' plan needs

| Their item | The platform part | Where | Meets |
|---|---|---|---|
| A cleanup rule may remove the commit a Hugging Face ref names | a protection kind for stored refs in the cleanup contract, with its ADR | `internal/formats` (contract), the cleanup | contract.txt with M8-P3, M8-P6 and RS-4 |
| HF-12: a probe of one file | a one-file mark on `formats.Probe` and the kit's hand-off | checks_plan.go lines 640 to 680 | RS-23's kit check: one after the other |
| A failing model card fails the whole download | an optional flag on `formats.Path` in the download-ahead engine | the download-ahead engine | — |
| Q-TF-82 | the package search intersected with the wiki permission R-AUTHZ-034: RS-30 (Ansible's documentation search asks it already) | `internal/packages/view` and the search | RS-6's `suggest.go` |
| A NuGet folder delete answers `409 generated_item` | R-STOR-018's folder delete takes a generated item with its source, or the `.nuspec` becomes an ordinary item as PyPI's `.metadata` did (Q-PYPI-27) | `internal/items`, `internal/files/delete.go` | M8-P1 owns both: after M8-P1 |
| The Bastion names and dates no Hugging Face commit | `committedAt` and refs in the Bastion's version list | `internal/bastion` | RS-21 and RS-22: one after the other |
| Pass-through for a format | the descriptor facet of RS-4 and a line in the format's descriptor | the format's directory | RS-4 makes generic's line |
| Debian's nested virtual (debian.md, Deferred) | RS-11 makes `deb_virtual.sql` read the effective members | the query file | debian.md's Deferred line moves with RS-11 |
| Ollama's H-3118 (ollama.md line 822, Deferred) | RS-21 builds it | `internal/bastion` | ollama.md's line moves with RS-21 |

## Not begun, for the owner's word

| Topic | Spec | Why not here |
|---|---|---|
| Webhooks | R-OPS-035 to 044, R-API-041, R-UI-039, R-OPS-019's `webhook-retention` | open.md's global features kept for later (2026-12-06) |
| Configuration as code | R-OPS-029 to 032, R-API-044, R-HA-030's `bootstrap.existingConfigMap`, a bundle's `configExport` | the same |
| Build metadata | R-AUTHZ-027, R-STOR-043, R-API-042, R-API-043, R-UI-040 | the same; `builds.md` to write |
| Notifications, outgoing mail, the e-mail invitation | R-OPS-033, Q-UI-585 | the same |
| Curation policies, risk facts as conditions | FULL.md M12, block E | the same; a spec page to write |
| The separate content origin | R-ARCH-029, R-HA-055, R-UI-008's embedded images | the same |
| Repository caps | Q-STOR-643 | the same |
| The rest of M6 | R-NPM-037, R-NPM-034, R-NPM-035, R-NPM-022, R-NUGET-023's `upstream`, R-VULN-032, the rebuild of R-REPO-016 (R-API-024, R-OPS-022) | the same list names it; a format's, so the formats' plan says whether today's order pulls it |
| GitLab subgroup IDs | FULL.md M10 | his "to be discussed" |
| Block E's ⚪ items | replication, a query language, further back ends, the e-mail of expiring tokens, TLS from the edge to the pods, standby reads, autoscaling, export and import, build promotion, further curation conditions, the `CI_JOB_TOKEN` fallback | nobody began them |
| Block G's ⚪ items, provenance levels | FULL.md G | not begun; parked |
| Importers of PyPI, Helm, OCI, Go and Maven | none: import.md's scope is npm, NuGet and Ansible Galaxy | specified nowhere |
| The parked hardenings and format features | [decisions-13-plus.md](decisions-13-plus.md), [decisions-54-plus.md](decisions-54-plus.md) | parked is not decided |
| Microsoft updates (W-42) | [w42-plan.md](w42-plan.md) | parked |

## Waiting for the owner

open.md §4, by name: "Scan everything again" on his installation; the provider's publish to his installation (TFP-6); a Hugging Face
account for one live probe; a person on Windows for NuGet's rows; a Red Hat offline token; a second store connection on his cluster;
the upload limit figures, the logo requests, Ansible's vulnerability checks, W-42 and Entra, by his word later; runner evidence of his
runners' cluster; the size of his runner pool. And from §3: the browser libraries of his runner image.

## Watches

The run records of §3; `quader-it3`; `covermerge`; the database's 503 under load; KillNine's step 4; Code Linting's limit and four runs
at once with PostgreSQL's SSL error; `shadow_check_unavailable`; the measurements to repeat; the events seen once; the pickle
recognition and the model check's scanner slot (measurements); Rekor v2. Each stays a watch until it recurs or a measurement shows a
cause. The derived nightly minutes are the lander's after the first nightly.

## Corrections for the lander

| Where | Said | Read on 2026-12-13 | Who corrects |
|---|---|---|---|
| FULL.md A | import open for Ansible Galaxy and e2e rows | built; the rows are dropped (RS-9) | the lander: 🟢 |
| FULL.md E | signed links 🟡, connections 🟡, encryption ⚪ | all three built [V] (`internal/downloadlinks`, `internal/blob/connections.go`, `internal/blob/blobcrypt`) | the lander: 🟢 |
| open.md §3 | the content blob's commit makes nothing due | no work (above) | the lander: close |
| api-and-ui.md's status | R-API-048, R-UI-028 not built | built | RS-9 |
| storage.md's status | does not except R-STOR-008 | not built | RS-9 until RS-12 |
| operations-and-observability.md's status | does not except R-OPS-012 | its API is not built | RS-9 until RS-13 |
| signatures.md's status | R-SIG-028's cases not built | built (`TestR_SIG_028_…`) | RS-9 |
| vulnerability-scanning.md line 1143 | Q-CUR-22 not built | built: `NoClient` ([enforce.go](../../../internal/vuln/enforce/enforce.go) line 209) | RS-9 |
| vulnerability-scanning.md line 7571 | the cleanup of R-REPO-046 is not built | its files' cleanup is built; the metadata entries are RS-5's | RS-9 |
| identity-and-authentication.md line 7354 | the command-line logins are not built | built (`/api/v1/auth/device/*`; the page's status says built) | RS-9 |
| ha-and-helm.md's status | R-HA-013's CI matrix among the unbuilt | decided not to build (Q-ARCH-219 (b)) | RS-9 |

## Questions for the owner

None open. What could have been asked follows from his rules or the spec, and is decided in the package that meets it:

- Pass-through beside a gate that needs a stored copy (RS-4): refused at save; a gate that lets unchecked content through is no gate.
- R-HA-026's drill (RS-18): a measurement run once and an in-process case, by his rule of 2026-11-20 ("A measurement is not a test";
  "once, at the cheapest tier").
- The import's e2e rows (RS-9): dropped by the same rule; an imported version is a published version.
- H-3118 (RS-21): built, by his rule of 2026-11-22 that a Bastion serves every format.
- The exposure fingerprint (RS-6): taken where the listener restricts; an ETag's text is no cost before the first stable release.
- A format whose virtual cannot nest (RS-11) goes to him then, with the options; none is known to be one [I].

## Not verified

- Every builder-day and every second above [I].
- Whether a download answers `503` or `404` for an item whose object has not reached the bucket (RS-18): the code path was not followed.
- Whether Debian's virtual merge works over the effective members unchanged (RS-11).
- The Ollama client's token handshake through a Bastion (RS-21), read in the spec only.
- How the session's expiry is best stated in whoami (absolute and idle expiry), RS-20's choice.
- How the chart's Gateway behaves on a cluster; the plan holds it at the render tier (RS-17).
- Whether the formats' plan also claims H-3000 and H-3118, or Hugging Face's Bastion commits at the same time as RS-21: the two plans
  must not both schedule `internal/bastion` at once.
