//go:build integration

// Package tls proves the TLS material of R-ARCH-035 against the integration
// stack and the real binary: quader's listeners serve TLS and rotate their
// certificate under load without a restart (E0.15 at process level), and the
// PostgreSQL, Valkey and object-store clients read their CA bundles again
// without a restart (R-HA-015, R-HA-056, R-ARCH-022). Every dependency of the
// stack is TLS-only; testenv.Main refuses an environment that names a
// plaintext endpoint.
package tls

import (
	"fmt"
	"os"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// binary is the quader executable of the tree under test, built once for the run (testenv.QuaderBinary).
var binary string

func TestMain(m *testing.M) {
	var err error
	if binary, err = testenv.BuildQuader(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(testenv.Main(m))
}
