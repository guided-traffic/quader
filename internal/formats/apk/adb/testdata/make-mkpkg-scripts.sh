#!/bin/sh
# Makes the real-tool fixture of a v3 package's scripts (R-APK-11560). Run on 2026-12-31, without network, from the local image.
#   mkpkg-scripts.apk   a v3 package `apk mkpkg` of apk-tools 3.0.12 wrote in the official image alpine:3.25.1 (pinned below): one file,
#                       every script apk knows, each of which prints its name, and a trigger on two folders.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
alpine=docker.io/library/alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e

docker run --rm --network none -v "$here:/t" "$alpine" sh -eu -c '
mkdir -p /r/usr/share/demo /s
echo demo > /r/usr/share/demo/README
find /r -exec touch -h -d "2020-01-01 00:00:00" {} +
set --
for s in trigger pre-install post-install pre-deinstall post-deinstall pre-upgrade post-upgrade; do
  printf "#!/bin/sh\necho %s\n" "$s" > "/s/$s"
  set -- "$@" --script "$s:/s/$s"
done
apk mkpkg --info name:demo --info version:1.0-r0 --info arch:x86_64 --files /r "$@" --trigger /usr/lib/demo --trigger "/usr/share/demo/*" \
  --output /t/mkpkg-scripts.apk
apk adbdump /t/mkpkg-scripts.apk'
