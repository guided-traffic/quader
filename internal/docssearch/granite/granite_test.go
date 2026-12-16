package granite

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestR_AGENT_017_TheModelIsPinnedByRevisionAndChecksums: model.sums names granite's repository, a revision of 40 hex digits and a
// SHA-256 for the graph, the tokenizer and the licence; the index records the repository at that revision with 384 dimensions, and
// Verify names a file that is missing or differs.
func TestR_AGENT_017_TheModelIsPinnedByRevisionAndChecksums(t *testing.T) {
	p := Pinned()
	if p.Repository != "ibm-granite/granite-embedding-97m-multilingual-r2" {
		t.Errorf("repository %q", p.Repository)
	}
	if m := p.Model(); m.Name != p.Repository+"@"+p.Revision || m.Dimensions != 384 {
		t.Errorf("model %+v", m)
	}
	files := map[string]string{}
	for _, f := range p.Files {
		files[f.Path] = f.SHA256
	}
	for _, want := range []string{onnxFile, "tokenizer.json", "LICENSE"} {
		if len(files[want]) != 64 {
			t.Errorf("no SHA-256 of %s", want)
		}
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "LICENSE"), []byte("not the licence"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := p.Verify(dir)
	if err == nil || !strings.Contains(err.Error(), "LICENSE has the SHA-256") || !strings.Contains(err.Error(), onnxFile) {
		t.Errorf("Verify: %v", err)
	}
	for _, bad := range []string{
		"repository a\nrevision 0123\n" + strings.Repeat("a", 64) + "  f\n",
		"repository a\nrevision " + strings.Repeat("0", 40) + "\n" + strings.Repeat("a", 64) + "  ../f\n",
		"repository a\nrevision " + strings.Repeat("0", 40) + "\nsomething else\n",
	} {
		if _, err := parseSums(bad); err == nil {
			t.Errorf("parseSums took %q", bad)
		}
	}
}

// TestR_AGENT_017_TheModelRunsAsItsCardSays loads the real model from QUADER_DOCS_SEARCH_MODEL (a directory with the files of
// model.sums) and checks the card's example. CI has no model and skips it; the release's index build and every start of serve run the
// same check (CheckCard), so a model that does not run as its card says never reaches an index.
func TestR_AGENT_017_TheModelRunsAsItsCardSays(t *testing.T) {
	dir := os.Getenv("QUADER_DOCS_SEARCH_MODEL")
	if dir == "" {
		t.Skip("QUADER_DOCS_SEARCH_MODEL names no model directory")
	}
	e, err := Load(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := e.Close(); err != nil {
			t.Error(err)
		}
	}()
	worst, err := CheckCard(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("largest difference from the card: %.4f", worst)
}
