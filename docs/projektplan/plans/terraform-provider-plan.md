# Plan: Quader's Terraform provider and module

> **State (2026-12-10):** open, planned; nothing built. Specified on [terraform-provider.md](../../spec/terraform-provider.md)
> (R-TFP-001 to R-TFP-012) and, for the pipeline chosen in the admin panel, on [ci-federation.md](../../spec/ci-federation.md)
> (R-CI-040, R-CI-041) and [authorization.md](../../spec/authorization.md) (Q-AUTHZ-445 to Q-AUTHZ-447). The owner answered both
> questions on 2026-12-10 ([below](#the-owners-answers)). The registry that serves the provider and the module to `terraform init` is
> the Terraform format's work, planned beside this one in [terraform-registry-plan.md](terraform-registry-plan.md). Built after the
> session of 2026-12-10, which plans only.

Written on 2026-12-10 against `main` at `4c8c1271d`. Marks: **[V]** read in the code, `api/openapi.yaml` or a cited source that day;
**[I]** estimated or inferred. Builder-days and seconds are [I].

## The owner's words

- 2026-12-10: "Ich habe festgestellt, dass wir für unseren Quader noch ein Terraform Module/Provider brauchen um damit die
  provisionierung über die Pipeline laufen kann. Dafür müssen wir neben dem Provider/Module an sich aber auch die Registry dafür
  aufbauen. Das werden wir noch vor hugging face u.ä. einschieben."
- The same day: "Bedenke bitte dass wir für die Provisionierung von Quader zwar Token Auth unterstützen, aber es soll auch wieder
  möglich sein, die Provisionierung Ci-Token based vorzunehmen. Hierfür kann im Admin Panel eine Pipeline gewählt werden."

## What exists and what is missing

| Piece | Today [V] | Missing |
|---|---|---|
| Static token | a personal or technical token with `admin: true` reaches every management operation its owner's roles allow | nothing |
| CI token | the exchange, mappings with pins, the picker, freezing, revocation; `ciGate` refuses every management operation except two declared `x-quader-ci: admitted` | the tier `provisioning`, the scope item `admin`, the bundle, the declarations, the guard (R-CI-040) |
| Audit | `Actor{Kind, ID, Name, TokenID, AuthMethod}`; the job only in the issuance record | the job on every CI token's event (Q-AUTHZ-447) |
| API for Terraform | ETag and `If-Match`, merge patch, reads that give every input for project, repository, policy and CI mapping | `Idempotency-Key` on six creates: project and system CI mappings, cleanup rules, CI issuers, limit assignments, property sets (R-API-014 says every create takes it) |
| Client | oapi-codegen pinned by the `tool` directive, models and server only (`internal/api/v1/gen/cfg.yaml`) | a client configuration |
| Configuration as code | R-OPS-029 to R-OPS-032 specified, not built; `config_as_code.secrets_dir` only | the owner's question 2 |

## The packages

| Id | Content | Requirements | Builder-days [I] | Depends on |
|---|---|---|---|---|
| TFP-1 | The server side of a provisioning pipeline: tier, routes, scope item, bundle, gate, guard, audit actor; the six missing idempotency keys | R-CI-040, R-CI-007, R-CI-013, R-API-002, R-API-014, Q-AUTHZ-445 to Q-AUTHZ-447 | 3 | none |
| TFP-2 | The screen **Provisioning pipelines** | R-CI-040, R-UI-035 | 2 | TFP-1 |
| TFP-3 | Provider core: binary, configuration, token, generated client, version warning, the rules every resource shares; `quader_project`, `quader_project_member`, data `quader_project`; the acceptance harness | R-TFP-001, R-TFP-003 to R-TFP-006, R-TFP-010 | 3 | none; its provisioning case needs TFP-1 |
| TFP-4 | `quader_repository` and the generator of its format blocks; write-only password; data `quader_repository`, `quader_repository_defaults` | R-TFP-007, R-TFP-008, R-TFP-010 | 3 | TFP-3 |
| TFP-5 | `quader_project_policy`, `quader_project_ci_mapping`, `quader_ci_mapping`; data `quader_ci_issuer` | R-TFP-009, R-TFP-010 | 2.5 | TFP-3 |
| TFP-6 | Release: zips, sums, signature, manifest from the tag in `build.yml`; publish to Quader's Terraform repository; `tfplugindocs` docs and their check; the manual page and the developer page | R-TFP-002 | 1.5 | TFP-3 to TFP-5; the registry's provider protocol and upload (S1), who signs (S3) |
| TFP-7 | The module `quader-project` and the snippet `format=terraform` | R-TFP-011, R-TFP-012 | 1 | TFP-4, TFP-5, TFP-1; the registry's module protocol and upload (S2) |
| TFP-8 | The marker of what a pipeline writes: its record, the member `managedBy` of five reads, the header, the screens' notice and the restricting acts' confirmation | R-TFP-013, Q-TFP-12 | 1.5 | TFP-1 |
| | **First cut** | | **17.5** | |

Later, each its own package when asked: L1 R-CI-041, a project's provisioning pipeline (2); L2 the platform resources of the table on
the spec page (cleanup rules, identities, global policies, role bindings for a static token, limits, endpoints, webhooks, settings;
about 0.5 each); L3 ephemeral technical tokens (1); L4 validate-only writes for plan-time checks by the server (a requirement first).

### TFP-1 · The server side

- Files: `internal/ci/mappings_provisioning.go` (new, the tier after [mappings_every_job.go](../../../internal/ci/mappings_every_job.go)),
  `internal/ci/claims/check.go` (the tier's save rules), [exchange_scope.go](../../../internal/ci/exchange_scope.go) (`admin`),
  [select.go](../../../internal/ci/select.go) and [exchange_tx.go](../../../internal/ci/exchange_tx.go) (the contribution only with
  `admin`), `internal/authz/provisioning.go` (new, the bundle within its projects),
  [authorize.go](../../../internal/api/v1/authorize.go) (`ciGate`), `internal/api/v1/ci_provisioning_api.go` (new),
  `api/openapi.yaml` (routes, `CiProvisioning`, `x-quader-ci: provisioning` on the admitted operations),
  [event.go](../../../internal/audit/event.go) (`Actor.CI`), a migration for the tier's check; `Idempotency.Do` in
  `ci_project_api.go`, `ci_mappings_api.go`, `cleanup_api.go`, `limits_api.go`, `properties_api.go` and the CI issuers' create.
- Tests: unit `TestR_CI_040_TheGateAdmitsAProvisioningTokenOnDeclaredOperationsOnly` and
  `TestR_CI_040_NoGuardedOperationDeclaresProvisioning` (tables over the document, under 1 s), `TestR_CI_040_TheSaveRulesOfAChoice`
  and `TestR_CI_040_TheBundleHoldsWithinItsProjects` (under 1 s); integration area `ci`:
  `TestR_CI_040_AChosenPipelineProvisionsAndMeetsTheGuard`, `TestR_CI_040_DeletingTheChoiceEndsItsTokens`,
  `TestR_CI_040_TheAuditNamesTheJob` (tokens of `test/cistub`, no artifact, about 6 s together); `TestR_API_014_EveryCreateTakesAnIdempotencyKey`
  (unit over the document, under 1 s).

### TFP-2 · The screen

- Files: `web/src/app/features/ci/provisioning-list.ts` and its dialog (new, after [every-job.ts](../../../web/src/app/features/ci/every-job.ts)
  and [pipeline-picker.ts](../../../web/src/app/features/ci/pipeline-picker.ts)), the route in `ci.routes.ts`, the translation files.
- Tests: a component spec (about 2 s); the renders of both schemes, wide and narrow, before it lands (hard rule 11), one screen more in
  the render legs (about 10 to 20 s per leg).

### TFP-3 · The provider core

- Files: `cmd/terraform-provider-quader/main.go`, `internal/tfprovider/` (provider, client wrapper, shared resource rules, project,
  member, data source), `internal/tfprovider/client/cfg.yaml` (oapi-codegen, `client: true`), `go.mod` (terraform-plugin-framework,
  terraform-plugin-go, terraform-plugin-testing; `tfplugindocs` as a `tool`), an architecture test in `internal/archtest`,
  `tools/versions.env` (`TERRAFORM_VERSION`, `TOFU_VERSION` and their SHA-256 per platform) with a Make rule as promtool's,
  `test/integration/tfprovider/` (new area, shard b by the Makefile's rule).
- Tests: unit `TestR_TFP_004_…` (the shared rules against `httptest`: idempotency, `412`, retries, the epoch; about 1 s),
  `TestR_TFP_001_TheServerDoesNotLinkTheProvider` (archtest); integration `TestR_TFP_005_AProjectsLifeCycle`,
  `TestR_TFP_006_AMemberChangedOutsideShowsAsDrift`, `TestR_TFP_003_AProvisioningTokenCreatesAProject` (needs TFP-1); about 25 s.

### TFP-4 · Repositories

- Files: `internal/tfprovider/repository*.go`, the generator `internal/tfprovider/gen/` reading `Repository`'s members from
  `api/openapi.yaml`, its `go generate` check.
- Tests: unit `TestR_TFP_007_EveryFormatBlockMapsBothWays` (one row per format, milliseconds),
  `TestR_TFP_008_TheWriteOnlyPasswordIsSentOnlyWhenItMust`; integration `TestR_TFP_007_LocalRemoteAndVirtual` (a stub upstream,
  no artifact), `TestR_TFP_008_ThePasswordIsInNoStateAndNoPlan`; about 20 s.

### TFP-5 · Policies and CI mappings

- Files: `internal/tfprovider/policy.go`, `ci_mapping.go`, `ci_issuer_data.go`.
- Tests: unit `TestR_TFP_009_MatchIsComparedNormalized`; integration `TestR_TFP_009_AProjectCiMappingFromAPick`; about 10 s.

### TFP-6 · Release and documentation

- Files: `hack/release/terraform-provider.sh` (zips, sums, manifest, signature), a job in `.github/workflows/build.yml` on
  `release: published`, `terraform/provider/docs/` (generated), `terraform/provider/examples/`, a page under
  `docs/manual/administer/`, `docs/developer/terraform-provider.md`.
- Tests: the docs' generate check (about 3 s in the lint job); the release job builds five zips (about 1 to 2 min, after the release,
  gating nothing).

### TFP-7 · Module and snippet

- Files: `terraform/modules/quader-project/` (`main.tf`, `variables.tf`, `outputs.tf`, `README.md`), the snippet's kind in
  [mappings_snippet.go](../../../internal/ci/mappings_snippet.go) and `mappings_snippet_providers.go`.
- Tests: integration `TestR_TFP_011_TheModuleCreatesAProjectWithItsRepositories` (about 8 s); unit
  `TestR_TFP_012_TheProvisioningSnippetOfEachKind` (under 1 s).

### TFP-8 · The marker

- Files: one migration for the record of the writing principal and time per object (one table keyed by the kind and the id of the
  object is the expected shape; the builder decides against the five writers), the member `managedBy` in `api/openapi.yaml` and the
  five reads, the header in the provider's client (TFP-3), deleting a choice's markers with the choice (TFP-1), the notice on the
  detail and edit views of projects, members, repositories, policies and CI mappings, and the restricting acts' confirmations.
- Tests: integration in the area `projects`: `TestR_TFP_013_AProvisioningWriteMarksAndAScreenWriteKeepsIt` and
  `TestR_TFP_013_TheHeaderMarksWithTheWriter` (tokens of `test/cistub`, no artifact, about 3 s); a component spec of the notice and
  of one restricting confirmation (about 2 s); the renders of the changed views, both schemes, wide and narrow, before it lands.

## Dependencies on the registry's plan

`terraform-registry-plan.md` was in no worktree when this plan was written; the dependencies are named by what they must deliver,
for the coordinator to map onto that plan's packages:

| Here | Needs from the Terraform format | Why |
|---|---|---|
| TFP-6 | S1: the provider registry protocol (`providers.v1`: versions, the download answer with `shasums_url`, `shasums_signature_url`, `signing_keys`, [protocol](https://developer.hashicorp.com/terraform/internals/provider-registry-protocol)) and the upload of a provider release | the release publishes there |
| TFP-6 | S3: who signs `SHA256SUMS`, the publisher's key or Quader's signing identity ([signatures.md](../../spec/signatures.md) stage 2) | the release signs, or uploads unsigned |
| TFP-7 | S2: the module registry protocol (`modules.v1`) and the upload of a module | the module is published there |
| TFP-3 to TFP-5 | nothing | the acceptance tests run the provider in process, not from a registry |

## Parallelism

At most four builders in all ([rules.md](../rules.md#2--hard-rules), rule 10); this plan takes at most three, so the registry's plan
keeps at least one.

| Wave | Packages | Builders |
|---|---|---|
| 1 | TFP-1, TFP-3 | 2 |
| 2 | TFP-2, TFP-4, TFP-5, then TFP-8 | 3 |
| 3 | TFP-6, TFP-7, when S1 to S3 have landed | 2 |

The critical path is TFP-3, TFP-4, TFP-6: about 7.5 builder-days, plus the wait for S1 and S3.

## What it costs in CI

| Where | Added [I] |
|---|---|
| Unit job | about 2 s of tests; the framework's packages compile once per cache |
| Integration shard b | the area `tfprovider`, about 60 s; the pinned Terraform downloaded once per job (about 25 MB) |
| Integration shard d | about 6 s in the area `ci` |
| Integration, area `projects` | about 3 s for the marker (TFP-8) |
| UI render legs | one screen, about 10 to 20 s per leg |
| Nightly | the area `tfprovider` again with OpenTofu, about 60 s |
| Release (after it is out, gating nothing) | about 1 to 2 min for the zips |
| Per format, with 25 formats | one unit row each, milliseconds; nothing in the integration area, no e2e leg |

## The owner's answers

All of 2026-12-10, on the spec page as decisions:

1. No public registry while Quader is on major version 0; TFP-6 uploads the release into the installation's own Terraform repository
   ([Q-TFP-10](../../spec/terraform-provider.md#q-tfp-10--the-provider-is-published-only-to-the-owners-installation-while-quader-is-on-major-version-0)).
   No mirror repository and no public key in this phase.
2. The Helm values lead and lock; Terraform covers more and locks nothing; R-OPS-029 to R-OPS-032 stay
   ([Q-TFP-11](../../spec/terraform-provider.md#q-tfp-11--the-helm-values-lead-and-lock-terraform-covers-more-marks-what-it-writes-and-locks-nothing)).
   The provider reports a value's 409 as an error that names the values. What Terraform writes is marked, not locked: TFP-8
   ([R-TFP-013](../../spec/terraform-provider.md#r-tfp-013--an-object-a-pipeline-writes-is-marked-as-the-pipelines)).
3. A restriction of a marked object in the screen gets a notice in its confirmation, no hold
   ([Q-TFP-12](../../spec/terraform-provider.md#q-tfp-12--a-restriction-of-a-marked-object-in-the-screen-gets-a-notice-not-a-hold));
   the access given back by a forgotten change of the code is H-2995.
