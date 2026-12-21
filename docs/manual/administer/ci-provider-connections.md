# CI provider connections

Let users connect their accounts at GitHub, GitLab, Bitbucket and Forgejo, so they pick a pipeline in the mapping editor instead of typing its IDs.

![Provider connections: each connection with its address, how users connect, the callback URL to register and its connected accounts](../shots/ci-provider-connections.light.webp)

## Who does what

| Task | Who |
|---|---|
| Declare a connection | The operator in the Helm values; read-only in **Admin area › Identity › CI identity › Provider connections** |
| Connect or disconnect an account | Each user in **User settings › Connected accounts** |
| See a user's connected accounts | Holders of `identities:read`, on the user's page |

## Register the app at the provider

**Provider connections** lists each connection's callback URL, `<server.base_url>/auth/connect/<name>/callback`. Register it at
the provider with read access only.

| Provider | Register there |
|---|---|
| GitHub | A GitHub App with Metadata, Contents and Actions read, and the callback URL |
| GitLab | An application with the scope `read_api` and the callback URL |
| Bitbucket | An OAuth consumer with read permissions and the callback URL |
| Forgejo, Codeberg | Nothing: users paste a token with read access; `web_url` is required |

## Declare the connection

```yaml
config:
  ci:
    providers:
      - name: github                 # example
        kind: github                 # github, gitlab, bitbucket or forgejo
        client_id: Iv23liExample     # example; empty: users paste a token
secrets:
  ciProviders:
    - name: github                   # example: the entry above
      existingSecret: quader-ci-github
      key: client-secret
```

The client secret is mounted into the `api` pods only. Every field: [`ci.providers`](../reference/configuration.md#ci). Removing an
entry disconnects its accounts.

## Which CI issuer searches where

An issuer's **More settings › Pipeline picker** (`browse_provider`) names the connection its mappings are picked with. It is always a
connection of the issuer's own CI system: a GitLab issuer searches at GitLab, never at GitHub (`browse_provider_invalid`). It
defaults to the connection on the host that runs the CI system. Jenkins, CircleCI, Buildkite, Azure DevOps and Kubernetes have no
picker. How a user picks: [CI pipelines](../use/ci-pipelines.md#what-a-mapping-pins).

## What Quader keeps

Quader holds a user's access at the provider only while the user is signed in, and never a refresh token. **Disconnect** revokes the
access at GitHub and GitLab; Bitbucket and Forgejo have no API for it, so the user ends it on the provider's page.
