{{if eq .Client "gem"}}gem keeps its sources in `~/.gemrc`. `gem sources --add` checks the address once, by reading its `specs.4.8.gz`, and refuses an address that is no gem source.{{if eq .Class "local"}} rubygems.org stays among the sources, so gem installs the public gems from there and yours from Quader.{{else}} `gem sources --remove {{"https://rubygems.org/"}}` then sends every install through this repository.{{end}}{{else}}Bundler reads the sources of a project from its `Gemfile`.{{if eq .Class "local"}} A local repository serves your gems alone, so the `Gemfile` keeps `source "https://rubygems.org"` and names this repository in a block around your gems:

```ruby
source "https://rubygems.org"

source "{{.RegistryURL}}" do
  gem "acme-billing"
end
```

`bundle add acme-billing --source {{.RegistryURL}}` writes the gem the same way, with `source:` on its line. For rubygems.org's gems through Quader too, the one source is {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository{{else}}a virtual repository of your project{{end}}.{{else}} `source "{{.RegistryURL}}"` as the `Gemfile`'s source sends every gem through this repository.

To keep `source "https://rubygems.org"` in your `Gemfile`s, as gems and open-source projects write it, make this repository Bundler's mirror of rubygems.org once per machine:

```shell
bundle config set --global mirror.https://rubygems.org {{.RegistryURL}}
```

Bundler then sends every request of that source here and still writes `remote: https://rubygems.org/` into `Gemfile.lock`, so a machine without the mirror installs the same gems from rubygems.org.{{if eq .Class "remote"}} The mirror fits a remote of rubygems.org; a remote of another source has its own address in the `Gemfile`.{{end}}{{end}}{{end}}
