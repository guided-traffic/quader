Pull an image with the reference of the snippet: `{{if .ImagePrefix}}{{.ImagePrefix}}{{else}}<host>/<project>/<repository>{{end}}/<name>:<tag>`, or pin it to a digest with `@sha256:<hex>` instead of the tag.{{if eq .Class "remote"}} Through a remote repository the image name is the name at the upstream; on Docker Hub `nginx` and `library/nginx` are the same image.{{end}}{{if eq .Class "virtual"}} The virtual repository answers from the first member that has the tag; see the section on what a virtual repository is for the order.{{end}}
{{if eq .Class "virtual"}}
### Images named without a registry

{{if eq .Client "docker"}}`docker pull nginx` reads Docker Hub{{else}}`podman pull nginx` resolves the short name by `registries.conf`, to a public registry such as Docker Hub{{end}}, past Quader. Through {{if .Repository}}`{{.Repository}}`{{else}}this repository{{end}} an image is named with its address and the image's name at its registry: `{{if .ImagePrefix}}{{.ImagePrefix}}{{else}}<host>/<project>/<repository>{{end}}/library/nginx:1.27` for Docker Hub's `nginx`, from a member that is a remote of Docker Hub, and an image of another registry the same way, from a remote of that registry.{{if eq .Client "docker"}} The Docker Engine's mirror of the next section leaves `docker pull nginx` as it is, but only for Docker Hub and only for pulls.{{end}}
{{end}}
### A host bound to the repository

On a host whose root an administrator bound to one repository (`endpoints.<name>.hostRoots` of the installation's values), the registry API is that repository's: `<host>/<name>:<tag>` names an image without the project and the repository key, the token endpoint is the host's own, and the catalog lists the bound repository's names only.{{if and (eq .Client "docker") (ne .Class "local")}} A Docker Engine with `"registry-mirrors": ["https://<host>"]` in `daemon.json` pulls Docker Hub's images through the bound repository, a remote of Docker Hub or a virtual repository over one. Only pulls use the mirror; a push goes to the registry the reference names.{{end}}

### Multi-platform images

An image index lists one manifest per platform, and the client picks the one that matches its machine. {{if eq .Client "docker"}}`docker pull --platform linux/arm64 <reference>` pulls another platform than the host's.{{else}}`podman pull --platform linux/arm64 <reference>` pulls another platform than the host's; `podman manifest inspect <reference>` lists the platforms of an index.{{end}}

### Pin by digest

A tag can move; a digest cannot. Quader serves the manifest of a digest for as long as it is stored, whether a tag still points at it or not, so a deployment that names the digest keeps working when somebody moves the tag. Kubernetes pulls by digest the same way.
