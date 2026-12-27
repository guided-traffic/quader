# A chart with dependencies

`config.json` is the config Helm 4.3.3 pushed for the chart `portal`, made by `helm package` and pushed by `helm push` to a registry on the
loopback interface on 2026-12-27 ([R-OCI-042](../../../../../docs/spec/formats/oci.md#r-oci-042--a-helm-charts-facts-readme-and-values-and-helms-commands)): its
`Chart.yaml` as JSON. It names five charts: two in OCI repositories at `quader.test` (one under an alias), one in another registry, one in a
chart repository (`https://`) and one in a folder beside it (`file://`).
