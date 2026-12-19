#!/bin/sh
# Entrypoint of the RubyGems client pod (test/e2e/rubygemsclients/Dockerfile): the forwarder carries 127.0.0.1:<edge port> to the in-cluster
# edge, so that the repository URLs (https://localhost:<edge port>/api/rubygems/...) work unchanged and their certificate is verified for
# `localhost`. gem and Bundler trust the dev CA through SSL_CERT_FILE, which OpenSSL's default store reads and which the pod manifest sets in
# the container's environment (the commands the tests exec inherit it). The arguments are the forwarder's.
set -eu
: "${SSL_CERT_FILE:?}"
test -s "$SSL_CERT_FILE"
: >/tmp/ready
exec /usr/local/bin/fwd "$@"
