package cargo

import (
	"context"
	"math"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/cargo/index"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/textfold"
)

// What the Cargo format reads of a stored crate version beyond its row (formats/cargo.md R-CARGO-024): the crates its index line depends
// on, and the statements of the package screens over the version's row (its facts, line and README) and its attributes. A crate declares
// no runtime (Q-CARGO-23).

// The kinds of a dependency a consumer of the crate gets, as the line names them; a line that names none means normal.
const (
	kindNormal = "normal"
	kindBuild  = "build"
)

// The index URLs that name crates.io's registry in a line's registry: the git index Cargo writes for a crates.io dependency, and the sparse
// index of the same registry.
const (
	cratesIOGit    = "https://github.com/rust-lang/crates.io-index"
	cratesIOSparse = "https://index.crates.io"
)

// Dependencies reads the crates a version depends on from its index line (R-API-086, R-CARGO-024): one row per dependency of the kinds
// normal and build, the crate by the canonical name (R-CARGO-004) of its package, or of its key in Cargo.toml where it is not renamed, the
// kind as the line names it and the range its requirement as written. A dev dependency builds the crate's own tests, examples and
// benchmarks and reaches no consumer, so it is no row; nor is a dependency of a registry other than the line's own and crates.io's index,
// whose crates no repository of the same name holds. A line that does not read names none.
func Dependencies(line []byte) []dependents.Dependency {
	l, err := index.ParseLine(line)
	if err != nil {
		return nil
	}
	var out []dependents.Dependency
	for _, d := range l.Deps {
		kind := d.Kind
		if kind == "" {
			kind = kindNormal
		}
		if kind != kindNormal && kind != kindBuild || !ownOrCratesIO(d.Registry) {
			continue
		}
		name := d.Package
		if name == "" {
			name = d.Name
		}
		if names.Valid(name) != nil {
			continue
		}
		out = append(out, dependents.Dependency{Name: names.Canonical(name), Kind: kind, Range: d.Req})
	}
	return out
}

// ownOrCratesIO reports a dependency's registry as the line's own (none) or crates.io's index, with or without sparse+ and a last "/".
func ownOrCratesIO(registry string) bool {
	if registry == "" {
		return true
	}
	u := strings.TrimSuffix(strings.TrimPrefix(registry, "sparse+"), "/")
	return strings.EqualFold(u, cratesIOGit) || strings.EqualFold(u, cratesIOSparse)
}

// DependencySource reads the dependencies of crate versions from their live rows' lines, for the task describe (R-API-086).
func DependencySource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]dependents.Dependency, error) {
	rs, err := qs.CargoVersionLines(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]dependents.Dependency, len(rs))
	for _, r := range rs {
		out[r.ID] = Dependencies(r.Line)
	}
	return out, nil
}

// PutVersionFacts implements the port: the rows of the dependencies of a version, written by the extractor in the transaction of the
// publish, the fill or the copy that created the version.
func (s *Store) PutVersionFacts(ctx context.Context, tx meta.Tx, versionID int64, line []byte) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	return dependents.Put(ctx, qs, versionID, Dependencies(line))
}

// ViewVersions implements the port.
func (s *Store) ViewVersions(ctx context.Context, ids []int64, line, readme bool) ([]rows.ViewVersion, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	p := q.CargoViewVersionsParams{WithLine: line, WithReadme: readme, Ids: ids}
	var out []rows.ViewVersion
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.CargoViewVersions(ctx, p)
		out = make([]rows.ViewVersion, len(rs))
		for i, r := range rs {
			out[i] = rows.ViewVersion{
				ID: r.ID, Facts: []byte(r.Facts), Yanked: r.Yanked, YankReason: r.YankReason, Line: r.Line,
				Readme: rows.Readme{Text: r.Readme, Cut: r.ReadmeCut}, HasReadme: r.HasReadme,
			}
		}
		return err
	})
	return out, err
}

// ViewFind implements the port.
func (s *Store) ViewFind(ctx context.Context, repos []string, text, keyword string, limit int) ([]int64, error) {
	if (text == "") == (keyword == "") {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "cargo: a view search sets exactly one of text and keyword")
	}
	if text != "" {
		text = textfold.Pattern(text)
	}
	var out []int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.CargoViewFind(ctx, q.CargoViewFindParams{Repos: repos, Text: text, Keyword: keyword, MaxRows: rowLimit(limit)})
		return err
	})
	return out, err
}

func rowLimit(limit int) int32 { return int32(min(max(limit, 0), math.MaxInt32)) } //nolint:gosec // bounded above
