#!/bin/sh
# Ends as a Go test binary with coverage does (internal/coverage/cfile, emit.go), the clock standing at 1: opens the temporary
# meta-data file, named by hash and clock, writes it, renames it, and writes its counters only when the rename succeeded. The data are
# those a real binary left in $DATA. Between the opening and the writing it prints its directory and waits for a line.
for arg in "$@"; do
  case "$arg" in
    -test.gocoverdir=*) dir="${arg#-test.gocoverdir=}" ;;
  esac
done
meta="$(basename "$DATA"/covmeta.*)"
exec 3>"$dir/tmp.${meta}1" || exit 2
echo "$dir"
read -r _
cat "$DATA/$meta" >&3
exec 3>&-
mv "$dir/tmp.${meta}1" "$dir/$meta" || exit 2
cp "$DATA"/covcounters.* "$dir/"
