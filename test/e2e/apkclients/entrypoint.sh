#!/bin/sh
# Entrypoint of an apk client pod (test/e2e/apkclients/Dockerfile): the client trusts the dev CA (appended to the bundle that apk's libfetch,
# BusyBox wget and OpenWrt's uclient-fetch read), its image's own repository lines are emptied (the client talks to quader only; the files
# stay, as the setup snippets edit them), the image's own keys are listed in /etc/apk/keys.image so a case can remove the keys a snippet
# added, and the forwarder carries 127.0.0.1:<edge port> to the in-cluster edge, so that the base URL of the setup snippets
# (https://localhost:<edge port>/api/apk/...) works unchanged and its certificate is verified for `localhost`. Alpine's musl resolves
# `localhost` to ::1 first and BusyBox wget tries no second address, so a second forwarder listens on [::1]:<edge port>. The arguments are
# the forwarder's, starting with `-listen 127.0.0.1:<edge port>`.
set -eu
: "${QUADER_CA_FILE:?}"
cat "$QUADER_CA_FILE" >>/etc/ssl/certs/ca-certificates.crt
if [ -f /etc/apk/repositories ]; then : >/etc/apk/repositories; fi
for f in /etc/apk/repositories.d/*.list; do
  if [ -f "$f" ]; then : >"$f"; fi
done
ls /etc/apk/keys >/etc/apk/keys.image
[ "$1" = -listen ] || { echo "entrypoint: the first argument must be -listen" >&2; exit 2; }
v4=$2
shift 2
/usr/local/bin/fwd -listen "[::1]:${v4##*:}" "$@" &
exec /usr/local/bin/fwd -listen "$v4" "$@"
