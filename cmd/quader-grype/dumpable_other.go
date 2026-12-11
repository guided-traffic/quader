//go:build !linux

package main

// notDumpable has nothing to do outside Linux, where the scanner does not run.
func notDumpable() error { return nil }
