package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// backupRoleKey is the system_state key that records which role the grants below went to, so that a later run that is
// configured with another role (or none) takes them back.
const backupRoleKey = "backup_role"

// grantBackupRole gives the login role named by database.backup_role the privileges of the backup pod (R-BAK-015): SELECT on
// every table and sequence of the schema, writes on the run record and its pins, EXECUTE on the function that writes the backup's
// audit events (no INSERT on the audit trail itself, Q-BAK-50), and SELECT by default on the tables the owner creates later,
// such as the monthly audit partitions. It runs after the steps, as the schema owner, idempotently on every migration run, so a
// table added by a later migration is covered at once. quader never creates the role (R-HA-014): the database administrator
// does, with CONNECT and USAGE on the schema. With no role configured nothing is granted and the backup pod uses the runtime
// credential.
//
// The role is recorded in system_state. When the setting changes or is emptied, the grants of the role that was configured before
// are revoked, exactly the ones this function gave. A privilege the administrator gave that role by hand stays.
func grantBackupRole(ctx context.Context, conn *pgx.Conn, schema, role string, log *slog.Logger) error {
	qs := q.New(conn)
	prev, err := recordedBackupRole(ctx, qs)
	if err != nil {
		return err
	}
	if prev != "" && prev != role {
		if err := revokeBackupRole(ctx, conn, schema, prev, log); err != nil {
			return err
		}
	}
	if role == "" {
		return forgetBackupRole(ctx, qs, prev)
	}
	var exists bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)", role).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("database.backup_role %q does not exist: the database administrator creates the login role once (R-BAK-015)", role)
	}
	s, r := pgx.Identifier{schema}.Sanitize(), pgx.Identifier{role}.Sanitize()
	for _, stmt := range []string{
		fmt.Sprintf("GRANT SELECT ON ALL TABLES IN SCHEMA %s TO %s", s, r),
		fmt.Sprintf("GRANT SELECT ON ALL SEQUENCES IN SCHEMA %s TO %s", s, r),
		fmt.Sprintf("GRANT INSERT, UPDATE, DELETE ON %s.backup_run, %s.backup_blob_pin, %s.backup_pool_damage TO %s", s, s, s, r),
		fmt.Sprintf("GRANT EXECUTE ON FUNCTION %s.backup_record_event(text, text, text, text, jsonb) TO %s", s, r),
		// An earlier release granted INSERT on the audit trail; the role must not keep it.
		fmt.Sprintf("REVOKE INSERT ON %s.audit_event FROM %s", s, r),
		fmt.Sprintf("ALTER DEFAULT PRIVILEGES IN SCHEMA %s GRANT SELECT ON TABLES TO %s", s, r),
	} {
		if _, err := conn.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("granting the backup role %q: %w", role, err)
		}
	}
	if err := recordBackupRole(ctx, qs, role); err != nil {
		return err
	}
	// A GRANT gives only what the granting role owns or holds with grant option, and for the rest it warns instead of failing: an
	// object of the schema that another role owns is left out silently. The check of the backup's own start reads what took effect
	// (R-HA-014), so the release stops here and not the first backup at night.
	missing, err := BackupRoleMissing(ctx, conn, schema, role)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return fmt.Errorf("database.backup_role %q lacks privileges the backup needs after this run's grants (%s): the migration role "+
			"could not give them, because another role owns those objects; make the migration role their owner, or grant them as their "+
			"owner, and run the migration again (R-HA-014, R-BAK-015)", role, strings.Join(missing, ", "))
	}
	log.Info("backup role privileges granted", "role", role)
	return nil
}

// backupWrites returns the privileges a backup needs besides SELECT (R-BAK-015): its own record, its pins and the marks of damaged
// pool objects (R-BAK-032 item 8).
func backupWrites() []string {
	return []string{
		"backup_run:INSERT", "backup_run:UPDATE", "backup_run:DELETE",
		"backup_blob_pin:INSERT", "backup_blob_pin:UPDATE", "backup_blob_pin:DELETE",
		"backup_pool_damage:INSERT", "backup_pool_damage:UPDATE", "backup_pool_damage:DELETE",
	}
}

// BackupRoleMissing lists the privileges of R-BAK-015 the role lacks, each as "<privilege> on <object>": SELECT on every table,
// partition and sequence of the schema, the writes of backupWrites, EXECUTE on backup_record_event(). An empty role is the current
// login. It is the one check of both places that hold a role to these grants: quader backup create at its start, for its own login,
// and quader migrate after it granted them to database.backup_role (R-HA-014).
func BackupRoleMissing(ctx context.Context, db q.DBTX, schema, role string) ([]string, error) {
	qs := q.New(db)
	var missing []string
	tbls, err := qs.BackupTablesWithoutSelect(ctx, q.BackupTablesWithoutSelectParams{Schema: schema, Role: role})
	if err != nil {
		return nil, err
	}
	for _, t := range tbls {
		missing = append(missing, "SELECT on "+t)
	}
	seqs, err := qs.BackupSequencesWithoutSelect(ctx, q.BackupSequencesWithoutSelectParams{Schema: schema, Role: role})
	if err != nil {
		return nil, err
	}
	for _, s := range seqs {
		missing = append(missing, "SELECT on sequence "+s)
	}
	writes, err := qs.BackupMissingPrivileges(ctx, q.BackupMissingPrivilegesParams{Pairs: backupWrites(), Role: role, Schema: schema})
	if err != nil {
		return nil, err
	}
	for _, w := range writes {
		tbl, priv, _ := strings.Cut(w, ":")
		missing = append(missing, priv+" on "+tbl)
	}
	ok, err := qs.BackupCanRecordEvents(ctx, q.BackupCanRecordEventsParams{Role: role, Schema: schema})
	if err != nil {
		return nil, err
	}
	if !ok {
		missing = append(missing, "EXECUTE on backup_record_event()")
	}
	return missing, nil
}

// revokeBackupRole takes back what grantBackupRole gave a role that is no longer the backup role. A role that was dropped
// meanwhile has nothing left to revoke.
func revokeBackupRole(ctx context.Context, conn *pgx.Conn, schema, role string, log *slog.Logger) error {
	var exists bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)", role).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return nil
	}
	s, r := pgx.Identifier{schema}.Sanitize(), pgx.Identifier{role}.Sanitize()
	for _, stmt := range []string{
		fmt.Sprintf("ALTER DEFAULT PRIVILEGES IN SCHEMA %s REVOKE SELECT ON TABLES FROM %s", s, r),
		fmt.Sprintf("REVOKE EXECUTE ON FUNCTION %s.backup_record_event(text, text, text, text, jsonb) FROM %s", s, r),
		fmt.Sprintf("REVOKE INSERT, UPDATE, DELETE ON %s.backup_run, %s.backup_blob_pin, %s.backup_pool_damage FROM %s", s, s, s, r),
		fmt.Sprintf("REVOKE INSERT ON %s.audit_event FROM %s", s, r),
		fmt.Sprintf("REVOKE SELECT ON ALL SEQUENCES IN SCHEMA %s FROM %s", s, r),
		fmt.Sprintf("REVOKE SELECT ON ALL TABLES IN SCHEMA %s FROM %s", s, r),
	} {
		if _, err := conn.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("revoking the privileges of the former backup role %q: %w", role, err)
		}
	}
	log.Info("backup role privileges revoked from the role that is no longer configured", "role", role)
	return nil
}

func recordedBackupRole(ctx context.Context, qs *q.Queries) (string, error) {
	row, err := qs.GetSystemState(ctx, backupRoleKey)
	if isNoRows(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var role string
	if err := json.Unmarshal(row.Value, &role); err != nil {
		return "", fmt.Errorf("system_state %s is not a JSON string: %w", backupRoleKey, err)
	}
	return role, nil
}

func recordBackupRole(ctx context.Context, qs *q.Queries, role string) error {
	raw, err := json.Marshal(role)
	if err != nil {
		return err
	}
	return qs.UpsertSystemState(ctx, q.UpsertSystemStateParams{Key: backupRoleKey, Value: raw})
}

func forgetBackupRole(ctx context.Context, qs *q.Queries, prev string) error {
	if prev == "" {
		return nil
	}
	_, err := qs.DeleteSystemState(ctx, backupRoleKey)
	return err
}
