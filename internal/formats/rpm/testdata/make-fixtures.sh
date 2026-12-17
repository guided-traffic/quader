#!/bin/sh
# Builds the reader's real-tool fixtures (R-RPM-003, R-RPM-005): one package and its source package by rpmbuild, the metadata
# createrepo_c writes for them, and what rpm -qp prints of them, in Fedora 45's image pinned below (rpm 6.1.0, createrepo_c 1.2.6 on
# 2026-12-17; dnf installs the newest rpm-build and createrepo_c of the image's release). Run it from anywhere; it writes next to
# itself. The content is the repository's own.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
image=fedora@sha256:a7d72ba2745b100a3351087472e5ee7b2450af7cf331e7673007e3817612839c
docker run --rm -v "$here:/out" "$image" sh -eu /out/build-in-image.sh
