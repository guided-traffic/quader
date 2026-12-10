# Terraform provider

Status: the core is built (TFP-3): the provider, its client, the shared rules of every resource, `quader_project`,
`quader_project_member` and the data source `quader_project`. The repository, the secrets, the policies and CI mappings, the module,
the release and the marker are not built; the spec's status line says which package brings each. Requirements:
[terraform-provider.md](../spec/terraform-provider.md).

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
  srv --> res["resources and data sources<br/>project.go, member.go, project_data.go"]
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
| [api.go](../../internal/tfprovider/api.go) | `api`, `newAPI` (TLS from `ca_file`, no redirect followed), `Do` with the retries, `Quader-Authz-Min-Epoch` and the one resend after `authz_epoch_unknown` (Q-TFP-13), `retryAfter`, `backoffFor` (Q-TFP-14) |
| [rules.go](../../internal/tfprovider/rules.go) | `newIdempotencyKey`, `setETag` and `etagOf` (private state, Q-TFP-16), `gone` (a refresh's 404), `waitJob` (a 202's job) |
| [diag.go](../../internal/tfprovider/diag.go) | `diagnose`: a problem to diagnostics; `attrs` maps a pointer of `errors[]` to an attribute path; the 401, the 403 `ci_token_restricted`, the 412 with `currentEtag`, the 409 of a value the Helm values declare |
| [project.go](../../internal/tfprovider/project.go) | `quader_project`: replace with `If-Match`, then `/visibility` with the new ETag |
| [project_data.go](../../internal/tfprovider/project_data.go) | data source `quader_project` |
| [member.go](../../internal/tfprovider/member.go), [members.go](../../internal/tfprovider/members.go) | `quader_project_member`; the member list read once per project and run, forgotten by a write |
| [gen/cfg.yaml](../../internal/tfprovider/gen/cfg.yaml) | oapi-codegen with `include-operation-ids`: only the operations the provider calls (Q-TFP-15); `make generate-check` holds `client.gen.go` |

## How to add a resource

1. Add its operations to `include-operation-ids` in [gen/cfg.yaml](../../internal/tfprovider/gen/cfg.yaml), run `go generate
   ./internal/tfprovider/gen/`.
2. Write the resource beside `project.go`: create with `newIdempotencyKey`, `setETag` after every answer that carries one, `etagOf`
   before an update, `gone` on a refresh's 404, `diagnose` with an `attrs` map of the operation's pointers; a 202 calls `waitJob`.
3. Copy the validators from the schema of `api/openapi.yaml` and hold them in
   [schema_test.go](../../internal/tfprovider/schema_test.go).
4. Register it in `Resources` of [provider.go](../../internal/tfprovider/provider.go).
5. Add its life cycle to the area `tfprovider`, one test per thing it does differently.

## Tests

| Tier | Where | Run | Measured |
|---|---|---|---|
| Unit | [rules_test.go](../../internal/tfprovider/rules_test.go) (the shared rules against a scripted `httptest` server), [schema_test.go](../../internal/tfprovider/schema_test.go) | `go test ./internal/tfprovider/` | 0.3 s |
| Architecture | [tfprovider_test.go](../../internal/archtest/tfprovider_test.go) | `go test ./internal/archtest/` | with the whole package |
| Integration, area `tfprovider` (shard b) | [test/integration/tfprovider](../../test/integration/tfprovider): the provider in process (`ProtoV6ProviderFactories`), the stack of `testenv`, a replica of role `api`, the pinned Terraform as `TF_ACC_TERRAFORM_PATH` | `make terraform`, then `test/integration/run.sh ./test/integration/tfprovider/` | 13 s for four tests |
| Nightly | the same area with OpenTofu | `make test-tfprovider-tofu` | 12 s |

The area's `proxy` in [env_test.go](../../test/integration/tfprovider/env_test.go) sits between the provider and the replica: it can
drop a connection after forwarding (a lost answer) and run a change of the "screen" before a request. It disables keep-alive: Go's
transport resends a request with an `Idempotency-Key` on a reused connection by itself, which would hide what the provider does.

The binaries: `TERRAFORM_VERSION` and `TOFU_VERSION` of [tools/versions.env](../../tools/versions.env) with a SHA-256 per platform;
`make terraform` and `make tofu` fetch and check them into `.bin/`. `make versions-check` names a `terraform` or `tofu` on `PATH` of
another version.
