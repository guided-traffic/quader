A virtual repository puts local and remote Composer repositories behind one address: one repository in `composer.json` for your own packages and Packagist's.

- A package's metadata lists the versions of every member that has the package; where two members hold the same version, the first member wins, and its archive is the one served.
- A local member's claim of a package's name keeps every remote away from it, so a public package of the same name cannot slip into your builds.
- An upload goes to the virtual repository's deployment target, a local repository, with every check of that repository.{{if .PublishTarget}} For you that is `{{.PublishTarget}}`.{{end}} Without a deployment target it is answered with `405`.
