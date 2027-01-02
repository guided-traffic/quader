An editor shows no status or code; it reports a refused install as an extension not found or as a failed download. Quader's answer names the reason:

| Status | Code | Why | What to do |
|---|---|---|---|
| 401 | `unauthenticated` | The request carries no token, and the repository is not public | {{if eq .Client "code-server"}}Set `authorizationHeaderToken`{{else if and (eq .Client "ovsx") (ne .Class "remote")}}Set `OVSX_PAT` for a publish; `ovsx get` sends no token and needs a public repository{{else}}Make the repository public; this client sends no token{{end}} |
| 401 | `invalid_token` | The token is malformed, unknown, expired or revoked | Create a new token |
| 403 | `forbidden` | The token is valid and lacks **read**{{if ne .Class "remote"}}, or **deploy** for a publish, **delete** for an unpublish{{if eq .Class "virtual"}} in its deployment target{{end}}{{end}} | Ask a manager of the repository for the role |
{{if ne .Class "local"}}| 403 | `not_allowed_in_repository` | The {{if eq .Class "virtual"}}remote member's{{else}}repository's{{end}} delivery rules block the extension or the version | Ask a manager of the repository |
{{end}}| 404 | `not_found` | The extension or the version does not exist here{{if ne .Class "local"}}, is hidden from you, or is younger than the minimum release age | Check the ID; wait for the age |{{else}} or is hidden from you | Check the ID |{{end}}
| 400 | `vsx_invalid_name`, `vsx_invalid_version`, `vsx_invalid_platform` | The path names no ID, version or target platform Open VSX accepts | Check the ID, such as `redhat.vscode-yaml` |
| 403 | `vulnerability_blocked`, `malware_found` | A malicious-extension report names the version, or the scan found malware | Do not install it |
{{if ne .Class "local"}}| 502 | `upstream_error` | The upstream answered with an error, and nothing is stored | Retry later; tell an administrator when it persists |
| 502 | `upstream_integrity_mismatch`, `vsx_upstream_signature_invalid`, `vsx_upstream_key_untrusted` | The upstream's file failed a check; nothing was kept | Tell an administrator; do not work around it |
| 503 | `object_store_unavailable` | Quader cannot reach its object store, so the extension's list of versions could not be stored | Retry later; tell an administrator when it persists |
| 507 | `quota_exceeded` | Quader's object store is full, so the extension's list of versions could not be stored | Tell an administrator, who makes room |{{end}}{{if eq .Class "virtual"}}
{{end}}{{if ne .Class "remote"}}| 400 | `vsx_invalid_package` | The published file is no `.vsix`, or its manifest and its `package.json` name different extensions or versions | Package the extension again with vsce |
| 403 | `shadows_remote_package` | A public extension of the same ID is served beside this repository | Publish under a publisher of your own, or ask a manager of the repository |
| 409 | `vsx_version_exists` | The version was published before with other bytes, or it lies in the trash | Publish a new version, or restore it from the trash |
| 413 | `payload_too_large` | The `.vsix` is larger than 256 MiB, or one of its lists or members is too large; the answer names the bound | Leave files out with `.vscodeignore` |{{end}}{{if eq .Class "virtual"}}
| 405 | `no_deploy_target` | The virtual repository has no deployment target | Publish to a local repository, or ask a manager of the repository to set one |{{end}}

`Can't install '<id>' extension since it was reported to be problematic` comes from the editor: the repository's control manifest lists the extension{{if eq .Class "remote"}} as blocked{{else if eq .Class "virtual"}} as blocked in every remote member that would serve it, or every version of it was reported as malicious{{else}}, because every version of it was reported as malicious{{end}}.
