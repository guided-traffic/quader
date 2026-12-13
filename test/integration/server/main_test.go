//go:build integration

// Package server runs the real quader binary against the integration stack:
// PostgreSQL, Valkey with Sentinel over TLS and an ACL user, SeaweedFS. It
// proves the replica lifecycle end to end: migrate, start the roles, probes,
// identification headers, the request log, the connection names and the
// drain-safe shutdown under load.
package server

import (
	"fmt"
	"os"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// binary is the quader executable of the tree under test, built once for the run (testenv.QuaderBinary).
var binary string

func TestMain(m *testing.M) {
	// The stack is TLS-only (INV-20): fail before building anything when the environment is not.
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
