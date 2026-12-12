A generic remote repository{{if .Repository}}, `{{.Repository}}`,{{end}} fetches a file from the HTTP folder its upstream URL names the first time someone asks for it, stores it, and serves it from then on without asking the upstream again. Any HTTP client reads it: curl, wget, PowerShell, a build tool.

- The path below `{{.RegistryURL}}` is appended to the upstream URL as it is. A query is never sent upstream.
- A stored file never changes. When the upstream changes a file at the same path, delete the stored file and the next download fetches it again.
- A path the upstream redirects to another path of its own host, such as GitHub's `releases/latest/download/<file>`, is a name that moves: the file is stored under the path it leads to, and the name is asked again after the repository's metadata period, one hour unless an administrator changed it.
- A file the upstream does not have is remembered for half an hour; asking again within that time answers `404` without asking the upstream.
- A folder lists what the repository has stored, never the upstream's folder. Uploading answers `405`.
- `<file>.sha256` (`.sha512`, `.sha1`, `.md5`) is the upstream's checksum file where it has one, else the digest Quader computed of the stored file.
