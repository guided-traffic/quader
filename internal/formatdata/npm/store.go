// Package npm is the data port of the npm format (Q-ARCH-193, D-1): the statements
// on the npm tables (internal/meta/postgres/queries/npm_local.sql), behind the
// Store interface that internal/formats/npm declares. The format runs no SQL; this
// package holds it, and the composition root binds one value per replica.
//
// It is a domain package: it imports neither the format nor the edge, so the values
// that cross the port are those of internal/formats/npm/rows, a leaf both import. It
// persists what the format decided (the dist-tags it computed with the SemVer
// order) and enforces what the database can: the unique name fold of
// R-NPM-007, the tombstone of R-NPM-008, and the audit event written in the
// transaction of the change (R-OPS-015).
package npm

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/reread"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
)

var errForeignTx = errors.New("npm: the transaction is not one of internal/meta/postgres")

// maxReadme is the size the readme column takes (R-NPM-006).
const maxReadme = 64 << 10

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Recorder records the events of the writes in their transactions and the
	// manifest mismatch asynchronously.
	Recorder audit.Recorder
	// Source gives the source of an audit event for the request in ctx; nil gives none.
	Source func(ctx context.Context) audit.Source
	// Actor gives the actor of the request in ctx. A hook that learns of a removal
	// from the item store (an unpublish, a raw delete) knows the principal's id and
	// nothing else; the actor of the request completes the event. nil keeps what the
	// format passed.
	Actor func(ctx context.Context) audit.Actor
	// Signatures queues the background fetch of a remote's signatures (signatures.md R-SIG-026); nil queues nothing.
	Signatures SignatureFetchQueue
	// Rechecks has a remote's signatures checked again once the registry's keys are stored (signatures.md R-SIG-006); nil does nothing.
	Rechecks KeyRechecker
	// Signing is Quader's registry signing of local versions (signatures.md R-SIG-050): the keys of a local repository and the work
	// a publish writes. nil: no keys, and a publish writes no work.
	Signing RegistrySigning
	// Blobs reads stored blobs: the stored document and the cached tarball the job npm-remote-describe reads, and the dist-tags a screen
	// reads from the stored document (R-NPM-050). nil: no cached version is described and a remote's version shows no dist-tags.
	Blobs BlobReader
	// Jobs queues the job npm-remote-describe and, where it also reads the job that runs under a key, the reindex (reindex.go); nil
	// queues none.
	Jobs Jobs
	// Unread is the reader of the replica: a cached tarball it has not read and another reader refused is read again (storage.md Q-STOR-8750).
	Unread reread.Reader
	// Raised is called in the transaction that raised a package's revision because a cached version was described ([packages.Describe]): the
	// composition root attaches the signal of the change. nil sends none.
	Raised packages.Raised
	// Log receives what the second read of a tarball found; nil discards it.
	Log *slog.Logger
}

// RegistrySigning is what the data port needs of Quader's signing of npm versions (signatures.md R-SIG-049, R-SIG-050); the
// composition root implements it over the signing identity's snapshot and the job signing's work.
type RegistrySigning interface {
	// Keys answers the keys document of a local repository: none while no identity is current.
	Keys(ctx context.Context) ([]rows.RegistryKey, error)
	// Served answers the identities whose signatures the documents carry, ascending: none while no identity is current.
	Served(ctx context.Context) ([]int64, error)
	// Published writes the work of signing the tarball of a published version in the publish's transaction.
	Published(ctx context.Context, tx meta.Tx, itemID int64) error
	// Restored writes, in the restore's transaction, the work of signing the restored tarballs that carry no served signature
	// (signatures.md Q-SIG-507).
	Restored(ctx context.Context, tx meta.Tx, itemIDs []int64) error
}

// SignRestored writes the work of Quader's registry signature of tarballs a restore brought back (signatures.md R-SIG-050,
// Q-SIG-507) through the signing the composition root wired; a replica without it writes none.
func (s *Store) SignRestored(ctx context.Context, tx meta.Tx, itemIDs []int64) error {
	if s.o.Signing == nil || len(itemIDs) == 0 {
		return nil
	}
	return s.o.Signing.Restored(ctx, tx, itemIDs)
}

// RegistryKeys implements the read of the keys of a local repository (R-SIG-050) through the signing the composition root wired; a
// replica without it answers none.
func (s *Store) RegistryKeys(ctx context.Context) ([]rows.RegistryKey, error) {
	if s.o.Signing == nil {
		return []rows.RegistryKey{}, nil
	}
	return s.o.Signing.Keys(ctx)
}

// ServedIdentities implements the read of the identities a document's validator names (R-SIG-050) through the signing the composition
// root wired; a replica without it answers none.
func (s *Store) ServedIdentities(ctx context.Context) ([]int64, error) {
	if s.o.Signing == nil {
		return []int64{}, nil
	}
	return s.o.Signing.Served(ctx)
}

// SignatureFetchQueue is the queue of the background fetch of a remote's signatures; *fetch.Queue of internal/signatures/fetch
// implements it.
type SignatureFetchQueue interface {
	Enqueue(ctx context.Context, tx meta.Tx, repoID int64, format, target string, subject [32]byte, refresh bool) error
	EnqueueAgain(ctx context.Context, tx meta.Tx, repoID int64, format, target string, subject [32]byte) error
}

// KeyRechecker makes due again, in tx, the signatures a remote attaches below folder ("" for all) that the keys its upstream announces may
// decide otherwise, and wakes their check; the signature store (internal/signatures/store) implements it.
type KeyRechecker interface {
	RecheckStoredKeys(ctx context.Context, tx meta.Tx, repoID int64, folder string) (int64, error)
}

// KeysStored implements the port through the signature store the composition root wired; a replica without it does nothing.
func (s *Store) KeysStored(ctx context.Context, tx meta.Tx, repoID int64) error {
	if s.o.Rechecks == nil {
		return nil
	}
	_, err := s.o.Rechecks.RecheckStoredKeys(ctx, tx, repoID, "")
	return err
}

// EnqueueSignatureFetch queues the background fetch of a remote's signatures (R-SIG-026) through the queue the composition root
// wired; a replica without it queues nothing.
func (s *Store) EnqueueSignatureFetch(ctx context.Context, tx meta.Tx, repoID int64, target string, subject [32]byte, refresh bool) error {
	if s.o.Signatures == nil {
		return nil
	}
	return s.o.Signatures.Enqueue(ctx, tx, repoID, "npm", target, subject, refresh)
}

// EnqueueSignatureFetchAgain queues the fetch of a version's signatures for a tarball stored anew, whatever the last fetch says (R-SIG-026).
func (s *Store) EnqueueSignatureFetchAgain(ctx context.Context, tx meta.Tx, repoID int64, target string, subject [32]byte) error {
	if s.o.Signatures == nil {
		return nil
	}
	return s.o.Signatures.EnqueueAgain(ctx, tx, repoID, "npm", target, subject)
}

// Store implements the data port of the npm format.
type Store struct{ o Options }

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "npm: no transaction runner")
	}
	if o.Recorder == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "npm: no audit recorder")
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

// VersionFacts implements the read of the immutability and retry rules.
func (s *Store) VersionFacts(ctx context.Context, repoID int64, name, version string) (rows.VersionFacts, error) {
	var out rows.VersionFacts
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out = rows.VersionFacts{}
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		live, err := qs.NPMVersionFacts(ctx, q.NPMVersionFactsParams{RepoID: repoID, Name: name, Version: version})
		if err != nil {
			return err
		}
		if len(live) > 0 {
			r := live[0]
			out = rows.VersionFacts{
				Live: true, Integrity: r.Integrity, PublishTag: r.PublishTag, PublishedBy: r.PublishedBy,
				PublishedAt: r.PublishedAt.Time, Age: r.Now.Time.Sub(r.PublishedAt.Time),
			}
		}
		out.Tombstoned, err = qs.NPMTombstoned(ctx, q.NPMTombstonedParams{RepoID: repoID, Name: name, Version: version})
		return err
	})
	return out, err
}

// Tags reads the dist-tags of a package under its row lock.
func (s *Store) Tags(ctx context.Context, tx meta.Tx, packageID int64) (map[string]string, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	rs, err := qs.NPMReadTags(ctx, packageID)
	if err != nil {
		return nil, err
	}
	tags := map[string]string{}
	if len(rs) > 0 {
		if err := json.Unmarshal([]byte(rs[0]), &tags); err != nil {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
		}
	}
	return tags, nil
}

// Publish stores the npm rows of a new version.
func (s *Store) Publish(ctx context.Context, tx meta.Tx, in rows.PublishInput) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	tombstoned, err := qs.NPMTombstoned(ctx, q.NPMTombstonedParams{RepoID: in.RepoID, Name: in.Name, Version: in.Version})
	if err != nil {
		return err
	}
	if tombstoned {
		return errs.E(errs.Conflict, errs.CodeNPMVersionUnpublished,
			in.Name+"@"+in.Version+" was unpublished and is never accepted again; publish a new version.")
	}
	if _, err := qs.NPMInsertPackage(ctx, q.NPMInsertPackageParams{PackageID: in.PackageID, RepoID: in.RepoID, NameFold: in.NameFold, At: stamp(in.At)}); err != nil {
		return err
	}
	// The row is ours, or it was never created because another package of the
	// repository holds the fold (R-NPM-002): the unique index serialised the two.
	own, err := qs.NPMReadTags(ctx, in.PackageID)
	if err != nil {
		return err
	}
	if len(own) == 0 {
		return errs.E(errs.Invalid, errs.CodeNPMInvalidName,
			"The name "+in.Name+" is too similar to a package that exists in this repository: names that differ only in case, \"-\", \"_\" and \".\" are not told apart.")
	}
	if err := qs.NPMInsertVersion(ctx, q.NPMInsertVersionParams{
		VersionID: in.VersionID, Manifest: string(in.Manifest), Integrity: in.Integrity, Shasum: in.Shasum,
		FileCount: clampInt32(in.FileCount), UnpackedSize: in.UnpackedSize,
		HasInstallScript: in.HasInstallScript, HasShrinkwrap: in.HasShrinkwrap,
		Readme: clean(in.Readme, maxReadme), ReadmeFilename: clean(in.ReadmeFilename, 255),
		PublishTag: in.Tag, PublishedAt: stamp(in.At),
	}); err != nil {
		return err
	}
	// Who depends on what (R-API-086): the names of the manifest, in the commit.
	if err := dependents.Put(ctx, qs, in.VersionID, Dependencies(in.Manifest)); err != nil {
		return err
	}
	// The runtime it declares, engines.node (R-VULN-038).
	if err := runtimes.Put(ctx, qs, in.VersionID, Runtimes(in.Manifest)); err != nil {
		return err
	}
	if err := setTags(ctx, qs, in.PackageID, in.Tags, in.At); err != nil {
		return err
	}
	// The version is the unit its tarball's event names, so that the audit log shows the publish as one row (R-OPS-056).
	details := map[string]any{
		"package": in.Name, "version": in.Version, "integrity": in.Integrity, "tag": in.Tag, "latest_guard": in.LatestKept,
		"unit": in.Name + "@" + in.Version,
	}
	audit.PublishGuards(details, in.Claim, in.Shadowing.Undetermined)
	reason := ""
	if in.CopiedFrom != "" {
		details["source"], reason = in.CopiedFrom, audit.ReasonCopied
	}
	if err := s.record(ctx, tx, audit.EventNPMPublish, in.Audit, in.Name, details, reason, nil); err != nil {
		return err
	}
	// Quader's registry signature of the version, by the job signing right after this commit (signatures.md R-SIG-049, R-SIG-050).
	if s.o.Signing != nil && in.ItemID != 0 {
		if err := s.o.Signing.Published(ctx, tx, in.ItemID); err != nil {
			return err
		}
	}
	if len(in.Shadowing.Shadowed) == 0 {
		return nil
	}
	// A first version of a name a remote member serves, published on the strength of
	// manage: the security event of R-REPO-048, in the commit transaction.
	exposure := make([]map[string]string, len(in.Shadowing.Shadowed))
	for i, p := range in.Shadowing.Shadowed {
		exposure[i] = map[string]string{"virtual": p.Virtual, "remote": p.Remote}
	}
	return s.record(ctx, tx, audit.EventRepositoryRemotePackageShadowed, in.Audit, in.Name,
		map[string]any{"package": in.Name, "exposure": exposure}, "", nil)
}

// CopySource reads the row of npm_versions of a version a copy takes.
func (s *Store) CopySource(ctx context.Context, tx meta.Tx, versionID int64) (rows.CopySource, bool, error) {
	qs, err := queries(tx)
	if err != nil {
		return rows.CopySource{}, false, err
	}
	got, err := qs.NPMCopySource(ctx, versionID)
	if err != nil || len(got) == 0 {
		return rows.CopySource{}, false, err
	}
	r := got[0]
	return rows.CopySource{
		Manifest: []byte(r.Manifest), Integrity: r.Integrity, Shasum: r.Shasum, FileCount: r.FileCount, UnpackedSize: r.UnpackedSize,
		HasInstallScript: r.HasInstallScript, HasShrinkwrap: r.HasShrinkwrap, Readme: r.Readme, ReadmeFilename: r.ReadmeFilename,
	}, true, nil
}

// RecordRetry records the acknowledged retry of a publish.
func (s *Store) RecordRetry(ctx context.Context, tx meta.Tx, in rows.RetryInput) error {
	details := map[string]any{"package": in.Name, "version": in.Version, "integrity": in.Integrity, "tag": in.Tag, "unit": in.Name + "@" + in.Version}
	return s.record(ctx, tx, audit.EventNPMPublish, in.Audit, in.Name, details, audit.ReasonRetryAcknowledged, nil)
}

// RecordMismatch records npm.publish.manifest_mismatch asynchronously.
func (s *Store) RecordMismatch(ctx context.Context, in rows.MismatchInput) error {
	ev, err := s.event(ctx, audit.EventNPMManifestMismatch, in.Audit, in.Name,
		map[string]any{"package": in.Name, "version": in.Version, "fields": in.Fields, "mode": in.Mode}, "", nil)
	if err != nil {
		return err
	}
	if in.Mode == "reject" {
		ev.Outcome, ev.Reason = audit.Failure, "manifest_mismatch"
	}
	s.o.Recorder.Record(ctx, ev)
	return nil
}

// SetTag stores the dist-tags a change of a tag produced.
func (s *Store) SetTag(ctx context.Context, tx meta.Tx, in rows.SetTagInput) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	if err := setTags(ctx, qs, in.PackageID, in.Tags, in.At); err != nil {
		return err
	}
	var journal []byte
	if !in.ByRestore {
		if journal, err = versionEntry(ctx, qs, packageEntry{RepositoryID: in.RepoID, Package: in.Name, Version: in.Version, Tag: in.Tag}); err != nil {
			return err
		}
	}
	return s.record(ctx, tx, audit.EventNPMDistTagSet, in.Audit, in.Name,
		map[string]any{"package": in.Name, "tag": in.Tag, "version": in.Version, "previous": in.Previous}, "", journal)
}

// versionEntry is the journal entry of an act on a live version: e with the integrity of the version's bytes (R-NPM-047).
func versionEntry(ctx context.Context, qs *q.Queries, e packageEntry) ([]byte, error) {
	facts, err := qs.NPMVersionFacts(ctx, q.NPMVersionFactsParams{RepoID: e.RepositoryID, Name: e.Package, Version: e.Version})
	if err != nil {
		return nil, err
	}
	if len(facts) == 0 {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The npm row of the version is missing.")
	}
	e.Integrity = facts[0].Integrity
	return json.Marshal(e)
}

// Deprecated reads the deprecation message of a version of a locked package.
func (s *Store) Deprecated(ctx context.Context, tx meta.Tx, versionID int64) (string, error) {
	qs, err := queries(tx)
	if err != nil {
		return "", err
	}
	rs, err := qs.NPMVersionDeprecated(ctx, versionID)
	if err != nil || len(rs) == 0 {
		return "", err
	}
	return rs[0], nil
}

// SetDeprecated stores a version's deprecation and records npm.deprecate with the message ("" when it was cleared).
func (s *Store) SetDeprecated(ctx context.Context, tx meta.Tx, in rows.DeprecateInput) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	n, err := qs.NPMSetDeprecated(ctx, q.NPMSetDeprecatedParams{VersionID: in.VersionID, Message: in.Message, At: stamp(in.At), PackageID: in.PackageID})
	if err != nil {
		return err
	}
	if n != 1 {
		return errs.E(errs.Internal, errs.CodeInternal, "The npm row of the version or of its package is missing.")
	}
	journal, err := versionEntry(ctx, qs, packageEntry{RepositoryID: in.RepoID, Package: in.Name, Version: in.Version, Message: &in.Message})
	if err != nil {
		return err
	}
	return s.record(ctx, tx, audit.EventNPMDeprecate, in.Audit, in.Name,
		map[string]any{"package": in.Name, "version": in.Version, "message": in.Message}, "", journal)
}

// DeleteTag stores the dist-tags a removal of a tag produced.
func (s *Store) DeleteTag(ctx context.Context, tx meta.Tx, in rows.DeleteTagInput) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	if err := setTags(ctx, qs, in.PackageID, in.Tags, in.At); err != nil {
		return err
	}
	journal, err := json.Marshal(packageEntry{RepositoryID: in.RepoID, Package: in.Name, Tag: in.Tag})
	if err != nil {
		return err
	}
	return s.record(ctx, tx, audit.EventNPMDistTagDelete, in.Audit, in.Name,
		map[string]any{"package": in.Name, "tag": in.Tag, "previous": in.Previous}, "", journal)
}

// Tombstone writes the tombstone of a live version and stores the tags without it.
func (s *Store) Tombstone(ctx context.Context, tx meta.Tx, in rows.TombstoneInput) (string, error) {
	qs, err := queries(tx)
	if err != nil {
		return "", err
	}
	integrity, err := qs.NPMInsertTombstone(ctx, q.NPMInsertTombstoneParams{
		RepoID: in.RepoID, Name: in.Name, Source: in.Source, At: stamp(in.At), By: in.By, VersionID: in.VersionID,
	})
	if err != nil {
		return "", err
	}
	if err := setTags(ctx, qs, in.PackageID, in.Tags, in.At); err != nil {
		return "", err
	}
	journal, err := json.Marshal(packageEntry{
		RepositoryID: in.RepoID, Package: in.Name, Version: in.Version, Integrity: integrity, Source: in.Source, ActorID: in.By,
	})
	if err != nil {
		return "", err
	}
	return integrity, s.record(ctx, tx, audit.EventNPMUnpublish, in.Audit, in.Name,
		// The package is the unit of a delete (R-OPS-056): an unpublish of several versions is one row of the audit log.
		map[string]any{"package": in.Name, "version": in.Version, "integrity": integrity, "unit": in.Name}, "", journal)
}

// setTags stores the complete dist-tags map and the search columns of the version latest names (R-NPM-037, ADR-488): every write of
// a package's dist-tags passes here, in its transaction, so a package is found by its latest version as soon as the write commits.
func setTags(ctx context.Context, qs *q.Queries, packageID int64, tags map[string]string, at time.Time) error {
	if tags == nil {
		tags = map[string]string{}
	}
	raw, err := json.Marshal(tags)
	if err != nil {
		return err
	}
	n, err := qs.NPMSetTags(ctx, q.NPMSetTagsParams{PackageID: packageID, DistTags: string(raw), At: stamp(at)})
	if err != nil {
		return err
	}
	if n != 1 {
		return errs.E(errs.Internal, errs.CodeInternal, "The npm row of the package is missing.")
	}
	return setSearch(ctx, qs, packageID, tags["latest"])
}

// record writes a transactional event.
func (s *Store) record(ctx context.Context, tx meta.Tx, typ string, a rows.Audit, pkg string, details map[string]any, reason string, journal []byte) error {
	ev, err := s.event(ctx, typ, a, pkg, details, reason, journal)
	if err != nil {
		return err
	}
	return s.o.Recorder.RecordTx(ctx, tx, ev)
}

func (s *Store) event(ctx context.Context, typ string, a rows.Audit, pkg string, details map[string]any, reason string, journal []byte) (audit.Event, error) {
	raw, err := json.Marshal(details)
	if err != nil {
		return audit.Event{}, err
	}
	ev := audit.Event{
		Type: typ, Outcome: audit.Success, Reason: reason,
		Actor:      audit.Actor{Kind: a.Actor.Kind, ID: a.Actor.ID, Name: a.Actor.Name, TokenID: a.Actor.TokenID, AuthMethod: a.Actor.AuthMethod},
		Subject:    audit.Subject{Kind: "package", Name: a.RepoKey + "/" + pkg},
		Repository: a.RepoKey, Path: pkg, Endpoint: a.Endpoint, Details: raw, Journal: journal,
	}
	if s.o.Source != nil {
		ev.Source = s.o.Source(ctx)
	}
	if ev.Actor.Kind == "" {
		ev.Actor = s.actorOf(ctx, a.Actor.ID)
	}
	return ev, nil
}

// actorOf completes the actor of an event the format could not describe: the actor of
// the request when it is the principal with that id, else a user with that id, else
// none.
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

// clean makes text fit a text column: valid UTF-8, no NUL, at most max bytes cut at
// a character boundary. The README of a tarball is publisher-controlled.
func clean(s string, max int) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "�")
	if len(s) <= max {
		return s
	}
	end := max
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}

// clampInt32 narrows a count to the column's integer.
func clampInt32(n int64) int32 {
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(n) //nolint:gosec // G115: n is at most MaxInt32 here; a count is not negative
}

// Repositories implements the read of a version's repository member (signatures.md R-SIG-084).
func (s *Store) Repositories(ctx context.Context, tx meta.Tx, repoID int64, versions []rows.NameVersion) ([]rows.VersionRepository, error) {
	if len(versions) == 0 {
		return nil, nil
	}
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	names, numbers := make([]string, len(versions)), make([]string, len(versions))
	for i, v := range versions {
		names[i], numbers[i] = v.Name, v.Version
	}
	rs, err := qs.NPMVersionRepositories(ctx, q.NPMVersionRepositoriesParams{RepoID: repoID, Names: names, Versions: numbers})
	if err != nil {
		return nil, err
	}
	out := make([]rows.VersionRepository, 0, len(rs))
	for _, r := range rs {
		vr := rows.VersionRepository{NameVersion: rows.NameVersion{Name: r.Name, Version: r.Version}}
		if r.Repository != "" {
			vr.Repository = []byte(r.Repository)
		}
		out = append(out, vr)
	}
	return out, nil
}
