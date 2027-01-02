# Terraform provider

Status: specified 2026-12-10 and built by 2026-12-11: the provider's core (TFP-3: R-TFP-001, R-TFP-003 to R-TFP-006, the version
warning of R-TFP-002), the repositories (TFP-4: R-TFP-007, R-TFP-008), the policies and CI mappings (TFP-5: R-TFP-009), the release and
the documentation (TFP-6: R-TFP-002), the module and the provisioning snippet (TFP-7: R-TFP-011, R-TFP-012), the marker of what a
pipeline writes (TFP-8: R-TFP-013) and the data sources of R-TFP-010. The release publishes into the owner's installation once its
settings are in place ([releasing.md](../developer/releasing.md#secrets-and-settings)). The decisions Q-TFP-1 to Q-TFP-9, Q-TFP-13 to
Q-TFP-17, Q-TFP-21 to Q-TFP-27, Q-TFP-29 to Q-TFP-31, Q-TFP-35 to Q-TFP-38 and Q-TFP-40 to Q-TFP-43 are the development agent's,
Q-TFP-10 to Q-TFP-12 the owner's. The code's guide is
[docs/developer/terraform-provider.md](../developer/terraform-provider.md). The
pipeline that provisions with its CI token is [ci-federation.md](ci-federation.md) R-CI-040, its rights
[authorization.md](authorization.md) Q-AUTHZ-445 to Q-AUTHZ-450, built in its server and API on 2026-12-10.

The owner, 2026-12-10: "Ich habe festgestellt, dass wir für unseren Quader noch ein Terraform Module/Provider brauchen um damit die
provisionierung über die Pipeline laufen kann." And the same day: "Bedenke bitte dass wir für die Provisionierung von Quader zwar Token
Auth unterstützen, aber es soll auch wieder möglich sein, die Provisionierung Ci-Token based vorzunehmen. Hierfür kann im Admin Panel
eine Pipeline gewählt werden."

This page specifies Quader's own Terraform provider `quader` and the module `quader-project`, with which a pipeline keeps a Quader
installation's configuration in a Git repository and applies it through the management API. It covers:

- the provider, the CLIs it serves, its versions and its release (R-TFP-001, R-TFP-002);
- how it authenticates: a person's or a service account's token, or the pipeline's CI token (R-TFP-003);
- what every resource does alike (R-TFP-004), and the resources and data sources of the first cut (R-TFP-005 to R-TFP-010);
- the module (R-TFP-011) and the pipeline snippet (R-TFP-012);
- the marker of what a pipeline writes (R-TFP-013).

| Topic | Owner |
|---|---|
| The registry that serves the provider and the module to `terraform init` | the Terraform format's page, `formats/terraform.md` (specified separately) |
| The pipeline an administrator chooses, its exchange, its gate | [ci-federation.md](ci-federation.md) R-CI-040, R-CI-041 |
| What a provisioning token may do and never does | [authorization.md](authorization.md) Q-AUTHZ-445, Q-AUTHZ-446, Q-AUTHZ-447 |
| ETag and `If-Match`, merge patch, `Idempotency-Key`, jobs, the authorization epoch | [api-and-ui.md](api-and-ui.md) R-API-012 to R-API-015, R-API-052 |
| Stored secrets of a repository | [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-033 |
| Configuration as code | [operations-and-observability.md](operations-and-observability.md) R-OPS-029 to R-OPS-032 |

Conventions: `https://quader.example.com` is the installation *(example)*; `platform` is the project that holds the Terraform
repository the pipeline takes the provider from *(example)*; `gitlab-com` is a CI issuer *(example)*.

## The flow of a provisioning pipeline

```mermaid
sequenceDiagram
  participant J as CI job
  participant C as CI system
  participant Q as Quader
  J->>C: ID token for the audience of Quader
  C-->>J: ID token (repository, branch, environment)
  J->>Q: POST /api/v1/auth/oidc/token, scope "admin read"
  Q-->>J: qdr_cit_ token: a provisioning choice matched (R-CI-040)
  J->>Q: terraform init with TF_TOKEN_quader_example_com: provider and module from the Terraform repository
  J->>Q: terraform plan and apply: the provider calls /api/v1 with the same token
  J->>Q: DELETE /api/v1/tokens/current
```

With a static token the first two steps fall away and the token is a person's or a service account's with `admin: true`
(R-AUTH-024); everything after is the same.

## What a pipeline provisions

Read against `api/openapi.yaml` and the handlers on 2026-12-10. "Read gives every input" means the read of the resource returns every
member its create and its replace take, so a refresh finds drift and an import fills the state.

| Terraform type | API | What the API gives | Missing | Cut |
|---|---|---|---|---|
| `quader_project` | `POST /api/v1/projects`, `GET\|PUT\|DELETE /api/v1/projects/{projectKey}`, `PUT …/visibility` | ETag on create and read, `Idempotency-Key`, read gives every input; the level changes only through `…/visibility` with `If-Match`; `owners` is taken on create only | nothing: owners are members (`quader_project_member`) | first |
| `quader_project_member` | `GET …/members`, `PUT\|DELETE …/members/{principalRef}` | `PUT` sets the role and is idempotent | no read of one member and no ETag on the list: the provider reads the list, every page of it, once per project and run | first |
| `quader_repository` | `POST /api/v1/projects/{projectKey}/repositories`, `GET\|PATCH\|DELETE …/{repoKey}`, `GET …/repository-defaults` | ETag, merge patch with `If-Match`, `Idempotency-Key` on create and delete, delete answers 202 with a job; read gives every input, the secret as `{"set": true}`; `409 shadowing_unconfirmed` names the confirmation | nothing | first |
| `quader_project_policy` | `POST\|GET …/projects/{projectKey}/policies`, `GET\|PUT\|PATCH\|DELETE …/{name}` | ETag, `If-Match`, `Idempotency-Key` on create, read gives every input | nothing | first |
| `quader_project_ci_mapping` | `POST\|GET …/projects/{projectKey}/ci/mappings`, `GET\|PUT\|DELETE …/{issuer}/{name}` | ETag on create and read, `If-Match` on replace, `Idempotency-Key` on create, read gives every input | nothing | first |
| `quader_ci_mapping` | `POST\|GET /api/v1/ci/issuers/{issuer}/mappings`, `GET\|PUT\|DELETE …/{name}` | as above | nothing | first |
| data `quader_project`, `quader_repository`, `quader_ci_issuer`, `quader_repository_defaults` | the reads above, `GET /api/v1/ci/issuers/{name}` | | | first |
| `quader_cleanup_rule` | cleanup rules of a repository | ETag, `Idempotency-Key` on create (R-API-014, Q-API-506), read gives every input | nothing | later |
| `quader_service_account`, `quader_group`, `quader_group_member` | identities of the instance and of a project | read gives every input but a group's initial `members`; no ETag on the 201 of either | the ETag on the 201 (read after create meanwhile) | later |
| ephemeral `quader_technical_token` | technical tokens of a service account | the secret once at create | the read lacks `ttlSeconds`, `expiresAt`, `scope`, `selfRotatable`; a token is a credential, which a CI token never issues (Q-AUTHZ-446) | later |
| `quader_policy`, `quader_role_binding` | global policies, role bindings | read gives every input | a role binding is never written by a CI token (Q-AUTHZ-446) | later, static token only for bindings |
| `quader_ci_issuer` | CI issuers | read gives every input but the request flag `validate` | usually declared in the values; never written by a CI token (Q-AUTHZ-446) | later, static token only |
| `quader_default_theme` | `GET\|PUT /api/v1/system/theme` ([api-and-ui.md](api-and-ui.md) R-UI-294) | one value; read gives every input; `PUT` sets it and is idempotent; `409 managed_by_config` while the values declare it | an ETag (the last write wins, as in the admin area) | first |
| `quader_release_check` | `GET\|PUT /api/v1/system/release-check` ([operations-and-observability.md](operations-and-observability.md) R-OPS-1080) | one value, `enabled`; read gives it; `PUT` sets it and is idempotent; `409 managed_by_config` while the values declare it | an ETag (the last write wins, as in the admin area) | first |
| limits, quotas, exposure rules, endpoints, webhooks, the other instance settings, delivery rules, signature anchors, well-known repositories | their pages | mostly ETag and full reads | delivery rules and signature anchors have no read of one item and no ETag | later |

## Configuration as code

R-OPS-029 to R-OPS-032 specify a document, `POST /api/v1/config/diff|apply`, a bootstrap at startup and an export; none of it is built,
and only `config_as_code.secrets_dir` exists ([config_as_code.go](../../internal/config/config_as_code.go)). The values file
already declares what an installation needs before anyone signs in: CI issuers, role bindings, identity providers, Bastions,
upstream accounts.

The values lead (Q-TFP-11): what they declare, Terraform cannot change, and the provider reports the configuration's 409
(`issuer_managed_by_configuration`, `role_binding_managed_by_configuration`, `managed_by_config`) as an error that names the values.
Terraform covers more than the values do, marks what it writes and locks nothing (R-TFP-013): an object it wrote stays changeable in
the UI and through the API, the screen says that the pipeline's next run undoes a change, and the next `plan` shows the drift. R-OPS-029 to R-OPS-032 stay as specified; the provider depends on none of them.

## Requirements

### R-TFP-001 · The provider, its framework and the CLIs it serves
Priority: **P1** · Covers: quader-only

Built (TFP-3, 2026-12-10): [cmd/terraform-provider-quader](../../cmd/terraform-provider-quader/main.go) and
[internal/tfprovider](../../internal/tfprovider/provider.go) on terraform-plugin-framework 1.19, the client of
[internal/tfprovider/gen](../../internal/tfprovider/gen/cfg.yaml) (Q-TFP-15), the provider block below with plain `http` to a
loopback address only (Q-TFP-17); `TestR_TFP_001_TheServerDoesNotLinkTheProvider`
([tfprovider.go](../../internal/archtest/tfprovider.go)) holds both directions. Terraform and OpenTofu at their pins
(`TERRAFORM_VERSION`, `TOFU_VERSION` of `tools/versions.env`, `make terraform`, `make tofu`) run the area `tfprovider`: Terraform in
the integration job of Test and Release, OpenTofu in the nightly (`make test-tfprovider-tofu`).

- The provider is the binary `terraform-provider-quader`, type `quader`, built from `cmd/terraform-provider-quader` of this
  repository's Go module with the terraform-plugin-framework on protocol 6
  ([Q-TFP-1](#q-tfp-1--the-provider-is-built-on-the-plugin-framework-for-terraform-111-and-opentofu-111),
  [Q-TFP-2](#q-tfp-2--the-provider-lives-in-this-repository-and-its-module)).
- It serves Terraform 1.11 and later and OpenTofu 1.11 and later: both have write-only arguments (R-TFP-008). An older CLI fails at
  `init` with the CLI's own message, because the provider declares no older protocol.
- It never links the code of the `quader` binary's server: it talks to the management API only, through a client generated from
  `api/openapi.yaml` ([Q-TFP-4](#q-tfp-4--the-client-is-generated-from-the-openapi-document)). An architecture test holds both
  directions: the provider imports no server package, and `cmd/quader` imports no provider package.
- The provider block:

| Argument | Meaning | Default |
|---|---|---|
| `endpoint` | the installation's base URL; `https`, or `http` to a loopback address (Q-TFP-17) | `QUADER_ENDPOINT` |
| `token` | a Quader token (R-TFP-003) | `QUADER_TOKEN`, then `TF_TOKEN_<host>` of the endpoint |
| `ca_file` | a PEM bundle trusted besides the system's | none |
| `request_timeout` | the bound of one request | `60s` |
| `retries` | retries of one request (R-TFP-004) | `4` |

Acceptance criteria:

- Terraform and OpenTofu at the pinned versions each run the acceptance suite of R-TFP-005 green against the same provider build.
- A build of `cmd/quader` whose import graph reaches `internal/tfprovider` fails the architecture test.

### R-TFP-002 · Versions, release and documentation
Priority: **P1** · Covers: quader-only

Built (TFP-3): the version warning at configure (`versionWarning` in [provider.go](../../internal/tfprovider/provider.go),
`TestR_TFP_002_ADifferentServerVersionWarns`).
Built (TFP-6, 2026-12-11): the release files ([terraform-provider.sh](../../hack/release/terraform-provider.sh)), their publish
([terraform-provider-publish.sh](../../hack/release/terraform-provider-publish.sh)), the job `terraform-provider` of
[build.yml](../../.github/workflows/build.yml), and the documentation ([internal/tools/tfdocs](../../internal/tools/tfdocs/main.go) into
[terraform/provider/docs](../../terraform/provider/docs/index.md), checked by `make generate-check`);
`TestR_TFP_002_TheReleaseFilesAreWhatTheUploadAccepts`, `TestR_TFP_002_WithoutTheVariablesThePublishSendsNothing`,
`TestR_TFP_002_TheDocumentationsSchemaIsTerraformsForm`. Not built: an installation with the issuer, the mapping and the repository
the publish needs; until the owner sets them up the job attaches the files to the release and publishes nothing (Q-TFP-36).

- The provider's version is Quader's: the release that tags `vX.Y.Z` builds the provider `X.Y.Z` from the same commit
  ([Q-TFP-3](#q-tfp-3--the-provider-has-quaders-version-and-warns-on-a-different-server)).
- At configure the provider reads `GET /api/v1/system/version`. Another server version gives one warning that names both versions; it is not
  an error. Before the first stable release an attribute may change its meaning between two releases, which the provider does not detect, so
  the warning stands after every upgrade of the server until the pipeline's lock file names the new provider. A server that refuses the read
  (`system.public_version` off and a token that may not read it) gives no warning.
- The release builds `terraform-provider-quader_X.Y.Z_<os>_<arch>.zip` for `linux` and `darwin` on `amd64` and `arm64` and for
  `windows` on `amd64`, `terraform-provider-quader_X.Y.Z_SHA256SUMS` and `terraform-provider-quader_X.Y.Z_manifest.json` with
  `protocol_versions ["6.0"]`, the files the provider registry protocol asks for
  ([publishing](https://developer.hashicorp.com/terraform/registry/providers/publishing),
  [protocol](https://developer.hashicorp.com/terraform/internals/provider-registry-protocol)), reproducibly from the tag's commit. It
  signs nothing: the installation signs `SHA256SUMS` with the repository's key and keeps the release's sums as the publisher's
  ([Q-TFP-35](#q-tfp-35--the-release-uploads-unsigned-and-the-installation-signs)).
- It attaches them to the GitHub release and publishes them to the Terraform repository of Quader's own installation through the
  Terraform format's upload, as `quader/quader` ([Q-TFP-38](#q-tfp-38--the-providers-namespace-and-type-are-both-quader)), signed in with the
  job's ID token exchanged for a CI token; the job holds no stored credential
  ([Q-TFP-36](#q-tfp-36--the-release-job-signs-in-with-its-id-token-and-reads-the-installation-from-two-variables)). The same files
  again answer `200`, so a job run again is safe.
- They go to no public registry while Quader is on major version 0 (Q-TFP-10).
- The documentation is generated by `tfplugindocs` from the schema's descriptions, templates and the examples into the registry's
  layout (`docs/index.md`, `docs/resources/`, `docs/data-sources/`, `docs/guides/`,
  [docs](https://developer.hashicorp.com/terraform/registry/providers/docs)) under `terraform/provider/docs/`; a check fails when the
  generated files differ from the committed ones. The schema they are written from is the provider's own, read in process
  ([Q-TFP-37](#q-tfp-37--the-documentation-is-written-from-the-providers-schema-read-in-process)). The manual's page on the provider
  links them.

Acceptance criteria:

- A provider `0.250.0` against a server `0.251.0` plans with one warning naming both versions.
- The release's zips, sums and manifest of a tag install with `terraform init` from Quader's Terraform repository, the lock file
  holding the sums' hashes.

### R-TFP-003 · Authentication
Priority: **P1** · Covers: quader-only

Built (TFP-3) for the static token: `resolveToken` in [token.go](../../internal/tfprovider/token.go), the diagnostics in
[diag.go](../../internal/tfprovider/diag.go), `TestR_TFP_003_TheTokenAndWhereItComesFrom`,
`TestR_TFP_003_TheTokenGoesToTheEndpointOnly` and the 401 and 403 rows of `TestR_TFP_004_AProblemBecomesTheDiagnostic`; for the CI
token `TestR_TFP_003_AProvisioningTokenCreatesAProject` ([provisioning_test.go](../../test/integration/tfprovider/provisioning_test.go)):
a job's ID token of the issuer double, exchanged through a provisioning choice, creates a project, the next plan is empty and the
destroy deletes it.

The provider takes a ready Quader token and does not exchange one itself
([Q-TFP-9](#q-tfp-9--the-provider-takes-a-ready-token-and-the-pipeline-exchanges-before-init)). Two kinds of token are the first cut:

| Kind | Where it comes from | What it may do |
|---|---|---|
| Static | a personal access token of an administrator or an Owner, or a service account's technical token, each with `admin: true` (R-AUTH-024), kept as a masked secret of the CI system | what its owner's roles allow; a person's token administers the projects the person owns, a service account's what its role bindings give |
| CI | the pipeline exchanges its ID token at `POST /api/v1/auth/oidc/token` with `scope="admin read"` before `terraform init` (R-TFP-012) | what the provisioning choice that matched gives ([ci-federation.md](ci-federation.md) R-CI-040, [authorization.md](authorization.md) Q-AUTHZ-445) |

- The token is read from `token`, `QUADER_TOKEN` or `TF_TOKEN_<host>` in this order, where `<host>` is the endpoint's host name,
  lower case and without the port, with `-` as `__` and `.` as `_`, the form both CLIs read for a registry's credentials
  ([OpenTofu](https://opentofu.org/docs/cli/config/config-file/)); one variable then serves `init` and the provider.
- A 401 ends the run with the diagnostic "the Quader token is not valid or has expired" and the token's ID when the server names
  it; the provider does not retry it. A CI token lives as long as the exchange gave it (`ttl`, at most `ci.token.max_ttl`), so a
  pipeline whose apply runs longer asks for a longer `ttl`.
- A 403 `ci_token_restricted` names the operation the provisioning token may not call (Q-AUTHZ-446) in the diagnostic.

Acceptance criteria:

- With `QUADER_TOKEN` unset and `TF_TOKEN_quader_example_com` set, the provider authenticates with the latter.
- A CI token issued through a provisioning choice creates a project and the next plan is empty.

### R-TFP-004 · What every resource does alike
Priority: **P1** · Covers: quader-only

Built (TFP-3): the client wrapper `api.Do` ([api.go](../../internal/tfprovider/api.go)), which every request passes, and the shared
rules of [rules.go](../../internal/tfprovider/rules.go) and [diag.go](../../internal/tfprovider/diag.go), used by `quader_project` and
`quader_project_member`; unit tests `TestR_TFP_004_…` against `httptest`, the acceptance criteria in the area `tfprovider`
(`TestR_TFP_004_ALostAnswerIsNoSecondWrite` with a project's create and its replace, `TestR_TFP_004_AChangeAfterTheRefreshFailsTheApply`);
the resources through the provider's protocol against a stub of the API, `TestR_TFP_004_AnUpdateWhoseAnswerWasLostSucceeds`
([drift_test.go](../../internal/tfprovider/drift_test.go)). TFP-4 added the `timeouts` block of `quader_repository`, whose destroy is
the one write that answers 202 (`timeouts { delete = "30m" }`),
and the refusal at plan of another class's or format's block (`validateBlocks` in
[repository.go](../../internal/tfprovider/repository.go)).

```mermaid
flowchart LR
  R["resource Create / Read / Update / Delete"] --> G["generated client"]
  G --> D["api.Do"]
  D -->|"token, Quader-Authz-Min-Epoch"| Q["Quader"]
  Q -->|"429, 503: after Retry-After"| D
  Q -.->|"no answer: after the backoff"| D
  Q -->|"412 authz_epoch_unknown: once, without the epoch"| D
  Q -->|"any other answer"| G
  G --> X["diagnose: problem to diagnostics"]
```

| Rule | Behaviour |
|---|---|
| Identity | each resource's `id` is its import ID: `<projectKey>`, `<projectKey>/<repoKey>`, `<projectKey>/<principalRef>`, `<projectKey>/<name>` for a project policy, `<projectKey>/<issuer>/<name>` for a project CI mapping, `<issuer>/<name>` for a system CI mapping, `default_theme` for the installation's theme, `release_check` for the check for newer versions; `terraform import` and an `import` block take it |
| Create | sends `Idempotency-Key`, a UUID kept for the retries of that one create, so a retry after a lost answer creates one resource (R-API-014); an answer without an ETag is followed by one read |
| Update | a merge patch of the changed attributes, or the resource's replace where it has no patch, with the ETag of the last read as `If-Match` (R-API-012), kept in private state ([Q-TFP-6](#q-tfp-6--updates-are-merge-patches-of-what-changed-guarded-by-the-etag-of-the-last-read)); without a kept ETag nothing is sent ([Q-TFP-16](#q-tfp-16--an-update-without-a-kept-etag-is-not-sent)) |
| `412` | the diagnostic "changed outside Terraform since the last refresh; run plan again" with `currentEtag`; no retry. After a request the provider itself repeated, the object is read again: as planned, the update succeeded; otherwise the diagnostic ([Q-TFP-7810](#q-tfp-7810--a-412-after-the-providers-own-repeat-is-a-success-when-the-object-is-as-planned)) |
| Unset optional attributes | computed: the server's value is kept in state and never sent back as a change; a nullable member of a repository is the exception, cleared when left out ([Q-TFP-7790](#q-tfp-7790--a-nullable-member-left-out-is-cleared)); what a policy or a CI mapping grants is the exception, the configuration's whole ([Q-TFP-25](#q-tfp-25--what-a-policy-or-a-ci-mapping-grants-is-the-configurations-whole)) |
| The server's own form | a value the server stores in its own form (a condition's key order, a preset, a resolved default) plans no change and reads in the configuration's spelling ([Q-TFP-26](#q-tfp-26--a-value-the-server-stores-in-its-own-form-is-compared-in-that-form)) |
| Refresh | a `404` removes the resource from state; every other error fails the refresh |
| Retries | at most `retries` times on `429` and `503` after `Retry-After`, and on a network error before an answer, with backoff ([Q-TFP-14](#q-tfp-14--a-wait-between-two-attempts-is-at-most-a-minute)); never on another status |
| Epoch | the highest `Quader-Authz-Epoch` seen is sent as `Quader-Authz-Min-Epoch` on every later request, so a read after a write on another replica sees the write (R-API-052); a `412 authz_epoch_unknown` drops it and sends the request once more ([Q-TFP-13](#q-tfp-13--a-412-authz_epoch_unknown-drops-the-epoch-and-sends-the-request-once-more)) |
| Errors | a problem's `title`, `detail` and `code` become the diagnostic; its `errors[].pointer` becomes the attribute path |
| Jobs | a write that answers 202 waits for its job (`GET /api/v1/system/jobs/{id}`) within the resource's `timeouts` block, default 20 minutes |
| Plan-time validation | every attribute carries the validators of its schema (enum, pattern, length, minimum, maximum, required) and a block of another class or format than the resource's is refused at plan, as a condition's node with a member a condition does not have; nothing at plan time calls the server |

Acceptance criteria:

- A create whose answer is lost and that is retried creates one repository, and the replayed answer carries
  `Idempotency-Replayed: true`.
- A change made in the screen after a refresh makes the next apply fail with the `412` diagnostic and leaves the server unchanged.
- An update whose answer is lost and that is retried succeeds when the object is as planned, and leaves one change in the audit log.

### R-TFP-005 · Projects
Priority: **P1** · Covers: quader-only

Built (TFP-3): [project.go](../../internal/tfprovider/project.go); `TestR_TFP_005_R_TFP_010_AProjectsLifeCycle` (area `tfprovider`).

`quader_project` with `key` (forces a new resource), `display_name`, `description` and `visibility` (`private`, `internal`,
`public`; computed when unset, the installation's `defaultLevel`). A change of `visibility` is sent as
`PUT /api/v1/projects/{projectKey}/visibility` with `If-Match`; a change of the other attributes as the project's replace. Destroy
deletes the project, which the server refuses while it holds repositories; the diagnostic says so.

Acceptance criteria:

- Create, an empty second plan, an update of `display_name` and of `visibility`, import by key, destroy: each as the API answers it.

### R-TFP-006 · Project members
Priority: **P1** · Covers: quader-only

Built (TFP-3): [member.go](../../internal/tfprovider/member.go), the list of a run in [members.go](../../internal/tfprovider/members.go),
forgotten by a write of a member of its project; `TestR_TFP_006_AMemberChangedOutsideShowsAsDrift` (area `tfprovider`: a role changed
and a member removed in the API, an import).

`quader_project_member` with `project`, `principal` (`user:<name>`, `group:<name>`; forces a new resource; a service account is no
member of a project, it reaches one through policies) and `role` (`reader`, `developer`, `maintainer`, `owner`). Create and update are `PUT …/members/{principalRef}`, destroy
is its `DELETE`. Refresh reads the member list, 500 members a page, once per project and run and finds the principal in it.

Acceptance criteria:

- A member whose role was changed in the screen shows the change in the next plan.

### R-TFP-007 · Repositories
Priority: **P1** · Covers: quader-only

Built (TFP-4, 2026-12-10): [repository.go](../../internal/tfprovider/repository.go) over the table
[repository_fields.gen.go](../../internal/tfprovider/repository_fields.gen.go), which `blockgen`
([internal/tfprovider/blockgen](../../internal/tfprovider/blockgen/main.go)) writes from `Repository` (Q-TFP-22), and its mapping in
[fields_schema.go](../../internal/tfprovider/fields_schema.go) and [fields_map.go](../../internal/tfprovider/fields_map.go); unit
`TestR_TFP_007_EveryFormatBlockMapsBothWays`, `TestR_TFP_007_ABlockOfAnotherClassOrFormatIsRefusedAtPlan`,
`TestR_TFP_007_ADestroyWaitsForItsJob`, area `tfprovider` `TestR_TFP_007_R_TFP_010_LocalRemoteAndVirtual`.

`quader_repository` is one resource for every format and class
([Q-TFP-5](#q-tfp-5--one-repository-resource-whose-format-blocks-are-generated)):

- `project`, `key`, `format`, `class` (each forces a new resource) and the typed members of `Repository`: `description`,
  `include_patterns`, `exclude_patterns`, `disabled`, `visibility`, `priority_member`, `hide_existence`, `unlisted`, `admin_notes`,
  `bastions`;
- the blocks `local`, `remote`, `virtual`, `storage`, `vulnerabilities`, `malware`, `signatures` and one block per format (`npm`,
  `nuget`, `oci`, `deb`, `ansible`, and each later format's), all generated from the members of `Repository` in `api/openapi.yaml`,
  each with the validators of its schema; a block of another class or format than the resource's is refused at plan;
- a format adds its block by regenerating the provider and one row of the mapping's unit test, nothing else;
- a member the configuration leaves out keeps the server's value and is never sent (Q-TFP-23). A member whose default is `null` is
  cleared instead ([Q-TFP-7790](#q-tfp-7790--a-nullable-member-left-out-is-cleared)): `virtual.deploy_target`, `remote.source_network`,
  `remote.client_certificate`, `remote.limits.max_metadata_bytes`, the `max_bytes` of a mirror and of a sync, `deb.upstream_keys`,
  `rpm.upstream_keys` and `npm.audit.provider_url`. `remote.limits.max_artifact_bytes` and `max_upstream_requests_per_minute` take `0`
  for the API's `null`, the system's bound and no limit ([Q-TFP-27900](#q-tfp-27900--0-is-the-null-of-a-limit-whose-default-is-a-number));
  left out they keep the server's value. A block left out as a whole keeps all its members; an element of a
  list of objects (`remote.extra_hosts`, `virtual.pinning.rules`) is sent whole, and a member left out of it takes its default
  (Q-TFP-24); a member the server stores in a normal form (the upstream URL, an extra host's pattern) keeps the configuration's
  spelling, so neither the apply nor the next plan sees a change;
- a write's `warnings` (R-REPO-008) become warnings of the apply;
- `confirm_shadowing`: when an update answers `409 shadowing_unconfirmed`, the diagnostic names the confirmation value; set as this
  argument, the next apply sends it. The error says how many names were not checked in time and how many belong to an upstream the change
  changes, and what to do about each (R-REPO-048). A later diagnostic lists names not confirmed yet, and its value also covers those confirmed
  before (R-REPO-048). The provider sends the configured value with every write of the resource, so a value left in the configuration
  confirms a later change only where it shadows the same names in front of the same members at the same addresses; every other change asks
  with a value of its own (R-REPO-048). A `403 shadowing_withheld` is an error with the names the token's principal is told and who can make
  the change, and names no value: no confirmation makes it
  ([Q-REPO-15350](repositories-and-proxy.md#q-repo-15350--a-refused-shadowing-check-names-a-package-to-who-reads-it-or-administers-its-repository));
- destroy deletes the repository and waits for its job within `timeouts.delete`, default 20 minutes (R-TFP-004); `detach = true`
  sends `?detach=true`.

Acceptance criteria:

- A local npm repository, a remote over a stub upstream and a virtual over both are created, planned empty, changed and destroyed;
  the delete waits for its job.
- A `remote` block on a `local` repository is refused at plan.

### R-TFP-008 · Secrets are write-only
Priority: **P1** · Covers: quader-only

Built (TFP-4, 2026-12-10): [repository_secret.go](../../internal/tfprovider/repository_secret.go) and `ModifyPlan` of
[repository.go](../../internal/tfprovider/repository.go); unit `TestR_TFP_008_TheWriteOnlyPasswordIsSentOnlyWhenItMust`, area
`tfprovider` `TestR_TFP_008_TheSecretsAreInNoStateAndNoPlan` (the upstream receives it, a removal in the screen plans it again, a
raised version rotates it). Built (LO-93, 2026-12-16): the headers of a remote, [fields_named.go](../../internal/tfprovider/fields_named.go)
and `namedToSend` of repository_secret.go; unit `TestR_TFP_008_TheSensitiveHeadersAreAWriteOnlyMap`,
`TestR_TFP_008_AReadSplitsTheHeaders`, `TestR_TFP_008_TheSensitiveHeadersAreSentOnlyWhenTheyMust`,
`TestR_TFP_008_TheStoredHeaderNamesArePlanned`; the same area test (the upstream receives both headers, no drift, a rotation, a
password and a header replaced in the API, an import). The stored version: `TestR_TFP_008_AReplacedSecretIsDrift`
([drift_test.go](../../internal/tfprovider/drift_test.go)) and the server's rules in
[secret_version_test.go](../../internal/repository/secret_version_test.go).

A secret the configuration gives is a write-only argument
([Q-TFP-7](#q-tfp-7--a-secret-is-a-write-only-argument-with-a-version-trigger)), never in the plan and never in the state
([HashiCorp](https://developer.hashicorp.com/terraform/plugin/framework/resources/write-only-arguments),
[OpenTofu](https://opentofu.org/docs/language/ephemerality/write-only-attributes/)):

- `remote_password_wo` with `remote_password_wo_version`, at the resource's top level
  ([Q-TFP-21](#q-tfp-21--a-write-only-argument-sits-at-the-resources-top-level)); `remote.password_secret_ref` is a normal attribute
  (a reference is no secret, R-REPO-033). Both set is refused at plan.
- A remote's custom headers (R-REPO-036,
  [Q-TFP-44](#q-tfp-44--a-remotes-headers-are-a-plain-list-and-a-write-only-map-of-the-sensitive-values)):

  | Attribute | Holds |
  |---|---|
  | `remote.headers` | the plain headers, a list of `name` and `value`, in the order sent |
  | `remote_headers_wo`, `remote_headers_wo_version` | the sensitive values by name, write-only, at the top level |
  | `remote.headers_secret_ref` | sensitive values given as a reference, by name |
  | `remote.headers_set` | the names whose sealed value is stored, as the read shows them; planned as the names of `remote_headers_wo` |

  A name in the map and in the list or the references is refused at plan. Any write of the list sends it whole, plain first, and a
  stored value it keeps as `{"set": true}` (Q-REPO-584). A sensitive value is sent on create, when the version changes, when what
  receives it changes and for a name the server holds no value of. A name the map drops is removed; without the map, the stored
  values stay.
- The value is sent on create, when `remote_password_wo_version` changes, when what receives it changes (`remote.url`,
  `remote.extra_hosts`, `remote.forward_auth_on_redirect`, `remote.sources.ssh.known_hosts`,
  `remote.sources.ssh.allowed_repositories`, `remote.sources.s3.allowed_buckets`, `remote.sources.gcs.allowed_buckets`,
  `ansible.auth_url`: the server can refuse to keep a stored value then, `422 secret_value_required`, Q-REPO-503, Q-REPO-740,
  Q-TF-22300) and when the read shows no stored value; otherwise nothing of it is sent, and the merge
  patch leaves the stored value as it is.
- The version is stored beside the value and read back
  ([Q-TFP-7780](#q-tfp-7780--the-version-of-a-write-only-value-is-stored-beside-it), R-REPO-033), so a value replaced outside Terraform is
  drift:

  | The stored value | The read's version | The next plan |
  |---|---|---|
  | sent by the provider | the code's; `0` when the code gives none | nothing |
  | replaced in the screen or by a client that gives no version | none | the code's version, and the value is sent |
  | replaced with another version | that one | the code's version, and the value is sent |
  | replaced by a writer that gives the same version | the same | nothing ([H-5183](#h-5183--a-secret-replaced-under-the-same-version-is-no-drift)) |

  The sensitive headers of one remote share a version; one replaced header sends them all. A version without a value is refused at plan.
- The state holds `remote.password_set` as the read shows it (`{"set": true}`); with `remote_password_wo` configured it is planned
  `true`, so a secret removed in the screen shows as drift and the next apply sends it again.
- No resource of the first cut issues a token ([Q-TFP-8](#q-tfp-8--no-resource-of-the-first-cut-issues-a-credential)).

Acceptance criteria:

- After an apply with `password_wo`, neither the state file nor `terraform show -json` of the saved plan contains the password;
  the upstream receives it.
- A password replaced in the screen is a change in the next plan, and the apply after it sends the code's password again.

### R-TFP-009 · Policies and CI mappings
Priority: **P1** · Covers: quader-only

Built (TFP-5, 2026-12-11): [policy.go](../../internal/tfprovider/policy.go), [ci_mapping.go](../../internal/tfprovider/ci_mapping.go)
(both tiers, one type), the shared values of [values.go](../../internal/tfprovider/values.go); unit
`TestR_TFP_009_MatchIsComparedNormalized` (against the server's own parser and writer of `internal/ci/claims`),
`TestR_TFP_009_APolicysEntriesAreComparedExpanded` (against `internal/authz`), `TestR_TFP_009_AnInlineGrantsDefaultsReadAsLeftOut`,
`TestR_TFP_009_TheProjectTierHasNoGrantItRefuses`, `TestR_TFP_004_AnImportIDNamesTheObject`; area `tfprovider`
`TestR_TFP_009_AProjectCiMappingFromAPick`, `TestR_TFP_009_AProjectPolicysLifeCycle`.

- `quader_project_policy`: `project`, `name` (both force a new resource), `description`, and typed as the API's:
  `repositories` (selectors), `packages` and `paths` (`include`, `exclude`), `entries` (a set of `principal` with its `actions`).
  An entry's preset (`read`, `write`, `maintain`, `full`) is compared with the actions the server expands it to. An update is a merge
  patch of the description, the resource set and the entries. The entry a mapping's save writes into the policy it lists (`read`,
  [ci-federation.md](ci-federation.md) R-CI-013) is the mapping's: the policy's resource shows it in the computed `mapping_entries`, plans no
  change for it and keeps it when it writes the entries. An entry with other actions that the code does not name is a change
  ([Q-TFP-17370](#q-tfp-17370--the-entry-a-mapping-writes-into-its-policy-is-no-change-of-the-policys-plan)).
- `quader_project_ci_mapping` and `quader_ci_mapping`: `issuer`, `name` (both force a new resource; the project mapping also
  `project`), `description`, `priority` (required, unique in the tier), `enabled`, `match` as JSON (a condition is recursive, so it is
  no typed block), `labels` (the picker's display texts), `max_ttl_seconds`, `allow_unprotected_refs`, and `grants` typed as the API's:
  `policies`, `inline` (`repositories`, `packages`, `paths`, `actions`, `ownership`), `triggering_user`, and in the system tier also
  `groups`, `service_accounts` and `groups_from_claim`, which the project's tier refuses and its resource does not have
  ([Q-TFP-27](#q-tfp-27--a-mappings-attributes-are-the-apis-members-and-a-tier-has-only-the-grants-it-takes)). An update is the
  mapping's replace with `If-Match`.
- What a policy or a mapping grants is the configuration's whole: a member left out is none, so a grant removed from the code is removed
  on the server; only `description`, `enabled` and `labels` keep the server's value when left out
  ([Q-TFP-25](#q-tfp-25--what-a-policy-or-a-ci-mapping-grants-is-the-configurations-whole)).
- A value the server stores in its own form plans no change
  ([Q-TFP-26](#q-tfp-26--a-value-the-server-stores-in-its-own-form-is-compared-in-that-form)):

| Attribute | The server's form | Compared as |
|---|---|---|
| a mapping's `match` | its own key order, no whitespace, no `"ignoreCase": false` | JSON with sorted keys, that member dropped; the order of `all`, `any` and `in` is the condition's |
| a policy entry's `actions` | the presets expanded, alphabetical | the expanded set |
| an inline grant's `ownership` | resolved: `bind_project` for a writing grant, `none` otherwise | left out where the configuration left it out |
| `triggering_user.if_unknown` | resolved: `deny` | left out where the configuration left it out |

- A save's warnings (a policy's `selector_matches_nothing`, a mapping's `shared_ownership`, `unpinned_condition`, …) become warnings
  of the apply.
- The Helm values declare CI issuers, not mappings or policies: a mapping of a declared issuer stays writable, so these resources meet
  no `409 …managed_by_configuration` of their own; one would be reported as Q-TFP-11 says.
- No resource writes the tiers `every-job`, `delegation:<id>` or `provisioning`; `quader_ci_mapping` is the system tier only. The
  first two are later, the last never by a CI token (Q-AUTHZ-446).

Acceptance criteria:

- A project CI mapping created from a pick's conditions (`conditions:from-pick`) is planned empty after its create; a reordered
  `match` is no change.
- A policy and a mapping that lists it, both in the code, are planned empty after the apply, and a change of the policy's entries keeps
  the mapping's (`TestR_TFP_009_AMappingAndItsPolicySideBySide`).

### R-TFP-010 · Data sources
Priority: **P1** · Covers: quader-only

Built (TFP-3) for `quader_project` ([project_data.go](../../internal/tfprovider/project_data.go): the key, display name, description,
level and owners), read in `TestR_TFP_005_R_TFP_010_AProjectsLifeCycle`; (TFP-4) for `quader_repository` and `quader_repository_defaults`
([repository_data.go](../../internal/tfprovider/repository_data.go), the members of the resource's table, every one computed; the
defaults' `repository` block, `suggested_key` and `registry_presets`), read in `TestR_TFP_007_R_TFP_010_LocalRemoteAndVirtual`; (TFP-5) for
`quader_ci_issuer` ([ci_issuer_data.go](../../internal/tfprovider/ci_issuer_data.go): kind, recipe, `issuer`, audiences, pin claims,
whether it is public and available to projects, its source), read in `TestR_TFP_009_AProjectCiMappingFromAPick`; (TFP-7) for
`quader_ci_pick` ([ci_pick_data.go](../../internal/tfprovider/ci_pick_data.go)) and `quader_format`
([format_data.go](../../internal/tfprovider/format_data.go)), read in `TestR_TFP_011_TheModuleCreatesAProjectWithItsRepositories`.

`quader_project` and `quader_repository` by key; `quader_ci_issuer` by name with its profile, audiences and whether it is public;
`quader_repository_defaults` by project, format and class, the answer of `GET …/repository-defaults` (R-REPO-063): the suggested key,
the defaults a create would store (for a remote the default preset's URL) and the installation's registry presets (R-REPO-076), the
values the module uses. `quader_ci_pick` by issuer, the repository's ID and label, the branch, the environment and `write`, with
`project` the project's route: the answer of `conditions:from-pick` (R-CI-038), the condition as `match` in the server's form and its
`labels`; it stores nothing. `quader_format` by name: the format's classes, the installation's `base_url`, its `protocol_base_path`
and `pattern_subject` from `GET /api/v1/formats`, which every token may read, a provisioning token narrowed to projects too
([Q-TFP-41](#q-tfp-41--the-module-takes-the-condition-and-the-addresses-from-the-server)).

Acceptance criteria:

- The defaults of `npm` for a project give the preset of the public npm registry as a remote's URL.

### R-TFP-011 · The module `quader-project`
Priority: **P1** · Covers: quader-only

The module gives a team the plain path in one block: a project, its members and, per format it names, a local repository, a remote
from the format's preset and a virtual over both, and, where a publishing pipeline is named, a project CI mapping whose condition is
the pick's and whose grant is `deploy` on the local repositories.

```hcl
module "web" {
  source  = "quader.example.com/platform/quader-project/quader" # example; the address form is the Terraform format's
  version = "~> 0.250"

  key          = "web"
  display_name = "Web"
  owners       = ["group:web-leads"]
  developers   = ["group:web"]
  formats      = ["npm", "oci"]
  publisher    = { issuer = "gitlab-com", repository_id = "4711", branch = "main" } # optional
}
```

It lives under `terraform/modules/quader-project` and is published with the provider's release to Quader's Terraform repository
through the Terraform format's module upload. Its outputs are the repositories' addresses for a client.

Built (TFP-7, 2026-12-11): [main.tf](../../terraform/modules/quader-project/main.tf),
[variables.tf](../../terraform/modules/quader-project/variables.tf), [outputs.tf](../../terraform/modules/quader-project/outputs.tf),
[versions.tf](../../terraform/modules/quader-project/versions.tf), its [README](../../terraform/modules/quader-project/README.md); the
release archive [hack/release/terraform-module.sh](../../hack/release/terraform-module.sh) (`make terraform-module-archive`); area
`tfprovider` `TestR_TFP_011_TheModuleCreatesAProjectWithItsRepositories`, which runs the pinned CLI itself against the provider in
process: terraform-plugin-testing runs `init` before a step's configuration names a module, and its state checks refuse child modules
and `for_each` instances.

| Per format `f` | Key | Created |
|---|---|---|
| local | `f-local` | always |
| remote | `f-remote` | where the format has remotes: from `upstreams[f]` (a preset by its display name, or a URL), else the default preset of `quader_repository_defaults`; a password only through the ephemeral `upstream_passwords` into `remote_password_wo` |
| virtual | `f` | where the format has virtual repositories: over `f-local` and `f-remote`, deploying to `f-local` |
| CI mapping `publish` | | with `publisher`: the condition of `quader_ci_pick` with `write = true`; one inline grant per format, `read` and `deploy` on `f-local`, every package or path; `enabled` left to the server ([Q-TFP-43](#q-tfp-43--the-modules-mapping-leaves-enabled-to-the-server)) |

- Members are `owners`, `maintainers`, `developers` and `readers`, each `user:<name>` or `group:<name>`; a principal in two lists keeps
  the higher role. Principals are named by name ([Q-TFP-42](#q-tfp-42--the-module-names-principals-by-name), H-3029).
- The outputs: `project`; `repositories`, per format the three keys and `address`, the catalog's base URL and protocol base path with
  the project and the virtual's key (the local's where the format has no virtual); `publisher`, the mapping's ID.
- The repository's `versions.tf` names the provider's development address `terraform.local/quader/quader`; the release archive writes
  the published address and that release's version as the provider's lower bound
  ([Q-TFP-40](#q-tfp-40--the-modules-provider-address-is-written-into-its-release-archive)).

Acceptance criteria:

- The example above with `formats = ["npm"]` creates the project, two members, three repositories and one mapping; a second plan
  is empty.

### R-TFP-012 · The snippet of a provisioning pipeline
Priority: **P1** · Covers: quader-only

`GET /api/v1/ci/issuers/{issuer}/snippets/{kind}?tier=provisioning&mapping=<name>&format=terraform` (R-CI-027) returns the job of a
provisioning choice: the ID token block or GitHub's permission, the exchange with `scope="admin read"` and the choice's `ttl`, the
export of `QUADER_ENDPOINT`, `QUADER_TOKEN` and `TF_TOKEN_<host>`, the `s3` backend block with `use_lockfile = true` and the bucket
as a placeholder ([formats/terraform.md](formats/terraform.md) Q-TF-19), `terraform init`, `plan` and `apply`, and the closing
revocation of the token. It holds no secret. The screen of R-CI-040 shows it beside the choice.

Built (TFP-7, 2026-12-11): `tier` on the route ([ci_snippets_api.go](../../internal/api/v1/ci_snippets_api.go)), `Snippet` of
[mappings_snippet.go](../../internal/ci/mappings_snippet.go) and `provisioningScript` of
[mappings_snippet_providers.go](../../internal/ci/mappings_snippet_providers.go)
([Q-CI-140](ci-federation.md#q-ci-140--the-snippet-of-a-provisioning-choice-is-a-tier-of-the-snippet-route)); unit
`TestR_TFP_012_TheProvisioningSnippetOfEachKind`; the screen's row in
[provisioning-list.ts](../../web/src/app/features/ci/provisioning-list.ts) (Q-UI-1921) with its component spec in
`provisioning.spec.ts`.

- The job pins what the choice pins: GitLab's and GitHub's job name the pinned `environment` and run only on the pinned branch and a
  protected ref; Bitbucket's step runs on the pinned branch.
- The backend block is comment lines for the configuration's `backend.tf`, the bucket and the object store's URL as placeholders,
  the bucket's keys `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` as the CI system's masked variables (GitHub: secrets, passed to the
  step by name).
- `plan -out` and `apply` of that plan: the apply does what the log's plan shows.
- Not verified: that Bitbucket Pipelines starts the step's script in `hashicorp/terraform`, whose entrypoint is `terraform`; GitLab's
  job clears it with `entrypoint: [""]`, and Bitbucket's step names no entrypoint. Bitbucket installs `curl` and `jq` with `apk` or
  `apt-get` where the image lacks them, for every format.

Acceptance criteria:

- The `gitlab-ci` snippet of a choice names the issuer's first audience, the exchange with `scope="admin read"` and the closing
  `DELETE /api/v1/tokens/current`.

### R-TFP-013 · An object a pipeline writes is marked as the pipeline's
Priority: **P1** · Covers: quader-only

Built (TFP-8, 2026-12-11): the table `managed_marker` ([00231_managed_marker.sql](../../internal/meta/postgres/migrations/00231_managed_marker.sql),
[00394_managed_marker_theme.sql](../../internal/meta/postgres/migrations/00394_managed_marker_theme.sql)),
[internal/managed](../../internal/managed/managed.go) (`WriterOf`, `MarkTx`, the reader), `markingWriter` of
[authorize.go](../../internal/api/v1/authorize.go), the answers of [managed_api.go](../../internal/api/v1/managed_api.go), the provider's
header in `api.prepare` ([api.go](../../internal/tfprovider/api.go)) and its attribute `managed_by_pipeline`
([marker.go](../../internal/tfprovider/marker.go)), and in the UI the notice `<quader-managed-by-note>`
([managed-by-note.ts](../../web/src/app/shared/ui/managed-by-note.ts)) with the confirmations of
[managed-by.ts](../../web/src/app/shared/managed-by.ts). Tests: `TestR_TFP_013_AProvisioningWriteMarksAndAScreenWriteKeepsIt` and
`TestR_TFP_013_TheHeaderMarksWithTheWriter` (area `projects`), `TestR_TFP_013_AnImportedObjectGetsTheMarker` (area `tfprovider`), the
unit tests of `internal/managed` and `internal/tfprovider`, the specs
of `managed-by.spec.ts`, `project-members.spec.ts` and `general-settings.spec.ts`; the manual's page
[Objects a pipeline manages](../manual/administer/pipeline-managed-objects.md). The owner chose on 2026-12-10 a marker and no lock
([Q-TFP-11](#q-tfp-11--the-helm-values-lead-and-lock-terraform-covers-more-marks-what-it-writes-and-locks-nothing),
[Q-TFP-12](#q-tfp-12--a-restriction-of-a-marked-object-in-the-screen-gets-a-notice-not-a-hold)).

- **Which writes mark.** A create or an update of a project (its visibility included), a project member, a repository, a policy
  (a project's or the installation's), a CI mapping or the installation's theme (the resources of the first cut and the installation's
  policies) that carries the provider's header `Quader-Managed-By: terraform` and is
  authenticated by the CI token of a provisioning choice (R-CI-040, R-CI-041) whose scope asks for `admin`
  ([Q-TFP-29](#q-tfp-29--the-header-marks-only-from-a-provisioning-choices-token)). The server stores the choice's principal and the
  time with the object, in the write's transaction. The header of any other credential marks nothing, and a provisioning token without
  the header (a script of the pipeline) marks nothing either. The provider sends the header on every
  request. A write that changes nothing marks as well.
- **An object the code did not change.** The answer to a request whose writes mark names the choice in the header `Quader-Managed-By`, a
  read's too. The provider then plans `managed_by_pipeline = true` on an object without a marker, an imported one or one the code
  declares the way it is, and the apply writes the marker ([Q-TFP-7800](#q-tfp-7800--an-unmarked-object-plans-its-marker)). An object another choice
  marked plans nothing, and a token that marks nothing plans nothing.
- **What it does not do.** No write is refused because of a marker: the screen, the API and other pipelines change a marked object as
  before. A write that does not mark (a person's session, another token, a provisioning token without the header) leaves the marker as
  it is. No authorization reads the marker.
- **The read.** The read of one project, repository, policy or CI mapping, the answer of its create or update, each member of
  the list of a project's members, each mapping of the CI view's pipelines and the read of the installation's theme answer
  `"managedBy": {"principal": "ci:gitlab-com/provisioning:platform", "lastWrite": "2026-12-10T13:50:00Z"}` *(example)*; the member is
  absent on an unmarked object, on a project for a caller who may not list its members
  ([Q-AUTHZ-470](authorization.md#q-authz-470--a-project-names-its-people-to-an-internal-caller-and-to-its-members)) and on the theme for a
  caller without `settings:read`; a request that marks is told both; the lists of projects, repositories, policies and mappings never carry it
  ([Q-TFP-31](#q-tfp-31--the-reads-of-one-object-carry-the-marker-the-lists-do-not)). A body that sends it back has it ignored.
- **The screen.** A marked object's detail and edit view (the project's settings, the repository's settings, the policy's editor, the
  mapping's editor, the section **Theme** of the admin area) and a marked member's row say "Managed by `<principal>` · its next run undoes a change made here · written
  `<time>`" ([Q-UI-1915](api-and-ui.md#q-ui-1915--a-marked-object-says-so-in-one-line-and-each-act-that-takes-its-access-away-names-the-pipeline)).
  An act that removes or lowers access on a marked object (a member removed or its role lowered, a project's or a repository's
  visibility lowered, a policy or a CI mapping deleted, a policy's or a mapping's save that may take access away, a mapping disabled, a
  grant or an action of the CI view removed) says in its confirmation that the pipeline gives the access back at its next run unless
  its code changes too (Q-TFP-12).
- **The end.** The marker goes with its object. Deleting a provisioning choice deletes the markers that name its principal in the same
  transaction, also when an issuer's deletion takes the choice with it; disabling or replacing a choice keeps them
  ([Q-TFP-30](#q-tfp-30--one-table-a-cascading-key-per-kind-and-the-writers-principal-end-the-marker)). An object the code stops declaring
  without a destroy (a `removed` block, `terraform state rm`) keeps its marker; the time of the last write shows its age. The notice
  therefore names the choice that wrote the object, not code that declares it today: it errs on the safe side and can say that a pipeline
  may give access back where none will.

Acceptance criteria:

- A project created through a provisioning choice's token with the header reads `managedBy` with the choice's principal; a change of
  its display name with an administrator's token succeeds and leaves the marker and its time.
- The header with an administrator's token, or a provisioning token without the header, marks nothing; the header with a provisioning
  token marks a project, a member, a repository, a policy, a CI mapping and the theme; deleting the choice deletes those markers.
- An object imported with a provisioning token plans its marker; after the apply it reads `managedBy`, and the next plan is empty.

## Security notes

- A provisioning token administers configuration, not content and not credentials (Q-AUTHZ-445, Q-AUTHZ-446); whoever may push to
  the pinned branch administers what the choice names (H-2982 on [ci-federation.md](ci-federation.md#what-this-does-not-cover)).
- The state is the configuration in plain form and needs the protection of the configuration (H-2983).
- The provider holds the token for one run and sends it only to the endpoint; it writes no file.
- The release job holds no stored credential: its ID token is exchanged for a CI token that may deploy into one repository and is
  revoked when the step ends (Q-TFP-36); whoever may create a release tag decides what it publishes (H-3034).

## Tests

| Tier | What | Data | Seconds [I] |
|---|---|---|---|
| Unit (`internal/tfprovider/...`) | the mapping of every attribute both ways with one row per format block; import IDs; the write-only rules; the ETag in private state; the version warning; the token's sources and scheme; the retry and epoch rules against `httptest`; the validators against the OpenAPI document; a condition and a preset in the server's form, against its own code; drift and a lost answer through the provider's protocol, in process, against a stub of the API | in-memory structs | 1 to 2; 1.3 measured for the package |
| Unit (`internal/api/v1`, `internal/authz`) | the gate admits a provisioning token only on declared operations; the declaration test refuses `x-quader-ci: provisioning` on an operation of Q-AUTHZ-446's list; the bundle's capabilities | tables | under 1 |
| Integration, area `tfprovider` | the provider in process (`ProtoV6ProviderFactories`) against the in-process stack (`test/integration/testenv`), the pinned Terraform as `TF_ACC_TERRAFORM_PATH`: project life cycle with import; repository local, remote over a stub and virtual with the write-only password and headers; members; a project policy; a project CI mapping from a pick with the issuer's data source; a provisioning token through the issuer double `test/oidcstub` (`testenv.Pipeline`) with the guard's refusals; drift after a change in the API | bytes: no artifact is stored | about 60, shard b; 51.5 measured for the ten tests under the load of the shared machine (2026-12-16), plus about 2 for the pinned Terraform's download (38 MB); what drift adds stands in [test-cost.md](../developer/test-cost.md#435-what-drift-in-the-terraform-provider-adds-gap-32-2026-12-28) |
| Integration, area `tfprovider`, the module | `TestR_TFP_011_TheModuleCreatesAProjectWithItsRepositories`: the module from its path with `formats = ["npm"]` and a publisher, through the pinned CLI with the provider in process (reattached), then a second plan with `-detailed-exitcode` and the destroy | bytes: one project, two members, three repositories, one mapping; the remote fetches nothing | 4.1 measured under load (2026-12-16) |
| Unit (`internal/ci`) | `TestR_TFP_012_TheProvisioningSnippetOfEachKind`: the three kinds parse as YAML, name the first audience, the environment, the scope and ttl, the exports, the backend, init, plan, apply and the revocation in that order; the three refusals | strings | under 0.1 |
| Component (`web`) | the job beside a choice on the provisioning page, read on opening, its failure and Retry | the fakes | under 0.1 |
| Integration, area `ci` | R-CI-040: the save rules, the exchange with and without `admin`, the gate, the revocation, the audit actor ([provisioning_test.go](../../test/integration/ci/provisioning_test.go)) | ID tokens of the issuer double `test/oidcstub` (`test/cistub` serves the providers' REST APIs and mints no ID token) | about 7, measured |
| Unit (`internal/formats/terraform`) | R-TFP-002: the release script with a stand-in executable for two platforms; the publish script against a TLS stand-in of GitHub's ID-token endpoint and of the installation, whose upload the format's own handler answers: `201`, Quader's sums equal the release's, the same files again `200`, the token revoked; without the variables no request | bytes: a stand-in of 28 bytes, zips of a few hundred | under 1; 0.6 and 0.2 measured |
| Unit (`internal/tools/tfdocs`) | R-TFP-002: the documentation's schema in Terraform's JSON form; `make generate-check` compares the generated pages | in-memory schema | 0.01 measured; the generate about 1 |
| Nightly (`make test-tfprovider-tofu` in the latency job) | the same `tfprovider` area with OpenTofu as `TF_ACC_TERRAFORM_PATH` and `TF_ACC_PROVIDER_HOST=registry.opentofu.org` | as above | about 60; 71 measured for the ten tests under load, load average about 50 (2026-12-16) |
| Integration, area `projects` | R-TFP-013: the marking write and the screen's write that keeps it; who marks, the six kinds, the end with the choice ([managed_test.go](../../test/integration/projects/managed_test.go)) | ID tokens of `test/oidcstub`; no artifact | 6.8 measured for the two tests, about 5 of them the stack's start |
| Web unit (`web/src/app`) | the restricting acts, the confirmation's sentence and the notice ([managed-by.spec.ts](../../web/src/app/shared/managed-by.spec.ts)); a marked member's notice, its role lowered and its removal ([project-members.spec.ts](../../web/src/app/features/projects/project-members.spec.ts)) | fixtures | under 0.2 measured |

No end-to-end set on the kind cluster: the provider is a client of the API, and the stack in process shows everything it does. A
format adds one unit row and nothing to the integration area.

Test names: `TestR_TFP_001_…` to `TestR_TFP_013_…`, `TestR_CI_040_…`.

## Decisions

Each question below was decided by the development agent on 2026-12-10 from the listed options; the choices stand until the owner
objects.

### Q-TFP-1 · The provider is built on the plugin framework for Terraform 1.11 and OpenTofu 1.11

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) terraform-plugin-framework, protocol 6, Terraform and OpenTofu from 1.11 (chosen) | the framework HashiCorp recommends for new providers | write-only arguments, ephemeral resources, nested attributes, plan modifiers; both CLIs have write-only arguments from 1.11 ([OpenTofu 1.11.0](https://opentofu.org/blog/opentofu-1-11-0)) | a CI system's image with an older CLI cannot use the provider |
| (b) The older SDKv2, protocol 5 | | runs on older CLIs | no write-only arguments in the same form, no nested attributes; maintenance mode |
| (c) Protocol 6 without a framework (terraform-plugin-go) | | no framework dependency | every plan and state rule by hand |

**Choice:** (a). **Rationale:** write-only arguments are what keeps a secret out of the state (R-TFP-008), and both CLIs have them
from 1.11; before the first stable release no older CLI needs serving.

**Applied in the spec:** R-TFP-001, R-TFP-008.

### Q-TFP-2 · The provider lives in this repository and its module

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) This repository, this Go module (chosen) | `cmd/terraform-provider-quader`, `internal/tfprovider/...`, `terraform/` for docs, examples and the module | one change carries an API change and the provider's; the acceptance tests run against the stack in process; one version of every shared dependency | the module's dependency graph grows by the framework's; an architecture test keeps it out of `cmd/quader` |
| (b) This repository, a second Go module | `terraform/provider/go.mod` | the main module's graph stays as it is | two versions of shared dependencies drift apart; the tests cannot import `test/integration/testenv` without a replace directive |
| (c) A repository of its own | | the public registries' layout as is | an API change and the provider's land in two places; the tests need a running Quader |

**Choice:** (a). If the public registries are chosen (owner's question 1), the release also pushes the tag's provider sources and
`docs/` to a mirror repository `terraform-provider-quader`, as the registries ask; that repository is written only by the release.

**Rationale:** the provider is a client of an API that changes without backward compatibility before the first stable release;
only (a) lets one change keep both in step and test them together.

**Applied in the spec:** R-TFP-001, R-TFP-002.

### Q-TFP-3 · The provider has Quader's version and warns on a different server

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Quader's version, a warning on a different server (chosen) | released from the same tag | which provider fits which server is the version itself; one release flow | a release with no provider change still releases a provider |
| (b) A version of its own | | a provider release only when it changes | a compatibility table to keep; before 1.0 every API change breaks it |
| (c) Quader's version, an error on a different server | | no silent mismatch | an upgrade of the server would stop every pipeline until its lock file moves |

**Choice:** (a). **Rationale:** the meaning of a mismatch is not knowable in general; a warning tells the operator without
stopping a pipeline in the minute between an upgrade and its lock file's update.

**Applied in the spec:** R-TFP-002.

### Q-TFP-4 · The client is generated from the OpenAPI document

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) oapi-codegen at its pin with `client: true` (chosen) | the generator that already makes the server's models | one generator, one version; the client fails to build when the document changes a type the provider uses | a second configuration beside `internal/api/v1/gen/cfg.yaml` |
| (b) A hand-written client | | | drifts from the document silently |
| (c) The web UI's generated TypeScript client | | | another language |

**Choice:** (a). **Rationale:** the build is the first test of the provider against the API.

**Applied in the spec:** R-TFP-001.

### Q-TFP-5 · One repository resource whose format blocks are generated

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One resource, typed common attributes, a generated block per format (chosen) | the API's shape | a format adds a block by regeneration and a unit row (CLAUDE.md "A format adds a constant"); validators come from the schema | a large schema in the documentation |
| (b) A resource per format and class (`quader_npm_local_repository`) | | short pages | 25 formats times three classes; a format adds three resources and their tests |
| (c) A JSON attribute for the settings | | nothing to generate | no plan-time validation, diffs of a string |

**Choice:** (a). **Rationale:** the cost per format stays a constant, and the plan validates what the API would refuse.

**Applied in the spec:** R-TFP-007.

### Q-TFP-6 · Updates are merge patches of what changed, guarded by the ETag of the last read

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Merge patch of the changed attributes, `If-Match` from private state (chosen) | | a setting the configuration does not name stays as the screen left it; a change by someone else since the refresh is refused (412) | a `412` stops the apply until a new plan |
| (b) Replace with the whole resource | | simple | overwrites what the configuration does not name |
| (c) No `If-Match` | | never a `412` | the server answers 428; a lost update otherwise |

**Choice:** (a). **Rationale:** the API requires `If-Match` (R-API-012), and a patch of only what changed lets a team manage part
of a resource in Terraform without taking the rest from the screen.

**Applied in the spec:** R-TFP-004.

### Q-TFP-7 · A secret is a write-only argument with a version trigger

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `*_wo` with `*_wo_version` (chosen) | the framework's pattern | never in plan or state; a rotation is a version bump | Terraform and OpenTofu from 1.11 |
| (b) A `sensitive` attribute | | every CLI | the value is in the state in plain form |
| (c) Only `secret_ref` | | nothing secret passes through Terraform | needs the file under `config_as_code.secrets_dir` on every replica, which a pipeline cannot place |

**Choice:** (a), with `secret_ref` beside it. **Rationale:** a state is often shared wider than a secret may be (H-2983).

**Applied in the spec:** R-TFP-008.

### Q-TFP-8 · No resource of the first cut issues a credential

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) None in the first cut; later an ephemeral `quader_technical_token` for a static token (chosen) | | no credential in state; a CI token never issues one (Q-AUTHZ-446) | a team creates its service accounts' tokens in the screen |
| (b) A `quader_technical_token` resource | | | the secret lands in the state |

**Choice:** (a). **Rationale:** an ephemeral resource hands the token to another provider within one run and keeps it out of state;
it belongs to the later service-account resources.

**Applied in the spec:** R-TFP-008.

### Q-TFP-9 · The provider takes a ready token and the pipeline exchanges before init

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A ready token; the exchange is a step of the pipeline (chosen) | `QUADER_TOKEN` or `TF_TOKEN_<host>` | `init` needs the token before the provider runs, to fetch the provider from Quader; one exchange per job, which a single-use GitHub ID token allows (R-CI-018) | a pipeline step more, which the snippet writes (R-TFP-012) |
| (b) The provider exchanges an ID token itself (`oidc_token`) | | one variable | a second exchange per job, refused for a single-use ID token; the token for `init` is still needed |

**Choice:** (a). **Rationale:** the token is needed before the provider runs; a second path into the exchange would be one more
thing to secure for nothing.

**Applied in the spec:** R-TFP-003, R-TFP-012.

### Q-TFP-10 · The provider is published only to the owner's installation while Quader is on major version 0

Status: **Decided by the owner on 2026-12-10**: "Vielleicht später ein Release im public repo. Erstmal nur intern in unsere Quader
Instanz. Solange wir hier noch mit v0 aufbauen, kümmern wir uns noch nicht um Terraform public."

| Option | What it takes | For | Against |
|---|---|---|---|
| (a) Only the installation's own Terraform repository (chosen) | The release step of TFP-6 uploads into it, signed in as the release's pipeline | Nothing public, no public repository or key to keep | A fresh installation gets the provider by that upload, not from a public registry |
| (b) Also both public registries | A public mirror repository written by the release, an RSA key as a release secret, the owner's sign-in at the registries | `terraform init` from anywhere | A public promise while the API still breaks on every release |
| (c) Only the public registries | As (b) | | The installation cannot serve its own pipelines |

**Choice:** (a). Revisited with the first stable release.

**Applied in the spec:** R-TFP-002 (the release).

### Q-TFP-11 · The Helm values lead and lock; Terraform covers more, marks what it writes and locks nothing

Status: **Decided by the owner on 2026-12-10**: "Helm ist weiter führend. Was in Helm definiert ist kann nicht geändert werden. Die
Abdeckung die uns Helm aber im Moment liefert ist nicht so umfangreich wie es Terraform einmal tun wird. Einstellungen die in Terraform
durchgeführt werden bekommen nicht die sperre wie sie die Helm Values durchführen. Helm Values über alles." And the same day: "Wir
können auch gerne diskutieren ob terraform values geschützt sein sollten oder ggf. Nur manche. Da will ich mich nicht hart festlegen
wenn du das anders siehst"; of the options below he chose (b).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Nothing | An object Terraform wrote is like any other | Nothing to build | A change in the screen is undone silently at the next run; nobody sees beforehand that the code owns the object |
| (b) A marker, no lock (chosen) | The server records the pipeline that wrote the object; the screen says that its next run undoes a change | The surprise goes, an emergency change stays possible; one record per object | The marker informs and enforces nothing |
| (c) Lock the trust objects | CI mappings and policies Terraform wrote answer 409 to every other writer; an administrator releases them | The code alone changes who a pipeline may be | Blocks the fastest response to a compromised pipeline; a release path for a lost state |
| (d) Lock everything, an administrator releases | Every object Terraform wrote answers 409 to every other writer | The code is the only truth | Blocks emergency changes on everyday objects of plain users; a lock and a 409 per kind of object and a screen to release |

| Layer | Declares | Lock |
|---|---|---|
| Helm values (and what they declare at startup) | CI issuers, role bindings, identity providers, Bastions, upstream accounts | A write through the API or the provider answers 409 `…managed_by_configuration` / `managed_by_config`; the UI shows it read-only |
| Terraform (this provider) | Projects, repositories, members, policies, CI mappings, and more over time | None: the object is marked as the pipeline's (R-TFP-013); the UI and the API may still change it, and `plan` shows the drift |

**Choice:** values first. A resource whose object the values declare is refused by the server; the provider names the values in the
error and does not retry. What Terraform writes is marked and not locked (b). The provider does not replace R-OPS-029 to R-OPS-032.

**Applied in the spec:** the section [Configuration as code](#configuration-as-code), R-TFP-004, R-TFP-013.

### Q-TFP-12 · A restriction of a marked object in the screen gets a notice, not a hold

Status: **Decided by the owner on 2026-12-10**: of the options below he chose (b); the development agent had recommended (a).

Context: a marked object stays changeable (Q-TFP-11). An Owner who in an emergency removes access that the pipeline's code still
declares (a member, a role, the visibility, a policy, a CI mapping) has it given back by the pipeline's next apply.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The restriction holds | The pipeline may write the object only with its current value, which ends the hold, or delete it; any other write answers 409 naming who restricted it and when; an Owner can release the hold | A forgotten change of the code fails the pipeline instead of giving the access back | A state per kind of object, a 409 the provider maps, a release in the screen; estimated 1 to 2 builder-days |
| (b) A notice in the screen (chosen) | The restricting act's confirmation says that the pipeline gives the access back at its next run unless its code changes too | The screen's text only | A forgotten change of the code gives the access back silently (H-2995) |
| (c) The restriction ends the marker | The object leaves the pipeline's management | Nothing beyond the marker | Does not help: Terraform creates the missing object again at its next run and marks it again |

**Choice:** (b).

**Applied in the spec:** R-TFP-013, H-2995.

### Q-TFP-13 · A 412 authz_epoch_unknown drops the epoch and sends the request once more

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

Context: the provider sends the highest epoch it has seen as `Quader-Authz-Min-Epoch` (R-TFP-004). A replica that has not reached
it answers `412 authz_epoch_unknown` (R-API-052), the same status as a changed ETag but a different code.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Drop the epoch and send once more (chosen) | the second attempt goes without the header; it counts as no retry | the request succeeds on a replica that is behind; the `412` of a changed ETag is untouched, its code differs | the read may not see the provider's own last write on that replica |
| (b) Treat it like a `503` and wait | a retry with backoff while the epoch is kept | the read sees the write | an epoch the server never issued (a reset installation) fails every attempt |
| (c) Fail with the problem | | nothing hidden | a plan fails on a replica's lag |

**Choice:** (a). **Rationale:** an epoch the installation no longer knows is what the code says, and keeping it fails every later
request; the write's own answer is already in the state, so a read without the epoch costs at most a drift that the next plan
corrects.

**Applied in the spec:** R-TFP-004.

### Q-TFP-14 · A wait between two attempts is at most a minute

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Backoff from 0.5 s doubling to 8 s; `Retry-After` honoured up to 60 s (chosen) | the default four retries wait 7.5 s in all without `Retry-After` | a lost connection is retried at once; the server's own wait is kept | a server that asks for more than a minute is asked earlier |
| (b) `Retry-After` without a bound | | the server decides | one answer can hold a pipeline for hours |
| (c) A fixed wait | | simple | too long for a lost connection, too short for a rate limit |

**Choice:** (a). **Rationale:** the pipeline's job has a timeout of its own; a minute is the longest wait one answer may cost it.
`retries` (0 to 20, default 4) bounds the count.

**Applied in the spec:** R-TFP-004.

### Q-TFP-15 · The generated client covers only the operations the provider calls

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `include-operation-ids` in `internal/tfprovider/gen/cfg.yaml` (chosen) | the generator writes the client of the listed operations and the types they reach | about 5,200 generated lines for the ten operations; a change of an operation the provider does not call does not touch it | a new resource adds its operations to the list |
| (b) The whole document | | nothing to list | the client of every operation, all of it in the provider's binary |
| (c) The server's generated models | | one set of types | the provider would import a server package (R-TFP-001) |

**Choice:** (a). **Rationale:** the list is the provider's surface of the API in one place, and the build still fails when the
document changes an operation it calls (Q-TFP-4).

**Applied in the spec:** R-TFP-001.

### Q-TFP-16 · An update without a kept ETag is not sent

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

Context: the ETag of the last read is kept in private state (R-TFP-004). A state written by hand or by another tool has none.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The update fails with "No ETag in the state" and asks for a refresh (chosen) | | nothing is overwritten that the provider has not read | one more command in a rare case |
| (b) Send `If-Match: *` | | the update goes through | a change made in the screen since is overwritten silently, which `If-Match` exists to prevent |
| (c) Read first, then send with that ETag | | the update goes through | the same lost update, one request later |

**Choice:** (a). **Rationale:** every path through the provider keeps an ETag; a state without one did not come from a refresh, and
only a refresh shows the operator what is on the server.

**Applied in the spec:** R-TFP-004.

### Q-TFP-17 · The token goes over https, plain http only to a loopback address, and no redirect is followed

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `https`; `http` only to `localhost` or a loopback address; a redirect is returned, not followed (chosen) | | the token never crosses a network in the clear; it reaches no other host, and no other path, than the endpoint | an installation reached over plain http in a closed network needs TLS |
| (b) Any scheme | | every setup works | a typo sends a provisioning token in the clear |
| (c) Redirects followed to the same host | the default of Go's client | a moved path keeps working | a redirect may carry the token to a path the operator never named |

**Choice:** (a). **Rationale:** a provisioning token administers the installation's configuration (Q-AUTHZ-445); the loopback
exception is what the tests and a port-forward need.

**Applied in the spec:** R-TFP-001, R-TFP-003.

### Q-TFP-21 · A write-only argument sits at the resource's top level

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

Context: the plugin framework refuses a write-only attribute inside a computed nested attribute, and `remote` is computed, so that a
block left out keeps the server's value (R-TFP-004).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `remote_password_wo` and `remote_password_wo_version` at the top level; `remote.password_secret_ref` and `remote.password_set` stay in the block (chosen) | a secret member at the path `a.b` gives `a_b_wo` | `remote` stays computed; the generator names every secret alike | the value is not written inside the block it belongs to |
| (b) `remote` optional and not computed | | the value in its block | a remote that takes its format's default upstream and writes no `remote` block plans the block's removal on every run |
| (c) `remote` as a nested block | | as (b) | a block is never computed: the same removal |

**Choice:** (a). **Rationale:** only (a) keeps "a member left out keeps the server's value" for the whole block; the plan-time refusal
treats the argument as part of `remote`.

**Applied in the spec:** R-TFP-008.

### Q-TFP-22 · The repository's members are a generated table, mapped by one hand-written engine

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `blockgen` writes the members of `Repository` as a `[]field`; `fields_schema.go` and `fields_map.go` build the schema, the validators, the bodies, the state and the pointers from it (chosen) | the generated file is data | each rule (computed, normal forms, defaults of list elements, secrets) is written once; a format adds a row of data | the mapping is generic code, read through the table |
| (b) Generated framework code per block | a schema and a mapping function per format | each block's code is plain to read | every rule repeated per block in generated code; a rule's fix regenerates everything |
| (c) HashiCorp's OpenAPI code generator | the document to a provider specification to framework code | a maintained tool | no `oneOf` secret, no merge patch, no class or format block; one more tool to pin |

**Choice:** (a). **Rationale:** a format's block then costs no hand-written line (Q-TFP-5), and a rule the provider learns (a normal
form, a destination of a secret) is one entry for every block.

**Applied in the spec:** R-TFP-007.

### Q-TFP-23 · A member left out keeps the server's value and is never sent as null

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every member optional and computed; the plan keeps the state's value, the patch sends only what the plan changed (chosen) | | a team manages part of a repository in code and the screen keeps the rest (Q-TFP-6); defaults that depend on the format or a preset stay the server's | a member whose `null` means something cannot be set back to null from the code; since 2026-12-28 one whose default is `null` is an exception (Q-TFP-7790) |
| (b) An empty string sends null | | clears a nullable string | not generic: an empty string is a value of some members; no form for a number |
| (c) Not computed, with the schema's defaults | | what the code says is what is stored | the provider would have to know the defaults of every format and preset; a member the code does not name is reset by every apply |

**Choice:** (a).

**Applied in the spec:** R-TFP-004, R-TFP-007.

### Q-TFP-24 · An element of a list of objects is sent whole, its members neither computed nor kept

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.

Context: the framework matches the elements of a list of the plan and of the state by position.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Members of an element optional, not computed; one left out takes the schema's default, and an answer of the default reads as left out (chosen) | `remote.extra_hosts`, `virtual.pinning.rules` | what the code says of an element is what is stored | a member set in the screen on an element the code names is reset by the next apply that changes the list |
| (b) Computed, kept from the state's element at the same position | the framework's usual way | the screen's values stay | a host inserted before one with `send_credentials = true` takes that value: the credentials go to the new host |
| (c) A set keyed by a member | | no positions | the framework cannot keep a set element's computed member either; the pin rules' order would be lost |

**Choice:** (a). **Rationale:** (b) sends a credential to a host nobody chose.

**Applied in the spec:** R-TFP-007.

### Q-TFP-25 · What a policy or a CI mapping grants is the configuration's whole

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

Context: an unset optional attribute keeps the server's value (Q-TFP-23). A policy's entries and a mapping's condition and grants
decide who gets what; kept from the server, a grant removed from the code would stay on the server.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) What grants is the code's; `description`, `enabled`, `labels` keep the server's value (chosen) | a policy's `repositories`, `packages`, `paths`, `entries` and a mapping's `match`, `grants`, `max_ttl_seconds`, `allow_unprotected_refs` are optional and not computed: left out is none, unbounded, `false` | a grant removed from the code is removed; one added in the screen shows as drift; a mapping disabled in the screen in an emergency stays disabled until the code names `enabled` | a description or a label changed in the screen is no drift |
| (b) Every member computed, as a repository's (Q-TFP-23) | | one rule for every resource | removing a grant from the code leaves it on the server, silently |
| (c) Every member the code's, `enabled` too | | the code is the whole object | the next apply enables again a mapping an Owner disabled to stop a compromised pipeline |

**Choice:** (a). **Rationale:** a pipeline that keeps access in code has to be able to take it away in code; the emergency stop stays in
the screen.

**Applied in the spec:** R-TFP-004, R-TFP-009.

### Q-TFP-26 · A value the server stores in its own form is compared in that form

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

Context: the server writes a condition back in its own key order, without whitespace and without `"ignoreCase": false`, expands a
policy entry's presets and resolves an inline grant's `ownership` and a triggering user's `if_unknown`. A plain comparison plans a change
on every run, and a mapping's replace that is not a pure widening ends the tokens it gave (R-CI-017).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The plan keeps the state's value when the configuration's is the same in the server's form; the read keeps the configuration's spelling (chosen) | a plan modifier per attribute and a read that compares; Terraform takes the prior value as the provider's statement that both are the same | a respelled condition plans and sends nothing; an import plans nothing against the code | the provider holds the server's forms (the presets, the dropped member), each held by a unit test against the server's own code |
| (b) The framework's semantic equality of a custom type | | the framework's mechanism | runs at read and apply only: a respelled configuration still plans an update, which ends the mapping's tokens |
| (c) The server's form only | the configuration must write the condition in the server's order | nothing to hold | `jsonencode` sorts keys, so no configuration plans empty |

**Choice:** (a).

**Applied in the spec:** R-TFP-004, R-TFP-009.

### Q-TFP-27 · A mapping's attributes are the API's members, and a tier has only the grants it takes

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

Context: the first text of R-TFP-009 named a mapping's `disabled` and `ttl` and no `priority`; the API has `enabled`,
`maxTtlSeconds` and a required `priority`, and the project's tier refuses `groups`, `serviceAccounts` and `groupsFromClaim` (R-CI-013,
R-CI-024).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The API's members in snake case; the project resource without the three grants (chosen) | `enabled`, `priority`, `max_ttl_seconds`, `labels`, `allow_unprotected_refs` | one vocabulary with the API and the screen; the plan refuses a grant the tier refuses | `priority` must be chosen in the code |
| (b) `disabled` and `ttl` as first written | | | a second name for every member; a `ttl` is no bound |
| (c) One schema for both tiers | | one resource description | a project mapping with `groups` fails at apply, not at plan |

**Choice:** (a).

**Applied in the spec:** R-TFP-009.
### Q-TFP-29 · The header marks only from a provisioning choice's token

Status: **Decided by the development agent on 2026-12-11**, building R-TFP-013 (TFP-8) — selected from the options below; it stands
until the owner objects.

Context: R-TFP-013 first let either mark: a provisioning choice's token, or any credential with the header
`Quader-Managed-By: terraform`. The header is the client's claim.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The header and a provisioning token, both (chosen) | `managed.WriterOf`: a write marks when the header is `terraform` and the request authenticated with a provisioning choice's token whose scope asks for `admin` | the marker names only a pipeline whose next run really writes the code back; a person's or another script's header cannot make an object look managed | a person who runs Terraform from a laptop leaves no marker |
| (b) Any credential with the header | the marker names whoever sent it | a laptop's apply is marked too | any token can put a notice on any object it may write, naming itself; the notice's promise ("its next run undoes a change") holds for no laptop |
| (c) Every write of a provisioning token, header or not | no header | nothing for the provider to send | a pipeline's script that fixes one value by `curl` marks it although no code declares it |

**Choice:** (a). The header is read in `markingWriter` of the edge's authorize wrapper and put into the request's context; the services
mark in the write's transaction.

**Applied in the spec:** R-TFP-013.

### Q-TFP-30 · One table, a cascading key per kind, and the writer's principal end the marker

Status: **Decided by the development agent on 2026-12-11**, building R-TFP-013 (TFP-8) — selected from the options below; it stands
until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One table `managed_marker` with a column and a cascading foreign key per kind, and `writer_id` cascading from `principal` (chosen) | a row per marked object | the marker goes with its object and with the choice's principal without a statement in any delete path, an issuer's cascade included; one place to read; the five object tables stay as they are | five nullable columns and a check that one is set |
| (b) Two columns on each of the five tables | `managed_by`, `managed_at` beside the object | one read with the object | five migrations of hot tables; a choice's end needs a statement per table |
| (c) A table keyed by kind and ID, no foreign key | generic | a new kind needs no column | the marker outlives its object; a cleanup in every delete path |

**Choice:** (a). The end of a choice is its principal's deletion (`deleteOf` and the issuer's cascade both delete it), not the
revocation of its tokens: disabling or replacing a choice ends its tokens (Q-CI-128) and keeps its markers, since its code still
declares the objects.

**Applied in the spec:** R-TFP-013; [00231_managed_marker.sql](../../internal/meta/postgres/migrations/00231_managed_marker.sql). The
installation's theme has no row of its own to refer to: its column is a flag that at most one marker sets
([00394_managed_marker_theme.sql](../../internal/meta/postgres/migrations/00394_managed_marker_theme.sql)).

### Q-TFP-31 · The reads of one object carry the marker, the lists do not

Status: **Decided by the development agent on 2026-12-11**, building R-TFP-013 (TFP-8) — selected from the options below; it stands
until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The read of one object, the answer of its write, the members of a project and the mappings of the CI view (chosen) | where a view shows one object or acts on it | the views that show the notice and the confirmations that name the pipeline have it; one query a page where a list acts | the list of a tier's mappings reads the one mapping before its delete asks |
| (b) Every list too | `managedBy` on every item | no extra read | a query per list for a member most lists never show |
| (c) A resource of its own (`/managed-markers`) | the UI asks separately | the objects' documents unchanged | a second request per view; two answers that can disagree |

**Choice:** (a). A member's write answers without it; the list read after the write carries it.

**Applied in the spec:** R-TFP-013; `ManagedBy` in [openapi.yaml](../../api/openapi.yaml).

### Q-TFP-35 · The release uploads unsigned, and the installation signs

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

Context: R-TFP-002 first named a detached `…_SHA256SUMS.sig`. The Terraform format signs every provider version with the repository's
own key and serves only that signature; an uploaded `SHA256SUMS` and `.sig` are kept as the publisher's files
([Q-TF-8](formats/terraform.md#q-tf-8--quader-signs-sha256sums-with-the-repositorys-key-the-publishers-signature-is-kept-not-served)).

| Option | What it takes | For | Against |
|---|---|---|---|
| (a) No signature in the release; the installation signs (chosen) | The release's `SHA256SUMS` goes with the zips; the upload compares it with the bytes it received | No key in the release job, nothing to rotate or leak; `terraform init` checks Quader's signature either way | The signature proves the bytes came through the installation, not from the release (H-2962 on the format's page) |
| (b) The release signs with a GPG key held as an Actions secret | A key, its secret, `gpg` in the job | A publisher's signature kept beside the version | A stored credential in the job; no client reads the kept signature, so it protects nothing today |
| (c) A keyless signature of the sums | A signing service and its trust anchors | No stored key | A second signature layer nobody verifies yet |

**Choice:** (a). Revisited when the provider goes to a public registry (Q-TFP-10), which needs the publisher's key.

**Applied in the spec:** R-TFP-002.

### Q-TFP-36 · The release job signs in with its ID token and reads the installation from two variables

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

| Option | What it takes | For | Against |
|---|---|---|---|
| (a) GitHub's ID token, exchanged at the installation for a CI token (R-CI-007); `QUADER_URL` and `QUADER_TERRAFORM_REPOSITORY` as repository variables; without them a notice and no publish (chosen) | `id-token: write` on the job; a CI issuer and a mapping that grants `deploy` on the one repository | No stored credential; the token lives for the step and is revoked at its end; the mapping decides what the job may do | The installation must reach GitHub's issuer, and the owner sets up issuer and mapping once |
| (b) A service account's token as an Actions secret | A secret, its rotation | Works without a CI issuer | A long-lived credential that outlives the release |
| (c) The two values as secrets | | | They are not secret; a secret is masked in every log line, so the job's notices become unreadable |
| (d) The publish fails when the variables are unset | | A missing setup is loud | Every release stays red until the installation exists |

**Choice:** (a).

**Applied in the spec:** R-TFP-002.

### Q-TFP-37 · The documentation is written from the provider's schema, read in process

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

| Option | What it takes | For | Against |
|---|---|---|---|
| (a) `internal/tools/tfdocs` reads the schema from the provider in process, writes it in the form of `terraform providers schema -json` and hands it to `tfplugindocs` (chosen) | A converter of about 150 lines and a test of its form | No Terraform binary and no network in `make generate`; about a second | The converter follows Terraform's JSON form by hand; its test pins the form Terraform 1.17.3 prints |
| (b) `tfplugindocs` as it comes | It builds the provider and downloads Terraform at every run | No converter | A download in every `make generate-check` |
| (c) The pinned Terraform's `providers schema -json` | A provider install in a temporary configuration | Terraform's own form | A build, a mirror and the binary in the generate step |

**Choice:** (a). Measured once: the converter's JSON equals Terraform 1.17.3's for the whole provider.

**Applied in the spec:** R-TFP-002.

### Q-TFP-38 · The provider's namespace and type are both quader

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

Context: a provider's address in a Terraform repository is `<host>/<namespace>/<type>`, the host bound to the repository (R-TF-002);
the namespace is free, the type is the executable's `terraform-provider-<type>`.

| Option | For | Against |
|---|---|---|
| (a) Namespace `quader`, type `quader` (chosen) | The same address in every installation, the host aside; reads as the provider's name | |
| (b) The project's key as namespace | | The address changes with the project the owner picks for the repository |
| (c) The GitHub organisation as namespace | The address a public registry would give later | A rename of the address when Q-TFP-10 is revisited is a change of every configuration either way |

**Choice:** (a).

**Applied in the spec:** R-TFP-002.

### Q-TFP-40 · The module's provider address is written into its release archive

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

Context: a module names its provider's source address in `required_providers`. The provider is published to the installation's own
Terraform repository (Q-TFP-10), whose host and namespace are the installation's; the development address of
`cmd/terraform-provider-quader` is `terraform.local/quader/quader`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The repository holds the development address; the release archive writes the published one and `version = ">= <release>"` (chosen) | `hack/release/terraform-module.sh <version> <address> <archive>` rewrites exactly one line and fails otherwise | the module is tested from its path against the provider in process; one archive per installation's address | the archive differs from the tree by one line |
| (b) No `required_providers` in the module; the root module names the provider | | no rewrite | Terraform takes `hashicorp/quader` for an unnamed source and fails at init |
| (c) A fixed public address | | one archive for every installation | no such registry while Quader is on major version 0 (Q-TFP-10) |

**Choice:** (a).

**Applied in the spec:** R-TFP-011.

### Q-TFP-41 · The module takes the condition and the addresses from the server

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

Context: the publisher's mapping needs the condition the screen's pick writes (the CI system's claims for the repository's ID, the
branch, its protection and the environment), and an output needs a repository's client address. Both are the server's rules: the
profiles of R-CI-038 and the formats' address templates.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Two data sources: `quader_ci_pick` asks `conditions:from-pick`, `quader_format` reads `GET /api/v1/formats` (chosen) | the module holds neither claims nor templates | one rule, the server's, as the screen uses it; a new CI system or format needs no module release | two reads per plan; the pick needs the project's ID, so a first plan reads it at apply |
| (b) The claims of each CI system and each format's address in HCL | | no read | a second copy of the server's rules, wrong after the first change of a profile |
| (c) The caller passes the condition | | | the plain path asks a team for a condition in the server's JSON |

**Choice:** (a). `listFormats` is public, so a provisioning token narrowed to projects reads it too (Q-AUTHZ-450).

**Applied in the spec:** R-TFP-010, R-TFP-011.

### Q-TFP-42 · The module names principals by name

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

Context: H-3029: a principal deleted and created again under its name gets back what the code grants. The module writes members and,
through the mapping, nothing by principal; its members are the case.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) By name, as the resources (chosen) | `owners = ["group:web-leads"]` | the plain path names what a team knows; the re-grant shows as an add in the plan and in the audit log with the job as actor | H-3029 stays open for the module's members |
| (b) By the principal's ID from a data source | | a new principal of an old name gets nothing | a lookup per member; no data source reads a group or a user yet; the plain path names IDs |
| (c) Refuse a principal created after the member | | | the server keeps no creation time a plan could compare |

**Choice:** (a). **Rationale:** what protects is the review of the plan; an ID in the code moves the problem to whoever writes the ID.

**Applied in the spec:** R-TFP-011, H-3029.

### Q-TFP-43 · The module's mapping leaves `enabled` to the server

Status: **Decided by the development agent on 2026-12-11** — selected from the options below; it stands until the owner objects.

Context: a CI mapping's `enabled` is optional and kept from the server when the code leaves it out (Q-TFP-25). The builder of TFP-5
left open whether it should default to `true`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `enabled` stays optional and computed; the module does not set it (chosen) | a new mapping is enabled, the server's default | an Owner who disables a compromised pipeline's mapping in the screen keeps it disabled through the next apply | a mapping disabled by mistake shows no drift |
| (b) Default `true` | | the code is the whole mapping | the next run of the pipeline it should stop enables it again |
| (c) A module input `enabled` | | | a second switch beside the screen's emergency stop on the plain path |

**Choice:** (a).

**Applied in the spec:** R-TFP-009, R-TFP-011.

### Q-TFP-44 · A remote's headers are a plain list and a write-only map of the sensitive values

Status: **Decided by the development agent on 2026-12-16** — selected from the options below; it stands until the owner objects.

Context: `remote.headers` is a list whose elements are plain or sensitive (R-REPO-036). A sensitive value is a `SecretField`, and the
framework has no write-only attribute inside a list or a computed object (Q-TFP-21), so the generator left the list out.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The plain list `remote.headers` of `name` and `value`; the sensitive values a write-only map `remote_headers_wo` by name with `remote_headers_wo_version`; `remote.headers_secret_ref` and `remote.headers_set` by name (chosen) | the password's pattern with a name as key | no value in plan or state; a plain header is drift like any member; the server keeps a value by its header's name (Q-REPO-584), the map's key | the sensitive headers are written apart from the plain ones |
| (b) One list with `sensitive` and the value in it, marked `sensitive` | | one list as the API has it | the value stands in the state (Q-TFP-7) |
| (c) One write-only list of every header | | | a plain header removed in the screen is no drift; nothing is read back |
| (d) Headers stay with the API and the screen | | | a remote that needs one cannot be provisioned in code |

**Choice:** (a). **Rationale:** the map's key is what the server stores a value by, so a reordered or extended list never moves a
value, and every rule of the password (sent when it must, a removal in the screen planned again) holds per name.

**Applied in the spec:** R-TFP-008.

### Q-TFP-7780 · The version of a write-only value is stored beside it

Status: **Decided by the development agent on 2026-12-28** — selected from the options below; it stands until the owner objects.

Context: the read says only that a value is stored, so a password another writer replaced was no drift.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The writer gives the value a number; the server stores it beside the value, returns it and drops it when a value comes without one (chosen) | `{"value": …, "version": 3}`, read as `{"set": true, "version": 3}` | the provider's own argument `<path>_wo_version` becomes what is stored; a replaced value shows as drift; the number says nothing of the value | a writer that gives the same number is not seen (H-5183) |
| (b) The server counts each write of a value | | no writer can hide a replacement | the code cannot name the count, so the provider would keep a second number, and an import could not tell whose value is stored |
| (c) The read returns a digest of the value | | the exact comparison | a digest of a weak password can be guessed offline by every reader of the configuration |

**Choice:** (a). A value without a version in the code has the version 0, so its replacement shows as well. A version without a value is
refused at plan: nothing could be sent for it. A kept value (`{"set": true}`) keeps its version whatever the request says.

**Applied in the spec:** R-TFP-008, H-5183; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-033.

### Q-TFP-7790 · A nullable member left out is cleared

Status: **Decided by the development agent on 2026-12-28** — selected from the options below; it stands until the owner objects. It
narrows Q-TFP-23 for these members.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A member that may be `null` and whose default is `null` is optional and not computed (chosen) | left out it plans `null`, and the patch sends `null` | removing `deploy_target` from the code makes the virtual repository read-only; the code says what is stored; the generator reads both facts from the API's document | a value set in the screen for a member the code does not name is drift and is cleared |
| (b) A list `clear = ["virtual.deploy_target"]` | | nothing is cleared unasked | a second way to say what leaving out says; it stays in the code for ever |
| (c) Every nullable member, whatever its default | | one rule | two limits, `remote.limits.max_artifact_bytes` and `max_upstream_requests_per_minute`, have a default that is a number: leaving them out would remove it. They take `0` instead (Q-TFP-27900) |

**Choice:** (a). It holds within a block the code gives: a block left out as a whole keeps its members, the nullable ones included.

**Applied in the spec:** R-TFP-004, R-TFP-007.

### Q-TFP-7800 · An unmarked object plans its marker

Status: **Decided by the development agent on 2026-12-28** — selected from the options below; it stands until the owner objects.

Context: a marker is written with a write, and Terraform writes nothing for an object that is as the code declares it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The answer says that the token's writes mark; the provider plans the computed attribute `managed_by_pipeline` on an object without a marker, and the update writes the object as it is (chosen) | one line in one plan | the plan says what the apply does; `plan` alone changes nothing | the first plan after an import is not empty |
| (b) A read with the header marks | | no plan line | a `GET`, and so a mere `plan`, writes |
| (c) The provider marks at import | | | an object that is declared and never imported stays unmarked; an import would write |

**Choice:** (a). An object that another choice marked plans nothing: two pipelines that declare one object would otherwise write it in
turn for ever. The write that marks is the object's ordinary one:

| Object | The write | Audit event |
|---|---|---|
| project, repository, member, theme | the level, an empty patch, the role or the theme it has | none: nothing changed |
| policy, CI mapping | an empty patch, the same replace | `authz.policy.updated`, `ci.mapping.updated`, without a difference |

An unchanged replace of a mapping keeps the tokens it gave (R-CI-017) and, as every replace, makes the caller the mapping's writer
([Q-AUTHZ-430](authorization.md)).

**Applied in the spec:** R-TFP-013.

### Q-TFP-7810 · A `412` after the provider's own repeat is a success when the object is as planned

Status: **Decided by the development agent on 2026-12-28** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) After a `412` to a request the provider had sent before, it reads the object and compares it with the plan (chosen) | as planned: the update succeeded, the read's ETag is kept; otherwise the diagnostic of R-TFP-004 | a lost answer no longer fails an apply that took effect; a change by somebody else is still refused | one read more after a lost answer |
| (b) An `Idempotency-Key` on every update | | the first answer is replayed | the server would keep an answer for every update, for a case the ETag already tells |
| (c) No repeat of an update without an answer | | no `412` of one's own | every short interruption fails the apply |

**Choice:** (a). The object is as planned when an update computed from the read would send nothing, the versions of the write-only values
and the marker included. The first `412`, to a request sent once, is never read again.

**Applied in the spec:** R-TFP-004.

### Q-TFP-17370 · The entry a mapping writes into its policy is no change of the policy's plan

Status: **Decided by the development agent on 2026-12-31** (package SRF-MAPPINGPOLICYPLAN-1) — selected from the options below; it stands
until the owner objects.

Context: a mapping's save adds `ci:<issuer>/<project>/<mapping>` with `read` to each policy of its `grants.policies` (R-CI-013), and an
entry of that principal is what makes the mapping list the policy. In the code the mapping names the policy, so the policy comes first and
cannot name the mapping, which does not exist yet.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The policy's resource leaves an entry of a CI mapping with exactly `read` out of `entries`, shows it in the computed `mapping_entries` and keeps it when it writes (chosen) | the mapping's code decides whether it lists the policy, the policy's code decides everything else | both stand side by side and the plan is empty; what gives more than `read` is still a change | a `read` entry of a mapping that is not in the code shows in `mapping_entries` alone |
| (b) A mapping's save writes no entry; the policy's code names the mapping | one owner of the list | no exception | a grant of the mapping's screen needs an edit of the policy; the code needs two applies |
| (c) The code ignores changes of `entries` | nothing to build | | every other change of who holds the policy is hidden too |

**Choice:** (a). An empty plan is the requirement; `mapping_entries` is what a reader of a plan or an output sees of it, and an update's plan
says which entries stay. An entry that gives a mapping more and that the code does not name is planned away, and the apply leaves what
the mapping's save wrote, `read`: the same for an entry the code gave more and names no longer. An entry the code names is the code's, one
with `read` included, and goes with it.

**Applied in the spec:** R-TFP-009. Code: `policyState`, `mappingsKept` and `ModifyPlan` of [policy.go](../../internal/tfprovider/policy.go).
Tests: `TestR_TFP_009_AMappingsEntryIsTheMappings`, `TestR_TFP_009_AMappingAndItsPolicySideBySide` (`tfprovider`).

### Q-TFP-27900 · `0` is the null of a limit whose default is a number

Status: **Decided by the development agent on 2026-12-31** (package SRF-TFNOPACE-1) — selected from the options below; it stands until the
owner objects.

Context: left out, `remote.limits.max_artifact_bytes` and `max_upstream_requests_per_minute` take the format's or the preset's number; the
API's `null` means the system's bound and no limit. Terraform cannot tell a `null` in the code from leaving out.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `0` stands for the API's `null` (chosen) | a write sends `null` for it; a read's `null` is the code's `0`, else null | one member, one place; the least number either limit takes is 1, so `0` is free | the API and the code spell one value differently |
| (b) A second attribute, `no_pace = true` | | reads as a sentence | two attributes that can contradict each other, for each such limit |
| (c) Leaving out clears, as Q-TFP-7790 | | one rule | a remote whose code names no limit would lose the preset's pace |

**Choice:** (a). `blockgen` finds such a member in the document (an integer that may be `null` and states no default) and fails until
`zeroSentences` says what its `0` means, so the next one is not forgotten.

**Applied in the spec:** R-TFP-007. Code: `zeroIsNull` of [fields.go](../../internal/tfprovider/fields.go). Tests:
`TestR_TFP_007_ZeroIsTheLimitsNull`, `TestR_TFP_007_ANullWithoutADefaultNeedsItsSentence`, area `tfprovider`.

### Q-TFP-30630 · The check for newer versions is a resource with its switch alone

Status: **Decided by the development agent on 2027-01-01** (package SRF-TFRELEASECHECK-1) — selected from the options below; it stands
until the owner objects.

Context: `GET /api/v1/system/release-check` answers the switch and, beside it, what the last check found (R-OPS-1080). The installation has
one such switch, which has a value from the first start on.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `quader_release_check` with `enabled` alone; a destroy only forgets it; a declared switch is an error at `enabled` (chosen) | the code holds what a person decides | a plan changes only when the switch does; the same form as `quader_default_theme` | the newest version is not at hand in the code |
| (b) The versions found as computed attributes too | an output can show them | one request answers both | they change without anybody's plan, so a refresh shows a difference nobody made |
| (c) A destroy turns the check on again, the value of an installation nobody set | the code leaves no trace | | removing a line of code would start requests to the internet |

**Choice:** (a). Turning something on is an act that stands in the code, never the side effect of a removal. Who wants the versions reads the
dashboard or the API.

**Applied in the spec:** R-OPS-1080 and [What a pipeline provisions](#what-a-pipeline-provisions). Code:
[release_check.go](../../internal/tfprovider/release_check.go). Tests: `TestR_OPS_1080_TheProviderSetsTheReleaseCheck`,
`TestR_OPS_1080_TerraformTurnsTheReleaseCheck` (`tfprovider`).

## What this does not cover

Not built: the resources [What a pipeline provisions](#what-a-pipeline-provisions) marks as later; validate-only writes, which would let a
plan ask the server whether a change would be accepted; a provisioning choice declared in the values file, for a first pipeline without a
person's sign-in.

### H-2983 · The Terraform state holds the installation's configuration

Component: the state of a provisioning pipeline. Subject: whoever reads the state backend reads the configuration the pipeline
manages: projects, members, policies, mappings with their conditions, upstream URLs. No secret is in it (R-TFP-008), but the
picture of who may do what is. Live wherever the provider is used; what makes it real is a state backend readable by more people
than the configuration's screens are. Quader cannot see or protect the backend.

### H-2985 · The repository the pipeline takes the provider from runs code with its token

Component: `terraform init` from Quader's Terraform repository. Subject: whoever may deploy a provider package into that repository
can place a binary the next pipeline runs with its provisioning token. Mitigated by the committed `.terraform.lock.hcl`, which holds
the hashes of the version the team accepted, and by immutable versions in the repository; a lock file updated without review takes
whatever was published. Live for every pipeline that takes the provider from Quader.

### H-2995 · A restriction made in the screen is given back by the pipeline's next run

Component: the marker of R-TFP-013 and the pipeline's apply. Subject: an object the pipeline's code declares (a member, a role, the
visibility, a policy, a CI mapping) whose access an Owner removed or lowered in the screen. The next apply writes the code's value
again; nothing refuses it, and the pipeline's log shows it as an ordinary change. Live for members and a project's visibility since the
provider's first resources (R-TFP-005, R-TFP-006); the notice of Q-TFP-12 is built (R-TFP-013, TFP-8). What makes it real is a restriction in the screen without the matching change of the code, for example after a member's account was compromised.
What protects: the restricting act's notice (Q-TFP-12), the drift in the plan of the pipeline's log, and the audit event of the
re-grant, whose actor is the job (Q-AUTHZ-447).

### H-5183 · A secret replaced under the same version is no drift

Component: the version of Q-TFP-7780. Subject: a remote's password, sensitive header or source key that another writer replaced and
gave the code's version. The version is that writer's claim and stands in the read, so the plan shows nothing and the remote fetches
with the replacement until the code's version is raised. The screen gives no version, so a replacement there always shows. Live wherever
the provider manages such a secret; what makes it real is a holder of `repositories:write-config`, or the project's Owner, who hides a
replacement on purpose. What shows it: the audit event `repository.updated` of the change.

### H-3029 · A principal deleted and created again under its name gets back what the code grants

Component: the provider's references by name: a policy's `entries[].principal` and a mapping's `grants.groups` and
`grants.service_accounts` (R-TFP-009), a member's `principal` (R-TFP-006). Subject: a group, a service account or a user that is deleted
and created again under the same name. The server binds by principal ID, so the new principal inherits nothing (R-AUTHZ-002, Q-CI-101):
the entry, the member or the grant drops out of the read. The code names it by name, so the next plan shows it missing and the apply
writes it again for the new principal. Live since `quader_project_member` (TFP-3), for policies and mappings since TFP-5; what makes it
real is whoever may create a group or a service account of a deleted one's name (an administrator; a login provider's claims and SCIM
create groups) before the pipeline's next run. What shows it: the re-grant as an add in the plan of the pipeline's log, and its audit event,
whose actor is the job (Q-AUTHZ-447). The module `quader-project` writes its members the same way (R-TFP-011,
[Q-TFP-42](#q-tfp-42--the-module-names-principals-by-name)): a group of its `owners` deleted and created again is an Owner again after
the next apply.

### H-3034 · Whoever may create a release tag in the GitHub repository publishes a provider into the installation

Component: the job `terraform-provider` of `build.yml` and the mapping that grants it `deploy` (Q-TFP-36). Subject: anyone with write
access to `guided-traffic/quader` who pushes a `vX.Y.Z` tag and publishes a release. The job runs the workflow and scripts of the tag's
commit, so such a person decides what is uploaded, and the next pipeline that raises its lock file runs it with its provisioning token
(H-2985). The repository has no ruleset that protects its tags, so a mapping must allow unprotected refs (R-CI-011). Dormant until the
owner sets up the issuer and the mapping; live from then on. What closes it: a tag ruleset on `v*` that lets only the release job create
tags, and a `ref_protected: true` leaf in the mapping instead of `allow_unprotected_refs`. What shows it: the audit event of the
exchange and of the upload, whose actor is the job.
The owner decided on 2026-12-11 to leave it so: write access to the repository is the boundary
([decisions.md](../projektplan/decisions.md#2026-12-11--five-answers-the-model-check-llamacpps-token-the-release-tag-a-windows-job-a-modules-bytes)).
