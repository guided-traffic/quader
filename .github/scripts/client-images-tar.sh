# shellcheck shell=bash
# What client-images.sh does to every set's images alike: the call of their build and the tar that carries them. This file is an input
# of every set's cache key, so a changed line here rebuilds every set (about 4.9 GB of cache entries on 2026-12-22, Q-ARCH-1528). What
# touches neither the images nor the tar (the key, the messages, the pulls) is in client-images.sh, which is no input.

# images_build DIR: the build.sh of the set, which names its images as deploy/dev/e2e.sh loads them (the tag of deploy/dev/dev-tag.sh).
images_build() { "$1/build.sh"; }

# images_write TAR IMAGE...: the tar under a temporary name, renamed at the end, so a failed save leaves no tar behind.
images_write() {
  local tar="$1"
  shift
  docker save -o "$tar.part" "$@" && mv "$tar.part" "$tar"
}

# images_load TAR IMAGE...: loads the tar and says whether every image is there.
images_load() {
  local tar="$1"
  shift
  docker load -i "$tar" && docker image inspect "$@" >/dev/null
}
