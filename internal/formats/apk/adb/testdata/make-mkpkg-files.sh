#!/bin/sh
# Makes the real-tool fixture of a v3 package's file list (R-APK-004). Run on 2026-12-27, without network, from the local image.
#   mkpkg-files.apk     a v3 package `apk mkpkg` of apk-tools 3.0.12 wrote in the official image alpine:3.25.1 (pinned below): files in the
#                       root and in three directories, two of them with one content, an empty file in each of two directories, a
#                       symbolic link, two hard links, a pipe, a device and an empty directory. Four of its files have a DATA block.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
alpine=docker.io/library/alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e

docker run --rm --network none -v "$here:/t" "$alpine" sh -eu -c '
mkdir -p /r/usr/bin /r/usr/lib/a /r/usr/lib/b /r/etc /r/empty
echo top > /r/top
echo hello > /r/usr/bin/hello
for d in a b; do : > /r/usr/lib/$d/__init__.py; echo same > /r/usr/lib/$d/x; done
ln -s hello /r/usr/bin/sym
ln /r/usr/bin/hello /r/usr/bin/zhard
ln /r/usr/bin/hello /r/etc/ahard
mkfifo /r/etc/pipe
mknod /r/etc/null c 1 3
find /r -exec touch -h -d "2020-01-01 00:00:00" {} +
apk mkpkg --info name:demo --info version:1.0-r0 --info arch:x86_64 --files /r --output /t/mkpkg-files.apk
apk adbdump /t/mkpkg-files.apk'
