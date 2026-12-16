package main

import (
	"context"
	"encoding/gob"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"syscall"
	"time"
)

// index is what runIndex writes and runEval reads: the chunks and one vector per chunk.
type index struct {
	Model   string
	Chunks  []chunk
	Vectors [][]float32
}

// batchSize is the number of chunks one forward pass embeds (a batch bucket of the Go backend).
const batchSize = 8

// runIndex embeds every chunk of the manual once, in batches of chunks of similar length (sorted by their token count, so a batch
// pads little), and prints chunks, tokens, wall time and CPU time.
func runIndex(ctx context.Context, root, name, manual, out string) error {
	chunks, err := chunkManual(manual)
	if err != nil {
		return err
	}
	e, err := newEmbedder(ctx, root, name)
	if err != nil {
		return err
	}
	defer func() { _ = e.close() }()
	texts := make([]string, len(chunks))
	toks := make([]int, len(chunks))
	var total, truncated, longest int
	for i, c := range chunks {
		texts[i] = c.embedText()
		toks[i] = e.tokens(texts[i])
		total += min(toks[i], maxTokens)
		longest = max(longest, toks[i])
		if toks[i] > maxTokens {
			truncated++
		}
	}
	order := make([]int, len(chunks))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return toks[order[a]] < toks[order[b]] })

	vectors := make([][]float32, len(chunks))
	cpu0, wall0 := cpuTime(), time.Now()
	for s := 0; s < len(order); s += batchSize {
		ids := order[s:min(s+batchSize, len(order))]
		batch := make([]string, len(ids))
		for i, id := range ids {
			batch[i] = texts[id]
		}
		v, err := e.embed(ctx, batch, false)
		if err != nil {
			return fmt.Errorf("chunks %v: %w", ids, err)
		}
		for i, id := range ids {
			vectors[id] = v[i]
		}
		if (s/batchSize)%20 == 19 {
			fmt.Fprintf(os.Stderr, "%d of %d chunks after %s\n", s+len(ids), len(order), time.Since(wall0).Round(time.Second))
		}
	}
	wall, cpu := time.Since(wall0), cpuTime()-cpu0
	fmt.Printf("model %s GOMAXPROCS %d: %d chunks of %d pages, %d tokens (longest %d, %d truncated at %d), wall %s, CPU %s, %.0f tokens/s, peak RSS %s\n",
		name, runtime.GOMAXPROCS(0), len(chunks), countPages(chunks), total, longest, truncated, maxTokens,
		wall.Round(time.Millisecond), cpu.Round(time.Millisecond), float64(total)/wall.Seconds(), mib(peakRSS()))
	if out == "" {
		return nil
	}
	f, err := os.Create(filepath.Join(out, name+".gob")) //nolint:gosec // the measurement's own output directory
	if err != nil {
		return err
	}
	if err := gob.NewEncoder(f).Encode(index{Model: name, Chunks: chunks, Vectors: vectors}); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func countPages(chunks []chunk) int {
	seen := map[string]bool{}
	for _, c := range chunks {
		seen[c.Page] = true
	}
	return len(seen)
}

// cpuTime is the process's user and system CPU time so far.
func cpuTime() time.Duration {
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}

// peakRSS is the process's peak resident set size in bytes (getrusage's ru_maxrss: bytes on darwin, KiB on Linux).
func peakRSS() int64 {
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	if runtime.GOOS == "darwin" {
		return ru.Maxrss
	}
	return ru.Maxrss * 1024
}

func mib(b int64) string { return fmt.Sprintf("%d MiB", b>>20) }
