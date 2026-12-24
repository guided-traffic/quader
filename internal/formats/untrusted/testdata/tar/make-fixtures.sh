#!/usr/bin/env bash
# Writes the four archives of this folder (R-ARCH-028, tar_headers_test.go): a folder with a link whose name and target are both 120
# bytes long and a file, by the writers of real packages in the two formats that carry such names. Run on 2026-12-24 with bsdtar 3.5.3 and
# with GNU tar 1.35 of debian:trixie; the digests differ from run to run only if the tools do.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir "$work/tree"
printf 'content\n' >"$work/tree/file"
ln -s "$(printf 't%.0s' {1..120})" "$work/tree/$(printf 'n%.0s' {1..120})"
TZ=UTC touch -h -t 202601010000 "$work"/tree/* "$work/tree"

members=(tree/ "tree/$(printf 'n%.0s' {1..120})" tree/file)
for format in gnutar pax; do
  bsdtar -c --no-recursion --no-mac-metadata --uid 0 --gid 0 --uname '' --gname '' --format "$format" -f - -C "$work" "${members[@]}" |
    gzip -9n >"$here/bsdtar-$format.tar.gz"
done
for format in gnu pax; do
  docker run --rm --network none -v "$work:/work:ro" debian:trixie \
    tar -c --no-recursion --owner=0 --group=0 --numeric-owner --format="$format" -f - -C /work "${members[@]}" |
    gzip -9n >"$here/gnutar-$format.tar.gz"
done
