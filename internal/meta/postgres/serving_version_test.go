package postgres

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestR_REPO_011_EveryStatementThatRaisesTheVersionRaisesTheServingVersion: each statement of queries/*.sql that raises a repository's
// config_version raises its serving_version too; the update of the document alone is told whether to (repository.changesServing). A
// statement that forgot it would leave a built index standing after a change of what the repository serves. Unit, over the query files.
func TestR_REPO_011_EveryStatementThatRaisesTheVersionRaisesTheServingVersion(t *testing.T) {
	files, err := filepath.Glob("queries/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("the query files: %v, %v", files, err)
	}
	version := regexp.MustCompile(`\bconfig_version\s*=\s*(\w+\.)?config_version\s*\+`)
	serving := regexp.MustCompile(`\bserving_version\s*=\s*(\w+\.)?serving_version\s*\+\s*1\b`)
	asked := regexp.MustCompile(`\bserving_version\s*=\s*serving_version\s*\+\s*CASE WHEN sqlc\.arg\(serves\)::boolean THEN 1 ELSE 0 END`)
	comment := regexp.MustCompile(`(?m)--.*$`)
	raising, conditional := 0, []string{}
	for _, f := range files {
		body, err := os.ReadFile(f) //nolint:gosec // G304: the query files of this package
		if err != nil {
			t.Fatal(err)
		}
		for _, block := range strings.Split(string(body), "-- name: ")[1:] {
			name, _, _ := strings.Cut(block, " ")
			for _, stmt := range strings.Split(comment.ReplaceAllString(block, ""), ";") {
				if !version.MatchString(stmt) {
					continue
				}
				raising++
				switch {
				case asked.MatchString(stmt):
					conditional = append(conditional, name)
				case !serving.MatchString(stmt):
					t.Errorf("%s: %s raises config_version and not serving_version", f, name)
				}
			}
		}
	}
	if raising == 0 {
		t.Error("no statement raises config_version: the test reads nothing")
	}
	if len(conditional) != 1 || conditional[0] != "UpdateRepositoryConfig" {
		t.Errorf("the statements that raise serving_version on a condition are %v, want UpdateRepositoryConfig alone", conditional)
	}
}
