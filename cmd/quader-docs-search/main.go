// Command quader-docs-search is the search over Quader's manual (R-AGENT-016 to R-AGENT-018, R-AGENT-021, R-AGENT-022): one binary
// and one embedding model for the index and the queries (Q-AGENT-11).
//
//	quader-docs-search index --database <dsn> --model <dir>     the release's index build: the manual this binary embeds, split at
//	                                                            its headings, embedded and written into PostgreSQL with pgvector
//	quader-docs-search serve --database <dsn> --model <dir> …   the docs-search pod: the tools over MCP at /mcp, anonymous and
//	                                                            limited per client address; queries embedded in process, the
//	                                                            index read-only; the probes and the metrics on the ops listener
//	quader-docs-search version
//
// Both modes check the model's files against their pins and the model card's example before they use it (internal/docssearch/granite).
// The image guidedtraffic/quader-docs-search runs it with the model's files; guidedtraffic/quader-docs-search-postgres holds the index
// the release built with it. It links none of the product's subsystems (internal/archtest, CheckDocsSearchImports).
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
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "quader-docs-search:", err)
		if errors.Is(err, flag.ErrHelp) || errors.Is(err, errUsage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

var errUsage = errors.New("usage: quader-docs-search index|serve|version [flags]")

func run(ctx context.Context, args []string, stderr io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "index":
		return runIndex(ctx, args[1:], stderr)
	case "serve":
		return runServe(ctx, args[1:], stderr, nil)
	case "version":
		_, err := fmt.Fprintln(stderr, "quader-docs-search", version())
		return err
	}
	return fmt.Errorf("%w: unknown mode %q", errUsage, args[0])
}
