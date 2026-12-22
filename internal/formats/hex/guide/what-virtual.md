A virtual repository puts local and remote Hex repositories behind one address: the one `hexpm` Mix and rebar3 read, one token, one key, your own packages and hex.pm's.

- A package's releases are merged by version: the first member, in the members' order, that holds a version gives it. A local member's claim of a name keeps every remote away from it, so a public package of the same name cannot slip into an install.
- The registry is signed with this repository's own key, not with its members'.
- Reading needs read on this repository and on its members: a member you may not read is left out.
- `mix hex.publish` goes to the deployment target, a local repository, with every check of that repository.{{if .PublishTarget}} For you that is `{{.PublishTarget}}`.{{end}} Without a deployment target it is answered with `405`.
