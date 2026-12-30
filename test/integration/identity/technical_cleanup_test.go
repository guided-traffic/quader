//go:build integration

package identity

import (
	"context"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// gatedDB runs the statement sent as gated in every transaction: a connection takes a prepared statement of the name first, and the
// name is the text the product sends.
type gatedDB struct {
	*postgres.DB
	sent, gated string
}

func (g gatedDB) InTx(ctx context.Context, fn func(meta.Tx) error) error {
	return g.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, _ := postgres.Unwrap(tx)
		if _, err := ptx.Conn().Prepare(ctx, g.sent, g.gated); err != nil {
			return err
		}
		defer func() { _ = ptx.Conn().Deallocate(ctx, g.sent) }()
		return fn(tx)
	})
}

// identityQuery is the text of a constant of the generated identity queries, as the product sends it.
func identityQuery(t *testing.T, name string) string {
	t.Helper()
	src, err := os.ReadFile("../../../internal/meta/postgres/q/identity.sql.go")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)const " + name + " = `([^`]*)`").FindSubmatch(src)
	if m == nil {
		t.Fatalf("no query %s", name)
	}
	return string(m[1])
}

// endedTechnical is the technical token name of acct whose last secret the retention deleted.
func (e *env) endedTechnical(r *replica, acct principal.ServiceAccount, name string) {
	e.t.Helper()
	if _, err := r.tokens.IssueTechnical(context.Background(), acct, token.TechnicalCreate{Request: token.CreateRequest{Caller: admin, Via: "admin-cli", Admin: true}, Name: name}); err != nil {
		e.t.Fatal(err)
	}
	e.exec(`DELETE FROM api_token WHERE principal_id = $1::uuid`, acct.ID)
}

// cleanupStatements runs what token-cleanup runs for ended technical tokens in tx and returns how many it deleted.
func cleanupStatements(ctx context.Context, tx pgx.Tx) (int64, error) {
	ids, err := q.New(tx).IdentityLockEndedTechnicalTokens(ctx, 1000)
	if err != nil {
		return 0, err
	}
	return q.New(tx).IdentityDeleteEndedTechnicalTokens(ctx, ids)
}

func (r *replica) connector() principal.ServiceAccount {
	r.t.Helper()
	var acct principal.ServiceAccount
	if err := r.db.InTx(context.Background(), func(tx meta.Tx) error {
		var err error
		acct, _, err = r.manager.EnsureSCIMConnectorTx(context.Background(), tx, admin)
		return err
	}); err != nil {
		r.t.Fatal(err)
	}
	return acct
}

func (r *replica) declareSCIM(raw string) (token.SCIMDeclaredResult, error) {
	d, err := token.ParseDeclaredSCIM(raw)
	if err != nil {
		return token.SCIMDeclaredResult{}, err
	}
	var res token.SCIMDeclaredResult
	err = r.db.InTx(context.Background(), func(tx meta.Tx) error {
		acct, _, err := principal.SCIMConnectorTx(context.Background(), tx)
		if err != nil {
			return err
		}
		res, err = r.tokens.ApplyDeclaredSCIMTx(context.Background(), tx, admin, acct, &d)
		return err
	})
	return res, err
}

func (r *replica) newSecret(acct principal.ServiceAccount, name string) (token.Created, error) {
	var c token.Created
	err := r.db.InTx(context.Background(), func(tx meta.Tx) error {
		var err error
		c, err = r.tokens.NewSecretTx(context.Background(), tx, acct, name, token.CreateRequest{Caller: admin, Via: "admin-cli", Admin: true})
		return err
	})
	return c, err
}

// TestR_AUTH_045_ANewSecretSurvivesTheCleanup: a technical token whose last secret the retention deleted gets a new secret while
// token-cleanup has already read that it has none and has not locked it yet. The token and the secret stay, and the secret
// authenticates.
func TestR_AUTH_045_ANewSecretSurvivesTheCleanup(t *testing.T) {
	e := newEnv(t)
	r := e.newReplica("a", replicaOpts{valkey: vkDead})
	acct := r.serviceAccount("bot")
	e.endedTechnical(r, acct, "nightly")
	e.endedTechnical(r, r.serviceAccount("gone"), "nightly")

	const gate, noSecret = 45045, "WHERE a.technical_token_id = x.id)"
	sent := identityQuery(t, "identityLockEndedTechnicalTokens")
	gated := strings.Replace(sent, noSecret, noSecret+" AND pg_advisory_xact_lock_shared("+strconv.Itoa(gate)+")::text IS NOT NULL", 1)
	if gated == sent {
		t.Fatalf("the statement has no %q: put the gate after its look at the secrets", noSecret)
	}
	caches, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	cleaner := token.NewService(token.ServiceOptions{
		DB: gatedDB{DB: r.db, sent: sent, gated: gated}, Notifier: r.changes, Recorder: r.recorder, Cache: caches, Tokens: r.tokenCfg, Log: quiet,
	})
	e.exec(`SELECT pg_advisory_lock($1)`, gate)
	cleaned := make(chan error, 1)
	go func() {
		_, err := cleaner.Cleanup(context.Background())
		cleaned <- err
	}()
	waitFor(t, "the cleanup waits after its look at the secrets", 20*time.Second, func() bool {
		return e.scalar(`SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND objid = $1 AND NOT granted`, gate) > 0
	})
	created, err := r.newSecret(acct, "nightly")
	if err != nil {
		t.Fatal(err)
	}
	e.exec(`SELECT pg_advisory_unlock($1)`, gate)
	if err := <-cleaned; err != nil {
		t.Fatal(err)
	}
	if n := e.scalar(`SELECT count(*) FROM api_token WHERE id = $1::uuid`, created.Record.ID); n != 1 {
		t.Fatalf("%d rows of the new secret after the cleanup, want 1", n)
	}
	if _, err := r.bearer(created.Secret, "/x"); err != nil {
		t.Errorf("the new secret does not authenticate: %v", err)
	}
	if n := e.scalar(`SELECT count(*) FROM technical_token`); n != 1 {
		t.Errorf("%d technical tokens, want the one with a secret", n)
	}
}

// TestR_AUTH_039_TheDeclaredSecretSurvivesTheCleanup: token-cleanup runs between the look of the declared SCIM secret at the
// connector's technical token and its insert. The secret is stored, under the technical token it found.
func TestR_AUTH_039_TheDeclaredSecretSurvivesTheCleanup(t *testing.T) {
	e := newEnv(t)
	r := e.newReplica("a", replicaOpts{valkey: vkDead})
	e.endedTechnical(r, r.connector(), token.SCIMTechnicalName)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := e.st.admin(t, e.db).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `LOCK TABLE quader.api_token IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		res token.SCIMDeclaredResult
		err error
	}
	declared := generated(t)
	done := make(chan outcome, 1)
	go func() {
		res, err := r.declareSCIM(declared)
		done <- outcome{res, err}
	}()
	waitFor(t, "the declared secret's insert waits", 20*time.Second, func() bool {
		return e.scalar(`SELECT count(*) FROM pg_locks WHERE relation = 'quader.api_token'::regclass AND NOT granted`) > 0
	})
	if _, err := tx.Exec(ctx, `SET LOCAL search_path = `+schemaName); err != nil {
		t.Fatal(err)
	}
	if _, err := cleanupStatements(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if o := <-done; o.err != nil || !o.res.Stored {
		t.Fatalf("the declared secret: %+v, %v", o.res, o.err)
	}
	if n := e.scalar(`SELECT count(*) FROM api_token WHERE technical_token_id IS NOT NULL`); n != 1 {
		t.Errorf("%d secrets of the connector, want 1", n)
	}
}

// TestR_AUTH_045_WhoMeetsTheCleanupWaitsForIt: token-cleanup has taken a technical token and not committed. A new secret waits and
// finds no token (404), as after the cleanup; whoever creates a missing token creates it anew: the declared SCIM secret, the SCIM
// secret of the settings page and the command line's.
func TestR_AUTH_045_WhoMeetsTheCleanupWaitsForIt(t *testing.T) {
	e := newEnv(t)
	r := e.newReplica("a", replicaOpts{valkey: vkDead})
	bot, connector := r.serviceAccount("bot"), r.connector()
	for _, tc := range []struct {
		name, technical string
		acct            principal.ServiceAccount
		issue           func() error
		gone            bool
	}{
		{name: "a new secret", technical: "nightly", acct: bot, gone: true, issue: func() error {
			_, err := r.newSecret(bot, "nightly")
			return err
		}},
		{name: "the command line", technical: "nightly", acct: bot, issue: func() error {
			_, err := r.tokens.IssueTechnical(context.Background(), bot, token.TechnicalCreate{Request: token.CreateRequest{Caller: admin, Via: "admin-cli", Admin: true}, Name: "nightly"})
			return err
		}},
		{name: "the declared SCIM secret", technical: token.SCIMTechnicalName, acct: connector, issue: func() error {
			_, err := r.declareSCIM(generated(t))
			return err
		}},
		{name: "the issued SCIM secret", technical: token.SCIMTechnicalName, acct: connector, issue: func() error {
			_, err := r.tokens.IssueSCIM(context.Background(), admin, connector, "ui")
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := e.at(t)
			e.exec(`DELETE FROM technical_token`)
			e.endedTechnical(r.at(t), tc.acct, tc.technical)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			tx, err := e.st.admin(t, e.db).Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(context.Background()) }()
			if _, err := tx.Exec(ctx, `SET LOCAL search_path = `+schemaName); err != nil {
				t.Fatal(err)
			}
			if n, err := cleanupStatements(ctx, tx); err != nil || n != 1 {
				t.Fatalf("the cleanup deleted %d: %v", n, err)
			}
			done := make(chan error, 1)
			go func() { done <- tc.issue() }()
			pid := tx.Conn().PgConn().PID()
			waitFor(t, "the issue waits for the cleanup", 20*time.Second, func() bool {
				return e.scalar(`SELECT count(*) FROM pg_stat_activity WHERE $1::int = ANY(pg_blocking_pids(pid))`, pid) > 0
			})
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			err = <-done
			if tc.gone {
				if ee, ok := errs.As(err); !ok || ee.Status() != http.StatusNotFound {
					t.Fatalf("%v, want 404", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if n := e.scalar(`SELECT count(*) FROM api_token a JOIN technical_token t ON t.id = a.technical_token_id WHERE t.name = $1`, tc.technical); n != 1 {
				t.Errorf("%d secrets under a new technical token, want 1", n)
			}
		})
	}
}
