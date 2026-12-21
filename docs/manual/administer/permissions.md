# Permissions

Decide who reads, publishes and administers: project roles and permission policies for content, visibility levels for readers, system roles for administration.

![The editor of a project's permission policy: its sections, what each action allows, and the first principal](../shots/policy-editor.light.png)

## The model

- **Deny by default.** A fresh installation has no project or policy; everything is **Private**, read only by an administrator.
- **Allow only.** Roles, policies and visibility levels only add rights. Only an exclude pattern of the same policy, a token's scope
  and an endpoint's exposure rules narrow them.
- **No action implies another.** `deploy` does not include `read`.
- **Content and administration are apart.** Roles and policies decide repository actions; system roles and a project's Owner decide
  administration.

## How a request is decided

```mermaid
flowchart TD
  accTitle: How a request is decided
  accDescr: The endpoint's exposure rules come first. A read that a Public level admits is allowed; an Internal level or a role or policy grant must also lie within the token's scope. Without a grant the request is refused.
  R[A request] --> E{The endpoint<br/>admits it?}
  E -- no --> X[Refused]
  E -- yes --> V{A visibility level<br/>admits the read?}
  V -- Public --> OK[Allowed]
  V -- Internal --> S
  V -- no --> G{A role or a policy<br/>grants the action?}
  G -- no --> X
  G -- yes --> S{The token's scope<br/>holds it?}
  S -- no --> X
  S -- yes --> OK
```

A virtual repository needs `read` on itself; its members decide content and its deployment target a write, so patterns go
on the members' policies. Only owners and `manage` holders change an owned package name ([Repositories](repositories.md)).

| Refused | Answer |
|---|---|
| By the endpoint's exposure rules | `404`, for every caller ([Endpoints](../operate/endpoints.md)) |
| Without a credential | `401`, for a read and a write alike |
| A read | `404`, as for a repository that does not exist |
| A write or an administration | `403`, naming the action |

`authz.hide_existence: false`, or **Hide existence from callers without access** per repository, answers a refused read `403`
([`authz`](../reference/configuration.md#authz)).

Replicas apply a change within about a second; one stale past `authz.cache.max_staleness` answers `503 authz_stale`.

## Principals

| Principal | Reference | Who |
|---|---|---|
| User | `user:alice` | A person, or the local administrator |
| Group | `group:web-devs` | Every member at the moment of the request |
| Service account | `sa:partner`, `sa:web/partner` | The account and its tokens; the second belongs to project `web` |
| CI mapping | `ci:gitlab-main/release`, `ci:gitlab-main/web/release` | The CI tokens the mapping contributed to ([CI pipelines](../use/ci-pipelines.md)) |

Group memberships count per request; no new token. A policy cannot name `anonymous` or `authenticated`; a renamed
user keeps its rights.

## Resources

A **global policy** names repositories with their project; a **project policy** names its project's repositories by bare key.

| Selector | Global policy | Project policy | Covers |
|---|---|---|---|
| Key | `web/npm-internal` | `npm-internal` | That repository |
| Pattern | `web/npm-team-*`, `*/npm-*` | `npm-team-*` | Matching repositories, also later ones |
| Class | `@any-local`, `@any-remote`, `@any-virtual`, `@any` | the same | Every repository of the class (all projects, or the project) |
| Format | `web/npm-*:npm`, `@any-local:npm` | `npm-*:npm` | A pattern or class of one format |

`*` and `?` never cross the `/`. **Package names** and **Paths** each take **Include** and **Exclude** patterns; an empty include
is unrestricted, an exclude always wins. In package names `**` also crosses `/`. A path pattern names a package or folder, never a
version or file: `hidden/-/hidden-2.0.0.tgz` is refused.

| Format | Narrow it by |
|---|---|
| Generic files | Paths (`releases/**`) |
| OCI | Image names (`team/*`, `team/**` for nested names), each with every tag and layer |
| Debian, RPM, Alpine | Package names, files only: APT, `dnf`, `apk` need the whole signed index, so `read` without patterns (policies, token scopes, CI mappings warn). Paths: only `**` |
| Helm, Conda, CRAN | Package names; the index omits names the reader may not read. Paths: only `**` |
| ClamAV definitions | Nothing: paths only `**` |
| Every other format | Package names (`@web/*`, `acme.core*`); the editor warns that a path pattern admits files, not metadata |

## Actions

| Action | Allows |
|---|---|
| `read` | Download, list, read metadata; fill a remote's cache where its cache-fill action is `read`; use a virtual repository |
| `annotate` | Set and remove [properties](../use/properties.md) of files and versions, also on upload |
| `deploy` | Publish new files and versions, change npm dist-tags |
| `overwrite` | With `deploy`, replace a file with other bytes or move an OCI tag; npm versions and Debian files never |
| `delete` | Delete files, versions and packages; evict a remote's cache |
| `manage` | Package owners, namespace claims, a first version shadowing a remote member, cache invalidation, signing keys (Debian, RPM, Alpine, Terraform) |

The **Preset** expands on save: **read**, **write** (`read`, `annotate`, `deploy`), **maintain** (adds `overwrite`, `delete`),
**full** (adds `manage`). Repository configuration needs `repositories:write-config`, never an action.

## Visibility levels

A project has one level; a repository one for its **artifacts** and one for its **wiki** (README and package documentation).

| Level | Reads besides members and the principals a policy names |
|---|---|
| **Private** | Nobody |
| **Internal** | Every signed-in person and every token, but external users and the jobs of a public CI |
| **Public** | Every request, also without a credential, where the endpoint admits that |

- Never more open than the container: artifacts at most as open as the project, the wiki at most as the artifacts.
- An administrator sets a project's level; its Owner or a holder of `repositories:write-config` a repository's. A level never
  allows a write.
- A project's level shows as an icon in the project list, and in the project's **Settings**. The project switcher shows none.
- **Public** needs `auth.anonymous: true` on the default endpoint (`409 public_not_allowed` otherwise).
- A public remote repository lets anyone fill its cache from the upstream; `cacheFillAction: deploy` closes that.
- External users: [Sign-in and identities](sign-in-and-identity.md#internal-and-external-users).

### Restrict who opens content

**Who:** administrators (`security-settings:write`)

1. **Admin area › Settings › General**, section **Visibility**.
2. Under **Restricted visibility levels**, tick **Public**: only administrators can then choose it.
3. **Save changes**. **Public now** lists what stays public until you lower it.

**Default project visibility** sits in the same section; it cannot be a restricted level.

## System roles

Fixed roles, bound to users, groups and service accounts of no project on **Admin area › Access › System roles** (**Bind to**,
**Unbind**, `roles:write`). A token exercises them only with the administrator scope or listed capabilities.

| Role | Holds |
|---|---|
| `admin` | Every capability, also `content:bypass` (every repository action) and `projects:write` |
| `security-admin` | Changes identities, policies, CI issuers and mappings, endpoints, security settings; reads and revokes tokens; reads roles, configuration, projects, settings, audit log, download limits, usage; triage |
| `auditor` | Reads everything not secret, also every repository's metadata (`content:metadata-read`), the audit log, limits and usage; triage; downloads and changes nothing |
| `repository-admin` | Every repository's configuration of every project, also move; projects and endpoints: read |
| `webhook-admin` | Reserved |

`vulnerabilities:triage` sets or lifts download blocks. Quader may run without an administrator;
[the local administrator](sign-in-and-identity.md#the-local-administrator) is the way back. A binding from the Helm values shows **Helm configuration** and no **Unbind**
([Administrators from the Helm values](sign-in-and-identity.md#administrators-from-the-helm-values)).

## Write a policy

**Who:** holders of `policies:write`; Owners for their project's policies; a policy's manager (`manage`) its entries, within its actions

1. **New policy** in a project's **Permission policies** writes a project policy; in **Admin area › Access › Permission policies** a
   global one.
2. **General**: **Name** (fixed) and **Description**.
3. **Principals and actions**: **Add principal**, type part of a name, choose the match, tick actions or a **Preset**.
4. **Repositories and patterns**: the **Repository selectors**; **Limit to package names or paths** with its **Pattern tester**.
5. Check the **Preview**, then **Create policy**; a change ends with **Review and save**.

**Try it** in the preview explains a question under this draft.

## Explain access

**Who:** holders of `policies:read`

Open **Admin area › Access › Explain access**, or **Explain access** on a principal, a token, the policy editor, a file, a refused
page or the [claim tester](../use/ci-pipelines.md#test-a-mapping-with-the-dry-run). Asked about a repository alone, it lists who
has access.

![The checks of an answer in order, the one that decided marked](../shots/explain-access.light.png)

For yourself: **Why?** under a package's **Owners**, **Check access** at a token.

A file's **Details** show its **Effective permissions** to holders of `policies:read` or `manage` on it.

## Typical setups

### A team works in its project

An administrator creates project `web` with **First Owners**; an Owner adds group `team-web` as **Developer**: its members read and
publish in all of `web` without a policy.

### A CI service account of a project

For CI jobs, prefer [CI pipelines](../use/ci-pipelines.md). Otherwise an Owner of `web` creates `sa:web/ci` and a project policy
giving it `read` and `deploy` on `npm-internal`, package include `@web/*`; a leaked token scoped the same reads no **Internal**
repository elsewhere.
