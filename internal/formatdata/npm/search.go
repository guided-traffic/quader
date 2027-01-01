package npm

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/npm/manifest"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// npm's search (formats/npm.md R-NPM-037, ADR-488; internal/meta/postgres/queries/npm_search.sql). The columns a package is found by
// are written where its text can change: a local package's by every write of its dist-tags (setTags), in that transaction, from the
// version latest names; a remote's with the record of its stored document (ApplyFill). The text reaches them folded by Quader
// (internal/textfold, R-HA-013, Q-HA-511).

const (
	// maxSearchWords bounds the words of one part of the vector: the text beyond is not found, the package is complete otherwise.
	maxSearchWords = 64 << 10
	// maxShownDescription bounds the description a remote's hit keeps; the stored document keeps it whole.
	maxShownDescription = 4 << 10
	// maxMaintainers bounds the maintainers a remote's hit keeps.
	maxMaintainers = 64
)

// searchText is what a package is found by, folded: the words of its name, keywords and description, its scope ("" for an unscoped
// name) and its keywords, each whole.
type searchText struct {
	name, keywordWords, description, scope string
	keywords                               []string
}

// foldSearch folds the text of a package for its search columns.
func foldSearch(name, description string, keywords []string) searchText {
	t := searchText{
		name:         clean(textfold.WordText(name), maxSearchWords),
		keywordWords: clean(textfold.WordText(strings.Join(keywords, " ")), maxSearchWords),
		description:  clean(textfold.WordText(description), maxSearchWords),
		keywords:     []string{},
	}
	if scope, _, ok := strings.Cut(strings.TrimPrefix(name, "@"), "/"); ok && strings.HasPrefix(name, "@") {
		t.scope = textfold.Fold(scope)
	}
	for _, k := range keywords {
		if f := textfold.Fold(strings.TrimSpace(k)); f != "" && !slices.Contains(t.keywords, f) {
			t.keywords = append(t.keywords, f)
		}
	}
	return t
}

// setSearch writes the search columns of a local package from the version latest names, in the transaction of the write of its
// dist-tags and under the package's row lock. A package without latest is found by its name alone, and the search lists it not at all
// (the statements read the version latest names).
func setSearch(ctx context.Context, qs *q.Queries, packageID int64, latest string) error {
	src, err := qs.NPMSearchSource(ctx, q.NPMSearchSourceParams{PackageID: packageID, Latest: latest})
	if err != nil || len(src) == 0 {
		return err
	}
	t := foldSearch(src[0].Name, src[0].Description, manifest.Keywords([]byte(src[0].Keywords)))
	return qs.NPMSetSearch(ctx, q.NPMSetSearchParams{
		PackageID: packageID, NameWords: t.name, KeywordWords: t.keywordWords, DescriptionWords: t.description,
		Scope: t.scope, Keywords: t.keywords,
	})
}

// remoteHit is what a remote's hit shows, kept as npm_remote_packages.search_hit.
type remoteHit struct {
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Keywords    []string `json:"keywords"`
	Date        string   `json:"date,omitempty"`
	Publisher   string   `json:"publisher,omitempty"`
	Maintainers []string `json:"maintainers"`
}

// setRemoteSearch writes the search columns and the hit of a remote's stored document, in the fill's transaction.
func setRemoteSearch(ctx context.Context, qs *q.Queries, f rows.RemoteFill) error {
	src := f.Search
	keywords := src.Keywords
	if len(keywords) > manifest.MaxKeywords {
		keywords = keywords[:manifest.MaxKeywords]
	}
	h := remoteHit{
		Version: src.Latest, Description: clean(src.Description, maxShownDescription), Keywords: []string{}, Publisher: src.Publisher,
		Maintainers: []string{},
	}
	for _, k := range keywords {
		h.Keywords = append(h.Keywords, clean(k, manifest.MaxKeywordBytes))
	}
	for _, m := range src.Maintainers {
		if m != "" && len(h.Maintainers) < maxMaintainers && !slices.Contains(h.Maintainers, m) {
			h.Maintainers = append(h.Maintainers, clean(m, manifest.MaxKeywordBytes))
		}
	}
	if !src.Date.IsZero() {
		h.Date = src.Date.UTC().Format("2006-01-02T15:04:05.000Z")
	}
	hit, err := json.Marshal(h)
	if err != nil {
		return err
	}
	t := foldSearch(f.Name, src.Description, h.Keywords)
	return qs.NPMRemoteSetSearch(ctx, q.NPMRemoteSetSearchParams{
		RepoID: f.RepoID, Name: f.Name, NameWords: t.name, KeywordWords: t.keywordWords, DescriptionWords: t.description,
		Scope: t.scope, Keywords: t.keywords, Hit: string(hit),
	})
}

// Search implements the read of one page of a search's matches (R-NPM-037), outside a transaction and in one statement.
func (s *Store) Search(ctx context.Context, sq rows.SearchQuery) ([]rows.SearchMatch, error) {
	var out []rows.SearchMatch
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out = nil
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		scopes, keywords := orEmpty(sq.Scopes), orEmpty(sq.Keywords)
		if sq.Remote {
			rs, err := qs.NPMSearchRemote(ctx, q.NPMSearchRemoteParams{
				RepoID: sq.RepoID, WithGone: sq.WithGone, Tsq: sq.TSQuery, Exact: sq.Exact, Scopes: scopes, Keywords: keywords,
				RowOffset: int64(sq.Offset), RowLimit: int64(sq.Limit),
			})
			for _, r := range rs {
				out = append(out, rows.SearchMatch{Name: r.Name, Version: r.Version, Score: r.Score, Total: int(r.Total)})
			}
			return err
		}
		rs, err := qs.NPMSearchLocal(ctx, q.NPMSearchLocalParams{
			RepoID: sq.RepoID, Tsq: sq.TSQuery, Exact: sq.Exact, Scopes: scopes, Keywords: keywords,
			RowOffset: int64(sq.Offset), RowLimit: int64(sq.Limit),
		})
		for _, r := range rs {
			out = append(out, rows.SearchMatch{Name: r.Name, Version: r.Version, Copied: r.Upstream, Score: r.Score, Total: int(r.Total)})
		}
		return err
	})
	return out, err
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// SearchHits implements the read of what the hits of a page show (R-NPM-037), outside a transaction and in one statement. A name the
// repository no longer finds is absent.
func (s *Store) SearchHits(ctx context.Context, repoID int64, remote bool, names []string) ([]rows.SearchHit, error) {
	var out []rows.SearchHit
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out = nil
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if remote {
			rs, err := qs.NPMSearchRemoteHits(ctx, q.NPMSearchRemoteHitsParams{RepoID: repoID, Names: names})
			if err != nil {
				return err
			}
			for _, r := range rs {
				var h remoteHit
				if json.Unmarshal([]byte(r.Hit), &h) != nil {
					continue // a record this release did not write is not shown
				}
				out = append(out, rows.SearchHit{
					Name: r.Name, Version: h.Version, Description: h.Description, Keywords: h.Keywords, Date: parseHitTime(h.Date),
					Publisher: h.Publisher, Maintainers: h.Maintainers,
				})
			}
			return nil
		}
		rs, err := qs.NPMSearchLocalHits(ctx, q.NPMSearchLocalHitsParams{RepoID: repoID, Names: names})
		if err != nil {
			return err
		}
		for _, r := range rs {
			maintainers := slices.Clone(r.Maintainers)
			slices.Sort(maintainers)
			out = append(out, rows.SearchHit{
				Name: r.Name, Version: r.Version, Description: r.Description, Keywords: manifest.Keywords([]byte(r.Keywords)),
				Date: parseHitTime(r.PublishedAt), Publisher: r.Publisher, Maintainers: maintainers,
			})
		}
		return nil
	})
	return out, err
}

// SearchVersions implements the read of the versions of packages whose latest the caller may not see (R-NPM-037, Q-NPM-114), outside a
// transaction and in one statement.
func (s *Store) SearchVersions(ctx context.Context, repoID int64, remote bool, names []string) ([]rows.SearchVersion, error) {
	var out []rows.SearchVersion
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out = nil
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if remote {
			rs, err := qs.NPMSearchRemoteVersions(ctx, q.NPMSearchRemoteVersionsParams{RepoID: repoID, Names: names})
			for _, r := range rs {
				out = append(out, rows.SearchVersion{Name: r.Name, Version: r.Version, Date: parseHitTime(r.PublishedAt)})
			}
			return err
		}
		rs, err := qs.NPMSearchLocalVersions(ctx, q.NPMSearchLocalVersionsParams{RepoID: repoID, Names: names})
		for _, r := range rs {
			out = append(out, rows.SearchVersion{
				Name: r.Name, Version: r.Version, Description: r.Description, Keywords: manifest.Keywords([]byte(r.Keywords)),
				Date: parseHitTime(r.PublishedAt), Publisher: r.Publisher, Copied: r.Upstream,
			})
		}
		return err
	})
	return out, err
}

// parseHitTime reads a hit's time; the zero time for none.
func parseHitTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

// FillSearch writes the search columns of at most limit local packages that have none (rows a step added the columns to or cleared them
// of), from the version their latest tag names, as a write of their dist-tags does, and returns how many it wrote: `quader migrate`
// calls it until it returns fewer than limit (Q-HA-511, internal/app/text_folds.go).
func FillSearch(ctx context.Context, tx meta.Tx, limit int) (int, error) {
	qs, err := queries(tx)
	if err != nil {
		return 0, err
	}
	pending, err := qs.NPMSearchPending(ctx, int32(min(limit, 1<<30))) //nolint:gosec // bounded above
	if err != nil {
		return 0, err
	}
	for _, p := range pending {
		if err := setSearch(ctx, qs, p.PackageID, p.Latest); err != nil {
			return 0, err
		}
	}
	return len(pending), nil
}
