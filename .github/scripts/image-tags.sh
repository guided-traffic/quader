#!/usr/bin/env bash
# Asserts that a release's tag of each image resolves to the digest the release pushed (R-HA-047, Q-HA-2130): a chart names an image
# <repository>:<tag>@<digest>, a container runtime pulls the digest and never compares the two, so the release does. build.yml runs it
# after it tags an image and again, over all five images, before the chart job writes the digests into the charts. It reads the registry
# with `docker buildx imagetools`, so the job has jq, installs the pinned Buildx and is signed in to Docker Hub.
#
# Usage: image-tags.sh <tag> <image>=<digest> ...      e.g. image-tags.sh v0.401.0 guidedtraffic/quader=sha256:…
set -euo pipefail

[ "$#" -ge 2 ] || { echo "usage: $0 <tag> <image>=<digest> ..." >&2; exit 2; }
tag="$1"
shift
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "::error::the release tag is not vX.Y.Z"; exit 1; }

failed=0
for pair in "$@"; do
  image="${pair%%=*}" want="${pair#*=}"
  [[ "$want" =~ ^sha256:[0-9a-f]{64}$ ]] || { echo "::error::no image digest for ${image}"; failed=1; continue; }
  have="$(docker buildx imagetools inspect "${image}:${tag}" --format '{{ json .Manifest }}' | jq -r '.digest // empty')" || have=""
  if [ "$have" != "$want" ]; then
    echo "::error::${image}:${tag} resolves to ${have:-nothing}, the release pushed ${want}"
    failed=1
    continue
  fi
  echo "ok    ${image}:${tag} is ${want}"
done
exit "$failed"
