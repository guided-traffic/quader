//go:build linux

package imagescan

import (
	"errors"

	"golang.org/x/sys/unix"
)

// limitFileSize sets RLIMIT_FSIZE of the started analyser to n bytes, so that a write beyond it fails (R-VULN-036). It
// applies a moment after the start, which the watch of the working directory covers. A process that has already ended needs none.
func limitFileSize(pid int, n int64) error {
	if n <= 0 {
		return nil
	}
	err := unix.Prlimit(pid, unix.RLIMIT_FSIZE, &unix.Rlimit{Cur: uint64(n), Max: uint64(n)}, nil)
	if errors.Is(err, unix.ESRCH) {
		return nil
	}
	return err
}
