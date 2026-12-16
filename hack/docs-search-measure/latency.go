package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"slices"
	"time"
)

type question struct {
	ID     string   `json:"id"`
	Lang   string   `json:"lang"`
	Topic  string   `json:"topic"`
	Q      string   `json:"q"`
	Expect []string `json:"expect"`
}

type questionFile struct {
	Questions   []question `json:"questions"`
	LatencyOnly []string   `json:"latencyOnly"`
}

func readQuestions(path string) (questionFile, error) {
	var qf questionFile
	b, err := os.ReadFile(path) //nolint:gosec // the measurement's own question file
	if err != nil {
		return qf, err
	}
	return qf, json.Unmarshal(b, &qf)
}

// runLatency embeds each query alone, as the search endpoint would: a first pass compiles the graph of every shape the queries
// need (its first query is printed as the cold start), the second pass is measured. Run it with GOMAXPROCS=1 for one CPU. Each
// query's CPU time stands beside its wall time: on a loaded machine the process gets less than its one CPU, and the CPU time is what
// the query costs on a CPU of its own.
func runLatency(ctx context.Context, root, name, questions string) error {
	qf, err := readQuestions(questions)
	if err != nil {
		return err
	}
	queries := slices.Clone(qf.LatencyOnly)
	for _, q := range qf.Questions {
		queries = append(queries, q.Q)
	}
	start := time.Now()
	e, err := newEmbedder(ctx, root, name)
	if err != nil {
		return err
	}
	defer func() { _ = e.close() }()
	load := time.Since(start)

	var cold time.Duration
	for i, q := range queries {
		t := time.Now()
		if _, err := e.embed(ctx, []string{q}, true); err != nil {
			return err
		}
		if i == 0 {
			cold = time.Since(t)
		}
	}
	var (
		lat, cpuLat []time.Duration
		tokSum      int
	)
	cpu0 := cpuTime()
	wall0 := time.Now()
	for _, q := range queries {
		tokSum += e.tokens(e.spec.queryPrefix + q)
		t, c := time.Now(), cpuTime()
		if _, err := e.embed(ctx, []string{q}, true); err != nil {
			return err
		}
		lat = append(lat, time.Since(t))
		cpuLat = append(cpuLat, cpuTime()-c)
	}
	wall, cpu := time.Since(wall0), cpuTime()-cpu0
	slices.Sort(lat)
	slices.Sort(cpuLat)
	fmt.Printf("model %s GOMAXPROCS %d: %d queries, %.1f tokens each (prefix included), load %s, cold first query %s, "+
		"wall median %s, p95 %s, max %s; CPU per query median %s, p95 %s; CPU/wall %.2f; peak RSS %s\n",
		name, runtime.GOMAXPROCS(0), len(queries), float64(tokSum)/float64(len(queries)), load.Round(time.Millisecond),
		cold.Round(time.Millisecond), pct(lat, 50), pct(lat, 95), lat[len(lat)-1].Round(time.Millisecond),
		pct(cpuLat, 50), pct(cpuLat, 95), cpu.Seconds()/wall.Seconds(), mib(peakRSS()))
	return nil
}

// pct is the p-th percentile by the nearest-rank method.
func pct(sorted []time.Duration, p int) time.Duration {
	i := (p*len(sorted)+99)/100 - 1
	return sorted[max(i, 0)].Round(100 * time.Microsecond)
}
