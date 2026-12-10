# The provider fixture of internal/formats/terraform

`terraform-provider-inventory_0.3.0_linux_amd64.zip` (547 bytes, SHA-256
`9f0684dea6f32bf7bc9caaeea6699e7a86bfb038824862e304a6dbbc690aaa6b`) was made on 2026-12-10 with Info-ZIP's `zip -X` of macOS from
four entries, all stored:

| Entry | Bytes |
|---|---|
| `terraform-provider-inventory_v0.3.0` (mode 0755, a shell script) | 44 |
| `LICENSE` | 43 |
| `docs/` (a directory entry) | 0 |
| `docs/README.md` | 12 |

Its `h1:` hash, `h1:dg9xJDB72hAZpUub/ISvdj368WnsggZcvdwBWL2RSDM=`, was computed by Terraform 1.15.8 itself, without a registry or the
network, in two ways that gave the same line in `.terraform.lock.hcl`:

1. the zip copied into a packed filesystem mirror as
   `mirror/quader.example.com/acme/inventory/terraform-provider-inventory_0.3.0_linux_amd64.zip` (and as `…_darwin_arm64.zip`), a
   configuration requiring `quader.example.com/acme/inventory` `0.3.0`, and
   `CHECKPOINT_DISABLE=1 TF_CLI_CONFIG_FILE=/dev/null terraform providers lock -fs-mirror=mirror -platform=linux_amd64 -platform=darwin_arm64`;
2. `terraform init` with a CLI configuration whose `provider_installation` holds only that `filesystem_mirror`.

The directory entry is there on purpose: Terraform hashes the unpacked directory, so the entry adds nothing. Hashing every entry of
the zip, the directory included, gives `h1:82MYK4TwKaizCdpyEceTGXo/HCRPdHZHi5ldOZ5gCj8=`, which Terraform did not write.
