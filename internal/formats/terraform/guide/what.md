{{if .Repository}}`{{.Repository}}`{{else}}This repository{{end}} is a registry of Terraform modules and providers. Terraform and OpenTofu install a module from it by its address, `<host>/<namespace>/<name>/<system>`, and a provider by its source address, `<host>/<namespace>/<type>`. A pipeline publishes a module's version with one request that uploads its archive, and a provider's version with one request that uploads the files of its release.

A version is immutable: its number is never taken again with other bytes, and the number of a deleted version is never taken again at all, because lock files and pipelines may pin it.

Quader signs the checksums of every provider version with the repository's own key. The clients fetch the key with the download, check the signature before they install the provider and name the key's ID in the output of `init`.
