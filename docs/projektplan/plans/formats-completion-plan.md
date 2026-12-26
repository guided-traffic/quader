# Formats completion · every begun format built whole

> **State (2026-12-14):** being built; what has landed is recorded in [open.md](../open.md) §1 item 5. The owner chose Q-NPM-68 (d) on
> 2026-12-14 (a refusal at once, after keeping (a) the same morning) and Q-HA-72 (b), which added FC-43; both landed on 2026-12-14. **As planned on 2026-12-13:** forty packages, one of them (FC-6) only on the owner's answer; 76 builder-days
> without it: 65.5 build what a spec page requires or a builder found missing, 10.5 build what a Deferred row or a decision of
> the development agent left for later and whose reason no longer holds (marked **B**). Hugging Face is 32 of them, L3 29, its first
> package a spec package. Four builders finish in about 19 days. FC-9 and FC-22 went to FU-8 on 2026-12-13 and
> are not used again. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-13 against `main` at `5dafd90a1`, by the owner's order of the same day: "Alle angefangenen
Formate sollen vollständig umgesetzt werden." Marks: **[V]** read in this repository's code, tests or spec; **[V-code]** read in a client's
or a reference server's source on 2026-12-13; **[V-doc]** read in an upstream's documentation on 2026-12-13; **[I]** inferred or estimated;
**[NV]** not verified, and the package that verifies it is named. Builder-days and the seconds of tests to come are [I].

## What this plan covers

- **In:** for each of the fourteen formats served (Ansible, ClamAV, Debian, generic, Go, Helm, Hugging Face, Maven, npm, NuGet, OCI,
  Ollama, PyPI, Terraform): every requirement of its spec page that is not built; every finding of a builder in [open.md](../open.md)
  §2 and §3 that names behaviour the format lacks; every `H-<n>` that names missing behaviour (a deliberate limit stays a gap); every
  Deferred row whose only reason was order or a missing precondition that now holds (**B**); Hugging Face's L3 (the classes local and
  virtual, the upload API, LFS batch, the Xet write path, the Xet read path above 50 GB), which [FULL.md](../FULL.md) row L3 names.
- **Not in, and why:**
  - [M8](m8-plan.md): the trash, the restore, copy, move, promotion and every format's copier (M8-P1 to M8-P6, M8-1 to M8-12). Where a
    format's open item is M8's, its table below names the M8 package; nothing of M8 is planned again. M8-1 landed on 2026-12-13 (the
    formats cascade on every removal reason, Ansible's `OnItemsRestored`, kit check 9; H-3320, H-3391, H-3324 and H-852 closed). UT-12 is
    in work.
  - FU-8, in work since 2026-12-13: NuGet's folder delete answering `409 generated_item` for its `.nuspec`, a failing Hugging Face model
    card failing the whole background download, `markDeprecated` of the package suggestions routed through `namedLatest`, the German wrap
    of an npm version's download buttons, H-3505 (Ansible's reindex after a restore reads every archive).
  - The platform's rest (the open items of open.md §2 and §3 that belong to no format, FULL.md's 🟡 platform rows): a second plan. Where
    a package here needs platform code, the package names that part ([Platform parts](#platform-parts-these-packages-carry)).
  - Formats not served (FULL.md block D), Hugging Face datasets, ModelScope (L6), block F, ⚪ topics nobody began.
  - Parked features ([w42-plan.md](w42-plan.md), [decisions-13-plus.md](decisions-13-plus.md), [decisions-54-plus.md](decisions-54-plus.md),
    open.md's parked list): parked until the owner names one (his choice of 2026-12-06); the order of 2026-12-13 names none. The
    format items among them are listed under [What stays open](#what-stays-open-and-why).
  - Every Deferred row with priority P2 or Later whose reason is a choice (the owner's or the development agent's against a cost
    that still stands), not an order.

## Whole formats

| Format | Verdict | Evidence |
|---|---|---|
| ClamAV | **whole** | [clamav.md](../../spec/formats/clamav.md) names nothing as not built [V]; R-CLAMAV-009's measurement is a run on the owner's installation (open.md §4); `NoCopy` with its reason is M8-P6 |
| Go | **whole** but M8-8 (copier); H-3391 closed by M8-1 | GO-1 to GO-11 built ([go-plan.md](go-plan.md) state line [V]); the Deferred P1 rows are the owner's choice [Q-GO-9](../../spec/formats/go.md) of 2026-12-13 [V]; stale Status lines (go.md lines 3, 75) are FC-40's |
| Helm | **whole** but M8-7; H-3320 closed by M8-1 | F3 built whole ([helm-plan.md](helm-plan.md) [V]); no `RemovalLocker` by [Q-HELM-29](../../spec/formats/helm.md) [V]; R-OPS-049's Helm row "no mirror mode yet" ([operations-and-observability.md](../../spec/operations-and-observability.md) line 1040) is FC-40's |
| Ollama | **whole** but M8-12 | built on 2026-12-12 (ollama.md line 3 [V]); "Built in part" of line 79 is stale, FC-40's |
| OCI | **whole** but promotion (M8-P3, M8-4 = OC-8) and one integration step (FC-39) | [oci-plan.md](oci-plan.md): every package but OC-P2 and OC-8 landed (open.md §1 item 2 [V]; the plan's state line still says OC-4 "in work") |

## What is open, per format

### npm (six packages, 12.5 days, one more on the owner's answer)

| Open | Evidence | Package |
|---|---|---|
| Search: `npm search`, `pnpm search` | R-NPM-037 P1; `-/v1/search` answers through `handleDeferred` ([routes.go](../../../internal/formats/npm/routes.go) lines 120 to 158, `deferredExamples`) [V]; "the search_vector columns arrive with R-NPM-037" ([00016_npm.sql](../../../internal/meta/postgres/migrations/00016_npm.sql) line 8) [V]; R-NPM-040's acceptance names `pnpm search` | FC-1 |
| Reindex of an npm repository | R-NPM-035 P1; the `Reindexer` of [reindex.go](../../../internal/api/v1/reindex.go) is implemented by Debian, Ansible and NuGet only [V] | FC-2 |
| The build tool's checksum lookup | R-NPM-039 P1; no route, no test names it [V]. Its path `/api/v1/npm/{p}/{r}/…` breaks the convention of format operations, `/api/v1/projects/{p}/repositories/{r}/<format>/…` ([openapi.yaml](../../../api/openapi.yaml): Terraform's signing keys, Ansible's tombstones) [V] | FC-3 |
| External dependency rewrite | R-NPM-034 P1; `-/external/…` answers through `handleDeferred` [V] | FC-4 |
| Trusted publishing | R-NPM-022 P1; `-/npm/v1/oidc/token/exchange/…` answers through `handleDeferred` [V]; "The keys of the trusted publishing exchange (R-NPM-022) arrive with their requirement" ([config/npm.go](../../../internal/config/npm.go)) [V]; the path is classed as an exchange path already ([surface.go](../../../internal/httpserver/surface.go) line 52, [auth/stage.go](../../../internal/auth/stage.go) lines 979, 1026) [V] | FC-5 |
| pnpm 11 and 12 unpublish through a virtual repository | [Q-NPM-68](../../spec/formats/npm.md): the owner chose (a) on 2026-10-31, "to be examined more thoroughly in M6"; Q-NPM-49 point 5 | FC-6, built on the owner's (d) of 2026-12-14 |
| R-NPM-036 (deploy without the client), R-NPM-038 (audit forwarding) | built ([deploy.go](../../../internal/formats/npm/deploy.go), [routes.go](../../../internal/formats/npm/routes.go) lines 93 to 98) [V]; FULL.md M6 still lists the upload without a client | — (FULL.md's to correct) |
| Copier | — | M8-2 |

### NuGet (two packages, 4 days)

| Open | Evidence | Package |
|---|---|---|
| `nuget.vulnerabilityInfo: upstream` on remote and virtual repositories | R-NUGET-023 P1; "upstream is the pass-through of R-NUGET-023, which is P1 and not built: the schema refuses it" ([vuln_documents.go](../../../internal/formats/nuget/vuln_documents.go) lines 44 to 53) [V] | FC-7 |
| Quader's advisories in registration entries of every class | [R-VULN-032](../../spec/vulnerability-scanning.md) P1; [registration.go](../../../internal/formats/nuget/registration/registration.go) passes only an upstream's `vulnerabilities` through [V] | FC-8 |
| A folder delete of a package answers `409 generated_item` | the push stores the `.nuspec` with `Generated: true` ([handlers_publish.go](../../../internal/formats/nuget/handlers_publish.go) line 93) [V]; R-STOR-018 refuses a subtree holding one; derived, not measured (open.md §3) | FU-8 |
| R-NUGET-024 (embedded icon, license, README), R-NUGET-025 (reindex), symbols | built ([handlers_embedded.go](../../../internal/formats/nuget/handlers_embedded.go), [reindex.go](../../../internal/formats/nuget/reindex.go), `routes.go` line 129) [V] | — |
| Copier | — | M8-3 (after FU-8, which changes how the `.nuspec` is stored) |

### Hugging Face (thirteen packages, 32 days)

| Open | Evidence | Package |
|---|---|---|
| L3 is not specified | [huggingface.md](../../spec/formats/huggingface.md) lines 7, 119, Deferred (line 767): "local and virtual are L3"; a write answers 404 by Q-HF-19 (line 206) [V] | FC-10 (spec) |
| The class local, its commits, refs and tree, read by the routes L1 serves | `Classes` holds `remote` only ([format.go](../../../internal/formats/huggingface/format.go) line 90) [V]; PKG-HF-001 | FC-11 |
| The upload API: `create_repo`, preupload, the NDJSON commit, branches and tags | PKG-HF-005; the routes `huggingface_hub` calls [V-code] `_commit_api.py`: `POST …/api/models/{id}/preupload/{rev}` with `{path, sample, size}`, `POST …/commit/{rev}` with the lines `header`, `file`, `lfsFile`, `deletedFile`, `deletedFolder` | FC-12 |
| LFS batch, `basic` and `multipart` | [V-code] the LFS path asks `transfers: ["basic", "multipart"]`; `HF_HUB_DISABLE_XET=1` takes it (FULL.md row L3) | FC-13 |
| Xet: chunks, xorbs, shards | [V-doc] huggingface.co/docs/xet: content-defined chunks of about 64 KiB, xorbs of at most 8,192 chunks, the 8-byte chunk header, BLAKE3 hashes; no Go library in `go.mod` [V] | FC-14 |
| The Xet write path | [V-code] `_upload_files` uploads by Xet whenever `hf_xet` is installed, and asks the server nothing first: without it every uploader sets `HF_HUB_DISABLE_XET=1` | FC-15 |
| Files over 50 GB | [H-2921](../../spec/formats/huggingface.md); `DefaultMaxArtifactBytes = 50_000_000_000` (format.go line 68) [V]; no Xet signal leaves Quader (`withoutXet`, [handlers.go](../../../internal/formats/huggingface/handlers.go) lines 227 to 245, R-HF-008) [V] | FC-16, FC-17 |
| The class virtual | PKG-HF-014 | FC-18 |
| Screens, setup, guide and the screen's upload for local and virtual | — (follows FC-10) | FC-19 |
| L3's client cases | the set `huggingface` covers L1 only [V] | FC-20 |
| A cleanup rule may remove the commit a stored branch or tag names | no `CleanupProtector` (the contract of [cleanup.go](../../../internal/formats/cleanup.go) lines 34 to 70) [V]; open.md §2 (HF-12) | FC-21 |
| A failing model card fails the whole background download | open.md §2 (HF-7); [card.go](../../../internal/formats/huggingface/card.go) line 199 adds the card to `Probe.Files`; `formats.Path` is `repository.Cleaned` ([formats.go](../../../internal/formats/formats.go) line 91), so the flag belongs on `Probe` ([remote.go](../../../internal/formats/remote.go) line 177) [V] | FU-8 |
| The Bastion names and dates no commit | open.md §2 (HF-SORT): its version list carries no `committedAt` and no refs; the main installation reads `committedAt` from `Describe`'s metadata ([packages/view/service.go](../../../internal/packages/view/service.go) lines 1566 to 1578) [V] | FC-23 |
| Copy | — | `NoCopy` with its reason (M8-P6); FC-11 keeps it for the class local |

### Terraform (nine packages, 16.5 days, five of them **B**)

| Open | Evidence | Package |
|---|---|---|
| Over two remote members a module archive can come from the later member's cache | [H-3049](../../security/terraform.md) (line 415); open.md §2: "a Q-TF decision" | FC-24 |
| A remote's provider version keeps its upstream's signature as a fingerprint only; a restore older than a promotion brings the retired key back | [H-3041](../../security/terraform.md) (line 351), [H-3044](../../security/terraform.md) (line 328): "the operator's restore runbook should say to repeat the rotation" | FC-25 |
| The zip route declares no client digest; Q-TF-38's case of an altered object | Deferred row "The client digest of the zip route (R-STOR-071)"; open.md §2 | FC-26 |
| A module in a subdirectory of a GitHub repository bypasses Quader | [Q-TF-60](../../spec/formats/terraform.md) (a) of the development agent, its option (b) costs "a second e2e case per client"; H-2963; open.md §2 | FC-27 **B** |
| A submodule's and an example's README | Deferred row; open.md §2 (TF-DOC) | FC-28 **B** |
| A module's inputs and outputs; the runtime from `required_version` | two Deferred rows, both "needs the HCL parsed"; [Q-TF-16](../../spec/formats/terraform.md) (b) "about a day", against it "a new parser of untrusted input"; `github.com/hashicorp/hcl/v2` is in `go.mod` already, as an indirect module [V] | FC-29 **B** |
| `terraform login` and `tofu login` | Deferred row: "an OAuth flow with loopback redirects for people comes after phase B"; block B is built (open.md §1 item 2) | FC-30 **B** |
| A remote fetches its provider's documentation | [R-TF-024](../../spec/formats/terraform.md) P2, "Not built (a later package)", with five open questions | FC-31 |
| A search by a provider's resource name | [Q-TF-82](../../spec/formats/terraform.md) (a) until the package search checks the wiki permission (R-AUTHZ-034), the platform's | FC-32 **B**, after the platform |
| H-3048 | the owner's decision: auto claim stays on (open.md §2) | — |
| Copier | — | M8-11 |

### Ansible (two packages, 1.5 days)

| Open | Evidence | Package |
|---|---|---|
| A collection document's `highest_version` counts a pre-release | [H-1970](../../spec/formats/ansible.md) (line 4544) left the reference server open; [V-code] pulp_ansible's `get_highest_version_string_from_cv_objects` (main) takes the highest stable version and a pre-release only when there is none; `highestOf` ([delivery.go](../../../internal/formats/ansible/delivery.go) lines 100 to 102) and the virtual's document ([handlers_virtual.go](../../../internal/formats/ansible/handlers_virtual.go) lines 150 to 186) take the highest of all [V] | FC-33 |
| Galaxy's `PATCH` of a collection document (deprecation) | [H-2163](../../spec/formats/ansible.md) (line 4507): "Live for automation written against galaxy_ng's API" | FC-34 **B** |
| A restored version's rows | H-852 | closed by M8-1 (landed) |
| The import of a Galaxy | built (import.md line 3, [importer/ansible.go](../../../internal/importer/ansible.go)) [V]; FULL.md block A still says "waits for that format" | — (FULL.md's to correct) |
| Copier | — | M8-10 |

### PyPI, Maven, Debian, generic, OCI (eight packages, 9.5 days)

| Format | Open | Evidence | Package |
|---|---|---|---|
| PyPI | `RemovalLocker`: the spec says the format implements it, the code does not | pypi.md line 80 ("Not built: … `RemovalLocker`") and line 107 (listed as implemented) [V]; the writers take the package row by `EnsureLocked` ([hooks.go](../../../internal/formats/pypi/hooks.go) lines 62, 220, 320, [yank.go](../../../internal/formats/pypi/yank.go) line 54, [hooks_remote.go](../../../internal/formats/pypi/hooks_remote.go) line 39); Go, OCI and Ollama implement `LockRemoval` [V] | FC-35 |
| Maven | No screen uploads a Maven file | R-MVN-006: "No screen uploads a Maven file: no package of the plan builds one" (maven.md line 236) against the Deferred row (line 876) "the screen's upload of F7 takes a POM and its files" [V]; `UPLOAD_FORMATS` lacks `maven` ([repository-content.ts](../../../web/src/app/features/repositories/content/repository-content.ts) line 77) [V]; every other format with a local class has one (R-UI-067's plain path) | FC-36 |
| Maven | Maven 4 may send the token's variable unexpanded | [H-3474](../../spec/formats/maven.md) (line 1716): live since MVN-10, not verified | FC-37 |
| Debian | Removing every upstream key of a remote is a step of the API only | FU-6's leftover (open.md §2): `deb.upstreamKeys: null`, no longer on the screen ([repository-detail.ts](../../../web/src/app/features/repositories/repository-detail.ts) lines 77, 500) [V] | FC-38 |
| OCI | A virtual repository behind an endpoint with exposure rules is wired, not run | open.md §3 (OC-6): "One integration step for a virtual behind a range would show it in about a second" | FC-39 |
| generic | Layout-based module identification | [R-GENERIC-012](../../spec/formats/generic.md) P1 waited for "the families that bring them (a Maven 2 layout with the Maven family)"; the Maven family is built; R-REPO-006 makes `layout` read-only and equal to the format's [V], so the requirement needs its form first | FC-41 |
| generic | A digest an upstream states only in a header, read by `HEAD` | [R-GENERIC-013](../../spec/formats/generic.md) P2: "specified when the requirement is scheduled" | FC-42 |
| all | Stale Status lines and rows | go.md 3, 75; pypi.md 3, 72; maven.md 3, 79, 131; ollama.md 79; generic.md 3, 511; oci.md 2003 ("R-HELM-001, not built"); operations-and-observability.md 1040; the manual's [upstream-registries.md](../../manual/administer/upstream-registries.md) lines 14 to 22 lists no PyPI, Helm, Hugging Face, Ollama or Terraform registry [V] | FC-40 |
| PyPI, Maven, Debian | copiers; H-3260 (H-3324 closed by M8-1) | — | M8-6, M8-5, M8-9; M8-P2 |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Days [I] | Depends on |
|---|---|---|---|---|---|---|
| **FC-1** | npm's search: the `search_vector` of local packages and stored remote documents over name, description and keywords of `latest`, kept in the publish, unpublish and dist-tag transactions; `-/v1/search` with `size`, `from`, `scope:`, `keywords:`; a remote searches what it stores and never asks upstream, dropping what its delivery rules hide; a virtual by R-NPM-030's members, deduplicated in member order; results filtered per name | R-NPM-037; R-NPM-040's `pnpm search` | [routes.go](../../../internal/formats/npm/routes.go) (the route before the deferred ones, `deferredExamples`), `internal/formats/npm/search.go` (new), `internal/formatdata/npm/search.go` (new), [store.go](../../../internal/formatdata/npm/store.go) (the vector in the three transactions), `queries/npm_search.sql` (new), a migration | unit: the query's qualifiers and bounds (0.1 s); integration `npm`: found right after its publish, `scope:`, a caller without `read` gets no hit, the stub sees no search, a virtual deduplicates (about 2 s, tarballs under 1 KiB); e2e `npm`: `npm search` (about 3 s), `pnpm search` only if it does not parse npm's answer the way npm does [NV, the package reads pnpm's source] | 3 | — |
| **FC-2** | npm's reindex: a worker job over `packages.id` with its checkpoint per batch, re-reading each tarball outside a transaction; `file_count`, `unpacked_size`, the script and shrinkwrap flags, the readme source, the dist-tag invariants, the search vector; `rev_seq` only where values changed; a damaged tarball reported; a virtual's merged cache dropped through its change area, a remote 405; the section on the repository page as NuGet's | R-NPM-035 | `internal/formats/npm/reindex.go` (new), `internal/formatdata/npm/reindex.go` (new), `queries/npm_reindex.sql` (new), the composition root's `Reindexers` line, `web/src/app/features/repositories/npm-reindex.ts` (new) and its line in [repository-detail.ts](../../../web/src/app/features/repositories/repository-detail.ts); npm.md's acceptance of 10,000 packages and a deleted pod becomes the checkpoint at batch size 2 (the job engine's release is tested once, R-ARCH-016) | unit: the rebuild of one version (0.1 s); integration `npm`: cleared `file_count` restored, a resumed job does not read the packages before its checkpoint (about 2 s, five tarballs under 1 KiB); renders: the section (2 tests) | 2.5 | FC-1 (the vector) |
| **FC-3** | The build tool's lookup of one version: `integrity`, `shasum`, `sha256`, size, publisher, the winning member of a virtual; the path in the convention of format operations | R-NPM-039 (its path corrected in npm.md) | `internal/api/v1/npm_versions.go` (new), [openapi.yaml](../../../api/openapi.yaml), the generated `gen/api.gen.go` | unit (0.1 s); integration `npm`: a local and a virtual answer, `read` required (about 0.5 s) | 1 | — |
| **FC-4** | The rewrite of `http`/`https` tarball dependencies in a virtual's served manifests to `-/external/<remote>/…`, named generic remotes of the same project, part of the merge's fingerprint; `GET -/external/{remote}/{path}` served by that remote with its caching, permissions and egress; a remote not named answers 404. **Platform part:** the host hands a request to another repository's files serving with the caller's grants (`Dispatcher.ServeFiles` of GN-P1) | R-NPM-034 | `internal/formats/npm/external.go` (new), the merge's fingerprint in `internal/formats/npm/merge/`, [settings.schema.json](../../../internal/formats/npm/settings.schema.json), `routes.go` (the route); the host's hand-over (platform) | unit: the rewrite and the allow list (0.1 s); integration `npm`: a dependency on the generic stub installs through the virtual and is cached, another host stays unchanged (about 1.5 s, a 1 KiB tarball) | 3 | — |
| **FC-5** | Trusted publishing: both exchange routes, at the host root and below every npm registry URL, into the generic exchange's validation and mappings; a package-bound `qdr_cit_` token for `read` and `deploy` of the one name, 403 without a grant; `npm.trusted_publishing` (`enabled`, `token_ttl`); never `_npmUser.trustedPublisher`. **Platform parts:** the second entry into the CI exchange (`internal/ci…`), the chart's edge rule for the registry-relative route (Q-HA-72), the configuration keys | R-NPM-022; H-31 becomes live (its text updated) | `internal/formats/npm/trusted_publishing.go` (new), `routes.go`, [config/npm.go](../../../internal/config/npm.go), the CI exchange's entry, the chart's edge template | unit: the name's escaping into the pattern (0.1 s); integration `npm`: both routes with the test issuer's ID token, the token publishes its package and is refused for another, 403 without a grant, the audience (about 2 s); e2e `npm`: npm 11, pnpm 11 and Yarn 4 publish with `NPM_ID_TOKEN`, each posting where it does (about 10 s, 1 KiB tarballs) | 3 | — |
| **FC-6** | **The owner's (d) of 2026-12-14 ("(d) Sofort klare Ablehnung"), after he first kept (a):** the merged document's `_rev` gets a form no local revision has (`0-…`); a write through a virtual repository that carries it (both unpublish routes, the deprecation's body `_rev`) answers 400 `npm_virtual_rev` at once with the deployment target's registry address, which pnpm 11 and 12 do not retry; the exact check of R-NPM-009 stays for every other revision | Q-NPM-68 (d); R-NPM-009, R-NPM-017, R-NPM-018 | [rev.go](../../../internal/formats/npm/rev.go), [handlers_virtual.go](../../../internal/formats/npm/handlers_virtual.go), `handlers_unpublish.go`, `handlers_deprecate.go`, the guide's `maintain.md` and `troubleshooting.md` | unit: the form (0.1 s); integration `npm`: the refusals and the 409 of the same revision at the target (about 1.5 s, bytes); e2e: none (the matrix keeps these rows at `npm-local`) | 0.5 | — |
| **FC-7** | `nuget.vulnerabilityInfo: upstream`: a remote whose upstream offers `VulnerabilityInfo/6.7.0` lists the resource, serves index and pages as metadata cache entries with rewritten URLs and the upstream's `@updated`; a virtual concatenates its members' entries, renamed, at most 16; the default becomes `upstream` where the spec says | R-NUGET-023 | [vuln_documents.go](../../../internal/formats/nuget/vuln_documents.go), [settings.schema.json](../../../internal/formats/nuget/settings.schema.json), [settings.go](../../../internal/formats/nuget/settings.go), `internal/formats/nuget/vuln_upstream.go` (new) | unit: the virtual's names and the bound of 16 (0.1 s); integration `nuget`: the stub's resource through a remote and a virtual (about 1.5 s, two pages of a few hundred bytes). No e2e: the client's reading of the resource is shown by mode `local` already | 2.5 | — |
| **FC-8** | Registration entries of every class carry `vulnerabilities` from Quader's data (`advisoryUrl`, `severity` as a string); the ETag inputs gain the NuGet data epoch | R-VULN-032 | [registration.go](../../../internal/formats/nuget/registration/registration.go), [handlers_registration.go](../../../internal/formats/nuget/handlers_registration.go), [vuln.go](../../../internal/formats/nuget/vuln.go) | unit: an entry with `severity: "2"` (0.1 s); integration `nuget`: a local leaf lists the advisory (about 1 s) | 1.5 | FC-7 (the same builder: `vuln*.go`) |
| **FC-10** | **Spec** of L3 on huggingface.md, written by a planner against the clients' sources: the class local's rows, the routes and answers of the upload API, LFS batch, the Xet write and read paths, the class virtual, removal and the trash (M8-P1), the decisions listed [below](#hugging-face-l3-what-fc-10-decides), the security page of the write path, the test plan; R-ARCH-008's rows; Q-HF-19 revised | PKG-HF-001, 005, 014, 015 | [huggingface.md](../../spec/formats/huggingface.md), `docs/security/huggingface.md` (new), the owning pages' rows (storage.md R-STOR-117, architecture.md R-ARCH-008) | — | 2.5 | — |
| **FC-11** | The class local: its commits, refs and tree in the format's rows; the read routes of L1 (model info, tree, `resolve`, refs, revisions) answered from local commits; the whole L3 route table declared, each write route answering 501 until its package, so the later packages own only their handler files; `NoCopy` kept | FC-10's R-HF-0xx (local) | [format.go](../../../internal/formats/huggingface/format.go), `internal/formats/huggingface/routes_l3.go` (new), `local.go` (new), [formatdata/huggingface/store.go](../../../internal/formatdata/huggingface/store.go), a migration, `queries/huggingface_local.sql` (new) | unit and kit (`formattest.Run` with the class local, about 2 s); integration `huggingfacelocal` (new area): the read routes over a commit seeded through the data port (about 2 s) | 3 | FC-10 |
| **FC-12** | The upload API: `create_repo`, preupload (`uploadMode`, `shouldIgnore`), the NDJSON commit (`header`, `file`, `lfsFile`, `deletedFile`, `deletedFolder`, `parent_commit`), commit ids Quader mints, branches and tags created and deleted | FC-10's (upload) | `internal/formats/huggingface/commit.go` (new), `preupload.go` (new), `refs_write.go` (new) | unit: the NDJSON reader, the preupload rule (0.2 s); integration `huggingfacelocal`: create, preupload, a commit of a small and an LFS file, a stale `parent_commit` refused, a branch and a tag (about 3 s, files of a few KiB) | 3 | FC-11 |
| **FC-13** | LFS batch at `{id}.git/info/lfs/objects/batch`: `basic` and `multipart` uploads into upload sessions (R-STOR-117), `verify`, stored objects answer no action | FC-10's (LFS) | `internal/formats/huggingface/lfs.go` (new) | unit (0.1 s); integration `huggingfacelocal`: a basic and a two-part multipart upload with the part size Quader answers lowered to 1 KiB, then the commit (about 2 s) | 2.5 | FC-12 |
| **FC-14** | The Xet leaf `internal/formats/huggingface/xet/`: the content-defined chunker, the chunk, xorb and file hashes, the xorb codec (chunk header, LZ4 and byte grouping), the shard codec (file info, CAS info, verification, the SHA-256 extension); fixtures recorded once with `hf_xet`; two new modules (BLAKE3, LZ4) with their licences [NV] | FC-10's (Xet) | `internal/formats/huggingface/xet/*.go` (new), its `testdata/`, `go.mod`, `go.sum` | unit: round trips and the recorded fixtures (about 1 s, fixtures under 200 KiB) | 3 | FC-10 |
| **FC-15** | The Xet write path: `xet-write-token` (a short Quader token bound to the repository and revision, `casUrl` Quader's), the CAS routes (chunk lookup always `404`, `POST` xorbs into the upload session with their hash checked, shards v1 with v2 answering what makes the client fall back, xorb grants `404`, telemetry `204`); a shard's files reassembled from its xorbs, their SHA-256 checked and staged for the commit's `lfsFile` | FC-10's (Xet write) | `internal/formats/huggingface/xet_write.go` (new), `xet_token.go` (new) | integration `huggingfacelocal`: a recorded xorb and shard, then the commit; a wrong hash refused (about 2 s, under 200 KiB) | 3 | FC-12, FC-14 |
| **FC-16** | The chunk index: a job that chunks a stored file above the threshold by FC-14's chunker and keeps its chunk hashes and xorb boundaries; the cap raised to the value FC-10 sets; the Xet signals (`X-Xet-Hash`, `Link rel="xet-auth"`) only for a file above the threshold | FC-10's (Xet read); R-HF-008 revised | `internal/formats/huggingface/chunkindex.go` (new), a migration, [handlers.go](../../../internal/formats/huggingface/handlers.go) (`withoutXet`, the `HEAD`), `format.go` (the cap) | unit (0.2 s); integration `huggingfaceremote`: with the threshold lowered to 1 MiB, a stored 2 MiB file gets its index and its signals (about 2 s) | 2 | FC-11, FC-14 |
| **FC-17** | The Xet read routes: `xet-read-token` answering Quader's `casUrl`, reconstructions v2, v1 and the batch, signed links that serve a range of a synthesized uncompressed xorb from the stored blob; closes H-2921 for remote and local | FC-10's (Xet read) | `internal/formats/huggingface/xet_read.go` (new), the existing `xet-read-token` handler in `handlers.go` | unit: a range of a synthesized xorb (0.1 s); integration `huggingfaceremote`: a reconstruction of the 2 MiB file and its ranges (about 1.5 s) | 2.5 | FC-16 |
| **FC-18** | The class virtual: members' models by claim or first member, a write to the deployment target, Xet's routes through the virtual | FC-10's (virtual) | `internal/formats/huggingface/virtual.go` (new), `format.go` (the class) | unit (0.1 s); integration `huggingfacevirtual` (new area): a model of a local and a remote member, a commit to the target (about 2 s) | 2.5 | FC-12 |
| **FC-19** | Screens, setup and guide of the classes local and virtual: titles, the upload snippets with and without `hf_xet`, a commit's and a branch's pages, the screen's upload as one commit (`UPLOAD_FORMATS`), the manual | FC-10's (screens) | [screens.go](../../../internal/formats/huggingface/screens.go), [setup.go](../../../internal/formats/huggingface/setup.go), `guide/`, `web/src/app/features/repositories/content/huggingface-upload-dialog.ts` (new), [repository-content.ts](../../../web/src/app/features/repositories/content/repository-content.ts), the manual's page | web unit (about 1 s); renders (about 8 tests) | 3 | FC-13, FC-18 |
| **FC-20** | L3's client cases in the set `huggingface`: `hf upload` with `HF_HUB_DISABLE_XET=1` (LFS), `hf upload` with `hf_xet` (Xet), a branch and a tag, `hf download` of a file above the lowered threshold through Xet, a download through a virtual | FC-10's (acceptance) | `test/e2e/huggingface_upload_test.go` (new) | e2e `huggingface`: about 30 s, files of a few KiB and one of 2 MiB | 2 | FC-15, FC-17, FC-18 |
| **FC-21** | A branch or tag of a remote's stored refs protects the commit it names from a cleanup rule: a new kind of `Protection` with its ADR | open.md §2 (HF-12) | [cleanup.go](../../../internal/formats/cleanup.go) (the kind), `internal/formats/huggingface/cleanup.go` (new), [formatdata/huggingface/store.go](../../../internal/formatdata/huggingface/store.go), `internal/formats/testdata/contract.txt`, `docs/decisions.md` (the ADR) | unit (0.1 s); integration `huggingfaceremote`: a rule keeps the commit `main` names (about 1 s) | 1.5 | — |
| **FC-23** | The Bastion's version list of a model names and dates each commit (`committedAt`, its branches and tags) and opens on the newest. **Platform part:** the Bastion's version feed | open.md §2 (HF-SORT) | the Bastion's feed of version facts (`internal/bastion/catalogue/` [I]), the Bastion's version list | integration of the Bastion's area: one model's list (about 1 s); renders (1 test) | 1.5 | — |
| **FC-24** | A virtual serves a module archive from the member whose download answer named it (by the member in the archive's URL); the Q-TF decision | H-3049 | [virtual_handlers.go](../../../internal/formats/terraform/virtual_handlers.go), [virtual.go](../../../internal/formats/terraform/virtual.go), terraform.md | unit (0.1 s); integration `terraformvirtual`: two remote members, the archive from the one that answered (about 1 s) | 1.5 | — |
| **FC-25** | A remote's provider version keeps its upstream's signature as a signature of the role `registry` (R-SIG-002), shown in the panel and judged by the gate; the restore runbook says to repeat a rotation | H-3041, H-3044 | [signatures.go](../../../internal/formats/terraform/signatures.go), [remote.go](../../../internal/formats/terraform/remote.go), the operator's restore runbook (`docs/manual/`) | unit (0.1 s); integration `terraformremote`: the signature listed with its role (about 1 s) | 1.5 | — |
| **FC-26** | The zip route declares its client digest (R-STOR-071); Q-TF-38's case with an altered stored object | the Deferred row; Q-TF-38 | [provider_handlers.go](../../../internal/formats/terraform/provider_handlers.go) or the route's declaration, `test/e2e/terraform_*_test.go` | e2e `terraform`: each of the three clients refuses an altered zip (about 6 s) | 1 | — |
| **FC-27** **B** | Q-TF-60 option (b): a GitHub location with a subdirectory is stored at its ref and answered as `archive.tar.gz//<dir>` | Q-TF-60 revised, H-2963 | [module_location.go](../../../internal/formats/terraform/module_location.go), [remote_modules.go](../../../internal/formats/terraform/remote_modules.go), `test/e2e/terraform_*_test.go` | unit (0.1 s); integration `terraformremote` against the stub (about 1 s); e2e `terraform`: each client installs a module of a subdirectory (about 6 s) | 1.5 | — |
| **FC-28** **B** | A submodule's and an example's README, each a view addressed by `//modules/<name>` | the Deferred row | [moduledoc/](../../../internal/formats/terraform/moduledoc), [view.go](../../../internal/formats/terraform/view.go), the module version's web block | unit (0.1 s); integration `terraformlocal` (about 0.5 s); renders (2 tests) | 2 | — |
| **FC-29** **B** | The HCL read of a module: `variable` and `output` blocks as the inputs and outputs table; `required_version` mapped to `terraform` and `opentofu` of the end-of-life data; the reader bounded as every archive reader (R-ARCH-028) | two Deferred rows, Q-TF-16 (b) | `internal/formats/terraform/hclread/` (new), [view.go](../../../internal/formats/terraform/view.go), the runtime declaration of R-VULN-038, `go.mod` (`hcl/v2` direct) | unit and a fuzz target of the reader (about 1 s, fixtures under 2 KiB); renders (2 tests) | 2.5 | FC-28 (the same builder: `view.go`) |
| **FC-30** **B** | `login.v1` in the discovery document; the authorization code flow with PKCE and loopback ports for `terraform login` and `tofu login`. **Platform part:** the command-line login's authorization and token endpoints and its consent page | PKG-TF-016 | the discovery document's handler, `internal/auth/…` (the command-line login), its web page, `test/e2e/terraform_*_test.go` | unit (0.2 s); e2e `terraform`: `terraform login` and `tofu login` against a session the test opens (about 5 s) | 3 | — |
| **FC-31** | A remote's provider documentation: a job of the queue `index` after the fill, registry.terraform.io's v2 `provider-docs` and OpenTofu's `index.json`, bounded (5,000 pages, 500 KB a page), paced; a set fetched in part says so; the spec's five open questions answered first, the upstreams' terms read first [NV] | R-TF-024 | [providerdocs/](../../../internal/formats/terraform/providerdocs), [provider_docs.go](../../../internal/formats/terraform/provider_docs.go), [formatdata/terraform/docs.go](../../../internal/formatdata/terraform/docs.go) | unit (0.2 s); integration `terraformremote`: the stub's two providers' documentation (about 1.5 s, pages under 2 KiB) | 3 | — |
| **FC-32** **B** | A provider found by a resource's name | Q-TF-82 revised | `internal/formats/terraform/catalogue.go` | integration `terraformlocal` (about 0.5 s) | 0.5 | built inside RS-30 with the platform's search (2026-12-14) |
| **FC-33** | `highest_version` is the highest stable version, a pre-release only when there is none, for local, remote and virtual documents | H-1970 | [delivery.go](../../../internal/formats/ansible/delivery.go), [handlers_virtual.go](../../../internal/formats/ansible/handlers_virtual.go), the local document's query | unit (0.1 s) | 0.5 | — |
| **FC-34** **B** | Galaxy's `PATCH …/collections/index/<ns>/<name>/` with `{"deprecated": …}`, into R-API-085's operation | H-2163 | [routes.go](../../../internal/formats/ansible/routes.go), [deprecation.go](../../../internal/formats/ansible/deprecation.go) | unit (0.1 s); integration `ansiblelocal` (about 0.5 s) | 1 | — |
| **FC-35** | PyPI's lock order read against Q-HELM-29's reasoning; `LockRemoval` where a writer takes an item row before the package row, else the decision recorded and pypi.md corrected | pypi.md lines 80, 107 | `internal/formats/pypi/lock.go` (new) or pypi.md | unit (0.05 s) | 0.5 | — (reads the lock order after M8-1's cascade in PyPI's `hooks.go`) |
| **FC-36** | Maven's screen upload: a POM and its files dropped together, the coordinates read from the POM, each file `PUT` to its path of the layout through `/files/` | R-MVN-006, the Deferred row of PKG-MAVEN-008/009 | `web/src/app/features/repositories/content/maven-upload-dialog.ts` (new), [repository-content.ts](../../../web/src/app/features/repositories/content/repository-content.ts), maven.md | web unit (about 1 s); renders (3 tests) | 2 | — |
| **FC-37** | Maven 4's settings interpolation read; the snippet writes `${env.QUADER_TOKEN}` if a bare name is not expanded | H-3474, Q-MVN-45 | [setup.go](../../../internal/formats/maven/setup.go), maven.md | unit (0.05 s) | 0.5 | — |
| **FC-38** | **Remove the keys** beside **Replace the keys** on a Debian remote, with its confirmation | FU-6's leftover | [repository-detail.ts](../../../web/src/app/features/repositories/repository-detail.ts) and its template | web unit; renders (1 test) | 0.5 | — |
| **FC-39** | One integration step: a virtual OCI repository behind an endpoint with a tag range | open.md §3 (OC-6) | `test/integration/oci/exposure_test.go` | integration `oci` (about 1 s) | 0.5 | — |
| **FC-40** | The sweep of stale statements: the Status lines and rows named in the generic table above; R-OPS-049's Helm row; the manual's upstream registries | — | the spec pages named, [upstream-registries.md](../../manual/administer/upstream-registries.md) | the docs check | 1 | — |
| **FC-41** | R-GENERIC-012 in a form R-REPO-006 allows: `layout` stays `generic`; a detail setting `generic.moduleLayout` (`none`, `maven`) lets latest-version lookup and version cleanup identify modules on content that follows the Maven 2 layout, read with Maven's layout leaf moved to a shared leaf (ADR-380) | R-GENERIC-012 (written first, then built) | generic.md, `internal/formats/generic/modulelayout.go` (new), the Maven layout leaf moved from `internal/formats/maven/layout/` to a shared leaf, the cleanup's version reader of generic | unit (0.2 s); integration `cleanup`: a rule keeps the newest two versions of a Maven-shaped tree (about 1 s) | 3 | — |
| **FC-42** | R-GENERIC-013 specified and built: a generic remote answers a `HEAD` of an uncached file with the upstream's `Repr-Digest` or `X-Checksum-Sha256`, read by an upstream `HEAD` | R-GENERIC-013 | generic.md, `internal/formats/generic/remote.go` | integration `genericremote` against the stub (about 0.5 s) | 1.5 | — |
| **FC-43** | The owner's choice of Q-HA-72 (b) on 2026-12-14: `packages` answers npm's OIDC exchange below a registry URL (`…/-/npm/v1/oidc/token/exchange/package/…`) itself, through the generic CI exchange's validation and mappings that FC-5 uses at the host root; the chart's regular-expression rule (`edge-npm-exchange.yaml`), the dev profile's `path-type-order` and Q-HA-553's controller key go; ADR-155's role table names the exchange under `packages`; H-3591 closes. The role's egress to a CI issuer's keys (JWKS) is checked against its network policy | R-NPM-022, R-HA-037, Q-HA-72 (b), H-3591 | `internal/formats/npm/trusted_publishing.go`, the role wiring in `internal/app`, [deploy/helm](../../../deploy/helm) (the rule removed, the policy), `deploy/dev/haproxy-values.yaml`, ha-and-helm.md, the manual's limitations page | integration `npm`: the exchange below a registry URL answered by the `packages` role's handler (about 1 s); chart: no regex rule, the policy (about 0.3 s); e2e `npm`: FC-5's pnpm and Yarn cases through the plain edge (no new case) | 1.5 | FC-5 |
| **FC-44** | One lookup per LFS batch: the batch's objects looked up in one statement of each kind (the declared upload, the stored file by SHA-256, the live item), the statements and the time measured before and after with RS-27's batch of 1,000 | RS-27's measurement beside R-HF-027 (2,002 and 3,001 statements a batch) | the Hugging Face format's LFS batch handler and its queries | unit; integration `huggingfacelocal`: the statements of one batch of 20 objects counted (about 0.3 s) | 1 | — |
| **FC-45** | A Bastion serves Xet: it reads the Xet token, forwards the read token's question and serves the reconstruction and the xorbs from the file it keeps; the Xet upload through a Bastion is refused as today or built, decided in the package | H-3626 (Q-HF-114 option (b)), H-3635 | `internal/bastion/…`, its credential kind and grants, the interface version (`internal/bastion/iface/testdata/interface.txt`), bastion.md R-BAS-019, R-BAS-052 | unit; integration of the Bastion with a file above a lowered threshold (bytes, about 1 s) | 3 | — |
| **FC-46** | Hugging Face's leftovers of FC-19: the render seed gains a local Hugging Face repository with a model of two commits, and the local model page and the local and virtual setup are rendered; `package.published` on each commit, not the first create alone (decided in the package); `ViewLatest` gets the class from the host (`formathost/view.go`); a branch with `/` written and read back by its encoded name | open.md §2, what FC-19 left | the render seed, `internal/formats/huggingface/`, `internal/formathost/view.go` | unit; integration `huggingfacelocal` (about 0.3 s); renders (3 states) | 1.5 | — |
| **FC-47** | Ansible declares the rows its fill writes from documents (the upstream's deprecation flag, documentation rows, roles a lookup found) and drops them with the removed document, following npm | H-3650 (RS-28) | the Ansible format's remote store, its `Descriptor.DocumentRows` | kit check 34 (milliseconds); unit (about 0.1 s) | 1 | — |
| **FC-48** | A Debian package whose index rows are gone queues the parse of its suite's indexes before it is verified, so a package fetched before the client's next update is checked against a digest | H-3651 (RS-28) | the Debian remote's verify gate and its parse job | unit; integration `debremote`: a package fetched after its index's rows went (about 1 s, bytes) | 1 | — |
| **FC-49** | FC-47's and FC-48's findings: a flat Debian remote's index parse refused as `not_admitted` (product or test environment, found and fixed); the Ansible drop statements tested against PostgreSQL; a parse re-enqueued on each request bounded or accepted | open.md §2 (FC-47, FC-48) | the Debian remote's parse, `test/integration/ansibleremote/` | unit; integration `debremote` (about 1 s more), `ansibleremote` (about 2.5 s) | 1.5 | — |
| **FC-50** | FC-49's findings: whether APT asks a flat directory by hash, measured first, then a flat directory's by-hash path a real by-hash file only if it does (H-3659, Q-DEB-162 option (c)); a path the client path rules refuse gets a refusal reason of its own | H-3659, open.md §2 (FC-49) | the Debian remote's analysis, `internal/mirror/host.go`, repositories-and-proxy.md's reasons | unit; at most one request more in the `debremote` flat case; the measurement written down | 1 | — |
| **FC-51** | FC-50's finding: the housekeeping removes the SHA-512 by-hash copies APT fetches, below `dists/` and in flat directories, once no release lists their file | open.md §2 (FC-50) | the Debian remote's housekeeping statement | integration `debremote`: statements in one rolled-back transaction (milliseconds) | 1 | — |
| **FC-52** | FC-51's findings: `TestR_DEB_022_…` failing 2 of 3 runs (product or test, found and fixed); a stored SHA-512 copy keeps its index's rows | open.md §3, §2 (FC-51) | the Debian gate's parse memory, `DebRemoteDropIndexes`, `test/integration/debremote/` | unit; integration `debremote` (milliseconds more) | 1 | — |
| **FC-53** | FC-52's finding: a parse that failed and waits for its retry does not mark its scope as parsed | open.md §2 (FC-52) | `internal/formats/deb/remote_reparse.go` | unit (milliseconds) | 0.5 | — |
| **FC-54** | Chain 19's run: a Debian repository's index state (`GET …/deb/index`) answered `503 handler_timeout` after 30 s while a rotation with an imported next key ran (`TestDebRotation`, Debian 13); find what the read waits for and fix it at its cause | open.md §3 | `internal/formats/deb/` index state and build | unit; integration `deblocal` (seconds) | 1 | — |

## Order

Four builders, no two in one file at once. FC-10 is a spec package written by a planner while the builders start.

| Builder | Days 0 to about 10 | Then, to about 19 |
|---|---|---|
| Planner | FC-10 (0 to 2.5) | — |
| A (npm, then Hugging Face's screens) | FC-1 (0 to 3), FC-3 (3 to 4), FC-2 (4 to 6.5), FC-5 (6.5 to 9.5) | FC-4 (9.5 to 12.5), FC-23 (12.5 to 14), FC-19 (14 to 17), FC-6 and FC-43 (landed 2026-12-14) |
| B (Hugging Face's core) | FC-21 (0 to 1.5), FC-26 (1.5 to 2.5), FC-11 (2.5 to 5.5), FC-12 (5.5 to 8.5), FC-13 (8.5 to 11) | FC-15 (11 to 14), FC-20 (14 to 16), FC-30 (16 to 19) |
| C (NuGet, Terraform, Hugging Face's reads and virtual) | FC-7 (0 to 2.5), FC-8 (2.5 to 4), FC-24 (4 to 5.5), FC-25 (5.5 to 7), FC-16 (7 to 9) | FC-17 (9 to 11.5), FC-18 (11.5 to 14), FC-28 (14 to 16), FC-29 (16 to 18.5) |
| D (the small ones, Xet's leaf, generic, Terraform) | FC-33, FC-37, FC-38, FC-39, FC-35 (0 to 2.5), FC-14 (2.5 to 5.5), FC-36 (5.5 to 7.5), FC-40 (7.5 to 8.5), FC-34 (8.5 to 9.5) | FC-41 (9.5 to 12.5), FC-42 (12.5 to 14), FC-27 (14 to 15.5), FC-31 (15.5 to 18.5), FC-32 (once the platform's search is ready) |

The longest chain is L3's: FC-10, FC-11, FC-12, FC-13, FC-15, FC-20, 16 days; the Xet read (FC-14, FC-16, FC-17)
and the virtual (FC-18) run beside it and are done when FC-20 starts. Tier **B** sits at the end of lanes B, C and D: if the order is cut short, it is what remains.

**Files two lanes touch, apart in time or merged at rebase:**

| File | Packages | How |
|---|---|---|
| [repository-content.ts](../../../web/src/app/features/repositories/content/repository-content.ts) | FC-36 (D, 5.5 to 7.5), FC-19 (A, 14 to 17); M8-P4, M8-P5 | apart in time; M8's lines are other lines |
| [repository-detail.ts](../../../web/src/app/features/repositories/repository-detail.ts) | FC-38 (D, 1 to 1.5), FC-2 (A, 4 to 6.5) | apart in time |
| [huggingface/format.go](../../../internal/formats/huggingface/format.go), [handlers.go](../../../internal/formats/huggingface/handlers.go) | FC-11 (to 5.5), FC-16 (7 to 9), FC-17 (9 to 11.5), FC-18 (11.5 to 14) | apart in time; FC-11 declares every route, the others add their handler files |
| `internal/formats/testdata/contract.txt` | FC-21; M8-P3 | M8's lines at rebase |
| [openapi.yaml](../../../api/openapi.yaml), `gen/api.gen.go` | FC-3; FC-30 if its endpoints are management operations; M8-P1 to M8-P3 | other operations; the generated file is generated again at rebase |
| Migrations | FC-1, FC-11, FC-16 | numbered when they land |
| `internal/formats/terraform/*` | FC-24, FC-25 (C, 4 to 7), FC-26 (B, 1.5 to 2.5), FC-27 (D, 14 to 15.5), FC-28 and FC-29 (C), FC-30 (B), FC-31 (D) | each owns the files named in its row; a registration line in `format.go` at rebase |

The first four to start, with their files: **FC-1** (npm's `routes.go`, `search.go`, `formatdata/npm/search.go` and `store.go`,
`queries/npm_search.sql`, a migration), **FC-21** (`internal/formats/cleanup.go`, `huggingface/cleanup.go`, `formatdata/huggingface/store.go`,
`contract.txt`, the ADR), **FC-7** (NuGet's `vuln_documents.go`, `settings.schema.json`, `settings.go`, `vuln_upstream.go`), **FC-33**
(Ansible's `delivery.go`, `handlers_virtual.go`, the local document's query); FC-10 alongside, on huggingface.md alone.

## The tests and what they cost in CI

| Tier | This plan [I] | Every push gains [I] |
|---|---|---|
| Unit and kit | about 8 s of package time, most of it Xet's codecs (1 s), the HCL reader's fuzz seed corpus (1 s) and the kit with Hugging Face's class local (2 s) | about 8 s, spread over the packages |
| Integration | `npm` about 8 s; `nuget` 2.5; `huggingfacelocal` (new) 9, `huggingfacevirtual` (new) 2, `huggingfaceremote` 6.5; `terraformlocal`, `terraformremote`, `terraformvirtual` together 7; `ansiblelocal`, `oci`, `cleanup`, `genericremote` about 3 together; the Bastion's area 1. Payloads under 200 KiB but one 2 MiB file | about 38 s summed, spread over the shards by `weights.txt`; the two new areas are placed by their weight |
| e2e | `npm` about 13 s (search 3, trusted publishing 10); `huggingface` about 30 s; `terraform` about 17 s (Q-TF-38 6, a subdirectory 6, login 5) | `npm`'s 13 s on every push that changes shared code (it is the reference leg); the others only when their format's code changes, and in the nightly |
| Renders | about 22 tests (Hugging Face 8, Maven's upload 3, npm's reindex 2, Terraform 4, Debian 1, the Bastion 1, generic's setting 1, the rest 2) | only in the selection of a push that changes those screens |
| Nightly | the same legs, nothing new | 0 |

**With 25 formats:** each package adds to its own format's areas and leg only: Hugging Face's two new areas hold what only its classes
local and virtual do, and its client cases stay in the set `huggingface`; no matrix grows with the number of formats, and no leg loads
another format's client. What is the same for every format (a protection's kind, the Bastion's version facts, the hand-over to another repository's files) is tested once, by the format that needs it, in its own area. The one cost every shared push
pays is the reference leg's 13 s, because the npm set is the reference.

## Screens

| Screen | Plain path | Details on demand | Package |
|---|---|---|---|
| New Hugging Face repository | "New Hugging Face repository": class, key, members and visibility | the virtual's members and deployment target | FC-19 |
| A local model | its files, branches and tags by name, its card; **Upload files** makes one commit | a commit's hash with a copy action (R-UI-283), the Xet threshold | FC-19 |
| Setup of a local repository | `hf upload` with `HF_ENDPOINT` and `HF_TOKEN`; the variant without `hf_xet` | `HF_HUB_DISABLE_XET`, the LFS route | FC-19 |
| The Bastion's model versions | each commit named by its branches and tags and dated | the hash in the row's details | FC-23 |
| An npm repository | — | **Reindex** with its progress, as NuGet's | FC-2 |
| A Maven repository | **Upload** of a POM and its files, the coordinates read and shown | — | FC-36 |
| A Debian remote's keys | **Replace the keys**, **Remove the keys** with a confirmation | — | FC-38 |
| A Terraform module | its README, a submodule's and an example's README, its inputs and outputs | — | FC-28, FC-29 |
| A generic repository | — | the module layout setting | FC-41 |

Every list grows the page (R-UI-215), every load shows the spinner (R-UI-217), a reindex's progress reads itself again (R-UI-213), no
hash names a row (R-UI-283). Every screen is rendered in both schemes, wide and narrow, with realistic data, before it lands.

## Hugging Face L3: what FC-10 decides

The development agent's decisions (rules.md §5), each with the option FC-10 starts from; FC-10 may decide otherwise against the clients'
sources and records why.

- **Storage.** Files are stored whole, by SHA-256, as every artifact of block L, so scans, the model check and the sharing of a blob with
  Ollama and OCI work unchanged; xorbs live only in the upload session until their file is reassembled. Rejected: xorbs as stored content
  (a second store, scans of fragments).
- **Both write paths.** LFS batch and the Xet write path: a client with `hf_xet` installed always uploads by Xet [V-code], so LFS alone
  would make every uploader set a variable.
- **No deduplication across repositories.** The chunk lookup always answers 404, so a CAS route can never tell a caller that content
  exists elsewhere; the client then uploads every xorb. What it forecloses: a probe for another tenant's content by hash.
- **Xet on reads only above the threshold.** Below it, plain HTTP as today (R-HF-008); the threshold is the client's 50 GB, the cap moves
  to the Hub's per-file limit (500 GB, H-2921) [NV, FC-10 confirms the limit].
- **Commit ids** are 40 hex digits Quader mints; a small file's ETag is its git blob SHA-1, an LFS or Xet file's its SHA-256, as L1
  serves them.
- **Preupload:** the Hub's rule is not documented [NV]; FC-10 sets one (size, extension, a NUL byte in the sample) and the client
  follows the answer.
- **Branches and tags** yes, `parent_commit` honoured; pull requests, git's smart HTTP and the private flag of `create_repo` (visibility
  is Quader's) not offered; a model exists at its first commit.
- **The virtual** resolves a model by claim, else by its first member, as the other formats' virtuals.

To verify in `xet-core` and `huggingface_hub` before the spec is written: whether `hf_xet` checks chunk, xorb or file hashes on download
(if it checks the file hash, FC-16 must chunk exactly as the Hub does, which FC-14's chunker does); whether `casUrl` may carry a path
below the host; the token answer's two forms (headers and JSON); the LFS multipart part size; the routes of `create_repo`, branches and
tags in `hf_api.py` [NV].

## What stays open, and why

- **Deferred rows that stay**, each a choice: npm's P2 and Later rows; Go's version control remotes (the owner, Q-GO-9); Debian's P2 rows;
  NuGet's Windows rows and Visual Studio (a person on Windows, open.md §4); OpenTofu's optional fields,
  a run-time binding, OpenTofu 1.6; Hugging Face's datasets and the link of an unchanged file (Q-HF-6); generic's R-GENERIC-014 (no work:
  a plain repository) and R-GENERIC-015 (the platform's operations).
- **Parked**, until the owner names one: #37 NuGet's upstream digests (R-NUGET-029, H-35), #110 (H-2081), #118 (H-2183), #127
  (H-2200). He named #120 (H-891), #125 (H-2120, H-2141) and #126 (H-2170) on 2026-12-26: GAP-99, GAP-100 and GAP-98 of
  [gaps-plan.md](gaps-plan.md), the first and the last landed.
- **Gaps that are limits**, not work: npm's H-32 and later bounds; Hugging Face's H-2923, H-2924, H-2930, H-3067; Ansible's H-839, H-2100,
  H-2101, H-2164; Maven's H-3410 to H-3470 as [maven-plan.md](maven-plan.md) left them; Terraform's H-2964 (Q-TF-17), H-3048 (the owner).
  H-31 (npm) becomes live with FC-5 and stays a gap with its text updated.
- **The owner's acts:** a Hugging Face account for the [NV] probes; a person on Windows; a Red Hat offline token; the ClamAV measurement;
  the provider's publish to his installation (open.md §4).
- **Considered, not planned:** a screen upload for Terraform (the spec chose `curl` and a pipeline's `TF_TOKEN_<host>`, and nothing
  names it as missing), for OCI and Ollama (their clients push).

## Platform parts these packages carry

For the second planner, so neither plans them twice: FC-3 a format operation in `internal/api/v1` and `openapi.yaml`; FC-4 the host's
hand-over of a request to another repository's files serving; FC-5 the CI exchange's second entry, the chart's edge rule and the
configuration keys; FC-21 a protection kind of the format contract and its ADR;
FC-23 the Bastion's version feed; FC-30 the command-line login's authorization code flow. FC-32 waits for the platform's package search
with the wiki permission (R-AUTHZ-034), which Ansible's documentation search needs too. Left to the platform, named here because a
format's builder found them: the kit's probe of one file (HF-12), the model check's pickle recognition, its scanner slot and joblib
containers (HF-6, MAL-MC2), the kit check of a file property's prefix (FU-6), the import's
e2e rows (FULL.md block A), an endpoint's exposure fingerprint (VF-1), H-3454 (the mirror engine).

## Where the project plan and the code differed

For the orchestrator to correct: FULL.md block A says the Galaxy import "waits for that format" (built); FULL.md M6 lists npm's upload
without a client (built, R-NPM-036); open.md §1 says L3 "waits for the owner's word" (this plan reads the order of 2026-12-13 as that
word); oci-plan.md's state line says OC-4 is in work (landed); the Status lines FC-40 corrects; maven.md's Deferred row against R-MVN-006
(FC-36); R-GENERIC-012 against R-REPO-006 (FC-41); R-NPM-039's path against the convention (FC-3); R-NPM-035's acceptance of 10,000
packages and a deleted pod against the test rules (FC-2).

## Questions for the owner

None open. Q-NPM-68, the one question of this plan, the owner answered on 2026-12-14 with (d): a write through a virtual repository
that carries the merge's synthetic `_rev` is refused at once with a status pnpm does not retry, naming the deployment target
([npm.md](../../spec/formats/npm.md), FC-6).
