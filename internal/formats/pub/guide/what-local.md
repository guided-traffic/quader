A local repository holds the Dart and Flutter packages you publish with `{{.Client}} pub publish`, at the hosted URL `{{.RegistryURL}}`.

- A version is published once. The same archive again is accepted and changes nothing, so a retried CI job passes; another archive of that version is refused with `409`, also after it was deleted, because every `pubspec.lock` that uses it holds its SHA-256. Publish a new version to replace a broken one.
- A package's name is one name in every spelling of case: the spelling published first holds it.
- A local repository serves your packages alone. For pub.dev's packages through Quader as well, use {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository{{else}}a virtual repository with this one and a remote of pub.dev among its members{{end}}.
