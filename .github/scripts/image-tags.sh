#!/usr/bin/env bash
# The release's tag of each image and the digest it stands for (R-HA-047, Q-HA-2130): a chart names an image <repository>:<tag>@<digest>,
# a container runtime pulls the digest and never compares the two, so the release does. It reads the registry with
# `docker buildx imagetools`, so the job has jq, installs the pinned Buildx and is signed in to Docker Hub.
#
# Usage: image-tags.sh <tag> <image>=<digest> ...      e.g. image-tags.sh v0.401.0 guidedtraffic/quader=sha256:…
#   asserts that the tag of each image resolves to the digest. build.yml runs it after it tags an image and again, over all five images,
#   before the chart job writes the digests into the charts.
#        image-tags.sh --free <tag> <image>=<digest> ...
#   runs before an image is tagged and prints, one line per image, the digest its tag may be set to: the digest given when the tag does not
#   exist or names it already. A tag that names another digest was released by an earlier run of this release, and a release's tag is
#   set once: the job ends with the sentence that names the way on. Where the run is started again before its charts are out, the image that
#   is out stays and its digest is printed, so the charts name it. Messages go to the standard error.
set -euo pipefail

free=""
[ "${1:-}" != --free ] || { free=1; shift; }
[ "$#" -ge 2 ] || { echo "usage: $0 [--free] <tag> <image>=<digest> ..." >&2; exit 2; }
[ -z "$free" ] || exec 3>&1 1>&2
tag="$1"
shift
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "::error::the release tag is not vX.Y.Z"; exit 1; }

# released <image>: the digest its tag names, nothing when the registry says there is no such tag; any other answer ends the job. Buildx
# tells the two apart by its words alone (v0.39.1, read from a registry that answers 404 and from one that answers 401, 429 and 500).
released() {
  local answer
  if answer="$(docker buildx imagetools inspect "$1:${tag}" --format '{{ json .Manifest }}' 2>"$errors")"; then
    jq -er '.digest' <<< "$answer" && return
  elif grep -qF "$1:${tag}: not found" "$errors"; then
    return
  fi
  echo "::error::the registry did not say whether $1:${tag} is released already: ${answer}$(tr '\n' ' ' < "$errors")" >&2
  exit 1
}

# charts_are_out: whether the chart repository has the packages of this release, which name the digests of its images.
charts_are_out() {
  git fetch --quiet --depth 1 origin gh-pages || { echo "::error::the branch gh-pages did not say whether the charts of ${tag} are out"; exit 1; }
  git cat-file -e "FETCH_HEAD:quader-${tag#v}.tgz" 2>/dev/null
}

errors="$(mktemp)"
trap 'rm -f "$errors"' EXIT
failed=0
for pair in "$@"; do
  image="${pair%%=*}" want="${pair#*=}"
  [[ "$want" =~ ^sha256:[0-9a-f]{64}$ ]] || { echo "::error::no image digest for ${image}"; failed=1; continue; }
  if [ -n "$free" ]; then
    have="$(released "$image")"
    if [ "${have:-$want}" != "$want" ]; then
      if [ "${GITHUB_RUN_ATTEMPT:-1}" -le 1 ] || charts_are_out; then
        echo "::error::${image}:${tag} is released already as ${have}; run the failed jobs alone: gh run rerun ${GITHUB_RUN_ID:-<run id>} --failed"
        exit 1
      fi
      echo "kept  ${image}:${tag} is out as ${have}; the image this run built (${want}) gets no tag"
    fi
    echo "${have:-$want}" >&3
    continue
  fi
  have="$(docker buildx imagetools inspect "${image}:${tag}" --format '{{ json .Manifest }}' | jq -r '.digest // empty')" || have=""
  if [ "$have" != "$want" ]; then
    echo "::error::${image}:${tag} resolves to ${have:-nothing}, the release pushed ${want}"
    failed=1
    continue
  fi
  echo "ok    ${image}:${tag} is ${want}"
done
exit "$failed"
