//go:build integration

// Package overload runs the quader binary against the integration stack with a
// small memory budget and drives more concurrent downloads than fit: the replica
// sheds the excess with 503 and stays alive (R-ARCH-005, R-HA-036). It runs the
// binary rather than the in-process replica because the memory limit and the
// heap it bounds belong to one process.
package overload

import (
	"fmt"
	"os"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// binary is the quader executable of the tree under test, built once for the run (testenv.QuaderBinary).
var binary string

func TestMain(m *testing.M) {
	if err := testenv.CheckTLS(); err != nil {
		fmt.Fprintf(os.Stderr, "integration environment: %v\n", err)
		os.Exit(1)
	}
	var err error
	if binary, err = testenv.BuildQuader(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}
