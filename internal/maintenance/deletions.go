// Package maintenance is the deletion pause of R-HA-025: the `system_state` flag that stops garbage collection, the orphan sweep,
// the cleanup rules, retention and cap enforcement from deleting anything. A post-restore and a restore onto existing blob stores
// (R-BAK-025) set it; `quader admin maintenance pause-deletions` sets it by hand, for example before a planned restore drill. It is
// read by `GET /api/v1/system/maintenance/deletions` and the gauge quader_deletions_paused_since_timestamp_seconds, and cleared by
// `quader admin maintenance resume-deletions` or an instance administrator's **Resume deletions** on Settings › Storage
// (`POST /api/v1/system/maintenance/deletions/resume`, D-R1 of the restore onto existing blob stores).
package maintenance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Pause is the state of the deletion pause.
type Pause struct {
	// Set is true while the pause is set.
	Set bool `json:"set"`
	// At is the time it was set (RFC 3339, UTC) and Reason why; both empty while it is not set.
	At     string `json:"at,omitempty"`
	Reason string `json:"reason,omitempty"`
	// Restore is what a restore onto existing blob stores that set the pause left for the orphan sweep; nil for any other pause.
	Restore *Restore `json:"restore,omitempty"`
	// Changed is true when the call changed the state: a pause that was already set, or a resume of a pause that was not set,
	// changes nothing and writes no audit event.
	Changed bool `json:"changed"`
}

// Since is the time the pause was set; zero while it is not set or when the stored time is not RFC 3339.
func (p Pause) Since() time.Time {
	t, err := time.Parse(time.RFC3339Nano, p.At)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Restore is what a restore onto existing blob stores recorded beside the pause it set (R-BAK-025): the backup, and the objects of
// the reused connections that the restored database does not reference and the orphan sweep removes once deletions resume.
type Restore struct {
	BackupID    string `json:"backupId"`
	Orphans     int64  `json:"orphans"`
	OrphanBytes int64  `json:"orphanBytes"`
}

// Options configure [New].
type Options struct {
	DB meta.Runner
	// Recorder writes system.deletions_paused and system.deletions_resumed in the transaction of the change.
	Recorder audit.Recorder
}

// Deletions reads, sets and clears the deletion pause.
type Deletions struct{ o Options }

// New builds a Deletions.
func New(o Options) *Deletions { return &Deletions{o: o} }

// CommandActor is the actor of the commands `quader admin maintenance pause-deletions` and `resume-deletions`.
func CommandActor() audit.Actor { return audit.Actor{Kind: "system", Name: "admin"} }

// Pause sets the pause with the reason. A pause that is already set keeps its time and its reason.
func (d *Deletions) Pause(ctx context.Context, reason string) (Pause, error) {
	if reason == "" {
		return Pause{}, errors.New("a reason is required")
	}
	var out Pause
	err := d.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		n, err := qs.MaintenancePauseDeletions(ctx, reason)
		if err != nil {
			return fmt.Errorf("setting the deletion pause: %w", err)
		}
		if out, err = read(ctx, qs); err != nil {
			return err
		}
		out.Changed = n > 0
		if n == 0 || d.o.Recorder == nil {
			return nil
		}
		return d.o.Recorder.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventDeletionsPaused, Outcome: audit.Success, Actor: CommandActor(), Details: mustJSON(map[string]string{"reason": reason}),
		})
	})
	return out, err
}

// State reads the pause from PostgreSQL, so that an answer shows a change another replica made (R-API-052).
func (d *Deletions) State(ctx context.Context) (Pause, error) {
	var out Pause
	err := d.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		out, err = read(ctx, qs)
		return err
	})
	return out, err
}

// Resume clears the pause as the command `quader admin maintenance resume-deletions`; see [Deletions.ResumeAs].
func (d *Deletions) Resume(ctx context.Context) (Pause, error) {
	return d.ResumeAs(ctx, CommandActor(), audit.Source{})
}

// ResumeAs clears the pause and returns the state it had, writing system.deletions_resumed as the actor with the source: the command,
// or the instance administrator who pressed **Resume deletions**. A pause that is not set stays unset and is not an error: resuming
// twice must be safe in a runbook and on two screens.
func (d *Deletions) ResumeAs(ctx context.Context, actor audit.Actor, src audit.Source) (Pause, error) {
	var out Pause
	err := d.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		st, err := read(ctx, qs)
		if err != nil {
			return err
		}
		n, err := qs.MaintenanceResumeDeletions(ctx)
		if err != nil {
			return fmt.Errorf("clearing the deletion pause: %w", err)
		}
		out = Pause{At: st.At, Reason: st.Reason, Restore: st.Restore, Changed: st.Set && n > 0}
		if !out.Changed || d.o.Recorder == nil {
			return nil
		}
		return d.o.Recorder.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventDeletionsResumed, Outcome: audit.Success, Actor: actor, Source: src,
			Subject: audit.Subject{Kind: "system", Name: "deletions"},
			Details: mustJSON(map[string]string{"pausedAt": st.At, "reason": st.Reason}),
		})
	})
	return out, err
}

// SetRestore records with a pause the restore set what it left for the orphan sweep (R-BAK-025), in the restore's finishing
// transaction.
func SetRestore(ctx context.Context, tx meta.Tx, r Restore) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	if err := qs.MaintenanceSetPauseRestore(ctx, mustJSON(r)); err != nil {
		return fmt.Errorf("recording what the restore left for the orphan sweep: %w", err)
	}
	return nil
}

func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errors.New("the transaction is not a PostgreSQL transaction")
	}
	return q.New(ptx), nil
}

// read is the pause as stored. A record of a restore that cannot be read is left out: the pause itself is what matters.
func read(ctx context.Context, qs *q.Queries) (Pause, error) {
	st, err := qs.MaintenanceDeletionsState(ctx)
	if err != nil {
		return Pause{}, fmt.Errorf("reading the deletion pause: %w", err)
	}
	out := Pause{Set: st.PausedAt != "", At: st.PausedAt, Reason: st.Reason}
	if out.Set && st.Restore != "" {
		var r Restore
		if json.Unmarshal([]byte(st.Restore), &r) == nil && r.BackupID != "" {
			out.Restore = &r
		}
	}
	return out, nil
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
