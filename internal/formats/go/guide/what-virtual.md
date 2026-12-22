A virtual repository puts local and remote Go repositories behind one URL: one `GOPROXY` for your modules and the public ones.

- A module's list joins the lists of every member; a version comes from the first member that holds it.
- A module a local member holds is claimed: no remote member is asked for its path, so a public module of the same path cannot slip into your builds.
- Such a module is private to this repository's checksum database, also when a remote member serves the same path: the database is never asked about it, so the go command verifies its versions, the remote's included, only with the module in `GONOSUMDB`. The configure step lists the prefixes of the modules the local members hold.
- An upload to `{{.RegistryURL}}<module>/@v/<version>.zip` goes to the virtual repository's deployment target, a local repository, with every check of that repository.{{if .PublishTarget}} For you that is `{{.PublishTarget}}`.{{end}} Without a deployment target the upload is answered with `405`.
