package testenv

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

var (
	quaderOnce sync.Once
	quaderPath string
	quaderErr  error
)

// QuaderBinaryPath is where [QuaderBinary] builds cmd/quader, relative to the root of the checkout: make test-integration builds the
// same file beside the test binaries, with the same flags, before the run.
const QuaderBinaryPath = ".out/integration-bin/quader"

// QuaderBinary is the path of cmd/quader of the tree under test, built with CGO_ENABLED=0 as the release builds it, for a test that runs
// the binary (an admin command, a backup, a server process). It is built once per test process into [QuaderBinaryPath] of the checkout.
// make test-integration builds that file before the run, so the build here finds it up to date and costs about a second, where every
// area that built a binary of its own paid a compile of the module or a link of its own (Q-ARCH-1219).
func QuaderBinary(tb testing.TB) string {
	tb.Helper()
	bin, err := BuildQuader()
	if err != nil {
		tb.Fatal(err)
	}
	return bin
}

// BuildQuader is [QuaderBinary] for a TestMain, which has no test to fail.
func BuildQuader() (string, error) {
	quaderOnce.Do(func() {
		_, self, _, _ := runtime.Caller(0)
		root := filepath.Join(filepath.Dir(self), "..", "..", "..")
		quaderPath = filepath.Join(root, filepath.FromSlash(QuaderBinaryPath))
		// A bound for a build that hangs; a cold one of the module takes a minute or two on a loaded runner.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "go", "build", "-o", quaderPath, "./cmd/quader") //nolint:gosec // G204: the go command, into a fixed path of this checkout
		cmd.Dir = root
		cmd.Env = ChildEnv("CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			quaderErr = fmt.Errorf("go build ./cmd/quader: %w\n%s", err, out)
		}
	})
	return quaderPath, quaderErr
}
