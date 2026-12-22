package deb

import (
	"context"
	"encoding/hex"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/meta"
)

// eventStore is the group of the data port that records the events of package files (R-DEB-033).
type eventStore struct{ *group }

type coordJSON struct {
	Distribution string `json:"distribution"`
	Component    string `json:"component"`
}

func coordsJSON(cs []rows.Coordinate) []coordJSON {
	out := make([]coordJSON, 0, len(cs))
	for _, c := range cs {
		out = append(out, coordJSON{Distribution: c.Suite, Component: c.Component})
	}
	return out
}

// event completes an audit event of the data port: the repository, the path as the subject, the actor of the request when it is the
// principal with the id, and the source.
func (g *group) event(ctx context.Context, typ, repoKey, path, actorID string, details, journal []byte) audit.Event {
	ev := audit.Event{
		Type: typ, Outcome: audit.Success,
		Subject:    audit.Subject{Kind: "package", Name: repoKey + "/" + path},
		Repository: repoKey, Path: path, Details: details, Journal: journal,
	}
	if g.o.Source != nil {
		ev.Source = g.o.Source(ctx)
	}
	ev.Actor = g.actorOf(ctx, actorID)
	return ev
}

// actorOf describes the actor of an event the hook could name only by the principal's id: the actor of the request when it is the
// principal with that id, else a user with that id, else the system actor "removal".
func (g *group) actorOf(ctx context.Context, id string) audit.Actor {
	if id == "" {
		return audit.Actor{Kind: "system", Name: "removal"}
	}
	if g.o.Actor != nil {
		if a := g.o.Actor(ctx); a.Kind != "" && a.ID == id {
			return a
		}
	}
	return audit.Actor{Kind: "user", ID: id}
}

// RecordPackageDeleted writes deb.package.deleted. It carries no journal entry: the file's own event does (storage.md Q-STOR-792).
func (s eventStore) RecordPackageDeleted(ctx context.Context, tx meta.Tx, in rows.PackageDeleted) error {
	d := map[string]any{
		"path": in.Path, "package": in.Package, "version": in.Version, "architecture": in.Architecture, "sha256": hex.EncodeToString(in.SHA256[:]),
	}
	if in.Unit != "" {
		d["unit"] = in.Unit
	}
	details, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventDebPackageDeleted, in.RepoKey, in.Path, in.Actor, details, nil))
}

// RecordCoordinatesChanged writes deb.coordinates.changed (R-DEB-009) with its journal entry: the file by path and digest and every
// coordinate it has after the change, which the replay sets again (R-DEB-032, Q-DEB-302).
func (s eventStore) RecordCoordinatesChanged(ctx context.Context, tx meta.Tx, in rows.CoordinatesChangedEvent) error {
	details, err := json.Marshal(map[string]any{"path": in.Path, "added": coordsJSON(in.Added), "removed": coordsJSON(in.Removed)})
	if err != nil {
		return err
	}
	entry, err := json.Marshal(coordinatesEntry{
		Repository: in.RepoID, Path: in.Path, SHA256: hex.EncodeToString(in.SHA256[:]), Coordinates: coordsJSON(in.Coordinates), ActorID: in.Actor,
	})
	if err != nil {
		return err
	}
	return s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventDebCoordinatesChanged, in.RepoKey, in.Path, in.Actor, details, entry))
}
