package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/maintenance"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/outbound"
)

const maintenanceUsage = `usage: quader admin maintenance pause-deletions --reason <text> [--json] [--config <file>]
       quader admin maintenance resume-deletions [--json] [--config <file>]

pause-deletions   set the deletion pause: garbage collection, the orphan sweep, retention and cap enforcement delete nothing until it is cleared, for example before a planned restore drill (R-HA-025)
resume-deletions  clear the deletion pause that a post-restore, a restore onto existing blob stores or pause-deletions set, after the restored installation is verified (R-HA-025 step 7; also Resume deletions on Settings › Storage)

exit codes: 0 done (also when the pause was already in the state asked for), 1 failed, 2 usage or configuration, 6 refused: an installation a restore replaced still runs on the object store (backup-and-restore.md Q-BAK-135), 75 temporary (the database could not be reached)`

// maintenanceCmd dispatches quader admin maintenance <command>.
func maintenanceCmd(args []string, s streams) error {
	if len(args) >= 1 {
		switch args[0] {
		case "pause-deletions":
			return deletionsCmd(args[1:], s, true)
		case "resume-deletions":
			return deletionsCmd(args[1:], s, false)
		}
	}
	return usageError{maintenanceUsage}
}

// deletionsCmd is quader admin maintenance pause-deletions and resume-deletions (R-HA-025): it sets or clears the deletion pause
// in system_state with the runtime database role and writes one audit event when the state changed. Repeating a command is safe
// and says that nothing changed.
func deletionsCmd(args []string, s streams, pause bool) error {
	name := "admin maintenance resume-deletions"
	if pause {
		name = "admin maintenance pause-deletions"
	}
	c, asJSON := newBackupFlags(name, s)
	var reason *string
	if pause {
		reason = c.fs.String("reason", "", "why deletions are paused; recorded with the pause")
	}
	_, flags, names, err := parseBackup(c, args, 0)
	if err != nil {
		return backupExit(err)
	}
	if pause && *reason == "" {
		return usageError{maintenanceUsage}
	}
	env, err := openPostRestoreEnv(c, s, flags, names)
	if err != nil {
		return backupExit(err)
	}
	env.json = *asJSON
	ctx, stop := env.context()
	defer stop()
	db, err := postgres.Open(ctx, env.cfg.Database, env.instance, meta.RoleWeb, env.log)
	if err != nil {
		if postgres.IsUnavailable(err) {
			return backup.Fail(backup.ExitTemporary, backup.CodeTemporary, err)
		}
		return backupExit(err)
	}
	defer db.Close()
	rec, err := audit.New(audit.Options{DB: db, Replica: env.instance, Config: env.cfg.Audit, Log: env.log, AppLog: env.log})
	if err != nil {
		return backupExit(err)
	}
	o := maintenance.Options{DB: db, Recorder: rec}
	if !pause {
		o.Predecessors = commandPredecessors(env, db)
	}
	d := maintenance.New(o)
	var st maintenance.Pause
	if pause {
		st, err = d.Pause(ctx, *reason)
	} else {
		st, err = d.Resume(ctx)
	}
	if errors.Is(err, maintenance.ErrPredecessorRunning) {
		return backup.Fail(backup.ExitPrecondition, backup.CodePrecondition, err)
	}
	if err != nil {
		if postgres.IsUnavailable(err) || errors.Is(err, maintenance.ErrPredecessorsUnread) {
			return backup.Fail(backup.ExitTemporary, backup.CodeTemporary, err)
		}
		return backupExit(err)
	}
	if env.json {
		return env.printJSON(st)
	}
	var line string
	switch {
	case pause && st.Changed:
		line = fmt.Sprintf("deletion pause set (%s): garbage collection, the orphan sweep, retention and cap enforcement delete nothing until `quader admin maintenance resume-deletions`", st.Reason)
	case pause:
		line = fmt.Sprintf("deletion pause was already set since %s (%s); left as it is", st.At, st.Reason)
	case st.Changed:
		line = fmt.Sprintf("deletion pause cleared (it was set at %s: %s): deletions resume with the next run of the collector and the sweep", st.At, st.Reason)
	default:
		line = "deletion pause was not set; nothing changed"
	}
	_, err = fmt.Fprintln(s.stdout, line)
	return err
}

// commandPredecessors lists the fresh signs of life of installations a restore displaced on the connections of the configuration, for
// the refusal of resume-deletions (backup-and-restore.md Q-BAK-135), with the incarnation of the database the command opened.
func commandPredecessors(env *backupEnv, db *postgres.DB) func(ctx context.Context) ([]maintenance.Predecessor, error) {
	return func(ctx context.Context) ([]maintenance.Predecessor, error) {
		facts, err := db.SystemFacts(ctx)
		if err != nil {
			return nil, err
		}
		clients, err := connectionClients(ctx, env.cfg.Storage, outbound.New(env.cfg.Proxy.Outbound), nil)
		if err != nil {
			return nil, err
		}
		conns := make([]*blob.Connection, 0, len(clients))
		for _, c := range clients {
			conns = append(conns, blob.NewConnection(config.StorageConnection{ID: c.id, Prefix: &c.prefix}, c.client))
		}
		seen, err := blob.Predecessors(ctx, conns, facts.Incarnation, time.Now())
		if err != nil {
			return nil, err
		}
		out := make([]maintenance.Predecessor, 0, len(seen))
		for _, p := range seen {
			out = append(out, maintenance.Predecessor{Connection: p.Connection, Incarnation: p.Incarnation, SeenAt: p.SeenAt})
		}
		return out, nil
	}
}
