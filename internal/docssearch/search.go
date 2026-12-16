package docssearch

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The fusion (R-AGENT-018, Q-AGENT-22), chosen by the measurement of hack/docs-search-eval on the 30 questions of Q-AGENT-14 and 12
// that ask for an exact name: the vector ranking, and the lexical ranking of the exact names a query holds (Names) at twice its
// weight, so a section that holds a name the query asks for ranks above one that is only near in meaning. A query without a name
// ranks by its vector alone.
const (
	// VectorWeight is the weight of the vector ranking.
	VectorWeight = 1.0
	// NameWeight is the weight of the ranking of the query's exact names.
	NameWeight = 2.0
	// Candidates is how many chunks each ranking hands to the fusion.
	Candidates = 50
	// MaxNames bounds the names of one query that are searched.
	MaxNames = 8
)

// DB is what the search reads through: a pool, a connection or a transaction.
type DB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Meta is the index's record of what it holds.
type Meta struct {
	Model   Model
	Version string
}

// ReadMeta reads the index's record.
func ReadMeta(ctx context.Context, db DB) (Meta, error) {
	var m Meta
	err := db.QueryRow(ctx, `SELECT model, dimensions, version FROM docs_index`).Scan(&m.Model.Name, &m.Model.Dimensions, &m.Version)
	if err != nil {
		return Meta{}, fmt.Errorf("docssearch: reading the index's record: %w", err)
	}
	return m, nil
}

// ErrOtherModel is Open's refusal of an index whose vectors another model wrote: a lasting state, which no retry changes.
var ErrOtherModel = errors.New("the index and the binary are of different releases")

// Index is the search over an index the release built.
type Index struct {
	db   DB
	e    Embedder
	meta Meta
	// site is the public address of the manual's base with a trailing slash; empty gives no url.
	site string
	// mu serialises the model: one query is embedded at a time.
	mu sync.Mutex
}

// Open opens the index in db for queries embedded by e. It refuses an index whose recorded model or dimension differs from e's
// (R-AGENT-017), naming both. site is the public address of the manual's base, empty for none.
func Open(ctx context.Context, db DB, e Embedder, site string) (*Index, error) {
	meta, err := ReadMeta(ctx, db)
	if err != nil {
		return nil, err
	}
	if own := e.Model(); meta.Model != own {
		return nil, fmt.Errorf("docssearch: the index holds vectors of %s, this binary embeds with %s: %w", meta.Model, own, ErrOtherModel)
	}
	if site != "" && !strings.HasSuffix(site, "/") {
		site += "/"
	}
	return &Index{db: db, e: e, meta: meta, site: site}, nil
}

// PoolConfig is the configuration of the search's pool for the database of dsn: every transaction read-only, whatever the role may
// do (R-AGENT-019).
func PoolConfig(dsn string) (*pgxpool.Config, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("docssearch: the database: %w", err)
	}
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	cfg.ConnConfig.RuntimeParams["application_name"] = "quader-docs-search"
	return cfg, nil
}

// OpenAt opens the index of the database of dsn as Open does, through a pool of PoolConfig, and answers the pool's Close.
func OpenAt(ctx context.Context, dsn string, e Embedder, site string) (*Index, func(), error) {
	cfg, err := PoolConfig(dsn)
	if err != nil {
		return nil, nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("docssearch: %w", err)
	}
	ix, err := Open(ctx, pool, e, site)
	if err != nil {
		pool.Close()
		return nil, nil, err
	}
	return ix, pool.Close, nil
}

// Meta is what the index holds.
func (ix *Index) Meta() Meta { return ix.meta }

// Ping reads the index's record, the readiness of the search.
func (ix *Index) Ping(ctx context.Context) error {
	_, err := ReadMeta(ctx, ix.db)
	return err
}

// Embed embeds one query.
func (ix *Index) Embed(ctx context.Context, query string) ([]float32, error) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	v, err := ix.e.Embed(ctx, []string{query})
	if err != nil {
		return nil, err
	}
	if len(v) != 1 {
		return nil, errors.New("docssearch: the model answered no vector")
	}
	return v[0], nil
}

// VectorRank ranks the chunks by the cosine distance of their embedding to v, exactly (no approximate index), at most n.
func VectorRank(ctx context.Context, db DB, v []float32, n int) ([]int64, error) {
	return ids(ctx, db, `SELECT id FROM docs_chunks ORDER BY embedding <=> $1::text::halfvec, id LIMIT $2`, vectorLiteral(v), n)
}

func ids(ctx context.Context, db DB, sql string, args ...any) ([]int64, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// Rank is the fused ranking of query: the ranking of its exact names and its vector ranking, Candidates each, fused with their
// weights.
func (ix *Index) Rank(ctx context.Context, query string) ([]int64, error) {
	v, err := ix.Embed(ctx, query)
	if err != nil {
		return nil, err
	}
	vec, err := VectorRank(ctx, ix.db, v, Candidates)
	if err != nil {
		return nil, fmt.Errorf("docssearch: the vector ranking: %w", err)
	}
	names, err := NameRank(ctx, ix.db, Names(query), Candidates)
	if err != nil {
		return nil, fmt.Errorf("docssearch: the lexical ranking: %w", err)
	}
	return Fuse(Ranked{IDs: names, Weight: NameWeight}, Ranked{IDs: vec, Weight: VectorWeight}), nil
}

// url is the address of a page, and of its heading when anchor is set; empty without a site address.
func (ix *Index) url(page, anchor string) string {
	if ix.site == "" {
		return ""
	}
	if anchor == "" {
		return ix.site + page
	}
	return ix.site + page + "#" + anchor
}

// namePattern is a word of a query that is an exact name: a command-line flag (`--key-ring`), a word with an underscore or a dot
// between letters or digits (`managed_by_config`, `highAvailability.enforce`, `QUADER_DATABASE_HOST`), or a header that starts with
// `X-` (`X-Quader-Replica`).
var namePattern = regexp.MustCompile(`^(--?[A-Za-z0-9][A-Za-z0-9-]*|[A-Za-z0-9]+([._][A-Za-z0-9]+)+|X-[A-Za-z0-9]+(-[A-Za-z0-9]+)*)$`)

// Names are the words of query that are exact names, each once, in their order, at most MaxNames.
func Names(query string) []string {
	var out []string
	for _, w := range strings.Fields(query) {
		if len(out) == MaxNames {
			break
		}
		w = strings.Trim(w, "?!,;:()[]{}\"'`«»„“”")
		w = strings.TrimSuffix(w, ".")
		if namePattern.MatchString(w) && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// NameRank ranks the chunks that hold one of names, each as the phrase of its parts that the text search makes of it
// (`managed_by_config` is 'manag' <2> 'config', `--key-ring` 'key-r' <-> 'key' <-> 'ring'), the phrases joined by OR, by ts_rank_cd,
// at most n. A name of stop words alone adds nothing.
func NameRank(ctx context.Context, db DB, names []string, n int) ([]int64, error) {
	if len(names) == 0 {
		return nil, nil
	}
	return ids(ctx, db, `SELECT c.id FROM docs_chunks c,
		(SELECT docs_any(p) AS q FROM unnest($2::text[]) AS n, phraseto_tsquery('english', n) AS p WHERE numnode(p) > 0) AS t
		WHERE c.tsv @@ t.q ORDER BY ts_rank_cd(c.tsv, t.q) DESC, c.id LIMIT $1`, n, names)
}
