package ansibletest

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
)

// DropDocuments drops the rows of removed documents by the data port's rule (storage.md R-STOR-045, Q-ANS-162): a version row stands for
// the cached archive of its version (PutCachedVersion), a role MarkPackaged named for a role whose archive the repository holds. The
// flag of a collection without a version row goes; the digest, the documentation and the fetch row of a version without one go; the
// facts of an unheld role whose owner and name a lookup names go, compared without case; the README of an unheld role is reset.
func (s *Store) DropDocuments(_ context.Context, _ formats.Tx, repoID int64, d rows.RemovedDocuments) error {
	defer s.lock()()
	s.docInit()
	s.roleInit()
	held := func(name, version string) bool {
		for k := range s.versions {
			if k.repo == repoID && k.name == name && (version == "" || k.version == version) {
				return true
			}
		}
		return false
	}
	for _, n := range d.Collections {
		if !held(n, "") {
			delete(s.deprecations, key{repo: repoID, name: n})
		}
	}
	for _, v := range d.Versions {
		if !held(v.Name, v.Version) {
			delete(s.announced, key{repoID, v.Name, v.Version})
			delete(s.fetches, key{repoID, v.Name, v.Version})
		}
	}
	for _, v := range d.Docs {
		if !held(v.Name, v.Version) {
			delete(s.docs, key{repoID, v.Name, v.Version})
			delete(s.fetches, key{repoID, v.Name, v.Version})
		}
	}
	for k, r := range s.roles {
		if k.repo != repoID || s.packaged[k] {
			continue
		}
		for _, l := range d.Lookups {
			if strings.EqualFold(r.Owner, l.Owner) && strings.EqualFold(r.Name, l.Name) {
				delete(s.roles, k)
			}
		}
	}
	for _, id := range d.Contents {
		k := roleKey{repoID, id}
		if r, ok := s.roles[k]; ok && !s.packaged[k] {
			r.Readme = rows.RoleReadme{State: rows.RoleReadmeNone}
			s.roles[k] = r
		}
	}
	return nil
}
