// Package testenv gives integration tests typed access to the endpoints of the
// stack that `make integration-up` starts. Every accessor fails the test with a
// message that names the missing variable and the command that sets it; a test
// never skips for lack of its environment (an integration test without its
// dependencies is a failure, not a pass).
package testenv

import (
	"os"
	"strings"
	"testing"
)

// NewDatabase is what follows the name in the CREATE DATABASE of every database a test makes from nothing: the settings Quader
// starts on (R-HA-013), stated so the database passes whatever locale the server was initialized with.
const NewDatabase = "TEMPLATE template0 ENCODING 'UTF8' LOCALE_PROVIDER libc LC_COLLATE 'C' LC_CTYPE 'C'"

const hint = "run `make integration-up` in the main checkout, then `test/integration/run.sh <packages and flags>` or `test/integration/locked.sh make test-integration` (they take a free instance of the stack, hold its lock and load its env file, .dev/integration/env for instance 1)"

// Get returns the value of a QUADER_TEST_* variable, failing the test if it is unset.
func Get(tb testing.TB, name string) string {
	tb.Helper()
	v := os.Getenv(name)
	if v == "" {
		tb.Fatalf("%s is not set: the integration stack is not configured; %s", name, hint)
	}
	return v
}

// PostgresDSN is the DSN of PostgreSQL, direct.
func PostgresDSN(tb testing.TB) string {
	tb.Helper()
	RequireTLS(tb)
	return Get(tb, "QUADER_TEST_PG_DSN")
}

// PgBouncerDSN is the DSN through PgBouncer in transaction mode.
func PgBouncerDSN(tb testing.TB) string {
	tb.Helper()
	RequireTLS(tb)
	return Get(tb, "QUADER_TEST_PG_PGBOUNCER_DSN")
}

// PgPooled reports whether the suites that support it should open their main
// PostgreSQL pool through PgBouncer in transaction mode instead of direct
// (QUADER_TEST_PG_POOLED=1). The stores must work in both: a transaction-mode
// pooler is a supported deployment (R-ARCH-019, R-HA-058), so CI runs the blob
// and coordination suites once each way.
func PgPooled(tb testing.TB) bool {
	tb.Helper()
	switch strings.ToLower(os.Getenv("QUADER_TEST_PG_POOLED")) {
	case "", "0", "false", "no":
		return false
	case "1", "true", "yes":
		return true
	}
	tb.Fatalf("QUADER_TEST_PG_POOLED must be 1 or 0, got %q", os.Getenv("QUADER_TEST_PG_POOLED"))
	return false
}

// ValkeyLine is the Valkey line under test, "9.0" or "9.1".
func ValkeyLine(tb testing.TB) string { return Get(tb, "QUADER_TEST_VALKEY_LINE") }

// Valkey describes how to reach Valkey through its Sentinels.
type Valkey struct {
	Sentinels        []string // host:port of every Sentinel
	Nodes            []string // host:port of the data nodes, for direct inspection
	PrimaryName      string   // the name in the Sentinels' monitor line
	Username         string   // the least-privilege ACL user of the example rule
	Password         string
	SentinelPassword string
	AdminUsername    string // an unrestricted user, for failover orchestration and ACL LOG
	AdminPassword    string
	CAFile           string // CA that signed the stack's certificate
	KeyPrefix        string
	Containers       []string // container names, primary first: for kill and restart
}

// ValkeyConfig returns the Valkey settings.
func ValkeyConfig(tb testing.TB) Valkey {
	tb.Helper()
	RequireTLS(tb)
	return Valkey{
		Sentinels:        split(Get(tb, "QUADER_TEST_VALKEY_SENTINELS")),
		Nodes:            split(Get(tb, "QUADER_TEST_VALKEY_NODES")),
		PrimaryName:      Get(tb, "QUADER_TEST_VALKEY_PRIMARY_NAME"),
		Username:         Get(tb, "QUADER_TEST_VALKEY_USERNAME"),
		Password:         Get(tb, "QUADER_TEST_VALKEY_PASSWORD"),
		SentinelPassword: Get(tb, "QUADER_TEST_VALKEY_SENTINEL_PASSWORD"),
		AdminUsername:    Get(tb, "QUADER_TEST_VALKEY_ADMIN_USERNAME"),
		AdminPassword:    Get(tb, "QUADER_TEST_VALKEY_ADMIN_PASSWORD"),
		CAFile:           Get(tb, "QUADER_TEST_VALKEY_CA_FILE"),
		KeyPrefix:        Get(tb, "QUADER_TEST_VALKEY_KEY_PREFIX"),
		Containers:       split(Get(tb, "QUADER_TEST_VALKEY_CONTAINERS")),
	}
}

// BastionValkey describes the Bastion's own Valkey of the stack (R-BAS-034): one standalone TLS node, never the main
// installation's, with the users of test/integration/conf/users-bastion.acl.
type BastionValkey struct {
	Address       string // host:port
	Username      string // the Bastion's least-privilege ACL user
	Password      string
	AdminUsername string // an unrestricted user, for reading and rewriting the records the replicas share
	AdminPassword string
	CAFile        string // CA that signed the stack's certificate
}

// BastionValkeyConfig returns the settings of the Bastion's own Valkey.
func BastionValkeyConfig(tb testing.TB) BastionValkey {
	tb.Helper()
	RequireTLS(tb)
	return BastionValkey{
		Address:       Get(tb, "QUADER_TEST_BASTION_VALKEY_ADDRESS"),
		Username:      Get(tb, "QUADER_TEST_BASTION_VALKEY_USERNAME"),
		Password:      Get(tb, "QUADER_TEST_BASTION_VALKEY_PASSWORD"),
		AdminUsername: Get(tb, "QUADER_TEST_BASTION_VALKEY_ADMIN_USERNAME"),
		AdminPassword: Get(tb, "QUADER_TEST_BASTION_VALKEY_ADMIN_PASSWORD"),
		CAFile:        CAFile(tb),
	}
}

// S3 describes the S3 gateway.
type S3 struct {
	Endpoint       string
	Region         string
	AccessKey      string
	SecretKey      string
	BlobsBucket    string // versioning on
	BackupsBucket  string
	ForcePathStyle bool
}

// S3Config returns the object-store settings.
func S3Config(tb testing.TB) S3 {
	tb.Helper()
	RequireTLS(tb)
	return S3{
		Endpoint:       Get(tb, "QUADER_TEST_S3_ENDPOINT"),
		Region:         Get(tb, "QUADER_TEST_S3_REGION"),
		AccessKey:      Get(tb, "QUADER_TEST_S3_ACCESS_KEY"),
		SecretKey:      Get(tb, "QUADER_TEST_S3_SECRET_KEY"),
		BlobsBucket:    Get(tb, "QUADER_TEST_S3_BUCKET_BLOBS"),
		BackupsBucket:  Get(tb, "QUADER_TEST_S3_BUCKET_BACKUPS"),
		ForcePathStyle: Get(tb, "QUADER_TEST_S3_FORCE_PATH_STYLE") == "true",
	}
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
