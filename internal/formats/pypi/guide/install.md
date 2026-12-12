{{if eq .Client "pip"}}`pip install` takes the packages from the index of `pip.conf`. A version's page names the command with its exact version, `pip install six==1.17.0`.
{{else if eq .Client "uv"}}`uv add` writes the requirement into `pyproject.toml`, resolves through the index and records each file's hash in `uv.lock`; `uv sync` installs what the lock names. `uv pip install` reads the same index for an environment without a project.
{{else}}`poetry add` writes the requirement into `pyproject.toml`, resolves through the primary source and records each file's hash in `poetry.lock`; `poetry install` installs what the lock names.
{{end}}
pip and uv read a wheel's core metadata before the wheel itself, so a resolve downloads only the files it installs. A yanked version is installed only when the requirement pins exactly that version (`==`); the client prints the yank's reason.
