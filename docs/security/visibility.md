# Visibility levels: who reads what

Status: specified in [authorization.md](../spec/authorization.md) R-AUTHZ-003, R-AUTHZ-030 and R-AUTHZ-033 to R-AUTHZ-038 and
[identity-and-authentication.md](../spec/identity-and-authentication.md) R-AUTH-037 and R-AUTH-044 (task T-18), and built.
Built: the schema with the rules of the container in the database ([00073_visibility.sql](../../internal/meta/postgres/migrations/00073_visibility.sql),
[00074_external_users.sql](../../internal/meta/postgres/migrations/00074_external_users.sql),
[00075_principal_builtins.sql](../../internal/meta/postgres/migrations/00075_principal_builtins.sql)), the contracts
([visibility.go](../../internal/authz/visibility.go): `Level`, `Part`, `Subject.Internal`), the levels in the grant index, and the removal of
the anonymous switch, the principal `authenticated` and `requireAuthentication`. The decision point reads the levels (`leveledBy` in [decide.go](../../internal/authz/decide.go), the shapes in
[visible.go](../../internal/authz/visible.go)). The restricted levels of R-AUTHZ-037 (owner requirement W-11) are built: the column of
[00077_visibility_restricted.sql](../../internal/meta/postgres/migrations/00077_visibility_restricted.sql), the rules in
[internal/visibility](../../internal/visibility/visibility.go) and the writes of [projects](../../internal/project/visibility.go) and
[repositories](../../internal/repository/visibility.go).

This page answers one question: besides the members of a project and the principals a grant names, who reads a repository's
artifacts and its wiki, who decides that, and what keeps the answer from being wider than intended. The decision point, the grant
index and the denial semantics are in [permissions.md](permissions.md); projects and their roles in
[delegated-administration.md](delegated-administration.md); the internet-facing door in [bastion.md](bastion.md); further endpoints
and their exposure rules in [endpoints-and-exposure.md](endpoints-and-exposure.md).

## Who reads what

A level is `private`, `internal` or `public`. A project has one; a repository has one for its artifacts and one for its wiki
(R-AUTHZ-033). A level only adds `read`; grants, project roles and capabilities add what they add, and nothing takes away what
another source gives (R-AUTHZ-035).

The owner's rule (2026-11-20, [Q-AUTHZ-268](../spec/authorization.md#q-authz-268--every-authenticated-subject-is-internal-except-a-user-flagged-external-that-users-tokens-and-the-token-of-a-public-ci)):
`internal` admits every authenticated caller, technical ones included, except an external user and that user's tokens, and except
the token of a public CI issuer (owner, 2026-12-10, Q-AUTHZ-268). A user is external if its own flag is set or it is a member of a
group that marks its members external (owner, 2026-11-29, R-AUTH-044).

| Caller | `private` | `internal` | `public` |
|---|---|---|---|
| No credential (the anonymous subject), on an endpoint whose `auth.anonymous` is `true` | — | — | reads |
| No credential, on an endpoint whose `auth.anonymous` is `false` | — | — | — (401; only [the sign-in](login-and-sessions.md#what-answers-without-a-credential-on-a-closed-installation) answers, and it reads no content) |
| User through a UI session or a personal token, not external | — | reads, within the token's scope | reads |
| External user (R-AUTH-044), through its session and every one of its tokens | — | — | reads |
| Technical token of a service account of the instance, of a project or of a repository | — | reads, within the token's scope | reads |
| CI token of a private issuer (`public_issuer: false`, the organization's own CI) | — | reads, within the token's scope | reads |
| CI token of a public issuer (gitlab.com, github.com) | — | — | reads |
| Any of these through a Bastion ([Q-BAS-148](../spec/bastion.md#q-bas-148--a-request-through-a-bastion-is-decided-as-any-other)) | as at the main door | as at the main door | as at the main door |
| Bastion registration | — | — | reads (no route admits it; [Q-AUTHZ-320](../spec/authorization.md#q-authz-320--a-bastion-registration-is-not-internal-a-bastion-reads-for-the-caller-it-forwards-for)) |

"—" means: only what a grant, a project role or a capability gives. Every row is bounded by the exposure of the endpoint the
request arrived on, which binds a read by a level as it binds a read by a grant (R-EP-013). A `public` read is not narrowed by the
token scope or by the caps of a CI token, because it needs no credential at all; an invalid credential is still refused with 401 and
never read as anonymous (R-AUTH-001).

What `public` gives the anonymous subject includes, since the owner's decision of 2026-11-26, the grades and the open findings of the
versions it reads, and the advisories of those findings; not the triage, not a dismissed or resolved finding, not the installation's
reasons ([vulnerability-scanning.md](vulnerability-scanning.md#what-an-anonymous-caller-reads)).

A level gives the artifacts, not the repository's configuration. The address a remote fetched a file from is part of the configuration: a
reader who neither manages the remote nor reads its configuration is told it only where the remote's upstream was a well-known public
registry when the file was fetched and the remote asked without a credential of its own, and so is every reader of a copy in a local repository
([Q-CUR-344](../spec/remote-curation.md#q-cur-344--the-address-a-file-was-fetched-from-follows-the-configurations-consumer-view),
[remote-curation.md](remote-curation.md)). That the file was fetched, and when, every reader is told. The trust anchors a repository's
signature gate accepts are configuration too: every reader is told that the gate is on and what it decides of an artifact, the accepted
anchors only who manages the repository or reads its configuration ([Q-SIG-2080](../spec/signatures.md#q-sig-2080--the-accepted-anchors-are-told-to-who-reads-the-repositorys-configuration-and-an-anchors-count-to-who-reads-the-installations-settings)).

Nor does a level tell who uses a file. Every reader is told how often it was downloaded and when last; by whom, only a holder of `manage` on
the file or of `identities:read` ([Q-STOR-874](../spec/storage.md#q-stor-874--who-downloaded-a-file-last-is-told-to-who-manages-the-file)).

A project that is seen names its people by who asks ([Q-AUTHZ-470](../spec/authorization.md#q-authz-470--a-project-names-its-people-to-an-internal-caller-and-to-its-members)):
their sign-in names are what password guessing and phishing start from.

| Who sees the project | Its Owners, creator and last editor | The pipeline that manages it |
|---|---|---|
| No credential, an external user, a public CI's token, an internal caller through a Bastion; none of them a member | withheld (`null`) | withheld |
| An internal caller at the main installation's own door, no member | named | withheld |
| A member, a holder of `projects:read` | named | named |

Who acted on something every reader sees is told by the same boundary, for the same reason. The state and the time stay for everyone:

| What is seen | Withheld (`null`) unless the caller is internal and at the main installation's own door | Decided in |
|---|---|---|
| A repository's signing key | who created, promoted and retired it | [Q-API-652](../spec/api-and-ui.md#q-api-652--a-signing-key-names-who-created-promoted-and-retired-it-to-an-internal-caller) |
| The terms of a remote's provider, for a reader of the configuration | who confirmed them | [Q-REPO-121420](../spec/repositories-and-proxy.md#q-repo-121420--the-latest-confirmation-of-a-providers-terms-is-kept-with-the-remote) |
| A released file, a release of the malware scan or of a signature gate | who released it; the written reason | [Q-MAL-179](../spec/malware-scanning.md#q-mal-179--who-released-a-file-and-why-is-told-to-an-internal-caller-only) |
| The triage of a vulnerability finding, at the finding and in its history, for a member of the project and a holder of `vulnerabilities:triage` too | who triaged, and the comment; the history says that an account changed the status | [Q-VULN-15330](../spec/vulnerability-scanning.md#q-vuln-15330--who-triaged-a-finding-and-what-they-wrote-is-told-to-an-internal-caller-only) |
| A blocked signer, at a signature, a finding and in the list of blocks | the administrator's reason; in the list who blocked it | [Q-SIG-138360](../spec/signatures.md#q-sig-138360--why-a-signer-is-blocked-is-told-to-an-internal-caller-only) |
| A trust anchor that is no project's, the signature settings, a signing identity | the anchor's note and who created it; who changed the settings last; who made the identity | [Q-SIG-139600](../spec/signatures.md#q-sig-139600--the-words-and-names-in-the-signature-settings-are-told-to-an-internal-caller-only) |
| A setting of the installation: the maintenance mode, the malware scan, the download links, the offline switch, the log levels' override, an exposure rule, a project a Bastion may distribute, an acknowledged storage finding, an instance-wide cleanup rule and a version kept against it, a support bundle, the limits | who created it and who changed it last; who lifted a block; the note of a limit and of the finding; of a project's own limits the project's Owner is told too | [Q-API-15270](../spec/api-and-ui.md#q-api-15270--who-keeps-a-setting-of-the-installation-is-told-to-an-internal-caller-only) |
| A job | who started it, as an ID; the one who started the job reads its own | [Q-API-15270](../spec/api-and-ui.md#q-api-15270--who-keeps-a-setting-of-the-installation-is-told-to-an-internal-caller-only) |
| An owner of a package name | who added it; the effective read and the permission explanation keep it, for `manage` and `policies:read` | [Q-AUTHZ-1142](../spec/authorization.md#q-authz-1142--who-added-an-owner-is-named-to-an-internal-caller) |
| An uploaded file, its signatures and Quader's receipt in the answers, an earlier build of a Maven snapshot, an earlier image of an OCI tag, an Ansible import task | who uploaded it; a CI job's project, branch, commit, workflow and login | [Q-SIG-2240](../spec/signatures.md#q-sig-2240--who-is-shown-who-uploaded-a-file) |
| A version of a local npm repository: its package document, directly and through a virtual repository, the search, the version's page and the lookup | who published it; the lookup answers `null`, everywhere else the member is left out | [Q-NPM-1830](../spec/formats/npm.md#q-npm-1830--who-published-a-local-version-is-shown-only-to-people-of-the-company) |
| A file's malware check | the scanner's replica | [Q-MAL-131](../spec/malware-scanning.md#q-mal-131--the-replica-is-named-to-an-internal-caller-only) |

Who did something to a repository's own content is told to those who may do the same there, because they work on it together
([Q-API-15270](../spec/api-and-ui.md#q-api-15270--who-keeps-a-setting-of-the-installation-is-told-to-an-internal-caller-only)). Each
answer asks that right as a whole, so nobody reads the row without its name:

| What is seen | To whom, with who did it |
|---|---|
| A deletion or a file in the trash can | `deploy` or `manage` on its path |
| A link to a file: who created it, who revoked it | `deploy` on the file |
| An Ansible tombstone: who deleted the version | `manage` on the repository |

A list's cursor names nothing of a row the caller is not shown, and a client cannot write one
([api-edge.md](api-edge.md#the-cursors-of-the-lists)).

No role changes it: an external auditor or manager reads null for its own act too, and the audit log keeps the name.

Two things still name an account to every reader. What a publisher signed: the identity in a signature's certificate can hold a pipeline's
path. And a Hugging Face model or dataset created without an organization: its name is `<account>/<name>`; create it under an organization to
keep the account out.

While nothing is `public`, a caller without a credential is answered `401` for every project key, stored or not, before the project
is read ([Q-AUTHZ-469](../spec/authorization.md#q-authz-469--no-project-key-is-told-to-a-caller-without-a-credential-while-nothing-is-public)).

## What a leaked credential reads

Per credential, what its holder reads besides what its grants and project roles give, and through which doors. A level never gives a
write: a write is always a grant's, a role's or a capability's (R-AUTHZ-033 rule 6).

| Credential | Reads by a level | Doors | Ends |
|---|---|---|---|
| Personal access token of a user not external | every `internal` and `public` artifact, and every wiki whose level is `internal` or `public`, within the token's scope | the default endpoint; every further endpoint whose `auth.token_types` admit personal tokens and whose binding the token meets; every Bastion | revocation, within `auth.revocation_bound` at the main installation and the feed's poll interval at a Bastion (R-BAS-026); the user becoming external, within the same bounds |
| Technical token of a service account (instance, project or repository) | the same as a personal token | the same, for the token type `sat` | revocation, the token's expiry, disabling the account; the user who issued it becoming external, within `auth.revocation_bound` |
| CI token of a private issuer | the same, within the token's stored scope | the same, for the token type `cit` | its lifetime (R-CI-016), revocation; for the contribution of a mapping, the user who last wrote it becoming external, within `auth.revocation_bound`; the issuer switched public (Q-CI-112) |
| CI token of a public issuer | `public` only | the same | its lifetime, revocation |
| Token of an external user | `public` only | every door that accepts it | — |
| Bastion token | nothing: it is refused by type on every route but the Bastion interface | the interface | revocation, expiry |
| Session cookie of a user not external | as a personal token, without a scope | every endpoint that accepts the session cookie; never through a Bastion, which forwards no cookie (R-BAS-003) | sign-out, session end |

Every row is bounded by the exposure rules of the endpoint the request arrives on (R-EP-013). H-884 and H-1052 below say what makes
a row real.

**An external user issues nothing that reads as internal**
([Q-AUTHZ-428](../spec/authorization.md#q-authz-428--an-external-caller-issues-no-credential-that-reads-as-internal)). A technical token
and a private CI's token read every `internal` repository while their issuer is internal, so without this an external Owner would read through
its account what it does not read itself. `refuseExternalIssuer` ([external_issue.go](../../internal/api/v1/external_issue.go)) answers an
external user, through its session or any of its tokens, before anything is looked up:

| Act of an external user (an Owner's, a delegate's, an administrator's) | Answer |
|---|---|
| A technical token, a new secret of one, the rotation of a service account's token | `403 external_cannot_issue` |
| A create or a replace of a CI mapping, in a project's, a delegation's or the system tier, and the every-job mapping | `403 external_cannot_issue` |
| A service account, its actions, a policy that grants it, every read, test, delete and revocation | as for an internal user |

A partner who owns a project asks an Owner or an administrator who is not external to issue.

**What was issued before the mark reads as its issuer**
([Q-AUTHZ-430](../spec/authorization.md#q-authz-430--a-credential-reads-as-external-while-the-user-who-issued-it-is),
[Q-AUTHZ-431](../spec/authorization.md#q-authz-431--the-issuer-of-a-credential-is-the-user-at-the-root-of-its-chain)). A technical
token records the user who issued its secret (`api_token.issuer_id`), a rotation or a derivation the issuer of the token it came from,
and a CI mapping the user who last created or replaced it (`ci_mappings.written_by`), frozen into each CI token's contribution at the
exchange. The authentication stage asks the principal cache for that user's status with every request, as it asks for the owner's
([issuer.go](../../internal/auth/issuer.go), `writerInternal` of [visibility.go](../../internal/authz/visibility.go)):

| The issuer | Technical token | CI token, the mapping's contribution |
|---|---|---|
| Internal, or none recorded (a configuration, a command) | internal | counts for `internal` |
| External now: its own flag, a marked group, a membership, a group synchronization | external, within `auth.revocation_bound` | counts for nothing by a level |
| Marked internal again | internal again | counts again |
| Deleted while external (`issuer_was_external`, `writer_was_external`, set by the deletion's trigger) | external for good | counts for nothing |
| Deleted while internal | internal | counts; a CI token exchanged before the deletion reads as external until it ends, the next exchange reads the mapping again |

Enabling a disabled account changes no issuer: an external Owner who enables its account revives tokens that read as their issuers
do, so what it issued stays external. A credential never reads wider than before: the issuer can only take `internal` away.

## Who decides

| Decision | Who | Bound |
|---|---|---|
| Whether requests without a credential are admitted at all | The operator: an endpoint's `auth.anonymous` in the configuration file | The default endpoint's value is the ceiling of `public`: while it is `false` no level can be set to `public` (409 `public_not_allowed`, Q-AUTH-232), and a create that names no level stores at most `internal`, whatever the default (Q-AUTHZ-540) |
| The level of a project | An administrator (`projects:write`), with recent authentication | At most `public`, subject to the line above; a restricted level only with `security-settings:write` |
| The levels of a repository | Its project's Owner or `repositories:write-config`, with recent authentication to raise | Artifacts at most the project's level, wiki at most the artifacts' (422; the database refuses the state with `AI008` and a check constraint); a restricted level only with `security-settings:write` (403) |
| The installation's default and its restricted levels | `security-settings:write`, with recent authentication | Decide only later writes; the default is never restricted (a check constraint); a default `public` counts as `internal` while `public` is unavailable |
| Whether a user is external | `identities:write`, with recent authentication: the user's own flag, and the switch `membersExternal` of any group or the deletion of a group that has it on; `roles:write` as well where a user concerned holds a system role, by the flag or through a group (Q-AUTHZ-1180) | Who is a member of a marked group is the membership's source, the identity provider's group claim included; no claim or SCIM attribute sets the flag. There is no window between a partner's first sign-in and an administrator's flag (R-AUTH-044) where the identity provider carries the partners in a group, since the sign-in writes the membership in the transaction that creates the user, before its first request |

No policy entry, role binding, project membership or owner record can name `anonymous` or `authenticated` (422
`principal_not_allowed`, refused by the database with `AI009`, Q-AUTHZ-279), so no grant can open what the levels keep closed.

**The built-in project `upstream`** ([authorization.md](../spec/authorization.md) R-AUTHZ-041, built) is stored `public` and fixed (migration 00086, AI010), so that an administrator may give a
well-known repository any level; the stored level admits nobody to the project, which is listed only for a holder of `projects:read`
and for whoever reads one of its repositories that is switched on (`projectSight` in
[projects_api.go](../../internal/api/v1/projects_api.go), Q-AUTHZ-305), first in every list of projects (Q-UI-837), and is not one of the `publicObjects`. The levels of its repositories are an administrator's
(`repositories:write-config`, `security-settings:write` for a restricted one), never an Owner's: it has none.

**Switching a registry on opens it to everyone signed in who is not external.** A preset repository is created switched off and
`internal` (the owner's Q-REPO-388; `wellknown.PresetLevel`), so the one switch of `setUpstreamRepositoryState`, held by
`repositories:write-config`, makes it readable by every signed-in subject that is not an external user, service accounts and the
pipelines of the organization's own CI included, directly and through every virtual repository that lists it: the technical tokens and
private CI tokens of every project read it ([H-1052](#h-1052--a-technical-token-or-a-private-cis-token-reads-every-internal-repository-not-only-what-it-was-made-for)).
An administrator who wants fewer readers lowers the level before switching on. An installation that restricts `internal` to its
security administrators (R-AUTHZ-037) gets its registries `private` instead (Q-REPO-393, `levelChoice.productLevel` in
[visibility.go](../../internal/repository/visibility.go)), so the switch of a repository-admin never opens a level they may not
choose. While a registry is off it serves nothing, no caller of the main area lists or is suggested it or reads its cached packages
there, an administrator neither (the owner's [Q-UI-2396](../spec/api-and-ui.md#q-ui-2396--a-registry-that-is-off-is-not-shown-in-the-main-area),
`listedInMainArea` in [upstream_repositories_api.go](../../internal/api/v1/upstream_repositories_api.go)), and a caller without
`projects:read` does not see the project because of it (Q-AUTHZ-305).

**Switch all on** sets `internal`, never `public`; choosing `public` asks first with the sentence the owner asked for, because a public well-known repository
lets anyone on the internet pull through the installation ([H-881](#h-881--anyone-can-make-a-public-remote-repository-fetch-from-its-upstream)
applies to it as to every public remote). Through a team's virtual repository a well-known repository is read by its own level, never
by the team's grants ([permissions.md](permissions.md#a-well-known-member-read-through-a-teams-virtual-repository)): at `internal` by every
caller of the table above that reads `internal`, the technical tokens and private CI tokens of every project included
([H-1052](#h-1052--a-technical-token-or-a-private-cis-token-reads-every-internal-repository-not-only-what-it-was-made-for) applies to it), and not
by an external user ([authorization.md](../spec/authorization.md) R-AUTHZ-030, Q-AUTHZ-302).

**What a signed-in caller learns about the well-known repositories.** Which preset repositories exist is public: `GET /api/v1/formats`
lists the presets of every format, and the keys are the same in every installation. Their state and their level are told to two kinds
of caller. An administrator with `repositories:read-config` reads the whole item, address and account without the secret included
(R-REPO-073). Whoever writes a virtual repository's member list, the holder of `repositories:write-config` and the Owner of any
project, reads the state and the level of a format's presets through `GET /api/v1/formats/{format}/upstream-repositories`
(`listFormatUpstreamRepositories` in [upstream_repositories_api.go](../../internal/api/v1/upstream_repositories_api.go), Q-API-364)
and nothing of the address, the account or which virtual repositories list it. That is no more than such a caller learns already:
listing `upstream/<key>` in a member list answers the warning `member_inactive` on the save and the member's `upstreamState` in the
resolution explanation, and the explanation names the member as `no-read` to a caller who cannot read it, which tells whether its
level admits them (R-REPO-072). A reader, an external user who owns no project, a service account or a CI token without an Owner's role gets
403, and an anonymous caller 401: they learn the state of a well-known repository only by reading it once it serves or through a
virtual repository that lists it. That the presets are `internal` from their create tells them nothing more: the lists and the
suggestions leave out what does not serve (Q-AUTHZ-306, Q-UI-2396), and a direct request answers `404 repository_disabled`.

## Who may open

An administrator restricts levels to administrators (R-AUTHZ-037, ADR-204): a level in `restrictedLevels` of the installation's
visibility settings is chosen only by a caller that holds `security-settings:write` for the request, within its token's scope
(Q-AUTHZ-283). Restricting `public` keeps the decision to open content to the internet with the administrators, restricting
`internal` the decision to open it to the whole organization; restricting `private` keeps content from being closed by its Owner.

| Write | A caller without `security-settings:write` |
|---|---|
| Creates a project or a repository and names a restricted level | 403 `visibility_level_restricted` |
| Creates a repository and names no level, where the level it would take is restricted | Takes the highest lower level it may choose; 403 when there is none (Q-AUTHZ-286) |
| Changes a part to a restricted level, higher or lower than the stored one | 403 |
| Names the level a project or part already has, or lowers it to a level it may choose | Allowed: an object keeps a restricted level (Q-AUTHZ-285) |
| The cascade of a lowered project, the lowering of a move, a journal replay, a restore | Not a choice; never refused (Q-AUTHZ-288) |

The check runs in the transaction of the write, on the settings read in it, after the rules that bind everyone (the container, the
anonymous door) and before the recent authentication (R-AUTHZ-038), so the answer does not depend on a cache and an Owner is not
told that an administrator could set a level nobody can. The forms read the same rules from `GET /api/v1/visibility-choices`
(R-API-076); what they show is a courtesy, the write decides. A refusal writes no audit event of its own; the change of the setting
writes `settings.visibility.changed` with both sets before and after.

A restriction closes nothing that has the level (Q-AUTHZ-285): a repository an Owner made `public` before stays `public`, and its Owner
may keep it so. An administrator finds such objects with `GET /api/v1/projects?visibility=public` and
`GET /api/v1/repositories?visibility=public`, or with the choice **Visibility** of the two lists, and lowers them; a lowered project
lowers its repositories (R-AUTHZ-033 rule 3).

A restore keeps what was tightened after the backup: the replay lowers the default level again, restricts a level again, and marks a
person external who had become so through a group ([backup-and-restore.md](backup-and-restore.md#what-a-wrong-entry-can-do-and-how-an-administrator-recovers)).

## The wiki

The wiki of a repository is the documentation Quader serves or shows apart from the files: npm's `readme` members, the NuGet README
route, the README operation of the package API (a Hugging Face model card among them) and the collection documentation of the Ansible
format (R-AUTHZ-034). It is never
more open than the artifacts, so a caller who reads the wiki reads the package. A caller who reads the artifacts and not the wiki
gets the refusal of a read on a route that serves only wiki content and documents without the wiki members; the README tab is not
shown. One coordinate part decides it, asked through four named forms that the format kit and a document test hold every format and
operation to (R-AUTHZ-034, R-API-058, R-ARCH-010 check 15).

The README is wiki content of every format that has one. npm's full document leaves `readme` and `readmeFilename` out for a caller who
may not read the wiki of the repository that supplies the version `latest` points to; the validator and the rendition key carry the
answer, and on a virtual repository the merge names the supplying member, so a cached merged document never carries a README to
a caller without it ([npm.md](npm.md)). The read for a write (`?write=true`) is the client's to ask for, so it follows the same rule,
except for a caller who may publish to the package: it sends the document back and would drop the README otherwise.

A route that serves only wiki content is decided twice, since the dispatcher's check before the handler names no package and on a virtual
repository opens by the artifacts level ([Q-AUTHZ-473](../spec/authorization.md#q-authz-473--a-wiki-route-decides-the-wiki-of-the-package-it-serves-and-the-kit-serves-it-to-a-caller-without-the-wiki)):

| Route | Decided on |
|---|---|
| The NuGet README | the package in the repository that holds it; on a virtual repository at each member, and a member whose wiki the caller may not read is passed over |
| The Ansible collection documentation (`docs-blob`, R-ANS-037) | the same |

The package API drops `hasReadme`, the wiki members of the metadata and the README operation's answer for such a caller, per repository that holds the version; what a page takes from another copy of the same content
(Q-UI-2411, Q-UI-2413) is read only from a repository whose wiki the caller may read, among the rows the caller reads, its content members as
the caller may read that copy's files, and never over the described copy's held content; and the Ansible documentation operations skip a repository
whose wiki the caller may not read (R-ANS-037). The shape of a repository for a Bastion is `full` only when the wiki is read as well.

A search over wiki text answers only from wikis the caller may read. The package search's matches by name and description are an
artifacts read; a match a format makes by wiki text (a Terraform resource's name, `formats.ViewWikiFinder`) is kept only while the
caller may read that version's wiki in the repository whose row it is, and the hit names the package and nothing of the wiki (R-API-029,
Q-API-568). A format's description search (`Find`) finds no version by a text only its wiki holds: kit check 15 holds its in-memory
port, and `TestR_API_029_TheDescriptionSearchStatementsFindNoWikiText` the statements npm, NuGet and Ansible Galaxy run
([Q-API-570](../spec/api-and-ui.md#q-api-570--the-description-search-is-held-to-the-artifacts-on-the-in-memory-port-and-on-the-statement)).

## How a change reaches every replica

| Change | Path | Bound |
|---|---|---|
| A project's or a repository's level | The compiled grant index, through the change areas `authz` and `repo_config` (R-AUTHZ-028) | Typically 100 ms plus one build; at most `cluster.epoch_poll_interval` plus 1 s with or without Valkey; never above `authz.cache.max_staleness` plus one build |
| A user's external flag, a group's switch, a membership of a marked group | The principal cache of the authentication stage, which derives the status from the flag and the groups, through the change area `auth` (R-AUTH-023) | `auth.revocation_bound` |
| A Bastion's kept answers | Its revocation feed: a lowered project level and a changed repository level drop every answer (`grants`), a set flag or a joined marked group the user's (`principal`), a switch turned on every answer (`grants`) (R-BAS-015) | The feed's poll interval |

Lowering a project, a repository's level, setting the external flag and turning a group's switch on are journaled narrowings: a restore to a point before them
applies them again, and never applies a raise (R-AUTHZ-036, R-AUTH-041).

## Unlisted repositories

A generic repository with `unlisted: true` ([formats/generic.md](../spec/formats/generic.md) R-GENERIC-018) narrows what its level reads:
a caller who reads it only by `internal` or `public` fetches a file by its exact path and learns nothing else. One rule of the decision
point decides every case (`unlistedReads` beside `leveledBy`, [R-AUTHZ-035](../spec/authorization.md) rule 10); members, grants and
capabilities read as on any repository.

| What the level reader asks | At the main installation | At a Bastion |
|---|---|---|
| A file by its exact path: `GET`, `HEAD`, a range, a conditional request | the file, as today | the file; the shape is partial, so every read is asked of the main installation (an answer kept for the answer period, R-BAS-020) |
| The root, a folder with or without its slash, a missing file, as JSON or HTML | `404`, the bytes a repository that holds nothing answers; the same statements | forwarded, the same `404`; a negative entry is never replayed to a partial reader (Q-BAS-42) |
| `children`, `items`, `stats`, a file's signatures report | `404` before any lookup | the same |
| A search, a metadata read of a path or a package, the malware verdict of a blob of the repository (`/api/v1/malware/blobs/{sha256}`), a malware find's items | refused, as in a repository it may not read; the file search (`GET /api/v1/search/items`, the suggestions' kind `file`) decides its rows as a listing (`Listing: true`), so it finds none of the repository's files ([search.md](search.md#the-file-search)) | the same; a Bastion has no file search |
| A remote's download queue, bulks and syncs, the search and the levels of its upstream ([remote-curation.md](remote-curation.md)) | `404`; a row by its ID `404` | the management API is not served |
| The repository's name, description and addresses | readable, with `unlisted: true`; the files view says it lists no files | not in the public set, the pages or the sitemap |
| The repository at a Bastion it is distributed through | — | the catalogue leaves it out (R-BAS-101) |

A level reader's `404` of a path that is no file counts toward `refusedPerHour` (R-LIM-008, Q-GENERIC-17), so the block of R-LIM-025
holds a guesser; a forward is charged to the client's own subject at the main installation (R-BAS-017).

## What this does not cover

- [H-385](../spec/bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period):
  a deleted file is served by a Bastion that cached it until the entry's next check, an unlisted one included.

### H-2483 · The path of an unlisted file is its only secret

Component: unlisted repositories (R-GENERIC-018). Subject: a file whose path someone can guess. Live wherever a publisher picks a path a
person or a dictionary finds (`release.zip`, `acme/2026-12/report.pdf`, a checksum file beside a known file). What bounds a guesser: at the
main installation `refusedPerHour` and its block per address prefix for an anonymous caller (R-LIM-025); at a Bastion the misses per
address (`limits.flood.anonymous.missesPerMinute`, 1,000 a minute by default, R-BAS-035), the anonymous ceiling, and the main
installation's block, which a forward meets as the client's; 10⁶ guesses take about 17 hours from one address at the Bastion's figure and
far less from many. There is no expiry, and a file is withdrawn only by deleting or moving it. A path carries no more secrecy than its
publisher gives it; an unguessable path is a random segment the publisher chooses.

### H-2485 · The path of an unlisted file is in logs, audit events and webhook deliveries

Component: the request logs of the main installation and a Bastion, the audit events `artifact.deployed`, `artifact.deleted` and
`artifact.downloaded`, webhook deliveries of the first two, the download events a Bastion reports. Subject: the path, which is the secret
(H-2483). Live on every installation: the request log scrubber redacts tokens and listed query parameters, not paths; operators, auditors
and webhook targets read the paths, and so does whatever ships those logs. An ingress's access log was not checked and may hold the path
as well.

### H-2486 · A path outside the include patterns answers before the lookup

Component: `/files/` (R-GENERIC-007, R-GENERIC-018). Subject: the time of an answer. A path the repository's include and exclude patterns
do not admit is a `404` without the item lookup a path inside them takes, so a timing difference tells the patterns, not a file; the time
of a lookup that finds a row against one that finds none is not promised equal either
([Q-AUTHZ-152](../spec/authorization.md)). Live for an unlisted repository with patterns.

### H-880 · The wiki level does not hide documentation shipped inside an artifact

Component: the wiki part of R-AUTHZ-034. Subject: a repository whose wiki is less open than its artifacts. Live once such a
repository holds packages that carry their README inside the artifact: an npm tarball's `README.md`, the file a `.nupkg` names, the
README and the plugin sources of an Ansible collection archive, a Hugging Face commit's `README.md` (its model card, which `hf download`
fetches with the commit, [Q-HF-122](../spec/formats/huggingface.md#q-hf-122--the-model-cards-body-is-wiki-content-and-the-format-says-so)),
a Go module's zip, a Helm chart's archive and an OCI chart's content layer, and a PyPI file with its core metadata (`.metadata`), which
holds the long description as written. Kit check 15 names such a file of its fixtures (`ContentCase.WikiInArtifact`) instead of
judging it. Whoever may download the artifact reads them, whatever the wiki
level says; Quader cannot change an artifact's bytes without breaking every digest a client verifies. What makes it real: a README or
documentation that is meant to stay inside while the package is public.

### H-881 · Anyone can make a public remote repository fetch from its upstream

Component: the populate check of R-AUTHZ-008 for a read by a level (R-AUTHZ-035 rule 6). Subject: remote repositories whose artifacts
are `public` and whose `cacheFillAction` is `read`. Dormant until such a repository exists; the write that creates the state answers
with the warning `public_populates_remote`. Then every caller on the network can make Quader download arbitrary upstream packages:
storage growth, upstream rate limits, possibly upstream cost. The installation-wide fetch budget of R-REPO-040 bounds concurrency,
not volume. What closes it: `cacheFillAction: deploy` on public remote repositories.

### H-883 · Lowering a level withdraws nothing a caller already holds

Component: the levels of R-AUTHZ-033. Subject: content that was readable by a level before it was lowered. Live on every lowering:
what clients downloaded stays in their caches, lockfiles and mirrors outside Quader; a Bastion keeps serving what it holds until its
feed applies the `grants` entry (R-BAS-026). What makes it real: content that was opened by mistake and read before it was closed.

### H-884 · `internal` is a property of the caller, not of the network

Component: the internal subject of R-AUTHZ-030. Subject: personal access tokens and sessions of users who are not external. Live: a
leaked personal token of an internal user reads every `internal` repository from wherever it reaches the default endpoint, a further
endpoint that accepts personal tokens, or a Bastion, which since the owner's decision of 2026-11-20 decides it as the main
installation does (Q-BAS-148): a Bastion on the internet is a door to every `internal` repository for such a token. The token's scope
narrows it (R-AUTHZ-013); revoking the token ends it within the revocation bound and, at a Bastion, the feed's poll interval. What
makes it real: a leaked personal token and a door reachable from where it leaked.

### H-1052 · A technical token or a private CI's token reads every `internal` repository, not only what it was made for

Component: the internal subject of R-AUTHZ-030 ([Q-AUTHZ-268](../spec/authorization.md#q-authz-268--every-authenticated-subject-is-internal-except-a-user-flagged-external-that-users-tokens-and-the-token-of-a-public-ci)).
Subject: the technical tokens of service accounts of every level and the CI tokens of a private issuer (`public_issuer: false`).
Live on every installation with an `internal` repository since the owner's decision of 2026-11-20. A service account is created for
one purpose - a monitoring check, a project's partner, a repository's deployer - and its token is the credential most often stored
outside Quader (a CI variable, a partner's system); it reads every `internal` repository of every project, and through every door that
accepts its type, a Bastion included. A mapping of the organization's own CI makes every job it matches internal; its every-job
mapping ([R-CI-039](../spec/ci-federation.md#r-ci-039--every-job-of-an-issuer-reads)) makes every job of the issuer internal, which
reads every `internal` repository of every project beyond what the mapping names, a switched-on preset repository of `upstream`
included (created `internal`, Q-REPO-388). The mapping's own gap is
[H-2574](ci-federation.md#h-2574--every-job-of-a-private-issuer-reads-including-jobs-of-projects-created-later).

The token of a public CI issuer (gitlab.com, github.com) is out of this gap since the owner's change of 2026-12-10: it reads only
what is `public` and what its mappings grant, and an issuer switched public ends its tokens
([Q-CI-112](../spec/ci-federation.md#q-ci-112--the-bundle-records-whether-the-issuer-is-public-and-switching-an-issuer-public-ends-its-tokens)).

What bounds it: the token's scope (a technical token issued with a scope naming its repositories reads by `internal` only there); the
endpoint binding of a token and the exposure rules of an endpoint; a CI token's lifetime; revocation; a fork's pipeline gets no CI
token at all (R-CI-012). Through a Bastion, since W-41's B2, what the Bastion distributes
([spec/authorization.md](../spec/authorization.md) R-AUTHZ-043): a leaked token reads there only the repositories an administrator
allowed and an Owner chose for that Bastion, not every `internal` one; at the main installation's own door it still does. A CI job
cannot narrow its token to an `internal` repository that no grant of its mappings names: the exchange refuses such a scope item
(`scope_not_granted`, R-CI-007), so a job that wants a narrow token reads by an unnarrowed one or by a grant. What makes it real: a
leaked technical token or private CI token on an installation that keeps content `internal` that such a caller should not read; that
content belongs `private`, granted to the groups of the people who read it.

### H-5180 · A person who was external only through a group comes back internal when their account is younger than the restore point

Component: the replay of the external status (R-AUTH-044) and just-in-time provisioning (R-AUTH-007). Subject: a person whose account was
created after the restore point and who was external because a group marks its members, not by their own flag. Live on an installation that
restores and creates accounts at the first sign-in (`jit`). The entries of the membership and of the group's switch name principal IDs
without their logins, up to 20,000 of them, so the replay cannot make these accounts; the next sign-in creates one, and it is internal. What
bounds it: a person whose identity provider puts them into a marked group is external from that sign-in on, and one who was marked by hand
or disabled comes back disabled. What makes it real: a partner who joined a marked group by hand after the backup signs in after the
restore, before an administrator adds them to the group again.
