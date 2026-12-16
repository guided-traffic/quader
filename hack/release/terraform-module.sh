#!/usr/bin/env bash
# The release archive of the module quader-project (terraform-provider.md R-TFP-011, Q-TFP-40): the module's files at the archive's
# root, with the provider's source address rewritten from the development address to the one the release's provider is published
# under, and that release's version as the provider's lower bound. The archive is what the Terraform format's module upload takes
# (formats/terraform.md R-TF-004):
#
#   curl -fsS -T <archive> -H "Authorization: Bearer $QUADER_TOKEN" \
#     "<repository URL>upload/modules/<namespace>/quader-project/quader/<version>"
#
# Usage: hack/release/terraform-module.sh <version> <provider source> <archive>
#   version          the release's version, with or without a leading v (0.250.0)        # example
#   provider source  the provider's published address, <host>/<namespace>/quader          # example: quader.example.com/platform/quader
#   archive          the .tar.gz to write; its directory is created
#
# The archive is the same bytes for the same inputs: files in a fixed order, owner 0, the time of the release's commit, gzip without
# a name or a time.
set -euo pipefail

if [ "$#" -ne 3 ]; then
  echo "usage: $0 <version> <provider source> <archive>" >&2
  exit 2
fi
version="${1#v}"
source_addr="$2"
archive="$3"
dev_addr="terraform.local/quader/quader"
module_dir="$(cd "$(dirname "$0")/../../terraform/modules/quader-project" && pwd)"
files=(README.md main.tf outputs.tf variables.tf versions.tf)

if ! [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "terraform-module: $1 is no SemVer version without build metadata" >&2
  exit 2
fi
if ! [[ "$source_addr" =~ ^[^/]+/[^/]+/quader$ ]]; then
  echo "terraform-module: $source_addr is no provider address <host>/<namespace>/quader" >&2
  exit 2
fi

stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
for f in "${files[@]}"; do
  cp "$module_dir/$f" "$stage/$f"
done

# Exactly one line names the development address; it becomes the published address with the release as the lower bound.
if [ "$(grep -c "source = \"$dev_addr\"" "$stage/versions.tf")" -ne 1 ]; then
  echo "terraform-module: versions.tf does not name $dev_addr exactly once" >&2
  exit 1
fi
awk -v dev="source = \"$dev_addr\"" -v addr="$source_addr" -v ver="$version" '
  index($0, dev) { sub(/source = .*/, "source  = \"" addr "\""); print; sub(/source .*/, "version = \">= " ver "\""); print; next }
  { print }' "$stage/versions.tf" > "$stage/versions.tf.new"
mv "$stage/versions.tf.new" "$stage/versions.tf"
if grep -q "$dev_addr" "$stage"/*.tf; then
  echo "terraform-module: the development address is left in the archive" >&2
  exit 1
fi

# The commit's time, so a rebuild of the same commit gives the same bytes.
stamp="$(git -C "$module_dir" log -1 --format=%ct 2>/dev/null || echo 0)"
for f in "${files[@]}"; do
  touch -d "@$stamp" "$stage/$f" 2>/dev/null || touch -t "$(date -u -r "$stamp" +%Y%m%d%H%M.%S)" "$stage/$f"
done
mkdir -p "$(dirname "$archive")"
if grep -q 'GNU tar' < <(tar --version 2>/dev/null); then
  owner=(--owner=0 --group=0 --numeric-owner --format=ustar)
else
  owner=(--uid 0 --gid 0 --uname "" --gname "" --format ustar)
fi
tar -C "$stage" "${owner[@]}" -cf - "${files[@]}" | gzip -n -9 > "$archive"
echo "terraform-module: $archive ($version, provider $source_addr)"
