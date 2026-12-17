{{if .Anonymous}}You are not signed in, so the snippets carry no credential. A repository that is open to anonymous readers needs none to read; uploading always needs a token.
{{else}}OpenWrt's apk fetches with `uclient-fetch`, which reads no `.netrc` and sends only the user information of the address, after the `401`. So the token stands in the address of the line, `https://quader:<token>@…`, in a list file of its own that the snippet makes readable by root alone. The user name `quader` is recorded and ignored; Quader checks the token only. The token comes from the environment variable `{{.TokenEnvVar}}`, which has to be set before you run the snippet; apk prints the address with the password masked.

The list file holds the token: leave it out of backups and support bundles of `/etc`, or use a token that may only read this repository. After `distfeeds.list` is rewritten, it holds the token too.
{{end}}
A principal whose permission to read is narrowed to some package names can download the packages it may read, but cannot use the repository as a source: an index lists every package of its directory, so reading it needs the permission without package restriction.
