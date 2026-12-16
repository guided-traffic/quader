//go:build integration

package backup

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub/corpus"
)

// upstreamPackage returns a plain package of the upstream's corpus with at least n versions.
func upstreamPackage(t testing.TB, n int) *corpus.Package {
	t.Helper()
	for _, p := range corpus.Default().Packages {
		if !strings.HasPrefix(p.Name, "@") && len(p.Versions) >= n && len(p.Versions) < 30 {
			return p
		}
	}
	t.Fatal("the corpus has no such package")
	return nil
}

func (e *fenv) remoteTarball(r *testenv.Replica, repo, name, version string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(r, http.MethodGet, npmPath(repo, name)+"/-/"+corpus.TarballFile(name, version), e.tokReader, nil)
}

// TestR_NPM_025_DocumentsValidatedBeforeTheRestoreAreNotCurrent: in a remote repository that refuses removed versions
// (npm.serveRemovedVersions false, R-NPM-026), a package document validated before system_state.restored_at counts as not
// current, so the first tarball request after a restore revalidates it and re-applies the removal marks (Q-NPM-13). The restored rows still list the version the upstream withdrew after the
// snapshot; the tarball is not served on that basis.
func TestR_NPM_025_DocumentsValidatedBeforeTheRestoreAreNotCurrent(t *testing.T) {
	e := newFormatsEnv(t)
	// Before the first replica starts, so that none holds the repository's settings from before.
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{npm}', '{"serveRemovedVersions": false}') WHERE key = $1`, repoNPMRemote)
	r := e.replica("web-1")
	p := upstreamPackage(t, 2)
	v := p.Versions[0].Version
	docs := func() int { return e.npm.Counts().Documents(p.Name) }

	if a := e.npmGet(r, repoNPMRemote, p.Name); a.Status != 200 {
		t.Fatalf("document: %d %.200s", a.Status, a.Body)
	}
	if a := e.remoteTarball(r, repoNPMRemote, p.Name, v); a.Status != 200 {
		t.Fatalf("tarball: %d", a.Status)
	}
	if docs() != 1 {
		t.Fatalf("%d upstream document requests, want 1", docs())
	}
	// The upstream drops the version after the snapshot. Inside the metadata period the cached document is current and
	// the cached tarball is served without a question.
	if err := e.npm.Drop(p.Name, v); err != nil {
		t.Fatal(err)
	}
	if a := e.remoteTarball(r, repoNPMRemote, p.Name, v); a.Status != 200 || docs() != 1 {
		t.Fatalf("before the restore: tarball %d, %d document requests; want a hit without a question", a.Status, docs())
	}

	// The restore finishes: restored_at (an RFC 3339 time, as the finishing transaction of R-BAK-021 step 9 writes it) is later
	// than every validated_at of the restored rows.
	time.Sleep(20 * time.Millisecond)
	e.st.Exec(`INSERT INTO system_state (key, value) VALUES ('restored_at', to_jsonb(to_char(now() AT TIME ZONE 'utc', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')))
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)

	a := e.remoteTarball(r, repoNPMRemote, p.Name, v)
	if a.Status != http.StatusNotFound {
		t.Errorf("tarball after the restore = %d (%d bytes), %d document requests, want 404 for the version the upstream withdrew", a.Status, len(a.Body), docs())
	}
	if docs() != 2 {
		t.Errorf("%d upstream document requests, want 2: the first request after the restore revalidates the document", docs())
	}
	// A version the upstream still has is served after one more revalidation at most.
	other := p.Versions[1].Version
	if a := e.remoteTarball(r, repoNPMRemote, p.Name, other); a.Status != 200 {
		t.Errorf("a version the upstream still serves = %d", a.Status)
	}
	if docs() != 2 {
		t.Errorf("%d document requests: the revalidated document is current again", docs())
	}
}

// purge runs the registered purger of a format the way the restore's step 7 does.
func (e *fenv) purge(r *testenv.Replica, format string) {
	e.t.Helper()
	for _, p := range fixup.Purgers() {
		if p.Name == format {
			if err := p.Purge(context.Background(), e.db, fixup.Env{ExcludeRemoteCaches: true, Items: r.App.Items()}); err != nil {
				e.t.Fatalf("purge %s: %v", format, err)
			}
			return
		}
	}
	e.t.Fatalf("no purger %q", format)
}

func (e *fenv) cacheEntries(repo string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM remote_cache_entries e JOIN repositories r ON r.id = e.repo_id WHERE r.key = $1`, repo)
}

func (e *fenv) allItems(repo string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.kind = 'file'`, repo)
}

// purgerRow is a format's row of the purger table (R-BAK-008): how the installation fills the format's remote and stores a package in
// its local repository, the rows the format derives from the cache beside the items and the cache entries, the table of its tombstones,
// and the upstream requests that show the first request after the purge fetches as on an empty remote.
type purgerRow struct {
	format, remote, local string
	// fill caches files of the remote through a client's requests and returns the cached package, whose rev_seq the removal raises.
	fill func(t *testing.T, r *testenv.Replica) (pkg string)
	// stored puts a package into the local repository and returns it and a check that the repository still serves it unchanged.
	stored func(t *testing.T, r *testenv.Replica) (pkg string, serves func(t *testing.T))
	// derived counts the format's rows derived from the cache, by table.
	derived func() map[string]int64
	// tombstones is the table of the format's tombstones, which belong to local repositories.
	tombstones string
	// refetch is the first request after the purge, and asks counts what it asks the upstream; it asks once more per request.
	refetch func(t *testing.T, r *testenv.Replica)
	asks    func() int64
	// requests is how many upstream requests refetch sends on an empty remote.
	requests int64
}

// TestR_BAK_008_EveryPurgerEmptiesTheRemoteCachesAndLeavesLocalRepositoriesAlone runs the registered purger of each format the
// installation holds a remote of, the way step 7 of a restore that left the remote caches out does: the remote's items, its cache
// entries and the rows the format derived from them are gone, the removal raised the cached package's rev_seq (it went through the
// storage hook), the local repository and its tombstones are untouched, a second purge finds nothing, and the first request afterwards
// fetches as on an empty remote. A format whose remote this installation holds adds a row.
func TestR_BAK_008_EveryPurgerEmptiesTheRemoteCachesAndLeavesLocalRepositoriesAlone(t *testing.T) {
	e := newFormatsEnv(t)
	r := e.replica("web-1")
	for _, row := range []purgerRow{e.npmPurger(), e.nugetPurger()} {
		t.Run(row.format, func(t *testing.T) {
			e := e.at(t)
			local, serves := row.stored(t, r)
			pkg := row.fill(t, r)
			derived := row.derived()
			for table, n := range derived {
				if n == 0 {
					t.Fatalf("%s holds no row of the remote before the purge", table)
				}
			}
			if e.allItems(row.remote) == 0 || e.cacheEntries(row.remote) == 0 {
				t.Fatalf("the remote cache is empty before the purge: %d items, %d entries", e.allItems(row.remote), e.cacheEntries(row.remote))
			}
			localRev, localItems := e.revSeq(row.local, local), e.allItems(row.local)
			tombstones := e.st.Number(`SELECT count(*) FROM ` + row.tombstones)
			rev, asks := e.revSeq(row.remote, pkg), row.asks()

			e.purge(r, row.format)

			if n, m := e.allItems(row.remote), e.cacheEntries(row.remote); n != 0 || m != 0 {
				t.Errorf("left after the purge: %d cached items, %d cache entries", n, m)
			}
			for table, n := range row.derived() {
				if n != 0 {
					t.Errorf("%s holds %d rows of the remote after the purge", table, n)
				}
			}
			if got := e.revSeq(row.remote, pkg); got <= rev {
				t.Errorf("rev_seq of the cached package %d -> %d: it must grow (the removal went through the storage hook)", rev, got)
			}
			t.Run("R-BAK-008 the local repository and its tombstones are left alone", func(t *testing.T) {
				e := e.at(t)
				if e.revSeq(row.local, local) != localRev || e.allItems(row.local) != localItems {
					t.Errorf("the local repository changed: rev_seq %d -> %d, items %d -> %d", localRev, e.revSeq(row.local, local), localItems, e.allItems(row.local))
				}
				if got := e.st.Number(`SELECT count(*) FROM ` + row.tombstones); got != tombstones {
					t.Errorf("%s %d -> %d: the purge wrote or removed one", row.tombstones, tombstones, got)
				}
				serves(t)
			})
			t.Run("R-BAK-008 the purge is repeatable", func(t *testing.T) {
				e := e.at(t)
				e.purge(r, row.format)
				if n := e.cacheEntries(row.remote); n != 0 {
					t.Errorf("%d cache entries after the second purge", n)
				}
			})
			t.Run("R-BAK-008 the first request afterwards fetches from the upstream as on an empty remote", func(t *testing.T) {
				row.refetch(t, r)
				if got := row.asks() - asks; got != row.requests {
					t.Errorf("%d upstream requests, want %d", got, row.requests)
				}
			})
		})
	}
}

// npmPurger is npm's row: a package document and a tarball of the remote, whose rows are npm_remote_packages and npm_remote_versions;
// the local package carries a tombstone the purge must leave.
func (e *fenv) npmPurger() purgerRow {
	p := upstreamPackage(e.t, 2)
	v := p.Versions[0].Version
	fetch := func(t *testing.T, r *testenv.Replica) {
		t.Helper()
		if a := e.npmGet(r, repoNPMRemote, p.Name); a.Status != 200 {
			t.Fatalf("document: %d", a.Status)
		}
		if a := e.remoteTarball(r, repoNPMRemote, p.Name, v); a.Status != 200 {
			t.Fatalf("tarball: %d", a.Status)
		}
	}
	return purgerRow{
		format: "npm", remote: repoNPMRemote, local: repoNPMLocal, tombstones: "npm_tombstones",
		stored: func(t *testing.T, r *testenv.Replica) (string, func(*testing.T)) {
			t.Helper()
			integrity := e.publish(r, repoNPMLocal, npmPkg{Name: acmeUI, Version: "1.0.0"})
			e.publish(r, repoNPMLocal, npmPkg{Name: acmeUI, Version: "1.1.0"})
			withheld := e.st.Text(`SELECT nv.integrity FROM npm_versions nv JOIN package_versions pv ON pv.id = nv.version_id WHERE pv.version = '1.1.0'`)
			if res := e.replay("npm.unpublish", e.unpublishEntry(repoNPMLocal, acmeUI, "1.1.0", withheld), time.Now()); res.Outcome != "applied" {
				t.Fatalf("withhold: %+v", res)
			}
			return acmeUI, func(t *testing.T) {
				if a := e.npmGet(r, repoNPMLocal, acmeUI+"/-/ui-1.0.0.tgz"); a.Status != 200 || integrityOf(a.Body) != integrity {
					t.Errorf("a local tarball after the purge = %d", a.Status)
				}
			}
		},
		fill: func(t *testing.T, r *testenv.Replica) string { fetch(t, r); return p.Name },
		derived: func() map[string]int64 {
			return map[string]int64{
				"npm_remote_packages": e.st.Number(`SELECT count(*) FROM npm_remote_packages`),
				// They cascade with the package rows.
				"npm_remote_versions": e.st.Number(`SELECT count(*) FROM npm_remote_versions`),
			}
		},
		refetch:  fetch,
		asks:     func() int64 { return int64(e.npm.Counts().Documents(p.Name) + e.npm.Counts().Tarballs(p.Name)) },
		requests: 2,
	}
}

// nugetPurger is NuGet's row: a version list and a .nupkg of the remote, whose rows are the nuget_version rows of origin cache; a remote
// cache purge writes no tombstone (R-NUGET-006).
func (e *fenv) nugetPurger() purgerRow {
	const id, version = "newtonsoft.json", "13.0.1"
	list := func(t *testing.T, r *testenv.Replica) {
		t.Helper()
		if a := e.nugetGet(r, repoNuGetOrg, "v3/flatcontainer/"+id+"/index.json"); a.Status != 200 {
			t.Fatalf("version list: %d %.200s", a.Status, a.Body)
		}
	}
	return purgerRow{
		format: "nuget", remote: repoNuGetOrg, local: repoNuGet, tombstones: "nuget_tombstone",
		stored: func(t *testing.T, r *testenv.Replica) (string, func(*testing.T)) {
			t.Helper()
			local := nupkg(t, "Acme.Widgets", "1.0.0", "Widgets")
			e.mustPushNuGet(r, local)
			return "acme.widgets", func(t *testing.T) {
				if a := e.nugetGet(r, repoNuGet, "v3/flatcontainer/acme.widgets/1.0.0/acme.widgets.1.0.0.nupkg"); a.Status != 200 || sha512hex(a.Body) != sha512hex(local) {
					t.Errorf("the local package after the purge = %d", a.Status)
				}
			}
		},
		fill: func(t *testing.T, r *testenv.Replica) string {
			list(t, r)
			if a := e.nugetGet(r, repoNuGetOrg, "v3/flatcontainer/"+id+"/"+version+"/"+id+"."+version+".nupkg"); a.Status != 200 {
				t.Fatalf("nupkg: %d", a.Status)
			}
			return id
		},
		derived: func() map[string]int64 {
			return map[string]int64{"nuget_version of origin cache": e.st.Number(`SELECT count(*) FROM nuget_version nv JOIN repositories r ON r.id = nv.repository_id
				WHERE r.key = $1 AND nv.origin = 'cache'`, repoNuGetOrg)}
		},
		refetch:  list,
		asks:     func() int64 { return int64(e.nug.Counts().VersionLists(id)) },
		requests: 1,
	}
}
