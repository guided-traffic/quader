package account

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// ApplyDeclared makes ci_provider_connections exactly the connections ci.providers declares (R-CI-037, Q-CI-80), in the caller's
// transaction, which is the one of quader migrate: no replica writes them, so replicas of two releases during a rolling update never
// overwrite each other. A connection that the values no longer list is deleted, and with it, through the cascades, every account
// users connected at it and their access; each such account gets ci_account.disconnected with by configuration. It returns the
// number of connections deleted.
func ApplyDeclared(ctx context.Context, tx meta.Tx, rec audit.Recorder, actor audit.Actor, providers []config.CIProvider) (int64, error) {
	qs, err := queries(tx)
	if err != nil {
		return 0, err
	}
	names := make([]string, 0, len(providers))
	for _, p := range providers {
		names = append(names, p.Name)
		if err := qs.CiProviderConnectionUpsert(ctx, q.CiProviderConnectionUpsertParams{
			Name: p.Name, Kind: p.Kind, WebUrl: p.EffectiveWebURL(), ApiUrl: p.EffectiveAPIURL(), ClientID: p.ClientID,
			CaBundleRef: p.CABundleRef, UseOutboundProxy: p.UseOutboundProxy,
		}); err != nil {
			return 0, err
		}
	}
	slices.Sort(names)
	removed, err := qs.CiProviderConnectionsRemoved(ctx, names)
	if err != nil {
		return 0, err
	}
	for _, r := range removed {
		if r.AccountID == "" {
			continue
		}
		if err := rec.RecordTx(ctx, tx, event(audit.EventCIAccountDisconnected, actor, audit.Source{}, r.PrincipalID,
			map[string]any{"provider": r.Name, "accountId": r.AccountID, "login": r.Login, "by": "configuration"})); err != nil {
			return 0, err
		}
	}
	return qs.CiProviderConnectionsDelete(ctx, names)
}

func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errors.New("account: the transaction does not come from the PostgreSQL store")
	}
	return q.New(ptx), nil
}

// optTime is a nullable time of a row, nil when it is NULL.
func optTime(valid bool, t time.Time) *time.Time {
	if !valid {
		return nil
	}
	return &t
}

func mustJSON(v map[string]any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return b
}
