# Conan

Keep the C and C++ recipes and binaries you build with Conan 2, fetch those of ConanCenter through Quader, and install them from there.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the recipes and binaries you upload | `conan remote add` with the repository's URL |
| Remote | another Conan remote's, such as ConanCenter's; what a client fetched stays | the same |

A package is the recipe's name. Its version is the rest of the reference: `1.3.1`, or `1.3.1@acme/stable` with a user and a channel.

## What works today

| Act | State |
|---|---|
| `conan remote add`, `conan remote login`, `conan upload` | works |
| `conan install`, also from a lockfile, `conan search`, `conan list`, `conan download` | works |
| a remote repository of ConanCenter or another Conan 2 remote | works; no search of the upstream in the web interface and no mirror yet |
| the recipe's page in the web interface, its versions and files | works |
| `conan remove` | not yet: delete the version on its page |
| a virtual repository | not yet: add the local and the remote one, each as a Conan remote |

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
| ConanCenter dropped a revision | it stays listed and served, as far as clients had fetched its files |
| Login, upload | login as above; an upload goes to a local repository |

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
| `shadows_remote_package` | a remote repository serves a recipe of this name |
