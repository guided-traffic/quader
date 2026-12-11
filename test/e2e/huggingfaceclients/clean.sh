#!/bin/sh
# quader-clean <command> [argument...]: runs a command of a test in a clean home, so that no state of an earlier scenario (the cache of
# ~/.cache/huggingface, which hf and llama.cpp share, a stored token of ~/.cache/huggingface/token) reaches it. HOME and the working
# directory are one new directory that is removed when the command ends; what the command exports stays inside it. The exit status is the
# command's. A case that needs the cache of an earlier command (a second download from the client's cache) keeps a home of its own instead.
set -u
home="$(mktemp -d)"
trap 'rm -rf "$home"' EXIT INT TERM
cd "$home" || exit 125
HOME="$home" "$@"
