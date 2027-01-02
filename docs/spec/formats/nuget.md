# NuGet

Status: built, except R-NUGET-029 (upstream package digests from catalog leaves); R-NUGET-025's reindex re-parses a local repository's
packages, and a remote's cached packages are not re-parsed by its decision (Q-NUGET-182, H-2891); R-NUGET-035 (the upstream catalogue and the delivery rules of a remote,
[remote-curation.md](../remote-curation.md)) is built. NuGet v2 (R-NUGET-040 to R-NUGET-052, Q-NUGET-216 to Q-NUGET-232, H-4195,
H-4199, H-4201, H-4202) is specified on 2026-12-18; the leaf that reads its queries and writes its documents is built (NV2-1), R-NUGET-048's
kinds and what R-NUGET-049 stores are built (NV2-3), the v2 feed of a local repository is built (NV2-2: R-NUGET-040, R-NUGET-042 to
R-NUGET-044 and R-NUGET-050 for a local repository, R-NUGET-041 but `LastEdited`), a remote of a v2 upstream is built (NV2-4), and the v2
feed of every remote and every virtual repository is built (NV2-5: R-NUGET-040 to R-NUGET-045 for every class, R-NUGET-047), the presets,
advisories and mirror discovery of the PowerShell Gallery and Chocolatey are built (NV2-6: R-NUGET-046, R-NUGET-051, R-NUGET-045's mirror),
so are their clients' setup and screens (NV2-7: R-NUGET-048), the v2 cases of the end-to-end set (NV2-8: R-NUGET-052) and the screens, the
`.nuspec` and the fills of a v2 remote as a v3 remote's (NV2-FOLLOW: R-NUGET-045); not built is `LastEdited` of R-NUGET-041: every
requirement names the package of [nuget2-plan.md](../../projektplan/plans/nuget2-plan.md) that builds it (`NV2-<n>`); facts marked [V] were
read in the code at `8433f3b44`, the clients' requests were logged on 2026-12-18 against a stand-in feed (marked [V-run])

This page specifies how Quader serves NuGet packages: the NuGet v3 server API for local, remote
and virtual repositories under `/api/nuget/<projectKey>/<repoKey>/`, package ingestion and `.nuspec` parsing,
version normalization and SemVer 2.0.0 handling, the NuGet additions to the storage schema, push,
unlist, relist and delete, symbol packages and the symbol server, proxying nuget.org with URL
rewriting, merging of members in virtual repositories, the NuGet side of client authentication and
authorization, client compatibility, NuGet on interchangeable replicas with and without Valkey,
pushes across drains and retries, NuGet data in backups and restores, and the acceptance tests; and the NuGet v2 (OData) feed of
the same repositories under `/api/nuget/<projectKey>/<repoKey>/v2`, which PowerShell's PSResourceGet and PowerShellGet and the
Chocolatey CLI read and publish to, with the PowerShell Gallery and Chocolatey's community repository as upstreams (R-NUGET-040 to
R-NUGET-052, P2 by INV-14). Mechanisms shared by all formats are owned by other pages and
only refined here: repository model, virtual resolution and the pull-through proxy by
[repositories-and-proxy.md](../repositories-and-proxy.md); items, blobs, uploads and the trash can
by [storage.md](../storage.md); credentials by
[identity-and-authentication.md](../identity-and-authentication.md); permissions and package
ownership by [authorization.md](../authorization.md); audit and metrics by
[operations-and-observability.md](../operations-and-observability.md); roles, caches, Valkey and
the request lifecycle by [architecture.md](../architecture.md); the backup format and the restore
procedure by [backup-and-restore.md](../backup-and-restore.md); endpoints, their base URLs,
accepted credentials and exposure rules by [endpoints.md](../endpoints.md), whose exposure adapter
R-NUGET-034 implements.

Covers: this page draws on [formats/nuget.md](../../features/formats/nuget.md) (`PKG-NUGET-*`),
[remote-repositories.md](../../features/remote-repositories.md) (`RMT-*`) and
[repositories.md](../../features/repositories.md) (`REPO-*`), and for single entries on
[ui-inventory.md](../../features/ui-inventory.md) (UI-025),
[formats/README.md](../../features/formats/README.md) (FMT-011, FMT-012),
[api-content-operations.md](../../features/api-content-operations.md) (API-040),
[identity-and-access.md](../../features/identity-and-access.md) (IAM-005, IAM-022 to IAM-024),
[access-tokens.md](../../features/access-tokens.md) (TOK-034) and
[beyond-baseline.md](../../features/beyond-baseline.md) (BEYOND-028).

External reference: the NuGet server API as documented by Microsoft
([API overview](https://learn.microsoft.com/en-us/nuget/api/overview),
[implementation guide](https://learn.microsoft.com/en-us/nuget/api/implementation-guide)) is
normative wherever this page does not say otherwise.

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<base>` | Quader's configured public base URL ([architecture.md](../architecture.md)); `https://quader.example.com` in examples (# example) |
| `<feed>` | `<base>/api/nuget/<projectKey>/<repoKey>/v3`, the v3 root of one repository |
| `<v2feed>` | `<base>/api/nuget/<projectKey>/<repoKey>/v2`, the v2 (OData) root of the same repository (R-NUGET-040) |
| `{lower_id}` | package ID lowercased (R-NUGET-003) |
| `{lower_version}` | normalized version, lowercased, without build metadata (R-NUGET-003) |
| `$TOKEN` | a Quader token (`qdr_pat_…`, `qdr_sat_…` or `qdr_cit_…`, INV-8) |

Project and repository keys used in examples (# example): the project `web` with `nuget-local` (local),
`nuget-org` (remote of nuget.org) and `nuget-all` (virtual over both, deploy target `nuget-local`). A repository
named outside its project is written `<projectKey>/<repoKey>` (`web/nuget-local`).

## Requirements

### R-NUGET-001 · NuGet repositories and endpoint layout
Priority: **MVP** · Covers: PKG-NUGET-001, PKG-NUGET-002, PKG-NUGET-003, REPO-005

Quader MUST offer the format `nuget` for all three repository classes of INV-5. Every NuGet
repository speaks the NuGet v3 protocol at `<feed>` and the NuGet v2 protocol at `<v2feed>` (R-NUGET-040, P2; built for a local repository, NV2-2), both
for the same packages; there is no per-repository protocol switch
([Q-NUGET-216](#q-nuget-216--nuget-v2-is-a-second-protocol-of-the-format-nuget-not-a-format-of-its-own)).

Format registration (R-REPO-003 in [repositories-and-proxy.md](../repositories-and-proxy.md)):
name `nuget`; classes `local`, `remote`, `virtual`; protocol base path template `/api/nuget/{project}/{key}/`;
three upstream presets ([R-REPO-062](../repositories-and-proxy.md#r-repo-062--upstream-presets-of-a-format)): nuget.org (`nuget-org`, `https://api.nuget.org/v3/index.json`, the default), with the
extra hosts `*.nuget.org` and `*.blob.core.windows.net`, no credential (R-NUGET-014, R-NUGET-022), and the PowerShell Gallery and
Chocolatey's community repository of R-NUGET-046; default metadata
period 300 s and not-found period 1800 s (R-NUGET-015); pattern subject `name` (R-REPO-005);
priority members (R-REPO-022), pin rules and namespace claims (R-REPO-023) supported; package
name = package ID, lowercased as R-NUGET-003 defines `lower_id`; package-document path
`{lower_id}/index.json`, the flat-container version list, whose existence upstream stands for the
ID's existence (used by the gone rule of R-REPO-029 and the shadowing probe of R-REPO-048);
request descriptors as in R-NUGET-015, where symbol files carry a routing name derived from the file
name in the symbol key.

The skeleton of the format (phase 4, WP3.1c) registers the class `local` alone; `virtual` joined with its
adapter (WP3.2c, Q-NUGET-56) and `remote` joined with its adapter, each in the change that wrote the
adapter (Q-NUGET-28), and the format enums of the management API follow the registry (Q-API-190). Two kinds of path meet in the format
and are never mixed: the *protocol path* a client requests below `/api/nuget/<projectKey>/<repoKey>/`
(`v3/flatcontainer/acme.widgets/index.json`) and the *canonical path* of an item or a cache entry
(`acme.widgets/index.json`, R-NUGET-005, R-NUGET-015). The routes match protocol paths; the descriptors
(`Classify`) and the package-document path speak canonical paths (Q-NUGET-29).

Endpoint layout. All protocol resources of one repository MUST live below `<feed>/`, so that
NuGet 6.7 and later, which pre-authenticate only URLs in or below the directory of an
authenticated URL, send credentials without a 401 round trip per resource
([implementation guide](https://learn.microsoft.com/en-us/nuget/api/implementation-guide)). The .NET SDK 10.0.403 of the
acceptance suite draws that round trip all the same (R-NUGET-012).

| Resource | Path | Methods | Local | Remote | Virtual | Requirement |
|---|---|---|---|---|---|---|
| Service index | `<feed>/index.json`, also `<feed>/` and `<feed>` | GET, HEAD | yes | yes | yes | R-NUGET-002 |
| Package content (flat container) | `<feed>/flatcontainer/` | GET, HEAD | yes | yes | yes | R-NUGET-008 |
| Package metadata, SemVer 1 hive, uncompressed | `<feed>/registration/` | GET, HEAD | yes | yes | yes | R-NUGET-009 |
| Package metadata, SemVer 1 hive, gzip | `<feed>/registration-gz/` | GET, HEAD | yes | yes | yes | R-NUGET-009 |
| Package metadata, SemVer 2 hive, gzip | `<feed>/registration-semver2/` | GET, HEAD | yes | yes | yes | R-NUGET-009 |
| Search | `<feed>/search` | GET, HEAD | yes | yes | yes | R-NUGET-010 |
| Autocomplete | `<feed>/autocomplete` | GET, HEAD | yes | yes | yes | R-NUGET-011 |
| Package publish | `<feed>/package`, `<feed>/package/{id}/{version}` | PUT; DELETE, POST | yes | no | with deploy target | R-NUGET-006, R-NUGET-007 |
| Symbol package publish | `<feed>/symbolpackage` | PUT | yes | no | with deploy target | R-NUGET-020 |
| Symbol server | `<feed>/symbols/` | GET, HEAD | yes | yes | yes | R-NUGET-021, R-NUGET-022 |
| Vulnerability information (P1) | `<feed>/vulnerabilities/` | GET, HEAD | no | yes | yes | R-NUGET-023 |
| The v2 (OData) feed (P2) | `<v2feed>`, `<v2feed>/…` | GET, HEAD, PUT, DELETE | yes | yes | yes | R-NUGET-040 |

- The service index MUST be answered with an identical body at all three spellings, without a
  redirect: clients are configured both with and without the trailing `index.json`.
- Any other path under `/api/nuget/<projectKey>/<repoKey>/` MUST answer 404 with code `nuget_unknown_path`
  and a message naming the repository's v3 service index URL and its v2 feed URL. This covers a path below neither root (the
  repository's base address itself, `FindPackagesById()` or `api/v2/…` directly below it) and every v2 path R-NUGET-040 does not
  serve. The code `nuget_v2_unsupported` and its message are removed (`Match` of [match.go](../../../internal/formats/nuget/match.go),
  `unknownPathMessage` of [errors.go](../../../internal/formats/nuget/errors.go)).
- An unknown project or repository key answers 404, and so does a project the caller cannot see, exactly like a
  missing repository; `/api/nuget/<projectKey>` alone (one segment after the format) answers 404, and a `%` in the
  project or repository segment is refused ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-002).
  A key of a repository with another format answers 404 with a message saying that the repository is not a NuGet
  repository.
- Every URL Quader puts into a NuGet document MUST be absolute, built from `<base>`
  (R-REPO-043), and MUST point at the repository the request addressed. A virtual repository never
  exposes member URLs, a remote repository never exposes upstream URLs for resources clients fetch
  next (R-NUGET-015).
- Raw file access (`/files/<projectKey>/<repoKey>/<path>`, INV-6) uses the storage layout of R-NUGET-005.

Acceptance criteria:

- `curl -sf -u x:$TOKEN <feed>/index.json`, `<feed>/` and `<feed>` return byte-identical bodies
  with status 200.
- `curl -i "<base>/api/nuget/web/nuget-local/FindPackagesById()?id='Acme.Widgets'"` returns 404 `nuget_unknown_path` whose
  body contains `<base>/api/nuget/web/nuget-local/v3/index.json` and `<base>/api/nuget/web/nuget-local/v2`
  (`TestR_NUGET_001_AnUnknownPathAnswersWithBothRootsOfTheAddressedRepository`).
- `curl -i <base>/api/nuget/web/nope/v3/index.json`, the same for a project that does not exist
  (`<base>/api/nuget/nope/nuget-local/v3/index.json`) and `curl -i <base>/api/nuget/web` each return 404.
- Every `@id` in the service index of `nuget-local`, `nuget-org` and `nuget-all` starts with that
  repository's own `<feed>/`.
- `curl -s <base>/api/v1/formats` lists `nuget` with the upstream preset above.

### R-NUGET-002 · Service index and HTTP conventions
Priority: **MVP** · Covers: PKG-NUGET-041, PKG-NUGET-043, PKG-NUGET-044

The [service index](https://learn.microsoft.com/en-us/nuget/api/service-index) MUST carry
`"version": "3.0.0"` and one entry per resource type. Because a client only looks up the `@type`
values it knows, each resource MUST be listed under every alias in the table.

| Resource | `@type` values listed | Path |
|---|---|---|
| Package content | `PackageBaseAddress/3.0.0` | `<feed>/flatcontainer/` |
| Package publish | `PackagePublish/2.0.0` | `<feed>/package` |
| Symbol package publish | `SymbolPackagePublish/4.9.0` | `<feed>/symbolpackage` |
| Metadata, SemVer 1, uncompressed | `RegistrationsBaseUrl`, `RegistrationsBaseUrl/3.0.0-beta`, `RegistrationsBaseUrl/3.0.0-rc` | `<feed>/registration/` |
| Metadata, SemVer 1, gzip | `RegistrationsBaseUrl/3.4.0` | `<feed>/registration-gz/` |
| Metadata, SemVer 2, gzip | `RegistrationsBaseUrl/3.6.0` | `<feed>/registration-semver2/` |
| Search | `SearchQueryService`, `SearchQueryService/3.0.0-beta`, `SearchQueryService/3.0.0-rc`, `SearchQueryService/3.5.0` | `<feed>/search` |
| Autocomplete | `SearchAutocompleteService`, `…/3.0.0-beta`, `…/3.0.0-rc`, `…/3.5.0` | `<feed>/autocomplete` |
| Vulnerability information (Quader's data, R-VULN-018; the upstream's, R-NUGET-023) | `VulnerabilityInfo/6.7.0` | `<feed>/vulnerabilities/index.json` |
| README template (P1) | `ReadmeUriTemplate/6.13.0` | `<feed>/flatcontainer/{lower_id}/{lower_version}/readme` |

- Publish and symbol publish entries appear only on local repositories and on virtual
  repositories with a deploy target (R-NUGET-019). Remote repositories never list them.
- Autocomplete and the README template are listed in every class; the vulnerability entry only when R-NUGET-023 has data to offer.
  From M4b the vulnerability entry is listed on every repository class, local included, while
  `nuget.vulnerabilityInfo` is `local` and Quader's NuGet advisory data is complete
  ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-018).
- Resources the protocol defines but Quader does not implement (catalog, repository signatures,
  package details, owner details, report abuse) MUST NOT be listed. The repository signatures resource stays unlisted also once
  signatures are verified: it names the certificates a source signs with itself, and Quader signs no NuGet package
  ([signatures.md](../signatures.md) Q-SIG-36); also with stage 2 a package's bytes are never countersigned, and its receipt attestation
  is served by the management API (R-SIG-044, R-SIG-054).
- The service index is rendered by `nuget.ServiceIndex` from the repository's base URL, key and class
  alone. The MVP resources of the table are listed and served; the routes of an operation that is not built (the
  symbol server, P1) answer 501 `nuget_not_implemented` (Q-NUGET-32). Listing autocomplete raised `RenderVersion` to 3, so a client's
  cached service index is not confirmed by a `304` (Q-NUGET-9).

HTTP conventions for every NuGet endpoint:

- GET and HEAD are supported on every read resource; HEAD returns the GET headers without a body.
- JSON responses use `Content-Type: application/json; charset=utf-8`. Unknown query parameters
  are ignored.
- Rendered documents (the service index, the flat-container version list and the registration
  documents) carry a weak `ETag`, `W/"…"` (Q-NUGET-9); `If-None-Match` with a matching value
  answers 304, because it uses the weak comparison
  ([RFC 9110, section 13.1.2](https://www.rfc-editor.org/rfc/rfc9110#section-13.1.2)). The value
  covers the NuGet plug-in's render version and the document's inputs:
  - from local rows: the package's `packages.rev_seq` ([architecture.md](../architecture.md)
    R-ARCH-009), the hive and `<base>`;
  - for remote documents: the stored upstream document's digest and the serving address
    (R-REPO-043);
  - through a virtual repository: the lower-case ID and the fingerprint of the members that
    contribute to it (R-REPO-020's fingerprint, taken after permission filtering and after the pin
    rules and claims of R-NUGET-017), the `rev_seq` of every eligible local member and the stored
    digest of every contributing remote document. A push to a local member therefore changes the
    virtual document's ETag, and so does a claim or pin rule that drops a member for the ID without
    any push; two IDs whose merges have one fingerprint keep two values (Q-NUGET-87);
  - for the service index: the repository's `serving_version` and `<base>`; for a
    remote or virtual repository in mode `upstream` also the stored digests of the upstream service indexes and the
    member fingerprint that decide whether the vulnerability entry is listed (R-NUGET-023); in mode
    `local` whether Quader's NuGet advisory data is complete, which decides whether Quader's own
    entry is listed (R-VULN-018);
  - for the registration index and pages where Quader's advisory data decides the entries' vulnerabilities: the NuGet data epoch
    and whether the ID is internal for the repository ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-032);
  - for every document: the endpoint of the request and its exposure fingerprint (R-NUGET-034,
    [endpoints.md](../endpoints.md) R-EP-018);
  - on an endpoint with `exposure: rules`, for the documents of local, remote and virtual
    repositories: the SHA-256 of the filtered identity rendering in place of `rev_seq`, of the
    stored upstream digests and of the member fingerprint, which move with versions the endpoint
    hides; the value then moves only with what the endpoint shows (R-NUGET-034, Q-NUGET-87).

  The same value is sent with and without gzip content coding, and replicas of two releases send
  the same value for documents built from the same inputs; RFC 9110 calls such a shared validator
  weak ([section 8.8.1](https://www.rfc-editor.org/rfc/rfc9110#section-8.8.1)). The gzip hives
  answer with `Vary: Accept-Encoding`. A release that must make clients drop documents they cached
  raises the render version. Package files and other stored files keep the strong ETag of
  [storage.md](../storage.md) (R-STOR-012), which `Range` with `If-Range` needs. Search and
  autocomplete responses carry no `ETag`.
- Status codes follow the protocol: 200, 201, 204, 304, 400 invalid parameters or package, 401
  missing or invalid credentials, 403 or 404 per [authorization.md](../authorization.md)
  (R-AUTHZ-016), from M4b 403 `vulnerability_blocked` or `vulnerability_data_missing` for a
  download that [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-015 refuses (body
  of R-VULN-016), 405 operation not offered by this repository class, 409 conflict, 413 too large,
  502 or 503 for upstream and storage failures as [repositories-and-proxy.md](../repositories-and-proxy.md)
  and [storage.md](../storage.md) define them, 507 for a reached quota or capacity limit
  ([storage.md](../storage.md) R-STOR-029, P1).
- `Retry-After` on a NuGet protocol endpoint is at most 30 s (proposed), whatever value the owning
  page computes. The NuGet clients wait for the `Retry-After` of any
  answer before their next attempt, and that wait counts against the one `--timeout` budget of the
  whole command (R-NUGET-032). A longer value would spend a push's budget on waiting, or stall a
  restore for minutes, before the client's last attempt. The cap holds for the refusals of the download limits too
  ([usage-and-limits.md](../usage-and-limits.md) R-LIM-020): a restore whose hourly budget is used up retries within the cap and
  fails with the 429; its reason (`download_limit_reached: The download limit of …`) is in the body, which the clients do not print
  (Gap 1 of that page). The format declares the cap as `catalog.Facts.Bastion.RetryAfterMax`, so a Bastion's own refusals (its
  limits, its block of 15 minutes to 24 hours, its failed-authentication timeout) tell a NuGet client the same 30 s
  ([bastion.md](../bastion.md) R-BAS-091).
- Error bodies on NuGet protocol endpoints are one line of `text/plain; charset=utf-8` in the form
  `<code>: <message>`, using the codes of the owning pages (for example `credentials_required`,
  `invalid_token`, `deny.ownership`, `no_deploy_target`). NuGet clients print status and reason
  phrase; the line serves people using `curl` and the logs. `/files/` and `/api/v1` keep their own
  error format.
- The answers of the three checks of a download (the malware gate, the vulnerability block and the
  signature gate: `malware_found`, `malware_not_checked`, `malware_check_pending`,
  `vulnerability_blocked`, `vulnerability_data_missing`, `signature_not_verified`,
  `signature_check_pending`) also carry their message in the header `X-NuGet-Warning`, as printable
  ASCII on one line ([signatures.md](../signatures.md)
  [Q-SIG-241](../signatures.md#q-sig-241--what-a-client-is-shown-where-it-prints-no-body-of-the-artifacts-refusal)). NuGet's
  clients print that header of any answer as a warning: `dotnet restore` of the .NET SDK 10.0.403
  prints `warning : <message>` before each attempt's status line (measured on 2026-11-23). No
  other error carries it: a restore asks its sources with 404s, and the download limits' 429 is
  Gap 1 of [usage-and-limits.md](../usage-and-limits.md), the owner's to decide. The format declares the header as a replay
  header of its Bastion facts (`X-Nuget-Warning`, [bastion.md](../bastion.md) R-BAS-058), so that a Bastion, which passes an answer
  on with an allowlist of headers, passes the warning of a refused download on to its caller; the text of a forward is the neutral
  one of R-BAS-114. Kit check 19 holds it (`downloadRefusals`, since the day's findings of 2026-11-26, batch B).
- The request headers `X-NuGet-Protocol-Version` and `X-NuGet-Client-Version` are ignored.
  `X-NuGet-Session-Id` is recorded in the request log so the requests of one restore can be
  correlated.

<details>
<summary>Service index of a local repository (sketch)</summary>

```json
{
  "version": "3.0.0",
  "resources": [
    { "@id": "https://quader.example.com/api/nuget/web/nuget-local/v3/flatcontainer/", "@type": "PackageBaseAddress/3.0.0" },
    { "@id": "https://quader.example.com/api/nuget/web/nuget-local/v3/package", "@type": "PackagePublish/2.0.0" },
    { "@id": "https://quader.example.com/api/nuget/web/nuget-local/v3/symbolpackage", "@type": "SymbolPackagePublish/4.9.0" },
    { "@id": "https://quader.example.com/api/nuget/web/nuget-local/v3/registration/", "@type": "RegistrationsBaseUrl" },
    { "@id": "https://quader.example.com/api/nuget/web/nuget-local/v3/registration/", "@type": "RegistrationsBaseUrl/3.0.0-beta" },
    { "@id": "https://quader.example.com/api/nuget/web/nuget-local/v3/registration/", "@type": "RegistrationsBaseUrl/3.0.0-rc" },
    { "@id": "https://quader.example.com/api/nuget/web/nuget-local/v3/registration-gz/", "@type": "RegistrationsBaseUrl/3.4.0" },
    { "@id": "https://quader.example.com/api/nuget/web/nuget-local/v3/registration-semver2/", "@type": "RegistrationsBaseUrl/3.6.0" },
    { "@id": "https://quader.example.com/api/nuget/web/nuget-local/v3/search", "@type": "SearchQueryService" },
    { "@id": "https://quader.example.com/api/nuget/web/nuget-local/v3/search", "@type": "SearchQueryService/3.0.0-beta" },
    { "@id": "https://quader.example.com/api/nuget/web/nuget-local/v3/search", "@type": "SearchQueryService/3.0.0-rc" },
    { "@id": "https://quader.example.com/api/nuget/web/nuget-local/v3/search", "@type": "SearchQueryService/3.5.0" }
  ]
}
```

</details>

API: `GET <feed>/index.json` → 200; permission `read` at repository level (R-NUGET-013). The
service index is the first URL a client fetches, so it is where an unauthenticated client must be
challenged (R-NUGET-012).

Acceptance criteria:

- The service index of `nuget-local` lists exactly the types of the table that are implemented;
  `nuget-org` lists no `PackagePublish/2.0.0` or `SymbolPackagePublish/4.9.0`; a virtual
  repository without deploy target lists neither.
- `curl -sI -H "If-None-Match: <etag>" <feed>/registration-semver2/acme.widgets/index.json`
  answers 304, and the ETag starts with `W/`.
- `curl -I` on every read resource returns the same `Content-Type`, `ETag` and `Content-Length`
  as the corresponding GET, on any replica of the same release (R-NUGET-030).
- After a push of a new version of `Acme.Widgets` to `nuget-local`, a conditional request to
  `nuget-all`'s registration index with the ETag obtained before the push answers 200.
- `Contoso.Util` comes only from `nuget-org` through `nuget-all`. After a claim on `Contoso.*` is
  created for `nuget-local` through the management API, with no push, a conditional request with
  the earlier ETag of `nuget-all`'s version list for `contoso.util` answers 404 (R-NUGET-017), not
  304. With a pin rule that sends `Contoso.*` to `nuget-org` and a local copy of `Contoso.Util`
  2.0.0, adding `nuget-local` to the rule changes the ETag of the version list.

### R-NUGET-003 · Package IDs, versions and normalization
Priority: **MVP** · Covers: PKG-NUGET-008, PKG-NUGET-009, PKG-NUGET-011, PKG-NUGET-042, REPO-030, REPO-031

Package IDs:

- **Local rule.** An ID that enters a local repository (push, upload, copy or move)
  MUST match `^[A-Za-z0-9_]+([.-][A-Za-z0-9_]+)*$` and be at most 100 characters; violations
  answer 400 (Q-NUGET-3). This is NuGet's general ID rule intersected with the restricted ASCII
  set that nuget.org has required for new IDs since 2026-06-15 and for every push since
  2026-07-15, and that `dotnet pack` warns about from .NET 11 on
  ([NU5052](https://learn.microsoft.com/en-us/dotnet/core/compatibility/sdk/11/nuget-pack-nu5052-packageid),
  [announcement](https://github.com/NuGet/Announcements/issues/75)). The announcement's regular
  expression admits `_` only as the first character, while the NU5052 page admits it anywhere;
  Quader follows NU5052, because `_` is ASCII and raises no case-mapping question, and refusing it
  would reject IDs the SDK packs without a warning.
- Dependency IDs inside a `.nuspec` follow the upstream rule below, not the local rule, because a
  local package may depend on a legacy upstream ID. Where Quader would have to lowercase a
  non-ASCII dependency ID to build a URL, it omits that optional URL instead (R-NUGET-009).
- **Upstream rule.** An ID of a package cached by a remote repository (R-NUGET-015) MUST match
  NuGet's general rule `^\w+([.-]\w+)*$`, where a word character is one of the Unicode categories
  L, Mn, Nd or Pc (the .NET definition of `\w`; Go's `regexp` `\w` is ASCII-only and MUST NOT be
  used for it), and be at most 100 characters. A character outside the Basic Multilingual Plane
  is refused, because .NET sees it as two surrogates that `\w` does not match, and so is a trailing
  line feed, which a `$` anchor would let through. This keeps the legacy IDs restorable that nuget.org
  still serves outside the ASCII set (about 119 IDs per the announcement above).
- IDs are case-insensitive. The canonical package name is `lower_id`. For an ID under the local
  rule it is the ASCII-lowercased ID, which equals .NET's `ToLowerInvariant` for ASCII. For a
  cached upstream package it is the ID segment of the request path that filled the cache,
  percent-decoded as UTF-8 with only its ASCII letters lowercased: for non-ASCII characters this is
  the client's own lowercasing, which the upstream accepted. An ID with a character that the
  client's lowercasing would change (a capital letter outside ASCII, U+212A KELVIN SIGN) is in no
  path a client sends; such a path is no resource (404) and asks nothing of the upstream, and a
  forwarded search result with such an ID is removed, because an upstream would lowercase it into
  another ID's while patterns, claims and pin rules compare the name character by character
  (`id.ClientForm`; security audit of the fix wave). A client whose case table leaves such a
  character unchanged cannot restore that legacy ID through Quader: the failure is closed, the
  direction Q-NUGET-3 accepts for a case-table difference. The declared ID MUST equal it once both
  are lowercased character by character with Unicode's simple lowercase mapping, as .NET's
  `ToLowerInvariant` lowercases an ID into its path, and the rows of the cached package take the path's
  ID (R-NUGET-015, Q-NUGET-84). Quader never lowercases a non-ASCII ID to build a name or a URL, so no ID
  can map to different URLs on client and server. A cached package whose ID violates the local rule
  cannot be copied or moved into a local repository (400). [authorization.md](../authorization.md)
  compares name patterns against `lower_id`.
- The package's display name is the casing of the version that created the `packages` row; it does
  not change on later pushes in other casing, which are accepted (Q-NUGET-5). Every version keeps
  the casing of its own `.nuspec` in its catalog entry, and a search shows a package under the ID its latest visible version
  declares (R-NUGET-010, [Q-NUGET-27250](#q-nuget-27250--a-search-shows-the-id-as-the-latest-version-the-caller-may-read-declares-it)).

Versions. NuGet versions are `Major[.Minor[.Patch[.Revision]]][-Prerelease][+Metadata]`
([package versioning](https://learn.microsoft.com/en-us/nuget/concepts/package-versioning)).
Quader keeps three forms per version:

| Form | Rule | Example for input `01.2.0.0-RC.1+sha.9f2c` | Used in |
|---|---|---|---|
| Original | verbatim from the `.nuspec` | `01.2.0.0-RC.1+sha.9f2c` | stored only |
| Full normalized | leading zeros removed from numeric parts, at least three numeric parts, fourth part only when non-zero, pre-release label in original case, build metadata kept | `1.2.0-RC.1+sha.9f2c` | registration catalog entries, search `version` and `versions[].version` |
| URL form | full normalized, lowercased, build metadata removed | `1.2.0-rc.1` | URLs, flat container version list, registration page bounds, duplicate detection, canonical paths |

- Every Quader NuGet repository is normalized; there is no non-normalized mode and no creation
  option for one. Consequences: the flat container is always offered; the compatibility rules
  between normalized and non-normalized repositories (copy, move, virtual membership, upstream
  pairing) hold by construction; a normalization migration is not needed (see
  [Deferred](#deferred)).
- Two versions are equal when their URL forms are equal. `1`, `1.0`, `1.0.0` and `1.0.0.0` are
  one version; `1.0.0-beta` and `1.0.0-Beta` are one version; `3.0.0+a1` and `3.0.0+b2` are one
  version.
- A zero fourth part and build metadata are both dropped from the URL form, whatever their
  combination: `2.5.1.0+sha.9f2c` has the URL form `2.5.1`, is stored at
  `{lower_id}/2.5.1/{lower_id}.2.5.1.nupkg` and appears as `2.5.1+sha.9f2c` in catalog entries and
  search. No stored path or file name keeps a zero fourth part or build metadata; the original
  string survives only in `nuget_version.original_version`.
- A version string that NuGet cannot parse answers 400 on every ingestion path. A valid version
  is stored normalized; build metadata is never a reason to reject.
- Ordering follows SemVer 2.0.0 precedence with NuGet's extensions: an optional fourth numeric
  part, and pre-release identifiers compared case-insensitively. A release sorts above its
  pre-releases; numeric identifiers compare numerically and below alphanumeric ones.
- Each version stores a byte-comparable `sort_key` so PostgreSQL can order versions and pick the
  latest: four 4-byte big-endian numeric parts; then `0xFF` for a release, or for a pre-release per
  identifier `0x01` + one length byte + decimal digits (numeric) or `0x02` + lowercased ASCII +
  `0x00` (alphanumeric), terminated by `0x00`. An identifier is numeric when it consists of ASCII
  digits and its value is at most 2147483647 (so at most ten digits); a longer digit string is
  compared as text among the alphanumeric identifiers, as NuGet does. The key order is the
  version order: equal keys mean the same version, which are exactly the versions with one URL form.
- Accepted grammar (the one of `NuGet.Versioning`): white space around the string and around a
  numeric part is ignored; one to four numeric parts of ASCII digits, each at most 2147483647,
  leading zeros allowed; an optional pre-release label after the first `-` and optional build
  metadata after the first `+`, each a list of dot-separated, non-empty identifiers of
  `[0-9A-Za-z-]`; a numeric pre-release identifier has no leading zero (`1.0.0-01` is refused,
  `1.0.0-0` is valid). A version string is at most 255 bytes, as given and normalized
  (Q-NUGET-21). A pre-release identifier of `-` and digits, such as `1.0.0--5`, is ordered as
  text, not as a negative number (Q-NUGET-22).
- Requests that carry an ID or version in the path (flat container, registration, publish) MUST
  accept any casing and any non-normalized spelling of the version and resolve it through the URL
  form; responses equal those for the canonical URL (no redirect).
- Dependency version ranges are parsed with NuGet's range grammar (`1.0`, `[1.0,2.0)`, `(,1.0]`,
  `[1.0]` and so on); an unparseable range answers 400. A bare version is a minimum, inclusive
  (`2.0` is `[2.0.0, )`); `[1.0]` is the only single-version bracket form; an empty side is
  unbounded; at least one bound is required; the minimum must not be above the maximum; equal
  bounds need the same bracket kind on both sides. Floating versions (`1.0.*`, `*`) are refused
  (Q-NUGET-20). The normalized text of a range is NuGet's, for example `[1.0.0, 2.0.0)`.
- Conformance: the version parser, normalizer, comparer and range parser MUST agree with the
  `NuGet.Versioning` library on a committed golden-vector file (accept or reject, URL form, full
  normalized form, ordering of every pair, range bounds and the versions a range admits). The
  vectors are generated by a small .NET 10 program (`tools/nugetvectors`) referencing a pinned
  `NuGet.Versioning` version; CI regenerates them and fails on drift. The implementation is
  `internal/formats/nuget/version` (versions, `sort_key`, ranges) and `internal/formats/nuget/id`
  (ID rules); the vectors also hold the ID cases, evaluated with .NET's regular expression
  engine. The differences from the library are exactly the decisions Q-NUGET-21 and Q-NUGET-22.

Acceptance criteria:

| Pushed version | Stored URL form | Second push of | Result of second push |
|---|---|---|---|
| `01.02.03.0` | `1.2.3` | `1.2.3+other` | 409 |
| `2.5` | `2.5.0` | `2.5.0.0` | 409 |
| `2.5.1.3` | `2.5.1.3` | `2.5.1.3+x` | 409 |
| `2.6.1.0+sha.9f2c` | `2.6.1` | `2.6.1` | 409 |
| `1.0.0-Beta.2` | `1.0.0-beta.2` | `1.0.0-BETA.2` | 409 |
| `1.0.0-beta` | `1.0.0-beta` | `1.0.0-beta.1` | 201 |

- The flat container list of a package holding `1.0.0`, `1.0.0-rc.10`, `1.0.0-rc.2`,
  `1.0.0-alpha`, `1.0.0.1` and `0.9.0` is
  `["0.9.0","1.0.0-alpha","1.0.0-rc.2","1.0.0-rc.10","1.0.0","1.0.0.1"]`.
- `curl <feed>/flatcontainer/ACME.Widgets/1.2.3.0/acme.widgets.1.2.3.nupkg` returns the same bytes
  as the lowercase canonical URL.
- After pushing `Acme.Widgets` `2.6.1.0+sha.9f2c`, `/files/web/nuget-local/acme.widgets/2.6.1/acme.widgets.2.6.1.nupkg`
  exists and the SemVer 2 registration leaf shows `"version": "2.6.1+sha.9f2c"`.
- Pushing a package with ID `Müller.Logging` or `Acme..Widgets` answers 400. A stub upstream
  serving `Müller.Logging` 1.0.0 lets `dotnet restore` through `nuget-org` restore it, and its
  `lower_id` is `müller.logging`.
- A push of `ACME.Widgets` 1.2.4 after `Acme.Widgets` 1.2.3 succeeds; search then shows
  `ACME.Widgets`, and to a caller who may not read 1.2.4 still `Acme.Widgets`.
- The golden-vector test passes in CI.

### R-NUGET-004 · SemVer 2.0.0 classification and visibility
Priority: **MVP** · Covers: PKG-NUGET-014, PKG-NUGET-042

- A version is SemVer 2.0.0-specific (`is_semver2`) when its original pre-release label contains a
  dot, when it carries build metadata, or when any dependency range of the package has a bound
  that is itself SemVer 2.0.0-specific (the rule nuget.org applies,
  [package versioning](https://learn.microsoft.com/en-us/nuget/concepts/package-versioning)). The
  flag is computed at ingestion and stored.
- Visibility:

| Resource | SemVer 2.0.0-specific versions |
|---|---|
| Flat container version list and downloads | always visible |
| `registration/` and `registration-gz/` hives | excluded |
| `registration-semver2/` hive | included |
| Search and autocomplete without `semVerLevel` or with a value below 2.0.0 | excluded |
| Search and autocomplete with `semVerLevel` 2.0.0 or higher | included |

- `semVerLevel` is parsed as a version; an absent or unparseable value means 1.0.0.
- "Latest version" (search result `version`, merged views) is computed only over the versions
  visible under the request's filter, so a package whose newest version is SemVer 2.0.0-specific
  shows its newest SemVer 1 version to a legacy client.
- A package all of whose versions are excluded is absent: the SemVer 1 hives answer 404 for its
  registration index, search does not return it.
- Quader offers no switch that turns the filter off. The filter exists for NuGet clients older
  than 4.3.0, which cannot parse SemVer 2.0.0 versions; serving them such versions breaks them.

Acceptance criteria (package `Acme.Widgets` with `1.0.0` and `1.1.0-ci.5+sha.abc`):

- `curl <feed>/registration/acme.widgets/index.json` lists only `1.0.0`;
  `curl <feed>/registration-semver2/acme.widgets/index.json` lists both, the second with
  `"version": "1.1.0-ci.5+sha.abc"`.
- `curl "<feed>/search?q=acme&prerelease=true"` returns `"version": "1.0.0"`; with
  `&semVerLevel=2.0.0` it returns `"version": "1.1.0-ci.5+sha.abc"`.
- `curl <feed>/flatcontainer/acme.widgets/index.json` returns `{"versions":["1.0.0","1.1.0-ci.5"]}`.
- `dotnet add package Acme.Widgets --prerelease` (dotnet 10 SDK) resolves version `1.1.0-ci.5`;
  without `--prerelease` it resolves `1.0.0`.

### R-NUGET-005 · Package ingestion, `.nuspec` parsing and storage layout
Priority: **MVP** · Covers: PKG-NUGET-005, PKG-NUGET-006, PKG-NUGET-021, FMT-011

Every `.nupkg` that enters a NuGet repository goes through the upload pipeline of
[storage.md](../storage.md) (R-STOR-004, R-STOR-005: admission with the repository's maximum upload
size, spool, one-pass SHA-256, SHA-1, MD5 and SHA-512, commit). That covers protocol push
(R-NUGET-006), its upload on the screen (the same push, R-NUGET-006) and remote cache fills; a copy and a move link the stored bytes and read none (below). A raw deploy is not an ingestion path of NuGet (Q-NUGET-13). The NuGet plug-in adds these steps between spooling and commit:

1. Open the archive as ZIP within the archive limits below (400 on violation). Entries are read
   through the central directory only. The local header of every entry states the name, the method and
   the sizes the central directory states; a data descriptor states the same checksum and sizes;
   neither header marks the entry as encrypted
   ([Q-NUGET-66200](#q-nuget-66200--a-packages-headers-are-held-to-each-other-by-the-shared-zip-readers-rule)).
   An archive that breaks one of these rules and a split or multi-disk archive are rejected (400). So is an archive whose entry data overlaps another entry's or runs past the
   central directory, and one that the standard library reads differently from the bounded scan of
   the central directory (Q-NUGET-23): another end-of-central-directory signature after the end
   record whose comment ends the archive, a central directory that does not end where that record,
   or the zip64 record in front of it, begins
   ([Q-ARCH-1573](../architecture.md#q-arch-1573--a-zips-central-directory-ends-where-its-end-record-begins),
   [Q-ARCH-1574](../architecture.md#q-arch-1574--a-zip64-record-counts-whenever-its-locator-is-there)),
   or an entry whose data the standard library would read
   from another offset than the one the scan checked (Q-NUGET-89). Every refusal of steps 1 to 4, a bound crossed included,
   answers 400 with the code `nuget_invalid_package`; the reader keeps the rule that fired as the
   cause for the log and the audit event. What the reader keeps of the archive's entries is charged to the replica's memory guard before it
   is kept; without room the request ends with `503 server_busy` and nothing is stored
   ([Q-NUGET-52770](#q-nuget-52770--nugets-reader-charges-what-it-keeps-of-a-packages-entries-itself)).
2. Normalize entry names (`\` becomes `/`). Reject the archive (400) if a name is absolute or
   contains a `..` segment, a drive letter or NUL, or if two entries share a name compared
   case-insensitively. The rules apply to the name and to the name with its percent escapes decoded
   once, the spelling a client resolves package parts by; the duplicate comparison uses the decoded
   spelling, and an escape that hides a path separator is refused. Control characters, invalid
   UTF-8, empty and `.` segments, and segments that consist only of dots and spaces are refused too
   (Q-NUGET-24). Then locate exactly one entry at the archive root whose name ends in
   `.nuspec`, compared case-insensitively (400 if none or several). Without these rules, two
   spellings of the `.nuspec`, or a duplicated name that one ZIP reader resolves to the first entry
   and another to the last, would let the identity Quader authorizes differ from the identity a
   client installs.
3. Parse the `.nuspec` as XML: UTF-8 or UTF-16; a document type declaration is rejected (400);
   no entity expansion; elements matched by local name in any `nuspec` namespace version (the
   root's namespace is empty or starts with `http://schemas.microsoft.com/packaging/`, and children
   are matched in the root's namespace); a repeated `metadata`, `id`, `version`, `dependencies`,
   `packageTypes` or `license` element is refused, as is a dependency list that mixes groups and
   plain dependencies; at most `nuget.archive.max_nuspec_bytes` (Q-NUGET-25).
4. Validate `id` (R-NUGET-003: the local rule for content entering a local repository, the
   upstream rule for remote cache fills), `version`, and for content entering a local repository every
   dependency ID (upstream rule), every dependency range and the `targetFramework` of every dependency group: no `|`, no
   `:`, no control character, at most 256 bytes
   ([Q-NUGET-930](#q-nuget-930--a-dependency-groups-framework-that-holds-a-separator-is-refused-at-the-push)). On the package pipeline a
   package whose package types include `SymbolsPackage` is rejected with 400 and the message that
   symbol packages go to the symbol publish resource (R-NUGET-020).
5. Authorize with the declared ID and the path of the version's `.nupkg` as coordinate (R-AUTHZ-005 in
   [authorization.md](../authorization.md): the name the content declares is the name that is
   authorized and indexed, and a grant's path patterns decide the file the push creates, Q-NUGET-113),
   including the ownership check (R-AUTHZ-018). A caller holding no
   `deploy` grant on the repository at all is refused before the body is read, so unauthorized
   callers cannot fill the spool. A caller who holds `deploy` on the repository and no right to the
   declared ID does fill it once per request ([H-334](../../security/nuget-publish.md#h-334--a-push-is-read-in-full-before-the-permission-on-its-id-can-be-decided)).
6. In the commit transaction (R-STOR-005): create the `packages` row if absent and the
   `package_versions` row (its unique index on the URL form makes a duplicate answer 409); create
   the item of the `.nupkg` as lead item and the derived items with `generated = true`; insert
   the NuGet side rows below; increment `packages.rev_seq` (R-ARCH-009). The `.nupkg` is the lead of
   one commit and the derived items are its companions (`Commit.Companions` with `Generated`, Q-ARCH-228):
   all of them commit in this one transaction, the lead's hook first. After the commit, the
   early-eviction signal of R-REPO-020 goes to the post-commit coalescer of
   [architecture.md](../architecture.md) R-ARCH-018. It travels through Valkey, is best-effort, and
   nothing below waits for it.

- The `.nupkg` is stored byte for byte as received; Quader never rewrites a package, because
  package signatures and lock-file hashes would fail on the client
  ([implementation guide](https://learn.microsoft.com/en-us/nuget/api/implementation-guide)). A
  `.signature.p7s` entry is kept; reading and verifying it, and showing the author's signature and nuget.org's countersignature, is
  specified in [signatures.md](../signatures.md) R-SIG-029 and built.
- Metadata is complete when the ingestion request returns: a client that pushes and immediately
  restores or searches sees the new version, on any replica and whether or not Valkey is
  available (R-ARCH-012 in [architecture.md](../architecture.md), R-NUGET-030). Every metadata
  request reads the current `rev_seq`, and search runs in SQL per request, so no replica can keep
  serving a document from before the push. There is no asynchronous metadata calculation for NuGet;
  every protocol document is rendered from the rows below, and the generic `packages.rev_seq`
  (R-ARCH-009) is the package's change sequence that keys R-ARCH-012's rendition cache and the
  ETags of R-NUGET-002. NuGet keeps no counter of its own: the core reads `rev_seq` without format
  code, also for the merged-metadata check of virtual repositories (R-ARCH-015).
- Raw deploy (R-STOR-007) into a NuGet repository answers 409 before the body is read, for every
  path and file type: `PUT /files/<projectKey>/<repoKey>/...` is accepted only by a format whose protocol base path
  is `/files/{project}/{key}/` (generic, Q-ARCH-223), and the answer names the protocol path of the repository,
  `/api/nuget/<projectKey>/<repoKey>/` (Q-NUGET-13). A package enters through the protocol push (also from the screen, R-NUGET-006), a remote's fill, copy and move. The derived files, which only the plug-in writes, are never a raw deploy's.
- The upload on the screen is the protocol push with a token of the session (R-NUGET-006, **Upload package**); the UI's
  deploy dialog writes `/files/`, which a NuGet repository refuses (Q-NUGET-13).
- **A copy is a push of the same package.** Built (package M8-3): `OnItemsCopied` of
  [copy.go](../../../internal/formats/nuget/copy.go) stores a version copied into a local repository (R-STOR-019, R-STOR-119) from the
  source's rows, in the copy's transaction; the platform links its `.nupkg`, `.nuspec`, `.snupkg` and extracted PDBs to the same blobs.
  Sources are local repositories and remote caches; the target applies the local ID rule of R-NUGET-003 and, as step 4 does, the rule
  of a framework and those of the ID and the version range of every dependency. The interval without a bound (`(, )`), as a registration
  writes a dependency without a range, counts as no range. A remote's version has no `.nuspec` linked to it: once the copy committed, its request stores the `.nuspec` of its first four such versions out of the copied
  `.nupkg`, and the queued job `nuget-nuspec-extract` stores the rest
  ([Q-NUGET-193](#q-nuget-193--a-version-copied-without-its-nuspec-gets-it-from-its-package-in-the-copys-request-or-by-a-job)).

  | Target holds | Outcome, whatever `overwrite` says |
  |---|---|
  | the version, same `.nupkg` | `unchanged`; files it lacked (a symbol package) are linked with their rows ([Q-NUGET-189](#q-nuget-189--a-copy-onto-a-stored-version-completes-it-and-a-reserved-number-admits-its-bytes)) |
  | the version, other bytes of the `.nupkg` or `.nuspec` | `nuget_version_exists` |
  | the version, another symbol package | `nuget_symbol_package_exists` |
  | a tombstone of the number | `nuget_version_deleted`; a `reserved` one admits only its bytes, else `nuget_version_reserved` |
  | the ID, owned by another | `package_owned_by_other_owner` (R-AUTHZ-018) |
  | nothing of the ID, or only copies of fetched versions | the first own version; auto-claimed for the caller; a version a remote fetched claims nothing (R-REPO-023) |

  The version keeps its listing state and its deprecation
  ([Q-NUGET-188](#q-nuget-188--a-copied-version-keeps-its-listing-and-its-deprecation)) and its symbol rows: a key the source serves the
  target serves at once ([Q-NUGET-187](#q-nuget-187--a-copied-symbol-package-takes-its-indexing-state-and-its-keys-along)). Its row has
  origin `copy`; `package.published` names the source (`copiedFrom`) with the journal entry of R-NUGET-033. A move removes the version from
  its source through `OnItemsRemoved` and so writes its tombstone there (R-NUGET-006): clients of the source may have cached the version,
  and a move back is refused with `nuget_version_deleted`.
- Raw delete (R-STOR-018) of a `.nupkg` removes the whole version: the `OnItemsRemoved` hook removes
  the derived items, the symbol package and the side rows and writes the version's tombstone
  (R-NUGET-006) in the same transaction; with the trash can enabled (R-STOR-022) the version is
  trashed and restored as a unit, and the format's optional `OnItemsRestored` hook (`formats.ItemsRestorer`) removes the tombstone. A raw
  delete of a derived item alone answers 409: the `OnItemsRemoved` hook refuses it, which rolls the
  removal back (Q-NUGET-13).

Metadata extracted from the `.nuspec` into `nuget_version.metadata`:

| Key | Source element or attribute | Used by |
|---|---|---|
| `title`, `summary`, `description`, `releaseNotes`, `copyright`, `language` | same-named elements | registration, search |
| `authors` | `authors` (kept as one string) | registration, search |
| `owners` | `owners` (kept as one string) | the v2 entry only (R-NUGET-041, R-NUGET-049) |
| `tags` | `tags`, split on whitespace | registration, search |
| `projectUrl`, `iconUrl`, `licenseUrl` | same-named elements | registration, search |
| `packageSourceUrl`, `projectSourceUrl`, `docsUrl`, `bugTrackerUrl`, `mailingListUrl` | Chocolatey's same-named elements, each kept only as an absolute `http` or `https` address of at most 4 KiB (R-NUGET-049) | UI, the v2 entry, the kind (R-NUGET-048) |
| `license` | `license` element: `type` (`expression` or `file`), `version`, value | registration (`licenseExpression`), R-NUGET-024 |
| `icon`, `readme` | paths of embedded files | R-NUGET-024 |
| `requireLicenseAcceptance`, `developmentDependency`, `serviceable` | same-named elements | registration |
| `minClientVersion` | attribute of `metadata` | registration |
| `repository` | `repository` element: `type`, `url`, `branch`, `commit` | UI |
| `dependencyGroups` | `dependencies/group` with `targetFramework` (verbatim) and each `dependency` `id` and `version` (verbatim range); a flat `dependencies` list becomes one group without `targetFramework` | registration |
| `packageTypes` | `packageTypes/packageType` `name` and `version`; none declared means `Dependency` | search filter, symbol checks |
| `contents` | not of the `.nuspec`: what the archive's file list says, `frameworks`, `build`, `analyzers`, `scripts`, `chocolateyScripts` (at most 20 names each) and `more`, read at ingestion and at a remote's fill (R-NUGET-038, R-NUGET-039) | UI, the kind (R-NUGET-048) |
| `embeddedWithinLimits` | not of the `.nuspec`: `icon` and `license`, whether the file the `.nuspec` names is within R-NUGET-024's limits, read at ingestion and at a remote's fill; absent when it names neither (Q-NUGET-194) | registration, search, UI (Q-NUGET-195) |
| `deprecation` | not of the `.nuspec`: `reasons`, `message`, `alternatePackage` (`id`, `range`), set through the management operation or taken from a remote's upstream registration (R-NUGET-036) | registration, search, UI |

Storage layout. Canonical paths inside a NuGet repository, as seen through `/files/<projectKey>/<repoKey>/`;
the bytes live once in the blob store under their content address (INV-4).

| Canonical path | Item | Written by |
|---|---|---|
| `{lower_id}/{lower_version}/{lower_id}.{lower_version}.nupkg` | lead item: the package as received | ingestion; remote cache fill |
| `{lower_id}/{lower_version}/{lower_id}.nuspec` | the `.nuspec` bytes from inside the package: an ordinary item only the push writes, or, for a version copied without it, the copy's request or the job `nuget-nuspec-extract` (Q-NUGET-193), and only its package's removal removes (Q-NUGET-185) | ingestion |
| `{lower_id}/{lower_version}/{lower_id}.{lower_version}.snupkg` | the symbol package | R-NUGET-020 |
| `{lower_id}/{lower_version}/.symbols/<entry path>` | generated, linked to the version: a PDB extracted from the symbol package by the job `nuget-symbol-index` | R-NUGET-021 |
| `{lower_id}/{lower_version}/.embedded/icon`, `…/license`, `…/readme` | no item: the canonical path the read of an embedded file is decided on; the bytes are read out of the `.nupkg` (Q-NUGET-135) | — |

Include and exclude patterns, claims and pin rules are name patterns matched against `lower_id`
(R-REPO-005, R-REPO-023), so `Acme.*` covers a package's files and metadata alike. Every
package path starts with `{lower_id}/`, so raw file access and listings group a package the same
way. Paths that name no package (`.nuget/`, `.vulnerabilities/`, `.symbols/` in remote caches)
follow R-NUGET-015.

Data model. `repositories`, `packages`, `package_versions` and `items` are the core tables of
R-STOR-003 in [storage.md](../storage.md). NuGet fills them as follows and adds side tables:

| Core column | NuGet value |
|---|---|
| `packages.name` | `lower_id` |
| `packages.display_name` | ID casing of the first stored version |
| `packages.rev_seq` | incremented in every transaction that changes the package's core or NuGet side rows: ingestion, unlist, relist, deprecation (R-NUGET-036; a remote's only when it changed), hard delete, trash restore, copy, move, remote cache fill, reindex (R-ARCH-009, R-ARCH-012) |
| `package_versions.version` | URL form |
| `package_versions.display_version` | full normalized version |
| `package_versions.lead_item_id` | the `.nupkg` item |

```sql
CREATE TABLE nuget_version (
    version_id       bigint      PRIMARY KEY REFERENCES package_versions (id) ON DELETE CASCADE,
    repository_id    bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE, -- denormalized for search
    lower_id         text        NOT NULL,         -- denormalized packages.name
    declared_id      text        NOT NULL,         -- ID casing of this version's .nuspec
    original_version text        NOT NULL,         -- verbatim from the .nuspec
    sort_key         bytea       NOT NULL,         -- R-NUGET-003
    is_prerelease    boolean     NOT NULL,
    is_semver2       boolean     NOT NULL,         -- R-NUGET-004
    listed           boolean     NOT NULL DEFAULT true,
    published_at     timestamptz NOT NULL,
    package_types    text[]      NOT NULL DEFAULT '{dependency}',  -- lowercased names
    metadata         jsonb       NOT NULL,         -- table above
    search_doc       tsvector    NOT NULL,         -- 'simple' configuration, weighted: ID tokens A, title and tags B, authors and summary C, description D (Q-NUGET-18), of folded words
    origin           text        NOT NULL CHECK (origin IN ('push', 'upload', 'copy', 'cache')),
    search_fields    jsonb                         -- the folded words of title, tags, authors, description, summary (migration 00172)
);
CREATE INDEX nuget_version_latest ON nuget_version (repository_id, lower_id, sort_key DESC) WHERE listed;
CREATE INDEX nuget_version_search ON nuget_version USING gin (search_doc);
```

The sketch has no trigram index on `lower_id`: it would need `CREATE EXTENSION pg_trgm`, which no
migration of Quader runs (Q-NUGET-12). The created schema adds CHECKs on the empty IDs and digest
lengths and the indexes of the foreign keys and the symbol job's queue (Q-NUGET-19).

- Versions whose `package_versions.trashed_at` is set are invisible to every NuGet document.
- Size, digests and download counts come from `items`, `blobs` and `item_download_stats` of the
  lead item; NuGet stores no copies.
- Remote repositories write these rows with `origin = 'cache'` for the packages they cache
  (R-NUGET-015); virtual repositories have none.

Configuration (system file, INV-15):

```yaml
nuget:
  archive:
    max_nuspec_bytes: 1MiB          # default (proposed)
    max_entries: 65535              # default (proposed)
    max_uncompressed_bytes: 4GiB    # default (proposed)
    max_compression_ratio: 100      # default (proposed); per entry read into memory, at most R-ARCH-028's
```

`max_entries` and `max_uncompressed_bytes` bound what the central directory may declare (the sum of
the declared sizes) and what a streaming pass may decompress without keeping content; the NuGet
reader enforces them itself, because the shared zip reader can only tighten the defaults of
R-ARCH-028 (Q-NUGET-23). The compression ratio is checked for the entries read into memory. Entries read into memory (the `.nuspec`,
the embedded files of R-NUGET-024) stay within the limits of
[architecture.md](../architecture.md) R-ARCH-028, which a format can only tighten. A zip entry marked as a symbolic link is not admitted
by the shared zip reader; no client of the format writes one (`dotnet pack` and `nuget pack` write files), so the option of the tar reader
that admits a contained link ([ansible.md](ansible.md#q-ans-91--a-symbolic-link-that-stays-inside-a-collection-is-admitted-and-never-followed)
Q-ANS-91) has no counterpart here.

Acceptance criteria:

- `dotnet nuget push` followed within one second by `dotnet restore --no-http-cache` of a project
  that references the pushed version succeeds against `nuget-local`.
- The `.nupkg` downloaded from the flat container has the same SHA-512 as the pushed file
  (`sha512sum` comparison).
- Fixture packages answer 400: no `.nuspec`; two `.nuspec` entries at the root; a `.nuspec` with
  `<!DOCTYPE>`; ID `Acme..Widgets`; version `1.0.0-`; dependency range `(1.0)`; package type
  `SymbolsPackage`. A ZIP whose entry expands beyond the ratio limit answers 400 without
  exhausting memory or disk.
- Fixture packages answer 400 as well: root entries `Acme.Widgets.nuspec` and
  `acme.widgets.NUSPEC`; one `.nuspec` name present twice with different content; an entry
  `..\evil.dll`; a central-directory name that differs from its local header name.
- `curl -T Acme.Widgets.1.2.3.nupkg -u x:$TOKEN <base>/files/web/nuget-local/acme.widgets/1.2.3/acme.widgets.1.2.3.nupkg`
  answers 201 and the version appears in the flat container; the same file PUT to
  `…/acme.widgets/9.9.9/acme.widgets.9.9.9.nupkg` answers 400; `curl -T notes.txt
  <base>/files/web/nuget-local/notes.txt` answers 409.

### R-NUGET-006 · Push through the package publish resource
Priority: **MVP** · Covers: PKG-NUGET-018, PKG-NUGET-020, PKG-NUGET-049

API ([package publish](https://learn.microsoft.com/en-us/nuget/api/package-publish-resource)):

| Request | Body | Responses | Permission |
|---|---|---|---|
| `PUT <feed>/package` | `multipart/form-data`; the first part is the raw `.nupkg`; further parts, part names and part headers are ignored | 201 pushed, or the identical package was already stored (empty body); 400 invalid package; 401; 403 (including `deny.ownership` and `shadows_remote_package`); 409 `nuget_version_exists`, `nuget_version_deleted` or `nuget_version_reserved` (URL form compared); 413 too large; 503 `shadow_check_unavailable`; 507 Insufficient Storage `quota_exceeded` when the repository's or its project's storage quota is reached or would be crossed ([storage.md](../storage.md) R-STOR-029) | `deploy` on the ID, ownership (R-AUTHZ-007, R-AUTHZ-018) |

- The request runs the ingestion pipeline of R-NUGET-005. A body that is not
  `multipart/form-data` MAY be accepted as the raw `.nupkg`, for scripted uploads with `curl`.
- This is an API-key endpoint (R-NUGET-012).
- A `201` of a push that stored the package, or found it stored with the same bytes, names the ID as the package declares it in
  `Quader-Package` and the full normalized version in `Quader-Version`, with an empty body as before; the clients read the status
  alone ([Q-NUGET-162](#q-nuget-162--a-package-is-uploaded-on-the-screen-by-the-protocol-push-with-the-token-every-format-takes-for-it)).
- **Upload package on the screen** (the owner's rule of 2026-11-25; nuget.org has an "Upload Package" page). A local NuGet repository,
  or a virtual one with a deployment target, offers **Upload package** where an Ansible Galaxy repository offers **Upload collection**,
  to whoever may deploy there, with the road of [ansible.md](ansible.md) R-ANS-061 (Q-ANS-140): the management API (role `api`) issues the
  browser's session a token of five minutes with `read` and `deploy` on the repository (`POST …/repositories/{repoKey}/upload-tokens`,
  `createUploadToken`, one operation for every format whose packages are uploaded on the screen, the format naming its routes,
  `formats.ScreenPublisher`); the browser puts the chosen `.nupkg` as the raw body to `publishPath` (this push, served by the role
  `packages` with every check of `dotnet nuget push`) and, if one was chosen, its `.snupkg` after it to `symbolsPath` (R-NUGET-020);
  the dialog revokes the token once the pushes answered. NuGet's push has no import task: the dialog shows the version the `201` named,
  with a link to its page, the symbol package stored or refused with the reason, or a refusal of the push with every fact of its
  answer ([api-and-ui.md](../api-and-ui.md) Q-UI-1364). The token is never shown, logged, stored or put into an address.
- The address is `<feed>/package` with or without one trailing slash: the clients extend the address of the service index by
  a slash before they PUT to it (Q-NUGET-66). `<feed>/symbolpackage` behaves the same (R-NUGET-020).
- Versions are immutable for the lifetime of the repository (Q-NUGET-6). These rules hold
  whatever permissions the caller holds, `overwrite` included (R-AUTHZ-006 lets a format refuse
  overwrites), and for every ingestion path into a local repository (protocol push,
  upload; copy and move report them per item, R-NUGET-005):
  - A push whose URL form exists in the repository with other bytes answers 409
    `nuget_version_exists`.
  - A protocol push (`PUT <feed>/package`) of the identical `.nupkg`, compared by SHA-512 with the
    stored lead item (Q-NUGET-36), answers 201 and changes nothing: no row is written, `rev_seq` stays, no
    `package.published` event is written, and `quader_nuget_push_replayed_total` counts it
    (Q-NUGET-6). The NuGet clients repeat a push on their own after a transport failure
    (R-NUGET-032), and this rule makes such a repeat succeed when its first attempt had committed.
    Upload keeps answering 409 for an existing version.
  - A push whose URL form is tombstoned answers 409 `nuget_version_deleted`, identical bytes
    included. The one exception is a tombstone of kind `reserved`, which a restore's journal
    replay writes for a version published after the backup's snapshot (R-NUGET-033, Q-NUGET-10):
    it admits the `.nupkg` whose SHA-512 it records, removes itself in that push's commit
    transaction, and answers 409 `nuget_version_reserved` to any other bytes.

  The NuGet clients' skip-duplicate option (`--skip-duplicate`, `-SkipDuplicate`) relies on 409;
  it also skips a tombstoned version, whose restore then fails with 404.
- **Tombstones.** Every removal of a version from a local repository writes a `nuget_tombstone`
  row with the SHA-512 of the removed `.nupkg`, in the transaction that removes the version: hard
  delete through the protocol (R-NUGET-007), raw and management deletes (R-NUGET-005), a move to
  another repository (R-NUGET-005) and the cleanup rules
  ([storage.md](../storage.md) R-STOR-040). Unlisting and evicting a remote cache entry write none.
  Tombstones survive the trash can and its purge. Restoring the version from the trash can
  (R-STOR-023) removes its tombstone in the restore transaction, because the original bytes come
  back. No API, UI or `quader admin` operation removes a tombstone, and a push of identical bytes is
  refused like any other; only that restore, the identical push against a `reserved` tombstone
  (above) and the deletion of the whole repository remove one, as for npm (R-NPM-008). Every
  backup exports the tombstones (R-NUGET-033).
- **Shadowing check** ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-048,
  Q-REPO-6). The first push of an ID into a local repository that holds no version of it, or only copies of versions a remote
  fetched, and no claim covering it runs the check, whether the push is addressed to the repository or to a
  virtual repository that deploys into it. When a remote member of a containing virtual
  repository serves the ID, a caller without `manage` on the ID (or `content:bypass`) gets 403
  `shadows_remote_package`; when no member serves it but at least one cannot be asked, 503
  `shadow_check_unavailable` with `Retry-After`. Nothing is stored in either case. The path the
  check looks up and probes is the ID's package document, the flat-container version list
  `{lower_id}/index.json` (R-NUGET-015). A remote of a v2 upstream, which has no version list and answers 200 for any ID, is probed
  at the first page of the ID's feed, `FindPackagesById()?id='<id>'`, which the format reads: an entry of the ID is served, a feed
  without an entry not served, and every doubt (another status, a page past 4 MiB that shows no whole entry of the ID in them, a page it
  cannot read) undetermined, the 503
  ([Q-NUGET-239](#q-nuget-239--the-shadowing-probe-of-a-v2-upstream-reads-the-first-page-of-the-ids-feed), R-NUGET-045). `PUT <feed>/package` answers with these codes, and
  `dotnet nuget push` and `nuget push` report them as status code and reason phrase
  (`403 (Forbidden)`, `503 (Service Unavailable)`), because a failed push prints no response body;
  the code is in the one-line body of R-NUGET-002 for `curl` and in the audit event
  (`deny.shadowing`). A symbol push runs the check only for an ID held as such copies alone (R-NUGET-020), because it needs the version to exist
  already (R-NUGET-020).
- Concurrent pushes of the same version, on the same or different replicas, create exactly one
  version (unique index in the commit transaction): the first to commit answers 201, later pushes
  of other bytes answer 409, and later protocol pushes of the same bytes answer 201 without change.
  Pushes and deletions first create or lock the package's `packages` row (`FOR UPDATE`) and check
  versions and tombstones only after that, so a push racing a hard delete of the same version sees
  either the version or its tombstone, never neither. The rule holds whichever replica each request
  reaches, because nothing in it is replica state (R-NUGET-030).
- The row lock and the version and tombstone checks run inside the commit transaction of R-STOR-005,
  after the body has been spooled and the blob written. No database connection or lock is held
  while the body streams, the shadowing check asks an upstream or the blob goes to object storage
  ([architecture.md](../architecture.md) R-ARCH-019). A push of other bytes to an existing version
  therefore spools and stores its body before it gets its 409. An object written for it has no
  committed blob row; it is an orphan, which the orphan sweep removes from P1 on
  ([storage.md](../storage.md) R-STOR-026).
- A push to a remote repository answers 405. A push to a virtual repository is R-NUGET-019.

Data model:

```sql
CREATE TABLE nuget_tombstone (           -- outlives the trash can and its purge; never purged
    repository_id bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    lower_id      text        NOT NULL,
    lower_version text        NOT NULL,  -- URL form (R-NUGET-003)
    sha512        bytea       NOT NULL,  -- of the removed .nupkg; for 'reserved' the journaled one
    deleted_at    timestamptz NOT NULL,
    deleted_by    uuid        NOT NULL,  -- for 'reserved' the system principal of the restore
    kind          text        NOT NULL DEFAULT 'removed'
                  CHECK (kind IN ('removed', 'reserved')),  -- 'reserved': R-NUGET-033, Q-NUGET-10
    PRIMARY KEY (repository_id, lower_id, lower_version)
);
```

Acceptance criteria:

- `dotnet nuget push out/Acme.Widgets.1.2.3.nupkg --source quader-local --api-key "$TOKEN"` (dotnet
  10 SDK) succeeds; the same command with the same file again exits 0 and changes nothing (one
  version row, one `package.published` event); a rebuilt `Acme.Widgets.1.2.3.nupkg` with other
  bytes fails with 409, and with `--skip-duplicate` it exits 0.
- `nuget push Acme.Widgets.1.2.4.nupkg -Source quader-local -ApiKey %TOKEN%` (nuget.exe) succeeds.
- Ten parallel `curl -X PUT -F package=@Acme.Widgets.2.0.0.nupkg` requests of one file, spread
  across two replicas, all answer 201 and leave one version row and one `package.published`
  event. Ten parallel pushes of ten different builds of `Acme.Widgets` 2.0.0 yield one 201 and nine
  409.
- `curl -X PUT … <base>/api/nuget/web/nuget-org/v3/package` answers 405.
- After a hard delete of `Acme.Widgets` 1.2.3 (R-NUGET-007), pushing a rebuilt 1.2.3 answers 409
  `nuget_version_deleted`, also for a token holding `overwrite` and also after the trash can was
  purged; pushing 1.2.5 succeeds. With the trash can enabled, restoring the deleted version brings
  back the original SHA-512 and removes the tombstone.
- After moving `Acme.Widgets` 1.2.6 from `nuget-local` to another local repository (P1), pushing a
  rebuilt 1.2.6 to `nuget-local` answers 409 `nuget_version_deleted`.
- `nuget-all` = [`nuget-local`, `nuget-org`], the stub upstream serves `newtonsoft.json`, and no
  claim covers it: `dotnet nuget push Newtonsoft.Json.99.0.0.nupkg --source quader-local --api-key
  "$TOKEN"` with a token holding `deploy` but not `manage` fails with `403 (Forbidden)`; the same
  file sent with `curl -X PUT` answers 403 with a body starting `shadows_remote_package:`; nothing
  is stored and no claim is created. While the circuit of `nuget-org` is open and nothing is stored
  for `acme.brand.new`, its first push with that token answers 503 `shadow_check_unavailable`.

### R-NUGET-007 · Unlist, relist and delete
Priority: **MVP** · Covers: PKG-NUGET-022, PKG-NUGET-049

API (both are API-key endpoints, R-NUGET-012):

| Request | Effect | Responses | Permission |
|---|---|---|---|
| `DELETE <feed>/package/{id}/{version}` | unlist (default) or hard delete, per `deleteMode` | 204; 401; 403; 404 no such version | `delete` on the ID, ownership (R-AUTHZ-007) |
| `POST <feed>/package/{id}/{version}` | relist; succeeds also when already listed | 200; 401; 403; 404 | `deploy` on the ID, ownership (R-AUTHZ-007: relisting changes what version selection picks) |

- `{id}` and `{version}` are resolved case-insensitively through the URL form (R-NUGET-003).
- Unlisted versions: absent from search and autocomplete; present in the flat container version
  list and downloadable; `"listed": false` in registration entries. `published` keeps the real
  publish time; Quader always emits `listed` explicitly instead of nuget.org's year-1900 marker.
  Unlisting is no withdrawal: a holder of `deploy` and the ownership relists, and the version was
  downloadable throughout ([H-333](../../security/nuget-publish.md#h-333--unlisting-is-not-a-withdrawal-a-holder-of-deploy-relists)).
- Unlisting and relisting a version that is a copy of an upstream's take `manage` too
  ([Q-REPO-233980](../repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it));
  a hard delete does not.
- `deleteMode` decides only what the protocol `DELETE` does (Q-NUGET-1): `unlist` (the default)
  or `delete`. Unlisting an already unlisted version answers 204 again.
- Hard delete (protocol `DELETE` with `deleteMode: delete`; a delete through the management API or
  the UI; a raw delete of the `.nupkg`, R-NUGET-005) removes or trashes the version as a unit per
  [storage.md](../storage.md) (R-STOR-018, R-STOR-022) and writes its tombstone (R-NUGET-006), so
  the version number can never return with other bytes. Management, UI and raw deletes are hard
  deletes whatever `deleteMode` says; they need the same `delete` permission and ownership.
  A delete of a version's or a package's folder through `/files/` or the items API is such a delete of every version in it: the
  `.nuspec` goes with its `.nupkg`, and a delete of the `.nuspec` alone answers 409 (Q-NUGET-13, Q-NUGET-185); the PDBs the index of
  its symbol package extracted are generated items of the version and go with its `.nupkg`, and their folder alone answers 409
  `generated_item` ([storage.md](../storage.md) R-STOR-018, ADR-484).
  Relisting a hard-deleted version answers 404. A protocol `DELETE` of a version for which the
  repository holds a tombstone answers 204 without change, in either mode, so a delete that the
  client repeats after its first attempt had committed does not fail (R-NUGET-032). The
  permission and ownership checks of the table run first, so the 204 tells nothing to a caller
  who could not delete the version. One exception changes something: in `delete` mode, a
  `reserved` tombstone (R-NUGET-033) becomes `removed`, so the journaled bytes are refused too.
  Other `DELETE` requests for a version the repository does not hold answer 404.
- A hard delete and a push of another version of the same ID run side by side without waiting for
  each other in a circle: the delete holds the package row and never waits inside its transaction
  for the ID's folder, which the push holds until it commits; a folder the delete empties while
  another transaction holds it is removed after the delete's commit, if it is still empty then
  (Q-NUGET-88).
- The repository settings page in the UI shows the effective `deleteMode`, so users know what
  `dotnet nuget delete` does in that repository.
- Unlist and relist increment `packages.rev_seq` (R-ARCH-009), so the next search, version list or
  registration request on any replica shows the change, through virtual repositories too
  (R-ARCH-012, R-ARCH-015). The early-eviction signal of R-REPO-020 follows the commit and is
  best-effort (R-NUGET-005 step 6).

Configuration (per local repository: the format member `nuget` of the repository document,
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-004; not the `nuget` section of
the system file):

```yaml
nuget:
  deleteMode: unlist         # default (proposed); unlist | delete; decided in Q-NUGET-1
```

Acceptance criteria:

- `dotnet nuget delete Acme.Widgets 1.2.3 --source quader-local --api-key "$TOKEN" --non-interactive`
  exits 0. Afterwards `dotnet package search Acme.Widgets --source quader-local --exact-match`
  shows no `1.2.3`; the flat container list still contains `1.2.3`; a project pinned to `[1.2.3]`
  still restores; the SemVer 2 registration shows `"listed": false`. Running the delete command a
  second time exits 0 as well.
- `curl -X POST -H "X-NuGet-ApiKey: $TOKEN" <feed>/package/acme.widgets/1.2.3` answers 200 and the
  version is back in search; a second POST answers 200 again. A token with `delete` and
  `annotate` but without `deploy` gets 403 for the POST.
- With `deleteMode: delete`, `nuget delete Acme.Widgets 1.2.4 -Source quader-local -ApiKey %TOKEN%
  -NonInteractive` succeeds and the `.nupkg` URL answers 404 afterwards.

### R-NUGET-008 · Package content (flat container)
Priority: **MVP** · Covers: PKG-NUGET-045

API ([package content](https://learn.microsoft.com/en-us/nuget/api/package-base-address-resource)),
permission `read` on the ID:

| Request | Response |
|---|---|
| `GET <feed>/flatcontainer/{lower_id}/index.json` | 200 `{"versions": [...]}`: every stored version of the ID, listed and unlisted, SemVer 1 and 2, in URL form, ascending by precedence; 404 when there is none |
| `GET <feed>/flatcontainer/{lower_id}/{lower_version}/{lower_id}.{lower_version}.nupkg` | 200 `application/octet-stream`, the package bytes; 404 |
| `GET <feed>/flatcontainer/{lower_id}/{lower_version}/{lower_id}.nuspec` | 200 `application/xml`, the `.nuspec` bytes from inside the package; 404 |

- Every version in a list MUST be downloadable by the same caller with the same permissions. From
  M4b, one exception: a version blocked by [vulnerability-scanning.md](../vulnerability-scanning.md)
  R-VULN-015 stays listed and its package file answers 403 `vulnerability_blocked`
  ([H-311](../vulnerability-scanning.md#h-311--a-block-refuses-the-download-not-the-resolution-or-an-earlier-install)).
- The media type of the package is `application/octet-stream` and that of the `.nuspec`
  `application/xml`, whatever the item row recorded (Q-NUGET-44).
- Package files are served like every item (R-STOR-012: `Range`, conditional requests, streaming).
  Through a virtual repository the response carries `Quader-Resolved-From` (R-REPO-019).
- `.nuspec` responses carry the package-content headers of the [Security notes](#security-notes).
- Download counts are kept by [storage.md](../storage.md) on the lead item (R-STOR-015, P1).

Acceptance criteria:

- After pushing `1.2.3` and `1.3.0-beta.1`, `curl <feed>/flatcontainer/acme.widgets/index.json`
  returns `{"versions":["1.2.3","1.3.0-beta.1"]}`.
- `curl -r 0-99` on a `.nupkg` URL returns 206 with 100 bytes.
- `dotnet restore -v diag` of a project referencing `Acme.Widgets 1.2.3` shows only
  `flatcontainer` URLs for the version list and the download.

### R-NUGET-009 · Package metadata (registrations)
Priority: **MVP** · Covers: PKG-NUGET-042, PKG-NUGET-046

API ([package metadata](https://learn.microsoft.com/en-us/nuget/api/registration-base-url-resource)),
permission `read` on the ID. Three hives per repository:

| Hive path | `@type` | `Content-Encoding` | SemVer 2.0.0-specific versions |
|---|---|---|---|
| `<feed>/registration/` | `RegistrationsBaseUrl` and its aliases | identity, always | excluded |
| `<feed>/registration-gz/` | `RegistrationsBaseUrl/3.4.0` | gzip when `Accept-Encoding` allows it | excluded |
| `<feed>/registration-semver2/` | `RegistrationsBaseUrl/3.6.0` | gzip when `Accept-Encoding` allows it | included |

Documents per hive `<hive>`:

| Document | URL | Content |
|---|---|---|
| Registration index | `<hive>{lower_id}/index.json` | `count`, `items` (pages); 404 when the ID has no version visible in this hive |
| Page, fetched separately | `<hive>{lower_id}/page/{lower}/{upper}.json` | `@id`, `count`, `items` (leaves), `lower`, `upper`, `parent` |
| Leaf | `<hive>{lower_id}/{lower_version}.json` | `@id`, `listed`, `packageContent`, `published`, `registration` |

- Paging: the visible versions, ascending, are cut into pages of `page_size`. When the package has
  fewer than `inline_below` visible versions, every page is inlined in the index with its `items`
  and `parent`, and its `@id` is `<index URL>#page/{lower}/{upper}`; otherwise pages are listed
  without `items` and fetched from their own URL. With the defaults this reproduces nuget.org's
  heuristic: 65 to 127 versions give two inlined pages.
- `lower` and `upper` are URL-form versions (inclusive). A page URL is answered with the visible
  leaves inside its bounds at request time, so a page URL from an older index stays valid. Bounds
  that are no range (a bound that is no version, `lower` above `upper`) are 404; a range with no
  visible version is a page with `"count": 0` and an empty `items`, while an ID with no visible
  version in the hive is 404 for every document (Q-NUGET-42). The `@id` of the page is built from
  the bounds in URL form, whatever spelling the request used.
- Leaf object in a page: `@id` (leaf URL), `catalogEntry` (object), `packageContent` (flat
  container `.nupkg` URL), `registration` (index URL).
- Catalog entry mapping:

| Property | Value |
|---|---|
| `@id` | the leaf URL |
| `id` | `declared_id` |
| `version` | full normalized version |
| `listed` | always emitted |
| `published` | `published_at`, ISO 8601 UTC in whole seconds (`2026-10-28T09:14:03Z`, cut and not rounded; Q-NUGET-41) |
| `packageContent` | flat container `.nupkg` URL (legacy duplicate) |
| `authors`, `description`, `iconUrl`, `language`, `licenseUrl`, `minClientVersion`, `projectUrl`, `requireLicenseAcceptance`, `summary`, `tags`, `title` | from `metadata`; absent values omitted; `requireLicenseAcceptance` is shown when the row holds it, `tags` as a list (Q-NUGET-43) |
| `licenseExpression` | `license` value when its type is `expression` |
| `dependencyGroups` | per group `targetFramework` (verbatim, omitted when absent) and `dependencies` with `id`, `range` (verbatim; omitted when the `.nuspec` gave none) and `registration` (the dependency's index URL in the same hive of the same repository; omitted, as the protocol allows, when the dependency ID is outside the ASCII local rule of R-NUGET-003) |
| `deprecation`, `vulnerabilities` | omitted for local packages; passed through for remote ones (R-NUGET-015) |
| `readmeUrl` | omitted; a client finds the README through the service index's `ReadmeUriTemplate/6.13.0` (R-NUGET-024) |

- Bytes. A document is written with its members in a fixed order: the order of the sketch below
  (a catalog entry: `@id`, `id`, `version`, then the members taken from `metadata` in alphabetical
  order, then `listed`, `published`, `packageContent`, `dependencyGroups`, `deprecation`,
  `vulnerabilities`), compact, with HTML characters unescaped. Nothing in a document depends on a
  map's order, on the replica or on a clock (R-NUGET-030). The hives `registration-gz/` and
  `registration-semver2/` answer with `Vary: Accept-Encoding`; gzip is chosen only when the client
  lists `gzip` with a quality above zero, and a wildcard is not consent (Q-NUGET-44). The standalone
  leaf document holds `@id`, `listed`, `packageContent`, `published` and `registration`.

- A registration index offers no way to discover IDs; unknown IDs answer 404.
- The registration resource carries no owners or download counts; those are search's
  (R-NUGET-010).

Configuration (system file):

```yaml
nuget:
  registration:
    page_size: 64            # default (proposed)
    inline_below: 128        # default (proposed)
```

<details>
<summary>Registration index with one inlined page (sketch)</summary>

```json
{
  "count": 1,
  "items": [
    {
      "@id": "https://quader.example.com/api/nuget/web/nuget-local/v3/registration-semver2/acme.widgets/index.json#page/1.2.3/1.2.3",
      "count": 1,
      "lower": "1.2.3",
      "upper": "1.2.3",
      "parent": "https://quader.example.com/api/nuget/web/nuget-local/v3/registration-semver2/acme.widgets/index.json",
      "items": [
        {
          "@id": "https://quader.example.com/api/nuget/web/nuget-local/v3/registration-semver2/acme.widgets/1.2.3.json",
          "packageContent": "https://quader.example.com/api/nuget/web/nuget-local/v3/flatcontainer/acme.widgets/1.2.3/acme.widgets.1.2.3.nupkg",
          "registration": "https://quader.example.com/api/nuget/web/nuget-local/v3/registration-semver2/acme.widgets/index.json",
          "catalogEntry": {
            "@id": "https://quader.example.com/api/nuget/web/nuget-local/v3/registration-semver2/acme.widgets/1.2.3.json",
            "id": "Acme.Widgets",
            "version": "1.2.3",
            "authors": "Acme Platform Team",
            "description": "Widget primitives.",
            "listed": true,
            "published": "2026-10-28T09:14:03Z",
            "packageContent": "https://quader.example.com/api/nuget/web/nuget-local/v3/flatcontainer/acme.widgets/1.2.3/acme.widgets.1.2.3.nupkg",
            "dependencyGroups": [
              {
                "targetFramework": "net8.0",
                "dependencies": [
                  {
                    "id": "Acme.Core",
                    "range": "[2.0.0, )",
                    "registration": "https://quader.example.com/api/nuget/web/nuget-local/v3/registration-semver2/acme.core/index.json"
                  }
                ]
              }
            ]
          }
        }
      ]
    }
  ]
}
```

</details>

Acceptance criteria:

- With a fixture package of 130 versions, the SemVer 2 index has 3 pages without `items` and each
  page URL returns its leaves; with 100 versions the index has 2 inlined pages; with 10 versions
  one inlined page.
- `curl -sI -H 'Accept-Encoding: gzip' <feed>/registration-gz/acme.widgets/index.json` shows
  `Content-Encoding: gzip`; the same against `<feed>/registration/` shows no compression.
- `dotnet restore` of a project that depends on `Acme.Widgets`, which depends on `Acme.Core`,
  resolves both from `nuget-local`.
- Visual Studio 2022 shows description, authors and dependency groups of `Acme.Widgets` in its
  package manager details pane (manual check, recorded per release).

### R-NUGET-010 · Search
Priority: **MVP** · Covers: PKG-NUGET-028, PKG-NUGET-047

API ([search](https://learn.microsoft.com/en-us/nuget/api/search-query-service-resource)):
`GET <feed>/search?q=&skip=&take=&prerelease=&semVerLevel=&packageType=`, permission `read` at
repository level; results and `totalHits` contain only IDs the caller may read (R-AUTHZ-016).

| Parameter | Rule |
|---|---|
| `q` | query (syntax below); empty or absent returns every package, paged; more than 1,024 bytes or more than 16 terms answers 400 (Q-NUGET-46) |
| `skip` | default 0; above `max_skip`, negative or not an integer answers 400 |
| `take` | default `default_take`; above `max_take` is clamped; `0` returns only `totalHits`; negative or not an integer answers 400 |
| `prerelease` | `true` (case-insensitive) includes pre-release versions; anything else excludes them |
| `semVerLevel` | R-NUGET-004 |
| `packageType` | keep packages whose latest visible version declares that type (case-insensitive); a value that is not a valid package type name returns no results; empty means no filter |

Query syntax: terms separated by whitespace; double quotes group a phrase (a quote that is never
closed runs to the end of the text); `field:value` and `field:"a phrase"` limit a term to one field.
Supported fields, matched case-insensitively:

| Field | The term matches when |
|---|---|
| `id` | the lower-case ID contains the value |
| `packageid` | the lower-case ID equals the value |
| `version` | the package has a listed version visible under the request's filters that equals the value after the normalization of R-NUGET-003 and that the caller may read (Q-NUGET-74); a value that is no version matches nothing |
| `title`, `tags`, `author`, `description`, `summary` | the words of that field of the latest visible version start with the words of the value |
| `owner` | never: a local package has no owners to match (Q-NUGET-46) |

A `field:` prefix that is not in the table leaves the whole word as free text, and a field without a
value is dropped. Every term must match (AND). A free-text term matches when it is contained in the
lower-case ID, when the ID holds as a whole word one of the 8 words of the installation's names most like
a term of one word of 4 characters or more (the similar rung of every search of names, [Q-NUGET-180](#q-nuget-180--a-word-of-an-id-like-the-text-is-the-last-rung-of-autocomplete-and-of-the-search)),
or when its words, as prefixes in the order written, are found in `search_doc`: an ID
token (tokens of the ID as the version's `.nuspec` declares it, split at `.`, `-`, `_` and where a capital follows a lower-case
letter or a digit, so `Newtonsoft.Json` and `NewtonsoftJson` are found by `json` and `NewtonsoftJsonSchema` by the phrase
`"json schema"`), title, tags, authors, summary or description. The words are folded (NFC and simple case folding, [ha-and-helm.md](../ha-and-helm.md) Q-HA-511) when the row is
stored and in the question, so a letter outside ASCII matches in either case; a field term reads the same words of its field
(`search_fields`); the question is read by the parser of the vector, so a word it cuts (`00e3f8` is `00e3` and `f8`) is found by
itself and by its prefixes ([Q-NUGET-198](#q-nuget-198--the-searchs-questions-are-read-by-the-parser-of-their-vectors)). The ID's own comparisons keep NuGet's rule: ASCII letters only (`id.Lower`, R-NUGET-003). A package matches by its **latest visible version** (the highest listed, untrashed
version under `prerelease` and `semVerLevel`): terms and `packageType` are tested against that
version's row, so what matches is what the result shows (Q-NUGET-46). For a caller who may read
only some versions, that is the latest version the caller may read: a version the caller may not
read decides neither whether a package matches nor what `totalHits` counts (Q-NUGET-74), and neither
the package's place nor the ID shown (Q-NUGET-27240, Q-NUGET-27250). A package
the repository's include and exclude patterns do not admit (R-REPO-005) is neither listed nor
counted, as its documents answer 404 (Q-NUGET-77).

Ranking: a package takes the best tier over its free-text terms, in this order: the lower-case ID
equals the term; the ID starts with it; the ID contains it or an ID token starts with it; any other
field; a word of the ID like the term. Inside a tier, more downloads first (0 for every package until R-STOR-015 ships, so that
changes nothing yet), and ties are broken by `lower_id` in byte order, so paging is stable on every
installation whatever its database collation. A query without a free-text term, and so an empty
query, ranks every package equally: the order is downloads descending, then `lower_id`.

Response: `totalHits` (matching packages, independent of paging) and `data`, one object per
package whose latest version under the filters is visible:

| Property | Value |
|---|---|
| `@id`, `registration` | the index URL in the same hive as `versions[].@id` (below) |
| `@type` | `Package` |
| `id` | the ID as the latest visible version declares it ([Q-NUGET-27250](#q-nuget-27250--a-search-shows-the-id-as-the-latest-version-the-caller-may-read-declares-it)) |
| `version` | full version of the latest visible version |
| `versions` | every listed version visible under `prerelease` and `semVerLevel`, ascending: `version` (full), `downloads`, `@id` (leaf URL in the `registration-semver2/` hive when `semVerLevel` is 2.0.0 or higher, else in `registration/`) |
| `description`, `summary`, `title`, `iconUrl`, `licenseUrl`, `projectUrl`, `tags`, `authors` | from the latest visible version |
| `totalDownloads` | sum of `versions[].downloads` |
| `packageTypes` | `[{"name": …}]` of the latest visible version; at least `Dependency` |
| `verified` | `true` for a local package whose ID was claimed under a reservation of the repository that still covers it (an ID prefix reserved for its owners, [authorization.md](../authorization.md) R-AUTHZ-018 rule 1, Q-AUTHZ-344); omitted for every other local package |
| `owners`, `deprecation`, `vulnerabilities` | omitted for local packages |

- `downloads` come from R-STOR-015 (P1); until that ships they are 0. The protocol requires the
  property, not a value.
- Unlisted versions never appear; a package with no listed visible version is absent.
- This requirement covers local repositories and the cache-only mode of remote repositories.
  Forwarding to an upstream is R-NUGET-016, merging in virtual repositories R-NUGET-018.
- **Implementation.** One statement per request reads the latest visible version of every package
  of the repository (`DISTINCT ON (lower_id) … ORDER BY lower_id, sort_key DESC` over
  `nuget_version_latest`), tests the terms against that row (`search_doc`, the metadata fields, the
  ID for the substring tests and the similar words) and ranks, counts and pages in SQL; no trigram index
  on its rows (Q-NUGET-12): the words like a term are read before, from the vocabulary's indexes (Q-NUGET-180). The
  cost is linear in the packages of the repository, not in the matches: a term in the middle of a
  word of a description matches nothing, a substring of the ID does (Q-NUGET-46). The `verified` flags of a page are one more
  read of the page's IDs (`Store.VerifiedIDs`: the owners with the reason `reserved`, then the reservations of the repository).
- **What the caller may read** is decided before anything is counted (R-AUTHZ-016), by the shape of
  the read the decision point reports for the repository (`Resolver.ReadScope`). A caller who reads
  the repository whole, of a repository without include and exclude patterns, is counted and paged
  by SQL. A caller whose read depends on the package or the version (a grant with package patterns,
  a token scope, an endpoint with exposure rules), and every caller of a repository with patterns,
  is served by a scan: the format reads the candidates in rank order, from one statement in one
  transaction in batches of 500 as they arrive, with the keys
  of every listed visible version and, per version, whether that version satisfies the terms other
  than `version:` (a candidate is a package with such a version whose `version:` terms each name a
  listed visible version). It asks the patterns and the decision point about each version, and keeps
  a package when a version is left, the latest of those satisfies the terms and every `version:`
  term names one of those (Q-NUGET-74); it counts them and keeps only the entries of the requested
  page. The page is then read once with the readable versions alone, so `version`, `versions`,
  `packageTypes` and `totalDownloads` never come from a version the caller may not read, and
  `packageType` is decided on the latest readable version. The scan reaches the last candidate, so
  `totalHits` is exact. The caller's read and the patterns are compiled into the scan's statement,
  which then holds only the versions the caller may read (api-and-ui.md Q-API-489); where Go decides
  versions the statement did not (the delivery rules of a remote, a read the decision point cannot
  compile), the scan stops with 400 when the query matches more than 200,000 packages, all members of
  a virtual repository together (Q-NUGET-45, Q-NUGET-76). A package ranks by the latest version the
  caller may read: the statement gives a candidate one row per rank its versions have, and the format
  keeps the row of that version's rank ([Q-NUGET-27240](#q-nuget-27240--a-package-ranks-by-the-latest-version-the-caller-may-read)).

Configuration (system file):

```yaml
nuget:
  search:
    default_take: 20         # default (proposed)
    max_take: 1000           # default (proposed)
    max_skip: 3000           # default (proposed)
```

Acceptance criteria:

- `dotnet package search acme --source quader-local --format json` lists `Acme.Widgets` and
  `Acme.Core` with their latest stable versions; with `--prerelease` the latest pre-release
  appears; `--exact-match` lists every version of one ID.
- `nuget search acme -Source quader-local` (nuget.exe) lists both packages.
- `curl "<feed>/search?q=packageid:acme.widgets"` returns exactly one result;
  `curl "<feed>/search?q=&take=1&skip=1"` returns the second package of the empty-query order and
  the same `totalHits` as `skip=0`.
- `curl "<feed>/search?q=acme&packageType=DotnetTool"` returns only packages declaring that type.
- A user whose grant covers only `acme.core` sees `totalHits: 1` for `q=acme`.
- A user whose grant excludes `acme.widgets` sees `totalHits` without it and pages over the
  rest; `skip` and `take` count the packages that user may read.
- A repository whose `excludePatterns` hold `Acme.Secret*` neither lists nor counts
  `Acme.Secret.Thing` for any caller, while another repository without the pattern lists it
  (Q-NUGET-77).
- `curl "<feed>/search?q=title:%22widget+toolkit%22"` finds `Acme.Widgets` by a phrase in its title,
  `q=version:1.1.0` finds the packages that have that version, `q=owner:acme` returns nothing.
- `curl "<feed>/search?q=json"` finds `Newtonsoft.Json` and `NewtonsoftJsonSchema`; `q=tonsoft`
  finds both by the substring of the ID; `q=%22json+schema%22` finds `NewtonsoftJsonSchema` by the words of its ID.
- `curl "<feed>/search?q=newtonsfot"` finds `Newtonsoft.Json` by the word `newtonsoft` of its ID; `q=newtonsoftjson` lists
  `NewtonsoftJsonSchema` (the ID starts with it) before `Newtonsoft.Json` (a word like it).
- `Contoso.00e3f8` with the title `Revision 1e5x` is found by `q="contoso 00e3f8"`, `q="contoso 00e3f"`, `q=title:1e5x` and
  `q=title:1e5` (integration `nuget`, `TestR_NUGET_010_IDTokensAndSubstringsMatch`, one push of a package of bytes).
- A package whose newest version declares `RoadRunner` and an older one `Roadrunner` is found by `q="road runner"` at the rank of its ID
  and shown as `RoadRunner`; a caller who may not read the newest version finds it by its title, a rank below, as `Roadrunner`
  (integration `nuget`, `TestR_NUGET_010_AHiddenVersionDecidesNeitherThePlaceNorTheID`).

### R-NUGET-011 · Autocomplete
Priority: **P1** · Covers: PKG-NUGET-048

API ([autocomplete](https://learn.microsoft.com/en-us/nuget/api/search-autocomplete-service-resource)),
permission and result filtering as R-NUGET-010:

| Request | Response |
|---|---|
| `GET <feed>/autocomplete?q=&skip=&take=&prerelease=&semVerLevel=&packageType=` | `totalHits`, `data`: the IDs, as a search shows them (R-NUGET-010), of packages with at least one listed visible version whose `lower_id` holds every word of `q` ([Q-NUGET-172](#q-nuget-172--autocomplete-reads-the-id-alone-and-ranks-exact-prefix-token-prefix-substring)) or, for a word of 4 characters or more, holds a word like it ([Q-NUGET-180](#q-nuget-180--a-word-of-an-id-like-the-text-is-the-last-rung-of-autocomplete-and-of-the-search)): ranked the ID equal to the word, the ID starting with it, an ID token starting with it, the word inside the ID, a word of the ID like it; then `lower_id`. Downloads do not rank until R-STOR-015 counts them, as in R-NUGET-010; an empty `q` lists every package by `lower_id` |
| `GET <feed>/autocomplete?id=&prerelease=&semVerLevel=` | `data` alone: listed visible versions of that ID (full form) the caller may read, ascending ([Q-NUGET-173](#q-nuget-173--the-id-form-is-a-search-for-that-one-id)); empty array for an unknown ID or a text that is no ID, never 404 |

`skip` and `take` follow R-NUGET-010, and so do the bounds of `q` (1,024 bytes, 16 words; a 400 beyond them). `q` is split at white
space into words, each folded like an ID; the query syntax of R-NUGET-010 (`field:value`, quotes) is not read: `title:x` is the word
`title:x`. Both forms run on the road of the search: the read scope, the include and exclude patterns, the exposure of the endpoint
(R-NUGET-034) and a remote's delivery rules (R-NUGET-035) decide them as they decide a search. Remote repositories forward both forms to
the upstream's autocomplete resource when it has one and the forwarded search would be sent (R-NUGET-016: `forwardSearch`, the cache view,
an endpoint that fills no caches, the withheld-query rule on every word or the ID); its answer is filtered as a forwarded search's
([Q-NUGET-174](#q-nuget-174--a-forwarded-completion-is-filtered-by-the-rules-of-the-forwarded-search)), and an upstream without the
resource, or one that fails, leaves the cache-only answer. Virtual merging is R-NUGET-018: the ID equal to a word first, then member by
member; the id form lists the union of the members' versions. The service index lists the resource in every class under
`SearchAutocompleteService`, `/3.0.0-beta`, `/3.0.0-rc` and `/3.5.0` (R-NUGET-002).

Acceptance criteria:

- `curl "<feed>/autocomplete?q=acme.w"` returns `["Acme.Widgets"]`; `q=widg` returns it too (token
  prefix).
- `curl "<feed>/autocomplete?q=on"` ranks `Contoso.OnTime` (token prefix) before `Newtonsoft.Json` (the word inside the ID); a package
  whose description holds the word and whose ID does not is no completion.
- `curl "<feed>/autocomplete?q=newtonsfot"` returns `["Newtonsoft.Json"]`; `q=widgets` ranks `Widgets`, `Widgets.Extra`,
  `Acme.Widgets`, `Superwidgets`, `Contoso.Widgetz` (exact, prefix, token prefix, substring, similar word).
- `curl "<feed>/autocomplete?id=acme.widgets&prerelease=true&semVerLevel=2.0.0"` lists every
  listed version, including build metadata where present.
- Through a remote, `q` and `id` reach the upstream's autocomplete resource; an ID a claim keeps away from the remote is removed and
  `totalHits` reduced; a withheld word is answered from the cache.
- Typing `Acme` in the Visual Studio 2022 package manager search box offers `Acme.Widgets`
  (manual check, recorded per release).

### R-NUGET-012 · Client authentication on NuGet endpoints
Priority: **MVP** · Covers: PKG-NUGET-016, PKG-NUGET-017, PKG-NUGET-018, REPO-028

Credential selection and validation are owned by
[identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002,
R-AUTH-033); 401, 403 and 404 decisions by [authorization.md](../authorization.md) (R-AUTHZ-016).
NuGet contributes:

- **API-key endpoints.** `PUT <feed>/package`, `DELETE` and `POST <feed>/package/{id}/{version}`,
  `PUT <feed>/symbolpackage`, and the v2 feed's push and delete, `PUT <v2feed>/`, `PUT <v2feed>/package/` and
  `DELETE <v2feed>/<id>/<version>` (R-NUGET-043). Only there is `X-NuGet-ApiKey` examined, first, with the rule of
  R-AUTH-033: a well-formed token as the whole value or after the last `:` (the
  `<username>:<secret>` convention of older client setup templates) is the credential; any other
  value (a placeholder such as `az` that some CI snippets pass) is ignored and the
  `Authorization` header applies. These routes declare it (`Route.APIKey`), and the
  authentication stage learns the declaration from the dispatcher's match of the request
  ([identity-and-authentication.md](../identity-and-authentication.md) Q-AUTH-186).
- **Basic and Bearer.** `Authorization: Basic` with any username and a Quader token as password,
  and `Authorization: Bearer <token>`, on every NuGet endpoint (INV-8).
- **Session cookie.** Accepted for GET and HEAD only (R-AUTH-001), so a browser on the UI can
  download a package; never on API-key endpoints, whatever their method (Q-AUTH-187). A cross-site
  form can send `POST`, which is the relist method; it carries no credential Quader accepts.
- **Challenge.** A 401 on a NuGet endpoint carries exactly `WWW-Authenticate: Basic
  realm="quader"`. This page sets the challenge for its endpoints (R-AUTHZ-016 allows format
  pages to): NuGet clients answer Basic, and offering NTLM or Negotiate besides Basic would make
  clients send Basic only after they restrict their valid authentication types in `nuget.config`.
- **Anonymous requests are always challenged, never answered 404** (R-AUTHZ-016). A client sends
  its configured credentials only after a 401
  ([authenticated feeds](https://learn.microsoft.com/en-us/nuget/consume-packages/consuming-packages-authenticated-feeds)).
- **Authentication follows the level.** A repository whose artifacts are not `public`
  ([authorization.md](../authorization.md) R-AUTHZ-033) answers every request without a credential with 401, so a client with
  configured credentials sends them and its reads are attributed to its principal. A `public` repository answers without a
  challenge, and such a client's reads are anonymous ([Q-NUGET-122](#q-nuget-122--a-repository-that-is-not-public-challenges-and-the-readme-route-is-a-wiki-route)).
- **Virtual repositories.** An anonymous request through a virtual repository is challenged unless
  the artifacts of the virtual repository and of every member are `public` (R-AUTHZ-009 rule 6).
- The service index is subject to the same rules, which makes a client authenticate on its first
  request. NuGet 6.7 and later are meant to pre-authenticate every resource below `<feed>/` then (R-NUGET-001); the .NET SDK
  10.0.403 (NuGet 7.9.0) of the acceptance suite was measured not to: each flat container request of a restore drew a 401 before
  its 200. Those first attempts are charged to nothing, so only the repetitions with the token count, against the token's
  subject in the download limits ([usage-and-limits.md](../usage-and-limits.md) R-LIM-005, [api-and-ui.md](../api-and-ui.md) R-API-016,
  [Q-API-290](../api-and-ui.md#q-api-290--package_anonymous-does-not-charge-a-request-the-decision-point-challenges)).

Configuration (common repository member, shown for context; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-004):

```yaml
visibility:
  artifacts: private   # default: the lower of the installation's default and the project's level
  wiki: private        # default: as the artifacts
```

Acceptance criteria:

- With the artifacts `private` or `internal`: `curl -i <feed>/index.json` answers 401 with exactly
  `WWW-Authenticate: Basic realm="quader"`; `curl -u anything:$TOKEN` answers 200;
  `curl -H "Authorization: Bearer $TOKEN"` answers 200; a revoked token answers 401.
- `dotnet nuget add source <feed>/index.json --name quader-local --username ci --password "$TOKEN"
  --store-password-in-clear-text`, then `dotnet restore` succeeds.
- `dotnet nuget push … --api-key az` with credentials in `nuget.config` succeeds (first attempt
  401, retry with Basic); `--api-key "$TOKEN"` without credentials succeeds; `--api-key "ci:$TOKEN"`
  succeeds; `--api-key <revoked token>` fails with 401.
- With the artifacts of `nuget-local` `public`: `curl <feed>/index.json` answers 200 without
  credentials; after lowering them to `internal` it answers 401, and a restore with
  `nuget.config` credentials succeeds and is audited under the token's principal.
- `curl -X POST -b "__Host-qdr_session=$S" <feed>/package/acme.widgets/1.2.3` answers 401.

### R-NUGET-013 · Permissions per NuGet operation
Priority: **MVP** · Covers: PKG-NUGET-019

The action map for NuGet protocol operations, package ownership, the virtual repository gate and
cache fills are normative in [authorization.md](../authorization.md) (R-AUTHZ-007, R-AUTHZ-008,
R-AUTHZ-009, R-AUTHZ-018). This page supplies the coordinate for every NuGet request and the
operations that table does not list:

| Operation | Coordinate | Action |
|---|---|---|
| Service index, search, autocomplete | repository level; results filtered per ID and version, on the path of its version list `{lower_id}/index.json` (Q-AUTHZ-250, Q-AUTHZ-255) | `read` |
| Version list, registration documents, `.nupkg`, `.nuspec`, embedded files | `lower_id` and canonical path: `{lower_id}/index.json`, `{lower_id}/.registration/index.json` for every registration document, the file's path (Q-NUGET-113); a document lists every version of an ID the caller may read, filtered by the endpoint's exposure only | `read` |
| Push | declared ID and the paths of the version's `.nupkg` and of the generated `.nuspec` (Q-NUGET-121) | `deploy`, ownership |
| Symbol push | declared ID and the path of the version's `.snupkg` | `deploy`, ownership |
| Unlist | `lower_id` and the path of the version's `.nupkg` | `delete`, ownership |
| Hard delete | `lower_id` and the paths of the version's `.nupkg`, `.nuspec` and `.snupkg`, whether or not each is stored (Q-NUGET-121), and every other file stored below `{lower_id}/{version}/`, decided by the host when the folder is removed ([authorization.md](../authorization.md) Q-AUTHZ-257) | `delete`, ownership |
| Relist | `lower_id` and the path of the version's `.nupkg` | `deploy`, ownership |
| Symbol file from a local repository | `lower_id` of the version that holds the file | `read` |
| Symbol file or vulnerability page from a remote upstream | repository level | `read`, plus the cache fill rule for uncached files |
| Metadata reindex (R-NUGET-025) | repository level | per R-REPO-016 |

- A package-name grant is all-or-nothing per ID: a caller sees every version of an ID or none. A path pattern can hide
  single versions (`acme.core/2.0.0/**`): the version list, the registrations and the search leave them out.
- Through a virtual repository the caller needs `read` on the virtual repository itself; members
  the caller cannot read are skipped silently in every merge (R-AUTHZ-009, R-NUGET-017,
  R-NUGET-018). Publishing through a virtual repository is checked on its deploy target
  (R-NUGET-019).
- Example for GitLab CI (# example): an identity mapping in the tier of project `web`
  ([ci-federation.md](../ci-federation.md)) grants `read` on `nuget-all` and `deploy` on
  `nuget-local`, bare keys of the project, for package names matching `acme.payments.*`, derived from the job's
  `project_path`; a mapping of the system tier names the same repositories `web/nuget-all` and
  `web/nuget-local`.

Acceptance criteria:

- A token with `read` only: restore succeeds, push answers 403, `dotnet nuget delete` answers 403.
- A token with `deploy` for `acme.payments.*`: pushing `Acme.Payments.Api` succeeds, pushing
  `Acme.Billing` answers 403 and no blob is written (storage metrics unchanged).
- A second CI mapping with `deploy` on the same pattern cannot push a new version of
  `Acme.Payments.Api` once the first mapping owns it (403 `deny.ownership`).
- A grant or a token scope with `read` and `paths.exclude: ["acme.secret/**"]`: the version list, every registration
  document, the `.nupkg` and the `.nuspec` of `acme.secret` answer 404 and the search neither lists nor counts it, while
  `acme.open` is served; with `deploy`, a push of `Acme.Secret` answers 403. With `paths.include: ["acme.open/**"]`,
  `acme.open` is served through the protocol and `acme.secret` answers 404
  (`TestR_AUTHZ_005_PathPatternsDecideTheNuGetProtocolOnCanonicalPaths`).
- A policy with `paths.exclude: ["acme.secret/2.0.0/**"]` that covers a NuGet repository is refused at the save with 422
  `invalid_pattern` ([authorization.md](../authorization.md) Q-AUTHZ-255). A hard delete whose decision refuses one of the files
  it would remove, the `.nuspec`, a stored or an absent `.snupkg`, gets 403 and removes nothing
  (`TestR_NUGET_013_ADeleteThatWouldRemoveAFileTheCallerMayNotDeleteIsRefusedWhole`).

### R-NUGET-014 · Remote repository: upstream and resource discovery
Priority: **MVP** · Covers: PKG-NUGET-023, PKG-NUGET-024, RMT-004

Remote settings shared by all formats are fields of the `remote` section owned by
[repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024). For NuGet:

- `remote.url` is the upstream's v3 service index URL. The default for a new NuGet remote is
  `https://api.nuget.org/v3/index.json`.
- The plug-in requires a `PackageBaseAddress/3.0.0` resource and at least one
  `RegistrationsBaseUrl` type in the upstream index. The configuration is not refused on create
  or update; the first request that needs the index answers 502 `upstream_error` naming the
  missing resource, and the upstream test of R-REPO-024 shows the same as its hint `nuget_service_index_incomplete` (Q-NUGET-14,
  Q-NUGET-51, [ADR-329](../../decisions.md#adr-329--the-upstream-test-asks-the-format-what-the-probes-answer-says-of-the-address)). An address that answers something else than a service index (nuget.org's site, its v2 feed)
  gives the hint `nuget_service_index_expected`, which says that the service index usually ends in `/v3/index.json`.
- Resource discovery picks, from the upstream index: `PackageBaseAddress/3.0.0`; the registration
  hive in the order `RegistrationsBaseUrl/3.6.0`, `/3.4.0`, unversioned; `SearchQueryService/3.5.0`
  before the unversioned type; the autocomplete resource likewise; `VulnerabilityInfo/6.7.0` (P1).
  The upstream index is a metadata cache entry (R-NUGET-015); rediscovery happens when it expires.
  An index of more than 1,024 resources, or whose resources name more than 1,024 types together, is
  refused with 502 `upstream_error` ([Q-NUGET-264](#q-nuget-264--a-service-index-lists-at-most-1024-resources)).
- Discovered resources may live on other hosts than the service index. They are fetched only when
  their host is the upstream origin or matches `remote.extraHosts`; otherwise 502
  `foreign_host_denied` (R-REPO-043). `extraHosts` is the generic member of R-REPO-024 (Q-REPO-5);
  NuGet defines no host list of its own. For its default upstream the NuGet format registers the
  entries `{"pattern": "*.nuget.org", "sendCredentials": false}` and `{"pattern": "*.blob.core.windows.net",
  "sendCredentials": false}` in the format catalog (R-NUGET-001, R-REPO-003), because nuget.org serves search and symbols from
  other `nuget.org` hosts and its symbol server redirects a found file to Azure's blob storage (measured on 2026-12-07,
  [Q-NUGET-178](#q-nuget-178--a-remote-of-nugetorg-asks-nugetorgs-symbol-server-any-other-remote-none-until-it-is-set)).
- A Quader repository on another instance is a valid upstream: its service index is a plain v3
  index, so no special mode is needed.
- The remote's own service index lists Quader URLs only (R-NUGET-002); it never lists publish
  resources, and publish requests answer 405.

Configuration (per remote repository; `remote` belongs to
[repositories-and-proxy.md](../repositories-and-proxy.md) and is shown for context; the format
member `nuget` is NuGet's, R-REPO-004):

```yaml
key: nuget-org                                   # example
class: remote
format: nuget
remote:
  url: https://api.nuget.org/v3/index.json       # default (proposed) for NuGet remotes
  extraHosts:                                    # the nuget.org preset's (R-REPO-003, R-REPO-062)
    - pattern: "*.nuget.org"
      sendCredentials: false
    - pattern: "*.blob.core.windows.net"
      sendCredentials: false
nuget:
  forwardSearch: true                            # default (proposed); R-NUGET-016, decided in Q-NUGET-4
  symbolServerUrl: https://symbols.nuget.org/download/symbols   # the nuget.org preset's; no default, omitted asks no symbol server (Q-NUGET-178)
  vulnerabilityInfo: local                       # example; local | upstream | off, the default depends on scanning and the class (R-NUGET-023)
```

Acceptance criteria:

- Creating a remote with only `remote.url` set to nuget.org's index succeeds; the upstream test
  passes.
- A remote whose upstream index lacks `PackageBaseAddress/3.0.0` (stub server) answers its first
  request with 502 `upstream_error` naming it, and stores nothing.
- A remote whose upstream is `nuget-all` on a second Quader instance restores packages through
  both instances.

### R-NUGET-015 · Remote repository: proxying, caching and URL rewriting
Priority: **MVP** · Covers: PKG-NUGET-024, RMT-018, RMT-020, RMT-033, RMT-034

The remote request path (R-REPO-025), collapsing of concurrent misses (R-REPO-026), freshness and
stale serving (R-REPO-027, R-REPO-029), negative cache (R-REPO-028) and URL rewriting at serve
time (R-REPO-043) apply. The NuGet plug-in classifies requests into descriptors (R-REPO-003):

| Client request to the remote | Kind | Canonical path | Upstream request |
|---|---|---|---|
| service index | rendered | — | none; built from the remote's configuration |
| (discovery) | metadata | `.nuget/index.json` | upstream service index |
| `flatcontainer/{lower_id}/index.json` | metadata; the ID's package document (R-REPO-003) | `{lower_id}/index.json` | upstream package content `{lower_id}/index.json` |
| `.nupkg` | artifact | `{lower_id}/{lower_version}/{lower_id}.{lower_version}.nupkg` | upstream package content URL; where a registration of the ID that Quader has read names another `packageContent` for the version, that address (recorded in `remote_url_map`, Q-NUGET-54) |
| `.nuspec` | artifact | `{lower_id}/{lower_version}/{lower_id}.nuspec` | upstream package content `.nuspec`, cached as an item of its own (Q-NUGET-54); a v2 upstream serves none: the entry of the cached `.nupkg` (Q-NUGET-256) |
| any registration document | metadata | `{lower_id}/.registration/index.json` and `{lower_id}/.registration/page/{lower}/{upper}.json` (the bounds of the page in URL form, Q-NUGET-51) | upstream registration index of the discovered hive, plus every non-inlined page |
| search, autocomplete | search | — | R-NUGET-016 |
| symbol file | artifact; routing name = first segment of the key (the file name the debugger looks for) without its last extension, lowercased | `.symbols/<key>` without checksums, `.symbols/<file>/<index>/<checksums>/<file>` with them ([Q-NUGET-176](#q-nuget-176--a-remote-caches-a-symbol-file-per-set-of-checksums-and-a-refusal-without-checksums-is-a-miss)) | R-NUGET-022 |
| vulnerability index and pages | metadata | `.vulnerabilities/index.json`, `.vulnerabilities/<name>/<digest>.json` (the digest of the page's address and `@updated`, [Q-NUGET-190](#q-nuget-190--an-upstreams-vulnerability-page-is-cached-under-its-address-and-its-date)) | R-NUGET-023 |

- Stored upstream documents stay unchanged. Registration documents are not passed through: at
  serve time the plug-in parses the stored upstream index and pages, drops versions the requested
  hive must not show (R-NUGET-004, using each leaf's version and dependency ranges), and renders
  its own index, pages and leaves with R-NUGET-009's paging. Catalog entry properties are copied;
  `deprecation` and `vulnerabilities` are copied without the upstream's JSON-LD `@id` and `@type` at
  any depth, with `advisoryUrl` kept as a web link when it is an absolute `http` or `https` address
  without user info (Q-NUGET-85); unknown properties that hold no address are kept (Q-NUGET-52).
- One rendering reads at most 512 pages of an index (an index that lists more is no registration
  index: 502 `nuget_invalid_upstream_document`, nothing stored), at most 32,768 versions (502
  `nuget_invalid_upstream_document`) and at most `MaxDocumentBytes` inflated over the index and all its
  pages together (502 `upstream_item_too_large`); the pages are read and converted one at a time
  (Q-NUGET-83). A version list holds at most 32,768 versions for every reader of it, a client's
  request, a merge and a mirror's plan alike (Q-NUGET-107), and every one of these documents at most
  2,000,000 JSON values, 64 levels deep (R-ARCH-028).
- A list is read entry by entry: the page, the leaf or the version after the last one allowed is
  refused before it is decoded (Q-NUGET-263). A failed download then names Quader's own bound, not a
  fault of the upstream, and is not tried again (R-CUR-034). What a reader holds is charged to the
  replica's memory while it reads (R-ARCH-005, Q-NUGET-265).
- URL rewriting in rendered documents:

| Property | Rewritten to |
|---|---|
| index, page and leaf `@id`, `parent`, `registration`, dependency `registration` | the serving repository's hive URLs |
| `packageContent`, `catalogEntry.packageContent` | the serving repository's flat container URL |
| `catalogEntry.@id` | the serving repository's leaf URL |
| `iconUrl` pointing into the upstream package content base | unchanged: a remote serves the embedded files of the packages its cache holds only, so the upstream's address is the one that answers for every version (Q-NUGET-137) |
| `projectUrl`, `licenseUrl`, other `iconUrl` values | unchanged (web links shown to people) |
| `advisoryUrl` of an entry of `vulnerabilities` | unchanged when it is an absolute `http` or `https` address without user info (a web link shown to people), dropped otherwise (Q-NUGET-85) |
| `@id` and `@type` inside `deprecation`, `vulnerabilities` and `alternatePackage` | dropped (Q-NUGET-85) |

- Upstream URLs for package content are derived from the discovered `PackageBaseAddress` and the
  canonical path, never from a host named in a client request (R-REPO-043).
- Every cached `.nupkg` is parsed like an upload (R-NUGET-005 steps 1 to 4 with the upstream ID
  rule of R-NUGET-003, without the `SymbolsPackage` rejection), within the replica's `nuget.archive`
  limits as a push is ([Q-NUGET-171](#q-nuget-171--a-cached-package-is-read-within-the-replicas-archive-limits)), and recorded with `origin = 'cache'`
  rows under the ID of the request path. Content that no reader takes for a package (no ZIP end
  record, a ZIP archive without a `.nuspec` at its root, a `.nuspec` that is not well-formed XML) is
  still served and cached, logged and counted (R-NUGET-028), but gets no NuGet rows; the bytes are
  never altered. Every other refusal of the reader (a limit, a name, duplicate or overlapping entries,
  central directory and local headers that disagree, several `.nuspec` files, a `.nuspec` of another
  encoding or shape) and an ID or version that does not parse MUST be refused with 502
  `upstream_package_mismatch`, because the identity cannot be checked (Q-NUGET-84). A cached `.nupkg`
  whose `.nuspec` declares an ID that differs from the request's ID segment (both lowercased as
  R-NUGET-003 says), or a version whose URL form differs from the canonical path, MUST be refused with
  502 `upstream_package_mismatch`. A refused package is not stored. NuGet v3 announces no content
  digest (H-35), so the declared identity is the only check that the upstream served the package that
  was asked for (Q-NUGET-258).
- **Pass-through** (`catalog.Facts.PassThrough`, [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044, Q-REPO-595): a
  `.nupkg` and a `.nuspec` are answered from the remote engine's answer and never read back from the store, so a remote with
  `cache.storeArtifacts: false` passes them through. The `.nupkg` is spooled and its identity checked as above before its first byte, and
  no row records it; the icon, license and README embedded in it are answered from a stored package only (Q-NUGET-137), so such a remote
  answers them 404. Kit check 32.
- Patterns and package-less requests (Q-NUGET-7). Include and exclude patterns of the remote
  (R-REPO-005), namespace claims and pin rules (R-REPO-023) are name patterns matched against the
  descriptor's package name, so `excludePatterns: ["Acme.*"]` keeps internal IDs away from
  nuget.org for version lists, registrations, packages and search results alike. The upstream
  service index, the vulnerability index and pages, search and autocomplete name no package: the
  plug-in marks them repository-level, and R-REPO-005 admits them, so a remote restricted to a few
  ID prefixes still discovers its upstream. Search has its own protection (R-NUGET-016). Symbol
  files are not package-less: their descriptor carries the routing name of the table above (the
  key's first segment without its last extension, lowercased: `acme.widgets` for
  `acme.widgets.pdb/<index>/acme.widgets.pdb`, for the compressed probe
  `acme.widgets.pdb/<index>/acme.widgets.pd_` and for a binary key
  `acme.widgets.dll/<index>/acme.widgets.dll` alike), because a debugger probes every configured
  symbol location for every module it loads, internal assemblies included, and SDK projects name
  the package after the assembly by default
  ([pack target](https://learn.microsoft.com/en-us/nuget/reference/msbuild-targets#pack-target)).
  Every key shape therefore gets a routing name; none is forwarded unprotected. The routing name
  serves patterns, claims, pin rules and the gone rule below only, a global claim also on the remote addressed directly
  ([Q-NUGET-266](#q-nuget-266--a-remotes-symbol-file-is-decided-before-it-is-asked-for-and-a-global-claim-covers-its-routing-name));
  authorization of an upstream symbol file stays repository-level (R-NUGET-013).
- **Gone IDs** (R-REPO-029, [Q-REPO-494](../repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted)).
  The version list `{lower_id}/index.json` is the ID's package document. When the upstream answers 404 or 410 for it, the ID is
  marked gone: what the cache holds of the ID (the stored version list and registrations, the cached `.nupkg` and `.nuspec`, from
  P1 the embedded files and the symbol files whose routing name is the ID) stays served on the remote, its cache view and through
  virtual repositories; a request for anything of the ID the cache does not hold answers 404 without an upstream request. The
  only upstream request for the ID is the version list: when a client asks for it after its negative entry expired, or when another
  request for the ID arrives then, which refreshes the version list first (R-REPO-025, gone packages). The mark clears when the
  upstream serves the version list again.
- **Held versions stay listed** (Q-REPO-494). A version whose `.nupkg` the remote cached (its row of `nuget_version`, written by the
  fill) stays in the version list and in the registration (index, pages, leaves) of every hive the remote serves, also after the
  upstream withdrew it or deleted the ID; its entry is rendered from that row. The documents are the stored upstream documents plus the
  held versions they lack, read with every document request in one statement (`NuGetRegistration`), whose revision of the ID is part of
  the validator; a virtual repository merges a remote member's part with them, so `dotnet restore` of an exact version keeps working.
- **The mark of a version the feed no longer offers** ([R-REPO-079](../repositories-and-proxy.md#r-repo-079--a-version-the-upstream-no-longer-offers-says-so)): a stored version list of the flat container names every version, so a held
  version it leaves out is marked and one it names again loses the mark; the feed's 404 or 410 for the list marks every held version of the
  ID. The registration is not read for it: its pages may be split, and the list is the one document every restore reads.
- Digests (R-REPO-041): NuGet v3 package metadata announces no content digest, so in the MVP the
  plug-in supplies none; `verify-if-available` records the computed digests.
  `remote.integrity.checksumPolicy: require` on a NuGet remote is refused with 422 until
  R-NUGET-029 supplies digests (H-35).
- Metadata cache period (Q-NUGET-2): the NuGet format registers a default metadata period of
  300 s (`cache.metadataTtlSeconds`, R-REPO-024) for the upstream service index, version lists,
  registrations and vulnerability data, and keeps the not-found period at 1800 s. A refresh is a
  conditional request, collapsed within a replica and, through the Valkey flight lock, across
  replicas (R-REPO-026, R-REPO-027, [architecture.md](../architecture.md) R-ARCH-033), so an
  unchanged document costs one 304 per period per remote repository, not one per client. While
  Valkey is unavailable, the collapse works per replica, and the cost rises to one 304 per period
  per `web` replica (R-NUGET-031). Administrators may set any period in the range of R-REPO-024 per
  remote. `.nupkg`, `.nuspec`, icons and symbol files are immutable.
- Push, delete and relist are not offered (405).

Acceptance criteria (against a stub v3 upstream in CI and, in the full run of Test and Release on the commit that closes the phase, against nuget.org):

- `dotnet restore` of a project referencing `Newtonsoft.Json 13.0.3` through `nuget-org` succeeds;
  the `.nupkg` is cached; a second restore with the upstream unreachable succeeds.
- Every URL in `curl <base>/api/nuget/web/nuget-org/v3/registration-semver2/newtonsoft.json/index.json`
  except `projectUrl`, `licenseUrl`, `iconUrl` and `advisoryUrl` starts with
  `<base>/api/nuget/web/nuget-org/v3/` (Q-NUGET-85); the `deprecation` and `vulnerabilities` of a version
  that has them are in the document.
- For a stub upstream with 200 versions of one ID in non-inlined pages, the remote's index uses
  Quader's paging and contains all 200 leaves.
- With `excludePatterns: ["Acme.*"]`,
  `curl <base>/api/nuget/web/nuget-org/v3/flatcontainer/acme.widgets/index.json` answers 404 and the
  stub upstream records no request. With `includePatterns: ["Newtonsoft.*"]` instead, restoring
  `Newtonsoft.Json 13.0.3` through `nuget-org` succeeds, which needs the upstream service index.
- With default settings, a version the stub upstream adds to an already cached version list is
  restorable through `nuget-org` at most 300 s (plus the refresh) later; while nothing changes,
  the stub records only conditional requests answered 304, at most one per document per 300 s
  across both replicas (Valkey available; R-NUGET-031 states the bound without it).
- 50 concurrent restores of the same uncached package across two replicas cause one upstream
  `.nupkg` request (Valkey available; at most one per replica without it, R-NUGET-031).
- The SHA-512 of a `.nupkg` served by the remote equals the one served by the upstream.
- A stub upstream that serves `Other.Pkg 1.0.0` at the content URL of `acme.widgets` 1.0.0 causes
  502 `upstream_package_mismatch`, and no item exists afterwards.
- `Acme.Gone` 1.0.0 is cached through `nuget-org`; after the metadata period the stub answers 404
  for its version list. Then `registration-semver2/acme.gone/index.json`, the `.nuspec` and the
  `.nupkg` answer 404 through `nuget-org`, `nuget-org~cache` and `nuget-all`, the stub records no
  request for any of them, and the `.nupkg` item is still listed by the management item API (the
  generic criterion is R-REPO-029's). After the stub serves the version list again and the negative
  period has passed, `dotnet restore` of `Acme.Gone 1.0.0` through `nuget-all` succeeds.

### R-NUGET-016 · Search and autocomplete through a remote repository
Priority: **MVP** · Covers: PKG-NUGET-024, PKG-NUGET-028

- `forwardSearch: true`: search requests are forwarded to the upstream's search resource with the
  terms of `q` as R-NUGET-010 parses them, written back in the query syntax (so the upstream gets
  exactly the terms the withheld rule below checked, Q-NUGET-80), the same `prerelease`,
  `semVerLevel` and `packageType`, and with `skip` and `take` clamped to Quader's limits
  (R-REPO-025 lets the plug-in map these parameters). A query with a `version:` term that is no
  version matches nothing (R-NUGET-010) and is not forwarded. The answer is read within 8 MiB
  inflated, and a result that lists more than 32,768 versions is removed (Q-NUGET-90). Result URLs are rewritten as
  in R-NUGET-015 (`registration`, `versions[].@id` into the hive that matches the request's
  `semVerLevel`); `owners`, `verified`, `deprecation`, `vulnerabilities`, download counts and
  `packageTypes` are kept, `deprecation` and `vulnerabilities` without the upstream's addresses as
  in R-NUGET-015 (Q-NUGET-85). Results whose ID the remote's delivery rules do not deliver (R-NUGET-035; a remote has no patterns,
  [remote-curation.md](../remote-curation.md) R-CUR-002), refused by remote
  refusal (a `global` claim, R-REPO-023), or not readable by the caller are removed, and versions the rules refuse are removed from a result.
  `totalHits` is the upstream's less the results removed from the returned page for a caller who may read every package of the remote. For a
  caller whose read is decided per package or version it is what the pages seen support, never the upstream's count: `skip` plus the
  results kept, plus one page more while the upstream reports more; `take=0` asks the upstream for one page at the same `skip`, and a
  `skip` past the upstream's results for the last page before its end, and counts from it (Q-NUGET-163). Through a virtual
  repository, R-NUGET-018 step 2 also removes IDs that its claims and pin rules keep away from this
  remote. A result is converted into the shape of a local result and rendered by the same code: a
  version that is no NuGet version and a result without a version are dropped, a caller whose read is
  decided per version sees only the versions it may read (R-NUGET-034), with `totalDownloads` their
  sum, and when the upstream's latest version is among the hidden ones the result shows none of the
  metadata, `deprecation` and `vulnerabilities` that describe it. For such a caller a result is also
  removed when a `version:` term names no version it may read, and when the upstream's latest
  version is hidden and the query has another term, because the upstream matched the terms against
  versions the caller may not read (as Q-NUGET-74 rules out for the local search); members of a result that neither
  R-NUGET-010's result table nor this bullet names are not passed on (Q-NUGET-78).
- **Withheld queries** (Q-NUGET-4). A query is not forwarded when one of its terms is protected;
  the remote then answers that request with its cache-only search. The plug-in splits `q` into
  terms as R-NUGET-010 does (a phrase into its words), drops a `field:` prefix and lowercases each
  term like an ID (R-NUGET-003); it also asks about every run of the characters an ID may hold inside
  a word, with and without a separator at its ends, so `acme!`, `acme*` and `unknown:acme` ask about
  `acme` (Q-NUGET-80). A term is protected when, for a package whose `lower_id` equals
  the term, an exclude pattern of the remote, a namespace claim in effect for the request or a pin
  rule in effect for the request would keep the package away from this remote (R-REPO-005,
  R-REPO-023; through a virtual repository the claims, pin rules and exclude patterns in effect in that
  virtual repository, on the remote directly the `global` claims when remote refusal is on). Whether a pattern
  would refuse the package as well plays no part. A term is also
  protected when it equals the literal part of such a prefix pattern without the `*` and without a
  trailing `.`, `-` or `_` (for `Acme.*`: `acme`); a `packageid:` term and autocomplete's `id` that are one whole ID name that package
  alone and are not held for a stem ([Q-CUR-2660](../remote-curation.md#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself)). Include patterns do not protect terms: they
  restrict what a remote serves, not what is sensitive. The check is `Resolver.KeepsAway` ([architecture.md](../architecture.md) Q-ARCH-271); it uses
  the in-memory claim index of R-REPO-023 and adds no database query. Every replica keeps that index current from the
  PostgreSQL change log (area `claims`, [architecture.md](../architecture.md) R-ARCH-018), so after a
  claim change two replicas can disagree about one query for at most that propagation bound, with
  or without Valkey. Withheld requests are counted (R-NUGET-028).
- Forwarded responses are kept in the engine's registered in-process cache `proxy_query_results` of
  each `web` replica (Q-NUGET-8, Q-NUGET-16, [architecture.md](../architecture.md) R-ARCH-013 step 6,
  R-ARCH-018, Q-ARCH-270), for `nuget.search.remote_result_ttl` and within `proxy.query_cache_bytes`
  (8 MiB by default). The plug-in calls `Host.Remote().Query` with the path `v3/search` (which names
  no package, so the populate check is the repository's, Q-NUGET-79), the clamped parameters and the
  period; the host resolves the remote's service index first, as a fetch does, and the engine owns
  the request, the cache, the circuit and the metrics ([architecture.md](../architecture.md)
  Q-ARCH-282).
  - The key is the remote repository, its configuration version (`config_version`) and the upstream
    request URL with its parameters. The entry is the upstream response as received.
  - Pattern, claim, pin-rule and permission filtering and the URL rewriting run on every use, so a
    claim or grant change applies to cached results as soon as the replica has applied it. A
    change of the remote's configuration drops its entries of the older configuration versions
    (area `repo_config`), and its deletion drops all of them. An entry fetched under the
    configuration the change produced stays through both of the replica's applications of that
    change ([architecture.md](../architecture.md) R-ARCH-018), and so does an entry whose fetch
    met a change of another repository (Q-NUGET-94).
  - Nothing is persisted and nothing is written to Valkey: search results are content served to
    clients ([architecture.md](../architecture.md) Q-ARCH-16).
  - Two replicas may answer one query from copies fetched up to `remote_result_ttl` apart, and
    either may ask the upstream instead. Both answers meet the same contract, which is why this
    per-replica state does not break INV-18 (R-NUGET-030).
  - Forwarding needs `read` on the remote. It stores nothing in the repository, but a query without
    a cached answer contacts the upstream only for a caller who passes the populate check of
    R-AUTHZ-008, as every other contact does (Q-ARCH-270); a caller who does not is served a cached
    answer or the cache-only search. The cache view (R-REPO-032) and an endpoint with
    `cache_fill: false` (R-NUGET-034, R-EP-019) answer with the cache-only search and use no cached
    answer either (Q-NUGET-79).
- When the upstream search fails, the circuit is open (R-REPO-029), the upstream announces no
  search resource or answers with something that is no search document, the remote answers from its
  cache-only search with 200, and counts it in `quader_nuget_search_forward_failures_total`
  (R-NUGET-028).
- `forwardSearch: false`: the remote answers with the cache-only search, which is R-NUGET-010 over
  its `origin = 'cache'` rows.
- Autocomplete (P1) follows the same two modes.

Configuration (system file):

```yaml
nuget:
  search:
    remote_result_ttl: 60s                 # default (proposed); the engine cuts it to one hour
proxy:
  query_cache_bytes: 8388608               # default, 8 MiB per web replica; 0 turns the cache off (Q-NUGET-16)
```

Acceptance criteria:

- `dotnet package search Newtonsoft --source quader-org` returns `Newtonsoft.Json` with upstream
  download counts; every `registration` URL points at `nuget-org`.
- With `forwardSearch: false`, the same search returns only packages restored through the remote
  before.
- With the upstream unreachable, search answers 200 from the cache-only mode.
- `nuget-local` claims `Acme.*` (scope `members`) and holds `Acme.Widgets`. Through `nuget-all`,
  `q=acme`, `q=acme.payments` and `q=packageid:Acme.Widgets` answer 200 and the stub upstream
  records no search request; `q=newtonsoft` is forwarded. With `excludePatterns: ["Contoso.*"]` on
  `nuget-org`, `q=contoso.secret` sent to `nuget-org` directly is not forwarded either.
- `q=partner` through `nuget-all` is answered and cached on both replicas; then `nuget-local`
  claims `Partner.*`. Within 1 s, and with Valkey stopped within `cluster.epoch_poll_interval`
  plus 1 s, neither replica returns a `Partner.*` result from `nuget-org` for `q=partner`, although
  both still hold the cached upstream response.

### R-NUGET-017 · Virtual repository: merged package content and metadata
Priority: **MVP** · Covers: PKG-NUGET-026, REPO-035, REPO-036, REPO-037

Virtual resolution (R-REPO-019: member filtering, pinning, permission filtering, tiers), the merged
metadata cache (R-REPO-020) and dependency-confusion protection (R-REPO-023) are owned by
[repositories-and-proxy.md](../repositories-and-proxy.md). The NuGet merge rules:

| Request | Kind | Merge rule |
|---|---|---|
| Version list | metadata | union of the remaining members' version lists (URL form), deduplicated, ascending |
| `.nupkg`, `.nuspec`, embedded files | artifact | tier resolution of R-REPO-019: local members, then remote caches, then remote upstreams |
| Registration documents | metadata | union of the members' leaves for the requested hive; for a version held by several members, the entry of the member tier resolution would pick for that version's `.nupkg` (R-REPO-019); then R-NUGET-009's paging and URL rewriting to the virtual repository |

- Because the metadata winner and the content winner follow the same order, the registration
  entry a client reads always describes the bytes it downloads.
- Member documents (Q-NUGET-56). Two documents of an ID are merged, each at the canonical path the
  remote adapter stores it at (R-NUGET-015): the version list at `{lower_id}/index.json`, and the
  registration entries at `{lower_id}/.registration/index.json`. A local member contributes the
  rows of its stored versions; a remote member contributes its stored upstream document, inflated when
  the upstream coded it with gzip, and for the registration entries the format reads the pages the
  stored index lists by address through the member, as the remote itself reads them, and converts the
  leaves with the remote's conversion, so a version shows the same entry through the remote and through
  the virtual repository (Q-NUGET-82). A member whose page cannot be read, or that exceeds what is left
  of the merge's budget, is left out and the merge is partial, while the versions the member holds stay listed ([Q-REPO-500](../repositories-and-proxy.md#q-repo-500--a-remote-member-a-merge-cannot-read-is-left-out-not-the-whole-merge));
  a member the caller may not fill contributes the pages it has stored. The merged document is neutral: it holds
  no address and no hive, so one cache entry serves the three hives and every serving address; the
  handler renders the version list, the index, the pages and the leaves from it for the repository the
  client addressed, with R-NUGET-009's paging, the hive's SemVer 2.0.0 rule (R-NUGET-004) and the
  endpoint's exposure (R-NUGET-034). A remote member whose cache the caller may not fill contributes
  only the versions whose package it has cached (R-AUTHZ-008).
- NuGet v3 has no "latest version" artifact request; clients choose from version lists. The union
  already contains every member's versions, upstream ones included, which is what REPO-036 asks
  for.
- Pin rules and namespace claims (R-REPO-023) apply per ID, matched against `lower_id` and
  evaluated on stored configuration only, never on the caller's permissions:
  - For an ID that a pin rule of the virtual repository selects, only that rule's `members`
    contribute to its version list, registration, downloads and search results; a rule may name a
    remote member (a partner feed), which is the only way a claimed ID reaches a remote.
  - Otherwise, for an ID that a claim in effect in the virtual repository covers (a `members` claim
    of a local member, which `local.autoClaim: true` creates on the ID's first publish, or a
    `global` claim of any local NuGet repository), only the local members holding the most specific
    claim contribute; remote members contribute nothing and are not asked upstream, and without
    such a member the answer is 404.
  - The first publish of an ID that a remote member serves needs `manage` or a prior manual claim
    (R-REPO-048, R-NUGET-006); an auto claim is not created when another repository's claim in
    effect in a containing virtual repository covers the ID (R-REPO-023).
- A publish to a member is visible through the virtual repository at once, on every replica: the
  core's merged-metadata cache checks the `packages.rev_seq` of every eligible local member on each
  hit, notification or not ([architecture.md](../architecture.md) R-ARCH-015, Q-ARCH-9). The
  early eviction of R-REPO-020, a best-effort signal through Valkey, only drops entries sooner; a
  merged entry whose remote input was refreshed expires with that entry when the signal is lost.
  A claim that the first push creates (`local.autoClaim`) reaches the other replicas through the
  change log within the bound of R-ARCH-018. A merge without a transiently failing remote member is served
  with `Cache-Status: quader; detail=partial` and not cached (R-REPO-020); its rendering is not kept
  either, and `quader_nuget_virtual_member_skipped_total{repo,reason="unavailable"}` counts it.
- The read check is per member and per ID (`Resolver.Plan`). The merged entry is shared by every
  caller with the same members, so a grant narrower than the ID (a version pattern) is not applied
  inside the merge; the download of the version applies it, and the document may list a version the
  caller cannot fetch.

Configuration (per virtual repository; `virtual` belongs to
[repositories-and-proxy.md](../repositories-and-proxy.md) and is shown for context):

```yaml
key: nuget-all                                   # example
class: virtual
format: nuget
virtual:
  members: [nuget-local, nuget-org]              # example
  deployTarget: nuget-local                      # example
  pinning:                                       # pin rules: R-REPO-023
    rules:
      - packages: ["Acme.*"]                     # example
        members: [nuget-local]
```

Acceptance criteria:

- With `nuget-all` as the only source (`<clear />` in `nuget.config`), `dotnet restore` of a
  project referencing `Acme.Widgets 1.2.3` (local) and `Newtonsoft.Json 13.0.3` (remote) succeeds.
- `Contoso.Util 2.0.0` in `nuget-local`, pushed by a holder of `manage` on it (R-REPO-048), and
  `Contoso.Util` `2.0.0` and `2.1.0` at the stub upstream; `local.autoClaim: false` on
  `nuget-local`, no claims and no rules: the virtual version list is `["2.0.0","2.1.0"]`; the
  `2.0.0` download carries `Quader-Resolved-From: nuget-local` and its registration entry carries
  the local metadata. With `local.autoClaim: true` on `nuget-local` (the push creates the claim)
  the list is `["2.0.0"]` and the stub records no request for `contoso.util` afterwards.
- A pin rule `{"packages": ["Partner.*"], "members": ["nuget-org"]}` in `nuget-all` resolves
  `Partner.Sdk` from `nuget-org` although `nuget-local` claims `Partner.*`.
- Push through `nuget-all`, then `dotnet restore --no-http-cache` through `nuget-all` on the other
  replica within one second sees the new version, also with Valkey stopped.
- With the stub upstream down and nothing cached, local packages still restore through
  `nuget-all`, and the version list of a remote-only ID answers 502, not 404 (R-REPO-019).
- Two local members that both hold `Acme.Widgets 1.5.0` list it once; the registration entry and the
  `.nupkg` are the first member's (`Quader-Resolved-From`), and the validator of every merged document
  is the same on every replica.

### R-NUGET-018 · Virtual repository: merged search and autocomplete
Priority: **MVP** · Covers: PKG-NUGET-026, PKG-NUGET-028

Search through a virtual repository merges the result lists of the members that remain after
R-REPO-019's filtering:

1. Each member is queried in parallel with the request's filters, `skip=0` and
   `take = min(skip + take, virtualMergeWindow)`, at most four members at a time, and the scans of
   the local members in which Go decides rows share the one bound of 200,000 packages of R-NUGET-010
   (Q-NUGET-76). The
   members are those of `Resolver.Plan`, which leaves out every member the caller cannot read and
   says which remote members the caller may fill; rows are kept by the caller's
   `Resolver.ReadScope` (architecture.md Q-ARCH-271), which decides each row as a read through this
   virtual repository: its exposure rules and the lift of a token scope that names it apply, as they
   do to its documents (Q-EP-11, Q-AUTHZ-163, Q-AUTHZ-168, Q-NUGET-75). Local members use
   R-NUGET-010, remote members R-NUGET-016, including its withheld-query rule evaluated with this
   virtual repository's claims and pin rules. A member contributes only the IDs that its own include
   and exclude patterns and this virtual repository's admit (R-REPO-005, Q-NUGET-77), and on an
   endpoint with exposure rules only what the endpoint exposes of this virtual repository: versions
   outside its view are dropped, and a result whose latest version is outside it is dropped whole
   (R-NUGET-034, Q-NUGET-75).
2. Results of a member are removed for every ID that this virtual repository's pin rules or claims
   keep away from that member (R-REPO-023, as in R-NUGET-017), through `searchguard.KeepsPackage`
   ([Q-CUR-2660](../remote-curation.md#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself)): an ID
   whose selected pin rule does not name the member, or, without a pin rule, an ID that a claim in
   effect here covers and the member does not hold. This applies to local members as well
   (Q-NUGET-57), so a search never lists what the version list, the registration and the download of
   the same virtual repository deny.
3. The merged order is: packages whose ID equals a query term exactly (from any member), then the
   remaining results member by member in resolution order, each member's own order kept.
4. Results are deduplicated by `lower_id`. For a package found in several members, `versions` is
   the union (for equal versions the member that tier resolution would pick wins), `version` and
   the package-level fields come from the latest version of that union, `totalDownloads` is the
   sum. Where a local member holds that latest version as a copy of an upstream's, a remote member that has it too gives the
   package-level fields ([Q-REPO-233980](../repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it)).
5. The page `[skip, skip + take)` of the merged list is returned; positions at or beyond
   `virtual_merge_window` return an empty `data`, and a page that crosses the window ends at it
   (Q-NUGET-58).
6. `totalHits` is the sum of the members' `totalHits` minus the duplicates and removals seen in the
   window, and never less than the packages the merge found. It is an estimate; clients use it only to
   decide whether to load more. It is reduced only by what the fetched results showed: a search for the count
   alone (`take=0`) and a page at or beyond the window fetch none and answer the members' sum. The sum can count a package of several
   members once for each, a package that a claim or a pin rule keeps from a member, and one that the patterns keep from a remote member. It
   tells nothing of a package the caller may not read: a local member counts within the caller's read, and a remote member gives its
   upstream's number only to a caller who reads every package of it ([Q-NUGET-8150](#q-nuget-8150--the-total-of-a-search-through-a-virtual-repository-stays-an-estimate-and-says-what-it-counts)). A remote member contributes through the forwarded search of
   R-NUGET-016, which joins the merge at one seam (`Format.searchRemote`): the member is asked for the
   window like every member, its `totalHits` is the count R-NUGET-016 gives the caller, for a caller whose
   read is decided per package or version one client page ahead of the member's page, also at or beyond the
   window where the member is asked to count only (Q-NUGET-163), and its results keep the members R-NUGET-016 keeps (download counts, owners, `verified`,
   `deprecation`, `vulnerabilities`), which a package of several members takes from the member that
   holds its latest version (Q-NUGET-81). A withheld query, an upstream failure, and a caller who
   may not fill the member when no answer is cached, make the member contribute its cache-only
   search.

All URLs in the merged result point at the virtual repository. Autocomplete (P1) merges the same
way: ID mode as a deduplicated union in the order above, version mode as the ascending union of the
members' versions.

Configuration (system file):

```yaml
nuget:
  search:
    virtual_merge_window: 1000   # default; 1 to 10000
```

Acceptance criteria:

- `dotnet package search acme --source quader-all` returns local `Acme.*` packages before upstream
  results, and `q=packageid:newtonsoft.json` returns `Newtonsoft.Json` first.
- A package present in `nuget-local` (`local.autoClaim: false`, pushed by a `manage` holder,
  R-REPO-048) and at the stub upstream, neither pinned nor claimed, appears once with the union of
  its versions; when a pin rule names only `nuget-local` for it, or a claim of `nuget-local` covers
  it, only with the local versions.
- `curl "<feed>/search?q=&skip=1000&take=20"` on `nuget-all` answers 200 with empty `data`.
- With the rule of R-NUGET-034 on the virtual `nuget-customers` and `Acme.Sdk` in its member
  `nuget-internal`, `search?q=acme&prerelease=true` on `customers` lists exactly 2.0.0 and 2.1.0,
  with the bound service account and with a token scoped to read on `nuget-customers` by its key.
- Visual Studio 2022's browse tab on `nuget-all` loads more results while scrolling (manual check,
  recorded per release).

### R-NUGET-019 · Publishing through a virtual repository
Priority: **MVP** · Covers: PKG-NUGET-027, REPO-038

- Push, symbol push, unlist, relist and delete sent to a virtual repository are executed on its
  deploy target (`virtual.deployTarget`, R-REPO-021) and answer exactly as that local repository
  would. Permissions and ownership are checked on the target; the virtual repository's own `read`
  gate applies as well (R-AUTHZ-009 rule 5). Unlist and relist never touch other members.
- Without a deploy target, the publish resources are not listed (R-NUGET-002) and every write answers
  405 `no_deploy_target` to a caller with `read` on the virtual repository; nothing is stored
  ([Q-REPO-549](../repositories-and-proxy.md#q-repo-549--every-formats-write-to-a-virtual-repository-without-a-deploy-target-answers-405)).

Acceptance criteria:

- `dotnet nuget push Acme.Widgets.1.4.0.nupkg --source quader-all --api-key "$TOKEN"` stores the
  package in `nuget-local`; `/files/web/nuget-local/acme.widgets/1.4.0/acme.widgets.1.4.0.nupkg`
  exists.
- After removing the deploy target, the same push answers 405 `no_deploy_target` and the service index of
  `nuget-all` lists no `PackagePublish/2.0.0`.

### R-NUGET-020 · Symbol package push
Priority: **MVP** · Covers: PKG-NUGET-029, PKG-NUGET-050

API ([symbol package publish](https://learn.microsoft.com/en-us/nuget/api/symbol-package-publish-resource)),
an API-key endpoint (R-NUGET-012):

| Request | Responses | Permission |
|---|---|---|
| `PUT <feed>/symbolpackage`, body as package push, carrying a `.snupkg` | 201 stored; 400 invalid symbol package; 401; 403; 404 no package with that ID and version in the repository; 409 the version holds a different symbol package; 413; 507 Insufficient Storage `quota_exceeded` when the repository's or its project's storage quota is reached or would be crossed ([storage.md](../storage.md) R-STOR-029) | `deploy` on the ID, ownership |

- Validation, beyond the archive and `.nuspec` rules of R-NUGET-005: the package types MUST include
  `SymbolsPackage`; the matching `.nupkg` (same URL form) MUST exist in the target repository;
  entries MUST have one of the extensions `.pdb`, `.nuspec`, `.xml`, `.psmdcp`, `.rels`, `.p7s`
  (the constraints nuget.org applies,
  [symbol packages](https://learn.microsoft.com/en-us/nuget/create-packages/symbol-packages-snupkg));
  every `.pdb` MUST be a Portable PDB or a Windows PDB (MSF 7.00) by its file signature.
- The `.snupkg` is stored as an item at its canonical path (R-NUGET-005) and recorded below.
  Re-pushing byte-identical content answers 201 without change; different content answers 409,
  because symbols must match the binaries of the immutable package.
- Legacy `.symbols.nupkg` packages carry no `SymbolsPackage` type and are rejected with 400. The
  dedicated symbol push address for nuget.exe older than 3.5 is not offered.
- NuGet clients push a `.snupkg` lying next to the pushed `.nupkg` automatically, the package first;
  each push hits its own resource.
- Symbols for a version that is a copy of one a remote fetched make that version the repository's own: where it holds no other own
  version of the ID, the push is the ID's first publish, with the shadowing check, the claim and `package.published`
  ([Q-REPO-8610](../repositories-and-proxy.md#q-repo-8610--the-first-version-that-is-no-upstreams-is-a-names-first-publish)).
- Symbol packages are removed with their package version (R-NUGET-005, R-NUGET-007).
- One deleted alone goes to the trash can with its extracted PDBs, their keys answer 404 at once, and the next push is accepted, of the
  same bytes or of others. Each symbol package has its own rows, so several of one version lie side by side
  ([Q-NUGET-262](#q-nuget-262--a-symbol-package-owns-its-rows-so-one-in-the-trash-can-blocks-no-push)):

  | Act on the older one in the trash can | The version holds | Answer |
  |---|---|---|
  | restore | no symbol package | it comes back with its PDBs and keys |
  | restore | a newer one | refused, `exists`; with `overwrite` they change places |
  | restore | nothing, its `.nupkg` is gone too | refused, `nuget_package_missing`: restore the package first |
  | purge | any | its rows, keys and PDBs go, the newer one's stay |
- The symbol push is one request. The client sends it only after the package push has succeeded
  (R-NUGET-032), and the matching `.nupkg` is looked up in PostgreSQL, so the two pushes may reach
  different replicas (R-NUGET-030). The push extracts nothing: it validates, stores the
  `.snupkg` and commits. Validation reads the first 32 bytes of each `.pdb` for its signature and
  no more (Q-NUGET-61); the `.snupkg` is linked to its version, so the removal of the version
  takes it along, and the push raises the package's revision like every write of the generic
  rows (Q-ARCH-212).
- The symbol push's commit transaction enqueues the indexing job of that one symbol package
  (Q-NUGET-11): kind `nuget-symbol-index` on queue `index`, dedup key
  `nuget-symbol-index:<item id>` (the `.snupkg`'s) in mode `exclusive`, arguments `item_id` and
  `repository_id`. The job extracts and keys the PDBs (R-NUGET-021) and records its result: `indexed_now` with the
  number of files, `failed` with the reason of `index_error`, `indexed` for a package an earlier run indexed, `gone` for one
  that was removed or lies in the trash can. A symbol package that waits for its indexing without a job, because it was stored before the job indexed
  (when it only recorded the package, Q-NUGET-60) or its job failed after its attempts, is queued by the task `describe`
  ([npm.md](npm.md) R-NPM-050; a worker queues it at its start while such a package exists, the scheduler runs it once a day and
  an operator through [operations-and-observability.md](../operations-and-observability.md) R-OPS-019), at the task's low
  priority; a package that ended with `index_error` is tried again only by the
  reindex of R-NUGET-025
  ([Q-NUGET-181](#q-nuget-181--a-reindex-and-the-task-describe-bring-a-symbol-package-to-its-indexing-and-the-lag-counts-from-pending_since)).

Data model:

```sql
CREATE TABLE nuget_symbol_package (
    item_id       bigint PRIMARY KEY REFERENCES items (id) ON DELETE CASCADE, -- the .snupkg, live or in the trash can
    version_id    bigint NOT NULL REFERENCES package_versions (id) ON DELETE CASCADE,
    indexed_at    timestamptz,                                               -- set by R-NUGET-021
    index_error   text,                                                      -- R-NUGET-021: why a package could not be indexed
    pending_since timestamptz NOT NULL DEFAULT now()                         -- since when it waits: the push, or a reindex that cleared index_error
);
```

Acceptance criteria:

- `dotnet pack -c Release -p:Version=1.5.0 -p:IncludeSymbols=true -p:SymbolPackageFormat=snupkg`,
  then `dotnet nuget push out/Acme.Widgets.1.5.0.nupkg --source quader-local --api-key "$TOKEN"`
  stores both files.
- `nuget push Acme.Widgets.1.5.1.snupkg -Source quader-local -ApiKey %TOKEN%` before the `.nupkg`
  answers 404; after pushing the `.nupkg` it answers 201; pushing it again answers 201.
- A `.snupkg` containing a `.dll` answers 400; a `.symbols.nupkg` answers 400.
- A `.snupkg` with a `.pdb` that is neither a Portable PDB (`BSJB`) nor a Windows PDB
  (`Microsoft C/C++ MSF 7.00`) answers 400; a different `.snupkg` for a version that holds one
  answers 409 `nuget_symbol_package_exists`; of two different ones pushed at once one answers 201, the other 409.
- With the trash can on, a `.snupkg` deleted alone blocks no push, whatever its bytes, and its restore answers as the table above says.
- The push enqueues exactly one `nuget-symbol-index` job, also when it is repeated; with the
  `worker` Deployment running, the job succeeds on the `index` queue and its result names the
  state of the package (`indexed_now`, `failed`, `indexed` or `gone`).

### R-NUGET-021 · Symbol server for local repositories
Priority: **P1** · Covers: PKG-NUGET-030

Debuggers (Visual Studio, WinDbg, dotnet-symbol) request files with the Simple Symbol Query
Protocol ([SSQP](https://github.com/dotnet/symstore/blob/main/docs/specs/Simple_Symbol_Query_Protocol.md)):
`GET <feed>/symbols/<key>`, where the key is `<file>/<index>/<file>`
([key conventions](https://github.com/dotnet/symstore/blob/main/docs/specs/SSQP_Key_Conventions.md)).

| PDB kind | Index part of the key | Taken from |
|---|---|---|
| Portable PDB | GUID (32 lowercase hex) followed by `FFFFFFFF` | the PDB ID in the `#Pdb` stream |
| Windows PDB | GUID (32 lowercase hex) followed by the age in hex without leading zeros | the GUID of the PDB info stream (stream 1) of the MSF container, the age of its DBI stream (stream 3) when that stream's header is valid, else the info stream's, as dotnet/symstore's key generator reads them ([Q-NUGET-179](#q-nuget-179--a-symbol-packages-pdbs-are-generated-items-of-its-version-published-one-by-one-and-served-once-indexed_at-is-set)). The age `FFFFFFFF` is the Portable PDB's: a Windows PDB that carries it is `unparseable` (Q-NUGET-267) |

The GUID is written as .NET's `Guid.ToString("N")` writes it: the first three fields as little-endian integers, then the last
eight bytes. Verified against the assembly and the symbol package a .NET 10 SDK built: the key and the checksum read from the
`.pdb` are the ones the assembly's CodeView and PDB checksum entries lead a debugger to
(`TestR_NUGET_021_ThePortablePdbKeyAndChecksumAreTheOnesADebuggerAsksFor`).

- Indexing runs as a job on the `worker` role, never in the push request (Q-NUGET-11).
  - One job per symbol package. The symbol push's commit transaction enqueues kind
    `nuget-symbol-index` on queue `index`, with dedup key `nuget-symbol-index:<item id>` in mode
    `exclusive` ([architecture.md](../architecture.md) R-ARCH-016). The jobs of one repository
    therefore spread over every `worker` replica; no repository's indexing waits for one replica.
  - The job reads the `.snupkg` from object storage with ranged reads: the central directory
    first, then each `.pdb` entry. It spools one extracted PDB at a time, with the spool
    reservation of [storage.md](../storage.md) R-STOR-004, and never the whole archive, so a symbol
    package larger than the worker's spool ([ha-and-helm.md](../ha-and-helm.md) R-HA-035) can
    still be indexed. Each `.pdb` becomes a generated item linked to its version (storage layout of R-NUGET-005), published with its
    key in one transaction of the publication port ([storage.md](../storage.md) Q-STOR-182), so it goes to the trash, comes back and
    is removed with the version's other files, or with its symbol package alone (R-NUGET-020). Its key is computed and stored lowercased. For a Portable PDB the job also computes
    the checksum: SHA-256 over the file with the 20-byte PDB ID zeroed
    ([PE/COFF PDB checksum entry](https://github.com/dotnet/runtime/blob/main/docs/design/specs/PE-COFF.md)).
  - A `.pdb` is published only if an assembly of the version's `.nupkg` (`.dll`, `.exe`, `.winmd`) names it: a CodeView entry of the
    assembly's debug directory holds the GUID and the age of its key, for a Portable PDB the mark of a Portable PDB in place of the
    age. The assembly at the `.pdb`'s own path is read first, the others only for a `.pdb` that one does not name; each is spooled as a
    `.pdb` is, never two files at a time, and read at most once. Both archives are read within the limits of `nuget.archive`
    ([Q-NUGET-34920](#q-nuget-34920--a-pdb-is-indexed-only-if-an-assembly-of-its-package-names-it)).
  - The last transaction locks the `nuget_symbol_package` row and sets `indexed_at`, unless it is set already; a key is served
    only once it is set. A job released by a drain ([ha-and-helm.md](../ha-and-helm.md) R-HA-011), retried after a crash or started
    by a reindex therefore serves nothing it did not finish, and a run that starts again publishes the same items (an identical file
    changes nothing) and writes the same rows. Objects written by a run that did not commit are orphans, removed by the orphan
    sweep ([storage.md](../storage.md) R-STOR-026)
    ([Q-NUGET-179](#q-nuget-179--a-symbol-packages-pdbs-are-generated-items-of-its-version-published-one-by-one-and-served-once-indexed_at-is-set)).
  - A package that cannot be indexed is not retried forever. A `.pdb` whose streams cannot be
    parsed, one that no assembly of the package names, or a file larger than the worker's spool can reserve, sets `index_error`
    (`unparseable`, `no_assembly`, `too_large`) together with `indexed_at`, is logged and counted (R-NUGET-028), and the job
    succeeds; that package's keys answer 404, and the PDBs the run published of it are removed in the transaction that sets
    `index_error`. The version's page says the reason (R-NUGET-038). `too_large` is a `.pdb`, or an assembly the job has to read, larger than the worker's
    spool budget or the installation's largest upload, or a package whose assemblies name more than 131,070 PDBs. Transient
    failures (object storage, a spool reservation that may succeed later) fail the attempt, and R-ARCH-016 retries it with backoff.
    A reindex (R-NUGET-025) clears `index_error` and tries again; a package whose job failed after its attempts is queued again by
    the task `describe` (R-NUGET-020).
  - Until its symbol package is indexed, a key answers 404. Proposed bound: a key is servable
    within 30 s at p99 after the symbol push's 201, under the reference load of
    [architecture.md](../architecture.md) R-ARCH-027.
- Keys are compared case-insensitively. When several versions or packages hold the same key, the file of the symbol package pushed
  first is served, of those whose PDB the request's checksums admit, that the caller may read and that the endpoint exposes. A
  later symbol package therefore neither replaces nor hides a file
  ([Q-NUGET-267](#q-nuget-267--of-several-files-under-one-symbol-key-the-one-pushed-first-answers)).
- When the request carries a `SymbolChecksum` header (`SHA256:<hex>`, several separated by `;`, the algorithm and the hex read
  without regard to case; an entry that does not read is left out)
  and the PDB is portable, the file is served only if one listed checksum matches; otherwise 404. The index is asked for the
  checksums, so however many other files hold the key, the right one is found.
- Response: 200 `application/octet-stream` with `Vary: SymbolChecksum`, so a cache in front of the repository (a Bastion's, bastion.md
  R-BAS-021) keeps the answers apart per checksum; 404 for unknown keys, including the compressed
  (`.pd_`) and pointer (`file.ptr`) probes debuggers send, and for a key that is not three segments.
- Authentication and permission as for package downloads (R-NUGET-012, R-NUGET-013): the read is decided on the version that holds
  the file. On an endpoint with `exposure: rules` a file of a version the rules hide is not found (R-NUGET-034,
  [Q-NUGET-177](#q-nuget-177--a-symbol-file-is-exposed-by-its-version-and-a-remotes-not-at-all-on-an-endpoint-with-rules)).
- The version's page names the address beside the symbol package it holds (R-NUGET-038).
- Users configure `<feed>/symbols/` as a symbol location in the debugger. What a debugger's tool sends, measured with dotnet-symbol
  10.0.750501 on Linux on 2026-12-07 against a local, a virtual and a remote repository (the request log of the replica and a listener
  that printed the headers):

  | What | dotnet-symbol sends |
  |---|---|
  | The PDB of a module (the default, `--symbols`) | one `GET <feed>/symbols/<file>/<index>/<file>`: the file name lowercased, the index as it writes it (`0d6c02e7d25d499ab3d72a996ed88799FFFFFFFF`, the GUID in lower case and the age part `FFFFFFFF` in upper case), with `SymbolChecksum: SHA256:<hex>` and `X-TFS-FedAuthRedirect: Suppress`, no `User-Agent`; no other shape, no `.pd_` or `file.ptr` probe, no retry of a 404 |
  | `--windows-pdbs` | also the key of a Windows PDB, `<file>.pdb/<guid><age>/<file>.pdb`: 404 for a module built with a Portable PDB, which has none |
  | `--modules` | the module's own key, `<file>.dll/<TIMESTAMP><size of image>/<file>.dll`: 404, since a repository serves the PDBs of its symbol packages only; nuget.org's symbol server serves no module either (it answers the key 403, which a remote reports as 404, Q-NUGET-176) |
  | `--authenticated-server-path <PAT> <url>` | `Authorization: Basic` of an empty user name and the PAT, sent with the first request; a token passes it as any Basic password (R-NUGET-012) |
  | `--server-path <url>` | no credential; a repository's 401 (`WWW-Authenticate: Basic realm="quader"`) is reported as `401 Unauthorized` and not answered |

  A private repository is therefore set up in dotnet-symbol with `--authenticated-server-path`. Visual Studio and WinDbg were not
  run: whether they answer the Basic challenge, and which shapes beyond the key they send, is open (H-2855).

Data model:

```sql
CREATE TABLE nuget_symbol_file (
    repository_id bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    symbol_key    text   NOT NULL,   -- lowercased "<file>/<index>/<file>"
    package_item_id bigint NOT NULL REFERENCES nuget_symbol_package (item_id) ON DELETE CASCADE,
    item_id       bigint NOT NULL REFERENCES items (id) ON DELETE CASCADE,  -- extracted PDB
    pdb_kind      text   NOT NULL CHECK (pdb_kind IN ('portable', 'windows')),
    checksum      bytea,             -- SHA-256 per the PE/COFF rule; portable only
    PRIMARY KEY (repository_id, symbol_key, package_item_id)
);
```

Acceptance criteria:

- `curl -u x:$TOKEN <feed>/symbols/acme.widgets.pdb/<guid>ffffffff/acme.widgets.pdb` downloads the
  PDB whose bytes equal the entry in the `.snupkg`; `dotnet-symbol --authenticated-server-path $TOKEN <feed>/symbols/ -o out
  Acme.Widgets.dll` against a private repository writes the PDB the build made, byte for byte, and without the PAT reports the 401
  and writes nothing (`TestNuGetSymbolsDotnetSymbol`, set `nuget`); `dotnet-symbol --server-path <feed>/symbols/ -o out
  Acme.Widgets.dll` against a repository with anonymous read does the same (measured on 2026-12-07, the table above).
- The same request with a wrong `SymbolChecksum` answers 404; with the right one 200.
- After `dotnet nuget push` of a `.nupkg` with its `.snupkg`, the PDB's key answers 200 within
  30 s. With the `worker` Deployment scaled to zero, the push still answers 201 and the key answers
  404; after scaling back, the key answers 200 without another push.
- 200 symbol packages are pushed to `nuget-local` within one minute, and the node of one `worker`
  is drained while their jobs run. Every key answers 200 afterwards, no job counts the interrupted
  attempt, and no `nuget_symbol_file` row exists twice. Before the drain,
  `quader_jobs_running{kind="nuget-symbol-index"}` is above 0 on both `worker` replicas at the same
  time.
- A `.snupkg` whose `.pdb` carries a valid Portable PDB signature but a corrupt `#Pdb` stream ends
  with `index_error = 'unparseable'`; a valid symbol package pushed after it is servable within the
  bound above.
- A `.snupkg` whose `.pdb` no assembly of its version's `.nupkg` names ends with `index_error = 'no_assembly'` and its key answers 404;
  the package whose assembly names it answers the key once its own symbols are indexed.
- Visual Studio 2022 with Just My Code off and `<feed>/symbols/` as symbol location steps into
  `Acme.Widgets` source when debugging a consumer (manual check, recorded per release; not run, H-2855).

### R-NUGET-022 · Symbol proxy and symbol resolution through virtual repositories
Priority: **P1** · Covers: PKG-NUGET-031, PKG-NUGET-032

- A remote repository with a non-empty `nuget.symbolServerUrl` answers
  `GET <feed>/symbols/<key>` by requesting `<symbolServerUrl>/<key>` (key lowercased) through the
  remote request path, forwarding a `SymbolChecksum` header when present (written as debuggers write it, `SHA256:<HEX>`). The
  setting has no default: a remote created from nuget.org's preset stores `https://symbols.nuget.org/download/symbols`, any other
  asks no symbol server until it is set, and its keys answer 404
  ([Q-NUGET-178](#q-nuget-178--a-remote-of-nugetorg-asks-nugetorgs-symbol-server-any-other-remote-none-until-it-is-set)). The
  host must be the upstream origin or in `remote.extraHosts` (R-NUGET-014). Results are cached as immutable artifacts, and a cached
  file stays when the symbol server no longer has it (R-REPO-029).
- nuget.org's symbol server answers a request without `SymbolChecksum` with 403 whatever the key, and redirects a request whose
  checksum it has to Azure's blob storage (measured on 2026-12-07). The remote request path reports the 403 as a refused credential
  (502 `upstream_auth_failed`); for a symbol request without checksums it is the debugger's 404, which the debugger neither retries
  nor counts against the symbol location
  ([Q-NUGET-176](#q-nuget-176--a-remote-caches-a-symbol-file-per-set-of-checksums-and-a-refusal-without-checksums-is-a-miss)).
- The checksums of a request are part of the cache path, normalized (lowercased, sorted, without duplicates):
  `.symbols/<key>` without them, `.symbols/<file>/<index>/<algorithm>-<hex>[+…]/<file>` with them. The cache entry, its flight
  lock and its negative entry, which live in Valkey under keys hashed from the path
  ([architecture.md](../architecture.md) R-ARCH-030), are therefore kept apart per set of checksums: a miss under one set never
  hides the file from a request with another, and a probe without checksums never hides it from a request with them. A Portable
  PDB fetched for a set of checksums is stored only when one of them is its checksum (502 `upstream_package_mismatch` otherwise,
  nothing stored), so a cached file is served only to requests whose checksum it matches (R-NUGET-021).
- Claims, pin rules and a virtual repository's patterns see the routing name of a symbol request (the key's first segment
  without its last extension, R-NUGET-015). A virtual repository in which `Acme.*` is claimed or pinned to local members never asks
  the upstream symbol server for `acme.widgets.pdb` (nor for its `.pd_` probe), and `/files/` and the item API through it route the
  stored file the same way ([Q-NUGET-13580](#q-nuget-13580--files-through-a-virtual-repository-routes-a-symbol-file-by-its-routing-name)). A `global` claim holds on the remote addressed
  directly too, for what its cache holds as well: 404 without an upstream request (R-REPO-023 "Remote refusal"). An internal
  assembly whose name nothing covers is still requested upstream when a local member does not hold it (Security notes).
- Addressed directly, a remote decides `read` at the file's canonical path, as a file of no package (R-NUGET-013), before the cache
  or the symbol server is asked. A grant or a token that names packages only, or that leaves out `.symbols/**`, reads none
  ([Q-NUGET-266](#q-nuget-266--a-remotes-symbol-file-is-decided-before-it-is-asked-for-and-a-global-claim-covers-its-routing-name)).
- Symbol packages cannot be pushed into a remote repository (405).
- A virtual repository answers symbol requests from its members in tier order: local symbol
  files first, then remote caches, then remote upstreams, and names the member that answered in `Quader-Resolved-From`
  (R-REPO-019). A local member's file is decided on its version (R-NUGET-013), so a caller who may read its package alone gets it as from the
  member itself; a remote's stays decided at its path. A member that refuses the file to a signed-in caller is passed over silently, whatever
  its `hideExistence` says: the answer is the `404` of a key no member holds, with the sentence of the plan at the key's path (R-REPO-019
  step 4, R-AUTHZ-009 rules 2 and 8). For an anonymous caller the challenge is kept: where no other member serves the key, the answer is the
  `401` of the member that asks for a sign-in (R-NUGET-012). The resolution explanation explains that path, a remote's cache entry: a local member stores nothing
  there, so for a caller whose grants name packages it counts the member as one the caller cannot read, though the request asks it. On an endpoint with `exposure: rules` its remote members' symbol files are not found
  ([Q-NUGET-177](#q-nuget-177--a-symbol-file-is-exposed-by-its-version-and-a-remotes-not-at-all-on-an-endpoint-with-rules)).

Acceptance criteria:

- Through `nuget-org`, the key and `SymbolChecksum` of a known nuget.org portable PDB return the file, and the second request is
  served from the cache. Against the live symbol server this is a measurement, run once and written down here, not a test of any
  run: what it shows of Quader is held on every change by the integration test of a remote whose symbol server answers as nuget.org's
  does (`symbol_server_test.go`), and nuget.org's own answers are recorded above (403 without checksums, the redirect to Azure's blob
  storage). Measured on 2026-12-07 with dotnet-symbol 10.0.750501 on `lib/net6.0/Newtonsoft.Json.dll` of Newtonsoft.Json 13.0.4,
  fetched through the same remote, against a local profile with the nuget.org preset's remote `nuget-org` and a virtual
  `nuget-all` of a local repository and `nuget-org`:

  | Request of the key `newtonsoft.json.pdb/21150728e03a4fd3a96be9f796f7de9bFFFFFFFF/newtonsoft.json.pdb` | Status | Time | Upstream requests |
  |---|---|---|---|
  | dotnet-symbol to symbols.nuget.org directly (the reference) | 200 | — | — |
  | through `nuget-org`, first | 200 | 1.9 s | symbols.nuget.org 302 (0.7 s), then the redirect's Azure blob storage 200 (0.9 s) |
  | through `nuget-org`, second | 200 | 0.14 s | none: from the cache |
  | through `nuget-all` | 200 | 0.09 s | none: from `nuget-org`'s cache |

  The four PDBs dotnet-symbol wrote have one SHA-256, `bc4d88ef5e8bef9c68a25900a04c73cfc1cde776a0dba86daf1acc1c15bd9e36`, and each
  passed its own check of the `SymbolChecksum` it sent.
- Through `nuget-all`, a key present in `nuget-local` is served locally without an upstream
  request; an unknown key requested with `SymbolChecksum` answers 404 and is not requested upstream
  again within the negative cache period.
- With `Acme.*` claimed by `nuget-local`, a request through `nuget-all` for an `acme.payments.pdb`
  key that no local member holds answers 404 and the stub symbol server records no request.
- A request without `SymbolChecksum` that the symbol server answers 403 (nuget.org's answer) answers 404, and a Portable PDB the
  symbol server sends for a checksum that is not its own is not stored (502 `upstream_package_mismatch`).

### R-NUGET-023 · Vulnerability information
Priority: **P1** · Covers: PKG-NUGET-051

NuGet 6.7 and later download the
[vulnerability resource](https://learn.microsoft.com/en-us/nuget/api/vulnerability-info) during
restore and audit packages locally.

- `nuget.vulnerabilityInfo` is `local | upstream | off`
  ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-018, Q-VULN-10). `local`, from
  M4b, serves Quader's own advisory data on every class; `upstream` is the pass-through of this
  requirement, on remote and virtual repositories, and is refused on a local one when the repository document
  is written (`x-quader-enum-classes` of the schema); `off` lists no resource. The default is `local`
  while the installation's `vulnerabilities.enabled` is `true` and its OSV source is not `off`,
  otherwise `upstream` on remote and virtual repositories and `off` on local ones.
- A remote repository with `nuget.vulnerabilityInfo: upstream` whose upstream offers
  `VulnerabilityInfo/6.7.0` lists the resource in its own service index and serves
  `<feed>/vulnerabilities/index.json` and `<feed>/vulnerabilities/<name>.json`. Index and pages are
  metadata cache entries; page URLs are rewritten to the remote; `@updated` is kept, so clients
  re-download a page only when the upstream changed it. An index that is not an array of at most 16 entries with valid,
  distinct names is refused whole as an invalid upstream document, and a page that is not a JSON object likewise
  ([Q-NUGET-190](#q-nuget-190--an-upstreams-vulnerability-page-is-cached-under-its-address-and-its-date)).
- A virtual repository lists the resource when at least one readable remote member offers it and
  that member's own mode is not `off`.
  Its index is the concatenation of the members' entries, with `@name` rewritten to
  `<member tag>-<upstream name>` (`formats.MemberTag`, 16 hex digits, R-EP-018), an upstream name of more than 15 characters replaced by
  the first 15 hex digits of its SHA-256, so that a name has at most 32 characters, and page URLs pointing at the virtual repository. The index MUST NOT exceed 16 entries; members
  beyond that are dropped in resolution order and the drop is logged
  ([Q-NUGET-191](#q-nuget-191--a-virtual-repository-takes-the-pages-of-its-remote-members-whose-own-mode-is-not-off)).
- A page served through a virtual repository leaves out every package whose name is internal for an audit through it
  ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-010), as Quader's own page does, whether or not the scanning is on.
  Of a claimed name the versions copied from an upstream are named, the repository's own are withheld:
  an upstream's entry stays for each copy the caller may read that its range holds, as `[V]`
  ([Q-VULN-41140](../vulnerability-scanning.md#q-vuln-41140--a-page-or-document-that-names-the-upstreams-copies-is-kept-per-set-of-them)).
  Its `ETag` names what is left out and that set. The upstream writes the page and one entry can become one per copy, so the page made is
  bounded as the upstream's is: at most 128 MiB, its ranges may hold copied versions at most 2,000,000 times, the most values Quader reads
  of a document (both `502 upstream_item_too_large`, which no setting raises), and each entry is charged to the replica's memory guard
  before it is taken (`503 server_busy`, [Q-ARCH-1080](../architecture.md#q-arch-1080--the-work-memory-of-a-request-is-charged-to-the-guard-before-the-work-starts)),
  and the work ends with the request. Through a remote no name is internal, so its page is the upstream's
  ([Q-NUGET-27260](#q-nuget-27260--an-upstreams-vulnerability-page-leaves-out-the-internal-names-through-a-virtual-repository)).
- Until M4b, local repositories do not list the resource, because Quader holds no advisory data of
  its own then; from M4b they list Quader's resource in mode `local` (R-VULN-018). Because
  advisories are keyed by package ID, a virtual repository that includes a nuget.org remote also
  audits public packages restored from local members.
- Deprecation and vulnerability data inside registration entries of remote packages pass through
  (R-NUGET-015), except where Quader's own data decides the entries' vulnerabilities
  ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-032).

Acceptance criteria:

- `dotnet restore` through `nuget-all` of a project referencing a package version with a known
  advisory reports the matching `NU190x` warning.
- The virtual vulnerability index has at most 16 entries and every `@id` points at `nuget-all`.
- With the scanning off, a name of the upstream's page that a local member of `nuget-all` claims is not in the page of `nuget-all`; the
  page of the remote has it.

Built (2026-12-14, package FC-7): [vuln_upstream.go](../../../internal/formats/nuget/vuln_upstream.go) (the listing, the index and
the pages of a remote and a virtual repository), [remote/vulnerabilities.go](../../../internal/formats/nuget/remote/vulnerabilities.go)
(the checks of an upstream's index and page), the kinds `kindVulnIndex` and `kindVulnPage` of
[remote.go](../../../internal/formats/nuget/remote.go), the mode and its default `vulnInfoModeOf` of
[vuln_documents.go](../../../internal/formats/nuget/vuln_documents.go). The acceptance with `dotnet restore` is not run: the stub
upstream of the integration test serves two pages through a remote and a virtual repository, the second with and without a claimed name
(`TestR_NUGET_023_TheUpstreamsVulnerabilityInformationThroughARemoteAndAVirtual`). The names left out (2026-12-27, package GAP-19):
`withoutInternal` of vuln_upstream.go, `VulnPageNarrowed` of remote/vulnerabilities.go.

### R-NUGET-024 · Embedded icon, license and README
Priority: **P1** · Covers: PKG-NUGET-055

Packages may embed an icon, a license file and a README
([implementation guide](https://learn.microsoft.com/en-us/nuget/api/implementation-guide)).

- **A package leads with its README** (the owner, 2026-11-25,
  [R-UI-218](../api-and-ui.md#r-ui-218--a-package-leads-with-the-documentation-its-format-carries)): a package's name opens its newest
  version's page on the tab **README**, the file the `.nuspec` names; the head switches between the versions, and the table of every
  version is `…/<id>/-/versions`. A version without one opens on its first tab with content and its README tab says that there is none
  to show; the nuspec's `description` is not a document to read
  ([Q-UI-1245](../api-and-ui.md#q-ui-1245--a-version-without-documentation-opens-on-its-first-tab-with-content-and-its-readme-tab-says-so)).
  The README of a remote's package that no client fetched yet is read through on the tab **Upstream**, not stored
  ([R-CUR-028](../remote-curation.md#r-cur-028--an-opened-package-of-the-tab-upstream-shows-its-documentation-and-the-facts-of-its-newest-version-read-through-and-not-stored)).

- The files the `.nuspec` names in `icon`, `license` (type `file`) and `readme` are read out of the stored `.nupkg` when a client
  asks for one, through the one reader of a stored package (`nupkg.Open`, the reader the package view's README uses), with ranged
  reads: the end record, the central directory and the entry. The package is opened within the `nuget.archive` limits, as at its upload.
  An object store that fails is an error, never a file the package does not hold. No file is extracted at ingestion and none is stored as an item
  ([Q-NUGET-135](#q-nuget-135--an-embedded-file-is-read-out-of-the-stored-package-when-a-client-asks-for-it)). Limits: icon at most
  1 MiB and JPEG or PNG by content; license and README at most 1 MiB of UTF-8 text. A file outside the limits, and one the package
  does not hold, is answered as one the package does not embed (404); the package is still accepted. The reading of a package (a push,
  a remote's fill, the re-parse of R-NUGET-025) checks the icon and the license file against these limits and keeps the verdict in
  `nuget_version.metadata` (`embeddedWithinLimits`,
  [Q-NUGET-194](#q-nuget-194--the-reading-of-a-package-checks-the-limits-of-its-icon-and-its-license-file-and-the-documents-link-only-a-file-within-them)).
- Endpoints, permission `read` on the ID, `GET` and `HEAD`: `<feed>/flatcontainer/{lower_id}/{lower_version}/icon`
  (`image/png` or `image/jpeg`), `…/license` (`text/plain; charset=utf-8`), `…/readme`
  (`text/markdown; charset=utf-8`); 404 when the package embeds none. Each answer carries a strong `ETag` of the package's
  SHA-256 and the file's name, and an `If-None-Match` that names it is a `304` without a read of the object store. The three are
  `Metadata` routes, documents and no downloads of the package
  ([Q-NUGET-136](#q-nuget-136--an-embedded-file-is-content-of-its-package-the-checks-of-its-download-decide-and-its-routes-are-metadata-routes)).
  The `readme` route is wiki content
  ([authorization.md](../authorization.md) R-AUTHZ-034): it is declared with `Wiki: true`, and its handler asks the wiki of the package
  in the repository it reads from
  ([Q-AUTHZ-473](../authorization.md#q-authz-473--a-wiki-route-decides-the-wiki-of-the-package-it-serves-and-the-kit-serves-it-to-a-caller-without-the-wiki)).
  A caller who may read the package but not that wiki gets the 404 of a package without README, and a request without a credential to a
  local or remote repository the 401 with the challenge; a virtual repository passes such a member over. The icon and the license are
  artifacts metadata.
- The checks of a download: an embedded file is content of the package it is read from. Each read decides the checks of a download
  of that `.nupkg` (`ItemStore.Check`: the malware gate of [malware-scanning.md](../malware-scanning.md) R-MAL-013, the vulnerability
  block of [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-015 and the signature gate of
  [signatures.md](../signatures.md) R-SIG-064) and serves nothing they hold back, with their answer, before a byte of the package is
  read (Q-NUGET-136).
- Emitted URLs: `iconUrl` and `licenseUrl` in registration and search point at these endpoints when
  the `.nuspec` names the file (an `icon`, a `license` of type `file`) and the verdict says it is within its limits, in place of the
  legacy addresses the `.nuspec` may carry. An icon outside them, and one of a version without a verdict, keeps the legacy address; a
  licence file outside them, or of a version without a verdict, is linked at the version's page in Quader,
  `<web interface>/ui/projects/<project>/packages/nuget/<lower id>@<lower version>`; beside no licence file `licenseUrl` is the
  package's, never NuGet's deprecation notice
  ([Q-NUGET-199](#q-nuget-199--the-registration-and-the-search-link-a-licence-file-quader-does-not-serve-at-the-versions-page)). The
  service index of every class lists `ReadmeUriTemplate/6.13.0` with the `readme` template. Clients probe that template for every
  package they show, so the 404 path MUST be answered from PostgreSQL without touching object storage: what the `.nuspec` names is
  read from `nuget_version.metadata` in one statement (`NuGetEmbeddedNames`), and a version that names none of the asked file is a 404
  before the object store is asked.
- Remote repositories serve the embedded files of the packages their cache holds, read out of the cached `.nupkg` like a local one's;
  a version the cache does not hold is a 404, no fetch is started for an embedded file, and `iconUrl` values of the upstream's
  documents stay as they are. A client's package manager therefore shows no README for a version nobody downloaded through the remote; the
  tab **Upstream** of the remote reads one through ([remote-curation.md](../remote-curation.md) R-CUR-028). Virtual repositories ask their
  members in resolution order for the version's `.nupkg` and answer with the first member that holds it, a remote member from its cache
  ([Q-NUGET-137](#q-nuget-137--a-remote-serves-the-embedded-files-of-the-packages-its-cache-holds-and-a-virtual-repository-those-of-its-first-member-that-holds-the-package)).
- Package-derived content carries the headers of the [Security notes](#security-notes).

Acceptance criteria:

- A package packed with `<PackageIcon>icon.png</PackageIcon>` and
  `<PackageReadmeFile>README.md</PackageReadmeFile>` shows its icon and README in the Visual
  Studio 2022 package manager when installed from `nuget-local` (manual check, recorded per
  release; not recorded yet, H-1682).
- Unit and kit (`internal/formats/nuget`, milliseconds, bytes): the icon, the license and the README of a pushed package with their
  media types and headers, `HEAD`, a `304`; a 404 for a version that embeds none without a read of the object store; a file outside
  the limits; the refusal of a check of the `.nupkg`; the links in registration, search and service index; a remote's cached and
  uncached version; the walk of a virtual repository; the README by the wiki of a local and a remote repository and of each member (`TestR_NUGET_024_*` in
  [embedded_test.go](../../../internal/formats/nuget/embedded_test.go)); the verdict of the reading (a PNG, a JPEG, a GIF, a PNG of
  1 MiB and one a byte over, a license that is no UTF-8 text, `TestR_NUGET_024_TheReadingOfAPackageChecksTheLimitsOfItsEmbeddedFiles`)
  and the links of the registration and the search with and without it (`TestR_NUGET_024_TheCatalogEntryLinksAnEmbeddedFileOnlyWithinItsLimits`,
  `TestR_NUGET_024_AResultLinksAnEmbeddedFileOnlyWithinItsLimits`); the licence's address by the rows of Q-NUGET-199's table
  (`TestR_NUGET_024_TheCatalogEntryNeverLinksNuGetsDeprecationNotice`, `TestR_NUGET_024_AResultNeverLinksNuGetsDeprecationNotice`) and
  the version's page through the host (`TestR_NUGET_024_TheDocumentsLinkAnUnservedLicenceFileAtTheVersionsPage`); the kit's content cases `embedded icon`, `embedded license`
  and `embedded readme`; the configured limits and a failing object store (`TestR_NUGET_024_AStoredPackageIsOpenedWithinTheConfiguredLimits`,
  `TestR_NUGET_024_AFailingObjectStoreIsNoMissingFile` of `internal/formatdata/nuget`). Integration (`nuget`, about a second each): the three files through the PostgreSQL store and the object store,
  local and through a virtual repository (`TestR_NUGET_024_TheEmbeddedFilesThroughTheDataPort`); an icon above 1 MiB not linked by the
  registration and the search after its push (`TestR_NUGET_024_AnIconOutsideItsLimitsIsNotLinked`).
- `curl -I <feed>/flatcontainer/acme.widgets/1.5.0/readme` returns `text/markdown` with
  `Content-Security-Policy: sandbox; default-src 'none'` and
  `Cross-Origin-Resource-Policy: same-site`; for a package without README it returns 404.
- With the artifacts `public` and the wiki `internal`, the same request without a credential returns 401, and with an
  internal user's token 200.

### R-NUGET-025 · Metadata reindex
Priority: **P1** · Covers: PKG-NUGET-007, API-040, FMT-012

The operation `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/reindex` is owned by
[repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-016: 202 with a job reference,
one run per repository, 409 `reindex_running`, permission system administrator or `manage`). For
NuGet repositories the plug-in's job `nuget-reindex` (queue `index`, `coalesce` on R-REPO-016's key `index:<repository id>`) does,
on a local repository, two parts in this order:

1. **The re-parse.** Its purpose is a fix of the package reader: the rows a push wrote under the old reader are written as the new
   one reads them. (Before the first stable release no row of an older release is repaired; a reindex is not a data migration path.)
   It reads every live version's `.nupkg` again with the reader of a push (R-NUGET-005 steps 1 to 4: the archive's end record,
   central directory and `.nuspec`, by ranged reads from object storage, never a spool of the whole package), within the replica's
   `nuget.archive` bounds, and compares what it read with the row. Where they differ it rewrites `declared_id`, `original_version`,
   `sort_key`, `is_prerelease`, `is_semver2`, `package_types`, `metadata` (the `.nuspec`'s members, the file list's `contents` and the
   embedded files' `embeddedWithinLimits`),
   `search_doc` and `search_fields` of `nuget_version`, and the dependency and runtime rows the metadata gives (R-API-086, R-VULN-038).
   It keeps the listing state, the publish time, the origin, the download counts and the deprecation member of R-NUGET-036 (the one
   the row holds when the rewrite commits). A package whose ID or version no longer reads as the row's, or that the reader refuses
   today, is left as stored and counted; an object store that fails while a package is read is neither, the step fails and the queue
   retries it. It works in steps of 50 versions by version id: the packages are read outside a transaction,
   the rewrites of a step and the raise of `packages.rev_seq` (R-ARCH-009) of every package it changed are one transaction, so no
   rendition cached under the old value is served again (R-ARCH-012); the step also attaches the early-eviction signal of a raised
   package (Q-ARCH-259). It never changes stored bytes.
2. **The symbol packages.** In steps of 100 symbol packages in the order of their items, one transaction each, it clears `index_error` and
   `indexed_at` of every package that ended with an error, sets its `pending_since` to now, and enqueues the `nuget-symbol-index` job
   (R-NUGET-021) of it and of every package that waits. It does not index symbols itself, so a reindex and symbol indexing never
   wait for each other.

The job runs on the `worker` role ([architecture.md](../architecture.md) R-ARCH-016), never on a `web` replica. It checkpoints after
every step the last version id of each part with its counts; a job released at a drain keeps `attempt` unchanged
([ha-and-helm.md](../ha-and-helm.md) R-HA-011) and resumes after the checkpoint on another replica. Its progress counts the packages
read of the live versions counted when the attempt starts (unit `packages`); it records `read`, `rewritten`, `refused` (the
re-parse), `cleared` and `queued` (the symbol packages) as its result. The endpoint answers `422 not_applicable` for a remote and a
virtual repository (R-REPO-016).

The screen: the repository's settings of a local NuGet repository have the section **Package metadata** for whoever may manage the
repository (R-UI-087), with **Read all packages again** behind a confirmation. The section reads the repository's newest reindex
(`GET …/reindex`, R-REPO-016) and reads it again while it is seen, every few seconds while the job waits or runs and every half minute
while none does ([api-and-ui.md](../api-and-ui.md) R-UI-213): a reindex started in another session, through the API or by another
administrator shows its progress in place without a reload, and one seen running stays shown with its result when it ends; a request
that meets a reindex already queued or running follows that one
([Q-NUGET-183](#q-nuget-183--the-reindex-section-reads-the-repositorys-newest-reindex-by-itself)). The section reads it once as the page
opens, also while it is closed; closed, it reads again only while a reindex waits or runs, and its heading then says "Reading the packages
again"; it reads at once when it is opened
([Q-NUGET-184](#q-nuget-184--a-closed-package-metadata-section-says-in-its-heading-that-a-reindex-runs)). Left out by
[Q-NUGET-182](#q-nuget-182--the-reindex-re-parses-a-local-repositorys-stored-packages-with-the-reader-of-a-push): the re-parse of a
remote's cached packages (H-2891) and rows for `.nupkg` items without one, which no path stores.

Acceptance criteria:

- A symbol package that ended with `index_error` is served by its key after a reindex of its repository and a worker's run
  (`TestR_NUGET_025_AReindexAndTheTaskDescribeBringSymbolPackagesToTheirIndexing`).
- The re-parse names exactly the columns a stored row holds differently from its package, leaves out the deprecation and the key
  order of the jsonb, and refuses a package that reads as another version or that the reader refuses
  (`TestR_NUGET_025_TheReparseRewritesWhatTheReaderReadsDifferently`).
- An object store that fails at any read of a package is the step's failure: no package counts as refused and no row is rewritten for it
  (`TestR_NUGET_025_AFailingObjectStoreIsNoRefusedPackage`).
- After changing `metadata`, `declared_id` and `search_doc` of a stored version in the database, the reindex restores them: the
  registration (cached before), the search and the version list serve what the package says, the deprecation stays and the revision
  rose (`TestR_NUGET_025_AReindexServesWhatTheStoredPackageSays`). The same test reads `GET …/reindex`: `null` before the first
  reindex, the queued job without `triggeredBy` to a holder of `manage` who did not start it, with it to the administrator who did, 403
  to a reader, and the succeeded job with its result.
- A reindex another administrator starts shows in the section by its own read, with its progress, and with its outcome when it ends
  (`package-reindex.spec.ts`, "a reindex started elsewhere shows by itself").
- Killing the replica that runs the job resumes it elsewhere without reprocessing finished IDs.
- `kubectl drain` of the node that runs the job: the job is `queued` again before its pod exits,
  with `attempt` unchanged, and another `worker` finishes it from its checkpoint.

### R-NUGET-026 · Client compatibility and client setup instructions
Priority: **MVP** · Covers: PKG-NUGET-033, PKG-NUGET-034, PKG-NUGET-035, PKG-NUGET-036, UI-025

Supported clients: the .NET SDK 8.0, 9.0 and 10.0 (`dotnet`), nuget.exe 6.8 and later, Visual
Studio 2022 17.8 and later. Older NuGet clients down to 4.3 work without the pre-authentication of
R-NUGET-001 (each resource first draws a 401); clients older than 4.3 are not supported. The
acceptance suite (R-NUGET-027) pins the tested versions.

The client setup instructions in the UI (rendering owned by [api-and-ui.md](../api-and-ui.md))
use the `index.json` URL for the .NET CLI, nuget.exe and Visual Studio, never a v2 address; PowerShell and the Chocolatey CLI, which
read v2, get `<v2feed>` (R-NUGET-048). Per repository they show:

```shell
# .NET CLI; on Linux and macOS the password must be stored in clear text
dotnet nuget add source https://quader.example.com/api/nuget/web/nuget-all/v3/index.json \
  --name quader --username quader --password "$QUADER_TOKEN" --store-password-in-clear-text
dotnet restore
dotnet nuget push bin/Release/Acme.Widgets.1.2.3.nupkg --source https://quader.example.com/api/nuget/web/nuget-local/v3/index.json --api-key "$QUADER_TOKEN"

# nuget.exe
nuget sources add -Name quader -Source https://quader.example.com/api/nuget/web/nuget-all/v3/index.json -Username quader -Password %QUADER_TOKEN%
nuget push Acme.Widgets.1.2.3.nupkg -Source https://quader.example.com/api/nuget/web/nuget-local/v3/index.json -ApiKey %QUADER_TOKEN%
```

Which snippets exist, as built (Q-NUGET-49): per client a configure, an install and, for the two command line clients, a
publish template; the snippets of the UI and of the guide are these templates rendered for a repository. The credential
parts (`--username … --password …`, `-Username … -Password …`, the `packageSourceCredentials` block) are written only for a
repository that is not anonymously readable, in the token spelling of the template's language: `%QUADER_TOKEN%` in a
`nuget.config` and in cmd, `${QUADER_TOKEN}` in a POSIX shell, `$env:QUADER_TOKEN` in PowerShell. The user name is the fixed
`quader` (the server accepts any, R-NUGET-012). The `dotnet` snippets exist for a POSIX shell and for PowerShell, the
`nuget.exe` snippets for cmd and PowerShell, and all three clients get the `nuget.config` below as a file; Visual Studio gets
the `nuget.config` and the `PackageReference` of a project (`<PackageReference Include="Acme.Widgets" Version="1.2.3" />`),
its Package Manager console and Central Package Management (R-NUGET-037). A publish snippet names the repository the reader chose and carries the token
as the API key. `dotnet add package <id> --version <version>` and `nuget install <id> -Version <version> -Source quader` are
the first install snippets of their clients, and R-NUGET-037 adds the further forms and those of a tool, a template and an SDK; `nuget sources add` leaves the clear-text switch out because nuget.exe on Windows encrypts the password
and the guide says that Mono, Linux and macOS need `-StorePasswordInClearText`. PowerShell and the Chocolatey CLI have the snippets of
R-NUGET-048.

`nuget.config` for a repository checkout (values # example; `%QUADER_TOKEN%` is expanded from the
environment on every platform):

```xml
<?xml version="1.0" encoding="utf-8"?>
<configuration>
  <packageSources>
    <clear />
    <add key="quader" value="https://quader.example.com/api/nuget/web/nuget-all/v3/index.json" protocolVersion="3" />
  </packageSources>
  <packageSourceCredentials>
    <quader>
      <add key="Username" value="quader" />
      <add key="ClearTextPassword" value="%QUADER_TOKEN%" />
    </quader>
  </packageSourceCredentials>
</configuration>
```

(`packageSourceCredentials` is written for a repository that needs a credential; for an anonymously readable one the file ends
after `packageSources`.)

- The instructions recommend one source, the virtual repository, with `<clear />`, so clients do
  not also query nuget.org directly. Where several sources are unavoidable they show NuGet's
  `packageSourceMapping` for the organization's ID prefixes.
- Visual Studio: Tools → NuGet Package Manager → Package Manager Settings → Package Sources, a
  name and the `index.json` URL. Symbol location (P1): Tools → Options → Debugging → Symbols,
  `<feed>/symbols/`.
- GitLab CI: the reference pipeline of [ci-federation.md](../ci-federation.md) (R-CI-028)
  obtains `QUADER_TOKEN` through the OIDC exchange and runs the push and restore lines above.
- The `nuget.config` elements Quader relies on: `protocolVersion="3"` when the URL does not end in
  `.json`, credentials per source, `<clear />`, package source mapping, and from NuGet 7.6 the
  `NUGET_API_KEY` environment variable as an alternative to the API key option
  ([symbol packages](https://learn.microsoft.com/en-us/nuget/create-packages/symbol-packages-snupkg)).
- **The guide of NuGet** ([api-and-ui.md](../api-and-ui.md) R-UI-049, R-UI-019; owner 2026-10-31, Q-UI-83) ships
  with the format in M3: the format's `Guide()` covers local, remote and virtual repositories for the .NET CLI,
  nuget.exe and Visual Studio, with `nuget.config` as the configuration all three read. It explains, true to this
  page as built: push and the identical-bytes retry (R-NUGET-006, R-NUGET-032), unlist, relist and delete
  (R-NUGET-007), the token as password and as API key (R-NUGET-012), `<clear />` and package source mapping against
  dependency confusion together with namespace claims and the shadowing check, what a remote and a virtual repository
  serve, `NU1102` for a version hidden on a customer endpoint (R-NUGET-034), `packages.lock.json`, and the troubleshooting
  table of NuGet's answers. Its configure and install sections attach the snippets of this requirement, and kit check 8
  fails the format without the guide ([architecture.md](../architecture.md) R-ARCH-010). The guides area and the
  repository screen show it without a new screen.
  As built (Q-NUGET-50): the sections are `what` (one per class), `configure`, `authenticate`, `install`, `publish`,
  `maintain`, `lockfiles`, `endpoint` and `troubleshooting`; `publish` and `maintain` are written for the two command
  line clients only, `Guide()` returns the sections of the classes the descriptor lists, and the sections of the other
  classes are in the code from the start and appear with their class. The troubleshooting table names a code of the
  problem catalog under its status in every row. The version hidden on a customer endpoint, `NU1102`, and the
  `NU1101` of an ID that is not exposed at all are in the section `endpoint`.

Acceptance criteria:

- NuGet passes kit check 8 with its guide, and the page Set up client of `nuget-all` shows the configure snippet of each
  client above the guide (R-UI-120).
- Each snippet of the UI, with placeholders filled, runs unmodified in the acceptance suite.
- The `nuget.config` above, with `QUADER_TOKEN` set, restores a project on Linux (dotnet 10 SDK)
  and on Windows (nuget.exe and dotnet).

### R-NUGET-027 · Acceptance test suite
Priority: **MVP** · Covers: quader-only

The NuGet acceptance suite runs the client commands of this page against a running Quader in the
production shape: the local profile of [ha-and-helm.md](../ha-and-helm.md) R-HA-051, deployed by
the Helm chart.
- two `web` and two `worker` replicas on different nodes;
- PostgreSQL with a standby;
- Valkey with Sentinel, in the reference topology of R-HA-056;
- S3-compatible storage.

| Runner | Client | Scope |
|---|---|---|
| Linux | .NET 10 SDK, version pinned in the harness | every MVP criterion of this page |
| Linux, `scatter` profile ([architecture.md](../architecture.md) R-ARCH-032) | .NET 10 SDK | R-NUGET-030, on every change that touches the NuGet plug-in |
| Linux, Valkey stopped | .NET 10 SDK | R-NUGET-031, full run of Test and Release on the commit that closes the phase |
| Linux, pooler overlay (`POOLER=1`, R-HA-051: transaction-mode pooler) | .NET 10 SDK | every MVP criterion, in the same full run, so no NuGet path depends on session state ([architecture.md](../architecture.md) R-ARCH-019) |
| Windows | nuget.exe, version pinned in the harness, and .NET 10 SDK | push, install, delete, search, `nuget.config` with credentials |
| Linux, full run of Test and Release on the commit that closes the phase | .NET 10 SDK, nuget.exe on Mono | remote, search and virtual criteria against nuget.org, read-only (`TestNuGetClosingPublic`, Q-NUGET-91); the symbol criterion against its symbol server is a measurement of R-NUGET-022, written down there, not a test of this run |
| Manual, per release | Visual Studio 2022 | criteria marked manual |

- The NuGet loads of the node-drain test ([ha-and-helm.md](../ha-and-helm.md) R-HA-059) and the
  NuGet packages of the backup suite ([backup-and-restore.md](../backup-and-restore.md) R-BAK-029)
  come from this suite's fixtures. The drain load runs, in parallel: pushes of packages with symbol
  packages; restores through `nuget-all` of local packages and of remote packages not yet cached,
  from a stub upstream that delays every response by 2 s; search walks; and, from P1, symbol
  requests. Every `dotnet` command of it exits 0 while a node of each role is drained.
- Upstream behavior in CI comes from a counting stub v3 server ([test/nugetstub](../../../test/nugetstub)),
  so CI does not depend on the public internet. It generates a deterministic package set in code
  instead of replaying recorded nuget.org responses (Q-NUGET-26): a service index whose resources
  are spread over two hosts, the flat container, a plain and a gzip registration hive, one package
  with 200 versions in registration pages that are not inlined, search, and counters per host and
  path. Failure modes (down, a 2 s delay of every response, a package gone, a `packageHash` the
  bytes do not match, another package's bytes at a URL) are switched per test. Unlisted versions
  come from its `unlist` switch. Deprecations and vulnerabilities, which the generated set does not
  carry, join with R-NUGET-015 and R-NUGET-023 (P1) when those are built.
- Fixture packages are generated by `dotnet pack` from small projects in the test tree, plus
  hand-built archives for the malformed cases of R-NUGET-005.
- The golden vectors of R-NUGET-003 run in the unit test tier.

Acceptance criteria: the suite is green in CI for every change that touches the NuGet plug-in or
the shared request path, and the full run of Test and Release on the commit that closes the phase is green.

Not verified: the rows Windows and Manual, per release (the Visual Studio 2022 checks of R-NUGET-009 and R-NUGET-018); no run
executes them ([Q-NUGET-72](#q-nuget-72--the-windows-row-of-e31-and-the-visual-studio-checklist-run-in-the-owner-walkthrough-not-on-a-ci-runner)).
nuget.exe runs on Mono on Linux (`TestNuGetExe`).

### R-NUGET-028 · Audit events and metrics for NuGet
Priority: **MVP** · Covers: quader-only

Event catalog, schema and metric conventions are owned by
[operations-and-observability.md](../operations-and-observability.md) (INV-16). NuGet emits:

| Operation | Audit event |
|---|---|
| Push accepted | `package.published`, and `artifact.deployed` for the `.nupkg` and for the generated `.nuspec` (the item store records one event per stored file, Q-NUGET-36) |
| Push of the identical bytes of a stored version (R-NUGET-006) | none; counted in `quader_nuget_push_replayed_total` |
| Symbol push accepted | `artifact.deployed` for the `.snupkg` |
| Unlist, relist | `package.metadata_changed` with `change` = `unlist` or `relist` |
| Hard delete | `package.deleted` and `artifact.deleted` |
| Reindex started | none of its own: the request is recorded as the job, whose creator is the caller (R-REPO-016) |
| Refused push, delete or relist | the authentication or `authz.denied` events of the owning pages |

- Handler names for the HTTP metrics: `nuget.index`, `nuget.flatcontainer`, `nuget.registration`,
  `nuget.search`, `nuget.autocomplete`, `nuget.push`, `nuget.delete`, `nuget.relist`,
  `nuget.symbolpush`, `nuget.symbols`, `nuget.vulnerabilities`, `nuget.v2`. A resource with several operations
  names its routes by the handler name and, after a dot, the operation: `nuget.flatcontainer.index`,
  `nuget.flatcontainer.nupkg`, `nuget.flatcontainer.nuspec`, `nuget.flatcontainer.embedded`,
  `nuget.registration.index`, `nuget.registration.page`, `nuget.registration.leaf`; the v2 feed's routes are `nuget.v2.service`,
  `nuget.v2.metadata`, `nuget.v2.entry`, `nuget.v2.findpackagesbyid`, `nuget.v2.search`, `nuget.v2.packages`, `nuget.v2.download`,
  `nuget.v2.push` and `nuget.v2.delete` (R-NUGET-040). The route name
  is the handler label of the request log and of `quader_http_requests_total` (Q-NUGET-30).
- Format metrics (# example names; a repository label's value is the qualified name `<projectKey>/<repoKey>`):
  `quader_nuget_virtual_member_skipped_total{repo,reason}`,
  `quader_nuget_remote_unparseable_packages_total{repo}` (the label is `repo`, as for the replay counter),
  `quader_nuget_search_forward_failures_total{repository}`,
  `quader_nuget_search_withheld_total{repository}` (R-NUGET-016),
  `quader_nuget_push_replayed_total{repo}` (R-NUGET-006; `repo` is the repository label R-OPS-007 allows),
  `quader_nuget_symbol_index_failures_total{repo,reason}` (packages that ended with `index_error`, R-NUGET-021) and the gauge
  `quader_nuget_symbol_index_lag_seconds{repo}`: per local repository the age of the oldest symbol package that waits for its
  indexing (no `indexed_at`), measured from its `pending_since`, 0 when none waits. A package that ended with `index_error` does not
  wait and is counted by the failures counter. The gauge is read from PostgreSQL once per `metrics.db_gauge_interval` on every replica
  with the main pool; aggregate it with `max`
  ([Q-NUGET-181](#q-nuget-181--a-reindex-and-the-task-describe-bring-a-symbol-package-to-its-indexing-and-the-lag-counts-from-pending_since)).
  The forwarded-search cache reports through the core's `quader_cache_requests_total{cache="proxy_query_results"}`.
- `package.published` and `package.deleted` of local NuGet repositories go to the revocation
  journal of [ha-and-helm.md](../ha-and-helm.md) R-HA-054, with the entry of R-NUGET-033. Both
  event types are shared with npm, which journals neither ([formats/npm.md](npm.md) Q-NPM-12), and
  the registry flag of R-OPS-014 is per event type. The flag on these two types therefore means
  "journaled when the producer supplies an entry": the NuGet plug-in supplies one for local
  repositories, npm supplies none, and no outbox row is written without an entry (cross-page,
  R-OPS-014, R-OPS-015).

Acceptance criteria:

- After a push, an unlist and a refused push, the audit API returns the events of the table with
  the right actors and outcomes.
- The handler names appear in `quader_http_requests_total` after one restore through `nuget-all`.

### R-NUGET-029 · Upstream package digests from catalog leaves
Priority: **P1** · Covers: RMT-022

nuget.org's registration entries point (through `catalogEntry.@id` in the stored upstream
document) at catalog leaves that carry `packageHash` and `packageHashAlgorithm` for the package
([catalog](https://learn.microsoft.com/en-us/nuget/api/catalog-resource)).

- On a cache miss for a `.nupkg`, the plug-in fetches that leaf when its host is the upstream
  origin or in `remote.extraHosts`, and supplies the decoded hash (SHA-512) as the announced digest to
  R-REPO-041. The leaf is cached as an immutable artifact under
  `{lower_id}/{lower_version}/.catalog-leaf.json`.
- An upstream without catalog leaves, or a leaf without hash, supplies no digest; the policy of
  R-REPO-041 decides (`verify-if-available` accepts, `require` refuses with 502
  `upstream_digest_missing`). With this requirement in place,
  `remote.integrity.checksumPolicy: require` is allowed on NuGet remotes.
- The leaf hash of one re-signed package matches the bytes nuget.org serves (Q-NUGET-258, [V-live 2026-12-19]); the full run of Test and
  Release on the commit that closes the phase settles it for 50 before the requirement ships.

Acceptance criteria:

- A stub upstream serving a `.nupkg` whose bytes differ from its leaf's `packageHash`: `dotnet
  restore` fails, no item exists afterwards, and the integrity failure counter of R-REPO-041
  increments.
- In the full run of Test and Release on the commit that closes the phase, restoring 50 popular nuget.org packages through a remote with
  `remote.integrity.checksumPolicy: require` succeeds.

### R-NUGET-030 · NuGet on interchangeable replicas (INV-18)
Priority: **MVP** · Covers: quader-only

The Kubernetes Service spreads NuGet requests over the `web` replicas at random and without session
affinity (INV-12, [architecture.md](../architecture.md) R-ARCH-032). A restore, a push or a
debugging session is a series of independent requests. Any of them may reach any replica, including,
during a rolling upgrade, a replica of the previous release. The NuGet plug-in keeps no state between
requests on a replica:

| Flow | Consecutive requests | Where the state between them lives |
|---|---|---|
| Push, then symbol push | `PUT <feed>/package`, then `PUT <feed>/symbolpackage`, sent only after the first succeeded (R-NUGET-032) | The committed version rows; the symbol push looks the `.nupkg` up in PostgreSQL (R-NUGET-020) |
| Push, unlist, relist or delete, then restore or search | the write, then version list, registration documents or search | The committed rows and `packages.rev_seq`, which every metadata request reads (R-ARCH-012); search runs in SQL per request (R-NUGET-010) |
| The same through a virtual repository | the write through `nuget-all`, then reads through `nuget-all` | As above, plus the merged cache's `rev_seq` check of every local member (R-ARCH-015) |
| First push of an ID with `local.autoClaim` | the push, then reads of that ID through a virtual repository | The claim row, which other replicas apply from the change log within the bound of R-ARCH-018. The pushed version itself is visible at once. |
| Registration paging | the index, then page URLs | The page bounds in the URL; a page is answered from rows at request time (R-NUGET-009) |
| Search and autocomplete paging | one request per page, `skip` and `take` | None. Every page is computed again: from SQL with `lower_id` as tie-breaker (R-NUGET-010), from the upstream (R-NUGET-016), or as a fresh merge window (R-NUGET-018). |
| Removal, then a push of the same version | the delete or move, then the push | The `nuget_tombstone` row, checked under the `packages` row lock (R-NUGET-006) |
| Concurrent misses of one remote document | parallel requests on several replicas | The cache entry in PostgreSQL; the Valkey flight lock only saves upstream requests (R-NUGET-015, R-NUGET-031) |
| Credential challenge | `401`, then the same request with credentials | None; the credential travels with every request (R-NUGET-012) |
| Debugger symbol probes (P1) | one request per module and key | The `nuget_symbol_file` rows (R-NUGET-021) |
| Reindex and symbol indexing (P1) | jobs | The job row and its `checkpoint`, or `indexed_at` (R-NUGET-025, R-NUGET-021) |

- `X-NuGet-Session-Id` is only logged (R-NUGET-002), and nothing is keyed on it.
- The plug-in adds one kind of per-replica state to the table of R-ARCH-032: the forwarded search
  results (R-NUGET-016, Q-NUGET-8), kept in the engine's registered cache `proxy_query_results`
  (Q-NUGET-16). It declares no package-level mutable variable. Every other cache it uses is a
  registered core cache keyed by `rev_seq`, a stored digest or an epoch.
- **Same answer on every replica.** A rendered NuGet document (service index, version list,
  registration index, page and leaf) or search response is a function of these inputs only:
  - PostgreSQL rows and stored upstream documents;
  - the base URL and the hive;
  - the content coding;
  - the Quader release.

  Nothing replica-specific enters the body: no replica name, no clock reading other than stored
  timestamps, no map iteration order (objects are written with a fixed key order). Replicas of one
  release therefore return byte-identical bodies with equal ETags. Replicas of two releases return
  equal weak ETags for documents built from the same inputs (Q-NUGET-9).
- A push uses the spool of the replica that received it, for that one request (R-HA-035, INV-13).
  NuGet has no multi-request upload: a package or a symbol package travels whole in one `PUT`, and
  the `multipart/form-data` envelope is parsed while it streams (R-NUGET-006, R-NUGET-020).

Acceptance criteria, in the `scatter` profile of R-ARCH-032 (three `web` replicas, every request to
the next replica in turn, upstream keep-alive off):
- 50 iterations of `dotnet nuget push` of a `.nupkg` with its `.snupkg`, each followed at once by
  `dotnet restore --no-http-cache` through `nuget-all`, all succeed, with Valkey running and again
  with Valkey stopped.
- A `curl` walk of the search of `nuget-local` with `take=25`, continued until `data` is empty,
  returns every package exactly once and the same `totalHits` on every page. The same walk on
  `nuget-all` returns no package twice.
- For a fixture package with 130 versions, the SemVer 2 registration index and its three pages,
  fetched in sequence, contain each version once.
- These documents are fetched once from each replica: the service index, a version list, the
  index, a page and a leaf of each of the three registration hives (with and without
  `Accept-Encoding: gzip`), and one search page. Each document has the same body SHA-256 and the same
  `ETag` on all three replicas.

### R-NUGET-031 · Valkey unavailable or emptied
Priority: **MVP** · Covers: quader-only

NuGet keeps nothing of its own in Valkey. It reads no document, search result, symbol file or
authorization result from it ([architecture.md](../architecture.md) R-ARCH-030, Q-ARCH-16). It uses
core mechanisms that Valkey speeds up, and each degrades as R-ARCH-030 states. A NuGet request
never fails because Valkey failed (R-ARCH-031).

| Mechanism NuGet uses | With Valkey | Valkey unavailable | Valkey lost its data (failover, flush, restart) |
|---|---|---|---|
| Collapsing remote misses and conditional refreshes: upstream service index, version lists, registrations, `.nupkg`, symbol files, vulnerability documents (R-NUGET-015) | One upstream request per document and flight, across all replicas | At most one per document and flight per `web` replica. An unchanged document costs up to one 304 per period per replica (Q-NUGET-2). | A flight in progress may be fetched twice; content addressing makes the duplicate harmless (R-ARCH-033) |
| Negative cache: unknown IDs' version lists, missing packages, symbol misses (R-NUGET-015, R-NUGET-022) | One upstream request per missing path per not-found period | The per-replica L1 only: up to one upstream request per missing path, period and replica | The next request for each path asks the upstream once |
| Early eviction of merged documents after a remote refresh (R-NUGET-017) | Within milliseconds | Merged entries expire with the remote entries they were built from (R-REPO-020). Local members stay exact through `rev_seq`. | As unavailable |
| Claims, pin rules, patterns and repository settings that routing and the withheld-query rule read (R-NUGET-016, R-NUGET-017) | Applied within milliseconds | Applied within the change-log bound of R-ARCH-018 | Unaffected |
| Rate limits that apply to NuGet requests, such as the failed-credential throttle ([identity-and-authentication.md](../identity-and-authentication.md) R-AUTH-038, R-ARCH-034) | Cluster-wide | Per-replica shares | The counters restart |

- **Gone IDs are not Valkey state.** The `upstream_gone` mark of a version list is a PostgreSQL row
  (R-REPO-029). A flushed or failed-over Valkey costs at most one upstream request for the version
  list, which answers 404 again; what the cache holds is served either way.
- Push, symbol push, unlist, relist and delete use Valkey only for best-effort signals after their
  commit, and behave the same without it.

Acceptance criteria:
- With Valkey stopped for the whole run, the MVP criteria of this page pass, and every replica stays
  ready with `"degraded":["valkey"]`.
- With Valkey stopped, 50 concurrent restores of one uncached package, 25 per replica on two
  replicas, cause at most two upstream `.nupkg` requests. An unchanged version list costs at most one
  conditional request per replica per 300 s.
- `valkey-cli FLUSHALL` during the NuGet loads of the drain test of
  [ha-and-helm.md](../ha-and-helm.md) R-HA-059 makes no `dotnet` command fail. Neither does a
  Sentinel failover forced with `SENTINEL FAILOVER quader` during those loads; afterwards
  `quader_flight_lock_bypass_total` stops rising within `valkey.sentinel.refresh_interval`, so the
  replicas collapse across replicas again on the new primary.
- After `FLUSHALL`, the `.nupkg` of `Acme.Gone` from R-NUGET-015's criterion still answers 404
  through `nuget-org`. The stub records no `.nupkg` request and at most one version-list request per
  replica.

### R-NUGET-032 · Pushes and deletes across drains, restarts and client retries
Priority: **MVP** · Covers: quader-only

How the NuGet clients send writes. Read on 2026-10-28 in the NuGet.Client sources on the `dev`
branch
([`PackageUpdateResource.cs`](https://github.com/NuGet/NuGet.Client/blob/dev/src/NuGet.Core/NuGet.Protocol/Resources/PackageUpdateResource.cs),
[`HttpRetryHandler.cs`](https://github.com/NuGet/NuGet.Client/blob/dev/src/NuGet.Core/NuGet.Protocol/HttpSource/HttpRetryHandler.cs),
[`HttpRetryHandlerRequest.cs`](https://github.com/NuGet/NuGet.Client/blob/dev/src/NuGet.Core/NuGet.Protocol/HttpSource/HttpRetryHandlerRequest.cs),
[`EnhancedHttpRetryHelper.cs`](https://github.com/NuGet/NuGet.Client/blob/dev/src/NuGet.Core/NuGet.Protocol/EnhancedHttpRetryHelper.cs),
[`TimeoutUtility.cs`](https://github.com/NuGet/NuGet.Client/blob/dev/src/NuGet.Core/NuGet.Protocol/Utility/TimeoutUtility.cs)):
- Package and symbol pushes are `PUT` requests with `Transfer-Encoding: chunked`, so they declare
  no `Content-Length`.
- A push to any host but the public gallery's symbol host, and a `DELETE`, are tried up to three
  times (`DefaultMaxTries = 3`, the first attempt included). Every attempt builds a new request
  from the file.
- A retry follows a 5xx status, a transport exception, and 408 or 429 unless `NUGET_RETRY_HTTP_429`
  is `false`.
- A `Retry-After` on any answer is waited for before the next attempt, capped at one hour by
  default (`NUGET_OBSERVE_RETRY_AFTER` switches the wait off).
- `--timeout` is one budget for the whole command: every package, every attempt and every wait.
  When it runs out, the command fails without a further attempt.
- The symbol package is pushed only after the package push has succeeded.
- A `DELETE` answered 404 fails the command.

Not verified: which released client versions carry exactly this code; the acceptance criteria below
run against the versions pinned in R-NUGET-027.

Quader's side:
- **Post-body work is bounded.** After the body of a push has arrived, the NuGet plug-in reads the
  central directory, every local header name, the `.nuspec` (at most `max_nuspec_bytes`) and, for a
  symbol package, the first bytes of each `.pdb`; it extracts no embedded file, which is read out of the
  stored package when a client asks for it (R-NUGET-024, Q-NUGET-135). None of it grows with the archive's uncompressed size, so a push
  stays within the bound P-11 that R-ARCH-024 step 5 relies on. Symbol indexing is a job
  (R-NUGET-021).
- **Spool.** A chunked push reserves spool budget in increments while it streams
  ([storage.md](../storage.md) R-STOR-004). It can therefore neither exceed the role's spool budget
  nor make the kubelet evict the pod for an overfull `emptyDir` (R-HA-035). A push that cannot
  reserve its next increment fails with 503 and `Retry-After` (at most 30 s, R-NUGET-002); the
  client waits that long and retries it, through the Service and so possibly on another replica.
- **Drain.** A push or symbol push that is running when its replica receives `SIGTERM` has until
  `server.shutdown_timeout` to complete ([architecture.md](../architecture.md) R-ARCH-024). If one is
  cut while its body still arrives, nothing is committed, and the client's next attempt reaches
  another replica through the Service. One whose body has arrived is not cut between its commit and
  its status line (R-ARCH-024 step 5).
- **Answer lost after the commit.** The answer to a committed push can still be lost: the process
  or node is lost, the network fails, or a commit overruns the shutdown margin. The client's next
  attempt then carries the same bytes and answers 201 without changing anything (R-NUGET-006,
  Q-NUGET-6). A symbol push behaves the same (R-NUGET-020).
- **Unlist, relist and delete are repeatable.** A repeated unlist answers 204 and a repeated relist
  200 (R-NUGET-007). A hard delete of a version that the repository has already tombstoned answers
  204, so a delete repeated after its first attempt committed does not fail.

Acceptance criteria:
- A fault-injection build drops the connection of a push after its commit and before its status
  line. `dotnet nuget push` with default settings exits 0. The repository holds one version row and
  one `package.published` event for it, and `quader_nuget_push_replayed_total` has risen by 1.
- `dotnet nuget push` of a 300 MiB package over a link limited to 10 MiB/s runs while the `web` pod
  receiving it is deleted. The command exits 0, and the version restores through another replica.
- With `packages.spool.sizeLimit: 3Gi` and `spool.headroom: 1GiB`, three concurrent pushes of 1 GiB
  packages: two `dotnet nuget push` commands exit 0. The third exits 0 or reports
  `503 (Service Unavailable)`, and in that case succeeds when run again. `kubectl get events` shows
  no eviction.
- With `deleteMode: delete`, `dotnet nuget delete` of the same version, run twice, exits 0 both
  times. A fault-injection build that drops the connection after the delete's commit makes the
  command exit 0 as well.

### R-NUGET-033 · NuGet data in backups and restores
Priority: **MVP** · Covers: quader-only

The backup format, its consistency and the restore procedure belong to
[backup-and-restore.md](../backup-and-restore.md) (INV-19). NuGet contributes the following.

- **Export classes** (R-BAK-004). `nuget_version`, `nuget_tombstone`, `nuget_symbol_package` and,
  from P1, `nuget_symbol_file` are `data`, and NuGet has no `transient` table. Tombstones must
  survive a restore, because they keep a deleted version number from returning (Q-NUGET-6). No
  NuGet table is part of a foreign-key cycle, so none needs a `CycleBreak`.
- **Blobs.** Every NuGet file is an item with a blob reference, so a backup holds all of them
  (R-BAK-006):
  - the `.nupkg` and the `.snupkg`;
  - the generated `.nuspec`, and from P1 the extracted PDBs and embedded files;
  - the cached files of remote repositories.

  After a restore, nothing NuGet serves has to be rebuilt; only the in-process caches of every
  replica start empty.
- **ETags after a restore.** The ETags of local documents contain `packages.rev_seq`, and that of
  the service index `repositories.serving_version` (R-NUGET-002). The restore raises both by 2^32
  (R-BAK-022). A client that cached a document from the old installation after the snapshot
  therefore gets 200, not 304. Remote documents take their ETags from stored upstream digests and
  need nothing.
- **Remote caches excluded** (`backup.exclude.remote_caches`, R-BAK-008). Emptying a NuGet remote's
  cache removes its `origin = 'cache'` rows and items through the storage hooks. It writes no
  tombstone, because tombstones belong to local repositories (R-NUGET-006). The upstream service
  index (`.nuget/index.json`) is fetched again on first use.
- **Versions changed after the snapshot** (Q-NUGET-10, [Q-NUGET-259](#q-nuget-259--nugets-files-follow-the-platforms-journal-and-its-own-events-decide-only-numbers-without-a-file)).
  A deletion, a move and a restore from the trash can are in the platform's journal of files
  ([storage.md](../storage.md) R-STOR-022, R-STOR-023), and what entered or left a local repository is in
  NuGet's own two events: `package.published` (a push, or a copy or move into it) and `package.deleted` (a
  deletion, or a move out of it). The replay that every restore runs (R-BAK-024) takes the entries newer
  than the snapshot:

```mermaid
flowchart LR
  E["an entry about<br/>ID and version"] --> H{"does the restored database<br/>hold the version, live or<br/>in the trash can?"}
  H -- yes --> F["the platform's entries, in their order:<br/>into the trash can, or back from it.<br/>NuGet's own entries change nothing"]
  H -- no --> N["NuGet's own entries, in any order:<br/>the number is reserved or refused.<br/>The platform's find no file"]
```

  A version the backup holds is therefore what it was at the source: a deleted one lies in the trash can
  and its number refuses every package, a restored one is served with its bytes, its listing and its
  symbols, also when the backup held it in the trash can. The storage hooks write and drop the tombstone
  as they did for the person (R-NUGET-006).

  An unlist, a relist, a deprecation and its clearing are in a third event, `package.metadata_changed`, whose entry is the one every
  format's mark has ([Q-HA-63450](../ha-and-helm.md#q-ha-63450--one-handler-repeats-the-marks-of-every-format)), with the deprecation as `mark`. The replay repeats them in the order of the acts on a live version with the
  entry's SHA-256, so listing and deprecation end as the last act on them left them; any other version is `subject unknown`, and no number
  is reserved or refused by it ([Q-NUGET-20170](#q-nuget-20170--a-restore-repeats-nugets-listing-and-deprecations-in-their-order)).

  The entry of the first two events is `{"repository": <id>, "id": <lower_id>, "version": <URL form>,
  "sha512": <hex of the .nupkg>}`:

| Journaled after the snapshot | State in the restored database | Replay outcome |
|---|---|---|
| Either | The version is stored with the journaled SHA-512 | Nothing (`already in effect`); its files follow the platform's entries |
| Either | The version is stored with other bytes | Nothing (`subject unknown`) |
| Either | A `removed` tombstone | Nothing (`already in effect`) |
| A version entered the repository | Neither version nor tombstone | A tombstone of kind `reserved` with the journaled SHA-512 is written (`applied`) |
| A version entered the repository | A `reserved` tombstone for the journaled SHA-512 | Nothing (`already in effect`) |
| A version entered the repository | A `reserved` tombstone for other bytes | The tombstone becomes `removed` (`applied`), so the number refuses every package; the replay prints a warning that names both SHA-512s (Q-NUGET-112) |
| A version was removed | Neither version nor tombstone | A `removed` tombstone with the journaled SHA-512 is written (`applied`) |
| A version was removed | A `reserved` tombstone | The tombstone becomes `removed` (`applied`), so the deleted bytes stay refused as they were before the restore; the replay prints the warning above when the removal names other bytes than the reservation (Q-NUGET-112) |
| Either | The repository is unknown | `subject unknown` |

  Entries are applied in the order of R-HA-054. A version published and then deleted after the
  snapshot therefore ends with a `removed` tombstone, as in the old installation; a `reserved`
  one would have admitted the deleted bytes again.

  The end state of a number that the restored database does not hold does not depend on that order,
  because the order comes from the entries' own times, which whoever writes an entry chooses (Q-NUGET-112). It ends `reserved` for a package only when that package's SHA-512
  is the only one that the restored reservation and the replayed additions name, and no replayed
  removal names the number; otherwise, where an entry or a tombstone names the number, it refuses
  every package (a number that nothing names stays free). In the old installation one number
  never holds two packages, so two SHA-512s for one number mean an entry that somebody else wrote,
  or a number that a restore without the journal let take other bytes (H-50). An entry with an
  earlier time therefore cannot take a number for other bytes than another entry names. Only signed entries
  are replayed (R-HA-054), so such an entry takes a holder of the key ring.

  A `reserved` tombstone refuses a push of other bytes with 409 `nuget_version_reserved` and admits
  the identical `.nupkg` (R-NUGET-006). A pipeline that rebuilds a lost version byte-identically
  therefore restores it. One example is .NET 11 and later with the original
  `DeterministicTimestamp` ([deterministic packages](https://learn.microsoft.com/en-us/nuget/create-packages/deterministic-packages)).
  Any other build has to take a new version number.

  Without the replay, nothing is reserved: a restore run with `--skip-revocation-journal`
  (R-BAK-024, for the disaster in which the source bucket and its journal are gone), an
  installation that ran with `backup.revocation_journal.enabled: false`, and entries not yet
  shipped when the old database stopped all leave lost version numbers free, and serve again what was
  deleted after the snapshot (H-50). What no entry says is as the snapshot has it (H-4725).

Acceptance criteria, run in the suite of [backup-and-restore.md](../backup-and-restore.md)
R-BAK-029:
- Backup B is taken. Afterwards `Acme.Widgets` 3.0.0 is pushed and `Acme.Widgets` 2.0.0 is
  hard-deleted, and B is restored. A push of a rebuilt 3.0.0 answers 409 `nuget_version_reserved`.
  A push of the original 3.0.0 file answers 201, and the version restores through `nuget-all`. 2.0.0
  is not served, a push of its own file answers 409 `nuget_version_deleted`, and it lies in the trash can.
- A restore after B shows each version of the backup as the source showed it at the end: deleted, restored
  from the trash can (also one B held there), unlisted, relisted, deprecated or its deprecation cleared, with its symbol package
  (`TestR_NUGET_033_APostRestoreShowsEveryVersionAsTheSourceDid`, integration, through
  `quader admin post-restore`).
- After B, `Acme.Widgets` 3.1.0 is pushed and then hard-deleted. After B is restored, a push of the
  original 3.1.0 file answers 409 `nuget_version_deleted`.
- The same restore run with `--skip-revocation-journal` prints, besides H-37's warning, that NuGet
  version numbers published after the snapshot are not reserved; a rebuilt 3.0.0 then answers 201.
- After B is restored, `dotnet package search Acme --source <restored nuget-all> --exact-match`
  lists the versions of B's snapshot without 2.0.0. A conditional request with an ETag that the old
  installation issued after B's snapshot answers 200.
- After a restore with `backup.exclude.remote_caches: true`, `nuget_tombstone` holds no row of a
  remote repository, and `dotnet restore` of `Newtonsoft.Json 13.0.3` through `nuget-org` fetches
  it from the stub upstream once.

Acceptance criterion run against PostgreSQL and the object store (the test above), because objects written by hand are
not planted on a cluster:
- After B, `Acme.Widgets` 3.2.0 is pushed, and a journal object written by hand names 3.2.0 with the
  SHA-512 of another package and a time between B's snapshot and the push. After B is restored and
  the journal replayed, a push of either package as 3.2.0 answers 409 `nuget_version_deleted`, and
  the output carries a warning that names both SHA-512s. The same holds when the hand-written
  object's time is later than the push's (unit, `TestR_NUGET_033_TheEndStateOfANumberDoesNotDependOnTheOrderOfItsEntries`).

## Mirror discovery

What a NuGet remote in mode `mirror` discovers and stores ([repositories-and-proxy.md](../repositories-and-proxy.md)
R-REPO-050 to R-REPO-052; tests name R-REPO-051). The engine, the bounds and the throttling are the core's; this section is
what the NuGet format contributes through the mirror interface of [architecture.md](../architecture.md) R-ARCH-008
(Q-ARCH-284).

- **What an upstream offers.** The upstream's service index (R-NUGET-014) may list
  [`Catalog/3.0.0`](https://learn.microsoft.com/en-us/nuget/api/catalog-resource): an append-only record of every package
  operation, indexed by time, with an index of pages, pages of items (`@type` `nuget:PackageDetails` or
  `nuget:PackageDelete`, `nuget:id`, `nuget:version`, `commitTimeStamp`) and leaves. Items of one commit share one
  `commitTimeStamp` and have no order among themselves; commits only ever get later. The documentation says that not every
  package source implements it; nuget.org does. The [search resource](https://learn.microsoft.com/en-us/nuget/api/search-query-service-resource)
  pages with `skip` and `take` (nuget.org limits `skip` to 3,000 and `take` to 1,000), returns no unlisted package and
  reports `totalHits`. The package content resource (`PackageBaseAddress/3.0.0`) lists the versions of one ID.
- **Methods** (Q-NUGET-95):
  - `feed`, offered when the service index lists `Catalog/3.0.0`: a full pass reads the catalog index and every page in
    `commitTimeStamp` order, an incremental pass the pages and items after the stored cursor (the catalog's own cursor
    algorithm). Each item gives an ID, checked against the patterns, the claims and the ID rule of R-NUGET-003; an ID is
    pending once per pass however many of its versions the pages list. A `nuget:PackageDelete` item makes the pass refresh
    that ID's version list and store nothing (an ID that a `nuget:PackageDetails` item names as well, in the same call, is
    a name and not a removal, Q-NUGET-102). A call returns whole commits, or a part of one commit that has more IDs than the
    engine takes at once (Q-NUGET-100). One call reads at most 50 catalog pages and then returns the commit it reached with the
    next page in its cursor, possibly with no ID at all (Q-NUGET-106). Leaves are not read for discovery; R-NUGET-029 reads them for digests (P1).
  - `listing`, offered when the service index lists a search resource: pages with an empty `q`, `prerelease=true`,
    `semVerLevel=2.0.0`, `take=1000` and `skip` growing by the page, until a page is short, `totalHits` is reached or the
    upstream refuses a larger `skip`; the last case completes the pass with `discoveryComplete: false` and the note
    `listing truncated at <n> of <totalHits>` (Q-NUGET-98). The upstream refuses a larger `skip` when it answers a 4xx to a
    request whose `skip` is above 0, and a window ends early when it answers a page that is empty or short before `totalHits`
    (Q-NUGET-101). A feed of static files that answers every package whatever `take` and `skip` say is listed whole, each ID once
    (Q-NUGET-66300). Unlisted-only IDs are not in a search, so a listing never finds them.
  - `names`: the patterns of `remote.mirror.include` without a wildcard, read as IDs, the IDs of the delivery rules that allow in mode `onlyAllowed`
    ([remote-curation.md](../remote-curation.md) R-CUR-017), and the NuGet IDs the repository holds.
- **The plan of an ID** (Q-NUGET-97). The format fills the ID's version list (`{lower_id}/index.json`, the package document of
  R-REPO-003) and its registration index (`{lower_id}/.registration/index.json` and the pages it does not inline) through the
  remote engine, and returns the versions of the version list newest first by NuGet's SemVer 2.0.0 precedence (R-NUGET-004),
  each with the path of its `.nupkg` and whether it is a prerelease (a release label). Unlisted versions count like listed ones:
  they stay restorable. The size of a version is the `packageSize` its registration entry announces where there is a positive
  one, else unknown; a registration the upstream does not have leaves the plan standing on the version list (Q-NUGET-103). The
  `.nuspec`, icons, READMEs and symbols stay pull-through. The plan reads what an upstream sends within the bounds of a client's
  rendering (Q-NUGET-107 to Q-NUGET-109): a version list of more than 32,768 versions, or a registration of more leaves than that
  over its index and pages together or of more than 32 MiB inflated, is an upstream document Quader does not read, and the plan fails.
- **Bodies.** Every discovery body is requested within 32 MiB and inflated within the same bound, whatever coding it arrives in
  (Q-NUGET-108). It is read entry by entry and charged to the memory guard: a catalog's index with at most 200,000 pages, a page with at
  most 5,000 items, a search answer with at most 5,000 packages (Q-NUGET-66300). Past a bound the
  pass fails and its message names the bound; without room the call is repeated.
- **Hosts.** Catalog pages and search requests go to the hosts the service index names, under the host rules of R-NUGET-014
  (the upstream origin or an `extraHosts` entry; `*.nuget.org` is proposed for nuget.org) and the egress rules; the format adds
  no host of its own, so its mirror hosts are none, and a catalog page or search request on another host fails the pass with
  `foreign_host_denied` (Q-NUGET-99).
- **Cursor.** `{"commit": "<commitTimeStamp>"}` of the last commit whose items were all queued, as the upstream wrote it; within a
  pass also `"page"`, the address of the page in progress, and `"skip"`, the number of IDs of the next commit that are queued
  already (a commit with more IDs than one call takes); `{"skip": n, "total": t, "first": m}` for a listing, `m` a mark of the
  row an answer from the first row begins with; at most 4 KiB, opaque to the core
  (Q-NUGET-100).

Acceptance criteria (integration, the NuGet stub of R-REPO-059):

- A stub whose service index lists `Catalog/3.0.0` with three pages naming `Acme.A` (two versions), `Acme.B` and `Other.C`,
  and a mirror with `includePatterns: ["Acme.*"]`: the full pass reads the index and the three pages and stores the three
  `.nupkg` files of `Acme.A` and `Acme.B`; the stub records no request for a path of `Other.C` and no leaf request.
- The stub appends a page with `Acme.A` `3.0.0` and a `nuget:PackageDelete` of `Acme.B` `1.0.0`: the next pass is incremental,
  reads only the new page, stores `acme.a.3.0.0.nupkg` and refreshes the version list of `Acme.B`.
- A stub without `Catalog/3.0.0` and with a search that refuses a `skip` of 2,000 or more for 2,500 hits (with `take=1000` the
  pass reads the rows 0 to 1,999): the pass takes the listing, completes with `discoveryComplete: false` and the note naming
  2,000 of 2,500.
- After a pass, with the stub stopped, `dotnet restore` of a project that references a mirrored version through the remote
  succeeds.

## Endpoints

### R-NUGET-034 · NuGet documents on an endpoint with exposure rules
Priority: **MVP** · Covers: quader-only

The NuGet plug-in implements the exposure adapter of [endpoints.md](../endpoints.md) R-EP-018. On an
endpoint with `exposure: rules`, after the merge of a virtual repository and the rewrite of a remote
document:

- **Version list** (`flatcontainer/{lower_id}/index.json`): only exposed versions; 404 when none is
  left, like an unknown ID.
- **Registrations**, all three hives: leaves only of exposed versions. Paging (R-NUGET-009) runs over
  the exposed versions visible in the hive, so `count`, `lower`, `upper` and the inlining rule follow
  the filtered list; a registration index without an exposed version answers 404. Dependencies are
  not filtered: a dependency on an ID the endpoint does not expose fails the consumer's restore with
  NuGet's "unable to find package", which the rule's author checks with `check-exposure`.
- **Search and autocomplete** (R-NUGET-010, R-NUGET-011, R-NUGET-016, R-NUGET-018): only exposed IDs
  and versions; `version` is the latest exposed version visible under the request's filters,
  `totalDownloads` sums the exposed versions, and `totalHits` counts exposed packages only. A term
  matches only exposed versions: a `version:` term names an exposed version, and the other terms are
  tested on the latest exposed version (Q-NUGET-74). Through a virtual repository the rules of the
  virtual repository decide, as they do for its documents (Q-NUGET-75). On an
  endpoint with `cache_fill: false` a remote answers with its cache-only search (R-EP-019); with
  `cache_fill: true`, forwarded results are filtered per item and `totalHits` is what the pages seen
  support, never the upstream's count (R-NUGET-016, Q-NUGET-163).
- **Package content.** `.nupkg`, `.nuspec` and embedded files of hidden versions answer the 404 of
  R-EP-013.
- **Pre-releases.** `prereleases: false` hides every version with a pre-release label, whatever the
  client's `prerelease` parameter says; the SemVer 2.0.0 visibility of R-NUGET-004 applies to what
  remains. Exposure does not change a version's listed state.
- **Service index.** On an endpoint with `exposure: rules` it lists no publish and no symbol publish
  resource, because the endpoint accepts no writes (Q-EP-68); a push, delete or relist sent to the
  package URL answers 403 `endpoint_read_only`. The vulnerability resources (P1) are not listed there and
  answer 404 until their requirements specify their filter.
- **Symbol files.** A local file is served when the rules expose the version that holds it, as the package's files are; a remote's
  symbol file belongs to no version the rules could expose and is not found, directly and through a virtual repository
  ([Q-NUGET-177](#q-nuget-177--a-symbol-file-is-exposed-by-its-version-and-a-remotes-not-at-all-on-an-endpoint-with-rules)).
- **Version ranges** in rules use NuGet's interval notation (`[2.0,4.0)`; a bare `2.0` means "2.0
  or higher"), compared after the normalization of R-NUGET-003; `ValidateRange` refuses what the
  NuGet client's range parser refuses, floating versions included. The version names of a rule's
  `versions` include and exclude lists are not ranges: they are compared literally with the
  canonical form the format asks about, the normalized lower-case URL form (`2.1.0-beta.1`); an entry
  written as `2.1` or `2.1.0-Beta.1` is refused `422 invalid_pattern` with that form named (Q-NUGET-62, Q-EP-69).
- **Validators.** The ETag of R-NUGET-002 includes the endpoint and its exposure fingerprint. For
  the documents of local, remote and virtual repositories it is derived from the filtered
  rendering, not from the package's revision, the stored upstream digests or the merge
  fingerprint, so a push, unlist, relist or delete of a hidden version, and an upstream change
  that touches only hidden versions, leave it as it was and a consumer polling with
  `If-None-Match` gets 304 (Q-NUGET-87).

Acceptance criteria (`Acme.Sdk` 1.9.0, 2.0.0, 2.1.0-beta.1 and 2.1.0 in `nuget-internal`, a member
of `nuget-customers`; a rule on `customers` exposing `Acme.Sdk` with `"range": "[2.0.0, )"` and no
pre-releases):

- On `customers`, `curl <feed>/flatcontainer/acme.sdk/index.json` returns
  `{"versions":["2.0.0","2.1.0"]}`; the `registration-semver2/` index lists the same two leaves;
  `search?q=acme&prerelease=true` returns `"version": "2.1.0"` with two `versions`. Through `default`
  all four versions are listed.
- On `customers`, `search?q=packageid:acme.sdk version:1.9.0` and a `description:` term that only a
  hidden version's description holds return `totalHits: 0`; a word of the 2.1.0 description finds
  `Acme.Sdk` while a hidden pre-release is newer.
- `dotnet add package Acme.Sdk --version 1.9.0` against `customers` fails with `NU1102`; a restore of
  2.1.0 with the bound token as password succeeds.
- `curl -X PUT <customers feed>/package` with the bound token as API key (`X-NuGet-ApiKey`) answers 403
  `endpoint_read_only`, and so do `DELETE` and `POST <feed>/package/acme.sdk/2.0.0`. `dotnet nuget push`
  against `customers`' `index.json` stops in the client, which finds no `PackagePublish` resource
  (Q-EP-68).

## Curation of a remote

### R-NUGET-035 · The upstream catalogue and the delivery rules of a NuGet remote
Priority: **P1** · Covers: quader-only

Status: **Built**. A v3 upstream through [catalogue.go](../../../internal/formats/nuget/catalogue.go), a v2 upstream (the
PowerShell Gallery's, Chocolatey's) through [catalogue_v2.go](../../../internal/formats/nuget/catalogue_v2.go), the pages it holds through
the lent upstream's `discover.Held`, the copied text of a lookup through [catalogue_read.go](../../../internal/formats/nuget/catalogue_read.go).

What a NuGet remote answers to the catalogue and the rules of [remote-curation.md](../remote-curation.md) (R-CUR-003, R-CUR-007), from
the protocol research of 2026-11-23 and, for a v2 upstream, the measurement of 2026-12-19:

```mermaid
flowchart LR
  t[typed or copied text] -->|ReadLookup, Q-NUGET-251| id[lower-case ID<br/>and a named version]
  id --> d{discovery}
  d -->|v3| reg[registration index and pages<br/>flat container's version list]
  d -->|v2| f0["{id}/.v2/0.xml<br/>FindPackagesById()"]
  f0 -->|held, Q-NUGET-255| fh["{id}/.v2/n.xml"]
  f0 -->|not held: next link, Get, Q-NUGET-252| fn[page n]
  q[search text] --> d2{discovery}
  d2 -->|v3| sq[SearchQueryService]
  d2 -->|v2| s2["Search()<br/>IsAbsoluteLatestVersion, Q-NUGET-253"]
```

| Capability | NuGet |
|---|---|
| Search | `upstream`: the service index's `SearchQueryService` (the resource R-NUGET-016 forwards to), with `q` as typed (the field syntax `id:`, `packageid:`, `owner:`, `tags:` passes), `prerelease=true`, `semVerLevel=2.0.0`, `take=50`; nuget.org caps `skip` at 3,000, so the window is 3,050 hits (`Truncated` beyond); unlisted packages never appear (the protocol's rule). An upstream without the resource has `search: none`. A v2 upstream is searched through its `Search()`, one hit per package with its newest version, no window ([Q-NUGET-253](#q-nuget-253--a-v2-upstream-is-searched-through-its-search-for-the-newest-version-of-each-package)). The hint under the search field ([Q-CUR-166](../remote-curation.md#q-cur-166--the-hint-under-the-upstream-search-is-a-code-the-screen-says-in-its-language)) is `nugetSearch`, `nugetNoSearch` without the resource, `nugetV2Search` for a v2 upstream |
| Levels | none: IDs are flat ("NuGet IDs have no levels; search for a prefix with `id:`."). Dotted prefixes and nuget.org's reserved prefixes are a naming rule, not a listing |
| Lookup and versions | the registration index and its pages (`listed`, `published`, `deprecation`, `vulnerabilities`) with the flat container's version list, which names unlisted versions too (`unlisted` flag); the stored documents when the remote holds them. A v2 upstream: every page of the ID's `FindPackagesById()` feed within the bounds of R-NUGET-045, unlisted versions flagged ([Q-NUGET-252](#q-nuget-252--a-lookup-on-a-v2-upstream-reads-every-page-of-the-ids-feed)); the pages the remote holds from its store, so a lookup the search guard withholds answers every version it holds ([Q-NUGET-255](#q-nuget-255--a-lookup-on-a-v2-upstream-reads-the-later-pages-the-remote-holds-from-its-store)) |
| What a lookup reads | the ID in any case, and what nuget.org, the PowerShell Gallery and Chocolatey offer to copy: the commands of `dotnet`, `nuget`, `paket`, PowerShell and `choco`, a project file's line, a script's directive and each gallery's package page; a version only where the text names one exactly ([Q-NUGET-251](#q-nuget-251--a-nuget-lookup-reads-what-the-three-galleries-offer-to-copy-on-every-remote)) |
| Sizes | `unknown`: nuget.org's registrations carry no `packageSize`; only a catalog leaf does, one request per version, which the catalogue does not send. A v2 upstream: `known`, each entry's `d:PackageSize` |
| Documentation ([R-CUR-028](../remote-curation.md#r-cur-028--an-opened-package-of-the-tab-upstream-shows-its-documentation-and-the-facts-of-its-newest-version-read-through-and-not-stored)) | the facts of the newest registration leaf the lookup reads (`licenseExpression`; `licenseUrl` as the licence's link, never NuGet's deprecation notice, [Q-NUGET-197](#q-nuget-197--the-tab-upstream-links-a-packages-licence-by-the-version-pages-rule); `projectUrl`; `tags`; the `dependencyGroups` per target framework; `deprecation` with its reasons, message and alternate package), and the README at the address `ReadmeUriTemplate/6.13.0` of the service index names (`{lower_id}`, `{lower_version}`; nuget.org's flat container `…/{id}/{version}/readme`): one request, at most 1 MiB, `404` a version without one; a feed that announces no template has none. The address is asked only on a host the repository reaches (the upstream's, an `extraHosts` entry; `formats.UnreachedHost`). A v2 upstream announces no template: a Chocolatey package's description is its README, read from the version's entry on the pages the remote holds, else by one request `Packages(Id='…',Version='…')` of at most 2 MiB; the description of any other v2 package is plain text and no README; a Chocolatey package's line in the list and the search is its summary, else its description's first paragraph ([Q-NUGET-254](#q-nuget-254--a-chocolatey-packages-description-is-markdown-and-shows-as-its-readme)) |
| Version canon | the URL form of R-NUGET-003, the identity of a version (`1.0` and `1.0.0.0` are `1.0.0`, `1.0.0-Beta` is `1.0.0-beta`), so a rule on `1.0.0` meets a request for `1.0` ([Q-CUR-3](../remote-curation.md#q-cur-3--one-rule-model-the-narrowest-decides-a-block-wins-at-equal-width-exact-versions-only)) |
| One version's download | the `.nupkg` |

- **Documents** follow the rules as R-NUGET-034 follows an endpoint's exposure: the flat container's version list and the registration
  hives (paging over the delivered versions), the search and autocomplete of the protocol (forwarded results of R-NUGET-016 included,
  `totalHits` reduced by what was removed); an ID without a delivered version answers the refusal of R-CUR-004 at its version list and
  registration index, with the reason `outsideRange` where none of its versions lies in the range of its allow ([remote-curation.md](../remote-curation.md) R-CUR-026); the `.nupkg` and `.nuspec` of a refused version answer it.
- **The answer of a search** is read hit by hit, at most the hits asked for, and charged to the memory guard (Q-NUGET-66300); a v2
  upstream's feed is read whole within 8 MiB, charged as well, and the hits asked for are taken of it.
- **The search guard** of R-NUGET-016 withholds a term that a blocking rule covers, and in mode `onlyAllowed` a term that no allowing rule
  covers ([remote-curation.md](../remote-curation.md) R-CUR-002).
- **What `dotnet` shows:** `dotnet restore` resolves a floating or ranged reference within the delivered versions; a refused package
  prints the warning of `X-NuGet-Warning` with the text and fails it.
- nuget.org documents no rate limit for its v3 search.

Acceptance criteria:

- Unit (kit checks 22 and 23, milliseconds): the search with `skip` at the window's end, the package call over a registration of two pages;
  a refused `2.0.0` is absent from the version list, the registration and the search. Built.
- Unit (kit check 22, milliseconds, the PowerShell Gallery's answers for `platyps` captured on 2026-12-19 and cut to three entries,
  52 KB): the search of a v2 upstream over two pages, the lookup and the absent ID. Built.
- Unit (`nuget`, milliseconds, in-memory upstream, documents of a few hundred bytes): a v2 lookup over two pages by the next link,
  unlisted and pre-release flags, sizes and the newest entry's facts, a missing ID and a next page the upstream lacks
  (`TestR_NUGET_035_ALookupOnAV2UpstreamReadsEveryPageOfTheIDsFeed`); the v2 caps, the search's total with a real and with a page-only
  `m:count`, a failing search (`TestR_NUGET_035_ASearchOfAV2UpstreamAsksItsSearchForTheNewestVersionOfEachPackage`); about 40 copied forms
  and 5 texts of no shape (`TestR_CUR_029_ANuGetLookupReadsWhatTheGalleriesPagesOfferToCopy`). Built.
- Unit (`nuget`, milliseconds, synthetic pages of a few hundred bytes, Chocolatey's entry of `git` 2.56.1.2 captured on 2026-12-19,
  7 KB): two held pages read with no request, also withheld; a held first page and a later one asked of the upstream; a withheld lookup
  whose later page is not held fails (`TestR_NUGET_035_ALookupOnAV2UpstreamReadsThePagesTheRemoteHolds`); a Chocolatey version's README
  by one request and from the held pages, none for a plain entry, a missing version and a feed in place of an entry, the search hit's line
  (`TestR_NUGET_035_AChocolateyPackagesDescriptionIsItsReadmeOnTheTabUpstream`). Built.
- Integration (`nuget`, about 4 s, the stub's ID of 200 versions in 5 pages of 40 entries): after a client read the ID, a lookup asks no
  page of the upstream, and with a blocking rule the guarded lookup answers the 200 versions, marked guarded
  (`TestR_NUGET_035_AGuardedLookupOfAV2IDReadsThePagesTheRemoteHolds`). Built.
- End-to-end (the leg `nuget`, about 10 s): with `version Acme.Core@1.1.0 allow`, a project referencing `Acme.Core` `[1.0,2.0)` restores
  1.1.0 from the stub's versions.

### R-NUGET-036 · A version is deprecated with reasons, a message and an alternate package
Priority: **P1** · Covers: quader-only

A NuGet version is deprecated by the member `deprecation` of its catalog entry: `reasons` (at least one of `Legacy`, `CriticalBugs`,
`Other`), an optional `message` and an optional `alternatePackage` with its `id` and `range` (`*` for any version)
([registration](https://learn.microsoft.com/en-us/nuget/api/registration-base-url-resource), "Package deprecation"). nuget.org sets it on its
web site; no client command does. The general rule is [api-and-ui.md](../api-and-ui.md) R-API-085.

- **Stored** as the member `deprecation` of `nuget_version.metadata`, in the catalog entry's shape
  ([Q-NUGET-140](#q-nuget-140--the-deprecation-is-a-member-of-the-versions-metadata-in-the-catalog-entrys-shape)): it is no member of the
  `.nuspec`. A local version's is set and cleared through the management operation of R-API-085 (deploy on the version's `.nupkg` and the
  ownership of the ID, decided as a relist is, `manage` for a copy of an upstream's version included, R-NUGET-007), which raises the package's revision and records `package.metadata_changed`
  with the change `deprecate` or `undeprecate` and the reasons, the message and the alternate package. The reasons are written in
  nuget.org's spelling whatever case was sent; an alternate package's range is `*` when none is given, because `dotnet list package`
  and Visual Studio format the range and fail without one (from their source: `VersionRangeFormatter.Format` of a null range).
- **Served** in the catalog entry of the registration index, its pages and leaves, in every hive, and in a search result that names the
  version, as nuget.org's are; a virtual repository passes its member's through the merge (R-NUGET-018). The index inlines its pages up to
  the paging threshold, and `dotnet list package --deprecated` reads only inlined entries and pages it fetches, never a leaf.
- **A remote's cached version** keeps the deprecation its upstream's registration states: each fill of a registration index or page writes
  the member of every cached version the document inlines, and clears it where the document names the version without one; a document
  older than the stored one changes nothing ([Q-NUGET-141](#q-nuget-141--a-remote-reads-a-cached-versions-deprecation-from-the-registration-it-fills)).
  A restore reads the flat container only, so the fill of a `.nupkg` queues the job `nuget-remote-describe` (queue `index`, coalesced per
  repository and ID, key `nuget-describe:<repository id>:<lower id>`, 5 attempts, 5 minutes): it reads the registration through the remote
  as a background request, the stored copy while it is fresh, and of the pages the index does not inline only those whose bounds hold a
  cached version, and writes the deprecation of every cached version the registration names, as npm's describe job does (R-NPM-050,
  [Q-NUGET-170](#q-nuget-170--a-fill-of-a-package-queues-a-job-that-reads-its-registration-through-the-remote)).

| Event at a remote | What reads the registration | What is written |
|---|---|---|
| A client reads a registration index or page | the client's request fills it | the deprecation of every cached version the document inlines |
| A restore caches a `.nupkg` | the job `nuget-remote-describe`, queued in the fill's transaction | the deprecation of every cached version of the ID |
| A remote of a v2 upstream caches a `.nupkg` | nothing: a v2 feed states no deprecation, and no job is queued (R-NUGET-045) | nothing |
| A version is fetched again after an eviction | the same job | the same |
| A person's package or version screen reads the ID while the stored index is past its period ([Q-NUGET-215](#q-nuget-215--a-remotes-screen-renews-the-registration-and-the-version-list-of-the-id)) | a background refresh, as the job reads it, of the pages the remote stores | the same, and the screen shows it in place |

- **Unlisted is not deprecated** ([Q-NUGET-142](#q-nuget-142--unlisted-and-deprecated-are-two-states-with-two-marks)): the screens mark each
  with its own word, and a version may be both.
- **What the clients do** (read from their source, not run): `dotnet list package --deprecated` reads the registration of every source,
  takes the entry of the resolved version and prints its reasons verbatim and the alternative as `<id> <range>` (`*` printed as `>= 0.0.0`),
  never the message; `dotnet package search --verbosity detailed` shows the message; Visual Studio's details pane shows "Deprecated" with a
  sentence per reason and the alternate package as a link, its list a warning icon, its version list "(Deprecated)"; no client shows the
  message; `nuget.exe` shows nothing; a restore and `dotnet add package` warn of nothing.

Acceptance criteria:

- Unit (`nuget`, milliseconds): `TestR_NUGET_036_ADeprecationHoldsWhatTheCatalogEntryCarries`,
  `TestR_NUGET_036_TheRegistrationAndTheSearchServeAStoredVersionsDeprecation`, `TestR_NUGET_036_ARemoteKeepsTheDeprecationItsUpstreamStates`,
  `TestR_NUGET_036_AFillOfAPackageQueuesTheDescriptionOfItsID` (one job per repository and ID),
  `TestR_NUGET_036_TheDescriptionWritesWhatTheRegistrationStatesOfTheCachedVersions` (a stub registration with an inlined page and two
  paged ones, the page without a cached version not read); `TestR_NUGET_036_TheDescribeJobHandsTheFormatTheUpstreamOfItsRepository`
  (data port, microseconds).
- Integration (`nuget`, `TestR_NUGET_036_ALocalVersionIsDeprecatedThroughTheManagementAPIAndServed`, about one second).
- End-to-end (the leg `nuget`, written, about 5 s, constant): `dotnet list package --deprecated` names a deprecated local version with its
  reason and alternative (`TestNuGetDeprecated_R_NUGET_036_DotnetListsTheDeprecatedPackage`).

### R-NUGET-037 · The install forms of nuget.org, by package type
Priority: **P1** · Covers: quader-only

nuget.org offers a library in eight forms and installs a .NET tool, a template and an MSBuild project SDK by other commands than a
library (its package pages, read on 2026-11-26: `Newtonsoft.Json`, `dotnet-ef`, `Microsoft.DotNet.Web.ProjectTemplates.8.0`,
`Microsoft.Build.NoTargets`). Quader's panel of a version's commands offers the same forms, rendered by the server for the version's ID
in its declared casing and the version shown (R-API-030: the server owns every snippet).

| Kind (the version's `kind`) | Declared package type | Client tab | Forms, in the order of the select **Form**, the first the default |
|---|---|---|---|
| none (a library) | `Dependency`, none, any other | .NET CLI | `dotnet add package <id> --version <v>`; Paket `paket add <id> --version <v>`; Script and interactive `#r "nuget: <id>, <v>"`; File-based app `#:package <id>@<v>`; Cake add-in `#addin nuget:?package=<id>&version=<v>`; Cake tool `#tool nuget:?package=<id>&version=<v>` |
| | | NuGet CLI | `nuget install <id> -Version <v> -Source quader -OutputDirectory packages` |
| | | Visual Studio | PackageReference `<PackageReference Include="<id>" Version="<v>" />`; Package Manager console `NuGet\Install-Package <id> -Version <v>`; Central Package Management, `<PackageVersion Include="<id>" Version="<v>" />` as `Directory.Packages.props`'s, with the project file's `<PackageReference Include="<id>" />` as a comment under it |
| `dotnet-tool` | `DotnetTool` | .NET CLI alone | Global tool `dotnet tool install --global <id> --version <v>`; Local tool `dotnet tool install --local <id> --version <v>`; Cake `#tool dotnet:?package=<id>&version=<v>`; NUKE `nuke :add-package <id> --version <v>` |
| `template` | `Template` | .NET CLI alone | `dotnet new install <id>@<v>` |
| `msbuild-sdk` | `MSBuildSdk` | .NET CLI, Visual Studio | File-based app `#:sdk <id>@<v>`; Project SDK `<Sdk Name="<id>" Version="<v>" />` |

- **The kind** is read from the declared package types the ingestion stores (`nuget_version.package_types`, R-NUGET-005) and sent as the
  member `kind` of a version's metadata and of the summaries of the lists; the client setup takes it as the parameter `kind`
  ([Q-NUGET-155](#q-nuget-155--the-install-forms-of-a-kind-of-package-are-the-servers-chosen-by-a-kind-the-request-names)). A client
  without a form of the kind is not offered for it: nuget.exe and Visual Studio install no tool (a PackageReference to one fails with
  NU1212) and no template.
- **Paket and Cake** are forms of the .NET CLI's tab, not clients of their own
  ([Q-NUGET-156](#q-nuget-156--paket-cake-nuke-a-script-and-a-file-based-app-are-forms-of-the-net-clis-tab-not-clients-of-their-own)):
  each runs beside the .NET SDK and reads its sources itself (Cake reads `nuget.config`; Paket reads `paket.dependencies`, whose
  `source <index.json URL> username: "quader" password: "%QUADER_TOKEN%"` line Set up client offers under **Configure**, in the fold
  "In paket.dependencies"; Paket expands `%VAR%` there itself).
- **The ID's casing**: a command writes the ID as the screen shows it, the declared casing
  ([Q-NUGET-161](#q-nuget-161--an-install-command-writes-the-id-in-its-declared-casing)); NuGet compares IDs without case.
- Every form carries no credential: the source and its credential are the configure snippets' (Set up client), and no form names one.
- **Set up client** shows the forms of a library: the first of each client under **Install**, the others behind a fold of their name,
  each with one sentence (Paket's says that it reads `paket.dependencies`).

Acceptance criteria:

- Unit (`nuget`, milliseconds): every form of every kind written for `Acme.Widgets` 1.2.3, the XML forms parse
  (`TestR_NUGET_037_TheInstallFormsOfEveryKind`); the API answers a client's forms of the kind asked for, none for a client without
  one, a library's for a kind no form names (`TestR_NUGET_037_TheFormsOfAKind`, `internal/api/v1`); kit check 8 holds the templates.
- Web unit: the select **Form**, a tool's panel with the .NET CLI alone (`package-version.spec.ts`), every form named
  (`clients.spec.ts`).
- Integration (`nuget`, on a replica of the role `api`): a tool's `kind` in the list and its forms through the client setup
  (`TestR_NUGET_038_TheFactsAndTheEmbeddedFilesOnAReplicaOfTheRoleAPI`). No client runs the forms: they are templates (R-ARCH-010 check 8).

### R-NUGET-038 · The icon, the licence file, the frameworks, the symbols, the revision and the release notes on a version's page
Priority: **P1** · Covers: quader-only

What nuget.org shows of a version and the package holds is shown on Quader's version page (the owner's rule of 2026-11-25: "wenn die dafür
notwendigen Metainformationen vorhanden sind, soll sie von uns verwendet und dargestellt werden").

- **The icon** the `.nuspec`'s `icon` names stands before the heading of the version's page, 40 px, read through the management
  operation `GET /api/v1/packages/{packageId}/versions/{version}/icon` (`hasIcon` in the metadata says that there is one: only where the
  reading of the package found it within R-NUGET-024's limits, [Q-NUGET-195](#q-nuget-195--the-version-page-offers-the-icon-and-the-licence-file-by-the-verdict-the-documents-link-by)). It is read out
  of the stored package as R-NUGET-024 reads it, at most 1 MiB, and served only as a PNG or a JPEG, a type the server decides from the
  bytes; an SVG or anything else is a 404. The deprecated `iconUrl` is never fetched: no request leaves the reader's browser to a host a
  package names. The answer has `nosniff`, a sandboxing CSP and `Cache-Control: private, no-cache`, so the read check decides every view
  ([Q-NUGET-157](#q-nuget-157--the-icon-and-the-licence-file-on-the-screen-come-from-two-management-operations-under-the-read-check)).
  No list shows a package's picture in any format, so the head alone shows it.
- **A licence of the type `file`** (`licenseFile` in the metadata) is the licence of the facts line, a link **License file** to its text
  through `GET /api/v1/packages/{packageId}/versions/{version}/license`: UTF-8 text, at most 1 MiB, served as `text/plain`, never rendered as
  markup, opened in a new tab. A licence file the reading found outside these limits or missing (`licenseFileNotServed`) is no link: Package
  details says **License file** "Not shown: the package holds no UTF-8 text of at most 1 MiB named LICENSE.txt." A version read before the
  verdict existed offers neither file and says nothing of them (Q-NUGET-195).
- **The licence's address** (`licenseUrl`) is the link of the licence on the facts line only where it is one: never NuGet's deprecation
  notice `https://aka.ms/deprecateLicenseUrl`, which a pack writes beside a licence file, and never beside a licence file at all
  ([Q-NUGET-196](#q-nuget-196--the-version-page-never-links-the-licence-to-nugets-deprecation-notice)).
- **The target frameworks** are read from the package's folders at ingestion (`lib/`, `ref/`, `build/`, `buildTransitive/`, `tools/` and
  the third segment of `contentFiles/`), lower-cased as NuGet names a folder, and shown as chips under **Target frameworks** in Package
  details. The frameworks of the dependency groups that no folder names (compared in the folders' short form: `.NETStandard2.0` is
  `netstandard2.0`) stand beside them under **Frameworks of the dependencies**, so a meta-package without folders still names its
  frameworks ([Q-NUGET-158](#q-nuget-158--the-file-list-is-read-from-the-central-directory-at-ingestion-and-by-a-job-for-a-version-stored-before)).
- **Symbols**: a version that holds a `.snupkg` (R-NUGET-020) says **Symbols** in Package details, with the file's name and the
  address of the symbol server of the repository that holds it, `<base>/api/nuget/<projectKey>/<repoKey>/v3/symbols/`, the symbol
  location a debugger is given (R-NUGET-021,
  [Q-NUGET-160](#q-nuget-160--symbols-are-read-from-the-versions-files-and-the-page-says-that-no-debugger-reads-them-yet)).
  The page says whether the symbol files are served: that Quader still reads the symbol package, that they are served, or why they are
  not. It also says how many of them an earlier symbol package of the same package hides. A file that a symbol package of another package
  holds too is not counted: the page says nothing of a package its reader may not see. It names the symbol server only where that answers
  at least one of them
  ([Q-NUGET-66230](#q-nuget-66230--the-version-page-says-what-became-of-a-symbol-package-the-push-does-not-refuse-it)).
- **The repository's branch and commit** of the `.nuspec`'s `repository` element stand in the version's row of links after the source
  ("Branch main", "Commit 4b7e2a9c1d3f"), links where the repository's address is an https address of a host whose addresses of a branch and a commit the page knows (GitHub, GitLab, Bitbucket,
  Azure DevOps), the text elsewhere ([api-and-ui.md](../api-and-ui.md) Q-UI-1362).
- **The release notes** are a section **Release notes** of the tab Details, as text with their line breaks, no longer a line of Package
  details.
- The licence acceptance and the development dependency were facts already (R-UI-221).

Acceptance criteria:

- Unit (`nuget`, milliseconds, byte-sized archives): the frameworks of the folders
  (`TestR_NUGET_038_TheFrameworksOfThePackagesFolders`), the ingestion's stored facts and the view's members
  (`TestR_NUGET_038_TheIngestionStoresWhatTheFileListSays`, `TestR_NUGET_038_DependencyFrameworksBesideTheFolders`).
- Integration (`nuget`, about a second, on a replica of the role `api`): the members of the version's details, the icon as a PNG with
  its headers and a 304, a caller who may not read refused, an SVG refused, the licence as text
  (`TestR_NUGET_038_TheFactsAndTheEmbeddedFilesOnAReplicaOfTheRoleAPI`).
- Unit (`nuget`, milliseconds, rows of bytes): the icon and the licence file offered by the stored verdict, within, outside and without one
  (`TestR_NUGET_038_TheVersionPageOffersAnEmbeddedFileOnlyWithinItsLimits`).
- Unit (`nuget`, milliseconds, rows of bytes): the licence's address beside a licence file, an expression and alone, the deprecation
  notice in each (`TestR_NUGET_038_TheLicenceIsNeverLinkedToNuGetsDeprecationNotice`).
- Web unit (`package-version.spec.ts`): the chips, the branch and the commit in the row of links, the symbols, the release notes as text, the licence
  file's link, the icon and its absence after an error, a licence file outside its limits named in Package details and not linked.
- Integration (`nuget`, in R-NUGET-020's and R-NUGET-021's cases): the state of a symbol package before its job ran, served, refused with
  its reason, and with a file an earlier symbol package of the same package holds, or one of another package
  (`TestR_NUGET_020_ASymbolPushIsStoredLinkedAndQueuedForIndexing`, `TestR_NUGET_021_APdbNoAssemblyOfItsPackageNamesIsNotIndexed`).
- Web unit (`package-version.spec.ts`): the sentence of each state, and the page that reads the version again while the job has not finished.

### R-NUGET-039 · What a build, a compile or an install runs of a package is said on its page
Priority: **P1** · Covers: quader-only

A `.nupkg` runs code of its own where a project uses it, and its version's page says so where npm's install script is said, under the
links, in the same note, with the format's own sentence and the files, as text:

- **build logic**: `<id>.props` and `<id>.targets` in `build/`, `buildTransitive/` and `buildMultiTargeting/`, and in a framework folder of
  the first two, the files MSBuild imports into every build of a project that references the package (directly, or through another for
  `buildTransitive/`): "Adds build logic that runs in every build of a project that references it:";
- **analyzers and source generators**: every `.dll` below `analyzers/`, which the compiler loads: "Adds analyzers or source generators
  that run in the compiler:";
- **PowerShell scripts**: `tools/init.ps1`, and `install.ps1` and `uninstall.ps1` in `tools/` or a framework folder of it, which Visual
  Studio runs for a project that uses `packages.config`: "Runs PowerShell scripts when Visual Studio installs it into a packages.config
  project:" ([Q-NUGET-159](#q-nuget-159--what-counts-as-build-logic-an-analyzer-and-a-script));
- **Chocolatey's scripts**: `chocolateyInstall.ps1`, `chocolateyBeforeModify.ps1` and `chocolateyUninstall.ps1` in any folder but one
  below a `templates` folder, in any casing, which the Chocolatey CLI runs when it installs, upgrades or uninstalls the package (it takes
  the first file of the name in the installed package, `GetPackageScriptForAction` of 2.8.0 [V-doc]): "Runs PowerShell scripts when
  Chocolatey installs, upgrades or uninstalls it:", followed by "A script may download further files from addresses it names; those
  downloads do not pass through Quader." (R-NUGET-049).

The file list is read once, at ingestion and at a remote's fill, from the names of the central directory the reader of R-NUGET-005 checked
(no name that climbs, a bounded count and length); no entry is inflated and nothing is unpacked to disk. Each list keeps 20 names and
counts the rest. It is stored as the member `contents` of `nuget_version.metadata` (jsonb; no migration). A version stored before the
reader existed has none and shows none of these facts: nothing reads it later, since pre-alpha keeps no data migration path
([Q-NUGET-158](#q-nuget-158--the-file-list-is-read-from-the-central-directory-at-ingestion-and-by-a-job-for-a-version-stored-before)).

Acceptance criteria:

- Unit (`nuget`, milliseconds): the build logic, the analyzers, the scripts and Chocolatey's scripts of a file list and its bound
  (`TestR_NUGET_039_WhatRunsWhenAProjectUsesThePackage`).
- Integration (`nuget`, under a second): the members on a replica of the role `api` (R-NUGET-038's case).
- Web unit (`package-version.spec.ts`): the three notes with their files, none for a package that runs nothing.

### R-NUGET-040 · The NuGet v2 feed of a repository
Priority: **P2** · Covers: PKG-NUGET-004

Status: **Built** (NV2-1: the service document and `$metadata`, `ServiceDocument` and `MetadataDocument` of
[metadata.go](../../../internal/formats/nuget/odata/metadata.go), and the addresses of a document,
[write.go](../../../internal/formats/nuget/odata/write.go); NV2-2: every route of the table in
[routes.go](../../../internal/formats/nuget/routes.go) and [match.go](../../../internal/formats/nuget/match.go), the handlers of
[handlers_v2.go](../../../internal/formats/nuget/handlers_v2.go); the service document, `$metadata` and the download serve every
class; NV2-5: the queries of a remote, [handlers_v2_remote.go](../../../internal/formats/nuget/handlers_v2_remote.go) and
[search_v2.go](../../../internal/formats/nuget/search_v2.go), and of a virtual repository,
[handlers_v2_virtual.go](../../../internal/formats/nuget/handlers_v2_virtual.go), R-NUGET-045 and R-NUGET-047).

Every NuGet repository of every class answers the NuGet v2 protocol (OData over Atom, the protocol of NuGet 2.x, which Microsoft leaves
undocumented) at `<v2feed>` beside v3 at `<feed>`, for one set of packages: a version pushed through either root is read through both
at once, a delete through either is seen by both ([Q-NUGET-216](#q-nuget-216--nuget-v2-is-a-second-protocol-of-the-format-nuget-not-a-format-of-its-own),
[Q-NUGET-217](#q-nuget-217--the-v2-feed-is-the-repositorys-address-followed-by-v2)). The clients that need it are PowerShell's
PSResourceGet and PowerShellGet and the Chocolatey CLI; the .NET CLI and nuget.exe read it too when a source is v2. There is no switch,
no v1 and no second address of the feed.

The feed serves what the clients of R-NUGET-052 send and nothing else
([Q-NUGET-223](#q-nuget-223--what-no-client-sends-is-not-served)). Paths below `<v2feed>`; "sent by" names the request each client was
seen sending on 2026-12-18 against a stand-in feed that logged every request [V-run] or that its source builds [V-doc]:

| Resource | Path below `<v2feed>` | Methods | Sent by | Requirement |
|---|---|---|---|---|
| Service document | none, and `/` | GET, HEAD | every client first; PowerShellGet 2.2.5 several times at registration | R-NUGET-040 |
| Metadata | `/$metadata` | GET, HEAD | Chocolatey CLI 2.8.0 before every search | R-NUGET-040 |
| One version | `/Packages(Id='<id>',Version='<version>')` | GET, HEAD | Chocolatey CLI's install and upgrade; NuGet.Client 7.9.1 (`V2FeedQueryBuilder`) | R-NUGET-042 |
| The versions of an ID | `/FindPackagesById()` and `/FindPackagesById`, with `id='<id>'` | GET, HEAD | PSResourceGet 1.2.0, PowerShellGet 2.2.5, Chocolatey CLI's `--all-versions`, `dotnet restore` 10.0.403 | R-NUGET-042 |
| Search | `/Search()` | GET, HEAD | `dotnet package search`, Chocolatey CLI's search, PSResourceGet's wildcard, tag and command searches, PowerShellGet's wildcard | R-NUGET-042 |
| List | `/Packages()` and `/Packages` | GET, HEAD | Chocolatey CLI's `--exact`, `info`, `outdated` and `upgrade` (`$filter=(tolower(Id) eq '<id>') and IsLatestVersion`), its search when `$metadata` failed; NuGet.Client's list | R-NUGET-042 |
| Download | `/package/<id>/<version>` | GET, HEAD | every client: PSResourceGet builds it, the others read it from the entry | R-NUGET-044 |
| Push | `/` and `/package/`, each also without its trailing slash | PUT | `/`: nuget.exe 7.9.0, `dotnet nuget push`, Chocolatey CLI; `/package/`: PSResourceGet and PowerShellGet, whose publish location is `<v2feed>/package` | R-NUGET-043 |
| Delete | `/<id>/<version>` | DELETE | `dotnet nuget delete`, `nuget delete` | R-NUGET-043 |

- **Everything else answers 404** `nuget_unknown_path` (R-NUGET-001): `GetUpdates()` (no client of R-NUGET-052 sends it: the Chocolatey
  CLI's `outdated` reads `Packages()` per ID [V-run], NuGet.Client 7.9.1 builds no such request [V-doc]), `api/v2/…` below the feed,
  which PowerShellGet 2.2.5 probes once at registration and whose 404 it ignores [V-run], the `/$count` paths (the Chocolatey CLI's
  library counts a search only for a caller of `GenericRunner.Count`, which no command of a run sent [V-doc, V-run]; PSResourceGet
  reads `$inlinecount`), and v1. A relist, which no v2 client sends, is a `POST` to the delete's address and answers 405 with
  `Allow: DELETE`, as every method a v2 resource does not take answers 405 with the methods it does (R-NUGET-001).
- **The service document** is `<service xml:base="<v2feed>/">` with the workspace `Default` and the one collection `Packages`, as the
  PowerShell Gallery's [V-live]; **`$metadata`** is the EDMX of the entity `V2FeedPackage` with exactly the properties of R-NUGET-041
  and the functions `Search` and `FindPackagesById`. The Chocolatey CLI reads `$metadata` before a search and, when it cannot, falls
  back from `Search()` to a `Packages()` query of `substringof` over `Id`, `Description` and `Tags` [V-run]; both are answered.
- **Content types** as the PowerShell Gallery, Chocolatey and nuget.org send them [V-live]: a feed and an entry
  `application/atom+xml; charset=utf-8`, the service document and `$metadata` `application/xml; charset=utf-8`.
- **IDs and versions**: an ID in a path or a query compares without case (R-NUGET-003); a version is any spelling that normalizes to the
  stored one (`0.1`, `0.1.0`, `0.1.0.0`). The answers write the ID in its declared casing.
- **Errors** are R-NUGET-002's: the status and one line of text; a `401` carries `WWW-Authenticate: Basic realm="quader"`
  (R-NUGET-050).
- **Addresses**: every URL in a v2 document is absolute, built from `<base>` and the addressed repository's `<v2feed>` (R-NUGET-001):
  `xml:base`, an entry's `id`, `content src` and `edit-media`, and the `next` link. No upstream address and no member's address appears
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-043).

Acceptance criteria:

- Unit (`nuget`, milliseconds): every row of the table matches its route, a method a resource does not take answers 405, and every
  other path below `/api/nuget/<p>/<r>/` answers 404 `nuget_unknown_path` (`TestR_NUGET_040_TheV2Routes`) naming both roots
  (`TestR_NUGET_001_AnUnknownPathAnswersWithBothRootsOfTheAddressedRepository`); the service document and `$metadata` with their
  validator (`TestR_NUGET_040_TheServiceDocumentAndTheMetadataAreServedWithAValidator`); a remote's and a virtual's queries are
  R-NUGET-045's and R-NUGET-047's tests.
- Unit (`nuget/odata`, milliseconds, golden documents of 350 bytes and 3.5 KB): the service document and `$metadata` parse as
  NuGet.Client reads them and name what the table and R-NUGET-041 name (`TestR_NUGET_040_TheServiceDocumentAndTheMetadata`).
- Integration (`nuget`, a local repository, under 2 s): a version pushed through `<feed>/package` is in `<v2feed>/FindPackagesById()`
  and one pushed through `<v2feed>/` is in `<feed>/flatcontainer/<id>/index.json` (`TestR_NUGET_040_OnePackageSetTwoProtocols`).

### R-NUGET-041 · An entry of a v2 feed
Priority: **P2** · Covers: PKG-NUGET-004

Status: **Built** but `LastEdited` (NV2-1: the entry and the feed, `Entry`, `EntryOf`, `Dependencies`, `LatestOf` and `Feed` of
[write.go](../../../internal/formats/nuget/odata/write.go), the properties' one table in
[metadata.go](../../../internal/formats/nuget/odata/metadata.go); NV2-2: an entry filled from a local repository's rows, `page` of
[v2_store.go](../../../internal/formats/nuget/v2_store.go) over `NuGetV2Entries` of
[nuget_v2.sql](../../../internal/meta/postgres/queries/nuget_v2.sql), with `Owners` and the Chocolatey elements of the metadata object
(NV2-3); NV2-5: a remote's and a virtual's entries, `answerCandidates` and `withStored` of
[handlers_v2.go](../../../internal/formats/nuget/handlers_v2.go) and `v2Keeper` of
[search_v2.go](../../../internal/formats/nuget/search_v2.go). Not built: `LastEdited`, which no column holds, so it is written `m:null`
and `LastUpdated` is the publish time).

A version is one Atom `entry` whose `m:properties` are rendered from what Quader stores of it (`nuget_version` and its `metadata`,
R-NUGET-005, R-NUGET-049), never copied from an upstream's text. The properties are the ones the clients read: NuGet.Client 7.9.1's
`V2FeedParser` [V-doc], PSResourceGet 1.2.0's `TryConvertFromXml` [V-doc] and the Chocolatey CLI 2.8.0's `info` [V-doc]:

| Property | Value |
|---|---|
| `Id` (also the Atom `title`) | the declared ID |
| `Version`, `NormalizedVersion` | the full normalized version (with build metadata), the normalized version of R-NUGET-003 ([Q-NUGET-236](#q-nuget-236--an-entry-names-its-version-in-the-normalized-forms)) |
| `Title`, `Description`, `Summary` (also the Atom `summary`, which NuGet.Client reads [V-doc]), `ReleaseNotes`, `Copyright`, `Language` | the `.nuspec`'s |
| `Authors` (also the Atom `author/name`), `Owners` | the `.nuspec`'s `authors` and `owners`, as written |
| `Tags` | the tags, separated by one space |
| `ProjectUrl`, `IconUrl`, `LicenseUrl` | the `.nuspec`'s; a licence expression's `LicenseUrl` is the one R-NUGET-009 writes into the registration |
| `RequireLicenseAcceptance`, `DevelopmentDependency`, `MinClientVersion` | the `.nuspec`'s |
| `Dependencies` | `<id>:<range>:<framework>` joined by `\|`, the range in NuGet's interval notation, the framework as the `.nuspec` names it ([Q-NUGET-235](#q-nuget-235--a-dependencys-framework-is-written-as-the-nuspec-names-it); a local package's holds no separator, R-NUGET-005), empty for a group without one; a group without dependencies `::<framework>` (as nuget.org writes it [V-live]; below) |
| `Published` | the publish time; `1900-01-01T00:00:00Z` for an unlisted version, which is how every v2 client tells one (`IsListed` of `V2FeedParser` is a year after 1901 [V-doc]) |
| `Created`, `LastEdited`, `LastUpdated` | the publish time; the time of the last unlist or relist; the later of the two |
| `IsPrerelease` | whether the version has a release label |
| `IsLatestVersion`, `IsAbsoluteLatestVersion` | whether it is the highest listed version without a release label, the highest listed version, of the versions the request may see (R-NUGET-042's `semVerLevel`) |
| `Listed` | as R-NUGET-007 sets it |
| `DownloadCount`, `VersionDownloadCount` | the ID's download count in this repository, the sum over the versions the request may read, and the version's |
| `PackageHash`, `PackageHashAlgorithm`, `PackageSize` | the SHA-512 of the stored `.nupkg` in base64 (the blob's `sha512`, [00002_storage_core.sql](../../../internal/meta/postgres/migrations/00002_storage_core.sql)), `SHA512`, its size; `m:null` for a remote's version not cached yet whose upstream named none (R-NUGET-045) |
| `GalleryDetailsUrl` | the version's page in Quader's UI |
| `PackageSourceUrl`, `ProjectSourceUrl`, `DocsUrl`, `BugTrackerUrl`, `MailingListUrl` | the Chocolatey elements of the `.nuspec` (R-NUGET-049) |
| `content` | `type="application/zip"`, `src="<v2feed>/package/<id>/<version>"` |

- A property without a value is written `m:null="true"`, as the PowerShell Gallery writes it [V-live]; a time is UTC with its zone (`Z`),
  so that a client in any zone reads the same instant.
- The documents hold no white space between elements and write the prefixes `d:` and `m:`: PSResourceGet walks an entry's children as
  elements and finds the count and the IDs by the prefixed names `m:count` and `d:Id` [V-doc].
- The group without dependencies stays in `Dependencies`, because NuGet.Client tells by it which frameworks a package supports.
  PSResourceGet 1.2.0 takes it for a package of the framework's name [V-doc], so `Install-PSResource` of a .NET library with such a group
  can fail, from nuget.org's v2 feed as well. The modules and scripts packed in the runs of 2026-12-18 carried no such group [V-run].
- Not written ([Q-NUGET-229](#q-nuget-229--the-kind-of-a-package-is-read-from-its-tags-and-files-the-galleries-own-properties-are-not-carried)):
  the PowerShell Gallery's own properties (`ItemType`, `FileList`, `GUID`, `PowerShellVersion`, `CompanyName` and the rest, read from
  a module's manifest, which Quader does not read) and the Chocolatey community repository's moderation properties (`IsApproved`,
  `PackageStatus`, `PackageTestResult…`, `PackageScanStatus`, `IsDownloadCacheAvailable` and the rest [V-live]), which are that
  repository's judgement. `choco info` and `choco search` show no moderation state through Quader; it is on the package's page at the
  community repository.

Acceptance criteria:

- Unit (`nuget/odata`, milliseconds, golden documents of 8.7 KB and 3.5 KB): an entry of a version with every member set, one of an
  unlisted version (`Published` 1900), one without a value, read back by a parser of NuGet's shape and PSResourceGet's prefixed names
  (`TestR_NUGET_041_AnEntryHoldsWhatTheClientsRead`), and `IsLatestVersion` and `IsAbsoluteLatestVersion` over a listed release, a
  listed pre-release, an unlisted higher release and a SemVer 2 version with and without `semVerLevel`
  (`TestR_NUGET_041_TheLatestVersions`).
- Unit (`nuget`, milliseconds, a feed of a few KiB): one version of a remote whose versions an exposure or the delivery rules narrow
  states the flags the list gives it (`TestR_NUGET_041_OneVersionHasTheLatestFlagsTheListGivesIt`).

### R-NUGET-042 · The queries a v2 feed answers
Priority: **P2** · Covers: PKG-NUGET-004

Status: **Built** (NV2-1: the parser, `ParseQuery`, `ParseFilter`, `ParseKey`, `NextLink` and `Order` of
[query.go](../../../internal/formats/nuget/odata/query.go) and [filter.go](../../../internal/formats/nuget/odata/filter.go); NV2-2: the
answers from a local repository's rows, [v2_store.go](../../../internal/formats/nuget/v2_store.go) over `NuGetV2VersionsOf` and
`NuGetV2VersionsAfter` of [nuget_v2.sql](../../../internal/meta/postgres/queries/nuget_v2.sql); NV2-5: a remote's and a virtual's
answers, R-NUGET-045 and R-NUGET-047).

A v2 query is read by a parser of exactly the forms the clients send
([Q-NUGET-220](#q-nuget-220--a-v2-query-is-read-by-a-parser-of-the-forms-the-clients-send-any-other-form-answers-400)) and answered
from the repository's rows; it never reaches the store as text. The forms logged on 2026-12-18 [V-run]:

| Client | Requests (`<v2feed>` left out, values as examples) |
|---|---|
| PSResourceGet 1.2.0 | `FindPackagesById()?$filter=Id eq 'QdrTiny' and IsLatestVersion eq true&$inlinecount=allpages&id='QdrTiny'`; the same with `NormalizedVersion eq '0.1.0'`; a range: `$filter=NormalizedVersion ge '0.1.0' and NormalizedVersion lt '1.0.0' and IsPrerelease eq false and Id eq 'QdrTiny'&$inlinecount=allpages&$skip=0&$orderby=NormalizedVersion desc&id='QdrTiny'`; `Search()?$filter=IsLatestVersion and startswith(Id, 'Qdr')&$inlinecount=allpages&$skip=0&$top=100`; `Search()?$filter=IsLatestVersion and substringof('PSModule', Tags) eq true and substringof('quader', Tags) eq true&$inlinecount=allpages&$skip=0&$top=6000`; `Search()?$filter=IsLatestVersion&searchTerm='tag:PSCommand_Get-QdrTiny'&$inlinecount=allpages&$skip=0&$top=6000` |
| PowerShellGet 2.2.5 | `FindPackagesById()?id='QdrTiny'&$skip=0&$top=40`; `Search()?$filter=IsLatestVersion&searchTerm='Qdr'&targetFramework=''&includePrerelease=false&$skip=0&$top=40` |
| Chocolatey CLI 2.8.0 | `Search()?$filter=IsLatestVersion&$orderby=Id&searchTerm='qdr'&targetFramework=''&includePrerelease=false&$skip=0&$top=30&semVerLevel=2.0.0` (with `--prerelease` `IsAbsoluteLatestVersion` and `includePrerelease=true`); `Packages()?$filter=(tolower(Id) eq 'qdrtiny') and IsLatestVersion&semVerLevel=2.0.0`; `FindPackagesById()?id='qdrtiny'&semVerLevel=2.0.0`; `Packages(Id='qdrtiny',Version='0.1.0')`; `Packages()?$filter=((((Id ne null) and substringof('qdr',tolower(Id))) or ((Description ne null) and substringof('qdr',tolower(Description)))) or ((Tags ne null) and substringof(' qdr ',tolower(Tags)))) and IsLatestVersion&$orderby=Id&$skip=0&$top=30&semVerLevel=2.0.0` |
| .NET CLI 10.0.403, nuget.exe 7.9.0 | `FindPackagesById()?id='qdrdep'&semVerLevel=2.0.0`; `Search()?$filter=IsLatestVersion&searchTerm='qdr'&targetFramework=''&includePrerelease=false&$skip=0&$top=20&semVerLevel=2.0.0` |

What the parser reads:

- **`$filter`**: `and`, `or` and parentheses over comparisons `eq`, `ne`, `ge`, `gt`, `le`, `lt` of a property or `tolower(<property>)`
  with a string, a boolean or `null`; `substringof('<text>', <property or tolower(property)>)`, `startswith(<property>, '<text>')` and
  `endswith(<property>, '<text>')` (PSResourceGet's `Find-PSResource '*Get'` [V-doc]), alone or compared `eq true` or `eq false`; a
  boolean property alone. Text compares without case, an ID by R-NUGET-003's rule
  ([Q-NUGET-234](#q-nuget-234--a-filter-compares-text-without-case)); `null` against a value is unequal and neither above nor below it. The properties are `Id`, `NormalizedVersion`, `Version`,
  `IsLatestVersion`, `IsAbsoluteLatestVersion`, `IsPrerelease`, `Title`, `Description` and `Tags`. `NormalizedVersion` and `Version`
  compare by NuGet's precedence (R-NUGET-003), not as text; `substringof` over `Tags` matches the space-separated tags with a space
  added before and after, so `' qdr '` finds the tag `qdr`.
- **`$orderby`**: `Id`, `Id desc` (PSResourceGet's search of all modules [V-doc]), `NormalizedVersion desc`, and either property with
  `asc`; without one, an ID's versions newest first and a search by relevance as R-NUGET-010 orders it.
- **`$skip`**, **`$top`** (above 6,000 a 400, [Q-NUGET-233](#q-nuget-233--a-top-above-6000-is-refused-not-cut)),
  **`$inlinecount`** (`allpages`: the total as `m:count`; `none`), **`$select`** (read and ignored: every property is written).
- **`id`** of `FindPackagesById` (a quoted string, `''` a quote inside it), **`searchTerm`** (the words of R-NUGET-010's search over ID,
  title, tags and description; `tag:<t>` a tag equal to `<t>`; a search by command, `tag:PSCommand_<name>`, finds a module only where its
  `.nuspec` carries that tag, because Quader reads no module manifest (Q-NUGET-229): PowerShellGet 2.2.5's publish writes the tag,
  PSResourceGet 1.2.0's did not [V-run], the PowerShell Gallery's modules carry it), **`includePrerelease`** (false when absent),
  **`semVerLevel`** (`2.0.0` makes SemVer 2 versions visible, R-NUGET-004; without it they are not: both PowerShell clients send none
  [V-run], and a module's pre-release label holds no dot, so a module is SemVer 1 [I]), **`targetFramework`** (read and ignored). `id` is
  read by `FindPackagesById` only, which needs it; `searchTerm`, `targetFramework` and `includePrerelease` by `Search()` only;
  `Packages(Id,Version)` reads `$select` alone.
- Anything else (another function, property, operator, parameter or system option such as `$expand`, or a parameter given twice)
  answers 400 `nuget_v2_query_unsupported`, whose message names the part not read; so does a `$filter` of more than 4 KiB, as sent or as
  written anew, or nested deeper than 32 parentheses, a function's included, the parser's bound.
- **Written anew**: a `next` link and a query Quader sends an upstream carry the query as the parser read it, written by Quader in one
  order and one escaping, never the client's text.
- **What answers**: `FindPackagesById` an ID's versions, the unlisted ones included, as `Packages(Id,Version)` one version listed or
  not; `Search()` and `Packages()` the listed versions only. An unknown ID is a feed without entries and `m:count` 0, an unknown version
  404 ([Q-NUGET-222](#q-nuget-222--an-unknown-id-is-an-empty-feed-an-unknown-version-404)): PSResourceGet 1.2.0 then says "could not be
  found" [V-run], NuGet.Client fails on a 404 of `FindPackagesById` [V-doc]. `Packages(Id,Version)` answers its version whatever its
  SemVer level, since the function reads no `semVerLevel`; every other function shows a SemVer 2 version only with `semVerLevel` 2.0.0,
  and `Search()` a pre-release only with `includePrerelease`.
- **How a local repository answers**: the query never reaches the store as text. The store reads the versions of the IDs the request
  can name (the key's ID, `id`, an `Id eq` of the outermost conjunction of `$filter`, the IDs R-NUGET-010's search finds for the words
  of `searchTerm`, or every ID of the repository 500 at a time), and each version is decided on in Go: the read scope of the decision
  point with the repository's patterns and the endpoint's exposure rules (R-AUTHZ-016, R-NUGET-034), so an ID the caller reads nothing
  of answers as an unknown ID; the function; a `tag:<t>` against the version's tags, equal without case; and the `$filter`. A search
  finds an ID by its latest version the request may see under `includePrerelease` and `semVerLevel`, as R-NUGET-010 decides, and then
  answers its versions. A `searchTerm` is held to R-NUGET-010's bounds (1,024 bytes, 16 terms; 400 `malformed_request` beyond them), and a request that would look at more than
  200,000 packages and versions answers 400 `malformed_request` and never a partial count (Q-NUGET-76). Only the entries of the page are then read
  whole.
- **Pages** ([Q-NUGET-221](#q-nuget-221--a-v2-answer-holds-up-to-6000-entries-when-the-client-names-the-number-and-100-when-it-does-not)):
  `$top` is honoured up to 6,000 (PSResourceGet asks for 6,000 and pages by `$skip` itself, reading `m:count` [V-doc]); without
  `$top` an answer holds 100 entries and, when more follow, a `<link rel="next">` with the next `$skip`, which every NuGet.Client
  follows [V-doc]; with `$top` the client pages itself and no link is written. The
  answer is ordered stably (the order asked, then ID and version; without `$orderby` the search's rank, then the ID, then the versions
  newest first), so a page boundary loses and repeats no entry.

Acceptance criteria:

- Unit (`nuget/odata`, milliseconds, queries of bytes): every request of the table and the forms PSResourceGet's source builds parse to
  the predicate they mean over seven versions of four IDs and read back from the query written anew, and a list of forms each answers
  `nuget_v2_query_unsupported` naming its part (`TestR_NUGET_042_TheFormsTheClientsSend`); the bounds at their edge
  (`TestR_NUGET_042_TheBounds`); the next link and the orders (`TestR_NUGET_042_TheNextLinkAndTheOrder`).
- Fuzz (`nuget/odata`, `FuzzQuery`): no panic, only `nuget_v2_query_unsupported`, and every query read is written anew to a text read
  back to the same query; a leg of `fuzz-nuget` for 30 minutes on the closing dispatch, its seeds in the unit run.
- Unit (`nuget`, milliseconds, seven versions of three IDs and 101 versions of one, in memory): each function's versions, order, latest
  flags and `$filter` over the forms of the table (`TestR_NUGET_042_TheAnswersOfALocalRepository`), the entry
  (`TestR_NUGET_041_AnEntryOfALocalVersion`), one version by its key (`TestR_NUGET_042_OneVersionByItsKey`), the read scope
  (`TestR_NUGET_042_WhatTheCallerMayNotReadIsNotThere`), the next link of an answer without `$top` followed to the end
  (`TestR_NUGET_042_AnAnswerWithoutTopPagesByANextLink`), the bounds of `searchTerm`
  (`TestR_NUGET_042_ASearchTermBeyondTheSearchBoundsIs400`) and HEAD (`TestR_NUGET_042_HeadAnswersTheHeadersOfTheGet`); the kit's
  check 35 reads `FindPackagesById` on an endpoint whose rule hides a version (`TestR_ARCH_010_Conformance`).
- Integration (`nuget`, a local repository with three IDs of a few versions, under 3 s): each request of the table answers the entries
  it should, with the literal prefixes `d:` and `m:` and no white space between elements; `$top=2` pages by `$skip` to the end with
  `m:count` and no `next` link, as PSResourceGet pages (the next link of an answer without `$top` needs 101 versions and is the unit
  test's); an unknown version 404, an option no client sends 400 and a function no client sends 404
  (`TestR_NUGET_042_TheQueriesOnALocalRepository`).

### R-NUGET-043 · Push and delete through the v2 feed
Priority: **P2** · Covers: PKG-NUGET-004, PKG-NUGET-037, PKG-NUGET-038

Status: **Built** (NV2-2: the routes `nuget.v2.push` and `nuget.v2.delete` of
[routes.go](../../../internal/formats/nuget/routes.go) on the handlers of v3's push and delete; a remote's and a virtual's by the same
handlers and the engine's routing of an upload and a delete, tested through v2 by NV2-5).

- **Push** is `PUT <v2feed>/` or `PUT <v2feed>/package/` (each also without its trailing slash), a `multipart/form-data` body whose file part is the `.nupkg` (every client
  names it `package`, file name `package.nupkg`, type `application/octet-stream`, sent with `Transfer-Encoding: chunked` [V-run]),
  ingested as R-NUGET-006 ingests a v3 push: the same checks, ownership, claims, the same answers (`201`; `409` for a version that
  exists, Q-NUGET-6). A `.snupkg` is not pushed through v2. NuGet.Client appends `/api/v2/package/` only to a source without a path
  [V-doc], which `<v2feed>` never is.
- **Delete** is `DELETE <v2feed>/<id>/<version>` (`dotnet nuget delete` and `nuget delete` with a v2 source [V-run]), with the meaning
  of R-NUGET-007's protocol delete: an unlist unless the repository's `deleteMode` is `delete` (Q-NUGET-1). Relist is not served on v2:
  a `POST` to the address answers 405 with `Allow: DELETE`.
- **The credential** is the token in `X-NuGet-ApiKey`, which every client sends on a push and a delete [V-run], or Basic as on v3
  (R-NUGET-012, R-NUGET-050); a wrong key answers 401, which the Chocolatey CLI retries four times and reports as "Invalid credentials
  specified." [V-run].
- A remote answers both as R-NUGET-006 answers a push to a remote; a virtual forwards them to its deploy target (R-NUGET-047).

Acceptance criteria:

- Integration (`nuget`, a local repository, a 2 KiB package built in the test, under 1 s): a push to each path is stored and listed, a
  second push of the version with other bytes answers 409, a push with a wrong key 401, a delete unlists and with `deleteMode: delete`
  deletes, a relist 405 (`TestR_NUGET_043_PushAndDeleteThroughV2`); the kit's check 9 raises the revision on a push to each address and
  an unlist through v2 (`TestR_ARCH_010_Conformance`); a push through a remote's v2 feed answers 405
  (`TestR_NUGET_045_TheV2FeedOfARemoteOfAV3Upstream`), and a push and a delete through a virtual's land in its deploy target
  (`TestR_NUGET_047_AVirtualsV2Feed`).

### R-NUGET-044 · Download through the v2 feed
Priority: **P2** · Covers: PKG-NUGET-004

Status: **Built** (NV2-2: the route `nuget.v2.download` on the flat container's handler, which serves a remote
and a virtual repository as it serves v3; a remote of a v2 upstream by NV2-4; NV2-5: the probe `HEAD nuget.v2.download` of
R-REPO-065 in [format.go](../../../internal/formats/nuget/format.go), and the remote's and the virtual's cases tested).

`GET` and `HEAD <v2feed>/package/<id>/<version>` answer the version's `.nupkg` as R-NUGET-008 answers it from the flat container: the
same stored item, the same headers, the same download count and the same refusals (permissions, a held, blocked or quarantined
version, the gates of the signatures and the scanning). The answer is the bytes, never a redirect: no client is sent outside Quader
([decisions.md](../../projektplan/decisions.md), the owner's rule of 2026-12-15). A remote fetches a version it has not cached as
R-NUGET-045 says; a virtual answers it from the member whose entry it served (R-NUGET-047).

Acceptance criteria:

- Integration (`nuget`, under 2 s): the bytes and the download count of one version through `<v2feed>/package/…` in two casings and two
  spellings of the version, equal to the flat container's, and the count of the downloads through both feeds in the entry
  (`TestR_NUGET_044_DownloadThroughV2`); the kit's checks 16, 19 and 28 on the route (`TestR_ARCH_010_Conformance`); a remote's
  package through `<v2feed>/package/…`, cached and not (`TestR_NUGET_045_ARemoteOfAV2Upstream`,
  `TestR_NUGET_045_TheV2FeedOfARemoteOfAV3Upstream`), and a virtual's from the member whose entry it served
  (`TestR_NUGET_047_AVirtualsV2Feed`).

### R-NUGET-045 · A remote whose upstream speaks v2, and v2 through every remote
Priority: **P2** · Covers: PKG-NUGET-004, PKG-NUGET-037, PKG-NUGET-038

Status: **Built** (NV2-4): the protocol of the upstream, what the remote reads of a v2 upstream (an ID's feed, an entry,
a package, its digest), the entry of one version
([remote_v2_entry.go](../../../internal/formats/nuget/remote_v2_entry.go)) and the v3 routes over it: [discovery.go](../../../internal/formats/nuget/remote/discovery.go) `ParseDiscovery`,
[probe_hint.go](../../../internal/formats/nuget/probe_hint.go), [remote_v2.go](../../../internal/formats/nuget/remote_v2.go),
[v2feed.go](../../../internal/formats/nuget/remote/v2feed.go), the reader [odata/read.go](../../../internal/formats/nuget/odata/read.go)
and the NuGet stub's v2 face [v2.go](../../../test/nugetstub/v2.go). Built (NV2-5): v2 through every remote,
[handlers_v2_remote.go](../../../internal/formats/nuget/handlers_v2_remote.go), the search passed through,
[search_v2.go](../../../internal/formats/nuget/search_v2.go) with `v2SearchRequest` of
[remote_v2.go](../../../internal/formats/nuget/remote_v2.go), and the listing of a feed of more pages, `recordV2Listing` there. Built (NV2-6): the mirror discovery, `MirrorMethods` of
[mirror.go](../../../internal/formats/nuget/mirror.go) and `v2MirrorPlan` of [mirror_plan.go](../../../internal/formats/nuget/mirror_plan.go).
Built (NV2-FOLLOW): what a v2 remote holds seen as a v3 remote's, `refreshV2Feed` of
[view_refresh.go](../../../internal/formats/nuget/view_refresh.go), `v2Nuspec` of
[handlers_embedded.go](../../../internal/formats/nuget/handlers_embedded.go) and `commitFill` of
[remote_fill.go](../../../internal/formats/nuget/remote_fill.go).

```mermaid
flowchart LR
  url[remote URL] -->|service document| d[Discovery V2]
  d --> p0["{id}/.v2/0.xml<br/>FindPackagesById()"]
  p0 -->|next link, URL map| pn["{id}/.v2/n.xml"]
  p0 & pn --> r[version list and registration<br/>rendered]
  p0 & pn -->|content src, URL map| pkg["{id}.{v}.nupkg<br/>redirect followed"]
  d -->|one version| en["{id}/.v2/{v}.entry.xml<br/>Packages(Id,Version)"]
  en -->|content src, URL map| pkg
  en -->|PackageHash| g[BeforeArtifact SHA-512]
  p0 & pn -->|a page held, or no such entry| g
  g --> pkg
```

**Which protocol the upstream speaks** is what its URL answers
([Q-NUGET-219](#q-nuget-219--the-upstreams-protocol-is-what-its-address-answers-not-a-setting)): the discovery document of R-NUGET-014
is the answer to the URL; a JSON service index is v3, an XML `service` document whose workspace lists the collection `Packages` is v2
(the PowerShell Gallery's and Chocolatey's [V-live]); anything else fails the fill with 502 and the connection test's stage Format with
the hint `nuget_service_index_expected`, whose message names both forms. No setting names the protocol. It is the protocol of the address
the remote has now: while that address cannot be read, what is stored from another one is served by that one's protocol, and a package that
is not stored is answered as the upstream's failure.

**What the remote reads of a v2 upstream** (NV2-4):

- An ID: `FindPackagesById()?id='<id>'&semVerLevel=2.0.0`, then every `next` link the answer names, which may page by `$skip` (the
  PowerShell Gallery, 100 entries a page [V-live]) or by `$skiptoken` without the parentheses (Chocolatey, 40 a page:
  `FindPackagesById?id='7zip.install'&$skiptoken='1758276297637','16.2.0','7zip.install'` [V-live]). A next link is followed only on the
  upstream's origin or an extra host (R-REPO-024); a page without an entry ends the feed whatever it names. The pages of an ID's feed are
  read one at a time. Of a page Quader keeps what it serves and decides by. A feed is read within 1,024 pages, 32 MiB a page and 256 MiB
  over its pages as the upstream sends them, and within 32,768 entries and 32 MiB of what is kept
  ([Q-NUGET-237](#q-nuget-237--a-v2-upstreams-feed-is-read-within-32768-entries-32-mib-and-1024-pages),
  [Q-NUGET-81120](#q-nuget-81120--a-page-of-a-v2-feed-is-reduced-when-it-is-read-and-the-bound-counts-what-is-kept)).
  An entry whose `Tags` are longer than 8 KiB is kept without the words the PowerShell Gallery writes for each command of a module
  (`PSCommand_…`, `PSCmdlet_…`, `PSFunction_…`, `PSDscResource_…`); its other tags stay. An answer of one version through a
  remote carries that version's tags whole, from the upstream's entry of it; where that entry cannot be had, and through a virtual
  repository, it carries the kept ones. A `$filter` on `Tags` of such an ID reads
  the kept tags; a search by command is the upstream's. The pages are stored as the
  upstream sent them, as the ID's upstream feed (`{lower_id}/.v2/<n>.xml`), with the format's metadata and not-found periods, the
  address of each next page as a URL-map row (R-REPO-043); the version list `{lower_id}/index.json` and the registration are rendered
  from them by the renderer of a v3 upstream's documents, so every v3 route of the remote works over a v2 upstream unchanged. A feed
  without an entry is an ID the upstream does not have: the version list and the registration answer 404. The gone rule (R-REPO-079)
  reads a first page that names no next page as every version of the ID, an empty one as none; a feed of more pages is recorded as
  every version of the ID when it is read whole (a rendering, a v2 read, a virtual's merge), once per content of its pages and
  replica (H-4206 closed). The shadowing probe of R-REPO-048 reads the first page of the ID's feed, up
  to 4 MiB of it; a longer page decides by the entries read whole: one of the ID says served, and it never says not served
  ([Q-NUGET-239](#q-nuget-239--the-shadowing-probe-of-a-v2-upstream-reads-the-first-page-of-the-ids-feed)).
- An entry: the ID from `d:Id`, else from the Atom `title` (Chocolatey writes no `d:Id` [V-live]); an entry of another ID, or whose
  version does not parse, is dropped and counted; listed is a `Published` after 1901; the dependencies from `d:Dependencies`
  (`id:range:framework|…`, and Chocolatey's `id:range:` [V-live]); `PackageHash` when `PackageHashAlgorithm` is `SHA512`; the
  descriptive properties of R-NUGET-041 until the `.nupkg` is cached, from then on the `.nuspec`'s.
- One version: a question about one version (`Packages(Id,Version)`, the digest of a package to fetch, and a `$filter` of
  `FindPackagesById()` that names the ID and one version with `eq`) is answered from a page the
  remote holds within its period, else from the upstream's own entry of that version, `Packages(Id='<id>',Version='<version>')`, one
  request of at most 2 MiB. It is stored as `{lower_id}/.v2/<version>.entry.xml` with the periods of a page, and lists no versions for the
  gone rule. An upstream that has no such entry is read by its feed; one that limits requests, refuses the credential or fails is not. A
  version the whole held feed does not name is asked by its entry too, so one published since answers at once; the entry or its 404 is kept
  for its period, and where the entry cannot be had, the held feed's word stands. The
  two latest flags of such an answer are the upstream's, neither for a version only the remote still stores; where an exposure or the
  delivery rules narrow the ID's versions and the upstream states a flag as false, the flags are decided over the feed, as a list's are
  ([Q-NUGET-66240](#q-nuget-66240--one-version-of-a-v2-upstream-is-read-from-its-own-entry-the-feed-only-where-there-is-none)).
- A package: from the entry's `content src`, kept as the package's URL-map row and asked, as every such row, only on the upstream's
  origin or an extra host ([Q-NUGET-238](#q-nuget-238--a-v2-entrys-package-address-is-judged-by-the-hosts-of-the-remote-as-every-url-map-row));
  the redirect it answers is followed to an extra host (the PowerShell Gallery to `cdn.powershellgallery.com`, Chocolatey to
  `packages.chocolatey.org` [V-live]). A package on any other host answers 502 `foreign_host_denied` and nothing is sent.
- The package's digest ([Q-NUGET-224](#q-nuget-224--a-v2-upstreams-package-hash-binds-the-fill-under-verify-if-available)): the
  entry's SHA-512 is announced to the engine (`BeforeArtifact`) and binds the fill under `integrity.checksumPolicy: verify-if-available`
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-041): a package whose bytes differ is refused with 502 and nothing
  is stored. `require` stays not applicable to the format, whose v3 upstreams announce no digest (`ChecksumRequireUnsupported`, H-35).
  Measured on 2026-12-18 [V-live]: PSReadLine 2.3.6 of the PowerShell Gallery and 7zip.install 15.14 of Chocolatey match their hash,
  PSReadLine 1.0.0.10 (2014) does not, and is refused; how many more there are was not measured. The remote's `checksumPolicy: ignore`
  serves such a version, with every other check of a digest off for that remote.
- A search: `Search()` and a `Packages()` query that fixes no ID are passed through to the upstream's `Search()` as R-NUGET-016 passes a
  v3 search through, re-written by Quader's own writer from the parsed query (never the client's text; a `Packages()` query asks with
  `includePrerelease=true`, as its answer holds every version), with `$inlinecount=allpages` and `targetFramework=''` (Chocolatey's
  `Search()` breaks its answer off, no longer XML, where it writes the next link of a search that names no `targetFramework`
  [V-live], 2026-12-19), and with the answer's entries rendered
  anew (R-NUGET-041, `content src` the remote's own; the upstream's properties, counts, latest flags and SHA-512, for a cached version
  too, as a forwarded v3 hit carries the upstream's) and kept away as R-NUGET-016 keeps a v3 hit away. An upstream's `next` link or `$skiptoken` never reaches a
  client: the remote pages by its own `$skip`, and a page the upstream answers shorter than asked while it says more follow (its
  `m:count` or its `next` link) is asked again from where the upstream's entries ended, at most 8 requests for one page
  ([Q-NUGET-240](#q-nuget-240--a-v2-search-page-asks-the-upstream-at-most-8-times)) and 64 MiB over them, inflated
  ([Q-NUGET-3840](#q-nuget-3840--the-answers-a-v2-search-page-is-filled-from-are-read-within-64-mib-together)); a page without `$top` that stays short
  writes its next link from where it ended. A client that names a `$top` above eight of the upstream's pages and pages by `$skip`, as
  PSResourceGet does with 6,000, misses the entries between: at Chocolatey's 40 entries a page, those past 320 [V-live]. The PowerShell
  Gallery answered such a query in one page of 1,725 entries [V-live], the Chocolatey CLI asks for 30 [V-run], and installing by name is
  not affected. `m:count` is the upstream's, less what the remote kept away; a remote whose caller reads row by row counts as R-NUGET-016
  does. A search the withheld-query rule holds back, an upstream that fails or answers no feed, and a remote that may not fill for the
  caller answer from what the remote holds. A replica without memory for the answer says `503 server_busy`.

**v2 through every remote** ([Q-NUGET-218](#q-nuget-218--every-remote-answers-both-protocols-whatever-its-upstream-speaks)):
a remote answers R-NUGET-040's feed whatever its upstream speaks, from one model, the upstream's versions of the ID
(`Packages(Id,Version)` of a v2 upstream: its entry, above): an ID's versions,
`Packages(Id,Version)` and a `$filter` that fixes an ID (`Id eq`, `tolower(Id) eq`) fill and read the ID as the v3 routes do (a v2
upstream's feed, a v3 upstream's registration), under the delivery rules and the exposure of the version list; a version the remote
has cached is written from its stored `.nuspec`, size and SHA-512, the upstream's listing and publish time kept, and a cached version
the upstream no longer names is still answered. A search in the protocol the upstream does not speak answers from what the remote holds
([Q-NUGET-232](#q-nuget-232--a-remotes-search-in-the-protocol-its-upstream-does-not-speak-answers-from-what-the-remote-holds)),
and a v3 search of a remote of a v2 upstream likewise: `dotnet package search` on a remote of the PowerShell Gallery, or `choco search` on
one of nuget.org, finds only the versions fetched before, while installing by ID works. An upstream's unlisting is the entry's `listed` as
the upstream states it (a v3 registration's `listed`, a v2 `Published` of 1900).

```mermaid
flowchart LR
  q[v2 query] --> id{fixes an ID?}
  id -->|yes| up[upstream's versions<br/>v2 feed or v3 registration]
  up --> st[stored .nuspec, size, SHA-512<br/>of cached versions]
  st --> e[entries, the remote's addresses]
  id -->|no| sp{upstream speaks v2?}
  sp -->|yes| fw["Search() asked again<br/>until the page is full, at most 8"]
  fw --> e
  sp -->|no| rows[the remote's rows]
  rows --> e
```

**What a remote of a v2 upstream holds** is seen as a v3 remote's (NV2-FOLLOW): every path that reads a remote's cached versions reads
them whatever the upstream speaks, from what the remote stores.

| Path | A remote of a v3 upstream | A remote of a v2 upstream |
|---|---|---|
| The rows the screens read (R-NUGET-005) | the `.nuspec` of the cached `.nupkg`, written by its fill | the same |
| The job `nuget-remote-describe` (R-NUGET-036) | queued by each fill, writes the deprecation the registration states | not queued: a v2 feed states no deprecation |
| The tab Upstream (R-NUGET-035) | the version list, the registration, the search resource | the ID's feed and `Search()` (Q-NUGET-252 to Q-NUGET-255), an answer read within 8 MiB |
| A screen's renewal (R-UI-213) | the registration index and the version list (Q-NUGET-215) | the feed's first page and each next page the remote stores; a feed of more pages read whole records every version the upstream offers ([Q-NUGET-257](#q-nuget-257--a-v2-remotes-screen-renews-every-page-of-the-feed-the-remote-stores)) |
| The `.nuspec` (R-NUGET-008) | the upstream's, cached as an item of its own (Q-NUGET-54) | the entry of the cached `.nupkg`, read out of it and never stored; a version not cached is a 404 ([Q-NUGET-256](#q-nuget-256--a-v2-remote-answers-the-nuspec-of-a-cached-version-out-of-its-nupkg)) |

**Mirror discovery** of a v2 upstream offers the method `names` alone
([Q-NUGET-227](#q-nuget-227--a-mirror-of-a-v2-upstream-discovers-by-names-only)): it has no catalog, and a listing of the PowerShell
Gallery or Chocolatey would page through every package against their limits. The plan of an ID reads the pages of its feed as the
remote does (page n+1 only when page n names it, within the same bounds) and plans every version, the unlisted ones included,
with the size its entry announces (`d:PackageSize`, the mirror bound of R-REPO-052); an ID without an entry is an empty plan.

Acceptance criteria:

- Unit (`nuget/odata`, milliseconds): the PowerShell Gallery's and Chocolatey's pages captured on 2026-12-18 (a few KiB each, cut to
  three entries) read to their entries, the ID from the title, the skiptoken link, the dependencies
  (`TestR_NUGET_045_TheUpstreamsFeedPages`); a document that is no feed, too large, too deep or with a DTD is refused
  (`TestR_NUGET_045_AnUpstreamsFeedIsReadWithinItsBounds`, the fuzz target `FuzzReadFeed`). Built.
- Unit (`nuget`, `nuget/remote`, milliseconds, in-memory upstream): the discovery of both document kinds, the hint and the requests of
  a v2 upstream (`TestR_NUGET_045_TheUpstreamsProtocol`); an entry read as a registration leaf, the ID from the title, dropped entries,
  the dependencies and the budget of one ID (`TestR_NUGET_045_AnEntryOfAV2FeedIsReadAsARegistrationLeaf`,
  `TestR_NUGET_045_TheDependenciesOfAV2Entry`, `TestR_NUGET_045_TheUpstreamsFeedIsReadWithinOneBudget`); the kept tags, the kept
  properties and the memory of one page at a time (`TestR_NUGET_045_LongTagsLoseTheWordsOfTheCommandsAlone`,
  `TestR_NUGET_045_ThePropertiesQuaderReadsAreTheOnesItKeeps`, `TestR_NUGET_045_ThePagesOfAFeedAreChargedOneAtATime`,
  `TestR_NUGET_045_TheKeptFormOfAPageIsChargedBeforeItIsWritten`); a feed longer than
  what is kept of it by every way it is read, each bound's refusal and a page read once
  (`TestR_NUGET_045_AFeedLongerThanWhatIsKeptOfItIsServed`, `TestR_NUGET_045_AVirtualRepositoryMergesALongFeed`,
  `TestR_NUGET_045_AFeedPastABoundIsRefusedWithItsFigure`, `TestR_NUGET_045_AnUnchangedPageIsReadOnce`); a filter that fixes one version and
  the whole tags of one version (`TestR_NUGET_045_AFilterThatFixesOneVersionAsksForItsEntry`,
  `TestR_NUGET_045_AnAnswerOfOneVersionCarriesItsTagsWhole`); the URL-map rows and the listing
  of a page (`TestR_NUGET_045_AFetchedPageOfAV2FeedRecordsItsNextPageAndItsPackages`); the version list and the registration over two
  pages (`TestR_NUGET_045_ARemoteOfAV2UpstreamRendersItsDocumentsFromTheFeed`); the SHA-512 announced
  (`TestR_NUGET_045_TheSHA512OfAV2EntryBindsTheFillOfItsPackage`); the shadowing probe's three answers
  (`TestR_NUGET_045_TheShadowingProbeOfAV2UpstreamReadsTheFirstPageOfTheFeed`) and a page longer than it reads
  (`TestR_NUGET_045_TheShadowingProbeReadsAPageThatIsCut`). Built.
- Integration (`nuget`, the NuGet stub's v2 face, under 15 s): the remote's v3 version list and registration over a v2 upstream of 200
  versions in pages of 40 with skiptokens, each page asked once; a package fetched before that from its entry alone; a package through its entry's address and the redirect to the second
  host; a package whose bytes differ from its hash is refused with 502 and none is stored (`TestR_NUGET_045_ARemoteOfAV2Upstream`,
  built); a push without `manage` into a local beside a v2 remote in a virtual repository answers 403 `shadows_remote_package` for an ID
  the upstream serves and is admitted for one it does not (`TestR_NUGET_045_AV2UpstreamShadowsAFirstPush`, built); a v2
  `FindPackagesById` of 200 versions from the pages the v3 routes read, a v2 search passed through counting one upstream request and
  one past the stub's cap of 40 counting two, a held version the upstream withdraws marked as no longer offered once the five
  pages are read again, and a version published since and one nobody has, each asked of the upstream once
  (`TestR_NUGET_045_ARemoteOfAV2Upstream`, built); a v2 read of a v3 upstream's ID, its
  package through the v2 address and a v2 search from what the remote holds, asking no v3 search
  (`TestR_NUGET_045_TheV2FeedOfARemoteOfAV3Upstream`, built).
- Unit (`nuget`, `nuget/odata`, milliseconds, in-memory upstream, documents of a few KiB): an ID through the v2 feed of a remote of a v2
  upstream with its hash, a cached version's stored metadata, the listing recorded once, `Packages(Id,Version)` and Chocolatey's
  `$filter` (`TestR_NUGET_045_AnIDThroughTheV2FeedOfARemoteOfAV2Upstream`); what one version asks of the upstream with the page held and
  not held, and after each kind of refusal (`TestR_NUGET_045_AFetchOfOnePackageAsksForItsEntryAlone`,
  `TestR_NUGET_045_APageHeldPastItsPeriodAnswersWhileTheUpstreamFails`), its answer with the upstream's flags and a hidden version asked
  of nobody (`TestR_NUGET_045_OneVersionThroughTheV2FeedIsTheUpstreamsEntry`), a version published after the feed was read
  (`TestR_NUGET_045_AVersionTheHeldFeedDoesNotNameIsAskedOfTheUpstream`), the address and the fill of an entry
  (`TestR_NUGET_045_AFetchedEntryIsTheOneAskedFor`); an ID of a remote of a v3 upstream
  (`TestR_NUGET_045_AnIDThroughTheV2FeedOfARemoteOfAV3Upstream`); the search passed through with the paging hidden
  (`TestR_NUGET_045_AV2SearchOfARemoteIsPassedThroughWithItsPagingHidden`), the entries the caller may not see kept away and a withheld
  query not sent (`TestR_NUGET_045_AV2SearchOfARemoteKeepsAwayWhatTheCallerMayNotSee`), a search in the other protocol from what the
  remote holds (`TestR_NUGET_045_ASearchInTheOtherProtocolAnswersFromWhatTheRemoteHolds`); the count of a search answer
  (`TestR_NUGET_045_ASearchAnswerCarriesItsCount`) and the texts of a filter (`TestR_NUGET_045_TheTextsAFilterCompares`); the stub's
  capped search (`TestR_NUGET_045_TheStubsV2SearchCapsItsPages`). Built.
- Unit (`nuget`, milliseconds, a fake upstream of a few KiB): a v2 upstream's methods are `names` alone, the feed and the listing
  unavailable without a request (`TestR_NUGET_045_AMirrorOfAV2UpstreamDiscoversByNamesAlone`); the plan from two pages of the feed,
  newest first with the unlisted and the pre-release versions and the announced sizes, an empty plan for an ID without an entry, a
  next page the upstream does not have refused (`TestR_NUGET_045_TheMirrorPlanOfAV2UpstreamIsReadFromTheFeed`). Built.
- Unit (`nuget`, milliseconds, fakes and the twin, documents and a package of a few KiB): a screen names the feed's first page and its
  renewal reads the pages the remote stores, records a feed of two pages read whole and nothing for one it does not store whole
  (`TestR_NUGET_045_AScreenOfAV2RemoteRenewsTheFeedsStoredPages`); the `.nuspec` of a cached version is its package's, with a validator,
  a HEAD and the probe, and a version not cached is a 404 that asks the upstream nothing
  (`TestR_NUGET_045_TheNuspecOfAV2RemoteIsItsCachedPackages`); a fill from a v2 upstream queues no description
  (`TestR_NUGET_036_AFillFromAV2UpstreamQueuesNoDescription`). Built.
- Integration (`nuget`, the stub's v2 face, two replicas, five pages of 40 tiny entries and a package of a few hundred bytes, about 12 s):
  a fill queues no `nuget-remote-describe`; the `.nuspec` of the cached version is the one inside its `.nupkg` and answers HEAD and 304,
  one not cached is a 404 that fetches no package; a person's screen of the version renews the five stored pages past their period, one
  request each, and shows the version the upstream withdrew as no longer offered (`TestR_NUGET_045_AV2RemoteIsSeenAsHoldingWhatItHolds`).
  Built.

### R-NUGET-046 · The PowerShell Gallery and Chocolatey's community repository as presets
Priority: **P2** · Covers: PKG-NUGET-037, PKG-NUGET-038

Status: **Built** (NV2-6): [presets.go](../../../internal/formats/nuget/presets.go), `TermsNoteChocolatey` of
[catalog.go](../../../internal/formats/catalog/catalog.go), the three texts of
[upstream-words.ts](../../../web/src/app/features/repositories/upstream/upstream-words.ts). Each preset's service document answered
200 on 2026-12-18, one request each, and passes the format's hint (`testdata/presets`). The pace: SRF-UPSTREAMPACE-1.

The format gains two upstream presets ([R-REPO-062](../repositories-and-proxy.md#r-repo-062--upstream-presets-of-a-format)); nuget.org
stays the default:

| `id` | Name | URL | Extra hosts | Requests a minute | Terms |
|---|---|---|---|---|---|
| `powershell-gallery` | PowerShell Gallery | `https://www.powershellgallery.com/api/v2/` | `cdn.powershellgallery.com`, no credential | no limit | none |
| `chocolatey` | Chocolatey community | `https://community.chocolatey.org/api/v2/` | `packages.chocolatey.org`, no credential | 15 | Chocolatey's terms, the note `chocolatey`, version `2026-06-03` |

- **The hosts** are where the packages are: both feeds redirect a download there [V-live]. Neither needs a credential.
- **The pace** ([R-REPO-3270](../repositories-and-proxy.md#r-repo-3270--the-pace-of-a-remotes-upstream-requests)). Chocolatey's preset
  carries 15 requests a minute, below the about 20 its documentation states (`UpstreamRequestsPerMinute`,
  [Q-REPO-8413](../repositories-and-proxy.md#q-repo-8413--no-remote-has-a-pace-by-default-and-a-preset-may-carry-its-upstreams)). It is the
  value in the field of a NuGet remote on that host and on the registry's page, where a person may change or empty it. What it does not
  hold: H-4199.
- **The PowerShell Gallery's Terms of Use** (last updated January 2024, read on 2026-12-18 [V-live]) restrict neither a proxy nor an
  organisation; they reserve throttling and revoking access for use that overburdens the gallery's API. No terms on the preset.
- **Chocolatey's terms** (<https://chocolatey.org/terms>, last updated 3 June 2026, read on 2026-12-18 [V-live]), section 8: from
  1 January 2027 organisations should not use the community repository directly to manage their computers, with the named exception of
  "package repository solutions that use the Chocolatey Community Repository as an "upstream" to cache packages locally"; systematic
  retrieval of data needs written permission, with the same exception. Its documentation of the community repository (read the same
  day) states rate limits of about 20 package requests a minute per address, answered with 429 for an hour, and a block without end
  for use above about 100 installs an hour on average. The preset carries the terms
  ([Q-NUGET-225](#q-nuget-225--the-chocolatey-preset-carries-chocolateys-terms-the-powershell-gallerys-none)): the note says that
  organisations are to use the community repository only through a repository that caches its packages, as this remote does, and that
  its limits count against Quader's outgoing address (H-4199); the confirmation reads "Our machines use the community repository only
  through this repository". `TermsNoteChocolatey = "chocolatey"` joins `termsNotes` in
  [catalog.go](../../../internal/formats/catalog/catalog.go) and its words `providerTermsNote`, `providerTermsLink` and
  `providerTermsConfirm` of [upstream-words.ts](../../../web/src/app/features/repositories/upstream/upstream-words.ts).
- nuget.org still answers v2 (`https://www.nuget.org/api/v2/`, [V-live]) and is no second preset: its v3 preset holds the same packages.
- **nuget.org's terms** are the "Microsoft Visual Studio Marketplace and NuGet.org Terms of Use" (<https://www.nuget.org/policies/Terms>,
  last updated December 2026, read on 2026-12-20 [V-live]); nuget.org has been under these combined terms since January 2025 (an archived
  copy of that version read the same day). No clause names caching or a proxy, and none sets a rate limit. What binds NuGet as well as the
  Marketplace: no use that overburdens a Microsoft server, which the bounded mirror answers (R-REPO-052); Offerings only "directly from
  Microsoft's publicly supported interfaces", which the v3 resources the preset reads are; and one sentence whose reach is open
  ([H-4475](#h-4475--nugetorgs-terms-name-microsofts-own-offerings-for-microsofts-products-only)). The feed and mirror ban of December 2026
  is a condition of an exception for security research, which Quader does not use, and the Marketplace-only clauses bind the VS Code
  format ([vsx.md](vsx.md)), not this one. Microsoft's own documentation recommends a feed with upstreams for supply-chain protection and
  names replicating nuget.org as a use of its catalog. No terms on the preset: R-REPO-062 asks for a note only where terms restrict a proxy
  or an organisation.
- Each preset's repository of the project `upstream` follows (R-REPO-066), switched off until a person switches it on, Chocolatey's with
  the confirmation of its terms.

Acceptance criteria:

- Unit (`nuget`, milliseconds, the two service documents of 2026-12-18, 746 bytes): the presets register with their hosts, the
  terms and the pace, and each URL's answer passes the upstream test (`TestR_NUGET_046_ThePresets`); unit (`api/v1`, under a second): `GET /api/v1/formats`
  serves them with the pace, the note admitted by the document (`TestR_NUGET_046_TheFormatListServesTheV2Presets`); web unit: the note,
  the link and the confirmation of `chocolatey` in English and German (`upstream-words.spec.ts`), and 15 in the field of the form and of the
  registry's page (`upstream-settings.spec.ts`, `upstream-registry.spec.ts`).

### R-NUGET-047 · A virtual repository's v2 feed
Priority: **P2** · Covers: PKG-NUGET-004

Status: **Built** (NV2-5): the ID's reads in [handlers_v2_virtual.go](../../../internal/formats/nuget/handlers_v2_virtual.go) over the
merged registration of R-NUGET-017, a remote member of a v2 upstream merged from its whole feed by `remoteV2MemberEntries` of
[virtual_remote.go](../../../internal/formats/nuget/virtual_remote.go) (its version list and registration asked as the first page of
`FindPackagesById`, `v2MergedPage` of [remote.go](../../../internal/formats/nuget/remote.go)); the search, `v2VirtualSearch` and
`mergeV2` of [search_v2.go](../../../internal/formats/nuget/search_v2.go); the push and the delete by the engine's routing to the
deploy target.

```mermaid
flowchart LR
  q[v2 query of the virtual] --> id{fixes an ID?}
  id -->|yes| m[merged registration<br/>R-NUGET-017]
  m --> l[local member's rows]
  m --> r3[v3 remote's registration]
  m --> r2[v2 remote's feed, every page]
  id -->|no| s["each member asked for<br/>$skip + $top entries"]
  s --> mg[first member wins an ID,<br/>exact ID first or $orderby]
  mg --> pg[the virtual's own $skip]
```

- **An ID** (`FindPackagesById`, `Packages(Id,Version)`, a `$filter` that fixes an ID): the members' versions merged as R-NUGET-017
  merges a registration: namespace claims and priority members first, then the first member that holds a version wins it; one entry per
  version; `IsLatestVersion` and `IsAbsoluteLatestVersion` over the merged listed versions; `content src` the virtual's own; the
  download from the member whose entry was served. A version is written from what its member stores of it (a local's rows, a remote's
  cached `.nuspec`), else from the remote's upstream, with the SHA-512 a v2 upstream announced.
- **A search** (`Search()`, a `Packages()` query that fixes no ID): every member's answer as R-NUGET-018 merges a v3 search (a local's
  rows, a remote's by R-NUGET-045), one entry per ID, the member order deciding a tie, an ID the `searchTerm` names whole first and a
  `$orderby` ordering the whole; each member asked for at most `$skip` + `$top` entries within R-NUGET-042's bound of 6,000; the virtual
  pages the merged answer by its own `$skip`, and `m:count` is the members' counts less the duplicates and the entries kept away that
  the merge saw, never below what it merged: a duplicate beyond the first `$skip` + `$top` entries of its member stays counted.
- **Push and delete** go to the deploy target as R-NUGET-019 forwards a v3 push; without one they answer as there.

Acceptance criteria:

- Integration (`nuget`, a virtual over a local that claims nothing and the stub's v2 remote, about 3 s with the stack's start, three
  packages of a few hundred bytes): one ID in both members merges with the local's version winning and the remote's other version
  beside it, each with its SHA-512 and downloaded through the virtual; a search pages over both asking the remote once a page; a push
  through the virtual lands in the deploy target and a delete through it unlists there (`TestR_NUGET_047_AVirtualsV2Feed`). Built.
- Unit (`nuget`, milliseconds, the merge over fakes, documents of a few KiB): the merged ID over a local and a v2 remote's two pages,
  the hash, the stored metadata and the member's listing (`TestR_NUGET_047_AnIDThroughTheV2FeedOfAVirtualRepositoryIsTheMergeOfItsMembers`);
  the merged search, its order, its own `$skip`, its count and the members' `$top`
  (`TestR_NUGET_047_AV2SearchOfAVirtualRepositoryMergesItsMembers`); a v2 member's merged documents asked as the first page of its feed
  (`TestR_NUGET_047_AV2MembersMergedDocumentsAreTheFirstPageOfItsFeed`). Built.

### R-NUGET-048 · PowerShell and Chocolatey packages: kinds, install forms and the client setup
Priority: **P2** · Covers: PKG-NUGET-037, PKG-NUGET-038

Status: **Built** (NV2-3: the kinds, `kindOf` of [view.go](../../../internal/formats/nuget/view.go) in the details and in a list's
row, `rows.IsChocolatey`; NV2-7: the clients and their templates, `v2Templates` of
[setup.go](../../../internal/formats/nuget/setup.go), the guide's v2 texts `configure-v2.md` and `install-v2.md` beside the client
branches of [guide/](../../../internal/formats/nuget/guide/), the clients and their forms in
[clients.ts](../../../web/src/app/features/setup/clients.ts); the clients' runs by R-NUGET-052, NV2-8; the Bastion's page Set up client
offers the five from the catalogue's document `formats` ([bastion.md](../bastion.md) Q-BAS-590), web unit `R-BAS-129 R-NUGET-048 …` of
`visitor.spec.ts`).

**Kinds**, added to R-NUGET-037's, read after the declared package types, in this order
([Q-NUGET-229](#q-nuget-229--the-kind-of-a-package-is-read-from-its-tags-and-files-the-galleries-own-properties-are-not-carried)):
`chocolatey` (one of the Chocolatey addresses of R-NUGET-049 stored, or one of Chocolatey's scripts in the file list of R-NUGET-039;
first, since only Chocolatey runs its scripts), `powershell-script` (the tag `PSScript`), `powershell-module` (the tag `PSModule`, which
both PowerShell clients write when they pack a module [V-run]). The tags are compared in any casing, and `PSScript` wins over `PSModule`
as PSResourceGet 1.2.0 reads them (a script is never a module, `PSResourceInfo` [V-doc]).

**Install forms**, by the server (R-API-030), the first of a client the default:

| Kind | Client tab | Forms |
|---|---|---|
| `powershell-module` | PowerShell | `Install-PSResource -Name <id> -Version <v> -Repository quader -Credential $cred`; for a repository readable without a credential without `-Credential $cred`, and also `Install-Module -Name <id> -RequiredVersion <v> -Repository quader` |
| `powershell-script` | PowerShell | as a module's; `Install-Script` in place of `Install-Module` |
| `chocolatey` | Chocolatey | `choco install <id> --version <v> --source quader -y` |

A library, a tool, a template and an SDK keep R-NUGET-037's forms, and their page offers neither PowerShell nor Chocolatey. Set up client,
which names no package, shows the two clients' forms of no kind: `Install-PSResource` (and `Install-Module` where PowerShellGet is
offered) and `choco install`
([Q-NUGET-249](#q-nuget-249--set-up-client-shows-the-v2-clients-forms-of-no-kind-a-librarys-page-offers-neither-client)).

**Set up client** gains two clients for every NuGet repository, at the main installation and at a Bastion
([bastion.md](../bastion.md) R-BAS-129, which passes the v2 feed on as the client sent it), `powershell` and `chocolatey`, whose
snippets name `<v2feed>` and carry the token only from the environment, never in a URL ([Q-NUGET-228](#q-nuget-228--powershells-client-is-psresourceget-powershellget-only-where-no-credential-is-asked)):

```powershell
Register-PSResourceRepository -Name quader -Uri https://quader.example.com/api/nuget/web/ps-all/v2 -Trusted
$cred = [pscredential]::new('quader', (ConvertTo-SecureString "$env:QUADER_TOKEN" -AsPlainText -Force))
Install-PSResource -Name Acme.Tools -Repository quader -Credential $cred
Publish-PSResource -Path ./Acme.Tools -Repository quader -ApiKey "$env:QUADER_TOKEN"
```

```powershell
choco source add --name quader --source https://quader.example.com/api/nuget/web/choco-all/v2 `
  --user quader --password "$env:QUADER_TOKEN"
choco install acme-tool --source quader -y
choco push acme-tool.1.2.3.nupkg --source https://quader.example.com/api/nuget/web/choco-all/v2 --api-key "$env:QUADER_TOKEN"
```

- The push names the repository the reader chose, as every publish snippet (R-NUGET-026); `Publish-PSResource` names the registered
  `quader`.
- For a repository readable without a credential the `$cred` line, `-Credential $cred` and `--user`/`--password` are left out, and the
  PowerShell tab adds PowerShellGet in a fold "With PowerShellGet", whose caption names `Install-Module` and `Publish-Module`:
  `Register-PSRepository -Name quader -SourceLocation <v2feed> -PublishLocation <v2feed>/package -ScriptSourceLocation <v2feed>
  -ScriptPublishLocation <v2feed>/package -InstallationPolicy Trusted`, the install form `Install-Module` (`Install-Script` for a
  script) and `Publish-Module -Path ./Acme.Tools -Repository quader -NuGetApiKey "$env:QUADER_TOKEN"`. For a repository that asks for a
  credential PowerShellGet is not offered (R-NUGET-050). Both hold also for a version page's command, which is rendered without a
  credential: a private repository's names `-Credential $cred` and offers no PowerShellGet form
  ([Q-NUGET-250](#q-nuget-250--a-version-pages-powershell-command-fits-whether-the-repository-asks-for-a-credential)).
- The URL ends in `/v2`, which PSResourceGet needs to take a repository for v2 (`GetRepoAPIVersion` reads the URL's end [V-doc]).
- The catalogue's `-NuGetApiKey <username>:<token>` and `choco apikey -k <username>:<token>` are not used: Quader's key is the token
  alone (R-NUGET-012).
- **The guide** of NuGet gains the two clients in `configure`, `authenticate`, `install` and `publish`, and the troubleshooting rows of
  their answers to a 401 and to an unknown package (R-NUGET-050). Their sections name the v2 feed and neither `nuget.config` nor the
  v3 index; the sections of lock files and of keeping a package are the .NET clients' alone.

Acceptance criteria:

- Unit (`nuget`, milliseconds): the kinds of a module, a script and a Chocolatey package (`TestR_NUGET_048_TheKinds`), their order
  (`TestR_NUGET_048_TheOrderOfTheKinds`); every form and
  snippet written for a repository with and without a credential (`TestR_NUGET_048_ThePowerShellAndChocolateyForms`); the guide's
  sections of the two clients (`TestR_NUGET_048_TheGuideOfPowerShellAndChocolatey`); kit check 8 with the guide.
- Unit (`api/v1`, milliseconds): the guide's snippets equal Set up client's for all five clients, and a page's kind asks the forms of
  that kind (`TestR_UI_049_TheNuGetGuideShowsTheSnippetsOfTheClientSetup`, `TestR_NUGET_037_TheFormsOfAKind`).
- Integration (`nuget`, under a second): a list's row marks a Chocolatey package by the rule of the format
  (`TestR_API_029_TheDataPortReadsTheViewFromPostgreSQL`).
- Web unit: the clients of each kind and the names of their forms (`clients.spec.ts`), the five clients of Set up client and the v2
  feed in Chocolatey's snippet (`client-setup.spec.ts`), a module's page with PowerShell alone and the `$cred` of Set up client
  (`package-version.spec.ts`); the snippets run unmodified in R-NUGET-052's cases.

### R-NUGET-049 · What a v2 client reads of a package is stored, and Chocolatey's scripts are said
Priority: **P2** · Covers: PKG-NUGET-038

Status: **Built** (NV2-3: the reader of [nuspec.go](../../../internal/formats/nuget/nuspec/nuspec.go), the members of
`rows.Metadata`, the scripts in the file list of [contents.go](../../../internal/formats/nuget/nupkg/contents.go), the view's members
`packageSourceUrl`, `projectSourceUrl`, `docsUrl`, `bugTrackerUrl`, `mailingListUrl` and `chocolateyScripts`; NV2-7: the version page's
links, `chocolateyLinks` of [version-metadata.ts](../../../web/src/app/views/packages/version-metadata.ts), and the note; NUGET-FOLLOW: the
description as the README, `chocolateyView` of [view.go](../../../internal/formats/nuget/view.go)).

- The ingestion of R-NUGET-005 stores the `.nuspec`'s `owners` and Chocolatey's elements `packageSourceUrl`, `projectSourceUrl`,
  `docsUrl`, `bugTrackerUrl` and `mailingListUrl` (an absolute `http` or `https` URL with a host, of at most 4 KiB each, another value
  dropped without refusing the package) in `nuget_version.metadata` (jsonb; no migration). Chocolatey's `choco pack` 2.8.0 writes them in
  the 2013/05 namespace of the `.nuspec` [V-run], which the reader accepts (every namespace below `http://schemas.microsoft.com/packaging/`).
- A version's page shows the five addresses among its links, after the source and the commit, as text links (Package source,
  Software source, Documentation, Issue tracker, Mailing list; the last two words as every format's links name them); an address that
  is no `http` or `https` address stays text. The declared owners are written into the v2 entry only: the page's owners are Quader's (R-AUTHZ-018).
- R-NUGET-039's note gains Chocolatey's scripts (`chocolateyInstall.ps1`, `chocolateyBeforeModify.ps1`, `chocolateyUninstall.ps1`
  wherever Chocolatey finds them) with their two sentences. Quader reads the names of the scripts, never their content, and does not
  change them
  ([Q-NUGET-226](#q-nuget-226--an-address-in-an-install-script-stays-the-authors-and-quader-does-not-internalize-a-package), H-4195).
- A Chocolatey package's description is Markdown: the version page renders it as the README where the package embeds none, and its
  heading and a list's row show the `.nuspec`'s summary, else the description's first paragraph
  ([Q-NUGET-254](#q-nuget-254--a-chocolatey-packages-description-is-markdown-and-shows-as-its-readme)). The descriptions of every other
  package stay plain text.

Acceptance criteria:

- Unit (`nuget/nuspec`, `nuget`, milliseconds): the elements read and bounded (`TestR_NUGET_049_TheChocolateyElements`, also a seed of
  `FuzzNuspec`), the scripts in the file list (`TestR_NUGET_039_WhatRunsWhenAProjectUsesThePackage`), the members stored and sent, the
  owners not sent (`TestR_NUGET_048_TheKinds`), the description as README and line, with and without a summary and beside an embedded
  README (`TestR_NUGET_049_AChocolateyPackagesDescriptionIsItsReadme`), the first paragraph of 15 texts
  (`TestR_NUGET_049_TheFirstParagraphOfAChocolateyDescription`).
- Web unit (`package-version.spec.ts`): the five links, the note with the Chocolatey scripts and its second sentence, choco alone
  in the panel (`R-NUGET-049 a Chocolatey package links its five addresses, …`).

### R-NUGET-050 · Credentials of the v2 clients
Priority: **P2** · Covers: PKG-NUGET-037, PKG-NUGET-038

Status: **Built** (NV2-2: the challenge of `WriteError` in [errors.go](../../../internal/formats/nuget/errors.go) and the API-key routes
of R-NUGET-043; the client cases by NV2-8).

- A read accepts what R-NUGET-012 accepts. Every v2 client sends a read first without a credential and repeats it with Basic only
  after a 401 that carries `WWW-Authenticate: Basic` [V-run: PSResourceGet 1.2.0 with `-Credential`, the Chocolatey CLI 2.8.0 with
  `source add --user --password`, the .NET CLI 10.0.403 with `packageSourceCredentials`], so each read of a repository that asks for a
  credential costs the client two requests; that is the clients' behaviour, not Quader's.
- A push and a delete carry the token in `X-NuGet-ApiKey` (R-NUGET-043); PSResourceGet sends no Basic on a push even with `-Credential`
  [V-run].
- What a client says of a 401: PSResourceGet "Response status code does not indicate success: 401 (Unauthorized). Re-run the command with
  -Credential."; the Chocolatey CLI "Failed to fetch results from V2 feed at '…' with following message : Response status code does not
  indicate success: 401 (Unauthorized)." [V-run]. The guide's troubleshooting names both.
- PowerShellGet 2.2.5 with PackageManagement 1.4.8.1 registers a repository that answers 401 but then sends no request for a find or an
  install and reports "No match was found", with or without `-Credential` [V-run]; it works against a repository readable without a
  credential, and its publish works either way. A script or a machine that runs `Install-Module` against a private repository moves to
  `Install-PSResource`; Set up client offers PowerShellGet only where it works
  ([Q-NUGET-228](#q-nuget-228--powershells-client-is-psresourceget-powershellget-only-where-no-credential-is-asked)).
- No snippet, guide or answer puts a token into a URL; the session cookie is accepted on GET and HEAD only (R-NUGET-012).

Acceptance criteria:

- Integration (`nuget`, under 1 s): a read without a credential answers 401 with the challenge, the same with Basic 200; a push with
  `X-NuGet-ApiKey` 201 (`TestR_NUGET_050_TheChallengeAndTheKey`). The clients' sides are R-NUGET-052's cases.

### R-NUGET-051 · Advisories for the packages of the PowerShell Gallery and Chocolatey
Priority: **P2** · Covers: quader-only

Status: **Built** (NV2-6): [ecosystems.go](../../../internal/formats/nuget/ecosystems.go), `vulnModeOf` of
[vuln_documents.go](../../../internal/formats/nuget/vuln_documents.go).

OSV has no ecosystem of the PowerShell Gallery or of Chocolatey (its list of ecosystems, read on 2026-12-18 [V-live]); its `NuGet`
ecosystem names packages of nuget.org. The format adds `formats.RepositoryEcosystems`
([vulnerability-scanning.md](../vulnerability-scanning.md),
[ADR-714](../../decisions.md#adr-714--the-format-contract-gains-several-osv-ecosystems-of-a-format-one-per-repository))
([Q-NUGET-230](#q-nuget-230--a-remote-of-the-powershell-gallery-or-of-chocolatey-is-matched-in-no-ecosystem)): `Ecosystems()` is
`NuGet` alone; `RepositoryEcosystem` gives a remote whose upstream is on `www.powershellgallery.com` or `community.chocolatey.org` none
(`format_not_scanned`) and every other NuGet repository `NuGet`, as today. A local or virtual repository holding modules or Chocolatey
packages is matched in `NuGet` by ID (H-4201). Such a remote serves none of Quader's NuGet advisories either: `nuget.vulnerabilityInfo:
local` is off on it, so its service index lists no `VulnerabilityInfo/6.7.0` and its registration entries carry no advisory of
nuget.org's ID ([Q-NUGET-245](#q-nuget-245--a-remote-matched-in-no-ecosystem-serves-none-of-quaders-nuget-advisories)). The v3
vulnerability resource (R-NUGET-023) has no v2 counterpart, and no v2 client asks for one; a blocked version is refused through
`<v2feed>/package/…` as through the flat container (R-NUGET-044).

Acceptance criteria:

- Unit (`nuget`, milliseconds): the ecosystem of a remote of each preset, of nuget.org and of a local repository, also in the
  catalog's entry; the service index of a remote of each preset without `VulnerabilityInfo`, nuget.org's with it
  (`TestR_NUGET_051_TheEcosystemOfARepository`).

### R-NUGET-052 · The v2 cases of the end-to-end set
Priority: **P2** · Covers: PKG-NUGET-037, PKG-NUGET-038

Status: **Built** (NV2-8): [nuget_v2_test.go](../../../test/e2e/nuget_v2_test.go), the pod of
[chocolatey-client.yaml](../../../deploy/dev/chocolatey-client.yaml) started by `chocolatey_client_up` of
[e2e.sh](../../../deploy/dev/e2e.sh), the stub's modules (`PublishModule`, `"module": true` of its control API) and its search by tag
(`v2HasTags` of [v2.go](../../../test/nugetstub/v2.go)); the Bastion forwards the v2 feed as it is sent
(`TestR_BAS_003_TheNuGetV2FeedPassesAsSent`).

Every behaviour of R-NUGET-040 to R-NUGET-051 is tested once at the cheapest tier: the queries, entries, merges, digests and
credentials by unit and integration tests with the requests as the clients send them (logged on 2026-12-18). The end-to-end cases test
what only the clients show, in the set `nuget` of the leg `e2e (nuget)`
([Q-NUGET-231](#q-nuget-231--the-v2-cases-join-the-set-nuget-and-chocolatey-runs-from-its-own-image)). PSResourceGet and Chocolatey
run on a virtual repository of their own over `nuget-e2e` (its deploy target) and a remote of the NuGet stub's v2 face
(`https://<stub>/api/v2/`), PowerShellGet on `nuget-e2e-open`, which is read without a credential (R-NUGET-050). Each case reads the
snippets of R-NUGET-048 from the client-setup API and runs them as the screen shows them; a Chocolatey snippet's lines become the CLI's
arguments, and a snippet of another shape fails the case:

| Case | Client | What it shows | Data |
|---|---|---|---|
| `TestNuGetV2PSResourceGet` | PowerShell 7.6.8 with PSResourceGet 1.2.0 (in the NuGet clients image [V-run]) | `Register-PSResourceRepository` takes the URL for v2, `Publish-PSResource` of a module, `Find-PSResource` by name and by tag, `Install-PSResource`, `Update-PSResource` after a second publish, a version of the stub's remote installed through the virtual; without `-Credential` the 401 message | a module of one function, about 2 KiB packed |
| `TestNuGetV2PowerShellGet` | PowerShellGet 2.2.5 (same image) | on a local repository read without a credential: `Register-PSRepository`, `Publish-Module`, `Find-Module`, `Install-Module` | as above |
| `TestNuGetV2Chocolatey` | Chocolatey CLI 2.8.0 (its official image, a fourth client pod) | `choco push` of a package and its dependency, `source add --user --password`, `search`, `install` (the files deployed; scripts are skipped on Linux [V-run]), `outdated` and `upgrade` after a second push, the 401 without credentials | two packages of a `.nuspec` and a one-line script, about 2 KiB each |

The client pod of Chocolatey runs `chocolatey/choco:v2.8.0-linux` by digest (`sha256:387969cdf71f529f943880b72318e8275ad1b7f48d419315255ceb3f7c7109cd`,
342,458,789 bytes compressed, 916 MB unpacked, amd64 only [V-live, V-run]); its pin joins
[versions.env](../../../tools/versions.env), and Renovate moves only its digest. The set pulls it and loads it into the control-plane node; it is
not part of the clients images that other legs load. On arm64 the image runs emulated and its Mono needs `MONO_ENV_OPTIONS=--interpreter`
[V-run]. Copying the CLI into the NuGet clients image was tried: on that image's Mono 6.8 the CLI 2.8.0 hangs after an authenticated
service document [V-run]. The NuGet stub's v2 face (`test/nugetstub`, NV2-4) serves the remote; it publishes a module (the manifest, the
script and the tag `PSModule`) and reads the tag conditions of a `Search()` `$filter`. Cost: [test-cost.md](../../developer/test-cost.md)
§ 55.

Acceptance criteria:

- The three cases pass in `e2e (nuget)` and in the nightly's `format-nuget`; the snippets of R-NUGET-048 run unmodified in them.

## Used by

"Used by" of a version's page ([api-and-ui.md](../api-and-ui.md) R-API-086, Q-API-490, [ADR-333](../../decisions.md#adr-333--the-format-contract-gains-how-a-formats-client-reads-a-dependencys-range)) holds each dependent's range against the version as NuGet's restore does
(`RangeHolds` of [dependencies.go](../../../internal/formats/nuget/dependencies.go), `Range.Resolves`): the interval notation, a bare
version an inclusive minimum, a dependency without a range any version, and a pre-release only for a range one of whose bounds is a
pre-release. Verified with the .NET SDK 10.0.403: against a feed that held only 1.5.0-beta, `[1.0,2.0)`, `1.0` and a dependency without a
range failed with NU1103 ("Unable to find a stable package"), `[1.0,2.0-0)` and `[1.0-0,2.0)` restored it. A push refuses a range NuGet
does not read (R-NUGET-004), so a stored dependency is read; a floating range is **range not read**.

## Cleanup rules

A cleanup rule ([storage.md](../storage.md) R-STOR-038, [ADR-331](../../decisions.md#adr-331--the-format-contract-gains-the-version-line-and-the-protections-of-the-cleanup-rules)) reads a NuGet version's line as its first three numbers (a missing one `0`), one line; a fourth number sorts
below the patch by the version order and forms no group of its own, and a pre-release is in its release's numbers (`VersionLine` of
[cleanup.go](../../../internal/formats/nuget/cleanup.go)). NuGet protects no version of its own. A rule removes the version's `.nupkg`,
`.nuspec` and `.snupkg` together, which deletes the version with its tombstone as a person's delete does.

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| PKG-NUGET-010 | P2 | System-wide switch for normalizing new repositories; not applicable, every NuGet repository is normalized (R-NUGET-003). |
| PKG-NUGET-012 | P2 | Custom layouts and pushes into folders. |
| PKG-NUGET-013 | P2 | Normalization migration; not applicable to Quader repositories. Importing non-normalized content from another system belongs to an import tool. |
| PKG-NUGET-015 | P2 | Maximum unique snapshots on NuGet repositories; retention belongs to the retention policies of [storage.md](../storage.md). |
| PKG-NUGET-025 | P2 | Dedicated mode for a remote whose upstream is another instance; a plain v3 remote already works (R-NUGET-014), only the upstream state check is deferred. |
| PKG-NUGET-039 | P2 | Companion command-line client wrapping nuget and dotnet; not planned. |
| PKG-NUGET-040 | Later | Steering clients to the newest version that passes curation policies. |
| PKG-NUGET-052 | P2 | Repository signatures resource and repository signing (H-36); not planned: Quader does not countersign NuGet packages ([signatures.md](../signatures.md) Q-SIG-10, Q-SIG-36). |
| PKG-NUGET-053 | P2 | Catalog resource for mirrors and indexers: Quader reads an upstream's catalog for its own mirrors (section "Mirror discovery") and its leaves for digests (R-NUGET-029), but offers none. |
| PKG-NUGET-054 | P2 | URI template resources; the README template is pulled into R-NUGET-024 (P1). |
| PKG-NUGET-056 | Later | Federated NuGet repositories (INV-5). |

## Security notes

- **No cookie on state-changing NuGet requests.** Relist is a `POST`, which a cross-site form can
  send. Because the session cookie is accepted on NuGet endpoints for GET and HEAD only and never
  on API-key endpoints (R-NUGET-012), a page in a logged-in user's browser cannot relist, unlist
  or push on the user's behalf.
- **Package-derived content.** `.nuspec`, README, license and icon responses come from untrusted
  package authors and are served from Quader's origin. They carry `X-Content-Type-Options:
  nosniff`, `Content-Security-Policy: sandbox; default-src 'none'` and
  `Cross-Origin-Resource-Policy: same-site`, set by the core so no handler can drop them
  ([architecture.md](../architecture.md) R-ARCH-007); icons are served only as `image/png` or
  `image/jpeg` after a content check. An XML document can run script in a browser through
  XHTML-namespaced elements, which the sandbox prevents. They share one origin in the MVP
  (R-ARCH-007); an optional content origin is P1 (R-ARCH-029).
- **Parser hardening.** `.nuspec` parsing rejects document type declarations and expands no
  entities; archive limits bound entries, total size and compression ratio; entry names are never
  used as filesystem paths (R-NUGET-005).
- **Unauthorized spooling.** A caller without any `deploy` grant on the repository is refused
  before the body is read (R-NUGET-005 step 5).
- **Anonymous reads hide identities.** On a repository whose artifacts are `public`, clients never send their configured
  credentials for reads, so downloads are attributed to the anonymous subject (R-NUGET-012). Repositories whose usage must be
  attributable are `internal` or `private`.
- **Dependency confusion.** A virtual repository that merges local packages with nuget.org would
  offer a public package with an internal ID and a higher version. Pin rules and namespace
  claims (R-REPO-023) apply to NuGet IDs case-insensitively through `lower_id` (R-NUGET-017,
  R-NUGET-018): the first publish of an ID claims it for its local repository
  (`local.autoClaim`), a `global` claim also makes every NuGet remote refuse the ID when addressed
  directly, and the first publish of an ID that a remote member serves needs `manage`
  (R-REPO-048). Client setup recommends one virtual source with `<clear />` (R-NUGET-026). The
  remaining exposure is tracked where the mechanism lives: IDs that no claim in effect and no pin
  rule covers, `members` claims that do not protect virtual repositories without the claiming
  repository (H-9), and deliberate shadowing, by a publish or a confirmed configuration change (H-10), in
  [repositories-and-proxy.md](../repositories-and-proxy.md). An ID prefix is reserved for its owners by a claim with owners
  (`Acme.*`, [authorization.md](../authorization.md) R-AUTHZ-018 rule 1), per repository (H-21).
- **Search terms leave the network.** With `forwardSearch` on, search terms typed by users go to
  the upstream (R-NUGET-016), except queries with a term that an exclude pattern, a claim or a pin
  rule protects, also when punctuation surrounds it (Q-NUGET-80). Free-text terms that no such
  pattern covers (`payments`, a project code name) still leave; installations for which those are
  sensitive turn forwarding off per remote. A caller whose read is decided per package or version
  learns no count of the upstream's (Q-NUGET-163).
- **Symbol probes leave the network.** Debuggers request a PDB for every loaded module. A symbol
  request whose routing name (the file name in the key) no exclude pattern, claim or pin rule
  covers, and that no local member answers, goes to the upstream symbol server and discloses the
  assembly name (R-NUGET-022, P1).
- **Upstream takedowns do not reach the cache.** When nuget.org removes an ID or a version, what the
  cache holds of it stays served on every address (R-NUGET-015, R-REPO-029, Q-REPO-494); a malicious
  package is stopped by the malware gate, the vulnerability block and the delivery rules.
- **Deleted versions stay reserved.** A hard-deleted or moved version leaves a tombstone, so nobody
  holding `deploy`, or even `overwrite`, can bring the version number back with other bytes and
  silently replace what lock files and client caches recorded (R-NUGET-006).
- **API keys are full tokens.** The value in `X-NuGet-ApiKey` is a Quader token; client setup
  recommends tokens limited to `deploy` on one repository and short-lived CI tokens
  ([ci-federation.md](../ci-federation.md)). `nuget.config` encrypts stored secrets only on
  Windows; elsewhere the instructions use environment-variable references.
- **Symbol files can disclose source.** PDBs may contain source paths and embedded source; they
  are protected by the same `read` permission as the package (R-NUGET-013).
- **Valkey never decides what a NuGet client receives.** No NuGet document, search result, symbol
  file or permission is read from Valkey (R-NUGET-031). Whoever can write under Quader's Valkey
  prefix can do two things ([architecture.md](../architecture.md) H-49):
  - hide a remote's version list, package or symbol file behind a forged negative entry, for that
    entry's checked lifetime;
  - delay collapsed fetches.

  They cannot change bytes or metadata. They also cannot make a package the upstream withdrew
  downloadable again, because the gone mark lives in PostgreSQL.
- **Forwarded search results stay in the replica.** Upstream search responses are cached only in
  each `web` replica's memory, and filtered for patterns, claims and permissions on every use
  (R-NUGET-016, Q-NUGET-8). A cached response can therefore never show a caller an ID that a claim
  or grant made since then hides.
- **Restores keep version numbers reserved.** A version published after a backup's snapshot is
  absent after a restore, and while the journal replay runs, its number stays reserved for the
  identical bytes (R-NUGET-033, Q-NUGET-10), so a rebuild cannot silently replace what clients
  cached from the old installation. A version published and deleted after the snapshot stays
  refused. Only signed entries are replayed (R-HA-054). Whoever holds the key ring can sign one that reserves a version number no version
  holds, or refuses it for every package, and nothing gives a refused number back ([H-4751](../../security/backup-and-restore.md#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies)). Two entries that name different bytes for one number leave
  it refusing every package (Q-NUGET-112). A
  restore without the journal serves again what was deleted after the snapshot and reserves nothing (H-50).
- **A v2 query is parsed, never forwarded as text** (R-NUGET-042, R-NUGET-045). A client's `$filter` reaches neither the store nor an
  upstream as it was written: the parser of the forms the clients send turns it into a predicate (bounded at 4 KiB and 32 levels of
  nesting), the store answers from rows, and a search passed through to a v2 upstream is written anew by Quader's writer. An
  upstream's `next` link or `$skiptoken` is followed only on the upstream's origin and its extra hosts and never reaches a client.
- **An install script's addresses are not Quader's** (R-NUGET-049, Q-NUGET-226). A Chocolatey package's script may download an
  installer from its vendor when it runs on the client; that download passes no Quader check (no scanning, no curation, no egress
  rule) and is not cached. The version's page says that the package runs scripts and that they may download (H-4195).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-NUGET-1 · Default meaning of a NuGet delete

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Unlist by default, hard delete per repository | The protocol `DELETE` unlists; `nuget.deleteMode: delete` turns it into a hard delete for one repository; management, UI and raw deletes are always hard | The protocol's own reading, as on the public gallery; consumers pinned to the version or restoring from lock files keep working; teams that clean CI feeds with `dotnet nuget delete` opt in per repository | One client command with two behaviors; the UI has to show which one applies |
| (b) Hard delete by default | Every protocol `DELETE` removes the version (to the trash can when it is enabled) | What the command name suggests; storage is freed at once | A routine cleanup command breaks every consumer of that version; the trash can is P1, so in the MVP the removal is final |
| (c) Protocol always unlists, no setting | Hard delete only through the management API, the UI or a raw delete | One behavior per path, nothing to configure | Scripted cleanup with the NuGet client becomes impossible and needs a second tool, while both paths need the same `delete` permission anyway |

**Choice:** (a) — the protocol `DELETE` unlists unless the repository sets `deleteMode: delete`; management, UI and raw deletes are hard deletes.

**Rationale:** Unlisting is reversible and never breaks a restore that already resolved the
version. That matters most in the MVP, where the trash can (R-STOR-022) is P1 and a hard delete
is final. A real removal stays one setting or one management call away for whoever holds `delete`.
With the tombstones of Q-NUGET-6, a hard delete leaves the version number reserved, so offering it
through the protocol cannot turn into an overwrite in two steps. (b) turns a common cleanup command
into an outage for consumers.
(c) removes the scripted cleanup path and gains no security, because both paths check the same
permission and ownership. Purging unlisted versions automatically after a period is a retention
policy ([storage.md](../storage.md)), not a delete mode. The development agent would revisit this
if users expect `dotnet nuget delete` to free storage, or if unlisted versions pile up in a way
cleanup policies cannot handle.

**Applied in the spec:** R-NUGET-007: `deleteMode: unlist` is the decided default and governs only
the protocol `DELETE`; management, UI and raw deletes are named as hard deletes; a hard delete
writes a tombstone (R-NUGET-006); unlisting an unlisted version answers 204; the UI shows the
effective mode; a criterion checks the repeated delete. The setting lives in the format member
`nuget` of the repository document (`nuget.deleteMode`), because
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-004 (Q-REPO-5) puts format
settings under a member named after the format, never under a generic name; R-NUGET-014,
R-NUGET-022 and R-NUGET-023 use the same member for `forwardSearch`, `symbolServerUrl` and
`vulnerabilityInfo`.

### Q-NUGET-2 · Metadata cache period of NuGet remotes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Revisited on 2026-10-28 after the owner added the Valkey, horizontal-scale, backup and storage-class constraints: the choice stands. Refreshes are now collapsed across replicas through the Valkey flight lock instead of a PostgreSQL lock ([architecture.md](../architecture.md) R-ARCH-033). While Valkey is unavailable, each `web` replica refreshes on its own, so an unchanged document costs up to one 304 per period per replica instead of one per remote (R-NUGET-031). Option (b), the rationale and R-NUGET-015 now say so.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 7200 s | Keep the generic default of R-REPO-024 for the service index, version lists, registrations and vulnerability data | Fewest upstream requests; same value as npm | A version released upstream stays unresolvable through Quader for up to two hours, so automated dependency-update merge requests opened minutes after a release fail CI |
| (b) 300 s as the NuGet format default | The NuGet plug-in registers 300 s for those documents; the not-found period stays 1800 s | New upstream versions resolve within five minutes. Each refresh is a conditional request collapsed across replicas through Valkey, so an unchanged document costs one 304 per period per remote; while Valkey is unavailable, one per period per `web` replica | About 24 times more revalidations of hot documents than (a); upstream latency is felt more often, bounded by the refresh timeout that serves the stale copy (R-REPO-027) |
| (c) 0 s | Revalidate on every use | Always current | Every package of every restore waits for an upstream round trip; an upstream slowdown slows every restore up to the refresh timeout |
| (d) Long period plus catalog-driven invalidation | Keep 7200 s, and let a singleton job follow the upstream's catalog resource with a cursor, dropping cached documents of IDs that changed (the pattern the NuGet implementation guide suggests for feeds that mirror nuget.org) | Freshness within the polling interval at the lowest request count per cached ID | Works only for upstreams that offer a catalog; other v3 feeds, Quader instances among them, fall back to 7200 s; a cursor, a scheduler lease and catalog parsing are new scope, and Quader consumes catalog leaves only from P1 on (R-NUGET-029) |

**Choice:** (b) — the NuGet format registers a default metadata period of 300 s and keeps 1800 s for the not-found period.

**Rationale:** A restore asks for the version list first. With (a), the time between an upstream
release and its first successful restore through Quader is up to two hours, which is exactly the
window in which update bots open merge requests. 300 s keeps that window short. The extra load is
small because refreshes are conditional, collapsed in-process and, through Valkey, across replicas
(R-REPO-026, R-ARCH-033), and mostly answered with 304. Even with Valkey down and, for example, 20
`web` replicas, a hot document costs at most 20 conditional requests per 300 s, far below one per
client, and the outage is alerted on (R-HA-057). A merged virtual entry never outlives the remote entries it was built
from (R-REPO-020), so the virtual period adds nothing. (c) puts the upstream on the critical path of
every restore and gains about five minutes of freshness. (d) is the efficient answer for nuget.org,
but it works for one kind of upstream only and needs new machinery; (b) behaves the same for every
v3 upstream and needs nothing beyond R-REPO-027. The not-found period stays at the generic 1800 s.
A version list of an existing package is never a negative entry, so the period only governs IDs
the upstream does not know: mostly internal names that no claim covers, and typos. Each expiry of
such an entry sends the name upstream again, so a shorter period would multiply that disclosure. A
public ID requested before it existed upstream becomes visible when the entry expires, or at once
after an invalidation (R-REPO-045). The development agent would revisit this if upstream request
metrics show rate limiting by the upstream, in which case (d) would be added on top of (b) for
upstreams with a catalog, or if users need newly created public IDs faster than the not-found period
allows. The same holds if the per-replica refreshes of a Valkey outage, at the replica count an
installation runs, are what draws the upstream's rate limiting.

**Applied in the spec:** R-NUGET-001 lists the 300 s and 1800 s defaults in the format
registration; R-NUGET-015 states the period, the documents it covers and the conditional refresh,
and gains an acceptance criterion for upstream changes within 300 s.
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-024 and R-REPO-027 list the
300 s NuGet default as well (Q-REPO-2). Revisited on 2026-10-28: R-NUGET-015 names the Valkey
flight lock and the per-replica cost while Valkey is unavailable, and its criteria state that
they assume Valkey; R-NUGET-031 holds the degraded bounds and their criteria.

### Q-NUGET-3 · Non-ASCII package IDs

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) ASCII on push, upstream IDs pass through | IDs entering a local repository follow NuGet's ID rule restricted to ASCII (the set nuget.org now enforces); IDs of cached upstream packages follow NuGet's general Unicode rule, keyed by the client's lowercased request path, identity checked by Unicode simple case folding | The rule nuget.org applies to every push and `dotnet pack` warns about; legacy public packages stay restorable; Quader never lowercases a non-ASCII ID itself | Two ID rules in the plug-in; a cached legacy ID cannot be copied into a local repository |
| (b) NuGet's full Unicode rule everywhere | Unicode IDs on push too, with lowercasing that matches .NET's invariant culture | Accepts everything an older client packs | Quader would have to reproduce .NET's case tables across runtimes; it creates exactly the IDs the ecosystem is retiring for security reasons |
| (c) ASCII everywhere | Cache fills of packages outside the ASCII set fail | One rule, simplest code | About 119 legacy IDs that nuget.org still serves become unrestorable through Quader: a client-compatibility regression with no security gain |

**Choice:** (a) — ASCII-restricted IDs for everything that enters a local repository; upstream IDs pass through under NuGet's general rule, keyed by the client's lowercased request path.

**Rationale:** The question is settled by the ecosystem itself. nuget.org has required the
restricted ASCII set for new IDs since 2026-06-15 and refuses every non-conforming push since
2026-07-15, and `dotnet pack` warns from .NET 11 on (NU5052), for Quader's reason: lowercasing
differs between .NET Framework, modern .NET, Windows and Linux, so two visibly different IDs can
map to one URL
([NU5052](https://learn.microsoft.com/en-us/dotnet/core/compatibility/sdk/11/nuget-pack-nu5052-packageid),
[announcement](https://github.com/NuGet/Announcements/issues/75)). (b) would rebuild that hazard
inside Quader. (c) breaks restores of the roughly 119 legacy IDs, which the announcement says remain
available. Under (a), Quader never has to lowercase a non-ASCII ID: a cached package is keyed by
the path the client built, and the declared ID is only compared with it. A mismatch fails closed
with 502, so a case-table difference can make a legacy package unrestorable but cannot make one
ID reach another package's row or grant. Two clients that lowercase a legacy ID differently can at
worst create two cache rows for one upstream package; the bytes are still stored once (INV-4). Where
the two sources disagree (the announcement's expression admits `_` only as the first character,
NU5052 anywhere), Quader follows NU5052, the rule the SDK applies when packing. The development
agent would revisit this if nuget.org retires the legacy IDs (then (c) would suffice), or if a
legacy ID fails the identity check in practice.

**Applied in the spec:** R-NUGET-003 splits the ID rules into a local rule and an upstream rule
(including the .NET definition of `\w`, which Go's `regexp` does not provide), states the dates and
the `_` reading, defines `lower_id` for both, holds dependency IDs to the upstream rule and forbids
copying non-conforming cached IDs into local repositories; R-NUGET-005 step 4 selects the rule and
validates dependency IDs; R-NUGET-009 omits the optional dependency `registration` URL for a
non-ASCII dependency ID, so Quader never lowercases one; R-NUGET-015 compares the declared ID by
Unicode simple case folding; R-NUGET-003 gains criteria for a refused non-ASCII push and a restored
legacy ID.

### Q-NUGET-4 · Forwarding search to the upstream

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Forward by default | Remote search forwards every query to the upstream; `forwardSearch: false` per remote turns it off | Visual Studio's browse tab and `dotnet package search` find public packages that nobody restored yet | Every query leaves the network, including queries for internal package names typed into a virtual repository's search |
| (b) Cache-only by default | Remote search shows only packages someone already restored | No search term leaves the network | Discovery of public packages through Quader does not work out of the box; developers bypass Quader and add nuget.org as a source, which reopens dependency confusion |
| (c) Forward by default, withhold protected queries | As (a), but a query is answered from the cache only when one of its terms names an ID that an exclude pattern, a claim or a pin rule keeps away from that remote | Discovery works; queries for the organization's own namespaces stay inside; reuses the routing decision that already exists | Free-text terms outside protected namespaces still leave; slightly more logic than (a) |

**Choice:** (c) — forward by default, switchable per remote, and never forward a query with a term that an exclude pattern, claim or pin rule protects.

**Rationale:** Search is how developers discover public packages, and a cache-only search pushes
them to add nuget.org directly as a second source, the setup the client instructions warn against
(R-NUGET-026). Forwarding queries for claimed or excluded names discloses exactly the names the
administrator has marked as internal, and gains nothing: R-NUGET-018 removes remote results for
claimed and pinned IDs anyway. (c) closes that leak with the in-memory claim trie that resolution
already uses, at the cost of one function. The residual exposure (free-text terms such as a project
code name) is named in the Security notes, and `forwardSearch: false` remains for installations
that need more. The development agent would revisit this if users report missing public results
for withheld queries, or if a deployment needs forwarding off by default.

**Applied in the spec:** R-NUGET-014 sets `nuget.forwardSearch: true` as the per-remote default;
R-NUGET-016 gains the withheld-query rule and two criteria; R-NUGET-018 applies it per virtual
repository; R-NUGET-028 adds the counter `quader_nuget_search_withheld_total`; the Security notes
describe what still leaves the network.

### Q-NUGET-5 · ID casing on later pushes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) First casing is the display name | Any casing is accepted; the version that created the package fixes the display name; each version keeps its own casing in its catalog entry | Stable display; matches NuGet's case-insensitive IDs; no push is refused for casing | A deliberate casing correction does not change the display name |
| (b) Refuse other casing | A push whose ID casing differs from the stored one answers 409 | One casing everywhere | Blocks a legitimate casing correction for no protocol reason; CI fails on a cosmetic difference |
| (c) Highest version's casing is the display name | The display name follows the casing of the highest stored version | A casing correction takes effect with the next release; backports of older versions do not flip it | The display name becomes a derived value that changes on delete and unlist; a single mis-cased release renames the package in every search result |

**Choice:** (a) — accept any casing; the version that created the package fixes its display name.

**Rationale:** NuGet treats IDs case-insensitively, so only the display is at stake. (a) keeps it
stable and costs nothing. (b) refuses valid packages. (c) adds a recomputation on every version
change for a cosmetic gain. A fourth variant, "the latest push defines the display name", was not
listed because every backport push would flip the casing in search results. Each version's catalog
entry still shows the casing its `.nuspec` declares, so clients see the corrected casing for new
versions. The development agent would revisit this if package owners ask for casing corrections; a
management operation that changes the display name would then be the smallest addition.

**Applied in the spec:** R-NUGET-003 states that the display name comes from the version that
created the `packages` row and does not change on later pushes, and gains an acceptance criterion
for a push in other casing.

**Revisited** on 2026-12-27: the display name of the package stays the first casing; what a search shows is the ID its latest visible
version declares ([Q-NUGET-27250](#q-nuget-27250--a-search-shows-the-id-as-the-latest-version-the-caller-may-read-declares-it)).

### Q-NUGET-6 · Overwriting an existing version

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Revisited on 2026-10-28 after the owner added the Valkey, horizontal-scale, backup and storage-class constraints: the choice moves from (c) to (d). Requests now reach replicas at random, and replicas are drained and replaced at any time. The NuGet clients repeat a push on their own after a transport failure (R-NUGET-032). Under (c), a repeat whose first attempt had committed failed with 409, so a lost answer failed a CI job although its package was stored. Under (d), a protocol push of the identical `.nupkg` to a stored version answers 201 without change; everything else of (c) stays. A restore's effect on version numbers is the separate question Q-NUGET-10.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Immutable while stored | A repeated push answers 409; after a hard delete the version number is free again | Simple; no extra table | Delete and re-push replace a version in two steps: client caches and lock files that recorded the old bytes silently diverge or fail |
| (b) Opt-in overwrite | A per-repository setting lets callers with `overwrite` replace a version | Convenient for scratch feeds that reuse versions | NuGet clients cache by ID and version in the global packages folder and lock files record content hashes, so a replaced package diverges between machines; the implementation guide forbids modifying packages because lock files and signature validation report changed bytes as tampering |
| (c) Immutable for good, with tombstones | A repeated push answers 409; every removal of a version from a local repository (hard delete, raw delete, move, cleanup) leaves a tombstone, so the number never returns with other bytes; restoring from the trash can brings the original back | One ID and version mean one content forever, as for npm (R-NPM-008); hard delete through the protocol becomes safe to offer | A version deleted by mistake cannot be pushed again after the trash can was purged (in the MVP, which has no trash can, at once); the next version number has to be used; tombstone rows accumulate with every cleanup deletion and are never purged (one small row per version); a client's automatic repeat of a push whose answer was lost after the commit fails with 409 |
| (d) (c), and a repeated protocol push of identical bytes succeeds | As (c), but `PUT <feed>/package` with the `.nupkg` already stored for that version (same SHA-256) answers 201 and changes nothing. Other bytes still answer 409. A tombstone still refuses identical bytes, except a `reserved` one (Q-NUGET-10). Raw deploy and upload keep 409. | Every guarantee of (c). A push stays safe to repeat across drains, crashes and network failures, which is the case the clients' own retry exists for. | A second principal holding `deploy` and ownership on the ID gets 201 for bytes someone else pushed (it learns nothing it did not already have); two answers for "already there", depending on the bytes |

**Choice:** (d) — versions are immutable for the lifetime of the repository; every removal, a move included, leaves a tombstone, and only a trash-can restore brings a version back; a protocol push of the identical bytes of a stored version answers 201 without change.

**Rationale:** (b) breaks what every NuGet client relies on: the global packages folder and lock
files treat one ID and version as one content. (a) still lets anyone with `deploy` and `delete`
achieve the same effect in two steps, which defeats immutability as a supply-chain property. (c)
makes "same ID and version, same bytes" hold per repository, matches the npm rule (R-NPM-008), and
costs one small table and one lookup in the commit transaction. A move writes a tombstone too:
clients of the source repository may have cached the version, so a rebuilt version under the same
number there would diverge exactly as after a delete. Development feeds get unique versions from
pre-release counters instead. INV-9's `overwrite` action has no effect on NuGet repositories, which
R-AUTHZ-006 allows. As on the npm page (Q-NPM-8, decided without a purge), no operation purges a
tombstone and a push of identical bytes against a tombstone is refused.

(d) adds one case. The dotnet CLI and nuget.exe try a push up to three times on a 5xx answer or a
transport exception, and build each attempt from the same file (R-NUGET-032, read in the
NuGet.Client sources). The answer to a committed push can be lost in several ways: R-ARCH-024
avoids it for a drain, but a crash, a node loss, a network failure or a commit that overruns the
shutdown margin still lose it. The automatic repeat then carries exactly the stored bytes. Under (c)
it fails with 409, and the CI job fails although the package is stored. Drains and pod
replacements are routine under the owner's constraints, and R-ARCH-024 protects a push only within
its shutdown margin; every loss that remains would surface as a failed job. Answering 201 for
identical bytes keeps "one ID and version, one content" intact, because nothing changes. A
tombstone still refuses them, because a deletion is a decision that a push must not undo. Raw
deploy and upload keep 409: no client repeats them on its own, and their existing-path rules belong
to [storage.md](../storage.md).

The development agent would revisit this if an import from another system needs to reuse deleted
version numbers, or if tombstone growth from cleanup policies becomes measurable; a
system-administrator-only, audited purge would be the addition then, for both formats at once. It
would also revisit (d) if users rely on 409 to detect that a pipeline re-ran with an unchanged
package.

**Applied in the spec:** R-NUGET-006 states lifetime immutability with the codes
`nuget_version_exists` and `nuget_version_deleted`, defines tombstones (which removals write them,
a move included; that they survive the trash can; that only a restore or deleting the repository
removes them; that identical bytes are refused too), adds the `nuget_tombstone` table, the locking
that orders a push against a concurrent delete, and acceptance criteria for a hard delete and a
move; R-NUGET-005 reports copy and move conflicts per item with the same codes (identical bytes
count as `unchanged`, R-STOR-019) and writes the source tombstone on a move; R-NUGET-007 (hard
delete) refers to it; the Security notes gain "Deleted versions stay reserved". Revisited on
2026-10-28 (option (d)): R-NUGET-006 answers a protocol push of a stored version's identical bytes
with 201 and no change, splits the 409 cases, and rewrites the concurrency rule and two criteria;
the response table lists the new outcome; R-NUGET-028 adds `quader_nuget_push_replayed_total`;
R-NUGET-032 states the client retry behavior this rests on and tests a push whose answer was lost
after the commit.

### Q-NUGET-7 · Patterns and repository-level upstream documents

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Package-less requests admitted; symbol files get a routing name | The upstream service index, vulnerability documents, search and autocomplete are repository-level and admitted (R-REPO-005); a symbol request carries the file name of its key without the extension as routing name, so exclude patterns, claims and pin rules apply to it | Follows the name patterns of R-REPO-005; a restricted remote keeps discovering its upstream; internal assembly names are not probed upstream when their namespace is protected | Assembly names that no protecting pattern covers still reach the upstream symbol server |
| (b) Package-less requests admitted; symbol requests filtered by their own patterns | As (a) for documents, but symbol requests carry no routing name; each remote gets separate symbol include and exclude patterns (`nuget.symbolIncludePatterns`, `nuget.symbolExcludePatterns`) matched against the file name in the key | Exact control where assembly names and package IDs differ | A second pattern list per remote that administrators must keep in step with the package patterns; claims and pin rules, which protect internal names in virtual repositories without per-remote configuration, never reach symbol requests; with the lists empty, every internal assembly name is probed upstream as in (c) |
| (c) All package-less requests admitted, symbol files included | Symbol requests are repository-level like the service index | Simplest | A debugger probes every configured symbol location for every module it loads, so internal assembly names go to the public symbol server in every debugging session through a virtual repository with a nuget.org remote |

**Choice:** (a) — requests that name no package are admitted, and symbol requests carry a routing name derived from the file name in the symbol key so patterns, claims and pin rules protect them.

**Rationale:** Name patterns are already the rule for NuGet (R-REPO-005), and they admit requests
that concern no package, which settles the service index and vulnerability documents. Path
patterns on every canonical path are not an option on this page: R-REPO-005 rules them out for
NuGet, and they would make a remote restricted to `Newtonsoft.*` unable to read its upstream's
service index. The remaining question was symbol files. Debuggers ask for a PDB for every module,
internal ones included, and SDK projects name the package after the assembly by default
([pack target](https://learn.microsoft.com/en-us/nuget/reference/msbuild-targets#pack-target)). A
routing name taken from the file name in the key therefore lets the patterns and claims that protect
`Acme.*` packages also protect `Acme.*` assemblies, with no new configuration. (b) gives finer
control, but its protection starts only when an administrator maintains a second list per remote,
and claims and pin rules never reach it; (c) sends every internal assembly name upstream. The
routing name is taken from the key's first segment without its last extension, not only from keys
ending in `.pdb`, because debuggers also send compressed (`.pd_`) and pointer probes and may ask a
configured symbol server for binaries; a rule limited to `.pdb` keys would leave those shapes
without a name and forward them unprotected. The routing name does not change authorization: upstream symbol files stay
repository-level for permissions. The development agent would revisit this if assembly and package
names diverge widely in practice, in which case the symbol patterns of (b) would be added on top of
the routing name, not instead of it.

**Applied in the spec:** R-NUGET-001 names pattern subject `name` and the symbol routing name;
R-NUGET-005 replaces the path pattern `acme.*/**` with the name pattern `Acme.*`; R-NUGET-015 marks
package-less documents repository-level, defines the routing name for every symbol key shape and
updates its pattern criteria; R-NUGET-022 replaces the `.symbols/**` rule and gains a criterion; the
Security notes name the residual symbol-probe disclosure.

### Q-NUGET-8 · Forwarded search results across replicas

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NUGET-016 caches the upstream's answers to forwarded searches for `remote_result_ttl` (60 s). The
load is now spread over n `web` replicas at random (INV-12), so a per-replica cache hits about 1/n
as often for one user's consecutive pages. The upstream may then see up to n requests per distinct
query and period. Valkey must not hold content that Quader serves ([architecture.md](../architecture.md)
Q-ARCH-16), and its values are limited to 1 KiB (R-ARCH-030).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Per-replica cache, registered and bounded | A registered in-process cache per `web` replica holds the upstream response as received; patterns, claims, pin rules, permissions and URL rewriting apply on every use | No shared state and nothing served from Valkey. INV-18 holds: any replica may answer from its copy or ask the upstream, within the same period. Claim and grant changes act on cached results at once. | The hit rate falls with the replica count; the upstream sees at most n × distinct queries per period |
| (b) Shared cache in Valkey | One copy per query for all replicas | One upstream request per query and period | Search results are served content. A writer to Valkey could inject package IDs, download counts or `verified` flags into the list developers choose from (Q-ARCH-16), which would need an integrity MAC under a key Valkey never sees. A page of up to 1000 results exceeds the 1 KiB value limit of R-ARCH-030. |
| (c) Shared cache in PostgreSQL | An unlogged table of responses with a cleanup job | One upstream request per query and period; not served from Valkey | A write per distinct query on the system of record, for data that is worthless after a minute |
| (d) No cache | Every search is forwarded | Simplest; always current | Every search and every page that Visual Studio's browse tab loads reaches the upstream, and an upstream slowdown slows every search |

**Choice:** (a) — forwarded search results are cached in each `web` replica's memory, unfiltered, and filtered on every use; nothing is shared through Valkey or PostgreSQL.

**Rationale:**
- (b) would make Valkey part of what developers pick packages from, the line Q-ARCH-16 drew, and
  its values could not even hold a full result page.
- (c) puts disposable write load on the system of record, which the move of the negative cache to
  Valkey has just taken off it.
- The upstream cost of (a) is bounded by n × distinct queries per minute, and for the default
  upstream it hits no documented rate limit. Microsoft's rate-limit page names nuget.org's v3
  search as "not rate limited currently" (page last updated in 2020,
  [rate limits](https://learn.microsoft.com/en-us/nuget/api/rate-limits)).
- Keeping the entry unfiltered and filtering on every use makes a new claim protect cached results
  as soon as the replica applies it, which (b) and (c) would need as well.
- (d) gives up the hits that (a) still has for popular queries across many users, for no gain in
  correctness.
- The development agent would revisit this if `quader_nuget_search_forward_failures_total` shows the
  upstream answering 429 to forwarded searches, or if an upstream other than nuget.org suffers from
  the per-replica fan-out. (b) with a MAC on each entry, and pages split below the value limit, is
  then the next step.

**Applied in the spec:** R-NUGET-016: the cache is the registered core cache `nuget_remote_search`
with the new key `nuget.search.remote_result_cache_bytes`, holds unfiltered upstream responses,
filters and rewrites on every use, is flushed by repository configuration changes, and is
named as the plug-in's per-replica state; it gains a criterion for a claim that hides cached results.
R-NUGET-030 lists it. R-NUGET-028: its metrics come from the core cache. Security notes: "Forwarded
search results stay in the replica". Cross-page: a row in [architecture.md](../architecture.md)
R-ARCH-032's state table.

### Q-NUGET-9 · ETags of rendered documents on replicas of different releases

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NUGET-002 gave rendered documents a strong ETag derived from `rev_seq` or the stored upstream
digest, the hive and the base URL. Requests now reach any replica at random, including replicas of
the previous release during every rolling upgrade (R-ARCH-025). The gzip hives also send the same
value with and without content coding. RFC 9110 calls a validator weak if it is shared by
representations with different bytes, naming gzip explicitly
([section 8.8.1](https://www.rfc-editor.org/rfc/rfc9110#section-8.8.1)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Strong ETag from the inputs, as before | `rev_seq` or digest, hive, base URL | No change | Wrong by RFC 9110 for the gzip hives. During every rolling upgrade, N and N-1 may render different bytes under one strong value, and a cache that combines ranges or trusts byte equality is misled. |
| (b) Strong ETag that also covers content coding and Quader release | As (a), plus the coding and the release version | Strictly correct | Every upgrade turns every cached validator stale. During a rollout the value differs between replicas, so roughly every second conditional request answers 200. |
| (c) Weak ETag `W/"…"` over a render version and the inputs | The plug-in's render version, `rev_seq` or digest, hive, base URL; for virtual documents the member fingerprint, every local member's `rev_seq` and every remote input's digest | `If-None-Match` uses the weak comparison, so 304s keep working across replicas, codings and releases. A release that must invalidate documents raises the render version. | Clients cannot use the value for `Range` with `If-Range`, which no NuGet client does on metadata. Someone has to remember to raise the render version when a fix must reach cached documents. |
| (d) No ETag on rendered documents | — | Simplest | Proxies and scripts lose 304s; every revalidation transfers the whole document |

**Choice:** (c) — rendered NuGet documents carry a weak ETag over a render version and their inputs; stored files keep the strong, content-addressed ETag.

**Rationale:**
- A weak validator says "semantically the same", which is exactly what holds when two replicas
  render one package's rows, whatever their release and coding.
- 304s are what the ETag is for here. RFC 9110 evaluates `If-None-Match` with the weak comparison
  ([section 13.1.2](https://www.rfc-editor.org/rfc/rfc9110#section-13.1.2)), so (c) keeps them at
  the cost of nothing a NuGet client uses.
- (b) is correct but throws the 304s away at every upgrade and during every rollout.
- Writing out the inputs of a virtual document's value fixes an ambiguity of the earlier text: a
  value over the member fingerprint alone would have answered 304 after a push to a local member.
  R-REPO-020's fingerprint covers permission filtering only, so the value takes it after the pin
  rules and claims of R-NUGET-017; otherwise a new claim, which removes a remote member's versions
  without any push, would have answered 304 with the old version list.
- Package files keep their strong ETags, because resuming a download needs them (R-STOR-012).
- The development agent would revisit this if a client or proxy in use mishandles weak ETags on
  JSON documents. (b) is the fallback.

**Applied in the spec:** R-NUGET-002: weak ETags for rendered documents, their inputs including
those of virtual documents (the member fingerprint after pin rules and claims) and of the service
index (from P1 also the inputs of the vulnerability entry), the same value for both codings,
`Vary: Accept-Encoding` on the gzip hives, the render version; three new criteria. R-NUGET-030: the
same-answer rule and its criterion across three replicas. R-NUGET-033: ETags after a restore.

### Q-NUGET-10 · Versions changed after a backup's snapshot

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Amended on
2026-12-22** (package JOURNAL-NUGET): (b) stands for a number the restored database does not hold. A version it holds is no longer left and
reported `revived`; its files follow the platform's journal into the trash can and back
([Q-NUGET-259](#q-nuget-259--nugets-files-follow-the-platforms-journal-and-its-own-events-decide-only-numbers-without-a-file)). What stood
against (c), that nothing undoes a forged deletion, ended with the trash can.

A restore (INV-19, MVP) returns an installation to its backup's snapshot. Versions pushed after the
snapshot are gone, and their numbers have no tombstone. A pipeline that runs again then pushes the
same number, generally with other bytes, which breaks the promise of Q-NUGET-6 for every client that
fetched the old bytes. Versions deleted after the snapshot come back. The revocation journal
([ha-and-helm.md](../ha-and-helm.md) R-HA-054) already records chosen audit events outside
PostgreSQL and replays them after every restore (R-BAK-024).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Accept the snapshot as it is | Nothing is journaled; the gap is documented | No new mechanism | A rebuilt version reuses a number that clients already resolved. Projects with lock files fail with a content-hash mismatch; others silently use different bytes on different machines. |
| (b) Journal additions and removals; replay reserves lost numbers and reports revived versions | Additions and removals on local NuGet repositories are journaled. Replay writes a `reserved` tombstone for each version that entered after the snapshot and is absent now; it admits only the journaled SHA-512. A removal of a version that is absent turns or writes its tombstone into `removed`; a removal of a version that is present is reported as `revived`, not applied. | Q-NUGET-6 holds across a restore, including for a version published and deleted after the snapshot. A pipeline that rebuilds byte-identically restores the version, and any other build takes a new number. Replay only restricts, so a forged entry cannot add or change content. Reuses an existing mechanism, with one table row on R-HA-054. | One journal object per push or delete; a forged entry can reserve a number for good; revived versions stay until an administrator acts; nothing is reserved when the replay does not run (journal skipped or disabled, entries not yet shipped) (H-50) |
| (c) As (b), and replay deletes revived versions again | Removals are applied | No revived versions | Whoever holds the runtime object-store credential could forge entries that delete package versions during a restore and tombstone their numbers. The MVP has no trash can to undo that (R-STOR-022, P1); R-HA-054 disables principals instead of deleting them for the same reason. |
| (d) Recover lost versions from the old blob store | The restore copies post-snapshot packages from the source bucket | Nothing is lost | The source may be what was lost, and INV-19 restores into an empty installation; it would need the old database to know what to copy |

**Choice:** (b) — publishes and deletions on local NuGet repositories are journaled; replay reserves the numbers of lost versions for their exact bytes and reports revived versions without deleting them. Since 2026-12-22 the second half is Q-NUGET-259's.

**Rationale:**
- Restore is an MVP operation now, so the window in which a lost version number is reused is no
  longer an edge case.
- NuGet clients treat one ID and version as one content in the global packages folder and in lock
  files. A reused number is therefore worse than a missing one: a missing version fails loudly with
  404, while a reused one fails with a hash mismatch or not at all.
- Since .NET 11, `dotnet pack` builds byte-identical packages when the timestamp is fixed
  ([deterministic packages](https://learn.microsoft.com/en-us/nuget/create-packages/deterministic-packages)),
  so admitting the journaled SHA-512 lets reproducible pipelines restore what was lost.
- (c) would let a forged entry delete package versions and tombstone their numbers, and nothing in
  the MVP undoes that. Where R-HA-054 removes principals, it disables them rather than deleting
  them so that a forged entry stays reversible; a NuGet version has no such reversible state
  before the trash can exists.
- The cost of a forged entry under (b) is a reserved number, which availability alone pays. The
  runtime object-store credential needed to forge one can already delete blobs.
- npm answers the removal half the same way since [formats/npm.md](npm.md) Q-NPM-134. It reserves no
  number that was only published (npm's H-51).

**Applied in the spec:** R-NUGET-033: the export classes, the journal entry, the replay table
(including removals of absent versions, so a version published and deleted after the snapshot
stays refused) and criteria; R-NUGET-006: the `reserved` tombstone kind, the code
`nuget_version_reserved` and the identical-bytes exception; R-NUGET-007: a delete in `delete` mode
turns a `reserved` tombstone into `removed`; R-NUGET-028: the journal flag; the Security notes;
H-50. Cross-page: [ha-and-helm.md](../ha-and-helm.md) R-HA-054 (a row for these events), [operations-and-observability.md](../operations-and-observability.md) R-OPS-014
(a journal flag that only NuGet's producer fills for these shared event types).

### Q-NUGET-11 · Where symbol indexing runs

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NUGET-021 (P1) indexed symbol packages at push time. That means extracting every PDB, writing it to
object storage and computing its key and checksum before the 201. Pushes now run on `web` replicas
that may be drained at any time. R-ARCH-024 keeps a push from being cut between its commit and its
status line only for work bounded by P-11 (1 s plus size ÷ 150 MiB/s). It also moves work that
outlasts a request to jobs on the `worker` role (R-ARCH-001).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) In the symbol push request | Extract, key and checksum before the 201 | A key is servable as soon as the push returns | After the body has arrived, the push writes every extracted PDB to object storage, which typically holds more bytes than the compressed `.snupkg`. Large symbol packages exceed P-11, so a drain can cut them after the commit, and heavy work lands on `web`. |
| (b) One job per symbol package on the `worker` role | The push's commit enqueues `nuget-symbol-index` for that package (dedup key per version, `exclusive`); the job extracts and indexes; keys answer 404 until it commits | The push stays a plain upload within P-11. Indexing scales and drains with `worker`: the packages of one repository are indexed on every `worker` replica at once. A package that cannot be indexed fails alone. The same kind serves the backfill and the reindex. | A key becomes servable after a delay (proposed bound 30 s at p99); a debugger that loads a module right after the push misses its symbols once. One job row per symbol push. |
| (c) No extraction; serve PDBs from the `.snupkg` | Keys are computed at push from the spool; PDB bytes are served by ranged reads of the stored `.snupkg` and inflated per request | No extra objects | The key and the Portable PDB checksum need each PDB inflated in full at push, so post-body work still grows with size. Every debugger request inflates, and raw access to PDBs through `/files/` disappears. |
| (d) One coalesced job per repository on the `worker` role | As (b), but the dedup key is `index:<repository id>` in mode `coalesce`, and the job indexes every package of the repository that is not yet indexed | Fewer job rows during a burst of pushes; never runs alongside a reindex of the same repository | All indexing of a repository runs on one `worker` at a time, so the busiest repository, often the only NuGet local repository of an organization, is bounded by one replica. One package that fails parsing fails the repository's job until `max_attempts` and holds back every package pushed after it. A manual reindex answers 409 while a symbol job waits under the shared key (R-ARCH-016). |

**Choice:** (b) — the symbol push only validates and stores the `.snupkg`; one `nuget-symbol-index` job per symbol package on the `worker` role extracts and indexes it.

**Rationale:**
- The owner's drain constraint and the role split both point to a job: the request does what every
  upload does, and the unbounded part moves to the role that is built for long work and releases it
  cleanly at a drain.
- The owner expects load beyond one replica. (d) would bound each repository's indexing by one
  `worker`, and in a typical installation that is all NuGet indexing. (b) spreads it over every
  `worker` replica.
- A per-package job isolates failures. A crafted or broken PDB ends its own job with
  `index_error`, never the indexing of everything pushed after it.
- Without a shared dedup key, (b) needs another guard against two runs of one package. The row lock
  and the `indexed_at` check in the indexing transaction are that guard. A reindex only enqueues
  jobs, so it never extracts a package itself.
- The delay costs little. Debuggers fetch symbols when a module loads, typically long after the
  package was built.
- (c) does not remove the size-proportional work from the push and adds work to every symbol
  request.
- The development agent would revisit this if users need symbols the moment a push returns. A
  synchronous fast path for symbol packages far below P-11's size bound would then be added on top
  of (b). It would also revisit it if the job rows of busy CI feeds weigh on the queue, in which case
  a batch per repository with per-package claims would replace one row per push.

**Applied in the spec:** R-NUGET-021: indexing as one job per symbol package with kind, queue,
dedup key and mode; ranged reads of the archive and one spooled PDB at a time; the per-package
transaction with its row lock and `indexed_at` check; `index_error` for packages that cannot be
indexed; the 404 until indexed; the delay bound; criteria for the delay, for `worker` at zero
replicas, for a drain with jobs on both `worker` replicas, and for a broken PDB. R-NUGET-020: the
push extracts nothing; the `index_error` column; a data migration enqueues the backfill.
R-NUGET-025: a reindex enqueues jobs instead of indexing symbols. R-NUGET-028:
`quader_nuget_symbol_index_lag_seconds` and `quader_nuget_symbol_index_failures_total`. Cross-page:
a row for `nuget-symbol-index` in [architecture.md](../architecture.md) R-ARCH-016's kind table;
the worker spool note in [ha-and-helm.md](../ha-and-helm.md).

### Q-NUGET-12 · No trigram index on package IDs

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The first sketch of `nuget_version` had `nuget_version_id_trgm`, a GIN index on `lower_id` with
`gin_trgm_ops`, to answer a search term that is the middle of an ID. The operator class belongs to
the `pg_trgm` extension. No migration of Quader creates an extension today, and an installation on a
managed PostgreSQL may run the application's migrations with a role that is not allowed to.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Create `pg_trgm` in the migration | `CREATE EXTENSION IF NOT EXISTS pg_trgm` in 00017, the index as sketched | Substring search on IDs is indexed | The first migration that needs a privilege beyond the owner of the schema; an install whose migration role may not create extensions cannot start the release; the extension is a second thing to upgrade and to restore |
| (b) No trigram index; token search on `search_doc` | `search_doc` carries the ID split at its separators (weight A); a term matches whole tokens and token prefixes (`to_tsquery('simple', 'wid:*')`); a term that is an ID prefix is also served by `nuget_version_latest` | No extension, no privilege; matches how NuGet clients search (words of an ID such as `Newtonsoft`, `Json`); the same GIN index serves title, tags and description | A term in the middle of a token (`tonsoft`) matches nothing; the result list differs from a substring match on those terms |
| (c) Substring search with `ILIKE '%term%'` and no index | A sequential scan over the repository's rows | Matches everything | Cost grows with the number of versions; every search scans |

**Choice:** (b) — no `CREATE EXTENSION`, no trigram index; search reads `search_doc`.

**Rationale:**
- A migration that needs more than the schema owner's rights changes what an installation must
  grant, for a gain on a query shape the clients do not send: the NuGet clients and the gallery
  search by words, and the protocol defines `q` as a search term, not as a substring.
- The ID tokens in `search_doc` make `Acme.Widgets` findable by `acme`, `widgets` and `wid`.
- (c) turns a cosmetic gain into a scan of the largest table of the format.
- The development agent would revisit this if users report that the middle of an ID must be found,
  or if a measured search plan shows the token prefix match too slow. The trigram index would then
  be added in a later expand step that creates the extension and the index, behind a documented
  privilege requirement.
- Since migration 00214 Quader requires and creates `pg_trgm` (the owner's decision of 2026-12-06,
  [Q-API-274](../api-and-ui.md#q-api-274--names-are-matched-on-trigrams-pg_trgm-beside-the-name-prefix-and-the-word-prefixes)). The
  protocol's search keeps (b), the words the clients send; the UI's package list and suggestions find the middle of an ID through
  `packages_name_trgm`. The protocol's search and autocomplete find a typo through the vocabulary's indexes (`search_words_trgm`,
  since 00376 `search_words_pkey` and `search_words_reverse`) and still read no trigram index of NuGet's rows ([Q-NUGET-180](#q-nuget-180--a-word-of-an-id-like-the-text-is-the-last-rung-of-autocomplete-and-of-the-search)).

**Applied in the spec:** R-NUGET-005: the sketch drops `nuget_version_id_trgm`. R-NUGET-010: the
implementation hint names `search_doc` and `nuget_version_latest` as the candidate sources.
Migration `00017_nuget.sql` carries no `CREATE EXTENSION`.

### Q-NUGET-13 · A raw deploy into a NuGet repository answers 409

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-005 let `PUT /files/<repoKey>/{lower_id}/{lower_version}/...nupkg` run the ingestion pipeline and answer 400 when path and declared identity differ. The file seam refuses a raw deploy into any repository whose format is not served at `/files/{key}/` before the body is read (Q-ARCH-223, `FilesSeam.RawDeploy`), and roadmap WP3.0h would have changed it: an admission of a deploy before the body, an inspection after the spool with the re-check of the declared name at the commit, and a veto of a delete of a derived item alone.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A raw deploy answers 409 for every path; a raw delete of a derived file alone is refused by `OnItemsRemoved` (chosen) | Q-ARCH-223 stays as it is; the seam gets nothing | No contract addition at the freeze; one road in (push, upload, copy, move) for tombstone, ownership and shadowing rules; the generated files cannot be written by hand | `curl -T` of a `.nupkg` into `/files/` does not work; scripted uploads use the push, which MAY take a raw body (R-NUGET-006) |
| (b) The seam runs the format's ingestion rules on the raw road (WP3.0h) | Admission before the body, inspection after the spool, re-check at the commit, a veto seam, `generated` items refuse raw writes | One more way in for scripts | Three additions to the frozen files seam for a second road to the same pipeline; every rule of R-NUGET-006 (tombstones, ownership, the shadowing check) must be right on two roads |
| (c) 409 for raw deploy now, the seam later | As (a), with (b) as an additive extension | Nothing is built twice | Same as (a); (b) stays available because a new seam is an optional interface (R-ARCH-025) |

**Choice:** (a); (c) is how it is revisited. A raw delete of a `.nupkg` removes the version as a unit (`OnItemsRemoved`), and a raw delete of a derived file alone is a 409 from the same hook: an error of the hook rolls the removal back, so no veto seam is needed.

**Rationale:** the push MAY take a raw `.nupkg` body (R-NUGET-006), so a script has a road; the files seam stays the generic layer's. The development agent would revisit it when a user needs `/files/` upload of NuGet packages (a seam as an optional interface, with the three additions above) or when a second format needs the admission before the body.

**Applied in the spec:** R-NUGET-005 (the opening paragraph and the raw deploy bullet), R-NUGET-003 (the local rule), the immutability rule of R-NUGET-006. Code: none (the seam already behaves so); the test of the deviation is `TestR_STOR_007_RawDeployIntoAFormatRepositoryIsRefused`'s NuGet case, which belongs to the format's integration tests (roadmap WP3.4).

### Q-NUGET-16 · The forwarded-search cache is the engine's, sized by a proxy key

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Q-NUGET-8 put the forwarded search results in a registered cache `nuget_remote_search` sized by
`nuget.search.remote_result_cache_bytes`. The engine now passes `Volatile` requests through with a
cache of its own ([architecture.md](../architecture.md) Q-ARCH-270), registered at the start of the
process, before any format reads its configuration.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One engine cache `proxy_query_results`, sized by `proxy.query_cache_bytes`; the period stays `nuget.search.remote_result_ttl`, handed per call (chosen) | The format sets what only it knows, the period of its answers | One cache and one budget in the memory guard; the search of a second format shares it | The size key is not under `nuget.search` |
| (b) The format key sizes the engine cache | `Bind` hands the size to the engine | One key under `nuget.search` | The engine registers its caches at New, before the formats are bound; a second format with its own key could not share one cache |
| (c) Two caches | The engine's for the engine, the format's for the format | No change to Q-NUGET-8 | The same bytes twice, and a second set of egress and circuit rules |

**Choice:** (a). The cache is `proxy_query_results`, the size `proxy.query_cache_bytes` (8 MiB; Q-NUGET-8
proposed 32 MiB, which the memory guard of Q-ARCH-270 does not leave room for), the period `nuget.search.remote_result_ttl` (60 s). The key of the
cache is the repository, its configuration version and the method and URL of the upstream request,
so the entry is the upstream response as received, filtered and rewritten on every use, and a change
of the repository's configuration flushes its entries (area `repo_config`).

**Rationale:** Q-NUGET-8's reasoning (no shared state, filter on use, flush on configuration
change) is unchanged; only the owner of the bytes moves. The development agent revisits this when a
format needs a cache budget of its own for a different kind of answer.

**Applied in the spec:** R-NUGET-016 (the cache, the configuration block), R-NUGET-028 (the metric
label), R-NUGET-030's list of per-replica state. Q-NUGET-8 stands for the choice of a per-replica
cache; its cache name and size key are replaced by this decision.

### Q-NUGET-17 · The withheld-query rule is evaluated by the core, on terms

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NUGET-016 withholds a query when a term is protected: a claim, a pin rule or an exclude pattern
would keep a package of that name away from the remote, or the term is the literal stem of a prefix
pattern. The plug-in splits `q` into terms; the patterns, claims and pin rules are the core's and
the format sees none of them (R-ARCH-009).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Resolver.KeepsAway(member, term)` in the core, reading the claim index and the compiled patterns (chosen) | The format asks per term and member; the stems are looked up in the claim trie and in the pin rules | No pattern leaves the core; no database query; the same claim index as routing, so a claim change reaches it within the bound of R-ARCH-018 | The core knows the stem rule, a search idea |
| (b) The plug-in reads the claims through a list | A method that lists patterns | The rule is the plug-in's | Every claim, pin rule and exclude pattern of the installation would be visible to format code; a second evaluation of the matcher of R-AUTHZ-005 |
| (c) Probe with names | Ask `Plan` for `term + "."` and so on | No new method | Not a name of the format; an unfoldable name drops every remote (fail closed), so every term would be protected |

**Choice:** (a). A term that is no name of the format keeps nothing away. Include patterns do not
protect a term: they restrict what a repository serves. Through a virtual repository, a pin rule
that does not list the member, or, without a pin rule, a claim in effect there that the member does
not hold, keeps the name away; a prefix pattern of either keeps its stem away. On a remote addressed
directly, a global claim does so while the remote refusal is on (R-REPO-023). The member's own
exclude patterns apply in both cases. The stems of a pattern are its literal part with or without one
trailing `.`, `-` or `_`.

**Rationale:** the format passes names it folds with its own rule, and the core compares them with
patterns folded by the same rule, so the two cannot disagree on spelling. The development agent
revisits this when a second format wants another notion of a stem.

**Applied in the spec:** R-NUGET-016 (the withheld queries name `Resolver.KeepsAway`). Code:
`internal/repository/withheld.go`, `internal/virtual/engine.go`, `internal/formathost/virtual.go`.
Tests: `TestR_REPO_023_KeepsAwayAWithheldTerm`, `TestR_NUGET_016_BridgeKeepsAway`.

### Q-NUGET-18 · The text search configuration and weights of `search_doc`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

`search_doc` is a `tsvector` that search ranks and filters on (R-NUGET-010). It needs a text search
configuration and a rule for who builds it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `simple` configuration, built in the insert statement from the parts | No stemming, no stop words; ID tokens weight A, title and tags B, authors and summary C, description D; the format hands over the parts, the statement calls `to_tsvector` | A package ID or a tag is not prose: `windows`, `tools` or `is` are searched as written; the same on every installation whatever `default_text_search_config` says; the weights give the ID the highest rank | Descriptions in English are not stemmed (`widget` does not match `widgets`) |
| (b) `english` configuration | Stemming and stop words | Matches word forms in descriptions | Stems IDs and tags, drops words such as `is` or `the` from a tag search, and fits one language; the result depends on the configuration of the installation unless it is named everywhere |
| (c) The format builds the vector text | The format renders the `tsvector` literal and the store casts it | The store knows nothing of weights | The store would have to trust a literal; the weights and configuration move into Go and into every writer (push, copy, cache fill, reindex) |

**Choice:** (a) — the `simple` configuration, weights A to D, built by the insert statement
(`NuGetInsertVersion`) from the parts of `rows.VersionInput`.

**Rationale:** one statement owns the vector, so the push, the copy, the cache fill and the
reindex (R-NUGET-025) produce the same one. `simple` is the only configuration that does not
change what an ID or a tag means. The development agent would revisit this if a search
for a word form of a description is asked for; an additional vector column with the `english`
configuration, ranked below the ID, would then be an expand step.

**Applied in the spec:** R-NUGET-005: the comment on `search_doc`. The statement is in
`internal/meta/postgres/queries/nuget_local.sql`. Since migration 00172 the parts reach it folded by the data port
(`textfold.WordText`), because the `simple` dictionary lowers ASCII letters only ([ha-and-helm.md](../ha-and-helm.md) Q-HA-511).

### Q-NUGET-19 · One schema step for the whole NuGet format, with indexes and CHECKs beyond the sketch

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The tables of the format appear on three pages (R-NUGET-005, R-NUGET-006, R-NUGET-020) and one is
P1 (`nuget_symbol_file`, R-NUGET-021). The M2 migrations created every table of the milestone at
once (Q-ARCH-190), so that the generated models change in one place.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One migration, `00017_nuget`, with all four tables | `nuget_version`, `nuget_tombstone`, `nuget_symbol_package` and `nuget_symbol_file`, plus CHECKs and the indexes the foreign keys and the symbol queue need | One expand step; the registry and the backup export classes cover the P1 table from the start (R-NUGET-033); no migration follows in M6 | An empty table until M6 |
| (b) Without `nuget_symbol_file` | The P1 table arrives with R-NUGET-021 | No unused table | A second step in a later release, the first one that must be applied against replicas of the older release |
| (c) As the sketch, no extra indexes | Only the primary keys | Smallest file | A delete of an `items` row scans `nuget_symbol_package` and `nuget_symbol_file` for the cascade; the lag metric and the backfill scan the whole symbol table |

**Choice:** (a). Beyond the sketch: CHECKs that `lower_id`, `declared_id`, `original_version`
and `sort_key` are not empty, that `sha512` has 64 bytes and a symbol `checksum` 32, and that
`index_error` is at most 1024 characters; the indexes `nuget_symbol_package_item`,
`nuget_symbol_package_pending` (rows with `indexed_at IS NULL`), `nuget_symbol_file_version` and
`nuget_symbol_file_item`. `nuget_tombstone` has no foreign key to `package_versions` or `items`,
because it outlives both (R-NUGET-006). The journal of Q-NUGET-10 is a set of objects, not a table.

**Rationale:** a table that backups must export is cheaper to register once. The extra indexes
serve the cascades of the foreign keys and the two scans the symbol work does; none of them is on
a hot path of a push. The development agent would revisit this if M6 changes the shape of
`nuget_symbol_file`; it would then be an expand step like any other.

**Applied in the spec:** R-NUGET-005 notes the CHECKs and indexes under the sketch of
`nuget_version`; R-NUGET-006 and R-NUGET-020 keep their sketches. Migration `00017_nuget.sql` and
[tables.go](../../../internal/formatdata/nuget/tables.go) of the data port register all four tables as `data`
(the lines moved there from `internal/meta/postgres/tables_m3.go` when the format registered).

### Q-NUGET-20 · Dependency version ranges are parsed without floating versions

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

`NuGet.Versioning` parses a range either with or without floating versions (`1.0.*`, `*`,
`1.0.0-*`). A `.nuspec` dependency is an interval; floating belongs to a project file's
`PackageReference`, where the client resolves it against the feed.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refuse floating versions | A range with `*` answers 400 on every ingestion path | A dependency range of a stored package always has an interval that `Satisfies` can test; the golden vectors are generated in the same mode, so there is one definition | A package that declares a floating dependency cannot be pushed or cached |
| (b) Accept and store the text | Floating ranges parse and print as written | Nothing is refused | Quader would implement a second grammar and a floating resolution that nothing in the registry needs; the SemVer 2 classification of a dependency would have no bound to test |
| (c) Accept and fail at use | Parse succeeds, `Satisfies` fails | One parser | A state in which a stored range cannot be evaluated |

**Choice:** (a) — floating versions are refused.

**Rationale:** The registry reads ranges for two things: the `is_semver2` classification of the
package (R-NUGET-004) and the display of dependencies. Both need bounds. The resolution of
floating versions happens in the client, against the feed's version list, which Quader serves
without parsing any range. The development agent would revisit this if a restore through a
remote fails on a cached package that declares a floating dependency: the remedy would then be
to keep the unparseable range text and treat the dependency as SemVer 1 for the classification,
not to add floating resolution.

**Applied in the spec:** R-NUGET-003 states the range grammar, the equal-bound rule and the
refusal of floating versions.

### Q-NUGET-21 · Length bound of a version string

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

`NuGet.Versioning` has no length bound; the public gallery refuses versions of more than 64
characters. Quader stores the original, normalized and URL forms and a `sort_key` of every
version, and rejects nothing else about their size.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 255 bytes, as given and normalized | `Parse` refuses a longer string, and a string whose normalized form (up to four bytes longer) exceeds 255 | One constant; bounds the stored forms, the key and every error detail; far above any real version | A version above 255 bytes that the library accepts is refused |
| (b) 64, the gallery's bound | Same, tighter | Matches the public feed | A private feed's own versions or a cached one above 64 would be refused although nothing in Quader needs the bound |
| (c) No bound | As the library | Exact agreement | Client-chosen strings grow rows, keys and index entries without limit |

**Choice:** (a) — 255 bytes, checked on the string as given and on its normalized form.

**Rationale:** The normalized form can be longer than the input (`0` is `0.0.0`), and it is the
form that is parsed again from a stored row, so both bounds must hold or the stored form would
not round-trip; a fuzz target found exactly that. Real versions are far shorter. The development
agent would revisit this if a package on a public feed that restores in practice is longer.

**Applied in the spec:** R-NUGET-003 states the bound in the accepted grammar.

### Q-NUGET-22 · Pre-release identifiers that look like negative numbers

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

A pre-release identifier may contain `-`, so `1.0.0--5` has the identifier `-5`. The library
reads each identifier with `Int32.TryParse`, which accepts a sign: `-5` is minus five and `-0` is
zero. Verified with the pinned library: `1.0.0--0` and `1.0.0-0` have equal precedence but two
different normalized forms, and `1.0.0--5` sorts below `1.0.0-0`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Order such identifiers as text | `-5` is an alphanumeric identifier like `a` or `-` | Equal precedence and equal URL form stay the same thing, so duplicate detection by URL form, the order and `sort_key` cannot disagree; a key never needs a sign encoding | The order of versions that contain such an identifier differs from the library's |
| (b) Reproduce the library | Encode a signed number in the key | Exact agreement | `1.0.0--0` and `1.0.0-0` would have equal keys and distinct URL forms: two stored versions that the latest-version query cannot tell apart |
| (c) Refuse such versions | 400 | One rule, simple | Versions the library accepts become unservable |

**Choice:** (a) — an identifier of `-` and digits is ordered as text; the version is accepted.

**Rationale:** The order of two versions is observable only through "which is newest" and the flat
container list, and both come from `sort_key`. The rule "same version if and only if same URL
form" (R-NUGET-003) is what duplicate detection, the canonical paths and the tombstones rely on;
(b) would break it for a library quirk that no real package uses, and (c) turns an accepted
version into an error for the same quirk. Only the relative order of versions that contain such an
identifier differs from the library, and the golden-vector test names exactly those vectors and
bounds their number. A digit string above 2147483647 is text in the library too, so that rule
carries no deviation. The development agent would revisit this if the library or a client starts
to reject such identifiers (then (c)), or if a real package uses one.

**Applied in the spec:** R-NUGET-003 states the numeric-identifier rule of the `sort_key` and the
text ordering of signed identifiers.

### Q-NUGET-23 · How the package reader gets its archive limits

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NUGET-005 sets `max_entries: 65535` and `max_uncompressed_bytes: 4GiB` as bounds on what the central
directory may declare, and says that entries read into memory stay within R-ARCH-028, which a format can only
tighten. The shared zip reader of `internal/formats/untrusted` applies the defaults of R-ARCH-028 to the
whole archive (10,000 entries, 2 GiB for a pass that keeps nothing) and can only lower them. A `.nupkg` with
more than 10,000 files exists (reference and runtime packs).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The NuGet reader scans the central directory itself | `internal/formats/nuget/nupkg` bounds the declared entries and sizes with the `nuget.archive` numbers, compares every local header name, and lets the standard library open entries only after both readers agree; the in-memory bounds are the R-ARCH-028 ones | Spec numbers hold; one place for the NuGet-specific name and overlap rules; the leaf imports only `errs` and the standard library | About 150 lines duplicate the scan of the shared reader |
| (b) Use `untrusted.NewZip` and let the page raise its limits | A second, format-declared ceiling next to the defaults | One scan implementation | Changes the "can only tighten" contract of R-ARCH-028 and the contract package of another work package |
| (c) Use `untrusted.NewZip` and lower the spec numbers to its defaults | 10,000 entries, 2 GiB | No duplicated code | Refuses real packages; the numbers on this page were chosen for them |

**Choice:** (a).

**Rationale:**
- Only the entries the pipeline reads (the `.nuspec`, later the embedded files and the first bytes of PDBs)
  are inflated, and each stays within 1 MiB, ratio 100:1 and 64 MiB in total, so the R-ARCH-028 bounds hold
  where content is held in memory. The declared-size bounds protect later passes that read more.
- The ratio is checked per entry that is read, not per declared entry: a stored or sparse data file may
  compress by more than 100:1 in a valid package, and the archive total already bounds what is declared.
- The development agent would revisit this if the shared reader gains a way for a format page to declare
  higher central-directory bounds, in which case the scan moves there and this package keeps the name rules.

**Applied in the spec:** R-NUGET-005 step 1 (what a refusal covers: split, encrypted, overlapping and
out-of-archive entries; a bound crossed answers 400 like every other rule of the step) and the configuration
note on `nuget.archive`.

### Q-NUGET-24 · The name rules of the central directory beyond the wording of R-NUGET-005

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NUGET-005 step 2 names backslash normalization, absolute names, `..`, drive letters, NUL and
case-insensitive duplicates. The NuGet client resolves package parts by their percent-decoded names, and
Windows ignores trailing dots and spaces in a path segment, so the listed rules leave spellings that two
readers resolve differently.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The listed rules only | Check the name as the archive spells it | Exactly the text | `%2e%2e/x`, `lib/.%2E/x`, `.../x` and a duplicate hidden behind `%20` pass |
| (b) The listed rules on both spellings, plus control characters, empty, dot and trailing-dot segments, and entry data that overlaps | Apply every rule to the normalized name and to the once percent-decoded name; the duplicate key is the decoded, case-folded name; an escape may not hide a separator | Closes the differences between readers; a lookup by another case or escape is unambiguous | A name that is odd but harmless (a segment `...`) is refused; none occurs in packages built by the NuGet tooling |
| (c) Refuse every backslash and every percent escape | The strictest reading | Simple | Refuses real packages: older tools write backslashes, and the packaging format percent-encodes characters such as spaces |

**Choice:** (b). A backslash is normalized to `/` as the step says and is not refused.

**Rationale:**
- Percent-decoding happens once, never recursively, which is what a client does; `%252e` stays `%2e`.
- Nothing in a name is used as a file-system path (R-ARCH-028), so the rules protect identity and lookups
  (the `.nuspec`, embedded files and symbols found by name), not a file system.
- One refusal code serves every rule: `nuget_invalid_package` with status 400, whether a structure or a
  bound is at fault, because R-NUGET-005 says "400 on violation" for all of them. The reader returns the
  reason as the error cause so that a test and the audit event can tell the rules apart.
- The development agent would revisit this if a widely used packaging tool writes names that rule (b)
  refuses.

**Applied in the spec:** R-NUGET-005 step 2 (the two spellings, the extra segment and control-character
rules, overlapping entries, the code).

### Q-NUGET-25 · How the `.nuspec` is read

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Step 3 of R-NUGET-005 asks for UTF-8 or UTF-16, no document type declaration, no entity expansion and
elements matched by local name in any `nuspec` namespace version. Left open: what "any namespace version"
admits, what happens to repeated identity elements, how the value of an element with markup is read, and
which elements are required at this stage.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Match local names anywhere, first element wins, text of the element itself | The loosest reading | Accepts everything | `<id>` twice, or `<id>A<b/>B</id>`, gives the pipeline another identity than the client reads |
| (b) The root's namespace is empty or under `http://schemas.microsoft.com/packaging/`; children match by local name in that namespace; a repeated `metadata`, `id`, `version`, `dependencies`, `packageTypes` or `license` is refused; `id` and `version` hold text only; other elements read their text in document order; required are `id` and `version` | The identity is the one a client reads, and nothing else is judged here | Closes the identity ambiguity; leaves the content rules (authors, description) to the validations that own them | A document in a foreign namespace is refused (none is produced by the tooling) |
| (c) Validate against the schema | Required elements, types and order | Catches more | A client does not; a package a client installs would be refused, and the schema changed between versions |

**Choice:** (b). Dependency groups and plain dependencies in one document are refused (a client refuses
them as well); an empty group is kept, because it states that no dependency applies to that target
framework. The encoding declaration must match the encoding the document is written in; UTF-16 needs a byte
order mark.

**Rationale:**
- The id and version are what Quader authorizes and indexes (R-AUTHZ-005); they have to be the strings a
  client installs. Everything else is metadata for display and search.
- Versions, IDs and ranges are returned as written; their grammar belongs to R-NUGET-003 and R-NUGET-004,
  so the reader never normalizes what another rule has to judge.
- The development agent would revisit this if real packages use another root namespace or a repeated
  element the rules above refuse.

**Applied in the spec:** R-NUGET-005 step 3 (namespaces, repeated elements, element text, the encoding
declaration).

### Q-NUGET-26 · What the counting test upstream serves, and how it has two hosts

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NUGET-027 asked for a counting stub v3 server "with recorded nuget.org responses". The stub
serves the restore reference (E3.2: at least 100 packages), a package with 200 versions (R-NUGET-015),
failure modes, and counters per path. nuget.org spreads its resources over several hosts, and the
remote repository must follow the `@id` of each resource and allow the extra hosts (R-NUGET-014).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Recorded responses | Trimmed copies of nuget.org registrations, version lists and packages, committed as test data | Real shapes | Real packages and their metadata become repository content with their own licenses; a restore graph of 100 packages needs hundreds of recorded files; "200 versions in non-inlined pages" and "a hash that does not match" need hand edits of the recordings anyway |
| (b) Generated in code | A deterministic package set built in Go: valid `.nupkg` archives with a `.nuspec`, registrations and version lists rendered from the same model; the shapes follow the protocol documents | Any size and any failure is a few lines; nothing third-party is committed; the bytes, hashes and counters are known exactly | The shapes are the stub's reading of the protocol, so a deviation of nuget.org is not caught by CI; the full run on the commit that closes the phase runs against nuget.org for that |
| (c) Both | Generated set plus a recorded subset | Real shapes where they matter | Two sources of truth in one stub; the recorded part needs the licensing and maintenance of (a) |

Hosts: one listener serves every resource under any `Host`. The service index names two bases, the
API host (index, registrations) and the content host (flat container, search). They are configured
(`-public-url`, `-content-url`). Without configuration, a request under a loopback name gets the API
host `127.0.0.1` and the content host `localhost` on the same port, which is two hosts without a
resolver in a Go test; any other `Host` is used for both. A switch (`strict_hosts`) answers 404 to a
resource asked from the other host, so a test can prove that a client follows the index.

**Choice:** (b) — generated in code, with the two-host index above.

**Rationale:**
- The criteria that need a stub (200 versions, one request per `.nupkg`, a changed `packageHash`,
  a package that is gone, a delay of 2 s) are properties of the model, not of recordings; (b) states
  each as data.
- Nothing of nuget.org is committed, so there is no third-party content to track.
- The shape risk of (b) is bounded by the closing run against nuget.org that R-NUGET-027 already
  requires; the stub follows the field names and URL layout of the protocol documents.
- The development agent would revisit this if that closing run finds a shape the stub does not
  have; the fix is then to add the field to the generator and a case to its tests, and recordings
  would be considered only for a document too irregular to generate.

**Applied in the spec:** R-NUGET-027's bullet on upstream behavior in CI. Elsewhere:
[test/nugetstub](../../../test/nugetstub), [docs/developer/e2e.md](../../developer/e2e.md).

### Q-NUGET-27 · The reference solution of E3.2: how it is built and checked

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

E3.2 restores a reference solution of at least 100 packages through `nuget-all` with three clients
at once. The npm reference carries a lockfile resolved by the client against the stub.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A lock file resolved by the .NET SDK | `packages.lock.json` produced by `dotnet restore --use-lock-file` against the stub, committed | The graph the client really resolves | Regenerating needs the SDK image and a running stub on every corpus change; the lock file is not what a restore checks for graph size, and the SDK is not available in every developer environment |
| (b) A generated project, the graph checked in Go | `perf/nuget/reference` (solution, project, `nuget.config`) is written by `nugetstub reference` from the package set; a unit test walks the dependencies through the stub the way a restore does and requires at least 120 packages and one request per `.nupkg`; a second test fails when the committed files differ from a regeneration | No SDK needed to keep it correct; every dependency is a minimum-version range (`1.0.0`) and every version of a package has the same dependencies, so the graph does not depend on which versions the client picks | Not proof that the real client resolves the same graph; the e2e run of E3.2 is that proof |

**Choice:** (b).

**Rationale:**
- The property E3.2 depends on, the size of the restore graph, is a fact about the package set and
  is checked exactly, with a margin of 20 over the required 100.
- Minimum-version ranges and equal dependencies across versions make the resolution unique, so the
  Go walk and the client agree by construction; the e2e run compares them (the stub's counters
  must show one request per `.nupkg`).
- The development agent would revisit this if the e2e run resolves a different graph (a floating
  range or a warning that changes resolution); a lock file would then be added next to the project.

**Applied in the spec:** none (E3.2 of [roadmap.md](../../coverage/roadmap.md) already states the
requirement). Elsewhere: [perf/README.md](../../../perf/README.md).

### Q-NUGET-28 · The skeleton registers the class local; remote and virtual join with their adapters

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-001 lists three classes. `formats.Validate` refuses a format that lists a class and returns no adapter for it, and conformance checks 4 (rewrite) and 5 (merge) run over the adapters a format has; a skip is refused once the adapter exists. The remote adapter (discovery document, fill inspection, search forwarding) and the virtual adapter (merge, the artifact prefix) are separate work packages (WP3.2a, WP3.2c).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Classes: [local]` until the adapters exist (chosen) | The remote and virtual classes are added in the change that writes their adapter, with the format enums of the API and the catalog following the registry | The registry never lists a class the format cannot serve; no adapter is written twice; checks 4 and 5 are skipped for what does not exist and start the day the adapter does | The catalog facts that only a remote repository reads (upstream, periods, checksum rule) are declared before the class that reads them |
| (b) All three classes with adapters that answer 501 | `Remote()` and `Virtual()` return empty adapters | The class list is final from the first day | A repository of a class that serves nothing can be created through the API; the empty adapters must be thrown away; checks 4 and 5 need fixtures for them |
| (c) All three classes and no adapters | `Validate` panics at registration | None | Not possible |

**Choice:** (a). The facts of a remote repository (`DefaultUpstreamURL`, `DefaultExtraHosts`, the 300 s and 1800 s periods, `ChecksumRequireUnsupported`) and the `forwardSearch` member of the settings are declared now, so that the catalog answers for the whole format from the start and the adapters add no catalog change.

**Rationale:** a class is a promise that a repository of it works. The development agent revisits this when the remote adapter lands (the same change lists `remote` and adds it to the enums). The virtual adapter has landed (Q-NUGET-56): the class is listed and `VirtualFormatName` carries `nuget`.

**Applied in the spec:** R-NUGET-001 (the paragraph after the format registration). Code: [format.go](../../../internal/formats/nuget/format.go) `Descriptor`. Tests: `TestR_NUGET_001_TheDescriptorCarriesTheCatalogFacts`, `TestR_ARCH_008_TheSettingsSchemaIsEnforcedPerClass` (a remote create is refused; a virtual one is created by `TestR_NUGET_001_AVirtualRepositoryOfTheFormatCanBeCreatedThroughTheManagementAPI`).

### Q-NUGET-29 · Routes match protocol paths, descriptors speak canonical paths

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: for npm a protocol path and a canonical path are one string (`lodash/-/lodash-1.0.0.tgz`). For NuGet they are not: the flat container serves `v3/flatcontainer/acme.widgets/1.2.3/acme.widgets.1.2.3.nupkg` for the item `acme.widgets/1.2.3/acme.widgets.1.2.3.nupkg` (R-NUGET-005), and the registrations are cache entries at `acme.widgets/.registration/index.json` (R-NUGET-015). Conformance check 3 asks `Classify` about the examples of every route and check 10 asks `Match` for the package-document path of a name; both assumed one string.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Classify` and `PackageDocumentPath` speak canonical paths; the fixture of the kit maps between the two (chosen) | `Fixture.Canonical` maps a route example to its canonical path (check 3), `Fixture.Protocol` maps a canonical package-document path to the path a client requests (check 10); `nuget.CanonicalPath` is the mapping the handlers use | `/files/`, the remote engine and the virtual engine see one kind of path; nothing in the format guesses which kind it was given; npm and generic leave both fields nil | Two optional fields in the fixture of the kit |
| (b) `Classify` accepts both kinds | A path starting with `v3/` is a protocol path | No kit change | The package ID `v3` has the canonical path `v3/index.json`, which is also the service index: the two cannot be told apart |
| (c) The canonical path is the protocol path | Items are stored below `v3/flatcontainer/` | No mapping | Contradicts the storage layout of R-NUGET-005 and the raw file address `/files/<key>/acme.widgets/…` of its acceptance criteria |

**Choice:** (a). A route that addresses no stored path (the service index, search, the writes) has no canonical path and is held to its kind alone.

**Rationale:** the kit exists to catch a format that confuses the two, so it has to know there are two. The development agent revisits this when a second format has a protocol prefix of its own.

**Applied in the spec:** R-NUGET-001 (the paragraph after the format registration). Code: [paths.go](../../../internal/formats/nuget/paths.go), [kit.go](../../../internal/formats/formattest/kit.go) (`Fixture.Canonical`, `Fixture.Protocol`), [checks.go](../../../internal/formats/formattest/checks.go). Docs: [formats.md](../../developer/formats.md). Tests: `TestR_ARCH_010_Conformance` of the NuGet package, `TestR_NUGET_001_CanonicalPathOfARoute`.

### Q-NUGET-30 · A route is named by its handler name and, after a dot, its operation

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-028 names eleven handlers for the HTTP metrics. The route name is the handler label of the request log and of `quader_http_requests_total`, and a name is unique in the table of routes. The flat container has four routes (list, package, `.nuspec`, embedded files) and the registrations three (index, page, leaf).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The handler name plus `.operation` where a resource has several routes (chosen) | `nuget.flatcontainer.nupkg`, `nuget.registration.leaf`; a resource with one route keeps its bare name (`nuget.search`) | Unique, greppable, and a prefix match gives the handler name of the table; no change to the contract | The label has more values than the eleven of the table |
| (b) One route per handler name, dispatching inside | A matcher per resource and a handler that looks at the path | Exactly the names of the table | The route table stops being the list of operations; the coarse check, `Kind` and `Action` differ per operation and a route has one of each |
| (c) Free names and a mapping to the eleven for the metric | The metric label is derived | Both lists as they are | A second list to keep in step |

**Choice:** (a). Every operation of the table is one route with its own kind and action; the handlers are methods named in the table and live in `handlers_stub.go` until the package that builds them moves them into a file of its own, so the table is written once. Since autocomplete and the symbol server were built (2026-12-07) every route has its handler, and the file is gone.

**Applied in the spec:** R-NUGET-028 (the handler names). Code: [routes.go](../../../internal/formats/nuget/routes.go). Tests: `TestR_NUGET_028_RouteNamesAreTheHandlerNames`.

### Q-NUGET-31 · The settings member and the configuration section hold what has a behaviour in the MVP

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the spec names `deleteMode` (R-NUGET-007), `forwardSearch`, `symbolServerUrl` and `vulnerabilityInfo` (R-NUGET-014) as members of the `nuget` member of a repository document, and the keys `nuget.archive.*`, `nuget.registration.*`, `nuget.search.*` in the system file. The schema is `additionalProperties: false` and R-REPO-008 refuses a setting rather than ignoring it. The metadata period of Q-NUGET-2 is the generic `cache.metadataTtlSeconds` of a remote repository (R-REPO-024) with the format's default of 300 s, not a member of `nuget`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The member holds `deleteMode` and `forwardSearch`; `symbolServerUrl` and `vulnerabilityInfo` arrive with R-NUGET-022 and R-NUGET-023 (chosen) | Each later member is an additive change of the schema, of `NugetSettings` and of the equality test | The schema accepts only what some code reads | The schema grows in three steps |
| (b) All four members now | The P1 members are accepted and stored | The schema is final | An administrator can set `symbolServerUrl` and nothing happens, which R-REPO-008 forbids |
| (c) The member is an opaque object | No schema | Nothing to keep in step | No validation, no create form, no equality with the document |

**Choice:** (a). The section of the system file is `nuget.archive` (`max_nuspec_bytes` 1 MiB, `max_entries` 65535, `max_uncompressed_bytes` 4 GiB, `max_compression_ratio` 100), `nuget.registration` (`page_size` 64, `inline_below` 128) and `nuget.search` (`default_take` 20, `max_take` 1000, `max_skip` 3000, `remote_result_ttl` 60 s, Q-NUGET-16). The two bounds on what is read into memory (`max_nuspec_bytes`, `max_compression_ratio`) can only be tightened, as R-ARCH-028 says of every format, so their ranges end at the defaults; `default_take` above `max_take` is refused.

**Rationale:** the development agent revisits this with R-NUGET-022 and R-NUGET-023, which add their members in the change that reads them.

**Applied in the spec:** none (R-NUGET-005, R-NUGET-007, R-NUGET-009, R-NUGET-010, R-NUGET-016 already state the keys and defaults). Code: [settings.schema.json](../../../internal/formats/nuget/settings.schema.json), [nuget.go](../../../internal/config/nuget.go). Docs: [configuration.md](../../developer/configuration.md). Tests: `TestNuGetDefaults`, `TestNuGetRanges`, `TestR_ARCH_008_NugetSettingsSchemaEqualsTheOpenAPIMember`.

### Q-NUGET-32 · An operation that is not built answers 501, and an upload is refused

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the skeleton routes every operation of the table and serves the service index; the data port, the ingestion, the documents and search are the work of later packages. Until they exist a request for one of them must answer something, and the roads into a repository that bypass the routes (the upload of the management API, copy and move) must not store a package that has no NuGet rows.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The routes exist and answer 501 `nuget_not_implemented`; `Inspect` refuses every upload (chosen) | The table is final and the kit runs over it; a client reads a failure of the server; the authorization of the coarse check has run | No package is stored without its rows; the later packages replace handlers and edit no table | Resources are listed in the service index that answer 501 for the time between the packages |
| (b) Leave a route out until its handler exists | The table grows | The service index lists what works | The path answers `nuget_v2_unsupported`, which says the wrong thing, and every package that adds a route changes the table of the others |
| (c) 404 for the unbuilt | A client reads "no such package" | None | A restore reads "no such package" and moves on to the next source, which hides the gap |

**Choice:** (a). The service index lists the MVP resources of R-NUGET-002 from the start.

**Rationale:** the window is one phase on a development branch. The development agent revisits this if a release is cut with a handler still a stub, which the roadmap does not plan.

**Applied in the spec:** R-NUGET-002 (the note on the resources). Code: [format.go](../../../internal/formats/nuget/format.go) `Inspect`, [errors.go](../../../internal/formats/nuget/errors.go) `notImplemented`. The route stubs and their test `TestR_NUGET_001_AnOperationThatIsNotBuiltAnswers501` went when the last two routes were built (2026-12-07). The `Inspect` clause is replaced by [Q-NUGET-38](#q-nuget-38--the-roads-around-the-push-route-inspect-reads-the-package-the-commit-refuses-it): `Inspect` reads the package, and the 501 moved to the commit of an upload that is not a push; the push, the unlist, the relist and the delete are built.

### Q-NUGET-33 · The clients image: one .NET SDK, and nuget.exe on Mono

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NUGET-027 runs the .NET 10 SDK on Linux and nuget.exe on a Windows runner. The e2e suite runs in kind on Linux, so a
nuget.exe row there needs a runtime for a .NET Framework executable. The SDK image of the golden vectors
(`NUGETVECTORS_SDK_IMAGE`) is Ubuntu 24.04, whose `universe` archive carries Mono 6.8.0.105 for amd64 and arm64.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The SDK image plus Mono from its Ubuntu, nuget.exe by version and SHA-256 | `test/e2e/nugetclients/Dockerfile`: `mono-complete` and `ca-certificates-mono` at an exact apt version, `nuget.exe` from dist.nuget.org checked against a digest in `tools/versions.env` | The protocol of nuget.exe (its own HTTP stack, `nuget.config` handling, `-ApiKey`, `search`, `install`) runs against Quader on every change, not only on the Windows runner; one base image with the SDK of the vectors; nothing from a third-party apt repository | Mono 6.8 is unmaintained and its TLS stack stops at TLS 1.2 (a listener with `min_version: "1.3"` cannot be reached by it); the apt version is exact, so Ubuntu replacing the package fails the build until the pin is moved |
| (b) nuget.exe on the Windows runner only | No Mono; the Linux image has `dotnet` only | No unmaintained runtime in CI | The Windows runner is outside the per-change kind suite, so every nuget.exe-specific behavior (the pre-authentication of R-NUGET-001 for clients older than the SDK's, `-ApiKey` header, the symbol push address) is seen only on the closing run |
| (c) A current Mono from the Mono project's apt repository | A newer runtime | Maintained; TLS 1.3 may work | An apt source outside the pinned images, whose packages cannot be pinned by digest; a second source of base packages in a test image |

**Choice:** (a). The .NET SDK is the image of the golden vectors: `E2E_NUGETCLIENTS_SDK_IMAGE` and `NUGETVECTORS_SDK_IMAGE` are
the same value and `make versions-check` (`test/e2e/nugetclients/check-pins.mjs`) fails when they differ, so the repository has one
.NET SDK. nuget.exe is 7.9.0 (the NuGet.Versioning of the vectors is 7.9.0, too), with its SHA-256.

**Rationale:**
- Verified in this change, on linux/arm64: `nuget help` prints 7.9.0.83 on Mono 6.8.0.105; `nuget install` fetches a package
  from the counting test upstream over TLS and verifies the dev CA's chain; `nuget search` against the dev edge gets Quader's
  HTTP status, not a certificate error; the same two commands without the CA fail on the certificate
  (`test/e2e/nugetclients/smoke.sh`, `TestNuGetClients`). Not verified: linux/amd64 (CI's architecture; the Ubuntu package and
  nuget.exe are the same, the image is not built there yet), and any push, delete or symbol push by nuget.exe on Mono.
- The Windows row of R-NUGET-027 stays: Mono is a substitute for the protocol coverage per change, not for the platform.
- The development agent would revisit this if a nuget.exe scenario of the suite fails on Mono and passes on Windows for a reason
  of the runtime (then that scenario runs on the Windows runner only and the Mono row keeps the rest), if Ubuntu drops Mono
  (then (b)), or if the suite needs TLS 1.3 on a listener nuget.exe talks to.

**Applied in the spec:** none (R-NUGET-027's table already lists nuget.exe; the Linux row for it is the addition this entry
describes). Elsewhere: [test/e2e/nugetclients](../../../test/e2e/nugetclients), [tools/versions.env](../../../tools/versions.env),
[docs/developer/e2e.md](../../developer/e2e.md#the-nuget-clients).

### Q-NUGET-34 · The e2e sets of the NuGet tests

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

`deploy/dev/e2e.sh` runs a set as `go test -run <regexp>`. The npm sets list their test families by name. The NuGet tests are written
by later packages, and the tests that run only nightly or on the closing run (the HA scenarios, the additions of the last
run) must not run on every change.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An explicit list per set, as for npm | `^TestNuGet(Clients\|Matrix\|...)` | The set says what it contains | Every new test family edits the script, and a test whose family is not listed is silently not run by any set |
| (b) `^TestNuGet` with `-skip '^TestNuGet(Closing\|HA)'` | The sets `nuget-closing` (`^TestNuGetClosing`) and `nuget-ha` (`^TestNuGetHA`) take the families the name rule reserves; `nuget` takes the rest | A new test is in the per-change set by being named `TestNuGet...`; the exceptions are two prefixes, not a list | A name decides the tier: a nightly test must start with `TestNuGetClosing` or `TestNuGetHA` |
| (c) One set per test file | A set per `nuget_*_test.go` | Fine control | A file per set, and the same drift as (a) |

**Choice:** (b). `QUADER_E2E_RUN` replaces both the expression and the skip, so a single subtest can be run by hand. The set
`nuget-clients` runs `^TestNuGetClients$` alone (the smoke test of the pods).

**Rationale:** the run that finds "matched no test" a failure (`e2e.sh`) cannot find a family that no set names, so the rule must
be the one that includes by default. The development agent would revisit this if a third tier appears (then a prefix per tier, or a
list as in (a)).

**Applied in the spec:** none. Elsewhere: [deploy/dev/e2e.sh](../../../deploy/dev/e2e.sh) (marker `M3 nuget-clients`),
[docs/developer/e2e.md](../../developer/e2e.md#the-nuget-clients).

### Q-NUGET-35 · How the clients pod gets the dev CA, and what a test must set per run

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The dev CA is generated per cluster (cert-manager), so it cannot be in the image. `dotnet` reads its trust from OpenSSL
(`SSL_CERT_FILE`, `SSL_CERT_DIR`), Mono from its own store (`~/.config/.mono/certs`, filled by `cert-sync`). The pod's root
filesystem is read-only. NuGet keeps a package folder (`NUGET_PACKAGES`) and an HTTP cache (`NUGET_HTTP_CACHE_PATH`) in the home directory.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The entrypoint builds the trust at pod start | `entrypoint.sh` writes `$SSL_CERT_FILE` (the system roots plus the mounted CA), runs `cert-sync --user` on it, writes a `ready` file that the readiness probe checks, then becomes `fwd` | Every `kubectl exec` of every test finds the trust done; the CA is mounted, never baked; the pod is not ready before both runtimes trust the CA | A pod start takes a few seconds longer (the sync of about 120 roots) |
| (b) The CA is mounted and each test passes options | `-p:...`/`--ca` flags per call | No start step | `dotnet` and nuget.exe have no option for an extra CA; it would be a wrapper per call, with the sync cost on every Mono invocation |
| (c) The CA in the image | Built per cluster | No start step | The CA of a recreated cluster differs from the image's; a stale CA looks like a client bug (a stale copy of `.dev/pki/ca.crt` in a checkout showed exactly that while this was built: the clients failed on the certificate of a cluster that had been recreated) |

**Choice:** (a). A test gives every run its own `NUGET_PACKAGES` and `NUGET_HTTP_CACHE_PATH` below `/work`, because the
default folders are shared by all tests of a pod: a package already unpacked there, or a metadata document in the HTTP cache,
makes a restore skip the server and the counters of the test upstream (E3.2: one request per `.nupkg`) would count nothing.
`HOME` stays `/work` (an emptyDir), where Mono keeps its store.

**Rationale:** verified in a pod of the dev cluster (restricted security context, read-only root): both runtimes verify the edge
and the test upstream, and refuse a certificate without the CA. The development agent would revisit this if a client needs the CA
in a place this does not reach (a tool that reads `/etc/ssl/certs` directly): the entrypoint would then also write a hashed
directory for `SSL_CERT_DIR`.

**Applied in the spec:** none. Elsewhere: [test/e2e/nugetclients/entrypoint.sh](../../../test/e2e/nugetclients/entrypoint.sh),
[docs/developer/e2e.md](../../developer/e2e.md#the-nuget-clients).

### Q-NUGET-36 · The order of the checks of a push, and how a repeated push is told from a rebuild

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the identity of a package is inside it, so the permission on the ID, the number and the shadowing check can only be decided after the body is spooled and read (R-NUGET-005 step 5). R-NUGET-006 wants a repeated push to touch nothing and the commit to be safe against a concurrent delete. The data port already reads the SHA-512 of a stored `.nupkg` (it is the digest of the tombstone and of the journal entry); the specification compared the push with the stored lead item by SHA-256.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Decide outside the transaction, again inside it; compare by SHA-512 (chosen) | Spool, read the package, authorize the declared ID, ask the ownership rule early, then read the number from PostgreSQL alone: stored with the same SHA-512 answers 201 and ends; stored with other bytes, or tombstoned, answers 409; otherwise run the shadowing check and commit. The commit transaction locks the package row, reads the versions and the tombstone after it, and decides again | A replay holds no lock, writes no blob, no row, no revision and no event; one digest serves the replay, the tombstone and the journal; a refusal costs no transaction | The number is decided twice |
| (b) Compare by SHA-256 through the item store | Stat the canonical path of the `.nupkg` and compare the item's SHA-256 | The wording of the first version of the requirement | Needs the item row and its path rules where the data port has the facts; a second digest beside the one the tombstone and the journal use |
| (c) Decide only in the commit transaction | Every push goes to the commit | One place | A replay would write its blob and take the package lock only to change nothing; a refused push would cost a transaction |

**Choice:** (a). Identical bytes are SHA-512 equal, exactly as they are SHA-256 equal.

**Rationale:** the replay is the case the client's own retry produces (R-NUGET-032), so it must be cheap and must leave nothing behind. The early check is an optimization and a better answer; the safety is the check inside the commit, which is also what a push racing a hard delete meets. A push whose commit loses a race for the path (the item store answers 403 for a path that took other content) is read again and answers what the number now says. The development agent would revisit this if the stored blob stopped carrying its SHA-512.

**Applied in the spec:** R-NUGET-006 (the comparison is by SHA-512); R-NUGET-028 (the label of `quader_nuget_push_replayed_total` is `repo`, the label name R-OPS-007 allows; the generated `.nuspec` records an `artifact.deployed` of its own, because the item store records one per file). Code: [handlers_publish.go](../../../internal/formats/nuget/handlers_publish.go), [hooks.go](../../../internal/formats/nuget/hooks.go). Tests: `TestR_NUGET_006_IdenticalBytesOfAStoredVersionAnswer201AndChangeNothing`, `TestR_NUGET_006_AReplayChangesNothing`, `TestR_NUGET_006_ConcurrentPushesOfOneVersion`.

### Q-NUGET-37 · What a GET of a stored file serves

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `ServeCheck` runs before the core serves any stored item, on the flat-container routes and on `/files/` alike. The item row says nothing about listing or about a removed number; the NuGet rows and the tombstone do.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Serve a stored version, listed or not; refuse a tombstoned one and one without a NuGet row (chosen) | One lookup of the NuGet row and the tombstone by the version of the path | Unlisting hides a version from search and keeps it restorable (R-NUGET-007); a file that reached the repository around the format is not served (fail closed); the check keeps no state, so it holds on every replica | One indexed lookup per served file |
| (b) Refuse an unlisted version | Unlisting stops downloads | Closer to a withdrawal | Breaks the restore of every project pinned to the version, which is what unlisting is meant not to do |
| (c) Check only the tombstone | A version without a NuGet row is served | Cheaper by a join | A file with no document that lists it is served from `/files/` |

**Choice:** (a).

**Rationale:** the specification defines unlisting as not-in-search and not-in-autocomplete, with the version still in the version list and downloadable. A tombstone only exists for a version that is not stored, so a tombstoned file that is still an item (a restore in progress, a trashed version) must not be served either. The check applies to local repositories; a remote repository's rules join with its adapter. The development agent would revisit this when the trash can exists (P1) and decides what a trashed version's files answer.

**Applied in the spec:** none beyond R-NUGET-007, which says the same. Code: [servecheck.go](../../../internal/formats/nuget/servecheck.go), statement `NuGetServeState`. Tests: `TestR_NUGET_007_AServeCheckDecidesOnTheNuGetRows`, `TestR_NUGET_007_UnlistRelistAndDeleteOverHTTP`.

### Q-NUGET-38 · The roads around the push route: `Inspect` reads the package, the commit refuses it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-NUGET-32 made `Inspect` refuse every upload until the ingestion existed, so that no package is stored without its NuGet rows. The ingestion now exists for the push. The upload of the management API, copy and move reach the format through `Inspect` and `OnCommit`, and neither writes the generated `.nuspec` or the NuGet row.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Inspect` reads and names the package (422 for a refusal); `OnCommit` answers 501 to a commit that is not a push (chosen) | The identity and the rules are one code path; the kit's check 6 has a subject; the roads stay closed until their package exists | No package without its rows; the reading is tested once | The upload answers 501 after the body was read |
| (b) `Inspect` keeps refusing | Nothing changes for the roads around the push | Smallest | The kit's check 6 stays skipped with no subject, and the push has its reading in a function `Inspect` does not share |
| (c) Build the upload road now | The upload derives the path and writes the companions | Complete | It is the work of the package that builds upload, copy and move (R-NUGET-005) |

**Choice:** (a).

**Rationale:** the push answers 400 for what the package rules refuse (R-NUGET-005, the clients print the status), while `Inspect` answers 422 `content_refused` with the kit's contract (check 6 accepts 413 and 422) and as npm does. A path that names another ID or version than the package declares is refused, so that the identity a road authorizes is the identity the package declares. The development agent would revisit this when the upload road is built; the 501 then goes.

**Applied in the spec:** none (Q-NUGET-32 stays, its `Inspect` clause is replaced by this decision). Code: [format.go](../../../internal/formats/nuget/format.go) `Inspect`, [hooks.go](../../../internal/formats/nuget/hooks.go) `OnCommit`. Tests: `TestR_NUGET_005_InspectReadsTheIdentityOfAPackage`, `TestR_NUGET_006_AnUploadAroundThePushRouteIsRefused`, kit check 6.

### Q-NUGET-39 · A delete goes through the item store and the hook writes the tombstone

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a version leaves a local repository by the protocol `DELETE` in `delete` mode, by a raw or management delete of its `.nupkg`, and by a move (P1). Each must write the tombstone with the SHA-512 of the removed package in the transaction that removes the version (R-NUGET-006). The hook of the item store runs after the item rows are deleted, so the row that held the digest is gone when the hook runs.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The delete route removes the files through the package writer; `OnItemsRemoved` removes the version and writes the tombstone for every road; the removal event carries the SHA-256 of the removed content and the store reads the SHA-512 from the blob row (chosen) | One code path for the protocol, raw, management and move deletes | A raw delete cannot forget the tombstone; the route and the hook cannot disagree | A field is added to the contract's `RemovedItem` |
| (b) The route writes the tombstone and the rows, then removes the files | Reads the digest from the item before it goes | No contract change | A raw delete needs a second copy of the logic, which is the road a rule gets forgotten on |
| (c) Store the SHA-512 in `nuget_version` | The digest survives the item row | No contract change, one statement less | A column added to a migration that other work packages generate against; the digest would exist twice |

**Choice:** (a). `formats.RemovedItem` gains `SHA256`, set by the host and by the kit's Host. The blob row outlives the transaction, because its collection is queued.

**Rationale:** the rule "every removal writes a tombstone" is only safe where there is one place that removes. The generated `.nuspec` or an embedded file cannot be removed on its own while the package stays: the hook refuses that with 409 and the removal rolls back (Q-NUGET-13). A delete that finds a version without a package file fails whole (500) instead of removing the version without a tombstone. The development agent would revisit this if more formats need the digest of a removed item (the field is then part of the frozen contract anyway).

**Applied in the spec:** none (R-NUGET-005, R-NUGET-006 and R-NUGET-007 already say that a removal is a unit with a tombstone). Code: [hooks_remove.go](../../../internal/formats/nuget/hooks_remove.go), [handlers_delete.go](../../../internal/formats/nuget/handlers_delete.go), [formats/hooks.go](../../../internal/formats/hooks.go) `RemovedItem`, statement `NuGetInsertTombstone`. Tests: `TestR_NUGET_007_TheDeleteOfADeleteModeRepositoryRemovesTheVersionForGood`, `TestR_NUGET_005_ARawDeleteRemovesTheVersionAsAUnit`; that a delete through `/files/` reaches the hook and rolls back with it is the core's (`TestR_ARCH_008_FilesDeleteRunsOnItemsRemoved`, `TestR_ARCH_009_FormatHooksRunInTheItemTransaction`) and check 9 of R-ARCH-010 drives NuGet's `OnItemsRemoved`.

### Q-NUGET-40 · The reads of a hook run in its transaction

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the tombstone is read inside the commit transaction, after the package row lock (R-NUGET-006). The data port first read it on a connection of its own. Ten identical pushes at once, five on each of two replicas, answered nine of them 503 after the lock timeout of five seconds: each waiting transaction held a connection of the pool, and the one that held the lock needed a second connection to read the tombstone.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Store.Tombstone` takes the transaction; a nil transaction reads outside one (chosen) | The hook reads in the transaction that holds the lock | Needs one connection per request; sees the state the lock protects (READ COMMITTED) | A nil-able argument |
| (b) A second connection for the read | As written first | One signature | The pool can starve itself: a transaction waits for a connection that only the transactions it blocks can free |
| (c) A larger pool | The symptom goes at this load | No code | It returns at a higher load |

**Choice:** (a). A hook never takes a second connection.

**Rationale:** the failure is a property of the design, and the test that found it is part of the suite. `READ COMMITTED` makes a read in the transaction after the lock see every removal that committed before. The development agent would revisit this if the runner's isolation level changed.

**Applied in the spec:** none. Code: [store.go](../../../internal/formats/nuget/store.go) `Tombstone`, [internal/formatdata/nuget/store.go](../../../internal/formatdata/nuget/store.go). Tests: `TestR_NUGET_006_ConcurrentPushesOfOneVersion`, `TestR_NUGET_006_APushRacingAHardDeleteSeesTheVersionOrItsTombstone`.

### Q-NUGET-41 · The instant a document shows: whole seconds, UTC

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `published` appears in every catalog entry and leaf (R-NUGET-009). PostgreSQL keeps `published_at` to the microsecond; the replicas must send the same bytes for the same rows (R-NUGET-030), and the spec's own sketch shows `2026-10-28T09:14:03Z`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Whole seconds, UTC, `Z`, cut (chosen) | `2026-10-28T09:14:03Z` | Matches the sketch; one spelling whatever the zone or the driver; a time never reads later than it was | Two pushes within a second show the same instant |
| (b) Milliseconds | `2026-10-28T09:14:03.987Z` | Finer | A fraction no client uses; the sketch changes |
| (c) The stored microseconds | `…03.987654Z` | Lossless | Trailing zeros are trimmed or not depending on the formatter, a second way to differ between releases |
| (d) An offset (`+00:00`) as nuget.org writes it | `2026-10-28T09:14:03+00:00` | Looks like nuget.org's | Two spellings of UTC to keep apart; the clients parse both |

**Choice:** (a).

**Rationale:**
- The order of versions comes from the version rules, never from `published`, so no client needs finer resolution than a person reading the date.
- Cutting and not rounding means a document never shows a time later than the commit.
- The development agent would revisit this if a NuGet client orders by `published` and two pushes within a second matter.

**Applied in the spec:** R-NUGET-009 (the `published` row). Code: [document.go](../../../internal/formats/nuget/document/document.go) `Timestamp`. Tests: `TestR_NUGET_030_TimestampIsFixedPrecision`.

### Q-NUGET-42 · What a registration page URL answers

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-009 says a page URL is answered with the visible leaves inside its bounds at request time, so a URL from an older index stays valid. It does not say what happens when no leaf is inside, or when the bounds are no range.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A page for every range of an ID that has a visible version; 404 for bounds that are no range (chosen) | `lower`..`upper` inclusive, `count` 0 and an empty `items` when none is inside; `@id`, `lower`, `upper` in URL form | A URL from an older index never turns into an error because a version was deleted; the answer is the truth about the range | Any range of an existing ID answers 200 |
| (b) 404 when no leaf is inside | The page exists only while it holds a leaf | A URL that names nothing is an error | A client holding an older index fails its restore at the deletion of the last version of a page, and an ID's document turns on and off with deletions |
| (c) Only the bounds of the current index answer | A page is the page of the index being served | Strictest | Every push changes the bounds and breaks the pages of every cached index |

**Choice:** (a).

**Rationale:**
- It is the only option that keeps the promise of R-NUGET-009 for a delete, which is the one change that can empty a page.
- The extra 200s cost one read of rows the replica reads anyway for any other document of the ID.
- The development agent would revisit this if a client probes page URLs to find out whether an ID exists.

**Applied in the spec:** R-NUGET-009 (paging). Code: [registration.go](../../../internal/formats/nuget/registration/registration.go) `Doc.Page`. Tests: `TestR_NUGET_009_PageBoundsAreAnsweredAtRequestTime`, `TestR_NUGET_034_DocumentsOnAnEndpointWithExposureRules`.

### Q-NUGET-43 · What a catalog entry takes from the stored metadata

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `nuget_version.metadata` is a JSON object (R-NUGET-005) written at ingestion and rewritten by the reindex (R-NUGET-025); the registration documents render from it. The table of R-NUGET-005 names its keys but not what a registration does with an absent boolean, an empty group or an ID it cannot link.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A typed read of the documented keys, and absent stays absent (chosen) | `requireLicenseAcceptance` is shown only when the row holds it; a dependency group is kept with its `targetFramework` even when it has no dependency, and `{}` for a group with neither; `tags` is a list (a string is split on white space); `dependencies[].version` is the `range`; unknown keys are ignored; a damaged object is a 500 | Matches "absent values omitted"; an empty group keeps its meaning (the package needs nothing on that framework); a later release can add a key | A client that expects `requireLicenseAcceptance` always finds it absent for a package whose row lacks it |
| (b) Always emit `requireLicenseAcceptance` and an empty `dependencyGroups` as nuget.org does | Defaults filled in | Looks like nuget.org's | Documents show values the package never declared |
| (c) Pass the stored object through | The registration is the row | No mapping to keep | The row's keys (`releaseNotes`, `copyright`, `repository`, …) leak into a protocol that did not ask for them, and a key rename of the row changes the protocol |

**Choice:** (a). The keys are the ones of the table in R-NUGET-005.

**Rationale:**
- NuGet clients read an absent `requireLicenseAcceptance` as false and an absent `dependencies` as none, so omission costs nothing and declares nothing that was not declared.
- A group without a framework and without dependencies still tells a client something, so it stays.
- The reader is the contract with the writer: the work that writes the row must produce these keys, and the reindex repairs a row that does not.
- The development agent would revisit this if a client is found that requires the always-present members.

**Applied in the spec:** R-NUGET-009 (catalog entry mapping). Code: [metadata.go](../../../internal/formats/nuget/registration/metadata.go), [registration.go](../../../internal/formats/nuget/registration/registration.go). Tests: `TestR_NUGET_009_CatalogEntryFields`, `TestR_NUGET_009_ParseMetadata`, `TestR_NUGET_009_GoldenDocuments`.

### Q-NUGET-44 · How a document and a package file are delivered

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-002 fixes the weak validator and R-NUGET-009 the gzip hives; three details are left to the code: when gzip is chosen, whether a document carries a freshness lifetime, and which media type a package file has when the item row recorded another.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) gzip on explicit consent; no `Cache-Control` on documents; the media type of the protocol on files (chosen) | A wildcard in `Accept-Encoding` is not consent; the plain hive never compresses; a document is revalidated with its ETag; `.nupkg` is `application/octet-stream` and `.nuspec` `application/xml` | Every client reads the identity coding; a stale document cannot be served from a cache without asking; the type does not depend on who stored the item | One request per document and restore when the client's own cache has expired (NuGet keeps its HTTP cache for 30 minutes) |
| (b) A wildcard counts as consent | `Accept-Encoding: *` gets gzip | Fewer bytes for a client that never sends it anyway | A client that lists `*` may not read gzip |
| (c) `Cache-Control: private, max-age=N` on documents | As the npm documents do | Fewer requests | A client would keep a version list after a push for N seconds; a restore right after a push misses the version (R-NUGET-030's push-then-restore flow) |
| (d) The media type recorded in the item row | Whatever ingestion stored | One source | A row written by a restore or a reindex with another type changes the protocol |

**Choice:** (a). The validator's inputs are the render version, the repository and package ids, `packages.rev_seq`, the document, the key the document is served under, the base URL, the endpoint with its exposure fingerprint, the repository's `serving_version` and the paging settings; the content coding is not one.

**Rationale:**
- The push-then-restore flows of R-NUGET-030 cannot tolerate a lifetime on the version list.
- The paging settings are inputs because they change the bytes of an index, and a replica with other settings must not answer 304 for them.
- The development agent would revisit this if the cost of revalidation is measurable on a restore of a large graph; the answer would be a short lifetime on the registration pages only.

**Applied in the spec:** R-NUGET-008 (media types), R-NUGET-009 (bytes). Code: [documents.go](../../../internal/formats/nuget/documents.go), [handlers_flat.go](../../../internal/formats/nuget/handlers_flat.go), [document.go](../../../internal/formats/nuget/document/document.go). Tests: `TestR_NUGET_002_WeakETagIsSharedByGzipAndIdentity`, `TestR_NUGET_009_GzipHivesNegotiateAndThePlainHiveNever`, `TestR_NUGET_008_FilesOfAVersion`, `TestR_NUGET_009_PagingFollowsTheSettings`.

### Q-NUGET-45 · How `totalHits` stays exact for a caller whose reads are decided row by row

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-010 and R-AUTHZ-016 say `totalHits` counts only what the caller may read. The decision point answers a listing through `Resolver.ReadScope`: `ReadAll` (no per-row question), `ReadNone`, or `ReadRows` (a grant with package patterns, a token scope, an endpoint with exposure rules), where `MayRead(repo, package, version)` decides each row in memory. SQL cannot ask it. The answer for `ReadRows` must be exact, must not hold every match in memory, and must not show a version the caller may not read.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Scan in rank order, keep the page, count the rest (chosen) | The store returns the matches in rank order in batches of 500 with the keys and package types of every listed visible version; the format asks `MayRead` per version, counts the packages with a readable version and keeps only the entries of `[skip, skip+take)`; the page is then read once for the readable versions alone. A query that matches more than 200,000 packages answers 400 | `totalHits` is exact; memory is bounded by `take` (at most `nuget.search.max_take`) and one batch; `version`, `versions`, `packageTypes` come from readable versions only; `ReadAll` callers, the common case, keep the cheap SQL count and page | Time is linear in the matches for a `ReadRows` caller; a caller with a narrow grant on a very large repository must narrow the query |
| (b) Fetch a window of `skip + take` candidates and filter | Read `max_skip + max_take` candidates, drop the unreadable | One statement, constant cost | `totalHits` is not exact, and a page can be short or empty while readable packages follow it |
| (c) Push the grant into SQL | Pass the include and exclude patterns to the statement | Exact and paged by SQL | A second implementation of the pattern grammar, the token scope and the exposure rules that must agree with the decision point forever (R-API-029 decided against it for the package listing) |
| (d) Answer without an exact `totalHits` for these callers | `totalHits` is the size of the page | No scan | Breaks R-NUGET-010 and the acceptance criterion `totalHits: 1` |

**Choice:** (a). The bound of 200,000 is the one the package listings use for the same decision (R-API-029): above it the request answers 400 and never a partial count. The latest version a result shows is the latest the caller may read, and the `packageType` filter is decided on that version, so an unreadable newer version neither appears nor changes what the caller sees.

**Rationale:** exactness and the absence of a second grammar outweigh the cost of the scan, which only callers with row-level grants pay, and only on repositories with many matches. The development agent would revisit this if a deployment reports 400 for such callers (the scan would then move into a statement over the readable package names the decision point can hand over), or if profiling shows the scan dominates the CPU of a replica.

**Applied in the spec:** R-NUGET-010 (the implementation paragraphs). Code: [handlers_search.go](../../../internal/formats/nuget/handlers_search.go) `runSearch`, `searchRows`; [search.go](../../../internal/formatdata/nuget/search.go). Tests: `TestR_AUTHZ_016_SearchCountsOnlyWhatTheCallerMayRead`, `TestR_AUTHZ_016_SearchPagesOverTheReadableRowsOnly`, `TestR_AUTHZ_016_TheScanReadsKeysAndFetchesOnlyThePage`, `TestR_AUTHZ_016_ThePackageTypeFilterUsesTheLatestReadableVersion`, `TestR_AUTHZ_016_AScanBeyondItsBoundIsRefusedNotCutShort`, and the integration tests `TestR_AUTHZ_016_TotalHitsCountsWhatTheCallerMayRead`, `TestR_AUTHZ_016_ARowByRowScanCrossesItsBatches`.

### Q-NUGET-46 · What a package is matched by, which fields exist, and how a query is bounded

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-010 says a term matches "through `search_doc`", which is one vector per version, while a result is one object per package. The brief for the work package adds the fields `version:` and `owner:` to the ones in the requirement. Q-NUGET-12 chose token search over a trigram index, which loses a substring in the middle of a token, yet the requirement says a free-text term matches when "contained in the ID". A query is typed by anyone with `read`, and every term costs a test per package.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Match the latest visible version's row; substring by `strpos` on the ID; `version:` over the visible versions; `owner:` never matches; bounds of 1,024 bytes and 16 terms (chosen) | `DISTINCT ON (lower_id)` picks the row, every term is tested on it | What matches is what the result shows (title, tags and description of the latest version); the requirement's "contained in the ID" holds without an extension; the plan is the same for every term | A scan of the latest version of every package of the repository per request; text deep inside a word of a description is not found |
| (b) Match any version's row, then show the latest | Use the gin index on `search_doc` to find candidate versions | Uses the index | A package is found by a tag its latest version dropped; the result does not show why it matched |
| (c) Treat `owner:` as free text | The word `owner:alice` is searched in all fields | No field that matches nothing | A search for a person returns packages that happen to contain the word |
| (d) No bounds on the query | | Nothing to refuse | A request of thousands of terms multiplies the per-package test |

**Choice:** (a). Free text is matched by the ID substring or by the words of the term as prefixes, in the order written (the phrase operator), against the ID tokens (weight A) and the other fields; a field term reads that field of the metadata object. An unknown `field:` prefix stays free text. `owner:` is accepted so that a search for an owner does not turn into a word search, and matches nothing because a local package has no owners (the result has no `owners`). The rank tiers are exact ID, ID prefix, ID substring or token, other fields; ties by `lower_id` in byte order, so the order is the same on every installation whatever the collation of its database.

**Rationale:** one row per package is the only reading under which a result and a match agree. The cost of the scan is linear in the packages of one repository, which a local repository bounds by what its teams publish. The development agent would revisit this if a repository holds so many packages that the statement dominates a replica: the candidate set then returns to the gin index for the terms that are ID tokens and the substring test moves to a trigram index (an expand step, Q-NUGET-12). It would also revisit `owner:` if the requirement grows an owner table to read.

**Applied in the spec:** R-NUGET-010 (the table of fields, the ranking, the bounds, the implementation paragraph and three acceptance criteria). Code: [query.go](../../../internal/formats/nuget/search/query.go), [params.go](../../../internal/formats/nuget/search/params.go), [nuget_search.sql](../../../internal/meta/postgres/queries/nuget_search.sql). Tests: `TestR_NUGET_010_ParseSplitsTheQueryIntoTerms`, `TestR_NUGET_010_ParseBoundsTheNumberOfTerms`, `TestR_NUGET_010_ParamsRefuseWhatIsOutOfBounds`, and the integration tests `TestR_NUGET_010_RankingFollowsExactPrefixTokenAndOtherFields`, `TestR_NUGET_010_IDTokensAndSubstringsMatch`, `TestR_NUGET_010_FieldTermsLimitTheMatch`.

### Q-NUGET-47 · The search port: a count, a page, keys only, and a read of named versions

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the skeleton declared `Search(ctx, SearchQuery) ([]SearchHit, error)` and left the cut to the format. Q-NUGET-45 needs the format to count in two ways and to read the page of a scan with the readable versions alone.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Search` pages (`Offset`, `Limit`), `KeysOnly` leaves the metadata out, `Only` names the versions to read; `SearchCount` counts (chosen) | One method for the page and the scan, one for the count | The port stays two methods; the shared part of the statements is written once per statement | The twin of the port must honour the three query fields |
| (b) One method that returns every match | The format cuts | One method | Unbounded memory for the common caller |
| (c) A cursor object the format iterates | `OpenSearch` returns an iterator | Natural for a scan | A stateful value across the port and its transaction |

**Choice:** (a). `Only` replaces the terms and the page: the hits are the packages holding those listed versions, each with those versions alone and `Latest` the highest, so a version the caller may not read cannot reach the result through the metadata of a newer one. The tsquery text is built in the data port from the folded value of a term (letters and digits only, lower case), so no character a user types reaches the query language.

**Rationale:** it keeps the format free of SQL and the data port free of the permission model. The development agent revisits this if a second listing needs the same scan (autocomplete, R-NUGET-011), when the scan moves next to the shared code.

**Applied in the spec:** none (the port is not specified). Code: [store.go](../../../internal/formats/nuget/store.go), [read.go](../../../internal/formats/nuget/rows/read.go), [search.go](../../../internal/formatdata/nuget/search.go). Tests: the integration tests of Q-NUGET-45 and Q-NUGET-46, which run the three statements.

### Q-NUGET-48 · What the package screens read of a NuGet version, and where the README comes from

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the package screens of [api-and-ui.md](../api-and-ui.md) R-API-029 show a package under its original ID casing, a description, keywords, licenses, a README and a format-specific `metadata` object (the UI reads npm's members; the schema of the others is the format page's). The NuGet tables hold the metadata of a version as JSON (R-NUGET-005), not a README: the README is a file inside the `.nupkg` that the `.nuspec` names. R-NUGET-024 extracts it into a generated item, but that requirement is P1 and the ingestion of M3 does not write the item.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read the file out of the stored `.nupkg` when the README is asked for (chosen) | The data port opens the lead item's blob with ranged reads (the central directory, then the one entry), through a reader the composition root binds | Works for pushed and cached packages from M3 on; no column, no item and no write path; the same `nupkg` leaf that ingests reads it; only the README tab pays | A README view costs a few ranged reads of the object store; `hasReadme` is "the `.nuspec` names a README file", so a file that is missing, larger than 1 MiB or not UTF-8 gives `hasReadme: true` and a `404` README |
| (b) The generated `.embedded/readme` item of R-NUGET-024 | The ingestion extracts the file; the view reads the item | Cheap, and `hasReadme` is exact | P1: nothing writes the item in M3, so no package would have a README; the view would need an item reader as well |
| (c) The README text in `nuget_version.metadata` | The ingestion copies up to 1 MiB into the JSON | One SQL read | Every registration and search read carries it; a restore or a reindex rewrites it |

**Choice:** (a), with these rules for the rest of the view:

- The description is the `.nuspec` `description`, the `summary` when there is none; the keywords are the `tags`; the licenses are the license expression when the license element is of type `expression`, and none for a license file or a bare `licenseUrl`.
- `metadata` holds `id` (the declared casing of this version), `listed`, `title`, `summary`, `releaseNotes`, `copyright`, `language`, `minClientVersion`, `licenseUrl` (by Q-NUGET-196), `homepage` (`projectUrl`), `repositoryUrl`, `authors` (the authors string split at commas), `tags`, `packageTypes` (the names), `dependencyGroups` (`[{"targetFramework", "dependencies": [{"id", "range"}]}]`, a flat dependency list being one group without a framework) and, when true, `requireLicenseAcceptance` and `developmentDependency`; a member that does not apply is absent. `authors`, `homepage` and `repositoryUrl` are the names the UI already reads for npm.
- Versions order by `version.Compare`; two spellings NuGet treats as one version (the case of a label) are broken by the string, so the order is total as check 11 demands.
- `Stored` lists every live version of the ID, listed or not, in the URL form: newest arrival first for a local repository (the version id grows with every insert), newest published first for a remote one (the version id breaks a tie). A remote repository lists the versions it has cached, as the packages API does (R-API-029: remote repositories contribute their cached versions only); the version list of the upstream is a cached document and not a row. A virtual repository stores nothing.
- `Withheld` is empty: NuGet withholds no stored version. A removed version has no row but its tombstone (R-NUGET-006), and the replay of a restore reports the versions it would revive without touching them (Q-NUGET-10).

**Rationale:** (a) is the only option that gives M3 a README without a second ingestion path, and the cost lands on the one tab that needs it. The deviation of `hasReadme` is small and visible (an empty README tab); the exact answer needs the flag the P1 extraction can write when it lands, and the development agent would revisit this then: R-NUGET-024 can make `hasReadme` exact by writing the item and the view can read that instead. The ranged reads are not verified against the blob digest ([storage.md](../storage.md) R-STOR-013 verifies full reads only); the text is rendered by the sanitizer of R-UI-008, never executed.

**Applied in the spec:** none in a requirement; this block is the schema of the `metadata` object that [api-and-ui.md](../api-and-ui.md) R-API-029 leaves to the format page. Code: [view.go](../../../internal/formats/nuget/view.go), [formatdata/nuget/view.go](../../../internal/formatdata/nuget/view.go), [nuget_view.sql](../../../internal/meta/postgres/queries/nuget_view.sql), [wire_nuget_blobs.go](../../../internal/app/wire_nuget_blobs.go). Tests: `TestR_API_029_NuGetDescribesSummaryAndDetails`, `TestR_EP_016_NuGetStoredListsWhatTheRepositoryServes`, `TestR_API_029_TheDataPortReadsTheViewFromPostgreSQL`.

### Q-NUGET-49 · The setup snippets: one command or file per client, the credential only where it is needed

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-026 and R-UI-018 fix the commands. The core rewrites the token reference of a template by the reader's credential mode and, for a reader without credentials, drops every line that holds a reference (R-API-030). A NuGet command is one line with a continuation; dropping the line that holds `--password` leaves the line before it ending in a backslash, and dropping the `ClearTextPassword` line of a `nuget.config` leaves a source with a user name and no password. The user name is not checked (R-NUGET-012); `SetupData.Username` is not filled by the API, and the kit's check 8 refuses the word "token" in a template.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The credential part is conditional on `RequiresAuth`, with a fixed user name `quader` (chosen) | The `--username … --password …` part, its nuget.exe counterpart and the `packageSourceCredentials` block sit inside a conditional on `RequiresAuth`; the API clears `RequiresAuth` for credentials=none | One command per snippet, as the specification shows; an anonymous reader and a repository open to anonymous readers get a complete command and a valid file; no dropped-line case | A repository open to anonymous readers gets a snippet without credential even when the reader asked for the environment reference (a restore needs none; a push carries the API key) |
| (b) Always the credential, as npm's `.npmrc` | The credential is on a line of its own | The same shape for every reader | For credentials=none the line goes and leaves a dangling continuation or a source with a user name only |
| (c) Two commands: `add source`, then `update source … --username … --password …` | The credential line is a command of its own | Drops cleanly | Two commands where the specification shows one; `update source` is a different command to explain |

**Choice:** (a). The user name is the fixed `quader` (the specification's earlier `token` is a word check 8 refuses in a template, and `<username>` would need the API to fill a field it does not). The `dotnet` snippets come for a POSIX shell and for PowerShell, the `nuget.exe` snippets for cmd and PowerShell, each in the token spelling of its language (Q-API-187 to Q-API-189); the `nuget.config` is a file template for all three clients. Visual Studio has the `nuget.config` and the `PackageReference` of a project: the install template places the version through `VersionSpec` as `" Version="<version>`, which closes the `Include` attribute and opens the `Version` attribute, so the API's one substitution yields `<PackageReference Include="acme.widgets" Version="1.2.3" />`. The publish snippet names the repository the reader chose (a virtual repository forwards the push) and carries the token as the API key.

**Rationale:** the failure of (b) and (c) is in the one case the snippets exist for: a copy that works. (a) keeps the specification's single command and moves the decision to the data the API already clears. The development agent would revisit this if users of anonymously readable repositories need the credential in the file for pushes: the API key travels with the command, so none has asked. A push with `credentials=none` is one line that holds the reference and is dropped whole; a signed-in reader who asks for that gets an empty publish snippet (the guide's publish section is empty for an anonymous reader anyway).

**Applied in the spec:** R-NUGET-026 (the commands and the paragraph "Which snippets exist, as built"); [api-and-ui.md](../api-and-ui.md) R-UI-018. Code: [setup.go](../../../internal/formats/nuget/setup.go). Tests: `TestR_NUGET_026_TheTemplatesSpellTheCredentialInTheirOwnSyntax`, `TestR_NUGET_026_TheNuGetConfigIsWellFormed`, `TestR_NUGET_026_TheCommandsAreTheOnesOfTheSpecification`, `TestR_NUGET_026_TheInstallTemplatesTakeAVersion`, `TestR_NUGET_026_TheSetupSnippetsOfEveryClient`, `TestR_NUGET_026_TheSetupWithoutACredential`.

### Q-NUGET-50 · The guide: its sections, its clients, and the classes that are not registered yet

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-UI-049 and R-UI-019 want a guide for every class and every client the format supports, from the phase the format ships. The descriptor lists the class `local` only until the adapters of the others exist (Q-NUGET-28), and check 8 fails a guide section written for a class the descriptor does not list. Visual Studio has no command to push, unlist, relist or delete. The audit topic of the npm guide has no NuGet counterpart before the vulnerability information of R-NUGET-023 (P1).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Write all three classes now; `Guide()` returns the sections of the registered classes (chosen) | `guideSections()` holds the text of every class; `Guide()` drops a class the descriptor does not list from a section's classes, and a section left without class | The text exists and is tested from the first day (the tests render all three classes); the remote and virtual class need no guide work when they land; check 8 passes | The remote and virtual text cannot be reached through the API until the class is registered |
| (b) Write the text of a class with its adapter | The sections are added in WP3.2a and WP3.2c | Nothing unreachable in the code | Contradicts R-UI-019 for the phase in which the format ships its guide; the class text is written without the whole format around it |
| (c) Declare the classes in the descriptor now | The descriptor lists three classes | The guide is reachable for all | `formats.Validate` refuses a class without an adapter (Q-NUGET-28) |

**Choice:** (a). The sections are `what` (one per class), `configure`, `authenticate`, `install`, `publish`, `maintain`, `lockfiles`, `endpoint` and `troubleshooting`; no `audit` section. `publish` and `maintain` are written for `dotnet` and `nuget` only, for the classes `local` and `virtual`. The troubleshooting table names the codes of the push (`nuget_version_exists`, `nuget_version_deleted`, `nuget_version_reserved`) with the status the specification gives them; the test accepts a code that the ingestion has not registered yet with that status and checks it like any other once it is.

**Rationale:** the guide is the user's documentation of the format; the text for a class must not wait for the code of the class. The development agent would revisit this when the remote and virtual adapters land: the change that lists the class deletes nothing here, and the kit then covers the class's sections as well.

**Applied in the spec:** R-NUGET-026 (the guide bullet). Code: [guide.go](../../../internal/formats/nuget/guide.go), [guide/](../../../internal/formats/nuget/guide). Tests: `TestR_UI_049_NuGetHasAGuideForEveryVariant`, `TestR_UI_049_TheNuGetTroubleshootingCodesAreQuaders`, `TestR_UI_049_EveryCodeTheNuGetGuideNamesExists`, `TestR_NUGET_026_TheGuideStatesTheDefaults`, `TestR_UI_049_TheNuGetGuideShowsTheSnippetsOfTheClientSetup`.

### Q-NUGET-51 · What a NuGet remote stores of an upstream, and where its registration pages live

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-015 lists the descriptors of a remote (the service index, the version list, the registration index and "every non-inlined page") and the three hives a client can ask for. The engine stores a metadata document per path and variant, keeps it fresh, and uses the URL map for metadata paths as well (Q-ARCH-268). The page path of the table was `page/{n}.json`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One variant `doc`, the bytes of the upstream as they came; one upstream hive stored (`RegistrationsBaseUrl/3.6.0`, else `/3.4.0`, else the unversioned type); the three hives are renderings; a page is keyed by its bounds, `page/{lower}/{upper}.json` (chosen) | The registration index is stored once and its non-inlined pages once each, under the paths the engine collapses and refreshes | One upstream request per document and period however many hives clients use; a stored page that is fresh can only ever be served for the range it holds | An upstream that has only the unversioned hive shows no SemVer 2.0.0 versions in any hive |
| (b) One stored document per Quader hive | Three upstream hives are fetched | A hive could be passed through | Three times the requests and the storage; a client of the SemVer 1 hive would fetch a document the SemVer 2 hive already holds |
| (c) A page keyed by its position, `page/{n}.json` | The sketch of R-NUGET-015 | Short paths | The index can name another range for position `n` while the entry for `n` is still fresh, and Quader would serve the old range's leaves for the new bounds until the entry expires |

**Choice:** (a). The service index is the discovery document at `.nuget/index.json`; a feed whose index lacks `PackageBaseAddress/3.0.0` or every registration type answers the first request with 502 `upstream_error` naming the resource, and nothing is stored (Q-NUGET-14). The index's `PrepareFill` records the URL-map row of a page whose address is not the one derived from the registration base, and of a leaf whose `packageContent` is not the derived package address; a derived address needs no row.

**Rationale:** the engine already owns freshness, collapsing and the circuit per path, so every document that has its own path gets them; the hive, the paging and the SemVer 2.0.0 filter are functions of the stored bytes and the serving repository (Q-NUGET-52), so they cost no request. The development agent revisits this when an upstream turns up that serves the SemVer 2.0.0 hive only in a form the stored hive cannot supply, or when a measurement shows that stored pages of old bounds pile up faster than the cache's retention removes them.

**Applied in the spec:** R-NUGET-015 (the table row of the registration documents). Code: [remote.go](../../../internal/formats/nuget/remote.go) `parseTarget`, `PrepareFill`, `RegistrationPagePath`; [discovery.go](../../../internal/formats/nuget/remote/discovery.go). Tests: `TestR_NUGET_015_ACanonicalPathIsTakenApartOrIsNoResourceOfARemote`, `TestR_NUGET_015_PrepareFillRecordsOnlyTheAddressesThatAreNotTheDerivedOnes`, `TestR_NUGET_014_DiscoveryPicksTheResourcesInTheOrderOfTheSpec`, `TestR_NUGET_015_PrepareFillRefusesADocumentThatIsNotWhatItsPathPromises` with the engine's `TestFillRefusal` (a refused service index is not stored), `TestR_NUGET_015_AnIDWithManyVersionsIsRePagedAndCollapsed`.

### Q-NUGET-52 · A remote's registration is parsed and rendered again; what it keeps of the upstream's entry

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by Q-NUGET-85**: `deprecation` and `vulnerabilities` are kept without the upstream's `@id` and `@type`, and `advisoryUrl` joins the web links of people; by Q-NUGET-83 for the bounds of one rendering.

Context: R-NUGET-015 says the stored upstream documents stay unchanged, registration documents are not passed through, Quader renders its own index, pages and leaves with the paging of R-NUGET-009, catalog entry properties are copied and unknown properties are kept. Every address in the rendered documents except `projectUrl`, `licenseUrl` and `iconUrl` must be Quader's. An upstream may store a hive gzip-coded whatever the request asked for.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Parse the stored index and pages into the rows the local renderer reads, keep `deprecation`, `vulnerabilities` and the unknown members that hold no address, and render with `registration.Doc`; inflate a gzip-coded document within the bound (chosen) | One renderer for both classes; the hive filter, the paging and the addresses are the renderer's | Deterministic bytes; the same `ETag` on every replica | A member that holds an address is not kept, and a catalog entry's order of members is Quader's |
| (b) Pass the stored document through and replace the upstream's addresses in the text | A textual rewrite | Every member is kept | It cannot re-page (R-NUGET-009), cannot filter a hive, and misses an address in a member it does not know |
| (c) Keep every unknown member | (a) without the address rule | Nothing is lost | An unknown member such as `readmeUrl` or an alias list would carry the upstream's address into a document that must not |

**Choice:** (a). `readmeUrl` is left out as R-NUGET-009 says. A member is Quader's own in any letter case of its name (`PackageContent`, `ID`), and an address is a text that starts with a scheme and `://`, with `//` or as a UNC path (`\\host\x`), so neither is among the unknown members that are kept. The SemVer 2.0.0 flag of a version is the flag of its version and of the bounds of its dependency ranges (R-NUGET-004). A leaf whose version does not parse is left out; a missing `listed` is true; a missing ID is the ID of the request. `authors` as a list and `tags` as a string are read as well. The `ETag` of a document is a hash of the render version, the repository, the serving key, the response base URL, the endpoint with its exposure fingerprint, the configuration version, the paging, and the SHA-256 of every stored document the rendering reads; it is computed before the rendering, so a 304 costs the reads of the engine and no parse. The pages an index does not inline are listed from the replica's rendition cache under the index's digest, so the index is parsed once per document, not once per request. `Rewrite` of the adapter renders the semver2 hive with the default paging.

**Rationale:** the renderer is the one the local class tests pin down byte by byte, and a remote differs from a local repository only in where the rows come from. The address rule is the only way to keep "unknown properties are kept" and "no upstream address" true at once. The development agent revisits this if a client turns out to read a member that the address rule dropped.

**Applied in the spec:** none (R-NUGET-015 already states the behaviour; the address rule is the detail). Code: [catalog.go](../../../internal/formats/nuget/remote/catalog.go), [documents.go](../../../internal/formats/nuget/remote/documents.go), [handlers_remote.go](../../../internal/formats/nuget/handlers_remote.go), [registration.go](../../../internal/formats/nuget/registration/registration.go). Tests: `TestR_NUGET_015_ConvertTakesTheMetadataTheDocumentsRender`, `TestR_NUGET_015_NoAddressAndNoSecondIdentityOfTheUpstreamIsPassedThrough`, `TestR_NUGET_004_ARangeWithASemVer2BoundMakesTheVersionSemVer2`, `TestR_NUGET_009_ARemoteRegistrationIsRenderedPerHiveWithTheDocumentsOfTheUpstream`, `TestR_NUGET_015_RegistrationsAreRenderedOnTheServingRepository`, `TestR_NUGET_015_AGzipHiveIsAnsweredToEveryClientInTheCodingItAccepts`, `TestR_ARCH_028_DecodeInflatesGzipWithinTheBoundAndOnlyThen`, `TestR_NUGET_015_TheValidatorOfARemoteDocumentFollowsTheStoredBytesAndTheServingRepository`.

### Q-NUGET-53 · The packages a remote caches: inspected before they are stored, recorded with origin `cache`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by Q-NUGET-84**: only content no reader takes for a package is served without the identity check, every other refusal of the reader is 502 `upstream_package_mismatch`; the declared ID is compared as a client lower-cases it, not under case folding, and the rows take the path's ID.

Context: R-NUGET-015 parses every cached `.nupkg` like an upload, records it with the rows of origin `cache`, serves and caches a package that cannot be read, and refuses a package whose declared identity is not the asked one with 502 `upstream_package_mismatch`. Q-ARCH-267 gives the format a hook that runs before the item is committed and before a byte reaches a client.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `InspectFill` reads the package and holds its identity to the path; an unreadable package gives no inspection; `OnCommit` of a fill records the version from the inspection, and the removal of a cached item removes its version (chosen) | The hook is the check, the commit hook is the record | Nothing is stored for a mismatch; the rows are written in the transaction that stores the item | The hook had no replica, so the archive limits were the defaults (H-336, closed by Q-NUGET-171) |
| (b) Record the rows from the registration | No inspection | Rows exist before the package | The rows would be the upstream's word, and a package that was never fetched would be a version (H-337) |
| (c) Refuse an unreadable package with 502 | Stricter | No uninspected bytes in the cache | R-NUGET-015 serves and caches what it cannot read, and a feed with an unusual package would fail a restore |

**Choice:** (a). The ID of the `.nuspec` is compared with the path's under Unicode simple case folding (`id.SameID`), the version by its URL form; the ID passes the upstream rule only through that equality, because the path's ID was validated by it. A symbol package is not refused. A version that is recorded already (the item was evicted and fetched again) keeps its row and takes the new item as its lead item. Nothing is claimed, no tombstone is written and no event is recorded: no request published anything and a remote has no owners. The removal of a `.nupkg` of a remote's cache (an eviction, the items API) removes the version row with its NuGet row and raises the package's revision, and writes no tombstone, because a remote can fetch the version again. An unreadable package is logged where it is found and counted at the commit, where the replica is known: `quader_nuget_remote_unparseable_packages_total{repo}` (the spec's label `repository` is `repo`, as for `quader_nuget_push_replayed_total`).

**Rationale:** the identity is the only check an upstream without a digest allows (H-35); doing it in the hook keeps every waiter of the fetch on one verdict. The development agent revisits the limits when the contract gives a fill hook the replica (H-336). Revisited on 2026-12-03: [Q-NUGET-171](#q-nuget-171--a-cached-package-is-read-within-the-replicas-archive-limits).

**Applied in the spec:** R-NUGET-028 (the label of the counter). Code: [remote_fill.go](../../../internal/formats/nuget/remote_fill.go), [hooks.go](../../../internal/formats/nuget/hooks.go), [hooks_remove.go](../../../internal/formats/nuget/hooks_remove.go). Tests: `TestR_NUGET_015_InspectFillHoldsTheDeclaredIdentityToThePath`, `TestR_NUGET_003_InspectFillComparesANonASCIIIDAsAClientLowerCasesIt`, `TestR_NUGET_015_AnUnreadablePackageIsServedAsItCameAndGetsNoRows`, `TestR_NUGET_015_AFilledPackageIsRecordedWithTheRowsOfOriginCache`, `TestR_NUGET_015_RemovingACachedPackageRemovesItsVersionAndWritesNoTombstone`, `TestR_NUGET_015_InspectFillHoldsTheDeclaredIdentityToThePath`, `TestFillHook` (`test/integration/proxy`), `TestR_NUGET_015_APackageThatIsNoPackageIsServedAsItCameCountedAndGetsNoRows`.

### Q-NUGET-54 · The `.nuspec` of a remote, and a package address the flat container does not serve

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-015 extracts the `.nuspec` from the cached `.nupkg` and falls back to the upstream's, and fetches the leaf's `packageContent` when the flat container answers 404 for a version the registration lists. The engine has one upstream URL per path (the derived one, or the URL-map row), records a 404 of an artifact as a negative entry, and has no second candidate.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The `.nuspec` is fetched from the upstream as an artifact of its own; the leaf's address is used once a registration of the ID that Quader read has recorded it in the URL map (chosen) | Two paths, two cached artifacts; the map row is the address | No engine change; a restore from the flat container, as every client does, is one request per file | The `.nuspec` costs a request of its own and is not checked; the first request of a version whose flat container address differs from the registration's, before any registration was read, is the flat container's 404 |
| (b) Read the `.nuspec` out of the cached package and fall back to the upstream | The spec's sketch | One fetch for both files | The hook would have to store a second item of a fill, which the contract does not offer |
| (c) After a 404, read the registration and ask again | The spec's sketch | Covers the first request | The 404 is a negative entry for the path (R-REPO-028) and the second request would meet it; the engine would have to offer a candidate list |

**Choice:** (a). The registration read of an ID records the leaf addresses that differ from the derived ones, and the next request of that version uses the recorded address (`TestR_NUGET_015_PrepareFillRecordsOnlyTheAddressesThatAreNotTheDerivedOnes`, `TestURLMap` of `test/integration/proxy`). A client that restores from the flat container alone, against a feed whose flat container lacks a version its registration lists, is served by Quader as the feed serves it: 404.

**Rationale:** the protocol's package content resource is the flat container, which a conforming feed serves for every version it lists (the test upstream does); the fallback protects against a feed that does not, at the cost of a contract change (a candidate list in the engine). That a real feed needs it is not verified. The development agent revisits this when a feed turns up where the first request fails, by adding the candidate to the engine.

**Applied in the spec:** R-NUGET-015 (the two table rows). Code: [remote.go](../../../internal/formats/nuget/remote.go) `packageMapping`, `UpstreamRequest`. Tests: the one named above, `TestR_NUGET_015_PrepareFillRecordsOnlyTheAddressesThatAreNotTheDerivedOnes`, `TestR_NUGET_015_APackageFileOfARemoteIsFetchedThroughTheEngineAfterTheReadPermission`.

### Q-NUGET-55 · The seam for the forwarded search: the adapter maps the search resource, a remote searches its cache until then

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the forwarded search of a remote (R-NUGET-016) is a later work package. The contract passes a `Volatile` request through `RemoteFetcher.Query`, which asks the adapter for the upstream request with `UpstreamQuery`. The road of `Query` builds the adapter's context without the discovery document (`internal/formathost/query.go`), and the search resource is announced in the service index.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The adapter maps the query to the search resource of `RemoteContext.Discovery` and answers an internal error when it is absent; the road of `Query` is extended by the work package that forwards (chosen) | The format side is done and tested; the host side is one call | The seam is exercised by a unit test; nothing changes in the engine now | The forwarded search needs a change in the host before it works |
| (b) Extend the road of `Query` in this package | The seam works end to end | Complete | It changes the host and the contract's tests of the engine, which belong to the package that forwards |
| (c) A reserved parameter that carries the resolved search URL | No host change | Works now | The key of the cached answer would hold an address the format put in; a second way to address the upstream beside the service index |

**Choice:** (a). Until the forwarding exists, the search of a remote repository answers from the NuGet rows of its cache (origin `cache`), as R-NUGET-016 describes for `nuget.forwardSearch: false`; the setting `forwardSearch: true` has no effect yet. The `Query` of a remote is not called by the format.

**Rationale:** the host side belongs to the package that gives the setting a meaning. The development agent revisits this when that package starts: it resolves the discovery document in `internal/formathost/query.go` the way `fetcher.discover` does and hands it to `UpstreamQuery`.

**Applied in the spec:** none. Code: [remote.go](../../../internal/formats/nuget/remote.go) `UpstreamQuery`, [discovery.go](../../../internal/formats/nuget/remote/discovery.go) `SearchURL`. Tests: `TestR_NUGET_016_TheQuerySeamMapsAPassThroughSearchWhenTheIndexIsResolved`, `TestR_NUGET_015_SearchURLSortsTheParameters`, `TestR_NUGET_015_APackageIsCachedWithItsRowsAndServedWhenTheUpstreamIsDown` (the cache-only search).

Revisited on 2026-11-02, when the forwarded search was built (finding F-20 of the phase 4 review): the choice stands, and the condition it named has come. The host resolves the service index on the road of `Query` the way `fetcher.discover` does and hands it to `UpstreamQuery` ([architecture.md](../architecture.md) Q-ARCH-282); the seam needed no change of the frozen contract. `forwardSearch: true` now forwards, and the sentence "the setting has no effect yet" of the choice no longer holds. What a forwarded answer becomes is Q-NUGET-78, when a remote forwards Q-NUGET-79, the names the withheld-query rule asks about Q-NUGET-80, and a remote member's part of the merged search Q-NUGET-81.

### Q-NUGET-56 · What the members of a virtual repository hand to the merge, and what the merge hands back

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by Q-NUGET-82**: a remote member's registration is read by the adapter from the stored index, inflated, and the pages it lists by address, and is merged whole; the merge fingerprint includes the merged bytes.

Context: the merged-metadata cache stores one entry per virtual repository, canonical path and variant, and keeps it until a member's revision changes. NuGet serves the same ID in three hives, under the address of whichever virtual repository the client named, with an exposure view of its endpoint, and a remote member stores the upstream's documents unchanged (R-NUGET-015). The merge must take one document per member and give one document back.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Merge rendered documents | Each member renders the registration for the serving address and hive; the merge splices the pages | The merged bytes are the answer | One cache entry per hive and per address; the remote document is rewritten before the merge; the paging of the union is computed from rendered pages |
| (b) A neutral document per member and a neutral merged document, rendered after the cache (chosen) | A local member hands over its stored versions with their metadata, a remote member its stored upstream index with every page inlined, the version list is the flat container's own document; the merge picks the entry of each version by tier and position and records the member; the handler renders the hive, the paging and the addresses | One cache entry serves three hives and every address; the merged bytes hold no URL a request chose; the same rendering code as a local repository, so the paging and the SemVer 2 rule cannot differ | The handler parses the merged document on a rendition miss; the remote adapter must be able to hand over an index with its pages inlined |
| (c) Merge the leaves from the leaf URLs | Fetch each leaf | None | A request per version |

**Choice:** (b). The paths are the ones R-NUGET-015 stores (`{lower_id}/index.json` and `{lower_id}/.registration/index.json`), the variants are `flat` and `registration`. A page the upstream lists by URL alone cannot be merged: the member fails as an upstream failure, and the merge never lists a prefix of its versions. The validator is the weak value of R-NUGET-002 over the merge fingerprint of the engine (the members after pin rules and claims, the revision of each local member, the digest of each remote document) and the serving inputs; a partial merge keeps neither the engine's entry nor the rendition.

**Rationale:** the engine already stores one entry per member set, and the ETag inputs of R-NUGET-002 are exactly the fingerprint; rendering after the cache keeps the format's single rendering path. The development agent revisits this when a remote repository with more than a few thousand versions of one ID makes the inlined index too large to merge on every rebuild (the member document would then carry only the entries of the versions the merge window shows), or when a second hive needs different member documents.

**Applied in the spec:** R-NUGET-017 (member documents, the partial merge, the per-ID read check). Code: [merge.go](../../../internal/formats/nuget/merge/merge.go), [upstream.go](../../../internal/formats/nuget/merge/upstream.go), [virtual.go](../../../internal/formats/nuget/virtual.go), [handlers_virtual.go](../../../internal/formats/nuget/handlers_virtual.go). Tests: `TestR_NUGET_017_TheVersionListIsTheUnionAscendingByPrecedence`, `TestR_NUGET_017_AVersionComesFromTheMemberTierResolutionWouldPick`, `TestR_NUGET_017_ARemoteMemberWithPagesByAddressIsMergedWhole` (Q-NUGET-82), `TestR_NUGET_017_ARegistrationEntryComesFromTheMemberTierResolutionPicks`, `TestR_NUGET_017_APartialMergeIsServedAndNeverKept`, the conformance kit's check 5, and the integration test `TestR_NUGET_017_APushToAMemberIsVisibleThroughTheVirtualRepositoryAtOnce`.

### Q-NUGET-57 · Claims and pin rules keep a package away from local members in a search too

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-018 step 2 removes the results of *remote* members for the IDs that the pin rules and claims keep away. The version list, the registration and the download apply the same rules to local members (R-NUGET-017: a pin rule names the members that contribute, a claim leaves only the local members holding the most specific claim).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Remote members only | As written | Fewer calls | A search lists a local package that the version list of the same virtual repository answers 404 for; a client that picks it from the search fails on restore |
| (b) Every member (chosen) | `Resolver.KeepsAway(member, lower_id)` for each result of each member | Search, list, registration and download agree; the call reads the replica's in-memory index and runs no query | One in-memory lookup per result of the window |

**Choice:** (b). The totals are reduced by the removals, as for remote results.

**Rationale:** the requirement states the rule for the case that mattered when it was written (a remote member reaching an internal ID); the rule itself is the virtual repository's, not the member class's. The development agent revisits this if the lookup shows in a profile of a search at the largest window.

**Applied in the spec:** R-NUGET-018 step 2. Code: [search_virtual.go](../../../internal/formats/nuget/search_virtual.go) `runVirtualSearch`. Tests: `TestR_NUGET_018_AClaimOrAPinRuleKeepsAPackageAwayFromAMember`.

### Q-NUGET-58 · The window, the order and the total of a merged search

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-018 fixes the shape (each member asked for `min(skip + take, window)` results from 0, exact ID first, member order, deduplication by `lower_id`, an estimated total) and leaves the setting a proposal. Open: the bounds of the setting, what a page that crosses the window shows, what counts as an exact ID, and which total a page past the window answers.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `nuget.search.virtual_merge_window`, default 1000, 1 to 10000; the page ends at the window; an exact ID is a free-text word or an `id:` or `packageid:` term equal to the `lower_id`; a page at or beyond the window asks the members to count only (chosen) | A hard bound of work per request, independent of `skip`; the response never shows a position the merge did not fully order | `totalHits` stays meaningful beyond the window; the members' cost is the count alone | A client that pages past the window gets an empty page and must narrow the query |
| (b) The window grows with `skip` | Ask for `skip + take` | Deep paging works | Unbounded work per request, against `max_skip` of 3000 and `max_take` of 1000 |
| (c) A page that crosses the window shows what the members returned | The merge is longer than the window | Fewer empty pages | The order beyond the window is not the merge order |

**Choice:** (a). The total is the sum of the members' counts minus the removals and the duplicates seen in the window, and never below the number of packages the merge holds. The members are asked in parallel; the first error fails the request, because a local member's failure is the replica's.

**Rationale:** the window is the only protection against a deep skip multiplying the work by the number of members. The development agent revisits this if a deployment pages beyond 1000 results of a virtual repository in practice, or when the forwarded search of a remote member (R-NUGET-016) makes the cost of one member high enough to ask the remote for fewer results than the local members.

**Applied in the spec:** R-NUGET-018 steps 5 and 6 and its configuration block. Code: [nuget.go](../../../internal/config/nuget.go) `VirtualMergeWindow`, [search_virtual.go](../../../internal/formats/nuget/search_virtual.go). Tests: `TestR_NUGET_018_ThePackagesOfTheMembersAreMergedInTheOrderOfTheRequirement`, `TestR_NUGET_018_ThePageIsCutFromTheMergeAndTheMembersAreAskedForTheWindow`, `TestR_AUTHZ_016_TheReadScopeOfTheCallerAppliesToEachMemberSeparately`, and the integration test `TestR_NUGET_018_SearchMergesTheLocalMembers`.

### Q-NUGET-59 · A write to a virtual repository without a deployment target is refused with 403

Status: **Superseded by [Q-REPO-549](../repositories-and-proxy.md#q-repo-549--every-formats-write-to-a-virtual-repository-without-a-deploy-target-answers-405)** (the development agent, 2026-12-12): every format answers 405 `no_deploy_target` to a caller past the gate, from the decision's own error. The text below is the record.

Context: R-NUGET-019 says that without a deploy target a publish answers 405 `no_deploy_target`. The coarse check of the dispatcher decides the route's action on the addressed repository before the class is looked at, and the decision point (R-AUTHZ-009 rule 5) denies a write on a virtual repository that has no deployment target, for every caller including an administrator. The 405 of the dispatcher is therefore not reached; the npm format meets the same fact (R-NPM-029).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Accept the 403, change the requirement (chosen) | The write is refused with 403 `forbidden`, nothing is stored, the service index lists no publish resource | No change to the decision point for one format; the refusal is safe | The client sees 403 and not the clearer 405 |
| (b) Let the decision point admit the write so that the dispatcher answers 405 | A change in `internal/authz` | The message names the cause | A cross-format change of the decision point, outside the format; an admitted write on a repository that cannot take it |
| (c) Answer 405 from the format | The format checks the target before the dispatcher | Same message | The coarse check has refused already |

**Choice:** (a). The service index lists the publish resources exactly when `Resolver.DeployTarget` resolves one, so a client reads from the index that the repository takes no push.

**Rationale:** the refusal is the same fail-closed outcome with a less specific code. The development agent revisits this if the owner wants the 405 (the change is one case in the decision point and the dispatcher, for every format at once).

**Applied in the spec:** R-NUGET-019 (the second bullet and the second acceptance criterion). Code: [index.go](../../../internal/formats/nuget/index.go) `takesPushes`. Tests: `TestR_NUGET_019_ThePublishResourcesAreListedWhenThereIsADeploymentTarget`, `TestR_NPM_029_EveryKindOfWriteToAVirtualRepositoryGoesToItsDeployTarget` (`internal/api/dispatch`, every write of a virtual repository goes to its target).

### Q-NUGET-60 · What the symbol indexing job does before the symbol server exists

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-NUGET-11 decided that the symbol push enqueues one `nuget-symbol-index` job per symbol package, and R-NUGET-020 placed the enqueue "from R-NUGET-021 on". The work package that ships the symbol push also registers the job kind, so the pushes of the MVP already leave jobs behind. The extraction of PDBs, their keys and the checksum belong to the symbol server (R-NUGET-021, P1), which does not exist yet. The job needs a defined effect until then.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No enqueue until R-NUGET-021 ships | The push stores only; the P1 release backfills every package | No job rows that do nothing | The enqueue path, the kind, the queue and the dedup key ship untested with the P1 release; R-NUGET-021's acceptance test of a push that enqueues in the same transaction starts from nothing |
| (b) Enqueue now; the handler reads the state of the package, records it as its result and leaves `indexed_at` unset (chosen) | `gone` when the version or its symbol package was removed, `indexed` when `indexed_at` is set, `stored` otherwise; `files` is 0 | The queue, the kind, the dedup key and the transactional enqueue are exercised from the first push; every package stays pending, so the P1 release finds exactly the packages to index with `indexed_at IS NULL` and the partial index `nuget_symbol_package_pending` | A job row per symbol push that extracts nothing |
| (c) Enqueue now; the handler sets `indexed_at` | The package counts as indexed | The pending set stays empty | The P1 release would skip every package stored before it (it skips packages with `indexed_at` set), so it would need a second marker or a reindex of everything |
| (d) Build the extraction and the keys now | The full R-NUGET-021 job without the HTTP route | One step less later | The PDB readers (the `#Pdb` stream, the MSF container) and the ranged-read and spool code are P1 scope, unrelated to the push; building them here delays the push |

**Choice:** (b).

**Rationale:** it keeps the one property that matters for the later work, that `indexed_at IS NULL` means "not yet indexed", and it makes the transactional enqueue and the worker path a tested fact now. The handler is idempotent and reads one row. The development agent revisits this when R-NUGET-021 is built: the handler then gains the extraction and sets `indexed_at`, and the data migration enqueues the packages with `indexed_at` unset.

**Applied in the spec:** R-NUGET-020 (the job paragraph and the acceptance criteria). Code: [symbols.go](../../../internal/formatdata/nuget/symbols.go), [handlers_symbols.go](../../../internal/formats/nuget/handlers_symbols.go). Tests: `TestR_NUGET_020_TheIndexingJobRunsOnAWorkerAndRecordsWhatItFound`, `TestR_NUGET_020_ASymbolPushIsStoredLinkedAndQueuedForIndexing`.

Revisited on 2026-12-07, when R-NUGET-021 was built: the handler extracts and sets `indexed_at` as the rationale said, and the data
migration it named is not written. Quader is pre-alpha and keeps no migration path (the owner's rule of 2026-11-06, CLAUDE.md), so a
symbol package an installation stored before is not indexed by the upgrade
([Q-NUGET-179](#q-nuget-179--a-symbol-packages-pdbs-are-generated-items-of-its-version-published-one-by-one-and-served-once-indexed_at-is-set)).
Since Q-NUGET-181 the task `describe` queues the job of every such package: not a migration path, but the road of every package
that waits without a job, also one whose job failed after its attempts.

### Q-NUGET-61 · How deep a symbol push looks, and what it writes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-020 requires every `.pdb` to be a Portable PDB or a Windows PDB "by its file signature" and says the push extracts nothing. A symbol package can hold files of tens of megabytes, and the push runs on a `web` replica (P-11). The item must also be removable with its version.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read the first 32 bytes of each `.pdb`; link the item to the version; raise the package revision (chosen) | `BSJB` is a Portable PDB, the `Microsoft C/C++ MSF 7.00` banner a Windows PDB; the entry is held to the compression ratio of the archive rules | Constant memory per entry, whatever its size; the removal of the version takes the symbol package along with no code of the format; one rule for all generic writes | A `.pdb` with a valid signature and a corrupt body passes the push and ends in `index_error` at the job (R-NUGET-021), as its acceptance test expects |
| (b) Parse the PDB streams at the push | Validate the `#Pdb` stream or the MSF directory | Corrupt files are refused with 400 | Reads (and for a deflated entry inflates) the file in full inside the request; the parsers are P1 scope |
| (c) Store the item without linking it to the version | Only the `nuget_symbol_package` row ties them | One call less | The hard delete of a version removes the items of the version; an unlinked `.snupkg` would stay, orphaned, and a later symbol push for the number would meet a different file at its path |

**Choice:** (a). The extensions are compared case-insensitively on the decoded entry path, directory entries are skipped, and the first entry that breaks a rule is named in the 400. The dependencies of a symbol package are not read. The `.snupkg` is a plain item (not generated); its `nuget.id` and `nuget.version` properties are set like those of the other items of the version. The push raises `packages.rev_seq` because it changes the generic rows (the item link); that invalidates merged documents of virtual repositories earlier than needed, which is harmless.

**Rationale:** it meets the "extracts nothing" rule with memory bounded independently of the file size. The development agent revisits this if the P1 indexing shows corrupt packages are common enough to deserve an early refusal.

**Applied in the spec:** R-NUGET-020 (the symbol push paragraph and the acceptance criteria). Code: [symbols.go](../../../internal/formats/nuget/symbols/symbols.go), [head.go](../../../internal/formats/nuget/nupkg/head.go). Tests: `TestR_NUGET_020_ARefusedSymbolPackageIs400`, `TestR_NUGET_020_ASymbolPackageGoesWithItsVersion`, `TestR_NUGET_020_EveryPdbIsChecked`, `TestR_NUGET_020_HeadReadsTheStartOfAnEntryOnly`.

### Q-NUGET-62 · The version a NuGet rule is asked about: the normalized lower-case URL form

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a rule's range is compared by the format's adapter (`InRange`), which parses both sides, so `2.0` and `2.0.0.0` agree. Its `versions` include and exclude lists are patterns the decision point compares with the version string the format passes with a request. NuGet has several spellings of one version (`2.1`, `2.1.0.0`, `2.1.0+build`, `2.1.0-Beta.1`) and the format decides which one it asks about.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The normalized, lower-case URL form of R-NUGET-003 for every question (chosen) | Documents, files and search ask `lower_id` and `lower_version`; an administrator writes `2.1.0-beta.1` | One spelling for the route, the document and the decision, so a file is served exactly when a document lists it; no second normalizer in the hot path | A pattern in another spelling would match nothing; a literal one is refused at the rule's write (Q-EP-69) |
| (b) The version as the client wrote it in the request | The path segment unchanged | Matches what a person types | Two requests for one version are decided differently; a document lists a version the file route refuses |
| (c) Ask under every spelling | The format asks for the original, the full and the URL form | A pattern in any of the three matches | Three decisions per version and row, and a fourth spelling (`2.1.0.0`) still escapes |

**Choice:** (a). The range is the supported way to name versions in any spelling; a rule's literal entry in another spelling is refused (Q-EP-69).

**Rationale:** the one spelling is what the registration page bounds, the flat container and the canonical paths use already (R-NUGET-003), so exposure cannot disagree with them. The development agent revisits this when the decision point can fold version patterns with a format rule (Q-EP-69 option (b)); (a) then keeps its meaning and the folding only widens what matches.

**Applied in the spec:** R-NUGET-034 (Version ranges). Code: [exposure.go](../../../internal/formats/nuget/exposure.go) `hiddenVersion`, [documents.go](../../../internal/formats/nuget/documents.go) `exposes`. Tests: `TestR_NUGET_034_RangeNotationOfRules`, `TestR_NUGET_034_VersionIncludesAndExcludesCompareTheCanonicalForm` (integration).

### Q-NUGET-63 · Where the exposure filter sits: on the rows before a document is rendered, and in the read scope for search

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-034 has the filter run "after the merge of a virtual repository and the rewrite of a remote document", and R-NUGET-009 pages over the exposed versions. npm filters the bytes of a merged document because its documents are one JSON object per package. A NuGet document is rendered by the format from rows, and the paging, the counts and the bounds depend on which rows are in it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A predicate over the version rows, applied before the document is rendered and paged; search by the read scope of the decision point; one version by `hiddenVersion` (chosen) | `viewOf` gives the handler its view, `exposes` the predicate over one ID, `Visible` applies it, `Resolver.ReadScope` carries the same rules for search | Paging, counts and bounds are computed once over the right list; no document is parsed back; a file and a document agree because both ask the view | Every handler that serves a version or a list must call it; a merge that yields bytes needs its rows back (H-295) |
| (b) Filter the rendered bytes | Render everything, remove leaves and rebuild bounds | One place for merged and local documents | Counts, bounds and inlining must be rebuilt by a second implementation of R-NUGET-009 |
| (c) A rendition per endpoint stored by the writer | Render on write | Fast reads | A rule change must re-render every document; the rule store is not the writer's |

**Choice:** (a). The ETag and the rendition key carry the endpoint and its exposure fingerprint, so a change of rule is a new document without any invalidation.

**Rationale:** the paging of R-NUGET-009 is a function of the list, so the filter belongs before it. The development agent revisits this if a remote or virtual class can only produce bytes; it then rebuilds rows from them before the predicate.

**Applied in the spec:** R-NUGET-034. Code: [handlers_flat.go](../../../internal/formats/nuget/handlers_flat.go), [handlers_registration.go](../../../internal/formats/nuget/handlers_registration.go), [handlers_search.go](../../../internal/formats/nuget/handlers_search.go) (unchanged: the scope holds the rules), [exposure.go](../../../internal/formats/nuget/exposure.go). Narrowed by Q-NUGET-75: the merged search of a virtual repository also filters every member's results with the view, because a remote member's results are decided by no read scope. Tests: `TestR_NUGET_034_AcceptanceDocumentsOfTheExampleRule`, `TestR_NUGET_034_PagingRunsOverTheExposedVersions`, `TestR_NUGET_034_SearchOnAnEndpointWithRules`, `TestR_NUGET_034_DocumentsOnAnEndpointWithRules` (integration).

### Q-NUGET-64 · Where the fixture packages of the e2e tests come from

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NUGET-027 says the fixture packages are generated by `dotnet pack` from small projects in the test tree. The e2e tests need
many packages (an ID per scenario and run, so that a rerun never meets a stored version or a tombstone), and several builds of
one version with other bytes (the conflict and the replay).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Projects checked into the test tree, one per package | `test/e2e/nugetfixtures/<Id>/<Id>.csproj` | Literal reading of R-NUGET-027 | A directory per package ID, and an ID per run is not a checked-in name |
| (b) Archives built in Go (`archive/zip`) | The test writes a `.nupkg` itself | No SDK in the loop, fast | The package is not what a client produces; a field `dotnet pack` writes and the server mishandles is never seen |
| (c) One project template, rendered by the test and packed by the pod's SDK | `nugetPack(id, version, description)` writes `pack.csproj` and one class, runs `dotnet pack` in clients pod 0, reads the archive back; the bytes are kept for the run and written into any pod that pushes them | The package is the SDK's own; an ID, a version and a description (other bytes of one version) are arguments; a replay pushes the same bytes from every pod | One `dotnet pack` per distinct package (about 2 s each) |

**Choice:** (c). The template carries `NuGetAudit` off (the audit would ask each source for the vulnerability resource) and a
`<clear />` source, so the pack needs no network. The hand-built archives for the malformed cases of R-NUGET-005 stay where
they are, in the Go tests.

**Rationale:** the clients' reads and writes are the subject of the suite; a package built by the tool they come from is the
fixture that finds a mismatch (the first push of this suite found the trailing slash of Q-NUGET-66, which no test with a
hand-built request had sent). The development agent would revisit this if a scenario needs more than one class or several target frameworks
(then (a) for that package), or if the pack time dominates a run.

**Applied in the spec:** none (R-NUGET-027's bullet is met in the form of a template). Elsewhere:
[nuget_env_test.go](../../../test/e2e/nuget_env_test.go), [docs/developer/e2e.md](../../developer/e2e.md#the-nuget-tests).

### Q-NUGET-65 · How the push criteria of R-NUGET-012 get an anonymously readable feed

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by [Q-NUGET-122](#q-nuget-122--a-repository-that-is-not-public-challenges-and-the-readme-route-is-a-wiki-route)**: the feed `nuget-e2e-open` is a repository whose artifacts are `public`, in a `public` project; the test switches nothing.

The criteria `--api-key "$TOKEN"` and `--api-key "ci:$TOKEN"` "without credentials" succeed only when the client can read the
service index without credentials, because a push reads the index first and the API key is examined on the write routes alone
(R-NUGET-012). The dev installation has `auth.anonymous.allowed: true` (the ceiling) and `anonymousAccess: false` (the
runtime switch, R-AUTH-040).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Switch `anonymousAccess` on in the test and back at its end | A policy grants `read` on `nuget-e2e-open` to `anonymous`; the test patches the setting and restores it in `t.Cleanup` | Tests the criterion as written, on the real switch; nothing in the installation changes beyond the test's duration | The switch is global while it is on: every repository with an anonymous grant is readable; the suite runs its tests one after the other and only this repository has such a grant |
| (b) Put the Basic credentials in `nuget.config` for these cases too | The key and the credentials are both present | No global state | Does not test "without credentials": the API key never decides, so a broken key rule is invisible |
| (c) Set `anonymousAccess` in the chart values of the dev profile | On for the whole cluster | No test-time switch | A different installation for every test of every suite |

**Choice:** (a), in `withAnonymousRead`, which also waits until all three web replicas answer the anonymous read. The revoked-key
case runs against this feed too, to show that a revoked key does not fall back to the anonymous principal that could read.

**Rationale:** the switch is documented to take effect on every replica within the revocation bound, and the helper waits for
exactly that. The development agent would revisit this if another suite runs in parallel with this one on the same cluster (then
(b) plus a feed of its own), or if the dev profile gets anonymous access for another reason (then the toggle goes).

**Applied in the spec:** none. Elsewhere: [nuget_env_test.go](../../../test/e2e/nuget_env_test.go).

### Q-NUGET-66 · The publish resources accept a trailing slash

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The first real push of the e2e suite (`dotnet nuget push` of the .NET 10 SDK) was answered 404: the service index names
`PackagePublish/2.0.0` as `<feed>/v3/package`, and the client sends `PUT <feed>/v3/package/`, with a slash it appends to the
address. The route table matched `v3/package` and `v3/symbolpackage` exactly, and `segments` refuses a trailing slash (only the
service index tolerates one), so every push of the SDK ended in `nuget_v2_unsupported`. The integration tests PUT to the exact
address and did not see it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The matcher of the two publish resources takes the path with or without one trailing slash | `matchPublish` in `match.go`; the route templates read `/v3/package[/]` and `/v3/symbolpackage[/]` | One place, the two routes that clients extend; the other routes keep the strict match that makes `v3//index.json` a refusal | Two spellings for two routes |
| (b) The service index names the address with a slash | `PackagePublish/2.0.0` = `<feed>/v3/package/` | The client then PUTs what it was told | A client may append a second slash, and nuget.exe and the SDK differ in what they do with a given address; the index is a published document with a byte-identical body (R-NUGET-001) |
| (c) The dispatcher strips a trailing slash for every format | A general rule of the request path | Every route is tolerant | Changes the match of the other formats and of `v3/flatcontainer/…/`, which today is a refusal; a contract change for one client habit |

**Choice:** (a). The relist and delete addresses `v3/package/{id}/{version}` are built by the clients from the same address
without a trailing slash problem (the delete and relist scenarios passed unchanged).

**Rationale:** the clients' address is fixed by the clients; the server decides which spelling it understands, and the narrowest
answer is the route that needs it. The development agent would revisit this if a second route turns out to be extended the
same way (then (c) with the dispatcher's clean path), or if the symbol push of nuget.exe sends yet another form (W2-SY owns that test).

**Applied in the spec:** R-NUGET-006 and R-NUGET-020 name the address `PUT <feed>/package`; both accept the trailing slash
(sentence added to R-NUGET-006). Code: [match.go](../../../internal/formats/nuget/match.go),
[routes.go](../../../internal/formats/nuget/routes.go). Tests: `TestR_NUGET_001_MatchResolvesEveryRoute` (the two cases with the
slash), and `TestNuGetPush` in the e2e suite, which failed with the 404 before the change.


### Q-NUGET-67 · A remote member of a virtual repository is asked for the stored upstream bytes under the variants of the merged documents

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a virtual repository asks every member for the document it merges, with the variant of that document: `flat` for the version list and `registration` for the registration entries (Q-NUGET-56). A remote NuGet repository stores one variant of every metadata document, `doc`, the upstream's bytes (Q-NUGET-51), and its `PrepareFill` refused any other variant, so a virtual repository with a remote member answered 500 on its first version list. Neither package could see it alone: the remote class did not exist when the virtual one was written, and the virtual class did not exist when the remote one was.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The remote accepts `flat` and `registration` as stored variants of the same bytes (chosen) | `PrepareFill` and the upstream request treat the three variants alike; the engine keeps one entry per variant | One line; the engine's entries, validators and invalidation stay as they are | The upstream document is stored up to three times for a package that is read directly and through a virtual repository |
| (b) The virtual adapter asks remote members for `doc` | The variant of a member depends on its class | One stored copy | The virtual adapter learns the remote adapter's variant, and the merged-metadata cache keys on a variant per class |
| (c) One variant name for both | `doc` everywhere | One copy | The local member's document is not the upstream's bytes: the variants differ in content, not only in name |

**Choice:** (a). The same bytes under three names cost a few kilobytes per package and keep the two classes ignorant of each other.

**Rationale:** the documents are small and bounded by `MaxDocumentBytes`; the engine's validators make the three entries refresh independently, as they would for any two variants. The development agent revisits this when the engine can alias variants of one path.

**Applied in the spec:** none in a requirement. Code: `storesVariant` in [remote.go](../../../internal/formats/nuget/remote.go). Tests: `TestR_NUGET_015_...` fill cases in `remote_test.go` and `TestR_NUGET_017_AGzipCodedRemoteMemberIsMerged`.

### Q-NUGET-68 · The repositories of the remote and virtual e2e tests: a fresh pair per test, and a short circuit period where the test stops the upstream

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the tests that read what the counting upstream recorded (one request per `.nupkg`, a cache that fills on the first request) need a cache that starts empty, and the test of a stopped upstream needs a circuit that closes again within the test. A remote repository opens its circuit after `failureThreshold` (5) failures for `circuitOpenSeconds` (300, R-REPO-029). The first run of the stopped-upstream test left the repository assumed offline for the five minutes after the upstream was back (`quader.remote_upstream_state.open_until` read 04:04:21 for a failure at 03:59:21), which is the specified behaviour and not a defect.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A remote and a virtual repository per test, named `nuget-<purpose>-<run>-remote` and `-all`, removed with `t.Cleanup`; the remote of the stopped-upstream test sets `availability.failureThreshold` 3 and `circuitOpenSeconds` 5 (chosen) | `upstreamRepos` in `nuget_upstream_test.go`; the virtual repository has `nuget-e2e` as first member and as deployment target | A cold cache for every test, whatever ran before; a circuit left open by one test touches nothing else; the shadowing check of a later first push (R-REPO-048) never meets a remote whose upstream was stopped | Four more repository writes per test, and each waits until three replicas read the new repository (at most 3 s, R-AUTHZ-028) |
| (b) One pair for the suite, the counters of the upstream reset between tests | A fixture like `nuget-e2e` | One creation | A package cached by an earlier test makes "one request per `.nupkg`" depend on test order; the stopped upstream would leave the circuit open for the next test |
| (c) The `nuget-all` of the dev profile | `up.sh` creates it | The name of the criterion | `up.sh` creates no NuGet repository (the wiring is a later step), and the cache is shared with whoever uses the cluster |

**Choice:** (a). The criterion's `nuget-all` is the role of the virtual repository, not its key.

**Rationale:** the cost of (a) is seconds per test and the benefit is that every assertion on the upstream's counters holds on a cold cache by construction. The development agent revisits this if the number of tests that need the pair makes the creation the larger part of the set's time.

**Applied in the spec:** none. Code: `upstreamRepos` in [nuget_upstream_test.go](../../../test/e2e/nuget_upstream_test.go). Tests: `TestNuGetRemote`, `TestNuGetVirtual`, `TestNuGetCollapse`, `TestNuGetClosing`.

### Q-NUGET-69 · How the edge drops the answer of a push: the Ingress rule of the npm test, with a path and a status

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: E3.6 asks for a `dotnet nuget push` whose answer a fault-injecting edge drops, repeated by the client, exit 0. The npm test drops the answer of the first `PUT` below `/-rev/` through the `config-backend` annotation of Quader's Ingress (a stick-table counter, `http-response silent-drop`). Two things differ for NuGet. The push is `PUT <feed>/v3/package` with or without a slash (Q-NUGET-66). And it first draws a 401: the client sends the push without credentials and repeats it with the `nuget.config` credentials, so the first `PUT` that matches is not the one worth losing; the first run of this test dropped the 401, the client repeated it, and the push went through without any replay.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The npm rule with the path as a parameter and a status condition: `path_end /v3/package /v3/package/`, and the drop only for an answer with status 201 (chosen) | `dropOneAnswerOf(t, pathACL, status)`; `dropOneAnswer` of npm is the call with the `/-rev/` path and no status | One mechanism for both formats; the drop is after the replica has committed, which is the case the criterion names | The edge has two HAProxy pods and each has its own stick table, so the push loses two answers (the third attempt is the last the client makes) |
| (b) A fault proxy in the clients pod (the forwarder `fwd` gets a drop switch) | The forwarder closes the connection after the answer's headers | Independent of the Ingress controller | A second way to produce the fault; the npm test would not use it; the forwarder is not on the path of a real client |
| (c) A hook in the server that commits and then closes the connection | A test-only branch | Exactly one drop | Test code in the release binary |

**Choice:** (a). The evidence that the client repeated the push is `quader_nuget_push_replayed_total` (R-NUGET-028), summed over the web pods, which rises by at least one: the repeat of a committed push is the replay of Q-NUGET-6. The test requires "at least one" because of the two stick tables.

**Rationale:** the criterion is about what the client does when it loses an answer, and the edge is where an answer is lost in production. The development agent revisits this if the Ingress controller is replaced or runs a single pod, where the count becomes exact.

**Applied in the spec:** none. Code: `dropOneAnswerOf` in [npm_replicas_test.go](../../../test/e2e/npm_replicas_test.go). Test: `TestNuGetPushRetry`.

### Q-NUGET-70 · Which of the remaining E3 cases run on every change and which in the closing run

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the set `nuget` runs on every change and has to stay within about 20 minutes on the CI runner (Q-NUGET-34); `nuget-closing` is the additions of the dispatch that closes the phase. On the dev cluster (linux/arm64, 2026-11-02) the set with the remote, virtual, E3.2, dropped-answer and customer-endpoint tests ran 234 s of test time (78 tests and subtests), of which E3.2 took 11 s for 120 packages on three clients at once and the dropped answer 33 s (the client waits for the answer it lost before it repeats the push).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Everything that needs no stopped Valkey runs on every change; the closing run holds what stops Valkey (chosen) | `nuget`: `TestNuGetRemote`, `TestNuGetVirtual`, `TestNuGetCollapse` (E3.2), `TestNuGetPushRetry`, `TestNuGetEndpoint` (E3.7), `TestNuGetReplicas`; `nuget-closing`: `TestNuGetClosing` (documents with Valkey stopped, 51 pushes with symbol packages each followed by a restore with Valkey running and again stopped, the cold restore of the reference solution with Valkey stopped, concurrent cold restores on two replicas with Valkey stopped) | R-NUGET-030 and E3.2, E3.6 (dropped answer), E3.7 are checked on every change that touches the plug-in, as R-NUGET-027 asks for the `scatter` row; each stop of Valkey costs half a minute or more (the health check needs two intervals to see it go); the closing set took 322 s here (the 51-iteration loops 76 s with Valkey running and 104 s stopped) | The Valkey-stopped criteria R-NUGET-031 are checked only at the closing run, as R-NUGET-027 says |
| (b) E3.2 in the closing run | The cold restore is the heaviest case | A shorter set | It takes 11 s here; the one case that proves the collapse across replicas would not run per change |
| (c) Everything on every change | The closing tests join `nuget` | One set | About 5 more minutes per change and a Valkey outage in every run, for criteria that R-NUGET-027 assigns to the closing run |

**Choice:** (a).

**Rationale:** the split follows the rows of R-NUGET-027: the `scatter` row on every change, the Valkey-stopped row at the end of the phase. The development agent revisits this when the CI runner's measured time for `nuget` leaves the 20 minutes (the numbers above are from a laptop).

**Applied in the spec:** none. Code: [nuget_closing_test.go](../../../test/e2e/nuget_closing_test.go); `deploy/dev/e2e.sh` needs no change (`nuget` skips `TestNuGet(Closing|HA)`, `nuget-closing` runs `^TestNuGetClosing`). Tests: as listed.

### Q-NUGET-71 · The customer endpoint test: a package ID of the run, an exact range for the hidden version, and what the clients can and cannot show

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: E3.7 names `Acme.Sdk` in `nuget-customers`, a hidden version that `dotnet add package` fails on with `NU1102`, and a push that answers 403. Three things in the suite make that literal reading wrong. A stored version cannot be pushed again with other bytes, and `dotnet pack` does not produce the same bytes twice, so a fixed ID breaks the second run on a cluster. `dotnet add package --version 1.9.0` is the range `>= 1.9.0`, which NuGet resolves to the lowest version that satisfies it: with 2.0.0 exposed that is 2.0.0 and the command succeeds, so it does not show a hidden version. And with no publish resource in the service index, `dotnet nuget push` stops in the client with "the source does not support push" and never sends the request that answers 403.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The package is `E2e.Nuget<run>.Sdk`; the hidden version is asked for as the exact range `[1.9.0]`; the 403 is a raw `PUT <feed>/v3/package` with the bound token as `X-NuGet-ApiKey`, and `dotnet nuget push` is run as well and must fail; nuget.exe restores a `packages.config` (chosen) | The rule names the ID of the run; `NU1102` is compared with the failure for `[9.9.9]`, a version that exists nowhere | Every run starts from nothing; the failure shown is the one of R-EP-013 (hidden is missing); the 403 and its code `endpoint_read_only` are asserted | The ID is not the literal `Acme.Sdk` |
| (b) The literal `Acme.Sdk`, the repository emptied before a run | Delete the versions first | The names of the criterion | A delete leaves a tombstone (R-NUGET-006), so the second run cannot push the version again |
| (c) `dotnet add package` without a range, expecting `NU1102` | The notation of the criterion | None | It succeeds and installs 2.0.0 |

**Choice:** (a). nuget.exe 7.9 restores only a file named `packages.config` (or `packages.*.config`); the test writes one per directory (`exposed/`, `hidden/`) with `targetFramework="net48"`.

**Rationale:** the criterion's intent is that a hidden version behaves like a missing one for every client and that the endpoint offers no write; (a) shows both with the real clients and says where a client cannot reach the server. The development agent revisits this if a NuGet client sends a push without a publish resource.

**Applied in the spec:** none. Code: [nuget_endpoint_test.go](../../../test/e2e/nuget_endpoint_test.go). Test: `TestNuGetEndpoint`.

### Q-NUGET-72 · The Windows row of E3.1 and the Visual Studio checklist run in the owner walkthrough, not on a CI runner

Status: **Decided by the development agent**; overtaken on 2026-11-30, when the walkthrough was cancelled: the Windows row and the
Visual Studio checks are not verified (see **Revisited** below).

Context: E3.1 asks for nuget.exe and the .NET 10 SDK on a Windows runner and for the manual Visual Studio 2022 checklist once against the M3 build. Every job of the project runs on the owner's self-hosted Linux runners (ARC); the e2e suite needs Quader deployed in kind with its PostgreSQL, Valkey and S3, which a Windows runner cannot host. nuget.exe's protocol already runs on every change on Mono in the clients image (Q-NUGET-33), and the .NET 10 SDK on Linux runs the same NuGet client libraries the Windows SDK runs.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The Windows row and the Visual Studio checklist are run by hand against the beta candidate in the owner walkthrough of phase 8; the per-change suite keeps nuget.exe on Mono and the SDK on Linux (chosen) | Phase 8's walkthrough item "npm and .NET clients against local, remote and virtual repositories" takes both | Nothing outside the repository changes; the Windows-only behaviour (Windows credential providers, Visual Studio's browse tab paging) is looked at by a person on the real client | The Windows row is not automated; a regression in it is seen only at the walkthrough |
| (b) A GitHub-hosted `windows-latest` job against a Quader reachable from it | The repository is public, so the minutes cost nothing | Automated | It needs a Quader instance reachable from the internet with a public certificate, or Quader with PostgreSQL, Valkey and S3 on Windows; both are infrastructure outside the repository, and the owner's standard is self-hosted runners |
| (c) A self-hosted Windows runner in the owner's cluster | Like the Linux runners | Automated, inside the owner's network | A machine change outside the repository that only the owner can make |

**Choice:** (a). The roadmap's E3.1 keeps both rows; their evidence is the walkthrough record.

**Rationale:** the protocol the Windows clients speak is covered on Linux on every change; what only Windows shows needs the real client in front of a person, which the walkthrough already plans. The development agent revisits this when the owner provides a Windows runner or approves a GitHub-hosted one against a reachable test instance.

**Revisited** on 2026-11-30: the walkthrough does not take place (the owner, 2026-11-30), so the Windows row of R-NUGET-027 and
the Visual Studio 2022 checks of R-NUGET-027, R-NUGET-009 and R-NUGET-018 are not run and stand as **not verified**. Of the
Windows row, Linux covers the protocol: `TestNuGetExe` runs nuget.exe on Mono on Linux (push, install, search, delete,
`nuget.config` with credentials; Q-NUGET-33). Only Windows shows nuget.exe on .NET Framework, the .NET SDK on Windows, the cmd and
PowerShell setup snippets executed (a unit test compares them as text) and the Visual Studio panes. No CI leg stands in: the binary
does not build for Windows (`internal/vuln/imagescan` uses Unix-only process calls), Valkey has no Windows build, and the hosted
Windows image ships another Visual Studio release than 2022. What would verify it: a person on Windows with Visual Studio 2022 for
about half an hour against a running Quader, or a job that runs the stack under the Windows subsystem for Linux, which waits for the
owner's word.

**Applied in the spec:** R-NUGET-027's line "Not verified" (2026-11-30). Plan: the beta plan's phases 4 and 8; [roadmap](../../coverage/roadmap.md) E3.1.

### Q-NUGET-73 · The NuGet part of the drain test moves to phase 7 with the other long legs

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: E3.6 asks that variant A of the drain test gains the NuGet part of its load and that R-ARCH-024's drain criterion, whose load needs both formats, passes. On 2026-11-01 the owner moved the drain, failover and soak legs out of the per-change pipeline into `HA and Performance (nightly)`, and npm's drain reliability with them into phase 7 ([ha-and-helm.md](../ha-and-helm.md) Q-HA-67): the scenario needs about twelve cores and the CI runners are held to fewer. The nightly leg `nuget-ha` exists and runs its set (Q-ARCH-276, Q-ARCH-277); the set names no test yet (see Revisited).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The NuGet drain load (`TestNuGetHA`) and R-ARCH-024's drain criterion are built in phase 7 with npm's drain reliability (chosen) | Phase 7 "Node drain under npm and NuGet load with zero failed requests" takes it | One place for the drain work and its runner capacity; the per-change suite keeps the functional NuGet criteria of E3.6 (scatter, Valkey stopped, dropped answers, equal bodies and ETags) | E3.6 is not complete at the end of phase 4 |
| (b) Build `TestNuGetHA` now and let the nightly leg run it | Same scenario as npm's | Closer to E3.6's letter | It would run on the runners on which npm's same scenario is red for capacity, so it adds a red nightly leg without new information |

**Choice:** (a).

**Rationale:** the owner's rule of 2026-11-01 says long legs run nightly and their reliability is phase 7's; building the NuGet load where its capacity question is answered avoids a second leg that is red for the same reason. The development agent revisits this when phase 7 starts.

**Revisited** in phase 7 (the item "Node drain under npm and NuGet load with zero failed requests"): `TestNuGetHA` exists. Its load is
R-HA-059's whole table for both clients ([Q-HA-100](../ha-and-helm.md#q-ha-100--the-nuget-part-of-r-ha-059s-load-and-how-it-runs-beside-npms),
[Q-NUGET-111](#q-nuget-111--the-fixture-of-the-nuget-drain-load-repositories-restore-project-and-pushed-archives)), and its drain subtest
is R-ARCH-024's first acceptance criterion ([Q-HA-101](../ha-and-helm.md#q-ha-101--how-r-arch-024s-drain-criterion-is-counted)). The set
`nuget-ha` is no longer `empty_ok`.

**Applied in the spec:** none. Code: [nuget_ha_test.go](../../../test/e2e/nuget_ha_test.go),
[nuget_load_test.go](../../../test/e2e/nuget_load_test.go), [k6/nuget.js](../../../test/e2e/k6/nuget.js),
[deploy/dev/e2e.sh](../../../deploy/dev/e2e.sh). Plan: the beta plan's phases 4 and 7; [roadmap](../../coverage/roadmap.md) E3.6.

### Q-NUGET-74 · A search term meets only the versions the caller may read

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-010 matches a package by the row of its latest visible version (Q-NUGET-46) and a `version:` term by any listed visible version. The scan of Q-NUGET-45 applied the caller's read only to the versions the answer shows, after the statement had matched. For a caller who may read only some versions (an endpoint with exposure rules, a grant or a token scope narrowed by package), a term therefore met versions that caller cannot read: on the E3.7 rule, `q=packageid:acme.sdk version:3.0.0-rc.1` answered `totalHits: 1` exactly when the hidden 3.0.0-rc.1 existed, a word of a hidden latest version's description found the package, and a word of the latest exposed version did not (the code review and the security audit of 2026-11-02, finding F-21). SQL cannot ask the decision point which versions are readable.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The scan tests the terms per version, the format applies them to what the caller may read (chosen) | A scan statement (`NuGetSearchScan`) returns every listed visible version of a candidate with a flag: the version satisfies every term but `version:`. A candidate has such a version, and each of its `version:` terms names one of its listed visible versions. The format keeps a package when the latest version the caller may read carries the flag and every `version:` term names a version the caller may read | Exact for every caller; the decision point stays the only judge of a row; a caller who reads the repository whole keeps the SQL count and page | The scan tests the terms on every visible version instead of the latest one, so its cost grows with the versions per package (H-335) |
| (b) Hand the readable (ID, version) pairs to SQL | A first pass lists every visible version, the decision point keeps the readable ones, a second statement matches over them | One predicate in SQL | The first pass reads every visible version of the repository whatever the terms, and the list crosses the port on each request |
| (c) Test the terms again in Go on the latest readable version | Fetch that version's metadata and match in Go | No new statement | A second matcher (prefix words, phrases, ID tokens, folding) that must agree with PostgreSQL's forever; the count needs the metadata of every candidate |
| (d) Record the leak as a gap | Keep the code | Nothing to build | Breaks R-NUGET-034 ("only exposed IDs and versions") and E3.7 on every customer endpoint |

**Choice:** (a). The flag covers every term but `version:`, whose test is an equality on the URL form that the format applies to the readable list. A version the store gave no flag matches nothing, so a store that does not answer the question lists nothing rather than everything. The rank follows the same rule since 2026-12-27: it is the tier of the latest version the caller may read ([Q-NUGET-27240](#q-nuget-27240--a-package-ranks-by-the-latest-version-the-caller-may-read)).

**Rationale:** the terms must be applied where the caller's reads are, and only the decision point knows those. Flags per version keep the matcher in one place, PostgreSQL, and the decision in another, the decision point. The development agent revisits this when profiling shows that the per-version scan dominates a replica (the scan would then become option (b) with keyset paging), or when autocomplete (R-NUGET-011) is built and needs the same scan.

**Revisited** after the code review of the fix wave: the scan was read in batches of 500, each its own statement and transaction that ranked the whole repository again and paged by offset, so a request cost the batches times the versions and its batches saw different snapshots. The data port now reads `NuGetSearchScan` as one statement in one transaction and hands its rows over a batch at a time as they arrive (`Store.SearchScan`, the format's `Scanner`); a retried transaction starts the count over and gives the scan budget back what the abandoned attempt spent.

**Applied in the spec:** R-NUGET-010 (the field table, the matching paragraph, the implementation bullet), R-NUGET-034 (the search bullet and an acceptance criterion). Code: [nuget_search.sql](../../../internal/meta/postgres/queries/nuget_search.sql) `NuGetSearchScan`, [search.go](../../../internal/formatdata/nuget/search.go) `searchScan`, [read.go](../../../internal/formats/nuget/rows/read.go) `SearchQuery.PerVersion`, `SearchHit.ListedMatch`, [handlers_search.go](../../../internal/formats/nuget/handlers_search.go) `searchRows`, the twin in [nugettest](../../../internal/formats/nuget/nugettest/store.go). Tests: `TestR_NUGET_034_SearchTermsMeetOnlyTheVersionsTheCallerMayRead`, `TestR_NUGET_034_TheScanDecidesOnTheFlagsOfTheReadableVersions`, and the integration test `TestR_NUGET_034_SearchTermsMeetOnlyExposedVersions`.

### Q-NUGET-75 · The merged search decides on the virtual repository the client addressed

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the merged search of R-NUGET-018 asked `Resolver.ReadScope` for the rows of its local members, and the decision point built each row's coordinate without the addressed repository. The exposure ceiling therefore looked up the members' rules, while Q-EP-11 decides exposure on the repository the client addressed, and the scope lift of Q-AUTHZ-163 never applied. With the rule on the virtual `nuget-customers` of the worked example ([endpoints.md](../endpoints.md)), the search listed nothing while the documents listed the exposed versions; a token scoped to the virtual key found nothing; and an operator who also exposed the members would have had the search follow the members' rules while the documents follow the virtual repository's (F-21). The results of a remote member (R-NUGET-016) are decided by no read scope at all.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The read scope decides through `rq.Addressed()`, and the merge filters every member's results with the view of the addressed repository (chosen) | `authz.ReadScoper.ReadScopeOn` takes the addressed repository and sets `Coordinate.Addressed` (Q-AUTHZ-168); `Resolver.ReadScope` passes `rq.Addressed()`; `runVirtualSearch` drops the versions outside `viewOf(rq)` and a result whose latest version is outside it | One rule for documents and search; the lift applies; the frozen signature of `Resolver.ReadScope` stays; a remote member's results meet the same view | For a local member the view filter repeats what the scope decided |
| (b) A new `Resolver` method for the merged search | `ReadScopeThrough(rq, virtual, keys)` | Explicit | Changes the frozen contract (an ADR); the addressed repository is already a fact of the request |
| (c) Filter by the view alone and keep the members' read scopes | Narrow the members' rows with the virtual repository's view | No change in the decision point | The lift still never applies, and the members' rules still remove rows the virtual repository exposes |

**Choice:** (a). A result whose latest version is outside the view is dropped whole and counted as removed (step 6 of R-NUGET-018), because its package-level fields (title, description, `version`) are that version's and the merge holds no other version's metadata; the forwarded search therefore hands over results whose latest version is the latest exposed one where it can.

**Rationale:** exposure and the lift are properties of what the client named (Q-EP-11, Q-AUTHZ-163), and `rq.Addressed()` already carries it to every other decision of the request. The development agent revisits this if a format needs a listing through a repository other than the one the request addressed.

**Applied in the spec:** R-NUGET-018 (step 1 and an acceptance criterion), R-NUGET-034 (the search bullet), [authorization.md](../authorization.md) R-AUTHZ-009 rule 4. Code: [visible.go](../../../internal/authz/visible.go), [virtual.go](../../../internal/formathost/virtual.go) `ReadScope`, [search_virtual.go](../../../internal/formats/nuget/search_virtual.go) `exposedHit`. Security: [nuget-virtual.md](../../security/nuget-virtual.md). Tests: `TestR_AUTHZ_009_AListingThroughAVirtualRepositoryAppliesItsExposure`, `TestR_AUTHZ_009_AListingThroughAVirtualRepositoryLiftsATokenScopeThatNamesIt`, `TestR_API_029_BridgeReadScope`, `TestR_NUGET_034_TheMergedSearchFiltersEveryMemberByTheViewOfTheAddressedRepository`, and the integration test `TestR_NUGET_034_SearchThroughAVirtualRepositoryOnAnEndpointWithRules`.

### Q-NUGET-76 · The fan-out of the merged search: four members at a time and one scan budget

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the merged search started one goroutine per member without a bound, and each local member's scan had its own budget of 200,000 packages (Q-NUGET-45). With `max_virtual_members` at its default of 100, one request could hold a database connection per member and pay up to 100 times the budget in permission checks (H-335, the security audit of 2026-11-02).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) At most four members at once, and one budget of 200,000 packages for the scans of a request (chosen) | A semaphore around the member searches; every batch of every scan is taken from one budget | A request holds at most four of the pool's default twenty connections and looks at no more packages than one repository may; the usual one to three members still run in parallel | A virtual repository of several large members answers 400 where each member alone would not; members beyond four wait for a slot |
| (b) A setting `nuget.search.virtual_concurrency` | Configurable bound | Tunable | A value nobody can choose without measurements; more configuration surface |
| (c) One member after the other | No parallelism | Least load | The latency of every member adds up, and a slow upstream holds the local members back |
| (d) Bound the concurrency, keep a budget per member | | Fewer refusals | Up to a hundred times the budget per request remains |

**Choice:** (a). The bound covers remote members as well, because each is an upstream query (R-NUGET-016). A request whose context ends while it waits for a slot asks no further member and answers with that error, never with a partial merge.

**Rationale:** four keeps the common virtual repository fully parallel and bounds the worst case by a constant; the budget is the one the package listings use for the same decision (R-API-029). The development agent revisits this when a deployment reports 400 on a virtual repository whose members are each within the bound, or when profiling shows requests waiting for member slots (then option (b)).

**Applied in the spec:** R-NUGET-018 step 1, R-NUGET-010 (the implementation bullet). Code: [search_virtual.go](../../../internal/formats/nuget/search_virtual.go) `maxMemberSearches`, [handlers_search.go](../../../internal/formats/nuget/handlers_search.go) `scanBudget`. Security: [permissions.md](../../security/permissions.md) H-335. Tests: `TestR_NUGET_018_AVirtualSearchAsksAFewMembersAtATime`, `TestR_NUGET_018_TheMembersOfAVirtualSearchShareOneScanBudget`, `TestR_NUGET_018_ACanceledSearchStopsAskingMembers`.

### Q-NUGET-77 · The search applies the include and exclude patterns: the repository's, and through a virtual repository its own and each member's

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the include and exclude patterns of R-REPO-005 are routing rules; `Authorize` applies them to every document and file, and the package list applies them too. The search applied none (the security audit of 2026-11-02), so `excludePatterns: ["Secret.*"]` left `Secret.Thing` listed with its description and versions while its documents answered 404. A search through a virtual repository has no name, so `Resolver.Plan`, which drops a member whose patterns refuse a name, applied no pattern either.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The patterns decide each ID in the scan; a caller who reads a repository with patterns whole is scanned too; through a virtual repository a member contributes the IDs its patterns and the virtual repository's admit (chosen) | The pattern test joins the read decision of the scan (`patternsOf`, `searchRepo`); the members' patterns come from the virtual repository's member list; a remote member's results are filtered after it answered | `totalHits` stays exact; the test is the one `Authorize` makes (`Repository.Admits` on the lower-case ID); no second pattern grammar | A caller who reads a repository with patterns whole pays the scan, and above 200,000 matching packages gets 400 instead of an answer |
| (b) Filter the page only | Count with SQL, drop excluded results from the page | Cheap | `totalHits` counts withdrawn packages, and pages come out short |
| (c) Compile the patterns into the statement | Globs as `LIKE` or regular expressions | Exact and paged by SQL | A second implementation of the pattern grammar and its folding that must agree with R-REPO-005 forever, which Q-NUGET-45 rejected for grants |

**Choice:** (a). The patterns of a member are read from the virtual repository's member list (`rq.Repo.Members()`), from which the plan was made; a planned member that is not on it is a fault of the plan and answers 500. No store is read through that list (H-329).

**Rationale:** a pattern withdraws a package from what a repository serves, and search is part of what it serves. The development agent revisits this when a repository with patterns holds so many packages that common queries reach the scan's bound; the patterns would then move into the statement as a compiled set, as R-API-029 plans for grants.

**Applied in the spec:** R-NUGET-010 (the matching paragraph, the implementation bullet and an acceptance criterion), R-NUGET-018 step 1. Code: [handlers_search.go](../../../internal/formats/nuget/handlers_search.go) `patternsOf`, `searchRepo`; [search_virtual.go](../../../internal/formats/nuget/search_virtual.go) `memberPatterns`. Security: [repository-model.md](../../security/repository-model.md), [nuget-virtual.md](../../security/nuget-virtual.md). Tests: the integration tests `TestR_REPO_005_TheNuGetSearchOfALocalRepositoryAppliesItsPatterns` and `TestR_REPO_005_TheNuGetSearchOfAVirtualRepositoryAppliesItsAndItsMembersPatterns`.

### Q-NUGET-78 · A forwarded result is converted into the shape of a local result, filtered per version, and keeps the members R-NUGET-016 names

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-016 rewrites the addresses of a forwarded result as R-NUGET-015 does and keeps `owners`, `verified`, `deprecation`, `vulnerabilities`, the download counts and `packageTypes`. R-NUGET-034 shows a caller on an endpoint with rules only the exposed versions, with `version` the latest of them and `totalDownloads` their sum. R-NUGET-018 merges a remote member's results with the local ones by `lower_id`, the package-level fields coming from the latest version of the union. Open were how the upstream's answer travels through the filter and the merge, which of its members pass, and what a result shows whose latest version the caller may not read.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each result becomes the search row of a local package: the versions in URL form with their download counts, the result's metadata as the latest version's metadata, and the members a local package has no column for (`rows.Forwarded`) on the latest version; one renderer; a member that R-NUGET-010's result table and R-NUGET-016 do not name is not passed on; a hidden latest version takes its metadata with it (chosen) | `search_remote.go` converts, `search.Render` renders local, cached and forwarded results alike | One renderer and one merge for every result; the forwarded members move with the latest version in a union, as step 4 of R-NUGET-018 has the package-level fields move; nothing an upstream adds unannounced reaches a client; a caller never sees what a hidden version says | A member an upstream adds later is dropped until it is named; a result whose latest version is hidden shows no description |
| (b) Pass the upstream's JSON through and edit the addresses and the version list in place | A filter over a JSON tree | Every member the upstream sends reaches the client | A second renderer for the merge; members Quader does not know pass unchecked, the opposite of the rule for the registration (Q-NUGET-52); the description of a hidden latest version stays |
| (c) Ask the upstream's registration of each result for the metadata of the latest readable version | One more document per result | A full result for a caller with a version rule | One more upstream request per result and page; a search fills the cache with registrations |

**Choice:** (a). A result whose ID is no NuGet ID, or that lists no version that parses, is removed like a result a pattern excludes, so `totalHits` is reduced for it too. The versions are deduplicated by their URL form and sorted ascending; `version` is the highest of them. The metadata (title, summary, description, authors, tags, the three web links, the package types) is the result's only when the upstream's own `version` is that highest version, and otherwise left out, as are `deprecation` and `vulnerabilities`, which describe the upstream's latest version. `owners` is a list (a single string is one owner). `totalDownloads` is the upstream's, or, once a version was removed for the caller, the sum of the versions shown. `deprecation` and `vulnerabilities` pass as received; the address in a vulnerability's `advisoryUrl` is a link for people like `projectUrl`.

**Rationale:** the search, the cache-only search and the merge already speak one row shape, and carrying the forwarded members on the latest version is exactly where R-NUGET-018 wants the package-level fields to come from; a second renderer for the upstream's JSON would have to repeat every rule of R-NUGET-010 and R-NUGET-034 a second time. Dropping the metadata of a hidden latest version is the fail-closed reading of R-NUGET-034 ("only exposed IDs and versions"); fetching the readable version's metadata (c) would turn a search into a registration fill. The development agent revisits this when a client is seen to rely on a member that is dropped, or when the decision on upstream addresses in `deprecation` and `vulnerabilities` (Q-NUGET-85, which the search follows) changes what a remote's registration passes on.

**Revisited** after the security audit of the fix wave: the upstream matches a query against every version, so a result kept for a caller who reads row by row could still answer whether a hidden version exists or what it says. Such a result is removed, with `totalHits` reduced, when a `version:` term names no readable version, and when the upstream's latest version is hidden and the query has another term (`matchedOnReadable`); a query without terms keeps it as above.

**Applied in the spec:** R-NUGET-016 (the first bullet). Code: [search_remote.go](../../../internal/formats/nuget/search_remote.go) `hit`, `readableOnly`, `matchedOnReadable`, [forwarded.go](../../../internal/formats/nuget/rows/forwarded.go), [document.go](../../../internal/formats/nuget/search/document.go) `Render`. Tests: `TestR_NUGET_016_AForwardedSearchIsRewrittenIntoTheRemoteAndKeepsTheUpstreamMembers`, `TestR_NUGET_034_AForwardedResultShowsOnlyTheVersionsTheCallerMayRead`, `TestR_NUGET_034_AForwardedResultMatchedOnAHiddenVersionIsRemoved`, `TestR_NUGET_016_ARemoteForwardsItsSearchAndFallsBackToItsCache` (`test/integration/nuget`).

### Q-NUGET-79 · When a remote forwards: the engine's populate check decides a contact, the cache view and an endpoint that fills no caches search the cache

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-016 said "Forwarding needs `read` on the remote. It stores nothing in the repository, so the cache fill rule does not apply." The engine's pass-through, decided later ([architecture.md](../architecture.md) Q-ARCH-270), contacts the upstream for a query without a cached answer only when the populate check of R-AUTHZ-008 allows it, and serves a cached answer to any caller. R-NUGET-034 has a remote answer with its cache-only search on an endpoint with `cache_fill: false`, and the cache view (R-REPO-032) never contacts the upstream. The populate check is asked for the coordinate the format's `Classify` gives the query's path, and `Classify("v3/search")` named the package `v3`, because `v3` is a valid ID. Open were which rule the format follows, and for which coordinate the check is asked.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The engine's rule decides a contact; the format answers with the cache-only search, without asking the engine, on the cache view, on an endpoint that fills no caches, with `forwardSearch: false` and for a withheld query; the query's path `v3/search` names no package (chosen) | The two cases R-NUGET-034 and R-REPO-032 name are visible in the request (`rq.CacheView`, `rq.Subject`); `Classify` answers `v3/search` and `v3/autocomplete` as a volatile path without a package | One rule for what may leave the replica (Q-ARCH-270); no audit event and no new contract member; a caller whose grants name packages forwards as its repository-level read of the route allows | A caller who may not fill the remote is served answers that other callers caused, and may see a package it cannot download because it is not cached |
| (b) `read` alone, as the old sentence says | A contact that bypasses the populate check | Forwarding for every reader | A second road for what may leave the replica; a read-only endpoint's search would reach the upstream, which R-EP-019 forbids |
| (c) Cache-only for every caller who may not fill, also when an answer is cached | The format needs the caller's fill right for a remote addressed directly | Consistent with the merge's rule that a caller who may not fill sees only cached versions (R-AUTHZ-008) | The contract gives that right only for the members of a plan (`PlannedMember.MayFill`); a remote addressed directly would need a new member of the frozen contract and an ADR |

**Choice:** (a), and R-NUGET-016's sentence is corrected. An upstream failure, an open circuit, an upstream that announces no search resource and an answer that is no search document fall back to the cache-only search with 200 and are counted in `quader_nuget_search_forward_failures_total`; `ErrOffline` (no contact allowed and no cached answer) falls back without being counted; an internal error is answered as one.

**Rationale:** the pass-through is the same act as a fetch minus the store, and Q-ARCH-270 gave it the fetch's rules for a contact; repeating a weaker rule in the format would let a search leave where a fetch may not. The cached answer a caller who may not fill receives is the upstream's public answer, filtered for that caller like every other use; a listed package that is not cached is refused at download as any uncached package is for that caller. The path names no package because a query names none, as R-NUGET-015 already says of search ("repository-level"); `v3/search` can never be a stored path of a package `v3`, so nothing is lost. The development agent revisits this when the owner wants option (c), or when the contract gains the fill right of a request for formats anyway.

**Applied in the spec:** R-NUGET-016 (the bullets on forwarding and on failures). Code: [search_remote.go](../../../internal/formats/nuget/search_remote.go) `mayForward`, `forwardSearch`, [paths.go](../../../internal/formats/nuget/paths.go) `isQueryPath`. Tests: `TestR_NUGET_016_TheRemoteSearchesItsCacheWhereItMayNotForward`, `TestR_NUGET_016_AnUpstreamThatCannotBeAskedOrFailsLeavesTheCacheSearch`, `TestR_NUGET_016_TheSearchPathOfAQueryNamesNoPackage`.

### Q-NUGET-80 · The withheld-query rule also asks about the runs of ID characters inside a word

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-016 asks `Resolver.KeepsAway` about each term of a query, after the field prefix is dropped and the term is folded like an ID, and a phrase word by word; a term that is no name of the format keeps nothing away (Q-NUGET-17). A word with a character an ID cannot hold (`acme!`, `acme*`, `"acme,"`, `unknown:acme`) is no name, so it was never protected, while an upstream's tokenizer reads `acme` from it and nuget.org learns the claimed name.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Ask about the word and about every maximal run of letters, digits, `.`, `-` and `_` in it, with and without separators at its ends (chosen) | `withheldNames` in the format; `KeepsAway` unchanged | Punctuation an upstream ignores no longer carries a protected name past the rule; the core's rule stays one function | A few more in-memory lookups per query; a query such as `acme!` is withheld where the spec's letter would have forwarded it |
| (b) Ask about the term as written | The letter of R-NUGET-016 | Nothing to build | A trailing punctuation mark sends a claimed name to the upstream |
| (c) Also ask about every dot-separated part of a word | `contoso.acme` asks about `acme` | Closer to how some upstreams tokenize IDs | `contoso.acme` names no package below `Acme.*`; more queries withheld for names the claims do not cover |

**Choice:** (a).

**Rationale:** the rule exists so that a query for a protected namespace does not leave the network; a rule that a stray `!` defeats protects only careful users. Splitting further at dots (c) would withhold queries for other organisations' packages that merely contain the word. The development agent revisits this if users report public results missing for queries with punctuation, or when an upstream is seen to tokenize at characters that are part of IDs.

**Applied in the spec:** R-NUGET-016 (withheld queries; the upstream is sent the parsed terms the rule checked, and a query with a `version:` term that is no version is not forwarded, because Parse folds such a text to nothing the rule could ask about, found by the code review of the fix wave). Code: [search_remote.go](../../../internal/formats/nuget/search_remote.go) `withheldNames`, `forwardedQ`, `namesNoVersion`. Tests: `TestR_NUGET_016_TheWithheldRuleAsksAboutEveryNameAQueryCarries`, `TestR_NUGET_016_AWithheldQueryIsAnsweredFromTheCacheAndCounted`, `TestR_NUGET_016_TheUpstreamIsSentOnlyTheTermsTheWithheldRuleChecked`.

### Q-NUGET-81 · A remote member of a virtual repository is searched by the code that searches a remote addressed directly

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-018 step 6 said that a remote member contributes nothing until the forwarded search exists, and named the seam `Format.searchRemote`, which returns the member's hits and count like a local member's search. Step 1 wants the withheld-query rule evaluated with the virtual repository's claims and pin rules, step 2 removes what they keep away from the member, and the member's own include and exclude patterns decide what it serves.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `searchRemote` runs the search of the remote addressed directly on a request derived with `rq.Member`, with the virtual repository's request for the withheld rule and the read scope; it applies the member's patterns to the results and leaves step 2 to the merge; its count is the upstream's less its own removals (chosen) | One `remoteSearch` for both roads | The member's client, cache and populate check apply and the addressed repository stays the virtual one (Q-AUTHZ-165); a claim is asked about once per result; the merge stays unchanged | A planned member that is no member of the repository is an internal error, which a unit test with a hand-built repository cannot set up, so the virtual road is tested over the integration stack |
| (b) A merge-only path that asks the upstream for the window and converts the answer in the merge | The member is a source of rows to the merge | No member request | A second copy of the forwarding rules; the member's populate check and cache would be decided on the virtual repository |
| (c) Search the member's cache only through a virtual repository, forward only on the remote | Simplest | No new road | R-NUGET-018's acceptance criteria (local packages before upstream results) cannot pass; developers add nuget.org as a second source, the setup R-NUGET-026 warns against |

**Choice:** (a). The member is asked for the window like a local member (`take` up to `nuget.search.virtual_merge_window`, from 0), and its results carry their forwarded members into the merge (Q-NUGET-78).

**Rationale:** the rules of R-NUGET-016 are the remote's, whichever road reaches it; the virtual repository adds only its claims and pin rules, which `Resolver.KeepsAway` already evaluates per member. The development agent revisits this when the merge asks a remote member for fewer results than the local members (Q-NUGET-58's revisit condition), which would change what the member is asked for.

**Applied in the spec:** R-NUGET-018 step 6. Code: [search_virtual.go](../../../internal/formats/nuget/search_virtual.go) `searchRemote`, [search_remote.go](../../../internal/formats/nuget/search_remote.go) `searchRemoteMember`, `remoteSearch`. Tests: `TestR_NUGET_018_ARemoteMemberIsSearchedThroughTheVirtualRepositorysMembers`, `TestR_NUGET_018_AVirtualRepositoryForwardsThroughItsRemoteMember` (`test/integration/nuget`).

### Q-NUGET-82 · A remote member's registration reaches the merge as the remote reads it: inflated, with the pages its index lists, converted by the remote

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-NUGET-56 wanted a remote member to hand the merge its upstream index with every page inlined, and Q-NUGET-67 hands the merge the bytes the remote stores. Those bytes are gzip-coded when the upstream codes them (nuget.org's registration hive answers gzip to a request for identity), and the index of an ID with 128 or more versions lists its pages by address. The merge decoded neither, so every nuget.org ID answered 502 through a virtual repository; the code review of 2026-11-02 found it with a probe test. With it: the merge converted an upstream entry with its own code (an entry without `id` rendered `"id":""`, the members the remote keeps were dropped), a version counted as cached from any cached file of it (a `.nuspec` alone listed the version to a caller who may not fill), and the merge fingerprint covered the index's digest alone, so a page that changed under an unchanged index kept the old `ETag` and rendering.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The NuGet virtual adapter reads the member's registration the way the remote's own handler does (chosen) | `Merge` inflates the stored index the engine handed over, reads the pages it lists by address through the member (`Request.Member`, the member's remote engine, its populate right), converts every leaf with `remote.Convert`, and hands the merge entries; the version list is inflated before it is merged | One reading and one conversion for the remote and the virtual repository, so a version shows the same entry through both; the frozen contract is unchanged; a page is fetched, stored and revalidated like the remote's own | A page that cannot be read fails the whole merge, because a merge cannot mark one member partial (H-348); a page has its own period, so the merged entry can hold an older page until the index's entry expires |
| (b) The remote stores an inlined index under the variant `registration` | `PrepareFill` would assemble index and pages | The merge reads one document | `PrepareFill` sees one fetched document and fetches nothing; the engine would have to fetch pages inside a fill |
| (c) A hook of the virtual engine through which a format hands over a member's further documents | The engine collects pages like documents | A page failure could make the merge partial | A change of the frozen contract (ADR-141) for one format's paging |

**Choice:** (a). `merge.Part` carries `Entries` for a remote member and `merge.FromRemote` converts the remote's versions, keeping the members the remote keeps (`Entry.Other`). A member the caller may not fill contributes the leaves of the pages it has stored: a page it would have to fetch is left out, since the merge lists only its cached versions anyway (R-AUTHZ-008). One budget bounds the reading of every remote member of a merge (Q-NUGET-83). The bridge counts a version as cached only when the artifact the format's fill hook inspects is cached, NuGet's `.nupkg` (`formathost` `CachedVersion`, a format without a hook keeps its classification). The virtual engine's merge fingerprint ends with the SHA-256 of the merged bytes, so it changes whenever the bytes do: a format may read more than the documents the engine handed it.

**Rationale:** a remote and a virtual repository that disagree about one version are two answers to one question; reading through the member keeps the populate right and the engine's collapsing on every page. The fingerprint was "changes whenever the merged bytes could", which a format that reads further documents falsifies; hashing the bytes makes it exact at the cost of one SHA-256 per merge. The development agent revisits this when the contract can mark a member partial from inside a merge (then a page failure becomes a partial merge and H-348 closes). Revisited on 2026-12-03: [Q-REPO-500](../repositories-and-proxy.md#q-repo-500--a-remote-member-a-merge-cannot-read-is-left-out-not-the-whole-merge) leaves such a member out.

**Applied in the spec:** R-NUGET-017 (member documents); Q-NUGET-56 superseded in part. Code: [virtual_remote.go](../../../internal/formats/nuget/virtual_remote.go), [virtual.go](../../../internal/formats/nuget/virtual.go), [merge/upstream.go](../../../internal/formats/nuget/merge/upstream.go), [handlers_remote.go](../../../internal/formats/nuget/handlers_remote.go), [formathost/virtual.go](../../../internal/formathost/virtual.go), [virtual/metadata.go](../../../internal/virtual/metadata.go). Tests: `TestR_NUGET_017_AGzipCodedRemoteMemberIsMerged`, `TestR_NUGET_017_ARemoteMemberWithPagesByAddressIsMergedWhole`, `TestR_AUTHZ_008_ARestrictedRemoteMemberContributesTheCachedVersionsOfTheStoredPages`, `TestR_NUGET_017_ARemoteEntryShowsTheSameThroughTheVirtualRepository`, `TestR_NUGET_017_ARemoteEntryIsTheRemotesOwnConversion`, `TestR_AUTHZ_008_AVersionCountsAsCachedOnlyWhenTheArtifactItsFillRecordsIsCached`, `TestR_REPO_020_TheMergeFingerprintFollowsTheMergedBytes`, and the integration tests `TestR_AUTHZ_008_AVersionWhoseOnlyCachedFileIsItsNuspecIsNotListedToACallerWhoMayNotFill`.

### Q-NUGET-83 · What one rendering reads of an upstream registration: 512 pages per index, 32,768 versions, and one document's bytes for all of it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: nothing bounded how many pages an upstream's registration index may list. Each page it lists by address costs an upstream request, a stored document and possibly a URL-map row, and the rendering held the index and every page in memory, each up to `MaxDocumentBytes` inflated. One client request could make Quader fetch and store as many pages as the upstream lists, and a rendering that failed cached nothing, so each retry paid again (the security audit of 2026-11-02).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An index of more than 512 pages is no registration index; one rendering reads at most 32,768 leaves and at most `MaxDocumentBytes` inflated over the index and all its pages together, converting page by page (chosen) | `remote.ParseIndex` refuses the index, so a fill stores nothing and no page is fetched; `remote.Budget` bounds the rendering of a remote and the merge of a virtual repository | Every cost of one request is bounded by constants; a rendering holds at most one document's worth of upstream bytes, the bound the heap gate of R-ARCH-005 assumes of a document held in memory | An upstream ID with more than 32,768 versions cannot be rendered |
| (b) A cap on pages alone | 512 pages | Simple | Pages of tiny leaves still turn the byte bound into millions of rows |
| (c) A setting per remote | `remote.limits.maxRegistrationPages` | An operator can raise it | A setting for a case no known feed has, and a new member of the repository document |

**Choice:** (a). Over the page cap: 502 `nuget_invalid_upstream_document`, the previous stored index kept. Over the leaves: 502 `nuget_invalid_upstream_document`. Over the bytes: 502 `upstream_item_too_large`. The budget of a virtual merge is shared by its remote members. The leaf bound holds at the fill too (found by the security audit of the fix wave): a page of more than 32,768 leaves, and an index that inlines more than 32,768 over its pages, are refused when they are fetched, before a leaf is converted or a URL-map row written, so one fill writes at most that many rows. Page 513 and leaf 32,769 are refused before they are decoded ([Q-NUGET-263](#q-nuget-263--a-rendering-still-reads-128-mib-what-was-missing-are-the-counts)).

**Rationale:** nuget.org pages hold 64 leaves, so 512 pages are 32,768 versions; the caps are far above the IDs the development agent knows of (not checked against nuget.org's largest ID), and they turn "as many as the upstream says" into a constant. The development agent revisits the caps when an upstream ID needs more.

**Applied in the spec:** R-NUGET-015 (the bounds of a registration). Code: [remote/documents.go](../../../internal/formats/nuget/remote/documents.go), [remote/budget.go](../../../internal/formats/nuget/remote/budget.go), [remote/catalog.go](../../../internal/formats/nuget/remote/catalog.go) (`Collector`), [handlers_remote.go](../../../internal/formats/nuget/handlers_remote.go). Tests: `TestR_NUGET_015_AnIndexOfMorePagesThanQuaderReadsIsNoDocument`, `TestR_NUGET_015_AFilledPageOrIndexHoldsNoMoreLeavesThanOneRenderingReads`, `TestR_NUGET_015_ARenderingReadsOneDocumentsWorthOfAnUpstreamRegistration`, `TestR_NUGET_015_CollectorConvertsPageByPageAndKeepsTheFirstLeaf`.

### Q-NUGET-84 · Which fetched package is served without its identity check, and how its declared ID is compared

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-NUGET-53 served and cached every package the archive reader refused, without the identity check. That covered more than "this is no package": a `.nuspec` that compresses better than 100:1, more than 65,535 entries, names the push road refuses, duplicate or overlapping entries, a central directory the local headers contradict, several `.nuspec` files, an ID or a version that does not parse. An upstream could serve package B under the path of package A in such an archive and have it cached under A for good. The identity check compared the declared ID with the path's under Unicode case folding, which matches U+017F LONG S with `s`, and the rows took the declared spelling, while the item took the path's, so an eviction left an orphan package row.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Only content no reader takes for a package passes as it came: no ZIP end record in the window a reader searches, a ZIP archive without a `.nuspec` at its root, a `.nuspec` that is not well-formed XML; every other refusal, and an ID or version that does not parse, is 502 `upstream_package_mismatch` and stores nothing (chosen) | What passes cannot be taken by a client for another package; everything a client might read is checked or refused | Closes the bypass; the push road's protections hold for cached packages too | A legacy package that a client reads and Quader's reader refuses (more than 65,535 entries, a `.nuspec` in another encoding) cannot be restored through Quader |
| (b) Every refusal passes | Q-NUGET-53 | Every legacy package is served | The bypass above |
| (c) Always run the identity check, under the fixed bounds of R-ARCH-028 only | Read the `.nuspec` whatever the reader refused | Fewer refusals | The refusals of structure (overlap, a directory two readers read differently) are what makes the `.nuspec` Quader reads possibly not the one a client reads |

| Option for the ID | What it means | For | Against |
|---|---|---|---|
| (a) Both sides lower-cased character by character with Unicode's simple lowercase mapping, as .NET's `ToLowerInvariant` does, must be equal; the rows take the path's ID (chosen) | A client builds the path by lower-casing the ID that way, so the declared ID equals the path's exactly when a client would ask for it there | U+212A KELVIN SIGN matches `k` (a client asks for `kelvin`), U+017F LONG S does not match `s`; no orphan rows | Go's and .NET's tables can differ in a character the development agent did not check |
| (b) Unicode simple case folding | Q-NUGET-53 | — | Accepts IDs no client asks for at that path |
| (c) The declared ID with its ASCII letters lower-cased equals the path's ID | The audit's proposal | Strict | A client asks for a legacy ID such as `Ünïcode.Pkg` as `ünïcode.pkg`, which this refuses; R-NUGET-003 promises those IDs stay restorable (Q-NUGET-3) |

**Choice:** (a) and (a). The pass-through cases are recognised by the reader's reason (`nupkg.ErrNotZip` with no end-record signature in the last 64 KiB and 22 bytes, `nupkg.ErrNoNuspec`, `nuspec.ErrNotXML`), so a damaged archive that another reader may still open is refused. The detail of the 502 names the reader's reason. The counter `quader_nuget_remote_unparseable_packages_total` counts what passes. This deviates from the fix the task named for the comparison ("ASCII lower-case"), for the reason in (c).

**Rationale:** the identity is the only check an upstream without a digest allows (H-35); a package served without it must be one nobody can mistake for a package. The development agent revisits the list when a feed in use serves packages that clients read and Quader's reader refuses (then the reader's limits, not the pass-through, should move), and the comparison if a difference between Go's and .NET's lowercase tables shows.

**Applied in the spec:** R-NUGET-003 (the comparison and the rows' ID), R-NUGET-015 (the fill); Q-NUGET-53 superseded in part. Code: [remote_fill.go](../../../internal/formats/nuget/remote_fill.go), [id.go](../../../internal/formats/nuget/id/id.go) `SameID`. Tests: `TestR_NUGET_015_APackageWhoseIdentityCannotBeCheckedIs502AndStoresNothing`, `TestR_NUGET_015_ContentThatIsNoPackageForAnyReaderIsServedAsItCame`, `TestR_NUGET_003_TheRowsOfACachedPackageAreKeyedByThePathsID`, `TestR_NUGET_003_SameID`, `TestR_NUGET_003_InspectFillComparesANonASCIIIDAsAClientLowerCasesIt`.

### Q-NUGET-85 · A remote's deprecation, vulnerabilities and alternate package come without the upstream's addresses; advisoryUrl stays a link for people

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-015 said both "catalog entry properties are copied, including `deprecation` and `vulnerabilities`" and "every URL except `projectUrl`, `licenseUrl` and `iconUrl` is Quader's". nuget.org writes both members as JSON-LD: the deprecation, each advisory and the alternate package carry an `@id` in its catalog or registration, and an advisory carries `advisoryUrl`, a page on github.com. The remote and the merge copied the members verbatim, so the criterion failed on every package with an advisory (`newtonsoft.json` below 13.0.1 on nuget.org); the stub had none, so CI passed.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Drop `@id` and `@type` at every depth; keep `advisoryUrl` when it is an absolute `http` or `https` address without user info, like `projectUrl`; drop any other member that holds an address (chosen) | A client reads `reasons`, `message`, `alternatePackage.id` and `.range`, `severity`, `advisoryUrl`, all kept | The advisory link a person follows stays; no address of the upstream's API remains | A client that read `@id` would lose it (none known) |
| (b) Rewrite each `@id` to Quader's leaf with a fragment, the alternate package's to Quader's registration index | The JSON-LD shape stays | Closest to nuget.org's bytes | Addresses that nothing resolves on Quader's side (a leaf fragment), for no client that reads them |
| (c) Pass both members verbatim and amend the criterion | Q-NUGET-52 | Nothing lost | The upstream's catalog addresses in Quader's documents |
| (d) Drop `advisoryUrl` too | Strict | Every URL Quader's | The advisory a person needs to judge a vulnerable dependency is gone |

**Choice:** (a). What an address is, Q-NUGET-52 says: any scheme, `//` and a UNC path, not `http` and `https` alone. The members are written compact with their keys in order; a member with nothing left is absent; a non-web `advisoryUrl` is dropped and its advisory kept with its severity. The local class has neither member. The stub's corpus deprecates `Newtonsoft.Json` 13.0.1 (with an alternate package) and records an advisory against it, with nuget.org's JSON-LD addresses, so the rule is in every run.

**Rationale:** `advisoryUrl` is a link shown to people, like `projectUrl`, which Quader never follows; the JSON-LD addresses are the upstream's API, which Quader replaces everywhere else. The development agent revisits this if a client turns out to read a dropped member.

**Applied in the spec:** R-NUGET-015 (the copy rule, the URL table and the criterion on the URLs of a registration), R-NUGET-016 (the forwarded search cleans both members the same way); Q-NUGET-52 superseded in part. Code: [remote/passthrough.go](../../../internal/formats/nuget/remote/passthrough.go) (`Deprecation`, `Vulnerabilities`), [remote/catalog.go](../../../internal/formats/nuget/remote/catalog.go), [search_remote.go](../../../internal/formats/nuget/search_remote.go) `upstreamResult.hit`, [test/nugetstub](../../../test/nugetstub/docs.go). Tests: `TestR_NUGET_015_DeprecationAndVulnerabilitiesComeWithoutTheUpstreamsAddresses`, `TestR_NUGET_016_AForwardedResultComesWithoutTheUpstreamsAddresses`, `TestR_NUGET_015_APassThroughMemberWithNothingLeftIsAbsent`, `TestR_NUGET_015_TheCorpusDeprecatesAVersionAndRecordsAnAdvisory`, and the integration test `TestR_NUGET_015_RegistrationsAreRenderedOnTheServingRepository`.

### Q-NUGET-86 · The first answer to a cache miss: a body within the withheld tail is answered from the stored entry, a longer one streams with the headers that do not depend on the body

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the request that fetches an artifact streams the upstream's body to its client while it arrives (R-REPO-041, Q-REPO-94); that answer carried the upstream's media type, the length and `Cache-Status`, and none of `ETag`, `Last-Modified`, `Accept-Ranges`, `Cache-Control` and `Repr-Digest`, which every later answer from the stored entry carries. The e2e test of E3.6 found it on the `.nuspec` of a remote and had to fetch the file once before it compared replicas. NuGet's `.nupkg` was not affected: the fill hook serves its leader from the stored entry (Q-ARCH-267).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A body whose announced length fits in the withheld tail (64 KiB) is not streamed: the stored entry answers it with every header of a stored answer; a longer body streams with `Accept-Ranges` and the `Cache-Control` of a stored answer, which the host names (`proxy.Request.Headers`) (chosen) | No byte of a body within the tail leaves before the commit anyway, so serving it from the entry costs nothing; a long body keeps its early first byte | Small files (a `.nuspec`, most documents of a package) answer the same on the first request as later; a streamed answer differs only in the validators the whole body decides | A body longer than 64 KiB still has no `ETag`, `Last-Modified` or `Repr-Digest` on its first answer |
| (b) Never stream: the leader is answered from the stored entry | Q-REPO-94 (c) | Every first answer is a stored one | Q-REPO-94 refused it: a large artifact sends nothing for minutes and meets idle timeouts of the edge |
| (c) Keep the stream as it was | — | No change | The difference E3.6 found |

**Choice:** (a). With the object store unavailable, a body that was held back (the fill hook, or a body within the tail) is replayed to the leader from the spool, verified, with the same headers. npm and every other format follow the same rule; their tarballs above 64 KiB stream as before.

**Rationale:** the withheld tail already decides when the first byte leaves; making the threshold of streaming the same number removes the only case in which streaming bought nothing and cost the headers. The validators of a longer body need the body. The development agent revisits this when a client needs a validator on the first answer of a large artifact (then the leader waits for the commit as a waiter does, and Q-REPO-94 is reopened).

**Applied in the spec:** [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-041 (the withheld tail). Code: [proxy/artifact.go](../../../internal/proxy/artifact.go), [proxy/integrity.go](../../../internal/proxy/integrity.go), [proxy/types.go](../../../internal/proxy/types.go) `Request.Headers`, [formathost/remote.go](../../../internal/formathost/remote.go). Tests: the integration test `TestR_NUGET_015_TheFirstAnswerOfACacheMissCarriesTheHeadersOfAStoredAnswer` (directly and through a virtual repository), the engine's decision that holds such a body (`fillHeld`) in the unit test `TestR_REPO_041_TheFirstAnswerOfASmallMissComesFromTheStoredEntry` ([held_test.go](../../../internal/proxy/held_test.go)), and the proxy and npm integration packages, which pass unchanged.

### Q-NUGET-87 · On an endpoint with rules the validator of a local or virtual document follows its filtered bytes, and a virtual validator names the ID

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the weak ETag of a local document was a hash of its inputs with `packages.rev_seq`, that of a virtual document one with the merge fingerprint (R-NUGET-002, Q-NUGET-9). Both rise with every write of the ID, a write of a version that an endpoint with rules hides included, while the filtered body stays the same, so a consumer polling with `If-None-Match` learned when hidden versions were pushed, unlisted, relisted or deleted (security audit of 2026-11-02, finding F-23). The virtual value did not name the ID either: the engine's fingerprint names the members and their revisions, so two IDs of one member at one revision shared a value (code review of the same day).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) On an endpoint with rules the SHA-256 of the filtered identity rendering takes the place of the revision and of the merge fingerprint among the inputs (chosen) | `serveFiltered` and `serveVirtualFiltered` take the identity rendering from the rendition cache, keyed as before, or render it, and hash it into `document.Inputs.Content` | The value moves exactly when the shown bytes move; every replica computes it alike, because a rendering is a function of its inputs (R-NUGET-030); gzip and identity share it; an empty `Content` leaves the hash as it was, so a local document outside such an endpoint keeps its value | A 304 on such an endpoint costs a cache hit, or after a write of the ID a read of the rows and a rendering, because the rendition cache is keyed by the revision |
| (b) A hash of the filtered inputs: the exposed versions with their listed state and a digest of their metadata | A pass over the rows before the 304 | No rendering for a 304 | A second definition of what a document shows beside the renderer, which has to follow every field the renderer adds |
| (c) Keep the revision and record the signal as a gap beside H-60 | Nothing changes | No cost | The signal stays, on the endpoints that exist for consumers who must not learn about unreleased versions |

**Choice:** (a). The variant of a virtual value carries the lower-case ID, as the remote's does.

**Rationale:** the bytes the endpoint shows are the one input that may move the value there, and hashing them is the one definition that cannot drift from the renderer; the cost falls on endpoints with rules only, and only after a write. The new inputs change the value of every virtual document and of every document on an endpoint with rules once: during the rolling upgrade a client may get a 200 where a 304 was possible, never a 304 for other bytes. The remote class first kept the digest of the stored upstream documents (Q-NUGET-52), which an upstream change of a hidden version moves; the development agent applied the same choice to it (`serveRemoteFiltered` in `serveRemote`), and the stored digests stay in the rendition key only. The development agent revisits this if the renderings on endpoints with rules show in the request latency.

**Applied in the spec:** R-NUGET-002 (the inputs of the value), R-NUGET-034 (Validators). Code: [documents.go](../../../internal/formats/nuget/documents.go), [handlers_virtual.go](../../../internal/formats/nuget/handlers_virtual.go), [handlers_remote.go](../../../internal/formats/nuget/handlers_remote.go), [document.go](../../../internal/formats/nuget/document/document.go). Tests: `TestR_NUGET_034_TheValidatorOnAnEndpointWithRulesFollowsOnlyWhatTheEndpointShows`, `TestR_NUGET_034_TheValidatorOfAVirtualDocumentOnAnEndpointWithRulesFollowsOnlyWhatItShows`, `TestR_NUGET_034_TheValidatorOfARemoteDocumentOnAnEndpointWithRulesFollowsOnlyWhatItShows`, `TestR_NUGET_002_TheValidatorOfAVirtualDocumentNamesThePackage`, `TestR_NUGET_002_AnEmptyContentKeepsTheValueOfEarlierReleases`.

### Q-NUGET-88 · A removal never waits for a folder inside its transaction; a folder another transaction holds goes after the commit

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a push of a new version holds the ID's folder and every other ancestor `FOR SHARE` from its link step to its commit (Q-STOR-144) and takes the package row in its storage hook (R-NUGET-006). A hard delete of another version takes the package row first, because the version and the tombstone are read under it (R-NUGET-006), and after removing the files it took the folders it emptied `FOR UPDATE`, waiting for the push. The two waited for each other in a circle, which PostgreSQL broke after `deadlock_timeout` with 40P01 and the retry repeated (code review of 2026-11-02, finding F-23). Every removal that locks a package row before its files takes the same order: a raw delete through `/files/` (the generic layer locks the packages in `DeleteSpec.Extra`), the eviction of a remote, an npm unpublish. The integration test that arranges the circle and then races six pushes against six hard deletes on two replicas counted 20 deadlocks in its database before the change, and three requests of the race answered 500 when the retry gave up.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A removing transaction takes a folder's lock only when it is free (`FOR UPDATE SKIP LOCKED`); a folder another transaction holds is removed after the commit in a transaction of its own (chosen) | `items.Store.removeEmptied` and `sweepAncestors` in `RemoveIn` and the synchronous `Delete`; the statements `LockFolderExclusiveFree` and `FolderLive`; the sweep runs from `meta.Tx.After`, waits for the holder, removes the folder if it is still empty and walks up | One rule for every removal and every format; no removal waits for a deploy, so no circle through a package row remains; an uncontended removal removes its folders in its own transaction as before | A folder that was held goes in a second transaction after the commit, and the answer of the request waits for it (bounded by `lock_timeout`); a process that dies between the two leaves an empty implicit folder until a later removal below it takes it |
| (b) The delete locks the folder chain before the package row | One order: folders, then the package row | The textbook form | The format's route has no way to lock folders: a method on `formats.PackageWriter` changes the frozen contract (ADR-141); the `/files/` road locks packages in `Extra` before the store sees a folder; every deploy below the ID waits for every delete |
| (c) Look for other children before taking the lock | Skip the lock when another child is visible | Small | The circle stays when the deleted version was the last committed child (the push's own child is not committed); two deletes that each see the other's child both keep a folder that ends up empty |
| (d) Keep it: the retry resolves it | — | Nothing to build | One `deadlock_timeout` per collision, and a 500 when collisions repeat, as the race showed |

**Choice:** (a).

**Rationale:** the removal is the side that can wait: an empty folder is a cosmetic state for one more short transaction, while a deploy cannot go on without its folders. The job `items-delete` removes its folders in transactions that hold nothing else and keeps waiting for them. The development agent revisits this if the sweep's log line ("was not removed after its commit", a `lock_timeout` behind a long deploy) shows in operation.

**Applied in the spec:** R-NUGET-007 (a hard delete beside a push of another version). Code: [sweep.go](../../../internal/items/sweep.go), [delete.go](../../../internal/items/delete.go), [files.sql](../../../internal/meta/postgres/queries/files.sql). Developer docs: [items.md](../../developer/items.md), [files.md](../../developer/files.md). Tests: `TestR_NUGET_007_APushAndAHardDeleteOfAnotherVersionNeverDeadlock`, `TestR_STOR_018_ARemovalDoesNotWaitForAFolderAnotherTransactionHolds`.

### Q-NUGET-89 · The package reader refuses a second end record after the one it reads and holds every entry to the data offset it checked

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the bounded scan of R-NUGET-005 step 1 (Q-NUGET-23) takes the end-of-central-directory record whose comment ends at the end of the archive. `archive/zip` of Go 1.27.3, which opens the entries, takes the last end-record signature whose 22-byte record fits, also when bytes follow its comment. An archive with a second end record inside the first one's comment was therefore read through two central directories: the scan checked one, the standard library served the other, and the two were compared by name, flags, method and sizes only (security audit of 2026-11-02, finding F-26). The unit test builds such a package whose second directory points the `.nuspec` at other bytes of the same size: before the change `Inspect` returned the identity `Evil.Widgets` of the bytes the scan never checked, while the scan had checked `Acme.Widgets`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refuse an end-record signature after the chosen record wherever a whole record fits, and compare each entry's `(*zip.File).DataOffset()` with the offset the scan computed from the local header it checked (chosen) | `endRecord` in [scan.go](../../../internal/formats/nuget/nupkg/scan.go), `readBy` in [nupkg.go](../../../internal/formats/nuget/nupkg/nupkg.go); 400 `nuget_invalid_package` with the reason that the two readers disagree | The two readers read one directory and take every entry's data from the place the scan checked; the offset comparison also catches a reader that moves the offsets, as `archive/zip` does for bytes in front of an archive | One more local header read per entry; a package whose comment holds the signature where a record fits is refused |
| (b) Take the record `archive/zip` takes | Follow the library's rule | No refusal | The check follows one library's heuristic, and the scan's rule exists so that a comment cannot carry an archive of its own (`TestR_NUGET_005_NupkgCommentCannotHideAnArchive`) |
| (c) Compare the checksums as well | Each entry's CRC-32 beside the offset | — | Once both readers read one directory the checksums are those of the same records |

**Choice:** (a).

**Rationale:** the reader's promise is that what was checked is what is served; refusing the ambiguous archive keeps that without following any reader's guess. The price is the refusal of a package whose comment holds the signature where a record fits. The development agent revisits this if a package from a real client is refused for a signature in its comment.

**One condition more since 2026-12-23** ([Q-ARCH-1573](../architecture.md#q-arch-1573--a-zips-central-directory-ends-where-its-end-record-begins)): the central directory ends where its end record begins. Before, the readers were compared after `archive/zip` had parsed every header it found behind the directory, however many.

**Applied in the spec:** R-NUGET-005 step 1. Tests: `TestR_NUGET_005_AnEndRecordAfterTheOneTheScanChoseIsRefused`, `TestR_NUGET_005_TheDirectoryEndsWhereItsEndRecordBegins`, `TestR_NUGET_005_EveryEntryIsReadFromTheOffsetTheScanChecked`; the seed and the corpus entry `second-end-record` of `FuzzInspect`.

### Q-NUGET-90 · A forwarded search answer is read within 8 MiB, and a result within the versions Quader reads of one ID

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the engine keeps an upstream's search answer as received (`proxy_query_results`, Q-ARCH-270) and the format parses and filters it on every use, so that a claim or a grant change applies to a cached answer at once (R-NUGET-016). The answer was decoded within `MaxDocumentBytes` (128 MiB), a gzip coding the upstream applied although identity was asked included, and each result's versions were deduplicated by comparing every pair: an upstream could make every use of a cached answer inflate a small gzip stream to 128 MiB, and a result of 40,000 versions took about a minute of CPU (security audit of the fix wave, 2026-11-02).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read the answer within 8 MiB inflated; remove a result that lists more than `remote.MaxLeaves` (32,768) versions; deduplicate with a set; stop when the request ends (chosen) | `maxSearchAnswerBytes`, `upstreamResult.hit`, `keepForCaller` | Each use costs at most 8 MiB of inflation and linear work; 8 MiB is the default of `proxy.query_cache_bytes`, beyond which the engine keeps no copy anyway; nuget.org answers `take=20` in some tens of KiB | A `take` near `nuget.search.max_take` over packages with long version lists can exceed it and is answered from the cache |
| (b) Keep the converted hits in the engine's cache instead of the bytes | Parse once per fetch | Least work per use | The engine stores bytes for every format (Q-ARCH-270); the frozen contract (ADR-141) would need an ADR |
| (c) Refuse a gzip coding when identity was asked | Strict | No inflation at all | nuget.org's hosts gzip some answers regardless; the search would fall back to the cache for them |

**Choice:** (a). The same cap of versions that one rendering of a registration reads (Q-NUGET-83) applies to one result, counted before deduplication, because the work is proportional to what the upstream sent.

**Rationale:** the bound follows the one place the answer is kept and keeps the per-use cost of a cached answer small and constant; a result beyond the version cap is the same refusal the registration gives for that ID. The development agent revisits this when a common client asks for pages that exceed 8 MiB, or with the next ADR on the format contract, which could hand the format a parsed copy (b).

**Applied in the spec:** R-NUGET-016 (the answer bound). Code: [search_remote.go](../../../internal/formats/nuget/search_remote.go) `maxSearchAnswerBytes`, `parseUpstreamSearch`, `upstreamResult.hit`, `keepForCaller`. Security: [nuget-remote.md](../../security/nuget-remote.md). Tests: `TestR_NUGET_016_AnUpstreamAnswerIsReadWithinItsBounds`.

### Q-NUGET-91 · The run against nuget.org is a read-only subset of the closing set, with the search first and an ID of more than 128 versions

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: E3.1 asks for "the run against nuget.org, in the full run of Test and Release on the commit that closes the phase".
R-NUGET-027's row asks for the remote and symbol criteria against nuget.org and its symbol server, and R-NUGET-015 and
R-NUGET-016 state their criteria against the stub in CI and against nuget.org in that run. The counting stub covers every
criterion that needs a switch: a stopped upstream, a delay, a mismatch, a gone ID and request counts. What only nuget.org shows
is its real shape:
- registrations stored gzip-encoded, whatever the request asked for;
- the pages of a large ID listed by address, not inlined;
- a search with download counts;
- vulnerabilities on old versions.

npm runs its public subset in `TestNPMClosing` (Q-NPM-46).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A read-only subset in the set `nuget-closing`: `TestNuGetClosingPublic` (chosen) | A remote of `https://api.nuget.org/v3/index.json` (no `extraHosts`, so the default `*.nuget.org`) and a virtual repository with `nuget-e2e` and that remote, both new for the run. The cases run in this order: (1) `dotnet package search Newtonsoft` through the remote while it has cached nothing, and the addresses of the API search; (2) nuget.exe installs Newtonsoft.Json 13.0.3 through the remote; (3) `dotnet restore` of Newtonsoft.Json 13.0.3 and Serilog 4.3.0 through the virtual repository; (4) the registration of `newtonsoft.json` and of `serilog` through both repositories, with every page followed and every address checked (Q-NUGET-92), and Serilog's versions counted | Every criterion of R-NUGET-015 and R-NUGET-016 that needs no switch runs against the real upstream once per phase, and nothing is written upstream. The cases that need a fix still in progress stay in the test and fail until the fix lands, so they cannot be forgotten | The run depends on nuget.org being reachable from the runner, and on the pinned versions staying published: unlisting keeps a version in the registration; deletion is rare |
| (b) The same cases in the set `nuget`, on every change | — | An earlier signal | CI on every change would depend on the public internet, which R-NUGET-027 rules out for the per-change run |
| (c) Recorded nuget.org answers in the stub | — | No network | Q-NUGET-26 chose a generated corpus; a recording ages and proves nothing about the upstream as it is on the day the phase closes |

**Choice:** (a). The search runs first because a remote searches its own cache until the forwarded search exists. After a
restore, a cache-only search would list Newtonsoft.Json too. On a remote that has cached nothing, a hit with nuget.org's
download count (at least 1,000,000) can only come from forwarding.

The packages are chosen as follows:
- Newtonsoft.Json 13.0.3 is the version R-NUGET-015 names. It has 86 versions in inlined pages.
- Serilog 4.3.0 has 602 versions in ten pages of 64 that nuget.org does not inline (2026-11-02), so the merge of a remote
  member must read the upstream's pages (R-NUGET-017).

Neither package has a dependency for `net10.0`, so a restore reads exactly these IDs. The count is asserted as "more than 128",
not as an exact number, because nuget.org adds versions.

Not in the subset:
- The symbol server: R-NUGET-022 is P1 and not built.
- The criteria that switch the upstream off: nuget.org cannot be switched off, and the stub covers them on every change.

**Rationale:** the closing run should prove the protocol against the upstream customers use, not only against the stub built
from its description, and it must not change that upstream. The development agent would revisit this in two cases:
- the CI runners cannot reach nuget.org;
- Serilog's registration changes shape (its pages inlined), in which case another ID with more than 128 versions in non-inlined
  pages takes its place.

**Applied in the spec:** R-NUGET-027 (the row of the closing run against nuget.org: the symbol criteria join with R-NUGET-022).
Code: [nuget_public_test.go](../../../test/e2e/nuget_public_test.go). Test: `TestNuGetClosingPublic`.

### Q-NUGET-92 · What the address check of the run against nuget.org counts as an address

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-015's criterion says that every URL of the registration index except `projectUrl`, `licenseUrl` and `iconUrl`
starts with `<base>/api/nuget/<key>/v3/`. nuget.org's documents carry three more kinds of URL:
- the IRIs of the JSON-LD `@context`, such as `http://schema.nuget.org/schema#`, and in a search answer an `@base` of the
  upstream's registration hive;
- the GitHub advisory page in `vulnerabilities[].advisoryUrl`, on `newtonsoft.json` below 13.0.1;
- the `@id` of a vulnerability or a deprecation.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every string member that is an absolute `http` or `https` URL, except `projectUrl`, `licenseUrl`, `iconUrl`, `advisoryUrl` and the whole `@context` (chosen) | `foreignAddresses` walks the document | It catches any upstream address a client could follow (a page, a `packageContent`, an `@id` in a vulnerability), including members that no table names | `advisoryUrl` is left out, as Q-NUGET-85 keeps it |
| (b) Only the members of R-NUGET-015's rewriting table | — | The letter of the table | It misses members nobody listed, such as the `@id` in `vulnerabilities`, which is what Q-NUGET-85 removes |
| (c) Every URL, without exceptions | — | Simple | The web links and the vocabulary IRIs are not Quader's by design, so the check could never pass |

**Choice:** (a). `advisoryUrl` is a page for people, like `projectUrl`, and Q-NUGET-85 keeps it in the registration and the
forwarded search only as an absolute `http` or `https` address without user info, so the check leaves it out like the other
links for people; every `@id` and `@type` inside `deprecation` and `vulnerabilities` is dropped there and is checked here. A
NuGet client never requests an IRI of `@context`.

**Rationale:** the criterion is about where a client goes next, and every member that holds an address can send it somewhere.
Listing the exceptions instead of the rules keeps a new upstream member from slipping past the check. The development agent
would revisit this if a NuGet client starts to resolve JSON-LD IRIs, or if Q-NUGET-85 is revisited for `advisoryUrl`.

**Applied in the spec:** none (R-NUGET-015's criterion is unchanged; the check reads it). Code: `foreignAddresses` in
[nuget_public_test.go](../../../test/e2e/nuget_public_test.go).

### Q-NUGET-93 · The versions stored before the SemVer 2 classification counted dependency ranges are recomputed once, by a background job in Go

Status: **Superseded by [Q-ARCH-341](../architecture.md#q-arch-341--code-shaped-only-by-the-compatibility-rules-is-cleaned-up-the-cluster-minimum-version-stays)**
on 2026-12-09: pre-alpha keeps no data migration path ([CLAUDE.md](../../../CLAUDE.md)). The background job
`data_migration_nuget_semver2`, which recomputed `is_semver2` of the rows release 0.9.0 and older stored, is removed with its tests;
such rows keep the flag they were stored with.

### Q-NUGET-94 · A forwarded answer fetched under the remote's current configuration outlives both applications of a change

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-016 keeps a forwarded answer per replica in `proxy_query_results`, keyed by the remote, its configuration
version and the upstream URL (Q-ARCH-270), and its claim criterion needs every replica to still hold that answer when the
claim lands. A replica applies a change of `repo_config` twice: at once (the writer itself, or Valkey's message) and again
with the change-log poll up to `cluster.epoch_poll_interval` later ([architecture.md](../architecture.md) R-ARCH-018 steps
2 to 4). The cache dropped every copy of the repository on each application, and its fill (`Cache.Load`) stored nothing
while the applied epoch of `repo_config` moved. A copy fetched within one poll interval after the remote was created or
changed, under the configuration that change produced, was therefore dropped by the poll's second application, and a fill
that ran while the poll applied a change of any other repository was not kept at all. Test and Release run 41441061809
(2026-11-02) showed it: in `TestNuGetSearchClaimTiming` the first of three replicas cached the answer 0.97 s after the
remote's creation, the other two after 1.0 s, and after the claim only the first asked the upstream again (one new search).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A change drops the copies of older configuration versions only, and a fill is stored without the epoch check (chosen) | The `repo_config` payload carries the `config_version` the write left (`{"id", "key", "op", "version"}`); `proxy_query_results` drops the repository's copies whose key holds an older version, and every copy on `deleting` and `deleted`; a payload that carries no version is unreadable and flushes the cache; `Engine.Query` stores a fetched answer with `Cache.Set` | The key already carries the version, which makes it R-ARCH-018's self-validating key: a copy is served only to a request that read the same configuration, so a change message only evicts early. A copy survives both applications of its own change and every change of another repository. The other consumers of the area ignore the new member | A fill that a change of its own repository overtook stores a copy under the older version; no request reads it, and it leaves with the period or the LRU |
| (b) The e2e test waits one poll interval after it creates its repositories | The test changes, the product does not | No code change | The extra upstream search after every change of a repository stays, per replica and query; a fill of any remote that meets any repository's change is still not kept; "both still hold the cached upstream response" would hold by timing only |
| (c) The poll skips a change the replica already applied from Valkey | Deduplicate by epoch | No payload change | A lost, early or forged message would then suppress the change; R-ARCH-018 step 4 excludes it |
| (d) No area for the cache: the versioned key and the period alone | No eviction at all | Simplest | The copies of an older configuration and of a deleted remote stay up to `remote_result_ttl` (at most one hour) in the 8 MiB budget |

**Choice:** (a). A deletion drops every copy of the repository, and a payload that carries no version is unreadable and flushes the cache;
no writer of the product sends one. The version is the row's `config_version` after the
write: a create writes 1, an update and the mark for deletion raise it, and a write of a delivery rule leaves it and sends the one
it found, so it drops no copy ([remote-curation.md](../remote-curation.md) R-CUR-006).

**Rationale:** the key was chosen self-validating so that change messages only evict early; the cache did not use that and
paid for every change twice on every replica, and the fill rule, which protects caches filled from PostgreSQL, kept answers
of the upstream out whenever anything in the installation changed a repository. The development agent revisits this if a
setting outside `config_version` starts to decide what an upstream answers, which the key would then have to carry.

**Applied in the spec:** R-NUGET-016 (the key and the change of the remote's configuration),
[repositories-and-proxy.md](../repositories-and-proxy.md) (the payload of `repo_config`, in the preamble of the management
API), [architecture.md](../architecture.md) Q-ARCH-270 (amended). Code: `changePayload` in
[service.go](../../../internal/repository/service.go), `registerQueries`, `repository.ChangeEviction` (the reader of the payload, shared with the client cache) and `Query` in
[query.go](../../../internal/proxy/query.go). Tests: `TestR_ARCH_013_ACopyOfTheCurrentConfigurationOutlivesTheChange` in
[query_test.go](../../../test/integration/proxy/query_test.go), `TestChangeEviction` in
[change_test.go](../../../internal/repository/change_test.go), `TestCreateReadUpdate` (the payload's version) in
[crud_test.go](../../../test/integration/repository/crud_test.go), `TestNuGetSearchClaimTiming` in
[nuget_search_claims_test.go](../../../test/e2e/nuget_search_claims_test.go).

### Q-NUGET-95 · A NuGet mirror discovers through the catalog, else the search, else exact IDs

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-151](../../decisions.md#adr-151--a-remote-repository-can-mirror-its-upstream-in-the-background).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Catalog/3.0.0` where the service index lists it, else the search resource, else exact IDs (chosen) | The documented resources in the order of their completeness | The catalog is complete and incremental by design; the search covers private sources without a catalog; exact IDs always work | The first catalog pass of nuget.org reads the whole catalog, whatever the patterns |
| (b) The search only | One method | Simpler | nuget.org's window ends at `skip` 3,000; never complete for a large source |
| (c) The autocomplete resource with ID prefixes | Prefix listing | Narrow | Also capped, and documented for typing, not for enumeration |

**Choice:** (a).

**Rationale:** the catalog is the resource the documentation names for mirrors and indexers, with a cursor algorithm of its own. The
development agent would revisit the first pass's cost if a full read of nuget.org's catalog takes longer than a day at the default
concurrency.

**Applied in the spec:** the section "Mirror discovery".

### Q-NUGET-96 · The catalog cursor is the commit timestamp of the last commit queued whole

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The `commitTimeStamp` of the last commit whose items were all queued (chosen) | The documentation's cursor, never Quader's clock | Items of one commit have no order, so a cursor inside a commit could skip some; a later page never changes an earlier one | A page re-read after a drain queues some IDs twice, which the pending table absorbs |
| (b) The last page's `@id` | A page cursor | Fewer requests | Page URLs "are not intended to be predictable"; a page grows until a newer one exists |

**Choice:** (a).

**Rationale:** it is the cursor the catalog's authors prescribe, and the pending table makes a repeat harmless. The development agent
would revisit it if an upstream's catalog commits are larger than one page.

**Applied in the spec:** the section "Mirror discovery".

### Q-NUGET-97 · What a NuGet mirror stores of an ID

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The version list and the registration as documents, the `.nupkg` of every counted version, unlisted ones included (chosen) | What `dotnet restore` reads | A restore succeeds with the upstream down; unlisted versions stay restorable as on nuget.org | The `.nuspec`, icons and READMEs are fetched on first use |
| (b) Also the `.nuspec` and the embedded files | Everything addressable | Complete | The `.nuspec` is inside the `.nupkg`; doubles the requests for what restores rarely read |
| (c) Listed versions only | Search's view | Smaller | A lockfile that pins an unlisted version fails with the upstream down |

**Choice:** (a).

**Rationale:** the mirror exists so that restores do not depend on the upstream; the `.nupkg` is what they need. The development agent
would revisit (b) if clients in use read `.nuspec` files from the flat container during restore.

**Applied in the spec:** the section "Mirror discovery".

### Q-NUGET-98 · A truncated listing completes the pass and says so

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Complete with `discoveryComplete: false` and a note (chosen) | The pass stores what it saw | The mirror is useful within the window; the status says what is missing | An operator has to read the status to learn it |
| (b) Fail the pass | Fail closed | Loud | A source with a capped search could never be mirrored at all |

**Choice:** (a).

**Rationale:** a truncated listing is a property of the upstream, not an error of the pass. The development agent would revisit it if
a source's window moves between passes so that different subsets are mirrored each time.

**Applied in the spec:** the section "Mirror discovery"; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-051.

### Q-NUGET-99 · A NuGet mirror adds no host of its own, and a page on a foreign host fails the pass

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No mirror host: the catalog and the search are reached under the host rules of R-NUGET-014, a page on another host fails the pass (chosen) | `MirrorHosts` is empty | The resources are the ones the service index names, so the operator's `extraHosts` list is the one place that widens the hosts; no credential question arises | nuget.org's search and catalog hosts have to be on `extraHosts` (or `*.nuget.org`, as R-NUGET-014 proposes) for a mirror to run |
| (b) A fixed host list for nuget.org | The format names the catalog and search hosts of nuget.org | Works out of the box | A second source of truth beside the service index and `extraHosts`; the lister would send requests to hosts no operator allowed |
| (c) Skip a catalog page on a foreign host | Read what is reachable | The pass goes on | A silent gap in a mirror that promises completeness |

**Choice:** (a).

**Rationale:** the service index is the upstream's own statement of where its resources are, and the host rules decide which of those hosts
a Quader contacts; the mirror reads nothing that a client's restore could not read. The development agent would revisit it if a
real upstream's service index names a catalog on a host that no rule of R-NUGET-014 admits for its own restores.

**Applied in the spec:** the section "Mirror discovery" (Hosts).

### Q-NUGET-100 · The catalog cursor carries the page in progress and a position inside a commit that is too large for a call

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `{"commit","page","skip"}`: the last commit queued whole, the page in progress, the IDs of the next commit already queued (chosen) | A call returns whole commits; a commit larger than the call's limit is returned in parts, in the order of the ID | The cursor is still the catalog's own (Q-NUGET-96) and never inside a commit except when a commit alone is too large; the page in progress spares the index of one call; a repeated call gives the same page | A commit is assumed to lie on one page of the catalog, as the documentation's append rule has it |
| (b) The commit only | A commit larger than the limit is returned whole | Simplest | Breaks the contract's `Limit` for such a commit |
| (c) Read the whole catalog in the first call | One call per pass | No cursor inside a pass | A day-long call that cannot be resumed after a drain |

**Choice:** (a).

**Rationale:** the engine's page size is its own; a format that returns more than `Limit` breaks the contract, and one that cannot resume
inside a commit breaks the repeat after a crash. The development agent would revisit the assumption that a commit lies on one page if an
upstream is found whose catalog spreads one commit over pages.

**Applied in the spec:** the section "Mirror discovery" (Methods, Cursor). Code: `mirrorFeed` in [mirror_feed.go](../../../internal/formats/nuget/mirror_feed.go).

### Q-NUGET-101 · A listing that ends before its hit count is truncated, whichever way the upstream ends it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A 4xx at a `skip` above 0, an empty page, or a short page before `totalHits` end the pass as truncated with the note (chosen) | Every end before the hit count is flagged | A capped window cannot pass for a complete listing, whether the upstream answers an error or just stops | A search whose `totalHits` is approximate flags a complete listing as truncated |
| (b) Only the 4xx | The refusal of Q-NUGET-98 | No false flag | An upstream that answers empty pages above its cap gives a silent gap |
| (c) Every 4xx, also at `skip` 0 | Any refusal ends the pass | One rule | A refusal of the first request is a failure of the upstream, not a window |

**Choice:** (a).

**Rationale:** a mirror that says it is complete when it is not is worse than a flag that says too much; the note names the numbers, so an operator
can tell. The development agent would revisit it if a source's `totalHits` is found to be an estimate that differs from the rows it serves.

**Applied in the spec:** the section "Mirror discovery" (Methods, `listing`). Code: `mirrorListing` in [mirror_listing.go](../../../internal/formats/nuget/mirror_listing.go).

### Q-NUGET-102 · A delete and a details record of one ID in a call make a name, and a commit of records the format does not read still moves the cursor

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An ID is removed only when every record of it in the call is a `PackageDelete`; every commit with any item moves the cursor (chosen) | `Page.Names` wins over `Page.Removed` | A version published in the commit that deletes another, or after a delete, must be mirrored; a commit of record types a later catalog version adds does not stall the cursor | A removed ID that was only deleted is refreshed, not dropped, which is all a mirror does (Q-REPO-144) |
| (b) Last record wins | Order decides | Mirrors the catalog's log | Items of one commit have no order, so the result would depend on the page's serialization |
| (c) Both lists | The ID in both | Complete | The contract says the engine refreshes a removed name through the plan: a name is enough |

**Choice:** (a).

**Rationale:** the plan of an ID reads the version list as it is now, so the engine needs only to know that the ID changed; "removed" is the weaker
statement. The development agent would revisit it if the engine learns to treat a removed name differently from a pending one (for example by
skipping the artifact fill).

**Applied in the spec:** the section "Mirror discovery" (Methods, `feed`).

### Q-NUGET-103 · The plan reads the registration for sizes only and does not fail without it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The version list decides the versions, the registration gives the sizes, a missing registration gives none (chosen) | The registration index and the pages it does not inline are filled and read; a size is a positive `packageSize` of an entry | Every restore document is stored and the engine can plan its bytes (R-REPO-052); a version list is what the flat container's restore reads | A version in the list but not in the registration has no size |
| (b) The registration decides the versions | Leaves are the plan | One document less to trust | The registration drops unlisted versions on some sources; the list keeps them (Q-NUGET-97) |
| (c) Fail the plan without a registration | Fail closed | A mirror never holds a package that a restore cannot resolve | A source with a flat container and no registration (a misconfigured one) could never be mirrored, and the restore would 502 anyway |

**Choice:** (a).

**Rationale:** the plan's job is the artifacts and the documents a restore reads; the version list names the artifacts, and the registration is
filled because a restore reads it. The development agent would revisit it if sources are found whose registration lists versions that the
flat container does not.

**Applied in the spec:** the section "Mirror discovery" (The plan of an ID). Code: `MirrorPlan` in [mirror_plan.go](../../../internal/formats/nuget/mirror_plan.go).

### Q-NUGET-104 · The test upstream offers the catalog by a switch, and a runtime change is a page of its own

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Mode.Catalog` lists and serves the catalog, off by default; every runtime change is a commit on a new page; the search cap refuses a `skip` of the cap or more (chosen) | The stub as the criteria of nuget.md need it | Every existing run sees the service index it saw (the reference corpus is unchanged); a test tells the page a pass has read from the new one; "refuses `skip` above 2,000 for 2,500 hits" gives 2,000 rows with `take=1000` | A runtime commit never shares a page, unlike nuget.org's append rule |
| (b) The catalog always on | One index | Nothing to switch | Changes the service index of every test and the reference corpus; no stub without `Catalog/3.0.0` |
| (c) Runtime changes append to the last page | nuget.org's rule | Faithful | "A new page" in the criterion would depend on the page size |

**Choice:** (a).

**Rationale:** the criteria need both indexes and a new page after a change; the switch keeps every earlier test as it was. The development
agent would revisit the page rule if a test needs a page that grows.

**Applied in the spec:** [R-REPO-059](../repositories-and-proxy.md) (the NuGet stub); the stub's description is [e2e.md](../../developer/e2e.md#the-counting-nuget-test-upstream).

### Q-NUGET-105 · The test upstream's throttling is a switch of its own

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A `Throttle` beside `Mode`, with its own control endpoint, counter and file: the answer by `mode`, the schedule by `nth` and `count` or `for_ms`, a delay per response (chosen) | `POST /-/stub/throttle` | Self-contained, and the same shape can be built for the npm stub; setting it restarts the count, so "the n-th request" is relative to the test's start; `Mode` is replaced as a whole and would drop a throttle set before it | A second switch beside `Mode` |
| (b) Fields of `Mode` | One switch | One endpoint | Every `SetMode` would clear the throttle and the counter of the n-th request would have no anchor |
| (c) Per-path rules | Throttle by resource | Finer | No mirror criterion needs it; a rule engine in a stub |

**Choice:** (a).

**Rationale:** the throttling criteria (R-REPO-054, R-REPO-059) need the answer, the n-th request and a period, and a delay; nothing more. The
development agent would revisit it if a criterion needs to throttle one class of request only.

**Applied in the spec:** [R-REPO-059](../repositories-and-proxy.md) (throttling modes); [e2e.md](../../developer/e2e.md#the-counting-nuget-test-upstream).

### Q-NUGET-106 · One feed call reads at most 50 catalog pages and may return no name

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 50 pages a call, then the commit reached and the next page in the cursor, possibly with no name (chosen) | The engine stores progress every 50 pages; a failure, a rate limit or a pre-emption repeats at most 50 pages | A narrow scope on a catalog of about 10,000 pages is about 200 calls that each make progress, not one call that repeats everything; the index, read once per call, is spread over 50 pages; the engine's check for a stalled method asks for an unmoved cursor with no name, and the cursor has moved | A page of a catalog is read in a call even if no name of it is admitted |
| (b) One page a call | Finest progress | Least repeated work | The catalog index, of megabytes on nuget.org, would be read per page, or the next page must be known without it, and page addresses are "not intended to be predictable" |
| (c) The whole catalog in a call | The first version | Fewest calls | One failure repeats the whole pass; a day-long call with no progress stored |

**Choice:** (a). The catalog's index is read with at most 200,000 pages, a page with at most 5,000 items; past it the pass fails
and its message names the bound (Q-NUGET-66300).

**Rationale:** the bound rule forces a narrow scope on nuget.org, and then a call finds few names in many pages; the progress, not the names, is what a call
must hand back. The development agent would revisit the 50 if the index of a real catalog is small enough to read per page, or the pages large enough that 50 of
them take longer than the engine's lease heartbeat tolerates.

**Applied in the spec:** the section "Mirror discovery" (Methods, `feed`). Code: `maxCatalogPagesPerCall` in [mirror_feed.go](../../../internal/formats/nuget/mirror_feed.go).

### Q-NUGET-107 · A plan reads at most 32,768 versions of an ID, before it builds them

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The entries of the version list are decoded one at a time and a list of more than `MaxLeaves` (32,768) fails the plan (chosen) | The leaf limit of Q-NUGET-83 | Allocation is bounded by the limit whatever the document holds; the same number as the registration's, so what a client can render, a mirror can plan | An ID with more versions than that is not mirrored, as it is not served from a registration |
| (b) Decode the list whole, cut it afterwards | What a client's request did until 2026-12-23 | One reader | A document of 32 MiB holds millions of entries, and `maxVersionsPerPackage` applies after they are built |
| (c) Truncate to the newest 32,768 | Plan a part | The package is mirrored in part | A silent gap; the order to cut by needs every entry parsed |

**Choice:** (a). `VersionListBounded` is the one reader of an upstream's version list: the fill, a client's request and a merge read it within the same
number (SR-049), so a list of more versions is refused there too, with 502 `nuget_invalid_upstream_document`.

**Rationale:** what a registration cannot render, a list does not name. The development agent would
revisit the number if a real ID is found with more versions than a registration can list.

**Applied in the spec:** the section "Mirror discovery" (The plan of an ID). Code: `VersionListBounded` in [remote/versionlist.go](../../../internal/formats/nuget/remote/versionlist.go).

### Q-NUGET-108 · A discovery body is requested and inflated within 32 MiB

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A constant of the format, 32 MiB, named in every `Upstream.Get` and used to inflate the body (chosen) | `maxDiscoveryBytes` equals the engine's bound for a discovery document (Q-REPO-152) | The format may not import `internal/proxy` (archtest), and a bound it names itself does not move with the engine's default; a gzip body that the transport did not decode stops at the same number | Two places hold 32 MiB; a comment names the engine's constant |
| (b) Pass 0 and inflate within the stored-document bound | The first version | One constant | A body that starts with the gzip magic is inflated to 128 MiB whatever the request's coding said |
| (c) A bound read from the `Upstream` | Engine owns it | One place | The contract has no such member; a change to a frozen contract (ADR-152) for one number |

**Choice:** (a).

**Rationale:** the bound has to hold in the format, where the body is inflated, and the format can neither import the engine nor ask it. The development agent would
revisit it by adding the bound to `discover.Upstream` if a second format needs the same number.

**Applied in the spec:** the section "Mirror discovery" (Bodies). Code: `maxDiscoveryBytes` in [mirror.go](../../../internal/formats/nuget/mirror.go).

### Q-NUGET-109 · A plan reads the registration within one budget

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One `remote.Budget` of 32 MiB inflated and 32,768 leaves over the index and every page (chosen) | As the rendering of a client has (Q-NUGET-83) | The sizes map cannot hold more than 32,768 leaves, not 512 pages of 32,768 each; a plan is refused where a client's rendering would be | A registration over the bound fails the plan, and its sizes are not known |
| (b) Each document within its own limits | The first version | Nothing new | 512 pages times 32,768 leaves into one map |
| (c) Skip the sizes of an oversize registration | Plan without sizes | The plan stands | A hostile upstream decides that a package has no size, which the byte bound of R-REPO-052 counts on |

**Choice:** (a).

**Rationale:** the budget exists to hold a whole registration to one bound, and the plan reads the same documents. The development agent would revisit the 32 MiB if a registration
of a real ID inflates to more.

**Applied in the spec:** the section "Mirror discovery" (The plan of an ID). Code: `announcedSizes` in [mirror_plan.go](../../../internal/formats/nuget/mirror_plan.go).

### Q-NUGET-110 · A feed page without a name is a page, and its cursor is the progress

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A call that read pages and found no admitted name returns `Done: false`, no name and the moved cursor (chosen) | `internal/mirror/discovery.go` fails a page without names only when its cursor equals the one it was asked with | The progress is stored with the page (`AddNames` with `SetProgress`); the cursor moves with every page read, because the commit reached or the next page address changes | The engine stores a page of no names |
| (b) Keep reading until a name is found | The first version | Fewer pages stored | The unbounded call of the finding this decision closes |

**Choice:** (a).

**Rationale:** checked in the engine: `pageStep` compares the returned cursor with the one it sent and stalls only on equality. The development agent would revisit it if the engine
adds a limit on consecutive empty pages.

**Applied in the spec:** the section "Mirror discovery" (Methods, `feed`).

### Q-NUGET-111 · The fixture of the NuGet drain load: repositories, restore project and pushed archives

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `TestNuGetHA` ([Q-NUGET-73](#q-nuget-73--the-nuget-part-of-the-drain-test-moves-to-phase-7-with-the-other-long-legs)) needs the
NuGet rows of R-HA-059's table: four `dotnet restore --no-cache --force` loops of a project of about 60 packages through `nuget-all`
(remote and local members), and a `dotnet nuget push` of a new version to `nuget-local` every 10 s for the whole run (eight minutes and
more, every acknowledged version installed afterwards). The load is shared with the npm part
([Q-HA-100](../ha-and-helm.md#q-ha-100--the-nuget-part-of-r-ha-059s-load-and-how-it-runs-beside-npms)).

| Question | Options | Choice |
|---|---|---|
| The repositories | (a) three of their own, created once and left in place: `nuget-ha-local`, `nuget-ha-remote` over the counting test upstream, `nuget-ha-all` (members both, deployment target the local one); (b) the repositories of one test of the NuGet suite (`upstreamRepos`), which that test deletes at its end | (a). The load runs across three scenarios and the fixture is built once per process; package IDs carry the run (`E2e.NugetHa<run>`), so a rerun on the same cluster meets no stored version |
| The restore project | (a) one corpus package, the first generated one in corpus order whose dependency closure and the three local packages reach 60 (`Contoso.Text.Hosting`: 58 and 3, 61 packages), referenced at `1.0.0`; one restore through `nuget-all` fills Quader's cache before the loops start; (b) the roots of E3.2's reference solution (the stride of `ReferenceRoots`, about 120 packages) | (a). R-HA-059 says 60, and the corpus chains its packages, so a stride over several roots overshoots (the last generated package alone reaches a closure of 174) |
| The pushed archives | (a) built before the loop by the generator of the test upstream (`nugetstub.Nupkg`: a valid archive with a nuspec and one placeholder file), one per version, handed to the pod as one tar on standard input; (b) `dotnet pack` in the loop; (c) one archive pushed again | (a). `dotnet pack` builds a project, which costs seconds of CPU per push and lengthens the loop's period beyond the 10 s; (c) is a replay (R-NUGET-012), not a publish. The hash of each archive is known to the test, which compares it with the `.nupkg.sha512` the client writes into the packages folder when it installs the version afterwards (`PackageDownload` with the exact version) |

**Choice:** (a) in each row: three repositories of the load's own, one corpus package whose closure with the three local packages reaches 61 packages, and archives built before the loop by the test upstream's generator.

**Rationale:** the fixture is the table's, built from what the NuGet suite already has (the counting upstream's corpus, its package
generator, the virtual repository's deployment target). The development agent revisits the generator if Quader starts to validate more of
an archive than its manifest on push (a placeholder file under `lib/` would then not do).

**Applied in the spec:** none. [../../developer/e2e.md](../../developer/e2e.md#drain-and-failover-under-nuget-load),
[test/e2e/nuget_load_test.go](../../../test/e2e/nuget_load_test.go).

### Q-NUGET-112 · Two replayed additions of one version that name different bytes leave its number refusing every package

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Amended on
2026-12-22** (package JOURNAL-NUGET): the rule holds for a number whose version the restored database does not hold, live or in the trash
can. A version it holds follows the platform's journal, which works by the order of its entries
([Q-NUGET-259](#q-nuget-259--nugets-files-follow-the-platforms-journal-and-its-own-events-decide-only-numbers-without-a-file)). The reason
for this rule is unchanged: where nothing in the database tells the genuine entry apart, a rule over the order would let a forged earlier
entry take the number. For a version the database holds, the database itself says which bytes the number has, so no order can change them.

Context: F-75. The replay of R-NUGET-033 applies the entries in the order of R-HA-054 (by `at`, then by ID). It reserved a lost number
for the SHA-512 of the first `package.published` entry of the version it read, and reported every later entry of that version
`already in effect` because the tombstone then existed, whatever bytes it named (then `published` in
[journal_replay.go](../../../internal/formatdata/nuget/journal_replay.go)). The `at` of a journal object is the writer's claim: the
objects carry no MAC and no signature, and the reader checks their shape, their key and the day the key names
([reader.go](../../../internal/journal/replay/reader.go)). Whoever holds the runtime S3 credential could therefore write an entry for a
version the journal holds, with an earlier time after the restore point and the SHA-512 of a package of their own; after a restore the
number was reserved for those bytes, and a holder of `deploy` and the ownership of the ID could push them under a number that held other
bytes. In the old installation one number never holds two packages (a stored version refuses other bytes, a `reserved` tombstone admits
only its own, Q-NUGET-6), so two SHA-512s for one number come from an entry somebody else wrote, or from a number that a restore without
the journal let take other bytes (H-50). Nothing in the restored database tells the genuine entry apart: the version is absent from it,
or the entry would be `already in effect`, and the blob store that might still hold either package is writable with the credential that
forges the entry. F-72 and F-74 met the same dependence on order and removed it: a replayed block raises its finding to the stronger facts
of every copy, in whichever order the copies come ([Q-VULN-131](../vulnerability-scanning.md#q-vuln-131--a-replayed-block-names-its-repository-and-package-version-creates-the-finding-the-restored-database-lacks-and-leaves-the-shape-both-download-gates-read)),
and a replayed claim that would take names from another repository disables its own repository instead
([Q-REPO-250](../repositories-and-proxy.md#q-repo-250--every-claims-change-carries-a-journal-entry-and-a-replayed-manual-claim-that-overlaps-another-repositorys-claim-disables-its-repository)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The first entry wins (as built) | The earliest addition reserves the number; later ones are `already in effect` | No change | An entry with an earlier time takes the number for its bytes (F-75) |
| (b) Keep every journaled SHA-512 reserved: the number admits any of them | The reservation holds a set of digests | The genuine package can still come back byte-identically | The forger's package is admitted too, which is the substitution F-75 is about; a set of digests per number is a schema change |
| (c) Keep every journaled SHA-512 refused: two digests leave the number refusing every package (chosen) | An addition that meets a `reserved` tombstone for other bytes turns it into `removed`; the replay warns with both digests | The end state is a function of the set of entries, not of their order, the rule of Q-VULN-131; no package one entry names can take a number another entry gives to other bytes; a forged entry gains nothing that a forged `package.deleted` does not already do (it turns a reservation into a removal); no schema change, the statement that turns a reservation into a removal exists | A genuine package whose number a forged entry also names cannot come back under it, not even byte-identically; the push answers `nuget_version_deleted` for a number that was disputed, not deleted |
| (d) As (c), with a tombstone kind of its own (`disputed`) and its own push code | A third kind beside `removed` and `reserved` | The push answer names the dispute | A CHECK, an error code, and a case in every reader of tombstones (push, delete, replay, serve check) for a state that refuses exactly what `removed` refuses; the administrator who restored reads the warning already |
| (e) Prefer the entry that matches the restored database | Keep the digest a row of the restored database confirms | The genuine package stays restorable | No such row exists: the version is absent from the restored database (a present version is `already in effect`), and the blob store is writable with the credential that forges the entry |
| (f) Authenticate journal entries with a key the runtime S3 credential does not give | The reader replays only what it verifies | Closes forged entries for every handler at once | A change of the journal format for every event and handler (R-HA-054, [backup-and-restore.md](../backup-and-restore.md#h-553--a-journal-object-can-be-overwritten-with-the-runtime-credential) H-553), not a NuGet decision; every replica that ships entries holds the key and the credential together, so a compromised replica still forges |
| (g) As (c), and a command with which an administrator gives a disputed number to the digest they confirm | `quader admin nuget …` removes the tombstone or narrows it to one digest | A disputed number can be recovered | An operation that removes a tombstone, which R-NUGET-006 keeps out of every API, UI and command, with an authorization question of its own; it widens, so a forged confirmation is the risk it would have to answer |

**Choice:** (c). The rows of the replay table for an addition (R-NUGET-033):

1. A version the restored database holds live: nothing, `already in effect` for its bytes and `subject unknown` for others.
2. Absent, without a tombstone: a `reserved` tombstone with the entry's SHA-512 (`applied`, unchanged).
3. Absent, with a `reserved` tombstone for the entry's SHA-512: `already in effect` (unchanged).
4. Absent, with a `reserved` tombstone for other bytes: the tombstone becomes `removed` with the replay's time and the system principal
   of the restore, its SHA-512 left as it was (`applied`). The result carries a warning that names the tombstone's and the entry's
   SHA-512 in hexadecimal and says that the number now refuses every package (a removal that names other bytes than the reservation
   carries it too). The warning is printed on a line of its own and joins the
   summary's warnings, the list of journal objects somebody else wrote; it holds no text of the entry other than the digest, which the
   entry check admits only as 128 hexadecimal digits, so it cannot forge a line of the output. Whether the reservation came from the
   restored database (an earlier restore's replay) or from an entry of this replay makes no difference.
5. With a `removed` tombstone, whose version the trash can may hold: `already in effect`, whatever bytes the entry names (unchanged).

The removals keep their rows: a `reserved` tombstone becomes `removed` whatever digest the removal names, and an absent version without
a tombstone gets a `removed` one. A removal that turns a reservation for other bytes into a removal carries the same warning as the
addition of row 4. Which entry is reported depends on the order, because the warning belongs to the entry that meets the reservation:
an addition that arrives after the number is `removed` (an addition, its removal, then a second addition for other bytes) is `already in
effect` and silent, while the second addition first is reported. The end state does not depend on it; the report does. A number's end state is then the same in every order of its entries: free without entries, `reserved`
for one SHA-512 when every addition names it and no removal names the number, `removed` otherwise. Only the SHA-512 a `removed` tombstone
records can differ by order, and a `removed` tombstone refuses every package whatever it records. A second pass reports every entry
`already in effect` and prints no warning. The 0-rows case of the statement that turns a reservation into a removal (a concurrent writer
changed the tombstone between the read and the update) is reported `already in effect` without the warning; the `restore_in_progress`
marker of the restore rules a concurrent writer out during the restore, and the rule of Q-HA-161, which refuses the post-restore Job while
replicas run, does after it; a manual `quader admin post-restore` while replicas serve is the exception.

**Amended:** since 2026-12-23 only a signed entry is replayed ([Q-HA-588](../ha-and-helm.md#q-ha-588--an-object-of-the-revocation-journal-is-the-signed-text-of-its-entry)), option (f) of this decision for every format. An overwritten object can
no longer reserve a number for its writer's bytes; the entry it replaced is lost where the replay reads no object versions
([H-553](../backup-and-restore.md#h-553--a-journal-object-can-be-overwritten-with-the-runtime-credential)), and the number is then free (H-50). The rule
of this decision stays for two signed entries that disagree.

**Rationale:**
- The reservation exists so that one number keeps one content across a restore (Q-NUGET-10). When the entries disagree, the restore
  cannot know which content clients hold, and admitting either breaks the promise for the clients that hold the other; refusing both
  keeps it for everybody at the cost of the number.
- The order of the entries is the writer's choice, so no rule that depends on it can tell the forger from the genuine publisher; a rule
  over the set cannot be steered by a time. That is the conclusion of Q-VULN-131 for blocks, applied to version numbers.
- The cost is a denial, and the same one a forged `package.deleted` can already cause: whoever can write one entry can write the other.
  A refused number costs a version bump, never data, and nothing is deleted.
- (d) would only change the words of the 409. Both answers tell the publisher to take a new version number, and the administrator who
  restored reads the dispute in the replay output.
- The development agent would revisit this when the trash can (P1) or a reviewed release of a tombstone the replay
  wrote gives an administrator a reversible way to give a disputed number to the package they confirm.

**Applied in the spec:** R-NUGET-033 (the replay table, the paragraph on the order, the acceptance criterion through the replayer, and the
fourth case of H-50), the Security notes; [ha-and-helm.md](../ha-and-helm.md) R-HA-054 (the table row and "Handlers check a
signed entry all the same"); [nuget-publish.md](../../security/nuget-publish.md) (the `reserved` tombstone; H-581 is closed and removed),
[backup-and-restore.md](../../security/backup-and-restore.md) (the format handlers, the table of what a wrong entry can do) and the gap
index of [docs/security/README.md](../../security/README.md). Code: `numberStep` in
[journal_replay.go](../../../internal/formatdata/nuget/journal_replay.go); tests
`TestR_NUGET_033_TheEndStateOfANumberDoesNotDependOnTheOrderOfItsEntries` in
[journal_replay_test.go](../../../internal/formatdata/nuget/journal_replay_test.go) and
`TestR_NUGET_033_APostRestoreShowsEveryVersionAsTheSourceDid` in
[post_restore_test.go](../../../test/integration/nuget/post_restore_test.go).

### Q-NUGET-113 · The NuGet routes are decided on the canonical path of the document or file they serve or write

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-013 named `lower_id` and the canonical path as the coordinate of every document and file, and the
handlers passed the ID alone, so a grant's path patterns did not apply to the protocol (F-82,
[authorization.md](../authorization.md) Q-AUTHZ-250). The three registration documents of an ID (index, page, leaf, in
every hive) share one canonical path, the cache entry `{lower_id}/.registration/index.json` (`CanonicalPath`,
R-NUGET-015); a push, a delete, a relist and a symbol push have no canonical path in their request.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The canonical path of `CanonicalPath` for every read; the version's `.nupkg` for a push, an unlist, a delete and a relist; the `.snupkg` for a symbol push (chosen) | One rule with the remote cache and `/files/`: the version list `{lower_id}/index.json`, every registration document `{lower_id}/.registration/index.json`, a file its own path | A pattern on the ID's folder (`acme.core/**`) covers every document and file of the ID, and a pattern on a version folder (`acme.core/1.0.0/**`) every file and write of that version | The registration documents of an ID are one coordinate: a pattern cannot admit the leaf of one version and not the index |
| (b) A path per registration document (`{lower_id}/.registration/{hive}/…`) | A coordinate per hive, page and leaf | Finer patterns | Paths no item and no cache entry has, so `/files/` and the protocol would decide different coordinates for the same content; every version is listed in the index anyway |

**Choice:** (a). `docSpec.path` and `remoteSpec.path` carry the document's path, `serveFile`, `remoteFile` and
`virtualFile` the file's, `serveVirtual` the document's; the push, the symbol push, the delete and the relist name the
version's `.nupkg` or `.snupkg` in the target of `Authorize`, `CheckOwnership` and `Claim`. A delete removes the version's
files below `{lower_id}/{version}/`; it was decided on its `.nupkg` alone (H-586) until Q-NUGET-121 decided every file.

**Rationale:** the path a pattern is matched against must be one the content has; the cache layout already says where
each document lives. The development agent would revisit (b) if registration documents become items of their own.

**Applied in the spec:** R-NUGET-005 step 5, R-NUGET-013 (the coordinate table and acceptance),
[authorization.md](../authorization.md) R-AUTHZ-007 (the NuGet rows). Tests:
`TestR_AUTHZ_005_PathPatternsDecideTheNuGetProtocolOnCanonicalPaths`
([path_patterns_test.go](../../../test/integration/nuget/path_patterns_test.go)), the NuGet run of kit check 13.

### Q-NUGET-120 · A NuGet document lists only the versions the caller may read

Status: **Superseded by [authorization.md](../authorization.md) Q-AUTHZ-255** (owner, 2026-11-29): no grant hides a version of an ID the caller may read; the documents are filtered by the endpoint's exposure view alone, and the `.nuspec`, the embedded files, an unlist, a delete and a relist decide no caller's version view. The text below is the record.

Context: finding F-83 ([authorization.md](../authorization.md) Q-AUTHZ-255). With `paths.exclude: ["acme.secret/2.0.0/**"]`
the `.nupkg` and the `.nuspec` of 2.0.0 answered 404 while the version list listed 2.0.0, the registration index carried its
description, its leaf answered 200 and the search found it by the words of that description (`q=TOPSECRET`).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Filter the local version list and the registration documents with the endpoint's view and the caller's versions, and decide the search per version (chosen) | `serveDocument` joins `formats.CallerVersions` to the exposure filter (`keep`); a document filtered for the caller goes the way of Q-NUGET-87: its validator follows the filtered bytes, its rendition key carries the hidden fingerprint, a rendering of rows read at another revision is served and not kept; the search's per-row decision (`ReadScope.MayRead`) decides the version's `.nupkg`; a `.nuspec` of a hidden version, an unlist, a delete and a relist of one answer as for a missing version, the writes decided in their transaction after the ownership claim and before the version is looked up | The documents, the search and the files agree; the validator does not move with hidden versions | Such a caller's document costs the version list of the revision (cached per replica) |
| (b) Hide the ID when any version is hidden | All or nothing | No filter | The caller loses what it may read |

**Choice:** (a). An ID whose every version is hidden answers like a missing one. Remote and virtual documents are filtered by
the endpoint only (H-655 in [permissions.md](../../security/permissions.md)).

**Rationale:** a registration leaf and a search result are copies of the `.nuspec` the version's `.nupkg` carries. The
development agent would revisit the remote and virtual classes with npm's (Q-NPM-82).

**Applied in the spec:** R-NUGET-013. Code: [documents.go](../../../internal/formats/nuget/documents.go) (`serveDocument`,
`serveFiltered`, `callerKeep`), [handlers_flat.go](../../../internal/formats/nuget/handlers_flat.go),
[handlers_registration.go](../../../internal/formats/nuget/handlers_registration.go), [handlers_delete.go](../../../internal/formats/nuget/handlers_delete.go)
(`hiddenFromCaller`), [match.go](../../../internal/formats/nuget/match.go) (`VersionPath`). Tests:
`TestR_AUTHZ_005_AVersionPathPatternHidesTheVersionFromNuGetDocuments`
(`version_paths_test.go`, removed with Q-AUTHZ-255), the NuGet run of kit check 13.

### Q-NUGET-121 · A push and a delete are decided on every file they write or remove

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: H-586 ([authorization.md](../authorization.md) Q-AUTHZ-256). A push was decided on the `.nupkg` and stored the
generated `.nuspec`; a delete in mode delete was decided on the `.nupkg` and removed the `.nuspec` and the `.snupkg` too.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A push also decides the `.nuspec`'s path; a hard delete the `.nuspec`'s and the `.snupkg`'s, whether or not they are stored (chosen) | `Authorize` for each before anything is stored or the transaction opens | `/files/` and the protocol refuse the same change; the refusal tells nothing about a symbol package the caller may not read | A grant that excludes `**/*.snupkg` from `delete` refuses every hard delete |
| (b) Decide the files that exist | A listing of `{lower_id}/{version}/` | Fewer refusals | An existence oracle for the files the caller may not read |

**Choice:** (a). The files of the folder the delete does not name - embedded files (R-NUGET-024) and symbol files below
`.symbols/`, which no local route stores yet - are decided by the host as the folder is removed, against what is stored
([authorization.md](../authorization.md) Q-AUTHZ-257).

**Rationale:** as Q-NPM-83. The development agent would revisit (b) with npm's.

**Applied in the spec:** R-NUGET-013, [authorization.md](../authorization.md) R-AUTHZ-007. Code:
[handlers_publish.go](../../../internal/formats/nuget/handlers_publish.go), [handlers_delete.go](../../../internal/formats/nuget/handlers_delete.go).
Tests: the delete refused whole on the .nuspec, a stored and an absent symbol package in the unit test `TestR_NUGET_013_ADeleteThatWouldRemoveAFileTheCallerMayNotDeleteIsRefusedWhole` ([handlers_symbols_test.go](../../../internal/formats/nuget/handlers_symbols_test.go)).

### Q-NUGET-122 · A repository that is not public challenges, and the README route is a wiki route

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-192](../../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The level decides the challenge; `…/readme` is declared `Wiki: true` (chosen) | R-NUGET-012, R-NUGET-024 | A NuGet client authenticates on every repository that is not `public` without a switch of its own; the README follows the wiki level like npm's | A `public` NuGet repository cannot attribute reads |
| (b) Keep a forced challenge on public repositories | `requireAuthentication` | Attribution on public feeds | A public feed that answers 401 is not public; the second mechanism of Q-AUTHZ-263 |
| (c) The README route answers 404 to the anonymous subject | No challenge for a hidden README | Visual Studio shows no credential prompt for a README | Breaks the rule of R-AUTHZ-016 that a request without a credential is challenged, so a client with credentials never gets the README |

**Choice:** (a).

**Rationale:** the levels say who reads; a challenge is how a client is asked to show who it is, and it follows from the level
(R-AUTHZ-016). The README is the format's only wiki content. The development agent would revisit (c) if the Visual Studio prompt
on a public feed with an internal wiki turns out to bother users, which needs the client observed first.

**Applied in the spec:** R-NUGET-012, R-NUGET-024, Security notes; [authorization.md](../authorization.md) R-AUTHZ-034.

### Q-NUGET-123 · The README has a route of its own, a Metadata route declared `Wiki`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `nuget.flatcontainer.readme` is its own route; `icon` and `license` stay with `nuget.flatcontainer.embedded` (chosen) | The flag `Wiki` is per route, so the README can be refused before its handler runs | The dispatcher's coarse check answers a caller without any read of the wiki before the handler runs; the kit's check 15 judges the route | The README is a Metadata route and not a Download route like the icon |
| (b) One route for the three files, the handler asks the wiki check for `readme` | One route | No new name | A handler is the only guard, which is what check 15 exists to avoid |

**Choice:** (a). The canonical path `.embedded/readme` classifies as metadata. The coarse check names no package, so the handler asks the
wiki as well, and check 15 holds it to that
([Q-AUTHZ-473](../authorization.md#q-authz-473--a-wiki-route-decides-the-wiki-of-the-package-it-serves-and-the-kit-serves-it-to-a-caller-without-the-wiki)).

**Rationale:** Q-NUGET-122 decided that the README route is a wiki route; the route table is where that is declared.

**Applied in the spec:** R-NUGET-024.

### Q-NUGET-124 · The registration leaf, the .nuspec and a HEAD of the package are probes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. That a request
naming exactly one version without fetching it starts its download is the owner's (2026-11-19, W-25,
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-065).

Context: of NuGet's requests the registration leaf of a version and the `.nuspec` name one version and fetch none of the `.nupkg`; a
`HEAD` of the `.nupkg` names it and fetches nothing. `dotnet restore` reads the flat container's version list and the registration
index, which name every version, and then fetches the `.nupkg` itself.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The registration leaf (`GET` and `HEAD`), the `.nuspec` (`GET` and `HEAD`) and a `HEAD` of the `.nupkg`; the content is the `.nupkg` (chosen) | The owner's rule applied to NuGet's requests | A tool that reads a version's `.nuspec` before it installs finds the package stored | The rule fires seldom: a restore is no probe |
| (b) Also the icon and the license of a version | More probes | — | They are files of the package; a client that reads them reads the package next anyway |

**Choice:** (a). **Applied in the spec:** R-REPO-065. Code: `remoteFile`, `remoteRegistration` and `probeVersion` in
[handlers_remote.go](../../../internal/formats/nuget/handlers_remote.go). Through a virtual repository the leaf, cut from the merged
registration, the `.nuspec` and a `HEAD` of the `.nupkg` are the probes of the member that serves the `.nupkg` ([repositories-and-proxy.md](../repositories-and-proxy.md#q-repo-367--a-probe-through-a-virtual-repository-starts-the-download-at-the-member-that-serves-it)
Q-REPO-367, H-1019): `virtualRegistration` and `virtualFile` in [handlers_virtual.go](../../../internal/formats/nuget/handlers_virtual.go).
The v2 feed's download address is the same `.nupkg` (R-NUGET-044): its `HEAD` is a probe too. Tests:
`TestR_REPO_065_WhatAProbeOfNuGetIs`, `TestR_REPO_065_WhatAProbeOfNuGetIsThroughAVirtualRepository` in
[probe_test.go](../../../internal/formats/nuget/probe_test.go).

### Q-NUGET-135 · An embedded file is read out of the stored package when a client asks for it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-024 extracted the icon, the license file and the README into generated items at ingestion, with a reindex for older
packages, and its route answered 501. The package view already reads the README out of the stored `.nupkg` at request time with
ranged reads (Q-NUGET-48). Clients probe the README of every package they show, so a version without one must cost no read of the
object store.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read the file out of the stored `.nupkg` per request through the one reader of a stored package (`nupkg.Open` in the data port), what the `.nuspec` names from `nuget_version.metadata`; no item (chosen) | One statement names the file or answers the 404; the end record, the central directory and the entry are three ranged reads | One reader for the view and the route; nothing to extract at a push, a cache fill, a copy or a restore, no reindex step, no item rows to keep in step with the package; a remote's cached package and a local one are read alike | Up to three ranged reads of the object store per served file (a `304` and a 404 cost none); a file outside the limits is known only when it is read, so its URL is emitted and answers 404 (H-1681, closed by Q-NUGET-194: the reading of the package checks the limits) |
| (b) Generated items written at ingestion and by the reindex, as R-NUGET-024 said | The route serves an item | Served like a `.nuspec`, with the item's validators | A second writer of package-derived bytes in the push and the fill transactions; a reindex for every package stored before; the items must follow every removal, trash and restore of the package |
| (c) A cache of extracted files per replica | (a) with the bytes kept in memory | Fewer object reads for a hot icon | A memory budget for package content beside the rendition cache, for files a client caches itself under the `ETag` |

**Choice:** (a). **Applied in the spec:** R-NUGET-024, R-NUGET-005's storage layout, R-NUGET-025 (no extraction), the push bound of the
security notes. Code: [handlers_embedded.go](../../../internal/formats/nuget/handlers_embedded.go),
[embedded.go](../../../internal/formatdata/nuget/embedded.go) (`EmbeddedNames`, `EmbeddedFile`, which the view's `readme` reads through),
[nuget_embedded.sql](../../../internal/meta/postgres/queries/nuget_embedded.sql). Tests: `TestR_NUGET_024_*` in
[embedded_test.go](../../../internal/formats/nuget/embedded_test.go), `TestR_NUGET_024_TheEmbeddedFilesThroughTheDataPort` in
[test/integration/nuget](../../../test/integration/nuget/embedded_test.go).

### Q-NUGET-136 · An embedded file is content of its package: the checks of its download decide, and its routes are Metadata routes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-024 does not say whether the malware gate, the vulnerability block and the signature gate apply to an embedded file.
[signatures.md](../signatures.md) Q-SIG-143 named NuGet's embedded files `GateNone`, as files Quader extracted into items of their own,
whose source package is gated. With Q-NUGET-135 there are no such items: the bytes served are the `.nupkg`'s. The icon and license route
was a `Download` route, which kit checks 16 and 17 hold to `Host.Serve`, a serve of a stored item, which an embedded file is not.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each read decides the checks of a download of the `.nupkg` (`ItemStore.Check`), and the three routes are `Metadata` routes (chosen) | A package the malware gate, the vulnerability block or the signature gate holds back shows none of its files, with the check's answer; the icon and the license are documents (usage-and-limits.md: Document), headers of a document | Nothing of a package a check holds back reaches a client; one call decides the three checks as for the package; R-NUGET-024 calls the icon and the license metadata | A package that waits for its malware verdict where only checked artifacts are served shows no icon until it is checked; Q-SIG-143's `GateNone` for embedded files no longer holds |
| (b) The files are `GateNone`, as Q-SIG-143 said | Served whatever the package's checks say | An icon of a package waiting for its verdict shows | Bytes of a package found infected or blocked are served under a route of the repository |
| (c) Keep the `Download` route and serve through `Host.Serve` | An item per file | Admission and pacing of the download limits | Needs the items Q-NUGET-135 does not write; an icon would count as a download of the package |

**Choice:** (a). The malware gate's own rule asks the gate on a `Download` route alone (R-MAL-013); `ItemStore.Check` asks it here as at
Ansible Galaxy's version document (Q-SIG-241), a read of the package's bytes at a document. **Applied in the spec:** R-NUGET-024;
[signatures.md](../signatures.md) Q-SIG-143 (revised for NuGet's embedded files); [usage-and-limits.md](../usage-and-limits.md) the NuGet
table. Code: `embeddedIn` in [handlers_embedded.go](../../../internal/formats/nuget/handlers_embedded.go), the route kind in
[routes.go](../../../internal/formats/nuget/routes.go), `classifyVersionFile` in [paths.go](../../../internal/formats/nuget/paths.go).
Test: `TestR_NUGET_024_AnEmbeddedFileOfAPackageACheckHoldsBackIsNotServed`.

### Q-NUGET-137 · A remote serves the embedded files of the packages its cache holds, and a virtual repository those of its first member that holds the package

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NUGET-024 had a remote proxy `icon` from the upstream's package content base and rewrite the upstream's `iconUrl` values to
the serving repository's flat container, and a virtual repository resolve the files like a `.nuspec`. nuget.org serves `icon` and `readme`
below its flat container; other feeds need not. A client probes the README of every package it shows, cached or not.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A remote reads the files out of the `.nupkg` its cache holds, a version it has not cached is a 404 and starts no fetch, the upstream's `iconUrl` stays; a virtual repository asks its members for the `.nupkg` in resolution order and answers with the first that holds it (chosen) | One read path for every class; a member's miss goes on, a check's refusal ends the walk (R-REPO-019) | No new upstream path, no cache entries of a new kind; the upstream's icon address answers for every version, cached or not | A remote shows no README of a package it has not cached (R-NUGET-024); a client reads icons of a remote from the upstream directly, which a client without a way to the upstream cannot |
| (b) Proxy `icon` (and `readme`) from the upstream's flat container and rewrite `iconUrl` | A new kind of remote path with its fill, its media types and its checks | Icons and READMEs of uncached packages | A fill of a new kind for what the package holds anyway; an upstream that serves no such path answers 404 for an address Quader wrote into the document; the checks of a file that is no artifact of its own |
| (c) Fetch the whole `.nupkg` on a miss | The file of every version | Complete | A package download per icon a client shows in a search result |

**Choice:** (a). The service index of every class lists the README template, so a remote's cached packages and a virtual repository's
show their README. **Applied in the spec:** R-NUGET-024, R-NUGET-015's rewriting table. Code: `virtualEmbedded` and `embeddedIn` in
[handlers_embedded.go](../../../internal/formats/nuget/handlers_embedded.go). Tests: `TestR_NUGET_024_ARemoteServes…`, `TestR_NUGET_024_AVirtualServes…` in
[embedded_test.go](../../../internal/formats/nuget/embedded_test.go).

### Q-NUGET-140 · The deprecation is a member of the version's metadata, in the catalog entry's shape

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The member `deprecation` of `nuget_version.metadata` (chosen) | No migration | The registration, the search and the view read the row they read anyway; a virtual repository's merge carries it in the entry's metadata; a remote's cached version takes the same member | The metadata is no longer only what the `.nuspec` says |
| (b) A table of its own | Clean separation | — | One more join in every document; a migration |

**Choice:** (a), as the plan of W-30 proposed. **Applied in the spec:** R-NUGET-036, R-NUGET-005 (the member).

### Q-NUGET-141 · A remote reads a cached version's deprecation from the registration it fills

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

Context: a remote's cached version is described by its `.nuspec` (origin `cache`); its deprecation lives in the upstream's registration,
which a restore never reads (it uses the flat container).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The fill of a registration index or page writes the member of the cached versions it inlines, in the fill's transaction (chosen) | The document's facts at the time it is stored | No request of its own; a later change of the upstream reaches the rows with the next fill; an older document changes nothing | A version that only a restore cached waits for a registration read ([Q-NUGET-170](#q-nuget-170--a-fill-of-a-package-queues-a-job-that-reads-its-registration-through-the-remote) closes it) |
| (b) A job per cached version that fetches its registration | Every cached version | — | One upstream request per version, for a fact most versions do not have |
| (c) Read the stored registration when a screen asks | Always current | — | A list reads a blob per package |

**Choice:** (a). **Revisit** when the owner finds a cached version that a client restored and is not marked.

### Q-NUGET-142 · Unlisted and deprecated are two states with two marks

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

Context: an unlisted version is hidden from search and Visual Studio's version list and still restored by its exact number (and by a
floating range); a deprecated version is found, restored and marked. nuget.org has both, and a version may be both.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Two members (`unlisted`, `deprecation`) and two marks, **Unlisted** and **Deprecated** (chosen) | As the protocol has them | A reader learns which: hidden, or not to be used | Two badges on a version that is both |
| (b) One mark | Fewer badges | — | It says a hidden version is not to be used, and a deprecated one is hidden; both false |

**Choice:** (a). **Applied in the spec:** R-NUGET-036, [api-and-ui.md](../api-and-ui.md) R-API-085.

### Q-NUGET-155 · The install forms of a kind of package are the server's, chosen by a kind the request names

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

Context: R-NUGET-037. A tool, a template and an MSBuild SDK are installed by other commands than a library; the server owns every snippet
(R-API-030), and the client setup knows the package and the version, not its type.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An install template names its kind (`SetupTemplate.Kind`); the request names the version's kind (`kind`), which the version's metadata and the list's summaries send (chosen) | The screen passes what the server told it | No read per request; a list's row knows the kind from its summary as an image's does | A caller can ask for another kind's forms (it learns commands, nothing of the package) |
| (b) The server reads the version's type for every request that names a version | Always the stored type | The request cannot be wrong | A read of the view for every client of every panel; a request without a version has none |
| (c) The screen picks the forms from all of them | — | — | The screen would own the snippets (R-API-030) |

**Choice:** (a), [ADR-293](../../decisions.md#adr-293--the-format-contract-gains-the-kind-of-an-install-template-and-the-reader-of-the-files-a-package-embeds-for-the-screens).
A kind no template names is a library, so an OCI artifact's kind passed by the same panel changes nothing. **Revisit** when a format's
forms depend on more than one fact of a version.

### Q-NUGET-156 · Paket, Cake, NUKE, a script and a file-based app are forms of the .NET CLI's tab, not clients of their own

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

Context: nuget.org shows eight tabs for a library; Quader's panel has a tab per client and **Set up client** at the row's end, which
opens the client's configuration (Q-UI-1240).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The three clients stay the tabs; each client's forms are a select **Form** in its tab; Paket, Cake and NUKE run beside the .NET SDK and are forms of its tab (chosen) | Three tabs at 390 px | The row and **Set up client** as for every format; one form shown, the others on demand | Paket's sources are not the .NET CLI's (H-2232) |
| (b) Paket and Cake as clients with tabs of their own | Five tabs | As nuget.org | Five tabs and **Set up client** do not fit 390 px; each needs a configure snippet Quader does not have |
| (c) The eight forms as tabs, the clients' sign-in under **Set up client** | nuget.org's tabs | As nuget.org | The tabs no longer name what **Set up client** configures; eight do not fit 1,440 px beside it |

**Choice:** (a) ([api-and-ui.md](../api-and-ui.md) Q-UI-1360). **Revisit** when a Paket user asks for its configuration.

### Q-NUGET-157 · The icon and the licence file on the screen come from two management operations under the read check

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

Context: R-NUGET-038. The flat container serves the icon and the licence (R-NUGET-024) to clients, on the role `packages` and with a
client's credential; the screens run on the role `api` with a session. An icon is untrusted content of an uploaded or fetched package.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `GET …/versions/{version}/icon` and `…/license` of the management API, read through an optional interface of the format (`ViewEmbedder`), the type decided from the bytes, `private, no-cache` (chosen) | The screen's own read, under the read check | Works on the role `api` (Q-ARCH-1070); the format reads, the core decides what is served | A second road to the same bytes |
| (b) The screen links the flat container | One road | — | A session is no credential of the package routes; a remote member's address would differ |
| (c) The upstream's `iconUrl` | — | Nothing to serve | A request from the reader's browser to a host a package names; refused by the brief |

**Choice:** (a), [ADR-293](../../decisions.md#adr-293--the-format-contract-gains-the-kind-of-an-install-template-and-the-reader-of-the-files-a-package-embeds-for-the-screens).
The bound and the reader are R-NUGET-024's (1 MiB, `nupkg.Open`). The checks of a download that R-NUGET-024 applies to the flat container
are not applied here, as for the README of the same page ([H-2230](../../security/nuget-package-facts.md#h-2230--the-icon-and-the-licence-file-on-the-screen-are-read-without-the-checks-of-a-download)).
**Revisit** with H-2230.

### Q-NUGET-158 · The file list is read from the central directory at ingestion, and by a job for a version stored before

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.
**Revised on 2026-12-09** ([Q-ARCH-341](../architecture.md#q-arch-341--code-shaped-only-by-the-compatibility-rules-is-cleaned-up-the-cluster-minimum-version-stays)):
pre-alpha keeps no data migration path ([CLAUDE.md](../../../CLAUDE.md)), so the job `nuget-contents` that read the file list of a version
stored before the reader is removed with its entry in the task `describe`, its statements and its test; such a version shows none of the
facts. The ingestion and a remote's fill read the list as before.

Context: R-NUGET-038, R-NUGET-039. The frameworks and what runs are facts of the archive's names; the ingestion opens the archive anyway.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The ingestion and a remote's fill keep what the names say as the member `contents` of the metadata; the job `nuget-contents`, queued by the task `describe`, reads it for a version stored before (chosen) | One read where the archive is open, one job per older version | No read when a page is shown; no migration (jsonb) | A version stored before shows none of the facts until its job ran |
| (b) Read the central directory when a page is shown | Always current | Nothing stored | Ranged reads of the object store for every view, on the role `api` |
| (c) A migration that reads every package | — | — | A migration that reads the object store; none of the kind exists |

**Choice:** (a). The member lists names, at most 20 a list; the job writes it once (`NOT metadata ? 'contents'`) and marks a package its
reader refuses today `unreadable`, so it is not selected again. **Revisit** if the facts need more than names.

### Q-NUGET-159 · What counts as build logic, an analyzer and a script

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

Context: R-NUGET-039. MSBuild imports only `<id>.props` and `<id>.targets` of `build/`, `buildTransitive/` and `buildMultiTargeting/`
(and of a framework folder of the first two) by itself; other files there run only when those import them.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The files that run by themselves: the imported `<id>` files, every `.dll` below `analyzers/`, `tools/init.ps1` and the install and uninstall scripts (chosen) | The entry points | True: a package without them runs nothing there | A file the entry points import is not named |
| (b) Every `.props`, `.targets`, `.dll` and `.ps1` of those folders | — | More names | Says that a package runs what nothing imports |

**Choice:** (a). **Revisit** when a package's runner is found that this misses.

### Q-NUGET-160 · Symbols are read from the version's files, and the page says that no debugger reads them yet

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

Context: R-NUGET-038. A `.snupkg` is linked to its version (R-NUGET-020), so it is among the version's files; the symbol server
(R-NUGET-021, P1) is not built and answers 501.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) **Symbols** with the file's name and the sentence that no debugger reads them from Quader yet, from the version's files (chosen) | True today | No server change; the file is downloadable from the tab Files | A debugger's address only comes with R-NUGET-021 |
| (b) "Symbols available" with the address `<feed>/symbols/` | nuget.org's promise | — | The address answers 501 today |

**Choice:** (a). **Revisit** when R-NUGET-021 ships: the fact then names the address of Visual Studio's symbol location.

Revisited on 2026-12-07, when R-NUGET-021 was built: the fact names the symbol server of the repository that holds the symbol package,
`<origin>/api/nuget/<projectKey>/<repoKey>/v3/symbols/`, the address taken from the file's content address and the page's origin;
without a repository in that address it names the file alone. Code: `symbols` of
[package-version-view.ts](../../../web/src/app/views/packages/package-version-view.ts).

### Q-NUGET-161 · An install command writes the ID in its declared casing

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

Context: R-NUGET-037; the plan's finding B.4 (3)-4: the header used the declared casing, the command the lower-case ID.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The API writes the package as the request spells it when that spelling differs from the normalized name only in the case of ASCII letters (chosen) | The screen sends the name it shows | One word for one thing on the page, as nuget.org; no read | A caller can choose the case (every NuGet client ignores it) |
| (b) The lower-case ID | As before | — | Differs from the heading above it |

**Choice:** (a), for every format: only NuGet's names differ from their normalized form in case. **Revisit** never; a format whose
clients compare names with case would need its names to normalize without folding.

### Q-NUGET-162 · A package is uploaded on the screen by the protocol push, with the token every format takes for it

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.

Context: R-NUGET-006. nuget.org has an "Upload Package" page; Quader's collection upload (R-ANS-061, Q-ANS-140) issued its token through
an operation of the Ansible format, and NuGet's push answers an empty `201`, so a dialog does not learn which version it stored.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One operation `…/upload-tokens` for every format whose packages are uploaded on the screen, the format naming its publish and symbol routes (`formats.ScreenPublisher`); the push's `201` names the version in `Quader-Package` and `Quader-Version` (chosen) | The collection upload's road, generalized | One token rule, one audit trail and one test for every format; the next format adds a method, not an operation; the dialog links the version without reading the package | The collection upload's operation is renamed |
| (b) `…/nuget/upload-tokens` beside `…/ansible/upload-tokens` | A copy | Nothing of Ansible changes | Two operations with one rule; a third with the next format |
| (c) The dialog reads the ID and the version out of the `.nupkg` itself | No header | — | The browser parses an untrusted archive; what it reads may differ from what the server stored |

**Choice:** (a), [ADR-293](../../decisions.md#adr-293--the-format-contract-gains-the-kind-of-an-install-template-and-the-reader-of-the-files-a-package-embeds-for-the-screens).
A `.snupkg` goes after its package with the same token; one refused after a stored package leaves the package published and says why. **Revisit**
when a format's upload needs more than its publish route (a task to follow, as Ansible's import has).

### Q-NUGET-163 · A row-level caller's count of a forwarded search is what the pages seen support

Status: **Decided by the development agent under the owner's rule of 2026-12-02** (decision queue #13, H-347 closed): a question whose
answer follows from the product's purpose or a rule the owner already gave is decided, not presented.

Context: R-NUGET-016, R-NUGET-018 step 6, R-NUGET-034. `totalHits` of a forwarded search was the upstream's less the page's removals. A
caller whose read is decided per package or version (a grant with package patterns, a token scope, an endpoint with exposure rules) learned
how many upstream matches it may not read, and with `take=0`, a `skip` past the upstream's results, or through a virtual repository a `skip`
at or beyond the merge window, the upstream's count with nothing subtracted: `q=packageid:<name>&take=0` told whether a guessed name
exists upstream. R-NUGET-034 promises that `totalHits` counts exposed packages only.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) For a row-level caller, the count the pages seen support; an unrestricted caller keeps the upstream's (chosen) | `skip` plus the results kept, plus one page more while the upstream reports more | No upstream count reaches a caller who may not read every package; NuGet clients page until a short page, so restores and browsing are unchanged | The count grows as the client pages; `take=0` and a `skip` past the end cost one more upstream page |
| (b) The upstream's count less the page's removals for everyone | As before | Exact for nuget.org | Tells a row-level caller what it may not read |
| (c) No count for a row-level caller (`totalHits` = results shown) | The page alone | Nothing leaks | A client stops after the first page |

**Choice:** (a), no new setting.

| Request of a row-level caller | Page asked of the upstream | `totalHits` |
|---|---|---|
| `skip`, `take` > 0, the page holds results | the request's | `skip` + kept + (`take` while the upstream reports more) |
| `take=0` | `skip`, the default take | the same, from that page; no results are shown |
| `skip` past the upstream's results | the last page before the upstream's end | the same, from that page; no results are shown |
| through a virtual repository | each remote member's window page, or one client page at `skip=0` when the members only count | the member's count, one client page ahead |

An unrestricted caller's count stays the upstream's less the page's removals, also with `take=0`.

### Q-NUGET-170 · A fill of a package queues a job that reads its registration through the remote

Status: **Decided by the development agent under the owner's rule of 2026-12-02** (decision queue #88, H-2161 closed): no wrong answers,
and every format follows one pattern.

Context: R-NUGET-036, Q-NUGET-141. `dotnet restore` reads the flat container only, so a version that only restores cached showed "not
deprecated" on Quader's screens while the upstream marks it deprecated, until Visual Studio, `dotnet list package` or a mirror pass read
its registration through the remote.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The fill of a `.nupkg` queues a job per repository and ID that reads the registration through the remote and writes the deprecation of every cached version (chosen) | npm's pattern (R-NPM-050): the fill queues, a job describes | The fill stays as fast as before; the stored copy answers while it is fresh, so most runs ask the upstream nothing; of a paged registration only the pages that hold a cached version are read | One registration read per ID after a fill, coalesced |
| (b) The fill reads the registration itself | In the request that cached the package | No job | An upstream request inside a client's restore, before its answer |
| (c) Keep Q-NUGET-141 alone | A registration read writes it | No request of its own | The screen says "not deprecated" while the upstream says deprecated |

**Choice:** (a), no new setting. The job reads with the background share of the remote (R-REPO-055) and writes through the data port in a
transaction of its own; a repository that is gone ends it, an upstream that fails makes it try again.

### Q-NUGET-171 · A cached package is read within the replica's archive limits

Status: **Decided by the development agent under the owner's rule of 2026-12-02** — a question whose answer follows from a rule he
gave is decided, not presented; here D7 (the declared values win) and D11 (a remote caches what a push accepts).

Context: R-NUGET-015. The fill hook met a cached package without its replica and read it within the defaults of `nuget.archive`, while a
push read within the configured values: an installation that raised `max_entries` or `max_uncompressed_bytes` could push a large package
and not restore it through a remote, and one that tightened a limit had its remote accept what a push refuses (H-336 of
[nuget-remote.md](../../security/nuget-remote.md), closed by this decision).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `RemoteContext` carries the format's data port of the replica, and the hook finds its replica by it (chosen) | `RemoteContext.Data`, set by the host as for the storage hooks; `replicaOfPort(rc.Data).archiveLimits()` | The storage hooks' way to a replica; nothing of NuGet's configuration enters the contract | Every remote adapter call carries the port, which only NuGet's hook reads today |
| (b) `RemoteContext` carries archive limits | A field of `untrusted.Limits` | Says exactly what is handed over | The core would have to read each format's section of the configuration; NuGet's `.nuspec` bound has no neutral field |
| (c) Keep the defaults | Nothing changes | None | The configured values do not hold for a remote (D7), and a remote refuses what a push accepts (D11) |

**Choice:** (a), an addition to the frozen contract that keeps `ContractVersion`
([ADR-326](../../decisions.md#adr-326--a-remote-adapter-call-carries-the-replicas-data-port)). No setting is added. Of the other formats
whose fill hook reads an archive, none reads it within configurable limits: Ansible and Debian read pushes and fills within the format's
fixed bounds, OCI a manifest within `MaxDocumentBytes`; the gap was NuGet's alone.
**Applied in the spec:** R-NUGET-015. Code: `InspectFill` of [remote_fill.go](../../../internal/formats/nuget/remote_fill.go),
`context` and `remoteContext` of [remote.go](../../../internal/formathost/remote.go).

### Q-NUGET-172 · Autocomplete reads the ID alone and ranks exact, prefix, token prefix, substring

Status: **Decided by the development agent under the owner's rule of 2026-12-06** (the best possible search: a piece inside a word is
found, results ranked by how well they match) — a question whose answer follows from a rule he gave is decided, not presented.

Context: R-NUGET-011 named an ID that starts with `q` or has an ID token starting with `q`, ordered by downloads. The owner's rule asks
every search to find a piece inside a word and to rank exact, prefix, word start, substring, similarity. Downloads are 0 until R-STOR-015
counts them (R-NUGET-010). `pg_trgm` is required since that decision and not yet in the database.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The search's statements with a field `name` of autocomplete's own: a word matches the ID that contains it or has an ID token starting with it; rank equal, prefix, token prefix, substring, then `lower_id` (chosen) | One road for search and autocomplete | The owner's order; `q=tonsoft` completes `Newtonsoft.Json`; the read scope, the patterns, the delivery rules, the exposure and the virtual merge are the search's and need no second test; the scan of a row-level caller is the search's | Three statements grow by one `CASE` arm each |
| (b) The spec as written: prefix and token prefix only, by downloads | nuget.org's behaviour | Fewer matches to rank | Below the owner's rule; the order would be `lower_id` alone while downloads are 0 |
| (c) A statement of its own over `lower_id` | Separate SQL | Simpler statement | Every rule of who sees what written twice |

**Choice:** (a). `q`'s words are split at white space and folded like an ID; the query syntax of R-NUGET-010 is not read, and the field
`name` is not one of its fields, so a user's search never reaches it. A typo is found by the rung below the substring
([Q-NUGET-180](#q-nuget-180--a-word-of-an-id-like-the-text-is-the-last-rung-of-autocomplete-and-of-the-search)). **Applied in the spec:** R-NUGET-011. Code:
[autocomplete.go](../../../internal/formats/nuget/search/autocomplete.go), the field `name` of
[nuget_search.sql](../../../internal/meta/postgres/queries/nuget_search.sql), [handlers_autocomplete.go](../../../internal/formats/nuget/handlers_autocomplete.go).

### Q-NUGET-173 · The id form is a search for that one ID

Status: **Decided by the development agent** on 2026-12-07 — selected from the options below; it stands until the owner objects.

Context: R-NUGET-011. The id form lists the versions of one ID; R-NUGET-034 decides per version what a caller may read, and a virtual
repository unites its members' versions.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A search with the term `packageid:<id>` and a page of one package; the hit's listed versions are the answer (chosen) | The search's road | The caller's read per version, the exposure, the delivery rules and the virtual union of versions (R-NUGET-018 step 4) as the search decides them; a remote member forwards it like a search | The answer is read through a search hit |
| (b) The flat container's version list | `FlatIndex` | Cached | Lists unlisted versions, which autocomplete must not; a remote's list would cost a metadata fetch where the protocol forwards |

**Choice:** (a). An `id` that cannot be an ID answers an empty list without a read. Through a virtual repository a remote member's version
outside the endpoint's view is dropped alone, since the answer shows no package-level field of the latest version. **Applied in the
spec:** R-NUGET-011.

### Q-NUGET-174 · A forwarded completion is filtered by the rules of the forwarded search

Status: **Decided by the development agent** on 2026-12-07 — selected from the options below; it stands until the owner objects.

Context: R-NUGET-011, R-NUGET-016. An upstream's autocomplete answers with bare strings: IDs without versions for the q form, versions
for the id form. The forwarded search decides each result by its versions (Q-NUGET-74, Q-NUGET-78), which an ID completion does not carry.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An ID is kept when it is an ID a client requests, the remote's patterns admit it, its delivery rules do not refuse it whole, no claim or pin rule keeps it away, and the caller may read the package (`MayRead` without a version); the counts are the search's (Q-NUGET-163). The id form's versions go through the forwarded search's filter as one result, then the request's pre-release and SemVer 2.0.0 filters again (chosen) | The search's rules on what the answer holds | Nothing a search would remove is completed; the match rests on the ID alone, so no hidden version's text decides it | A caller who may read the package but none of its versions upstream sees the ID |
| (b) Fetch each completed ID's registration to decide per version | Exact | — | One upstream request per completion, inside a keystroke's answer |

**Choice:** (a). The forward reuses the search's pass-through, cache period (`nuget.search.remote_result_ttl`), counters
(`quader_nuget_search_withheld_total`, `quader_nuget_search_forward_failures_total`) and fall back to the cache-only answer.
**Applied in the spec:** R-NUGET-011. Code: [search_autocomplete.go](../../../internal/formats/nuget/search_autocomplete.go),
`UpstreamQuery` of [remote.go](../../../internal/formats/nuget/remote.go).

### Q-NUGET-176 · A remote caches a symbol file per set of checksums, and a refusal without checksums is a miss

Status: **Decided by the development agent** on 2026-12-07 — selected from the options below; it stands until the owner objects.

Context: R-NUGET-022 asked for the request's `SymbolChecksum` as the descriptor's variant (R-REPO-026), so that the flight locks and the
negative entries of one set of checksums are kept apart from another's, and for no negative entry from a probe without checksums. The
core's road of a remote artifact carries no variant: `formats.RemoteFetcher.Artifact` takes a path and the digests, the engine asks
the format's `UpstreamRequest` with an empty variant, and records a negative entry for every 404 it meets. Measured on 2026-12-07
against nuget.org's symbol server: a request without `SymbolChecksum` answers 403 whatever the key, a wrong checksum 404, the right one
302 to Azure's blob storage, key and checksum in any case.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The checksums in the cache path (chosen) | `.symbols/<key>` without checksums, `.symbols/<file>/<index>/<algorithm>-<hex>[+…]/<file>` with them; `UpstreamRequest` reads them back from the path into `SymbolChecksum`; a Portable PDB fetched for a set is stored only when one of the set is its checksum; a 403 of the symbol server to a request without checksums is the debugger's 404 | Everything R-NUGET-022 asks of the variant (entries, locks, negative entries apart per set) with the core as it is; a probe without checksums can no longer hide a file from a request with them, so its negative entry harms nothing; the routing name stays the key's first segment | A file asked for with and without checksums is cached twice (one blob, two items); a cached file fetched without checksums is not served to a request with them, which fetches again once |
| (b) A variant argument on the artifact road | As R-NUGET-022 wrote it | One cache entry per key | A change of the frozen contract and of every format's call for one format's need |
| (c) Bypass the engine for symbol files (`Exchange`, a cache of the format's own) | Full control | — | The collapsing, the circuit, the egress rules and the immutable cache rebuilt for one route |

**Choice:** (a). The 403 is mapped only for a request without checksums: with checksums nuget.org answers a miss with 404, and a 403
there stays the refused credential it says.

**Applied in the spec:** R-NUGET-015 (the symbol row of the descriptor table), R-NUGET-022. Code: `SymbolCachePath`,
`symbolMiss` of [handlers_symbols_serve.go](../../../internal/formats/nuget/handlers_symbols_serve.go), `symbolRequest` of
[remote.go](../../../internal/formats/nuget/remote.go), `inspectSymbolFill` of
[remote_fill.go](../../../internal/formats/nuget/remote_fill.go). Tests: `TestR_NUGET_022_TheCachePathOfASymbolRequestNamesItsChecksums`,
`TestR_NUGET_022_AFileFetchedForChecksumsIsHeldToThem`, `TestR_NUGET_022_ASymbolServerThatRefusesARequestWithoutChecksumsIsAMiss`,
`TestR_NUGET_022_ARemoteAsksItsSymbolServerAndAVirtualRepositoryItsMembers`,
`TestR_NUGET_022_AMembersRefusalIsAMissThroughAVirtualRepository`.

### Q-NUGET-177 · A symbol file is exposed by its version, and a remote's not at all, on an endpoint with rules

Status: **Decided by the development agent** on 2026-12-07 — selected from the options below; it stands until the owner objects.

Context: R-NUGET-034 left the symbol server unlisted and 404 on an endpoint with `exposure: rules` "until its requirement specifies its
filter". A local symbol file belongs to the version whose symbol package held it; a file a remote caches from its symbol server belongs
to no version: the key names an assembly, not a package.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A local file by its version's exposure; a remote's file not found (chosen) | The rule of the package's files for what has a version; nothing that has none | Nothing reaches an endpoint's customers that its rules did not name; the published symbols of an exposed version work there | A customer whose rules expose `Newtonsoft.Json` gets no symbols of it from nuget.org through Quader |
| (b) A remote's file by the routing name as a package name | Assembly names taken as IDs | More symbols on such endpoints | The rules name packages; an assembly name that equals an exposed ID would expose a file of another package |
| (c) Nothing on such an endpoint | Simplest | — | The symbols of the exposed packages are withheld too |

**Choice:** (a).

**Applied in the spec:** R-NUGET-021, R-NUGET-022, R-NUGET-034. Code: `localSymbol`, `remoteSymbols`, `virtualSymbols` of
[handlers_symbols_serve.go](../../../internal/formats/nuget/handlers_symbols_serve.go).

### Q-NUGET-178 · A remote of nuget.org asks nuget.org's symbol server, any other remote none until it is set

Status: **Decided by the development agent** on 2026-12-07 — selected from the options below; it stands until the owner objects.

Context: R-NUGET-014 proposed `nuget.symbolServerUrl: https://symbols.nuget.org/download/symbols` as the default. A default in the
schema applies to every remote, also one whose upstream is an Azure Artifacts feed or another Quader, whose `remote.extraHosts` does not
admit nuget.org's hosts: each debugger probe through it would be refused with 502 `foreign_host_denied`, and through a virtual
repository that 502 is the walk's answer when no member has the file (R-REPO-019 step 7). nuget.org's symbol server also redirects a
found file to `*.blob.core.windows.net` (measured on 2026-12-07), outside `*.nuget.org`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No default; nuget.org's preset stores the address with its URL, and its hosts include `*.blob.core.windows.net` (chosen) | The preset's `Settings` (R-REPO-062, Q-REPO-379), as Debian's presets carry their keys | The field shows what the remote asks, a value or nothing (the owner's rule: a default is a value in the field); a remote of another upstream asks nothing it cannot reach; a remote of nuget.org follows the redirect | An administrator who wants symbols from another server sets the address and its host |
| (b) The schema's default, as proposed | Every remote asks nuget.org | No setting to write for nuget.org | Every remote of another upstream answers debuggers 502 |
| (c) A default derived from the upstream URL when the document leaves it out | Right for both | — | A hidden rule the field does not show |

**Choice:** (a). The setting is an expert one: the creation form shows it in Advanced settings, the settings page in the format's
section, with the schema's description.

**Applied in the spec:** R-NUGET-014 (the hosts and the configuration example), R-NUGET-022. Code:
[format.go](../../../internal/formats/nuget/format.go) (the preset), [settings.schema.json](../../../internal/formats/nuget/settings.schema.json),
[openapi.yaml](../../../api/openapi.yaml) `NugetSettings`. Tests: `TestR_NUGET_001_TheDescriptorCarriesTheCatalogFacts`,
`TestR_ARCH_008_TheSettingsSchemaIsEnforcedPerClass`.

### Q-NUGET-179 · A symbol package's PDBs are generated items of its version, published one by one and served once indexed_at is set

Status: **Decided by the development agent** on 2026-12-07 — selected from the options below; it stands until the owner objects.

Context: R-NUGET-021 asked for each `.pdb` as a generated item, one PDB spooled at a time, and "one transaction" that inserts the rows
and sets `indexed_at`. The publication port (Q-STOR-182) writes package-less generated items in its own transaction per call; a
package-less item would stay when its version is removed. A Windows PDB carries its age twice, in the info stream and the DBI stream.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One publication per PDB that links the item to its version and writes its key; a last transaction under the package's row lock sets `indexed_at` (or `index_error`, removing what the run published); a key is served only once `indexed_at` is set (chosen) | Each PDB spooled once (the port takes a spooled body) and published with its row; the version owns the files, as it owns its generated `.nuspec` | One PDB on the spool at a time; the trash, the restore and the removal of the version take the files with no code of the format; a run cut off serves nothing, a retry writes the same items and rows | A key's rows exist before `indexed_at` and are not served until then |
| (b) Spool every PDB, one publication for all | One transaction | Literal | Every PDB of the package on the spool at once |
| (c) Package-less items, removed by the format's removal hook | The port as it is | — | A second removal road beside the version's, and the trash would miss them |

**Choice:** (a). The age of a Windows PDB's key is the DBI stream's when its header is valid, else the info stream's, as
dotnet/symstore's key generator reads it (its `PDBFile` and `PDBFileKeyGenerator`; read on 2026-12-07). No data migration enqueues the
symbol packages stored before (Q-NUGET-60, the pre-alpha rule); the task `describe` queues them since Q-NUGET-181.

**Applied in the spec:** R-NUGET-005 (the storage layout), R-NUGET-020, R-NUGET-021. Code:
[symbols.go](../../../internal/formatdata/nuget/symbols.go) `Indexer`, [pdb.go](../../../internal/formats/nuget/symbols/pdb.go),
[publish.go](../../../internal/items/publish.go) (`GeneratedFile.Spooled`), [nuget_symbols.sql](../../../internal/meta/postgres/queries/nuget_symbols.sql).
Tests: `TestR_NUGET_021_ThePortablePdbKeyAndChecksumAreTheOnesADebuggerAsksFor`, `TestR_NUGET_021_TheWindowsPdbKeyIsItsGuidAndTheDbiAge`,
`TestR_NUGET_021_ABrokenPdbIsUnparseable`, `TestR_NUGET_021_ADebuggerGetsThePdbOfAnIndexedSymbolPackageByItsKey`,
`TestR_NUGET_020_TheIndexingJobRunsOnAWorkerAndRecordsWhatItFound`.

### Q-NUGET-180 · A word of an ID like the text is the last rung of autocomplete and of the search

Status: **Decided by the development agent under the owner's rule of 2026-12-06** (the best possible search: a typo still finds,
ranked after exact, prefix, word start and substring) — a question whose answer follows from a rule he gave is decided, not presented.

Context: R-NUGET-010, R-NUGET-011, Q-NUGET-172. Autocomplete and the search found the word inside an ID, not a typo of it. Since
migration 00214 Quader requires `pg_trgm` and keeps the words of every package's and file's name with their trigrams (`search_words`,
[api-and-ui.md](../api-and-ui.md#q-api-500--every-search-of-names-matches-on-one-ladder-equal-prefix-word-start-part-similar)
Q-API-500); every NuGet package has its row in `packages`, so the words of its ID are in that vocabulary. The NuGet statements read the
latest row of every package of the repository (`DISTINCT ON` over `nuget_version_latest`, Q-NUGET-12) and test the terms on it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The similar rung of every search of names: for a free-text term or an autocomplete word of one word of 4 characters or more (`textfold.HasSimilar`), the 8 words of the vocabulary most like it at pg_trgm's `similarity` of at least 0.4 (`SearchSimilarWords`, `textfold.SimilarityThreshold`, `textfold.SimilarWords`), and an ID that holds one of them as a whole word matches (`view.SimilarRe`, `textfold.WholeWords`); ranked last (chosen) | Two reads more per transaction for such a term (the threshold, the words, under a millisecond through `search_words_trgm`); the statements test one regular expression of escapes per latest row | One ladder and one threshold for every search; a typo is found and ranked below every exact, prefix, word-start, substring and other-field match; no new index and no migration: the statements read every latest row anyway, and the words come from an index that exists | The 8 words come from every name of the installation (Q-API-500); two letters swapped in a short word stayed below the threshold until [Q-API-13410](../api-and-ui.md#q-api-13410--a-word-one-edit-away-is-found-by-an-edit-distance-beside-the-trigrams); a text of several words (`newtonsfot.json`) has no similar word |
| (b) A trigram index on `nuget_version.lower_id` and `similarity(lower_id, term)` per row | A migration with `gin_trgm_ops` | The ID's own similarity | The index is never read: the statement picks the latest version per package before it tests a term, so the similarity is computed per row anyway; the similarity of a whole ID (`newtonsoft.json`) to one word is low, a second threshold would be needed |
| (c) `word_similarity` of the term to the ID per row | No vocabulary | No table read | A second rule beside the ladder's; a common word's typo checks every row with no bound on what it finds |

**Choice:** (a). In the search the similar ID ranks below a match by another field (tier 4 after tier 3: a word of the description that
equals the text is a surer match than an ID like it); in autocomplete below the substring (tier 4 after tier 3). The forwarded search of
a remote and its forwarded completion keep the upstream's matching (R-NUGET-016); a remote's cache-only answer, the members' searches
of a virtual repository and the scan of a caller who reads row by row run the same statements and get the rung. **Cost at scale:** the
statements stay linear in the packages of the repository, as Q-NUGET-12 has them; the rung adds a regular expression over a short ID per
latest row, and only for a term with similar words, while the words are read from `search_words_trgm` whatever the number of names.
**Applied in the spec:** R-NUGET-010, R-NUGET-011. Code: `termsJSON` of [search.go](../../../internal/formatdata/nuget/search.go), the
member `sim` of [nuget_search.sql](../../../internal/meta/postgres/queries/nuget_search.sql). Tests:
`TestR_NUGET_011_AutocompleteCompletesIDsAndListsVersions` (the whole ladder of one word, completion and search, and the scan of a
caller who reads row by row), `TestR_NUGET_010_IDTokensAndSubstringsMatch` (`newtonsfot`, and `newtonsoftjson` after its prefix match).

### Q-NUGET-181 · A reindex and the task describe bring a symbol package to its indexing, and the lag counts from pending_since

Status: **Decided by the development agent** on 2026-12-07 — selected from the options below; it stands until the owner objects.

Context: the symbol server shipped without the reindex of R-NUGET-025 and without the gauge of R-NUGET-028. A package that ended with
`index_error` kept answering 404 for good, also after its cause went (a parser fix, a larger spool); a package stored before the job
indexed (Q-NUGET-60), or whose job failed after its attempts, waited with no job at all. The gauge named "the age of the oldest symbol
package without `indexed_at`", but the table kept no time a package began to wait, and the packages no job reached would have made it
rise for ever. The endpoint of R-REPO-016 exists (Debian, Ansible Galaxy) and dispatches to a format's data port by `Reindexer`; the task
`describe` already queues the jobs of what was stored before a job existed (npm, Debian, OCI, Ansible Galaxy, NuGet's file lists), in
batches with a cursor, below the priority of a push's job, stopping while many of its jobs wait.

| Decision | Options | Choice and why |
|---|---|---|
| Which packages a reindex queues | (a) R-NUGET-025's rule: every package without `indexed_at`, and every one with `index_error` after clearing it, in steps of 100 by version id, one transaction each, with a checkpoint (chosen); (b) only the failed ones | (a): the rule as written; a package that waits with a job is not queued twice (the job's key is `exclusive`), so the step costs one lookup per package |
| What the job of the reindex is | (a) A kind of its own, `nuget-reindex`, `coalesce` on R-REPO-016's key `index:<repository id>`, as `ansible-reindex` (chosen); (b) the clearing in the request's transaction | (a): a repository with many failed packages is cleared in bounded steps on a `worker`, and a second request meets the waiting or running job as `409 reindex_running` |
| How a package without a job gets one | (a) An entry of the task `describe` (chosen); (b) a sweep of its own at start-up; (c) only the reindex | (a): the task's bounds, cursor, low priority, start-up queueing and daily schedule already exist; the selection is a package without `indexed_at` and without a queued or running job of its key, so a package a push just queued is left alone and a second run over an indexed store queues nothing; a failed package is not selected, so the task never retries what the parser refuses |
| Since when a package waits | (a) A column `pending_since`, set by the push (its default) and by a reindex that clears `index_error` (chosen; migration 00219); (b) the time the `.snupkg` item was stored | (a): after a reindex a package that failed months ago waits from that moment; with (b) the gauge would report months of lag at once. The rows the migration finds get the time of the migration, which the pre-alpha rule allows |
| What the gauge counts | (a) Per local NuGet repository the age of the oldest package without `indexed_at`, 0 when none waits; a package with `index_error` does not count (chosen); (b) the failed ones too | (a): a failed package is counted by `quader_nuget_symbol_index_failures_total` and waits for nobody; with the task `describe` no package waits without a job for longer than a day, so the gauge cannot rise for ever. It is a database gauge (Q-OPS-18), read through the partial index `nuget_symbol_package_pending`, so it costs the waiting packages and the local NuGet repositories |
| An alert | (a) None (chosen); (b) one on the gauge | (a): the chart has no alert per format (`quader_deb_index_delay_seconds` has none), and a waiting indexing job is already covered by `QuaderJobsStuck` (the oldest due job of any kind older than 15 minutes); what the gauge adds, a package without a job, the task `describe` repairs within a day |

**Kept on 2026-12-10** ([Q-ARCH-341](../architecture.md#q-arch-341--code-shaped-only-by-the-compatibility-rules-is-cleaned-up-the-cluster-minimum-version-stays)): the entry of the task `describe` selects a package without `indexed_at` and without a queued or
running job, which data of the running release has when its job failed after its attempts; it is no path for an earlier release's
data.

**Applied in the spec:** R-NUGET-020 (the packages without a job), R-NUGET-021 (the reindex), R-NUGET-025 (what is built),
R-NUGET-028 (the gauge, the audit row of the reindex), [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-016 (NuGet
answers 202). Code: [symbols_reindex.go](../../../internal/formatdata/nuget/symbols_reindex.go),
[wire_nuget_symbols.go](../../../internal/app/wire_nuget_symbols.go), [nuget_symbols.sql](../../../internal/meta/postgres/queries/nuget_symbols.sql),
[00219_nuget_symbol_pending_since.sql](../../../internal/meta/postgres/migrations/00219_nuget_symbol_pending_since.sql). Tests:
`TestR_NUGET_025_AReindexAndTheTaskDescribeBringSymbolPackagesToTheirIndexing`, `TestR_NUGET_025_TheReindexStepsToTheEndAndCountsAcrossAResume`,
`TestR_NUGET_028_TheLagIsTheLargestPerLabel`.

### Q-NUGET-182 · The reindex re-parses a local repository's stored packages with the reader of a push

Status: **Decided by the development agent** on 2026-12-10 — selected from the options below; it stands until the owner objects.

Context: the reindex of R-NUGET-025 did its symbol part only (Q-NUGET-181); the re-parse of the stored `.nupkg` was not built, and
the reindex had no screen (Debian's index state has its rebuild, Ansible Galaxy's reindex has none). Before the first stable release a
reindex repairs nothing an older release stored (CLAUDE.md, no data migration path); what it is for is a fix of the package reader,
which changes what a push stores and leaves the rows the old reader wrote.

| Decision | Options | Choice and why |
|---|---|---|
| Who reads the stored package | (a) The format, through `rows.PackageReader` implemented by `nuget.StoredPackages` with `readLocal`, the reading of a push, and the replica's `nuget.archive` bounds; the composition root hands it to the data port's job, as Ansible Galaxy's `rows.ArchiveReader` (chosen); (b) a second reader in the data port over the leaves `nupkg` and `nuspec` | (a): the metadata, the classification and the package types are derived in one place, so the fix the reindex exists for reaches the push and the reindex at once; with (b) the two derivations would drift, and a fix of one would not be the other's |
| What is compared and rewritten | (a) Every column of `nuget_version` the reading fills (`declared_id`, `original_version`, `sort_key`, `is_prerelease`, `is_semver2`, `package_types`, `metadata` with its `contents`), the search document and its fields, and the dependency and runtime rows, where any of them differs; the metadata compared as JSON values without the deprecation member (chosen); (b) the list of R-NUGET-025 as it stood | (a): `original_version` and the file list are what the reader fills as well; comparing JSON values, not bytes, keeps the key order of a jsonb from rewriting every row; `rows.Reparse` holds the rule, beside the values |
| What a rewrite keeps | (a) The listing, the publish time, the origin, the download counts, and the deprecation the row holds when the rewrite commits, kept by the statement (chosen); (b) the deprecation read with the batch | (a): a deprecation set while the step read its packages is not lost; it is not of the `.nuspec` (R-NUGET-036) |
| The core's rows | (a) Not touched: `package_versions.sort_key` and `prerelease` are the core writer's, from the format's view adapter (chosen); (b) rewritten too | (a): they come from the version's identity, which the re-parse never changes (a package that reads as another version is refused) |
| A package that is refused | (a) Left as stored and counted as `refused`; the job succeeds (chosen); (b) the job fails; (c) the row is removed | (a): as Ansible Galaxy's reindex (R-ANS-012): a stricter reader is a finding of the repository, not a fault of the job; (b) would stop every other package's repair at the first one; (c) would remove what a client may still fetch. A package that reads as another ID or version is refused too: its stored files are named by the identity of the row |
| Steps, checkpoint and progress | (a) The re-parse first, in steps of 50 versions by version id, reading outside a transaction and writing a step's rewrites and revision raises in one, then the symbol part; one checkpoint with both cursors and counts; the progress counts the packages read of the live versions counted when the attempt starts, unit `packages` (chosen); (b) one transaction per package | (a): a drain between two steps leaves rows all of one reader or the other; the object store is never read inside a transaction; the shared job progress of the screens shows the count without anything of its own |
| The revision and the signal | (a) `packages.rev_seq` of every changed package raised in the step's transaction, and the early-eviction signal of Q-ARCH-259 attached through a function the composition root passes (chosen); (b) the raise alone, as `ansible-reindex` | (a): without the raise a registration rendered before the reindex is served again (the integration test shows it); the signal drops a virtual repository's merged entry before it expires, at no cost |
| A remote's cached packages | (a) Not re-parsed: the endpoint refuses a remote repository of every format (R-REPO-016) (chosen); (b) admit a NuGet remote at the endpoint | (a): R-REPO-016's rule stands for every format, and a remote's rows also carry what the upstream's registration states (R-NUGET-036). The gap this leaves is [H-2891](#h-2891--a-reader-fix-does-not-reach-a-remotes-cached-nuget-packages) |
| Rows for `.nupkg` items without one | (a) Not built (chosen); (b) built as R-NUGET-025 said | (a): no path stores such an item: a push, an upload, a copy and a remote's fill write the row in the item's transaction, a raw deploy is refused (Q-NUGET-13), a restore replays the journal (R-NUGET-033), and the import tooling pushes through the protocol |
| The screen | (a) A section **Package metadata** in the settings of a local NuGet repository, for whoever may manage it, in the place of Debian's **Indexes**, with **Read all packages again** behind a confirmation and the job's progress in place through `<quader-job-progress>`; how it learns of the job is Q-NUGET-183 (chosen); (b) the action in the page header | (a): Debian's rebuild has the same place, permission and confirmation; the action is a detail an expert needs after an upgrade, not part of the plain path (CLAUDE.md) |

**Applied in the spec:** R-NUGET-025, [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-016 (what NuGet's job does), the
`reindexRepository` operation of the OpenAPI document. Code: [reparse.go](../../../internal/formats/nuget/rows/reparse.go) (the rule),
[reindex.go](../../../internal/formats/nuget/reindex.go) (the reader), [reparse.go](../../../internal/formatdata/nuget/reparse.go) and
[symbols_reindex.go](../../../internal/formatdata/nuget/symbols_reindex.go) (the job), [nuget_reindex.sql](../../../internal/meta/postgres/queries/nuget_reindex.sql),
[wire_nuget_symbols.go](../../../internal/app/wire_nuget_symbols.go), [package-reindex.ts](../../../web/src/app/features/repositories/package-reindex.ts).
Tests: `TestR_NUGET_025_TheReparseRewritesWhatTheReaderReadsDifferently`, `TestR_NUGET_025_AReindexServesWhatTheStoredPackageSays`,
the vitest of `package-reindex.spec.ts`.

### Q-NUGET-183 · The reindex section reads the repository's newest reindex by itself

Status: **Decided by the development agent** on 2026-12-10 — selected from the options below; it stands until the owner objects.

Context: no view needs a reload (CLAUDE.md, [api-and-ui.md](../api-and-ui.md) R-UI-213). The section **Package metadata** knew of a
reindex only through its own request: one started in another session, through the API or by another administrator showed only when the
button was pressed and the request met it, and its progress only to a caller who could read the job, because `GET
/api/v1/system/jobs/{id}` answers `404` to anyone but its starter and a reader of the settings (R-API-015). The job list has the same
rule and no filter by target.

| Decision | Options | Choice and why |
|---|---|---|
| Where the section reads the reindex | (a) `GET …/reindex` beside the `POST`: the newest job of the format's reindex kind for the repository, for whoever may manage it, refused where the `POST` is (chosen); (b) the job list filtered in the browser by kind and target; (c) the job read opened to a holder of `manage` on the job's target | (a): a manager sees every reindex of the repository, as a mirror's status names its pass (R-REPO-056); (b) misses every job another person started, the case the rule is about; (c) changes the visibility rule of every job kind for one screen |
| Which job it answers | (a) The newest of the kind for the repository, whatever its state, read by `kind` on the index `job_kind_created` (chosen); (b) the waiting or running one only | (a): a job the section followed keeps its result when it ends, also for a caller who cannot read the job; a reindex is rare, so the walk from the newest job of the kind is short |
| What it gives of the job | (a) The job as `GET /api/v1/system/jobs/{id}` renders it, without `triggeredBy` and `replica` for a caller who holds neither `settings:read` nor started it (chosen); (b) the whole job | (a): a manager of the repository learns that a reindex runs, how far it is and what it did; who started it and where it runs stay with the readers of the job, as before |
| The formats | (a) Every format with a reindex: `Reindexer.ReindexKind` names the kind; Debian's is that of every index build, also the automatic ones (chosen); (b) NuGet only | (a): one endpoint for one resource; Debian's index state already shows its builds, and no screen reads Debian's or Ansible Galaxy's answer today |
| How the section reads | (a) Once as it opens, then through `live()` (`web/src/app/core/live-refresh.ts`): every `LIVE_FAST_MS` while the job waits or runs, every `LIVE_SLOW_MS` while none does; a job seen waiting or running stays shown when it ends, with its result; one that ended before the page opened is not shown; `<quader-job-progress>` shows the job as read (`snapshot`) instead of reading it by its ID (chosen); (b) the section polls the job by its ID | (a): the cadence of R-UI-213 and of the mirror's status; (b) answers `404` for the jobs the rule is about. A request that meets a running reindex follows that job like any other; the link to the jobs is gone |

**Applied in the spec:** R-NUGET-025, [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-016 (the `GET`), the
`getRepositoryReindex` operation of the OpenAPI document. Code: [reindex.go](../../../internal/api/v1/reindex.go) (`GetRepositoryReindex`),
`NewestJobViewOfTarget` of [api.sql](../../../internal/meta/postgres/queries/api.sql), `ReindexKind` of the three data ports,
[package-reindex.ts](../../../web/src/app/features/repositories/package-reindex.ts), [job-progress.ts](../../../web/src/app/shared/job-progress.ts)
(`snapshot`). Tests: `TestR_NUGET_025_AReindexServesWhatTheStoredPackageSays` (the `GET`), the vitest of `package-reindex.spec.ts` (the
live read).

### Q-NUGET-184 · A closed Package metadata section says in its heading that a reindex runs

Status: **Decided by the development agent** on 2026-12-10 — selected from the options below; it stands until the owner objects.

Context: no view needs a reload ([api-and-ui.md](../api-and-ui.md) R-UI-213). The section **Package metadata** is closed when the page
opens, and its panel read the reindex only once it was opened (Q-NUGET-183), so nothing on the settings page said that a reindex runs
while the section stayed closed.

| Decision | Options | Choice and why |
|---|---|---|
| Where the page says it | (a) The closed section's heading, as the disclosure's note after its title: "Reading the packages again" (chosen); (b) a line under the page's header; (c) the section opens by itself while a reindex runs | (a): the place a closed section already says something about its content ("Unsaved changes"), next to what it is about; (b) is one more line on a page of many sections for a state of one of them; (c) moves the page under the reader's eyes |
| What it reads | (a) Once as the page opens, also while the section is closed; then `live()` only while a reindex waits or runs (every `LIVE_FAST_MS`), every `LIVE_SLOW_MS` while none does only while the section is open, and at once when it opens (chosen); (b) every `LIVE_SLOW_MS` while closed too | (a): a page whose section stays closed and where nothing runs costs one read, as an opened section did before; a reindex started elsewhere after the page opened shows when the section is opened; (b) costs a read every half minute for a state that is rare |
| While the section is open | (a) No note: the panel shows the reindex with its progress (chosen); (b) the note as well | (a): the same sentence twice, one above the other |

**Applied in the spec:** R-NUGET-025, [api-and-ui.md](../api-and-ui.md) R-UI-087. Code: `reindexRead` of
[reindex-read.ts](../../../web/src/app/features/repositories/reindex-read.ts), the page's one read since
[Q-UI-2408](../api-and-ui.md#q-ui-2408--the-page-reads-the-newest-reindex-once-for-every-panel-that-shows-it), `reindexNote` of
[repository-detail.ts](../../../web/src/app/features/repositories/repository-detail.ts). Tests: the case "closed, it reads once" of
`reindex-read.spec.ts` and the case "the closed section Package metadata says that a reindex runs" of `settings-sections.spec.ts`
(Vitest).

### Q-NUGET-185 · The `.nuspec` is an ordinary item, and a delete of it alone is refused

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

Context: a delete of a folder refuses its whole subtree with `409 generated_item` when it holds an item Quader generated
([storage.md](../storage.md) R-STOR-018 [V]). The push stored the `.nuspec` as a generated companion, so `DELETE /files/…/{id}/{version}`
answered 409 (measured in the integration area `nuget` on 2026-12-13). PyPI's `.metadata` and Go's `.mod` met the same and became
ordinary items ([Q-PYPI-27](pypi.md#q-pypi-27--a-wheels-core-metadata-is-an-ordinary-item-and-a-delete-of-it-alone-is-refused),
[Q-GO-25](go.md#q-go-25--a-versions-mod-is-an-ordinary-item-and-a-delete-of-it-alone-is-refused)); a decision at one format holds for
every format.

| Option | For | Against |
|---|---|---|
| (a) An ordinary item; `OnCommit` refuses any write but the push's, `OnItemsRemoved` a removal without its `.nupkg` (chosen) | A version's and a package's folder are deleted in one request, as in PyPI and Go; the format's code alone; both guards existed already (Q-NUGET-13) | The malware gate scans it and a strict repository serves it once scanned; it records the push's origin; the signing job reads it and attests nothing (R-SIG-044) |
| (b) Generated, as before | The platform's mark of what Quader wrote | A package is deleted only version by version, through the protocol |
| (c) The platform's folder delete takes a generated item whose version goes with it | Right for the extracted PDBs too (built since for them, ADR-484) | A change of the storage contract and the item store's delete for every format |

**Choice:** (a). **Applied in the spec:** R-NUGET-007, the storage layout of R-NUGET-005. Code: the companion of
[handlers_publish.go](../../../internal/formats/nuget/handlers_publish.go). Tests: `TestR_NUGET_007_AFolderDeleteTakesTheVersionWithItsNuspec`
(integration), `TestR_NUGET_006_APushIsStoredAuditedAndJournaled`.

### Q-NUGET-187 · A copied symbol package takes its indexing state and its keys along

Status: **Decided by the development agent** on 2026-12-14 (package M8-3) — selected from the options below; it stands until the owner
objects. **Built.**

Context: a copy links a version's items to the same blobs and reads no byte (R-STOR-019). The keys of the symbol server are rows of
`nuget_symbol_file` on the extracted PDBs, written by the job `nuget-symbol-index`, which reads the `.snupkg` from object storage (R-NUGET-021).

| Option | For | Against |
|---|---|---|
| (a) The source's `nuget_symbol_package` and `nuget_symbol_file` rows on the copied items; a package that waits for its indexing gets the target's own job (chosen) | A key the source serves the target serves at once; no byte read | Two statements per copied version with symbols |
| (b) The target's indexing job for every copy | One indexing path | Reads the `.snupkg` again; the key answers 404 until a worker ran |
| (c) No symbols | Nothing to build | A promoted version cannot be debugged from the target |

**Choice:** (a). The copied PDBs stay generated items of the version: the engine copies the mark
([storage.md](../storage.md) Q-STOR-770). **Applied in the spec:** R-NUGET-005. Code: `copySymbols` of
[formatdata/nuget/copy.go](../../../internal/formatdata/nuget/copy.go). Tests: `TestR_NUGET_021_ACopiedVersionsPdbIsServedByItsKeyInTheTarget`,
`TestR_STOR_019_ANuGetVersionIsCopiedAndMovedAsAPushDecides` (integration).

### Q-NUGET-188 · A copied version keeps its listing and its deprecation

Status: **Decided by the development agent** on 2026-12-14 (package M8-3) — selected from the options below; it stands until the owner
objects. **Built.**

Context: a push lists a new version; an unlist and a deprecation are later acts on the source's version (R-NUGET-007, R-NUGET-036), kept in
`nuget_version.listed` and `metadata`.

| Option | For | Against |
|---|---|---|
| (a) The target's row repeats the source's listing and metadata (chosen) | The target's documents read the version as the source's do, as kit check 31 asks; a move does not bring back what its owner hid | A promotion of an unlisted version arrives unlisted |
| (b) Listed and without a deprecation, as a push | A promoted version is found by search | A move would relist a version its owner unlisted |

**Choice:** (a). A relist or a deprecation change in the target is its own act. **Applied in the spec:** R-NUGET-005.

### Q-NUGET-189 · A copy onto a stored version completes it, and a reserved number admits its bytes

Status: **Decided by the development agent** on 2026-12-14 (package M8-3) — selected from the options below; it stands until the owner
objects. **Built.**

Context: R-STOR-019 names `nuget_version_exists` and `nuget_version_deleted` and counts identical bytes as `unchanged`. A target may hold the
version without the symbol package the source holds, and a restore's replay may have reserved the number for the source's bytes
(R-NUGET-033, Q-NUGET-10).

| Option | For | Against |
|---|---|---|
| (a) As a push decides: the same `.nupkg` links the files the target lacked with their rows; other bytes of the package, its `.nuspec` or its symbols are refused, overwrite or not; a reserved number admits its bytes and releases the reservation (chosen) | One rule for the push and the copy; a repeated copy completes a version, never replaces part of it | — |
| (b) A stored version is left as it is | Simpler | A symbol package copied after the package never arrives |

**Choice:** (a). **Applied in the spec:** R-NUGET-005. Test: `TestR_NUGET_006_ACopyIsDecidedAsAPushIntoTheTarget`.

### Q-NUGET-193 · A version copied without its `.nuspec` gets it from its package in the copy's request or by a job

Status: **Decided by the development agent** on 2026-12-14 (package M8-L3, H-3541 closed), revised on 2026-12-15 (package LO-132: the
request extracts first) — selected from the options below; it stands until the owner objects. **Built.**

Context: a remote stores the `.nuspec` it caches as it came, linked to no version (R-NUGET-015, `OnCommit` of
[hooks.go](../../../internal/formats/nuget/hooks.go)), so a copy from a remote takes the `.nupkg` alone. A copy's transaction reads no
byte ([ADR-496](../../decisions.md#adr-496--a-copy-writes-what-the-targets-publish-writes-at-once-from-the-sources-rows-and-leaves-the-rest-to-the-targets-jobs));
a push stores the `.nuspec` entry of the package, byte for byte, as an ordinary item of the version (Q-NUGET-185). With the job alone, the
target's flat container answered the copied version's `.nuspec` with 404 until a worker ran it.

| Option | For | Against |
|---|---|---|
| **(a) The copy queues `nuget-nuspec-extract` in its transaction; after the commit its request runs the job's extraction for its first versions within a bound, and the job, queued the bound's time later, does the rest (chosen)** | The `.nuspec` answers when the copy answers; the transaction reads nothing; one code path with the job | The request waits for at most five seconds |
| (b) The copy's transaction reads the entry and stores it | No job | Reads the object store with the row locks held, against ADR-496; a package that does not read fails the copy |
| (c) The job alone (the decision of 2026-12-14) | Nothing in the request | The `.nuspec` answers 404 until a worker ran |
| (d) The closure names the remote's cached `.nuspec` | No job | Only a version whose `.nuspec` a client fetched through the remote has one |
| (e) The flat container reads the `.nuspec` out of the `.nupkg` when the item is missing | Nothing stored | A second path for one file, per request; the item a delete, a move and the trash handle stays missing |

**Choice:** (a). A promoted version is the same version as a pushed one, files included; the work that reads bytes runs outside the
copy's transaction, as the symbol indexing does (Q-NUGET-11), and as an Ansible copy's reindex does
([ansible.md](ansible.md) Q-ANS-166). The decisions it holds:

- **The extraction:** ranged reads of the stored `.nupkg` (the central directory, then the `.nuspec` entry) within the push's reader
  limits, committed as the push's item `{id}/{version}/{id}.nuspec`, which the format's hook links to the version. The write is the
  system's (`system:nuget-nuspec-extract` in the audit), in the request as in the job, not the copy's caller, whom `package.published`
  names already; a version that left, a path a write took meanwhile and a `.nuspec` held already end it without a write; a `.nupkg` that
  no longer reads leaves the version without one, and only the job warns of it (the request logs it at debug and leaves it to the job).
  An object store that fails during the read says nothing of the package: the attempt fails and the queue retries it
  (`TestR_NUGET_005_AFailingObjectStoreIsNoUnreadablePackage`).
- **The bound:** the versions in the order the copy brought them, until four have read their package, a read would pass 32 MiB of the
  packages together, or five seconds have passed. A version that left or holds its `.nuspec` reads nothing and does not count. The bound
  counts the bytes read, not the package's size: a large package whose directory and `.nuspec` are small is done in the request. The
  values are constants, not settings: past them the job does the same work.
- **Past the bound:** the fifth version on, and the one whose read the bound cut short, answer their `.nuspec` with 404 until a worker has
  run the job, five seconds after the copy at the earliest; everything else of the version (the `.nupkg`, the registration, the search)
  is served when the copy answers.
- **The answer:** the copy answers as its commit did, also when the request's extraction fails: the failure is logged with the request's
  logger (warn; info when the bound ran out) and the job does the version. A version of a unit rolled back to its savepoint is not read
  (Q-STOR-776). A replica without an object store leaves every version to the job, queued without delay.

```mermaid
sequenceDiagram
  participant C as client
  participant R as copy request
  participant D as PostgreSQL
  participant J as nuget-nuspec-extract
  C->>R: copy
  R->>D: transaction: version rows, .nupkg linked, queue J (+5 s), note versions
  D-->>R: commit
  R->>R: first four versions within 32 MiB, 5 s: read the .nuspec entry, commit it as the version's item
  R-->>C: answer
  J->>D: 5 s later: the versions still without a .nuspec
```

**Applied in the spec:** R-NUGET-005. Code: `holdsNuspec` of [copy.go](../../../internal/formats/nuget/copy.go), `commitExtractedNuspec` of
[hooks.go](../../../internal/formats/nuget/hooks.go), [nuspec_job.go](../../../internal/formatdata/nuget/nuspec_job.go),
`noteNuspec`, `extractNow` and `extractFirst` of [nuspec_now.go](../../../internal/formatdata/nuget/nuspec_now.go), bound in
[wire_nuget_symbols.go](../../../internal/app/wire_nuget_symbols.go). Tests:
`TestR_NUGET_005_AVersionCopiedWithoutItsNuspecGetsItFromItsPackage`,
`TestR_NUGET_005_TheCopysRequestExtractsAtMostFourNuspecsWithin32MiB`,
`TestR_NUGET_005_ACopyQueuesTheExtractionBehindItsOwnAndTakesBackARolledBackUnit`,
`TestR_NUGET_005_AnUnreadablePackageWarnsOnceFromTheJob` (unit, microseconds to milliseconds),
`TestR_NUGET_005_AVersionCopiedFromARemoteHasItsNuspecWhenTheCopyAnswers` (`nuget`, 3.3 s, a web and an api replica, no worker; 4.6 s with
the worker it needed before).

### Q-NUGET-190 · An upstream's vulnerability page is cached under its address and its date

Status: **Decided by the development agent** on 2026-12-14 (package FC-7) — selected from the options below; it stands until the owner
objects. **Built.**

Context: R-NUGET-023 serves an upstream's vulnerability index and pages as metadata cache entries and keeps `@updated`, so a client
downloads a page again only when the upstream changed it. nuget.org names a page by an address that carries its date
(`…/2026.12.01/vulnerability.base.json`) and moves it when it changes; the index is a document of no package, and R-REPO-043 let a
document record URL-map rows only for paths of its own package.

| Option | For | Against |
|---|---|---|
| (a) A page's canonical path is `.vulnerabilities/<name>/<digest>.json`, the first 32 hex of the SHA-256 of its `@id` and `@updated`; the index records the page addresses in the URL map, a document of no package the rows of paths of no package (chosen) | A stored page is never served under a date it does not have; a moved or changed page is another entry, fetched once | A page the upstream replaced stays in the cache until cleanup |
| (b) `.vulnerabilities/<name>.json`, refreshed by the metadata period | One entry per name | A client that read the new `@updated` may get the old page until the period ends, and keeps it, since the date is what it compares |
| (c) Pass the pages through uncached | Nothing stored | Every restore of every client reaches the upstream |

**Choice:** (a). An index that is not an array of at most 16 entries with valid, distinct names (`[A-Za-z0-9]` first, then `.`, `_`,
`-`, at most 64 characters, not `index`) is refused whole as an invalid upstream document, and a page that is not a JSON object likewise;
nothing of it is stored. **Applied in the spec:** R-NUGET-015 (the canonical paths), R-NUGET-023,
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-043. Code: `vulnPagePath` of
[vuln_upstream.go](../../../internal/formats/nuget/vuln_upstream.go), `ParseVulnIndex` of
[remote/vulnerabilities.go](../../../internal/formats/nuget/remote/vulnerabilities.go), `OwnPath` of
[formathost/remote.go](../../../internal/formathost/remote.go). Tests: `TestR_NUGET_023_ThePagesOfAnUpstreamAreCachedUnderTheirAddress`,
`TestR_REPO_043_ADocumentRecordsTheRowsOfItsOwnPackageOnly`.

### Q-NUGET-191 · A virtual repository takes the pages of its remote members whose own mode is not off

Status: **Decided by the development agent** on 2026-12-14 (package FC-7) — selected from the options below; it stands until the owner
objects. **Built.**

Context: R-NUGET-023 concatenates the entries of a virtual repository's readable remote members, renamed by "the member key", at most 16.
A member has its own `nuget.vulnerabilityInfo`, and a member's key alone is not unique across projects.

| Option | For | Against |
|---|---|---|
| (a) A remote member contributes while its own mode is not `off`; the name's prefix is the member's tag ([Q-EP-44290](../endpoints.md#q-ep-44290--an-answer-names-a-member-of-a-virtual-repository-by-a-tag-of-its-row-id)); a member whose pages would pass 16, or one of whose renamed names is taken already, is dropped with every member after it (chosen) | An operator who switches a remote's information off switches it off everywhere; two members of one key in two projects get two prefixes, and a member's rename moves no page | A member in mode `local` still gives its upstream's pages through the virtual repository |
| (b) Every readable remote member contributes, whatever its mode | One rule | `off` on a remote does not hold through a virtual repository |
| (c) Only members in mode `upstream` contribute | Strict | A remote on the default `local` while scanning is on gives nothing, though its upstream offers pages |

**Choice:** (a). A page's name that leaves no room below 32 characters is replaced by hex digits of its hash, so two long names of one
beginning, as a member that is itself another Quader's virtual repository gives them, stay two pages. **Applied in the spec:** R-NUGET-023. Code: `vulnMembers`, `vulnMemberName` and
`concatVulnIndexes` of [vuln_upstream.go](../../../internal/formats/nuget/vuln_upstream.go). Test:
`TestR_NUGET_023_AVirtualRenamesAndBoundsItsMembersPages`.

### Q-NUGET-194 · The reading of a package checks the limits of its icon and its license file, and the documents link only a file within them

Status: **Decided by the development agent** on 2026-12-15 (package SW-11, H-1681 closed) — selected from the options below; it stands
until the owner objects. **Built.**

Context: R-NUGET-024 emits no URL for an embedded file outside its limits, but the registration and the search linked every icon and
license file the `.nuspec` named, and the link of a GIF or a file above 1 MiB answered 404 (Q-NUGET-135 reads the file only when a client
asks). The push, a remote's fill and the reindex hold the package's archive open already. A version stored before has no verdict.

| Option | For | Against |
|---|---|---|
| **(a) The reading of the package reads the icon and the license file the `.nuspec` names with the route's bound and media types and keeps `embeddedWithinLimits` (`icon`, `license`) in `nuget_version.metadata`; the documents link a file only where it says within; a version without it links neither (chosen)** | No column and no migration: the member sits beside `contents`, which the same reading writes; the re-parse of R-NUGET-025 compares and rewrites it, so the reindex gives a local repository's older versions their verdict; no read of the object store at a document | Up to 2 MiB more read into memory per push of a package that names both files; an older version shows no icon in a client until its repository is reindexed, and a remote's until it is fetched anew (H-2891) |
| (b) As (a), and a version without a verdict links as before | Older versions keep their icons | Their links still answer 404 for a file outside the limits: the gap stays for every version stored before |
| (c) The first read of a document checks the files of a version without a verdict and writes it | Every version gets a verdict without a reindex | Object store reads and a write inside a read of a registration, per version on its page |

**Choice:** (a). **Rationale:** what R-NUGET-024 promises holds for every link emitted, and the one path that fixes older rows exists
already (the reindex). The verdict uses the route's bound (1 MiB) and `embeddedMediaType`; the reading's archive is opened with the
repository's `nuget.archive` bounds, so a repository that tightens `max_compression_ratio` may judge a highly compressible file outside
that the route, reading with the defaults, would serve: the link is then left out, never emitted for a file that answers 404. The README is
not checked: no document links it per version.

```mermaid
flowchart LR
  R[push, fill, reindex] -->|reads icon and license, at most 1 MiB| V{within limits?}
  V -->|yes| T[embeddedWithinLimits: true]
  V -->|no| F[embeddedWithinLimits: false]
  T --> L[registration and search link the flat container]
  F --> N[icon: the legacy address; licence: the version's page, Q-NUGET-199]
```

**Applied in the spec:** R-NUGET-024, R-NUGET-005's metadata table, R-NUGET-025. Code: `withinLimits` of
[publish.go](../../../internal/formats/nuget/publish.go), `LinkedOf` of [embedded.go](../../../internal/formats/nuget/rows/embedded.go).
Tests: `TestR_NUGET_024_TheReadingOfAPackageChecksTheLimitsOfItsEmbeddedFiles`,
`TestR_NUGET_024_TheCatalogEntryLinksAnEmbeddedFileOnlyWithinItsLimits`, `TestR_NUGET_024_AResultLinksAnEmbeddedFileOnlyWithinItsLimits`
(unit, milliseconds), `TestR_NUGET_024_AnIconOutsideItsLimitsIsNotLinked` (`nuget`, under a second).

### Q-NUGET-195 · The version page offers the icon and the licence file by the verdict the documents link by

Status: **Decided by the development agent** on 2026-12-15 (package SW-27) — selected from the options below; it stands until the owner
objects. **Built.**

Context: R-NUGET-038. After Q-NUGET-194 the registration and the search link an embedded file only by the stored verdict, but the view sent
`hasIcon` and `licenseFile` whenever the `.nuspec` named a file: a GIF icon did not load, and the link of a licence that is no UTF-8 text
answered 404.

| Option | For | Against |
|---|---|---|
| **(a) The view sends `hasIcon` and `licenseFile` by `rows.LinkedOf`, the registration's reading of the verdict, and `licenseFileNotServed` for a licence file the verdict says is outside; no verdict sends none (chosen)** | One reading of one stored fact for the protocol and the page; no read of the object store per view; the page's existing members keep their meaning, so the screen's offer changes in the format alone | A version stored before the verdict shows no icon and no licence file until the reindex re-reads it (H-1681's remainder) |
| (b) The screen asks `…/icon` and `…/license` and hides what fails | No stored verdict needed | A request per view that answers 404, and the licence link still offered until it is followed |
| (c) The view reads the files out of the stored package per view | Older versions keep their files | Up to two ranged reads of the object store per page view, beside the verdict the protocol already stored |

**Choice:** (a). **Rationale:** the page and the documents offer the same files, from the one verdict; a licence file named but not served is
a fact of the package a reader may want, so it stands in Package details as one sentence, never as an error. An icon outside its limits is
only left out: a missing picture says nothing a reader acts on.

| Stored verdict | `hasIcon` | `licenseFile` | `licenseFileNotServed` |
|---|---|---|---|
| icon and licence within | `true` | the path | — |
| licence outside | by the icon | — | the path |
| none (read before Q-NUGET-194) | — | — | — |

**Applied in the spec:** R-NUGET-038, R-NUGET-005's metadata table. Code: `offeredFiles` of [view.go](../../../internal/formats/nuget/view.go),
`nugetFacts` of [version-metadata.ts](../../../web/src/app/views/packages/version-metadata.ts). Tests:
`TestR_NUGET_038_TheVersionPageOffersAnEmbeddedFileOnlyWithinItsLimits` (unit, milliseconds), `package-version.spec.ts` (web unit).

### Q-NUGET-196 · The version page never links the licence to NuGet's deprecation notice

Status: **Decided by the development agent** on 2026-12-15 (package SW-38) — selected from the options below; it stands until the owner
objects. **Built.**

Context: R-NUGET-038. A pack writes the legacy `licenseUrl` beside a `license` element (`LicenseMetadata.LicenseUrl` of NuGet.Packaging):
NuGet's deprecation notice `https://aka.ms/deprecateLicenseUrl` for a licence file, `https://licenses.nuget.org/<expression>` for an
expression. Both a pack and nuget.org's upload refuse any other address beside a licence. The view sent `licenseUrl` as stored, and the
facts line links it before the licence file, so a reader of a package with a licence file followed **License** to the notice and never
saw the file's link.

| Option | For | Against |
|---|---|---|
| **(a) The view never sends the notice, and sends no address beside a licence file; beside an expression and alone it sends what the package wrote (chosen)** | The licence file is the licence and the page offers it itself (Q-NUGET-195); an expression keeps the licence service's page a pack wrote; one constant, no list of hosts | An expression beside an address no pack writes (a hand-built package) links that address |
| (b) Drop only the notice | Smallest rule | A hand-built package's address beside a licence file still hides the file's link |
| (c) Drop every address beside a `license` element; the page builds `https://licenses.nuget.org/<expression>` itself | What nuget.org shows | The page invents a link the package did not hold |

**Choice:** (a). **Rationale:** the page links what the package holds as its licence; the notice is no licence in any package, so a
package with nothing but the notice (which nuget.org refuses) shows none.

| `license` | `licenseUrl` | The facts line |
|---|---|---|
| file | the notice or any address | **License file**, its text (Q-NUGET-195), or no link and the file named in Details |
| expression | the notice | the expression, no link |
| expression | another address (a pack's `https://licenses.nuget.org/MIT`) | the expression, linked to it |
| none | the notice | nothing |
| none | another address | **License**, linked to it |

The registration and the search apply the same table to the documents a client reads, with the version's page in place of the facts
line's file ([Q-NUGET-199](#q-nuget-199--the-registration-and-the-search-link-a-licence-file-quader-does-not-serve-at-the-versions-page)).

**Applied in the spec:** R-NUGET-038, Q-NUGET-48. Code: `licenseAddress` of [view.go](../../../internal/formats/nuget/view.go), `LicenseLink` of
[license.go](../../../internal/formats/nuget/rows/license.go). Tests:
`TestR_NUGET_038_TheLicenceIsNeverLinkedToNuGetsDeprecationNotice` (unit, milliseconds).

### Q-NUGET-197 · The tab Upstream links a package's licence by the version page's rule

Status: **Decided by the development agent** on 2026-12-15 (package SW-42) — selected from the options below; it stands until the owner
objects. **Built.**

Context: R-NUGET-035, [R-CUR-028](../remote-curation.md#r-cur-028--an-opened-package-of-the-tab-upstream-shows-its-documentation-and-the-facts-of-its-newest-version-read-through-and-not-stored).
The facts of an upstream's package linked the newest registration leaf's `licenseUrl` where the leaf had no `licenseExpression`. A feed
that serves a packed licence file without its own link answers NuGet's deprecation notice there, and the tab linked **License** to it.

| Option | For | Against |
|---|---|---|
| **(a) One rule on the server, `LicenseLink` of rows/license.go, which the version page and the catalogue's facts both ask; the catalogue asks without a licence file, which a leaf does not name (chosen)** | The notice is dropped in one place for both screens; an expression is linked to its address on both | A leaf's address beside a licence file is linked (nuget.org's licence page, another installation's flat container): the leaf does not say it is a file's |
| (b) The tab drops the notice in the browser | No change of the API | Two copies of one rule; the API answers a link nobody should follow |
| (c) Drop only the notice and keep the expression unlinked | Smallest change | The tab and the version page differ for the same package |

**Choice:** (a). **Rationale:** the answer is the one place every screen reads; a leaf's address beside a licence file is the feed's link
to that file's text, which is the licence.

| A registration leaf's `licenseExpression` | `licenseUrl` | The facts line of the tab Upstream |
|---|---|---|
| none | the notice | nothing |
| none | another address (nuget.org's `…/packages/<id>/<version>/license`) | **License**, linked to it |
| an expression | the notice | the expression, no link |
| an expression | another address | the expression, linked to it |

**Applied in the spec:** R-NUGET-035, [Q-UI-1340](../api-and-ui.md#q-ui-1340--an-upstream-packages-readme-shows-its-first-24-rem-and-the-versions-follow). Code: `LicenseLink` of
[license.go](../../../internal/formats/nuget/rows/license.go), `newestLeaf.about` of [catalogue_about.go](../../../internal/formats/nuget/catalogue_about.go). Tests:
`TestR_CUR_028_TheTabUpstreamLinksANuGetLicenceByTheVersionPagesRule` (unit, microseconds).

### Q-NUGET-198 · The search's questions are read by the parser of their vectors

Status: **Decided by the development agent on 2026-12-15** (package SW-52) — it follows
[Q-NPM-115](npm.md#q-npm-115--a-searchs-question-is-read-by-the-parser-of-its-vector), whose options and measurement it shares; it stands
until the owner objects. **Built.**

Context: R-NUGET-010 builds `tsq` and `tsq_id` in Go of the folded words (`'contoso':*A <-> '00e3f8':*A`) and cast them to `tsquery`,
while `search_doc` and the per-field vectors are `to_tsvector('simple', …)`, which cuts `00e3f8` into `00e3` and `f8`. A phrase of the
ID's words (`"contoso 00e3f8"`, no substring of `contoso.00e3f8`) and a field term (`title:1e5x`) found nothing.

**Choice:** the three statements read `tsq` and `tsq_id` with `to_tsquery('simple', …)`: `'00e3f8':*A` becomes
`'00e3':*A <-> 'f8':*A`, in its place in the phrase, so the weight and the order hold. The substring of the ID and the similar words
(Q-NUGET-180) are unchanged. **Applied in the spec:** R-NUGET-010. Code: `NuGetSearchCount`, `NuGetSearchPage` and `NuGetSearchScan` of
[nuget_search.sql](../../../internal/meta/postgres/queries/nuget_search.sql). Tests: `TestR_NUGET_010_IDTokensAndSubstringsMatch`
(integration `nuget`). *Amended on 2026-12-16 by the development agent*
([Q-NPM-124](npm.md#q-npm-124--only-the-last-part-of-a-word-the-parser-cuts-is-a-prefix)): the statements read `tsq` and `tsq_id` once
per term with `prefix_tsquery`, which marks only the last part of a cut word as a prefix: `'00e3f8':*A` becomes
`'00e3':A <-> 'f8':*A`, so `title:1e5x` no longer finds a title `1e55 xylophone`.

### Q-NUGET-199 · The registration and the search link a licence file Quader does not serve at the version's page

Status: **Decided by the development agent** on 2026-12-15 (package LO-43) under the owner's rule of 2026-12-15 that no client is sent
outside Quader; it stands until the owner objects. **Built.**

Context: R-NUGET-024. The documents replaced `licenseUrl` by the flat container's link only for a licence file within its limits
(Q-NUGET-194); for one outside them, or of a version read before the check, they sent what the pack wrote, NuGet's deprecation notice, and
a client that shows `licenseUrl` linked it. NuGet's protocol makes `licenseUrl` optional and says nothing of its value.

| Option | For | Against |
|---|---|---|
| **(a) Beside a licence file Quader does not serve, the version's page in Quader; elsewhere Q-NUGET-196's table (chosen)** | The client stays in Quader, on the page that names the file in its details or offers it; one rule with the screens | The page of a version read before the check says nothing of the file until the reindex (Q-NUGET-195); the reader needs a sign-in where the repository is not public |
| (b) No `licenseUrl` beside such a file | Nothing to build | The client shows no licence at all, where the package has one |
| (c) The flat container's `…/license`, which answers `404` | One address for every licence file | A link that answers `404`, which Q-NUGET-194 removed |
| (d) Drop only the notice and keep every other address | Smallest change | A hand-built package's address beside a licence file sends the client outside Quader |

**Choice:** (a). **Rationale:** the version's page is the one place in Quader that says what the package holds as its licence; the page
is built on the web interface's origin from the configuration, `server.base_url` on a further endpoint, never from a header
([ADR-642](../../decisions.md#adr-642--a-protocol-answer-links-a-screen-of-the-web-interface-through-the-host-on-the-origin-that-serves-it)).
The rendition key's `RenderVersion` is raised, so a cached document is rendered anew.

| `license` | the verdict | `licenseUrl` of the registration and the search |
|---|---|---|
| file | within its limits | the flat container's `…/license` |
| file | outside them, or none | the version's page in Quader |
| expression | — | the package's address, none for the notice |
| none | — | the package's address, none for the notice |

```mermaid
flowchart LR
  F{licence file?} -->|within limits| S[flat container .../license]
  F -->|outside, or not checked| P["/ui/projects/&lt;project&gt;/packages/nuget/&lt;id&gt;@&lt;version&gt;"]
  F -->|no file| A{the notice?}
  A -->|yes| N[no licenseUrl]
  A -->|no| K[the package's address]
```

A remote's documents rendered from the upstream's leaves keep the upstream's `licenseUrl` except the notice: a leaf names no licence file.

**Applied in the spec:** R-NUGET-024, Q-NUGET-194, Q-NUGET-196. Code: `LicenseURL` of
[license.go](../../../internal/formats/nuget/rows/license.go), `versionPages` of [index.go](../../../internal/formats/nuget/index.go).
Tests: `TestR_NUGET_024_TheCatalogEntryNeverLinksNuGetsDeprecationNotice`, `TestR_NUGET_024_AResultNeverLinksNuGetsDeprecationNotice`,
`TestR_NUGET_024_TheDocumentsLinkAnUnservedLicenceFileAtTheVersionsPage` (unit, milliseconds).

### Q-NUGET-215 · A remote's screen renews the registration and the version list of the ID

Status: **Decided by the development agent** on 2026-12-16 (package LO-63), building the owner's "(b) Ansicht lädt nach" of 2026-12-15
for every remote format whose screens show an upstream's state ([repositories-and-proxy.md](../repositories-and-proxy.md)
[Q-REPO-625](../repositories-and-proxy.md#q-repo-625--a-screens-read-renews-a-remotes-stale-page-of-the-package-in-the-background)); it
stands until the owner objects. **Built:** `ViewPages` and `RefreshPage` of [view_refresh.go](../../../internal/formats/nuget/view_refresh.go).
Tests: the NuGet row of `TestR_REPO_027_AStalePageAScreenReadsIsRenewedOnceAndAFreshOneNever` and
`TestR_REPO_027_ANuGetRenewalReadsOnlyTheRegistrationPagesTheRemoteStores` (unit, `internal/formathost`: a page cleanup removed is not
read, the upstream counts 0 requests for it).

Context: a remote's screens show two states of its upstream: a version's deprecation, which the fill of a registration index or page
writes (R-NUGET-036), and the mark of a version the feed no longer offers, which the fill of the version list `{id}/index.json` sets
(R-REPO-079). A registration index states the deprecations of the pages it inlines only; one whose pages are not inlined names none.

| Option | For | Against |
|---|---|---|
| (a) The registration index read as `nuget-remote-describe` reads it (the index, and of the pages it does not inline those whose bounds hold a held version), of those pages only the ones the remote stores, and the version list (chosen) | Every held version's deprecation and the mark, by the fills the job and a restore already make; a screen's read fills nothing new | Up to the index, the stored pages with held versions and the list per ID and period, because a person looks; a deprecation on a page cleanup removed waits for the job or a client |
| (b) The registration index alone | One request | A deprecation on a page the index does not inline is never renewed |
| (c) Queue `nuget-remote-describe` | The job's retries | The screen cannot tell when it ran, and the version list stays as it was |

**Choice:** (a). **Rationale:** the screen renews what the remote's own fills write from, with the job's reading rule, so nothing reads a
page the remote holds no version of. A page the index does not inline is read through the upstream of what the remote stores
(`formats.PageRefresh.StoredUpstream`): one cleanup removed is skipped, not fetched, so a screen's read, which another site can make a
browser send (Q-REPO-626), never fills a page anew; the job `nuget-remote-describe` and a client's read still fetch it. Whether a page past its period starts it is the index's state; the version list starts its own.
A remote does not record its upstream's unlisting (only the unlist and relist of R-NUGET-007 write a version's `listed`), so there is
nothing of it to renew. **Applied in the spec:** R-NUGET-036. A v2 upstream's feed is renewed by
[Q-NUGET-257](#q-nuget-257--a-v2-remotes-screen-renews-every-page-of-the-feed-the-remote-stores).

### Q-NUGET-216 · NuGet v2 is a second protocol of the format nuget, not a format of its own

Status: **Decided by the development agent** on 2026-12-18 for the owner's list of the next formats (NuGet v2 first); it stands until
the owner objects. **Built** (NV2-1, NV2-2).

Context: PowerShell's clients and the Chocolatey CLI read and publish `.nupkg` files with NuGet's v2 protocol; the packages are the
format's packages (a `.nuspec`, the same IDs and versions, the same signatures), and NuGet.Client, which all of them use for a push
[V-run], is the library the v3 clients use. R-NUGET-001 had answered every v2 path with `nuget_v2_unsupported`.

| Option | For | Against |
|---|---|---|
| (a) A second protocol of `nuget`: every NuGet repository answers v3 at `<feed>` and v2 at `<v2feed>` for the same packages (chosen) | One storage, ingestion, version rules, claims, ownership, signatures, advisories and screens; a module pushed with `dotnet nuget push` installs with `Install-PSResource`; the presets of the PowerShell Gallery and Chocolatey sit beside nuget.org under **New NuGet repository**; the e2e leg is NuGet's | The format grows a second protocol surface in its own package; a NuGet repository answers v2 whether anyone uses it or not |
| (b) A format of its own (`powershell`, `chocolatey`, or one `nuget2`) | A leg and a creation flow of its own; nothing of v3 is touched | Duplicates the `.nuspec` reader, ingestion, the store, the tombstones, the version order and every per-format list of the web; the same package pushed to a NuGet repository is invisible to the other format; a remote of nuget.org could not serve `Install-PSResource` |
| (c) A per-repository protocol switch (v3 or v2) | A repository says what it serves | Contradicts R-NUGET-001's "no switch"; a person has to know which clients will come; the catalogue's own note says the v3 publish resource and the v2 push share one protocol (PKG-NUGET-004) |

**Choice:** (a). **Rationale:** the packages are one kind; only the reading of them differs, and the reading is a set of routes and a
renderer over the rows the format stores already. (b) pays for a second copy of everything below the routes to gain a leg the format
has. **Applied in the spec:** R-NUGET-001, R-NUGET-040.

### Q-NUGET-217 · The v2 feed is the repository's address followed by v2

Status: **Decided by the development agent** on 2026-12-18; it stands until the owner objects. **Built** (NV2-2: `V2FeedSegment` of [paths.go](../../../internal/formats/nuget/paths.go)).

Context: PSResourceGet 1.2.0 and 1.3.1 decide a repository's protocol by the end of its URL: `/v2` is v2, `/index.json` v3, `/nuget` a
NuGet server, anything else "unknown", for which it finds nothing (`GetRepoAPIVersion` [V-doc]); a parameter `-ApiVersion` exists.
PowerShellGet, the Chocolatey CLI and NuGet.Client take any URL whose answer is a v2 service document [V-doc, V-run].

| Option | For | Against |
|---|---|---|
| (a) `<base>/api/nuget/<p>/<r>/v2`, beside `/v3` (chosen) | PSResourceGet registers it without a parameter [V-run]; the two roots read alike; a path below neither is a clear 404 | — |
| (b) The repository's base address `<base>/api/nuget/<p>/<r>/`, as the catalogue's PKG-NUGET-004 says | The catalogue's form | PSResourceGet needs `-ApiVersion v2` in every snippet; the base address would hold v2 paths and v3's root beside each other |
| (c) `<base>/api/nuget/<p>/<r>/api/v2` | nuget.org's and the galleries' shape | Ends in `/v2` as well, but two segments for nothing, and nuget.exe's `api/v2/package` push suffix suggests a path that is not served |

**Choice:** (a). **Applied in the spec:** R-NUGET-040, R-NUGET-048.

### Q-NUGET-218 · Every remote answers both protocols, whatever its upstream speaks

Status: **Decided by the development agent** on 2026-12-18; it stands until the owner objects. **Built** (NV2-4 the v3 routes over a v2
upstream, NV2-5 the v2 feed over either: [handlers_v2_remote.go](../../../internal/formats/nuget/handlers_v2_remote.go)).

Context: a remote's upstream speaks one protocol (nuget.org v3; the PowerShell Gallery and Chocolatey v2, nuget.org v2 as well). A
virtual repository merges remotes of both kinds, and Set up client offers every client for every NuGet repository (R-NUGET-048).

| Option | For | Against |
|---|---|---|
| (a) Every remote answers v3 and v2: an ID's reads and downloads in both protocols from one model, the rendered registration; a search in the upstream's protocol passed through, in the other answered from what the remote holds (chosen) | One rule for every NuGet repository; `dotnet restore` of a module from the PowerShell Gallery and `Install-PSResource` of a package of nuget.org work; a virtual over both kinds answers both protocols | A conversion each way: a v2 feed into the registration at the fill, the registration into v2 entries at a read |
| (b) A remote answers only its upstream's protocol | No conversion | A virtual over a v3 and a v2 remote answers each protocol with half its members; Set up client would have to know a remote's upstream protocol, which `SetupData` does not carry [V]; R-NUGET-001's "every repository speaks" breaks |
| (c) Pass every request through in the upstream's protocol, converting each answer | No stored conversion | Every v2 request shape mapped onto v3 resources and back on the fly; the remote's cache would hold answers per request shape |

**Choice:** (a). **Rationale:** the format already renders the registration of a v3 remote from what it stores (Q-NUGET-52), and the v2
entry is the same facts in another syntax; converting once at the fill keeps every v3 route of the remote unchanged over a v2 upstream.
**Applied in the spec:** R-NUGET-045, R-NUGET-047.

### Q-NUGET-219 · The upstream's protocol is what its address answers, not a setting

Status: **Decided by the development agent** on 2026-12-18; it stands until the owner objects. **Built** (NV2-4): `ParseDiscovery`,
`upstreamSpeaksV2` of [remote_v2.go](../../../internal/formats/nuget/remote_v2.go), which keeps the protocol the stored discovery document
shows per configuration of the repository in the rendition cache. What a stored document of another address shows
([Q-REPO-206370](../repositories-and-proxy.md#q-repo-206370--a-cached-document-carries-the-address-it-was-asked-at)) is not kept: it reads
what is stored from there, for that request alone (`protocolNow`; test `TestR_NUGET_045_TheProtocolIsOfTheAddressTheRemoteHas`). The
discovery request names no `Accept`, so that neither kind of upstream refuses it.

| Option | For | Against |
|---|---|---|
| (a) The discovery document is the URL's answer: a JSON service index is v3, a `service` document listing `Packages` v2 (chosen) | Nothing to choose in the creation flow (R-UI-067); the connection test shows which it found; a wrong URL fails at the test with the hint | — |
| (b) A setting `upstreamProtocol` | Explicit | A field a plain user cannot fill without knowing the protocol; a wrong value fails only at the first fill |

**Choice:** (a). The two document kinds cannot be mistaken for each other (JSON object against XML). **Applied in the spec:** R-NUGET-045.

### Q-NUGET-220 · A v2 query is read by a parser of the forms the clients send; any other form answers 400

Status: **Decided by the development agent** on 2026-12-18; it stands until the owner objects. **Not built** (NV2-1).

Context: OData's `$filter` is a language; the clients send a handful of fixed forms (R-NUGET-042's table, logged on 2026-12-18).

| Option | For | Against |
|---|---|---|
| (a) A parser of exactly those forms, evaluated on rows; any other form 400 `nuget_v2_query_unsupported` naming the part (chosen) | Small, bounded, testable against the logged requests; a client that sends something new fails loudly instead of receiving a wrong answer | A client version with a new form needs a change |
| (b) A full OData v2 expression parser | Every form | A language's worth of code and attack surface for forms nobody sends |
| (c) Ignore what is not understood | Never 400 | A narrowing filter ignored returns packages the client did not ask for: `Install-PSResource` of a range could install a version outside it |

**Choice:** (a); `$select` and `targetFramework` are the two parts read and ignored, because ignoring them widens nothing a client
relies on. **Applied in the spec:** R-NUGET-042, the security notes.

### Q-NUGET-221 · A v2 answer holds up to 6,000 entries when the client names the number and 100 when it does not

Status: **Decided by the development agent** on 2026-12-18; it stands until the owner objects. **Built** (NV2-1, NV2-2).

Context: PSResourceGet asks for `$top=6000` or `$top=100` with `$inlinecount=allpages` and pages by `$skip` itself, reading `m:count`
[V-doc]; PowerShellGet asks for 40 a page by `$skip` [V-run]; NuGet.Client asks for none on `FindPackagesById` and follows `next`
links [V-doc]. The PowerShell Gallery answers 100 a page with a `$skip` link, Chocolatey 40 with a `$skiptoken` link [V-live].

| Option | For | Against |
|---|---|---|
| (a) `$top` honoured up to 6,000; without it 100 and a `next` link by `$skip`; Quader's own links only (chosen) | Every client's paging works; a bound on one answer | An answer of 6,000 entries is some megabytes |
| (b) Always at most 100, with a `next` link | Small answers | PSResourceGet does not follow `next`: asking for 6,000 and receiving 100, it would skip the rest at its next `$skip=6000` |
| (c) Pass an upstream's skiptoken through | No paging of Quader's own | An upstream address in a Quader answer, and a remote's and a virtual's pages would not be Quader's |

**Choice:** (a). **Applied in the spec:** R-NUGET-042, R-NUGET-045, R-NUGET-047.

### Q-NUGET-222 · An unknown ID is an empty feed, an unknown version 404

Status: **Decided by the development agent** on 2026-12-18; it stands until the owner objects. **Built** (NV2-2).

Context: NuGet.Client reads `FindPackagesById` with `ignoreNotFounds: false`, so a 404 there fails a restore; it treats a 404 of
`Packages(Id,Version)` as no package [V-doc]. PSResourceGet reads an empty feed with `m:count` 0 as "could not be found" [V-run]. The
PowerShell Gallery and nuget.org answer an unknown ID with an empty feed [V-live].

| Option | For | Against |
|---|---|---|
| (a) `FindPackagesById`, `Search()` and `Packages()` 200 with no entry; `Packages(Id,Version)` and a download 404 (chosen) | What the clients and the galleries do | — |
| (b) 404 for every absence | One rule | Fails `dotnet restore` over v2 for an ID one source of several lacks |

**Choice:** (a). **Applied in the spec:** R-NUGET-042.

### Q-NUGET-223 · What no client sends is not served

Status: **Decided by the development agent** on 2026-12-18; it stands until the owner objects. **Built** (NV2-2); a relist is a `POST` to the address of the delete and answers 405 `Allow: DELETE`, the answer of every method a resource does not take, not 404.

Context: v2 servers also answered `GetUpdates()`, the `/$count` paths, v1 paths, `$expand`, a relist on the v2 path and the feed at
`api/v2/` below a base. None of the clients of R-NUGET-052 sends one in a run: the Chocolatey CLI 2.8.0's `outdated` reads `Packages()` per ID [V-run],
NuGet.Client 7.9.1 builds no `GetUpdates` [V-doc], PowerShellGet's one request to `<v2feed>/api/v2/` is a probe whose 404 it ignores
[V-run], and no v1 client exists in any image of this project.

| Option | For | Against |
|---|---|---|
| (a) Serve only R-NUGET-040's table; the rest 404 `nuget_unknown_path` or 400 (chosen) | Nothing untested is offered | A client that sends one of them later needs a change |
| (b) Serve the historical surface | Old clients | Code and tests for requests no client in use sends |

**Choice:** (a). **Applied in the spec:** R-NUGET-040, R-NUGET-043.

### Q-NUGET-224 · A v2 upstream's package hash binds the fill under verify-if-available

Status: **Decided by the development agent** on 2026-12-18; it stands until the owner objects. **Built** (NV2-4): `BeforeArtifact` of
[remote_v2.go](../../../internal/formats/nuget/remote_v2.go); a package the remote holds is served as cached and reads no entry.

Context: a v2 entry names `PackageHash` and `PackageHashAlgorithm` (`SHA512` at the PowerShell Gallery, Chocolatey and nuget.org
[V-live]); v3 metadata names none, so the format declares `ChecksumRequireUnsupported` ([format.go](../../../internal/formats/nuget/format.go)).
Measured on 2026-12-18 by one download each [V-live]: PSReadLine 2.3.6 (PowerShell Gallery) and 7zip.install 15.14 (Chocolatey) match;
PSReadLine 1.0.0.10, published in 2014, does not (its size matches, its hash does not).

| Option | For | Against |
|---|---|---|
| (a) Announce the hash (`BeforeArtifact`); it binds under `verify-if-available`, the default; `require` stays not applicable (chosen) | A changed package of a v2 upstream is refused and not cached; H-35 does not hold for v2 upstreams | Old gallery versions whose hash is wrong are refused until the remote's policy is `ignore` (R-NUGET-045) |
| (b) Announce nothing, as for v3 | Nothing refused | Throws away the one integrity statement the upstream makes |
| (c) Announce it only for Chocolatey | PSReadLine 1.0.0.10 installs | A rule per upstream for a fact the protocol states the same way everywhere |

**Choice:** (a). **Applied in the spec:** R-NUGET-045.

### Q-NUGET-225 · The Chocolatey preset carries Chocolatey's terms, the PowerShell Gallery's none

Status: **Decided by the development agent** on 2026-12-18, following the owner's rule that a preset carries a provider's terms that
restrict use through a proxy or by organisations (R-REPO-062, Q-UI-2322); it stands until the owner objects. **Built** (NV2-6).

Context: Chocolatey's terms of 3 June 2026 ask organisations, from 1 January 2027, not to use the community repository directly, and
name a repository that caches its packages with the community repository as upstream as the exception; its documentation states rate
limits per address [V-live]. The PowerShell Gallery's Terms of Use of January 2024 restrict neither [V-live].

| Option | For | Against |
|---|---|---|
| (a) Chocolatey's preset with terms (`chocolatey`, version `2026-06-03`), confirmed when switched on; the PowerShell Gallery without (chosen) | A person learns before switching it on that the remote is the allowed way and that the limits count against Quader's address | One confirmation for a use the terms allow |
| (b) No terms on either: a caching remote is the exception | No dialog | The terms do restrict organisations, and the limits and the block for heavy use are things the person must know |
| (c) No Chocolatey preset | No terms question | The catalogue (PKG-NUGET-038) and the roadmap name Chocolatey's community repository as the reason for v2 |

**Choice:** (a). The confirmation names what the person confirms: "Our machines use the community repository only through this
repository". **Applied in the spec:** R-NUGET-046; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-062.

### Q-NUGET-226 · An address in an install script stays the author's, and Quader does not internalize a package

Status: **Decided by the development agent** on 2026-12-18 under the owner's rule of 2026-12-15 that an address an author wrote into a
package's own content stays the author's ([decisions.md](../../projektplan/decisions.md)); it stands until the owner objects.
**Built** (NV2-3: the scripts' names are read and stored, the package is not changed; NV2-7: the page's sentence).

Context: many community packages download their installer from the vendor when they install, because the community repository may not
redistribute it; 7zip.install 15.14's `chocolateyInstall.ps1` downloads `http://www.7-zip.org/a/7z1514.exe` [V-live]. Chocolatey's own
page says caching the package does not make such a download more reliable [V-live].

| Option | For | Against |
|---|---|---|
| (a) The package is stored and served as the upstream sent it; its scripts are named on its page with the sentence that they may download; the vendor's download is not Quader's (chosen) | The owner's rule; the package's signature and hash stay valid; nothing pretends to cover what it cannot | A machine without the vendor's site in reach cannot install such a package (H-4195) |
| (b) Rewrite the script's addresses to a Quader generic repository and fetch the installers ("internalizing") | Installs without the vendor's site | Changes the package's bytes (its hash and signature no longer match), needs a PowerShell parser for arbitrary scripts, and decides per installer what may be fetched; far from small |
| (c) Refuse packages whose scripts download | Nothing leaves | Refuses most of the community repository |

**Choice:** (a). **Applied in the spec:** R-NUGET-049, the security notes.

### Q-NUGET-227 · A mirror of a v2 upstream discovers by names only

Status: **Decided by the development agent** on 2026-12-18; it stands until the owner objects. **Built** (NV2-6).

| Option | For | Against |
|---|---|---|
| (a) `names` only: the patterns without a wildcard, the delivery rules' IDs and the IDs held (chosen) | A mirror of what a team uses, within the upstreams' limits and Chocolatey's terms | A mirror of the whole gallery is not possible |
| (b) `listing` by paging `Packages()` or `Search()` | A full mirror | Tens of thousands of requests against a 20-a-minute limit and a clause against systematic retrieval [V-live] |

**Choice:** (a). **Applied in the spec:** R-NUGET-045.

### Q-NUGET-228 · PowerShell's client is PSResourceGet; PowerShellGet only where no credential is asked

Status: **Decided by the development agent** on 2026-12-18; it stands until the owner objects. **Built** (NV2-7): the templates
`powershell.psresource.*` and `powershell.powershellget.*` of [setup.go](../../../internal/formats/nuget/setup.go), PowerShellGet's
rendered only where `RequiresAuth` is false. Test: `TestR_NUGET_048_ThePowerShellAndChocolateyForms`.

Context: PSResourceGet ships with PowerShell 7.6.8 [V-run] and is PowerShell's current client; PowerShellGet 2.2.5 is the classic one
(`Install-Module`). Against a repository that answers 401, PowerShellGet 2.2.5 with PackageManagement 1.4.8.1 finds and installs
nothing, with or without `-Credential` [V-run]; its provider calls a credential only for an empty user name and URLs of one hosted
service [V-doc].

| Option | For | Against |
|---|---|---|
| (a) PSResourceGet the client of the tab; PowerShellGet's registration in a fold, only for a repository readable without a credential (chosen) | Every snippet offered works; `Install-Module` users of a public repository keep their command | Two clients in one tab |
| (b) PSResourceGet alone | Simplest | Users of `Install-Module` on a public repository get no snippet although it works |
| (c) Both always | Complete | Offers a snippet that cannot work on a private repository |

**Choice:** (a). **Applied in the spec:** R-NUGET-048, R-NUGET-050.

### Q-NUGET-229 · The kind of a package is read from its tags and files; the galleries' own properties are not carried

Status: **Decided by the development agent** on 2026-12-18; it stands until the owner objects. **Built** for the kinds (NV2-3,
R-NUGET-048); the v2 entry that carries none of the galleries' properties is NV2-1's.

Context: both PowerShell clients tag a module `PSModule` and a script `PSScript` when they pack it [V-run]; Chocolatey packages carry
Chocolatey's `.nuspec` elements or its scripts below `tools/` [V-run, V-live]. The PowerShell Gallery adds properties it reads from a
module's manifest (`ItemType`, `FileList`, `CompanyName`, …), Chocolatey's community repository its moderation (`IsApproved`,
`PackageTestResultStatus`, …) [V-live].

| Option | For | Against |
|---|---|---|
| (a) Kinds from the tags, the `.nuspec` and the file list Quader reads already; the galleries' own properties not carried (chosen) | No new reader: no manifest parsing, no copy of another repository's judgement presented as Quader's | `choco info` through Quader shows no "[Approved]" and `Find-PSResource` reads no `CompanyName` (R-NUGET-041) |
| (b) Parse a module's `.psd1` and keep an upstream entry's extra properties | The galleries' richness | A PowerShell data-file parser for untrusted input, and an upstream's moderation shown for a package Quader serves under its own rules |

**Choice:** (a). **Applied in the spec:** R-NUGET-041, R-NUGET-048.

### Q-NUGET-230 · A remote of the PowerShell Gallery or of Chocolatey is matched in no ecosystem

Status: **Decided by the development agent** on 2026-12-18; it stands until the owner objects. **Built** (NV2-6).

Context: OSV has no ecosystem for either [V-live]; its `NuGet` ecosystem names nuget.org's packages, a namespace of its own: a module
`Az.Accounts` of the PowerShell Gallery is not nuget.org's `Az.Accounts`.

| Option | For | Against |
|---|---|---|
| (a) `RepositoryEcosystems` (ADR-714): those two upstreams none, every other repository `NuGet` (chosen) | No advisory of a nuget.org package on a gallery's package of the same ID; uses the contract RPM and apk use | A local repository's modules are still matched in `NuGet` (H-4201) |
| (b) Per version by kind: no match for a module, a script or a Chocolatey package | Also covers local repositories | The contract matches by repository; a kind per version would be a contract change for a case without a data source anyway |
| (c) Match everything in `NuGet` | No change | False advisories on every gallery package whose ID nuget.org also has |

**Choice:** (a). **Applied in the spec:** R-NUGET-051; [vulnerability-scanning.md](../vulnerability-scanning.md)'s NuGet entry.

### Q-NUGET-231 · The v2 cases join the set nuget, and Chocolatey runs from its own image

Status: **Decided by the development agent** on 2026-12-18 under "Tests stay runnable" (the owner, 2026-11-20); it stands until the
owner objects. **Built** (NV2-8): the set `nuget` of [e2e.sh](../../../deploy/dev/e2e.sh) starts the pod `quader-e2e-chocolatey`; the
image is pulled in the leg, not added to the clients images of `client-images.sh`, whose tar of NuGet the legs `e2e (ci)`, bastion and
vuln load too.

Context: an e2e set is cut by what it tests, and what a format does belongs to that format's set (CLAUDE.md). The NuGet clients image
(2.28 GB [V]) already holds PowerShell 7.6.8 with PSResourceGet 1.2.0 and PowerShellGet 2.2.5 [V-run]. The Chocolatey CLI's only image
for Linux is `chocolatey/choco:v2.8.0-linux`, amd64 only, 342 MB compressed [V-live]; the CLI copied onto the NuGet image's Mono 6.8
hangs after an authenticated service document [V-run].

| Option | For | Against |
|---|---|---|
| (a) Three cases `TestNuGetV2…` in the set `nuget`; PowerShell in the existing client pods; the Chocolatey image by digest as a fourth pod (chosen) | No new leg or kind cluster; the leg runs only when NuGet's paths change (`format_paths`); about 3 minutes more on that leg | The NuGet leg pulls 342 MB more |
| (b) A set and leg `nuget-v2` of its own | Separate timing | A second kind cluster and image load for the same format, about 8 runner-minutes more per NuGet push |
| (c) The Chocolatey CLI built into the NuGet clients image | One image | It hangs on that Mono [V-run]; a newer Mono would change the image every other NuGet case runs on |

**Choice:** (a). **Applied in the spec:** R-NUGET-052.

### Q-NUGET-232 · A remote's search in the protocol its upstream does not speak answers from what the remote holds

Status: **Decided by the development agent** on 2026-12-18; it stands until the owner objects. **Built** (NV2-5): `mayForwardV2` of
[search_v2.go](../../../internal/formats/nuget/search_v2.go) and `mayForward` of
[search_remote.go](../../../internal/formats/nuget/search_remote.go). Tests:
`TestR_NUGET_045_ASearchInTheOtherProtocolAnswersFromWhatTheRemoteHolds` (unit), `TestR_NUGET_045_TheV2FeedOfARemoteOfAV3Upstream`
(integration).

| Option | For | Against |
|---|---|---|
| (a) Pass a search through in the upstream's protocol; in the other protocol answer from the remote's stored versions, as a local's search (chosen) | No conversion of search languages; IDs and installs work in both protocols, which is what a client needs to install | `dotnet package search` on a PowerShell Gallery remote finds only what was fetched before (R-NUGET-045) |
| (b) Convert a v2 search into a v3 search and back | Upstream results in both | Two search languages mapped onto each other with different ranking, paging and filters |

**Choice:** (a). **Applied in the spec:** R-NUGET-045.

### Q-NUGET-233 · A $top above 6,000 is refused, not cut

Status: **Decided by the development agent** on 2026-12-18 while building NV2-1; it stands until the owner objects. Built
([query.go](../../../internal/formats/nuget/odata/query.go) `parseCount`).

Context: Q-NUGET-221 honours `$top` up to 6,000 and writes no `next` link when a client names `$top`, because such a client pages by
`$skip` itself: PSResourceGet asks for 6,000 and steps `$skip` by 6,000 [V-doc]. No client of R-NUGET-052 asks for more.

| Option | For | Against |
|---|---|---|
| (a) 400 `nuget_v2_query_unsupported` naming `$top` (chosen) | A client that asks for more learns it at once; nothing is lost | A future client that asks for more fails until it is read |
| (b) Cut to 6,000 | Every request answers | A client stepping `$skip` by its own `$top` skips the entries between 6,000 and its `$top` of every page, silently |
| (c) Cut to 6,000 and write a `next` link | Nothing lost for a client that follows links | PSResourceGet, the client that names `$top`, does not follow `next` |

**Choice:** (a), Q-NUGET-220's rule for a form no client sends. **Applied in the spec:** R-NUGET-042.

### Q-NUGET-234 · A $filter compares text without case

Status: **Decided by the development agent** on 2026-12-18 while building NV2-1; it stands until the owner objects. Built
([filter.go](../../../internal/formats/nuget/odata/filter.go) `fold`).

Context: OData compares strings by their code points, and `tolower()` is how a query asks for a comparison without case. PSResourceGet
sends the name and the tags as the user typed them (`Id eq '<name>'`, `substringof('<tag>', Tags)`, [V-doc]); the Chocolatey CLI and
NuGet.Client lower both sides themselves (`tolower(Id) eq 'qdrtiny'`, [V-run]). R-NUGET-003 already compares an ID without case.

| Option | For | Against |
|---|---|---|
| (a) Every text compares without case: an ID by R-NUGET-003's rule, any other text by Unicode's lower case; `tolower()` changes nothing (chosen) | `Install-PSResource qdrtiny` finds `QdrTiny`, as `dotnet add package qdrtiny` does; one case rule for paths and queries | A client cannot ask for a comparison with case; none does |
| (b) OData's comparison by code points, `tolower()` lowering the property | The protocol's letter | `Find-PSResource qdrtiny` answers "could not be found" for `QdrTiny`, which v3 finds |

**Choice:** (a). **Applied in the spec:** R-NUGET-042.

### Q-NUGET-235 · A dependency's framework is written as the .nuspec names it

Status: **Decided by the development agent** on 2026-12-18 while building NV2-1; it stands until the owner objects. Built
([write.go](../../../internal/formats/nuget/odata/write.go) `Dependencies`).

Context: nuget.org writes a dependency's framework as NuGet's short folder name (`netstandard1.3` [V-live]). Quader stores the
`.nuspec`'s `targetFramework` as written (`.NETStandard2.0` or `net8.0`, R-NUGET-005), as the registration renders it (R-NUGET-009).
NuGet.Client reads the entry's framework with `NuGetFramework.Parse` [V-doc], the function its `.nuspec` reader applies to the attribute;
PSResourceGet reads only the ID and the range [V-doc].

| Option | For | Against |
|---|---|---|
| (a) The framework as the `.nuspec` names it (chosen) | The same text the registration serves; read alike by the parser every NuGet client applies to the `.nuspec` | Not nuget.org's spelling |
| (b) The short folder name | nuget.org's spelling | NuGet's framework tables (identifiers, profiles, their aliases) in Quader for no client that reads otherwise |

**Choice:** (a). **Applied in the spec:** R-NUGET-041. A local package's framework cannot hold one of the property's separators
([Q-NUGET-930](#q-nuget-930--a-dependency-groups-framework-that-holds-a-separator-is-refused-at-the-push)).

### Q-NUGET-236 · An entry names its version in the normalized forms

Status: **Decided by the development agent** on 2026-12-18 while building NV2-1; it stands until the owner objects. Built
([write.go](../../../internal/formats/nuget/odata/write.go) `EntryOf`).

Context: R-NUGET-041 had named the version "as pushed" for `Version`. Quader stores a version's full normalized form and its URL form
(`package_versions`, R-NUGET-003), not the spelling of the `.nuspec`; the registration names the full normalized form (R-NUGET-009).
Every client parses `Version` to a NuGet version [V-doc].

| Option | For | Against |
|---|---|---|
| (a) `Version` the full normalized version, `NormalizedVersion` the normalized one (chosen) | What is stored; v2 and v3 name a version alike | `1.0` pushed reads as `1.0.0` |
| (b) Store the spelling as pushed and write it | The PowerShell Gallery's form | A column for a text no client compares |

**Choice:** (a). **Applied in the spec:** R-NUGET-041.

### Q-NUGET-237 · A v2 upstream's feed is read within 32,768 entries, 32 MiB and 1,024 pages

Status: **Decided by the development agent** on 2026-12-18 (NV2-4); it stands until the owner objects. **Built:** `V2Bounds`
and `V2Feed` of [v2bounds.go](../../../internal/formats/nuget/remote/v2bounds.go), `v2Reader.feed` of
[remote_v2.go](../../../internal/formats/nuget/remote_v2.go). Tests: `TestR_NUGET_045_TheUpstreamsFeedIsReadWithinOneBudget`,
`TestR_NUGET_045_AnEntryOfAV2FeedIsReadAsARegistrationLeaf` (unit, microseconds).

Context: an ID's feed is a chain of pages each naming the next; the upstream decides how many there are. A v3 registration is read
within 32,768 leaves and its index lists at most 512 pages (Q-NUGET-83).

| Option | For | Against |
|---|---|---|
| (a) The entries and the bytes of every page together (32,768, 32 MiB), at most 1,024 pages, and a page without an entry ends the feed (chosen) | An upstream that names a next page without end costs at most 1,024 requests; 32,768 versions at Chocolatey's 40 a page are 820 pages | An ID with more pages is refused with 502 |
| (b) The entries and the bytes alone | One bound less | A chain of empty or near-empty pages is followed until the bytes run out |

**Choice:** (a). The page bound follows from the entry bound and the smallest page the galleries write. **Applied in the spec:**
R-NUGET-045.

*Amended on 2027-01-02 (Q-NUGET-81120):* the 32 MiB count what Quader keeps of the pages; the bytes an upstream sends are bounded at
32 MiB a page and 256 MiB an ID. Through a virtual repository an ID past a bound is served from what the member holds, partial
(Q-REPO-500).

### Q-NUGET-238 · A v2 entry's package address is judged by the hosts of the remote, as every URL-map row

Status: **Decided by the development agent** on 2026-12-18 (NV2-4); it stands until the owner objects. **Built:** `ReadV2Page` of
[v2feed.go](../../../internal/formats/nuget/remote/v2feed.go), `v2PageMappings` of [remote_v2.go](../../../internal/formats/nuget/remote_v2.go).
Test: `TestR_NUGET_045_AFetchedPageOfAV2FeedRecordsItsNextPageAndItsPackages` (unit, microseconds).

Context: the plan of R-NUGET-045 had an entry whose `content src` is not on the upstream's origin left out of the page. The galleries
name their own origin [V-live]; a v3 registration's `packageContent` is recorded whatever its host, and the engine asks it only on the
origin or an extra host (R-REPO-043, [nuget-remote.md](../../security/nuget-remote.md)).

| Option | For | Against |
|---|---|---|
| (a) Record the address whatever its host; the engine refuses a host that is neither the origin nor an extra host (chosen) | One rule for v2 and v3; a v2 feed whose packages live on a second host works once the administrator admits that host | — |
| (b) Leave out an entry whose package is on another host | A refusal before any request | A version the remote could serve with an extra host vanishes from its documents without a word |

**Choice:** (a). **Applied in the spec:** R-NUGET-045.

### Q-NUGET-239 · The shadowing probe of a v2 upstream reads the first page of the ID's feed

Status: **Decided by the development agent** on 2026-12-18 (NV2-4); it stands until the owner objects. **Built:** `ShadowProbe` and
`ReadShadowProbe` of [remote_v2.go](../../../internal/formats/nuget/remote_v2.go) over the contract's `ShadowProber`
([ADR-731](../../decisions.md#adr-731--the-format-contract-gains-the-shadowing-probe-a-format-reads)). Tests:
`TestR_NUGET_045_TheShadowingProbeOfAV2UpstreamReadsTheFirstPageOfTheFeed`,
`TestR_NUGET_045_TheShadowingProbeReadsAPageThatIsCut` (unit),
`TestR_NUGET_045_AV2UpstreamShadowsAFirstPush` (integration).

Context: the shadowing check (R-NUGET-006, R-REPO-048) probes the ID's version list `{lower_id}/index.json`. A v2 upstream has none; its
`FindPackagesById` answers 200 with an empty feed for an ID it does not have (the PowerShell Gallery and nuget.org [V-live],
Q-NUGET-222), so no status says whether it serves the ID.

| Option | For | Against |
|---|---|---|
| (a) Ask the first page of the ID's feed and read it, up to 4 MiB: an entry of the ID served, a feed without an entry not served, every doubt undetermined (chosen) | The check decides for a v2 upstream as for a v3 one; one request | A page past 4 MiB that shows no whole entry of the ID in them, an answer other than 2xx and a page whose entries are all of another ID refuse the push with 503 |
| (b) Count a v2 member as not served | No request | A push of a name the upstream serves is admitted: the check fails open |
| (c) Count a v2 member as undetermined | Safe | Every first push into a local beside a v2 remote answers 503 |

**Choice:** (a). The bound only has to hold one entry of the first page.
**Applied in the spec:** R-NUGET-006, R-NUGET-045, [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-048.

*Amended on 2027-01-02 (SRF-V2SHADOWPAGE-1):* a page longer than the probe reads decides by the entries read whole: one of the ID says
served; it never says not served. A page that came compressed and is cut stays undetermined.

### Q-NUGET-240 · A v2 search page asks the upstream at most 8 times

Status: **Decided by the development agent** on 2026-12-18 (NV2-5); it stands until the owner objects. **Built:** `maxV2SearchAsks` and
`askV2Upstream` of [search_v2.go](../../../internal/formats/nuget/search_v2.go). Tests:
`TestR_NUGET_045_AV2SearchOfARemoteIsPassedThroughWithItsPagingHidden` (unit, milliseconds), `TestR_NUGET_045_ARemoteOfAV2Upstream`
(integration).

Context: a remote passes a v2 search through to its upstream and hides the upstream's paging (R-NUGET-045). A client names up to
6,000 entries a page (PSResourceGet asks for 6,000, Q-NUGET-221 [V-doc]); an upstream may answer fewer and name a `next` link or an
`m:count` beyond them. Chocolatey's community repository limits the requests of one address (H-4199), and every request of the page
is a request the client waits for.

| Option | For | Against |
|---|---|---|
| (a) Ask again from where the upstream's entries ended, at most 8 requests for one page (chosen) | A client's page holds 8 of the upstream's pages, 320 to 800 entries at the page sizes of the galleries' `FindPackagesById` [V-live]; one search costs the upstream at most 8 requests | A client that names a larger `$top` and pages by `$skip` misses what lies beyond (R-NUGET-045) |
| (b) Ask until the page is full | The client's page is whole | 6,000 entries at 40 a page are 150 requests for one page, past Chocolatey's limit of about 20 a minute |
| (c) One request, the upstream's page as it came | One request | Every client that names `$top` sees a short page, and PSResourceGet steps `$skip` by its `$top`: everything past the first page of the upstream is lost |

**Choice:** (a). A page without `$top`, 100 entries (Q-NUGET-221), is whole from any upstream that answers 13 or more a page; the
bound follows the upstream's limits, not what a client asks for. **Applied in the spec:** R-NUGET-045.

### Q-NUGET-245 · A remote matched in no ecosystem serves none of Quader's NuGet advisories

Status: **Decided by the development agent** on 2026-12-18 (NV2-6), following Q-NUGET-230; it stands until the owner objects. **Built:**
`vulnModeOf` of [vuln_documents.go](../../../internal/formats/nuget/vuln_documents.go). Test: `TestR_NUGET_051_TheEcosystemOfARepository`
(unit, milliseconds).

Context: Q-NUGET-230 keeps a remote of the PowerShell Gallery or of Chocolatey out of the scanning. In mode local (R-VULN-018,
R-NUGET-023) every NuGet repository also lists `VulnerabilityInfo/6.7.0` and writes Quader's advisories into its registration entries,
keyed by the ID: through such a remote a v3 client would see nuget.org's advisories of `Az.Accounts` on the gallery's `Az.Accounts`.

| Option | For | Against |
|---|---|---|
| (a) Mode local is off on a remote the format matches in no ecosystem, whatever `nuget.vulnerabilityInfo` says (chosen) | The documents say what the scanning says: nothing of nuget.org on a gallery's package | An administrator cannot turn Quader's NuGet advisories on for such a remote |
| (b) Keep mode local | No rule | False advisories in every client that reads the remote through v3 |
| (c) Mode upstream on such a remote | The upstream's own data where it has some | Neither gallery's v2 feed has a vulnerability resource: the same as off, with a request |

**Choice:** (a). **Applied in the spec:** R-NUGET-051.

### Q-NUGET-249 · Set up client shows the v2 clients' forms of no kind; a library's page offers neither client

Status: **Decided by the development agent** on 2026-12-18 (NV2-7); it stands until the owner objects. **Built:** the install
templates of no kind `powershell.psresource.install`, `powershell.powershellget.install` and `chocolatey.install` of
[setup.go](../../../internal/formats/nuget/setup.go), `clientsOfKind` of [clients.ts](../../../web/src/app/features/setup/clients.ts).
Tests: `TestR_NUGET_048_ThePowerShellAndChocolateyForms`, `TestR_NUGET_037_TheFormsOfAKind` (unit), the clients of each kind in
`clients.spec.ts` (web unit).

Context: kit check 8 asks every client for an install template, and Set up client asks for the forms of no kind, since it names no
package (R-API-030). R-NUGET-048 gave PowerShell and Chocolatey forms only of their own kinds; a version page of a library asks for no
kind as well.

| Option | For | Against |
|---|---|---|
| (a) Each client has forms of no kind beside those of its kinds; the web's `clientsOfKind` offers a library's page the three .NET clients alone (chosen) | Set up client shows how to install with each client; a library's page offers no command that would install a library into PowerShell or Chocolatey | The same command stands twice in the templates, once with no kind and once by kind |
| (b) Forms of the kinds only, and Set up client's install tab of the two clients empty | No repeated template | Fails kit check 8, and a reader of Set up client sees no install command |
| (c) Let the server answer the v2 clients' forms for a library too | One rule on the server | A library's page offers `Install-PSResource` and `choco install`, which install nothing a project uses |

**Choice:** (a). **Applied in the spec:** R-NUGET-048.

### Q-NUGET-250 · A version page's PowerShell command fits whether the repository asks for a credential

Status: **Decided by the development agent** on 2026-12-18 (NV2-7); it stands until the owner objects. **Built:**
`formats.SetupData.AsksCredential`
([ADR-749](../../decisions.md#adr-749--the-setup-data-says-whether-the-repository-asks-for-a-credential-in-every-credential-mode)), read by
the PowerShell templates of [setup.go](../../../internal/formats/nuget/setup.go). Test: `TestR_NUGET_037_TheFormsOfAKind` (unit).

Context: a version page renders its command without a credential (R-API-030), which cleared what the templates knew of the repository:
the page of a private repository offered `Install-PSResource` without `-Credential $cred`, which answers 401, and `Install-Module`, which
finds nothing there (R-NUGET-050).

| Option | For | Against |
|---|---|---|
| (a) A field of the setup data that says whether the repository asks for a credential in every mode; the PowerShell forms branch on it (chosen) | The page's command works after Set up client's configure snippet; PowerShellGet is never offered where it cannot read | One field more in the format contract |
| (b) Render the page's PowerShell command with the placeholder mode | No contract change | The page's commands hold no credential mode by construction (R-UI-009); one client would be the exception |
| (c) Leave it: the page names no credential | Nothing to build | A command that fails on every private repository, and a form that cannot work |

**Choice:** (a). **Applied in the spec:** R-NUGET-048.

### Q-NUGET-251 · A NuGet lookup reads what the three galleries offer to copy, on every remote

Status: **Decided by the development agent** on 2026-12-19 (NUGET-READ); it stands until the owner objects. **Built:** `ReadLookup` of
[catalogue_read.go](../../../internal/formats/nuget/catalogue_read.go) ([ADR-756](../../decisions.md#adr-756--nugets-catalogue-reads-a-lookups-copied-text-and-a-v2-upstreams-feed-and-search)). Test: `TestR_CUR_029_ANuGetLookupReadsWhatTheGalleriesPagesOfferToCopy`
(unit).

Context: the owner's complaint of 2026-12-18 that a lookup on any remote does not find what he looks for. Measured on 2026-12-19 [V-live]:
on nuget.org, the bare ID in any case was found, every copied form (`dotnet add package`, `NuGet\Install-Package`, `<PackageReference>`,
`paket add`, `#r "nuget: …"`, Cake's `#addin`, the page's address) answered `404 catalogue_not_found`. nuget.org's install box offers
ten forms; the PowerShell Gallery's page `Install-Module -Name Az -RequiredVersion 13.0.0` and a download address; Chocolatey's
`choco install git --version=2.47.1`, `choco upgrade` and `choco download`.

| Option | For | Against |
|---|---|---|
| (a) One reader for every remote that reads the forms of all three galleries, a version only where the text names one exactly (chosen) | A command copied from any gallery finds its package on any remote, as R-CUR-029 asks; nothing depends on the preset | A remote of nuget.org reads `choco install`, which names an ID nuget.org may not have: the answer is then the upstream's own not-found |
| (b) A reader per preset | Each remote reads only its gallery's forms | A remote of another v2 feed or a mirror of nuget.org reads nothing; the forms a remote reads would depend on a setting the person does not see |
| (c) The bare ID only, as before | Nothing to build | The complaint stands |

**Choice:** (a). A version range (`[1.0,2.0)`, `1.*`, `$(Var)`) names no version: the lookup answers the ID's first page. `[1.0.0]` is the
exact version 1.0.0. PowerShell's `-Name` is read as the name, not as a valued flag, and `NuGet\` before `Install-Package` is taken off,
as the Package Manager Console reads it. A text of no shape (a command without an ID, an ID with a space) answers `422
validation_failed` at `/name` with the sentence that names the forms. **Applied in the spec:** R-NUGET-035,
[remote-curation.md](../remote-curation.md) R-CUR-029.

### Q-NUGET-252 · A lookup on a v2 upstream reads every page of the ID's feed

Status: **Decided by the development agent** on 2026-12-19 (NUGET-READ); it stands until the owner objects. **Built:** `v2Package` and
`v2CataloguePages` of [catalogue_v2.go](../../../internal/formats/nuget/catalogue_v2.go) ([ADR-756](../../decisions.md#adr-756--nugets-catalogue-reads-a-lookups-copied-text-and-a-v2-upstreams-feed-and-search)). Test:
`TestR_NUGET_035_ALookupOnAV2UpstreamReadsEveryPageOfTheIDsFeed` (unit), kit check 22's case of the PowerShell Gallery.

Context: the catalogue read the v3 version list, which a v2 upstream (the PowerShell Gallery, Chocolatey) does not have: every lookup there
answered `404 not_found` (measured on 2026-12-19, `Az`, `PSReadLine`, `git`, `7zip.install`). The remote stores an ID's feed as pages
`{lower_id}/.v2/<n>.xml`, the next page's address a URL-map row the fill of the page before writes (R-NUGET-045). The catalogue's upstream
reads a document it does not hold without storing it and without that row, so page n ≥ 1 of a fresh remote has no address to read by.

| Option | For | Against |
|---|---|---|
| (a) The first page as a document, stored or read through; every later page by a direct request to the next link it names, one budget for the ID (chosen) | A first lookup finds every version, on any v2 upstream, with the bounds of Q-NUGET-237; the first page is shared with a client's fill | Later pages are always asked of the upstream, never read from the store, and count against the catalogue's request budget (`Az`: 2 pages) |
| (b) Every page as a document | Stored pages would be reused | A fresh remote has no URL-map row for page 1: the catalogue would need to write rows, which only a fill does |
| (c) The first page only | One request | `Az`'s 140 and `git`'s 167 versions would show 100 and 40 |

**Choice:** (a). A next link the upstream answers `404` or `410` for, or a feed past 1,024 pages, answers `502
nuget_invalid_upstream_document`; listed is a `Published` after 1901, and an unlisted version shows no date. **Applied in the spec:**
R-NUGET-035. [Q-NUGET-255](#q-nuget-255--a-lookup-on-a-v2-upstream-reads-the-later-pages-the-remote-holds-from-its-store) reads the
later pages the remote holds from its store.

### Q-NUGET-253 · A v2 upstream is searched through its Search() for the newest version of each package

Status: **Decided by the development agent** on 2026-12-19 (NUGET-READ); it stands until the owner objects. **Built:** `v2Search` and
`v2CatalogueCaps` of [catalogue_v2.go](../../../internal/formats/nuget/catalogue_v2.go); `targetFramework=''` by `odata.Query.Encode` ([ADR-756](../../decisions.md#adr-756--nugets-catalogue-reads-a-lookups-copied-text-and-a-v2-upstreams-feed-and-search)).
Test: `TestR_NUGET_035_ASearchOfAV2UpstreamAsksItsSearchForTheNewestVersionOfEachPackage` (unit), kit check 22.

Context: a v2 remote's tab Upstream offered no search (`400 catalogue_not_offered`, measured 2026-12-19). Both galleries answer
`Search()`. Measured on 2026-12-19 [V-live]: the PowerShell Gallery's `m:count` is the real total (`platyps` 7) and its search reads
`tags:`; Chocolatey's `m:count` is the number of entries of the page, it reads no `tags:` (0 hits for `tags:git`), and it breaks its answer
off, no longer XML, where it writes the next link of a search without `targetFramework`.

| Option | For | Against |
|---|---|---|
| (a) `Search()` with `$filter=IsAbsoluteLatestVersion`, `includePrerelease=true`, `targetFramework=''`, `$skip` and `$top`; the total only where `m:count` counts past the page, a page shorter than asked ends the search; no window (chosen) | One hit per package, as a v3 search answers; Chocolatey's page-only count never shows as a total; both galleries answer a deep `$skip` | A total is unknown on Chocolatey until its last page |
| (b) `IsLatestVersion` without pre-releases | The clients' default | A package with pre-releases alone is not found |
| (c) No search on a v2 upstream | Nothing to build | The tab Upstream of the PowerShell Gallery and Chocolatey stays a lookup by exact name |

**Choice:** (a). The hint is `nugetV2Search` without field syntax ("Search for a package ID or a word of the description"), since
Chocolatey reads no `tags:`; levels are none; sizes are `known` from `d:PackageSize`. **Applied in the spec:** R-NUGET-035, R-NUGET-045
(`targetFramework=''` on a search passed through), [remote-curation.md](../remote-curation.md) Q-CUR-166's table.

### Q-NUGET-254 · A Chocolatey package's description is Markdown and shows as its README

Status: **Decided by the development agent** on 2026-12-19 (NUGET-FOLLOW); it stands until the owner objects. **Built:** `chocolateyLine`
and `firstParagraph` of [description.go](../../../internal/formats/nuget/description.go), `chocolateyView` and the summaries'
`summary` of [view.go](../../../internal/formats/nuget/view.go), `v2Readme` of
[catalogue_v2.go](../../../internal/formats/nuget/catalogue_v2.go)
([ADR-756](../../decisions.md#adr-756--nugets-catalogue-reads-a-lookups-copied-text-and-a-v2-upstreams-feed-and-search)). Tests:
`TestR_NUGET_049_AChocolateyPackagesDescriptionIsItsReadme`, `TestR_NUGET_049_TheFirstParagraphOfAChocolateyDescription`,
`TestR_NUGET_035_AChocolateyPackagesDescriptionIsItsReadmeOnTheTabUpstream` (unit).

Context: Chocolatey's packages write their description in Markdown, which Chocolatey's own pages render: `git` 2.56.1.2's has a first
paragraph, then `## Features` with a list of bold terms, links and code (captured 2026-12-19). Quader showed it as text: the version
page's heading, a list's row and the tab Upstream carried the raw `##`, `**` and `[…](…)`, and the package had no README. nuget.org's and
the PowerShell Gallery's descriptions are plain text: their galleries print them as written. A v2 upstream announces no README address,
and a Chocolatey `.nupkg` rarely embeds one.

| Option | For | Against |
|---|---|---|
| (a) A Chocolatey package's description, recognized by the marks of R-NUGET-049, is its README where it embeds none; its line is the `summary`, else the description's first paragraph; every other description stays plain (chosen) | Chocolatey's packages read as on Chocolatey's pages, through the one renderer and policy of R-UI-008; a plain description is never misread as Markdown | The line keeps inline marks of the first paragraph as written; a Chocolatey package without one of the marks stays plain |
| (b) Every NuGet description as Markdown | One rule | nuget.org's and the PowerShell Gallery's texts, written as plain, would lose their line breaks and gain stray emphasis |
| (c) Strip the Markdown into text | No renderer in the path | Headings, lists and links are lost; the line would still be the whole text |

**Choice:** (a). A Chocolatey package is one whose `.nuspec` or v2 entry names one of the five addresses of R-NUGET-049, or that holds one
of Chocolatey's scripts (`rows.IsChocolatey`). Its description is its README on the package page (the embedded README wins), on the tab
Upstream (from the version's entry on the pages the remote holds, else one request `Packages(Id='…',Version='…')` of at most 2 MiB) and
on the Bastion's pages; its line, in a heading, a list's row, a search hit and the tab Upstream's summary, is the `.nuspec`'s summary,
else the description's first paragraph of prose (the first run of lines that opens no heading, list, quote, fence, table, HTML, rule or
indented code). A reader without the README sees the line alone, as with every README. **Applied in the spec:** R-NUGET-035, R-NUGET-049,
[docs/security/untrusted-markup.md](../../security/untrusted-markup.md).

### Q-NUGET-255 · A lookup on a v2 upstream reads the later pages the remote holds from its store

Status: **Decided by the development agent** on 2026-12-19 (NUGET-FOLLOW); it stands until the owner objects. **Built:**
`v2CataloguePages` of [catalogue_v2.go](../../../internal/formats/nuget/catalogue_v2.go), `discover.Holding` and `discover.Held` of
[discover.go](../../../internal/mirror/discover/discover.go), `Held` of the lent upstream
([catalogue_upstream.go](../../../internal/formathost/catalogue_upstream.go),
[ADR-756](../../decisions.md#adr-756--nugets-catalogue-reads-a-lookups-copied-text-and-a-v2-upstreams-feed-and-search)). Tests:
`TestR_NUGET_035_ALookupOnAV2UpstreamReadsThePagesTheRemoteHolds`, `TestR_NUGET_045_AFreshV2RemotePlansALaterPageAtTheAddressThePageBeforeNamed`
(unit), `TestR_NUGET_035_AGuardedLookupOfAV2IDReadsThePagesTheRemoteHolds` (integration).

Context: Q-NUGET-252 asked every later page of the upstream. A lookup the search guard withholds answers from what the remote holds
(Q-CUR-280): the guard refused the request for page 1, and a refused call answers as if the remote held nothing, so an ID of more pages
(the PowerShell Gallery from 100 versions, Chocolatey from 40) showed "not held" although a client had stored its whole feed (measured in
the integration test before the change: 4 more requests of the upstream per lookup, the guarded lookup 0 versions). The lent upstream's
`Document` cannot read page n ≥ 1 without its URL-map row (Q-NUGET-252, option b); the store holds the page under its path all the same.

| Option | For | Against |
|---|---|---|
| (a) A lent upstream's `Held` answers the stored copy of a path and never a request; the lookup reads page n ≥ 1 from it while the page before was held, else asks the next link (chosen) | A guarded lookup answers every version the remote holds; a feed a client stored costs the lookup no request; a fresh remote reads as before | One optional interface more in the format contract (an addition) |
| (b) Write the URL-map rows a page's next link names when the catalogue reads it | Later pages through `Document` | The catalogue would write, which it never does (R-CUR-008) |
| (c) Answer the first page's versions under the guard | Nothing in the contract | A withheld ID would show a part of its versions as if it were all |

**Choice:** (a). The held pages are as fresh as the remote's last read, as a held first page and a v3 remote's stored documents are.
The mirror's plan and a version probe read a v2 feed through the worker's upstream, which fills each page and writes the next one's row
before it is read; they never run under the lent upstream. **Applied in the spec:** R-NUGET-035, Q-NUGET-252. What a guarded lookup
answers of a feed held in part is
[Q-NUGET-42900](#q-nuget-42900--a-guarded-lookup-of-a-v2-id-held-in-part-answers-the-held-pages-and-says-that-they-are-a-part).

### Q-NUGET-256 · A v2 remote answers the .nuspec of a cached version out of its .nupkg

Status: **Decided by the development agent** on 2026-12-19 (NV2-FOLLOW); it stands until the owner objects. **Built:** `remoteFetch` of
[handlers_remote.go](../../../internal/formats/nuget/handlers_remote.go), `v2Nuspec` and `servedPackage` of
[handlers_embedded.go](../../../internal/formats/nuget/handlers_embedded.go), `StoredNuspec` of the data port
([embedded.go](../../../internal/formatdata/nuget/embedded.go)). Tests: `TestR_NUGET_045_TheNuspecOfAV2RemoteIsItsCachedPackages` (unit),
`TestR_NUGET_045_AV2RemoteIsSeenAsHoldingWhatItHolds` (integration).

Context: a v3 remote fetches a version's `.nuspec` from the upstream's flat container as an item of its own (Q-NUGET-54). A v2 upstream
has no `.nuspec` resource: the remote answered `404` "A NuGet v2 upstream has no such resource" for every version, a cached one included
(measured in the integration test before the change). The `.nuspec` is inside the `.nupkg`; the `.nuspec` request is a probe of the version
(Q-NUGET-124), which fetches none of its content.

| Option | For | Against |
|---|---|---|
| (a) A cached version's `.nuspec` read out of its `.nupkg` on each request, as an embedded file is (Q-NUGET-135), never stored; a version not cached is a 404 (chosen) | The bytes a v3 remote and a local repository answer, from what the remote holds; no item to keep in step with the package; the probe stays a probe | A `.nuspec` of a version not cached is missing, where a v3 remote fetches it |
| (b) A version not cached fetches its `.nupkg` first | Every listed version answers | A probe would download the whole package (a Chocolatey package can carry its installer), past the repository's switch and the limits of R-REPO-065 |
| (c) Store the `.nuspec` as an item at the fill | A read of an item | A second item per fill, which the fill contract does not offer (Q-NUGET-54, option b) |

**Choice:** (a). The read decides what a download of the `.nupkg` decides (the serve check, the malware gate, the vulnerability block, the
signature gate) and the remote's delivery rules; its validator is the `.nupkg`'s SHA-256 with the suffix `.nuspec`, its type
`application/xml`, and a successful answer is the probe it is on a v3 remote. NuGet's clients read the `.nupkg`, not the `.nuspec`, to
restore, so a version not cached costs them nothing. A virtual repository's `.nuspec` resolves through its members as before: a v2
remote member answers it 404. **Applied in the spec:** R-NUGET-015, R-NUGET-045.

### Q-NUGET-257 · A v2 remote's screen renews every page of the feed the remote stores

Status: **Decided by the development agent** on 2026-12-19 (NV2-FOLLOW), building Q-NUGET-215 for a v2 upstream; it stands until the
owner objects. **Built:** `ViewPages`, `RefreshPage` and `refreshV2Feed` of [view_refresh.go](../../../internal/formats/nuget/view_refresh.go).
Tests: `TestR_NUGET_045_AScreenOfAV2RemoteRenewsTheFeedsStoredPages` (unit), the NuGet row of
`TestR_REPO_027_AStalePageAScreenReadsIsRenewedOnceAndAFreshOneNever` (unit, `internal/formathost`),
`TestR_NUGET_045_AV2RemoteIsSeenAsHoldingWhatItHolds` (integration).

Context: a remote of a v2 upstream stores an ID's feed as pages `{lower_id}/.v2/<n>.xml` and none of the registration and version list a
screen renewed (Q-NUGET-215), so no screen of a v2 remote was ever renewed (measured in the integration test before the change: no
renewal, no mark of a withdrawn version). The fill of a feed of one page records every version the upstream offers; a feed of more pages
is recorded only when it is read whole (R-NUGET-045, H-4206).

| Option | For | Against |
|---|---|---|
| (a) The first page names the renewal; it reads that page and each next page the remote stores, within the feed's bounds (Q-NUGET-237), and records a feed of more pages read whole (chosen) | The mark of R-REPO-079 follows the upstream on every v2 ID, as a client's read of the version list makes it; a screen fills no page the remote does not store | One request per stored page and pause, because a person looks (the PowerShell Gallery 100 versions a page, Chocolatey 40) |
| (b) The first page alone | One request | A version withdrawn from an ID of more pages is never marked by a screen |
| (c) Every page, stored or not | The whole feed | A screen's read, which another site can make a browser send (Q-REPO-626), would fill pages the remote never stored |

**Choice:** (a). The screen names the v3 documents and the first page alike; a remote stores those of its upstream's protocol alone, so the
core renews the one kind it stores and reads the other from nobody. A next page the remote does not store ends the read, and nothing is
recorded of a feed not read whole. **Applied in the spec:** R-NUGET-045, Q-NUGET-215.

### Q-NUGET-258 · A v3 upstream's package is fetched without an announced digest

Status: **Decided by the development agent** on 2026-12-19 (package ANNOUNCE-DIGESTS) — selected from the options below; it stands until
the owner objects. Nothing changed in the code: `BeforeArtifact` of [remote_v2.go](../../../internal/formats/nuget/remote_v2.go)
announces a v2 entry's SHA-512 (Q-NUGET-224) and nothing for a v3 upstream.

Context, read on nuget.org [V-live 2026-12-19, `xunit.abstractions` 2.0.3]: the documents a v3 remote reads before a package (the version
list, the registration) name no digest; the registration's `catalogEntry` names the catalog leaf, whose `packageHash` (SHA-512, base64) is
the SHA-512 of the 75,155 bytes the flat container serves, the package re-signed in April 2026 and its leaf with it; the package's own
answer carries the same value as `x-ms-meta-SHA512`, beside `Content-MD5`.

| Option | For | Against |
|---|---|---|
| (a) The catalog leaf on every miss (R-NUGET-029): the registration leaf `{id}/{version}.json` for its `catalogEntry`, then the leaf | A digest from a document beside the package; `require` possible | Two requests before every package's fetch, one after the other; a re-signed package whose cached copy lags its leaf would be refused until the copy is renewed (how often was not measured) |
| (b) The package answer's `x-ms-meta-SHA512` | No request more | It arrives with the bytes, so whoever changes one changes the other; a header of nuget.org's storage, not of the protocol; the engine holds a fill to what the gate announced before the fetch |
| (c) No digest for a v3 upstream: the declared identity stays the check (chosen) | No request more, nothing refused that a client accepts | H-35 stays for every v3 remote |

**Choice:** (c). A v2 entry without a SHA-512 announces nothing and its package is stored after the identity check; a v2 page or entry older than a
package the upstream replaced refuses it with `502` until its period renews it (Q-NUGET-224). R-NUGET-029 stays the requirement
that closes H-35, at the cost of (a). **Applied in the spec:** R-NUGET-015, R-NUGET-029.

### Q-NUGET-259 · NuGet's files follow the platform's journal, and its own events decide only numbers without a file

Status: **Decided by the development agent on 2026-12-22** (package JOURNAL-NUGET) — selected from the options below; it stands until the
owner objects. Amends [Q-NUGET-10](#q-nuget-10--versions-changed-after-a-backups-snapshot) and
[Q-NUGET-112](#q-nuget-112--two-replayed-additions-of-one-version-that-name-different-bytes-leave-its-number-refusing-every-package).
**Built:** no `RemovalJournal` in the descriptor ([format.go](../../../internal/formats/nuget/format.go)); `numberStep` and `apply` of
[journal_replay.go](../../../internal/formatdata/nuget/journal_replay.go); the hooks of
[hooks_remove.go](../../../internal/formats/nuget/hooks_remove.go) unchanged but for the restore as the actor of a replayed deletion.
Tests: unit `TestR_NUGET_033_NoEntryAboutANumberChangesOneWhoseVersionTheDatabaseHolds`,
`TestR_NUGET_033_TheEndStateOfANumberDoesNotDependOnTheOrderOfItsEntries`; integration
`TestR_NUGET_033_APostRestoreShowsEveryVersionAsTheSourceDid`. R-NUGET-033, R-HA-054.

Context: NuGet's replay left a deleted version served and said `revived`, and it journaled no restore from the trash can. Its rule for
numbers is independent of the entries' order on purpose (Q-NUGET-112), while the platform's journal works by order. Measured through
`quader admin post-restore` on a copy of the database: sequences of push, deletion, restore, purge, copy, move, unlist, deprecation and
symbol push whose restored state differs from the source (version list, registration with `listed`, search, download, `.nuspec`, `.snupkg`,
and what a push of the number answers), alike with a replay margin of 1 s and of 10 min:

| | Sequences | Before | After |
|---|---|---|---|
| trash can on | 69 | 39 | 14 |
| trash can off | 42 | 24 | 11 |

| What differed | Before | After |
|---|---|---|
| deleted or moved away after the backup | served again (18 sequences; 15 with the trash can off) | gone, the number refused |
| in the trash can at the backup, restored after it | 404, the number refused (9) | served |
| a symbol package deleted for good and pushed again with its bytes | served, or left in the backup's trash can (2; 1) | in the trash can ([Q-NUGET-261](#q-nuget-261--nuget-journals-no-stored-file)) |
| pushed, copied or moved in after the backup | lost, the number reserved for its bytes (6; 5) | the same: the backup holds no file |
| pushed, deleted and restored after the backup | lost, the number refused (1) | the same ([Q-NUGET-260](#q-nuget-260--a-number-pushed-deleted-and-restored-after-the-backup-stays-refused)) |
| unlisted, relisted, deprecated, or a symbol package pushed after the backup | as at the backup (5; 5) | the same; the symbol package alone since [Q-NUGET-20170](#q-nuget-20170--a-restore-repeats-nugets-listing-and-deprecations-in-their-order) (H-4725) |

| Option | For | Against |
|---|---|---|
| (a) The platform's journal moves the files of a version the database holds; NuGet's entries decide a number it does not hold, as a set (chosen) | Each act of the source is repeated in its order; the hooks set and clear the tombstone as they always do; the set rule stays as it is, on exactly the numbers where nothing but the entries speaks | Two entries per deletion |
| (b) The platform's journal alone | No handler of NuGet's | A lost number is free for other bytes, what Q-NUGET-6 rules out |
| (c) NuGet's entries by order as well, with an event for a restore | One rule | A forged entry with an earlier time takes a lost number for its bytes (F-75) |
| (d) NuGet's own journal moves the files | The item store unchanged | A second removal path beside the platform's, order-free or not |

**Choice:** (a). The two rules never meet. No entry of the journal stores a file or deletes one for good, so whether the database holds a
number's version, live or in the trash can, is the same before and after every entry of the replay:

| The database holds the version | What can change it | Which bytes the number can have |
|---|---|---|
| yes | the platform's entries, in their order: into the trash can and back | the stored version's alone; a number has one package (Q-NUGET-6) |
| no | NuGet's entries, in any order: `reserved` or `removed` | none, or those every entry names |

So the property of Q-NUGET-112 stays whole. A tombstone is not written on a live version for a `package.deleted` whose files' entry is
missing, as npm does it: a forged one would refuse a stored version with nothing in the trash can to bring back.

What each forged entry does, measured before and after (a forger holds the runtime S3 credential and knows every digest):

| Forged entry | About | Before | After |
|---|---|---|---|
| `package.published` with other bytes, earlier or later than the genuine | a number lost with the restore | refused for every package | the same |
| `package.published`, any | a number never used | reserved for the forger's bytes | the same |
| `package.published`, any | a stored version, or one in the trash can | nothing | nothing, also between the platform's entries |
| `package.deleted`, any | a number the database does not hold | refused for every package | the same |
| `package.deleted`, any | a stored version, or one in the trash can | nothing | nothing |
| `package.published` with other bytes | a number the restored database has reserved | refused for every package | the same |
| `artifact.deleted` with its digest | a stored version | in the trash can, the number refused | the same; an administrator restores it |
| `artifact.deleted` with another digest, or the `.nuspec` alone | a stored version | nothing (`subject unknown`; `skipped`, the hook refuses) | the same |
| `artifact.restored` before the genuine deletion | a version deleted after the backup | served, as every deleted version | nothing |
| `artifact.restored` of a genuine deletion, after it | a version deleted before or after the backup | served, with its own bytes | the same |
| `artifact.deployed` with a stored file | any | nothing (NuGet journals none) | the same |

None gives a number to bytes the source did not serve under it, and none does what it did not do before.

The replay's own deletions record `package.deleted` with the restore as their actor and without a journal entry: the journal holds the
source's, and a replay does not feed the journal from the journal
([Q-AUTHZ-234](../authorization.md#q-authz-234--a-formats-replay-names-the-entry-it-applied-on-what-it-writes-and-takes-no-actor-it-cannot-verify)). Measured before the change: they named an anonymous actor and shipped a second entry.
**No version loses a blob:** after the replay of the 69 sequences the trash can was emptied and a full collection run without grace; it
took 31 of 249 blobs, and all 69 answered as before it.

### Q-NUGET-260 · A number pushed, deleted and restored after the backup stays refused

Status: **Decided by the development agent on 2026-12-22** (package JOURNAL-NUGET) — selected from the options below; it stands until the
owner objects. Nothing built. R-NUGET-033.

Context: `package.published` and `package.deleted` name a number; a restore from the trash can writes no entry of NuGet's. A version that was
pushed, deleted and restored, all after the backup, is lost with it, and its number refuses every package, its own included, though
the source served it at the end (measured: 1 of 69 sequences).

| Option | For | Against |
|---|---|---|
| (a) The number stays refused (chosen) | The set rule stays: a removal among the entries refuses the number, in any order | The identical package cannot be pushed again; it takes a new version number |
| (b) An event for the restore; the number is reserved again when the last entry is one | The number comes back for its bytes | The last entry is the one with the latest time, which its writer chooses: a deletion of a leaked or malicious package can be undone by whoever forges one, and for the number of two digests the order decides again (F-75) |
| (c) As (b), counting: reserved while as many restores as deletions name one digest and no entry another | Free of the order | A counter per number in the database (a migration), and an entry per restored version, for a number that costs a version bump |

**Choice:** (a). It is H-4725's second row.

### Q-NUGET-261 · NuGet journals no stored file

Status: **Decided by the development agent on 2026-12-22** (package JOURNAL-NUGET) — selected from the options below; it stands until the
owner objects. `StoredJournal` is not set.

Context: `StoredJournal` ([Q-ARCH-1523](../architecture.md#q-arch-1523--a-format-may-ask-the-platform-to-journal-each-stored-file)) brings
back a file that was stored again after its deletion. A `.nupkg` cannot be: its number once deleted refuses every push, copy and move, its
own bytes included (409, measured), and only the trash can's restore brings it back, which is journaled. A symbol package can: deleted
alone and for good (purged, or with the trash can off) and pushed again with the same bytes (measured: 2 of 69 sequences, 1 of 42).

| Option | Objects per package | For 10,000 packages | For | Against |
|---|---|---|---|---|
| today, whatever is chosen | 1 (`package.published`, some 320 bytes) | 10,000, 3.2 MB | the number's entry | |
| (a) Not set (chosen) | 0 more | 0 more | No object that a replay ever acts on, but for that symbol package | It lies in the trash can after the restore ([H-4704](../storage.md#h-4704--a-file-stored-again-after-its-deletion-stays-in-the-trash-can-after-a-restore)); the replay names it, an administrator restores it |
| (b) `StoredJournal` | 2 more: the `.nupkg` and the `.nuspec`, some 350 bytes each; 3 with a `.snupkg` | 20,000 to 30,000 more, 7 to 11 MB | No exception | One `PUT` each at the push, one `GET` each at a replay |
| (c) (b) for the `.snupkg` alone, through an `ItemLinker` | 1 more with symbols | up to 10,000 more, 3.5 MB | Closes that case | Three methods of the contract, two of them empty, for a symbol package somebody deleted alone, purged and pushed again |

The sizes are derived from the encoding of an ID of 17 characters. **Choice:** (a). Revisited with an operation that frees a deleted
number, or when a symbol package is found missing after a restore; then (c).

### Q-NUGET-262 · A symbol package owns its rows, so one in the trash can blocks no push

Status: **Decided by the development agent on 2026-12-22** (package SYMBOL-PUSH) — selected from the options below; it stands until the
owner objects. Closes H-4726.
**Built:** migration `00347_nuget_symbol_items` ([database.md](../../developer/database.md#symbol-packages-by-their-item-00347)); the hooks of
[hooks_remove.go](../../../internal/formats/nuget/hooks_remove.go); the statements of
[nuget_symbols.sql](../../../internal/meta/postgres/queries/nuget_symbols.sql). Tests: unit
`TestR_NUGET_020_ASymbolPackageInTheTrashCanLeavesItsPlaceFree`; integration
`TestR_NUGET_020_ASymbolPackageInTheTrashCanDoesNotBlockTheNextPush` and four cases of
`TestR_NUGET_033_APostRestoreShowsEveryVersionAsTheSourceDid`. R-NUGET-020, R-NUGET-021, R-STOR-023.

Context: `nuget_symbol_package` had one row per version, which the trash can kept. A wrong symbol package deleted to push the right one
answered every push 409 until its purge. Its PDBs had stayed live beside it, so the symbol server went on serving a deleted symbol
package.

| Option | For | Against |
|---|---|---|
| (a) The rows belong to the `.snupkg` item (chosen) | A deletion, a restore and a purge each move one symbol package with its rows by the foreign keys; nothing is indexed twice | A migration |
| (b) One row per version; a push takes over the trashed one's | No migration | The restore of the older one has to index again, and between the two its keys answer 404; the purge of the older one has to know that the row is no longer its own |
| (c) The restore of an older symbol package is refused for good once a newer one was stored | The least code | A deletion that cannot be undone while its row says it can |

**Choice:** (a). What follows from it:

- **The place is taken:** the restore answers the trash can's own `exists`, as for every file, and `overwrite` exchanges the two; no
  code of NuGet's. A restore brings back what Quader generated after the files it was generated from, so the exchange clears the
  `.snupkg` first, which takes its PDBs along ([storage.md](../storage.md) R-STOR-023).
- **The package is missing:** the older one restored after the version went to the trash can would bring the version back without its `.nupkg`.
  It is refused with `nuget_package_missing`, as Conan refuses a binary without its recipe (`conan_recipe_missing`).
- **A backup's restore** replays the deletion and the restore of a symbol package, its PDBs included. One pushed after the backup is
  lost with it, whether or not it replaced another (H-4725), and is pushed again.

### Q-NUGET-263 · A rendering still reads 128 MiB; what was missing are the counts

Status: **Decided by the development agent on 2026-12-23** (package SRF-NUGET-1) — selected from the options below; it stands until the
owner objects. **Built:** [reader.go](../../../internal/formats/nuget/remote/reader.go),
[documents.go](../../../internal/formats/nuget/remote/documents.go). R-NUGET-015, R-ARCH-028. Closes SR-049.

Context: a registration's pages and leaves were decoded whole and counted afterwards (Q-NUGET-83), a client's version list was not counted
at all. 1 MB of empty entries allocated 48 MB as a page of leaves and 130 MB as an index of pages (measured), and a gzip-coded document of
a few hundred KB can hold 128 MiB of them.

| Option | For | Against |
|---|---|---|
| (a) `MaxDocumentBytes`, 128 MiB inflated, stays; each list is read entry by entry and refused at its bound (chosen) | At 4.3 KB a leaf, 32,768 leaves are about 134 MiB: the byte bound fits the count | One read may hold much; it is charged and may wait (Q-NUGET-265) |
| (b) 32 MiB | Less to hold | About 7,500 versions of such an ID: the count bound falls with no measurement that asks for it |

**Choice:** (a). On nuget.org `AWSSDK.Core` has 1,534 versions in 24 pages, 6.2 MiB together, and `Paket` 2,549 in 2.9 MiB (measured on
2026-12-23), so neither bound touches a real feed. A leaf keeps its catalog entry as text, which is taken apart where it is converted: the
members of one entry are held at a time.

Tests: `TestR_NUGET_015_AnEntryPastAListsBoundIsNotDecoded`, `TestR_NUGET_015_AListOfAMillionBytesOfNothingCostsItsBound`,
`TestR_ARCH_028_ADocumentOfTooManyValuesIsRefusedBeforeItIsRead`.

### Q-NUGET-264 · A service index lists at most 1,024 resources

Status: **Decided by the development agent on 2026-12-23** (package SRF-NUGET-1) — selected from the options below; it stands until the
owner objects. **Built:** `MaxServiceResources` and `resourcesByType` of
[discovery.go](../../../internal/formats/nuget/remote/discovery.go). R-NUGET-014.

Context: the service index had no count. 1 MB of empty resources allocated 203 MB (measured), and the engine hands over up to 32 MiB.

| Option | For | Against |
|---|---|---|
| (a) 1,024 resources, and 1,024 types over all of them (chosen) | A real index lists some tens; a constant nobody has to know | A feed with more is refused |
| (b) The registration's 32,768 | One number | Bounds nothing a service index is for |
| (c) Keep the types Quader reads, however many there are | Refuses nothing | A document of a million resources is no service index, and reading it costs the time |

**Choice:** (a): 502 `upstream_error`, as every service index Quader cannot use, with the bound under it for the failed download's
details. Tests: the two of Q-NUGET-263 that go over every list.

### Q-NUGET-265 · What is read of an upstream's registration is charged while it is read

Status: **Decided by the development agent on 2026-12-23** (package SRF-NUGET-1) — selected from the options below; it stands until the
owner objects. **Built:** `NewMeter` of [reader.go](../../../internal/formats/nuget/remote/reader.go), `Budget.Release` and `Part` of
[budget.go](../../../internal/formats/nuget/remote/budget.go), `Converter` of
[catalog.go](../../../internal/formats/nuget/remote/catalog.go). R-ARCH-005, [Q-ARCH-1566](../architecture.md#q-arch-1566--what-a-remotes-fetch-reads-counts-against-the-replicas-memory).

Context: a remote's fill, its documents and a merge held what they read outside the replica's memory accounting. How much that is, the
stored size does not say: a hive may be gzip-coded.

| Option | For | Against |
|---|---|---|
| (a) A meter: each inflated byte twice, the text of the parts, each entry, the largest catalog entry's members once, each converted version (chosen) | Follows what is held whatever the document's shape | Constants to keep true |
| (b) A factor of the stored size before the read, as the formats with plain indexes do | One charge | A gzip-coded hive of a few hundred KB may inflate to 128 MiB; a factor for that would refuse every real one |
| (c) Leave it to the heap gate | Nothing to build | It sees the memory one GC cycle late |

**Choice:** (a), in steps of 256 KiB. A request without room waits up to 2 s and answers `503 server_busy` with `Retry-After: 1`; a merge
does so too and does not leave the member out, since the member did not fail. A member that is left out gives its charge back at once.
Measured once by hand (2026-12-23, plain JSON, the text itself counted in the charge alone):

| Document | Text | Held with its converted versions | Charged |
|---|---|---|---|
| 1,500 leaves of 4 KB | 6.1 MB | 9.1 MB | 15.8 MB |
| 30,000 leaves that name a version alone | 1.2 MB | 21.7 MB | 37.3 MB |
| 20 leaves of 20,000 unknown members each | 4.3 MB | 55.0 MB | 65.1 MB |

1,536 leaves over 24 pages are read and converted in 107 ms, 114 ms before. A search's answer (at most 8 MiB, Q-NUGET-90) and a mirror's
catalog and search documents are not charged. Test: `TestR_ARCH_005_WhatIsReadOfARegistrationIsCharged`.

### Q-NUGET-266 · A remote's symbol file is decided before it is asked for, and a global claim covers its routing name

Status: **Decided by the development agent on 2026-12-24** (package SRL-NUGETSYM-1, SR-106) — selected from the options below; it stands
until the owner objects. **Built:** `remoteSymbols` of
[handlers_symbols_serve.go](../../../internal/formats/nuget/handlers_symbols_serve.go), `claimedName` of
[host.go](../../../internal/formathost/host.go), `named` of [kept.go](../../../internal/files/kept.go). R-NUGET-015, R-NUGET-022,
R-REPO-023, R-REPO-025.

Context: a remote addressed directly handed a symbol request to the engine, which decides no permission and no claim. The refusal of a
claimed name asked for the package alone, and a symbol file belongs to none.

| Option | For | Against |
|---|---|---|
| (a) The handler decides `read` at the file's path; the host asks the refusal for the package or, where a path has none, for the routing name of `Classify` (chosen) | One rule for every format that derives a routing name, also in the listing form; a Debian pool file of an unusual name is covered too | A read without a package classifies its path once more |
| (b) The handler passes the routing name as the package | One file | An assembly name is no package ID (Q-NUGET-177, R-NUGET-013): a grant on `Acme.*` would read `acme.widgets.pdb`; Debian stays open |

**Choice:** (a). The refusal belongs where every road reads it, so it holds for the stored file as well: `/files/`, a deploy by checksum
and the item API treat it as a claimed package's (Q-REPO-739).

| Request on a remote | Answer |
|---|---|
| a file whose routing name a `global` claim covers | 404, no upstream request |
| a file whose routing name the format's name rule cannot fold, such as a key with a space in its file name | 404, as through a virtual repository (Q-REPO-123) |
| a file with neither a package nor a routing name | decided without a claim |

Only NuGet and Debian derive a routing name. Measured once on 2026-12-24: none of the 309,124 file names in the indexes of 40 public APT
archives has a routing name Debian's rule cannot fold, and none of the 138 PDBs of 56 nuget.org packages a file name that is no NuGet ID.
Tests: `TestR_NUGET_022_ARemotesSymbolFileIsDecidedBeforeItIsAskedFor`,
`TestR_REPO_023_ARemoteRefusesAFileOfNoPackageByItsRoutingName`, `TestR_REPO_023_AFileOfNoPackageIsKeptByItsRoutingName` (unit), and the
claim in `TestR_NUGET_022_ARemoteAsksItsSymbolServerAndAVirtualRepositoryItsMembers` (integration).

### Q-NUGET-13580 · /files/ through a virtual repository routes a symbol file by its routing name

Status: **Decided by the development agent on 2026-12-26** (package SRF-SYMBOLVIRT-1) — selected from the options below; it stands until
the owner objects. **Built:** `servingMember` of [properties.go](../../../internal/files/properties.go). Test:
`TestR_REPO_023_AVirtualRepositoryRoutesAFileOfNoPackageByItsRoutingName` (unit).

Context: the symbol server's road through a virtual repository asks claims, pin rules and patterns for the routing name of a symbol file
(Q-NUGET-177). `/files/` and the item API asked for the package alone, which a symbol file has none of, so a remote member's stored file
was served although a `members` claim of a local member covers its name.

| Option | For | Against |
|---|---|---|
| (a) Route by the package, else by the routing name (chosen) | One answer on both roads; a Debian pool file of an unusual name is covered too | A member's include and exclude patterns now decide such a file on `/files/` as well, as they do on the format's road |
| (b) Ask the claims alone for the routing name | The patterns stay out | A second rule beside the routing; a pin rule stays unread |

**Choice:** (a). A read of the member itself does not change. **Applied in the spec:** R-NUGET-022.

### Q-NUGET-267 · Of several files under one symbol key the one pushed first answers

Status: **Decided by the development agent on 2026-12-24** (package SRL-NUGETSYM-1, SR-113) — selected from the options below; it stands
until the owner objects. **Built:** `NuGetSymbolFiles` of
[nuget_symbols.sql](../../../internal/meta/postgres/queries/nuget_symbols.sql), `windows` of
[pdb.go](../../../internal/formats/nuget/symbols/pdb.go). R-NUGET-021.

Context: a key is looked up over every package of the repository. The newest version's file answered, so a later symbol package of another
ID replaced a file; and the checksum was compared after the first 100 rows, so enough foreign files hid the right one.

| Option | For | Against |
|---|---|---|
| (a) The symbol package pushed first answers, and the request's checksums are asked in the statement, before its bound (chosen) | A later push changes no answer; one assembly shipped in two packages keeps working; no table, no refusal | Who pushes a key first answers it ([H-5033](../../security/nuget-publish.md#h-5033--a-package-whose-own-assembly-names-another-packages-symbol-key-answers-it-first)) |
| (b) One package owns a key, and another's file is refused at indexing | Nothing is ambiguous | Refuses one assembly shipped in two packages; who comes first blocks the rightful package for good |
| (c) Write the gap down | No code | The checksum stays avoidable |

**Choice:** (a). Honest files under one key are the same build output, so it does not matter which version serves them. A Windows PDB has no
checksum to compare and passes, so it must not reach a Portable PDB's key: one of the age `FFFFFFFF`, which the key conventions keep for
Portable PDBs, is `unparseable`. Measured once on 2026-12-24: 20 symbol packages of much used nuget.org packages hold 89 PDBs, all Portable;
36 older packages with PDBs inside hold 37 Windows PDBs, of ages 1 to 44. Tests:
`TestR_NUGET_021_ALocalRepositoryServesTheFirstPushedFileTheChecksumsAdmit`, `TestR_NUGET_021_ABrokenPdbIsUnparseable` (unit),
`TestR_NUGET_021_ALaterSymbolPackageNeitherReplacesNorHidesAFile` (integration).

### Q-NUGET-34920 · A PDB is indexed only if an assembly of its package names it

Status: **Decided by the development agent on 2026-12-28** (package GAP-93, which narrows H-5033) — selected from the options below; it
stands until the owner objects. **Built:** `AssemblyIndexes` of [pe.go](../../../internal/formats/nuget/symbols/pe.go), `assemblies` of
[symbols_assemblies.go](../../../internal/formatdata/nuget/symbols_assemblies.go), `publishNamed` of
[symbols.go](../../../internal/formatdata/nuget/symbols.go). R-NUGET-021.

Context: a symbol package could hold a PDB of any name and any GUID, and nothing compared it with the package it was pushed for.

| Option | For | Against |
|---|---|---|
| (a) Index a PDB only if an assembly of its version's `.nupkg` names its GUID and age (chosen) | A key is served only beside a published version whose assembly leads to it, which is listed and scanned; the log and a metric name symbols of another build | Two packages that each ship such an assembly still share the key ([H-5033](../../security/nuget-publish.md#h-5033--a-package-whose-own-assembly-names-another-packages-symbol-key-answers-it-first)) |
| (b) (a), and the PDB's checksum equals the one the assembly states | Tells a PDB of another build with the same GUID | One more way to refuse a real package |
| (c) One package owns a key | Nothing is ambiguous | Declined in [Q-NUGET-267](#q-nuget-267--of-several-files-under-one-symbol-key-the-one-pushed-first-answers): one assembly is shipped in two packages |
| (d) Record the keys of every assembly at its push; the first package owns the key | Settled before the symbols come | Every push reads every assembly, a table of its own; the second package with the same assembly loses its symbols |
| (e) Answer no file where several differ and the request names no checksum | Never another build's file | A later push would hide a file, which Q-NUGET-267 rules out |
| (f) Write the gap down | No code | A key says nothing of the package that serves it |

**Choice:** (a), in the indexing job: an assembly is a compressed member of the `.nupkg`, and the push answers before the indexing as it did.
The GUID and the age are compared, which are the key; the file name is not, since a build step may rename a PDB. One PDB that no assembly
names ends the whole symbol package, as one that cannot be parsed does. An assembly that cannot be read names nothing. Measured once on
2026-12-28 with this reader: of 40 much used package IDs of nuget.org 20 have a symbol package, and each of their 88 PDBs, all Portable, is
named by the assembly at its own path. No Windows PDB was among them. Tests:
`TestR_NUGET_021_AnAssemblyNamesThePdbADebuggerAsksFor`, `TestR_NUGET_021_ABrokenAssemblyNamesNothing`,
`TestR_NUGET_021_APdbIsPublishedOnlyIfAnAssemblyOfItsPackageNamesIt`, `TestR_NUGET_021_AReadTheStoreFailedDecidesNothing`,
`TestR_NUGET_021_TheAssembliesOfAPackageNameABoundedNumberOfPdbs` (unit),
`TestR_NUGET_021_APdbNoAssemblyOfItsPackageNamesIsNotIndexed` (integration).

### Q-NUGET-930 · A dependency group's framework that holds a separator is refused at the push

Status: **Decided by the development agent on 2026-12-25** (package SRL-NUGETDEPS-1, SR-243) — selected from the options below; it stands
until the owner objects. **Built:** `checkFramework` of [publish.go](../../../internal/formats/nuget/publish.go), called through
`checkDependencies` by `readLocal` and by the copier ([copy.go](../../../internal/formats/nuget/copy.go)). R-NUGET-005, R-NUGET-041.

Context: a v2 entry's `Dependencies` joins `<id>:<range>:<framework>` with `|`. The ID and the range were checked at the push, the
framework was not, so a framework with separators in it told a v2 client of dependencies the registration and the package page do not show.

| Option | For | Against |
|---|---|---|
| (a) Refuse such a framework at the push (chosen) | All three parts of the joined text are checked where a local package enters | A remote's entry can still carry such text, written by its own upstream |
| (b) (a), and leave such parts out when the property is written | The writer is right whatever row it is given | It drops a dependency silently, which is itself a difference between two views |

**Choice:** (a). A framework tools write (`net8.0-windows7.0`, `.NETFramework,Version=v4.8`, `portable-net45+win8`) holds none of these
characters. A push, an upload and a reindex read a package with `readLocal`; a copy out of a remote's cache does not read it again, so the
copier checks the stored dependency groups; the API's list of a copy's codes and the copy dialog name this refusal and that of a legacy ID. A
remote's upstream writes its whole answer and gains nothing. Tests:
`TestR_NUGET_005_PackagesThatBreakTheRulesAre400`, `TestR_NUGET_005_TheFrameworksToolsWriteAreAccepted`,
`TestR_NUGET_005_ACopyOfARemotesVersionIsHeldToTheFrameworkRuleOfAPush` (unit), and a step of
`TestR_STOR_019_ANuGetVersionIsCopiedAndMovedAsAPushDecides` (integration).

### Q-NUGET-3840 · The answers a v2 search page is filled from are read within 64 MiB together

Status: **Decided by the development agent on 2026-12-25** (package GAP-49, which closed H-4283) — selected from the options below; it
stands until the owner objects. Code: `maxV2SearchBytes` and `askV2Upstream` of
[search_v2.go](../../../internal/formats/nuget/search_v2.go), `Budget.V2Search` of
[v2feed.go](../../../internal/formats/nuget/remote/v2feed.go). Tests: `TestR_NUGET_045_ALargeV2SearchAnswerIsRead`,
`TestR_NUGET_045_TheAnswersOfASearchAreReadWithinOneBudget`.

Context: each of the at most 8 answers of a page was read within 8 MiB (Q-NUGET-90). PSResourceGet asks for 6,000 entries by tag, and the
PowerShell Gallery answers in one page at about 6.9 KB an entry [V-live, 2026-12-19]: from some 1,200 entries on, `Find-PSResource -Tag`
showed only what the remote held.

| Option | For | Against |
|---|---|---|
| (a) 64 MiB for a page over all its answers, charged to the memory guard (chosen) | A whole page of 6,000 entries, about 41 MB, fits; 8 answers of 8 MiB were 64 MiB before, so a page's worst case stays | A busy replica can refuse such a search with `503` |
| (b) 32 MiB an answer | Smaller | About 4,800 entries: the popular tags still fail, and 8 answers are 256 MiB |
| (c) Read as a stream, entry by entry | Holds only the entries kept | The engine holds the answer whole anyway (Q-ARCH-270), and the kept entries are most of it |

**Choice:** (a). What an answer holds is charged before it is read and given back with the page (R-ARCH-005). An answer above
`proxy.query_cache_bytes` (8 MiB) is not kept: the next search asks the upstream again. A v3 search keeps its 8 MiB (Q-NUGET-90): its
pages are small. **Applied in the spec:** R-NUGET-045.

### Q-NUGET-8150 · The total of a search through a virtual repository stays an estimate and says what it counts

Status: **Decided by the development agent on 2026-12-26** (package SRF-NUGETCOUNT-1) — selected from the options below; it stands until the
owner objects. Code, unchanged: `runVirtualSearch` of [search_virtual.go](../../../internal/formats/nuget/search_virtual.go).

Context: `totalHits` of R-NUGET-018 step 6 can be higher than the packages the pages list, and the page did not say when, nor that a search
for the count alone is such a case. Two local members share one package, and a claim keeps a second one of the later member away [V-run]:

| Request | `totalHits` | Packages the pages list |
|---|---|---|
| `take=20` | 1 | 1 |
| `take=1` | 2 | 1 |
| `take=0`, or a `skip` at or beyond the window | 3 | 1 |

| Option | For | Against |
|---|---|---|
| (a) Keep the estimate and say what it counts (chosen) | No cost per search; an over-count does not break the choice to load more | A client that shows the number shows too many |
| (b) An exact count | The number matches the pages | Needs every member's whole list for every search; an upstream does not give its own |
| (c) Count only what the merge found when the members only count | Never too high | `take=0` answers 0 for a query that has results |
| (d) Remove the duplicates of the local members with a join | Exact for a virtual repository of local members, but for claims and pin rules | A second query for one number; a remote member stays estimated |

**Choice:** (a). **Rationale:** the number is too high at worst, and never tells of a package the caller may not read. **Applied in the spec:**
R-NUGET-018 step 6. What stays open is
[H-5105](../../security/nuget-virtual.md#h-5105--a-virtuals-search-can-count-more-packages-than-its-pages-show).

### Q-NUGET-20170 · A restore repeats NuGet's listing and deprecations in their order

Status: **Decided by the development agent on 2026-12-27** (package GAP-3) — selected from the options below; it stands until the owner
objects. **Built:** the entries of `SetListed` and `SetDeprecation` in [store.go](../../../internal/formatdata/nuget/store.go); `decodeMark`
of [journal_marks.go](../../../internal/formatdata/nuget/journal_marks.go). Tests: unit
`TestR_HA_054_AnEntryOfNoMarkIsSkipped`; integration `TestR_NUGET_033_APostRestoreShowsEveryVersionAsTheSourceDid`.

Context: `package.metadata_changed` was in no journal. A version unlisted after the backup was listed again after the restore, and a
deprecation was gone. NuGet's other entries decide a number as a set, free of their order (Q-NUGET-112); a listing that changes back and
forth has only its last value.

| Option | For | Against |
|---|---|---|
| (a) An entry per act with the version's digest, repeated in order, on a live version alone (chosen) | npm's rule for its tags ([Q-NPM-14280](npm.md#q-npm-14280--a-restore-repeats-npms-dist-tags-and-deprecations-act-by-act)); touches no number, so Q-NUGET-112 stays whole | One journal object per act; a signed entry with a later time decides the listing |
| (b) Only the narrowing acts, unlist and deprecate | A made-up entry can only narrow | A version relisted after the backup ends unlisted wherever it was unlisted and relisted after it |
| (c) Not journaled | Nothing to build | A version unlisted because it is broken is offered again |

**Choice:** (a). The event is shared by every format that marks a version, and so are its entry and its handler
([Q-HA-63450](../ha-and-helm.md#q-ha-63450--one-handler-repeats-the-marks-of-every-format)).
**Applied in the spec:** R-NUGET-033, R-OPS-014, R-HA-054, H-4725.

### Q-NUGET-27240 · A package ranks by the latest version the caller may read

Status: **Decided by the development agent on 2026-12-27** (package GAP-19) — selected from the options below; it stands until the owner
objects. **Built:** `NuGetSearchScan` of [nuget_search.sql](../../../internal/meta/postgres/queries/nuget_search.sql), `searchScan` of
[search.go](../../../internal/formatdata/nuget/search.go). Test: integration
`TestR_NUGET_010_AHiddenVersionDecidesNeitherThePlaceNorTheID`.

Context: the scan of Q-NUGET-74 tests the terms per version but ranked a package by its latest visible version, whether or not the caller
may read it. The versions of one package rank differently where a phrase meets the words of the ID, which follow the casing a version
declares. The statement can leave out most versions the caller may not read (Q-API-489), but not all: a rule with a version range, a rule
without pre-releases and a remote's delivery rules are decided in Go.

| Option | For | Against |
|---|---|---|
| (a) The statement gives a candidate one row per rank its versions have; the format keeps the row whose rank is that of the latest version the caller may read (chosen) | Exact for every caller; the order stays the statement's, so the scan still arrives in batches and holds one page | A package whose versions rank differently is read, and counted against the bound of Q-NUGET-76, once per rank (five at most) |
| (b) The rank of the latest version the statement holds | One row per package | Right only where the statement decides every version |
| (c) The format sorts the candidates | One row per package | Every candidate is held until the last has arrived |

**Choice:** (a). Almost every package has one rank, so almost every candidate is one row as before.
**Applied in the spec:** R-NUGET-010, Q-NUGET-74.

### Q-NUGET-27250 · A search shows the ID as the latest version the caller may read declares it

Status: **Decided by the development agent on 2026-12-27** (package GAP-19) — selected from the options below; it stands until the owner
objects. **Built:** `NuGetSearchPage` and `NuGetSearchVersions` of
[nuget_search.sql](../../../internal/meta/postgres/queries/nuget_search.sql). Test: as Q-NUGET-27240.

Context: a result showed the package's display name, the casing of the first version ever stored (Q-NUGET-5), also to a caller who may not
read that version and after it was deleted. Every other member of a result comes from the latest version the caller may read.

| Option | For | Against |
|---|---|---|
| (a) The declared ID of the latest visible version the caller may read, for every caller (chosen) | One source for the whole result; a corrected casing shows with the next release; nothing is stored or recomputed | One release in another casing changes how the search writes the package |
| (b) That ID for a caller who reads some versions, the display name for the others | Nothing changes for most callers | The same package under two rules |
| (c) The display name derived again at every push, unlist and delete | One name on every screen | A write per change, and still a name of a version some callers may not read |

**Choice:** (a). The objection of Q-NUGET-5 to the highest version's casing was the recomputation of a stored value; here none is stored.
**Applied in the spec:** R-NUGET-003, R-NUGET-010, R-NUGET-011, Q-NUGET-5.

### Q-NUGET-27260 · An upstream's vulnerability page leaves out the internal names through a virtual repository

Status: **Decided by the development agent on 2026-12-27** (package GAP-19) — selected from the options below; it stands until the owner
objects. **Built:** `withoutInternal` of [vuln_upstream.go](../../../internal/formats/nuget/vuln_upstream.go), `VulnPageNarrowed` of
[remote/vulnerabilities.go](../../../internal/formats/nuget/remote/vulnerabilities.go), `wireAudits` of
[wire_vuln_audits.go](../../../internal/app/wire_vuln_audits.go). Tests: unit `TestR_NUGET_023_APageLeavesOutTheInternalNames`,
`TestR_NUGET_023_TheInternalNamesAreAnsweredWhileTheScanningIsOff`; integration
`TestR_NUGET_023_TheUpstreamsVulnerabilityInformationThroughARemoteAndAVirtual`.

Context: Quader's own page withholds the names the claims of the repository reach (R-VULN-010); an upstream's page was served as stored.
The mode `upstream` is the default while the scanning is off, and the claims rule was wired only while it is on.

| Option | For | Against |
|---|---|---|
| (a) The rule of R-VULN-010 for the repository the client addressed, applied when the page is served, with the scanning on or off (chosen) | One rule for both modes; a new claim holds for the next request; the stored page stays the upstream's | The page is read and written again per request through a virtual repository |
| (b) Applied when the page is stored | Once per page | A remote's page serves many virtual repositories with different claims; a later claim would need a new fetch |
| (c) Any claim of the installation withholds, through a remote too | A local repository beside a remote as a second source is covered | Against [Q-VULN-301](../vulnerability-scanning.md#q-vuln-301--a-claimed-name-is-withheld-only-from-the-audits-that-reach-the-claiming-repository): through a remote the name is the public package |

**Choice:** (a). The `ETag` is that of the stored page and the names left out, so it changes when a claim changes the page and not
otherwise. `@updated` stays the upstream's: a client that compares it alone sees a changed claim with the upstream's next page.
**Applied in the spec:** R-NUGET-023, [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-010.

### Q-NUGET-42900 · A guarded lookup of a v2 ID held in part answers the held pages and says that they are a part

Status: **Decided by the development agent** on 2026-12-28 (GAP-71b); it stands until the owner objects. **Built:** `v2CataloguePages` of
[catalogue_v2.go](../../../internal/formats/nuget/catalogue_v2.go), `discover.ErrWithheld` and `PackageInfo.HeldPart` of
[catalogue.go](../../../internal/mirror/discover/catalogue.go), the note `guardedPart` of
[upstream_catalogue_api.go](../../../internal/api/v1/upstream_catalogue_api.go), `upstreamPackageNoteText` of
[upstream-package.ts](../../../web/src/app/features/repositories/upstream/upstream-package.ts). Tests:
`TestR_NUGET_035_ALookupOnAV2UpstreamReadsThePagesTheRemoteHolds` (unit), `TestR_NUGET_035_AGuardedLookupOfAV2IDReadsThePagesTheRemoteHolds`
(integration), one case of `remote-upstream.spec.ts`; the render `repository-npm-remote-upstream-refused` in the state `guarded-part`.

Context: a v2 feed is stored page by page. Where a read broke off between two pages, the remote holds the first pages only. The lookup of
an ID the search guard withholds read them, was refused the request for the next page, and answered as if the remote held nothing.

| Option | For | Against |
|---|---|---|
| (a) Answer the versions of the held pages before the gap, with a note of its own, `guardedPart` (chosen) | The reader sees what is stored and that it is not all; nothing goes to the upstream | One note and one sentence more |
| (b) The same with the note `guarded` | No new code | "The versions are those the repository holds" reads as the whole list |
| (c) Also read held pages behind the gap | A few versions more | Only the page before names a page's address, so the page behind a gap is not found from what is held |
| (d) Nothing held, as before | Nothing to build | A repository full of an ID's versions says that it holds none |

**Choice:** (a). `total` counts the versions of the part. A held page is as fresh as the remote's last read. A lookup nobody withholds asks
the upstream for the missing page, as before; one whose upstream fails still fails. **Applied in the spec:** R-NUGET-035,
[remote-curation.md](../remote-curation.md) R-CUR-008 and R-CUR-009, [api-and-ui.md](../api-and-ui.md) Q-UI-2142.

### Q-NUGET-52770 · NuGet's reader charges what it keeps of a package's entries itself

Status: **Decided by the development agent on 2026-12-31** (package SRF-OWNREADERS-1) — selected from the options below; it stands until
the owner objects. Built: [charge.go](../../../internal/formats/nuget/nupkg/charge.go), `Open` and `Inspect` of
[nupkg.go](../../../internal/formats/nuget/nupkg/nupkg.go). Tests (unit): `TestR_NUGET_005_TheReaderChargesWhatItKeepsOfTheEntries`,
`TestR_NUGET_005_AnEntryKeepsNeitherExtraFieldNorComment`, `TestR_NUGET_005_EveryReadOfAPackagePassesTheGuardsRefusalOn`; kit check 6.

Context: NuGet reads a package with a reader of its own, at a push, a symbols push, a remote's fill, and for an icon, a licence or a README.
[Q-ARCH-169330](../architecture.md#q-arch-169330--what-an-archive-reader-keeps-of-the-entries-is-charged-while-it-reads) charges what
the shared readers keep.

| Option | For | Against |
|---|---|---|
| **(a) The charge in NuGet's reader (chosen)** | Every package that is read today is read tomorrow | The charge stands in one place more |
| (b) The shared zip reader in its place | One reader | It has other rules for names, other reasons for a refusal and no setting for the entries: it refuses packages NuGet's clients install |

**Choice:** (a), in steps of 64 KiB: the entries by the number the end record names, then the names as they are read. What only the
opening needs, the records with their extra fields and comments, is given back when the archive is open, and nothing of the two is kept.
What the archive keeps is held until the request ends, since the push and the fill hand it on to their commit; a refused package gives
it back at once. A job gives it back package by package ([Q-ARCH-179560](../architecture.md#q-arch-179560--every-process-that-runs-jobs-has-a-memory-guard)). The guard's refusal passes every road as it is: no 400, no
judgement of an upstream's package.
**Applied in the spec:** R-NUGET-005, Q-ARCH-1080, Q-ARCH-169330.

### Q-NUGET-66200 · A package's headers are held to each other by the shared zip reader's rule

Status: **Decided by the development agent on 2026-12-31** (package SRF-NUPKGSIZE-1) — selected from the options below; it stands until the
owner objects. Built: `ZipMember.HeadersAgree` and `ZipEncrypted` of [zip.go](../../../internal/formats/untrusted/zip.go), called by
`checkLocal` of [scan.go](../../../internal/formats/nuget/nupkg/scan.go). Test (unit): `TestR_NUGET_005_TheHeadersOfAnEntryAgree`.

Context: a zip states the method and the sizes of a file in its central directory and again beside the file, and what unpacks by the one
and what unpacks by the other must see the same package
([Q-ARCH-7331](../architecture.md#q-arch-7331--the-shared-zip-reader-refuses-a-member-with-two-sizes),
[Q-ARCH-20740](../architecture.md#q-arch-20740--the-shared-zip-reader-refuses-a-member-whose-headers-or-data-descriptor-disagree)). NuGet
reads its packages with a reader of its own ([Q-NUGET-52770](#q-nuget-52770--nugets-reader-charges-what-it-keeps-of-a-packages-entries-itself)).

| Option | For | Against |
|---|---|---|
| **(a) The shared reader's rule as one function that both readers call (chosen)** | One rule, one sentence for a refusal | The shared package exports a type for it |
| (b) The same rules written into NuGet's reader | Nothing exported | Two tables of rules that can part |
| (c) The shared reader in place of NuGet's | One reader | It refuses packages NuGet's clients install (Q-NUGET-52770) |

**Choice:** (a). It holds wherever a package is opened: a push and a symbols push answer 400, a remote's fill stores nothing, a reindex
leaves a stored package out as unreadable (R-NUGET-025), and the icon, licence file and README of such a package are not read. A stored
package is served on. Of 53 packages and symbol packages from nuget.org and the SDK on the development machine none is refused
[V, 2027-01-01]; none of them has a data descriptor. A file with one costs one read more.

**Applied in the spec:** R-NUGET-005 step 1, [architecture.md](../architecture.md) R-ARCH-028.

### Q-NUGET-66230 · The version page says what became of a symbol package; the push does not refuse it

Status: **Decided by the development agent on 2027-01-01** (package SRF-NUGETSYMBOLWHY-1) — selected from the options below; it stands
until the owner objects. Built: `NuGetViewDetails` of [nuget_view.sql](../../../internal/meta/postgres/queries/nuget_view.sql),
`describeMetadata` of [view.go](../../../internal/formats/nuget/view.go), the fact **Symbols** of
[package-version-view.html](../../../web/src/app/views/packages/package-version-view.html). Tests (integration, `nuget`):
`TestR_NUGET_020_ASymbolPushIsStoredLinkedAndQueuedForIndexing`, `TestR_NUGET_021_APdbNoAssemblyOfItsPackageNamesIsNotIndexed`.

Context: a symbol push answers 201 once the package is stored; a job reads its PDBs afterwards (Q-NUGET-11) and may find one it cannot
serve, or one that another symbol package of the repository serves already (Q-NUGET-267). Who pushed it learns the outcome somewhere.

| Option | For | Against |
|---|---|---|
| **(a) The version's metadata carries the outcome, and its page says it (chosen)** | Said where the symbol server's address stands; the page reads again by itself while the job has not finished (R-UI-213) | The client that pushed sees 201 |
| (b) The push refuses what the job would refuse | The client sees it at once | The push reads every PDB and assembly before it answers, which Q-NUGET-11 keeps out of the request |
| (c) A notification to who pushed | It reaches the person | Nothing on the page for anyone else who looks for the symbols |

**Choice:** (a). The member `symbols` holds `state` (`waiting`, `served`, `refused`), the `reason` of a refused one (the `index_error`
of R-NUGET-021), and of a served one `files` and `hidden`, the number of its symbol files and of those a symbol package of the same
package, pushed earlier, answers for. Symbol packages of other packages are not looked at: who reads this version may not be allowed to
read them.

**Applied in the spec:** R-NUGET-038, R-NUGET-021.

### Q-NUGET-66240 · One version of a v2 upstream is read from its own entry, the feed only where there is none

Status: **Decided by the development agent on 2026-12-31** (package SRF-V2FEEDPAGES-1) — selected from the options below; it stands until
the owner objects. Built: `entryFor` of [remote_v2_entry.go](../../../internal/formats/nuget/remote_v2_entry.go), called by
`BeforeArtifact` and `v2RemoteVersion`. Tests: `TestR_NUGET_045_AFetchOfOnePackageAsksForItsEntryAlone`,
`TestR_NUGET_045_AFilterThatFixesOneVersionAsksForItsEntry` (unit),
`TestR_NUGET_045_ARemoteOfAV2Upstream` (integration).

Context: the galleries page the feed of an ID by 40 or 100 entries and limit the requests of one address (H-4199). A pinned install asks
about one version: its digest before the package is fetched, `Packages(Id,Version)`, which the v2 protocol has for it, and a `$filter` of
`FindPackagesById()` that names the ID and one version with `eq`.

| Option | For | Against |
|---|---|---|
| **(a) The page that names it where the remote holds one, else the upstream's entry of the version; the feed where the upstream has none (chosen)** | One request, whatever number of versions the ID has | One more kind of stored document; a remote that is asked for pinned versions alone reads no feed, so it learns that the upstream withdrew a version once something reads the ID's versions (R-REPO-079) |
| (b) The feed, ended at the page that names the version | No new document | The galleries' order decides the number of requests; the two latest flags need the rest |
| (c) The feed, whole | The flags decided over every version | One request a page before the first byte of a package |

**Choice:** (a). The feed follows an answer that says that the upstream has no such entry or does not serve the question: a `404` or
`410`, another status that refuses the request itself or leads nowhere (a `3xx`, a `4xx` other than `401`, `403`, `408` and `429`, a
`501`), and an answer that cannot be that version's entry: of another media type, above 2 MiB, behind a redirect Quader does not follow,
or not the entry of the ID and the version asked for. It does not follow a rate limit, a refused credential or a server's failure, which
the feed's requests would only meet again; a page past its period answers then, within `cache.maxStaleSeconds` (R-REPO-029). The
caller's read, the exposure and the delivery rules are decided before the first request, so a version hidden from the caller is asked of
nobody. A virtual repository's merge reads its members' feeds (R-NUGET-047).

*Amended on 2027-01-02 (SRF-V2LATESTFLAGS-1):* where an exposure or the delivery rules narrow the ID's versions, a latest flag the
upstream states as false is decided over the feed, of the versions the request may see (R-NUGET-041). Such a question costs the feed
beside the entry, and fails where the feed cannot be read; one about a version the upstream states as the latest by both flags costs the
entry alone. Test: `TestR_NUGET_041_OneVersionHasTheLatestFlagsTheListGivesIt` (unit).

*Amended on 2027-01-02 (SRF-V2FRESHPIN-1):* a version that no page of a feed held whole and within its period names is asked of the upstream
by its entry, since it may be published after the feed was read. The entry is kept for `cache.metadataTtlSeconds` and its `404` for
`cache.notFoundTtlSeconds` (R-REPO-028), so a version nobody has costs one request a period, and the feed is not read again for it. Where the
entry cannot be had (a rate limit, a failure, a caller who may not fill), the answer is the held feed's: no such version, or the one the
remote stores. Tests: `TestR_NUGET_045_AVersionTheHeldFeedDoesNotNameIsAskedOfTheUpstream` (unit),
`TestR_NUGET_045_ARemoteOfAV2Upstream` (integration).

**Applied in the spec:** R-NUGET-045.

### Q-NUGET-66300 · A mirror reads a catalog within 200,000 pages and 5,000 items a page, entry by entry

Status: **Decided by the development agent on 2027-01-01** (package SRF-NUGETMIRROR-1) — selected from the options below; it stands until
the owner objects. **Built:** `CatalogIndex`, `CatalogPage`, `SearchIDs` and `SearchHits` of
[discovered.go](../../../internal/formats/nuget/remote/discovered.go), `ReadListing` of [listing.go](../../../internal/formats/untrusted/listing.go).

Context: a mirror that finds its IDs in the catalog or the search reads the index, its pages and the search's answers, each within 32 MiB
(Q-NUGET-108).

| Option | For | Against |
|---|---|---|
| **(a) 200,000 pages of an index, 5,000 items of a page, 5,000 packages of a search answer (chosen)** | With nuget.org's 550 items a page that is 110 million records; an entry past a bound is refused before it is decoded; of an index only the pages after the cursor are kept; a feed of static files that answers all its packages at once is listed | A feed past the bound cannot be mirrored by its catalog; its `listing` and `names` stay. One whose search answers more than 5,000 packages at once has `names` alone |
| (b) The 32,768 of a registration for all | One number | An index has no paging: a feed of 18 million records would be past it for good |
| (c) The 32 MiB alone | No number to keep | The number of entries stays the upstream's |

**Choice:** (a). What is read is charged to the memory guard: a document while it is read, the pages kept of an index until the call is
answered.

A listing asks for 1,000 packages and takes what comes within the bound. An answer of more rows than can follow the cursor that begins with
the same row as the first one is the whole listing of a feed that reads neither `take` nor `skip`: the rows from the cursor on are taken,
and its last row ends the pass (`place` of [mirror_listing.go](../../../internal/formats/nuget/mirror_listing.go)). **Applied in the spec:**
the section "Mirror discovery" (Methods, Bodies, Cursor), Q-NUGET-106.

**The search of the upstream catalogue** (R-NUGET-035) reads its answer the same way: it takes the hits it asked for and passes what the
answer lists beside them, so an answer longer than asked for is cut and not refused. Of a feed that answers all it has to every page it
takes the page's part. The feed of a v2 upstream is read whole, within 8 MiB inflated and 6,000 entries, and cut in the same way
(`v2Search` of [catalogue_v2.go](../../../internal/formats/nuget/catalogue_v2.go)). Its charge is given back with the answer, and without room the call answers `503 server_busy`. The searches of the
other formats that ask their upstream with a JSON request read it by the same function (Ansible, Cargo, Composer, npm, OCI, pub, RubyGems,
VS Code extensions) or by their own walk (Hugging Face); one whose upstream takes no number of hits reads as many as its window. **Applied
in the spec:** R-NUGET-035,
[R-CUR-008](../remote-curation.md#r-cur-008--the-catalogues-calls-no-cache-fill-a-budget-of-their-own-short-caching-bounds).

### Q-NUGET-81120 · A page of a v2 feed is reduced when it is read, and the bound counts what is kept

Status: **Decided by the development agent on 2027-01-02** (package SRF-V2FEEDBIG-1) — selected from the options below; it stands until
the owner objects. **Built:** `V2Bounds`, `V2Feed` and `keptTags` of [v2bounds.go](../../../internal/formats/nuget/remote/v2bounds.go),
`v2Reader` of [remote_v2.go](../../../internal/formats/nuget/remote_v2.go), `Filter.OneVersion` of
[filter.go](../../../internal/formats/nuget/odata/filter.go). Tests: R-NUGET-045's acceptance criteria.

Context: the PowerShell Gallery tags a module with a word for each of its commands, in the entry of every version. Every reader of an ID's
feed (the v2 answers, the v3 documents, a virtual repository's merge, a mirror's plan, the catalogue) needs all versions and few of an
entry's properties.

| Option | For | Against |
|---|---|---|
| (a) The feed whole, within a higher bound | Every tag in every answer | What a question holds in memory grows with what the upstream writes |
| **(b) A page is reduced to what Quader serves and decides by when it is read, one page in memory at a time; the bound counts what is kept (chosen)** | Right for every reader; unchanged pages are read once | A list of versions shows a module without the words of its commands |
| (c) The client's question passed to the upstream | Little to read | The upstream knows neither the delivery rules nor the exposure nor what is held here alone, so its newest version may be the wrong one |
| (d) The newest pages only | A bounded number of requests | A list that is cut reads as versions the upstream withdrew (R-REPO-079) |

**Choice:** (b).

| | Rule |
|---|---|
| Bounds of an ID | 1,024 pages; 32 MiB a page and 256 MiB over them as sent; 32,768 entries and 32 MiB of what is kept. Past the bytes of a page, of the pages or of what is kept: `502 upstream_item_too_large` with that bound |
| Kept tags | up to 8 KiB as written; of longer ones every word but those beginning with `PSCommand_`, `PSCmdlet_`, `PSFunction_` or `PSDscResource_`. Quader decides nothing by these four; a package's kind is read from `PSModule` and `PSScript` (R-NUGET-048) |
| The kept page | in the replica's rendition cache, per repository and ID by the page's digest and the upstream's address, the same for every caller: read, exposure and rules are decided over it. A mirror's plan, the catalogue and a screen's renewal reduce page by page and keep none |
| One version | where the answer is one entry and its page lost tags, the upstream's entry of that version answers (Q-NUGET-66240), else the kept one. A list, a virtual repository's merge and the fetch of a package ask for none |
| One version by `$filter` | `NormalizedVersion eq` or `Version eq` in the outermost conjunction is asked as `Packages(Id,Version)`, unless the filter names a latest flag, which is decided over all versions |

**Applied in the spec:** R-NUGET-045, Q-NUGET-237, Q-NUGET-66240.

## What this does not cover

### H-2891 · A reader fix does not reach a remote's cached NuGet packages

The reindex re-parses the stored packages of a local repository only (Q-NUGET-182): the endpoint answers `400` for a remote repository,
and a remote's fill keeps the row of a version it recorded already when it fetches the package again, also after the file was evicted
([remote_fill.go](../../../internal/formats/nuget/remote_fill.go) `commitFill`). A fix of the package reader therefore reaches a
remote's cached version only once the version is deleted from the remote and fetched anew. Dormant today: no installation is in use. Real once a release fixes the reader in a way that changes what a cached
package's registration, search entry or classification says.

### H-1682 · Visual Studio was not run against the embedded files

The routes are held by unit tests, the kit and one integration case (R-NUGET-024's acceptance criteria). The client that shows them, the
Visual Studio package manager (the icon of a search result, the license link and the README of a version, `ReadmeUriTemplate/6.13.0`
from NuGet 6.13), was not run: Visual Studio runs on Windows only and is not in the end-to-end images. The license was read on
2027-01-02 by what runs elsewhere, against a local repository that is not public: NuGet's client library (`NuGet.Protocol` of the .NET
SDK 10.0.403) gives the `licenseUrl` of a package with a license file as Quader's address `…/<id>/<version>/license`, which answers the
text as `text/plain` to the feed's credential and to a browser signed in to Quader, and 401 to a caller without either; for a license
expression it gives `https://licenses.nuget.org/<expression>`. Chocolatey 2.8.0 prints the same address (`choco info`), and
`dotnet package search` prints no license. The icon and the README were not read by a client.
`dotnet restore`, `dotnet add package` and `nuget.exe restore` read the package itself and never ask for these routes, by the client's
documented resources; that was not checked against a request log. The manual check of R-NUGET-024's first criterion is not recorded.
The end-to-end set of NuGet asks the README route for a package `dotnet pack` built with its README file and expects 200 (its status
only, `TestNuGetVisibility_R_AUTHZ_034` in [nuget_visibility_test.go](../../../test/e2e/nuget_visibility_test.go)); that leg was not run
for this change on the development machine.

### H-2855 · Visual Studio and WinDbg were not run against the symbol server

dotnet-symbol, the debugger tool of .NET on Linux, runs against a local repository on every change of NuGet's code
(`TestNuGetSymbolsDotnetSymbol`) and was run once against a local, a virtual and a remote repository with nuget.org's live symbol
server behind it (R-NUGET-021, R-NUGET-022): it sends one key shape, `<file>/<index>/<file>`, and a PAT as Basic. Visual Studio and
WinDbg run on Windows only, and no machine of this project runs Windows (the rows Windows and Manual of R-NUGET-027, Q-NUGET-72). Not
known therefore: whether Visual Studio answers the Basic challenge of a symbol location or needs its credential some other way, which
requests their symbol client sends beyond the key and the `.pd_` and `file.ptr` probes (every other shape answers 404), and the manual
check of R-NUGET-021's last criterion. Live today for anyone who debugs against a private repository in Visual Studio or WinDbg; a
repository anyone may read needs no credential.

### H-35 · Cached NuGet packages are not checked against an upstream digest

Until R-NUGET-029 (P1) ships, and afterwards for upstreams without catalog leaves, a remote
repository stores the `.nupkg` bytes the upstream sends over TLS without comparing them with any
announced digest: NuGet v3 package metadata carries none. A compromised upstream or upstream CDN
therefore poisons the cache for every consumer, and R-REPO-041's rule that keeps cached artifacts
immutable cannot detect a changed package either. Clients that enforce signature validation
(`signatureValidationMode="require"` with trusted repository certificates) or lock files with
content hashes still detect the change on their side.

### H-36 · A package's signature does not decide whether it is stored or served

Quader keeps author and repository signatures inside packages untouched, verifies and shows them
([signatures.md](../signatures.md) R-SIG-029), and by that refuses nothing: a local repository accepts an unsigned or wrongly signed
package from anyone who passes `deploy` and ownership for the ID, and a remote serves what its upstream sends, unless the repository's
gate of stage 3 is on ([signatures.md](../signatures.md) R-SIG-061 to R-SIG-068), a detail setting that is off by default and serves a
`.nupkg` only on an author's signature an accepted anchor knows, never on nuget.org's countersignature alone, and a `.snupkg` on its own
signature or on that of the `.nupkg` of the same id and version. Live today for every NuGet repository whose gate is off. Quader offers no repository signing and no repository signatures resource
(PKG-NUGET-052, Q-SIG-36); a client's own trust decisions about signers stay its configuration.

### H-50 · A restore revives NuGet versions deleted after the backup's snapshot and can free lost version numbers

Stage: `quader backup restore` ([backup-and-restore.md](../backup-and-restore.md) R-BAK-021) and
platform restores ([ha-and-helm.md](../ha-and-helm.md) R-HA-025), where the journal replay of
R-HA-054 and R-NUGET-033 does not run or misses an entry. With the entries, a version deleted after the
snapshot goes into the trash can again (Q-NUGET-259).

**Revived versions.** Subject: every local NuGet repository; versions deleted or moved away after the
snapshot or restore point whose journal entry the replay never sees: the first three cases below, or an entry
the holder of the runtime object-store credential removed. Every principal with `read` on the ID can
download such a version again, and nothing reports it. What makes it real: a version that was deleted
because it was malicious or contained a secret.

**Free version numbers.** Subject: every local NuGet repository; versions published after the
snapshot whose journal entry the replay never sees. Their numbers carry no tombstone after the
restore, so a rebuild can publish other bytes under a number that clients already resolved, which
Q-NUGET-6 exists to prevent.

Live in four cases (R-NUGET-033):
- a restore with `--skip-revocation-journal`, which [backup-and-restore.md](../backup-and-restore.md)
  R-BAK-024 provides for the disaster in which the source bucket, and with it the journal, is gone,
  one of the disasters a backup exists for;
- an installation that ran with `backup.revocation_journal.enabled: false` during the interval;
- publishes whose entries had not been shipped when the old database stopped (normally less than
  one `backup.revocation_journal.ship_interval`);
- publishes whose entry the holder of the runtime object-store credential deleted or overwrote, where the replay reads no object versions
  ([backup-and-restore.md](../backup-and-restore.md#h-553--a-journal-object-can-be-overwritten-with-the-runtime-credential) H-553): the number is free.

What makes it real: a pipeline that runs again after the restore and builds the lost version with
other bytes. Projects with lock files fail with a content-hash mismatch; projects without them, and
machines whose global packages folder holds the old bytes, use different content under one version.

### H-4725 · A restore forgets what no journal entry says of a NuGet version

Stage: a restore with its replay (R-NUGET-033). Subject: every local NuGet repository; what was done after the backup and is in no entry
(measured on 2026-12-22; listing and deprecation are repeated since 2026-12-27). **Live** at every restore:

| Done after the backup | After the restore | What brings it back |
|---|---|---|
| a symbol package pushed for a version the backup holds | 404 | the push of the `.snupkg` again |
| a version pushed, deleted and restored from the trash can | lost, its number refuses every package (Q-NUGET-260) | a new version number |

What makes it real: a debugger that asks for the symbols of such a build, or a build that pins such a version.

### H-4195 · A Chocolatey package's installer comes from its vendor, not through Quader

Stage: a Chocolatey package's install script on the client (R-NUGET-049, Q-NUGET-226). Subject: every package of a remote of
Chocolatey's community repository whose `chocolateyInstall.ps1` downloads its software, which is most of them; 7zip.install 15.14
downloads `http://www.7-zip.org/a/7z1514.exe` [V-live]. Quader stores and serves the `.nupkg`; the installer the script fetches passes
no Quader check (scanning, curation, egress rules), is not cached and is not seen. Live from NV2-4 on for every such package. Real when
the vendor's site moves the file, is unreachable from the client's network, or serves something else: the install fails or installs
what the vendor serves then, whatever Quader holds. A team that needs installs without the vendor packs the installer into its own
package and publishes it to a local repository.

### H-4199 · Chocolatey's limits count against Quader's outgoing address

Stage: a remote of Chocolatey's community repository (R-NUGET-046). Subject: the installation's egress address, which every machine behind
Quader shares. Chocolatey's documentation states about 20 package requests a minute per address, and about 100 installs an hour on average
[V-live 2026-12-18]. **The preset's pace of 15 requests a minute** (R-NUGET-046) keeps the well-known repository and the NuGet remotes
created on that host below the first figure together; the rest of the table is open. Live from NV2-6 on.

| What | Held by |
|---|---|
| The minute | the pace, `limits.maxUpstreamRequestsPerMinute`, which the paced remotes of the host share ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-3270) |
| A remote of that host without a pace: a person emptied the field, moved an existing remote there, or the remote is of another format | nothing until somebody enters a number ([H-5094](../../security/remote-repositories.md#h-5094--a-pace-holds-the-minute-of-the-remotes-that-have-one)) |
| The average per hour, which a first fill of many packages can pass | the remote's ceilings where an administrator sets them ([usage-and-limits.md](../usage-and-limits.md) R-LIM-015); none is set by default ([Q-LIM-16](../usage-and-limits.md#q-lim-16--a-ceiling-is-a-remote-repositorys-for-the-two-upstream-figures-and-none-is-set-by-default)) |
| Which requests the community repository counts | not measured, so the pace counts all of them |

The upstream's own refusal reaches a client as `503 upstream_rate_limited`
([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-029).

### H-4201 · A module or a Chocolatey package of a local repository can show a nuget.org advisory

Stage: the scanning's matching (R-NUGET-051, Q-NUGET-230). Subject: modules, scripts and Chocolatey packages of a local or virtual
NuGet repository whose ID equals a nuget.org package with an OSV advisory: the advisory shows on them though they are different
packages, and a block of R-VULN refuses their download. Dormant until such an ID meets such an advisory; no data source exists for the
right match.

### H-4202 · What the clients do on Windows was not run

Stage: R-NUGET-052. Subject: the Chocolatey CLI on Windows (it runs install scripts there; on Linux it skips them and deploys the
files [V-run]), PowerShellGet in Windows PowerShell 5.1, PSResourceGet's credential vault. No machine of this project runs Windows
(R-NUGET-027's row Windows). Not known therefore: whether Windows PowerShell's .NET Framework sends other requests than PowerShell 7 on
.NET 10, and how a script's download behaves behind Quader. Live from NV2-8 on.

### H-4475 · nuget.org's terms name Microsoft's own Offerings for Microsoft's products only

Stage: the nuget.org preset of a remote, its mirror, and the Bastion that serves a remote's content. Subject: §3 of the Marketplace and
NuGet.org Terms of Use (December 2026, the same sentence since January 2025): "You may not import, install, or use Offerings published by
Microsoft or GitHub, or Microsoft affiliates in any products or services except for the In-Scope Products and Services", where Offerings
include NuGet's packages and the In-Scope list names Visual Studio, Visual Studio Code, GitHub Codespaces and Azure DevOps. Read
literally, it would bar Microsoft's packages on nuget.org (Microsoft.Extensions.\*, System.\*) from every product outside that list, the
.NET SDK's `dotnet` included; the likely intent is the Marketplace's extensions [I], and §1 leaves an offering's use to its own terms, a
package's licence. Not settled: whether the sentence reaches a repository that stores those packages and serves them to an organisation's
builds, or anonymously through a Bastion. Exposure by case [I]: the Bastion, which serves them to anyone, most; a mirror less; an
organisation's own builds through the remote least. Only Microsoft's NuGet team (support@nuget.org, the address the terms name) or a
lawyer can settle it. Live since the nuget.org preset; real only if Microsoft reads the sentence that way.
