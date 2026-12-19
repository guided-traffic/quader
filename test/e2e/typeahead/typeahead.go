// Package typeahead types answers into a command's standard input, as a person at a prompt would, and ends with the command: the
// npm logins of the e2e matrix run under a pseudo-terminal in a client pod (npmClient.execPTY, docs/developer/e2e.md). It has no
// build tag so that its end is unit-tested without a cluster.
package typeahead

import (
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// WaitDelay bounds how long Run waits, after the command exited or its context ended, for a process the command left behind to
// release its output (cmd.WaitDelay); kubectl leaves none, a shell's child can.
const WaitDelay = 2 * time.Second

// Answer is what a person types at one prompt: Text and a newline, once the command has printed Prompt.
type Answer struct {
	Prompt string // the text of the prompt, as the command prints it ("Username:"); escape sequences are ignored
	Text   string
}

// Typed is an answer Run typed: the prompt it answered and when, counted from the start of the command. It holds no answer text,
// so a transcript of it never shows a password.
type Typed struct {
	Prompt string
	At     time.Duration
}

// Transcript describes what Run typed for a failure message: each prompt with the moment it was answered, or that it was never
// seen. It names no answer text.
func Transcript(answers []Answer, typed []Typed) string {
	parts := make([]string, 0, len(answers))
	for i, a := range answers {
		if i < len(typed) {
			parts = append(parts, fmt.Sprintf("%q answered after %s", a.Prompt, typed[i].At.Round(100*time.Millisecond)))
		} else {
			parts = append(parts, fmt.Sprintf("%q never seen", a.Prompt))
		}
	}
	return "typeahead: " + strings.Join(parts, ", ")
}

// Run starts cmd and types each answer into its standard input once the command's output, since the previous answer, shows the
// answer's prompt. An answer typed before its prompt is lost: npm reads each prompt through Node's readline, which reads
// everything typed so far with the first prompt, takes one line and drops the rest, so an npm that took longer to start than the
// old fixed pauses waited at "Password: " until its context ended (e2e (npm) of run 50418944804, a login during the Valkey
// flushes). An answer whose prompt never comes is never typed.
//
// Standard input stays open while the command runs (closed after the last answer, it made script end the client while its
// request was still out, the e2e (npm) leg of 2026-12-13) and is closed when the command has exited; the command's context ends
// it. cmd has no Stdin of its own; its Stdout and Stderr are the caller's, which Run watches for the prompts. Standard input is an
// operating-system pipe written by Run, not a reader that exec copies from: exec waits for its copy of a reader to end, and a
// reader that is never closed kept Wait from returning after the client had exited (e2e (npm) of run 49354245641 sat 53
// minutes in a login).
func Run(cmd *exec.Cmd, answers []Answer) ([]Typed, error) {
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = WaitDelay
	}
	w := &watcher{seen: make(chan struct{}, 1)}
	same := cmd.Stdout == cmd.Stderr
	cmd.Stdout = tee{dst: cmd.Stdout, w: w}
	if same {
		cmd.Stderr = cmd.Stdout
	} else {
		cmd.Stderr = tee{dst: cmd.Stderr, w: w}
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	var mu sync.Mutex
	var typed []Typed
	go func() {
		for _, a := range answers {
			if !w.await(a.Prompt, done) {
				return
			}
			if _, err := io.WriteString(stdin, a.Text+"\n"); err != nil {
				return
			}
			mu.Lock()
			typed = append(typed, Typed{Prompt: a.Prompt, At: time.Since(start)})
			mu.Unlock()
		}
	}()
	err = cmd.Wait() // closes stdin once the command has exited
	close(done)
	mu.Lock()
	defer mu.Unlock()
	return append([]Typed(nil), typed...), err
}

// escape matches the terminal's escape sequences and carriage returns, which a client draws between the words of its prompt.
var escape = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]|\r`)

// maxTail bounds the output the watcher keeps: a prompt is the last thing a client prints before it waits.
const maxTail = 4 << 10

// watcher keeps the command's output since the last answer and tells await when more has come.
type watcher struct {
	mu   sync.Mutex
	tail []byte
	seen chan struct{}
}

func (w *watcher) write(p []byte) {
	w.mu.Lock()
	w.tail = append(w.tail, p...)
	if len(w.tail) > maxTail {
		w.tail = append([]byte(nil), w.tail[len(w.tail)-maxTail:]...)
	}
	w.mu.Unlock()
	select {
	case w.seen <- struct{}{}:
	default:
	}
}

// await waits until the output since the last answer shows prompt, and forgets that output, so the next prompt is looked for in
// what comes after this answer. It returns false when done closes first.
func (w *watcher) await(prompt string, done <-chan struct{}) bool {
	for {
		w.mu.Lock()
		found := strings.Contains(escape.ReplaceAllString(string(w.tail), ""), prompt)
		if found {
			w.tail = w.tail[:0]
		}
		w.mu.Unlock()
		if found {
			return true
		}
		select {
		case <-done:
			return false
		case <-w.seen:
		}
	}
}

// tee passes the command's output to the caller's writer and to the watcher.
type tee struct {
	dst io.Writer
	w   *watcher
}

func (t tee) Write(p []byte) (int, error) {
	t.w.write(p)
	if t.dst == nil {
		return len(p), nil
	}
	return t.dst.Write(p)
}
