Pack the module's directory into a `.tar.gz` or a `.zip` archive with its configuration files at the archive's root, and upload it with `PUT` to its address and version:

```sh
tar -czf network.tar.gz -C ./network .
curl -fsS --config - -T network.tar.gz "{{.RegistryURL}}upload/modules/acme/network/aws/1.2.0" <<EOF
header = "Authorization: Bearer ${QUADER_TOKEN}"
EOF
```

A provider's version is the files of its release, as goreleaser builds them for a provider: a zip per platform, `terraform-provider-<type>_<version>_<os>_<arch>.zip` with the executable `terraform-provider-<type>…` at its root, the manifest `terraform-provider-<type>_<version>_manifest.json` with the plugin protocols (`5.0` without one) and, where the release has them, its `SHA256SUMS` and the signature of it. Upload them with one `PUT` of a multipart body, each file a part under its own name:

```sh
set --
for f in dist/*.zip dist/*_manifest.json dist/*_SHA256SUMS dist/*_SHA256SUMS.sig dist/*_docs.tar.gz; do
  if [ -e "$f" ]; then set -- "$@" -F "file=@$f"; fi
done
curl -fsS --config - -X PUT "$@" "{{.RegistryURL}}upload/providers/acme/inventory/0.3.0" <<EOF
header = "Authorization: Bearer ${QUADER_TOKEN}"
EOF
```

A publish needs a token that may deploy to the repository. The answer is `201` with the address and the version, a module's archive type and SHA-256, a provider's protocols, the ID of the key that signed it and the `zh:` and `h1:` hashes of each platform.

- A module's archive holds regular files and directories only, no link (Terraform and OpenTofu create none when they unpack it; `tar -h`, or `zip` without `-y`, packs the files the links name) and no name that leaves the archive, and at least one `*.tf`, `*.tf.json`, `*.tofu` or `*.tofu.json` at its root; anything else is refused with `422` and the rule that failed, and nothing is stored.
- Quader writes a provider version's `SHA256SUMS` from the zips it received and signs it with the repository's key: that is the signature the clients check. An uploaded `SHA256SUMS` must name every uploaded zip with its SHA-256; it and its signature are kept with the version as the publisher's. The platforms of a version are uploaded together: none is added later.
- The provider's documentation goes with it as `terraform-provider-<type>_<version>_docs.tar.gz`, the `docs/` folder that `tfplugindocs` writes, packed from the provider's root: `tar -czf dist/terraform-provider-inventory_0.3.0_docs.tar.gz docs`. Its Markdown pages are shown with the version; an archive with a link, a name that leaves it or no page is refused with `422 terraform_invalid_docs` and nothing is stored.
- A leading `v` of the version is dropped; build metadata (`+…`) is refused.
- Publishing the same bytes again answers `200`. Other bytes under a stored version are refused with `409 terraform_version_exists`, and the number of a deleted version with `409 terraform_version_deleted`.
