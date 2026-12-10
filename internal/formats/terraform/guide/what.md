{{if .Repository}}`{{.Repository}}`{{else}}This repository{{end}} is a registry of Terraform modules. Terraform and OpenTofu install a module from it by its address, `<host>/<namespace>/<name>/<system>`, and a pipeline publishes a version with one request that uploads the module's archive.

A version is immutable: its number is never taken again with other bytes, and the number of a deleted version is never taken again at all, because lock files and pipelines may pin it.
