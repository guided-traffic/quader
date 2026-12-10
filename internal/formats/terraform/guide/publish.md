Pack the module's directory into a `.tar.gz` or a `.zip` archive with its configuration files at the archive's root, and upload it with `PUT` to its address and version:

```sh
tar -czf network.tar.gz -C ./network .
curl -fsS --config - -T network.tar.gz "{{.RegistryURL}}upload/modules/acme/network/aws/1.2.0" <<EOF
header = "Authorization: Bearer ${QUADER_TOKEN}"
EOF
```

A publish needs a token that may deploy to the repository. The answer is `201` with the module's address, its version, the archive's type and its SHA-256.

- The archive holds regular files and directories only, no link and no name that leaves the archive, and at least one `*.tf`, `*.tf.json`, `*.tofu` or `*.tofu.json` at its root; anything else is refused with `422` and the rule that failed, and nothing is stored.
- A leading `v` of the version is dropped; build metadata (`+…`) is refused.
- Publishing the same bytes again answers `200`. Other bytes under a stored version are refused with `409 terraform_version_exists`, and the number of a deleted version with `409 terraform_version_deleted`.
