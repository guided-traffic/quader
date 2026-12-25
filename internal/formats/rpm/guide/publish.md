A package is uploaded with one request: `PUT` of the file to `<folder>/<file>.rpm`, or `curl --upload-file` to the folder's address ending in `/`, which appends the file's name. The file name is the one `rpm` gives the package (`hello-1.0-1.el10.x86_64.rpm`). In a repository with a folder depth, the folder lies at that depth or below it.

The answer is `201` for a new package and `200` when the identical bytes were stored already. Its body names the stored path, the folder whose index lists the package (`root`) and its `changeSeq`; the index state read waits with `waitFor=<folder>:<changeSeq>` until the index covers it.

| Answer | Cause |
|---|---|
| `422` `rpm_path_depth` | The folder lies above the repository's folder depth; the answer names the depth. |
| `422` `rpm_malformed`, `rpm_name_invalid` | The file is no RPM package Quader reads, its header names no valid package name, or a part of it is larger than the repository's metadata take; the answer names it. |
| `422` `rpm_file_name` | The file is not named after its header. |
| `409` `rpm_package_exists` | The path holds other bytes, or has a package in the trash can. |
| `409` `rpm_nevra_exists` | Another path of the folder holds the same name, version, release and architecture; delete it first, or raise the release. |
| `409` `rpm_root_full` | The folder lists as much as Quader's metadata take of one folder; the answer names the list. Delete packages the folder no longer needs, or publish into another one. |
{{if .PublishTarget}}
Uploads through this repository are stored in `{{.PublishTarget}}`.
{{end}}
