A component's reference is `{{if .ImagePrefix}}{{.ImagePrefix}}{{else}}<host>/<project>/<repository>{{end}}/<name>:<tag>`.{{if eq .Class "remote"}} Through a remote repository the name is the name at the upstream.{{end}}{{if eq .Class "virtual"}} The virtual repository answers from the first member that has the tag; see the section on what a virtual repository is for the order.{{end}}

`wkg oci pull <reference> -o component.wasm` writes the component, or the module, to the file. `oras pull <reference>` writes the same layer under the file name its annotation names.

A tag can move; a digest cannot. Quader serves a component by its digest for as long as it is stored, so `<name>@sha256:<hex>` keeps naming the same component when somebody moves the tag.
