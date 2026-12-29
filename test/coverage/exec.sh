#!/bin/sh
# go test -exec of the tiers that measure coverage across the module (-coverpkg=./...):
#
#   exec.sh <test binary> <arguments>               the unit tier (make test)
#   exec.sh -pods <dir> <test binary> <arguments>   the integration tier (make test-integration)
#
# The unit tier: runs the test binary without the list of the other packages' coverage meta-data that go test puts into the
# binary's coverage directory (metafiles.txt, Go's internal/coverage). With the list, every binary writes every block of
# -coverpkg=./..., about 213,000 lines, whether it links the package or not: 3.5 CPU seconds a binary under the race detector, half
# of the unit tier's CPU time. Without it a binary writes the blocks of the packages it links; every package is linked by its own
# test binary and go test reports a package without tests itself, so the merged profile holds the same blocks.
#
# The integration tier (-pods): an integration binary links most of the module, about 180,000 blocks, and its list is empty (it names
# only the packages of the run without tests). Written as text, the profile cost each binary about a second at its end, and go test
# copied each into one file of 15 MB a package. With -pods the binary writes its coverage data in Go's binary form (a meta-data and a
# counter file, a few MB) into <dir>/<its process id> and no text; covermerge -pods turns these directories into the same blocks once,
# at the end (docs/developer/releasing.md#coverage). Each has a directory of its own because Go names the temporary meta-data file by
# the hash of the packages a binary covers and the clock alone (internal/coverage/cfile, emit.go): two binaries of one hash that end at
# one clock reading would share it in one directory, and one of them would end without its counters.
pods=""
if [ "${1:-}" = -pods ]; then
  pods="$2/$$" # exec keeps the process id: it is the test binary's
  mkdir -p "$pods" || exit 1
  shift 2
fi
bin="$1"
shift
n=$#
for arg in "$@"; do
  case "$arg" in
    -test.gocoverdir=*)
      if [ -n "$pods" ]; then
        arg="-test.gocoverdir=$pods"
      else
        rm -f "${arg#-test.gocoverdir=}/metafiles.txt"
      fi
      ;;
    -test.coverprofile=*)
      [ -n "$pods" ] && continue
      ;;
  esac
  set -- "$@" "$arg"
done
shift "$n"
exec "$bin" "$@"
