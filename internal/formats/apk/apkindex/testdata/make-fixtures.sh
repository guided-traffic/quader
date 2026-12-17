#!/bin/sh
# Makes the golden of the v2 index writer (R-APK-007): APKINDEX.tar.gz is what `apk index --rewrite-arch x86_64` of apk-tools
# 2.14.13 in the official image alpine:3.22.8 writes for libjpeg-9f-r0.apk (noarch) and kea-3.2.1-r1.apk (x86_64) of
# ../../apkfile/testdata, after checking both packages' signatures with Alpine's x86_64 keys. apk-tools 3.0.12 in alpine:3.25.1 writes
# the same bytes; the script checks that. apk index signs nothing (abuild-sign does), so the golden has no signature member. Both
# images are pinned by digest below. Run on 2026-12-17; it needs no network beyond pulling the images.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
pkgs=$(cd "$here/../../apkfile/testdata" && pwd)
run() {
  docker run --rm -e SOURCE_DATE_EPOCH=0 -v "$pkgs:/p:ro" -v "$here:/t" "$1" \
    apk index --keys-dir /usr/share/apk/keys/x86_64 --no-warnings --rewrite-arch x86_64 -d "quader test index" -o "/t/$2" \
    /p/libjpeg-9f-r0.apk /p/kea-3.2.1-r1.apk >/dev/null
}
run docker.io/library/alpine:3.22.8@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f APKINDEX.tar.gz
run docker.io/library/alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e APKINDEX-3.0.12.tar.gz
cmp "$here/APKINDEX.tar.gz" "$here/APKINDEX-3.0.12.tar.gz"
rm "$here/APKINDEX-3.0.12.tar.gz"
