A package is uploaded with one request: `PUT` of the `.apk` to its place, `<path>/<architecture>/<name>-<version>.apk`. The file name and the directory must be the package's: its name, its version, and its architecture or `noarch`. curl's `--upload-file` sends a `PUT`.

The answer is `201` for a new package and `200` when the identical bytes were stored already. The body names the stored path, the package, the version, the architecture directory and its `changeSeq`. The indexes are built a moment later; a pipeline that installs the package in its next step waits until the repository's index state for the directory reaches that number (`GET …/index?waitFor=<directory>:<changeSeq>`).

| Answer | Cause |
|---|---|
| `409` `apk_package_exists` | Other bytes are stored for this name and version in this directory. Delete the file first, or upload the changed package under a new release (`-r1`). |
| `422` `apk_name_mismatch`, `apk_arch_mismatch` | The file name names another package or version than the package does, or the directory another architecture. |
| `422` `apk_package_invalid` | The file is no apk package Quader reads, or a field of it is outside apk's grammar; the answer names it. |
{{if .PublishTarget}}
Uploads through this repository are stored in `{{.PublishTarget}}`.
{{end}}
