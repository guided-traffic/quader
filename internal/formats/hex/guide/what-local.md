A local repository holds the Hex packages your team publishes, at the address Mix and rebar3 take as their `hexpm`: `{{trimslash .RegistryURL}}`.

- Quader renders the registry (`names`, `versions`, `packages/<name>`) from what it stores and signs it with this repository's own key. Mix and rebar3 check every file against that key.
- A release is published once. The same tarball again is accepted, so a retried CI job passes; other bytes are refused with `422`.
- A retired release stays installable; Mix warns of it and `mix hex.audit` fails on it.
- A local repository serves your packages alone. For hex.pm's as well, use {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository{{else}}a virtual repository with this one and a remote of hex.pm among its members{{end}}: Mix and rebar3 read one `hexpm`.
