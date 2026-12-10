The first part of a module address is the host of its registry. Terraform and OpenTofu find the registry by asking that host for `/.well-known/terraform.json`, so the repository answers a module address only on a host your operator binds to it (`endpoints.<name>.hostRoots` of the installation's values). One host serves one repository; the main host of the installation may be the one.

Name the module by that host in a configuration:

```hcl
module "network" {
  source  = "<host>/acme/network/aws"
  version = "~> 1.2"
}
```

The namespace and the name are compared without regard to case; the target system is lower case. Without a bound host the repository still takes uploads and serves its archives at `{{.RegistryURL}}`.
