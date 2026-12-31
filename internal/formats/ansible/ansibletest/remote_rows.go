package ansibletest

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
)

// DropDocuments drops the rows of removed documents by the data port's rule (storage.md R-STOR-045, Q-ANS-162): a version row stands for
// the cached archive of its version (PutCachedVersion), a role MarkPackaged named for a role whose archive the repository holds. The
// flag of a collection without a version row goes; the digest, the documentation and the fetch row of a version without one go; the
// facts of an unheld role whose owner and name a lookup names go, compared without case, unless the role's own document is stored
// (SetStored); the README of an unheld role is reset.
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
		own := rows.DocumentKey{Path: "roles/" + strconv.FormatInt(k.id, 10) + "/role.json", Variant: "doc"}
		if k.repo != repoID || s.packaged[k] || s.stored[storedDocument{repoID, own}] {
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

// StoredDocuments answers which of the documents SetStored named: the twin keeps no cache of its own.
func (s *Store) StoredDocuments(_ context.Context, _ formats.Tx, repoID int64, docs []rows.DocumentKey) (map[rows.DocumentKey]bool, error) {
	defer s.lock()()
	out := map[rows.DocumentKey]bool{}
	for _, d := range docs {
		if s.stored[storedDocument{repoID, d}] {
			out[d] = true
		}
	}
	return out, nil
}

// StoredVariants lists the variants SetStored named of a path.
func (s *Store) StoredVariants(_ context.Context, _ formats.Tx, repoID int64, path, after string, limit int) ([]string, error) {
	defer s.lock()()
	var out []string
	for d, stored := range s.stored {
		if stored && d.repo == repoID && d.doc.Path == path && d.doc.Variant > after {
			out = append(out, d.doc.Variant)
		}
	}
	slices.Sort(out)
	return out[:min(limit, len(out))], nil
}

// SetStored says whether the remote holds the stored document.
func (s *Store) SetStored(repoID int64, doc rows.DocumentKey, stored bool) {
	defer s.lock()()
	if s.stored == nil {
		s.stored = map[storedDocument]bool{}
	}
	s.stored[storedDocument{repoID, doc}] = stored
}

// EvictCachedVersion drops the row PutCachedVersion wrote, as the removal of the cached item does in the database.
func (s *Store) EvictCachedVersion(repoID int64, name, version string) {
	defer s.lock()()
	delete(s.versions, key{repoID, name, version})
}

type storedDocument struct {
	repo int64
	doc  rows.DocumentKey
}
