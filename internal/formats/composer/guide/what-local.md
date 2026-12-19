A local repository holds the PHP packages you upload, each version as the zip archive of its source. Composer reads it at `{{.RegistryURL}}`: its `packages.json` names one metadata document per package and the address of the security advisories.

- A version is uploaded once. The same archive again is accepted and changes nothing, so a retry succeeds; another archive of that version is refused with `409`, also after the version was deleted, because every `composer.lock` that uses it pins its SHA-1. Upload a new version to replace a broken one.
- `1.2.0` and `v1.2.0` are one version. A local repository holds tagged versions only: a dev branch's content changes while its name stays.
- A package can be marked abandoned, with the package to use instead: Composer warns at every install.
- A local repository serves your packages alone, and Composer still asks Packagist for the rest. For everything through Quader, use {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository{{else}}a virtual repository with this one and a remote of Packagist among its members{{end}}.
