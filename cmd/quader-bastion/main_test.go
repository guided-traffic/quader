package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCmd(t *testing.T, env []string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var o, e bytes.Buffer
	code = run(context.Background(), args, streams{stdout: &o, stderr: &e, environ: env})
	return code, o.String(), e.String()
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "quader.yaml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// The command's flags and the refusals of the Bastion's configuration tree at the binary's entry. In process, a tiny YAML file
// each, milliseconds; the tree's own rules are tested in internal/config (bastion_role_test.go), the serving replica in
// internal/bastion/server and test/integration/bastion*.
func TestBastionCommand(t *testing.T) {
	t.Run("R-BAS-001 a file that holds database.host stops the Bastion naming the key and the role", func(t *testing.T) {
		cfg := writeConfig(t, "server:\n  base_url: https://packages.example.com\nbastion:\n  signing_key_file: /k\n  main:\n    url: https://quader.example.com\n    token_file: /t\ndatabase:\n  host: db.example\n")
		code, _, stderr := runCmd(t, nil, "--config", cfg)
		if code != 1 || !strings.Contains(stderr, "database.host") || !strings.Contains(stderr, "role bastion") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-BAS-001 an environment variable of another section stops the Bastion too", func(t *testing.T) {
		cfg := writeConfig(t, "server:\n  base_url: https://packages.example.com\nbastion:\n  signing_key_file: /k\n  main:\n    url: https://quader.example.com\n    token_file: /t\n")
		code, _, stderr := runCmd(t, []string{"QUADER_DATABASE_HOST=db.example"}, "--config", cfg)
		if code != 1 || !strings.Contains(stderr, "QUADER_DATABASE_HOST") || !strings.Contains(stderr, "role bastion") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-BAS-044 an http main URL stops the Bastion naming bastion.main.url", func(t *testing.T) {
		cfg := writeConfig(t, "server:\n  base_url: https://packages.example.com\nbastion:\n  signing_key_file: /k\n  main:\n    url: http://quader.example.com\n    token_file: /t\n")
		code, _, stderr := runCmd(t, nil, "--config", cfg)
		if code != 1 || !strings.Contains(stderr, "bastion.main.url") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-BAS-006 a missing token file stops the Bastion at start naming the key", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "token")
		cfg := writeConfig(t, "server:\n  listen: 127.0.0.1:0\n  ops_listen: localhost:0\n  base_url: https://packages.example.com\nbastion:\n  signing_key_file: /k\n  main:\n    url: https://quader.example.com\n    token_file: "+missing+"\n")
		code, _, stderr := runCmd(t, nil, "--config", cfg)
		if code != 1 || !strings.Contains(stderr, "bastion.main.token_file") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-BAS-002 --log-level is the one configuration flag, and its value is checked by the tree", func(t *testing.T) {
		code, _, stderr := runCmd(t, nil, "--log-level", "nonsense")
		if code != 1 || !strings.Contains(stderr, "log.level") || strings.Contains(stderr, "process.role") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-BAS-001 the command takes no subcommand and no flag of the product's binary", func(t *testing.T) {
		for _, args := range [][]string{{"serve"}, {"--role", "bastion"}, {"migrate"}} {
			code, _, stderr := runCmd(t, nil, args...)
			if code != 2 || stderr == "" {
				t.Errorf("%v: code %d stderr %q", args, code, stderr)
			}
		}
	})
	t.Run("R-BAS-001 --version prints the Bastion's name and the build and starts nothing", func(t *testing.T) {
		code, stdout, _ := runCmd(t, nil, "--version")
		if code != 0 || !strings.HasPrefix(stdout, "quader-bastion ") || !strings.Contains(stdout, "commit ") {
			t.Fatalf("code %d stdout %q", code, stdout)
		}
	})
}
