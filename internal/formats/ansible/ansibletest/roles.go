package ansibletest

import (
	"context"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
)

// The facts of the roles a remote read (R-ANS-056), in memory. A role counts as packaged once MarkPackaged named it, which stands for the
// live version the host's writer keeps.

type roleKey struct {
	repo int64
	id   string
}

func (s *Store) roleInit() {
	if s.roles == nil {
		s.roles, s.packaged, s.unlisted = map[roleKey]rows.Role{}, map[roleKey]bool{}, map[roleKey]bool{}
		s.outdated = map[roleKey]bool{}
	}
}

// PutRoles keeps the facts and leaves a role's README and its state alone.
func (s *Store) PutRoles(_ context.Context, _ formats.Tx, repoID int64, _ string, roles []rows.Role) error {
	defer s.lock()()
	s.roleInit()
	for _, r := range roles {
		k := roleKey{repoID, r.ID}
		old, ok := s.roles[k]
		r.Tags, r.Dependencies = slices.Clone(r.Tags), slices.Clone(r.Dependencies)
		r.Readme = rows.RoleReadme{State: rows.RoleReadmeNone}
		if ok {
			r.Readme = old.Readme
		}
		s.roles[k] = r
		delete(s.unlisted, k)
		delete(s.outdated, k)
	}
	return nil
}

// UnlistRoles drops the facts of the roles of the lookup's owner and name that are not listed, and marks those of a held role.
func (s *Store) UnlistRoles(_ context.Context, _ formats.Tx, repoID int64, l rows.RoleLookup, listed []string) error {
	defer s.lock()()
	s.roleInit()
	for k, r := range s.roles {
		switch {
		case k.repo != repoID || !strings.EqualFold(r.Owner, l.Owner) || !strings.EqualFold(r.Name, l.Name) || slices.Contains(listed, k.id):
		case s.packaged[k]:
			s.unlisted[k] = true
		default:
			delete(s.roles, k)
		}
	}
	return nil
}

// UnheldRoles reads those of the roles that have facts and are not packaged.
func (s *Store) UnheldRoles(_ context.Context, _ formats.Tx, repoID int64, ids []string) ([]rows.UnheldRole, error) {
	defer s.lock()()
	s.roleInit()
	var out []rows.UnheldRole
	for _, id := range ids {
		k := roleKey{repoID, id}
		if r, ok := s.roles[k]; ok && !s.packaged[k] {
			out = append(out, rows.UnheldRole{ID: id, Owner: r.Owner, Name: r.Name, Listed: !s.unlisted[k]})
		}
	}
	return out, nil
}

// DropRoleFacts drops the facts of the roles.
func (s *Store) DropRoleFacts(_ context.Context, _ formats.Tx, repoID int64, roles []rows.UnheldRole) error {
	defer s.lock()()
	s.roleInit()
	for _, r := range roles {
		delete(s.roles, roleKey{repoID, r.ID})
		delete(s.unlisted, roleKey{repoID, r.ID})
	}
	return nil
}

// Role reads the facts without the README's HTML.
func (s *Store) Role(_ context.Context, _ formats.Tx, repoID int64, id string) (rows.Role, bool, error) {
	defer s.lock()()
	s.roleInit()
	r, ok := s.roles[roleKey{repoID, id}]
	r.Readme.HTML = ""
	r.Packaged = s.packaged[roleKey{repoID, id}]
	return r, ok, nil
}

// RoleNames reads the owners and names, current until OutdateRoles.
func (s *Store) RoleNames(_ context.Context, repoID int64, ids []string, _ time.Duration) (map[string]rows.RoleName, error) {
	defer s.lock()()
	s.roleInit()
	out := map[string]rows.RoleName{}
	for _, id := range ids {
		if r, ok := s.roles[roleKey{repoID, id}]; ok {
			out[id] = rows.RoleName{Owner: r.Owner, Name: r.Name, Current: !s.outdated[roleKey{repoID, id}]}
		}
	}
	return out, nil
}

// OutdateRoles lets the metadata period of every fact recorded so far run out.
func (s *Store) OutdateRoles() {
	defer s.lock()()
	s.roleInit()
	for k := range s.roles {
		s.outdated[k] = true
	}
}

// SetRoleReadme records the README and its state; the commit is the role's.
func (s *Store) SetRoleReadme(_ context.Context, _ formats.Tx, repoID int64, id string, rd rows.RoleReadme) error {
	defer s.lock()()
	s.roleInit()
	k := roleKey{repoID, id}
	r, ok := s.roles[k]
	if !ok {
		return nil
	}
	rd.Commit = r.Commit
	if rd.State == rows.RoleReadmeQueued {
		rd.Commit = r.Readme.Commit
	}
	r.Readme = rd
	s.roles[k] = r
	return nil
}

// EnqueueRoleReadme marks the README queued and records the job.
func (s *Store) EnqueueRoleReadme(_ context.Context, _ formats.Tx, repoID int64, id string) error {
	defer s.lock()()
	s.roleInit()
	k := roleKey{repoID, id}
	if r, ok := s.roles[k]; ok {
		r.Readme.State = rows.RoleReadmeQueued
		s.roles[k] = r
	}
	s.RoleJobs = append(s.RoleJobs, roleKey{repoID, id}.String())
	return nil
}

// MarkPackaged says that the repository holds a version of the role; EvictRole that it holds none any more.
func (s *Store) MarkPackaged(repoID int64, id string) { s.setPackaged(repoID, id, true) }

// EvictRole is the end of MarkPackaged.
func (s *Store) EvictRole(repoID int64, id string) { s.setPackaged(repoID, id, false) }

func (s *Store) setPackaged(repoID int64, id string, held bool) {
	defer s.lock()()
	s.roleInit()
	s.packaged[roleKey{repoID, id}] = held
}

// RoleFacts reads the facts of a role with its README's HTML, for a test.
func (s *Store) RoleFacts(repoID int64, id string) (rows.Role, bool) {
	defer s.lock()()
	s.roleInit()
	r, ok := s.roles[roleKey{repoID, id}]
	return r, ok
}

// ViewRoles answers nothing: the package screens of a role are tested against PostgreSQL.
func (s *Store) ViewRoles(context.Context, []int64, bool) ([]rows.RoleView, error) { return nil, nil }

// ViewRoleArchives answers nothing, as ViewRoles.
func (s *Store) ViewRoleArchives(context.Context, []int64) ([]rows.RoleArchiveView, error) {
	return nil, nil
}

// PutRoleArchive keeps what a role's archive says by its item.
func (s *Store) PutRoleArchive(_ context.Context, _ formats.Tx, itemID int64, a rows.RoleArchive) (bool, error) {
	defer s.lock()()
	if s.roleArchives == nil {
		s.roleArchives = map[int64]rows.RoleArchive{}
	}
	changed := !reflect.DeepEqual(s.roleArchives[itemID], a)
	s.roleArchives[itemID] = a
	return changed, nil
}

func (k roleKey) String() string {
	return strconv.FormatInt(k.repo, 10) + "/role/" + k.id
}
