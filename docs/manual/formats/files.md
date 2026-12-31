# Generic files

Browse, upload, download and delete files in a generic repository, in the browser or with curl, wget and PowerShell.

A remote caches the files of an HTTP server and a virtual repository serves repositories of every format: see
[Generic remote and virtual repositories](files-remote-and-virtual.md).

![Set up client of a generic repository: the client, the token and the step Configure with the function quader_curl](../shots/setup-generic.light.webp)

## Browse

A generic repository's page lists its root with **Name**, **Size** and **Last change**; select a folder to open it, the path above to go back. Each has its own address. A folder loads 200 entries at a time with **Load more**; **Filter files** searches the entries loaded.

A repository of a package format lists its packages instead; its raw files are behind **More actions** › **Files**.

A file's page shows its path, **Download**, **Delete**, **Size**, **Media type**, who created and changed it when, and its [malware scan](../security/malware-scanning.md) state. **Details** adds every checksum, the downloads, the last downloader if you manage the file, and the API request.

| Action | Where | Permission |
|---|---|---|
| Download | **Download** on the file's page | read |
| Copy a client's download command | **Download with a client**, the arrow beside **Download**, or **Download** in the file's row | read |
| Upload files, create a folder | **Upload files** and **New folder** above a folder's list | deploy on the folder |
| Replace a file with other bytes | **Replace files that already exist** in the upload dialog | deploy and overwrite |
| Delete a file, a folder | **Delete** on the file's page; **More actions for this folder** › **Delete folder** | delete on every file in it |
| Copy or move a file, a folder | **More actions** beside **Delete** on the file's page; **More actions for this folder** › **Copy to…** or **Move to…** | read on it, for a move delete too, deploy where it lands |

**Download** uses your sign-in and needs no token. A file the malware scan or the signature gate refuses offers none; its address answers with the reason.

A stored file is not listed and answers `404` when:

| Why | Who still sees it |
|---|---|
| You may not read it, or an [endpoint's rules](../operate/endpoints.md#exposure-rules) hide it | – |
| A [claim](../administer/repositories.md#protection-against-dependency-confusion) keeps its name from the remote | Holders of **manage**; **delete** removes it; nobody downloads it |
| A remote fetched it for an undecided request | Holders of **manage** |

## Upload, create and delete in the browser

1. Open the folder to upload into and select **Upload files**.
2. Check **Target folder**; missing folders are created.
3. Drop files or select **Choose files**, tick **Replace files that already exist** if you mean to, and select **Upload**.

The browser computes each file's SHA-256 and Quader checks it on arrival. It uploads files up to [`ui.deploy.max_upload_bytes`](../reference/configuration.md#ui); clients take files up to [`storage.upload.max_size`](../reference/configuration.md#storage). The repository's include and exclude patterns, which match paths, can refuse one.

**New folder** takes a name; `2026/q4` creates the folders in between. Deleting asks first, and a folder of more than 100 items asks you to type its name. The question says where the files go: to the [trash can](../use/trash-can.md), restorable for the days an administrator set (14 by default), or deleted for good when the trash can is off. A very large folder is deleted by a background job, and the folder above shows its progress.

## Copy and move

**Copy to…** and **Move to…** open a dialog: choose **Target repository** and **Target folder**, check **Lands at**, then select
**Dry run** and **Copy** or **Move**. Large copies run in the background.

Only files you could download are taken; release held ones first. Unreadable ones are counted.

## With curl, wget or PowerShell

Every file has the address `<base URL>/files/<project>/<repository>/<path>`. A path has at most 2,048 bytes, a name 255:

| Method | On a file | On a folder (address ends with `/`) |
|---|---|---|
| `GET` | Downloads it | Lists the entries you may read: JSON, or a page in a browser |
| `HEAD` | Size, checksums and dates | The same for the listing |
| `PUT` | Uploads it; the folders on the way are created | Creates an empty folder |
| `DELETE` | Deletes it | Deletes the folder with everything below |

The configure snippet keeps the token off every command line. For curl it defines `quader_curl`, which hands the header over standard input, so it cannot upload from standard input; wget's `quader_wget` writes it into a file only you can read, and PowerShell's `$QuaderHeaders` holds it for the session:

```shell
quader_curl() {
  curl --silent --show-error --config - "$@" <<EOF
header = "Authorization: Bearer ${QUADER_TOKEN}"
EOF
}
FILE="https://quader.example.com/files/web/assets/releases/app-1.2.0.tar.gz"   # example
quader_curl --fail --location --output app-1.2.0.tar.gz "$FILE"
quader_curl --fail --continue-at - --output app-1.2.0.tar.gz "$FILE"            # resume
quader_curl --fail --upload-file app-1.2.0.tar.gz --header "If-None-Match: *" "$FILE"
quader_curl --fail --upload-file app-1.2.0.tar.gz --header 'Quader-Properties: ci.run="8812"' "$FILE"   # with a property
quader_curl --fail "https://quader.example.com/files/web/assets/releases/?limit=100"
# By checksum: no bytes sent if Quader holds them and you may download them; 404 content_not_found: upload instead
SUM="$(openssl dgst -sha256 -binary app-1.2.0.tar.gz | base64)"
quader_curl --fail --request PUT --header "Quader-Deploy-By-Checksum: ?1" --header "Repr-Digest: sha-256=:$SUM:" "$FILE"
```

- **Download.** `ETag` is the SHA-256 in hexadecimal; compare a resumed copy with it, since Quader checks only a whole transfer. Each **Install** step also checks a download against its SHA-256. `?stats=false` keeps a download out of the statistics.
- **Upload.** `201` stores a new or replaced file, `200` finds the same bytes. An upload by checksum counts, and is audited, as a download of its source. `If-None-Match: *` never replaces a file (`412` when the path exists); a `Repr-Digest` header has Quader check your SHA-256 (`409` if it differs).
- **Media type.** Without `Content-Type`, Markdown, text, JSON, YAML, TOML and CSV are recognized by their extension, anything else is `application/octet-stream`. Files are served as downloads, never as pages.
- **List.** A page holds 1,000 entries (`limit` up to 10,000); `nextCursor` goes on as `cursor`.
- **Properties.** The header `Quader-Properties` or `;key=value` right after the repository key (`/files/web/assets;build.number=17/…`) stores [properties](../use/properties.md) with the file; this needs **annotate** too.
- **Checksum files.** `<file>.sha256`, `.sha512`, `.sha1` and `.md5` answer the file's checksum in hexadecimal; no list shows them. An uploaded one is checked: `201` when it matches, `409` when not. One uploaded before its file fails that file's upload if they differ.

| Status | Code | Meaning |
|---|---|---|
| 401 | `invalid_token` | The token is unknown, expired or revoked, or the variable is empty |
| 403 | `forbidden`, `not_admitted` | The token lacks the permission, or the patterns refuse the path |
| 404 | `not_found` | The file, repository or project is missing, or you may not read it |
| 409 | `conflict`, `checksum_mismatch`, `path_conflict` | Bytes differ from the `Repr-Digest` or a checksum file; a file where a folder is, or the reverse |
| 413 | `payload_too_large` | Over the installation's or repository's limit |
| 422 | `reserved_property` | A property key below `quader.` or a format's namespace |

Other codes: [Error codes](../reference/error-codes.md).

## Publish a file only its address opens

Check **Unlisted** under **Visibility level** in the repository's settings (the level Internal or Public). Whoever reads the repository
by its level then opens a file by its exact address and sees no list of its files, here or at a Bastion; members see everything.

| A reader by the level asks | Answer |
|---|---|
| A file's address, `GET` or `HEAD` | The file |
| A folder, with or without its `/`, the root, a missing file, a remote's **Downloads** | `404 not_found`, the same for any path |
| The repository's page in the browser | Name, description, "This repository lists no files."; no tabs **Upstream** and **Downloads** |
| The repository at a Bastion | Not shown on its pages or in its sitemap |

- **The path is the secret.** Put a random segment into the path (`acme/2026-12/7f3c9e2a/export.zip`); `release.zip` is found by
  guessing. A guess that misses counts as a refused request, and enough of them block the caller for a while.
- **Withdraw a file** by deleting or moving it; a Bastion may serve it for up to ten minutes after.
- The path appears in request logs and audit events, which operators and auditors read.

```shell
curl -fsSLO "https://quader.example.com/files/web/partner-drops/acme/2026-12/7f3c9e2a/export.zip"   # example
```

## Share a file by link

**Who:** whoever may download and upload the file, signed in in the browser

**Share by link** stands on a file's page, at the end of its row, and at a version's file of an npm, NuGet, Ansible or Debian
repository. It makes a link that opens the file to anyone who holds it, without signing in:
`https://quader.example.com/files/-/qdr_lnk_…/<name>` (example).
The link's random part is the secret, so it also works for a private repository, and at each Bastion that distributes the repository.

![The dialog Share by link of a file: a new link at the Bastion's and the installation's address, and the file's links](../shots/file-share-link.light.webp)

| What | How |
|---|---|
| Share it | Copy the link at the address the recipient reaches: a Bastion's for someone outside your network |
| See its use | The list counts the links and shows each one's downloads, use and maker; **Load more** continues it |
| Make one | **Create link** in the browser; a token or a pipeline makes none. A sign-in older than an hour is asked again |
| Lost it | **Show link** shows a link you made again; another person's link is not shown to you |
| End it | **Revoke** in the row's menu, yours or another's; deleting the file does too |
| See all of a repository | The repository's **Settings › Shared links** |
| **Paused** | Its creator can no longer download or upload it (removed from the project, disabled): it opens nothing until they can again |
| Found one somewhere | Hand it in at `POST /api/v1/tokens/revoke`: it is revoked, no sign-in needed |

- A link has no expiry and can be passed on.
- A Bastion stops serving a revoked or paused link within seconds.
- Replacing the file keeps its links: they serve the new bytes.

## Settings

**Who:** the project's Owner, and holders of `repositories:write-config`

A local repository has **Unlisted** and the advanced **Module layout**: with **Maven 2 layout**, a
[cleanup rule](../administer/cleanup-rules.md) keeps each module's newest versions, and `…/generic/latest-version?module=org.acme:app`
answers its latest, or `404` when 100 folder listings show none. A remote has **Reach private addresses** ([Generic remote and virtual repositories](files-remote-and-virtual.md#a-remote-of-an-http-server)); the other settings: [Managing repositories](../administer/repositories.md). Behind exposure rules, uploads and deletes answer `403 endpoint_read_only`: use the main address.
