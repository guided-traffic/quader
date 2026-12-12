#!/bin/sh
# quader-clean <command> [argument...]: runs a command of a test in a clean home, so that no state of an earlier case reaches it: the
# clients' caches (~/.cache/pip, ~/.cache/uv, ~/.cache/pypoetry), their configuration (~/.config/pip, ~/.config/pypoetry, ~/.pypirc) and a
# credential (~/.netrc, Poetry's auth.toml). HOME and the working directory are one new directory that is removed when the command ends; the
# exit status is the command's.
set -u
home="$(mktemp -d)"
trap 'rm -rf "$home"' EXIT INT TERM
cd "$home" || exit 125
HOME="$home" "$@"
