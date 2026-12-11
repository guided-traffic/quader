The clients find a mirror in the `provider_installation` block of their CLI configuration file: `~/.terraformrc` (`%APPDATA%\terraform.rc` on Windows) for Terraform, `~/.tofurc` (`%APPDATA%\tofu.rc`) for OpenTofu. The snippet above appends it:

```hcl
provider_installation {
  network_mirror {
    url = "{{.RegistryURL}}mirror/v1/"
  }
}
```

With the block, every provider comes through this repository. A configuration that also needs providers of another registry adds a `direct` block, and the `include` and `exclude` patterns of the two blocks divide the providers between them.
