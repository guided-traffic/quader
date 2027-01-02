# Helm charts

Install charts with Helm, publish them with Helm and its push plugin, with curl or on the page, and cache public chart repositories.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the chart archives you upload, listed in one `index.yaml` | `helm repo add` takes the repository URL; publish to `<repository URL>api/charts` |
| Remote | the charts of a chart repository such as Prometheus Community, fetched when a client first asks | `helm repo add` takes the repository URL |
| Virtual | its members' charts in one `index.yaml`; an upload goes to its deployment target | as a local one |

A chart is a package, its SemVer version a version; a version is its archive, and its provenance file where one was uploaded. Charts at an `oci://` address, and `helm push`, belong to an OCI repository: **New Helm repository** links to **New OCI repository** under its title. A chart there shows the same blocks as below, its images and the provenance `helm push` stores with it included. The provenance is checked as a signature of the chart, at a remote also when Helm did not fetch it (without `--verify`).

**Copy to…** a chart out of a remote repository keeps its signature: when the remote holds no provenance file of the version, Quader asks the upstream for it first, in the background while the dialog shows the progress. An upstream that has none copies the chart unsigned. A chart the upstream no longer lists is asked for where the upstream last kept it. If no provenance file comes from there, the chart is copied and the dialog says that its signature is not known; upload the file to the target if you have it. If the file could not be fetched, the version is refused: the dialog says why (an error of the upstream, no connection, a remote that is offline, a limit or a rule) and whether copying it again can help. A provenance file that signs another chart or another build refuses the version too, as its upload would.

A remote whose setting `integrity.checksumPolicy` is `require` stores a provenance file only when it names the chart's digest: that of the chart the remote holds, or the one its upstream's index announces. A chart the index announces no digest for is not fetched at all, nor is its provenance file.

A remote reads each chart as it fetches it: the version shows its README, values and facts at once. A file that is no chart Quader reads, or whose `Chart.yaml` names another chart or version, is still served to Helm, but a copy into a local repository is refused and names the file and the reason.

## Configure the client

**Set up client** has a tab for **Helm** and for the **Helm push plugin (helm cm-push)**. The token never stands on a command line: `helm repo add --password-stdin` reads it from standard input, and curl reads it from its configuration on standard input. The guide below the snippets says where Helm keeps it. The push plugin uploads no provenance file: a signed chart goes up with curl, as the guide shows.

![Set up client of a local Helm repository: the client Helm and helm repo add with the token on standard input](../shots/setup-helm.light.webp)

```sh
# example: the repository web/charts
printf '%s' "$QUADER_TOKEN" | helm repo add quader https://quader.example.com/api/helm/web/charts/ --username quader --password-stdin
helm repo update quader
helm install my-release quader/gateway --version 1.4.0
```

A remote offers **Prometheus Community** with one click. Its **Test connection** says when the address holds no `index.yaml`: a chart repository's URL is the folder of its index.

## Search the upstream

The tab **Upstream** of a remote finds a chart by every word of its name, description or keywords, as `helm search repo` does; **Names
only** searches the name. **Look up by name** takes a chart's name, a copied `helm install` or `helm pull`, or its Artifact Hub page.
Both work before any client used the remote:

| The remote | What the tab reads |
|---|---|
| holds its `index.yaml` (a client ran `helm repo update`) | that index, as clients get it |
| holds none yet | the upstream's `index.yaml`, read once and kept without storing it; after five minutes Quader asks whether it changed and reads it again only then |

While the object store is full or cannot be reached, a remote whose index was never stored answers `helm repo update` with `507` or `503`,
never with an empty index.

## Upload from the page

**Upload chart** on a local or virtual repository's page takes the `.tgz` that `helm package` writes, and its `.prov` if you signed it. Quader reads the name and the version from the chart's `Chart.yaml` and runs every check of an upload; a chart version is published once. If only the provenance file is refused, the chart is published. Choose the right `.prov` in the same dialog.
`403` `name_reserved` or `package_owned_by_other_owner`: the chart's name, in any spelling of case, is reserved for others or theirs; ask one of them or a manager.

A dependency that lies in `charts/` both unpacked and as an archive is packed twice. Quader stores the chart when both copies are equal. When they differ, it refuses the chart and names the file: remove one of the two and run `helm package` again.

## A version's page

| Tab | What it shows |
|---|---|
| **README** | the chart's README, read from its archive |
| **Details** | the chart's facts (app version, type, Kubernetes version, keywords), the archive's size (the facts line above counts the provenance file too), its maintainers, its dependencies with their ranges, repositories, aliases and conditions, the [images](#the-images-of-a-chart) its annotation names, and its provenance file |
| **Values** | the chart's `values.yaml` as written |
| **Files** | the archive and its provenance file; the SHA-256 and the SHA-1 behind the fingerprint button |

[**Used by**](../use/packages.md#a-versions-page) on **Details** lists the charts that depend on this one. In an OCI repository these are the charts whose `Chart.yaml` names it at its `oci://` address here; a chart that names it in another registry is not listed.

A deprecated version carries **Deprecated**: Helm still installs it and prints nothing. **Deprecate version** in the version's menu sets it; Helm's index carries the mark alone, without a message. A chart is not checked for vulnerabilities: its vulnerabilities are those of its images.

### The images of a chart

**Images** on **Details** lists the container images the chart names in its annotation `artifacthub.io/images`. An image that is held here is a link to its page, with the repository that holds it, its vulnerability grade and its malware scan. This works for charts in Helm and in OCI repositories.

- An image is found when its address points here, or when a remote repository of its registry has cached it. `docker.io/library/redis:7.4` is found in a remote of Docker Hub.
- A dash means that no repository you may read holds the image. Pull it once through a remote, and the link appears.
- An image you copied into a local repository under a new name is not found by its old name.
- When the chart pins a digest, the link leads to the image with that digest. The digest itself is behind the fingerprint button.

Images that a chart names only in its templates or values are not listed.
