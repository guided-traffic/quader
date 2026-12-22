A virtual repository puts local and remote PyPI repositories behind one address: one index for your own packages and the public ones.

- A project's page lists the files of every member that has the project; where two members hold a file of the same name, the first member wins.
- A local member's claim of a project's name keeps every remote away from it, so a public project of the same name cannot slip into your installs.
- An upload to `{{.RegistryURL}}` goes to the virtual repository's deployment target, a local repository, with every check of that repository.{{if .PublishTarget}} For you that is `{{.PublishTarget}}`.{{end}} Without a deployment target the upload is answered with `405`.
