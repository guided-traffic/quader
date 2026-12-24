#!/usr/bin/env bash
# Writes the two tarballs of this folder (R-NPM-007, real_test.go) with the tools that write such packages: pair.tgz, which holds the file
# of "main" under two spellings, by pnpm 7.33.7, and git-archive.tgz, which starts with a PAX global header, by git 2.54.0. Run on
# 2026-12-24.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/dist"
printf '{"name":"@acme/ui","version":"1.2.0","main":"./dist/index.js","files":["dist"]}\n' >"$work/package.json"
printf 'module.exports = 1\n' >"$work/dist/index.js"
printf '# Acme UI\n' >"$work/README.md"
cd "$work"

npx -y pnpm@7.33.7 pack --pack-destination "$work"
mv acme-ui-1.2.0.tgz "$here/pair.tgz"

git init -q .
git add package.json README.md dist
GIT_AUTHOR_DATE=2026-01-01T00:00:00Z GIT_COMMITTER_DATE=2026-01-01T00:00:00Z \
  git -c user.name=fixture -c user.email=fixture@example.test -c commit.gpgsign=false commit -qm fixture
git archive --format=tar --prefix=package/ HEAD | gzip -9n >"$here/git-archive.tgz"
