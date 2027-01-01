package npmtest

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The twin's search (R-NPM-037): the rule of the statements of internal/meta/postgres/queries/npm_search.sql over its maps. A local
// package is found by the version latest names while that version is in its document, a remote's by the record of its last fill.
// Every word of the query must be a prefix of a word of the name, the keywords or the description; the score is 1 for an exact name
// or a query without a word and 0.5 otherwise (the database's ts_rank is not imitated). SearchQueries counts the calls.

var tsqWord = regexp.MustCompile(`'([^']*)':\*`)

// searchDoc is what the twin matches and shows of one package.
type searchDoc struct {
	hit   rows.SearchHit
	scope string
}

// Search implements the read of one page of a search's matches.
func (s *Store) Search(_ context.Context, q rows.SearchQuery) ([]rows.SearchMatch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.SearchQueries++
	var words []string
	for _, m := range tsqWord.FindAllStringSubmatch(q.TSQuery, -1) {
		words = append(words, m[1])
	}
	var out []rows.SearchMatch
	for _, d := range s.searchDocsLocked(q.RepoID, q.Remote) {
		if !matches(d, words, q) {
			continue
		}
		score := 0.5
		if len(words) == 0 || d.hit.Name == q.Exact {
			score = 1
		}
		out = append(out, rows.SearchMatch{Name: d.hit.Name, Version: d.hit.Version, Copied: !q.Remote && s.Copied[d.hit.Name+"@"+d.hit.Version], Score: score})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Name < out[j].Name
	})
	for i := range out {
		out[i].Total = len(out)
	}
	if q.Offset >= len(out) {
		return nil, nil
	}
	return out[q.Offset:min(q.Offset+q.Limit, len(out))], nil
}

// SearchHits implements the read of what the hits of a page show.
func (s *Store) SearchHits(_ context.Context, repoID int64, remote bool, names []string) ([]rows.SearchHit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []rows.SearchHit
	for _, d := range s.searchDocsLocked(repoID, remote) {
		if slices.Contains(names, d.hit.Name) {
			out = append(out, d.hit)
		}
	}
	return out, nil
}

// SearchVersions implements the read of the versions of packages whose latest the caller may not see: a local package's versions that
// are not tombstoned, with their manifest's text, and a remote's listed versions with their time.
func (s *Store) SearchVersions(_ context.Context, repoID int64, remote bool, names []string) ([]rows.SearchVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []rows.SearchVersion
	if remote {
		for _, r := range s.remote {
			if r.fill.RepoID != repoID || !slices.Contains(names, r.fill.Name) {
				continue
			}
			for _, v := range r.versions {
				if v.listed {
					out = append(out, rows.SearchVersion{Name: r.fill.Name, Version: v.Version, Date: v.PublishedAt})
				}
			}
		}
		return out, nil
	}
	for _, p := range s.pkgs {
		if p.repo != repoID || !slices.Contains(names, p.name) {
			continue
		}
		for _, x := range p.versions {
			if _, gone := s.tombstones[key(p.repo, p.name, x.version)]; gone {
				continue
			}
			var m struct {
				Description string          `json:"description"`
				Keywords    json.RawMessage `json:"keywords"`
			}
			_ = json.Unmarshal(x.manifest, &m) //nolint:errcheck // a manifest the twin was given; an unreadable one shows nothing
			var keywords []string
			_ = json.Unmarshal(m.Keywords, &keywords) //nolint:errcheck // a list of strings or none
			out = append(out, rows.SearchVersion{
				Name: p.name, Version: x.version, Description: m.Description, Keywords: keywords, Date: x.publishedAt, Publisher: publisherOf(x.manifest),
				Copied: s.Copied[p.name+"@"+x.version],
			})
		}
	}
	return out, nil
}

func matches(d searchDoc, words []string, q rows.SearchQuery) bool {
	if len(q.Scopes) > 0 && !slices.Contains(q.Scopes, d.scope) {
		return false
	}
	if len(q.Keywords) > 0 && !slices.ContainsFunc(d.hit.Keywords, func(k string) bool { return slices.Contains(q.Keywords, textfold.Fold(k)) }) {
		return false
	}
	have := textfold.Words(d.hit.Name + " " + strings.Join(d.hit.Keywords, " ") + " " + d.hit.Description)
	for _, w := range words {
		if !slices.ContainsFunc(have, func(h string) bool { return strings.HasPrefix(h, w) }) {
			return false
		}
	}
	return true
}

// searchDocsLocked lists what the search finds of a repository.
func (s *Store) searchDocsLocked(repoID int64, remote bool) []searchDoc {
	var out []searchDoc
	if remote {
		for _, r := range s.remote {
			if r.fill.RepoID == repoID {
				src := r.fill.Search
				out = append(out, searchDoc{scope: scopeOf(r.fill.Name), hit: rows.SearchHit{
					Name: r.fill.Name, Version: src.Latest, Description: src.Description, Keywords: src.Keywords, Date: src.Date,
					Publisher: src.Publisher, Maintainers: src.Maintainers,
				}})
			}
		}
		return out
	}
	for _, p := range s.pkgs {
		if p.repo != repoID {
			continue
		}
		latest := p.tags["latest"]
		var v *verRec
		var maintainers []string
		for _, x := range p.versions {
			if _, gone := s.tombstones[key(p.repo, p.name, x.version)]; gone {
				continue
			}
			if x.version == latest {
				v = x
			}
			if u := publisherOf(x.manifest); u != "" && !slices.Contains(maintainers, u) {
				maintainers = append(maintainers, u)
			}
		}
		if v == nil {
			continue
		}
		var m struct {
			Description string          `json:"description"`
			Keywords    json.RawMessage `json:"keywords"`
		}
		_ = json.Unmarshal(v.manifest, &m) //nolint:errcheck // a manifest the twin was given; an unreadable one shows nothing
		var keywords []string
		_ = json.Unmarshal(m.Keywords, &keywords) //nolint:errcheck // a list of strings or none
		sort.Strings(maintainers)
		out = append(out, searchDoc{scope: scopeOf(p.name), hit: rows.SearchHit{
			Name: p.name, Version: latest, Description: m.Description, Keywords: keywords, Date: v.publishedAt,
			Publisher: publisherOf(v.manifest), Maintainers: maintainers,
		}})
	}
	return out
}

func publisherOf(manifest []byte) string {
	var m struct {
		User struct {
			Name string `json:"name"`
		} `json:"_npmUser"`
	}
	_ = json.Unmarshal(manifest, &m) //nolint:errcheck // none when unreadable
	return m.User.Name
}

func scopeOf(name string) string {
	if s, _, ok := strings.Cut(strings.TrimPrefix(name, "@"), "/"); ok && strings.HasPrefix(name, "@") {
		return textfold.Fold(s)
	}
	return ""
}
