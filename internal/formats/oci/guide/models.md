A repository holds models as it holds images. Quader knows a model by its config or by the type of its manifest, never by its files; a model's page shows its facts (parameters, quantisation, format, architecture) and names its files by their paths.

| Packaging | Made by | Pulled by |
|---|---|---|
| Docker model | `docker model package` | Model Runner (`docker model`, or `dmr` without Docker) |
| ModelPack | `modctl build`, `docker model package --format cncf` | Model Runner, `modctl` |
| ModelKit | `kit pack` | `kit` |
| Another artifact | `oras push` | `oras` |

A model has no image config, so `docker pull` and `podman pull` do not fetch it, and a model's page offers the clients of its packaging only.

### Model Runner

Use Model Runner v1.2.11 or later. Earlier versions refuse a token endpoint on `localhost` or on a private address, so they cannot sign in to a Quader inside a company network, not even to read a public repository.

Model Runner speaks plain HTTP to a registry named `localhost` or ending in `.local`. Name Quader by a host name it is served under, the one in the commands here or another your administrator configured, never by `localhost`.

A remote repository of Docker Hub can be Model Runner's mirror of Docker Hub's models (`ai/smollm2`) once an administrator binds a host to it: set `MODEL_RUNNER_REGISTRY_MIRRORS=https://<host>` where Model Runner runs, before it starts. Only a bound host serves the registry at its root, which is where Model Runner asks a mirror.

### Scanning

A model is not an image: the vulnerability scanning does not read it as one and gives it no grade. The malware scanning reads every file of a model, with its check of model files beside ClamAV.
