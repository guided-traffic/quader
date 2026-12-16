The first part of a module's or a provider's address is the host of its registry. Terraform and OpenTofu find the registry by asking that host for `/.well-known/terraform.json`, so a repository answers addresses only on a host the installation binds to it, and one host serves one repository.
{{if .BoundHost}}
This repository's host is `{{.BoundHost}}`. Name a module and a provider by it in a configuration:

```hcl
module "network" {
  source  = "{{.BoundHost}}/acme/network/aws"
  version = "~> 1.2"
}

terraform {
  required_providers {
    inventory = {
      source  = "{{.BoundHost}}/acme/inventory"
      version = "0.3.0"
    }
  }
}
```
{{else if .Repository}}
No host is bound to this repository yet. An operator binds one in `endpoints.<name>.hostRoots` of the installation's values; the main host of the installation may be the one, and the host needs a dot in its name. Until then the repository takes uploads and serves its files at `{{.RegistryURL}}`, but no client installs from it by an address.
{{else}}
Name a module and a provider by the host your operator bound to the repository (`endpoints.<name>.hostRoots` of the installation's values):

```hcl
module "network" {
  source  = "<host>/acme/network/aws"
  version = "~> 1.2"
}

terraform {
  required_providers {
    inventory = {
      source  = "<host>/acme/inventory"
      version = "0.3.0"
    }
  }
}
```
{{end}}
A module's namespace and name and a provider's namespace and type are compared without regard to case; a module's target system is lower case. A provider's local name in `required_providers` is its type, so that its resources find it.
{{if eq .Class "local"}}
A configuration's other modules and providers, such as `hashicorp/aws`, still come from their own registries, past Quader. For everything else, the one address is {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository: its host and its network mirror bring{{else}}a virtual repository of your project: its host and its network mirror, which the guide of a virtual Terraform repository under **Guides** shows, bring{{end}} the public registries' modules and providers through Quader.
{{end}}