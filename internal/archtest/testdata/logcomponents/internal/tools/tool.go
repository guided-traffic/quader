// Package tools is a repository tool outside the binary: not checked.
package tools

import "log/slog"

// Log logs under a name nobody registered.
func Log(l *slog.Logger) { l.With("component", "tooling").Info("x") }
