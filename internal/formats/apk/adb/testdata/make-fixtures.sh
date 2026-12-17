#!/bin/sh
# Makes the real-tool fixtures of the ADB reader (R-APK-004, R-APK-008). Run on 2026-12-17.
#   464xlat-13.apk      OpenWrt 25.12.6's v3 package of the base feed for x86_64 (4,751 bytes), as OpenWrt's builders made it.
#   openwrt-25.12.pem   the ECDSA P-256 key OpenWrt 25.12 signs its indexes with, from /etc/apk/keys of the official image
#                       openwrt/rootfs:x86-64-25.12.6 (pinned by digest below).
#   test-rsa.pub, test-ecdsa.pub
#                       the public halves of an RSA 2048 and an ECDSA P-256 test key, generated here with openssl in the pinned
#                       OPENSSL_IMAGE of tools/versions.env; the private halves are thrown away.
#   Packages-rsa.adb, Packages-ecdsa.adb
#                       v3 indexes of libjpeg-9f-r0.apk (../../apkfile/testdata, v2) and 464xlat-13.apk (v3), written and signed
#                       with each test key by `apk mkndx` of apk-tools 3.0.12 in the official image alpine:3.25.1 (pinned below).
#   keyids.txt          the signature lines `apk adbdump` of the same apk-tools prints for the two indexes: the key id is the first
#                       32 hexadecimal digits after "h04".
# Run it from anywhere; it needs network for the package and the images.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
pkgs=$(cd "$here/../../apkfile/testdata" && pwd)
alpine=docker.io/library/alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
openwrt=docker.io/openwrt/rootfs:x86-64-25.12.6@sha256:14401c04218c2e0da0448f099710ada2460636a92395f353351cc616cf3f67af
openssl=$(sed -n 's/^OPENSSL_IMAGE=//p' "$here/../../../../../tools/versions.env")
keys=$(mktemp -d)
trap 'rm -rf "$keys"' EXIT

curl -fsSL -o "$here/464xlat-13.apk" https://downloads.openwrt.org/releases/25.12.6/packages/x86_64/base/464xlat-13.apk
cid=$(docker create --platform linux/amd64 "$openwrt" /bin/true)
docker cp "$cid:/etc/apk/keys/openwrt-25.12.pem" "$here/openwrt-25.12.pem"
docker rm "$cid" >/dev/null

docker run --rm -v "$keys:/k" --entrypoint sh "$openssl" -eu -c '
openssl genpkey -quiet -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out /k/rsa.key
openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out /k/ecdsa.key
for k in rsa ecdsa; do openssl pkey -in /k/$k.key -pubout -out /k/test-$k.pub; done
chmod 644 /k/*'
cp "$keys/test-rsa.pub" "$keys/test-ecdsa.pub" "$here/"

docker run --rm -v "$keys:/k:ro" -v "$pkgs:/p:ro" -v "$here:/t" "$alpine" sh -eu -c '
for k in rsa ecdsa; do
  apk mkndx --keys-dir /usr/share/apk/keys/x86_64 --allow-untrusted --sign-key /k/$k.key \
    --pkgname-spec "x86_64/\${name}-\${version}.apk" -d "quader test index" \
    -o /t/Packages-$k.adb /p/libjpeg-9f-r0.apk /t/464xlat-13.apk >/dev/null
  apk adbdump /t/Packages-$k.adb | grep "^# sig" | sed "s/^/$k: /"
done > /t/keyids.txt'
