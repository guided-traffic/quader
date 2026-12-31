// Package hex is the data port of the Hex format (Q-ARCH-193, formats/hex.md R-HEX-006, R-HEX-010 to R-HEX-016): the statements on
// hex_releases, hex_packages and hex_key_lists (internal/meta/postgres/queries/{hex,hex_remote,hex_view}.sql, migration 00332) behind the
// Store interface that internal/formats/hex declares, the repository's signing key read from the platform's custody, and the events
// package.published of a publish and package.metadata_changed of a retirement. The format runs no SQL; this package holds it, and the
// composition root binds one value per replica. The values that cross it are those of internal/formats/hex/rows, a leaf.
package hex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/marks"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repokeys"
)

// The tables are data (R-BAK-004): a restore brings back the releases with their items, and a remote's packages and key lists with its
// cache.
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	tables.Register("hex_releases", tables.Data, tables.Options{})
	tables.Register("hex_packages", tables.Data, tables.Options{})
	tables.Register("hex_key_lists", tables.Data, tables.Options{})
}

// KeyCustody is what the data port reads of the platform's custody (internal/repokeys, R-REPO-080): the keys of a repository for its
// public_key and the key that signs its registry resources (R-HEX-006).
type KeyCustody interface {
	List(ctx context.Context, repoID int64) (repokeys.Listing, error)
	Signers(ctx context.Context, repoID int64) ([]repokeys.SigningKey, error)
}

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Recorder records package.published in the transaction of a publish; nil records none.
	Recorder audit.Recorder
	// Source describes the request of an event; Actor its principal.
	Source func(ctx context.Context) audit.Source
	Actor  func(ctx context.Context) audit.Actor
	// Keys is the custody of the repositories' signing keys (R-HEX-006).
	Keys KeyCustody
}

// Store implements the data port of the format.
type Store struct{ o Options }

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "hex: the data port needs a database")
	}
	return &Store{o: o}, nil
}

var errForeignTx = errors.New("hex: the transaction is not one of internal/meta/postgres")

func txQueries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

// run runs fn in tx when there is one and in a short transaction of its own otherwise.
func (s *Store) run(ctx context.Context, tx meta.Tx, fn func(qs *q.Queries) error) error {
	in := func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		return fn(qs)
	}
	if tx != nil {
		return in(tx)
	}
	return s.o.DB.InTx(ctx, in)
}

func sum32(b []byte) (out [32]byte) {
	copy(out[:], b)
	return out
}

// retirement is a release's retirement from its columns, nil for a release that is not retired.
func retirement(retired bool, reason int16, msg string) *rows.Retirement {
	if !retired {
		return nil
	}
	return &rows.Retirement{Reason: int32(reason), Message: msg}
}

// Release implements the port.
func (s *Store) Release(ctx context.Context, tx meta.Tx, repoID int64, name, version string) (rows.Held, bool, error) {
	var out rows.Held
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		out, found = rows.Held{}, false
		rs, err := qs.HexRelease(ctx, q.HexReleaseParams{RepoID: repoID, Name: name, Version: version})
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out = rows.Held{
			Version: r.Version, InnerChecksum: sum32(r.InnerChecksum), OuterChecksum: sum32(r.OuterChecksum), Stored: r.Held,
			Trashed: r.Trashed, Retired: retirement(r.RetiredReason.Valid, r.RetiredReason.Int16, r.RetiredMsg), DocsItem: r.DocsItemID,
		}
		found = true
		return nil
	})
	return out, found, err
}

// PutRelease implements the port.
func (s *Store) PutRelease(ctx context.Context, tx meta.Tx, r rows.Release) error {
	rj, err := requirementsJSON(r.Requirements)
	if err != nil {
		return err
	}
	mj, err := json.Marshal(r.Meta)
	if err != nil {
		return err
	}
	arg := q.HexPutReleaseParams{
		RepoID: r.RepoID, Name: r.Name, Version: r.Version, Precedence: r.Precedence, ItemID: r.ItemID,
		InnerChecksum: r.InnerChecksum[:], OuterChecksum: r.OuterChecksum[:], Requirements: rj, Meta: mj, ReadmeName: r.Readme.Name,
		Readme: blob(r.Readme.Text), ReadmeCut: r.Readme.Cut,
	}
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.HexPutRelease(ctx, arg) })
}

// DropRelease implements the port.
func (s *Store) DropRelease(ctx context.Context, tx meta.Tx, repoID int64, name, version string, itemID int64) error {
	arg := q.HexDropReleaseParams{RepoID: repoID, Name: name, Version: version, ItemID: itemID}
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.HexDropRelease(ctx, arg) })
}

// Listed implements the port.
func (s *Store) Listed(ctx context.Context, repoID int64) ([]rows.Listed, error) {
	var out []rows.Listed
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.HexListed(ctx, repoID)
		out = make([]rows.Listed, 0, len(rs))
		for _, r := range rs {
			out = append(out, rows.Listed{Name: r.Name, Version: r.Version, Retired: r.Retired, ChangedAt: r.ChangedAt.Time})
		}
		return err
	})
	return out, err
}

// PackageReleases implements the port.
func (s *Store) PackageReleases(ctx context.Context, repoID int64, name string) ([]rows.Served, error) {
	var out []rows.Served
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.HexPackageReleases(ctx, q.HexPackageReleasesParams{RepoID: repoID, Name: name})
		if err != nil {
			return err
		}
		out = make([]rows.Served, 0, len(rs))
		for _, r := range rs {
			sv, err := served(name, r)
			if err != nil {
				return err
			}
			out = append(out, sv)
		}
		return nil
	})
	return out, err
}

// Withheld implements the port.
func (s *Store) Withheld(ctx context.Context, repoIDs []int64, names []string) ([]rows.Withheld, error) {
	if len(repoIDs) == 0 || len(names) == 0 {
		return nil, nil
	}
	var out []rows.Withheld
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.HexWithheld(ctx, q.HexWithheldParams{RepoIds: repoIDs, Names: names})
		out = make([]rows.Withheld, 0, len(rs))
		for _, r := range rs {
			out = append(out, rows.Withheld(r))
		}
		return err
	})
	return out, err
}

// PackageDetails implements the port.
func (s *Store) PackageDetails(ctx context.Context, repoID int64, name string) ([]rows.Detail, error) {
	var out []rows.Detail
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.HexPackageDetails(ctx, q.HexPackageDetailsParams{RepoID: repoID, Name: name})
		if err != nil {
			return err
		}
		out = make([]rows.Detail, 0, len(rs))
		for _, r := range rs {
			d := rows.Detail{
				Version: r.Version, OuterChecksum: sum32(r.OuterChecksum), Retired: retirement(r.RetiredReason.Valid, r.RetiredReason.Int16, r.RetiredMsg),
				HasDocs: r.HasDocs, PublishedAt: r.PublishedAt.Time, ChangedAt: r.ChangedAt.Time,
			}
			if err := json.Unmarshal(r.Requirements, &d.Requirements); err != nil {
				return fmt.Errorf("hex: the requirements of %s %s: %w", name, r.Version, err)
			}
			if err := json.Unmarshal(r.Meta, &d.Meta); err != nil {
				return fmt.Errorf("hex: the metadata of %s %s: %w", name, r.Version, err)
			}
			out = append(out, d)
		}
		return nil
	})
	return out, err
}

// SetDocs implements the port.
func (s *Store) SetDocs(ctx context.Context, tx meta.Tx, repoID int64, name, version string, itemID int64) (bool, error) {
	var n int64
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		n, err = qs.HexSetDocs(ctx, q.HexSetDocsParams{RepoID: repoID, Name: name, Version: version, DocsItemID: itemID})
		return err
	})
	return n > 0, err
}

// SetRetirement implements the port: the row's reason and message, and package.metadata_changed with the change yank (with the reason
// as the platform's yank reads it) or unyank, in tx, which holds the package's lock.
func (s *Store) SetRetirement(ctx context.Context, tx meta.Tx, c rows.RetireChange) error {
	arg := q.HexSetRetirementParams{RepoID: c.RepoID, Name: c.Name, Version: c.Version}
	details := map[string]any{"package": c.Name, "version": c.Version, "change": audit.ChangeUnyank}
	if c.Retired != nil {
		arg.RetiredReason.Int16, arg.RetiredReason.Valid = int16(c.Retired.Reason), true //nolint:gosec // G115: Hex's reason is 0 to 4
		arg.RetiredMsg = c.Retired.Message
		details["change"] = audit.ChangeYank
		if c.Text != "" {
			details["reason"] = c.Text
		}
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	if n, err := qs.HexSetRetirement(ctx, arg); err != nil || n == 0 || s.o.Recorder == nil {
		return err
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	ev := s.event(ctx, audit.EventPackageMetadataChanged, c.RepoKey, c.Name, c.Actor, raw)
	e, mark := retirementEntry(c)
	ev.Journal, err = marks.EncodeVersion(ctx, qs, e, mark)
	if err != nil {
		return err
	}
	return s.o.Recorder.RecordTx(ctx, tx, ev)
}

// CopyRelease implements the port.
func (s *Store) CopyRelease(ctx context.Context, tx meta.Tx, fromRepoID, toRepoID int64, name, version string, itemID int64) (bool, error) {
	var n int64
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		n, err = qs.HexCopyRelease(ctx, q.HexCopyReleaseParams{
			FromRepoID: fromRepoID, ToRepoID: toRepoID, Name: name, Version: version, ItemID: itemID,
		})
		return err
	})
	return n > 0, err
}

// CallerEmail implements the port.
func (s *Store) CallerEmail(ctx context.Context, principalID string) (string, error) {
	if principalID == "" {
		return "", nil
	}
	var out string
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.HexCallerEmail(ctx, principalID)
		if len(rs) > 0 {
			out = rs[0]
		}
		return err
	})
	return out, err
}

// served is a row of a release as the registry renders it.
func served(name string, r q.HexPackageReleasesRow) (rows.Served, error) {
	sv := rows.Served{
		Version: r.Version, InnerChecksum: sum32(r.InnerChecksum), OuterChecksum: sum32(r.OuterChecksum),
		PublishedAt: r.PublishedAt.Time, ChangedAt: r.ChangedAt.Time, Unknown: r.Unknown, Held: r.Held,
	}
	if err := json.Unmarshal(r.Requirements, &sv.Requirements); err != nil {
		return rows.Served{}, fmt.Errorf("hex: the requirements of %s %s: %w", name, r.Version, err)
	}
	if r.RetiredReason.Valid {
		sv.Retired = &rows.Retirement{Reason: int32(r.RetiredReason.Int16), Message: r.RetiredMsg}
	}
	return sv, nil
}

// StoredVersions implements the port.
func (s *Store) StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		var err error
		out, err = qs.HexStoredVersions(ctx, q.HexStoredVersionsParams{RepoID: repoID, Name: name, MaxRows: int64(limit)})
		return err
	})
	return out, err
}

// errNoCustody is the failure of a port the composition root gave no custody.
func errNoCustody() error {
	return errs.E(errs.Internal, errs.CodeInternal, "hex: the data port reads the signing keys from a custody it was not given")
}

// PublicKey implements the port: the PEM of the primary key's SubjectPublicKeyInfo, nil when the repository has none.
func (s *Store) PublicKey(ctx context.Context, repoID int64) ([]byte, error) {
	if s.o.Keys == nil {
		return nil, errNoCustody()
	}
	l, err := s.o.Keys.List(ctx, repoID)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(l.Keys, func(k repokeys.Key) bool { return k.State == repokeys.StatePrimary }); i >= 0 {
		return []byte(l.Keys[i].PublicKey), nil
	}
	return nil, nil
}

// SignRegistry implements the port: the payload signed with the primary key, RSA PKCS#1 v1.5 over its SHA-512 (R-HEX-006). Rotation
// announce signs with the primary alone (Q-HEX-5), which is the custody's first signer; the key is opened for this one call, compared
// with pem, used once and dropped, and only the signature leaves the port (Q-ARCH-1503). The secrets are cleared.
func (s *Store) SignRegistry(ctx context.Context, repoID int64, pem, payload []byte) ([]byte, error) {
	if s.o.Keys == nil {
		return nil, errNoCustody()
	}
	want, err := registry.ParseRSAPublicKey(pem)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The repository's public key cannot be read.", errs.WithCause(err))
	}
	keys, err := s.o.Keys.Signers(ctx, repoID)
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, rows.ErrNoSigningKey
	}
	for _, k := range keys[1:] {
		clear(k.Secret)
	}
	key, err := repokeys.OpenRSASigner(keys[0].Secret)
	if err != nil {
		return nil, fmt.Errorf("hex: the signing key cannot be read back: %w", err)
	}
	if !want.Equal(key.Public()) {
		return nil, rows.ErrSigningKeyChanged
	}
	return registry.SignRSA(payload, key)
}

// KeysChanged is the format's part of a change of a repository's keys, the custody's hook (repokeys.Format.Changed): nothing, as every
// registry resource is rendered per request and kept by an input that names the key in force (R-HEX-012, Q-HEX-117).
func (s *Store) KeysChanged(context.Context, meta.Tx, int64) error { return nil }

// RecordPublished writes package.published of a stored release, with the guards of a first version (audit.PublishGuards: the auto
// claim's outcome, an undetermined shadowing check), and repository.remote_package_shadowed when the release shadows a remote member's
// package on the strength of manage (R-REPO-048), in the transaction of the publish.
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, in rows.Published) error {
	if s.o.Recorder == nil {
		return nil
	}
	details := audit.Published{
		Package: in.Name, Version: in.Version, Files: []audit.PublishedFile{audit.File(in.Path, in.SHA256, in.Size)}, Format: "hex",
		CopiedFrom: in.CopiedFrom,
	}
	details.Guards(in.Claim, in.ShadowUndetermined)
	raw, err := details.Data()
	if err != nil {
		return err
	}
	if err := s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventPackagePublished, in.RepoKey, in.Name, in.Actor, raw)); err != nil {
		return err
	}
	if len(in.Shadowed) == 0 {
		return nil
	}
	exposure := make([]map[string]string, len(in.Shadowed))
	for i, p := range in.Shadowed {
		exposure[i] = map[string]string{"virtual": p.Virtual, "remote": p.Remote}
	}
	if raw, err = json.Marshal(map[string]any{"package": in.Name, "exposure": exposure}); err != nil {
		return err
	}
	return s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventRepositoryRemotePackageShadowed, in.RepoKey, in.Name, in.Actor, raw))
}

func (s *Store) event(ctx context.Context, typ, repoKey, name, actorID string, details []byte) audit.Event {
	ev := audit.Event{
		Type: typ, Outcome: audit.Success,
		Subject:    audit.Subject{Kind: "package", Name: repoKey + "/" + name},
		Repository: repoKey, Path: name, Details: details,
	}
	if s.o.Source != nil {
		ev.Source = s.o.Source(ctx)
	}
	ev.Actor = s.actorOf(ctx, actorID)
	return ev
}

// actorOf describes the actor of an event by the principal's id: the actor of the request when it is that principal, else a user with
// that id.
func (s *Store) actorOf(ctx context.Context, id string) audit.Actor {
	if s.o.Actor != nil {
		if a := s.o.Actor(ctx); a.Kind != "" && a.ID == id {
			return a
		}
	}
	if id == "" {
		return audit.Actor{Kind: "system", Name: "hex"}
	}
	return audit.Actor{Kind: "user", ID: id}
}
