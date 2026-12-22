A virtual repository puts local and remote conda channels behind one channel: one address for your own packages and conda-forge's, one credential and one setup.

- A package name comes from the first member that holds it, with all of that member's versions and builds; the other members' files of that name are not listed. A local member's claim of a name keeps every remote away from it, so a public package of the same name cannot slip into an environment.
- A client that reads shards gets the virtual repository's at once. A client that reads the classic `repodata.json` gets an index Quader builds from the members; while a build runs, the request is answered with `503` and `Retry-After`, and the client asks again.
- A publish goes to the virtual repository's deployment target, a local repository, with every check of that repository.{{if .PublishTarget}} For you that is `{{.PublishTarget}}`.{{end}} Without a deployment target it is answered with `405`.
