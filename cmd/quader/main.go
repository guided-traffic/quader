// Command quader is the one binary: the replica roles, the migration runner and
// the administration commands (R-ARCH-001). This file only dispatches
// subcommands; each body lives in its own file.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/guided-traffic/quader/internal/buildinfo"
	"github.com/guided-traffic/quader/internal/config"
)

// streams are the process's standard streams and environment, injected so the
// tests can run the commands in-process.
type streams struct {
	stdin          io.Reader
	stdout, stderr io.Writer
	environ        []string
}

// safe returns the streams with a writer in front of stdout and stderr that lets no terminal control pass, and what writes the rest of
// an incomplete character at the end of the command.
func (s streams) safe() (streams, func()) {
	out, errs := &safeWriter{w: s.stdout}, &safeWriter{w: s.stderr}
	s.stdout, s.stderr = out, errs
	return s, func() { out.flush(); errs.flush() }
}

// usageError makes run exit with status 2 instead of 1.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

const usageText = `usage: quader <command> [flags]

commands:
  serve --role api|packages|worker|web|all   run one replica of a role (the Bastion is the binary quader-bastion of its own image)
  migrate [up|status]           apply or list the embedded migrations
  backup <command>              create, list, verify, delete, prune and restore backups (quader backup lists them)
  admin <command>               bootstrap and recovery commands (quader admin lists them)
  version, --version            print version, commit and build date

flags common to serve, migrate, backup and admin:
  --config <file>               configuration file (default /etc/quader/quader.yaml, or QUADER_CONFIG_FILE)
  --log-level <level>           overrides log.level
`

func main() {
	os.Exit(run(os.Args[1:], streams{stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr, environ: os.Environ()}))
}

func run(args []string, s streams) int {
	if len(args) == 0 {
		fmt.Fprint(s.stderr, usageText)
		return 2
	}
	// The administration and backup commands print what a backup target, a bucket or a source registry says, and any command's error can
	// wrap such a text. serve and migrate write their log as JSON to the streams as they are.
	safe, flush := s.safe()
	defer flush()
	var err error
	switch args[0] {
	case "serve":
		err = serveCmd(args[1:], s)
	case "migrate":
		err = migrateCmd(args[1:], s)
	case "admin":
		err = adminCmd(args[1:], safe)
	case "version", "--version", "-version":
		fmt.Fprintln(s.stdout, buildinfo.Get())
	case "help", "-h", "--help":
		fmt.Fprint(s.stdout, usageText)
	case "backup":
		err = backupCmd(args[1:], safe)
	default:
		err = usageError{fmt.Sprintf("unknown command %q (see quader help)", args[0])}
	}
	if err == nil {
		return 0
	}
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	fmt.Fprintf(safe.stderr, "quader: %v\n", err)
	var ec interface{ ExitCode() int }
	if errors.As(err, &ec) {
		return ec.ExitCode()
	}
	var ue usageError
	if errors.As(err, &ue) {
		return 2
	}
	return 1
}

// commonFlags are the flags every config-reading subcommand accepts.
type commonFlags struct {
	fs       *flag.FlagSet
	file     string
	logLevel string
}

func newFlags(name string, s streams) *commonFlags {
	c := &commonFlags{fs: flag.NewFlagSet("quader "+name, flag.ContinueOnError)}
	c.fs.SetOutput(s.stderr)
	c.fs.StringVar(&c.file, "config", "", "configuration file")
	c.fs.StringVar(&c.logLevel, "log-level", "", "log level; overrides log.level")
	return c
}

// parse parses args and returns the flags that were actually given, keyed by
// configuration path, with their flag names.
func (c *commonFlags) parse(args []string, paths map[string]string) (values, names map[string]string, err error) {
	if err := c.fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, nil, err
		}
		return nil, nil, usageError{err.Error()}
	}
	values, names = map[string]string{}, map[string]string{}
	c.fs.Visit(func(f *flag.Flag) {
		if path, ok := paths[f.Name]; ok {
			values[path] = f.Value.String()
			names[path] = "--" + f.Name
		}
	})
	return values, names, nil
}

// loadConfig loads the configuration for a command.
func (c *commonFlags) loadConfig(s streams, cmd config.Command, flags, names map[string]string) (*config.Loaded, error) {
	return config.Load(config.Options{
		File:      c.file,
		Environ:   s.environ,
		Flags:     flags,
		FlagNames: names,
		Command:   cmd,
	})
}
