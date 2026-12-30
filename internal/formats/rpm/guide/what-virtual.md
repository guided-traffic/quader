A virtual repository merges the metadata of its members into one{{if .Repository}}: `{{.Repository}}` is the address your client adds{{end}}. The members are local and remote RPM repositories of the project; the client sees one repository, and Quader signs its metadata with the key of the virtual repository, not with a member's.

### Its folders

It serves the folders of its local members and the folders its setting **Paths of remote members** lists, such as `10/BaseOS/x86_64/os`. A remote member contributes nothing without that list; a folder of no member answers `404`.

### What a client reads

The packages of each folder come in member order: a package of one name, version, release and architecture comes from the first member that has it, so a local package shadows a remote's. Advisories, groups and module streams are merged too, so `dnf upgrade --security`, `dnf group install` and module streams work through it. Each package is fetched at `members/<tag>/…` below its folder, from the member whose entry the client read. The tag stands for the member and is not its name; an answer names the member in the header `Quader-Resolved-From`, except on an endpoint with exposure rules.

Reading the merged metadata needs `read` without package restriction on every member: they list every member's packages.
