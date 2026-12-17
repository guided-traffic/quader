{{if .Anonymous}}You are not signed in, so the snippets carry no credential. A repository that is open to anonymous readers needs none to read. Uploading always needs one.
{{else}}dnf sends `username` and `password` of the `.repo` file's section with every request; zypper sends those of its file below `/etc/zypp/credentials.d/` once the server asks. The snippet writes them into files only root can read. The user name is recorded and ignored; the password is your token, taken from the environment variable `{{.TokenEnvVar}}`, which has to be set before you run the snippet.
{{end}}
Do not put the credential into `baseurl` or `gpgkey`: a URL with a credential lands in `dnf repolist -v` and in logs. dnf5 sends no credential to a `gpgkey` URL at all, which is why the snippet fetches the key into a file once.

A principal whose permission to read is narrowed to some package names can download the packages it may read, but cannot use the repository as a source: `repomd.xml` lists every package of a folder.
