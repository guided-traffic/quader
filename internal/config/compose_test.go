package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// composeFile reads a file of the minimal Docker Compose setup, deploy/compose.
func composeFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "deploy", "compose", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// composeEnv is the KEY=value lines of an env_file of deploy/compose.
func composeEnv(t *testing.T, name string) []string {
	t.Helper()
	var out []string
	for _, l := range strings.Split(composeFile(t, name), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			out = append(out, l)
		}
	}
	return out
}

// TestTheComposeSetupsConfigurationLoads: deploy/compose/quader.yaml, which every Quader container of the minimal Docker Compose setup
// reads, loads with the environment compose.yaml gives each of them: the server (role all) with the malware scan off and on (the two
// env_files), the migration as the owner login, the image scanner and its database's loader, and the malware scanner and its updater. A
// renamed or retired key fails here instead of at a colleague's first `docker compose up`. The secret files are not read. Unit,
// milliseconds.
func TestTheComposeSetupsConfigurationLoads(t *testing.T) {
	file := composeFile(t, "quader.yaml")
	server := []string{
		"QUADER_SERVER_BASE_URL=https://localhost:8443", "QUADER_SERVER_SCAN_LISTEN=:8082", "QUADER_POD_NAME=quader",
		"QUADER_RUNTIME_MEMORY_LIMIT_BYTES=1610612736", "QUADER_RUNTIME_TERMINATION_GRACE_PERIOD=60s",
	}
	scanner := func(kind string) []string {
		return []string{
			"QUADER_PROCESS_SCANNER_KIND=" + kind, "QUADER_POD_NAME=x", "QUADER_RUNTIME_MEMORY_LIMIT_BYTES=268435456",
			"QUADER_RUNTIME_TERMINATION_GRACE_PERIOD=60s",
		}
	}
	for _, c := range []struct {
		name string
		cmd  Command
		role string
		env  []string
	}{
		{"server, malware scan off", CommandServe, "all", append(server, composeEnv(t, "quader.env")...)},
		{"server, malware scan on", CommandServe, "all", append(server, composeEnv(t, "quader.malware-scan.env")...)},
		{"migrate", CommandMigrate, "", []string{
			"QUADER_DATABASE_USERNAME_FILE=/var/run/secrets/quader-migrate/username",
			"QUADER_DATABASE_PASSWORD_FILE=/var/run/secrets/quader-migrate/password",
		}},
		{"vuln-scanner-grype", CommandServe, "scanner", scanner("grype")},
		{"vuln-scanner-grype-database", CommandServe, "scanner", scanner("grype-db")},
		{"malware-scanner-clamav", CommandServe, "scanner", scanner("clamav")},
		{"malware-updater-freshclam", CommandServe, "scanner", scanner("freshclam")},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := Options{
				File: "/etc/quader/quader.yaml", ReadFile: fakeFS(map[string]string{"/etc/quader/quader.yaml": file}),
				Environ: c.env, Command: c.cmd, SkipSecretFiles: true,
			}
			if c.role != "" {
				o.Flags = map[string]string{"process.role": c.role}
			}
			l := mustLoad(t, o)
			if c.cmd == CommandServe && c.role == "all" {
				on := strings.HasSuffix(c.name, "on")
				if l.Config.Malware.Enabled != on {
					t.Errorf("malware.enabled is %v, want %v", l.Config.Malware.Enabled, on)
				}
			}
		})
	}
}
