# Provisioning pipelines

Choose the pipeline whose CI token administers the installation's configuration, so no person's token is stored in the CI system.

![Provisioning pipelines: a GitHub pipeline of all configuration with its environment, a disabled one of five projects, and a GitLab pipeline of two projects without an environment](../shots/ci-provisioning.light.webp)

## Choose the pipeline

**Who:** the role `admin` (`ci:write` and `roles:write`), signed in recently
**Where:** **Admin area › Identity › Provisioning pipelines**

1. **Choose a pipeline**, then the CI issuer; a disabled one is offered too, and its choice works once it is enabled.
2. **Pick from GitHub…** *(example)*: the repository, its protected branch and the environment of the deploying job. The pick needs
   the issuer's pipeline picker ([CI provider connections](ci-provider-connections.md#which-ci-issuer-searches-where)).
3. **Administers**: **All configuration**, or **Only these projects** with one project key or pattern per line (`web`, `team-*`
   *(example)*).
4. **Choose**.

**More settings** holds the choice's name, the repositories its token also reads (the installation's Terraform repositories filled
in), the token's maximum lifetime (900 seconds in the field) and a description.

A choice is pinned as a mapping that publishes: the repository's immutable ID and a protected branch; a fork's pipeline never gets it.
Without an environment it saves with a warning, since every job of the branch could provision. The list reads itself again and shows
each choice's last exchange.

## The job's exchange

The job exchanges its ID token as every CI job does ([CI jobs](../use/ci-jobs.md#the-exchange)) and adds the scope item `admin`:

```sh
--data-urlencode 'scope=admin read'   # example: admin, and read for what the choice also reads
```

| Scope | Answer |
|---|---|
| With `admin`, a choice matches | A token that administers what the choice names |
| With `admin`, no choice matches | Refused, `invalid_scope` (`scope_not_granted`) |
| Without `admin` | The job's other mappings only; the choice gives nothing |

The job ends by revoking its token (`DELETE /api/v1/tokens/current`). Quader's [Terraform provider](terraform-provider.md) takes the
token from `QUADER_TOKEN` or `TF_TOKEN_<host>` and the address from `QUADER_ENDPOINT`.

## The pipeline's job

Open a choice's row with its chevron: the job for its CI system, ready to paste, with **Copy** and **Download**.

| CI system | File |
|---|---|
| GitLab | `.gitlab-ci.yml` |
| GitHub | `.github/workflows/provision.yml` |
| Bitbucket | `bitbucket-pipelines.yml` |

```mermaid
flowchart LR
  accTitle: The job of a provisioning pipeline
  accDescr: The job exchanges its ID token with the scope admin read and the choice's lifetime, exports the Quader token, the endpoint and the registry token, runs terraform init, plan and apply, and revokes the token.
  A[ID token] --> B[exchange<br/>scope admin read, the choice's ttl]
  B --> C[QUADER_TOKEN<br/>QUADER_ENDPOINT<br/>TF_TOKEN_host]
  C --> D[terraform init, plan, apply]
  D --> E[DELETE /api/v1/tokens/current]
```

1. Put the job into the file of the repository that holds the Terraform files.
2. Copy the `backend "s3"` block from the job's comment into `backend.tf`, with your state bucket and object store in place of
   `<state-bucket>` and `<object-store-url>`.
3. Store the bucket's keys as `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`: masked CI/CD variables in GitLab, secrets in GitHub,
   secured repository variables in Bitbucket.

The job holds no secret. It runs on the choice's branch, and where the choice pins an environment, in that environment. The state
lock is the bucket's own (`use_lockfile = true`). Not verified: that Bitbucket starts the step's script in the image
`hashicorp/terraform`, whose entrypoint is `terraform`; if it does not, use an image with a shell entrypoint that has Terraform.

## A project in one block

The module `quader-project`, published with the provider to the installation's Terraform repository, creates a project, its members
and per format a local, a remote and a virtual repository, and with `publisher` the CI mapping that lets that pipeline deploy:

```hcl
module "web" {
  source  = "quader.example.com/platform/quader-project/quader" # example
  version = "~> 0.250"                                          # example

  key        = "web"
  owners     = ["group:web-leads"]
  developers = ["group:web"]
  formats    = ["npm", "oci"]
  publisher  = { issuer = "gitlab-com", repository_id = "4711", branch = "main" } # optional
}
```

Its output `repositories` holds each format's repository keys and client address. A mapping it creates that is disabled on the screen
stays disabled through the next apply.

## Several repositories in one request

Five operations of the [Management API](../reference/api.md#repositories) act on many repositories of one project, each entry as
its single call with the same permission and audit event. At most `repositories.batch_limit` entries (100 by default)
in a body of at most `api.max_configuration_body_bytes` (4 MiB by default); past the latter the answer is `413`, and fewer entries help.

| Operation | Outcome |
|---|---|
| `POST …/repositories/batch-create` | All or nothing; a virtual repository may name members of the same batch. A refusal points into every refused entry (`/repositories/2/format`). When none is refused, all entries' questions to remotes about names they serve too are asked at once; a remote the batch creates is not asked, so create it first to have its names compared |
| `POST …/repositories/batch-update` | All or nothing; each entry carries `ifMatch`: the `config_version` you read, or `*` |
| `POST …/repositories/batch-get` | Each repository you may see, its `config_version`, and the rest under `missing` |
| `POST …/repositories/batch-delete` | Each key on its own: a deletion job, gone at once (virtual), or the reason it was refused. Final, as a single delete |
| `POST …/repositories/quick-setup` | A local, a remote and a virtual repository over both, of one format, all or nothing. Every part is optional: `{"format":"npm"}` creates `npm-local`, `npm-remote` of npmjs.com and `npm-virtual`. A refusal points into its part (`/remote/remote/url`) |

A `batch-update` or `batch-delete` answers `503 unavailable` with `Retry-After` when its repositories kept being created, deleted or
listed by virtual repositories while it locked them. Nothing was stored: send it again.

## What the token may do

| | With **All configuration** | With **Only these projects** |
|---|---|---|
| Creates and changes | Projects, repositories, members, groups, service accounts, policies, CI mappings, limits, endpoints, webhooks, settings | The same inside the projects it names; creates only a project whose key matches |
| Never | Reads or writes artifacts beyond what it also reads, issues a token or a link, creates or changes a person's account or its logins, binds a role, writes a CI issuer or a provisioning choice, changes the security settings, reads the audit, runs maintenance | The same, and nothing outside its projects |

Every audit event the token causes names the job: the issuer, the repository, the ref, the environment, the pipeline and job IDs.

## Remove a choice

**Remove** asks first. The choice's tokens end at once, also the token of a job that runs now, and its next exchange with `admin` is
refused. To change a choice, remove it and choose again.

## A pipeline for one project

**Who:** an Owner of the project, signed in recently
**Where:** the project's **CI identity** page, **Pipelines that administer the project**

An Owner of a project chooses a pipeline that administers that project alone, on an issuer available to projects.

1. **Choose a pipeline**, the CI issuer, then **Pick from GitHub…** *(example)* as above.
2. **Choose**. **More settings** holds the name, the project's Terraform repositories it also reads, the lifetime and a description.

| | A project's pipeline |
|---|---|
| Acts as | The role Owner of the user who chose it, in this project |
| Changes | Members, policies, repositories, CI mappings and service accounts of the project |
| Never | Another project, the project's own pipelines, an administrator's setting (storage quota, limit maximum, visibility, deletion), anything of the installation |
| Ends | When that user is no longer an Owner, is disabled or is deleted: the list says **No longer an Owner**, and the next exchange with `admin` is refused |

The job and its exchange are the same as above; the snippet comes from the row's chevron. **Remove** ends the choice's tokens; what
the pipeline changed in the project stays, Owners it added included.
