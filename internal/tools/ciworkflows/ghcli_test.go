package ciworkflows

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// No file under .github calls the GitHub CLI: the runners' image has none, and a job moves between runner classes, so a gh call
// that works on a GitHub-hosted runner exits 127 once its job runs on the owner's. The regression issue of the vulnerability
// performance run crashed so from 2026-12-10 on and was never opened (performance.yml, job vuln-perf); a call of the API goes
// through curl. A comment or a message that names a gh command for a person is no call.
func TestNothingUnderGithubCallsTheGitHubCLI(t *testing.T) {
	call := regexp.MustCompile(`(^\s*|[;|&]\s*|\$\(\s*)gh\s+[a-z]`)
	err := filepath.WalkDir(filepath.Join(repoRoot, ".github"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			if call.MatchString(line) {
				t.Errorf("%s:%d calls the GitHub CLI, which the runners' image does not have; call the REST API with curl: %s", path, i+1, strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
