package pypi

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
)

// TestR_ARCH_028_TheRequiresPythonOfAFileIsCleaned: Requires-Python, read as raw bytes out of the core metadata, reaches its text column
// without U+0000 and as valid UTF-8. Unit, bytes, microseconds.
func TestR_ARCH_028_TheRequiresPythonOfAFileIsCleaned(t *testing.T) {
	if got, want := fileRow(rows.File{RequiresPython: ">=3.8\x00\xe9"}).RequiresPython, ">=3.8\uFFFD\uFFFD"; got != want {
		t.Errorf("requires_python %q, want %q", got, want)
	}
}
