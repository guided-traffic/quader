// Package typeahead types answers into a command's standard input, as a person at a prompt would, and ends with the command: the
// npm logins of the e2e matrix run under a pseudo-terminal in a client pod (npmClient.execPTY, docs/developer/e2e.md). It has no
// build tag so that its end is unit-tested without a cluster.
package typeahead

import (
	"io"
	"os/exec"
	"time"
)

// WaitDelay bounds how long Run waits, after the command exited or its context ended, for a process the command left behind to
// release its output (cmd.WaitDelay); kubectl leaves none, a shell's child can.
const WaitDelay = 2 * time.Second

// Run starts cmd and types each answer and a newline into its standard input: the first after first, each further one after gap,
// so the prompt that reads it is already there. Standard input stays open while the command runs (closed after the last answer,
// it made script end the client while its request was still out, the e2e (npm) leg of 2026-12-13) and is closed when the
// command has exited; the command's context ends it. cmd has no Stdin of its own; its Stdout and Stderr are the caller's.
//
// Standard input is an operating-system pipe written by Run, not a reader that exec copies from: exec waits for its copy of a
// reader to end, and a reader that is never closed (an io.Pipe that is closed only after Run) kept Wait from returning after the
// client had exited and after its context had killed it, with or without cmd.WaitDelay (e2e (npm) of run 49354245641 sat
// 53 minutes in a login).
func Run(cmd *exec.Cmd, answers []string, first, gap time.Duration) error {
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = WaitDelay
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		pause := time.NewTimer(first)
		defer pause.Stop()
		for _, a := range answers {
			select {
			case <-done:
				return
			case <-pause.C:
			}
			if _, err := io.WriteString(stdin, a+"\n"); err != nil {
				return
			}
			pause.Reset(gap)
		}
	}()
	err = cmd.Wait() // closes stdin once the command has exited
	close(done)
	return err
}
