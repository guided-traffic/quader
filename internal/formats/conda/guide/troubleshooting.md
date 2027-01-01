Quader answers a refusal with a problem document; conda, mamba and pixi print the status and a line of their own, not the document. `curl --fail-with-body` prints it.

| Status | Code | Why | What to do |
|---|---|---|---|
| 400 | `conda_invalid_package` | The file is no conda package Quader can read, or its `index.json` contradicts its path or names a dependency that is no match spec; or reading it took Quader longer than 30 s, a limit of its own | Build the file again; the detail names the rule. Where it names the time, publish the file again later, or build it with `info/` first in the archive |
| 401 | `credentials_required` | The request carries no credential, and the repository is not open to anonymous readers | Write the `~/.netrc` line of the configure snippets |
| 401 | `invalid_token` | The token is malformed, unknown, expired or revoked | Create a new token and write the line again |
| 403 | `forbidden` | The token is valid and lacks the permission: write to publish | Ask for the permission, or use a token whose scope includes it |
| 403 | `shadows_remote_package` | The first file of this name would replace a package a remote member of a virtual repository serves | A holder of manage publishes it, or claims the name first |
| 404 | `not_found` | The file, the subdir or the channel does not exist here or is hidden from you | Check the address; a subdir without packages is answered with `404` and read as empty |
| 405 | `method_not_allowed` | A publish to a remote repository | Publish to a local repository, or through a virtual one |
| 405 | `no_deploy_target` | A publish to a virtual repository without a deployment target | Publish to one of its local members |
| 409 | `conda_file_exists` | The channel holds this file name with other bytes, or held it and it is in the trash | Publish a new build number |
| 409 | `conda_name_full` | The package's list in this subdir is as large as Quader reads one; no setting raises that | Delete builds nobody needs, by hand or with a cleanup rule |
| 502 | `upstream_error` | The upstream could not be read, or its index names a place of its own for its files, which would send you past Quader; the answer says which | Tell an administrator |
| 502 | `upstream_integrity_mismatch` | The upstream sent a file whose `sha256` or size is not its record's; nothing was kept | Tell an administrator; do not work around it |
| 502 | `upstream_package_mismatch` | The upstream's shard or file names another package than the one asked for, or Quader could not read the file, within 30 s for one; the answer says which. Nothing was kept | Tell an administrator |
| 503 | `unavailable` | A virtual repository's classic index is being built | The client retries after `Retry-After`; clients that read shards are not affected |
| 503 | `unavailable` | The answer says that the repository holds more package names in this subdir than Quader decides for one caller, and you may read only some of them; no setting raises that | Ask for the right to read the whole repository |

conda's `UnavailableInvalidChannel` names a channel whose `noarch/repodata.json` answered `404`: the address is not a repository's, or it names a preset repository of the project upstream that is off: a configuration written while the preset of `conda-forge` or `bioconda` was on still sends that name there through `custom_channels` (mamba also through `mirrored_channels`, pixi through `[mirrors]`) after an administrator switched it off. Write the setup again; it names only the presets that are on. `HTTP 401 Unauthorized … The credentials you have provided for this URL are invalid` (conda), `status: 401` (mamba) and `401 Unauthorized` (pixi) mean the `~/.netrc` line is missing, names another host, or holds a token Quader refuses.
