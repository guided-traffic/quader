A remote repository is a cache in front of a Python package index such as pypi.org. The first request for a project's page or a file goes to the upstream; later requests are answered from Quader.

- Install from `{{.RegistryURL}}simple/`, the same index the upstream offers, with Quader's addresses for its files.
- A project's page is fresh for ten minutes by default; then Quader asks the upstream again. A file never changes once stored.
- Quader checks every file against the SHA-256 the upstream's page announces and refuses one that does not match.
- pypi.org keeps its files on `files.pythonhosted.org`. Quader fetches them there and never sends that host the remote's account.
- A yank on the upstream is shown as it is; a remote cannot yank or take uploads, which it answers with `405`.
