A local repository is a Helm chart repository for the charts you publish: one `index.yaml` that lists them, and each version's archive.

- One URL is all Helm needs: `helm repo add` takes `{{.RegistryURL}}`, and Helm reads `index.yaml` below it.
- A chart is published as the archive `helm package` writes. Helm itself has no upload command; the push plugin `helm cm-push` or `curl` sends the archive to `{{.RegistryURL}}api/charts`, and a person can upload it on the repository's page.
- A chart version is published once. A second upload of the same version is refused with `409`, also with `?force`, because every `Chart.lock` and every client's cache holds its digest. Publish a new version to replace a broken one.
- Quader reads the chart's `Chart.yaml` and refuses an archive Helm would refuse, or one whose file name is not `<name>-<version>.tgz` of it.
- A provenance file (`helm package --sign`) is kept beside its archive, and `helm install --verify` reads it.
- `helm push` and charts at an `oci://` address belong to an OCI repository, not to this one.
