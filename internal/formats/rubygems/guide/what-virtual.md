A virtual repository puts local and remote RubyGems repositories behind one source: one address for your own gems and rubygems.org's, one token and one setup.

- Each gem name comes whole from one member: the first in the order of the members that holds it. A local member's claim of a name keeps every remote away from it, so a public gem of the same name cannot slip into your bundle.
- `versions`, `names` and the specs files are built by a job and appended to as the members change; the first request to a new virtual repository may wait for its first build.
- A push and a yank go to the virtual repository's deployment target, a local repository, with every check of that repository.{{if .PublishTarget}} For you that is `{{.PublishTarget}}`.{{end}} Without a deployment target they are answered with `405`.
