# Terraform registry · phase plan · base `main` at `4c8c1271d`

> **State (2026-12-10):** planned, nothing built. Phase A (TF-1 to TF-5) is what the provisioning pipeline needs; phase B (TF-6 to
> TF-9) completes the format. Open: the owner's two questions at the end (where the pipeline's state lives; whether phase B also goes
> before Hugging Face). The specification is [formats/terraform.md](../../spec/formats/terraform.md); its platform parts are
> [endpoints.md](../../spec/endpoints.md) R-EP-021, Q-EP-100 and Q-EP-101.

For the orchestrator. The owner's decision of 2026-12-10: "Ich habe festgestellt, dass wir für unseren Quader noch ein Terraform
Module/Provider brauchen um damit die provisionierung über die Pipeline laufen kann. Dafür müssen wir neben dem Provider/Module an sich
aber auch die Registry dafür aufbauen. Das werden wir noch vor hugging face u.ä. einschieben." Quader's own provider and modules are
planned beside this (`docs/spec/terraform-provider.md` and `docs/projektplan/plans/terraform-provider-plan.md`, by their own planning); this plan is the
registry they are fetched from. Marks: [V] read or measured, [I] derived. Builder-days are [I] throughout.

## 1 · What the pipeline needs

A job of the provisioning pipeline runs `terraform init` (or `tofu init`) against a configuration that names
`quader.example.com/<ns>/quader` as a provider and `quader.example.com/<ns>/<module>/<system>` as modules. For that, Quader has to:

| Step of `init` | What Quader answers | Requirement | Package |
|---|---|---|---|
| Discovery on the host of the address | `/.well-known/terraform.json` of the repository the host is bound to | R-TF-002 | TF-1, TF-3 |
| Module versions, download, archive | the module protocol; the archive URL carries a grant | R-TF-005, R-EP-021 | TF-2, TF-3 |
| Provider versions, download answer, zip, `SHA256SUMS`, signature | the provider protocol; the repository's key signs | R-TF-007, R-TF-008 | TF-4 |
| The token | `TF_TOKEN_<host>` from the job's exchange; Bearer on the API, grants on the files | R-TF-009 | TF-2, TF-5 |

Publishing the provider and the modules is a `curl` of the release directory and of an archive (R-TF-004, R-TF-006), from the provider's
own release pipeline.

**How `init` gets the provider and the modules with the job's short-lived token** (the coordinator's question of 2026-12-10): the job
exchanges its OIDC ID token at its start (R-CI-007; the snippet of R-CI-027 sets `QUADER_TOKEN`) and then exports
`TF_TOKEN_<host>="$QUADER_TOKEN"`, the host with `.` written `_` and `-` written `__` [V: both clients' `collectCredentialsFromEnv`].
Terraform (1.2 and later) and OpenTofu read the variable in every process, so a token minted at the job's start works without a file
and without a credentials helper; a credentials helper is **not** needed. They send it as `Authorization: Bearer` to discovery, the
version lists and the download answers; the files those answers name are fetched without a credential [V: both clients' source], which
is why their URLs carry the download grant (R-EP-021), bound to the same token. A job longer than the token's life (15 minutes by
default, R-CI-016) exchanges again before its next client command; a GitLab job presents the same ID token, valid until the job
timeout. Only a host with a port other than 443 needs the `credentials "<host>:<port>"` block of a CLI configuration file instead,
because the variable's name cannot carry a port. The mapping that issues the token needs `read` on the bound repository; which pipeline
may provision, and its other rights, is the provider plan's design.

## 2 · Packages

| ID | Content | Requirements | Builder-days [I] | Depends on | Needed by the provider's first pipeline |
|---|---|---|---:|---|---|
| TF-1 | Platform: a format declares its bound-host paths; the dispatcher resolves a binding per format; the route-table check takes them | R-EP-006 (Q-EP-101), R-TF-002 (dispatch part) | 1.5 | — | yes |
| TF-2 | Platform: the download grant (mint, verify, redact), declared per route | R-EP-021 (Q-EP-100) | 2 | — | yes |
| TF-3 | The format `terraform`: skeleton, local modules (publish, protocol, archive), discovery, names, actions, delete and reindex, kit, data port, migration | R-TF-001 to R-TF-005, R-TF-010, R-TF-011 | 3.5 | TF-1, TF-2 land first | yes |
| TF-4 | Local providers: multipart publish, zip validation, `h1:`, the RSA generator, `tf_signing_keys`, signing at publish, provider protocol, the signature layer's row | R-TF-006 to R-TF-008 | 4 | TF-3 | yes |
| TF-5 | Client surface: setup templates and guide, the bound host in the setup data, the CI snippet `format=terraform`, screens, the e2e set and leg with three client images | R-TF-009 (snippets), R-TF-012 to R-TF-014 | 3 | TF-3; its provider cases TF-4 | the e2e proof and the snippets yes; the screens no |
| TF-6 | Remote providers: network mirror, fill and verification, presets, catalogue, probes, held versions, purger, `test/terraformstub` | R-TF-015, R-TF-016, R-TF-018, R-TF-019 (providers) | 5 | TF-4 | no |
| TF-7 | Remote modules: protocol through a remote, GitHub location to cached archive | R-TF-017, R-TF-019 (modules) | 3 | TF-6 (the stub) | no |
| TF-8 | Virtual repositories | R-TF-020 | 3 | TF-6, TF-7 | no |
| TF-9 | Key rotation and the re-sign job | R-TF-021 | 1 | TF-4 | no |

Phase A: TF-1 to TF-5, about 14 builder-days. Phase B: TF-6 to TF-9, about 12. If the provider is published only to the public
registries and Quader merely caches it, TF-6 replaces TF-4 among the "needed" packages; the provider plan decides where it publishes.

## 3 · Each package

### TF-1 · Bound-host paths per format

- Files: `internal/formats/catalog/bastion.go` (`Facts.BoundPrefixes` returns a declared list besides the derived `/v2/`), the facts'
  new member in `internal/formats/catalog`, `internal/api/dispatch/registry_target.go` (`BoundRepository` per format instead of
  `registryFormat`), `internal/app/app.go` (the `nil` of `httpserver.CheckRouter` becomes the declared paths),
  `internal/httpserver/routetable.go` (`CheckRouteTable` admits declared paths below `/.well-known/`); the ADR of the contract change;
  R-ARCH-008's block and `TestR_ARCH_008_TheWrittenContractEqualsTheCode`; bastion.md Q-BAS-183 revisited.
- Tests: unit, a test format that declares `/.well-known/x.json`: reaches the bound repository; a binding to a repository of another
  format answers `404`; `/v2/` stays in path mode on a host bound to it; the route-table check passes the declared path and still fails
  an undeclared one. Data: none. About 1 s.

### TF-2 · Download grant

- Files: `internal/auth` (the grant as a credential on declaring routes, beside the link of `link.go`), the key derivation from
  `internal/secrets/keyring.go` (HKDF, info `quader download-grant v1`), the route's declaration in `internal/formats/route.go` and its
  check in `Register`, a `Host` service that mints a grant for the request's token, `server.download_grant_ttl` in
  `internal/config/server.go`, the scrubber of R-OPS-013; R-AUTH-001's text; an ADR (the contract gains a route field and a host
  service).
- Tests: unit, the acceptance of R-EP-021 (mint, verify, every refusal, revoked token, `Authorization` first, redaction). Data: none.
  About 2 s. Integration: none of its own; TF-3's area uses it.

### TF-3 · The format and local modules

- Files: `internal/formats/terraform/` (descriptor, facts with the bound path `/.well-known/terraform.json`, routes, `Match`,
  `Classify`, publish of modules, the documents, `Signatures()` returning the format's declaration for modules, `WriteError`),
  `internal/formatdata/terraform/` and a migration with the next free number (`tf_*` tables: versions, files, tombstones), `formatPorts` in
  `internal/app/wire_formats.go`, `internal/formats/all/all.go`, `api/openapi.yaml` (`FormatName`), the rows of
  `TestR_API_053_EveryFormatNamesItsClients`, `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed` (none, Q-TF-16),
  `TestR_STOR_071_EveryFormatDeclaresWhetherItsClientsCheck` (none), `TestR_SIG_002_EveryFormatDeclaresItsRowOfTheSpecification`,
  `TestR_AUTHZ_005_…`, `TestR_UI_052_…`; authorization.md R-AUTHZ-007 (Q-AUTHZ-440 reserved).
- Tests: unit (grammars, routes, documents, crafted archives, the kit with its fixture, the fuzz target of `Match`), about 40 package
  seconds; integration area `terraformlocal` (shard a): publish, idempotence, `409`, `422`, discovery on a bound host, the grant with a
  PAT and with a CI token, delete, restore, reindex; about 40 s; data under 10 KB.

### TF-4 · Local providers and the signing key

- Files: `internal/openpgp/secret.go` (an RSA 3072 generator beside `Generate`, which makes EdDSALegacy only), the provider routes and
  publish in `internal/formats/terraform/`, multipart as in `internal/formats/nuget/handlers_publish.go`, `h1:` hashing, the key table
  and its creation hook in `internal/formatdata/terraform/` (sealed as the Debian keys of `internal/formatdata/deb/keys_store.go`), the
  signing-key read in the management API, signatures.md R-SIG-002 and R-SIG-063 (Q-SIG-440 reserved), repositories-and-proxy.md R-REPO-009
  (Q-REPO-520 reserved), backup-and-restore.md R-BAK-004.
- Tests: unit (RSA key, signature read back by `openpgp.VerifyDetached`, `SHA256SUMS` rendering, multipart and zip validation, `h1:`
  against a vector Terraform's hash function computed once), about 30 package seconds with a fixture key (generating RSA 3072 per test
  would cost about a second each [I]); integration `terraformlocal`: publish, the key row sealed, the publisher's signature kept and not
  served, about 25 s; data: two zips of a few hundred bytes.

### TF-5 · Client surface and the e2e leg

- Files: setup templates and guide in `internal/formats/terraform/guide/`, the bound host and the `TF_TOKEN` name in
  `internal/formats/setup.go` (`SetupData` gains the host; a template function makes the variable name),
  `web/src/app/features/guides/guide-titles.ts` and the German units, the lists of `web/src/app/shared/per-format.ts`'s tables (step 9 of
  the checklist), `internal/ci/mappings_snippet.go` (`format=terraform`) and `mappings_snippet_providers.go` (`clientScript`), the screens
  (creation, key panel, module and provider versions), `deploy/dev/e2e.sh` (set `terraform`, `TERRAFORM_CLIENTS=1`),
  `deploy/dev/values-dev.yaml` (`endpoints.default.hostRoots` binds the main dev host to `e2e/terraform`), `test/e2e/terraformclients/`
  (one image per client release, pins in `tools/versions.env`), `test/e2e/terraform_*_test.go`, `.github/scripts/client-images.sh`,
  `.github/scripts/e2e-legs.sh`, `internal/tools/ciworkflows/e2elegs_test.go`, `release.yml` job `e2e-terraform`, `performance.yml` job
  `format-terraform`, `web/e2e/renders/selection.ts` (`BUDGET` at most 12), the format's row in
  [test-cost.md](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09).
- Tests: unit (snippets, kit check 8, the variable name), seconds; e2e set `terraform`: publish a module and a two-platform provider with
  `curl`, `init` with Terraform 1.5.7 and the newest Terraform through `TF_TOKEN_<host>` and with the newest OpenTofu through the
  `credentials` block, a tampered `SHA256SUMS.sig` refused by each; about 1 to 2 minutes of tests; data under 50 KB.
- Not verified: whether the client pods can reach the main dev host on port 443 (the forwarder of the Ansible images listens on the
  edge port), which `TF_TOKEN_<host>` needs; otherwise both Terraform versions use the `credentials` block and `TF_TOKEN_<host>` is proved
  by the unit test of its name alone.

### TF-6 to TF-9 · Phase B

- TF-6: the mirror routes, the fill with verification (Q-TF-14), stored upstream documents, held versions, `Descriptor.Probes`,
  `Catalogue`, `VersionCanon`, `DownloadUnit` (`DownloadUnitFile`), the purger in `internal/backup/fixup`, the presets, `test/terraformstub`
  on `test/stubkit` (discovery, both protocols, a release host, a codeload route, a counting mode); integration area `terraformremote`
  (shard c), about 40 to 60 s; the e2e set's mirror case.
- TF-7: the module protocol through a remote, the GitHub location translation (Q-TF-12); unit tables, one e2e case.
- TF-8: the virtual class, merge, the mirror's dispatch by host, uploads to the deploy target; integration area `terraformvirtual`
  (shard d), about 20 to 40 s.
- TF-9: the `next` key, the re-sign job, promotion; one integration test in `terraformlocal`, about 10 s.

## 4 · Order and parallelism (at most four builders)

| Days [I] | Builder 1 | Builder 2 | Builder 3 |
|---|---|---|---|
| 0 to 2 | TF-1 | TF-2 | TF-3 (format code; lands after TF-1 and TF-2) |
| 2 to 4 | TF-4 (key and generator first; lands after TF-3) | TF-5 (client images, e2e set, snippets) | TF-3 to its landing |
| 4 to 8 | TF-4 | TF-5 (provider cases once TF-4 lands) | — |
| 8 to 13 | TF-6 | TF-9 | TF-7 (after TF-6's stub) |
| 13 to 16 | TF-8 | — | — |

Phase A ends after about 8 working days with three builders [I]; a fourth adds nothing there, because TF-3 and TF-4 are one chain on one
format package. Phase B takes about 8 more. The provider plan's packages can run beside phase A from its first day; its pipeline's first
green run needs TF-1 to TF-4 landed and is proved by TF-5's leg.

## 5 · Reused or new, along the checklist of [How to add a format](../../developer/formats.md#how-to-add-a-format)

| Step | Reused as it is [V] | New |
|---|---|---|
| 1 Spec page and README row | — | written with this plan |
| 2 Format package | `formats.Base`, `formats.MatchRoutes`, `Register`'s checks, `untrusted.NewZip` and `untrusted.NewTarGz`, multipart as NuGet's push | the format's routes and documents; the provider zip limits |
| 2 Bound host | the binding's configuration (`internal/config/endpoints.go`: `host_roots`, the main host accepted by `resolveEndpoint`), `httpserver.ReservedWellKnownPrefix` | `BoundPrefixes` declared, `BoundRepository` per format (TF-1) |
| 2 Signatures | `internal/openpgp`: `DetachSign`, `VerifyDetached`, `ParseSecret` (RSA ≥ 3072 already accepted) | an RSA generator (`Generate` makes EdDSALegacy only) |
| 2 Remote requirements (TF-6) | the remote engine, probes, catalogue, version canon, held versions, the purger registry | the format's adapters |
| 3 Side tables | the data port, `formatPorts`, the stored-secret key ring (`secrets.KeyRing.Seal`) | `tf_*` tables, `tf_signing_keys` |
| 4 to 5 Registration, OpenAPI | `all.go`, the `FormatName` enum | one entry each |
| 6 Kit, setup, guide, integration areas | `formattest.Run`, kit check 8, the shard rule of Q-ARCH-565 | templates, guide, areas `terraformlocal`, `terraformremote`, `terraformvirtual`; `SetupData` gains the bound host |
| 6 Authentication of the files | the CI exchange and its tokens, R-ARCH-029's grant form (specified, not built) | the download grant (TF-2) |
| 7 e2e leg | the leg template, `e2e.sh`, `client-images.sh`, `e2e-legs.sh` | the set, three client images, `test/terraformstub` (TF-6) |
| 8 Bastion | the generic error shape | facts only; the Bastion's handling of the discovery path is not checked here |
| 9 Screens | `per-format.ts` and its lists | the key panel, the provider's platforms table |
| 10 Coverage | `make coverage` | — |

## 6 · What it costs in CI

Against the per-tier budget of [test-cost.md](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09) (means of
today's five formats [V]: unit 88 package seconds, integration 200 s, e2e leg 18 minutes, nightly set 18 minutes, 76 render tests or
about 13 runner minutes):

| Tier | Terraform [I] | Adds to a push that does not touch the format | Adds to a push that does |
|---|---|---|---|
| Unit | 60 to 90 package seconds (about 20 s of the job's wall time) | about 20 s | the same |
| Kit | under 1 s | — | — |
| Integration | 100 to 150 s over shards a, c and d | 100 to 150 s spread over three shards | the same |
| e2e leg | about 12 minutes: about 10 of a leg's infrastructure, 1 to 2 of clients | nothing (the leg starts only on the format's own files) | about 12 runner minutes |
| Nightly | about 12 minutes, in the lane that ends first | — | — |
| Renders | at most 12 pairs, about 30 to 40 render tests, about 5 to 6 runner minutes | only on a push that touches the screens | the same |

A constant per format, nothing added to another format's leg; payloads are bytes to kilobytes. The three client images are a Terraform
or OpenTofu release binary on a small base image each; their size is not measured.

## 7 · Not verified, and the gaps it leaves

- Terraform 1.5.7 reading a SHA-512 signature of an RSA key made by ProtonMail go-crypto: only the e2e set can show it (x/crypto v0.59.0
  no longer holds `openpgp`).
- That `terraform init` never runs the provider's executable (the e2e set's tiny provider shows it).
- The current text of registry.terraform.io's terms (Q-TF-13 rests on quotes of 2023).
- Whether the owner's Ceph object gateway supports the conditional writes of the `s3` backend's `use_lockfile` (question 1).
- Gaps opened by the format, on its page: H-2961 (grant URLs), H-2962 (deploy permission runs code in pipelines), H-2963 (module
  locations outside GitHub), H-2964 (provider binaries unscanned), H-2965 (remote modules unverified).

## 8 · Questions to the owner

Only what rules.md, decisions.md and CLAUDE.md do not answer; everything else is decided as `Q-TF-*` on the spec page. One at a time.

### Question 1 · Where does the provisioning pipeline keep its Terraform state?

The catalog lists a state backend in Quader (PKG-TF-003, PKG-TF-018 to PKG-TF-022). The pipeline cannot run `apply` without a state,
and the brief forbids planning one silently.

| Option | What it means | Cost | For | Against |
|---|---|---|---|---|
| (a) The CI system's own state (GitLab-managed Terraform state through the `http` backend) | The project that runs the pipeline holds it | nothing in Quader | No infrastructure; locking included | Only for a pipeline on GitLab; GitHub Actions has none (not verified this session) |
| (b) **The `s3` backend on a bucket of the installation's object store, `use_lockfile = true`** (recommended) | A bucket next to Quader's, not inside Quader | a bucket and a key; nothing in Quader | Both clients support it [V: their s3 backend pages]; independent of Quader, so a broken Quader can still be repaired by the pipeline | Whether the Ceph object gateway honours `If-None-Match` for the lock file is not verified; fallback (c) |
| (c) The `kubernetes` backend (a Secret per state, a Lease as lock) | State in the cluster | nothing in Quader | Runners in the cluster reach it | Secrets have a size limit; not verified this session |
| (d) The `pg` backend on a PostgreSQL database | A database of its own | a database | Locking by advisory locks | Another database to run; not verified this session |
| (e) Build Quader's state backend (catalog entries above) | A repository type with locking, encryption, history | 6 to 10 builder-days [I] and a new protocol | Everything in one product | Circular for this pipeline: a Quader that fails holds the state needed to repair it |

**Recommendation: (b)**, because it needs nothing from Quader and keeps the pipeline able to repair the installation it provisions; (c)
if the gateway refuses the conditional write. Quader's own state backend stays in FULL.md for a later phase.

### Question 2 · Does phase B also go before Hugging Face?

"Das werden wir noch vor hugging face u.ä. einschieben" names the registry; the pipeline needs only phase A.

| Option | What it means | Cost | For | Against |
|---|---|---|---|---|
| (a) **Phase A before Hugging Face, phase B after it in FULL.md's order** (recommended) | The pipeline runs about 8 working days after the start [I]; Hugging Face starts then | Hugging Face waits about 8 days | The pipeline as early as possible; Hugging Face, whose planning already runs, is delayed least | A Terraform repository without remotes until phase B |
| (b) Phases A and B before Hugging Face | The format complete in one go | Hugging Face waits about 16 days [I] | One format finished before the next starts | Eight more days before Hugging Face for remotes no one has asked for yet |

**Recommendation: (a)**, because the owner's reason for the format is the pipeline, and phase A serves it whole.
