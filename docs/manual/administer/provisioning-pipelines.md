# Provisioning pipelines

Choose the pipeline whose CI token administers the installation's configuration, so no person's token is stored in the CI system.

![Provisioning pipelines: a GitHub pipeline of all configuration with its environment, a disabled one of five projects, and a GitLab pipeline of two projects without an environment](../shots/ci-provisioning.light.png)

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

## What the token may do

| | With **All configuration** | With **Only these projects** |
|---|---|---|
| Creates and changes | Projects, repositories, members, groups, service accounts, policies, CI mappings, limits, endpoints, webhooks, settings | The same inside the projects it names; creates only a project whose key matches |
| Never | Reads or writes artifacts beyond what it also reads, issues a token or a link, binds a role, writes a CI issuer or a provisioning choice, changes the security settings, reads the audit, runs maintenance | The same, and nothing outside its projects |

Every audit event the token causes names the job: the issuer, the repository, the ref, the environment, the pipeline and job IDs.

## Remove a choice

**Remove** asks first. The choice's tokens end at once, also the token of a job that runs now, and its next exchange with `admin` is
refused. To change a choice, remove it and choose again.
