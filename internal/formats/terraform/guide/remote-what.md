{{if .Repository}}`{{.Repository}}`{{else}}This repository{{end}} is a remote of a Terraform provider registry. Terraform and OpenTofu install the registry's providers through it by the network mirror protocol, under their origin address, such as `registry.terraform.io/hashicorp/null`: a configuration keeps its `required_providers` unchanged.

Before a version's zip is fetched, Quader checks the version as the clients check a registry's: the signature over the version's `SHA256SUMS` with the keys the registry names, and the zip's line in it. A version that fails is never stored and never served. A zip is fetched from the registry once and served from this repository afterwards, also after the registry dropped the version.

A remote serves providers only; the registry's modules are not served through it.
