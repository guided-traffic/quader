A virtual repository puts local and remote Maven repositories behind one URL: one mirror for your artifacts and the public ones.

- An artifact's `maven-metadata.xml` joins the versions of every member; a file comes from the first member that holds it.
- A snapshot version's document comes whole from the one member that holds the version, so a build's files and the document that names them never mix.
- A group or an artifact a local member holds is claimed: no remote member is asked for it, so a public artifact of the same coordinates cannot slip into your builds.
- A deploy to `{{.RegistryURL}}` goes to the virtual repository's deployment target, a local repository, with every check of that repository.{{if .PublishTarget}} For you that is `{{.PublishTarget}}`.{{end}} Without a deployment target the deploy is answered with `405`.
