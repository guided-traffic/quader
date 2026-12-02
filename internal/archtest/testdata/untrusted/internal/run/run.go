// Package run starts processes: both are violations.
package run

import (
	"os"
	"os/exec"
)

// Tool runs a tool through os/exec.
func Tool() error { return exec.Command("true").Run() }

// Start starts a process without os/exec.
func Start() error {
	p, err := os.StartProcess("/bin/true", nil, &os.ProcAttr{})
	if err != nil {
		return err
	}
	_, err = p.Wait()
	return err
}
