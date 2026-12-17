A remote repository is a pull-through cache of an apk tree{{if .Repository}}: `{{.Repository}}` serves the tree of its upstream address{{end}}, Alpine's (`https://cdn.alpinelinux.org/`) or OpenWrt's (`https://downloads.openwrt.org/`). The first request for a file fetches it from the upstream, and every request after that is served from the cache.

### What is passed through

The indexes are the upstream's, byte for byte, and keep the upstream's signature, so a client verifies them with the distribution's keys it already holds, never with a key of Quader. Quader stores an index only when a key of the repository's upstream keys verifies it, and a package only when it is the package that index lists. An index is read again from the upstream after ten minutes.

### Delivery rules: use a virtual repository

The indexes of a remote are the upstream's, so apk lists every version the upstream has, also those the repository's delivery rules refuse; apk installs the highest version and the remote refuses its file with `403`. A virtual repository over the remote lists only what the rules deliver: point the client at the virtual repository when this remote has delivery rules.
