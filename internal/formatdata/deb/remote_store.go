package deb

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// remoteStore is the group of the data port that holds the release documents, the files they list and the parsed index rows of the
// remote repositories (R-DEB-019 to R-DEB-023). The rows are cache rows: a restore without remote caches deletes them (R-BAK-008,
// restore_purge.go), but for the rollback floors, which it keeps (Q-DEB-37510). The statements are queries/deb_remote.sql.
type remoteStore struct{ *group }

// ParseArgs are the arguments of a job of kind [RemoteParseJobKind]. A Path names the index to parse (relative to Dir, without the
// compression suffix); an empty Path asks the job to fetch the release documents of Dir first and then parse the indexes of the scope,
// which is what the shadowing check enqueues for a suite no release is stored for (R-DEB-023, Q-DEB-41).
type ParseArgs struct {
	RepoID int64  `json:"repoId"`
	Dir    string `json:"dir"`
	Path   string `json:"path,omitempty"`
	// Components and Architectures are the scope of a job with an empty Path: the indexes it parses.
	Components    []string `json:"components,omitempty"`
	Architectures []string `json:"architectures,omitempty"`
	// Renew, for a job with an empty Path, has it ask for the release documents although some are stored: the engine sends a request for
	// what is past its period or covered by an invalidation (R-REPO-048).
	Renew bool `json:"renew,omitempty"`
}

// parseDedupKey is the coalescing key of the parse of one index path of one release directory of one repository (Q-DEB-36).
func parseDedupKey(repoID int64, dir, path string) string {
	return "deb-remote-parse:" + strconv.FormatInt(repoID, 10) + ":" + dir + ":" + path
}

func parseSpec(a ParseArgs) jobs.EnqueueSpec {
	id := strconv.FormatInt(a.RepoID, 10)
	return jobs.EnqueueSpec{
		Kind: RemoteParseJobKind, Args: a, DedupKey: parseDedupKey(a.RepoID, a.Dir, a.Path), TargetKind: "repository", TargetKey: id,
	}
}

// scopeSpec is the job of a release directory of the shadowing check: a job that waits already takes the scope and Renew over, and one that
// failed and waits for its retry keeps its run time, since the check asks at each of its questions while it waits (EnqueueSpec.KeepRetry,
// Q-DEB-41).
func scopeSpec(a ParseArgs) jobs.EnqueueSpec {
	spec := parseSpec(a)
	spec.KeepRetry = true
	spec.MergeArgs = func(waiting json.RawMessage) (json.RawMessage, bool) {
		var w ParseArgs
		if json.Unmarshal(waiting, &w) != nil {
			w = ParseArgs{RepoID: a.RepoID, Dir: a.Dir}
		}
		components, architectures := union(w.Components, a.Components), union(w.Architectures, a.Architectures)
		changed := len(components) != len(w.Components) || len(architectures) != len(w.Architectures) || a.Renew && !w.Renew
		w.Components, w.Architectures, w.Renew = components, architectures, w.Renew || a.Renew
		out, err := json.Marshal(w)
		if err != nil {
			return waiting, false
		}
		return out, changed
	}
	return spec
}

// union is a with what b has besides.
func union(a, b []string) []string {
	out := slices.Clone(a)
	for _, s := range b {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func parseStamp(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

func sum32(b []byte) (out [32]byte) {
	copy(out[:], b)
	return out
}

func releaseOf(repoID int64, dir string, r q.DebRemoteReleasesRow) rows.Release {
	out := rows.Release{
		RepoID: repoID, Dir: dir, Document: r.Document, SHA256: sum32(r.Sha256), ByHash: r.ByHash, VerifiedBy: r.VerifiedBy,
		StoredAt: parseStamp(r.StoredAt), Upstream: r.Upstream, Stored: r.DocStored,
	}
	if r.HasDate {
		t := parseStamp(r.ReleaseDate)
		out.ReleaseDate = &t
	}
	return out
}

// RecordRelease records a release document in the fill transaction and decides the anti-rollback rule (R-DEB-019, Q-DEB-35, Q-DEB-42).
//
// The directory's rows are written under an advisory lock of the directory, so two fills of its documents and a re-verification
// decide one after the other. While the remote has keys, a document whose Date is older than the floor (the newest Date of any release
// of its address verified for the directory, deb_remote_floors, Q-DEB-45090) is not stored: the decision says RolledBack and the stored copy stays. Otherwise the document replaces the
// stored one of its name; a verified document raises the floor, which never falls for one address and stays when verified_by is cleared. The files the
// document lists replace those of the directory when the document is usable (verified, or the remote has no keys); the replaced ones
// stay for deb.by_hash_keep. A fill that replaces a release enqueues the parse of every index that has rows and whose hash it changes
// (Q-DEB-36). A successful fill deletes the 'absent' record of the directory (Q-DEB-41).
func (s remoteStore) RecordRelease(ctx context.Context, tx meta.Tx, in rows.ReleaseRecord) (rows.ReleaseDecision, error) {
	qs, err := queries(tx)
	if err != nil {
		return rows.ReleaseDecision{}, err
	}
	return s.record(ctx, tx, qs, in, true)
}

// record is the rule of every record of a release. current says that the document came from the address the repository has now: only such a
// release moves the floor, and it takes the records of the documents of another address along: one address's documents name the directory's
// indexes, and a Release of this one is not held back by the InRelease of the one before.
func (s remoteStore) record(ctx context.Context, tx meta.Tx, qs *q.Queries, in rows.ReleaseRecord, current bool) (rows.ReleaseDecision, error) {
	if err := lockDir(ctx, tx, in.RepoID, in.Dir); err != nil {
		return rows.ReleaseDecision{}, err
	}
	if in.Absent {
		return rows.ReleaseDecision{Stored: true}, qs.DebRemoteUpsertAbsent(ctx, q.DebRemoteUpsertAbsentParams{
			RepoID: in.RepoID, Dir: in.Dir, Upstream: in.Upstream, AskedAt: stamp(in.AskedAt),
		})
	}
	floor, err := qs.DebRemoteFloor(ctx, q.DebRemoteFloorParams{RepoID: in.RepoID, Dir: in.Dir, Upstream: in.Upstream})
	if err != nil {
		return rows.ReleaseDecision{}, err
	}
	if in.KeysSet && floor.HasFloor && in.ReleaseDate.Before(parseStamp(floor.FloorDate)) {
		return rows.ReleaseDecision{RolledBack: true}, nil
	}
	if current {
		if err := qs.DebRemoteDeleteOtherReleases(ctx, q.DebRemoteDeleteOtherReleasesParams{RepoID: in.RepoID, Dir: in.Dir, Upstream: in.Upstream}); err != nil {
			return rows.ReleaseDecision{}, err
		}
	}
	existing, err := qs.DebRemoteReleases(ctx, q.DebRemoteReleasesParams{RepoID: in.RepoID, Dir: in.Dir})
	if err != nil {
		return rows.ReleaseDecision{}, err
	}
	hasInRelease := slices.ContainsFunc(existing, func(r q.DebRemoteReleasesRow) bool { return r.Document == rows.DocInRelease })
	if err := qs.DebRemoteUpsertRelease(ctx, q.DebRemoteUpsertReleaseParams{
		RepoID: in.RepoID, Dir: in.Dir, Document: in.Document, Sha256: in.SHA256[:], ReleaseDate: stamp(in.ReleaseDate), ByHash: in.ByHash,
		VerifiedBy: in.VerifiedBy, Upstream: in.Upstream,
	}); err != nil {
		return rows.ReleaseDecision{}, err
	}
	if in.VerifiedBy != "" && current {
		if err := qs.DebRemoteRaiseFloor(ctx, q.DebRemoteRaiseFloorParams{
			RepoID: in.RepoID, Dir: in.Dir, Upstream: in.Upstream, ReleaseDate: stamp(in.ReleaseDate),
		}); err != nil {
			return rows.ReleaseDecision{}, err
		}
	}
	if err := qs.DebRemoteDeleteAbsent(ctx, q.DebRemoteDeleteAbsentParams{RepoID: in.RepoID, Dir: in.Dir}); err != nil {
		return rows.ReleaseDecision{}, err
	}
	dec := rows.ReleaseDecision{Stored: true}
	// The InRelease names the files; a Release does only where the upstream has no InRelease.
	if !in.Usable() || (in.Document == rows.DocRelease && hasInRelease) {
		return dec, nil
	}
	if err := s.replaceFiles(ctx, qs, in); err != nil {
		return rows.ReleaseDecision{}, err
	}
	dec.Parses, err = s.enqueueChanged(ctx, tx, qs, in)
	return dec, err
}

// replaceFiles makes the files of the document the current ones of the directory; the files of the release it replaces stay, marked
// superseded.
func (s remoteStore) replaceFiles(ctx context.Context, qs *q.Queries, in rows.ReleaseRecord) error {
	if err := qs.DebRemoteSupersedeFiles(ctx, q.DebRemoteSupersedeFilesParams{RepoID: in.RepoID, Dir: in.Dir}); err != nil {
		return err
	}
	if len(in.Files) == 0 {
		return nil
	}
	arg := q.DebRemoteInsertFilesParams{RepoID: in.RepoID, Dir: in.Dir}
	for _, f := range in.Files {
		arg.Paths = append(arg.Paths, f.Path)
		arg.Sha256s = append(arg.Sha256s, slices.Clone(f.SHA256[:]))
		arg.Sizes = append(arg.Sizes, f.Size)
	}
	return qs.DebRemoteInsertFiles(ctx, arg)
}

// enqueueChanged enqueues the parse of every index of the directory that has rows and that the release lists with another hash than
// the one parsed (Q-DEB-36): the rows follow the release, not the clients, because APT applies pdiffs and may never fetch a full
// Packages again.
func (s remoteStore) enqueueChanged(ctx context.Context, tx meta.Tx, qs *q.Queries, in rows.ReleaseRecord) (int, error) {
	if s.o.Jobs == nil {
		return 0, nil
	}
	parsed, err := qs.DebRemoteIndexRows(ctx, q.DebRemoteIndexRowsParams{RepoID: in.RepoID, Dir: in.Dir})
	if err != nil || len(parsed) == 0 {
		return 0, err
	}
	n := 0
	for _, ref := range rows.ParsedIndexes(in.Files) {
		i := slices.IndexFunc(parsed, func(p q.DebRemoteIndexRowsRow) bool { return p.Path == ref.Path })
		if i < 0 || sum32(parsed[i].Sha256) == ref.SHA256 {
			continue
		}
		if _, err := s.o.Jobs.Enqueue(ctx, tx, parseSpec(ParseArgs{RepoID: in.RepoID, Dir: in.Dir, Path: ref.Path})); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// RecordAbsent records that the upstream at the address answered 404 or 410 for the release documents of a suite (Q-DEB-41), in a
// transaction of its own and with the time it was asked: an invalidation since then covers the record (Q-REPO-206350). A later successful
// fill deletes it. It counts only while the remote has that address, so one that is written after a change of it settles nothing. A zero
// time, which no upstream was asked at, records nothing.
func (s remoteStore) RecordAbsent(ctx context.Context, repoID int64, dir, upstream string, asked time.Time) error {
	if asked.IsZero() {
		return nil
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		_, err = s.record(ctx, tx, qs, rows.ReleaseRecord{RepoID: repoID, Dir: dir, Upstream: upstream, Absent: true, AskedAt: asked}, true)
		return err
	})
}

// RecordVerified records a release a signature verified after it was stored: the Release of a Release and Release.gpg pair, which is
// verified when it is served (R-DEB-019), and a release a key change left unverified, which the remote's job verifies again from
// its stored bytes (R-DEB-020, Q-DEB-42). It applies the rules of RecordRelease in a transaction of its own.
//
// The verification was made against keys read before this transaction; a change of the keys can have committed since (Q-DEB-133). The
// keys are read again here under a share lock of the repository's row, and a signer that is no longer one of them is not recorded: the
// decision says nothing was stored, and the release stays unverified for the job the change enqueued. The same holds for a verification
// made under deb.acceptExpiredKeys after the setting was switched off (Q-DEB-7390).
//
// The address can have changed as well. The stored documents go with that change and the release's row stays (Q-REPO-85600): it says which
// address the release was fetched from, whatever address the caller read. Such a release is recorded and moves no floor; one of an address
// the repository has left that is not stored is not recorded (Moved, Q-DEB-45090).
func (s remoteStore) RecordVerified(ctx context.Context, in rows.ReleaseRecord) (rows.ReleaseDecision, error) {
	var dec rows.ReleaseDecision
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		row, err := sharedUpstream(ctx, qs, in.RepoID)
		if err != nil {
			return err
		}
		now := upstreamOf(row)
		if !signerIsCurrent(now, in) {
			return nil
		}
		if err := lockDir(ctx, tx, in.RepoID, in.Dir); err != nil {
			return err
		}
		stored, err := qs.DebRemoteReleases(ctx, q.DebRemoteReleasesParams{RepoID: in.RepoID, Dir: in.Dir})
		if err != nil {
			return err
		}
		held := slices.IndexFunc(stored, func(r q.DebRemoteReleasesRow) bool { return r.Document == in.Document && sum32(r.Sha256) == in.SHA256 })
		if held >= 0 {
			in.Upstream = stored[held].Upstream
		} else if in.Upstream != now.URL {
			dec.Moved = true
			return nil
		}
		dec, err = s.record(ctx, tx, qs, in, in.Upstream == now.URL)
		return err
	})
	return dec, err
}

// sharedUpstream takes the row of the repository FOR SHARE and reads the upstream's settings from it.
func sharedUpstream(ctx context.Context, qs *q.Queries, repoID int64) (row q.DebRemoteUpstreamSharedRow, err error) {
	err = postgres.RepositoryWait("The settings of the repository are being changed").Take(ctx, func() error {
		row, err = qs.DebRemoteUpstreamShared(ctx, repoID)
		return err
	})
	return row, err
}

func upstreamOf(row q.DebRemoteUpstreamSharedRow) rows.Upstream {
	return rows.Upstream{
		URL: row.Url, Keys: rows.UpstreamKeys{Armored: strings.TrimSpace(row.UpstreamKeys), AcceptExpired: row.AcceptExpired},
		AcceptExpiredReleases: row.AcceptExpiredReleases,
	}
}

// UpstreamNow reads remote.url, deb.upstreamKeys, deb.acceptExpiredKeys and deb.acceptExpiredReleases of a remote repository under a share
// lock of its row, in the caller's transaction (R-DEB-019, R-DEB-020, Q-DEB-133, Q-DEB-45090): a change of them that has not committed is waited for, and one that
// starts later waits for the caller's commit.
func (s remoteStore) UpstreamNow(ctx context.Context, tx meta.Tx, repoID int64) (rows.Upstream, error) {
	var row q.DebRemoteUpstreamSharedRow
	err := s.g().read(ctx, tx, func(qs *q.Queries) (err error) {
		row, err = sharedUpstream(ctx, qs, repoID)
		return err
	})
	return upstreamOf(row), err
}

// signerIsCurrent reports whether a recorded verification still holds under a set of upstream keys: a release recorded without a signer
// always does, one with a signer only while the signer's certificate is in the set (Q-DEB-133), and one verified under
// deb.acceptExpiredKeys, or without asking its Valid-Until, only while that setting is on (Q-DEB-7390, Q-DEB-91000).
func signerIsCurrent(now rows.Upstream, in rows.ReleaseRecord) bool {
	if in.VerifiedBy == "" {
		return true
	}
	keys := now.Keys
	if !keys.Set() || (in.AcceptExpired && !keys.AcceptExpired) || (in.DateWaived && !now.AcceptExpiredReleases) {
		return false
	}
	certs, err := openpgp.ParseStoredArchiveKeys([]byte(keys.Armored), openpgp.Limits{}, openpgp.KeyPolicy{})
	if err != nil {
		return false
	}
	return slices.ContainsFunc(certs, func(c openpgp.Certificate) bool { return strings.EqualFold(c.Fingerprint, in.VerifiedBy) })
}

// Release reads the stored release document that names a directory's index files: the InRelease when the upstream has one, else the
// Release. found is false when the directory has none (an 'absent' record is none).
func (s remoteStore) Release(ctx context.Context, repoID int64, dir string) (rows.Release, bool, error) {
	var list []q.DebRemoteReleasesRow
	err := s.g().read(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.DebRemoteReleases(ctx, q.DebRemoteReleasesParams{RepoID: repoID, Dir: dir})
		return err
	})
	if err != nil {
		return rows.Release{}, false, err
	}
	for _, doc := range []string{rows.DocInRelease, rows.DocRelease} {
		for _, r := range list {
			if r.Document == doc {
				return releaseOf(repoID, dir, r), true, nil
			}
		}
	}
	return rows.Release{}, false, nil
}

// DropIndexes deletes, in the transaction that removes the copies, the rows of the indexes whose last stored copy the removal took
// (storage.md R-STOR-045, Q-STOR-788): the entries and the descriptions go with their index. An index of which another copy is stored
// keeps its rows.
func (s remoteStore) DropIndexes(ctx context.Context, tx meta.Tx, repoID int64, gone []rows.RemovedIndex) error {
	if len(gone) == 0 {
		return nil
	}
	p := q.DebRemoteDropIndexesParams{
		RepoID: repoID, Bases: make([]string, len(gone)), Folders: make([]string, len(gone)), Sha256s: make([][]byte, len(gone)),
		Suffixes: rows.IndexSuffixes(),
	}
	for i, g := range gone {
		p.Bases[i], p.Folders[i] = g.Base, g.Folder
		if g.Base == "" {
			p.Sha256s[i] = g.SHA256[:]
		} else {
			p.Sha256s[i] = []byte{}
		}
	}
	return s.g().read(ctx, tx, func(qs *q.Queries) error {
		_, err := qs.DebRemoteDropIndexes(ctx, p)
		return err
	})
}

// Releases reads every stored document, 'absent' records in force included, of the directories (the candidates of an index path, the suites of a
// scope), in the order of the directories and the documents.
func (s remoteStore) Releases(ctx context.Context, repoID int64, dirs []string) ([]rows.Release, error) {
	var list []q.DebRemoteReleasesOfDirsRow
	err := s.g().read(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.DebRemoteReleasesOfDirs(ctx, q.DebRemoteReleasesOfDirsParams{RepoID: repoID, Dirs: dirs})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]rows.Release, 0, len(list))
	for _, r := range list {
		out = append(out, releaseOf(repoID, r.Dir, q.DebRemoteReleasesRow{
			Document: r.Document, Sha256: r.Sha256, HasDate: r.HasDate, ReleaseDate: r.ReleaseDate, ByHash: r.ByHash, VerifiedBy: r.VerifiedBy,
			StoredAt: r.StoredAt, Upstream: r.Upstream, DocStored: r.DocStored,
		}))
	}
	return out, nil
}

// StoredReleases lists the release directories the remote holds a release document of now, by name, at most limit.
func (s remoteStore) StoredReleases(ctx context.Context, repoID int64, limit int) ([]rows.Release, error) {
	var list []q.DebRemoteStoredReleasesRow
	err := s.g().read(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.DebRemoteStoredReleases(ctx, q.DebRemoteStoredReleasesParams{
			RepoID: repoID, Lim: int32(max(min(limit, 10000), 1)), //nolint:gosec // bounded here
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]rows.Release, 0, len(list))
	for _, r := range list {
		out = append(out, releaseOf(repoID, r.Dir, q.DebRemoteReleasesRow{
			Document: r.Document, HasDate: r.HasDate, ReleaseDate: r.ReleaseDate, StoredAt: r.StoredAt, DocStored: true,
		}))
	}
	return out, nil
}

func (g *group) g() *group { return g }

// ListedFile reads what the current release of the directory lists for a path relative to it; found is false when it lists none. A
// transaction of the caller is used when given (the fill's), a short one otherwise.
func (s remoteStore) ListedFile(ctx context.Context, tx meta.Tx, repoID int64, dir, path string) (rows.ReleaseFile, bool, error) {
	var out rows.ReleaseFile
	found := false
	err := s.g().read(ctx, tx, func(qs *q.Queries) error {
		r, err := qs.DebRemoteFileOf(ctx, q.DebRemoteFileOfParams{RepoID: repoID, Dir: dir, Path: path})
		if postgres.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		out, found = rows.ReleaseFile{Path: path, SHA256: sum32(r.Sha256), Size: r.Size}, true
		return nil
	})
	return out, found, err
}

// Files reads the files the current release of the directory lists.
func (s remoteStore) Files(ctx context.Context, repoID int64, dir string) ([]rows.ReleaseFile, error) {
	var list []q.DebRemoteFilesOfDirRow
	err := s.g().read(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.DebRemoteFilesOfDir(ctx, q.DebRemoteFilesOfDirParams{RepoID: repoID, Dir: dir})
		return err
	})
	out := make([]rows.ReleaseFile, 0, len(list))
	for _, f := range list {
		out = append(out, rows.ReleaseFile{Path: f.Path, SHA256: sum32(f.Sha256), Size: f.Size})
	}
	return out, err
}

// EntryDigest reads the digest and size the newest parsed index lists for a path (R-DEB-022).
func (s remoteStore) EntryDigest(ctx context.Context, repoID int64, path string) (rows.Entry, bool, error) {
	var list []q.DebRemoteEntryDigestRow
	err := s.g().read(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.DebRemoteEntryDigest(ctx, q.DebRemoteEntryDigestParams{RepoID: repoID, Path: path})
		return err
	})
	if err != nil || len(list) == 0 {
		return rows.Entry{}, false, err
	}
	r := list[0]
	return rows.Entry{
		Dir: r.Dir, IndexPath: r.IndexPath, Package: r.Package, Version: r.Version, Architecture: r.Architecture, Path: path,
		SHA256: sum32(r.Sha256), Size: r.Size,
	}, true, nil
}

// EnqueueParse enqueues the parse of an index path of a release directory in the transaction tx, coalesced per repository, directory
// and index path (Q-DEB-36).
func (s remoteStore) EnqueueParse(ctx context.Context, tx meta.Tx, repoID int64, dir, indexPath string) error {
	if s.o.Jobs == nil {
		return nil
	}
	_, err := s.o.Jobs.Enqueue(ctx, tx, parseSpec(ParseArgs{RepoID: repoID, Dir: dir, Path: indexPath}))
	return err
}

// ClearVerifiedBy clears verified_by of the releases that the fingerprints verified (R-DEB-020, Q-DEB-42) and returns how many; the
// floor stays.
func (s remoteStore) ClearVerifiedBy(ctx context.Context, tx meta.Tx, repoID int64, fingerprints []string) (int, error) {
	if len(fingerprints) == 0 {
		return 0, nil
	}
	n := 0
	err := s.g().read(ctx, tx, func(qs *q.Queries) error {
		list, err := qs.DebRemoteClearVerifiedBy(ctx, q.DebRemoteClearVerifiedByParams{RepoID: repoID, Fingerprints: fingerprints})
		n = len(list)
		return err
	})
	return n, err
}

// Verified lists the stored documents of the repository that a key verifies now: each directory and document with its recorded digest.
func (s remoteStore) Verified(ctx context.Context, repoID int64) ([]rows.Release, error) {
	var list []q.DebRemoteVerifiedRow
	err := s.g().read(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.DebRemoteVerified(ctx, repoID)
		return err
	})
	out := make([]rows.Release, 0, len(list))
	for _, r := range list {
		out = append(out, rows.Release{Dir: r.Dir, Document: r.Document, SHA256: sum32(r.Sha256)})
	}
	return out, err
}

// Unverify takes the mark from a stored document whose Valid-Until has passed or cannot be read, while sum is the recorded one and the
// remote does not take such a release, which is read under the share lock of the repository's row (Q-DEB-91000).
func (s remoteStore) Unverify(ctx context.Context, repoID int64, dir, document string, sum [32]byte) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if row, err := sharedUpstream(ctx, qs, repoID); err != nil || row.AcceptExpiredReleases {
			return err
		}
		return qs.DebRemoteUnverify(ctx, q.DebRemoteUnverifyParams{RepoID: repoID, Dir: dir, Document: document, Sha256: sum[:]})
	})
}

// Unverified lists the stored documents of the repository that no key verifies now: (dir, document) pairs.
func (s remoteStore) Unverified(ctx context.Context, repoID int64) ([][2]string, error) {
	var list []q.DebRemoteUnverifiedRow
	err := s.g().read(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.DebRemoteUnverified(ctx, repoID)
		return err
	})
	out := make([][2]string, 0, len(list))
	for _, r := range list {
		out = append(out, [2]string{r.Dir, r.Document})
	}
	return out, err
}

// ServesName answers the shadowing check in a scope (R-DEB-023, Q-DEB-37, Q-DEB-41): the remote serves the name when a parsed row of
// an index in the scope lists it. It is not known while a suite of the scope is neither settled by a stored usable release whose
// indexes of the scope are all parsed nor recorded absent (the record counts for the remote's not-found period, absentFloor at least, and
// until the remote is asked with another credential or header). A release and an absent record count only at the address the remote has now. The answer names the release documents it goes by and the indexes parsed before.
func (s remoteStore) ServesName(ctx context.Context, sc rows.NameScope) (rows.NameAnswer, error) {
	sc, err := s.withRemote(ctx, sc)
	if err != nil {
		return rows.NameAnswer{}, err
	}
	dirs := scopeDirs(sc)
	// The state of the parses first, the rows after: a parse that swaps its rows in between is then found by its rows, and never read as
	// parsed without them.
	st, err := s.settled(ctx, sc, dirs)
	if err != nil {
		return rows.NameAnswer{}, err
	}
	served, err := s.listed(ctx, sc, dirs)
	if err != nil {
		return rows.NameAnswer{}, err
	}
	return rows.NameAnswer{Served: served, Known: served || len(st.open) == 0, Releases: st.releases, Former: st.former}, nil
}

// listed reports whether a parsed row of an index of the scope below the directories lists the name.
func (s remoteStore) listed(ctx context.Context, sc rows.NameScope, dirs []string) (bool, error) {
	var locations []q.DebRemoteNameLocationsRow
	err := s.g().read(ctx, nil, func(qs *q.Queries) (err error) {
		locations, err = qs.DebRemoteNameLocations(ctx, q.DebRemoteNameLocationsParams{RepoID: sc.RepoID, Name: sc.Name})
		return err
	})
	return slices.ContainsFunc(locations, func(l q.DebRemoteNameLocationsRow) bool {
		return slices.Contains(dirs, l.Dir) && rows.InScope(l.IndexPath, sc.Components, sc.Architectures)
	}), err
}

// withRemote completes a scope with what the remote's document says: its address, whether it has keys and its not-found period.
func (s remoteStore) withRemote(ctx context.Context, sc rows.NameScope) (rows.NameScope, error) {
	var row q.DebRemoteRepoMetaRow
	if err := s.g().read(ctx, nil, func(qs *q.Queries) (err error) {
		row, err = qs.DebRemoteRepoMeta(ctx, sc.RepoID)
		return err
	}); err != nil {
		return sc, err
	}
	var doc struct {
		Deb struct {
			UpstreamKeys *string `json:"upstreamKeys"`
		} `json:"deb"`
		Remote struct {
			URL   string `json:"url"`
			Cache struct {
				NotFoundTTL *int `json:"notFoundTtlSeconds"`
			} `json:"cache"`
		} `json:"remote"`
	}
	_ = json.Unmarshal(row.Config, &doc) //nolint:errcheck // a document written around the service yields the defaults
	sc.KeysSet = doc.Deb.UpstreamKeys != nil && strings.TrimSpace(*doc.Deb.UpstreamKeys) != ""
	sc.Upstream = doc.Remote.URL
	sc.NotFoundTTL = 300 * time.Second
	if doc.Remote.Cache.NotFoundTTL != nil {
		sc.NotFoundTTL = time.Duration(*doc.Remote.Cache.NotFoundTTL) * time.Second
	}
	return sc, nil
}

func scopeDirs(sc rows.NameScope) []string {
	out := make([]string, 0, len(sc.Suites))
	for _, suite := range sc.Suites {
		out = append(out, "dists/"+suite)
	}
	return out
}

// scopeState is what the shadowing check has of a scope: open are the directories it cannot decide from rows, releases the stored release
// documents of the others and of those open for their indexes alone, and former the indexes whose rows are of the file before
// (rows.NameAnswer).
type scopeState struct {
	open     []string
	releases []string
	former   []rows.FormerIndex
}

// settled reads the state of the scope's directories. One is open without a stored usable release (and without a fresh 'absent' record) of
// the address the remote has now, and while the release lists an index of the scope of which no rows of that hash exist. A record whose
// document the cache cleanup removed (storage.md R-STOR-045) names no list to go by: every index of its directory counts as listed anew.
func (s remoteStore) settled(ctx context.Context, sc rows.NameScope, dirs []string) (scopeState, error) {
	rels, err := s.Releases(ctx, sc.RepoID, dirs)
	if err != nil {
		return scopeState{}, err
	}
	// What was fetched from another address, or from one the record does not name, says nothing about this one.
	rels = slices.DeleteFunc(rels, func(r rows.Release) bool { return r.Upstream == "" || r.Upstream != sc.Upstream })
	var files []q.DebRemoteFilesOfDirsRow
	var parsed []q.DebRemoteIndexesOfDirsRow
	err = s.g().read(ctx, nil, func(qs *q.Queries) error {
		var err error
		if files, err = qs.DebRemoteFilesOfDirs(ctx, q.DebRemoteFilesOfDirsParams{RepoID: sc.RepoID, Dirs: dirs}); err != nil {
			return err
		}
		parsed, err = qs.DebRemoteIndexesOfDirs(ctx, q.DebRemoteIndexesOfDirsParams{RepoID: sc.RepoID, Dirs: dirs})
		return err
	})
	if err != nil {
		return scopeState{}, err
	}
	var out scopeState
	unread := false // an open directory whose indexes parsed before do not stand for it
	for _, dir := range dirs {
		rel, absent := settledBy(sc, rels, dir, time.Now())
		if rel != nil && rel.Stored {
			out.releases = append(out.releases, join(dir, rel.Document))
		}
		if absent {
			continue
		}
		if rel == nil {
			out.open, unread = append(out.open, dir), true
			continue
		}
		var list []rows.ReleaseFile
		for _, f := range files {
			if f.Dir == dir {
				list = append(list, rows.ReleaseFile{Path: f.Path, SHA256: sum32(f.Sha256)})
			}
		}
		behind, all := behindOf(sc, dir, rows.PreferredIndexes(list, false), parsed, rel.Stored)
		if len(behind) == 0 && all && rel.Stored {
			continue
		}
		out.open, out.former = append(out.open, dir), append(out.former, behind...)
		unread = unread || !all || len(behind) == 0
	}
	if unread {
		out.former = nil
	}
	return out, nil
}

// absentFloor is the least time an 'absent' record settles a suite, as an RPM root's does (RpmRemoteAbsent): a remote that keeps no missing
// file (notFoundTtlSeconds 0) would otherwise be asked for the suite at every question.
const absentFloor = time.Minute

// settledBy is the stored release document that names the indexes of a directory for the check, the InRelease before the Release, nil
// without a usable one; absent says that a record of the upstream lacking the suite settles it, which counts for the not-found
// period, absentFloor at least.
func settledBy(sc rows.NameScope, rels []rows.Release, dir string, now time.Time) (rel *rows.Release, absent bool) {
	for i, r := range rels { // by document: 'InRelease', 'Release', 'absent'
		switch {
		case r.Dir != dir:
		case r.Document == rows.DocAbsent:
			absent = now.Sub(r.StoredAt) < max(sc.NotFoundTTL, absentFloor)
		case rel == nil && (!sc.KeysSet || r.VerifiedBy != ""):
			rel = &rels[i]
		}
	}
	return rel, absent
}

// behindOf are the indexes of the scope among refs, those the release of dir lists, whose rows are of another file than the one listed, or
// every one that has rows where current is false; all is false when one of them has no rows.
func behindOf(sc rows.NameScope, dir string, refs []rows.IndexRef, parsed []q.DebRemoteIndexesOfDirsRow, current bool) (behind []rows.FormerIndex, all bool) {
	all = true
	for _, ref := range refs {
		if !rows.InScope(ref.Path, sc.Components, sc.Architectures) {
			continue
		}
		i := slices.IndexFunc(parsed, func(p q.DebRemoteIndexesOfDirsRow) bool { return p.Dir == dir && p.Path == ref.Path })
		switch {
		case i < 0:
			all = false
		case !current || sum32(parsed[i].Sha256) != ref.SHA256:
			behind = append(behind, rows.FormerIndex{Path: join(dir, ref.Path), ParsedAt: time.UnixMicro(parsed[i].ParsedUs).UTC()})
		}
	}
	return behind, all
}

// EnsureParsed enqueues, through the background path, the release fetch and the parse of every suite of the scope that is not
// settled (R-DEB-023, Q-DEB-41), and reports whether it enqueued any. The job of a suite without a usable release fetches the release
// and then parses the indexes of the scope; the job of a suite with a release parses only the indexes that lack rows.
func (s remoteStore) EnsureParsed(ctx context.Context, sc rows.NameScope) (bool, error) {
	if s.o.Jobs == nil {
		return false, errNotBuilt("the queue of the remote's background jobs")
	}
	sc, err := s.withRemote(ctx, sc)
	if err != nil {
		return false, err
	}
	st, err := s.settled(ctx, sc, scopeDirs(sc))
	if err != nil || len(st.open) == 0 {
		return false, err
	}
	err = s.enqueueScope(ctx, sc, st.open, false)
	return err == nil, err
}

// RenewReleases implements the port: the job of each directory asks for the release documents first (ParseArgs.Renew).
func (s remoteStore) RenewReleases(ctx context.Context, sc rows.NameScope, dirs []string) error {
	if s.o.Jobs == nil {
		return errNotBuilt("the queue of the remote's background jobs")
	}
	return s.enqueueScope(ctx, sc, dirs, true)
}

// enqueueScope enqueues the job of each of the directories for the scope, in one transaction.
func (s remoteStore) enqueueScope(ctx context.Context, sc rows.NameScope, dirs []string, renew bool) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		for _, dir := range dirs {
			spec := scopeSpec(ParseArgs{RepoID: sc.RepoID, Dir: dir, Components: sc.Components, Architectures: sc.Architectures, Renew: renew})
			if _, err := s.o.Jobs.Enqueue(ctx, tx, spec); err != nil {
				return err
			}
		}
		return nil
	})
}
