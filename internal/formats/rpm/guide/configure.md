A client reads the repository through a `.repo` file. The snippet below fetches this repository's key once into `/etc/pki/rpm-gpg/`, writes the `.repo` file{{if .Repository}} (`quader-{{.Project}}-{{.Key}}`){{end}} readable by root alone, because it holds the credential, and appends the credential to it.

### The folder of the address

`baseurl` is the repository's address and the folder that holds `repodata/`{{if .RegistryURL}}: `{{.RegistryURL}}<folder>/`{{end}}. Pick the folder above the snippet. dnf's variables stand as they are and are filled on each host: `$releasever` (`10`), `$basearch` (`x86_64`) and, on CentOS Stream, `$stream` (`10-stream`), so `el$releasever/$basearch/` serves every host of a layout by release and architecture.

### What the client checks

| Repository | `repo_gpgcheck` | `gpgcheck` | Key |
|---|---|---|---|
| local, virtual | `1` | `0` | this repository's `signing-key.asc` |
| remote with upstream keys | `1` | `1` | the upstream keys, served as `signing-key.asc` |
| remote without upstream keys | `0` (zypper and openSUSE: `1`) | `1` | the distribution's own key on each host |

`repo_gpgcheck=1` checks the signature of `repomd.xml`, which names every package's SHA-256. `gpgcheck=0` lets your own unsigned packages install; set it to `1` where every package is signed and its publisher's key is imported with `rpm --import`.

`skip_if_unavailable=0` makes a failure loud: dnf5 skips an unreachable repository otherwise and then reports `No match for argument`. `metadata_expire=300` lets a host see a new package within five minutes instead of two days; change it to suit.

### zypper

zypper reads the credential from a file below `/etc/zypp/credentials.d/`, which the `.repo` file names with `?credentials=` at the end of `baseurl`; it sends it after the server asks. Its settings are `repo_gpgcheck` and `pkg_gpgcheck`. The snippet makes `/etc/pki/rpm-gpg/`, which openSUSE lacks, and imports the key into rpm's database with `rpm --import`, which zypper trusts. Do not use `--gpg-auto-import-keys`: it trusts any key the server offers.

### Your own certificate authority

When Quader is served with a certificate of your own authority, install the CA certificate in the system store (`/etc/pki/ca-trust/source/anchors/` and `update-ca-trust` on the RHEL family, `/etc/pki/trust/anchors/` and `update-ca-certificates` on openSUSE). Do not set `sslverify=0`.
