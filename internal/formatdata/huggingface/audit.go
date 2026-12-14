package huggingface

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
	"github.com/guided-traffic/quader/internal/meta"
)

// Audit is what the port records its security events with: repository.remote_package_shadowed of a model's first create through the
// shadowing check on the strength of manage (formats/huggingface.md R-HF-022, repositories-and-proxy.md R-REPO-048). A store without
// one records none: an administrator's command and a test's seeding write no create.
type Audit struct {
	Recorder audit.Recorder
	// Source describes the request of an event; Actor its principal.
	Source func(ctx context.Context) audit.Source
	Actor  func(ctx context.Context) audit.Actor
}

// Audited gives the store what it records its events with and returns it; the composition root calls it once, before the replica serves.
func (s *Store) Audited(a Audit) *Store {
	s.audit = a
	return s
}

// RecordShadowed implements the port: the event with the model and the pairs of a virtual repository and the remote member that
// serves the model, in the create's transaction.
func (s *Store) RecordShadowed(ctx context.Context, tx meta.Tx, in rows.Shadowed) error {
	if s.audit.Recorder == nil || len(in.Pairs) == 0 {
		return nil
	}
	exposure := make([]map[string]string, len(in.Pairs))
	for i, p := range in.Pairs {
		exposure[i] = map[string]string{"virtual": p.Virtual, "remote": p.Remote}
	}
	raw, err := json.Marshal(map[string]any{"package": in.Model, "exposure": exposure})
	if err != nil {
		return err
	}
	ev := audit.Event{
		Type: audit.EventRepositoryRemotePackageShadowed, Outcome: audit.Success,
		Subject:    audit.Subject{Kind: "package", Name: in.RepoKey + "/" + in.Model},
		Repository: in.RepoKey, Path: in.Model, Details: raw, Actor: s.actorOf(ctx, in.Actor),
	}
	if s.audit.Source != nil {
		ev.Source = s.audit.Source(ctx)
	}
	return s.audit.Recorder.RecordTx(ctx, tx, ev)
}

// actorOf describes the actor of an event by the principal's id: the actor of the request when it is that principal, else a user with
// that id.
func (s *Store) actorOf(ctx context.Context, id string) audit.Actor {
	if s.audit.Actor != nil {
		if a := s.audit.Actor(ctx); a.Kind != "" && a.ID == id {
			return a
		}
	}
	return audit.Actor{Kind: "user", ID: id}
}
