A generic remote repository{{if .Repository}}, `{{.Repository}}`,{{end}} fetches a file from the HTTP folder its upstream URL names the first time someone asks for it, stores it, and serves the stored file from then on. Any HTTP client reads it: curl, wget, PowerShell, a build tool.

- The path below `{{.RegistryURL}}` is appended to the upstream URL as it is. A query is never sent upstream.
- {{if eq (index .Facts "followChanges") "no"}}A stored file never changes. When the upstream changes a file at the same path, delete the stored file and the next download fetches it again.{{else}}A stored file follows its upstream{{if not (index .Facts "followChanges")}}, unless the repository's settings switch that off{{end}}: after the repository's metadata period, the next request asks the upstream what it has at the same path, and fetches the file again where the answer names another one by its digest, length, time of last change or entity tag. Where the answer states none of these, or the upstream does not answer, the stored file is served.{{end}}
- A path the upstream redirects to another path of its own host, such as GitHub's `releases/latest/download/<file>`, is a name that moves: the file is stored under the path it leads to, and the name is asked again after the repository's metadata period, one hour unless an administrator changed it.
- A file the upstream does not have is remembered for half an hour; asking again within that time answers `404` without asking the upstream.
- A folder lists what the repository has stored, never the upstream's folder. Uploading answers `405`.
- `<file>.sha256` (`.sha512`, `.sha1`, `.md5`) is the upstream's checksum file where it has one, else the digest Quader computed of the stored file.{{if index .Facts "flutterSDK"}}

### The Flutter SDK

This repository holds what the Flutter SDK downloads for itself: its engine, its Dart SDK and its tools. Set `FLUTTER_STORAGE_BASE_URL` to `{{trimslash .RegistryURL}}`, without a slash at the end, where `flutter` runs: in your shell's profile or the CI job's environment. Packages come from a pub repository, which `PUB_HOSTED_URL` names. A `403` with `not_allowed_in_repository` names a folder this repository does not deliver; someone who manages it can allow the folder.{{if .AsksCredential}}

The SDK sends no token, and this repository asks for one. Someone who manages the repository opens it to the SDK: set the level of its artifacts to Public.{{end}}{{end}}
