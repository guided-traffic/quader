package nugettest

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// The reads of the v2 feed (R-NUGET-041, R-NUGET-042), as the database store answers them: the texts a $filter compares are the
// members of the metadata object, a version's download count is Downloads' (the database reads item_download_stats), and the size
// of a package is the size of the .nupkg among the files of its push.

// v2Texts are the members of a version's metadata the v2 reads take.
type v2Texts struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

// V2Versions reads the versions of the IDs the query names, or of the first q.Limit IDs after q.After, ascending by ID and sort key.
func (s *Store) V2Versions(_ context.Context, q rows.V2Query) ([]rows.V2Version, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := map[string]bool{}
	for k := range s.versions {
		if k.repo != q.RepoID {
			continue
		}
		if len(q.LowerIDs) > 0 && slices.Contains(q.LowerIDs, k.id) || len(q.LowerIDs) == 0 && k.id > q.After {
			ids[k.id] = true
		}
	}
	order := make([]string, 0, len(ids))
	for id := range ids {
		order = append(order, id)
	}
	sort.Strings(order)
	if len(q.LowerIDs) == 0 && len(order) > max(q.Limit, 1) {
		order = order[:max(q.Limit, 1)]
	}
	var out []rows.V2Version
	for _, id := range order {
		for _, r := range s.stored(q.RepoID, id) {
			var t v2Texts
			if len(r.in.Metadata) > 0 {
				if err := json.Unmarshal(r.in.Metadata, &t); err != nil {
					return nil, err
				}
			}
			e := entry(r)
			e.Downloads = s.Downloads[r.in.VersionID]
			out = append(out, rows.V2Version{LowerID: id, VersionEntry: e, Title: t.Title, Description: t.Description, Tags: t.Tags})
		}
	}
	return out, nil
}

// V2Entries reads the rows the entries of the versions by id are written from; a version that is not stored is left out.
func (s *Store) V2Entries(_ context.Context, repoID int64, versionIDs []int64) ([]rows.V2Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []rows.V2Entry
	for _, id := range versionIDs {
		r, ok := s.byID[id]
		if !ok || r.in.RepoID != repoID || s.versions[vkey{r.in.RepoID, r.in.LowerID, r.in.LowerVersion}] != r {
			continue
		}
		e := entry(r)
		e.Downloads = s.Downloads[id]
		v := rows.V2Entry{
			LowerID:             r.in.LowerID,
			RegistrationVersion: rows.RegistrationVersion{VersionEntry: e, PackageTypes: slices.Clone(r.in.PackageTypes), Metadata: r.in.Metadata},
			SHA512:              slices.Clone(r.in.SHA512),
		}
		for _, f := range r.in.Files {
			if strings.HasSuffix(f.Path, ".nupkg") {
				v.Size = f.Size
			}
		}
		out = append(out, v)
	}
	return out, nil
}
