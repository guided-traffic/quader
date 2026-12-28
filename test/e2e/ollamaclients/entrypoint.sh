#!/bin/sh
# Entrypoint of the Ollama client pod (test/e2e/ollamaclients/Dockerfile): `ollama serve`, the process that pulls and pushes; the tests run
# the CLI, which talks to it on 127.0.0.1:11434. The server reaches Quader's bound hosts only through the CONNECT proxy that HTTPS_PROXY
# names, as a server beside a Quader at a private address has to (formats/ollama.md R-OLL-019), and trusts the dev CA through SSL_CERT_FILE;
# the pod manifest sets both in the container's environment.
set -eu
: "${SSL_CERT_FILE:?}" "${HTTPS_PROXY:?}"
test -s "$SSL_CERT_FILE"
exec /usr/local/bin/ollama serve
