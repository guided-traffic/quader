# SCIM provisioning

Let Entra ID or Okta create, disable and delete Quader's users and fill their groups, so a leaver loses access within seconds.

```mermaid
flowchart LR
  accTitle: How SCIM reaches Quader
  accDescr: The identity provider's provisioning job calls Quader's SCIM endpoint with the connector's token. Quader creates, changes, disables or deletes the user and changes the SCIM groups; a disable ends the user's sessions and tokens on every replica within seconds. The person signs in through the login provider, whose first sign-in completes the user's pending link.
  I["Identity provider"] -->|"SCIM, connector token"| Q["Quader: users, SCIM groups"]
  Q -->|"disable: sessions and tokens end"| R["Every replica, within seconds"]
  P["Person"] -->|"signs in"| L["Login provider"] --> Q
```

**Who:** the operator, in the Helm values; an administrator, under **Admin area › Settings › Authentication**; the identity provider's
administrator.

## Switch it on

```yaml
config:
  auth:
    scim:
      enabled: true                 # default false
      login_provider: corp          # example: the provider people sign in with
      link_by: username             # default; or external_id_claim
      external_id_claim: oid        # example: with external_id_claim only
scim:
  token:
    existingSecret: quader-scim-token   # example; empty: issue the token on the settings page
```

Roll out. The migration creates the service account `scim`, the SCIM connector. With `existingSecret`, put a token into the Secret
first: `quader admin scim token generate` prints one, and the migration stores its hash.

The connector's token manages users and groups. Elsewhere it reads only public content, and no group, role or permission policy accepts
the account `scim`. If you already have an account `scim` with grants or tokens, the migration stops and names what to remove.

| Link rule | The first sign-in completes the SCIM user's link when | Use it with |
|---|---|---|
| `username` | the mapped username equals `userName` | Dex and other brokers without a directory ID; refused behind a public issuer |
| `external_id_claim` | the claim (Entra ID's `oid`) equals `externalId` | Entra ID or Okta as login provider |

## Give SCIM an endpoint of its own

A provider in the cloud calls from outside. An endpoint with the surface `scim` shows it the user sync and nothing else of Quader:

```yaml
endpoints:
  scim:                                 # example: the endpoint name
    port: 8445                          # example
    baseUrl: https://scim.example.com   # example
    surface: [scim]                     # the user sync alone; every other path answers 404
    auth:
      boundTokensOnly: false            # required: the connector's token is bound to no endpoint
    ingress:
      enabled: true
```

The settings page then shows this endpoint's base URL. [Endpoints](../operate/endpoints.md) describes certificates and network rules. A
provider inside your network can use the default endpoint; skip this step.

## Connect the identity provider

Open **Admin area › Settings › Authentication** and the section **SCIM provisioning**.

![The section SCIM provisioning with the base URL and its Copy, and the issued token with Issue new token](../shots/scim-settings.light.webp)

1. Copy the **Base URL**, such as `https://quader.example.com/api/v1/scim/v2`.
2. Without `existingSecret`, select **Issue token** and copy the value: it is shown once. A token of the Secret reads **Token of the
   Helm configuration**.
3. In the identity provider, create an enterprise application with SCIM provisioning: the base URL is its tenant URL, the token its
   secret token.
4. Map the provider's user name to `userName`. A group's `displayName` must be a valid Quader group name: lower case, digits, `.`,
   `_`, `-`.

**Last request** shows when the provider last called, "Never" until it does. **Provisioned** counts the users and groups of origin
SCIM; each number opens its list filtered by that origin.

**Issue new token** replaces the token at once: provisioning fails until the provider has the new value. For a token of the Secret,
put a new value into the Secret and roll out.

## What the identity provider decides

| Change | In Quader |
|---|---|
| Assign a person | A user with origin `scim`; an existing user of the same name is taken over |
| Remove the assignment or deactivate | The user is disabled: its sessions and tokens end on every replica within seconds |
| Rename | The user keeps its ID, so its permissions stay |
| Assign a group | A group with origin `scim` and its members |

- The identity provider reaches every user, administrators included, but never the local administrator.
- A group you bind to a role in Quader is then filled by the provider: whoever is in it there holds the role.
- Groups you created in Quader stay yours; a SCIM group of the same name is refused.

## A SCIM user's page

The page says that SCIM manages the user. Its display name and email are read-only: the provider sets them. You can still:

- disable and delete the user, and enable it again after your own disable;
- mark it external and add it to a group you created.

A user the provider disabled is enabled by the provider: the section **Advanced** says so instead of offering **Enable**.

## Keep the token safe

The token changes users and groups and nothing else. Whoever holds it can put an account into a group you bound to a role. Keep it in
the Secret and the provider only; if it leaks, revoke it by its value under **Tokens**, then issue a new one or put a new value into the
Secret and roll out.
