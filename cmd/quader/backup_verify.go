package main

import (
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/verify"
	"github.com/guided-traffic/quader/internal/buildinfo"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/secrets"
	"github.com/guided-traffic/quader/internal/termtext"
)

// backupVerifyCmd is quader backup verify (R-BAK-019). Owned by the target work package: it replaces newVerifier.
func backupVerifyCmd(args []string, s streams) error {
	c, asJSON := newBackupFlags("verify", s)
	latest := c.fs.Bool("latest", false, "verify the newest complete backup")
	all := c.fs.Bool("all", false, "verify every complete backup")
	deep := c.fs.Bool("deep", false, "download every pool object and recompute its SHA-256")
	bps := c.fs.Int64("bytes-per-second", 0, "throttle the downloads of --deep; 0 is unlimited")
	identity := c.fs.String("identity-file", "", "a file of post-quantum age identities (the output of age-keygen -pq), one of which opens a backup encrypted client-side; without one such a backup is checked by its stored bytes, and a wrong one is exit 6 (R-BAK-027)")
	ring := c.fs.String("key-ring", "", "with --deep: a directory of the key ring's *.key files, which opens the storage keys the backup holds, so that every encrypted pool object is read and authenticated (R-BAK-031)")
	trigger := c.fs.String("trigger", string(backup.TriggerManual), "who started the verification: schedule or manual; the chart's CronJob <fullname>-backup-verify passes schedule, and a scheduled verification that cannot be recorded fails")
	pos, flags, names, err := parseBackup(c, args, 1)
	if err != nil {
		return err
	}
	if *trigger != string(backup.TriggerSchedule) && *trigger != string(backup.TriggerManual) {
		return usageError{backupUsage}
	}
	selected := 0
	for _, b := range []bool{*latest, *all, len(pos) == 1} {
		if b {
			selected++
		}
	}
	if selected != 1 || *bps < 0 {
		return usageError{backupUsage}
	}
	opts := backup.VerifyOptions{Latest: *latest, All: *all, Deep: *deep, BytesPerSecond: *bps, Trigger: backup.Trigger(*trigger)}
	if opts.Identities, err = backup.LoadIdentities(*identity); err != nil {
		return err
	}
	if *ring != "" {
		if !*deep {
			return usageError{backupUsage}
		}
		r, err := keyRingDir(*ring)
		if err != nil {
			return backup.Fail(backup.ExitUsage, backup.CodeConfig, err)
		}
		opts.KeyRing = r
	}
	if len(pos) == 1 {
		id, err := format.ParseID(pos[0])
		if err != nil {
			return usageError{err.Error()}
		}
		opts.ID = id
	}
	env, err := openBackupEnv(c, s, flags, names)
	if err != nil {
		return err
	}
	env.json = *asJSON
	verifier, err := newVerifier(env, opts.Trigger)
	if err != nil {
		return err
	}
	ctx, stop := env.context()
	defer stop()
	report, err := verifier.Verify(ctx, opts)
	if report != nil {
		if env.json {
			if jerr := env.printJSON(report); jerr != nil {
				return jerr
			}
		} else {
			for _, f := range report.Findings {
				if perr := writeFinding(s.stdout, f); perr != nil {
					return perr
				}
			}
			if report.NotAuthenticated > 0 {
				if _, perr := fmt.Fprintf(s.stdout, "not_authenticated %d encrypted pool objects: checked by their records, not read; --key-ring reads them\n", report.NotAuthenticated); perr != nil {
					return perr
				}
			}
		}
	}
	return err
}

// writeFinding prints one finding as one line. The object's name comes from the target.
func writeFinding(w io.Writer, f backup.Finding) error {
	line := string(f.Kind) + " " + termtext.Quote(f.Object)
	if f.Kind == backup.FindingNotAuthenticated {
		line += ": " + termtext.Quote(f.Detail) // which of the reasons, and the key (R-BAK-034)
	}
	_, err := fmt.Fprintln(w, line)
	return err
}

// newVerifier builds the Verifier. The verification is recorded in backup_verification with the database login the pod holds
// (Q-BAK-85): the chart's <fullname>-backup-verify mounts the replicas' login, which the backup's own login is not (H-555). A
// scheduled verification without a database fails at once (exit 75 for a database that does not answer, exit 2 for a refusal);
// a manual one goes on unrecorded.
func newVerifier(env *backupEnv, trigger backup.Trigger) (backup.Verifier, error) {
	ctx, stop := env.context()
	defer stop()
	t, layout, err := openTarget(ctx, env)
	if err != nil {
		return nil, err
	}
	b := env.cfg.Backup
	v := &verify.Verifier{
		Store: t, Layout: layout, Stall: b.StallTimeout, RunHistory: b.RunHistory, Target: targetURL(env), Pod: env.instance,
		JobName: jobName(env.environ), QuaderVersion: buildinfo.Get().Version, NewID: principal.NewID, Log: env.log,
		Trusted: env.trusted,
	}
	db, err := openRunDB(ctx, env)
	switch {
	case err != nil && trigger == backup.TriggerSchedule:
		return nil, err
	case err != nil:
		env.log.Warn("the verification is not recorded: the database is not reachable", "err", err)
	default:
		v.Record = backup.NewPGStore(db)
		// the pool objects with a finding are marked, so that the next backup copies their blobs again (R-BAK-032 item 8)
		v.Marks, v.Location = backup.NewPGFacts(db, env.cfg.Database.Schema), b.Target.Location()
	}
	return v, nil
}

// keyRingDir loads the key ring of the *.key files of dir (R-ARCH-021's format) for opening only: the key a ring seals with is one
// of them, which nothing here seals with.
func keyRingDir(dir string) (*secrets.KeyRing, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.key"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("--key-ring %s holds no *.key file", dir)
	}
	sort.Strings(files)
	return secrets.Load(config.Secrets{EncryptionKeyFiles: files, ActiveKeyID: strings.TrimSuffix(filepath.Base(files[0]), ".key")})
}
