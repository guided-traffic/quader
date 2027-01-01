package report

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// DataInfo is the state of one ecosystem's advisory data as the report reads it, from the source state row.
type DataInfo struct {
	Complete bool
	Stale    bool
	SyncedAt *time.Time
}

// dataStates reads the state of the advisory data per OSV ecosystem.
func (s *Service) dataStates(ctx context.Context) (map[string]DataInfo, []store.SourceRow, error) {
	rows, err := s.st.Sources(ctx)
	if err != nil {
		return nil, nil, err
	}
	out := map[string]DataInfo{}
	now := s.now()
	for _, r := range rows {
		if r.Source != store.SourceOSV && r.Source != imageSourceOf(s.cfg.ImageTool) {
			continue
		}
		out[r.Ecosystem] = DataInfo{Complete: r.State == "complete", Stale: s.stale(r.SyncedAt, now), SyncedAt: r.SyncedAt}
	}
	return out, rows, nil
}

func (s *Service) stale(syncedAt *time.Time, now time.Time) bool {
	return syncedAt != nil && s.cfg.StaleAfter > 0 && now.Sub(*syncedAt) > s.cfg.StaleAfter
}

// RepositoryVersion is what the scanning says of one version in one repository.
type RepositoryVersion struct {
	Repository  string
	Evaluation  vuln.Evaluation
	SyncedAt    *time.Time
	Blocked     bool
	BlockReason vuln.BlockReason
	// Missing is what a version that is not checked is missing (R-VULN-001, R-VULN-015), blocked or not: the advisory data of a package,
	// or the database or the scan of an image; with a missing_data block it is what the block is missing.
	Missing  vuln.MissingCause
	Findings []Finding
	// Images are the manifests an image version stands for, one per platform, each with how far it has been scanned; nil for a package.
	Images []ImageState
	// Grade is the version's grade in the repository (R-VULN-038).
	Grade VersionGrade
}

// imageFormat is the format whose versions are tags that stand for manifests (R-VULN-012).
const imageFormat = "oci"

// ImageState is one manifest of an image version in the report.
type ImageState struct {
	Digest, Platform string
	// State is pending, scanned or failed; ErrorCode says why a scan failed.
	State, ErrorCode string
	ScannedAt        *time.Time
	OSFamily, OSName string
	// EOSL says that the distribution no longer provides security updates, so that an absence of findings says little.
	EOSL     bool
	Packages int
	// JavaArchives says that the layers hold Java archives the analysis did not read (Q-VULN-303, H-810): the findings say nothing about
	// the Java libraries inside them.
	JavaArchives bool
	// CreatedAt is when the manifest was queued, StartedAt when a call of the scanner for it started (Q-VULN-276); Kind what a tag's own
	// manifest is when it stands alone (store.ImageKind*).
	CreatedAt, StartedAt *time.Time
	Kind                 string
	// Detected and Judged are what the gate of a pull reads of the scan row (R-VULN-015): whether a detection has finished at some time,
	// and what a terminal failure was judged under.
	Detected bool
	Judged   string
	// Database is the database of the last detection with its build time, and ToolVersion the analyser's version its answer stated
	// (R-VULN-051); zero before the first detection.
	Database    Database
	ToolVersion string
	// Tool is the tool of the scan row (R-VULN-057), which names the unit a grade names.
	Tool string
}

// Database names a vulnerability database of the image scanning: the digest of its layer and its build time (nil when not known).
type Database struct {
	Digest  string
	BuiltAt *time.Time
}

// scanState is the state as what a version says of its scan reads it: a row worked off while the repository's images were not scanned
// waits for its detection, as a pull of it does (R-VULN-015, Q-VULN-64580).
func (m ImageState) scanState() string {
	if m.State == store.ImageScanScanned && !m.Detected {
		return store.ImageScanPending
	}
	return m.State
}

// NoPackages reports whether the manifest's scan finished and found no package, so that nothing was compared with the advisories
// (Q-VULN-78630). The number of a manifest that is not scanned says nothing.
func (m ImageState) NoPackages() bool {
	return m.scanState() == store.ImageScanScanned && m.Packages == 0
}

func imagesOf(all []store.ImageManifest, repoID int64) []ImageState {
	out := []ImageState{}
	for _, m := range all {
		if m.RepoID != repoID {
			continue
		}
		state := m.State
		if state == "" {
			state = store.ImageScanPending
		}
		out = append(out, imageStateOf(m, state))
	}
	return out
}

// manifestDigests are the versions of the findings of what a reference stands for: the digest itself when the caller asked by digest.
// imageStateOf is a manifest of the store as the views read it, with the state its row has ("" read as pending).
func imageStateOf(m store.ImageManifest, state string) ImageState {
	return ImageState{
		Digest: m.Digest, Platform: m.Platform, State: state, ErrorCode: m.ErrorCode, ScannedAt: m.ScannedAt, OSFamily: m.OSFamily, OSName: m.OSName,
		EOSL: m.EOSL, Packages: m.Packages, JavaArchives: m.JavaArchives, Detected: m.Detected, Judged: m.Judged, CreatedAt: m.CreatedAt, StartedAt: m.StartedAt, Kind: m.Kind,
		Database: Database{Digest: m.DBDigest, BuiltAt: m.DBBuiltAt}, ToolVersion: m.ToolVersion, Tool: m.Tool,
	}
}

func manifestDigests(all []store.ImageManifest, version string) []string {
	seen := map[string]bool{}
	out := []string{version}
	for _, m := range all {
		if !seen[m.Digest] {
			seen[m.Digest] = true
			out = append(out, m.Digest)
		}
	}
	return out
}

// imageMissing is what the missing-data rule of a pull would name for an image version (R-VULN-015, vuln.ImageMissingCause): "" when the
// detection of every platform image the repository stores has finished. A tag that stands for no stored image yet is not scanned yet: the
// platform image a client fetches next is. Of several, the one an operator must act on comes first, then a scan tried again, then one not
// scanned yet.
func imageMissing(images []ImageState, databaseImported bool) vuln.MissingCause {
	if len(images) == 0 {
		return vuln.ImageMissingCause(databaseImported, false, "")
	}
	var out vuln.MissingCause
	for _, m := range images {
		if m.Detected {
			continue
		}
		c := vuln.ImageMissingCause(databaseImported, m.State == store.ImageScanFailed, m.Judged)
		if out == "" || missingRank(c) > missingRank(out) {
			out = c
		}
	}
	return out
}

// notChecked is what a version that is not checked is missing (R-VULN-001, R-VULN-015), whether or not its repository blocks it: the
// cause the version page names under "not scanned", and the cause of a missing_data block, which is the same. A package waiting for
// its data misses its ecosystem's advisory data; an image the cause imageMissing read from its scan rows. "" for a version that is
// checked, internal or not covered, and for an image whose scans have all finished once (a rescan under way keeps its findings).
func notChecked(image bool, e vuln.Evaluation, imageCause vuln.MissingCause) vuln.MissingCause {
	switch {
	case e == vuln.EvaluationEvaluated || e == vuln.EvaluationInternal || e == vuln.EvaluationNotCovered:
		return ""
	case image:
		return imageCause
	case e == vuln.EvaluationPendingData:
		return vuln.MissingAdvisoryData
	}
	return ""
}

// missingRank orders the causes of an image for the version's notice: what needs an operator before what passes on its own.
func missingRank(c vuln.MissingCause) int {
	switch c {
	case vuln.MissingImageDatabase:
		return 4
	case vuln.MissingImageOverLimits, vuln.MissingImageUnreadable:
		return 3
	case vuln.MissingImageScanRetried:
		return 2
	}
	return 1
}

// imageEvaluation refines the state of an evaluated image version by how far its manifests have been scanned: an image whose scan has not
// finished is never reported as evaluated, so that nobody reads the absence of findings as clean (R-VULN-001).
func imageEvaluation(base vuln.Evaluation, images []ImageState) vuln.Evaluation {
	if base != vuln.EvaluationEvaluated {
		return base
	}
	if len(images) == 0 {
		return vuln.EvaluationPendingScan
	}
	state := vuln.EvaluationEvaluated
	for _, m := range images {
		switch m.scanState() {
		case store.ImageScanFailed:
			return vuln.EvaluationScanFailed
		case store.ImageScanPending:
			state = vuln.EvaluationPendingScan
		}
	}
	return state
}

// Version returns, per readable repository that holds the version, the evaluation state, the block and the findings
// (R-VULN-020): the download status without downloading. found is false when the caller can read no repository that holds it.
// An anonymous caller's answer is the one the cache vuln_anonymous_version_report keeps for the same holders (Q-VULN-302); it is
// shared, and no caller changes it.
func (s *Service) Version(ctx context.Context, sc Scope, format, name, version string) ([]RepositoryVersion, bool, error) {
	return s.versionVia(ctx, sc, format, name, version, true, s.version)
}

// VersionNow is [Service.Version] computed now, never from the anonymous answer cache: the read of an answer that is kept elsewhere
// (a status badge's pictures, R-API-087; a Bastion's catalogue, bastion.md R-BAS-104), which would otherwise keep an answer up to [AnonymousVersionsTTL] old beyond the change
// that started the read.
func (s *Service) VersionNow(ctx context.Context, sc Scope, format, name, version string) ([]RepositoryVersion, bool, error) {
	return s.versionVia(ctx, sc, format, name, version, false, s.version)
}

// versionCompute is the computation of a version report, [Service.version].
type versionCompute func(ctx context.Context, sc Scope, format, name, version string) ([]RepositoryVersion, bool, error)

// versionVia answers a version report with compute: through the cache for an anonymous caller who reads a holder when cached is true,
// directly for every other caller, whose scope is their own, and for a read that must be now.
func (s *Service) versionVia(ctx context.Context, sc Scope, format, name, version string, cached bool, compute versionCompute) ([]RepositoryVersion, bool, error) {
	if !cached || !sc.anonymous || s.anon == nil {
		return compute(ctx, sc, format, name, version)
	}
	key, ok := anonymousKey(sc, format, name, version)
	if !ok {
		return nil, false, nil // no holder in the caller's scope: the 404 of a missing version, as the computation answers it
	}
	out, err := s.anon.load(ctx, key, func(ctx context.Context) ([]RepositoryVersion, error) {
		repos, _, err := compute(ctx, sc, format, name, version)
		return repos, err
	})
	if err != nil {
		return nil, false, err
	}
	return out, true, nil
}

// version computes the report of [Service.Version].
func (s *Service) version(ctx context.Context, sc Scope, format, name, version string) ([]RepositoryVersion, bool, error) {
	var repos []int64
	for _, h := range sc.Holders {
		if h.Version == version && !slices.Contains(repos, h.RepoID) {
			repos = append(repos, h.RepoID)
		}
	}
	if len(repos) == 0 {
		return nil, false, nil
	}
	slices.SortFunc(repos, func(a, b int64) int {
		switch {
		case sc.snap.Topo.Less(a, b):
			return -1
		case sc.snap.Topo.Less(b, a):
			return 1
		}
		return 0
	})
	data, _, err := s.dataStates(ctx)
	if err != nil {
		return nil, false, err
	}
	versions := []string{version}
	var images []store.ImageManifest
	if format == imageFormat && s.images != nil {
		if images, err = s.images.Manifests(ctx, repos, name, version); err != nil {
			return nil, false, err
		}
		versions = manifestDigests(images, version)
	}
	fs, err := s.versionFindings(ctx, sc, format, name, versions, repos)
	if err != nil {
		return nil, false, err
	}
	open, err := s.versionCounts(ctx, sc, format, name, version, repos)
	if err != nil {
		return nil, false, err
	}
	holders := make([]store.Candidate, 0, len(repos))
	for _, id := range repos {
		holders = append(holders, store.Candidate{RepoID: id, Package: name, Version: version})
	}
	judged, err := s.judgements(ctx, format, holders)
	if err != nil {
		return nil, false, err
	}
	unreleased, err := s.unreleased(ctx, format, holders, data)
	if err != nil {
		return nil, false, err
	}
	upstream, err := s.upstreamHolders(ctx, sc.snap, holders)
	if err != nil {
		return nil, false, err
	}
	out := make([]RepositoryVersion, 0, len(repos))
	scanners := &presenceOnce{s: s.scanners}
	for _, id := range repos {
		r, _ := sc.snap.Repository(id)
		hk := holderKey{id, gradeKey{Name: name, Version: version}}
		eval, base := s.coverage(ctx, r, name, upstream[hk], data)
		eval, base = releaseCoverage(eval, base, unreleased[hk])
		rv := RepositoryVersion{Repository: r.Name.String(), Evaluation: eval, Findings: []Finding{}}
		check := Check{State: base}
		if format == imageFormat {
			rv.Images = imagesOf(images, id)
			rv.Evaluation = imageEvaluation(rv.Evaluation, rv.Images)
			presence, err := scanners.get(ctx, rv.Images)
			if err != nil {
				return nil, false, err
			}
			check = imageCheck(base, rv.Images, presence, s.now(), s.cfg.ScanCallBound)
		}
		p := s.policy(sc.snap, id)
		for _, f := range fs {
			if f.RepoID == id {
				rv.Findings = append(rv.Findings, f)
			}
		}
		info := data[p.Ecosystem]
		covered := rv.Evaluation == vuln.EvaluationEvaluated || rv.Evaluation == vuln.EvaluationPendingData
		if rv.Evaluation == vuln.EvaluationEvaluated {
			rv.SyncedAt = info.SyncedAt
		}
		// The verdict of the download: the finding that blocks, else the missing data. An ecosystem whose data is complete is
		// asked as complete; a version that is not evaluated has no missing data to block on. An image is held as the gate of its
		// pull holds it: while a platform image's detection has never finished, named by the state of that scan.
		state := advisory.DataState{Complete: info.Complete || !covered}
		var missing vuln.MissingCause
		if format == imageFormat {
			missing = imageMissing(rv.Images, info.Complete)
			state.Complete = missing == "" || rv.Evaluation == vuln.EvaluationNotCovered || rv.Evaluation == vuln.EvaluationInternal
		}
		b := vuln.Verdict(p, s.blockingRow(p, rv.Findings), state)
		rv.Blocked, rv.BlockReason = b.Active(), b.Reason
		rv.Missing = notChecked(format == imageFormat, rv.Evaluation, missing)
		rv.Grade = gradeIn(rv.Repository, rv.Evaluation, open[id], rv.Images, judged[hk], info.SyncedAt)
		rv.Grade.Check = check
		if sc.anonymous {
			rv = publicVersion(rv)
		}
		out = append(out, rv)
	}
	return out, true, nil
}

// MaxVersionFindings is the most findings the version report lists per repository (the schema's maxItems); the grade counts them
// all, so a screen says "1,000 of N" where a repository holds more.
const MaxVersionFindings = 1000

// versionFindings lists the findings of the versions (a version, or an image tag with the digests of its manifests) per repository,
// the worst first, at most MaxVersionFindings in each: one statement per repository that holds the version, so that one repository's
// many findings never take another's place. An image's findings carry their components. The anonymous caller's are the open ones only.
func (s *Service) versionFindings(ctx context.Context, sc Scope, format, name string, versions []string, repos []int64) ([]Finding, error) {
	var rows []store.Row
	for _, id := range repos {
		f := sc.forCaller(store.Filter{Formats: []string{format}, Packages: []string{name}, Versions: versions, Repos: []int64{id}, HasRepos: true})
		got, err := s.st.List(ctx, sc.Scope, s.withPolicy(sc.snap, f), store.Order{Sort: "severity", Desc: true}, nil, MaxVersionFindings)
		if err != nil {
			return nil, err
		}
		rows = append(rows, got...)
	}
	if format == imageFormat && len(rows) > 0 {
		var err error
		if rows, err = s.st.WithComponents(ctx, rows); err != nil {
			return nil, err
		}
	}
	return s.findings(sc.snap, rows), nil
}

// publicVersion is what an anonymous caller is told of a version in a repository (R-VULN-020, Q-VULN-280): the evaluation and the
// state in their public form, no missing data (the installation's cause), and of each manifest of an image no error code; a failed scan
// is one that has not finished. The findings are already the open ones (forCaller), the block and its reason stay: a refused download
// is what a visitor's client meets.
func publicVersion(rv RepositoryVersion) RepositoryVersion {
	rv.Evaluation = vuln.PublicEvaluation(rv.Evaluation)
	rv.Missing = ""
	if rv.Images != nil {
		images := make([]ImageState, 0, len(rv.Images))
		for _, m := range rv.Images {
			images = append(images, publicImage(m))
		}
		rv.Images = images
	}
	rv.Grade = publicGrade(rv.Grade)
	return rv
}

// publicImage is a manifest of an image as an anonymous caller is told it: no error code and no judgement, a failed scan pending.
func publicImage(m ImageState) ImageState {
	m.ErrorCode, m.Judged = "", ""
	if m.State == store.ImageScanFailed {
		m.State = store.ImageScanPending
	}
	return m
}

// publicGrade is a grade as an anonymous caller is told it (Q-VULN-280): the letter, the counts, the fixable count, the OS and its end
// of life, the time of the check, the scanner and the database as every reader reads them (Q-VULN-291); the evaluation and the state in
// their public form, without the time a wait began and without a scan's code.
func publicGrade(g VersionGrade) VersionGrade {
	g.Evaluation = vuln.PublicEvaluation(g.Evaluation)
	g.Check = Check{State: g.Check.State.Public()}
	return g
}

// TodaysDatabase is the image scanning's database in use (R-VULN-052): the database a grade's own is compared with.
type TodaysDatabase struct {
	// Database has the digest "" and no build time before a run recorded one.
	Database Database
	// SyncedAt is when a run last confirmed it; Stale says that this was longer ago than vulnerabilities.stale_after.
	SyncedAt *time.Time
	Stale    bool
	// Scanner is the unit of the installation's tool, which scans with it (R-VULN-057).
	Scanner string
}

// ImageScanning says whether the image scanning is on and wired: TodaysDatabase answers only then.
func (s *Service) ImageScanning() bool {
	return s.cfg.Enabled && s.cfg.Imports.Images() && s.images != nil
}

// TodaysDatabase reads the database in use, in one statement (R-VULN-052). It names no repository and no host: the database is the
// analyser's public one, and where the installation keeps it is the sources screen's (R-VULN-045).
func (s *Service) TodaysDatabase(ctx context.Context) (TodaysDatabase, error) {
	var out TodaysDatabase
	if s.images == nil {
		return out, nil
	}
	out.Scanner = vuln.UnitScanner(s.images.Tool())
	db, found, err := s.images.DB(ctx)
	if err != nil || !found {
		return out, err
	}
	out.Database.Digest = db.Digest
	if !db.BuiltAt.IsZero() {
		at := db.BuiltAt
		out.Database.BuiltAt = &at
	}
	if !db.SyncedAt.IsZero() {
		at := db.SyncedAt
		out.SyncedAt = &at
		out.Stale = s.stale(out.SyncedAt, s.now())
	}
	return out, nil
}

// versionCounts counts the open findings of the version per repository for its grade, from the counts and not from the listed
// findings, which stop at 1,000 per repository: a tag of an image counts the findings of every manifest it stands for, a digest its own.
func (s *Service) versionCounts(ctx context.Context, sc Scope, format, name, version string, repos []int64) (map[int64]tally, error) {
	pair := []store.NameVersion{{Name: name, Version: version}}
	f := store.Filter{Repos: repos, HasRepos: true}
	var counts []store.GradeCount
	var err error
	if format == imageFormat && !strings.HasPrefix(version, "sha256:") {
		counts, err = s.st.ImageGradeCounts(ctx, sc.Scope, pair, f)
	} else {
		counts, err = s.st.GradeCounts(ctx, sc.Scope, format, pair, f)
	}
	if err != nil {
		return nil, err
	}
	out := map[int64]tally{}
	for _, c := range counts {
		o := out[c.RepoID]
		o.add(c)
		out[c.RepoID] = o
	}
	return out, nil
}

// blockingRow picks the finding the download's verdict names: a malicious block before a block set in triage, as the
// lateral join of R-VULN-015 orders them.
func (s *Service) blockingRow(p vuln.Policy, fs []Finding) vuln.BlockRow {
	var best vuln.BlockRow
	for _, f := range fs {
		reason, ok := p.BlockReasonOf(f.Kind, f.Status)
		if !ok {
			continue
		}
		if best.FindingID == "" || reason == vuln.BlockMalicious {
			best = vuln.BlockRow{FindingID: f.ID, AdvisoryID: f.Advisory, Kind: f.Kind, Status: f.Status}
			if reason == vuln.BlockMalicious {
				break
			}
		}
	}
	return best
}

// Counts are open findings per severity.
type Counts struct{ Critical, High, Medium, Low, None, Unknown int64 }

// Add counts n findings of the severity.
func (c *Counts) Add(sev advisory.Severity, n int64) {
	switch sev {
	case advisory.SeverityCritical:
		c.Critical += n
	case advisory.SeverityHigh:
		c.High += n
	case advisory.SeverityMedium:
		c.Medium += n
	case advisory.SeverityLow:
		c.Low += n
	case advisory.SeverityNone:
		c.None += n
	default:
		c.Unknown += n
	}
}

// Total is the sum of the severities.
func (c Counts) Total() int64 { return c.Critical + c.High + c.Medium + c.Low + c.None + c.Unknown }

// VersionGrades is the grade of one version, the worst of the repositories that hold it.
type VersionGrades struct {
	Version string
	Grade   VersionGrade
}

// Package returns the versions of a package the caller can read, each with its grade over the repositories of f that hold it
// (R-VULN-039); every readable version is listed. found is false when the caller can read no version of it.
func (s *Service) Package(ctx context.Context, sc Scope, format, name string, f store.Filter) ([]VersionGrades, bool, error) {
	if len(sc.Holders) == 0 {
		return nil, false, nil
	}
	var holders []store.Candidate
	var order []string
	seen := map[string]bool{}
	for _, h := range sc.Holders {
		if f.HasRepos && !slices.Contains(f.Repos, h.RepoID) {
			continue
		}
		holders = append(holders, h)
		if !seen[h.Version] {
			seen[h.Version] = true
			order = append(order, h.Version)
		}
	}
	gs, err := s.grades(ctx, sc, format, holders, f)
	if err != nil {
		return nil, false, err
	}
	sort.Strings(order)
	out := make([]VersionGrades, 0, len(order))
	for _, v := range order {
		out = append(out, VersionGrades{Version: v, Grade: gs[gradeKey{Name: name, Version: v}]})
	}
	return out, true, nil
}

// PackageListKey identifies one package of a page of the packages list.
func PackageListKey(format, name string) string { return format + "\x1f" + name }
