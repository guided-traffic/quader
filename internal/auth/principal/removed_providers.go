package principal

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// RemoveMembershipsOfRemovedProviders deletes the memberships a group synchronization wrote for every login provider that
// configured does not list, in the caller's transaction (R-AUTH-008, R-AUTH-009): no login can synchronize them again, so the
// rights a removed provider vouched for end with it, as its sessions do. Each member gets one user.groups.synced event per provider
// with the actor given and the journal entry a synchronization's removal carries, and the change of the area auth reaches every
// replica's group resolution. It returns the number of memberships deleted.
func RemoveMembershipsOfRemovedProviders(ctx context.Context, tx meta.Tx, n Notifier, rec audit.Recorder, actor audit.Actor, configured []string) (int, error) {
	if configured == nil {
		configured = []string{}
	}
	qs := Queries(tx)
	rows, err := qs.IdentityDeleteMembershipsOfRemovedProviders(ctx, configured)
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	type key struct{ member, source string }
	var order []key
	by := map[key][]q.IdentityDeleteMembershipsOfRemovedProvidersRow{}
	var ids []string
	seen := map[string]bool{}
	for _, r := range rows { // ordered by member and group name
		k := key{r.MemberID, r.Source}
		if _, ok := by[k]; !ok {
			order = append(order, k)
		}
		by[k] = append(by[k], r)
		if !seen[r.MemberID] {
			seen[r.MemberID] = true
			ids = append(ids, r.MemberID)
		}
	}
	if err := NotifyPrincipals(n, tx, ChangeMembership, ids...); err != nil {
		return 0, err
	}
	for _, k := range order {
		if err := recordRemovedProvider(ctx, tx, rec, actor, by[k]); err != nil {
			return 0, err
		}
	}
	return len(rows), nil
}

// recordRemovedProvider writes user.groups.synced for one member's memberships of one removed provider, in the shape the provisioner's
// synchronization writes, so the journal replays it alike and a Bastion's feed narrows the member.
func recordRemovedProvider(ctx context.Context, tx meta.Tx, rec audit.Recorder, actor audit.Actor, rs []q.IdentityDeleteMembershipsOfRemovedProvidersRow) error {
	type removedRef struct {
		Group   string `json:"group"`
		GroupID string `json:"groupId"`
		Source  string `json:"source"`
	}
	var entry struct {
		User    string       `json:"user"`
		UserID  string       `json:"userId"`
		Removed []removedRef `json:"removed"`
	}
	first := rs[0]
	entry.User, entry.UserID = first.MemberName, first.MemberID
	names := make([]string, 0, len(rs))
	for _, r := range rs {
		names = append(names, r.GroupName)
		entry.Removed = append(entry.Removed, removedRef{Group: r.GroupName, GroupID: r.GroupID, Source: r.Source})
	}
	return rec.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventUserGroupsSynced, Outcome: audit.Success, Actor: actor,
		Subject: audit.Subject{Kind: "user", ID: first.MemberID, Name: first.MemberName},
		Details: details(map[string]any{"provider": strings.TrimPrefix(first.Source, "oidc:"), "added": []string{}, "removed": names}),
		Journal: details(entry),
	})
}
