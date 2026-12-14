# Terraform and OpenTofu

Publish and install modules and providers with Terraform and OpenTofu, cache public registries' providers, serve all behind one address, and rotate a repository's signing key.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the modules and providers you publish, each provider version signed with the repository's own key | by a host your operator binds to the repository: `<host>/<namespace>/<name>/<system>`, `<host>/<namespace>/<type>` |
| Remote | the providers of a public registry, each version verified before it is fetched | through the network mirror of the CLI configuration; the provider keeps its address, such as `registry.terraform.io/hashicorp/null` |
| Virtual | one address for a team's modules and providers: those of its members, in their order | as a local repository by its bound host, and as a remote through its network mirror |

**Set up client** renders the snippets of both clients for the repository you look at.

![Set up client of a Terraform repository bound to a host: the host as its address, the client, the token and the step Configure with the host's token variable](../shots/setup-terraform.light.png)

## Configure the client

A module's or a provider's address starts with the host of its registry, and the clients ask that host's root where the registry is. A local Terraform repository therefore answers on a host the installation binds to it (`endpoints.<name>.hostRoots` of the installation's values). One host serves one repository; **Set up client** names it, or says that none is bound yet. Terraform 1.5 and later and OpenTofu 1.6 and later are supported; Terraform 1.5.7, the newest Terraform and the newest OpenTofu are tested.

The clients read the token of a host from the variable `TF_TOKEN_<host>`: dots become `_` and hyphens `__`.

```sh
# example: the host tf.nordwind-logistik.de
export TF_TOKEN_tf_nordwind__logistik_de="${QUADER_TOKEN}"
```

```hcl
module "network" {
  source  = "tf.nordwind-logistik.de/acme/network/aws"
  version = "~> 1.2"
}

terraform {
  required_providers {
    inventory = {
      source  = "tf.nordwind-logistik.de/acme/inventory"
      version = "0.3.0"
    }
  }
}
```

A host with a port takes no variable; **Set up client** then shows the `credentials` block a shell appends to `~/.terraformrc` or `~/.tofurc`. In a CI job, the job's snippet exports the variable after the token exchange.

Or let the client log in through the browser ([From a command-line tool](../use/access-tokens.md#from-a-command-line-tool-through-the-browser)):

```sh
mkdir -p ~/.terraform.d                    # Terraform saves the token only into an existing directory
terraform login tf.nordwind-logistik.de    # example; tofu login likewise
```

## Install and publish

`terraform init` (`tofu init`) asks the registry for the versions, picks the newest the constraint allows and fetches it. A provider comes as the zip of your platform with its `SHA256SUMS` and Quader's signature. The client checks both and prints the key ID beside the provider. `.terraform.lock.hcl` records the `zh:` hash of every platform and the `h1:` hash of the one installed; commit it.

```sh
tar -czf network.tar.gz -C ./network .
curl -fsS -H "Authorization: Bearer ${QUADER_TOKEN}" -T network.tar.gz \
  "https://quader.example.com/api/terraform/infra/tf-local/upload/modules/acme/network/aws/1.2.0"   # example
```

A provider version is uploaded in one multipart `PUT` to `…/upload/providers/<namespace>/<type>/<version>`: the zip of every platform, the manifest and, where the release has them, its `SHA256SUMS` and signature. **Set up client** shows the loop over a goreleaser `dist` directory. Quader writes and signs the version's `SHA256SUMS` itself.

| What happens | Answer |
|---|---|
| The same bytes again | `200`, nothing changes |
| Other bytes under a stored version | `409 terraform_version_exists` |
| The number of a deleted version | `409 terraform_version_deleted`, for good |
| An archive without a configuration file at its root, a link, a name that leaves the archive | `422 terraform_invalid_archive` |

Installing needs read, publishing deploy. A module's page shows the README at the root of its archive (`README.md`, else `README.markdown`, `README.txt` or `README`), up to 64 KiB. A module without one has no README tab. Its submodules (`modules/<name>/`) and examples (`examples/<name>/`) that carry a README have the tabs **Submodules** and **Examples**: each lists them with the path a configuration writes after the module's source (`//modules/<name>`) and opens one with its README.

| Tab | Shows | Address of a view |
|---|---|---|
| README | the README at the module's root | — |
| Submodules | each `modules/<name>` with a README, at most 64 views per version | `?tab=submodules&doc=modules/<name>` |
| Examples | each `examples/<name>` with a README | `?tab=examples&doc=examples/<name>` |

![The tab Submodules of a module version: a submodule's README with the path //modules/vpc](../shots/terraform-submodule.light.png)

The version's **Details** list a provider's platforms with their `zh:` and `h1:` hashes and the key ID of Quader's signature.

## A provider's documentation

Publish the provider's `docs/` folder with the version, and its page gets the tab **Documentation**: an index by kind and subcategory, and a page per document.

```sh
tfplugindocs generate
tar -czf dist/terraform-provider-inventory_0.3.0_docs.tar.gz docs   # example
```

**Set up client** sends it with the zips; without `docs/`, the legacy `website/docs/` is read.

![The tab Documentation of a provider version: the overview, a guide, resources by subcategory, a data source and a function](../shots/terraform-provider-docs.light.png)

| What happens | Answer |
|---|---|
| A link, an absolute name or `..` in the archive, or no page | `422 terraform_invalid_docs`, nothing published |
| More than 64 MiB, 10,000 entries or 5,000 pages | `413` |
| The version again with another archive or none | `409 terraform_version_exists` |

The documentation belongs to the repository's wiki: whoever may not read the wiki sees no tab.

## A remote repository: providers of a public registry

Create a remote and pick **Terraform Registry** or **OpenTofu Registry**; the form shows the Terraform Registry's terms beside it. Then point the clients at the remote's mirror:

```shell
cat >>~/.terraformrc <<EOF
provider_installation {
  network_mirror {
    url = "https://quader.example.com/api/terraform/infra/terraform-registry/mirror/v1/"
  }
}
credentials "quader.example.com" {
  token = "${QUADER_TOKEN}"
}
EOF
```

A configuration's `required_providers` stays unchanged. Before a version's first zip is fetched, Quader verifies the signature over its `SHA256SUMS` with the keys the registry names, and the zip against its line; **Signatures** lists it as the registry's. A version that fails answers `502 terraform_upstream_unverified` and stores nothing. A zip is fetched once and kept after the registry drops the version.

The remote's own token, if it has one, goes to the registry's host only, never to the hosts the zips are downloaded from.

A remote also serves the registry's modules by its bound host (`source = "<host>/<namespace>/<name>/<system>"` with a `version`). A module kept in a GitHub repository, or in its subdirectory, is fetched once from GitHub, stored, and shown with its README (for a subdirectory, that directory's README); a module kept anywhere else is fetched by the client itself, past Quader.

| What happens | Why | What to do |
|---|---|---|
| `init` still asks the public registry | the CLI configuration has no `provider_installation` block, or the client reads another file | append the snippet's block to the file the client reads |
| `401` from the mirror | no `credentials` block with a valid token for the mirror's host | write the block again as the snippet spells it |
| `404` for a provider | its hostname is not the remote's registry | install it through a `direct` block or a remote of its registry |
| `502 terraform_upstream_unverified` | the registry's release did not verify | pin another version and tell your administrator |

## A virtual repository: one address for a team's modules and providers

Create a virtual repository, add its members (the team's local repositories first, then the remotes of public registries) and choose the local repository that takes publishes. Your operator binds a host to the virtual repository, as to a local one; the clients then install every member's modules and the local members' providers by that host, and the public registries' providers through its network mirror.

| What you see | Where it comes from |
|---|---|
| A module's or a provider's versions | every member that holds the module or provider, merged |
| One version | the first member that holds it, local members before remotes; its archive or zips, its checksums, its signature and its key are that member's |
| A provider of a public registry through the mirror | the remote member of that registry |
| A local member's provider through the mirror | only under the host bound to the virtual repository or to that member |
| A publish | the repository chosen to take publishes |

A virtual repository has no key of its own: `init` prints the key ID of the member a provider version came from. A namespace a member claims keeps that namespace's modules and providers to that member inside the virtual repository, so another member cannot slip in a module of the same name. A first version of a name in a local member asks whether a remote member already serves it and claims that name for its member, so another member's version of that name is not served through the virtual repository.

## The signing key

Every local repository has its own key: RSA, generated when the repository is created. Quader signs each provider version's `SHA256SUMS` with it; an uploaded signature of the publisher is kept and judged on the **Signatures** tab. The **Details** tab lists the keys with fingerprint, key ID, state and creation, and offers the public key, also at `<repository address>signing-key.asc`.

![The key rotation of a Terraform repository: the next key beside the primary key, three provider versions left to sign](../shots/terraform-key-rotation.light.png)

**Who:** whoever has manage on the repository; the section **Key rotation** below the keys is folded and shown to no one else

1. **Generate a next key**, or **Import a key**: an armored RSA secret key of 3072 bits or more, with its passphrase if it has one. Quader seals it and never shows it again. A key Quader has held before is refused, also a retired one.
2. A job signs every stored provider version with the next key; the jobs screen shows its progress. Meanwhile every new version is signed with both keys, and the key file serves both. If the job stopped, **Sign every version with the next key** starts it again.
3. **Promote the next key** once it has signed every version. The old key is retired, and its private key is erased.

Terraform and OpenTofu trust the key the download answer names, so the next `init` installs as before and prints the new key ID; lock files keep their hashes. Only a script that compares the printed key ID needs the new one. **Remove the next key** drops it before a promotion, with its signatures.

A reindex (`POST …/reindex` in the [API](../reference/api.md#repositories), with manage) rebuilds Quader's records of the modules and provider versions from the stored files, with each module's README and each provider's documentation. A provider version comes back only when its stored `SHA256SUMS` matches the zips and its signature verifies under one of the repository's keys; it also gets the current key's signature where that is missing.

## Not available

- A state backend: keep the state in a bucket of its own.
- A reindex from the repository's page: use the API.
- The inputs and outputs of a module as a table: read them in its README.
- A search by a resource's name: open the provider's **Documentation**.
