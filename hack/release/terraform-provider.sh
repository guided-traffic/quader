#!/usr/bin/env bash
# Builds the release files of Quader's Terraform provider from a release tag (docs/spec/terraform-provider.md R-TFP-002, Q-TFP-3):
#
#   hack/release/terraform-provider.sh <vX.Y.Z> <out dir> [<os>_<arch> ...]
#
# The provider X.Y.Z is cmd/terraform-provider-quader of the checked-out commit, built for linux and darwin on amd64 and arm64 and
# for windows on amd64 unless platforms are named. <out dir> receives terraform-provider-quader_X.Y.Z_<os>_<arch>.zip per
# platform, terraform-provider-quader_X.Y.Z_manifest.json (protocol 6.0) and terraform-provider-quader_X.Y.Z_SHA256SUMS: the files
# the Terraform format's upload takes in one request (formats/terraform.md R-TF-006). No signature: the installation signs
# SHA256SUMS with its repository's key when it takes the upload (Q-TFP-35).
#
# The build is reproducible: -trimpath, no VCS stamp, the commit's time as the build date and as every zip entry's time
# (SOURCE_DATE_EPOCH overrides it), so a release job that runs again builds the same bytes and its upload answers 200.
#
# QUADER_PROVIDER_STAND_IN, for tests only: a file packed as the executable of every platform instead of a build.
set -euo pipefail

usage() {
  echo "usage: $0 <vX.Y.Z> <out dir> [<os>_<arch> ...]" >&2
  exit 2
}
[ "$#" -ge 2 ] || usage
tag="$1"
out="$2"
shift 2
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "the tag is not vX.Y.Z" >&2; exit 2; }
version="${tag#v}"
platforms=("$@")
[ "${#platforms[@]}" -gt 0 ] || platforms=(linux_amd64 linux_arm64 darwin_amd64 darwin_arm64 windows_amd64)

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
mkdir -p "$out"
out="$(cd "$out" && pwd)"
cd "$root"

epoch="${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct HEAD)}"
[[ "$epoch" =~ ^[0-9]+$ ]] || { echo "SOURCE_DATE_EPOCH is not a number of seconds" >&2; exit 2; }

staging="$(mktemp -d)"
trap 'rm -rf "$staging"' EXIT

if [ -z "${QUADER_PROVIDER_STAND_IN:-}" ]; then
  module="$(go list -m)"
  commit="$(git rev-parse HEAD)"
  date="$(TZ=UTC git log -1 --date=format-local:%Y-%m-%dT%H:%M:%SZ --format=%cd HEAD)"
  ldflags="-s -w -X ${module}/internal/buildinfo.version=${version} -X ${module}/internal/buildinfo.commit=${commit} -X ${module}/internal/buildinfo.date=${date}"
fi

for platform in "${platforms[@]}"; do
  [[ "$platform" =~ ^[a-z0-9]+_[a-z0-9]+$ ]] || { echo "the platform ${platform} is not <os>_<arch>" >&2; exit 2; }
  os="${platform%_*}"
  arch="${platform#*_}"
  exe="terraform-provider-quader_v${version}"
  [ "$os" != windows ] || exe="${exe}.exe"
  mkdir "${staging}/${platform}"
  if [ -n "${QUADER_PROVIDER_STAND_IN:-}" ]; then
    cp "$QUADER_PROVIDER_STAND_IN" "${staging}/${platform}/${exe}"
  else
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -buildvcs=false -ldflags "$ldflags" \
      -o "${staging}/${platform}/${exe}" ./cmd/terraform-provider-quader
  fi
done

go run ./hack/release/tfpack -version "$version" -mtime "$epoch" -out "$out" "$staging"
ls -l "$out"
