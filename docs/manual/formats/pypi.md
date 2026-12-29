# PyPI

Install Python packages with pip, uv and Poetry, publish wheels and source distributions with Twine, uv or Poetry, and cache pypi.org.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the wheels and sdists you upload | install from `<repository URL>simple/`, publish to the repository URL |
| Remote | the projects of a simple index such as `https://pypi.org/simple/`, fetched when a client first asks | install from `<repository URL>simple/` |

A project is a package, its PEP 440 version a version; a version holds its wheels and its sdist.

## Configure the client

**Set up client** has a tab for **pip and Twine**, **uv** and **Poetry**. The token never stands on a command line: pip reads it from `~/.netrc`, uv from `UV_INDEX_QUADER_PASSWORD`, Poetry from your keyring or its `auth.toml`, Twine from `TWINE_PASSWORD`. The guide below the snippets says where each client keeps its settings.

![Set up client of a local PyPI repository: pip.conf, the token in ~/.netrc, the install, and Twine's upload](../shots/setup-pypi.light.webp)

```sh
# example: the repository web/pypi-local
pip install --index-url https://quader.example.com/api/pypi/web/pypi-local/simple/ acme-client
twine upload --repository-url https://quader.example.com/api/pypi/web/pypi-local/ dist/*
```

A remote's **Test connection** says when the address is a website and not an index; an index's address usually ends in `/simple/`.

## Upload from the page

**Upload package** on a local repository's page takes one `.whl` or `.tar.gz`. Quader reads the project and the version from the file and runs every check of an upload; a file name is published once.

## A version's page

| Tab | What it shows |
|---|---|
| **README** | the description: Markdown rendered, reStructuredText and plain text as written |
| **Details** | Requires Python, author, maintainer, extras, the dependencies as written, the project links |
| **Files** | each wheel by the Python and the platform its tags name, an sdist as **Source**; its size and upload time; its attestation's badge; the tags, the SHA-256 and the SHA-1 behind the fingerprint button |
| **Signatures** | each attestation with **Published from**, the CI job its publisher names ([Signatures](../security/signatures.md)) |

![Files of a PyPI version: seven wheels for Linux, macOS and Windows and the source distribution, one wheel and the sdist with the badge of their attestation](../shots/pypi-files.light.webp)

A version with a source distribution says so in [the line under the links](../use/packages.md#a-versions-page): where no wheel fits, or the version has none, installing it runs the package's build code.

A yanked version carries **Yanked** and its reason: pip and uv install it only when a project pins exactly that version. **Yank version** in the version's menu sets or changes the reason.

A remote repository marks a version its upstream yanked the same way; its page says **Yanked upstream**, and the mark follows the upstream each time the remote reads the project's page again. Opening the project or one of its versions
reads the page again once it is older than its metadata period (10 minutes by default), and the mark appears or goes by itself a few seconds later.

A release copied or moved out of a remote repository keeps the yank its upstream set. Quader also fetches the core metadata of its wheels from the upstream at the copy, so pip and uv resolve the release without downloading them. Core metadata that does not come is left out. If the remote's page of the project is older than its metadata period (10 minutes by default) and cannot be renewed, the release is refused, since a yank set upstream since would be missing. The dialog says why (an error of the upstream, no connection, a remote that is offline, a limit) and whether copying it again can help.

## Attestations

A CI job can attach a PEP 740 attestation to each file it uploads. Quader checks it before it stores the file and serves it as the
file's provenance; one that fails refuses the upload with `400 attestation_invalid`.

| Client | Sends attestations |
|---|---|
| Twine | with `twine upload --attestations`; its warning that only PyPI and TestPyPI support them does not hold for Quader |
| uv | those beside the files, by default; `uv publish --no-attestations` leaves them out |
| Poetry | none |

- **Make them in the job that uploads**, with `pypi-attestations sign dist/*`, and upload with the job's token ([CI jobs](../use/ci-jobs.md)):
  Quader holds each attestation to that job's repository and workflow. PyPA's `gh-action-pypi-publish` attaches them only against
  pypi.org and TestPyPI.
- **A person's or a service account's token** uploads without attestations: attestations in such an upload are refused.
