// Package nuget is the data port of the NuGet format (Q-ARCH-193, D-1): the statements on
// the NuGet tables (internal/meta/postgres/queries/nuget_local.sql), behind the Store
// interface that internal/formats/nuget declares. The format runs no SQL; this package
// holds it, and the composition root binds one value per replica.
//
// It is a domain package: it imports neither the format nor the edge, so the values that
// cross the port are those of internal/formats/nuget/rows, a leaf both import. It owns the
// four tables of migration 00017_nuget and registers them with the backup (tables.go), so
// that the package must be linked wherever the migrated schema is checked against the
// registry (cmd/quader/registry.go).
//
// The store persists what the format decided: the version order is the sort key the format
// computed, the ID and version arrive normalized, and the store never parses either. It
// enforces what the database can and writes the audit events of the changes in the
// transaction of the change (R-OPS-015): package.published, package.deleted and
// package.metadata_changed, the first two with the journal entry of R-NUGET-033.
//
// The jobs over these tables live here too, such as the indexing of a symbol package (symbols.go).
package nuget

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/marks"
	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
)

var errForeignTx = errors.New("nuget: the transaction is not one of internal/meta/postgres")

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Recorder records the events of the writes in their transactions.
	Recorder audit.Recorder
	// Source gives the source of an audit event for the request in ctx; nil gives none.
	Source func(ctx context.Context) audit.Source
	// Actor gives the actor of the request in ctx. A hook that learns of a removal from the
	// item store (a protocol delete, a raw delete) knows the principal's id and nothing
	// else; the actor of the request completes the event. nil keeps what the format passed.
	Actor func(ctx context.Context) audit.Actor
	// Blobs gives the package view ranged reads over a stored package, to read the README
	// file it holds (view.go). nil leaves the view without README text.
	Blobs BlobReader
	// Limits are the package reader's (nuget.archive), the push's: a stored package is opened within them (R-NUGET-024).
	Limits nupkg.Limits
	// Jobs enqueues the indexing job of a symbol package in the transaction of its push
	// (Q-NUGET-11).
	Jobs Jobs
	// Raised is called in the transaction that raised a package's revision because a remote's registration changed a cached version ([packages.Describe]): the
	// composition root attaches the signal of the change. nil sends none.
	Raised packages.Raised
}

// Store implements the data port of the NuGet format.
type Store struct {
	o Options
	// now extracts the .nuspec of a copy's first versions in its request (BindNuspecExtractor); nil leaves them to the job.
	now *NuspecExtractor
}

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "nuget: no transaction runner")
	}
	if o.Recorder == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "nuget: no audit recorder")
	}
	if o.Jobs == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "nuget: no job queue")
	}
	return &Store{o: o}, nil
}

func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

// stamp renders a time for a statement that casts it to timestamptz.
func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// noActor is the id a tombstone records for a removal that no principal asked for: the
// column is a uuid and not null, and the nil UUID is the one value that names nobody.
const noActor = "00000000-0000-0000-0000-000000000000"

func actorID(by string) string {
	if by == "" {
		return noActor
	}
	return by
}

// maxSearchText bounds each part of the search document: a tsvector holds at most 1 MiB,
// and a .nuspec may be that long (nuget.archive.max_nuspec_bytes), so an unbounded
// description could fail the whole push. The cut is at a character boundary; the words
// beyond it are not found by a search, and the package is complete in every other way.
const maxSearchText = 64 << 10

// cut makes text fit the search document: valid UTF-8, no NUL, at most maxSearchText bytes.
func cut(s string) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "�")
	if len(s) <= maxSearchText {
		return s
	}
	end := maxSearchText
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}

// VersionFacts reads what the immutability and the acknowledged-retry rules need.
func (s *Store) VersionFacts(ctx context.Context, repoID int64, lowerID, lowerVersion string) (rows.VersionFacts, bool, error) {
	var out rows.VersionFacts
	var found bool
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out, found = rows.VersionFacts{}, false
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rs, err := qs.NuGetVersionFacts(ctx, q.NuGetVersionFactsParams{RepositoryID: repoID, LowerID: lowerID, LowerVersion: lowerVersion})
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out = rows.VersionFacts{
			Listed: r.Listed, SHA512: r.Sha512, PublishedBy: r.PublishedBy, PublishedAt: r.PublishedAt.Time, Now: r.Now.Time,
		}
		found = true
		return nil
	})
	return out, found, err
}

// Tombstone reads the tombstone of a number, in the transaction when there is one.
func (s *Store) Tombstone(ctx context.Context, tx meta.Tx, repoID int64, lowerID, lowerVersion string) (rows.Tombstone, bool, error) {
	var out rows.Tombstone
	var found bool
	read := func(tx meta.Tx) error {
		out, found = rows.Tombstone{}, false
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rs, err := qs.NuGetTombstone(ctx, q.NuGetTombstoneParams{RepositoryID: repoID, LowerID: lowerID, LowerVersion: lowerVersion})
		if err != nil || len(rs) == 0 {
			return err
		}
		out, found = rows.Tombstone{SHA512: rs[0].Sha512, Kind: rs[0].Kind}, true
		return nil
	}
	if tx != nil {
		return out, found, read(tx)
	}
	err := s.o.DB.InTx(ctx, read)
	return out, found, err
}

// InsertVersion stores the NuGet row of a version, and records package.published unless
// the version is a cache fill.
func (s *Store) InsertVersion(ctx context.Context, tx meta.Tx, in rows.VersionInput) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	if len(in.PackageTypes) == 0 {
		in.PackageTypes = []string{"dependency"}
	}
	w := foldSearch(in.DeclaredID, in.Title, in.Tags, in.Authors, in.Summary, in.Description)
	fields, err := w.fields()
	if err != nil {
		return err
	}
	if err := qs.NuGetInsertVersion(ctx, q.NuGetInsertVersionParams{
		VersionID: in.VersionID, RepositoryID: in.RepoID, LowerID: in.LowerID, DeclaredID: in.DeclaredID,
		OriginalVersion: in.OriginalVersion, SortKey: in.SortKey, IsPrerelease: in.IsPrerelease, IsSemver2: in.IsSemver2,
		PublishedAt: stamp(in.PublishedAt), PackageTypes: in.PackageTypes, Metadata: string(in.Metadata),
		IDTokens: w.ID, Title: w.Title, Tags: w.Tags, Authors: w.Authors, Summary: w.Summary, Description: w.Description,
		Origin: in.Origin, SearchFields: fields,
	}); err != nil {
		return err
	}
	// Who depends on what (R-API-086): the IDs of the metadata's groups, in the push's or the fill's commit.
	if err := dependents.Put(ctx, qs, in.VersionID, Dependencies(in.Metadata)); err != nil {
		return err
	}
	// The runtimes its target frameworks need (R-VULN-038).
	if err := runtimes.Put(ctx, qs, in.VersionID, Runtimes(in.Metadata)); err != nil {
		return err
	}
	if in.Origin == rows.OriginCache {
		return nil
	}
	journal, err := journalEntry(in.RepoID, in.LowerID, in.LowerVersion, in.SHA512)
	if err != nil {
		return err
	}
	return s.recordPublished(ctx, tx, in.Audit, in.LowerID, in.LowerVersion, in.Files, in.Claim, in.Shadowing, journal)
}

// recordPublished records package.published of the files of a version with the guards of its ID's first own one, and the security event
// repository.remote_package_shadowed when they shadow an ID a remote member serves on the strength of manage (R-REPO-048).
func (s *Store) recordPublished(ctx context.Context, tx meta.Tx, a rows.Audit, lowerID, lowerVersion string, files []rows.File, claim string, sh rows.Shadowing, journal []byte) error {
	// The unit is the version's, as its files' events name it, so that the audit log shows the push as one row (R-OPS-056).
	details := audit.Published{
		Package: lowerID, Version: lowerVersion, Files: publishedFiles(files), Format: "nuget", Unit: lowerID + "@" + lowerVersion,
	}
	details.Guards(claim, sh.Undetermined)
	if err := s.record(ctx, tx, audit.EventPackagePublished, a, lowerID, lowerVersion, details, journal); err != nil {
		return err
	}
	if len(sh.Shadowed) == 0 {
		return nil
	}
	exposure := make([]map[string]string, len(sh.Shadowed))
	for i, p := range sh.Shadowed {
		exposure[i] = map[string]string{"virtual": p.Virtual, "remote": p.Remote}
	}
	return s.record(ctx, tx, audit.EventRepositoryRemotePackageShadowed, a, lowerID, "",
		map[string]any{"package": lowerID, "exposure": exposure}, nil)
}

// journalEntry is the entry of R-NUGET-033 a restore's replay applies: the repository, the
// ID, the URL form of the version and the SHA-512 of the .nupkg, and no secret.
func journalEntry(repoID int64, lowerID, lowerVersion string, sha512 []byte) ([]byte, error) {
	return json.Marshal(map[string]any{
		"repository": repoID, "id": lowerID, "version": lowerVersion, "sha512": hex.EncodeToString(sha512),
	})
}

// InsertTombstone writes the tombstone of a removed version and records package.deleted: the replay of a backup's restore as its own act,
// without a journal entry, since the journal it repeats holds the source's.
func (s *Store) InsertTombstone(ctx context.Context, tx meta.Tx, in rows.TombstoneInput) ([]byte, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	sum, err := qs.NuGetInsertTombstone(ctx, q.NuGetInsertTombstoneParams{
		RepositoryID: in.RepoID, LowerID: in.LowerID, LowerVersion: in.LowerVersion, At: stamp(in.At), By: actorID(in.By), Sha256: in.SHA256,
	})
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The blob of a removed NuGet package is not readable for its tombstone.", errs.WithCause(err))
	}
	if in.Replay {
		in.Audit.Actor = rows.Actor{Kind: "system", Name: "restore"}
	}
	return sum, s.recordDeleted(ctx, tx, in.Audit, in.RepoID, in.LowerID, in.LowerVersion, sum, !in.Replay)
}

// PromoteReserved turns a reserved tombstone into a removal and records package.deleted.
func (s *Store) PromoteReserved(ctx context.Context, tx meta.Tx, in rows.ReservedInput) ([]byte, bool, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, false, err
	}
	sums, err := qs.NuGetPromoteReserved(ctx, q.NuGetPromoteReservedParams{
		RepositoryID: in.RepoID, LowerID: in.LowerID, LowerVersion: in.LowerVersion, By: actorID(in.By),
	})
	if err != nil || len(sums) == 0 {
		return nil, false, err
	}
	return sums[0], true, s.recordDeleted(ctx, tx, in.Audit, in.RepoID, in.LowerID, in.LowerVersion, sums[0], true)
}

// recordDeleted records package.deleted; journaled says that it carries the journal entry, which a replayed removal does not.
func (s *Store) recordDeleted(ctx context.Context, tx meta.Tx, a rows.Audit, repoID int64, lowerID, lowerVersion string, sum []byte, journaled bool) error {
	var entry []byte
	if journaled {
		var err error
		if entry, err = journalEntry(repoID, lowerID, lowerVersion, sum); err != nil {
			return err
		}
	}
	return s.record(ctx, tx, audit.EventPackageDeleted, a, lowerID, lowerVersion,
		// The package is the unit of a delete (R-OPS-056): its files' events name it, and a delete of several versions is one row.
		map[string]any{"package": lowerID, "version": lowerVersion, "unit": lowerID}, entry)
}

// DeleteTombstone removes the tombstone of a version stored again with its bytes.
func (s *Store) DeleteTombstone(ctx context.Context, tx meta.Tx, versionID int64) (bool, error) {
	qs, err := queries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.NuGetDeleteTombstone(ctx, versionID)
	return n > 0, err
}

// FindVersion reads the live version of a number under the package row lock.
func (s *Store) FindVersion(ctx context.Context, tx meta.Tx, repoID int64, lowerID, lowerVersion string) (rows.VersionRef, bool, error) {
	qs, err := queries(tx)
	if err != nil {
		return rows.VersionRef{}, false, err
	}
	rs, err := qs.NuGetFindVersion(ctx, q.NuGetFindVersionParams{RepositoryID: repoID, LowerID: lowerID, LowerVersion: lowerVersion})
	if err != nil || len(rs) == 0 {
		return rows.VersionRef{}, false, err
	}
	return rows.VersionRef{VersionID: rs[0].VersionID, Listed: rs[0].Listed}, true, nil
}

// SetListed unlists or relists a version and records package.metadata_changed when the
// listing changed.
func (s *Store) SetListed(ctx context.Context, tx meta.Tx, in rows.ListingInput) (bool, error) {
	qs, err := queries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.NuGetSetListed(ctx, q.NuGetSetListedParams{Listed: in.Listed, VersionID: in.VersionID})
	if err != nil || n == 0 {
		return false, err
	}
	change := audit.ChangeUnlist
	if in.Listed {
		change = audit.ChangeRelist
	}
	entry, err := marks.EncodeVersion(ctx, qs, markEntry(in.RepoID, in.LowerID, in.LowerVersion, change), nil)
	if err != nil {
		return false, err
	}
	return true, s.record(ctx, tx, audit.EventPackageMetadataChanged, in.Audit, in.LowerID, in.LowerVersion,
		map[string]any{"package": in.LowerID, "version": in.LowerVersion, "change": change}, entry)
}

// SetDeprecation sets or clears a local version's deprecation and records package.metadata_changed (R-NUGET-036).
func (s *Store) SetDeprecation(ctx context.Context, tx meta.Tx, in rows.DeprecationInput) (bool, error) {
	qs, err := queries(tx)
	if err != nil {
		return false, err
	}
	raw, change := "", audit.ChangeUndeprecate
	var mark any
	details := map[string]any{"package": in.LowerID, "version": in.LowerVersion}
	if d := in.Deprecation; d != nil {
		b, err := json.Marshal(d)
		if err != nil {
			return false, err
		}
		raw, change, mark = string(b), audit.ChangeDeprecate, d
		details["reasons"] = d.Reasons
		if d.Message != "" {
			details["message"] = d.Message
		}
		if a := d.AlternatePackage; a != nil {
			details["alternatePackage"] = map[string]any{"id": a.ID, "range": a.Range}
		}
	}
	n, err := qs.NuGetSetDeprecation(ctx, q.NuGetSetDeprecationParams{Deprecation: raw, VersionID: in.VersionID})
	if err != nil || n == 0 {
		return false, err
	}
	details["change"] = change
	entry, err := marks.EncodeVersion(ctx, qs, markEntry(in.RepoID, in.LowerID, in.LowerVersion, change), mark)
	if err != nil {
		return false, err
	}
	return true, s.record(ctx, tx, audit.EventPackageMetadataChanged, in.Audit, in.LowerID, in.LowerVersion, details, entry)
}

// SetRemoteDeprecations writes the deprecations a remote's registration document states of its cached versions (R-NUGET-036), in tx
// or, for a nil tx, in a transaction of its own (the job nuget-remote-describe). A deprecation that came, went or changed raises the package.
func (s *Store) SetRemoteDeprecations(ctx context.Context, tx meta.Tx, repoID int64, lowerID string, deps map[string]*rows.Deprecation) error {
	if len(deps) == 0 {
		return nil
	}
	if tx == nil {
		return s.o.DB.InTx(ctx, func(tx meta.Tx) error { return s.SetRemoteDeprecations(ctx, tx, repoID, lowerID, deps) })
	}
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	versions := make([]string, 0, len(deps))
	raws := make([]string, 0, len(deps))
	for v, d := range deps {
		raw := ""
		if d != nil {
			b, err := json.Marshal(d)
			if err != nil {
				return err
			}
			raw = string(b)
		}
		versions, raws = append(versions, v), append(raws, raw)
	}
	return packages.Describe(ctx, tx, s.o.Raised, repoID, lowerID, func() (bool, error) {
		n, err := qs.NuGetSetRemoteDeprecations(ctx, q.NuGetSetRemoteDeprecationsParams{
			Versions: versions, Deprecations: raws, RepositoryID: repoID, LowerID: lowerID,
		})
		return n > 0, err
	})
}

// RecordUpstreamVersions records the versions an upstream offers of an ID in a transaction of its own (R-REPO-079, R-NUGET-045): the
// held versions it leaves out are marked as no longer offered, those it names lose their mark.
func (s *Store) RecordUpstreamVersions(ctx context.Context, repoID int64, lowerID string, versions []string) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		_, _, err := packages.RecordUpstreamListing(ctx, tx, repoID, packages.UpstreamListing{
			Packages: []packages.UpstreamPackage{{Name: lowerID, Versions: versions}},
		})
		return err
	})
}

// ServeState reads what a GET of a file of a version decides on.
func (s *Store) ServeState(ctx context.Context, repoID int64, lowerID, lowerVersion string) (rows.ServeState, error) {
	var out rows.ServeState
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		r, err := qs.NuGetServeState(ctx, q.NuGetServeStateParams{RepositoryID: repoID, LowerID: lowerID, LowerVersion: lowerVersion})
		if err != nil {
			return err
		}
		out = rows.ServeState{Stored: r.Stored, Listed: r.Listed, Tombstoned: r.Tombstoned}
		return nil
	})
	return out, err
}

// InsertSymbolPackage records the symbol package of a version and enqueues its indexing job
// in the same transaction.
func (s *Store) InsertSymbolPackage(ctx context.Context, tx meta.Tx, in rows.SymbolPackageInput) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	if err := qs.NuGetInsertSymbolPackage(ctx, q.NuGetInsertSymbolPackageParams{VersionID: in.VersionID, ItemID: in.ItemID}); err != nil {
		return err
	}
	// The job exists exactly if the symbol package commits (Q-NUGET-11).
	if _, err := s.enqueueIndex(ctx, tx, in.ItemID, in.RepositoryID, 0); err != nil || in.First == nil {
		return err
	}
	own := in.First
	return s.recordPublished(ctx, tx, own.Audit, own.LowerID, own.LowerVersion, []rows.File{own.File}, own.Claim, own.Shadowing, nil)
}

// RestoreSymbolPackage takes back a symbol package a restore brought from the trash can (Q-NUGET-262): its row and those of its PDBs
// stayed with it, so only one that never got its indexing is queued again. It reports false when the package of its version is not stored.
func (s *Store) RestoreSymbolPackage(ctx context.Context, tx meta.Tx, itemID int64) (bool, error) {
	qs, err := queries(tx)
	if err != nil {
		return false, err
	}
	found, err := qs.NuGetRestoredSymbolPackage(ctx, itemID)
	if err != nil || len(found) == 0 {
		return false, err
	}
	if found[0].Waits {
		_, err = s.enqueueIndex(ctx, tx, itemID, found[0].RepositoryID, 0)
	}
	return true, err
}

// record writes a transactional event of a package. version is "" for an event of the ID.
func (s *Store) record(ctx context.Context, tx meta.Tx, typ string, a rows.Audit, pkg, version string, details any, journal []byte) error {
	var raw []byte
	var err error
	if p, ok := details.(audit.Published); ok {
		raw, err = p.Data()
	} else {
		raw, err = json.Marshal(details)
	}
	if err != nil {
		return err
	}
	path := pkg
	if version != "" {
		path = pkg + "/" + version
	}
	ev := audit.Event{
		Type: typ, Outcome: audit.Success,
		Actor:      audit.Actor{Kind: a.Actor.Kind, ID: a.Actor.ID, Name: a.Actor.Name, TokenID: a.Actor.TokenID, AuthMethod: a.Actor.AuthMethod},
		Subject:    audit.Subject{Kind: "package", Name: a.RepoKey + "/" + pkg},
		Repository: a.RepoKey, Path: path, Endpoint: a.Endpoint, Details: raw, Journal: journal,
	}
	if s.o.Source != nil {
		ev.Source = s.o.Source(ctx)
	}
	if ev.Actor.Kind == "" {
		ev.Actor = s.actorOf(ctx, a.Actor.ID)
	}
	return s.o.Recorder.RecordTx(ctx, tx, ev)
}

// actorOf completes the actor of an event the format could not describe: the actor of the
// request when it is the principal with that id, else a user with that id, else none.
func (s *Store) actorOf(ctx context.Context, id string) audit.Actor {
	if s.o.Actor != nil {
		if a := s.o.Actor(ctx); a.Kind != "" && (id == "" || a.ID == id) {
			return a
		}
	}
	if id == "" {
		return audit.Actor{Kind: "anonymous"}
	}
	return audit.Actor{Kind: "user", ID: id}
}

// publishedFiles are the files of package.published: the stored files of the publish with their hex SHA-256 and size.
func publishedFiles(files []rows.File) []audit.PublishedFile {
	out := make([]audit.PublishedFile, len(files))
	for i, f := range files {
		out[i] = audit.PublishedFile{Path: f.Path, SHA256: f.SHA256, Size: f.Size}
	}
	return out
}
