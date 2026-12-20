- **Retract** a version that should no longer be chosen: **Retract version** on the version's page, with an optional reason. A `pubspec.lock` that names it still resolves; a new resolution avoids it. **Undo retraction** takes it back.
- **Discontinue** a package nobody should start to use: **Mark as discontinued** on a version's page, with the name of its replacement where there is one. `{{.Client}} pub get` then says so; the versions stay installable.
- **Delete** a version on the repository's pages, with the delete permission. For 90 days only the same archive is accepted for it again, so lock files that hold it stay true.{{if eq .Class "virtual"}}

A virtual repository shows what its members say. Change it in the local repository that holds the package.{{end}}
