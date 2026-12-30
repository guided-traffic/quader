# What a Bastion is

A Bastion (in full: Bastion by Quader) is a read-only, internet-facing cache of your installation that serves packages to clients outside your network.

```mermaid
flowchart LR
  accTitle: Main installation, Bastion and visitors
  accDescr: Clients and visitors on the internet reach the Bastion through its own ingress. The Bastion serves from its cache and asks the main installation, over HTTPS with its own token, whether each caller may read. The main installation never connects to the Bastion.
  C["Clients and visitors<br/>on the internet"] -->|HTTPS| B["Bastion<br/>no database, no sign-in"]
  B -->|"may this caller read?<br/>its own token, port 443"| M["Main installation<br/>repositories, permissions, audit"]
  B -.- S["Its cache:<br/>a volume or a bucket"]
  B -.- V["Its own Valkey,<br/>optional"]
```

## The two sides

A Bastion is a program of its own, `quader-bastion`, without the main installation's code. Its image `guidedtraffic/quader-bastion`
holds that program and nothing else; its chart `quader-bastion` installs it in a namespace or cluster of its own. It holds no repository list and no permission: for every read it asks the main installation, with the caller's own
token, whether the caller may read, and serves the bytes from its cache when the answer is yes.

| | Main installation | Bastion |
|---|---|---|
| Holds | Repositories, permissions, tokens, the audit trail | A cache of artifacts and metadata, short-lived answers of the main installation |
| Serves | Everything | Reads of every format; optionally a [web interface for visitors](web-interface.md) |
| Sign-in | Every method | None: the caller's personal, service-account or CI token |
| Needs | PostgreSQL, the object store | The main installation, a cache volume or bucket, optionally a Valkey of its own |
| Reachable from | Your network and your endpoints | The internet, through its own ingress |

It serves the package paths (`/api/<format>/<repository>/…`), the raw files (`/files/<repository>/…`) and the container registry at the
root of its address, so an image is `<Bastion host>/<project>/<repository>/<image>:<tag>`. A write is refused with `403`; every other
path answers `404`.

The Bastion's own credential is a token of the type `bst` (`qdr_bst_…`) of a registration on the main installation. It lets the
Bastion check callers, read the feed of revocations and report downloads; it reads no package and changes nothing. A registration is a
principal `bastion:<name>` without policy, role or group.

## What a client names

A client names the Bastion's address where it would name the main installation's; **Set up client** renders the snippets
([Install through a Bastion](../formats/client-setup.md#install-through-a-bastion)). For a Bastion at `https://packages.example.com` and
the project `web` *(examples)*:

| Client | What it names |
|---|---|
| npm, pnpm, Yarn | `https://packages.example.com/api/npm/web/npm-all/` |
| `dotnet`, `nuget` | `https://packages.example.com/api/nuget/web/nuget-all/v3/index.json` |
| Docker, Podman, Kubernetes | `packages.example.com/web/docker-local/myapp:1.0` |
| APT | `https://packages.example.com/api/deb/web/apt/`, its key `signing-key.asc` through the Bastion; a source with the directory `./` works as at the main installation |
| `ansible-galaxy` | `https://packages.example.com/api/ansible/web/galaxy/` |
| freshclam | `PrivateMirror https://packages.example.com/api/clamav/upstream/clamav` |
| `huggingface_hub`, `hf` | `HF_ENDPOINT=https://packages.example.com/api/huggingface/web/hf-models`; a file read by Xet is served through the Bastion too |

Signed content passes unchanged: APT checks the release files with the repository's key, an image client each layer and manifest by
its digest.

## Logging a client in at a Bastion

A login that hands over an [access token](../use/access-tokens.md) works at a Bastion. One that opens the browser or writes does not, on
any installation. Create the token in the installation's web interface, or ask someone who can reach it for one.

| Login | At a Bastion | What to do |
|---|---|---|
| `docker login`, `podman login`, `helm registry login` | Works | Any user name, the token as the password |
| `conan remote login` | Works | The same |
| `hf auth login --token` | Works | [Pass the token](../formats/hugging-face.md#configure-the-client) |
| `cargo login` | Works: it only stores the token | Paste the token |
| `npm login`, `pnpm login`, `yarn npm login`, with `--auth-type=legacy` too | `403`; so does `npm logout`, which revokes nothing there | Put the token into [the client's configuration](../formats/npm.md#configure-the-client) |
| `terraform login`, `tofu login` | Finds no login at the address | Set [`TF_TOKEN_<host>`](../formats/terraform.md#configure-the-client) for the Bastion's host |
| `gem signin` | `403`, as on the main installation | Put the token into [Bundler's configuration](../formats/rubygems.md#configure-the-client) |
| Another tool's [device login](../use/access-tokens.md#from-a-command-line-tool-through-the-browser) | `404` | Give the tool the token |

## What it distributes

A Bastion serves only what two people chose: an administrator allows a project on its card, and the project's Owner ticks the Bastion
in a repository's **Settings › Visibility** ([Choose what it distributes](set-up-a-bastion.md#choose-what-it-distributes)). Any other
repository answers as one that does not exist, to an administrator's token too. A virtual repository serves only its members that are
distributed there as well.

## What it does not do

- It accepts no upload: publish, push and delete on the main installation. Its answers name nothing of the main installation, not even
  where to publish.
- A new version reaches its cache after the metadata period
  ([`bastion.cache.metadata_revalidate_after`](../reference/configuration.md#bastion)); a deleted or blocked package, a revoked token
  and a repository made private reach it through the feed within seconds.
- An anonymous client never makes a remote repository fetch from its upstream ([Limits and blocking](limits-and-blocking.md#anonymous-clients-and-remote-repositories)).
- Downloads it serves from its cache count in the main installation's download counts and audit trail, reported in batches.
- A ClamAV installation admitted by its client certificate alone cannot update through it; a token or a public `upstream/clamav` can.
