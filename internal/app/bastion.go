package app

import (
	"context"
	"io"

	"github.com/guided-traffic/quader/internal/bastion/server"
	"github.com/guided-traffic/quader/internal/config"
)

// BastionOptions configure a replica of the role bastion.
type BastionOptions struct {
	// Loaded is the Bastion's configuration (config.LoadBastion).
	Loaded *config.BastionLoaded
	// Environ is the process environment; nil means os.Environ.
	Environ []string
	// LogWriter receives the JSON log; nil means os.Stdout.
	LogWriter io.Writer
}

// RunBastion runs one replica of the role bastion until ctx ends (R-BAS-001). The role has a composition root
// of its own (internal/bastion/server): it builds none of the areas of the other roles, so it does not go
// through New, SubsystemsFor or the wiring steps. The Bastion's own binary, cmd/quader-bastion, calls the server
// without this package; `quader serve --role bastion` comes here only while the chart quader-bastion runs the
// product image, and this file goes when the Bastion's image ships (W99-B). It is the one edge from the product's
// binary into the Bastion's server that the archtest's reverse rule admits (CheckProductHoldsNoBastion).
func RunBastion(ctx context.Context, o BastionOptions) error {
	return server.Run(ctx, server.Options{Loaded: o.Loaded, Environ: o.Environ, LogWriter: o.LogWriter})
}
