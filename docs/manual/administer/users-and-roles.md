# Users, groups and system roles

Create and disable users, collect them in groups, run service accounts, mark partners as external, and decide who administers Quader.

![A user's page in the admin area: name and e-mail from the identity provider, External user, its ID and origin, then its sections](../shots/admin-user.light.webp)

People arrive by themselves at their first sign-in through your provider, and its groups can fill Quader's
([Sign-in and identities](sign-in-and-identity.md)). What a group may do in a project is set [there](projects.md).

## Users, groups and service accounts

**Who:** `identities:write` changes; granting or deleting a group needs a recent sign-in; `identities:read` reads
**Where:** **Admin area › Identity**

| Screen | What you do |
|---|---|
| **Users** | Search finds username and email. An unverified address shows **Not verified**. **New user** pre-provisions an account with a pending link; a user's page corrects name and e-mail, has **Add to group** and **End all sessions** (and command-line logins awaiting a token), and under **Advanced** disables (**Also revoke all tokens of this user**), unlocks or deletes |
| **Groups** | **New group**, **Add a member**. A group with **Every user joins this group automatically** holds no role and joins no project |
| **Service accounts** | Accounts of no project, `sa:<name>`, with their technical tokens ([Tokens](tokens.md#tokens-of-users-and-service-accounts)); project accounts are their Owners' ([Projects](projects.md#policies-and-service-accounts-of-a-project)) |

- Another login for someone who already signs in (a link, or a pending link's address or subject) needs `roles:write`; **User changed**
  in the audit log names it.
- Nobody disables or deletes themself.
- The provider no longer fills a group that a restore marks **detached** until **Attach to group synchronization again**.
- While nobody can sign in, [`quader admin`](../operate/diagnose.md#recovery-commands) ends sessions, disables a user or creates a service
  account through the database.

## Internal and external users

The visibility level **Internal** admits every signed-in person and token, but external users and theirs. An external user reads its
memberships, what a policy grants and what is **Public**, never the uploader.

- **External user** on a user's page makes one user external.
- **Members are external** on a group's page makes its members external. Tick it on the group your provider's partners join: they start
  external.

![A group's page with Members are external ticked](../shots/admin-group-external.light.webp)

For a role holder, both need `roles:write`. An external user created after the backup you restored returns disabled: enable it.

## System roles

**Who:** `roles:write` binds and changes a role holder; `roles:read` reads
**Where:** **Admin area › Access › System roles**, **Bind to** and **Unbind**

A system role decides who administers Quader; what somebody reads and publishes comes from [project roles and
policies](permissions.md). The roles are fixed, and are bound to users, groups and service accounts of no project. A token exercises them
only with the administrator scope or listed capabilities.

| Role | Holds |
|---|---|
| `admin` | Every capability, also `content:bypass` (every repository action) and `projects:write` |
| `security-admin` | Changes identities, policies, CI issuers and mappings, endpoints, security settings; reads and revokes tokens; reads roles, configuration, projects, settings, audit log, download limits, usage; triage of the findings it may read |
| `auditor` | Reads everything not secret, also every repository's metadata (`content:metadata-read`), the audit log, limits and usage; triage; downloads and changes nothing: a tag's manifest it reads is no download |
| `repository-admin` | Every repository's configuration of every project, also move; projects and endpoints: read |
| `webhook-admin` | Reserved |

Triage (`vulnerabilities:triage`) sets or lifts download blocks. Without an administrator,
[the local administrator](sign-in-and-identity.md#the-local-administrator) is the way back.

## Administrators from the Helm values

`config.authz.role_bindings` declares which Quader group, user or service account holds a system role; `quader migrate` applies the
list at every install and upgrade.

```yaml
config:
  authz:
    role_bindings:
      # example; or security-admin, auditor, repository-admin, webhook-admin
      - role: admin
        # example: the Quader group a sync rule produces;
        # or user: or service_account:, exactly one
        group: platform-admins
```

- A missing group is created empty; a missing user or service account fails the Job.
- Declare a user after that person signed in; it keeps the name when the provider renames it (reason `declared`).
- **System roles** shows these bindings as **Helm configuration**, without **Unbind**; a removed entry is unbound at the next upgrade.
- Whoever changes the group at the provider decides who administers Quader.
