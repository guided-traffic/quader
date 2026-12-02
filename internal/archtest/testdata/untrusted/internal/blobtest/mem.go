// Package blobtest is a test double: it writes files and compares tokens freely.
package blobtest

import "os"

// Dump writes a file.
func Dump(name string) error { return os.WriteFile(name, nil, 0o600) }

// Same compares two continuation tokens.
func Same(token, other string) bool { return token == other }
