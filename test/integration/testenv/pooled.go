package testenv

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/config"
)

// ThroughPgBouncer turns cfg, a direct configuration of the database cfg.Name,
// into one whose main pool and control connection go through PgBouncer in
// transaction mode (QUADER_TEST_PG_POOLED=1, see [PgPooled]; the HA legs give
// the control connection a pooler of its own, R-HA-058) and whose session class
// goes straight to PostgreSQL. A transaction-mode pooler cannot carry the session
// settings as startup parameters, so they become role defaults of user in this
// database (R-HA-014), as a deployment does. maint is a connection that may
// ALTER ROLE.
func ThroughPgBouncer(tb testing.TB, cfg config.Database, user string, maint *pgx.Conn) config.Database {
	tb.Helper()
	bport, err := strconv.Atoi(Get(tb, "QUADER_TEST_PG_PGBOUNCER_PORT"))
	if err != nil {
		tb.Fatalf("QUADER_TEST_PG_PGBOUNCER_PORT: %v", err)
	}
	for _, set := range []string{
		"statement_timeout = " + strconv.FormatInt(cfg.Session.StatementTimeout.Milliseconds(), 10),
		"lock_timeout = " + strconv.FormatInt(cfg.Session.LockTimeout.Milliseconds(), 10),
		"idle_in_transaction_session_timeout = " + strconv.FormatInt(cfg.Session.IdleInTransactionSessionTimeout.Milliseconds(), 10),
		"client_connection_check_interval = " + strconv.FormatInt(cfg.Session.ClientConnectionCheckInterval.Milliseconds(), 10),
		"search_path = " + cfg.Schema,
	} {
		if _, err := maint.Exec(context.Background(), "ALTER ROLE "+user+" IN DATABASE "+cfg.Name+" SET "+set); err != nil {
			tb.Fatalf("role default %s: %v", set, err)
		}
	}
	cfg.SessionHost, cfg.SessionPort = cfg.Host, cfg.Port
	cfg.Port = bport
	cfg.ControlHost, cfg.ControlPort = cfg.Host, bport
	cfg.Pooler = config.DatabasePooler{Mode: "transaction", ServerConnections: 20}
	return cfg
}

// PgBouncerClients is the number of PgBouncer's clients connected to the database: the connections of the replicas whose pools go
// through it (ThroughPgBouncer). It asks PgBouncer's admin console, which speaks the simple query protocol only.
func PgBouncerClients(tb testing.TB, database string) int {
	tb.Helper()
	cfg, err := pgx.ParseConfig(PgBouncerDSNFor(tb, "pgbouncer"))
	if err != nil {
		tb.Fatal(err)
	}
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		tb.Fatalf("PgBouncer's admin console: %v", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	rows, err := conn.Query(ctx, "SHOW CLIENTS")
	if err != nil {
		tb.Fatalf("SHOW CLIENTS: %v", err)
	}
	defer rows.Close()
	col := -1
	for i, f := range rows.FieldDescriptions() {
		if f.Name == "database" {
			col = i
		}
	}
	if col < 0 {
		tb.Fatal("SHOW CLIENTS answers no column database")
	}
	n := 0
	for rows.Next() {
		v, err := rows.Values()
		if err != nil {
			tb.Fatal(err)
		}
		if s, _ := v[col].(string); s == database {
			n++
		}
	}
	if err := rows.Err(); err != nil {
		tb.Fatal(err)
	}
	return n
}
