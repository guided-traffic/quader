package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
)

// SourceTrivy is the source of the vulnerability database of the image scanning in vuln_source_state, with the ecosystem
// advisory.EcosystemOCI: the row carries the state, the staleness and the failures, so that the sources API, the gauges and the alerts
// cover the database without a second mechanism (R-VULN-035).
const SourceTrivy = "trivy"

// SourceGrype is the source of Grype's database in vuln_source_state, with the ecosystem advisory.EcosystemOCI, as SourceTrivy is
// Trivy's (R-VULN-057). The source of an image database is the name of the tool that reads it.
const SourceGrype = "grype"

// The states of vuln_image_scan.state.
const (
	ImageScanPending = "pending"
	ImageScanScanned = "scanned"
	ImageScanFailed  = "failed"
)

var errImageTx = errors.New("vuln store: the transaction does not come from the PostgreSQL store")

// Images is the access to the tables of the image scanning, for the installation's tool (R-VULN-057): the scan rows and the analyses it
// writes carry the tool, and the database in use is the row of the tool's source.
type Images struct {
	run  meta.Runner
	tool string
}

// NewImages returns the access over the transaction runner for the tool, trivy or grype (vulnerabilities.images.scanner.tool); empty is
// trivy.
func NewImages(run meta.Runner, tool string) *Images {
	if tool == "" {
		tool = SourceTrivy
	}
	return &Images{run: run, tool: tool}
}

// Tool is the tool the access is for.
func (s *Images) Tool() string { return s.tool }

func (s *Images) tx(ctx context.Context, fn func(*q.Queries) error) error {
	return s.run.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errImageTx
		}
		return fn(q.New(ptx))
	})
}

// ImageDue is one manifest to work on.
type ImageDue struct {
	RepoID   int64
	Name     string
	Digest   [32]byte
	Attempts int
	// Repo is the qualified name of the repository, which the scan token and the call to the scanner name (R-VULN-041).
	Repo qname.Repo
}

// Discover adds the scan rows of manifests that have none, at most limit, and reports how many it added. In the same transaction it drops
// the rows of manifests that are no image to scan (Q-VULN-269, oci_manifests.image), which the selection leaves out and an earlier one
// queued, moves the rows of another tool to the one in use, due at once, and drops that tool's analyses (R-VULN-057, Q-VULN-351).
func (s *Images) Discover(ctx context.Context, delay time.Duration, limit int) (n int64, err error) {
	err = s.tx(ctx, func(qs *q.Queries) (err error) {
		if _, err = qs.VulnImageDropAttachments(ctx); err != nil {
			return err
		}
		if _, err = qs.VulnImageMoveTool(ctx, s.tool); err != nil {
			return err
		}
		if _, err = qs.VulnImageSBOMDropTool(ctx, s.tool); err != nil {
			return err
		}
		n, err = qs.VulnImageDiscover(ctx, q.VulnImageDiscoverParams{DelaySeconds: delay.Seconds(), MaxRows: rows32(limit), Tool: s.tool})
		return err
	})
	return n, err
}

// LayersCame makes the scans that failed for missing layers due again whose layers were stored after the failure (Q-VULN-3850), and
// reports how many. It looks up every blob of every such scan, so the task's slot calls it and not each run a push wakes.
func (s *Images) LayersCame(ctx context.Context) (n int64, err error) {
	err = s.tx(ctx, func(qs *q.Queries) (err error) {
		n, err = qs.VulnImageLayersCame(ctx)
		return err
	})
	return n, err
}

// Retry is what makes a terminally failed row due again (R-VULN-034): Judges are what it may have been judged under and still stand
// (Q-VULN-270); a row judged under none of them is due. A failure that may pass is due when its wait ends.
type Retry struct {
	Judges []string
	// Quick are the attempts in quick succession (vulnerabilities.images.max_attempts): a failed scan that spent them is taken behind every
	// other due row.
	Quick int
}

// Due returns the next manifests to work on.
func (s *Images) Due(ctx context.Context, dbDigest string, retry Retry, limit int) ([]ImageDue, error) {
	var out []ImageDue
	err := s.tx(ctx, func(qs *q.Queries) error {
		rows, err := qs.VulnImageDue(ctx, q.VulnImageDueParams{
			Judges: nn(retry.Judges), DbDigest: dbDigest, QuickAttempts: rows32(retry.Quick), MaxRows: rows32(limit),
		})
		if err != nil {
			return err
		}
		out = make([]ImageDue, 0, len(rows))
		for _, r := range rows {
			out = append(out, imageDue(r.RepoID, r.Name, r.Digest, r.Attempts, r.ProjectKey, r.RepoKey))
		}
		return nil
	})
	return out, err
}

// DueCount is the progress total of a run.
func (s *Images) DueCount(ctx context.Context, dbDigest string) (n int64, err error) {
	err = s.tx(ctx, func(qs *q.Queries) (err error) {
		n, err = qs.VulnImageDueCount(ctx, dbDigest)
		return err
	})
	return n, err
}

// NextNew reports how long until the first discovered manifest that waits out its scan delay becomes due, 0 when its delay ended since
// the last Due, and false when none waits (Q-VULN-268, Q-VULN-367). It reads only rows Due takes once they are due.
func (s *Images) NextNew(ctx context.Context) (wait time.Duration, ok bool, err error) {
	var secs float64
	err = s.tx(ctx, func(qs *q.Queries) (err error) {
		secs, err = qs.VulnImageNextNew(ctx)
		return err
	})
	if err != nil || secs < 0 {
		return 0, false, err
	}
	return time.Duration(secs * float64(time.Second)), true, nil
}

// ImageFailure is a scan that did not finish: its code and detail, and either the back-off of a failure that may pass or, for a terminal
// one, what it was judged under (Q-VULN-270), which makes it due again only when that changes.
type ImageFailure struct {
	Code, Detail string
	Backoff      time.Duration
	Judged       string
}

// Failed records a scan that did not finish.
func (s *Images) Failed(ctx context.Context, repoID int64, name string, digest [32]byte, f ImageFailure) error {
	return s.tx(ctx, func(qs *q.Queries) error {
		return qs.VulnImageFailed(ctx, q.VulnImageFailedParams{
			RepoID: repoID, Name: name, Digest: digest[:], ErrorCode: f.Code, ErrorDetail: f.Detail, BackoffSeconds: f.Backoff.Seconds(), Judged: f.Judged,
		})
	})
}

// Deferred records a scan that did not start for lack of room in the spool of the worker: it stays pending with the reason, is due again
// after the wait, and no attempt is spent.
func (s *Images) Deferred(ctx context.Context, repoID int64, name string, digest [32]byte, code, detail string, wait time.Duration) error {
	return s.tx(ctx, func(qs *q.Queries) error {
		return qs.VulnImageDeferred(ctx, q.VulnImageDeferredParams{
			RepoID: repoID, Name: name, Digest: digest[:], ErrorCode: code, ErrorDetail: detail, WaitSeconds: wait.Seconds(),
		})
	})
}

// BlobsMissing returns how many of the blobs a manifest names its repository does not hold yet, and how long ago the manifest was stored
// (Q-VULN-282). A manifest that is gone has none missing: the scan then finds what the scanner finds.
func (s *Images) BlobsMissing(ctx context.Context, repoID int64, name string, digest [32]byte) (missing int, age time.Duration, err error) {
	err = s.tx(ctx, func(qs *q.Queries) error {
		r, err := qs.VulnImageBlobsMissing(ctx, q.VulnImageBlobsMissingParams{RepoID: repoID, Name: name, Digest: digest[:]})
		if postgres.IsNoRows(err) {
			return nil
		}
		missing, age = int(r.Missing), time.Duration(r.AgeSeconds*float64(time.Second))
		return err
	})
	return missing, age, err
}

// Started marks the rows of a batch as taken for calls to the scanner now (Q-VULN-276); the record of each call's result clears the mark.
func (s *Images) Started(ctx context.Context, due []ImageDue) error {
	if len(due) == 0 {
		return nil
	}
	ids, names, digests := make([]int64, 0, len(due)), make([]string, 0, len(due)), make([][]byte, 0, len(due))
	for _, d := range due {
		ids, names, digests = append(ids, d.RepoID), append(names, d.Name), append(digests, d.Digest[:])
	}
	return s.tx(ctx, func(qs *q.Queries) error {
		return qs.VulnImageStarted(ctx, q.VulnImageStartedParams{RepoIds: ids, Names: names, Digests: digests})
	})
}

// Rearm makes every manifest of a repository due again.
func (s *Images) Rearm(ctx context.Context, repoID int64) (n int64, err error) {
	err = s.tx(ctx, func(qs *q.Queries) (err error) {
		n, err = qs.VulnImageRearm(ctx, repoID)
		return err
	})
	return n, err
}

// Orphans returns open and dismissed findings of images whose manifest is gone.
func (s *Images) Orphans(ctx context.Context, limit int) ([]string, error) {
	var out []string
	err := s.tx(ctx, func(qs *q.Queries) (err error) {
		out, err = qs.VulnImageOrphanFindings(ctx, rows32(limit))
		return err
	})
	return out, err
}

// StoredAnalysis is the one analysis of a manifest digest (R-VULN-043, Q-VULN-199): the gzip of the document as the scanner answered it,
// the analyser version that made it, the image's packages its check counted, and whether the layers hold Java archives the analysis
// skipped (Q-VULN-303).
type StoredAnalysis struct {
	SBOM         []byte
	Analyser     string
	Packages     int
	JavaArchives bool
}

// SBOM returns the analysis of a manifest digest; found is false when there is none.
func (s *Images) SBOM(ctx context.Context, digest [32]byte) (a StoredAnalysis, found bool, err error) {
	err = s.tx(ctx, func(qs *q.Queries) error {
		rows, err := qs.VulnImageSBOMGet(ctx, q.VulnImageSBOMGetParams{Digest: digest[:], Tool: s.tool})
		if err != nil || len(rows) == 0 {
			return err
		}
		a, found = StoredAnalysis{SBOM: rows[0].Sbom, Analyser: rows[0].Analyser, Packages: int(rows[0].Packages), JavaArchives: rows[0].JavaArchives}, true
		return nil
	})
	return a, found, err
}

// PutSBOM stores the analysis of a digest, in place of the one before it.
func (s *Images) PutSBOM(ctx context.Context, digest [32]byte, a StoredAnalysis) error {
	return s.tx(ctx, func(qs *q.Queries) error {
		return qs.VulnImageSBOMPut(ctx, q.VulnImageSBOMPutParams{
			Digest: digest[:], Tool: s.tool, Analyser: a.Analyser, Sbom: a.SBOM, Packages: rows32(a.Packages), JavaArchives: a.JavaArchives,
		})
	})
}

// DeleteSBOM removes the analysis of a digest: a detection the analyser refused (Q-VULN-202).
func (s *Images) DeleteSBOM(ctx context.Context, digest [32]byte) error {
	return s.tx(ctx, func(qs *q.Queries) error {
		return qs.VulnImageSBOMDelete(ctx, q.VulnImageSBOMDeleteParams{Digest: digest[:], Tool: s.tool})
	})
}

// PruneSBOMs removes the analyses nothing refers to any more.
func (s *Images) PruneSBOMs(ctx context.Context) (n int64, err error) {
	err = s.tx(ctx, func(qs *q.Queries) (err error) {
		n, err = qs.VulnImageSBOMPrune(ctx)
		return err
	})
	return n, err
}

// ImageDB is the vulnerability database in use (R-VULN-044, Q-VULN-173): the digest of the layer the task recorded on the row of the
// source trivy, and the build time of its metadata.json that the run recorded with it (Q-VULN-208). The layer is an item of the
// database's repository, `<image>/_blobs/<digest>`; nothing else of it is kept here.
type ImageDB struct {
	// Digest is the layer's digest, "sha256:<hex>".
	Digest string
	// BuiltAt is the build time; zero for a row recorded before the run recorded it.
	BuiltAt time.Time
	// SyncedAt is when a run last confirmed it (R-VULN-052); zero before one did.
	SyncedAt time.Time
}

// DB reads the database in use; found is false before a run recorded one.
func (s *Images) DB(ctx context.Context) (db ImageDB, found bool, err error) {
	err = s.tx(ctx, func(qs *q.Queries) error {
		rows, err := qs.VulnImageDBGet(ctx, s.tool)
		if err != nil || len(rows) == 0 {
			return err
		}
		db, found = ImageDB{Digest: rows[0].Digest}, true
		if rows[0].BuiltUs > 0 {
			db.BuiltAt = time.UnixMicro(rows[0].BuiltUs).UTC()
		}
		if rows[0].SyncedUs > 0 {
			db.SyncedAt = time.UnixMicro(rows[0].SyncedUs).UTC()
		}
		return nil
	})
	return db, found, err
}

// DatabaseStale lists, at most limit after the cursor, the files of the database's image in its repository that the retention of
// Q-VULN-175 drops (Q-VULN-194): the layers and manifests of image stored before before, other than the paths in keep and other than
// content that is the database in use. The removal itself is the item store's (items.Store.RemoveIn).
func (s *Images) DatabaseStale(ctx context.Context, repoID int64, image string, keep []string, before time.Time, after string, limit int) (paths []string, err error) {
	err = s.tx(ctx, func(qs *q.Queries) (err error) {
		paths, err = qs.VulnImageDatabaseStale(ctx, q.VulnImageDatabaseStaleParams{
			RepoID: repoID, Blobs: image + "/_blobs/", Manifests: image + "/_manifests/", Before: before.UTC().Format(time.RFC3339Nano),
			Keep: nn(keep), AfterPath: after, MaxRows: rows32(limit),
		})
		return err
	})
	return paths, err
}

// LayerInUse reports whether content of that SHA-256 is the database in use: the exemption the remote-cache cleanup applies to every
// candidate (storage.md R-STOR-045, Q-VULN-175), through the function vuln_image_database_in_use (migrations 00089, 00238).
func (s *Images) LayerInUse(ctx context.Context, sha256 [32]byte) (inUse bool, err error) {
	err = s.tx(ctx, func(qs *q.Queries) (err error) {
		inUse, err = qs.VulnImageDatabaseInUse(ctx, sha256[:])
		return err
	})
	return inUse, err
}

// ImageVerdict is what a pull of a manifest needs to know.
type ImageVerdict struct {
	Row vuln.BlockRow
	// ScanState is "" when the manifest has no scan row yet, else a state of vuln_image_scan; Detected says that a detection has finished
	// at some time, also when a later one failed.
	ScanState string
	Detected  bool
	// ErrorCode is the code of R-VULN-034 of a failed scan, Judged what a terminal one was judged under (empty for a failure that may
	// pass); both empty otherwise.
	ErrorCode, Judged string
	// Attempts are the attempts spent since the last detection, RetryIn how long until a failed scan is due again, 0 once it is.
	Attempts int
	RetryIn  time.Duration
	// Image says that the manifest is an image to scan (VulnImageDiscover's selection), or one the repository holds no row of yet; an
	// index, an attachment and an artifact that holds nothing a runtime runs are not (Q-VULN-271).
	Image bool
	// Held says that the repository holds a row of the manifest; a digest a remote was asked for and never stored has none.
	Held bool
}

// Verdict reads the finding that blocks a manifest and how far the manifest has been scanned, in one statement.
func (s *Images) Verdict(ctx context.Context, repoID int64, name string, digest [32]byte, version string, blockMalicious bool) (ImageVerdict, error) {
	var out ImageVerdict
	err := s.tx(ctx, func(qs *q.Queries) error {
		r, err := qs.VulnImageVerdict(ctx, q.VulnImageVerdictParams{RepoID: repoID, Name: name, Digest: digest[:], Version: version, BlockMalicious: blockMalicious})
		if err != nil {
			return err
		}
		if r.FindingID != "" {
			out.Row = vuln.BlockRow{FindingID: r.FindingID, AdvisoryID: r.AdvisoryID, Kind: advisory.Kind(r.Kind), Status: vuln.Status(r.Status)}
		}
		out.ScanState, out.Detected, out.Image, out.ErrorCode, out.Judged, out.Held = r.ScanState, r.Detected, r.Image, r.ErrorCode, r.Judged, r.Held
		out.Attempts, out.RetryIn = int(r.Attempts), time.Duration(r.RetrySeconds*float64(time.Second))
		return nil
	})
	return out, err
}

// ImageManifest is a manifest a tag stands for, with how far it is scanned.
type ImageManifest struct {
	RepoID           int64
	Digest, Platform string
	State, ErrorCode string
	ScannedAt        *time.Time
	OSFamily, OSName string
	EOSL             bool
	Packages         int
	// JavaArchives says that the layers hold Java archives the analysis skipped (Q-VULN-303), as the last detection recorded it.
	JavaArchives bool
	// Detected says that a detection of the manifest has finished at some time, Judged what a terminal failure was judged under: what the
	// gate of a pull reads (R-VULN-015).
	Detected bool
	Judged   string
	// CreatedAt is when discovery wrote the row, StartedAt when the job took it for a call to the scanner (cleared with the call's result);
	// nil without a row or a call (Q-VULN-274, Q-VULN-276).
	CreatedAt, StartedAt *time.Time
	// Kind is what the manifest is when it stands for its tag alone (Q-VULN-275): ImageKindImage, ImageKindIndex or ImageKindOther.
	Kind string
	// DBDigest is the database of the last detection, DBBuiltAt its build time and ToolVersion the analyser's version the scanner's answer
	// stated (R-VULN-051); empty and nil before the first detection, and the last two for a row detected before they were recorded.
	DBDigest, ToolVersion string
	// Tool is the tool of the scan row, trivy or grype (R-VULN-057); empty while the manifest has none.
	Tool      string
	DBBuiltAt *time.Time
}

// The kinds of a manifest that stands for its tag alone (VulnImageManifests, VulnImageGradeScans): an image to scan (or a manifest the
// repository holds no row of yet), an index none of whose platform images is stored, or an artifact that is no container image.
const (
	ImageKindImage = "image"
	ImageKindIndex = "index"
	ImageKindOther = "other"
)

// microTimePtr is a time of a statement's microseconds, nil for 0.
func microTimePtr(us int64) *time.Time {
	if us <= 0 {
		return nil
	}
	t := microTime(us)
	return &t
}

// Manifests lists what a tag stands for in the repositories.
func (s *Images) Manifests(ctx context.Context, repos []int64, name, tag string) ([]ImageManifest, error) {
	var out []ImageManifest
	err := s.tx(ctx, func(qs *q.Queries) error {
		rows, err := qs.VulnImageManifests(ctx, q.VulnImageManifestsParams{Repos: nonNilInt(repos), Name: name, Tag: tag})
		if err != nil {
			return err
		}
		out = make([]ImageManifest, 0, len(rows))
		for _, r := range rows {
			m := ImageManifest{
				RepoID: r.RepoID, Digest: r.Digest, Platform: r.Platform, State: r.State, ErrorCode: r.ErrorCode, OSFamily: r.OsFamily, OSName: r.OsName,
				EOSL: r.OsEosl, Packages: int(r.Packages), JavaArchives: r.JavaArchives, Detected: r.Detected, Judged: r.Judged, CreatedAt: microTimePtr(r.CreatedUs),
				StartedAt: microTimePtr(r.StartedUs), Kind: r.Kind, DBDigest: r.DbDigest, DBBuiltAt: microTimePtr(r.DbBuiltUs), ToolVersion: r.ToolVersion, Tool: r.Tool,
			}
			if r.ScannedUs > 0 {
				at := microTime(r.ScannedUs)
				m.ScannedAt = &at
			}
			out = append(out, m)
		}
		return nil
	})
	return out, err
}

// ImageGradeCounts counts the open findings of image tags per repository, tag and severity, over what the scope may read: a tag
// counts the findings of its manifest and of every manifest its index names (R-VULN-037, R-VULN-039).
func (a *API) ImageGradeCounts(ctx context.Context, sc Scope, pairs []NameVersion, f Filter) ([]GradeCount, error) {
	names, tags := split(pairs)
	var rows []q.VulnImageGradeCountsRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnImageGradeCounts(ctx, q.VulnImageGradeCountsParams{
			Names: names, Tags: tags, HasRepos: f.HasRepos, Repos: nid(f.Repos), Whole: nid(sc.Whole), Rows: nn(sc.Rows), PackageRows: nn(sc.Packages),
			WithheldRows: nn(sc.WithheldRows), WithheldPackages: nn(sc.WithheldPackages),
		})
		return err
	})
	out := make([]GradeCount, 0, len(rows))
	for _, r := range rows {
		out = append(out, GradeCount{RepoID: r.RepoID, Name: r.Name, Version: r.Version, Severity: advisory.Severity(r.Severity), N: r.N, Fixable: r.Fixable})
	}
	return out, err
}

// WithheldImageDigests returns, per name, the digests ("sha256:<hex>") of the manifests the given tags of images stand for in a repository
// and no other tag of the name does: the versions of the findings of tags a request's examination withholds (remote-curation.md
// Q-CUR-283), whose findings name the manifest and not the tag (R-VULN-037). One statement however many tags.
func (a *API) WithheldImageDigests(ctx context.Context, repoID int64, pairs []NameVersion) ([]NameVersion, error) {
	names, tags := split(pairs)
	var rows []q.VulnWithheldImageDigestsRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnWithheldImageDigests(ctx, q.VulnWithheldImageDigestsParams{RepoID: repoID, Names: names, Tags: tags})
		return err
	})
	out := make([]NameVersion, 0, len(rows))
	for _, r := range rows {
		out = append(out, NameVersion{Name: r.Name, Version: r.Digest})
	}
	return out, err
}

// TagManifest is a manifest a tag stands for in a repository, with how far it is scanned: the facts of a tag's grade.
type TagManifest struct {
	Name, Tag string
	ImageManifest
}

// GradeScans lists what the tags stand for in the repositories, in one statement however many tags (R-VULN-038).
func (s *Images) GradeScans(ctx context.Context, repos []int64, pairs []NameVersion) ([]TagManifest, error) {
	names, tags := split(pairs)
	var out []TagManifest
	err := s.tx(ctx, func(qs *q.Queries) error {
		rows, err := qs.VulnImageGradeScans(ctx, q.VulnImageGradeScansParams{Names: names, Tags: tags, Repos: nonNilInt(repos)})
		if err != nil {
			return err
		}
		out = make([]TagManifest, 0, len(rows))
		for _, r := range rows {
			m := TagManifest{Name: r.Name, Tag: r.Version, ImageManifest: ImageManifest{
				RepoID: r.RepoID, Digest: r.Digest, Platform: r.Platform, State: r.State, OSFamily: r.OsFamily, OSName: r.OsName, EOSL: r.OsEosl,
				JavaArchives: r.JavaArchives, Detected: r.Detected, ErrorCode: r.ErrorCode, Judged: r.Judged, CreatedAt: microTimePtr(r.CreatedUs),
				StartedAt: microTimePtr(r.StartedUs), Kind: r.Kind,
				DBDigest: r.DbDigest, DBBuiltAt: microTimePtr(r.DbBuiltUs), ToolVersion: r.ToolVersion, Tool: r.Tool,
			}}
			if r.ScannedUs > 0 {
				at := microTime(r.ScannedUs)
				m.ScannedAt = &at
			}
			out = append(out, m)
		}
		return nil
	})
	return out, err
}

// ImageAdvisory is an advisory of a detection as it is stored.
type ImageAdvisory struct {
	ID, Summary, Details    string
	Modified, Published     time.Time
	Severity                advisory.Severity
	SeveritySource          string
	CVSSVersion, CVSSVector string
	CVSSScore               float64
	References              []string
	CWEs                    []string
	// Aliases are the other identifiers of the advisory, Grype's related ones (R-VULN-057).
	Aliases      []string
	RecordSHA256 []byte
}

// ImageApplied is the record of a finished detection, or with Detected false of a row worked off without one.
type ImageApplied struct {
	Name             string
	RepoID           int64
	Digest           [32]byte
	DBDigest         string
	OSFamily, OSName string
	EOSL             bool
	// Detected says that the findings are those of a detection (R-VULN-015); false in a repository whose images are not scanned.
	Detected bool
	Packages int
	// JavaArchives is the stored analysis's statement that the layers hold Java archives it skipped (Q-VULN-303).
	JavaArchives bool
	// ToolVersion is the analyser's version the scanner's answer stated (R-VULN-051); empty for a row written without a detection.
	ToolVersion string
}

// ImageTx is the part of a detection's transaction that belongs to the image tables.
type ImageTx struct {
	qs *q.Queries
}

// ImageTxOf returns it for a transaction of the store.
func ImageTxOf(tx meta.Tx) (*ImageTx, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	return &ImageTx{qs: qs}, nil
}

// UpsertAdvisory writes the advisory of a finding; an unchanged record is left as it is.
func (t *ImageTx) UpsertAdvisory(ctx context.Context, a ImageAdvisory) error {
	refs, err := json.Marshal(referenceObjects(a.References))
	if err != nil {
		return err
	}
	return t.qs.VulnImageUpsertAdvisory(ctx, q.VulnImageUpsertAdvisoryParams{
		ID: a.ID, ModifiedUs: micros(a.Modified), PublishedUs: micros(a.Published), Summary: a.Summary, Details: a.Details,
		Severity: string(a.Severity), SeveritySource: a.SeveritySource, CvssVersion: a.CVSSVersion, CvssVector: a.CVSSVector, CvssScore: a.CVSSScore,
		Refs: refs, CweIds: nn(a.CWEs), Aliases: nn(a.Aliases), RecordSha256: a.RecordSHA256,
	})
}

// referenceObjects is the shape vuln_advisory."references" holds for a record of the OSV sync.
func referenceObjects(urls []string) []map[string]string {
	out := make([]map[string]string, 0, len(urls))
	for _, u := range urls {
		out = append(out, map[string]string{"type": "WEB", "url": u})
	}
	return out
}

// KnownExploited returns the identifiers among ids that the catalog lists.
func (t *ImageTx) KnownExploited(ctx context.Context, ids []string) (map[string]bool, error) {
	rows, err := t.qs.VulnImageKnownExploited(ctx, nn(ids))
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, id := range rows {
		out[id] = true
	}
	return out, nil
}

// Findings returns the findings of one manifest, resolved ones too.
func (t *ImageTx) Findings(ctx context.Context, repoID int64, name, version string) ([]Finding, error) {
	rows, err := t.qs.VulnImageFindings(ctx, q.VulnImageFindingsParams{RepoID: repoID, Name: name, Version: version})
	if err != nil {
		return nil, err
	}
	out := make([]Finding, len(rows))
	for i, r := range rows {
		out[i] = findingOf(q.VulnFindingsOfRepoNamesRow(r))
	}
	return out, nil
}

// PackageID returns the package row of an image name, 0 for none.
func (t *ImageTx) PackageID(ctx context.Context, repoID int64, name string) (int64, error) {
	rows, err := t.qs.VulnImagePackageID(ctx, q.VulnImagePackageIDParams{RepoID: repoID, Name: name})
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	return rows[0], nil
}

// SetComponents stores the packages of the image the advisory affects, when they differ.
func (t *ImageTx) SetComponents(ctx context.Context, repoID int64, name, version, advisoryID string, components json.RawMessage) error {
	return t.qs.VulnImageSetComponents(ctx, q.VulnImageSetComponentsParams{Components: components, RepoID: repoID, Name: name, Version: version, AdvisoryID: advisoryID})
}

// Undetect marks no row of the repository as detected any more, with the resolution of its images' findings.
func (t *ImageTx) Undetect(ctx context.Context, repoID int64) error {
	return t.qs.VulnImageUndetect(ctx, repoID)
}

// Scanned records a finished detection, or that a row was worked off without one.
func (t *ImageTx) Scanned(ctx context.Context, a ImageApplied) error {
	return t.qs.VulnImageScanned(ctx, q.VulnImageScannedParams{
		RepoID: a.RepoID, Name: a.Name, Digest: a.Digest[:], DbDigest: a.DBDigest, OsFamily: a.OSFamily, OsName: a.OSName, OsEosl: a.EOSL,
		Detected:     a.Detected,
		Packages:     int32(a.Packages), //nolint:gosec // bounded by the analyser's report
		JavaArchives: a.JavaArchives,
		ToolVersion:  a.ToolVersion,
	})
}

// WithComponents adds the affected packages to the rows that are findings of an image; the other rows are returned as they are.
func (a *API) WithComponents(ctx context.Context, rows []Row) ([]Row, error) {
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.Ecosystem == advisory.EcosystemOCI {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		return rows, nil
	}
	found := make(map[string]json.RawMessage, len(ids))
	err := a.db.Read(ctx, func(db q.DBTX) error {
		list, err := q.New(db).VulnImageComponentsOf(ctx, ids)
		if err != nil {
			return err
		}
		for _, r := range list {
			found[r.ID] = r.Components
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if c, ok := found[rows[i].ID]; ok {
			rows[i].Components = c
		}
	}
	return rows, nil
}
