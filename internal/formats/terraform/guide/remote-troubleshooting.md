| What happens | Why | What to do |
|---|---|---|
| `init` still asks the public registry | The CLI configuration file holds no `provider_installation` block, or the client reads another file (`TF_CLI_CONFIG_FILE`) | Append the block of the snippet to the file the client reads |
| The mirror answers `401` | The repository is not public and no `credentials` block names a valid token for `{{hostport .RegistryURL}}` | Write the block again with a valid token, the host and port as the snippet spells them |
| The mirror answers `404` for a provider | The provider's hostname is not the registry this remote caches, or the registry has no version of it | Install a provider of another registry through a `direct` block or a remote of that registry |
| The mirror answers `502` with `terraform_upstream_unverified` | The version's signature or checksums did not verify with the keys the registry names; nothing of it was stored | Pin another version and tell your administrator: the registry served a release that does not verify |
