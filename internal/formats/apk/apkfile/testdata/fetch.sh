#!/bin/sh
# Fetches the real-tool fixtures of the v2 package reader (R-APK-003): two packages Alpine's builders made with abuild and signed
# with the key 6165ee59, from Alpine's v3.25 tree, and that public key from the official image alpine:3.25.1 (apk-tools 3.0.12,
# pinned by digest below), where it lies in /usr/share/apk/keys/x86_64/. Run on 2026-12-17; the sizes were 1,268 and 1,281 bytes.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
image=docker.io/library/alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
for p in libjpeg-9f-r0 kea-3.2.1-r1; do
  curl -fsSL -o "$here/$p.apk" "https://cdn.alpinelinux.org/v3.25/main/x86_64/$p.apk"
done
docker run --rm "$image" cat /usr/share/apk/keys/x86_64/alpine-devel@lists.alpinelinux.org-6165ee59.rsa.pub > "$here/alpine-6165ee59.rsa.pub"
