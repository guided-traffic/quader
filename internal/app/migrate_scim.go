package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// maxSCIMTokenFile bounds the file of a declared connector token: the token is 57 characters, the rest is the room of a line break.
const maxSCIMTokenFile = 1024

// SCIMStep is the application of auth.scim as a step of its own (postgres.MigrateOptions.Declared), with the writers DeclaredState
// builds: what a test runs without the rest of the declared state (R-AUTH-039, Q-AUTH-660, Q-AUTH-661).
func SCIMStep(cfg *config.Config, instance string, log *slog.Logger) func(context.Context, *postgres.MigrationSession) error {
	return func(ctx context.Context, s *postgres.MigrationSession) error {
		changes, err := cluster.NewChanges(cluster.ChangesOptions{
			DB: s.DBTX(), Config: cfg.Cluster, WatchdogTimeout: cfg.Health.WatchdogTimeout, Log: log,
		})
		if err != nil {
			return err
		}
		recorder, err := audit.New(audit.Options{DB: s, Replica: instance, Config: cfg.Audit, Log: log, AppLog: log})
		if err != nil {
			return err
		}
		return applyDeclaredSCIM(ctx, s, changes, recorder, cfg, log)
	}
}

// applyDeclaredSCIM applies auth.scim in one transaction of the migration session, with the actor system:configuration: while
// enabled it creates and marks the connector account scim, and the connector's token follows auth.scim.token_file - stored when
// declared and new, the one live secret while declared, revoked when no longer declared. The file is read and checked before any
// write, so a missing file or a value that is not a service-account token stops the run and writes nothing. Disabled, the connector
// stays (with the users and groups SCIM made) and only a declared token that is no longer declared is revoked.
func applyDeclaredSCIM(ctx context.Context, s *postgres.MigrationSession, changes *cluster.Changes, recorder audit.Recorder, cfg *config.Config, log *slog.Logger) error {
	sc := cfg.Auth.SCIM
	var declared *token.DeclaredBastionToken
	if sc.TokenFile != "" {
		tok, err := readDeclaredSCIMToken(sc.TokenFile)
		if err != nil {
			return fmt.Errorf("auth.scim.token_file: %w", err)
		}
		declared = &tok
	}
	caches, err := cache.NewRegistry(nil, nil)
	if err != nil {
		return err
	}
	tokenCfg := cfg.Auth.Tokens
	if tokenCfg.CacheTTL <= 0 {
		tokenCfg.CacheTTL = time.Minute
	}
	tokens := token.NewService(token.ServiceOptions{
		DB: s, Notifier: changes, Recorder: recorder, Cache: caches, Gate: principal.Gate{Bound: cfg.Auth.RevocationBound},
		Tokens: tokenCfg, Scope: TokenScopeOptions(cfg), Log: log,
	})
	mgr := principal.NewManager(principal.ManagerOptions{DB: s, Notifier: changes, Recorder: recorder, BreakGlassName: cfg.Auth.BreakGlass.Username})
	c := principal.Caller{Actor: authz.ConfigurationActor()}
	var res token.SCIMDeclaredResult
	var created, present bool
	if err := s.InTx(ctx, func(tx meta.Tx) error {
		var acct principal.ServiceAccount
		var err error
		if sc.Enabled {
			acct, created, err = mgr.EnsureSCIMConnectorTx(ctx, tx, c)
			present = err == nil
		} else {
			acct, present, err = principal.SCIMConnectorTx(ctx, tx)
		}
		if err != nil || !present {
			return err
		}
		res, err = tokens.ApplyDeclaredSCIMTx(ctx, tx, c, acct, declared)
		return err
	}); err != nil {
		return fmt.Errorf("auth.scim: %w", err)
	}
	if sc.Enabled || present {
		log.Info("the SCIM connector of the configuration applied", "enabled", sc.Enabled, "connector_created", created,
			"token_declared", declared != nil, "token_stored", res.Stored, "tokens_revoked", res.Revoked)
	}
	if declared != nil && !sc.Enabled {
		log.Warn("auth.scim.token_file is set while auth.scim.enabled is false: the SCIM routes answer 404 until it is enabled")
	}
	return nil
}

// readDeclaredSCIMToken reads the connector's declared token file as readDeclaredBastionToken reads a Bastion's: the value with the
// trailing line break removed. The error names the path, never the value.
func readDeclaredSCIMToken(path string) (token.DeclaredBastionToken, error) {
	f, err := os.Open(path) //nolint:gosec // G304: the path is auth.scim.token_file, set by the chart
	if err != nil {
		return token.DeclaredBastionToken{}, fmt.Errorf("cannot read %s: %w", path, unwrapPathError(err))
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxSCIMTokenFile+1))
	if err != nil {
		return token.DeclaredBastionToken{}, fmt.Errorf("cannot read %s: %w", path, unwrapPathError(err))
	}
	if len(b) > maxSCIMTokenFile {
		return token.DeclaredBastionToken{}, fmt.Errorf("%s is larger than %d bytes: it does not hold a token", path, maxSCIMTokenFile)
	}
	raw := strings.TrimRight(string(b), "\r\n")
	if raw == "" {
		return token.DeclaredBastionToken{}, fmt.Errorf("%s is empty: put a token in it (quader admin scim token generate)", path)
	}
	tok, err := token.ParseDeclaredSCIM(raw)
	if err != nil {
		return token.DeclaredBastionToken{}, fmt.Errorf("%s: %w; make one with quader admin scim token generate", path, err)
	}
	return tok, nil
}
