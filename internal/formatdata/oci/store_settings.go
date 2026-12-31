package oci

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The installation's retention of untagged manifests (formats/oci.md R-OCI-018): the value oci.untagged_manifest_retention of the
// configuration declares, which then wins and is read-only (the owner's rule of Q-AUTHZ-235: the values file rules what it declares),
// or else the administrator's setting, kept in system_state under keyUntaggedRetention, 90 days until an administrator changes it. A
// repository's own value (oci.untaggedManifestRetentionDays of its document) wins over both; the sweep reads that with the repository.

// DefaultUntaggedRetentionDays is the retention while neither the configuration nor an administrator set one: the owner's figure of
// 2026-12-05 (W-82, O1).
const DefaultUntaggedRetentionDays = 90

// MaxUntaggedRetentionDays bounds every value of the retention: ten years.
const MaxUntaggedRetentionDays = 3650

// keyUntaggedRetention is the system_state key of the administrator's setting.
const keyUntaggedRetention = "oci_untagged_manifest_retention"

// UntaggedRetention is the installation's retention of untagged manifests as the API shows it.
type UntaggedRetention struct {
	// Days is the retention in force.
	Days int
	// Declared is set when the configuration declares it: the administrator's setting is then not used and cannot be changed.
	Declared bool
}

// Window is the retention as a duration.
func (u UntaggedRetention) Window() time.Duration { return time.Duration(u.Days) * 24 * time.Hour }

type untaggedRetentionValue struct {
	Days int `json:"days"`
}

// UntaggedRetention reads the installation's retention: the declared value, else the administrator's setting, else the default.
func (s *Store) UntaggedRetention(ctx context.Context) (UntaggedRetention, error) {
	if d := s.o.DeclaredUntaggedRetention; d > 0 {
		return UntaggedRetention{Days: int(d / (24 * time.Hour)), Declared: true}, nil
	}
	var out UntaggedRetention
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		var err error
		out, err = readUntaggedRetention(ctx, qs)
		return err
	})
	return out, err
}

func readUntaggedRetention(ctx context.Context, qs *q.Queries) (UntaggedRetention, error) {
	rows, err := qs.SystemStateRead(ctx, keyUntaggedRetention)
	if err != nil {
		return UntaggedRetention{}, err
	}
	return untaggedRetentionOf(rows)
}

// untaggedRetentionOf is the administrator's setting in rows, the value of keyUntaggedRetention, or the default for no row.
func untaggedRetentionOf(rows []string) (UntaggedRetention, error) {
	out := UntaggedRetention{Days: DefaultUntaggedRetentionDays}
	if len(rows) == 1 {
		var v untaggedRetentionValue
		if err := json.Unmarshal([]byte(rows[0]), &v); err != nil {
			return UntaggedRetention{}, fmt.Errorf("system_state %s is no retention: %w", keyUntaggedRetention, err)
		}
		if v.Days >= 1 && v.Days <= MaxUntaggedRetentionDays {
			out.Days = v.Days
		}
	}
	return out, nil
}

// waitOCISettings is the wait for the row of the installation's retention, which another save holds, or a removal that goes by it.
var waitOCISettings = postgres.ChangeWait(postgres.WaitedForOCISettings,
	"The retention of untagged images is being changed, or a clean-up is removing images by it")

// lockUntaggedRetention reads the administrator's setting and holds its row to the end of the transaction; where nothing was saved yet it
// stores the default first, so that two first saves meet on the row too.
func lockUntaggedRetention(ctx context.Context, qs *q.Queries) (UntaggedRetention, error) {
	rows, err := untaggedRetentionRow(ctx, qs)
	if err == nil && len(rows) == 0 {
		if err = initUntaggedRetention(ctx, qs); err == nil {
			rows, err = untaggedRetentionRow(ctx, qs)
		}
	}
	if err != nil {
		return UntaggedRetention{}, err
	}
	return untaggedRetentionOf(rows)
}

// untaggedRetentionRow reads the setting and holds its row; no row where nothing was saved yet.
func untaggedRetentionRow(ctx context.Context, qs *q.Queries) ([]string, error) {
	return postgres.TakeRows(ctx, waitOCISettings, func() ([]string, error) { return qs.SystemStateLock(ctx, keyUntaggedRetention) })
}

// initUntaggedRetention stores the default where nothing was saved yet.
func initUntaggedRetention(ctx context.Context, qs *q.Queries) error {
	raw, err := json.Marshal(untaggedRetentionValue{Days: DefaultUntaggedRetentionDays})
	if err != nil {
		return err
	}
	return qs.OCIUntaggedInstallationInit(ctx, q.OCIUntaggedInstallationInitParams{Key: keyUntaggedRetention, Value: string(raw)})
}

// keepUntaggedRetention stores the default where nothing was saved yet, before a run removes by it: the row is what a removal shares and a
// save waits for. It is the value in force, so no event is recorded. A retention the configuration declares needs no row.
func (s *Store) keepUntaggedRetention(ctx context.Context) error {
	if s.o.DeclaredUntaggedRetention > 0 {
		return nil
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		return initUntaggedRetention(ctx, qs)
	})
}

// SetUntaggedRetention stores the administrator's retention in days and records oci.settings.changed in the same transaction. A
// retention the configuration declares answers 409 managed_by_config; a value outside 1 to 3650 days answers 422. Setting the stored
// value changes nothing and records nothing. It waits for another save and for a removal that goes by the setting; a wait that runs out
// answers 503 change_in_progress.
func (s *Store) SetUntaggedRetention(ctx context.Context, actor audit.Actor, source audit.Source, days int) (UntaggedRetention, error) {
	if s.o.DeclaredUntaggedRetention > 0 {
		return UntaggedRetention{}, errs.E(errs.Conflict, errs.CodeManagedByConfig,
			"The retention of untagged images is declared in the configuration (oci.untagged_manifest_retention) and is changed there.")
	}
	if days < 1 || days > MaxUntaggedRetentionDays {
		return UntaggedRetention{}, errs.E(errs.Invalid, errs.CodeValidation, "The request is invalid.", errs.WithFields(errs.Between("/untaggedManifestRetentionDays", 1, MaxUntaggedRetentionDays, errs.UnitDays)))
	}
	next := UntaggedRetention{Days: days}
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		cur, err := lockUntaggedRetention(ctx, qs)
		if err != nil || cur.Days == days {
			return err
		}
		raw, err := json.Marshal(untaggedRetentionValue{Days: days})
		if err != nil {
			return err
		}
		if err := qs.SystemStateWrite(ctx, q.SystemStateWriteParams{Key: keyUntaggedRetention, Value: string(raw), UpdatedBy: actor.ID}); err != nil {
			return err
		}
		details, err := json.Marshal(map[string]any{"untaggedManifestRetentionDays": map[string]int{"from": cur.Days, "to": days}})
		if err != nil {
			return err
		}
		return s.o.Recorder.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventOCISettingsChanged, Outcome: audit.Success, Actor: actor, Source: source,
			Subject: audit.Subject{Kind: "system", Name: "oci"}, Details: details,
		})
	})
	if err != nil {
		return UntaggedRetention{}, err
	}
	return next, nil
}
