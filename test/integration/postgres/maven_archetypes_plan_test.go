//go:build integration

package postgres

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// TestR_MVN_4900_TheCataloguesPageReadsItsIndex holds the page of a repository's archetypes (MavenArchetypes) to the partial index
// maven_files_archetypes (00372), as a custom and as a generic plan, over 5,000 rows of about 100 bytes of which 50 are archetypes and one
// of these is removed; the page goes on after its key, also between two builds of one snapshot version. The statement is
// read from the query file.
func TestR_MVN_4900_TheCataloguesPageReadsItsIndex(t *testing.T) {
	st := getStack(t)
	_, _, admin := migrated(t, st)
	ctx := context.Background()
	mustExec(t, admin, "SET search_path = quader, public")
	repo := newM2Fixture(t, admin).repo("maven-archetypes", "maven", "local")
	mustExec(t, admin, `INSERT INTO maven_files (repo_id, path, group_id, artifact_id, version, extension, sha256, archetype)
		SELECT $1, 'org/acme/a' || g || '/1.0/a' || g || '-1.0.jar', 'org.acme', 'a' || g, '1.0', 'jar', sha256('x'), g % 100 = 0
		FROM generate_series(1, 5000) g`, repo)
	mustExec(t, admin, `UPDATE maven_files SET removed_at = now() WHERE artifact_id = 'a100'`)
	mustExec(t, admin, "ANALYZE maven_files")

	page, order := statement(t, "maven.sql", "MavenArchetypes")
	if want := []string{"max_description", "repo_id", "after_group", "after_artifact", "after_version", "after_path", "max_rows"}; !slices.Equal(order, want) {
		t.Fatalf("MavenArchetypes takes %v, want %v", order, want)
	}
	lines := func(query string, args ...any) []string {
		t.Helper()
		rows, err := admin.Query(ctx, query, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			v, err := rows.Values()
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, v[0].(string))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	usesIndex := func(plan []string) {
		t.Helper()
		p := strings.Join(plan, "\n")
		if !strings.Contains(p, "maven_files_archetypes") || !strings.Contains(p, "ROW(group_id, artifact_id, version") || strings.Contains(p, "Seq Scan on maven_files") {
			t.Errorf("the page does not read maven_files_archetypes from its key on:\n%s", p)
		}
	}
	usesIndex(lines("EXPLAIN (FORMAT TEXT) "+page, 4096, repo, "", "", "", "", 512))
	mustExec(t, admin, "SET plan_cache_mode = force_generic_plan")
	mustExec(t, admin, "PREPARE maven_archetypes(int, bigint, text, text, text, text, bigint) AS "+page)
	usesIndex(lines("EXPLAIN (FORMAT TEXT) EXECUTE maven_archetypes(4096, 1, '', '', '', '', 512)"))

	const last = "org/acme/a900/1.0/a900-1.0.jar" // the last in the order of bytes
	if got := lines(page, 4096, repo, "", "", "", "", 512); len(got) != 49 || got[48] != last {
		t.Errorf("the page has %d rows and ends with %v, want the 49 live archetypes", len(got), got[max(0, len(got)-1):])
	}
	if got := lines(page, 4096, repo, "org.acme", "a800", "1.0", "org/acme/a800/1.0/a800-1.0.jar", 512); !slices.Equal(got, []string{last}) {
		t.Errorf("after a800 the page has %v, want %s", got, last)
	}

	mustExec(t, admin, `INSERT INTO maven_files (repo_id, path, group_id, artifact_id, version, build_number, build_time, extension, sha256, archetype)
		SELECT $1, 'org/acme/z/1-SNAPSHOT/z-' || g || '.jar', 'org.acme', 'z', '1-SNAPSHOT', g, now(), 'jar', sha256('x'), true
		FROM generate_series(1, 3) g`, repo)
	const build = "org/acme/z/1-SNAPSHOT/z-"
	if got := lines(page, 4096, repo, "org.acme", "z", "1-SNAPSHOT", build+"1.jar", 1); !slices.Equal(got, []string{build + "2.jar"}) {
		t.Errorf("after the first build the page has %v, want the second", got)
	}
}
