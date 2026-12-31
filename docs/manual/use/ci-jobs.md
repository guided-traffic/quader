# CI jobs

Let a CI job trade its ID token for a Quader token that lives minutes: the job file of each CI system, no secret stored.

## Before you start

| You need | From |
|---|---|
| A mapping that matches the job ([CI pipelines](ci-pipelines.md)) | An Owner of your Quader project |
| Quader's base URL, the audience of the ID token | The same Owner |
| curl 7.55 or later and jq in the job's image | Your image |

For GitLab, GitHub Actions and Bitbucket Pipelines, **CI snippet** in the mapping's editor writes the whole job for that mapping,
with npm or NuGet, and names the hosts that serve CI jobs.

## The exchange

Every CI system below gets an ID token into `QUADER_ID_TOKEN` and then sources this script, kept in the repository:

```sh
# quader-exchange.sh: source it with QUADER_URL and QUADER_ID_TOKEN set; it exports QUADER_TOKEN.
response="$(printf '%s' "$QUADER_ID_TOKEN" | curl -sS --retry 3 \
  --data-urlencode 'grant_type=urn:ietf:params:oauth:grant-type:token-exchange' \
  --data-urlencode 'subject_token_type=urn:ietf:params:oauth:token-type:id_token' \
  --data-urlencode 'subject_token@-' \
  "$QUADER_URL/api/v1/auth/oidc/token")"
QUADER_TOKEN="$(printf '%s' "$response" | jq -er '.access_token // empty')" \
  || { printf '%s\n' "$response" | jq '{error, error_description, reason, requestId}' >&2; exit 1; }
export QUADER_TOKEN
unset response QUADER_ID_TOKEN
```

- The ID token reaches curl on standard input, so it never stands in the process list; `--retry 3` repeats after a `429` or `503`.
- The ID token's audience is Quader's base URL alone: a list with another service is refused.
- The token lives 15 minutes unless you ask for less, at most one hour and never past the ID token
  ([`ci.token`](../reference/configuration.md#ci)).

To narrow the token, add `--data-urlencode 'scope=read:@any:npm deploy:web/npm-internal'` *(example)*: items `<action>:<repository>`
with the project in every key, at most 50. Asking for more than the mappings grant refuses the whole exchange. `ttl=<seconds>`
shortens the lifetime, to no less than 30 seconds.

## Use the token

npm expands `${QUADER_TOKEN}` in `.npmrc` when it runs; NuGet expands `%QUADER_TOKEN%` in `nuget.config`. Neither file holds the value.

```ini
registry=https://quader.example.com/api/npm/web/npm-all/
//quader.example.com/api/npm/web/npm-all/:_authToken=${QUADER_TOKEN}
//quader.example.com/api/npm/web/npm-internal/:_authToken=${QUADER_TOKEN}
```

<details>
<summary>The same for NuGet</summary>

```xml
<configuration>
  <packageSources>
    <clear />
    <add key="quader" value="https://quader.example.com/api/nuget/web/nuget-all/v3/index.json" />
    <add key="quader-internal" value="https://quader.example.com/api/nuget/web/nuget-internal/v3/index.json" />
  </packageSources>
  <packageSourceCredentials>
    <quader><add key="Username" value="ci" /><add key="ClearTextPassword" value="%QUADER_TOKEN%" /></quader>
    <quader-internal><add key="Username" value="ci" /><add key="ClearTextPassword" value="%QUADER_TOKEN%" /></quader-internal>
  </packageSourceCredentials>
</configuration>
```

```sh
dotnet restore
dotnet pack -c Release -o out --no-restore
dotnet nuget push "out/*.nupkg" --source "$QUADER_URL/api/nuget/web/nuget-internal/v3/index.json" --api-key az   # the token comes from nuget.config
```

</details>

The push source is listed in `nuget.config` because `dotnet nuget push` reads its service index first, which needs credentials.
The addresses are examples: project `web`, repositories `npm-all` and `npm-internal`.

The token works on every package protocol, `/files/…` and the content operations of the API, as a bearer token, a Basic password or
the NuGet API key. It holds no role, creates no token, and is refused every management operation with `ci_token_restricted`. The first
publish of a package name binds it to your repository at the CI system.

## Revoke the token as the last step

```sh
printf 'Authorization: Bearer %s\n' "$QUADER_TOKEN" | curl -sS -X DELETE -H @- "$QUADER_URL/api/v1/tokens/current"
```

This line ends the token at once. A job that fails before it keeps its token until it expires.

> [!WARNING]
> A CI system does not mask a token created during the job. Never print it, never run `set -x` around it, never write its value into
> a file that ends in an artifact or a cache, and never send the CI system's own job token to Quader or another service.

## GitLab CI

```yaml
variables:
  QUADER_URL: "https://quader.example.com"            # example

publish-npm:
  image: node:24-bookworm                             # example
  id_tokens:
    QUADER_ID_TOKEN:
      aud: "https://quader.example.com"               # example: Quader's base URL, one service only
  rules:
    - if: $CI_COMMIT_TAG && $CI_COMMIT_REF_PROTECTED == "true"
  script:
    - . ./quader-exchange.sh
    - npm ci
    - npm publish --registry "$QUADER_URL/api/npm/web/npm-internal/"
    - |
      printf 'Authorization: Bearer %s\n' "$QUADER_TOKEN" | curl -sS -X DELETE -H @- "$QUADER_URL/api/v1/tokens/current"
```

- npm 11, pnpm 11 and 12 and Yarn 4 publish without this script: [trusted publishing](npm-trusted-publishing.md).
- ovsx 1.5.0 publishes a VS Code extension without this script too: [trusted publishing](vsx-trusted-publishing.md).
- A job's own `id_tokens` replaces those of `default:`. The ID token serves the whole job: single use is off.
- GitLab 18.4 or later: an older one sends no `job_project_id` and gets `required_claim_missing`. A fork's merge request pipeline
  gets no token (`fork_pipeline_refused`).
- Write the revocation as a block scalar (`- |`): a plain item with `Authorization: Bearer` is a YAML mapping, and GitLab refuses the
  job. Keep it in `script`: `after_script` runs in a shell without the token, and not after a timeout.

## GitHub Actions

```yaml
permissions:
  id-token: write
  contents: read
env:
  QUADER_URL: https://quader.example.com              # example
jobs:
  publish:
    runs-on: ubuntu-latest
    if: github.ref_protected
    steps:
      - uses: actions/checkout@v5                     # example
      - name: Exchange the GitHub ID token for a Quader token
        run: |
          QUADER_ID_TOKEN="$(curl -sS -H "Authorization: bearer ${ACTIONS_ID_TOKEN_REQUEST_TOKEN}" \
            "${ACTIONS_ID_TOKEN_REQUEST_URL}&audience=https%3A%2F%2Fquader.example.com" | jq -er .value)"
          . ./quader-exchange.sh
          echo "::add-mask::${QUADER_TOKEN}"
          echo "QUADER_TOKEN=${QUADER_TOKEN}" >> "$GITHUB_ENV"
      - run: npm ci && npm publish --registry "$QUADER_URL/api/npm/web/npm-internal/"
      - name: Revoke the Quader token
        if: always() && env.QUADER_TOKEN != ''
        run: |
          printf 'Authorization: Bearer %s\n' "$QUADER_TOKEN" | curl -sS -X DELETE -H @- "$QUADER_URL/api/v1/tokens/current"
```

- Single use is on: each exchange asks the runner for a fresh ID token (`subject_token_replayed` otherwise).
- `ref` is the full ref, `refs/heads/main`. A fork's pull request gets no ID token, and a `pull_request_target` job gets no Quader
  token (`fork_pipeline_refused`).

## Bitbucket Pipelines

```yaml
options:
  oidc:
    audiences:
      - https://quader.example.com                    # example: Quader's base URL
pipelines:
  branches:
    main:                                             # example: the branch the mapping pins
      - step:
          name: Publish to Quader
          image: node:24-bookworm                     # example
          oidc: true
          script:
            - export QUADER_URL="https://quader.example.com"   # example
            - |
              QUADER_ID_TOKEN="$BITBUCKET_STEP_OIDC_TOKEN"
              . ./quader-exchange.sh
            - npm ci
            - npm publish --registry "$QUADER_URL/api/npm/web/npm-internal/"
            - |
              printf 'Authorization: Bearer %s\n' "$QUADER_TOKEN" | curl -sS -X DELETE -H @- "$QUADER_URL/api/v1/tokens/current"
```

- The token also names the workspace (`ari:cloud:bitbucket::workspace/…`); the issuer tolerates it beside Quader's URL.
- Bitbucket confirms no protected branch: a writing mapping pins `repositoryUuid` and `branchName`.

## Other CI systems

![New issuer of another CI system: Forgejo, Codeberg chosen, where it runs codeberg.org, which fills the issuer URL](../shots/ci-issuer-recipe.light.webp)

An administrator creates the issuer as **Other CI system** with the recipe, or as `kind: generic` with `recipe:` in the Helm values.
Each recipe was checked against the example token of the system's documentation, not yet against a recorded one.

| Recipe | `recipe` | Public by default | Single use | A write needs |
|---|---|---|---|---|
| Forgejo, Codeberg | `forgejo` | yes, always for Codeberg | off | `ref_protected = true` |
| Jenkins | `jenkins` | no | off | `sub` and `branch` |
| CircleCI | `circleci` | yes | off | project and `checkout-ref` |
| Buildkite | `buildkite` | yes, always | on | `pipeline_id` and `build_branch` |
| Azure DevOps via Entra | `entra` | no | off | the service principal `oid` |
| Kubernetes (Tekton, Argo) | `kubernetes` | no | off | namespace and service account UID |

### Forgejo and Codeberg

```yaml
- name: codeberg                                      # example
  kind: generic
  recipe: forgejo
  issuer: https://codeberg.org/api/actions            # or https://<your Forgejo>/api/actions
```

```yaml
# .forgejo/workflows/publish.yml
on:
  push:
    branches: ["main"]                                # example
jobs:
  publish:
    runs-on: docker                                   # example
    enable-openid-connect: true
    env:
      QUADER_URL: https://quader.example.com          # example
    steps:
      - uses: actions/checkout@v4                     # example
      - run: |
          QUADER_ID_TOKEN="$(curl -sS -H "Authorization: bearer ${ACTIONS_ID_TOKEN_REQUEST_TOKEN}" \
            "${ACTIONS_ID_TOKEN_REQUEST_URL}&audience=https%3A%2F%2Fquader.example.com" | jq -er .value)"
          . ./quader-exchange.sh
          npm ci && npm publish --registry "$QUADER_URL/api/npm/web/npm-internal/"
          printf 'Authorization: Bearer %s\n' "$QUADER_TOKEN" | curl -sS -X DELETE -H @- "$QUADER_URL/api/v1/tokens/current"
```

Forgejo gives no ID token to a pull request from a fork, and Quader gives no token to a `pull_request_target` job. `ref` is the full ref, as on GitHub.

### Jenkins

The plugin **OpenID Connect Provider** issues the token. Under **Manage Jenkins › Security › OpenID Connect**, add the claim templates
for build tokens `branch` = `${BRANCH_NAME}` and `job_name` = `${JOB_NAME}`, both strings. Create a credential **OpenID Connect id
token** with the ID `quader-id-token` *(example)* and Quader's base URL as its audience.

```yaml
- name: jenkins                                       # example
  kind: generic
  recipe: jenkins
  issuer: https://jenkins.example.com/oidc            # example: a credential at the root; a folder's shows its own issuer
```

```groovy
// Jenkinsfile of a multibranch pipeline
pipeline {
  agent any
  environment { QUADER_URL = 'https://quader.example.com' }   // example
  stages {
    stage('Publish') {
      when { branch 'main' }                                   // example: the branch the mapping pins
      steps {
        withCredentials([string(credentialsId: 'quader-id-token', variable: 'QUADER_ID_TOKEN')]) {
          sh '''
            . ./quader-exchange.sh
            npm ci && npm publish --registry "$QUADER_URL/api/npm/web/npm-internal/"
            printf 'Authorization: Bearer %s\\n' "$QUADER_TOKEN" | curl -sS -X DELETE -H @- "$QUADER_URL/api/v1/tokens/current"
          '''
        }
      }
    }
  }
}
```

A writing mapping pins `sub`, the job's URL, and `branch`, both with `equals`.

### CircleCI

```yaml
- name: circleci                                      # example
  kind: generic
  recipe: circleci
  issuer: https://oidc.circleci.com/org/7f3d9a10-2b4c-4e5d-8f6a-1b2c3d4e5f60   # example: your organization's ID
```

```yaml
version: 2.1
jobs:
  publish:
    docker:
      - image: cimg/node:24.0                         # example
    environment:
      QUADER_URL: https://quader.example.com          # example
    steps:
      - checkout
      - run: |
          QUADER_ID_TOKEN="$(circleci run oidc get --v3 --aud "$QUADER_URL")"
          . ./quader-exchange.sh
          npm ci && npm publish --registry "$QUADER_URL/api/npm/web/npm-internal/"
          printf 'Authorization: Bearer %s\n' "$QUADER_TOKEN" | curl -sS -X DELETE -H @- "$QUADER_URL/api/v1/tokens/current"
workflows:
  publish:
    jobs:
      - publish:
          filters: {branches: {only: main}}           # example
```

A writing mapping pins `oidc.circleci.com/project-id` and `oidc.circleci.com/checkout-ref`, and should require
`oidc.circleci.com/ssh-rerun` equals `false`: a rerun with SSH has a person in the job.

### Buildkite

```yaml
- name: buildkite                                     # example
  kind: generic
  recipe: buildkite
  issuer: https://agent.buildkite.com
```

```yaml
# .buildkite/pipeline.yml; Buildkite fills $ at upload, so the commands live in a script
steps:
  - label: Publish to Quader
    branches: main                                    # example
    command: .buildkite/publish.sh
```

```sh
# .buildkite/publish.sh
QUADER_URL=https://quader.example.com                 # example
QUADER_ID_TOKEN="$(buildkite-agent oidc request-token --audience "$QUADER_URL")"
. ./quader-exchange.sh
npm ci && npm publish --registry "$QUADER_URL/api/npm/web/npm-internal/"
printf 'Authorization: Bearer %s\n' "$QUADER_TOKEN" | curl -sS -X DELETE -H @- "$QUADER_URL/api/v1/tokens/current"
```

Every Buildkite organization shares the issuer, so every mapping pins `organization_id` or `pipeline_id`.

### Azure DevOps via Microsoft Entra

The pipeline's workload-identity service connection asks Entra for an access token to Quader's app registration. Set
`requestedAccessTokenVersion` to `2` in that registration's manifest: the issuer below holds for version 2.0 tokens only, whose `aud`
is the registration's client ID.

```yaml
- name: azure-devops                                  # example
  kind: generic
  recipe: entra
  issuer: https://login.microsoftonline.com/72f988bf-86f1-41af-91ab-2d7cd011db47/v2.0   # example: your tenant's ID
  allowed_audiences: ["8a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"]   # example: the client ID of Quader's registration; required, no default
```

```yaml
# azure-pipelines.yml
trigger: [main]                                       # example
variables:
  QUADER_URL: https://quader.example.com              # example
  QUADER_CLIENT_ID: 8a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d   # example
steps:
  - task: AzureCLI@2
    inputs:
      azureSubscription: quader-publisher             # example: the service connection
      scriptType: bash
      scriptLocation: inlineScript
      inlineScript: |
        QUADER_ID_TOKEN="$(az account get-access-token --scope "$QUADER_CLIENT_ID/.default" --query accessToken -o tsv)"
        . ./quader-exchange.sh
        npm ci && npm publish --registry "$QUADER_URL/api/npm/web/npm-internal/"
        printf 'Authorization: Bearer %s\n' "$QUADER_TOKEN" | curl -sS -X DELETE -H @- "$QUADER_URL/api/v1/tokens/current"
```

The token names the service connection, never a repository or a branch: a mapping pins its service principal's `oid`.

### Kubernetes service accounts: Tekton and Argo Workflows

The pod reads a projected service-account token addressed to Quader. Quader fetches the discovery document at the issuer and the keys
at `/openid/v1/jwks`. The API server answers anonymous callers only once the ClusterRole `system:service-account-issuer-discovery` is
bound to `system:unauthenticated`.

```yaml
- name: cluster-ci                                    # example
  kind: generic
  recipe: kubernetes
  issuer: https://kubernetes.default.svc.cluster.local  # example: the API server's --service-account-issuer
  ca_bundle_ref: file:/var/run/secrets/cluster-ca/ca.crt   # example: the cluster's CA
```

```yaml
apiVersion: tekton.dev/v1
kind: Task
metadata:
  name: publish                                       # example; its TaskRun runs as serviceAccountName: publisher
spec:
  workspaces:
    - name: source
  volumes:
    - name: quader-token
      projected:
        sources:
          - serviceAccountToken:
              audience: https://quader.example.com    # example: Quader's base URL
              expirationSeconds: 600
              path: token
  steps:
    - name: publish
      image: node:24-bookworm                         # example
      workingDir: $(workspaces.source.path)
      volumeMounts:
        - {name: quader-token, mountPath: /var/run/secrets/quader}
      env:
        - {name: QUADER_URL, value: https://quader.example.com}   # example
      script: |
        QUADER_ID_TOKEN="$(cat /var/run/secrets/quader/token)"
        . ./quader-exchange.sh
        npm ci && npm publish --registry "$QUADER_URL/api/npm/web/npm-internal/"
        printf 'Authorization: Bearer %s\n' "$QUADER_TOKEN" | curl -sS -X DELETE -H @- "$QUADER_URL/api/v1/tokens/current"
```

An Argo Workflow takes the same `volumes` entry in its `spec`, `serviceAccountName` beside it, and the `volumeMounts` in its
template's container. A mapping pins the namespace and the service account's UID
(`kubectl -n ci get serviceaccount publisher -o jsonpath='{.metadata.uid}'` *(example)*):

```json
{"all": [
  {"path": ["kubernetes.io", "namespace"], "equals": "ci"},
  {"path": ["kubernetes.io", "serviceaccount", "uid"], "equals": "14ee3fa4-a7e2-420f-9f9a-dbc4507c3798"}
]}
```

## When the exchange is refused

The job log shows `reason` and `requestId`; give both to your administrator with the time and the job.

| `reason` | What to do |
|---|---|
| `audience_invalid`, `audience_not_exclusive` | Set the audience to Quader's base URL alone |
| `wrong_subject_token_type`, `subject_token_malformed`, `malformed_request` | Send the ID token, never the CI system's own job token |
| `no_matching_mapping` | Run on a ref the mapping names, or ask the Owner |
| `fork_pipeline_refused` | A fork's pipeline, or `pull_request_target` on GitHub or Forgejo: no token, by intent. Run it from a branch of the repository itself |
| `token_expired`, `subject_token_expires_too_soon`, `ttl_below_minimum` | Exchange at the job's start; ask for a longer `ttl` |
| `subject_token_replayed` | Single use is on: ask for a fresh ID token per exchange |
| `scope_malformed`, `scope_not_granted` | Correct `scope` or ask for the grant |
| `unknown_issuer`, `issuer_disabled`, `rate_limited`, a `503` | Ask an administrator if `--retry` does not help |

A publish refused with `403` or `E403` ran on an unprotected ref, left `deploy` out of `scope`, or names a package another owner holds.
The administrator's table of every reason is in [CI systems](../administer/ci-systems.md#troubleshoot-refused-exchanges).
