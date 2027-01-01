// Package store keeps the status badges of the main installation (api-and-ui.md R-API-087, migrations 00170, 00354 and
// 00391): per endpoint and address (a repository, a package or a file, a version or the newest), the three rendered pictures, so that a
// request renders nothing and reads at most one row. An endpoint keeps its own row of an address, since its exposure rules decide which
// version is the newest there (Q-API-20900). The database keys a row by the SHA-256 of its subject, so no path is too long to keep (Q-API-650). The
// address's first request writes its row; the job status-badges keeps the rows current and deletes those that name nothing public any
// more, and announces each of its writes in the change area status_badge.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/statusbadge"
)

// Key is an address on an endpoint: the endpoint's name, the repository, the package's normalized name or the file's path, and the
// version ("" for the newest).
type Key struct {
	Endpoint string
	RepoID   int64
	Subject  string
	Version  string
}

// Pictures are an address's three pictures.
type Pictures map[statusbadge.Check]statusbadge.Picture

// Kept is an address the job keeps current: its key, its repository's name now and the fingerprint of its pictures.
type Kept struct {
	Key
	Project, Repository string
	Fingerprint         string
}

// Change is what the job writes for an address: its states now, or none when it names nothing public any more.
type Change struct {
	Key    Key
	States []statusbadge.State
}

// Notifier notifies a change area in a transaction (*cluster.Changes).
type Notifier interface {
	Notify(tx meta.Tx, area string, version int, payload any) error
}

// Store is the one door to the table status_badge.
type Store struct {
	run     meta.Runner
	changes Notifier
}

// New returns the store; changes may be nil where nothing writes through Apply (an api replica).
func New(run meta.Runner, changes Notifier) *Store { return &Store{run: run, changes: changes} }

var errForeignTx = errors.New("statusbadge store: not a PostgreSQL transaction")

func (s *Store) in(ctx context.Context, fn func(qs *q.Queries, tx meta.Tx) error) error {
	return s.run.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errForeignTx
		}
		return fn(q.New(ptx), tx)
	})
}

// Get reads an address's pictures, one read by the primary key, which holds the subject's hash; false when none is kept.
func (s *Store) Get(ctx context.Context, k Key) (Pictures, bool, error) {
	var raw []string
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) (err error) {
		raw, err = qs.StatusBadge(ctx, q.StatusBadgeParams{RepositoryID: k.RepoID, Endpoint: k.Endpoint, Subject: k.Subject, Version: k.Version})
		return err
	})
	if err != nil || len(raw) == 0 {
		return nil, false, err
	}
	p, err := decode([]byte(raw[0]))
	return p, err == nil, err
}

// Insert keeps the first request's pictures of an address; a row the job wrote meanwhile stays, it is the newer.
func (s *Store) Insert(ctx context.Context, k Key, p Pictures, fingerprint string) error {
	doc, err := encode(p)
	if err != nil {
		return err
	}
	return s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		return qs.InsertStatusBadge(ctx, q.InsertStatusBadgeParams{
			RepositoryID: k.RepoID, Endpoint: k.Endpoint, Subject: k.Subject, Version: k.Version, Fingerprint: fingerprint, Pictures: doc,
		})
	})
}

// Keys lists every kept address with its repository's name and fingerprint.
func (s *Store) Keys(ctx context.Context) ([]Kept, error) {
	var rows []q.StatusBadgeKeysRow
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) (err error) {
		rows, err = qs.StatusBadgeKeys(ctx)
		return err
	})
	out := make([]Kept, len(rows))
	for i, r := range rows {
		out[i] = Kept{Key: Key{Endpoint: r.Endpoint, RepoID: r.RepositoryID, Subject: r.Subject, Version: r.Version}, Project: r.ProjectKey, Repository: r.RepositoryKey, Fingerprint: r.Fingerprint}
	}
	return out, err
}

// Held reports whether any address is kept: the job's trigger enqueues nothing while none is.
func (s *Store) Held(ctx context.Context) (bool, error) {
	var held bool
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) (err error) {
		held, err = qs.StatusBadgesHeld(ctx)
		return err
	})
	return held, err
}

// Apply writes the job's changes in one transaction and notifies the change area status_badge once in it, so every api replica forgets
// what it holds and reads each changed address's row once (R-API-087). It answers how many rows it changed and deleted.
func (s *Store) Apply(ctx context.Context, changes []Change) (changed, deleted int, err error) {
	if len(changes) == 0 {
		return 0, 0, nil
	}
	err = s.in(ctx, func(qs *q.Queries, tx meta.Tx) error {
		changed, deleted = 0, 0
		for _, c := range changes {
			p := q.DeleteStatusBadgeParams{RepositoryID: c.Key.RepoID, Endpoint: c.Key.Endpoint, Subject: c.Key.Subject, Version: c.Key.Version}
			if len(c.States) == 0 {
				n, err := qs.DeleteStatusBadge(ctx, p)
				if err != nil {
					return err
				}
				deleted += int(n)
				continue
			}
			pictures, fp := Render(c.States)
			doc, err := encode(pictures)
			if err != nil {
				return err
			}
			n, err := qs.UpdateStatusBadge(ctx, q.UpdateStatusBadgeParams{
				RepositoryID: p.RepositoryID, Endpoint: p.Endpoint, Subject: p.Subject, Version: p.Version, Fingerprint: fp, Pictures: doc,
			})
			if err != nil {
				return err
			}
			changed += int(n)
		}
		if changed+deleted == 0 || s.changes == nil {
			return nil
		}
		return s.changes.Notify(tx, cluster.AreaStatusBadge, 1, struct{}{})
	})
	return changed, deleted, err
}

// Render draws the pictures of an address's states and their fingerprint, which the job compares: the tags of every picture and document.
// It follows the bytes and not the states, so a release that draws a state otherwise gives another one and the job replaces the kept rows
// of the release before (Q-API-14910).
func Render(states []statusbadge.State) (Pictures, string) {
	p := make(Pictures, len(states))
	var fingerprint strings.Builder
	for _, st := range states {
		pic := statusbadge.Render(st)
		p[st.Check] = pic
		fingerprint.WriteString(pic.SVGETag + pic.JSONETag)
	}
	return p, fingerprint.String()
}

// Fingerprint is the fingerprint of the pictures this release draws of an address's states, microseconds a picture.
func Fingerprint(states []statusbadge.State) string {
	_, fingerprint := Render(states)
	return fingerprint
}

// stored is a picture in the row.
type stored struct {
	SVG  string `json:"svg"`
	JSON string `json:"json"`
}

func encode(p Pictures) ([]byte, error) {
	doc := make(map[statusbadge.Check]stored, len(p))
	for c, pic := range p {
		doc[c] = stored{SVG: string(pic.SVG), JSON: string(pic.JSON)}
	}
	return json.Marshal(doc)
}

func decode(raw []byte) (Pictures, error) {
	var doc map[statusbadge.Check]stored
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("statusbadge store: a kept row: %w", err)
	}
	out := make(Pictures, len(doc))
	for c, st := range doc {
		out[c] = statusbadge.PictureOf([]byte(st.SVG), []byte(st.JSON))
	}
	return out, nil
}
