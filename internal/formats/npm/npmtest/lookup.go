package npmtest

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/formats/npm/rows"
)

// The twin's read of the build tool's lookup (R-NPM-039): the twin keeps no blobs, so a test records what a repository stores of a
// version with SetStored. A tombstoned number is absent, as the statement leaves it out.

// SetStored records the stored version of name in the repository v.RepoID.
func (s *Store) SetStored(name, version string, v rows.StoredVersion) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stored == nil {
		s.stored = map[string]rows.StoredVersion{}
	}
	s.stored[key(v.RepoID, name, version)] = v
}

// StoredVersions implements the read of the lookup.
func (s *Store) StoredVersions(_ context.Context, repoIDs []int64, name, version string) ([]rows.StoredVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []rows.StoredVersion
	for k, v := range s.stored {
		if !slices.Contains(repoIDs, v.RepoID) || k != key(v.RepoID, name, version) {
			continue
		}
		if _, gone := s.tombstones[k]; !gone {
			out = append(out, v)
		}
	}
	return out, nil
}
