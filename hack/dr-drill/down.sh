#!/usr/bin/env bash
# Deletes the drill's two kind clusters by their names, and nothing else. The runs' records under .dev/dr-drill stay.
#
#   hack/dr-drill/down.sh
set -euo pipefail
# shellcheck source=hack/dr-drill/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
for c in "$SITE_A" "$SITE_B"; do
  if grep -qx "$c" < <(kind get clusters 2>/dev/null); then
    kind delete cluster --name "$c" >/dev/null 2>&1 && log "deleted $c"
  fi
done
