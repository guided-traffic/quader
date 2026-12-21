#!/bin/sh
# Builds the package files of tinydep with R's own tools, once, in the pinned image and without a network; the Go test reads the files
# and runs no R. Run it from the repository's root, never in CI:
#
#   docker run --rm --network none -v "$PWD/internal/formats/cran/pkgfile/testdata:/t" -w /t \
#     r-base:4.6.2@sha256:f5160a355151f6970a71a8c21a86fce16ad01330b95e64a7b1e60b5c0f44560f sh make.sh
#
# It writes into real/:
#   tinydep_1.0.0.tar.gz                               R CMD build --md5 --sha256: a source package with MD5 and SHA256
#   tinydep_1.0.0_R_<R_PLATFORM>.tar.gz                R CMD INSTALL --build: a binary of the image's own type, with SHA256
#   tinydep_1.0.0_R_linux-trixie-arm64.tar.xz          R CMD INSTALL --build with R_PLATFORM_PKGTYPE=linux.binary.trixie-arm64:
#                                                      R 4.6's custom binary type, xz-compressed
# tinyhello is installed first because tinydep imports it.
set -eu
out=/t/real
work=$(mktemp -d)
lib=$(mktemp -d)
mkdir -p "$out"
cp -R /t/src/tinydep /t/src/tinyhello "$work"
cd "$work"
R CMD build --no-manual --md5 --sha256 tinyhello
R CMD INSTALL --library="$lib" tinyhello_1.0.0.tar.gz
R CMD build --no-manual --md5 --sha256 tinydep
cp tinydep_1.0.0.tar.gz "$out/"
R_LIBS="$lib" R CMD INSTALL --library="$lib" --build tinydep_1.0.0.tar.gz
R_LIBS="$lib" R_PLATFORM_PKGTYPE=linux.binary.trixie-arm64 R CMD INSTALL --library="$lib" --build tinydep_1.0.0.tar.gz
cp tinydep_1.0.0_R_*.tar.* "$out/"
ls -l "$out"
R --version | head -1
