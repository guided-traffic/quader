# Publish VS Code extensions by trusted publishing

Let a GitHub Actions or GitLab CI job publish an extension with ovsx by its ID token alone, with no token stored anywhere.

## How it works

| Step | What happens |
|---|---|
| 1 | The job takes an ID token addressed to Quader's base URL |
| 2 | ovsx posts it to the repository's exchange for the extension it publishes |
| 3 | Quader checks it as every CI exchange ([CI pipelines](ci-pipelines.md)) and issues a token for that extension in that repository: 15 minutes by default |
| 4 | ovsx publishes with that token; the CI system holds no secret |

## What the trust takes

No setting of the repository names a trusted publisher: a mapping of your project's CI identity is the trust.

| Field of the mapping | Takes | Example |
|---|---|---|
| Issuer | The CI system, offered to your project by an administrator ([CI systems](../administer/ci-systems.md)) | `gitlab-main` |
| Condition | The repository's ID at the CI system and its protected refs | `project_id` equals `4242`, `ref_protected` equals `true` |
| Grants | `read` and `deploy` of the extension in the local repository; through a virtual one also `read` of it there | `vsx-own` with `acme.hello` |

![The card Condition of a project's mapping: its Builder with all of these, one leaf per claim, such as project_id equals 4711](../shots/ci-mapping-editor.light.webp)

The issuer accepts Quader's base URL as audience without a change: it is its first default audience.

## The job

**Set up client** of the repository, client **ovsx**, shows both jobs under **In GitHub Actions, no token** and **In GitLab CI, no
token**, with your addresses.

```yaml
# example: GitHub Actions, the repository platform/vsx-own
jobs:
  publish:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      id-token: write
    steps:
      - uses: actions/checkout@v7
      - run: npx ovsx@1.5.0 publish acme.hello-1.0.0.vsix --registryUrl https://quader.example.com/api/vsx/platform/vsx-own --trusted-publishing
        env:
          OVSX_OIDC_AUDIENCE: https://quader.example.com
```

```yaml
# example: GitLab CI
publish-extension:
  image: node:24-bookworm
  id_tokens:
    OVSX_ID_TOKEN:
      aud: https://quader.example.com
  script:
    - npx ovsx@1.5.0 publish acme.hello-1.0.0.vsix --registryUrl https://quader.example.com/api/vsx/platform/vsx-own --trusted-publishing
  rules:
    - if: $CI_COMMIT_TAG && $CI_COMMIT_REF_PROTECTED == "true"
```

- Name the audience: ovsx reads it from the repository without a token, which a private repository refuses.
- Configure no `OVSX_PAT`: with it ovsx publishes with that token and does not exchange.
- The audit log shows `ci.exchange.succeeded` with the extension and the repository, then the publish under the job's CI identity.

## When the publish is refused

ovsx prints the exchange's answer:

| Exchange answers | Cause |
|---|---|
| `401` | The ID token was refused: an audience the issuer does not allow, an issuer not offered to the project, an expired token |
| `403` | No mapping matches the job, or none grants `deploy` of this extension in this repository |
| `400 vsx_invalid_name` | The namespace or the name is none Open VSX accepts |
| `404` | An operator switched the CI exchange off |

ovsx's hint to register at `user-settings/trusted-publishers` names a page of open-vsx.org; in Quader the mapping is the trust. **Test
with claims** of [CI pipelines](ci-pipelines.md) shows the first leaf of each mapping that failed.
