# Terraform and OpenTofu

Install and publish Terraform modules and providers with Terraform and OpenTofu, and rotate the key that signs a repository's providers.

![Set up client of a Terraform repository bound to a host: the host as its address, the client, the token and the step Configure with the host's token variable](../shots/setup-terraform.light.png)

## Configure the client

A module's or a provider's address starts with the host of its registry, so a local Terraform repository answers on a host the installation binds to it. One host serves one repository; **Set up client** names it, or says that none is bound yet. Terraform 1.5 and later and OpenTofu 1.6 and later are supported; Terraform 1.5.7, the newest Terraform and the newest OpenTofu are tested.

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

## Install and publish

`terraform init` (`tofu init`) asks the registry for the versions, picks the newest the constraint allows and fetches it. A provider comes as the zip of your platform with its `SHA256SUMS` and Quader's signature. The client checks both and prints the key ID beside the provider. `.terraform.lock.hcl` records the zips' hashes; commit it.

```sh
tar -czf network.tar.gz -C ./network .
curl -fsS -H "Authorization: Bearer ${QUADER_TOKEN}" -T network.tar.gz \
  "https://quader.example.com/api/terraform/infra/tf-local/upload/modules/acme/network/aws/1.2.0"   # example
```

A provider version is uploaded in one multipart `PUT` to `…/upload/providers/<namespace>/<type>/<version>`: the zip of every platform, the manifest and, where the release has them, its `SHA256SUMS` and signature. **Set up client** shows the loop over a goreleaser `dist` directory.

| What happens | Answer |
|---|---|
| The same bytes again | `200`, nothing changes |
| Other bytes under a stored version | `409 terraform_version_exists` |
| The number of a deleted version | `409 terraform_version_deleted`, for good |
| An archive without a configuration file at its root, a link, a name that leaves the archive | `422 terraform_invalid_archive` |

Installing needs read, publishing deploy. The version's page lists a provider's platforms with their `zh:` and `h1:` hashes and the key ID of Quader's signature.

## The signing key

Every local repository has its own key: RSA, generated when the repository is created. Quader signs each provider version's `SHA256SUMS` with it; an uploaded signature of the publisher is kept and judged on the **Signatures** tab. The **Details** tab lists the keys with fingerprint, key ID, state and creation, and offers the public key, also at `<repository address>signing-key.asc`.

![The key rotation of a Terraform repository: the next key beside the primary key, three provider versions left to sign](../shots/terraform-key-rotation.light.png)

**Who:** whoever has manage on the repository; the section **Key rotation** below the keys is folded and shown to no one else

1. **Generate a next key**, or **Import a key**: an armored RSA secret key of 3072 bits or more, with its passphrase if it has one. Quader seals it and never shows it again. A key Quader has held before is refused, also a retired one.
2. A job signs every stored provider version with the next key; the jobs screen shows its progress. Meanwhile every new version is signed with both keys, and the key file serves both. If the job stopped, **Sign every version with the next key** starts it again.
3. **Promote the next key** once it has signed every version. The old key is retired, and its private key is erased.

From then on every download answer names the new key. Terraform and OpenTofu trust the key the answer names, so the next `init` installs as before and prints the new key ID; lock files keep their hashes. Only a script that compares the printed key ID needs the new one. **Remove the next key** drops it before a promotion, with its signatures.

A reindex (`POST …/reindex` in the [API](../reference/api.md#repositories), with manage) rebuilds Quader's records of the modules and provider versions from the stored files. A provider version comes back only when its stored `SHA256SUMS` matches the zips and its signature verifies under one of the repository's keys. It also gets the current key's signature where that is missing, such as for a version restored from the trash after a promotion.

## Not available

- `terraform login` and `tofu login`: use the token variable.
- A state backend: keep the state in a bucket of its own.
- A reindex from the repository's page: use the API.
