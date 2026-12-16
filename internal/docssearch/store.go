package docssearch

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
)

// The index's tables (R-AGENT-016). docs_index holds one row: the model whose vectors docs_chunks holds, their length and the
// release whose manual it is. docs_pages holds each page's Markdown for read_page, docs_sections its headings' byte ranges, and
// docs_chunks the ranked units with their text search vector (the head path weighted A, the body B, the 'english' configuration)
// and their embedding as halfvec. docs_any joins the phrases of NameRank by OR, as the operator || of two tsquery does.
const schema = `
CREATE EXTENSION IF NOT EXISTS vector;
DROP TABLE IF EXISTS docs_chunks, docs_sections, docs_pages, docs_index;
DROP AGGREGATE IF EXISTS docs_any(tsquery);
CREATE AGGREGATE docs_any(tsquery) (SFUNC = tsquery_or, STYPE = tsquery);
CREATE TABLE docs_index (
  model      text NOT NULL,
  dimensions integer NOT NULL,
  version    text NOT NULL,
  built_at   timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE docs_pages (
  key      text PRIMARY KEY,
  position integer NOT NULL,
  title    text NOT NULL,
  section  text NOT NULL,
  markdown text NOT NULL
);
CREATE TABLE docs_sections (
  page       text NOT NULL REFERENCES docs_pages,
  anchor     text NOT NULL,
  heading    text NOT NULL,
  level      integer NOT NULL,
  start_byte integer NOT NULL,
  end_byte   integer NOT NULL,
  PRIMARY KEY (page, anchor)
);
CREATE TABLE docs_chunks (
  id        bigint PRIMARY KEY,
  page      text NOT NULL REFERENCES docs_pages,
  title     text NOT NULL,
  heading   text NOT NULL,
  anchor    text NOT NULL,
  body      text NOT NULL,
  tsv       tsvector NOT NULL GENERATED ALWAYS AS (
              setweight(to_tsvector('english', title || ' ' || heading), 'A') || setweight(to_tsvector('english', body), 'B')) STORED,
  embedding halfvec(%d) NOT NULL
);
CREATE INDEX docs_chunks_tsv ON docs_chunks USING gin (tsv);
`

// rolePattern bounds the reader role's name, which is written into a statement.
var rolePattern = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// IndexOptions configure Build.
type IndexOptions struct {
	// Version is the release whose manual is indexed; every hit names it.
	Version string
	// ReaderRole, when set, is created as a login role that may only read the index's tables (R-AGENT-019's role of docs-search).
	ReaderRole string
	// BatchSize is the number of chunks embedded in one call, 8 when zero.
	BatchSize int
	Log       *slog.Logger
}

// IndexStats is what Build did.
type IndexStats struct {
	Pages, Chunks int
	// Embedding is the wall time the model took, Total the whole build's.
	Embedding, Total time.Duration
	// DatabaseBytes is the database's size after the build, IndexBytes the index's tables with their indexes.
	DatabaseBytes, IndexBytes int64
}

// Build writes the index of pages and chunks into the database of dsn, in one transaction that replaces an index written before
// (R-AGENT-016): every chunk is embedded by e, in batches of chunks of similar length.
func Build(ctx context.Context, dsn string, e Embedder, pages []Page, chunks []Chunk, o IndexOptions) (IndexStats, error) {
	start := time.Now()
	if o.ReaderRole != "" && !rolePattern.MatchString(o.ReaderRole) {
		return IndexStats{}, fmt.Errorf("docssearch: the reader role %q is no plain lower-case name", o.ReaderRole)
	}
	if o.Version == "" {
		return IndexStats{}, errors.New("docssearch: the index needs the release's version")
	}
	log := o.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	batch := o.BatchSize
	if batch <= 0 {
		batch = 8
	}
	model := e.Model()
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.EmbedText()
	}
	vectors := make([][]float32, len(chunks))
	embedStart := time.Now()
	order := sortByLength(texts)
	for s := 0; s < len(order); s += batch {
		ids := order[s:min(s+batch, len(order))]
		in := make([]string, len(ids))
		for i, id := range ids {
			in[i] = texts[id]
		}
		out, err := e.Embed(ctx, in)
		if err != nil {
			return IndexStats{}, fmt.Errorf("docssearch: embedding chunks of %s: %w", chunks[ids[0]].Page, err)
		}
		if len(out) != len(in) {
			return IndexStats{}, fmt.Errorf("docssearch: the model answered %d vectors for %d texts", len(out), len(in))
		}
		for i, id := range ids {
			if len(out[i]) != model.Dimensions {
				return IndexStats{}, fmt.Errorf("docssearch: the model answered a vector of %d dimensions, not %d", len(out[i]), model.Dimensions)
			}
			vectors[id] = out[i]
		}
		if done := s + len(ids); done%(batch*25) == 0 {
			log.Info("embedding the manual", "chunks", done, "of", len(chunks), "elapsed", time.Since(embedStart).Round(time.Second).String())
		}
	}
	embedding := time.Since(embedStart)

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return IndexStats{}, fmt.Errorf("docssearch: %w", err)
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, fmt.Sprintf(schema, model.Dimensions)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO docs_index (model, dimensions, version) VALUES ($1, $2, $3)`,
			model.Name, model.Dimensions, o.Version); err != nil {
			return err
		}
		b := &pgx.Batch{}
		for i, p := range pages {
			b.Queue(`INSERT INTO docs_pages (key, position, title, section, markdown) VALUES ($1, $2, $3, $4, $5)`,
				p.Key, i, p.Title, p.Section, p.Markdown)
			for _, s := range p.Sections {
				b.Queue(`INSERT INTO docs_sections (page, anchor, heading, level, start_byte, end_byte) VALUES ($1, $2, $3, $4, $5, $6)`,
					p.Key, s.Anchor, s.Heading, s.Level, s.Start, s.End)
			}
		}
		for i, c := range chunks {
			b.Queue(`INSERT INTO docs_chunks (id, page, title, heading, anchor, body, embedding) VALUES ($1, $2, $3, $4, $5, $6, $7::text::halfvec)`,
				i, c.Page, c.Title, c.Heading, c.Anchor, c.Body, vectorLiteral(vectors[i]))
		}
		if err := tx.SendBatch(ctx, b).Close(); err != nil {
			return err
		}
		if o.ReaderRole != "" {
			if err := grantReader(ctx, tx, o.ReaderRole); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `ANALYZE docs_index, docs_pages, docs_sections, docs_chunks`)
		return err
	})
	if err != nil {
		return IndexStats{}, fmt.Errorf("docssearch: writing the index: %w", err)
	}
	stats := IndexStats{Pages: len(pages), Chunks: len(chunks), Embedding: embedding}
	if err := conn.QueryRow(ctx, `SELECT pg_database_size(current_database()),
		pg_total_relation_size('docs_chunks') + pg_total_relation_size('docs_pages') + pg_total_relation_size('docs_sections')`).
		Scan(&stats.DatabaseBytes, &stats.IndexBytes); err != nil {
		return IndexStats{}, fmt.Errorf("docssearch: the index's size: %w", err)
	}
	stats.Total = time.Since(start)
	return stats, nil
}

// grantReader creates role, when it does not exist, as a login role without a password and lets it read the index and nothing else.
func grantReader(ctx context.Context, tx pgx.Tx, role string) error {
	id := pgx.Identifier{role}.Sanitize()
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)`, role).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		if _, err := tx.Exec(ctx, `CREATE ROLE `+id+` LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT`); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO `+id+`;
GRANT SELECT ON docs_index, docs_pages, docs_sections, docs_chunks TO `+id)
	return err
}
