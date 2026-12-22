A virtual repository puts local and remote R repositories behind one address: the one repository R names `CRAN`, one netrc line, one place for your own packages and CRAN's.

- Each package comes from the first member that lists it, in the members' order, with that member's versions; the other members' files of that name are not listed. A local member's claim of a name keeps every remote away from it, so a public package of the same name cannot slip into an install.
- Older versions are found through `Meta/archive.rds` by the same choice.
- Reading needs read on this repository and on its members: a member you may not read is left out.
- An upload goes to the deployment target, a local repository, with every check of that repository.{{if .PublishTarget}} For you that is `{{.PublishTarget}}`.{{end}} Without a deployment target it is answered with `405`.
