// Package bastion is the code of cmd/quader-bastion alone.
package bastion

import (
	"example.test/fix/internal/config"
	"example.test/fix/internal/log"
)

// Run reads the Bastion's tree through the form of the main one.
func Run(c *config.BastionConfig) string {
	return log.Level(c.Log) + use(c.Mapped.Mapped()) + use(config.Mapped(c.Same))
}

func use(m config.Mapped) string { return m.Used }
