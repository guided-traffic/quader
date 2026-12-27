# Module sources of a Terraform remote

Let a Terraform remote fetch a registry's modules from Git over SSH, S3, Cloud Storage, Mercurial and HTTP, with the keys each source needs.

## Where a module comes from

A registry names each module version's source; the client never fetches it. The remote's bound host serves the module as Quader's copy
of the source, fetched once and served from then on without the source.

| Source the registry names | Fetched | Needs |
|---|---|---|
| GitHub at a ref | GitHub's archive | nothing |
| HTTPS `.tar.gz`, `.tgz`, `.zip`, `.tar.xz`, `.tar.bz2`, `?archive=` | the archive | its host under **Further hosts** |
| `git::https://…`, `bitbucket.org/…`, SSH of GitHub, GitLab or Bitbucket | the ref's tree, over HTTPS | its host under **Further hosts**; for a private repository with **Receives the credential** |
| `git::ssh://…`, `git@host:path` of another host | the ref's tree, over SSH | the host's key and an SSH key |
| `s3::…` | the object | its host under **Further hosts**; an S3 key for a private bucket |
| `gcs::…` | the object | `www.googleapis.com` under **Further hosts**; a service account key for a private bucket |
| `hg::…` | the server's archive of the revision | its host under **Further hosts**; archives turned on at the server |
| `http://…` | as over HTTPS, unencrypted | `checksum=` in the address; the version's page says **Fetched unencrypted** |
| `file::`, a local path, `oci::`, a single `.gz` | nothing | |

The remote's own token goes only to the registry's host and to further hosts that receive the credential.

**Well-known module sources**, under **Further hosts** in **Upstream details**, adds a source's hosts in one click:

| Button | Adds |
|---|---|
| GitHub | `github.com`, `codeload.github.com` (both registries' presets have them) |
| GitLab | `gitlab.com` |
| Bitbucket | `bitbucket.org` |
| Amazon S3, Amazon S3 China | `*.s3.*.amazonaws.com` and `s3.*.amazonaws.com`, or the same with `amazonaws.com.cn` |
| Google Cloud Storage | `www.googleapis.com`, `storage.googleapis.com` |

## Give the remote its keys

![Access to module sources in the Upstream details of a new Terraform remote: the SSH key, the host keys, the S3 key and the service account key, each key with the list of what it may read](../shots/terraform-module-sources.light.webp)

1. **New repository** › **One repository** › **Terraform** › **Remote**, or the settings of a remote; open **Upstream details**.
2. Fill in **Access to module sources**:

| Field | Value |
|---|---|
| SSH private key | a key without a passphrase, best Ed25519; an RSA key needs at least 2048 bits. Used only for the hosts below it |
| SSH host keys | one line per host, as `ssh-keyscan -t ed25519 git.example.com` prints it *(example)*; no other host is trusted |
| S3 access key ID, S3 secret access key | a key that reads only the module buckets |
| Google service account key | the JSON key of a service account that reads only the module buckets |

3. **Create repository** or **Save changes**. Each key is stored encrypted and never shown again; **Remove the stored …** deletes it.
   Without a key, a source is fetched anonymously.

## Limit what a key reads

The registry decides which repository, bucket or object a module comes from. Without a limit a key reads everything its own rights
allow. Under **Access to module sources**, each key takes a list, one entry per line:

| Field | An entry *(example)* | A source that is not listed |
|---|---|---|
| Repositories the SSH key may read | `git.example.com/platform`, or `git.example.com:2222/platform/network` | refused |
| Buckets the S3 key may read | `acme-modules`, or `acme-modules/network` | fetched without the key, as a public object |
| Buckets the service account may read | as for S3 | as for S3 |

An entry names everything below it: `acme-modules` is the whole bucket, but not the bucket `acme-modules-old`. An empty list sets no
limit. The host of an SSH entry must be one of the **SSH host keys**. A module version Quader already stored stays available.

## When a key is asked for again

A stored key is asked for again, in the same save, when the remote changes what it is used for:

| You change | Type again, or remove |
|---|---|
| the remote's URL | every stored key |
| **SSH host keys**: another host | the SSH private key |
| **Further hosts**: a host of Amazon S3, or one that receives the credential | the S3 secret access key |
| **Further hosts**: a host of Google Cloud Storage | the Google service account key |
| the list of a key: an entry more, or no entry left | that key |

## Good to know

A credential in the module's own address, such as `https://user:password@…` or `?sshkey=`, is used for that one download and stored
nowhere; the stored answer, the logs and an error name the address without it. A version already stored is served without it.
An address may work for a short time only. When it is refused, Quader asks the registry for a new one and tries that once.
SSH goes through no outbound proxy.

| What happens | Why | What to do |
|---|---|---|
| `502 terraform_module_source_refused` | Quader does not fetch the source, or the source refused it (a private source, a Mercurial server without archives) | add the key above, or the source to the key's list; pin another version, or publish the module |
| `502 upstream_ssh_host_key_refused` | the SSH host showed another key than the one entered | check the host's key; enter the new one if the host changed it |
| `502` with "only with SHA-1" | the SSH host is too old: it signs, or takes an RSA key, only with SHA-1 | use an Ed25519 key, update the host, or fetch over HTTPS |
| `502 foreign_host_denied` | the source's host is no further host, or an SSH host has no key entered | add the host |
