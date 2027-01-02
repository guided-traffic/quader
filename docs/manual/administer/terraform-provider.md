# Terraform provider

Keep the installation's configuration as Terraform code, with the provider every Quader release publishes into your Terraform
repository.

A [provisioning pipeline](provisioning-pipelines.md) applies the code with its CI token; the provider covers projects, repositories,
members, policies, CI mappings, the installation's theme (`quader_default_theme`, [Configure](../operate/configuration.md#the-installations-theme))
and the switch of the check for newer versions (`quader_release_check`, [Dashboard](dashboard.md#the-check-for-newer-versions)).

```mermaid
flowchart LR
  accTitle: Where the provider comes from and what it changes
  accDescr: Each Quader release uploads the provider of its version into the installation's Terraform repository. The provisioning pipeline's job exchanges its ID token for a token, installs the provider from that repository with terraform init, and plan and apply change the configuration through the management API.
  R["Quader release X.Y.Z"] -->|"upload"| T["Your Terraform repository<br/>host/quader/quader"]
  J["Provisioning pipeline"] -->|"exchange"| K["Token"]
  K -->|"terraform init"| T
  K -->|"plan, apply"| A["Management API"]
```

- **Who:** whoever writes the pipeline's code; the role `admin` chooses the [provisioning pipeline](provisioning-pipelines.md).
- **Needs:** a local Terraform repository the release publishes into, and Terraform 1.11 or OpenTofu 1.11 or newer.

## The provider's address

The provider is `<host>/quader/quader`: `<host>` is the host bound to your Terraform repository, which its setup instructions show.
Its version is Quader's: take the version your installation runs. Another version plans with one warning that names both.

```hcl
terraform {
  required_providers {
    quader = {
      source  = "quader.example.com/quader/quader" # example
      version = "0.250.0"                          # example
    }
  }
}

provider "quader" {
  endpoint = "https://quader.example.com" # example; QUADER_ENDPOINT when left out
}
```

## The token

The token is never in the code. Put it into `TF_TOKEN_<host>`: Terraform sends it when it downloads the provider from `<host>`, and the
provider sends the variable of its endpoint's host to the API, so one variable serves both when they are the same host. In the name, a
`.` of the host becomes `_` and a `-` becomes `__`.

```sh
export TF_TOKEN_quader_example_com="$QUADER_TOKEN"   # example host: quader.example.com
```

| Where it runs | Token |
|---|---|
| Provisioning pipeline | The token of the job's exchange with `admin` ([Provisioning pipelines](provisioning-pipelines.md#the-jobs-exchange)); the choice's **More settings** lets it also read the Terraform repository |
| Your machine | A token of yours or of a service account; the provider reads `QUADER_TOKEN` before `TF_TOKEN_<host>` |

## Plan and apply

1. `terraform init` downloads the provider and writes `.terraform.lock.hcl`. Commit the lock file: it holds the hashes of the version
   your team accepted.
2. `terraform plan` shows what would change. A change someone made in the screen shows here as drift, a
   replaced password or sensitive header included.
3. `terraform apply` writes it. Each object the job changes names the job in its audit event.

After an upgrade of Quader, raise `version` to the new release and run `terraform init -upgrade`.

## Reference

Every resource and data source with its arguments, an example and its import ID:
[the provider's documentation](https://github.com/guided-traffic/quader/tree/main/terraform/provider/docs). Its index page names
what the code cannot do yet.
