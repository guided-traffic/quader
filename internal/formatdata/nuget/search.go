package nuget

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The search read of local repositories (R-NUGET-010): the statements are in
// internal/meta/postgres/queries/nuget_search.sql. The format decides what a caller may
// read; this file answers which packages match and in which order.

// searchQueries binds the generated statements to the transaction of a read.
func searchQueries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "nuget: the transaction is not the database's")
	}
	return q.New(ptx), nil
}

// searchTerm is a term as the statements read it: the folded text for the ID tests, the
// tsquery texts for search_doc and the metadata fields, and the expression of the IDs that hold
// a word like the term (Sim, "" for none).
type searchTerm struct {
	Field string `json:"field"`
	Value string `json:"value"`
	TSQ   string `json:"tsq"`
	TSQID string `json:"tsq_id"`
	Sim   string `json:"sim"`
}

// fieldName is autocomplete's field as the statements read it (search.FieldName, Q-NUGET-172):
// the ID alone, the similar word included.
const fieldName = "name"

// termsJSON renders the terms of a query as the JSON array the statements take, in the
// transaction of the read. A free-text term and an autocomplete word that can have similar
// words (textfold.HasSimilar: one word of four characters or more) carry the expression of the
// IDs that hold a word of the vocabulary like it as a whole word: the similar rung of every
// search of names (view.SimilarRe, search_words; Q-NUGET-180), ranked below the substring. The
// similarity threshold of the transaction is set before the first such word is read; a query
// without one reads nothing more.
func termsJSON(ctx context.Context, qs *q.Queries, terms []rows.SearchTerm) (string, error) {
	out := make([]searchTerm, 0, len(terms))
	set := false
	for _, t := range terms {
		st := searchTerm{Field: t.Field, Value: t.Value, TSQ: tsQuery(t.Value, ""), TSQID: tsQuery(t.Value, "A")}
		if (t.Field == "" || t.Field == fieldName) && textfold.HasSimilar(t.Value) {
			if !set {
				if err := qs.NuGetSearchSettings(ctx, textfold.SimilarityThreshold); err != nil {
					return "", err
				}
				set = true
			}
			re, err := view.SimilarRe(ctx, qs, t.Value)
			if err != nil {
				return "", err
			}
			st.Sim = re
		}
		out = append(out, st)
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return string(b), nil
}

// tsQuery turns the text of a term into a tsquery text: its words, as prefixes, one after
// the other (the phrase operator), limited to a weight when one is given. The words are
// the folded words of the text (textfold.Words, Q-HA-511), as the stored search_doc and
// search_fields hold them; no other character reaches the text, so the query cannot be
// malformed or carry an operator of the user's. "" means the term holds no word. The statements
// read it with prefix_tsquery, the parser of the vectors, which cuts a word such as 00e3f8 into
// 00e3 and f8 as it did in the vector, the prefix mark on the last part alone (Q-NUGET-198).
func tsQuery(value, weight string) string {
	words := textfold.Words(value)
	if len(words) == 0 {
		return ""
	}
	var b strings.Builder
	for i, w := range words {
		if i > 0 {
			b.WriteString(" <-> ")
		}
		b.WriteString("'" + w + "':*" + weight)
	}
	return b.String()
}

// VerifiedIDs implements the verified flags of a page of hits (R-NUGET-010, R-AUTHZ-018 rule 1): the IDs an owner with the
// reason reserved holds, of those the ones a reservation of the repository still covers. Two statements, whatever the page.
func (s *Store) VerifiedIDs(ctx context.Context, repoID int64, lowerIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(lowerIDs) == 0 {
		return out, nil
	}
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := searchQueries(tx)
		if err != nil {
			return err
		}
		names, err := qs.OwnershipReservedNames(ctx, q.OwnershipReservedNamesParams{
			Domain: "repo:" + strconv.FormatInt(repoID, 10), Format: "nuget", Names: lowerIDs,
		})
		if err != nil || len(names) == 0 {
			return err
		}
		patterns, err := qs.ReservedClaimPatterns(ctx, repoID)
		if err != nil {
			return err
		}
		stored := make([]repository.StoredClaim, len(patterns))
		for i, p := range patterns {
			stored[i] = repository.StoredClaim{RepoID: repoID, Pattern: p}
		}
		for _, n := range names {
			if len(repository.MatchClaims(stored, n)) > 0 {
				out[n] = true
			}
		}
		return nil
	})
	return out, err
}

// SearchCount implements the count of the matches (R-NUGET-010).
func (s *Store) SearchCount(ctx context.Context, query rows.SearchQuery) (int, error) {
	var total int64
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := searchQueries(tx)
		if err != nil {
			return err
		}
		terms, err := termsJSON(ctx, qs, query.Terms)
		if err != nil {
			return err
		}
		total, err = qs.NuGetSearchCount(ctx, q.NuGetSearchCountParams{
			RepositoryID: query.RepoID, Prerelease: query.Prerelease, Semver2: query.SemVer2,
			Terms: terms, PackageType: query.PackageType,
		})
		return err
	})
	return int(total), err
}

// Search implements the search read (R-NUGET-010): a page of the matches in rank order, or
// the packages holding the versions Only names.
func (s *Store) Search(ctx context.Context, query rows.SearchQuery) ([]rows.SearchHit, error) {
	if len(query.Only) > 0 {
		return s.searchVersions(ctx, query)
	}
	if query.Limit <= 0 {
		return nil, nil
	}
	if query.PerVersion {
		return s.searchScan(ctx, query)
	}
	var out []rows.SearchHit
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out = nil
		qs, err := searchQueries(tx)
		if err != nil {
			return err
		}
		terms, err := termsJSON(ctx, qs, query.Terms)
		if err != nil {
			return err
		}
		rs, err := qs.NuGetSearchPage(ctx, q.NuGetSearchPageParams{
			RepositoryID: query.RepoID, Prerelease: query.Prerelease, Semver2: query.SemVer2,
			Terms: terms, PackageType: query.PackageType, WithMetadata: !query.KeysOnly,
			RowOffset: int64(max(query.Offset, 0)), RowLimit: int64(query.Limit),
		})
		if err != nil {
			return err
		}
		for _, r := range rs {
			h, err := hitOf(hitRow(r))
			if err != nil {
				return err
			}
			out = append(out, h)
		}
		return nil
	})
	return out, err
}

func (s *Store) searchVersions(ctx context.Context, query rows.SearchQuery) ([]rows.SearchHit, error) {
	type ref struct {
		LowerID      string `json:"lower_id"`
		LowerVersion string `json:"lower_version"`
	}
	refs := make([]ref, 0, len(query.Only))
	for _, v := range query.Only {
		refs = append(refs, ref{LowerID: v.LowerID, LowerVersion: v.LowerVersion})
	}
	b, err := json.Marshal(refs)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	var out []rows.SearchHit
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out = nil
		qs, err := searchQueries(tx)
		if err != nil {
			return err
		}
		rs, err := qs.NuGetSearchVersions(ctx, q.NuGetSearchVersionsParams{RepositoryID: query.RepoID, Refs: string(b)})
		if err != nil {
			return err
		}
		for _, r := range rs {
			h, err := hitOf(hitRow(r))
			if err != nil {
				return err
			}
			out = append(out, h)
		}
		return nil
	})
	return out, err
}

// searchScan runs the scan of a caller who may read only some versions (Q-NUGET-74): every
// listed visible version of a candidate with whether it satisfies the terms at the rank the hit
// stands at (Q-NUGET-27240), keys only.
func (s *Store) searchScan(ctx context.Context, query rows.SearchQuery) ([]rows.SearchHit, error) {
	var out []rows.SearchHit
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out = nil
		qs, err := searchQueries(tx)
		if err != nil {
			return err
		}
		terms, err := termsJSON(ctx, qs, query.Terms)
		if err != nil {
			return err
		}
		filtered, readable := readableOf(query)
		rs, err := qs.NuGetSearchScan(ctx, q.NuGetSearchScanParams{
			RepositoryID: query.RepoID, Prerelease: query.Prerelease, Semver2: query.SemVer2, Terms: terms,
			RowOffset: int64(max(query.Offset, 0)), RowLimit: int64(query.Limit), Filtered: filtered, Readable: readable,
		})
		if err != nil {
			return err
		}
		for _, r := range rs {
			h, err := scanHitOf(r.LowerID, r.Tier, r.Versions)
			if err != nil {
				return err
			}
			out = append(out, h)
		}
		return nil
	})
	return out, err
}

// SearchScan is the scan of searchScan read as one statement in one transaction, in rank order,
// a batch of at most batch hits at a time as the rows arrive (Q-NUGET-74): the repository is
// ranked once and every batch comes from one snapshot, where the batches of Search with
// PerVersion each ranked it again and paged by offset in a transaction of their own. start runs
// at the beginning of every attempt, because a retried transaction starts over; visit gets each
// batch, which it must not keep, and returns false to stop.
func (s *Store) SearchScan(ctx context.Context, query rows.SearchQuery, batch int, start func(), visit func([]rows.SearchHit) (bool, error)) error {
	batch = max(batch, 1)
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		start()
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errs.E(errs.Internal, errs.CodeInternal, "nuget: the transaction is not the database's")
		}
		terms, err := termsJSON(ctx, q.New(ptx), query.Terms)
		if err != nil {
			return err
		}
		filtered, readable := readableOf(query)
		rs, err := ptx.Query(ctx, q.NuGetSearchScanSQL, int64(0), int64(math.MaxInt64), terms, query.RepoID, query.Prerelease, query.SemVer2,
			filtered, readable)
		if err != nil {
			return err
		}
		defer rs.Close()
		buf := make([]rows.SearchHit, 0, batch)
		for rs.Next() {
			var lowerID, versions string
			var tier int32
			if err := rs.Scan(&lowerID, &tier, &versions); err != nil {
				return err
			}
			h, err := scanHitOf(lowerID, tier, versions)
			if err != nil {
				return err
			}
			if buf = append(buf, h); len(buf) < batch {
				continue
			}
			if more, err := visit(buf); err != nil || !more {
				return err
			}
			buf = buf[:0]
		}
		if err := rs.Err(); err != nil {
			return err
		}
		if len(buf) > 0 {
			_, err = visit(buf)
		}
		return err
	})
}

// readableOf is the compiled read of a scan query as the statement takes it: whether it filters, and the filter ("{}" for none).
func readableOf(query rows.SearchQuery) (bool, json.RawMessage) {
	if len(query.Readable) == 0 {
		return false, json.RawMessage("{}")
	}
	return true, json.RawMessage(query.Readable)
}

// scanHitOf builds the hit of a scan row, a package at one of the ranks its versions give it: the
// listed visible versions, each flagged when it satisfies the terms at that rank (Q-NUGET-27240),
// Latest the highest of them without metadata.
func scanHitOf(lowerID string, tier int32, versions string) (rows.SearchHit, error) {
	var vs []versionDoc
	if err := json.Unmarshal([]byte(versions), &vs); err != nil {
		return rows.SearchHit{}, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	h := rows.SearchHit{LowerID: lowerID}
	for _, v := range vs {
		at, err := parseTime(v.At)
		if err != nil {
			return rows.SearchHit{}, err
		}
		h.Listed = append(h.Listed, rows.VersionEntry{
			VersionID: v.ID, LowerVersion: v.Lower, FullVersion: v.Full, DeclaredID: v.Declared,
			Listed: true, IsPrerelease: v.Pre, IsSemver2: v.SV2, PublishedAt: at,
		})
		h.ListedTypes = append(h.ListedTypes, v.Types)
		h.ListedMatch = append(h.ListedMatch, v.Tier != nil && *v.Tier == tier)
	}
	if n := len(h.Listed); n > 0 {
		h.DisplayName = h.Listed[n-1].DeclaredID
		h.Latest = rows.RegistrationVersion{VersionEntry: h.Listed[n-1], PackageTypes: h.ListedTypes[n-1]}
	}
	return h, nil
}

// hitRow is the shape both search statements return a package in.
type hitRow struct {
	LowerID, DeclaredID     string
	VersionID               int64
	LowerVersion            string
	DisplayVersion          string
	IsPrerelease, IsSemver2 bool
	PublishedAt             string
	PackageTypes            []string
	Upstream                bool
	Metadata, Versions      string
}

// versionDoc is one element of the versions array of a row.
type versionDoc struct {
	ID       int64    `json:"id"`
	Lower    string   `json:"lower"`
	Full     string   `json:"full"`
	Declared string   `json:"declared"`
	Pre      bool     `json:"pre"`
	SV2      bool     `json:"sv2"`
	At       string   `json:"at"`
	Types    []string `json:"types"`
	// Tier is the rank of the scan statement, nil for a version that does not satisfy the terms; the other statements do not set it.
	Tier *int32 `json:"tier"`
}

func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return t.UTC(), nil
}

// hitOf builds the value that crosses the port from a row. The ID shown is the one the latest version of the row declares, never the
// package row's display name, which another version gave it (Q-NUGET-27250).
func hitOf(r hitRow) (rows.SearchHit, error) {
	at, err := parseTime(r.PublishedAt)
	if err != nil {
		return rows.SearchHit{}, err
	}
	h := rows.SearchHit{LowerID: r.LowerID, DisplayName: r.DeclaredID}
	h.Latest = rows.RegistrationVersion{
		VersionEntry: rows.VersionEntry{
			VersionID: r.VersionID, LowerVersion: r.LowerVersion, FullVersion: r.DisplayVersion, DeclaredID: r.DeclaredID,
			Listed: true, IsPrerelease: r.IsPrerelease, IsSemver2: r.IsSemver2, PublishedAt: at,
		},
		PackageTypes: r.PackageTypes, Copied: r.Upstream,
	}
	if r.Metadata != "" {
		h.Latest.Metadata = []byte(r.Metadata)
	}
	var vs []versionDoc
	if err := json.Unmarshal([]byte(r.Versions), &vs); err != nil {
		return rows.SearchHit{}, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	for _, v := range vs {
		vat, err := parseTime(v.At)
		if err != nil {
			return rows.SearchHit{}, err
		}
		h.Listed = append(h.Listed, rows.VersionEntry{
			VersionID: v.ID, LowerVersion: v.Lower, FullVersion: v.Full, DeclaredID: v.Declared,
			Listed: true, IsPrerelease: v.Pre, IsSemver2: v.SV2, PublishedAt: vat,
		})
		h.ListedTypes = append(h.ListedTypes, v.Types)
	}
	return h, nil
}
