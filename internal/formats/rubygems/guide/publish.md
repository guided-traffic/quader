Name this repository in the gem's `.gemspec`, so that `gem push` refuses to send the gem anywhere else, rubygems.org included:

```ruby
spec.metadata["allowed_push_host"] = "{{gemhost .RegistryURL}}"
```

`gem push <file>.gem --host {{gemhost .RegistryURL}}` sends the `.gem` that `gem build` made; the address has no trailing slash. gem takes the token from `GEM_HOST_API_KEY`, or from its credentials file (`~/.gem/credentials`, mode `0600`), whose line `{{gemhost .RegistryURL}}: <token>` keys it by the address. Quader reads the `.gem` whole and checks its name, version, platform and dependencies before anything is stored. The same `.gem` again is accepted; another file of a published version and platform is refused with `409`.{{if eq .Class "virtual"}} The virtual repository passes the push to its deployment target.{{end}}

A gem with native code is pushed once per platform, each file under the same version. With RubyGems 4.1 or later, `gem build --content-addressable` makes one per platform and Ruby from a gemspec with `required_ruby_version = "~> 4.0.0"`; push each file as it is. **Upload gem** on the repository's page takes a `.gem` too, with the same checks.
