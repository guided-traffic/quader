package vuln

import (
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
)

// The job kinds of the vulnerability scanning (R-VULN-004, R-VULN-011, R-VULN-014), and the queue and dedup mode each
// registers with. The contract wave names them; the work package that owns a kind registers it, with its handler, in
// internal/app/wire_vuln.go (a kind is never registered without a handler).
const (
	// KindSyncOSV is the incremental OSV sync, KindSyncOSVFull the full one (work package A). Both: queue
	// vuln (Q-ARCH-296), dedup key DedupSyncOSV, exclusive, MaxAttempts 1, so one OSV sync runs at a time and a colliding slot
	// is postponed, never lost.
	KindSyncOSV     = "vuln-sync-osv"
	KindSyncOSVFull = "vuln-sync-osv-full"
	// KindSyncKEV imports the CISA catalog (work package A): queue vuln, exclusive, MaxAttempts 1.
	KindSyncKEV = "vuln-sync-kev"
	// KindSyncEOL imports the end-of-life data of the runtimes package versions declare (R-VULN-056): queue vuln, exclusive, MaxAttempts 1.
	KindSyncEOL = "vuln-sync-eol"
	// KindSyncEPSS imports FIRST's daily EPSS file while the source epss is on (R-VULN-030): queue vuln, exclusive, MaxAttempts 1.
	KindSyncEPSS = "vuln-sync-epss"
	// KindEvaluate works off the changed advisories and the requested full evaluations (work package B): queue
	// default, dedup key DedupEvaluate, coalesce (work is read from tables, Q-VULN-18).
	KindEvaluate = "vuln-evaluate"
	// KindClaimedNames queues for the evaluation the advisories of the names whose automatic claims a first publish set, once the publish
	// committed (Q-VULN-401): queue default, dedup key ClaimedNamesKey, exclusive. The repository service handles it.
	KindClaimedNames = "vuln-claimed-names"
	// KindRescan evaluates one repository (work package B): queue default, dedup key RescanKey(id), coalesce (a change that arrives
	// during a run waits as the one job behind it, Q-VULN-18).
	KindRescan = "vuln-rescan"
	// KindImageScan works off the manifests of images that are due (R-VULN-034): queue vuln, dedup key DedupImageScan, coalesce (the work
	// is read from a table). KindSyncTrivyDB imports the analyser's vulnerability database (R-VULN-035): queue vuln, exclusive, MaxAttempts 1;
	// KindSyncGrypeDB is the same for Grype's (R-VULN-057). Each skips while the installation runs the other tool.
	KindImageScan   = "vuln-image-scan"
	KindSyncTrivyDB = "vuln-sync-trivy-db"
	KindSyncGrypeDB = "vuln-sync-grype-db"
	// KindFindingsRetention deletes resolved findings past their retention (work package B): queue maintenance.
	KindFindingsRetention = "vuln-findings-retention"
	// KindDismissalExpiry returns the dismissed findings whose end passed to the status they had before (R-VULN-031): queue
	// maintenance, exclusive.
	KindDismissalExpiry = "vuln-dismissal-expiry"
	// KindGrade stores the grade of each package's newest version for the list's sort by grade (api-and-ui.md Q-UI-373): queue default,
	// dedup key DedupGrade, coalesce (the work is read from package_grade_due). A write of a finding, an image scan or a version wakes it,
	// and every package of the scanned formats is due after each advisory import.
	KindGrade = "vuln-grade"
)

// The queues of the kinds.
const (
	QueueMaintenance = "maintenance"
	QueueVuln        = "vuln"
	QueueDefault     = "default"
)

// The dedup keys.
const (
	DedupSyncOSV   = "vuln-sync-osv"
	DedupEvaluate  = "vuln-evaluate"
	DedupImageScan = "vuln-image-scan"
	DedupGrade     = "vuln-grade"
)

// RescanKey is the dedup key of the rescan of one repository, "vuln-rescan:<repository id>" (R-VULN-011).
func RescanKey(repoID int64) string { return KindRescan + ":" + strconv.FormatInt(repoID, 10) }

// ClaimedNamesKey is the dedup key of the job of one first publish, "vuln-claimed-names:<repository id>:<claims version>": the version its
// claims raised the repository's claims to, which no other transaction raises them to.
func ClaimedNamesKey(repoID, claimsVersion int64) string {
	return KindClaimedNames + ":" + strconv.FormatInt(repoID, 10) + ":" + strconv.FormatInt(claimsVersion, 10)
}

// EvaluationTimeout bounds one attempt of the evaluation and of a rescan, not the work: the next attempt of the job goes on after the last
// batch. When another job waits, it takes the place of the one that ended: the evaluation goes on there too, a rescan starts at the first
// name (Q-VULN-64190). A full evaluation of 20,000 names with 80,000 versions stays below 96 s, the time of the nightly's whole case with a
// switch-over of the database in it (TestVulnLong_R_VULN_011_SwitchoverDuringEvaluation).
const EvaluationTimeout = time.Hour

// RescanKind is the kind KindRescan: queue default, coalesce, an hour per attempt, the default ten attempts. The application registers it
// with the handler (internal/app/wire_vuln_eval.go), and a replay handler or a parse that starts a rescan in its own transaction writes it
// with [jobs.EnqueueTx], so the rows are one (R-HA-054, Q-HA-180, Q-ARCH-1392).
//
// Coalesce, not exclusive: under an exclusive key a setting changed after a run's last read of its inputs, before the run ended,
// found the running job and was never evaluated (Q-VULN-18). Two rescans of one repository still never run together.
// A superseded rescan does not hand its checkpoint over: what the waiting one was enqueued for, the suites a parse recorded for instance,
// is not in the inputs the checkpoint names, so the names before the cursor are evaluated again.
var RescanKind = jobs.DeclareKind(KindRescan, jobs.KindSpec{Queue: QueueDefault, DedupMode: jobs.Coalesce, Timeout: EvaluationTimeout})

// EvaluateKind is the kind KindEvaluate: queue default, coalesce, an hour per attempt, the default ten attempts. The application registers
// it with the handler (internal/app/wire_vuln_eval.go), and the replay of a repository's narrowings and claims writes it with
// [jobs.EnqueueTx] (R-REPO-061). A superseded evaluation hands its checkpoint over: every enqueue puts its work into the tables, so the
// handler sees in the request whether the cursor still holds.
var EvaluateKind = jobs.DeclareKind(KindEvaluate, jobs.KindSpec{
	Queue: QueueDefault, DedupMode: jobs.Coalesce, HandsOver: true, Timeout: EvaluationTimeout,
})

// The tasks (R-OPS-019) with their default schedules (R-VULN-004, R-VULN-014, R-VULN-025, R-VULN-031; cron, UTC). A task has the name
// of its kind. maintenance.tasks.<name> overrides the schedule; the configuration's defaults (internal/config) hold
// the same values, and a test holds the two equal.
const (
	TaskSyncOSV           = KindSyncOSV
	TaskSyncOSVFull       = KindSyncOSVFull
	TaskSyncKEV           = KindSyncKEV
	TaskSyncEOL           = KindSyncEOL
	TaskSyncEPSS          = KindSyncEPSS
	TaskFindingsRetention = KindFindingsRetention
	TaskImageScan         = KindImageScan
	TaskSyncTrivyDB       = KindSyncTrivyDB
	TaskSyncGrypeDB       = KindSyncGrypeDB
	TaskDismissalExpiry   = KindDismissalExpiry

	DefaultSyncOSVSchedule     = "*/15 * * * *"
	DefaultSyncOSVFullSchedule = "17 3 * * 0"
	DefaultSyncKEVSchedule     = "41 */6 * * *"
	DefaultSyncEOLSchedule     = "29 */6 * * *"
	// DefaultSyncEPSSSchedule asks every six hours with If-None-Match: the file of the day is published at about 13:30 UTC, and a run
	// a day would leave the source stale under the default stale_after of 24 hours whenever it started late (R-VULN-030, Q-VULN-372).
	DefaultSyncEPSSSchedule          = "37 */6 * * *"
	DefaultFindingsRetentionSchedule = "50 3 * * *"
	DefaultImageScanSchedule         = "*/5 * * * *"
	DefaultSyncTrivyDBSchedule       = "23 */6 * * *"
	DefaultSyncGrypeDBSchedule       = "53 */6 * * *"
	DefaultDismissalExpirySchedule   = "13 * * * *"
)

// TaskDefault is the default of one scheduled task.
type TaskDefault struct {
	Name     string
	Schedule string
	// DedupKey is the key the task's job is enqueued under; empty for the task's own name.
	DedupKey string
}

// TaskDefaults lists the tasks of R-VULN-025 in the order of the configuration.
func TaskDefaults() []TaskDefault {
	return []TaskDefault{
		{TaskSyncOSV, DefaultSyncOSVSchedule, DedupSyncOSV},
		{TaskSyncOSVFull, DefaultSyncOSVFullSchedule, DedupSyncOSV},
		{TaskSyncKEV, DefaultSyncKEVSchedule, ""},
		{TaskSyncEOL, DefaultSyncEOLSchedule, ""},
		{TaskSyncEPSS, DefaultSyncEPSSSchedule, ""},
		{TaskFindingsRetention, DefaultFindingsRetentionSchedule, ""},
		{TaskImageScan, DefaultImageScanSchedule, DedupImageScan},
		{TaskSyncTrivyDB, DefaultSyncTrivyDBSchedule, ""},
		{TaskSyncGrypeDB, DefaultSyncGrypeDBSchedule, ""},
		{TaskDismissalExpiry, DefaultDismissalExpirySchedule, ""},
	}
}

// SyncArgs are the parameters of a manual run of vuln-sync-osv and vuln-sync-osv-full, the body of
// POST /api/v1/system/tasks/{name}/run (R-VULN-004): {"acceptShrink": true} overrides the shrink guard once, and the
// override is recorded in the run's audit event.
type SyncArgs struct {
	AcceptShrink bool `json:"acceptShrink"`
}

// RescanArgs are the arguments of a vuln-rescan job (R-VULN-011): the repository by key and numeric ID. The arguments only
// name the repository; the inputs of the rescan are read from the repository snapshot when the job starts and again when it
// ends, because a coalescing enqueue that finds a running job drops the arguments of its own (Q-VULN-18). The API's rescan
// operation enqueues it with this type, under the dedup key RescanKey.
type RescanArgs struct {
	Repository   string `json:"repository"`
	RepositoryID int64  `json:"repositoryId"`
}
