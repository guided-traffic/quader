// Package nugettest is the in-memory twin of the NuGet data port (Q-ARCH-193), for the
// conformance kit and the unit tests of the format. It implements the interface
// internal/formats/nuget declares (nuget.Store) over maps with the state the database rows
// hold, and enforces the rules the database enforces for the format: a tombstone refuses
// its number and is read again by the same key, a version is listed or not, a removal
// reads the SHA-512 of the removed package from the blob it names, and a write made in a
// transaction that is rolled back leaves no trace.
//
// It imports the rows leaf only, so the format's own tests and the tests of the packages
// that render documents can import it.
package nugettest

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	nugetid "github.com/guided-traffic/quader/internal/formats/nuget/id"
	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// vkey names a version number of a repository.
type vkey struct {
	repo        int64
	id, version string
}

// verRec is the NuGet row of a version.
type verRec struct {
	in     rows.VersionInput
	listed bool
	// facts are what VersionFacts reports.
	publishedBy string
}

type tombRec struct {
	t  rows.Tombstone
	at time.Time
	by string
}

// Store is the in-memory data port.
type Store struct {
	mu sync.Mutex
	// symbolFiles are the PDBs of AddSymbolFile.
	symbolFiles map[symbolKey][]rows.SymbolFile
	versions    map[vkey]*verRec
	byID        map[int64]*verRec
	tombs       map[vkey]tombRec
	blobs       map[string][]byte // hex SHA-256 -> SHA-512
	symbols     map[int64]int64   // the version of each symbol package, by its item
	revs        map[string]int64
	view        viewState
	// packages are the bytes of the packages a test put, by hex SHA-256, and packageReads the reads of one (embedded.go).
	packages     map[string][]byte
	packageReads int

	// Limits are the package reader's for the packages a test put; zero takes its defaults.
	Limits nupkg.Limits

	// Revisions answers packages.rev_seq and packages.display_name of a package for the
	// documents the twin returns, which the database reads in the same statement. A test
	// that runs the twin beside the kit's Host binds it to the Host's RevSeq; unbound, the
	// twin counts its own writes and the display name is the declared ID of the first
	// version.
	Revisions func(repo int64, lowerID string) (rev int64, display string)

	// Holds reports whether a version row exists, bound to the Host's HoldsVersion: nuget_version goes with its package_versions row (ON
	// DELETE CASCADE), so the number of a version that left a remote's cache is free. Unbound, every row stays.
	Holds func(versionID int64) bool

	// Now is the clock of the twin; nil is the wall clock.
	Now func() time.Time

	// Verified answers VerifiedIDs: the IDs of a repository that lie under a reservation for their owners (R-AUTHZ-018
	// rule 1), which the database store derives from the ownership rows and the claims.
	Verified map[int64]map[string]bool

	// Downloads answers the download count of a version by its id to the reads of the v2 feed (v2.go), which the database store
	// reads from item_download_stats of the version's .nupkg (R-STOR-015).
	Downloads map[int64]int64

	// Published, Tombstones, Promoted and Listings log what was written, in order. A write
	// of a transaction that was rolled back is not in them.
	Published  []rows.VersionInput
	Tombstones []rows.TombstoneInput
	Promoted   []rows.ReservedInput
	Listings   []rows.ListingInput
	// Deprecations log the changes of a local version's deprecation (R-NUGET-036).
	Deprecations []rows.DeprecationInput
	// UpstreamVersions log the versions an upstream offers of an ID that a remote recorded (RecordUpstreamVersions); the twin marks
	// nothing, the database store marks the held versions the list leaves out.
	UpstreamVersions []UpstreamVersions
	// SymbolJobs logs the symbol packages recorded, each of which enqueues its indexing job
	// in the database store (Q-NUGET-11).
	SymbolJobs []rows.SymbolPackageInput
	// NuspecJobs logs the target versions whose copy queued the job nuget-nuspec-extract (Q-NUGET-193).
	NuspecJobs []int64
	// Journal holds the journal entry of each published or deleted event, in order, as the
	// database store would pass it to the audit recorder.
	Journal []string
	// Cached logs the versions a remote repository recorded when it cached their packages
	// (origin cache), which write no event and so are not in Published.
	Cached []rows.VersionInput
	// Describes logs the jobs nuget-remote-describe the fills queued, one per repository and ID while it waits: the job
	// coalesces as the database store's does (R-NUGET-036). TakeDescribes empties it.
	Describes []DescribeJob
	// FindsReadme is a defect for the test of kit check 15: ViewFind matches a version's README text (SetReadme) as if it were its
	// description, as a statement that read the wiki would.
	FindsReadme bool
}

// DescribeJob is one job nuget-remote-describe the twin was asked to queue.
type DescribeJob struct {
	RepoID  int64
	LowerID string
}

// New creates an empty store.
func New() *Store {
	return &Store{
		versions: map[vkey]*verRec{}, byID: map[int64]*verRec{}, tombs: map[vkey]tombRec{},
		blobs: map[string][]byte{}, symbols: map[int64]int64{}, revs: map[string]int64{},
	}
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// undo registers fn to run when the transaction ends without a commit.
func undo(tx formats.Tx, fn func()) {
	if tx != nil {
		tx.OnRollback(fn)
	}
}

// Seed stores a version without a transaction, for a test that needs state to start from.
// A tombstone of the number is not consulted.
func (s *Store) Seed(in rows.VersionInput) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.insert(in)
}

// SeedTombstone writes a tombstone without a transaction.
func (s *Store) SeedTombstone(repo int64, lowerID, lowerVersion string, sha512 []byte, kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tombs[vkey{repo, lowerID, lowerVersion}] = tombRec{t: rows.Tombstone{SHA512: sha512, Kind: kind}, at: s.now()}
}

func (s *Store) insert(in rows.VersionInput) *verRec {
	rec := &verRec{in: in, listed: true, publishedBy: in.Audit.Actor.ID}
	s.versions[vkey{in.RepoID, in.LowerID, in.LowerVersion}] = rec
	s.byID[in.VersionID] = rec
	s.record(in)
	for _, f := range in.Files {
		if f.SHA256 != "" && len(in.SHA512) > 0 {
			s.blobs[f.SHA256] = in.SHA512
		}
	}
	s.revs[fmt.Sprintf("%d/%s", in.RepoID, in.LowerID)]++
	return rec
}

// VersionFacts reads the facts of a stored version.
func (s *Store) VersionFacts(_ context.Context, repo int64, lowerID, lowerVersion string) (rows.VersionFacts, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.versions[vkey{repo, lowerID, lowerVersion}]
	if !ok {
		return rows.VersionFacts{}, false, nil
	}
	return rows.VersionFacts{
		Listed: rec.listed, SHA512: rec.in.SHA512, PublishedBy: rec.publishedBy, PublishedAt: rec.in.PublishedAt, Now: s.now(),
	}, true, nil
}

// Tombstone reads the tombstone of a number.
func (s *Store) Tombstone(_ context.Context, _ formats.Tx, repo int64, lowerID, lowerVersion string) (rows.Tombstone, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tombs[vkey{repo, lowerID, lowerVersion}]
	return t.t, ok, nil
}

// InsertVersion stores the row of a version.
func (s *Store) InsertVersion(_ context.Context, tx formats.Tx, in rows.VersionInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := vkey{in.RepoID, in.LowerID, in.LowerVersion}
	if old, dup := s.versions[k]; dup && s.Holds != nil && !s.Holds(old.in.VersionID) {
		delete(s.versions, k)
		delete(s.byID, old.in.VersionID)
		s.drop(old.in.VersionID)
	} else if dup {
		return errs.E(errs.Conflict, errs.CodeNuGetVersionExists, "The version is stored already.")
	}
	if len(in.PackageTypes) == 0 {
		in.PackageTypes = []string{"dependency"}
	}
	s.insert(in)
	rev := fmt.Sprintf("%d/%s", in.RepoID, in.LowerID)
	published, cached := len(s.Published), len(s.Cached)
	if in.Origin != rows.OriginCache {
		s.Published = append(s.Published, in)
		s.Journal = append(s.Journal, journal(in.RepoID, in.LowerID, in.LowerVersion, in.SHA512))
	} else {
		s.Cached = append(s.Cached, in)
	}
	undo(tx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.versions, k)
		delete(s.byID, in.VersionID)
		s.drop(in.VersionID)
		s.revs[rev]--
		if in.Origin != rows.OriginCache {
			s.Published, s.Journal = s.Published[:published], s.Journal[:published]
		} else {
			s.Cached = s.Cached[:cached]
		}
	})
	return nil
}

func journal(repo int64, id, version string, sha512 []byte) string {
	b, _ := json.Marshal(map[string]any{"repository": repo, "id": id, "version": version, "sha512": hex.EncodeToString(sha512)})
	return string(b)
}

// InsertTombstone writes the tombstone of a removed version. The SHA-512 comes from the
// blob the SHA-256 names, as the database store reads it.
func (s *Store) InsertTombstone(_ context.Context, tx formats.Tx, in rows.TombstoneInput) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sum, ok := s.blobs[hex.EncodeToString(in.SHA256)]
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The blob of a removed NuGet package is not readable for its tombstone.")
	}
	k := vkey{in.RepoID, in.LowerID, in.LowerVersion}
	prev, had := s.tombs[k]
	if had {
		sum = prev.t.SHA512
	} else {
		s.tombs[k] = tombRec{t: rows.Tombstone{SHA512: sum, Kind: rows.TombstoneRemoved}, at: in.At, by: in.By}
	}
	// The removal of the core version row cascades to the NuGet row in the database; the
	// hook removes the version right after it writes the tombstone, so the twin drops the
	// row with it.
	gone := s.versions[k]
	delete(s.versions, k)
	if gone != nil {
		delete(s.byID, gone.in.VersionID)
		s.drop(gone.in.VersionID)
	}
	n, journaled := len(s.Tombstones), len(s.Journal)
	s.Tombstones = append(s.Tombstones, in)
	if !in.Replay {
		s.Journal = append(s.Journal, journal(in.RepoID, in.LowerID, in.LowerVersion, sum))
	}
	undo(tx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if had {
			s.tombs[k] = prev
		} else {
			delete(s.tombs, k)
		}
		s.Tombstones, s.Journal = s.Tombstones[:n], s.Journal[:journaled]
		if gone != nil {
			s.versions[k], s.byID[gone.in.VersionID] = gone, gone
		}
	})
	return slices.Clone(sum), nil
}

// PromoteReserved turns a reserved tombstone into a removal.
func (s *Store) PromoteReserved(_ context.Context, tx formats.Tx, in rows.ReservedInput) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := vkey{in.RepoID, in.LowerID, in.LowerVersion}
	prev, ok := s.tombs[k]
	if !ok || prev.t.Kind != rows.TombstoneReserved {
		return nil, false, nil
	}
	s.tombs[k] = tombRec{t: rows.Tombstone{SHA512: prev.t.SHA512, Kind: rows.TombstoneRemoved}, at: s.now(), by: in.By}
	s.Promoted = append(s.Promoted, in)
	s.Journal = append(s.Journal, journal(in.RepoID, in.LowerID, in.LowerVersion, prev.t.SHA512))
	undo(tx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.tombs[k] = prev
		s.Promoted, s.Journal = s.Promoted[:len(s.Promoted)-1], s.Journal[:len(s.Journal)-1]
	})
	return slices.Clone(prev.t.SHA512), true, nil
}

// DeleteTombstone removes the tombstone of a version stored again with the bytes the
// tombstone holds.
func (s *Store) DeleteTombstone(_ context.Context, tx formats.Tx, versionID int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.byID[versionID]
	if !ok {
		return false, nil
	}
	k := vkey{rec.in.RepoID, rec.in.LowerID, rec.in.LowerVersion}
	t, ok := s.tombs[k]
	if !ok || !bytes.Equal(t.t.SHA512, rec.in.SHA512) {
		return false, nil
	}
	delete(s.tombs, k)
	undo(tx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.tombs[k] = t
	})
	return true, nil
}

// FindVersion reads the live version of a number.
func (s *Store) FindVersion(_ context.Context, _ formats.Tx, repo int64, lowerID, lowerVersion string) (rows.VersionRef, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.versions[vkey{repo, lowerID, lowerVersion}]
	if !ok {
		return rows.VersionRef{}, false, nil
	}
	return rows.VersionRef{VersionID: rec.in.VersionID, Listed: rec.listed}, true, nil
}

// SetListed unlists or relists a version.
func (s *Store) SetListed(_ context.Context, tx formats.Tx, in rows.ListingInput) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.byID[in.VersionID]
	if !ok || rec.listed == in.Listed {
		return false, nil
	}
	rec.listed = in.Listed
	s.setListed(in.VersionID, in.Listed)
	s.Listings = append(s.Listings, in)
	undo(tx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		rec.listed = !in.Listed
		s.setListed(in.VersionID, !in.Listed)
		s.Listings = s.Listings[:len(s.Listings)-1]
	})
	return true, nil
}

// SetDeprecation sets or clears the member deprecation of a version's metadata (R-NUGET-036).
func (s *Store) SetDeprecation(_ context.Context, tx formats.Tx, in rows.DeprecationInput) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.byID[in.VersionID]
	if !ok {
		return false, nil
	}
	before := rec.in.Metadata
	after, changed := withDeprecation(before, in.Deprecation)
	if !changed {
		return false, nil
	}
	s.setMetadata(rec, after)
	s.Deprecations = append(s.Deprecations, in)
	undo(tx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.setMetadata(rec, before)
		s.Deprecations = s.Deprecations[:len(s.Deprecations)-1]
	})
	return true, nil
}

// UpstreamVersions is one RecordUpstreamVersions.
type UpstreamVersions struct {
	RepoID   int64
	LowerID  string
	Versions []string
}

// RecordUpstreamVersions logs the versions an upstream offers of an ID.
func (s *Store) RecordUpstreamVersions(_ context.Context, repoID int64, lowerID string, versions []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.UpstreamVersions = append(s.UpstreamVersions, UpstreamVersions{RepoID: repoID, LowerID: lowerID, Versions: slices.Clone(versions)})
	return nil
}

// SetRemoteDeprecations writes the deprecations of the cached versions a registration document names.
func (s *Store) SetRemoteDeprecations(_ context.Context, _ formats.Tx, repoID int64, lowerID string, deps map[string]*rows.Deprecation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for v, d := range deps {
		if rec, ok := s.versions[vkey{repoID, lowerID, v}]; ok {
			if after, changed := withDeprecation(rec.in.Metadata, d); changed {
				s.setMetadata(rec, after)
			}
		}
	}
	return nil
}

// QueueDescribe records the job of an ID, unless one waits for it already.
func (s *Store) QueueDescribe(_ context.Context, tx formats.Tx, repoID int64, lowerID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := DescribeJob{RepoID: repoID, LowerID: lowerID}
	if slices.Contains(s.Describes, j) {
		return nil
	}
	s.Describes = append(s.Describes, j)
	undo(tx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.Describes = s.Describes[:len(s.Describes)-1]
	})
	return nil
}

// TakeDescribes returns the waiting jobs and empties the list, as a worker that claims them.
func (s *Store) TakeDescribes() []DescribeJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.Describes
	s.Describes = nil
	return out
}

// SetMetadata replaces the stored metadata of a version, as a remote's fill would have written another package's.
func (s *Store) SetMetadata(repo int64, lowerID, lowerVersion string, md []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setMetadata(s.versions[vkey{repo, lowerID, lowerVersion}], md)
}

// setMetadata replaces the stored metadata of a version, in the version and in the view; the caller holds the lock.
func (s *Store) setMetadata(rec *verRec, md []byte) {
	rec.in.Metadata = md
	s.view.mu.Lock()
	defer s.view.mu.Unlock()
	for i := range s.view.rows {
		if s.view.rows[i].in.VersionID == rec.in.VersionID {
			s.view.rows[i].in.Metadata = md
		}
	}
}

// withDeprecation is the metadata with its member deprecation set to d, or removed for nil, and whether it changed.
func withDeprecation(md []byte, d *rows.Deprecation) ([]byte, bool) {
	m := map[string]json.RawMessage{}
	_ = json.Unmarshal(md, &m)
	var want json.RawMessage
	if d != nil {
		want, _ = json.Marshal(d)
	}
	if bytes.Equal(m["deprecation"], want) {
		return md, false
	}
	if want == nil {
		delete(m, "deprecation")
	} else {
		m["deprecation"] = want
	}
	out, _ := json.Marshal(m)
	return out, true
}

// ServeState reads what a GET of a file of a version decides on.
func (s *Store) ServeState(_ context.Context, repo int64, lowerID, lowerVersion string) (rows.ServeState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := vkey{repo, lowerID, lowerVersion}
	rec, stored := s.versions[k]
	_, tomb := s.tombs[k]
	return rows.ServeState{Stored: stored, Listed: stored && rec.listed, Tombstoned: tomb}, nil
}

// InsertSymbolPackage records the symbol package of a version; an older one of it is in the trash can (Q-NUGET-262).
func (s *Store) InsertSymbolPackage(_ context.Context, tx formats.Tx, in rows.SymbolPackageInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.symbols[in.ItemID] = in.VersionID
	s.SymbolJobs = append(s.SymbolJobs, in)
	undo(tx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.symbols, in.ItemID)
		s.SymbolJobs = s.SymbolJobs[:len(s.SymbolJobs)-1]
	})
	return nil
}

// RestoreSymbolPackage reports whether the version of a restored symbol package is stored.
func (s *Store) RestoreSymbolPackage(_ context.Context, _ formats.Tx, itemID int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, stored := s.byID[s.symbols[itemID]]
	return stored, nil
}

// CopySource reads what a copy decides on of a source's version.
func (s *Store) CopySource(_ context.Context, _ formats.Tx, versionID int64) (rows.CopySource, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.byID[versionID]
	if !ok {
		return rows.CopySource{}, false, nil
	}
	var md rows.Metadata
	if err := json.Unmarshal(rec.in.Metadata, &md); err != nil {
		return rows.CopySource{}, false, err
	}
	return rows.CopySource{
		DeclaredID: rec.in.DeclaredID, OriginalVersion: rec.in.OriginalVersion, DependencyGroups: md.DependencyGroups, SHA512: rec.in.SHA512,
	}, true, nil
}

// CopyVersion stores a copied version: the source's row with the target's ids, its listing, origin copy, and its symbol rows.
func (s *Store) CopyVersion(ctx context.Context, tx formats.Tx, in rows.CopyInput) (bool, error) {
	s.mu.Lock()
	src, ok := s.byID[in.SourceVersionID]
	if !ok {
		s.mu.Unlock()
		return false, nil
	}
	vi := src.in
	vi.RepoID, vi.VersionID, vi.PublishedAt, vi.Origin = in.RepoID, in.VersionID, in.PublishedAt, rows.OriginCopy
	vi.SHA512, vi.Files, vi.Audit, vi.Claim, vi.Shadowing = in.SHA512, in.Files, in.Audit, in.Claim, rows.Shadowing{}
	k := vkey{vi.RepoID, vi.LowerID, vi.LowerVersion}
	if _, dup := s.versions[k]; dup {
		s.mu.Unlock()
		return false, errs.E(errs.Conflict, errs.CodeNuGetVersionExists, "The version is stored already.")
	}
	s.insert(vi).listed = src.listed
	s.setListed(vi.VersionID, src.listed)
	rev := fmt.Sprintf("%d/%s", vi.RepoID, vi.LowerID)
	published := len(s.Published)
	s.Published = append(s.Published, vi)
	s.Journal = append(s.Journal, journal(vi.RepoID, vi.LowerID, vi.LowerVersion, vi.SHA512))
	nuspecs := len(s.NuspecJobs)
	if in.ExtractNuspec {
		s.NuspecJobs = append(s.NuspecJobs, in.VersionID)
	}
	undo(tx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.versions, k)
		delete(s.byID, vi.VersionID)
		s.drop(vi.VersionID)
		s.revs[rev]--
		s.Published, s.Journal = s.Published[:published], s.Journal[:published]
		s.NuspecJobs = s.NuspecJobs[:nuspecs]
	})
	s.mu.Unlock()
	return true, s.CopySymbols(ctx, tx, in)
}

// CopySymbols copies the source version's symbol package, when the copy linked it anew, and the files of its keys into the target.
func (s *Store) CopySymbols(_ context.Context, tx formats.Tx, in rows.CopyInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	src, ok := s.byID[in.SourceVersionID]
	if !ok {
		return nil
	}
	var target int64
	for from, to := range in.Items {
		if s.symbols[from] == in.SourceVersionID {
			target = to
		}
	}
	if target == 0 {
		return nil
	}
	s.symbols[target] = in.VersionID
	var added []symbolKey
	for k, files := range s.symbolFiles {
		if k.repo != src.in.RepoID {
			continue
		}
		for _, f := range files {
			if f.LowerID == src.in.LowerID && f.LowerVersion == src.in.LowerVersion {
				tk := symbolKey{in.RepoID, k.key}
				f.LowerID, f.LowerVersion = in.LowerID, in.LowerVersion
				s.symbolFiles[tk] = append(s.symbolFiles[tk], f)
				added = append(added, tk)
			}
		}
	}
	undo(tx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.symbols, target)
		for _, tk := range added {
			s.symbolFiles[tk] = s.symbolFiles[tk][:len(s.symbolFiles[tk])-1]
		}
	})
	return nil
}

// AddSymbolFile records a PDB the indexing job would have extracted (R-NUGET-021): the file of a lower-cased key in a
// repository. Files of one key are answered in the order they were added, as the database store answers them in the order of the
// pushes.
func (s *Store) AddSymbolFile(repoID int64, key string, f rows.SymbolFile) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.symbolFiles == nil {
		s.symbolFiles = map[symbolKey][]rows.SymbolFile{}
	}
	k := symbolKey{repoID, key}
	s.symbolFiles[k] = append(s.symbolFiles[k], f)
}

// SymbolFiles implements the symbol server's read (nuget.SymbolReader).
func (s *Store) SymbolFiles(_ context.Context, repoID int64, key string, checksums [][]byte) ([]rows.SymbolFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(s.symbolFiles[symbolKey{repoID, key}]), func(f rows.SymbolFile) bool {
		return checksums != nil && f.Kind == "portable" &&
			!slices.ContainsFunc(checksums, func(sum []byte) bool { return bytes.Equal(sum, f.Checksum) })
	}), nil
}

// symbolKey is a key in a repository.
type symbolKey struct {
	repo int64
	key  string
}

// entry is the list form of a stored version.
func entry(r *verRec) rows.VersionEntry {
	return rows.VersionEntry{
		VersionID: r.in.VersionID, LowerVersion: r.in.LowerVersion, FullVersion: fullVersion(r.in), DeclaredID: r.in.DeclaredID,
		Listed: r.listed, IsPrerelease: r.in.IsPrerelease, IsSemver2: r.in.IsSemver2, PublishedAt: r.in.PublishedAt,
	}
}

// fullVersion is the full normalized form the format handed over; a test that seeds a row
// without it gets the URL form.
func fullVersion(in rows.VersionInput) string {
	if in.FullVersion != "" {
		return in.FullVersion
	}
	return in.LowerVersion
}

// stored returns the versions of an ID ascending by sort key.
func (s *Store) stored(repo int64, lowerID string) []*verRec {
	var out []*verRec
	for k, r := range s.versions {
		if k.repo == repo && k.id == lowerID {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return bytes.Compare(out[i].in.SortKey, out[j].in.SortKey) < 0 })
	return out
}

// Versions lists every stored version of an ID, ascending by sort key.
func (s *Store) Versions(_ context.Context, repo int64, lowerID string) ([]rows.VersionEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []rows.VersionEntry
	for _, r := range s.stored(repo, lowerID) {
		out = append(out, entry(r))
	}
	return out, nil
}

// FlatIndex lists every stored version of an ID with the package's revision, which the
// Revisions hook supplies as the database reads it in the same statement.
func (s *Store) FlatIndex(_ context.Context, repo int64, lowerID string) (rows.FlatIndex, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	recs := s.stored(repo, lowerID)
	if len(recs) == 0 {
		return rows.FlatIndex{}, nil
	}
	out := rows.FlatIndex{Rev: s.revs[fmt.Sprintf("%d/%s", repo, lowerID)]}
	if s.Revisions != nil {
		out.Rev, _ = s.Revisions(repo, lowerID)
	}
	for _, r := range recs {
		out.Versions = append(out.Versions, entry(r))
	}
	return out, nil
}

// Registration reads what the registration documents of an ID render from.
func (s *Store) Registration(_ context.Context, repo int64, lowerID string) (rows.RegistrationPackage, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	recs := s.stored(repo, lowerID)
	if len(recs) == 0 {
		return rows.RegistrationPackage{}, false, nil
	}
	out := rows.RegistrationPackage{Rev: s.revs[fmt.Sprintf("%d/%s", repo, lowerID)], DisplayName: recs[0].in.DeclaredID}
	if s.Revisions != nil {
		out.Rev, out.DisplayName = s.Revisions(repo, lowerID)
	}
	for _, r := range recs {
		out.Versions = append(out.Versions, rows.RegistrationVersion{VersionEntry: entry(r), PackageTypes: slices.Clone(r.in.PackageTypes), Metadata: r.in.Metadata})
	}
	return out, true, nil
}

// Search matches the terms against the text parts of the packages' visible versions with
// a case-insensitive substring match: the twin has no text search configuration, so it
// answers what a test of the format needs (which packages, in which order) and not the
// ranking of PostgreSQL. It honours the page (Offset, Limit), KeysOnly, PerVersion and Only
// as the database does.
func (s *Store) Search(_ context.Context, q rows.SearchQuery) ([]rows.SearchHit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(q.Only) > 0 {
		return s.only(q), nil
	}
	hits := s.matching(q)
	if q.Offset > 0 {
		hits = hits[min(q.Offset, len(hits)):]
	}
	if q.Limit > 0 && len(hits) > q.Limit {
		hits = hits[:q.Limit]
	}
	return hits, nil
}

// SearchCount counts the packages the terms and the filters match.
// VerifiedIDs implements the read of the verified flags from Verified.
func (s *Store) VerifiedIDs(_ context.Context, repoID int64, lowerIDs []string) (map[string]bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]bool{}
	for _, id := range lowerIDs {
		if s.Verified[repoID][id] {
			out[id] = true
		}
	}
	return out, nil
}

func (s *Store) SearchCount(_ context.Context, q rows.SearchQuery) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.matching(q)), nil
}

// matching lists every matching package in ID order, unpaged. The caller holds the lock.
func (s *Store) matching(q rows.SearchQuery) []rows.SearchHit {
	byID := map[string][]*verRec{}
	for k, r := range s.versions {
		if k.repo == q.RepoID {
			byID[k.id] = append(byID[k.id], r)
		}
	}
	var ids []string
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var hits []rows.SearchHit
	for _, id := range ids {
		recs := byID[id]
		sort.Slice(recs, func(i, j int) bool { return bytes.Compare(recs[i].in.SortKey, recs[j].in.SortKey) < 0 })
		var visible []*verRec
		for _, r := range recs {
			if r.listed && (q.Prerelease || !r.in.IsPrerelease) && (q.SemVer2 || !r.in.IsSemver2) {
				visible = append(visible, r)
			}
		}
		if len(visible) == 0 {
			continue
		}
		if q.PerVersion {
			if h, ok := perVersionHit(id, visible, q.Terms); ok {
				hits = append(hits, h)
			}
			continue
		}
		latest := visible[len(visible)-1]
		if q.PackageType != "" && !slices.Contains(latest.in.PackageTypes, q.PackageType) {
			continue
		}
		text, ok := namesVisible(visible, q.Terms)
		if !ok || !matches(latest.in, id, text) {
			continue
		}
		hits = append(hits, hit(id, visible, q.KeysOnly))
	}
	return hits
}

// only builds the hits of the listed versions a scan found, each package with those versions alone.
func (s *Store) only(q rows.SearchQuery) []rows.SearchHit {
	byID := map[string][]*verRec{}
	var ids []string
	for _, ref := range q.Only {
		r, ok := s.versions[vkey{q.RepoID, ref.LowerID, ref.LowerVersion}]
		if !ok || !r.listed {
			continue
		}
		if _, seen := byID[ref.LowerID]; !seen {
			ids = append(ids, ref.LowerID)
		}
		byID[ref.LowerID] = append(byID[ref.LowerID], r)
	}
	var hits []rows.SearchHit
	for _, id := range ids {
		recs := byID[id]
		sort.Slice(recs, func(i, j int) bool { return bytes.Compare(recs[i].in.SortKey, recs[j].in.SortKey) < 0 })
		hits = append(hits, hit(id, recs, q.KeysOnly))
	}
	return hits
}

// hit builds the hit of a package from its visible versions, ascending.
func hit(id string, visible []*verRec, keysOnly bool) rows.SearchHit {
	latest := visible[len(visible)-1]
	h := rows.SearchHit{LowerID: id, DisplayName: latest.in.DeclaredID, Latest: rows.RegistrationVersion{VersionEntry: entry(latest), PackageTypes: slices.Clone(latest.in.PackageTypes)}}
	if !keysOnly {
		h.Latest.Metadata = latest.in.Metadata
	}
	for _, r := range visible {
		h.Listed = append(h.Listed, entry(r))
		h.ListedTypes = append(h.ListedTypes, slices.Clone(r.in.PackageTypes))
	}
	return h
}

// perVersionHit is the hit of a PerVersion scan as the database builds it: every visible
// version with whether it satisfies the terms but the version: terms, and no hit unless some
// version does and every version: term names a visible version. A version: term compares the
// URL form whole, as the statement does.
func perVersionHit(id string, visible []*verRec, terms []rows.SearchTerm) (rows.SearchHit, bool) {
	text, ok := namesVisible(visible, terms)
	if !ok {
		return rows.SearchHit{}, false
	}
	h := hit(id, visible, true)
	some := false
	for _, r := range visible {
		m := matches(r.in, id, text)
		h.ListedMatch = append(h.ListedMatch, m)
		some = some || m
	}
	return h, some
}

// namesVisible splits the terms: ok is whether every version: term names one of the visible
// versions (the URL form whole, a term that is no version names none), and text the other
// terms, which the caller matches against a version's text.
func namesVisible(visible []*verRec, terms []rows.SearchTerm) (text []rows.SearchTerm, ok bool) {
	for _, t := range terms {
		if t.Field != "version" {
			text = append(text, t)
			continue
		}
		if t.Value == "" || !slices.ContainsFunc(visible, func(r *verRec) bool { return r.in.LowerVersion == t.Value }) {
			return nil, false
		}
	}
	return text, true
}

func matches(in rows.VersionInput, id string, terms []rows.SearchTerm) bool {
	text := strings.ToLower(strings.Join([]string{id, nugetid.Tokens(in.DeclaredID), in.Title, in.Tags, in.Authors, in.Summary, in.Description}, " "))
	ids := strings.ToLower(id + " " + nugetid.Tokens(in.DeclaredID))
	for _, t := range terms {
		v := strings.ToLower(t.Value)
		switch t.Field {
		case "packageid": // the ID whole, as the statement compares it
			if id != v {
				return false
			}
		case "name": // autocomplete's word reads the ID and its tokens alone (R-NUGET-011)
			if !strings.Contains(ids, v) {
				return false
			}
		default:
			if !strings.Contains(text, v) {
				return false
			}
		}
	}
	return true
}
