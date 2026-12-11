package sync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// Grype's vulnerability database (vulnerability-scanning.md R-VULN-057, ADR-372): one zstd archive of a SQLite file, published daily with a
// small JSON listing beside it, and not as an OCI artifact. It lies in a generic local repository of the installation, upstream/scanner-grype
// by default, as two files: the listing v6/latest.json and the archive v6/<name> it names. The task vuln-sync-grype-db fetches both from the
// publisher while vulnerabilities.images.database.url names it, checks the archive's SHA-256 against the listing and writes both into the
// repository; without the URL an operator uploads them (an installation without the internet). Either way the run then reads the listing
// from the repository, checks that the repository holds the archive it names with that digest, and records the digest on the row of the
// source grype as the database in use. The loaders of the scanner pods read the archive through the scan listener as Trivy's are read.

// GrypeListingPath is the listing in the database's repository, and GrypeDir the folder of the listing and the archives.
const (
	GrypeDir         = "v6"
	GrypeListingPath = GrypeDir + "/latest.json"
)

// maxGrypeListing bounds the listing: the publisher's is about 250 bytes.
const maxGrypeListing = 64 << 10

// grypeArchiveRE is the name of an archive the listing may name: one path segment of the publisher's characters ending in .tar.zst, so
// that the name decides no other folder of the repository and no other address of the publisher.
var grypeArchiveRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:+-]{0,200}\.tar\.zst$`)

// GrypeListing is the publisher's listing of the database, latest.json.
type GrypeListing struct {
	Status        string    `json:"status"`
	SchemaVersion string    `json:"schemaVersion"`
	Built         time.Time `json:"built"`
	Path          string    `json:"path"`
	Checksum      string    `json:"checksum"`
}

// Digest is the archive's digest, sha256:<64 hex>.
func (l GrypeListing) Digest() string { return l.Checksum }

// ParseGrypeListing decodes and checks a listing: the schema the release reads (v6), an archive name of one segment, a checksum of SHA-256.
// The listing is untrusted (the publisher's, or what an operator uploaded).
func ParseGrypeListing(body []byte) (GrypeListing, error) {
	var l GrypeListing
	if len(body) > maxGrypeListing {
		return l, fmt.Errorf("the listing is larger than %d bytes", maxGrypeListing)
	}
	if err := json.Unmarshal(body, &l); err != nil {
		return l, fmt.Errorf("the listing does not decode: %w", err)
	}
	switch {
	case !strings.HasPrefix(l.SchemaVersion, "v6."):
		return l, fmt.Errorf("the listing names the schema %q; this release reads v6", cutText(l.SchemaVersion, 40))
	case !grypeArchiveRE.MatchString(l.Path):
		return l, fmt.Errorf("the listing names the archive %q, which is no file name ending in .tar.zst", cutText(l.Path, 80))
	case !validSHA256Digest(l.Checksum):
		return l, fmt.Errorf("the listing names the checksum %q, which is no sha256:<64 hex>", cutText(l.Checksum, 80))
	case l.Built.IsZero():
		return l, errors.New("the listing names no build time")
	}
	l.Checksum = strings.ToLower(l.Checksum)
	return l, nil
}

func validSHA256Digest(s string) bool {
	h, ok := strings.CutPrefix(strings.ToLower(s), "sha256:")
	if !ok || len(h) != 64 {
		return false
	}
	_, err := hex.DecodeString(h)
	return err == nil
}

func cutText(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

// GrypeDatabase is the repository layer as the task reads and writes Grype's database's repository; internal/app implements it over the
// repository model and the item store.
type GrypeDatabase interface {
	// ResolveGrype resolves the repository for one run and checks what it must be: it exists, is a generic local repository and is not
	// disabled. A refusal wraps [ErrDatabaseRepositoryInvalid] or [ErrDatabaseRepositoryOff].
	ResolveGrype(ctx context.Context, repo string) (GrypeRepository, error)
}

// GrypeRepository is the database's repository for one run.
type GrypeRepository interface {
	// Stat resolves the file at path; nil without an error when the repository holds none.
	Stat(ctx context.Context, path string) (*MirrorItem, error)
	// Put stores body as the file at path through the item store, as the work of system:image-database, and only when its SHA-256 is
	// want: other content wraps [ErrGrypeDigestMismatch] and is not stored. limit bounds the body.
	Put(ctx context.Context, path string, body io.Reader, size, limit int64, want [32]byte) error
	// Prune removes the files directly in dir other than keep, through the item store, and answers how many went.
	Prune(ctx context.Context, dir string, keep []string) (int, error)
}

// ErrGrypeDigestMismatch is content whose SHA-256 is not the one the listing names.
var ErrGrypeDigestMismatch = errors.New("the archive's SHA-256 is not the listing's checksum")

// RunGrypeDB is the handler of vuln-sync-grype-db, as RunTrivyDB is Trivy's: a failing run records what ended it on the row of the source
// grype and leaves the database in use as it is. An installation that scans with Trivy skips it.
func (s *Service) RunGrypeDB(ctx context.Context, run Run) error {
	switch {
	case !s.o.Config.Enabled || !s.o.Config.Images.Enabled:
		return run.SetResult(map[string]string{"skipped": "the image scanning is off"})
	case s.o.Config.Images.Scanner.Tool != store.SourceGrype:
		return run.SetResult(map[string]string{"skipped": "the image scanning runs " + s.o.Config.Images.Scanner.Tool})
	}
	var at attempt
	res, err := guarded(ctx, s, store.SourceGrype, advisory.EcosystemOCI, kindFull, &at, func() (Result, error) {
		return s.syncGrype(ctx, &at)
	})
	if err != nil {
		if released(ctx) {
			return context.Cause(ctx)
		}
		if ctx.Err() != nil {
			s.recordEnd(ctx, store.SourceGrype, advisory.EcosystemOCI, kindFull, at.at, context.Cause(ctx))
			return context.Cause(ctx)
		}
		s.recordFailure(ctx, store.SourceGrype, advisory.EcosystemOCI, kindFull, at.at, err)
		return err
	}
	return run.SetResult(res)
}

func (s *Service) syncGrype(ctx context.Context, at *attempt) (Result, error) {
	res := Result{Ecosystem: advisory.EcosystemOCI, Kind: kindFull}
	if err := s.o.DB.InTx(ctx, func(tx metaTx) error {
		db, err := store.DBOf(tx)
		if err != nil {
			return err
		}
		if err := s.st.Ensure(ctx, db, store.SourceGrype, advisory.EcosystemOCI); err != nil {
			return err
		}
		at.at, err = s.st.Attempt(ctx, db, store.SourceGrype, advisory.EcosystemOCI)
		return err
	}); err != nil {
		return res, err
	}
	if s.o.GrypeDatabase == nil {
		return res, errors.New("the vulnerability database: this replica reads no repositories")
	}
	cfg := s.o.Config.Images.Database
	dctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	ref := cfg.Repository + " " + GrypeListingPath
	repo, err := s.o.GrypeDatabase.ResolveGrype(dctx, cfg.Repository)
	if err != nil {
		return res, databaseFailure(ref, err)
	}
	fetched := false
	if cfg.URL != "" {
		if fetched, err = s.fetchGrype(dctx, repo, cfg.URL, int64(cfg.MaxArchiveSize)); err != nil {
			return res, err
		}
	}
	listing, err := s.storedGrypeListing(dctx, repo, ref)
	if err != nil {
		return res, err
	}
	archive := GrypeDir + "/" + listing.Path
	item, err := repo.Stat(dctx, archive)
	if err != nil {
		return res, err
	}
	if item == nil {
		return res, problemf(errs.CodeDatabaseMissing, fmt.Sprintf("%s names %s, which the repository does not hold", ref, archive), nil)
	}
	if "sha256:"+hex.EncodeToString(item.SHA256[:]) != listing.Checksum {
		return res, problemf(errs.CodeArchiveDigestMismatch, fmt.Sprintf("%s: the repository's %s is not the listing's checksum %s", ref, archive, listing.Checksum), nil)
	}
	if limit := int64(cfg.MaxArchiveSize); item.Size > limit {
		return res, problemf(errs.CodeArchiveTooLarge, fmt.Sprintf("%s: the archive is %d bytes, vulnerabilities.images.database.max_archive_size is %d", ref, item.Size, limit), nil)
	}
	res, err = s.recordGrype(ctx, res, listing)
	if err != nil || !fetched {
		return res, err
	}
	// The run that wrote the repository removes the archives it wrote before (the listing names one); an operator's uploads are the
	// operator's to keep.
	n, perr := repo.Prune(ctx, GrypeDir, []string{GrypeListingPath, archive})
	res.Deleted = n
	if perr != nil {
		s.log.WarnContext(ctx, "the older archives of Grype's database were not removed", "removed", n, "error", perr)
		res.Note = "the older archives were not removed: " + perr.Error()
	}
	return res, nil
}

// fetchGrype fetches the publisher's listing and, when the repository does not hold the archive it names, the archive, and writes both
// into the repository: the archive first, checked against the listing's checksum while it is stored, then the listing. fetched says that
// the repository now holds the publisher's newest.
func (s *Service) fetchGrype(ctx context.Context, repo GrypeRepository, listingURL string, limit int64) (bool, error) {
	body, err := s.fetchSmall(ctx, listingURL, maxGrypeListing, "the listing of Grype's database")
	if err != nil {
		return false, err
	}
	listing, err := ParseGrypeListing(body)
	if err != nil {
		return false, problemf(errs.CodeUpstreamError, "the listing of Grype's database: "+err.Error(), nil)
	}
	want, _ := hex.DecodeString(strings.TrimPrefix(listing.Checksum, "sha256:"))
	var sum [32]byte
	copy(sum[:], want)
	archive := GrypeDir + "/" + listing.Path
	held, err := repo.Stat(ctx, archive)
	if err != nil {
		return false, err
	}
	if held == nil || held.SHA256 != sum {
		u, err := archiveURL(listingURL, listing.Path)
		if err != nil {
			return false, problemf(errs.CodeUpstreamError, "the listing of Grype's database: "+err.Error(), nil)
		}
		resp, err := s.get(ctx, u)
		if err != nil {
			return false, err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return false, unexpected("the archive of Grype's database", resp.StatusCode)
		}
		if resp.ContentLength > limit {
			return false, problemf(errs.CodeArchiveTooLarge, fmt.Sprintf("the archive of Grype's database is %d bytes, vulnerabilities.images.database.max_archive_size is %d", resp.ContentLength, limit), nil)
		}
		if err := repo.Put(ctx, archive, resp.Body, resp.ContentLength, limit, sum); err != nil {
			return false, grypePutFailure(ctx, s, archive, err)
		}
	}
	listingSum := sha256.Sum256(body)
	if cur, err := repo.Stat(ctx, GrypeListingPath); err != nil {
		return false, err
	} else if cur == nil || cur.SHA256 != listingSum {
		if err := repo.Put(ctx, GrypeListingPath, bytes.NewReader(body), int64(len(body)), maxGrypeListing, listingSum); err != nil {
			return false, grypePutFailure(ctx, s, GrypeListingPath, err)
		}
	}
	return true, nil
}

// grypePutFailure maps a failed write of the repository: content that is not its checksum is the publisher's fault, a body that broke
// off the transfer's.
func grypePutFailure(ctx context.Context, s *Service, file string, err error) error {
	switch {
	case errors.Is(err, ErrGrypeDigestMismatch):
		return problemf(errs.CodeArchiveDigestMismatch, file+": "+err.Error(), nil)
	case ctx.Err() != nil:
		return s.transportError(ctx, err)
	}
	if e, ok := errs.As(err); ok && e.Kind == errs.TooLarge {
		return problemf(errs.CodeArchiveTooLarge, file+": "+e.Detail, err)
	}
	return err
}

// archiveURL is the address of the archive the listing names: beside the listing.
func archiveURL(listingURL, name string) (string, error) {
	u, err := url.Parse(listingURL)
	if err != nil {
		return "", err
	}
	u.Path = path.Join(path.Dir(u.Path), name)
	u.RawQuery, u.Fragment = "", ""
	return u.String(), nil
}

// fetchSmall fetches a small document whole, within limit bytes.
func (s *Service) fetchSmall(ctx context.Context, rawURL string, limit int64, what string) ([]byte, error) {
	resp, err := s.get(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, unexpected(what, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, s.transportError(ctx, err)
	}
	if int64(len(body)) > limit {
		return nil, problemf(errs.CodeArchiveTooLarge, fmt.Sprintf("%s is larger than %d bytes", what, limit), nil)
	}
	return body, nil
}

// storedGrypeListing reads and checks the listing the repository holds.
func (s *Service) storedGrypeListing(ctx context.Context, repo GrypeRepository, ref string) (GrypeListing, error) {
	it, err := repo.Stat(ctx, GrypeListingPath)
	if err != nil {
		return GrypeListing{}, err
	}
	if it == nil {
		return GrypeListing{}, problemf(errs.CodeDatabaseMissing, ref+": the repository holds no listing; upload v6/latest.json and the archive it names", nil)
	}
	if it.Size > maxGrypeListing {
		return GrypeListing{}, problemf(errs.CodeDatabaseMissing, fmt.Sprintf("%s: the listing is %d bytes, more than %d", ref, it.Size, maxGrypeListing), nil)
	}
	rc, err := it.Open(ctx)
	if err != nil {
		return GrypeListing{}, err
	}
	defer func() { _ = rc.Close() }()
	body, err := io.ReadAll(io.LimitReader(rc, maxGrypeListing+1))
	if err != nil {
		return GrypeListing{}, err
	}
	l, err := ParseGrypeListing(body)
	if err != nil {
		return GrypeListing{}, problemf(errs.CodeDatabaseMissing, ref+": "+err.Error(), nil)
	}
	return l, nil
}

// recordGrype makes the archive the database in use, as recordTrivy does the layer: the row of the source with the digest and its SHA-256,
// the listing's build time as the watermark the scan listener's listing names, and, for another database than the one in use, a raised
// data epoch, the notification of vuln_data and the wake-up of the scan. The same digest again only confirms it.
func (s *Service) recordGrype(ctx context.Context, res Result, l GrypeListing) (Result, error) {
	sum, err := hex.DecodeString(strings.TrimPrefix(l.Checksum, "sha256:"))
	if err != nil {
		return res, err
	}
	outcome := outcomeChanged
	err = s.o.DB.InTx(ctx, func(tx metaTx) error {
		db, err := store.DBOf(tx)
		if err != nil {
			return err
		}
		cur, err := s.st.Lock(ctx, db, store.SourceGrype, advisory.EcosystemOCI)
		if err != nil {
			return err
		}
		now := s.now()
		same := cur.ETag == l.Checksum && cur.Complete()
		next := cur
		next.State, next.SyncedAt, next.FullSyncedAt = store.StateComplete, now, now
		next.ETag, next.ArchiveSHA256, next.Records, next.Watermark = l.Checksum, sum, 1, l.Built.UTC()
		if same {
			outcome = outcomeUnchanged
			next.FullSyncedAt = cur.FullSyncedAt
			return s.st.Save(ctx, db, next)
		}
		next.DataEpoch = cur.DataEpoch + 1
		if err := s.st.Save(ctx, db, next); err != nil {
			return err
		}
		if err := s.o.Changes.Notify(tx, cluster.AreaVulnData, vuln.DataChangePayloadVersion, vuln.DataChange{Ecosystem: advisory.EcosystemOCI, Epoch: next.DataEpoch}); err != nil {
			return err
		}
		if s.o.Jobs == nil {
			return nil
		}
		_, err = s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{Kind: vuln.KindImageScan, DedupKey: vuln.DedupImageScan})
		return err
	})
	if err != nil {
		return res, err
	}
	res.Outcome = outcome
	if outcome == outcomeChanged {
		res.Records = 1
		s.log.InfoContext(ctx, "vulnerability database recorded", "tool", store.SourceGrype, "digest", l.Checksum, "built", l.Built, "schema", l.SchemaVersion)
	}
	s.countRun(store.SourceGrype, advisory.EcosystemOCI, kindFull, outcome)
	return res, nil
}
