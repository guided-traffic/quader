package archtest

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestR_API_010_EveryCursorWalksATotalOrder: a statement that continues after a cursor orders its rows by exactly the terms the
// cursor compares, in the same order and the comparison's direction, so that the cursor names one place in the order.
func TestR_API_010_EveryCursorWalksATotalOrder(t *testing.T) {
	const file = "internal/meta/postgres/queries/fixture.sql"
	check := func(sql string, exempt map[string]string) []Violation {
		return checkKeysetSources(map[string]string{file: sql}, exempt)
	}
	want := func(t *testing.T, vs []Violation, name, detail string) {
		t.Helper()
		for _, v := range vs {
			if v.Rule == "R-API-010" && v.From == file+" "+name && strings.Contains(v.Detail, detail) {
				return
			}
		}
		t.Errorf("%s: no violation with %q:\n%s", name, detail, strings.Join(Strings(vs), "\n"))
	}

	t.Run("a cursor whose order differs from its comparison is named", func(t *testing.T) {
		vs := check(`
-- name: MembersOrderedBeyondTheCursor :many
SELECT mp.kind, mp.name, m.source FROM group_member m JOIN principal mp ON mp.id = m.member_id
 WHERE m.group_id = sqlc.arg(group_id)::uuid
   AND (mp.kind, mp.name) > (sqlc.arg(after_kind)::text, sqlc.arg(after_name)::text)
 ORDER BY mp.kind, mp.name, m.source
 LIMIT sqlc.arg(row_limit)::int;

-- name: OrderWithoutTieBreaker :many
SELECT id FROM jobs
 WHERE (created_at, id) < (sqlc.arg(cursor_at)::timestamptz, sqlc.arg(cursor_id)::uuid)
 ORDER BY created_at DESC LIMIT 10;

-- name: OrderAgainstTheComparison :many
SELECT id FROM jobs WHERE (created_at, id) > (sqlc.arg(after_at)::timestamptz, sqlc.arg(after_id)::uuid)
 ORDER BY created_at DESC, id DESC LIMIT 10;

-- name: InclusiveCursor :many
SELECT name FROM mirror_pending WHERE name >= sqlc.arg(after)::text ORDER BY name LIMIT 10;

-- name: CursorWithoutOrder :many
SELECT name FROM mirror_pending WHERE name > sqlc.arg(after)::text LIMIT 10;

-- name: CursorInNoComparison :many
SELECT name FROM mirror_pending WHERE starts_with(name, sqlc.arg(after)::text) ORDER BY name LIMIT 10;

-- name: OrderWithoutTheFunction :many
SELECT name FROM accounts WHERE list_key(name) > list_key(sqlc.arg(after)::text) ORDER BY name LIMIT 10;
`, nil)
		want(t, vs, "MembersOrderedBeyondTheCursor", "compares (mp.kind, mp.name) but the rows are ordered by (mp.kind, mp.name, m.source)")
		want(t, vs, "OrderWithoutTieBreaker", "compares (created_at, id) but the rows are ordered by (created_at)")
		want(t, vs, "OrderAgainstTheComparison", "the cursor's > reads the order ASC, but created_at is ordered DESC")
		want(t, vs, "InclusiveCursor", "inclusive")
		want(t, vs, "CursorWithoutOrder", "no ORDER BY")
		want(t, vs, "CursorInNoComparison", "no page the check reads")
		want(t, vs, "OrderWithoutTheFunction", "compares (list_key(name)) but the rows are ordered by (name)")
		if len(vs) != 7 {
			t.Errorf("%d violations, want 7:\n%s", len(vs), strings.Join(Strings(vs), "\n"))
		}
	})

	t.Run("a cursor that names its place in the order passes", func(t *testing.T) {
		wantClean(t, check(`
-- name: NewestFirst :many
-- A comment that says ORDER BY x and holds a ( is not read.
SELECT id FROM jobs
 WHERE state <> '(' AND (NOT sqlc.arg(has_cursor)::bool
        OR (created_at, id) < (sqlc.arg(cursor_at)::text::timestamptz, sqlc.arg(cursor_id)::text::uuid))
 ORDER BY created_at DESC, id DESC
 LIMIT sqlc.arg(row_limit)::int;

-- name: ScalarExpression :many
SELECT v.name, v.version FROM versions v
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.name || '/' || v.version > sqlc.arg(after)::text
 ORDER BY v.name || '/' || v.version LIMIT 10;

-- name: FunctionOfTheName :many
SELECT a.name FROM accounts a WHERE a.kind = 'x' AND list_key(a.name) > list_key(sqlc.arg(after)::text) ORDER BY list_key(a.name) LIMIT 10;

-- name: FunctionOfTheNameBackwards :many
SELECT a.name FROM accounts a
 WHERE a.kind = 'x' AND list_key(a.name) < COALESCE(list_key(NULLIF(sqlc.arg(after)::text, '')), '~')
 ORDER BY list_key(a.name) DESC LIMIT 10;

-- name: PageInASubquery :many
SELECT pg.name, array_agg(t.tag ORDER BY t.tag) AS tags
  FROM (SELECT h.name, h.repo_id FROM hits h
         WHERE (h.name COLLATE "C", h.repo_id) > (sqlc.arg(after_name)::text COLLATE "C", sqlc.arg(after_repo)::bigint)
         ORDER BY (h.name COLLATE "C") ASC, h.repo_id ASC LIMIT 10) pg
  JOIN tags t ON t.repo_id = pg.repo_id
 GROUP BY pg.name, pg.repo_id
 ORDER BY pg.repo_id;

-- name: AtSign :many
SELECT sha256 FROM blob_queue WHERE sha256 > @after ORDER BY sha256 LIMIT 10;

-- name: FilterInASubquery :many
SELECT b.sha256 FROM blobs b
 WHERE b.sha256 > sqlc.arg(after)::bytea
   AND b.sha256 IN (SELECT c.sha256 FROM blob_copies c WHERE c.sha256 > sqlc.arg(after)::bytea)
 ORDER BY b.sha256 LIMIT 10;

-- name: CursorOfASubquery :many
SELECT t.id FROM tasks t
 WHERE (sqlc.arg(after)::text = '' OR (t.created_at, t.id) < (SELECT a.created_at, a.id FROM tasks a
                                                              WHERE a.id = NULLIF(sqlc.arg(after)::text, '')::uuid))
 ORDER BY t.created_at DESC, t.id DESC LIMIT 10;

-- name: StoreTheCursor :exec
UPDATE settings SET discovery_after = sqlc.arg(after)::bigint WHERE id;

-- name: Exempted :many
SELECT id FROM feed WHERE (at, id) <= (sqlc.arg(cursor_at)::timestamptz, sqlc.arg(cursor_id)::uuid) ORDER BY at, id;
`, map[string]string{"Exempted": "a window, not a page"}))
	})

	t.Run("an exemption of a statement that does not exist is named", func(t *testing.T) {
		vs := check("-- name: Plain :one\nSELECT 1;\n", map[string]string{"Gone": "a reason"})
		if len(vs) != 1 || !strings.Contains(vs[0].String(), "Gone") || !strings.Contains(vs[0].Detail, "does not exist") {
			t.Fatalf("want the stale exemption named, got %v", Strings(vs))
		}
	})

	t.Run("the rule holds on the current tree", func(t *testing.T) {
		root, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		vs, err := CheckKeysetOrders(root)
		if err != nil {
			t.Fatal(err)
		}
		wantClean(t, vs)
	})
}
