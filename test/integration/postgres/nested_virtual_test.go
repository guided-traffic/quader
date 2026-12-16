//go:build integration

package postgres

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_REPO_018_TheQueriesReadTheEffectiveMembers runs every statement that RS-11 made read through nested virtual repositories
// against one nested fixture of the project it: npm-team (virtual) over npm-team-local, npm-all (virtual) over npm-team, npm-remote and
// npm-other-local; npm-solo (virtual) over npm-solo-local alone; deb-all over deb-team over deb-local; and the preset upstream/npmjs,
// listed by npm-proxy, which npm-proxy-all lists in turn.
func TestR_REPO_018_TheQueriesReadTheEffectiveMembers(t *testing.T) {
	st := getStack(t)
	_, _, admin := migrated(t, st)
	ctx := context.Background()
	qs := q.New(admin)
	f := newM2Fixture(t, admin)
	member := func(virtual int64, members ...int64) {
		t.Helper()
		for i, m := range members {
			mustExec(t, admin, "INSERT INTO quader.virtual_members (virtual_id, position, member_id) VALUES ($1, $2, $3)", virtual, i, m)
		}
	}
	version := func(id int64) int64 {
		return scalar[int64](t, admin, "SELECT config_version FROM quader.repositories WHERE id = $1", id)
	}

	local, remote, other := f.repo("npm-team-local", "npm", "local"), f.repo("npm-remote", "npm", "remote"), f.repo("npm-other-local", "npm", "local")
	solo := f.repo("npm-solo-local", "npm", "local")
	team, all, soloV := f.repo("npm-team", "npm", "virtual"), f.repo("npm-all", "npm", "virtual"), f.repo("npm-solo", "npm", "virtual")
	member(team, local)
	member(all, team, remote, other)
	member(soloV, solo)
	for _, id := range []int64{other, solo} {
		mustExec(t, admin, "INSERT INTO quader.namespace_claims (repo_id, pattern, source, scope) VALUES ($1, '@acme/*', 'manual', 'members')", id)
	}

	t.Run("R-REPO-048 MembershipsOfMember names every virtual repository that contains the member, with its effective members", func(t *testing.T) {
		rows, err := qs.MembershipsOfMember(ctx, local)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 2 || rows[0].VirtualID != team || rows[1].VirtualID != all {
			t.Fatalf("rows %+v, want npm-team and npm-all", rows)
		}
		inner, outer := rows[0], rows[1]
		if !slices.Equal(inner.Members, []int64{local}) || inner.HasRemote || len(inner.Nested) != 0 {
			t.Fatalf("npm-team: %+v", inner)
		}
		want := []int64{local, remote, other}
		slices.Sort(want)
		if !slices.Equal(outer.Members, want) || !outer.HasRemote || !slices.Equal(outer.Remotes, []int64{remote}) ||
			!slices.Equal(outer.Nested, []int64{team}) || !slices.Equal(outer.NestedVersions, []int64{version(team)}) || outer.VirtualVersion != version(all) {
			t.Fatalf("npm-all: %+v", outer)
		}
	})

	t.Run("R-REPO-023 ListOtherClaims counts a repository reached through a nested virtual repository as sharing one", func(t *testing.T) {
		rows, err := qs.ListOtherClaims(ctx, q.ListOtherClaimsParams{RepoID: local, Format: "npm"})
		if err != nil {
			t.Fatal(err)
		}
		shares := map[int64]bool{}
		for _, r := range rows {
			shares[r.RepoID] = r.SharesVirtual
			if !r.InVirtual {
				t.Errorf("claim of %d: the repository is not counted as a member", r.RepoID)
			}
		}
		if len(rows) != 2 || !shares[other] || shares[solo] {
			t.Fatalf("rows %+v, want npm-other-local sharing npm-all and npm-solo-local sharing nothing", rows)
		}
	})

	t.Run("R-REPO-018 LockRepositoriesByKeys takes the effective members of the saved repository's ancestors, unnamed", func(t *testing.T) {
		tx, err := admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		rows, err := q.New(tx).LockRepositoriesByKeys(ctx, q.LockRepositoriesByKeysParams{
			Self: team, UpstreamProject: "upstream", Project: "it", Keys: []string{"npm-team-local"}, UpstreamKeys: []string{},
		})
		if err != nil {
			t.Fatal(err)
		}
		named := map[int64]bool{}
		var ids []int64
		for _, r := range rows {
			named[r.ID] = r.Named
			ids = append(ids, r.ID)
		}
		want := []int64{local, remote, other}
		slices.Sort(want)
		if !slices.Equal(ids, want) || !named[local] || named[remote] || named[other] {
			t.Fatalf("rows %v named %v, want %v with npm-team-local named alone", ids, named, want)
		}
		// A save whose document names no repository sends no key list (nil, which the statement reads as NULL): the effective
		// members are still locked, and each says it is not named.
		rows, err = q.New(tx).LockRepositoriesByKeys(ctx, q.LockRepositoriesByKeysParams{Self: team, UpstreamProject: "upstream", Project: "it"})
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != len(want) || slices.ContainsFunc(rows, func(r q.LockRepositoriesByKeysRow) bool { return r.Named }) {
			t.Fatalf("rows %+v, want %v unnamed", rows, want)
		}
	})

	t.Run("R-DEB-026 DebVirtualsOfMember names the Debian virtual repositories that contain the member through nesting", func(t *testing.T) {
		f := f.at(t)
		dl, dt, dv := f.repo("deb-local", "deb", "local"), f.repo("deb-team", "deb", "virtual"), f.repo("deb-all", "deb", "virtual")
		member(dt, dl)
		member(dv, dt)
		got, err := qs.DebVirtualsOfMember(ctx, dl)
		if err != nil || !slices.Equal(got, []int64{dt, dv}) {
			t.Fatalf("DebVirtualsOfMember = %v %v, want %v", got, err, []int64{dt, dv})
		}
	})

	t.Run("R-REPO-073 listedBy counts the virtual repositories that reach a preset through nesting", func(t *testing.T) {
		f := f.at(t)
		tx, err := admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var npmjs int64
		if err := tx.QueryRow(ctx, "INSERT INTO quader.repositories (key, format, class, project_id) VALUES ('npmjs', 'npm', 'remote', "+
			"(SELECT id FROM quader.project WHERE key = 'upstream')) RETURNING id").Scan(&npmjs); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO quader.upstream_repository (repository_id, kind) VALUES ($1, 'preset')", npmjs); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		proxy, proxyAll := f.repo("npm-proxy", "npm", "virtual"), f.repo("npm-proxy-all", "npm", "virtual")
		member(proxy, npmjs)
		member(proxyAll, proxy)
		counts, err := qs.CountUpstreamListedBy(ctx, 3)
		if err != nil || len(counts) != 1 || counts[0].RepositoryID != npmjs || counts[0].ListedBy != 2 || counts[0].ListedByProjects != 1 ||
			!slices.Equal(counts[0].FirstNames, []string{"it/npm-proxy", "it/npm-proxy-all"}) {
			t.Fatalf("CountUpstreamListedBy = %+v %v", counts, err)
		}
		names, err := qs.UpstreamListedByNames(ctx, q.UpstreamListedByNamesParams{RepositoryID: npmjs, RowLimit: 10})
		if err != nil || len(names) != 2 || names[0].RepositoryKey != "npm-proxy" || names[1].RepositoryKey != "npm-proxy-all" {
			t.Fatalf("UpstreamListedByNames = %+v %v", names, err)
		}
	})
}
