//go:build integration

package login

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/app"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// TestR_AUTH_009_ARemovedProviderEndsItsSessionsAndSynchronizedMemberships: the operator removes a login provider from
// auth.oidc.providers. A replica that no longer lists it refuses its sessions at once, and `quader migrate` with that configuration
// ends and withdraws them and deletes the memberships its group synchronization wrote, as a disabled break-glass account ends its
// sessions and a removed CI issuer revokes its tokens. The memberships of a provider still listed and the manual ones stay.
func TestR_AUTH_009_ARemovedProviderEndsItsSessionsAndSynchronizedMemberships(t *testing.T) {
	e := newEnv(t)
	e.start(1, e.defaultAuth())
	b := e.browser()
	b.mustLogin("corp")
	code, who := b.whoami()
	if code != http.StatusOK {
		t.Fatalf("whoami after the login: %d %v", code, who)
	}
	userID, _ := who["id"].(string)
	ctx := context.Background()
	// The memberships a synchronization of corp and of a provider still listed wrote, and one an administrator added.
	for _, stmt := range []string{
		`INSERT INTO principal (id, kind, name) VALUES (gen_random_uuid(), 'group', 'team-a'), (gen_random_uuid(), 'group', 'team-b')`,
		`INSERT INTO user_group (principal_id, origin) SELECT id, 'oidc' FROM principal WHERE kind = 'group' AND name IN ('team-a', 'team-b')`,
		`INSERT INTO group_membership (group_id, member_id, source)
		   SELECT p.id, $1::uuid, s FROM principal p, unnest(ARRAY['oidc:corp', 'oidc:other', 'manual']) s
		    WHERE p.kind = 'group' AND p.name = 'team-a'`,
		`INSERT INTO group_membership (group_id, member_id, source)
		   SELECT id, $1::uuid, 'oidc:corp' FROM principal WHERE kind = 'group' AND name = 'team-b'`,
	} {
		args := []any{}
		if strings.Contains(stmt, "$1") {
			args = append(args, userID)
		}
		if _, err := e.admin.Exec(ctx, stmt, args...); err != nil {
			t.Fatal(err)
		}
	}

	removed := e.defaultAuth()
	removed.OIDC.Providers = map[string]config.AuthOIDCProvider{"other": e.provider(nil)}
	r := e.addReplicaNoWait("web-without-corp", removed)
	e.mu.Lock()
	e.replicas = []*replica{r}
	e.mu.Unlock()

	t.Run("R-AUTH-009 a replica that does not list the provider refuses its session", func(t *testing.T) {
		b := b.at(t)
		if resp, body := b.get(e.baseURL + "/auth/oidc/corp/start?return_to=/ui/"); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("the start of the removed provider: %d %s", resp.StatusCode, body)
		}
		if code, who := b.whoami(); code != http.StatusUnauthorized {
			t.Fatalf("the session of the removed provider: %d %v, want 401", code, who)
		}
	})

	t.Run("R-AUTH-009 quader migrate ends its sessions and deletes its synchronized memberships", func(t *testing.T) {
		e := e.at(t)
		e.migrate(removed)
		var live, unwithdrawn int
		if err := e.admin.QueryRow(ctx, `SELECT count(*) FILTER (WHERE ended_at IS NULL), count(*) FILTER (WHERE withdrawn_at IS NULL)
		                                   FROM ui_session WHERE provider_id = 'corp'`).Scan(&live, &unwithdrawn); err != nil {
			t.Fatal(err)
		}
		if live != 0 || unwithdrawn != 0 {
			t.Fatalf("sessions of corp: %d live, %d not withdrawn", live, unwithdrawn)
		}
		rows, err := e.admin.Query(ctx, `SELECT p.name || '/' || m.source FROM group_membership m JOIN principal p ON p.id = m.group_id
		                                  WHERE m.member_id = $1::uuid ORDER BY 1`, userID)
		if err != nil {
			t.Fatal(err)
		}
		var kept []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			kept = append(kept, s)
		}
		if len(kept) != 2 || kept[0] != "team-a/manual" || kept[1] != "team-a/oidc:other" {
			t.Fatalf("memberships after the migration: %v", kept)
		}
		var synced, ended int
		if err := e.admin.QueryRow(ctx, `SELECT count(*) FILTER (WHERE action = 'user.groups.synced'), count(*) FILTER (WHERE action = 'auth.session.ended')
		                                   FROM audit_event WHERE actor_type = 'system' AND actor_name = 'configuration'`).Scan(&synced, &ended); err != nil {
			t.Fatal(err)
		}
		if synced != 1 || ended != 1 {
			t.Fatalf("events of the migration: %d user.groups.synced, %d auth.session.ended, want one each", synced, ended)
		}
	})
}

// migrate runs `quader migrate up` in the test process with the auth section given, as the command composes it
// (app.DeclaredState).
func (e *env) migrate(auth config.Auth) {
	e.t.Helper()
	cfg := &config.Config{Database: e.direct, Auth: auth}
	cfg.Server.BaseURL = e.baseURL
	cfg.CI.Token.MaxTTL = time.Hour
	cfg.CI.Mappings.CacheSafetyTTL, cfg.CI.SigningKeys.CacheSafetyTTL = 10*time.Minute, 10*time.Minute
	cfg.Cluster = config.Cluster{EpochPollInterval: time.Second, EpochMaxStaleness: 20 * time.Second, ChangeRetention: time.Hour}
	cfg.Health.WatchdogTimeout = 30 * time.Second
	cfg.Audit = config.Audit{AsyncBuffer: 100, RetentionDays: 365}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := postgres.Migrate(ctx, e.direct, postgres.MigrateOptions{
		Instance: "it-migrate", Version: "0.1.0", Log: quiet, AuditRetentionDays: &cfg.Audit.RetentionDays,
		Migrate:  config.Migrate{AdvisoryLockWait: 20 * time.Second, DDLLockTimeout: 2 * time.Second, DDLLockRetries: 3},
		Declared: app.DeclaredState(cfg, "it-migrate", quiet),
	}); err != nil {
		e.t.Fatalf("migrate: %v", err)
	}
}
