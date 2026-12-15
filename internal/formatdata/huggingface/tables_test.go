package huggingface

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/backup/tables"
)

// TestR_HF_015_ALocalsTablesAreDataAndARemoteHasNone: the migrations create the format's three tables, a local repository's commits,
// their listings and the names of its branches and tags, and nothing else: a remote's state is items and cache entries, which the
// platform keeps and the purger of R-BAK-008 empties. Each of the three is registered as data, which a backup exports and a restore
// loads, since nothing could rebuild a client's commits (R-BAK-004); no table of the format is registered that no migration creates.
// Unit tier, milliseconds: it reads the migration files and the registry, no database.
func TestR_HF_015_ALocalsTablesAreDataAndARemoteHasNone(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "meta", "postgres", "migrations", "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("the migrations: %v (%d files)", err, len(files))
	}
	slices.Sort(files)
	create := regexp.MustCompile(`(?mi)^\s*CREATE TABLE (?:IF NOT EXISTS )?(huggingface_[a-z0-9_]+)`)
	drop := regexp.MustCompile(`(?mi)^\s*DROP TABLE (?:IF EXISTS )?(huggingface_[a-z0-9_]+)`)
	created := map[string]bool{}
	for _, f := range files {
		b, err := os.ReadFile(f) //nolint:gosec // G304: a migration file of this repository
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range create.FindAllStringSubmatch(string(b), -1) {
			created[m[1]] = true
		}
		for _, m := range drop.FindAllStringSubmatch(string(b), -1) {
			delete(created, m[1])
		}
	}
	want := []string{"huggingface_commit_files", "huggingface_commits", "huggingface_refs"}
	if got := slices.Sorted(maps.Keys(created)); !slices.Equal(got, want) {
		t.Errorf("the migrations create %v, want a local's commits, listings and names %v and no table of a remote", got, want)
	}
	for _, name := range want {
		if got, ok := tables.Lookup(name); !ok || got.Class != tables.Data {
			t.Errorf("%s: registered %v (found %v), want data", name, got.Class, ok)
		}
	}
	for _, tb := range tables.All() {
		if strings.HasPrefix(tb.Name, "huggingface_") && !created[tb.Name] {
			t.Errorf("%s is registered as %s and no migration creates it", tb.Name, tb.Class)
		}
	}
}
