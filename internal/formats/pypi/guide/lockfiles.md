Every file's SHA-256 stands in the index's pages, as the clients read them, and in a version's details on Quader's screens. `uv.lock` and `poetry.lock` record it, and `pip install --require-hashes -r requirements.txt` checks it for every file. A file never changes once published, so a hash a lock file holds stays true.

A lock file records the address it resolved against. Resolve against the address of this repository{{if eq .Class "virtual"}}, the virtual one, so that a project's lock names one index for your packages and the public ones{{end}}.

Quader ships no wrapper around pip, uv, Poetry or Twine: build tools use the clients as they are.
