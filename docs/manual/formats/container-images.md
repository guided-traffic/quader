# Container images (OCI)

Push and pull container images and other OCI content with Docker, Podman and Kubernetes, and set up the repositories that hold them.

![Set up client of an OCI repository: the client, the token and the step Configure with the login](../shots/setup-oci.light.png)

## Image references

An OCI repository serves images and every other OCI artifact (signatures, SBOMs, Helm charts) through the OCI distribution API.

| Part | Example | Rule |
|---|---|---|
| Host | `quader.example.com` | the installation's address, no scheme |
| Project and repository | `web/docker` | their keys |
| Image name | `team/app` | lower-case components; with the two parts above at most 255 characters |
| Tag or digest | `:1.0`, `@sha256:<hex>` | a tag has at most 128 characters |

So `quader.example.com/web/docker/team/app:1.0` is the tag `1.0` of `team/app` in the repository `docker` of the project `web`. On a host bound to one repository the reference is `<host>/<name>:<tag>` ([below](#a-docker-engine-mirror-on-a-bound-host)).

## Sign in

Sign in with a Quader token as the password; the user name is ignored:

```shell
read -rs QUADER_TOKEN && export QUADER_TOKEN
printf '%s' "${QUADER_TOKEN}" | docker login quader.example.com/web/docker --username quader --password-stdin   # example
```

The client exchanges it at `/v2/_token` for a registry token (prefix `qdr_rgt_`) that lives [`oci.token_lifetime`](../reference/configuration.md#oci) and never holds more than your token; revoking your token ends it. Docker keeps one credential per host, so one login covers every repository there; Podman reads Docker's file as a fallback. A **Public** repository pulls without a login. With a certificate of your own authority, put its CA into `/etc/docker/certs.d/<host>/ca.crt` (Podman: `/etc/containers/certs.d/<host>/ca.crt`).

| Operation | Permission |
|---|---|
| Pull, list tags, read referrers | read |
| Push a new tag, a layer, by digest | deploy |
| Point an existing tag at another image | deploy and overwrite |
| Add a signature to an existing `.sig`, `.att` or referrers tag (cosign signs a second time) | deploy |
| Delete a tag, manifest or layer | delete |

The first push of an image name makes you its owner: after that only owners, holders of manage and administrators push to it, move its tags or delete it.

## Push and pull

```shell
docker tag myapp:1.0 quader.example.com/web/docker-local/myapp:1.0     # example
docker push quader.example.com/web/docker-local/myapp:1.0
docker buildx build --platform linux/amd64,linux/arm64 --tag quader.example.com/web/docker-local/myapp:1.0 --push .
podman manifest push --all myapp quader.example.com/web/docker-local/myapp:1.0
docker pull quader.example.com/web/docker/myapp@sha256:<hex>          # by digest
```

Quader stores a manifest as sent: Docker schema 2 manifests and lists, OCI manifests and indexes, each at most 4 MiB; schema 1 is refused. Podman without `--all` sends only the index, which is refused with `MANIFEST_BLOB_UNKNOWN`. A moved tag leaves its old image pullable by digest, so a deployment pinned to a digest keeps starting. One tag per push request.

Signing tools push their signatures, attestations and SBOMs as referrers or cosign's `.sig`, `.att` and `.sbom` tags; they belong to the image and leave with it. Sign by digest with a token that may deploy ([Signatures](../security/signatures.md)).

| Class | What a client meets |
|---|---|
| Local | What you push |
| Remote | The upstream's images under their upstream names (`nginx` and `library/nginx` are one image on Docker Hub, listed as `library/nginx`, and a permission or rule written for either applies to it); a tag is asked again after the metadata period. No push or delete (`405 UNSUPPORTED`) |
| Virtual | A tag from the first local member that has it, then from the remote members in order; a digest wherever its bytes are; tags and referrers merged. `Quader-Resolved-From` names the member. A push goes to the deployment target (`405 UNSUPPORTED` without one), no delete (`405`) |

A remote lists a tag once a client pulled it; a `HEAD` is no pull. Of a multi-platform image the size counts the platforms fetched, marked **≥**.

## Kubernetes

The Docker CLI's **Configure** step has an image pull secret built from the variable, best with a service account's token that may only read:

```shell
printf '{"auths":{"%s":{"username":"quader","password":"%s"}}}' quader.example.com/web/docker "${QUADER_TOKEN}" | \
  kubectl create secret generic quader-registry --type=kubernetes.io/dockerconfigjson --from-file=.dockerconfigjson=/dev/stdin   # example
```

Name it under `imagePullSecrets`; the kubelet sends it only for images below the prefix. After the token is rotated, create the secret again.

## Delete

The Docker CLI cannot delete; `skopeo delete`, `crane delete` or `curl -X DELETE` can, with delete and the image name's ownership:

| Request | Removes |
|---|---|
| `DELETE /v2/<project>/<repository>/<name>/manifests/<tag>` | the tag; the manifest stays |
| `DELETE …/manifests/sha256:<hex>` | the manifest, its tags, referrers and signature tags, and an index's platform manifests nothing else names |
| `DELETE …/blobs/sha256:<hex>` | a layer no manifest references |

A manifest an index lists, or a layer still referenced, answers `409 DENIED`. A layer nothing references is swept after [`oci.unreferenced_blob_grace`](../reference/configuration.md#oci). An image that lost its last tag stays pullable by digest for 90 days after it lost the tag or after its last pull by digest, whichever is later, and is then removed with what only it uses. The 90 days are an administrator's setting (or [`oci.untagged_manifest_retention`](../reference/configuration.md#oci) in the values), and a repository can set its own in its settings, **Keep untagged images (days)**. Before the first sweep on an installation with many old untagged images, run the task `oci-sweep` with `{"dryRun": true}` and read its result.

## Settings

**Who:** the project's Owner, and holders of `repositories:write-config`

The key appears in every image reference, so choose one that reads well there (`docker-local`, `docker-hub`). Registry clients sign in with HTTP Basic, so [`auth.clients.basic.enabled`](../reference/configuration.md#auth) stays on. A local or virtual OCI repository has no settings of its format. A remote offers **Docker Hub** (the default), **Quay**, **GitHub (ghcr.io)** and **GitLab**, with a metadata period and a remembered "not found" of 300 seconds each and a **Largest file in bytes** of `161061273600` (150 GiB), room for a model's layer.

- **Docker Hub** gets `auth.docker.io` as a further host that receives the credential. It limits pulls per address, and every client behind Quader shares one: give the remote a Docker Hub account and access token whenever more than a few pulls an hour go through it, always for a mirror. A stale tag is checked with a `HEAD`, which costs no pull.
- **Another registry** whose token service lives on another host: **Test connection** names that host and offers **Allow**; without it pulls fail with `foreign_host_denied`.
- **Platforms** (default `linux/amd64`, `linux/arm64`, empty is every platform): what the remote downloads ahead of a multi-platform tag a client asked about, and what a mirror copies. Each platform manifest is a pull at Docker Hub; untick **Start the download when a version is asked for** when the allowance is tight.
- **Tags to mirror** (`latest`) and **Tags never mirrored**, read in the mode **Mirror** ([Mirror](../administer/remote-repositories.md#mirror)). Docker Hub and ghcr.io offer no catalog, so a mirror reads the exact names of **Mirror only these packages**. A mirror of Docker Hub needs patterns that start with a literal part, or a storage limit.

Every manifest and layer is stored only when its digest matches, else `502`.

## Models

An OCI repository stores models as it stores images: Docker Model Runner's models, ModelPack (`modctl`, `docker model package --format cncf`), KitOps ModelKits and ORAS artifacts. A model is no image: it gets no image scan and grades **N/A · Not an image**; its files are still checked for malware.

![A Docker model's version page: its parameters, quantization, format and architecture beside the size, its files named by their roles](../shots/oci-model-version.light.png)

| Where | What a model shows |
|---|---|
| Lists | the badge **Model** after its name |
| The facts line of a version | parameters, quantization, format and architecture, as the model's config names them |
| Details | every other fact: context size, precision, capabilities, name, family, version, vendor, created |
| Files | each file by the path its layer names, else by its role (**Weights (GGUF)**, **License**); its digest behind the checksums button |

The facts are read from the model's config: a person whose access excludes the blobs (`**/_blobs/**`) sees the kind and the files, not the facts.

**Set up client** lists four model clients after Docker, Podman and Helm; a version's commands offer only those that read its packaging:

| Client | Sign in | Pull, push (example) | Offered for |
|---|---|---|---|
| Docker Model Runner (`docker model`, `dmr`), v1.2.11 or later | `docker login`, as above | `docker model pull quader.example.com/web/models/mymodel:1.0`; `docker model package --gguf "$PWD/model.gguf" --push …` | Docker models, ModelPack |
| modctl | `modctl login --authfile /dev/stdin <host>`, the token in a credentials document | `modctl pull …`; `modctl build -f Modelfile -t … .` then `modctl push …` | ModelPack |
| KitOps (`kit`) | `kit login <host> --password-stdin` | `kit pull …` and `kit unpack … -d ./model`; `kit pack . -t …` then `kit push …` | ModelKits |
| ORAS | `oras login <host> --password-stdin` | `oras pull …`; `oras push … ./model.gguf` | any other artifact: ORAS files, signatures, SBOMs, attestations |

Model Runner reads `~/.docker/config.json` whatever `DOCKER_CONFIG` says. An older Model Runner refuses the sign-in of a Quader on a private network. Every Model Runner speaks plain HTTP to a registry named `localhost` or `*.local`: name Quader by another host name it is served under. Its mirror of Docker Hub's `ai/` models is a host bound to a Docker Hub remote ([below](#a-docker-engine-mirror-on-a-bound-host)): `export MODEL_RUNNER_REGISTRY_MIRRORS=https://mirror.example.com`.

## Build caches, WebAssembly

| Artifact | Shown as | Client |
|---|---|---|
| Buildx cache | **Build cache**, not scanned | `docker buildx` |
| WebAssembly | **WebAssembly** | `wkg` |

## A Docker Engine mirror on a bound host

A Docker Engine pulls Docker Hub images through `registry-mirrors`, at the root of a host. Bind a host of its own to one repository, a remote of Docker Hub or a virtual over one, on an endpoint ([Endpoints](../operate/endpoints.md)), give it a certificate the engines trust, and point them at it:

```yaml
endpoints:                    # values of the chart, example
  default:
    hosts: [quader.example.com, mirror.example.com]
    hostRoots: {mirror.example.com: web/docker-hub}
```

```json
{ "registry-mirrors": ["https://mirror.example.com"] }
```

On the bound host `/v2/<name>/…` is that repository with the name as sent. Whether an engine sends its `docker login` credential to a mirror is not verified; a repository anonymous readers may read needs none. A Bastion whose address is the bound host serves the mirror the same way ([Bastion](../bastion/set-up-a-bastion.md#a-docker-engine-mirror-through-a-bastion)).

## Not available

- An endpoint with exposure rules serves no images; a Bastion does, at its own address.
- No search: `/v2/_catalog` lists names only.
- No retention of untagged manifests; mirrors copy no referrers but signatures and attestations, and no index inside an index.
- A local repository keeps no `sha256-<digest>` fallback tags of the older referrers scheme; use the referrers API.
