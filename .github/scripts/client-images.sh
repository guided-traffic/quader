#!/usr/bin/env bash
# The client images of the acceptance suites, built once per change of their inputs and reused (Q-ARCH-520, Q-ARCH-521, Q-ARCH-638):
#
#   client-images.sh key <set>                   prints the cache key of the set's images
#   client-images.sh build <set> <tar>           builds the images and writes <tar>; on a failure writes the reason to <tar>.failure
#   client-images.sh load <set> <tar> [<note>]   loads the images from <tar>; without a loadable tar fails with a sentence that names
#                                                the images and, from <note> (the builder's <tar>.failure), the fetch that failed
#
# <set> is npm, nuget, oci, apt, ansible, terraform, huggingface, ollama, pypi, maven, rpm, apk, conda, cargo, composer, rubygems, pub, conan, cran, vsx or hex: the images of `make <set>-clients-image`, under the names deploy/dev/e2e.sh loads
# into kind. In CI the composite .github/actions/client-images runs `key`, then in the job `clients images` of the run (one
# matrix row per set and runner kind, Q-ARCH-638) a lookup of the cache and on a miss `build` and the save, and in every leg the
# restore and `load`. No workflow step builds a clients image another way, and no leg builds one (tests of
# internal/tools/ciworkflows hold both).
#
# Why: each build installs OS packages and tools from hosts outside (the Ubuntu and Debian archives, npm, NuGet, PyPI,
# Microsoft's registry, Docker Hub, quay.io, ghcr.io, GitHub's release downloads, the Go module proxy, Maven Central, Gradle's distribution site). In Test and Release 44519652288 (2026-11-19) `e2e (nuget)` and `e2e (ci)` failed in
# the image build after ten minutes because archive.ubuntu.com did not answer (F-158), although nothing the image is made of had
# changed. With the cache a leg whose inputs did not change loads the images from the tar and contacts none of those hosts. On
# 2026-11-23 the inputs had changed, and three legs of one push and eight of the nightly built the same NuGet image side by side
# against an archive that trickled, each until its step's limit of 30 minutes: hence one build per run, and a bound per fetch.
#
# The key is a hash of everything the images are made of, so that a changed input rebuilds and nothing else does:
#   - the files of the set's build context (its directory under test/e2e, node_modules left out): the Dockerfiles, build.sh,
#     the entrypoints, the lockfiles and constraint files;
#   - the scripts its Dockerfiles run their fetches through (.github/scripts/apt-install.sh, fetch.sh; the build context `ci`);
#   - the pins of tools/versions.env the build reads (name and value);
#   - the forwarder test/e2e/clients/fwd that every set copies in (all images but Podman's), as the SHA-256 of the binary itself, built
#     here for linux/<arch>: its source, its dependencies and the Go toolchain all end up in that hash (the build is
#     reproducible: -trimpath, no cgo, and -buildvcs=false, because Go otherwise stamps the commit, its time and the main
#     module's pseudo-version into the binary, which changed the key with every commit; Q-ARCH-595);
#   - this script, so that a change of what it writes or loads rebuilds;
#   - the architecture.
# What it leaves out on purpose: the base images are named by digest in the pins, so the pins cover them; the apt, pip and
# npm indexes at build time are not inputs of the repository (the pins name exact versions where the image needs one).
#
# `build` first pulls the set's base images (the pins named *_IMAGE) through fetch.sh, 180 s per attempt and three attempts: the
# job `clients images` sets up Buildx with the docker driver, whose builds take an image the daemon holds, so the build itself
# fetches no base image. A build that fails prints one `::error::` line that names the images and every `::error::` line of the
# fetch scripts inside the build (which fetch, its bound, how many attempts), and writes the same sentence to <tar>.failure.
# On a build it writes the tar under a temporary name and renames it at the end, so a failed save leaves no tar behind.
#
# Writes built=true (`build`) and key=... (`key`) to GITHUB_OUTPUT when that is set.
set -euo pipefail

usage() { echo "usage: client-images.sh key <set> | build <set> <tar> | load <set> <tar> [<note>]   (set: npm, nuget, oci, apt, ansible, terraform, huggingface, ollama, pypi, maven, rpm, apk, conda, cargo, composer, rubygems, pub, conan, cran, vsx, hex)" >&2; exit 2; }
[ "$#" -ge 2 ] || usage
command="$1" set_name="$2"

script="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/$(basename "${BASH_SOURCE[0]}")"
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
fetch="$repo_root/.github/scripts/fetch.sh"
# The tag of the images is the checkout's (deploy/dev/dev-tag.sh: `dev` in a main checkout, as on every runner), the tag
# deploy/dev/e2e.sh loads; `dev` where the script runs outside a repository with that file.
tag="$("$repo_root/deploy/dev/dev-tag.sh" 2>/dev/null || echo dev)"

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) arch="$(uname -m)" ;;
esac

# The images of each set (the names deploy/dev/e2e.sh loads), its build context and the pins its build.sh reads; forwarder=no for a
# set whose images carry no forwarder, so that a change of the forwarder does not rebuild them.
forwarder=yes
case "$set_name" in
  npm)
    dir=test/e2e/clients
    images=("quader-e2e-clients:$tag")
    pins=(E2E_CLIENTS_NODE_IMAGE E2E_CLIENTS_CURL_VERSION E2E_CLIENTS_JQ_VERSION)
    scripts=(.github/scripts/apt-install.sh .github/scripts/fetch.sh)
    build() { "$repo_root/test/e2e/clients/build.sh" "${images[0]}"; } ;;
  nuget)
    dir=test/e2e/nugetclients
    images=("quader-e2e-nugetclients:$tag")
    pins=(E2E_NUGETCLIENTS_SDK_IMAGE E2E_NUGETCLIENTS_SDK8_IMAGE E2E_NUGETCLIENTS_SDK9_IMAGE E2E_NUGETCLIENTS_MONO_VERSION
      E2E_NUGETCLIENTS_JQ_VERSION E2E_NUGETCLIENTS_NUGET_EXE_VERSION E2E_NUGETCLIENTS_NUGET_EXE_SHA256
      E2E_NUGETCLIENTS_DOTNET_SYMBOL_VERSION E2E_NUGETCLIENTS_DOTNET_SYMBOL_SHA256)
    scripts=(.github/scripts/apt-install.sh .github/scripts/fetch.sh)
    build() { "$repo_root/test/e2e/nugetclients/build.sh" "${images[0]}"; } ;;
  oci)
    dir=test/e2e/ociclients
    images=("quader-e2e-ociclients-docker:$tag" "quader-e2e-ociclients-podman:$tag" "quader-e2e-ociclients-cosign:$tag" "quader-e2e-ociclients-dmr:$tag")
    pins=(E2E_OCICLIENTS_DOCKER_IMAGE E2E_OCICLIENTS_PODMAN_IMAGE E2E_OCICLIENTS_COSIGN_IMAGE E2E_OCICLIENTS_DMR_VERSION E2E_OCICLIENTS_DMR_SUM)
    # build.sh bounds the Go module downloads of dmr with fetch.sh on the host; the script changes no byte of an image, so it is no input
    scripts=()
    build() { "$repo_root/test/e2e/ociclients/build.sh" "${images[0]}" "${images[1]}" "${images[2]}" "${images[3]}"; } ;;
  apt)
    dir=test/e2e/aptclients
    images=("quader-e2e-aptclients-debian13:$tag" "quader-e2e-aptclients-debian12:$tag" "quader-e2e-aptclients-ubuntu2404:$tag" "quader-e2e-aptclients-ubuntu2204:$tag")
    pins=(E2E_APTCLIENTS_DEBIAN13_IMAGE E2E_APTCLIENTS_DEBIAN12_IMAGE E2E_APTCLIENTS_UBUNTU2404_IMAGE E2E_APTCLIENTS_UBUNTU2204_IMAGE)
    scripts=(.github/scripts/apt-install.sh)
    build() { "$repo_root/test/e2e/aptclients/build.sh" quader-e2e-aptclients-; } ;;
  ansible)
    dir=test/e2e/ansibleclients
    images=("quader-e2e-ansibleclients-core217:$tag" "quader-e2e-ansibleclients-core221:$tag")
    pins=(E2E_ANSIBLECLIENTS_CORE217_IMAGE E2E_ANSIBLECLIENTS_CORE217_VERSION E2E_ANSIBLECLIENTS_CORE221_IMAGE E2E_ANSIBLECLIENTS_CORE221_VERSION)
    scripts=(.github/scripts/apt-install.sh .github/scripts/fetch.sh)
    build() { "$repo_root/test/e2e/ansibleclients/build.sh" quader-e2e-ansibleclients-; } ;;
  terraform)
    dir=test/e2e/terraformclients
    images=("quader-e2e-terraformclients-terraform15:$tag" "quader-e2e-terraformclients-terraform:$tag" "quader-e2e-terraformclients-tofu:$tag")
    pins=(E2E_TERRAFORMCLIENTS_BASE_IMAGE E2E_TERRAFORMCLIENTS_TERRAFORM15_VERSION E2E_TERRAFORMCLIENTS_TERRAFORM15_SHA256_LINUX_AMD64
      E2E_TERRAFORMCLIENTS_TERRAFORM15_SHA256_LINUX_ARM64 TERRAFORM_VERSION TERRAFORM_SHA256_LINUX_AMD64 TERRAFORM_SHA256_LINUX_ARM64
      TOFU_VERSION TOFU_SHA256_LINUX_AMD64 TOFU_SHA256_LINUX_ARM64)
    scripts=(.github/scripts/apt-install.sh .github/scripts/fetch.sh)
    build() { "$repo_root/test/e2e/terraformclients/build.sh" quader-e2e-terraformclients-; } ;;
  huggingface)
    dir=test/e2e/huggingfaceclients
    images=("quader-e2e-huggingfaceclients-hf:$tag" "quader-e2e-huggingfaceclients-llamacpp:$tag")
    pins=(E2E_HUGGINGFACECLIENTS_HF_IMAGE E2E_HUGGINGFACECLIENTS_HF_VERSION E2E_HUGGINGFACECLIENTS_LLAMACPP_IMAGE)
    scripts=(.github/scripts/fetch.sh)
    build() { "$repo_root/test/e2e/huggingfaceclients/build.sh" quader-e2e-huggingfaceclients-; } ;;
  ollama)
    dir=test/e2e/ollamaclients
    images=("quader-e2e-ollamaclients-ollama:$tag")
    pins=(E2E_OLLAMACLIENTS_BASE_IMAGE E2E_OLLAMACLIENTS_VERSION E2E_OLLAMACLIENTS_SHA256_LINUX_AMD64 E2E_OLLAMACLIENTS_SHA256_LINUX_ARM64)
    scripts=(.github/scripts/apt-install.sh .github/scripts/fetch.sh)
    # the server reaches Quader through the test upstream's proxy, not through a forwarder of its own
    forwarder=no
    build() { "$repo_root/test/e2e/ollamaclients/build.sh" quader-e2e-ollamaclients-; } ;;
  pypi)
    dir=test/e2e/pypiclients
    images=("quader-e2e-pypiclients-python:$tag")
    pins=(E2E_PYPICLIENTS_IMAGE E2E_PYPICLIENTS_PIP_VERSION E2E_PYPICLIENTS_UV_VERSION E2E_PYPICLIENTS_POETRY_VERSION E2E_PYPICLIENTS_TWINE_VERSION)
    scripts=(.github/scripts/fetch.sh)
    build() { "$repo_root/test/e2e/pypiclients/build.sh" quader-e2e-pypiclients-; } ;;
  maven)
    dir=test/e2e/mavenclients
    images=("quader-e2e-mavenclients-jdk21:$tag")
    pins=(E2E_MAVENCLIENTS_IMAGE MAVEN_VERSION MAVEN_SHA512 GRADLE_VERSION GRADLE_SHA256 E2E_MAVENCLIENTS_SBT_VERSION
      E2E_MAVENCLIENTS_SBT_SHA256 E2E_MAVENCLIENTS_DEPLOY_PLUGIN_VERSION E2E_MAVENCLIENTS_DEPENDENCY_PLUGIN_VERSION)
    scripts=(.github/scripts/fetch.sh)
    build() { "$repo_root/test/e2e/mavenclients/build.sh" quader-e2e-mavenclients-; } ;;
  rpm)
    dir=test/e2e/rpmclients
    images=("quader-e2e-rpmclients-almalinux10:$tag" "quader-e2e-rpmclients-fedora:$tag" "quader-e2e-rpmclients-leap16:$tag")
    pins=(E2E_RPMCLIENTS_ALMALINUX10_IMAGE E2E_RPMCLIENTS_FEDORA_IMAGE E2E_RPMCLIENTS_LEAP16_IMAGE)
    # the images are the official ones with the forwarder copied in: the build fetches nothing
    scripts=()
    build() { "$repo_root/test/e2e/rpmclients/build.sh" quader-e2e-rpmclients-; } ;;
  apk)
    dir=test/e2e/apkclients
    images=("quader-e2e-apkclients-alpine325:$tag" "quader-e2e-apkclients-alpine322:$tag" "quader-e2e-apkclients-openwrt2512:$tag")
    # OpenWrt's rootfs is one image per target: the pin of the runner's architecture, as build.sh takes it
    pins=(E2E_APKCLIENTS_ALPINE325_IMAGE E2E_APKCLIENTS_ALPINE322_IMAGE "E2E_APKCLIENTS_OPENWRT_$(printf '%s' "$arch" | tr '[:lower:]' '[:upper:]')_IMAGE")
    scripts=()
    build() { "$repo_root/test/e2e/apkclients/build.sh" quader-e2e-apkclients-; } ;;
  conda)
    dir=test/e2e/condaclients
    images=("quader-e2e-condaclients-miniforge:$tag")
    # pixi's release archive is one per architecture: both checksums are inputs, build.sh checks the runner's
    pins=(E2E_CONDACLIENTS_IMAGE E2E_CONDACLIENTS_PIXI_VERSION E2E_CONDACLIENTS_PIXI_SHA256_LINUX_AMD64 E2E_CONDACLIENTS_PIXI_SHA256_LINUX_ARM64)
    scripts=(.github/scripts/fetch.sh)
    build() { "$repo_root/test/e2e/condaclients/build.sh" quader-e2e-condaclients-; } ;;
  cargo)
    dir=test/e2e/cargoclients
    images=("quader-e2e-cargoclients-rust:$tag")
    pins=(E2E_CARGOCLIENTS_IMAGE)
    # the image is the official one with the forwarder copied in: the build fetches nothing
    scripts=()
    build() { "$repo_root/test/e2e/cargoclients/build.sh" quader-e2e-cargoclients-; } ;;
  composer)
    dir=test/e2e/composerclients
    images=("quader-e2e-composerclients-composer:$tag")
    pins=(E2E_COMPOSERCLIENTS_IMAGE)
    # the image is the official one with the forwarder copied in: the build fetches nothing
    scripts=()
    build() { "$repo_root/test/e2e/composerclients/build.sh" quader-e2e-composerclients-; } ;;
  rubygems)
    dir=test/e2e/rubygemsclients
    images=("quader-e2e-rubygemsclients-ruby:$tag")
    pins=(E2E_RUBYGEMSCLIENTS_IMAGE)
    # the image is the official one with the forwarder copied in: the build fetches nothing
    scripts=()
    build() { "$repo_root/test/e2e/rubygemsclients/build.sh" quader-e2e-rubygemsclients-; } ;;
  pub)
    dir=test/e2e/pubclients
    images=("quader-e2e-pubclients-dart:$tag")
    pins=(E2E_PUBCLIENTS_IMAGE)
    # the image is the official one with the forwarder copied in: the build fetches nothing
    scripts=()
    build() { "$repo_root/test/e2e/pubclients/build.sh" quader-e2e-pubclients-; } ;;
  conan)
    dir=test/e2e/conanclients
    images=("quader-e2e-conanclients-conan:$tag")
    # the PyPI set's Python image is the base; constraints.txt, which pins every package with its hashes, is a file of the directory
    pins=(E2E_PYPICLIENTS_IMAGE E2E_CONANCLIENTS_CONAN_VERSION)
    scripts=(.github/scripts/fetch.sh)
    build() { "$repo_root/test/e2e/conanclients/build.sh" quader-e2e-conanclients-; } ;;
  cran)
    dir=test/e2e/cranclients
    images=("quader-e2e-cranclients-r:$tag")
    # renv and remotes come as CRAN's source tarballs and pak as its binary of the base image's R, each checked against its SHA-256
    pins=(E2E_CRANCLIENTS_IMAGE E2E_CRANCLIENTS_RENV_VERSION E2E_CRANCLIENTS_RENV_SHA256 E2E_CRANCLIENTS_REMOTES_VERSION
      E2E_CRANCLIENTS_REMOTES_SHA256 E2E_CRANCLIENTS_PAK_VERSION E2E_CRANCLIENTS_PAK_SHA256_LINUX_AMD64
      E2E_CRANCLIENTS_PAK_SHA256_LINUX_ARM64)
    scripts=(.github/scripts/fetch.sh)
    build() { "$repo_root/test/e2e/cranclients/build.sh" quader-e2e-cranclients-; } ;;
  vsx)
    dir=test/e2e/vsxclients
    images=("quader-e2e-vsxclients-code-server:$tag")
    # code-server's release archive of each architecture, checked against its SHA-256, on the pinned Debian image
    pins=(E2E_VSXCLIENTS_BASE_IMAGE E2E_VSXCLIENTS_CODESERVER_VERSION E2E_VSXCLIENTS_CODESERVER_SHA256_LINUX_AMD64
      E2E_VSXCLIENTS_CODESERVER_SHA256_LINUX_ARM64)
    scripts=(.github/scripts/apt-install.sh .github/scripts/fetch.sh)
    build() { "$repo_root/test/e2e/vsxclients/build.sh" quader-e2e-vsxclients-; } ;;
  hex)
    dir=test/e2e/hexclients
    images=("quader-e2e-hexclients-mix:$tag")
    # the Hex client's archive held to its SHA-512, the rebar3 escript held to its SHA-256 and curl of its apt version, on the pinned
    # Elixir image
    pins=(E2E_HEXCLIENTS_IMAGE E2E_HEXCLIENTS_HEX_VERSION E2E_HEXCLIENTS_HEX_ELIXIR E2E_HEXCLIENTS_HEX_OTP E2E_HEXCLIENTS_HEX_SHA512 E2E_HEXCLIENTS_REBAR3_VERSION
      E2E_HEXCLIENTS_REBAR3_SHA256 E2E_HEXCLIENTS_CURL_VERSION)
    scripts=(.github/scripts/apt-install.sh .github/scripts/fetch.sh)
    build() { "$repo_root/test/e2e/hexclients/build.sh" quader-e2e-hexclients-; } ;;
  *) usage ;;
esac

output() { if [ -n "${GITHUB_OUTPUT:-}" ]; then echo "$1" >> "$GITHUB_OUTPUT"; fi; }

sha() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum | awk '{print $1}'; else shasum -a 256 | awk '{print $1}'; fi
}

# inputs prints one line per input of the key: the lines are sorted where their order is not fixed, so the same inputs give
# the same text on every runner.
inputs() {
  echo "set $set_name"
  echo "arch linux/$arch"
  echo "script $(sha < "$script")"
  local pattern
  pattern="$(IFS='|'; echo "${pins[*]}")"
  grep -E "^(${pattern})=" "$repo_root/tools/versions.env" | LC_ALL=C sort
  local f
  while IFS= read -r f; do
    echo "file $f $(sha < "$repo_root/$f")"
  done < <(cd "$repo_root" && find "$dir" -type f ! -path '*/node_modules/*' | LC_ALL=C sort)
  for f in ${scripts[@]+"${scripts[@]}"}; do
    echo "file $f $(sha < "$repo_root/$f")"
  done
  [ "$forwarder" = yes ] || return 0
  local tmp
  tmp="$(mktemp -d)"
  # The binary build.sh copies into the image, built as build.sh builds it but without the VCS stamp, which is metadata and not
  # code: its hash covers the source, the modules and the toolchain, and nothing of the checkout (no path, no commit).
  (cd "$repo_root" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -buildvcs=false -o "$tmp/fwd" ./test/e2e/clients/fwd)
  echo "forwarder $(sha < "$tmp/fwd")"
  rm -rf "$tmp"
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
    log="$(mktemp)"
    trap 'rm -f "$tar.part" "$log"' EXIT
    rm -f "$tar.failure"
    # fail REASON: the one line of a failed build, in the log and in <tar>.failure for the legs.
    fail() {
      local text="the $set_name clients images (${images[*]}) were not built: $1"
      echo "::error::client-images: $text"
      mkdir -p "$(dirname "$tar")"
      printf '%s\n' "$text" > "$tar.failure"
      exit 1
    }
    # errors: the `::error::` lines of the fetch scripts in the log, behind BuildKit's step prefix ("#9 61.03 ::error::...").
    errors() { grep -o '::error::.*' "$log" | sed 's/^::error:://' | LC_ALL=C sort -u | awk 'NR > 1 { printf "; " } { printf "%s", $0 }' || true; }
    start=$SECONDS
    for pin in "${pins[@]}"; do
      case "$pin" in *_IMAGE) ;; *) continue ;; esac
      ref="$(grep -E "^${pin}=" "$repo_root/tools/versions.env" | head -n 1 | cut -d= -f2-)"
      [ -n "$ref" ] || fail "$pin is not set in tools/versions.env"
      status=0
      "$fetch" "the pull of the base image $ref" 180 3 docker pull --quiet "$ref" >"$log" 2>&1 || status=$?
      # Shown without the workflow command: the one annotation is this script's, which names the images.
      sed 's/^::error::/error: /' "$log"
      [ "$status" -eq 0 ] || fail "$(errors)"
    done
    echo "client-images: pulled the base images of the set $set_name in $((SECONDS - start)) s"
    status=0
    build >"$log" 2>&1 || status=$?
    cat "$log"
    if [ "$status" -ne 0 ]; then
      why="$(errors)"
      fail "${why:-the build failed with exit $status and named no fetch; its output is above}"
    fi
    mkdir -p "$(dirname "$tar")"
    docker save -o "$tar.part" "${images[@]}"
    mv "$tar.part" "$tar"
    echo "client-images: built ${images[*]} and wrote $tar ($(du -h "$tar" | awk '{print $1}')) in $((SECONDS - start)) s"
    output "built=true"
    ;;
  load)
    [ "$#" -eq 3 ] || [ "$#" -eq 4 ] || usage
    tar="$3" note="${4:-}"
    start=$SECONDS
    if [ -s "$tar" ] && docker load -i "$tar" && docker image inspect "${images[@]}" >/dev/null; then
      echo "client-images: loaded ${images[*]} from $tar in $((SECONDS - start)) s; nothing built, nothing fetched"
      exit 0
    fi
    if [ -n "$note" ] && [ -s "$note" ]; then
      why="the job \"clients images\" of this run did not build them: $(cat "$note")"
    elif [ -s "$tar" ]; then
      why="the tar the cache returned does not load (a partial entry); delete the entry (gh cache delete <key>) and run the job \"clients images\" again"
    else
      why="the cache holds no entry under their key, and the job \"clients images\" of this run left no reason (skipped, cancelled, or the entry was evicted); its log says more"
    fi
    echo "::error::client-images: the $set_name clients images (${images[*]}) are not there: $why"
    exit 1
    ;;
  *) usage ;;
esac
