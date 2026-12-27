# Conan

Keep the C and C++ recipes and binaries you build with Conan 2, fetch those of ConanCenter through Quader, and install them from there.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the recipes and binaries you upload | `conan remote add` with the repository's URL |
| Remote | another Conan remote's, such as ConanCenter's; what a client fetched stays | the same |
| Virtual | local and remote repositories behind one URL; an upload goes to its deployment target | the same |

A package is the recipe's name. Its version is the rest of the reference: `1.3.1`, or `1.3.1@acme/stable` with a user and a channel.

## What works today

| Act | State |
|---|---|
| `conan remote add`, `conan remote login`, `conan upload` | works |
| `conan install`, also from a lockfile, `conan search`, `conan list`, `conan download` | works |
| a remote of ConanCenter or another Conan 2 remote, its search on the tab **Upstream**, the mode **Mirror** | works |
| **Set up client** for every class, and its guide with the lines for CI | works |
| the recipe's page in the web interface: its versions, revisions, binaries, facts and dependencies | works |
| cleanup rules by version line, an endpoint that serves only some recipes or versions | works |
| `conan remove`, **Delete** on the tab **Revisions**, the trash can, copy and move | works |
| a virtual repository over local and remote ones, uploads and removals through it | works |

## Configure the client

Under **Client**, **Set up client** has **Conan**. The remote's URL is `<base URL>/api/conan/<project>/<repository>`. Conan 1 is not
served.

![Set up client of a virtual Conan repository: conan remote add first, ConanCenter disabled, and the login from the token's variable](../shots/setup-conan.light.webp)

```sh
# example: the virtual repository platform/cpp
conan remote add cpp https://quader.example.com/api/conan/platform/cpp --index 0
conan remote disable conancenter
conan remote login cpp alice           # paste a token as the password
conan install --requires=zlib/1.3.1 -r cpp
```

| Line | Why |
|---|---|
| remote name | the repository's key, other characters than letters, digits, `-` and `_` written `-` |
| `--index 0`, `conan remote disable conancenter` | every recipe comes through Quader. A local repository is added beside the others instead |
| `conan remote login` | any user name, a [token](../use/access-tokens.md) as password. Conan keeps it in plain text in `.conan.db` of its home folder |
| `CONAN_LOGIN_USERNAME_CPP`, `CONAN_PASSWORD_CPP`, then `conan remote auth cpp` | the same in CI without a prompt, also for a job's [CI identity](../use/ci-jobs.md); `CPP` is the remote's name in upper case |
| a public repository | an install needs no login, an upload does |

The guide below the snippets has the lines for GitLab CI and GitHub Actions.

## Upload a recipe and its binaries

An upload needs **deploy** on the repository.

```sh
conan create .                              # builds hello/1.0.0 into the local cache
conan upload "hello/1.0.0" -r quader -c     # the recipe and its binaries
```

Quader checks each revision against its manifest, which Conan sends last: the revision's hash, every file's MD5, a binary's package ID.
Only then does the revision show; a stopped upload completes when run again, and goes to the trash can after seven days when it does not. A complete revision never changes; files below `metadata/`
may be added later, and replaced with **overwrite**.

## Install

An install needs **read** on the repository. `-r quader` asks this repository alone; without it, Conan also asks ConanCenter.

```sh
conan search "hello/*" -r quader                  # which versions there are
conan list "hello/1.0.0:*" -r quader              # its binaries with their settings
conan install --requires="hello/[>=1.0 <2]" -r quader
```

Without a lockfile, Conan takes the newest recipe revision; a lockfile pins one, which stays served after newer uploads:

```sh
conan lock create . -r quader                     # writes conan.lock
conan install . -r quader --lockfile=conan.lock
```

A search finds at most 10,000 references you may read.

## Use ConanCenter through Quader

Create a repository of the class **Remote**; **ConanCenter** is filled in. Or an administrator switches on `upstream/conancenter` in
[Upstream registries](../administer/upstream-registries.md). Then ask Quader in place of ConanCenter:

```sh
conan remote add center https://quader.example.com/api/conan/platform/conancenter
conan remote disable conancenter
conan install --requires="zlib/[>=1.3 <2]" -r center
```

| What | How a remote answers |
|---|---|
| A recipe or binary file | fetched once, checked against its revision, then served from Quader |
| Lists, and which revision is the latest | asked again after five minutes, a search after one |
| ConanCenter cannot be reached, or dropped a revision | what Quader fetched is still served; the tab **Revisions** marks a dropped revision **No longer upstream** |

**Test connection** asks the remote's `v1/ping` and lists the capabilities it names; it fails for a web page such as
`https://conan.io/center/` and for a server without `revisions`, which Conan 2 needs.

The tab **Upstream** [searches ConanCenter](../security/remote-curation.md#the-tab-upstream) for a part of a name, the exact name first.
**Look up by exact name** also takes a reference, a copied `conan install` line and a recipe's page on conan.io.

In the mode [**Mirror**](../administer/remote-repositories.md#mirror) a remote stores the newest recipe revision of each version of the
names **Mirror only these packages** names, `conan_sources.tgz` included, so the version builds from source after ConanCenter dropped it.
Binaries are stored when a client installs them. A **Download** on the tab **Upstream** stores the same of one version.

## One URL for everything: a virtual repository

Create a repository of the class **Virtual**, add the local and the remote ones as members and pick the local one as **Deployment target**.
Clients then need one remote:

```sh
conan remote add quader https://quader.example.com/api/conan/platform/cpp-all
conan remote disable conancenter
conan install --requires="zlib/[>=1.3 <2]" -r quader
conan upload "hello/1.0.0" -r quader -c          # lands in the deployment target
```

| What | How the virtual repository answers |
|---|---|
| The latest revision of a recipe | the first member's that holds the recipe, in the members' order |
| A list of revisions or of binaries | every member's, each once: a lockfile's revision is found in any member |
| A file | from the member that holds its revision |
| A search | every member's recipes, each once |
| A recipe your local repository holds | from the local one alone; no remote is asked for it |
| `conan upload`, `conan remove` | go to the deployment target and nowhere else; without a deployment target they are refused with `no_deploy_target` |

A revision a remote member lists is skipped by `conan upload` as "already in server": use **Copy to…**.

## The version's page

A version's page shows what its newest recipe revision says, read from `conanfile.py` without running it. Its tab **Revisions** lists
every recipe revision by its time, the newest marked **Latest**; **Show** picks the one whose files and binaries stand below:

| Part | What it shows |
|---|---|
| Summary | the description, the topics, the license, and **Deprecated** with the replacement where the recipe sets `deprecated` |
| Facts | user and channel, package type, the Conan version it needs, author, settings, options with their defaults, the recipe revisions |
| Links | homepage and recipe source |
| Dependencies | `requires`, `build_requires`, `tool_requires` and `test_requires` with their ranges; a version another recipe requires lists it under **Used by** |
| Recipe files | `conanfile.py`, `conanmanifest.txt` and the archives by their names, each a download |
| Binaries | one row per binary, named by its configuration: `Linux · x86_64 · gcc 13 · Release · shared`, options only where they differ from the defaults, with its files' downloads. The package ID and every setting stand in its details |
| Unfinished uploads | an upload that stopped before its manifest, with a link to its folder, where you delete it. Seven days after its last file it goes to the trash can by itself |

A binary a remote fetched too large to check is marked **Not checked**. A recipe Quader cannot read shows no facts and is still accepted.

The [trash can](../use/trash-can.md) names a revision by its time, as the tab **Revisions** does.

## Remove, restore, copy and move

`conan remove` and **Delete** need **delete** on the repository. **Delete** on a row of the tab **Revisions** removes that recipe
revision with its binaries, or that binary.

```sh
conan remove "hello/1.0.0" -r quader -c           # the version with every revision and binary
conan remove "hello/1.0.0#<revision>" -r quader -c    # one recipe revision with its binaries
conan remove "hello/1.0.0:*" -r quader -c         # every binary of the newest recipe revision
```

| Act | What happens |
|---|---|
| Remove a revision, or one of its files | the whole revision goes to the [trash can](../use/trash-can.md), a recipe revision with its binaries; a file below `metadata/` goes alone |
| Restore | the revision is back with its old time. Restore a recipe revision before its binaries |
| Copy or move | **Copy to…** on the version's page or a folder among the [raw files](files.md), **Move to…** there; a revision the target has stays |
| Copy out of a remote | **Copy to…** also fetches what the remote lacks, such as a recipe's sources, and the files below `metadata/`. Where a file below `metadata/` cannot be fetched, the package is copied without it and the result says so |

## Package signatures

Conan's package signing plugin works through Quader: its files are kept with the revision and reach every client, whose plugin checks them.
Quader does not. The tab **Revisions** marks a signed revision **Scheme not supported**, with the plugin's method and provider.

## Create a repository

**New Conan repository** asks the class and the key; a remote repository also the upstream, with **Test connection**.

## Refusals

Conan prints Quader's code and sentence for a refused file, such as `conan_revision_mismatch: The manifest names conanfile.py with
another MD5.`

| Code | Means |
|---|---|
| `unauthenticated`, `invalid_token` | no token, or an unknown, expired or revoked one: run `conan remote login` again |
| `conan_invalid_upload` | a file Conan does not upload, one that arrived damaged, or a binary whose recipe revision is missing: upload the recipe first |
| `conan_revision_mismatch` | the files differ from the revision's manifest: create and upload the package again |
| `conan_invalid_manifest`, `conan_invalid_conaninfo`, `conan_invalid_archive` | unreadable, or an archive links outside or holds a file below a link, passes 100,000 files or 2 GiB unpacked, or its links cost too much |
| `conan_revision_complete` | the revision is complete and the file has other bytes |
| `conan_invalid_reference` | a name, version, user or channel outside Conan's rule: lower-case letters, digits, `_`, `+`, `.` and `-` |
| `conan_search_too_large` | the pattern matches more than 10,000 references, or the binaries more than 32 MiB: name more |
| `upstream_integrity_mismatch` | the upstream's file is not what its revision says; nothing was stored |
| `conan_recipe_missing` | a binary's recipe revision is missing in the target: restore or copy it first |
| `conan_not_cached` | a copy out of a remote lacks a file; the message says why |
| `shadows_remote_package` | a remote repository serves a recipe of this name |
| `quota_exceeded` | the repository or the project is full; the sentence names the limit. Conan shows it as `400` |

## On a customer endpoint

An [exposure rule](../operate/endpoints.md#exposure-rules) narrows by the recipe's name, the version (`1.3.1`, `1.3.1@acme/stable`)
and a Conan range such as `>=1.2 <2`, which reads the version part alone. A hidden version is missing from every search and list, and
its files answer `404`.
