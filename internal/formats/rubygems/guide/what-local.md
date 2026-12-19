A local repository holds the gems you push with `gem push`. Bundler and gem read it as a gem source at `{{.RegistryURL}}`: Bundler through its compact index, `gem install` and `gem search -r` also through the classic one.

- A gem's file is published once per version and platform. The same `.gem` again is accepted and changes nothing, so a retried CI job passes; another file of that version and platform is refused with `409`, also after it was deleted, because every `Gemfile.lock` that uses it holds its SHA-256. Push a new version to replace a broken one.
- A gem's name is one name in every spelling of case: the spelling pushed first holds it.
- A yanked version leaves the index, as on rubygems.org: no resolution offers it, and a `Gemfile.lock` that pins it fails. The file stays stored, so **Undo yank** brings it back.
- A local repository serves your gems alone. For rubygems.org's gems through Quader as well, use {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository{{else}}a virtual repository with this one and a remote of rubygems.org among its members{{end}}.
