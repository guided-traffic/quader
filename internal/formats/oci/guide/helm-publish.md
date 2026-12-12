{{if eq .Class "virtual"}}A push through a virtual repository is executed on its deployment target{{if .PublishTarget}}, `{{.PublishTarget}}`{{end}}; without a target it is refused. The snippets name the repository you chose, and Quader forwards the push.

{{end}}`helm package` packs the chart's folder into `<chart>-<version>.tgz`, with the name and the version of its `Chart.yaml`. `helm push` sends it to the reference of the snippet, which names the repository and not the chart: Helm adds the chart's name and tags the chart with its version, so `mychart-0.1.0.tgz` is stored as `{{if .ImagePrefix}}{{.ImagePrefix}}{{else}}<host>/<project>/<repository>{{end}}/mychart:0.1.0`. Helm uploads the chart's configuration and the package, then the manifest; a provenance file `<chart>-<version>.tgz.prov` beside the package goes with it.

### Versions

The first push of a version needs the permission to deploy. Pushing a version that is stored already with another package moves its tag, which also needs the permission to overwrite and answers `403` `DENIED` without it: raise the version in `Chart.yaml` for every change.
