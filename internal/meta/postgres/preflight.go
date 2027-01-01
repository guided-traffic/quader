package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// minServerVersion is the oldest PostgreSQL Quader starts on, as server_version_num (R-HA-013, Q-HA-2).
const minServerVersion = 180000

// serverChecks is the part of the preflight that every process runs (R-HA-013, R-HA-014): server version, encoding, the
// database's collation and character type, and the runtime role. Replicas run it in Open, the migration Job in Migrate, the
// backup Job through Open with the role backup, a restore in its check 6.
func serverChecks(ctx context.Context, db q.DBTX, cfg config.Database) (q.ServerInfoRow, error) {
	qs := q.New(db)
	info, err := qs.ServerInfo(ctx)
	if err != nil {
		return info, err
	}
	if info.VersionNum < minServerVersion {
		return info, fmt.Errorf("PostgreSQL %s is older than the supported minimum %d (server_version_num %d)",
			info.Version, minServerVersion/10000, info.VersionNum)
	}
	if !strings.EqualFold(info.Encoding, "UTF8") {
		return info, fmt.Errorf("the database encoding is %s, Quader needs UTF8; %s", info.Encoding, createDatabaseHint(cfg.Name))
	}
	loc, err := qs.DatabaseLocale(ctx)
	if err != nil {
		return info, err
	}
	if found, ok := localeFits(loc); !ok {
		return info, fmt.Errorf("the database %q %s: an index on text would follow rules that an update of PostgreSQL, the operating "+
			"system or ICU can change under it, and then miss or duplicate rows; Quader needs a database that orders and classifies "+
			"text like C (LC_COLLATE 'C' and LC_CTYPE 'C', with the provider libc or the provider builtin and its locale C; R-HA-013); %s",
			cfg.Name, found, createDatabaseHint(cfg.Name))
	}
	if info.IsSuperuser && !cfg.Preflight.AllowSuperuser {
		return info, fmt.Errorf("the database role %q is a superuser; Quader refuses it unless database.preflight.allow_superuser is true", info.RoleName)
	}
	return info, nil
}

// localeFits decides whether the database's default collation and character type are C's, which order by bytes and classify
// ASCII only, the same in every version of PostgreSQL and every library (Q-HA-510). LC_COLLATE and LC_CTYPE are C or POSIX for
// every provider: the text search parser reads LC_CTYPE whatever the provider. The provider is libc, or builtin with its locale C;
// builtin's C.UTF-8 and PG_UNICODE_FAST take their character type from PostgreSQL's Unicode tables, which change with a major
// version under the indexes on lower(), and ICU's rules change with the ICU library. found names what the database has.
func localeFits(loc q.DatabaseLocaleRow) (found string, ok bool) {
	isC := func(s string) bool { return s == "C" || s == "POSIX" }
	var provider string
	ok = isC(loc.LcCollate) && isC(loc.LcCtype)
	switch loc.Provider {
	case "c":
		provider = "the provider libc"
	case "b":
		provider = fmt.Sprintf("the provider builtin with the locale '%s'", loc.ProviderLocale)
		ok = ok && loc.ProviderLocale == "C"
	case "i":
		provider = fmt.Sprintf("the provider ICU with the locale '%s'", loc.ProviderLocale)
		ok = false
	default:
		provider = fmt.Sprintf("the unknown provider '%s'", loc.Provider)
		ok = false
	}
	return fmt.Sprintf("has %s, LC_COLLATE '%s' and LC_CTYPE '%s'", provider, loc.LcCollate, loc.LcCtype), ok
}

// createDatabaseHint is the statement that creates a database Quader starts on, for the messages of the encoding and the
// collation (R-HA-013).
func createDatabaseHint(name string) string {
	return fmt.Sprintf("create one with CREATE DATABASE %s TEMPLATE template0 ENCODING 'UTF8' LOCALE_PROVIDER libc LC_COLLATE 'C' "+
		"LC_CTYPE 'C' (CloudNativePG: bootstrap.initdb with localeCollate: C and localeCType: C) and, for an installation that "+
		"has data, restore its backup there", pgx.Identifier{name}.Sanitize())
}

// preflight runs when a replica opens its pools.
func (db *DB) preflight(ctx context.Context) error {
	conn, err := db.control.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	info, err := serverChecks(ctx, conn, db.cfg)
	if err != nil {
		return err
	}
	if err := checkBookkeeping(ctx, conn, db.cfg.Schema, info); err != nil {
		return err
	}
	// The backup role reads every table, the partitions of audit_event included (R-BAK-015): the rule is the runtime role's.
	if db.role != meta.RoleBackup {
		if err := checkAuditGrants(ctx, conn, db.cfg.Schema, info); err != nil {
			return err
		}
	}
	owner, err := q.New(conn).SchemaOwnedBy(ctx, db.cfg.Schema)
	switch {
	case err == nil && owner == info.RoleName:
		db.log.Warn("the runtime role owns the schema (single-role mode): a SQL injection would have DDL rights",
			"role", info.RoleName, "schema", db.cfg.Schema)
	case err != nil && !isNoRows(err):
		return err
	}
	if db.cfg.Pooler.Mode == "transaction" {
		if err := checkRoleDefaults(ctx, conn, db.cfg, "control"); err != nil {
			return err
		}
		mc, err := db.main.Acquire(ctx)
		if err != nil {
			return err
		}
		defer mc.Release()
		return checkRoleDefaults(ctx, mc, db.cfg, "request")
	}
	return nil
}

// auditGrantStep is the migration that creates the audit objects and narrows the runtime role's privileges on them.
const auditGrantStep = 6

// checkAuditGrants refuses a runtime role whose privileges on the audit objects differ from R-HA-014's: a surplus GRANT re-opens
// the append-only trail (an UPDATE or DELETE on audit_event, a write on audit_policy, a privilege on a partition), and a missing one
// breaks the writer or the partition maintenance. A superuser, the owner of the objects (single-role mode, the migration role) and a
// database that has not reached migration 6 are skipped. The error names the REVOKE or GRANT that fixes each.
func checkAuditGrants(ctx context.Context, db q.DBTX, schema string, info q.ServerInfoRow) error {
	if info.IsSuperuser {
		return nil
	}
	qs := q.New(db)
	if applied, err := stepApplied(ctx, qs, auditGrantStep); err != nil || !applied {
		return err
	}
	problems, err := qs.AuditGrantProblems(ctx, schema)
	if err != nil || len(problems) == 0 {
		return err
	}
	fixes := make([]string, 0, len(problems))
	for _, p := range problems {
		obj := p.Object
		if p.Privilege == "EXECUTE" {
			obj = "FUNCTION " + obj
		}
		if p.Surplus {
			fixes = append(fixes, fmt.Sprintf("REVOKE %s ON %s FROM %s", p.Privilege, obj, info.RoleName))
		} else {
			fixes = append(fixes, fmt.Sprintf("GRANT %s ON %s TO %s", p.Privilege, obj, info.RoleName))
		}
	}
	return fmt.Errorf("the database role %q holds privileges on the audit objects that R-HA-014 does not give it, or lacks ones it needs "+
		"(the audit trail is append-only for the runtime role); fix them: %s", info.RoleName, strings.Join(fixes, "; "))
}

// stepApplied reports whether the migration of the version has been applied; false on a database without the bookkeeping.
func stepApplied(ctx context.Context, qs *q.Queries, version int) (bool, error) {
	found, err := qs.TableExists(ctx, "schema_migration")
	if err != nil || !found {
		return false, err
	}
	steps, err := qs.ListAppliedSteps(ctx)
	if err != nil {
		return false, err
	}
	for _, s := range steps {
		if int(s.Version) == version {
			return true, nil
		}
	}
	return false, nil
}

// bookkeepingRevokeStep is the migration that takes the write privileges on
// schema_migration and schema_state away from the runtime role.
const bookkeepingRevokeStep = 5

// checkBookkeeping refuses a runtime role that can write the migration
// bookkeeping although the migration that revoked it has been applied: a later
// GRANT (or a restored dump) re-opened it, and with it the compatibility gate
// and the checksums of R-HA-018 can be rewritten by the application. A
// superuser or the owner of the tables is not a runtime role in this sense and
// is skipped (the owner case is warned about by preflight); so is a database
// that has not reached the step, which a pre-upgrade Job is about to migrate.
func checkBookkeeping(ctx context.Context, db q.DBTX, schema string, info q.ServerInfoRow) error {
	if info.IsSuperuser {
		return nil
	}
	qs := q.New(db)
	found, err := qs.TableExists(ctx, "schema_migration")
	if err != nil || !found {
		return err
	}
	steps, err := qs.ListAppliedSteps(ctx)
	if err != nil {
		return err
	}
	applied := false
	for _, s := range steps {
		if int(s.Version) == bookkeepingRevokeStep {
			applied = true
		}
	}
	if !applied {
		return nil
	}
	writable, err := qs.WritableBookkeeping(ctx, schema)
	if err != nil || len(writable) == 0 {
		return err
	}
	return fmt.Errorf("the database role %q can write %s, which only the migration role may (migration %05d revoked it); "+
		"revoke it again: REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON %s FROM %s",
		info.RoleName, strings.Join(writable, " and "), bookkeepingRevokeStep, strings.Join(writable, ", "), info.RoleName)
}

// checkRoleDefaults verifies, on a pooled connection, that the five session
// settings that cannot travel as startup parameters through a transaction-mode
// pooler come from the runtime login's role defaults (R-HA-058, R-HA-014).
// client_connection_check_interval is one of them because a pooler is where a
// cancel request can be dropped: an instance that does not hold the client
// drops it, and the statement ends only once the server sees its client gone
// (Q-ARCH-1041).
func checkRoleDefaults(ctx context.Context, db q.DBTX, cfg config.Database, endpoint string) error {
	rows, err := q.New(db).SessionSettings(ctx)
	if err != nil {
		return err
	}
	want := map[string]string{
		"statement_timeout":                   strconv.FormatInt(cfg.Session.StatementTimeout.Milliseconds(), 10),
		"lock_timeout":                        strconv.FormatInt(cfg.Session.LockTimeout.Milliseconds(), 10),
		"idle_in_transaction_session_timeout": strconv.FormatInt(cfg.Session.IdleInTransactionSessionTimeout.Milliseconds(), 10),
		"client_connection_check_interval":    strconv.FormatInt(cfg.Session.ClientConnectionCheckInterval.Milliseconds(), 10),
		"search_path":                         cfg.Schema,
	}
	var problems []string
	for _, r := range rows {
		w, ok := want[r.Name]
		if !ok {
			continue
		}
		got := strings.ReplaceAll(r.Setting, `"`, "")
		if got != w {
			problems = append(problems, fmt.Sprintf("%s is %q, want %q", r.Name, r.Setting, w))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	info, _ := q.New(db).ServerInfo(ctx)
	return fmt.Errorf("through the transaction-mode pooler (%s endpoint) the login %q lacks its role defaults: %s; "+
		"set them with ALTER ROLE %s IN DATABASE %s SET ... (R-HA-014, R-HA-058)",
		endpoint, info.RoleName, strings.Join(problems, "; "), info.RoleName, cfg.Name)
}

// ErrSessionState is returned when a session-scoped connection lands on a pooler
// that does not keep session state (R-ARCH-017).
var ErrSessionState = errors.New("session connection must keep session state; set database.session_host to a direct or session-mode endpoint")

// sessionStateError is ErrSessionState with the connection failure that revealed
// it. Its message is ErrSessionState's, so the process exits with the text of
// R-ARCH-017; the cause stays available to errors.Unwrap and the log.
type sessionStateError struct{ cause error }

func (e *sessionStateError) Error() string   { return ErrSessionState.Error() }
func (e *sessionStateError) Unwrap() []error { return []error{ErrSessionState, e.cause} }

// refusedStartupParameter maps the failure a pooler gives a session connection:
// PgBouncer refuses the startup parameters (statement_timeout and the others)
// that session classes send, with SQLSTATE 08P01. That already proves the
// endpoint is a pooler.
func refusedStartupParameter(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "08P01" && strings.Contains(pe.Message, "unsupported startup parameter") {
		return &sessionStateError{cause: err}
	}
	return err
}

// sessionGuard runs SELECT pg_backend_pid() five times, outside a transaction,
// on one connection. If the values differ, the endpoint is a transaction-mode
// pooler. It is a guard, not a proof (R-ARCH-017).
func sessionGuard(ctx context.Context, db q.DBTX) error {
	var first int32
	for i := 0; i < 5; i++ {
		var pid int32
		if err := db.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
			return err
		}
		if i == 0 {
			first = pid
		} else if pid != first {
			return ErrSessionState
		}
	}
	return nil
}

// checkLeaseEndpoint runs the guard on a lease-pool connection before the
// replica takes its first lease.
func (db *DB) checkLeaseEndpoint(ctx context.Context) error {
	return db.retry.do(ctx, func() error {
		conn, err := db.lease.Acquire(ctx)
		if err != nil {
			return refusedStartupParameter(err)
		}
		defer conn.Release()
		return sessionGuard(ctx, conn)
	})
}

// Connection budget of R-HA-016.
const (
	// migrationConns is the migration Job's share.
	migrationConns = 2
	// backupConns is the backup Job's share once per cluster: 2 + backup.database.parallel
	// with its default of 2 (R-BAK-005).
	backupConns = 4
)

// Budget is the connection count the PostgreSQL server must allow (R-HA-016).
type Budget struct {
	WebMax, WorkerMax int
	Pooled            int // the main pools: declared pooler server connections, or replicas x max_conns
	Session           int // lease pools: worker replicas x lease_pool_size
	Migration, Backup int
	Reserved          int // database.preflight.reserved_connections
	SuperuserReserved int // the server's superuser_reserved_connections
	Total             int
}

// ConnectionBudget computes the formula of R-HA-016. webMax and workerMax are the
// replica maxima the chart passes to the migration Job.
func ConnectionBudget(c config.Database, webMax, workerMax, superuserReserved int) Budget {
	b := Budget{
		WebMax: webMax, WorkerMax: workerMax, Migration: migrationConns, Backup: backupConns,
		Reserved: c.Preflight.ReservedConnections, SuperuserReserved: superuserReserved,
	}
	if c.Pooler.Mode == "transaction" {
		b.Pooled = c.Pooler.ServerConnections
	} else {
		b.Pooled = (webMax + workerMax) * c.Pool.MaxConns
	}
	b.Session = workerMax * c.LeasePoolSize
	b.Total = b.Pooled + b.Session + b.Migration + b.Backup + b.Reserved + b.SuperuserReserved
	return b
}

// checkBudget compares the budget with max_connections. With the replica counts
// unset (0 and 0) there is nothing to compare and the check says so.
func checkBudget(c config.Database, maxConnections, superuserReserved int, log *slog.Logger) error {
	web, viaAlias := c.Preflight.Serving()
	worker := c.Preflight.ExpectedWorkerReplicas
	if viaAlias {
		log.Warn("database.preflight.expected_web_replicas is deprecated and read as expected_serving_replicas; set the new key (R-ARCH-025, Q-HA-77)")
	}
	if web+worker == 0 {
		log.Info("connection budget not checked: database.preflight.expected_serving_replicas and expected_worker_replicas are not set")
		return nil
	}
	b := ConnectionBudget(c, web, worker, superuserReserved)
	if b.Total <= maxConnections {
		log.Info("connection budget ok", "required", b.Total, "max_connections", maxConnections)
		return nil
	}
	msg := fmt.Sprintf("the connection budget needs %d connections but the server allows %d (max_connections): "+
		"main pools %d, lease pools %d, migration %d, backup %d, reserved %d, superuser reserved %d (R-HA-016)",
		b.Total, maxConnections, b.Pooled, b.Session, b.Migration, b.Backup, b.Reserved, b.SuperuserReserved)
	if c.Preflight.ConnectionBudget == "warn" {
		log.Warn(msg)
		return nil
	}
	return errors.New(msg)
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
