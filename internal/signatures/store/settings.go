package store

import (
	"context"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
)

// SettingsEntry is the journal entry of signature.settings.changed that turned the switch off (Q-SIG-42): the replay turns it off again.
type SettingsEntry struct {
	ProjectAnchors bool `json:"projectAnchors"`
}

// Settings answers the switch, the anchor epoch, the state of the public Sigstore root and the backlog (R-SIG-034): the root is
// "refreshed" when the task stored one, else the release's snapshot with its build time and TUF version; beside it the task's last success
// and the hold after a restore (Q-SIG-8430).
func (s *Store) Settings(ctx context.Context) (signatures.Settings, error) {
	var out signatures.Settings
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		r, err := qs.SignatureSettings(ctx)
		if err != nil {
			return err
		}
		have, err := trustRoots(ctx, qs)
		if err != nil {
			return err
		}
		out = settingsOf(r, storedInUse(have, shipped.Release()))
		return nil
	})
	return out, err
}

func settingsOf(r q.SignatureSettingsRow, storedInUse bool) signatures.Settings {
	out := signatures.Settings{
		ProjectAnchors: r.ProjectAnchors, AnchorEpoch: r.AnchorEpoch, Version: r.Version,
		UpdatedAt: timeOf(r.UpdatedAt.Valid, r.UpdatedAt.Time), UpdatedBy: r.UpdatedByName,
		Backlog: signatures.Backlog{Pending: r.Pending, Stale: r.Stale},
		TrustRoot: signatures.TrustRootState{
			LastError: r.TrustRootError, LastErrorAt: timeOf(r.TrustRootErrorAt.Valid, r.TrustRootErrorAt.Time),
			CheckedAt:   timeOf(r.RootCheckedAt.Valid, r.RootCheckedAt.Time),
			RootHeldFor: r.TrustedRootHeldFor, NPMKeysHeldFor: r.NpmKeysHeldFor,
		},
	}
	// A stored root that is not in use is the snapshot that quader migrate recorded (Q-SIG-433) or a refresh the release has overtaken:
	// the release's snapshot is in use.
	rel := shipped.Release()
	if r.RootStored && storedInUse {
		out.TrustRoot.Source = signatures.TrustRootRefreshed
		out.TrustRoot.FetchedAt = timeOf(r.RootFetchedAt.Valid, r.RootFetchedAt.Time)
		out.TrustRoot.TUFVersion = r.RootTufVersion
	} else {
		out.TrustRoot.Source = signatures.TrustRootRelease
		out.TrustRoot.FetchedAt = rel.BuiltAt.UTC()
		out.TrustRoot.TUFVersion = rel.TUFVersion
	}
	return out
}

// lockSettings locks the row of the switch, which a write of the switch and every write of a project's anchor hold.
func lockSettings(ctx context.Context, qs *q.Queries) (q.SignatureLockSettingsRow, error) {
	return postgres.TakeRows(ctx, postgres.ChangeWait(postgres.WaitedForSignatureSettings, "The signature settings or trust anchors are being changed"),
		func() (q.SignatureLockSettingsRow, error) { return qs.SignatureLockSettings(ctx) })
}

// UpdateSettings changes the switch under the row's version (R-SIG-019): a version that is not the row's any more is errs.Stale. A
// change of the value records signature.settings.changed (journaled when it was switched off, Q-SIG-42), raises the anchor epoch,
// announces the change area and wakes the trust job, which drops or computes the project rows (R-SIG-012). Switched on, the public keys of
// the projects' anchors are asked about the signatures a named key refuted (recheckRefuted).
func (s *Store) UpdateSettings(ctx context.Context, actor audit.Actor, projectAnchors bool, version int64) (signatures.Settings, error) {
	err := s.in(ctx, func(qs *q.Queries, tx meta.Tx) error {
		cur, err := lockSettings(ctx, qs)
		if err != nil {
			return err
		}
		n, err := qs.SignatureUpdateSwitch(ctx, q.SignatureUpdateSwitchParams{
			ProjectAnchors: projectAnchors, Actor: principalOf(actor), Version: version,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return errs.Stale("The signature settings", cur.Version)
		}
		if cur.ProjectAnchors == projectAnchors {
			return nil
		}
		ev := audit.Event{
			Type: audit.EventSignatureSettingsChanged, Actor: actor, Outcome: audit.Success,
			Details: details(map[string]any{
				"before": map[string]bool{"projectAnchors": cur.ProjectAnchors}, "after": map[string]bool{"projectAnchors": projectAnchors},
			}),
		}
		if !projectAnchors {
			ev.Journal = details(SettingsEntry{ProjectAnchors: false}) // switching off narrows; switching on widens (Q-SIG-42)
		}
		if err := s.o.Audit.RecordTx(ctx, tx, ev); err != nil {
			return err
		}
		if _, err = s.changed(ctx, qs, tx); err != nil || !projectAnchors {
			return err
		}
		return s.recheckRefuted(ctx, qs, tx, anchors.ScopeProject, "")
	})
	if err != nil {
		return signatures.Settings{}, err
	}
	return s.Settings(ctx)
}
