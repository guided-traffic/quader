// Package app is the code of cmd/quader alone.
package app

import (
	"example.test/fix/internal/config"
	"example.test/fix/internal/log"
)

// Run reads the main tree. The section log is handed on whole, and a key that is only set is not read.
func Run(c *config.Config) string {
	c.Written = "set"
	out := c.Read + c.Value() + log.Level(c.Log)
	if c.Log.Override > 0 {
		out += "override"
	}
	for _, e := range c.List {
		out += e.Name
	}
	return out
}
