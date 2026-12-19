#!/bin/sh
# Entrypoint of the Maven client pod (test/e2e/mavenclients/Dockerfile): it writes the mounted dev CA into the truststore that
# JAVA_TOOL_OPTIONS of the pod names, the only CA Maven, Gradle and sbt then trust (so no request of a case can reach a host outside the cluster
# over TLS), and starts the forwarder, which carries 127.0.0.1:<edge port> to the in-cluster edge so that the repository URLs
# (https://localhost:<edge port>/api/maven/...) work unchanged and their certificate is verified for `localhost`. The arguments are the
# forwarder's.
set -eu
: "${QUADER_CA_FILE:?}" "${QUADER_TRUSTSTORE:?}" "${JAVA_TOOL_OPTIONS:?}"
test -s "$QUADER_CA_FILE"
rm -f "$QUADER_TRUSTSTORE"
out="$(keytool -importcert -noprompt -alias quader-dev-ca -file "$QUADER_CA_FILE" -keystore "$QUADER_TRUSTSTORE" -storetype PKCS12 \
  -storepass quader-e2e 2>&1)" || { printf '%s\n' "$out" >&2; exit 1; }
: >/tmp/ready
exec /usr/local/bin/fwd "$@"
