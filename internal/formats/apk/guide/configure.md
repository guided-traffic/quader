apk trusts a repository through a key file in `/etc/apk/keys/`. {{if eq .Class "remote"}}A remote passes the distribution's signed indexes through, so the keys your Alpine or OpenWrt image already holds verify them: the snippet installs no key and points the distribution's repository lines at this repository.{{else}}This repository signs its indexes with its own key: the snippet fetches every key file `-/keys/` lists into `/etc/apk/keys/`, then adds the repository as a source.{{end}} Nothing in it turns verification off: `--allow-untrusted` is not used and not needed.

### Why the key matters

Without the key, apk refuses the repository: apk 3 (Alpine 3.23 and later, OpenWrt) stops `apk update` with `UNTRUSTED signature` and exit 99. apk 2.14 (Alpine 3.22) only prints a warning and exits 0, so a script goes on without this repository's packages and may install the distribution's packages of the same names instead. Check the output of `apk update` on Alpine 3.22.

### The source line

{{if eq .Client "apk-openwrt"}}OpenWrt's apk reads lines of `/etc/apk/repositories.d/*.list`. A `v3` line names the directory above the architecture directories, and apk reads `<line>/<architecture>/Packages.adb`, the architecture being OpenWrt's (`cat /etc/apk/arch`). {{if ne .Class "remote"}}The snippet names the directories this repository holds packages in, and `<release>/main` while it holds none. A directory of a release (`25.12/main`) is written with the release of the host that runs the snippet; Alpine's directories (`v3.25`, `edge`) are left out. {{end}}{{if ne .Class "local"}}For OpenWrt's own feeds the snippet rewrites `https://downloads.openwrt.org/` in `distfeeds.list` to this repository.{{end}}{{else}}Alpine's apk reads the lines of `/etc/apk/repositories`. A line names the directory above the architecture directories, and apk reads `<line>/<architecture>/APKINDEX.tar.gz`. {{if ne .Class "remote"}}The snippet adds the directories this repository holds packages in, and `v<release>/main` while it holds none. A directory of a release (`v3.25/main`) is written with the release of the host that runs the snippet, so publish for every release your hosts run; OpenWrt's directories (`25.12`) are left out. {{end}}{{if ne .Class "local"}}For Alpine's own packages the snippet rewrites the lines of Alpine's mirrors (`https://cdn.alpinelinux.org/` and `https://dl-cdn.alpinelinux.org/alpine/`) to this repository; a remote of another upstream needs its address rewritten the same way.{{end}}{{end}}

The address of the repository is {{if .RegistryURL}}`{{.RegistryURL}}`{{else}}`<base>/api/apk/<project>/<repository>/`{{end}}.
{{if ne .Class "remote"}}
### A rotation of the key

During a rotation the repository has a next key, and both keys sign every index. Run the key step of the snippet again on every host while both keys sign: `-/keys/` lists both files. A host that never fetched the next key fails `apk update` after the promotion, on Alpine 3.22 silently.
{{end}}
### Your own certificate authority

When Quader is served with a certificate of your own authority, add it to the host's store (`/usr/local/share/ca-certificates/` and `update-ca-certificates` on Alpine, `/etc/ssl/certs/` on OpenWrt). Without it `apk update` ends in a certificate error.
