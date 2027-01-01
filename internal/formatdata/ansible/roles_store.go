package ansible

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// roleStore is the group of the data port that keeps the facts of the roles a remote read (R-ANS-056): the statements are
// internal/meta/postgres/queries/ansible_roles.sql, the table is ansible_roles (migration ansible_roles).
type roleStore struct{ *group }

// ansible_roles is derived from the upstream's documents and no source of truth: a backup does not export it, and a restore leaves it
// empty; the next lookup of a role writes it again (R-BAK-004, R-ANS-056). Registered here and nowhere else.
func init() {
	tables.Register("ansible_roles", tables.Transient, tables.Options{})
}

// rolePackagePrefix is the package name of a role without its id (Q-ANS-36), the key of the job of a role's README.
const rolePackagePrefix = "role/"

// PutRoles implements ansible.RoleStore.
func (s roleStore) PutRoles(ctx context.Context, tx meta.Tx, repoID int64, upstream string, roles []rows.Role) error {
	if len(roles) == 0 {
		return nil
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	n := len(roles)
	p := q.AnsibleRolesPutParams{
		RepoID: repoID, RemoteUrl: upstream, Ids: make([]string, n), Owners: make([]string, n), Names: make([]string, n), Descriptions: make([]string, n),
		GithubUsers: make([]string, n), GithubRepos: make([]string, n), GithubBranches: make([]string, n), Tags: make([]string, n),
		Dependencies: make([]string, n), Downloads: make([]int64, n), Commits: make([]string, n), Imported: make([]string, n),
		AWords: make([]string, n), BWords: make([]string, n), CWords: make([]string, n),
	}
	for i, r := range roles {
		tags, err := json.Marshal(nonNil(r.Tags))
		if err != nil {
			return err
		}
		deps, err := json.Marshal(nonNil(r.Dependencies))
		if err != nil {
			return err
		}
		p.Ids[i], p.Owners[i], p.Names[i], p.Descriptions[i] = r.ID, r.Owner, r.Name, r.Description
		p.GithubUsers[i], p.GithubRepos[i], p.GithubBranches[i] = r.GitHubUser, r.GitHubRepo, r.GitHubBranch
		p.Tags[i], p.Dependencies[i], p.Downloads[i], p.Commits[i] = string(tags), string(deps), r.Downloads, r.Commit
		p.AWords[i], p.BWords[i], p.CWords[i] = RoleSearch(r.Owner, r.Name, r.Tags, r.Description)
		if !r.Imported.IsZero() {
			p.Imported[i] = r.Imported.UTC().Format(time.RFC3339Nano)
		}
	}
	return qs.AnsibleRolesPut(ctx, p)
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Role implements ansible.RoleStore.
func (s roleStore) Role(ctx context.Context, tx meta.Tx, repoID int64, id string) (rows.Role, bool, error) {
	var out rows.Role
	found := false
	err := s.read(ctx, tx, func(qs *q.Queries) error {
		list, err := qs.AnsibleRoleGet(ctx, q.AnsibleRoleGetParams{RepoID: repoID, RoleID: id})
		if err != nil || len(list) == 0 {
			return err
		}
		r := list[0]
		found = true
		out = rows.Role{
			ID: r.RoleID, Owner: r.Owner, Name: r.Name, Description: r.Description, GitHubUser: r.GithubUser, GitHubRepo: r.GithubRepo,
			GitHubBranch: r.GithubBranch, Tags: stringList(r.Tags), Dependencies: stringList(r.Dependencies),
			Downloads: count(r.Downloads.Int64, r.Downloads.Valid), Commit: r.CommitSha, Imported: timeOf(r.ImportedAt.Time, r.ImportedAt.Valid),
			Packaged: r.Packaged,
			Readme:   rows.RoleReadme{State: r.ReadmeState, Reason: r.ReadmeReason, File: r.ReadmeFile, Commit: r.ReadmeCommit},
		}
		return nil
	})
	return out, found, err
}

// RoleNames implements ansible.RoleStore.
func (s roleStore) RoleNames(ctx context.Context, repoID int64, ids []string, period time.Duration) (map[string]rows.RoleName, error) {
	out := make(map[string]rows.RoleName, len(ids))
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.AnsibleRoleNames(ctx, q.AnsibleRoleNamesParams{RepoID: repoID, Ids: ids, TtlSeconds: int32(min(period/time.Second, math.MaxInt32))}) //nolint:gosec // bounded here
		for _, r := range list {
			out[r.RoleID] = rows.RoleName{Owner: r.Owner, Name: r.Name, Current: r.Current}
		}
		return err
	})
	return out, err
}

// SetRoleReadme implements ansible.RoleStore.
func (s roleStore) SetRoleReadme(ctx context.Context, tx meta.Tx, repoID int64, id string, r rows.RoleReadme) error {
	return s.read(ctx, tx, func(qs *q.Queries) error {
		_, err := qs.AnsibleRoleReadmeSet(ctx, q.AnsibleRoleReadmeSetParams{
			RepoID: repoID, RoleID: id, State: r.State, Reason: r.Reason, File: r.File, Html: r.HTML,
		})
		return err
	})
}

// EnqueueRoleReadme implements ansible.RoleStore: the state queued and the job ansible-docs-fill with the role's package name and no
// version, in tx. The job kind coalesces on its key, so a second enqueue finds the first and queues nothing.
func (s roleStore) EnqueueRoleReadme(ctx context.Context, tx meta.Tx, repoID int64, id string) error {
	if s.o.Jobs == nil {
		return errNotBuilt("the documentation fetch queue")
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	if _, err := qs.AnsibleRoleQueued(ctx, q.AnsibleRoleQueuedParams{RepoID: repoID, RoleID: id}); err != nil {
		return err
	}
	name := rolePackagePrefix + id
	_, err = s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: DocsFillJobKind, DedupKey: DocsFillKey(repoID, name, ""), Args: DocsFillArgs{RepoID: repoID, Name: name},
		TargetKind: "repository", TargetKey: strconv.FormatInt(repoID, 10),
	})
	return err
}

// UnlistRoles implements ansible.RoleStore.
func (s roleStore) UnlistRoles(ctx context.Context, tx meta.Tx, repoID int64, l rows.RoleLookup, listed []string) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	return qs.AnsibleRolesUnlist(ctx, q.AnsibleRolesUnlistParams{
		RepoID: repoID, OwnerPattern: exactPattern(l.Owner), NamePattern: exactPattern(l.Name), Listed: append([]string{}, listed...),
	})
}

// UnheldRoles implements ansible.RoleStore.
func (s roleStore) UnheldRoles(ctx context.Context, tx meta.Tx, repoID int64, ids []string) ([]rows.UnheldRole, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return nil, err
	}
	list, err := qs.AnsibleRolesUnheld(ctx, q.AnsibleRolesUnheldParams{RepoID: repoID, Ids: ids})
	if err != nil {
		return nil, err
	}
	out := make([]rows.UnheldRole, len(list))
	for i, r := range list {
		out[i] = rows.UnheldRole{ID: r.RoleID, Owner: r.Owner, Name: r.Name, Listed: r.Listed, Recorded: r.Recorded}
	}
	return out, nil
}

// DropRoleFacts implements ansible.RoleStore.
func (s roleStore) DropRoleFacts(ctx context.Context, tx meta.Tx, repoID int64, roles []rows.UnheldRole) error {
	if len(roles) == 0 {
		return nil
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	p := q.AnsibleRolesDropFactsParams{RepoID: repoID, Ids: make([]string, len(roles)), Recorded: make([]string, len(roles))}
	for i, r := range roles {
		p.Ids[i], p.Recorded[i] = r.ID, r.Recorded
	}
	return qs.AnsibleRolesDropFacts(ctx, p)
}

// ViewRoles implements ansible.ViewStore: the facts of the roles of the given generic versions.
func (s viewStore) ViewRoles(ctx context.Context, ids []int64, readme bool) ([]rows.RoleView, error) {
	var out []rows.RoleView
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.AnsibleRoleViewRows(ctx, q.AnsibleRoleViewRowsParams{Ids: ids, Readme: readme})
		if err != nil {
			return err
		}
		for _, r := range list {
			out = append(out, rows.RoleView{VersionID: r.VersionID, Package: r.Package, Role: rows.Role{
				ID: r.RoleID, Owner: r.Owner, Name: r.Name, Description: r.Description, GitHubUser: r.GithubUser, GitHubRepo: r.GithubRepo,
				GitHubBranch: r.GithubBranch, Tags: stringList(r.Tags), Dependencies: stringList(r.Dependencies),
				Downloads: count(r.Downloads.Int64, r.Downloads.Valid), Imported: timeOf(r.ImportedAt.Time, r.ImportedAt.Valid),
				Readme: rows.RoleReadme{State: r.ReadmeState, Reason: r.ReadmeReason, File: r.ReadmeFile, HTML: r.ReadmeHtml},
			}})
		}
		return nil
	})
	return out, err
}

func stringList(raw json.RawMessage) []string {
	var out []string
	_ = json.Unmarshal(raw, &out) //nolint:errcheck // a column this package wrote; an unreadable one shows nothing
	return out
}

// count is a nullable count, -1 for none.
func count(n int64, valid bool) int64 {
	if !valid {
		return -1
	}
	return n
}

// timeOf is a nullable time, the zero time for none.
func timeOf(t time.Time, valid bool) time.Time {
	if !valid {
		return time.Time{}
	}
	return t.UTC()
}
