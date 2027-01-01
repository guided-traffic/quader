# CI systems

Make a CI system available to pipelines: trust its issuer, offer it to projects, follow the tokens it gets and revoke them.

![New GitHub issuer: CI system GitHub Actions, where it runs github.com, and Test connection passed, with what its first stages found](../shots/ci-issuer-new.light.webp)

## How the exchange works

The pipeline's side is in [CI pipelines](../use/ci-pipelines.md) and, per CI system, in [CI jobs](../use/ci-jobs.md).

```mermaid
sequenceDiagram
  accTitle: The CI token exchange inside Quader
  accDescr: Quader keeps the CI system's signing keys current. A job posts its ID token; Quader picks the issuer by iss, verifies signature, audience and times, takes the first matching mapping of each tier, writes an issuance record and answers with a CI token, or with a reason and a request ID.
  participant G as CI system
  participant J as CI job
  participant Q as Quader
  Q->>G: discovery document and signing keys, refreshed
  J->>Q: ID token to /api/v1/auth/oidc/token
  Q->>Q: issuer by iss, signature, audience, times
  Q->>Q: first matching mapping of each tier, grants added up
  Q->>Q: issuance record of repository, run, job, ref
  Q-->>J: qdr_cit_ token, or reason and requestId
```

A **CI issuer** is a CI system trusted for the exchange. A **mapping** is an ordered rule of one issuer: a condition on the ID
token's claims and the grants a matching job gets. Each mapping is a principal, `ci:<issuer>/<mapping>`, or
`ci:<issuer>/<projectKey>/<mapping>` in a project. A CI token acts as its mappings only: no group, no role, never `manage`, and like
every signed-in caller it reads what is **Internal**.

## Who does what

| Task | Who |
|---|---|
| Trust a CI system, offer it to projects | The Helm values, or holders of `ci:write` (`admin`, `security-admin`) |
| Mappings of the tier `system` | Holders of `ci:write`; holders of `ci:read` read them |
| Mappings of a project's tier | Its Owners, on issuers available to projects, and holders of `ci:write` |
| Mappings of a delegation's tier | Its delegate, a user or a group, within the delegation's bounds, and holders of `ci:write` |
| Issuance records, revoking tokens | Holders of `tokens:read`, `tokens:revoke`; Owners read their project's records |
| Provider connections | [CI provider connections](ci-provider-connections.md) |

The screens are **Admin area › Identity › CI identity** and a project's **CI identity**; the API is in the reference
([`ci`](../reference/api.md#ci)). A script needs a token with the administrator scope, or an Owner acts as a Maintainer and is refused.

## Register a CI system

**Who:** the operator in the Helm values, or holders of `ci:write` with **New issuer**

| CI system | **CI system** in the form | Issuer URL, compared exactly with `iss` |
|---|---|---|
| GitLab | GitLab | `https://gitlab.com`, or your instance's base URL |
| GitHub Actions | GitHub Actions | `https://token.actions.githubusercontent.com`; Enterprise Cloud `…/<enterprise slug>` or `https://token.actions.<subdomain>.ghe.com`; Enterprise Server `https://<host>/_services/token` |
| Bitbucket Pipelines | Bitbucket Pipelines, one issuer per workspace | `https://api.bitbucket.org/2.0/workspaces/<workspace>/pipelines-config/identity/oidc` |
| Forgejo, Codeberg, Jenkins, CircleCI, Buildkite, Azure DevOps, Kubernetes | **Other CI system** and its recipe | [Other CI systems](../use/ci-jobs.md#other-ci-systems) |

```yaml
config:
  ci:
    issuers:
      - name: gitlab-main                  # example; never new or provisioning
        kind: gitlab                       # gitlab, github, bitbucket or generic
        issuer: https://gitlab.example.com # example: exactly its iss
        public_issuer: false               # example: see Public issuer below
        available_to_projects: true        # example; default false
        # example: a private CA's bundle, mounted with extraVolumes
        ca_bundle_ref: file:/var/run/secrets/gitlab-ca/ca.crt
```

Every field with its default: [`ci.issuers`](../reference/configuration.md#ci).

- `quader migrate` applies the list at every upgrade; such issuers are read-only elsewhere (**Helm configuration**). A removed entry is
  disabled, its tokens revoked, its mappings kept. `name`, `issuer` and `kind` never change.
- **New issuer** starts with the CI system and **Where it runs**, which fill the issuer URL. **Test connection** shows each stage
  up to the keys before the save. The `worker` replicas keep the keys current.
- The CI system fills the pinned claims, the required claims, single use (GitHub Actions and Buildkite: a fresh ID token per
  exchange) and **Accepted audiences** (Quader's base URL and `npm:<host>`; none for Entra). A recipe does so for another CI system;
  every value stays editable.
- **Public issuer**, on by default and always for gitlab.com, github.com, Codeberg and Buildkite, requires every mapping to be
  **pinned** on an ID claim (`pin_required`). Switch it off only for a CI of your organization itself, such as an internal GitLab;
  a CI anyone can use, such as gitlab.com or github.com, keeps it on. Only with it off do the issuer's tokens
  read every **Internal** repository; switching it on ends them.
- An ID token that also names another service is refused: Quader's base URL is the audience, alone. Bitbucket's workspace audience may
  stand beside it, never alone.

## See what every pipeline may do

**Who:** holders of `ci:read`; holders of `ci:write` edit

**CI identity** opens on **Pipelines**: one table per issuer, **Every job** first, a row per pinned repository, group or condition.
**Repositories** turns it around and marks what every CI token reads.

![CI identity, Pipelines: one table per issuer, a pipeline opened with each grant, its actions and its repositories](../shots/ci-view.light.webp)

Open a row for each grant and its repositories. The menu at a row's or a grant's end edits, disables or deletes; a mapping changed
meanwhile is refused.

## Make a CI system available to projects

**Who:** `available_to_projects` in the Helm values, or holders of `ci:write` with **Available to projects** in the issuer's settings

![CI identity: each issuer with its kind, issuer URL, audiences, whether projects may use it, its mappings, keys and source](../shots/ci-issuers.light.webp)

Off by default: a new issuer serves the tier `system` alone. **Projects** in the issuer list shows each state.

| Issuer | Its Owners | Their mappings on it |
|---|---|---|
| Available | See and use it | Work |
| Not available | Neither (`issuer_not_available`), but may delete | **Suspended**: kept, give nothing; their tokens' grants end at once |

Making it available again restores the mappings, not the ended tokens.

## Delegate a CI system's mappings to a team

**Who:** holders of `ci:write` create it; its delegate, a user or a group, writes its mappings.

On the issuer's tab **Delegations**, **New delegation** names the delegate, the CI repositories by ID (or **Pick from …**), the
repositories it may grant on, the actions and the lifetime.

![Delegations: each delegate with its CI repositories, repositories, actions, lifetime and number of mappings](../shots/ci-delegations.light.webp)

The delegate writes its mappings under **Your work › CI mappings**, inside these bounds. A narrowing that leaves a mapping
outside names it; deleting the delegation deletes its mappings and revokes their tokens.

## Where no branch is confirmed as protected

Bitbucket, Jenkins, CircleCI, Buildkite, Azure DevOps and Kubernetes do not say whether a branch is protected. There, a writing
mapping pins the repository and the exact branch, or the identity where the token names no repository, and carries a note
([What a mapping pins](../use/ci-pipelines.md#what-a-mapping-pins)).

## Issuance records

**Issuances** holds one record per token: repository, run, job, ref, mapping, grants, claims and state, kept
`ci.issuances.retention` (one year) after expiry, never the token. Audit events carry its ID.
**Usage** counts audited requests; allowed reads need `authz.audit.reads: all`.

## Revoke CI tokens

| To end | Do |
|---|---|
| A job's own token | Its last step calls `DELETE /api/v1/tokens/current` ([the job](../use/ci-jobs.md#revoke-the-token-as-the-last-step)) |
| A run's, job's, repository's or mapping's tokens | **Revoke matching tokens** in **Issuances** |
| A mapping's grants and its matching | Disable or delete the mapping |
| A project's grants on one CI system | Make the issuer not available to projects |
| A CI system's tokens | Disable or delete the issuer |

> [!WARNING]
> Disabling a mapping lets its jobs fall through to the next mapping of the tier, which may grant more: test the tier first. Every
> edit but an added grant, a longer lifetime or a description ends its issued grants: rerun its jobs.

A job that fails earlier keeps its token until it expires, 15 minutes by default.

## Troubleshoot refused exchanges

A refused exchange answers with `error`, `reason` and `requestId`, which finds the `ci.exchange.denied` audit event with the claim
snapshot.

| `reason` | Fix |
|---|---|
| `unknown_issuer`, `issuer_disabled` | Register or enable the CI system; compare its URL with the event's `iss` |
| `unknown_signing_key`, `signature_invalid`, `signing_keys_unavailable` | Check the issuer's **Keys**; check the `worker` replicas |
| `audience_invalid`, `audience_not_exclusive` | `aud` is Quader's base URL alone, or an audience added to the issuer |
| `token_expired`, `subject_token_expires_too_soon`, `ttl_below_minimum` | Exchange early; give the job a timeout |
| `subject_token_replayed` | Single use: ask for a fresh ID token per exchange |
| `no_matching_mapping`, `grant_render_failed` | Dry-run the event's claim snapshot |
| `scope_malformed`, `scope_not_granted` | The job asked for more than its mappings grant |
| `wrong_subject_token_type`, `subject_token_malformed` | The job sent its CI system's job token or no ID token, or the ID token names its repository or its job with more than 1,024 bytes |
| `rate_limited` | List a runner network behind NAT in `ci.exchange.rate_limit.exempt_cidrs` |

`403 ci_token_restricted` after the exchange: the job called a management operation, which no CI token may.

## Configuration keys

Lifetimes (`ci.token.default_ttl` 15 minutes, `ci.token.max_ttl` one hour), rate limits, key refresh, retention:
[`ci`](../reference/configuration.md#ci).

## Limits

- A CI system's own job token (`CI_JOB_TOKEN`, `GITHUB_TOKEN`, `System.AccessToken`) is never accepted.
- Quader trusts every token the CI system signs, so its administrator can mint one for any repository. Ownership binding, the short
  lifetime and the issuance records bound the damage.
