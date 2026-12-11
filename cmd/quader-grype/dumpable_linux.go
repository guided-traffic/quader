//go:build linux

package main

import "golang.org/x/sys/unix"

// notDumpable makes the detector not dumpable, as the scanner makes itself (Q-VULN-203): it outlives the analyses, which run as the same
// user, so an analysis an image took over must not attach to it and change the detections of the images after it (ADR-371).
func notDumpable() error { return unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0) }
