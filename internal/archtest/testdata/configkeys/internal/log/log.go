// Package log reads the section both trees have; both binaries link it.
package log

import "example.test/fix/internal/config"

// Level reads one key of the section.
func Level(l config.Log) string { return l.Level }
