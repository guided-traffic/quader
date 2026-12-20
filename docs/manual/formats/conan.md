# Conan

Keep the C and C++ recipes and binaries you build with Conan 2, fetch those of ConanCenter through Quader, and install them from there.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the recipes and binaries you upload | `conan remote add` with the repository's URL |
| Remote | another Conan remote's, such as ConanCenter's; what a client fetched stays | the same |
| Virtual | local and remote repositories behind one URL; an upload goes to its deploy target | the same |

A package is the recipe's name. Its version is the rest of the reference: `1.3.1`, or `1.3.1@acme/stable` with a user and a channel.

## What works today

| Act | State |
|---|---|
| `conan remote add`, `conan remote login`, `conan upload` | works |
| `conan install`, also from a lockfile, `conan search`, `conan list`, `conan download` | works |
| a remote repository of ConanCenter or another Conan 2 remote, its search on the tab **Upstream** and the mode **Mirror** | works |
| the recipe's page in the web interface: its versions, facts, binaries, dependencies and files | works |
| cleanup rules that keep the newest versions of each line, an endpoint that serves only some recipes or versions | works |
| `conan remove`, the trash can, copy and move into another Conan repository | works |
| a virtual repository over local and remote ones, uploads and removals through it | works |

## Configure the client

**Set up client** shows no snippets for Conan yet. The remote's URL is `<base URL>/api/conan/<project>/<repository>`. Conan 2 is needed;
Conan 1 is not served.

```sh
# example: the repository platform/cpp
conan remote add quader https://quader.example.com/api/conan/platform/cpp
conan remote login quader alice        # paste a token as the password
```

| Line | Why |
|---|---|
| `conan remote login` | the user name is free, the password is a [token](../use/access-tokens.md). Conan keeps the token in its home folder |
| `CONAN_LOGIN_USERNAME_QUADER`, `CONAN_PASSWORD_QUADER` | the same in CI, without a prompt; the name after `_` is the remote's in upper case |

## Upload a recipe and its binaries

An upload needs **deploy** on the repository.

```sh
conan create .                              # builds hello/1.0.0 into the local cache
conan upload "hello/1.0.0" -r quader -c     # the recipe and its binaries
```

Conan sends each revision file by file and its manifest last. Quader then checks the whole revision:

- the revision is the hash of its manifest;
- every file in the archives is named in the manifest with its MD5, and nothing is missing;
- a binary's package ID is the hash of its `conaninfo.txt`.

Only then does the revision show. An upload that stopped half-way shows nowhere; run it again and it completes. A complete revision
never changes: new content is a new revision, which Conan makes itself. Files below `metadata/` may be added later, and replaced with
**overwrite**.

## Install

An install needs **read** on the repository. `-r quader` asks this repository alone; without it, Conan also asks ConanCenter.

```sh
conan search "hello/*" -r quader                  # which versions there are
conan list "hello/1.0.0:*" -r quader              # its binaries with their settings
conan install --requires="hello/[>=1.0 <2]" -r quader
```

Without a lockfile, Conan takes the newest recipe revision. A lockfile pins the revision, and the repository keeps serving it after newer
ones were uploaded:

```sh
conan lock create . -r quader                     # writes conan.lock
conan install . -r quader --lockfile=conan.lock
```

A search finds what you may read, at most 10,000 references.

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
| ConanCenter cannot be reached | a search finds the stored recipes, and what was installed through Quader before installs again |
| ConanCenter dropped a revision | it stays listed and served, as far as Quader had fetched its files |
| Login, upload | login as above; an upload goes to a local repository |

## One URL for everything: a virtual repository

Create a repository of the class **Virtual**, add the local and the remote ones as members and pick the local one as **Deploy target**.
Clients then need one remote:

```sh
conan remote add quader https://quader.example.com/api/conan/platform/cpp-all
conan remote disable conancenter
conan install --requires="zlib/[>=1.3 <2]" -r quader
conan upload "hello/1.0.0" -r quader -c          # lands in the deploy target
```

| What | How the virtual repository answers |
|---|---|
| The latest revision of a recipe | the first member's that holds the recipe, in the members' order |
| A list of revisions or of binaries | every member's, each revision or binary once: a lockfile's revision is found in any member |
| A file | from the member that holds its revision |
| A search | every member's recipes, each once |
| A recipe your local repository holds | from the local one alone; no remote is asked for it |
| `conan upload`, `conan remove` | go to the deploy target and nowhere else; without a deploy target they are refused with `no_deploy_target` |

Conan asks whether a revision exists before it uploads it. A revision a remote member already lists is skipped as "already in server":
to copy one into your local repository, use **Copy to…** or upload to the local repository's own URL.

## The version's page

A version's page shows what its newest recipe revision says, read from `conanfile.py` without running it:

| Part | What it shows |
|---|---|
| Summary | the description, the topics, the license, and **Deprecated** with the replacement where the recipe sets `deprecated` |
| Facts | user and channel, package type, the Conan version it needs, author, settings, options with their defaults, how many recipe revisions there are and when the newest was made |
| Links | homepage and recipe source |
| Dependencies | `requires`, `build_requires`, `tool_requires` and `test_requires` with their ranges; a version another recipe requires lists it under **Used by** |
| Binaries | one row per binary, named by its configuration: `Linux x86_64 gcc 13 Release fPIC`, options only where they differ from the recipe's defaults. The package ID, its revision and every setting stand in the row's details, with a copy action |
| Downloads | each install counts once, whichever recipe revision it read |

A binary whose archive was too large to check when a remote fetched it is marked **Not checked**, in its row and under the version's
head. A recipe Quader cannot read shows no facts; the upload is still accepted.

In the [trash can](../use/trash-can.md) a revision is named by the time it was made: "Recipe revision of 19.12.2026 11:37:00 (Sat.)".

## Remove, restore, copy and move

`conan remove` needs **delete** on the repository:

```sh
conan remove "hello/1.0.0" -r quader -c           # the version with every revision and binary
conan remove "hello/1.0.0#<revision>" -r quader -c    # one recipe revision with its binaries
conan remove "hello/1.0.0:*" -r quader -c         # every binary of the newest recipe revision
```

| Act | What happens |
|---|---|
| Remove a revision, or one of its files | the whole revision goes to the [trash can](../use/trash-can.md), a recipe revision with its binaries. Only a file below `metadata/` goes alone. The next older revision is the newest again |
| Restore | the revision is back with its old time. Restore a recipe revision before its binaries |
| Copy or move | **Copy to…** on the version's page, or **Copy to…** and **Move to…** on the folder of a version, recipe revision or binary among the [raw files](files.md). The newest of what you copied is what clients of the target get next. A revision the target already has stays there as it is |
| Copy out of a remote | **Copy to…** takes the revisions and binaries the remote holds into a local repository and fetches what is missing of them, such as a recipe's sources. Files below `metadata/` stay behind |

## Package signatures

Conan's package signing plugin works through Quader: its files are kept with the revision and reach every client, whose plugin checks them.
Quader does not check them. The version's page shows the plugin's method and provider under **Scheme not supported**.

**Test connection** asks the remote's `v1/ping` and lists the capabilities it names. It fails for a web page, such as
`https://conan.io/center/`, and for a server without `revisions`, a requirement of Conan 2.

The tab **Upstream** [searches ConanCenter](../security/remote-curation.md#the-tab-upstream) for a part of a name, the exact name first,
and lists each recipe once with its newest version. **Look up by exact name** also takes a reference (`zlib/1.3.1`), a copied
`conan install --requires=zlib/1.3.1` and a recipe's page on conan.io.

In the mode [**Mirror**](../administer/remote-repositories.md#mirror) a remote stores the recipes of the names **Mirror only these
packages** names in full, and of those it already holds. For each version it keeps the newest recipe revision with every recipe file,
`conan_sources.tgz` included, so the version builds from source after ConanCenter dropped it. Binaries are stored when a client installs
them. A **Download** on the tab **Upstream** stores the same files of one version.

## Create a repository

**New Conan repository** asks the class and the key; a remote repository also the upstream, with **Test connection**.

![New Conan repository with the class Local, and the key](../shots/new-conan.light.png)

## Refusals

Conan prints Quader's code and sentence for a refused file, such as `conan_revision_mismatch: The manifest names conanfile.py with
another MD5.`

| Code | Means |
|---|---|
| `unauthenticated`, `invalid_token` | no token, or one that is unknown, expired or revoked: run `conan remote login` again |
| `conan_invalid_upload` | a file Conan does not upload, one that arrived damaged, or a binary whose recipe revision is not in the repository: upload the recipe first |
| `conan_revision_mismatch` | the revision's files are not what its manifest says: create the package again and upload it |
| `conan_invalid_manifest`, `conan_invalid_conaninfo`, `conan_invalid_archive` | the file cannot be read; an archive with a hard link, or past 100,000 files or 2 GiB unpacked, is refused too |
| `conan_revision_complete` | the revision is complete and the file has other bytes |
| `conan_invalid_reference` | a name, version, user or channel outside Conan's rule: lower-case letters, digits, `_`, `+`, `.` and `-` |
| `conan_search_too_large` | the pattern matches more than 10,000 references: name more of the recipe. Or a recipe revision has more than 32 MiB of `conaninfo.txt`: ask for one binary by its package ID |
| `upstream_integrity_mismatch` | the upstream's file is not what its revision says; nothing was stored |
| `conan_recipe_missing` | a binary is restored or copied where its recipe revision is missing: restore or copy that first |
| `conan_not_cached` | a copy out of a remote needs a file the remote never fetched and could not fetch now: copy the folder of a revision it holds whole |
| `shadows_remote_package` | a remote repository serves a recipe of this name |
| `quota_exceeded` | the repository or the project is full; the sentence names the limit and who can raise it. Conan shows it as `400`, the one status whose sentence it prints |

## On a customer endpoint

An [exposure rule](../operate/endpoints.md#exposure-rules) narrows by the recipe's name, the version (`1.3.1`, `1.3.1@acme/stable`)
and a Conan range such as `>=1.2 <2`, which reads the version part alone. A hidden version is missing from every search and list, and
its files answer `404`.
