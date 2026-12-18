#!/bin/sh
# Entrypoint of an RPM client pod (test/e2e/rpmclients/Dockerfile): the system trusts the dev CA (dnf, zypper and curl read the system's
# bundle), the image's own repositories are gone (the client talks to quader only; openSUSE's service would add its repositories back on
# every refresh and send zypper to the internet), and the forwarder carries 127.0.0.1:<edge port> to the in-cluster edge, so that the base
# URL of the setup snippets (https://localhost:<edge port>/api/rpm/...) works unchanged and its certificate is verified for `localhost`.
# The arguments are the forwarder's.
set -eu
: "${QUADER_CA_FILE:?}"
test -s "$QUADER_CA_FILE"
if command -v update-ca-trust >/dev/null 2>&1; then
  cp "$QUADER_CA_FILE" /etc/pki/ca-trust/source/anchors/quader-dev-ca.crt
  update-ca-trust extract
else
  cp "$QUADER_CA_FILE" /etc/pki/trust/anchors/quader-dev-ca.crt
  update-ca-certificates
fi
rm -f /etc/yum.repos.d/*.repo /usr/share/dnf5/repos.d/*.repo /etc/zypp/repos.d/*.repo /etc/zypp/services.d/*.service
: >/tmp/ready
exec /usr/local/bin/fwd "$@"
