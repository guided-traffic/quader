//go:build integration

package valkey

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestMain fails the whole package, before any test runs, when the environment names a
// plaintext or unverified endpoint (INV-20): the integration stack is TLS-only. After the
// tests it checks that the stack's Valkey is in its initial layout and returns it there if
// not (testenv.RestoreValkeyLayout): every test that fails over does so itself when it
// ends (testenv.KeepValkeyLayout), so this finds the layout whole unless a cleanup failed.
func TestMain(m *testing.M) {
	if err := testenv.CheckTLS(); err != nil {
		fmt.Fprintf(os.Stderr, "integration environment: %v\n", err)
		os.Exit(1)
	}
	code := m.Run()
	// a guard: the restore's waits have bounds of their own, read from the Sentinels' settings
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := testenv.RestoreValkeyLayout(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "the stack's Valkey could not be returned to its initial layout: %v\n", err)
		code = max(code, 1)
	}
	cancel()
	os.Exit(code)
}
