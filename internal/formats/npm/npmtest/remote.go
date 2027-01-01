package npmtest

import (
	"context"
	"sort"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
)

// remoteRec is the record of a stored upstream document and the facts of its versions
// (npm_remote_packages and npm_remote_versions).
type remoteRec struct {
	fill     rows.RemoteFill
	versions map[string]*remoteVersion
}

type remoteVersion struct {
	rows.RemoteVersion
	listed bool
}

// RemoteState is what a test sets for TarballFacts: the state of the package document's
// cache entry and the repository's setting, which the database reads from the cache
// entry and the repository row.
type RemoteState struct {
	DocStored, DocCurrent bool
	// RefuseRemoved is npm.serveRemovedVersions set to false; its zero value is the default true (Q-REPO-494).
	RefuseRemoved bool
	DocGone       bool
}

// ApplyFill records a fill, with the stale-copy rule of the statements: of documents of one upstream address.
func (s *Store) ApplyFill(_ context.Context, _ formats.Tx, f rows.RemoteFill) (rows.RemoteApplied, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.remote == nil {
		s.remote = map[string]*remoteRec{}
	}
	k := pkgKey(f.RepoID, f.Name)
	cur := s.remote[k]
	var out rows.RemoteApplied
	if cur != nil && !s.remoteState.DocGone {
		ordered := cur.fill.Upstream == f.Upstream && !f.DocModified.IsZero() && !cur.fill.DocModified.IsZero()
		switch {
		case ordered && f.DocModified.Before(cur.fill.DocModified):
			return rows.RemoteApplied{Stale: true}, nil
		case ordered && f.DocModified.After(cur.fill.DocModified):
			out.Newer = true
		case !f.FetchedAt.IsZero() && cur.fill.FetchedAt.After(f.FetchedAt):
			return rows.RemoteApplied{Superseded: true}, nil
		}
	}
	if cur == nil {
		cur = &remoteRec{versions: map[string]*remoteVersion{}}
		s.remote[k] = cur
	}
	cur.fill = f
	listed := map[string]bool{}
	for _, v := range f.Versions {
		listed[v.Version] = true
	}
	for name, v := range cur.versions {
		if v.listed && !listed[name] {
			v.listed = false
			out.Removed = append(out.Removed, rows.RemoteVersion{Version: name, Integrity: v.Integrity})
		}
	}
	sort.Slice(out.Removed, func(i, j int) bool { return out.Removed[i].Version < out.Removed[j].Version })
	for _, v := range f.Versions {
		if rec, ok := cur.versions[v.Version]; ok {
			if !rec.listed {
				out.Relisted = append(out.Relisted, v.Version)
			}
			rec.RemoteVersion, rec.listed = v, true
			continue
		}
		cur.versions[v.Version] = &remoteVersion{RemoteVersion: v, listed: true}
	}
	sort.Strings(out.Relisted)
	s.Fills = append(s.Fills, f)
	return out, nil
}

// RemoteRepositories answers the normalized repository the recorded fills name for versions (signatures.md R-SIG-084).
func (s *Store) RemoteRepositories(_ context.Context, _ formats.Tx, repo int64, versions []rows.NameVersion) ([]rows.RemoteRepository, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []rows.RemoteRepository
	for _, nv := range versions {
		rec := s.remote[pkgKey(repo, nv.Name)]
		if rec == nil {
			continue
		}
		if v := rec.versions[nv.Version]; v != nil && v.NamesRepository {
			out = append(out, rows.RemoteRepository{NameVersion: nv, URL: v.Repository})
		}
	}
	return out, nil
}

// DropDocuments drops the records of removed package documents like the statements: a package none of whose recorded versions is
// stored (SetStored) loses its record; one that holds a stored version keeps the facts of its stored versions alone.
func (s *Store) DropDocuments(_ context.Context, _ formats.Tx, repo int64, names []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, n := range names {
		rec := s.remote[pkgKey(repo, n)]
		if rec == nil {
			continue
		}
		for v := range rec.versions {
			if _, held := s.stored[key(repo, n, v)]; !held {
				delete(rec.versions, v)
			}
		}
		if len(rec.versions) == 0 {
			delete(s.remote, pkgKey(repo, n))
		}
	}
	s.Dropped = append(s.Dropped, names...)
	return nil
}

// Remote reports whether the store holds the record of a package's document, and the versions it holds facts of, in order.
func (s *Store) Remote(repo int64, name string) (versions []string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := s.remote[pkgKey(repo, name)]
	if rec == nil {
		return nil, false
	}
	for v := range rec.versions {
		versions = append(versions, v)
	}
	sort.Strings(versions)
	return versions, true
}

// SetRemoteState sets what TarballFacts reports of the document's entry.
func (s *Store) SetRemoteState(st RemoteState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.remoteState = st
}

// TarballFacts reads the record of a version.
func (s *Store) TarballFacts(_ context.Context, repo int64, name, version string) (rows.TarballFacts, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := rows.TarballFacts{
		DocStored: s.remoteState.DocStored, DocCurrent: s.remoteState.DocCurrent, RefuseRemoved: s.remoteState.RefuseRemoved,
	}
	if s.remoteState.DocGone {
		out.DocGone = s.now()
	}
	if rec := s.remote[pkgKey(repo, name)]; rec != nil {
		if v := rec.versions[version]; v != nil {
			out.Known, out.Listed, out.Integrity, out.Shasum = true, v.listed, v.Integrity, v.Shasum
		}
	}
	return out, nil
}

// AuditFacts are what AuditNames reports beyond the twin's own rows, which the database
// reads from the claims, the pin rules and every local repository of the installation.
type AuditFacts struct {
	Local, Claimed, Pinned map[string]bool
}

// SetAuditFacts sets the names AuditNames reports local, claimed and pinned.
func (s *Store) SetAuditFacts(f AuditFacts) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audit = f
	s.AuditQueries = 0
}

// AuditNames reports the names: proxied when ApplyFill recorded a document of the name in
// the remote, local when a package of that name was published here or AuditFacts says so.
// Every call counts in AuditQueries, the statements the database would run.
func (s *Store) AuditNames(_ context.Context, remoteID, virtualID int64, names []string) ([]rows.AuditName, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.AuditQueries++
	local := map[string]bool{}
	for _, p := range s.pkgs {
		local[p.name] = true
	}
	seen := map[string]bool{}
	var out []rows.AuditName
	for _, n := range names {
		if seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, rows.AuditName{
			Name: n, Proxied: s.remote[pkgKey(remoteID, n)] != nil, Local: local[n] || s.audit.Local[n],
			Claimed: s.audit.Claimed[n], Pinned: virtualID != 0 && s.audit.Pinned[n],
		})
	}
	return out, nil
}

// SetHeld sets the versions of a package the repository holds with their row of npm_versions, which the database reads from
// package_versions and npm_versions (R-NPM-050): HeldRemoved reports those the stored document no longer lists, and those no fill of
// the twin recorded.
func (s *Store) SetHeld(repo int64, name string, held []rows.HeldVersion) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.held == nil {
		s.held = map[string][]rows.HeldVersion{}
	}
	s.held[pkgKey(repo, name)] = held
}

// HeldRemoved reads the held versions the stored document no longer lists, in version order.
func (s *Store) HeldRemoved(_ context.Context, repo int64, name string) ([]rows.HeldVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.HeldQueries++
	return s.heldRemoved(repo, name), nil
}

// heldRemoved is HeldRemoved under the lock.
func (s *Store) heldRemoved(repo int64, name string) []rows.HeldVersion {
	rec := s.remote[pkgKey(repo, name)]
	var out []rows.HeldVersion
	for _, h := range s.held[pkgKey(repo, name)] {
		// A version no fill of the twin recorded counts as one the stored document does not list.
		if rec == nil || rec.versions[h.Version] == nil || !rec.versions[h.Version].listed {
			out = append(out, h)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out
}
