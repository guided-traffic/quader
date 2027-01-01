# Conda

Install conda packages with conda, mamba, micromamba and pixi, publish your own, and cache conda-forge, bioconda and Anaconda's channels.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the packages you publish, each in its subdir (`noarch`, `linux-64`, `osx-arm64`, `win-64` …) | a channel in `~/.condarc` or a workspace's `pixi.toml` |
| Remote | an upstream channel such as conda-forge, fetched when a client first asks; each file is checked against the upstream's `sha256` and size | the same, or the name `conda-forge` or `bioconda` through `custom_channels` while its preset is on (below) |
| Virtual | its members' packages merged per subdir; a file comes from the first member that holds it | a channel; a publish goes to its deployment target |

A package is named by its name, a version by its version. One version holds a file per subdir and build (`py311_0`, `py312_0`); a file is
published once and never changes.

## Configure the client

**Set up client** has three tabs: **conda**, **mamba and micromamba**, which read the same `~/.condarc`, and **pixi**. The token goes into
`~/.netrc`, which all three read; it never stands in a channel's address or a command line. The repository becomes the one channel and
`default_channels: []` drops Anaconda's. An administrator may switch on the preset repository of conda-forge or bioconda in the project
upstream. While one is on, the setup sends that name there (`custom_channels`; for mamba `mirrored_channels` of conda-forge, for pixi
`[mirrors]`), so `-c conda-forge` and an environment file's `channels:` reach Quader without edits. While a preset is off, as on a new
installation, the setup names it nowhere and the client reads that channel from conda.anaconda.org.

![Set up client of a virtual Conda repository: the token in ~/.netrc, the repository as the one channel, no preset of the project upstream switched on](../shots/setup-conda.light.webp)

```yaml
# example: the repository platform/conda, ~/.condarc
channels:
  - https://quader.example.com/api/conda/platform/conda
custom_channels:           # only while the preset of conda-forge is on
  conda-forge: https://quader.example.com/api/conda/upstream
default_channels: []
```

```sh
# example: a publish, by curl's PUT of the file to its subdir
curl --fail-with-body --config - -T acme-lib-1.0.0-py_0.conda https://quader.example.com/api/conda/platform/conda/noarch/ <<EOF
user = "quader:$QUADER_TOKEN"
EOF
```

None of the three clients uploads to a channel; a publish is a `PUT` of the `.conda` or `.tar.bz2` file. **Upload package** on a local
repository's page does the same: it asks for the file and its **Subdir** (`noarch`, `linux-64` …: the folder conda-build wrote it into).

A version's summary, license and links are those of the file published last. When that file is deleted, the version shows those of the file
before it, until it is restored from the trash.

The first upload of a name is compared with package lists of the remote members beside the repository in a virtual one. The check always
reads `noarch`, `linux-64`, `linux-aarch64`, `linux-ppc64le`, `linux-s390x`, `linux-riscv64`, `linux-armv7l`, `osx-64`, `osx-arm64`,
`win-64`, `win-32`, `win-arm64` and the upload's own subdir. A name the upstream lists for another platform alone is not compared. A list
not stored yet, or due to be renewed, is fetched first, which can take seconds.

### Copy or move a version to another channel

**Copy to…** in a version's menu copies it into another local Conda repository, with every subdir and build.
**Move to…** on a file or folder of the [raw files](files.md) takes it out of the source.

| A file of the version | What happens |
|---|---|
| the target has already | stays; with other content, or in the trash, refuses the version (`conda_file_exists`) |
| you may not read, or an upload would be refused for | refuses the version |
| marked **Not checked** | keeps the mark |

`server_busy` (503): the replica had no memory left; try again.

## Create a repository

**New Conda repository** asks the class and the key. A key cannot be one of conda's subdirs (`noarch`, `linux-64` …): conda would read the
address as that subdir of the channel before it, and the form says so as you type.

A remote offers **conda-forge** in the field and **bioconda**, **Anaconda main**, **Anaconda R** and **Anaconda MSYS2** with one click. An
organization of more than 200 people needs a paid plan for Anaconda's channels: with one of them pressed, a red **!** beside **Well-known
registries** says so and opens their terms, and the repository is created only once they are accepted. Quader records that in its audit
log and under **Upstream details**; accept the terms with Anaconda yourself. **Test connection** says when the address is a channel's web
page. A virtual asks its **Members** and its **Deployment target**.

A channel built on another one, such as bioconda or robostack on conda-forge, needs that one beside it; Quader does not pass on what
the channel says of it. Best create a virtual repository with conda-forge as its first member.

A remote of a channel on prefix.dev needs `shards.prefix.dev` under **Further hosts**, where its package lists lie. Without it
**Test connection** fails at **Index** and names it.

Some hosts answer `403` for missing files. Quader then reads the channel's other package list; once it read one platform, a search
skips those without. It asks for a skipped platform again after `cache.notFoundTtlSeconds`, or once you save a change of the remote's
settings.

**Indexes** in the settings offers **Rebuild all indexes** to whoever may manage the repository, with the state of the last build. A
virtual repository builds its channel's index again from its members; a local one writes every package's shard again from its records.

A build leaves out an entry of an upstream's index that Quader cannot read, that names another package than its file, or an address of its
own: a client that reads the whole list does not find that file. The log says how many entries, of which member and subdir, and why the
first. Of a channel without a shard index, **Test connection** counts those of `noarch` that Quader cannot read.

### The memory for package lists

A pod keeps what it read of Conda's and CRAN's package lists within `config.cache.reading_bytes` (128 MiB). What does not fit is
read again when needed. With remotes for many platforms, raise the key together with the pods' memory limit:
the chart refuses one too small for the caches and names the least that passes.

## A version's page

| Tab | What it shows |
|---|---|
| **README** | the package's description, as plain text |
| **Files** | each file with its subdir, build, size and time; MD5 and SHA-256 in its details |
| **Details** | The link scripts conda runs, also named under the links: when each runs and, soon after the upload, its text, or **Link scripts: none in the package's list of files**; **Package** with the subdirs, the noarch kind and its links; **depends** and **constrains**: what every file needs, then what only some builds need, under subdir and build; virtual packages such as `__glibc` unlinked |

A client without shards reads a channel's whole list. Of a very large local channel, whoever may read only some packages downloads
that list each time; whoever may read all only after a change.

A remote's file that its upstream's index does not list, such as one moved to a label, or whose entry there Quader cannot read, is stored
and carries **Not checked**; a client that pinned its checksum checks it.

Quader answers a refusal with a problem document; the clients print the status and a line of their own. The guide's **Troubleshooting**
lists every code.

| Code | Means |
|---|---|
| `credentials_required`, `invalid_token` | no `~/.netrc` line for the host, or a token that is unknown, expired or revoked |
| `conda_invalid_package` | the file is no conda package, an entry lies below a link, or its `index.json` contradicts its path or holds what clients cannot read, such as a `depends` entry without a package name; or reading it took longer than 30 s, a limit of Quader's own: the same file may pass later. The answer names it |
| `conda_file_exists` | the channel holds this file name with other bytes: publish a new build number |
| `conda_name_full` | the package's list in this subdir is as large as Quader reads one: delete builds nobody needs, by hand or with a cleanup rule. The limit is Quader's own |
| `shadows_remote_package` | a remote member of a virtual repository serves this name: one who may manage the repository uploads it first |
| `shadow_check_unavailable` | Quader could not find out whether a remote member serves this name: its upstream did not answer within 10 seconds, answered with an error or a refusal, or Quader does not keep its package list (see `upstream_error` below). Nothing was stored. Upload again after the time the answer names (`Retry-After`); until then the upstream is not asked again. The answer says which: late, or refused. After a refusal a later try can end the same: then one who may manage the repository uploads the name, or claims it |
| `upstream_error` (502) with "names a place of its own for its files" | the channel's index sends clients to another address for its packages, past Quader, so it is not kept; the answer names the member. If the address itself serves a channel, a remote can point there |
| `unavailable` (503) with "hold more package names or records than Quader merges into one" | the members of a virtual repository hold too many packages in this subdir together: take a member out, or delete packages nobody needs from a local one |
| `unavailable` (503) with "than Quader decides for one caller" | you may read only some of this subdir's more than 500,000 package names: ask for access to the whole repository |
| `upstream_integrity_mismatch` | the upstream sent a file whose `sha256` or size is not its record's; nothing was kept |
