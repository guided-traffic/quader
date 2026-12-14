package ansibletest

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The find of the package view (R-ANS-057, Q-ANS-120), in memory: the rule of the statements AnsibleViewFind and AnsibleRoleViewFind.
// The statements select the repositories by key and join the format's rows to the generic ones (packages, package_versions) by
// repository, name and version; the twin holds neither, so a host binds them (BindView) and a repository that was not bound is not
// searched.

// Rank weights of the fields, as ts_rank's defaults for the weights A, B and C: the order of the statement's ranks, not their values.
const (
	rankName        = 999 // namespace and name (a role's owner and name)
	rankTags        = 400
	rankDescription = 200
)

// viewRepo is a bound repository: its reference and the generic rows of its host.
type viewRepo struct {
	ref     formats.RepoRef
	generic formats.PackageStore
}

// BindView tells the twin a repository's key and the generic rows its find joins, as the statements join repositories and
// package_versions: ViewFind then searches the repository when its key is asked and answers the generic version ids.
func (s *Store) BindView(repo formats.RepoRef, generic formats.PackageStore) {
	defer s.lock()()
	if s.viewRepos == nil {
		s.viewRepos = map[string]viewRepo{}
	}
	s.viewRepos[repo.Name.String()] = viewRepo{ref: repo, generic: generic}
}

// found is a match before its generic version ids are known: the package, the version as written ("" for every live version, a
// role's), and the rank.
type found struct {
	repo          viewRepo
	name, version string
	rank          int
}

// ViewFind returns at most limit generic versions of the bound repositories among repos that match, with their rank, as the statements
// do: with query (textfold.PrefixQuery's 'w1':* & 'w2':*), every word begins a word of the namespace and name, the tags or the
// description, ranked by the heaviest of those fields that holds one; with keyword, the tags hold it exactly, ranked 0. The versions of
// collections come first, in id order, then those of the roles.
func (s *Store) ViewFind(ctx context.Context, repos []string, query, keyword string, limit int) ([]rows.Found, error) {
	words := queryWords(query)
	cols, roles := s.viewMatches(repos, words, keyword)
	out, err := resolve(ctx, cols, limit)
	if err != nil || len(out) >= limit {
		return out, err
	}
	more, err := resolve(ctx, roles, limit-len(out))
	return append(out, more...), err
}

// viewMatches are the collection versions and the roles of the bound repositories among keys that match the words or the keyword.
func (s *Store) viewMatches(keys []string, words []string, keyword string) (cols, roles []found) {
	defer s.lock()()
	for _, k := range keys {
		vr, ok := s.viewRepos[k]
		if !ok {
			continue
		}
		for _, v := range s.versions {
			if v.RepoID != vr.ref.ID {
				continue
			}
			tags, description := infoOf(v.CollectionInfo)
			if s.FindsReadme {
				if d, ok := s.docs[key{v.RepoID, v.Name, v.Version}]; ok && d.set.Readme != nil {
					description += " " + d.set.Readme.Body
				}
			}
			if rank, ok := matchOf(words, keyword, v.Name, tags, description); ok {
				cols = append(cols, found{repo: vr, name: v.Name, version: v.Version, rank: rank})
			}
		}
		for rk, r := range s.roles {
			if rk.repo != vr.ref.ID {
				continue
			}
			if rank, ok := matchOf(words, keyword, r.Owner+" "+r.Name, r.Tags, r.Description); ok {
				roles = append(roles, found{repo: vr, name: "role/" + strconv.FormatInt(r.ID, 10), rank: rank})
			}
		}
	}
	return cols, roles
}

// resolve joins the matches to the live generic versions of their hosts and returns at most limit of them in id order.
func resolve(ctx context.Context, matches []found, limit int) ([]rows.Found, error) {
	var out []rows.Found
	for _, m := range matches {
		vs, _, err := m.repo.generic.Versions(ctx, m.repo.ref, m.name)
		if err != nil {
			return nil, err
		}
		for _, v := range vs {
			if m.version == "" || v.Version == m.version {
				out = append(out, rows.Found{ID: int64(v.ID), Rank: m.rank})
			}
		}
	}
	slices.SortFunc(out, func(a, b rows.Found) int { return cmp.Compare(a.ID, b.ID) })
	return out[:min(len(out), max(limit, 0))], nil
}

// queryWords are the words of a to_tsquery text of prefix words ('w1':* & 'w2':*); nil for "".
func queryWords(query string) []string {
	var out []string
	for _, part := range strings.Split(query, "&") {
		if w := strings.Trim(strings.TrimSuffix(strings.TrimSpace(part), ":*"), "'"); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// matchOf reports whether a row matches: with words, every one begins a word of the name, the tags or the description, folded as the
// stored vector's words are; with a keyword, a tag is it exactly (rank 0). The rank is that of the heaviest field holding a word.
func matchOf(words []string, keyword, name string, tags []string, description string) (int, bool) {
	if len(words) == 0 {
		return 0, keyword != "" && slices.Contains(tags, keyword)
	}
	fields := []struct {
		words []string
		rank  int
	}{
		{textfold.Words(name), rankName},
		{textfold.Words(strings.Join(tags, " ")), rankTags},
		{textfold.Words(description), rankDescription},
	}
	rank := 0
	for _, w := range words {
		hit := false
		for _, f := range fields {
			if slices.ContainsFunc(f.words, func(fw string) bool { return strings.HasPrefix(fw, w) }) {
				hit, rank = true, max(rank, f.rank)
			}
		}
		if !hit {
			return 0, false
		}
	}
	return rank, true
}

// infoOf reads the tags and the description of a stored collection_info; a member of another type gives nothing, as the statement's
// words do.
func infoOf(raw json.RawMessage) (tags []string, description string) {
	var info struct {
		Tags        json.RawMessage `json:"tags"`
		Description json.RawMessage `json:"description"`
	}
	_ = json.Unmarshal(raw, &info)
	_ = json.Unmarshal(info.Tags, &tags)
	_ = json.Unmarshal(info.Description, &description)
	return tags, description
}
