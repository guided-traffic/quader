`mix hex.publish` builds the tarball and posts it to the repository's API, which `HEX_API_URL` names:

```sh
HEX_API_URL={{.RegistryURL}}api HEX_API_KEY="$HEX_REPOS_KEY" mix hex.publish --yes
```

It publishes the documentation `mix docs` built beside the release; `mix hex.publish package` publishes the tarball alone.{{if eq .Class "local"}} **Upload package** on the repository's page takes a tarball `mix hex.build` wrote.{{end}} `rebar3 hex publish` sends the same request and is not tested by Quader.

Quader reads the tarball before anything is stored and refuses with `422` one it cannot read, one whose checksum is wrong and a name of hex.pm's reserved names. A published version is never replaced: other bytes of it are refused, the same bytes accepted.{{if eq .Class "virtual"}} The virtual repository passes the publish to its deployment target.{{end}}
