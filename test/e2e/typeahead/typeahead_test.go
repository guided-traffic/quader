//go:build unix

package typeahead

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// run is Run of a shell script in a process group of its own, so the cleanup ends what the script left behind by that group's
// ID. It fails the test when Run has not returned within bound: a Run that hangs fails the test instead of holding the binary.
func run(t *testing.T, ctx context.Context, script string, answers []string, bound time.Duration) (string, time.Duration, error) {
	t.Helper()
	cmd := exec.CommandContext(ctx, "sh", "-c", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	start := time.Now()
	ended := make(chan error, 1)
	go func() { ended <- Run(cmd, answers, 20*time.Millisecond, 20*time.Millisecond) }()
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	})
	select {
	case err := <-ended:
		return out.String(), time.Since(start), err
	case <-time.After(bound):
		t.Fatalf("Run has not returned after %s", bound)
		return "", 0, nil
	}
}

// A client that is still working after its last answer (a login whose request is still out) ends by itself, with its status and
// everything it printed: standard input stays open until it exits and does not keep Run waiting after it.
func TestR_NPM_021_AClientThatOutlivesItsAnswersEndsByItself(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, took, err := run(t, ctx, `read a; read b; sleep 1; echo "typed $a $b"`, []string{"someone", "secret"}, 10*time.Second)
	if err != nil {
		t.Fatalf("Run = %v, want the client's exit 0; output %q", err, out)
	}
	if !strings.Contains(out, "typed someone secret") {
		t.Errorf("output %q, want both answers read", out)
	}
	if took > 5*time.Second {
		t.Errorf("Run took %s for a client that ends after about 1 s", took)
	}
}

// A client that never ends is ended by its context, and a process it left behind holding its output keeps Run no longer than
// WaitDelay.
func TestR_NPM_021_AClientThatNeverEndsIsEndedByItsContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	out, took, err := run(t, ctx, `read a; echo "typed $a"; sleep 60`, []string{"someone", "secret", "someone@example.com"}, 10*time.Second)
	if err == nil {
		t.Fatalf("Run = nil for a client its context ended; output %q", out)
	}
	if ctx.Err() == nil {
		t.Fatalf("Run returned %v before the context ended", err)
	}
	if !strings.Contains(out, "typed someone") {
		t.Errorf("output %q, want the first answer read", out)
	}
	if limit := 300*time.Millisecond + WaitDelay + 2*time.Second; took > limit {
		t.Errorf("Run took %s, want at most %s (the context, WaitDelay and slack)", took, limit)
	}
}
