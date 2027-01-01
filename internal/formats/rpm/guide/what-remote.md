A remote repository is a pull-through cache of a distribution's tree{{if .Repository}}: `{{.Repository}}` serves its upstream's tree{{end}}. Rocky Linux, AlmaLinux, CentOS Stream, Fedora, EPEL and openSUSE are offered as presets; any server with `repodata/repomd.xml` works. One remote of a distribution's top serves every release, repository and architecture below it.

### What is passed through

`repomd.xml` and its signature are the upstream's, byte for byte; Quader signs nothing of a remote. With **Upstream keys** set (the presets of Rocky Linux, AlmaLinux and CentOS Stream bring their distribution's keys), Quader stores only metadata one of the keys verifies, and keeps serving the last verified copy when the upstream sends one it does not. Every metadata file and package is checked against the digest the stored metadata name, and a file that differs is refused with `502 upstream_integrity_mismatch`.

### When a client sees what changed

`repomd.xml` is asked again after 600 seconds; metadata files and packages are kept.

### Delivery rules: use a virtual repository

The metadata of a remote are the upstream's, so dnf and zypper list every version, also those this repository's delivery rules refuse; the download then answers `403`. A virtual repository over this remote lists only what the rules deliver, from its next build on: point the client at it when the remote has delivery rules.
