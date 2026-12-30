package restore

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/termtext"
)

// The records of completed backups in the source's revocation journal (R-BAK-014), which check 8 compares with the target
// (R-BAK-020). A record says that the installation completed a backup and what its manifest hashes to. It never stands in for the
// signature (R-BAK-034).

func init() {
	journal.Register(journal.Handler{Domain: "backup", Events: []string{audit.EventBackupCompleted}, Record: true})
}

// maxNewerLooked bounds the newer backups check 8 asks the target for; the others are counted.
const maxNewerLooked = 20

// record is the journal's entry of a completed backup.
type record struct {
	BackupID       format.ID
	SnapshotAt     time.Time
	ManifestSHA256 string
}

var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// readRecord reads the entry as backup_record_event() builds it: the three members in their form and no other.
func readRecord(o journal.Object) (record, error) {
	var e struct {
		BackupID       string `json:"backupId"`
		SnapshotAt     string `json:"snapshotAt"`
		ManifestSHA256 string `json:"manifestSha256"`
	}
	d := json.NewDecoder(bytes.NewReader(o.Entry))
	d.DisallowUnknownFields()
	if err := d.Decode(&e); err != nil {
		return record{}, err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return record{}, errors.New("more than one JSON value")
	}
	id, err := format.ParseID(e.BackupID)
	if err != nil {
		return record{}, err
	}
	at, err := time.Parse(time.RFC3339Nano, e.SnapshotAt)
	if err != nil {
		return record{}, err
	}
	if !sha256Pattern.MatchString(e.ManifestSHA256) {
		return record{}, errors.New("manifestSha256 is no SHA-256 in lowercase digits")
	}
	return record{BackupID: id, SnapshotAt: at.UTC(), ManifestSHA256: e.ManifestSHA256}, nil
}

// checkRecords is the part of check 8 that compares the backup with the journal's records. since is the point in time the backup
// stands for: a record of a later snapshot is one of a newer backup.
func (r *Restorer) checkRecords(ctx context.Context, st *state, opts backup.RestoreOptions, entries []journal.Object, since time.Time) error {
	var own, newer []record
	for _, o := range entries {
		rec, err := readRecord(o)
		switch {
		case err != nil:
			r.say("WARNING: the record %s of a completed backup in the source's revocation journal cannot be read and counts for nothing: %s",
				termtext.Quote(o.ID), termtext.Quote(err.Error()))
		case rec.BackupID == st.id:
			own = append(own, rec)
		case rec.SnapshotAt.After(since):
			newer = append(newer, rec)
		}
	}
	if err := r.compareRecord(st, opts, own); err != nil {
		return err
	}
	return r.lookForNewer(ctx, st, newer)
}

// compareRecord compares the manifest the restore reads with the backup's records.
func (r *Restorer) compareRecord(st *state, opts backup.RestoreOptions, own []record) error {
	if len(own) == 0 {
		r.warnNotRecorded(st)
		return nil
	}
	digests := make([]string, 0, len(own))
	for _, rec := range own {
		digests = append(digests, rec.ManifestSHA256)
	}
	slices.Sort(digests)
	digests = slices.Compact(digests)
	if len(digests) == 1 && digests[0] == st.auth.ManifestSHA256 {
		st.record = backup.RecordSame
		r.say("Backup %s is recorded in the source's revocation journal with this manifest.", st.id)
		return nil
	}
	st.record = backup.RecordDifferent
	differs := fmt.Sprintf("the source's revocation journal records backup %s with another manifest (recorded %s, in the target %s): the backup was changed or written by somebody else",
		st.id, strings.Join(digests, " and "), st.auth.ManifestSHA256)
	if opts.AcceptUnauthenticated {
		r.say("WARNING: %s (--accept-unauthenticated was given)", differs)
		return nil
	}
	return checkFailure(8, "backup record", backup.CodeRecordMismatch, fmt.Errorf(
		"%s. Choose another backup, or pass --accept-unauthenticated to restore it all the same", differs))
}

func (r *Restorer) warnNotRecorded(st *state) {
	st.record = backup.RecordNone
	r.say(`WARNING: backup %s is not recorded in the source's revocation journal. It may be older than the journal's retention or than this
feature, the journal may have lost the entry, or somebody else wrote the backup. Compare its ID and time with the run history or the
audit log stream.`, st.id)
}

// lookForNewer names the newer backups the journal records and whether the target holds them. An older backup may be chosen on
// purpose, so it never refuses.
func (r *Restorer) lookForNewer(ctx context.Context, st *state, newer []record) error {
	slices.SortFunc(newer, func(a, b record) int {
		return cmp.Or(b.SnapshotAt.Compare(a.SnapshotAt), cmp.Compare(b.BackupID, a.BackupID))
	})
	seen := map[format.ID]bool{}
	newer = slices.DeleteFunc(newer, func(rec record) bool {
		twice := seen[rec.BackupID]
		seen[rec.BackupID] = true
		return twice
	})
	st.newer = &backup.NewerBackups{Count: len(newer)}
	if len(newer) == 0 {
		return nil
	}
	look := newer[:min(len(newer), maxNewerLooked)]
	for i, rec := range look {
		_, err := r.d.Target.Head(ctx, r.d.Layout.Manifest(rec.BackupID))
		if err != nil && !errors.Is(err, target.ErrNotFound) {
			return err
		}
		r.progress()
		if err != nil {
			st.newer.Missing++
		}
		if i == 0 {
			st.newer.Newest = &backup.NewestBackup{ID: rec.BackupID, SnapshotAt: rec.SnapshotAt, InTarget: err == nil}
		}
	}
	r.sayNewer(st.newer, len(look))
	return nil
}

func (r *Restorer) sayNewer(n *backup.NewerBackups, looked int) {
	held := "the target holds it."
	others := n.Missing
	if !n.Newest.InTarget {
		held = "the target does not hold it. Quader's retention never deletes the newest backup: look who did."
		others--
	}
	at := n.Newest.SnapshotAt.Format(time.RFC3339)
	if n.Count == 1 {
		r.say("WARNING: 1 newer backup was completed: %s of %s; %s", n.Newest.ID, at, held)
	} else {
		r.say("WARNING: %d newer backups were completed. The newest is %s of %s; %s", n.Count, n.Newest.ID, at, held)
	}
	if others > 0 {
		r.say("%d of the %d newer ones looked at are not in the target; retention or quader backup delete may have removed them.", n.Missing, looked)
	}
}

// say prints one line of the check to the operator.
func (r *Restorer) say(line string, args ...any) { _, _ = fmt.Fprintf(r.d.Out, line+"\n", args...) }
