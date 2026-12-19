//go:build unix

package typeahead

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// login is the answers of a login at prompts as npm and Yarn print them.
var login = []Answer{{Prompt: "Username:", Text: "someone"}, {Prompt: "Password:", Text: "secret"}}

// run is Run of cmd in a process group of its own, so the cleanup ends what it left behind by that group's ID. It fails the test
// when Run has not returned within bound: a Run that hangs fails the test instead of holding the binary.
func run(t *testing.T, cmd *exec.Cmd, answers []Answer, bound time.Duration) (string, []Typed, time.Duration, error) {
	t.Helper()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	start := time.Now()
	type result struct {
		typed []Typed
		err   error
	}
	ended := make(chan result, 1)
	go func() {
		typed, err := Run(cmd, answers)
		ended <- result{typed, err}
	}()
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	})
	select {
	case r := <-ended:
		return out.String(), r.typed, time.Since(start), r.err
	case <-time.After(bound):
		t.Fatalf("Run has not returned after %s", bound)
		return "", nil, 0, nil
	}
}

// shell is a shell script as the command.
func shell(ctx context.Context, script string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", script)
}

// A client that is still working after its last answer (a login whose request is still out) ends by itself, with its status and
// everything it printed: standard input stays open until it exits and does not keep Run waiting after it.
func TestR_NPM_021_AClientThatOutlivesItsAnswersEndsByItself(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, _, took, err := run(t, shell(ctx, `printf 'Username: '; read a; printf 'Password: '; read b; sleep 1; echo "typed $a $b"`), login, 10*time.Second)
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
// WaitDelay. The answer whose prompt never came was not typed, and the transcript says so without the answers' text.
func TestR_NPM_021_AClientThatNeverEndsIsEndedByItsContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	out, typed, took, err := run(t, shell(ctx, `printf 'Username: '; read a; echo "typed $a"; sleep 60`), login, 10*time.Second)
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
	got := Transcript(login, typed)
	if len(typed) != 1 || !strings.Contains(got, `"Password:" never seen`) || strings.Contains(got, "someone") || strings.Contains(got, "secret") {
		t.Errorf("typed %v, transcript %q: want only the user name typed, the password's prompt named as never seen and no answer text", typed, got)
	}
}

// A client that starts slowly gets each answer only after it printed that answer's prompt, also when its first prompt comes long
// after the moment a fixed pause would have typed every answer. The client is the test binary itself (readlineClient), which reads
// as Node's readline does for npm's prompts: one read of whatever is there, one line of it kept, the rest dropped.
// Answers typed ahead of the first prompt left the password in the dropped rest, and npm waited at "Password: " (e2e (npm) of run
// 50418944804). Data: two answers of a few bytes; one process of the test binary, about 0.5 s.
func TestR_NPM_021_AnAnswerIsTypedOnlyAfterItsPrompt(t *testing.T) {
	if os.Getenv(readlineChild) == "1" {
		readlineClient()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestR_NPM_021_AnAnswerIsTypedOnlyAfterItsPrompt$") //nolint:gosec // G204: the test binary itself
	cmd.Env = append(os.Environ(), readlineChild+"=1")
	out, typed, _, err := run(t, cmd, login, 20*time.Second)
	if err != nil {
		t.Fatalf("Run = %v, want the client's exit 0; output %q", err, out)
	}
	if !strings.Contains(out, "read someone secret") {
		t.Errorf("output %q, want the user name and the password each read at its own prompt", out)
	}
	if len(typed) != 2 || typed[0].At < readlineStart {
		t.Errorf("typed %v, want both answers, the first not before the client's first prompt after %s", typed, readlineStart)
	}
}

// readlineChild tells the test binary to be the client of TestR_NPM_021_AnAnswerIsTypedOnlyAfterItsPrompt.
const readlineChild = "TYPEAHEAD_READLINE_CLIENT"

// readlineStart is how long the readline client takes before its first prompt: longer than a fixed pause would wait.
const readlineStart = 500 * time.Millisecond

// readlineClient starts slowly, then asks for a user name and a password as a readline prompt reads them, and prints both.
func readlineClient() {
	time.Sleep(readlineStart)
	prompt := func(p string) string {
		fmt.Print(p)
		buf := make([]byte, 4096)
		n, _ := os.Stdin.Read(buf)
		line, _, _ := strings.Cut(string(buf[:n]), "\n")
		return line
	}
	user := prompt("Username: ")
	pass := prompt("Password: ")
	fmt.Printf("read %s %s\n", user, pass)
}
