{{if .Anonymous}}You are not signed in, so the snippets carry no credential. A repository that is open to anonymous readers needs none to read; uploading always needs a token.
{{else}}Alpine's apk sends its first request without a credential and, after the `401`, the credential of `/root/.netrc` for the host. The snippet makes the file readable by root alone before it writes the host, the user name and the token into it; the user name is recorded and ignored, Quader checks the token only. The token comes from the environment variable `{{.TokenEnvVar}}`, which has to be set before you run the snippet. The key step sends the same credential with BusyBox `wget`, which reads no `.netrc`.

Do not put the token into the line of `/etc/apk/repositories`: every user of the host can read that file, and apk prints the line.
{{end}}
A principal whose permission to read is narrowed to some package names can download the packages it may read, but cannot use the repository as a source: an index lists every package of its directory, so reading it needs the permission without package restriction.
