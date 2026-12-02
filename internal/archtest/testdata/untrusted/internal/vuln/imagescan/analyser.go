// Package imagescan runs the analyser: the one process starter, and a writer of files the test allows.
package imagescan

import (
	"os"
	"os/exec"
	"path/filepath"
)

// Run runs the analyser.
func Run(dir string) error {
	if err := os.WriteFile(filepath.Join(dir, "layout"), nil, 0o600); err != nil {
		return err
	}
	return exec.Command("analyser", dir).Run()
}
