A local repository holds the RPM packages your teams upload{{if .Repository}} to `{{.Repository}}`{{end}}. It is a YUM/DNF repository with `repodata/`, so `dnf`, `yum` and `zypper` read it: Rocky Linux, AlmaLinux, RHEL, CentOS Stream, Fedora and openSUSE.

### Folders with an index

A client's address names a folder that holds `repodata/`. The setting **Folder depth** says which folders have one:

| Folder depth | Folders with an index | A package is uploaded to |
|---|---|---|
| `0` | the repository itself | any folder |
| `2` | every folder two levels down, such as `el10/x86_64` | that folder or one below it |

A package above the depth is refused, so none is ever left out of an index. A layout of `el<release>/<arch>` with depth 2 lets one `.repo` file serve every host: `el$releasever/$basearch/`.

### The index and its signature

Quader builds `repodata/` of every folder from what has been uploaded and signs `repomd.xml` with a key that belongs to this repository alone. The index names every package's SHA-256, so the signature covers the packages too. An upload does not wait for the index: the answer says when the folder's index will list it.

### What an upload must be

A package is read before it is stored. Its header names the package, the version, the release and the architecture, and the file must be named after them, as `rpm` names it: `hello-1.0-1.el10.x86_64.rpm`. A package of one name, version, release and architecture is stored once per folder. Source packages (`.src.rpm`) are taken and listed.
