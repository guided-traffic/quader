A virtual repository merges the indexes of its members into one{{if .Repository}}: `{{.Repository}}` is the address your client adds{{end}}. The members are local and remote apk repositories of the project; Quader signs the merged indexes with the key of the virtual repository, not with a member's, so the client trusts that one key.

### Why it is the recommended source

One virtual repository over a local and a remote of Alpine's or OpenWrt's tree gives a host one source for the distribution's packages and your own: the client reads every directory through it, and the names your local repository claims come only from it, so the upstream can never offer a higher version of one of your packages.

### What a client reads

An index of a directory lists the packages of the members in the order of the member list. A name and version two members list comes from the first. A package is downloaded from the member whose entry the index kept. A merge is made when a client asks and kept until a member changes.

### Uploads

An upload to the virtual repository goes to its deployment target{{if .PublishTarget}} (`{{.PublishTarget}}`){{end}} and is listed in the virtual repository's index after the target has built its own.
