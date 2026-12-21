# Publish npm packages by trusted publishing

Let a GitLab job publish an npm package with npm, pnpm or Yarn by its ID token alone, with no token stored anywhere.

## How it works

| Step | What happens |
|---|---|
| 1 | GitLab gives the job an ID token in `NPM_ID_TOKEN`, addressed to `npm:<Quader's host name>` |
| 2 | The client posts it to Quader's exchange for the package it publishes |
| 3 | Quader checks it as it checks every CI exchange ([CI pipelines](ci-pipelines.md)) and issues a token for that one package: read and deploy, 15 minutes |
| 4 | The client publishes with that token; GitLab holds no secret |

## What the trust takes

No setting of the npm repository names a trusted publisher: a mapping of your project's CI identity is the trust. It takes:

| Field of the mapping | Takes | Example |
|---|---|---|
| Issuer | The GitLab instance, offered to your project by an administrator ([CI systems](../administer/ci-systems.md)) | `gitlab-main` |
| Condition | The GitLab project's ID and its protected refs | `project_id` equals `4242`, `ref_protected` equals `true` |
| Grants | `read` and `deploy` of the package in the local repository it lands in, and `read` of the repository the job publishes through | `npm-internal` with `@acme/*`, `npm-all` |
| Maximum lifetime | A ceiling below the exchange's own 15 minutes (`npm.trusted_publishing.token_ttl`) | `1800` seconds |

![The card Condition of a project's mapping: its Builder with all of these, one leaf per claim, such as project_id equals 4711](../shots/ci-mapping-editor.light.webp)

The issuer accepts the audience `npm:<host name of Quader's base URL>` without a change: it is one of its default audiences. The
exchange is on unless an operator set `npm.trusted_publishing.enabled` to `false`
([configuration](../reference/configuration.md#npm)).

## The GitLab job

```yaml
publish:
  image: node:lts                        # npm 11
  id_tokens:
    NPM_ID_TOKEN:
      aud: "npm:quader.example.com"
  script:
    - npm config set registry https://quader.example.com/api/npm/web/npm-all/
    - npm publish
```

The addresses are examples: project `web`, the virtual repository `npm-all`, which hands the publish to its deployment target.

- GitLab 18.4 or later, as for every exchange ([CI jobs](ci-jobs.md#gitlab-ci)).
- Configure no token for the registry. Yarn exchanges only then, and with a token a failed exchange is hidden behind that token's answer.
- The token publishes and tags this one package. Another name answers `403` or `404`, and `npm dist-tag` exchanges as well from npm
  11.21.1 and 12.2.1.
- The audit log shows `ci.exchange.succeeded`, `npm.trusted_publishing.exchange` and the publish under the job's CI identity.

## pnpm and Yarn

| Client | Command | What it needs |
|---|---|---|
| npm 11.5.1 and later | `npm publish` | Nothing more |
| pnpm 11 and 12 | `pnpm publish`; `pnpm dist-tag` from 12.12.1 | The audience `npm:<host name>` exactly as above: pnpm checks it from 11.28.6 and 12.12.1. The registry in the user-level `~/.npmrc`, which `npm config set` writes |
| pnpm 10 | `pnpm publish` runs `npm publish` | npm 11.5.1 or later in the image |
| Yarn 4 | `yarn npm publish` | `npmRegistryServer` in `.yarnrc.yml`, and neither `npmAuthToken` nor `npmAuthIdent` |
| npm 10, Yarn 1 | No exchange of their own | The exchange as a step of the job ([CI jobs](ci-jobs.md)) |

## When the publish is refused

Every client swallows a failed exchange and publishes without a token, which Quader answers with `401`. `npm publish --loglevel
verbose` logs the failed exchange:

| Exchange answers | Cause |
|---|---|
| `401` | The ID token was refused: its audience is not one the issuer allows, the issuer is not offered to the project, or it expired |
| `403` | No mapping matches the job, or none grants `deploy` of the package |
| `400 npm_invalid_name` | The name is no name a new package may take |
| `404` or `501` | An operator switched trusted publishing off |

The audit event `ci.exchange.denied` names the reason, and **Test with claims** of [CI pipelines](ci-pipelines.md) shows the first
leaf of each mapping that failed.
