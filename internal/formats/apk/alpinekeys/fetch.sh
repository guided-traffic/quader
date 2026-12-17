#!/bin/sh
# Copies Alpine's index and package keys out of the official image alpine:3.25.1 (pinned by digest below): the 18 RSA keys of
# /usr/share/apk/keys, which the package alpine-keys ships and apk trusts (formats/alpine.md R-APK-017). Run on 2026-12-17. A key change
# of Alpine is a release of Quader: run this again with the newer image and update the pins of alpinekeys_test.go.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
image=docker.io/library/alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
rm -f "$here"/keys/*.rsa.pub
cid=$(docker create "$image")
trap 'docker rm "$cid" >/dev/null' EXIT
tmp=$(mktemp -d)
docker cp "$cid:/usr/share/apk/keys/." "$tmp/"
cp "$tmp"/*.rsa.pub "$here/keys/"
rm -rf "$tmp"
