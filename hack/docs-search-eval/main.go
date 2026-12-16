// Command docs-search-eval measures the docs search's fusion (R-AGENT-018, Q-AGENT-22): it ranks the manual's pages for the
// questions of hack/docs-search-measure/questions.json (the 30 of Q-AGENT-14) and exact-names.json (12 that ask for an exact name)
// by the lexical ranking, the vector ranking and their weighted fusion, through internal/docssearch against an index that
// `quader-docs-search index` wrote, and prints hit@1, hit@3, hit@5 and MRR per method and question set. A measurement, not a test:
// run once, its numbers are in README.md.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"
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

func main() {
	database := flag.String("database", "", "PostgreSQL connection string of an index quader-docs-search index wrote")
	model := flag.String("model", "", "directory of the model's files")
	flag.Parse()
	if err := run(context.Background(), *database, *model); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, database, modelDir string) error {
	var qs []question
	for _, f := range []struct{ path, set string }{
		{"hack/docs-search-measure/questions.json", "semantic"},
		{"hack/docs-search-eval/exact-names.json", "exact"},
	} {
		b, err := os.ReadFile(f.path)
		if err != nil {
			return err
		}
		var file struct {
			Questions []question `json:"questions"`
		}
		if err := json.Unmarshal(b, &file); err != nil {
			return err
		}
		for _, q := range file.Questions {
			q.set = f.set
			qs = append(qs, q)
		}
	}
	conn, err := pgx.Connect(ctx, database)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	pageOf := map[int64]string{}
	rows, err := conn.Query(ctx, `SELECT id, page FROM docs_chunks`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var page string
		if err := rows.Scan(&id, &page); err != nil {
			return err
		}
		pageOf[id] = page
	}
	if err := rows.Err(); err != nil {
		return err
	}
	pages := map[string]bool{}
	for _, p := range pageOf {
		pages[p] = true
	}
	for _, q := range qs {
		for _, p := range q.Expect {
			if !pages[p] {
				return fmt.Errorf("question %s expects %s, which is no page of the index", q.ID, p)
			}
		}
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
		for _, set := range []string{"all", "semantic", "exact", "de", "en"} {
			var r []int
			for i, q := range qs {
				if set == "all" || q.set == set || q.Lang == set {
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
