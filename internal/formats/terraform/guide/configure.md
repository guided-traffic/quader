The first part of a module address is the host of its registry. Terraform and OpenTofu find the registry by asking that host for `/.well-known/terraform.json`, so a repository answers module addresses only on a host the installation binds to it, and one host serves one repository.
{{if .BoundHost}}
This repository's host is `{{.BoundHost}}`. Name a module by it in a configuration:

```hcl
module "network" {
  source  = "{{.BoundHost}}/acme/network/aws"
  version = "~> 1.2"
}
```
{{else if .Repository}}
No host is bound to this repository yet. An operator binds one in `endpoints.<name>.hostRoots` of the installation's values; the main host of the installation may be the one, and the host needs a dot in its name. Until then the repository takes uploads and serves its archives at `{{.RegistryURL}}`, but no client installs from it by a module address.
{{else}}
Name a module by the host your operator bound to the repository (`endpoints.<name>.hostRoots` of the installation's values):

```hcl
module "network" {
  source  = "<host>/acme/network/aws"
  version = "~> 1.2"
}
```
{{end}}
The namespace and the name are compared without regard to case; the target system is lower case.
