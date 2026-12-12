No PyPI client yanks or deletes; Quader does both on its screens and through its management API.

- **Yank** a version that should no longer be chosen: on the version's page, **Yank version** with an optional reason. Installers skip it unless a project pins exactly that version, and print the reason. **Undo yank** takes it back.
- **Delete** a file, a version or a project on the repository's pages, with the delete permission. A deleted file's name stays taken: only the same bytes are accepted under it again, so lock files that name its hash stay true.
