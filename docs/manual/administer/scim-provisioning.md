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

**Who:** the operator, in the Helm values, and the identity provider's administrator.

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

1. Put a token into the Secret: `quader admin scim token generate` prints one. Or leave `existingSecret` empty and issue one under
   **Admin area › Settings › Authentication**, shown once.
2. Roll out. The migration creates the service account `scim`, the SCIM connector, and stores the token's hash.
3. In the identity provider, create an enterprise application with SCIM provisioning: the tenant URL is
   `https://quader.example.com/api/v1/scim/v2`, the secret token is the value from step 1.
4. Map the provider's user name to `userName`. A group's `displayName` must be a valid Quader group name: lower case, digits, `.`,
   `_`, `-`.

| Link rule | The first sign-in completes the SCIM user's link when | Use it with |
|---|---|---|
| `username` | the mapped username equals `userName` | Dex and other brokers without a directory ID |
| `external_id_claim` | the claim (Entra ID's `oid`) equals `externalId` | Entra ID or Okta as login provider |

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

An administrator can still disable and delete a SCIM user. Its name, e-mail address, display name and **Enable** belong to the identity
provider and answer **Managed by SCIM**.

## Keep the token safe

The token changes users and groups and nothing else. Whoever holds it can put an account into a group you bound to a role. Keep it in
the Secret and the provider only; if it leaks, revoke it by its value under **Tokens**, put a new value into the Secret and roll out.
