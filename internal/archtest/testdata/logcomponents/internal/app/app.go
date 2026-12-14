// Package app logs under registered and unregistered component names.
package app

import "log/slog"

const unit = "consted"

// Log logs under five names: two registered, two constant ones that are not, and one computed at run time.
func Log(l *slog.Logger, computed string) {
	l.With("component", "known").Info("a")
	l.With("component", "typo").Info("b")
	l.With("component", unit).Info("c")
	l.LogAttrs(nil, slog.LevelInfo, "d", slog.String("component", "known"))
	l.With("component", computed).Info("e")
	l.With("kind", "typo").Info("f")
}
