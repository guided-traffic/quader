// Package spool writes files under generated names; the test allows it, and reads alone are no writes.
package spool

import "os"

// New creates a spool file.
func New(dir string) (*os.File, error) { return os.CreateTemp(dir, "spool-*") }

// Read reads a file: no write.
func Read(name string) ([]byte, error) { return os.ReadFile(name) }
