package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"time"

	docsmanual "github.com/guided-traffic/quader/docs/manual"
	"github.com/guided-traffic/quader/internal/buildinfo"
	"github.com/guided-traffic/quader/internal/docssearch"
	"github.com/guided-traffic/quader/internal/docssearch/granite"
	"github.com/guided-traffic/quader/internal/manual"
)

// DefaultModelDir is where the image guidedtraffic/quader-docs-search holds the model's files.
const DefaultModelDir = "/usr/share/quader-docs-search/model"

// DefaultReaderRole is the role the index lets read it, the role serve connects as (R-AGENT-019).
const DefaultReaderRole = "quader_docs_search"

func version() string { return buildinfo.Get().String() }

// runIndex is the release's index build (R-AGENT-016): the manual this binary embeds, split, embedded with the pinned model after
// its card's check, and written into the database in one transaction. It prints what it did with its wall and CPU time and the
// database's size.
func runIndex(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("quader-docs-search index", flag.ContinueOnError)
	fs.SetOutput(stderr)
	database := fs.String("database", "", "PostgreSQL connection string of the database to write the index into, as its owner (example: host=/tmp dbname=quader_docs)")
	modelDir := fs.String("model", DefaultModelDir, "directory of the model's files (internal/docssearch/granite/model.sums)")
	reader := fs.String("reader-role", DefaultReaderRole, "login role created to read the index and nothing else; empty: none")
	release := fs.String("version", buildinfo.Get().Version, "the release whose manual is indexed, named by every hit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 || *database == "" {
		return errors.New("index: --database is required and takes no argument")
	}
	log := slog.New(slog.NewJSONHandler(stderr, nil)).With("component", "quader-docs-search")
	start, cpu0 := time.Now(), cpuTime()

	m, err := manual.Load(docsmanual.Files, "/")
	if err != nil {
		return err
	}
	pages, chunks, err := docssearch.Split(m, docsmanual.Files)
	if err != nil {
		return err
	}
	e, err := granite.Load(ctx, *modelDir)
	if err != nil {
		return err
	}
	defer func() { _ = e.Close() }()
	worst, err := granite.CheckCard(ctx, e)
	if err != nil {
		return err
	}
	log.Info("the model runs as its card says", "model", e.Model().String(), "largest_difference", fmt.Sprintf("%.4f", worst))

	stats, err := docssearch.Build(ctx, *database, e, pages, chunks, docssearch.IndexOptions{Version: *release, ReaderRole: *reader, Log: log})
	if err != nil {
		return err
	}
	log.Info("indexed the manual", "version", *release, "pages", stats.Pages, "chunks", stats.Chunks,
		"embedding", stats.Embedding.Round(time.Millisecond).String(), "wall", time.Since(start).Round(time.Millisecond).String(),
		"cpu", (cpuTime() - cpu0).Round(time.Millisecond).String(), "database_bytes", stats.DatabaseBytes, "index_bytes", stats.IndexBytes)
	return nil
}
