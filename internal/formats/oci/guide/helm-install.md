Name a chart with the reference of the snippet, `oci://{{if .ImagePrefix}}{{.ImagePrefix}}{{else}}<host>/<project>/<repository>{{end}}/<chart>`, and its version with `--version <version>`. `helm pull` downloads the chart's package, `<chart>-<version>.tgz`; `helm install` installs it as a release without keeping the file. Without `--version` Helm takes the highest version among the chart's tags, and a pre-release only with `--devel`.{{if eq .Class "remote"}} Through a remote repository the chart's name is its name at the upstream.{{end}}{{if eq .Class "virtual"}} The virtual repository answers from the first member that has the version; see the section on what a virtual repository is for the order.{{end}}

### A version is a tag

A chart's version is the tag of its manifest. A tag cannot hold a `+`, so Helm writes the build metadata of a version as `_` in the tag (`1.0.0+build.1` is the tag `1.0.0_build.1`) and reads it back.

### The chart's page

The chart's page in Quader shows the facts of its `Chart.yaml`, its README and its values, and Helm's commands.
