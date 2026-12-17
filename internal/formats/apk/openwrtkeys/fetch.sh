#!/bin/sh
# Copies OpenWrt's apk keys out of OpenWrt's keyring repository at the commit the package openwrt-keyring of the branch openwrt-25.12
# pins (PKG_SOURCE_VERSION of package/system/openwrt-keyring/Makefile): the ECDSA P-256 keys apk/openwrt-25.12.pem and
# apk/openwrt-snapshots.pem (formats/alpine.md R-APK-017). Run on 2026-12-17. A key change of OpenWrt, a new release line's key
# included, is a release of Quader: run this again with the newer commit and update the pins of openwrtkeys_test.go.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
commit=f0670054fd3aa9616bcd8d0d0357a1a15c65b758
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git -C "$tmp" init -q
git -C "$tmp" fetch -q --depth 1 https://git.openwrt.org/keyring.git "$commit"
rm -f "$here"/keys/*.pem
for f in openwrt-25.12.pem openwrt-snapshots.pem; do
  git -C "$tmp" show "FETCH_HEAD:apk/$f" > "$here/keys/$f"
done
