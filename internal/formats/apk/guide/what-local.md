A local repository holds the apk packages your teams upload{{if .Repository}} to `{{.Repository}}`{{end}}: Alpine Linux's and OpenWrt's package manager `apk` installs from it.

### Directories

A package stands in an **architecture directory** below a path you choose: `v3.25/main/x86_64/hello-1.0-r0.apk`. The last directory names the package's architecture (`x86_64`, `aarch64`, `aarch64_generic`); a `noarch` package may stand in any architecture directory. The directories above it are free, up to six: Alpine's layout `v<release>/<repository>/` keeps the snippets short, because Alpine's `apk` adds the architecture itself.

### The indexes and the key

Quader builds both indexes apk reads in every architecture directory, `APKINDEX.tar.gz` and `Packages.adb`, a moment after an upload, and signs them with an RSA key that belongs to this repository alone. A client trusts the repository through that key's file in `/etc/apk/keys/`, which the snippet installs; the repository's settings show the key, its file name and its rotation.

### What an upload must be

A package is read before it is stored: its name, version and architecture must be the ones its file name and directory name, and a name and version is stored once per directory. The same bytes again are accepted; other bytes are refused.
