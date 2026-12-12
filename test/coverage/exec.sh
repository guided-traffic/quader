#!/bin/sh
# go test -exec of the unit tier (make test), which measures coverage across the module: runs the test binary
# without the list of the other packages' coverage meta-data that go test puts into the binary's coverage directory
# (metafiles.txt, Go's internal/coverage). With the list, every binary writes every block of -coverpkg=./..., about 213,000
# lines, whether it links the package or not: 3.5 CPU seconds a binary under the race detector, half of the unit tier's CPU
# time. Without it a binary writes the blocks of the packages it links; every package is linked by its own test binary and
# go test reports a package without tests itself, so the merged profile holds the same blocks
# (docs/developer/build-and-test.md#the-unit-runs-time).
for arg in "$@"; do
  case "$arg" in
    -test.gocoverdir=*) rm -f "${arg#-test.gocoverdir=}/metafiles.txt" ;;
  esac
done
exec "$@"
