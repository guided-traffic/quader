Go's own marks live in `go.mod`, and Quader shows them; Quader has no deprecation of its own for Go, since no go command would read it.

- **Retract** a broken version with a `retract` line and its rationale in the `go.mod` of a new version, and publish that version. The go command reads the newest version's `go.mod` and passes over the retracted one; Quader marks it on its pages.
- **Deprecate** the whole module with a `// Deprecated:` comment above the `module` line of a new version's `go.mod`.
- **Delete** a version on the repository's pages, with the delete permission, or its zip at `<module>/@v/<version>.zip` through the files API. Its `go.mod` goes with it, and the list drops it. A deleted version comes back only with its own files, so every `go.sum` that names its hashes stays true.
