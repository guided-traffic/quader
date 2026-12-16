APT trusts a repository through a key file named in the source: the `Signed-By` field. The snippet below downloads this repository's public key from `signing-key.asc`, installs it under `/etc/apt/keyrings`, and writes the source file in the deb822 form. Nothing in it turns verification off: the options `trusted=yes` and `allow-insecure`, and `apt-key`, are not used and not needed.

{{if .Repository}}The files are named after the project and the repository (`quader-{{.Project}}-{{.Key}}`), so two repositories of one host never share a key file. {{end}}The suite is the `Suites:` line of the source; change it to the suite you read from. The one-line form of the source is shown as well, for systems that keep their sources in `sources.list.d/*.list`.

The address of the repository is {{if .RegistryURL}}`{{.RegistryURL}}`{{else}}`<base>/api/deb/<project>/<repository>/`{{end}}. APT adds `dists/<suite>/…` for the index files and the path from the index for the package files.

### Your own certificate authority

When Quader is served with a certificate of your own authority, APT has to trust it: point `Acquire::https::CAInfo` at the CA certificate (a file below `/etc/apt/apt.conf.d/`), or install the certificate in the system store. Without it `apt-get update` ends in a certificate error. Do not work around that by turning the peer verification off.
{{if eq .Class "virtual"}}
### The distribution's own sources

APT still reads the system's own packages past Quader, from the archives of `/etc/apt/sources.list.d/debian.sources` (Debian 12 and 13), `ubuntu.sources` (Ubuntu 24.04) or the one-line `/etc/apt/sources.list` (older systems such as Ubuntu 22.04). To read them through {{if .Repository}}`{{.Repository}}`{{else}}this repository{{end}}, every archive that file names needs a member that is a remote of it with upstream keys, and this repository's settings `deb.suites` and `deb.components` list the file's suites and components. Then change two fields of every entry of the file and keep `Suites` and `Components`:

| Field | Becomes |
|---|---|
| `URIs:` (one-line: the address) | {{if .RegistryURL}}`{{.RegistryURL}}`{{else}}`<base>/api/deb/<project>/<repository>/`{{end}} |
| `Signed-By:` (one-line: `[signed-by=…]`) | `/etc/apt/keyrings/quader-{{or .Project "<project>"}}-{{or .Key "<repository>"}}.asc`, the key of the snippet: this repository signs its index with its own key, not the distribution's |
{{end}}
