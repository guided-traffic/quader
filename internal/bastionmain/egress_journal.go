package bastionmain

import (
	"context"
	"encoding/json"
	"net/netip"
	"slices"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A removal of networks a registration's Bastion connects from is journaled (R-BAS-017, R-HA-054): a restore to t brings the list
// back as it was at t, and the replay removes again what was removed after t, so a restore never lets a token speak for its callers
// from more networks than an administrator last allowed. Adding networks widens and is not journaled. It writes no audit event
// (Q-AUTHZ-232); every replica's snapshot follows the change area bastion_egress.

// egressEntry is the journal entry of a bastion.updated that removed networks: the registration's principal ID, its name for display,
// and the networks removed. Nil when the change removed none, which writes the event without an entry.
func egressEntry(id, name string, before, after []netip.Prefix) json.RawMessage {
	var removed []string
	for _, p := range before {
		if !slices.Contains(after, p) {
			removed = append(removed, p.String())
		}
	}
	if len(removed) == 0 {
		return nil
	}
	return mustJSON(map[string]any{"principalId": id, "name": name, "removed": removed})
}

// networks reports whether every entry is a network in its masked form, as egressEntry writes it.
func networks(entries []string) bool {
	for _, s := range entries {
		p, err := netip.ParsePrefix(s)
		if err != nil || p.Masked() != p {
			return false
		}
	}
	return true
}

func init() {
	journal.Register(journal.Handler{Domain: "bastion", Events: []string{audit.EventBastionUpdated}, Apply: replayEgressRemoved})
}

func replayEgressRemoved(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	var e struct {
		PrincipalID string   `json:"principalId"`
		Removed     []string `json:"removed"`
	}
	if !o.Into(&e) || !journal.IsUUID(e.PrincipalID) {
		return o.Malformed("principalId is not an ID"), nil
	}
	if len(e.Removed) == 0 || len(e.Removed) > MaxEgress {
		return o.Malformed("removed names no network or more than a list holds"), nil
	}
	if !networks(e.Removed) {
		return o.Malformed("removed holds an entry that is no network"), nil
	}
	qs := principal.Queries(tx)
	rows, err := qs.IdentityPrincipalByID(ctx, e.PrincipalID)
	if err != nil {
		return journal.Result{}, err
	}
	if len(rows) == 0 || rows[0].Kind != string(principal.KindBastion) {
		return o.Result(journal.SubjectUnknown, e.PrincipalID), nil
	}
	name := rows[0].Name
	changed, err := qs.BastionEgressRemove(ctx, q.BastionEgressRemoveParams{ID: e.PrincipalID, Removed: e.Removed})
	if err != nil {
		return journal.Result{}, err
	}
	if len(changed) == 0 {
		return o.Result(journal.AlreadyInEffect, name+".egress"), nil
	}
	if err := env.Notify(tx, cluster.AreaBastionEgress, 1, map[string]string{"bastion": e.PrincipalID}); err != nil {
		return journal.Result{}, err
	}
	return o.Result(journal.Applied, name+".egress"), nil
}
