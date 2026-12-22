//go:build integration

package cleanup

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// mavenTree is R-GENERIC-012 on a generic local repository whose module layout is maven, run in TestR_STOR_040's installation. The
// lookup answers a module's highest release by Maven's order (1.10 above 1.9, a snapshot below), to a reader; a deleting rule that keeps
// the newest two versions removes every file of the older versions and leaves a file outside the layout, a maven-metadata.xml and the
// latest of a module of one version; the setting is refused on a remote. Integration, about 0.3 s, 9 files of one byte.
func (e *env) mavenTree(t *testing.T) {
	tree := []string{
		"org/acme/app/1.2/app-1.2.jar", "org/acme/app/1.2/app-1.2.pom", "org/acme/app/1.9/app-1.9.jar", "org/acme/app/1.10/app-1.10.jar",
		"org/acme/app/1.10/app-1.10-sources.jar", "org/acme/app/2.0-SNAPSHOT/app-2.0-20261213.101500-1.jar", "org/acme/lib/0.1/lib-0.1.jar",
		"org/acme/app/maven-metadata.xml", "notes/readme.txt",
	}
	for _, p := range tree {
		if a := e.st.Do(e.r, "PUT", "/files/it/tree/"+p, e.tokMaint, []byte("x")); a.Status != 201 {
			t.Fatalf("upload %s: %d %s", p, a.Status, a.Body)
		}
	}
	const latest = "/api/v1/projects/it/repositories/tree/generic/latest-version?module="

	t.Run("the latest version of a module, by Maven's order, to a reader", func(t *testing.T) {
		e := e.at(t)
		got := e.must(e.do("GET", latest+"org.acme:app", e.tokRead, nil), 200)
		if got["version"] != "1.10" || got["folder"] != "org/acme/app/1.10" || got["module"] != "org.acme:app" {
			t.Fatalf("%v", got)
		}
		if a := e.do("GET", latest+"org.acme:none", e.tokRead, nil); a.Status != 404 {
			t.Fatalf("an unknown module: %d %s", a.Status, a.Body)
		}
		if a := e.do("GET", latest+"app", e.tokRead, nil); a.Status != 422 {
			t.Fatalf("no module: %d %s", a.Status, a.Body)
		}
		if a := e.do("GET", "/api/v1/projects/it/repositories/files/generic/latest-version?module=org.acme:app", e.tokRead, nil); a.Status != 422 {
			t.Fatalf("a repository without a module layout: %d %s", a.Status, a.Body)
		}
	})

	t.Run("keep the newest two versions removes the older versions' files", func(t *testing.T) {
		e := e.at(t)
		// A one-time rule without runAt runs at its creation.
		e.must(e.do("POST", "/api/v1/projects/it/repositories/tree/cleanup-rules", e.tokMaint, map[string]any{
			"key": "newest-two", "lifetime": "once", "action": "delete", "spec": map[string]any{"conditions": map[string]any{"keepNewest": 2}},
		}), 201)
		want := []string{
			"notes/readme.txt", "org/acme/app/1.10/app-1.10.jar", "org/acme/app/1.10/app-1.10-sources.jar",
			"org/acme/app/2.0-SNAPSHOT/app-2.0-20261213.101500-1.jar", "org/acme/app/maven-metadata.xml", "org/acme/lib/0.1/lib-0.1.jar",
		}
		slices.Sort(want)
		deadline := time.Now().Add(30 * time.Second)
		for !slices.Equal(e.live("tree"), want) {
			if time.Now().After(deadline) {
				t.Fatalf("left %s", strings.Join(e.live("tree"), " "))
			}
			time.Sleep(100 * time.Millisecond)
		}
	})

	t.Run("a remote has no module layout", func(t *testing.T) {
		e := e.at(t)
		a := e.do("POST", "/api/v1/projects/it/repositories", e.tokA, map[string]any{
			"key": "gh", "class": "remote", "format": "generic", "remote": map[string]any{"url": "https://github.com/"},
			"generic": map[string]any{"moduleLayout": "maven"},
		})
		if a.Status != 422 || !strings.Contains(string(a.Body), "/generic/moduleLayout") {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})
}

// live are the paths of a repository's untrashed files, sorted.
func (e *env) live(repo string) []string {
	e.t.Helper()
	var out []string
	e.st.Query(`SELECT i.path FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.kind = 'file' AND i.trashed_at IS NULL`, func(rows pgx.Rows) error {
		var p string
		if err := rows.Scan(&p); err != nil {
			return err
		}
		out = append(out, p)
		return nil
	}, repo)
	slices.Sort(out)
	return out
}
