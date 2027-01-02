# Sign-in and identities

Connect an OpenID Connect provider, map its claims to users and groups, keep a local administrator, and manage identities.

![A user's page in the admin area: name and e-mail from the identity provider, External user, its ID and origin, then its sections](../shots/admin-user.light.webp)

## Where the settings live

People sign in through a provider (Keycloak, Dex, GitLab); machines use service-account tokens.

| What | Where | Applies |
|---|---|---|
| Providers, claims, group synchronization | `auth.oidc` | When a replica starts; a client secret file when it changes |
| Sessions, sign-in page, local administrator | `auth.sessions`, `auth.login_page`, `auth.break_glass` | When a replica starts |
| Default and restricted visibility levels | **Admin area › Settings › General** | For levels set later |
| Token lifetimes | **Admin area › Settings › Authentication** | Within seconds, on every replica |
| Users, groups, service accounts | **Admin area › Identity** | Likewise |

Every key and default: [`auth`](../reference/configuration.md#auth).

## Connect an OpenID Connect provider

**Who:** the operator, in the configuration

1. Set `server.base_url` to the address people use.
2. At the provider, create a confidential client for the authorization code flow with the redirect URI
   `https://quader.example.com/auth/oidc/<provider-id>/callback` and, for sign-out, `https://quader.example.com/ui/logged-out`.
3. Make the ID token or the userinfo answer carry the username claim and, for group synchronization, a groups claim.
4. Require a second factor for this client at the provider: Quader checks none.
5. Configure the provider, then check **Admin area › Settings › Authentication**: each provider shows **discovery document loaded**.

```yaml
auth:
  login_page:
    # default: straight to the provider when it is the only one;
    # /ui/login?auto_sign_in=false shows the page anyway
    auto_redirect: true
  oidc:
    providers:                 # the code flow with PKCE, state and nonce
      corp:                    # example: the ID, ^[a-z0-9][a-z0-9-]{0,31}$
        display_name: Corporate SSO # example; required: the button's text
        issuer: https://login.example.com/realms/acme  # example; required
        client_id: quader           # example; required
        # example; re-read when it changes (or client_secret_env)
        client_secret_file: /var/run/secrets/quader/oidc-corp/client-secret
        # default; or client_secret_post, none
        client_auth_method: client_secret_basic
        # default; add the scope that releases the groups claim
        # (Dex: groups)
        scopes: [openid, profile, email]
        order: 0                    # default: the position of the button
        extra_auth_params: {}       # default
        # default; none and HS* are always refused
        allowed_signing_algs: [RS256, PS256, ES256]
        trusted_audiences: []       # default: audiences besides client_id
        clock_skew: 60s             # default; 0s to 5m
        max_id_token_age: 10m       # default; 1m to 24h
        use_user_info: true         # default
        discovery_refresh: 24h      # default
        # default: end the provider session too, where the provider offers
        # it (Dex: with DEX_SESSIONS_ENABLED and the client's
        # postLogoutRedirectURIs); else Sign out ends Quader's session only
        rp_initiated_logout: true
        claims:
          # default; a.b reads a nested claim. A built-in Dex account sends
          # it only with preferredUsername in its entry; without: email
          username: preferred_username
          # default; an address read from another claim is never verified
          email: email
          display_name: name        # default
          groups: groups            # default
        username_prefix: ""         # default
        sync_username: true         # default: rename when the claim changes
        jit: true                   # default: create users at first sign-in
        # default; start-up refuses true with another claims.email than email
        require_verified_email: false
        login_requires_groups: []   # default: admit only these group values
        # default; true wherever users choose their own names, also a
        # GitHub connector behind your own broker; gitlab.com and
        # accounts.google.com are always public
        public_issuer: false
```

With Helm, list the provider under `secrets.oidc` with its Kubernetes Secret: the chart mounts it and sets
`client_secret_file` ([Configuration](../operate/configuration.md)).

## Users from claims

The username claim is prefixed, lower-cased and must match `^[a-z0-9][a-z0-9._@+-]{0,127}$`. E-mail and display name are
updated at every sign-in. A first sign-in resolves in order:

1. The identity (issuer and subject) is linked: that user.
2. A pending link of this username and provider completes.
3. Another user holds the username: `username_taken`, or `pending_link_unverified`.
4. `jit` on: a new user, joining the auto-join groups.
5. Otherwise `not_provisioned`.

At a `public_issuer` a pending link needs the verified address, spelled as the provider sends it (only with
`claims.email: email`), or its subject: **New user**, **More options**; for an existing user `PATCH /api/v1/users/{username}`.
Start-up refuses `jit` without `login_requires_groups`, a `match_regex` without a namespace such as `acme/`, and
`auth.scim.link_by: username`.

A user without a sign-in for `auth.users.dormancy_period` (90 days) gets an audit warning (`user.dormancy_warning`), then the nightly
task `user-dormancy` disables it; its tokens answer `401 principal_disabled` until it signs in through the provider.

## Group synchronization

At every sign-in, the user's memberships from a provider become exactly the groups its rules produce. A rule has `match` (exact) or
`match_regex` (the whole value; `$1` in `group`). Manual and auto-join memberships stay untouched; without rules nothing is synchronized.

```yaml
auth:
  oidc:
    providers:
      corp:
        group_sync:
          enabled: true                  # default
          # default: clear removes the provider's memberships,
          # keep leaves them, deny refuses the sign-in
          on_missing_claim: clear
          create_groups: false      # default: join only existing groups
          rules:
            - match: quader-admins       # example: a claim value
              group: platform-admins     # example: a Quader group
            - match_regex: "acme/team-(.+)"   # example
              group: "team-$1"           # example
```

| What happens | Shown as |
|---|---|
| The groups claim stops arriving | **Group claim missing at sign-in** (`user.groups.claim_missing`), once per user and reason; a warning on the user's **Groups** |
| It is back | **Group claim back at sign-in** (`user.groups.claim_returned`) |
| A rule yields no valid group name | **Invalid group name skipped at sign-in** (`user.groups.result_skipped`), without a group |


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

## Sessions

A session ends after `auth.sessions.idle_timeout` (1 hour) without a click or key, or `absolute_timeout` (12 hours),
warned five minutes ahead. Sensitive changes need a sign-in within `recent_auth_window` (1 hour); **Confirm it is
you** keeps what you entered. An end holds on all replicas within `auth.revocation_bound` (2 seconds). A provider removed from
`auth.oidc.providers` loses its sessions at once and its synchronized memberships with the upgrade.

## The local administrator

The local administrator (`admin` by default) signs in without OIDC, for setup and provider outages, and holds no
provider identity or group.

1. Put a password of 20 characters or more, or an Argon2id hash, in a Secret named in `secrets.breakGlass.existingSecret`;
   without it the account is off. A hand-written configuration sets `auth.break_glass.enabled: true` and `password_file`.
2. Sign in at `https://quader.example.com/ui/login?auto_sign_in=false`.
3. Remove the Secret once a provider administrator signs in.

Without an administrator or project Owner, sign in here and bind `admin` (**System roles**) or the Owner (**Members**).

- Five failed attempts in 15 minutes from any address lock it for 15 minutes; **Unlock** (**Authentication settings**, user page) or
  `quader admin break-glass unlock` ends that.
- Every sign-in, lock and unlock is a **warning** in the audit log (`auth.breakglass.*`); a sign-in fires
  `QuaderLocalAdministratorSignedIn`, one with a possibly copied key `QuaderSecurityKeyCounterStalled`.
- A rotation ends its sessions; a replaced password never works again. **Authentication settings** says why a replica
  refuses it.

### A security key

Register a key and a spare (**Register another key**) at `https://quader.example.com/ui/login/security-key`, the host of
`server.base_url`, then paste the entries:

```yaml
config:
  auth:
    break_glass:
      # Security keys or passkeys, public keys only. With one declared, the
      # password alone no longer signs in. Any key signs in, only at the host
      # of server.base_url and below. Declare a second key or a passkey your
      # team shares; a key taken out ends its sessions.
      security_keys:
        - name: safe-a                          # example; unique
          credential_id: Xk3vQ2bN8sWm1pLr7tYc0A # example
          public_key: MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE…  # example; public, no secret
```

## Public content and requests without a credential

Without a credential a request reads only what is **Public** in a **Public** project, with its open vulnerability findings, and never
writes; a refused one answers `401`. While something is public, the application opens without a sign-in and offers **Continue without
signing in**. With `endpoints.default.auth.anonymous: false` only [the sign-in](../operate/endpoints.md#accepted-credentials) answers.

## Internal and external users

**Internal** admits every signed-in person and token, but external users and theirs. An external user reads its
memberships, what a policy grants and what is **Public**, never the uploader. **External user** makes a user external, or a group with
**Members are external**. Tick it on the provider's partners group: they start external. For a role holder, both need `roles:write`.
One younger than a restored backup returns disabled: enable it.

![A group's page with Members are external ticked](../shots/admin-group-external.light.webp)

## Users, groups and service accounts

**Who:** `identities:write` changes; granting or deleting a group needs a recent sign-in; `identities:read` reads

| Screen | What you do |
|---|---|
| **Users** | Search finds username and email. An unverified address shows **Not verified**. **New user** pre-provisions an account with a pending link; a user's page corrects name and e-mail, has **Add to group** and **End all sessions** (and command-line logins awaiting a token), and under **Advanced** disables (**Also revoke all tokens of this user**), unlocks or deletes |
| **Groups** | **New group**, **Add a member**. A group with **Every user joins this group automatically** holds no role and joins no project |
| **Service accounts** | Accounts of no project, `sa:<name>`, with their technical tokens ([Tokens](tokens.md#tokens-of-users-and-service-accounts)); project accounts are their Owners' ([Projects](projects.md#policies-and-service-accounts-of-a-project)) |

Another login for someone who already signs in (a link, or a pending link's address or subject) needs `roles:write`; **User
changed** names it. Nobody disables or deletes themself. The provider no longer fills a
group a restore marks **detached** until **Attach to group synchronization again**.

`quader admin` recovers through the database: `break-glass unlock`, `sessions end`, `service-account create`, `user disable`.

Sign-ins are recorded (`auth.login.succeeded`, `auth.login.failed`); **Sign-in failed** shows the reason:

| Reason | Cause |
|---|---|
| `flow_expired`, `browser_mismatch`, `provider_mismatch`, `issuer_mismatch` | The sign-in took over 10 minutes, or its callback is another browser's |
| `id_token_invalid`, `id_token_expired`, `nonce_mismatch`, `userinfo_mismatch` | Check `allowed_signing_algs`, `clock_skew`, clocks, repeated claims |
| `username_invalid`, `username_taken`, `not_provisioned` | A missing or reserved username, another user's name, or `jit` off without a pre-provisioned user |
| `pending_link_unverified` | [Users from claims](#users-from-claims) |
| `local_administrator` | The identity is linked to the local administrator: check the database |
| `email_unverified`, `not_in_allowed_group`, `groups_claim_missing` | `require_verified_email`, `login_requires_groups`, `on_missing_claim: deny` |
| `token_exchange_failed` | Check the client secret; the log has the provider's answer (`invalid_client`) |
| `idp_error`, `userinfo_failed`, `provider_unavailable` | The provider's error or silence |
