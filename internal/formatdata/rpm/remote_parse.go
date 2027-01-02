package rpm

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha1" //nolint:gosec // an older upstream's checksums are SHA-1
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"log/slog"
	"path"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/workmem"
)

// RemoteParseJobKind reads the primary of every root of a remote whose rows are not of its stored repomd.xml into rpm_remote_packages
// (R-RPM-016, Q-RPM-21, Q-RPM-57): queue index, coalesce, key parse:<repository id>. Its handler is [RemoteParse.Run], the runtime the indexer of the replica holds (Indexer.Remote).
const RemoteParseJobKind = "rpm-remote-parse"

// The bounds of a parse (R-RPM-016, Q-RPM-38): the compressed primary is held in memory and read decompressed within
// repodata.DefaultLimits. A batch of rows is one statement.
const (
	remoteParseTimeout = 10 * time.Minute
	packageBatch       = 1000
)

// Background gives a job the upstream of one remote repository for one run (Host.BackgroundUpstream, Q-REPO-272).
type Background interface {
	Upstream(ctx context.Context, repoID int64, jobID string) (discover.Upstream, error)
}

// Remover removes files in the transaction of the caller; *items.Store implements it.
type Remover interface {
	RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error
}

// RemoteParse is the runtime of the job rpm-remote-parse. The format's parts come from the composition root: Fetch takes a root's
// snapshot through an upstream as a request does (internal/formats/rpm FetchRoot), Read reads a file of the tree through the remote
// engine (ReadRootFile).
type RemoteParse struct {
	Store      *Store
	Background Background
	// Fills is Background for the parse alone, which the shadowing check queues too: a remote that a change enables is read by it while
	// it is stored disabled (Host.CheckFillUpstream, Q-REPO-142090).
	Fills Background
	Fetch func(ctx context.Context, up discover.Upstream, repoID int64, root string) error
	Read  func(ctx context.Context, up discover.Upstream, path string, max int64) ([]byte, bool, error)
	// Items removes the stored packages a parse finds different from its rows; asked when a run needs it, because the item store is
	// built after the jobs are registered.
	Items func() Remover
	Log   *slog.Logger
}

// systemParse is the actor of the removals a parse makes.
var systemParse = audit.Actor{Kind: "system", Name: "removal"}

// errStale is a parse whose root's snapshot changed while it ran: the next run parses the new one.
var errStale = errors.New("rpm: the root's snapshot changed during the parse")

func (p *RemoteParse) log() *slog.Logger {
	if p.Log != nil {
		return p.Log
	}
	return slog.New(slog.DiscardHandler)
}

// fetched are the roots the run may fetch: Fetch, then what Renew names besides.
func (a RemoteParseArgs) fetched() []string {
	return append(slices.Clone(a.Fetch), slices.DeleteFunc(slices.Clone(a.Renew), func(r string) bool { return slices.Contains(a.Fetch, r) })...)
}

// Run is the handler of the job: it takes the snapshots of the roots it is asked to fetch that have none and of those it is asked to renew, then parses every root whose
// rows are not of its snapshot, and removes the package files the remote stored before its rows named them whose bytes the rows refuse.
// A root whose primary cannot be read keeps its previous rows and fails the run, which the queue retries.
func (p *RemoteParse) Run(ctx context.Context, run *jobs.Run) error {
	var args RemoteParseArgs
	if err := json.Unmarshal(run.Args, &args); err != nil || args.RepoID == 0 {
		return jobs.Permanent(errs.E(errs.Invalid, errs.CodeInvalid, "The arguments of rpm-remote-parse do not read."))
	}
	ref, ok, err := p.repo(ctx, args.RepoID)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	up, err := p.Fills.Upstream(ctx, args.RepoID, run.ID)
	if err != nil {
		return err
	}
	for _, root := range args.fetched() {
		_, found, err := p.Store.RemoteRoot(ctx, nil, args.RepoID, root)
		if err != nil {
			return err
		} else if found && !slices.Contains(args.Renew, root) {
			continue
		}
		err = p.Fetch(ctx, up, args.RepoID, root)
		switch {
		case err == nil:
		case errs.IsUpstreamNotFound(err) && !found:
			// The upstream does not serve the root: recorded, so that the lookup does not ask for it again at once (Q-RPM-70). An offline
			// remote's miss is no such answer: recorded, it would outlive the offline mode and hide what the upstream lists (Q-RPM-202).
			if err := p.Store.MarkRemoteRootAbsent(ctx, args.RepoID, up.Base().String(), root, errs.AskedAt(err)); err != nil {
				return err
			}
		default:
			p.log().InfoContext(ctx, "rpm remote: a root of the shadowing scope is not read", "repo_id", args.RepoID, "root", root, "error", err)
		}
	}
	var todo []q.RpmRemoteUnparsedRow
	if err := p.Store.run(ctx, nil, func(qs *q.Queries) (err error) {
		todo, err = qs.RpmRemoteUnparsed(ctx, args.RepoID)
		return err
	}); err != nil {
		return err
	}
	var failed error
	parsed, packages := 0, 0
	for _, r := range todo {
		n, err := p.parseRoot(ctx, up, ref, r)
		switch {
		case errors.Is(err, errStale):
		case err != nil:
			p.log().WarnContext(ctx, "rpm remote: the primary of a root is not read", "repo_id", args.RepoID, "root", r.Root, "error", err)
			failed = errors.Join(failed, err)
		default:
			parsed++
			packages += n
		}
	}
	for _, root := range args.Check {
		// A read of the index parsed the root in its own run (ReadRemoteRoot): its stored files are held to the rows here, where the
		// item store is at hand.
		if slices.ContainsFunc(todo, func(r q.RpmRemoteUnparsedRow) bool { return r.Root == root }) {
			continue
		}
		if err := p.removeMismatches(ctx, ref, root); err != nil {
			failed = errors.Join(failed, err)
		}
	}
	_ = run.SetResult(map[string]int{"roots": parsed, "packages": packages}) //nolint:errcheck // the result is a report, not the outcome
	return failed
}

// repo reads the repository of a run; ok is false for one that is gone or no rpm remote any more.
func (p *RemoteParse) repo(ctx context.Context, repoID int64) (items.RepoRef, bool, error) {
	var rs []q.RpmRemoteRepoRow
	if err := p.Store.run(ctx, nil, func(qs *q.Queries) (err error) {
		rs, err = qs.RpmRemoteRepo(ctx, repoID)
		return err
	}); err != nil {
		return items.RepoRef{}, false, err
	}
	if len(rs) == 0 || rs[0].Class != "remote" || rs[0].Format != "rpm" {
		return items.RepoRef{}, false, nil
	}
	return items.RepoRef{ID: repoID, Name: qname.Repo{Project: rs[0].Project, Key: rs[0].Key}, Class: "remote", Format: "rpm"}, true, nil
}

// parseRoot reads the primary the root's snapshot names into the root's rows (parsePrimary), then removes the stored packages of the root
// whose bytes the rows refuse. It returns the number of rows.
func (p *RemoteParse) parseRoot(ctx context.Context, up discover.Upstream, ref items.RepoRef, r q.RpmRemoteUnparsedRow) (int, error) {
	n, _, err := p.Store.parsePrimary(ctx, up, p.Read, ref.ID, r)
	if err != nil {
		return 0, err
	}
	return n, p.removeMismatches(ctx, ref, r.Root)
}

// RootReader reads a file of a remote's tree through an upstream as a request does (internal/formats/rpm ReadRootFile): found is false
// when the upstream does not have it; a file above max answers a nil body.
type RootReader = func(ctx context.Context, up discover.Upstream, path string, max int64) ([]byte, bool, error)

// parsePrimary reads the primary the root's snapshot names through up into the root's rows, in one transaction that replaces them, and
// records the snapshot as parsed while it is still the root's. A package that does not read has no row, is counted in the log
// (Q-RPM-9710) and leaves its name with the root. It returns the number of rows and the compressed primary's size.
func (s *Store) parsePrimary(ctx context.Context, up discover.Upstream, read RootReader, repoID int64, r q.RpmRemoteUnparsedRow) (int, int64, error) {
	md, err := repodata.ReadRepoMD(r.Repomd, untrusted.Limits{})
	if err != nil {
		return 0, 0, err
	}
	prim, body, err := readPrimary(ctx, up, read, r.Root, md)
	if err != nil {
		return 0, 0, err
	}
	plain, err := repodata.Decompress(ctx, bytes.NewReader(body), prim.Location, repodata.DefaultLimits().Bytes)
	if err != nil {
		return 0, 0, err
	}
	size := int64(len(body))
	batch, unread, err := primaryRows(untrusted.WithContext(ctx, plain), r.Root)
	if err != nil {
		return 0, 0, cmp.Or(ctx.Err(), err) // a list whose read ended with the run is not malformed
	}
	workmem.Last(ctx).Release() // the file is read; the rows hold none of it
	if err := s.putRemotePackages(ctx, repoID, r, batch, &unread); err != nil {
		return 0, 0, err
	}
	if unread.Count > 0 {
		observability.LoggerFrom(ctx).Warn("an upstream's primary has packages Quader does not read: they are not listed, the others are",
			"repo_id", repoID, "root", r.Root, "packages", unread.Count, "first", unread.First.Error())
	}
	return len(batch), size, nil
}

// primaryRows are the rows of the packages a root's decompressed primary lists, and those that have none counted: a package that does
// not read, and one [remoteRow] refuses.
func primaryRows(plain io.Reader, root string) ([]rows.RemotePackage, repodata.Unread, error) {
	var batch []rows.RemotePackage
	var unread repodata.Unread
	_, err := repodata.ReadPrimary(plain, repodata.DefaultLimits(), unread.Add, func(pr repodata.PackageRow) error {
		if row, err := remoteRow(root, pr); err == nil {
			batch = append(batch, row)
		} else {
			unread.Add([]string{pr.Name}, fmt.Errorf("%s in %s: %w", pr.Name, rootName(root), err))
		}
		return nil
	})
	return batch, unread, err
}

// readPrimary reads the primary a root's repomd.xml names, compressed: the first of its forms the remote has, so that an offline remote
// whose clients fetched the zchunk form alone is parsed from it (Q-RPM-214).
func readPrimary(ctx context.Context, up discover.Upstream, read RootReader, root string, md *repodata.UpstreamRepoMD) (repodata.UpstreamData, []byte, error) {
	missing := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The repomd.xml of "+rootName(root)+" names no primary.")
	for i, d := range md.Lists(repodata.Primary) {
		body, err := readList(ctx, up, read, under(root, d.Location), d)
		if !errors.Is(err, errNoList) && errs.KindOf(err) != errs.NotFound {
			return d, body, err
		}
		if i == 0 {
			missing = errs.Wrap(err, "")
		}
	}
	return repodata.UpstreamData{}, nil, missing
}

// errNoList is under the error of a list the upstream does not have.
var errNoList = errors.New("rpm: the upstream does not have the list")

// readList reads the list d names at loc, compressed, held to its checksum.
func readList(ctx context.Context, up discover.Upstream, read RootReader, loc string, d repodata.UpstreamData) ([]byte, error) {
	lim := repodata.DefaultLimits()
	body, found, err := read(ctx, up, loc, lim.FileBytes)
	switch {
	case err != nil:
		return nil, err
	case !found:
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream has no "+loc+", which its repomd.xml names.", errs.WithCause(errNoList))
	case body == nil:
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, fmt.Sprintf("The upstream's %s is larger than %d bytes.", loc, lim.FileBytes),
			errs.WithBound(errs.BoundUpstreamDocumentBytes, lim.FileBytes, max(d.Size, lim.FileBytes+1)))
	case !matches(body, d.ChecksumType, d.Checksum):
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "The upstream's "+loc+" is not the file its repomd.xml names.")
	}
	return body, nil
}

// ReadRemoteRoot is the parse of a read of the index of one root (remote-curation.md Q-CUR-297, the run of a queue row that names the
// root): the primary of the root's stored snapshot, read through up, the row's upstream, whose fetches the queue charges to the person
// who started it as a client's dnf makecache would be, and parsed in the run, so that the row ends when the lookup finds the root's
// packages. parsed is false when the rows are of the snapshot already, and the root's stored packages whose bytes the rows refuse are
// left to the job rpm-remote-parse, which holds the item store (RemoteParseArgs.Check).
func (s *Store) ReadRemoteRoot(ctx context.Context, up discover.Upstream, repoID int64, root string, read RootReader) (parsed bool, size int64, err error) {
	var todo []q.RpmRemoteUnparsedRow
	if err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		todo, err = qs.RpmRemoteUnparsed(ctx, repoID)
		return err
	}); err != nil {
		return false, 0, err
	}
	i := slices.IndexFunc(todo, func(r q.RpmRemoteUnparsedRow) bool { return r.Root == root })
	if i < 0 {
		return false, 0, nil
	}
	if _, size, err = s.parsePrimary(ctx, up, read, repoID, todo[i]); errors.Is(err, errStale) {
		// The snapshot changed while the run read it: the job the change enqueued parses the new one.
		return false, 0, nil
	} else if err != nil {
		return false, 0, err
	}
	var mismatched []string
	if err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		mismatched, err = qs.RpmRemoteStoredMismatches(ctx, q.RpmRemoteStoredMismatchesParams{RepoID: repoID, Root: root})
		return err
	}); err != nil {
		return true, size, err
	}
	if len(mismatched) > 0 {
		return true, size, s.runTx(ctx, nil, func(tx meta.Tx, _ *q.Queries) error {
			return s.enqueueParseArgs(ctx, tx, RemoteParseArgs{RepoID: repoID, Check: []string{root}})
		})
	}
	return true, size, nil
}

// remoteRow is the row of a package of a root's primary. The error says why a package has none: the remote cannot hold it to its checksum,
// one of another type than SHA-1, SHA-256 and SHA-512, or its path below the repository passes the bounds of a path, so that no request
// can name it.
func remoteRow(root string, pr repodata.PackageRow) (rows.RemotePackage, error) {
	typ := pr.ChecksumType
	if typ == "sha" {
		typ = "sha1"
	}
	sum, err := hex.DecodeString(pr.Checksum)
	if err != nil {
		return rows.RemotePackage{}, errors.New("its checksum is no hexadecimal number")
	}
	switch {
	case typ == "sha1" && len(sum) == sha1.Size, typ == "sha256" && len(sum) == sha256.Size, typ == "sha512" && len(sum) == sha512.Size:
	default:
		return rows.RemotePackage{}, fmt.Errorf("its checksum is of the type %s, which a remote cannot hold a file to", pr.ChecksumType)
	}
	p := under(root, path.Clean(pr.Location))
	if !rows.PathFits(p) {
		return rows.RemotePackage{}, fmt.Errorf("its path is longer than %d bytes or lies in more than %d directories", rows.MaxPathBytes, rows.MaxDirs)
	}
	return rows.RemotePackage{
		Root: root, Path: p, Name: pr.Name, EVR: pr.EVR.String(), Arch: pr.Arch, Size: pr.Size, ChecksumType: typ, Checksum: sum,
	}, nil
}

// putRemotePackages replaces the rows of the root of and the names of the packages left out of them, and records both as of its snapshot
// and for its time, in one transaction; errStale when the root's snapshot changed meanwhile, which leaves the previous ones.
func (s *Store) putRemotePackages(ctx context.Context, repoID int64, of q.RpmRemoteUnparsedRow, ps []rows.RemotePackage, left *repodata.Unread) error {
	root := of.Root
	return s.run(ctx, nil, func(qs *q.Queries) error {
		if err := qs.RpmRemoteDropPackages(ctx, q.RpmRemoteDropPackagesParams{RepoID: repoID, Root: root}); err != nil {
			return err
		}
		for rest := ps; len(rest) > 0; {
			n := min(len(rest), packageBatch)
			b := q.RpmRemotePutPackagesParams{
				RepoID: repoID, Root: root, Paths: make([]string, n), Names: make([]string, n), Evrs: make([]string, n), Archs: make([]string, n),
				Sizes: make([]int64, n), ChecksumTypes: make([]string, n), Checksums: make([][]byte, n),
			}
			for i, r := range rest[:n] {
				b.Paths[i], b.Names[i], b.Evrs[i], b.Archs[i], b.Sizes[i] = r.Path, r.Name, r.EVR, r.Arch, r.Size
				b.ChecksumTypes[i], b.Checksums[i] = r.ChecksumType, r.Checksum
			}
			if err := qs.RpmRemotePutPackages(ctx, b); err != nil {
				return err
			}
			rest = rest[n:]
		}
		n, err := qs.RpmRemoteParsed(ctx, q.RpmRemoteParsedParams{
			RepomdSha256: of.RepomdSha256, Packages: lim(len(ps)), LeftOut: orEmpty(left.Names()), LeftOutMore: left.More(), ReadUs: of.ReadUs, RepoID: repoID, Root: root,
		})
		if err == nil && n == 0 {
			return errStale
		}
		return err
	})
}

// removeMismatches removes the package files of a root the remote stored whose SHA-256 is not the one the root's rows name: a file
// fetched before the rows existed, which the fill could not hold to them (R-RPM-016). The next request fetches it again and is held to
// the rows.
func (p *RemoteParse) removeMismatches(ctx context.Context, ref items.RepoRef, root string) error {
	var paths []string
	if err := p.Store.run(ctx, nil, func(qs *q.Queries) (err error) {
		paths, err = qs.RpmRemoteStoredMismatches(ctx, q.RpmRemoteStoredMismatchesParams{RepoID: ref.ID, Root: root})
		return err
	}); err != nil || len(paths) == 0 {
		return err
	}
	var rm Remover
	if p.Items != nil {
		rm = p.Items()
	}
	if rm == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "rpm: the parse has no item store to remove the files its rows refuse")
	}
	p.log().WarnContext(ctx, "rpm remote: stored packages differ from the upstream's primary and are removed",
		"repo_id", ref.ID, "root", root, "paths", paths)
	return p.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
		return rm.RemoveIn(ctx, tx, items.RemoveSpec{Repo: ref, Paths: paths, Actor: systemParse})
	})
}

// remoteParseKind declares rpm-remote-parse: a format's data port enqueues it, also over the queue of a restore's replay, which writes only declared kinds
// (jobs.DeclaredQueue, Q-ARCH-1513). Only a new snapshot of the upstream queues it again, so it waits for the object store (Q-STOR-15330).
var remoteParseKind = jobs.DeclareKind(RemoteParseJobKind, jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: 5, Timeout: remoteParseTimeout, Waits: indexjob.WaitsForStore})

// remoteParseHandler is the handler of rpm-remote-parse, whose runtime is the indexer's (Indexer.Remote).
func remoteParseHandler(indexer func() *Indexer) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var x *RemoteParse
		if indexer != nil {
			if ix := indexer(); ix != nil {
				x = ix.Remote
			}
		}
		if x == nil {
			return jobs.Permanent(errNoParser)
		}
		return x.Run(ctx, run)
	}
}

var errNoParser = errors.New("rpm: this process parses no remote's metadata")

// under is the path of a file below a root.
func under(root, rel string) string {
	if root == "" {
		return rel
	}
	return root + "/" + rel
}

// rootName names a root in a sentence.
func rootName(root string) string {
	if root == "" {
		return "the top of the tree"
	}
	return root
}

// matches reports whether body has the checksum of the type repomd.xml names.
func matches(body []byte, typ, sum string) bool {
	var h hash.Hash
	switch typ {
	case "sha", "sha1":
		h = sha1.New() //nolint:gosec // an older upstream's checksums are SHA-1
	case "sha224":
		h = sha256.New224()
	case "sha256":
		h = sha256.New()
	case "sha384":
		h = sha512.New384()
	case "sha512":
		h = sha512.New()
	default:
		return false
	}
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil)) == sum
}
