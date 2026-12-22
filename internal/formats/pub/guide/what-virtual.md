A virtual repository puts local and remote pub repositories behind one hosted URL: one address for your own packages and pub.dev's, one token and one setup.

- A package's listing holds the versions of every member that has it, each version from the first member in their order, the local members before the remote ones. A local member's claim of a name keeps every remote away from it, so a public package of the same name cannot slip into your build.
- Reading needs read on this repository and on its members: a member you may not read is left out.
- A publish goes to the deployment target, a local repository, with every check of that repository, and needs deploy there.{{if .PublishTarget}} For you that is `{{.PublishTarget}}`.{{end}} Without a deployment target it is answered with `405`.
