Below the API, Quader answers in Hex's term format and Mix prints the sentence; a refused registry file shows only its status.

| Status | Code | Why | What to do |
|---|---|---|---|
| 401 | `unauthenticated` | No token, and the repository is not open to anonymous readers | Export `HEX_REPOS_KEY` as the snippets do |
| 401 | `invalid_token` | The token is malformed, unknown, expired or revoked | Create a new token |
| 403 | `forbidden` | The token lacks the permission: deploy to publish | Ask for the permission, or use a token whose scope includes it |
| 404 | `not_found` | The package or release does not exist here or is hidden from you | Check the name and the members of a virtual repository |
| 405 | `no_deploy_target` | A publish to a virtual repository without a deployment target | Publish to one of its local members |
| 422 | `hex_invalid_package` | The tarball is no Hex package Quader reads, or its checksum is wrong | Build it again; the sentence names the field |
| 422 | `hex_version_exists` | The version is published, or lies in the trash | Publish a new version |
| 502 | `hex_upstream_unverified` | The upstream's file failed a check of its signature, freshness or name; nothing was kept | Tell an administrator |

A failed signature check of a registry file means the client holds another key than the repository signs with: fetch `public_key` again and set the repository again. A request to hex.pm's API during the setup means `--no-oauth-exchange` was left out.
