package deb

import (
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/bidi"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/vuln"
)

// The bounds of the parse of an index (R-DEB-023, R-DEB-034): 1 GiB decompressed, 1,000,000 paragraphs, 1 MiB per field (the
// reader's own bound). The compressed file is a metadata document held in memory, bounded by the repository's metadata limit.
const (
	maxIndexUncompressed = 1 << 30
	maxIndexParagraphs   = 1_000_000
	maxIndexDownload     = 256 << 20
	insertBatch          = 5000
)

// Background gives a job the upstream of one remote repository for one run: the egress, credential, share and throttling rules of a
// mirror pass, without the pass (Q-REPO-272, Host.BackgroundUpstream). The composition root implements it over the format host.
type Background interface {
	Upstream(ctx context.Context, repoID int64, jobID string) (discover.Upstream, error)
}

// RemoteJobs run the jobs of the remote class: the parse of an index (deb-remote-parse), the housekeeping and the re-verification of a
// remote (its deb-index job) and the periodic part that finds the remotes that need them. The composition root builds one value and the
// registered handlers find it at run time.
type RemoteJobs struct {
	Store      *Store
	Background Background
	// Items removes the by-hash files the housekeeping finds orphaned; the function is called when a run needs it, because the item
	// store is built after the jobs are registered.
	Items func() Remover
	// ByHashKeep is deb.by_hash_keep: how long the files of a replaced release stay.
	ByHashKeep time.Duration
	Log        *slog.Logger
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// MaxParagraphs bounds the paragraphs of one index; 0 is the bound of R-DEB-034, 1,000,000. A test lowers it.
	MaxParagraphs int
	// CountParse counts a run of deb-remote-parse by its outcome, ParseParsed, ParseSkipped or ParseFailed
	// (quader_deb_remote_parse_total, R-DEB-033); nil counts nothing.
	CountParse func(outcome string)
}

// The outcomes of a run of deb-remote-parse (R-DEB-033): the rows of an index were replaced or removed; the run had nothing to parse
// (the rows match the release, no usable release is stored, the repository is gone or no remote, or the run fetched a directory's
// release and enqueued the parses of its scope); the attempt ended with an error, which the queue may retry.
const (
	ParseParsed  = "parsed"
	ParseSkipped = "skipped"
	ParseFailed  = "failed"
)

func (j *RemoteJobs) now() time.Time {
	if j.Now != nil {
		return j.Now()
	}
	return time.Now()
}

func (j *RemoteJobs) log() *slog.Logger {
	if j.Log != nil {
		return j.Log
	}
	return slog.New(slog.DiscardHandler)
}

// repoInfo is what a job reads of a remote repository's document.
type repoInfo struct {
	ID                          int64
	Class, Format, Key, Project string
	// Keys is deb.upstreamKeys, "" for none.
	Keys string
	// NotFoundTTL is the remote's not-found period.
	NotFoundTTL time.Duration
}

func (j *RemoteJobs) repo(ctx context.Context, id int64) (repoInfo, bool, error) {
	var row q.DebRemoteRepoMetaRow
	err := j.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		row, err = qs.DebRemoteRepoMeta(ctx, id)
		return err
	})
	if err != nil {
		if postgres.IsNoRows(err) {
			return repoInfo{}, false, nil
		}
		return repoInfo{}, false, err
	}
	var doc struct {
		Deb struct {
			UpstreamKeys *string `json:"upstreamKeys"`
		} `json:"deb"`
		Remote struct {
			Cache struct {
				NotFoundTTL *int `json:"notFoundTtlSeconds"`
			} `json:"cache"`
		} `json:"remote"`
	}
	_ = json.Unmarshal(row.Config, &doc) //nolint:errcheck // the service validated the document; a row written around it yields the defaults
	info := repoInfo{ID: id, Class: row.Class, Format: row.Format, Key: row.Key, Project: row.Project, NotFoundTTL: 300 * time.Second}
	if doc.Deb.UpstreamKeys != nil {
		info.Keys = strings.TrimSpace(*doc.Deb.UpstreamKeys)
	}
	if doc.Remote.Cache.NotFoundTTL != nil {
		info.NotFoundTTL = time.Duration(*doc.Remote.Cache.NotFoundTTL) * time.Second
	}
	return info, true, nil
}

// certs reads the certificates of deb.upstreamKeys; none for a remote without keys.
func (r repoInfo) certs() ([]openpgp.Certificate, error) {
	if r.Keys == "" {
		return nil, nil
	}
	return openpgp.ParseStoredCertificates([]byte(r.Keys), openpgp.Limits{})
}

// document reads a metadata document of the remote through the engine (up.Document) for a job. A release the fill refused because no
// key of deb.upstreamKeys verifies it is counted and written as the security event, as a client's request would be (R-DEB-020).
func (j *RemoteJobs) document(ctx context.Context, up discover.Upstream, info repoInfo, dir, name string) ([]byte, bool, error) {
	doc, found, err := up.Document(ctx, join(dir, name), "")
	j.signatureFailed(ctx, info, dir, release.SignatureReason(err))
	return doc, found, err
}

// signatureFailed counts a failed verification a job met and writes its security event (R-DEB-020, Q-DEB-146); reason "" is none.
func (j *RemoteJobs) signatureFailed(ctx context.Context, info repoInfo, dir, reason string) {
	if reason == "" {
		return
	}
	j.log().Warn("a release of a remote does not verify", "repository", info.Project+"/"+info.Key, "dir", dir, "reason", reason)
	j.Store.SignatureFailed(ctx, info.ID, info.Project, info.Key, dir, reason)
}

func join(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

// RunRemoteParseJob is the handler of the job deb-remote-parse (R-DEB-023, Q-DEB-36): it reads the hash the stored release names for
// its index path when it starts, fetches the full index through the background path, and replaces the rows of the index path in one
// transaction. A job with an empty path fetches the release documents of its directory first (and records an absent suite) and
// enqueues the parse of the indexes of its scope that lack rows. It is registered with RegisterJobs.
func (j *RemoteJobs) RunParse(ctx context.Context, run *jobs.Run) error {
	parsed, err := j.runParse(ctx, run)
	if j.CountParse != nil {
		switch {
		case err != nil:
			j.CountParse(ParseFailed)
		case parsed:
			j.CountParse(ParseParsed)
		default:
			j.CountParse(ParseSkipped)
		}
	}
	return err
}

// runParse is one run of deb-remote-parse; parsed says whether it replaced or removed the rows of an index.
func (j *RemoteJobs) runParse(ctx context.Context, run *jobs.Run) (parsed bool, err error) {
	var a ParseArgs
	if err := json.Unmarshal(run.Args, &a); err != nil {
		return false, jobs.Permanent(fmt.Errorf("deb-remote-parse: the arguments do not read: %w", err))
	}
	info, ok, err := j.repo(ctx, a.RepoID)
	if err != nil || !ok {
		return false, err // a repository that was deleted has nothing to parse
	}
	if info.Class != "remote" || info.Format != "deb" {
		return false, nil
	}
	up, err := j.Background.Upstream(ctx, a.RepoID, run.ID)
	if err != nil {
		return false, err
	}
	if a.Path == "" {
		return false, j.fetchScope(ctx, up, info, a)
	}
	return j.parseIndex(ctx, up, info, a)
}

// fetchScope is the job of the shadowing check for a suite the remote has no release of: it fetches the release documents, records
// the suite as absent when the upstream has none, and enqueues the parse of the indexes of the scope.
func (j *RemoteJobs) fetchScope(ctx context.Context, up discover.Upstream, info repoInfo, a ParseArgs) error {
	rel, found, err := j.usableRelease(ctx, up, info, a.RepoID, a.Dir)
	if err != nil || !found {
		return err
	}
	_ = rel
	files, err := j.Store.Files(ctx, a.RepoID, a.Dir)
	if err != nil {
		return err
	}
	return j.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		parsed, err := qs.DebRemoteIndexRows(ctx, q.DebRemoteIndexRowsParams{RepoID: a.RepoID, Dir: a.Dir})
		if err != nil {
			return err
		}
		var refs []rows.IndexRef
		for _, ref := range rows.PreferredIndexes(files, false) {
			if rows.InScope(ref.Path, a.Components, a.Architectures) {
				refs = append(refs, ref)
			}
		}
		// The scope's components' English translations: the long descriptions the catalogue's search reads (Q-CUR-269).
		for _, ref := range append(refs, rows.TranslationsInScope(files, a.Components)...) {
			if slices.ContainsFunc(parsed, func(p q.DebRemoteIndexRowsRow) bool { return p.Path == ref.Path && sum32(p.Sha256) == ref.SHA256 }) {
				continue
			}
			if err := j.Store.EnqueueParse(ctx, tx, a.RepoID, a.Dir, ref.Path); err != nil {
				return err
			}
		}
		return nil
	})
}

// usableRelease returns the stored release of a directory, fetching it through the background path when none is stored, none is
// verified or the cache cleanup removed its document and kept the record (storage.md R-STOR-045, Q-STOR-788): the indexes a record
// without its document names may be long gone from the upstream. found is false when the upstream has none (the suite is then
// recorded absent) or no key verifies it.
func (j *RemoteJobs) usableRelease(ctx context.Context, up discover.Upstream, info repoInfo, repoID int64, dir string) (rows.Release, bool, error) {
	usable := func(r rows.Release) bool { return r.Stored && (info.Keys == "" || r.VerifiedBy != "") }
	rel, found, err := j.Store.Release(ctx, repoID, dir)
	if err != nil {
		return rows.Release{}, false, err
	}
	if found && usable(rel) {
		return rel, true, nil
	}
	if err := j.fetchRelease(ctx, up, info, repoID, dir); err != nil {
		return rows.Release{}, false, err
	}
	rel, found, err = j.Store.Release(ctx, repoID, dir)
	if err != nil || !found || !usable(rel) {
		return rows.Release{}, false, err
	}
	return rel, true, nil
}

// fetchRelease makes the remote engine fetch and store the release documents of a directory (its fill verifies them and records
// them). When the upstream answers 404 or 410 for both InRelease and Release of a dists/ directory the suite is recorded absent
// (Q-DEB-41). With keys and no InRelease, the pair Release and Release.gpg is verified here (R-DEB-019).
func (j *RemoteJobs) fetchRelease(ctx context.Context, up discover.Upstream, info repoInfo, repoID int64, dir string) error {
	_, found, err := j.document(ctx, up, info, dir, rows.DocInRelease)
	if err != nil || found {
		return err
	}
	doc, found, err := j.document(ctx, up, info, dir, rows.DocRelease)
	if err != nil {
		return err
	}
	if !found {
		if strings.HasPrefix(dir, "dists/") {
			return j.Store.RecordAbsent(ctx, repoID, dir)
		}
		return nil
	}
	return j.verifyPair(ctx, up, info, repoID, dir, doc)
}

// verifyPair verifies a Release with its Release.gpg against the keys and records it verified. It does nothing for a remote without
// keys, whose Release the fill recorded.
func (j *RemoteJobs) verifyPair(ctx context.Context, up discover.Upstream, info repoInfo, repoID int64, dir string, doc []byte) error {
	certs, err := info.certs()
	if err != nil || len(certs) == 0 {
		return err
	}
	sig, found, err := j.document(ctx, up, info, dir, "Release.gpg")
	if err != nil || !found {
		return err
	}
	signer, err := openpgp.VerifyDetached(doc, sig, certs, j.now(), openpgp.Limits{})
	if err != nil {
		j.signatureFailed(ctx, info, dir, openpgp.Reason(err))
		return nil
	}
	rel, err := release.Parse(doc)
	if err != nil {
		return nil //nolint:nilerr // the fill refused a Release that does not parse; nothing is recorded for it
	}
	_, err = j.Store.RecordVerified(ctx, rel.Record(repoID, dir, rows.DocRelease, sha256.Sum256(doc), signer, true))
	return err
}

// parseIndex parses one index into rows; parsed says whether it replaced or removed them.
func (j *RemoteJobs) parseIndex(ctx context.Context, up discover.Upstream, info repoInfo, a ParseArgs) (parsed bool, err error) {
	rel, ok, err := j.usableRelease(ctx, up, info, a.RepoID, a.Dir)
	if err != nil || !ok {
		return false, err
	}
	files, err := j.Store.Files(ctx, a.RepoID, a.Dir)
	if err != nil {
		return false, err
	}
	indexes := rows.ParsedIndexes(files)
	i := slices.IndexFunc(indexes, func(r rows.IndexRef) bool { return r.Path == a.Path })
	if i < 0 {
		// The release does not list the index any more: its rows go.
		if err := j.dropIndex(ctx, a); err != nil {
			return false, err
		}
		return true, nil
	}
	ref := indexes[i]
	var have []byte
	if err := j.Store.remoteStore.read(ctx, nil, func(qs *q.Queries) error {
		var err error
		have, err = qs.DebRemoteIndexSha(ctx, q.DebRemoteIndexShaParams{RepoID: a.RepoID, Dir: a.Dir, Path: a.Path})
		if postgres.IsNoRows(err) {
			have, err = nil, nil
		}
		return err
	}); err != nil {
		return false, err
	}
	if sum32(have) == ref.SHA256 && len(have) == 32 {
		return false, nil
	}
	body, err := j.fetchIndex(ctx, up, rel, a.Dir, ref)
	if err != nil {
		return false, err
	}
	if sha256.Sum256(body) != ref.SHA256 {
		return false, errors.New("the index the upstream served is not the file its release names; the next attempt reads the release again")
	}
	if err := j.replaceRows(ctx, a, ref, body); err != nil {
		return false, err
	}
	return true, nil
}

func (j *RemoteJobs) dropIndex(ctx context.Context, a ParseArgs) error {
	return j.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if err := lockDir(ctx, tx, a.RepoID, a.Dir); err != nil {
			return err
		}
		return qs.DebRemoteDeleteIndex(ctx, q.DebRemoteDeleteIndexParams{RepoID: a.RepoID, Dir: a.Dir, Path: a.Path})
	})
}

// fetchIndex reads the full index the release names: by its hash when the archive serves by-hash (byHashPath), else at its plain path
// (Q-REPO-272). A by-hash file is an artifact, which a remote that passes artifacts through does not fetch in the background
// (not_applicable, R-REPO-044): it reads the index at its plain path, a document such a remote keeps (Q-DEB-168).
func (j *RemoteJobs) fetchIndex(ctx context.Context, up discover.Upstream, rel rows.Release, dir string, ref rows.IndexRef) ([]byte, error) {
	if p, ok := byHashPath(rel, dir, ref); ok {
		body, found, err := up.Artifact(ctx, p, maxIndexDownload)
		if e, pass := errs.As(err); pass && e.Code == errs.CodeNotApplicable {
			found, err = false, nil
		}
		if err != nil {
			return nil, err
		}
		if found && body == nil {
			return nil, jobs.Permanent(errors.New("the index is larger than the limit of the parse"))
		}
		if found {
			return body, nil
		}
	}
	body, found, err := up.Document(ctx, join(dir, ref.File), "")
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("the upstream has no %s", join(dir, ref.File))
	}
	return body, nil
}

// byHashPath is the path the parse reads an index at by its hash: by-hash/SHA256/<hex> beside the file, in a release directory below
// dists/ or a flat directory whose release says Acquire-By-Hash (formats/debian.md Q-DEB-162). ok is false without it.
func byHashPath(rel rows.Release, dir string, ref rows.IndexRef) (string, bool) {
	if !rel.ByHash {
		return "", false
	}
	if sub := path.Dir(ref.File); sub != "." { // a file at the top of the directory adds no "." segment, which no path may hold (R-ARCH-005)
		dir = join(dir, sub)
	}
	return join(dir, "by-hash/SHA256/"+hex.EncodeToString(ref.SHA256[:])), true
}

var (
	packageRE = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]+$`)
	versionRE = regexp.MustCompile(`^[0-9A-Za-z][A-Za-z0-9.+~:-]*$`)
	archRE    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

// errTooMany is the failure of an index with more paragraphs than the bound; the earlier rows stay.
var errTooMany = jobs.Permanent(errors.New("too_many_entries: the index has more than 1,000,000 paragraphs"))

// batch collects the rows of one insert.
type batch struct {
	arg q.DebRemoteInsertEntriesParams
	n   int
}

func (b *batch) add(pkg, version, arch, p string, sum [32]byte, size int64) {
	b.addFacts(pkg, version, arch, p, sum, size, entryFacts{})
}

// entryFacts are what the upstream catalogue searches of a binary row (R-DEB-036): its Provides, its short description, its
// Description-md5, and the long description its record carries inline, if any (Q-CUR-269); and its Source field as written, by which
// the vulnerability scanning matches the package (Q-DEB-149).
type entryFacts struct {
	provides, description, md5, long, source string
}

func (b *batch) addFacts(pkg, version, arch, p string, sum [32]byte, size int64, f entryFacts) {
	b.arg.Sources = append(b.arg.Sources, f.source)
	b.arg.Provides = append(b.arg.Provides, f.provides)
	b.arg.Descriptions = append(b.arg.Descriptions, f.description)
	b.arg.DescriptionMd5s = append(b.arg.DescriptionMd5s, f.md5)
	b.arg.Packages = append(b.arg.Packages, pkg)
	b.arg.Versions = append(b.arg.Versions, version)
	b.arg.Architectures = append(b.arg.Architectures, arch)
	b.arg.Paths = append(b.arg.Paths, p)
	b.arg.Sha256s = append(b.arg.Sha256s, slices.Clone(sum[:]))
	b.arg.Sizes = append(b.arg.Sizes, size)
	b.n++
}

// replaceRows parses the index and replaces the rows of its path in one transaction. A bound that is crossed or a paragraph that does
// not read fails the run and the transaction rolls back, so the earlier rows stay (R-DEB-023).
func (j *RemoteJobs) replaceRows(ctx context.Context, a ParseArgs, ref rows.IndexRef, body []byte) error {
	return j.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if err := lockDir(ctx, tx, a.RepoID, a.Dir); err != nil {
			return err
		}
		if err := qs.DebRemoteDeleteEntries(ctx, q.DebRemoteDeleteEntriesParams{RepoID: a.RepoID, Dir: a.Dir, Path: a.Path}); err != nil {
			return err
		}
		if err := qs.DebRemoteDeleteDescriptions(ctx, q.DebRemoteDeleteDescriptionsParams{RepoID: a.RepoID, Dir: a.Dir, Path: a.Path}); err != nil {
			return err
		}
		// The index row first: the entries reference it.
		if err := qs.DebRemoteUpsertIndex(ctx, q.DebRemoteUpsertIndexParams{
			RepoID: a.RepoID, Dir: a.Dir, Path: a.Path, Sha256: ref.SHA256[:], Entries: 0, Skipped: 0,
		}); err != nil {
			return err
		}
		r, err := decompress(ref.File, body)
		if err != nil {
			return jobs.Permanent(err)
		}
		entries, skipped := 0, 0
		flush := func(b *batch) error {
			if b.n == 0 {
				return nil
			}
			b.arg.RepoID, b.arg.Dir, b.arg.IndexPath = a.RepoID, a.Dir, a.Path
			err := qs.DebRemoteInsertEntries(ctx, b.arg)
			*b = batch{}
			return err
		}
		var b batch
		// The long descriptions of the index (R-DEB-036, Q-CUR-269): an English translation's, or those a Packages record carries inline.
		var d descriptions
		flushDescriptions := func() error {
			if d.pending() == 0 {
				return nil
			}
			md5s, texts := d.taken()
			return qs.DebRemoteInsertDescriptions(ctx, q.DebRemoteInsertDescriptionsParams{
				RepoID: a.RepoID, Dir: a.Dir, IndexPath: a.Path, Md5s: md5s, Texts: texts,
			})
		}
		sources, translation := rows.IsSources(a.Path), rows.IsTranslation(a.Path)
		limit := maxIndexParagraphs
		if j.MaxParagraphs > 0 {
			limit = j.MaxParagraphs
		}
		cr := control.NewReader(r, false)
		for paragraphs := 0; ; paragraphs++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			p, err := cr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return jobs.Permanent(fmt.Errorf("the index does not read: %w", err))
			}
			if paragraphs >= limit {
				return errTooMany
			}
			n := 0
			switch {
			case translation:
				if translationEntry(p, &d) {
					n = 1
				}
			case sources:
				n = sourceEntries(p, &b)
			default:
				n = binaryEntryWith(p, &b, &d)
			}
			if n == 0 {
				skipped++
			}
			entries += n
			if b.n >= insertBatch {
				if err := flush(&b); err != nil {
					return err
				}
			}
			if d.pending() >= insertBatch {
				if err := flushDescriptions(); err != nil {
					return err
				}
			}
		}
		if err := flush(&b); err != nil {
			return err
		}
		if err := flushDescriptions(); err != nil {
			return err
		}
		if d.full {
			j.log().Warn("an index holds more long descriptions than the parse keeps; the rest are not searched",
				"repository_id", a.RepoID, "dir", a.Dir, "index", a.Path, "bound_bytes", maxDescriptionsBytes)
		}
		// The files the remote cached before this parse get the record a fill writes when the rows exist (R-DEB-025, Q-DEB-13); the lock
		// waits for the fills that run now, whose files the record then reads, and a later fill reads these rows.
		if !sources && !translation {
			if err := cluster.LockRepositoryKey(ctx, tx, cluster.LockDebRemoteCoordinates, a.RepoID, true); err != nil {
				return err
			}
			recorded, err := qs.DebRecordParsedCoordinates(ctx, q.DebRecordParsedCoordinatesParams{RepoID: a.RepoID, Dir: a.Dir, IndexPath: a.Path})
			if err != nil {
				return err
			}
			if recorded > 0 {
				if err := enqueueVulnRescan(ctx, tx, qs, a.RepoID); err != nil {
					return err
				}
			}
		}
		return qs.DebRemoteUpsertIndex(ctx, q.DebRemoteUpsertIndexParams{
			RepoID: a.RepoID, Dir: a.Dir, Path: a.Path, Sha256: ref.SHA256[:], Entries: int32(min(entries, 1<<31-1)), //nolint:gosec // bounded above
			Skipped: int32(min(skipped, 1<<31-1)), //nolint:gosec // bounded above
		})
	})
}

// enqueueVulnRescan queues the vulnerability scanning's rescan of the repository after a parse recorded the suites of files it had
// cached before (formats/debian.md Q-DEB-149): the fill evaluated such a file while no suite named the release its advisories are
// matched in. The rescan coalesces, so the parses of one refresh queue one.
func enqueueVulnRescan(ctx context.Context, tx meta.Tx, qs *q.Queries, repoID int64) error {
	name, err := qs.DebRemoteRepositoryName(ctx, repoID)
	if err != nil {
		return err
	}
	_, err = jobs.EnqueueTx(ctx, tx, vuln.RescanKindSpec(), jobs.EnqueueSpec{
		Kind: vuln.KindRescan, Args: vuln.RescanArgs{Repository: name, RepositoryID: repoID}, DedupKey: vuln.RescanKey(repoID),
		TargetKind: "repository", TargetKey: name,
	})
	return err
}

// decompress opens an index by the suffix of its file name, under the bound of 1 GiB decompressed (R-DEB-034).
func decompress(file string, body []byte) (io.Reader, error) {
	br := bytes.NewReader(body)
	switch {
	case strings.HasSuffix(file, ".xz"):
		return untrusted.NewXZReaderMax(br, maxIndexUncompressed)
	case strings.HasSuffix(file, ".gz"):
		zr, err := gzip.NewReader(br)
		if err != nil {
			return nil, fmt.Errorf("the index is not a gzip stream: %w", err)
		}
		return untrusted.Limit(zr, maxIndexUncompressed), nil
	case strings.HasSuffix(file, ".bz2"):
		return untrusted.Limit(bzip2.NewReader(br), maxIndexUncompressed), nil
	case strings.HasSuffix(file, ".zst"):
		return untrusted.NewZstdReaderMax(br, maxIndexUncompressed)
	}
	return untrusted.Limit(br, maxIndexUncompressed), nil
}

// cleanFilename admits the Filename of an entry: relative to the archive root, without an empty, "." or ".." segment after a leading
// "./", and without a control character (R-DEB-034) or a bidirectional control, which would list the file in another order than its
// name has and which no client's path may hold (R-ARCH-005).
func cleanFilename(f string) (string, bool) {
	f = strings.TrimPrefix(f, "./")
	if f == "" || strings.HasPrefix(f, "/") || len(f) > 1024 {
		return "", false
	}
	for seg := range strings.SplitSeq(f, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", false
		}
	}
	for _, r := range f {
		if r < 0x20 || r == 0x7f || bidi.IsControl(r) {
			return "", false
		}
	}
	return f, true
}

// binaryEntry reads a paragraph of a Packages index: one entry for its Filename, none when a required field is missing or breaks its
// rule (the paragraph is then skipped and counted, R-DEB-023).
func binaryEntry(p control.Paragraph, b *batch) int { return binaryEntryWith(p, b, nil) }

// binaryEntryWith is binaryEntry that also keeps the long description a record carries inline in d; nil keeps none.
func binaryEntryWith(p control.Paragraph, b *batch, d *descriptions) int {
	pkg, version, arch := p.Value("Package"), p.Value("Version"), p.Value("Architecture")
	file, ok := cleanFilename(p.Value("Filename"))
	size, serr := strconv.ParseInt(strings.TrimSpace(p.Value("Size")), 10, 64)
	sum, derr := hex.DecodeString(strings.TrimSpace(p.Value("SHA256")))
	if !ok || serr != nil || size < 0 || derr != nil || len(sum) != 32 ||
		!packageRE.MatchString(pkg) || !versionRE.MatchString(version) || !archRE.MatchString(arch) {
		return 0
	}
	f := factsOf(p)
	b.addFacts(pkg, version, arch, file, sum32(sum), size, f)
	if d != nil && f.long != "" {
		d.add(f.md5, f.long)
	}
	return 1
}

// md5RE is a Description-md5 as apt writes it.
var md5RE = regexp.MustCompile(`^[0-9a-f]{32}$`)

// factsOf reads the catalogue's facts of a binary paragraph: the Provides as written (at most 8 KiB), the first line of the Description cut
// at 1,000 characters, the Description-md5 that names its long description in a Translation file (Q-CUR-16), and the long description
// the Description carries inline (Q-CUR-269), which a record without a Description-md5 is then named by as apt names it.
func factsOf(p control.Paragraph) entryFacts {
	f := entryFacts{provides: strings.TrimSpace(p.Value("Provides"))}
	if len(f.provides) > 8192 {
		f.provides = ""
	}
	value := p.Value("Description")
	short, _, _ := strings.Cut(value, "\n")
	f.description = cutRunes(strings.TrimSpace(short), 1000)
	if sum, long, inline := longDescription(value); inline {
		f.md5, f.long = sum, long
	}
	if m := strings.ToLower(strings.TrimSpace(p.Value("Description-md5"))); md5RE.MatchString(m) {
		f.md5 = m
	}
	// The source package and its version ("openssl (3.0.11-1)"): a name outside the grammar, or a field longer than a name and a version
	// can be, is not kept, and the package then stands for itself.
	if s := strings.TrimSpace(p.Value("Source")); len(s) <= 300 && packageRE.MatchString(strings.SplitN(s, " ", 2)[0]) {
		f.source = s
	}
	return f
}

// cutRunes keeps at most n runes of s, valid UTF-8 only.
func cutRunes(s string, n int) string {
	s = strings.ToValidUTF8(s, "")
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

// sourceEntries reads a paragraph of a Sources index: one entry for each file of Checksums-Sha256, below its Directory.
func sourceEntries(p control.Paragraph, b *batch) int {
	pkg, version, dir := p.Value("Package"), p.Value("Version"), strings.Trim(p.Value("Directory"), "/")
	if !packageRE.MatchString(pkg) || !versionRE.MatchString(version) {
		return 0
	}
	n := 0
	for line := range strings.SplitSeq(p.Value("Checksums-Sha256"), "\n") {
		f := strings.Fields(line)
		if len(f) != 3 {
			continue
		}
		sum, err := hex.DecodeString(f[0])
		size, serr := strconv.ParseInt(f[1], 10, 64)
		name := f[2]
		if dir != "" {
			name = dir + "/" + name
		}
		file, ok := cleanFilename(name)
		if err != nil || len(sum) != 32 || serr != nil || size < 0 || !ok {
			continue
		}
		b.add(pkg, version, "source", file, sum32(sum), size)
		n++
	}
	return n
}
