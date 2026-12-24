#!/bin/sh
# Shows what apk does with an index whose pkgname-spec leaves the index's directory (Q-APK-84), and makes the fixtures of its refusal.
# Run on 2026-12-24.
#   Packages-spec-absolute.adb  libjpeg-9f-r0.apk (../../apkfile/testdata) with the spec http://127.0.0.1:8082/pool/${name}-${version}.apk
#   Packages-spec-parent.adb    the same with ../../../elsewhere/${name}-${version}.apk
#   test-spec.pub               the public half of the ECDSA P-256 test key that signs both; the private half is thrown away
# Both are written by `apk mkndx` of apk-tools 3.0.12 in the official image alpine:3.25.1 (pinned below). Then `apk fetch` of the same
# apk-tools reads each from a server on port 8081, through a v3 line and through an ndx line; a second server listens on port 8082. The
# servers' request lines are printed. Run it from anywhere; it needs network for the images only.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
pkgs=$(cd "$here/../../apkfile/testdata" && pwd)
alpine=docker.io/library/alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
openssl=$(sed -n 's/^OPENSSL_IMAGE=//p' "$here/../../../../../tools/versions.env")
keys=$(mktemp -d)
trap 'rm -rf "$keys"' EXIT

docker run --rm -v "$keys:/k" --entrypoint sh "$openssl" -eu -c '
openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out /k/spec.key
openssl pkey -in /k/spec.key -pubout -out /k/test-spec.pub
chmod 644 /k/*'
cp "$keys/test-spec.pub" "$here/"

docker run --rm -v "$keys:/k:ro" -v "$pkgs:/p:ro" -v "$here:/t" "$alpine" sh -eu -c '
apk --version
index() { # <file> <spec>
  apk mkndx --keys-dir /usr/share/apk/keys/x86_64 --allow-untrusted --sign-key /k/spec.key --pkgname-spec "$2" -d "quader test index" \
    -o "/t/$1" /p/libjpeg-9f-r0.apk >/dev/null
}
index Packages-spec-absolute.adb "http://127.0.0.1:8082/pool/\${name}-\${version}.apk"
index Packages-spec-parent.adb "../../../elsewhere/\${name}-\${version}.apk"

mkdir -p /trust /srv && cp /k/test-spec.pub /trust/
cat >/serve <<"SERVE"
#!/bin/sh
# One request: logs its line, answers the index below /a or /b, and libjpeg for every path that ends in its file name.
read -r method path rest
while read -r h && [ "${#h}" -gt 1 ]; do :; done
echo "  $1 $method $path" >>/log
case "$path" in
  /a/*/Packages.adb) f=/t/Packages-spec-absolute.adb ;;
  /b/*/Packages.adb) f=/t/Packages-spec-parent.adb ;;
  */libjpeg-9f-r0.apk) f=/p/libjpeg-9f-r0.apk ;;
  *) printf "HTTP/1.0 404 Not Found\r\nContent-Length: 0\r\n\r\n"; exit 0 ;;
esac
printf "HTTP/1.0 200 OK\r\nContent-Length: %s\r\n\r\n" "$(wc -c <$f)"
cat $f
SERVE
for port in 8081 8082; do
  printf "#!/bin/sh\nexec sh /serve %s\n" "$port" >/serve$port && chmod +x /serve$port
  nc -lk -p $port -e /serve$port &
done
sleep 1
for line in "v3 http://127.0.0.1:8081/a/v3.25/main" "ndx http://127.0.0.1:8081/a/v3.25/main/x86_64/Packages.adb" \
  "v3 http://127.0.0.1:8081/b/v3.25/main" "ndx http://127.0.0.1:8081/b/v3.25/main/x86_64/Packages.adb"; do
  : >/log
  rm -rf /out && mkdir /out
  echo "$line" >/repos
  code=0
  apk fetch --arch x86_64 --keys-dir /trust --repositories-file /repos --no-cache -o /out libjpeg >/apk.txt 2>&1 || code=$?
  echo "$line: exit $code, fetched $(ls /out | tr "\n" " ")"
  cat /log
  sed "s/^/  apk: /" /apk.txt
done'
