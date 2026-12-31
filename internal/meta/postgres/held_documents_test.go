package postgres_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestR_ARCH_019_AFillHoldsTheDocumentItsFactsCameFrom: the statements by which a file's fill compares the stored document it read lock the
// document's row, so that the document's next fill waits for the file's commit and finds its version (docs/spec/architecture.md
// Q-ARCH-150140); and they join nothing, since a statement that waited reads the locked row alone anew. The text of six queries, no
// database, milliseconds.
func TestR_ARCH_019_AFillHoldsTheDocumentItsFactsCameFrom(t *testing.T) {
	for name, file := range map[string]string{
		"CargoHoldRemoteIndex": "cargo.sql", "PubHoldRemoteListing": "pub_remote.sql", "PyPIHoldRemotePage": "pypi.sql",
		"ComposerHoldRemoteDocument": "composer.sql", "ConanHoldRemoteDocument": "conan_remote.sql", "RubyGemsHoldRemoteDocument": "rubygems.sql",
	} {
		text, err := os.ReadFile(filepath.Join("queries", file))
		if err != nil {
			t.Fatal(err)
		}
		_, rest, found := strings.Cut(string(text), "-- name: "+name+" ")
		if !found {
			t.Errorf("%s has no query %s", file, name)
			continue
		}
		body, _, _ := strings.Cut(rest, "-- name: ")
		body = regexp.MustCompile(`(?m)^.*:one$|--.*$`).ReplaceAllString(body, "")
		if !regexp.MustCompile(`(?s)FROM remote_cache_entries e\s.*\sFOR SHARE OF e;\s*$`).MatchString(body) || strings.Contains(body, "JOIN") {
			t.Errorf("%s does not hold the document's row by itself:%s", name, body)
		}
	}
}
