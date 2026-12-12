# PyPI

Install Python packages with pip, uv and Poetry, publish wheels and source distributions with Twine, uv or Poetry, and cache pypi.org.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the wheels and sdists you upload | install from `<repository URL>simple/`, publish to the repository URL |
| Remote | the projects of a simple index such as `https://pypi.org/simple/`, fetched when a client first asks | install from `<repository URL>simple/` |

A project is a package, its PEP 440 version a version; a version holds its wheels and its sdist.

## Configure the client

**Set up client** has a tab for **pip and Twine**, **uv** and **Poetry**. The token never stands on a command line: pip reads it from `~/.netrc`, uv from `UV_INDEX_QUADER_PASSWORD`, Poetry from your keyring or its `auth.toml`, Twine from `TWINE_PASSWORD`. The guide below the snippets says where each client keeps its settings.

![Set up client of a local PyPI repository: pip.conf, the token in ~/.netrc, the install, and Twine's upload](../shots/setup-pypi.light.png)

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
| **Files** | each wheel by the Python and the platform its tags name, an sdist as **Source**; its size and upload time; the tags and the SHA-256 behind the fingerprint button |

![Files of a PyPI version: six wheels for Linux, macOS and Windows and the source distribution](../shots/pypi-files.light.png)

A yanked version carries **Yanked** and its reason: pip and uv install it only when a project pins exactly that version. **Yank version** in the version's menu sets or changes the reason.
