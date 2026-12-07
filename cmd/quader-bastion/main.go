// Command quader-bastion is the Bastion's own binary (R-BAS-001, Q-BAS-22): one replica of the read-only, internet-facing cache in
// front of a main installation, started from the Bastion's configuration tree (config.LoadBastion) and served by
// internal/bastion/server until SIGTERM or SIGINT. It takes three flags and no subcommand: it only serves. It is not the product's
// binary and links none of the main installation's subsystems; internal/archtest walks its dependency closure from this package
// (CheckBastionBinary, CheckBastionModules), and the product's binary links no package of the Bastion's but the wire contract
// (CheckProductHoldsNoBastion). The image guidedtraffic/quader-bastion (the Containerfile's target bastion) holds this binary and
// nothing else, and the chart deploy/helm/quader-bastion runs it with no arguments.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/guided-traffic/quader/internal/bastion/server"
	"github.com/guided-traffic/quader/internal/buildinfo"
	"github.com/guided-traffic/quader/internal/config"
)

// streams are the process's standard streams and environment, injected so the tests run the command in-process.
type streams struct {
	stdout, stderr io.Writer
	environ        []string
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	go func() {
		<-ctx.Done()
		stop() // restore default handling: a second signal terminates the process
	}()
	os.Exit(run(ctx, os.Args[1:], streams{stdout: os.Stdout, stderr: os.Stderr, environ: os.Environ()}))
}

// run parses the flags, loads the Bastion's configuration and serves until ctx ends. It returns the exit status: 0 after a
// clean stop, --version or --help, 2 for a usage error, 1 for a configuration or a startup error.
func run(ctx context.Context, args []string, s streams) int {
	fs := flag.NewFlagSet("quader-bastion", flag.ContinueOnError)
	fs.SetOutput(s.stderr)
	file := fs.String("config", "", "configuration file (default "+config.DefaultFile+", or QUADER_CONFIG_FILE)")
	fs.String("log-level", "", "log level; overrides log.level")
	version := fs.Bool("version", false, "print version, commit and build date, and exit")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(s.stderr, "quader-bastion: unexpected argument %q: the command takes --config, --log-level and --version only\n", fs.Arg(0))
		return 2
	}
	if *version {
		i := buildinfo.Get()
		fmt.Fprintf(s.stdout, "quader-bastion %s (commit %s, built %s, %s)\n", i.Version, i.Commit, i.Date, i.GoVersion)
		return 0
	}
	flags, names := map[string]string{}, map[string]string{}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "log-level" {
			flags["log.level"], names["log.level"] = f.Value.String(), "--log-level"
		}
	})
	loaded, err := config.LoadBastion(config.Options{
		File: *file, Environ: s.environ, Flags: flags, FlagNames: names, Command: config.CommandServe,
	})
	if err == nil {
		err = server.Run(ctx, server.Options{Loaded: loaded, Environ: s.environ, LogWriter: s.stdout})
	}
	if err != nil {
		fmt.Fprintf(s.stderr, "quader-bastion: %v\n", err)
		return 1
	}
	return 0
}
