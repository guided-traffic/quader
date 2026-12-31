A generic virtual repository{{if .Repository}}, `{{.Repository}}`,{{end}} puts local and remote repositories of every format behind one address. A file below `{{.RegistryURL}}` is served by the first member that has it: the local members in their order, then what the remote members have stored, then the upstreams of the generic remote members you may fill. The answer's `Quader-Resolved-From` header names the member.

- A member of another format gives its stored files only, such as an npm tarball, under that format's own checks. Its upstream is never asked.
- `<file>.sha256` (`.sha512`, `.sha1`, `.md5`) comes from the member that serves the file.
- A folder lists the same folder of every member you may read, each name once, from the member that would serve it.
- An upload goes to the repository's deployment target, which answers it; without one, uploading answers `405`.{{if index .Facts "flutterSDK"}}

### The Flutter SDK

A remote member of this repository holds what the Flutter SDK downloads for itself: its engine, its Dart SDK and its tools. Set `FLUTTER_STORAGE_BASE_URL` to `{{trimslash .RegistryURL}}`, without a slash at the end, where `flutter` runs: in your shell's profile or the CI job's environment. Packages come from a pub repository, which `PUB_HOSTED_URL` names.{{if .AsksCredential}}

The SDK sends no token, and this repository asks for one. Someone who manages the repositories opens them to the SDK: set the level of the artifacts of this repository and of each of its members to Public.{{end}}{{end}}
