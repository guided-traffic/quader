# PyPI F2 · the local, remote and virtual class

> **State (2026-12-12):** in work since 2026-12-13: PY-21; PY-1, PY-P1, PY-2, PY-P2, PY-P3, PY-3, PY-6, PY-4, PY-8, PY-5, PY-14, PY-7, PY-9, PY-16, PY-15, PY-P5, PY-P7, PY-10, PY-11, PY-17, PY-12, PY-13, PY-18, PY-P6, PY-19 and PY-20 landed on 2026-12-12: F2 is built whole. Specified in this change: [formats/pypi.md](../../spec/formats/pypi.md) (R-PYPI-001 to
> R-PYPI-025, Q-PYPI-1 to Q-PYPI-21, H-3250 to H-3253) and the platform work F2 needs on the owning pages: Q-REPO-552 and R-REPO-043, the
> preset's row of R-REPO-062 ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)); Q-ARCH-1178
> ([architecture.md](../../spec/architecture.md)); Q-UI-2016, Q-UI-2017 and R-API-085 ([api-and-ui.md](../../spec/api-and-ui.md));
> ADR-416 ([decisions.md](../../decisions.md)). Twelve packages. The attestations of the owner's answer (Q-PYPI-38) are specified since
> 2026-12-12 in [formats/pypi.md](../../spec/formats/pypi.md) (R-PYPI-026 to R-PYPI-030, Q-PYPI-41 to Q-PYPI-48, H-3310, H-3312),
> [signatures.md](../../spec/signatures.md) (R-SIG-080 to R-SIG-084, Q-SIG-450 to Q-SIG-456), ADR-435, H-3311 and H-3313, and planned as
> eight packages: PY-P4, PY-P5, PY-P6, PY-P7, PY-10, PY-11, PY-12 and PY-13, PY-P4 landed on 2026-12-12. No question to the owner is
> open. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-12 against `main` at `b476004d3`. Marks: **[V]** read in this repository's code or a test's
record; **[V-live]** one request to pypi.org or files.pythonhosted.org on 2026-12-12; **[I]** computed or inferred. Builder-days and the
seconds of tests to come are estimates [I].

## F2 in one flow

An install through a virtual repository over a local and a pypi.org remote, and a publish through the same URL:

```mermaid
flowchart TB
  P["uv pip install six --index-url …/pypi-all/simple/"] --> V["GET simple/six/ on the virtual<br/>Accept: v1+json first"]
  V --> CL{"a claim of six<br/>in the local member?"}
  CL -- "yes" --> L["local's rows only (PY-3)"]
  CL -- "no" --> M["merge by file name, first member wins<br/>(PY-5)"]
  M --> L2["local's rows"] & R["remote's stored page,<br/>fresh 600 s (PY-4)"]
  R -- "stale or missing" --> U["pypi.org/simple/six/<br/>stored as it came"]
  L & M --> PG["one model → JSON 1.1 or HTML,<br/>URLs ../../packages/six/&lt;file&gt;#sha256 (PY-3)"]
  PG --> F["GET packages/six/&lt;wheel&gt;.metadata, then the wheel"]
  F --> MAP{"URL map row?"}
  MAP -- yes --> FH["files.pythonhosted.org,<br/>SHA-256 of the page checked"]
  MAP -- "no (a lock file first)" --> DOC["fill simple/six/ first, read the map again (PY-P1)"]
  T["twine upload --repository-url …/pypi-all/"] --> DT["the deploy target's upload:<br/>digests, names, METADATA, once per file name (PY-2, PY-5)"]
```

## The platform, today and what F2 needs

| Topic | Today [V] | What F2 needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| A file's upstream address | the engine takes the format's derived request and replaces its URL by the URL map's row when there is one (`buildRequest` of [fetch.go](../../../internal/proxy/fetch.go), `upstreamURL` of [store.go](../../../internal/proxy/store.go)); a package's document is filled first only for a package marked gone (`goneGate` of [engine.go](../../../internal/proxy/engine.go)) | pypi.org's files live at hashed paths [V-live]: a file asked before its page (a `uv.lock`) has no derivable address | an optional interface `DocumentNamedArtifacts` on the remote adapter; with no map row the engine fills `PackageDocumentPath` first and reads the map again | R-REPO-043, Q-REPO-552, Q-ARCH-1178, ADR-416 (PY-P1) |
| A yanked version | `ViewData` has `Deprecation` and `Unlisted` ([view.go](../../../internal/formats/view.go)); one operation sets a deprecation through `Deprecator` ([deprecation.go](../../../internal/formats/deprecation.go), [deprecation_api.go](../../../internal/api/v1/deprecation_api.go)) | PEP 592's yank: found, installed only by an exact pin, with a reason; no upload-API action | `Yanker`, `ViewData.Yanked`, one operation beside the deprecation's, the mark **Yanked** and the act | R-API-085, Q-UI-2016, Q-ARCH-1178 (PY-P2 the API, PY-P3 the screens) |
| A fetch of a version | `FetchAnyFile` counts every file item linked to the version (`package_view.sql` of [queries](../../../internal/meta/postgres/queries/package_view.sql)) | a wheel's `.metadata` is read by resolvers and is no download | none: the companion is an item not linked to the version, removed and restored with its wheel (`ItemsEvent.Cascade`, `ItemsRestorer` of [hooks.go](../../../internal/formats/hooks.go)); NuGet's `.nuspec` is written the same way (`commitNuspec`) | R-PYPI-008 (PY-2, PY-3) |
| The upload URL | `qname.ParseAddress` gives the rest `""` for the repository URL with and without its slash ([address.go](../../../internal/qname/address.go)) | Twine posts to the URL as configured and follows no redirect | none | R-PYPI-002 (PY-2) |
| `__token__` as the user name | the authentication stage takes Basic with any user name (`stage.go` of [internal/auth](../../../internal/auth/stage.go)) | every client's token convention | none | R-PYPI-020 |
| The connection test | an empty `ProbePath` asks the URL itself; the probe reads at most 64 KiB (`maxProbeBody` of [probe.go](../../../internal/proxy/upstream/probe.go)); `ProbeHinter` reads the answer ([remote.go](../../../internal/formats/remote.go)) | pypi.org's project list is 47 MB [V-live]; a person types `https://pypi.org/` | none: the format's hint | R-PYPI-014 (PY-4) |
| PEP 440 | no PEP 440 library in `go.mod`; Ansible Galaxy's specifier judges release segments only ([specifier.go](../../../internal/formats/ansible/version/specifier.go)) and a format may import no sibling ([imports.go](../../../internal/archtest/imports.go)) | full versions (epochs, pre, post, dev, local) and specifier sets | a leaf `internal/formats/pypi/pep440` that `runtimeeol` may import | R-PYPI-004 (PY-1) |
| The Python runtime | `runtimeeol` knows `nodejs`, `dotnet`, `dotnetfx`, `ansible-core`, `kubernetes`, `debian`, `ubuntu` ([runtimeeol.go](../../../internal/vuln/runtimeeol/runtimeeol.go)); the format rows of [runtimes_test.go](../../../internal/formats/all/runtimes_test.go) | `Requires-Python` graded | the product `python`, one verdict case, the row `"pypi": {runtimeeol.ProductPython}` | R-VULN-056, R-PYPI-023 (PY-6) |
| Digests of an upload | `Digests{SHA256, SHA512, SHA1, MD5}` and `IngestOptions.Expect` ([hooks.go](../../../internal/formats/hooks.go)) | the form's `sha256_digest` and `md5_digest` checked | none; BLAKE2b-256 is not checked (Q-PYPI-5) | R-PYPI-009 (PY-2) |
| Errors and the Bastion | `catalog.ShapeText` is one line of `text/plain` ([bastion.go](../../../internal/formats/catalog/bastion.go)) | the four clients print it | none | R-PYPI-002, R-PYPI-024 (PY-3) |
| The virtual merge and the shadowing check | `VirtualAdapter` with `Merge`; `PackageDocumentPath` for R-REPO-048 ([virtual.go](../../../internal/formathost/virtual.go)) | a page merged by file name; the check on `simple/<project>/` | none | R-PYPI-015, R-PYPI-017 (PY-4, PY-5) |
| The format list | ten formats in [all.go](../../../internal/formats/all/all.go); `FORMATS` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh) names eight legs | `pypi` and its leg | rows | R-PYPI-001, R-PYPI-025 (PY-2, PY-9) |
| A publisher's attestation | every signature is checked in the worker after its commit ([job.go](../../../internal/signatures/job/job.go)); the schemes know no PEP 740 object ([sigstore.go](../../../internal/signatures/scheme/sigstore/sigstore.go)); the shipped `sigstore-public` takes every identity ([shipped.go](../../../internal/signatures/shipped/shipped.go)); npm's local attestations endpoint serves a bundle `valid` under that anchor (`SignaturePublicProvenance` of [signature_trust.sql](../../../internal/meta/postgres/queries/signature_trust.sql)); PyPI declares no signature ([signatures.go](../../../internal/formats/pypi/signatures.go)) | PEP 740: an upload refused when an attestation fails; each held to its publisher; npm by the same rule | the scheme `pep740` with a publisher statement in the candidate; a port of the host the upload calls, offline; npm's detector hands the version's `repository` | R-SIG-080 to R-SIG-084, ADR-435 (PY-P4 to PY-P7) |

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this change):

| FULL.md, the catalog or the spec said | Read on 2026-12-12 | Verdict |
|---|---|---|
| FULL.md F2: "E2E: install and publish with pip, Twine, Poetry and uv through local, remote and virtual" | four clients by three classes are twelve runs, and the classes' behaviour is the same for every client | corrected: four cases, one per client's difference (Q-PYPI-21); the classes in process |
| Catalog PKG-PYPI-003: names that differ in `.` and `_` are two projects | pip, uv and pypi.org normalize by PEP 503 [V-live: `simple/Six/` → `simple/six/`] | corrected: one project (Q-PYPI-2) |
| Catalog PKG-PYPI-017 and 018: a registry URL, an index suffix `simple`, scoped paths; a metadata period of 7200 s | pypi.org sends `max-age=600` [V-live]; PyTorch's index has no suffix | corrected: the URL is the index URL; 600 s (Q-PYPI-10, Q-PYPI-12) |
| Catalog PKG-PYPI-009 and 010: two instance switches, off by default, comparing literally | pip skips a file whose name disagrees with its project | corrected: always checked, normalized (Q-PYPI-7) |
| Catalog PKG-PYPI-014: an operation that recalculates the index | a page computed from the rows at each request needs none | dropped (R-PYPI-006) |
| Catalog PKG-PYPI-019: "JSON answers only when every member can produce JSON" | Quader renders both forms from one model | dropped (Q-PYPI-4) |
| Catalog PKG-PYPI-015 and 020: the JSON API, `pip search` | no installer reads the JSON API; pypi.org's XML-RPC search is disabled | deferred (the page's Deferred table) |
| Catalog PKG-PYPI-027: a companion CLI wrapper | — | no wrapper; the hashes are in the pages and lock files (R-PYPI-022) |
| R-REPO-066: "today seventeen" preset repositories | the count follows the registered formats | unchanged until PY-4 registers the preset |
| Catalog BEYOND-022: three settings without defaults (accept attestations, accepted signer identities, the publisher's kind and claims) | the uploading CI job names the publisher, and the repository's grants name who uploads | dropped: no setting (Q-SIG-451) |
| Catalog BEYOND-022: a remote caches "the mutable objects with a metadata cache period" | "Provenance objects are not immutable" [V-doc] | kept (Q-PYPI-44) |
| Q-PYPI-38's option (c): "about 4 builder-days" | the eight packages below: 10.5, of which npm's 1.5 and the screens 1 | corrected [I] |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| PY-15 | From PY-7's report: a remote version's `HasReadme` follows what `CoreMetadata` can read, so a wheel whose `.metadata` no client fetched shows no empty README block | R-PYPI-021 | `internal/formats/pypi/view.go`, its test | unit: a remote version with and without a stored `.metadata`, 0.1 s | 0.25 | PY-7 (landed) |
| PY-16 | From PY-9's report, what the clients did on the kind cluster: the setup's uv snippet publishes with `uv publish --index <name>` and `UV_INDEX_<NAME>_USERNAME`/`_PASSWORD` (a bare `--check-url` reads the index without credentials and uploads again), Twine's snippet offers no `--skip-existing` (Twine 7 refuses it for any index but pypi.org's), the guide says so; and the spec's stale inferred facts (the client-behaviour table, R-PYPI-010, Q-PYPI-4, Q-PYPI-5, the comment of `index_test.go`) made to agree with R-PYPI-019 | R-PYPI-020, R-PYPI-019 | `internal/formats/pypi/setup.go`, `internal/formats/pypi/guide/`, `docs/spec/formats/pypi.md`, `docs/manual/formats/pypi.md` | unit: the snippets, 0.2 s; renders `setup-pypi-*` | 0.5 | PY-7, PY-9 (landed) |
| PY-P5 | The upload's check: `SignatureVerdicts.CheckAttestations` and its implementation, the roots of a repository's scope read in the serving replica, the statement written from a CI job's identity, the event `signature.attestation_refused`, the two metrics; from PY-P4's report: the matching rules of a publisher statement are those of `internal/signatures/scheme/sigstore/publisher.go`, reused, not a second table | R-SIG-081, R-SIG-082, R-SIG-083 (event, metrics); R-SIG-039's rows | `internal/formats/signatures.go`, `internal/signatures/upload/` (new), `internal/app/wire_signatures.go`, `internal/audit/events_signatures.go`, `internal/formats/formattest/host.go` | unit `internal/signatures/upload`, the virtual Sigstore, a transport that fails every request, about 0.5 s; unit `internal/audit`, milliseconds | 1.5 | PY-P4 |
| PY-P6 | The screens: **Published from** and the sentences of R-SIG-083 in the signature details of every format, a file's badge of an attestation, the guide's paragraph, the renders | R-SIG-083 (screens), R-PYPI-030 | `web/src/app/views/signatures/signature-report.ts`, `web/src/app/shared/signatures/`, `web/src/locale/messages*.xlf`, `internal/formats/pypi/guide/` (PY-7's), `web/e2e/renders/signatures.ts` | web unit about 1 s; renders `signatures-*` and `pypi-*`, four more | 1 | PY-P4, PY-10 (a stored attestation), PY-7 (the same guide, locale and renders) |
| PY-P7 | npm held to its repository: the statement from the version's `repository`, normalized; the check's record that the public root verified a bundle; the local endpoint's rule by the Sigstore steps | R-SIG-084, R-SIG-028's line | `internal/formats/npm/signatures.go`, `internal/signatures/job/job.go` (the evidence), `internal/meta/postgres/queries/signature_trust.sql` and its generated code, `internal/signatures/store/verdicts.go`, `test/integration/npm/`, `test/integration/signatures/` | unit `npm`, six spellings, 0.1 s; integration `signatures`, rows written, about 0.5 s; `npm`, a bundle of about 6 KB committed, about 1 s | 1.5 | PY-P4 |
| PY-10 | The local class: the field and its bounds, the check through the port, the provenance as a companion (one migration for the column of `pypi_files`), `Detect`, `Gate` and the declaration; R-SIG-002's and R-SIG-063's rows; the migration is `00250` (PY-P4 took `00248`, HELM-2 `00249`); from PY-P5's report: the host writes the publisher statement and returns it in the answer, attestations of a non-CI credential are refused unread, `formattest.Attestations` is the port's double; the reason R-PYPI-026 calls `predicate_unknown` is `version_unsupported` in the code (the spec takes the code's word); an issuer of GitHub Enterprise Cloud (`https://token.actions.githubusercontent.com/<slug>`) is refused as `publisher_mismatch` by `publisher.go`'s host derivation (read, not tested), mapped to `github.com` with a test in this package, since PY-10 makes it live; Q-SIG-459's claim that PyPA's publish action attaches attestations by default is marked [I], confirmed against the action's README (one request) | R-PYPI-026, R-PYPI-027 | `internal/formats/pypi/upload.go`, `hooks.go`, `signatures.go`, `internal/formatdata/pypi/`, a migration, `internal/formats/pypi/testdata/` (new), `test/integration/pypilocal/attestations_test.go`, `docs/spec/signatures.md` (two rows) | unit `pypi`, about 0.3 s; integration `pypilocal`, a wheel of about 400 bytes and attestations of about 12 KB committed, a CI token of the OIDC double, about 3 s | 2 | PY-P5 |
| PY-11 | The pages: `data-provenance` and `provenance`, absolute through `Host.Links`, `api-version` 1.3 in every class; from PY-10's report: a unit test of the signature worker with a provenance just over `signatures.max_object_size` (256 KiB, each attestation its own object below it), and a trashed file's provenance stays served as its `.metadata` does, recorded beside Helm's H-3320 | R-PYPI-028, R-PYPI-007's line | `internal/formats/pypi/index/`, `handlers_local.go`, the goldens of the virtual's tests | unit `pypi/index`, goldens of a few hundred bytes, about 0.1 s; integration within PY-10's case | 0.5 | PY-10, PY-5 (its goldens carry the version) |
| PY-12 | The remote: the map's provenance rows, the page's provenance at Quader's address, the fetch through the engine and `SignatureFetcher`, `Detect` over a stored provenance; R-SIG-026's row; from PY-10's report: the route `pypi.provenance.get` answers `404` on a remote and a virtual until PY-12 and PY-13; from PY-11's report (read, not tested): under a signature gate a `.provenance` download is likely judged as an artifact, because `SignatureGateFiles` matches the downloaded blob against `signature_objects.sha256` while a provenance's objects are keyed by each attestation's own digest; match `item_blob` too, with a gated `pypilocal` assertion | R-PYPI-029 (remote) | `internal/formats/pypi/remote.go`, `handlers_remote.go`, `signatures_fetch.go` (new), `test/pypistub/stub.go`, `test/integration/pypiremote/provenance_test.go`, `docs/spec/signatures.md` (one row) | unit about 0.2 s; integration `pypiremote`, sampleproject's wheel and provenance (about 14 KB), about 2 s | 1.5 | PY-11 |
| PY-13 | The virtual: a member's provenance at the virtual's address, served from that member; from PY-12's report: one assertion in the `pypiremote` case that a remote's file under the signature gate waits for the fetch and then passes (read in the code, not tested) | R-PYPI-029 (virtual) | `internal/formats/pypi/virtual.go`, `test/integration/pypivirtual/` | integration `pypivirtual`, about 1 s | 0.5 | PY-12, PY-5 |
| PY-18 | From PY-12's report: a signature document a remote stores before its file (a client reads a PyPI `.provenance` or npm's attestations first) is detected against no file and never again while it stays fresh, so the file waits under the gate until the upstream's bytes change: a stored document is detected again once the file it covers arrives, for every format with remote signature documents; from PY-13's report: an integration stack writes no shipped anchors (`quader migrate` does in an installation), so a test of a gate that trusts `sigstore-public` calls `DeclareWith` before the stack starts | R-SIG-026, R-PYPI-029, R-SIG-084 (remote) | `internal/signatures/` (the fetch and detection), `internal/formats/pypi/signatures_fetch.go`, `internal/formats/npm/` (its remote attestations), `test/integration/pypiremote/` | unit, milliseconds; integration `pypiremote`, the provenance read first, then the file, about 1 s | 1 | PY-12, PY-13 (the same files) |
| PY-19 | From PY-P6's report: (a) npm's publish guide (`internal/formats/npm/guide/publish.md`) says Quader "serves no attestations yet", which R-SIG-028 and the local class's `PublicProvenance` (docs/developer/signatures.md) no longer bear out: it says what is served, to whom and when, as the code does it; (b) the "No signature" sentence of a PyPI remote names the schemes in English in the German UI ("publish attestation, provenance attestation"): the scheme names get words of their own in `signature-words.ts`, both languages | R-SIG-028, R-SIG-083, R-PYPI-030 | `internal/formats/npm/guide/`, `web/src/app/views/signatures/signature-words.ts`, the locale files | unit: the guide's template and the sentence's words, milliseconds; one render of the German signatures screen | 0.5 | PY-P6 |
| PY-20 | From PY-19's report: (a) Q-SIG-103 chose that a local npm document names no `dist.attestations` "until stage 2", and stage 2 is built, so `npm audit signatures` still never reads a local package's provenance (npm fetches attestations only when the document names them, pacote `lib/registry.js`): revisit Q-SIG-103 and build the choice, the document naming `dist.attestations` where a servable bundle exists and its cached rendition following the verdict (option (b)'s verdict epoch, or a cheaper key the code allows), measured on the document's hot path; (b) the render screen `package-version-signatures` gets its German pass (`de: true`), which is how the English kind names went unseen; (c) one term for PyPI's attestation: the details say "Publisher attestation", the declared kind "publish attestation" (PEP 740's `publish/v1`): the Go kind, `kindNames` and the glossary row follow one word | R-SIG-028, Q-SIG-103, R-NPM-013, R-SIG-009 | `internal/formats/npm/` (the document and its cache key), `internal/signatures/` (the verdict's epoch if needed), `web/e2e/renders/screens.ts` (one flag), `web/src/app/views/signatures/signature-words.ts`, the glossary | unit, milliseconds; integration `npm`, a local version with a provenance and the document's `dist.attestations` before and after the verdict, about 1 s | 1.5 | PY-19 |
| PY-21 | From PY-20's report: (a) H-3345: a provenance held for a publisher mismatch keeps its `dist.attestations` named after an administrator blocks its signer, because the block's trust step writes no verdict for it and the package's revision does not move, so `npm audit signatures` then meets a 404: the block's trust step raises the revision of the held provenances' packages too, as it does for trusted ones (`Options.Follow`, `internal/signing/npmsign/provenance.go`); (b) one case in npm's e2e set: `npm audit signatures` against a local package with a verified provenance | R-SIG-028, H-3345 | `internal/signatures/job`, `internal/signing/npmsign/`, `test/integration/npm/`, `test/e2e/npm_…` | unit; integration `npm` about 1 s; e2e `npm` one client run, 10 to 20 s [I] | 1 | PY-20 |
| PY-17 | From PY-P7's report (H-3318): a remote's npm provenance held to the package's repository: `repository` stored on `npm_remote_versions` when a package document fills (one migration, the next free number once PY-10's `00250` landed), `Publishers` reads it there; the gap H-3318 closed | R-SIG-084 (remote) | `internal/formats/npm/` (remote fill, `signatures.go`), `internal/formatdata/npm/`, a migration, `test/integration/npm/` | unit `npm`, milliseconds; integration `npm`, a remote's provenance held, about 1 s | 0.5 | PY-P7, PY-10 (the migration's number) |

F2: 18.5 builder-days [I], and the attestations 10.5 more [I]. At most four builders, and no two at once in the same file:

| Builder | Days 1 to 5 | Then |
|---|---|---|
| 1 | PY-1, PY-2 and PY-3 (landed on 2026-12-12) | PY-5 (landed on 2026-12-12) |
| 2 | PY-P1, PY-P2 and PY-P3 (landed on 2026-12-12), PY-7 from day 5 (after PY-6) | PY-7 (landed on 2026-12-12), PY-15 (landed on 2026-12-12) |
| 3 | PY-6 (landed on 2026-12-12) | PY-8 (landed on 2026-12-12), PY-14 (landed on 2026-12-12) |
| 4 | — | PY-4 (landed on 2026-12-12), PY-9 (landed on 2026-12-12), PY-16 (landed on 2026-12-12) |

The longest chain is PY-1 → PY-2 → PY-3 → PY-4 → PY-5 → PY-9, about 11 days. PY-P1 to PY-P3 name no format: they hold a fixture format and
run in no format's leg.

The attestations, counted from the day they start, with PY-5 and PY-7 landed before PY-11 and PY-P6 need them:

| Builder | Days 1 to 4 | Days 5 to 9 |
|---|---|---|
| 1 | PY-P4 (landed on 2026-12-12), then PY-P5 (landed on 2026-12-12) | PY-10 (landed on 2026-12-12), then PY-11 (landed on 2026-12-12) |
| 2 | PY-P7 (landed on 2026-12-12), then PY-17 after PY-10 (landed on 2026-12-12) | — |
| 3 | — | PY-12 (days 7 to 8, landed on 2026-12-12), PY-13 (day 9, landed on 2026-12-12), then PY-18 (landed on 2026-12-12) |
| 4 | — | PY-P6 (day 7, after PY-10 and PY-7, landed on 2026-12-12), then PY-19 (landed on 2026-12-12), PY-20 (landed on 2026-12-12), PY-21 (in work since 2026-12-13) |

The longest chain is PY-P4 → PY-P5 → PY-10 → PY-11 → PY-12 → PY-13, about 8 days. PY-P5 and PY-P7 share no file (the port is a package of
its own; the npm query and the store's verdicts are PY-P7's); `docs/spec/signatures.md` is touched by PY-10 and PY-12 in one row each, one
after the other.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-PYPI-025). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]); F2's numbers are estimates [I] that the packages replace by measured ones in §17's PyPI column.

| Tier | F2 [I] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | about 5 (the format about 4, PY-P1 and PY-P2 about 1) | 88 | about 1 s of the unit job's wall time (3,108 package seconds ran in 12.2 minutes, about 4.3 at once) |
| Kit | 0.1 | 0.5 | under 1 s |
| Integration, package seconds | about 21: `pypilocal` 8, `pypiremote` 8 (9 with the mirror), `pypivirtual` 5 | 200 | about 21 s over the shards the areas go into |
| e2e leg, minutes | about 9: the step about 60 s, `make dev-up` and the image the rest, as the legs of Hugging Face and Ollama (7.2 to 8.7 minutes on `main` [V], §29, §33) | 18 | 0 on a push that does not change PyPI's own files; about 9 runner-minutes on one that does |
| Client image | Python's slim image with four pinned clients, about 250 MB unpacked; built when its key changes | — | 0 from the cache |
| Renders, tests / runner-minutes | about 12 / 2 | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 90,000 (one pair) | 111,186 | — |
| Nightly set, minutes | about 9 (`format-pypi`) | 18 | 0 |

- **What each e2e case shows that no cheaper tier does**: Twine's multipart form with its three digests and its reading of the `409`;
  Poetry's parse of Quader's HTML page and its own form through a virtual repository's target; uv's `--check-url` and its read of the
  `.metadata` before the wheel through a virtual repository over a remote; pip's credential from `.netrc`, an anonymous pip's `401`, and
  its hash check. The classes, the merge, the digests, the tombstone and the yank are the integration areas', with the requests as the clients
  send them.
- **No size.** Payloads are wheels and sdists of 300 to 600 bytes built at test time; "many" (a project page of many files) is a unit
  case of the model, not data.

**The attestations' tests** [I], each behaviour once at the cheapest tier. None reaches Sigstore's or pypi.org's services: the public root
is the release's snapshot, a private one a virtual Sigstore's, and the stub serves pypi.org's recorded bytes.

| Tier | Cases | Data | Seconds |
|---|---|---|---|
| Unit, platform | the conversion, the table of kinds, every reason (PY-P4); the port, offline, the statement of a token (PY-P5); npm's repository spellings (PY-P7) | sampleproject's provenance of 9,060 bytes; bundles of a few kilobytes made in the test | about 1.6 package seconds |
| Unit, format | the field's bounds and steps 1 to 3, `Detect`, `Gate` (PY-10); the goldens at 1.3 (PY-11); the map's rows (PY-12) | strings and objects of a few kilobytes | about 0.6 |
| Integration | `pypilocal` an attested upload and three refusals (PY-10, PY-11); `pypiremote` the fetch, the background job and two verdicts (PY-12); `pypivirtual` the member's provenance (PY-13); `npm` two verdicts and `signatures` the endpoint's rule (PY-P7) | a wheel of about 400 bytes and about 12 KB of attestations; sampleproject's wheel and provenance, about 14 KB; an npm bundle of about 6 KB; all committed, about 32 KB together | about 7.5 over five areas |
| e2e | none (Q-PYPI-48): Twine's field is the JSON the integration area sends, and pip and uv read no provenance | — | 0 |
| Web unit, renders | the words of **Published from**, the sentences (PY-P6) | the renders' seed | about 1 s; four renders, under a runner-minute |

**With 25 formats.** The platform's cases run once whatever the number of formats: about 1.6 unit seconds and 0.5 integration seconds. A
format whose protocol names a publisher adds its `Detect` case and one integration case of 1 to 3 s in its own area; one that names none
adds nothing. No leg and no nightly lane grows: a push of shared signature code runs the cheap tiers and npm's leg as before, and npm's leg
gains no case.

**With 25 formats.** F2 adds constants and nothing per other format: three integration areas of about 21 s, about 5 unit seconds, one leg
of about 9 runner-minutes that only PyPI's own paths start, and about 9 minutes in a lane of the nightly. Under the structure §4.4 measured
(every push starting every format's leg) a mean format cost about 28.5 runner-minutes per push (12.6 infra, 7.2 client, 8.7 repeated [V]) and 25 formats 939; under the owner's rule of
2026-11-20 a push of shared code runs npm's leg alone, so PyPI adds 0 to such a push and about 9 to its own. Fifteen more formats of this
shape add about 135 nightly minutes, about 45 per lane over three lanes [I]; lane 2 stood at 150 to 159 minutes after Ollama, below lane 1's
260 [V, §33]. The platform's cases (the document-first fill, the yank) run once with the fixture format, whatever the number of formats.

## Screens

By the owner's "simple by default" (R-UI-067): **New PyPI repository** offers local, remote and virtual. The remote's plain path is the
key, **Upstream URL** (`https://pypi.org/simple/` in the field, **PyPI** as the one-click choice), **Authentication** at None and **Test
connection**, whose hint names `…/simple/` when the URL is a site. The virtual's is the key, **Members** and **Deploy target**. A
version's page shows the summary, **Requires Python**, the license, the dependencies, the README and **Files**: kind, Python and platform
in words, size, upload time and **Download**, the SHA-256 in a row's details (Q-UI-2017, R-UI-283). A yanked version carries **Yanked**
with its reason; the version's menu offers **Yank version** (Q-UI-2016). Rendered before landing in both schemes, wide and narrow, with a
version of six wheels and an sdist, a yanked version and the three creation flows (hard rule 11).

An attested file carries the signature badge in **Files**; its details say **Published from** "GitHub · acme/tools · workflow
release.yml" and keep the certificate's identity, the log index and the statement's digest in the technical details (R-PYPI-030,
R-SIG-083). No form gains a setting: the publisher is the uploading CI job (Q-SIG-451).

## Questions for the owner

None open. The owner answered the first question of this plan on 2026-12-12: PEP 740 attestations are kept, verified against the publisher's identity
and served, option (c) ([Q-PYPI-38](../../spec/formats/pypi.md#q-pypi-38--pep-740-attestations-are-kept-verified-against-the-publishers-identity-and-served)),
specified in R-PYPI-026 to R-PYPI-030 and R-SIG-080 to R-SIG-084. The question that followed from it was decided by the development agent
by rules.md §5 (it changes nothing the owner chose, needs no act of his and costs nothing): option (a).

**What does a keyless signature of the public Sigstore read as where the format names no publisher?** Decided: (a).

PyPI's provenance names its publisher, and npm's registry holds a provenance to the package's `repository`; R-SIG-080 holds both to that
statement. An OCI image's cosign signature and a generic file's `<file>.sigstore.json` name no publisher: nothing but an anchor says who
should have signed. The shipped `sigstore-public` takes every identity (R-SIG-017), so such a signature reads **Verified · public**
whoever made it, and a gate that accepts any anchor passes it
([H-1194](../../security/artifact-signatures.md#h-1194--a-gate-that-accepts-any-anchor-passes-what-any-identity-of-the-public-sigstore-signed)).

| Option | For | Against |
|---|---|---|
| (a) As today: **Verified · public** for any identity of the public Sigstore, the identity in the details; a repository that wants a named publisher chooses identity anchors at its gate (R-SIG-061) (decided) | Nothing to build; the gate already narrows per repository | A plain user reads "Verified" for an image signed by anyone's account of the public Sigstore |
| (b) Without a statement, a keyless signature of the public Sigstore reads **Signed · signer not trusted** until an identity anchor of the installation or the project names it | "Verified" means a named publisher in every format | Every public image signed keyless by its release workflow (the Kubernetes project's and Chainguard's [I]) turns "not trusted" in every installation at once, and administrators write anchors to undo it; about 1 builder-day (a package PY-P8) |
| (c) A list of trusted publishers per repository for OCI and generic, in its details | A repository names its publishers | A setting beside the gate's chosen anchors that says the same; about 3 builder-days |

Decided: (a), because the details already name the identity and the gate's chosen anchors already let a repository demand a named
publisher, so (b) would make every administrator restore by hand what reads correctly today, and (c) would add a second setting for what
the gate's anchors express. The owner's rule that verifies against the publisher's identity (Q-PYPI-38) holds wherever a format names a
publisher (R-SIG-080); where none is named there is nothing to hold the signature to.
