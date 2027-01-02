# Authorization

Status: built, except R-AUTHZ-027 (build resources), P1. Q-AUTHZ-445 to Q-AUTHZ-450, the rights of a provisioning pipeline's token
([ci-federation.md](ci-federation.md) R-CI-040), are built on 2026-12-10.

This page specifies how Quader decides whether a request may go ahead once the caller is known.
It covers the principals, the resources a grant can name, the package-name and path patterns that
narrow a grant, what each of the six repository actions permits, the fixed set of system roles,
projects, which hold repositories and give their members roles, the visibility levels `private`, `internal` and `public` of
the installation, a project and a repository with the wiki of a repository, internal and external users, the evaluation
algorithm, the treatment of
virtual and remote repositories, how a token's scope caps a principal's rights, package ownership,
the status code a refused request gets, how replicas keep their compiled permissions consistent,
what is audited, and the management API for all of it. How a caller proves its identity (OIDC
login, sessions, users, groups, service accounts, tokens and the scope structure) is specified in
[identity-and-authentication.md](identity-and-authentication.md). How a GitLab ID token is
verified, which identity mapping applies and how its grants are rendered is specified in
[ci-federation.md](ci-federation.md). How a request is classified and resolved through virtual
and remote repositories is specified in [repositories-and-proxy.md](repositories-and-proxy.md).
This page starts where those end: with an authenticated subject and a classified request.

Every repository belongs to exactly one project and is addressed inside it (R-AUTHZ-026). Examples use the
repositories of project `web` and call them by their key where only that project is involved; addresses and
selectors of instance contexts carry the project (`/api/npm/web/npm-all/`, `web/npm-internal`, R-AUTHZ-004).

Covers: this page draws on [identity-and-access.md](../features/identity-and-access.md)
(permission policies, actions, anonymous access, system roles, projects),
[access-tokens.md](../features/access-tokens.md) (scopes, transient subjects) and
[oidc-ci-integration.md](../features/oidc-ci-integration.md) (resource grants derived from CI
claims). It also covers the permission entries of
[api-admin-operations.md](../features/api-admin-operations.md),
[formats/npm.md](../features/formats/npm.md), [formats/nuget.md](../features/formats/nuget.md),
[artifacts.md](../features/artifacts.md), [ui-inventory.md](../features/ui-inventory.md) and
[authentication-providers.md](../features/authentication-providers.md).

## Model at a glance

| Term | Meaning on this page |
|---|---|
| Principal | Something a grant can name: a user, a group, a service account or a CI identity mapping (R-AUTHZ-002). Principals live in the `principal` table of [identity-and-authentication.md](identity-and-authentication.md) (R-AUTH-016). A request without a credential runs as the subject `anonymous` (R-AUTHZ-003), which no grant names. |
| Visibility level | `private`, `internal` or `public`: who reads besides the members of the project and the principals a grant names. A default of the installation, a level of each project, and two levels of each repository, one for its artifacts and one for its wiki; the only way to open content to every internal subject or to everyone (R-AUTHZ-033, R-AUTHZ-035). |
| Internal subject | Every authenticated subject - a user through a UI session or a personal access token, a service account's technical token (of the instance, a project or a repository), the CI token of a private issuer - except an external user (its own flag or a group that marks its members external, R-AUTH-044), that user's tokens and the credentials that user issued (R-AUTHZ-030). The anonymous subject is not internal, and neither is a Bastion registration, which reads nothing on its own credential, nor the token of a public CI issuer. The channel plays no part: a request through a Bastion is decided as any other. |
| Artifacts, wiki | The two parts of a repository: what package clients resolve, install and download, and the documentation of its packages that Quader serves or shows apart from their files (R-AUTHZ-034). A coordinate names its part (`Part`). |
| Subject | What authentication hands to authorization for one request: the principal set, the system roles the credential may exercise, whether the credential carries project roles (a UI session or a personal access token, Q-AUTHZ-215), the token scope and, for CI tokens, the frozen inline grants and the job's project identity. |
| Permission policy | A named, stored object: one resource set, and entries that give actions on that resource set to principals (R-AUTHZ-021). |
| Grant | One policy entry seen from the evaluator: principal × resource set × actions. CI inline grants ([ci-federation.md](ci-federation.md), R-CI-013) have the same shape. |
| Resource set | Repository selectors plus optional package-name and path patterns (R-AUTHZ-004, R-AUTHZ-005). Policies, token scopes and CI inline grants all use it. |
| Coordinate | The authorization view of the request descriptor of [repositories-and-proxy.md](repositories-and-proxy.md) (R-REPO-003): repository (its project and key), class, format, request kind, canonical path, normalized package name, the part (artifacts or wiki, R-AUTHZ-034), and the actions the operation needs. |
| Project, member, role | A project holds repositories, each in exactly one project, and its own policies, service accounts and CI mappings; users and groups are its members, each with one of the roles `reader`, `developer`, `maintainer`, `owner`, which grant actions on the project's repositories and, for an Owner, its administration (R-AUTHZ-026). |
| Owner | An identity recorded as owner of a package name in an ownership domain (R-AUTHZ-018). |
| System role, capability | A fixed, instance-wide role and the management capabilities it bundles (R-AUTHZ-010). |

```text
 credential ──► authenticate ─────────► subject
                (identity-and-            principal set, roles, scope,
                 authentication.md,       CI inline grants, CI project identity
                 ci-federation.md)                │
                                                   ▼
 request ────► format plug-in ──► coordinate ──► evaluate (R-AUTHZ-015) ──► decision
               (R-REPO-003)       repo, class,    │ compiled grant index      │
                                  kind, path,     │ (R-AUTHZ-028)             ├─► status code (R-AUTHZ-016)
                                  name, actions   │ ownership rows            └─► audit event (R-AUTHZ-029)
                                                  │ (R-AUTHZ-018)
```

Decisions this page takes:

| Question | Decision | Requirement |
|---|---|---|
| Does any action imply another? | No. Presets expand to explicit action lists when a policy is written. | R-AUTHZ-001 |
| What is checked on a virtual repository? | `read` on the virtual repository as an endpoint gate; content actions on the member that holds or receives the content (Q-AUTHZ-1). | R-AUTHZ-009 |
| Does fetching an uncached item through a remote repository need a write-type action? | Configurable per remote repository (`cacheFillAction`); default `read`, `deploy` for frozen mirrors (Q-AUTHZ-4). | R-AUTHZ-008 |
| 401, 403 or 404? | 401 for callers without a credential; 404 for reads the caller may not make; 403 for refused writes and management operations. | R-AUTHZ-016 |
| Does the endpoint a request arrives on change its rights? | Only downwards: an endpoint with exposure rules is a ceiling for every subject, administrators included, and answers hidden reads with 404 ([endpoints.md](endpoints.md) Q-EP-4, Q-EP-12). | R-AUTHZ-015, R-AUTHZ-016 |
| Can a token scope grant rights? | Never; it only narrows. Its repository part uses the policy resource set; its resource types are repository content, system capabilities and, from P1, build records (Q-AUTHZ-9, Q-AUTHZ-10). | R-AUTHZ-013 |
| How do "all signed-in people" or everyone get read access? | Through a visibility level, never a policy entry: `internal` reads for every internal subject, `public` for every request. The anonymous switch, the principal `authenticated` and `requireAuthentication` are gone (Q-AUTHZ-263, [ADR-192](../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated)). | R-AUTHZ-033, R-AUTHZ-035 |
| How do the installation, a project and a repository combine? | The installation's default is copied when a project or repository is created; a repository is never more open than its project and its wiki never more open than its artifacts; lowering a project lowers its repositories (Q-AUTHZ-264 to Q-AUTHZ-266). | R-AUTHZ-033 |
| Who is internal? | Every authenticated subject - users, the service accounts of the instance, of a project and of a repository, the CI tokens of a private issuer - except an external user (its own flag or a group that marks its members external), through its session, its tokens and the credentials it issued (Q-AUTHZ-430); a public CI's token reads only what is `public` and what its mappings grant; a request through a Bastion is decided as any other (owner, Q-AUTHZ-268). | R-AUTHZ-030 |
| Can an administrator keep a level to administrators? | Yes: the installation's restricted levels. Whoever does not hold `security-settings:write` cannot choose them for a project or a repository; an object that has one keeps it (Q-AUTHZ-283 to Q-AUTHZ-288). | R-AUTHZ-037, R-AUTHZ-038 |
| What is the wiki, and what does a caller get who reads the artifacts but not the wiki? | The documentation Quader serves or shows apart from the files; a route that serves only wiki content refuses the read, a document that embeds it leaves the members out (Q-AUTHZ-270, Q-AUTHZ-271). | R-AUTHZ-034 |
| Who may publish the next version of a package? | Its owners, or a holder of `manage` on it. The grants that allowed the first publish decide the owners. Ownership is enforced by default in new npm and NuGet local repositories (Q-AUTHZ-2). | R-AUTHZ-018 |
| Who may publish a new name under a team's prefix? | Every holder of `deploy` on it, unless a reservation of the repository covers the name: a manual claim with owners. Then its owners or a holder of `manage`, and the name belongs to the reservation's owners (Q-AUTHZ-344). | R-AUTHZ-018, R-REPO-023 |
| Whom does a writing CI inline grant make the owner? | The job's GitLab project (`bind_project`), unless the grant says `"ownership": "none"` (Q-AUTHZ-6). | R-AUTHZ-014 |
| Which reads are audited by default? | Refused reads only; allowed reads with `authz.audit.reads: all` (Q-AUTHZ-5). | R-AUTHZ-029 |
| Projects for delegated administration | MVP (beta phase 5a): every repository belongs to exactly one project and is addressed inside it; users and groups are members with the roles Reader, Developer, Maintainer and Owner; a project's policies, service accounts and CI mappings are named within it (Q-AUTHZ-206 to Q-AUTHZ-209, Q-REPO-212). Environments and sharing stay P2; CI delegations per issuer stay P1 (Q-AUTHZ-7). | R-AUTHZ-026 |
| How do n replicas learn of a permission change? | Through the `authz` change area of [architecture.md](architecture.md) R-ARCH-018: the change log in PostgreSQL carries correctness, a Valkey message only starts the rebuild sooner. Valkey never holds a grant or a decision (Q-AUTHZ-11). | R-AUTHZ-028 |
| How long can a removed grant still work? | Typically 100 ms plus one index build; at most `cluster.epoch_poll_interval` plus 1 s on a replica whose change-log poll works, with or without Valkey; never longer than `authz.cache.max_staleness` (10 s) plus one build on any replica. A replica that cannot confirm its index waits like a request waits for the database, then answers 503 (Q-AUTHZ-13). | R-AUTHZ-028 |
| Can a client see its own permission change on whichever replica answers next? | Yes, by sending `Quader-Authz-Min-Epoch` with the epoch its write returned (Q-AUTHZ-12). | R-AUTHZ-032 |

## Requirements

### R-AUTHZ-001 · Deny by default, allow-only grants
Priority: **MVP** · Covers: IAM-019

Quader MUST refuse every operation that no grant, no system role (R-AUTHZ-010), no project
role (R-AUTHZ-026), no action of a repository's service account on its repository (R-AUTHZ-039) and no visibility level
(R-AUTHZ-033) allows. A new installation has no permission policies and the
default level `private`; only the local administrator (INV-7, R-AUTH-014) can act until an administrator creates
projects, members or policies.

Grants, project roles, a repository service account's actions and visibility levels MUST only add rights; there are no deny
rules. A subject's rights can be
narrowed only by:

1. exclude patterns inside the same resource set (R-AUTHZ-005);
2. the token scope (R-AUTHZ-013) and, for CI tokens, the triggering-user bound of
   [ci-federation.md](ci-federation.md) (R-CI-024), except for a read that a `public` level admits, which needs
   no credential at all (R-AUTHZ-035);
3. the exposure of the endpoint the request arrived on ([endpoints.md](endpoints.md) R-EP-013): a
   ceiling of the same kind, which binds every subject, `content:bypass` included, and never grants;
4. three checks that are not permissions and never grant anything: the endpoint gate of virtual
   repositories (R-AUTHZ-009), package ownership (R-AUTHZ-018), and the shadowing check on the
   first publish of a name that a remote member already serves, which a `deploy` grant alone does
   not pass ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-048).

An exclude pattern in one policy MUST NOT remove a right that another policy grants.

Actions MUST be evaluated independently: holding one action never implies another at evaluation
time (`deploy` does not imply `read`, `manage` does not imply `deploy`). To keep common policies
short, the API and the UI accept presets in place of action lists. The server expands them when
the policy is written, so stored policies and all responses contain only the six actions of
R-AUTHZ-006.

| Preset | Expands to |
|---|---|
| `read` | `read` |
| `write` | `read`, `annotate`, `deploy` |
| `maintain` | `read`, `annotate`, `deploy`, `overwrite`, `delete` |
| `full` | `read`, `annotate`, `deploy`, `overwrite`, `delete`, `manage` |

Acceptance criteria:

- On a fresh installation, a user who has just logged in through OIDC and holds no grant runs
  `npm view lodash --registry https://quader.example.com/api/npm/web/npm-all/` and gets `E404`.
- `POST /api/v1/permission-policies` with an entry `"actions": ["write"]` answers 201, and the
  stored entry reads `"actions": ["annotate", "deploy", "read"]`.
- A principal holding only `deploy` on `web/npm-internal` can `npm publish` a new package there. Its
  `npm view` of that package through `npm-internal` gets `E404`, because `deploy` does not imply
  `read` (R-AUTHZ-016).

### R-AUTHZ-002 · Principals and the principal set of a request
Priority: **MVP** · Covers: IAM-013, TOK-008, TOK-015

Principal kinds and their reference syntax in this page's API:

| Kind | Reference | Defined in |
|---|---|---|
| User | `user:<username>` | [identity-and-authentication.md](identity-and-authentication.md) (R-AUTH-016) |
| Group | `group:<name>` | [identity-and-authentication.md](identity-and-authentication.md) (R-AUTH-018) |
| Service account | `sa:<name>` for an account of no project, `sa:<projectKey>/<name>` for a project's | [identity-and-authentication.md](identity-and-authentication.md) (R-AUTH-020); a name is unique within its project or among the accounts of no project (Q-AUTHZ-209) |
| CI identity mapping | `ci:<issuer>/<mapping>` for the system tier, `ci:<issuer>/<projectKey>/<mapping>` for a project's tier | [ci-federation.md](ci-federation.md) (R-CI-009); mapping names are unique per CI issuer and tier only, hence the issuer and the project ([Q-AUTHZ-214](#q-authz-214--a-projects-ci-mappings-are-named-within-the-project-like-its-policies-and-service-accounts)) |
| Bastion | `bastion:<name>` | [bastion.md](bastion.md) R-BAS-004 (phase 5b): owns Bastion tokens only; never holds a grant, a role, an owner record or a membership (`422 principal_not_allowed`) |

- `anonymous`, the subject of a request without a credential (R-AUTHZ-003), and `authenticated` are no principals a
  policy entry, a role binding, a project membership or an owner record can name: such a reference answers 422
  `principal_not_allowed` with a detail that names the visibility levels of R-AUTHZ-033, the one way to give everyone or
  every internal subject `read` ([Q-AUTHZ-279](#q-authz-279--a-policy-entry-a-binding-a-membership-or-an-owner-record-that-names-anonymous-or-authenticated-is-refused)).
  The principal kind `authenticated` and its built-in row no longer exist; the built-in row of `anonymous` stays as the actor
  of a request without a credential and is refused by every table that grants
  ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-016).

- Policies, role bindings, project memberships, owner records and the group lists of CI mappings MUST reference principals
  by their immutable ID in the `principal` table, never by name. The API accepts and returns references by name and
  translates them. Renaming keeps the grants. Deleting a principal deletes its policy entries,
  role bindings, memberships and owner entries through the foreign keys (audited, R-AUTHZ-029); a CI mapping's group list
  drops a deleted group, whose ID then holds no grant in the tokens the mapping issued. A principal created later under a
  reused name inherits nothing, a CI mapping's group list included ([ci-federation.md](ci-federation.md) R-CI-013, since
  2026-11-30).
- For each request, the subject's principal set is computed from the credential:

| Credential | Principal set |
|---|---|
| UI session of user `u` | `user:u` plus every group of `u`; carries the project roles of `u`; internal unless `u` is external (R-AUTHZ-030, R-AUTH-044) |
| Personal access token (`qdr_pat_`) of `u` | the same, resolved when the token is used; carries the project roles of `u` within its scope |
| Service-account token (`qdr_sat_`) of `s` | `sa:s` plus every group of `s` (a project's account has none). Internal unless the user who issued it is external (R-AUTHZ-030); never a project role. |
| CI token (`qdr_cit_`) | `ci:<issuer>/<m>` for every mapping `m` recorded as the token's mapping at exchange, plus the groups those mappings list, by principal ID (R-CI-013); the token additionally carries its frozen inline grants and the claim groups and live service accounts of R-CI-024, each contribution bounded by its triggering user where its mapping names one ([Q-AUTHZ-421](#q-authz-421--the-triggering-user-bounds-each-contribution-it-is-frozen-for)). Internal only from a private issuer (Q-AUTHZ-268) and by [Q-AUTHZ-423](#q-authz-423--a-bound-ci-token-is-internal-only-through-an-internal-user-and-never-narrows-a-public-read). A fork's pipeline gets no CI token at all ([ci-federation.md](ci-federation.md) R-CI-012). |
| Client certificate on an endpoint with `auth.client_certificates` ([endpoints.md](endpoints.md) R-EP-010) | none: the certificate subject below, which reads by its fixed rule only |
| A link (`qdr_lnk_`) in the path of `/files/-/<link>/<name>` ([storage.md](storage.md) R-STOR-113) | none: the link subject, which reads its one file by its fixed rule only (R-AUTHZ-044) |
| No credential | none: the subject `anonymous`, which reads only what a `public` level admits, on an endpoint that admits requests without a credential (R-AUTHZ-003) |

- "Every group of `u`" means the local groups `u` belongs to plus the groups synchronized from
  the identity provider's group claim (R-AUTH-008). Membership MUST be resolved when the request is
  evaluated, not when a token was issued; tokens carry no group lists. The membership cache and
  its invalidation belong to [identity-and-authentication.md](identity-and-authentication.md)
  (R-AUTH-023).
- A user's project roles are those of its own memberships and of its groups' memberships, the highest per project
  (R-AUTHZ-026), resolved like its groups when the request is evaluated. Only a UI session and a personal access token
  carry them; a service-account token and a CI token never do
  ([Q-AUTHZ-215](#q-authz-215--a-members-role-acts-through-its-session-and-personal-tokens-within-their-scope-and-service-accounts-are-not-members)).
- There are no transient users. A CI token never stands for a user account and never picks up
  auto-join groups (R-AUTH-019, R-CI-013), which removes the catalog's widening of CI tokens through default groups (TOK-015,
  CIOIDC-014). The token of a private issuer is internal (R-AUTHZ-030): it reads what a level `internal` opens, through each
  contribution whose mapping no external user wrote (Q-AUTHZ-430); the token of a public issuer is not (Q-AUTHZ-268).
- A disabled or deleted principal's credentials are refused by authentication
  ([identity-and-authentication.md](identity-and-authentication.md)); authorization never sees them.
- **System subjects** (kind `system`): work of the product itself, never a principal row, a grant, a role, a membership or an owner
  record (a reference to one answers 422 `principal_not_allowed`), never internal or external. Beside the actors `system:catalog`,
  `system:configuration` and `system:background-download` of other requirements, two name the image scanning's work and three the malware
  scanning's, each once, here. The subject of a scanner's reads is the name of the unit that reads, which carries its tool ([ha-and-helm.md](ha-and-helm.md#q-ha-373--every-name-an-operator-or-an-auditor-reads-of-a-scanner-unit-carries-its-tool) Q-HA-373);
  the subjects of the worker's own tasks keep their purpose's name:

  | Name | What it is | Its fixed rule | Recorded as |
  |---|---|---|---|
  | `system:vuln-scanner-trivy` | the subject of a scan token: the scanner's pull of one image on the scan listener of `packages` ([formats/oci.md](formats/oci.md) R-OCI-037, [architecture.md](architecture.md) R-ARCH-037); also the principal of the image scanner's certificate on the database routes `/scan/v1/trivy-database…` ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-049) | `read` of the one repository its token names, while that repository exists, is of the format `oci`, is local or remote and is not disabled; never `populate`, a write or a capability (R-AUTHZ-015); on the database routes no decision of this page: the route serves the layer of the database in use and nothing else | the principal of the scan listener's request log, with the scan ID; it writes no event, because it never fills or writes |
  | `system:image-database` | the image scanning's task that makes the database's repository hold the database's layer ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-044) | none per request: system work in process through the remote engine, as a mirror pass fills, within the repository's include and exclude patterns | the actor of the populate event of each fill, `reason: image-database` (R-AUTHZ-008) |
  | `system:malware-scanner-clamav` | the subject of a blob token: the malware scanner's read of one blob on the scan listener of `packages` ([malware-scanning.md](malware-scanning.md) R-MAL-006, [Q-AUTHZ-340](#q-authz-340--the-malware-scanner-reads-one-blob-of-one-repository-that-holds-it)) | `read` of the one blob its token names, through the one repository its token names, while that repository holds an item over it, is local or remote and is not disabled, whatever its level and whatever blocks the blob; never `populate`, a write or a capability; decided by the route, not by the decision point's grants | the principal of the scan listener's request log, with the scan ID; no audit event, no download |
  | `system:malware-database` | the malware scanning's task that stores each database version in `upstream/clamav` ([malware-scanning.md](malware-scanning.md) R-MAL-010) | none per request: system work in process through the item store | the actor of the items' audit events and of `malware.database.imported` |
  | `system:malware-scan` | the malware scanning's job that writes verdicts ([malware-scanning.md](malware-scanning.md) R-MAL-004) | none per request | the actor of `malware.found` and `malware.cleared` |

  **Why the scanner needs a rule and a token of its own**, although `internal` admits every signed-in subject but an external user,
  technical ones included (R-AUTHZ-030): the scanner must read `private` repositories, which no level opens to anybody; it must read
  the manifest of a blocked image by its digest, which the block of [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-037
  refuses every reader whatever its level or grant; and it holds no credential of its own, so what it reads must be what the worker
  decided for this one call. A principal with a grant over every repository would read every image for as long as its credential
  lived; the scan token reads one image for minutes, and the fixed rule cannot be widened by a binding.
- **The certificate subject** (kind `certificate`, [formats/clamav.md](formats/clamav.md) R-CLAMAV-010,
  [Q-CLAMAV-9](formats/clamav.md#q-clamav-9--a-certificate-holder-is-a-subject-of-its-own-that-reads-at-internal-the-repositories-that-admit-certificates)):
  a request without a token on an endpoint that takes a verified client certificate as a credential. Like a system subject it is
  never a principal row, a grant, a role, a membership or an owner record (a reference to one answers 422 `principal_not_allowed`),
  never internal or external (R-AUTHZ-030), and the decision point decides it by a fixed rule of its own, which no binding or policy
  widens: `read` of a repository that admits certificate readers while that repository's artifacts are `internal` or `public`; never
  `populate`, a write or a capability; the endpoint's exposure bounds it (R-EP-013); a refusal is the `404` of a repository the caller
  cannot see. A repository admits certificate readers when the grant index says so (`repoInfo.certificateReaders`), which is true for
  `upstream/clamav` while its clients are switched on ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-075) and for no
  other repository. Unlike a system subject, the level and the switch apply: at `private` and while the switch is off it reads nothing.
  It is recorded with the certificate's subject and serial (the request log's `principal` and `client_cert_serial`, the actor of an
  audit event).
- A job that continues a request after it ended (the delete job of [storage.md](storage.md) R-STOR-018) carries the
  principal, the credential and the endpoint of the request and no principal set: before each step it reads the
  principal's status and groups, and the token's scope and bundle, as they are then, and stops when the principal is no
  longer active or the credential was withdrawn ([Q-AUTHZ-260](#q-authz-260--a-job-carries-who-asked-and-reads-what-that-subject-holds-for-every-batch),
  [Q-AUTHZ-261](#q-authz-261--a-withdrawn-credential-stops-a-job-a-credential-that-reached-its-end-of-life-does-not)).

Acceptance criteria:

- Alice is in IdP group `team-web`, synchronized to Quader group `team-web`, which holds `read`
  on `web/npm-internal`. After the IdP removes her from `team-web` and she logs in again, her existing
  personal access token no longer reads `npm-internal`, within the latency bound of R-AUTH-023.
- Group `everyone` is auto-join and holds `read` on `web/npm-all`, and the artifacts of `web/npm-all` are `private`
  (R-AUTHZ-033). A CI token whose mappings list no groups and name no policy covering `npm-all` gets 404 on `npm-all`. Once
  its artifacts are `internal`, the same token reads `npm-all` by the level if its issuer is private (R-AUTHZ-030).
- `POST /api/v1/permission-policies` with an entry for `authenticated` or for `anonymous` answers 422
  `principal_not_allowed`.
- User `bob` is deleted, and a new user `bob` (different OIDC `sub`) logs in.
  `GET /api/v1/permission-policies?principal=user:bob` returns none of the old `bob`'s policies.

### R-AUTHZ-003 · Requests without a credential
Priority: **MVP** · Covers: IAM-005, AUTHN-036

A request that presents no credential runs as the subject `anonymous`. The visibility levels of R-AUTHZ-033 are the
one way to open content to it; the runtime switch `anonymousAccess`, its ceiling `auth.anonymous.allowed` and the repository
field `requireAuthentication` are gone ([Q-AUTHZ-263](#q-authz-263--visibility-levels-replace-the-anonymous-switch-the-principal-authenticated-and-requireauthentication),
[ADR-192](../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated)).

- The anonymous subject reads exactly what a `public` level admits (R-AUTHZ-035): the artifacts of a repository whose
  artifacts are `public`, and the wiki of one whose wiki is `public` (R-AUTHZ-034). Nothing else reads for it.
- `anonymous` is no principal that a policy entry, a role binding, a project membership or an owner record can name: such a
  reference answers 422 `principal_not_allowed`, with a detail that names the visibility levels
  ([Q-AUTHZ-279](#q-authz-279--a-policy-entry-a-binding-a-membership-or-an-owner-record-that-names-anonymous-or-authenticated-is-refused)).
- It never writes, never holds a role or a capability and never becomes a package owner; a level admits only `read`.
- An endpoint whose `auth.anonymous` is `false` admits no request without a credential but the default endpoint's sign-in, which reads
  no content ([endpoints.md](endpoints.md) R-EP-010): there a `public` level opens nothing. The default endpoint's `auth.anonymous` is the operator's ceiling of public content
  ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-037,
  [Q-AUTH-232](identity-and-authentication.md#q-auth-232--the-default-endpoints-authanonymous-is-the-operators-ceiling-of-public-content-and-the-runtime-switch-goes)).
- A refused request of the anonymous subject answers 401 with the challenge of R-AUTH-002, reads and writes alike
  (R-AUTHZ-016), so a client retries with its configured credentials. Inside a repository whose artifacts are `public`, a
  missing package is 404.
- Through a virtual repository the anonymous subject reads only when the virtual repository and every member, recursively,
  have `public` artifacts (R-AUTHZ-009 rule 6).

Acceptance criteria:

- Project `web` and its local repository `npm-public` are `public`: `npm view left-pad --registry
  https://quader.example.com/api/npm/web/npm-public/` without any `.npmrc` credential succeeds; the same command against
  `npm-internal`, whose artifacts are `internal`, gets `E401`.
- `npm publish` without a credential to `npm-public` gets `E401`.
- `POST /api/v1/permission-policies` with an entry for `anonymous` answers 422 `principal_not_allowed`.
- With `endpoints.default.auth.anonymous: false`, the anonymous `npm view` of the first criterion gets `E401`, and
  `PUT /api/v1/projects/web/visibility` with `{"level": "public"}` answers 409 `public_not_allowed`.

### R-AUTHZ-030 · Internal subjects and external users
Priority: **MVP** · Covers: quader-only

The owner (2026-11-20): "internal sind alle angemeldeten User (auch technische) außer User und seine Tokens die das
external-flag tragen. Internal ist einfach eine Sichtbarkeit für ein Projekt. Ist das Projekt privat, braucht man eine
spezifische Einladung um das Projekt zu sehen. Ist es intern, kann man es als nicht externer und angemeldeter User direkt sehen
und lesen. Für Schreiben braucht es wieder eine gesonderte Berechtigung. Ist es public, darf jeder lesen, auch nicht angemeldete
User, Schreiben ist nicht möglich." Internal is every signed-in caller, technical ones included, except a user who carries the
external flag and that user's tokens; a private project needs an invitation, an internal one is seen and read by every such
caller, and writing needs a permission of its own. On 2026-12-10 he took out the token of a public CI: "Der Token einer öffentlichen
CI liest nur, was `public` ist und was sein Mapping ausdrücklich gewährt. Der Token einer privaten CI bleibt intern." Who is external is R-AUTH-044 (owner, 2026-11-29): a user whose own flag is
set or who is a member of a group that marks its members external. The level `internal` admits every *internal* subject
([Q-AUTHZ-268](#q-authz-268--every-authenticated-subject-is-internal-except-a-user-flagged-external-that-users-tokens-and-the-token-of-a-public-ci)):

| Subject (R-AUTHZ-002) | Internal |
|---|---|
| A user through a UI session | yes, unless the user is external ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-044: its own flag or a group that marks its members external), as the authentication stage resolved it for the request with the user's status and groups |
| A user through a personal access token | the same: the token carries its user's status, resolved when it is used |
| The local administrator | yes (it is never external) |
| A technical token (`qdr_sat_`, R-AUTH-045) of a service account of the instance, of a project or of a repository | yes, unless the user who issued it is external now, or was when it was deleted ([Q-AUTHZ-430](#q-authz-430--a-credential-reads-as-external-while-the-user-who-issued-it-is)) |
| A CI token of a private issuer (`public_issuer: false`, [ci-federation.md](ci-federation.md) R-CI-005) | through a contribution that has not ended, whose mapping's writer is not external (or no user wrote it) and, if bound, whose triggering user is an active internal user (Q-AUTHZ-423, Q-AUTHZ-430) |
| A CI subject without the bundle its token was exchanged with | no: it holds nothing (no request makes one, [Q-AUTHZ-541](#q-authz-541--a-ci-subject-without-its-bundle-is-not-internal-and-an-unreadable-repository-document-is-disabled-and-hidden)) |
| A CI token of a public issuer (gitlab.com, github.com) | no: it reads what is `public` and what its mappings grant (Q-AUTHZ-268, changed 2026-12-10); the bundle carries the issuer's setting as the exchange read it, and switching an issuer public ends its tokens ([ci-federation.md](ci-federation.md) Q-CI-112) |
| The anonymous subject | no |
| A Bastion registration (`bastion:<name>`) | no: it reads nothing on its own credential ([Q-AUTHZ-320](#q-authz-320--a-bastion-registration-is-not-internal-a-bastion-reads-for-the-caller-it-forwards-for)) |
| The certificate subject (R-AUTHZ-002) | no: its fixed rule reads `internal` content only of the repositories that admit certificate readers ([formats/clamav.md](formats/clamav.md) R-CLAMAV-010) |
| The link subject (R-AUTHZ-044) | no: its fixed rule reads its one file, whatever the level |

- **The channel plays no part in who reads.** A request a Bastion forwards, and the caller a Bastion check decides, is decided on
  the caller's own subject, as the same request at the main installation's own door ([bastion.md](bastion.md) R-BAS-008,
  [Q-BAS-148](bastion.md#q-bas-148--a-request-through-a-bastion-is-decided-as-any-other)): internal through a Bastion exactly when
  internal at the door. The subject carries the Bastion only as the ceiling of what it distributes (R-AUTHZ-043,
  [Q-AUTHZ-342](#q-authz-342--a-bastions-distribution-is-a-ceiling-in-the-decision-point-carried-by-the-subject)).
- **Only a user is external.** Its status keeps an authenticated subject from `internal`, and beside it only a public CI issuer
  keeps its tokens from it; a service account, a CI mapping and a Bastion registration carry no status of their own, also a
  service account in a group that marks its members external (R-AUTH-044). A service account's rights are what it is granted, and
  it reads what `internal` opens like every signed-in caller; nothing makes one service account external and another internal.
- **A credential reads as its issuer** ([Q-AUTHZ-430](#q-authz-430--a-credential-reads-as-external-while-the-user-who-issued-it-is),
  [Q-AUTHZ-431](#q-authz-431--the-issuer-of-a-credential-is-the-user-at-the-root-of-its-chain)): a technical token records the user who
  issued it, and a CI mapping the user who last wrote it. While that user is external, and for good once it was deleted while
  external, the technical token reads as external and the CI token does not read `internal` through that mapping's contribution;
  marking the user internal again restores both. The status is read when the credential is used, from the same principal cache as
  the user's own (R-AUTH-044), so it follows a mark within `auth.revocation_bound`. A credential no user issued (a configuration, a
  command) and every credential whose issuer stays internal read as before.
- **An external user issues nothing that reads as internal** ([Q-AUTHZ-428](#q-authz-428--an-external-caller-issues-no-credential-that-reads-as-internal)): through its session or a token, it creates no
  technical token and no new secret of one, rotates no service account's token and creates or replaces no CI mapping
  (`403 external_cannot_issue`). Its other acts stay; what it issued before it became external reads as external from then on
  (the bullet above).
- **Read only.** `internal` gives `read` on the part of the repository its level opens, never a write, a role, a capability or an
  owner record (R-AUTHZ-033 rule 6). A write needs a grant, a project role or a capability of its own.
- An external user reads what its grants and its project roles give and what is `public`: it sees only what it is a member of
  or what is public (owner, 2026-11-11). A membership gives it the project's repositories with its role like any member.
- The token scope applies to a read by `internal` like to a grant (R-AUTHZ-013): a personal access token, a technical token or a
  CI token whose scope does not admit a repository does not read it by its level either.
- What an endpoint serves is bounded by its exposure rules ([endpoints.md](endpoints.md) R-EP-012, R-EP-013), for a read by a
  level as for a read by a grant (R-AUTHZ-035 rule 2).
- `GET /api/v1/authz/me` reports `"internal": true` or `false` for the caller (R-AUTHZ-022); the principal list no longer holds
  `authenticated`.

Acceptance criteria:

- The artifacts of `web/npm-internal` are `internal`. A user who has just logged in through OIDC, belongs to no group and
  holds no grant runs `npm view @web/button --registry https://quader.example.com/api/npm/web/npm-internal/` with a personal
  access token and succeeds. The same command with a technical token of `sa:web/partner`, which has no grant, succeeds as well,
  and so does the CI token of a private issuer whose mappings grant nothing on `npm-internal`; `npm publish` with either gets
  `E403`. The token of a public issuer gets `E404` until its mapping grants `npm-internal`.
- An administrator flags that user external (`PATCH /api/v1/users/alice` with `{"external": true}`). Within
  `auth.revocation_bound` her next `npm view` with the same token gets `E404` on every replica, also with Valkey stopped,
  and `GET /api/v1/repositories` no longer lists `web/npm-internal`. Made a `reader` of `web`, she reads it again.
- An Owner of `web` issues a technical token of `sa:web/partner` and writes a CI mapping while internal; both read `web/npm-internal`.
  An administrator flags the Owner external: within `auth.revocation_bound` the technical token and a CI token through that mapping
  get `E404` for `web/npm-internal` and still read `web/npm-public`; a technical token an administrator issued for the same account
  reads on. Unflagged, the Owner's token reads again; deleted while flagged, it never does.
- Through a Bastion, an internal user's token reads `web/npm-internal` and `web/npm-public`, the token of a user flagged external
  reads `web/npm-public` and gets `404` for `web/npm-internal`, and a request without a credential gets `401` for
  `web/npm-internal`.

### R-AUTHZ-033 · Visibility levels of the installation, a project and a repository
Priority: **MVP** · Covers: IAM-062

The owner's task T-18 (2026-11-11): private, internal and public as in his GitLab, a default per installation, a setting per
project and per repository, and on a repository the wiki set apart from the artifacts. A level names who reads besides the
members of the project and the principals a grant names:

| Level | Reads besides members and grants | Order |
|---|---|---|
| `private` | nobody | most restrictive |
| `internal` | every internal subject (R-AUTHZ-030) | |
| `public` | every request, also one without a credential (R-AUTHZ-003) | most open |

Where a level is set and who sets it ([Q-AUTHZ-264](#q-authz-264--a-level-is-stored-on-its-object-and-the-installations-default-is-copied-when-a-project-or-a-repository-is-created),
[Q-AUTHZ-267](#q-authz-267--an-administrator-sets-the-level-of-a-project-its-owner-sets-the-levels-of-its-repositories-within-it)):

| Object | Value | Set by | Default when created |
|---|---|---|---|
| The installation | `defaultLevel` of `/api/v1/settings/visibility` ([api-and-ui.md](api-and-ui.md) R-API-056), and the levels only an administrator may choose, `restrictedLevels` (R-AUTHZ-037, R-API-075) | `security-settings:write` | `private`; nothing restricted |
| A project | `visibility`, read with the project, set through `PUT /api/v1/projects/{projectKey}/visibility` (R-API-057) and in the body of `POST /api/v1/projects` | `projects:write` | the installation's `defaultLevel` |
| A repository | `visibility.artifacts` and `visibility.wiki` of the repository document ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-004) | the project's Owner, or `repositories:write-config` | both: the lower of the installation's `defaultLevel` and the project's level |
| Beyond the network, through a Bastion | the projects a Bastion allows (`/api/v1/bastions/{name}/projects`), then `bastions` of the repository document ([bastion.md](bastion.md) R-BAS-134, [Q-REPO-491](repositories-and-proxy.md#q-repo-491--the-projects-owner-chooses-per-repository-the-bastions-that-distribute-it)) | the projects: `endpoints:write`; a repository's Bastions among them: the project's Owner, or `repositories:write-config` | no project allowed, no Bastion chosen |

1. **Stored, not inherited.** A level is stored on its object. Nothing inherits a level when a request is decided; the
   installation's default is read once, in the transaction that creates a project or a repository. While `public` is unavailable
   (rule 5) a create that names no level takes at most `internal`, also where the default and the project are `public`
   ([Q-AUTHZ-540](#q-authz-540--while-public-is-unavailable-the-default-level-counts-as-at-most-internal)).
2. **Never more open than the container** ([Q-AUTHZ-265](#q-authz-265--a-repository-is-never-more-open-than-its-project-and-lowering-a-project-lowers-its-repositories),
   [Q-AUTHZ-266](#q-authz-266--the-wiki-of-a-repository-is-never-more-open-than-its-artifacts)). A repository's artifacts level
   is never above its project's level, and its wiki level never above its artifacts level. A write that would break either
   answers 422 `validation_failed` with `invalid_value` and the reason `above_project` or `above_artifacts` at the member in
   `errors[]`; the database refuses the state as well (SQLSTATE `AI008`, a check constraint for the wiki).
3. **Lowering cascades, raising does not.** Lowering a project's level lowers, in the same transaction, every repository of the
   project whose artifacts or wiki level lies above the new level to it; each lowered repository raises its configuration
   version and writes `authz.settings.changed` (R-AUTHZ-031) with the cause `project`. Raising a project's level raises
   nothing. A move of a repository to another project ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-060)
   lowers its levels to the target project's level the same way, in the move's transaction.
4. **Who opens.** The project's level is the administrator's decision; the Owner chooses its repositories' levels up to it
   and cannot change the project's. A write that raises a level needs recent authentication ([api-and-ui.md](api-and-ui.md)
   R-API-007), and so does an update that widens a repository otherwise: a remote's other url or further host, a weaker signature,
   malware or vulnerability gate, a further Bastion ([Q-AUTHZ-1300](#q-authz-1300--a-repository-write-that-widens-asks-for-a-recent-sign-in-inside-the-write)).
   The write asks behind every other rule and before it stores anything; any other edit asks nothing. A level the installation restricts is chosen by an administrator only (R-AUTHZ-037), and the refusals of a level
   come in the order of R-AUTHZ-038.
5. **`public` needs an anonymous door.** `public` can be set only while the default endpoint admits requests without a
   credential (`endpoints.default.auth.anonymous`, [endpoints.md](endpoints.md) R-EP-010); otherwise every write that sets it
   answers 409 `public_not_allowed`, and `GET /api/v1/settings/visibility` reports `"publicAvailable": false`. A level that
   was set to `public` before the endpoint's setting changed, the installation's default among them, stays stored, opens nothing without a credential while the
   endpoint refuses such requests, and is listed by `GET /api/v1/settings/visibility` (`publicObjects`).
6. **Read only.** A level never grants a write, a role, a capability or an owner record; it is `read` for its audience on its
   part of the repository (R-AUTHZ-035).
7. **Every class.** Local, remote and virtual repositories have both levels. A virtual repository's artifacts level is the
   gate of R-AUTHZ-009 rule 1 for its audience; the content it serves is decided on each member's own level.

Data model ([Q-AUTHZ-276](#q-authz-276--the-levels-are-columns-and-the-database-holds-the-rules-of-the-container)), migration
`00073_visibility.sql`:

```sql
CREATE FUNCTION visibility_rank(level text) RETURNS integer
    LANGUAGE sql IMMUTABLE STRICT
    AS $$ SELECT CASE level WHEN 'private' THEN 0 WHEN 'internal' THEN 1 WHEN 'public' THEN 2 END $$;

ALTER TABLE project ADD COLUMN visibility text NOT NULL DEFAULT 'private'
    CHECK (visibility IN ('private', 'internal', 'public'));

ALTER TABLE repositories
    ADD COLUMN visibility_artifacts text NOT NULL DEFAULT 'private'
        CHECK (visibility_artifacts IN ('private', 'internal', 'public')),
    ADD COLUMN visibility_wiki      text NOT NULL DEFAULT 'private'
        CHECK (visibility_wiki IN ('private', 'internal', 'public')),
    ADD CONSTRAINT repositories_wiki_within_artifacts
        CHECK (visibility_rank(visibility_wiki) <= visibility_rank(visibility_artifacts));

-- A deferred constraint trigger on repositories (INSERT, UPDATE OF visibility_artifacts, project_id) and on project
-- (UPDATE OF visibility) raises SQLSTATE AI008 at commit when a repository's artifacts level lies above its project's.

CREATE TABLE visibility_settings (
    singleton      boolean     PRIMARY KEY DEFAULT true CHECK (singleton),
    default_level  text        NOT NULL DEFAULT 'private' CHECK (default_level IN ('private', 'internal', 'public')),
    version        bigint      NOT NULL DEFAULT 1,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    updated_by     uuid        REFERENCES principal (id) ON DELETE SET NULL
);
INSERT INTO visibility_settings (singleton) VALUES (true);

-- The repository document loses requireAuthentication: UPDATE repositories SET config = config - 'requireAuthentication'.
```

Acceptance criteria:

- With `defaultLevel: internal`, an administrator creates project `team-a`, which reads back `"visibility": "internal"`; its
  Owner creates the local repository `npm-local`, which reads back `{"artifacts": "internal", "wiki": "internal"}`.
- In `team-a`, a merge patch `{"visibility": {"artifacts": "public"}}` answers 422 with `above_project`, and
  `{"visibility": {"artifacts": "internal", "wiki": "public"}}` 422 with `above_artifacts`.
- `web` is `public` and so are both levels of `npm-public`. `PUT /api/v1/projects/web/visibility` with `{"level":
  "internal"}` answers 200; `npm-public` then reads back `{"artifacts": "internal", "wiki": "internal"}`, the audit trail holds
  one `authz.project.visibility_changed` and one `authz.settings.changed` for each lowered repository, and an anonymous `npm
  view` through `npm-public` gets `E401` on every replica within `cluster.epoch_poll_interval` plus 1 s. Raising `web` to
  `public` again leaves `npm-public` `internal`.
- The Owner of `web` gets 403 on `PUT /api/v1/projects/web/visibility`; a direct `UPDATE` that sets a repository's artifacts
  above its project's level fails at commit with SQLSTATE `AI008`.

### R-AUTHZ-034 · The wiki of a repository
Priority: **MVP** · Covers: quader-only

Every repository has two parts with a level each (R-AUTHZ-033): its **artifacts**, what package clients resolve, install and
download (packages, versions, their files, and the documents and searches that describe them), and its **wiki**, the
documentation of its packages that Quader serves or shows apart from their files
([Q-AUTHZ-270](#q-authz-270--the-wiki-is-the-documentation-quader-serves-or-shows-apart-from-the-files-never-a-file-inside-an-artifact)).
This requirement is the one place that says what is wiki; a format page marks its own surfaces with a reference to it.

| Format | Wiki content | Surfaces |
|---|---|---|
| npm | The README of a package ([formats/npm.md](formats/npm.md) R-NPM-010): `readme` and `readmeFilename` of the full package document | Those two members of the full package document, local, remote and virtual (the abbreviated document carries neither); the README operation and `hasReadme` of R-API-029 |
| NuGet | The README file a package names ([formats/nuget.md](formats/nuget.md) R-NUGET-024, Q-NUGET-48) | The route `…/flatcontainer/{lower_id}/{lower_version}/readme` from P1; the README operation and `hasReadme` of R-API-029 |
| Ansible Galaxy | The README and the documentation of a collection version | The README operation and `hasReadme` of R-API-029, and the documentation surfaces that [formats/ansible.md](formats/ansible.md) lists as wiki content (T-19) |
| Hugging Face | The model card of a commit ([formats/huggingface.md](formats/huggingface.md) R-HF-018, Q-HF-122): the body of its `README.md` | The README operation and `hasReadme` of R-API-029, local, remote and virtual; the file `README.md` through `resolve` is a file of the commit, an artifact (H-880). The facts of R-HF-019 are no wiki content |
| Terraform | What a module version documents ([formats/terraform.md](formats/terraform.md) R-TF-022: its README, its submodules and examples) and the documentation of a provider version (R-TF-023, Q-TF-81) | The README operation and `hasReadme` of R-API-029; `metadata.moduleDocs` and `metadata.providerDocs` of the version details, `getTerraformModuleView`, `getTerraformProviderDocs` and `getTerraformProviderDocPage`, local and virtual; a provider's resource and data source names in the package search (Q-TF-82) |
| PyPI | The long description of a release, its core metadata's `Description` ([formats/pypi.md](formats/pypi.md) R-PYPI-021); its `Summary` is no wiki content | The README operation and `hasReadme` of R-API-029; the `Description` inside a file and its `.metadata` is part of the artifact |
| Go | The README at a module version's root, kept from its zip ([formats/go.md](formats/go.md) R-GO-005) | The README operation and `hasReadme` of R-API-029; no route of the module proxy serves it apart from the `.zip` |
| Helm | A chart's README, read from its archive ([formats/helm.md](formats/helm.md) R-HELM-005) | The README operation and `hasReadme` of R-API-029; `index.yaml` carries the description, which is no wiki content |
| OCI | A Helm chart's README, read from its content layer ([formats/oci.md](formats/oci.md) R-OCI-042); a registry serves no other documentation | The README operation and `hasReadme` of R-API-029 |
| Maven | none: a POM's description and licences are facts of the version | — |
| Alpine (apk) | none: a package's description is a fact of the version ([formats/alpine.md](formats/alpine.md) R-APK-003) | — |
| Conda | none: `about.json`'s summary and description are facts of the version ([formats/conda.md](formats/conda.md) R-CONDA-005) | — |
| RPM | none: a package's summary and description are facts of the version ([formats/rpm.md](formats/rpm.md) R-RPM-003) | — |
| Cargo | none: the description and the README a publish sends are facts of the version ([formats/cargo.md](formats/cargo.md) R-CARGO-007) | — |
| Composer | A version's README, read from its archive ([formats/composer.md](formats/composer.md) R-COMPOSER-025); the description is a fact of the version | The README operation and `hasReadme` of R-API-029; the documents carry the description, which is no wiki content; the `README.md` inside the archive is a file of the artifact (H-880) |
| RubyGems | none: a gem carries no README apart from its files; its summary and description are facts of the version ([formats/rubygems.md](formats/rubygems.md) R-GEMS-001) | — |
| Dart and Flutter (pub) | A version's README, read from its archive ([formats/pub.md](formats/pub.md) R-PUB-021, Q-PUB-48); the description, the topics, the CHANGELOG and the license file are facts of the version | The README operation and `hasReadme` of R-API-029; the listing carries the pubspec, which is no wiki content; the `README.md` inside the archive is a file of the artifact (H-880) |
| Conan | none: a recipe carries no README apart from its files; its description, license and topics are facts of the version ([formats/conan.md](formats/conan.md) R-CONAN-027) | — |
| CRAN | none: a package's `Title` and `Description` are facts of the version, read from its DESCRIPTION ([formats/cran.md](formats/cran.md) R-CRAN-025) | — |
| VS Code extensions | A version's readme ([formats/vsx.md](formats/vsx.md) R-VSX-008, Q-VSX-73): the file its `.vsix`'s manifest names, or the upstream's; the description, the categories, the links and the changelog are facts of the version | The README operation and `hasReadme` of R-API-029; the gallery's asset `Content.Details`, the `readme` below `file/` of Open VSX's API and its place in every list of a version's files, and the readme's member through `unpkg` and `WebResources`, local and remote (Q-VSX-86), through a virtual by the level of the member the version comes from (Q-VSX-94); the readme inside the `.vsix` is a file of the artifact (H-880) |
| Hex | A release's README, read from its tarball's `contents.tar.gz` ([formats/hex.md](formats/hex.md) R-HEX-023, Q-HEX-121); the description, the licenses and the links are facts of the release, and the documentation tarball is a file of the release, read by who reads the artifacts (R-HEX-013, Q-HEX-66) | The README operation and `hasReadme` of R-API-029, local, remote and virtual; no route of the format serves the README apart from the tarball, inside which it is a file of the artifact (H-880) |
| Debian | none ([formats/debian.md](formats/debian.md): there is no README) | — |
| Ollama | none: a model has no README Quader reads; its licence and template are layers of the artifact | — |
| ClamAV | none: a definition file has no documentation | — |
| Generic | none: every file is an artifact | — |

The README operation and `hasReadme` are gated by the core for every format (`ReadmeOf` and the version details of
[service.go](../../internal/packages/view/service.go)); a row names a format's protocol surfaces besides them. A format whose row names
wiki content says so in its facts (`catalog.Facts.Wiki`, held to this table by
`TestR_AUTHZ_034_EveryFormatSaysWhetherItHasWikiContentAsItsRowOfTheSpecification`): the fact means "the format has wiki content",
not "its protocol serves some"; it gates nothing itself, and decides that a repository's settings offer the wiki level and that kit
check 15 holds the format's protocol answers to it.

- **Not wiki.** The description, keywords, licenses, authors, links and release notes, every member a client reads to resolve,
  install or list a package, and every file inside an artifact: a README inside an npm tarball, a `.nupkg` or a collection
  archive is read with the artifact (H-880 in [security/visibility.md](../security/visibility.md)).
- **One check.** A wiki read is decided by the decision point on the coordinate with `Part: wiki` (R-AUTHZ-035): by a grant,
  a role or a capability that gives `read` on the coordinate, as for the artifacts, or by the repository's wiki level. Since
  the wiki is never more open than the artifacts, a caller who reads the wiki reads the artifacts. Code asks it in exactly
  three forms ([Q-AUTHZ-272](#q-authz-272--the-wiki-check-is-one-coordinate-part-asked-through-a-route-flag-a-host-question-and-a-document-extension)):

  | Form | Asked by | Answer when refused |
  |---|---|---|
  | `formats.Route.Wiki: true` on a protocol route that serves only wiki content | the dispatcher's coarse check, before the handler, for the repository as a whole; the handler then asks the next form for the package | the refusal of a read (R-AUTHZ-016) |
  | `Host.WikiReadable(ctx, rq, formats.Target{Package, Version})` | a handler that puts a wiki member into a document whose artifacts it serves; the handler of a `Wiki` route, for the package it serves and on a virtual repository for each member it reads from ([Q-AUTHZ-473](#q-authz-473--a-wiki-route-decides-the-wiki-of-the-package-it-serves-and-the-kit-serves-it-to-a-caller-without-the-wiki)) | `false`: the handler leaves the member out, answers the 404 of a missing resource or passes the repository's member over; nothing is audited |
  | `x-quader-part: wiki` on a management operation ([api-and-ui.md](api-and-ui.md) R-API-058), and `authz.ReadScope.MayReadWiki` for a wiki member of a management answer | the shared authorization step and the handler | the 404 of a missing resource; the member is absent |

- **What a caller gets who reads the artifacts but not the wiki** ([Q-AUTHZ-271](#q-authz-271--a-caller-who-reads-the-artifacts-but-not-the-wiki-gets-the-refusal-of-a-read-on-a-wiki-route-and-documents-without-the-wiki-members)):

  | Where | Answer |
  |---|---|
  | A protocol route that serves only wiki content | 404, byte-identical to a missing resource; 401 with the challenge for a request without a credential (R-AUTHZ-016). Through a virtual repository: the content of the next member whose wiki the caller may read, 404 without one, also without a credential |
  | A protocol document that embeds wiki members | The members are absent: not empty, not a placeholder; every other member is unchanged |
  | The management API | The README and documentation operations answer the 404 of a missing README; `hasReadme` is `false`, and T-19's `metadata.docs` is absent |
  | The UI | The README tab and the documentation tabs are not shown (R-UI-057) |
  | A search over wiki text (T-19's documentation search, the package search's wiki match of [api-and-ui.md](api-and-ui.md) R-API-029 and [Q-API-568](api-and-ui.md#q-api-568--the-package-search-finds-a-version-by-its-wiki-text-for-a-reader-of-that-wiki-ranked-below-every-other-match)) | Hits only from packages whose wiki the caller may read; a search over names and descriptions is an artifacts read |

- **A Bastion's public catalogue is a wiki surface** (*amended on 2026-11-26 by W-35's P11*, [bastion.md](bastion.md) R-BAS-124): the
  catalogue a Bastion's web interface shows holds a version's README and documentation only while the registration's switch `docs` is on
  and a repository of its public set that holds the version has a public wiki, and a version without them carries the answer of the
  table below (`hasReadme` false, no `metadata.docs`). A Debian package's changelog and copyright, which are no wiki, follow the switch
  `docs` alone ([bastion.md](bastion.md) Q-BAS-416).
- **The format kit holds every format to it** ([architecture.md](architecture.md) R-ARCH-010): a route with `Wiki: true` is a read
  (`Metadata` or `Computed`, action `read`); for each format with wiki content a kit test fetches every surface of this table
  as a caller who reads the artifacts and not the wiki, the `Wiki` routes past the dispatcher's coarse check included, and finds no
  wiki byte in any answer but a file of an artifact that holds it as written (a Go module's zip, a PyPI wheel's core metadata: H-880); a format whose package search finds by wiki
  text (`formats.ViewWikiFinder`) answers only stored versions of the repositories asked, and with the core's rule that caller finds
  nothing by the text while a reader of both does.

Acceptance criteria:

- `web/npm-public` has `public` artifacts and an `internal` wiki, and `@web/button` 1.0.0 has a README. Without a credential,
  `npm install @web/button` succeeds and `npm view @web/button readme` prints nothing, because the full package document has no
  `readme` member; with an internal user's token the same `npm view` prints the README. `GET
  /api/v1/packages/{id}/versions/1.0.0` answers `"hasReadme": false` to the anonymous caller and `true` to the internal user,
  and `…/readme` 404 and 200.
- A NuGet local repository with the same levels: an anonymous `GET …/flatcontainer/acme.widgets/1.5.0/readme` answers 401 with
  the `Basic` challenge, and the same request with an internal user's token 200.
- The format kit fails for a test format whose route serves README bytes without `Wiki: true`, and for one whose `Wiki` route does not
  ask `Host.WikiReadable`.
- A NuGet virtual repository over two members that hold the package, the wiki of the first closed to the caller: the README is the
  second member's, the icon the first's (`TestR_NUGET_024_TheReadmeIsServedByTheWikiOfTheRepositoryThatHoldsThePackage`).
- Unit (`internal/formats/all`, `TestR_AUTHZ_034_EveryFormatSaysWhetherItHasWikiContentAsItsRowOfTheSpecification`, milliseconds):
  every registered format has a row in the table above, and its `Facts.Wiki` is that row's.

### R-AUTHZ-035 · How a visibility level enters the decision
Priority: **MVP** · Covers: IAM-005

A level is a source of `read` beside grants, roles and capabilities
([Q-AUTHZ-269](#q-authz-269--a-level-reads-beside-the-grants-the-token-scope-narrows-internal-and-nothing-narrows-public-but-the-endpoint)).
`Allowed` of R-AUTHZ-015 asks it after the endpoint's ceiling and before the grants:

```go
// leveled reports whether the repository's level for the part of the coordinate admits the subject.
func leveled(sub Subject, idx *Index, a Action, c Coordinate) bool {
    if a != Read {
        return false                                               // a level admits read only
    }
    switch c.Repo.Level(c.Part) {                                  // artifacts or wiki, R-AUTHZ-034
    case Public:
        return true                                                // every subject; no scope, no CI cap
    case Internal:
        return sub.Internal() && sub.Scope.Admits(Read, c)         // R-AUTHZ-030, R-AUTHZ-013
    }
    return false
}
```

1. **Union.** A level adds `read`, grants, roles and capabilities add what they add, and none takes away what another gives.
2. **The endpoint first.** The exposure of the endpoint (R-EP-013) binds every read by a level: a `public` repository that an
   endpoint with rules does not expose answers 404 there.
3. **Ceilings.** The token scope narrows a read by `internal` like a grant. A read by `public` needs no credential, so neither
   the token scope nor the triggering-user bound of R-CI-024 narrows it: a client whose token is
   scoped elsewhere reads public content as it would without the token. An invalid credential is still refused with 401 and
   never read as anonymous (R-AUTH-001).
4. **Path-scoped grants.** A level admits every package and every path of its part; a grant narrowed by package or path
   patterns adds nothing to what a caller reads by a level, and keeps giving what it gives where no level reaches.
5. **Virtual repositories** ([Q-AUTHZ-274](#q-authz-274--a-virtual-repository-has-levels-of-its-own-and-the-anonymous-subject-still-needs-every-member-public)).
   The gate of R-AUTHZ-009 rule 1 passes by a grant or a role on the virtual repository or by its
   artifacts level; each member is decided on its own level (rule 2), so a member the caller may not read is skipped. Rule 6
   keeps the anonymous subject to virtual repositories whose every member is `public`. A merged document takes its wiki
   members from the member that supplies them and decides them on that member. The virtual repository's own wiki level decides
   nothing: wiki content is decided on the member that holds it
   ([Q-AUTHZ-473](#q-authz-473--a-wiki-route-decides-the-wiki-of-the-package-it-serves-and-the-kit-serves-it-to-a-caller-without-the-wiki)).
6. **Remote repositories.** A read by a level passes the populate check of R-AUTHZ-008 when the repository's
   `cacheFillAction` is `read`; setting the artifacts of such a remote repository `public` answers with the warning
   `public_populates_remote` ([Q-AUTHZ-278](#q-authz-278--a-public-remote-repository-is-filled-by-anonymous-callers-and-the-write-that-opens-it-warns)).
7. **Read shapes and listings.** A repository whose artifacts level admits the subject, on an endpoint that exposes everything
   and, for `internal`, under a scope that does not narrow, has the read shape `ReadAll` (`authz.ReadScope`). Listings,
   searches and their counts, the package API, the repository list and the project list include what a level admits
   ([Q-AUTHZ-273](#q-authz-273--every-listing-and-every-feature-that-asks-for-read-counts-a-read-by-a-level)); so does every
   feature that asks for `read` on a repository (the vulnerability findings of R-VULN-019, client setup and guides, the
   repository's consumer view). `content:metadata-read` reads the wiki of every repository.
8. **Projects.** A project is visible to a caller its level admits, besides its members and the holders of `projects:read`:
   `GET /api/v1/projects` lists it without a role and `GET /api/v1/projects/{projectKey}` reads it; its members list stays
   with its members and `projects:read` ([Q-AUTHZ-277](#q-authz-277--a-project-is-seen-by-whom-its-level-admits-and-its-members-stay-with-its-members)),
   and it names its Owners, its creator and its last editor by the table of R-AUTHZ-026. While nothing is `public`, a caller
   without a credential is answered `401` for every key, stored or not, before the project is read
   ([Q-AUTHZ-469](#q-authz-469--no-project-key-is-told-to-a-caller-without-a-credential-while-nothing-is-public)).
   The built-in project `upstream` is the exception: its stored `public` bounds its repositories and admits nobody; it is seen by
   the holders of `projects:read` and by whoever reads one of its repositories (R-AUTHZ-041).
9. **Explanation and audit.** A read allowed by a level has the reason `allow.visibility` and the source `visibility:<level>`
   (R-AUTHZ-024, R-AUTHZ-029); a wiki read refused where the artifacts read is allowed has the reason `deny.wiki`.
10. **Unlisted repositories** (*added on 2026-12-01*, [formats/generic.md](formats/generic.md) R-GENERIC-018). On a repository with
    `unlisted: true` a level reads an artifact and the repository itself (a coordinate without a path and a package that is no
    listing), never a listing (`Coordinate.Listing`: a folder's entries, an item's description, its statistics), a metadata read of a
    path or a package, or a search. Its read shape is `ReadRows`, never `ReadAll`. A read the level would give but for this, which no
    grant, role or capability gives, is refused with `deny.unlisted` as `404`, before rule 3 of R-AUTHZ-016's table and whatever
    `hideExistence` says.

Worked rows, in project `web` (`public`): `npm-public` (artifacts `public`, wiki `internal`), `npm-internal` (both `internal`),
`npm-private` (both `private`), the virtual `npm-all` (`internal`) over all three; Erin is a user flagged external with
`read` on `npm-private`; Frank is an internal user without grants; `sa:web/partner` holds nothing and is internal (R-AUTHZ-030):

| # | Subject | Request | Steps | Result |
|---|---|---|---|---|
| 1 | no credential | `npm view @web/button` via `npm-public` | artifacts `public` | 200, no `readme` |
| 2 | no credential | `npm view @web/button` via `npm-all` | gate: artifacts `internal`, refused | 401 |
| 3 | Frank | `npm view @web/button` via `npm-all` | gate by `internal`; `npm-public` and `npm-internal` read, `npm-private` skipped | 200, with `readme` |
| 4 | Erin | `npm view @web/lib` via `npm-private` | grant | 200 |
| 5 | Erin | `npm view @web/button` via `npm-internal` | external, no grant | 404 |
| 6 | `sa:web/partner` | `npm view @web/button` via `npm-public` | artifacts `public`; wiki `internal`, the account is internal | 200, with `readme` |
| 7 | Frank, token scoped to `mobile/*` | `npm view @web/button` via `npm-internal` | `internal`, the scope refuses | 404 |
| 8 | Frank, token scoped to `mobile/*` | `npm view @web/button` via `npm-public` | `public`, no scope consulted | 200, no `readme` |

Acceptance criteria: each row is an automated test of `internal/authz` on the R-AUTHZ fixture, and rows 1, 3, 5 and 6 run with
the npm client in the e2e set `npm` ([developer/e2e.md](../developer/e2e.md)).

### R-AUTHZ-036 · Visibility changes: operations, audit, journal and propagation
Priority: **MVP** · Covers: quader-only

| Change | Operation | Audit event | Journal |
|---|---|---|---|
| The installation's default and its restricted levels | `PATCH /api/v1/settings/visibility` (R-API-056, R-API-075) | `settings.visibility.changed`, `defaultLevel` and `restrictedLevels` before and after | `journal: revocation` when the change lowers the default or restricts a level, replay below ([Q-AUTHZ-9160](#q-authz-9160--a-lowered-default-level-and-a-restricted-level-are-journaled-and-replayed)) |
| A project's level | `PUT /api/v1/projects/{projectKey}/visibility` (R-API-057) | `authz.project.visibility_changed`: project ID and key, the level before and after, the lowered repositories | `journal: revocation`, comparator below |
| A repository's levels | the repository document (R-REPO-004); the cascade of R-AUTHZ-033 rule 3 | `authz.settings.changed` with `visibility.artifacts` and `visibility.wiki` before and after, and `cause` (`request`, `project`, `move`) | `journal: revocation`, the settings comparator of R-AUTHZ-031 |
| A user's `external` flag | `PATCH /api/v1/users/{username}` ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-044) | `user.external_changed` | `journal: revocation`: setting it narrows |

- **Level comparator.** `narrows(current, after)` for `authz.project.visibility_changed` answers true only when the project
  exists in the restored database and `after.level` comes no later than the current level in the order `private`,
  `internal`, `public`. Replay sets the project's level and cascades to its repositories as rule 3 of R-AUTHZ-033 says.
- **Replay of the installation's settings.** The entry is `{defaultLowered, levelsRestricted}`, each only when the change did it. The
  replay sets the default to the lower of the restored and the journaled level and adds the levels to the restricted ones; it never
  raises the default. The default is never restricted (R-AUTHZ-037): one that would be goes down to the next level that is not, and
  when there is none, `private` is the default and stays unrestricted, which the line names.
- **Propagation** ([Q-AUTHZ-275](#q-authz-275--a-level-reaches-every-replica-through-the-grant-index-the-external-flag-through-the-principal-cache)):

  | What changed | Written with | Reaches | Bound |
  |---|---|---|---|
  | A project's level and the cascade | `cluster.Notify("authz", …)` and, for each lowered repository, `cluster.Notify("repo_config", …)`, in the writing transaction | The compiled grant index of every `api`, `packages` and `worker` replica (R-AUTHZ-028) | R-AUTHZ-028: typically 100 ms plus one build, at most `cluster.epoch_poll_interval` plus 1 s, never above `authz.cache.max_staleness` plus one build |
  | A repository's levels | `cluster.Notify("repo_config", …)` with the new configuration version | The grant index; the rendition caches of documents with wiki members, whose keys and ETags carry the caller's wiki answer per contributing repository (R-NPM-013, R-REPO-020) | As above |
  | A user's `external` flag | the change area `auth` (R-AUTH-023) | The principal, session and token caches that hand the flag to the stage | `auth.revocation_bound` |
  | The installation's default and its restricted levels | `visibility_settings`, read in the transaction that creates or changes a project or a repository | nothing cached | immediate |
  | `publicContent` of `login-options` and `anonymousReads` of a Bastion's handshake | computed from the grant index | the next read | as the grant index |

  Not inputs: the namespace-claims index (R-REPO-023), because claims and pin rules apply independently of the caller
  (R-AUTHZ-009 rule 4); a CI token's frozen bundle (R-CI-013), because levels are read when a request is decided and never
  frozen into a token; and the Bastion's kept answers, which its feed reaches ([bastion.md](bastion.md) R-BAS-015).
- The completeness test of R-AUTHZ-028 runs the operations of this table and fails when one changes an input of the index in a
  transaction that advanced neither the `authz` nor the `repo_config` epoch. Every operation of the table answers with
  `Quader-Authz-Epoch` (R-AUTHZ-032).

Acceptance criteria:

- A Quader backup is taken while `web` is `public`. Then `web` is lowered to `internal` and `alice` is flagged external. `quader
  backup restore` reports both journal entries `applied`; after the replicas start, an anonymous `npm view` through
  `npm-public` gets `E401` and alice's token gets `E404` on `npm-internal`.
- A journaled `authz.project.visibility_changed` from `internal` to `public` is reported `skipped`.
- `PUT /api/v1/projects/web/visibility` to `private` on one replica with Valkey stopped: a request on another replica is
  decided on the new level within `cluster.epoch_poll_interval` plus 1 s.

### R-AUTHZ-037 · Restricted visibility levels
Priority: **MVP** · Covers: quader-only

The owner's requirement W-11 (2026-11-18), with the general settings of his GitLab as the reference: "in the administration area
I must be able to set these parameters through a setting: default project visibility, restricted visibility levels". A restricted
level can be chosen by an administrator only; whoever else sets the level of a project or a repository cannot choose it.

- **The setting.** `restrictedLevels` of `/api/v1/settings/visibility` ([api-and-ui.md](api-and-ui.md) R-API-075), beside
  `defaultLevel`: a set of levels, empty when Quader is installed, read and changed with the default (`settings:read`,
  `security-settings:write`, recent authentication). The UI is **Admin area › Settings › General › Visibility** (R-UI-140).
- **Who is an administrator here** ([Q-AUTHZ-283](#q-authz-283--an-administrator-is-whoever-holds-security-settingswrite-for-the-request)): a subject that
  holds `security-settings:write` for the request, through its system roles (R-AUTHZ-010: `admin` and `security-admin`, the local administrator
  administrator included) and within its token's scope (R-AUTHZ-013). A project's Owner, a holder of `repositories:write-config` or
  `projects:write` without it, and a token whose scope leaves it out are not.
- **What it restricts.** Whoever is not an administrator cannot *choose* a restricted level for a project (the body of
  `POST /api/v1/projects`, `PUT /api/v1/projects/{projectKey}/visibility`) or for a part of a repository (`visibility.artifacts` and
  `visibility.wiki` of a create, a `PUT` or a merge patch of the repository document, R-REPO-004). Such a write answers 403
  `visibility_level_restricted` with the member in `errors[]` ([Q-AUTHZ-287](#q-authz-287--the-refusal-is-403-visibility_level_restricted-after-the-rules-that-bind-everyone)).

Rules:

1. **The default is never restricted** ([Q-AUTHZ-284](#q-authz-284--the-default-level-is-never-restricted-and-a-restricted-level-never-becomes-the-default)). A settings
   write whose result would hold the default level among the restricted levels answers 422 `validation_failed` with
   `invalid_value`, reason `restricted_default`, at the member that makes it so; the database refuses the state as well (a check constraint).
2. **An object keeps a restricted level** ([Q-AUTHZ-285](#q-authz-285--an-object-keeps-a-restricted-level-and-only-an-administrator-chooses-one-anew)). Restricting a
   level changes no stored level. A write that names the level a part already has chooses nothing, so the Owner of a public
   repository edits its description or sends its whole document back while `public` is restricted. Changing a part to another
   level is a choice: the Owner may lower a restricted level to any level it may choose, but not choose a restricted one, also when
   that is lower than the level it leaves, and it cannot return to the level it left.
3. **A create that names no level** ([Q-AUTHZ-286](#q-authz-286--a-create-that-names-no-level-takes-the-highest-level-the-caller-may-choose-and-is-refused-when-there-is-none)). A project created
   without `visibility` takes the default, which is never restricted; while `public` is unavailable a default `public` counts as
   `internal` here and for a repository, and falls the same way (Q-AUTHZ-540). A repository created without a part's level would take the
   lower of the default and the project's level (R-AUTHZ-033); when that is restricted and the caller is not an administrator, the
   part takes the highest lower level the caller may choose, and when there is none the create answers 403
   `visibility_level_restricted` at the part. The creation form reads the result from the repository defaults (R-REPO-063), so the
   plain path of a create asks for no level.
4. **No choices** ([Q-AUTHZ-288](#q-authz-288--a-cascade-a-move-and-a-replay-are-no-choices-and-changing-the-restriction-changes-no-stored-level)). The cascade of a lowered project (R-AUTHZ-033
   rule 3), the lowering of a moved repository, the replay of a journal entry (R-AUTHZ-036) and a restore set levels nobody chose
   in that write; the restriction does not refuse them. A change of the restricted levels lowers nothing.
5. **Projects today.** `projects:write` belongs to the system role `admin` alone (R-AUTHZ-010), which holds
   `security-settings:write` as well, so the rule refuses a project's level only to a token of an administrator whose scope leaves
   `security-settings:write` out. It binds every holder of `projects:write` that a later role or a delegation gives without it.
6. **The forms know beforehand.** Every signed-in caller reads the levels it may choose (`GET /api/v1/visibility-choices`,
   [api-and-ui.md](api-and-ui.md) R-API-076); the forms show a level it cannot choose disabled with the reason, in the order of
   R-AUTHZ-038 (R-UI-141). The server decides every write on its own.

Data model ([Q-AUTHZ-289](#q-authz-289--the-restricted-levels-are-an-array-column-beside-the-default-held-by-a-check-constraint)), migration
`00077_visibility_restricted.sql`:

```sql
ALTER TABLE visibility_settings
    ADD COLUMN restricted_levels text[] NOT NULL DEFAULT '{}'
        CONSTRAINT visibility_settings_restricted_levels
        CHECK (restricted_levels <@ ARRAY['private', 'internal', 'public']::text[]
               AND NOT (default_level = ANY (restricted_levels)));
```

Acceptance criteria (`TestR_AUTHZ_037_RestrictedLevels` in the integration area `projects`, `TestR_AUTHZ_037_TheLevelsAWriteStores`
in `internal/repository`):

- With `restrictedLevels: ["public"]`, the Owner of the public project `web` creates `npm-owner` with `{"artifacts": "public"}` and
  gets 403 `visibility_level_restricted`; with `internal` it is created. An administrator creates `npm-admin` with `public`.
- The public repository `npm-open` keeps its level when its Owner patches its description and sends `{"artifacts": "public",
  "wiki": "internal"}`; its Owner lowers it to internal, and raising it to public again answers 403.
- With `defaultLevel: public`, `restrictedLevels: ["internal"]` and `web` internal, the Owner's create without a level stores
  `private/private`, the administrator's `internal/internal`; with `private` restricted as well, the Owner's create answers 403.
- `PATCH /api/v1/settings/visibility` with `{"restrictedLevels": ["private"]}` while the default is `private` answers 422
  with the reason `restricted_default`, and an `UPDATE` of the row to the same state fails.

### R-AUTHZ-038 · The order in which a level is refused
Priority: **MVP** · Covers: quader-only

A write that sets a level is checked in this order, and the first rule that refuses answers. The forms show the reason of an option
that cannot be chosen in the same order, so that the UI never names a rule the API would not answer
([Q-AUTHZ-287](#q-authz-287--the-refusal-is-403-visibility_level_restricted-after-the-rules-that-bind-everyone), R-UI-141):

| # | Rule | Answer | The form's reason under the option |
|---|---|---|---|
| 1 | The value is a level | 422 `validation_failed`, `invalid_value` | — (the form offers only levels) |
| 2 | The container: a repository's artifacts at most its project's level, its wiki at most its artifacts (R-AUTHZ-033 rule 2) | 422 `validation_failed` with `above_project` or `above_artifacts` | "The project is internal, so this repository cannot be public." / "The wiki cannot be more open than the artifacts." |
| 3 | `public` needs an anonymous door (R-AUTHZ-033 rule 5) | 409 `public_not_allowed` | "The Helm configuration admits no request without a credential (endpoints.default.auth.anonymous)." |
| 4 | A restricted level, for a caller who is not an administrator (R-AUTHZ-037) | 403 `visibility_level_restricted` | "Only an administrator of Quader can choose this level." |
| 5 | A raised level needs a recent authentication (R-AUTHZ-033 rule 4) | 401 `reauthentication_required` | — (the UI asks to sign in again) |

- The rules that bind everyone (2, 3) come before the rule about the caller (4): an Owner is not told that an administrator could
  choose a level nobody can choose. A repository write asks for the recent authentication last, inside the write, only when every
  other rule passed (Q-AUTHZ-281).
- The operations of a project's level, its create included, declare the recent authentication (`x-quader-recent-auth`, R-API-007);
  for a project, rule 5 is therefore asked first.
  Only an administrator reaches those operations today (R-AUTHZ-037 rule 5).
- For a repository create whose absent part has no level left to take (R-AUTHZ-037 rule 3) the refusal of rule 4 comes before the
  container rules: the level it would take is never above the container.

Acceptance criteria: `TestR_AUTHZ_037_TheLevelsAWriteStores` ("the container rule comes first", "public unavailable comes before the
restriction") and the specs of `visibility-level.ts` (`R-AUTHZ-038 Public unavailable is named before the restriction, and the
project before both`).

### R-AUTHZ-004 · Repository selectors
Priority: **MVP** · Covers: IAM-020

A resource set selects repositories through a list of selector strings. A repository is covered
when any selector matches it. Every repository belongs to exactly one project and its key is unique
within the project (R-AUTHZ-026, [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-002), so
a selector names the project wherever the context does not fix it
([Q-AUTHZ-216](#q-authz-216--repository-selectors-name-the-project-in-instance-contexts-and-a-bare-key-inside-a-project)).
Project keys match `^[a-z][a-z0-9]*(?:-+[a-z0-9]+)*$` (2 to 32 characters) and repository keys `^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$` (2 to 64, INV-5), so
the characters `/`, `*`, `?`, `@` and `:` never occur in a key and make the selector kinds unambiguous.

**Instance contexts** select repositories of any project: global policies, token scopes (R-AUTHZ-013), the
system tier of CI mappings ([ci-federation.md](ci-federation.md) R-CI-013), exposure rules and host-root
bindings ([endpoints.md](endpoints.md) R-EP-006, R-EP-012) and configuration keys that name repositories.

| Selector | Example | Matches |
|---|---|---|
| Key (both parts literal) | `web/npm-internal` | That repository: repository `npm-internal` of project `web` |
| Key pattern (`*` or `?` in either part) | `web/npm-team-*`, `*/npm-remote` | Every current and future repository whose project key matches the first glob and whose key matches the second (`*` any run of characters, `?` one character; neither crosses `/`) |
| Class | `@any-local`, `@any-remote`, `@any-virtual`, `@any` | Every current and future repository of that class in every project (`@any`: every class) |
| Format filter (suffix `:<format>` on a pattern or class) | `@any-local:npm`, `*/*:npm` | As before, restricted to repositories of that format |

**Project contexts** select repositories of one project only: project policies (R-AUTHZ-026), the project tier
of CI mappings (R-CI-013), the members and the deployment target of a virtual repository
([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-017, R-REPO-021). A selector there is a bare key
(`npm-internal`), a key pattern (`npm-team-*`), a class (`@any-local`) or either with a format filter
(`@any-local:npm`, `npm-*:npm`), and it is evaluated against the repositories of the project and of no other.

- A bare key or key pattern in an instance context is refused, never read as a selector that matches nothing:
  422 `invalid_pattern` in a policy, a CI mapping and an exposure rule, 422 `invalid_scope` in a token scope
  ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-024), `scope_malformed` in the
  exchange's `scope` (R-CI-007). A selector with a `/` in a project context is refused with 422
  `invalid_pattern` (a virtual repository's member with 422 `key`): a project's objects name no
  repository of another project.
- Pattern and class selectors are dynamic: a repository created later is covered as soon as the
  replicas have picked up the change (R-AUTHZ-028), without touching the policy.
- Key selectors MUST name an existing repository when the policy is written (422 with the reason
  `unknown` otherwise; in a project context a key of another project cannot be written at all) and are
  stored by repository ID. The write binds the key to the repository the database holds in its own transaction, under a
  share lock of the policy's project and of the repository row, never through a replica's cached view of another
  moment, so a policy write and a move of the repository run one after the other: a key the project no longer holds
  is refused with the reason `unknown`, and a selector written first refuses the move (R-REPO-060). The database refuses a project
  policy's key selector on a repository of another project (SQLSTATE `AI007`); the guard locks the repository `FOR SHARE` before it reads its project, so a selector write that skipped the locks above and a move meet in either order and one is refused (Q-REPO-234). A key selector of an instance context keeps naming its repository when the repository
  moves to another project ([repositories-and-proxy.md](repositories-and-proxy.md#r-repo-060--move-a-repository-to-another-project)
  R-REPO-060) and reads back with the new project. Deleting a repository removes its key selectors (audited). A
  policy left without selectors stays stored, matches nothing and is reported with `"inert": true`. A repository
  created later under the same project and key is not covered.
- A format filter MUST name a format the server knows (422 `unknown`).
- Virtual repositories can be selected; R-AUTHZ-009 defines what a grant on one means. A key
  selector that names a virtual repository accepts only `read` and `manage`; other actions are
  rejected with 422 `action_not_allowed`. When a pattern or class selector covers
  virtual repositories, actions other than `read` and `manage` have no effect on them. A policy whose every selector names
  only virtual repositories (a key of one, or `@any-virtual`) takes no package or path pattern: each list that holds one is
  rejected with 422 `not_for_kind`, because the content of a virtual repository is decided on its members
  (R-AUTHZ-009, [Q-AUTHZ-452](#q-authz-452--a-policy-of-virtual-repositories-alone-takes-no-package-or-path-pattern)). A policy
  that names another repository as well keeps its patterns: they narrow that one.
- The same selector strings are used in token scopes (R-AUTHZ-013) and CI inline grants (R-CI-013),
  where templating may produce keys and patterns but never class selectors, and a rendered value never
  inserts a `/` (R-CI-014).

Acceptance criteria:

- A global policy grants `group:developers` `read` on `["web/npm-team-*"]`. An administrator creates local
  repository `npm-team-x` in project `web`; within `cluster.epoch_poll_interval` plus 1 s, also with Valkey
  stopped, a member of `developers` can `npm view` a package published there
  (`--registry https://quader.example.com/api/npm/web/npm-team-x/`) through any replica, without any change to the
  policy. A repository `npm-team-y` of project `mobile` is not covered.
- A global policy with the selector `*/npm-remote` covers `web/npm-remote` and `mobile/npm-remote`; one with the
  selector `npm-internal` answers 422 `invalid_pattern`, and so does a policy of project `web` with the selector
  `mobile/npm-internal`.
- Repository `npm-old` of project `web` is named by key (`web/npm-old`) in global policy `legacy`, then deleted and
  created again. `GET /api/v1/permission-policies/legacy` reports `"inert": true` and grants nothing on the new
  `web/npm-old`.

### R-AUTHZ-005 · Package-name and path patterns
Priority: **MVP** · Covers: IAM-021, PKG-NPM-003, PKG-NPM-047

A resource set narrows its repositories in two independent dimensions:

| Dimension | Matched against | Pattern syntax |
|---|---|---|
| `packages` | The normalized package name of the coordinate | Name glob: `*` any run of characters except `/`; `**` any run including `/`; `?` one character except `/`; `\` makes the next character literal, whatever it is |
| `paths` | The canonical path of the coordinate inside the repository | Path pattern: `*` any run within one segment; `**` as a whole segment, any number of segments; `?` one character within a segment; `\` as above |

Each dimension has an `include` and an `exclude` list. Matching rules:

- An omitted or empty `include` list leaves the dimension unrestricted: it matches coordinates with
  or without a value in that dimension, unless the value matches an `exclude` pattern.
- A non-empty `include` list requires the coordinate to have a value in that dimension that matches
  at least one include pattern and no exclude pattern. A coordinate that is not repository-level and
  carries no package name (a raw file outside any package) therefore never matches a resource set
  whose `packages.include` is non-empty. A repository-level coordinate, without package and path, asks
  "anywhere in this repository" and matches every resource set of a grant whose selectors cover the
  repository, whatever its patterns
  ([Q-AUTHZ-455](#q-authz-455--a-repository-level-coordinate-matches-a-resource-set-whatever-its-patterns)).
- On a format with package names, a coordinate that is not repository-level and carries no package
  name (a path the format places in no package, such as an npm scope folder) does not match a
  `packages` dimension that holds any pattern, include or exclude: nothing shows that it lies outside
  the excluded names (Q-AUTHZ-160). A raw path under `/files/` and in the items API carries the
  package and the version its format gives it, so an npm tarball is decided on its package
  ([endpoints.md](endpoints.md) R-EP-014).
- A path the format declares an answer for the repository as a whole, which names nothing the repository holds
  (`catalog.Exposure.RepositoryPaths`: Go's relayed `supported`, `latest` and tiles of the checksum database,
  [formats/go.md](formats/go.md) R-GO-014), matches as the repository-level coordinate, for a policy's grant, a token's scope and a
  CI mapping's grant alike ([Q-AUTHZ-460](#q-authz-460--a-path-that-names-nothing-the-repository-holds-matches-every-grant-of-the-repository)).
- A coordinate that is not repository-level and carries no path does not match a `paths` dimension that holds any
  pattern, include or exclude, except an include list that holds `**`, which admits every path (Q-AUTHZ-250, Q-AUTHZ-343): nothing
  shows that what it stands for lies outside the excluded paths. The
  path of a protocol request is the canonical path of the document or file it serves or writes, which the format plug-in
  states with the package (R-AUTHZ-007); a question about a package as a whole that the core asks itself (a row of a
  listing or a search, the ownership of a name, a check of R-AUTHZ-023 that names a package and no path) is decided on
  the canonical path of the package's document, the format's package-document path
  ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-029). The conformance kit fails a format whose handler
  authorizes a package without a path ([architecture.md](architecture.md) R-ARCH-010 check 13).
- Both dimensions MUST match. Exclude beats include within one resource set and nowhere else
  (R-AUTHZ-001).
- Repository-level coordinates (search, NuGet service index, repository listing) match every grant
  whose selectors cover the repository, regardless of its patterns. Results that list items are
  then filtered per item (R-AUTHZ-016), a package on the path of its package document.
- Limits: each pattern 1 to 1024 characters, at most 256 patterns per list, at most 5,000 patterns in all policies of one project
  (R-AUTHZ-021). Invalid syntax is rejected with 422 `invalid_pattern`.

Normalized package names come from the format plug-in (R-REPO-003). For the MVP formats:

| Format | Normalized name | Comparison | Pattern examples |
|---|---|---|---|
| npm | `name` or `@scope/name`, after percent-decoding (`@acme%2fui` and `@acme/ui` are one name; [npm scopes](https://docs.npmjs.com/cli/using-npm/scope)) | Exact, case-sensitive. New names are lower case by npm's rules; legacy mixed-case names in remote caches compare as stored. | `@acme/*`: every package of scope `acme`, no unscoped package. `acme-*`: unscoped names with that prefix. `*`: every unscoped package. `@*/*`: every scoped package. `**`: every package. |
| NuGet | Package ID, lower-cased as [formats/nuget.md](formats/nuget.md) normalizes IDs | Case-insensitive: patterns are stored as written and lower-cased by the same rule for comparison | `Acme.*`: `Acme.Core`, `ACME.Core.Tests`. `acme.core`: exactly that ID in any spelling. |
| Other formats | Defined on each format's spec page; until then none | — | Path patterns only |

The prefix form `Acme.*` deliberately mirrors how NuGet's public gallery describes reserved ID
prefixes ([ID prefix reservation](https://learn.microsoft.com/en-us/nuget/nuget-org/id-prefix-reservation)).

Name patterns are the recommended narrowing for package formats: one name grant covers a package's
metadata, its files, its dist-tags and its deprecation state, so the trap where a path pattern
admits the tarball but not the separately stored metadata (PKG-NPM-047) cannot arise
([formats/npm.md](formats/npm.md) relies on this). Path patterns are matched against the paths
the format plug-in reports: on a protocol route the canonical path of the document or file the route serves or writes,
so the protocol and `/files/` decide one file on one path (Q-AUTHZ-250). A path pattern that admits a package of an npm,
NuGet or OCI repository has to cover its package document and its files: `@acme/**` covers `@acme/ui` and
`@acme/ui/-/ui-1.0.0.tgz`, NuGet's `acme.core/**` covers `acme.core/index.json`,
`acme.core/.registration/index.json` and the files below `acme.core/<version>/`, and OCI's `team/app/**` covers the tags list document
`team/app/_taglist` and the items below `team/app/_tags/`, `_manifests/` and `_blobs/` (Q-OCI-140). Path patterns name packages
and folders, never a version or a file of one (Q-AUTHZ-255): a version is decided as its package, on the package document's
path, wherever it is shown, and a policy, an exposure rule, a token scope and a CI inline grant refuse a path pattern that
covers a repository whose format places it inside a package (`<name>/-/**`, `acme.core/1.0.0/**`, `team/app/_tags/v2`, a
single file of a package) with 422 `invalid_pattern` (422 `invalid_scope` for a token scope) at the pattern; a pattern the
format cannot place in a package decides on the paths it matches. A format whose packages have no document, and so no path (Debian,
the ClamAV definitions: `catalog.Facts.NoPackageDocument`), takes no path pattern that restricts: the same writers refuse every exclude
pattern and every include pattern of a list without `**` that covers such a repository, and the sentence says why and that package names
narrow instead (Q-AUTHZ-343). A write is decided on every file it writes or removes (Q-AUTHZ-256). When a policy with any path pattern, include or exclude, covers an
npm or NuGet repository, the policy API returns the warning `path_patterns_on_package_format` (R-AUTHZ-021,
Q-AUTHZ-253). NuGet stores lower-case paths (R-NUGET-005), and the path dimension of a NuGet repository is compared in
lower case, pattern and path alike, whenever the pattern was written and whatever selector brings it to the repository
(Q-AUTHZ-254): `Acme.Secret/**` excludes `acme.secret`. A policy, an exposure rule, a token scope and a CI inline grant
whose resource set covers a NuGet repository when it is written refuse a path pattern with an upper-case letter, 422
`invalid_pattern` (422 `invalid_scope` for a token scope) at the pattern, so its writer sees the pattern as it is applied
(Q-AUTHZ-253). For a token scope and a CI inline grant, these three refusals count only the repositories the caller or the token's
owner, or the mapping's saver, may read: a pattern that is wrong only for a hidden one is taken and named nowhere
([Q-AUTHZ-466](#q-authz-466--a-path-pattern-that-is-wrong-only-for-a-hidden-repository-is-taken-and-names-nothing), [Q-AUTHZ-468](#q-authz-468--the-refusal-of-a-tokens-path-pattern-counts-what-its-owner-or-the-caller-reads)).

Preconditions on coordinates:

- Paths and names MUST be canonical before evaluation. A request whose path contains `.` or `..`
  segments, empty segments, NUL or backslashes, also after one round of percent-decoding, is
  rejected with 400 before authorization runs. Decoding happens exactly once. The parser is part
  of request classification ([architecture.md](architecture.md), R-REPO-003).
- For uploads into a repository whose format has package names, the name used for authorization
  MUST be the name the content declares (npm `package.json` `name`, NuGet `.nuspec` `id`), which is
  also the name the package is indexed under. If the name derived from the request path or URL
  differs from the declared name, the upload is rejected with 400 before it is stored. This applies
  to the package protocol and to the raw file endpoint `/files/<projectKey>/<repoKey>/…` alike.

| Resource set | Coordinate | Match? |
|---|---|---|
| packages include `@acme/*` | npm `@acme/ui` | yes |
| packages include `@acme/*` | npm `@acme-tools/ui` | no |
| packages include `@acme/*`, exclude `@acme/secret-*` | npm `@acme/secret-keys` | no |
| packages include `Acme.*` | NuGet `ACME.Core` | yes |
| packages include `Acme.*` | NuGet `AcmeCore` | no |
| paths include `releases/**` | generic `releases/1.0/app.zip` | yes |
| packages include `@acme/*` | raw file `/files/web/npm-internal/readme.txt` (no package name) | no |
| packages exclude `@secret/*` | raw file `/files/web/npm-internal/@secret/x/-/x-1.0.0.tgz` (package `@secret/x`) | no |
| packages exclude `@secret/*` | raw folder `/files/web/npm-internal/@acme/` (no package name, Q-AUTHZ-160) | no |
| packages include `a\*b` (a rendered CI template) | npm `a*b` / `ab` | yes / no |
| paths exclude `@secret/**` | npm protocol: the package document of `@secret/x` (path `@secret/x`), its tarball (`@secret/x/-/x-1.0.0.tgz`) | no |
| paths exclude `@secret/**` | npm protocol: the package document of `@acme/ui` (path `@acme/ui`) | yes |
| paths exclude `@secret/**` | a coordinate that names the package `@acme/ui` and no path (Q-AUTHZ-250) | no |
| paths include `acme.core/**` | NuGet protocol: a registration leaf of `acme.core` (path `acme.core/.registration/index.json`) | yes |
| paths exclude `hidden` | a listing row `hidden@2.0.0` (path `hidden`, the package document's) | no (Q-AUTHZ-255) |
| paths exclude `hidden/-/hidden-2.0.0.tgz` | an npm repository the policy covers | refused at the save, 422 `invalid_pattern` (Q-AUTHZ-255) |
| paths exclude `acme.secret/2.0.0/**` | a NuGet repository the policy covers | refused at the save, 422 `invalid_pattern` |
| paths include `pool/main/**` | a Debian repository the policy covers | refused at the save, 422 `invalid_pattern` (Q-AUTHZ-343) |
| paths include `**` | a Debian package `hello` (no path) | yes (Q-AUTHZ-343) |
| no include lists | anything in the selected repositories | yes |

Acceptance criteria:

- A policy grants `read` on `web/npm-internal` with `packages.include: ["@acme/*"]`. `npm view
  @acme/ui` and `npm install @acme/ui` succeed; `npm view @other/ui` gets `E404`.
- A policy grants `read` on `web/nuget-internal` with `packages.include: ["Acme.*"]`.
  `dotnet add package acme.core --source
  https://quader.example.com/api/nuget/web/nuget-internal/v3/index.json` succeeds.
- A policy grants `read` and `deploy` on `web/npm-internal` with `paths.exclude: ["@secret/**"]`. `npm view @secret/x`
  and the download of its tarball get `E404` through the protocol as through `/files/`, and `npm publish` of
  `@secret/x` gets `E403`; `npm install @acme/ui` succeeds. With `paths.include: ["@acme/**"]`
  instead, `npm install @acme/ui` succeeds and `npm view @other/ui` gets `E404`; the same holds for a token whose scope
  carries the pattern, and for NuGet's flat container, registrations, search and push
  (npm: kit check 13 and `TestR_AUTHZ_005_APathPatternDecidesAPackageOnItsPath`; NuGet:
  `TestR_AUTHZ_005_PathPatternsDecideTheNuGetProtocolOnCanonicalPaths`).
- A policy whose `paths.exclude` holds `hidden/-/hidden-2.0.0.tgz` and whose selectors cover an npm repository is refused at the
  save with 422 `invalid_pattern` at that pattern and a sentence that names the package's path `hidden`; `hidden` itself is taken,
  and hides the package with every version. The same holds for `acme.secret/2.0.0/**` on NuGet, `team/app/_tags/v2` on OCI, an
  exposure rule, a token scope (422 `invalid_scope`) and a CI inline grant
  (`TestR_AUTHZ_005_APathPatternInsideAPackageIsRefusedAtTheSave`, `TestR_AUTHZ_005_EveryFormatTellsAPatternInsideAPackage`).
- A write is decided on every file it writes or removes: a grant whose decision refuses one of them refuses the whole write and
  stores or removes nothing, and so does a removal whose version folder holds a file the route does not name that the caller
  may not delete (Q-AUTHZ-256, Q-AUTHZ-257; `TestR_AUTHZ_005_AnNpmRemovalIsRefusedWholeWhenTheCallerMayNotDeleteOneOfItsFiles`,
  `TestR_NUGET_013_ADeleteThatWouldRemoveAFileTheCallerMayNotDeleteIsRefusedWhole`).
- `curl -X PUT --data-binary @evil-1.0.0.tgz
  https://quader.example.com/files/web/npm-internal/@acme/ui/-/ui-9.9.9.tgz` with a tarball whose
  `package.json` names `@other/evil` answers 400 and stores nothing.
- `GET /files/web/npm-internal/%2e%2e/secret` answers 400.

### R-AUTHZ-006 · Repository actions
Priority: **MVP** · Covers: IAM-022

| Action | Local repository | Remote repository | Virtual repository |
|---|---|---|---|
| `read` | Download files; read package metadata and version lists; appear in search results and listings; read item details | Serve cached content; fetch uncached content when `cacheFillAction` is `read` (R-AUTHZ-008) | Use the repository as an endpoint (R-AUTHZ-009) |
| `annotate` | Descriptive metadata that does not change what a client resolves or installs: set and remove item properties ([storage.md](storage.md) R-STOR-020), and properties at deploy besides `deploy` (R-STOR-009) | Set and remove item properties on cached content | No effect: a virtual repository's properties are read only (`422 not_applicable`) |
| `deploy` | Create content that does not exist yet (a new file, a new package version), and change metadata that steers resolution: npm dist-tags and deprecation, NuGet relist | Fetch uncached content when `cacheFillAction` is `deploy` (R-AUTHZ-008) | No effect (writes are checked on the target, R-AUTHZ-009) |
| `overwrite` | Replace an existing file with different bytes; needed together with `deploy` | No effect | No effect |
| `delete` | Delete files, versions and whole packages (npm unpublish, NuGet delete) | Evict cached content | No effect |
| `manage` | Repository-scoped administration of content: package ownership (R-AUTHZ-019), metadata recalculation, the permanent removal from the trash can (R-STOR-023), effective permissions of items (R-AUTHZ-024); in an entry of a project's policy also the management of that policy's entries (R-AUTHZ-025) | Same, plus invalidating cached metadata, the delivery rules, the decision of requests for an allow, the discard of what was examined, and downloads ahead of a client beyond one delivered version ([remote-curation.md](remote-curation.md) R-CUR-005) | Invalidate the merged-metadata cache of the virtual repository |

Dist-tags, deprecation and relisting need `deploy`, not `annotate`: moving `latest`, deprecating a
version or relisting one changes what `npm install` or NuGet's version selection picks, which is a
release decision ([formats/npm.md](formats/npm.md) takes the same position for npm). In a format whose published versions are fixed (Cargo, npm,
NuGet, pub, PyPI) the marks of a version that is a copy of an upstream's (its yank or retraction, its deprecation, its listing) take `manage`
beside the action the tables below name
([Q-REPO-233980](repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it)).

Repository configuration (creating, changing and deleting repositories) is not a repository action;
it needs a system role (R-AUTHZ-010, R-AUTHZ-012) or the role `owner` in the repository's project (R-AUTHZ-026).

Compound operations:

| Operation | Required |
|---|---|
| Upload to a path that holds nothing | `deploy` |
| Upload to an existing path, identical SHA-256 | `deploy` (nothing changes; the format may still refuse the duplicate, as npm does for existing versions) |
| Upload to an existing path, different content | `deploy` and `overwrite`; formats with immutable versions refuse regardless of `overwrite` ([formats/npm.md](formats/npm.md), [formats/nuget.md](formats/nuget.md)) |
| Delete | `delete` |
| Copy A → B (P1) | `read` on A; `deploy` on B, plus `overwrite` on B if the target exists |
| Move A → B (P1) | `read` and `delete` on A; `deploy` on B, plus `overwrite` on B if the target exists |

Acceptance criteria:

- With `read` and `deploy` but not `overwrite` on generic repository `files-internal`,
  `curl -T app.zip https://quader.example.com/files/web/files-internal/releases/app.zip` succeeds the
  first time, succeeds again with the same bytes, and answers 403 with different bytes.
- With `delete` but not `deploy` on `npm-internal`, `npm unpublish @acme/ui@1.0.0` succeeds and
  `npm publish` answers 403.

### R-AUTHZ-007 · Action map for npm, NuGet and OCI operations
Priority: **MVP** · Covers: PKG-NUGET-019, PKG-NUGET-022, PKG-NPM-015, PKG-NPM-019, PKG-NPM-021

The format plug-in turns each protocol request into a coordinate and its required actions. This
table is the authorization contract for the MVP formats; protocol details are on
[formats/npm.md](formats/npm.md) and [formats/nuget.md](formats/nuget.md), and new formats add
their table on their own spec page following the same rules. "Ownership" marks operations that
also pass the ownership check of R-AUTHZ-018; "shadowing check" marks operations that also pass the
check of [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-048 when they give a local
repository the first version of a name (see "First version of a name" below).

npm:

| Client operation | Coordinate | Actions | Ownership |
|---|---|---|---|
| `npm view`, `npm install`: package document, version document, dist-tags | name; path `<name>`, the package document they are part of; each version listed as the package (Q-AUTHZ-255) | `read` | — |
| Tarball download | name; the tarball's path `<name>/-/<file>` | `read` | — |
| `npm publish` of a new version (with its dist-tag) | name; path `<name>` before the body is read, the tarball's path once the body names the version, and the provenance bundle's path `<name>/-/<base>-<version>.sigstore` when the body attaches one (Q-AUTHZ-256) | `deploy`; for the first version of the name in the repository also the shadowing check | yes |
| `npm publish` of an existing version | name | refused by the format (immutable versions) | — |
| `npm unpublish name@version`, `npm unpublish name` | name; path `<name>`, the tarball's and the bundle's path of every version it removes, and the tarball's path for the tarball `DELETE` (Q-AUTHZ-256) | `delete` | yes |
| `npm dist-tag add` / `rm` | name; path `<name>` | `deploy` | yes |
| `npm deprecate` | name; path `<name>` | `deploy` | yes |
| `npm search` | repository level; results filtered per name, on the path `<name>` | `read` | — |
| npm metadata recalculation | repository level | `manage` | — |
| `npm whoami` | none | an authenticated subject who can read the repository (Q-AUTHZ-167) | — |

The npm package document is written by two requests, and the path says which. The revisioned `PUT
{name}/-rev/{rev}` (the first request of `npm unpublish name@version`) removes the versions its
document lacks and needs `delete`; the dist-tags in that document are not a write of tags, they
follow the rule of an unpublish ([formats/npm.md](formats/npm.md) R-NPM-017). Dist-tag writes have
their own endpoints and need `deploy`. The unrevisioned `PUT {name}` is a publish (`deploy`);
without an attachment it is the metadata update of `npm deprecate`, which needs `deploy` on each version
it changes (Q-AUTHZ-166).

NuGet:

| Client operation | Coordinate | Actions | Ownership |
|---|---|---|---|
| Service index | repository level | `read` | — |
| Flat container (version list, package download), registrations | ID; the canonical path of the document or file (R-NUGET-005): `{id}/index.json`, `{id}/{version}/{file}`, and `{id}/.registration/index.json` for every registration document; each version listed as the package (Q-AUTHZ-255) | `read` | — |
| Search, autocomplete | repository level; results filtered per ID and version, on the path of its version list `{id}/index.json` | `read` | — |
| `dotnet nuget push` of a new version | ID; the paths of the version's `.nupkg` and of the generated `.nuspec` (Q-AUTHZ-256) | `deploy`; for the first version of the ID in the repository also the shadowing check | yes |
| Push of an existing, deleted or moved-away version | ID | refused by the format (immutable versions with tombstones, [formats/nuget.md](formats/nuget.md) R-NUGET-006) | — |
| `dotnet nuget delete` | ID; the path of the version's `.nupkg`, and in deleteMode `delete` also of its `.nuspec` and `.snupkg` (Q-AUTHZ-256) | `delete`, whether the repository deletes or unlists | yes |
| Relist | ID; the path of the version's `.nupkg` | `deploy` | yes |
| Symbol package push | ID; the path of the version's `.snupkg` | `deploy` | yes |

The NuGet API key header carries a credential (INV-8) and plays no further part in authorization.

OCI (P1; the coordinate is the repository, the image name as the package and, for a tag, the tag as the version; protocol details on
[formats/oci.md](formats/oci.md) R-OCI-006). The last column is the action of the distribution token protocol a registry token must
grant for the operation: the token service grants it by the coarse check of the row's action, and the grant is a ceiling only, every
request is decided again (R-OCI-005, Q-OCI-6):

| Client operation | Coordinate | Actions | Ownership | Token scope action |
|---|---|---|---|---|
| Version check `/v2/` | none | a valid credential, or none (answered 401) | — | — |
| Catalog | repository level; results filtered per name | `read` | — | `registry:catalog:*` |
| Manifest or blob `GET`/`HEAD`, tags list, referrers | name (and tag) | `read`; a remote fill also its `cacheFillAction` (R-AUTHZ-008) | — | `pull` |
| Start, continue, finish, query or cancel a blob upload | name | `deploy` | yes | `push` |
| Mount a blob from another name | target name; source repository and name | `deploy` on the target, `read` on the source | yes (target) | `push` on the target, `pull` on the source |
| Push a manifest by digest, or under a tag that does not exist or already points at the same digest | name, tag | `deploy`; for the first version of the name in the repository also the shadowing check | yes | `push` |
| Push a manifest under a tag that points at another digest | name, tag | `deploy` and `overwrite` | yes | `push` |
| `DELETE` a tag, a manifest or a blob | name | `delete` | yes | `delete` |

The rows of the OCI table that a kit case reaches (the pull, the manifest push, the delete of a tag, of a manifest and of a blob, and
the start, state, chunk and cancel of an upload session) are check 13 of the kit, as for every format (below); the state, a chunk, the
finish and the cancel of a session are decided by the route's action before the handler, which check 13 holds in the route table.
`TestR_AUTHZ_007_OCIActionMap` holds the rest against two replicas: the version check, the catalog, a session that belongs to its
starter and its finish, the mount, the moved tag's `overwrite`, the token service's scope action of each row and ownership. A row the format does not serve yet answers its `501` until the handler of the row is built.

The path in the coordinate column is what a grant's, a token scope's and an exposure rule's path patterns are matched
against (R-AUTHZ-005): the canonical path of the document or file the operation serves or writes, as the format's
classification reports it ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-003), so the protocol decides a
file on the path `/files/` decides it on. An operation on the package as a whole is decided on its package document's
path. A new format's table names the path of every row ([architecture.md](architecture.md) R-ARCH-010 check 13 fails a
handler that authorizes a package without one, Q-AUTHZ-250).

**Per-format notes and tests (E3.4).** The row of a protocol route is check 13 of the conformance kit for every format
([architecture.md](architecture.md) R-ARCH-010, Q-AUTHZ-425): the route is decided with the action of its row (its kind's
action, or the one the fixture's `Actions` names with the reason), every target its handler hands the decision point asks that
action or an extra one the fixture states, and the same request with that decision refused answers the decision point's
refusal (404 for `read`, 403 for any other), a change raising no revision. The dispatcher's coarse check, which decides the
route's action on the repository before the handler runs, is `TestR_ARCH_005_TheRequestPathOfTheDispatcher`; what a grant
lets a principal do is the decision point's own tests. Ownership and the shadowing check have their own tests (R-AUTHZ-018,
R-REPO-048). A row that does not apply to a format, or that the format does not serve yet, is recorded here:

| Row | npm | NuGet |
|---|---|---|
| Dist-tag add and remove, deprecate | applies | not applicable: NuGet has neither dist-tags nor deprecation |
| Search | applies: `read`, every name decided for the caller before it is counted (R-NPM-037, `TestR_NPM_037_TheQualifiersAndTheBoundsOfASearch`); the routes of what npm defines and Quader does not implement are decided with `read` (R-NPM-043, the fixture's `Actions`) | applies |
| Autocomplete | not applicable | applies: `read`, filtered as the search (R-NUGET-011, `TestR_NUGET_011_AutocompleteCompletesIDsAndListsVersions`) |
| Metadata recalculation | applies: `manage` on a local repository, the job `npm-reindex` (R-REPO-016, R-NPM-035); a remote or a virtual answers `422 not_applicable` | no row in the NuGet table; the NuGet reindex (R-NUGET-025) is covered by R-REPO-016 |
| `npm whoami` (and `npm ping`) | applies: an authenticated subject who may read the repository (Q-AUTHZ-167, `TestR_NPM_019_WhoamiAndPing`) | not applicable |
| Unlist, relist, symbol package push | not applicable | applies; the delete row is tested in a repository of each `deleteMode` |
| Push of an existing, deleted or moved-away version | applies: 409 `npm_version_exists` (`TestR_NPM_007_OnCommitRefusals`) | applies: 409 `nuget_version_exists`, `nuget_version_deleted` (`TestR_NUGET_006_*`); the `reserved` tombstone of a restore answers 409 `nuget_version_reserved`; a moved-away version arrives with P1 operations |

**First version of a name.** A write that gives a local repository the first version of a name
passes the shadowing check of [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-048 in
addition to its actions and to ownership, whatever the repository's `packageOwnership`. When a
remote member of a virtual repository that contains the local repository serves the name, the
write also needs `manage` on the coordinate, `content:bypass`, or a manual namespace claim of the
local repository that covers the name (R-REPO-023); otherwise it gets 403 `shadows_remote_package`
(audit reason `deny.shadowing`, R-AUTHZ-029), and nothing is stored. While a remote member cannot
be asked, a caller without `manage` or `content:bypass` gets 503 `shadow_check_unavailable`
instead. Later versions of a name of which the repository already holds a version of its own, no copy of a fetched one, and names any namespace claim of
the repository covers, are never checked. A namespace claim is not package ownership:
pre-assigning owners (R-AUTHZ-019) does not satisfy the check. From P1 the same applies to copy,
move and trash-can restore targets ([storage.md](storage.md) R-STOR-019, R-STOR-023); those
operations report a refusal per item. A symbol package push runs the check only for a version that is a copy of a fetched one, because
its version must already exist ([formats/nuget.md](formats/nuget.md) R-NUGET-020).

Raw file access through `/files/<projectKey>/<repoKey>/<path>` maps `GET`/`HEAD` to `read`, `PUT` to `deploy`
(plus `overwrite` when the path exists with different content) and `DELETE` to `delete`. In a
repository whose format has package names, the format plug-in classifies the path, so name
patterns and ownership apply to raw requests exactly as to protocol requests (R-AUTHZ-005).

Acceptance criteria:

- With `read` and `annotate` but not `deploy` on `@acme/ui`, `npm dist-tag add @acme/ui@1.2.0
  stable` gets `E403`. With `read` and `deploy`, the same command and `npm publish --tag next` of
  1.3.0 both succeed.
- With `deploy` but not `delete` on `nuget-internal`, `dotnet nuget delete Acme.Core 1.0.0
  --source https://quader.example.com/api/nuget/web/nuget-internal/v3/index.json --api-key
  "$QUADER_TOKEN" --non-interactive` answers 403.
- A user with `read` only on `Acme.*` in `nuget-internal` gets search results without any ID
  outside `acme.*`, and the total hit count counts only those.

**Ansible Galaxy.** The table of [formats/ansible.md](formats/ansible.md) R-ANS-007 follows the same rules: discovery, collection,
version list, version, download and import task are `read` (the package and the archive path); `POST v3/artifacts/collections/` and an
upload through `/files/` are `deploy` on `<ns>.<name>` and the archive path with ownership and the shadowing check of a first publish;
the role routes are `read` on the repository, because a role document has no package name a grant can name; the removal of a version is
`delete` and the clearing of a tombstone `manage`. The protocol rows are check 13 of the kit, the import task among them (a content case
of Ansible's fixture); `TestR_AUTHZ_007_AnsibleActionMap` holds the import task list, the removal through `/files/` and the management
API's rows.

**Terraform.** The table of [formats/terraform.md](formats/terraform.md) R-TF-010 follows the same rules. The discovery document is
`read` of the repository on the path `.well-known/terraform.json`; a module's version list is `read` of `<ns>/<name>/<system>` on its
document `modules/<ns>/<name>/<system>/versions`, each version listed as the package (Q-AUTHZ-255); the download answer and the archive
are `read` of the version on `modules/<ns>/<name>/<system>/<version>/download` and `…/archive.<type>`. `PUT upload/modules/…` is
`deploy` of the version on the archive's path, with the ownership of `<ns>/<name>/<system>` (the namespace rule of R-AUTHZ-018 with the
separator `/`) and the shadowing check of a first publish. A version is removed through the management API's delete of its folder or
archive (`delete`). The protocol rows are check 13 of the kit.

### R-AUTHZ-008 · Remote repositories: who may populate the cache
Priority: **MVP** · Covers: IAM-023, PKG-NPM-038, PKG-NUGET-019

Every remote repository carries the setting `cacheFillAction` (a field of the remote repository in
[repositories-and-proxy.md](repositories-and-proxy.md)): `read` or `deploy`. The populate check of
the remote request path (R-REPO-025, step 9) is this setting.

- Serving cached content needs `read`.
- Fetching a path that is not in the cache, and refreshing a cached metadata document whose cache
  period has expired, need `read` plus the action named by `cacheFillAction`. Both count as
  populating: a refreshed document advertises versions whose files a read-only caller could not
  fetch.
- The action `cacheFillAction` names is asked of the caller's own rights. The ceiling of an endpoint with exposure rules and of a
  Bastion's distribution has decided the read of the same package and path and is not asked again: the client writes nothing
  ([Q-AUTHZ-15390](#q-authz-15390--the-action-of-cachefillaction-is-asked-of-what-the-caller-holds)).
- A caller who may read but not populate gets what the cache holds, but for a Go version the policy `require` holds back at Go's own addresses until it
  is verified ([formats/go.md](formats/go.md) Q-GO-5321, the same 403). A direct request for an
  uncached path answers 403 `populate_not_permitted` (the caller may read the repository, so 403
  reveals nothing, R-AUTHZ-016). An expired metadata document is served as it is, without
  contacting the upstream. Through a virtual repository the member counts as a miss, and npm
  restricts the remote member's document to versions whose tarballs are cached
  ([formats/npm.md](formats/npm.md)). Only populating requests record negative-cache entries.
- The `read` is asked by what the fill stores: a file is an artifact on every route, a document keeps the route's kind
  ([architecture.md](architecture.md) Q-ARCH-149870; unit `TestR_AUTHZ_008_AFillOfAFileIsDecidedAsAnArtifact`). A probe's populate is
  asked on the file it would fetch, by that file's class (unit `TestR_REPO_065_AProbeIsAskedAsTheReadOfItsFirstFile`).
- Evicting cached content needs `delete`; invalidating cached metadata needs `manage`.
- **A mirror populates as the system.** A remote in mode `mirror` fills its cache in background passes without a caller
  ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-053): the decision to mirror is the populate decision, so
  setting the mode needs `repositories:write-config` (Q-REPO-142), and each fill writes the populate event with the system
  as actor and `reason: mirror` (Q-REPO-145). `cacheFillAction` keeps applying to clients.
- **A probe's background download populates for its caller, recorded as the system.** A request that names exactly one version or
  file without fetching it may start the download of that version in the background
  ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-065): only when the probe's caller may populate the repository
  (this check, asked as a question and audited nowhere). The download's fills write the populate event with
  `system:background-download` as actor and `reason: background-download` (Q-REPO-366); the caller is named in the usage store.
- **A download ahead of a client populates as the system, for the person who started it.** A person starts a download into a remote's
  cache through the management API ([remote-curation.md](remote-curation.md) R-CUR-010): an explicit `POST`, which a session sends only with its CSRF token
  (R-API-006), run by a worker. The refusal of the session cookie below guards the data path against a link or an image that makes a
  browser fill a cache; it does not apply to this act. One version the rules deliver needs the person's own `read` and the action of
  `cacheFillAction` and the endpoint's `cache_fill` (this check without the cookie's refusal); a version the rules do not deliver,
  every version and a sub-section need `manage` (R-CUR-005). The fills write the populate event with `system:background-download` as
  actor and the reason `download-ahead`; the person is named in the queue row and in `remote.download.started` (Q-CUR-17).
- **A screen's renewal of a stored page populates as the system.** A person's package or version screen of a remote
  renews the pages of the package and the version the remote stores past their period ([repositories-and-proxy.md](repositories-and-proxy.md)
  Q-REPO-625) when the reader passes this check without the cookie's refusal
  ([Q-REPO-626](repositories-and-proxy.md#q-repo-626--a-screens-refresh-asks-the-remotes-populate-check-without-the-session-cookies-refusal)):
  it brings in nothing the remote does not already store, so the refusal below has nothing to guard. The fill writes the populate
  event with `system:mirror` as actor and `reason: mirror`.
- **The shadowing check populates as the system, and names who asked.** Before a first upload, a copy, a restore and a change of what
  a virtual repository lists, the check fetches or renews the index of a remote member that says whether its upstream has the package
  ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-048): the configuration that puts the remote beside the local
  repository is the populate decision, whatever `cacheFillAction` says. The fill writes the populate event with `system:mirror` as actor
  and `reason: shadow-check`; `askedBy` and `askedById` name who made the upload or the change, and the event carries the trace ID of their
  request, which a copy or a restore run as a job does not have. Questions for one index that run together are one request, and its
  event names the one whose question made it (unit `TestR_AUTHZ_008_AnIndexTheCheckHasStoredNamesWhoAsked`).
- **The image scanning's database populates as the system.** The task `vuln-sync-trivy-db` makes the database's repository hold the
  layer without a caller ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-044, [repositories-and-proxy.md](repositories-and-proxy.md)
  R-REPO-070): the decision to scan images is the populate decision, and each fill writes the populate event with
  `system:image-database` as actor and `reason: image-database` (R-AUTHZ-002). The scanner's pull, `system:vuln-scanner-trivy`, never
  populates: `MayPopulate` refuses every system subject, so a remote answers it from what it holds and a layer it lacks is
  `populate_not_permitted` (R-AUTHZ-015).
- **A document of many names is filled on the repository.** A format may ask the check of a path it places in no package on the
  repository level (`formats.Request.WithRepositoryFill`): a Conda subdir's index and its shards, a Helm remote's index, an Ansible
  remote's API root, role lookup and role search, asked by a caller whose read depends on the name, whose grants match no such path; a virtual repository's plan of a path the format classifies `NameFiltered` decides its
  remote members' fill so too (R-AUTHZ-009 rule 2). Every refusal above still applies; the fill is recorded at the path, and what the caller is
  served stays the names it reads ([formats/conda.md](formats/conda.md)
  [Q-CONDA-68](formats/conda.md#q-conda-68--a-caller-whose-read-depends-on-the-name-fills-a-remotes-indexes-and-shards-when-it-may-fill-the-remote-anywhere),
  [formats/helm.md](formats/helm.md#q-helm-43--a-caller-whose-grants-name-charts-reads-the-index-of-those-charts) Q-HELM-43,
  [formats/ansible.md](formats/ansible.md#q-ans-168--a-caller-whose-grants-name-roles-or-collections-reads-a-remotes-api-root-role-lookup-and-role-search) Q-ANS-168).
- Remote repositories never accept uploads, whatever the grants
  ([repositories-and-proxy.md](repositories-and-proxy.md)).
- **No populating through the session cookie.** A request authenticated by the session cookie
  ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-001) MUST NOT pass the
  populate check: it gets what the cache holds, exactly like a caller without the populate action.
  The cookie accompanies top-level navigations from other sites and same-origin image loads, so a
  link or a README image could otherwise make an administrator's browser bring an
  attacker-chosen package into a frozen mirror. Package clients authenticate with tokens and are
  not affected; the UI shows cached content only.
- **No populating for an anonymous caller through a Bastion** ([bastion.md](bastion.md)
  [Q-BAS-531](bastion.md#q-bas-531--an-anonymous-caller-through-a-bastion-reads-what-a-remote-holds-and-never-fills-it)). A request a
  Bastion forwarded for a caller without a credential (the subject carries the Bastion, R-AUTHZ-043) MUST NOT pass the populate check,
  whatever the repository's level and `cacheFillAction` say: it gets what the cache holds, exactly like a caller without the populate
  action. A Bastion faces the internet, and a fill there would let anyone spend the installation's upstream requests and its quota at
  the upstream (Docker Hub's pull limit). A caller with a token through a Bastion populates as at the main installation's own door;
  a mirror's passes and a download ahead (R-CUR-010) fill for anonymous readers too.
- **Public populating is flagged.** A read by a visibility level passes the populate check like a read by a grant
  (R-AUTHZ-035), at the main installation's own door. When a write sets the artifacts of a remote repository whose `cacheFillAction` is `read` to `public`, or
  sets `cacheFillAction: read` on a remote repository whose artifacts are `public`, the repository API saves it and
  returns the warning `public_populates_remote`: every caller on the network can then make Quader download arbitrary
  upstream packages, and the warning makes that visible when the repository is opened
  ([Q-AUTHZ-278](#q-authz-278--a-public-remote-repository-is-filled-by-anonymous-callers-and-the-write-that-opens-it-warns)).
- **One check, asked two ways.** The check is `MayPopulate` of R-AUTHZ-015: the session cookie,
  an endpoint with `cache_fill: false` ([endpoints.md](endpoints.md) R-EP-019) and the anonymous caller through a Bastion refuse first, then
  `read` and the action of `cacheFillAction`; a `cacheFillAction` that names neither refuses. The
  endpoint's setting travels in the subject with the endpoint's name (Q-AUTHZ-153). Where a refusal
  is answered from the cache (an expired document served stale, a virtual member counted as a
  miss) the check is a question and nothing is audited; where the request has nothing to serve,
  the refusal is 403 `populate_not_permitted` and is audited like a refused write (`deny.populate`,
  R-AUTHZ-029), whatever `authz.audit.reads` says.

Reasoning (decided in Q-AUTHZ-4): the default is `read`. Requiring a write-type action for every
fetch is the most frequent reason why one developer gets a package and another gets 404 from the
same proxy, and it forces administrators to hand out `deploy` on repositories nobody can deploy to.
`deploy` remains available for frozen mirrors: only principals given `deploy` (for example release
CI jobs) bring new third-party packages into the organization, and everyone else reads what is
already cached.

Configuration (per remote repository, through the repository API):

```json
{ "cacheFillAction": "read" }
```

`"read"` is the default for every new remote repository; `"deploy"` is the frozen-mirror mode and is
chosen per repository.

Acceptance criteria:

- Remote `npmjs` with `cacheFillAction: read`, Bob holds `read` on it: `npm view left-pad
  --registry https://quader.example.com/api/npm/web/npmjs/` succeeds with an empty cache.
- The same remote switched to `deploy`, Bob holds `read` only: `npm view is-odd` for a package
  not yet cached gets `E403` directly on `npmjs`, and `E404` through `npm-all`, and the outbound
  request log shows no upstream request. After a principal with `deploy` has fetched it, Bob's
  command succeeds.
- With `cacheFillAction: deploy`, Bob's request for a cached document that expired 10 minutes ago is
  answered from the cache, and no upstream request is made.
- Carol holds `read` and `deploy` on `npmjs` with `cacheFillAction: deploy`. `GET
  /api/npm/web/npmjs/is-odd` for the uncached package, carrying only Carol's session cookie, answers
  403 `populate_not_permitted`, and the test upstream records no request. The same request with
  Carol's personal access token fetches the package.
- Unit (`TestR_AUTHZ_008_R_BAS_094_AnAnonymousCallerThroughABastionNeverPopulates` in
  [bastion_populate_test.go](../../internal/authz/bastion_populate_test.go), milliseconds, an index of two repositories): on a public
  remote that fills on read and that a Bastion distributes, the anonymous caller through the Bastion reads, is refused the populate
  check (`403 populate_not_permitted` with nothing cached) and reads a virtual repository's remote member from its cache only; the
  anonymous caller at the main installation's door and a token holder through the Bastion populate.
- Unit (`TestR_EP_019_ACallerWhoMayDeployFillsOnAnEndpointWithRules` and its neighbours in
  [populate_ceiling_test.go](../../internal/authz/populate_ceiling_test.go)): on the default endpoint, on one with exposure rules and through
  a Bastion the same callers fill a remote with `cacheFillAction: deploy`; `deploy` itself stays refused on the latter two.
- In the `public` project `web`, a merge patch `{"visibility": {"artifacts": "public"}}` on `npmjs` (`cacheFillAction:
  read`) answers 200 with `"warnings": ["public_populates_remote"]`; the same patch on a remote repository with
  `cacheFillAction: deploy` answers 200 without that warning.

### R-AUTHZ-009 · Virtual repositories
Priority: **MVP** · Covers: IAM-024, PKG-NPM-042, PKG-NPM-045, PKG-NUGET-027

1. **Endpoint gate.** Every request addressed to a virtual repository requires `read` on the
   virtual repository itself. Without it, the request is refused before any member is consulted.
2. **Reads are decided per member.** During resolution (R-REPO-019 in
   [repositories-and-proxy.md](repositories-and-proxy.md)), a member is consulted only if the
   subject holds `read` on the member for that coordinate. Members the subject cannot read are
   skipped silently. Nested virtual repositories (P1) apply rule 1 at each level: a member reached through nested virtual
   repositories is consulted only if the subject holds `read` on each of them as a read through the addressed repository, on the
   path of the member's first occurrence in the expansion (built: `nestedGateRefuses` of [decide.go](../../internal/authz/decide.go)
   over the chains of [index.go](../../internal/authz/index.go);
   [repositories-and-proxy.md](repositories-and-proxy.md#q-repo-588--a-request-passes-every-virtual-repository-on-its-members-chain) Q-REPO-588).
   A listing's read scope states these gates as a single read does, in its shape and in its compiled rows
   ([Q-AUTHZ-25210](#q-authz-25210--a-read-scope-states-the-gate-of-every-nested-virtual-repository)).
   A token scope that admits `read` on the virtual repository admits these member reads for the
   request that went through it (R-AUTHZ-013, Q-AUTHZ-163), its package patterns read in the member's names
   ([formats/oci.md](formats/oci.md#q-oci-29060--a-rule-of-a-virtual-repository-is-read-in-the-names-of-the-member-it-decides) Q-OCI-29060). A member of the project `upstream` is decided the same way, on its
   own level and the grants that name it (R-AUTHZ-041). A document of many names that the format filters by name for the caller
   (a Conda subdir's index, a Cargo search, a Helm index, an Ansible remote's API root, role lookup and role search; its `Classify` says
   `formats.PathInfo.NameFiltered`) has each member's read and fill of a
   path in no package decided anywhere in the member (R-AUTHZ-005), in the request's plan and in the resolution explanation alike: a
   grant by name matches no such path, and the format shows of each member the names the caller reads there, as the member does
   directly ([Q-AUTHZ-456](#q-authz-456--a-virtuals-member-is-decided-anywhere-in-it-for-a-document-the-format-filters-by-name)).
   A NuGet symbol key names no package either, but each local file it leads to does: the request plans the local members anywhere and
   decides each file on its version, while the explanation decides the key's path ([formats/nuget.md](formats/nuget.md) R-NUGET-022).
3. **Fetching through a virtual repository** is checked on the remote member with that member's
   `cacheFillAction` (R-AUTHZ-008).
4. **Merged metadata** (npm package documents, NuGet registrations, search results) MUST be built
   only from members, and items, the subject may read. A cached merged document (R-REPO-020) MUST
   NOT be served to a subject whose set of readable members for that package differs from the set
   it was built for. Pin rules and namespace claims (R-REPO-023) are applied independently of the
   caller's permissions, so a caller who cannot read an internal package gets 404 rather than a
   public package of the same name. A listing of the members' rows for the virtual repository (a
   merged search) decides each row as a read through it, so its exposure (Q-EP-11) and the lift of
   rule 2 apply as they do to its documents (Q-AUTHZ-168).
   A format whose merged index is one signed file for every caller (the Debian format, Q-DEB-19) raises the gate for
   that file: it needs `read` without package restriction on every member (R-DEB-027), because rule 2 cannot
   apply to a file that is not built per caller. A caller who lacks it gets 403 `deb_members_unreadable`, an anonymous
   caller 401 (rule 6).
   The Terraform format (formats/terraform.md R-TF-020) decides the discovery document of a virtual repository as a read of the
   virtual repository alone: it names the services and no member's package. Its network mirror decides a provider's documents and
   zips as a read of the origin address `<hostname>/<ns>/<type>` on the virtual repository, then plans the members for that name and,
   for a host bound to the virtual repository or to a local member, for the local name `<ns>/<type>`, so rule 2 applies to each member
   under the name it holds the provider by.
5. **Writes through a virtual repository** go to its deploy target (R-REPO-021 in
   [repositories-and-proxy.md](repositories-and-proxy.md)). Actions and ownership are checked on
   that target with the same coordinate, and the gate of rule 1 applies as well. Grants of
   `annotate`, `deploy`, `overwrite` or `delete` on the virtual repository itself have no effect. Without a target the write is
   refused for every caller; one past the gate with a credential gets 405 `no_deploy_target` (R-AUTHZ-016).
6. **Anonymous callers** may use a virtual repository only if the artifacts of the virtual repository and of every
   member, recursively, are `public` (R-AUTHZ-033). Otherwise every anonymous request through
   it gets 401. The client then retries with its configured credentials and sees the full view,
   instead of an incomplete merge that it cannot tell apart from the real one.
7. A virtual repository appears in repository listings and in client setup instructions only for
   subjects holding `read` on it.
8. **Unreadable members stay invisible.** Content that exists only in members the subject cannot
   read is answered through the virtual repository exactly like missing content (404), whatever
   `hideExistence` says for the virtual repository or the member (R-AUTHZ-017). The subject was
   never entitled to consult those members (rule 2), so their content does not exist for it.

This deliberately differs from the catalog, where a virtual repository has no permissions of its
own (IAM-024). Policies MAY name virtual repositories by key, by pattern and by class
(R-AUTHZ-004), and a project role covers them like every repository of its project (R-AUTHZ-026), restricted to `read` (the gate) and `manage` (metadata cache invalidation); the
catalog leaves open whether a policy may hold a virtual repository key, and Quader allows it. The
gate lets administrators decide which aggregated endpoints a group uses, at the cost of one extra
selector (`@any-virtual:npm` covers all npm virtual repositories). A virtual repository's members are repositories of
its own project and of the built-in project `upstream` ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-017,
R-REPO-071), so a gate and its members are decided within one project, or across the line to `upstream` and nowhere else.
Because content is always decided on the member, rearranging the members of a virtual repository never exposes content to
someone who could not read it directly, a member of `upstream` included. The gate of rule 1 is decided on the virtual repository
with no package and no path, so a package or path pattern narrows nothing on a policy that names only virtual repositories: such a
policy is refused (R-AUTHZ-004), and a limit to some packages or paths belongs on a policy of the members
([Q-AUTHZ-452](#q-authz-452--a-policy-of-virtual-repositories-alone-takes-no-package-or-path-pattern)). Q-AUTHZ-1 records the decision;
[repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-019 step 1 applies the gate.

Acceptance criteria:

- Virtual `npm-all` has members `npm-internal` and `npmjs`. Alice holds `read` on `npm-all` and
  `npm-internal` only: `npm view left-pad --registry https://quader.example.com/api/npm/web/npm-all/`
  gets `E404`; after `read` on `npmjs` is added, it succeeds.
- `@acme/ui` 1.0.0 is in `npm-internal-a` (Alice may read it) and 2.0.0 in `npm-internal-b` (she
  may not); both are members of `npm-all`. `npm view @acme/ui versions` through `npm-all` shows
  only `1.0.0` to Alice. Carol, who may read both, sees both, also when Alice's request came first.
- The artifacts of `npm-all` and `npmjs` are `public`, those of `npm-internal` are `internal`: an anonymous `npm view
  left-pad` through `npm-all` gets 401.
- Alice holds `read` on `npm-all` and `deploy` on `npm-internal` (the deploy target):
  `npm publish --registry https://quader.example.com/api/npm/web/npm-all/` succeeds. Without `read` on
  `npm-all`, the same command gets 403.

### R-AUTHZ-010 · System roles and capabilities
Priority: **MVP** · Covers: IAM-002, IAM-016, ADMAPI-001

System roles are a fixed set; Quader has no custom roles. A role is a bundle of capabilities,
and every management operation names the capability it requires. `admin` is MVP; the other roles
are P1 (R-AUTHZ-011, R-AUTHZ-012). The capability names are fixed now so that the API names them
from the start. Capabilities that [identity-and-authentication.md](identity-and-authentication.md)
lists as system scope items (R-AUTH-025) use the same names; the others extend that list.

| Capability | `admin` | `security-admin` | `auditor` | `repository-admin` | `webhook-admin` |
|---|---|---|---|---|---|
| `content:bypass`: every repository action on every repository, ownership not checked | yes | — | — | — | — |
| `identities:read`, `identities:write`: users, groups, service accounts | yes, yes | yes, yes | yes, — | — | — |
| `policies:read`, `policies:write` | yes, yes | yes, yes | yes, — | — | — |
| `roles:read`, `roles:write` | yes, yes | yes, — | yes, — | — | — |
| `ci:read`, `ci:write`: CI issuers and identity mappings | yes, yes | yes, yes | yes, — | — | — |
| `tokens:read`, `tokens:revoke`: tokens of any principal | yes, yes | yes, yes | yes, — | — | — |
| `repositories:read-config`, `repositories:write-config` | yes, yes | yes, — | yes, — | yes, yes | — |
| `projects:read`, `projects:write` | yes, yes | yes, — | yes, — | yes, — | — |
| `webhooks:read`, `webhooks:write` | yes, yes | — | yes, — | — | yes, yes |
| `settings:read`, `settings:write` | yes, yes | yes, — | yes, — | — | — |
| `security-settings:write`: the authorization settings of this page | yes | yes | — | — | — |
| `audit:read` | yes | yes | yes | — | — |
| `endpoints:read`, `endpoints:write`: endpoints and their exposure rules ([endpoints.md](endpoints.md) R-EP-016), and Bastion registrations with their tokens ([bastion.md](bastion.md) R-BAS-004) | yes, yes | yes, yes | yes, — | yes, — | — |
| `vulnerabilities:triage`, from M4b: change the status of vulnerability findings, which sets, lifts or restores download blocks (a block on a confirmed finding, the dismissal of a malicious one); effective only together with `read` on the finding's repository or `content:metadata-read` ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-013, Q-VULN-8, Q-VULN-20). Together with `content:metadata-read` only, also grant and withdraw the release of a blob the malware scanning refuses, which holds in every repository ([malware-scanning.md](malware-scanning.md) R-MAL-021, Q-MAL-21) | yes | yes | yes | — | — |
| `content:metadata-read`: read the metadata of every repository (package lists, versions, documents, search, package pages, vulnerability findings), never an artifact (owner, [Q-AUTHZ-172](#q-authz-172--the-auditor-reads-every-repositorys-metadata-and-triages-but-downloads-nothing)). The kind of a request is what it reads: a request that reads a stored artifact, or a part of one, through a route of any kind is an artifact request | yes | — | yes | — | — |
| `limits:read`, `limits:write`: download limits, their profiles, rules, ceilings, project maxima, the mode and blocks ([usage-and-limits.md](usage-and-limits.md) R-LIM-016, R-AUTHZ-040); `limits:write` also a project's storage quota ([storage.md](storage.md) R-STOR-029) | yes, yes | yes, — | yes, — | — | — |
| `usage:read`: the usage of every caller, with addresses ([usage-and-limits.md](usage-and-limits.md) R-LIM-029, R-AUTHZ-040) | yes | yes | yes | — | — |

- Roles are bound to users, groups and service accounts (R-AUTHZ-022). A role bound to a group
  applies to every member, including members synchronized from the identity provider. This is how
  an IdP group carries administrator rights; there is no administrator flag on users or groups
  (IAM-016, R-AUTH-008).
- Roles are never bound to `anonymous`, to `authenticated` (R-AUTHZ-002) or to CI identity
  mappings (R-CI-013: CI tokens never carry system administration and cannot call management
  endpoints). Such bindings are rejected with 422 `role_not_allowed`. A provisioning mapping's token holds a fixed bundle of
  capabilities instead of a role ([Q-AUTHZ-445](#q-authz-445--a-provisioning-token-administers-the-configuration-not-content-credentials-or-roles),
  [ci-federation.md](ci-federation.md) R-CI-040).
- The local administrator (R-AUTH-014) always holds `admin` without a role binding, so
  recovery never depends on the state it recovers.
- **Bindings from the configuration (owner, [Q-AUTHZ-170](#q-authz-170--system-role-bindings-declared-in-the-configuration)).**
  `authz.role_bindings` in the system configuration file (rendered by the chart from its `config` values) declares role
  bindings, so that a GitOps repository decides which IdP group administers Quader:

  ```yaml
  authz:
    role_bindings:
      - role: admin                          # one of the system roles of this table that is built
        group: gh-wds18-k8s-main-admins      # example; or user: <name> or service_account: <name>, exactly one
  ```

  - `quader migrate` (the chart's pre-install and pre-upgrade Job) applies them in one transaction: each declared binding
    exists afterwards with `source = 'configuration'`, and a configuration binding that is no longer declared is removed;
    both are audited (`authz.role.bound`, `authz.role.unbound`) with the actor `system:configuration`. No `web` or `worker` replica
    writes them.
  - A declared group that does not exist yet is created as a local group, so the binding holds before the first login
    of a member; the login provider's group sync (R-AUTH-008) then writes its memberships into that group. A declared
    user or service account that does not exist stops `quader migrate` with an error that names it.
  - A role that is not built yet, or `anonymous` / `authenticated` as principal, stops `quader migrate`
    (`role_not_allowed`), as the API refuses them.
  - The API lists configuration bindings with `source: "configuration"`; `DELETE` on one answers 409
    `role_binding_managed_by_configuration`, and the UI shows its **Unbind** unavailable with the key as its tooltip
    ([api-and-ui.md](api-and-ui.md) R-UI-270). Bindings made through the
    API stay as they are, beside the declared ones.
  - The rules of the API bind a declaration as they bind a request ([Q-AUTHZ-171](#q-authz-171--a-configuration-binding-follows-the-rules-of-the-api)):
    `PUT` of a binding the configuration keeps answers 200 and leaves it to the configuration; a declared binding the API
    made before is taken over (its `source` turns to `configuration`, audited with `previousSource: "api"`); a declared
    auto-join group stops `quader migrate` (`auto_join_admin_conflict`). A removal that leaves no administrator is applied
    like any other: an installation may run without one ([Q-AUTHZ-360](#q-authz-360--an-installation-may-run-without-an-administrator-and-a-project-without-an-owner)). Deleting a principal that a configuration binding names, and renaming such a group, answers 409
    `role_binding_managed_by_configuration` through the API and the commands alike (`guardDeclaredBinding`), so the binding
    never goes with the principal's row or its name; the entry is removed from the configuration first. A group, a user and an
    instance-wide service account read their configuration roles as `declaredRoles`, and their screens offer **Delete** (a group's
    name too) unavailable with the key (R-UI-270). A user that a configuration binding names keeps its name when its identity
    provider renames it: the sign-in does not apply the new username and records `user.rename_conflict` with the reason
    `declared` ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-007), so the declared name never comes free
    for another identity. A binding keeps the name it was declared for (`declared_name`); a declaration whose name resolves to
    another principal than the one bound for it stops `quader migrate` (`declaration_moved`, naming both principals) instead of
    moving the role. A declaration names a user by its username, so the first identity that signs in with that username is the
    one it binds ([permissions.md](../security/permissions.md#role-bindings-from-the-configuration)).
  - The values file wins at every run ([Q-AUTHZ-235](#q-authz-235--the-values-file-rules-what-it-declares-quader-migrate-applies-it-over-whatever-a-restore-left)):
    a declared binding a journal replay removed after a restore, by an unbinding or with its group, is bound again (the group
    created again) by the next `quader migrate`.
  - Whoever can change membership of the declared IdP group administers Quader: with a GitHub team behind Dex, the team's
    maintainers decide who is an administrator.
- A UI session exercises every role of its user. A token exercises roles only as its scope allows
  (R-AUTHZ-013).
- `content:bypass` makes the subject pass every repository check and the ownership check. It does
  not bypass the canonicalization rules of R-AUTHZ-005.
- Read-only system status needs `settings:read`. That covers the replica registry, system
  information, scheduled tasks and jobs, lock diagnostics, the redacted effective configuration and
  the log levels ([operations-and-observability.md](operations-and-observability.md)), the
  encryption status and the backup runs of [backup-and-restore.md](backup-and-restore.md)
  R-BAK-014. Pages that call this permission
  `system.read` mean this capability. Taking and restoring backups is not an API operation: the
  `backup` role runs them as Kubernetes Jobs with credentials of its own (INV-19), so no capability
  of this table starts one.

Acceptance criteria:

- IdP group `platform-admins` is synchronized to Quader group `platform-admins`, which is bound to
  `admin`. A member logs in through the UI and can create a repository. After the IdP removes the
  user from the group and the user logs in again, the same call answers 403.
- `PUT /api/v1/role-bindings/auditor/ci:gitlab-internal%2Facme-publish` answers 422
  `role_not_allowed`.
- `authz.role_bindings: [{role: admin, group: gh-ops}]` and no group `gh-ops`: after `quader migrate` the group exists and
  is bound to `admin`; a user whose IdP groups map to `gh-ops` logs in and can create a repository. `DELETE
  /api/v1/role-bindings/admin/group:gh-ops` answers 409. With the entry removed, the next `quader migrate` unbinds it and
  the same user's next request needs no new login to be refused (R-AUTHZ-032).
- `authz.role_bindings: [{role: admin, user: alice}]`: Alice's sign-in with the username `alice2` keeps the name `alice`, a second
  identity with the username `alice` is refused (`username_taken`), and `quader migrate` keeps `admin` with Alice; with her
  principal renamed around the product and a second identity named `alice`, `quader migrate` stops and binds nobody
  (`TestR_AUTHZ_010_ADeclaredUsersRoleStaysWithThePrincipalItBound`).

### R-AUTHZ-011 · Security administrator and auditor roles
Priority: **MVP** · Covers: IAM-006, ADMAPI-041, TOK-014

The `auditor` role is MVP (owner, [Q-AUTHZ-172](#q-authz-172--the-auditor-reads-every-repositorys-metadata-and-triages-but-downloads-nothing));
`security-admin` stays P1.

- `security-admin` manages who may do what: users, groups, service accounts, permission policies,
  CI issuers and identity mappings, token listing and revocation for any principal, and the
  authorization settings of this page. It reads repository configuration and settings but cannot
  change them, and it holds no content rights through its role. It can put itself into a group that is Owner of a project,
  and an Owner does both ([H-394](#h-394--whoever-controls-a-project-administrator-group-administers-the-project)).
- Escalation guards for `security-admin`:
  - role bindings are `admin`-only (`roles:write`);
  - changing a local group that is bound to any system role (its membership from either side,
    its name, description or auto-join flag) or deleting it needs `roles:write` (403 otherwise),
    so a security administrator can neither add itself to an administrator group nor rename one
    so that the identity provider's group sync fills it (Q-AUTHZ-69);
  - a user or service account that holds any system role, directly or through a group, can be
    read but not changed, disabled, enabled or deleted without `roles:write`; for a user that
    includes its identity links, which the next login would claim. Ending its sessions and
    revoking its tokens stay with `identities:write` and `tokens:revoke` (Q-AUTHZ-69). The local administrator counts as a
    holder of `admin` without a binding, and nobody changes it through these operations
    ([Q-AUTHZ-465](#q-authz-465--the-role-holder-guard-counts-the-local-administrator),
    [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-014);
  - a user who holds a system role becomes external or internal through a group that marks its members external
    only with `roles:write`: joining or leaving such a group, turning the group's switch and deleting the group
    ([Q-AUTHZ-1180](#q-authz-1180--a-role-holder-becomes-external-or-internal-through-a-group-only-by-roleswrite));
  - a user who has a linked login identity, whatever it holds, is given another way to sign in only with `roles:write`: an identity at
    another provider, a subject for a pending link, or another e-mail address while a pending link waits. A new user's first login
    stays with `identities:write` ([Q-AUTHZ-550](#q-authz-550--another-login-on-an-account-in-use-needs-roleswrite));
  - a token exercises `roles:write` only when its scope holds it (R-AUTHZ-013), so a token of an
    administrator scoped to `identities:write` is refused the same way.
- `security-admin` also triages vulnerability findings (`vulnerabilities:triage`,
  [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-013, available from M4b and to this
  role when it ships). Triage needs `read` on the finding's repository as well, which the role does
  not carry, so a security administrator triages only where a policy grants it `read`. A dismissal
  lifts a block, and a block set in triage refuses a version, for every consumer of the repository
  ([H-312](vulnerability-scanning.md#h-312--a-dismissal-lifts-a-block-for-every-consumer-of-the-repository)).
- `auditor` reads everything that is not secret, instance-wide: configuration, policies, role bindings,
  identities, projects, CI mappings, token metadata (never token values), settings, the audit log and, through
  `content:metadata-read`, the metadata of every repository: package lists, versions, the format's documents (an npm
  package document, a NuGet version list or registration), search and the package pages, and from M4b the
  vulnerability findings. It downloads no artifact (a tarball, a `.nupkg`, a raw file: `KindArtifact` is refused),
  uploads, publishes, deletes and changes nothing, with one exception: from M4b it triages vulnerability findings
  instance-wide (`vulnerabilities:triage`), the security metadata of R-VULN-013. Exposure ceilings of an endpoint apply
  to it as to everyone. It can be bound to a group through `authz.role_bindings` (R-AUTHZ-010). Secrets are write-only
  for every caller anyway.
- Read-only automation (ADMAPI-041, TOK-014) uses a service account bound to `auditor` and a token
  whose scope lists the needed system items, for example `"system": ["policies:read"]`
  (R-AUTHZ-013, R-AUTH-025).

Acceptance criteria:

- A `security-admin` creates policy `team-web-publish` (201) and gets 403 on
  `PUT /api/v1/role-bindings/admin/user:mallory` and on adding itself to group `platform-admins`.
- A service-account token with scope `{"inherit": false, "system": ["policies:read"]}` of an
  `auditor` service account gets 200 on `GET /api/v1/permission-policies` and 403 on
  `GET /api/v1/users`.

### R-AUTHZ-012 · Repository administrator and webhook administrator roles
Priority: **P1** · Covers: IAM-007, ADMAPI-027

- `repository-admin` creates, changes and deletes repositories of every class, sets their
  authorization-related settings (`cacheFillAction`, `packageOwnership`, `ownershipDomain`,
  `hideExistence`, `visibility`, R-AUTHZ-033) and writes upstream credentials (write-only), in every
  project, and moves repositories between projects (R-AUTHZ-026,
  [repositories-and-proxy.md](repositories-and-proxy.md#r-repo-060--move-a-repository-to-another-project) R-REPO-060). It holds no content rights through its role and
  cannot edit policies. Because content is decided on the member (R-AUTHZ-009), adding a repository
  to a virtual repository exposes nothing to anyone who could not already read it.
- `webhook-admin` manages webhook subscriptions (specified in
  [operations-and-observability.md](operations-and-observability.md)) within two limits: a
  subscription may cover only repositories named by project and key on which the webhook administrator holds
  `read`, and only content events (deploy, delete, annotate of items and packages).

Acceptance criteria:

- A `repository-admin` creates remote repository `pypi-org` in project `web` (201) and gets 404 on
  `GET /files/web/pypi-org/simple/` until a policy grants it `read`.
- A `webhook-admin` without `read` on `web/npm-secret` gets 403 when creating a subscription for
  `web/npm-secret`.

### R-AUTHZ-013 · Token scope as a ceiling
Priority: **MVP** · Covers: TOK-007, TOK-008, TOK-009, TOK-010, TOK-012, ADMAPI-040

The scope structure (`inherit`, `admin`, `repositories`, `system` and, from P1, `builds`), its
limits, its defaults and who may request what are specified in
[identity-and-authentication.md](identity-and-authentication.md) (R-AUTH-024, R-AUTH-025). This
requirement fixes how the evaluator applies a scope:

- **Ceiling, never grant.** An action on a coordinate is allowed for a token only if the subject's
  grants allow it and the scope admits it. A scope is always intersected with the subject's own
  rights at use time; a scope that names actions the subject does not hold yields nothing for them.
- **Resource types (closed list, Q-AUTHZ-10).** A scope can name exactly the resource types the
  grant model has:

  | Scope part | Resource type | Priority |
  |---|---|---|
  | `repositories` | Repository content: the resource set of R-AUTHZ-004 and R-AUTHZ-005 plus actions | MVP |
  | `system` | System capabilities (R-AUTH-025, R-AUTHZ-010) | P1 |
  | `builds` | Build records: `{"builds": {"include": [...], "exclude": [...]}, "actions": [...]}` with the name globs of R-AUTHZ-027 | P1 |

  There is no project resource type (TOK-011, TOK-013, P2): a project role reaches a personal
  access token through the token's `repositories` part like any grant, the reading of a project
  and its members through an element that names the project or the system item `projects:read`,
  and the Owner's administration only through `admin: true` (R-AUTHZ-026,
  [Q-AUTHZ-215](#q-authz-215--a-members-role-acts-through-its-session-and-personal-tokens-within-their-scope-and-service-accounts-are-not-members)).
  There is no per-repository configuration type: repository configuration is the system capability pair
  `repositories:read-config` and `repositories:write-config` and applies to every project;
  per-team configuration rights come from the Owner's role (R-AUTHZ-026), not from tokens.
- **Repository part (Q-AUTHZ-9).** `inherit: true` admits every repository right and, from P1,
  every build right of the subject. Otherwise each element of `repositories` has the shape of a
  policy's resource set plus `actions`, its selectors those of an instance context (`web/npm-internal`,
  `web/npm-*`, `@any-local:npm`, R-AUTHZ-004), and the scope admits an action on a coordinate if an
  element matches the coordinate and lists the action. A restricted scope without a `builds`
  element admits no build action.

  A scope element that admits `read` on a virtual repository also admits `read` on the members
  that resolution consults on behalf of that repository (Q-AUTHZ-163): the check of a member
  carries the virtual repository the client addressed (`Addressed`; the populate check of a remote
  member too, Q-AUTHZ-165), and when that repository reaches the member and an element that names
  it by its exact name (`web/npm-all`) admits `read` on it for the same package and path, the scope admits the member.
  A class selector or a key glob that covers the virtual repository does not lift (Q-AUTHZ-164).
  The member addressed directly, and every action other than `read`, are decided by the scope as
  before; the subject's own grants are evaluated first and are never widened.

  ```json
  {
    "inherit": false,
    "repositories": [
      {
        "repositories": ["web/npm-internal", "web/npm-team-*"],
        "packages": { "include": ["@web/*"], "exclude": [] },
        "paths": { "include": [], "exclude": [] },
        "actions": ["read", "deploy"]
      }
    ]
  }
  ```

  `packages` and `paths` are optional and follow the matching rules of R-AUTHZ-005, so one matcher
  and one validator serve policies, token scopes and CI inline grants. A scope element with
  top-level `include` or `exclude` fields is rejected with 422 `invalid_scope` (unknown field,
  R-AUTH-024).
- **Roles.** `admin: true` lets the token exercise every capability of `admin`, `content:bypass`
  included, if and only if the subject holds `admin` at use time. Otherwise the token's
  capabilities are the `system` items for which one of the subject's roles grants that
  capability. An operation declared `{role: <role>}` follows the same rule: of an auditor, say, it admits a session and
  no token (`TestR_AUTHZ_013_ATokenExercisesARoleOnlyOfAnAdministrator`). `content:bypass` is never a `system` item. `content:metadata-read` is one, and the
  reads it allows are content reads, so the repository part admits them as it admits a grant's
  (ceiling, never grant; Q-AUTHZ-172): `{"inherit": true, "system": ["content:metadata-read"]}`
  reads the metadata of every repository, a restricted scope only of the repositories it names.
- **Use time.** Everything is evaluated when the token is used. A right the subject loses
  disappears from the token at once (within the bound of R-AUTHZ-028); a right it gains appears
  only as far as the scope admits it.
- **CI tokens** carry `{"inherit": true}` over their CI grants, unless the exchange request
  narrowed them with `scope` ([ci-federation.md](ci-federation.md) R-CI-007), in which case the
  token carries the translated repository grants as its scope (`{"inherit": false,
  "repositories": [...]}`, one element per scope item).

Differences from the catalog, kept on purpose:

- A resource scope never grants rights the subject does not have. TOK-012 lets administrators
  mint grants that no policy records; here every right traces back to a policy, a role or a CI
  mapping, which keeps audit and explanation complete. The catalog leaves open whether a resource
  scope is intersected with the subject's rights; in Quader it always is.
- Quader has no group-scoped token and therefore no group-list syntax (TOK-010). A token's rights
  always come from its owner. Automation that should carry the rights of some groups uses a
  service account that is a member of those groups (R-AUTH-020) and a token of that service
  account. The catalog's open points about quoting a group list and about a singular keyword alias
  do not arise, and no transient subject is ever created.
- The administrator scope (TOK-009) is `admin: true`.

Acceptance criteria:

- An administrator's personal access token with the default scope gets 403 on
  `POST /api/v1/projects/web/repositories`; a token with `{"inherit": true, "admin": true}` gets 201.
- Alice (who may deploy `@web/*`) creates a token whose scope admits only `read` on
  `["web/npm-all", "@any-local:npm", "@any-remote:npm"]`. With it, `npm install` through `npm-all`
  succeeds and `npm publish` gets `E403`.
- Alice's group loses `deploy`; within the bound of R-AUTHZ-028, her token whose scope still
  admits `deploy` can no longer publish through any replica.
- Alice's token with scope `{"repositories": [{"repositories": ["web/npm-internal"], "packages":
  {"include": ["@web/*"]}, "actions": ["read"]}]}` gets `@web/button` through `npm view` against
  `npm-internal` and `E404` for `@pay/core`, which her grants would let her read. Creating a token
  whose scope element carries `"include": ["@web/*"]` at top level, or the bare key `npm-internal`,
  answers 422 `invalid_scope`.
- Dave is a `developer` of `web` and holds no grant. His personal access token with the default scope publishes to
  `web/npm-internal`; his token whose scope admits only `read` on `["web/npm-all"]` installs through `npm-all` and
  gets `E403` on `npm publish`; a service-account token never reaches the role.

### R-AUTHZ-014 · CI tokens in evaluation
Priority: **MVP** · Covers: CIOIDC-013, CIOIDC-014, TOK-015

How mappings match, how inline grants are templated and escaped, and what the issuance record
stores are specified in [ci-federation.md](ci-federation.md) (R-CI-009, R-CI-013, R-CI-014,
R-CI-020). This requirement fixes how the evaluator treats a CI token:

- **Rights.** The union of: policies whose entries name one of the token's mappings
  (`ci:<issuer>/<mapping>` or, for a project's tier, `ci:<issuer>/<projectKey>/<mapping>`; the mappings recorded at
  exchange, R-AUTHZ-002); policies naming the groups those mappings list; the frozen inline
  grants of the issuance record; and, of a system-tier contribution, its claim groups, its service accounts that are active now
  with their groups and their grants on their own repository, read only under `DerivedReadOnly` (R-CI-024, Q-CI-100). The union
  is formed per contribution, and a contribution whose mapping names a triggering user allows an action only where that user's
  own decision allows it at use time ([Q-AUTHZ-421](#q-authz-421--the-triggering-user-bounds-each-contribution-it-is-frozen-for),
  [Q-AUTHZ-422](#q-authz-422--the-bound-is-the-users-whole-decision-on-the-same-coordinate)).
- **Inline grants are resource sets.** Each rendered inline grant MUST have the shape of
  R-AUTHZ-004 and R-AUTHZ-005 (selectors, `packages` or `paths`, `actions`) plus its `ownership`
  value, so the same matcher evaluates policies, scopes and CI grants. The selectors of a system-tier grant are those
  of an instance context, those of a project tier's grant of a project context, evaluated against the project's
  repositories only (R-AUTHZ-004, R-CI-013). A backslash produced by the
  escaping of R-CI-014 makes the next character literal (R-AUTHZ-005), so a claim value can never
  widen a pattern.
- **Ownership default (Q-AUTHZ-6).** An inline grant whose `actions` contain `deploy`,
  `overwrite` or `delete` and that omits `ownership` MUST be saved with `"ownership":
  "bind_project"`; any other inline grant without the field is saved with `"ownership": "none"`.
  The default is applied when the mapping is saved and stored, so every read of the mapping, every
  issuance record and every explanation shows the effective value. A mapping that wants several
  GitLab projects to share the names they publish says `"ownership": "none"` explicitly; the
  mapping then becomes the owner of those names (R-AUTHZ-018 rule 2), and the save succeeds with
  the warning `shared_ownership` ([ci-federation.md](ci-federation.md) R-CI-010, R-CI-013).
- **No `manage`.** CI tokens never hold `manage` (R-CI-013). A policy entry that gives a CI mapping
  `manage` is rejected with 422 `action_not_allowed`.
- **Project identity.** The issuance record's issuer and `project_id` give the token the owner
  identity `ci:<issuer>:repo:<repository id>` (R-CI-015), which package ownership uses
  (R-AUTHZ-018). The token carries them, the frozen inline grants and the mappings in its cache entry
  (`api_token.ci_context`, read with the token for authentication), so the evaluator queries nothing for them
  (R-AUTHZ-015, [ci-federation.md](ci-federation.md) Q-CI-17).
- **Lifecycle.** Disabling or deleting a mapping or CI issuer revokes its tokens (R-CI-017).
  Editing a mapping leaves the frozen inline grants of issued tokens unchanged until they expire;
  policy and group grants follow live changes.
- A CI token never has a user identity, never receives auto-join groups (R-AUTHZ-002), never
  holds a system role (R-AUTHZ-010) and no project role (R-AUTHZ-026) but one: a project's provisioning choice gives it the role Owner
  in that project, while its writer is an active Owner of it at the request ([ci-federation.md](ci-federation.md) R-CI-041, Q-CI-141);
  the role gives a CI token no repository action. A provisioning contribution of the installation gives it the capabilities of
  Q-AUTHZ-445 within the guard of Q-AUTHZ-446 ([ci-federation.md](ci-federation.md) R-CI-040).

Acceptance criteria:

- An inline grant `packages.include: ["@acme/{{ project_path | segment -1 }}"]`, rendered for an
  ID token of a generic OIDC issuer (R-CI-026) whose `project_path` claim is `team/ui*`, yields
  `@acme/ui\*`. It matches only the literal name `@acme/ui*`, so the token cannot publish
  `@acme/ui-kit`.
- Removing a mapping from a policy's entries makes `npm install` with an already issued token of
  that mapping fail on every replica within the bound of R-AUTHZ-028, without a new exchange.
- `POST /api/v1/authz/explain` for a CI token lists its inline grants among the sources of a grant step,
  `{"kind": "ci-inline", "ordinal": …, "ownership": …}`.
- A system-tier mapping saved with the inline grant `{"repositories": ["web/npm-internal"], "packages":
  {"include": ["@acme/tools"]}, "actions": ["read", "deploy"]}` reads back with `"ownership":
  "bind_project"`; a read-only inline grant reads back with `"ownership": "none"`. Two GitLab
  projects matched by that mapping publish `@acme/tools`: the first owns it, the second gets
  `E403` `package_owned_by_other_owner`.

### R-AUTHZ-015 · Evaluation algorithm
Priority: **MVP** · Covers: IAM-019, IAM-024

Evaluation MUST behave like the following pseudo-code. Implementations may reorder or cache steps
as long as every decision is the same. Grant evaluation MUST NOT query PostgreSQL in the steady
state; it reads the compiled grant index of R-AUTHZ-028 in the replica's memory, never Valkey.
Ownership rows are read inside the write transaction (R-AUTHZ-018).

```go
// Begin takes the index a request decides on, once (Q-AUTHZ-159): it waits while the index is
// staler than authz.cache.max_staleness or below Quader-Authz-Min-Epoch (R-AUTHZ-028,
// R-AUTHZ-032), after making the names (project and key) of the repositories the request names
// known to it (R-ARCH-011 step 2). An epoch the database never reached is answered 412; a stale
// index 503 authz_stale.
func Begin(ctx context.Context, sub Subject, names ...qname.Repo) (*Index, error) { /* index.ForRequest */ }

// DecideOn runs for every coordinate of a request on the index Begin returned; the request
// proceeds only if every coordinate is allowed. The resolver of R-REPO-019 calls MemberUsable
// per member. Every other per-request question has the same form (ReadableOn, ExposedOn,
// PathsAllowedOn, RequireOn, HoldsOn, CheckOn), so one request is answered on one index.
func DecideOn(ctx context.Context, idx *Index, sub Subject, c Coordinate) Decision {
    if c.Repo.Class == Virtual {
        if !Allowed(sub, idx, Read, c.RepositoryLevel()) {
            return Deny(ReasonVirtualGate)                          // answered 401 to the anonymous subject
        }
        if sub.Anonymous && !idx.PublicThroughout(c.Repo) {         // every member public, recursively (rule 6)
            return Deny(ReasonAnonymousPartialVirtual)              // answered 401
        }
        if c.Kind == Write {
            c = c.WithRepo(c.Repo.DeployTarget())                   // writes are decided on the target
        }
    }
    for _, a := range c.RequiredActions {                           // e.g. {deploy, overwrite}
        if !Allowed(sub, idx, a, c) {
            return Deny(reasonFor(sub, idx, a, c))                  // no grant, scope, cap, or user bound
        }
    }
    // Ownership (R-AUTHZ-018) reads rows, so it is not decided here: the writer runs
    // OwnershipCheckTx in its commit transaction (Q-AUTHZ-154).
    return Allow()
}

// OwnershipCheckTx runs in the writer's commit transaction, after DecideOn allowed the actions and
// under the writer's package row lock; w says whether the write publishes a version and whether
// the package held one before (R-AUTHZ-018 rules 1 to 3, 5 and 6; Q-AUTHZ-154).
func OwnershipCheckTx(tx Tx, sub Subject, idx *Index, c Coordinate, w Write) Decision {
    r := c.Repo.WriteTarget()                                       // a virtual repository's deploy target
    if r.Class != Local || !c.HasName || !(r.PackageOwnership == Enforce || bindsProject(sub, idx, c)) {
        return Allow()
    }
    state, owners := tx.LockClaim(r.Domain(), c.PackageName)        // FOR UPDATE; no row is "unclaimed"
    switch {
    case sub.Capabilities().Has(ContentBypass):
    case len(owners) > 0 && (sub.OwnsAny(owners) || Allowed(sub, idx, Manage, c)):
    case len(owners) == 0 && state != Claimed && w.FirstVersion:   // rule 1: free to the holder of the action
    case len(owners) == 0 && Allowed(sub, idx, Manage, c):         // rules 3 and 6
    default:
        return Deny(ReasonOwnership)                                // 403 package_owned_by_other_owner
    }
    if w.Publish && len(owners) == 0 {
        return tx.Claim(r.Domain(), c.PackageName, ClaimOwners(sub, idx, c)) // rules 2 and 5
    }
    return Allow()
}

func Allowed(sub Subject, idx *Index, a Action, c Coordinate) bool {
    if sub.Kind == System {                                         // R-AUTHZ-002: system:vuln-scanner-trivy, the one system
        return a == Read && sub.Grant.Names(c.Repo) &&              // subject a request carries; read of the repository its
            !c.Repo.Disabled && c.Repo.Class != Virtual &&          // scan token names, nothing else (formats/oci.md
            c.Repo.Format == "oci"                                  // R-OCI-037, Q-OCI-228); no level, scope or grant counts
    }
    if !idx.Exposure(sub.Endpoint).Admits(a, c.Addressed, c) {      // endpoints.md R-EP-013: every subject,
        return false                                                // decided on the addressed repository
    }
    if sub.Capabilities().Has(ContentBypass) {                      // roles as admitted by the scope
        return true
    }
    if leveled(sub, idx, a, c) {                                    // visibility levels, R-AUTHZ-035: public is
        return true                                                 // read without a scope, internal within it
    }
    if !sub.Scope.Admits(a, c) {                                    // ceiling, R-AUTHZ-013
        return false
    }
    if sub.CI != nil {                                              // R-CI-024, Q-AUTHZ-421: per contribution
        for _, k := range sub.CI.Contributions {
            if grantedBy(k, idx, a, c) && (k.User == "" || Allowed(sub.UserOf(k), idx, a, c)) {
                return true                                         // the user's whole decision, Q-AUTHZ-422
            }
        }
        return false
    }
    return granted(sub, idx, a, c)
}

func granted(sub Subject, idx *Index, a Action, c Coordinate) bool {
    if sub.CarriesRoles {                                           // UI session or personal token, Q-AUTHZ-215
        if idx.RoleOf(sub, c.Repo.Project).Actions().Has(a) {       // highest over the user and its groups,
            return true                                             // R-AUTHZ-026; source role:<projectKey>:<role>
        }
    }
    for _, p := range sub.Principals {                              // user, groups, sa, ci mappings
        for _, g := range idx.Grants(c.Repo.ID, p) {                // selectors already expanded
            if g.Actions.Has(a) && g.Resources.Matches(c) {
                return true
            }
        }
    }
    return false
}

// grantedBy is what one contribution of a CI token gives (R-AUTHZ-014, R-CI-013, R-CI-024).
func grantedBy(k Contribution, idx *Index, a Action, c Coordinate) bool {
    ids := append([]ID{k.Mapping}, k.Groups...)                     // the mapping and the groups it lists
    if k.Tier == System && (!k.DerivedReadOnly || a == Read) {      // Q-CI-100
        ids = append(ids, k.ClaimGroups...)                         // frozen at exchange
        for _, sa := range idx.ActiveNow(k.ServiceAccounts) {       // read by the stage, Q-AUTH-666
            ids = append(ids, sa.ID)
            ids = append(ids, sa.Groups...)
        }
    }
    for _, p := range ids {
        for _, g := range idx.Grants(c.Repo.ID, p) {
            if g.Actions.Has(a) && g.Resources.Matches(c) {
                return true
            }
        }
    }
    for _, g := range k.InlineGrants {                              // frozen at exchange, R-CI-013
        if g.Actions.Has(a) && g.Resources.Covers(c.Repo) && g.Resources.Matches(c) {
            return true
        }
    }
    return false
}

func (r ResourceSet) Matches(c Coordinate) bool {
    if c.Level == RepositoryLevel {
        return true                                                 // patterns ignored, R-AUTHZ-005
    }
    return r.Packages.Match(c.PackageName, c.HasName) && r.Paths.Match(c.Path, c.HasPath)
}

func (ps PatternSet) Match(v string, present bool) bool {
    if len(ps.Include) == 0 {
        return !present || !ps.Excluded(v)
    }
    return present && ps.Included(v) && !ps.Excluded(v)
}

// MemberUsable decides whether the resolver may consult a member of a virtual repository.
func MemberUsable(sub Subject, idx *Index, m Repo, c Coordinate) bool {
    mc := c.WithRepo(m)
    if !Allowed(sub, idx, Read, mc) {
        return false                                                // skipped silently
    }
    if m.Class == Remote && m.NeedsUpstream(mc) {                   // uncached, or expired metadata
        return MayPopulate(sub, idx, m, mc)                         // otherwise the cache only
    }
    return true
}

// MayPopulate is the populate check of R-AUTHZ-008 (Q-AUTHZ-153).
func MayPopulate(sub Subject, idx *Index, m Repo, mc Coordinate) bool {
    if sub.Credential == SessionCookie || sub.Kind == System {      // never through the session cookie; the scanner's
        return false                                                // pull reads what the cache holds (R-AUTHZ-002)
    }
    if sub.Endpoint != "" && !sub.CacheFill {                       // the endpoint's cache_fill, endpoints.md R-EP-019
        return false
    }
    if sub.Anonymous && sub.Bastion != "" {                         // the anonymous caller through a Bastion, bastion.md
        return false                                                // Q-BAS-531
    }
    return Allowed(sub, idx, Read, mc) && Allowed(sub, idx, m.PopulateAction, mc)
}
```

- Writes MUST be evaluated again when they commit (after a long upload), against the grant index
  that the committing replica holds at that moment (R-AUTHZ-028) and the ownership rows read in
  the commit transaction. A refusal at commit discards the upload and answers 403. The re-check
  first authenticates the request's credential again: a token revoked, a session ended or a
  principal disabled since the request began is 401, as a new request would be
  ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-023, Q-AUTH-612). With
  the same read it takes the principal's groups and external status as they are now and decides on
  them (R-AUTHZ-002): a refusal that the groups the request began with would have allowed is 403
  and names the group left. The
  re-check waits for a stale index like any decision; it never holds the commit transaction open
  while it waits (R-ARCH-019). `/files/` decides a deploy again after its body (Q-ARCH-208); a format's
  writes are decided again by the host before their transaction opens, and the ownership check in
  that transaction decides on the new index ([architecture.md](architecture.md) Q-ARCH-225). A format's commit that no
  allowed decision of its request covers, on the path or its package, is an internal error and stores nothing
  ([architecture.md](architecture.md) Q-ARCH-1580). A change
  in the milliseconds between the re-check and the commit does not stop the write; it lies inside
  the bounds of R-AUTHZ-028 and R-AUTH-023.
- Every request is decided on its own, on whichever replica receives it, and no decision is kept
  in a replica's memory for a later request (INV-18). In a protocol that spans several requests
  (chunked or resumable uploads, P1, [storage.md](storage.md) R-STOR-011), each request is
  authorized when it arrives, and the request that commits runs the commit-time re-check on its
  own replica.
- `reasonFor` returns `deny.exposure` when the endpoint's exposure refuses a read,
  `deny.endpoint_read_only` when it refuses a write ([endpoints.md](endpoints.md) R-EP-013),
  `deny.distribution` when a Bastion's distribution refuses an action (R-AUTHZ-043),
  `deny.scope` when a grant would allow the action but a ceiling does not,
  `deny.triggering-user` when only the triggering-user bound refuses, and `deny.no-grant`
  otherwise. "Grant" includes the actions of a project role (R-AUTHZ-026).
- The subject carries the endpoint the request arrived on (`Subject.Endpoint`, set by the one
  conversion from the listener's endpoint, never by a caller; [endpoints.md](endpoints.md) Q-EP-20),
  with that endpoint's `cache_fill` (`Subject.CacheFill`, Q-AUTHZ-153), and
  the coordinate the addressed repository, the one the client named; `WithRepo` changes neither,
  so exposure is decided on the addressed repository while grants are decided per member
  ([endpoints.md](endpoints.md) Q-EP-11). A decision keeps its endpoint's ceiling on whatever
  context it runs, and a subject without an endpoint (a job, a command) has no ceiling. The exposure rules are part of the
  compiled index and follow its staleness rules (R-AUTHZ-028). On an endpoint with `exposure: all`
  the first check of `Allowed` admits everything, so every decision on the default endpoint stays as
  this page describes it.
- The shadowing check on the first version of a name (R-AUTHZ-007, R-REPO-048) is not part of
  `Decide`, because it may probe an upstream: it runs after `Decide` allowed the write and before
  the commit, without a database transaction held open. It asks `Allowed(sub, idx, Manage, c)`
  for the local repository, so a token's scope bounds it like any action and a CI token, which never holds `manage`, never
  passes it, and refuses with reason `deny.shadowing`.
- Performance target: with 10,000 policies, 200 groups in a principal set, 1,000 repositories and 100 projects,
  one `Decide` call SHOULD take at most 1 ms at the 99th percentile on one CPU core, measured by
  `quader_authz_evaluation_seconds`.

Worked trace (repositories and policies of the team example in
[Worked examples](#worked-examples), all in project `web`; Alice is in `developers` and `team-web`, Bob in
`developers`, Carol in no group, Dave in no group and a `reader` of `web`; every level `private`):

| # | Subject | Request | Steps | Result |
|---|---|---|---|---|
| 1 | Alice | `npm view @web/button` via `npm-all` | gate: `read` on `npm-all` from `npm-consumers`; member `npm-internal`: `read` from `npm-consumers`; found | 200 |
| 2 | Alice | `npm publish @web/button@1.3.0` via `npm-all` | gate passes; target `npm-internal`; `deploy` on `@web/button` from `team-web-publish`; owners `{group:team-web}` include one of Alice's groups | success |
| 3 | Alice | `npm publish @pay/core` via `npm-all` | gate passes; `deploy` on `@pay/core`: no grant | 403 |
| 4 | Bob | `npm publish @web/button@1.3.1` | `deploy`: no grant | 403 |
| 5 | Carol | `npm view left-pad` via `npm-all` | gate: no `read` on `npm-all` | 404 |
| 6 | no credential | `npm view left-pad` via `npm-all` | the artifacts of `npm-all` are not `public` | 401 |
| 7 | Alice, read-only token | `npm publish @web/button@1.3.2` | grant allows `deploy`, the scope does not (`deny.scope`) | 403 |
| 8 | Alice | `npm view left-pad` via `npm-all`, not cached | `npm-internal`: not found; `npmjs`: `read` and `cacheFillAction: read` pass; fetched | 200 |
| 9 | Dave | `npm view @web/button` via `npm-all` | gate: `read` on `npm-all` from `role:web:reader`; member `npm-internal`: `read` from the role; found | 200 |
| 10 | Dave | `npm publish @web/button@1.3.3` via `npm-all` | gate passes; target `npm-internal`; `deploy`: no grant, and the role `reader` holds only `read` | 403 |

Acceptance criteria: each row of the trace is an automated end-to-end test in the e2e profile
`scatter` of [architecture.md](architecture.md) R-ARCH-032 (three `web` replicas, every request
balanced round robin, no session affinity). The policies are written first. The test waits until
every replica reports their epoch in `quader_authz_epoch`, or it sends the epoch in
`Quader-Authz-Min-Epoch` where the client can (R-AUTHZ-032). Each row is then issued once on each
replica, with the same result.

### R-AUTHZ-016 · Denial responses and hidden existence
Priority: **MVP** · Covers: IAM-032, ADMAPI-002, PKG-NUGET-016, PKG-NPM-007

A refused request is answered as follows (first matching row wins):

| Situation | Status |
|---|---|
| Grant index not confirmed current within the wait of R-AUTHZ-028 | 503 `authz_stale` with `Retry-After` |
| No credential, and no `public` level admits what the request needs (reads and writes alike) | 401 with the challenge of R-AUTH-002 |
| `Quader-Authz-Min-Epoch` names an epoch the database has not reached (R-AUTHZ-032) | 412 `authz_epoch_unknown` |
| Read-type request (request kinds `artifact`, `metadata`, `search`, R-REPO-003) without `read` on the coordinate; for a virtual repository, without `read` on it | 404 |
| Read-type request that the endpoint's exposure does not admit ([endpoints.md](endpoints.md) R-EP-013) | 404, byte-identical to a missing resource; R-AUTHZ-017 does not change it |
| Write-type request on an endpoint with exposure rules ([endpoints.md](endpoints.md) R-EP-013) | 403 `endpoint_read_only` |
| Read on a remote repository that would need to populate, caller may read but not populate (R-AUTHZ-008) | 403 `populate_not_permitted` |
| Write to a virtual repository without a deploy target, caller has `read` on it (R-AUTHZ-009 rule 5) | 405 `no_deploy_target` with `Allow: GET, HEAD` ([Q-REPO-549](repositories-and-proxy.md#q-repo-549--every-formats-write-to-a-virtual-repository-without-a-deploy-target-answers-405)) |
| Write-type request without a required action | 403, naming the missing action |
| Ownership refused (R-AUTHZ-018) | 403 `package_owned_by_other_owner`; a new name under a reservation 403 `name_reserved` |
| Shadowing check refused on the first version of a name ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-048, R-AUTHZ-007) | 403 `shadows_remote_package`; 503 `shadow_check_unavailable` with `Retry-After` while a remote member cannot be asked |
| Management operation without the required capability | 403 |

- The `503` for an unconfirmed index carries `Retry-After`, which with a `503` tells the client how
  long the service is expected to be unavailable
  ([RFC 9110 §10.2.3](https://www.rfc-editor.org/rfc/rfc9110#section-10.2.3)). It does not depend
  on the coordinate, so it reveals nothing about existence. npm retries `5xx` answers except on
  `POST` and streamed bodies ([make-fetch-happen](https://github.com/npm/make-fetch-happen/blob/main/lib/remote.js)),
  and with random distribution its retry usually reaches another replica.
- The 401 challenge for each endpoint family is specified in R-AUTH-002 (no `otp` on npm
  endpoints). NuGet clients send credentials only after a 401, so anonymous requests are always
  challenged, never answered with 404. The challenge does not depend on whether the resource
  exists, so it reveals nothing.
- 404 instead of 403 for refused reads follows [RFC 9110 §15.5.4](https://www.rfc-editor.org/rfc/rfc9110#section-15.5.4),
  which allows a server to hide a forbidden resource. A hiding 404 MUST be indistinguishable from
  the 404 for a missing resource on the same endpoint (same body, same headers), and authorization
  MUST run before the existence lookup of the item or package. The one lookup that precedes the
  decision is the repository lookup of [architecture.md](architecture.md) R-ARCH-011 step 2, which a
  repository created through another replica needs (R-API-052); what this page promises is the
  bytes, and the response time of the first request for a name (project and key) that a replica has never seen is
  not promised (Q-AUTHZ-152, H-155 in [file-transfer.md](../security/file-transfer.md)).
- On a remote repository a file its upstream lacks answers that same `404` (`not_found`, "The resource does not exist."), from the
  upstream's answer and from its negative entry alike, and so does every other `404` of the remote engine, a generic virtual
  repository's checksum of a file no member serves and the read of an item its repository holds no row for; the cause is logged
  (`errs.NotFoundBecause`; `TestR_AUTHZ_016_AFileMissingUpstreamAnswersAsAHiddenOne`, `TestR_AUTHZ_016_AChecksumNoMemberServesAnswersAsAHiddenOne`,
  `TestR_AUTHZ_016_AnItemTheRepositoryDoesNotHoldAnswersAsAHiddenOne`). No `404` of a format's route carries the `Cache-Status` of
  R-REPO-047, so the headers match too; the log keeps it ([Q-ARCH-1254](architecture.md#q-arch-1254--no-404-carries-cache-status),
  `TestR_AUTHZ_016_AMissingItemsNotFoundCarriesTheHeadersOfAHiddenOnes`).
- A format's own `404` for an item it does not hold (no such package, version, file, document, symbol or provenance; a withheld version;
  an upstream document the remote lacks) says the same "The resource does not exist." and logs its cause; a protocol that names a `404` by
  what the route addresses keeps its code, which follows the route, and a hidden item on that route answers the same code
  (OCI's and Ollama's `MANIFEST_UNKNOWN`, `BLOB_UNKNOWN`, `NAME_UNKNOWN`; Hugging Face's `X-Error-Code`). A `404` that names only the
  request's grammar or the repository's configuration keeps its text: it tells nothing about an item. Kit check 30 holds every format's
  reads to it ([Q-ARCH-1260](architecture.md#q-arch-1260--a-formats-own-404-is-the-404-of-a-hidden-item), `TestR_AUTHZ_016_KitCheck30`;
  the paths no kit route reaches: `TestR_AUTHZ_016_ADocumentTheUpstreamLacksAnswersAsAHiddenOne` of Debian and Terraform,
  `TestR_AUTHZ_016_AFileHiddenInAReadableModelAnswersAsAMissingOne` of Hugging Face).
- A refused write gets 403 whether or not the target exists, and the message names only the action
  and the coordinate the caller sent. Existence matters only once the caller holds `deploy` (to
  tell a new upload from an overwrite); a caller with `deploy` learns of existence through its own
  uploads anyway.
- A project the subject is no member of, and in which it may read no repository, answers exactly like a project that
  does not exist: on protocol and `/files/` addresses like a missing repository, and with 404 below
  `/api/v1/projects/{projectKey}` (R-AUTHZ-026). The project segment of an address never tells whether the project
  exists.
- Listings, search results and their counts contain only items the subject may read.
- On the management API, capability checks run before any lookup, so their 403 does not depend on
  whether the addressed object exists. Reads of a repository and its content
  (`/api/v1/projects/{projectKey}/repositories/{repoKey}` and below) follow the table above. Readers without
  `repositories:read-config` who are not an Owner of the project get the reduced repository document of
  [repositories-and-proxy.md](repositories-and-proxy.md).
- Error bodies follow [api-and-ui.md](api-and-ui.md) on the management API and the format's
  conventions on protocol endpoints. Audit events carry the reason codes of R-AUTHZ-029.

Acceptance criteria:

- Carol (no grants, no membership) gets byte-identical 404 responses for `GET
  /api/npm/web/npm-internal/@web%2fbutton` (exists), `GET /api/npm/web/npm-internal/@web%2fnope`
  (missing) and `GET /api/npm/nope/npm-internal/@web%2fbutton` (no such project).
- Carol's `npm publish` of `@web/nope` to `npm-internal` gets `E403`, as does her publish of the
  existing `@web/button`.
- `dotnet restore` against `nuget-internal` without a credential gets 401 with a `Basic`
  challenge, retries with the credential from `nuget.config` and succeeds.
- `npm publish` without a credential against a repository whose artifacts are `public` gets
  `E401`.
- Bob gets 403 on `GET /api/v1/users/does-not-exist` and on `GET /api/v1/users/alice` alike.

### R-AUTHZ-017 · Configurable existence hiding
Priority: **P1** · Covers: IAM-032

- `authz.hide_existence` (global) and the per-repository setting `hideExistence` (`inherit`,
  `true`, `false`) control the 404 row of R-AUTHZ-016. With `false`, a refused read gets 403 if
  the resource exists and 404 if it does not. This is meant for troubleshooting, not production.
- The anonymous 401 and the write-type 403 are not configurable.
- On a virtual repository the setting changes only the answer to a refused endpoint gate: with
  `false`, a caller without `read` on the virtual repository gets 403 instead of 404. Content in
  members the caller cannot read is answered as missing whatever the setting of the virtual
  repository or of the member (R-AUTHZ-009 rule 8), so the setting can never turn a virtual
  repository into an existence oracle for its members.

Configuration:

```yaml
authz:
  hide_existence: true  # default (proposed)
```

Acceptance criteria:

- With `hideExistence: false` on `npm-internal`, Carol gets 403 for `@web/button` (exists) and
  404 for `@web/nope`; with the default she gets 404 for both.
- With `hideExistence: false` on `npm-all` and on `npm-internal`, Bob, who may read `npm-all` and
  `npmjs` but not `npm-internal`, gets 404 through `npm-all` for `@web/button`, which exists only
  in `npm-internal`. Carol, without `read` on `npm-all`, gets 403 there.

### R-AUTHZ-018 · Package ownership
Priority: **MVP** · Covers: quader-only

Package ownership makes "a CI job may write the packages it produces" hold even when several
principals hold `deploy` on overlapping name patterns: the first publish claims the name for the
owner its grant designates, and later changes are reserved to the owners and to holders of
`manage`. The CI side (which grants claim for a GitLab project, and the CI owner identity) is
specified in [ci-federation.md](ci-federation.md) (R-CI-015); the store, the general rules and the
administration operations are specified here.

When ownership is checked:

- Every local repository whose format has package names carries `packageOwnership`: `enforce` or
  `off` (a field of the repository in [repositories-and-proxy.md](repositories-and-proxy.md)). A
  new npm or NuGet local repository MUST get `enforce` when the create request does not set the
  field (Q-AUTHZ-2); `off` is an explicit choice per repository. The default is a fact of the format
  in the format catalog, and it is stored with the document: a replace that omits the field, or a
  merge patch that sets it to `null`, reverts it to the default like every omitted setting
  (R-REPO-011, Q-AUTHZ-155).
- Independently of that setting, ownership is checked for every write that a CI inline grant with
  `ownership: bind_project` allows (R-CI-015). Writing inline grants carry `bind_project` unless
  they say otherwise (R-AUTHZ-014, Q-AUTHZ-6).
- Ownership applies only to coordinates with a package name. A write to a coordinate without one
  (a raw file outside any package, a repository of a format without package names) passes the
  ownership check, also under a `bind_project` grant.
- A delete through `/files/` or the items API ([storage.md](storage.md) R-STOR-018) is a mutating
  operation on every package whose files it removes: a file, a package folder or a whole scope. The
  question is asked for each of those packages, in name order under its package row lock, in the
  transaction that removes the files or that queues the job removing them, before anything is
  removed; one refusal refuses the whole delete (Q-AUTHZ-161). The job asks it again for the files
  of each of its batches, in the batch's transaction, on the caller as it stands then; a refusal
  there fails the job and keeps what is left ([storage.md](storage.md) Q-STOR-190).
- A restore from the trash can and a permanent removal from it ([storage.md](storage.md) R-STOR-023) are mutating operations on every
  package whose files they bring back or remove. The restore asks for each package in name order under its package row lock, in its
  transaction, before its first unit; a refused package's units stay in the trash can with `package_owned_by_other_owner` and the others
  come back. The permanent removal asks as a delete does: a refusal at its start refuses it whole, and each of its transactions asks
  again. Neither claims a name or adds an owner.
- A file that joins a version the package holds (another platform's file, a provenance, a documentation) is a mutating operation on the
  package, by a request or by a copy ([storage.md](storage.md) Q-STOR-861).
- Ownership is recorded per ownership domain and normalized package name. In the MVP the domain is
  the repository (`repo:<repositories.id>`); P1 adds shared domains (R-AUTHZ-020), and until then
  `ownershipDomain` is refused with a 422 and the reason `not_for_kind` rather than ignored (Q-AUTHZ-155). Remote
  and virtual repositories have no ownership; writes through a virtual repository are checked on
  its deploy target.
- The check reads rows, so it runs in the writer's commit transaction, after the actions were
  decided and under the writer's package row lock, never in the decision of the actions
  (R-AUTHZ-015 `OwnershipCheckTx`, Q-AUTHZ-154). The writer states whether the operation publishes
  a version and whether the package held a stored version before it. That first is the package's: copies of versions a remote fetched
  count, unlike in the first publish of a name ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-048).

Owner identities:

| Owner | Who counts as owner |
|---|---|
| `user:<name>` | That user |
| `group:<name>` | Every subject whose principal set contains the group |
| `sa:<name>`, `sa:<projectKey>/<name>` | That service account; a project's account owns names only in its project's repositories (R-AUTHZ-026) |
| `ci:<issuer>/<mapping>`, `ci:<issuer>/<projectKey>/<mapping>` | Every CI token issued through that mapping |
| `ci:<issuer>:repo:<repository id>` | Every CI token whose issuance record names that issuer and repository ID (R-CI-015, R-CI-031) |

A subject's owner identities are its principal set plus, for a CI token, its project identity.

Rules:

1. **Mutating operations** (those marked "Ownership" in R-AUTHZ-007) on a package name in a
   checked domain require, besides the action, one of:
   - the name is unclaimed (no claim, or released), has no stored version and lies under no
     reservation; a publish claims it (rule 2), any other operation leaves it unclaimed
     (Q-AUTHZ-154);
   - the name is unclaimed, has no stored version and lies under a reservation, and one of the
     subject's owner identities is an owner of the reservation;
   - one of the subject's owner identities is an owner of the name;
   - the subject holds `manage` on the coordinate;
   - the subject holds `content:bypass`.

   Otherwise the operation gets 403 `package_owned_by_other_owner`, or 403 `name_reserved` for a
   new name under a reservation (audit reason `deny.ownership`, with the reservation's pattern).

   **Reservations** (the owner's #32-D1, [Q-AUTHZ-344](#q-authz-344--a-name-reservation-is-a-manual-claim-with-owners)).
   A manual namespace claim of the repository may name owners
   ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-023): `@acme/*`, `Acme.*`,
   `team/**`, `acme.*`, `acme-*`. The most specific reserved claim that covers a name decides; a
   claim without a reservation does not take part, however specific, so the auto claim of a
   released name cannot reopen a reserved prefix. A reservation decides only names without owners
   and without versions: an owned name keeps rule 1's owners, a name with versions rule 3. A
   reservation whose last owner was deleted stays closed: only `manage` and `content:bypass` start
   a name under it (rule 6, R-AUTHZ-031). A reservation never grants: its owners still need
   `deploy`. It is read in the commit transaction with the ownership rows, so every format whose
   writer asks the ownership check gets it with no code of its own; it is in force only while
   `packageOwnership` is `enforce`. The text of `name_reserved` names the name, the pattern and the
   repository, never an owner: "`@acme/new` lies under the reservation `@acme/*` of
   web/npm-internal; an owner of the reservation or a holder of manage can publish it or add you."
   A generic repository has no names, so no reservation (#32-D2, H-21).

   **Spellings** ([Q-AUTHZ-66410](#q-authz-66410--a-reservation-and-an-owner-hold-for-every-spelling-a-format-takes-as-one-name)).
   Where a local repository holds one spelling of a name, the spellings are one name to this rule:

   | Format | One name | A reservation with `*` |
   |---|---|---|
   | CRAN, Go, Helm, Pub, RubyGems | the spellings that differ by case | covers every spelling |
   | npm | the names that differ by case, `-`, `_` and `.` (R-NPM-002) | covers names as they are written |
   | every other | as the format's name rule compares names | the same |

   A name without a claim and without a version is decided by the owners of its claimed other spelling, before a
   reservation: they, `manage` and `content:bypass` start it, everyone else gets 403
   `package_owned_by_other_owner`, which does not name the other spelling. What starts belongs to the same owners.

   The first version of a name in a local repository must in addition pass the shadowing check of
   [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-048 (R-AUTHZ-007, "First version
   of a name"), also in a repository where ownership is not checked. When a remote member of a
   virtual repository that contains the local repository serves the name, the write also needs
   `manage` on the coordinate, `content:bypass`, or a manual namespace claim of the local
   repository that covers the name (R-REPO-023); otherwise it gets 403 `shadows_remote_package`
   (audit reason `deny.shadowing`). An unclaimed name (first bullet above) does not pass this check
   by itself, and a refused write creates no ownership claim. From P1 the same applies to copy,
   move and trash-can restore targets.
2. **Claim on first publish.** The owners of a newly claimed name are:
   - if a reservation with owners covers the name: the reservation's owners, with the reason
     `reserved`, whoever published it (a member of the owning group, a holder of `manage`,
     `content:bypass`); a reservation without owners leaves the claim to the bullets below;
   - if another spelling of the name is claimed and has owners (rule 1): those owners, each with its reason there;
   - if a CI inline grant with `ownership: bind_project` allowed the write: the token's project
     identity only;
   - if `content:bypass` allowed it: the user or service account itself;
   - otherwise: the principals of every grant that allowed `deploy` on the coordinate. A grant to
     group `team-web` makes `group:team-web` the owner, so every team member may publish later
     versions. A policy entry or inline grant of a CI mapping without `bind_project` makes the
     mapping the owner.
   - a project role that allowed `deploy` (R-AUTHZ-026) makes the member through which the role came an owner: the
     group whose membership carries the role, or the user for its own membership; a project role is never an owner
     identity of its own.
3. **Unclaimed names with existing versions** (data imported before ownership existed, ownership
   switched on later, owners released) need `manage` for every mutating operation. A successful
   publish by a `manage` holder claims the name by rule 2. Nobody takes over an existing package
   merely by holding `deploy`.
4. **Deleting every version does not release the name.** Owners stay recorded; releasing is an
   explicit operation (R-AUTHZ-019).
5. **Concurrency.** The claim is an insert into `package_ownership` in the write transaction,
   guarded by the primary key. Of two concurrent first publishes, on one replica or on two, one
   commits the claim; the other then sees an owned name, is checked by rule 1 and is refused unless
   it is an owner. The claim runs as `INSERT … ON CONFLICT DO NOTHING`, followed by a read of the
   owners in the same transaction. The check reads the claim row with `FOR UPDATE` first, so the
   check and the claim of one write and every owner change of the name (R-AUTHZ-019) run one after
   the other; a name without a row has nothing to lock, and the primary key decides
   (Q-AUTHZ-154). Under `READ COMMITTED` the insert waits for the concurrent claim
   and then does nothing, and the following read sees that claim, because each statement takes a
   new snapshot ([transaction isolation](https://www.postgresql.org/docs/current/transaction-iso.html#XACT-READ-COMMITTED)).
   The publish therefore needs no retry. No advisory lock, no Valkey lock and no session state is
   needed, so the claim works through a transaction-mode pooler
   ([architecture.md](architecture.md) R-ARCH-019).
6. **Principal deletion** removes the principal's owner entries. A name whose last owner
   disappears this way stays claimed and falls under rule 3, whether or not it holds versions: every
   mutating operation needs `manage`, and a publish by a `manage` holder claims it again
   (R-AUTHZ-031 "Released names stay closed").
7. **Display.** CI project owners keep `project_path` as a display value, updated on every publish
   (R-CI-015).
8. **Repository deletion** removes the ownership rows of the repository's domain in the transaction
   that deletes the repository row, after the row has gone and the writes that name the repository by a
   foreign key have ended ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-013, Q-AUTHZ-156,
   Q-AUTHZ-33690); the domain is text and carries no foreign key.

Data model:

```sql
CREATE TABLE package_ownership (
  domain        text NOT NULL             -- 'repo:<repositories.id>' or 'domain:<name>' (R-AUTHZ-020);
    CHECK (domain ~ '^(repo:[0-9]+|domain:.+)$'),  -- no foreign key: rule 8 removes a repository's rows
  format        text NOT NULL,
  package_name  text NOT NULL,            -- normalized name (R-AUTHZ-005)
  name_fold     text COLLATE "C" NULL CHECK (name_fold <> ''),  -- the key of the name's spellings (rule 1)
  state         text NOT NULL CHECK (state IN ('claimed', 'released')),
  claimed_at    timestamptz NOT NULL DEFAULT now(),
  claim_event   uuid NULL,                -- the claim's ID, carried by its audit event (R-AUTHZ-029, Q-AUTHZ-158)
  PRIMARY KEY (domain, format, package_name)
);
CREATE INDEX package_ownership_fold ON package_ownership (domain, format, name_fold) WHERE name_fold IS NOT NULL;

CREATE TABLE package_owner (
  id            uuid PRIMARY KEY,
  domain        text NOT NULL,
  format        text NOT NULL,
  package_name  text NOT NULL,
  owner_kind    text NOT NULL CHECK (owner_kind IN ('principal', 'ci_repository')),
  principal_id  uuid NULL REFERENCES principal (id) ON DELETE CASCADE,  -- user, group, sa, ci_mapping
  ci_issuer_id  uuid NULL,                                            -- ci_repository only; the foreign key to
                                                                      -- ci_issuers (ON DELETE CASCADE) is added
                                                                      -- NOT VALID and validated in M4 (Q-ARCH-191)
  ci_repository_id text NULL CHECK (octet_length(ci_repository_id) <= 1024),  -- ci_repository only: the repository of the
                                                                      -- normalised identity (ci-federation.md R-CI-031)
  display       text NOT NULL,            -- name, or the repository path of the latest publish
  reason        text NOT NULL CHECK (reason IN ('first-publish', 'added', 'pre-assigned', 'reserved')),
  added_by      uuid NULL REFERENCES principal (id) ON DELETE SET NULL,
  added_at      timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (domain, format, package_name)
    REFERENCES package_ownership (domain, format, package_name) ON DELETE CASCADE,
  CHECK ((owner_kind = 'principal')  = (principal_id IS NOT NULL)),
  CHECK ((owner_kind = 'ci_repository') = (ci_issuer_id IS NOT NULL AND ci_repository_id IS NOT NULL))
);
CREATE UNIQUE INDEX package_owner_unique ON package_owner
  (domain, format, package_name,
   coalesce(principal_id::text, ci_issuer_id::text || ':' || ci_repository_id));
CREATE INDEX package_owner_principal ON package_owner (principal_id) WHERE principal_id IS NOT NULL;
CREATE INDEX package_owner_added_by  ON package_owner (added_by) WHERE added_by IS NOT NULL;
```

Acceptance criteria:

- GitLab projects 4711 (`acme/web/frontend`) and 4712 (`acme/mobile/frontend`) both render the
  allowed name `@acme/frontend` (see [Worked examples](#worked-examples)). Project 4711 publishes
  1.0.0 first; the pipeline of 4712 then runs `npm publish` of 1.0.1 and gets `E403` with
  `package_owned_by_other_owner`; 4711 publishes 1.0.1 successfully.
- Alice publishes `@web/new-lib` through the `team-web` grant; Dave, also in `team-web`, publishes
  the next version successfully. Erin, a `developer` of `web` through her own membership and in no group, publishes
  `@web/erin-lib` and becomes its owner as `user:erin`.
- `@legacy/util` was imported with versions and no owner. Alice, holding `deploy` but not
  `manage`, gets 403 on `npm publish`; `lead-web`, holding `deploy` and `manage`, succeeds, after
  which the name is owned by rule 2.
- Two `npm publish` runs of one new name by different, non-co-owning principals, started at the
  same moment on different replicas: exactly one succeeds.
- A local npm repository and a local NuGet repository created without `packageOwnership` both read
  back `"local": {"packageOwnership": "enforce", …}`.
- `npm-all` = [`npm-internal`, `npmjs`], all of project `web`; the stub upstream of `npmjs` serves `lodash`. Service
  account `ci-bot` holds `deploy`, but not `manage`, on `npm-internal`. Its `npm publish` of
  `lodash@4.17.22` through `npm-all` gets `E403` `shadows_remote_package`, and no ownership claim
  for `lodash` exists afterwards. `lead-web` pre-assigns `sa:ci-bot` as owner of `lodash`
  (R-AUTHZ-019); the same publish is refused again with `shadows_remote_package`, because an owner
  record is not a namespace claim. After `lead-web` sets the manual namespace claim `lodash` on
  `npm-internal` (R-REPO-023), the publish succeeds.
- `lead-web` (`manage` on `npm-internal`) reserves `@acme/*` for `group:team-web`. `team-mobile`,
  holding `deploy` on `@acme/*`, gets `E403` `name_reserved` on `npm publish` of `@acme/new`,
  directly and through `npm-all`; Dave of `team-web` publishes it, and its owners read back
  `group:team-web` with the reason `reserved`; Alice of `team-web` publishes the next version.
  After the reservation's last owner is deleted, `team-web`'s members get `name_reserved` and
  `lead-web` still publishes.
- Every format with package names answers a write whose claim the rule refuses, at the commit or in the early check, with that
  `403 package_owned_by_other_owner` in the format's own error shape, and stores nothing: kit check 27
  ([architecture.md](architecture.md) R-ARCH-010), in process, milliseconds per format.
- Every format with package names asks the rule with `FirstVersion` exactly when the name held no live version (neither trashed nor
  deleted) before the request, and a format whose local repositories take claims asks `AutoClaim` with a first version's claim and for
  no other: kit check 27 over every change case
  ([Q-ARCH-1102](architecture.md#q-arch-1102--check-27-holds-the-ownership-calls-of-every-case-to-the-hosts-live-versions)). A case that
  changes a package without a claim in its commit fails it
  ([Q-ARCH-1565](architecture.md#q-arch-1565--the-kit-refuses-a-commit-that-changes-a-package-without-its-claim)).

### R-AUTHZ-019 · Package ownership API
Priority: **MVP** · Covers: quader-only

The package name is one path segment, percent-encoded (`@acme%2Ffrontend`); the server MUST accept
an encoded `/` in that segment.

| Method and path | Purpose | Status | Required |
|---|---|---|---|
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/packages/{packageName}/owners` | Read state and owners | 200; 404 per R-AUTHZ-016 | `read` on the coordinate |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/packages/{packageName}/owners` | Add an owner. On a name that is unclaimed and has no version, this pre-assigns it: the name is claimed for the given owner before anything is published. | 201; 403; 409 `already_exists` (already an owner); 422 with the reason `unknown` | an owner that may publish the name (`deploy` on the coordinate, decided at the change), `manage` on the coordinate, or `content:bypass`; pre-assigning needs `manage` or `content:bypass` |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/packages/{packageName}/owners/{owner}` | Remove an owner | 204; 403; 404; 409 `last_owner` unless `?release=true` | as for adding; `release=true` needs `manage` or `content:bypass` |
| `GET /api/v1/package-owners?owner={owner}&repository={projectKey}/{repoKey}` | Names owned by an identity, for offboarding and transfers: the entries that name the identity itself, not those of its groups | 200, cursor paging per [api-and-ui.md](api-and-ui.md) | `policies:read`, or the caller is that owner (directly or as group member); such a caller sees only names of repositories it may read (R-AUTHZ-016) |

```json
{
  "repository": "web/npm-internal",
  "domain": "web/npm-internal",
  "format": "npm",
  "package": "@acme/frontend",
  "state": "claimed",
  "checked": true,
  "reservation": {"pattern": "@acme/*", "repository": "web/npm-internal"},
  "owners": [
    {
      "owner": "ci:gitlab-internal:project:4711",
      "display": "acme/web/frontend",
      "reason": "first-publish",
      "addedAt": "2026-10-28T09:12:44Z",
      "addedBy": null
    }
  ]
}
```

- Add request: `{"owner": "group:team-web"}` or `{"owner": "ci:gitlab-internal:project:4712"}`.
- `reservation` is the most specific reservation of the repository that covers the name, `null` for
  none or while `packageOwnership` is `off`; an owner's `reason` is `first-publish`, `added`,
  `pre-assigned` or `reserved` (R-AUTHZ-018 rule 2). `checked` is whether the repository's
  `packageOwnership` is `enforce`, so that the owners decide the name's next version; a package's page names
  owners only where it is (R-API-048, #113 A4).
- Every reader sees `owner`, `display`, `reason` and `addedAt`. `addedBy` the read answers to an internal caller (R-AUTHZ-030) at the main
  installation's own door and as `null` to everyone else
  ([Q-AUTHZ-1142](#q-authz-1142--who-added-an-owner-is-named-to-an-internal-caller)). A user's `id`, `displayName` and `avatarUrl` it answers
  to whom the project names its people ([Q-AUTHZ-9100](#q-authz-9100--an-owners-id-display-name-and-avatar-are-told-to-whom-a-project-names-its-people)).
- **An owner without the right to publish changes nothing.** An owner entry outlives the rights it came with (a member removed from the
  project, a policy entry removed, the repository moved), so the owner path also asks of the principal what a publish of the name asks,
  `deploy` on the coordinate, decided on the index of the change; a token's scope is asked as "An owner's narrowed token" below says.
- An owner may hand a package over (add the new owner, then remove itself). Removing the last owner
  without `release=true` is refused. With `release=true` the name is `released`: it is unclaimed
  again, so rule 1 and rule 3 of R-AUTHZ-018 decide its next publish. The owners are read under the
  claim row's lock, so two removals of the last two owners, on one replica or on two, run one after
  the other and the second answers 409 `last_owner`.
- A name with no owner left to ask (unclaimed, released, or claimed after its last owner was
  deleted) takes an owner only from `manage` or `content:bypass`; on an unclaimed name with
  versions this claims it with the reason `added`, without versions with `pre-assigned`.
- The owner identities that can be added are those of R-AUTHZ-018's table: `user:`, `group:`,
  `sa:` (with or without a project), `ci:<issuer>/<mapping>` and `ci:<issuer>/<projectKey>/<mapping>`, and from M4
  `ci:<issuer>:repo:<id>` (R-CI-015); a service account of another project than the repository's is 422
  `outside_project` (R-AUTHZ-026) and one of another repository `outside_repository` (R-AUTHZ-039), each to a caller with
  `identities:read`; to every other caller both are `unknown`, as an account that does not exist
  ([Q-AUTHZ-1140](#q-authz-1140--an-account-of-another-project-is-named-only-to-who-may-list-the-accounts)). Every other
  reference is 422 with the reason `unknown` (Q-AUTHZ-157), and `anonymous` or `authenticated` is 422 `principal_not_allowed`
  (Q-AUTHZ-279).
  The permission is decided before the reference is looked up, and before the stored outcome of an `Idempotency-Key` is (R-API-014).
- Adding and removing are writes: a caller who may not change the owners gets 403 whether or not the
  repository or the name exists (R-AUTHZ-016). Through a session they need recent authentication
  ([api-and-ui.md](api-and-ui.md) R-API-007), like a policy change: adding an owner widens who may
  publish a name. An added owner answers 201 with `Location` of the name's owners, the resource a GET
  then shows it in. Where ownership does not exist (a remote or virtual
  repository, a format without package names, a system-only format,
  [formats/clamav.md](formats/clamav.md#q-clamav-19--a-system-only-format-has-no-package-ownership) Q-CLAMAV-19) a caller holding `manage` gets 404. Reading the owners
  is a read: 404 for a caller without `read`, byte-identical to a missing name; an unclaimed name
  reads back `"state": "unclaimed"` with no owners.
- An owner change holds the repository's row to its commit, so the removal of the repository waits for it and clears what it stored
  ([Q-AUTHZ-33690](#q-authz-33690--the-removal-of-a-repository-clears-its-ownership-rows-after-the-row-has-gone)). In a repository that
  has gone meanwhile it answers as where ownership does not exist. A caller who may change the owners and whose wait for the row runs out
  gets 503 `repository_busy` with `Retry-After`; one who may not is refused before anything is waited for.
- CI tokens never change owners. Adding, removing and releasing answer 403 `ci_token_restricted`
  for a CI token, also when its project identity is an owner. A pipeline runs the install scripts
  of its dependencies, so a CI token must not be able to hand a package to another project; a
  transfer needs a person or a service account.
- **An owner's narrowed token.** Being an owner is a fact about the principal, so a caller that
  changes owners as an owner through a token whose scope does not inherit its rights (`inherit:
  false`, also with `admin: true`) counts as an owner only where an element of the scope lists
  `manage`, the action of package ownership (R-AUTHZ-006), on the repository and the name; elsewhere
  it gets the 403 of any refused owner change. A session and an inheriting token keep the owner path.
  `manage` and `content:bypass` are decided by the decision point with the scope as before (Q-AUTHZ-240).
- npm's maintainer commands (PKG-NPM-022, P2) may later map onto these operations.

Acceptance criteria:

```sh
curl -sS -H "Authorization: Bearer $QUADER_TOKEN" \
  https://quader.example.com/api/v1/projects/web/repositories/npm-internal/packages/@acme%2Ffrontend/owners
# 200, owners as above

curl -sS -X POST -H "Authorization: Bearer $LEAD_TOKEN" -H 'Content-Type: application/json' \
  -d '{"owner":"group:team-web"}' \
  https://quader.example.com/api/v1/projects/web/repositories/npm-internal/packages/@acme%2Fnot-yet/owners
# 201: lead-web (manage on npm-internal) pre-assigns a name nobody has published yet
```

- Removing the only owner without `release=true` answers 409 `last_owner`.
- A member of `team-web`, an owner of `@acme/scoped`, adds an owner through a token with the scope
  `{"repositories": [{"repositories": ["web/npm-internal"], "packages": {"include": ["@acme/scoped"]},
  "actions": ["manage"]}]}` (201); through a token whose scope lists only `deploy` there it gets 403
  and the owners stay unchanged; through a session or a token with `inherit: true` it adds one (201).
- A CI token of project 4711, owner of `@acme/frontend`, gets 403 `ci_token_restricted` on
  `POST …/packages/@acme%2Ffrontend/owners` with `{"owner":"ci:gitlab-internal:project:4712"}`, and
  the owners stay unchanged.
- After the pre-assignment above, a CI job of any project whose grant pattern covers
  `@acme/not-yet` gets 403 `package_owned_by_other_owner` on `npm publish`.

### R-AUTHZ-020 · Shared ownership domains
Priority: **P1** · Covers: quader-only

- A local repository MAY set `ownershipDomain: <name>`. All local repositories of the same project and format
  with the same domain name share one set of ownership records (`domain = 'domain:<projectKey>/<name>'`); no domain
  spans two projects, because no repository is shared (Q-AUTHZ-206).
  Without the setting, the repository is its own domain.
- Joining a repository into a domain whose records conflict with the repository's own (the same
  name owned by different owners) is refused with 409 `ownership_conflict`, listing the conflicting
  names; an administrator resolves them through R-AUTHZ-019 first.
- Recommended use: repositories that hold the same packages at different maturity (for example
  `npm-dev` and `npm-release`) share a domain, so a name owned in one cannot be claimed by someone
  else in the other.
- Changing the setting requires `repositories:write-config`.

Acceptance criteria: `npm-dev` and `npm-release` of project `web` share domain `acme-npm`. `@acme/ui` is owned by
`group:team-web` through a publish to `npm-dev`. A member of `team-mobile` holding `deploy` on
`npm-release` gets 403 `package_owned_by_other_owner` publishing `@acme/ui` there.

### R-AUTHZ-021 · Permission policy API
Priority: **MVP** · Covers: IAM-031, ADMAPI-020, ADMAPI-021, ADMAPI-022, ADMAPI-023, ADMAPI-024

Representation:

```json
{
  "name": "team-web-publish",
  "description": "Team web publishes and tags its own npm scope",
  "resourceType": "repository",
  "project": null,
  "resources": {
    "repositories": ["web/npm-internal"],
    "packages": { "include": ["@web/*"], "exclude": [] },
    "paths": { "include": [], "exclude": [] }
  },
  "entries": [
    { "principal": "group:team-web", "actions": ["annotate", "deploy", "read"] },
    { "principal": "user:lead-web", "actions": ["deploy", "manage", "read"] }
  ],
  "inert": false,
  "warnings": [],
  "version": 4,
  "createdAt": "2026-10-28T09:12:44Z",
  "createdBy": "user:root",
  "updatedAt": "2026-10-28T10:01:02Z",
  "updatedBy": "user:sec-alice"
}
```

- `name` matches `^[a-z0-9][a-z0-9._-]{0,127}$` and is unique among the policies of no project, or among the policies
  of its project: the same name may exist in two projects and once among the global policies
  ([Q-AUTHZ-209](#q-authz-209--a-projects-policies-and-service-accounts-are-named-within-the-project-administrators-keep-instance-wide-ones)).
  `description` has at most 1024 characters; `resourceType` is `repository` (MVP) or `build` (P1, R-AUTHZ-027);
  `project` is `null` for a global policy and the key of its project for a project policy (R-AUTHZ-026). It is
  read-only: the route a policy is created under decides it (`/api/v1/permission-policies` or
  `/api/v1/projects/{projectKey}/policies`), and it is fixed at creation; a body that names another project is 422
  `immutable` ([Q-AUTHZ-186](#q-authz-186--the-project-of-a-policy-is-fixed-at-creation)). The selectors of a global
  policy are those of an instance context (`web/npm-internal`, `*/npm-*`, `@any-local:npm`), those of a project
  policy those of a project context (bare keys, R-AUTHZ-004). `entries` may be empty (a policy can be prepared before principals are added) and
  holds at most one entry per principal. `inert`, `warnings`, `version` and the timestamps are
  read-only.
- Each policy addresses exactly one resource type, so the catalog's per-section operations
  (ADMAPI-024) are ordinary operations on a policy. Per-repository patterns are separate policies.
- CI mappings reference policies by name (R-CI-013); the binding is the policy entry of the mapping,
  so editing either side changes the same row.
- Updates are guarded by optimistic concurrency: `GET` returns
  `ETag: "<version>"`, and `PUT` and `PATCH` require `If-Match`
  ([RFC 9110 §13.1.1](https://www.rfc-editor.org/rfc/rfc9110#section-13.1.1)), answering 428
  `precondition_required` without it ([RFC 6585 §3](https://www.rfc-editor.org/rfc/rfc6585#section-3))
  and 412 `precondition_failed` on a version mismatch. `If-Match: *` is the deliberate blind write
  ([api-and-ui.md](api-and-ui.md) R-API-012, Q-API-2). A `PATCH` is applied to the current
  representation and written like a `PUT` conditional on the version it was computed from, so
  even `If-Match: *` never merges over a concurrent change (it answers 412 and the client retries).
- Every successful write notifies the `authz` change area in its transaction, which increments the
  authorization epoch (R-AUTHZ-028). It also emits an audit event with before and after
  (R-AUTHZ-029). The response carries the new epoch in the header `Quader-Authz-Epoch`. A later
  request names that epoch in `Quader-Authz-Min-Epoch` to see the change on whichever replica
  answers it (R-AUTHZ-032).
- Malformed JSON answers 400. Semantic validation answers 422 `validation_failed` with each problem named by its rule
  (R-API-009): `unknown` (a principal, a repository, a format, an action), `pattern`, `duplicate`, `action_not_allowed`,
  `not_for_kind` (Q-AUTHZ-452); an entry for `anonymous` or `authenticated` answers 422 `principal_not_allowed`
  (Q-AUTHZ-279). An entry for the SCIM connector answers 409 `managed_by_config`
  ([Q-AUTH-1360](identity-and-authentication.md#q-auth-1360--a-token-of-the-scim-connector-carries-the-empty-scope-and-no-policy-names-the-connector)). `pattern` also for a
  bare key in a global policy and for a selector with a `/` in a project policy (R-AUTHZ-004), and for a path pattern
  with an upper-case letter in a policy that covers a repository of a format with lower-case paths (NuGet, Q-AUTHZ-253),
  and for a path pattern the format of a covered repository places inside a package (Q-AUTHZ-255), and for every path pattern
  that restricts a covered repository whose packages have no path, with the repository named on the problem (Q-AUTHZ-343);
  for a project policy also `outside_project` and `auto_join` (R-AUTHZ-026). Warnings do not block saving:
  `path_patterns_on_package_format` (any path pattern, include or exclude, over a repository of a format with package
  names, R-AUTHZ-005), `selector_matches_nothing` and `package_patterns_hide_index` (R-AUTHZ-045).
- A project holds at most 500 policies, with at most 5,000 package and path patterns in all of them together. A create past either
  bound, and an update that adds patterns past the second, answers 409 `policy_limit_reached`, names the bound and stores nothing. Global
  policies are neither counted nor bounded
  ([Q-AUTHZ-1220](#q-authz-1220--a-project-holds-at-most-500-policies-and-5000-patterns)). Built.
- The declarative bootstrap file (configuration as code, P1,
  [operations-and-observability.md](operations-and-observability.md)) uses the same
  representation.

| Method and path | Purpose | Status | Required |
|---|---|---|---|
| `GET /api/v1/permission-policies` | List every policy, global and of every project; each item carries `project`. Sorted by `name` (`sort=-name` backwards), policies of one name by `project`, the global one first ([Q-UI-2604](api-and-ui.md#q-ui-2604--a-list-of-every-projects-policies-or-accounts-is-in-the-order-of-the-names-it-shows)). Filters: `principal=<ref>` (with `expandGroups=true`, the default, also policies granting to the principal's groups), `repository=<projectKey>/<repoKey>` (policies whose selectors cover it), `project=<key>`; cursor paging per [api-and-ui.md](api-and-ui.md) | 200; 422 unknown filter value | `policies:read` |
| `POST /api/v1/permission-policies` | Create a policy of no project | 201 with `Location`; 400; 409 name exists among the global policies; 422 | `policies:write` |
| `GET /api/v1/permission-policies/{name}` | Read the policy of no project of that name | 200 with `ETag`; 404 | as for list |
| `PUT /api/v1/permission-policies/{name}` | Replace (the name is immutable) | 200; 400; 404; 412; 422; 428 | as for create; an instance-wide policy has no delegated manager (R-AUTHZ-025) |
| `PATCH /api/v1/permission-policies/{name}` | Change members by JSON merge patch (R-API-013); an array such as `entries` is replaced as a whole (Q-AUTHZ-26) | as for `PUT` | as for `PUT` |
| `DELETE /api/v1/permission-policies/{name}` | Delete (`If-Match` optional) | 204; 404; 412 | as for create |
| `GET /api/v1/projects/{projectKey}/policies` | List the project's policies. Filters: `principal=<ref>` with `expandGroups`, `repository=<repoKey>`; cursor paging. To a caller without `policies:read` an unknown value selects nothing and the principal's groups are not expanded (Q-AUTHZ-197) | 200; 403 `expandGroups=true` without `policies:read`; 404; 422 unknown filter value, with `policies:read` | `policies:read` or an Owner of the project (R-AUTHZ-026); a delegated manager of one of its policies is answered the policies it manages (R-AUTHZ-025) |
| `POST /api/v1/projects/{projectKey}/policies` | Create a policy of the project | 201 with `Location`; 400; 404; 409 name exists in the project, or a bound of the project is reached; 422 | `policies:write` or an Owner of the project |
| `GET`, `PUT`, `PATCH`, `DELETE /api/v1/projects/{projectKey}/policies/{name}` | Read, replace, merge patch and delete a policy of the project, as for a global policy | as for a global policy | as for the project's list (read) and create (writes); a delegated manager of the policy reads, replaces and patches it, never deletes it (R-AUTHZ-025) |
| `POST /api/v1/authz/validate-policy` | Validate without storing; returns errors, warnings, the repositories the selectors currently cover and `virtualOnly`, whether every selector names only virtual repositories (Q-AUTHZ-452), also while the policy has errors; a policy of a project names it in `project` | 200 | `policies:read`; an Owner of the named project for a policy of it; a delegated manager of the named policy, whose draft is validated with the description, the resource type and the resources as they are stored (R-AUTHZ-025) |

Acceptance criteria:

- Create, read, replace without `If-Match` (428, nothing stored), replace with a stale `If-Match`
  (412), replace with the current one (200) and delete (204), all through `curl`; each change
  appears as one audit event.
- A `PUT` returns epoch `n`. The next request through the Service with
  `Quader-Authz-Min-Epoch: n` observes the change on whichever replica answers it. Without the
  header, every replica observes it within 1 s (p99 over 100 trials) while Valkey is available, and
  within `cluster.epoch_poll_interval` plus 1 s while Valkey is stopped.
- `GET /api/v1/permission-policies?principal=user:alice` returns `team-web-publish` (through
  `group:team-web`); with `expandGroups=false` it does not.
- `POST /api/v1/permission-policies` with the selector `npm-internal` answers 422 `invalid_pattern`; with
  `web/npm-internal` it answers 201. A policy `team-web-publish` created with
  `POST /api/v1/projects/web/policies` and the selector `npm-internal` exists beside it, reads back with
  `"project": "web"`, and `GET /api/v1/permission-policies?project=web` lists it and not the global one.

### R-AUTHZ-022 · Role binding API
Priority: **MVP** · Covers: IAM-002, IAM-016, ADMAPI-001

| Method and path | Purpose | Status | Required |
|---|---|---|---|
| `GET /api/v1/roles` | The fixed roles and their capabilities (R-AUTHZ-010) | 200 | any authenticated subject |
| `GET /api/v1/role-bindings?role=&principal=` | List bindings | 200 | `roles:read` |
| `PUT /api/v1/role-bindings/{role}/{principalRef}` | Bind (idempotent) | 201 new, 200 existing (a binding from the configuration stays one, Q-AUTHZ-171); 409 `auto_join_admin_conflict`, `managed_by_config` for the SCIM connector (Q-AUTH-660); 422 `role_not_allowed`, unknown role or principal | `roles:write` |
| `DELETE /api/v1/role-bindings/{role}/{principalRef}` | Unbind | 204; 404; 409 `role_binding_managed_by_configuration` for a binding from the configuration (R-AUTHZ-010) | `roles:write` |
| `GET /api/v1/authz/me` | The caller's effective capabilities, scope summary, principal set, whether it is internal (`internal`, R-AUTHZ-030) and its project memberships with their roles (`projects`: `[{"key": "web", "role": "owner"}]`, R-AUTHZ-026) | 200 | any subject |

- `principalRef` is percent-encoded (`group:platform-admins`, `sa:ci-bot`, `sa:web%2Fpartner`).
- Binding any role to an auto-join group is refused with 409 `auto_join_admin_conflict`; the
  identity page refuses the reverse (R-AUTH-019).
- A bind answers the binding as it is stored, read in the transaction that writes it. When it cannot be read, the bind
  answers the failure and stores nothing.
- No change is refused because it leaves no active user or service account holding `admin`:
  unbinding `admin`, disabling or deleting a holder, deleting its group and removing it from its
  group succeed like any other change, and so does the dormancy task's disable (R-AUTH-021). An
  installation may run without an administrator; the local administrator, switched on or off in
  the Helm values at any time (`secrets.breakGlass.existingSecret`, R-AUTH-014), is the way back
  ([Q-AUTHZ-360](#q-authz-360--an-installation-may-run-without-an-administrator-and-a-project-without-an-owner)). The journal replay prints a line when no administrator is left (R-HA-054).
- `isAdmin` and `adminVia` on user records (R-AUTH-016) are derived from these bindings.

Data model:

```sql
CREATE TABLE authz_role_binding (
  role          text NOT NULL CHECK (role IN
                  ('admin', 'security-admin', 'auditor', 'repository-admin', 'webhook-admin')),
  principal_id  uuid NOT NULL REFERENCES principal (id) ON DELETE CASCADE,
  granted_by    uuid NULL REFERENCES principal (id) ON DELETE SET NULL,
  granted_at    timestamptz NOT NULL DEFAULT now(),
  source        text NOT NULL DEFAULT 'api' CHECK (source IN ('api', 'configuration')),  -- Q-AUTHZ-170
  PRIMARY KEY (role, principal_id)
);
```

Acceptance criteria: `PUT /api/v1/role-bindings/admin/group:platform-admins` by an administrator
answers 201, and repeating it answers 200. `DELETE` of the only `admin` binding while the
local administrator is disabled answers 204, and no `admin` binding is left.

### R-AUTHZ-023 · Permission checks for the caller
Priority: **MVP** · Covers: UI-005

The UI (INV-17) and scripts need to know what the caller may do, without learning anything about
other principals.

- `POST /api/v1/authz/check` evaluates up to 100 checks for the caller's own credential, scope
  included:

```json
{
  "checks": [
    { "repository": "web/npm-internal", "package": "@web/button", "action": "deploy" },
    { "repository": "web/npm-internal", "path": "@web/button/-/button-1.2.0.tgz", "action": "delete" },
    { "repository": "web/npm-all", "action": "read" }
  ]
}
```

```json
{ "results": [ { "allowed": true }, { "allowed": false }, { "allowed": true } ], "epoch": 1842 }
```

- `repository` is the qualified name `<projectKey>/<repoKey>`. A check on a repository the caller cannot see answers
  `allowed: false`, exactly as for a missing repository or project. A check that names a package and no path asks about
  the package as a whole and is decided on the path of its package document, as a listing row is (R-AUTHZ-005,
  Q-AUTHZ-250). A check that names a path is decided on the coordinate `/files/` decides the path on: the package and the
  version the repository's format gives it (R-EP-014). It answers `allowed: false` whatever the grants say when the path
  is not canonical, or when it also names a package that is not the package of its path (Q-AUTHZ-252). A check that names
  neither a package nor a path asks whether the caller may do it **anywhere in the repository**: a repository-level coordinate,
  which matches every grant whose selectors cover the repository whatever its path patterns (R-AUTHZ-005). The UI asks it where no
  path is chosen yet, a copy's target and the trash can's menu item and acts
  ([Q-API-549](api-and-ui.md#q-api-549--anywhere-in-this-repository-is-the-check-without-package-and-path)). Checks of
  package-mutating actions include the ownership rule; the ownership rows of
  all checks of one call are read with one query, so a call costs at most one database round trip
  however many checks it holds.
- Any authenticated subject may call it; anonymous callers get 401.
- The UI hides controls whose check fails; the server enforces every operation regardless.

Acceptance criteria: for Alice the example returns `[true, false, true]`; for Carol it returns
`[false, false, false]`, also when `web/npm-internal` is replaced by a name whose key or project does not exist. A caller whose
`deploy` covers `drops/**` of a generic repository alone is allowed `deploy` without a path and at `drops/a`, and refused at
`releases/1.0` (`TestR_AUTHZ_023_ChecksOverHTTP`).

### R-AUTHZ-024 · Effective permissions and decision explanation
Priority: **P1** · Covers: IAM-030, ART-031

Both halves are built: the effective read (#113, Q-AUTHZ-361) and the explanation (Q-AUTHZ-400, Q-AUTHZ-401).

- `GET /api/v1/authz/effective?repository={projectKey}/{repoKey}&package={name}` (or `&path={path}`, or
  `&namespace={namespace}`, or none of the three for the repository itself) lists every
  principal that holds actions on the coordinate, with the actions and the policies that grant
  them; the members of the repository's project are listed with their role as the source
  (`role:<projectKey>:<role>`, R-AUTHZ-026). CI mappings whose inline grant templates could render to the coordinate are listed with
  `"conditional": true` and the template, because their tokens' grants depend on claims. Required:
  `policies:read`, or `manage` on the coordinate (the answer is then limited to that coordinate).
- **The answer** (Q-AUTHZ-361) is read from the replica's grant index (`epoch`) and, in one read-only transaction, from the
  ownership rows, the repository's reserved claims and the principals' rows:

```json
{
  "repository": "web/npm-internal", "format": "npm", "class": "local",
  "package": "@acme/ui", "path": null, "namespace": null, "visibility": "private", "epoch": 1842,
  "ownership": {"checked": true, "state": "unclaimed", "versions": false, "owners": [],
                "reservation": {"pattern": "@acme/*", "owners": [{"owner": "group:team-web", "reason": "reserved", "…": "…"}]}},
  "principals": [
    {"principal": "group:team-web", "kind": "group", "name": "team-web", "id": null, "displayName": null, "avatarUrl": null,
     "project": null, "actions": ["annotate", "deploy", "read"],
     "sources": [{"kind": "policy", "name": "team-web-publish", "project": "web"}, {"kind": "role", "project": "web", "role": "developer"}],
     "publish": "owner", "ownerIdentities": [], "covers": null, "conditional": false}
  ]
}
```

  - `sources` name a policy (its name within its project), a project role, the repository's own service account (`account`,
    R-AUTHZ-039), a system role that holds `content:bypass` (`system-role`), or a CI mapping's inline grant (`ci-inline` with its
    ordinal, and its selectors and patterns as `template` where they render from a job's claims). A principal that holds its actions
    through a group is listed as the group, as the policies name it; the group's page lists its members and the CI view the mappings that
    carry its grants.
  - `publish`, for a local repository, applies R-AUTHZ-018 and the reservation to what the principal holds, in the order of rule 1:
    `bypass` (`content:bypass`), `none` (no `deploy`), `manage` (`deploy` and `manage`), `free` (ownership not checked, or a name
    nobody owns or reserves), `owner` (an owner of the name, or of the reservation that decides a name without owners and versions,
    itself or through an owning group it is a member of), `not-owner` (the name has other owners, lies under another's
    reservation, or needs `manage`: claimed without owners, or versions without a claim). `null` for a remote or virtual repository.
    A name that its claimed other spelling decides shows that one's state, and its owners to a caller who holds `policies:read` or may
    read that spelling; to every other caller `publish` is `null` where those owners decide.
    A CI mapping whose grant binds the project is judged by the name's owners also where the repository does not check ownership.
  - `ownerIdentities`, for a CI mapping, are the CI projects (`ci:<issuer>:repo:<id>`, R-CI-015) through which its `publish` is
    `owner`: those among the owners that decide the name whose issuer is the mapping's and whose jobs its condition can admit. Only
    their jobs publish. Empty for every other principal and for a mapping that is an owner itself
    ([Q-AUTHZ-17000](#q-authz-17000--a-ci-mapping-is-an-owner-through-the-ci-projects-its-jobs-can-come-from)).
  - `namespace` (a namespace of the format, as the page of a name names it, R-UI-220) asks for a new name of it: `ownership`
    carries the most specific reservation that covers every name of it, and each principal's `covers` says whether its actions
    reach every name (`all`, proven) or only some (`some`: a pattern that narrows inside it, or one that cannot be proven to cover
    it). A format without namespaces, or a text that is no namespace of it, answers 404.
  - `visibility` is the level of the repository's artifacts (R-AUTHZ-033): a level reads for more than the listed principals. A
    token's scope can narrow its holder further. Disabled principals hold no working credential and are left out.
  - A caller without `policies:read` gets the refusal of a read of the coordinate first (404 where the repository hides,
    R-AUTHZ-016), then 403 naming `manage`. At most one of `package`, `path` and `namespace` (400 otherwise). A path is decided on
    the package its format gives it, as R-AUTHZ-023's check does. An answer records no audit event, as no read of the policies
    does; a refusal is audited as every refused decision (R-AUTHZ-029).
- `POST /api/v1/authz/explain` answers why a subject can or cannot take actions on a coordinate: the decision for each action,
  with the trace of the evaluator that enforces it (R-AUTHZ-015), run in trace mode; nothing of the rules is written for display
  (R-API-034). The question:

```json
{"principal": "user:alice", "repository": "web/npm-internal", "package": "@acme/frontend", "actions": ["deploy"], "endpoint": null}
```

  - **Who**: `principal` (a reference of R-AUTHZ-002: a user; a group, as what its membership gives; a service account; a CI
    mapping, as its policy grants and its inline grants, a grant that renders from a job's claims `conditional`; or `anonymous`),
    or `token` (the ID of a personal, technical or CI token: its owner as it is now, with the token's scope and a CI token's frozen
    grants), or neither, the caller's own credential as it authenticated the request. At most one of the two.
  - **Where**: `repository` and at most one of `package` and `path`; a path is decided on the package its format gives it, as the
    check of R-AUTHZ-023 decides it, and its exposure on the version too. `endpoint` applies the exposure rules of a configured endpoint and names the rule that admits
    or the reason that hides; without it the exposure of no endpoint is applied, which the answer says.
  - **What**: `actions`, one to six of R-AUTHZ-006, each explained in full: a read as a metadata read, any other action as a write,
    as R-AUTHZ-023's check decides them.

  The answer:

```json
{
  "decision": "deny", "reason": "deny.ownership", "status": 403, "conditional": false,
  "subject": {"principal": "user:alice", "kind": "user", "principals": ["user:alice", "group:team-web"], "internal": true,
              "projectRole": {"project": "web", "role": "developer", "via": ["group:team-web"]},
              "capabilities": [], "scope": null, "token": null, "projectIdentity": null},
  "coordinate": {"repository": "web/npm-internal", "class": "local", "format": "npm", "package": "@acme/frontend", "path": null,
                 "actions": ["deploy"], "endpoint": null},
  "steps": [
    {"check": "principal", "action": null, "result": "allow", "decides": false, "detail": "The principal is active.", "…": "…"},
    {"check": "grant", "action": "deploy", "result": "allow", "decides": false, "reason": "allow.grant",
     "sources": [{"kind": "role", "project": "web", "role": "developer", "via": "group:team-web"},
                 {"kind": "policy", "name": "team-web-publish", "project": "web", "via": "group:team-web"}]},
    {"check": "ownership", "action": "deploy", "result": "deny", "decides": true, "reason": "deny.ownership",
     "ownership": {"state": "claimed", "versions": true, "verdict": "not-owner",
                   "owners": [{"owner": "group:team-pay", "…": "…"}], "reservation": null}},
    {"check": "shadowing", "action": "deploy", "result": "info", "decides": false, "…": "…"}
  ],
  "epoch": 1842
}
```

  - `decision`, `reason` and `status` are those a request for the actions gets: the first refused action in the order asked, or
    the allow of them all; `status` is 200, 401, 403 or 404 (R-AUTHZ-016).
  - `steps` are the checks in evaluation order: `principal` or `credential` (the state of the principal or the token), then per
    action `exposure` (only with an endpoint), `repository` (unknown), `anonymous-virtual`, `virtual-gate`, `deploy-target`
    (`repository` names it, and the steps decided on it; one the endpoint of the request hides has the `exposure` `hidden`, no
    name and no step after it, and carries the decision), `bypass` (`content:bypass`), `level` (the level and whether it reads for
    the subject), `metadata-read`, `grant` (every source that gives the action, also after the first: `policy` with `via`, the
    principal of the set its entry names; `role` with `via`, the member it came through; `account`, the repository's own service
    account, R-AUTHZ-039; `ci-inline` with its `ordinal` and `ownership` mode), `scope` (a token's ceiling, R-AUTHZ-013), `ci-caps`
    (that a CI token never holds `manage`), and for `deploy` on a name of a local repository `ownership` (state, versions, owners,
    the reservation and its owners, and the verdict in the words of the effective read's `publish`, R-AUTHZ-018; of a CI mapping
    explained without a token it is conditional on the job's project where a CI project owns the name) and `shadowing`
    (stated, never probed: it may ask an upstream, R-REPO-048); for a read of a remote repository `populate` (its
    `cacheFillAction`; it decides no asked action, and the explanation does not read an endpoint's `cache_fill`).
  - `result` is `allow`, `deny`, `skip` (the check does not apply here), `info` or `conditional` (only a CI job whose claims render
    to the coordinate holds the action, or publishes the name); the step that decided carries `decides`, one per allowed action and the one refusal.
  - `conditional` is true where a CI mapping explained without a token is refused an action that some of its jobs may hold, through
    an inline grant or as the owner of the name; the answer for one job needs one of its tokens.
  - A principal that is not active, and a token that is revoked or expired, answer `status` 401 with the one step that says so: it
    holds no working credential.
  - **Who may ask about whom** (Q-AUTHZ-401). Every signed-in caller explains its own credential and its own tokens by ID (a
    session or an inheriting token any of its tokens, a narrowed token only itself, as it sees only its line, R-AUTH-029).
    Naming another principal needs `policies:read` and `identities:read` (the answer names the principal's groups); naming another
    principal's token needs `tokens:read` as well. Any other caller gets 403 naming those permissions before the reference is
    resolved, the same for a token that does not exist. A CI token is refused with 403 `ci_token_restricted`, as on every operation
    of the management API that is not of the action form (Q-CI-18). A caller who explains itself gets, for a repository it may not
    read, the answer of a missing repository, byte for byte (R-AUTHZ-016), and the owners of a name only where it may read the
    package (R-API-048); a reservation's pattern is named, as the 403 of a publish names it.
  - **From where** ([Q-AUTHZ-472](#q-authz-472--the-endpoint-an-explanation-is-asked-on-decides-whether-the-repository-exists)). A
    repository that the endpoint the request came on does not expose gets that same answer of a missing one, for every caller,
    administrators included, and for every subject (R-EP-013, R-EP-014). Inside one it exposes, a package or a path it hides is
    answered with the exposure alone, and a deployment target it hides is not named. The ownership of a name is not read on an
    endpoint with exposure rules. The question's `endpoint` lifts none of these.
  - Explanations contain no token values and no claims beyond the issuance record (R-CI-020). An explanation contacts no
    upstream, records no audit event and is not counted in `quader_authz_decisions`; its ownership step reads without the
    precheck's count and audit. The work of one is bounded: at most six evaluations of the subject on the replica's index, one
    principal or token lookup, and at most two read-only transactions of at most seven statements.

Acceptance criteria: the explanation of trace row 7 of R-AUTHZ-015 names reason `deny.scope`; the explanation of a CI token by
its ID names its inline grant by ordinal with `ownership: bind_project`, and another project's token for a name the first claimed is
refused by the name's owners with `deny.ownership`; the explanation of every subject, coordinate and action has the decision the
enforcement gives. The
effective permissions of `web/npm-internal` / `@web/button` list `group:team-web` with `annotate`,
`deploy` and `read` from `team-web-publish`, and a `developer` of `web` with `annotate`, `deploy` and `read` from
`role:web:developer`. With `@acme/*` reserved for `group:team-web` (R-AUTHZ-018), the effective read of `@acme/new` gives
`group:team-web`, and a user granted `deploy` who is a member of it, `publish: owner`; `group:team-mobile` holding `deploy` on
`@acme/*` `not-owner`; a holder of `manage` `manage`; an `admin` `bypass`. `team-mobile` itself gets 403, a caller who may not
read the repository 404.

### R-AUTHZ-025 · Delegated policy management
Priority: **P1** · Covers: IAM-029

A project's Owner names a manager of one of the project's policies by giving it `manage` in an entry of that policy; the manager
then changes who is in the policy without asking the Owner for each person. One fixed rule decides what a manager may do
([Q-AUTHZ-420](#q-authz-420--delegated-policy-management-is-one-fixed-rule-for-a-projects-policies)); there is no setting.

- **Who is a manager.** A caller whose principal set (its user and its groups, R-AUTHZ-002) is named in an entry of a project's
  policy that lists `manage`, through a UI session or a token with `admin: true`, as every administration of a project
  (Q-AUTHZ-215). A holder of `policies:write` and an Owner of the project are never treated as managers: the rule applies only
  to a caller that holds neither. A service account, a CI identity and anonymous manage no policy.
- **What it reads.** The policy (`GET /api/v1/projects/{projectKey}/policies/{name}`), the project's list, which answers it the
  policies it manages and only those (`GET /api/v1/projects/{projectKey}/policies`), the validation of its draft
  (`POST /api/v1/authz/validate-policy`, with the members it cannot change taken as stored), and the project's principal lookup it
  names people from (`GET /api/v1/projects/{projectKey}/principals`, R-API-077). `GET /api/v1/authz/me` lists the policies it
  manages in `delegatedPolicies`. The declaration of these operations names it (`delegatedManager`, R-API-008); a caller the
  declaration does not admit gets the answer of a caller without the capability (403, or 404 for one that is no member of the
  project, R-AUTHZ-016).
- **What it changes.** The entries of the policy, through `PUT` and `PATCH` with `If-Match` and recent authentication as every
  policy write. A changed `description`, `resourceType` or `resources` answers 403 `delegate_policy_fixed`; `name` and `project`
  are fixed for everyone (Q-AUTHZ-186). It never creates or deletes a policy (403, or 404 for one that is no member).
- **The rule on the entries.** Compared with the stored entries, an entry it adds, changes or removes:
  - names no principal of its own set (403 `delegate_own_entry`; the problem names the group it is a member of): a manager
    neither widens its own rights, also not through one of its groups, nor locks itself out;
  - grants or takes away only actions it holds in this policy itself, never `manage` (403 `delegate_action_not_held`, naming the
    action): the actions added to an entry and the actions removed from it, an entry removed as a whole with all of its actions.
    An action of an entry it leaves as it is stays, whoever gave it; so a manager may add `deploy` to an entry that holds
    `delete` it does not hold, but may not take that `delete` away, nor remove another manager;
  - never names `anonymous` or `authenticated` (422 `principal_not_allowed`, Q-AUTHZ-279), and follows the principal rules of
    the project as an Owner does (Q-AUTHZ-175, Q-AUTHZ-197: another project's service account answers as an unknown principal).
- **Under the lock.** The rule is decided in the transaction of the write, under the policy's lock, against the version it
  replaces: whether the caller's set still holds `manage` there, the fixed members, and the difference of the entries by
  principal. A manager whose `manage` was removed in between is refused (403). `409 mappings_widened` (R-CI-013) applies as to
  every write.
- **Audit.** The event `authz.policy.updated` carries `"as": "delegated-manager"` in its details; the journal entry is the one of
  every write (R-AUTHZ-031).
- **Instance-wide policies** have no manager: they stay with the holders of `policies:write`, whatever their entries say.
- **Credentials it controls.** The spec's own set also holds every service account the manager owns or may create tokens for
  (R-AUTH-020, P1) and every CI mapping of a CI delegation whose delegate is in its set (R-CI-023). The second is built: an entry
  that names such a mapping is the manager's own (403 `delegate_own_entry`, `delegateWrite` in
  [delegate.go](../../internal/authz/delegate.go), `TestR_AUTHZ_025_AMappingOfTheManagersCIDelegationIsItsOwn`); every policy write
  refuses an entry of a delegated mapping anyway (422 `principal_not_allowed`, [Q-CI-95](ci-federation.md#q-ci-95--a-delegated-mappings-bounds-are-proven-at-its-save)),
  so the clause is the second line. Service-account owners are not built, and a project's service accounts get their tokens from the
  project's Owner, who is no manager; that clause gets its check when its feature is built.

Acceptance criteria: `lead-web` (holding `deploy`, `manage` and `read` in `team-web-publish` of project `web`, member of the group
`web-pub` that holds `annotate`, `deploy` and `read` there, and no member of the project) adds `user:dave` with `["deploy",
"read"]` (200, and the event carries `"as": "delegated-manager"`). It is refused (403) when adding `["delete"]`
(`delegate_action_not_held`) or `["manage"]` (`delegate_action_not_held`), when changing the `group:web-pub` entry
(`delegate_own_entry`) and when changing the repositories (`delegate_policy_fixed`); adding `anonymous` is 422
`principal_not_allowed`. Its list of the project's policies holds `team-web-publish` only, `/authz/me` names it, and a delete, a
create and another policy of the project answer 404. A global policy that names it with `manage` answers its `PUT` with 403. The
Owner of `web` changes the repositories of the same policy (200). Tests: `TestR_AUTHZ_025_DelegatedManagerChangesEntries` and its
neighbours in [delegate_test.go](../../internal/authz/delegate_test.go), `TestR_AUTHZ_025_ADelegateWritesThroughTheAPI` in
[test/integration/authz/delegate_test.go](../../test/integration/authz/delegate_test.go).

### R-AUTHZ-026 · Projects for delegated administration
Priority: **MVP** · Covers: IAM-051, IAM-052, IAM-057

The owner wants projects in the beta (2026-11-02), with project service accounts
([Q-AUTHZ-169](#q-authz-169--a-technical-account-for-a-project-belongs-to-the-project)); the beta plan places them in phase 5a,
before GitLab CI OIDC. In his review of 2026-11-06 he decided the model this requirement states: every repository belongs to
exactly one project and none is shared ([Q-AUTHZ-206](#q-authz-206--every-repository-belongs-to-exactly-one-project)), it is
addressed inside its project ([Q-REPO-212](repositories-and-proxy.md#q-repo-212--a-repository-is-addressed-inside-its-project-and-no-repository-is-shared)),
users and groups are members of a project with one of four roles
([Q-AUTHZ-207](#q-authz-207--a-user-or-group-is-a-member-of-a-project-with-a-role-and-the-role-grants-the-projects-repositories),
[Q-AUTHZ-208](#q-authz-208--four-project-roles-reader-developer-maintainer-owner)), and a project's policies, service
accounts and CI mappings are named within the project
([Q-AUTHZ-209](#q-authz-209--a-projects-policies-and-service-accounts-are-named-within-the-project-administrators-keep-instance-wide-ones),
[Q-AUTHZ-214](#q-authz-214--a-projects-ci-mappings-are-named-within-the-project-like-its-policies-and-service-accounts)).

A project is the unit in which a team holds and administers its repositories, their policies and the technical accounts
of its partners without a system administrator. Delegation per policy (`manage`, R-AUTHZ-025) and per CI issuer
(R-CI-023) are built beside it. The catalog's custom project roles, global roles, environments, repository sharing and project quotas
(IAM-053 to IAM-064, IAM-068) remain P2: Quader's project roles are the four fixed ones below, and no repository is shared.

**The project.**

- A project has a key matching `^[a-z][a-z0-9]*(?:-+[a-z0-9]+)*$` with 2 to 32 characters, a path component of every image reference
  ([Q-OCI-3](formats/oci.md#q-oci-3--repository-and-project-keys-follow-the-oci-component-grammar-for-every-format)) (unique and immutable), a display name (1 to 128 characters, not blank, no bidirectional
  control of [architecture.md](architecture.md) R-ARCH-005) and a description (at most 1024). It has no switches: what its Owner may do is fixed by the role (Q-AUTHZ-208).
- An administrator of Quader (`projects:write`) creates and deletes projects; the Owner changes the display name, the
  description and the icon ([api-and-ui.md](api-and-ui.md) R-API-055).
- Every repository belongs to exactly one project. The project is named in the address of the create request and of
  every later operation (`/api/v1/projects/<projectKey>/repositories/<repoKey>`, `/api/<format>/<projectKey>/<repoKey>/…`,
  [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-002, R-REPO-009), and a repository changes project only
  through a move ([R-REPO-060](repositories-and-proxy.md#r-repo-060--move-a-repository-to-another-project)). Its key is
  unique within the project: `web` and `mobile` can each have `npm-remote`. A virtual repository lists repositories of its own
  project and of the built-in project `upstream` (R-AUTHZ-041, [repositories-and-proxy.md](repositories-and-proxy.md)
  R-REPO-071), a project that needs a public registry lists the central repository of `upstream` or keeps a remote repository
  of its own (the blob store deduplicates, INV-4), and a project's policies, CI mappings and deployment targets name only its
  repositories (R-AUTHZ-004).
- **The built-in project `upstream`** (amendment of Q-AUTHZ-206 on 2026-11-20) is no project of a team: it has no members,
  policies, service accounts or CI mappings, it is not deleted, and its repositories are the product's; R-AUTHZ-041 states what
  this requirement's rules become for it.
- A project holds its repositories, its members, its policies, its service accounts and the CI mappings of its tier
  `project:<projectKey>` ([ci-federation.md](ci-federation.md) R-CI-009). The names of its policies, service accounts
  and CI mappings are unique among the objects of the project, and among those of no project; the same name may exist in
  two projects and once instance-wide. There is no prefix rule and no overlap rule between keys and names.
- **A project's figures count only what the caller may list, and its people are named by who asks.** The `Project` representation
  (list, read, the answers of create, replace and the level's change) carries each count only to a caller its list admits; to any
  other the member is absent, never 0, and the screens show nothing in its place. A name that is withheld is `null`: an empty
  `owners` says that the project has no Owner, an empty `createdBy` that the creator no longer exists. A holder of `projects:read` reads the members of every project,
  not its service accounts or policies without their capability.

  | Member | Told to |
  |---|---|
  | `members` | A member of the project, a holder of `projects:read` (`GET …/members`) |
  | `serviceAccounts` | An Owner of the project (session or `admin: true` token), a holder of `identities:read` (`GET …/service-accounts`) |
  | `policies` | An Owner of the project, a holder of `policies:read` (`GET …/policies`) |
  | `repositories`, `logicalBytes` | Everyone who sees the project, over the repositories its list shows ([storage.md](storage.md) Q-STOR-545) |
  | `owners` (whom to ask for access, [api-and-ui.md](api-and-ui.md) Q-UI-323), `createdBy`, `updatedBy` | An internal caller (R-AUTHZ-030) at the main installation's own door, a member of the project, a holder of `projects:read`; `null` for anyone else ([Q-AUTHZ-470](#q-authz-470--a-project-names-its-people-to-an-internal-caller-and-to-its-members)) |
  | `managedBy` (the pipeline, [terraform-provider.md](terraform-provider.md) R-TFP-013; not in the list) | A member of the project, a holder of `projects:read`; absent for anyone else, as on an unmarked project (Q-AUTHZ-470) |

**Members and roles.**

- Users and groups are members of a project with one role each: `reader`, `developer`, `maintainer` or `owner`. A service
  account, a CI mapping, a Bastion principal, `anonymous`, `authenticated` and an auto-join group are never members (422
  `principal_not_allowed`): every user is in an auto-join group, so it would make every user a member, which is what
  the level `internal` says (R-AUTHZ-033) ([Q-AUTHZ-200](#q-authz-200--a-global-policy-never-takes-a-projects-prefix-and-a-project-policy-names-no-auto-join-group)).
- Each role holds what the role before it holds:

| Role | On every repository of the project | In the project |
|---|---|---|
| `reader` | `read` | Reads the project, its members and its repositories (the consumer view of R-REPO-010) |
| `developer` | `read`, `annotate`, `deploy` | As `reader` |
| `maintainer` | every action: also `overwrite`, `delete`, `manage` | As `reader`; writes the project's CI mappings within its own rights ([Q-CI-97](ci-federation.md#q-ci-97--a-projects-maintainers-write-its-ci-mappings-within-their-own-rights)) |
| `owner` | every action | Administers the project: members and their roles, repositories, policies, service accounts, CI mappings, settings (table below) |

- A user's role in a project is the highest role among its own membership and the memberships of its groups (R-AUTHZ-002,
  resolved when the request is evaluated); a user that is no member and in no member group has no role there. The role's
  actions are decided from the membership, never from a stored grant; they add to what global and project policies grant
  (the union, R-AUTHZ-015), and the explanation names them as the source `{"kind": "role", "project", "role", "via"}`
  with the member the role came through (R-AUTHZ-024). A `deploy` through a role makes the publishing identity the owner as a
  grant does (R-AUTHZ-018).
- A role reaches every credential through which the member acts as itself, the UI session and its personal access tokens,
  intersected with the token's scope like any grant (R-AUTHZ-013). Outside the content, a token is a member, with its role,
  only of the projects its scope reaches: every project for `inherit`, `admin: true` or the system item `projects:read`,
  otherwise those one of its `repositories` elements names (a key of the project, a pattern whose project glob matches
  it, or a class), whatever the element's actions. The project list, the read of a project and its members, `GET
  /authz/me` and the `404` of a project the caller is no member of read these memberships. The Owner's administration, its
  reads included, is exercised only through a UI session or a token with `admin: true`, as for a system role. Service-account and CI tokens
  never carry a role; they reach a project's repositories through its policies
  ([Q-AUTHZ-215](#q-authz-215--a-members-role-acts-through-its-session-and-personal-tokens-within-their-scope-and-service-accounts-are-not-members)).
- A project may have no Owner: removing or demoting the last one succeeds for every caller that may change the members, an
  Owner who removes itself too. A holder of `projects:write` administers such a project and assigns a new Owner; where the
  installation has no administrator either, the local administrator switched on in the Helm values does
  ([Q-AUTHZ-360](#q-authz-360--an-installation-may-run-without-an-administrator-and-a-project-without-an-owner)). Every change of the members runs under the project's row lock, one
  after the other.

What the Owner may do, within its project and nowhere else:

| Area | What it allows |
|---|---|
| Members | Add users and groups, change their roles, remove them; look up users, groups and the project's service accounts by the start of a name or of a word of it, with what a member's row shows ([Q-AUTHZ-182](#q-authz-182--how-a-project-administrator-finds-the-users-and-groups-it-names), [api-and-ui.md](api-and-ui.md) R-API-077) |
| Repositories | Create, change and delete the project's repositories of every class: local, remote and virtual ([Q-AUTHZ-173](#q-authz-173--a-project-administrator-creates-remote-repositories)); read their full configuration (as `repositories:read-config` does, never a secret value); test the saved and the unsaved upstream of a remote; request a pass of a mirror (R-REPO-056); move a repository to another project of which it is Owner too (R-REPO-060). A remote's upstream stays subject to the outbound address rules of the installation ([security/egress.md](../security/egress.md)). An Owner without `repositories:write-config` gives an upstream secret as a value, never as a reference of the installation, and a stored one does not follow a new address ([Q-REPO-127](repositories-and-proxy.md#q-repo-127--a-project-administrator-gives-an-upstream-secret-as-a-value-and-a-stored-one-stays-with-its-hosts), 422 `secret_value_required`); it takes the installation's outbound path ([Q-REPO-128](repositories-and-proxy.md#q-repo-128--a-project-administrators-remote-repository-takes-the-installations-outbound-path), 422 `outbound_path_restricted`); and it keeps `remote.mode`, `remote.mirror`, the include and exclude lists, `remote.url` and `remote.extraHosts` of a mirror as stored (Q-REPO-193), pauses and resumes it, or turns the mode back to `pullThrough` ([Q-REPO-142](repositories-and-proxy.md#q-repo-142--who-may-switch-a-remote-to-mirror), 422 `admin_only`) |
| Policies | Create, change and delete the project's policies, granting any action (`manage` included, except to CI mappings) to users, groups, the project's service accounts, service accounts of no project and CI mappings, never to an auto-join group; validate a policy of the project |
| Visibility | Set the levels of the project's repositories, artifacts and wiki, up to the project's level (R-AUTHZ-033); the project's own level is the administrator's |
| Service accounts | Create, change, disable, enable and delete the project's service accounts and the service accounts of its repositories with their actions (R-AUTHZ-039); issue, renew and revoke their technical tokens within the bounds below, unless the Owner is external ([Q-AUTHZ-428](#q-authz-428--an-external-caller-issues-no-credential-that-reads-as-internal)) ([Q-AUTHZ-177](#q-authz-177--what-a-project-administrator-may-do-with-service-accounts-and-their-tokens), [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-045, R-AUTH-046) |
| Download limits | Rules at the project and its repositories, capped by the instance's values and the project's maximum; the ceilings of its remote repositories; lift the blocks of its places; read the usage of its repositories, with the names and addresses of their callers ([usage-and-limits.md](usage-and-limits.md) R-LIM-016, R-LIM-029) |
| CI mappings | Manage the mappings of the tier `project:<projectKey>`, dry-run them and read the issuances of tokens through them, with the bounds of a project policy: the project's repositories only, its policies only, no groups, never `manage` ([ci-federation.md](ci-federation.md) R-CI-019). An external Owner creates and replaces none ([Q-AUTHZ-428](#q-authz-428--an-external-caller-issues-no-credential-that-reads-as-internal)). A Maintainer does the same within its own rights ([Q-CI-98](ci-federation.md#q-ci-98--what-a-maintainers-own-rights-are-at-the-save-and-what-it-may-change)) |
| Settings | Change the display name and the description; read the project's level |

An Owner cannot bind system roles, see policies of no project (unless it holds `policies:read`), see or change anything of
a project beyond what its role there allows, create or delete projects, create users, groups or service accounts of no
project, or change the project's level (R-AUTHZ-033). Delegation of CI mappings to a user or a group
outside projects is R-CI-023's, an administrator's grant on a CI issuer; a project's Maintainers write its mappings themselves
([Q-CI-97](ci-federation.md#q-ci-97--a-projects-maintainers-write-its-ci-mappings-within-their-own-rights)).
An Owner does not delete a repository that holds a claim of scope `global`: the claim holds for every project
([Q-AUTHZ-15370](#q-authz-15370--the-delete-of-a-repository-that-holds-a-global-claim-needs-the-right-that-removing-the-claim-needs)).

**Project policies.**

- A project policy is addressed under its project (`/api/v1/projects/<projectKey>/policies/<name>`, R-AUTHZ-021); its
  project is fixed at creation ([Q-AUTHZ-186](#q-authz-186--the-project-of-a-policy-is-fixed-at-creation)) and reads
  back as `"project": "<projectKey>"`.
- Its selectors are of a project context (R-AUTHZ-004): bare keys, key patterns and classes evaluated against the
  project's repositories only. A key that names no repository of the project answers 422 with the reason `unknown`, a selector
  with a `/` 422 with the reason `pattern`. Global policies keep applying to the project's repositories; the effect is the union
  of global policies, project policies and roles.
- Entries of a project policy may name users, groups, service accounts of no project, CI mappings and the service accounts
  of the same project. A service account of another project is refused (422 `outside_project`; to an Owner
  or a delegated manager without the capability of the operation, `policies:write` or for the validation `policies:read`, it answers
  the reason `unknown` as a name that does not exist,
  [Q-AUTHZ-197](#q-authz-197--what-a-project-administrators-policy-list-and-validation-tell-about-other-objects)).
  An auto-join group is refused (422 `auto_join`): every user is a member, so it would stand in for
  the level `internal` ([Q-AUTHZ-200](#q-authz-200--a-global-policy-never-takes-a-projects-prefix-and-a-project-policy-names-no-auto-join-group)).
- The grants of a project policy are stored in their own table, `authz_project_policy_entry`
  ([Q-AUTHZ-174](#q-authz-174--the-grants-of-a-project-policy-live-where-the-previous-release-does-not-read-them),
  [ADR-145](../decisions.md#adr-145--the-grants-of-a-project-policy-are-stored-where-the-previous-release-does-not-read-them)).

**Project service accounts** (owner, [Q-AUTHZ-169](#q-authz-169--a-technical-account-for-a-project-belongs-to-the-project),
[Q-AUTHZ-209](#q-authz-209--a-projects-policies-and-service-accounts-are-named-within-the-project-administrators-keep-instance-wide-ones)).

- A service account with a project is a *project service account*. Its project is fixed at creation, its name is unique
  within the project, it is addressed as `/api/v1/projects/<projectKey>/service-accounts/<name>` and referenced as
  `sa:<projectKey>/<name>` ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-020). An Owner of the
  project creates it, as does a holder of `identities:write`. A service account of no project is created only by a holder
  of `identities:write`, with its tokens.
- It is granted only through the policies of its project (and, where R-AUTHZ-018 asks for an owner, owns packages only in
  its project's repositories): it is refused as an entry of a global policy or of another project's policy, as a package
  owner outside its project (422 `outside_project`), as a role binding (422 `role_not_allowed`), as a group
  member (422 `project_account_not_groupable`) and as a project member (422 `principal_not_allowed`), so no grant of a
  global group, no role and no system role ever reaches it
  ([Q-AUTHZ-175](#q-authz-175--a-project-service-account-is-granted-by-its-projects-policies-only)).
- Owners issue its tokens (`qdr_sat_`, endpoint-bound ones included) and revoke them. A token an Owner issues is never
  non-expiring, lives at most as long as the installation's maximum for service-account tokens, has `admin: false` and
  names no `system` item (R-AUTH-020, R-AUTH-027, Q-AUTHZ-177). An external Owner issues none (`403 external_cannot_issue`, Q-AUTHZ-428),
  and a token an Owner issued reads as external while that Owner is (Q-AUTHZ-430).
- It can be disabled (all its tokens fail with `principal_disabled`) and deleted (its tokens go) by an Owner of the
  project and by `identities:write`.
- A project with a service account is not empty and cannot be deleted.
- A service account of one of the project's repositories is no project service account: it holds actions on its repository at the
  account, moves with its repository and is deleted with it (R-AUTHZ-039).

**What others see.** `admin`, `security-admin`, `repository-admin` and `auditor` hold `projects:read`: they see every
project with its members, their roles and counts. The `auditor` sees every project, its policies, service accounts and
repositories read-only and changes nothing. Only `admin` holds `projects:write`: it creates, changes and deletes projects
and adds, changes and removes the members of every project, the first Owner among them. The capabilities act in every
project as they do outside projects: `repositories:write-config` (`admin`, `repository-admin`) creates, changes, deletes and
moves repositories of every project, `policies:write` writes the policies of every project, `identities:write` the service
accounts of every project. `GET /api/v1/projects` lists every project to a holder of `projects:read` and otherwise the
projects the caller is a member of, each with the caller's role. `GET /api/v1/authz/me` lists the caller's memberships with
their roles (`projects`: `[{"key": "web", "role": "owner"}]`), which is what the UI reads to show the project screens without
any system capability ([R-UI-041](api-and-ui.md#r-ui-041--projects)). A project the caller is no member of and cannot read
through `projects:read` answers 404 on every route below it, exactly like a project that does not exist; a member whose role
is too low gets 403.

**Deleting a project.** Only a holder of `projects:write` deletes a project, and only when no repository, in any lifecycle
state, belongs to it, no service account belongs to it and no CI mapping has its tier (409 `project_not_empty`). The built-in project
`upstream` is never deleted (409 `managed_by_product`, R-AUTHZ-041). Its
policies are deleted with it, each through the policy store (audited and journaled like any policy deletion), and its
member entries go ([Q-AUTHZ-185](#q-authz-185--versions-delete-order-the-epoch-and-the-journal-of-project-writes)).
Each deletion carries the version read before it as its `If-Match` and names the project, so a policy that took the name in
between in another project or instance-wide is never removed ([Q-AUTHZ-204](#q-authz-204--a-project-delete-passes-the-version-it-read-as-the-if-match-of-each-policy-deletion),
[Q-AUTHZ-199](#q-authz-199--a-delegates-policy-write-is-checked-under-the-policy-lock-and-its-project-lookups-run-in-the-writes-transaction)).
Everything a client can cause is refused before the first policy is deleted; the delete is not one transaction
([Q-AUTHZ-192](#q-authz-192--a-project-delete-is-not-one-transaction)). A crash of the replica, or a repository assigned between the policy
deletions and the closing transaction, leaves the project with fewer policies than it had: that takes access away and grants nothing, and
the delete can be repeated, but the deleted policies do not come back.

**The declaration.** An operation that members may call declares `permission: <capability>`, `project: path.projectKey`
and `projectRole: owner` or `projectRole: reader` (R-API-008). The shared step admits the holder of the capability, or a
member of the project the path names whose role is at least the declared one (`reader`: any member; `owner`: an Owner,
through a credential that may administer). A project the caller is no member of answers 404, a role below the declared one
403. Operations on repository content declare their action with `repository: path.repoKey` and `project: path.projectKey`,
and the engine decides them with roles, policies and the token scope (R-AUTHZ-015).

Data model:

```sql
CREATE TABLE project (
  id            uuid PRIMARY KEY,
  key           text NOT NULL UNIQUE CHECK (length(key) BETWEEN 2 AND 32 AND key ~ '^[a-z][a-z0-9]*(?:-+[a-z0-9]+)*$'),
  display_name  text NOT NULL CHECK (length(display_name) BETWEEN 1 AND 128),
  description   text NOT NULL DEFAULT '' CHECK (length(description) <= 1024),
  version       bigint NOT NULL DEFAULT 1,                                   -- ETag
  created_at    timestamptz NOT NULL DEFAULT now(),
  created_by    uuid NULL REFERENCES principal (id) ON DELETE SET NULL,
  updated_at    timestamptz NOT NULL DEFAULT now(),
  updated_by    uuid NULL REFERENCES principal (id) ON DELETE SET NULL
);

CREATE TABLE project_member (                                                -- users and groups
  project_id    uuid NOT NULL REFERENCES project (id) ON DELETE CASCADE,
  principal_id  uuid NOT NULL REFERENCES principal (id) ON DELETE CASCADE,
  role          text NOT NULL CHECK (role IN ('reader', 'developer', 'maintainer', 'owner')),
  PRIMARY KEY (project_id, principal_id)
);
-- repositories.project_id uuid NOT NULL REFERENCES project (id)               (no ON DELETE: the delete counts first)
--   CONSTRAINT repositories_project_key UNIQUE (project_id, key)             (the key is unique within its project)
-- service_account.project_id uuid NULL REFERENCES project (id)               (immutable; stored name `<projectKey>/<name>`)
-- authz_policy.project_id uuid NULL REFERENCES project (id) ON DELETE CASCADE (immutable; stored name `<projectKey>/<name>`)
-- ci_mappings.project_id: the project tier, R-CI-009 (its principal is named `<issuer>/<projectKey>/<name>`)
-- authz_project_policy_entry: the grants of project policies; see the data model of R-AUTHZ-028.
```

A repository can move, so it is held as the pair of its project and its key; a policy, a service account and a CI mapping
never change project, so the stored name of a project's policy and service account, and the principal name of its CI
mapping, carry the project key and a `/`, which no key and no name contains, and the existing uniqueness of the name
columns holds for the project's objects and for those of no project at once. The migration
is `00019_projects.sql`, changed in place: there is no installation to migrate ([CLAUDE.md](../../CLAUDE.md)). Besides the
tables and columns it holds the guards that the database enforces whatever the API checked: members are users or groups,
a project service account is no group member (SQLSTATE `AI002`), its stored name carries its project's key and its project
never changes (`AI003`), and the grants of a project policy cannot be written to the table of global grants (`AI004`).

API:

| Method and path | Purpose | Status | Required |
|---|---|---|---|
| `GET /api/v1/projects` | List with the caller's role and counts | 200 | `projects:read` (all) or a member (its own) |
| `POST /api/v1/projects` | Create; `owners` names the users and groups that become its first Owners in the same transaction ([Q-AUTHZ-229](#q-authz-229--a-project-create-names-its-first-owners)) | 201; 409 `already_exists`; 404 for an owner that does not exist; 422 (`principal_not_allowed` for an owner that is no user or group) | `projects:write` |
| `GET /api/v1/projects/{projectKey}` | Read; `If-None-Match` is ignored, the body is never answered with 304 ([Q-AUTHZ-202](#q-authz-202--a-read-of-a-project-is-never-answered-with-304)) | 200 with `ETag: "<version>"`; 404 | `projects:read` or a member |
| `PUT /api/v1/projects/{projectKey}` | Replace display name and description; `If-Match` required | 200 with the new `ETag`; 404; 412 `precondition_failed`; 422; 428 `precondition_required` | `projects:write` or an Owner |
| `DELETE /api/v1/projects/{projectKey}` | Delete (`If-Match` optional) | 204; 404; 409 `project_not_empty` (repositories, service accounts or CI mappings); 412 | `projects:write` |
| `GET /api/v1/projects/{projectKey}/members?q=&limit=&cursor=` | The members with their roles, page by page; `q` finds a part of a name ([api-and-ui.md](api-and-ui.md#q-api-44100--a-projects-members-are-a-paged-list-with-a-search-the-best-match-first) Q-API-44100) | 200; 400 for a cursor of another question; 404; 422 | `projects:read` or a member |
| `PUT /api/v1/projects/{projectKey}/members/{principalRef}` | Add a member or change its role: `{"role": "developer"}` | 201 added, 200 changed or unchanged; 404 unknown project or principal; 409 `managed_by_product` for the project `upstream`; 422 `principal_not_allowed` or an unknown role | `projects:write` or an Owner |
| `DELETE /api/v1/projects/{projectKey}/members/{principalRef}` | Remove a member, the last Owner too | 204; 404 | `projects:write` or an Owner |
| `GET /api/v1/projects/{projectKey}/principals?q=&kind=&limit=` | Active users, groups and service accounts whose name or a word of it starts with `q` (2 characters at least, 20 at most): kind, name, reference, and a user's display name, ID and avatar path; the project's own service accounts, the instance-wide ones for `identities:read`; no e-mail address, status, origin or sign-in time ([api-and-ui.md](api-and-ui.md) R-API-077) | 200; 404; 422 | `identities:read` or an Owner |

Operations of other pages below a project, each declared with `project: path.projectKey` (the declarations are in
`api/openapi.yaml`):

| Operation | Declaration | The member's case |
|---|---|---|
| `GET/POST /projects/{projectKey}/repositories`, `GET/PUT/PATCH/DELETE …/repositories/{repoKey}` and its sub-resources, `POST …/{repoKey}/move`, `POST /projects/{projectKey}/upstream-tests` ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-009 to R-REPO-013, R-REPO-060) | `repositories:read-config` or `repositories:write-config`, `projectRole: owner`; the list `projectRole: reader` | Writes and the full document: an Owner; the list and the consumer view: every member, as far as `read` reaches |
| `GET/POST /projects/{projectKey}/policies`, `GET/PUT/PATCH/DELETE …/policies/{name}` (R-AUTHZ-021) | `policies:read` or `policies:write`, `projectRole: owner` | An Owner |
| `POST /authz/validate-policy` with `"project": "<projectKey>"` | `policies:read`; the handler admits an Owner of the named project | An Owner |
| `/projects/{projectKey}/service-accounts[/{name}[/disable\|/enable\|/tokens]]` ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-020) | `identities:read`, `identities:write` or `tokens:revoke`, `projectRole: owner` | An Owner, with the token rules above |
| `/projects/{projectKey}/ci/…` ([ci-federation.md](ci-federation.md) R-CI-019; they offer and accept only the issuers available to projects, R-CI-035) | `ci:read`, `ci:write` or `tokens:read`, `projectRole: maintainer` | A Maintainer or an Owner; a Maintainer that is not the Owner writes within its own rights, `403 outside_own_rights` ([Q-CI-97](ci-federation.md#q-ci-97--a-projects-maintainers-write-its-ci-mappings-within-their-own-rights), [Q-CI-98](ci-federation.md#q-ci-98--what-a-maintainers-own-rights-are-at-the-save-and-what-it-may-change)) |
| `GET /tokens`, `GET/DELETE /tokens/{id}` | `authenticated` | Also the tokens of the project's service accounts, for an Owner |

- `PUT /api/v1/projects/{projectKey}` follows [api-and-ui.md](api-and-ui.md) R-API-012 and Q-API-2: without `If-Match` it
  answers 428 and changes nothing, `If-Match: *` is the deliberate blind write, and a stale tag answers 412 with
  `currentEtag`. Adding, changing and removing a member bind one pair and are exempt; they do not move the project's
  version (Q-AUTHZ-185). A write that changes nothing (the principal already had the role) records no event and answers the
  current epoch ([Q-AUTHZ-193](#q-authz-193--what-an-administrator-write-that-changes-nothing-does)).
- Every write above answers `Quader-Authz-Epoch` (R-AUTHZ-032). The writes of a project and its members, and the creation
  and deletion of project service accounts, are audited in the transaction of the change (R-AUTHZ-029):
  `authz.project.created`, `.updated`, `.deleted`, `.member_added`, `.member_changed` and `.member_removed`; a move is
  `repository.moved` in the source project and `repository.moved_in` in the target project (R-REPO-060). Every event of a project's object carries the member `project`. A removed member, a
  lowered role and a move narrow rights and are journaled as narrowings (R-AUTHZ-031).
- Recent authentication (R-API-007) is required for the project writes that change who may act: create (it names the first
  Owners), replace, delete, add, change and remove a member, and a move; and for a change of the members of a group, which may be
  a member.

Acceptance criteria:

- Project `web` has group `web-leads` as `owner` and group `web-devs` as `developer`; repositories `npm` and `npm-all`
  belong to `web`, `npm-internal` to `mobile`, and no policy names `web-devs`. A member of `web-devs` publishes through
  `https://quader.example.com/api/npm/web/npm/` with a personal access token, gets `E403` for `npm unpublish` (`delete`),
  and `E404` through `https://quader.example.com/api/npm/mobile/npm-internal/`.
- A member of `web-leads` creates policy `npm-read` with `POST /api/v1/projects/web/policies` on the selector `npm` (201);
  the selector `npm-internal`, which names no repository of `web`, answers 422 with the reason `unknown`, and the selector
  `mobile/npm-internal` 422 with the reason `pattern`. Policy `npm-read` of project `mobile` and a global policy `npm-read` exist
  beside it.
- The same Owner creates repository `extra` with `POST /api/v1/projects/web/repositories` (201) while project `mobile` has
  an `extra` too; a virtual repository `all` of `web` with member `extra` succeeds. A member of `web-devs` creating a
  repository gets 403, a user that is no member of `web` gets 404 on `GET /api/v1/projects/web`.
- The Owner adds `user:dave` as `maintainer` (201) and changes him to `reader` (200); adding `sa:web/partner` or
  `authenticated` as a member answers 422 `principal_not_allowed`. Removing `group:web-leads`, the only Owner, answers 204
  to its member as to an administrator of Quader, and the project has no Owner.
- The Owner's personal access token without `admin: true` reads `web/npm` and gets 403 on
  `PUT /api/v1/projects/web/members/user:erin`; a token with `{"inherit": true, "admin": true}` gets 201.
- The Owner creates service account `partner` in `web` (201, `sa:web/partner`), and an administrator creates the service
  account `partner` of no project (201, `sa:partner`): two accounts. `sa:web/partner` as a member of a group (422
  `project_account_not_groupable`), as a role binding (422 `role_not_allowed`) and as an entry of a global policy (422
  `outside_project`) is refused; as an entry of `npm-read` of `web` it is accepted, and a token of it reads
  `web/npm` and nothing else.
- The Owner issues a token for `sa:web/partner` with a lifetime of 30 days bound to the endpoint `partners` (201). A
  non-expiring token, and a token whose scope names `system: ["settings:read"]` or has `admin: true`, are refused. It
  revokes the token, and the next request with it answers 401.
- Deleting `web` answers 409 `project_not_empty` while `extra` exists, still while only `sa:web/partner` remains, and 204
  when both are gone; its policies and member entries go with it.
- An Owner of `web` calling `GET /api/v1/projects` sees `web` with the role `owner` and no other project,
  `GET /api/v1/projects/docs` answers 404 as for a project that does not exist, and `GET /api/v1/authz/me` lists
  `{"key": "web", "role": "owner"}`. The `auditor` lists every project and gets 403 on `PUT /api/v1/projects/web`.
- An Owner looks up `q=al` and gets users and groups that start with it, 20 at most, kind and name only; `q=a` answers 422.

### R-AUTHZ-027 · Build resources
Priority: **P1** · Covers: IAM-025

Not built: build information is a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first); its page `builds.md` is not written.

- Policies with `"resourceType": "build"` select build records by build name: `resources.builds`
  holds `include` and `exclude` lists of name globs (syntax of the `packages` dimension). Repository
  selectors and path patterns do not apply to build policies.
- Actions: `read` (view build records and their files), `annotate` (properties on build records),
  `deploy` (upload and promote build records), `delete`, and `manage` (delegated management of the
  policy, R-AUTHZ-025). `overwrite` is not applicable (422 `unknown`).
- Build records, their API, retention and storage are specified on a dedicated spec page
  `builds.md` (requirement prefix `R-BLD`), written before P1 work on builds starts (Q-AUTHZ-8).
  CI grants, the evaluation algorithm and audit apply unchanged, with the coordinate (build name,
  action). Token scopes admit build actions through `inherit: true` or their `builds` part
  (R-AUTHZ-013).

Acceptance criteria: a policy that gives `ci:gitlab-internal/acme-publish` `read` and `deploy` on
build names `acme/**` lets that mapping's tokens upload a build record named `acme/web/frontend`,
and refuses `other/app` with 403.

### R-AUTHZ-028 · Compiled grant index and invalidation across replicas
Priority: **MVP** · Covers: quader-only

Every `web` and `worker` replica evaluates against an in-memory grant index. It keeps the index
consistent with PostgreSQL through the change areas of [architecture.md](architecture.md)
R-ARCH-018 (Q-AUTHZ-11). The change log in PostgreSQL carries correctness. A Valkey message only
makes a change take effect sooner. Until 2026-10-28 this requirement had its own `authz_epoch`
table and `LISTEN/NOTIFY` on a dedicated connection per replica; both are gone (Q-ARCH-15).

- **Index.** Built from:
  - policies, including entries that name CI mappings;
  - role bindings;
  - repositories: project and key, class, format, virtual membership and deploy target, and the
    authorization settings of R-AUTHZ-031's settings table;
  - projects with their visibility level, and their members with their roles (users and groups, R-AUTHZ-026,
    R-AUTHZ-033);
  - the artifacts and wiki levels of every repository (R-AUTHZ-033), read from their columns in the same snapshot.

  Project rules enter the build in two places. Each project's members are kept with their roles
  (`project_member`), and a request's role in a project is the highest over the user and its groups, decided from
  that map, never from a grant per repository. A project policy covers only the repositories of its project: its bare
  selectors are expanded against the project's repositories, and the memoized result of a pattern or class selector
  is keyed by the selector and the context, so a global `*/npm-*` result is never reused for a project policy's
  `npm-*`. The grants of project policies are read from `authz_project_policy_entry` (Q-AUTHZ-174).

  For each repository ID, the index maps principal IDs to compiled grants: selectors expanded
  against the current repository list, patterns compiled. Repositories are found by their name, the pair of
  project key and repository key (`qname.Repo`), never by a key alone. A new index is built on the side and
  swapped in atomically. Requests in flight finish on the index they started with, except for the
  commit-time re-check of writes (R-AUTHZ-015).
- **Who builds it.** Every `web` and `worker` replica (and `all`) builds the index during start-up
  step 8 of [architecture.md](architecture.md) R-ARCH-024, before it opens the client listener or
  starts job workers, so the `startup` check never passes without one. A job that decides for a
  subject (a P1 bulk copy, for example) decides on the `worker` replica that runs it. The `backup`
  role and `quader admin` write changes but evaluate nothing and build no index.
- **Consistent build.** A build reads every input in one `REPEATABLE READ READ ONLY` transaction on
  the main pool. Its first statement reads `epoch` and `changed_at` of the areas `authz` and
  `repo_config` from `cluster_epoch`. Every query of the transaction sees the snapshot taken at its
  first statement
  ([repeatable read](https://www.postgresql.org/docs/current/transaction-iso.html#XACT-REPEATABLE-READ)).
  The index is therefore the state of one moment, labelled with that moment's epochs and their
  `changed_at` values (the index's *label*). No build can combine a policy's entries from one
  commit with its selectors from another, which could grant the new entries on the old selectors.
  - A read-only transaction never meets a serialization failure.
  - It is transaction-scoped, so it works through a transaction-mode pooler.
  - Its context deadline and its `SET LOCAL statement_timeout` are `authz.cache.max_staleness`.
  - Its statement timeout and its reads go to the database in one pipeline, so a build costs four
    round trips whatever the number of its inputs: `BEGIN`, the isolation level, the pipeline and
    `COMMIT`. With a round trip per read a build took nineteen, and a database that answered each in
    0.3 to 2.4 s made it pass its deadline and a replica fail its start.
  - It holds its connection only for its queries, never across a wait (R-ARCH-019).
  - It runs on the request pool, like the epoch reads below, never on the replica's control
    connection (R-ARCH-019). Authorization work therefore never delays the change-log poll, the
    `database` check or the job heartbeats that readiness and job ownership depend on. When the
    request pool is exhausted, the build queues for a connection like a request. Requests that wait
    for a stale index hold no connection (below), so they never stand in its way.
- **Epoch.** The authorization epoch is the epoch of the change area `authz`
  (`cluster_epoch.epoch` of the row `area = 'authz'`). The following writes call
  `cluster.Notify("authz", …)` in their transaction, which increments it (R-ARCH-018):
  - every write to a policy, its selectors, patterns or entries;
  - every write to a role binding;
  - every write to a project or its members, and every move of a repository to another project
    (R-AUTHZ-026, [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-060), which as a repository change
    also notifies `repo_config`;
  - every write that `quader admin post-restore` or a restore's journal replay makes to these
    objects (R-AUTHZ-031).

  Repository changes notify `repo_config` ([repositories-and-proxy.md](repositories-and-proxy.md)),
  and the index depends on both areas. The payload names the changed object's type and ID, never a
  grant. A rollback leaves neither an epoch nor a message.
- **When a replica rebuilds.**
  - The change-log poll applies an epoch of `authz` or `repo_config` higher than the index's. An index *ahead* of the poll is not
    rebuilt for it: after this replica's own commit (or a message) its build may read epochs the poll has not applied yet, and until
    the poll catches up a build would read the same epochs again, or lower ones, which are never installed. Such an index is still
    confirmed only by its own build's start until the poll applies its label (below), so the skipped builds cannot let a decision rest
    on an index older than confirmation allows: while the poll fails, its staleness grows as any other index's. An epoch equal to the
    index's with another `changed_at` is a reused epoch (below) and is built.
  - The poll flushes either area. Causes: a gap in the log, an unknown payload version, or an epoch
    that went backwards after a failover or a restore (R-ARCH-018,
    [ha-and-helm.md](ha-and-helm.md) R-HA-004). After a flush the next build is installed whatever
    its epochs.
  - **A reused epoch.** A PostgreSQL failover can lose committed transactions under asynchronous
    replication (R-HA-004). When later writes raise the area to the same number before this
    replica's first successful poll after the failover, the epoch never looks lower, yet it now
    stands for different changes: the index may hold a lost grant and miss a later removal. Every
    comparison of this page with the database epochs (the poll's reading of `cluster_epoch`, a
    message check, a `Quader-Authz-Min-Epoch` read) therefore compares `changed_at` as well. An area
    whose database epoch equals the index's but whose
    `changed_at` differs counts as flushed, and the next build is installed whatever its epochs.
    `changed_at` is written by the same statement that raises the epoch (R-ARCH-018), and two
    transactions separated by a failover never share it.
  - A Valkey message on `quader:<ks>:inv:v1` names one of the two areas with an epoch higher than
    the index's. Such a message only starts work early. It never advances the applied epoch and
    never confirms an index. The replica first reads the two epochs from `cluster_epoch` (one
    indexed query) and builds only if they differ from the index's label. These reads share the
    coalesced epoch read of R-AUTHZ-032, which starts at most every 50 ms per replica. A forged,
    duplicated or late message therefore never causes a build, and a flood of them causes at most
    20 small queries per second per replica.
  - The index is older than `authz.cache.safety_ttl`. This full rebuild, jittered by up to 10 %,
    bounds a defect in which some write path changed an input without notifying.

  Rebuilds are coalesced: at most one runs per replica and at most one waits behind it. A finished
  build is swapped in only if its epochs are not lower than those of the installed index, so a slow
  build never replaces a newer one.
- **Valkey holds nothing of authorization** (Q-ARCH-16, [architecture.md](architecture.md)
  R-ARCH-030). No grant, compiled index or decision is written to Valkey or read from it.
  Unavailable Valkey, Valkey that lost its data, and forged messages cost propagation speed only.
  They never make a replica refuse, never make it unready, and never let it decide on older grants
  than the change log allows.
- **Confirmation and staleness.** The index is *confirmed* at the start time of the most recent
  successful change-log poll, or of its own build, that found `epoch` and `changed_at` of `authz`
  and `repo_config` equal to the index's label. Its staleness is the time since then
  (`quader_authz_index_staleness_seconds`). Staleness grows when the poll cannot reach PostgreSQL
  (`cluster.ChangesFresh()`, R-ARCH-018) or when a needed build fails or waits for a connection.
  It never grows because Valkey is unavailable.
- **Bound.** A committed change is in force on a replica whose poll works within
  `cluster.epoch_poll_interval` plus the poll query plus one build. With the defaults and a request
  pool that has a free connection, that is at most 2 s, with Valkey or without it. While Valkey is
  available it is typically 100 ms plus one build ([architecture.md](architecture.md) P-13; the
  build is this page's addition). No replica decides on an index whose staleness exceeds
  `authz.cache.max_staleness`. A removed grant is therefore never honoured for longer than
  `authz.cache.max_staleness` plus one build after its commit, on any replica and under any
  failure, a PostgreSQL failover that lost commits included. With the defaults that is about
  10.5 s.
- **Drain.** A replica that received `SIGTERM` keeps its change-log poll and its rebuilds running
  until its last request has finished ([architecture.md](architecture.md) R-ARCH-024, shutdown
  step 6). The requests it still serves during the drain delay, and the commit-time re-checks of
  uploads that complete during the shutdown timeout, are therefore decided on a confirmed index
  while PostgreSQL answers, and a drain alone never sends them into the stale-index wait below.
- **Stale index (Q-AUTHZ-13).** A request that needs authorization may find the index staler than
  `authz.cache.max_staleness`. It then waits for a confirmation for as long as a request waits for
  an unreachable database: until its own deadline or `database.retry.max_elapsed`, whichever
  comes first ([ha-and-helm.md](ha-and-helm.md) R-HA-009). It holds no database connection while
  it waits. Afterwards it is decided on the confirmed index, or answered `503` `authz_stale` with
  `Retry-After` (reason `deny.stale`, R-AUTHZ-016, R-AUTHZ-029).
  - This rule gates no readiness. A replica whose poll fails leaves the Service through the
    `database` check and the `invalidation` check of R-ARCH-018, which depend on PostgreSQL only,
    so this page adds no check that could undercut the readiness window of
    [ha-and-helm.md](ha-and-helm.md) R-HA-008.
  - The default of `authz.cache.max_staleness` lies below that window (about 15 s), so a replica
    stops deciding on unconfirmed grants before it leaves the Service.
  - Start-up refuses a value below 3 × `cluster.epoch_poll_interval` and names the key, because a
    single slow poll must not stop decisions.
- **Not in this index:**
  - group memberships, principal status, tokens and sessions, which
    [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-023 caches and
    invalidates through the area `auth`;
  - CI mappings and issuance records ([ci-federation.md](ci-federation.md), areas `ci_mappings`
    and `ci_issuer_keys`);
  - ownership rows, which are read in the write transaction, so no replica decides ownership on a
    cached copy.
- **One configuration for every replica.** The `authz.*` keys of this page come from the one
  configuration file that every role and pool shares ([ha-and-helm.md](ha-and-helm.md) R-HA-002,
  R-HA-062), and decisions depend on them (INV-18). A rollout that changes one of them runs old
  and new values side by side until it ends; the operator controls that window.
- **Metrics:**
  - `quader_authz_epoch` (gauge): the `authz` epoch of the installed index;
  - `quader_authz_index_rebuild_seconds` (histogram);
  - `quader_authz_index_rebuilds_total{trigger}` (counter): `startup`, `poll`, `message`, `flush`,
    `safety`, `min_epoch`;
  - `quader_authz_index_staleness_seconds` (gauge);
  - `quader_authz_stale_waits_total{outcome}` (counter): `decided`, `refused`;
  - `quader_authz_evaluation_seconds` (histogram);
  - `quader_authz_decisions_total{outcome, reason, action}` (counter).
- **Rebuild cost.** Building the index from 10,000 policies and 1,000 repositories SHOULD take at
  most 500 ms. Each change of `authz` or `repo_config` makes every replica build once, so with
  n replicas a change costs n builds. At administrative change rates that is small, and Q-AUTHZ-11
  names the point at which incremental updates replace full builds.
- **Completeness test.** A test runs every write operation of the policy, role-binding, project and
  repository APIs, of the journal replay and of the `quader admin` commands that write these tables
  (`service-account create --admin` binds a role,
  [identity-and-authentication.md](identity-and-authentication.md)) against a test database. It
  fails if an input table of the index changed in a transaction that advanced neither the `authz`
  epoch nor the `repo_config` epoch.

Data model. The authorization epoch is the `authz` row of `cluster_epoch`
([architecture.md](architecture.md) R-ARCH-018). The migration that introduces the area inserts
that row. There is no table `authz_epoch`. Every table of this page has the backup export class
`data` ([backup-and-restore.md](backup-and-restore.md) R-BAK-004). A restore raises the epoch by
2^32 through the registration of `cluster_epoch.epoch` (R-BAK-022), so every epoch a client holds
from before the restore lies below the restored one. `authz_policy.version` and `project.version`
are client-visible ETags (R-AUTHZ-021, R-AUTHZ-026), so both are registered with
`meta.RegisterRevisionColumn` as well. Otherwise, after a restore, a client holding the ETag of a
version written after the snapshot could pass `If-Match` against different content and overwrite a
policy it never saw.

```sql
-- the authorization epoch, written only by internal/cluster (R-ARCH-018); the index label is
--   SELECT area, epoch, changed_at FROM cluster_epoch WHERE area IN ('authz', 'repo_config');

CREATE TABLE authz_policy (
  id             uuid PRIMARY KEY,
  name           text NOT NULL UNIQUE                                       -- `<projectKey>/<name>` for a project's
                   CHECK (name ~ '^([a-z][a-z0-9-]{1,31}/)?[a-z0-9][a-z0-9._-]{0,127}$'),  -- policy (R-AUTHZ-026)
  description    text NOT NULL DEFAULT '' CHECK (length(description) <= 1024),
  resource_type  text NOT NULL DEFAULT 'repository' CHECK (resource_type IN ('repository', 'build')),
  project_id     uuid NULL REFERENCES project (id) ON DELETE CASCADE,       -- NULL: a global policy; added by 00019
  version        bigint NOT NULL DEFAULT 1,                                 -- ETag
  created_at     timestamptz NOT NULL DEFAULT now(),
  created_by     uuid NULL REFERENCES principal (id) ON DELETE SET NULL,
  updated_at     timestamptz NOT NULL DEFAULT now(),
  updated_by     uuid NULL REFERENCES principal (id) ON DELETE SET NULL
);

CREATE TABLE authz_policy_selector (
  policy_id      uuid NOT NULL REFERENCES authz_policy (id) ON DELETE CASCADE,
  ordinal        smallint NOT NULL,
  kind           text NOT NULL CHECK (kind IN ('key', 'pattern', 'class')),
  repository_id  bigint NULL REFERENCES repositories (id) ON DELETE CASCADE,  -- kind = 'key'
  key_pattern    text NULL CHECK (length(key_pattern) <= 1024),             -- kind = 'pattern': `projectGlob/keyGlob`
                                                                            -- in a global policy, a bare glob in a
                                                                            -- project policy (R-AUTHZ-004)
  repo_class     text NULL CHECK (repo_class IN ('local', 'remote', 'virtual', 'any')),
  format         text NULL,                                                 -- ':<format>' filter
  PRIMARY KEY (policy_id, ordinal),
  CHECK ((kind = 'key')     = (repository_id IS NOT NULL)),
  CHECK ((kind = 'pattern') = (key_pattern IS NOT NULL)),
  CHECK ((kind = 'class')   = (repo_class IS NOT NULL))
);

CREATE TABLE authz_policy_pattern (
  policy_id  uuid NOT NULL REFERENCES authz_policy (id) ON DELETE CASCADE,
  dimension  text NOT NULL CHECK (dimension IN ('package', 'path', 'build')),
  mode       text NOT NULL CHECK (mode IN ('include', 'exclude')),
  pattern    text NOT NULL CHECK (length(pattern) BETWEEN 1 AND 1024),
  PRIMARY KEY (policy_id, dimension, mode, pattern)
);

CREATE TABLE authz_policy_entry (
  policy_id     uuid NOT NULL REFERENCES authz_policy (id) ON DELETE CASCADE,
  principal_id  uuid NOT NULL REFERENCES principal (id) ON DELETE CASCADE,   -- never anonymous (SQLSTATE AI009)
  actions       text[] NOT NULL CHECK (cardinality(actions) > 0
                  AND actions <@ ARRAY['read','annotate','deploy','overwrite','delete','manage']),
  PRIMARY KEY (policy_id, principal_id)
);

-- the grants of project policies (00019, Q-AUTHZ-174): a table the previous release does not read
CREATE TABLE authz_project_policy_entry (
  policy_id     uuid NOT NULL,
  project_id    uuid NOT NULL,
  principal_id  uuid NOT NULL REFERENCES principal (id) ON DELETE CASCADE,
  actions       text[] NOT NULL CHECK (cardinality(actions) > 0
                  AND actions <@ ARRAY['read','annotate','deploy','overwrite','delete','manage']),
  PRIMARY KEY (policy_id, principal_id),
  FOREIGN KEY (policy_id, project_id) REFERENCES authz_policy (id, project_id) ON DELETE CASCADE
);
```

M1 creates these tables without `project_id` and without the `project` tables; the project work adds the
column in its own migration (`00019_projects.sql`, Q-AUTHZ-14), together with `authz_project_policy_entry`. A policy
whose `project_id` is set keeps its entries in that table only, and a trigger refuses a row for it in
`authz_policy_entry` (SQLSTATE `AI004`).

Configuration:

```yaml
authz:
  cache:
    max_staleness: 10s  # default (proposed): no decision on an index unconfirmed for longer (Q-AUTHZ-13)
    safety_ttl: 10m     # default (proposed): full rebuild at least this often, jittered
# Until 2026-10-28 this section also had poll_interval (5s), and max_staleness defaulted to 30s.
# The poll is now cluster.epoch_poll_interval of architecture.md R-ARCH-018.
```

Acceptance criteria (three `web` replicas behind one Service without session affinity; the test
reaches replicas A and B directly where a criterion names them):

- A policy is deleted through replica A. A request through replica B that depended on it is refused
  within 1 s (p99 over 100 trials). With Valkey stopped, it is refused within
  `cluster.epoch_poll_interval` plus 1 s, and every replica's `/readyz` answers `200` with
  `"degraded":["valkey"]`.
- B's Pub/Sub connection is killed on the Valkey primary (`CLIENT KILL TYPE pubsub`). A policy
  change through A is in force on B within `cluster.epoch_poll_interval` plus 1 s.
- A fault-injection build drops every Valkey message of the `authz` area and injects forged ones
  with random epochs. Over 1,000 policy changes, no replica decides on a removed grant later than
  `cluster.epoch_poll_interval` plus 1 s after its commit. The forged messages do not raise
  `quader_authz_index_rebuilds_total{trigger="message"}`.
- A test hook blocks B's change-log poll while its request pool keeps working.
  - From `authz.cache.max_staleness` on, requests through B wait.
  - When the hook is lifted within `database.retry.max_elapsed`, the waiting requests succeed.
  - While the hook stays, they end with `503` `authz_stale` and `Retry-After`, and their audit
    events carry `deny.stale`.
  - No decision in that time uses an index staler than `authz.cache.max_staleness`.
- PostgreSQL is unreachable from B for 40 s.
  - B turns not ready through its `database` check within the window of
    [ha-and-helm.md](ha-and-helm.md) R-HA-008.
  - No request on B is decided on an index staler than `authz.cache.max_staleness`.
  - B becomes ready again without a restart. The first request B decides afterwards already
    honours a policy change made through A during the outage.
- A test build pauses a build on B after its first statement. A policy change commits through A,
  B's poll starts a second build, and that build is installed. The paused build then finishes and
  is discarded. `quader_authz_epoch` on B never decreases, and the change stays in force.
- A loop commits policy updates that replace entries and selectors together while B rebuilds
  continuously. Every index B installs grants exactly what a database snapshot at its epochs
  grants.
- A reused epoch: a grant to Carol commits through A as `authz` epoch `e`, and B builds from it.
  Valkey is then stopped and B's poll paused by a test hook. As a failover that lost the commit
  would, the test deletes the grant and that `cluster_change` row and resets the `authz` row of
  `cluster_epoch` to `e − 1` with its earlier `changed_at`. A removal of one of Alice's grants then
  commits through A as epoch `e` again. When the hook is lifted, B installs a new index
  within `cluster.epoch_poll_interval` plus 1 s (`quader_authz_index_rebuilds_total{trigger="flush"}`
  rises): Carol's request is refused and Alice's removed grant no longer works.
- During the request-pool saturation test of [ha-and-helm.md](ha-and-helm.md) R-HA-008, a policy
  change commits through a replica outside the test. `/readyz` stays `200` on every replica, no
  heartbeat is late, and no decision uses an index staler than `authz.cache.max_staleness`.
- A Valkey Sentinel failover (`SENTINEL FAILOVER`) runs during a loop of 100 policy changes through
  A. Every change is in force on B within `cluster.epoch_poll_interval` plus 1 s. From 10 s after
  the new primary is promoted, changes are again in force on B within 1 s (p99), because B
  re-subscribed on the new primary ([architecture.md](architecture.md) R-ARCH-031). `/readyz`
  answers `200` on every replica throughout.
- B receives `SIGTERM` while a policy change commits through A and an upload to B completes
  during B's shutdown timeout. The upload's commit-time re-check honours the change, and no
  request on B is answered `authz_stale`.
- Start-up with `authz.cache.max_staleness: 2s` and `cluster.epoch_poll_interval: 1s` exits
  non-zero and names `authz.cache.max_staleness`.
- An index built from a message ahead of the poll is built once while the poll lags (ten looks of the watch loop), is confirmed
  without a build when the poll catches up, and is built again when the poll applies its epoch with another `changed_at`
  (`TestR_AUTHZ_028_IndexFollowsTheChangeLog`, unit, the engine's fake store).

### R-AUTHZ-032 · Seeing one's own permission change on any replica
Priority: **MVP** · Covers: quader-only

The Kubernetes Service distributes requests at random and without session affinity (INV-12), so
the request that follows a permission change may reach a replica that has not applied it yet
(INV-18). Until 2026-10-28 this page promised that a client could wait for propagation by watching
a replica's epoch. Under random distribution a client cannot choose the replica that answers next,
so it now names the epoch in its request instead (Q-AUTHZ-12).

- **Epoch out.** The writes that notify the `authz` area (R-AUTHZ-028) answer with
  `Quader-Authz-Epoch: <n>`, the epoch their transaction produced:
  - policy writes (R-AUTHZ-021);
  - role bindings (R-AUTHZ-022);
  - project writes, including members and their roles, and the move of a repository (R-AUTHZ-026, R-REPO-060).

  A move changes a column of the repositories table, so it notifies `repo_config`
  as well. `POST /api/v1/authz/check` (R-AUTHZ-023) and `POST /api/v1/authz/explain`
  (R-AUTHZ-024) report the epoch of the index that answered.
- **Epoch in.** A request on the client listener that authenticated (a valid session or token) may
  send `Quader-Authz-Min-Epoch: <n>`. Authentication runs first, so an invalid credential gets its
  `401` before the header is read. The replica then decides every coordinate of that request,
  member checks of virtual resolution included, on an index whose `authz` epoch is at least `n`.
  1. If the installed index already has epoch `n` or higher, nothing happens.
  2. Otherwise the replica reads the `authz` epoch from `cluster_epoch` with a read that starts
     after the request arrived. Concurrent requests share one read, and reads start at most every
     50 ms per replica. The read runs on the request pool (R-AUTHZ-028); when PostgreSQL does not
     answer, it is retried like any database call ([ha-and-helm.md](ha-and-helm.md) R-HA-009), and
     the request ends with `503` `authz_stale` and `Retry-After` when its budget runs out. If the
     database epoch is lower than `n`, the request is answered `412` `authz_epoch_unknown` at once
     ([RFC 9110 §15.5.13](https://www.rfc-editor.org/rfc/rfc9110#section-15.5.13): a condition in
     the request header fields evaluated to false).
  3. Otherwise the replica starts a build (trigger `min_epoch`, coalesced as in R-AUTHZ-028). The
     request waits for an index with epoch `n` or higher under the wait rule of R-AUTHZ-028, then
     proceeds, or is answered `503` `authz_stale` with `Retry-After`.
- A value that is not a decimal integer between 1 and 2^63 − 1 answers `400` `invalid_header`. A
  request without a credential ignores the header, so an anonymous caller cannot probe the epoch.
- The header covers grants that were added and grants that were removed alike. A script that
  removes a right and then checks that it is gone sends the epoch of the removal.
- **After a restore or a lost commit.** Epochs from before a restore lie below every restored epoch
  ([backup-and-restore.md](backup-and-restore.md) R-BAK-022), so they pass at once. A PostgreSQL
  failover can lose a committed transaction under asynchronous replication
  ([ha-and-helm.md](ha-and-helm.md) R-HA-004). The database epoch can then lie below a value the
  client was given, and `412` tells the client that its change is not in the database.
  - A client that gets `412` stops sending that epoch, because the database may take a long time to
    reach it, and reads the object again (the policy's or project's `ETag`). Otherwise every later
    request of the client would fail with `412`.
  - The `412` is a hint, not a proof. If other writes have already raised the epoch to `n` again,
    the header passes although the client's own change was lost. The object's `ETag` tells the
    client whether its change is there; the grant index itself never decides on a lost change
    (R-AUTHZ-028, "A reused epoch").
- **Who sends it.** The UI sends the header on every request that follows one of its own permission
  changes (INV-17), and follows the `412` rule above. Package clients do not know the header. For
  them, and for every client that omits it, the bound of R-AUTHZ-028 applies: 1 s while Valkey is
  available, and `cluster.epoch_poll_interval` plus 1 s while it is not.
- **Not covered.** A repository created through one replica may be covered by a pattern selector of
  an existing policy. Using it through another replica relies on the `repo_config` propagation of
  [architecture.md](architecture.md) R-ARCH-018, which [repositories-and-proxy.md](repositories-and-proxy.md)
  owns.
- Metric `quader_authz_min_epoch_total{outcome}`: `current`, `waited`, `unknown`, `timeout`.

Acceptance criteria (three `web` replicas behind the Service and Valkey stopped. For the test,
`cluster.epoch_poll_interval` is raised to 30 s, `cluster.epoch_max_staleness` to 90 s so that the
`invalidation` check keeps passing, and `authz.cache.max_staleness` to 120 s, so only the header
can explain a prompt result):

- An administrator gives `group:team-mobile` `deploy` on `web/files-internal`; the `PUT` answers
  `Quader-Authz-Epoch: n`. A member of `team-mobile` then runs 20 uploads
  `curl -T app-<i>.zip -H "Quader-Authz-Min-Epoch: n" https://quader.example.com/files/web/files-internal/app-<i>.zip`
  at once. All 20 succeed, and the access logs show all three replicas. The administrator then
  removes the grant (epoch `m`). Twenty uploads with `Quader-Authz-Min-Epoch: m` all answer `403`.
- `Quader-Authz-Min-Epoch` set to the current epoch plus 1,000 answers `412` `authz_epoch_unknown`
  within 100 ms. The value `abc` answers `400` `invalid_header`. A request without a credential
  that sends the header gets the same answer as without it, and one with a revoked token gets
  `401`, not `412`.
- 1,000 requests per second with an unknown epoch, spread over the replicas, cause at most
  20 epoch reads per second per replica (`pg_stat_statements`).

### R-AUTHZ-029 · Audit of authorization decisions
Priority: **MVP** · Covers: quader-only

Every authorization decision can be audited (INV-9). Storage, retention and export of audit
events belong to [operations-and-observability.md](operations-and-observability.md) (INV-16).
This requirement says which events authorization emits and what they contain.

| Event | When | Delivery |
|---|---|---|
| `authz.decision`, allowed write | every allowed `deploy`, `overwrite`, `delete`, `annotate` and `manage`, and every allowed populate | in the transaction of the change; if the audit row cannot be written, the change fails |
| `authz.decision`, refused write or management operation | every such refusal | asynchronous, buffered |
| `authz.decision`, read | refused reads with `authz.audit.reads` `denied` or `all`; allowed reads with `all` | asynchronous, buffered |
| `authz.policy.created`, `.updated`, `.deleted` | policy changes, with before and after | in the transaction of the change |
| `authz.role.bound`, `.unbound` | role bindings | in the transaction of the change |
| `authz.ownership.claimed`, `.added`, `.removed`, `.released` | ownership changes, CI claims included | in the transaction of the change |
| `authz.project.created`, `.updated`, `.deleted`, `.member_added`, `.member_changed`, `.member_removed` | project and membership changes, with the epoch and the role before and after; a deletion, a removed member and a lowered role are journaled | in the transaction of the change |
| `repository.moved`, `repository.moved_in` | the move of a repository to another project ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-060), with the source and the target project and the epoch: `repository.moved` in the source project under the former name, journaled; `repository.moved_in` in the target project under the new name, not journaled ([Q-REPO-233](repositories-and-proxy.md#q-repo-233--a-move-is-recorded-in-the-audit-of-both-projects)) | in the transaction of the change |
| `authz.settings.changed` | changes to authorization settings stored in PostgreSQL, today the authorization settings of a repository (R-AUTHZ-031), with before and after | in the transaction of the change |

Fields of `authz.decision`:

| Field | Content |
|---|---|
| `id`, `time`, `replica`, `requestId` | Identity of the event and the request |
| `actor` | Principal reference and display name; for CI tokens also the mappings and the project identity |
| `credential` | Kind (`session`, `pat`, `sat`, `cit`, `none`) and token ID; never a token value |
| `ci` | For CI tokens, the issuance ID of R-CI-020, which links to `project_id`, `pipeline_id`, `job_id`, `ref` and `ref_protected` |
| `actions`, `project`, `repository`, `class`, `format`, `path`, `package` | The coordinate; `repository` is the qualified name `<projectKey>/<repoKey>` and `project` its project key; a refused management operation that names a project carries that project (Q-AUTHZ-201) |
| `outcome`, `reason`, `status` | `allow` or `deny`, the reason code below, the HTTP status sent |
| `sources` | What allowed it: policy IDs and names, `ci-inline` with ordinal, `role:<name>` for a system role, `role:<projectKey>:<role>` for a project role, `ownership` |
| `sourceIp`, `userAgent` | As seen after trusted-proxy processing ([architecture.md](architecture.md)) |

| Reason code | Meaning |
|---|---|
| `allow.grant` | A grant or a project role allowed it |
| `allow.role` | `content:bypass` or a capability allowed it |
| `allow.visibility` | A visibility level allowed the read; the source is `visibility:internal` or `visibility:public` (R-AUTHZ-035) |
| `deny.unauthenticated` | No credential, and no `public` level admits the request |
| `deny.no-grant` | No grant for the action |
| `deny.scope` | A grant exists, but the token scope excludes it |
| `deny.triggering-user` | A contribution gives the action, but every one that does is bound to a triggering user who lacks it (R-CI-024, Q-AUTHZ-424) |
| `deny.virtual-gate` | No `read` on the virtual repository |
| `deny.anonymous-partial-virtual` | Anonymous caller; a member's artifacts are not `public` |
| `deny.unlisted` | A level reads the repository, which is unlisted, and not this listing; answered `404` (R-AUTHZ-035 rule 10) |
| `deny.wiki` | The artifacts may be read, the wiki may not (R-AUTHZ-034) |
| `deny.populate` | May read the remote repository but not populate it |
| `deny.ownership` | Action allowed, ownership refused |
| `deny.shadowing` | Action allowed; the first version would shadow a package a remote member serves (R-AUTHZ-007, [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-048) |
| `deny.shadowing_withheld` | Action allowed; the change of a repository moves names that its caller is not told, so it cannot be confirmed: `403 shadowing_withheld` ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-048, Q-AUTHZ-15550) |
| `deny.capability` | Management operation without the required capability, also one its service finds out about: a claim of scope `global`, a weaker gate or a restricted level of a repository (Q-AUTHZ-15550) |
| `deny.stale` | Grant index not confirmed current within the wait of R-AUTHZ-028 |
| `deny.repository-disabled` | A system subject's fixed rule refused only because the repository is disabled in the replica's index; its `404` names `repository_disabled` ([vulnerability-scanning.md](vulnerability-scanning.md) Q-VULN-226) |

- **Refused populates and ownership.** A refused populate that is answered 403
  (`deny.populate`) and a refused ownership check (`deny.ownership`) are recorded like refused
  writes, whatever `authz.audit.reads` says: both refuse a change. A populate refusal that is
  answered from the cache, and a member that virtual resolution skips, are not refusals and record
  nothing (R-AUTHZ-008, R-AUTHZ-009 rule 2).
- **A change its service refuses.** A change of a repository that was admitted and that its service answers 403 (`deny.shadowing_withheld`,
  `deny.capability`) is recorded like a refused write, with the repository the change is of. The event names no package and no other
  repository. A batch delete records one per refused key
  ([Q-AUTHZ-15550](#q-authz-15550--a-change-its-service-refuses-is-recorded-once-with-the-repository-it-is-of)).
- **A question refuses nothing.** A read that asks for `manage` only to choose what it shows asks a question: it records no refusal and
  counts no decision. An act refused for a right records the refusal of that right once (Q-AUTHZ-52950).
- **Ownership events.** `authz.ownership.claimed` names the owners the claim recorded and the claim
  ID stored in `package_ownership.claim_event`; `.added` names the owner and its reason
  (`added`, `pre-assigned`); `.removed` and `.released` carry the journal entry of R-AUTHZ-031
  (Q-AUTHZ-158).
- **Allowed populates.** The populate event belongs to the request that fetches from the upstream
  and is written in its cache-fill transaction. A request that joins a collapsed fetch, in its own
  replica or on another one through the Valkey flight lock (INV-11,
  [architecture.md](architecture.md) R-ARCH-033), fetched nothing and writes no populate event;
  its read is audited as a read. The number of populate events therefore follows the number of
  upstream fetches, not the number of `web` replicas or concurrent requesters.
- **Repeated anonymous 401 answers** are aggregated so that scanners cannot flood the audit store.
  Where [operations-and-observability.md](operations-and-observability.md) R-OPS-015 records
  anonymous denials at all (`audit.record_anonymous_denials`), they use that requirement's
  deduplication, with the key replica and client address (after trusted-proxy processing) instead
  of principal, action, repository and path.
  - The first 401 for an address is written at once. The repeats within
    `audit.denial_dedup_window` become one summary event with their exact count.
  - With n `web` replicas, one address yields at most n first events and n summaries per window,
    whatever its request rate and however many paths it probes. The sum of the counts is exact.
    `quader_authz_decisions_total` counts every answer as well.
  - The deduplication state stays in the replica's memory. An audit record never depends on
    Valkey (R-OPS-015, INV-3), and nobody who can write to Valkey can suppress one: a value read
    from Valkey may only make Quader refuse ([architecture.md](architecture.md) R-ARCH-030 rule 2).
- Asynchronous events go through the buffer of R-OPS-015. A replica that drains writes its buffer
  and its open denial summaries before it exits (R-ARCH-024, shutdown step 6), so a drain or a
  rollout loses no event while PostgreSQL is reachable. A replica killed without `SIGTERM` loses
  what its buffer and its open summaries held: normally less than one second of refused-read and
  refused-write events, and at most `audit.async_buffer` events while PostgreSQL is slow. The
  transactional events of the table above are never lost this way.
- Every event is also written to the structured log stream (INV-16).
- The CI page's events `ci.package_ownership.claimed` and `.conflict` (R-CI-020) describe the same
  facts from the CI side and carry the same request ID, so the two can be joined.
- Allowed reads are audited only with `reads: all`. The default `denied` (Q-AUTHZ-5) keeps the
  audit volume proportional to refusals, not to downloads; H-23 records what that leaves out.
- `authz.role.unbound`, `authz.policy.deleted`, `authz.policy.updated`,
  `authz.ownership.removed`, `authz.ownership.released` and `authz.settings.changed` are flagged
  `journal: revocation` in the event registry. A restore can then not undo them: neither a
  point-in-time restore nor the restore of a Quader backup
  (R-AUTHZ-031, [ha-and-helm.md](ha-and-helm.md) R-HA-054,
  [backup-and-restore.md](backup-and-restore.md) R-BAK-024). The flag is MVP since 2026-10-28,
  because the backup job of INV-19 makes restores an MVP path (Q-HA-9).

Configuration:

```yaml
authz:
  audit:
    reads: denied   # default (proposed); none | denied | all; decided in Q-AUTHZ-5
```

Acceptance criteria:

- Trace row 2 of R-AUTHZ-015 produces one `authz.decision` with `outcome: allow` and `sources`
  naming `team-web-publish`; row 3 produces one with `outcome: deny`, `reason: deny.no-grant`,
  `status: 403`.
- With `reads: all`, `npm install` of one package produces events for the document and the tarball;
  with the default it produces none.
- When the audit table rejects inserts (in a test, by revoking `INSERT` from the application role),
  `npm publish` fails and no version is stored.

### R-AUTHZ-031 · Revocation journal entries and the narrowing comparator
Priority: **MVP** · Covers: quader-only

A database restore to time *t* undoes every authorization change made after *t*. There are two
ways to restore, and both are MVP:
- a point-in-time restore ([ha-and-helm.md](ha-and-helm.md) R-HA-025);
- the restore of a Quader backup, where *t* is the backup's `snapshotAt` and can lie up to one
  backup interval in the past (INV-19, [backup-and-restore.md](backup-and-restore.md) R-BAK-024).

[ha-and-helm.md](ha-and-helm.md) R-HA-054 writes access-bearing changes a second time to object
storage. `quader admin post-restore` and `quader backup restore` replay the removals among them;
replay never grants (Q-HA-9). R-HA-054 leaves three things to the owning page: which events are
journaled, what an entry carries, and the comparator `narrows(current, after)` of its update rule.
This requirement moved from P1 to MVP on 2026-10-28 with R-HA-054, because the backup job makes a
restore from a scheduled backup an MVP path. For this page:

| Audit event (R-AUTHZ-029), flagged `journal: revocation` | Entry carries | Replay |
|---|---|---|
| `authz.role.unbound` | Role; principal ID and reference | Remove the role binding; R-HA-054 reports when no `admin` binding remains |
| `authz.policy.deleted` | Policy ID and name | Delete the policy with its selectors, patterns and entries |
| `authz.policy.updated` | Policy ID and name; the access-bearing state before and after the change: `resourceType`, `project`, `resources`, `entries` | Update rule of R-HA-054 with the policy comparator below |
| `authz.project.deleted` | Project ID and key | Delete the project when it holds no repository, no service account and no CI mapping in the restored database; otherwise remove all its members, and report it |
| `authz.project.member_removed` | Project ID and key; the principal's ID and reference | Remove the membership |
| `authz.project.member_changed` | Project ID and key; the principal's ID and reference; the role before and after | Update rule of R-HA-054 with the role comparator below |
| `authz.project.visibility_changed` | Project ID and key; the level before and after (R-AUTHZ-036) | Update rule of R-HA-054 with the level comparator of R-AUTHZ-036; an applied entry lowers the project's repositories as R-AUTHZ-033 rule 3 says |
| `repository.moved` | Repository ID; the source and the target project, IDs and keys | When the restored database holds the repository in the source project, disable it (`disabled: true`, [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-004) and report it `suspended`; `already in effect` when it is in the target project; otherwise `subject unknown` |
| `repository.disabled` | Repository ID; its qualified name for display | Disable the repository (`disabled: true`); `already in effect` when the restored database holds it disabled or being deleted; `subject unknown` when it holds no repository of the ID. Enabling a repository narrows nothing and is not journaled ([Q-AUTHZ-238](#q-authz-238--disabling-a-repository-is-journaled-as-repositorydisabled-with-a-handler-of-its-own)) |
| `repository.deleted` | As for `repository.disabled`; both phases of a deletion (R-REPO-013) carry it | As for `repository.disabled`: the repository is disabled, never deleted, so replay deletes no content and an administrator deletes it again ([Q-AUTHZ-239](#q-authz-239--a-deleted-repository-is-journaled-and-replayed-as-disabled)) |
| `authz.ownership.removed` | Domain, format, normalized package name; the removed owner (principal ID, or CI issuer ID and CI repository ID) | Remove that owner |
| `authz.ownership.released` | As for `.removed`, for the last owner | Remove that owner; the name's state is left as below |
| `authz.settings.changed` | Repository ID; the changed access settings, before and after | Update rule of R-HA-054 with the settings comparator below |

- **Identity by ID.** Entries name principals, repositories, CI issuers and policies by their
  immutable IDs, with names for display only (R-AUTHZ-002, R-AUTHZ-004). Replay and the
  comparators compare IDs, so a principal or repository created later under a reused name never
  matches an entry.
- **Released names stay closed.** Replay removes the recorded owner and never sets the state
  `released`: a released name without versions could be claimed by any `deploy` holder (R-AUTHZ-018
  rule 1), so setting it would grant. A name that replay leaves without owners stays `claimed` and
  needs `manage` for every mutating operation, as after rule 6 of R-AUTHZ-018, whether or not it
  holds versions.
- **Role comparator.** `narrows(current, after)` for a membership answers true only when the membership exists in the
  restored database and the role of `after` is not higher than the current one, in the order `reader`, `developer`,
  `maintainer`, `owner`: a replay never adds a member or raises a role. The display name and the description of a
  project are not access-bearing and are not journaled.
- **A move is not replayed as a move.** Moving the repository again would give the target project's members what the
  restored database does not give them, and leaving it would give the source project's members back what the move
  took; the disabled repository grants nothing to either, and an administrator moves it again (R-REPO-060) and
  enables it.
- **Policy comparator.** `narrows(current, after)` for a policy answers true only when all of the
  following hold, and false otherwise:
  1. `resourceType` and `project` are equal.
  2. The repository selectors of `after` are a subset of those of `current`, compared as sets:
     key selectors by repository ID, pattern and class selectors with their format filter as
     stored. Only what a kind stores is compared: the key and the class that the journal carries
     next to a key selector are display (the class is the repository's), so a policy update that the
     restored database already holds is `already in effect` and is not suspended. Glob containment
     is not evaluated, so replacing `npm-*` by `npm-team-*` does not count
     as narrowing.
  3. In each pattern dimension (`packages`, `paths`, and `builds` for build policies), the exclude
     list of `after` contains every exclude pattern of `current`; and when the include list of
     `current` is non-empty, the include list of `after` is non-empty and a subset of it. Patterns
     are compared as the matcher compares them (NuGet name patterns lower-cased, R-AUTHZ-005), and
     again without glob containment. An emptied `packages.include` or `paths.include` therefore
     never counts as narrowing, because R-AUTHZ-005 reads an empty include list as unrestricted.
  4. For every entry of `after`, `current` has an entry for the same principal ID whose actions
     contain the actions of the `after` entry.

  Under these conditions every (principal, coordinate, action) triple that `after` grants is
  granted by `current` as well, so true means that `after` grants nothing that `current` does not.
  The containment test of R-HA-054 case 2 ("the
  journaled before-state is contained in the after-state") is `narrows(after, before)` with the
  same comparator.
- **A suspended policy** has all entries removed. Its name, selectors and patterns stay, it reads
  back with `"entries": []` and grants nothing until an administrator adds entries again from the
  after-state that the replay prints. Suspension, like every write replay makes, notifies the
  `authz` change area (R-AUTHZ-028) and writes its audit event as any policy change does. Replay
  runs while no `web` or `worker` replica serves: during a restore both roles are at zero
  ([ha-and-helm.md](ha-and-helm.md) R-HA-060). It publishes no Valkey message, because the restore
  Job holds no Valkey credentials (R-BAK-022). Replicas started afterwards build their index from
  the replayed state (R-AUTHZ-028).
- **Settings comparator.** The access settings this page journals are the authorization settings
  of a repository:

  | Setting | Defined in | Order, most restrictive first |
  |---|---|---|
  | `cacheFillAction` | R-AUTHZ-008 | `deploy`, `read` |
  | `packageOwnership` | R-AUTHZ-018 | `enforce`, `off` |
  | `visibility.artifacts` | R-AUTHZ-033 | `private`, `internal`, `public` |
  | `visibility.wiki` | R-AUTHZ-033, R-AUTHZ-034 | `private`, `internal`, `public` |
  | `hideExistence` | R-AUTHZ-017 | `true`, `false`; `inherit` compares as the value of `authz.hide_existence` in force at replay |

  A change of any of them writes `authz.settings.changed` in the transaction of the repository
  update, next to the repository page's own event. `narrows(current, after)` answers true only
  when, for every setting the entry names, the value of `after` comes no later in the order than
  the current value. Only the settings the entry names are compared, in either direction the update rule asks
  ([ha-and-helm.md](ha-and-helm.md) Q-HA-35020). Suspension sets every setting the entry names to its most restrictive value.
- **Not journaled.** The `authz.*` settings of this page (R-AUTHZ-017, R-AUTHZ-028,
  R-AUTHZ-029) are configuration-file keys ([api-and-ui.md](api-and-ui.md) R-API-037), so a
  restore does not change them; a setting that later moves into PostgreSQL joins the table above
  with its order. `ownershipDomain` (P1, R-AUTHZ-020) has no order, because whether a domain
  change narrows depends on the ownership records of both domains; a restore reverts it without
  replay, which is part of the residual gap of R-HA-054.

Acceptance criteria (the restored database holds the policies of the worked example "Team: read
everything, write the own scope"; `team-web-publish` gives `group:team-web` `["annotate",
"deploy", "read"]` on `npm-internal` with `packages.include: ["@web/*"]`):

- A journaled `authz.policy.updated` whose after-state gives `group:team-web` only `["read"]` and
  leaves the `user:lead-web` entry unchanged is reported `applied`, and a publish by a member of
  `team-web` gets `E403` afterwards.
- A journaled update whose before-state holds `["@web/*"]` and whose after-state empties
  `packages.include` is reported `skipped`; the policy keeps `["@web/*"]`. A journaled update
  whose after-state replaces `@web/*` by `@web/ui-*` is reported `suspended`: the policy reads back
  with `"entries": []`, Alice's `npm publish` of `@web/button` gets `E403`, and her `npm view
  @web/button` still succeeds through `npm-consumers`.
- A journaled `authz.ownership.released` for the only owner of `@web/new-lib`, which holds no
  version in the restored database, is reported `applied`. A `team-web` member holding `deploy`
  but not `manage` then gets `E403` on `npm publish` of `@web/new-lib`, and `lead-web` succeeds.
- `npmjs` is restored with `cacheFillAction: read`. A journaled `authz.settings.changed` whose
  after-state sets `deploy` is reported `applied`; one on `npm-internal` whose before-state is
  `packageOwnership: enforce` and after-state `off` is reported `skipped`.
- A Quader backup is taken. Then `admin` is unbound from group `platform-admins` and `deploy` is
  removed from the `group:team-web` entry of `team-web-publish`. `quader backup restore` of that
  backup into an empty installation reports both entries `applied`. After the replicas start, a
  member of `platform-admins` gets 403 on `POST /api/v1/projects/web/repositories`, and a member of
  `team-web` gets `E403` on `npm publish`, on every replica.
- A journaled `authz.project.member_removed` of `group:web-devs` from `web` is reported `applied`, and a member of
  `web-devs` whom no policy grants gets `E404` through `https://quader.example.com/api/npm/web/npm-all/` afterwards. A
  journaled `authz.project.member_changed` whose after-state raises `user:dave` from `reader` to `developer` is
  reported `skipped`.

### R-AUTHZ-039 · The actions of a repository's service account
Priority: **MVP** · Covers: BEYOND-030

The owner's decision 13 of 2026-11-19 (W-26): an account for the rights, a token for the budget, and rights are given once, at the
account. A repository's service account ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-046) holds its
rights as a set of actions on its own repository, stored at the account
([Q-AUTHZ-296](#q-authz-296--a-repositorys-service-account-holds-its-actions-at-the-account-not-through-policies)).

- **What it grants**: each action of the set (R-AUTHZ-006) on every coordinate of its repository, no include or exclude pattern.
  Nothing on any other repository; no system capability; no project role.
- **In the decision** (R-AUTHZ-015): the compiled grant index holds, per repository, the actions of its accounts; `granted` admits
  an action when the subject's service account is an account of the coordinate's repository and its set holds the action, after the
  token's scope and before the policies. The explanation (R-AUTHZ-024) names the source as the account
  (`{"kind": "account", "name": "web/npm-local/ci"}`), the decision's sources as `account:sa:web/npm-local/ci`.
- **Where it cannot be named** (422): as an entry of any policy, global or of a project (`outside_repository`), as a group
  member (`project_account_not_groupable`), as a project member (`principal_not_allowed`), as a role binding (`role_not_allowed`), as a
  package owner outside its repository (`outside_repository`, to a caller without `identities:read` `unknown`, Q-AUTHZ-1140).
- **Who changes the set**: an Owner of the repository's project and `identities:write` (R-AUTH-046); every change is
  `serviceaccount.updated` with `actions`, and a narrowing is journaled as a narrowing (R-AUTHZ-031).
- **The repository's lifecycle**: the set reads the repository by its ID; a move keeps it (the account moves with the repository,
  [Q-AUTHZ-297](#q-authz-297--a-repositorys-service-account-moves-with-its-repository-and-is-deleted-with-it)); a deletion deletes the
  account.
- **The token scope** narrows it as every grant (R-AUTHZ-013). The endpoint's exposure binds it (R-EP-013).
- Changing a set notifies the change area `authz` in the transaction of the write, as a policy write does (R-AUTHZ-028).

This changes INV-9 of [README.md](README.md): a request's rights are the union of its policies' grants, its project role, and the
actions of a repository's service account.

Acceptance criteria:

- `sa:web/npm-local/ci` with `{read, deploy}`: its token reads and publishes on `web/npm-local`, `npm unpublish` answers 403, any other
  repository 404; `POST /api/v1/authz/explain` for a publish names `account:sa:web/npm-local/ci`.
- An Owner removes `deploy` from the set; the next publish with the token is refused on every replica within the bound of R-AUTHZ-028.

### R-AUTHZ-040 · Capabilities for download limits and usage
Priority: **MVP** · Covers: BEYOND-030

The owner's decisions 8 and 14 of 2026-11-19 (W-26) name the instance administrator, the auditor and a project Owner
([Q-AUTHZ-298](#q-authz-298--download-limits-and-usage-are-three-capabilities-the-owner-of-a-project-holds-none-of-them)):

| Capability | What it admits | Held by |
|---|---|---|
| `limits:read` | Read profiles, every rule, ceilings, the mode, the mode preview, project maxima, blocks, the explanation of any subject, a Bastion registration's limits and its replicas' state with the presets (`GET /api/v1/bastions/{name}` without its other members, `GET /api/v1/bastions/presets`; [bastion.md](bastion.md) R-BAS-093) | `admin`, `security-admin`, `auditor` |
| `limits:write` | Write profiles, the instance's rules, uncapped rules anywhere, every ceiling, the mode, the block time, project maxima; lift any block; set a project's storage quota ([storage.md](storage.md) R-STOR-029, the owner's #68: the administrator gives a project its room, its Owner divides it with repository quotas) | `admin` |
| `usage:read` | The usage of every subject in every scope, the detail, the export; the assistant's usage per user ([agent.md](agent.md) R-AGENT-009, [Q-AUTHZ-454](#q-authz-454--the-assistants-usage-per-user-is-read-with-usageread)) | `admin`, `security-admin`, `auditor` |

- An Owner of a project holds none of them; its rights over its project's limits and usage come from its role through the
  declarations of [api-and-ui.md](api-and-ui.md) R-API-082 (`projectRole: owner`), as for its policies and service accounts.
- Every signed-in user reads its own usage and limits without a capability.
- They are system scope items ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-025).
- `limits:write` is the instance administrator's of the owner's decision 14 ("only the instance administrator raises above the
  instance").

Acceptance criteria:

- The `auditor` reads `GET /api/v1/usage` (200) and gets 403 on `PATCH /api/v1/limits/settings`; a `security-admin` gets 403 on
  `POST /api/v1/limits/profiles`.

### R-AUTHZ-041 · The built-in project `upstream` in the permission model
Priority: **MVP** · Covers: quader-only

The project `upstream` ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-066, the amendment of
[Q-AUTHZ-206](#q-authz-206--every-repository-belongs-to-exactly-one-project) of 2026-11-20) holds the product's repositories and is
administered by the installation's administrators, not by a team.

- **No members and no project objects** ([Q-AUTHZ-300](#q-authz-300--the-project-upstream-has-no-members-policies-or-accounts-administrators-act-through-their-capabilities)):
  adding a member, creating a project policy, a project service account, a service account of one of its repositories
  (R-AUTHZ-039) or a CI mapping of the tier `project:upstream` answers 409 `managed_by_product`; the database refuses the rows
  (SQLSTATE `AI010`, R-REPO-066). Changing its display name, description or level (`PUT /api/v1/projects/upstream`,
  `PUT /api/v1/projects/upstream/visibility`) and deleting it answer 409 `managed_by_product`, and so
  does setting a picture of it or of one of its repositories ([api-and-ui.md](api-and-ui.md) R-API-055): `upstream` holds none. Nobody holds a role in it, so
  `projectRole` declarations admit nobody there and the project's screens are read-only for everyone.
- **Who reads its repositories**: whom their levels admit (R-AUTHZ-035), the principals a global policy names (an instance context,
  R-AUTHZ-004: `upstream/npmjs`, `upstream/*`, a class such as `@any-remote:npm`, which covers the remote repositories of every
  project), and the holders of a capability that reads every repository (`content:bypass`, `content:metadata-read`). A project context
  never names them: a selector with a `/` is refused there as before.
- **Through a team's virtual repository** a member of `upstream` is decided as every member is, on its own level and on the grants
  that name it (R-AUTHZ-009 rule 2); nothing of the virtual repository's grants or roles reaches it
  ([Q-AUTHZ-302](#q-authz-302--internal-admits-every-signed-in-subject-that-is-not-external-so-a-teams-ci-job-reads-a-well-known-member-by-its-level)). `internal` admits every signed-in subject that is not a user flagged external or
  that user's token, technical subjects included: a private CI's token and a service-account token read an `internal` well-known
  member, a public CI's token does not (R-AUTHZ-030). A service account carries no external flag; the flag is a user's (R-AUTH-044) and reaches that user's own tokens. A user flagged external who holds a role on the team's project reads the virtual
  repository's local members and skips an `internal` member of `upstream` silently, as step 4 of R-REPO-019 skips every unreadable
  member. A request through a Bastion is decided as the same request at the main installation's own door (R-AUTHZ-030,
  [bastion.md](bastion.md) Q-BAS-148), within what the Bastion distributes (R-AUTHZ-043), and the exposure of the endpoint decides what
  is served (R-EP-013). A `private` member is read through it only by whom a global policy or a capability admits.
  The questions that walk a virtual repository's members treat such a member as any member: a token whose scope names the virtual
  repository by its exact name reads it through the virtual repository on its level or grants (the lift of
  [Q-AUTHZ-163](#q-authz-163--a-scope-on-a-virtual-repository-covers-its-members-when-they-are-read-through-it), R-AUTHZ-013), an anonymous
  caller needs it `public` as every member (R-AUTHZ-009 rule 6), and a Bastion's reach of the virtual repository counts it (R-BAS-012):
  the grant index names it by its own project, `upstream/<key>`.
- **Who administers them** ([Q-AUTHZ-303](#q-authz-303--repositorieswrite-config-administers-the-well-known-repositories)): the
  operations of [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-073 read with `repositories:read-config` and write with
  `repositories:write-config`; a level the installation restricts is chosen only by a holder of `security-settings:write`
  (R-AUTHZ-037); raising a level, setting an address and setting an account need recent authentication
  ([api-and-ui.md](api-and-ui.md) R-API-007). The narrowing settings of R-REPO-069 need `repositories:write-config`, and a weakening
  of `vulnerabilities` follows R-VULN-002. The limits' rules at the project `upstream` and at its repositories are written with
  `limits:write`, its ceilings with `limits:write` or `repositories:write-config` ([usage-and-limits.md](usage-and-limits.md)
  R-LIM-016, Q-LIM-62): no Owner writes a capped rule there.
- **Who reads their state without administering them** ([api-and-ui.md](api-and-ui.md) [Q-API-364](api-and-ui.md#q-api-364--a-writer-of-a-virtual-repository-reads-the-state-and-the-level-of-a-formats-well-known-repositories-through-an-operation-of-its-own)):
  whoever writes a member list, the holder of `repositories:write-config` and the Owner of any project, reads the state and the level
  of a format's preset repositories through `GET /api/v1/formats/{format}/upstream-repositories`, and nothing of their address, their
  account or who lists them. Listing a key in a member list tells them as much (R-REPO-072).
- **Its level** ([Q-AUTHZ-301](#q-authz-301--the-project-upstream-is-stored-public-and-seen-by-whoever-reads-one-of-its-repositories)):
  stored `public` and fixed, so that a well-known repository can take any level an administrator chooses (R-AUTHZ-033 rule 2). The
  stored level admits nobody: the project is listed and read by the holders of `projects:read` and by a caller that reads one of its
  repositories that serve (switched on, not being deleted, no system repository,
  [Q-AUTHZ-305](#q-authz-305--a-caller-sees-the-project-upstream-through-a-repository-of-it-that-serves)), and its members list is empty.
  Its preset repositories are created `internal` and switched off ([repositories-and-proxy.md](repositories-and-proxy.md) Q-REPO-388,
  the owner's), so one switch-on opens a registry to every signed-in subject that is not external; while off, a registry is listed
  and suggested to nobody, the holders of `repositories:read-config` included, and its packages and findings are in no view of the main
  area ([api-and-ui.md](api-and-ui.md) Q-UI-2396, the owner's); another repository of it that does not serve, a system repository, is
  listed and suggested only to the holders of `repositories:read-config`
  ([Q-AUTHZ-306](#q-authz-306--a-repository-of-upstream-that-does-not-serve-is-listed-and-suggested-only-to-the-holders-of-repositoriesread-config)). `GET /api/v1/projects` returns it first, before the other projects in the order of
  their keys ([api-and-ui.md](api-and-ui.md) Q-UI-837, the owner's). It is not one of the `publicObjects` of `GET /api/v1/settings/visibility`
  ([api-and-ui.md](api-and-ui.md) R-API-056); its repositories are, when they are `public`. A repository's levels follow the order
  of R-AUTHZ-038: rule 2 always passes, rules 3 to 5 apply as for any repository.
- **Findings** ([Q-AUTHZ-304](#q-authz-304--a-finding-of-a-well-known-repository-is-read-through-a-teams-virtual-repository-and-triaged-by-the-triage-capability)):
  a finding of a well-known repository is read by whoever reads the repository, through a team's virtual repository as well (the
  members it expands to are decided on their own levels, R-VULN-019), and changed by the holders of `vulnerabilities:triage` ([vulnerability-scanning.md](vulnerability-scanning.md)
  R-VULN-013); no project role reaches it. A block a triager sets holds for every team that lists the repository.
- **The audit** of its repositories names the project `upstream` and the actors of their writes: administrators, and
  `system:catalog` for the reconcile ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-067).

Acceptance criteria (integration area `upstream`, about 2 s):

- `PUT /api/v1/projects/upstream/members/user:alice` with `{"role": "reader"}`, `POST /api/v1/projects/upstream/policies`,
  `POST /api/v1/projects/upstream/service-accounts` and `PUT /api/v1/projects/upstream/visibility` each answer 409
  `managed_by_product`; a direct `INSERT INTO project_member` for the project fails with SQLSTATE `AI010`.
- An administrator's global policy `ci-read-upstream` on the selector `upstream/npmjs` is stored by the repository's ID; a policy of
  project `web` with the selector `upstream/npmjs` answers 422 `invalid_pattern`.
- An internal user who reads no repository of `upstream` does not find the project in `GET /api/v1/projects` and gets 404 on
  `GET /api/v1/projects/upstream`; once `upstream/npmjs` is `active` and `internal`, both list and read it, and the list names
  `upstream` first, before a project with the key `alpha`.
- Reads through a team's virtual repository, by the member's level (project `web`; `npm-all` virtual over `npm-local` and
  `upstream/npmjs`; the CI mapping `web-build` of a private issuer grants `read` on `npm-all` only; Erin is a user flagged external with the role `reader`
  in `web`; the project service account `sa:web/deployer` holds `read` on `npm-all`; `npm-local` holds `@web/ui`, `upstream/npmjs`
  serves `lodash`):

  | # | Subject | `upstream/npmjs` | Request | Result |
  |---|---|---|---|---|
  | 1 | CI token of `web-build` | `internal`, `active` | `npm install lodash` via `npm-all` | 200 from `upstream/npmjs`, read by its level |
  | 2 | CI token of `web-build` | `private`, `active` | the same | `upstream/npmjs` skipped: 404 |
  | 3 | Erin's personal token | `internal`, `active` | the same | `upstream/npmjs` skipped (external): 404, no sentence |
  | 4 | Erin's personal token | `internal`, `active` | `npm install @web/ui` via `npm-all` | 200 from `npm-local` |
  | 5 | `sa:web/deployer` through a Bastion | `internal`, `active` | `lodash` via `npm-all` | 200 from `upstream/npmjs`: through a Bastion the level reads as without it |
  | 6 | CI token of `web-build` | `internal`, `not-switched-on` | `lodash` via `npm-all` | placeholder: 404 with the sentence of R-REPO-072 |
  | 7 | Erin's personal token | `internal`, `not-switched-on` | the same | 404 without the sentence: she would not read it once it is on |
  | 8 | CI token of `web-build` whose job requested the scope `read:web/npm-all` | `internal`, `active` | `lodash` via `npm-all` | 200 from `upstream/npmjs`: the scope names the virtual repository it is read through (Q-AUTHZ-163); with `upstream/npmjs` `private` it is skipped, and Erin's token scoped so skips an `internal` one |
  | 9 | anonymous, `npm-all` and `npm-local` `public` | `internal`, `active` | `lodash` via `npm-all` | 401: an anonymous caller reads through a virtual repository only while every member is `public` (R-AUTHZ-009 rule 6) |

  Each row is a unit test of `internal/authz` and `internal/virtual` on the R-AUTHZ fixture (under 1 s; row 9 is the coarse check of
  `internal/authz` alone, before the virtual engine runs). In the integration area `upstream`, against the stub npm
  upstream (about 2 s), a CI token, with and without the scope `read:web/npm-all`, and a service-account token read `lodash` through
  `npm-all` by the member's level (rows 1 and 8), and an external user's token does not (row 3).

### R-AUTHZ-043 · A Bastion's distribution is a ceiling of every decision through it
Priority: **P1** · Covers: quader-only

What a Bastion may distribute is granted twice ([bastion.md](bastion.md) R-BAS-134): an administrator allows projects per Bastion, and a
project's Owner chooses per repository the Bastions that distribute it. The decision point enforces it, as it enforces an endpoint's
exposure ([endpoints.md](endpoints.md) R-EP-013,
[Q-AUTHZ-342](#q-authz-342--a-bastions-distribution-is-a-ceiling-in-the-decision-point-carried-by-the-subject)).

- **The subject carries the Bastion.** `Subject.Bastion` is the principal ID of the registration a request came through, set by the one
  conversion (`edge.SubjectOf`) from a recognized forward (not from an interface route of the Bastion itself), by the Bastion's check for
  the caller it decides, and by the renderer of a Bastion's public catalogue for every read of its run. Nothing reads it from request
  data. Who the caller is does not change: its grants, roles, levels and its being internal are the same as at the main installation's
  own door (R-AUTHZ-030).
- **The ceiling.** For a subject with a Bastion, `Decide` refuses a coordinate unless the Bastion distributes the repository the coordinate
  decides and the addressed repository, and refuses every action but `read`, first, before the subject's own rules: it binds every subject,
  administrators, `content:bypass`, the anonymous subject, a system and a certificate subject included, and never grants. The rows it
  reads are the effective ones (a choice exists only while its Bastion allows the project, migration `00159`), compiled into the grant
  index from the same snapshot; every change of the distribution raises the authorization's epoch, so every replica decides with it within
  the epoch's bound (R-AUTHZ-028). The populate check's question for the action of `cacheFillAction` is no action of the request
  (R-AUTHZ-008).
- **The answer of a missing repository.** The refusal is the one a repository the index does not know gets for the same subject: `404`
  byte-identical to a missing one for a read with a credential, `401` with the challenge for the anonymous subject, `403` for a write. The
  reason is `deny.distribution` (R-AUTHZ-029), which no answer carries.
- **A virtual repository** ([Q-AUTHZ-341](#q-authz-341--a-member-a-bastion-does-not-distribute-takes-no-part-in-the-resolution-through-it)).
  Through a Bastion a member it does not distribute takes no part in the resolution: `MemberUsable` skips it, as it skips a member the
  caller may not read, and it neither shows nor narrows the read shape ([bastion.md](bastion.md) R-BAS-012); the anonymous gate of
  R-AUTHZ-009 rule 6 asks only the members the Bastion distributes. A member added later to a distributed virtual repository leaves
  through the Bastion only once it is chosen itself.
- **Lists, counts and shapes.** `ReadableOn` decides each key through the ceiling; `ExposedOn` (what a holder of
  `repositories:read-config` lists) keeps only the keys the Bastion distributes; a read scope classifies a key it does not distribute,
  and every key below an addressed repository it does not distribute, `ReadNone`; the reach of the Bastion's check and marking follow
  (R-BAS-012, R-BAS-080).
- **What follows outside the decision point.** The handshake's `anonymousReads` is the registration's (`Index.PublicDistributed`,
  [bastion.md](bastion.md) Q-BAS-522), a Bastion's catalogue shows the public repositories it distributes (Q-BAS-523), and
  `client-setup?bastion=<name>` answers `409 repository_not_distributed` for a repository the registration does not distribute
  (R-BAS-007).

*Built on 2026-11-27 (W-41's B2):* [distribution.go](../../internal/authz/distribution.go) (the index's part, the ceiling, the reason),
[decide.go](../../internal/authz/decide.go), [visible.go](../../internal/authz/visible.go), [reach.go](../../internal/authz/reach.go),
[ceiling.go](../../internal/authz/ceiling.go), the snapshot's rows of [source.go](../../internal/authz/source.go); the subject's Bastion in
[subject.go](../../internal/api/edge/subject.go) and `caller.WithBastion`; the epoch raised by
[distribution.go](../../internal/bastionmain/distribution.go), [distribution_replay.go](../../internal/bastionmain/distribution_replay.go)
and [bastions.go](../../internal/repository/bastions.go).

Acceptance criteria:

- Unit ([distribution_test.go](../../internal/authz/distribution_test.go), about 0.2 s, no data, the reach fixture with what two Bastions
  distribute): `TestR_AUTHZ_043_ABastionReadsOnlyWhatItDistributes` (an administrator with `content:bypass`, a grant and the anonymous
  caller on a distributed and an undistributed repository, another Bastion's distribution, a write, the same subject at the door, a member
  and an addressed repository each undistributed; the refusal and a missing repository answer the same problem);
  `TestR_AUTHZ_043_AnUndistributedMemberTakesNoPart` (`MemberUsable`, the reach full without the member, the anonymous gate);
  `TestR_AUTHZ_043_ListsAndCountsAreFiltered` (`ReadableOn`, `ExposedOn`, a read scope with and without an addressed repository);
  `TestR_AUTHZ_043_ShapeAgreesWithTheDecisionPointThroughABastion` (the sweep of R-BAS-012 with every subject through a Bastion);
  `TestR_BAS_010_AnonymousReadsIsTheRegistrations`.
- Unit (`internal/api/edge`, `internal/api/v1`, milliseconds): `TestR_BAS_008_AForwardAndACheckAreDecidedOnTheCallersSubject` (the
  subject of a forward and of a check is the door's with the registration as its Bastion, an interface route's has none);
  `TestR_AUTHZ_043_ACheckIsDecidedWithinTheBastionsDistribution`; `TestR_BAS_007_ARepositoryTheBastionDoesNotDistributeAnswers409`.
- Integration (area `bastion`, [distribution_test.go](../../test/integration/bastion/distribution_test.go), about 5 s, one package
  document): `TestR_AUTHZ_043_ABastionServesOnlyWhatItDistributes` (a public repository with a reader's grant, taken off the Bastion:
  `404` to the token and `401` without one through the in-process Bastion within the revocation bound, `200` at the main installation's
  own door; chosen again, served again). Every other case of the areas `bastion`, `bastioniface`, `bastionsetup` and of the e2e set
  `bastion` runs with its repositories distributed.

### R-AUTHZ-044 · The link subject reads one file
Priority: **P1** · Covers: quader-only

A request on the link route whose link opens a file ([storage.md](storage.md) R-STOR-112, R-STOR-113) is the **link subject** (kind
`link`): like the certificate subject never a principal row, a grant, a role, a membership or an owner record, never internal or
external (R-AUTHZ-030), named by the link's public hint, decided by a fixed rule that no binding, policy or level widens.

- **The rule.** `read` of the artifact (`KindArtifact`, no listing, the artifacts' part) at the link's path of the link's repository,
  while that repository is local; nothing through a virtual repository, nothing else: no other path, no description of an item, no
  listing, no wiki, no write, no capability, never `populate`. The repository's level plays no part: a link to a file of a `private`
  repository is what a link is for. A link that opens nothing reads nothing.
- **The creator** ([storage.md](storage.md) Q-STOR-645): the read is allowed only while the link's creator, which the stage reads from the
  principal cache with its status and groups, is an active user whose own decision allows `read` of the artifact and `deploy` on the coordinate the
  read names (the path, the package and the version the format gave it). That decision is the creator's grants, roles and capabilities alone: no token
  scope, no endpoint rule, no Bastion ceiling, which belong to a request and bind the holder's. A creator who is not a user (a service
  account, a CI mapping) or none opens nothing; the break-glass administrator counts as a user.
- **The ceilings** bind it as every subject: a Bastion's distribution first (R-AUTHZ-043), the endpoint's exposure before the rule
  (R-EP-013). The checks of a stored file and the limits follow the decision, as for every download (R-STOR-113).
- **The refusal** is the `404` of a repository the caller cannot see (reason `deny.no-grant`); the route answers every refusal of a link
  alike. The allowed reason is `allow.link`, the source `link` (R-AUTHZ-029).
- **Shape**: rows on the link's repository, none elsewhere (R-BAS-012), so a Bastion keeps nothing of a link's answer for another
  caller of the repository.

*Built on 2026-12-01 (package L2):* [link.go](../../internal/authz/link.go), [decide.go](../../internal/authz/decide.go),
[visible.go](../../internal/authz/visible.go); the subject's file in [subject.go](../../internal/api/edge/subject.go).

Acceptance criteria:

- Unit ([link_test.go](../../internal/authz/link_test.go), milliseconds, the exposure fixture with a remote repository and a
  distribution): `TestR_AUTHZ_044_TheLinkSubjectReadsExactlyOneFile` (the file of a private repository; another path, a listing, a
  description, the wiki, a deploy, another repository, through a virtual repository, a remote repository and a link that opens nothing
  refused; a further endpoint's exposure and a Bastion's distribution bind it; no role, no capability, not internal; the shape).
- Unit ([link_test.go](../../internal/authz/link_test.go), milliseconds): `TestR_STOR_112_ALinkOpensOnlyWhileItsCreatorMayReadAndDeploy` (a
  creator who may read and deploy opens the file, through a Bastion as well; with one of the two or neither, disabled, unknown, a service
  account or a CI mapping that may do both: nothing; the creator's subject carries no request's ceiling).

### R-AUTHZ-045 · A grant that narrows a Debian, RPM or apk repository by package says that its clients get no index
Priority: **P1** · Covers: quader-only

A reader whose read of a Debian, RPM or apk repository depends on the package reads the packages' files but no index of the
repository, and APT, dnf and apk install nothing without one (Q-AUTHZ-457). Every writer of a grant that names packages says so with
the warning `package_patterns_hide_index`, from one rule (`hidesIndex`, [Q-AUTHZ-458](#q-authz-458--the-warning-of-a-package-pattern-that-leaves-a-client-without-its-index)),
when all of these hold for the grant:

- it holds a package pattern, include or exclude: an exclude alone refuses the index too, a path in no package (Q-AUTHZ-160);
- its actions hold `read`, also through a preset;
- a selector covers a local or remote repository of a format whose clients need a signed index of the whole repository
  (`catalog.Facts.WholeIndex`: Debian, RPM, apk). A virtual repository is decided on its members, whose own grants are warned.

| Grant | Where the warning stands | Covered repositories |
|---|---|---|
| A policy | `warnings` of the validation and of a save (R-AUTHZ-021); the policy editor's preview | its selectors' coverage |
| A token scope's element | `warnings` of the answer of a token's create or rotation, at `/scope/repositories/<i>` and of `validate-token-scope`, which the token form asks while the scope is filled in ([Q-AUTHZ-459](#q-authz-459--a-token-scopes-warnings-stand-in-its-form-and-in-the-answer-of-its-create)); under the form's scope before **Create**, beside the value shown once, and under the access a device asks for on a command-line login's page | the decision point's index, instance context, only what the token's owner may read ([Q-AUTHZ-461](#q-authz-461--the-warning-of-a-token-scope-or-a-ci-mapping-counts-only-what-its-owner-or-saver-may-read)) |
| A CI mapping's inline grant | `warnings` of the answer of a save (R-CI-010), at `/grants/inline/<i>/packages`, after the save's own; the mapping editor's warnings | the decision point's index, in the project of a project mapping, only what the saver may read ([Q-AUTHZ-461](#q-authz-461--the-warning-of-a-token-scope-or-a-ci-mapping-counts-only-what-its-owner-or-saver-may-read)); a template covers nothing before the exchange |

The warning never blocks. Each screen and the Terraform provider (a policy by its code, a CI mapping by the server's sentence) say in one
sentence that the clients get no index and what serves such readers: a repository they read whole or, for RPM, an endpoint whose
exposure selects the packages (R-EP-018; RPM's R-RPM-029). A format that filters its documents of many names by name (Helm, Conda,
Cargo, an Ansible remote, Q-AUTHZ-456) is not warned.

*Built on 2026-12-18 (package NAME-INDEX):* `hidesIndex` in [validate.go](../../internal/authz/validate.go), the fact in
[catalog.go](../../internal/formats/catalog/catalog.go), the sentence in
[policy-model.ts](../../web/src/app/features/permissions/policy-model.ts) and [policy.go](../../internal/tfprovider/policy.go).
*Built on 2026-12-18 (package NAME-WARN):* the rule moved to [index_warning.go](../../internal/authz/index_warning.go) with
`Engine.HidesIndexFor` for a grant named by selector text; `scopeWarnings` in [tokens_api.go](../../internal/api/v1/tokens_api.go) and
`savedMappingOut` in [ci_mappings_api.go](../../internal/api/v1/ci_mappings_api.go); the sentences in
[token-secret.ts](../../web/src/app/shared/access/token-secret.ts) and [ci-common.ts](../../web/src/app/features/ci/ci-common.ts);
`ValidateTokenScope` in [tokens_api.go](../../internal/api/v1/tokens_api.go), asked by
[token-form.ts](../../web/src/app/shared/access/token-form.ts) and [cli-login.ts](../../web/src/app/features/cli-login/cli-login.ts);
`Engine.HidesIndexFor` in [index_warning.go](../../internal/authz/index_warning.go) and `tokenOwner` in
[tokens_api.go](../../internal/api/v1/tokens_api.go) count only what the token's owner may read (Q-AUTHZ-461).

Acceptance criteria:

- Unit ([index_warning_test.go](../../internal/authz/index_warning_test.go), milliseconds):
  `TestR_AUTHZ_045_APackagePatternThatHidesAWholeIndexIsWarned` (an include, an exclude alone, a preset, a class selector warn; no
  package pattern, `deploy` alone, a format without a whole index and a virtual repository of the format do not).
- Unit ([index_warning_test.go](../../internal/authz/index_warning_test.go), milliseconds):
  `TestR_AUTHZ_045_ATokenScopeAndACIInlineGrantThatHideAWholeIndexAreWarned` (the decision point's answer: an include, an exclude
  alone, a preset, a format selector, a bare key in its project; not without a pattern, for `deploy` alone, another format, a virtual
  repository, a template, a bare key in the instance context).
- Unit ([index_warning_test.go](../../internal/authz/index_warning_test.go), milliseconds):
  `TestR_AUTHZ_045_ATokenScopeIsWarnedOnlyOfARepositoryItsOwnerMayRead` (an owner who reads the Debian repository is warned, also
  through a pattern; one who reads another repository or nothing, and one whose credential's scope leaves it out, are not).
- Unit ([index_warning_test.go](../../internal/api/v1/index_warning_test.go), milliseconds):
  `TestR_AUTHZ_045_ATokenAndACIMappingThatHideAWholeIndexAreAnsweredWithTheWarning` (the token's answer at the element; the answer
  of `validate-token-scope` on the wire, none for an inheriting scope or a whole read, none for a Debian repository the caller may
  not read, as for one that does not exist, and the `403` of the create for another's account; the mapping's answer after the save's
  warnings, at the grant; none for a grant on a Debian repository the saver may not read, which the administrator is warned of).
- Unit ([whole_index_test.go](../../internal/formats/all/whole_index_test.go), milliseconds):
  `TestR_AUTHZ_045_TheFormatsWhoseClientsNeedAWholeIndex` (exactly `apk`, `deb` and `rpm` set the fact).
- Web unit ([policy-editor.spec.ts](../../web/src/app/features/permissions/policy-editor.spec.ts),
  [profile.spec.ts](../../web/src/app/features/profile/profile.spec.ts),
  [service-accounts.spec.ts](../../web/src/app/features/service-accounts/service-accounts.spec.ts),
  [cli-login.spec.ts](../../web/src/app/features/cli-login/cli-login.spec.ts),
  [ci-editor-screens.spec.ts](../../web/src/app/features/ci/ci-editor-screens.spec.ts)): the policy's preview, the personal and the
  technical token form before **Create** (asked after a pause, gone when the scope reads whole), the token's value, a device's
  command-line login and the mapping's saved warnings show the sentence.
- Integration `authz` (`TestR_AUTHZ_021_ValidationAndPermissions`): validate-policy over a Debian repository answers the warning with a
  package include and none without.
- Integration `ci` (`TestR_CI_010_TheWarningsOfASave`): a mapping whose inline grant reads a Debian repository by package is saved with
  the warning.

## Worked examples

### Team: read everything, write the own scope

Repositories of project `web`: `npm-internal` (local, npm, `packageOwnership: enforce`), `npmjs` (remote of the
public npm registry, `cacheFillAction: read`), `npm-all` (virtual over both, deploy target
`npm-internal`). IdP groups `developers` and `team-web` are synchronized to Quader groups of the
same names.

```json
[
  {
    "name": "npm-consumers",
    "description": "Every developer reads all npm repositories",
    "resources": { "repositories": ["@any-virtual:npm", "@any-local:npm", "@any-remote:npm"] },
    "entries": [{ "principal": "group:developers", "actions": ["read"] }]
  },
  {
    "name": "team-web-publish",
    "description": "Team web publishes, tags and deprecates its own scope",
    "resources": {
      "repositories": ["web/npm-internal"],
      "packages": { "include": ["@web/*"] }
    },
    "entries": [
      { "principal": "group:team-web", "actions": ["annotate", "deploy", "read"] },
      { "principal": "user:lead-web", "actions": ["deploy", "manage", "read"] }
    ]
  }
]
```

Developer setup (token with the default scope, from the client setup instructions):

```sh
npm config set registry https://quader.example.com/api/npm/web/npm-all/
npm config set //quader.example.com/api/npm/web/npm-all/:_authToken "$QUADER_TOKEN"
```

Outcome: every developer installs everything through `npm-all`. Members of `team-web` publish
`@web/*`; the first publish makes `group:team-web` the owner, so any team member may publish the
next version. Nobody else publishes under `@web/`. `lead-web` can additionally repair ownership,
for example after an import, and pre-assign names (R-AUTHZ-019). The trace of R-AUTHZ-015 walks
through the individual decisions.

The two policies are global, because `npm-consumers` covers the npm repositories of every project. Inside the
project the same team can instead be given roles: `group:team-web` as `developer` and `user:lead-web` as
`maintainer` of `web` read, publish and repair every repository of the project without any policy; the policy
`team-web-publish` stays the way to narrow publishing to `@web/*` (R-AUTHZ-026).

### GitLab CI: read all internal npm packages, publish only project-derived names

Goal: every pipeline of GitLab group `acme` may install any internal npm package. Jobs on
protected refs may also publish names derived from their own project: `@<top-level group>/<project
name>` and `@<top-level group>/<project name>-*`.

Shared read access is a policy that names the mappings as principals:

```json
{
  "name": "ci-read-internal",
  "description": "CI pipelines read all npm repositories",
  "resources": { "repositories": ["@any-virtual:npm", "@any-local:npm", "@any-remote:npm"] },
  "entries": [
    { "principal": "ci:gitlab-internal/acme-publish", "actions": ["read"] },
    { "principal": "ci:gitlab-internal/acme-read", "actions": ["read"] }
  ]
}
```

The mappings use the condition, grant and template syntax of
[ci-federation.md](ci-federation.md) (R-CI-010, R-CI-013, R-CI-014) on a self-managed issuer
`gitlab-internal`. Path claims are used here for readability; pinning by group ID is limited by
GitLab's hierarchy (H-27 of that page). Because the only write comes from an inline grant with
`ownership: bind_project`, the unpinned `acme-publish` passes the `unpinned_write` rule (R-CI-010)
and is saved with the warning `unpinned_condition`; H-30 of that page records what path-only read
mappings still allow.

```json
[
  {
    "name": "acme-publish",
    "priority": 100,
    "match": { "all": [
      { "claim": "project_path", "glob": "acme/**" },
      { "claim": "ref_protected", "equals": true }
    ]},
    "grants": {
      "policies": ["ci-read-internal"],
      "inline": [
        { "repositories": ["web/npm-internal"],
          "packages": { "include": [
            "@{{ project_path | segment 0 | slug }}/{{ project_path | segment -1 | slug }}",
            "@{{ project_path | segment 0 | slug }}/{{ project_path | segment -1 | slug }}-*"
          ]},
          "actions": ["read", "deploy"],
          "ownership": "bind_project" }
      ]
    }
  },
  {
    "name": "acme-read",
    "priority": 900,
    "match": { "claim": "project_path", "glob": "acme/**" },
    "grants": { "policies": ["ci-read-internal"] }
  }
]
```

Rendered for three jobs:

| `project_path` | `project_id` | `ref_protected` | Mapping | Publishable names | Owner on first publish |
|---|---|---|---|---|---|
| `acme/web/frontend` | 4711 | `true` | `acme-publish` | `@acme/frontend`, `@acme/frontend-*` | `ci:gitlab-internal:project:4711` |
| `acme/mobile/frontend` | 4712 | `true` | `acme-publish` | `@acme/frontend`, `@acme/frontend-*` | `ci:gitlab-internal:project:4712` |
| `acme/web/frontend` | 4711 | `false` (merge request branch) | `acme-read` | none | none |

The derivation collides for 4711 and 4712, and package ownership resolves it: whichever project
publishes `@acme/frontend` first owns it, and the other gets 403 `package_owned_by_other_owner`
until an owner adds it as a co-owner (R-AUTHZ-019). If project 4711 is renamed and a new project
takes over its old path, the new project renders the same names but has a different `project_id`,
so it cannot publish versions of packages 4711 owns.

Job (the hidden job `.quader` that exchanges the ID token is the one in the examples of
[ci-federation.md](ci-federation.md)):

```yaml
publish-npm:
  extends: .quader
  image: node:24-bookworm                                # example
  rules:
    - if: $CI_COMMIT_REF_PROTECTED == "true"
  script:
    - |
      cat > .npmrc <<'EOF'
      registry=https://quader.example.com/api/npm/web/npm-all/
      //quader.example.com/api/npm/web/npm-all/:_authToken=${QUADER_TOKEN}
      EOF
    - npm ci
    - npm publish --registry https://quader.example.com/api/npm/web/npm-all/
```

Expected results:

- Project 4711 on `main` (protected): `npm ci` succeeds and `npm publish` of `@acme/frontend`
  succeeds; `npm publish` of `@acme/payments` gets `E403`.
- Project 4711 on an unprotected branch: `npm ci` succeeds; `npm publish` gets `E403`
  (`acme-read` grants only `read`).
- Project 4712 on `main` after 4711 has published: `npm publish` of `@acme/frontend` gets `E403`
  `package_owned_by_other_owner`; `@acme/frontend-cli`, still unclaimed, succeeds and is owned by
  4712.

## Deferred

<details>
<summary>Deferred catalog entries (24)</summary>

| ID | Priority | Reason |
|---|---|---|
| IAM-008 | Later | Scan-related roles; no scanning engine is planned. |
| IAM-026 | Later | Release-set resources; release sets are not planned soon. |
| IAM-027 | Later | Distribution-target resources; distribution to edge instances is not planned soon. |
| IAM-028 | Out of scope | CI pipeline-source resources; Quader bundles no CI engine. |
| IAM-033 | P2 | Older policy interfaces with whole-policy replacement; the single policy API of R-AUTHZ-021 replaces them. |
| IAM-034 | P2 | Fine control over anonymous grants by non-administrators; no policy names `anonymous` (Q-AUTHZ-279), and the Owner of a project opens its repositories only up to the level an administrator gave the project (R-AUTHZ-033). |
| IAM-053 | P2 | Project members through the assignment of custom roles; the projects of R-AUTHZ-026 have members with four fixed roles and project policies. |
| IAM-054 | P2 | Global roles for projects. |
| IAM-055 | P2 | Custom project roles; the four fixed roles of R-AUTHZ-026 (Q-AUTHZ-208) cover the MVP. |
| IAM-056 | P2 | Role action catalog. |
| IAM-058 | P2 | Sharing repositories across projects; no repository is shared (Q-AUTHZ-206). |
| IAM-059 | Later | Project-aware sharing through internal remote repositories. |
| IAM-060 | P2 | Per-project build repositories. |
| IAM-061 | P2 | Project storage quotas. |
| IAM-063 | P2 | Environments. |
| IAM-064 | P2 | Environments on roles and repositories. |
| IAM-065 | Later | Project-scoped scan policies. |
| IAM-066 | Later | Migration from permission policies to projects. |
| IAM-068 | P2 | Custom project role and environment operations; the MVP subset (projects, members with fixed roles, the move of a repository) is in R-AUTHZ-026. |
| ADMAPI-019 | P1 in the catalog, P2 here | Custom global role operations belong to the project-role model (IAM-054), which stays P2; the fixed system roles of R-AUTHZ-010 cover P1 needs. |
| ADMAPI-025 | P2 | Older policy interface with resource sections (same reason as IAM-033). |
| ADMAPI-026 | P2 | Oldest repository-only policy interface (same reason as IAM-033). |
| TOK-011 | P2 | Project-role token scopes; a token reaches a project role only through its repository scope (R-AUTHZ-013, Q-AUTHZ-215). |
| TOK-013 | P2 | Project membership read scopes; a token reaches a project role only through its repository scope (R-AUTHZ-013, Q-AUTHZ-215). |

</details>

## Security notes

- **Canonical coordinates.** Authorization is only as good as the coordinate it gets. Paths and
  names are decoded once, normalized, and rejected when they contain traversal or ambiguous segments
  before evaluation (R-AUTHZ-005). A parser that decoded twice, or let `@acme%2f..` through, would
  turn name grants into path traversal.
- **Declared name equals authorized name.** An upload is authorized against the name its content
  declares. Otherwise a principal limited to `@acme/*` could upload, under an `@acme/` path, a
  tarball that the indexer records as `@other/evil`, and so bypass name grants and ownership
  through the raw file endpoint (R-AUTHZ-005, R-AUTHZ-007).
- **Claim values cannot widen grants.** The escaping of R-CI-014 and the matcher's rule that a
  backslash makes the next character literal (R-AUTHZ-005) must agree, and the unit tests of both
  pages share the `a\*b` case.
- **Principals by ID.** Grants, role bindings, memberships and owners follow the principal's immutable ID, so a
  deleted and recreated user, group or mapping of the same name inherits nothing (R-AUTHZ-002).
- **The project is part of every name.** A global selector, a token scope and an exposure rule name the project
  (`web/npm-internal`), and a bare key there is refused, so a repository that another project creates under the same
  key is never covered by accident; a project's own objects take bare keys that resolve in that project only
  (R-AUTHZ-004). A project the caller cannot see answers like one that does not exist (R-AUTHZ-016).
- **Path-derived names and renamed projects.** INV-10's example derives names from `project_path`,
  which changes on rename or transfer. GitLab refuses ID tokens whose `sub` contains a reused
  project path, but other path claims carry no such guard (CIOIDC-034). Owners keyed by
  `project_id` keep a project that inherits an old path from publishing the previous project's
  packages.
- **Merged metadata isolation.** A merged npm document or NuGet registration cached for one subject
  can contain versions from members another subject cannot read; R-AUTHZ-009 rule 4 forbids serving
  it across differing readable-member sets. Dependency confusion through partially readable
  virtual repositories is closed by pin rules and namespace claims, which ignore the caller's
  permissions on purpose (R-REPO-023).
- **Session cookies do not populate.** The cookie rides along on cross-site top-level navigations
  and same-origin image loads, so cookie-authenticated requests never pass the populate check
  (R-AUTHZ-008).
- **CI tokens cannot transfer ownership.** Only people and service accounts add, remove or release
  owners (R-AUTHZ-019).
- **No existence oracle.** Refused reads get 404 that is byte-identical to "missing", authorization
  runs before the existence lookup, refused writes get 403 whatever exists, and search counts are
  filtered (R-AUTHZ-016).
- **Security administrators reach content.** `security-admin` holds no content rights through its
  role, but it writes policies and can therefore grant itself any content right. Every such change
  is audited in the transaction that makes it (R-AUTHZ-029); H-22 records the missing two-person
  rule.
- **Public populating.** A remote repository with `public` artifacts and `cacheFillAction: read` lets anyone make Quader
  download arbitrary upstream packages: storage growth, upstream rate limits, possibly upstream cost. The repository API
  flags the write that opens it with the warning `public_populates_remote`. The per-repository fetch budget
  `limits.maxConcurrentFetches` of [repositories-and-proxy.md](repositories-and-proxy.md)
  R-REPO-040 is shared by the whole installation, so it bounds concurrent upstream fetches of one
  repository whatever the replica count; it bounds concurrency, not volume, and the per-replica
  `proxy.max_concurrent_fetches` grows with the number of `web` replicas and with autoscaling.
  Where remote repositories are public, set `cacheFillAction: deploy` and grant `deploy` to named groups only
  (R-AUTHZ-008).
- **Removed grants: a bounded window on every replica.** A removed grant stays usable on a replica
  until that replica has applied the change (R-AUTHZ-028). The window is typically 100 ms plus one
  index build while Valkey is available. With Valkey unavailable or its messages lost or forged, it
  is at most `cluster.epoch_poll_interval` plus 1 s. It is never longer than
  `authz.cache.max_staleness` plus one build, about 10.5 s by default, even on a replica cut off
  from PostgreSQL, because such a replica stops deciding instead of deciding on old grants. A
  PostgreSQL failover that lost commits does not extend it: an epoch number that later writes
  reuse is recognised by its `changed_at` (R-AUTHZ-028).
  - Who is affected: a holder of a valid credential who keeps using a right that an administrator
    has just removed.
  - What closes the window for a credential: revoking it ends it on the timeline of
    [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-023, independently of
    the grant index.
  - Writes are re-checked at commit on the committing replica's index (R-AUTHZ-015), so the window
    applies to them as well.
- **Valkey grants nothing.** No grant, index or decision is kept in Valkey (R-AUTHZ-028,
  [architecture.md](architecture.md) Q-ARCH-16). Whoever can write under Quader's Valkey prefix can
  make replicas run extra epoch queries, at most 20 per second per replica however many messages
  they forge. They cannot widen a permission, and they cannot suppress an audit event, because no
  audit decision reads Valkey (R-AUTHZ-029). By dropping messages they can delay a change by at
  most `cluster.epoch_poll_interval` plus 1 s, because the change log in PostgreSQL still applies
  it (H-49).
- **Who may open is an installation setting.** The restricted levels (R-AUTHZ-037) keep a level to holders of
  `security-settings:write`; they decide only later choices and close nothing that is open. Their gaps are on
  [security/visibility.md](../security/visibility.md).
- **Levels read, nothing more.** A visibility level gives only `read` (R-AUTHZ-033): it never makes anybody a package owner,
  never covers a write. A leaked technical token or a private CI's token reads what is `internal` besides what was granted to
  it by name (H-1052 of [security/visibility.md](../security/visibility.md)); a public CI's token reads only its grants and what
  is `public` (R-AUTHZ-030). Only an administrator opens a project; its Owner opens
  repositories within it (R-AUTHZ-033 rule 4). The levels and their gaps are the subject of
  [security/visibility.md](../security/visibility.md).
- **Administrator power stays out of everyday tokens.** Tokens exercise roles only through
  `admin: true` or `system` items (R-AUTHZ-013). A leaked personal access token of an
  administrator therefore exposes that person's content rights, not the instance. The same holds for a project: an
  Owner administers it only through a session or an `admin: true` token, so its leaked everyday token carries the
  role's content actions, not the project's members and policies (R-AUTHZ-026).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-AUTHZ-1 · Endpoint gate on virtual repositories

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Explicit gate | Using a virtual repository needs `read` on it; content is still decided on the member that holds or receives it (R-AUTHZ-009) | Which aggregated endpoints a group uses is a visible, audited policy decision; membership changes never widen access; the gate is one repository-level check | One extra selector per consumer policy (`@any-virtual:npm`); a forgotten gate shows up as 404 on the virtual endpoint |
| (b) Implied gate | Anyone who can read at least one member may use the virtual repository; a virtual repository carries no grant of its own, as in the catalog (IAM-024) | No extra grant | An endpoint cannot be withheld from a group that reads one member; listings and setup instructions show virtual repositories to everyone who reads any member; virtual keys in policies would serve only `manage` |
| (c) Sufficient gate | `read` on the virtual repository reads every member through it | One grant per endpoint, simplest to administer | Adding a private repository as a member silently exposes it to every reader of the virtual repository; breaks the per-member merge isolation of rule 4 and the promise of R-AUTHZ-012 that membership changes expose nothing |

**Choice:** (a) — `read` on a virtual repository is an endpoint gate and never a source of content rights.

**Rationale:** (c) fails the security bias outright: a `repository-admin`, who holds no content rights, could expose any repository by adding it as a member. (a) and (b) both decide content on the member, so the difference is only whether the endpoint itself is grantable. (a) makes it so at the cost of one selector, which the worked example's `npm-consumers` policy already carries. It gives the anonymous rule (rule 6) and the listing rule (rule 7) a clear basis, and it is the version that [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-019 step 1 already implements, so no other page moves. Clients see only the virtual URL either way, and a missing gate answers 404 like a missing repository (R-AUTHZ-016). The development agent would revisit this if forgotten gates turn out to be a recurring configuration mistake. The remedy would then be a policy-API warning when a policy grants `read` on every member of a virtual repository but not on the repository itself, not a change of model.

**Applied in the spec:** R-AUTHZ-009 already followed (a). Its closing paragraph now states that policies may name virtual repositories by key, pattern and class, restricted to `read` and `manage`, which settles the catalog's open point in IAM-024. It no longer calls the alternative open. New rule 8 in R-AUTHZ-009 and a new bullet and acceptance criterion in R-AUTHZ-017 fix that content in unreadable members is always answered as missing through a virtual repository, whatever `hideExistence` says; the setting changes only the answer to a refused gate.

### Q-AUTHZ-2 · Ownership enforcement default for new npm and NuGet local repositories

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `enforce` by default | New npm and NuGet local repositories check ownership on every mutating operation (R-AUTHZ-018) | Matches the public registries: [npm](https://docs.npmjs.com/cli/v11/commands/npm-owner) lets only a package's owners publish new versions, and [nuget.org](https://learn.microsoft.com/en-us/nuget/nuget-org/publish-a-package#manage-package-owners-on-nugetorg) makes the first publisher the owner. Overlapping name patterns between teams and CI projects are refused instead of silently mixed, and every name is claimed from its first publish | A grant to a single user makes that user the personal owner; hand-overs need an explicit co-owner; packages imported with versions arrive unclaimed, so only `manage` holders publish them until owners are assigned (rule 3) |
| (b) `off` by default | Only CI grants with `bind_project` check ownership; repositories opt in | No ownership handling in small installations | A human or service account holding `deploy` on an overlapping pattern can publish versions of a package that a non-`bind_project` grant published first. Switching on later leaves every existing name unclaimed, so only `manage` holders can publish them (rule 3) |
| (c) Record-only by default | Owners are recorded on first publish and conflicts are audited, but nothing is refused until an administrator switches to `enforce` | Names are already claimed when enforcement starts; conflicts can be observed first | A third mode to build, test and explain; no protection until someone acts, and a conflict found in the audit log has already shipped |

**Choice:** (a) — new npm and NuGet local repositories enforce ownership unless the create request says `off`.

**Rationale:** Under (b) only `bind_project` grants are checked. A person or service account holding `deploy` on a pattern that overlaps a CI project's names therefore publishes the next version of that project's package unchecked, and the owner constraint "GitLab CI jobs write the packages the job produces" holds only against other CI jobs. (a) closes that gap and protects every name from its first publish on. (c) records the same owners but refuses nothing until someone switches, so it costs a third mode without buying protection. Users of npm and NuGet already know an owner-only publish from the public registries, and a refusal arrives as an ordinary `E403` or HTTP 403 in npm, pnpm, Yarn, dotnet and nuget.exe. The personal-owner cost of (a) is contained: the worked examples grant `deploy` to groups and CI mappings, and owners or `manage` holders add co-owners through R-AUTHZ-019. The import cost is one owner assignment per imported name (R-AUTHZ-019), made once by a `manage` holder. The development agent would revisit this if the walkthrough shows personal ownership from user-level grants getting in the way, or if imports make rule 3 a recurring blocker. The refinements would then be a policy-API warning on user-level `deploy` grants in enforcing repositories, and an import option that assigns owners as packages arrive.

**Applied in the spec:** R-AUTHZ-018: the default is normative ("MUST get `enforce` when the create request does not set the field"), and `off` is an explicit per-repository choice. A new bullet states that coordinates without a package name are not subject to ownership. A new acceptance criterion covers the default for npm and NuGet. The decision table at the top of the page states the default.

### Q-AUTHZ-3 · Built-in principal for all authenticated users

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded by [Q-AUTHZ-263](#q-authz-263--visibility-levels-replace-the-anonymous-switch-the-principal-authenticated-and-requireauthentication)**: the level `internal` reads for every internal user (R-AUTHZ-030, R-AUTHZ-033), and the principal `authenticated` is gone; the reasons of (d) carry over to who is internal (Q-AUTHZ-268).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No built-in principal | Administrators use an IdP group that contains everyone, or an auto-join group (P1, R-AUTH-019) | Nothing new to build | In the MVP there are no auto-join groups, so the first developer cannot install anything until the IdP emits an all-employees group claim; the most common first policy depends on IdP configuration outside Quader |
| (b) `authenticated`, any action | Built-in principal for users and service accounts that can hold any action | Also covers "everyone may publish to a sandbox" | Under ownership enforcement a write through it would make `authenticated` the owner (R-AUTHZ-018 rule 2), so everyone co-owns the name; one careless entry opens writes to the whole organization |
| (c) `authenticated`, `read` only, users and service accounts | As (d), but service-account tokens count as authenticated too | Automation outside GitLab reads without a grant of its own | Every service account gains the organization-wide read grants without anyone granting them, also one created for SCIM provisioning or monitoring, whose tokens default to `inherit: true` (R-AUTH-024) and may be non-expiring (R-AUTH-026); breaks the rule of R-AUTH-019 that keeps service accounts out of auto-join groups |
| (d) `authenticated`, `read` only, users only | Built-in principal for every user (UI session, personal access token), never for service accounts or CI tokens; entries may hold only `read`; no roles, no ownership, not grantable by delegated managers or project administrators (R-AUTHZ-030) | Covers the motivating case on day one; cannot widen writes or ownership; the rights of every non-human credential trace back to a grant that names it, its groups or its CI mapping | Writes for everyone, and reads for every service account, still need a group (deliberately) |
| (e) `authenticated` including CI tokens | As (c), but CI tokens count as authenticated too | One rule for every credential | A job of any project on a trusted CI issuer would gain the organization-wide grants; CI rights would no longer be fully described by mappings, the property R-AUTHZ-002 protects by refusing auto-join groups for CI |

**Choice:** (d) — a read-only built-in principal `authenticated` that covers every user and no service account or CI token, delivered in the MVP.

**Rationale:** The MVP has no auto-join groups, so without a built-in principal (option (a)) a deny-by-default installation is unusable until the IdP is reconfigured, and that would be the first thing the walkthrough trips over. Limiting the principal to `read` keeps it out of the ownership model and makes it impossible to open writes to everyone by accident, which rules out (b); "everyone may write here" stays possible through a group, deliberately. What remains is which credentials count. In the MVP the principal stands in for an auto-join "everyone" group, and R-AUTH-019 never applies such groups to service accounts or CI identities. (c) would break that rule. A service account is created for one purpose, its tokens default to `inherit: true` and are the credentials most often stored in other systems, so a SCIM provisioning or monitoring token would read every internal package without anyone granting it. (e) would do the same for every GitLab job, against R-AUTHZ-002 and R-CI-013. (d) costs automation that should read everything one group membership. The name `authenticated` stays, because the question asks for "all authenticated users", and a misreading fails closed: a service account that someone assumed covered gets 404 and visibly needs a grant, never more access than intended. Unlike `anonymous`, pattern and class selectors are allowed, because covering repositories created later is the point and every caller is known. Delegated managers and project administrators cannot add it, so organization-wide exposure stays with `policies:write`. The cost is one built-in principal row, one element in the principal set and one validation rule. This refines INV-9 the way `anonymous` already does: `authenticated` acts as an implicit group of every user. The development agent would revisit this if a real write-for-everyone case appears, which would need an explicit owner rule first, or if installations routinely put every service account into one group; an opt-in built-in principal for service accounts would then be weighed.

**Applied in the spec:** New requirement R-AUTHZ-030 (MVP), with an acceptance criterion that a service-account token without its own grant gets `E404`. R-AUTHZ-002: principal kind table and principal sets (UI sessions and personal access tokens include `authenticated`; service-account tokens and CI tokens never do) plus an updated acceptance criterion. R-AUTHZ-010: role bindings to `authenticated` answer 422 `role_not_allowed`. R-AUTHZ-021: new 422 code `authenticated_write_action`. R-AUTHZ-025 and R-AUTHZ-026: delegated managers and project administrators cannot grant to it. The model table, the decision table, the pseudo-code comment of R-AUTHZ-015 and the security notes are updated to match.

### Q-AUTHZ-4 · Default populate action of remote repositories

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Revisited on 2026-10-28 after the owner added the Valkey, horizontal-scale, backup and storage-class constraints: the choice stands. The rationale claimed that the concurrency limits bound the rate of anonymous fetches. The load now needs several `web` replicas whose count autoscaling changes, so the per-replica limit `proxy.max_concurrent_fetches` grows with the replica count; the per-repository budget `limits.maxConcurrentFetches` is shared by the installation (R-REPO-040, [repositories-and-proxy.md](repositories-and-proxy.md) Q-REPO-8) and keeps its bound whatever the replica count. Cross-replica request collapsing (INV-11) merges concurrent fetches of the same path only, not fetches of different packages. The rationale and the security note now say so; the risk still needs the same two explicit administrator decisions.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `read` | Every caller who may read a remote repository may also make it fetch uncached content and refresh expired metadata (R-AUTHZ-008) | Behaves like the pull-through proxy users expect; no per-user inconsistency; no `deploy` grants on repositories that never accept uploads | With anonymous read on a remote repository, anyone can make Quader download arbitrary upstream packages |
| (b) `deploy`, as in the catalog (IAM-023) | Only `deploy` holders populate; everyone else gets what is cached | Frozen-mirror semantics everywhere; new third-party packages enter only through chosen principals | `npm install` of an uncached package answers `E404` through the virtual repository for one developer and works for a colleague who holds `deploy`, the most common support case of such proxies; `deploy` must be handed out on repositories nobody deploys to |
| (c) Split by caller | `read` populates for authenticated callers, while anonymous callers never populate unless the repository opts in | Removes the anonymous download risk by default | Brings back the inconsistent 404s for exactly the anonymous mirror case that anonymous read is usually granted for; a hidden third rule beside `read` and `deploy` |

**Choice:** (a) — `cacheFillAction` defaults to `read`, `deploy` stays available per repository as frozen-mirror mode, and anonymous populating is flagged when it is granted.

**Rationale:** The pull-through proxy is an owner constraint, and (a) is the only option under which it behaves the same for every reader. The risk that (c) addresses needs two explicit administrator decisions: turning on the runtime switch `anonymousAccess`, which is off by default, and a policy that names the remote repository by key for `anonymous` (R-AUTH-037, R-AUTHZ-003); an operator can also forbid anonymous access outright through the YAML ceiling. The policy API now names the consequence at the moment the grant is made (warning `anonymous_populates_remote`). The concurrency limits of [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-040 bound the rate of anonymous fetches but not their volume. The per-repository budget `limits.maxConcurrentFetches` holds for the whole installation (Q-REPO-8); the per-replica `proxy.max_concurrent_fetches` grows with the number of `web` replicas. The development agent would revisit this if operators report storage growth or upstream rate-limit incidents caused by anonymous populating, or if autoscaling makes the per-replica bound meaningless in practice. (c) would then become an opt-in per remote repository, not the default.

**Applied in the spec:** R-AUTHZ-008: the reasoning paragraph is marked as decided, and the default is stated for every new remote repository. New bullet "Anonymous populating is flagged" with the warning `anonymous_populates_remote`, plus an acceptance criterion. R-AUTHZ-021 lists the new warning. The security note on anonymous populating mentions it. After the revisit: the rationale and the security note on anonymous populating state which concurrency bound is per replica and which is shared by the installation.

### Q-AUTHZ-5 · Default audit level for reads

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Revisited on 2026-10-28 after the owner added the Valkey, horizontal-scale, backup and storage-class constraints: the choice stands, and its grounds changed. The rationale relied on PostgreSQL being the only coordination store. Under INV-3, Valkey now holds shared ephemeral state, so the deduplication store that option (d) lacked exists. The options table and the rationale are updated. With the load spread over several `web` replicas, option (c) writes one audit row per download of the whole installation, which strengthens the case for (b). The aggregation of refused anonymous requests now has a bound that holds across n replicas without Valkey (R-AUTHZ-029).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `none` | No read events; refused reads appear only in `quader_authz_decisions_total` | Least audit volume | Probing (many refused reads of guessed names) leaves no attributable trace |
| (b) `denied` | Refused reads are audited, allowed reads are not | Refusals are rare and signal probing or misconfiguration; volume follows refusals, not traffic | An authorized reader's downloads are not attributable (H-23) |
| (c) `all` | Every read is audited | Every download attributable | One `npm ci` of a typical project issues hundreds of requests; audit rows in PostgreSQL (INV-16) then grow with the download rate and make the audit table the largest write load of an HA installation |
| (d) `denied` plus first-read sampling | Refused reads, plus one event per principal, package version and day, deduplicated with a `SET … NX` key in Valkey that expires after the day | Attribution of who fetched what, at bounded volume; a lost Valkey key only writes a duplicate event, never drops one | One Valkey round trip on every allowed read, the hottest path of the system. Whoever can write to Valkey can set a key in advance and so suppress the event, which makes the audit record depend on Valkey, against [operations-and-observability.md](operations-and-observability.md) R-OPS-015. While Valkey is unavailable, deduplication must fall back to per-replica memory, which multiplies events by the replica count, or to a PostgreSQL upsert per download, which brings back one write per read. Attribution of downloads is not an owner requirement |

**Choice:** (b) — refused reads are audited by default, and allowed reads only with `authz.audit.reads: all`.

**Rationale:** (b) keeps the security signal of refused reads while the audit store stays sized by refusals. That matters because PostgreSQL is the audit store and the system of record (INV-3, INV-16), every replica writes to it, and the load is spread over several `web` replicas by design (INV-12). (c) is one setting away for installations that must attribute every download, and H-23 says so. (d) is the attractive middle ground. With Valkey part of every installation, its deduplication no longer needs a database write per read, but it still puts a network round trip on every allowed read, and a key planted in Valkey would suppress an audit event, which R-OPS-015 rules out for every audit record. While Valkey is down, it degrades into either an event flood or that database write. Nothing the owner asked for needs it. The development agent would revisit this if a compliance requirement for download attribution appears. (d) would then deduplicate in each replica's memory, as R-OPS-015 does for denials, and accept up to one event per `web` replica, principal, version and day.

**Applied in the spec:** No change to the setting; R-AUTHZ-029 already defaulted to `denied`. A new bullet there states the decision and points to H-23. After the revisit: option (d) and the rationale reflect Valkey. R-AUTHZ-029 aggregates anonymous 401 events with the per-replica deduplication of [operations-and-observability.md](operations-and-observability.md) R-OPS-015, keyed by client address, so the bound grows with the replica count only, never with the scan rate. A Valkey limiter was considered for this and rejected: R-OPS-015 keeps audit state out of Valkey, and a counter in Valkey would let whoever can write to Valkey suppress audit events. R-AUTHZ-029 also states that allowed populates are audited once per upstream fetch, not once per collapsed requester, and what a drain and a crash do to buffered events.

### Q-AUTHZ-6 · Default `ownership` of CI inline grants that write

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `none` by default | A writing inline grant claims names for the mapping (R-AUTHZ-018 rule 2), so every project the mapping matches co-owns them | Sharing across projects needs no configuration | A group-wide mapping (`acme/**`) silently makes all its projects co-owners of everything any of them publishes, which defeats per-project ownership without anyone noticing |
| (b) `bind_project` by default for grants with `deploy`, `overwrite` or `delete` | The first publishing project owns the name; `"ownership": "none"` shares on purpose | Per-project ownership, the owner constraint's "packages the job produces", holds without extra configuration; sharing remains one explicit field away | A monorepo split across several GitLab projects must say `none` |
| (c) No default | A writing inline grant must state `ownership`; saving without it answers 422 | Nobody relies on a default they did not see | Friction on every mapping although the safe value is obvious; examples and configuration as code grow a mandatory field |

**Choice:** (b) — a writing inline grant that omits `ownership` is saved as `bind_project`, and any other inline grant as `none`.

**Rationale:** (b) makes the secure outcome the default and keeps it visible: the default is applied and stored at save time, so mapping reads, issuance records and explanations all show the effective value, and nothing is inferred at evaluation time. (a) fails silently in exactly the setup the CI examples use, a mapping that matches a whole GitLab group. (c) buys no safety over (b), because the default already is the safe value. Sharing stays visible too: an explicit `none` on a writing grant is saved with the warning `shared_ownership` ([ci-federation.md](ci-federation.md) R-CI-010), so the administrator sees the co-ownership at the moment of choosing it. Grants without a package name (paths only, formats without names) store the value without effect, because ownership needs a name (R-AUTHZ-018). This depends on claim-on-first-publish staying the CI acquisition rule (Q-CI-6 in [ci-federation.md](ci-federation.md)). The development agent would revisit this if many installations publish one package family from several GitLab projects; a mapping-level default could then be added.

**Applied in the spec:** R-AUTHZ-014: new bullet "Ownership default (Q-AUTHZ-6)", which also names the warning `shared_ownership` for an explicit `none`, and an acceptance criterion. R-AUTHZ-018: the "when ownership is checked" list refers to the default. The decision table at the top of the page states it. R-CI-013 on [ci-federation.md](ci-federation.md) already specifies the same default and the warning, so the two pages agree.

### Q-AUTHZ-7 · CI delegations and P1 projects

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Independent in P1 | CI delegations (R-CI-023) and projects (R-AUTHZ-026) stay separate; an administrator may name a project's administrator group as the delegate of a CI delegation | No change to either page; covers team onboarding; each feature ships and is tested on its own | The delegation repeats the repository list that the project already has |
| (b) Delegation references a project | The allowed repositories of a CI delegation follow the project's repositories automatically | No duplicate repository list | Couples two P1 features; assigning a repository to a project silently widens what the delegate may grant to CI jobs, without the administrator who set the delegation's bounds acting |
| (c) Project administrators are CI delegates | GitLab project or namespace IDs are recorded on the project, and its administrators manage CI mappings for its repositories | One delegation unit | Lets project administrators decide which GitLab projects act for them, a trust decision about CI identity that belongs to system administration; the largest change to R-CI-023 |

**Choice:** (a) — CI delegations stay independent of projects in P1.

**Rationale:** Both features are P1 and do not affect the MVP prototype. (a) keeps each bound explicit: what a CI delegate may grant is exactly what an administrator wrote into the delegation, and nothing widens it implicitly. The duplicate repository list is small and visible. The development agent would revisit this when projects gain roles in P2. A delegation could then reference a project, but its repository bound would be copied from the project when an administrator saves the delegation, not followed live, so the bound still changes only through an administrator's action.

**Applied in the spec:** R-AUTHZ-026 states that CI mapping delegation is independent of projects in P1. No change to [ci-federation.md](ci-federation.md) is needed.

### Q-AUTHZ-8 · Spec page for build metadata

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) New page `builds.md` (`R-BLD`) | Build records, their API, retention and promotion get their own page before P1 work on builds starts | One page per model; build records have their own resource type in policies and scopes (R-AUTHZ-027, R-AUTHZ-013), their own API and their own lifecycle | One more page to keep consistent |
| (b) Fold into [repositories-and-proxy.md](repositories-and-proxy.md) | Build records become a section of the repository page | No new page | Build records are selected by build name, not by repository; that page would own two unrelated models |
| (c) Fold into [storage.md](storage.md) | Build records as metadata rows plus blobs | Close to where their bytes live | Mixes an API and a permission model into the storage mechanism page |
| (d) Defer build records to P2 | No page now; build records, R-AUTHZ-027 and the retention rules that act on them (RET-023, RET-037) move to P2, as [storage.md](storage.md) Q-STOR-3 (c) proposes | Smaller P1 | `resourceType: build` and the `builds` scope part are already reserved (R-AUTHZ-021, R-AUTHZ-013); P1 retention rules lose the records they act on; it postpones the question of which page owns the model instead of answering it |

**Choice:** (a) — a dedicated page `builds.md` with prefix `R-BLD`, written before P1 work on builds starts.

**Rationale:** Build records have their own API, retention, promotion and permission resource type. Only (a) gives them one owner, and storage.md (Q-STOR-3) and api-and-ui.md (Q-API-5) ask the same question, so all three can converge on the same answer. (d) changes when builds are built, not who owns them, and the P1 retention rules depend on them. Builds stay P1, so the MVP prototype is unaffected either way. The development agent would revisit this if build information is cut down to properties on ordinary artifacts, in which case [storage.md](storage.md) would own it.

**Applied in the spec:** R-AUTHZ-027 names `builds.md` (`R-BLD`) as the owner and refers to the `builds` part of token scopes. Creating the page and its row in the page table of [README.md](README.md) is outside this page.

### Q-AUTHZ-9 · Shape of the repository part of a token scope

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The policy resource set | Each scope element is `repositories`, `packages` (`include`, `exclude`), `paths` (`include`, `exclude`), `actions` | One matcher and one validator serve policies, scopes and CI inline grants (R-AUTHZ-005, R-CI-013); the npm package-bound CI token of [formats/npm.md](formats/npm.md) already speaks of a package include pattern | Slightly more verbose JSON |
| (b) One `include`/`exclude` pair interpreted by format | The pair means package names in formats that have them and paths otherwise | Shorter | A scope that spans several formats (`@any-local`) cannot say which meaning applies; the same string means a name in one repository and a path in another |
| (c) Paths only, in the catalog's string grammar | `artifact:<repo>/<path>:<actions>` style elements | Familiar from the catalog (TOK-012) | Reintroduces the trap where a path pattern admits a tarball but not the separately stored metadata (PKG-NPM-047); a second grammar beside JSON |

**Choice:** (a) — a scope element is a policy resource set plus `actions`.

**Rationale:** (a) is the only option in which a pattern means the same thing wherever it appears. That matters most for scopes, which are often written by users and pasted into automation. It needs no code beyond what policies need. (b) is ambiguous by construction, and (c) brings back a trap the name patterns were introduced to close. Nothing is implemented yet, so there is no older shape to stay compatible with. The development agent would revisit this only if a client-facing scope string (for example a CLI flag) needs a compact form; that would be a serialization of (a), not a second model.

**Applied in the spec:** R-AUTHZ-013: the repository part is specified with a JSON example. Top-level `include` and `exclude` in a scope element are rejected with 422 `invalid_scope`. A new acceptance criterion covers both. [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-024 still shows the single pair and needs the matching edit on that page.

### Q-AUTHZ-10 · Resource types a token scope can name

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Repository content and system items only | A scope has `repositories` and `system`; nothing else | Smallest structure | Build actions (P1) cannot be narrowed: a token either admits them all through `inherit` or none |
| (b) A closed set of typed parts that mirrors the grant model | `repositories` (MVP), `system` (P1), `builds` (P1); projects only once project roles exist (P2); repository configuration stays a system capability | Every resource type that can be granted can also be narrowed; validated by a fixed JSON schema; matches `resourceType` of policies | One more part per future resource type |
| (c) Open typed grammar as in the catalog | `<type>:<target>[/<sub-resource>]:<actions>` with types such as artifact, project and per-repository configuration | Could express "configure `npm-*` only" | A scope is a ceiling (R-AUTHZ-013), and no grant model stands behind per-repository configuration types (system roles are instance-wide, R-AUTHZ-010), so such items would either yield nothing or have to grant on their own, which Quader forbids; a second grammar beside JSON |

**Choice:** (b) — a scope names exactly the resource types the grant model has, and it is always intersected with the subject's rights.

**Rationale:** The catalog leaves open which resource types a scope can name (repository content only, or also projects and per-repository configuration types) and whether a resource scope is intersected with the subject's own rights (TOK-012). Because a scope only narrows, a scope type is useful only where a grant type exists behind it. (b) follows that rule exactly and leaves no item that silently yields nothing. Per-team configuration rights come from projects (R-AUTHZ-026), not from tokens. Intersection with the subject's rights is not optional in Quader: every right must trace back to a policy, a role or a CI mapping. The development agent would revisit this when project roles arrive in P2 and add a `projects` part for TOK-011 and TOK-013.

**Applied in the spec:** R-AUTHZ-013: new "Resource types" table (`repositories` MVP, `system` P1, `builds` P1), `inherit: true` covers build rights from P1, and a restricted scope without `builds` admits no build action. The "Differences from the catalog" list states that a scope is always intersected with the subject's rights, and that Quader has no group-scoped token and so no group-list syntax (settling the open quoting and alias points of TOK-010). R-AUTHZ-027 refers to the `builds` part. R-AUTH-024 on [identity-and-authentication.md](identity-and-authentication.md) needs the P1 `builds` field.

### Q-AUTHZ-11 · Invalidation path of the grant index across n replicas

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Until 2026-10-28, R-AUTHZ-028 kept the index current through its own `authz_epoch` row, `NOTIFY` in
the writing transaction, a `LISTEN` connection per replica and a 5 s poll. The new constraints
change the frame:
- [architecture.md](architecture.md) Q-ARCH-15 removes `LISTEN/NOTIFY` everywhere, and Q-ARCH-14
  keeps `web` replicas free of session connections, so that PostgreSQL connections do not grow with
  the replica count (INV-12).
- INV-3 forbids that correctness depends on Valkey, and Q-ARCH-16 forbids reading a positive
  authorization result from Valkey.
- The load needs n replicas, which all hold the index.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep the own epoch with `LISTEN/NOTIFY` | As specified before | Delivery on commit | One session connection per `web` replica, which a transaction-mode pooler cannot carry and which grows with the replica count; contradicts Q-ARCH-15 |
| (b) Own epoch row and own poll, Valkey as fast path | `authz_epoch` stays; a second poll loop reads it | Correct from PostgreSQL alone | A second poll, a second ordering rule and a second readiness signal next to R-ARCH-018, for the same guarantee; writers serialize on the row for their whole transaction unless it copies R-ARCH-018's last-statement rule |
| (c) The `authz` change area of R-ARCH-018 | The authorization epoch is the `authz` area's epoch. The index depends on `authz` and `repo_config` and is built from one `REPEATABLE READ` snapshot that carries its epochs. A Valkey message starts a build only after an epoch query confirms it | One poll and one readiness signal for every cache. The area's row lock orders the epochs. No session connection. A lost message costs latency; a forged one costs one indexed query. Repository code needs no knowledge of authorization | Every change makes every replica build the whole index. `Quader-Authz-Epoch` does not cover repository changes, because they live in the second area |
| (d) Share the compiled index or decisions in Valkey | One build per change instead of n | Fewer builds and database reads | Whoever can write to Valkey could grant access (Q-ARCH-16). A loss of Valkey's data would cost correctness or force every replica to refuse, against INV-3 and INV-12 |
| (e) No index: query PostgreSQL per decision | Policies are read for every coordinate | Exact, no propagation window | Queries per request and per virtual member, at a load beyond one replica, on the system of record. The 1 ms target of R-AUTHZ-015 fails, and a short database hiccup fails every decision |

**Choice:** (c) — the grant index follows the `authz` and `repo_config` change areas, is built from one snapshot labelled with its epochs, and treats a Valkey message as a hint that an epoch query must confirm.

**Rationale:**
- (c) reuses the mechanism that R-ARCH-018 already establishes for tokens and the repository
  snapshot: one change log, one poll per replica and one `invalidation` readiness check. (a) breaks
  the connection model the owner's load requires. (b) builds the same guarantee a second time.
- The snapshot build makes the index a self-validating entry in R-ARCH-018's sense. It carries the
  epochs it was built from, so the rule that a fill never re-inserts an invalidated value holds by
  construction: an index with lower epochs is never swapped in. A build that read its tables at
  `READ COMMITTED` could combine a policy's new entries with its old selectors and grant more than
  either state.
- The label holds each area's `changed_at` next to its epoch. A PostgreSQL failover that lost
  commits can be followed by writes that reach the same epoch number again before a replica polls,
  and an epoch number alone would then confirm an index built from the lost history. Comparing
  `changed_at` costs nothing extra, because the same row is read.
- The build and the epoch reads run on the request pool, not on the control connection. A slow
  build can then never delay the poll and the heartbeats that readiness and job ownership depend
  on, which keeps INV-12's rule that load never takes replicas out of the Service.
- An epoch query before a message-triggered build keeps Valkey outside the trust path and caps
  what a forged message costs at one indexed query. That is the property H-49 assumes.
- Depending on two areas costs less than making every repository write also notify `authz`. The
  repository page needs no knowledge of authorization, and every build reads the repositories in
  the same snapshot anyway. The price is that R-AUTHZ-032's header covers permission-side changes
  only.
- The build cost is the visible trade-off. With 100 replicas and a 500 ms build, one change costs
  about 50 CPU seconds across the cluster and 100 snapshot reads, which is small at administrative
  change rates. (d) and (e) would remove it at the price of trust or of database load on every
  request.
- The development agent would revisit this if the summed `quader_authz_index_rebuild_seconds` of
  all replicas exceeds about 1 % of the `web` role's CPU, or if automation changes `repo_config`
  per pipeline run. The index would then apply incremental updates from the change payloads, and
  the full build would remain the fallback after a flush.

**Applied in the spec:**
- R-AUTHZ-028 is rewritten:
  - the area, the consistent snapshot build with its label of epochs and `changed_at`, the request
    pool as its connection, and the rebuild triggers including a reused epoch;
  - the epoch query before a message-triggered build, the coalescing and the monotonic swap;
  - the poll and the rebuilds running on through a drain;
  - the `safety_ttl` rebuild, the rule that Valkey holds nothing of authorization, and the
    completeness test;
  - the data model without `authz_epoch`, the new configuration and new acceptance criteria.
- R-AUTHZ-015: the index is read from memory, never from Valkey. R-AUTHZ-021: writes notify the
  area. R-AUTHZ-031: replay notifies the area and publishes nothing. The security notes and the
  decision table.
- Cross-page:
  - [architecture.md](architecture.md): the `authz` row of R-ARCH-018's area table; the isolation
    exception in R-ARCH-019; Q-ARCH-15's rationale; R-ARCH-018's poll recognising a reused epoch
    for every area, not only `authz`; R-ARCH-024 keeping the poll running until shutdown step 6.
  - [backup-and-restore.md](backup-and-restore.md) R-BAK-021 and R-BAK-022: `authz_epoch` goes.
  - [repositories-and-proxy.md](repositories-and-proxy.md): its writes notify `repo_config`.
  - ADR-057 in [docs/decisions.md](../decisions.md).

### Q-AUTHZ-12 · Seeing one's own permission change under random request distribution

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTHZ-021 returned the new epoch in `Quader-Authz-Epoch` "so a client can wait for propagation".
The client was meant to watch a replica's epoch. Under INV-12 the Service sends each request to a
random replica without session affinity, so the replica that reports an epoch is not the one that
answers the next request (INV-18). A script that grants a right and uses it at once, the UI after a
permission change and Quader's own e2e tests in the `scatter` profile
([architecture.md](architecture.md) R-ARCH-032) would see refusals for up to the propagation bound.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The bound only | Clients wait for the bound of R-AUTHZ-028 or retry | Nothing to build | Clients must sleep for the worst case (2 s without Valkey) or retry blindly. The promise of `Quader-Authz-Epoch` becomes empty |
| (b) Request header `Quader-Authz-Min-Epoch` | A request names the epoch it needs; any replica waits for an index at least that new, or answers `412` when the database never reached it | Opt-in and deterministic. Covers added and removed grants and the member checks of virtual resolution. Costs nothing for requests without it, and its database reads are coalesced | Only clients that send it benefit. It covers the `authz` area, not repository creation |
| (c) Re-check every refusal against the database epoch | A replica confirms a refusal by reading the current epoch, and rebuilds when it is behind | Transparent, package clients included | Covers only added grants that would end in a refusal; not removals, and not the member checks of virtual resolution, which are not refusals. Every refusal gets a database read, and scanners produce refusals at will. Strict read-your-writes needs each refusal to wait for a read that starts after it arrived |
| (d) Decide writes and management operations on PostgreSQL | The index serves reads only | Writes exact | Two evaluators that must agree; several queries per write; reads remain unsynchronized |
| (e) Session affinity for management clients | Route a client to the replica it wrote through | — | Forbidden by INV-12 and R-ARCH-032. A token used over several connections gains nothing |

**Choice:** (b) — a request may carry `Quader-Authz-Min-Epoch`, and every replica honours it.

**Rationale:**
- Under random distribution, the epoch has to travel with the request. (b) is the smallest
  mechanism that does that. It keeps the existing response header meaningful and gives the UI and
  automation exact behavior for added and removed grants alike.
- (c) is attractive because it is transparent. It covers the wrong half, though: a removal that
  has not arrived yet produces an allow, which no refusal re-check sees. And it turns refusals into
  database reads.
- Honouring the header only for callers with a credential keeps anonymous callers from probing the
  epoch. Answering `412` at once for an epoch the database never reached, and reading at most every
  50 ms per replica, keeps forged values cheap.
- Package clients do not need it in practice. A person publishes seconds after a grant change, and
  the bound is 1 s while Valkey is available.
- The development agent would revisit this in two cases. If automation reports refusals right
  after its own grants without using the header, (c) would be added for writes only. If repository
  creation followed by immediate use through a pattern grant becomes common, the `repo_config`
  epoch would join the same header.

**Applied in the spec:**
- New R-AUTHZ-032 (MVP).
- R-AUTHZ-021: the epoch header and an acceptance criterion with the request header.
- R-AUTHZ-016: the `412` row. R-AUTHZ-015: the acceptance criterion of the trace.
- R-AUTHZ-032: the header is read only after authentication succeeded; a client drops an epoch
  that answered `412`; a `412` is a hint, because a reused epoch can hide a lost change.
- The decision table.
- Cross-page: [api-and-ui.md](api-and-ui.md) (the two headers, the codes `invalid_header`,
  `authz_epoch_unknown` and `authz_stale`, the UI sending the header after its own permission
  changes and dropping an epoch that answered `412`);
  [operations-and-observability.md](operations-and-observability.md) (the metric
  `quader_authz_min_epoch_total`).

### Q-AUTHZ-13 · A replica whose grant index cannot be confirmed current

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Until 2026-10-28 a replica that had not confirmed the current epoch for 30 s answered `503` to every
request that needed authorization and reported not ready. The revised frame sets four rules:
- Readiness depends on PostgreSQL only, through the `database` and `invalidation` checks
  ([architecture.md](architecture.md) R-ARCH-018).
- No check may undercut the PostgreSQL readiness window of about 15 s
  ([ha-and-helm.md](ha-and-helm.md) R-HA-008). That page names authorization as a path that fails
  closed sooner by reading the change-log freshness itself.
- Requests ride out a PostgreSQL failover in their retry loop for up to `database.retry.max_elapsed`
  (30 s, R-HA-009).
- Valkey never makes a replica unready (INV-12).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) As before | 30 s; `503` at once; an own readiness gate | Known | The own gate duplicates `invalidation`. A removed grant can stay usable for 30 s on a replica cut off from the change log |
| (b) 10 s, `503` at once, no own gate | The same refusal with a shorter bound | A 10 s bound; simple | During a failover, new requests get `503` at once from 10 s on, while requests already inside their database retry loop ride it out. Clients with tightly spaced retries, such as NuGet's six tries one second apart, fail |
| (c) 10 s, wait like a database wait, no own gate | A request that finds the index staler than the bound waits for a confirmation within its deadline and `database.retry.max_elapsed`, then is decided or answered `503` | The security bound of (b). During a failover, requests behave as they do towards the database, which every request needs right after authorization anyway | Requests on a stale replica hold memory and a client connection, but no database connection, for up to the retry budget. A build failure on one replica makes its requests wait before they fail |
| (d) No bound of its own | Rely on readiness | Nothing to build | A replica leaving the Service still decides the requests already routed to it, and those an edge sends during endpoint propagation, on grants of any age. When every replica is stale, nothing stops decisions |

**Choice:** (c) — no decision is made on an index unconfirmed for longer than `authz.cache.max_staleness` (10 s); a request that meets such an index waits as it would for the database, then is decided or answered `503` `authz_stale`; authorization adds no readiness check.

**Rationale:**
- The security property is that no decision rests on an index older than the bound. (b) and (c)
  share it. (c) adds that a failover looks the same to a client whether the index or the next query
  notices it first, which matters with a load that keeps many requests in flight during every
  failover.
- 10 s is ten poll intervals, so a slow poll never stops decisions. It lies below the readiness
  window, as R-HA-008 expects of authorization. It cuts the worst window for a removed grant from
  about 30 s to about 10.5 s.
- An own readiness check would add nothing for PostgreSQL outages, which `database` and
  `invalidation` already cover, and at 10 s it would undercut R-HA-008's window. Valkey affects
  neither the bound nor readiness.
- Readiness does not see one case: a build that fails on one replica while its poll works. It shows
  in `quader_authz_index_staleness_seconds` and in `authz_stale` answers. A build that fails
  deterministically stalls every rollout, because start-up requires a successful build
  (R-AUTHZ-028).
- The development agent would revisit this if such replica-local build failures occur in practice.
  A gating check that fires only while the poll is fresh would then be added; it cannot undercut
  the PostgreSQL window.

**Applied in the spec:**
- R-AUTHZ-028: the bullets on confirmation and staleness, the bound and the stale index;
  `authz.cache.max_staleness` 10 s with a start-up floor; `poll_interval` removed; acceptance
  criteria for a blocked poll and a PostgreSQL outage.
- R-AUTHZ-015: `index.ForRequest` in the pseudo-code, one index per request. R-AUTHZ-016: `503` `authz_stale` with
  `Retry-After`. The security note on removed grants and the decision table.
- Cross-page: [ha-and-helm.md](ha-and-helm.md) R-HA-007 (the row "PostgreSQL unavailable beyond
  the retry budget"); ADR-057 in [docs/decisions.md](../decisions.md).

### Q-AUTHZ-14 · Policy tables in M1 without the project column

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The sketch in R-AUTHZ-028 gives `authz_policy` a column `project_id` that references `project`, a P1
table (R-AUTHZ-026). M1 has no projects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Create `project` and `project_admin` in M1 | The sketch as written | One migration | Two tables without a requirement or an API in M1, and a backup class and tests for them |
| (b) Leave the column out until the projects arrive (chosen) | `authz_policy` has no `project_id` in M1; the project work adds the column with `ADD COLUMN ... REFERENCES project (id)` in its own expand step | M1 holds only what it uses | One more migration in the P1 work |

**Choice:** (b). `resource_type` allows `'repository'` and `'build'`, and `authz_policy_pattern.dimension`
allows `'package'`, `'path'` and `'build'` from the start, because an expand step cannot widen a `CHECK`
(it would need `DROP CONSTRAINT`). `authz_policy_pattern.pattern` is limited to 2000 octets next to the
1024 characters of the sketch, so a pattern of multi-byte characters fails with a `CHECK` violation
instead of exceeding the size limit of a btree entry. `authz_policy_selector` rejects a format filter on a
key selector, as R-AUTHZ-004 allows the filter on patterns and classes only.

**Applied in the spec:** R-AUTHZ-028 data model (a note under the sketch).

### Q-AUTHZ-15 · Where the grant index reads the repositories from

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTHZ-028 builds the index from policies, role bindings and repositories in one `REPEATABLE READ` snapshot
that carries the epochs of `authz` and `repo_config`. The repository area also offers `repository.Reader`, which
answers from its own in-memory snapshot of `repo_config`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `repository.Reader` | The build lists the repositories through the contract interface | No SQL on the repository table in authz; one decoding of the document | The reader's snapshot is a different moment than the build's snapshot, so an index could combine a policy with selectors expanded over another repository list; the label would not describe the content |
| (b) Rows in the build snapshot | The build selects `id, key, class, format, config` of active repositories in its own transaction and reads the five settings it needs (`requireAuthentication`, `hideExistence`, `virtual.members`, `virtual.deployTarget`, `remote.cacheFillAction`) from `config` | The index is the state of one moment, as the acceptance criteria require ("grants exactly what a database snapshot at its epochs grants"); no dependency on another replica-local cache being current | authz reads five members of the repository document and must follow it if their place moves |

**Choice:** (b). Validation of a policy (key selectors, `unknown_repository`, the listing behind `selector_matches_nothing`) uses `repository.Reader`, because a write is validated against the current repository list and checks nothing that a snapshot must agree with.

**Rationale:** The consistency of the build is a stated property of R-AUTHZ-028; a reader that is current to a different epoch breaks it. The five settings are decoded by one function (`parseRepoConfig` in `internal/authz/index.go`), and an unreadable document is treated as `requireAuthentication: true`, so a malformed row only removes rights. The development agent would revisit this if the repository area publishes a typed snapshot with an epoch, which the build could then take instead of the rows.

**Applied in the spec:** none (the requirement already says the repositories are read in the build's transaction). Developer page: [authorization.md](../developer/authorization.md).

### Q-AUTHZ-16 · The dev-profile bridge `system.bootstrap_anonymous_read` in the new engine

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

M0 ships `system.bootstrap_anonymous_read` (default `false`, refused with an `https` base URL) as the explicit switch that lets the dev profile and its load test read the replica registry before any identity exists. The permission it opens was `system.read`, now the capability `settings:read`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An anonymous grant in the index | The engine treats the switch as a compiled grant of `settings:read` to `anonymous` | One decision point for everything | The engine would need the endpoint of the request in `Require`, which the domain package does not see, and a grant that appears in no policy and no audit trail |
| (b) A check in front of the engine | The composition root's `Access` answers `settings:read` for an anonymous caller on the default endpoint while that endpoint admits anonymous requests (R-EP-010), and asks the engine for everything else | The M0 semantics are kept as they were, including the endpoint condition; nothing in the engine or the index depends on a development switch; removing the bridge is deleting one type | A second place that can answer "allowed" |
| (c) Remove the switch | Identity makes it unnecessary | No bridge | The dev profile and the E0.13 load read the registry anonymously today; removing it belongs to the identity merge |

**Choice:** (b), in `internal/app/access.go` (`bridgeAccess`). It opens exactly `settings:read`, for anonymous callers, on the default endpoint, only while `system.bootstrap_anonymous_read` is true; it never opens a repository action, and every other permission and every authenticated caller go to the engine. The configuration check that refuses the switch with an `https` base URL stays.

**Rationale:** The bridge exists to make a development profile work and must not become a path inside the production engine. The condition that matters (the endpoint) is edge knowledge. The development agent would revisit this when the dev profile can sign in, at which point the switch and `bridgeAccess` are removed together.

**Applied in the spec:** none at first; Q-AUTHZ-71 narrowed the bridge to the system information and the replica list.
**Superseded on 2026-11-28 by (c):** the dev profile and its load test read the registry with the administrator's token, so the switch,
its configuration check and `bridgeAccess` are removed; the anonymous read of the installation facts (H-63 of
[roles-and-trust-boundaries.md](../security/roles-and-trust-boundaries.md#installation-facts-need-settingsread)) is closed.

### Q-AUTHZ-17 · How `Quader-Authz-Min-Epoch` reaches the engine

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

`Subject.MinEpoch` exists in the contract, but nothing built it: `v1.SubjectFrom` converts a `caller.Principal`, which had no such field, and the files and format handlers call `SubjectFrom(PrincipalFrom(ctx))` without the request.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A field of `caller.Principal` | The composition root's authentication wrapper reads the header after authentication succeeded and stores the parsed value; `SubjectFrom` copies it | Every caller of `SubjectFrom` gets the header for free; "authenticated first, header second" is the order of the wrapper; an anonymous principal never carries it | A contract type gains a field |
| (b) A context value | A middleware stores the raw header | No contract change | A second implicit input, parsed in a place the chain does not own |
| (c) Each handler reads the header | | Local | Every handler must remember; the 400 for a malformed value is repeated |

**Choice:** (a). `app.withMinEpoch` wraps the authentication stage: a failed authentication answers its 401 first, an anonymous principal is returned untouched, and an authenticated one gets `MinEpoch` from `authz.ParseMinEpoch` (a malformed value answers 400 `invalid_header`).

**Rationale:** R-AUTHZ-032 puts the header behind authentication; the wrapper is the smallest place that is. The development agent would revisit this if more per-request authorization hints appear, which would then travel together in one struct.

**Applied in the spec:** none. Contract change recorded in [m1-contracts.md](../developer/m1-contracts.md).

### Q-AUTHZ-18 · Event names of the decision audit

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTHZ-029 names one event, `authz.decision`, with three deliveries: transactional for an allowed write, asynchronous for a refusal and for reads. The event registry fixes the delivery per event type (R-OPS-014), and the contract of the milestone already names `authz.denied`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One type | `authz.decision` with a delivery chosen per record | One name, as in the requirement | The registry cannot express it; one type would have to be transactional or asynchronous for all |
| (b) One type per delivery | `authz.denied` (asynchronous: refused reads, writes and management operations), `authz.read.allowed` (asynchronous, only with `authz.audit.reads: all`), `authz.write.allowed` (transactional, recorded by the writer in the transaction of the change) | Fits the registry; the names say what happened; `authz.denied` is the contract's name | Three names for one fact in the requirement text |

**Choice:** (b). The fields of R-AUTHZ-029 are carried as `details` (reason, status, actions, repository, class, format, package, path, credential kind, endpoint, replica, epoch, sources); the actor is the event's actor. `authz.policy.created` is transactional; `authz.policy.updated`, `authz.policy.deleted` and `authz.role.unbound` are transactional and flagged `journal: revocation` with the entry required, as are `authz.settings.changed` (written by the repository update, R-AUTHZ-031) and the entries of R-AUTHZ-031; `authz.role.bound` is transactional without the flag. The ownership events wait for package ownership.

**Rationale:** the registry is the contract with audit export and webhooks (R-OPS-014). The development agent would revisit this if subscribers want one decision stream, which a view over the three types gives without a rename.

**Applied in the spec:** none; the names are in [events_authz.go](../../internal/audit/events_authz.go).

### Q-AUTHZ-19 · Where the denial deduplication lives

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-OPS-015 deduplicates `authz.denied` per replica, principal, action, repository and path within `audit.denial_dedup_window`, and writes a summary with the exact count when the window closes.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) In the recorder | The audit area collapses events of a type by a key it derives | One mechanism for `token.rejected` as well | The recorder would parse authz details to build a key |
| (b) In the producer | `internal/authz` keeps the open keys in memory, writes the first occurrence at once and one summary per window with `details.count`, and writes the open summaries when it stops | The key is known where the event is made; the audit area stays generic | A second implementation next to a recorder that may deduplicate, and `Event` has no ID, so a summary cannot carry `repeat_of` |

**Choice:** (b), at most 10,000 open keys per replica (past that a refusal is written without being collapsed). The window is `audit.denial_dedup_window`; zero turns it off. An anonymous refusal is keyed by repository and path, because the client address is not part of the subject.

**Rationale:** Nothing in the audit contract says the recorder deduplicates, and R-AUTHZ-029 puts the obligation on authorization. The development agent would revisit this when the audit area exposes a deduplicating recorder: the producer then passes the key and deletes its own state. The two gaps that followed were H-101 (closed by Q-OPS-49) and the missing `repeat_of`. **Superseded by [Q-AUTHZ-24](#q-authz-24--the-denial-deduplication-lives-in-the-audit-writer-only):** the audit writer deduplicates alone, and both gaps are closed.

**Applied in the spec:** none.

### Q-AUTHZ-20 · Details of the pattern syntax that R-AUTHZ-005 leaves open

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Question | Options | Choice |
|---|---|---|
| Does `releases/**` match `releases` itself? | (a) yes, `**` is zero or more segments; (b) no, at least one | (a), as in common glob libraries; a file named `releases` is rare, and a stricter rule would make `a/**/c` fail to match `a/c` |
| May `**` be part of a path segment (`a**b/c`)? | (a) as a run of characters; (b) invalid | (b): R-AUTHZ-005 says "as a whole segment", and a pattern that reads like a name glob but behaves differently is the kind of surprise a grant must not have; `422 invalid_pattern` names it. In package-name patterns `**` is allowed anywhere |
| Does a package-name `*` cross a slash? | (a) yes; (b) no | (b), per the table of R-AUTHZ-005 (`@acme/*` must not match `@acme/a/b`; `*` matches one unscoped name) |
| Case folding | (a) all formats; (b) NuGet only | (b): the pattern and the name are lower-cased for repositories of the format `nuget`, decided per repository at the build |

**Choice:** `**` is zero or more whole segments (so `releases/**` matches `releases`), `**` inside a segment is `422 invalid_pattern`, a package-name `*` does not cross a slash, and only the repositories of the format `nuget` fold case.

**Rationale:** each choice is the narrower reading where the text is silent, because a grant that matches too much cannot be seen from the policy. The development agent would revisit the first row if a format page defines paths where a directory and a file share a name.

**Applied in the spec:** none.

### Q-AUTHZ-21 · What a virtual repository does with `manage` and with a refused gate on a write

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTHZ-009 sends writes through a virtual repository to its deploy target and lets a policy give `manage` on a virtual repository (to invalidate its merged-metadata cache). R-AUTHZ-016 answers a refused write with 403 and a refused read with 404.

| Question | Options | Choice |
|---|---|---|
| Is a `manage` request on a virtual repository a write "through" it? | (a) yes, decided on the deploy target; (b) no, decided on the virtual repository | (b): a request is rerouted to the deploy target only when it asks for an action other than `read` and `manage` |
| What does a write answer when the caller lacks the gate? | (a) 404 as for a refused read; (b) 403 | (b): the acceptance criterion of R-AUTHZ-009 ("without `read` on `npm-all`, the same command gets 403") and the rule that a refused write is 403 whether or not the target exists |

**Choice:** a `manage` request on a virtual repository is decided on the virtual repository itself, and a write refused at the gate answers `403`.

**Rationale:** both follow the text where it is explicit and keep the answer independent of what exists. The development agent would revisit the first row if a format defines a `manage` operation that acts on content.

**Applied in the spec:** none.

### Q-AUTHZ-22 · The permission names of the management API

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

M0 declared `{permission: system.read}`. R-AUTHZ-010 says that pages calling it `system.read` mean the capability `settings:read`, and the action and role forms of R-API-008 need a place in `Require`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep the alias | `Require` accepts `system.read` for `settings:read` | The document needs no change | Two names for one capability; an undeclared alias is how a typo becomes a permission |
| (b) Migrate and remove the alias | `api/openapi.yaml` names the capability; `parseRequirement` refuses a `permission` that is not a capability of R-AUTHZ-010 | One name; a typo stops start-up (`LoadDocument`) | One edit of the document and of the tests that named the old string |

**Choice:** (b). The role form `{role: admin}` is checked by `Require` as `"role:admin"`: the subject holds the role (or is the local administrator) and its credential exercises roles (a session, or a token with `admin: true`). The action form `{action: deploy, repository: query.repository, path: query.path}` is decided by `ActionAccess.RequireAction`, whose sources are `query.<name>` and `path.<name>`; a source the request lacks names no repository and is refused. `authz.LegacySystemRead` is removed.

**Rationale:** (b) makes the declaration language closed in both directions: every name that can be written is enforceable, every enforced form can be written. The development agent would revisit the source language when the first operation needs the request body (the target repository of a copy), which the spec leaves to the handler.

**Applied in the spec:** none; [m1-contracts.md](../developer/m1-contracts.md) no longer announces the alias.

### Q-AUTHZ-23 · `authz.hide_existence` in M1

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTHZ-017 is P1, but the 404 row of R-AUTHZ-016, the repository members `hideExistence` and the configuration key `authz.hide_existence` are one switch with the answer the milestone already builds.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Leave the switch for P1 | 404 always | Less to test | The hook for the troubleshooting mode would have to be added across `Decide` later |
| (b) Implement the switch in the refusal | `authz.hide_existence` (default `true`) and the repository's `hideExistence` choose between the 404 and a 403 for a refused read of an existing repository; the endpoint exposure 404 and the anonymous 401 are not affected; a repository the index does not know is always 404 | The rule of R-AUTHZ-017 in one place (`Engine.refusal`); cheap | A switch that weakens the model exists in the build before its P1 test plan |

**Choice:** (b). The decision only chooses the status; whether the resource exists is known to the caller, which answers 404 for a missing one even with hiding off. Deployments keep the default.

**Rationale:** the decision point is where the status is made. The development agent would revisit this if the walkthrough prefers the switch to appear with P1.

**Applied in the spec:** none.

### Q-AUTHZ-24 · The denial deduplication lives in the audit writer only

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Q-AUTHZ-19 put the deduplication of `authz.denied` in the producer and said it would be revisited when the audit area deduplicates in its recorder. It does (R-OPS-015, `internal/audit/dedup.go`), so two stages ran on the same events. Checked with the code, the second stage corrupted the first: the producer sent no `repository`, `path` or `details.required_action`, so the writer's key reduced to the actor and collapsed every refusal of one principal into one; and the producer's own summary (count n, no `repeat_of`) arrived inside the writer's window and was counted as one repeat, so the stored summary said 1 instead of n.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep both stages | The producer collapses, the writer collapses again | No change | The stored count is wrong and different refusals share a key, as found |
| (b) The writer alone | The producer sends every refusal and fills the columns and the detail the writer keys on; the producer's deduplication state and its flush at shutdown go | One mechanism for `authz.denied` and `token.rejected`; the summary carries the first event's ID as `repeat_of` (Q-AUTHZ-19 could not); an anonymous refusal is keyed by the client address, which the request source gives it (Q-OPS-49) | Every refusal crosses the recorder call, which is cheap and never blocks |
| (c) The producer alone | Switch the writer's rule for `authz.denied` off | Key known where the event is made | A second implementation next to a recorder that deduplicates; no `repeat_of` |

**Choice:** (b). An `authz.denied` event carries `Repository`, `Path` (the path, else the package name), the outcome `denied` (it was `failure`, which `outcome=denied` could not find, Q-OPS-40) and `details.required_action` (the actions joined by a comma, or the capability for a management operation). The count of a summary is exact: the first event has `count` 1 and `repeat_of` unset, the summary has the repeats and the first event's ID. The integration test `TestR_OPS_017_DenialSummariesStayCorrect` shows it over a window.

**Rationale:** one deduplication per type means one place where the sum of the counts can be wrong. The development agent would revisit this if a producer other than authorization needs a key the writer cannot derive from the event's columns and details.

**Applied in the spec:** Q-AUTHZ-19 is superseded by this block; R-AUTHZ-029 already requires the key replica and client address, which now holds; H-101 is closed in [security/permissions.md](../security/permissions.md).

### Q-AUTHZ-25 · One pattern compiler

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTHZ-005 and R-REPO-005 specify one syntax. Wave 1 built it twice: `repository.CompilePattern` (a segment matcher) and, in `internal/authz`, a translation to regular expressions.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Two compilers | Each package keeps its own | No change | Two implementations of one syntax drift; a pattern valid in a repository's include list could be invalid in a policy |
| (b) `repository.CompilePattern` | `internal/authz` compiles and matches with it; it keeps the limits of R-AUTHZ-005 (1,024 characters, 256 patterns), the case folding of NuGet names and the include and exclude semantics of a resource set | One syntax; the 284 cases of E1.3 and the pattern table pass unchanged; the matcher has no regular expression, so no pattern can make it slow | `authz` imports one more function of `repository`, which it imports already |

**Choice:** (b).

**Rationale:** Q-STOR-9 decided that permissions and retention share one syntax; this makes the code say so. The development agent would revisit this if a format defines a pattern subject the repository package cannot express.

**Applied in the spec:** none.

### Q-AUTHZ-26 · A policy also accepts a merge patch

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTHZ-021 offers `PUT` only, and R-API-013 says a policy is changed by `PUT` of the whole document. The policy editor changes one member at a time (the description, one entry), and the convention suite of E1.6 (`apitest.RunContract`) tests merge patch on every collection.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `PUT` only | As written | No change | The editor and scripts send the whole document to change one member, and the suite's merge-patch tests do not apply |
| (b) `PUT` and `PATCH` | `PATCH` takes `application/merge-patch+json`, is applied to the current representation and written like a `PUT` conditional on the version it was computed from | The same rules, validation, epoch and audit event; no second code path in the service | One more operation |

**Choice:** (b). `PATCH` needs `If-Match` (428 without it); `If-Match: *` is accepted but the write is still conditional on the version the patch was computed from, because merging over a change the client never saw would be the lost update that `If-Match` exists to prevent.

**Rationale:** R-API-013 itself says a resource that offers `PATCH` takes a merge patch; the sentence about policies was written before the editor's needs were known. The development agent would revisit this if clients start to rely on `PATCH` for arrays, which merge patch cannot edit member by member.

**Applied in the spec:** R-AUTHZ-021: the `PATCH` row and the concurrency bullet; R-API-013: the sentence on policies.

### Q-AUTHZ-27 · The effective-permissions views and the explainer are not in M1

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The beta plan lists "Permission policy editor with 'why can X do Y' explainer" under phase 2. The roadmap's M1 scope names R-AUTHZ-021 to R-AUTHZ-023 and not R-AUTHZ-024 (`GET /api/v1/authz/effective`, `POST /api/v1/authz/explain`, P1); E1.7 lists the policy editor and no explainer; R-UI-028 is P1.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Not built in M1 | The two operations arrive with R-AUTHZ-024 | The M1 scope as written; the trace of R-AUTHZ-024 includes ownership and CI template steps that do not exist yet | The editor has no "why" |
| (b) A reduced explain | `POST /authz/explain` for a user, group or service account on a coordinate, from `Decision.Reason` and `Decision.Sources` | A visible "why" earlier | A second shape of an answer that R-AUTHZ-024 will replace; a trace without the steps its acceptance criteria name |

**Choice:** (a). The policy editor of M1 gets its preview from `POST /authz/validate-policy` (errors, warnings and the repositories the selectors cover) and the caller's own view from `POST /authz/check`; the engine already returns the reason code and the granting policies of a decision, which is what the explainer will render. The sentence in the beta plan needs the owner's decision at the walkthrough: either the explainer moves to M1 (a contained addition on `Engine`, no schema change) or the plan line is split.

**Rationale:** building to a P1 requirement with a partial trace would be rewritten when ownership and CI templates arrive. The development agent would revisit this at the walkthrough.

**Applied in the spec:** none. The effective read of R-AUTHZ-024 was built for #113 on 2026-12-06 (Q-AUTHZ-361); the explainer
stays not built.
**Applied in the spec:** none. The effective read of R-AUTHZ-024 was built for #113 on 2026-12-06 (Q-AUTHZ-361), the explainer on
the same day for its screens (Q-AUTHZ-400, Q-AUTHZ-401); this entry stands for the record.

### Q-AUTHZ-28 · The shapes the requirements leave open

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Question | Choice |
|---|---|
| The code of 409 for a policy name that exists | `already_exists`, the code of every create (R-API-004); Wave 1 answered `conflict` |
| `project` in a policy and as a list filter | `null` and absent in M1; present since the projects of R-AUTHZ-026 (Q-AUTHZ-174 to Q-AUTHZ-185) |
| What `POST /authz/validate-policy` answers for a policy with problems | `200` with `valid: false`, `errors` (pointer, code, detail), `warnings` and `covers`; the editor shows the list. Malformed JSON is `400`. `create` answers `422` for the same problems |
| The shape of `GET /roles` | The five fixed roles with their capabilities in the list envelope; `nextCursor` is always `null` and no `limit` or `cursor` is accepted |
| The body of `PUT /role-bindings/{role}/{principalRef}` | None. The answer is the binding (`role`, `principal`, `grantedAt`, `grantedBy`); `201` new, `200` existing |
| How the lists are paged | Policies by name and project and bindings by role and principal, in memory over a read of PostgreSQL per call; the cursor holds the sort key of the last item. A page assembles the warnings of its policies only. The cost grows with the number of policies (a few hundred are expected); a keyset query joins the list if an installation outgrows it |
| `GET /authz/me` | `roles`, `capabilities`, `principals`, `scope` (`null` for a credential without a ceiling, else `inherit`, `admin`, `system`, `grants`), `projects` (the projects the caller administers, `[]` otherwise; Q-AUTHZ-181) and `epoch`; the members the shell reads (`capabilities`, `principals`) keep their names |
| `POST /authz/check` | At most 100 checks (`422 validation_failed` beyond), an unknown action `422 not_one_of`, no credential `401`; the answer carries the epoch of the index that decided all of them |
| Which operations carry `Quader-Authz-Epoch` | Policy create, replace, patch and delete, role bind and unbind (an existing binding answers the current epoch). A replay of an idempotent create answers the epoch of the first answer |

**Choice:** the shapes the table lists, each the representation the requirement shows: `already_exists` for a policy name that exists, `200` with `valid: false` from the validation, the fixed roles in one page, a binding without a body, lists paged in memory, at most 100 checks, and the epoch header on every write of a policy or a binding.

**Rationale:** each is the reading that keeps the answer identical on every replica and the representation the one the requirement shows. The development agent would revisit the paging of the policy list when a policy count above a thousand is seen.

**Applied in the spec:** none.

### Q-AUTHZ-69 · What `identities:write` may change on a principal that holds a system role

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Every role binding is `roles:write`, but a membership is a binding in effect: a `security-admin`, or a token scoped to
`identities:write`, could add a principal to a group bound to `admin`, add a pending identity link to an administrator and
claim it at the next login, or rename an administrator group so the identity provider's group sync fills it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) R-AUTHZ-011 as written | Groups bound to a role: membership and delete; users and service accounts bound directly to `admin` or `security-admin` | Narrow | Leaves the identity link of a user who is administrator through a group, the rename of a group, and every holder of the other roles open |
| (b) Every change of a role holder needs `roles:write` (chosen) | A group that carries any role (membership from either side, name, description, auto-join, delete); a user or service account that holds any role directly or through a group (profile, identity links, disable, enable, delete) | One rule a reviewer can check: who holds a role is changed only by who may bind roles | A `security-admin` cannot correct the e-mail address of an administrator |

**Choice:** (b). The check runs in the transaction of the change and asks the decision point for `roles:write` only when the
principal it changes holds a role (or, for the external status a group gives, a user concerned does,
[Q-AUTHZ-1180](#q-authz-1180--a-role-holder-becomes-external-or-internal-through-a-group-only-by-roleswrite)), so the refusal (403 naming `roles:write`) and its `authz.denied` event appear only where
they apply. Ending sessions and revoking tokens stay outside it: `tokens:revoke` covers every principal (R-AUTHZ-010), and
both only take access away. The admin command runs with full rights.

**Rationale:** taking over the holder of any role reaches a capability the actor lacks (`repository-admin` holds
`repositories:write-config`, which `security-admin` does not). The development agent would revisit the scope when owners of
service accounts (P1) arrive. The SCIM connector is outside the check by the owner's decision
([Q-AUTHZ-380](#q-authz-380--the-identity-provider-reaches-every-user-but-the-local-administrator-through-scim)): it reaches every
user and every group of origin `scim`, role holders included. The local administrator holds its role by its kind, so the guard asks
for that too ([Q-AUTHZ-465](#q-authz-465--the-role-holder-guard-counts-the-local-administrator)).

**Applied in the spec:** R-AUTHZ-011 (the escalation guards); [identity-and-authentication.md](identity-and-authentication.md)
R-AUTH-039 (the SCIM caller has no `RoleHolders` check).

### Q-AUTHZ-70 · What `last_admin` counts and which changes it guards

Status: **Superseded on 2026-12-06 by the owner's [Q-AUTHZ-360](#q-authz-360--an-installation-may-run-without-an-administrator-and-a-project-without-an-owner)**: no change is refused
because it leaves no administrator, and the guard, its lock and the code `last_admin` are gone. Decided by the development agent —
selected from the options below; it stood until the owner objected.

The guard counted `admin` bindings and ran in the unbind only. Deleting or disabling the last administrator, deleting its
group or removing it from the group bypassed it; a binding on an empty group counted as an administrator; two unbinds on
different replicas each saw one binding left and both committed.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Bindings, the unbind only | As before | Simple | The bypasses above |
| (b) Active holders, every change that can end the role (chosen) | Active users and service accounts that hold `admin` directly or through a group; the unbind, disable and delete of a user or service account, the delete of a group and the removal of a member take a lock on the `admin` binding rows first and count afterwards in a statement of their own | The guard means what it says: someone can still act as administrator | A change that touches an administrator waits for another such change |
| (c) Also refuse the identity provider's group sync | The login that drops the last administrator group membership is refused | Complete | The identity provider is authoritative for its groups; refusing a login does not keep the person in charge |

**Choice:** (b). The sync of R-AUTH-008 stays outside; R-HA-054 reports an installation without an administrator.

**Rationale:** the local administrator is the recovery path, and the guard keeps an installation from losing its
last administrator while that path is closed. The development agent would revisit (c) if the owner wants the sync to keep a
last membership.

**Applied in the spec:** R-AUTHZ-022.

### Q-AUTHZ-71 · The bootstrap bridge opens two operations, not a capability

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Q-AUTHZ-16 kept the dev-profile bridge `system.bootstrap_anonymous_read` as "exactly `settings:read`". Since M1 that
capability also covers the scheduled tasks, the encryption status and the authentication settings, while the decision on the
switch in [api-and-ui.md](api-and-ui.md) and H-63 name only the system information and the replica list.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The capability | As Q-AUTHZ-16 | No path knowledge in the bridge | The switch opens whatever `settings:read` comes to cover |
| (b) The two operations (chosen) | `GET /api/v1/system/info` and `GET /api/v1/system/replicas`; the composition root's endpoint stage hands the request path to the bridge | What the switch was introduced for, and no more | The bridge knows two paths |

**Choice:** (b), in `internal/app/access.go`.

**Rationale:** a development switch must not widen with the API. The development agent would revisit this when the switch is
removed (Q-AUTHZ-16).

**Applied in the spec:** Q-AUTHZ-16 (a note on its choice). Lapsed on 2026-11-28 with the switch (Q-AUTHZ-16).

### Q-AUTHZ-152 · The time of the repository lookup before the decision is not promised

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTHZ-016 asks that authorization run before the existence lookup so that the time does not depend on existence; R-ARCH-011 step 2
(Q-ARCH-40) looks the repository up first, because a repository created through another replica is unknown to its grant index until
the change-log poll. A key the replica has not seen costs one PostgreSQL query (and, when the row exists, a wait for the index); a
key it holds, hidden or not, costs a map lookup.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Lookup only for callers who could be allowed | Skip it when the subject holds no grant anywhere | No cost for a stranger | The creator on another replica is such a caller until the poll: R-API-052 is broken for exactly the caller it is for |
| (b) The same cost for every key | A query for every request | No difference | A database round trip per request; the negative cache (`cache.unknown_repo_keys`) is the point of the design |
| (c) Pad the answer | A delay for the cheap path | Narrows the gap | Not constant time, and a delay per request |
| (d) Promise the bytes, record the time (chosen) | R-AUTHZ-016 amended; H-155 names the residual | Honest, and R-API-052 stays | A caller who measures the first answer for a fresh key can tell that the key is unknown to the replica |

**Choice:** (d). The difference exists for the first request for a key per `cache.unknown_repo_keys` lifetime (60 s) and replica;
status, headers and body are identical in every case, which the hidden-existence test checks byte for byte.

**Rationale:** (a) and (c) trade the guarantee the lookup exists for against a timing difference of a few milliseconds that
network jitter hides; (b) removes the cache. The development agent would revisit it if probing for repository names is seen, then with
(c) on the first request for an unknown key.

**Applied in the spec:** R-AUTHZ-016, the hiding rule.

### Q-AUTHZ-132 · Identity and repository writes that change grant-index inputs call an authz-owned hook

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTHZ-028 requires every write to an input of the grant index to move the authz epoch. Deleting or renaming a principal, and
deleting a repository, change the index (rows go with the foreign keys; policy representations show names) without that.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The identity and repository areas notify `authz` themselves | They know the tables | No hook | Two more owners of the area's payload and of the policy versions |
| (b) An authz-owned hook called in their transactions (chosen) | `authz.PrincipalHook` (`principal.AuthzHook`) before the delete and after a rename; `authz.PolicyHook` (`repository.Hooks`) before a repository row is removed. Each raises the version of every policy it changes and notifies the area | One owner; the ETag of a policy changes when its representation does | A hook interface in `internal/auth/principal` |

**Choice:** (b). A principal that no policy entry and no role binding names moves nothing.

**Rationale:** the policy version is the ETag of the representation (R-AUTHZ-021). The development agent would revisit this if
projects (R-AUTHZ-026) add more tables that name principals.

**Applied in the spec:** R-AUTHZ-028's completeness test covers identity and repository writes (`TestR_AUTHZ_028_IdentityAndRepositoryWritesAdvanceTheEpoch`).

### Q-AUTHZ-133 · The decision point looks an unknown repository up itself

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

A repository created through another replica is not in the grant index of this one until the change log delivered it
(R-API-052). The lookup and catch-up existed twice (files service, repository API) and was missing from the shared action step.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each caller looks up | As before | No new dependency | Missing for getItem, deleteItem, listChildren, getItemStats |
| (b) `authz.Engine` holds the `repository.Reader` (chosen) | `Decide` and `Begin(ctx, sub, keys...)` call `Know` for a key the index lacks: the snapshot lookup, then the catch-up to the database's epochs; the result is not used, so authorization stays before existence | One place; both copies are gone | The engine depends on the reader |

**Choice:** (b).

**Rationale:** a decision that must see the repository should not depend on the caller remembering. The development agent would
revisit this when the engine and the reader share a request-scoped handle (architecture review item 5). That condition is met by
Q-AUTHZ-159: the request's holder begins with the keys and learns later ones through `Know`.

**Applied in the spec:** none (R-ARCH-011 step 2 and R-API-052 are met by it).

### Q-AUTHZ-134 · A change message starts a build of its own, a capability probe records nothing, the anonymous switch is read once

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by [Q-AUTHZ-263](#q-authz-263--visibility-levels-replace-the-anonymous-switch-the-principal-authenticated-and-requireauthentication)**: the anonymous switch of (3) is gone; a request without a credential is decided on the levels of the index it began on.

Three smaller decisions of the decision point. (1) The hint of a change message (this replica's own commit included) requested a
`poll` build, which is skipped when the index equals the applied state; the poll applies a replica's own write only later, so the
writer kept the old grants. (2) The rate-limit exemption of administrators and the handlers that choose between two answers called
`Require`, which records `authz.denied` for a caller who was not refused anything. (3) The anonymous switch was read per coordinate
with `context.Background()` and an error became 401.

**Choice:** (1) the hint requests a `message` build that is skipped only when the index label equals the epochs the hint read;
(2) `Engine.Holds` / `v1.Holds` answer without an audit event, with `authz.ContentBypass`, and so do the questions by which a copy or the
trash learns whether a caller may know a repository (`Caller.mayKnow`), of which only a refused read of the repository is recorded;
(3) `Options.AnonymousAccess` takes the request's context and is read once per request, an error is 503 `authz_stale`.

**Rationale:** each follows from R-AUTHZ-028, R-AUTHZ-029 and R-AUTH-037 as written. The development agent would revisit (2) if a
probe must be counted.

**Applied in the spec:** the `message` trigger of `quader_authz_index_rebuilds_total` is used as R-OPS-008 lists it.

### Q-AUTHZ-159 · A request takes its index once and carries it in a holder

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-AUTHZ-015 says "one index per request" (`index.ForRequest`), but only `Begin` and `DecideOn` honoured it. `Decide`,
`Readable`, `Require`, `Check`, `Exposed` and `PathsAllowed` each took the installed index at their own moment, so the shared step
of the management API and the handler behind it, or a listing and the deploy that follows it, could be answered on two indexes
and disagree about one request after a swap (R-AUTHZ-028).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A holder in the request context for the management API, the index in the request for formats | `authz.Decider` offers the `…On` form of every question; `edge.Access` holds the subject, the index and the decider; the shared step begins once and stores it with `edge.WithAccess`; the format dispatcher passes the index explicitly | The generated handlers keep their fixed signatures; losing the holder costs a second index and never a ceiling, because the ceiling travels in the subject (Q-EP-20) | A context value that a handler can lose |
| (b) Explicit only | Every handler receives the index | No context value | A wrapper type around every generated handler |
| (c) The engine keeps the index in the context | `ForRequest(ctx)` as the pseudo-code reads | One lookup | The decision point reads request state from a context it does not own, and a detached context has none |

**Choice:** (a). `Decider` is `Begin`, `Know`, `DecideOn`, `ReadableOn`, `ExposedOn`, `PathsAllowedOn`, `RequireOn`, `HoldsOn`,
`CheckOn` and `RecordAllowed`; `*Engine` implements it. `Authorizer` and `Prober` stay as the forms of a caller without a request
to share an index with, a job or a command: each call is `Begin` and the matching `…On` form. `ReadableOn`, `PathsAllowedOn`,
`RequireOn` and `CheckOn` return an error because the anonymous switch of R-AUTH-037 is read on the request's context inside the
form and an unreadable switch is 503, not an empty list. `Know` advances a request to a newer index when it learns a key the
index does not hold (R-ARCH-011 step 2); the index only moves forward.

**Rationale:** one request, one index is a consistency property: two decisions of a request never disagree because the grants
changed between them. It is not a security property, so it may live in a context value. The development agent would revisit this
if a request fans out so widely that a shared holder becomes contended, or if `Authorizer` keeps a caller that is a request
(then it moves to the holder).

**Applied in the spec:** R-AUTHZ-015 (the pseudo-code begins once and decides with `DecideOn`); Q-AUTHZ-133 (its revisit
condition, the request-scoped handle, is met).

### Q-AUTHZ-153 · The endpoint's cache-fill setting travels in the subject, and the populate check is one function asked two ways

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `MemberUsable` of R-AUTHZ-015 read `sub.Endpoint.CacheFill`, but `Subject.Endpoint` is the endpoint's name
(Q-EP-20). The populate check of R-AUTHZ-008 is asked by the remote engine, which answers a refusal from the cache or with
403, and by the virtual resolver, for which a refused member is a miss; both decide in collapsed flights and fanned-out
goroutines on contexts the request does not own.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A parameter of the question | `MayPopulate(idx, sub, c, endpointCacheFill)`, filled by every caller from the request | No change to the subject | Every caller carries the flag next to the subject; one that passes `true` by mistake contacts the upstream from an endpoint that must not |
| (b) A field of the subject, set by the conversion that sets the endpoint | `Subject.CacheFill`, set by `edge.SubjectOf` from the same `httpserver.Endpoint`; only `internal/authz` and `internal/api/edge` build a subject (archtest R-EP-013) | One source; it travels into every goroutine with the subject, as the exposure ceiling does; the zero value refuses | One more field on the subject |
| (c) The engine looks the setting up by name | An `Options` member holding the configured endpoints | No subject field | A second copy of the endpoint configuration; an unwired option fills everywhere or nowhere |

**Choice:** (b). The check is one function asked two ways: `Decider.MayPopulateOn` is a question that audits nothing (the
stale path, `MemberUsableOn`), `Decider.PopulateOn` counts a refusal and audits it as a refused write with `deny.populate`
(403 `populate_not_permitted`). The session cookie is recognised by the session ID or the credential method, and refuses
before any grant is looked at. A subject without an endpoint (a job, a command) has no cache-fill ceiling, as it has no
exposure ceiling.

**Rationale:** Q-EP-20 put the endpoint into the subject because decisions run on contexts the request does not own; the
endpoint's cache-fill setting has the same problem and travels the same way. The development agent would revisit this when
authorization needs a third property of the endpoint (the subject should then carry an endpoint value instead of fields), or
when endpoint settings change at runtime, which a long-lived flight would not see.

**Applied in the spec:** R-AUTHZ-008 ("One check, asked two ways"); R-AUTHZ-015 (`MayPopulate`, the subject paragraph);
R-AUTHZ-029 (refused populates); [endpoints.md](endpoints.md) R-EP-019.

### Q-AUTHZ-154 · Ownership is decided in the commit transaction, on facts the writer states

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the pseudo-code of R-AUTHZ-015 ran an ownership check inside `DecideOn`, which reads memory only, while R-AUTHZ-018
reads the rows inside the write transaction. Rule 1 needs to know whether the name holds a stored version, rules 2 and 3 who
claims; the formats contract wraps the check for a writer that holds the commit transaction and the package row lock (C-14 of
the M2 plan).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An early check in `DecideOn` and the commit check | Read the rows outside a transaction before the upload, then again at commit | Refuses before the body arrives | `DecideOn` would query PostgreSQL, which R-AUTHZ-015 forbids in the steady state; the early answer can be wrong and is repeated anyway |
| (b) Only in the commit transaction | `Ownership.CheckTx` and `ClaimTx` (`EnforceTx` runs both), after `DecideOn` and under the writer's package row lock; the writer states `OwnershipWrite{Publish, FirstVersion}` | Decided on the rows the commit writes against; npm spools and validates the body before it decides anyway (R-NPM-007), so (a) saves no upload | A non-owner's upload is refused after it arrived |
| (c) The check counts the versions itself | A query of `package_versions` inside the check | No input from the writer | The answer depends on whether the writer inserted the new version before it asked |

**Choice:** (b), with these rules: the claim row is read `FOR UPDATE`, no row is unclaimed and `released` counts as unclaimed;
only a publish claims, so a dist-tag or an unpublish on an unclaimed name without versions passes rule 1 and leaves the name
unclaimed (a holder of `delete` alone would designate no owner by rule 2 and close the name); a name claimed without owners
needs `manage` whatever its versions (rule 6, R-AUTHZ-031); a publish that would claim but whose grants designate no owner is
refused instead of recording an empty claim; a claim that loses the insert race re-reads under the lock and is decided again,
at most three times. A refusal is 403 `package_owned_by_other_owner`, audited as `authz.denied` with `deny.ownership`.
`ClaimTx` takes only the check, so the claim is made on the subject and index the check decided on.

**Rationale:** the decision point stays in memory, and the decision that can block a write is made on the rows the write
commits against, as R-AUTHZ-015 already demands for the re-check at commit. The development agent would revisit this when a
format accepts a large body it does not need to decide (chunked uploads of R-STOR-011, P1): an advisory early check outside a
transaction could then save the transfer, and would never replace the commit check.

**Applied in the spec:** R-AUTHZ-015 (`OwnershipCheckTx` replaces the check in `DecideOn`); R-AUTHZ-018 (the bullet on where
the check runs, rule 1, the lock in rule 5, rule 6).

### Q-AUTHZ-155 · The ownership settings of a repository: the format's default whenever the member is absent, no shared domain before R-AUTHZ-020

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-AUTHZ-2 makes `enforce` the default of new npm and NuGet local repositories, and R-AUTHZ-018 reads it back from the
document. The repository model must not name a format (R-ARCH-008), and the decision point reads the setting from its index.
`ownershipDomain` (R-AUTHZ-020) is P1, but the M1 validation accepted it for every format with package names.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The default at create only | The create stores `enforce` when the body omits it | The literal wording of Q-AUTHZ-2 | A replace without the member (R-REPO-011: omitted settings revert to defaults) or a merge patch with `null` stores none, which the check reads as `off`: enforcement ends without anyone choosing `off` |
| (b) A catalog fact, stored whenever the member is absent | `catalog.Facts.OwnershipDefault`; the validation of every create and update stores it when the document sets none | `off` is always explicit; the stored document says what is in force, and `authz.settings.changed` journals every change of it | An update of a document stored without the member writes it (none exist: no format with package names was registered before) |
| (c) The check reads an absent member as the default | No stored value | No write | The read-back fails; two places know the default |

For `ownershipDomain`: (i) ignore it, every repository is its own domain; (ii) build shared domains now, without the
conflict check of a join (409 `ownership_conflict`); (iii) refuse it with 422 `not_applicable` until R-AUTHZ-020 is built.

**Choice:** (b) and (iii). An unreadable repository document makes the index read the setting as `enforce`, failing closed; the index
also reads such a repository as unlisted, disabled and hidden ([Q-AUTHZ-541](#q-authz-541--a-ci-subject-without-its-bundle-is-not-internal-and-an-unreadable-repository-document-is-disabled-and-hidden)).

**Rationale:** (a) and (i) both leave an operator believing something is in force that is not, which is the argument of
R-REPO-008 against silently dropped settings; (ii) would let a join hand names to the domain's owners without anyone deciding
it. The development agent would revisit (iii) when R-AUTHZ-020 is built, and (b) if a format needs a default that depends on
more than the format.

**Applied in the spec:** R-AUTHZ-018 ("When ownership is checked"); [repositories-and-proxy.md](repositories-and-proxy.md)
R-REPO-003 (the fact) and the settings table of R-REPO-004.

### Q-AUTHZ-156 · The ownership rows of a deleted repository go in the transaction that deletes its row

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `package_ownership.domain` is text (`repo:<id>` or `domain:<name>`), so no foreign key removes the rows of a deleted
repository.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An authorization hook on the repository deletion | `authz.OwnershipHook` deletes the rows of `repo:<id>` in the transaction that removes the row (the last step of the deletion job, or the immediate removal of a virtual repository), after the row has gone ([Q-AUTHZ-33690](#q-authz-33690--the-removal-of-a-repository-clears-its-ownership-rows-after-the-row-has-gone)) | One transaction; the pattern of `PolicyHook` and `ExposureHook` (Q-AUTHZ-132) | The composition root must wire one more hook |
| (b) Leave the rows | Repository IDs are never reused | Nothing to build | Tables and backups keep growing with rows nothing can reach |
| (c) A periodic cleanup task | A worker task deletes the rows of missing repositories | Decoupled from the deletion | A second mechanism with a window |

**Choice:** (a). No audit event per row: `repository.deleted` covers them.

**Rationale:** IDs come from an identity column and are never handed out again, so this is hygiene and backup size, not an
access fix. The development agent would revisit this with R-AUTHZ-020: a shared domain must not go with one of its
repositories.

**Applied in the spec:** R-AUTHZ-018 (rule 8, the data model); [repositories-and-proxy.md](repositories-and-proxy.md)
R-REPO-013.

### Q-AUTHZ-157 · The owner operations: who may change owners, which identities can own, what the answers reveal

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-AUTHZ-019 names the permissions and the statuses, but leaves open the code of "409 already an owner", the answer to
a refused change on a repository or name that does not exist, references that name no owner identity, CI project owners
before the CI issuers of M4 exist, and what the list by owner shows to a caller without `policies:read`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read first | Every operation decides `read` first and answers every refusal 404 | One rule for all four operations | A refused write would be 404 for a missing repository and 403 for an existing one, against R-AUTHZ-016 |
| (b) Writes answer as writes, reads as reads | Adding and removing: 401 for anonymous, 403 `ci_token_restricted` for a CI token, both before any lookup; 403 naming `manage` for a caller who may not change the owners, the same for a missing repository or name; 404 only for a caller holding `manage` where ownership does not exist. Reading: `read`, else 404 | Neither status depends on existence for a refused caller | Two rules |

**Choice:** (b). Further: 409 is `already_exists`, the code of a create of an existing resource (R-API-004); the permission
is decided before the owner reference is resolved, so a refused caller learns nothing about principals; `anonymous`,
`authenticated` and, until M4, `ci:<issuer>:repo:<id>` are 422 `unknown_principal`; releasing the last owner sets the state
`released`; the list by owner shows the entries that name the identity itself, all of them to a holder of `policies:read` and
only those of readable repositories to the identity or a member of the group. Adding and removing need recent authentication
through a session (R-API-007), because adding an owner widens who may publish a name as a policy entry does; an added owner
answers 201 with `Location` of the name's owners, the URL on which a GET shows it (R-API-004), since R-AUTHZ-019 has no read
of one owner. The declarations of the four operations decide what they can before the handler (a repository-level `read`
for the owners view, an authenticated caller for the rest) and the handler decides the name, normalized with the format's
name rule, on the request's index.

**Rationale:** R-AUTHZ-016 fixes the answers of reads and writes, and these operations are one of each. The development agent
would revisit the list when offboarding needs the names a principal owns through its groups, and the CI project owners when
the CI issuers of M4 exist.

**Applied in the spec:** R-AUTHZ-019 (the table and the rules below it); [api-and-ui.md](api-and-ui.md) R-API-007 (the row
"Package ownership").

### Q-AUTHZ-158 · The audit of ownership changes and the claim's event ID

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-AUTHZ-029 names `authz.ownership.claimed`, `.added`, `.removed` and `.released`, R-AUTHZ-031 the journal entries of
the last two. `package_ownership.claim_event` is "the audit event of the claim", but the audit recorder assigns the ID of an
event itself and returns none.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A claim ID in both places | The claim gets its own UUIDv7, stored in `claim_event` and carried as `claim` in the event's details | No change to the audit contract; the row and the event join on it | The column holds a claim ID, not the event's row ID |
| (b) The recorder returns the event ID | `RecordTx` answers the ID it assigned | The column holds what its name says | A contract change for every producer of every area |
| (c) Leave `claim_event` empty | — | Nothing to build | The claim cannot be traced to its event |

**Choice:** (a). The details: `claimed` names the repository, domain, format, package, the claim ID, the reason and the
owners; `added` the owner, its principal ID and the reason (`added` or `pre-assigned`); `removed` and `released` the owner and
its principal ID, with the journal entry of R-AUTHZ-031 (domain, format, normalized name, principal ID). A refusal is
`authz.denied` with `deny.ownership`.

**Rationale:** the link is what an investigation needs, and (a) gives it without touching the audit contract. The development
agent would revisit this if the recorder starts returning event IDs for another reason.

**Applied in the spec:** R-AUTHZ-018 (the data model), R-AUTHZ-029 ("Ownership events").

### Q-AUTHZ-160 · A raw path of a format with package names is decided on its package, and a path without one fails a name set

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `/files/` and the items API decided an npm item on its path alone: the coordinate of
`@secret/x/-/x-1.0.0.tgz` carried no package, so a grant with `packages.exclude: ["@secret/*"]` read, listed and deleted
it (an empty include list passes a coordinate without a value), a version rule of an exposure could not see the version,
and a name pattern of the repository (`@x/*`) never matched the path `@x/y/-/…`, so excluded content was served
(R-REPO-005). The format's classification existed (`FilesSeam.Classify`) and nothing called it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Classify before the decision, and fail closed without a package | The generic layer looks the repository up in the snapshot (the one lookup before a decision, R-ARCH-011 step 2), asks the format for the package and version of the path and decides on them; a listing and a subtree are decided per path with a classifier handed to `PathsAllowedOn`; the items operations' shared step completes its coordinate the same way; the repository's name patterns are matched against the package. A package dimension with any pattern does not match a non-repository coordinate of a format with package names that carries no package | One coordinate for a path whichever road reaches it; a path the format could not place is refused, not admitted | A scope folder (`@acme/`) names no package and is closed to a grant that narrows names |
| (b) Classify only | As (a) without the rule for a coordinate without a package | Scope folders stay listable under an exclude-only grant | A path a classifier misses (a future layout, a file stored before a rule) passes every exclude-only grant again |
| (c) A coarse check, then a fine one | Decide repository-level first, resolve, classify, decide again | No lookup before the first decision | Two decisions per request, two audit events of a refused write, and a 403 that names the repository instead of the coordinate |

**Choice:** (a). `files.Service.locate` reads the repository from the snapshot and keeps the outcome of the lookup until the
decision allowed the request, so a missing repository and a hidden one answer alike; the coordinate carries `Package` and
`Version` from `Formats.Classify`; `authz.Classifier` completes each path of `PathsAllowedOn`; `files.Service.Classified`
completes the coordinate the shared step of `getItem`, `deleteItem`, `listChildren` and `getItemStats` decides on; and the
patterns of a format whose subject is `name` are matched against the package, a path without one being package-less and
admitted (R-REPO-005). In `globSet.match`, a dimension with a name rule (a format with package names) and any pattern fails a
coordinate without a value; paths, versions and tags keep the rule of R-AUTHZ-005, and so does a generic repository.

**Rationale:** the ownership, the exposure and the patterns of a package format all act on names; a road that hands the
decision point a path alone makes every one of them blind, and a rule that fails closed keeps the next such road from
reopening it. The price is the listing of a scope folder for a grant that narrows names, which an include list already paid;
packages stay reachable by their own folders and paths. The development agent would revisit this if a format gains paths
that hold content of several packages, or if browsing scope folders under an exclude-only grant becomes a need (then the
format would classify a scope as a name prefix).

**Applied in the spec:** R-AUTHZ-005 (a coordinate without a package of a format with package names; the order of R-AUTHZ-016,
whose one lookup before a decision is the repository's, is kept), [endpoints.md](endpoints.md) R-EP-014, [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-005. Code:
`internal/authz/{pattern.go,paths.go}`, `internal/files/{files.go,formats.go,download.go,children.go,delete.go,deploy.go}`,
`internal/formathost/hooks.go` (`FilesSeam.Classify`), `internal/api/v1/authorize.go` (`Server.classified`).

### Q-AUTHZ-161 · A removal of format content through `/files/` and the items API asks the ownership question

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by [storage.md Q-STOR-190](storage.md#q-stor-190--the-delete-job-decides-every-batch-again-on-what-the-subject-that-asked-holds-then)**: the delete job asks the ownership question again for the files of every batch, on the caller as it stands then, so the window of H-154 for an insert in flight is closed.

Context: the npm routes that change a package ask the ownership question under the package row lock; a delete through
`/files/` or the items API removed a tarball, a package folder or a whole scope (through the job `items-delete` above
`storage.delete.max_sync_items`), and the removal hook that unpublishes the versions runs with a writer bound to no request,
which cannot ask. A holder of `delete` who owns nothing could unpublish another team's versions for good.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A format seam in the removing transaction | `files.Formats.CheckRemoval` gets the files the removal takes away, with the request's index and subject; the host classifies them, locks every package row in name order and asks `Ownership.EnforceTx` with `delete`, in the transaction that removes the files or queues their job, before anything goes | Every road of a removal asks once, where the rows are; the job carries what the request decided, as it carries the `delete` decisions | One package lock and one ownership read per package of the subtree |
| (b) Ask in the removal hook | Bind the hook's writer to the request | The question sits next to the unpublish | The job's batches run with no request; the hook runs after rows are gone |
| (c) The job path needs `manage` or `content:bypass` | Decide on the index alone for a large subtree | No row read for the job | An owner cannot remove a large package of its own through `/files/`; two rules for one question |

**Choice:** (a). `items.DeleteSpec.Extra` receives the paths of the files of the subtree (those `Check` saw, up to `MaxID` for
a job); the generic layer records the allowed write and calls `CheckRemoval`; `formathost.FilesSeam.CheckRemoval` asks for a
local repository of a format with package names, one question per package in name order under `EnsureLocked`, with
`OwnershipWrite{}` (a removal is no publish and no first version), and refuses when no ownership rule is bound or no index
is given. A folder that holds a package of another owner is refused whole (`403 package_owned_by_other_owner`), and a
refused job is never queued. A file the format places in no package, and a folder alone, ask nothing.

**Rationale:** (a) keeps the rule of R-AUTHZ-018 ("in the writer's commit transaction, under the package row lock") for every
road that removes content, without a second rule for large subtrees. The job decides nothing, so what the request asked
holds for it, with the window of H-154 for an insert in flight. The development agent would revisit this when the trash can
(R-STOR-022) turns a delete into a recoverable move, or if the cost of very large scopes in one transaction is measured.

**Applied in the spec:** R-AUTHZ-018 ("Which writes are checked"), [storage.md](storage.md) R-STOR-018,
[formats/npm.md](formats/npm.md) R-NPM-017. Code: `internal/items/delete.go`, `internal/files/{formats.go,delete.go}`,
`internal/formathost/hooks.go`, `internal/formats/npm/hooks_remove.go`.

### Q-AUTHZ-162 · The items API deletes outside the patterns and in a disabled repository for `content:bypass` only

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `DELETE /api/v1/repositories/{key}/items` ignored the repository's include and exclude patterns and its disabled
flag for every caller, so every holder of `delete` had a road past the routing rules that `/files/` applies; R-REPO-005 says
the management API shows *administrators* items outside the patterns so they can be removed.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Strict for every caller but `content:bypass` | The patterns and the disabled flag apply as under `/files/`; a holder of `content:bypass` deletes outside them | One rule for every road a non-administrator takes; the cleanup R-REPO-005 names stays | An operator with `delete` and without the role cleans up through an administrator |
| (b) Strict for everyone | No exception | Simplest | The items stored before a pattern change cannot be removed without changing the patterns back |
| (c) As before | Non-strict for everyone | — | The road around the routing rules stays |

**Choice:** (a). The handler asks `HoldsOn(content:bypass)` on the request's index and passes `Strict` to the files service
otherwise. Reads of the items API stay as they are: they show items outside the patterns to whoever may read them. Package
ownership applies to every caller; `content:bypass` passes it as it passes every ownership check.

**Rationale:** the patterns are routing rules for every caller (R-REPO-005), and the exception exists for one task, which is
an administrator's. The development agent would revisit this if a capability for maintenance work below `admin` is
introduced.

**Applied in the spec:** [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-005, [storage.md](storage.md) R-STOR-018.
Code: `internal/api/v1/items_api.go` (`DeleteItem`), `internal/files/delete.go`.

### Q-AUTHZ-163 · A scope on a virtual repository covers its members when they are read through it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the token that **Create a token for this setup** (R-UI-016) mints for a virtual repository holds `read` on that repository only. R-AUTHZ-009 decides the content of a read on the member that holds it, and R-AUTHZ-013 intersects every decision with the scope, so every member refused the token and each package of the virtual repository answered 404. The token could pass the gate and read nothing.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The evaluator treats a scope element that admits `read` on a virtual repository as admitting `read` on the members that resolution consults on behalf of that repository | In `allowedAction`, a `read` whose coordinate carries `Addressed` = a virtual repository that reaches the member (directly or through nested virtual repositories) is admitted when the scope admits `read` on that virtual repository for the same package and path | One rule for every token and every client; no copy of the members in the scope that goes stale; the members stay configuration the token's creator need not see; the intersection with the subject's grants is untouched | The reach of the token follows the membership of the virtual repository, which an administrator changes |
| (b) The setup page writes the members into the scope | The scope lists `npm-all` and each member | No change to the evaluator | A copy that is stale as soon as a member is added or removed; the page needs the member list, which is configuration (`repositories:read-config`), and a reader without that right could not create a working token |
| (c) A new scope field, such as `through: ["npm-all"]` | A scope names the virtual repositories whose members it covers | Explicit | A schema and an API change for what R-AUTHZ-009 already means by reading through a virtual repository; every client of the scope API would have to know |

**Choice:** (a), narrowed by Q-AUTHZ-164 to elements that list the exact key of the virtual repository, with the addressed repository carried on every member request (Q-AUTHZ-165). Only `read` is lifted: a virtual repository serves reads from its members, and writes go to the deploy target, which a scope names itself (the setup page adds the target with `deploy` when the user asks for it). Only a request that reaches the member through the virtual repository is lifted: the coordinate must carry the addressed virtual repository and that repository must reach the member. The member addressed directly, a repository that is no member, and every action other than `read` are decided by the scope as before. The element's `packages` and `paths` still narrow, read in the names of the member ([formats/oci.md](formats/oci.md#q-oci-29060--a-rule-of-a-virtual-repository-is-read-in-the-names-of-the-member-it-decides) Q-OCI-29060), and the grants of the subject are evaluated first and unchanged: the lift removes a refusal by the scope and grants nothing, so a token never reads more than its owner reads through the same virtual repository.

**Rationale:** the scope of R-AUTHZ-013 is a ceiling of the same kind as the exposure of an endpoint, which also names the repository the client addressed (Q-EP-11) and not its members. Naming the virtual repository is naming the endpoint a client uses. The development agent revisits this if scopes gain a way to name a repository by what it resolves through for another purpose, or if membership changes need to be bound to token lifetimes.

**Applied in the spec:** R-AUTHZ-013 (repository part), R-AUTHZ-009 (rule 2). Security: [tokens-and-credentials.md](../security/tokens-and-credentials.md). Code: `internal/authz/decide.go` (`scopeAdmitsThrough`, `reaches`). Tests: `TestR_AUTHZ_013_AScopeOnAVirtualRepositoryCoversItsMembersWhenReadThroughIt`, `TestR_AUTHZ_013_AMemberRequestCarriesTheOutermostAddressedKeyIntoBothCoordinates`.

### Q-AUTHZ-164 · Only a scope element that names the virtual repository by its exact key lifts

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-AUTHZ-163 lets a scope that admits `read` on a virtual repository admit its members for a request that went through it. A scope element names repositories by key, key glob or class selector (R-AUTHZ-004), so `@any-virtual` or `npm-*` would lift for every virtual repository they cover, including ones created after the token.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Exact key only | Only an element whose `repositories` list holds the key of the virtual repository lifts | What the setup page creates; a token reaches the members of the repositories it names and of none that merely match a pattern | A scope of `@any-virtual` finds no package through a virtual repository (it names the endpoint, not the content) |
| (b) Any selector | As Q-AUTHZ-163 first stated | Uniform | A pattern or class widens a token to members of repositories created later |

**Choice:** (a). `scopeAdmitsThrough` filters the elements to those that list the key and evaluates only them.

**Rationale:** a pattern in a scope is written for the repositories that exist when it is read, and a lift that follows it makes the reach of the token depend on repositories nobody had in mind. The development agent revisits this if a client needs a scope by class to read through virtual repositories; the scope would then list the keys.

**Applied in the spec:** R-AUTHZ-013, Q-AUTHZ-163. Code: `internal/authz/decide.go` (`scopeAdmitsThrough`). Test: `TestR_AUTHZ_013_AScopeOnAVirtualRepositoryCoversItsMembersWhenReadThroughIt`.

### Q-AUTHZ-165 · A member request carries the virtual repository it was made for

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the lift of Q-AUTHZ-163 needs `Addressed` on the coordinate of every decision about a member. The member read check (`MemberUsableOn`) set it; the populate check of a remote member (`MayPopulateOn` in the remote engine, also when `Gate` revalidates a stale member document) was built from the member request without it, so an uncached tarball of a remote member was refused for a token scoped to the virtual repository (authz.denied, then 404 or 403).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Via` on `formats.Request` | The virtual tiers copy the request for the member and set `Via` to the addressed repository; `populateCoordinate` turns it into `Addressed` | One field, set at the one place that builds a member request; the exposure decision on that path follows the addressed repository as Q-EP-11 says | A new field of the request |
| (b) The populate check looks the virtual repository up | The engine infers it | No new field | Guessing: a member can belong to several virtual repositories |

**Choice:** (a). `Via` stays the outermost repository when virtual repositories nest (R-REPO-018).

**Rationale:** the decision needs the repository the client named, which only the request knows. The development agent revisits this if member requests are built at more than one place.

**Amended 2026-11-01 (Q-ARCH-252):** the revisit condition was met (the tiers of the virtual engine, the npm audit forwarder and the re-target of a write-intent read each built a member request, and the read check of the forwarder's member carried no addressed repository, so a token scoped to the virtual repository by its exact key could not run `npm audit` through it). The field is now unexported (`via`); a member request is made only by `Request.Member(m)`, which keeps the outermost addressed key and refuses a repository that is no member; `Request.Addressed()` is the one reader, and both coordinate builders (`coordinate()` for `Host.Authorize`, `populateCoordinate`) put it into `Coordinate.Addressed`. A read that stands for a write (`GET {name}?write=true`, R-NPM-029) is derived with `Request.WriteTarget`, which carries no addressed key: the scope must name the deployment target itself. `virtual.RemoteCall.Via` is `RemoteCall.Addressed`.

**Applied in the spec:** R-AUTHZ-009, R-AUTHZ-013. Code: `internal/formats/route.go` (`Request.Addressed`, `Member`, `WriteTarget`; was `Request.Via`), `internal/formathost/virtual.go` (`forMember`), `internal/formathost/host.go` (`coordinate`), `internal/formathost/remote.go` (`populateCoordinate`). Tests: `TestR_AUTHZ_013_AMemberRequestCarriesTheOutermostAddressedKeyIntoBothCoordinates`, `TestR_AUTHZ_013_TheAuditForwarderAsksForTheMemberOnBehalfOfTheAddressedVirtualRepository`, `TestR_AUTHZ_013_ThePopulateCheckOfARemoteMemberFollowsTheAddressedVirtualRepository`.

### Q-AUTHZ-166 · The path classifies a write to an npm package document

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-AUTHZ-007 said a package document `PUT` is classified by comparing it with the stored document (an added version `deploy`, a removed version `delete`, changed dist-tags or deprecation messages `deploy`, several of them every action). The E3.4 tests found that the format does not compare: `PUT {name}/-rev/{rev}` is the unpublish route (action `delete`, it removes the versions the document lacks and ignores the document's dist-tags), `PUT {name}` is the publish route (`deploy`), and a `PUT {name}` without an attachment is the metadata update of `npm deprecate`, which answers 404 until it is built (R-NPM-043).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The path classifies | The route fixes the action: revisioned `PUT` is `delete`, unrevisioned `PUT` is `deploy`, tags and deprecation never ride on the unpublish route | What npm sends is exactly two request shapes, each with one purpose; no request can need two actions, so no partial-grant case exists | A client that sends a hand-made document to the revisioned route cannot move a tag with it (it never could) |
| (b) Compare with the stored document | Diff the document against the stored one and require every action involved | Matches the sentence the spec carried | The body must be read and diffed before the check; the revisioned route would write tags, a second way to change them next to the dist-tag endpoints; more code on the one path that must stay a pure removal |

**Choice:** (a).

**Rationale:** the comparison was never built and nothing needs it: npm unpublish, dist-tag and publish each have their own request shape. The development agent revisits this if deprecation is built on the revisioned route or a client is found that changes tags through the document.

**Applied in the spec:** R-AUTHZ-007 (the paragraph on the package document `PUT`, the per-format notes). Tests: `TestR_AUTHZ_007_NPMActionMap` (the cases for unpublish, dist-tag add and remove, and the revisioned document `PUT`).

### Q-AUTHZ-167 · npm whoami and ping need a subject that can read the repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-AUTHZ-007 and R-NPM-019 gave `npm whoami` (and `npm ping`) the requirement "an authenticated subject" and no action. The route is registered with the action `read`, so an authenticated subject without `read` on the repository gets 404 (R-AUTHZ-016), an anonymous caller 401.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Authenticated and able to read the repository | Keep the route as built; the spec says so | A subject who may not read a repository does not learn from `whoami` or `ping` that it exists (R-AUTHZ-016); a client that can install or publish can always read | `npm whoami` against a repository the subject cannot read fails with `E404` instead of printing the name |
| (b) Any authenticated subject | The route needs no action | `whoami` works against any repository URL | Any valid token confirms which repository keys exist; a second code path that skips the repository check |

**Choice:** (a).

**Rationale:** the only subjects that use the endpoint are npm clients configured for a repository they use, and those hold `read` at least (`npm publish` and `npm install` need it). The development agent revisits this if a client is found that calls `whoami` before it holds any grant.

**Applied in the spec:** R-AUTHZ-007 (npm table), [formats/npm.md](formats/npm.md) R-NPM-019. Tests: `TestR_AUTHZ_007_NPMActionMap` (the `whoami` and `ping` cases).

### Q-AUTHZ-168 · A listing through a virtual repository decides its rows as reads through it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the read scope of a listing (`authz.ReadScoper.ReadScopeOn`, [api-and-ui.md](api-and-ui.md) R-API-029) classifies repositories and decides single rows with `MayRead`. It built each row's coordinate without `Addressed`. The package screens list across repositories, and there each repository is decided on its own. NuGet's merged search (R-NUGET-018) lists the rows of a virtual repository's members for the virtual repository: decided on the members, the exposure of the members applied instead of the virtual repository's (Q-EP-11), and a token scoped to the virtual key (Q-AUTHZ-163) found nothing, while the documents of the same repository were decided through it (the code review and the security audit of 2026-11-02).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `ReadScopeOn` takes the addressed repository; `""` decides each key on its own; a key the addressed repository is not and does not reach is `ReadNone` (chosen) | `MayRead` sets `Coordinate.Addressed`; the formats' `Resolver.ReadScope` passes `rq.Addressed()`; the package screens and the endpoint check pass `""` | `MayRead` is `DecideOn` for the coordinate a request through the virtual repository has, so the exposure of the addressed repository and the lift apply as they do to a document; the frozen `Resolver` signature stays | Every caller of `ReadScopeOn` chooses the addressed repository |
| (b) A second method for a listing through a virtual repository | `ReadScopeThrough(idx, sub, virtual, keys)` | The existing callers stay untouched | Two near-equal methods that must agree with `DecideOn` |
| (c) Leave the decision point as it is and let the format filter | The format applies the virtual repository's view | No change here | The lift can only be applied by the decision point; every format would repeat Q-EP-11 |

**Choice:** (a). The shape of a key the addressed repository reaches is classified as before: an endpoint with rules or a scope with elements makes it `ReadRows`, so no row is admitted without `MayRead`. A key that is neither the addressed repository nor reached by it (`Index.reaches`) is `ReadNone`, and `MayRead` answers false for it: the listing asked about a read no client made through that repository.

**Rationale:** the addressed repository is a fact of the request (Q-AUTHZ-165), and a listing that belongs to a request must be decided the way the request's documents are. The development agent revisits this when nested virtual repositories arrive: the reach walk then needs the visited set of H-327, and `Addressed` stays the outermost repository. They arrived with R-REPO-018; what a read scope states of their gates is [Q-AUTHZ-25210](#q-authz-25210--a-read-scope-states-the-gate-of-every-nested-virtual-repository).

**Applied in the spec:** R-AUTHZ-009 rule 4; [formats/nuget.md](formats/nuget.md) R-NUGET-018 step 1 (Q-NUGET-75). Code: `internal/authz/visible.go` (`ReadScopeOn`, `readScope.MayRead`, `Index.addressedReaches`), `internal/formathost/virtual.go` (`ReadScope`), `internal/api/v1/packages_api.go` and `endpoints_api.go` (pass `""`). Tests: `TestR_AUTHZ_009_AListingThroughAVirtualRepositoryAppliesItsExposure`, `TestR_AUTHZ_009_AListingThroughAVirtualRepositoryLiftsATokenScopeThatNamesIt`, `TestR_AUTHZ_009_ARepositoryTheAddressedOneDoesNotReachIsNotListed`, `TestR_AUTHZ_009_AReadScopeThroughAVirtualRepositoryAgreesWithTheDecisionPoint`, `TestR_API_029_BridgeReadScope`.

### Q-AUTHZ-169 · A technical account for a project belongs to the project

Status: **Decided by the owner on 2026-11-02** — option (a).

Context: the owner wants project administrators who create technical accounts for external parties and grant them fine
or coarse access to chosen repositories of their project. R-AUTH-020 lets only an administrator create service accounts;
owners who manage a service account's tokens are P1, and R-AUTHZ-026 lets a project administrator grant to service
accounts but not create them.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Project service accounts (chosen) | A project administrator creates, disables and deletes service accounts of the project, named `<projectKey>-…`; it issues and revokes their tokens (endpoint-bound tokens included); they are granted only through the project's policies; a project with service accounts is not empty | No system administrator per partner; what a project creates never reaches beyond the project; the partner is one identity that the audit names and that can be disabled | A `project` attribute on service accounts and its rules |
| (b) Global service accounts with project administrators as owners | An administrator creates the account and names an owner who manages its tokens | The owner model of R-AUTH-020 exists (P1) | Every new partner needs a system administrator |
| (c) No accounts, project tokens on roles | Project administrators mint short tokens without an identity | Least model | No identity to audit or disable per partner |

**Choice:** (a), the owner's decision on the development agent's recommendation.

**Rationale:** external partners need an identity that can be disabled and that the audit names, and the project
administrator creates it without a detour; nothing a project administrator creates acts outside the project.

**Applied in the spec:** R-AUTHZ-026 (project service accounts and the rules that follow from them, Q-AUTHZ-174 to
Q-AUTHZ-185); R-AUTH-020.

### Q-AUTHZ-170 · System role bindings declared in the configuration

Status: **Decided by the owner on 2026-11-02**.

Context: the owner's IdP group `gh-wds18-k8s-main-admins` (a GitHub team behind Dex) is synchronized into Quader, and it
should make its members administrators. Role bindings existed only as objects of the API, and the installation is
provisioned from a GitOps repository; configuration documents (R-OPS-029, P1) are not built.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `authz.role_bindings` in the system configuration, applied by `quader migrate`, read-only in the API and the UI (chosen) | The pattern of Q-CI-16 for CI issuers | GitOps for who administers Quader; a binding holds before the first login | A second source of bindings beside the API |
| (b) Bind once through the API as the local administrator | No code | Works today | Not in Git; lost with a restore into an empty installation |

**Choice:** (a), the owner's request ("a configuration option in Helm to make an OIDC group the administrator").

**Rationale:** the owner's decision; it follows Q-CI-16. The development agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-010 (bindings from the configuration, one acceptance criterion).

### Q-AUTHZ-171 · A configuration binding follows the rules of the API

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-AUTHZ-170 says that `quader migrate` applies `authz.role_bindings`, that the API refuses `DELETE` of a
configuration binding and lists it with its source. It leaves open what `PUT` answers for such a binding, what happens to a
binding the API made that is declared later, and whether the guards of R-AUTHZ-022 (`auto_join_admin_conflict`,
`last_admin`) bind `quader migrate` as they bind a request.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The rules of the API bind both ways (chosen) | `PUT` of a configuration binding answers 200 and leaves its source; a declared binding the API made is taken over; a declared auto-join group and the removal of the last active administrator stop `quader migrate` with an error that names the entry | `PUT` stays idempotent for scripts that ensure a binding; no Git commit can lock every administrator out or put a role on everyone; the Job fails before the release starts, where the change was made | A GitOps change that drops the old administrator group together with an empty new one fails until a member of the new group has signed in or the local administrator is on |
| (b) The configuration wins | `quader migrate` removes the last administrator, or turns auto-join off on a declared group | The declaration always applies | One commit locks administration out, or silently changes a group's membership rule |
| (c) `PUT` answers 409 like `DELETE` | Every write of a configuration binding is refused | One rule for both methods | A client that ensures a binding fails although the binding exists as asked |

**Choice:** (a). *Changed on 2026-12-06 by [Q-AUTHZ-360](#q-authz-360--an-installation-may-run-without-an-administrator-and-a-project-without-an-owner):* the removal of the last
administrator no longer stops `quader migrate`; the declaration removes it like any other binding. The auto-join guard stays.

**Rationale:** `PUT` asks for a state that holds, so 200 is the honest answer, and leaving the source keeps the binding
the configuration's to remove. Taking a declared API binding over makes the declaration the one record of that binding
without a second row. The guards exist because a single change must not leave the installation without an administrator
or give a role to every member of an auto-join group; a change that arrives through Git is such a change too, and it
fails in the migration Job, before any replica runs the new release. The development agent revisits this if an
installation needs to hand administration over from one IdP group to another in one release without the local administrator.

**Applied in the spec:** R-AUTHZ-010 (the rules of the API bind a declaration), R-AUTHZ-022 (the `PUT` and `DELETE` rows,
the `source` column). Tests: `TestR_AUTHZ_010_BindingsFromTheConfiguration`, `TestR_AUTHZ_010_TheLastDeclaredAdministratorIsRemoved`.

### Q-AUTHZ-172 · The auditor reads every repository's metadata and triages, but downloads nothing

Status: **Decided by the owner on 2026-11-02**.

Context: the `auditor` role read configuration, identities and the audit log but held no content rights, so it saw no
package and no version; triage of vulnerability findings belonged to `security-admin` and needed `read` on the finding's
repository, which includes downloads. The owner: the auditor has instance-wide access to all projects, metadata and
above all vulnerabilities, takes part in triage instance-wide, may change nothing except security metadata, and can
neither download, upload nor change artifacts; the role is bound to a group through the Helm configuration.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A capability `content:metadata-read` for metadata of every repository, `KindArtifact` refused; `vulnerabilities:triage` for the auditor, effective with metadata read; the role MVP (chosen) | The decision point allows `read` on metadata, documents and search through the capability and never on an artifact | The authorization already tells metadata from artifacts (`KindMetadata`, `KindSearch`, `KindArtifact`); one capability, no per-repository policy to keep current | Metadata of every repository is visible to the role, internal names included |
| (b) Policies granting `read` on every repository to an auditor group | No new capability | Uses what exists | `read` includes downloads, and new repositories need the policy extended |

**Choice:** (a), the owner's definition of the role.

**Rationale:** the owner's decision. The development agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-010 (the capability `content:metadata-read`, the triage row), R-AUTHZ-011 (the auditor
paragraph, its priority).

**Amended 2026-12-30:** "Downloads nothing" holds by what a request names: a format's route that serves a package document decides as an
artifact as soon as its target is a stored artifact ([architecture.md](architecture.md) Q-ARCH-140600). It includes the count: the
main installation records no read with this right alone as a download and starts none for it ([Q-AUTHZ-42960](#q-authz-42960--a-download-is-counted-for-a-caller-who-may-download-the-item)).

### Q-AUTHZ-173 · A project administrator creates remote repositories

Status: **Decided by the owner on 2026-11-02**.

Context: `manageRepositories` lets a project administrator create the project's repositories. A remote repository opens
an outbound path to an upstream of the creator's choice, so the question was whether the switch covers remote
repositories or whether they stay with system administrators.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `manageRepositories` covers every class, remote included (chosen) | A project administrator creates local, remote and virtual repositories of the project | Teams set up their own proxies of public registries without a system administrator | A new outbound path per remote; bounded by the installation's outbound address rules |
| (b) Remote repositories stay with system administrators | A separate switch or `repositories:write-config` | Every new upstream is seen by an administrator | Every team needs an administrator for each proxy |

**Choice:** (a), the owner's decision ("ja klar").

**Rationale:** the owner's decision. The outbound address rules of the installation (allow and deny lists, private-address
refusal) apply to every remote, whoever created it. The development agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-026 (`manageRepositories` covers every class).

### Q-AUTHZ-174 · The grants of a project policy live where the previous release does not read them

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the released 0.9.x binaries build their grant index from `authz_policy`, `authz_policy_selector`,
`authz_policy_pattern` and `authz_policy_entry` and know no `project_id`. During a rolling upgrade they run next to the
new replicas for as long as the rollout lasts (or longer after a rollback). A project policy whose pattern or class
selector such a replica reads as global would grant on every repository of the installation what the project
administrator wrote for the project: a grant beyond the project, issued by a delegate. Only a contract step raises the
compatibility floor of the schema (R-HA-018), and nothing in an expand step stops an old binary from reading a row.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The grants of a project policy in a table of their own (chosen) | `authz_project_policy_entry` holds the entries of project policies; `authz_policy_entry` refuses a row for a project policy (trigger, SQLSTATE `AI004`). A 0.9.x replica reads a project policy as a policy without entries: it covers nobody | Fail closed by the schema, not by a rule the code keeps; a rollback after project policies exist stays safe; a 0.9.x write of a project policy fails instead of making it global | Two entry tables: the build, the policy read, the write and the principal cleanup read both |
| (b) No project policy until no 0.9.x replica runs | The write of a project policy checks the replica registry (`ReplicasUpTo`, as R-HA-022 does for a data migration) | One table | A replica that starts later, or a rollback, reads existing project policies as global; the check runs at write time only |
| (c) Accept the window | Project policies are rare during a rollout | No work | A delegate's grant beyond its project, in a security feature, on every old replica |
| (d) Store project selectors in a form the old build cannot compile | A key pattern the old builder logs and skips | One table | A skipped policy is an error log per build on every old replica, and a pattern is a contract between two releases kept by accident |

**Choice:** (a).

**Rationale:** the old build skips what it cannot grant on and grants only through entries, so removing the entries from
its view removes the policy from its grants without any cooperation. The database makes both halves binding: the entry
table's composite foreign key to `(policy_id, project_id)` allows a row for a project policy only, and the trigger on the
old table allows none. Project administrators' own `manage` and the project service accounts need no such step: an old
replica ignores `project_admin` (the administrator gets no `manage` there, which refuses more) and a project service
account holds no grant on it except through project policies. What the window costs is availability, not
security: on an old replica a project's rights are absent. The development agent revisits this when no installation can
still run 0.9.x, and then merges the two tables in a contract step.

**Applied in the spec:** R-AUTHZ-026 (project policies), R-AUTHZ-028 (data model, index inputs), R-HA-018 (no change).
Code: `internal/meta/postgres/migrations/00019_projects.sql`, `queries/authz.sql` (`AuthzBuildEntries`,
`AuthzPolicyEntries`, `AuthzInsertProjectEntry`), [ADR-145](../decisions.md#adr-145--the-grants-of-a-project-policy-are-stored-where-the-previous-release-does-not-read-them).

### Q-AUTHZ-175 · A project service account is granted by its project's policies only

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-AUTHZ-169 says a project service account is granted only through the project's own policies. Service accounts
can today be group members (R-AUTH-018, R-AUTH-020), named in any policy, bound to roles and owners of packages. A
membership in a global group, an entry in a global policy or a role binding would give a project's account rights a
project administrator never granted, and a project administrator could not see them.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refuse every path outside the project's policies (chosen) | A project service account is no group member (422 `project_account_not_groupable`, trigger `AI002`), no role holder (`role_not_allowed`, as for any non-bindable principal), no entry of a global policy or of another project's policy and no package owner outside its project (422 `principal_outside_project`); the database refuses the role binding, the global entry and a foreign project's entry with `AI005` ([Q-AUTHZ-203](#q-authz-203--the-migration-of-projects-is-expand-class-in-seven-steps-and-the-database-refuses-a-project-account-as-a-global-principal)) | What the project administrator sees in its policies is everything the account can do; no global group changes it | One more rule in five places |
| (b) Allow groups, let the administrator of Quader take care | Only policies and roles are limited | Fewer rules | A group the project administrator cannot see widens the account; the account's grants are no longer the project's |
| (c) Allow global policies naming the account | An administrator of Quader may grant | Flexible | An account created by a delegate then has rights the delegate cannot review |

**Choice:** (a). A project policy may name a global service account (a shared robot): it narrows nothing of the global
account's own rights, and widens only the project's repositories, which the project administrator controls.

**Rationale:** the account is the project's; its grants are the project's policies. An administrator who wants an account
with rights beyond a project creates a global service account. Revisit when sharing between projects (IAM-053 and the
catalog's repository sharing, P2) arrives: that is where a cross-project grant of an account belongs.

**Applied in the spec:** R-AUTHZ-026 (project service accounts); R-AUTH-020 (properties); R-AUTHZ-010 (role bindings,
`role_not_allowed`). Code: migration `00019_projects.sql` (trigger functions), `authz` policy validation, `authz`
`bindable`, `principal` group membership guard, the package owner operations.

### Q-AUTHZ-176 · Names of a project are prefixed with its key, and a global name never takes a project prefix

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded by [Q-AUTHZ-209](#q-authz-209--a-projects-policies-and-service-accounts-are-named-within-the-project-administrators-keep-instance-wide-ones) and [Q-REPO-212](repositories-and-proxy.md#q-repo-212--a-repository-is-addressed-inside-its-project-and-no-repository-is-shared)**: a repository key is unique within its project and the names of a project's policies, service accounts and CI mappings are unique within the project, so no name carries a prefix and no overlap rule is left.

Context: R-AUTHZ-026 requires the keys of repositories a project administrator creates to start with `<projectKey>-`.
The names of project policies and project service accounts are chosen by the same delegate, in global namespaces, and
projects `web` and `web-app` would let the administrator of `web` create `web-app-…` names that read as the other
project's. An administrator of Quader may also create a global service account `web-bot` next to project `web`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One rule: names are `<key>-…`, keys do not overlap, global accounts do not take project prefixes (chosen) | Project repositories, policies and service accounts start with `<key>-` (422 `project_prefix_required`); a project key is no dash-prefix of another key (409 `project_key_overlap`); a global service account name or a new global policy name starting with an existing project's key and a hyphen is refused (422 `name_reserved_by_project`, for policies [Q-AUTHZ-200](#q-authz-200--a-global-policy-never-takes-a-projects-prefix-and-a-project-policy-names-no-auto-join-group)), and a new project whose key and hyphen start the name of a global account is refused (409 `project_key_overlap`) | A name tells its project; a delegate cannot squat or impersonate another namespace; no oracle on global policy names (a project policy name is always in the project's own space) | Projects `web` and `web-app` cannot coexist |
| (b) Prefix for repositories only | The text of R-AUTHZ-026 as it stood | Less to explain | A delegate creates a global policy named like another team's, or a service account `admin-ci`, and a 409 answers whether a global name exists |
| (c) Prefix without reservation | Names are prefixed, keys may overlap | Simple | Two projects own overlapping name spaces; `web-app-x` is created by either |

**Choice:** (a). An existing repository keeps its key when it is assigned: only creation by a project administrator needs
the prefix. A global repository an administrator creates is unrestricted.

**Rationale:** a service account's name is its only link to its project in the audit log of other systems, and it cannot
be reassigned, so the rule is enforced at creation and by a trigger. The development agent revisits the key overlap rule
when an installation needs `web` and `web-app` side by side; the remedy is then a longer, structured separator.

**Applied in the spec:** R-AUTHZ-026 (the project, project policies, project service accounts); R-AUTHZ-021 (`project` and
the name rule). Code: `internal/project` (key overlap), `authz` policy validation, `internal/auth/principal`
(`checkNewServiceAccount`), `internal/repository` (create), migration trigger `AI003`.

### Q-AUTHZ-177 · What a project administrator may do with service accounts and their tokens

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-AUTHZ-169 gives project administrators the creation, disabling and deletion of project service accounts and the
issue and revocation of their tokens. Open: which of the two switches gates it, what a token they issue may be, and what
stays possible when a switch is off.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `managePolicies` gates what widens; narrowing stays open (chosen) | Creating and enabling an account, issuing a token: `managePolicies`. Disabling, deleting, revoking tokens, changing the description, reading: administration only. A token a project administrator issues is never non-expiring (`Admin: false` of the token service), lives at most as long as the installation's maximum for service-account tokens (`auth.tokens.sat.max_ttl` and its runtime setting, R-AUTH-040), has `admin: false` and no `system` item (422 `invalid_scope`); `inherit`, repository grants and an `endpoints` binding are allowed | An account is the addressee of grants, so it belongs to the grants side; what only reduces is never blocked; the token rules need no new setting | A project with `managePolicies` off cannot onboard a partner |
| (b) A third switch `manageAccounts` | Its own switch | Finest control | A third privilege the owner did not ask for, in every UI, API and test |
| (c) No switch, every administrator | Simplest | None to explain | An administrator the installation allowed to read only creates credentials |
| (d) Capabilities in the scope allowed | Tokens may carry `system` items | Flexible | A project administrator could mint a credential for management operations the account's grants never gave |

**Choice:** (a).

**Rationale:** the grants of the account are the project's policies, which `managePolicies` governs; an account without a
switch to create it is rarely wanted, and a switch that can be turned off must not trap what exists: a stolen
credential is revoked, an account removed, whatever the switches say. The scope rules mirror the derivation rule of
R-AUTH-027 (a token never carries more than its owner holds): the account holds repository rights only. A recent
authentication is required of a session that issues a token (R-API-007). The development agent revisits the single
switch when an installation wants to let a team issue tokens but not create accounts.

**Applied in the spec:** R-AUTHZ-026 (project service accounts, the table of operations), R-AUTH-020, R-AUTH-027. Amended by
[Q-AUTHZ-428](#q-authz-428--an-external-caller-issues-no-credential-that-reads-as-internal): an external Owner issues no token.

### Q-AUTHZ-178 · A virtual repository of a project administrator stays inside the project

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a project administrator with `manageRepositories` creates virtual repositories (Q-AUTHZ-173). Members and the
deploy target are rows of the virtual repository (R-REPO-017). Content is decided on the member, never on the virtual
repository (R-AUTHZ-009), so a foreign member cannot be read through it by someone who may not read it, and a write
through the virtual repository needs `deploy` on the target. Open: may a project's virtual repository contain repositories
the project does not own, or write into one?

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Members and deploy target of a project administrator's write must be project repositories, the members already stored excepted (chosen) | A write by a project administrator without `repositories:write-config` adds only project repositories to the member list and sets a deploy target in the project: 422 `repository_outside_project`, for an unknown key the same. Members that an administrator of Quader placed stay when the list keeps them | A project can never reference what it cannot see; the answer is no oracle on other repositories; the shared public proxy stays an administrator's decision to add | A team that wants its virtual to include the shared `npmjs` proxy asks an administrator once, or creates its own remote (Q-AUTHZ-173) |
| (b) Any repository | Only the content decision limits | Teams compose freely | Existence of every repository key can be tested by a delegate; a member the delegate cannot see changes what the project's clients receive, and its shadowing check names it |
| (c) Any repository the project administrator may read | Reads are decided per member | Reasonable | A project administrator holds no read through its role; the member list would depend on grants that change |

**Choice:** (a).

**Rationale:** the check is one comparison per new member in the write transaction. An existing member outside the project
is never "new", so an administrator's composition survives edits by the project administrator (and cannot be extended by
it). The development agent revisits this when repository sharing between projects (P2) exists: a shared repository is then
a legitimate member.

**Applied in the spec:** R-AUTHZ-026 (the `manageRepositories` right), R-REPO-017 (note).

### Q-AUTHZ-179 · A repository that leaves a project leaves its policies inert

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded by [Q-REPO-217](repositories-and-proxy.md#q-repo-217--a-repository-moves-to-another-project-through-an-operation-of-its-own-and-only-while-nothing-of-its-project-names-it)**: a move is refused while a key selector of a project policy names the repository, so no project policy keeps a selector outside its project.

Context: project policies may select repositories of their project by key (R-AUTHZ-026). A key selector stores the
repository by ID. When the repository is unassigned or moved, the old project's policies still hold that selector.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The selector stays and covers nothing; the policy warns (chosen) | A project policy covers a repository only while the repository belongs to the policy's project (checked when the index is built). The stored selector stays; the read of the policy reports `selector_outside_project`; assigning the repository to the project again brings the grant back | One check in the build; nothing is deleted behind a project administrator's back; the revocation takes effect with the assignment's epoch on every replica; the policy's journal state is unchanged | A moved-away repository's grants come back if it returns to the old project |
| (b) The assignment deletes such selectors | The write edits the project's policies | The state is explicit | An assignment (by a repository-admin) silently edits another delegate's policies, and each edited policy must be journaled |
| (c) Unassigning is refused while a project policy selects it by key | 409 | Explicit | A repository cannot leave a project without first editing its policies, by a delegate who may be gone |

**Choice:** (a).

**Rationale:** it is the behaviour of a selector whose repository is deleted (R-AUTHZ-004: the policy stays and reports
itself inert), applied to a repository that merely left the project, and it fails closed. Pattern and class selectors need
no case: they are evaluated against the project's repositories only. The development agent revisits it if the return of a
grant after a move back proves surprising; the remedy is then (b) with a journaled edit.

**Applied in the spec:** R-AUTHZ-026 (project policies), R-AUTHZ-021 (warnings).

### Q-AUTHZ-180 · A declaration admits project administrators in a form of its own, and the handler narrows

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by [Q-AUTHZ-208](#q-authz-208--four-project-roles-reader-developer-maintainer-owner) and [Q-REPO-212](repositories-and-proxy.md#q-repo-212--a-repository-is-addressed-inside-its-project-and-no-repository-is-shared)**: the declaration names the project from the path and the least role (`project: path.projectKey`, `projectRole`), and the shared step narrows to that project itself.

Context: the shared authorization step decides every operation from its `x-quader-permission` declaration (R-API-008). A
project administrator holds no capability, and which project an operation addresses is often known only to the handler
(a service account's name, a repository key in a body). Open: how the document says "capability X, or administrator of
the addressed project".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `{permission: <cap>, projectAdmin: <right>}` and a narrowing helper (chosen) | The step admits a holder of the capability, or a caller that administers at least one project, whatever the declared right (`any`, `managePolicies`, `manageRepositories`; see the amendment below); the handler narrows with `requireProject`, `requireProjectOfRepository` or `delegatedScope`. The capability is asked as a question first, so a project administrator causes no denial event | The document says it; the contract tests and the UI read the declaration; a refused caller is refused before any lookup; no handler forgets the first check | The step is coarse: a project administrator of `web` passes the step for an operation on `docs` and is refused by the handler (404) |
| (b) `authenticated: true` and a handler check | As `createServiceAccountToken` does | No new form | The document no longer says who may call; a forgotten check is an open operation |
| (c) A resolver in the step per operation | The step names the project source (`path.key`, a lookup of a repository's project) | Exact | A source for each case (body, a service account's project) and a second lookup before the handler |

**Choice:** (a), [ADR-146](../decisions.md#adr-146--an-operation-admits-project-administrators-through-a-declaration-of-its-own).

**Rationale:** the existing forms stay as they are; a declaration with the new member is a superset of the capability
form, so a build that does not know the member refuses the document at start-up (`parseRequirement`). The refusal rules
(R-AUTHZ-016) are fixed in one place: unknown or not administered project 404, administered with the switch off 403
`project_switch_off`. The development agent revisits this when a third party-facing right needs a per-object source.

**Applied in the spec:** R-API-008 (the form), R-AUTHZ-026 (the table of operations). Code: `internal/api/v1/authorize.go`,
`project_scope.go`, `internal/authz/project.go`.

**Amendment (Decided by the development agent, 2026-11-02; it stands until the owner objects): the step asks for
administration, not for the right.** As first built, the step admitted a caller only if one of its projects held the
declared right. A caller whose only project had the switch off then got 403 `forbidden` ("The permission
identities:write is required."), while a caller that also administered another project with the switch on got 403
`project_switch_off` for the same request: the answer depended on projects the request did not address. Now the step
for `managePolicies` and `manageRepositories` admits every caller that administers at least one project (any right), as
`any` always did. The handler narrows: a project the caller does not administer answers 404 (a policy body naming one,
422 `unknown`, as before), the addressed project's switch off 403 `project_switch_off`, and every delegated
operation answers it from its narrowing helper. A caller that administers no project is still refused by the step with
the capability's 403 and its audit event. Revisit when an operation needs the right known before the handler runs.

### Q-AUTHZ-181 · /authz/me names the projects the caller administers

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by [Q-AUTHZ-207](#q-authz-207--a-user-or-group-is-a-member-of-a-project-with-a-role-and-the-role-grants-the-projects-repositories)**: `/authz/me` lists the caller's memberships with their roles, not the projects it administers with their switches.

Context: the UI shows the admin area from the capabilities of `GET /authz/me` (R-UI-040 ff.). A project administrator holds
none, yet needs the project screens.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A member `projects` (chosen) | `[{key, managePolicies, manageRepositories}]`, ordered by key, from the same index as the rest of the answer; `[]` for a caller that administers none and for a token without `admin: true` | One request; the epoch of the answer is the epoch of the projects; the screens hide actions whose switch is off | Another member of a stable answer |
| (b) The UI calls `GET /projects` | Reuse | No new member | Two requests that may answer on two indexes; a 403/404 probe decides navigation |

**Choice:** (a).

**Rationale:** navigation and action visibility need what the credential may exercise now, from the index that decides. The
development agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-022 (`GET /authz/me`), R-UI-041, R-AUTHZ-026.

### Q-AUTHZ-182 · How a project administrator finds the users and groups it names

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a project policy names users and groups. Listing them needs `identities:read`, which a project administrator does
not hold, and giving it would expose every identity, e-mail address and membership of the installation.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A lookup bounded to the project administrator's need (chosen) | `GET /projects/{key}/principals?q=&kind=&limit=`: active users, groups and service accounts whose name or a word of it starts with `q` (2 characters at least), at most 20; the kind, the name, the reference, and for a user its display name, ID and avatar path; for `identities:read` or an Owner of the project | Names are found by what the administrator knows; no e-mail address, status, origin or sign-in time leaves; cheap | Names, usernames and display names of users and the names of groups can be enumerated by prefix (H-392) |
| (b) Free text in the policy form, no lookup | The administrator types a reference; an unknown one answers 422 `unknown_principal` | No new operation | The same enumeration through 422, without paging bound, and typing names blindly |
| (c) `identities:read` for project administrators | Full lists | Simple | Every identity of the installation, with e-mail, visible to every team lead |

**Choice:** (a). Besides it, a project administrator reads: the project, its administrators, its policies, the full
configuration of its repositories, its service accounts and their tokens' metadata. Nothing else of the global data.

**Revised on 2026-11-18** (the owner's W-12, [api-and-ui.md](api-and-ui.md) Q-API-336, R-API-077): the field that names a principal
shows each match with its avatar, its display name and its username (R-UI-150), so the lookup answers a user's display name, its ID
(the seed of the generated avatar) and the path of its uploaded avatar besides the kind and the name; a user is also matched by a
word of its display name or of its username, a group by a word of its name. It offers the project's own service accounts, which the
Owner lists anyway, and to a holder of `identities:read` the instance-wide ones, which that capability lists anyway. It never offers
a disabled principal, the local administrator or an auto-join group, which a project neither takes as a member nor names in a policy.
The callers, the minimum of 2 characters, the limit of 20 and the rate limit are unchanged. This widens what H-392 describes: the
display names of the installation's users are now readable by prefix to every Owner of a project. The e-mail address, the status, the
origin and the sign-in times stay with `identities:read`.

**Rationale:** the question is "which principals exist" for the grant it is about to write, not "who is who". The
development agent revisits it when the identity provider's directory can answer the lookup (the IdP then owns the answer).

**Applied in the spec:** R-AUTHZ-026 (the API table, the right table); [api-and-ui.md](api-and-ui.md) R-API-077. Gap: [H-392](#h-392--a-project-administrator-can-enumerate-user-and-group-names).

### Q-AUTHZ-183 · Who administers a project and through which credentials

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-AUTHZ-026 says "users and groups". Open: whether a service account or a CI mapping may administer, and whether
a token exercises the right.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Users and groups; sessions and `admin: true` tokens (chosen) | A project administrator is a user, or a member of a listed group (group memberships as the authentication stage resolved them). A service account, a CI mapping, `anonymous` and `authenticated` are refused (422; trigger `AI001`). A token exercises the right only with `admin: true`, as it exercises a system role (R-AUTHZ-010) | A machine never administers, so a stolen CI or service-account token changes no grant; a token narrowed to repository rights stays narrow | A script that administers a project needs an `admin: true` token of a user |
| (b) Any principal | Service accounts too | Automation | A credential that grants rights to itself |
| (c) Every token of the user | Tokens inherit | Convenient | A narrowed token could still administer |

**Choice:** (a).

**Rationale:** one rule for system roles and project rights keeps the token model whole (R-AUTHZ-013). The group
memberships come from the identity provider as for roles; whoever controls the group controls the project (H-394).

**Applied in the spec:** R-AUTHZ-026, R-AUTHZ-013 (no change).

### Q-AUTHZ-184 · The repository operations of a project administrator

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded by [Q-REPO-212](repositories-and-proxy.md#q-repo-212--a-repository-is-addressed-inside-its-project-and-no-repository-is-shared)**: the repository operations are addressed under the project (`/api/v1/projects/{projectKey}/repositories/{repoKey}…`), option (b).

Context: `repositories:write-config` and `repositories:read-config` are installation-wide capabilities. A project
administrator needs their effect on its repositories only: create, read the whole document, change, delete, test the
upstream, and see them in listings.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The same operations, narrowed by the handler (chosen) | `POST /repositories` names `project`; replace, patch, delete and the two upstream tests act on repositories whose project the caller administers with `manageRepositories` (404 otherwise, as for a repository the caller may not see); listings show the project's repositories with the full document; the read of one returns the full document to its project's administrators | No second family of routes; the answers of an outside repository do not differ from an unknown one | The handler of each operation carries the narrowing |
| (b) A project-scoped route family (`/projects/{key}/repositories…`) | Separate paths | Obvious | A second set of every repository operation, and two documents for one repository |

**Choice:** (a). A repository that moves out of the project while a project administrator edits it answers 404 on the
next request, because the decision is made on the request's index. The `project` of an existing repository is read-only
on replace and patch.

**Rationale:** the repository model stays one. The development agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-026 (table of operations), R-REPO-009 (permission row).

### Q-AUTHZ-185 · Versions, delete order, the epoch and the journal of project writes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the project's `version` is its ETag (R-API-012); deleting a project cascades to policies; every write notifies an
area; project events take access away.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The version covers the fields of the PUT; the delete removes the policies first through the policy store; project writes carry the epoch; removals are journaled (chosen) | `version` moves with display name, description and the two switches, not with administrators or assignments. `DELETE` counts repositories and accounts under the project's row lock, deletes each policy through `authz.Service` (audit and journal as for any policy deletion), then the project; the foreign keys are the safety net. Every write answers `Quader-Authz-Epoch`. `authz.project.updated` (a switch turned off), `.deleted`, `.admin_removed` and `.repository_unassigned` are flagged `journal: revocation`; a move is an unassignment and an assignment in one transaction | A stale `PUT` fails only for the fields it overwrites; every revocation is journaled; the policy deletions are in the audit log | A delete of a project with many policies is many events |
| (b) The version moves with every write | Any change moves the tag | Simplest | Adding an administrator makes the next `PUT` of the switches fail with 412 for no reason of its own |
| (c) Rely on the cascade | `ON DELETE CASCADE` only | Less code | The deletions are neither audited nor journaled, so a restore brings the policies back |

**Choice:** (a).

**Rationale:** the ETag protects the switches (R-AUTHZ-026); the journal exists so that a restore does not undo a
revocation (R-AUTHZ-031). The replay rules are in R-HA-054 and R-AUTHZ-031. The development agent records no revisit
condition.

**Applied in the spec:** R-AUTHZ-026, R-AUTHZ-029, R-AUTHZ-031, R-HA-054 (table rows).

### Q-AUTHZ-186 · The project of a policy is fixed at creation

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-AUTHZ-021 says the project of a policy is fixed at creation and gives no answer for a `PUT` or a merge patch
that carries another `project` (or none) for an existing policy. A project policy's entries are in
`authz_project_policy_entry`, a global policy's in `authz_policy_entry` (Q-AUTHZ-174), so a change of project is a move
between tables.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Immutable; a change is 422 `immutable` at `/project` (chosen) | The service compares the requested project with the stored one before it applies the rules of the new project, in the write transaction again under the row lock; the merge patch is refused by the handler's immutability check, as a changed `name` is | The same answer as for `name`; no window in which the entries sit in the wrong table; a delegate cannot widen a project policy into a global one | A team that wants to hand a policy to another project writes a new one and deletes the old |
| (b) A `PUT` may move the policy | The entries move between the tables | One call | The move is a revocation and a grant in one write, journaled as an update with two projects; a project administrator would write into a project it was not administering when the policy was read |
| (c) Immutable, refused with 409 | A conflict, not a validation error | None | The state is not in conflict, the input is invalid |

**Choice:** (a).

**Rationale:** the project decides which table holds the grants, which repositories the policy covers and who may write it;
none of these may change under a delegate. The development agent revisits it when a hand-over of a policy between
projects is asked for; the remedy is then an explicit operation, not a change of the member.

**Applied in the spec:** R-AUTHZ-021 (the members), R-AUTHZ-026 (project policies). Code: `Service.Update`,
`PatchPermissionPolicy` (`internal/authz/store.go`, `internal/api/v1/authz_api.go`).

### Q-AUTHZ-187 · What a project administrator sees and is refused on the policy operations

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by [Q-REPO-212](repositories-and-proxy.md#q-repo-212--a-repository-is-addressed-inside-its-project-and-no-repository-is-shared) and [Q-AUTHZ-209](#q-authz-209--a-projects-policies-and-service-accounts-are-named-within-the-project-administrators-keep-instance-wide-ones)**: a project's policies are addressed under the project, so the step narrows to the path's project and no list needs `project=`.

Context: the policy operations declare `policies:read` or `policies:write` and `projectAdmin` (Q-AUTHZ-180); the shared
step admits a caller that administers any project with the right, and the handler must narrow to the project the request
names. The document gives no `404` for the list, and the contract page names a few cases only.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Narrow in the handler; the answer never tells a foreign project from an unknown one (chosen) | List without `project=<key>`: 403 `forbidden`; with a project the caller does not administer or that does not exist: 403 `forbidden`. Get of a global policy or of another project's policy: 404. Replace, patch, delete of another project's policy: 404; of a global policy: 403. Create and validate with a project the caller does not administer or that does not exist: 422 `unknown_project` at `/project`; without a project: 403. A switch that is off: 403 `project_switch_off` | Every refusal is in the document today; no answer tells whether a project or a policy outside the caller's reach exists, except that a write of a global policy is 403 (the declaration already told the caller that policies exist) | A project administrator sees 403, not 404, on the list of a project it does not administer |
| (b) 404 for the list of a foreign project | As for a single policy | One rule for "not yours" | The list operation documents no 404; adding one regenerates the TypeScript types another package owns |
| (c) The policy service decides on the caller | `Service` takes the caller's projects | One place | The service becomes caller-aware for one kind of caller; the validation (`Validate`) is also a read for others |

**Choice:** (a).

**Rationale:** the handler already holds the request's index through `delegatedScope`, and the service stays a function of
its input. A caller that administers no project with the switch is refused at the declaration with `forbidden`; the
handler's `project_switch_off` is therefore reachable only for a caller that administers another project with the switch
on, which is the case that needs the explanation. The development agent revisits (b) when the list gains a `404` for
another reason.

**Applied in the spec:** R-AUTHZ-021 (operations table), R-AUTHZ-026. Code: `narrowPolicyList`, `narrowPolicyRead`,
`narrowPolicyWrite`, `narrowPolicyWriteOf`, `narrowPolicyValidate` in `internal/api/v1/authz_api.go`.

### Q-AUTHZ-188 · A project policy that names anonymous or authenticated is a principal outside the project

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded by [Q-AUTHZ-279](#q-authz-279--a-policy-entry-a-binding-a-membership-or-an-owner-record-that-names-anonymous-or-authenticated-is-refused)**: no policy, global or of a project, names `anonymous` or `authenticated`; both answer 422 `principal_not_allowed`.

Context: R-AUTHZ-026 says a project policy never grants to `anonymous` or `authenticated` and names no code. The existing
codes of the entry rules are `anonymous_write_action` and `authenticated_write_action`, which refuse an action beyond `read`,
not the principal.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `principal_outside_project` at `/entries/<i>/principal` (chosen) | The same code as a service account of another project: the principal is not one the project may name | No new code; one rule for "who a project may name"; the entry is refused before its actions are looked at | The name suggests a project, not a built-in principal |
| (b) The existing write-action codes | `read` only entries would pass | None | The refusal is the principal, whatever the action |
| (c) A new code | `principal_not_allowed` | Exact | A new code in the registry and the document for one rule |

**Choice:** (a).

**Rationale:** the rule is "a project policy grants to users, groups, service accounts of its project or global ones, and CI
mappings"; every entry outside that set is a principal outside the project. The development agent revisits it with the
projects' anonymous access (IAM-062, P2), which would lift the rule.

**Applied in the spec:** R-AUTHZ-026 (project policies), R-AUTHZ-030. Code: `Service.projectRule`
(`internal/authz/validate.go`).

### Q-AUTHZ-191 · An assignment moves the repository's configuration version and tells both areas

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the project is a member of the repository's document (`project`), and the assignment writes `repositories.project_id`.
R-AUTHZ-026 names the two change areas an assignment notifies and says nothing of the repository's `config_version`, its ETag
(R-API-012) and the version a cache keyed by it compares (Q-NUGET-94).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The assignment moves `config_version` and notifies `repo_config` with op `updated` (chosen) | The statement that sets `project_id` also does `config_version = config_version + 1`; the `repo_config` payload is the repository package's own (`id`, `key`, `op`, `version`) | A client that read the repository before the assignment gets 412 on a write and no 304 for a document that has another `project`; replicas refresh their snapshot of repositories (which carries `project_id`) the way they do for any change | Caches keyed by the version drop the repository's entries of older versions on an assignment, which is rare |
| (b) The assignment leaves `config_version` | Only `project_id` changes | No cache drop | The ETag of the document stays while the document changes; a conditional GET answers 304 for a stale `project` |
| (c) A version of its own for the project member | A second revision column | Precise | A second ETag on one resource |

**Choice:** (a). The op is `updated`: the repository package's vocabulary is the event names without `repository.`, and the
only ops with a meaning of their own are `deleting` and `deleted`.

**Rationale:** correctness of the conditional requests outweighs one cache refill on a rare, administrator-only write. The
development agent revisits it when the repository package gives assignments an op of their own.

**Applied in the spec:** R-AUTHZ-026 (assignment); code in `internal/project` and `ProjectAssignRepository`.

### Q-AUTHZ-192 · A project delete is not one transaction

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-AUTHZ-185 deletes the policies one by one through the policy store so that each deletion is audited and journaled,
then the project. The policy store opens a transaction of its own per deletion.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read and refuse first, delete the policies, then one closing transaction that locks, counts again and deletes the project (chosen) | A read refuses an unknown project, a stale `If-Match` and a project that is not empty before any policy is touched; the closing transaction repeats the checks under the project's row lock, and a policy created meanwhile sends the delete round again (three rounds at most) | Uses the policy store unchanged; a refused delete deletes nothing in every case a client can cause; the foreign keys of repositories and service accounts remain the safety net | A failure between the policy deletions and the closing transaction (a crash, a repository assigned in the gap) leaves a project without some of its policies |
| (b) A policy-store method on the caller's transaction | One transaction | Atomic | A change in the policy store, which another work package owns |
| (c) Rely on the cascade | `ON DELETE CASCADE` only | Less code | Q-AUTHZ-185 (c): unaudited, unjournaled deletions |

**Choice:** (a).

**Rationale:** every refusal a client can provoke comes before the first policy deletion; what is left is a crash or a race
in a window of milliseconds, and its result (a project with fewer policies than it had) takes access away and never grants.
The development agent revisits it when the policy store offers a deletion on the caller's transaction.

**Applied in the spec:** R-AUTHZ-026 (deleting a project).

### Q-AUTHZ-193 · What an administrator write that changes nothing does

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `PUT /projects/{key}/admins/{principalRef}` answers 201 or 200 (R-AUTHZ-026); assigning a repository to the project it
already belongs to answers success.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A no-op is not a write (chosen) | It records no audit event, notifies no area and moves no epoch; it answers the current `Quader-Authz-Epoch`, so that a client that waits for the epoch of its request does not wait for a change that never comes | The audit log holds changes only; an idempotent client is not punished | The header of a no-op is the epoch of the last change, not of the request |
| (b) A no-op records an event and raises the epoch | Every call is an event | Every call visible | Noise; a retry loop floods the log and invalidates the indexes of every replica |

**Choice:** (a). A user or group named in the reference is read in the transaction of the write, not from the principal
store's cache: the answer is the one the write commits against.

**Rationale:** the audit log and the change log exist for changes (R-AUTHZ-029, R-AUTHZ-028).

**Applied in the spec:** R-AUTHZ-026 (API table).

### Q-AUTHZ-194 · Project creation is serialised, and the overlap rule reads one state

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded by [Q-AUTHZ-209](#q-authz-209--a-projects-policies-and-service-accounts-are-named-within-the-project-administrators-keep-instance-wide-ones)**: no overlap rule between project keys and names is left, so the unique key is the only check of a creation.

Context: the overlap rule of Q-AUTHZ-176 compares a new key with every other key and with the names of global service
accounts; two creates of `web` and `web-app` would each pass it against the state the other has not committed.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An advisory lock on the key space (chosen) | Every create takes the transaction-scoped configuration lock of its own object type (`cluster.ConfigProjects`, R-ARCH-017) before it checks the rule | Exactly one of two overlapping creates wins, whichever replica answers; no schema change | Creates of projects queue behind each other, a rare administrator write |
| (b) A database constraint | An exclusion constraint on the key prefix | Declarative | It cannot express the rule against service account names; a schema change |
| (c) Check without a lock | The state of the read | Simplest | The race |

**Choice:** (a), retired with the overlap rule by Q-AUTHZ-209; the lock number 3 is never reused.

**Rationale:** project creation is rare and administrator-only, so the queue costs nothing.

**Applied in the spec:** R-AUTHZ-026 (the key rule). Its gap H-399 closed with the rule.

### Q-AUTHZ-195 · What a project administrator gets for a request that names no project it may use

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by [Q-REPO-212](repositories-and-proxy.md#q-repo-212--a-repository-is-addressed-inside-its-project-and-no-repository-is-shared) and [Q-AUTHZ-208](#q-authz-208--four-project-roles-reader-developer-maintainer-owner)**: every request below a project names it in the path, and the switches and `project_switch_off` are gone.

Context: the shared step admits a project administrator to an operation by capability or by a project right; the handler narrows. Open: the answer when the request names no project (a create without `project`, a list of service accounts without `project=`), and the order of the answers for a project that is unknown, unadministered or switched off.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 403 `forbidden` without a project; 404 for a project it does not administer; 403 `project_switch_off` for one it administers; one 403 for a token issue that is none of its business (chosen) | The caller learns what to send, never whether a foreign project, repository or account exists | No existence oracle; one rule for every operation of the family | A 403 where a 422 would also read well |
| (b) 422 for a missing project | A validation error | Reads like a form | A 422 is answered only after the caller's right is known; the same request from a caller without any right is a 403 |

**Choice:** (a).

**Rationale:** R-AUTHZ-016 asks for answers that do not tell what the caller may not see. The development agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-026 (the declaration paragraph). Code: `internal/api/v1/repositories_api.go`, `internal/api/v1/groups_api.go`, `internal/api/v1/tokens_api.go`, `internal/api/v1/upstream_api.go`.

### Q-AUTHZ-196 · The manage of a project administrator is decided from the administration, not from a grant per repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by [Q-AUTHZ-208](#q-authz-208--four-project-roles-reader-developer-maintainer-owner)**: `manage` on the project's repositories comes from the role of a Maintainer or an Owner, decided from the membership.

Context: the index materialised one grant `project:<key>` per project repository and administrator principal, keyed by the
principal ID of the administrator. The decision matches a grant for every principal of the request's set, and that set holds the
user, its groups and, for a service account, the account and its groups. So a global service account that is a member of an
administrator group held `manage` on every repository of the project through its tokens, and a user's token without
`admin: true` held it while `GET /authz/me` named no project for it. Both contradict [Q-AUTHZ-183](#q-authz-183--who-administers-a-project-and-through-which-credentials)
and R-AUTHZ-026 (a project is administered through a session or a token with `admin: true`, by users and groups).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Decide `manage` from the administration (chosen) | The index holds no grant for it. `manage` on a repository of a project is allowed when the subject administers that project by the rule of the three project questions (`projectInfo.administeredBy`: a user or a member of a listed group, a session or a token with `admin: true`); the decision names `project:<key>` as its source. The token's repository scope still applies, as for a grant | One rule for the questions and the decision, so they cannot disagree; no P×R grants, so the build and the index memory no longer grow with projects times repositories | `manage` is no entry of the grant map any more; the consumers go through the decision, which they did already |
| (b) Keep the grants and filter them in the decision | The decision skips a `project:` grant unless the subject administers | A smaller change | Two places hold the rule; the grants stay a trap for the next reader of the map |
| (c) Key the grants by credential | Grants for sessions only | No change in the decision | A token with `admin: true` needs a second kind of grant; a group still expands |

**Choice:** (a).

**Rationale:** every consumer of `manage` (the decision, package ownership, cache invalidation, claims, the virtual shadow check,
`Effective`) asks the engine's decision, so none reads a grant directly; `ReadScope` and the read shapes look at `read` only,
which a project administrator never holds by this rule. The development agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-026 (the right table). Code: `internal/authz/decide.go` (`grantedBy`), `project.go`
(`administeredBy`, `administersRepo`, `ProjectsOn`), `index.go` (`addProjectAdminGrants` removed).

### Q-AUTHZ-197 · What a project administrator's policy list and validation tell about other objects

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a caller that holds `policies:read` only as a project administrator lists the policies of one project. The filters
`principal` and `repository` answered 422 for a name that does not exist and an empty list for one that does, so the filter tested
which principals and repositories exist; `expandGroups` (default on) tested the group memberships of any user; and a project
service account of another project in a validated project policy answered `principal_outside_project` where a name that does not
exist answers `unknown_principal`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The same answer for what does not exist and what is not the caller's (chosen) | For a project administrator an unknown principal or repository in a filter answers 200 with an empty list, as one of another project does; the groups of a principal are not expanded, and `expandGroups=true` is 403 `forbidden`; another project's service account in a project policy answers `unknown_principal`. A caller that holds the capability keeps the 422 answers and `principal_outside_project` | No oracle for existence or membership; no new code | `expandGroups=true` is refused although the parameter exists |
| (b) Refuse the filters for a project administrator | 403 for `principal`, `repository`, `expandGroups` | Simplest to explain | The UI filters a project's policies by principal |
| (c) Leave it | The answers as they were | No work | Existence and membership tests for any user, group, repository and project account |

**Choice:** (a). The malformed reference stays 422 for every caller, as it tells nothing about existence.

**Rationale:** R-AUTHZ-016 asks for answers that do not tell what the caller may not see. The development agent records no
revisit condition.

**Applied in the spec:** R-AUTHZ-021 (the filters), R-AUTHZ-026 (the entries), and for package owners and reservations R-AUTHZ-019
([Q-AUTHZ-1140](#q-authz-1140--an-account-of-another-project-is-named-only-to-who-may-list-the-accounts)). **Built:**
`projectPolicyFilter` and `projectPolicyOpts` of [project_policies_api.go](../../internal/api/v1/project_policies_api.go) decide from who
asks and set `ListFilter.ProjectOwner` and `AsProjectOwner`; `projectRule` of [validate.go](../../internal/authz/validate.go) and
`principalFilter` of [policy_list.go](../../internal/authz/policy_list.go) answer. Tests: `TestR_AUTHZ_026_WhoWritesAProjectsPolicyDecidesWhatTheAnswerTells`
(unit), `TestR_AUTHZ_026_AnOwnerWritesThePoliciesOfItsProject` (integration, `authz`).

### Q-AUTHZ-198 · A project service account outside its project is refused in every path and skipped by the build

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: [Q-AUTHZ-175](#q-authz-175--a-project-service-account-is-granted-by-its-projects-policies-only) refuses a project service account as a group member (trigger `AI002`), as a role binding and as an entry of a global policy or another project's policy, in the write. Two paths did not: the role bindings declared in `authz.role_bindings` (a `service_account` that belongs to a project), and the build, which compiled whatever the tables held.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refuse in the declaration and fail closed in the build (chosen) | The declaration is refused with `role_not_allowed` like the API; `BuildIndex` skips an entry of a global policy or of another project's policy that names a project service account, and a role binding of one, and logs each skip at error level. The two entry tables and the role binding table refuse such a row with SQLSTATE `AI005` (a trigger of the project work package); the writes map it to 422 `principal_outside_project` and `role_not_allowed`. The snapshot carries the account's project on each entry and binding row | A row that got there by SQL, by a rollout or by a restore grants nothing | A skip is a log line, not a metric (`BuildIndex` is a pure function without an engine) |
| (b) Write-time refusals only | The state before | No work | A row from another path grants the account |
| (c) A metric as well | A counter of skipped rows | Alertable | A registry in a pure function; the log carries the policy and the principal |

**Choice:** (a).

**Rationale:** skipping only removes rights, as for every row that cannot be compiled. The development agent revisits the log line when an installation needs to alert on it; the remedy is a counter on the engine's install step.

**Applied in the spec:** R-AUTHZ-026 (project service accounts). H-397 is closed by the trigger `AI005` ([Q-AUTHZ-203](#q-authz-203--the-migration-of-projects-is-expand-class-in-seven-steps-and-the-database-refuses-a-project-account-as-a-global-principal)), which refuses such a row from any writer, a replica of the previous release included. Code: `internal/authz/declared.go` (`resolveOne`, `declare`), `index.go`, `store.go` (`writeChildren`), `bindings.go`, `queries/authz.sql` (`AuthzBuildEntries`, `AuthzBuildBindings`).

### Q-AUTHZ-199 · A delegate's policy write is checked under the policy lock, and its project lookups run in the write's transaction

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the handler narrows a project administrator to the project of a stored policy before the write, and the write compared only the project of the body. A policy deleted and created again under the same name (a global one, or another project's) between the two was then rewritten or deleted by the delegate. And the project and account lookups of a policy write opened a transaction of their own per lookup, also once per entry of a listed page: a second connection per lookup, and a create racing a project delete reached the foreign key (500 instead of 422).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The delegate's project goes into the write; the lookups use the writer's queries (chosen) | `authz.AsDelegate(project)` is a write option of `Create`, `Update`, `Delete` and `Validate`; `Update` and `Delete` compare the stored policy's project with it after `AuthzLockPolicy` (a global policy 403, another project's 404). `Update` resolves inside its transaction, after the lock; `CreateIn` resolves on the caller's transaction; `Annotate` reads a page in one transaction. A foreign key violation on the insert is 422 `unknown_project` | No window between the narrowing and the write; one connection per write | `Update` holds its transaction while it validates |
| (b) Lock the project row as well | `FOR SHARE` on the project in every write | No FK window at all | A lock per policy write against the project service, which takes `FOR UPDATE`; the FK already refuses |
| (c) Leave it | The state before | No work | The race; a connection per lookup |

**Choice:** (a). The key of the project in the write option, not a flag. The same check serves a caller that is no delegate:
`authz.ExpectProject(project)` (nil for a global policy) makes `Update` and `Delete` answer 404 for a policy that does not belong to
the project, so the delete of a project, which removes the policies it listed by name and version, never removes a policy that was
deleted and created again under the same name in another project or as a global one.

**Rationale:** the rules of the service read the database, so the check under the lock is the same as the one in the handler on a state that cannot change under it. The development agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-026 (project policies). Gap: [H-396](../security/permissions.md#h-396--a-project-administrators-policy-write-is-decided-on-the-replicas-index) is unchanged (the index staleness). Code: `internal/authz/store.go` (`Update`, `Delete`, `delegateOwns`, `CreateIn`), `validate.go` (`WriteOption`, `txProjects`), `policy_list.go` (`Annotate`).

### Q-AUTHZ-200 · A global policy never takes a project's prefix, and a project policy names no auto-join group

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in part by [Q-AUTHZ-209](#q-authz-209--a-projects-policies-and-service-accounts-are-named-within-the-project-administrators-keep-instance-wide-ones)**: a global policy may take any name; the refusal of an auto-join group in a project policy stays.

Context: [Q-AUTHZ-176](#q-authz-176--names-of-a-project-are-prefixed-with-its-key-and-a-global-name-never-takes-a-project-prefix) promises "no oracle on global policy names" and refuses global service account names with a project's prefix, but a global policy could still be named `web-…`; a delegate's create of `web-x` then answered 409 `already_exists` for a global policy of that name. Separately, an auto-join group holds every user that signs in, so an entry for it in a project policy stands in for `authenticated`, which a project policy never names ([Q-AUTHZ-188](#q-authz-188--a-project-policy-that-names-anonymous-or-authenticated-is-a-principal-outside-the-project)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Reserve the prefix for new global policies; refuse auto-join groups in project policies, whatever the action (chosen) | A new global policy named `<key>-…` of an existing project is 422 `name_reserved_by_project` (create and validate; an update of a policy that already has such a name is left alone); an auto-join group in a project policy is 422 `principal_outside_project`, and the build skips such an entry should a group turn auto-join afterwards | One rule for the names of all three objects; `authenticated` and the auto-join group are treated alike | A global policy `web-…` that exists before the project `web` stays (superseded: Q-AUTHZ-209 names project policies `<projectKey>/<name>`, so no global name collides; H-405 closed) |
| (b) Correct the text of Q-AUTHZ-176 | Say that global policies are exempt | No code | The 409 oracle stays |
| (c) Refuse auto-join groups for write actions only | `read` stays open | Smaller change | `authenticated` is refused for read, so the group would be a way around it |

**Choice:** (a).

**Rationale:** the refusal of `authenticated` in a project policy is for a reason that holds for read as well: what a project grants it grants to people it named. The development agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-026 (project policies, entries), [Q-AUTHZ-176](#q-authz-176--names-of-a-project-are-prefixed-with-its-key-and-a-global-name-never-takes-a-project-prefix) (option (a) reads "a global service account or policy name"). Code: `internal/authz/validate.go` (`resolveProject`, `projectRule`), `index.go`, `queries/authz.sql` (`AuthzProjectKeyPrefixing`, `AuthzBuildEntries`).

### Q-AUTHZ-201 · A project administrator's refusals are audited as the denial of the capability

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a project administrator passes the shared step through the project declaration and is refused by the handler's narrowing (a project it does not administer, a switch that is off, a repository of another project). No layer audited that: the engine audits the capability checks and the decisions on repositories, and the refusals of the narrowing are neither.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The narrowing records the capability's denial (chosen) | A refusal of a narrowing asks the access for the operation's capability once more, as a caller that holds none; the engine answers and audits `authz.denied` as for any capability refusal (the dedup window, `audit.record_anonymous_denials`), with the permission, the reason and the credential | The rules of R-AUTHZ-029 apply unchanged; no new event type | The event names the capability, not the project |
| (b) A new event `authz.project.denied` | The project and the right in the details | More precise | A second event family for the same fact; the schema and the table of events grow |
| (c) Leave it | No event | No work | A delegate's probing of other projects leaves no trace |

**Choice:** (a).

**Rationale:** the refusal is a denied request like the other; its details are those of the capability. The project is in the request log. The development agent revisits it when an installation asks to filter the denials by project.
Revisited on 2026-11-28: the details also carry `project`, the project the operation names, so denials can be filtered per project;
the subject and the deduplication stay those of the capability, and the 404 of a hidden token records the same event.

**Applied in the spec:** R-AUTHZ-029 (the denied events). Code: `internal/api/v1/project_scope.go` (`DelegatedScope.noteRefusal`, `refuseProject`), `authz_api.go`.

### Q-AUTHZ-202 · A read of a project is never answered with 304

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the ETag of a project is its `version` (R-API-012), which by Q-AUTHZ-185 moves with the fields a `PUT` replaces and not
with administrators or assignments. The body of `GET /projects/{key}` holds administrators and counts, so a client that sent the
tag as `If-None-Match` got `304` for a body that had changed.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The read does not honour `If-None-Match` and always answers the whole body; the tag stays for `If-Match` (chosen) | `getProject` has no 304 response and no `If-None-Match` parameter in the OpenAPI description; the `ETag` header is still sent | A client can never hold a stale body behind a valid tag; the `PUT` precondition keeps its meaning (version) | A project read is never cheaper than the body, which is small |
| (b) A validator that covers the whole body | A second tag derived from the body (or a counter that every administrator change and assignment moves) | Conditional reads work | Either a second tag next to `version`, which a client must not confuse with the `If-Match` one, or the version moves with administrators, which Q-AUTHZ-185 (b) rejects |

**Choice:** (a).

**Rationale:** a project is read by a few administrators and the UI; saving a small body is not worth a second validator.
Revisit when a client polls the project at a rate where the body matters.

**Applied in the spec:** R-AUTHZ-026 (the read). Code: `internal/api/v1/projects_api.go`, `api/openapi.yaml`.

### Q-AUTHZ-203 · The migration of projects is expand-class in seven steps, and the database refuses a project account as a global principal

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: migration 00019 (not released when this was decided) built indexes and a unique constraint on existing tables inside
one transaction and added the foreign keys already valid, against R-HA-018's expand class. Q-AUTHZ-175 also left the refusal of a
project service account as the principal of a role binding or of a global entry to the code alone.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Seven steps: tables, columns, triggers and the foreign keys `NOT VALID` (00019); one `CREATE INDEX CONCURRENTLY` step per index (00020 to 00023); the unique constraint from its index, the entry table and the guards (00024); `VALIDATE CONSTRAINT` (00025) (chosen) | The step shape of R-HA-018: no scan under a long lock, every step idempotent or transactional | The lock on `repositories`, `service_account` and `authz_policy` is short at every step; a failed index build leaves an `INVALID` index the runner drops | Seven files for one feature; the composite foreign key waits for the unique constraint, so the entry table is created in 00024 |
| (b) Keep one file | As before | One file | A rollout blocks writes of repositories while an index is built and a foreign key validated |
| (c) Leave the unique constraint inline | `ADD CONSTRAINT ... UNIQUE` | Fewer steps | It builds the index under `ACCESS EXCLUSIVE` on `authz_policy` |

The guard of Q-AUTHZ-175 is a trigger function with SQLSTATE `AI005`: a project service account is refused as the principal of
`authz_role_binding` and of `authz_policy_entry`, and as the principal of an `authz_project_policy_entry` of another project's
policy. A global service account and the project's own accounts pass. The API answers 422 before it gets there.

**Choice:** (a), with the guard.

**Rationale:** a rolling upgrade must not hold writes (R-HA-018), and the rule that keeps a delegate's account inside its project
should not depend on one code path. The development agent records no revisit condition.

**Applied in the spec:** R-HA-018 (no text change), R-AUTHZ-026 (data model). Code: `internal/meta/postgres/migrations/00019_projects.sql`
to `00025_projects_validate.sql`; the guards are listed in [database.md](../developer/database.md#projects-tables-00019-to-00025).

### Q-AUTHZ-204 · A project delete passes the version it read as the If-Match of each policy deletion

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the delete (Q-AUTHZ-192) removed the policies of a project by name, with a blind write. A policy deleted by someone else
after the first read, and a global policy created under the freed name, would have been removed in its place.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The deletion carries the version read (chosen) | `ProjectPolicyNames` returns name and version; a `412` from the policy store marks the round as changed and the delete reads again (three rounds at most); a `404` is skipped | Closes the window in every case where the versions differ; no change to the policy store | A global policy at the same version as the project policy it replaced is still removed (H-407) |
| (b) A store method that deletes by id or by project | `Delete(name, project)` | Closes it fully | A change in the policy store, which another work package owns |
| (c) Keep the blind write | As before | Nothing | A global policy can be removed by a project delete |

**Choice:** (a).

**Rationale:** it removes the window for every policy that was edited and for every case where the global policy differs in
version, without touching the store. Since [Q-AUTHZ-199](#q-authz-199--a-delegates-policy-write-is-checked-under-the-policy-lock-and-its-project-lookups-run-in-the-writes-transaction) the deletion also names the project
(`authz.ExpectProject`), which closes the last case, a never-edited policy replaced at version 1 (formerly H-407).

**Applied in the spec:** R-AUTHZ-026 (deleting a project). Code: `internal/project/crud.go` (`Delete`); test
`TestR_AUTHZ_026_DeleteSparesAGlobalPolicyOfTheSameName` (versions 1 and 2).

### Q-AUTHZ-205 · An assignment names the owner it expects, and the write compares it under its locks

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded by [Q-REPO-217](repositories-and-proxy.md#q-repo-217--a-repository-moves-to-another-project-through-an-operation-of-its-own-and-only-while-nothing-of-its-project-names-it)**: assignment and unassignment are gone; a repository changes project only through the move, which names its source in the path and its target in the body.

Context: a move (`?move=true`) took the repository from whichever project held it. The project dialog reads the owners right
before the assignments and asks when one changed, which leaves the window between that read and the request: another
administrator's move could be overwritten by a move the person agreed to for a different owner.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Query parameter `from` on the assignment, compared under the locks (chosen) | `?from=<key>` names the expected owner, `?from=` none; absent: no expectation. A different owner answers 409 `project_owner_changed` with `currentProject` | No new operation or body; an old client keeps working; the comparison uses the owner read after the project locks, so it is the state the write acts on | The client has to send it to be protected |
| (b) `If-Match` on the repository's `config_version` | The ETag of the repository document guards the move | One mechanism for all repository writes | The version moves with every configuration change, so an unrelated edit refuses a move that is still right; the assignment is exempt from `If-Match` by design (Q-AUTHZ-191) |
| (c) `move=<key>` instead of `move=true` | The value of `move` is the owner moved from | One parameter | Breaks the boolean the API shipped; no way to say "expected unassigned" for a plain assignment |
| (d) Keep the UI-side re-read only | As before | Nothing | The window stays |

**Choice:** (a). The parameter is validated as a project key or empty (400 otherwise). The comparison runs in `Assign` after
`lockProjects` has taken the row locks of the projects involved and read the repository's project again, before the target is
loaded and before the no-op check: a repository that already belongs to the target still answers 409 for a wrong `from`.
When the owner changes between the first read and the locks, the existing 409 `repository_assigned` ("assigned by another
request meanwhile") is answered; `ProjectAssignRepository` still moves only from the owner it read. Nothing is written when
the answer is 409.

**Rationale:** the only state a move may rely on is the one read under the locks, and the caller's expectation is a fact about
that state, not about the document. An absent parameter keeps every existing client and script working. The dialog sends the
owner it read for every assignment, and on 409 `project_owner_changed` (or `repository_assigned`) reads the owners again and
asks about the owner that holds the repository now. Revisit when other repository writes (the document `PUT`, a delete) need
the same expectation, or when a client cannot be changed and needs the check made mandatory.

**Applied in the spec:** R-AUTHZ-026 (the assignment and the API table). Code: `internal/project/members.go` (`Assign`,
`expectOwner`), `internal/api/v1/projects_api.go`, `api/openapi.yaml` (`from`, `currentProject`), `internal/errs/codes.go`
(`project_owner_changed`), `web/src/app/features/projects/project-dialog.ts`; test
`TestR_AUTHZ_026_AssignNamesTheExpectedOwner`.

### Q-AUTHZ-206 · Every repository belongs to exactly one project

Status: **Decided by the owner on 2026-11-06.** Built.

Context: in the review of 2026-11-06 the owner expected repositories always to belong to a project; R-AUTHZ-026 made the
project optional ("at most one"), a frame for delegated administration beside repositories that belong to none. Quader is
pre-alpha: no installation runs and nobody uses it, and until the first stable release no change keeps an older version,
client or stored state working (owner, the same day; [CLAUDE.md](../../CLAUDE.md)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A built-in project per installation | Held by the system administrators, not deletable; a repository created without a project goes into it | A request that names no project still works | A project that is not a team's; it carries the idea of repositories that belong to everybody |
| (b) No built-in project (chosen) | A repository is created in a project and stays in one; `repositories.project_id` is required | The model is strict: a project holds its repositories, nothing belongs to everybody | A request that names no project is refused, which is intended |
| (c) Required in the UI only | The data model stays optional | Cheap | The API keeps creating repositories without a project: the rule is claimed, not held |

**Choice:** (b), the owner's. There are no shared repositories: a proxy of a public registry and a virtual repository are
repositories of one project like any other, and a virtual repository lists only repositories of its own project. How a
repository is addressed inside its project is
[Q-REPO-212](repositories-and-proxy.md#q-repo-212--a-repository-is-addressed-inside-its-project-and-no-repository-is-shared).

**Consequences:** the schema makes `project_id` required (changed in place, no migration path: no installation exists);
creating a repository names its project in the API and the UI; unassignment goes; a move to another project stays and
changes the repository's address, which contains its project (Q-REPO-212); deleting a project stays possible only when it
is empty; an administrator of Quader creates a repository in any project, a project administrator in its own.

**Applied in the spec:** R-AUTHZ-026 (the project, its repositories, deleting a project), R-AUTHZ-004 (selectors of a
project), R-AUTHZ-009; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-001, R-REPO-002, R-REPO-004,
R-REPO-009, R-REPO-013, R-REPO-017, R-REPO-021, R-REPO-060 (the move, [Q-REPO-217](repositories-and-proxy.md#q-repo-217--a-repository-moves-to-another-project-through-an-operation-of-its-own-and-only-while-nothing-of-its-project-names-it));
[storage.md](storage.md) R-STOR-003 (`project_id` required); [README.md](README.md) INV-5; [ADR-156](../decisions.md#adr-156--projects-own-their-repositories-members-hold-roles-names-are-scoped-to-the-project).

**Amended by the owner on 2026-11-20**, narrowly. Every repository still belongs to exactly one project, and no repository exists
without one; what option (a) offered and the owner refused, a built-in project as the place for repositories without a project, stays
refused. What is new is a built-in project of another kind: `upstream`, which holds only the repositories the product defines, one
remote repository per well-known public registry of the format catalog and the system repositories of the product's own work, and
which a virtual repository of any project may list ("Ich bin gerne bei Option B"; "die well-known Repos werden von uns gepflegt und
sind nicht löschbar"; the key: "Okay, lass uns upstream nehmen"). Nobody creates, moves, renames or deletes a repository in it, and
the project cannot be deleted. "There are no shared repositories" holds for every other project: a virtual repository lists the
repositories of its own project and of `upstream`, and of no other
([repositories-and-proxy.md](repositories-and-proxy.md) [Q-REPO-370](repositories-and-proxy.md#q-repo-370--a-built-in-project-upstream-holds-the-products-well-known-repositories),
[Q-REPO-371](repositories-and-proxy.md#q-repo-371--a-virtual-repository-lists-repositories-of-its-own-project-and-of-upstream)).
Applied in R-AUTHZ-026, R-AUTHZ-041, R-AUTHZ-009; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-017,
R-REPO-066 to R-REPO-074; [README.md](README.md) INV-5;
[ADR-209](../decisions.md#adr-209--the-built-in-project-upstream-holds-the-products-well-known-repositories-and-a-virtual-repository-may-list-them),
which amends ADR-156.

### Q-AUTHZ-207 · A user or group is a member of a project with a role, and the role grants the project's repositories

Status: **Decided by the owner on 2026-11-06.** Built.

Context: the owner expects a user to be in few projects and to choose among them. Quader has no notion of a user being in a
project: a project names only its administrators (R-AUTHZ-026), every other caller reaches a project's repositories through
permission policies, and the project filter of the top bar is offered to holders of `projects:read` and project
administrators only, so an ordinary user sees no project at all.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Explicit membership with a role (chosen) | Users and groups are members of a project with a role; the role grants access to the project's repositories; project policies stay for finer exceptions; the project administrator becomes the highest role | "Your projects" is a defined set, cheap to read; the common case needs no policy; the reference's model | Membership and roles join the policies in the authorization model |
| (b) Derived from policies | A user is in every project where any policy grants it something | No new concept | Opaque ("why do I see this project?"), costly to compute, and a global policy with `@any` puts everybody in every project |
| (c) Everybody sees every project | Selection by search only | Simple | No short list of one's own projects; every project name is visible to everybody |

**Choice:** (a), the owner's. The roles and what each grants are [Q-AUTHZ-208](#q-authz-208--four-project-roles-reader-developer-maintainer-owner).

**Applied in the spec:** R-AUTHZ-026 (members and roles), R-AUTHZ-001, R-AUTHZ-002 (the credentials that carry a
role), R-AUTHZ-013, R-AUTHZ-015 (the role as a source of actions), R-AUTHZ-022 (`/authz/me` lists memberships),
R-AUTHZ-024; [api-and-ui.md](api-and-ui.md) R-API-047, R-UI-041; the credentials are
[Q-AUTHZ-215](#q-authz-215--a-members-role-acts-through-its-session-and-personal-tokens-within-their-scope-and-service-accounts-are-not-members);
[ADR-156](../decisions.md#adr-156--projects-own-their-repositories-members-hold-roles-names-are-scoped-to-the-project).

### Q-AUTHZ-208 · Four project roles: Reader, Developer, Maintainer, Owner

Status: **Decided by the owner on 2026-11-06.** Built.

Context: a member of a project has a role ([Q-AUTHZ-207](#q-authz-207--a-user-or-group-is-a-member-of-a-project-with-a-role-and-the-role-grants-the-projects-repositories)).
The actions on a repository are `read`, `annotate`, `deploy`, `overwrite`, `delete` and `manage` (the action table of
R-AUTHZ-001); the administration of a project is its members, repositories, policies, service accounts and settings.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Three roles: Reader, Developer, Maintainer | Maintainer holds every action and the administration | Few roles | Who may delete versions may also change members |
| (b) Four roles: Reader, Developer, Maintainer, Owner (chosen) | Maintainer holds the content actions, Owner the administration | A release owner can delete versions without changing members | One role more |
| (c) The reference's five roles | Guest, Reporter, Developer, Maintainer, Owner | Familiar | A guest role has no meaning for a package store |

**Choice:** (b), the owner's. Each role holds what the role before it holds:

| Role | On every repository of the project | In the project |
|---|---|---|
| Reader | `read` | sees the project, its repositories and packages |
| Developer | `read`, `annotate`, `deploy` | |
| Maintainer | every action: also `overwrite`, `delete`, `manage` | |
| Owner | every action | members and their roles, repositories, permission policies, service accounts, settings; today's project administrator |

The Owner administers the project on its own (owner, the same day): it adds and removes members and changes their roles,
and nothing an administrator of Quader sets narrows that, so the two switches of today's project (`managePolicies`,
`manageRepositories`, R-AUTHZ-026) go. Creating and deleting a project stays with an administrator of Quader.

Outside the roles (owner, the same day): an administrator of Quader (`admin`) and an auditor (`auditor`) see every project, as
both hold `projects:read` today; an administrator of Quader creates projects and adds members with their roles, the first
Owner among them. The auditor
gets an instance-wide view of vulnerabilities to search and triage
([Q-UI-130](api-and-ui.md#q-ui-130--the-auditor-has-an-instance-wide-vulnerability-dashboard-under-your-work)).

**Applied in the spec:** R-AUTHZ-026 (the role table, the Owner's table, what others see, the declaration),
R-AUTHZ-031 (member changes in the journal); [api-and-ui.md](api-and-ui.md) R-API-008 (`projectRole`), R-API-047,
R-UI-041; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-009 to R-REPO-013, R-REPO-056;
[ci-federation.md](ci-federation.md) R-CI-019 (a Maintainer writes the project's CI mappings within its own rights since [Q-CI-97](ci-federation.md#q-ci-97--a-projects-maintainers-write-its-ci-mappings-within-their-own-rights)); the last Owner is
[Q-AUTHZ-360](#q-authz-360--an-installation-may-run-without-an-administrator-and-a-project-without-an-owner);
[ADR-156](../decisions.md#adr-156--projects-own-their-repositories-members-hold-roles-names-are-scoped-to-the-project).

### Q-AUTHZ-209 · A project's policies and service accounts are named within the project; administrators keep instance-wide ones

Status: **Decided by the owner on 2026-11-06.** Built.

Context: a project's permission policies and service accounts carry the project key as a prefix, because their names are unique
in the installation ([Q-AUTHZ-176](#q-authz-176--names-of-a-project-are-prefixed-with-its-key-and-a-global-name-never-takes-a-project-prefix));
the prefix needs overlap rules (`project_key_overlap`, `name_reserved_by_project`, H-399). A repository is now addressed inside
its project and its key is unique within it
([Q-REPO-212](repositories-and-proxy.md#q-repo-212--a-repository-is-addressed-inside-its-project-and-no-repository-is-shared)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Unique within the project, no prefix; instance-wide ones beside them (chosen) | A project's policy or service account is named within its project and addressed under it (`/api/v1/projects/<key>/service-accounts/<name>`, `…/policies/<name>`); an administrator of Quader still creates service accounts and policies of no project, with their tokens, addressed as today | One naming rule for everything a project holds; the prefix and its overlap checks go; instance-wide automation keeps its accounts | Every place that names such an account or policy says which project, or that it has none |
| (b) Keep the prefix | Names stay unique in the installation with `<key>-` | Less change | Two naming rules side by side: repositories per project, policies and accounts global |

**Choice:** (a), with the owner's addition: administrators keep issuing instance-wide service accounts and their tokens. A name
is unique among the objects of its project, and among those of no project; the same name may exist in two projects and once
instance-wide. Instance-wide listings show the project, or none, in a column; an audit event names the project with the name.

**Applied in the spec:** R-AUTHZ-021 (the names and routes of policies), R-AUTHZ-026 (project policies and service
accounts), R-AUTHZ-002 (the references `sa:<projectKey>/<name>`); [identity-and-authentication.md](identity-and-authentication.md)
R-AUTH-020; [api-and-ui.md](api-and-ui.md) R-API-031, R-API-033; the CI mappings of a project follow in
[Q-AUTHZ-214](#q-authz-214--a-projects-ci-mappings-are-named-within-the-project-like-its-policies-and-service-accounts);
Q-AUTHZ-176 is marked superseded; [ADR-156](../decisions.md#adr-156--projects-own-their-repositories-members-hold-roles-names-are-scoped-to-the-project).

### Q-AUTHZ-214 · A project's CI mappings are named within the project like its policies and service accounts

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the owner named a project's policies and service accounts within the project and removed their `<projectKey>-`
prefix ([Q-AUTHZ-209](#q-authz-209--a-projects-policies-and-service-accounts-are-named-within-the-project-administrators-keep-instance-wide-ones)).
The CI mappings of a project's tier `project:<projectKey>` are a third kind of named object of a project
([ci-federation.md](ci-federation.md) Q-CI-26): their names are unique per CI issuer, carry the same prefix, which the
create checks before the name is looked up (Q-CI-51), and are referenced as `ci:<issuer>/<name>`. The owner's decision does
not name them. The prefix and its overlap checks (`project_key_overlap`, `project_prefix_required`) can only go when no
object of a project keeps a prefixed name.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Named within the project (chosen) | A mapping of the tier `project:<projectKey>` is unique per issuer within that tier, has no prefix, is referenced as `ci:<issuer>/<projectKey>/<name>` and stored as `<projectKey>/<name>`; a mapping of the system tier stays `ci:<issuer>/<name>` | One naming rule for everything a project holds; the prefix, its check before the lookup and every overlap rule go; two projects can both have a mapping `release` | A reference has three parts in a project's tier and two in the system tier |
| (b) Keep the prefix for CI mappings only | As today | No change to the CI references | The overlap rule between project keys and names stays alive for one kind of object; an Owner names policies and accounts one way and mappings another |
| (c) Unique per issuer, no prefix, no project in the reference | `ci:<issuer>/<name>` for every tier | Short references | Two projects cannot both name a mapping `release`, and a name taken by one project tells another that it exists, which is what the prefix was introduced to avoid |

**Choice:** (a). [Q-CI-26](ci-federation.md#q-ci-26--project-administrators-manage-the-ci-mappings-of-their-project) is
superseded in part.

**Rationale:** the prefix existed to keep names unique per issuer across projects without a coordination step (Q-CI-26).
The same reason led the owner to name policies and accounts within the project; keeping the prefix for mappings would keep
the overlap rule, its lock and its gaps (H-399) for one kind of object. The project is already part of a mapping's identity
(its tier and `project_id`), so the reference only says what the row says. The development agent would revisit this if
mappings had to move between projects (then a stored name that carries the project is wrong, as for repositories), or if a
consumer of principal references (the explanation trace, the Bastion's feed) could not take a third part.

**Applied in the spec:** R-AUTHZ-002 (the reference table), R-AUTHZ-026 (the project's objects);
[ci-federation.md](ci-federation.md) R-CI-007, R-CI-009, R-CI-019, R-CI-020 (names and references), Q-CI-26 and Q-CI-51
(marked); [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-016, R-AUTH-033 (the rendered name).

### Q-AUTHZ-215 · A member's role acts through its session and personal tokens within their scope, and service accounts are not members

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a user or group is a member of a project with a role
([Q-AUTHZ-207](#q-authz-207--a-user-or-group-is-a-member-of-a-project-with-a-role-and-the-role-grants-the-projects-repositories),
[Q-AUTHZ-208](#q-authz-208--four-project-roles-reader-developer-maintainer-owner)). Open is which credentials carry the
role. Today a grant reaches every credential of its principal and the token's scope narrows it (R-AUTHZ-013); a project
administrator exercised its administration only through a UI session or a token with `admin: true`, as a system role is
([Q-AUTHZ-183](#q-authz-183--who-administers-a-project-and-through-which-credentials)); a project service account is kept
out of groups and system roles so that no broad grant reaches it
([Q-AUTHZ-175](#q-authz-175--a-project-service-account-is-granted-by-its-projects-policies-only)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The role's actions reach the session and the personal access tokens within their scope; the Owner's administration needs a session or an `admin: true` token; service accounts are no members (chosen) | A role is decided like a grant for content; administering keeps the bar of the system roles; machines are granted through project policies | `npm install` and `npm publish` with a personal access token work from the role without a policy, and the token's scope narrows them; a leaked read-scoped token of an Owner cannot change members; a machine's rights are named per account and audited | An Owner needs a second kind of token for scripted administration |
| (b) Every credential of the member carries the whole role, administration included | One rule | Simple | A personal access token scoped to `read` could still change members and policies: a project would be administered with a weaker credential than the installation |
| (c) Roles only in UI sessions; tokens need a policy | No token reaches a role | Tokens stay as today | The common case, a developer who installs and publishes with a token, needs a policy per project, which is what roles were meant to spare (Q-AUTHZ-207) |
| (d) Service accounts as members too | People and machines in one list | One mechanism | A role hands a machine every repository of the project, and a project account would be reached by what Q-AUTHZ-175 keeps away from it |

**Choice:** (a). The source of a role's actions in the explanation is `role:<projectKey>:<role>`; the token's scope
intersects it as it intersects a grant. Outside the content, where no repository coordinate is decided (the project
list, a project and its members, `GET /authz/me`, the `404` of a hidden project), the scope reaches a project when it is
`inherit`, `admin: true` or lists the system item `projects:read`, or when one of its `repositories` elements names the
project, whatever the element's actions: a token scoped to `web/npm-internal` with `deploy` reads project `web` and its
members, and no other project of its owner.

**Rationale:** a role is a set of grants the project decides, so it should reach what a grant reaches, under the same
ceiling. Administration changes who may act, which the installation already guards with `admin: true` for the system
roles; the project gets the same bar, so an Owner's leaked everyday token cannot add members. Keeping service accounts and
CI tokens out of roles keeps every machine's rights in a policy that names it. The development agent would revisit this if
Owners need automation that administers a project (then an administering project service account, a decision of its own),
or if a token should carry a role but not the grants of global policies. Reading a project is no repository action, so it
cannot be intersected element by element; naming the project in an element is the narrowest form a scope already has, and
the system item `projects:read` is the one a script that only lists its projects uses. The development agent would revisit this part when token
scopes gain a project resource type (TOK-011, P2).

**Applied in the spec:** R-AUTHZ-026 (members and roles, what a token sees of its projects), R-AUTHZ-013 (the scope over a role);
[api-and-ui.md](api-and-ui.md) R-API-008 (the declaration); [identity-and-authentication.md](identity-and-authentication.md)
R-AUTH-024 (what a scope narrows).

### Q-AUTHZ-216 · Repository selectors name the project in instance contexts and a bare key inside a project

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a repository key is unique within its project
([Q-REPO-212](repositories-and-proxy.md#q-repo-212--a-repository-is-addressed-inside-its-project-and-no-repository-is-shared)).
Selectors (R-AUTHZ-004) name repositories by key, key glob or class in global and project policies, token scopes, CI inline
grants, exposure rules, host-root bindings, virtual members and deployment targets. In a context that spans projects a bare
key no longer names one repository.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Two contexts (chosen) | Instance contexts take `projectGlob/keyGlob[:format]` or a class for every project; project contexts take bare keys, key globs and classes; `*` and `?` never cross `/`; a bare key in an instance context and a `/` in a project context are refused | What a selector covers is visible in it; a selector never silently matches nothing; one grammar for policies, scopes, CI grants, exposure and configuration | Every global selector names the project; a class within one project (`web/@any-local`) cannot be written in an instance context |
| (b) A bare key in an instance context matches that key in every project | `npm-internal` covers `web/npm-internal` and `mobile/npm-internal` | Short selectors | A policy written for one team's repository covers another team's repository of the same key, created later by someone else: a grant widened by a name |
| (c) Selector objects (`{"project": "web", "key": "npm-*"}`) | Structured instead of a string | No string grammar | Token scopes, CI templates, the configuration file and the UI use strings; two representations of one thing |
| (d) A glob that crosses `/` | `web*` or `**` reach into the key | One glob | `web*` covers `web/x` and `webshop/x`; the project boundary becomes a matter of quoting |

**Choice:** (a). A key selector, both parts literal, must name an existing repository and is stored by its ID; it keeps
naming the repository when it moves. The refusal is 422 `invalid_pattern` where selectors are validated as patterns
(policies, CI mappings, exposure rules), 422 `invalid_scope` in a token scope and `scope_malformed` in the CI exchange,
which keep the error each surface already answers for a malformed selector.

**Rationale:** a selector that silently matches nothing is the failure a grammar change must not produce: an
administrator who writes `npm-internal` in a global policy has to learn at once that it names no repository. Naming the
project in every instance-wide selector makes a grant's reach readable without knowing which projects hold which keys,
and keeping bare keys inside a project leaves the common project policy as short as before. The development agent would
revisit this when a global policy needs every repository of one class in one project (then `web/@any-local`), or when
selectors must cover projects by a property other than their key.

**Applied in the spec:** R-AUTHZ-004, R-AUTHZ-013 (examples), R-AUTHZ-026 (project policies);
[repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-017, R-REPO-021; [ci-federation.md](ci-federation.md)
R-CI-007, R-CI-013, R-CI-014; [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-024;
[endpoints.md](endpoints.md) R-EP-006, R-EP-012; [operations-and-observability.md](operations-and-observability.md)
R-OPS-007; [storage.md](storage.md) R-STOR-037, R-STOR-038.

### Q-AUTHZ-217 · The last Owner of a project is removed or demoted only by an administrator of Quader

Status: **Superseded on 2026-12-06 by the owner's [Q-AUTHZ-360](#q-authz-360--an-installation-may-run-without-an-administrator-and-a-project-without-an-owner)**: a project may have no
Owner, every caller that may change the members removes or demotes the last one, and the project's use of `last_owner` is gone.
Decided by the development agent — selected from the options below; it stood until the owner objected.

Context: the Owner administers its project on its own, members included, and an administrator of Quader creates projects
and names the first Owner ([Q-AUTHZ-208](#q-authz-208--four-project-roles-reader-developer-maintainer-owner)). Open is
what happens when a write would leave a project without an Owner: an Owner who removes or demotes itself or the other
Owners. The installation guards its own administration the same way (`last_admin`, R-AUTHZ-022, Q-AUTHZ-70).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 409 `last_owner`, unless the caller holds `projects:write` (chosen) | The removal or demotion of the last membership with the role `owner` is refused for an Owner; an administrator of Quader may do it and administers the project alone | A project does not lose its administration by a slip; the administrator, who named the first Owner, can still take a departed person's role away | An Owner who wants to leave names another Owner first |
| (b) Allowed; the administrators of Quader remain | No special case | Simple | The team loses its administration until a system administrator acts, the opposite of the delegation the project exists for |
| (c) Refused for everyone | An invariant of the data | No project without an Owner | An administrator cannot remove a departed person's last Ownership without inventing another Owner first |

**Choice:** (a). The count is of membership rows with the role `owner`, a group among them, whatever the group's members:
the write reads it under the project's row lock, so two Owners who remove each other at the same instant run one after
the other, exactly one removal commits and one Owner remains. The second request is refused as what its caller is when it is
decided. Admission is decided on the request's index like every write (R-AUTHZ-028): an index that still holds the caller's
role admits it, and the count under the lock answers 409 `last_owner`; an index that already holds the first removal knows
the caller as no member, and the request answers the `404` of a non-member (R-AUTHZ-016). The member write does not read the
caller's role again under the lock.

**Rationale:** the rule protects the delegation, not the data: the project is administered by its team, and only the
administrator who can name a new Owner may leave it without one. Counting rows keeps the check a property of what the
project itself states. An Owner group that its identity provider empties leaves the project without an acting Owner, as
an identity-provider group bound to a system role can (H-394); the administrators of Quader remain. The development agent
would revisit this if projects end up unadministered that way in practice; then the count would follow `last_admin`
(active members only, Q-AUTHZ-70). The loser of the race is refused either way and the invariant holds under the lock;
reading the caller's role again there would make the answer the `404` in every case, but only for member writes, while
every other write of an Owner or an administrator of Quader is decided on the index of its request. The development agent would revisit that if
writes decided on a stale role turn out to matter beyond this race; then every administering write reads the caller's role
under the lock of what it changes.

**Applied in the spec:** R-AUTHZ-026 (members and roles, the API table); [api-and-ui.md](api-and-ui.md) R-API-047,
R-UI-041.

### Q-AUTHZ-229 · A project create names its first Owners

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: an administrator of Quader creates a project and names the first Owner
([Q-AUTHZ-208](#q-authz-208--four-project-roles-reader-developer-maintainer-owner)); the member operation adds members to a project
that exists. Between a create and the first member write a project exists that no team administers, and a client that fails between
the two leaves it so; the administrator of Quader is no member of the teams it creates projects for.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `owners` on the create (chosen) | The create body names users and groups; they become Owners in the transaction of the create, each recorded as `authz.project.member_added` | One request, one transaction: the project is administered from its first epoch; the same checks as the member write | The create has one more member |
| (b) Only the member operation | Create, then `PUT …/members/{ref}` | No new member | A project without an Owner between two requests; two epochs, two audit transactions for one intent |
| (c) The creator becomes Owner | The administrator of Quader is the first Owner | No input | The administrator is no member of the team; removing itself later meets the last-Owner rule it does not need |

**Choice:** (a). A reference that is no user or group, an auto-join group or a principal that does not exist refuses the whole create,
with the answers of the member write (422 `principal_not_allowed`, 404). An empty or absent `owners` creates a project without
members, as before.

**Rationale:** the delegation exists so that a team administers its project; a create that hands it over atomically leaves no window in
which only the administrators of Quader can act. The development agent would revisit this if creates came from automation that names
owners by an identity-provider attribute, then the owners might be resolved at the first sign-in instead.

**Applied in the spec:** R-AUTHZ-026 (the API table). Code: `project.Input.Owners`, `firstOwners` in
[crud.go](../../internal/project/crud.go). The management API reads the member from the create body once the document declares it
writable on create.

### Q-AUTHZ-230 · The comparators of R-AUTHZ-031 are `journal.Narrower[T]` implementations in the owning packages

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One comparator package for every object | `internal/journal` knows policies, memberships and settings | One place | The comparators are the owning page's; the journal would import the authorization model, and the authorization engine would import the journal's rule |
| (b) The generic `journal.Narrower[T]` and `journal.ApplyUpdate[T]`; each owner implements `Narrows(current, after T) bool` for its type in a file of its own (chosen) | Policy, role and settings comparators live in `internal/authz` and `internal/project`, the exposure comparator beside the exposure service in `internal/authz` (R-EP-020), and the issuer and mapping comparators in `internal/ci` | The rule that picks apply, skip or suspend is tested once; each comparator is tested with the cases of its page | Four comparator types to keep conservative |

**Choice:** (b). A comparator answers true only when it can prove that `after` grants nothing `current` does not; every doubt is false (R-HA-054).

**Rationale:** This is the division R-AUTHZ-031 and R-HA-054 already state in prose. The development agent would revisit this if two pages need the same comparator over one type.

**Applied:** R-AUTHZ-031, R-HA-054 update rule; `internal/journal/replay.go`.

### Q-AUTHZ-234 · A format's replay names the entry it applied on what it writes, and takes no actor it cannot verify

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The entry's ID on npm's
tombstone went on 2026-12-22 with the reinstate it served ([Q-NPM-134](formats/npm.md#q-npm-134--npms-files-follow-the-platforms-journal-and-its-own-events-mirror-the-numbers-and-the-tags));
that a replay takes no actor it cannot verify stands.

A replay handler of a format (npm withholds a version, NuGet reserves a number) changes durable state on the strength of a journal object that anyone with the runtime S3 credential can write (R-HA-054). `quader admin npm reinstate` reverses a withdrawal and writes `npm.reinstate`, which R-NPM-044 says names the journal entry that withheld the version. The question is what the replay leaves behind that ties the two together, and whose name the written rows carry.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Nothing beyond the tombstone | The reinstate event names the version and its integrity only; the link to the entry is the replay output | No schema change | The audit stream cannot tell which entry a reversal answers, and the replay output is not kept; R-NPM-044's text would have to drop the member |
| (b) The entry's ID on the tombstone, the actor only as a verified identifier (chosen) | `npm_tombstones.journal_entry` (uuid, null unless `source = 'journal'`, an expand step); `unpublished_at` and `unpublished_by` hold the unpublish's time and, when it is a UUID, its actor, else the nil UUID. NuGet's tombstones carry the system principal of the restore (the nil UUID) | The reinstate event repeats the ID, so the audit stream links withdrawal and reversal; a forged actor name cannot enter a column; one nullable column | One migration |
| (c) An audit event per replayed entry | The handler writes `npm.unpublish` / `package.deleted` events itself | The audit stream shows each application | The event is journal-flagged: it would enter the outbox again and ship a second object for one change; the replay summary and `system.restore.journal_replayed` already count every entry |

**Choice:** (b).

**Rationale:** The signature of an entry (R-HA-054) says who wrote it, not that it fits the restored database, so a handler stores from it only what it can verify: an identifier of the shape the column takes, a digest of the expected length, and a subject the restored database holds. The entry's own ID is not a claim about the world, only a pointer to the object, so it can be stored. (c) would feed the journal from the journal. The development agent would revisit this if the replay output is kept as an audit record of its own (then the ID is redundant with it).

**Applied:** R-NPM-047, R-NUGET-033; `internal/formatdata/npm/journal_replay.go`, `internal/formatdata/nuget/journal_replay.go`.

### Q-AUTHZ-232 · What a replay writes besides the object it changes, and how the comparators compare

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

| Option | Behaviour | Cost |
|---|---|---|
| (a) The replay changes the object and notifies the change areas; it writes one `system.restore.journal_replayed` per run and no per-object audit event; comparators compare IDs and patterns exactly as stored (no case folding, no glob containment, no defaults guessed) | A replayed change cannot re-enter the journal; a comparator can only err towards suspending | A suspended policy has no audit event of its own, only the replay line |
| (b) One audit event per changed object | Complete trail | Every event type is flagged with a required journal entry, so each replayed change would ship a new journal object |

**Choice:** (a). The settings comparator treats a `hideExistence` of `inherit` as the most restrictive value when it is the current value and the least restrictive when it is the after-value, so it never proves a narrowing. A repository setting that the document does not set is "cannot tell". A deleted user, service account, CI token owner is disabled, never deleted; a group is deleted.
**Rationale:** R-AUTHZ-031 says suspension "writes its audit event as any policy change does"; that event carries a required journal entry, which would ship an object for every replayed change. The replay lines and the single summary event are the record. Revisit when audit events may be written without an entry.
**Applied:** R-AUTHZ-031 comparators in `internal/authz/journal_replay.go`, `internal/project/journal_replay.go`, `internal/auth/token/journal_replay.go`; the identity entries of `group.members.changed` and `user.groups.synced` carry IDs now (`internal/auth/principal`).

### Q-AUTHZ-235 · The values file rules what it declares: `quader migrate` applies it over whatever a restore left

Status: **Decided by the owner on 2026-11-30** — option (a), replacing the development agent's hold for role bindings: "Die Values Datei
gewinnt immer! Was in der Values Datei steht, kann in der UI und im Backend nicht verändert werden. Values Datei rules them all!"

The development agent had decided that a role binding a journal replay removed is not bound again by `quader migrate` until an
administrator binds it through the API; it cited "a restore never brings back removed access" as the owner's rule, which his recorded
words do not hold. Asked (D7) whether an older values file may switch back on what a replayed revocation switched off, the owner chose:

| Option | Behaviour | Cost |
|---|---|---|
| (a) The values win (chosen) | `quader migrate` writes every declared object as the values file declares it, whatever the database or a replay left; the API and the screens change nothing the values file declares | A restore with an older values file brings back what that file declares |
| (b) A hold released by a command | The replay marks what it revokes; `quader migrate` leaves it; a command releases it | A release outside Git for objects changed in Git only |
| (c) A hold released in Git | The same marks; a declaration equal to the journal's last state clears one | Two rollouts for a deliberate re-enable |
| (d) The migration fails | Loud | The installation stays down until the values are fixed |

**Choice:** (a), for every declared object, not only role bindings: the role bindings of `authz.role_bindings` (and the group a binding
names), the CI issuers of `ci.issuers`, the trust anchors of `signatures.anchors`, the registrations of `bastions.declared` (their
description, networks and token), the accounts of `repositories.upstream_accounts` and the signing identity of `signing.identity`. No
setting, no hold, no confirming command and no mark overrides a declaration. The journal replay still acts between a restore and the
next migration; the migration then restores the values' state. A restore runs with the values in force, so a revocation made in the
values after the restore point holds; something revoked in a hurry (a compromised GitLab, a leaked key) is taken out of the values
file too. No API act revokes a declared Bastion token either ([bastion.md](bastion.md) Q-BAS-517, revised the same day): its value
is revoked only when the values file retires it, by a new value in its Secret or by taking the declaration out, and a retired value
written back is valid again ([bastion.md](bastion.md) R-BAS-127, Q-BAS-468). The owner was told the consequence before he answered: an
older values file brings back exactly its state, a credential retired because of a compromise included; the security of what the
values file declares lies wholly with Git.
**Applied:** `ApplyDeclared` of [declared.go](../../internal/authz/declared.go) consults no mark; the replay of `authz.role.unbound`
and `group.deleted` writes none; a group that a declared binding names is neither renamed nor deleted through the API (`409
role_binding_managed_by_configuration`, [guards.go](../../internal/auth/principal/guards.go)), a user one names is not renamed by a
sign-in (R-AUTH-007, reason `declared`), a declaration whose name has moved to another principal stops `quader migrate`
(`declaration_moved`, R-AUTHZ-010) rather than moving the role to whoever holds the name, and the group screen offers its name and
**Delete group** unavailable with the key, the screens of a user and a service account that one names their **Delete** (R-UI-270); the
declared Bastion token is not revoked on the API (Q-BAS-517). Tests: `TestR_AUTHZ_010_TheValuesBindAgainWhatAReplayRemoved` (area `backup`),
the replayed cases of `TestR_CI_001_DeclaredIssuersAreReadOnlyAndFollowTheConfiguration` (`ci`),
`TestR_BAS_127_ADeclaredRegistrationSurvivesAFreshDatabase` (`bastionreg`) and
`TestR_SIG_018_TheConfigurationsAnchorsAreAppliedByTheMigration` (`signatures`).

### Q-AUTHZ-236 · The suppression mark of a declared binding

Status: **Withdrawn by the owner on 2026-11-30** — [Q-AUTHZ-235](#q-authz-235--the-values-file-rules-what-it-declares-quader-migrate-applies-it-over-whatever-a-restore-left)
removed the mark this decision keyed (`system_state.journal_suppressed_bindings`, by role and name); nothing is marked any more.

### Q-AUTHZ-237 · A repository setting without an order is suspended around, not skipped by a panic

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

| Option | Behaviour | Cost |
|---|---|---|
| (a) Settings without an access order are left as they are and named in the output; the ordered ones are suspended; the outcome is `suspended` | A needed suspension is never turned into a skip | The unordered setting needs an administrator |
| (b) Leave the recovered panic to report `skipped` | No code | An entry that should fail closed is skipped (audit finding L1) |

**Choice:** (a).
**Rationale:** The comparator already answers false for a setting without an order; the suspension now has no hole.
**Applied:** `internal/authz/journal_replay.go` (`replaySettings`).

### Q-AUTHZ-238 · Disabling a repository is journaled as `repository.disabled` with a handler of its own

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

A repository with `disabled: true` takes no part in resolution, download or deploy (R-REPO-004), yet the authorization settings
hook journaled only `requireAuthentication`, `hideExistence`, `cacheFillAction` and `packageOwnership`: a restore to a point before
a disable enabled the repository again, and nothing replayed it.

| Option | Behaviour | Cost |
|---|---|---|
| (a) `disabled` as a fifth setting of `authz.settings.changed`, order `true`, `false`, under the settings comparator | No new event; the Bastion feed already maps the event | The update rule's comparator, its suspension and its writer learn a setting that is a plain removal; a disable rides on the narrowing proof of the other settings of the same entry |
| (b) A transactional event `repository.disabled` that an update records next to `repository.updated` when it sets `disabled`, with the entry `{repositoryId, key}`; the replay disables the repository by ID (chosen) | A removal applied as recorded, like `user.disabled`: `applied`, `already in effect` (disabled, or being deleted), `subject unknown`; enabling records only `repository.updated` and is never replayed | One more event name; the Bastion feed reads it (`grants`, Q-BAS-120) |
| (c) Flag `repository.updated` with an entry on every update | One event | A journal object for every configuration change of every repository, almost all of which narrow nothing |

**Choice:** (b). The handler is the project package's, beside the replay of `repository.moved`, and writes the document through the
same `disableRepository` step (`internal/project/journal_replay.go`).
**Rationale:** a disable is a removal, and R-HA-054 applies removals as recorded; a comparator is for updates whose direction has
to be proved. A forged entry can only disable a repository, which withholds content and grants nothing. Revisit when the settings
table of this requirement gains a member whose suspension has to name `disabled` with it.
**Applied:** R-AUTHZ-031 table, R-HA-054 table, R-BAS-015 table; `internal/audit/events_repository.go`, `internal/repository/service.go`
(`recordDisabled`), `internal/project/journal_replay.go`, `internal/bastionmain/feed.go`.

### Q-AUTHZ-239 · A deleted repository is journaled and replayed as disabled

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

A deletion ends every access to a repository (R-REPO-013), and a restore to a point before it brings the repository back with the
grants of its policies and its project.

| Option | Behaviour | Cost |
|---|---|---|
| (a) Not journaled: a restore restores the repository | Nothing to build | An administrator who deleted a repository to withdraw what it served finds it served again after a restore |
| (b) `repository.deleted` carries the entry `{repositoryId, key}` in both phases; the replay disables the repository (chosen) | The rule of R-HA-054 for deleted principals: disabled, never deleted, so a mistaken or forged entry stays reversible and replay deletes no content; a repository the restored database holds in deletion is `already in effect` | Every deletion ships one or two journal objects |
| (c) The replay deletes the repository again | The restored state equals the state before the restore | Replay would delete content, which R-HA-054 forbids, and a forged entry could destroy a repository |

**Choice:** (b).
**Rationale:** the disabled repository grants nothing, and an administrator deletes it again or enables it. Revisit when the backup
keeps a repository's deletion in the manifest itself.
**Applied:** R-AUTHZ-031 table, R-HA-054 table and replay rules, R-BAS-015 table; `internal/audit/events_repository.go`,
`internal/repository/service.go` (`recordAndNotify`), `internal/project/journal_replay.go`.

### Q-AUTHZ-240 · An owner changes the owners of a name through a narrowed token only where its scope lists manage on the name

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: an owner change (R-AUTHZ-019) is admitted to `manage` on the coordinate, to `content:bypass`, and to an owner of
the name. The first two are decided by the decision point and so under the token's scope; the owner test compares the
principal IDs of the subject with the owners and never looked at the scope. A token made for another repository, or for one
system capability, could therefore add and remove the owners of every name its principal owns, and an added owner may
publish the name where it holds `deploy` (R-AUTHZ-018). This is the class of Q-API-214 (a narrowed token acting on its
owner's standing by identity), on a rule of this page.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The owner path of a narrowed token needs an element of its scope that lists `manage` on the repository and the name (chosen) | `scopeReachesName` in `changeAllowed` asks `scopeAdmits` for `manage` on the name, the scope part of the decision point without the grants | `manage` is the action R-AUTHZ-006 names for package ownership, so the scope of a token says in its own terms that it may administer the owners of these names; a publish token (`deploy`) cannot hand its owner's names over | An owner who scripts owner changes needs a token that lists `manage` on the names, or an inheriting one |
| (b) The scope must list `deploy` on the name | A token that may publish the name may change its owners | Release pipelines that publish could also transfer | A leaked publish token, the most common token, could hand the name to another principal; ownership exists to stop exactly that |
| (c) The scope must reach the repository with any action | The weakest reading of "reaches" | Fewest refusals | A read-only token of the repository could transfer every name its owner owns there |
| (d) Owner changes need a session or an inheriting token | The rule of Q-API-214 | One rule | A narrowed token with `manage` on the name could not use it, although the scope names exactly that right |

**Choice:** (a). The owner path is unchanged for a session and an inheriting token; `manage` held through the grants and
`content:bypass` are decided as before; a name with no owner to ask still needs `manage` or `content:bypass`. A refusal is
the 403 of any refused owner change, before the owner reference is looked up, and counted and audited as every refused
owner change is (`refuseChange`). The rule applies to the owner path of the change operations only: a publish already needs
`deploy` through the decision point with the scope, and reading the owners stays a read.

**Rationale:** the scope is a promise that a token does only what it was made for; handing a name to another principal is
the ownership administration that `manage` names, and an owner's standing does not widen what a token may do. The
development agent would revisit (b) if publishing pipelines turn out to need to transfer names as part of a release.

**Applied:** R-AUTHZ-019 (the narrowed token, acceptance); `internal/authz/ownership.go` (`changeAllowed`, `scopeReachesName`),
`api/openapi.yaml` (`addPackageOwner`), [permissions.md](../security/permissions.md). Tests:
`TestR_AUTHZ_019_ANarrowedTokenChangesOwnersOnlyWhereItsScopeListsManage` (unit and integration).

### Q-AUTHZ-250 · A protocol request is decided on the canonical path of what it serves or writes, and a package without a path fails a path set

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: finding F-82 (a penetration tester's reading of 2026-11-08, reproduced the same day by
`TestR_AUTHZ_005_PathPatternsDecideTheNPMProtocolOnCanonicalPaths` and `…NuGetProtocolOnCanonicalPaths` before the fix).
Every npm and NuGet handler handed `Host.Authorize` a `Target` with the package and no path, the dispatcher's coarse check
is repository-level, and the path dimension let a coordinate without a path pass a set without an include list. A grant or a
token scope with `read` and `paths.exclude: ["acme.secret/**"]` therefore read the version list, the registrations, the
`.nupkg` and the `.nuspec` of `acme.secret` through the protocol, found it in the search and pushed new versions of it,
while `/files/` refused the same principal the same file; a set with `paths.include: ["acme.open/**"]` refused even
`acme.open` through the protocol. The listing scope did the same: `unrestrictedPackages` read an exclude-only path set as no
restriction, so the search counted the excluded ID. R-AUTHZ-005 says path patterns are matched against the paths the format
reports, and R-AUTHZ-007 already named a path for the npm tarball download, which the handler did not pass.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The format states the canonical path, the decision point fails closed without one, and the core decides its own package questions on the package document's path (chosen) | Every `Target` a handler builds carries the canonical path of the document or file (the npm document `<name>` for the document and its parts, the tarball path; NuGet's `{id}/index.json`, `{id}/.registration/index.json`, `{id}/{version}/{file}`); `resourceSet.matches` refuses a non-repository coordinate without a path once the path set holds any pattern; a listing row, the ownership of a name and a check of R-AUTHZ-023 that names a package and no path are decided on the format's package-document path, which the catalog now carries; kit check 13 fails a handler that authorizes a package without a path, a path Classify does not place in the package, a served file it did not authorize at its path, or a package's request it authorized repository-level | One coordinate per file whichever road reaches it; a format that forgets the path refuses every caller with path patterns instead of admitting them, and the kit says so before a release; listings and the protocol agree | Every format names a path per target; a path pattern on a package format has to cover the document and the files |
| (b) The core derives the path from the request | The host fills `Target.Path` from `rq.Path` or a new contract method that maps a route to its canonical path | Formats change nothing | A write's path is known only after the body (the declared ID and version); a protocol path is not a canonical path (NuGet's `v3/flatcontainer/…`); a required `Format` method raises `ContractVersion`, and an optional one leaves a format that lacks it deciding without a path |
| (c) Refuse path patterns on package formats | A policy, a scope or a CI grant with `paths` that covers an npm or NuGet repository is 422 | No path to state | A selector covers repositories of several formats and of formats created later, so the refusal cannot be decided when the grant is written; breaks the model R-AUTHZ-021 warns about instead |
| (d) Fail closed only | Keep the formats as they are; a package coordinate without a path fails every path set | Smallest change | Path patterns become useless on package formats: an exclude refuses every package, as an include already did |

**Choice:** (a). The npm handlers decide the package document, the version document, the dist-tags, a dist-tag write, a
whole unpublish and a publish before its body on `<name>`, and a tarball, the tarball `DELETE` of an unpublish and a
publish once the body named the version on the tarball path (Q-NPM-80). The NuGet handlers decide the version list on
`{id}/index.json`, every registration document on `{id}/.registration/index.json`, a file on its path, and a push, a
delete, a relist and a symbol push on the version's `.nupkg` or `.snupkg` (Q-NUGET-113). `catalog.Entry.DocumentPath`
(ADR-169) gives the decision point the package-document path of a format; `Engine.atPackage` completes the coordinates of
`ReadScope.MayRead`, of the ownership checks and operations (`CheckTx`, `PrecheckWrite`, `manages`, `Owners`,
`scopeReachesName`) and of `CheckOn` when they name a package and no path, and nowhere else: a format's target is decided
as the format states it. `unrestrictedPackages` counts path excludes too, so a grant with any path pattern makes a listing
decide row by row. Repository-level coordinates keep matching every grant on the repository (R-AUTHZ-005).

**Rationale:** the patterns of a grant are only as good as the coordinate they are matched against, and the protocol is
the road a client takes most; a path the format leaves out has to cost the caller, not the policy. Deriving the path in the
core would hide the format that forgot it and cannot know a write's path; refusing path patterns would decide on
repositories that do not exist yet. Deciding the core's package questions on the package document keeps a listing equal to
the document a client would fetch. The development agent would revisit this if a format serves a document that spans
packages under one path (then its rows need paths of their own), or if an operation that removes several files has to be
decided per file (H-586, which Q-AUTHZ-256 decided that way).

**Applied:** R-AUTHZ-005 (the rule for a coordinate without a path, the paths a format reports, examples, acceptance),
R-AUTHZ-007 (the path of every row), R-AUTHZ-023; [architecture.md](architecture.md) R-ARCH-010 check 13;
[formats/npm.md](formats/npm.md) Q-NPM-80, [formats/nuget.md](formats/nuget.md) Q-NUGET-113. Code:
`internal/authz/{pattern.go,package_path.go,visible.go,ci.go,ownership.go,decide.go}`, `internal/formats/catalog/catalog.go`,
`internal/formats/formats.go` (`CatalogEntry`), the handlers of `internal/formats/npm` and `internal/formats/nuget`,
`internal/formats/formattest/checks_authz.go`. Tests: `TestR_AUTHZ_005_APathPatternDecidesAPackageOnItsPath`,
`TestR_AUTHZ_005_Patterns`, the two integration tests above, `TestR_ARCH_010_Defects` (the defects
`authorizes-without-path`, `authorizes-repository-level`, `authorizes-document-for-file`,
`authorizes-without-path-off-local`).

### Q-AUTHZ-251 · An exposure rule's view and check-exposure decide a package on its document's path

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-169](../decisions.md#adr-169--the-catalog-carries-the-package-document-path-and-the-conformance-kit-holds-every-format-to-the-paths-it-authorizes).

Context: the second penetration test of F-82 (2026-11-08). After Q-AUTHZ-250 the endpoint ceiling met the path of every
protocol request, but the view a format filters its documents with (`ExposureView.Package`, `Version`, `Tag`) and
`POST /api/v1/endpoints/{endpoint}/check-exposure` evaluated a package without a path. On an npm repository an exposure
rule with `paths.include: ["open-pkg/**"]` therefore hid `open-pkg` entirely on the endpoint (the view refused the
document and the tarball's version although the ceiling admitted them), and a rule with `paths.exclude:
["secret-pkg/**"]` was enforced on the protocol while check-exposure reported `packageExposed: true` for `secret-pkg`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The view and check-exposure decide a package, its versions and its tags on the package document's path, and a rule's path set fails a package item without one (chosen) | `ExposureView` carries the format's package-document path (`catalog.Entry.DocumentPath`, through the ceiling's catalog); check-exposure judges the package, the versions and the tags on it; `compiledRule.evaluate` uses `matchPath` | The view, the ceiling, a listing row and the preview agree on one path; a rule that names a package's folder exposes the package | A path rule finer than a package's folder hides files and leaves the document listing them (H-646, closed by Q-EP-85) |
| (b) The view ignores path patterns | Only the ceiling applies them | No path needed | The preview and the documents disagree with what the ceiling serves |
| (c) Refuse path patterns on package formats in exposure rules | 422 for a rule with paths on npm or NuGet | Nothing to decide | Breaks what R-EP-012 allows and the warning `path_patterns_on_package_format` already covers |

**Choice:** (a). The view's `Package`, `Version` and `Tag` and check-exposure's package, version and tag verdicts are
evaluated on `DocumentPath(name)`; a path the check names is judged on that path, as before.

**Rationale:** one rule is one promise; its preview and its documents must say what its ceiling does. The development agent
would revisit this if a format's documents span packages under one path.

**Applied:** R-AUTHZ-005, [endpoints.md](endpoints.md) R-EP-012 and R-EP-018 (the view and the preview); code
`internal/authz/{exposure.go,exposure_service.go}`. Tests: `TestR_EP_018_TheViewDecidesAPackageOnItsDocumentPath` (the view,
and check-exposure's judgement in its R-EP-016 case).

### Q-AUTHZ-252 · A permission check that names a path is decided on its path's package, and a path of another package answers false

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: the second penetration test of F-82. `POST /api/v1/authz/check` handed the decision point the package and the
path a caller sent as they were. A check of `{package: "@sec/x", path: "open/-/open-1.0.0.tgz"}` was decided on the path
of another package and answered `allowed: true` for a package the caller's path exclude hides; a check that named a path
alone was decided without the package its format gives it, which a name pattern refuses (Q-AUTHZ-160). The answer grants
nothing, but the UI and scripts act on it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Classify the path as the items operations do; a named package that is not the path's, or a path that is not canonical, answers false (chosen) | `Server.checkedPath` takes the package and version of `files.Service.ClassOf`; the named package is normalized by the format's name rule and compared | The check answers what `/files/` and the protocol decide | A check with a path of no package and a named package is false, even on a format without package names |
| (b) Ignore the named package when a path is given | The path's package decides | Never false by mismatch | A caller who asks about two things gets an answer about one |
| (c) Refuse the request with 422 | The body is invalid | Explicit | One bad check out of 100 fails the whole call |

**Choice:** (a). A check with a path and no package takes the path's package; one with both is false unless the normalized
name equals the path's package; a path `CheckItemPath` refuses is false.

**Rationale:** a check is a prediction of a decision; it must be the decision the request would get. The development agent
would revisit (c) if callers need to tell a malformed check from a refused one.

**Applied:** R-AUTHZ-023; code `internal/api/v1/authz_api.go` (`checkedPath`, `samePackage`), `internal/files/formats.go`
(`ClassOf`). Test: `TestR_AUTHZ_023_ACheckThatNamesAPathIsDecidedOnThePackageOfThePath`
([authz_check_path_test.go](../../internal/api/v1/authz_check_path_test.go)).

### Q-AUTHZ-253 · Path patterns over a format with lower-case paths are lower case, and every path pattern on a package format is warned about

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: the second penetration test of F-82. NuGet stores `{lower_id}/{lower_version}/…` (R-NUGET-005) and the path
dimension is compared as written, so a grant with `paths.exclude: ["Acme.Secret/**"]` excluded nothing and the caller
read `acme.secret`; the policy API took the pattern without a word. The warning `path_patterns_on_package_format` was given
for an include only, although an exclude finer than a package's folder is the shape that hides files and leaves their
contents in the documents (H-647, closed by Q-AUTHZ-255, which refuses such a pattern).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refuse an upper-case path pattern where the resource set covers a repository of a format with lower-case paths; warn on every path pattern on a package format (chosen) | `catalog.Facts.LowerCasePaths` (NuGet); the policy validation refuses from the repositories it covers, an exposure rule from its repository, a token scope and a CI inline grant through the decision point on the installed index; `path_patterns_on_package_format` for include and exclude | The writer learns at once | A selector that comes to cover a NuGet repository later, and a CI template whose rendered value has upper-case letters, are not refused (closed by folding, Q-AUTHZ-254) |
| (b) Fold path patterns on such formats | Compare lower-cased | Also covers later repositories and templates | A different matching rule per format; the future `.symbols/<entry path>` keeps its file names' case (R-NUGET-021, P1): chosen in addition by Q-AUTHZ-254, which folds both sides |
| (c) Warn only | A warning on upper case | No refusal | An exclude that does nothing is saved |

**Choice:** (a). The refusal is 422 `invalid_pattern` at the pattern for a policy, an exposure rule and a CI inline grant,
422 `invalid_scope` for a token scope; letters inside a template (`{{…}}`) are judged when it is rendered. The warning is
given whatever the pattern's shape: telling a folder pattern from a finer one needs the format's layout of files, which
the catalog does not carry. The third penetration test of F-82 reproduced what the refusal cannot see (a policy with the
selector `it/later-*` saved before the NuGet repository existed, a token with that scope, then the repository: the
excluding token read `acme.secret`); Q-AUTHZ-254 closes it by folding the dimension where it is compiled, and the refusal
stays as feedback to whoever writes the pattern.

**Rationale:** a pattern written in a case the format does not store is a mistake its writer should see when writing it;
how a stored pattern matches is Q-AUTHZ-254's. The development agent would revisit the refusal if `.symbols/<entry path>`
(R-NUGET-021, P1) makes mixed-case path patterns useful on NuGet.

**Applied:** R-AUTHZ-005, R-AUTHZ-021, [endpoints.md](endpoints.md) R-EP-012; ADR-169 (the catalog fact); code
`internal/authz/{validate.go,path_patterns.go,exposure_service.go}`, `internal/api/v1/{tokens_api.go,technical_tokens_api.go,ci_mappings_api.go,ci_project_api.go}`,
`internal/formats/nuget/format.go`. Since 2026-12-23 a token scope and a CI inline grant are refused over the repositories their writer may
read ([Q-AUTHZ-466](#q-authz-466--a-path-pattern-that-is-wrong-only-for-a-hidden-repository-is-taken-and-names-nothing)), through `Engine.PathPatternProblems`. Tests: `TestR_AUTHZ_005_AnUpperCasePathPatternOnALowerCaseFormatIsRefused`,
`TestR_AUTHZ_005_AnInlineGrantsUpperCasePathPatternOnNuGetIsRefused` (integration), the token-scope case of
`TestR_AUTHZ_005_PathPatternsDecideTheNuGetProtocolOnCanonicalPaths`, and the token API's step `refusePathPatterns` over a real
decision point with a repository of each kind of format, `TestR_AUTHZ_005_ATokenScopesUpperCasePathPatternOverALowerCaseFormatIsRefused`
(unit, `internal/api/v1`, milliseconds; added on 2026-11-24).

### Q-AUTHZ-254 · The path dimension of a format with lower-case paths is compared in lower case, pattern and path alike

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: the third penetration test of F-82 (2026-11-08) reproduced the residual of Q-AUTHZ-253. A global policy with the
selector `it/later-*` and `paths.exclude: ["Acme.Secret/**"]` was saved while no repository matched the selector (201,
only `selector_matches_nothing`), a token with that scope was created, and then the NuGet repository `later-ng`: the
"excluding" token read `acme.secret/index.json` (200). A refusal can only see the repositories that exist when a grant is
written; a CI template's rendered value is not seen at all. Q-AUTHZ-253 had rejected folding for one reason: the
planned `{lower_id}/{lower_version}/.symbols/<entry path>` (R-NUGET-021, P1) keeps the case of the file names inside a
symbol package.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Fold pattern and path to lower case where the dimension is compiled for a format with lower-case paths (chosen) | `pathFoldIn` gives `compileSet` the case fold for a policy's grants (per format, in the index), a token scope's element and a CI inline grant (per repository, at the decision) and an exposure rule (per repository); `globSet.match` folds the path it compares | The result depends neither on when a grant was written nor on the selector or template that brought it; a mixed-case `.symbols/<entry path>` still matches, case-insensitively, as NuGet and the Windows debuggers that ask for symbols treat file names | Two entries that differ in case only cannot be told apart by a pattern |
| (b) Fold the pattern only | Lower-case the pattern, compare the path as stored | Exact for every path stored today | A mixed-case `.symbols` entry would match no folded pattern, the revisit condition of Q-AUTHZ-253 |
| (c) Keep the refusal alone | As Q-AUTHZ-253 | No change to matching | The reproduced residual stays: an exclude that a later repository makes useless |

**Choice:** (a). The fold applies to the path dimension of a repository whose format declares `catalog.Facts.LowerCasePaths`
(NuGet) and to nothing else: npm and generic paths keep their case. The write-time refusal of Q-AUTHZ-253 stays as feedback.
The revisit condition of Q-AUTHZ-253 is answered: folding both sides keeps `.symbols/<entry path>` matchable, and a pattern
names a symbol file in any case, which is how its clients name it.

**Rationale:** a stored grant must mean the same whichever repository its selector meets; folding where the dimension is
compiled is the one place every road passes. The development agent would revisit this if a format with lower-case paths
gains paths whose case carries meaning.

**Applied:** R-AUTHZ-005, Q-AUTHZ-253, [endpoints.md](endpoints.md) R-EP-012; `catalog.Facts.LowerCasePaths` (ADR-169);
code `internal/authz/{pattern.go,index.go,decide.go,ci.go,exposure.go,exposure_service.go}`. Tests: the folding cases of
`TestR_AUTHZ_005_AnUpperCasePathPatternOnALowerCaseFormatIsRefused`, the upper-case case of
`TestR_AUTHZ_005_PathPatternsDecideTheNuGetProtocolOnCanonicalPaths` (integration).

### Q-AUTHZ-255 · Path patterns name packages and folders, never a version: a version is decided as its package, and a pattern inside a package is refused

Status: **Decided by the owner on 2026-11-29** ("Option d"), reversing the development agent's choice of (a) of 2026-11-08.

Context: finding F-83 (the penetration test of the F-82 fix, 2026-11-08). Q-AUTHZ-250 decided a package, a listing row and a
document on the package document's path, so a pattern finer than a package's folder hid the files it named and left what they
hold everywhere the package is shown: with `paths.exclude: ["hidden/-/hidden-2.0.0.tgz"]` the tarball answered 404 while the
package document listed 2.0.0 with its manifest and README. The development agent chose (a) below and built it for local
documents; remote and virtual documents and the other files of a hidden version through `/files/` stayed open (H-655, H-656 of
[permissions.md](../security/permissions.md)). The owner was shown the options of D4 on 2026-11-29:

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Build version-level hiding through remote and virtual repositories and side files (7-8 days) | A version is decided on its file's path as well; every document, merge and side file filters per caller | The promise of version-level hiding holds in every class | Renditions per set of hidden versions; the merge of npm and NuGet changes; the largest change |
| (b) Fail closed | Through a remote or a virtual repository, a package the caller reads only in part answers as missing | No leak | Such a caller cannot install even the allowed versions through its normal URL |
| (c) Declare and warn | Version-level patterns hide files only on remote and virtual repositories; the save warns | Honest | The leak stays; a warning cannot know which repositories a selector will match later |
| (d) Path patterns act on whole packages or folders only (chosen, 2 days) | A version is decided as its package; a pattern inside a package is refused at the save | The simplest model; nothing hides a version, so nothing leaks one | Hiding one leaked release by a pattern goes; the operator blocks or deletes the version instead |

**Choice:** (d).

- **A version is decided as its package.** `ReadScope.MayRead(repo, pkg, version)` decides the package document's path; the read
  scope's `VersionsByPath`, the format contract's `VersionPather` and the documents' per-caller version filters are gone (format
  contract version 16). A local document, a remote or virtual one, the search, the package screens, the findings and an exposure
  view list every version of a package the caller may read; an exposure rule's versions dimension is the one input that tells one
  version from another (`VersionIndependent` is false only on an endpoint with rules). A protocol request still decides the file it
  serves or writes on that file's path (Q-AUTHZ-250), and a write decides every file it writes or removes (Q-AUTHZ-256).
- **A pattern inside a package is refused at the save.** The writers of a policy, an exposure rule, a token scope and a CI inline
  grant refuse a path pattern that covers a repository of a format that can tell it lies inside a package, with 422
  `invalid_pattern` at the pattern (422 `invalid_scope` for a token scope, as every scope refusal) and a sentence that names the
  package's path. The test (`catalog.Entry.InPackage`) is derived from each format's own `Classify` and `PackageDocumentPath`: the
  pattern becomes probe paths (every wildcard `x`, a whole-segment `**` one segment, a trailing `/**` also the folder above it); a
  probe is inside when the format places it in a package and it is neither the package's document nor a folder above it (for a
  format without package documents: when it places it in a version); the pattern is refused when a probe is inside and the pattern
  matches the document of no probe's package. A template (`{{…}}`) is judged when rendered.

  | Format | Refused | Taken |
  |---|---|---|
  | npm | `hidden/-/hidden-2.0.0.tgz`, `hidden/-/**`, `**/*.sigstore` | `hidden`, `hidden/**`, `@acme/**` |
  | NuGet | `acme.secret/2.0.0/**`, `acme.core/.registration/**`, `**/*.nupkg` | `acme.core/**`, `acme.*/**` |
  | OCI | `team/app/_tags/internal-*`, `**/_manifests/**` | `team/app/**`, `team/**`, `**/_taglist` |
  | Ansible Galaxy | `collections/acme/tools/*.tar.gz`, `collections/acme/tools/docs/**` | `collections/acme/tools/**` |
  | Debian | every pattern that restricts (Q-AUTHZ-343) | `**` |
  | ClamAV | every pattern that restricts (Q-AUTHZ-343) | `**` |
  | Generic | nothing: a folder is a folder | every pattern |

  A pattern the format cannot place in a package is taken and decides on the paths it matches; the policy editor's and the exposure
  rule editor's help say so. A format whose packages have no path takes none that restricts (Q-AUTHZ-343).

**Rationale:** a hidden version needs every place that shows the package to know the caller's hidden set; (a) proved that the set
leaks wherever a document is cached, merged or held beside its file. With (d) nothing is hidden below the package, so no rendition,
merge or side file can leak it, and the cache key of every document stays the endpoint's. The test lives in the formats' own
classification, so a new format brings its rule without stating one. To keep a bad version from callers an operator blocks it
([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-015, [malware-scanning.md](malware-scanning.md) R-MAL-013, a remote's
delivery rule of kind `version`, [remote-curation.md](remote-curation.md) R-CUR-001), narrows an endpoint by versions
([endpoints.md](endpoints.md) R-EP-012), or deletes it.

**Applied:** R-AUTHZ-005, [architecture.md](architecture.md) R-ARCH-008 and R-ARCH-010 check 13, [endpoints.md](endpoints.md) Q-EP-85,
[formats/npm.md](formats/npm.md) Q-NPM-82, Q-NPM-84, Q-NPM-85, [formats/nuget.md](formats/nuget.md) Q-NUGET-120,
[formats/oci.md](formats/oci.md) Q-AUTHZ-258, [formats/debian.md](formats/debian.md) Q-DEB-47; ADR-174. Code:
`internal/formats/inpackage.go` (`inPackage`), `internal/authz/path_inpackage.go`, `internal/authz/visible.go`,
`internal/authz/exposure.go`. Since 2026-12-23 a token scope and a CI inline grant are refused over the repositories their writer may
read ([Q-AUTHZ-466](#q-authz-466--a-path-pattern-that-is-wrong-only-for-a-hidden-repository-is-taken-and-names-nothing)), through `Engine.PathPatternProblems`. Tests: `TestR_AUTHZ_005_EveryFormatTellsAPatternInsideAPackage`,
`TestR_AUTHZ_005_APathPatternInsideAPackageIsRefusedAtTheSave`, `TestR_AUTHZ_005_AVersionIsDecidedAsItsPackage`,
`TestR_EP_018_TheViewDecidesAVersionAsItsPackage`.

### Q-AUTHZ-256 · A write is decided on every file it writes or removes, whether or not the file is there

Status: Decided by the development agent — selected from the options below; it stands until the owner objects. Revised by
Q-AUTHZ-255 (owner, 2026-11-29): no version is hidden from a caller who may read its package, so the part on versions the caller
may not read is gone; every path a write can write or remove is still decided.

Context: finding F-83 part 2 (H-586, reproduced the same day by `TestR_AUTHZ_005_AnNPMWriteIsDecidedOnEveryFileItWritesOrRemoves`
and `…ANuGetWriteIsDecidedOnEveryFileItWritesOrRemoves`). A protocol write was decided on one path and wrote or removed more:
an npm revisioned `PUT` and a package unpublish removed a version's tarball the caller's grant excluded (`/files/` refused
the same `DELETE`), a publish stored a provenance bundle under an excluded `**/*.sigstore`, a NuGet delete removed an excluded
`.snupkg` and `.nuspec`, a push stored an excluded generated `.nuspec`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Decide every path the operation can write or remove, before anything is written, whether or not a file is there; the first refusal refuses the whole operation; a version the caller may not read is left alone (chosen) | npm publish: the tarball and, with a bundle, the bundle; npm unpublish (both forms): the tarball and the bundle of every removed version; NuGet push: the `.nupkg` and the generated `.nuspec`; NuGet delete in mode delete: the `.nupkg`, the `.nuspec` and the `.snupkg`. A batch of paths is decided with `Host.PathsAllowed` (no audit event) and refused with the `Authorize` of the first path not held. An unpublish keeps the versions the caller may not read; a dist-tag at such a version, a NuGet delete, unlist or relist of one answer as for a missing version | `/files/` and the protocol refuse the same change of the same file; the answer tells nothing of which files exist; a caller cannot change what it cannot see | A grant that excludes one kind of file (`**/*.snupkg`) refuses every delete of a version, also one without that file |
| (b) Decide only the files that exist | The paths of the stored items of the operation | A version without a bundle can be unpublished under `**/*.sigstore` | The refusal says that the file exists, which the caller may not read: an existence oracle |
| (c) Refuse an operation whose paths a pattern finer than the folder splits | Decide the folder | Simple | Needs the format's layout in the decision point; same result as (a) for the common case |

**Choice:** (a). The npm unpublish decides in its transaction, because the versions it removes are read under the package
row lock; the decisions ask no statement and are made on the index the commit-time decision moved the request to
(`Host.Write`, R-AUTHZ-015), as every other decision of the transaction. The others decide before the body is stored or the
transaction opens. What a route names is decided by the route; what a folder it removes holds besides is decided by the host
(Q-AUTHZ-257).

**Rationale:** a change of a file is a change of that file, whatever route carries it; deciding every possible path keeps the
answer independent of what exists. The development agent would revisit (b) if a grant shape that excludes one kind of file
proves common for callers who delete.

**Applied:** R-AUTHZ-005 (examples, acceptance), [formats/npm.md](formats/npm.md) Q-NPM-83, [formats/nuget.md](formats/nuget.md)
Q-NUGET-121, [formats/huggingface.md](formats/huggingface.md) Q-HF-732, [architecture.md](architecture.md) R-ARCH-008 (`Host.PathsAllowed`); ADR-174. Code: `internal/formats/npm/{publish.go,handlers_unpublish.go,paths.go}`,
`internal/formats/nuget/{handlers_publish.go,handlers_delete.go}`, `internal/formathost/host.go` (`PathsAllowed`). Tests:
`TestR_NUGET_013_ADeleteThatWouldRemoveAFileTheCallerMayNotDeleteIsRefusedWhole`,
`TestR_AUTHZ_005_AnNpmRemovalIsRefusedWholeWhenTheCallerMayNotDeleteOneOfItsFiles`.

### Q-AUTHZ-257 · Every file a format's removal takes is decided for the caller, the files of a folder it names included

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: the code review of F-83. NuGet's hard delete removes the folder `{id}/{version}` through the package writer and decides
three files of it (the `.nupkg`, the `.nuspec`, the `.snupkg`, Q-NUGET-121). A folder can hold more: the embedded files of
R-NUGET-024 (`.embedded/*`) and symbol files (`.symbols/**`) are paths the classification places in the version, and no local
route stores them today. A file of the folder that the route does not name was removed without a decision, a removal `/files/`
refuses file by file. The items layer's `RemoveIn` decided nothing ("the caller decided every path before"). The remover of the
OCI work package guards what a storage hook cascades to, not the files of a folder a route names.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The host decides every file a removal of a request takes, in the transaction, before any is removed (chosen) | `items.RemoveSpec.Check` receives the files of the removal, the subtree of a folder included; the writer of `Host.Write` sets it to `removalAllowed`: `Host.PathsAllowed` for `delete`, and the first file refused refuses the whole removal with that file's audited refusal (`Authorize`) | Holds every format to it, whatever its folders hold later; the decision follows what exists, read in the transaction that removes it | A refusal of a file that exists tells that it exists; a file the route already decided is decided again |
| (b) The NuGet route names a fixed list of a version's files | `.nupkg`, `.nuspec`, `.snupkg`, the three embedded files | No host change | A symbol file has an arbitrary path; a file a later route stores under the folder is missed again |
| (c) Delete the named files instead of the folder | Remove what the route decided | Exact | Leaves behind what the folder holds besides, a version half removed |

**Choice:** (a). A route keeps deciding the paths it names, whether or not they exist (Q-AUTHZ-256), so its answer does not
depend on what exists; the host's check adds the files the route does not name. The refusal is audited as every refusal of a
write is, and the guard of a storage hook's cascade (`cascadeAllowed`, Q-OCI-76), which answered with an unaudited 403, now
refuses through the same function: a refused file of a folder and a refused file of a cascade answer and audit alike.

**Rationale:** the removal's own list is the only complete list of what it takes. The development agent would revisit the
existence signal if a format stores files under a version's folder that a caller who may delete the version must not learn of.

**Applied:** R-AUTHZ-005 (acceptance), [formats/nuget.md](formats/nuget.md) R-NUGET-013, Q-NUGET-121. Code: `internal/items/delete.go`
(`RemoveSpec.Check`), `internal/formathost/{host.go,writer.go}` (`removalAllowed`). Test:
`TestR_NUGET_013_ADeleteThatWouldRemoveAFileTheCallerMayNotDeleteIsRefusedWhole`.

### Q-AUTHZ-258 · A format whose paths place files in versions names the file of a version, and the kit holds every such format to it

Status: **Superseded by Q-AUTHZ-255** (owner, 2026-11-29): no format names the file of a version, kit check 13 has no fifth rule, and
OCI's tag patterns are refused at the save. The text below is the record.

Context: the code review of F-83 (M3). The fifth rule of kit check 13 ran only for a format that implements `VersionPather`, so
a format without it passed. OCI had none: `catalog.Entry.VersionPath` was nil for it, so the package screens
(`packages/view/service.go`) decided an image's versions, its tags, on the tags list `<name>/_taglist` alone (OCI has no
vulnerability adapter, so no vulnerability report lists a tag), and a path pattern that hides one tag (`team/app/_tags/v2`) left the tag listed there while the tags list
of `/v2/` left it out (Q-OCI-140). The OCI fixture also had no package document that named a stored version, so even with the
interface the rule would have judged nothing (a tags list seeded in the data port's twin and not through a push has no package
rows).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The fifth rule is mandatory, and OCI names its tag path (chosen) | The kit fails a format with package names whose fixture places a path in a version (a path case, or a content case's canonical path, that `Classify` gives a version) and that has no `VersionPather`; it fails a fixture that serves package documents and judges no version; OCI's `VersionPath` is `TagPath`, the item that holds the manifest a tag points at; its fixture gains the tags list of a pushed tag | Every format that has versions with files is held to the rule, the next one included; the package screens and the tags list decide a tag on one path | A fixture has to seed a document through the format's own writes |
| (b) Keep the rule opt-in | A format chooses | No fixture work | A format that forgets the interface passes, as OCI did |
| (c) The manifest path as OCI's version file | `<name>/_manifests/<digest>` | The bytes themselves | A version is a tag, and a pattern names tags; the tag's item is the one a pull by tag is decided on |

**Choice:** (a). The test format without `VersionPather` fails check 13 and no other check.

**Rationale:** a rule a format can skip by omission is no rule; the classification already says which paths belong to versions, so
the kit knows when the interface is missing. The development agent would revisit (c) if OCI versions become digests.

**Applied:** [architecture.md](architecture.md) R-ARCH-010 (check 13, acceptance), R-AUTHZ-005, [formats/oci.md](formats/oci.md)
(the package version). Code: `internal/formats/formattest/checks_authz.go` (`versionsHaveAFile`, the count of judged versions),
`internal/formats/formattest/testformat/format.go` (`WithoutVersionPath`), `internal/formats/oci/paths.go` (`VersionPath`), the
OCI fixture. Tests: `TestR_ARCH_010_Defects` (the format without `VersionPather`, `versions-outside-rows` for a fixture that judges no version), `TestR_ARCH_010_Conformance` of OCI
(red without OCI's `VersionPath`). The integration test that showed the tag hidden in OCI's package API was removed with the move of
the formats' repeated integration tests into the kit: check 13 judges OCI's tag path, and the package API's side is the same for every
format.

### Q-AUTHZ-260 · A job carries who asked, and reads what that subject holds for every batch

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The delete job of [storage.md](storage.md) R-STOR-018 decides every batch again on the caller ([storage.md](storage.md)
Q-STOR-190). It needs a subject outside any request. The job stored the request's whole subject (`authz.EncodeSubject`): the
groups the stage resolved, the token's scope, a CI token's frozen bundle, the endpoint. Decided again on that, a batch kept the
authority of the moment of the request.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The whole subject of the request (as built) | The job decodes the stored subject and decides on it | No read per batch | The groups, the scope and the bundle are frozen; a disabled principal and a revoked token are not seen at all |
| (b) Who asked, the credential and the endpoint; the rest read again per batch (chosen) | `authz.JobSubject` holds the principal (kind, ID, name), the token ID or the session ID, the method and the endpoint with its cache-fill policy; each batch reads the standing (`authz.Standing`): the principal from the principal cache (status, groups), the token or the session by its ID from PostgreSQL (the token's scope and a CI token's bundle from its row) | Every input the authentication stage reads at a request is read again at the same freshness; the job holds no authority of its own | One principal lookup and one row read per batch |
| (c) Keep the credential and run the authentication stage again | Store the token's hash or the session's and validate it per batch | The stage's code unchanged | A credential, or the key to its cache entry, in a job's arguments (INV-8); the session's CSRF and path rules have no meaning without a request |

**Choice:** (b). The subject a batch decides on is built in `internal/authz` from the two halves (`JobSubject.Subject`), so the
architecture test of R-EP-013 still finds no subject built elsewhere. What is fixed by design is read from where it is fixed: a
token's scope does not change for the token, and a CI token's inline grants and contributing mappings are frozen at the
exchange (Q-CI-17), so both come from the token's row, which says the same as the request did; the state of a contributing
mapping is the index's, as for a request (Q-CI-47). What is live is read live: the principal's status, kind, name and groups,
the token's revocation and the session's end or withdrawal (Q-AUTHZ-262). The batch's subject takes the principal's current name,
because an ownership is decided by name (R-AUTHZ-018) and a rename by the login's username sync (R-AUTH-007) must not keep the old
name's packages inside the job; a principal whose kind changed is refused. The principal comes through the cache of R-AUTH-023 under
its freshness gate, so a disable, a rename or a membership change reaches the next batch within `auth.revocation_bound`; the token
and the session rows are read by ID and never cached, so their revocation is seen at once. The endpoint and its cache-fill policy stay the request's: the job
decides under the request's exposure ceiling (R-EP-013, H-166 in [endpoints-and-exposure.md](../security/endpoints-and-exposure.md)). An anonymous caller has no
principal and no credential to read; the decision point reads the runtime switch of R-AUTH-037 for each batch. A subject that
names no credential and is not anonymous cannot be asked again and is refused. `authz.EncodeSubject` and
`Engine.PathsAllowedFor` are removed.

**Rationale:** the authentication stage resolves the groups and checks the credential when a request is evaluated
(R-AUTHZ-002, R-AUTH-023); a step of a job is evaluated later, so it reads them then. Storing only references keeps a job's
arguments free of authority and of secrets. The development agent would revisit (b) if another job decides for a request and
needs a credential this reader does not know.

**Applied in the spec:** R-AUTHZ-002 (the bullet on jobs); [storage.md](storage.md) R-STOR-018, Q-STOR-190; [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-023 (the bound for the job). Code:
`internal/authz/jobsubject.go`, `internal/auth/standing.go` (`JobStanding`), `internal/auth/token/standing.go`,
`internal/auth/session/standing.go`, `internal/api/edge/access.go` (`Access.JobSubject`), `internal/files/delete.go`. Tests:
`TestJobSubject`, `TestJobStanding`, `TestR_STOR_018_TheDeleteJobDecidesEveryBatchOnTheStandingOfItsSubject`.

### Q-AUTHZ-261 · A withdrawn credential stops a job, a credential that reached its end of life does not

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Q-AUTHZ-260 reads the credential that queued a job for every batch. A request with a credential that ended is refused,
whatever ended it (R-AUTH-023). A job is not a request: it was accepted while the credential lived, and it runs later, for
seconds or, behind other jobs, longer.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every end of the credential stops the job | An expired token and a session ended for any reason refuse as a revoked token does | One rule with R-AUTH-023 | A CI token (minutes to an hour) that expires while its job waits stops a delete nobody withdrew; a session timeout, a sign-in elsewhere that evicts the session and a re-authentication stop the user's own delete |
| (b) Only the principal's status counts | The job ignores its credential | Nothing to read but the principal | A revoked token keeps deleting; the answer to a leaked token is its revocation, not the disabling of its owner |
| (c) A withdrawal stops the job, an end by time does not (chosen) | Stops it: a token revoked for any reason (by its owner or an administrator, a rotation without overlap, a revoked parent, a deleted mapping) or deleted; a session ended by a sign-out, the end of a user's other sessions, an administrator's end, a disable or a changed local administrator password, or whose row is gone, or whose end reason this build does not know; a principal that is not active or no longer exists. Does not: a token past its expiry (also the end of a rotation's overlap); a session past its idle or absolute deadline, evicted by the session limit or replaced by a re-authentication | Someone's decision that the credential must stop acting stops it; the job finishes where nobody decided anything | A user's own sign-out stops the user's delete; a job may outlive the credential's expiry (H-659 in [file-transfer.md](../security/file-transfer.md)) |

**Choice:** (c). The reasons are those of the session row (R-AUTH-010, `ui_session.end_reason`) and the token row (`revoked_at`
set). A session that ended by time, by the session limit or by a re-authentication is still reached by a later withdrawal: the
withdrawals mark the sessions they reach, ended ones included, and a re-authentication names its successor (Q-AUTHZ-262). The
refusals are the 401 a request would get now: `invalid_token` for a revoked token, `session_expired` for a withdrawn session,
`principal_disabled` for a principal that is not active; a credential whose row is gone is refused with a reason of its own
([storage.md](storage.md) Q-STOR-194); the job's error carries them with the reason. A token or a session that names another
principal than the job's subject is refused like a withdrawn one.

**Rationale:** an expiry and a timeout are no one's decision about a credential, and the request it authenticated was accepted
while it lived; a revocation, a sign-out and a disable are decisions that the credential, or its principal, must stop acting,
and the job is that credential acting. The sign-out joins the withdrawals because the end of a user's other sessions, the answer
to a session that is not the user's, records the same reason (R-AUTH-010) and the two cannot be told apart. The development agent
would revisit the sign-out if the end of other sessions gets a reason of its own.

**Applied in the spec:** R-AUTHZ-002 (the bullet on jobs); [storage.md](storage.md) R-STOR-018, Q-STOR-190. Code:
`internal/auth/session/standing.go` (`stillStands`), `internal/auth/token/standing.go`, `internal/auth/standing.go`, the query
`SessionStandingChain`. Tests: `TestStanding`, `TestJobStanding`, `TestR_STOR_018_TheDeleteJobReadsTheSessionThatAskedFromItsRow`,
`TestR_STOR_018_TheDeleteJobDecidesEveryBatchOnTheStandingOfItsSubject` (an expired token lets the job finish).

### Q-AUTHZ-262 · A withdrawal reaches a session that had ended already, and a re-authentication hands its job to its successor

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Q-AUTHZ-261 keeps a job running when its session ended by time, by the session limit or by a re-authentication. Every statement that
withdraws sessions matched live rows only (`ended_at IS NULL`), so such a session could no longer be withdrawn: a user who
re-authenticated and then signed out, a user whose evicted session queued the delete and who then ended the other sessions, or an
administrator who changed the local administrator's password after a stolen local administrator session idled out, stopped nothing.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Document it in H-659 with the remedies | Disable the principal, remove the grants, cancel the job | No change | The answers a user and an administrator reach for do not work for exactly the sessions that ended quietly |
| (b) A withdrawal marker and the re-authentication's successor (chosen) | `ui_session.withdrawn_at`, set by every withdrawal on every session it reaches, ended ones included (a sign-out, the end of one or of the other sessions, an administrator's end, a disable, the end of every session, a local administrator password change or rotation); `ui_session.successor_id`, set when a re-authentication replaces a session; `session.Standing` follows the successors and refuses a withdrawn session at any link | Every withdrawal of Q-AUTHZ-261 holds for every session, whatever ended it before | Two columns (migration 00059); a chain of successors, read recursively |
| (c) Withdraw by principal and time | A per-principal "sessions withdrawn at" that the reader compares with a session's creation | One column | A sign-out of one session would withdraw every session of the principal |

**Choice:** (b). Every withdrawal ends the live sessions in its scope with the marker and then, in a second statement of the same
transaction, marks the sessions in its scope that had ended already: under READ COMMITTED the second statement reads anew, so a
session that ended while the first statement waited for its row (a deadline, an eviction, a re-authentication) is marked too. The
end of one session, of the other sessions and of every session of a principal take the principal's row lock first, as a sign-in
and a re-authentication do, so no session of the principal starts or is replaced in between. The end of every session marks the
ended ones in batches of 1,000 (`WithdrawEndedSessions`), also after a restore. The end of the other sessions keeps only the kept
session itself and withdraws the sessions it replaced, by a sign-in or a re-authentication, with the rest: an ended predecessor
authenticates nothing, so keeping it would keep only the delete jobs queued with it, and those are what a stolen copy of the
browser's earlier session carries. The price is deliberate: a user's own delete jobs queued before a sign-in or a re-authentication in
the same browser stop when the user ends the other sessions, which is an action taken for security. Without that action a chain of
replacements carries a job on as before. The end of every local administrator session takes the local administrator principal's row lock first, as
a local administrator sign-in does. A sign-in of the same principal in the same browser (the fixation rule of R-AUTH-010) names its
successor on the session it ends, as a re-authentication does, and continues it; the session of another principal it ends, one
planted in the browser, is withdrawn. An eviction, a timeout and a re-authentication set no marker. `auth.session.ended` names the
sessions a withdrawal ended (`session_ids`) and, apart, those it withdrew after they had ended (`withdrawn_ids`), and is written when
there is either; the end of one own session answers that it found a session when it withdrew one that had ended, so a repeated end of
an own session that had ended by time, by the session limit or by a re-authentication answers `204` once and `404` after that. One statement reads a session's chain of successors,
up to 1,000 links past the first (a link exists only while the replaced session lives, so a chain grows by one link per sign-in or
re-authentication of a live session); a longer chain is withdrawn, a missing link is purged ([storage.md](storage.md) Q-STOR-194).
A session that a re-authentication replaced before migration 00059 has no successor and stands like one that ended by time; such rows
are gone 30 days after their end.

**Rationale:** a withdrawal is a decision about the sessions it reaches, not only about the live ones; recording it on the row is
what lets a later reader honour it. The re-authenticated session is the same browser's continuation, so the job of its predecessor
lives and ends with it. The development agent would revisit it if sessions get an end reason of their own for the end of other
sessions (Q-AUTHZ-261).

**Applied in the spec:** [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-010 (the data model and the
withdrawal of ended sessions); [storage.md](storage.md) R-STOR-018. Code: migration 00059, `internal/meta/postgres/queries/login.sql`
(`EndSessionsByID`, `EndSessionReplaced`, `EndSessionBySecret`, `EndSessionsOfPrincipal`, `WithdrawEndedSessionsOfPrincipal`,
`EndAllSessions`, `WithdrawEndedSessions`, `EndBreakGlassSessions`, `WithdrawEndedBreakGlassSessions`, `EndSessionOfPrincipal`,
`WithdrawEndedSessionOfPrincipal`, `EndSessionsOfPrincipalExcept`, `WithdrawEndedSessionsOfPrincipalExcept`, `SessionStandingChain`),
`internal/meta/postgres/queries/identity.sql` (`IdentityEndSessions`), `internal/auth/session/{standing.go,store.go,end.go}`,
`internal/backup/postrestore/postrestore.go`, `internal/auth/principal/{manager.go,journal_replay.go}`. Tests:
`TestR_STOR_018_TheDeleteJobReadsTheSessionThatAskedFromItsRow` (a re-authentication then a sign-out, a sign-in in the same browser
then a sign-out, a planted session of another principal, the end of one own session that had ended, an eviction then the end of the
other sessions, an administrator's end of an idle session, a local administrator session that idled out then a password change), the unit
test `TestStanding` (the chain).

### Q-AUTHZ-263 · Visibility levels replace the anonymous switch, the principal `authenticated` and `requireAuthentication`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the owner's task T-18 (2026-11-11) asks for the levels private, internal and public as in his GitLab, with one
mechanism, not a second one beside the anonymous switch. Before it, three mechanisms opened content: the runtime switch
`anonymousAccess` with its ceiling `auth.anonymous.allowed` together with policy entries for `anonymous` (R-AUTH-037,
R-AUTHZ-003), the built-in principal `authenticated` in policy entries (R-AUTHZ-030, Q-AUTHZ-3), and the repository field
`requireAuthentication`, which closed again what the first opened.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Levels replace all three (chosen) | A level on the project and on each part of a repository is the only way to open content to every internal user or to everyone; no policy names `anonymous` or `authenticated`; the switch, its ceiling and `requireAuthentication` go | One mechanism, the owner's; what is open is read from the object itself, not from the union of policies; the UI shows it where the object is | Every test, fixture and screen that used the switch or the principals changes (pre-alpha: allowed) |
| (b) Levels compile into policy entries | A level writes or removes entries for `anonymous` and `authenticated` | The decision point stays as it is | Two places that say the same thing and can disagree; a policy edit could open what a level closed |
| (c) Levels beside the switch | The anonymous switch stays as an installation-wide master switch | Familiar | The second mechanism the owner ruled out |

**Choice:** (a).

**Rationale:** the owner's rule "one mechanism" decides between (a) and (c), and (b) is two mechanisms under one name. With
(a) the question "who can read this repository" has its answer on the repository and its project, and the evaluator adds one
read source next to grants and roles (R-AUTHZ-035), which is cheaper than any policy entry because it needs no principal set.
The operator keeps a lever without a runtime switch: the default endpoint's `auth.anonymous` (Q-AUTH-232). The development
agent would revisit this if the owner wants per-principal anonymous exceptions that a level cannot express.

**Applied in the spec:** R-AUTHZ-003 and R-AUTHZ-030 rewritten; R-AUTHZ-033 to R-AUTHZ-036 new; R-AUTHZ-001, R-AUTHZ-002,
R-AUTHZ-008, R-AUTHZ-009, R-AUTHZ-010, R-AUTHZ-012, R-AUTHZ-015, R-AUTHZ-016, R-AUTHZ-019, R-AUTHZ-021, R-AUTHZ-025,
R-AUTHZ-026, R-AUTHZ-028, R-AUTHZ-029, R-AUTHZ-031; [identity-and-authentication.md](identity-and-authentication.md)
R-AUTH-016, R-AUTH-037, R-AUTH-040, R-AUTH-044; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-004;
[ADR-192](../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated).
Q-AUTHZ-3 is superseded.

### Q-AUTHZ-264 · A level is stored on its object, and the installation's default is copied when a project or a repository is created

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-192](../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Stored levels, the default copied at create (chosen) | Each project and each repository holds its levels; the installation's default is read once, when the object is created | As GitLab: a project's visibility is its own; what a request reads is one column; a change of the default never opens an existing object | Changing the default does not change existing objects (by design) |
| (b) An `inherit` value | A repository may say `inherit` and follow its project live | One switch opens a whole project | A project raised by an administrator would open every inheriting repository at once, including those whose Owner never chose it; the effective level is computed, not read |
| (c) Inherit by default, override per object | (b) as the default | Fewer stored values | The same surprise as (b), as the default |

**Choice:** (a).

**Rationale:** raising a level must be a decision on the object that becomes more open; (b) and (c) let a decision on the
project open repositories nobody looked at. Lowering is where inheritance would help, and Q-AUTHZ-265 gets that effect by a
cascade. The development agent would revisit this if administrators routinely raise a project and then every repository one by
one; a bulk action would come before an inherit value.

**Applied in the spec:** R-AUTHZ-033 (the table and rule 1).

### Q-AUTHZ-265 · A repository is never more open than its project, and lowering a project lowers its repositories

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-192](../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Bound by the project; lowering cascades in one transaction (chosen) | A repository's artifacts level is at most its project's; lowering a project lowers every repository above the new level in the same transaction | One action closes a project for good; stored values never claim more than is in effect; the database can hold the rule | Raising the project back does not restore the repositories' former levels |
| (b) Bound by the project; lowering is refused while a repository is above | GitLab's answer for a group with more open projects | Nothing changes behind the administrator's back | Closing a project in a hurry needs a write per repository first |
| (c) No bound; the effective level is the lower of the two | Store anything, decide the minimum | No cascade | A stored `public` that reads back but is not in effect, and that becomes effective again when the project is raised |

**Choice:** (a). The owner's GitLab says a project may not be more open than its group; the bound is kept, and the cascade
replaces GitLab's refusal.

**Rationale:** lowering a project is the action of someone closing something, often in a hurry, so it must take effect in one
write and on every replica within the bound of R-AUTHZ-028. (c) keeps a latent `public` that a later raise would silently make
effective again, which is the surprise (a) avoids. The cascade is audited per repository and journaled, so a restore replays
it. A move to another project lowers in the same way. The development agent would revisit this if the owner prefers GitLab's
refusal.

**Applied in the spec:** R-AUTHZ-033 (rules 2 and 3, the data model, `AI008`); [repositories-and-proxy.md](repositories-and-proxy.md)
R-REPO-060.

### Q-AUTHZ-266 · The wiki of a repository is never more open than its artifacts

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-192](../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Wiki at most artifacts (chosen) | `visibility.wiki` ≤ `visibility.artifacts` | Every wiki surface may assume that the caller reads the package, so no documentation route tells a package name, a version or a README to someone who cannot see the package; the owner's example ("artifacts public, wiki internal") fits | Public documentation of internal packages is not possible |
| (b) Independent levels, both bound by the project | As GitLab's project features | Also "documentation public, packages internal" | Every documentation route needs its own existence rules for a package the caller cannot see; a README names what the caller may not list |

**Choice:** (a).

**Rationale:** the owner's example is the restrictive direction. With (b) the wiki routes would have to answer for packages that
are hidden from the same caller, which turns the documentation into an oracle for names (R-AUTHZ-016). The development agent
would revisit this if the owner wants public documentation of internal packages; the wiki routes would then need the existence
rules of R-AUTHZ-016 on their own.

**Applied in the spec:** R-AUTHZ-033 (rule 2, the check constraint), R-AUTHZ-034.

### Q-AUTHZ-267 · An administrator sets the level of a project, its Owner sets the levels of its repositories within it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Project by `projects:write`, repositories by the Owner or `repositories:write-config` up to the project, the default by `security-settings:write` (chosen) | The project's level is the administrator's ceiling, the Owner chooses within it | Keeps the rule of Q-AUTHZ-3 that opening content to the whole organization is an administrator's decision, and still lets a team choose per repository | An Owner who wants an internal project asks an administrator |
| (b) The Owner sets everything | GitLab's default | No administrator involved | A project Owner opens content to the internet on its own |
| (c) Only administrators set any level | Every level by `projects:write` or `repositories:write-config` | Central | Owners cannot keep a repository private inside an internal project, which is the most common narrowing |

**Choice:** (a). A write that raises a level needs recent authentication (R-API-007).

**Rationale:** GitLab lets an administrator restrict the levels non-administrators may choose; (a) is that restriction made the
default, and it matches what Quader decided for `authenticated` before (Q-AUTHZ-3: only `policies:write` opened content to
everyone). The Owner keeps every narrowing and every opening up to the administrator's ceiling. The development agent would
revisit this if projects are created mostly by their teams, which would call for a setting of restricted levels as in GitLab. The
owner asked for that setting on 2026-11-18 (W-11): it is R-AUTHZ-037, beside this rule.

**Applied in the spec:** R-AUTHZ-033 (the table, rule 4), R-AUTHZ-026 (the Owner's table); [api-and-ui.md](api-and-ui.md)
R-API-007, R-API-056, R-API-057.

### Q-AUTHZ-268 · Every authenticated subject is internal, except a user flagged external, that user's tokens and the token of a public CI

Status: **Decided by the owner on 2026-11-20** — option (d), replacing the development agent's choice (a) of 2026-11-11.
**Changed by the owner on 2026-12-10**: the token of a public CI issuer is not internal.

The owner, on who is internal: "internal sind alle angemeldeten User (auch technische) außer User und seine Tokens die das
external-flag tragen. Internal ist einfach eine Sichtbarkeit für ein Projekt." On a request through a Bastion, rejecting the rule
that it never reads by `internal`: an internal token reads internal projects through the Bastion, "natürlich"; the Bastion is a
channel. On service accounts, rejecting the idea that a project's service accounts are the accounts of external parties and need
a flag: "Ein Service-Account für ein Projekt ist IMMER ein direkter Zugang zum Projekt. Mit genau den Berechtigungen die der
Service-Account hat."

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Users through a session or a PAT, without the flag, not through a Bastion (built until 2026-11-20) | Service accounts, project service accounts, CI tokens, Bastion registrations and the anonymous subject are never internal; a request through a Bastion never reads by `internal` | Every non-human credential reads only what names it or what is public, as `authenticated` did | Not the owner's meaning of `internal`: a technical caller of the organization needs a grant for what every person reads, and an employee's token reads less through the Bastion than at the main door |
| (b) Project service accounts external, other service accounts internal | Only the partners' accounts are external | Instance automation reads internal content without a grant | A project's service account is a direct access to its project with exactly its rights, not an external party's account (owner) |
| (c) As (a), but a request through a Bastion is judged by its user | The Bastion is only a channel | Employees read internal content from outside | Leaves service accounts and CI tokens out |
| (d) Every authenticated subject but a user flagged external and its tokens; the channel plays no part (chosen, owner) | Users, service accounts of every level, CI tokens; through every door, the Bastion included | The owner's definition: `internal` is a visibility of a project, "signed in and not external" | A leaked technical or CI token reads everything `internal`, and through every door that accepts it (H-1052 in [security/visibility.md](../security/visibility.md)) |

**Choice:** (d), the owner's; since 2026-12-10 without the tokens of a public CI issuer. What was built went because it read
`internal` as "the organization's people at their own doors", a reading the owner did not share: `internal` is a visibility of a
project, not a class of credential, and a technical caller signs in as a person does. The Bastion part went with it: the Bastion
carries a caller's request, it does not change who the caller is ([bastion.md](bastion.md) Q-BAS-148). The external flag stays a
flag of a user (R-AUTH-044). The anonymous subject is not internal, and a Bastion registration is not internal either (Q-AUTHZ-320).

**Changed by the owner on 2026-12-10.** On 2026-12-09 he classified CI systems: "CI-Issuer öffentlich: kommt auf die CI an. Ein
öffentliche CI ja eine private wie ein internes Gitlab natürlich nicht." Asked "H-1052 (a): Soll der Job-Token einer öffentlichen CI
(gitlab.com, github.com) noch alles lesen, was `internal` ist? …", he chose "Nein, nur public + Mapping": "Der Token einer
öffentlichen CI liest nur, was `public` ist und was sein Mapping ausdrücklich gewährt. Der Token einer privaten CI bleibt intern."
On a public CI the maintainers of a pinned namespace can invite any account of the service, whose pipeline would read every
`internal` repository; on a private CI the accounts are the organization's. So a CI token is internal only when its issuer's
`public_issuer` is `false` ([ci-federation.md](ci-federation.md) R-CI-005, Q-CI-111), as the exchange froze it into the token
([Q-CI-112](ci-federation.md#q-ci-112--the-bundle-records-whether-the-issuer-is-public-and-switching-an-issuer-public-ends-its-tokens)).
Every other subject reads `internal` as (d) says.

**Applied in the spec:** R-AUTHZ-030, R-AUTHZ-002, R-AUTHZ-035 (the worked rows); [bastion.md](bastion.md) R-BAS-004, R-BAS-008,
R-BAS-015; [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-019, R-AUTH-044; the change of 2026-12-10:
[ci-federation.md](ci-federation.md) R-CI-005, R-CI-017, R-CI-036; code: [visibility.go](../../internal/authz/visibility.go)
(`Subject.Internal`, `ciInternal`).

### Q-AUTHZ-269 · A level reads beside the grants; the token scope narrows `internal`, and nothing narrows `public` but the endpoint

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A read source in the union; the scope narrows `internal`, not `public`; the endpoint first (chosen) | R-AUTHZ-035 | A client whose token is scoped elsewhere still installs public packages, as it would without the token; `internal` stays a credential's right, bounded like one | A narrowly scoped token reads more than its scope names, but only what anyone reads |
| (b) The scope narrows both | A level is read under the scope like a grant | Uniform | A CI job with a scoped token gets 404 for a public package that the same request without a token gets; npm sends the token to every URL of the registry host, so the job cannot drop it |
| (c) A level replaces the grants | Members read by their roles only where the level is `private` | One source per repository | Contradicts the union of R-AUTHZ-001 |

**Choice:** (a).

**Rationale:** the token scope protects what a credential can reach; a public read needs no credential, so a scope protects
nothing there and only breaks clients. The endpoint's exposure is different: it is a ceiling for every subject including the
anonymous one, so it binds levels as it binds grants (R-EP-013). The development agent would revisit this if a scoped token
must be kept from public content for a reason other than access, which would be a property of the client, not of the scope.

**Applied in the spec:** R-AUTHZ-035, R-AUTHZ-015 (`Allowed`), R-AUTHZ-001.

### Q-AUTHZ-270 · The wiki is the documentation Quader serves or shows apart from the files, never a file inside an artifact

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) What Quader serves or shows apart from the files (chosen) | npm's `readme` members, NuGet's README route, the README operation, T-19's documentation | Every surface is one Quader controls; a file the client downloads stays an artifact | A README inside a tarball reaches whoever downloads it (H-880) |
| (b) Also the README file inside an artifact | Redact or refuse the file | The wiki would be really hidden | Changes the bytes of an artifact: every digest, signature and lockfile integrity check breaks |
| (c) Every metadata member that is prose (description, release notes) | Hide them with the README | Wider | Descriptions are what a client shows in its list and search; hiding them breaks `npm search`, the NuGet gallery views and the repository list |

**Choice:** (a), with the table of R-AUTHZ-034 per format: npm the `readme` and `readmeFilename` of the full package document
and the README operation; NuGet the README route and the README operation; Ansible Galaxy the README operation and the
documentation surfaces of T-19; OCI, Debian and generic none.

**Rationale:** an artifact's bytes are fixed by its digest, so (b) is impossible without breaking every client that verifies.
(c) hides what clients need to choose a package. The gap that remains is recorded honestly as H-880. The development agent would
revisit this when a format adds documentation Quader generates (T-19 does), which joins the table.

**Applied in the spec:** R-AUTHZ-034; [formats/npm.md](formats/npm.md) R-NPM-010, [formats/nuget.md](formats/nuget.md)
R-NUGET-024, [formats/oci.md](formats/oci.md), [formats/debian.md](formats/debian.md).

### Q-AUTHZ-271 · A caller who reads the artifacts but not the wiki gets the refusal of a read on a wiki route, and documents without the wiki members

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-192](../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Route: refusal of a read; document: members absent; UI: tab absent (chosen) | R-AUTHZ-034's table | A client that reads the document keeps working (npm prints nothing for a missing `readme`); a wiki route answers like a missing one, so it tells nothing; a client without credentials gets the 401 it can answer | The caller is not told why there is no README |
| (b) A redacted document | `readme: "(hidden)"` | Explicit | A value that is not the package's README, cached and shown by clients as if it were |
| (c) 403 on the document | Refuse the whole packument | Clear | Breaks `npm install` for a caller who may install, the opposite of the owner's example |

**Choice:** (a).

**Rationale:** the owner's example demands that the artifacts keep working, which rules out (c); (b) puts invented content into
a document that clients cache and display. An absent member is what a package without a README has, so every client already
handles it. The UI follows: no tab, no request (R-UI-057). The development agent would revisit this if users ask why a README is
missing often enough to show a hint.

**Applied in the spec:** R-AUTHZ-034; [api-and-ui.md](api-and-ui.md) R-API-029, R-UI-057.

### Q-AUTHZ-272 · The wiki check is one coordinate part, asked through a route flag, a host question and a document extension

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.
This is the seam with T-19 (the documentation of Ansible Galaxy collections): its routes and members are wiki content and use
these forms; it defines no check of its own.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Coordinate.Part` in the decision point; `Route.Wiki`, `Host.WikiReadable`, `x-quader-part: wiki` and `ReadScope.MayReadWiki` as the only ways to ask (chosen) | One evaluation, three entry points by situation | The route flag decides before the handler and audits like every read; the question needs no audit for a member left out; the document extension names the management operations that serve wiki content, for their handlers and a test; the kit can check each | Five names to learn |
| (b) A new action `wiki` | Grants name it | Fine-grained grants | Every policy, role and preset changes; the owner asked for levels, not for an action |
| (c) Each format decides in its handlers | No contract change | Easy start | Nothing makes a new handler ask; the T-19 draft's own gate is one function per format |

**Choice:** (a). The Go contracts are in [visibility.go](../../internal/authz/visibility.go).

**Rationale:** grants stay as they are (a `read` covers both parts), so the only new input is the level of the part; a
coordinate field carries it through every path that already decides a read, listings included. The three forms match the three
situations a format meets, and the kit test of R-AUTHZ-034 makes a forgotten form visible. The development agent would revisit
this if a format needs a part that is neither artifacts nor wiki.

**Applied in the spec:** R-AUTHZ-034; [api-and-ui.md](api-and-ui.md) R-API-058; [architecture.md](architecture.md) R-ARCH-010.

### Q-AUTHZ-273 · Every listing and every feature that asks for `read` counts a read by a level

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-192](../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A read by a level is a read everywhere (chosen) | Repository lists, the package API, search, counts, vulnerability findings, setup snippets | What a caller can download it can also find; one rule | An internal user's repository list grows with every internal repository |
| (b) Levels only on the protocol routes | Lists show what grants give | Short lists | A caller can install what it cannot find; the UI breaks for the public visitor |

**Choice:** (a). A search over wiki text is a wiki read; a search over names and descriptions an artifacts read.

**Rationale:** R-AUTHZ-016 already requires that listings contain exactly what a caller may read; a level that reads but does not
list would break it in the other direction. `authz.ReadScope` gives a `ReadAll` shape to a repository a level opens, so the
filter stays one SQL predicate per repository (Q-API-165). The development agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-035 rule 7; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-012;
[api-and-ui.md](api-and-ui.md) R-API-029.

### Q-AUTHZ-274 · A virtual repository has levels of its own, and the anonymous subject still needs every member public

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-192](../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The virtual repository's artifacts level opens its gate; members by their own levels; rule 6 for the anonymous subject (chosen) | R-AUTHZ-035 rule 5 | Content is always decided on the member (Q-AUTHZ-1); an anonymous client never sees an incomplete merge it cannot tell from the real one | A public virtual repository over one internal member answers 401 to anonymous callers |
| (b) The gate's level is the lowest of its members' | Computed | No separate setting | Adding a member changes who may use the endpoint |
| (c) Drop rule 6 for public virtual repositories | Anonymous callers get the public part | Simpler | The dependency-confusion risk rule 6 closes: a public package of the name an internal member holds |

**Choice:** (a).

**Rationale:** rule 6 exists so that a client without credentials is challenged instead of resolving a name from the public
member that an internal member also holds; the levels do not change that risk. Members keep their own levels, so rearranging
members never opens content (R-AUTHZ-009). The development agent would revisit this if a public virtual repository over internal
members turns out to be a common wish, which would need namespace claims that the anonymous subject honours first.

**Applied in the spec:** R-AUTHZ-009 rule 6, R-AUTHZ-035 rule 5, R-AUTHZ-015.

### Q-AUTHZ-275 · A level reaches every replica through the grant index, the external flag through the principal cache

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-192](../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Levels in the grant index (`authz`, `repo_config`), the flag with the principal (`auth`) (chosen) | Each travels with what already carries its kind of fact | No new change area and no new cache; the bounds are the existing ones; a disabled user and an external user take effect on the same path | Two bounds to state |
| (b) The flag in the grant index as a set of external users | The index reads `app_user.external` | One cache | Every flag change rebuilds the index of every replica; the index would hold one entry per user |
| (c) A cache of its own for the levels | A change area `visibility` | Independent | A third bound and a third consistency rule |

**Choice:** (a). The namespace-claims index and a CI token's frozen bundle are no inputs; the rendition caches key on the wiki
answer per contributing repository.

**Rationale:** the grant index is built from projects and repositories in one snapshot already (R-AUTHZ-028), so a level costs a
column there. The flag is a user attribute resolved with the user's status and groups (R-AUTH-023), which is the path a disable
takes and which the job subject re-reads per batch (Q-AUTHZ-260). A group that marks its members external (owner, 2026-11-29)
takes the same path: the principal cache derives the status from the flag and the groups it holds in one entry. The development
agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-036, R-AUTHZ-028; [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-044.

### Q-AUTHZ-276 · The levels are columns, and the database holds the rules of the container

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Columns on `project` and `repositories`, a check for the wiki, a deferred constraint trigger for the project (chosen) | Migration `00073_visibility.sql` | The cascade is one `UPDATE`; the index reads a column, not the document; every writer (API, configuration as code, journal replay, move) is held to the rule by the database | The repository document maps two columns to one member |
| (b) Members of the repository's JSON document | As `hideExistence` | No mapping | The rule "never above the project" needs a lock and a JSON read per writer; the cascade rewrites documents |

**Choice:** (a). The repository document shows them as `visibility` (R-REPO-004); the trigger raises `AI008`.

**Rationale:** the guard of Q-AUTH-16 and the project guards of migration 00019 show that Quader puts cross-row rules into the
database when several writers exist. The development agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-033 (data model).

### Q-AUTHZ-277 · A project is seen by whom its level admits, and its members stay with its members

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-192](../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Listed and readable for its audience; the members list stays with members and `projects:read` (chosen) | `GET /api/v1/projects` lists visible projects without a role; `membership=true` lists only the caller's | An internal user who is a member of nothing still finds the internal projects whose content it reads; no user enumeration for the whole organization | A non-member does not see who maintains a project |
| (b) As GitLab: the members of a visible project are visible | The members list for every caller who sees the project | Transparent | Every internal user, and on a public project everyone, enumerates users and groups (H-392 in a wider form) |
| (c) Projects only for members | As before | Nothing new | The start page is empty for an internal user who reads half the installation |

**Choice:** (a).

**Rationale:** what a caller reads it should be able to navigate to, so the project of a readable repository is visible, which
R-AUTHZ-016 already says for a repository read by a grant. The members list names people and groups; nothing in the levels needs
it. The development agent would revisit this if the owner wants GitLab's member pages for internal projects.

**Applied in the spec:** R-AUTHZ-035 rule 8; [api-and-ui.md](api-and-ui.md) R-API-047, R-UI-041.

### Q-AUTHZ-278 · A public remote repository is filled by anonymous callers, and the write that opens it warns

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-192](../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The populate check as for a grant; warning `public_populates_remote` on the repository write (chosen) | R-AUTHZ-008 | The pull-through proxy behaves the same for every reader (Q-AUTHZ-4); the decision is made visible where it is made | Anyone can make Quader fetch upstream content |
| (b) Never populate for the anonymous subject | Cache only | No upstream traffic caused from outside | Inconsistent 404s for a public proxy, the reason Q-AUTHZ-4 rejected (c) |

**Choice:** (a); the warning `anonymous_populates_remote` of the policy API goes with the policy entries for `anonymous`.

**Rationale:** Q-AUTHZ-4 decided that a remote repository behaves alike for every reader and that frozen mirrors use
`cacheFillAction: deploy`; the levels change who reads, not that decision. The development agent would revisit this with Q-AUTHZ-4.

**Applied in the spec:** R-AUTHZ-008, R-AUTHZ-035 rule 6, Security notes.

### Q-AUTHZ-279 · A policy entry, a binding, a membership or an owner record that names `anonymous` or `authenticated` is refused

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 422 `principal_not_allowed` everywhere, the detail naming the levels; the row of `authenticated` deleted, the row of `anonymous` kept as the actor and refused by every granting table (chosen) | One answer for every write path, the database included (`AI009`) | A client that still writes such an entry learns what replaced it; no grant can reopen a closed repository | The old reason codes `anonymous_write_action`, `anonymous_dynamic_selector` and `authenticated_write_action` disappear |
| (b) `unknown_principal` | As for a name that does not exist | Nothing to explain | Hides that the concept moved |

**Choice:** (a). Migration `00075_principal_builtins.sql` deletes the entries that name either, deletes the row and the kind
`authenticated`, and adds the guard.

**Rationale:** the refusal must hold on every path (API, configuration as code, journal replay, `quader migrate` role bindings),
which the database guard makes certain, as for the project rules of Q-AUTHZ-203. The development agent records no revisit
condition.

**Applied in the spec:** R-AUTHZ-002, R-AUTHZ-003, R-AUTHZ-019, R-AUTHZ-021, R-AUTHZ-025, R-AUTHZ-026;
[identity-and-authentication.md](identity-and-authentication.md) R-AUTH-016.

### Q-AUTHZ-280 · Setting a project's level moves neither its version nor its ETag

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The level is no member of the version (chosen) | `PUT /projects/{projectKey}/visibility` compares `If-Match` with the project's version and leaves it as it is | `Project.version` keeps the meaning the document gives it (`displayName` and `description` only, Q-AUTHZ-185); a client that edits the name is not made stale by an administrator who changes the level | Two administrators who set the level at the same time are not told apart by the tag; the last write stands and both are audited |
| (b) The level bumps the version | The tag moves with every change of the project row | Two level writes are ordered | A rename in the UI fails with 412 after any level change; the document's statement about the version would be wrong |

**Choice:** (a). The comparison with `If-Match` still runs (a stale tag is 412, `*` is the deliberate blind write); an unchanged level
answers 200 with an empty `lowered`, writes no event and leaves the epoch.

**Rationale:** the level is decided once by an administrator and is audited with its before and after; the version protects the
fields a team edits together. The development agent would revisit this if two administrators contend for a level in practice.

**Applied in the spec:** R-API-057; the `Project` schema in `api/openapi.yaml`.

### Q-AUTHZ-281 · A write that raises a level asks for a recent authentication inside the write, against the level an absent member would take

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The service calls the caller's gate when a level rises, relative to the stored level on an update and to the level an absent member would take on a create (chosen) | The handler hands a function that is the shared recent-authentication check; the service calls it in the write's transaction, after the rules of the container passed and before anything is stored | Exact: a PATCH that names a level it already has asks for nothing, and a create that follows the installation's default asks for nothing | The refusal is raised from inside a transaction, which rolls back (nothing was written yet) |
| (b) The handler asks whenever the body names a level above `private` | A check on the body | No change in the services | A merge patch that repeats a `public` level asks again; a create that follows the default but is `internal` cannot tell the two apart |

**Choice:** (a). For a create the baseline is the lower of the installation's default and the project's level, so a repository
document that names no level takes it without a gate, and one that names a higher level asks for one. An absent `wiki` on a create takes
the lower of the baseline and the artifacts level; on an update an absent member keeps the stored level, also in a `PUT`, because a level
is not a setting to revert (a revert to the default could open content).

**Rationale:** R-AUTHZ-033 rule 4 asks for the authentication when a level rises, so the write is the place that knows whether it does.
The development agent would revisit this with the repository document's `PUT` semantics (R-REPO-011) if the owner wants omitted members
to revert here as well.

**Applied in the spec:** R-AUTHZ-033 rule 4, R-API-057.

### Q-AUTHZ-9160 · A lowered default level and a restricted level are journaled and replayed

Status: **Decided by the development agent** on 2026-12-28 (package GAP-1b) — selected from the options below; it stands until the owner
objects. Code: [journal_replay.go](../../internal/visibility/journal_replay.go). Tests:
`TestR_AUTHZ_036_OnlyWhatNarrowsTheVisibilitySettingsIsJournaled`, `TestR_AUTHZ_036_AReplayedVisibilitySettingOnlyNarrows` (unit),
`TestR_AUTHZ_036_ANarrowedVisibilitySettingStaysNarrowAfterARestore` (integration area `backup`).

Context: the change was not journaled, because it decides only later writes. After a restore to a point before it, the older and more open
default decided every creation, and an Owner could choose a level an administrator had taken away, until somebody noticed.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An entry only for what narrows, replayed onto the restored settings (chosen) | `{defaultLowered, levelsRestricted}` | A change that widens writes nothing a replay could apply; each part is applied on its own | The two parts can meet the rule that the default is never restricted |
| (b) An entry with both settings before and after, under the update rule | As `settings.auth.changed` | One form | A set that widens in one level and narrows in another is skipped or suspended as a whole, and there is nothing to disable |
| (c) A line in the restore's report | No replay | Little code | It is open until somebody reads the line |

**Choice:** (a). Where the parts meet, the lower default wins: `private` is the most closed level, so who may choose it opens nothing.

**Applied in the spec:** R-AUTHZ-036; [api-and-ui.md](api-and-ui.md) R-API-056, R-API-075; [ha-and-helm.md](ha-and-helm.md) R-HA-054.

### Q-AUTHZ-1300 · A repository write that widens asks for a recent sign-in inside the write

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Built: `widens` of
[widening.go](../../internal/repository/widening.go), called in `updateTx` and, for a create, `createBastions`; the sections' drafts,
[section-draft.ts](../../web/src/app/shared/section-draft.ts). Tests: `TestR_AUTHZ_033_AnUpdateThatWidensIsToldFromOneThatDoesNot` (unit),
`TestR_AUTHZ_033_AWriteThatWidensAsksForARecentSignInBeforeItStores` (integration area `repository`), a case in each section's spec.

Context: a session left open could point a remote repository at another upstream, lower one of its gates or send it out through a Bastion
(SR-251), while the same move of a well-known repository, and a raised level, asked for a recent sign-in.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The write asks when the document widens (chosen) | One function compares the stored document with the new one; the update asks behind every other rule, a create only for a Bastion it names | The form of Q-AUTHZ-281; only the edit that widens asks | The mark in the API document does not show it, so the operations' descriptions say it |
| (b) The mark on the replace, the patch and the batch | `x-quader-recent-auth: true` | One line per operation | A changed description asks for a sign-in after an hour |
| (c) A documented gap | No code | No work | The same act asks on a well-known repository, without a reason for the difference |

**Choice:** (a).

| Asks | Does not ask |
|---|---|
| another `remote.url`; an `extraHosts` pattern the stored document lacks; a stored `remote` section that does not load | a host removed; a cache time, a description, any other member |
| a signature gate switched off or accepting more anchors; `malware.onlyChecked` off; a weaker member of `vulnerabilities`; an `rpm.distribution` that takes the repository out of the advisories it was matched against | the gates tightened |
| a Bastion the stored document does not name; a create that names one | a Bastion taken off; a create of a remote, or with a gate left at its default |

Not asked on purpose: a remote added to the members of a virtual repository, `remote.integrity` and `remote.privateAddresses`; the function is
the place to add them. The product's own writes carry no question, and a token is never asked.
**Applied in the spec:** R-AUTHZ-033 rule 4; [api-and-ui.md](api-and-ui.md) R-API-007, R-API-057;
[repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-004, R-REPO-011, R-REPO-033; [bastion.md](bastion.md) R-BAS-134;
[signatures.md](signatures.md) R-SIG-061; [malware-scanning.md](malware-scanning.md) R-MAL-020;
[vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-002.

### Q-AUTHZ-282 · The cascade of a lowered project runs under the project's row lock, and a repository write takes the project's lock first

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `PUT .../visibility` locks the project row `FOR UPDATE`, lowers the repositories it names in the same statement chain and lets the deferred trigger (`AI008`) judge the end state; a repository create or update first takes the project `FOR SHARE` (chosen) | The order project, then repository, is the one a move uses | A repository written while its project is lowered either waits and sees the new level, or is lowered by the cascade; no state above the project commits | A project with very many repositories holds its lock for the length of one `UPDATE` |
| (b) Lower first, check later | No lock for the repository write | Shorter lock | `AI008` is raised at commit as a 500 for a race that a lock avoids |

**Choice:** (a). The lowered repositories raise their configuration version, notify `repo_config` and record `authz.settings.changed`
with the cause `project`, and the project notifies `authz` once: one write advances the epoch once (R-AUTHZ-028). A move into a
project of a lower level lowers the moved repository in its own transaction with the cause `move`. The cascade takes the repositories
in id order and `FOR NO KEY UPDATE`, the lock its update takes, so the `FOR KEY SHARE` that a first publish's pre-commit step holds on
remote members and claim owners never waits for it ([architecture.md](architecture.md) Q-ARCH-1118); a repository delete takes the
project `FOR SHARE` first as a create and an update do.

**Rationale:** the database already refuses the end state (Q-AUTHZ-276); the lock order makes the refusal a wait and not an error.

**Applied in the spec:** R-AUTHZ-033 rule 3, R-AUTHZ-036.

### Q-AUTHZ-283 · An administrator is whoever holds `security-settings:write` for the request

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The
restriction itself is the owner's (W-11, 2026-11-18); who counts as an administrator was left to the development agent.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The holder of `security-settings:write`, through its roles and within its token's scope (chosen) | The permission that changes the restriction exempts from it | Whoever could lift the restriction, set the level and restore it is not made to take three steps; one capability decides, the one Q-AUTHZ-267 already names for the installation's default; a narrowly scoped token of an administrator is held like anyone | A security administrator who is also an Owner of a project opens its repositories past the restriction |
| (b) The system role `admin` only (`content:bypass`) | The one role that holds everything | Narrowest | A security administrator sets the restriction and is bound by it; a role is not a capability, so a token's scope would not narrow it |
| (c) The capability of the object (`projects:write` for a project, `repositories:write-config` for a repository) | Whoever administers the object | No new question | A `repository-admin` (R-AUTHZ-012) would open every repository to the public past a restriction meant for it; `projects:write` is the `admin`'s alone, so for projects the rule would mean nothing |

**Choice:** (a). The API asks the decision point whether the caller holds `security-settings:write`, without an audit event, as it
asks for `repositories:write-config` (`writeCaller` in [repositories_api.go](../../internal/api/v1/repositories_api.go)).

**Rationale:** the restriction is a security setting of the installation, and R-AUTHZ-011 gives the authorization settings of this
page to `admin` and `security-admin`; exempting anyone who can remove the restriction anyway costs nothing, and exempting anyone else
would defeat it. The development agent would revisit this if the owner wants the security administrator, who holds no content right
through its role, bound as well.

**Applied in the spec:** R-AUTHZ-037; [api-and-ui.md](api-and-ui.md) R-API-076.

### Q-AUTHZ-284 · The default level is never restricted, and a restricted level never becomes the default

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The rule
is the owner's reference ("a restricted level must differ from the default"); its enforcement is the development agent's.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Both directions refused, 422 at the member that makes it so, and a check constraint (chosen) | Restricting the default and moving the default onto a restricted level are the same state | The default stays a level every creator may take, so the plain path of a create never fails; the database holds the rule for a restore or a direct write too | An administrator who wants to restrict the default changes the default first, in the same patch if it likes |
| (b) Restricting the default moves the default | The server picks another default | One step | A setting changes that the administrator did not touch |
| (c) Allowed; a create without a level by a non-administrator is refused | No rule | Flexible | Every Owner's create on the plain path fails |

**Choice:** (a). A patch may change both members at once; the result is checked. The pointer is `/restrictedLevels` when the patch
names the set, `/defaultLevel` otherwise. The UI disables the default's checkbox and a restricted level's default option (R-UI-140).

**Rationale:** the default exists so that a creator need not choose; a restricted default would make the plain path an
administrator's. The development agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-037 rule 1, the data model; [api-and-ui.md](api-and-ui.md) R-API-075.

### Q-AUTHZ-285 · An object keeps a restricted level, and only an administrator chooses one anew

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The owner's
reference keeps existing objects; the details are the development agent's.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Kept; naming the stored level is no choice; changing to a restricted level, lower or higher, is (chosen) | The restriction is about choosing | A repository keeps working and stays editable; the rule is one sentence: a level that differs from the stored one is a choice | An Owner whose public repository is restricted cannot go to a restricted `internal` on the way down; it goes to `private` or asks an administrator |
| (b) Restricting lowers every object that has the level | A cascade like a lowered project | What the setting says holds everywhere at once | A setting meant for future choices closes existing content without a warning; which level it lowers to is a second question |
| (c) Kept, and any lowering allowed, a restricted target included | Lowering is always safe | Simpler for Owners | Restricting `private` (keeping content open) would be undone by a lowering; the rule would depend on the direction |

**Choice:** (a). An update compares each part it names with the stored part: the same level passes, another level must be one the
caller may choose. A part the update does not name stays as stored (Q-AUTHZ-281).

**Rationale:** "only administrators are able to create private, internal or public projects" is a rule about choosing; (a) applies it
to every choice and to nothing else, whichever level is restricted. The development agent would revisit this if the owner wants a
restriction to close existing objects too, which would be a cascade with its own confirmation.

**Applied in the spec:** R-AUTHZ-037 rule 2; [api-and-ui.md](api-and-ui.md) R-UI-141.

### Q-AUTHZ-286 · A create that names no level takes the highest level the caller may choose, and is refused when there is none

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The
owner's brief asked to decide between the next lower level and a refusal, with the reason.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The highest level at or below the one it would take that the caller may choose; 403 when none is left (chosen) | A restricted upper bound falls to the next lower free level | The plain path of a create keeps working; the fallback is always more closed, never more open; the repository defaults show the result before the create | A repository may start more closed than its project's level suggests |
| (b) Refuse the create | The level it would take is restricted | Nothing silent | An Owner's plain create fails in an internal project as soon as `internal` is restricted, against the rule that the plain path needs no level |
| (c) Take the restricted level, because nobody chose it | The administrator chose the project's level | No fallback | An Owner gets, without choosing, the level the restriction keeps from it; the restriction is bypassed by leaving the field empty |

**Choice:** (a). It applies to each absent part of a repository create, the wiki after the artifacts; a project create without a
level takes the default, which is never restricted (Q-AUTHZ-284), and falls back the same way only while `public` is unavailable
([Q-AUTHZ-540](#q-authz-540--while-public-is-unavailable-the-default-level-counts-as-at-most-internal)). The refusal names the level the part would have taken.

**Rationale:** the fallback moves only towards `private`, so it never opens what the restriction keeps closed, and it keeps the
creation form's plain path free of a level (CLAUDE.md, "simple by default"). (c) would make the restriction depend on whether the
field was sent. The development agent would revisit this if restricting `private` (to keep content open) becomes common, where the
fallback is often empty and (b) is what happens anyway.

**Applied in the spec:** R-AUTHZ-037 rule 3; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-063 (the defaults).

### Q-AUTHZ-287 · The refusal is 403 `visibility_level_restricted`, after the rules that bind everyone

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 403 with its own code and the member in `errors[]`, after the container rules and `public_not_allowed` (chosen) | The caller lacks a right an administrator has | The status says "not you"; the code says why; the pointer lets a form mark the field; a rule nobody may break is named first | A form that maps 403 to "no access" must read the code |
| (b) 422 `validation_failed` with a field code | As the container rules | One shape for every level rule | 422 says the document is wrong; it is right for an administrator |
| (c) 409 | As `public_not_allowed` | — | 409 is a state of the installation that binds everyone; this binds a caller |

**Choice:** (a), in the order of R-AUTHZ-038.

**Rationale:** each level refusal has the status of what it is about: the document (422), the installation (409), the caller (403),
the session (401). The development agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-037, R-AUTHZ-038; [api-and-ui.md](api-and-ui.md) R-API-057; the problem catalog
([codes.go](../../internal/errs/codes.go)).

### Q-AUTHZ-288 · A cascade, a move and a replay are no choices, and changing the restriction changes no stored level

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Only a level a caller names in a write of its project or repository is a choice (chosen) | The cascade, a move, a replay and a restore set levels as they do | A lowering always succeeds, which is what closes content in a hurry (Q-AUTHZ-265); a restore reproduces what was stored | A cascade can leave a repository at a restricted level an Owner could not have chosen |
| (b) A cascade that would land on a restricted level lands lower | The restriction holds after every write | Every stored level obeys the setting | The administrator's lowering of a project closes repositories further than asked; the result depends on a setting it did not touch |

**Choice:** (a).

**Rationale:** the restriction keeps a caller from opening, and none of these writes opens; R-AUTHZ-037 rule 2 already lets an
object keep a restricted level. The development agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-037 rule 4.

### Q-AUTHZ-289 · The restricted levels are an array column beside the default, held by a check constraint

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `restricted_levels text[]` on the row of `visibility_settings`, with a check for the levels and against the default (chosen) | Migration `00077_visibility_restricted.sql`, an expand step | One row, one version, one `ETag` for both settings; the database refuses a restricted default on every path | Uniqueness is the service's (it stores a normalized set) |
| (b) A table of one row per restricted level | Normalized | Uniqueness by a key | A second table and a join for a set of at most two values; the rule against the default needs a trigger |

**Choice:** (a). The service stores the set in the order `private`, `internal`, `public`, each once, and the API answers it so.

**Rationale:** the settings are read in the transaction of every write of a level (R-AUTHZ-033 rule 1); one row keeps that one
statement. The development agent records no revisit condition.

**Applied in the spec:** R-AUTHZ-037 (data model); [api-and-ui.md](api-and-ui.md) R-API-075.

### Q-AUTHZ-295 · The security dashboard opens for the holder of `content:metadata-read`

Status: **Decided by the owner, 2026-11-18** (W-17: "Sichtbar nur für Instanz-Auditoren und Instanz-Administratoren"); the
capability that carries the rule **decided by the development agent** — selected from the options below; it stands until the
owner objects.

Context: the dashboard's operations (`GET /api/v1/vulnerabilities/findings`, `…/summary`, `…/trend`, `…/findings/export`, the
finding and the advisory) need an authenticated caller and answer with the findings it may read (R-VULN-019); a triage needs
`vulnerabilities:triage` and read on the finding. What reads every project is `content:metadata-read` (Q-AUTHZ-172), held by
`admin` (every capability) and `auditor` ([roles.go](../../internal/authz/roles.go), `roleCaps`). `vulnerabilities:triage` is held by
`admin`, `auditor` and `security-admin`; `security-admin` has no `content:metadata-read`, so it triages only what it reads through
grants. The admin area's entry *Security* was shown for either capability.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `content:metadata-read` (chosen) | The section, the entry, the route and the search's suggestion ask for it | The capability that makes the page what it is, a view over every project; exactly the owner's two roles; a capability, not a role name, so a token's scope narrows it like every other system item | A holder of `vulnerabilities:triage` alone (`security-admin`) loses the entry it had in the admin area |
| (b) `vulnerabilities:triage` or `content:metadata-read`, as before | No change of who | `security-admin` keeps an entry | The page is shown to a role the owner did not name, and for it the dashboard lists only the findings of the projects it reads, under a heading that claims every project |
| (c) The role names `admin` and `auditor` | A check of `roles` | Literally the owner's words | Roles in the UI where everything else asks for capabilities (R-UI-005); a role that gains the capability later would not see it |

**Choice:** (a). No capability is taken from a role and none is added. **Point for the owner:** `security-admin` holds
`vulnerabilities:triage` and saw the admin area's *Security* entry; it now has no dashboard and triages on the screens of the
projects whose repositories it may read. Giving it the dashboard means giving it `content:metadata-read`, read on the metadata of
every repository, which this change does not do. **Rationale:** the rule is "who may see every project's findings", and that is
what the capability says. The development agent revisits it when the owner decides on `security-admin`.

**Applied in the spec:** [api-and-ui.md](api-and-ui.md) R-UI-158, Q-UI-622. Code:
[navigation.ts](../../web/src/app/core/navigation.ts) (`SECURITY_DASHBOARD_CAPABILITY`),
[auth-guard.ts](../../web/src/app/core/auth-guard.ts) (`capabilityGuard`).

### Q-AUTHZ-296 · A repository's service account holds its actions at the account, not through policies

Status: **Decided by the owner (2026-11-19): (a)**, as the development agent had built it.
The rule "rights are given once, at the account" is the owner's (W-26 decision 13, 2026-11-19).

Context: a project's service account is granted through its project's policies (Q-AUTHZ-175). A repository has no policies of its
own, and the owner proposed nothing for the rights of a repository's account beyond "at the account".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A set of actions on its repository stored at the account (chosen) | A new grant source | The owner's words; one screen for the account and its rights; a move of the repository carries the rights; nothing to check on every policy write | A grant source beside policies and roles: INV-9 and R-AUTHZ-001 change, the evaluation and the explanation learn it |
| (b) The project's policies, restricted to its repository | A policy entry naming the account must select exactly its repository | No new grant source | Every policy write must check its selectors against the accounts it names; a move drops the grants with the old project's policies |
| (c) A project service account with a token narrowed to the repository | — | Nothing new | The owner chose a kind of its own on three levels (decision 12) over this, which was the development agent's proposal |

**Choice:** (a).

**Rationale:** the account of a repository exists for that repository only, so its rights are a property of it; the evaluation adds
one map lookup. The development agent would revisit this if include and exclude patterns are needed for such accounts, which would
make them policies.

**Applied in the spec:** R-AUTHZ-039, R-AUTHZ-001; INV-9 in [README.md](README.md);
[identity-and-authentication.md](identity-and-authentication.md) R-AUTH-046.

### Q-AUTHZ-297 · A repository's service account moves with its repository and is deleted with it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Moves with it, renamed `sa:<new project>/<repo>/<name>`; deleted with it (chosen) | The account belongs to the repository | Systems that use the token keep working after a move; no orphan | The principal's stored name changes, which audit events of before name differently (`moved` records both) |
| (b) A move is refused while the repository has accounts | — | Names never change | Moves need the accounts deleted and recreated first, with new secrets for every system |
| (c) The accounts are deleted by a move | — | Simple | A move breaks every system silently |

**Choice:** (a). **Rationale:** the rights are on the repository, which keeps its ID. The development agent would revisit this if a
stored principal name must be immutable for a consumer of the audit trail. **Applied in the spec:** R-AUTHZ-039;
[identity-and-authentication.md](identity-and-authentication.md) R-AUTH-046; [repositories-and-proxy.md](repositories-and-proxy.md)
R-REPO-060.

### Q-AUTHZ-298 · Download limits and usage are three capabilities; the Owner of a project holds none of them

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `limits:read`, `limits:write`, `usage:read`; the Owner by role declaration (chosen) | — | The auditor reads usage without changing limits; a monitoring token can be scoped to `usage:read`; the Owner's reach stays inside its project | Three capabilities more |
| (b) `settings:read`, `settings:write` | Reuse | No new names | The auditor holds `settings:read` but a token for monitoring would read every setting; usage with addresses is not a setting |
| (c) One capability `limits` | — | Fewer | The auditor could not read without writing |

**Choice:** (a). `security-admin` reads both and writes none: raising a limit is the instance administrator's (owner, decision 14).
**Applied in the spec:** R-AUTHZ-040, R-AUTHZ-010.

### Q-AUTHZ-300 · The project `upstream` has no members, policies or accounts; administrators act through their capabilities

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a project has members with roles, policies, service accounts and CI mappings, administered by its Owner (R-AUTHZ-026). The
project `upstream` holds only the product's repositories (the amendment of Q-AUTHZ-206 of 2026-11-20); the owner gave their
administration to the installation's administrators and an admin page.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) None of them; administrators act through `repositories:read-config` and `repositories:write-config`, global policies grant what a level does not (chosen) | Every project object of `upstream` is refused with 409 `managed_by_product`, in the API and in the database | The project stays the product's; nobody is the Owner of a repository that every team lists; one place, the admin page, decides | An administrator who wants a group to read a `private` well-known repository writes a global policy |
| (b) Administrators are its Owners | The `owner` role for the holders of `projects:write` | The project screens work as for any project | An Owner creates, moves and deletes repositories, which the product forbids here; two ways to administer one thing |
| (c) Members allowed, policies and accounts not | Reader roles for groups | A group reads a `private` well-known repository without a global policy | A role is a project's grant for every repository of it, which here means every public registry at once |

**Choice:** (a).

**Rationale:** what an Owner does is exactly what the product keeps for itself here, and what a reader role would do is better said by
a level or by a global policy that names the repository. The development agent would revisit this if administrators need to delegate
the admin page to a group without system roles; then a capability of its own.

**Applied in the spec:** R-AUTHZ-041, R-AUTHZ-026; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-066 (the database
guard `AI010`).

### Q-AUTHZ-301 · The project `upstream` is stored `public` and seen by whoever reads one of its repositories

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a repository's level is never above its project's (R-AUTHZ-033 rule 2), and an administrator may make a well-known
repository `public` (owner). A project is seen by whom its level admits (rule 8 of R-AUTHZ-035).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Stored `public` and fixed; the project is seen through its repositories, not through its level (chosen) | Rule 2 always passes; rule 8 has one exception | Every level an administrator chooses works; an installation whose repositories are all off shows no empty project to anybody | One exception to rule 8 |
| (b) The project's level follows the highest level of its repositories | Raised and lowered with them | No exception to rule 8 | Every level write of a repository writes the project too; the cascade of rule 3 would run backwards |
| (c) No level for this project; rule 2 skips it | — | — | The database's guard (AI008) and every reader of the project's level learn an exception |

**Choice:** (a). It is not listed in `publicObjects`; its `public` repositories are.

**Rationale:** the project is a container the product owns; its level only has to let the repositories take theirs, and who sees it is
best decided by what they can read in it. The development agent would revisit this if the project ever holds something to read of its
own.

**Applied in the spec:** R-AUTHZ-041, R-AUTHZ-035 rule 8; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-066;
[api-and-ui.md](api-and-ui.md) R-API-056 (`publicObjects`).

### Q-AUTHZ-302 · `internal` admits every signed-in subject that is not external, so a team's CI job reads a well-known member by its level

Status: **Decided by the owner on 2026-11-20.**

Context: the owner's bulk action makes the well-known repositories `internal`. The development agent's reading of 2026-11-11
(R-AUTHZ-030, Q-AUTHZ-268) admitted to `internal` only users who act through a session or a personal token and are not external; under
it a team's CI job, its service accounts and its external members read what grants name, no project can grant on `upstream`
(R-AUTHZ-041), and no global policy can name every CI job. A team's pipeline would have got its local packages through its virtual
repository and none of the public ones. This feature's first specification therefore lifted the read: a grant or a role on a virtual
repository let its subject read an `internal` or `public` member of `upstream` through it (then R-AUTHZ-042, ADR-210). The question how
a CI job reaches the central repositories went to the owner.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A lift through the virtual repository (first specified, withdrawn) | A grant or a role on the virtual repository reads an `internal` member of `upstream` through it | Works under the narrow reading of `internal` | A second way to read beside the level, for one project only; it would have opened an `internal` registry to a team's external members through the team's grants, which no administrator sees |
| (b) `internal` admits every signed-in subject that is not external, technical subjects included (chosen) | A CI token and a service-account token read an `internal` repository; a user flagged external and that user's tokens do not; a request through a Bastion reads as without it | One rule for every repository and every channel; no exception for `upstream`; a pipeline reads what its people read | A technical credential of one project reads the `internal` repositories of every project, as the project's people do |

**Choice:** (b), the owner's: "internal sind alle angemeldeten User (auch technische) außer User und seine Tokens die das
external-flag tragen. Internal ist einfach eine Sichtbarkeit für ein Projekt. Ist das Projekt privat, braucht man eine spezifische
Einladung um das Projekt zu sehen. Ist es intern, kann man es als nicht externer und angemeldeter User direkt sehen und lesen. Für
Schreiben braucht es wieder eine gesonderte Berechtigung. Ist es public, darf jeder lesen, auch nicht angemeldete User, Schreiben ist
nicht möglich."

**Consequence for this feature: no lift is needed.** A member of `upstream` is decided through a team's virtual repository as every
member is, on its own level and the grants that name it (R-AUTHZ-009 rule 2): an `internal` well-known repository is read by the
team's CI jobs and its service accounts by its level, and not by a user flagged external, who reads the virtual repository's local
members and skips the central member silently (R-REPO-019 step 4), and whose 404 does not name a placeholder it would not read
(R-REPO-072). Two corrections of the owner on the same day hold for it as well: a request through a Bastion reads by `internal` like
any other request, the Bastion being a channel through which a subject has the same rights, while the exposure rules keep deciding
what an endpoint serves (R-EP-012, R-EP-013); and a service account carries no external flag, "Ein Service-Account für ein Projekt ist
IMMER ein direkter Zugang zum Projekt. Mit genau den Berechtigungen die der Service-Account hat.": it reads what is `internal` and, in
its project, exactly what it was given. The external flag stays a user's (R-AUTH-044) and reaches that user's own tokens.
R-AUTHZ-042, ADR-210, H-1020 and the reason `allow.via_virtual` went with the lift; R-AUTHZ-042 and ADR-210 stay unused. The owner's
definition itself is R-AUTHZ-030 ([Q-AUTHZ-268](#q-authz-268--every-authenticated-subject-is-internal-except-a-user-flagged-external-that-users-tokens-and-the-token-of-a-public-ci),
[bastion.md](bastion.md) Q-BAS-148); a Bastion's own registration is not internal (Q-AUTHZ-320).

**Applied in the spec:** R-AUTHZ-041 (who reads through a virtual repository, the worked rows), R-AUTHZ-009;
[repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-072 (the sentence only for a caller who would read the member),
R-REPO-074; [api-and-ui.md](api-and-ui.md) R-UI-187 (the sentence of **Switch all on**).

### Q-AUTHZ-303 · `repositories:write-config` administers the well-known repositories

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `repositories:read-config` reads, `repositories:write-config` writes; a restricted level needs `security-settings:write`; recent authentication to raise a level and to set an address or an account (chosen) | The capabilities that already administer every project's repositories | `admin` and `repository-admin` hold it; the auditor reads; the restricted-level rule of W-11 holds unchanged | — |
| (b) A capability of its own (`upstream:write`) | A new system scope item | Delegable separately | A role holding `repositories:write-config` can already create a remote of any upstream in any project |
| (c) `settings:write` | As an installation setting | It reads like a setting | The objects are repositories, with documents, items and audit as such |

**Choice:** (a).

**Rationale:** whoever may configure every project's remote repositories may configure the central ones; the restricted levels and
recent authentication guard what is wider. The development agent would revisit this if the owner wants the page delegable without
the repository administrator's other rights.

**Applied in the spec:** R-AUTHZ-041; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-069, R-REPO-073;
[api-and-ui.md](api-and-ui.md) R-API-007, R-API-083.

### Q-AUTHZ-304 · A finding of a well-known repository is read through a team's virtual repository and triaged by the triage capability

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a team that listed `upstream/npmjs` gets its public packages from there, so their findings live on `upstream/npmjs`, whose
Owner is nobody (R-AUTHZ-041).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read by whoever reads the repository, by its level or a grant, also on the version and package views of a virtual repository, in `npm audit` and in the report filtered by the virtual repository; triaged by `vulnerabilities:triage` only (chosen) | R-VULN-013 and R-VULN-019 unchanged | A block set on a central version holds for every team; a team cannot lift it for others | A team cannot dismiss a finding for itself; its project report lists its own repositories' findings unless filtered by its virtual repository |
| (b) Each team triages its view of a central finding | Triage per project | A team's own judgement | One version would be blocked for one team and allowed for another through the same repository |
| (c) The project report lists every finding of every listed well-known repository | — | Visible by default | A team would see what other teams fetched through the central repository, and a long list of findings in packages it never used |

**Choice:** (a). A team that wants its own triage keeps a remote of its own.

**Rationale:** a central repository has one state per version; who changes it must be someone every team trusts with it, which is what
the triage capability is. The development agent would revisit this if teams need dismissals of their own; then dismissals per
project, a model of their own.

**Applied in the spec:** R-AUTHZ-041; [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-013, R-VULN-019 (unchanged).

### Q-AUTHZ-305 · A caller sees the project `upstream` through a repository of it that serves

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-AUTHZ-301 shows the project to "a caller that reads one of its repositories". A well-known repository that is switched off
answers `404 repository_disabled` to every request, but its level may already be `internal` (an administrator set it before switching it
on). Does such a repository show the project?

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Only a repository that serves counts: switched on, not being deleted, not a system repository; read by its level or a grant (chosen) | `readsUpstream` in [projects_api.go](../../internal/api/v1/projects_api.go) | The project appears when there is something to read in it, which is what R-AUTHZ-041's criterion says ("once upstream/npmjs is active and internal") | A level set ahead of the switch-on shows nothing yet |
| (b) Any repository the caller's level or grants admit | The decision alone | One question fewer | An installation whose registries are all off but set to `internal` shows an empty project to everyone |

**Choice:** (a). `scanner-trivy` never counts: it answers no client.

**Rationale:** the project is a container the product owns and holds nothing of its own; a caller should find it when it leads somewhere.
The development agent would revisit this if administrators want teams to see the switched-off registries in the project.

**Applied in the spec:** R-AUTHZ-041.

### Q-AUTHZ-306 · A repository of `upstream` that does not serve is listed and suggested only to the holders of `repositories:read-config`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded in
part by the owner's [Q-UI-2396](api-and-ui.md#q-ui-2396--a-registry-that-is-off-is-not-shown-in-the-main-area)** (2026-12-19): a
registry that is off is listed and suggested to nobody, a holder of `repositories:read-config` included; the rule below holds for the
system repositories, which have no state.

Context: since the owner's Q-REPO-388 every preset repository is `internal` from its create, switched off. The list of repositories
(`GET /api/v1/repositories`) and the search's suggestions show what the caller reads by level and grant, and neither the grant index
nor the level knows `disabled`: every signed-in user who is not external would find the twelve switched-off registries there while
the project that holds them stays hidden (Q-AUTHZ-305).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The rule of Q-AUTHZ-305 for the repositories too: to a caller without `repositories:read-config`, a repository of the project `upstream` is listed and suggested only while it serves (switched on, not being deleted, no system repository) (chosen) | `upstreamServes` in [upstream_repositories_api.go](../../internal/api/v1/upstream_repositories_api.go), used by the project's sight, `visibleRepositories` and the suggestions (from the replica's snapshot) | A team sees a registry where it sees the project: once it is on; one predicate for the three places; no query more per keystroke | A direct read of `GET /api/v1/projects/upstream/repositories/<key>` still answers by level, as for any repository |
| (b) Leave the lists as the decision makes them | Nothing to build | — | Twelve rows nobody can use in every user's list and in the search, of a project the user cannot open |
| (c) Add `disabled` to the grant index | The decision hides them | One place | Changes the index every read uses, for a rule that only lists need |

**Choice:** (a). The member picker of a virtual repository reads its own operation (Q-API-364) and shows the switched-off registries
to whoever writes a member list.

**Rationale:** a switched-off registry answers `404 repository_disabled` to every request, so listing it leads nowhere; Q-AUTHZ-305
already decided that for the project. The development agent would revisit this if teams should see which registries they could ask
an administrator for.

**Applied in the spec:** R-AUTHZ-041. Test: `TestR_REPO_069_TheProductKeepsTheProjectUpstream` (Q-AUTHZ-301 subtest: before and after
one switch-on, the list and the suggestions of a plain user).

### Q-AUTHZ-320 · A Bastion registration is not internal; a Bastion reads for the caller it forwards for

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the owner's rule makes every authenticated subject internal but a user flagged external (Q-AUTHZ-268), and calls the
Bastion a channel. A Bastion registration is authenticated too: its `bst` token proves it on the Bastion interface
([bastion.md](bastion.md) R-BAS-004, R-BAS-005). Read as a technical subject like any other, it would be internal. Today its token is
refused by type on every route but the interface (`TestR_BAS_005_ABastionTokenIsNoCredentialOnAnyOtherRoute`), the interface routes
decide no read for the registration (handshake, check, feed, download intake), and on a forwarded request only the caller's
credential decides.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Not internal; the decision point gives the kind `bastion` an empty principal set and no level but `public` (chosen) | The Bastion reads nothing on its own credential beyond what it does today; what it serves is decided on the caller it forwards for | "A channel" in the owner's sense: the caller's rights pass through it, the Bastion adds none of its own; a stolen `bst` token stays worth only the interface | One more exception to "every authenticated subject" |
| (b) Internal like every technical subject | The kind `bastion` reads by `internal` in the decision point | One rule with no exception | Dormant today (no route decides for the kind), but the first route that does would serve every `internal` repository on the Bastion's own credential, independent of any caller - the opposite of a channel |

**Choice:** (a). It is the open point of this rule for the owner: if he means the registration to count as a technical subject
like any other, (b) is one line in `Subject.Internal` and the test of R-BAS-004.

**Rationale:** the Bastion holds no grant, role, membership or ownership by design (R-BAS-004), so that what reaches the internet
through it is always some caller's right. The development agent would revisit this if the owner wants the registration internal.

**Applied in the spec:** R-AUTHZ-030; [bastion.md](bastion.md) R-BAS-004; code: [visibility.go](../../internal/authz/visibility.go)
(`Subject.Internal`), `TestR_BAS_004_ABastionRegistrationIsNeverInternal`.

### Q-AUTHZ-321 · The subject carries no mark of a Bastion

Status: **Superseded by [Q-AUTHZ-342](#q-authz-342--a-bastions-distribution-is-a-ceiling-in-the-decision-point-carried-by-the-subject)**
on 2026-11-27: the owner's words of R-BAS-134 are the later rule that needs the channel. The subject carries the Bastion again, as the
ceiling of what it distributes, and still not as a change of who the caller is. Before: **Decided by the development agent** — selected
from the options below; it stands until the owner objects.

Context: the rule of 2026-11-11 needed a mark on the subject (`Subject.ViaBastion`), set by the edge from the recognition of a
forward and by the check for its caller ([bastion.md](bastion.md) Q-BAS-151). The owner's rule (Q-AUTHZ-268) no longer reads it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Remove the mark, the context value the check set and the code that read them (chosen) | The edge builds the same subject for a forward and for a direct request | Nothing can make the channel matter again by accident; no unused field on the type every decision takes | A later rule that needs the channel adds it again |
| (b) Keep the mark unread | — | Ready for a later rule | A field no decision reads, which a later change could read without a requirement |

**Choice:** (a). The recognition result stays in the request's context for the Bastion's own needs (the admission of an interface
route, the handshake, the download intake, the marking of a forwarded answer), none of which decides what a caller reads.

**Rationale:** the subject is what authorization decides on; what it does not decide on does not belong on it. The development agent
records no revisit condition.

**Applied in the spec:** R-AUTHZ-030; [bastion.md](bastion.md) R-BAS-008, R-BAS-011, Q-BAS-151; code:
[authz.go](../../internal/authz/authz.go) (`Subject`), [subject.go](../../internal/api/edge/subject.go) (`SubjectOf`),
[bastion_check_api.go](../../internal/api/v1/bastion_check_api.go).

### Q-AUTHZ-340 · The malware scanner reads one blob of one repository that holds it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The frame is the
owner's (2026-11-20, [malware-scanning.md](malware-scanning.md) Q-MAL-7): a route that names no format, with a token for one digest. The
subjects are `system:vuln-scanner-trivy` and `system:malware-scanner-clamav` since [ha-and-helm.md](ha-and-helm.md#q-ha-373--every-name-an-operator-or-an-auditor-reads-of-a-scanner-unit-carries-its-tool) Q-HA-373 (2026-11-21); the text below keeps the names of its
day.

Context: `system:image-scanner`'s rule is decided in the decision point by the repository and the image name its grant names
(R-AUTHZ-015); a blob token names a digest and the repository it is read through, and its route is no route of a format.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The route decides: the token's repository exists, is local or remote, is not disabled, and holds an item over the token's digest; no level, grant or block counts (chosen) | One fixed rule in one handler | The rule cannot be widened by a binding; a private or blocked blob is readable, as the scan needs; the decision point keeps one system rule | A second place that decides a system subject's read |
| (b) Through the decision point, with a coordinate of the repository and the item's path | The image scanner's way | One place for every decision | The route knows a digest, not a path; it would pick one of the item's paths to ask about |

**Choice:** (a). **Applied in the spec:** R-AUTHZ-002; [malware-scanning.md](malware-scanning.md) R-MAL-006.

### Q-AUTHZ-341 · A member a Bastion does not distribute takes no part in the resolution through it

Status: **Decided by the development agent** on 2026-11-27 (W-41's plan, D14) — selected from the options below; it stands until the
owner objects.

Context: R-AUTHZ-043, [bastion.md](bastion.md) R-BAS-134. A virtual repository of `platform` may hold members of `upstream` or of another
project ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-071); an administrator allows `platform` for a Bastion and its
Owner chooses the virtual repository.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The addressed repository and every member the resolution reads must be distributed; a member that is not takes no part, as a member the caller may not read (chosen) | Every byte that leaves through a Bastion was chosen twice | The administrator's list holds also for `upstream`'s caches; a member added later does not leak | A distributed virtual repository over an undistributed member serves less through the Bastion than at the door |
| (b) The addressed repository only, as an endpoint's exposure (Q-EP-11) | One check | Allowing `platform` would send `upstream`'s caches out past the administrator's list, and a member added later leaks |

**Choice:** (a). The member neither shows nor narrows the shape: it is skipped, not refused. **Applied in the spec:** R-AUTHZ-043;
[bastion.md](bastion.md) R-BAS-012; code: [decide.go](../../internal/authz/decide.go) (`publicThroughout`),
[reach.go](../../internal/authz/reach.go), [distribution.go](../../internal/authz/distribution.go).

### Q-AUTHZ-342 · A Bastion's distribution is a ceiling in the decision point, carried by the subject

Status: **Decided by the development agent** on 2026-11-27 (W-41's plan, D16) — selected from the options below; it stands until the
owner objects. It supersedes [Q-AUTHZ-321](#q-authz-321--the-subject-carries-no-mark-of-a-bastion), whose condition is met: a rule
that needs the channel, the owner's of 2026-11-27 ([bastion.md](bastion.md) R-BAS-134).

Context: R-AUTHZ-043. The distribution must hold for a forward, the check, the read shapes, lists, member selection, the populate check
and the public catalogue, for every subject.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Subject.Bastion`, set by the one conversion from a recognized forward, by the check for its caller and by the catalogue's renderer; `Decide` applies the distribution beside the exposure, before `content:bypass`, on the addressed and the coordinate's repository; every action but `read` refused; the refusal the answer of a missing repository (chosen) | The exposure's place, proven: one check covers every question the decision point answers | A member on the subject again, which Q-AUTHZ-321 removed |
| (b) A filter in the Bastion's recognition stage on the addressed repository | No change of the decision point | Misses a virtual repository's members, the shapes, the lists and the catalogue's reads |
| (c) A second exposure rule per Bastion | Reuses the rules | A Bastion has no endpoint of its own, and rules per package are not what the owner asked |

**Choice:** (a). The member is a ceiling and nothing else: it changes neither who the caller is nor whether it is internal
(R-AUTHZ-030). **Applied in the spec:** R-AUTHZ-043, R-AUTHZ-030; [bastion.md](bastion.md) R-BAS-008, R-BAS-011;
[endpoints.md](endpoints.md) R-EP-013; code: [authz.go](../../internal/authz/authz.go) (`Subject`),
[subject.go](../../internal/api/edge/subject.go), [bastion_check_api.go](../../internal/api/v1/bastion_check_api.go),
[wire_bastion_catalogue.go](../../internal/app/wire_bastion_catalogue.go).

### Q-AUTHZ-343 · A path pattern that restricts is refused on a repository whose packages have no path

Status: **Decided by the owner on 2026-12-01** (option (c)). The part on grants the save cannot see is the development agent's,
selected from the second table; it stands until the owner objects.

Context: H-720 of [formats/debian.md](formats/debian.md), which this decision closes (removed from that page). An APT archive has no document per package, nor has a ClamAV database, so the
decision point decides such a package and each of its versions without a path (Q-AUTHZ-250, Q-AUTHZ-255), and a grant or a token scope
with any path pattern matched no such question: its holder saw no package of the repository in the package screens, the search and the
version lists, while the pool route served each file the pattern admitted. Nothing was exposed; the half state confused. The owner was
shown three options:

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Leave it | The half state stays, stated as a gap | No work | A grant that seems to work hides every package |
| (b) Give a Debian package its pool folder as a path | `pool/<prefix>/<source>/` stands for the package | Folder patterns narrow packages | A binary package's folder is its source package's, which another package shares; ClamAV has no such folder |
| (c) Refuse the pattern (chosen) | A path pattern that restricts is not allowed on such a repository, and the refusal says why | The writer learns at once that paths cannot narrow these packages | Narrowing goes by package names only |

The owner's words: "Ich denke wir können hier nicht sinnvoll einschränken und sollten das auch so kommunizieren indem wir eine
Einschränkung (mit Hinweis) nicht erlauben. Ich tendiere zu C."

**Choice:** (c), for every format whose packages have no path. A format says so in `catalog.Facts.NoPackageDocument`, with the reason
the refusal quotes ("an APT archive has no document per package"); kit check 10 holds its `PackageDocumentPath` to it, so a future format
without package documents is refused the same way by the line the kit already asks of it. A pattern restricts unless it is absent or the
include list holds `**`: every exclude pattern, and every include pattern of a list without `**`, is refused. `**` admits every path, so a
path set whose include holds it admits a package without a path too.

| Writer | Refusal | Sentence |
|---|---|---|
| Policy (global, project), `validate-policy` | 422 `invalid_pattern` at `/resources/paths/{include,exclude}/<i>`, each restricting pattern, `repository` on the problem | names the repository, the format's reason, and package names as the way to narrow |
| Exposure rule (endpoint, a Bastion's endpoint) | 422 `invalid_pattern` at `/paths/…/<i>`, `repository` on the entry | the rule exposes the repository whole where the format narrows no package on an endpoint (ClamAV) |
| Token scope (personal, technical) | 422 `invalid_scope` | as for a policy |
| CI inline grant (system, project) | 422 `invalid_pattern` at `/grants/inline/<n>/paths/…/<i>`, `repository` on the entry; a template restricts whatever it renders to | as for a policy |

The screens say the sentence in their language from the `repository` member. Declared configuration carries no path pattern
(`authz.role_bindings` binds system roles, `bastions.declared` and `ci.issuers` hold none), and the importer copies packages, not grants,
so neither has anything to refuse.

The save cannot see a repository that a selector comes to cover after it (a policy on `@any`, a token scope on `it/*`, a CI selector
rendered at the exchange), nor a grant stored before this decision:

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Fail closed, as before (chosen) | The patterns admit no package of such a repository and decide its files on their paths | Nothing is exposed; no change to the decision point | The half state of H-720 for exactly these grants |
| (b) The pattern is ignored for that repository | The grant reads the repository whole | No half state | Fails open: an exclude written for other repositories would expose this one |
| (c) The grant does not reach that repository at all | Neither packages nor files | No half state, nothing exposed | A per-format rule in the decision point's compilation for a case the save already refuses where it can |

**Choice:** (a). The package screens and the search list no package of the repository for such a grant; R-AUTHZ-024's effective
permissions are not built, and once they are, a package of the repository lists no principal through such a grant while a pool path does.
A stored policy shows the refusal at its pattern the next time the editor opens it (the editor validates as it loads), and its next save is
refused until the pattern goes or the selector narrows; a stored token keeps its scope until it is revoked; a stored CI mapping and an
exposure rule are refused at their next save.

**Rationale:** a path pattern on these repositories can only hide packages, never narrow them, so the writer should hear it where the
pattern is written. Package names narrow both formats; on a Debian repository a principal with package-scoped `read` downloads the
package files it may read but cannot use the repository as an APT source (R-DEB-004, Q-DEB-20), so an audience that runs `apt` gets a
repository of its own. Failing closed for the grants the save cannot see keeps the decision point unchanged and exposes nothing. The
development agent would revisit (a) of the second table if such grants turn out common, by (c).

**Applied:** R-AUTHZ-005, R-AUTHZ-021, Q-AUTHZ-255 (the table's Debian and ClamAV rows), [endpoints.md](endpoints.md) R-EP-012,
[formats/debian.md](formats/debian.md) (H-720 closed), [formats/clamav.md](formats/clamav.md) R-CLAMAV-008,
[architecture.md](architecture.md) R-ARCH-010 check 10, ADR-174 (the catalog fact). Code:
[path_nopackage.go](../../internal/authz/path_nopackage.go), since 2026-12-23
[path_patterns.go](../../internal/authz/path_patterns.go) for a token scope and a CI inline grant, over the repositories their writer may
read ([Q-AUTHZ-466](#q-authz-466--a-path-pattern-that-is-wrong-only-for-a-hidden-repository-is-taken-and-names-nothing)), `compileSet` in [pattern.go](../../internal/authz/pattern.go),
[validate.go](../../internal/authz/validate.go), [exposure_service.go](../../internal/authz/exposure_service.go),
[tokens_api.go](../../internal/api/v1/tokens_api.go), [ci_mappings_api.go](../../internal/api/v1/ci_mappings_api.go),
`Facts.NoPackageDocument` in [catalog.go](../../internal/formats/catalog/catalog.go), check 10 in
[checks.go](../../internal/formats/formattest/checks.go); the screens
[field-errors.ts](../../web/src/app/shared/field-errors.ts), [exposure-rule-editor.ts](../../web/src/app/features/endpoints/exposure-rule-editor.ts),
[mapping-editor.ts](../../web/src/app/features/ci/mapping-editor.ts). Tests: `TestR_AUTHZ_005_APathPatternThatRestrictsIsRefusedWhereThePackagesHaveNoPath`,
`TestR_AUTHZ_005_AnIncludeOfEveryPathAdmitsAPackageWithoutAPath`,
`TestR_AUTHZ_005_ATokenScopeAndACIInlineGrantRefuseAPathPatternWherePackagesHaveNoPath`,
`TestR_AUTHZ_005_EveryFormatSaysWhetherItsPackagesHaveAPath`, the defect `claims-no-document` of `TestR_ARCH_010_Defects`.

### Q-AUTHZ-344 · A name reservation is a manual claim with owners

Status: **Decided by the owner on 2026-12-06** (#32-D1 "Option A", #32-D2 "Option A"). The details of
the second table are the development agent's; they stand until the owner objects.

Context: H-21. A project role cannot be narrowed by name patterns (`project_role.go`), so every Developer
of a project could start any new name, also under another team's prefix; a manual claim was already said
to "reserve a scope or prefix before its first publish", but only for resolution (R-REPO-023).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A claim with owners (chosen) | A manual claim of a local repository may name owners: only they, or a holder of `manage`, publish a new name under it, and the name belongs to them; a claim without owners works as before | One object answers where a name resolves from and who starts names under it; the claim's grammar, API, journal and index are reused, and every format with claims gets it | Edited where the claims are, in the repository |
| (b) A reservation beside the claims | Its own object, API and screen; creating one creates a claim | — | Two objects for one intent; a reservation without its claim leaves dependency confusion open |
| (c) A reservation across the installation | nuget.org's model, set by an administrator | — | Crosses projects, the unit of delegated administration; the administrator becomes a bottleneck |

For generic repositories the owner chose (a) of #32-D2: they stay out (H-21).

| Question | Answer |
|---|---|
| Who writes a reservation | `manage` on the repository (`global` also `repositories:write-config`), with recent authentication: a reservation's owners decide who may publish, as an owner change does |
| Whom a name under it belongs to | The reservation's owners, reason `reserved` (rule 2), also when `manage` or `content:bypass` published it; a reservation without owners leaves it to rule 2 |
| Names already owned | Keep their owners; the write warns `reservation_names_owned` with the number of names under the pattern whose owners are not all the reservation's (no names: the caller need not read their owners) |
| Several reservations over a name | The most specific reserved claim; an unreserved claim does not take part |
| Last owner deleted | `reserved` is a column, so the reservation stays closed; it may be written back with `[]` |
| `packageOwnership: off` | A new reservation is refused there (422 `not_applicable`); switching ownership off warns `reservations_inert`, the reservations stay and may be written with the other claims |
| The owners | Those of R-AUTHZ-018's table, resolved as R-AUTHZ-019 resolves an owner (`unknown`, `principal_not_allowed`, `outside_project`, `outside_repository`); at most 100 per reservation, a team being a group |
| A restore | A reservation created and an owner removed are journaled with `repository.claims_changed` and re-applied (R-AUTHZ-031); a replay adds owners only to a claim that is no reservation in the restored database, and only owners whose principal or CI issuer it holds. A reservation the restored database holds loses the owners the entry of its creation does not name, unless they were added after that act or the database holds the act |
| NuGet | A search result's `verified` is `true` for an ID claimed under a reservation that still covers it, the protocol's meaning ([formats/nuget.md](formats/nuget.md) R-NUGET-010) |
| `GET …/owners` | Names the reservation that covers the name now |

**Applied:** R-AUTHZ-018 (rules 1 and 2, the data model), R-AUTHZ-019, R-AUTHZ-016's table, H-21,
[repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-023, [formats/nuget.md](formats/nuget.md) R-NUGET-010,
[formats/ansible.md](formats/ansible.md) R-ANS-008, [api-and-ui.md](api-and-ui.md) R-API-007. Code:
[reservation.go](../../internal/authz/reservation.go), `judge` in [ownership.go](../../internal/authz/ownership.go),
[reservations.go](../../internal/repository/reservations.go), [journal_replay_reservations.go](../../internal/repository/journal_replay_reservations.go),
migration `00211_namespace_claim_reservations`. Tests: `TestR_AUTHZ_018_AReservationDecidesTheFirstPublishUnderItsPattern`,
`TestR_AUTHZ_018_AClaimUnderAReservationRecordsItsOwners`, `TestR_REPO_023_AReservationIsAManualClaimWithOwners`,
`TestR_NUGET_010_AReservedIDIsVerified`, and in the integration areas `TestR_AUTHZ_018_AReservationRefusesAndAdmits` (authz) and
`TestR_NUGET_010_AnIDClaimedUnderAReservationIsVerified` (nuget).
### Q-AUTHZ-360 · An installation may run without an administrator, and a project without an Owner

Status: **Decided by the owner on 2026-12-06**.

Context: Quader refused every change that would leave no active user or service account holding `admin` while the local
administrator was disabled (409 `last_admin`, [Q-AUTHZ-70](#q-authz-70--what-last_admin-counts-and-which-changes-it-guards)), the
dormancy task spared such a user, `quader migrate` stopped on a declaration that removed the last one (Q-AUTHZ-171), and an Owner
could not remove or demote a project's last Owner (409 `last_owner`,
[Q-AUTHZ-217](#q-authz-217--the-last-owner-of-a-project-is-removed-or-demoted-only-by-an-administrator-of-quader)). The owner's
words: "LastAdminGuard ist ein Konzept das ich ablehne. Es soll ausgebaut werden. Es ist möglich und teilweise auch Sinnvoll eine
Instanz ohne Admin zu betreiben und den lokalen Admin nur auf verlangen über die Helm Values zu konfigurieren. Da wir
hochverfügbarkeit unterstützen, kann der lokale Admin jederzeit ein oder ausgeschaltet werden." And: "Auch last_owner wird nicht
benötigt. Wenn ein Projekt keinen Owner mehr hat, wird ggf. ein lokaler Admin konfiguriert und dieser weißt einem Projekt einen
neuen Owner zu."

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep the guards | As before | A slip cannot leave the installation or a project without its administration | Friction the owner rejects; an installation cannot be run deliberately without an administrator |
| (b) No guard (chosen) | Every change that ends the role `admin` or the last Ownership succeeds like any other; the local administrator, switched on in the Helm values, is the way back | One rule for every change; an installation may be run without an administrator on purpose | A slip leaves the installation or a project without its administration until someone switches the local administrator on |

**Choice:** (b). Unbinding `admin` (the API and `quader migrate`), disabling or deleting its last holder, deleting the holder's group,
removing the holder from it, and the dormancy task's disable succeed whether or not an administrator is left; the lock on the `admin`
bindings went with the count. A project's last Owner is removed or demoted by an Owner, itself included, as by a holder of
`projects:write`. The error code `last_admin` is gone, and `last_owner` answers only the removal of a package name's only owner
(R-AUTHZ-019), where `release=true` decides whether the name is released. Recovery: an administrator of Quader assigns a new Owner;
where the installation has no administrator either, the operator names the local administrator's Secret in
`secrets.breakGlass.existingSecret` (R-AUTH-014), signs in with it, binds `admin` or names the Owner, and may remove the Secret again.
The journal replay still prints a line when no administrator is left (R-HA-054).

**Rationale:** the owner's decision. The development agent records no revisit condition.

**Applied:** R-AUTHZ-010, R-AUTHZ-022, R-AUTHZ-026, R-AUTHZ-031 (the replay table), Q-AUTHZ-171;
[identity-and-authentication.md](identity-and-authentication.md) R-AUTH-021 (the dormancy task); [api-and-ui.md](api-and-ui.md)
R-API-033, R-API-047, R-UI-005, R-UI-041, R-UI-270. Code: `LastAdminGuard` removed from
[guards.go](../../internal/auth/principal/guards.go) and its callers, the queries `IdentityLockAdminBindings`, `AuthzAdminBindings`
and `ProjectOwnerCount` removed, `checkLastOwner` removed from [members.go](../../internal/project/members.go); the screens
[role-bindings.ts](../../web/src/app/features/roles/role-bindings.ts), [principal-roles.ts](../../web/src/app/shared/access/principal-roles.ts),
[project-members.ts](../../web/src/app/features/projects/project-members.ts). Tests: `TestR_AUTHZ_022_TheLastAdministratorIsUnbound`,
`TestR_AUTHZ_010_TheLastDeclaredAdministratorIsRemoved`, `TestR_AUTHZ_022_TheLastAdministratorGoesLikeAnyOther`,
`TestR_AUTH_021_DormancyDisablesTheLastAdministrator`, `TestR_AUTHZ_026_AProjectMayHaveNoOwner`, and the subtests on the last
admin binding of `TestR_AUTHZ_022_RolesAndBindingsOverHTTP` and `TestR_AUTHZ_022_RoleBindings`.

### Q-AUTHZ-361 · The shape of the effective read

Status: **Decided by the development agent** for #113 (2026-12-06), within the owner's #32-D1 "Option A"; it stands until the owner
objects.

Context: the page of a name and a package's details must say who may publish there (R-UI-220, R-API-048); R-AUTHZ-024
named the effective read's list and gate but not how ownership, a reservation and a namespace enter it.

| Question | Answer |
|---|---|
| Who may publish, per principal | `publish`, R-AUTHZ-018 rule 1 applied to the principal's actions with the name's owners and the reservation that decides it: `bypass`, `none`, `manage`, `free`, `owner`, `not-owner` (R-AUTHZ-024); `null` outside a local repository, where nothing is published |
| A user who owns through a group | Counts as `owner`: the read asks the memberships of the listed users and service accounts in the owning groups in one query, as a session carries its groups |
| The page of a name | `namespace` (the namespace as R-UI-220 names it) instead of a package: the verdict is the one of a new name of it under the most specific reservation that covers every name; a reservation that covers some names decides only those, and the read does not list it |
| Whether a principal reaches the whole namespace | `covers`: `all` only where proven (a pattern that is a literal with one trailing wildcard and covers the prefix, as a claim's `Within`), `some` where a pattern may narrow inside it or a path pattern applies |
| CI mappings | Every enabled mapping of the system tier, and of the repository's project, whose inline grant reaches the coordinate; a grant whose selectors or patterns hold a template is `conditional` with its `template` |
| What is not listed | A disabled principal; the local administrator, which holds `admin` while it is switched on and is no principal a grant names; `content:metadata-read`, which reads metadata and never an artifact; the members of a group, and a CI mapping that carries a group's grants, which are listed through the group |
| The level | `visibility`, once: a level reads for every internal subject or every request, no principal of its own |
| Paging, audit | No paging: the principals of one repository are its policies' entries, its project's members, its accounts and the role bindings with `content:bypass`. No audit event for an answer, as for every read of the policies; a refusal is audited as every refused decision |
| The gate | R-AUTHZ-024's: `policies:read`, or `manage` on the coordinate (a namespace: on the repository), after a read of it so that a hidden repository answers as a missing one |

**Applied:** R-AUTHZ-024, [api-and-ui.md](api-and-ui.md) R-API-034 and R-UI-220. Code: [holders.go](../../internal/authz/holders.go)
(`Engine.HoldersOn`), [effective.go](../../internal/authz/effective.go) (`Ownership.Effective`),
[effective_api.go](../../internal/api/v1/effective_api.go). Tests: `TestR_AUTHZ_024_TheHoldersOfACoordinate`,
`TestR_AUTHZ_024_ThePublishVerdict`, `TestR_AUTHZ_024_HowAGrantPatternCoversANamespace`,
`TestR_AUTHZ_024_R_API_034_TheEffectiveReadTakesOneCoordinate` (unit) and
`TestR_AUTHZ_024_EffectiveReadGate` (integration, authz).

### Q-AUTHZ-380 · The identity provider reaches every user but the local administrator through SCIM

Status: **Decided by the owner on 2026-12-06** (SCIM D2).

Context: under Q-AUTHZ-69 only who may bind roles may change a principal that holds one. SCIM's connector holds no role
([identity-and-authentication.md](identity-and-authentication.md) Q-AUTH-660), so the question was how far the identity provider
reaches. The owner's words: "Option A, einzig der lokal Admin kann nicht gesteuert werden. Ein Konzept wie der "letzten Admin" gibt es
bei uns nicht. Darum kümmern wir uns nicht."

| Option | What the identity provider can do | For | Against |
|---|---|---|---|
| (a) Everything for what it owns (chosen): create, rename, disable and delete any user, and fill its groups fully, also one an administrator bound to a role | Its groups decide who holds a role once an administrator binds one to them in Quader | The trust already given to OIDC group sync; offboarding reaches administrators | A leaked SCIM token, or an IdP administrator, can make an account a role holder (H-2730) |
| (b) Take away from anyone, give to no role holder | Disables and removals always work; an addition to a role-bound group answers 403 | The IdP never makes an administrator | An IdP assignment to an administrators' group silently does nothing in Quader |
| (c) Never touch role holders | Q-AUTHZ-69 as it is | No change | Deactivating an administrator at the IdP does not reach Quader |

**Choice:** (a), with exactly one exception: the local administrator, which SCIM never sees (`404` on every route) and never
changes. There is no rule that keeps a last administrator ([Q-AUTHZ-360](#q-authz-360--an-installation-may-run-without-an-administrator-and-a-project-without-an-owner)).
The SCIM caller passes no `roles:write` check; the binding of a role to a SCIM group stays an administrator's act in Quader.

**Rationale:** the owner's decision. The development agent records no revisit condition.

**Applied:** R-AUTHZ-011 (Q-AUTHZ-69's note); [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-039. Code:
[scim.go](../../internal/auth/principal/scim.go) (`Caller.SCIM`), [service.go](../../internal/scim/service.go). Test:
`TestR_AUTH_039_SCIMProvisioning`, the subtest under D2.
### Q-AUTHZ-400 · The shape of the decision explanation

Status: **Decided by the development agent** for the permission explainer (2026-12-06, the plan of the explainer and delegated
policy management, X1); it stands until the owner objects.

Context: R-AUTHZ-024 named the explanation's question, its gate and a few steps; the screens of R-UI-028, the policy editor's "Test
this policy" (R-UI-027), the no-access state (R-UI-003) and a package's own-verdict line need the whole trace, and R-API-034 says
the trace must be the evaluator's own.

| Question | Answer |
|---|---|
| How the trace is made | The evaluator records its checks into a trace that only an explanation's evaluation state carries; every decision of a request carries none and pays one nil check per step. The decision of each action is the evaluator's, and a property test over random policies, memberships, account grants and token scopes holds it to the decision of a request (`TestR_AUTHZ_024_TheExplanationIsTheDecision`) |
| Every action, or up to the first refusal | Every action is explained in full, each alone as R-AUTHZ-023's check decides it (a read as a metadata read, any other action as a write); the decision is the first refused action's in the order asked. A "why not" that stopped at `read` would hide the `deploy` that was asked |
| Ownership | For `deploy` on a name of a local repository where ownership is checked: the rule of R-AUTHZ-018 as a publish of the next version meets it, read without a lock and without the precheck's count and audit, in the effective read's words (`bypass`, `owner`, `manage`, `free`, `not-owner`) |
| The shadowing check | Stated, never probed: it may ask an upstream (R-REPO-048), and an explanation contacts none |
| The populate check | Named for a read of a remote repository; it decides no asked action. An endpoint's `cache_fill` is not read: a question with an endpoint is answered as on one that fills caches |
| An endpoint | Optional; without one no exposure is applied and the answer says so (`coordinate.endpoint: null`); an endpoint the configuration does not hold is 422 |
| A group | What membership in the group gives: its grants, its project role and its system roles, for a member that is external where the group marks its members external (R-AUTH-044, [Q-AUTHZ-451](#q-authz-451--a-group-is-explained-for-an-external-member-where-it-marks-its-members-external)), so the level `internal` reads only for a group without the switch |
| A CI mapping without a token | Its policy grants, directly and through its groups, are definite; an inline grant whose selectors or patterns render from a job's claims is a `conditional` source, and a refused action it may give is `conditional`. A publish under a `bind_project` grant claims for the job's project, which only a token names: a refusal for that alone is `conditional` |
| A principal or a token without a working credential | A disabled or locked principal, a revoked or expired token: status 401 with the one step that says so |
| The words of a step | Each step carries a short English sentence (`detail`) besides its codes, for a copy as text and a client without the screens |
| Audit and metrics | None: an explanation reads the policies as the effective read does (Q-AUTHZ-361), and counting it would falsify `quader_authz_decisions` |
| Bound | At most six actions, each one decision's work on the index; one principal or token lookup; at most two read-only transactions |

**Applied:** R-AUTHZ-024, [api-and-ui.md](api-and-ui.md) R-API-034, [endpoints.md](endpoints.md) R-EP-013. Code:
[explain.go](../../internal/authz/explain.go) (the trace, `Engine.traceActions`), [explain_service.go](../../internal/authz/explain_service.go)
(`Ownership.Explain`), [explain_subject.go](../../internal/auth/explain_subject.go) (`auth.ExplainResolver`),
[authz_explain_api.go](../../internal/api/v1/authz_explain_api.go). Tests: `TestR_AUTHZ_024_ExplainTheWorkedTrace`,
`TestR_AUTHZ_024_TheExplanationIsTheDecision`, `TestR_AUTHZ_024_ExplainOwnership`, `TestR_AUTHZ_024_ExplainSources`,
`TestR_AUTHZ_024_ExplainGate`, `TestR_AUTHZ_024_R_API_034_TheExplanationTakesOneQuestion`,
`TestR_AUTHZ_024_AGroupThatMarksItsMembersExternalIsExplainedForAnExternalMember`,
`TestR_AUTHZ_024_TheExplanationResolvesAGroupWithItsSwitchOfExternalMembers` (unit) and the subtests R-AUTHZ-024 of
`TestR_CI_015_APackageIsBoundToTheProjectThatFirstPublishesIt` (integration, ci: `explainACIToken`).

### Q-AUTHZ-401 · Who may ask an explanation about whom

Status: **Decided by the development agent** for the permission explainer (2026-12-06, X1); it stands until the owner objects.

Context: R-AUTHZ-024 required `policies:read` for every explanation; the screens of R-UI-003 and a package's own-verdict line
explain the caller to itself, and an explanation of another principal names that principal's groups.

| Caller | May ask about | What the answer names |
|---|---|---|
| Every signed-in caller | Itself (neither `principal` nor `token`), and its own tokens by ID; a narrowed token only itself (R-AUTH-029) | Its own principal set and project role, the policies that grant it, its token's scope. A repository it may not read answers as a missing one, byte for byte (R-AUTHZ-016); the owners of a name only where it may read the package (R-API-048) |
| `policies:read` and `identities:read` (admin, security-admin, auditor) | Any principal | Everything, the principal's groups included |
| … and `tokens:read` | Any token | Everything; without `tokens:read` a foreign token answers 403 |
| Anyone else naming a principal or a token not its own | — | 403 naming the permissions, before the reference is resolved; the same for a token that does not exist |
| A CI token | — | 403 `ci_token_restricted` (Q-CI-18); a job's refusal is explained by a holder of `tokens:read` with the token's ID |

`identities:read` beside `policies:read`: every role that holds `policies:read` holds `identities:read` too, but a token's scope can
carry `policies:read` alone, and the explanation of a person names the person's groups, which only `identities:read` reads
(R-AUTH-018). A project's Owner or Maintainer reads who holds what on a coordinate through the effective read (Q-AUTHZ-361) and does
not explain a person: that would name its groups (H-392 is not widened).

**Applied:** R-AUTHZ-024, [api-and-ui.md](api-and-ui.md) R-API-034, the security page
[permissions.md](../security/permissions.md#why-a-subject-can-or-cannot-act). Test: `TestR_AUTHZ_024_ExplainGate` (unit) and the
subtests R-AUTHZ-024 of `TestR_CI_015_APackageIsBoundToTheProjectThatFirstPublishesIt` (integration, ci).
### Q-AUTHZ-420 · Delegated policy management is one fixed rule for a project's policies

Status: **Decided by the development agent on 2026-12-06**, in the planning round of that day under the owner's rules.

Context: R-AUTHZ-025 had a manager of any policy, project or instance-wide, and a setting `authz.delegation.mode` with three
modes (only the actions it holds, every action but `manage`, every action), which no code had. A project's Maintainer holds
`manage` on every repository of the project but writes no policy; a project's Owner writes them all. Several teams in one large
project then ask the Owner for every person added to their policy.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) As specified | Project and instance-wide policies, the setting with three modes | The whole form of the catalogue | A setting nobody asked for (the owner's rule: no knob unasked, 2026-11-29); a manager of an instance-wide policy needs a way into the admin area |
| (b) Project policies, one fixed rule (chosen) | A manager the project's Owner named adds and removes entries of that policy with at most the actions it holds there, never `manage`, never its own entry; no setting; instance-wide policies stay with administrators | A team inside a large project manages its own policy; only the Owner names managers; reuses the project's Policies screen and the editor | A team that wants a manager to grant more than it holds asks the Owner |
| (c) Not built | Projects are the delegation (R-AUTHZ-026) | Nothing to build | A team inside a project asks its Owner for each change |

**Choice:** (b), as the planning round wrote it ([the plan's decisions](../projektplan/decisions.md#2026-12-06--the-planning-round-of-the-global-features)): "delegated policy management (R-AUTHZ-025)
as project policies with one fixed rule (a manager the project's Owner named may add and remove entries of that policy with at most
the actions it holds there, never `manage`, never its own entry; no mode setting; instance-wide policies stay with administrators)".
Decided with it:

- The rule measures the actions an entry gains and loses, not the actions it ends with: an action an Owner gave that the manager
  does not hold stays when the manager changes another action of the entry, and blocks the entry's removal. A manager therefore
  never removes another manager.
- A full writer is never a manager: the rule narrows only a caller that is neither a holder of `policies:write` nor an Owner of
  the project.
- The manager sees every entry, its own and those it cannot change read-only with the reason (R-UI-270), not only the entries it
  may change, as the catalogue's "see only the entries the API lets them change" had it: a hidden entry would make the difference
  it saves and the answer it gets incomprehensible ([Q-UI-1820](api-and-ui.md#q-ui-1820--a-delegated-manager-sees-every-entry-and-changes-those-within-its-rule)).
- A manager finds people through the project's principal lookup, as the Owner does; this widens who can read names by prefix
  ([H-2790](../security/delegated-administration.md#h-2790--a-delegated-manager-reads-the-installations-names-by-prefix)).
- No migration: the policies a caller manages are one query over `authz_project_policy_entry` by its principal set, which the index
  on `principal_id` serves.

**Rationale:** the delegation stays inside the details (policies); the plain path stays members and visibility; it serves the case
projects do not, several teams in one large project; and a mode setting would be a choice nobody asked for. The development agent
revisits it when the owner asks a manager to grant more than it holds.

**Applied:** R-AUTHZ-025 (rewritten), R-AUTHZ-021 (the API table), the action table (`manage`), the restore table (no setting);
[api-and-ui.md](api-and-ui.md) R-API-008 (`delegatedManager`), the policies table, R-UI-027, Q-UI-1820. Code:
[delegate.go](../../internal/authz/delegate.go), `AsDelegate` in [validate.go](../../internal/authz/validate.go), the update of
[store.go](../../internal/authz/store.go), the query `AuthzDelegatedPolicies`, `delegateAdmits` in
[authorize.go](../../internal/api/v1/authorize.go), [project_policies_api.go](../../internal/api/v1/project_policies_api.go),
`GetAuthzMe` and `ValidatePermissionPolicy` in [authz_api.go](../../internal/api/v1/authz_api.go); the screens
[policy-editor.ts](../../web/src/app/features/permissions/policy-editor.ts),
[project-policies.ts](../../web/src/app/features/projects/project-policies.ts), [navigation.ts](../../web/src/app/core/navigation.ts).

### Q-AUTHZ-421 · The triggering user bounds each contribution it is frozen for

Status: **Decided by the development agent on 2026-12-09**, when R-CI-024's evaluator was built; it stands until the owner objects.

Context: R-CI-024 intersects "the mapping's grant" with the triggering user's own permissions. A CI token unites the contributions of
several mappings (one per tier, R-CI-007), and only some of them may name a triggering user; R-AUTHZ-014's pseudocode had one bound for
the whole token.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Per contribution (chosen) | A contribution allows an action when it gives it and, if bound, its user allows it; the token allows when any contribution allows | The bound narrows exactly the mapping that asked for it; a system mapping without one is not cut by a project mapping that has one | One more question per bound contribution |
| (b) The whole token | One bound for the union | Simple | A project Owner's mapping would narrow what the system administrators' mapping gives the same job |
| (c) Only the derived grants | The bound applies to the service accounts and claim groups | — | The mapping's own grants, the case R-CI-024's criterion names, would stay unbounded |

**Choice:** (a). The bound applies to everything the contribution gives: its policies, listed groups, inline grants, claim groups and
service accounts. A disabled, deleted or unknown user allows nothing, so a bound contribution of such a user gives nothing at use time.
**Rationale:** the tiers stay independent (R-CI-007); the bound only narrows. The development agent would revisit it if an
administrator asks one mapping's bound to cover the whole token.
**Applied:** R-AUTHZ-014, R-CI-024; `ciGrantedBy`, `userAllows` and `ciGrantsAt` of [ci.go](../../internal/authz/ci.go), `allowedAction`
of [decide.go](../../internal/authz/decide.go); `TestR_CI_024_TheTriggeringUserBoundsEachContributionItIsFrozenFor`.

### Q-AUTHZ-422 · The bound is the user's whole decision on the same coordinate

Status: **Decided by the development agent on 2026-12-09**, when R-CI-024's evaluator was built; it stands until the owner objects.

Context: "the user's own permissions" can be read as the user's grants alone or as everything that decides for the user.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The user's whole decision (chosen) | The evaluator decides the same action on the same coordinate for the user: grants, groups, project roles, capabilities, levels, the external flag, under the request's endpoint and Bastion, without a scope and without a CI part | A job can do what its person could do there, no more; one decision procedure, no second rule set | A user's capability (`content:bypass`) lets the bound pass; it never adds to what the contribution gives |
| (b) The user's grants only | Policies of the user and its groups | Narrower | A project Developer, who deploys through a role and holds no grant, could never deploy through a job |
| (c) Grants and roles, no capabilities | — | — | A second evaluator that drifts from the first |

**Choice:** (a). The answers are kept per token's grant set and coordinate (without the version, which only the endpoint's exposure
reads and the request's own decision applied), so a listing asks each user once per row. The user is the stage's read of the request
(Q-AUTH-666), never the token's cache.
**Rationale:** the bound is "what the person could do here", which only the evaluator answers. An administrator as the triggering user
gives a job exactly the mapping's grant and no capability of the administrator. The development agent would revisit the capability
pass if an owner wants an administrator's job narrowed beyond the mapping.
**Applied:** R-CI-024; `boundUser`, `userAnswers` and `userAllows` of [ci.go](../../internal/authz/ci.go).

### Q-AUTHZ-423 · A bound CI token is internal only through an internal user and never narrows a public read

Status: **Decided by the development agent on 2026-12-09**, when R-CI-024's evaluator was built; it stands until the owner objects.

Context: a CI token is internal (R-AUTHZ-030), so it reads `internal` repositories. A bound token whose user is external, or gone, would
read through the level what its person cannot.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Internal when a contribution that has not ended is unbound or bound to an active internal user; a `public` read is never bound (chosen) | The bound turns the status off and never on; R-AUTHZ-035's public read needs no credential, so no bound narrows it | A job reads no more by a level than its person; public stays public | A bound token of an external user loses `internal` reads its mapping's grants would not give |
| (b) Always internal | As before | Simple | An external person's job reads every internal repository |
| (c) Bound reads by level too | — | — | Narrows a public read, which needs no credential (R-AUTHZ-035) |

**Choice:** (a).
**Rationale:** the level is a grant of its own; the bound has to reach it, and only where a credential matters. A contribution whose
own time is over (Q-CI-47) gives the token no level, as it gives it no grant, also while the token lives on through another one.
**Applied:** R-AUTHZ-030, R-AUTHZ-035, R-CI-024; `Internal` and `ciInternal` of [visibility.go](../../internal/authz/visibility.go).

### Q-AUTHZ-424 · A bound contribution takes no fast path, is never the user's ownership and names no user

Status: **Decided by the development agent on 2026-12-09**, when R-CI-024's evaluator was built; it stands until the owner objects.

Context: the evaluator answers listings and the read of a whole repository by shortcuts over a token's contributions, package
ownership counts the identities a token writes with (R-AUTHZ-018), and an explanation names the sources of a decision (R-AUTHZ-029).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Shortcuts only for unbound contributions, the user never an owner identity, the refusal `deny.triggering-user` without the user (chosen) | A bound contribution is decided per coordinate; the job writes as its mapping and repository, not as its person; an explanation says the bound refused | The shortcuts cannot skip the bound; a person who leaves keeps no names; an explanation does not reveal who triggered a job | A listing of a bound token decides each row |
| (b) The user as an owner identity | Names follow the person | — | A job would claim names for a person who never published |
| (c) Name the user in the explanation | More detail | — | The issuance record is where an administrator reads the person (Q-CI-107) |

**Choice:** (a). `deny.triggering-user` is the reason when a contribution gives the action and every one that does is bound to a
user who lacks it.
**Rationale:** each shortcut is a decision; the bound must hold in all of them. The development agent would revisit the per-row cost if
a measurement shows bound tokens' listings slow.
**Applied:** R-AUTHZ-018, R-AUTHZ-029, R-CI-024; `ciReadShape`, `ciActsEverywhere`, `ciReadsByPath`, `ciWriteOf` and `ciIdentities` of
[ci.go](../../internal/authz/ci.go), `ReasonTriggeringUser` of [errors.go](../../internal/authz/errors.go), the grant step of
[explain.go](../../internal/authz/explain.go).

### Q-AUTHZ-425 · The kit holds every protocol route to the action of its row

Status: **Decided by the development agent** (step 3.8 of the format readiness plan); it
stands until the owner objects.

Context: R-AUTHZ-007's rows were shown per format by an integration test that starts an installation, seeds principals with one
action each and sends every row's request twice (npm, NuGet, OCI, Debian, Ansible: 35 s per push, most of it the installations).
What a row shows of the format is the action its route and its handler ask; that a grant of the action lets a principal through
is the decision point's, the same for every format.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Check 13 of the kit holds the action (chosen) | The route table to the kind's action, every `Authorize` target to the route's action or a stated extra, the refused decision to the decision point's refusal | Every format, at the unit tier, in milliseconds; a new format adds no test | Only the routes a kit case reaches are held at the handler; a row outside them stays an integration case |
| (b) Keep a test per format and row | As before | Real principals and grants | About 7 s per format per push for what is the same for every format |

**Choice:** (a). **Rationale:** a row's statement about the format is the action, and the kit derives it from the route's kind
with an exception list that needs a reason; the refusal half shows that a handler stops at a refused decision and passes it on
unchanged. A row no kit case reaches (OCI's upload session and blob delete, Ansible's import task) and what is no protocol route
(the management API, the token service) stay in the integration areas.

**Applied:** [checks_actions.go](../../internal/formats/formattest/checks_actions.go), `Fixture.Actions` (npm's routes of what it
does not implement are decided with `read`); the protocol rows of the five action-map tests are removed, npm's and NuGet's tests whole.

### Q-AUTHZ-428 · An external caller issues no credential that reads as internal

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

Context: a service account's technical token and a CI token are internal whoever issued them (Q-AUTHZ-268, the owner's: "Ein
Service-Account für ein Projekt ist IMMER ein direkter Zugang zum Projekt"). An external Owner (R-AUTH-044) reads no `internal`
repository, but through a technical token of its project's account, or a CI token of a mapping it writes, it read every one.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refused (chosen) | A technical token, a new secret of one, the rotation of a service account's token and the create or replace of a CI mapping in any tier answer an external caller `403 external_cannot_issue` | Q-AUTHZ-268 unchanged; the account, its grants and every other act of the Owner stay | An external Owner asks an internal one or an administrator to issue |
| (b) Marked | What an external caller issues is external | The external Owner works alone | The flag on service accounts the owner rejected (Q-AUTHZ-268); a token would read differently from its account |
| (c) No external Owner | The role is refused to an external user | Simplest | A partner who runs its own project is a purpose of the role |

**Choice:** (a). It holds for every external caller, through a session or a token, whatever role, capability or delegation it holds: an
Owner and a Maintainer of a project, a delegate of R-CI-023, an administrator flagged external (the system tier, the every-job mapping and
the rotation of a service account's token are its acts). The check runs before anything is looked up (`refuseExternalIssuer` in
[external_issue.go](../../internal/api/v1/external_issue.go)), so the answer tells nothing about the account, the project or the
mapping. Reading, testing, deleting and revoking stay. A credential issued before its issuer became external keeps reading as internal
reads as external while its issuer is ([Q-AUTHZ-430](#q-authz-430--a-credential-reads-as-external-while-the-user-who-issued-it-is)).

**Applied in the spec:** R-AUTHZ-026, R-AUTHZ-030, Q-AUTHZ-177; [identity-and-authentication.md](identity-and-authentication.md)
R-AUTH-027, R-AUTH-030, R-AUTH-044; [ci-federation.md](ci-federation.md) R-CI-019, R-CI-023. Closes H-2514. Tests:
`TestR_AUTHZ_026_AnExternalCallerWritesNoCiMappingAndIssuesNoTechnicalToken` (unit, every mapping write and the token's issuer) and the
last step of `TestR_AUTHZ_026_OwnerServiceAccountsAndTokens` (integration, identity).

### Q-AUTHZ-429 · What an external caller is told where it cannot issue

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One code, the reason and whom to ask (chosen) | `external_cannot_issue` on every path; its text names what is refused and that an Owner or an administrator who is not external issues it. The screens leave out the action and say the same in one sentence where it was | One rule, one sentence; the user knows whom to ask before trying | The sentence stands where an internal Owner sees a button |
| (b) `forbidden` | The generic refusal | Nothing new | Tells an Owner nothing about why its own project refuses it |
| (c) The action shown, refused on use | The screen as for an internal Owner | No screen logic | A form filled in for nothing |

**Choice:** (a). The technical tokens' section of an account shows no **New technical token**, **Issue new secret** or **Rotate**, and the
sentence in their place; a list of CI mappings disables **New mapping** with the sentence and leaves out **Edit**, and the editor is
read-only with it. The administrators' other screens (an issuer's mappings, the every-job mapping, the token list's **Rotate**) show the
server's refusal: an external administrator is a corner nobody plans for. The manual says it under the Owner's table
([projects.md](../manual/administer/projects.md#what-an-owner-may-do)).

**Applied:** `isExternal` of [session-store.ts](../../web/src/app/core/session-store.ts) (`authz/me` `internal: false`),
[technical-tokens.ts](../../web/src/app/features/service-accounts/technical-tokens.ts),
[mapping-list.ts](../../web/src/app/features/ci/mapping-list.ts), [mapping-editor.ts](../../web/src/app/features/ci/mapping-editor.ts),
the access table of the problem texts.

### Q-AUTHZ-430 · A credential reads as external while the user who issued it is

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

Context: Q-AUTHZ-428 refuses an external caller a new credential, but a technical token, a new secret of one or a CI mapping an Owner
issued while internal kept reading every `internal` repository after the Owner was marked external (its own flag, a group that marks its
members external, a membership or a group synchronization, R-AUTH-044). The status changes by more paths than one, and the credential
outlives every one of them.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) At the mark | Every path that makes a user external revokes, or marks external, what the user issued | Nothing asked per request | Five paths (the flag, a group's mark, a membership, a sync, a deletion) and every future one must remember it; unmarking cannot restore what was revoked; a missed path is a silent leak |
| (b) At use (chosen) | A credential records its issuer; the authentication stage asks the principal cache for the issuer's status with every request, as it asks for the owner's | One place for every path, present and future; unmarking restores; a mark reaches the credential within `auth.revocation_bound`, as the user's own tokens | One more principal-cache read per request of a technical token whose issuer is another user, and one per distinct mapping writer of a CI token; the cache is in memory, no database read in the steady state |
| (c) Leave it | Revocation by hand | Nothing to build | The external Owner keeps reading every `internal` repository through what it issued |

**Choice:** (b). A technical token's subject is external when its owner is or its issuer is; a CI token reads `internal` only through
a contribution whose mapping's writer is internal (and, if bound, whose triggering user is, Q-AUTHZ-423). An issuer deleted while
external keeps the credential external for good (`issuer_was_external`, `writer_was_external`, set by the deletion before its reference
is cleared); an issuer the cache no longer knows reads as external until the credential's row is read again. A credential that records
no issuer reads as its owner, so the local administrator's credentials, the system subjects and every credential of an internal issuer
read as before, and a credential never reads wider than before.

**The enable path.** An external Owner may still disable and enable a service account of its project (R-AUTHZ-026). The options were
(e1) refusing the enable to an external caller with `external_cannot_issue`, (e2) no refusal, and (e3) recording the enabler as the
issuer of the account's tokens. **Choice:** (e2). Under (b) an enabled account's tokens read as their own issuers: what the external
Owner issued reads as external, what an internal user issued reads as before, so the enable restores the state before the disable and
opens nothing. (e1) would keep an external Owner from undoing its own disable for no gain; (e3) would rewrite the issuer of tokens an
internal user issued, which makes an administrator's token external by an act of someone else.

**Rationale:** the status is a property of the user, and the principal cache already carries it, with its freshness gate, to every
request; a credential that reads its issuer's status there follows every path that changes it, the paths that do not exist yet
included. Revocation stays the final act.

**Applied:** R-AUTHZ-030, [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-044; `issuerExternal` and
`tokenExternal` of [issuer.go](../../internal/auth/issuer.go), `writerInternal` of [visibility.go](../../internal/authz/visibility.go),
`ciPrincipals` of [ci_principals.go](../../internal/auth/ci_principals.go), migration
[00224_credential_issuer.sql](../../internal/meta/postgres/migrations/00224_credential_issuer.sql). Tests:
`TestR_AUTHZ_030_ATechnicalTokenReadsAsExternalWhileItsIssuerIs` (unit, auth),
`TestR_AUTHZ_030_ACITokenReadsInternalOnlyThroughAMappingAnInternalUserWrote` (unit, authz) and the last step of
`TestR_AUTHZ_026_OwnerServiceAccountsAndTokens` (integration, identity).

### Q-AUTHZ-431 · The issuer of a credential is the user at the root of its chain

Status: **Decided by the development agent on 2026-12-09** — selected from the options below; it stands until the owner objects.

Context: Q-AUTHZ-430 needs one user per credential. A technical token is also rotated by itself (R-AUTH-029) and minted by another token
(`derived_from`); a mapping is written by a session or a token of any principal.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The caller if it is a user, else the issuer of the token it presents (chosen) | A rotation, a derivation and an account that administers another inherit the issuer of the presenting token; a configuration and a command record none | No chain sheds its user: a token cannot launder its issuer by rotating | A token of a row from an earlier release records none and reads as its owner |
| (b) The caller, whatever it is | A service account's rotation records the account | Simple | The rotated token would read as internal whoever issued the first |
| (c) The owner of the project | — | — | Names nobody who acted; an internal Owner's token would follow an external co-Owner |

**Choice:** (a). The mapping's writer is the user who last created or replaced it, by the same rule; a write that only replays a journal
keeps the writer. `token.IssuerOf` decides both.

**Rationale:** the status follows the person who acted, through every token that person's act produced.

**Applied:** `IssuerOf` of [issuer.go](../../internal/auth/token/issuer.go); the token's issuance in
[service.go](../../internal/auth/token/service.go) and [scim.go](../../internal/auth/token/scim.go), the mapping's write in
[mappings_write.go](../../internal/ci/mappings_write.go), the writer frozen into a CI token's contribution in
[select.go](../../internal/ci/select.go) and [exchange_tx.go](../../internal/ci/exchange_tx.go).

### Q-AUTHZ-445 · A provisioning token administers the configuration, not content, credentials or roles

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects. Built
on 2026-12-10 ([provisioning.go](../../internal/authz/provisioning.go): the bundle is a CI subject's capabilities while its scope holds
`admin` and a provisioning contribution counts).

Context: the owner's pipeline chosen in the admin panel ([ci-federation.md](ci-federation.md) R-CI-040). What its CI token may do is
the question; a CI token never holds a role (R-AUTHZ-010, R-AUTHZ-014).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A fixed bundle: `admin`'s capabilities without content, credentials, roles, security settings and audit; narrowed to projects on demand (chosen) | below | what a provisioning pipeline manages and nothing it never needs; one choice in the plain path ("All configuration"), projects behind **More settings** | a pipeline that should also read audit or triage findings cannot |
| (b) The role `admin` as it is | | nothing to define | `content:bypass` and `roles:write`: the pipeline downloads everything and makes anyone an administrator |
| (c) Capabilities picked per choice | a list of checkboxes | exact | a form of 28 capabilities in the plain path; the guard of Q-AUTHZ-446 still holds over it |
| (d) Owner of the chosen projects only | | small | a pipeline cannot create a project, which is the first thing it does |

**Choice:** (a). The bundle:

| Included | Excluded |
|---|---|
| `projects:read`, `projects:write`, `repositories:read-config`, `repositories:write-config`, `policies:read`, `policies:write`, `ci:read`, `ci:write` (mappings of the tiers `system`, `every-job`, `delegation:<id>`, `project:<key>`), `identities:read`, `identities:write` (groups and service accounts), `limits:read`, `limits:write`, `endpoints:read`, `endpoints:write`, `webhooks:read`, `webhooks:write`, `settings:read`, `settings:write`, `roles:read` | `content:bypass`, `content:metadata-read`, `roles:write`, `tokens:read`, `tokens:revoke`, `security-settings:write`, `audit:read`, `usage:read`, `vulnerabilities:triage`; and everything of Q-AUTHZ-446 whatever the capability |

A choice narrowed to projects holds these capabilities only on operations whose project matches its patterns, and creates only a
project whose key matches; an operation without a project (a system mapping, a global policy, the settings) answers 403.

**Rationale:** a provisioning pipeline writes configuration; what it reads of content, it reads through the ordinary grants of its
mapping. Recommended over (c) because the plain path takes one decision, the pipeline, and the rights follow.

**Applied in the spec:** [ci-federation.md](ci-federation.md) R-CI-040, R-AUTHZ-010, R-AUTHZ-014.

**Amended 2026-12-10** ([ci-federation.md](ci-federation.md#q-ci-136--what-a-choice-administers-is-chosen-in-the-plain-path)
Q-CI-136): the projects stand in the screen's plain path beside "All configuration", which stays the value of the field; the bundle is
unchanged.

### Q-AUTHZ-446 · Whatever its rights, a CI token never issues a credential, binds a role or widens its own choice

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects. Built
on 2026-12-10: the operations are listed in
[Q-AUTHZ-448](#q-authz-448--the-guard-is-a-list-of-operations-and-a-check-of-the-principal-a-write-changes).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A fixed guard, held by a test over the operations' declarations (chosen) | below | no bundle and no later capability can open it; a pipeline cannot make its own rights last beyond its token | a pipeline cannot rotate a service account's token |
| (b) Only what the bundle leaves out | | one rule | a capability added to the bundle later opens a credential operation unnoticed |

**Choice:** (a). A CI token, also with a provisioning contribution, answers 403 `ci_token_restricted` on every operation that:

- issues a credential: a personal, technical, SCIM or upload token, a Bastion registration's token, a download or file link, a local
  user or its password;
- creates, changes or deletes a role binding, or writes a principal a system role is bound to (a group's name and members, a service
  account), so nobody gains a system role through it;
- writes a CI issuer, or a mapping of the tier `provisioning`, its own included;
- bypasses a content check, changes the authorization settings, or reads the audit.

**Rationale:** the token lives minutes; whatever it could issue or bind would last.

**Applied in the spec:** [ci-federation.md](ci-federation.md) R-CI-040; the declaration test of Q-CI-123.

### Q-AUTHZ-447 · A provisioning write names the job as its actor

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects. Built
on 2026-12-10 for every event a CI token causes, with the members of
[Q-AUTHZ-449](#q-authz-449--the-job-on-an-event-is-what-the-tokens-bundle-recorded-without-a-run-url).

Context: an audit event's actor (`Actor{Kind, ID, Name, TokenID, AuthMethod}` of [event.go](../../internal/audit/event.go)) names the
mapping and the token; the job is only in the issuance record (R-CI-020), and only `authz.decision` carries its ID.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The actor is the mapping principal and carries `ci`: issuer, repository path and ID, ref, environment, pipeline and job IDs, run URL, triggering user's login (chosen) | read from the token's `ci_context`, no query | every event answers "which pipeline run did this" by itself, also in a webhook (whose envelope already specifies `actor.ci`) | a few fields more on CI events |
| (b) The issuance ID only | | small | an auditor joins with the issuance records, which retention may have dropped |

**Choice:** (a), for every event a CI token causes. **Rationale:** a provisioning write changes who may do what; the run that did it
is the first question after it.

**Applied in the spec:** [ci-federation.md](ci-federation.md) R-CI-040, the actor of R-AUTHZ-029's events.

### Q-AUTHZ-448 · The guard is a list of operations and a check of the principal a write changes

Status: **Decided by the development agent on 2026-12-10** in building Q-AUTHZ-446 — selected from the options below; it stands until
the owner objects.

Context: most of Q-AUTHZ-446 is already closed by the gate, which admits a CI token only where an operation declares it: the token
creates (`authenticated` operations), role bindings (`roles:write`), the audit (`audit:read`) and `content:bypass` are never
declared. What the bundle's capabilities would open is the rest.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A list of operations that never declare `x-quader-ci: provisioning`, held by a unit test, and a check in the identity services for the principal a system role is bound to (chosen) | | the test names each operation with its reason; the check reads the binding in the write's transaction | two places |
| (b) The list alone | | one place | a group's members and a service account are written by operations the bundle needs for every other group and account |
| (c) The operator's levers admitted with `settings:write` | maintenance, tasks and rescans as configuration | no second list | a pipeline that runs by mistake or by a hostile change (H-2982) costs load or an outage: `gc-full`, `secrets-reencrypt`, the installation in maintenance |

**Choice:** (a). The list: the SCIM token and a Bastion's token (`issueScimToken`, `createBastionToken`), a download link's test
(`testDownloadLink`), a technical token's change (`update…TechnicalToken` of the three levels), the users (`createUser`, `updateUser`,
`deleteUser`, `disableUser`, `enableUser`, `patchUserGroups`, `removeUserAvatar`, `endUserSessions`, `disconnectUserCiAccount`), the CI
issuers (`createCiIssuer`, `testCiIssuer`, `replaceCiIssuer`, `deleteCiIssuer`, `refreshCiIssuerKeys`), the provisioning choices
(`putCiProvisioning`, `deleteCiProvisioning`, and a project's `putProjectCiProvisioning`, `deleteProjectCiProvisioning`,
[ci-federation.md](ci-federation.md) R-CI-041), the authorization and malware settings (`updateAuthSettings`,
`updateMalwareSettings`), the named outbound proxies (`createOutboundProxy`, `updateOutboundProxy`, `deleteOutboundProxy`, which
pick the path of every remote's and every system request,
[Q-API-538](api-and-ui.md#q-api-538--a-ci-provisioning-token-reads-the-outbound-proxies-and-does-not-write-them)), the client
certificates for upstreams (`createClientCertificate`, `deleteClientCertificate`, a private key every remote that names it presents,
[Q-API-555](api-and-ui.md#q-api-555--a-ci-provisioning-token-reads-the-client-certificates-and-does-not-write-them)), and the operator's levers, which run or start work on the installation instead of changing its
configuration: a maintenance task (`runTask`, every task: garbage collection, `gc-full`, `secrets-reencrypt` and the rest), the
maintenance mode (`putSystemMaintenance`), the log-level override (`putLogLevelOverride`, `deleteLogLevelOverride`,
[Q-API-544](api-and-ui.md#q-api-544--the-log-level-override-is-written-with-settingswrite-and-never-by-a-ci-token)), the global
offline switch (`putProxyOffline`, which stops every remote repository's upstream traffic,
[Q-API-551](api-and-ui.md#q-api-551--the-offline-switch-answers-its-own-state-and-the-configurations-apart)), a malware
rescan (`rescanMalware`), a blob's recheck (`recheckDamagedBlob`), and the acknowledgement of a storage finding
(`acknowledgeStorageFinding`) and of a sign on a Bastion (`acknowledgeBastionSign`). The banner, the time format and the storage, OCI and download-link settings
are configuration and stay admitted (Q-AUTHZ-445 administers the configuration, not the operation). A CI token's write of a group or a service account that holds a system role, directly or through a group,
answers 403 `ci_token_restricted` ([auth_services.go](../../internal/api/v1/auth_services.go)).

**Rationale:** what has to stay closed is named, and the test fails the change that declares one of it.

**Applied in the spec:** [ci-federation.md](ci-federation.md) R-CI-040, R-CI-041.

### Q-AUTHZ-449 · The job on an event is what the token's bundle recorded, without a run URL

Status: **Decided by the development agent on 2026-12-10** in building Q-AUTHZ-447 — selected from the options below; it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `actor.ci`: `issuer`, `repositoryId`, `repositoryPath`, `ref`, `environment`, `pipelineId`, `jobId`, `triggeredBy` from the bundle, no run URL (chosen) | the bundle records the job at the exchange | no query per event; every member is a claim value | a reader builds the run's address from the repository path and the IDs |
| (b) Also the run URL | | one click | GitLab's ID token names no URL; Quader would compose one from the issuer's address, which is the CI system's web address only by convention |

**Choice:** (a). The column `audit_event.actor_ci` holds it, the API, the JSON lines and the CSV export (`actorCi`) show it, and the
log copy of an event names it. **Rationale:** an event records what the token proved, not an address Quader guessed.

**Applied in the spec:** Q-AUTHZ-447, R-AUTHZ-029.

### Q-AUTHZ-450 · A narrowed choice is bound at the gate by the project an operation names

Status: **Decided by the development agent on 2026-12-10** in building Q-AUTHZ-445 — selected from the options below; it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The gate reads the path's `projectKey`; an operation without one answers 403 but `getVersion`, `getJob` and `createProject`; `createProject` and `moveRepository` check the project their body names (chosen) | | one check for every operation with a project in its path; the bundle stays one set | an operation whose body names a second project needs its own check ([H-3010](#h-3010--a-narrowed-choice-is-bound-by-the-project-of-the-path)) |
| (b) Capabilities per project in the evaluator | | every check reads the bound | the evaluator's capabilities are global (R-AUTHZ-010); each handler would ask per project |

**Choice:** (a). **Rationale:** the projects a choice administers are named in the path of every operation of a project.

**Applied in the spec:** [ci-federation.md](ci-federation.md) R-CI-040.

### Q-AUTHZ-451 · A group is explained for an external member where it marks its members external

Status: **Decided by the development agent on 2026-12-14** — selected from the options below; it stands until the owner objects.
Q-AUTHZ-400 explained `group:<name>` on a subject whose one group is the group and which was internal, so a group whose switch marks its
members external (R-AUTH-044) reported that the level `internal` reads for a member, which no member's own request is given.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The resolver reads the group's switch and the subject is external where it is on (chosen) | One field read with the group | The answer is the decision a member's request gets; the switch is read when asked, as a request reads it | One more read of the group |
| (b) Keep the internal subject and say in the answer that a member may be external | A note | No code | The trace's steps still say `internal` reads; a reader trusts the steps |
| (c) Answer both, for an internal and an external member | Two traces | Complete | A member of a group with the switch is never internal; the second trace is of no one |

**Choice:** (a). A member's own explanation (`user:<name>`) is unchanged. **Applied in the spec:** Q-AUTHZ-400 (the row "A group").
Code: `Who.subject` of [explain_service.go](../../internal/authz/explain_service.go), `ExplainResolver.who` of
[explain_subject.go](../../internal/auth/explain_subject.go).

### Q-AUTHZ-452 · A policy of virtual repositories alone takes no package or path pattern

Status: **Decided by the development agent on 2026-12-16** — selected from the options below; it stands until the owner objects.
The read of a virtual repository is the gate of R-AUTHZ-009 rule 1, decided on the virtual repository without a package or a path;
what it serves is decided on the member that holds it. A policy whose every selector names only virtual repositories (a key of one, or
`@any-virtual`) with `read` and the package include `@acme/*` therefore opened every package of the virtual repository's members that the
reader could read there: the pattern narrowed nothing, and the stored policy said otherwise to whoever read it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refuse: 422 `virtual_patterns_not_applicable` at each pattern list (chosen) | The write names where the patterns belong | The stored policy means what it says; the editor stops offering the patterns | A policy written as a shortcut for "these packages through this endpoint" has to be split in two |
| (b) Warn and store | A warning like `path_patterns_on_package_format` | No write fails | A warning is read once; the stored policy keeps saying it narrows |
| (c) Make them narrow: the gate decides with the coordinate | The gate takes the package and the path of the request | The policy does what it says | A gate decided per coordinate is a second content decision beside the member's, a nested virtual repository's chain (Q-REPO-588) needs it at each level, and a merged document is built for a reader by two decisions |

**Choice:** (a). A policy that names a virtual repository and another repository keeps its patterns, which narrow the other one; a
pattern selector (`web/npm-*`) is never counted as virtual, since it may match a repository of any class. `POST
/api/v1/authz/validate-policy` says `virtualOnly` also while the policy has errors, so the policy editor (R-UI-027) offers no patterns for
such selectors and keeps a pattern already in the form, with its refusal, until it is removed. A policy stored before the rule still
loads and decides as before (loading does not validate, and its patterns narrowed nothing); its listing and `GET` carry no warnings, as
for any stored policy that no longer validates, and its next update has to drop the patterns; a delegated manager (R-AUTHZ-025), who
changes the entries only, cannot save it until a writer of the policy has. Pre-alpha, so no migration.
Code: `virtualPatternFields` and `resolvedPolicy.virtualOnly` of [validate.go](../../internal/authz/validate.go), `offersPatterns` of
[policy-editor.ts](../../web/src/app/features/permissions/policy-editor.ts); the renders `policy-new-virtual-only` and `admin-permission-new-virtual-only`.

### Q-AUTHZ-454 · The assistant's usage per user is read with usage:read

Status: **Decided by the development agent on 2026-12-16** (package AG-10) — selected from the options below; it stands until the owner
objects. `GET /api/v1/agent/usage` ([agent.md](agent.md) R-AGENT-009) answers what each named user asked the assistant how often, how
many tokens and when last: personal data about a person's work, as the download usage is.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `usage:read` (chosen) | The holders of the download usage read it | `admin`, `security-admin` and `auditor` read every caller's usage already, the addresses included; a monitoring token can be scoped to it; the CI provisioning bundle does not hold it (Q-AUTHZ-445) | The same right reads both usages |
| (b) `settings:read` | Who reads the assistant's setting | One right for the page | The CI provisioning bundle holds `settings:read`, so a pipeline's token would read every user's use |
| (c) `{role: admin}` | The administrator only | Narrowest | The auditor, whose work it is, could not read it |
| (d) A capability `agent:usage-read` | Its own right | Narrowest for a token | A capability more for the same audience as (a) |

**Choice:** (a). **Applied in the spec:** R-AGENT-009, the table of R-AUTHZ-040's capabilities above.
Code: `x-quader-permission` of `listAgentUsage` in [api/openapi.yaml](../../api/openapi.yaml).

### Q-AUTHZ-455 · A repository-level coordinate matches a resource set whatever its patterns

Status: **Decided by the development agent on 2026-12-18** (package CONDA-14) — selected from the options below; it stands until the
owner objects. R-AUTHZ-005 said that a repository-level operation never matches a resource set whose `packages.include` is non-empty,
while `resourceSet.matches` of [pattern.go](../../internal/authz/pattern.go) answers every repository-level coordinate with a match, the
check without package and path asks "anywhere in this repository"
([Q-API-549](api-and-ui.md#q-api-549--anywhere-in-this-repository-is-the-check-without-package-and-path)), and a Conda remote's populate
check of a document of every name is asked so ([formats/conda.md](formats/conda.md)
[Q-CONDA-68](formats/conda.md#q-conda-68--a-caller-whose-read-depends-on-the-name-fills-a-remotes-indexes-and-shards-when-it-may-fill-the-remote-anywhere)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The sentence follows the code: a repository-level coordinate matches every resource set; a coordinate that is not repository-level and carries no package name matches none with a package pattern (Q-AUTHZ-160) (chosen) | "Anywhere in this repository" is one question for every caller; a grant narrowed by name can still be asked whether it acts somewhere in the repository | What the decision point, the UI's checks and the populate check of R-AUTHZ-008 already do | A repository-level allow says nothing about which package; every content decision names one |
| (b) The code follows the sentence | A grant with a package include allows nothing at the repository level | A pattern always narrows | `POST /authz/check` without package and path and a name-scoped caller's fill of a Conda remote would all refuse a caller who acts in the repository |

**Choice:** (a). **Applied in the spec:** R-AUTHZ-005's matching rules. Test:
`TestR_AUTHZ_008_AFillOfADocumentOfEveryNameIsDecidedForTheCallerAnywhereInTheRepository` of
[populate_listing_test.go](../../internal/authz/populate_listing_test.go): a grant with the package include `acme-*` is refused at an
index's path and allowed at the repository level.

### Q-AUTHZ-456 · A virtual's member is decided anywhere in it for a document the format filters by name

Status: **Decided by the development agent on 2026-12-18** (package CONDA-VN) — selected from the options below; it stands until the
owner objects. R-AUTHZ-009 rule 2 decides a member on the request's coordinate. For a document of many names (a Conda subdir's index, a
Cargo search) that coordinate is a path in no package, which a grant by name never matches (Q-AUTHZ-160), so a caller whose grants name
packages lost every member of a Conda virtual and of a Cargo virtual's search, though each member serves that caller the names it reads
directly (measured 2026-12-18, integration `condavirtual` and `cargovirtual`).

| Option | For | Against |
|---|---|---|
| (a) The format's `Classify` marks the path (`formats.PathInfo.NameFiltered`); the plan's and the explanation's descriptor carry it (`virtual.Descriptor.NameFiltered`), and `memberCoordinate` drops the path where the coordinate names no package; the format filters by name (chosen) | One mark the request's plan and the resolution explanation both read from the format ([formats/conda.md](formats/conda.md) Q-CONDA-75); a format that serves a whole-repository index unfiltered (Debian, RPM, apk) does not mark and keeps the decision on its path ([Q-AUTHZ-457](#q-authz-457--a-signed-index-of-a-whole-repository-stays-refused-to-a-caller-whose-read-depends-on-the-package)) | A contract addition; a remote member's fill is asked anywhere (formats/conda.md H-4166) |
| (b) Every plan of a path in no package at the repository level | No mark | A format that serves its index unfiltered would hand a name-scoped caller every name of a member |
| (c) Each format plans with an empty path, as npm's and NuGet's searches do | No change of the engine | The route's patterns and claims are asked of an empty path; a Conda remote member's fetch needs the mark anyway |

**Choice:** (a). A caller who reads every package of a member is decided as before; one who reads nothing of a member is refused at the
repository level too, so the member takes no part and its upstream is not asked. Built for Conda (formats/conda.md
[Q-CONDA-74](formats/conda.md#q-conda-74--a-virtual-decides-its-members-for-a-caller-whose-read-depends-on-the-name-anywhere-in-each-member))
and Cargo's search (formats/cargo.md R-CARGO-014); *since 2026-12-18 (package NAME-INDEX)* for Helm's index
([formats/helm.md](formats/helm.md#q-helm-43--a-caller-whose-grants-name-charts-reads-the-index-of-those-charts) Q-HELM-43) and an Ansible
remote's API root, role lookup and role search
([formats/ansible.md](formats/ansible.md#q-ans-168--a-caller-whose-grants-name-roles-or-collections-reads-a-remotes-api-root-role-lookup-and-role-search) Q-ANS-168),
an extension of [ADR-319](../decisions.md#adr-319--the-format-contract-gains-the-paths-named-by-their-digest-the-package-of-a-pass-through-query-and-the-extra-hosts-of-an-upstream). **Applied in the spec:** R-AUTHZ-009 rule 2, R-AUTHZ-008's document of many names.
Tests: `TestR_AUTHZ_009_AMemberIsDecidedAnywhereInItForADocumentTheFormatFiltersByName` of
[name_filtered_test.go](../../internal/virtual/name_filtered_test.go) (the plan and the explanation),
`TestR_AUTHZ_009_BridgePlansADocumentFilteredByNameAnywhereInEachMember` of
[formathost/virtual_test.go](../../internal/formathost/virtual_test.go), `TestR_REPO_019_TheResolutionExplanationDescribesAPathAsTheRequestPlansIt`
of [resolution_descriptor_test.go](../../internal/api/v1/resolution_descriptor_test.go) (unit); integration `condavirtual`, `cargovirtual`.

### Q-AUTHZ-457 · A signed index of a whole repository stays refused to a caller whose read depends on the package

Status: **Decided by the development agent on 2026-12-18** (package NAME-INDEX, [permissions.md](../security/permissions.md)
H-4174 narrowed) — selected from the options below; it stands until the owner objects. Q-AUTHZ-456 let a format serve a document of many
names to a caller whose grants name packages where the format filters it by name. Debian's `dists/` (`InRelease`, `Release`,
`Release.gpg`, the `Packages` indexes), RPM's `repodata/` and apk's `APKINDEX.tar.gz` and `Packages.adb` are signed by the repository's
key, and the client checks the signature before it reads an entry: a filtered copy is a new document to sign. Their handlers authorize
the path, which names no package, so such a caller is answered `404` (formats/debian.md Q-DEB-20, formats/rpm.md R-RPM-031,
formats/alpine.md R-APK-006).

| Option | For | Against |
|---|---|---|
| **(a) Keep refusing: the path's decision, `404`, which names nothing (chosen)** | Fails closed: no name, version, size or checksum the caller may not read; no key signs a partial view | A package include is no way to an APT, RPM or apk source |
| (b) Serve the signed index unfiltered to anyone who reads some package | The client works | Hands every name, version and checksum of the repository to a caller who may read some: widens the read |
| (c) Build and sign a view per caller | Exact | Measured on one machine (Apple M1 Ultra, synthetic packages, five runs, the rendering alone, no database read and no per-row decision): Debian 6 to 11 ms per view of 100 packages, 41 to 50 ms of 1,000, 248 to 319 ms of 10,000 (gzip alone and with xz), the Ed25519 signatures below 0.5 ms; apk 7 ms, 9 ms and 32 ms, of which about 6.4 ms are the RSA-4096 signature. Per request and caller, kept for no one: no key of a per-caller cache exists (formats/helm.md Q-HELM-30 option (b)). The files a client fetches after the index by its checksum (Debian's `by-hash`, RPM's `repomd.xml` references) would need each caller's generation kept. Each view is a statement the repository's key signs that a suite holds only those packages: one replayed to another client, through a shared proxy or a mirror, is valid to it and withholds the rest |

**Choice:** (a). The ways for an operator to serve such a caller are a repository it reads whole (the packages it may use in a local
repository of their own, or a virtual repository whose members it reads whole, Q-DEB-19 and formats/rpm.md Q-RPM-67), or for RPM an
endpoint whose exposure selects the packages (R-EP-018; RPM's R-RPM-029). Debian has no exposure adapter (formats/debian.md Q-DEB-26),
and apk's rules by name build no index per endpoint (formats/alpine.md Q-APK-29). **Applied in the spec:** H-4174 of
[permissions.md](../security/permissions.md) narrowed to these three formats; the policy API warns of such a policy (R-AUTHZ-045,
Q-AUTHZ-458). Tests, each
a reader of one package: `TestR_AUTHZ_007_DebActionMap` (integration `deblocal`), `404` for `InRelease`, `Release`, `Release.gpg` and
`Packages.gz`; `TestR_RPM_005_R_RPM_006_R_RPM_008_R_RPM_011_TheMetadataOfALocalRoot` (`rpmlocal`), `404` for `repomd.xml` and
`repomd.xml.asc`; `TestR_APK_006_R_APK_009_R_APK_011_R_APK_012_TheIndexesFollowTheRowsAndTheKeys` (`apklocal`), `404` for
`APKINDEX.tar.gz` and `Packages.adb`; each naming no package, and the package the reader may read served.


### Q-AUTHZ-458 · The warning of a package pattern that leaves a client without its index

Status: **Decided by the development agent on 2026-12-18** (package NAME-INDEX, R-AUTHZ-045) — selected from the options below; it
stands until the owner objects. Q-AUTHZ-457 keeps a signed index of a whole repository from a caller whose read depends on the package,
so a policy with a package pattern over a Debian, RPM or apk repository gives its readers files that no client finds. What fires the
warning, and what it tells the administrator?

| Option | For | Against |
|---|---|---|
| **(a) Per policy: any package pattern, an entry that reads, a local or remote repository of a format with `catalog.Facts.WholeIndex`; the sentence names a repository read whole and, for RPM, an endpoint (chosen)** | Fires exactly where the policy's own read hides the index; an exclude alone fails closed for the index as an include does (Q-AUTHZ-160); the format says it in its facts, so authorization names no format | A reader who reads the repository whole through another policy is warned for nothing |
| (b) A package include only | The common case | An exclude-only policy hides the index without a word |
| (c) Refuse the policy (`422`) | Nobody saves it | A grant of some packages' files is still a grant someone may want (a download by its address); warnings of R-AUTHZ-021 never block |
| (d) Decide over every grant of each principal | No false alarm | The validation reads one policy; the other grants change apart from it, and Explain access answers per caller (R-UI-028) |
| (e) Point every format at an endpoint | One sentence for all | Debian has no exposure adapter (formats/debian.md Q-DEB-26) and apk's rules build no index per endpoint (formats/alpine.md Q-APK-29): the advice would fail for two of three |

**Choice:** (a). The fact `catalog.Facts.WholeIndex` is set by `deb`, `rpm` and `apk` ([decisions.md](../decisions.md) ADR-724). A
virtual repository is left out: its members decide its content, and a pattern on a policy of the virtual alone is refused
(Q-AUTHZ-452). **Applied in the spec:** R-AUTHZ-045, R-AUTHZ-021's list of warnings, H-4174 of
[permissions.md](../security/permissions.md).
### Q-AUTHZ-460 · A path that names nothing the repository holds matches every grant of the repository

Status: **Decided by the development agent on 2026-12-18** (package EP-FIX) — selected from the options below; it stands until the
owner objects. Built: `repoInfo.ofRepository` of [index.go](../../internal/authz/index.go), read by `resourceSet.matchesIn` of
[pattern.go](../../internal/authz/pattern.go), where a policy's grant, a token's scope and a CI mapping's grant all match. Tests:
`TestR_AUTHZ_005_APathTheFormatAnswersForTheRepositoryMatchesEveryGrantOfIt` (unit, `internal/authz`, microseconds),
`TestR_GO_014_ACallerWhoMayReadSomeModulesIsRelayedTheDatabase` (the Go kit, milliseconds).

Context: the grants decided Go's relayed `supported`, `latest` and tiles on their paths. A caller whose grants or token scope name
modules matched none of them (Q-AUTHZ-160) and read `404` from `supported`, which the go command takes as leave to ask `sum.golang.org`
itself, past Quader ([formats/go.md](formats/go.md) Q-GO-44), on every endpoint. An endpoint's rules decide the three on the repository
since [endpoints.md](endpoints.md) Q-EP-118.

| Option | For | Against |
|---|---|---|
| (a) The grants decide a path the format declares in `catalog.Exposure.RepositoryPaths` as the repository-level coordinate, as an endpoint's rules do (chosen) | One declaration of the format for the ceiling and the three kinds of grant, in the one place they match (`matchesIn`); no format name in `internal/authz`; the holders and the populate check follow | A grant's path patterns do not narrow the three |
| (b) The relay answers `supported` with `403` once the coarse check of the repository passed | No change of the decision point | The format cannot tell a grant's `404` from the endpoint's; the caller still reads no `latest` and no tile, so the go command fails rather than verify |
| (c) Leave it | — | A caller who may read some modules verifies against the public database directly, against Q-GO-44 |

**Choice:** (a). **Rationale:** the answers are the public database's, the same whatever the repository holds (Q-EP-118), so whoever may
read anything of the repository may read them, as the repository-level coordinate asks "anywhere in this repository" (Q-AUTHZ-455). A
lookup names its module and stays decided on it; a caller with no grant of the repository reads none of the three. **Applied in the
spec:** R-AUTHZ-005; [formats/go.md](formats/go.md) R-GO-014.


### Q-AUTHZ-459 · A token scope's warnings stand in its form and in the answer of its create

Status: **Decided by the development agent on 2026-12-18** (package NAME-WARN, R-AUTHZ-045) — (a) selected from the options below;
**(b) added by the planner of the package the same day**, so that the warning is read before the token exists. It stands until the
owner objects. A token scope and a CI mapping's inline grant name packages as a policy does, but a token had no warnings at all and
its scope cannot change after the create. Where does a token's `package_patterns_hide_index` stand, and how do both writers reach the
policy's rule?

| Option | For | Against |
|---|---|---|
| **(a) `warnings` on the answer of a create and a rotation (`TokenCreated`, `TechnicalTokenCreated`), each `{code, pointer, detail}`; the rule asked of the decision point's index by the token and CI handlers, beside the path pattern checks of Q-AUTHZ-343 (chosen)** | One answer for a script and every token-making route; the handlers already read the index for the scope's path patterns | Alone, the token exists when the warning is read: one that is wrong is revoked and made again |
| **(b) A check of a scope (`POST /api/v1/authz/validate-token-scope`) the form asks while it is filled, as the policy editor asks `validate-policy` (chosen as well)** | The warning before **Create**, in the personal and the service-account token form and on a command-line login's page for the scope a device asks for | An endpoint and a debounced request for a rule the create runs anyway |
| (c) Refuse the scope (`422 invalid_scope`) | No such token | A grant of some packages' files is still one someone may want (a download by its address); a warning never blocks (R-AUTHZ-021) |
| (d) A copy of the rule in the token service and the CI save rules | No dependency on the decision point | Two rules to keep equal; neither knows the repositories a selector covers |
| (e) A `dryRun` of the create | No path of its own | A create runs behind the Idempotency-Key and a recent sign-in; a dry run would need both or an exception from both |

**Choice:** (a) and (b). (b) shows the warning where the scope is chosen; (a) keeps it for a script and for a rotation, which no form
precedes. (b) is a check beside `validate-policy`, not a `dryRun` of the create (e): the create needs a recent sign-in and an
Idempotency-Key, and a check asked on every pause in typing needs neither. Both answer from `scopeWarnings`, so the form and the
create cannot disagree. The rule is `hidesIndex` once ([index_warning.go](../../internal/authz/index_warning.go)); `Engine.HidesIndexFor`
reads a selector text in its context over the replica's index, and a policy asks it over its validation's coverage. A scope that names
a repository whole in another element is still warned at the element that narrows: per grant, as a policy is warned per policy
(Q-AUTHZ-458). The answer names no repository, only the element. An Ollama key, whose client reads models only, carries no warnings;
a command-line login's page shows the warnings of the scope a device asks for, which its approver cannot narrow, only deny.
Whose reads the warning counts is [Q-AUTHZ-461](#q-authz-461--the-warning-of-a-token-scope-or-a-ci-mapping-counts-only-what-its-owner-or-saver-may-read).
**Applied in the spec:** R-AUTHZ-045, the API's `TokenWarning`, `TokenScopeValidation` and `CiWarning`, H-4174 of
[permissions.md](../security/permissions.md). Since 2026-12-23 the check reads the scope by the token service's own rules before the
decision point sees it ([Q-AUTHZ-467](#q-authz-467--a-selector-that-does-not-parse-is-never-kept-and-a-scope-is-validated-before-it-is-judged)); the answers are the same.

### Q-AUTHZ-461 · The warning of a token scope or a CI mapping counts only what its owner or saver may read

Status: **Decided by the planner of the package on 2026-12-18** (package NAME-WARN, R-AUTHZ-045, Q-AUTHZ-459) — selected from the
options below; it stands until the owner objects. `validate-token-scope` answers any signed-in caller, and the rule covers every
repository a selector names in the installed index. A caller could ask about `web/apt-*` with a package pattern and learn from the
warning that a Debian repository it may not read exists; a holder of `ci:write` could learn the same from a mapping's save. Whose
reads does the warning count?

| Option | For | Against |
|---|---|---|
| **(a) The token's owner's: the caller for a personal token and a command-line login's approver, the service account for its technical token; a CI mapping's saver; decided by the decision point's read check over the covered repositories at once (chosen)** | The answer tells nothing the owner or the saver could not list; a token reads no repository its owner may not, so nothing is lost; check, create, rotate, the login page and a mapping's save answer alike | A read check per question; the form names the account it issues for |
| (b) The caller's, always | No account in the question | An administrator filling an account's form is warned of repositories the account never reads |
| (c) No warning from the check, only from the create | No new disclosure by the check | The create answers the same bit; the warning before **Create** is gone (Q-AUTHZ-459 (b)) |
| (d) As before, every covered repository | Simplest | One bit per question about any repository, for free |

**Choice:** (a). `Engine.HidesIndexFor` keeps only the covered Debian, RPM and apk repositories the owner may read, by `ReadableOn`
on the same index (one derivation of the owner for every candidate). The read is at repository level and without an endpoint's
exposure ceiling, since the token is not bound to the endpoint that asks; the scope of the credential the caller presents narrows it,
as it narrows the token derived under it (R-AUTH-027). A repository the owner may not read answers as a selector that matches
nothing. The owner is the caller where it owns the token, else the principal as it would authenticate now (`WhoResolver`); one that
cannot be resolved is warned of nothing. A check that names `account` is answered only to a caller who may issue that account's
technical tokens, with the create's `403`. A CI mapping's save counts the repositories its saver may read, a holder of `ci:write`
or an Owner of the mapping's project, in the same way: a mapping's grants are frozen into CI tokens that no person owns, so the
saver is who could learn from the answer, and a grant on a repository the saver may not read is answered as one on a repository
that does not exist. **Applied in the spec:** R-AUTHZ-045, `TokenScopeCheck`, H-4174 of [permissions.md](../security/permissions.md).
[Q-AUTHZ-466](#q-authz-466--a-path-pattern-that-is-wrong-only-for-a-hidden-repository-is-taken-and-names-nothing) extends the rule to the refusals of a path pattern.

### Q-AUTHZ-465 · The role-holder guard counts the local administrator

Status: **Decided by the development agent** on 2026-12-23 (SR-001) — selected from the options below; it stands until the owner
objects. Built: `IdentityHoldsRole` of [identity.sql](../../internal/meta/postgres/queries/identity.sql).

Context: `guardRoleHolder` (Q-AUTHZ-69) asks whether a principal holds a role and read the role bindings alone. The local
administrator is administrator by its kind (R-AUTHZ-010) and has none, so every change of it passed the guard.

| Option | For | Against |
|---|---|---|
| (a) The question answers yes for the local administrator, as a holder of `admin` (chosen) | An operation added later that asks the guard is closed without knowing the account | Second to the refusal of every change ([Q-AUTH-695](identity-and-authentication.md#q-auth-695--no-caller-changes-the-local-administrator-through-the-user-operations)), so today it decides nothing alone |
| (b) A role binding for the account | The guard stays as it is | Recovery would depend on the state it recovers (R-AUTHZ-010) |

**Choice:** (a). **Applied in the spec:** R-AUTHZ-011, Q-AUTHZ-69.

### Q-AUTHZ-466 · A path pattern that is wrong only for a hidden repository is taken and names nothing

Status: Decided by the development agent on 2026-12-23 (SR-008); **confirmed by the owner on 2026-12-23** ("Fix so
lassen"). Built: `Engine.PathPatternProblems` of [path_patterns.go](../../internal/authz/path_patterns.go).

Context: a token scope and a CI inline grant are refused where a path pattern cannot work on a repository their selectors cover
(Q-AUTHZ-253, Q-AUTHZ-255, Q-AUTHZ-343), and the sentence names that repository. The three checks walked every repository, so any
signed-in caller could send `*/*` with a wrong pattern and read the name of a repository it may not read, of another one with
every call. What happens to a pattern that is wrong only there?

| Option | For | Against |
|---|---|---|
| (a) It is neither refused nor named (chosen) | The rule Q-AUTHZ-461 sets for the warnings: a hidden repository answers as one that does not exist | Such a pattern is stored |
| (b) It is refused without the name | The pattern is not stored | The refusal still tells that a hidden repository exists, and of which kind |
| (c) As before | None | Names of repositories and projects for free (R-AUTHZ-016) |

**Choice:** (a). The refusal is feedback, not protection: the decision point folds the case itself (Q-AUTHZ-254), and a path pattern on a
repository whose packages have no path fails closed (Q-AUTHZ-343). A repository created after the token leaves the same state.

| The selectors cover | Answer |
|---|---|
| only repositories the writer may not read | the grant is taken, as if they did not exist |
| a repository the writer reads beside hidden ones | refused, the readable one named |
| several readable ones | refused, the first by qualified name, so the same request has the same answer |

The read is the decision point's own at repository level (`ReadableOn`), as for the warnings. A policy and an exposure rule keep
their refusals: their writers hold the list of repositories. **Applied in the spec:** R-AUTHZ-005, Q-AUTHZ-253, Q-AUTHZ-255, Q-AUTHZ-343,
Q-AUTHZ-461.

### Q-AUTHZ-467 · A selector that does not parse is never kept, and a scope is validated before it is judged

Status: **Decided by the development agent** on 2026-12-23 (SR-007) — selected from the options below; it stands until the owner
objects. Built: `patternCache` of [decide.go](../../internal/authz/decide.go), `coveredOn` of
[index_warning.go](../../internal/authz/index_warning.go), `Service.ParseScope` of [service.go](../../internal/auth/token/service.go).

Context: the decision point keeps the selectors of token scopes and CI grants compiled, 4096 entries at most, and kept those that do not
parse in a map the bound did not count, the whole text as the key. `validate-token-scope` handed it a scope no one had validated,
so any signed-in caller could fill a replica's memory, up to the body limit with each request.

| Option | For | Against |
|---|---|---|
| (a) Count the rejected texts in the bound and refuse long ones | Two lines | A caller still pushes other people's entries out of the cache with rubbish |
| (b) Keep no rejected text; compile a caller's selectors once per question (chosen) | Nothing the grammar refuses is ever stored | A rejected text in a stored grant is parsed at every use |
| (c) The shared cache with a weight in bytes | One bound in bytes | A larger change of a hot path, for a map of short keys |

**Choice:** (b). The questions asked of a grant before it is saved parse each selector once for the whole walk and leave nothing in the
cache, a valid text neither, so only stored grants fill it. A scope and a grant are validated when saved, so (b)'s cost is left to
a CI template that renders to no selector: 0.3 µs and three allocations per decision (measured on 2026-12-23). The token service's own
rules (R-AUTH-024: 16 KiB, 50 grants, the grammar) stand before every question about a scope a request carries: the check answers a scope
they refuse without warnings, the create with their 422. **Applied in the spec:** Q-AUTHZ-459.

### Q-AUTHZ-468 · The refusal of a token's path pattern counts what its owner or the caller reads

Status: **Decided by the development agent** on 2026-12-23 (SR-008) — selected from the options below; it stands until the owner
objects. Built: `scopeReaders` of [tokens_api.go](../../internal/api/v1/tokens_api.go).

Context: Q-AUTHZ-466 counts what "the writer" may read. A service account's token has two: who issues it and who owns it.

| Option | For | Against |
|---|---|---|
| (a) The token's owner | As for the warnings (Q-AUTHZ-461) | A new service account reads nothing yet, so its administrator loses the feedback |
| (b) The caller | One read | An Owner who issues for an account that reads more gets no feedback |
| (c) Either of the two (chosen) | The feedback stays in both cases | Two reads |

**Choice:** (c). It shows nothing new: whoever may issue an account's tokens can act as the account. The caller reads through its
credential's scope, as for the warnings. For a personal token, an Ollama key and a command-line login the two are one; for a CI mapping
the reader is its saver. Who may issue or save is decided before the pattern is judged. **Applied in the spec:** R-AUTHZ-005.

### Q-AUTHZ-469 · No project key is told to a caller without a credential while nothing is public

Status: **Decided by the development agent** on 2026-12-23 (SR-071) — selected from the options below; it stands until the owner
objects. Built: `projectInSight` of [projects_api.go](../../internal/api/v1/projects_api.go), which `getProject` and
`getProjectStorageQuota` share.

Context: the two reads looked the project up before they asked whether a caller without a credential reads anything at all, so
while nothing was `public` a stored key answered `401` and a missing one `404`. Project keys name teams, customers and products.

| Option | For | Against |
|---|---|---|
| (a) The gate before the lookup (chosen) | The order of every other read; no database read for a request that is refused anyway | None found |
| (b) Name it as a gap in [visibility.md](../security/visibility.md) | No code | The fix is smaller than the text |

**Choice:** (a). The order of a read that names a project and is public in its declaration:

| Step | Refused with |
|---|---|
| 1. Does any `public` level open anything to a caller without a credential? | `401`, whatever the key |
| 2. Is the project stored? | `404` |
| 3. Does the caller see it (R-AUTHZ-035 rule 8)? | the same `404` |

**Applied in the spec:** R-AUTHZ-035 rule 8.

### Q-AUTHZ-470 · A project names its people to an internal caller and to its members

Status: **Decided by the development agent** on 2026-12-23 (SR-079) — selected from the options below; it stands until the owner
objects. Built: `projectReads.people` and `toProject` of [projects_api.go](../../internal/api/v1/projects_api.go).

Context: a `public` project carried the sign-in names of its Owners, its creator and its last editor, and the pipeline that manages it, to
everyone, a visitor without an account included. They are the accounts with the most rights in the project.

| Option | For | Against |
|---|---|---|
| (a) By who asks: the Owners, the creator and the last editor to an internal caller at the main installation's own door and to who may list the members; the pipeline to the latter only (chosen) | Whom to ask for access (Q-UI-323) stays visible to the people of the company; the rule of [Q-MAL-131](malware-scanning.md#q-mal-131--the-replica-is-named-to-an-internal-caller-only) | An external user who is no member no longer reads whom to ask |
| (b) Withheld from a caller without a credential only | The smaller rule | Every external user and every job of a public CI still reads them |
| (c) Name it as a gap in [visibility.md](../security/visibility.md) | No code; some public registries show their maintainers | The names are sign-in names |

**Choice:** (a). An external user who is no member is an outsider like a visitor, and a request through a Bastion comes from outside. A
withheld name is `null` and its member stays required, so that an empty list keeps saying "no Owner". The hint of the section
**Details** names the Owners only to who is told them. Who may list the members
(a member, a holder of `projects:read`) reads the Owners there anyway, whatever door it comes through. This narrows Q-UI-323, which spoke
of a plain user, not of a visitor. **Applied in the spec:** R-AUTHZ-026, R-AUTHZ-035 rule 8; [api-and-ui.md](api-and-ui.md) R-API-047,
R-UI-020, Q-UI-323; [terraform-provider.md](terraform-provider.md) R-TFP-013.

### Q-AUTHZ-472 · The endpoint an explanation is asked on decides whether the repository exists

Status: **Decided by the development agent** on 2026-12-24 (SR-073) — selected from the options below; it stands until the owner
objects. Built: `Engine.explains` and `Engine.shows` of [explain_service.go](../../internal/authz/explain_service.go),
`Engine.traceHidden` and `Engine.hideTarget` of [explain.go](../../internal/authz/explain.go).

Context: the explained subject carries the question's `endpoint`, or none, in place of the request's. So on an endpoint with exposure
rules the explanation named class, format and grants of a repository whose list and read answer there as if it did not exist.

| Option | For | Against |
|---|---|---|
| (a) The request's endpoint decides existence, for every caller and every subject (chosen) | One condition; the rule R-EP-014 gives lists and reads, administrators included | An administrator asks about a hidden repository from an endpoint without rules |
| (b) The same for a caller's own explanation only | The smallest change | The explanation stays wider than the read of the same repository on that endpoint |
| (c) Name it as a gap in [endpoints-and-exposure.md](../security/endpoints-and-exposure.md) | No code; the caller holds the rights anyway | The endpoint's promise that a hidden repository looks missing stays broken |

**Choice:** (a). Two endpoints take part, each with one task:

| Endpoint | Decides |
|---|---|
| The one the request came on | Whether the repository, the package and the path exist for the asker |
| The one the question names | Whose exposure rules the explained decision applies; none without a name |

A hidden repository is explained on the question as asked, before its format spells the package, so the answer equals a missing one's
byte for byte. Inside a repository the endpoint exposes, a package or a path that no rule exposes is answered with the exposure alone,
and a deployment target the endpoint hides is not named
([Q-AUTHZ-53040](#q-authz-53040--inside-an-exposed-repository-an-explanation-tells-what-the-endpoint-it-is-asked-on-shows)).
**Applied in the spec:** R-AUTHZ-024; [endpoints.md](endpoints.md) R-EP-014. Test:
`TestR_AUTHZ_024_AnEndpointThatHidesARepositoryExplainsItAsMissing` (unit).

### Q-AUTHZ-473 · A Wiki route decides the wiki of the package it serves, and the kit serves it to a caller without the wiki

Status: **Decided by the development agent** on 2026-12-24 (SR-074) — selected from the options below; it stands until the owner
objects. Built: `embeddedIn` of [handlers_embedded.go](../../internal/formats/nuget/handlers_embedded.go) and check 15
([checks_wiki.go](../../internal/formats/formattest/checks_wiki.go)).

Context: NuGet's README route relied on the dispatcher's coarse check, which asks the wiki of the repository and names no package. Two
callers who read the artifacts by their level passed it without the wiki:

| Caller | Why the coarse check passes |
|---|---|
| Any reader of a virtual repository | Its gate is the artifacts level (R-AUTHZ-035 rule 5, Q-AUTHZ-274); the member's wiki was not asked |
| A reader with a grant on another package of the repository | A repository-level question matches every grant (Q-AUTHZ-455) |

Check 15 left out the routes declared `Wiki`, so nothing showed it.

| Option | For | Against |
|---|---|---|
| (a) The shared host carries the part for every `Wiki` route, through `Authorize` and the plan of a virtual repository | No handler has to remember | Touches every format's virtual path and the decision to fill a remote, where a wiki coordinate with `populate` is refused as a programming error |
| (b) The handler asks `Host.WikiReadable` for the package, on a virtual repository for each member, and check 15 serves the `Wiki` routes too (chosen) | The rule Ansible Galaxy's documentation route already follows; a few lines, and the kit keeps the next format from forgetting it | A handler is a second place to get right |
| (c) Name it as a gap in [visibility.md](../security/visibility.md) | No code; the README lies in the `.nupkg` as well (H-880) | A setting would silently not hold for one format |
| (d) The gate of a virtual repository asks its own wiki level | That level would mean something | Contradicts Q-AUTHZ-274, and leaves the second caller |

**Choice:** (b). The icon and the license stay artifacts metadata. **Applied in the spec:** R-AUTHZ-034, R-AUTHZ-035 rule 5;
[architecture.md](architecture.md) R-ARCH-010 check 15; [formats/nuget.md](formats/nuget.md) R-NUGET-024;
[formats/ansible.md](formats/ansible.md) R-ANS-037.

### Q-AUTHZ-550 · Another login on an account in use needs roles:write

Status: **Decided by the development agent on 2026-12-24** (package SRL-IDLINK-1) — selected from the options below; it stands until the
owner objects. It extends [Q-AUTHZ-69](#q-authz-69--what-identitieswrite-may-change-on-a-principal-that-holds-a-system-role). Built:
`guardNewLogin` of [guards.go](../../internal/auth/principal/guards.go), `Caller.NewLogins` set in
[auth_services.go](../../internal/api/v1/auth_services.go). Test: `TestR_AUTHZ_011_AnotherLoginOnAnAccountInUseNeedsRolesWrite`
(integration, area `identity`).

Context: Q-AUTHZ-69 protects the holders of a system role. Everybody else, a project's Owner for example, could be given a second login
identity by a holder of `identities:write` who then signed in as that person (SR-254). The same went for the subject of a pending link,
and for the e-mail address a pending link at a public issuer is claimed by.

| Option | For | Against |
|---|---|---|
| (a) Once a user has a linked identity, another way to sign in needs `roles:write` (chosen) | One rule at the act that does the harm, whatever the user holds | An administrator moves people to a second provider, not a security administrator |
| (b) Extend the role-holder guard to project roles, package owners, `manage` entries and CI delegations | Protects each of these holders | A security administrator could no longer correct or disable most users, and the next kind of right escapes the list |
| (c) Document it and name the subject in the event | No refusal | `identities:write` stays an impersonation |

| A patch of a user with a linked identity | Asks for `roles:write` |
|---|---|
| names a provider at which the user has no identity, with or without a subject | yes |
| gives the subject of a pending link | yes |
| changes the address to another one while a pending link remains | yes |
| repeats what is stored, removes a pending link, changes the display name, `external`, or the address with no pending link | no |

**Choice:** (a). The check runs in the transaction of the change; the refusal is a `403` that names `roles:write`. SCIM and
`quader admin` are not asked, as in Q-AUTHZ-69, and no CI token reaches the operation (Q-AUTHZ-448). `user.updated` names each identity
the change added in `identitiesAdded`: the provider, and the subject when one was given. A user who never signed in stays with whoever
manages identities ([H-2881](../security/login-and-sessions.md#h-2881--at-a-private-issuer-whoever-the-provider-gives-the-name-claims-the-pending-account)).
**Applied in the spec:** R-AUTHZ-011; [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-016, Q-AUTH-671.

### Q-AUTHZ-1180 · A role holder becomes external or internal through a group only by roles:write

Status: **Decided by the development agent on 2026-12-25** (package SRL-GROUPGUARD-1, SR-070) — selected from the options below; it stands
until the owner objects. It extends [Q-AUTHZ-69](#q-authz-69--what-identitieswrite-may-change-on-a-principal-that-holds-a-system-role).

Context: a user is external through its own flag or through a group that marks its members external (R-AUTH-044). The flag of a user who
holds a system role changed only with `roles:write`; the group did not ask. A holder of `identities:write` could therefore take
`internal` content away from an administrator or an auditor, or give it back to one an administrator had marked.

| Option | For | Against |
|---|---|---|
| (a) The external status of a role holder needs `roles:write` on every road, in both directions (chosen) | One rule: who holds a role is changed only by who may bind roles | One auditor in a partner group and a security administrator can no longer turn that group's switch |
| (b) Guard only the marking | Smaller | Leaves the direction that widens what the user reads, and the delete of the group |
| (c) Document it | No refusal | Two roads to one status keep different rules |

| Act on a group that marks its members external | Asks for `roles:write` when |
|---|---|
| Add or remove members, from the group's or the user's side | a user added or removed holds a system role, directly or through a group |
| Turn the switch on or off | a user in the group holds one |
| Delete the group | a user in the group holds one |

**Choice:** (a). The check runs in the transaction of the change, one query per act whatever the number of members; the refusal is the
`403` that names `roles:write` and says that a user concerned holds a role, with its `authz.denied` event. A service account carries no
external status and does not count. SCIM and `quader admin` are not asked, as in Q-AUTHZ-69. A new group cannot carry the switch, and
auto-join reaches new users only. The sign-in's group synchronization has no caller to ask
([H-5030](../security/permissions.md#h-5030--the-identity-providers-groups-mark-a-role-holder-external-without-roleswrite)).
**Applied in the spec:** R-AUTHZ-011, Q-AUTHZ-69; [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-044. Code:
`guardExternalChange` and `guardGroupExternal` of [guards.go](../../internal/auth/principal/guards.go). Test:
`TestR_AUTHZ_011_IdentitiesWriteDoesNotReachTheRoles` (integration, area `identity`).

### Q-AUTHZ-540 · While public is unavailable, the default level counts as at most internal

Status: **Decided by the development agent on 2026-12-24** (package SRL-VISDEFAULT-1, SR-076) — selected from the options below; it stands
until the owner objects. **Built:** `Rules.CreateDefault` of [visibility.go](../../internal/visibility/visibility.go), `createLevel` of
[internal/project](../../internal/project/visibility.go), `levelChoice.decide` of [internal/repository](../../internal/repository/visibility.go).

Context: an installation whose default is `public` and whose operator then switched anonymous access off kept creating public
repositories, and public projects for an API create without a level. The dialog, which names the default, got a 409.

| Option | For | Against |
|---|---|---|
| **(a) The default counts as the highest level at or below `internal` the caller may choose; a named `public` answers 409 (chosen)** | The plain create keeps working and opens no more than was asked, as in Q-AUTHZ-286 | The stored default and the applied one differ meanwhile, so the choices (R-API-076) answer the applied one |
| (b) 409 also for a create without a level | The literal rule | Whoever chose nothing gets an error only an administrator can end |
| (c) Lower the stored default when anonymous access goes off | One value | The configuration file would write a setting an administrator owns, and the default would not come back |

**Choice:** (a). Stored levels and the stored default stay. **Applied in the spec:** R-AUTHZ-033 rules 1 and 5, R-AUTHZ-037 rule 3;
[api-and-ui.md](api-and-ui.md) R-API-076.

### Q-AUTHZ-541 · A CI subject without its bundle is not internal, and an unreadable repository document is disabled and hidden

Status: **Decided by the development agent on 2026-12-24** (package SRI-AUTHZ-1, SR-266) — selected from the options below; it stands
until the owner objects. **Built:** `Subject.Internal` of [visibility.go](../../internal/authz/visibility.go), `addRepositories` of
[index.go](../../internal/authz/index.go). Tests: `TestR_AUTHZ_030_WhoReadsByEachLevel`,
`TestR_AUTHZ_015_AnUnreadableRepositoryDocumentIsDisabledAndHidden` (unit).

Context: two states nothing produces today were read openly. A CI subject that carries no bundle held no grant and yet read what is
`internal`; a repository whose stored document does not parse was enabled in the index, while the repository layer loads the same row as
disabled, and it followed the instance's `hide_existence`.

| Option | For | Against |
|---|---|---|
| **(a) Both are closed in the decision point (chosen)** | It refuses on its own, whatever a later caller hands it, and says the same as the repository layer | Tests that build a CI subject give it a bundle |
| (b) Leave them, because nothing reaches them | No code | A test held the open default as the rule, so a later mistake would pass unseen |

**Choice:** (a). `remote.cacheFillAction` of an unreadable document needs no reading: a disabled repository fills nothing. **Applied in the
spec:** R-AUTHZ-030, [Q-AUTHZ-155](#q-authz-155--the-ownership-settings-of-a-repository-the-formats-default-whenever-the-member-is-absent-no-shared-domain-before-r-authz-020).

### Q-AUTHZ-1140 · An account of another project is named only to who may list the accounts

Status: **Decided by the development agent on 2026-12-24** (package SRL-OWNERORACLE-1, SR-072) — selected from the options below; it
stands until the owner objects. **Built:** `refuseAccountElsewhere` of [ownership.go](../../internal/authz/ownership.go), asked by
`AddOwnerTx` and `ReservationOwners`. Tests: `TestR_AUTHZ_019_OwnershipOperationsOverHTTP` (integration, `authz`), `TestClaimsAPI`
(integration, `repository`).

Context: [Q-AUTHZ-197](#q-authz-197--what-a-project-administrators-policy-list-and-validation-tell-about-other-objects) hides the accounts of
other projects from an Owner who writes a policy. Adding a package owner, or reserving a prefix, still told them from a missing one.

| Option | For | Against |
|---|---|---|
| **(a) The same rule for owners: `unknown`, unless the caller holds `identities:read` (chosen)** | One rule for every place that takes a principal; who can list the accounts keeps the reason | A mistyped project in a name is no longer named to a package owner |
| (b) Policies only | The smaller change | The same names stay readable one operation further |
| (c) `unknown` for everybody | No question who asks | An administrator loses the reason that helps, against Q-AUTHZ-197 |

**Choice:** (a). That a user, a group or an account of the own project exists is told by design: adding it succeeds. **Applied in the
spec:** R-AUTHZ-019, R-AUTHZ-039.

### Q-AUTHZ-1141 · The guard of role holders does not reach a project's roles

Status: **Decided by the development agent on 2026-12-24** (package SRL-OWNERORACLE-1, SR-075) — selected from the options below; it
stands until the owner objects. No code.

Context: a holder of `identities:write` can add itself to a group that is Owner of a project. The guard of
[Q-AUTHZ-69](#q-authz-69--what-identitieswrite-may-change-on-a-principal-that-holds-a-system-role) covers the holders of system roles only.

| Option | For | Against |
|---|---|---|
| **(a) Say it ([H-394](#h-394--whoever-controls-a-project-administrator-group-administers-the-project)) (chosen)** | Filling groups is what the role is for; an administrator reads what the right includes | The step stays possible |
| (b) Ask `projects:write` for a member of a group that belongs to a project | Closes the direct way | Neither a security administrator nor a provisioning pipeline could add a person to a team any more |
| (c) Count a project's Owners as role holders | One guard | Nobody but an administrator could disable a leaver who owns a project |

**Choice:** (a). **Applied in the spec:** R-AUTHZ-011, H-394.

### Q-AUTHZ-1142 · Who added an owner is named to an internal caller

Status: **Decided by the development agent on 2026-12-24** (package SRI-OWNERS-1, SR-313) — selected from the options below; it stands
until the owner objects. **Built:** `packageOwnerOf` of [ownership_api.go](../../internal/api/v1/ownership_api.go). Tests:
`TestR_AUTHZ_019_WhoAddedAnOwnerIsNamedToInternalCallers`.

Context: `GET …/owners` needs `read`, which on a public repository an anonymous caller has. It named the person who added each owner.

| Option | For | Against |
|---|---|---|
| **(a) `addedBy` to an internal caller at the main installation's own door, `null` to everyone else** | The rule of [Q-AUTHZ-470](#q-authz-470--a-project-names-its-people-to-an-internal-caller-and-to-its-members) and of the signing keys | An internal plain reader reads the name |
| (b) To who may change the owners or holds `policies:read` | The narrowest reading | A second rule for the same kind of data, and more decisions per read |
| (c) No `addedBy` at all | Least data | A manager without access to the audit trail no longer sees who added an owner |

**Choice:** (a). The answer to adding an owner, the effective read and the permission explanation keep the name: their callers added the
owner, manage the name or hold `policies:read`. **Applied in the spec:** R-AUTHZ-019.

### Q-AUTHZ-1220 · A project holds at most 500 policies and 5,000 patterns

Status: **Decided by the development agent on 2026-12-25** (package SRL-POLICYCOUNT-1, SR-233) — selected from the options below; it
stands until the owner objects. **Built:** `maxProjectPolicies` and `maxProjectPatterns` of
[pattern.go](../../internal/authz/pattern.go), `checkProjectBounds` of [store.go](../../internal/authz/store.go). Test:
`TestR_AUTHZ_021_AProjectHoldsABoundedNumberOfPoliciesAndPatterns` (integration, area `authz`).

Context: every replica holds every policy in the index that decides each request, its patterns compiled once per name rule of the
repositories it covers. A project's Owner writes policies, and nothing counted them.

| Option | For | Against |
|---|---|---|
| (a) Two constants: the policies of a project and their patterns together (chosen) | The pattern sum is what bounds the memory, to about 5 MiB of text per project and name rule; it follows the 1,000 exposure rules of an endpoint | Two chosen numbers and a new code |
| (b) The number of policies alone, as a setting | One count | A setting nobody asked for, and full policies still add up to hundreds of MiB |
| (c) Write it down as a gap | An Owner is a trusted role | This table feeds the decision of every request on every replica |

**Choice:** (a), with 500 policies, so that a policy per repository and role fits; the count only bounds the grants a decision walks. The
write is counted in its own transaction, after it, so a name that exists is still `already_exists`; the refusal rolls it back. An update
that adds no pattern is never refused, so a policy can always be narrowed and its entries changed. No lock: writes at the same moment may
pass a bound by their number, which does no harm. The numbers were chosen, not measured. **Applied in the spec:** R-AUTHZ-005, R-AUTHZ-021.

### Q-AUTHZ-9100 · An owner's ID, display name and avatar are told to whom a project names its people

Status: **Decided by the development agent** on 2026-12-28 (package GAP-69) — selected from the options below; it stands until the
owner objects. **Built:** `packageOwnerOf` and `toldPeople` of [ownership_api.go](../../internal/api/v1/ownership_api.go), the claims'
owners in [claims_api.go](../../internal/api/v1/claims_api.go). Tests: `TestR_AUTHZ_019_AUserAmongTheOwnersIsDescribedToWhoIsToldThePeople`,
`TestR_AUTHZ_019_WhoIsToldTheOwnersPeople` (unit), a subtest of the integration area `authz`.

Context: `GET …/owners` named an owner by its reference alone. The page took the picture and the display name from the project's members,
so an owner who is no member had the generated avatar of its reference.

| Option | For | Against |
|---|---|---|
| (a) `id`, `displayName` and `avatarUrl` by the rule of [Q-AUTHZ-470](#q-authz-470--a-project-names-its-people-to-an-internal-caller-and-to-its-members) (chosen) | The people of the company and the project's members see the person; one rule for a project's people | An outsider still sees the generated avatar |
| (b) To every reader | One answer for all | A public repository would tell a visitor the person's name and picture |
| (c) By a second read of the principals | The owners' answer stays small | A read a Maintainer may not call, and one more request per page |

**Choice:** (a). To everyone else the three are `null` and the members stay required. A group, a service account and a CI identity have
none. A reservation's owners carry them for whoever reads the name rules, who holds `manage`. They are the user's as of now, and the
answers are not stored, so a changed picture does not move the `ETag` of the name rules. **Applied in the spec:** R-AUTHZ-019.

### Q-AUTHZ-17000 · A CI mapping is an owner through the CI projects its jobs can come from

Status: **Decided by the development agent** on 2026-12-28 (package GAP-66) — selected from the options below; it stands until the
owner objects. **Built:** `ownerIdentitiesOf` of [effective.go](../../internal/authz/effective.go), `Node.MayAdmit` of
[condition.go](../../internal/ci/claims/condition.go). Tests: `TestR_AUTHZ_024_ThePublishVerdict`,
`TestR_AUTHZ_024_AMappingOwnsThroughItsCIProjects`, `TestR_CI_010_MayAdmitJudgesTheOneClaimItKnows` (unit), a subtest of the integration area `ci`.

Context: a grant with `ownership: bind_project` claims a name for the job's CI project, which is no principal. The effective read listed the
mapping as `not-owner`, although the jobs of that project publish.

| Option | For | Against |
|---|---|---|
| (a) `owner` for the mapping with the CI projects named beside it, where the mapping's condition can admit them (chosen) | The row says that and through which project its jobs publish; a mapping for another project stays `not-owner` | The condition is read for the project's ID alone |
| (b) A row of its own per CI project | One verdict per row | It is no principal and holds nothing: its actions are the mapping's |
| (c) `owner` for every mapping of the issuer | No condition is read | False for each mapping pinned to another project |

**Choice:** (a). A condition excludes a project where no job with the project's ID can match it. One that tests the project's path excludes
nothing, so the row can name a project whose jobs the mapping refuses. A project that reaches the repository only
through a mapping's groups has no row of its own, as before: the group is listed. **Applied in the spec:** R-AUTHZ-024.

### Q-AUTHZ-25210 · A read scope states the gate of every nested virtual repository

Status: **Decided by the development agent** on 2026-12-28 — selected from the options below; it stands until the owner objects.
**Built:** `Engine.nestedGateShut` of [decide.go](../../internal/authz/decide.go), `ReadScopeOn` of
[visible.go](../../internal/authz/visible.go), `CompileRows` of [rows_compiled.go](../../internal/authz/rows_compiled.go). Tests:
`TestR_API_029_ReadScopeAgreesWithTheDecisionPoint` (its run over nested virtual repositories),
`TestR_AUTHZ_009_AReadScopeStatesTheNestedGateOnlyWhereItIsAsked`.

Context: a read scope (Q-AUTHZ-168) answers a listing in three forms: the shape of a repository, `MayRead` for one row, and the compiled
rows (Q-API-489). R-AUTHZ-009 rule 2 asks the gate of each nested virtual repository between the addressed one and a member. The question
names no package, version or path, so for one subject, one addressed repository and one member the answer is the same for every row.

| Option | For | Against |
|---|---|---|
| (a) The shape and the compiled rows state the gate: a shut one is `ReadNone` and "no row" (chosen) | Exact, because the gate does not depend on the row; the three forms agree, so a listing may ask whichever it needs | – |
| (b) `CompileRows` answers "not compiled" for a member behind a nested virtual repository | A smaller change | Every such member loses the compiled statement although its decision is a constant; the shape says nothing of the gate |
| (c) Each listing asks `MayRead` first, or takes its members from the resolution's plan | The decision point stays | Every listing has to show for itself that it does |

**Choice:** (a). The gate is asked with the kind of a metadata read, as `MayRead` asks it. The member's first place in the resolution
order decides: one that is listed again after the nested repository is left out as well, as a single read through the addressed
repository refuses it. A subject that a fixed rule decides (system,
certificate, link) meets no gate, so its shape is its rule's; the rows of a CI token are stated too (Q-API-489).

**Rationale:** the decision point is the one place that knows the gate, and what it hands to a listing must not depend on the form the
listing asks for. The database learns nothing new: "no row" is a filter its functions evaluate.

**Applied in the spec:** R-AUTHZ-009 rule 2; [api-and-ui.md](api-and-ui.md) R-API-028, R-API-029, Q-API-489.

### Q-AUTHZ-33690 · The removal of a repository clears its ownership rows after the row has gone

Status: **Decided by the development agent** on 2026-12-29 (package SRF-DELETELATEOWNER-1) — selected from the options below; it stands
until the owner objects. **Built:** `RemovedHooks` of [service.go](../../internal/repository/service.go), called by `finishDelete` and
`deleteNow` of [delete.go](../../internal/repository/delete.go); `OwnershipHook.OnRemoved` of
[ownership.go](../../internal/authz/ownership.go); `HoldForWrite` of [busy.go](../../internal/repository/busy.go), called by
`debCoordinates.Replace` of [wire_deb_api.go](../../internal/app/wire_deb_api.go) and by `AddOwnerTx` and `RemoveOwnerTx`
(`holdTarget`). Tests: `TestR_AUTHZ_018_TheRemovedHookRunsForTheHooksThatHaveOne` (unit), a subtest of `TestDelete` (integration, area
`repository`), of `TestR_AUTHZ_018_OwnershipHoldsForUploadAndCoordinates` (area `deblocal`) and of `TestR_AUTHZ_019_OwnerOperations`
(area `authz`).

Context: the delete hooks run before the repository's row goes ([Q-AUTHZ-156](#q-authz-156--the-ownership-rows-of-a-deleted-repository-go-in-the-transaction-that-deletes-its-row)),
and the removal of the row waits for the open writes that name it by a foreign key. A claim such a write
records is committed after the hooks ran.

| Option | For | Against |
|---|---|---|
| (a) An optional hook after the removal of the row, in the form of `MarkHooks`; the ownership rows are cleared there alone (chosen) | It runs when the writes the removal waits for have ended; the deletion holds no ownership row while it waits; a hook with nothing to clear implements nothing | One more optional interface |
| (b) The rows cleared twice, before the row goes and once more after it | Nothing: both run in one transaction, so nobody sees the first clearing earlier than the second | The deletion would hold the domain's rows while it waits for the repository's row, the reverse of a publish, which holds the repository's row and then locks the row of its name |
| (c) Every hook after the removal | No new interface | Hooks read rows that the foreign keys have removed by then (exposure rules, selectors, accounts) |
| (d) A foreign key from `package_ownership` to the repository | The database does it | The table is keyed by a domain on purpose (R-AUTHZ-020), which need not be one repository |

**Choice:** (a). `OnDelete` of the ownership hook does nothing. A write locks a name's row after it holds the repository's row or
the package's; a change of a Debian file's coordinates, which stores neither first, asks for the repository's row
(`repository.HoldForWrite`). An owner change through the API holds the repository's row `FOR KEY SHARE` (R-AUTHZ-019), so the removal
waits for it too. **Applied in the spec:** R-AUTHZ-018 (rule 8).

### Q-AUTHZ-42960 · A download is counted for a caller who may download the item

Status: **Decided by the development agent** on 2026-12-30 (package SRF-TAGMANIFESTREAD-1) — selected from the options below; it stands
until the owner objects. **Built:** `Host.countsDownload` and `requestState.readOf` of [state.go](../../internal/formathost/state.go), asked by
`Serve` and `RecordDownload` of [ingest.go](../../internal/formathost/ingest.go) and by the remote's `Artifact` of
[remote.go](../../internal/formathost/remote.go). Tests: `TestR_STOR_015_ADownloadIsCountedForACallerWhoMayDownload` (unit),
`TestR_OCI_009_AReaderOfMetadataReadsAManifestByItsTagAndPullsNothing` and
`TestR_OLL_003_AReaderOfMetadataReadsAManifestByItsTagAndPullsNothing` (kit).

Context: some documents count as a download when they are served: the manifest of an image's tag is the pull of a client that asks by tag
([formats/oci.md](formats/oci.md) Q-OCI-222). `content:metadata-read` alone reads documents and downloads nothing (Q-AUTHZ-172).

| Option | For | Against |
|---|---|---|
| **(a) On a route that is no `Download`, the host asks the read the request was allowed once more as an artifact's, and counts where it is allowed (chosen)** | One rule for every format; only the kind differs, so nobody who may pull loses a count | One more decision in memory per served document |
| (b) The manifest of a tag is asked as an artifact | No second question | A reader of metadata loses the document the version page shows |
| (c) Every read of a document counts | Nothing to build | The download statistics and the audit log name a download by a role that has none |

**Choice:** (a). What is not counted moves no last download, writes no `artifact.downloaded`, lists no tag at a remote and carries no
`Quader-Bastion-Counted`. The question is in memory and writes no audit event. A `Download` route asked it already.

**Applied in the spec:** Q-AUTHZ-172, R-AUTHZ-008; [storage.md](storage.md) R-STOR-015; [api-and-ui.md](api-and-ui.md) R-API-079;
[repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-065; [usage-and-limits.md](usage-and-limits.md) R-LIM-007;
[formats/oci.md](formats/oci.md) Q-OCI-222, R-OCI-009; [formats/ollama.md](formats/ollama.md) R-OLL-003, R-OLL-016.

### Q-AUTHZ-52950 · A read asks for `manage` as a question, and a refused act records its refusal once

Status: **Decided by the development agent** on 2026-12-31 (package SRF-MANAGEASK-1) — selected from the options below; it stands
until the owner objects. **Built:** `Access.Manages`, `Access.Hides` and `Access.Sees` of [access.go](../../internal/api/edge/access.go);
`Caller.quietly` of [copy_source.go](../../internal/files/copy_source.go);
`manages`, `mustManage` and `refuseHidden` of [remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go); `mayValidate` of
[authz_api.go](../../internal/api/v1/authz_api.go); `CheckDecisionsAreNoQuestions` of
[heldquestions.go](../../internal/archtest/heldquestions.go). Tests: `TestR_AUTHZ_029_AReadThatChoosesWhatItShowsRefusesNothing`,
`TestR_AUTHZ_029_ARefusedActRecordsOneRefusal`, `TestR_AUTHZ_029_TheQuestionAnswersAsTheDecision`,
`TestR_AUTHZ_029_AReadOfARemotesFilesRefusesNothing`, `TestR_AUTHZ_029_ADecisionIsNeverAskedAsAQuestion`.

Context: many answers show a manager of a repository more than a reader: an address, a count, an action. The reader asked for the answer
and got it, so nothing was refused. An act admits its caller by one of several rights.

| Option | For | Against |
|---|---|---|
| **(a) The read asks a question that records nothing; an act asks every right that admits it by questions and decides last (chosen)** | The audit log and `quader_authz_decisions_total` hold what somebody was refused, once and for the right that was missing | An act evaluates a right twice when it is refused |
| (b) The decision takes a mark "do not record" | One function | A decision with the mark on an act loses the refusal, and nothing shows it |
| (c) The audit log drops the refusals of `manage` on a read | No change of the callers | It drops the refusals of acts that are answered by a read's route as well |

**Choice:** (a). The question evaluates what the decision evaluates, with the ceiling of the endpoint and the token's scope, after the
repository was looked up, so the two agree for a repository whoever asks; a caller without a credential is answered no. An act on a row
or a bulk that only a holder of `manage` is shown answers `404` and records the refusal of `manage`. One hidden because the caller does
not read its name answers `404` and records nothing, and so does the read of a row, a bulk or a sync the caller is not shown. The files
service asks by `Caller.quietly`; whether a caller may know the repository of a copy or of the trash is
[Q-AUTHZ-134](#q-authz-134--a-change-message-starts-a-build-of-its-own-a-capability-probe-records-nothing-the-anonymous-switch-is-read-once).
The architecture test refuses `Decide(…).Allowed()` and `Decide(…).Outcome` in `internal/api/v1` and `internal/files`.

**Applied in the spec:** R-AUTHZ-029.

### Q-AUTHZ-53040 · Inside an exposed repository an explanation tells what the endpoint it is asked on shows

Status: **Decided by the development agent** on 2026-12-31 (package SRF-EXPLAINEP-1) — selected from the options below; it stands until the
owner objects. **Built:** `Engine.shows` of [explain_service.go](../../internal/authz/explain_service.go), `Engine.traceHidden` and
`Engine.hideTarget` of [explain.go](../../internal/authz/explain.go). Tests, unit:
`TestR_AUTHZ_024_AnEndpointExplainsNoMoreOfAnExposedRepositoryThanItShows`,
`TestR_AUTHZ_024_AnEndpointThatHidesADeploymentTargetDoesNotNameIt`.

Context: an endpoint with exposure rules shows a part of a repository. The explanation names grants, owners, a reservation and whether a
name holds versions, for whatever the question names.

| Option | For | Against |
|---|---|---|
| **(a) The rule of Q-AUTHZ-472 one level deeper: what the endpoint of the request hides is answered with the exposure alone (chosen)** | One question to the ceiling, a read of the coordinate, for every caller and subject; decided before a grant or an owner is read | Who has to see it all asks on an endpoint without rules and names the restricted one in the question |
| (b) The same for callers without `policies:read` | An administrator explains from everywhere | The ceiling binds administrators on every other read (Q-EP-12) |
| (c) Only the owners and the reservation left out | More of the trace stays | The sources and their count still tell of the package |

**Choice:** (a).

| The question names | The endpoint of the request | The answer |
|---|---|---|
| A package or a path | hides it (a path of a version its rules leave out included) | One `exposure` step per action, 404 `deny.exposure`; the same for a name that exists and one that does not |
| A write on a virtual repository | does not show the package on the deployment target | The decision stays. The `deploy-target` step carries it, with the `exposure` `hidden` and no name; no step decided there follows |
| `deploy` on a name | has exposure rules | The ownership of the name is not read: the step is `skip`, without owners, reservation or versions, and the decision is the grants'. Such an endpoint takes no write |
| A write on what it shows | — | Explained in full, but for the ownership of a name. That such an endpoint takes no write is told when the question names it |

**Applied in the spec:** R-AUTHZ-024, Q-AUTHZ-472; [endpoints.md](endpoints.md) R-EP-014.

### Q-AUTHZ-66410 · A reservation and an owner hold for every spelling a format takes as one name

Status: **Decided by the development agent** on 2027-01-01 (package SRF-NAMEFOLD-1) — selected from the options below; it stands until the
owner objects. **Built:** `catalog.NameFold`, `readOtherSpelling` and `coveringPattern` of
[reservation.go](../../internal/authz/reservation.go), `namesOwned` of [reservations.go](../../internal/repository/reservations.go),
migration `00432_package_ownership_fold`. Tests, unit: `TestR_AUTHZ_018_AClaimUnderAReservationRecordsItsOwners`,
`TestR_REPO_023_TheNamesOfNewReservationsAreReadOnce`, kit check 10; integration: one case each in `publocal`, `cranlocal`, `helmlocal`,
`golocal` and `npm`, the owners, the effective read and the warning in `rubygemslocal`, the migration in `postgres`.

Context: a local repository of six formats holds one spelling of a name. Whoever starts one spelling has the name there.

| Option | For | Against |
|---|---|---|
| **(a) The format declares the key of a name's spellings beside its name rule; ownership reads it for reservations, owners and the warning's count (chosen)** | One declaration, held by the kit; a format says it where it says its names | One column on `package_ownership` |
| (b) A map of the keys where ownership is wired | No change of the contract | A format added later is forgotten there |
| (c) The name rule itself folds | Nothing new | Grants, claims and delivery rules compare names as written, as the clients do; an upstream's two spellings would become one |
| (d) The format's writer asks for the held spelling first | No column | Six writers, and a name assigned before its first publish has no row to find |

**Choice:** (a).

| Question | Answer |
|---|---|
| Two spellings are claimed, a third is started | The first in byte order decides |
| A reservation and another spelling's owners meet | The owners: an owned name is not decided by a reservation |
| The 403 | Does not name the other spelling, since the caller need not be able to read it; the audit event does (`spelling`) |
| `GET …/owners` | Answers for the name as it is written |
| `POST /authz/explain` of the caller itself | Names the other spelling's owners to a caller who may read both names |
| `GET /authz/effective` | Shows the other spelling's state, and its owners to a caller who holds `policies:read` or may read that spelling |
| The claim API's warning | Counts the names of every spelling |

**Applied in the spec:** R-AUTHZ-018, R-AUTHZ-024; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-023;
[architecture.md](architecture.md) R-ARCH-008; the name rule of each of the six formats.

### Q-AUTHZ-15390 · The action of `cacheFillAction` is asked of what the caller holds

Status: **Decided by the development agent** on 2027-01-02 (package SRF-POPULATERULES-1) — selected from the options below; it stands until
the owner objects. **Built:** `populate` and `Subject.withoutCeilings` of [populate.go](../../internal/authz/populate.go). Tests, unit:
[populate_ceiling_test.go](../../internal/authz/populate_ceiling_test.go).

Context: an endpoint with exposure rules (R-EP-013) and a Bastion's distribution (R-AUTHZ-043) admit no action but `read`. The populate
check of a remote with `cacheFillAction: deploy` asks for `read` and for `deploy`.

| Option | For | Against |
|---|---|---|
| **(a) Both ceilings decide the read; the second question is what the caller holds (chosen)** | R-EP-019 as written: the subject's populate check decides as on the default endpoint. The client reads, Quader writes its cache | None found: a name no rule exposes ends at the read |
| (b) The ceilings refuse the second question too | One rule for every question | A frozen mirror is filled by nobody there, whatever the operator grants, and its reach through a Bastion is never `full` |

**Choice:** (a) Both ceilings decide the read, the caller's own rights the action.

| Question | Answer |
|---|---|
| Who fills there | Who fills on the default endpoint. The anonymous caller through a Bastion, a browser session, a system, a certificate and a link subject never do, nor anybody with `cache_fill: false` |
| Token scope, levels, grants | Decide the second question as on the default endpoint |
| A CI token bound to its triggering user | The user's own decision is asked the same way |
| A write of the client | Stays under both ceilings: `endpoint_read_only`, and through a Bastion the refusal of R-AUTHZ-043 |

**Applied in the spec:** R-AUTHZ-008, R-AUTHZ-043; [endpoints.md](endpoints.md) R-EP-013, R-EP-019, Q-EP-9.

### Q-AUTHZ-15370 · The delete of a repository that holds a global claim needs the right that removing the claim needs

Status: **Decided by the development agent** on 2027-01-02 (package SRF-GLOBALCLAIMDELETE-1) — selected from the options below; it stands
until the owner objects. **Built:** `claimsOfDelete` of [delete.go](../../internal/repository/delete.go), `deleteCaller` of
[repositories_api.go](../../internal/api/v1/repositories_api.go). Tests, integration:
[shadowing_delete_test.go](../../test/integration/virtual/shadowing_delete_test.go),
[repository_delete_shadowing_test.go](../../test/integration/api/repository_delete_shadowing_test.go),
[provisioning_test.go](../../test/integration/ci/provisioning_test.go).

Context: a claim of scope `global` keeps its names in every virtual repository of the format and at every remote repository, whichever
project they belong to. Removing it needs `repositories:write-config`
([Q-REPO-105](repositories-and-proxy.md#q-repo-105--a-global-claim-is-changed-only-with-repositorieswrite-config-also-when-it-is-narrowed-or-dropped)).
The delete of its repository ends it too, and the role Owner may delete the repositories of its project.

| Option | For | Against |
|---|---|---|
| (a) The role Owner is enough | One right for every delete | A reservation for the whole installation ends by the act of one project |
| **(b) The delete needs the right that removing the claim needs (chosen)** | One rule for the end of a `global` claim, whichever way it ends | An Owner asks an administrator for this one delete |
| (c) The claim outlives its repository | The names stay kept | A claim without a repository: names that resolve to nothing until somebody removes it, and another table |
| (d) A `409` that names the patterns and takes a confirmation | The Owner knows what ends | The Owner still lifts what an administrator set |

**Choice:** (b), for the reason of Q-REPO-105.

| Question | Answer |
|---|---|
| Who deletes it | A holder of `repositories:write-config` for every project. A provisioning choice narrowed to projects (Q-AUTHZ-445) holds it within them and is refused as an Owner is |
| The answer | `403 forbidden` with the patterns, five at most and the number of the rest. It comes before a referencing repository or a name is named and before a remote repository is asked. The patterns are the repository's own: its Owner reads them, and a provisioning choice administers the repository (Q-REPO-15350) |
| The way out | An administrator deletes the repository, or narrows the claims to `members`; then the Owner deletes it |
| Where it is decided | In the delete's transaction, under the repository's row, on the claims read there. In a batch the refusal is the key's own result |

**Applied in the spec:** R-AUTHZ-026; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-013, R-REPO-014, R-REPO-023.

### Q-AUTHZ-15550 · A change its service refuses is recorded once, with the repository it is of

Status: **Decided by the development agent** on 2027-01-02 (package SRF-SHADOWAUDIT-1) — selected from the options below; it stands until
the owner objects. **Built:** `RecordRefused` of [audit.go](../../internal/authz/audit.go), `RefusedChange` of
[refused_change.go](../../internal/repository/refused_change.go), `WithShadowing` of
[shadowing.go](../../internal/repository/shadowing.go), `globalClaimGuard` of [claims_api.go](../../internal/api/v1/claims_api.go),
`restrictedVulnerabilities` of [delegated.go](../../internal/repository/delegated.go), `resolveLevels` of
[visibility.go](../../internal/repository/visibility.go), `shadowNames.refused` of
[shadow_names.go](../../internal/api/v1/shadow_names.go). Tests, unit: `TestR_AUTHZ_029_DecisionAudit`, `TestR_REPO_014_BatchRules`,
`TestR_REPO_048_TheGrantsAreLearntOutsideTheWrite`, and the cause of each weaker gate in the tests of `restrictedVulnerabilities`;
integration: [shadowing_names_test.go](../../test/integration/api/shadowing_names_test.go),
[repository_delete_shadowing_test.go](../../test/integration/api/repository_delete_shadowing_test.go),
[shadowing_delete_test.go](../../test/integration/virtual/shadowing_delete_test.go),
[owner_repositories_test.go](../../test/integration/projects/owner_repositories_test.go),
[visibility_test.go](../../test/integration/projects/visibility_test.go),
[clamav_test.go](../../test/integration/upstream/clamav_test.go).

Context: some refusals are found by the service, inside the transaction of a change that the decision point admitted, because only the
stored rows or the document of the request show them. The transaction rolls back.

| Option | For | Against |
|---|---|---|
| **(a) `authz.denied` with the repository of the change, after the rollback (chosen)** | One event type, filter and deduplication for every refusal; the answer does not wait | The event is asynchronous, as every refusal's |
| (b) An event type of its own | A filter of its own | Who looks for refusals searches two types |
| (c) The names and the repositories that hold them in the event | An auditor sees what was withheld | A package that several repositories hold stands under the repository of the change, in an event its caller caused |

**Choice:** (a).

| Question | Answer |
|---|---|
| What it holds | The caller with its credential, the repository the change is of, its project, the reason and the status. No package, no number, no repository that holds a name. An administrator who makes the same request is told the names |
| Which refusals | The table below. The reason is `deny.capability` where a capability is missing, and the capability stands as `required_action` and as `permission` |
| How many | One for each answer. A batch delete: one per refused key. A batch that is stored whole or not at all, and a quick setup: one, for the first refused entry, whose code the answer has. Several registries switched on together: one for each of them. The level of all registries: one, for the registry the change stops at |
| A create | The repository is the one the request names. A document with field errors is answered 422 first and records nothing |
| Runs of a write that asks first | None is recorded before the last one |
| A request repeated under its `Idempotency-Key` | The stored answer is given and the change does not run: no second event |
| The same refusal again without a key | An event again, which the audit writer folds into the window's summary with the number of repeats (R-OPS-015) |

| The change | The answer | Reason | `required_action` |
|---|---|---|---|
| Any that lets other members answer for a name the caller is not told (Q-REPO-15350) | `403 shadowing_withheld` | `deny.shadowing_withheld` | `confirmShadowing` |
| A claim of scope `global` is added, kept, narrowed or removed (R-REPO-023) | `403 forbidden` | `deny.capability` | `repositories:write-config` |
| A repository with a claim of scope `global` is deleted (Q-AUTHZ-15370) | `403 forbidden` | `deny.capability` | `repositories:write-config` |
| `vulnerabilities` or `rpm.distribution` made weaker, on a create against the defaults (Q-VULN-69, Q-RPM-85340) | `403 vulnerability_weakening_refused` | `deny.capability` | `repositories:write-config`; `vulnerabilities:triage` allows it too |
| `malware.onlyChecked` switched off (Q-MAL-31) | `403 malware_weakening_refused` | `deny.capability` | the same |
| The gate of signatures made weaker (R-SIG-061) | `403 signature_weakening_refused` | `deny.capability` | the same |
| A restricted level of a repository or a registry (R-AUTHZ-037) | `403 visibility_level_restricted` | `deny.capability` | `security-settings:write` |

**Applied in the spec:** R-AUTHZ-029; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-013, R-REPO-048.

## What this does not cover

### H-21 · A generic repository has no reservation, and a reservation is per repository

Reservations (R-AUTHZ-018 rule 1, Q-AUTHZ-344) close the gap this entry named for every format with
package names. Two parts stay, by the owner's #32-D1 and #32-D2 of 2026-12-06:

- A generic repository has no package names, so no claim and no reservation: every Developer of the
  project adds a new file anywhere in it. Replacing a file needs `overwrite` (Maintainer); a team's
  area is a folder narrowed by a policy, or a repository of its own.
- A reservation is a claim of one repository: it does not reach another repository, project or
  installation the way nuget.org's ID prefix reservation does. A `global` claim keeps the name from
  every remote of the format, but publishing into another local repository is that repository's
  matter.

### H-22 · No two-person rule for permission changes

A single `admin` or `security-admin` can grant any content right, including to itself, in one step.
Changes are audited in the same transaction, but nothing requires a second person to approve them
before they take effect.

### H-23 · Allowed downloads are not attributable by default

With the default `authz.audit.reads: denied`, a principal that reads within its rights leaves no audit event. The usage store
records, in every mode of the limits, each reader's requests and bytes per repository, per five minutes for 25 hours and per hour
for 30 days ([usage-and-limits.md](usage-and-limits.md) R-LIM-027, R-LIM-028); which artifacts were read, and any reading older than
30 days, cannot be reconstructed unless `reads: all` was set beforehand.

### H-392 · A project administrator can enumerate user and group names

An Owner of a project looks up users, groups and the project's service accounts by the start of a name or of a word of it, two
characters or more, 20 results per call (Q-AUTHZ-182), to name its members and the principals of its policies. Since 2026-11-18
(W-12, R-API-077) a user's result carries its display name, its ID and the path of its uploaded avatar besides its username, so the
field can show the person's row (R-UI-150). Repeated calls list every active user's username and display name and every active
group's name of the installation, which is in part also what the reason `unknown` on a policy write reveals. The general rate
limit (R-API-016) bounds the speed, the 2-character minimum and the limit of 20 the width of one call. No e-mail address, status,
origin, sign-in time or membership is returned; disabled users, the local administrator and auto-join groups are not offered. Names
and faces of people stay visible to every Owner of the installation; a deployment where that is unacceptable names few Owners when it
creates a project.

### H-394 · Whoever controls a project administrator group administers the project

A group that is a member of a project is filled by the identity provider (R-AUTH-008) or in Quader by a holder of `identities:write`. Each
reaches the group's role in the project, the role Owner included, and what an entry of a project's policy gives the group, `manage` included
([Q-AUTHZ-1141](#q-authz-1141--the-guard-of-role-holders-does-not-reach-a-projects-roles)). The role bounds what they can do.

| Who | How | What the audit log shows |
|---|---|---|
| whoever fills the group at the identity provider | a membership there | `group.members.changed` at the next login |
| a holder of `identities:write` (`security-admin`, a token with that scope, a provisioning pipeline) | a membership in the group | `group.members.changed` |
| the same | the login of an Owner who never signed in (Q-AUTHZ-550 keeps an account in use from it) | `user.updated` with the identity added |

No event says that a project's Owners changed. A group bound to a system role is guarded against the last two (R-AUTHZ-011).

### H-3010 · A narrowed choice is bound by the project of the path

Component: the bound of a provisioning choice narrowed to projects (Q-AUTHZ-450). Subject: an operation with a project in its path
whose body names a second project. The gate checks the path's `projectKey`; of the bodies, those of `createProject` and
`moveRepository` are checked. Read from the request schemas on 2026-12-10, not from every handler: the other operations with a
project in their path that declare `x-quader-ci: provisioning` and carry a `project` member take it read-only (a policy's answers 422
when it differs from the route), and a limit assignment's `projectId` and `projectPath` name a CI system's project, not Quader's. The
operations that take `project` as a query filter name no project in their path and are refused to a narrowed choice. Dormant; what
makes it real: an operation added later that takes a second project in its body and is declared for provisioning.
