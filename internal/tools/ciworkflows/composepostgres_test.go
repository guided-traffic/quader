package ciworkflows

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestR_HA_051_APostgreSQLOfAComposeFileIsNotPID1: every PostgreSQL service of a compose file runs under an init and its health check
// starts its client (pg_isready, psql) without a shell and over TCP. As PID 1, PostgreSQL adopts what a killed shell leaves behind and
// restarts when that ends with pg_isready's exit code 2; on the socket the temporary server answers that the image runs while it creates
// the database (Q-ARCH-1541). Unit, milliseconds.
func TestR_HA_051_APostgreSQLOfAComposeFileIsNotPID1(t *testing.T) {
	t.Parallel()
	composeFile := regexp.MustCompile(`^(docker-)?compose[^/]*\.ya?ml$`)
	postgres := regexp.MustCompile(`(?i)postgres|pgvector`)
	found := 0
	for _, dir := range []string{"deploy", "hack", "perf", "test"} {
		err := filepath.WalkDir(filepath.Join(repoRoot, dir), func(path string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case d.IsDir() && d.Name() == "node_modules":
				return filepath.SkipDir
			case d.IsDir() || !composeFile.MatchString(d.Name()):
				return nil
			}
			raw, err := os.ReadFile(path) //nolint:gosec // G304: a file of this repository
			if err != nil {
				return err
			}
			var c struct {
				Services map[string]struct {
					Image       string `yaml:"image"`
					Init        bool   `yaml:"init"`
					Healthcheck struct {
						Test yaml.Node `yaml:"test"`
					} `yaml:"healthcheck"`
				} `yaml:"services"`
			}
			if err := yaml.Unmarshal(raw, &c); err != nil {
				return err
			}
			for name, s := range c.Services {
				if !postgres.MatchString(s.Image) {
					continue
				}
				found++
				if !s.Init {
					t.Errorf("%s: the service %s runs PostgreSQL as PID 1; set init: true", path, name)
				}
				// A test written as one string is a shell's too.
				check := s.Healthcheck.Test
				switch {
				case check.IsZero():
				case len(check.Content) == 0 || check.Content[0].Value != "CMD":
					t.Errorf("%s: the health check of %s runs in a shell; write it as [\"CMD\", \"<client>\", ...]", path, name)
				case !slices.ContainsFunc(check.Content, func(n *yaml.Node) bool { return n.Value == "127.0.0.1" }):
					t.Errorf("%s: the health check of %s asks on the socket, which says yes before the database exists; add \"-h\", \"127.0.0.1\"", path, name)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if found < 3 {
		t.Fatalf("found %d PostgreSQL services, want at least those of deploy/compose, deploy/ui-dev and test/integration", found)
	}
}
