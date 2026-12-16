//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	npmdata "github.com/guided-traffic/quader/internal/formatdata/npm"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
)

// TestR_API_086_TheDescribeTaskNeverWritesOverWhatAnExtractorWritesMeanwhile: a version's mark is the lock of its derived rows
// (package_dependencies, and package_runtimes of R-VULN-038), so the task describe's entries and a format's extractor (here an npm
// version's description, which writes npm_versions and the rows in one transaction) meet in either order with the extractor's rows: the
// entry stopped between its source read and its write while the description runs, and the description held open while the entry runs.
// Two transactions of one Debian version, a package file each, end with the dependencies of both files. The steps meet where a session
// waits for a lock, which the test reads in pg_stat_activity, not at times. Integration in process against the stack's PostgreSQL, one
// database, rows of bytes; about five seconds, most of it the migrations.
func TestR_API_086_TheDescribeTaskNeverWritesOverWhatAnExtractorWritesMeanwhile(t *testing.T) {
	st := getStack(t)
	cfg, name, admin := migrated(t, st)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "it-dependents-race", meta.RoleWorker, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	f := newM2Fixture(t, admin)
	npmRepo, debRepo := f.repo("npm-race", "npm", "remote"), f.repo("deb-race", "deb", "local")
	ctx := context.Background()

	// version creates a package with one version and returns the version's id.
	version := func(repo int64, pkg string) int64 {
		t.Helper()
		pid := scalar[int64](t, admin, "INSERT INTO quader.packages (repo_id, name, display_name) VALUES ($1, $2, $2) RETURNING id", repo, pkg)
		return scalar[int64](t, admin, `INSERT INTO quader.package_versions (package_id, version, display_version, sort_key, prerelease)
			VALUES ($1, '1.0.0', '1.0.0', '1.0.0', false) RETURNING id`, pid)
	}
	// inTx runs fn in a transaction of db in the background. open is closed once fn has run; the transaction then stays open until held
	// is closed (nil: it commits at once). end receives its result.
	inTx := func(fn func(pgx.Tx) error, held <-chan struct{}) (open <-chan struct{}, end chan error) {
		o, e := make(chan struct{}), make(chan error, 1)
		go func() {
			e <- db.InTx(ctx, func(tx meta.Tx) error {
				ptx, _ := postgres.Unwrap(tx)
				if err := fn(ptx); err != nil {
					return err
				}
				close(o)
				if held != nil {
					<-held
				}
				return nil
			})
		}()
		return o, e
	}
	// waitsOrEnds returns once a session of the test's database waits for a lock or end has a result, which it puts back.
	waitsOrEnds := func(end chan error, what string) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case err := <-end:
				end <- err
				return
			default:
			}
			if scalar[bool](t, admin, "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = $1 AND wait_event_type = 'Lock')", name) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("%s neither ended nor waited for a lock", what)
	}
	must := func(end <-chan error, what string) {
		t.Helper()
		if err := <-end; err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}

	const manifest = `{"name":"m","version":"1.0.0","dependencies":{"a":"^1","b":"^2"},"peerDependencies":{"c":"*"},"engines":{"node":">=20"}}`
	// describe is the description of a cached npm version (describe.go): its npm_versions row and the rows of both tables.
	describe := func(vid int64) func(pgx.Tx) error {
		return func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `INSERT INTO quader.npm_versions (version_id, manifest, integrity, shasum, file_count, unpacked_size,
				has_install_script, has_shrinkwrap, publish_tag, published_at) VALUES ($1, $2, 'sha512-AA', repeat('0', 40), 1, 1, false, false, '', now())`,
				vid, manifest); err != nil {
				return err
			}
			qs := q.New(tx)
			if err := dependents.Put(ctx, qs, vid, npmdata.Dependencies([]byte(manifest))); err != nil {
				return err
			}
			return runtimes.Put(ctx, qs, vid, npmdata.Runtimes([]byte(manifest)))
		}
	}
	// entry runs one of the task's two entries over npm in the background. Its source reports the versions it read on read, then waits
	// until release is closed.
	entry := func(table string, read chan<- []int64, release <-chan struct{}) chan error {
		var run func() error
		if table == "package_dependencies" {
			e := dependents.Fill{DB: db, Sources: map[string]dependents.Source{
				"npm": func(ctx context.Context, qs *q.Queries, ids []int64) (map[int64][]dependents.Dependency, error) {
					out, err := npmdata.DependencySource(ctx, qs, ids)
					read <- ids
					<-release
					return out, err
				},
			}}
			run = func() error { _, _, _, err := e.QueueUndescribed(ctx, 0, 10, 0); return err }
		} else {
			e := runtimes.Fill{DB: db, Sources: map[string]runtimes.Source{
				"npm": func(ctx context.Context, qs *q.Queries, ids []int64) (map[int64][]runtimes.Need, error) {
					out, err := npmdata.RuntimeSource(ctx, qs, ids)
					read <- ids
					<-release
					return out, err
				},
			}}
			run = func() error { _, _, _, err := e.QueueUndescribed(ctx, 0, 10, 0); return err }
		}
		end := make(chan error, 1)
		go func() { end <- run() }()
		return end
	}
	// described requires the description's rows of both tables of the version, marked by the current extractors.
	described := func(vid int64) {
		t.Helper()
		for _, c := range []struct {
			table, reads string
			n, reader    int
		}{{"package_dependencies", "package_dependency_reads", 3, dependents.Reader}, {"package_runtimes", "package_runtime_reads", 1, runtimes.Reader}} {
			n := scalar[int](t, admin, "SELECT count(*) FROM quader."+c.table+" WHERE version_id = $1", vid)
			reader := scalar[int](t, admin, "SELECT COALESCE((SELECT reader FROM quader."+c.reads+" WHERE version_id = $1), 0)", vid)
			if n != c.n || reader != c.reader {
				t.Errorf("%s: %d rows marked by reader %d, want the description's %d marked by reader %d", c.table, n, reader, c.n, c.reader)
			}
		}
	}

	for _, table := range []string{"package_dependencies", "package_runtimes"} {
		t.Run("R-API-086 "+table+": a description that runs while the task is between its source read and its write keeps its rows", func(t *testing.T) {
			vid := version(npmRepo, "stopped-"+table)
			read, release := make(chan []int64, 1), make(chan struct{})
			task := entry(table, read, release)
			// The entry has read the version's source, which has no npm_versions row yet, and stops before it writes.
			if ids := <-read; len(ids) != 1 || ids[0] != vid {
				t.Fatalf("the task read %v, want [%d]", ids, vid)
			}
			_, desc := inTx(describe(vid), nil)
			waitsOrEnds(desc, "the description")
			close(release)
			must(task, "the task")
			must(desc, "the description")
			described(vid)
		})

		t.Run("R-API-086 "+table+": a description whose transaction is open when the task runs keeps its rows, and the task leaves it", func(t *testing.T) {
			vid := version(npmRepo, "open-"+table)
			held := make(chan struct{})
			open, desc := inTx(describe(vid), held)
			<-open
			read, release := make(chan []int64, 1), make(chan struct{})
			close(release)
			task := entry(table, read, release)
			waitsOrEnds(task, "the task")
			close(held)
			must(desc, "the description")
			must(task, "the task")
			select {
			case ids := <-read:
				t.Errorf("the task read the source of %v, want none: the version is the description's", ids)
			default:
			}
			described(vid)
		})
	}

	t.Run("R-API-086 two package files of one Debian version written at once leave the dependencies of both", func(t *testing.T) {
		f := f.at(t)
		vid := version(debRepo, "two-arch")
		// file writes a package file of the version and the version's rows, as a local publish's commit does.
		file := func(arch, depends string) func(pgx.Tx) error {
			blob := f.blob()
			return func(tx pgx.Tx) error {
				var item int64
				if err := tx.QueryRow(ctx, `INSERT INTO quader.items (repo_id, path, parent_path, kind, blob_sha256, size, version_id)
					VALUES ($1, $2, '', 'file', $3, 10, $4) RETURNING id`, debRepo, "two-arch_"+arch+".deb", blob, vid).Scan(&item); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `INSERT INTO quader.deb_binaries (item_id, repo_id, package, version, architecture, source, control)
					VALUES ($1, $2, 'two-arch', '1.0.0', $3, 'two-arch', $4)`, item, debRepo, arch,
					"Package: two-arch\nVersion: 1.0.0\nArchitecture: "+arch+"\nDepends: "+depends+"\n"); err != nil {
					return err
				}
				return dependents.PutFrom(ctx, q.New(tx), vid, debdata.DependencySource)
			}
		}
		held := make(chan struct{})
		open, first := inTx(file("amd64", "liba"), held)
		<-open
		_, second := inTx(file("arm64", "libb"), nil)
		waitsOrEnds(second, "the second file")
		close(held)
		must(first, "the first file")
		must(second, "the second file")
		got := scalar[string](t, admin, "SELECT string_agg(name, ',' ORDER BY name) FROM quader.package_dependencies WHERE version_id = $1", vid)
		if got != "liba,libb" {
			t.Errorf("the version depends on %q, want liba,libb", got)
		}
	})
}
