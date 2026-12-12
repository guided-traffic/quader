//go:build !race

package main

// raceFlags are the flags of the go test the fixture runs: none without the race detector (race_test.go).
var raceFlags []string
