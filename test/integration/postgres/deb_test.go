//go:build integration

package postgres

import (
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

var debTables = []string{
	"deb_suites", "deb_binaries", "deb_coordinates", "deb_index_sums", "deb_generations",
	"deb_remote_releases", "deb_remote_files", "deb_remote_indexes", "deb_remote_entries", "deb_remote_coordinates", "deb_remote_floors",
}

// TestDebMigrations checks 00060_deb and 00062_deb_remote against the migrated schema (R-DEB-008, R-DEB-023, R-BAK-004, R-HA-018) and
// the serve-facts kinds the item lookup reads from them (R-DEB-022, R-DEB-032, Q-ARCH-381).
func TestDebMigrations(t *testing.T) {
	st := getStack(t)
	_, _, admin := migrated(t, st)
	f := newM2Fixture(t, admin)
	hash := func(b byte) []byte { return []byte(strings.Repeat(string([]byte{b}), 32)) }

	t.Run("R-BAK-004 every Debian table exists and is a data table", func(t *testing.T) {
		for _, name := range debTables {
			if got, ok := tables.Lookup(name); !ok || got.Class != tables.Data {
				t.Errorf("%s registered as %+v (%v), want data", name, got, ok)
			}
			if !scalar[bool](t, admin, "SELECT to_regclass($1) IS NOT NULL", schemaName+"."+name) {
				t.Errorf("table %s is not created by the migrations", name)
			}
		}
	})

	t.Run("the sequence numbers of a suite are revision columns (R-ARCH-009)", func(t *testing.T) {
		if !meta.IsRevisionColumn("deb_suites", "change_seq") || !meta.IsRevisionColumn("deb_suites", "built_seq") {
			t.Error("deb_suites.change_seq and built_seq are not registered revision columns")
		}
		missing, err := postgres.CheckRevisionColumns(context.Background(), admin, schemaName, meta.DefaultRevisionRegistry())
		if err != nil || len(missing) != 0 {
			t.Errorf("revision columns: %v, %v", missing, err)
		}
	})

	t.Run("R-HA-018 the Debian steps are expand steps", func(t *testing.T) {
		steps, err := postgres.EmbeddedSteps()
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, s := range steps {
			if strings.Contains(s.Name, "_deb") {
				got[s.Name] = s.Phase
			}
		}
		for _, name := range []string{"00060_deb", "00061_deb_signing_keys", "00062_deb_remote"} {
			if got[name] != "expand" {
				t.Errorf("%s: phase %q, want expand", name, got[name])
			}
		}
	})

	t.Run("suites, coordinates and generations hang together (R-DEB-008)", func(t *testing.T) {
		f := f.at(t)
		repo := f.repo("deb-local", "deb", "local")
		mustExec(t, admin, `INSERT INTO quader.deb_suites (repo_id, suite) VALUES ($1, 'stable')`, repo)
		if scalar[int64](t, admin, `SELECT change_seq FROM quader.deb_suites WHERE repo_id = $1`, repo) != 1 ||
			scalar[string](t, admin, `SELECT state FROM quader.deb_suites WHERE repo_id = $1`, repo) != "pending" {
			t.Error("a new suite starts at change_seq 1, pending")
		}
		wantState(t, admin, "23514", `INSERT INTO quader.deb_suites (repo_id, suite) VALUES ($1, 'Stable')`, repo)
		wantState(t, admin, "23514", `INSERT INTO quader.deb_suites (repo_id, suite, state) VALUES ($1, 'x1', 'broken')`, repo)
		wantState(t, admin, "23505", `INSERT INTO quader.deb_suites (repo_id, suite) VALUES ($1, 'stable')`, repo)

		item := f.item(repo, "pool/h/hello/hello_2.10-3_amd64.deb", f.blob())
		const bin = `INSERT INTO quader.deb_binaries (item_id, repo_id, package, version, architecture, source, control) VALUES ($1, $2, 'hello', '2.10-3', 'amd64', 'hello', 'Package: hello')`
		mustExec(t, admin, bin, item, repo)
		other := f.item(repo, "pool/h/hello/hello_2.10-3_amd64_x.deb", f.blob())
		wantState(t, admin, "23505", bin, other, repo)
		// The row of a file a remote cached names its item, and so stands beside another of the same package, version and architecture.
		const cached = `INSERT INTO quader.deb_binaries (item_id, repo_id, cached_item, package, version, architecture, source, control) VALUES ($1, $2, $3, 'hello', '2.10-3', 'amd64', 'hello', 'Package: hello')`
		wantState(t, admin, "23514", cached, other, repo, item)
		mustExec(t, admin, cached, other, repo, other)
		mustExec(t, admin, `DELETE FROM quader.deb_binaries WHERE item_id = $1`, other)
		wantState(t, admin, "23514", `INSERT INTO quader.deb_binaries (item_id, repo_id, package, version, architecture, source, control) VALUES ($1, $2, 'p', '1', 'all', 'p', repeat('a', 1048577))`, other, repo)

		const coord = `INSERT INTO quader.deb_coordinates (item_id, repo_id, suite, component) VALUES ($1, $2, $3, $4)`
		mustExec(t, admin, coord, item, repo, "stable", "main")
		wantState(t, admin, "23505", coord, item, repo, "stable", "main")
		wantState(t, admin, "23503", coord, item, repo, "testing", "main")
		wantState(t, admin, "23514", coord, item, repo, "stable", "Main")

		const gen = `INSERT INTO quader.deb_generations (repo_id, suite, generation, built_seq, files, signed_by) VALUES ($1, 'stable', $2, 1, '{"main/binary-amd64/Packages.gz": "ab"}', ARRAY['3F2A']::text[])`
		mustExec(t, admin, gen, repo, 1)
		wantState(t, admin, "23505", gen, repo, 1)

		// A suite goes with its coordinates and generations. A binary does not follow its item (migration 00063): the item store deletes the
		// item first and the format's removal hook, which needs the row, deletes the binary.
		mustExec(t, admin, `DELETE FROM quader.deb_suites WHERE repo_id = $1`, repo)
		if n := f.count("deb_coordinates", "repo_id = $1", repo) + f.count("deb_generations", "repo_id = $1", repo); n != 0 {
			t.Errorf("%d rows of a deleted suite", n)
		}
		mustExec(t, admin, `DELETE FROM quader.items WHERE id = $1`, item)
		if n := f.count("deb_binaries", "repo_id = $1", repo); n != 1 {
			t.Errorf("%d binaries after the deletion of one item, want the row to outlive it for the removal hook", n)
		}
	})

	t.Run("release documents, parsed indexes and their entries (R-DEB-023)", func(t *testing.T) {
		f := f.at(t)
		repo := f.repo("deb-remote", "deb", "remote")
		const rel = `INSERT INTO quader.deb_remote_releases (repo_id, dir, document, sha256, release_date) VALUES ($1, $2, $3, $4, $5)`
		mustExec(t, admin, rel, repo, "dists/bookworm", "InRelease", hash(1), "2026-11-08T10:00:00Z")
		wantState(t, admin, "23505", rel, repo, "dists/bookworm", "InRelease", hash(2), "2026-11-08T10:00:00Z")
		// An absent record has neither a digest nor a date, every other document has both.
		mustExec(t, admin, `INSERT INTO quader.deb_remote_releases (repo_id, dir, document) VALUES ($1, 'dists/testing', 'absent')`, repo)
		wantState(t, admin, "23514", rel, repo, "dists/testing2", "absent", hash(1), "2026-11-08T10:00:00Z")
		wantState(t, admin, "23514", `INSERT INTO quader.deb_remote_releases (repo_id, dir, document) VALUES ($1, 'dists/x', 'InRelease')`, repo)
		wantState(t, admin, "23514", rel, repo, "dists/x", "Packages", hash(1), "2026-11-08T10:00:00Z")
		wantState(t, admin, "23514", rel, repo, "dists/x", "InRelease", []byte{1}, "2026-11-08T10:00:00Z")

		mustExec(t, admin, `INSERT INTO quader.deb_remote_indexes (repo_id, dir, path, sha256, entries, generation, last_generation) VALUES ($1, 'dists/bookworm', 'main/binary-amd64/Packages', $2, 1, 1, 1)`, repo, hash(3))
		const ent = `INSERT INTO quader.deb_remote_entries (repo_id, dir, index_path, generation, package, version, architecture, path, sha256, size)
			VALUES ($1, 'dists/bookworm', $2, 1, 'hello', '2.10-3', 'amd64', 'pool/main/h/hello/hello_2.10-3_amd64.deb', $3, $4)`
		mustExec(t, admin, ent, repo, "main/binary-amd64/Packages", hash(4), 56000)
		wantState(t, admin, "23503", ent, repo, "main/binary-arm64/Packages", hash(4), 56000)
		wantState(t, admin, "23514", ent, repo, "main/binary-amd64/Packages", hash(4), -1)
		wantState(t, admin, "23514", ent, repo, "main/binary-amd64/Packages", []byte{4}, 1)
		// Replacing an index drops its entries (deleting the index row cascades).
		mustExec(t, admin, `DELETE FROM quader.deb_remote_indexes WHERE repo_id = $1`, repo)
		if n := f.count("deb_remote_entries", "repo_id = $1", repo); n != 0 {
			t.Errorf("%d entries of a deleted index", n)
		}
	})

	t.Run("R-DEB-019 a directory's floor belongs to one address, only rises for it and goes with its repository", func(t *testing.T) {
		f := f.at(t)
		qs := q.New(admin)
		repo := f.repo("deb-floors", "deb", "remote")
		const first, second = "https://a.example/debian/", "https://b.example/debian/"
		floor := func(address string) string {
			t.Helper()
			got, err := qs.DebRemoteFloor(context.Background(), q.DebRemoteFloorParams{RepoID: repo, Dir: "dists/stable", Upstream: address})
			if err != nil {
				t.Fatal(err)
			}
			if !got.HasFloor {
				return ""
			}
			return got.FloorDate[:10]
		}
		if got := floor(first); got != "" {
			t.Errorf("a directory without a verified release has the floor %s", got)
		}
		for _, step := range []struct{ address, other, date, want string }{
			{first, second, "2026-11-08", "2026-11-08"},
			{first, second, "2026-11-07", "2026-11-08"},
			{first, second, "2026-11-09", "2026-11-09"},
			{second, first, "2026-11-05", "2026-11-05"}, // another address starts anew, and the one before has none
			{second, first, "2026-11-04", "2026-11-05"},
		} {
			if err := qs.DebRemoteRaiseFloor(context.Background(), q.DebRemoteRaiseFloorParams{
				RepoID: repo, Dir: "dists/stable", Upstream: step.address, ReleaseDate: step.date + "T10:00:00Z",
			}); err != nil {
				t.Fatal(err)
			}
			if got, other := floor(step.address), floor(step.other); got != step.want || other != "" {
				t.Errorf("after a release of %s from %s its floor is %q, want %s; the other address's %q, want none", step.date, step.address, got, step.want, other)
			}
		}
		mustExec(t, admin, `DELETE FROM quader.repositories WHERE id = $1`, repo)
		if n := f.count("deb_remote_floors", "repo_id = $1", repo); n != 0 {
			t.Errorf("%d floors of a deleted repository", n)
		}
	})

	t.Run("the item lookup reads whether a suite's index files are withheld and the newest parsed digest of a remote path (R-DEB-022, R-DEB-023, R-DEB-032)", func(t *testing.T) {
		f := f.at(t)
		qs := q.New(admin)
		local := f.repo("deb-facts-local", "deb", "local")
		path := "pool/h/hello/hello_2.10-3_amd64.deb"
		f.item(local, path, f.blob())
		lookup := func(repo int64, kind, p string) q.GetLiveItemRow {
			t.Helper()
			rows, err := qs.GetLiveItem(context.Background(), q.GetLiveItemParams{FactsKind: kind, FactsPackage: "hello", RepoID: repo, Path: p})
			if err != nil || len(rows) != 1 {
				t.Fatalf("GetLiveItem(%s, %s): %d rows, %v", kind, p, len(rows), err)
			}
			return rows[0]
		}
		index := "dists/hello/InRelease" // the facts' package is the unit
		f.item(local, index, f.blob())
		if r := lookup(local, "index_unit", index); r.FactKind != "index_unit" || r.FactTombstoned {
			t.Errorf("without a hold: kind %q, withheld %v", r.FactKind, r.FactTombstoned)
		}
		mustExec(t, admin, `INSERT INTO quader.index_holds (repo_id, unit) VALUES ($1, 'hello')`, local)
		if r := lookup(local, "index_unit", index); !r.FactTombstoned {
			t.Error("a withheld unit is not read")
		}
		if r := lookup(local, "npm_local", index); r.FactTombstoned {
			t.Error("another kind read the hold")
		}
		mustExec(t, admin, `UPDATE quader.index_holds SET unit = 'other' WHERE repo_id = $1`, local)
		if r := lookup(local, "index_unit", index); r.FactTombstoned {
			t.Error("the hold of another unit is read")
		}

		remote := f.repo("deb-facts-remote", "deb", "remote")
		f.item(remote, path, f.blob())
		if r := lookup(remote, "deb_remote", path); r.FactKind != "deb_remote" || r.FactDebRemoteKnown {
			t.Errorf("no parsed index: kind %q, known %v", r.FactKind, r.FactDebRemoteKnown)
		}
		for i, idx := range []string{"main/binary-amd64/Packages", "updates/binary-amd64/Packages"} {
			mustExec(t, admin, `INSERT INTO quader.deb_remote_indexes (repo_id, dir, path, sha256, entries, parsed_at, generation, last_generation) VALUES ($1, 'dists/bookworm', $2, $3, 1, now() - make_interval(mins => $4), 1, 1)`,
				remote, idx, hash(byte(10+i)), 10-5*i)
			mustExec(t, admin, `INSERT INTO quader.deb_remote_entries (repo_id, dir, index_path, generation, package, version, architecture, path, sha256, size)
				VALUES ($1, 'dists/bookworm', $2, 1, 'hello', '2.10-3', 'amd64', $3, $4, $5)`, remote, idx, path, hash(byte(20+i)), 1000+i)
		}
		r := lookup(remote, "deb_remote", path)
		if !r.FactDebRemoteKnown || r.FactDebRemoteSize != 1001 || string(r.FactDebRemoteSha256) != string(hash(21)) {
			t.Errorf("the newest parsed index decides: known %v, size %d, sha256 %x", r.FactDebRemoteKnown, r.FactDebRemoteSize, r.FactDebRemoteSha256)
		}
		// A row of a generation that is not its index's live one (a parse still writing it, Q-DEB-175) is not read.
		mustExec(t, admin, `INSERT INTO quader.deb_remote_entries (repo_id, dir, index_path, generation, package, version, architecture, path, sha256, size)
			VALUES ($1, 'dists/bookworm', 'updates/binary-amd64/Packages', 2, 'hello', '2.10-4', 'amd64', $2, $3, 2000)`, remote, path, hash(30))
		if r := lookup(remote, "deb_remote", path); r.FactDebRemoteSize != 1001 {
			t.Errorf("the lookup read a pending generation's row: size %d", r.FactDebRemoteSize)
		}
		if r := lookup(remote, "", path); r.FactKind != "" || r.FactDebRemoteKnown {
			t.Errorf("a lookup without a kind read Debian rows: %q %v", r.FactKind, r.FactDebRemoteKnown)
		}
	})
}
