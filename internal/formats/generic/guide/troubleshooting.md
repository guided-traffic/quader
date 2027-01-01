Every error answer below `/files/` is a JSON problem (`application/problem+json`) with `status`, `title`, `detail` and `code`. {{if eq .Client "wget"}}wget prints the status, for example `ERROR 404: Not Found.`, exits with status 8 and leaves the body out: add `--content-on-error --output-document -` to read the code.{{else if eq .Client "powershell"}}`Invoke-WebRequest` stops with an error that names the status, and in PowerShell 7 the body is in `$Error[0].ErrorDetails.Message`: the code is there.{{else}}With `--fail` curl prints only the status, for example `curl: (22) The requested URL returned error: 404`, and leaves the body out: send the request again without `--fail`, or with `--fail-with-body` instead (curl 7.76 and later), to read the code.{{end}} The table lists what each code means in Quader, by status.

| Status | Code | What it means in Quader | What to do |
|---|---|---|---|
| 400 | `invalid_path` | The path has an empty, `.` or `..` segment, a NUL, a backslash, a control character or a bidirectional control (a character such as U+202E that displays the name in another order), is not valid UTF-8, or is longer than 2048 bytes or has a segment longer than 255 bytes; or the request uploads to or deletes the root of the repository | Correct the path; encode a space as `%20` |
| 400 | `invalid_header` | `Content-Type` is not a media type or is longer than 255 bytes, or `Repr-Digest` is not of the form `sha-256=:<base64>:` | Correct the header |
| 400 | `malformed_request` | The body is shorter or longer than its `Content-Length`, a folder is created with a body, or the `limit` of a listing is not a number of 1 or more | Upload the file again; create a folder without a body |
| 400 | `invalid_cursor` | The `cursor` of a listing is not one Quader issued | Start the listing again |
| 401 | `credentials_required` | The request carries no credential, and anonymous access is off or this endpoint takes no anonymous requests | Set `{{.TokenEnvVar}}` in the environment the client runs in, and run the configure snippet there while it is set |
| 401 | `unauthenticated` | The request carries no credential, and the repository is not open to anonymous readers | As above |
| 401 | `invalid_token` | The token is unknown, malformed, expired or revoked, or `{{.TokenEnvVar}}` is empty; Quader does not say which | Check the variable; create a new token |
| 401 | `principal_disabled` | The owner of the token is disabled | Ask an administrator |
| 403 | `forbidden` | The token is valid and lacks the permission: deploy to upload, overwrite to replace a file with other bytes, delete to delete, on every item of a folder; read, where an administrator chose not to hide the existence of repositories. A write to a repository key that does not exist gets the same answer | Ask for the permission, or use a token whose scope includes it; check the repository key |
| 403 | `not_admitted` | An upload to a path the include or exclude patterns of the repository refuse; a download of such a path answers `404` | Use a path the patterns admit, or another repository |{{if eq .Class "remote"}}
| 403 | `not_allowed_in_repository` | A delivery rule of the repository refuses the path, so the upstream was not asked | Ask whoever manages the repository to allow the path |{{end}}
| 403 | `endpoint_read_only` | A write on an endpoint with exposure rules | Upload through the default endpoint |
| 404 | `not_found` | The file does not exist here or is hidden from you: you may not read it, the repository's patterns or an exposure rule of this endpoint hide it, or the repository key names no repository you may read | Check the path and the key; ask whoever manages the repository whether you may read it |
| 404 | `repository_disabled` | The repository is disabled | Ask an administrator |
| 404 | `repository_not_found` | The repository is being deleted | Use another repository |{{if eq .Class "remote"}}
| 404 | `not_cached_offline` | The repository is offline and has not stored the file | Ask whoever manages the repository to switch it online |
| 405 | `method_not_allowed` | An upload: a remote repository fetches its files from its upstream and takes none; or a method other than `GET`, `HEAD` and `DELETE` | Upload to a local repository |{{else if eq .Class "virtual"}}
| 405 | `method_not_allowed` | A delete, or a method other than `GET`, `HEAD` and `PUT` | Delete the file in the member that holds it |
| 405 | `no_deploy_target` | An upload, and the repository has no deployment target to take it | Upload to a local member, or ask whoever manages the repository to choose a deployment target |{{else}}
| 405 | `method_not_allowed` | A method other than `GET`, `HEAD`, `PUT` and `DELETE` | Use one of them |{{end}}
| 409 | `path_conflict` | A path names a file or a folder, never both: the upload would put a file below a file, a file where a folder is, or a folder where a file is | Choose another path, or delete what is in the way |
| 409 | `conflict` | The uploaded bytes differ from the `Repr-Digest` sent with them; nothing was stored | Upload again; when it persists, the file changed between computing the digest and the upload |
| 412 | `precondition_failed` | An upload with `If-None-Match: *` to a path that exists, or a download whose `If-Match` or `If-Unmodified-Since` does not hold | Nothing, for an upload that must not replace; else send the request without the condition |
| 413 | `payload_too_large` | The upload is larger than the limit of the installation or of the repository, 10 GiB by default | Ask an administrator about the limits |
| 416 | `range_not_satisfiable` | The `Range` starts at or beyond the end of the file; `Content-Range` names the size | Ask for a range within the file; for a resumed download of a complete copy, nothing |
| 429 | `rate_limited` | Too many requests on this endpoint, or too many rejected credentials from your address | Wait for the period of `Retry-After`; fix the token if a script keeps sending a wrong one |{{if eq .Class "remote"}}
| 502 | `upstream_error` | The upstream answered with an error status of its own | Check the repository's upstream URL; retry later |
| 502 | `upstream_content_type_blocked` | The upstream answered with a media type the repository does not take, such as an HTML page where a file was expected | Check that the path names a file of the upstream, not a page about it |
| 502 | `upstream_item_too_large` | The file is larger than the repository's artifact limit, so it was not fetched | Ask whoever manages the repository about the limit |
| 502 | `egress_denied` | The upstream's address is one the repository may not reach, such as a private address an administrator did not allow for it | Ask an administrator |
| 503 | `upstream_assumed_offline` | The upstream failed several times in a row, so Quader does not ask it for a while and serves only what it stored | Retry after the period of `Retry-After` |
| 503 | `upstream_pause` | The upstream asked Quader to wait before it asks again, and the file is not stored | Retry after the period of `Retry-After` |{{end}}
| 503 | `unavailable` | The replica has no room to take the upload now, or concurrent requests are changing the same path | Retry after the period of `Retry-After` |
| 503 | `content_unavailable` | The stored object of the file is missing; when it failed Quader's verification instead, the status is `500` | Retry later; tell an administrator when it persists |
| 503 | `object_store_unavailable` | Quader cannot reach its object store | Retry later |
| 503 | `database_unavailable` | Quader cannot reach its database | Retry later |
| 503 | `authz_stale` | The replica could not confirm that its permissions are current | Retry after the period of `Retry-After` |
| 503 | `server_busy` | The replica that answered is at its concurrency limit | Retry |
| 503 | `shutting_down` | The replica that answered is stopping | Retry |
