//go:build race

package main

// raceFlags are the flags of the go test the fixture runs: the race detector when this test binary has it, so that the fixture's
// standard library comes from the build cache of the run.
var raceFlags = []string{"-race"}
