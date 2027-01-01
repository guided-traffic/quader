# Terraform provider

Status: built (TFP-3 to TFP-8): the provider, its client and the shared rules of every resource; `quader_project`,
`quader_project_member`, `quader_repository` with its generated format blocks and write-only password, `quader_project_policy`,
`quader_project_ci_mapping`, `quader_ci_mapping`, `quader_default_theme` and `quader_release_check`; the data sources
`quader_project`, `quader_repository`, `quader_repository_defaults`, `quader_ci_issuer`, `quader_ci_pick` and `quader_format`; the
release and the generated documentation (below); the module `quader-project` with its release archive and the provisioning snippet; and the marker of what a pipeline writes
(below). Requirements: [terraform-provider.md](../spec/terraform-provider.md).

## What to have in your head first

- **A client, never the server.** The provider talks to the management API only. `TestR_TFP_001_TheServerDoesNotLinkTheProvider`
  ([tfprovider.go](../../internal/archtest/tfprovider.go)) lets `internal/tfprovider/...` and `cmd/terraform-provider-quader` import
  their own tree and `internal/buildinfo`, and fails when `cmd/quader` reaches a provider package.
- **One door.** Every request passes `api.Do` in [api.go](../../internal/tfprovider/api.go): the token, the `User-Agent`, the epoch,
  the retries. A header every request carries is added there, nowhere else.
- **No server call at plan time.** Validators run on the plan; the server is asked at configure (its version), read, create, update,
  delete and import.

```mermaid
flowchart LR
  tf["terraform / tofu"] -->|"protocol 6"| srv["providerserver<br/>cmd/terraform-provider-quader"]
  srv --> res["resources and data sources<br/>project.go, member.go, repository.go, …"]
  res --> gen["generated client<br/>gen/client.gen.go"]
  gen --> do["api.Do<br/>token, epoch, retries"]
  do --> q["Quader management API"]
  res --> dg["diagnose<br/>problem to diagnostics"]
  res --> ps["private state<br/>the ETag"]
```

## Files

| File | Responsibility |
|---|---|
| [cmd/terraform-provider-quader/main.go](../../cmd/terraform-provider-quader/main.go) | `providerserver.Serve`; `-address` (default `terraform.local/quader/quader`, the release names the real one), `-debug` |
| [provider.go](../../internal/tfprovider/provider.go) | `New(version)`, the provider block, configure: the endpoint's scheme (Q-TFP-17), the token, the defaults, the version warning; `configured` hands the `*api` to a resource |
| [token.go](../../internal/tfprovider/token.go) | `resolveToken`: `token`, `QUADER_TOKEN`, `TF_TOKEN_<host>`; `tokenVariable` |
| [api.go](../../internal/tfprovider/api.go) | `api`, `newAPI` (TLS from `ca_file`, no redirect followed), `Do` with the retries, `Quader-Authz-Min-Epoch` and the one resend after `authz_epoch_unknown` (Q-TFP-13), `resent` (the answer is one to a repeated request), `retryAfter`, `backoffFor` (Q-TFP-14); `prepare` sets `Quader-Managed-By: terraform` on every request (R-TFP-013) |
| [rules.go](../../internal/tfprovider/rules.go) | `newIdempotencyKey`, `setETag` and `etagOf` (private state, Q-TFP-16), `gone` (a refresh's 404), `waitJob` (a 202's job) |
| [diag.go](../../internal/tfprovider/diag.go) | `diagnose`: a problem to diagnostics; `attrs` maps a pointer of `errors[]` to an attribute path; the 401, the 403 `ci_token_restricted`, the 412 with `currentEtag`, the 409 of a value the Helm values declare; `answer.own`: a 412 that may answer the provider's own repeat (Q-TFP-7810) |
| [marker.go](../../internal/tfprovider/marker.go) | `managed_by_pipeline` of every resource whose object the server marks, so of all but `quader_release_check` (Q-TFP-7800): `marks` (the answer's header), `planMarker`, `writesMarker`, `markedAfter` |
| [project.go](../../internal/tfprovider/project.go) | `quader_project`: replace with `If-Match`, then `/visibility` with the new ETag |
| [project_data.go](../../internal/tfprovider/project_data.go) | data source `quader_project` |
| [member.go](../../internal/tfprovider/member.go), [members.go](../../internal/tfprovider/members.go) | `quader_project_member`; the member list read once per project and run, every page of it, forgotten by a write |
| [repository.go](../../internal/tfprovider/repository.go) | `quader_repository`: the schema from the table, `validateBlocks` (another class's or format's block refused at plan), `ModifyPlan` (a secret's `_set`), create, merge-patch update, delete with its job in `timeouts.delete`, import `<project>/<key>` |
| [repository_secret.go](../../internal/tfprovider/repository_secret.go) | when an update sends a write-only value (R-TFP-008): `secretWrite.send`, `credentialDestinations`; of the headers `namedToSend` and `plannedSealed`; the version stored beside a value, `plannedVersion`, `storedVersion`, `validateVersion` (Q-TFP-7780) |
| [repository_data.go](../../internal/tfprovider/repository_data.go) | data sources `quader_repository` and `quader_repository_defaults` |
| [policy.go](../../internal/tfprovider/policy.go) | `quader_project_policy`: create, merge patch of the description, the resource set and the entries, import `<project>/<name>`; `expandActions`, the server's presets; `mapping_entries`, the `read` entries the saves of CI mappings wrote, which `mappingsKept` keeps in a write (Q-TFP-17370) |
| [ci_mapping.go](../../internal/tfprovider/ci_mapping.go) | `quader_project_ci_mapping` and `quader_ci_mapping`, one type with `project` set or not: `mappingSchema`, the five operations of either tier, replace with `If-Match`, import `<project>/<issuer>/<name>` or `<issuer>/<name>`; `matchForm`, `conditionValidator` |
| [theme.go](../../internal/tfprovider/theme.go) | `quader_default_theme`, the installation's theme (api-and-ui.md R-UI-294): `PUT`, then `GET /api/v1/system/theme`; the import ID `default_theme`; a destroy only forgets it; a theme the Helm values declare answers the values' 409 |
| [release_check.go](../../internal/tfprovider/release_check.go) | `quader_release_check`, the daily look for a newer version (operations-and-observability.md R-OPS-1080): `PUT`, then `GET /api/v1/system/release-check`; the import ID `release_check`; a destroy only forgets it; the values' 409 is an error at `enabled` (`wholeValue` of [diag.go](../../internal/tfprovider/diag.go)); what the check found is no attribute (Q-TFP-30630) |
| [ci_issuer_data.go](../../internal/tfprovider/ci_issuer_data.go) | data source `quader_ci_issuer` |
| [ci_pick_data.go](../../internal/tfprovider/ci_pick_data.go) | data source `quader_ci_pick`: `conditions:from-pick` of the project's route with `project`, else the system's; `match` in the server's form |
| [format_data.go](../../internal/tfprovider/format_data.go) | data source `quader_format`: one format of `GET /api/v1/formats` (public, Q-AUTHZ-450) |
| [terraform/modules/quader-project](../../terraform/modules/quader-project/README.md) | the module (R-TFP-011): `main.tf`, `variables.tf`, `outputs.tf`, `versions.tf` with the development address |
| [hack/release/terraform-module.sh](../../hack/release/terraform-module.sh) | the module's release archive: the published address and the release's lower bound written into `versions.tf`, a `.tar.gz` of the same bytes for the same commit (`make terraform-module-archive`) |
| [values.go](../../internal/tfprovider/values.go) | the lists and sets of a policy or a mapping (none reads as null where the code left it out) and the plan modifiers that keep the state's value when the code's is the same in the server's form |
| [fields.go](../../internal/tfprovider/fields.go), [fields_schema.go](../../internal/tfprovider/fields_schema.go), [fields_map.go](../../internal/tfprovider/fields_map.go) | the descriptor `field`; the schema and validators of a table; document to values (`valuesOf`), values to document (`documentOf`), the merge patch (`patchOf`), a problem's pointer to the attribute (`pathOf`), the server's normal forms (`normalForms`) |
| [fields_named.go](../../internal/tfprovider/fields_named.go) | a list of named values (`remote.headers`): a read split into the plain list, the references and the stored names (`namedValues`), and the list a write sends (`namedDocument`) |
| [blockgen/main.go](../../internal/tfprovider/blockgen/main.go), [repository_fields.gen.go](../../internal/tfprovider/repository_fields.gen.go) | the generator of the repository's members and its output (below) |
| [gen/cfg.yaml](../../internal/tfprovider/gen/cfg.yaml) | oapi-codegen with `include-operation-ids`: only the operations the provider calls (Q-TFP-15); `make generate-check` holds `client.gen.go` |
| [internal/tools/tfdocs](../../internal/tools/tfdocs/main.go) | the documentation's generator (below): the schema in process, `convert.go` into Terraform's JSON form, then the pinned `tfplugindocs` |
| [terraform/provider/examples](../../terraform/provider/examples/provider/provider.tf), [templates/index.md.tmpl](../../terraform/provider/templates/index.md.tmpl) | one example per resource and data source, an `import.sh` per resource; the index page with the sign-in and the known gaps |
| [terraform/provider/docs](../../terraform/provider/docs/index.md) | generated, committed; `make generate-check` fails when it differs |
| [hack/release/terraform-provider.sh](../../hack/release/terraform-provider.sh), [hack/release/tfpack](../../hack/release/tfpack/main.go) | the release files of a tag (below) |
| [hack/release/terraform-provider-publish.sh](../../hack/release/terraform-provider-publish.sh) | the upload into the owner's installation, signed in with the job's ID token |

## The repository's members are generated

`quader_repository` is one resource for every format and class (Q-TFP-5). Its members are no hand-written code: `go generate
./internal/tfprovider/` runs `blockgen`, which reads `Repository` of `api/openapi.yaml` and writes them as one table, `[]field`
(Q-TFP-22). The resource and both data sources build their schema and their mapping from that table; `make generate-check` fails when
the committed table is not the document's.

```mermaid
flowchart LR
  doc["api/openapi.yaml<br/>Repository and its schemas"] -->|"go generate: blockgen"| tab["repository_fields.gen.go<br/>[]field"]
  tab --> sch["fields_schema.go<br/>schema, validators"]
  tab --> map["fields_map.go<br/>document and values, patch, pointer"]
  sch --> res["repository.go, repository_data.go"]
  map --> res
```

| In the document | In the provider |
|---|---|
| `key`, `class`, `format`, `project` | the resource's own attributes, each forcing a new resource |
| a `readOnly` member or schema | nothing: an answer, not a setting |
| a member with `x-quader-create-only` (`remote.delivery.allowSections`) | nothing: no answer holds it and no update takes it; its rules are resources of their own |
| a member named by a value of `class` | that class's block, refused at plan on another class |
| a member whose schema is `<Member>Settings` | that format's block, refused at plan on another format |
| string, boolean, integer, array of strings | an attribute with the schema's enum, pattern, length, bounds, count and uniqueness as validators |
| object with properties | a nested attribute; every member optional and computed (Q-TFP-23) |
| a member that may be `null` and whose `default` is `null` | optional, not computed: left out it plans `null`, and the patch clears it (Q-TFP-7790) |
| an integer that may be `null` and states no `default` (two limits of a remote) | optional and computed; `0` stands for the API's `null` (`zeroIsNull`, Q-TFP-27900); the generator fails until `zeroSentences` says what the `0` means |
| array of objects | a list of nested attributes whose members are neither computed nor kept from the state (Q-TFP-24) |
| a `oneOf` with `RepositorySecretField` | `<member>_secret_ref`, `<member>_set` in the block; `<path>_wo`, `<path>_wo_version` at the top level (Q-TFP-21) |
| an array of objects of a required `name`, a value that is a string or a `RepositorySecretField`, and a boolean that makes it secret | `<member>` (the plain elements), `<member>_secret_ref` and `<member>_set` by name in the block; the map `<path>_wo` and `<path>_wo_version` at the top level (`remote.headers`, Q-TFP-44) |
| an array of a string or an object with a required `name` | a list of names (`bastions`) |
| an object without properties, or another array of objects with a secret | nothing: named in the generated file's header (none today) |

A new format's block costs nothing by hand: the format adds its member `<format>` with `<Format>Settings` to `Repository` (which
`TestR_ARCH_008_EveryFormatsSettingsSchemaHasItsOpenAPIMember` asks of it anyway), `go generate ./internal/tfprovider/` writes the
block, and one row in `blockRows` of [repository_test.go](../../internal/tfprovider/repository_test.go) proves its mapping both ways. Two
hand-kept lists stay: `normalForms` in [fields_map.go](../../internal/tfprovider/fields_map.go) for a member the server stores in a normal
form, and `credentialDestinations` in [repository_secret.go](../../internal/tfprovider/repository_secret.go) for a member whose change makes
the server refuse to keep a stored secret.

## Policies and CI mappings: what grants is the code's

`quader_repository` keeps the server's value of what the code leaves out. A policy and a CI mapping do not for what they grant
(Q-TFP-25): their selectors, patterns, entries, condition and grants are optional and not computed, so a grant removed from the code is
removed on the server; only `description`, `enabled` and `labels` are computed. The one entry of a policy that is not the code's is the
`read` a mapping's save wrote (`mapping_entries`, Q-TFP-17370). What the server writes back in its own form is compared
in that form (Q-TFP-26):

```mermaid
flowchart LR
  cfg["configuration<br/>match = jsonencode(...)"] -->|"plan: same in the server's form?"| pm["sameStringInForm<br/>sameSetInForm"]
  pm -->|"yes: the state's value"| noop["no change planned"]
  pm -->|"no"| put["replace / merge patch"]
  put --> ans["answer in the server's form"]
  ans -->|"read: same form as the plan?"| st["state keeps the code's spelling"]
```

| Form | Function | Held by |
|---|---|---|
| a condition: sorted keys, no whitespace, no `"ignoreCase": false` | `matchForm` | `TestR_TFP_009_MatchIsComparedNormalized`, against `internal/ci/claims` |
| a policy entry: presets expanded | `expandActions`, `entriesForm` | `TestR_TFP_009_APolicysEntriesAreComparedExpanded`, against `internal/authz` |
| an inline grant's `ownership`, a triggering user's `if_unknown`: the resolved default reads as left out | `inlineState`, `triggeringUserState` | `TestR_TFP_009_AnInlineGrantsDefaultsReadAsLeftOut` |

A server change that writes another member in its own form adds it to these functions and a row to their test.
## The marker of what a pipeline writes

The provider sends the header; the server decides, stores and says in the same header of its answer that the caller's writes mark
(R-TFP-013, [ADR-348](../decisions.md#adr-348--what-a-provisioning-pipeline-writes-is-marked-in-one-table-by-the-edges-decision-and-the-services-transactions)).

```mermaid
flowchart LR
  p["provider: api.prepare<br/>Quader-Managed-By: terraform"] --> e["edge: markingWriter<br/>header + provisioning token?"]
  e -->|"yes: managed.WithWriter"| s["service write<br/>managed.MarkTx in its transaction"]
  e -->|"no"| s2["service write<br/>marks nothing"]
  s --> t[("managed_marker")]
  t --> r["API answers: managedBy<br/>managed_api.go"]
  r --> ui["UI: quader-managed-by-note,<br/>the confirmations"]
  r --> pm["provider: planMarker<br/>no marker and the token marks?"]
  pm -->|"yes: the update writes<br/>the object as it is"| p
```

A read answers the header too, so a refresh keeps in private state whether the token marks. After a `412`, each resource's
`tookEffect` or `asPlanned` compares a fresh read with the plan (Q-TFP-7810); a new resource needs both.

| Where | What |
|---|---|
| [internal/managed](../../internal/managed/managed.go) | `Header`, `WriterOf` (who marks, Q-TFP-29), `WithWriter`/`WriterFrom`, `MarkTx` per kind, `Reader` (`Of`, `One`, `Members`), `OneTx` for a create's answer |
| [authorize.go](../../internal/api/v1/authorize.go) | `markingWriter`: the header and `provisioningOf` of the principal; the answer's header |
| [managed_api.go](../../internal/api/v1/managed_api.go) | `markerOf` (a read), `markerInTx` (a create's answer), `markerAfterWrite` (an update's answer, logged and left out on a failed read) |
| [00231_managed_marker.sql](../../internal/meta/postgres/migrations/00231_managed_marker.sql), [00394_managed_marker_theme.sql](../../internal/meta/postgres/migrations/00394_managed_marker_theme.sql), [managed.sql](../../internal/meta/postgres/queries/managed.sql) | the table, a cascading key per kind and from the writer's principal (Q-TFP-30); the upserts and the reads |
| `MarkTx` calls | `project.CreateIn`, `Replace`, `SetVisibility` ([crud.go](../../internal/project/crud.go), [visibility.go](../../internal/project/visibility.go)), `putMember` ([members.go](../../internal/project/members.go)), `createTx`/`updateTx` ([repository/service.go](../../internal/repository/service.go)), the policy store's `CreateIn`/`Update` ([authz/store.go](../../internal/authz/store.go)), `createTx`/`replaceTx` ([ci/mappings_write.go](../../internal/ci/mappings_write.go)), `SetTheme` ([sysstate/theme.go](../../internal/sysstate/theme.go)) |
| [managed-by.ts](../../web/src/app/shared/managed-by.ts), [managed-by-note.ts](../../web/src/app/shared/ui/managed-by-note.ts) | which acts restrict, the confirmation's sentence, the notice |

A resource of a new kind adds a column with its cascading key, a unique index, an upsert and a `MarkTx` call in its service's write;
its read answers `managedBy` through `markerOf`.

## The module

```mermaid
flowchart LR
  vars["key, members, formats, publisher"] --> p["quader_project"]
  p --> m["quader_project_member<br/>for_each principal"]
  f["data quader_format<br/>classes, address"] --> r["quader_repository<br/>f-local, f-remote, f"]
  d["data quader_repository_defaults<br/>default preset"] --> r
  pick["data quader_ci_pick<br/>the server's condition"] --> cm["quader_project_ci_mapping<br/>publish"]
  r --> out["outputs: keys, address"]
```

The module asks the server for what is the server's rule (Q-TFP-41): the pick's condition, a format's classes and address, the default
preset. A data source that names `quader_project.this.id` is read at apply on a first run, since the ID is unknown at plan. The
mapping's `enabled` is not set (Q-TFP-43). `versions.tf` names `terraform.local/quader/quader`, the default `-address` of
`cmd/terraform-provider-quader`; the release archive writes the published one (Q-TFP-40):

```sh
make terraform-module-archive VERSION=0.250.0 PROVIDER_SOURCE=quader.example.com/platform/quader   # example
curl -fsS -T .out/terraform-module/quader-project-0.250.0.tar.gz -H "Authorization: Bearer $QUADER_TOKEN" \
  "<repository URL>upload/modules/<namespace>/quader-project/quader/0.250.0"                  # example
```

On a release tag `VERSION` is the tag's; without one it is `dev`, which the script refuses.

## How to add a resource

1. Add its operations to `include-operation-ids` in [gen/cfg.yaml](../../internal/tfprovider/gen/cfg.yaml), run `go generate
   ./internal/tfprovider/gen/`.
2. Write the resource beside `project.go`: create with `newIdempotencyKey`, `setETag` after every answer that carries one, `etagOf`
   before an update, `gone` on a refresh's 404, `diagnose` with an `attrs` map of the operation's pointers; a 202 calls `waitJob`.
3. Copy the validators from the schema of `api/openapi.yaml` and hold them in
   [schema_test.go](../../internal/tfprovider/schema_test.go). A member the server writes back in its own form gets a form function
   and a plan modifier of [values.go](../../internal/tfprovider/values.go).
4. Register it in `Resources` of [provider.go](../../internal/tfprovider/provider.go).
5. Add its life cycle to the area `tfprovider`, one test per thing it does differently.

## The documentation is generated

`go generate ./internal/tools/tfdocs/` (part of `make generate`) writes `terraform/provider/docs/` in the registry's layout. It needs
no Terraform binary and no network (Q-TFP-37): the schema is read from `tfprovider.New` in process and written in the form of
`terraform providers schema -json`, which `tfplugindocs generate --providers-schema` takes instead of building the provider.

```mermaid
flowchart LR
  p["tfprovider.New<br/>GetProviderSchema"] -->|"convert.go"| j["schema.json<br/>Terraform's form"]
  ex["examples/<br/>*.tf, import.sh"] --> d
  t["templates/index.md.tmpl"] --> d
  j --> d["tfplugindocs generate"]
  d --> out["terraform/provider/docs/<br/>index, resources, data-sources"]
```

A description changes in the schema, an example in `examples/`, the index page's text in the template; then `make generate`. A new
resource adds `examples/resources/<name>/resource.tf` and `import.sh`, a data source `examples/data-sources/<name>/data-source.tf`.

## The release

The job `terraform-provider` of [build.yml](../../.github/workflows/build.yml) runs on every published release, beside the image and the
charts, and holds nothing back.

```mermaid
flowchart LR
  tag["release vX.Y.Z<br/>published"] --> b["terraform-provider.sh<br/>5 platforms, -trimpath"]
  b --> pk["tfpack<br/>zips, manifest, SHA256SUMS"]
  pk --> gh["GitHub release<br/>assets"]
  pk --> pub["terraform-provider-publish.sh"]
  pub -->|"ID token, audience = QUADER_URL"| x["installation<br/>/api/v1/auth/oidc/token"]
  x -->|"CI token: deploy on one repository"| up["PUT .../upload/providers/quader/quader/X.Y.Z"]
  up --> sig["installation signs<br/>SHA256SUMS with the repository's key"]
  up --> rv["DELETE /api/v1/tokens/current"]
```

- **Reproducible.** `CGO_ENABLED=0`, `-trimpath -buildvcs=false`, the commit's date in `buildinfo` and the commit's time
  (`SOURCE_DATE_EPOCH`) on every zip entry: two runs give the same `SHA256SUMS`, so the upload of a job run again answers `200`.
- **Unsigned** (Q-TFP-35). The installation renders and signs its own `SHA256SUMS`; the release's is kept as the publisher's.
- **No stored credential** (Q-TFP-36). Without the repository variables `QUADER_URL` and `QUADER_TERRAFORM_REPOSITORY` the step writes a
  notice and publishes nothing; what the installation needs is in [releasing.md](releasing.md#secrets-and-settings).

Locally, with the real build: `hack/release/terraform-provider.sh v0.250.0 /tmp/tfp` (about 35 s warm, 7 to 8 MB a zip). A subset of
platforms is named after the directory; `QUADER_PROVIDER_STAND_IN=<file>` copies a file instead of building, which the tests use.

## Tests

| Tier | Where | Run | Measured |
|---|---|---|---|
| Unit | [rules_test.go](../../internal/tfprovider/rules_test.go) (the shared rules against a scripted `httptest` server, the header on every request), [schema_test.go](../../internal/tfprovider/schema_test.go), [repository_test.go](../../internal/tfprovider/repository_test.go) (a row per block, the write-only rules of the password and the headers, the refusal at plan, the destroy's job), [ci_mapping_test.go](../../internal/tfprovider/ci_mapping_test.go) (the server's forms, the import IDs, the tiers' grants), [drift_test.go](../../internal/tfprovider/drift_test.go) (a replaced secret, a cleared member, a lost answer, an unmarked object, through the provider's protocol of [protocol_test.go](../../internal/tfprovider/protocol_test.go), without a Terraform) | `go test ./internal/tfprovider/` | 1.3 s |
| Unit, the release | [release_files_test.go](../../internal/formats/terraform/release_files_test.go): both scripts with a stand-in executable against a TLS stand-in of GitHub and the installation whose upload the format's handler answers | `go test -run TestR_TFP_002 ./internal/formats/terraform/` (needs `bash`, `curl`, `jq`) | 0.6 s and 0.2 s |
| Unit, the documentation | [convert_test.go](../../internal/tools/tfdocs/convert_test.go) (Terraform's JSON form); `make generate-check` (the pages) | `go test ./internal/tools/tfdocs/` | 0.01 s; the generate about 1 s |
| Architecture | [tfprovider_test.go](../../internal/archtest/tfprovider_test.go) | `go test ./internal/archtest/` | with the whole package |
| Integration, area `tfprovider` | [test/integration/tfprovider](../../test/integration/tfprovider): the provider in process (`ProtoV6ProviderFactories`), the stack of `testenv`, a replica of role `api` (and one of role `worker` for the repository tests, whose destroy waits for its job), the pinned Terraform as `TF_ACC_TERRAFORM_PATH` | `make terraform`, then `test/integration/run.sh ./test/integration/tfprovider/` | 51.5 s for the ten tests, 9.9 s and 12.0 s the two repository tests; measured under the load of the shared machine, 2026-12-16 |
| Integration, the module | [module_test.go](../../test/integration/tfprovider/module_test.go): `TestR_TFP_011_…` runs the pinned CLI itself (`init`, `apply`, `plan -detailed-exitcode`, `destroy`) with the provider served in process and attached by `TF_REATTACH_PROVIDERS`; terraform-plugin-testing runs `init` before a step's configuration names a module, and its state checks refuse child modules and `for_each` instances | as the area | 4.1 s, measured under load, 2026-12-16 |
| Unit, the snippet | `TestR_TFP_012_TheProvisioningSnippetOfEachKind` in [mappings_snippet_test.go](../../internal/ci/mappings_snippet_test.go) | `go test ./internal/ci/` | under 0.1 s |
| Integration, area `projects` | [managed_test.go](../../test/integration/projects/managed_test.go): the marker of R-TFP-013 with the real exchange's tokens | `test/integration/run.sh ./test/integration/projects/` | 6.8 s for the two tests |
| Nightly | the same area with OpenTofu | `make test-tfprovider-tofu` | 71 s for the ten tests, measured under load (load average about 50), 2026-12-16 |

The area's `proxy` in [env_test.go](../../test/integration/tfprovider/env_test.go) sits between the provider and the replica: it can
drop a connection after forwarding (a lost answer) and run a change of the "screen" before a request. It disables keep-alive: Go's
transport resends a request with an `Idempotency-Key` on a reused connection by itself, which would hide what the provider does.
A CI token comes from `testenv.Pipeline` ([provisioning.go](../../test/integration/testenv/provisioning.go)): the issuer double of
`test/oidcstub`, an issuer, a provisioning choice of its default job and the exchange with `scope=admin`; the stack needs
`testenv.PipelineEgress` in its environment.

The binaries: `TERRAFORM_VERSION` and `TOFU_VERSION` of [tools/versions.env](../../tools/versions.env) with a SHA-256 per platform;
`make terraform` and `make tofu` fetch and check them into `.bin/`. `make versions-check` names a `terraform` or `tofu` on `PATH` of
another version.
