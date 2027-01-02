# Terraform and OpenTofu

Publish and install modules and providers with Terraform and OpenTofu, cache public registries' providers, serve all behind one address, and rotate a repository's signing key.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the modules and providers you publish, each provider version signed with the repository's own key | by a host your operator binds to the repository: `<host>/<namespace>/<name>/<system>`, `<host>/<namespace>/<type>` |
| Remote | the providers of a public registry, each version verified before it is fetched | through the network mirror of the CLI configuration; the provider keeps its address, such as `registry.terraform.io/hashicorp/null` |
| Virtual | one address for a team's modules and providers: those of its members, in their order | as a local repository by its bound host, and as a remote through its network mirror |

**Set up client** shows both clients' snippets for the repository.

![Set up client of a Terraform repository bound to a host: the host as its address, the client, the token and the step Configure with the host's token variable](../shots/setup-terraform.light.webp)

## Configure the client

A module's or a provider's address starts with its registry's host, whose root the clients ask where the registry is. A local Terraform repository therefore answers on a host the installation binds to it (`endpoints.<name>.hostRoots` of the values). One host serves one repository; **Set up client** names it, or says that none is bound yet. Terraform 1.5 and later and OpenTofu 1.6 and later are supported.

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

A host with a port takes no variable; **Set up client** then shows the `credentials` block for `~/.terraformrc` or `~/.tofurc`. Other modules and providers, such as `hashicorp/aws`, still come from their own registries; a local repository's guide names the project's virtual repository for them.

Where the host offers it, let the client log in through the browser ([From a command-line tool](../use/access-tokens.md#from-a-command-line-tool-through-the-browser)):

```sh
mkdir -p ~/.terraform.d                    # Terraform saves the token only into an existing directory
terraform login tf.nordwind-logistik.de    # example; tofu login likewise
```

When the token has run out, `init` finds no modules or providers at the host of a repository that is not public, as without a token; at a public one it is refused with `401`. Log in again, or set a new token: it replaces the old one.

## Install and publish

`terraform init` (`tofu init`) gets a provider as the zip of your platform with its `SHA256SUMS` and Quader's signature, checks both and prints the key ID. `.terraform.lock.hcl` records the `zh:` hash of every platform and the `h1:` hash of the one installed; commit it.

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
| An archive without a configuration file at its root, a name that leaves the archive | `422 terraform_invalid_archive` |
| An archive with a symbolic link | the same; pack the files instead: `tar -h`, `zip` without `-y` |

Installing needs read, publishing deploy. A module version's page shows its archive, read when stored; `.tf` files are parsed, never run. A module with provisioners says in [the line under the links](../use/packages.md#a-versions-page) that applying it runs commands.

| Tab | Shows | Address |
|---|---|---|
| README | the root's `README.md`, `.markdown`, `.txt` or `README`, up to 64 KiB | — |
| Inputs | `required_version`, the `variable` and `output` blocks as written | `?tab=inputs` |
| Submodules | each `modules/<name>`: README, inputs, outputs, its `//modules/<name>` | `?tab=submodules&doc=modules/<name>` |
| Examples | each `examples/<name>`, the same | `?tab=examples&doc=examples/<name>` |

Only `.tf` files directly in a folder are read, 4 MiB a version; a skipped file is named.

![The tab Inputs of a module version](../shots/terraform-inputs.light.webp)

![A submodule's README with its path //modules/vpc](../shots/terraform-submodule.light.webp)

The version's **Details** list a provider's platforms with their file and the key ID of Quader's signature; a file's `zh:` and `h1:` hashes open from the button beside it.

## A provider's documentation

Publish the provider's `docs/` folder with the version for the tab **Documentation**: an index by kind and subcategory, a page per document.

```sh
tfplugindocs generate
tar -czf dist/terraform-provider-inventory_0.3.0_docs.tar.gz docs   # example
```

Without `docs/`, the legacy `website/docs/` is read.

![The tab Documentation of a provider version: the overview, a guide, resources by subcategory, a data source and a function](../shots/terraform-provider-docs.light.webp)

| What happens | Answer |
|---|---|
| A link, an absolute name or `..` in the archive, or no page | `422 terraform_invalid_docs`, nothing published |
| More than 64 MiB, 10,000 entries or 5,000 pages | `413` |
| The version again with another archive or none | `409 terraform_version_exists` |
| An OpenTofu Registry remote | Fetches the pages with their licence; a partial set says so |
| A Terraform Registry remote | None: its terms forbid copies |

Only a reader of the wiki sees the tab and finds a provider by a resource's name (`aws_s3_bucket` finds `hashicorp/aws`).

## A remote repository: providers of a public registry

Create a remote and pick **Terraform Registry** or **OpenTofu Registry**, then point the clients at the remote's mirror:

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

`required_providers` stays unchanged. Quader verifies a version's `SHA256SUMS` with the registry's keys and each zip against it before keeping the zip, which stays after the registry drops the version; **Signatures** lists the registry's signature.

A remote's bound host also serves the registry's modules, always as Quader's copy of the source, fetched once; the remote's token goes
only to the registry's host. A repository's symbolic links are stored as the files they name. [Module sources of a Terraform remote](terraform-module-sources.md) lists the sources and their keys.

| What happens | Why | What to do |
|---|---|---|
| `init` still asks the public registry | the file the client reads has no `provider_installation` block | append the snippet's block to that file |
| `401` from the mirror | no `credentials` block with a valid token for the mirror's host | write the block again as the snippet spells it |
| `404` for a provider | its hostname is not the remote's registry | install it through a `direct` block or a remote of its registry |
| `502 terraform_upstream_unverified` | the registry's release did not verify; nothing is stored | pin another version, tell your administrator |
| `507 quota_exceeded`, `503 object_store_unavailable` for a module | the object store is full or cannot be reached, and the address of the module's source could not be stored | tell your administrator; retry a `503` |
| `502 terraform_module_source_refused` | Quader does not fetch the module's source, or the source refused it | see [Module sources](terraform-module-sources.md) |

## A virtual repository: one address for a team's modules and providers

Create a virtual repository, add its members (the team's local repositories first, then the remotes of public registries) and choose the local repository that takes publishes. Your operator binds a host to it, as to a local one: the clients install modules and local members' providers by that host, public registries' providers through its network mirror.

| What you see | Where it comes from |
|---|---|
| A module's or a provider's versions | every member that holds the module or provider, merged |
| One version | the first member that holds it, local members before remotes, with that member's files, checksums, signature and key |
| A provider of a public registry through the mirror | the remote member of that registry |
| A local member's provider through the mirror | only under the host bound to the virtual repository or to that member |

A virtual repository has no key of its own: `init` prints the key ID of the member a provider version came from. A namespace or name a member claims is that member's alone inside it, and a local member claims a name with its first version: another member cannot slip in a module or provider of the same name.

## The signing key

Every local repository has its own key: ECDSA P-256, generated when the repository is created. Quader signs each provider version's `SHA256SUMS` with it; an uploaded signature of the publisher is kept and judged on the **Signatures** tab. The **Details** tab lists the keys with their state, each key's fingerprint and key ID behind its button, and offers the public key, also at `<repository address>signing-key.asc`.

![The key rotation of a Terraform repository: the next key beside the primary key, three provider versions left to sign](../shots/terraform-key-rotation.light.webp)

**Who:** whoever has manage on the repository; the section **Key rotation** below the keys is folded and shown to no one else

1. After a recent sign-in, **Generate a next key**, or **Import a key**: an armored secret key, ECDSA (P-256, P-384 or P-521) or RSA of 3072 bits or more, with its passphrase if it has one. Quader seals it and never shows it again. A key Quader held before, retired or not, is refused.
2. A job signs every stored provider version with the next key; the jobs screen shows its progress. Meanwhile every new version is signed with both keys, and the key file serves both. If the job stopped, **Sign every version with the next key** starts it again.
3. **Promote the next key** once it has signed every version. The old key is retired, and its private key is erased.

Terraform and OpenTofu trust the key the download answer names, so the next `init` installs as before and prints the new key ID; lock files keep their hashes. **Remove the next key** drops it before a promotion, with its signatures.

**Rebuild all indexes** in the section **Indexes** of a local repository's settings (with manage, also `POST …/reindex` of the [API](../reference/api.md#repositories)) rebuilds the records of modules and provider versions from the stored files, READMEs and documentation included. A provider version comes back only when its `SHA256SUMS` matches its zips and verifies under a key of the repository; the current key signs it where it has not.
