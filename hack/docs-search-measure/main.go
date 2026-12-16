// Command docs-search-measure is AG-1's measurement of the docs search's embedding runtime and model: whether hugot's pure Go
// backend runs each model's ONNX graph, one query's latency, the time to embed the manual and the hit quality of lexical, vector and
// fused search on the questions of questions.json. A measurement, not a test: run once, its numbers are written in README.md.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: docs-search-measure chunks|probe|latency|index|eval [flags]")
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	modelsRoot := fs.String("models", "", "the directory holding one directory per model")
	model := fs.String("model", "granite", "granite or qwen3")
	manual := fs.String("manual", "../../docs/manual", "the manual's directory")
	out := fs.String("out", "", "the directory for the index's vectors and the results")
	questions := fs.String("questions", "questions.json", "the questions with their expected pages")
	pgURL := fs.String("pg", "", "a PostgreSQL URL for the lexical search")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	ctx := context.Background()
	var err error
	switch cmd {
	case "chunks":
		err = runChunks(*manual)
	case "probe":
		err = runProbe(ctx, *modelsRoot, *model)
	case "latency":
		err = runLatency(ctx, *modelsRoot, *model, *questions)
	case "index":
		err = runIndex(ctx, *modelsRoot, *model, *manual, *out)
	case "eval":
		err = runEval(ctx, *modelsRoot, *manual, *out, *questions, *pgURL)
	default:
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
