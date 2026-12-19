package huggingface

import (
	"context"
	"encoding/hex"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
	"github.com/guided-traffic/quader/internal/meta"
)

// Audit is what the port records a package's commits with (formats/huggingface.md R-HF-022, Q-HF-117, repositories-and-proxy.md
// R-REPO-048): package.published of each commit, the create's with the guards of a first version, and repository.remote_package_shadowed
// when the create shadows a remote member's package on the strength of manage. A store without one records none: an administrator's command
// and a test's seeding write no publish.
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

// RecordPublished implements the port: package.published of the commit with its files (at most 1,000, audit.Published), with the guards
// of a first version on the package's create (audit.PublishGuards: the auto claim's outcome, an undetermined shadowing check), and
// repository.remote_package_shadowed with the package and the pairs of a virtual repository and the remote member that serves the package, in
// the commit's transaction.
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, in rows.Published) error {
	if s.audit.Recorder == nil {
		return nil
	}
	details := audit.Published{Package: in.Package, Version: in.Commit, Format: "huggingface", Unit: in.Package}
	for _, f := range in.Files[:min(len(in.Files), maxPublishedFiles)] {
		details.Files = append(details.Files, audit.PublishedFile{Path: f.Path, SHA256: hex.EncodeToString(f.SHA256[:]), Size: f.Size})
	}
	details.Guards(in.Claim, in.ShadowUndetermined)
	raw, err := details.Data()
	if err != nil {
		return err
	}
	if err := s.audit.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventPackagePublished, in, raw)); err != nil {
		return err
	}
	if len(in.Shadowed) == 0 {
		return nil
	}
	exposure := make([]map[string]string, len(in.Shadowed))
	for i, p := range in.Shadowed {
		exposure[i] = map[string]string{"virtual": p.Virtual, "remote": p.Remote}
	}
	if raw, err = json.Marshal(map[string]any{"package": in.Package, "exposure": exposure}); err != nil {
		return err
	}
	return s.audit.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventRepositoryRemotePackageShadowed, in, raw))
}

// maxPublishedFiles is the number of a commit's files package.published lists, the event schema's bound.
const maxPublishedFiles = 1000

// event is an event of a package's commit with its details.
func (s *Store) event(ctx context.Context, typ string, in rows.Published, details json.RawMessage) audit.Event {
	ev := audit.Event{
		Type: typ, Outcome: audit.Success, Subject: audit.Subject{Kind: "package", Name: in.RepoKey + "/" + in.Package},
		Repository: in.RepoKey, Path: in.Package, Details: details, Actor: s.actorOf(ctx, in.Actor),
	}
	if s.audit.Source != nil {
		ev.Source = s.audit.Source(ctx)
	}
	return ev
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
