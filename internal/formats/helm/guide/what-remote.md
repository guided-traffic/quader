A remote repository is a cache in front of a chart repository such as `prometheus-community.github.io/helm-charts`. Helm reads it as it reads the upstream: `helm repo add` takes `{{.RegistryURL}}`.

- Quader reads the upstream's `index.yaml` and serves its own, with every archive at an address of Quader. The index is fresh for ten minutes by default; then Quader asks the upstream again.
- The first request for an archive goes to the upstream, wherever its index points; later requests are answered from Quader. A stored archive never changes.
- Quader checks every archive against the digest the upstream's index names and refuses one that does not match.
- A remote takes no uploads: it answers them with `405`. Charts at an `oci://` address are an OCI remote's.
