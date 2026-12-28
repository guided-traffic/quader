# quader-project

One block for a team's plain path in Quader: a project, its members and, per format, a local repository, a remote from the format's
preset and a virtual over both. Name a publishing pipeline and the project also gets a CI mapping that lets that pipeline deploy to
the local repositories. Specified as R-TFP-011 in [terraform-provider.md](../../../docs/spec/terraform-provider.md).

```mermaid
flowchart LR
  M[module quader-project] --> P[project web]
  P --> R1[npm-local]
  P --> R2[npm-remote<br/>format's preset]
  P --> R3[npm<br/>virtual over both]
  M -- publisher --> C[CI mapping publish<br/>deploy on npm-local]
```

## Usage

```hcl
module "web" {
  source  = "quader.example.com/platform/quader-project/quader" # example: the module's address in your Terraform repository
  version = "~> 0.250"                                          # example

  key        = "web"
  owners     = ["group:web-leads"]
  developers = ["group:web"]
  formats    = ["npm", "oci"]
  publisher  = { issuer = "gitlab-com", repository_id = "4711", branch = "main" } # optional
}

output "npm" {
  value = module.web.repositories["npm"].address
}
```

The provider `quader` is configured by the root module (`QUADER_ENDPOINT`, `QUADER_TOKEN`). The module needs Terraform 1.11 or later
or OpenTofu: the remote's password is a write-only argument fed by an ephemeral variable.

## Repositories

| Per format `f` | Class | Created where the format has the class |
|----------------|-------|----------------------------------------|
| `f-local`      | local | always |
| `f-remote`     | remote | the format's default preset, or `upstreams[f]` |
| `f`            | virtual | members `f-local` and `f-remote`, deploys to `f-local` |

A format with only local repositories (`terraform`, for example) gets only `f-local`.

## Inputs

| Name | Default | |
|------|---------|---|
| `key` | required | The project's key. A change creates a new project. |
| `display_name` | the key | |
| `description`, `visibility` | `null`: the server's value | `visibility` is `private`, `internal` or `public`. |
| `owners`, `maintainers`, `developers`, `readers` | `[]` | `user:<name>` or `group:<name>`; a principal in two lists keeps the higher role. |
| `formats` | `[]` | `npm`, `nuget`, `oci`, … |
| `upstreams` | `{}` | Per format `{ preset, url, username, password_version }`; `preset` is a registry preset's display name (OCI: Docker Hub, Quay, GitHub, GitLab). |
| `upstream_passwords` | `{}` | Per format the upstream's password. Ephemeral: never in the plan or the state. Sent when `password_version` is set or raised. |
| `publisher` | `null` | `{ issuer, repository_id, repository_path, branch = "main", environment, priority = 100 }`; the condition is the server's pick of that repository, branch and environment. |

<details>
<summary>A remote with a password</summary>

```hcl
variable "ghcr_token" {
  type      = string
  sensitive = true
  ephemeral = true
}

module "web" {
  # …
  formats            = ["oci"]
  upstreams          = { oci = { preset = "GitHub", username = "web-bot", password_version = 1 } }
  upstream_passwords = { oci = var.ghcr_token }
}
```

Raise `password_version` to send a new password. The version is stored beside it, so a password replaced in Quader's screen is sent again
by the next apply.

</details>

## Outputs

| Name | Value |
|------|-------|
| `project` | The project's key. |
| `repositories` | Per format `{ local, remote, virtual, address }`: the repositories' keys (`null` for a class the format lacks) and the client address of the virtual, else of the local repository. |
| `publisher` | The CI mapping's id `<project>/<issuer>/publish`, or `null`. |

## What it leaves to the server

- The mapping's `enabled`: a mapping switched off on the screen stays off, the emergency stop (Q-TFP-43).
- Principals are named by name. A group deleted and created again under the same name gets the module's roles back at the next apply,
  shown as an add in the plan (H-3029).
