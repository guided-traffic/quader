A virtual repository puts local and remote Helm repositories behind one URL: one `index.yaml` for your charts and the public ones.

- The index lists the versions of every member; where two members hold the same version of a chart, the first member wins.
- A local member's claim of a chart's name keeps every remote away from it, so a public chart of the same name cannot slip into your installs.
- An upload to `{{.RegistryURL}}api/charts` goes to the virtual repository's deployment target, a local repository, with every check of that repository.{{if .PublishTarget}} For you that is `{{.PublishTarget}}`.{{end}} Without a deployment target the upload is answered with `405`.
