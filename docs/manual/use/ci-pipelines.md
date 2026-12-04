# CI pipelines

Give a pipeline rights in Quader: a mapping names the jobs by their ID token's claims and grants them repositories and actions.

![The card Condition of a project's mapping: its Builder with all of these, one leaf per claim, such as project_id equals 4711](../shots/ci-mapping-editor.light.png)

## How it works

```mermaid
sequenceDiagram
  accTitle: The token exchange of a CI job
  accDescr: The job gets an ID token from its CI system addressed to Quader, posts it to Quader's token exchange, and gets a CI token that lives minutes; Quader decides its grants from the mappings that match the job. The job installs and publishes with it and revokes it as its last step.
  participant G as CI system
  participant J as CI job
  participant Q as Quader
  G->>J: ID token (aud = Quader's URL)
  J->>Q: POST /api/v1/auth/oidc/token
  Q->>Q: verify, match the mappings
  Q-->>J: qdr_cit_… token, 15 minutes
  J->>Q: npm install, npm publish, dotnet nuget push
  J->>Q: DELETE /api/v1/tokens/current
```

Quader grants the token from verified facts about the job: its repository, its branch, whether the CI system calls that branch
protected, how the run started. No secret is stored in the CI system. The job's side, per CI system, is in [CI jobs](ci-jobs.md).

## Before you start

| You need | From |
|---|---|
| The CI system offered to your project: **CI identity › Issuers you can use** | An administrator ([CI systems](../administer/ci-systems.md)) |
| The repository's ID at the CI system, the branches that publish, the Quader repositories | Your CI system |
| Owner of the Quader project, or `ci:write` | [Projects](../administer/projects.md) |

## How mappings are evaluated

- Mappings sit in tiers: `system`, [every job](#let-every-job-of-an-instance-read) and one per project.
  Within a tier the lowest `priority` whose condition holds is the match; the matches of all tiers add up. No match anywhere refuses
  the exchange.
- Because the first match decides, a mapping lists everything its jobs need, reading included: narrow rules at low numbers, broad
  ones at high numbers.
- A mapping grants by **inline grants**, frozen into the token, and by **policies** that name it and, in the `system` tier, **groups**,
  both read at use. Saving a mapping adds its entry to each listed policy with `read`; widen it there to let the mapping write,
  within the rules below (`409 mappings_widened`).
- A project's mapping names its project's repositories by bare key (`@any` is all of them), its project's policies, no groups.

**Conditions** combine `all`, `any` and `not` over leaves with `equals`, `in`, `glob`, `regex` or `present`. A leaf names a claim
(`"claim"`) or a path into a nested claim (`"path"`). IDs and booleans compare as strings. Prefer ID claims to names and to `sub`:
an ID never changes, a name can be taken by another repository.

| Saving refuses | When |
|---|---|
| `unprotected_write` | A grant writes and the condition lacks the protection claim `equals true`, unless the mapping allows unprotected refs |
| `unconfirmed_write_unpinned` | A grant writes on a CI system without a protection claim, and the pins below are missing |
| `unpinned_write` | On a private issuer, an unpinned mapping writes through a policy, a group, or a grant without `ownership: bind_project` |
| `pin_required`, `catch_all_condition`, `empty_grant` | A public issuer's mapping without a pin; a condition without a leaf; nothing granted |
| `issuer_not_available`, `action_not_allowed` | The CI system is not offered to projects; `manage` in a grant |

## What a mapping pins

The condition builder suggests each CI system's claims. These are the ones a pin and a write rule read:

| CI system | Repository | Group, organization | Branch | Protected |
|---|---|---|---|---|
| GitLab | `project_id` | `namespace_id` | `ref` (`main`) | `ref_protected` |
| GitHub Actions | `repository_id` | `repository_owner_id`, `enterprise_id` | `ref` (`refs/heads/main`) | `ref_protected` |
| Bitbucket Pipelines | `repositoryUuid` | `workspaceUuid` | `branchName` | — |
| Forgejo, Codeberg | `repository_id` | `repository_owner_id` | `ref` (`refs/heads/main`) | `ref_protected` |
| Jenkins | `sub`, the job's URL | — | `branch` | — |
| CircleCI | `oidc.circleci.com/project-id` | `oidc.circleci.com/org-id` | `oidc.circleci.com/checkout-ref` (`refs/heads/main`) | — |
| Buildkite | `pipeline_id` | `organization_id` | `build_branch` | — |
| Azure DevOps via Entra | — (the service principal `oid`) | `tid` | — | — |
| Kubernetes | — (path `kubernetes.io` › `serviceaccount` › `uid`) | path `kubernetes.io` › `namespace` | — | — |

**Pick from GitHub…** (or GitLab, Bitbucket, Forgejo) in the condition fills these pins for you: it searches with your own account
at the issuer's CI system, connected in **User settings › Connected accounts**. Choose the organization or group, then the
repository, the branch and the environment; a later step left empty means every one. The pick replaces the condition and keeps the
names beside the IDs. A mapping that publishes on a system without a protection claim must name its branch. Jenkins, CircleCI,
Buildkite, Azure DevOps and Kubernetes have no picker.

![A Bitbucket issuer's mapping that publishes: its condition pins repositoryUuid and branchName, and the note says the branch is not confirmed as protected](../shots/ci-mapping-unconfirmed.light.png)

Where the column **Protected** is empty, a writing mapping pins with `equals` in its top-level `all`, and the mapping list shows a note:

| The token names | Pin | Note |
|---|---|---|
| A repository and a branch | The repository ID and the exact branch | "The CI system does not confirm that this branch is protected: everyone who can push to it can publish." |
| No repository (Azure DevOps, Kubernetes) | The service principal's `oid`, or the namespace and the service account's UID | "The CI system names no repository or branch: every pipeline that may use this identity can publish." |

## Let a GitLab project's pipelines publish

The protected refs of GitLab project `4242` publish `@acme/*` to `npm-internal` of Quader project `web` and read the project. An Owner
of `web` builds it in **New mapping**, or sends it to `POST /api/v1/projects/web/ci/mappings`:

```json
{
  "issuer": "gitlab-main",
  "name": "invoice-api-publish",
  "priority": 100,
  "match": {"all": [
    {"claim": "project_id", "equals": "4242"},
    {"claim": "ref_protected", "equals": true},
    {"claim": "pipeline_source", "in": ["push", "web"]}
  ]},
  "grants": {"inline": [
    {"repositories": ["npm-internal"],
     "packages": {"include": ["@acme/*"]},
     "actions": ["read", "deploy"], "ownership": "bind_project"},
    {"repositories": ["@any"], "packages": {"include": []},
     "actions": ["read"]}
  ]},
  "maxTtlSeconds": 1800
}
```

The values are examples. On Bitbucket, the same mapping pins `repositoryUuid` and `branchName` in place of the first two leaves.

| Leaf | Why |
|---|---|
| `project_id` | The pin: an ID never changes, a path can be taken by another project |
| `ref_protected` | Only people allowed to push or merge there run such pipelines; a fork's merge request carries `"false"` |
| `pipeline_source` | Pushes and pipelines started by hand; keep `merge_request_event` and `trigger` out of a writing mapping |

**Ownership `bind_project`**, the default of every writing grant, binds each new package name to the repository at the CI system
that first publishes it. Every other one gets `403 package_owned_by_other_owner`, though its pattern matches. A name with versions but
no owner is never taken over: a `manage` holder adds the owner first.

## Give a group read access

A read mapping at a higher priority number catches every other pipeline of a group, pinned on the group's ID from the table above (the IDs are examples):

| Who reads | Condition |
|---|---|
| A GitLab group, by ID | `{"claim": "namespace_id", "in": ["4711", "4712"]}` |
| A GitHub organization | `{"claim": "repository_owner_id", "equals": "1342004"}` |
| A group and its subgroups, by path (private issuer only) | `{"claim": "project_path", "glob": "acme/**"}`, never `acme*/**` |
| Some repositories | `{"claim": "project_id", "in": ["4242", "4243"]}` |

A GitLab ID token carries only its immediate `namespace_id`: list every subgroup with projects. A fork's pipeline contributes nothing
unless **Pipelines from other projects** is `read_only`.

## Let every job of an instance read

**Who:** holders of `ci:write`, on an issuer with **Public issuer** off

Every valid job of an instance reads the upstream repositories, named once, without a mapping per project:

1. Open the issuer. Above **Mappings**, **Every job of this issuer** says "Only jobs that a mapping matches receive a token."
2. **Let every job read**. **Repositories** holds `upstream/*`; add one repository or pattern per line, and policies if you like.
3. **Save**. Every job of the instance, of projects created later too, now gets a token that reads them.

| What | Rule |
|---|---|
| Actions | `read` only, also through its policies and groups (`every_job_read_only`; a policy that would widen it answers `409 mappings_widened`) |
| Issuer | Only with **Public issuer** off. On gitlab.com every job would be everyone: give one group read by its `namespace_id` instead |
| Available to projects | Not needed, and withdrawing it leaves every job reading: it is your grant, not a project's mapping |
| Other mappings | Unchanged: it is a tier of its own, so a job a publishing mapping matches gets both |
| `internal` repositories | Read as well, as by every CI token |

**Stop** ends what the tokens already issued got from it. The API is `GET`, `PUT` and `DELETE /api/v1/ci/issuers/{issuer}/every-job`;
the body is a mapping with `"match": {"everyJob": true}`.

## Test a mapping with the dry run

**Test with claims** evaluates the mappings against claims, not a token, and issues nothing. A pasted ID token is decoded in the
browser and discarded. The answer shows each mapping's first failed leaf with expected and actual value, the grants and the
lifetime. The claim snapshot of an issuance record, or of a refused exchange's audit event, is a ready input.
