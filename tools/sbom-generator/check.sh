#!/usr/bin/env bash
# The check of the SBOM generator before a release (Q-HA-166; Test and Release, job sbom-generator): builds the generator
# at the pins, builds a two-platform test image with it as the SBOM generator, writes the image to a file (nothing is
# pushed to a public registry) and asserts that both attestations name the pinned syft. A syft bump that breaks the
# generator fails here, in a pull request or push run, and never in a release.
#
# Needs Docker with buildx and jq. Uses a registry container and a buildx builder of its own on Docker's default bridge network, both
# removed at the end.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
set -a
# shellcheck source=SCRIPTDIR/../versions.env
. "$here/../versions.env"
set +a

export QUADER_SBOM_RUN="check-${GITHUB_RUN_ID:-$$}-${GITHUB_RUN_ATTEMPT:-0}"
builder="quader-sbom-builder-${QUADER_SBOM_RUN}"
tmp="$(mktemp -d)"
cleanup() {
  docker buildx rm -f "$builder" >/dev/null 2>&1 || true
  "$here/registry.sh" down || true
  rm -rf "$tmp"
}
trap cleanup EXIT

"$here/registry.sh" start >/dev/null
"$here/registry.sh" buildkitd-config > "$tmp/buildkitd.toml"
docker buildx create --name "$builder" --driver docker-container --driver-opt "image=$BUILDKIT_IMAGE" --buildkitd-config "$tmp/buildkitd.toml" --bootstrap >/dev/null
export BUILDX_BUILDER="$builder"

ref="$("$here/registry.sh" up)"
echo "generator: $ref"

# A base image, a file, an SPDX document of one package and a RUN step that resolves a public name the release build needs (the Go
# module proxy): a builder whose RUN steps cannot resolve names fails here, as release v0.25.1 did. The RUN step runs under emulation
# on a foreign architecture, as the generator does. The SPDX document stands for the docs search's model.spdx.json (R-AGENT-017): a
# generator that no longer puts an SBOM the image carries into the attestation fails here, before a release, and so does one that
# guesses CPEs beside the one the document names.
mkdir "$tmp/app"
printf 'FROM %s\nCOPY hello /hello\nCOPY carried.spdx.json /usr/share/check/carried.spdx.json\nRUN ["/bin/busybox", "nslookup", "proxy.golang.org"]\n' \
  "$SBOM_GENERATOR_SHELL_IMAGE" > "$tmp/app/Containerfile"
echo hello > "$tmp/app/hello"
carried="pkg:generic/quader-sbom-check@1"
carried_cpe="cpe:2.3:a:guided-traffic:quader-sbom-check:1:*:*:*:*:*:*:*"
cat > "$tmp/app/carried.spdx.json" <<SPDX
{"spdxVersion": "SPDX-2.3", "dataLicense": "CC0-1.0", "SPDXID": "SPDXRef-DOCUMENT", "name": "quader-sbom-check",
 "documentNamespace": "https://github.com/guided-traffic/quader/spdx/sbom-check",
 "creationInfo": {"created": "2026-12-16T00:00:00Z", "creators": ["Tool: check.sh"]},
 "packages": [{"name": "quader-sbom-check", "SPDXID": "SPDXRef-Package-check", "versionInfo": "1", "downloadLocation": "NOASSERTION",
   "filesAnalyzed": false, "licenseConcluded": "Apache-2.0", "licenseDeclared": "Apache-2.0", "copyrightText": "NOASSERTION",
   "externalRefs": [{"referenceCategory": "SECURITY", "referenceType": "cpe23Type", "referenceLocator": "$carried_cpe"},
                    {"referenceCategory": "PACKAGE-MANAGER", "referenceType": "purl", "referenceLocator": "$carried"}]}],
 "relationships": [{"spdxElementId": "SPDXRef-DOCUMENT", "relationshipType": "DESCRIBES", "relatedSpdxElement": "SPDXRef-Package-check"}]}
SPDX
docker buildx build --platform linux/amd64,linux/arm64 --provenance=true --sbom="generator=$ref" \
  -f "$tmp/app/Containerfile" --output "type=oci,dest=$tmp/app.tar" "$tmp/app" >&2
"$here/creators.sh" oci "$tmp/app.tar"
"$here/package.sh" oci "$tmp/app.tar" "$carried" "$carried_cpe"
