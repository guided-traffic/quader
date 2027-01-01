# Generic remote and virtual repositories

Cache the files of an HTTP server in a generic remote, and serve repositories of every format behind one generic virtual address.

## A remote of an HTTP server

**Who creates it:** the project's Owner, and holders of `repositories:write-config`

A generic remote fetches a file from the HTTP folder its **Upstream URL** names the first time someone asks for it, stores it, and serves
it from then on. Once an hour, when the file is read, it asks the server whether the file changed.

![A new generic remote: GitHub releases pressed, the test of the folder refused with 404 and the field to try a file below it](../shots/new-generic-remote.light.webp)

1. **New repository** › **One repository** › **Generic** › **Remote**. **GitHub releases** (`https://github.com/`) is in the field; choose
   **Flutter SDK** for [Flutter's own downloads](#the-flutter-sdks-downloads), or type another server's folder, such as `https://downloads.example.com/tools/` *(example)*.
2. Set **Authentication** if the server asks for a login, then **Test connection**. Many servers refuse a folder's address with `403` or
   `404`: name a file below it under **File below the address** and select **Try a file**.
3. **Create repository**. The files' address is `<base URL>/files/<project>/<repository>/<path>`; the path is appended to the upstream URL.

| What | Behaviour |
|---|---|
| A stored file | When it is read after the metadata period, one hour by default, a small request asks the server for the file's digest, size, date and tag. Where they differ, the new file replaces the stored one, together with its checksum and signature files |
| The server does not answer, or no longer has the file | The stored file is served |
| A server that states none of the four | The stored file stays; delete it, and the next download fetches the new one |
| A name that redirects | A path the server redirects within its own host, such as `releases/latest/download/<file>`, is asked again after the metadata period. A download in the background does not follow it |
| A missing file | Remembered for half an hour: asking again answers `404` without asking the server |
| A folder | Lists what the repository has stored, never the server's folder |
| `<file>.sha256` and the others | The server's checksum file where it has one, else the digest Quader computed; `404` for a file the repository's rules do not deliver |
| `HEAD` of a file not yet stored | `Repr-Digest` with the SHA-256 the server states in `Repr-Digest` or `X-Checksum-Sha256`; once stored, Quader's own |
| An upload | `405 method_not_allowed`: a remote takes no files |
| A query string | Never sent to the server |

- **What it delivers:** the tab **Upstream** shows the mode and **Rules**; a rule allows or blocks a path pattern such as `nightly/**`
  (`*` within a folder or file name, `**` across folders). **Only what is allowed** fetches nothing no rule allows. There is no search,
  request or download ahead. See
  [delivery rules](../administer/remote-repositories.md#delivery-of-a-remote-repository).
- **Keep the first copy:** turn **Follow files the upstream changes** off, under **Settings › Generic repository settings** or, for a new
  repository, **Advanced settings**; a stored file then stays until someone deletes it. The period is **Metadata cache period in seconds**
  of the upstream's settings.
- **What it replaced:** the [audit log](../reference/audit-events.md) lists `proxy.upstream_replaced`, "Upstream replaced a stored file", with
  the path and what the server stated before and now.
- **What it fetched:** the tab **Downloads** lists the files fetched in the background after a client's `HEAD` and the fetches that
  failed, each with its cause and **Retry**.
- **A server in your network:** a generic remote refuses private addresses (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16` and the
  others) unless **Upstream details** › **Reach private addresses** is on. Only a holder of `repositories:write-config` sets it, since
  the remote then reads any path a reader names below its URL.

| Status | Code | Meaning |
|---|---|---|
| 403 | `not_allowed_in_repository` | The delivery rules do not deliver the path |
| 404 | `not_cached_offline` | The repository is offline and has not stored the file |
| 502 | `upstream_error`, `upstream_moved`, `upstream_content_type_blocked`, `upstream_item_too_large` | The server answered with an error, a redirect that changed meanwhile, a refused content type, or a file larger than the limit |
| 502 | `egress_denied` | The address is in a range the remote may not reach |
| 503 | `upstream_assumed_offline`, `upstream_pause` | The server failed repeatedly, or asked Quader to wait; wait `Retry-After` |

### The Flutter SDK's downloads

`flutter` fetches its engine, the Dart SDK and its tools from the address in `FLUTTER_STORAGE_BASE_URL`, not from a pub repository. For a
team that reaches Quader alone:

1. Create a generic remote with **Flutter SDK**, or have an administrator switch on
   [`upstream/flutter-sdk`](../administer/upstream-registries.md).
2. Set the level of its artifacts to **Public**: the SDK sends no token.
3. Copy the line from the repository's **Set up client** into the profile of the shell, or the CI job, that runs `flutter`:

```sh
# example: the repository platform/flutter-sdk
export FLUTTER_STORAGE_BASE_URL=https://quader.example.com/files/platform/flutter-sdk
```

Packages come from a [pub repository](pub.md) through `PUB_HOSTED_URL`; set both.

A remote of another server with a delivery rule for `flutter_infra_release/**`, and a virtual repository over either remote, have the line
too. The virtual repository and every member must be **Public**.

The repository delivers two folders, `flutter_infra_release/` and `download.flutter.io/`: what the SDK reads (checked with 3.38.5 and
3.50.4). They stand under **Advanced settings** › **Delivery** when you create it, and on the tab **Upstream** afterwards.

If a newer SDK reads another folder, its download answers `403` with `not_allowed_in_repository` and names the path.
Allow the path's first folder on the tab **Upstream**, for example `new_folder/**` *(example)*. The audit log lists refused paths as `remote.delivery.refused`.

### Without a copy

Clear **Keep a copy of every downloaded artifact** in the section **Cache** of the settings when another cache already keeps the
files. Each download is then streamed from the server; Quader stores nothing.

| | Kept (default) | Not kept |
|---|---|---|
| Server requests | One per file, then the stored copy | One per download |
| Malware scan, download counts, file list | Yes | No: nothing is stored |
| A download in the audit log (`audit.record_downloads`) | Yes | Yes |
| While the server is down | The stored copy is served | One of the errors above |
| `HEAD` and the tab **Downloads** | A `HEAD` downloads the file in the background | Nothing is downloaded ahead |
| `<file>.sha256` the server lacks | Quader's digest | `404` |

A mirror and a **Malware scan** or **Signatures** gate need the copy: the box stays checked and read-only, and its tooltip says why.

## A virtual repository over every format

**Who creates it:** the project's Owner, and holders of `repositories:write-config`

A generic virtual repository puts local and remote repositories of **any** format behind one `/files/` address.

1. **New repository** › **One repository** › **Generic** › **Virtual**. **Members** lists the project's repositories of every format, each with its format.
   Add them and put them in order.
2. **Deployment target** starts at **None**, which makes the repository read-only. Choose a local generic member to take uploads.

| Asked | Answer |
|---|---|
| A file | The first member that has it: the local members in their order, then what the remote members stored, then the servers of the generic remote members you may fill. The header `Quader-Resolved-From` names the member |
| A file of a member of another format | Its stored files only, such as an npm tarball, under that format's checks; its upstream is never asked |
| `<file>.sha256` and the others | From the member that serves the file |
| A folder | The same folder of every member you may read, each name once; the page shows "from `<member>`" under each name |
| An upload | Goes to the deployment target and answers as it would; without one, `405 no_deploy_target` |
| A delete | `405 method_not_allowed`: delete in the member |

Browsing, the clients and the status codes they share with a local repository are on [Generic files](files.md).
