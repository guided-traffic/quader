// Command docs-search-eval measures the docs search's fusion (R-AGENT-018, Q-AGENT-22): it ranks the manual's pages for the
// questions of hack/docs-search-measure/questions.json (the 30 of Q-AGENT-14, set "semantic"), exact-names.json (12 that ask for an
// exact name, the set the name rule was tuned on, "exact") and held-out-names.json (12 more, written after the rule and before any run,
// "held-out") by the lexical ranking, the vector ranking and their weighted fusion, through internal/docssearch against an index that
// `quader-docs-search index` wrote, and prints hit@1, hit@3, hit@5 and MRR per method and question set. Run once, its numbers are in
// README.md.
//
// With --check it is the nightly's check of the index build on amd64 (Containerfile stage docs-search-eval, make docs-search-check):
// the model's card check, then the product's ranking (Index.Rank) alone for every question, and exit 1 when a set's hit@5 is below its
// --min-hit5 floor.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/docssearch"
	"github.com/guided-traffic/quader/internal/docssearch/granite"
)

type question struct {
	ID     string   `json:"id"`
	Lang   string   `json:"lang"`
	Q      string   `json:"q"`
	Expect []string `json:"expect"`
	set    string
}

type method struct {
	name string
	rank func(lexAll, lexAny, vec, names []int64) []int64
}

// floors are the --min-hit5 values: a question set and the least hit@5 it must reach.
type floors map[string]float64

func (f floors) String() string { return fmt.Sprint(map[string]float64(f)) }

func (f floors) Set(v string) error {
	set, value, ok := strings.Cut(v, "=")
	n, err := strconv.ParseFloat(value, 64)
	if !ok || err != nil || n < 0 || n > 1 {
		return fmt.Errorf("want <set>=<hit@5 between 0 and 1>, not %q", v)
	}
	f[set] = n
	return nil
}

// sets are the question files, read from the repository's root.
var sets = [...]struct{ path, set string }{
	{"hack/docs-search-measure/questions.json", "semantic"},
	{"hack/docs-search-eval/exact-names.json", "exact"},
	{"hack/docs-search-eval/held-out-names.json", "held-out"},
}

func main() {
	database := flag.String("database", "", "PostgreSQL connection string of an index quader-docs-search index wrote")
	model := flag.String("model", "", "directory of the model's files")
	check := flag.Bool("check", false, "the model's card check and the product's ranking alone, with the --min-hit5 floors")
	min := floors{}
	flag.Var(min, "min-hit5", "<set>=<fraction>: the least hit@5 of a question set (semantic, exact, held-out, all); repeatable")
	flag.Parse()
	run := measure
	if *check {
		run = func(ctx context.Context, database, modelDir string) error {
			return checkIndex(ctx, database, modelDir, min)
		}
	}
	if err := run(context.Background(), *database, *model); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// load reads the question sets and the page of every chunk, and checks that each expected page is a page of the index.
func load(ctx context.Context, conn *pgx.Conn) ([]question, map[int64]string, error) {
	var qs []question
	for _, f := range sets {
		b, err := os.ReadFile(f.path)
		if err != nil {
			return nil, nil, err
		}
		var file struct {
			Questions []question `json:"questions"`
		}
		if err := json.Unmarshal(b, &file); err != nil {
			return nil, nil, err
		}
		for _, q := range file.Questions {
			q.set = f.set
			qs = append(qs, q)
		}
	}
	pageOf := map[int64]string{}
	rows, err := conn.Query(ctx, `SELECT id, page FROM docs_chunks`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id int64
		var page string
		if err := rows.Scan(&id, &page); err != nil {
			return nil, nil, err
		}
		pageOf[id] = page
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	pages := map[string]bool{}
	for _, p := range pageOf {
		pages[p] = true
	}
	for _, q := range qs {
		for _, p := range q.Expect {
			if !pages[p] {
				return nil, nil, fmt.Errorf("question %s expects %s, which is no page of the index", q.ID, p)
			}
		}
	}
	return qs, pageOf, nil
}

// inSet says whether q belongs to the row set of the tables: a question set, a language or all.
func inSet(q question, set string) bool { return set == "all" || q.set == set || q.Lang == set }

// rowSets are the rows of the tables.
var rowSets = [...]string{"all", "semantic", "exact", "held-out", "de", "en"}

// checkIndex is --check: the card, then Index.Rank for every question, the table of the product's ranking, and the floors.
func checkIndex(ctx context.Context, database, modelDir string, min floors) error {
	conn, err := pgx.Connect(ctx, database)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	qs, pageOf, err := load(ctx, conn)
	if err != nil {
		return err
	}
	e, err := granite.Load(ctx, modelDir)
	if err != nil {
		return err
	}
	defer func() { _ = e.Close() }()
	worst, err := granite.CheckCard(ctx, e)
	if err != nil {
		return err
	}
	fmt.Printf("The model's card check: largest difference %.4f (tolerance %.4f)\n\n", worst, granite.CardTolerance)
	ix, err := docssearch.Open(ctx, conn, e, "")
	if err != nil {
		return err
	}
	ranks := make([]int, len(qs))
	for i, q := range qs {
		ids, err := ix.Rank(ctx, q.Q)
		if err != nil {
			return err
		}
		ranks[i] = firstExpected(ids, pageOf, q.Expect)
	}
	var sb strings.Builder
	var failed []error
	sb.WriteString("| Questions | n | hit@1 | hit@3 | hit@5 | MRR | floor of hit@5 |\n|---|---|---|---|---|---|---|\n")
	for _, set := range rowSets {
		var r []int
		for i, q := range qs {
			if inSet(q, set) {
				r = append(r, ranks[i])
			}
		}
		h1, h3, h5, mrr := metrics(r)
		floor := "–"
		if f, ok := min[set]; ok {
			floor = fmt.Sprintf("%.2f", f)
			if h5 < f {
				failed = append(failed, fmt.Errorf("the set %s reaches hit@5 %.2f, below its floor %.2f", set, h5, f))
			}
		}
		fmt.Fprintf(&sb, "| %s | %d | %.2f | %.2f | %.2f | %.3f | %s |\n", set, len(r), h1, h3, h5, mrr, floor)
	}
	sb.WriteString("\nQuestions whose first expected page is not in the top 5 (0: not in the top 50 chunks):")
	for i, q := range qs {
		if ranks[i] == 0 || ranks[i] > 5 {
			fmt.Fprintf(&sb, " %s=%d", q.ID, ranks[i])
		}
	}
	sb.WriteString("\n")
	fmt.Print(sb.String())
	for set := range min {
		if !slices.Contains(rowSets[:], set) {
			failed = append(failed, fmt.Errorf("--min-hit5 names %s, which is no question set", set))
		}
	}
	return errors.Join(failed...)
}

// measure is the measurement: every method's table and every question's rank.
func measure(ctx context.Context, database, modelDir string) error {
	conn, err := pgx.Connect(ctx, database)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	qs, pageOf, err := load(ctx, conn)
	if err != nil {
		return err
	}
	e, err := granite.Load(ctx, modelDir)
	if err != nil {
		return err
	}
	defer func() { _ = e.Close() }()

	methods := []method{
		{"vector", func(_, _, v, _ []int64) []int64 { return v }},
		{"lexical AND", func(a, _, _, _ []int64) []int64 { return a }},
		{"lexical OR", func(_, o, _, _ []int64) []int64 { return o }},
		{"names", func(_, _, _, n []int64) []int64 { return n }},
	}
	for _, w := range []float64{1, 0.5, 0.3, 0.2, 0.1} {
		methods = append(methods,
			method{fmt.Sprintf("vector + %.1f × lexical AND", w), func(a, _, v, _ []int64) []int64 {
				return docssearch.Fuse(docssearch.Ranked{IDs: v, Weight: 1}, docssearch.Ranked{IDs: a, Weight: w})
			}},
			method{fmt.Sprintf("vector + %.1f × lexical OR", w), func(_, o, v, _ []int64) []int64 {
				return docssearch.Fuse(docssearch.Ranked{IDs: v, Weight: 1}, docssearch.Ranked{IDs: o, Weight: w})
			}})
	}
	for _, w := range []float64{0.5, 1, 2, 4} {
		methods = append(methods,
			method{fmt.Sprintf("vector + %.1f × names", w), func(_, _, v, n []int64) []int64 {
				return docssearch.Fuse(docssearch.Ranked{IDs: v, Weight: 1}, docssearch.Ranked{IDs: n, Weight: w})
			}},
			method{fmt.Sprintf("vector + %.1f × names + 0.1 × lexical OR", w), func(_, o, v, n []int64) []int64 {
				return docssearch.Fuse(docssearch.Ranked{IDs: v, Weight: 1}, docssearch.Ranked{IDs: n, Weight: w}, docssearch.Ranked{IDs: o, Weight: 0.1})
			}})
	}
	ranks := make([][]int, len(methods)) // method -> question -> rank of the first expected page
	for _, q := range qs {
		vecQ, err := e.Embed(ctx, []string{q.Q})
		if err != nil {
			return err
		}
		vec, err := docssearch.VectorRank(ctx, conn, vecQ[0], docssearch.Candidates)
		if err != nil {
			return err
		}
		lexAll, err := lexicalRank(ctx, conn, q.Q, false)
		if err != nil {
			return err
		}
		lexAny, err := lexicalRank(ctx, conn, q.Q, true)
		if err != nil {
			return err
		}
		names, err := docssearch.NameRank(ctx, conn, docssearch.Names(q.Q), docssearch.Candidates)
		if err != nil {
			return err
		}
		for m, meth := range methods {
			ranks[m] = append(ranks[m], firstExpected(meth.rank(lexAll, lexAny, vec, names), pageOf, q.Expect))
		}
	}

	var sb strings.Builder
	sb.WriteString("| Method | Questions | n | hit@1 | hit@3 | hit@5 | MRR |\n|---|---|---|---|---|---|---|\n")
	for m, meth := range methods {
		for _, set := range rowSets {
			var r []int
			for i, q := range qs {
				if inSet(q, set) {
					r = append(r, ranks[m][i])
				}
			}
			h1, h3, h5, mrr := metrics(r)
			fmt.Fprintf(&sb, "| %s | %s | %d | %.2f | %.2f | %.2f | %.3f |\n", meth.name, set, len(r), h1, h3, h5, mrr)
		}
	}
	sb.WriteString("\n| Question |")
	for _, meth := range methods {
		sb.WriteString(" " + meth.name + " |")
	}
	sb.WriteString("\n|---|" + strings.Repeat("---|", len(methods)) + "\n")
	for i, q := range qs {
		sb.WriteString("| " + q.ID + " |")
		for m := range methods {
			fmt.Fprintf(&sb, " %d |", ranks[m][i])
		}
		sb.WriteString("\n")
	}
	fmt.Print(sb.String())
	return nil
}

// firstExpected is the rank (from 1) of the first expected page, a page ranking where its best chunk ranks; 0 when none is among
// the pages of the ranked chunks.
func firstExpected(chunks []int64, pageOf map[int64]string, expect []string) int {
	seen := map[string]bool{}
	n := 0
	for _, id := range chunks {
		p := pageOf[id]
		if seen[p] {
			continue
		}
		seen[p] = true
		n++
		if slices.Contains(expect, p) {
			return n
		}
	}
	return 0
}

func metrics(ranks []int) (h1, h3, h5, mrr float64) {
	for _, r := range ranks {
		if r == 0 {
			continue
		}
		if r <= 1 {
			h1++
		}
		if r <= 3 {
			h3++
		}
		if r <= 5 {
			h5++
		}
		mrr += 1 / float64(r)
	}
	n := float64(len(ranks))
	return h1 / n, h3 / n, h5 / n, mrr / n
}

// lexicalRank is the lexical ranking of Q-AGENT-14's measurement: websearch_to_tsquery against the chunks' text search vector, its
// terms joined by AND as it stands or, with any, by OR; by ts_rank_cd, the first docssearch.Candidates.
func lexicalRank(ctx context.Context, conn *pgx.Conn, query string, any bool) ([]int64, error) {
	q := `websearch_to_tsquery('english', $1)`
	if any {
		q = `replace(websearch_to_tsquery('english', $1)::text, ' & ', ' | ')::tsquery`
	}
	rows, err := conn.Query(ctx, `SELECT c.id FROM docs_chunks c, (SELECT `+q+` AS q) AS t WHERE c.tsv @@ t.q
		ORDER BY ts_rank_cd(c.tsv, t.q) DESC, c.id LIMIT $2`, query, docssearch.Candidates)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}
