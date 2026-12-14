//go:build integration

package backup

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_HA_014_TheMigrationRefusesABackupRoleWithoutItsGrants: quader migrate checks, after its grants, that database.backup_role
// holds what quader backup create checks at its start. A GRANT leaves out silently what the granting role neither owns nor holds
// with grant option, so a table another role owns is not readable by the backup role: the run stops and names the missing grant.
func TestR_HA_014_TheMigrationRefusesABackupRoleWithoutItsGrants(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	maint := dialDB(t, "postgres")
	// The migration role owns the schema's objects through its membership of the role that created them, and is no superuser.
	migrator, backupRole, foreign := createRole(t, maint, "m"), createRole(t, maint, "g"), createRole(t, maint, "f")
	if _, err := maint.Exec(ctx, `GRANT `+testenv.Get(t, "QUADER_TEST_PG_USER")+` TO `+migrator); err != nil {
		t.Fatal(err)
	}
	in := newInstall(t)
	in.exec(`GRANT CONNECT ON DATABASE ` + in.dbName + ` TO ` + backupRole)
	in.exec(`GRANT USAGE ON SCHEMA quader TO ` + backupRole)
	// A table of the schema that another role owns; the migration role may read it, but not pass that on.
	in.exec(`CREATE TABLE quader.zz_foreign (id int)`)
	in.exec(`ALTER TABLE quader.zz_foreign OWNER TO ` + foreign)
	in.exec(`GRANT SELECT ON quader.zz_foreign TO ` + migrator)

	cfg := in.dbCfg
	dir := t.TempDir()
	cfg.UsernameFile, cfg.PasswordFile = secretFile(t, dir, "u", migrator), secretFile(t, dir, "p", "pw")
	cfg.Preflight.AllowSuperuser = false
	cfg.BackupRole = backupRole
	_, err := postgres.Migrate(ctx, cfg, postgres.MigrateOptions{
		Instance: "it-bak-grant", Version: "0.1.0", Log: quiet,
		Migrate: config.Migrate{AdvisoryLockWait: 20 * time.Second, DDLLockTimeout: 2 * time.Second, DDLLockRetries: 3},
	})
	if err == nil || !strings.Contains(err.Error(), "SELECT on zz_foreign") || !strings.Contains(err.Error(), backupRole) {
		t.Fatalf("migrate = %v, want a refusal that names %s and SELECT on zz_foreign", err, backupRole)
	}
	// What the run could grant took effect; the check names only what is missing.
	if strings.Contains(err.Error(), "SELECT on items") || !in.can(backupRole, `SELECT has_table_privilege($1, 'quader.items', 'SELECT')`) {
		t.Fatalf("migrate = %v: the grants on the tables the migration role owns are missing", err)
	}
}
