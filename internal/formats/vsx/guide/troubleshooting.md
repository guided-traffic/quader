An editor shows no status or code; it reports a refused install as an extension not found or as a failed download. Quader's answer names the reason:

| Status | Code | Why | What to do |
|---|---|---|---|
| 401 | `unauthenticated` | The request carries no token, and the repository is not public | {{if eq .Client "code-server"}}Set `authorizationHeaderToken`{{else}}Make the repository public; this client sends no token{{end}} |
| 401 | `invalid_token` | The token is malformed, unknown, expired or revoked | Create a new token |
| 403 | `forbidden` | The token is valid and lacks **read** | Ask a manager of the repository for the role |
| 403 | `not_allowed_in_repository` | The repository's delivery rules block the extension or the version | Ask a manager of the repository |
| 404 | `not_found` | The extension or the version does not exist here, is hidden from you, or is younger than the minimum release age | Check the ID; wait for the age |
| 400 | `vsx_invalid_name`, `vsx_invalid_version`, `vsx_invalid_platform` | The path names no ID, version or target platform Open VSX accepts | Check the ID, such as `redhat.vscode-yaml` |
| 403 | `vulnerability_blocked`, `malware_found` | A malicious-extension report names the version, or the scan found malware | Do not install it |
| 502 | `upstream_error` | The upstream answered with an error, and nothing is stored | Retry later; tell an administrator when it persists |
| 502 | `upstream_integrity_mismatch`, `vsx_upstream_signature_invalid` | The upstream's file failed a check; nothing was kept | Tell an administrator; do not work around it |

"Can't install '<id>' extension since it was reported to be problematic" comes from the editor: the repository's control manifest lists the extension as blocked.
