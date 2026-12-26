# NuGet remote repositories

Status: built (M3, phase 4): the remote class of NuGet, the proxy and cache of a NuGet v3 feed (R-NUGET-014, R-NUGET-015, R-NUGET-031). The virtual class
of NuGet is built and merges a remote member's documents (R-NUGET-017). The forwarded search is built (R-NUGET-016, 2026-11-02): a remote sends a search to
its upstream unless a name of the query is protected, and a virtual repository merges a remote member's forwarded results (R-NUGET-018). Quader's own
vulnerability documents are built on every class and come from Quader's advisory data, not from the upstream
([vuln_documents.go](../../internal/formats/nuget/vuln_documents.go), [vulnerability-scanning.md](vulnerability-scanning.md)) in mode `local`; in mode
`upstream` a remote and a virtual repository pass the upstream's vulnerability information through (R-NUGET-023, 2026-12-14,
[vulnerability information](#vulnerability-information)). The symbol proxy is
built (R-NUGET-022, 2026-12-07, [symbol files](#symbol-files)). The embedded
files (R-NUGET-024) are read out of the `.nupkg` the cache holds, after the checks of that package's download, and never fetched from the upstream
(Q-NUGET-137). A remote whose upstream speaks NuGet v2 is built (R-NUGET-045, NV2-4, [a v2 upstream](#a-v2-upstream)), and so is the v2
feed of every remote and virtual repository with the v2 search passed through (NV2-5, [the forwarded v2 search](#the-forwarded-v2-search)).

This page describes what an upstream NuGet feed can make Quader do and show, and what limits that. The upstream is a party Quader does not trust: its documents
decide which addresses Quader contacts, which bytes it stores and what its clients are told. The outbound rules it relies on (addresses, TLS, credentials,
redirects) are on [egress.md](egress.md), [transport-encryption.md](transport-encryption.md) and [data-and-secret-flow.md](data-and-secret-flow.md); the
patterns, claims and the shadowing check on [repository-model.md](repository-model.md); the read permission on [permissions.md](permissions.md). The
requirements are R-NUGET-014, R-NUGET-015, R-NUGET-016 and R-NUGET-031 in [spec/formats/nuget.md](../spec/formats/nuget.md); the code is
[internal/formats/nuget](../../internal/formats/nuget) (`remote.go`, `remote_fill.go`, `handlers_remote.go`, `search_remote.go`) and its leaves
[remote](../../internal/formats/nuget/remote) and [registration](../../internal/formats/nuget/registration).

## Where an address comes from

A NuGet feed names its resources in its service index, and the resources may live on other hosts than the index (nuget.org serves search and symbols from
other hosts of its domain). Quader therefore reads the service index of the upstream first and builds every later upstream address from what it announced
and the canonical path of the request, never from a host or a URL a client sent (R-NUGET-015, R-REPO-043).

| Step | What is decided | Where | Answer |
|---|---|---|---|
| 1 | The service index is a metadata document of the repository: stored, revalidated, collapsed and counted like every other, one request per period per repository | the engine's discovery step (`Discoverer`), [remote.go](../../internal/formats/nuget/remote.go) | 502 `upstream_error` naming the missing resource, when the index is no service index or lacks `PackageBaseAddress/3.0.0` or a registration resource (Q-NUGET-14); nothing is stored |
| 2 | Every resource address is absolute `http` or `https`, with a host and without user info; a query and a fragment are dropped | [discovery.go](../../internal/formats/nuget/remote/discovery.go) `ParseDiscovery` | 502 `upstream_error` |
| 3 | Every path segment appended to a resource is one escaped segment; a segment that is empty, a dot, a dot-dot, or holds a NUL or a backslash never reaches the wire | `upstreamurl.Join` | the path is no resource of the remote: 404 |
| 4 | The host of the address is the upstream's origin or matches `remote.extraHosts`; a URL that leaves an `https` upstream for `http` is refused | the upstream client of the engine (`Allowed`) | 502 `foreign_host_denied`, 502 `insecure_redirect`; no request is sent |
| 5 | The credential of the remote goes to the origin and to the `extraHosts` entries with `sendCredentials`, and nowhere else | the client's hop policy | the request carries no `Authorization` to a host the remote does not send it to |

The address of a page and the address of a package that a registration names are kept as URL-map rows (R-REPO-043) only for a path of the package the
document was fetched for, and only where they differ from the address the service index derives. They pass the steps 3 to 5 again when they are used.
Quader sends no request for them while they are only stored.

## What is read of an upstream document

| Document | Bound | What is checked | Where |
|---|---|---|---|
| Any metadata document | the smallest of the repository's `limits.maxMetadataBytes`, `proxy.max_metadata_bytes` and `MaxDocumentBytes` (128 MiB), while it is received | the document is the document its path promises, before anything is stored; the previous entry stays on a failure | `PrepareFill` |
| A gzip-coded hive | the inflated size is bounded by `MaxDocumentBytes` whatever the stored size is | the stream starts with the gzip magic and inflates within the bound | `remote.Decode` |
| The service index | 1,024 resources, and 1,024 types over all of them ([Q-NUGET-264](../spec/formats/nuget.md#q-nuget-264--a-service-index-lists-at-most-1024-resources)) | the steps above | `remote.ParseDiscovery` |
| The version list | 32,768 versions, for a fill, a client's request, a merge and a mirror's plan (Q-NUGET-107) | `{"versions": [...]}`; a string that is no version is left out of the rendering | `remote.VersionListBounded` |
| A registration index and its pages | at most 512 pages per index, else no index (nothing stored, no page fetched); at the fill at most 32,768 leaves in one page and inlined in one index, else no document (nothing stored, no URL-map row written); per rendering at most 32,768 versions and `MaxDocumentBytes` inflated over the index and all its pages together, the pages read and converted one at a time (Q-NUGET-83) | the pages are lists of leaves; a page the index lists without a bound or an address is no index; a leaf without a parseable version is left out | `remote.ParseIndex`, `ParsePage`, `remote.Budget` |
| A package | `limits.maxArtifactBytes` (else `proxy.max_artifact_bytes`) while it is received | the archive and the `.nuspec` are read like an upload's; the declared ID and version are the path's (below) | `InspectFill` |

Each of these lists is read entry by entry: the entry after the last one allowed is refused before it is decoded, so a document of millions
of empty entries costs what the allowed ones cost
([Q-NUGET-263](../spec/formats/nuget.md#q-nuget-263--a-rendering-still-reads-128-mib-what-was-missing-are-the-counts)). A document holds at most
2,000,000 values, 64 levels deep. What a read holds is charged to the replica's memory guard while it grows; a replica without room answers
`503 server_busy` ([Q-NUGET-265](../spec/formats/nuget.md#q-nuget-265--what-is-read-of-an-upstreams-registration-is-charged-while-it-is-read)).

The registration documents a client receives are rendered from the stored ones and are not passed through: the addresses are Quader's, the paging is
Quader's, the hive filter of R-NUGET-004 is applied, and a member of a catalog entry that Quader does not name, in whatever letter case, is kept only when it
holds no string that starts like an address: a scheme and `://`, `//`, or a UNC path (Q-NUGET-52). The three web links for people (`projectUrl`, `licenseUrl`, `iconUrl`) are passed through as the upstream wrote
them; a client shows them to a person, and Quader neither follows nor fetches them. The `deprecation` and `vulnerabilities` members are passed through without
the upstream's JSON-LD `@id` and `@type` at any depth (they name the upstream's catalog and registration) and without any other member that holds an address;
the `advisoryUrl` of an advisory is kept as a fourth web link for people when it is an absolute `http` or `https` address without user info, and dropped
otherwise (Q-NUGET-85). A virtual repository with a remote member renders the same entries: its merge reads the member's stored index and pages with the
remote's own reading and conversion, within the same bounds (Q-NUGET-82). A member whose page cannot be read, or that exceeds the bounds, is left out of
the merge alone, which is then partial and not cached: the other members' versions and the versions the member holds stay served (Q-REPO-500).

## A v2 upstream

A remote whose URL answers a v2 service document (the PowerShell Gallery, Chocolatey) reads an ID's feed, `FindPackagesById()` and the
pages its `next` links name, and renders the v3 documents from it (R-NUGET-045). The feed is read by its own XML reader, a leaf without
imports beyond the standard library ([odata/read.go](../../internal/formats/nuget/odata/read.go)), and every address in it takes the
road of the table above.

```mermaid
flowchart LR
  up[(v2 upstream)] -->|page n, bounded| rd[odata.ReadFeed]
  rd -->|next link| map[URL map]
  rd -->|content src| map
  map -->|origin or extra host| up
  rd -->|PackageHash SHA-512| gate[BeforeArtifact]
  gate -->|bytes differ: 502, nothing stored| cache[(cache)]
```

| What | Bound or rule | Where |
|---|---|---|
| The service document | 64 KiB; an `app:service` root listing the collection `Packages` at depth 3, else 502 `upstream_error` | `ReadService`, `ParseDiscovery` |
| A page | the metadata bounds above; strict XML; no DTD and no processing instruction but the declaration; at most 32 levels of nesting and 256 properties an entry; a document that ends inside an element is none | `ReadFeed` |
| An ID's feed | 32,768 entries and 32 MiB over every page, at most 1,024 pages, read one after the other; an empty page ends it ([Q-NUGET-237](../spec/formats/nuget.md#q-nuget-237--a-v2-upstreams-feed-is-read-within-32768-entries-32-mib-and-1024-pages)) | `readV2Feed`, `Budget.V2Page` |
| An entry | of another ID, or whose version does not parse, dropped; only the properties a registration has are carried, as strings into Quader's own documents | `ReadV2Page` |
| The next page and a package | a URL-map row, asked only on the origin or an extra host ([Q-NUGET-238](../spec/formats/nuget.md#q-nuget-238--a-v2-entrys-package-address-is-judged-by-the-hosts-of-the-remote-as-every-url-map-row)) | `v2PageMappings`, the engine's `Allowed` |
| A package's bytes | the entry's SHA-512 binds the fill under `verify-if-available`: 502 `upstream_integrity_mismatch` and nothing stored ([Q-NUGET-224](../spec/formats/nuget.md#q-nuget-224--a-v2-upstreams-package-hash-binds-the-fill-under-verify-if-available)) | `BeforeArtifact` |
| The shadowing probe of an ID | the first page of the ID's feed, read up to 4 MiB: an entry of the ID served, a feed without an entry not served, every doubt undetermined, the 503 `shadow_check_unavailable` ([Q-NUGET-239](../spec/formats/nuget.md#q-nuget-239--the-shadowing-probe-of-a-v2-upstream-reads-the-first-page-of-the-ids-feed), [ADR-731](../decisions.md#adr-731--the-format-contract-gains-the-shadowing-probe-a-format-reads)) | `ShadowProbe`, `ReadShadowProbe`, the engine's `Probe` |

## The identity of a cached package

NuGet v3 announces no digest of a package (H-35), so the declared identity is the one check that the upstream served the package that was asked for. The
package is inspected after the digest check and before the item is committed, outside any transaction, and no byte of it reaches a client before that:

- The ID the `.nuspec` declares must equal the ID of the path once both are lowercased character by character with Unicode's simple lowercase mapping, the way
  a client lowercases an ID into its path (U+212A KELVIN SIGN matches `k`, U+017F LONG S does not match `s`), and the version's URL form must equal the
  path's. A package that fails is 502 `upstream_package_mismatch` to every request of the fetch, and nothing is stored: no blob, no item, no row and no
  negative entry, so the right package is served as soon as the upstream serves it. The rows of an accepted package are keyed by the path's ID, the name of
  its item (Q-NUGET-84). A path whose ID holds a character a client's lowercasing would change (U+212A KELVIN SIGN, a capital letter outside ASCII)
  is the 404 of a missing resource before anything is asked of the upstream, and a forwarded search result with such an ID is removed: an upstream that
  lowercases it itself would serve another ID's package, while the patterns, claims and pin rules compare the name character by character
  (R-NUGET-003, `id.ClientForm`).
- Content that no reader takes for a package is served and cached as the upstream sent it, logged and counted in
  `quader_nuget_remote_unparseable_packages_total{repo}`, and gets no NuGet row: no ZIP end record in the window a ZIP reader searches, a ZIP archive without a
  `.nuspec` at its root, a `.nuspec` that is not well-formed XML. The bytes are never altered. A client cannot read such content as a package either.
- Every other refusal of the reader - a limit, a name the push road refuses, duplicate or overlapping entries, a central directory the local headers
  contradict, a second end record after the one the reader reads, bytes between the central directory and its end record or an entry `archive/zip`
  would read from another offset (Q-NUGET-89, Q-ARCH-1573), encryption,
  several `.nuspec` files, a `.nuspec` of another encoding or shape - and an ID or version that does not parse is 502
  `upstream_package_mismatch`, nothing stored: the identity cannot be checked, and another reader may read the archive as a package
  ([remote_fill.go](../../internal/formats/nuget/remote_fill.go) `InspectFill`, `notAPackage`; Q-NUGET-84).
- The reader's limits are the replica's `nuget.archive`, the push road's, so a remote caches what a push accepts and refuses what it refuses
  (Q-NUGET-171).
- The `.nuspec` file of a remote is fetched from the upstream as its own cached artifact and is not checked (Q-NUGET-54).

The rows of a cached package (`origin = 'cache'`) come from the package's own `.nuspec`, so search and the package view of a remote show what the package
declares, and not what the upstream's registration says (H-337).

## The forwarded search

A remote with `nuget.forwardSearch: true` (the default) sends a client's search to the search resource the upstream's service index names (R-NUGET-016,
[search_remote.go](../../internal/formats/nuget/search_remote.go)), through the engine's pass-through (Q-ARCH-270). A virtual repository asks each remote
member the same way (R-NUGET-018).

**What leaves the installation with a forwarded query:**

| What | Leaves | Where it is decided |
|---|---|---|
| The terms of `q` as Quader parsed them (R-NUGET-010), written back in the query syntax: each term lowercased like an ID, a field with its colon, a phrase in quotes; never the client's text, so nothing leaves that the withheld rule did not see | yes, unless a name in them is protected (below), or a `version:` term is no version (the query matches nothing) | `mayForward`, `forwardedQ` |
| `skip` and `take` (clamped to `nuget.search.max_skip` and `max_take`), `prerelease`, `semVerLevel` (sent only as `2.0.0`), `packageType` (lowercased) | yes, in the form Quader validated | `forwardParams` |
| The caller's name, token, cookie or address | no; the request carries `User-Agent: quader/<version>`, the remote's own credential and custom headers only to a host its hop policy names (step 5 above), and a trace context only with `tracing.propagate_to_upstreams` | the engine's upstream client ([internal/outbound](../../internal/outbound)) |
| The address | the search resource of the stored service index; its host is the upstream's origin or an `extraHosts` entry, as for every address (steps 1, 2 and 4 above) | the host resolves the index (Q-ARCH-282), the engine checks the host |

**Withheld queries.** A query is answered from the remote's cache, and nothing is sent, when a name it carries is one that an exclude pattern of the remote,
a claim in effect or a pin rule keeps away from it, or the literal stem of such a prefix pattern (`acme` for `Acme.*`); `Resolver.KeepsAway` decides in
memory. The names are each term without its field, a phrase word by word, and every run of ID characters inside a word, so punctuation does not carry a
protected name past the rule (`acme!` asks about `acme`, Q-NUGET-80). A `packageid:` term or autocomplete's `id` that is one whole ID names that package
alone: it stays here when that ID is protected, not when it is only such a stem (Q-CUR-2660). Through a virtual repository the claims and pin rules in effect there count; on a remote
addressed directly the `global` claims, while remote refusal is on. Include patterns protect nothing. Withheld queries are counted in
`quader_nuget_search_withheld_total{repo}`. Free-text words that name no protected package (`payments`, a project code name) still leave; an installation
for which they are sensitive sets `forwardSearch: false` on the remote.

Nothing is sent either with `forwardSearch: false`, on the cache view `<key>~cache`, on an endpoint with `cache_fill: false`, for an offline remote, and for a
caller who may not fill the remote while no answer to the same query is cached on the replica (the populate check of R-AUTHZ-008, Q-NUGET-79).

**What comes back.** The answer is bounded like a metadata document while it is received (the smaller of the repository's
`limits.maxMetadataBytes` and `proxy.max_metadata_bytes`) and read within 8 MiB inflated, a gzip coding the upstream applies anyway included; a larger answer is no answer and the
cache-only search answers, counted as a failure. A result that lists more than 32,768 versions is removed, versions are deduplicated in linear time, and a
request that ends stops the filter (Q-NUGET-90). The answer is kept as received in the replica's memory only (`proxy_query_results`, for
`nuget.search.remote_result_ttl`; never in Valkey or PostgreSQL). It is filtered on every use, so a claim or a grant change applies to a cached answer as soon as the replica has applied it:

- a result whose ID the remote's include and exclude patterns do not admit, that a claim or a pin rule keeps away, that is no NuGet ID, or of which the
  caller may read no version is removed. `totalHits` is the upstream's less the results removed from the page for a caller who may read every
  package of the remote; a caller whose read is decided per package or version gets what the pages seen support: `skip`, the results kept, and one
  page more while the upstream reports more. `take=0` and a `skip` past the upstream's results ask for one page and count from it, so no count of
  the upstream's reaches that caller, through a virtual repository and beyond its merge window too (Q-NUGET-163);
- a version the caller may not read is removed; when it is the upstream's latest, the result shows none of the description, links, `deprecation` and
  `vulnerabilities` that describe it (Q-NUGET-78);
- for a caller whose read is decided per version, a result the upstream may have matched on a hidden version is removed and counted as removed: a
  `version:` term that names no readable version, or a hidden upstream latest version with any other term in the query (`matchedOnReadable`), so the
  presence of a result tells nothing of a hidden version;
- every registration address is the serving repository's; `projectUrl`, `licenseUrl` and `iconUrl` are links for people and pass as the upstream wrote
  them; `deprecation` and `vulnerabilities` are cleaned as in the registration, every `@id` and `@type` dropped at any depth and an `advisoryUrl` kept
  only as an absolute `http` or `https` link without user info (Q-NUGET-85); a member of a result that R-NUGET-016 does not name is dropped.

An upstream failure, an open circuit, a missing search resource and an answer that is no search document fall back to the cache-only search with 200 and are
counted in `quader_nuget_search_forward_failures_total{repo}`. Searches have a circuit and a slot share of their own in the engine: failures of the search host
open only the searches' circuit, and the searches hold at most a quarter of the remote's fetch slots, so the downloads of the remote are not affected
([Q-REPO-498](../spec/repositories-and-proxy.md#q-repo-498--the-circuit-counts-distinct-paths-and-pass-through-queries-have-a-circuit-and-a-slot-share-of-their-own)).

## The forwarded v2 search

A remote of a v2 upstream passes a v2 `Search()` or a `Packages()` query that fixes no ID to the upstream's `Search()` (R-NUGET-045,
[search_v2.go](../../internal/formats/nuget/search_v2.go)) under the rules of the forwarded search above: the same setting, the same cases
in which nothing is sent, the same withheld rule, the same pass-through with its circuit and slot share, and the cache-only answer on a
failure. A remote of a v3 upstream answers a v2 search, and one of a v2 upstream a v3 search, from its cache and sends nothing (Q-NUGET-232).

| What | Rule | Where |
|---|---|---|
| The query sent | the query as the parser read it, written anew by Quader's writer ([odata/query.go](../../internal/formats/nuget/odata/query.go) `Encode`): the `$filter`, `$orderby`, `searchTerm`, `includePrerelease`, `semVerLevel`, the count asked for, `$skip` and `$top` Quader sets; never the client's text, and no `targetFramework` | `v2UpstreamPage`, `v2SearchRequest` |
| The withheld rule | asked about every word of `searchTerm` and every text the `$filter` compares (`odata.Filter.Texts`); a tag and a compared text are read word by word, a quote a word's end, so no quote carries a protected name past the rule | `mayForwardV2` |
| The requests of one page | at most 8, each from where the upstream's entries ended ([Q-NUGET-240](../spec/formats/nuget.md#q-nuget-240--a-v2-search-page-asks-the-upstream-at-most-8-times)) | `askV2Upstream` |
| The answer | bounded while received; the answers of one page are read within 64 MiB inflated together, charged to the memory guard ([Q-NUGET-3840](../spec/formats/nuget.md#q-nuget-3840--the-answers-a-v2-search-page-is-filled-from-are-read-within-64-mib-together)); strict XML by `odata.ReadFeed`, at most 6,000 entries; anything else is no answer and counted as a failure | `v2UpstreamPage`, `Budget.V2Search` |
| An entry | written anew by Quader's writer with the remote's own addresses; removed when it is no NuGet version, the patterns or the delivery rules do not admit it, a claim or a pin rule keeps it away, the endpoint does not expose it, or the caller may not read it; the upstream's `next` link and `$skiptoken` never reach a client | `v2Keeper.keep` |

A virtual repository asks each member for the first `$skip` + `$top` entries and merges them (R-NUGET-047): a remote member's entries
through the same keeper, the claims and pin rules in effect in the virtual repository decided in the merge.

## Symbol files

A remote answers a debugger's request for a symbol file from its cache or from the symbol server `nuget.symbolServerUrl` names (R-NUGET-022). The setting
has no default; a remote created from nuget.org's preset stores nuget.org's symbol server (Q-NUGET-178).

| Step | What is decided | Where | Answer |
|---|---|---|---|
| 1 | The key is three path segments without a backslash or a control character, lower-cased; the address is `<symbolServerUrl>/<key>`, each segment escaped, never a host the client named | `symbolKeyOf`, `symbolRequest` of [remote.go](../../internal/formats/nuget/remote.go) | 404 |
| 2 | A `global` claim, and through a virtual repository its patterns, claims and pin rules, see the key's routing name (its file name without the extension), so a protected assembly name is never asked for upstream, nor served from the cache or `/files/`, through the virtual repository either (Q-NUGET-13580); then `read` is decided at the file's path as one of no package, so a grant that names packages only reads none (Q-NUGET-266) | `remoteSymbols`, `virtualSymbols` of [handlers_symbols_serve.go](../../internal/formats/nuget/handlers_symbols_serve.go), `Authorize` of [host.go](../../internal/formathost/host.go), the virtual plan | 404, or the challenge for an anonymous caller; no upstream request |
| 3 | The host of the address, and of every redirect, is the upstream's or one of `remote.extraHosts`; nuget.org's preset adds `*.blob.core.windows.net`, where nuget.org's symbol server redirects a found file, without the repository's credential | the engine (R-REPO-043, R-REPO-038) | 502 `foreign_host_denied` |
| 4 | The request's `SymbolChecksum` goes upstream as the client sent it, normalized; the file of a set of checksums is cached under a path of its own, and a Portable PDB whose checksum is none of the set is not stored | `SymbolCachePath`, `inspectSymbolFill` of [remote_fill.go](../../internal/formats/nuget/remote_fill.go) (Q-NUGET-176) | 502 `upstream_package_mismatch`, nothing stored |
| 5 | On an endpoint with exposure rules a remote's symbol file belongs to no version the rules expose | `remoteSymbols` (Q-NUGET-177) | 404 |

A symbol file fetched without checksums is stored as the symbol server sent it and served only to requests without checksums; a debugger then checks the
PDB's ID against the module itself. A Windows PDB is never checked against a checksum (R-NUGET-021).

## Vulnerability information

In mode `upstream` (the default of a remote and a virtual repository while vulnerability scanning is off) the upstream decides which advisories a
`dotnet restore` through Quader warns about (R-NUGET-023). The index and the pages are fetched whole; no package name of a restore goes upstream.

| Step | What is decided | Where | Answer |
|---|---|---|---|
| 1 | The index's address is the one the upstream's service index announces for `VulnerabilityInfo/6.7.0`, under the rules of every announced address (step 2 above); a page's address is the `@id` the index names, recorded in the URL map and held to the upstream's hosts and `remote.extraHosts` | `ParseDiscovery`, `vulnIndexMappings` of [vuln_upstream.go](../../internal/formats/nuget/vuln_upstream.go), the engine (R-REPO-043) | 502 `foreign_host_denied` |
| 2 | The index is a JSON array of at most 16 entries, each with a name of `[A-Za-z0-9._-]` (at most 64, not `index`), distinct, an absolute `@id`, `@updated` and a comment of bounded length; a page is a JSON object; both within `MaxDocumentBytes` | `ParseVulnIndex`, `VulnPage` of [remote/vulnerabilities.go](../../internal/formats/nuget/remote/vulnerabilities.go) | 502 `nuget_invalid_upstream_document`, nothing stored |
| 3 | A page is cached under the digest of its address and its `@updated`, so a stored page is never served under another page's date | `vulnPagePath` ([Q-NUGET-190](../spec/formats/nuget.md#q-nuget-190--an-upstreams-vulnerability-page-is-cached-under-its-address-and-its-date)) | — |
| 4 | A virtual repository takes the pages of the remote members the caller reads whose own mode is not `off`, renamed per member, at most 16 | `vulnMembers`, `concatVulnIndexes` ([Q-NUGET-191](../spec/formats/nuget.md#q-nuget-191--a-virtual-repository-takes-the-pages-of-its-remote-members-whose-own-mode-is-not-off)) | members beyond the bound left out and logged |
| 5 | The cache view and an endpoint with exposure rules serve neither document, as in mode `local` | `vulnRefusedOn` of [vuln_documents.go](../../internal/formats/nuget/vuln_documents.go) | 404 |

The page's content (the IDs, the ranges, the severities and the advisory URLs a client shows) is served as the upstream wrote it.

## What this does not cover

The gaps of the spec pages whose mechanism this page describes:

- [H-35](../spec/formats/nuget.md#h-35--cached-nuget-packages-are-not-checked-against-an-upstream-digest): cached NuGet packages are not checked against an upstream digest.
  A v2 upstream's packages are checked against the SHA-512 their entries announce.
- [H-4198](../spec/formats/nuget.md#h-4198--a-powershell-gallery-version-whose-announced-hash-is-wrong-is-refused): a PowerShell Gallery
  version whose announced hash is wrong is refused.
- [H-4199](../spec/formats/nuget.md#h-4199--chocolateys-limits-count-against-quaders-outgoing-address): Chocolatey's limits count against
  Quader's outgoing address; its preset's pace holds the minute, not the hour.

### H-337 · The registration of a remote is what the upstream says, not what the package declares

Stage: the rendering of the registration documents and of the version list of a remote ([handlers_remote.go](../../internal/formats/nuget/handlers_remote.go)).

Subject: every remote NuGet repository; the dependency groups, the description, the authors, the `listed` flag, the deprecation and the version list that a client sees.

Live today. The registration index, its pages and the version list are rendered from the stored documents of the upstream. They are not compared with the packages:
a version can be listed whose package the upstream does not serve (the restore then fails with the upstream's 404), and a leaf can show dependencies or a
description that differ from the `.nuspec` inside the package. Only the identity of a package that is downloaded is checked against the path; nothing ties a catalog
entry to the package it describes.

What makes it real: a client resolves its dependency graph from the registration (the `.nuspec` inside the package is read after the download), so an upstream
that serves a graph in its registration that differs from its packages decides which packages a restore selects. That is the upstream's own authority over its
feed, which a remote repository accepts by being configured; the gap is that Quader cannot tell the two apart for a version it has not cached, and shows the
registration of a version that it has cached unchanged. The cached rows of origin `cache` come from the package and are what search shows.

### H-4925 · A mirror's pass decodes a catalog or search document whole

Stage: a mirror's pass over a NuGet remote that takes its names from the catalog or the search (`readIndex` and `readPage` of
[mirror_feed.go](../../internal/formats/nuget/mirror_feed.go), [mirror_listing.go](../../internal/formats/nuget/mirror_listing.go)).

Subject: the catalog index, a catalog page and a search answer. Each is read within 32 MiB inflated, but its entries are neither counted before
they are decoded nor charged to the memory guard: 32 MiB of empty entries become some hundreds of MB (derived from the size of an entry).

Live today, for a repository whose administrator set up such a mirror. What makes it real: the upstream serves such a document. No client's request
reads one. Closing it needs a bound of its own: nuget.org's catalog index lists tens of thousands of pages.

### H-3575 · An upstream's vulnerability pages are not narrowed by the claims of local repositories

Stage: the pass-through of an upstream's vulnerability information, `nuget.vulnerabilityInfo: upstream` ([vuln_upstream.go](../../internal/formats/nuget/vuln_upstream.go)).

Subject: a virtual repository in mode `upstream` with a local member that claims a name, and a client that restores that internal package through it, or
through the local repository with the remote as a second source.

Live today, wherever a virtual repository or a remote runs in mode `upstream` (the default while scanning is off). Quader's own page leaves the names the
repository's claims withhold out (R-VULN-018, R-VULN-010); an upstream's page is served unchanged, keyed by the package ID alone, so an advisory the
upstream holds for a public package of an internal package's ID warns about the internal package. What makes it real: someone publishes a package of the
internal ID upstream and gets it flagged; every restore of the internal package then reports NU1902 to NU1904, and a build with warnings as errors fails.
Quader blocks nothing on it: no finding, no download refusal; the client's warning is all. Mode `local` or `off` on the virtual repository removes it.

