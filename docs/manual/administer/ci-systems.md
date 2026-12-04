# CI systems

The CI systems whose jobs exchange an ID token, the issuer URL of each and what a mapping that writes has to pin.

## Issuers and their pins

GitHub Actions and Bitbucket Pipelines are kinds of their own; any other system is **Other CI system** with a recipe that fills its
claims. GitLab's profile was checked against a recorded token, the others against the example of their documentation.

| CI system | Issuer | A write pins |
|---|---|---|
| GitLab | `https://gitlab.com` or your instance | `ref_protected = true` |
| GitHub Actions | `https://token.actions.githubusercontent.com`, Enterprise its own | `ref_protected = true` |
| Bitbucket Pipelines | `https://api.bitbucket.org/2.0/workspaces/<workspace>/pipelines-config/identity/oidc` | `repositoryUuid`, `branchName` |
| Forgejo, Codeberg | `<instance>/api/actions` | `ref_protected = true` |
| Jenkins (`oidc-provider`) | `https://<jenkins>/oidc` | `sub`, `branch` (claim template `${BRANCH_NAME}`) |
| CircleCI | `https://oidc.circleci.com/org/<organization id>` | project, `checkout-ref` |
| Buildkite | `https://agent.buildkite.com` | `pipeline_id`, `build_branch` |
| Azure DevOps through Microsoft Entra | `https://login.microsoftonline.com/<tenant>/v2.0` | the service principal's `oid` |
| Kubernetes service accounts (Tekton, Argo Workflows) | the cluster's service-account issuer | namespace, service account UID |

## Make a CI system available to projects

**Who:** `available_to_projects` in the Helm values, or holders of `ci:write` in the issuer's settings

Off by default: a new issuer serves the tier `system` alone. **Projects** in the issuer list shows each issuer's state.

| Issuer | Its Owners | Their mappings on it |
|---|---|---|
| Available | See and use it | Work |
| Not available | Neither (`issuer_not_available`), but may delete | **Suspended**: kept, give nothing; their tokens' grants end at once |

Making it available again restores the mappings, not the ended tokens: the jobs exchange again.

## Where no branch is confirmed as protected

Where the system does not confirm a protected branch, a writing mapping pins the repository and the exact branch, or the identity
where the token names no repository. The mapping list then notes that everyone who can push to that branch, or every pipeline that
may use that identity, can publish.

Bitbucket's workspace audience may stand beside Quader's own in `aud`, never alone.
