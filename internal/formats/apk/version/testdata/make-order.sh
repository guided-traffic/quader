#!/bin/sh
# Rewrites the order column of order.txt with the answers of apk-tools 3.0.12 in the official image alpine:3.25.1 (pinned by digest
# below): `apk version -t <left> <right>` for every line, after `apk version -c` has accepted both versions. Run it from anywhere; it
# needs no network beyond pulling the image. The left and right columns are the 200 pairs of R-APK-005's table test.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
image=docker.io/library/alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
docker run --rm -v "$here:/t" "$image" sh -eu -c '
while read -r a _ b; do
  apk version -c "$a" "$b" >/dev/null
  echo "$a $(apk version -t "$a" "$b") $b"
done < /t/order.txt > /tmp/order.txt
cat /tmp/order.txt > /t/order.txt'
