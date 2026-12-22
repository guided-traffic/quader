A virtual repository puts local and remote Conan repositories behind one remote URL: one `conan remote add`, one login, one place for your own recipes and ConanCenter's.

- The latest revision of a recipe comes from the first member that holds it, in the members' order. The lists of revisions and binaries hold every member's, each once, so a lockfile's revision is found in any member.
- A local member's claim of a name keeps every remote away from it, so a public recipe of the same name cannot slip into your build.
- Reading needs read on this repository and on its members: a member you may not read is left out.
- `conan upload` and `conan remove` go to the deployment target, a local repository, with every check of that repository, and need its permissions.{{if .PublishTarget}} For you that is `{{.PublishTarget}}`.{{end}} Without a deployment target they are refused with `no_deploy_target`.
