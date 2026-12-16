package main

import (
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

// topChunks is how many chunks each retriever hands to the fusion and to the page ranking.
const topChunks = 50

// rrfK is the constant of reciprocal rank fusion.
const rrfK = 60

// runEval ranks the manual's pages for every question by each method and prints hit@1, hit@3, hit@5 and MRR per method and
// language, and each question's rank of its first expected page.
func runEval(ctx context.Context, root, manual, out, questions, pgURL string) error {
	qf, err := readQuestions(questions)
	if err != nil {
		return err
	}
	chunks, err := chunkManual(manual)
	if err != nil {
		return err
	}
	pages := map[string]bool{}
	for _, c := range chunks {
		pages[c.Page] = true
	}
	for _, q := range qf.Questions {
		for _, p := range q.Expect {
			if !pages[p] {
				return fmt.Errorf("question %s expects %s, which is no page of the manual", q.ID, p)
			}
		}
	}

	rankings := map[string][][]int{} // method -> per question the chunk IDs in rank order
	var methods []string
	add := func(m string, r [][]int) { methods = append(methods, m); rankings[m] = r }

	lexAnd, lexOr, err := lexical(ctx, pgURL, chunks, qf.Questions)
	if err != nil {
		return err
	}
	add("lexical (websearch_to_tsquery, AND)", lexAnd)
	add("lexical (the same lexemes, OR)", lexOr)
	for _, name := range []string{"granite", "qwen3"} {
		vec, err := vectorRanking(ctx, root, out, name, chunks, qf.Questions)
		if err != nil {
			return err
		}
		add(name, vec)
		add(name+" + lexical AND (RRF)", fuse(vec, lexAnd))
		add(name+" + lexical OR (RRF)", fuse(vec, lexOr))
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "| Method | Language | n | hit@1 | hit@3 | hit@5 | MRR |\n|---|---|---|---|---|---|---|\n")
	ranks := map[string][]int{}
	for _, m := range methods {
		for i, q := range qf.Questions {
			ranks[m] = append(ranks[m], firstExpected(pageRanking(rankings[m][i], chunks), q.Expect))
		}
		for _, lang := range []string{"all", "de", "en"} {
			var r []int
			for i, q := range qf.Questions {
				if lang == "all" || q.Lang == lang {
					r = append(r, ranks[m][i])
				}
			}
			h1, h3, h5, mrr := metrics(r)
			fmt.Fprintf(&sb, "| %s | %s | %d | %.2f | %.2f | %.2f | %.3f |\n", m, lang, len(r), h1, h3, h5, mrr)
		}
	}
	fmt.Fprintf(&sb, "\nRank of the first expected page per question (0: not among the pages of the top %d chunks)\n\n| Question | %s |\n|---|%s\n",
		topChunks, strings.Join(methods, " | "), strings.Repeat("---|", len(methods)))
	for i, q := range qf.Questions {
		row := []string{q.ID}
		for _, m := range methods {
			row = append(row, fmt.Sprint(ranks[m][i]))
		}
		fmt.Fprintf(&sb, "| %s |\n", strings.Join(row, " | "))
	}
	fmt.Print(sb.String())
	return nil
}

// metrics are hit@1, hit@3, hit@5 and the mean reciprocal rank of ranks (0: not found).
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

// pageRanking turns ranked chunks into ranked pages: a page ranks where its best chunk ranks.
func pageRanking(chunkIDs []int, chunks []chunk) []string {
	var out []string
	seen := map[string]bool{}
	for _, id := range chunkIDs {
		p := chunks[id].Page
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func firstExpected(pages, expect []string) int {
	for i, p := range pages {
		if slices.Contains(expect, p) {
			return i + 1
		}
	}
	return 0
}

// fuse merges two chunk rankings by reciprocal rank fusion with k = 60.
func fuse(a, b [][]int) [][]int {
	out := make([][]int, len(a))
	for i := range a {
		score := map[int]float64{}
		for _, list := range [][]int{a[i], b[i]} {
			for r, id := range list {
				score[id] += 1 / float64(rrfK+r+1)
			}
		}
		ids := make([]int, 0, len(score))
		for id := range score {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(x, y int) bool {
			if score[ids[x]] != score[ids[y]] {
				return score[ids[x]] > score[ids[y]]
			}
			return ids[x] < ids[y]
		})
		out[i] = ids[:min(topChunks, len(ids))]
	}
	return out
}

// vectorRanking ranks the chunks by the cosine of their vectors (the index runIndex wrote) and the question's vector; the search is
// exact, as pgvector's is without an approximate index.
func vectorRanking(ctx context.Context, root, out, name string, chunks []chunk, qs []question) ([][]int, error) {
	f, err := os.Open(filepath.Join(out, name+".gob")) //nolint:gosec // the measurement's own output directory
	if err != nil {
		return nil, err
	}
	var ix index
	err = gob.NewDecoder(f).Decode(&ix) //nolint:gosec // the vectors runIndex wrote into the measurement's own directory
	_ = f.Close()
	if err != nil {
		return nil, err
	}
	if len(ix.Chunks) != len(chunks) {
		return nil, fmt.Errorf("the index of %s has %d chunks, the manual %d: index it again", name, len(ix.Chunks), len(chunks))
	}
	for i := range chunks {
		if ix.Chunks[i] != chunks[i] {
			return nil, fmt.Errorf("the index of %s differs from the manual at chunk %d: index it again", name, i)
		}
	}
	e, err := newEmbedder(ctx, root, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = e.close() }()
	res := make([][]int, len(qs))
	for i, q := range qs {
		v, err := e.embed(ctx, []string{q.Q}, true)
		if err != nil {
			return nil, err
		}
		ids := make([]int, len(chunks))
		score := make([]float32, len(chunks))
		for j := range chunks {
			ids[j] = j
			score[j] = dot(v[0], ix.Vectors[j])
		}
		sort.SliceStable(ids, func(a, b int) bool { return score[ids[a]] > score[ids[b]] })
		res[i] = ids[:topChunks]
	}
	return res, nil
}

// lexical ranks the chunks in PostgreSQL: a tsvector of the 'english' configuration, the heading path weighted A and the body B,
// ranked by ts_rank_cd. The AND ranking takes websearch_to_tsquery as it stands; the OR ranking joins the same lexemes with |.
func lexical(ctx context.Context, url string, chunks []chunk, qs []question) (and, or [][]int, err error) {
	if url == "" {
		return nil, nil, errors.New("-pg is required: a PostgreSQL URL for the lexical search")
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, `CREATE TEMP TABLE chunks (id int PRIMARY KEY, head text, body text, tsv tsvector)`); err != nil {
		return nil, nil, err
	}
	rows := make([][]any, len(chunks))
	for i, c := range chunks {
		rows[i] = []any{c.ID, c.headPath(), c.Body}
	}
	if _, err := conn.CopyFrom(ctx, pgx.Identifier{"chunks"}, []string{"id", "head", "body"}, pgx.CopyFromRows(rows)); err != nil {
		return nil, nil, err
	}
	if _, err := conn.Exec(ctx, `UPDATE chunks SET tsv = setweight(to_tsvector('english', head), 'A') || setweight(to_tsvector('english', body), 'B')`); err != nil {
		return nil, nil, err
	}
	const search = `SELECT id FROM chunks, (SELECT %s AS q) AS t WHERE tsv @@ t.q ORDER BY ts_rank_cd(tsv, t.q) DESC, id LIMIT $2`
	for _, q := range qs {
		a, err := ids(ctx, conn, fmt.Sprintf(search, `websearch_to_tsquery('english', $1)`), q.Q)
		if err != nil {
			return nil, nil, err
		}
		o, err := ids(ctx, conn, fmt.Sprintf(search, `replace(websearch_to_tsquery('english', $1)::text, ' & ', ' | ')::tsquery`), q.Q)
		if err != nil {
			return nil, nil, err
		}
		and, or = append(and, a), append(or, o)
	}
	return and, or, nil
}

func ids(ctx context.Context, conn *pgx.Conn, sql, q string) ([]int, error) {
	rows, err := conn.Query(ctx, sql, q, topChunks)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int])
}
