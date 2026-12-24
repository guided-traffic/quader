#!/bin/sh
# Writes the zchunk forms of the committed primary (R-RPM-016, Q-RPM-214) with zck of Fedora 45's image pinned below (zchunk 1.5.5 on
# 2026-12-24; dnf installs the newest of the image's release): primary.xml.zck a chunk per package, primary-dict.xml.zck the same with a
# dictionary zstd trained, as Fedora's updates have one, and primary-baseurl.xml.zck. Run it from anywhere; it writes next to itself.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
image=fedora@sha256:a7d72ba2745b100a3351087472e5ee7b2450af7cf331e7673007e3817612839c
docker run --rm -i -v "$here/createrepo:/out" "$image" sh -eu <<'SH'
dnf install -y -q zchunk zstd >/dev/null
rpm -q zchunk zstd
cd /out
mkdir /tmp/samples
for size in 237 274 311 348 385 422 459 496; do
  for f in primary filelists other; do split -b $size -a 3 $f.xml /tmp/samples/$f-$size-; done
done
zstd -q --train /tmp/samples/* --maxdict=1024 --dictID=4711 -o /tmp/dict
zck -s '<package ' -o primary.xml.zck primary.xml
zck -s '<package ' -D /tmp/dict -o primary-dict.xml.zck primary.xml
zck -s '<package ' -o primary-baseurl.xml.zck primary-baseurl.xml
for f in primary primary-dict primary-baseurl; do zck_read_header -c $f.xml.zck; done
SH
