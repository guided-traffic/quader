#!/usr/bin/env bash
# The client images of the acceptance suites, built once per change of their inputs and reused (Q-ARCH-520, Q-ARCH-638, Q-ARCH-1528,
# Q-ARCH-1529):
#
#   client-images.sh key <set>                   prints the cache key of the set's images
#   client-images.sh build <set> <tar>           builds the images and writes <tar>; on a failure writes the reason to <tar>.failure
#   client-images.sh load <set> <tar> [<note>]   loads the images from <tar>. Without a tar: when <note> (the builder's <tar>.failure)
#                                                exists, fails with a sentence that names the images and the fetch that failed; else
#                                                the cache has lost the entry since the builder saw it, and it builds the images here
#
# <set> is a set of client-images.sets (its images are those of `make <set>-clients-image`). In CI the composite
# .github/actions/client-images runs `key`, then in the job `clients images` of the run (one matrix row per set and runner kind) a
# lookup of the cache and on a miss `build` and the save, and in every leg the restore and `load`. No workflow step builds a clients
# image another way (tests of internal/tools/ciworkflows).
#
# Why: each build installs OS packages and tools from hosts outside. In Test and Release 44519652288 (2026-11-19) `e2e (nuget)` and
# `e2e (ci)` failed in the image build after ten minutes because archive.ubuntu.com did not answer (F-158), although nothing the image is
# made of had changed. On 2026-11-23 the inputs had changed, and eleven legs built the same NuGet image side by side against an archive
# that trickled, each until its step's limit of 30 minutes: hence one build per run, and a bound per fetch.
#
# The key is a hash of everything the images are made of, so that a changed input rebuilds and nothing else does:
#   - the set's rows of client-images.sets, and of no other set;
#   - client-images-tar.sh, the code that builds and writes the tar. This script is no input: it holds no fact of an image;
#   - the files of the set's build context (node_modules left out): the Dockerfiles, build.sh, the entrypoints, the lockfiles;
#   - the scripts its Dockerfiles run their fetches through (the build context `ci`);
#   - the pins of tools/versions.env the build reads (name and value). They name the base images by digest;
#   - the forwarder test/e2e/clients/fwd that a set copies in, as the SHA-256 of the binary itself, built here for linux/<arch>: its
#     source, its dependencies and the Go toolchain all end up in that hash (the build is reproducible: -trimpath, no cgo, and
#     -buildvcs=false, because Go otherwise stamps the commit into the binary, which changed the key with every commit; Q-ARCH-595);
#   - the architecture.
# What it leaves out on purpose: the apt, pip and npm indexes at build time are not inputs of the repository (the pins name exact
# versions where the image needs one).
#
# A build first pulls the set's base images through fetch.sh, 180 s per attempt and three attempts; the docker driver of Buildx takes an
# image the daemon holds, so the build itself fetches no base image. A build that fails prints one `::error::` line that names the
# images and every `::error::` line of the fetch scripts inside the build (which fetch, its bound, how many attempts).
#
# Writes to GITHUB_OUTPUT when that is set: key=... (`key`), built=true (`build`), and bases=<the pulled base images> when `load` built.
set -euo pipefail

scripts_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$scripts_dir/../.." && pwd)"
sets="$scripts_dir/client-images.sets"
fetch="$scripts_dir/fetch.sh"
# shellcheck source=.github/scripts/client-images-tar.sh
. "$scripts_dir/client-images-tar.sh"

usage() {
  echo "usage: client-images.sh key <set> | build <set> <tar> | load <set> <tar> [<note>]   (set: $(awk '/^[a-z]/ && $2 == "dir" { printf "%s%s", sep, $1; sep = ", " }' "$sets"))" >&2
  exit 2
}
[ "$#" -ge 2 ] || usage
command="$1" set_name="$2"

# The tag of the images is the checkout's (deploy/dev/dev-tag.sh: `dev` in a main checkout, as on every runner), the tag
# deploy/dev/e2e.sh loads; `dev` where the script runs outside a repository with that file.
tag="$("$repo_root/deploy/dev/dev-tag.sh" 2>/dev/null || echo dev)"

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) arch="$(uname -m)" ;;
esac

# rows prints the set's rows, their blanks made one; everything below knows a set from here, and the key hashes this output.
rows() { awk -v set="$set_name" '$1 == set { $1 = $1; print }' "$sets"; }

dir="" forwarder=yes images=() pins=() scripts=()
while read -r _ field values; do
  read -r -a words <<< "$values"
  case "$field" in
    dir) dir="$values" ;;
    images) for w in "${words[@]}"; do images+=("$w:$tag"); done ;;
    pins) for w in "${words[@]}"; do pins+=("${w//\{ARCH\}/$(printf '%s' "$arch" | tr '[:lower:]' '[:upper:]')}"); done ;;
    scripts) scripts+=("${words[@]}") ;;
    forwarder) forwarder="$values" ;;
    *) echo "client-images: the set $set_name has a row of an unknown field: $field" >&2; exit 1 ;;
  esac
done < <(rows)
[ -n "$dir" ] || usage

output() { if [ -n "${GITHUB_OUTPUT:-}" ]; then echo "$1" >> "$GITHUB_OUTPUT"; fi; }

sha() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum | awk '{print $1}'; else shasum -a 256 | awk '{print $1}'; fi
}

# pin NAME prints the value of a pin of tools/versions.env.
pin() {
  local line
  line="$(grep -E "^$1=." "$repo_root/tools/versions.env" | head -n 1)" || { echo "client-images: $1 is not set in tools/versions.env" >&2; return 1; }
  printf '%s\n' "${line#*=}"
}

# inputs prints one line per input of the key: the lines are sorted where their order is not fixed, so the same inputs give
# the same text on every runner.
inputs() {
  local f p value tmp
  rows | sed 's/^/row /'
  echo "arch linux/$arch"
  echo "tar $(sha < "$scripts_dir/client-images-tar.sh")"
  for p in "${pins[@]}"; do
    value="$(pin "$p")" || return 1
    echo "$p=$value"
  done
  while IFS= read -r f; do
    echo "file $f $(sha < "$repo_root/$f")"
  done < <(cd "$repo_root" && find "$dir" -type f ! -path '*/node_modules/*' | LC_ALL=C sort)
  for f in ${scripts[@]+"${scripts[@]}"}; do
    echo "file .github/scripts/$f $(sha < "$scripts_dir/$f")"
  done
  [ "$forwarder" = yes ] || return 0
  tmp="$(mktemp -d)"
  # The binary build.sh copies into the image, built as build.sh builds it but without the VCS stamp, which is metadata and not
  # code: its hash covers the source, the modules and the toolchain, and nothing of the checkout (no path, no commit).
  (cd "$repo_root" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -buildvcs=false -o "$tmp/fwd" ./test/e2e/clients/fwd) || return 1
  echo "forwarder $(sha < "$tmp/fwd")"
  rm -rf "$tmp"
}

log="$(mktemp)"
trap 'rm -f "$log"' EXIT

# errors: the `::error::` lines of the fetch scripts in the log, behind BuildKit's step prefix ("#9 61.03 ::error::...").
errors() { grep -o '::error::.*' "$log" | sed 's/^::error:://' | LC_ALL=C sort -u | awk 'NR > 1 { printf "; " } { printf "%s", $0 }' || true; }

# make_images pulls the base images and builds the set. On a failure it returns 1 with the reason in $why; $bases holds what it pulled.
why="" bases=()
make_images() {
  local start=$SECONDS p ref status
  for p in "${pins[@]}"; do
    case "$p" in *_IMAGE) ;; *) continue ;; esac
    ref="$(pin "$p" 2>/dev/null)" || { why="$p is not set in tools/versions.env"; return 1; }
    status=0
    "$fetch" "the pull of the base image $ref" 180 3 docker pull --quiet "$ref" >"$log" 2>&1 || status=$?
    # Shown without the workflow command: the one annotation is this script's, which names the images.
    sed 's/^::error::/error: /' "$log"
    [ "$status" -eq 0 ] || { why="$(errors)"; return 1; }
    bases+=("$ref")
  done
  echo "client-images: pulled the base images of the set $set_name in $((SECONDS - start)) s"
  status=0
  images_build "$repo_root/$dir" >"$log" 2>&1 || status=$?
  cat "$log"
  [ "$status" -eq 0 ] && return 0
  why="$(errors)"
  why="${why:-the build failed with exit $status and named no fetch; its output is above}"
  return 1
}

case "$command" in
  key)
    [ "$#" -eq 2 ] || usage
    text="$(inputs)"
    key="e2e-clients-${set_name}-linux-${arch}-$(printf '%s\n' "$text" | sha)"
    printf '%s\n' "$text" | sed 's/^/client-images: /' >&2
    echo "$key"
    output "key=$key"
    ;;
  build)
    [ "$#" -eq 3 ] || usage
    tar="$3"
    trap 'rm -f "$tar.part" "$log"' EXIT
    rm -f "$tar.failure"
    mkdir -p "$(dirname "$tar")"
    start=$SECONDS
    if ! make_images; then
      # The one line of a failed build, in the log and in <tar>.failure for the legs.
      text="the $set_name clients images (${images[*]}) were not built: $why"
      echo "::error::client-images: $text"
      printf '%s\n' "$text" > "$tar.failure"
      exit 1
    fi
    images_write "$tar" "${images[@]}"
    echo "client-images: built ${images[*]} and wrote $tar ($(du -h "$tar" | awk '{print $1}')) in $((SECONDS - start)) s"
    output "built=true"
    ;;
  load)
    [ "$#" -eq 3 ] || [ "$#" -eq 4 ] || usage
    tar="$3" note="${4:-}"
    start=$SECONDS
    if [ -s "$tar" ]; then
      if images_load "$tar" "${images[@]}"; then
        echo "client-images: loaded ${images[*]} from $tar in $((SECONDS - start)) s; nothing built, nothing fetched"
        exit 0
      fi
      why="the tar the cache returned does not load (a partial entry); delete the entry (gh cache delete <key>) and run the job \"clients images\" again"
    elif [ -n "$note" ] && [ -s "$note" ]; then
      why="the job \"clients images\" of this run did not build them: $(cat "$note")"
    elif make_images; then
      echo "::warning::client-images: the cache has lost the $set_name clients images since the job \"clients images\" of this run (it holds 10 GB, the least recently used entry goes first); this leg built them again in $((SECONDS - start)) s"
      output "bases=${bases[*]}"
      exit 0
    else
      why="the cache has lost them since the job \"clients images\" of this run, and this leg did not build them: $why"
    fi
    echo "::error::client-images: the $set_name clients images (${images[*]}) are not there: $why"
    exit 1
    ;;
  *) usage ;;
esac
