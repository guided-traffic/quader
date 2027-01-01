package main

import (
	"context"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/app"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/postrestore"
	"github.com/guided-traffic/quader/internal/blob/verify"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/downloadlinks"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/journal/replay"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/secrets"
)

// withoutJournalKeyHelp is the help of --without-journal-key, the same for a restore and for post-restore (Q-HA-589).
const withoutJournalKeyHelp = "a key ID the key ring cannot authenticate journal entries with because the key is lost: go on without these entries, whose revocations are then not repeated; may be repeated"

const postRestoreUsage = "usage: quader admin post-restore --restored-to <RFC 3339 time> [--credentials-file <path>] [--without-journal-key <key id>]... [--skip-revocation-journal] [--json] [--config <file>]"

// postRestoreCmd is quader admin post-restore (R-HA-025 step 4): the clean-up after a platform (PITR) restore. Owned by the
// journal work package: it replaces newPostRestorer.
func postRestoreCmd(args []string, s streams) error {
	c, asJSON := newBackupFlags("admin post-restore", s)
	at := c.fs.String("restored-to", "", "t, the time the platform restore went to, as RFC 3339")
	creds := c.fs.String("credentials-file", "", "credentials that may list object versions, so a delete marker cannot hide a journal entry")
	skip := c.fs.Bool("skip-revocation-journal", false, "skip the journal replay, for the disaster in which the source bucket is gone")
	var without stringList
	c.fs.Var(&without, "without-journal-key", withoutJournalKeyHelp)
	_, flags, names, err := parseBackup(c, args, 0)
	if err != nil {
		return backupExit(err)
	}
	t, perr := time.Parse(time.RFC3339, *at)
	if *at == "" || perr != nil {
		return usageError{postRestoreUsage}
	}
	env, err := openPostRestoreEnv(c, s, flags, names)
	if err != nil {
		return backupExit(err)
	}
	env.json = *asJSON
	pr, err := newPostRestorer(env)
	if err != nil {
		return backupExit(err)
	}
	ctx, stop := env.context()
	defer stop()
	rep, err := pr.PostRestore(ctx, backup.PostRestoreOptions{RestoredTo: t, CredentialsFile: *creds, SkipJournal: *skip, WithoutJournalKeys: without})
	if err != nil {
		return backupExit(err)
	}
	if env.json {
		return env.printJSON(rep)
	}
	for _, step := range rep.Steps {
		if _, err := fmt.Fprintln(s.stdout, step); err != nil {
			return err
		}
	}
	return nil
}

// openPostRestoreEnv loads the configuration as an administration command: post-restore needs the database and the blob
// store, not backup.target, which a platform restore does not touch.
func openPostRestoreEnv(c *commonFlags, s streams, flags, names map[string]string) (*backupEnv, error) {
	loaded, err := c.loadConfig(s, config.CommandAdmin, flags, names)
	if err != nil {
		return nil, backup.Fail(backup.ExitUsage, backup.CodeConfig, err)
	}
	instance := instanceName(s.environ)
	log := observability.NewLogger(loaded.Config.Log, s.stderr, observability.WithIdentity(instance, "admin")).With("component", "admin")
	return &backupEnv{loaded: loaded, cfg: loaded.Config, log: log, instance: instance, stdout: s.stdout, stderr: s.stderr, environ: s.environ}, nil
}

// postRestoreRunner opens the database and the journal when it runs, because the constructor has no context.
type postRestoreRunner struct{ env *backupEnv }

// newPostRestorer builds the PostRestorer of `quader admin post-restore` (R-HA-025 step 4).
func newPostRestorer(env *backupEnv) (backup.PostRestorer, error) {
	return postRestoreRunner{env: env}, nil
}

// PostRestore implements backup.PostRestorer.
func (r postRestoreRunner) PostRestore(ctx context.Context, opts backup.PostRestoreOptions) (*backup.PostRestoreReport, error) {
	cfg := r.env.cfg
	// Before anything is changed: a replay without the key ring would refuse every entry (Q-HA-591).
	var keys *secrets.DerivedKeys
	if !opts.SkipJournal {
		ring, err := secrets.Load(cfg.Secrets)
		if err == nil {
			keys, err = ring.Derive(journal.KeyPurpose, journal.KeySize)
		}
		if err != nil {
			return nil, backup.Fail(backup.ExitUsage, backup.CodeConfig, fmt.Errorf(
				"the revocation journal cannot be authenticated without the key ring (secrets.encryption_key_files): %w; nothing was changed. "+
					"--skip-revocation-journal goes on without the journal, and the revocations newer than the restore point are not repeated", err))
		}
	}
	db, err := postgres.Open(ctx, cfg.Database, r.env.instance, meta.RoleWeb, r.env.log)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rec, err := audit.New(audit.Options{DB: db, Replica: r.env.instance, Config: cfg.Audit, Log: r.env.log, AppLog: r.env.log})
	if err != nil {
		return nil, err
	}
	// The change log writes the rows of the areas the replay changed, so that a pod that is already running learns of them
	// instead of keeping its cached tokens and grants until it restarts (R-HA-025 step 4, audit finding H1). It does not
	// poll: the command holds no replica.
	changes, err := cluster.NewChanges(cluster.ChangesOptions{DB: db.ControlPool(), Config: cfg.Cluster, WatchdogTimeout: cfg.Health.WatchdogTimeout, Log: r.env.log})
	if err != nil {
		return nil, err
	}
	out := outbound.New(cfg.Proxy.Outbound)
	pr := postrestore.New(postrestore.Options{
		DB: db, Recorder: rec, Margin: cfg.Backup.RevocationJournal.ReplayMargin, Log: r.env.log,
		VerifyStorage: func(ctx context.Context) (postrestore.StorageCheck, error) {
			clients, err := connectionClients(ctx, cfg.Storage, out, nil)
			if err != nil {
				return postrestore.StorageCheck{}, err
			}
			rep, err := verify.Run(ctx, verify.Options{DB: verify.PGSource{DB: db}, Connections: verifyConnections(clients), Log: r.env.log})
			if rep == nil {
				return postrestore.StorageCheck{}, err
			}
			return postrestore.StorageCheck{
				Checked: rep.Checked, Missing: rep.Missing, SizeMismatch: rep.SizeMismatch, Unchecked: rep.NotChecked, ItemsAffected: rep.ItemsAffected,
				DamagedCopies: int64(len(rep.Copies)), Unreachable: rep.Unreachable(),
			}, err
		},
		LinksOff: func(ctx context.Context) (bool, error) {
			links := downloadlinks.NewStore(downloadlinks.StoreOptions{Runner: db, Changes: changes, Audit: rec, Log: r.env.log})
			return links.SwitchOff(ctx, audit.Actor{Kind: "system", Name: "post-restore"})
		},
		ClaimMarkers: func(ctx context.Context, installation, incarnation string) ([]string, error) {
			clients, err := connectionClients(ctx, cfg.Storage, out, nil)
			if err != nil {
				return nil, err
			}
			return claimMarkers(ctx, clients, installation, incarnation, time.Now())
		},
		OpenReplayer: func(ctx context.Context, credentialsFile string) (journal.Replayer, error) {
			locs, err := journalLocations(cfg)
			if err != nil {
				return nil, err
			}
			facts, err := db.SystemFacts(ctx)
			if err != nil {
				return nil, err
			}
			auth, err := journal.NewAuthenticator(keys, facts.InstallationID)
			if err != nil {
				return nil, err
			}
			reader, err := replay.OpenJournal(ctx, auth, locs, out, credentialsFile)
			if err != nil {
				return nil, err
			}
			// The platform's entries of a removal and a restore act through the item store with every format's storage hooks (Q-STOR-792).
			content, err := app.ReplayContent(cfg, r.env.log)(ctx, db, rec)
			if err != nil {
				return nil, err
			}
			// No replica runs in this process: the replay's process-wide hooks follow ports over its database (Q-ARCH-1511).
			if err := app.BindReplayHooks(db, rec, r.env.log); err != nil {
				return nil, err
			}
			o := replayOptions(cfg)
			o.DB, o.Reader, o.Recorder, o.Notifier, o.Content, o.Log = db, reader, rec, changes, content, r.env.log
			return replay.New(o), nil
		},
	})
	return pr.PostRestore(ctx, opts)
}

// replayOptions are the options of a journal replay that come from the configuration, the same for a restore of a backup and for
// post-restore.
func replayOptions(cfg *config.Config) replay.Options {
	return replay.Options{
		StorageConnections: storageConnectionIDs(cfg), LocalAdministrator: cfg.Auth.BreakGlass.Username, AdminBinding: authz.HasAdminBinding,
	}
}

// journalLocations are the journals of the installation's own connections, every one of the configuration, the draining ones
// included, whose journal objects stay (storage.md R-STOR-059): the replay of a platform restore merges them by key.
func journalLocations(cfg *config.Config) ([]replay.Location, error) {
	conns, err := config.ResolveConnections(cfg.Storage.Connections, nil)
	if err != nil {
		return nil, err
	}
	locs := make([]replay.Location, 0, len(conns))
	for i, el := range conns {
		locs = append(locs, replay.Location{Connection: el.ID, Client: config.ClientConfig(i, el, cfg.Storage.ObjectStore)})
	}
	return locs, nil
}
