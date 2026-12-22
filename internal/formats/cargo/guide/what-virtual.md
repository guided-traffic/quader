A virtual repository puts local and remote Cargo repositories behind one registry: one index for your own crates and crates.io's, one token and one setup.

- A crate's index file lists the versions of every member that has the crate; where two members hold the same version, the first member wins, and its `.crate` is the one served.
- A local member's claim of a crate's name keeps every remote away from it, so a public crate of the same name cannot slip into your builds.
- A publish, a yank and an unyank go to the virtual repository's deployment target, a local repository, with every check of that repository.{{if .PublishTarget}} For you that is `{{.PublishTarget}}`.{{end}} Without a deployment target they are answered with `405`.
