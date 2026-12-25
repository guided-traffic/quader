#!/usr/bin/env bash
# Writes the tags and the labels of one release image to the step's outputs `tags` and `labels`, a line each (build.yml), from the
# release's tag, its commit and the checkout alone. docker/metadata-action writes the same, but asks GitHub's API for the repository on
# every run, whatever its inputs, and fails with it: v0.392.2 got no image of the documentation, of the Bastion and no chart on
# 2026-12-22 because the API was unavailable for a moment (Q-ARCH-1537).
#
# The version tags carry the v of the release tag, and no second tag without it is written (Q-HA-2131).
#
# Usage: image-meta.sh <image> <title> <description>      e.g. image-meta.sh guidedtraffic/quader quader "Quader, an artifact …"
# Reads GITHUB_REF_NAME (vX.Y.Z), GITHUB_SHA and GITHUB_OUTPUT, as every step of a release has them.
set -euo pipefail

[ "$#" -eq 3 ] || { echo "usage: $0 <image> <title> <description>" >&2; exit 2; }
image="$1" title="$2" description="$3"
home="https://github.com/guided-traffic/quader"

[[ "$GITHUB_REF_NAME" =~ ^v([0-9]+)\.([0-9]+)\.([0-9]+)$ ]] || { echo "::error::the release tag is not vX.Y.Z"; exit 1; }
major="${BASH_REMATCH[1]}" minor="${BASH_REMATCH[2]}" patch="${BASH_REMATCH[3]}"
# The commit's date, as the binary's own (build.yml, "Get the commit date"): the same tag gives the same labels.
created="$(TZ=UTC git log -1 --format=%cd --date=format-local:%Y-%m-%dT%H:%M:%SZ "$GITHUB_SHA")"

tee -a "$GITHUB_OUTPUT" <<END
tags<<TAGS
$image:v$major.$minor.$patch
$image:v$major.$minor
$image:v$major
$image:sha-${GITHUB_SHA:0:7}
$image:latest
TAGS
labels<<LABELS
org.opencontainers.image.created=$created
org.opencontainers.image.description=$description
org.opencontainers.image.documentation=$home
org.opencontainers.image.licenses=Apache-2.0
org.opencontainers.image.revision=$GITHUB_SHA
org.opencontainers.image.source=$home
org.opencontainers.image.title=$title
org.opencontainers.image.url=$home
org.opencontainers.image.vendor=Guided Traffic
org.opencontainers.image.version=v$major.$minor.$patch
LABELS
END
