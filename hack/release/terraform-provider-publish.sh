#!/usr/bin/env bash
# Publishes the release files of Quader's Terraform provider to the Terraform repository of the owner's installation
# (docs/spec/terraform-provider.md R-TFP-002, Q-TFP-10, Q-TFP-36), from a job of GitHub Actions with `id-token: write`:
#
#   hack/release/terraform-provider-publish.sh <dir of hack/release/terraform-provider.sh> <vX.Y.Z>
#
# QUADER_URL is the installation's base URL and QUADER_TERRAFORM_REPOSITORY the repository's <projectKey>/<repoKey>, repository
# variables of GitHub Actions, no secrets. Without either the script says so and publishes nothing. The job holds no stored
# credential: it asks GitHub for an ID token whose audience is the installation's base URL, exchanges it at the installation for a
# CI token (R-CI-007), whose mapping grants deploy on that one repository, uploads every file in one request (formats/terraform.md
# R-TF-006) and revokes the token. The installation signs SHA256SUMS with the repository's key (Q-TFP-35). The same files again
# answer 200, so a job that runs again is safe; other bytes for a published version answer 409.
set -euo pipefail

[ "$#" -eq 2 ] || { echo "usage: $0 <dir> <vX.Y.Z>" >&2; exit 2; }
dir="$1"
tag="$2"
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "the tag is not vX.Y.Z" >&2; exit 2; }
version="${tag#v}"

if [ -z "${QUADER_URL:-}" ] || [ -z "${QUADER_TERRAFORM_REPOSITORY:-}" ]; then
  echo "::notice title=Terraform provider not published::The repository variables QUADER_URL and QUADER_TERRAFORM_REPOSITORY are not both set, so the provider ${version} goes to no installation. It is attached to the release."
  exit 0
fi
[[ "$QUADER_URL" =~ ^https://[^/?#[:space:]]+(/[^?#[:space:]]*)?$ ]] || { echo "::error::QUADER_URL is not an https base URL" >&2; exit 1; }
[[ "$QUADER_TERRAFORM_REPOSITORY" =~ ^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$ ]] \
  || { echo "::error::QUADER_TERRAFORM_REPOSITORY is not <projectKey>/<repoKey>" >&2; exit 1; }
[ -n "${ACTIONS_ID_TOKEN_REQUEST_URL:-}" ] || { echo "::error::the job has no ID token: it needs the permission id-token: write" >&2; exit 1; }

base="${QUADER_URL%/}"
files=("$dir"/terraform-provider-quader_"${version}"_*)
[ -e "${files[0]}" ] || { echo "::error::${dir} holds no release file of ${version}" >&2; exit 1; }

# The ID token's audience is the installation's base URL, the issuer's default audience (R-CI-001).
audience="$(jq -rn --arg v "$base" '$v | @uri')"
id_token="$(curl -sS --fail --retry 3 -H "Authorization: bearer ${ACTIONS_ID_TOKEN_REQUEST_TOKEN}" \
  "${ACTIONS_ID_TOKEN_REQUEST_URL}&audience=${audience}" | jq -er .value)"
echo "::add-mask::${id_token}"

response="$(printf '%s' "$id_token" | curl -sS --retry 3 \
  --data-urlencode 'grant_type=urn:ietf:params:oauth:grant-type:token-exchange' \
  --data-urlencode 'subject_token_type=urn:ietf:params:oauth:token-type:id_token' \
  --data-urlencode 'subject_token@-' \
  "${base}/api/v1/auth/oidc/token")"
token="$(printf '%s' "$response" | jq -er '.access_token // empty')" \
  || { printf '%s\n' "$response" | jq '{error, error_description, reason, requestId}' >&2; exit 1; }
echo "::add-mask::${token}"
revoke() {
  printf 'Authorization: Bearer %s\n' "$token" | curl -sS -X DELETE -H @- -o /dev/null "${base}/api/v1/tokens/current" || true
}
trap revoke EXIT

form=()
for i in "${!files[@]}"; do
  form+=(-F "file${i}=@${files[$i]}")
done
url="${base}/api/terraform/${QUADER_TERRAFORM_REPOSITORY}/upload/providers/quader/quader/${version}"
answer="$(printf 'Authorization: Bearer %s\n' "$token" | curl -sS --fail-with-body --retry 3 -X PUT -H @- "${form[@]}" "$url")" \
  || { printf '%s\n' "$answer" >&2; echo "::error::the upload to ${url} failed" >&2; exit 1; }
printf '%s\n' "$answer" | jq '{namespace, type, version, protocols, keyId, platforms: [.platforms[] | "\(.os)_\(.arch)"]}'
echo "::notice title=Terraform provider published::quader/quader ${version} in ${QUADER_TERRAFORM_REPOSITORY} of ${base}"
