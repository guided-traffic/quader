#!/usr/bin/env bash
# Does ClamAV read the members of the containers Microsoft's updates use? A marker of our own, found at any offset by a private
# signature, in compressible text, put into each container (W-42 P0, D.4).
#   clamav-containers.sh <empty directory>
# Needs clamscan, gcab, wimlib-imagex, xxd and xz.
set -u
cd "$1" || exit 1
marker=W42-MARKER-7f3a9c5511e04d
printf 'W42.Marker:0:*:%s\n' "$(printf '%s' "$marker" | xxd -p | tr -d '\n')" > w42.ndb

mkdir d
{
  for i in $(seq 20000); do echo "a line of ordinary text that compresses well $((i % 7))"; done
  echo "$marker"
  for i in $(seq 20000); do echo "another line of text $((i % 5))"; done
} > d/payload.txt
cp d/payload.txt plain.txt

gcab -c -z cab-mszip.cab d/payload.txt 2> /dev/null || gcab -c cab-mszip.cab d/payload.txt
cp cab-mszip.cab inner.cab
gcab -c -n cab-in-cab.msu inner.cab
for c in none XPRESS LZX; do wimlib-imagex capture d "wim-$c.msu" --compress="$c" > /dev/null; done
wimlib-imagex capture d wim-LZMS.msu --compress=LZMS --solid > /dev/null
# not real .psf files: the magic, noise, and the text stored or compressed behind it
{ printf 'PSTREAM\0'; head -c 100000 /dev/urandom; cat d/payload.txt; } > stored.psf
{ printf 'PSTREAM\0'; head -c 100000 /dev/urandom; xz -c d/payload.txt | tail -c +13; } > compressed.psf

for f in plain.txt cab-mszip.cab cab-in-cab.msu wim-*.msu stored.psf compressed.psf; do
  raw=no
  grep -qa "$marker" "$f" && raw=yes
  printf '%-20s %8s bytes  marker visible in the raw file: %-3s  ' "$f" "$(stat -c %s "$f")" "$raw"
  clamscan --no-summary -d w42.ndb "$f" | sed 's/^.*: //'
done
