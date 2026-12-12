A local repository holds the Python packages you publish: wheels and source distributions, each version a set of files.

- One address publishes, another installs. Twine, uv and Poetry upload to the repository URL `{{.RegistryURL}}`; pip, uv and Poetry install from the index below it, `{{.RegistryURL}}simple/`.
- A file name is published once. The same bytes again are accepted and change nothing, so a retry succeeds; other bytes under the same name are refused with `409`, also after the file was deleted, because lock files and caches hold its hash. Publish a new version to replace a broken file.
- Quader reads the name and the version from the file's own metadata and refuses a file whose metadata disagrees with its name.
- A wheel's core metadata is served beside it, so pip and uv resolve without downloading the wheel.
- A version can be yanked with a reason: installers skip it unless a project pins exactly that version.
