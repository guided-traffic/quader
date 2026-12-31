//go:build integration

package postgres

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// rpmSums lists the roots' sums, as they are kept and as their live rows add up, one line a root.
const (
	rpmSums = `SELECT coalesce(string_agg(concat_ws(' ', r.key, o.root, o.packages, o.primary_bytes, o.filelists_bytes, o.other_bytes, o.kept_bytes,
			o.primary_frame_bytes, o.filelists_frame_bytes, o.other_frame_bytes), E'\n' ORDER BY r.key, o.root), '')
		FROM quader.rpm_roots o JOIN quader.repositories r ON r.id = o.repo_id WHERE o.packages > 0`
	rpmLive = `SELECT coalesce(string_agg(line, E'\n' ORDER BY key, root), '') FROM (
			SELECT r.key, p.root, concat_ws(' ', r.key, p.root, count(*), sum(p.primary_bytes), sum(p.filelists_bytes), sum(p.other_bytes), sum(p.kept_bytes),
				sum(octet_length(p.primary_xml)), sum(octet_length(p.filelists_xml)), sum(octet_length(p.other_xml))) AS line
			FROM quader.rpm_packages p JOIN quader.repositories r ON r.id = p.repo_id WHERE p.state = 'live' GROUP BY r.key, p.root) s`
)

// TestR_RPM_012_TheSumsOfARoot: a root's row keeps the sums of its live packages. The step that adds them fills them for packages stored
// before it, a trashed one left out, and after the step that moves the triggers to the commit every statement keeps them: one that
// writes, trashes, moves or removes packages of several roots, the cascade of an item's and of a repository's deletion included. Each
// package raises the marks of the roots it comes to and leaves, a write that changes no listing raises none, and two transactions that
// open the same root both count. A build reads the packages it lists in pages (rpmPages). The steps run a second time on a clone that
// lost its columns; a dozen rows of a few bytes, under a second.
func TestR_RPM_012_TheSumsOfARoot(t *testing.T) {
	st := getStack(t)
	_, name, admin := migrated(t, st)
	f := newM2Fixture(t, admin)
	local, other := f.repo("rpm-a", "rpm", "local"), f.repo("rpm-b", "rpm", "local")
	blob := f.blob()
	put := func(c *pgx.Conn, columns, values string, repo int64, root, pkg string) {
		t.Helper()
		path := strings.TrimPrefix(root+"/"+pkg+".rpm", "/")
		item := f.item(repo, path, blob)
		mustExec(t, c, `INSERT INTO quader.rpm_packages (item_id, repo_id, version_id, path, root, name, evr, arch, nevra, source, sha256, size,
				primary_xml, filelists_xml, other_xml`+columns+`)
			VALUES ($1, $2, 1, $3, $4, $5, '1.0-1', 'noarch', $5 || '-0:1.0-1.noarch', false, $6, 9,
				convert_to(repeat('p', length($5)), 'UTF8'), convert_to(repeat('f', 2 * length($5)), 'UTF8'), convert_to(repeat('o', 3 * length($5)), 'UTF8')`+values+`)`,
			item, repo, path, root, pkg, blob)
	}
	holds := func(after string) {
		t.Helper()
		if kept, live := scalar[string](t, admin, rpmSums), scalar[string](t, admin, rpmLive); kept != live || kept == "" {
			t.Errorf("after %s the roots keep\n%s\ntheir live packages are\n%s", after, kept, live)
		}
	}

	// The step, on packages stored without sizes.
	const sizes = `DROP COLUMN primary_bytes, DROP COLUMN filelists_bytes, DROP COLUMN other_bytes, DROP COLUMN kept_bytes`
	mustExec(t, admin, "SET search_path TO quader")
	for _, sql := range []string{
		`DROP TRIGGER rpm_packages_settle ON rpm_packages`, `DROP TRIGGER rpm_packages_settle_upd ON rpm_packages`,
		`DROP TRIGGER rpm_root_files_mark ON rpm_root_files`, `DROP FUNCTION rpm_packages_settle()`, `DROP FUNCTION rpm_roots_settle()`,
	} {
		mustExec(t, admin, sql)
	}
	mustExec(t, admin, `ALTER TABLE quader.rpm_packages `+sizes)
	mustExec(t, admin, `ALTER TABLE quader.rpm_roots `+sizes+`, DROP COLUMN packages, DROP COLUMN primary_frame_bytes, DROP COLUMN filelists_frame_bytes, DROP COLUMN other_frame_bytes`)
	for _, p := range []struct {
		repo      int64
		root, pkg string
	}{{local, "", "top"}, {local, "el10/x86_64", "hello"}, {local, "el10/x86_64", "tool"}, {local, "el10/x86_64", "gone"}, {other, "el10/x86_64", "hello"}} {
		put(admin, "", "", p.repo, p.root, p.pkg)
	}
	mustExec(t, admin, `UPDATE quader.rpm_packages SET state = 'trashed' WHERE name = 'gone'`)
	mustExec(t, admin, `INSERT INTO quader.rpm_roots (repo_id, root) SELECT DISTINCT repo_id, root FROM quader.rpm_packages`)
	step := func(name string) {
		t.Helper()
		steps, err := fs.Glob(postgres.EmbeddedFS(), "*_"+name+".sql")
		if err != nil || len(steps) != 1 {
			t.Fatalf("the step: %v, %v", steps, err)
		}
		body, err := fs.ReadFile(postgres.EmbeddedFS(), steps[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := admin.PgConn().Exec(context.Background(), string(body)).ReadAll(); err != nil {
			t.Fatalf("%s: %v", steps[0], err)
		}
	}
	// The triggers the steps find, in place of those of the last one: they know no sums and raise nothing.
	for _, sql := range []string{
		`CREATE FUNCTION rpm_roots_mark_insert() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RETURN NULL; END'`,
		`CREATE FUNCTION rpm_roots_mark_update() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RETURN NULL; END'`,
		`CREATE FUNCTION rpm_roots_mark_delete() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RETURN NULL; END'`,
		`CREATE TRIGGER rpm_packages_mark_ins AFTER INSERT ON rpm_packages
			REFERENCING NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION rpm_roots_mark_insert()`,
		`CREATE TRIGGER rpm_packages_mark_upd AFTER UPDATE ON rpm_packages
			REFERENCING OLD TABLE AS old_rows NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION rpm_roots_mark_update()`,
		`CREATE TRIGGER rpm_packages_mark_del AFTER DELETE ON rpm_packages
			REFERENCING OLD TABLE AS old_rows FOR EACH STATEMENT EXECUTE FUNCTION rpm_roots_mark_delete()`,
		`CREATE TRIGGER rpm_root_files_mark AFTER INSERT OR UPDATE OR DELETE ON rpm_root_files FOR EACH ROW EXECUTE FUNCTION rpm_root_files_mark()`,
	} {
		mustExec(t, admin, sql)
	}
	step("rpm_root_sums")
	holds("the step")
	step("rpm_roots_at_the_commit")
	holds("the step of the triggers")
	// hello of 5 letters: its frames are 5, 10 and 15 bytes, its row is 326 and hello, noarch, 1.0-1 and hello.rpm.
	if got := scalar[string](t, admin, `SELECT concat_ws(' ', primary_bytes, filelists_bytes, other_bytes, kept_bytes) FROM quader.rpm_packages WHERE name = 'hello' AND repo_id = $1`, local); got != "5 10 15 352" {
		t.Errorf("a package stored before the step counts %s", got)
	}

	// Every statement after it.
	sized := func(c *pgx.Conn, repo int64, root, pkg string) {
		t.Helper()
		put(c, ", primary_bytes, filelists_bytes, other_bytes, kept_bytes", ", 1000, 2000, 3000, 400", repo, root, pkg)
	}
	sized(admin, local, "el10/x86_64", "more")
	sized(admin, local, "el10/s390x", "first")
	holds("the uploads")
	rpmPages(t, admin, local)
	marks := `SELECT string_agg(change_seq::text, ' ' ORDER BY repo_id, root) FROM quader.rpm_roots`
	before := scalar[string](t, admin, marks)
	mustExec(t, admin, `UPDATE quader.rpm_packages SET primary_bytes = primary_bytes + 1`)
	holds("a write of the sizes alone")
	if after := scalar[string](t, admin, marks); after != before {
		t.Errorf("a write that changes no listing raised the marks from %s to %s", before, after)
	}
	// The marks of the roots in the order of their repository and name.
	for _, step := range []struct{ after, sql, marks string }{
		{"a trash over all roots", `UPDATE quader.rpm_packages SET state = 'trashed' WHERE name IN ('hello', 'first', 'top')`, "2 2 3 2"},
		{"a restore over all roots", `UPDATE quader.rpm_packages SET state = 'live' WHERE name <> 'gone'`, "3 3 4 3"},
		{"a move into new roots, with new sizes", `UPDATE quader.rpm_packages SET root = split_part(path, '/', 1), kept_bytes = kept_bytes + 7 WHERE root <> ''`, "3 4 4 7 1 4"},
		{"a deletion of items", `DELETE FROM quader.items WHERE path LIKE '%/hello.rpm' OR path LIKE '%/gone.rpm'`, "3 5 4 7 2 4"},
	} {
		mustExec(t, admin, step.sql)
		holds(step.after)
		if got := scalar[string](t, admin, marks); got != step.marks {
			t.Errorf("after %s the marks are %s, want %s", step.after, got, step.marks)
		}
	}

	// Two transactions open the same root: the second waits in its commit for the first, which has reached its commit step, and adds to its row.
	mustExec(t, admin, `UPDATE quader.rpm_packages SET state = 'trashed' WHERE name = 'more'`)
	mustExec(t, admin, `DELETE FROM quader.rpm_roots WHERE packages = 0`)
	one := st.admin(t, name)
	mustExec(t, one, "BEGIN")
	mustExec(t, one, `UPDATE quader.rpm_packages SET root = 'new' WHERE name = 'tool'`)
	mustExec(t, one, "SELECT quader.rpm_roots_settle()")
	two := st.admin(t, name)
	pid := scalar[int](t, two, "SELECT pg_backend_pid()")
	done := make(chan error, 1)
	go func() {
		_, err := two.Exec(context.Background(), `UPDATE quader.rpm_packages SET root = 'new', state = 'live' WHERE name = 'more'`)
		done <- err
	}()
	testenv.WaitFor(t, "the second transaction at the new root", 10*time.Second, func() bool {
		return scalar[bool](t, admin, "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE pid = $1 AND wait_event_type = 'Lock')", pid)
	})
	mustExec(t, one, "COMMIT")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	holds("two transactions that open one root")

	mustExec(t, admin, `DELETE FROM quader.repositories WHERE id = $1`, other)
	holds("a repository's deletion")
}

// rpmPages reads the live packages of el10/x86_64, whose frames are 30, 24 and 24 bytes, as a build does (Q-RPM-51830): by path, no page
// above its bytes or its rows, a package above the bytes in a page of its own, and none of another root, of the trash or beyond the
// root's paths.
func rpmPages(t *testing.T, c *pgx.Conn, repo int64) {
	t.Helper()
	for _, b := range []struct {
		rows  int32
		bytes int64
		want  string
	}{
		{10, 1000, "hello more tool |"},
		{10, 54, "hello more |tool |"},
		{10, 53, "hello |more tool |"},
		{10, 1, "hello |more |tool |"},
		{2, 1000, "hello more |tool |"},
	} {
		var got strings.Builder
		for after := "el10/x86_64/"; ; {
			page, err := q.New(c).RpmRootFrames(t.Context(), q.RpmRootFramesParams{
				RepoID: repo, Root: "el10/x86_64", After: after, Before: "el10/x86_640", MaxRows: b.rows, MaxBytes: b.bytes,
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(page) == 0 {
				break
			}
			for _, p := range page {
				after = p.Path
				name := strings.TrimSuffix(strings.TrimPrefix(p.Path, "el10/x86_64/"), ".rpm")
				if len(p.PrimaryXml) != len(name) || len(p.FilelistsXml) != 2*len(name) || len(p.OtherXml) != 3*len(name) {
					t.Errorf("%s has frames of %d, %d and %d bytes", p.Path, len(p.PrimaryXml), len(p.FilelistsXml), len(p.OtherXml))
				}
				got.WriteString(name + " ")
			}
			got.WriteString("|")
		}
		if got.String() != b.want {
			t.Errorf("pages of %d packages and %d bytes: %s, want %s", b.rows, b.bytes, &got, b.want)
		}
	}
}
