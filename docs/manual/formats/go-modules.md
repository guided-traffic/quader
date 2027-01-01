# Go modules

Fetch modules with the go command, publish a tagged version with git and curl or on the page, and cache Go's module mirror.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the module zips you upload | `GOPROXY` takes the repository URL; publish to `<repository URL><module>/@v/<version>.zip` |
| Remote | the modules of a module proxy such as `https://proxy.golang.org/`, fetched when a client first asks | `GOPROXY` takes the repository URL |
| Virtual | its members' modules behind one URL; a version comes from the first member that holds it, and a module published into a local member is never asked of a remote member | `GOPROXY` takes the repository URL; a publish goes to its deployment target |

A remote also passes on the [Go toolchain](#go-toolchains) a `go.mod` asks for, and forks that a `replace` line names.

A module path is a package, its semantic version a version; a version is its zip, with its `go.mod` beside it.

## Configure the client

**Set up client** has one tab, **Go (go command)**. The token never stands on a command line or in `GOPROXY`: the go command reads it
from `~/.netrc` for the repository's host, and curl from its configuration on standard input. `GOSUMDB` names sum.golang.org at the
repository, so the go command checks modules through Quader or not at all, never by a connection of its own. On a local or virtual
repository, `GONOSUMDB` names the prefixes of the modules it or its local members hold (up to five), so the go command checks them
against `go.sum` alone. A version you publish of a module the repository held only as copies out of a remote makes the module path
your own: add it to `GONOSUMDB`. The guide below the snippets says what is left out and why.

![Set up client of a local Go repository: the token in ~/.netrc, GOPROXY, GOSUMDB at the repository, GONOSUMDB with the repository's module prefix, go get and the publish by git archive and curl](../shots/setup-go.light.webp)

```sh
# example: the repository web/go-modules
go env -w GOPROXY=https://quader.example.com/api/go/web/go-modules
go env -w GOSUMDB='sum.golang.org https://quader.example.com/api/go/web/go-modules/sumdb/sum.golang.org'
go env -w GONOSUMDB=git.example.com/acme
go get git.example.com/acme/lib
git archive --format=zip --prefix=git.example.com/acme/lib@v1.4.0/ -o lib.zip v1.4.0
```

A remote offers **Go module mirror** with one click; its **Checksum database** stands at `sum.golang.org` under **Advanced settings**,
beside **Private module paths**. Its **Test connection** says when the address is a web site and not a module proxy. A virtual asks its
**Members** and its **Deployment target**, the local repository that takes its publishes.

## Upload from the page

**Upload module** on a local repository's page takes the zip that `git archive --prefix=<module>@<version>/` writes of a tag. Quader
reads the module and the version from the zip's folder and runs every check of an upload; a module version is published once.
`403` `name_reserved` or `package_owned_by_other_owner`: the module path, in any spelling of case, is reserved for others or theirs; ask
one of them or a manager.

## Go toolchains

The go command downloads a toolchain as a version of the module `golang.org/toolchain` and checks it against the checksum database
`GOSUMDB` names, whatever `GONOSUMDB` says; with `GOSUMDB=off` it refuses it. A local repository passes no database through, so it takes no upload of this module
(`400 invalid_module`).

| Your site | How it gets toolchains |
|---|---|
| Quader reaches the public proxy and sum.golang.org | Through a remote made with **Go module mirror**, alone or in a virtual repository |
| The same, and you keep chosen versions yourself | Copy a version the remote fetched and shows as **Verified** (**Copy to…**; any other is refused with `conflict`) into a local repository, and put both into a virtual one |
| No internet | Not through the go command: it takes no toolchain it cannot check. Install Go on the machines, for instance from an archive in a [files repository](files.md), and set `GOTOOLCHAIN=local`, so that the go command uses the installed one |

## A version's page

| Tab | What it shows |
|---|---|
| **README** | the module's README, read from its zip |
| **Details** | the module path, the go and toolchain lines of its `go.mod`, which checksum database has verified the files (a remote's version, and a copy of a **Verified** one), the two `go.sum` lines with a copy button, and its requirements, the indirect ones marked |
| **Files** | the zip and its `go.mod` |

A module's page names its other major versions the project holds (`…/v2`, `…/v3`). A version a later `go.mod` retracts carries
**Retracted** and the rationale, with a link to the version that retracts it; a module whose newest `go.mod` deprecates it carries
**Deprecated** and the comment. Both come from the module's own `go.mod`: Quader has no retraction or deprecation of its own for Go.

| Checksum database | Means |
|---|---|
| **Verified by** a database, such as sum.golang.org | the zip's and the `go.mod`'s hashes are those the signed log of this database records: the remote's **Checksum database**, in a local repository that of the remote the version was copied from. Any other database than sum.golang.org is one the remote's managers chose |
| **Not in** a database | the database does not know the version; the remote stored it as the upstream sent it |
| **Not checked** | the remote checks no database for this module (**Private module paths**, or no database set) |

**Copy to…** also takes a version that is not **Verified**, and says so under the version in the dry run and after the copy. Virtual
repositories with the target then treat the module as private: the go command needs it in `GONOSUMDB`, as it does for your own modules.

| The module | What to do about the note |
|---|---|
| your organization's own, in no public database | nothing: its prefix belongs in `GONOSUMDB` |
| public | set the remote's **Checksum database**, take the module out of **Private module paths**, download the version once with the go command through the remote until it shows **Verified**, then copy it again into the same repository |
| already in the target, and you are no owner of it there | ask an owner of the module, or who manages the target, to copy the version again: for you it stays unchanged |

A virtual repository sends a module's checks to the database its remote names. A copy verified by another database (another key is
another database) stays private there; copy the version again out of a remote that names the same one.

When the **Checksum database** or the remote's checksum policy changes, the remote looks each stored version up again the next time it
is fetched; a version the database contradicts is then refused. A version **Not in** the database is asked again once the
remote's **Negative cache period** (600 seconds) has passed.

With the checksum policy `require`, a stored version is handed out only once it is **Verified**. That holds for the go command, for a
download from the files address (`/files/…`) or by a link, and for a copy into another repository. Modules under **Private module paths**
are served without the check.

The remote checks a version, its zip and its `go.mod` together, at its next download by the go command of someone who may fill the cache.
A virtual repository goes on to its next member that has the version. Until the check, and while the database cannot be reached, the
version is refused:

| The answer names | Why | What to do |
|---|---|---|
| `populate_not_permitted` | you may not fill the cache, or the remote is offline, so the version cannot be checked | have someone who may fill the cache download the version once, while the remote is online |
| `go_not_verified` | a download from the files address, a link or a copy: the database has not verified the version, or the remote names no database | download the version once with the go command through the remote; without a database, set **Checksum database** first |
| `upstream_error`, naming the database | the database could not be reached | try again later; `verify-if-available` serves stored versions meanwhile |
