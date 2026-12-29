//go:build unix

package typeahead

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// login is the answers of a login at prompts as npm and Yarn print them.
var login = []Answer{{Prompt: "Username:", Text: "someone"}, {Prompt: "Password:", Text: "secret"}}

// overall is the only limit on what a test waits for, the start of its client included: how long a process takes to start and to
// print says nothing about Run, so no limit that a test asserts counts it.
const overall = 30 * time.Second

// output collects what a client prints and tells once, on came, when it first shows mark.
type output struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	mark string
	came chan time.Time // holds one moment, so Write never waits for the test
	told bool
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	n, err := o.buf.Write(p)
	if !o.told && strings.Contains(o.buf.String(), o.mark) {
		o.told = true
		o.came <- time.Now()
	}
	return n, err
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.String()
}

// ran is what Run did with a client.
type ran struct {
	out   string
	typed []Typed
	after time.Duration // from the client's printing of the mark to Run's return
	err   error
}

// run is Run of cmd in a process group of its own, so the cleanup ends what it left behind by that group's ID. It calls marked once
// the client has printed mark. It fails the test when Run has not returned within overall, so a Run that hangs fails the test
// instead of holding the binary, and when Run returned without the mark.
func run(t *testing.T, cmd *exec.Cmd, answers []Answer, mark string, marked func()) ran {
	t.Helper()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out := &output{mark: mark, came: make(chan time.Time, 1)}
	cmd.Stdout, cmd.Stderr = out, out
	type result struct {
		typed []Typed
		err   error
		at    time.Time
	}
	ended := make(chan result, 1)
	go func() {
		typed, err := Run(cmd, answers)
		ended <- result{typed, err, time.Now()}
	}()
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	})
	limit := time.After(overall)
	var came time.Time
	select {
	case came = <-out.came:
		marked()
	case r := <-ended:
		// Run returns after the last write, so a mark that was printed is already told.
		select {
		case came = <-out.came:
		default:
			t.Fatalf("Run = %v before the client printed %q; output %q", r.err, mark, out)
		}
		ended <- r
	case <-limit:
		t.Fatalf("the client has not printed %q after %s; output %q", mark, overall, out)
	}
	select {
	case r := <-ended:
		return ran{out: out.String(), typed: r.typed, after: r.at.Sub(came), err: r.err}
	case <-limit:
		t.Fatalf("Run has not returned after %s; output %q", overall, out)
		return ran{}
	}
}

// shell is a shell script as the command.
func shell(ctx context.Context, script string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", script)
}

// A client that is still working after its last answer (a login whose request is still out) ends by itself, with its status and
// everything it printed: standard input stays open until it exits and does not keep Run waiting after it. The time Run took is
// counted from the client's last line, which it prints as it ends.
func TestR_NPM_021_AClientThatOutlivesItsAnswersEndsByItself(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := run(t, shell(ctx, `printf 'Username: '; read a; printf 'Password: '; read b; sleep 1; echo "typed $a $b"`), login, "typed someone secret", func() {})
	if r.err != nil {
		t.Fatalf("Run = %v, want the client's exit 0; output %q", r.err, r.out)
	}
	if r.after > 4*time.Second {
		t.Errorf("Run returned %s after the last line of a client that ends with it", r.after)
	}
}

// A client that never ends is ended by its context, and a process it left behind holding its output keeps Run no longer than
// WaitDelay. The answer whose prompt never came was not typed, and the transcript says so without the answers' text. The context
// ends once the client has printed that it read the first answer: a context that ends after a fixed time would end a client that
// starts slowly before its first prompt. The client starts the process it leaves behind before it prints that line, and waits for
// it in the shell itself: a shell may replace itself by its last command, and then ending the client leaves nothing behind.
func TestR_NPM_021_AClientThatNeverEndsIsEndedByItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := run(t, shell(ctx, `printf 'Username: '; read a; sleep 60 & echo "typed $a"; wait`), login, "typed someone", cancel)
	if r.err == nil {
		t.Fatalf("Run = nil for a client its context ended; output %q", r.out)
	}
	if ctx.Err() == nil {
		t.Fatalf("Run returned %v before the context ended", r.err)
	}
	if limit := WaitDelay + 2*time.Second; r.after > limit {
		t.Errorf("Run took %s after its context ended, want at most %s (WaitDelay and slack)", r.after, limit)
	}
	got := Transcript(login, r.typed)
	if len(r.typed) != 1 || !strings.Contains(got, `"Password:" never seen`) || strings.Contains(got, "someone") || strings.Contains(got, "secret") {
		t.Errorf("typed %v, transcript %q: want only the user name typed, the password's prompt named as never seen and no answer text", r.typed, got)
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
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestR_NPM_021_AnAnswerIsTypedOnlyAfterItsPrompt$") //nolint:gosec // G204: the test binary itself
	cmd.Env = append(os.Environ(), readlineChild+"=1")
	// The user name and the password, each read at its own prompt.
	r := run(t, cmd, login, "read someone secret", func() {})
	if r.err != nil {
		t.Fatalf("Run = %v, want the client's exit 0; output %q", r.err, r.out)
	}
	if len(r.typed) != 2 || r.typed[0].At < readlineStart {
		t.Errorf("typed %v, want both answers, the first not before the client's first prompt after %s", r.typed, readlineStart)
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
