package restore

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/listing"
	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/termtext"
)

// state is what the checks learn and the later steps use.
type state struct {
	id       format.ID
	m        *format.Manifest
	auth     format.Authenticity // the manifest's signature; not verified only with --accept-unauthenticated (R-BAK-035)
	ids      *format.Identities  // of --identity-file, which open a backup encrypted client-side (R-BAK-027)
	inspect  postgres.RestoreInspection
	anchored bool
	journal  Journal
	leftOut  []journal.Unreadable // what the replay leaves out of the journal: as check 8 found it, then as step 8 did
	// record is what the journal's records say of the backup, a backup.Record* value, and newer the newer backups they name; empty and
	// nil where check 8 read no record (R-BAK-020).
	record string
	newer  *backup.NewerBackups
	// keys are the backup's storage keys and opened those that are not destroyed, opened with the key ring by check 3 (R-BAK-031);
	// drawn are the keys the restore drew for an encrypted sink whose id the backup holds none of (Q-BAK-82).
	keys   backup.SealedKeys
	opened *backup.OpenedKeys
	drawn  []postgres.RestoreKey
	// locations is what check 5 found at each connection, backup.LocationEmpty or backup.LocationReused (R-BAK-025).
	locations map[string]string
}

// checkFailure is a failed check of R-BAK-020: exit 6, naming the check.
func checkFailure(n int, what, code string, err error) error {
	return backup.Failf(backup.ExitPrecondition, code, "restore check %d (%s) failed: %w", n, what, err)
}

// loadManifest is the first half of check 1: the manifest exists, is signed with a trusted key (R-BAK-034) and has a format this
// binary reads. Nothing of a manifest is used before its signature holds; only --accept-unauthenticated lets a restore read one
// without (R-BAK-035). A higher format is an *format.UnknownFormatError, which maps to exit 6 on its own and names the format.
func (r *Restorer) loadManifest(ctx context.Context, opts backup.RestoreOptions) (*format.Manifest, format.Authenticity, error) {
	req := format.RequireVerified
	if opts.AcceptUnauthenticated {
		req = format.AcceptUnauthenticated
	}
	m, a, err := listing.Manifests{Store: r.d.Target, Layout: r.d.Layout, Trusted: r.d.Trusted}.Open(ctx, opts.ID, req)
	var uf *format.UnknownFormatError
	var au *format.AuthenticityError
	switch {
	case err == nil, errors.As(err, &uf):
		return m, a, err
	case errors.As(err, &au):
		return nil, a, checkFailure(1, "signature", backup.CodeNotAuthenticated, fmt.Errorf(
			"%w: add the public key it is signed with to backup.signing.trusted_keys, or pass --accept-unauthenticated to restore what the target holds, whoever wrote it (R-BAK-035)", err))
	case errors.Is(err, target.ErrNotFound):
		return nil, a, checkFailure(1, "manifest", backup.CodePrecondition, fmt.Errorf("backup %s has no manifest.json in the target: it does not exist or is incomplete", opts.ID))
	case a.State == "": // the target did not answer
		return nil, a, err
	}
	return nil, a, checkFailure(1, "manifest", backup.CodePrecondition, err)
}

// runChecks runs checks 1 to 8 of R-BAK-020 in order and stops at the first that fails. It writes nothing but the probe
// object of check 7.
func (r *Restorer) runChecks(ctx context.Context, st *state, opts backup.RestoreOptions) error {
	if err := r.checkFiles(ctx, st); err != nil {
		return err
	}
	if err := r.checkSteps(st); err != nil {
		return err
	}
	if err := r.checkKeys(ctx, st); err != nil {
		return err
	}
	if err := r.checkDatabase(ctx, st); err != nil {
		return err
	}
	if err := checkResumedMode(st, opts); err != nil {
		return err
	}
	if err := r.checkBlobPrefix(ctx, st, opts); err != nil {
		return err
	}
	if err := r.checkServer(ctx, st); err != nil {
		return err
	}
	if err := r.checkReachable(ctx); err != nil {
		return err
	}
	return r.checkJournal(ctx, st, opts)
}

// checkFiles is check 1: every file the manifest names exists with the recorded size.
func (r *Restorer) checkFiles(ctx context.Context, st *state) error {
	dir := r.d.Layout.Dir(st.id)
	for _, t := range st.m.Tables {
		o, err := r.d.Target.Head(ctx, dir+t.File)
		switch {
		case errors.Is(err, target.ErrNotFound):
			return checkFailure(1, "files", backup.CodePrecondition, fmt.Errorf("%s of the backup is missing from the target", termtext.Quote(t.File)))
		case err != nil:
			return err
		case o.Size != t.CompressedBytes:
			return checkFailure(1, "files", backup.CodePrecondition, fmt.Errorf("%s is %d bytes in the target, the manifest says %d", termtext.Quote(t.File), o.Size, t.CompressedBytes))
		}
	}
	if _, err := r.d.Target.Head(ctx, dir+st.m.Blobs.File); err != nil {
		if errors.Is(err, target.ErrNotFound) {
			return checkFailure(1, "files", backup.CodePrecondition, fmt.Errorf("%s of the backup is missing from the target", termtext.Quote(st.m.Blobs.File)))
		}
		return err
	}
	return nil
}

// checkSteps is check 2: the binary embeds every migration step of the backup with the same SHA-256 (R-BAK-023).
func (r *Restorer) checkSteps(st *state) error {
	have, err := r.d.Session.Steps()
	if err != nil {
		return err
	}
	byVersion := map[int]postgres.RestoreStep{}
	for _, s := range have {
		byVersion[s.Version] = s
	}
	release := termtext.Quote(st.m.Quader.Version)
	for _, want := range st.m.Schema.Steps {
		got, ok := byVersion[want.Step]
		switch {
		case !ok:
			return checkFailure(2, "schema steps", backup.CodeSchemaStepMismatch, fmt.Errorf(
				"the backup needs migration step %d (%s), which this binary does not embed (it embeds %d steps); restore it with Quader %s or a release that embeds the same steps",
				want.Step, termtext.Quote(want.Name), len(have), release))
		case got.Name != want.Name || got.SHA256 != want.SHA256:
			return checkFailure(2, "schema steps", backup.CodeSchemaStepMismatch, fmt.Errorf(
				"migration step %d (%s) differs from the backup's (%s, SHA-256 %s against %s); restore it with Quader %s or a release that embeds the same steps",
				want.Step, got.Name, termtext.Quote(want.Name), short(got.SHA256), termtext.Quote(short(want.SHA256)), release))
		}
	}
	if st.m.Schema.Step > len(have) {
		return checkFailure(2, "schema steps", backup.CodeSchemaStepMismatch, fmt.Errorf(
			"the backup is at schema step %d, this binary embeds %d; restore it with Quader %s or newer", st.m.Schema.Step, len(have), release))
	}
	return nil
}

func short(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

// checkKeys is check 3: an identity of --identity-file opens a backup encrypted client-side (R-BAK-027), and the key ring holds
// every key ID of the backup and opens every canary row of the backup.
func (r *Restorer) checkKeys(ctx context.Context, st *state) error {
	if err := backup.RequireIdentity(st.m, st.ids); err != nil {
		return checkFailure(3, "age identity", backup.CodeIdentityMismatch, err)
	}
	if err := r.d.Keys.RequireKeys("backup", st.m.Secrets.KeyIDs); err != nil {
		return checkFailure(3, "key ring", backup.CodeKeyRingMismatch, err)
	}
	canaries, err := readCanaries(ctx, r.d.Target, r.d.Layout, st.m, st.ids)
	if err != nil {
		return err
	}
	for _, id := range sortedKeys(canaries) {
		if err := r.d.Keys.RequireKeys("backup", []string{id}); err != nil {
			return checkFailure(3, "key ring", backup.CodeKeyRingMismatch, err)
		}
		if err := r.d.Keys.CheckCanary(id, canaries[id]); err != nil {
			return checkFailure(3, "key ring", backup.CodeKeyRingMismatch, fmt.Errorf("key ring does not match backup: %w", err))
		}
	}
	return r.checkStorageKeys(ctx, st)
}

// checkDatabase is check 4: the schema exists and holds no relation, or carries the anchor of this very restore.
func (r *Restorer) checkDatabase(ctx context.Context, st *state) error {
	in, err := r.d.Session.Inspect(ctx)
	if err != nil {
		return err
	}
	st.inspect = in
	schema := r.d.Session.Schema()
	switch {
	case !in.SchemaExists:
		return checkFailure(4, "database", backup.CodeDatabaseNotEmpty, fmt.Errorf("schema %q does not exist: create it as the migration role before the restore (R-HA-014)", schema))
	case in.Anchor != "" && in.Anchor != string(st.id):
		return checkFailure(4, "database", backup.CodeDatabaseNotEmpty, fmt.Errorf("schema %q is anchored by the restore of backup %s, not of backup %s: an interrupted restore of another backup is not overtaken; drop and recreate the schema to start over", schema, in.Anchor, st.id))
	case in.Anchor != "":
		st.anchored = true
	case in.RelationCount > 0:
		return checkFailure(4, "database", backup.CodeDatabaseNotEmpty, fmt.Errorf("schema %q is not empty: it holds %d relations (%s)", schema, in.RelationCount, strings.Join(in.Relations, ", ")))
	}
	return nil
}

// checkBlobPrefix is check 5 on every configured connection (R-BAK-030): its prefix holds nothing but probe objects, the marker
// of that connection when it belongs to the installation of the backup (storage.md R-STOR-051), and on the connection the restore
// writes into, after an anchor, the blobs of this restore. The restored installation keeps the backup's installation id
// (R-BAK-022), so a replica that starts on it accepts that marker; a marker of another installation, or of another connection,
// would stop it.
//
// With --existing-blobs reuse a location that holds objects passes on evidence that it is this installation's and that the restore
// can read what it keeps (R-BAK-025): the marker names the backup's installation and this connection (an absent marker is no
// evidence), every key lies in a family of storage.md R-STOR-059, and the connection's fixed properties agree with the backup's
// storage keys. What each location was is recorded for the report.
func (r *Restorer) checkBlobPrefix(ctx context.Context, st *state, opts backup.RestoreOptions) error {
	sink, err := r.sink()
	if err != nil {
		return err
	}
	st.locations = map[string]string{}
	for _, c := range r.d.Connections {
		anchoredSink := st.anchored && c.ID == sink.ID
		if opts.Reuse() {
			reused, err := r.checkReusedPrefix(ctx, st, c, anchoredSink)
			if err != nil {
				return err
			}
			if reused {
				st.locations[c.ID] = backup.LocationReused
				continue
			}
		} else if err := r.checkConnectionPrefix(ctx, st, c, anchoredSink); err != nil {
			return err
		}
		st.locations[c.ID] = backup.LocationEmpty
	}
	return nil
}

// blobFamilies are the top-level names below which a connection keeps its blobs: sha256/ (R-STOR-001) and keyed/ (R-STOR-086).
func blobFamilies() []string { return []string{"sha256/", "keyed/"} }

// layoutFamilies are the families of storage.md R-STOR-059 a reused location may hold besides _probe/ and the marker.
func layoutFamilies() []string { return []string{"sha256/", "keyed/", "_uploads/", "_journal/"} }

// checkConnectionPrefix is check 5 on one connection.
func (r *Restorer) checkConnectionPrefix(ctx context.Context, st *state, c Connection, allowBlobs bool) error {
	where := fmt.Sprintf("the prefix of connection '%s'", c.ID)
	var allowed []string
	if allowBlobs {
		allowed = blobFamilies()
	}
	key, err := c.Store.FirstForeign(ctx, allowed...)
	if err != nil {
		return err
	}
	if key != "" {
		return checkFailure(5, "blob prefix", backup.CodeBlobPrefixNotEmpty, fmt.Errorf(
			"%s is not empty: found %q; restore into an empty prefix, or restore onto it with --existing-blobs reuse (restore.existingBlobs: reuse) once the installation that wrote it is stopped (R-BAK-025)",
			where, key))
	}
	return r.checkMarker(ctx, st, c, where)
}

// checkMarker is the part of check 5 that reads the connection's marker: none, or one of this connection of the backup's
// installation.
func (r *Restorer) checkMarker(ctx context.Context, st *state, c Connection, where string) error {
	m, found, err := c.Store.Marker(ctx)
	switch {
	case errors.Is(err, blob.ErrNotMarker):
		return checkFailure(5, "blob prefix", backup.CodeBlobPrefixNotEmpty, fmt.Errorf("%s is not empty: %w", where, err))
	case err != nil:
		return err
	case !found:
		return nil
	case m.InstallationID != st.m.InstallationID:
		return checkFailure(5, "blob prefix", backup.CodeBlobPrefixNotEmpty, fmt.Errorf(
			"%s holds the marker %s of connection '%s' of installation %s, and this backup belongs to installation %s: a location belongs to one connection of one installation (storage.md R-STOR-051). Restore into an empty prefix, or delete the marker only if installation %s is gone",
			where, m.Key, m.ConnectionID, m.InstallationID, st.m.InstallationID, m.InstallationID))
	case m.ConnectionID != c.ID:
		return checkFailure(5, "blob prefix", backup.CodeBlobPrefixNotEmpty, fmt.Errorf(
			"%s holds the marker %s of connection '%s' of this backup's installation: a location belongs to one connection (storage.md R-STOR-051). Name the connection '%s' in storage.connections, or restore into an empty prefix",
			where, m.Key, m.ConnectionID, m.ConnectionID))
	}
	return nil
}

// checkServer is check 6: a supported PostgreSQL version and the owner credential.
func (r *Restorer) checkServer(ctx context.Context, st *state) error {
	if err := r.d.Session.ServerCheck(ctx); err != nil {
		return checkFailure(6, "database server", backup.CodePrecondition, err)
	}
	if !st.inspect.OwnsSchema {
		return checkFailure(6, "database server", backup.CodeOwnerPrivilege, fmt.Errorf("the database credential does not own schema %q: a restore creates tables and truncates them, run it with the owner credential (the migration role)", r.d.Session.Schema()))
	}
	return nil
}

// checkReachable is check 7: the target answers a HeadObject and every configured connection takes and deletes a probe object
// (R-BAK-030). A restore writes nothing to the target, so the target gets no probe object.
func (r *Restorer) checkReachable(ctx context.Context) error {
	if _, err := r.d.Target.Head(ctx, r.d.Layout.Marker()); err != nil && !errors.Is(err, target.ErrNotFound) {
		return checkFailure(7, "reachability", backup.CodePrecondition, fmt.Errorf("the backup target is not reachable: %w", err))
	}
	for _, c := range r.d.Connections {
		if err := c.Store.Probe(ctx, r.d.Pod); err != nil {
			return checkFailure(7, "reachability", backup.CodePrecondition, fmt.Errorf("connection '%s' does not take a probe object: %w", c.ID, err))
		}
	}
	return nil
}

// sourceJournals names where the journal of each source connection lies: the store, the bucket and the prefix are the manifest's.
func sourceJournals(conns []format.ConnectionRef) []string {
	if len(conns) == 0 {
		return []string{"the manifest names no source connection"}
	}
	out := make([]string, 0, len(conns))
	for _, c := range conns {
		at := "the configured endpoint"
		if c.Endpoint != "" {
			at = termtext.Quote(c.Endpoint)
		}
		where := termtext.Quote(c.Bucket) + "/"
		if c.Prefix != "" {
			where += termtext.Quote(c.Prefix) + "/"
		}
		out = append(out, fmt.Sprintf("%s: %s_journal/revocations/ at %s", termtext.Quote(c.ID), where, at))
	}
	return out
}

// readsJournal reports whether a restore reads the source's revocation journal: check 8 and step 8.
func readsJournal(m *format.Manifest, opts backup.RestoreOptions) bool {
	return m.Source.RevocationJournal && !opts.SkipRevocationJournal
}

// checkJournal is check 8, unless the restore skips the journal: the source's revocation journal can be listed on at least one of its
// connections, and the key ring authenticates every entry of the replay window that names a key (ha-and-helm.md Q-HA-589). It runs
// before anything is changed, so a missing key costs a second start and not a restored installation without its revocations. It also
// compares the backup with the journal's records of completed backups, of which it reads none with --skip-revocation-journal.
func (r *Restorer) checkJournal(ctx context.Context, st *state, opts backup.RestoreOptions) error {
	if !readsJournal(st.m, opts) {
		if !opts.SkipRevocationJournal {
			r.warnNotRecorded(st)
		}
		return nil
	}
	if r.d.Journal == nil {
		return checkFailure(8, "revocation journal", backup.CodeJournalUnavailable, errors.New("this binary cannot read the revocation journal"))
	}
	rec, err := r.recorder()
	if err != nil {
		return err
	}
	j, err := r.d.Journal(ctx, r.journalEnv(st, opts, rec))
	look := r.checkOptions(st, opts)
	var found journal.CheckResult
	if err == nil {
		found, err = j.Check(ctx, look)
		st.leftOut = found.LeftOut
	}
	var ke *journal.KeysError
	switch {
	case errors.As(err, &ke):
		return checkFailure(8, "revocation journal", backup.CodeKeyRingMismatch, err)
	case err != nil:
		return checkFailure(8, "revocation journal", backup.CodeJournalUnavailable, fmt.Errorf(
			"the revocation journal of the source (%s) cannot be listed on any of its connections: %w; give --journal-credentials-file, or --skip-revocation-journal if no source connection is left",
			strings.Join(sourceJournals(st.m.Source.Connections), ", "), err))
	}
	st.journal = j
	return r.checkRecords(ctx, st, opts, found.Records, look.RestoredTo)
}

// checkOptions are the replay's options for check 8. The window starts at the snapshot, or at the time the backup's ID names where a
// manifest puts its snapshot more than the margin after it: the backup's record must lie in the window whatever time the manifest gives.
func (r *Restorer) checkOptions(st *state, opts backup.RestoreOptions) journal.ReplayOptions {
	o := r.replayOptions(st, opts)
	if t := st.id.Time().Add(o.Margin); t.Before(o.RestoredTo) {
		o.RestoredTo = t
	}
	return o
}

// replayOptions are the window and the flags of the journal's replay, the same for check 8 and step 8.
func (r *Restorer) replayOptions(st *state, opts backup.RestoreOptions) journal.ReplayOptions {
	return journal.ReplayOptions{
		RestoredTo: st.m.SnapshotAt, Margin: r.d.Config.RevocationJournal.ReplayMargin, WithoutKeys: opts.WithoutJournalKeys, Out: r.d.Out,
	}
}
