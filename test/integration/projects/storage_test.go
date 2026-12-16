//go:build integration

package projects

import (
	"context"
	"crypto/sha256"
	"fmt"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/test/integration/stack"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// seedBlob inserts a live blob of the size, keyed by the digest of its label; the triggers of migration 00003 count
// it into the physical totals.
func (f *fixture) seedBlob(label string, size int64) []byte {
	f.t.Helper()
	sum := sha256.Sum256([]byte(label))
	f.e.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES ($1, $2, $3, $4, $5)`,
		sum[:], make([]byte, 20), make([]byte, 16), make([]byte, 64), size)
	return sum[:]
}

// seedFile inserts a file item of the repository that references the blob; the triggers append the logical delta.
func (f *fixture) seedFile(project, repo, path string, sha []byte, size int64) {
	f.t.Helper()
	f.e.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size)
	          VALUES ($1, $2, '', 'file', $3, $4)`, f.repoID(project, repo), path, sha, size)
}

// fold runs the usage fold of a worker until the deltas are folded into the counters (R-STOR-003); a failure ends t, the caller's test.
func (f *fixture) fold(t testing.TB) {
	t.Helper()
	folder, err := blob.NewUsageFolder(blob.UsageFolderOptions{DB: f.a.DB, Interval: time.Hour, WatchdogTimeout: 30 * time.Second, CallTimeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	for {
		n, err := folder.Fold(context.Background())
		if err != nil {
			t.Fatalf("fold: %v", err)
		}
		if n < blob.UsageFoldBatch {
			break
		}
	}
	if left := f.e.Number("SELECT count(*) FROM storage_usage_deltas"); left != 0 {
		t.Fatalf("%d deltas left after the fold", left)
	}
}

// logical reads the figure a project is charged through the API as the person; a failure ends t, the caller's test.
func (f *fixture) logical(t testing.TB, person string, project string, hdr ...string) int64 {
	t.Helper()
	r := f.cl.Do(person, "GET", base+"/"+project, nil, hdr...)
	wantStatus(t, r, 200, "")
	v, ok := r.JSON(t)["logicalBytes"].(float64)
	if !ok {
		t.Fatalf("%s carries no logicalBytes: %s", project, r.Body)
	}
	return int64(v)
}

// physical is the size the object store keeps, from the maintained totals (the admin dashboard's figure).
func (f *fixture) physical() int64 {
	return f.e.Number("SELECT physical_bytes FROM storage_usage_totals")
}

// TestR_STOR_049_AProjectIsChargedTheLogicalSizeOfItsFiles is the acceptance criteria of R-STOR-049 over HTTP and the
// real triggers and fold: a project with two repositories counts a deduplicated blob in both, another project that
// holds the same content is charged in full, the physical figure stays one copy, and a move takes the figure along.
func TestR_STOR_049_AProjectIsChargedTheLogicalSizeOfItsFiles(t *testing.T) {
	f := newFixture(t)
	f.create(t, "web")
	f.create(t, "data")
	f.seedRepo("web", "libs", "active")
	f.seedRepo("web", "tools", "active")
	f.seedRepo("data", "sets", "active")
	big, small := f.seedBlob("big", 1000), f.seedBlob("small", 250)

	f.seedFile("web", "libs", "big.bin", big, 1000)
	f.seedFile("web", "libs", "small.bin", small, 250)
	f.seedFile("web", "tools", "big.bin", big, 1000) // the same blob, a second reference in the same project
	f.seedFile("data", "sets", "big.bin", big, 1000) // and in another project
	f.fold(t)

	t.Run("R-STOR-049 a blob that two repositories of a project reference counts in both, the physical figure keeps one copy", func(t *testing.T) {
		f := f.at(t)
		if got := f.logical(t, f.admin.Name, "web"); got != 2250 {
			t.Errorf("web is charged %d, want 1000 + 250 + 1000", got)
		}
		if got := f.physical(); got != 1250 {
			t.Errorf("the store keeps %d, want the two blobs once: 1250", got)
		}
	})
	t.Run("R-STOR-049 another project holding the same content is charged in full", func(t *testing.T) {
		f := f.at(t)
		if got := f.logical(t, f.admin.Name, "data"); got != 1000 {
			t.Errorf("data is charged %d, want 1000", got)
		}
		if web, data := f.logical(t, f.admin.Name, "web"), f.logical(t, f.admin.Name, "data"); web+data != 3250 || f.physical() != 1250 {
			t.Errorf("the figures add up to %d for a store of %d", web+data, f.physical())
		}
	})
	t.Run("R-STOR-049 the list carries the figure of every project", func(t *testing.T) {
		f := f.at(t)
		r := f.do(f.admin, "GET", base, nil)
		wantStatus(t, r, 200, "")
		got := map[string]float64{}
		for _, it := range r.JSON(t)["items"].([]any) {
			m := it.(map[string]any)
			got[fmt.Sprint(m["key"])], _ = m["logicalBytes"].(float64)
		}
		if got["web"] != 2250 || got["data"] != 1000 {
			t.Errorf("the list shows %v", got)
		}
	})
	t.Run("R-STOR-049 a member reads the figure of its project, another project stays 404; the auditor reads every project", func(t *testing.T) {
		f := f.at(t)
		added := f.member(t, "web", "user:bob", "reader")
		wantStatus(t, added, 201, "")
		epoch := fmt.Sprint(added.Epoch()) // the replica that answers has caught up with the membership (R-AUTHZ-032)
		if got := f.logical(t, f.bob.Name, "web", authz.HeaderMinEpoch, epoch); got != 2250 {
			t.Errorf("a member reads %d", got)
		}
		wantStatus(t, f.cl.Do(f.bob.Name, "GET", base+"/data", nil, authz.HeaderMinEpoch, epoch), 404, "")
		if got := f.logical(t, f.auditor.Name, "data"); got != 1000 {
			t.Errorf("the auditor reads %d", got)
		}
	})
	t.Run("R-STOR-049 a repository that moves takes its figure along, with no recount", func(t *testing.T) {
		f := f.at(t)
		wantStatus(t, f.do(f.admin, "POST", base+"/web/repositories/tools/move", map[string]any{"project": "data"}), 200, "")
		if web, data := f.logical(t, f.admin.Name, "web"), f.logical(t, f.admin.Name, "data"); web != 1250 || data != 2000 {
			t.Errorf("after the move web is charged %d and data %d, want 1250 and 2000", web, data)
		}
		f.fold(t)
		if web, data := f.logical(t, f.admin.Name, "web"), f.logical(t, f.admin.Name, "data"); web != 1250 || data != 2000 {
			t.Errorf("after a fold web is charged %d and data %d", web, data)
		}
	})
	t.Run("R-STOR-049 deleting a file in one project leaves the figure of the other, which holds the same content", func(t *testing.T) {
		f := f.at(t)
		f.e.Exec(`DELETE FROM items WHERE repo_id = $1`, f.repoID("data", "sets"))
		f.fold(t)
		if web, data := f.logical(t, f.admin.Name, "web"), f.logical(t, f.admin.Name, "data"); web != 1250 || data != 1000 {
			t.Errorf("web is charged %d and data %d, want 1250 and 1000", web, data)
		}
		if f.physical() != 1250 {
			t.Errorf("the blobs are still referenced: the store keeps %d", f.physical())
		}
	})
	t.Run("R-STOR-049 a project without a repository is charged nothing", func(t *testing.T) {
		f := f.at(t)
		f.create(t, "empty")
		if got := f.logical(t, f.admin.Name, "empty"); got != 0 {
			t.Errorf("an empty project is charged %d", got)
		}
	})
}

// overviewArtifacts reads the artifacts of GET /api/v1/system/overview from the replica, which counts once per cache period: each
// reading of a test asks a replica that has not counted yet. A failure ends t, the caller's test.
func (f *fixture) overviewArtifacts(t testing.TB, r *stack.Replica) (count, bytes, stored int64) {
	t.Helper()
	res := r.Do(f.admin.Name, "GET", "/api/v1/system/overview", nil)
	wantStatus(t, res, 200, "")
	doc := res.JSON(t)
	a, _ := doc["artifacts"].(map[string]any)
	s, _ := doc["storage"].(map[string]any)
	c, okC := a["count"].(float64)
	b, okB := a["bytes"].(float64)
	if !okC || !okB {
		t.Fatalf("the overview carries no artifacts: %s", res.Body)
	}
	st, _ := s["bytes"].(float64)
	return int64(c), int64(b), int64(st)
}

// listedSizes reads logicalBytes of every repository of the list at the path as the person, by <project>/<key>; a failure ends t,
// the subtest that asks.
func (f *fixture) listedSizes(t *testing.T, person stack.Person, path string, hdr ...string) map[string]int64 {
	t.Helper()
	r := f.cl.Do(person.Name, "GET", path, nil, hdr...)
	wantStatus(t, r, 200, "")
	out := map[string]int64{}
	for _, it := range r.JSON(t)["items"].([]any) {
		m := it.(map[string]any)
		v, ok := m["logicalBytes"].(float64)
		if !ok {
			t.Fatalf("%s/%s carries no logicalBytes: %s", m["project"], m["key"], r.Body)
		}
		out[fmt.Sprint(m["project"], "/", m["key"])] = int64(v)
	}
	return out
}

// TestR_REPO_012_TheListAndTheOverviewShowTheGrossSize: a repository of the list carries its gross size and the overview the
// installation's artifacts and their gross size, from the folded counters of the real triggers (R-STOR-003): a file that two
// repositories hold counts in both while the store keeps one copy, a deletion lowers the figures, a generic file is an artifact and an
// npm version is one whatever files it has.
func TestR_REPO_012_TheListAndTheOverviewShowTheGrossSize(t *testing.T) {
	f := newFixture(t)
	f.create(t, "web")
	f.create(t, "data")
	for _, repo := range []struct{ project, key, format string }{{"web", "libs", "npm"}, {"web", "tools", "npm"}, {"data", "files", "generic"}} {
		wantStatus(t, f.do(f.admin, "POST", base+"/"+repo.project+"/repositories",
			map[string]any{"key": repo.key, "class": "local", "format": repo.format}), 201, "")
	}
	beforeCount, beforeBytes, beforeStored := f.overviewArtifacts(t, f.a)

	big, small := f.seedBlob("gross-big", 1000), f.seedBlob("gross-small", 250)
	f.seedFile("web", "libs", "left-pad/-/left-pad-1.0.0.tgz", big, 1000)
	f.seedFile("web", "libs", "left-pad/-/left-pad-1.1.0.tgz", small, 250)
	f.seedFile("web", "tools", "left-pad/-/left-pad-1.0.0.tgz", big, 1000) // the same blob in a second repository
	f.seedFile("data", "files", "setup.bin", big, 1000)                    // and in a third, of another project
	f.seedFile("data", "files", "notes.txt", small, 250)
	// left-pad holds two live versions in libs and one in the trash: two artifacts, whatever their files.
	f.e.Exec(`INSERT INTO packages (repo_id, name, display_name) VALUES ($1, 'left-pad', 'left-pad')`, f.repoID("web", "libs"))
	versions := []string{"1.0.0", "1.1.0", "0.9.0"}
	keys, pre := testenv.VersionKeys(f.t, "npm", versions)
	f.e.Exec(`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease, trashed_at)
	          SELECT p.id, v.version, v.version, v.sort_key, v.prerelease, CASE WHEN v.version = '0.9.0' THEN now() END
	            FROM packages p, unnest($2::text[], $3::bytea[], $4::boolean[]) v(version, sort_key, prerelease)
	           WHERE p.repo_id = $1`, f.repoID("web", "libs"), versions, keys, pre)
	f.fold(t)

	t.Run("R-REPO-012 each repository carries its gross size: the blob both hold counts in each", func(t *testing.T) {
		f := f.at(t)
		got := f.listedSizes(t, f.admin, "/api/v1/repositories")
		if got["web/libs"] != 1250 || got["web/tools"] != 1000 || got["data/files"] != 1250 {
			t.Errorf("the list of every project shows %v", got)
		}
		if in := f.listedSizes(t, f.admin, base+"/web/repositories"); in["web/libs"] != 1250 || in["web/tools"] != 1000 {
			t.Errorf("the project's list shows %v", in)
		}
	})
	t.Run("R-REPO-012 a reader of the project reads the sizes of the repositories it sees", func(t *testing.T) {
		f := f.at(t)
		added := f.member(t, "web", "user:bob", "reader")
		wantStatus(t, added, 201, "")
		got := f.listedSizes(t, f.bob, base+"/web/repositories", authz.HeaderMinEpoch, fmt.Sprint(added.Epoch()))
		if got["web/libs"] != 1250 || got["web/tools"] != 1000 {
			t.Errorf("bob reads %v", got)
		}
	})
	t.Run("R-OPS-004 the overview counts the versions and the generic files, gross, beside the deduplicated store", func(t *testing.T) {
		f := f.at(t)
		count, bytes, stored := f.overviewArtifacts(t, f.b)
		if count-beforeCount != 2+2 {
			t.Errorf("the artifacts grew by %d, want the two live versions of left-pad and the two generic files", count-beforeCount)
		}
		if bytes-beforeBytes != 1250+1000+1250 || stored-beforeStored != 1250 {
			t.Errorf("the gross size grew by %d and the stored by %d, want 3500 and 1250", bytes-beforeBytes, stored-beforeStored)
		}
	})
	t.Run("R-REPO-012 R-OPS-004 a deletion lowers the figures, and the other holders of the content keep theirs", func(t *testing.T) {
		f := f.at(t)
		f.e.Exec(`DELETE FROM items WHERE repo_id = $1 AND path = 'setup.bin'`, f.repoID("data", "files"))
		f.fold(t)
		got := f.listedSizes(t, f.admin, "/api/v1/repositories")
		if got["data/files"] != 250 || got["web/libs"] != 1250 || got["web/tools"] != 1000 {
			t.Errorf("after the deletion the list shows %v", got)
		}
		count, bytes, stored := f.overviewArtifacts(t, f.e.NewReplica("web-c", stack.Options{}))
		if count-beforeCount != 2+1 || bytes-beforeBytes != 1250+1000+250 || stored-beforeStored != 1250 {
			t.Errorf("after the deletion the overview grew by %d artifacts, %d bytes gross and %d stored", count-beforeCount,
				bytes-beforeBytes, stored-beforeStored)
		}
	})
}

// projectFigures reads the repository count and the gross size of the project as the person, from the list and from the read;
// t, the subtest that asks, fails unless both answer the same.
func (f *fixture) projectFigures(t *testing.T, person stack.Person, project string, hdr ...string) (repos, bytes int64) {
	t.Helper()
	read := f.cl.Do(person.Name, "GET", base+"/"+project, nil, hdr...)
	wantStatus(t, read, 200, "")
	doc := read.JSON(t)
	list := f.cl.Do(person.Name, "GET", base, nil, hdr...)
	wantStatus(t, list, 200, "")
	for _, it := range list.Items(t) {
		if it["key"] == project && (it["repositories"] != doc["repositories"] || it["logicalBytes"] != doc["logicalBytes"]) {
			t.Fatalf("the list counts %v repositories of %v bytes, the read %v of %v", it["repositories"], it["logicalBytes"],
				doc["repositories"], doc["logicalBytes"])
		}
	}
	r, okR := doc["repositories"].(float64)
	b, okB := doc["logicalBytes"].(float64)
	if !okR || !okB {
		t.Fatalf("%s carries no figures: %s", project, read.Body)
	}
	return int64(r), int64(b)
}

// TestR_STOR_049_AProjectsFiguresCountWhatTheCallerReads: a public project with a public, an internal and a private repository
// counts for each caller the repositories its list of the project shows, and their gross size (Q-STOR-545): an anonymous
// caller the public one, a signed-in user who is no member the public and the internal one, a member and a holder of
// projects:read all three. The figures equal the sum of the caller's list of the project's repositories.
func TestR_STOR_049_AProjectsFiguresCountWhatTheCallerReads(t *testing.T) {
	f := newFixture(t)
	f.create(t, "pub", map[string]any{"visibility": "public"})
	sizes := map[string]int64{"npm-open": 1000, "npm-team": 200, "npm-closed": 30}
	for key, level := range map[string]string{"npm-open": "public", "npm-team": "internal", "npm-closed": "private"} {
		wantStatus(t, f.repo("pub", key, level, ""), 201, "")
		f.seedFile("pub", key, "a.tgz", f.seedBlob("caller-"+key, sizes[key]), sizes[key])
	}
	f.fold(t)
	added := f.member(t, "pub", "user:alice", "reader")
	wantStatus(t, added, 201, "")
	minEpoch := []string{authz.HeaderMinEpoch, fmt.Sprint(added.Epoch())}
	// An anonymous request cannot name an epoch (R-AUTHZ-032), so it decides on the index its replica holds, and a replica that
	// did not create a repository holds it only once the change log or its next build brought it. Every replica is brought to
	// the member's epoch first, by an authenticated read that names it: the build that read waits for is one snapshot taken after
	// the repositories were created (R-AUTHZ-028), so the anonymous case reads them on whichever replica answers.
	for _, r := range f.cl.Replicas {
		wantStatus(t, r.Do(f.admin.Name, "GET", base+"/pub", nil, minEpoch...), 200, "")
	}

	for _, c := range []struct {
		name         string
		person       stack.Person
		repos, bytes int64
	}{
		{"an anonymous caller counts the public repository", stack.Person{}, 1, 1000},
		{"a signed-in user who is no member counts the public and the internal one", f.bob, 2, 1200},
		{"a member counts every repository", f.alice, 3, 1230},
		{"the auditor, a holder of projects:read, counts every repository", f.auditor, 3, 1230},
		{"the admin counts every repository", f.admin, 3, 1230},
	} {
		t.Run("R-STOR-049 "+c.name, func(t *testing.T) {
			f := f.at(t)
			hdr := minEpoch
			if c.person.Name == "" {
				hdr = nil // the minimum epoch applies to an authenticated caller only
			}
			repos, bytes := f.projectFigures(t, c.person, "pub", hdr...)
			if repos != c.repos || bytes != c.bytes {
				t.Errorf("counts %d repositories of %d bytes, want %d of %d", repos, bytes, c.repos, c.bytes)
			}
			var listed int64
			for _, b := range f.listedSizes(t, c.person, base+"/pub/repositories", hdr...) {
				listed += b
			}
			if listed != bytes {
				t.Errorf("the caller's list of the repositories adds up to %d, the project's figure is %d", listed, bytes)
			}
		})
	}
}
