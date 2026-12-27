// Package cleanup is the engine of the cleanup rules (storage.md R-STOR-037 to R-STOR-042, the owner's #82 "Speicher aufräumen" of
// 2026-12-05): rules over the versions of the packages of a repository (the files of a format without versions) that delete what they
// select or mark it for a scheduled deletion, permanent on a schedule or one-time, of one repository or instance-wide over the
// repositories their selectors name.
//
// A rule's conditions combine with AND ([Conditions]); what they read is stored with every version (its order, its pre-release flag,
// its creation, its files' downloads) and the format's release lines ([Format], formats.VersionLiner). The engine protects, whatever a
// rule says, a package's latest version, the versions the format withholds, the versions its format protects (formats.CleanupProtector)
// and what a person kept against the rule ([Exception]).
//
// A run is a row of cleanup_runs and a job: a preview changes nothing, an apply does the rule's action, an execution deletes the marks
// whose time came, after evaluating each again, so it only ever deletes less than the marks said. A removal goes through the item store
// in a transaction that holds the package's row and evaluates the package again, so a push or a download committed meanwhile changes
// the outcome. At most cleanup.max_concurrent_runs runs run across the replicas, counted under the lock of cleanup_run_gate; the dispatch
// task cleanup-dispatch starts the rules whose time came, the executions whose marks are due and the runs that wait.
package cleanup

import (
	"encoding/json"
	"time"

	"github.com/guided-traffic/quader/internal/qname"
)

// The lifetimes of a rule.
const (
	// Once runs one time, now or at RunAt, and stays as a record with its runs.
	Once = "once"
	// Permanent runs on its schedule.
	Permanent = "permanent"
)

// The actions of a rule.
const (
	// ActionDelete removes what the rule selects in the run.
	ActionDelete = "delete"
	// ActionSchedule marks what the rule selects for a scheduled deletion.
	ActionSchedule = "schedule"
)

// The ways a rule's marks are executed.
const (
	// ExecuteButton: by a person's POST …/execute only.
	ExecuteButton = "button"
	// ExecuteAt: at a date and time (a one-time rule).
	ExecuteAt = "at"
	// ExecuteAfterDays: the given days after each version was marked (a permanent rule).
	ExecuteAfterDays = "afterDays"
)

// The kinds of a run.
const (
	KindPreview = "preview"
	KindApply   = "apply"
	KindExecute = "execute"
)

// The statuses of a run (R-STOR-042).
const (
	StatusQueued              = "queued"
	StatusRunning             = "running"
	StatusStopping            = "stopping"
	StatusCompleted           = "completed"
	StatusCompletedWithErrors = "completed-with-errors"
	StatusStopped             = "stopped"
	StatusStoppedLimit        = "stopped-limit"
	StatusFailed              = "failed"
)

// The statuses of a run's item.
const (
	ItemSelected  = "selected"
	ItemMarked    = "marked"
	ItemUnmarked  = "unmarked"
	ItemRemoved   = "removed"
	ItemUnmatched = "unmatched"
	ItemFailed    = "failed"
	// ItemSkipped is a repository the run did not judge, one row per repository with the reason (R-BAS-140): a Bastion that
	// distributes it leaves its downloads unknown to "not downloaded for N days".
	ItemSkipped = "skipped"
	// ItemKept is a version the rule matched and a protection kept, with every reason that kept it (Q-STOR-790).
	ItemKept = "kept"
)

// Reason is why a run kept a version its rule matched (storage.md R-STOR-042, Q-STOR-790): Kind names the protection, Detail the
// instance of it a person reads (the dist-tag `next`, the suite `bookworm/main/amd64`, the ref `main`). The core's kinds carry no
// detail; a format's are its formats.Protection as it names them.
type Reason struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail,omitempty"`
}

// The kinds of a [Reason] the core gives, whatever the format.
const (
	// ReasonLatest: the version is its package's latest.
	ReasonLatest = "latest"
	// ReasonException: a person kept the version against the rule (R-STOR-041).
	ReasonException = "exception"
	// ReasonWithheld: the format withholds the version (a restore's replay, R-HA-054); it is the administrator's.
	ReasonWithheld = "withheld"
)

// Held is a unit a rule matched and kept, with every reason that kept it: the core's first, then the format's.
type Held struct {
	Unit
	Reasons []Reason
}

// The scopes of a rule.
const (
	ScopeRepository = "repository"
	ScopeInstance   = "instance"
)

// ReservedKey is the key no instance-wide rule may have: POST /api/v1/cleanup-rules/disable-all sits where its key would (R-API-004).
const ReservedKey = "disable-all"

// PreviewKey is the key no rule of either scope may have: POST …/cleanup-rules/preview, the preview of an unsaved rule, sits where its
// key would (R-API-004, Q-STOR-554).
const PreviewKey = "preview"

// Conditions are what a rule selects by; every given one must hold (AND). At least one is required, so a rule never selects a whole
// scope by accident (R-STOR-038). A zero or false member is not given.
type Conditions struct {
	// NotDownloadedForDays: the version's last download (or, never downloaded, its creation) is older than the days.
	NotDownloadedForDays int `json:"notDownloadedForDays,omitempty"`
	// OlderThanDays: the version was stored longer ago than the days.
	OlderThanDays int `json:"olderThanDays,omitempty"`
	// KeepNewest: the newest N versions of each package, in the format's order, are never selected; alone it selects the rest.
	KeepNewest int `json:"keepNewest,omitempty"`
	// KeepNewestRevisions: the newest N revisions of each version are never selected; the rule's unit is then the revision, not the
	// version (revisions.go), and it goes with no condition that ranks versions. Only for a format whose versions have revisions.
	KeepNewestRevisions int `json:"keepNewestRevisions,omitempty"`
	// NotInCurrentMajor: the version's major is below the major of its line's latest release.
	NotInCurrentMajor bool `json:"notInCurrentMajor,omitempty"`
	// OlderPatchOfOlderMinor: in every major.minor below its line's latest, every version below that minor's highest.
	OlderPatchOfOlderMinor bool `json:"olderPatchOfOlderMinor,omitempty"`
	// PrereleasesOnly: only pre-releases.
	PrereleasesOnly bool `json:"prereleasesOnly,omitempty"`
}

// any reports whether a condition is given.
func (c Conditions) any() bool {
	return c.NotDownloadedForDays > 0 || c.OlderThanDays > 0 || c.KeepNewest > 0 || c.KeepNewestRevisions > 0 || c.NotInCurrentMajor ||
		c.OlderPatchOfOlderMinor || c.PrereleasesOnly
}

// revisions reports whether the rule's unit is a revision of a version.
func (c Conditions) revisions() bool { return c.KeepNewestRevisions > 0 }

// lines reports whether a condition of release lines is given.
func (c Conditions) lines() bool { return c.NotInCurrentMajor || c.OlderPatchOfOlderMinor }

// versions reports whether the spec names a condition or a pattern over versions: in a repository read as modules (R-GENERIC-012) it
// selects whole versions, and without modules it selects nothing.
func (s Spec) versions() bool {
	c := s.Conditions
	return c.KeepNewest > 0 || c.lines() || c.PrereleasesOnly ||
		len(s.Packages.Include)+len(s.Packages.Exclude)+len(s.Versions.Include)+len(s.Versions.Exclude) > 0
}

// Patterns are an include and an exclude list of one dimension: a unit matches when it matches an include pattern, if there is one,
// and no exclude pattern. An exclude is the "protected" version or package of a rule.
type Patterns struct {
	Include []string `json:"include"`
	Exclude []string `json:"exclude"`
}

// Repositories are the selectors of an instance-wide rule (R-AUTHZ-004 in an instance context): the repositories one include names and
// no exclude names.
type Repositories struct {
	Include []string `json:"include"`
	Exclude []string `json:"exclude"`
}

// Spec is what a rule selects: its conditions and patterns and, instance-wide, its formats and repositories.
type Spec struct {
	Conditions Conditions `json:"conditions"`
	// Packages match the normalized package name, Versions the normalized version, both with the name glob of R-AUTHZ-005; Paths match
	// the path of a format whose unit is the file, with its path pattern.
	Packages Patterns `json:"packages"`
	Versions Patterns `json:"versions"`
	Paths    Patterns `json:"paths"`
	// Formats are the formats an instance-wide rule reaches (at least one); empty for a repository's rule, which has its repository's.
	Formats []string `json:"formats,omitempty"`
	// Repositories are the selectors of an instance-wide rule; nil for a repository's rule.
	Repositories *Repositories `json:"repositories,omitempty"`
}

// Execute is how a rule's marks are executed.
type Execute struct {
	Mode      string     `json:"mode"`
	At        *time.Time `json:"at,omitempty"`
	AfterDays int        `json:"afterDays,omitempty"`
}

// Rule is a stored rule.
type Rule struct {
	ID string
	// RepoID is the repository of a repository's rule, 0 for an instance-wide rule.
	RepoID      int64
	Key         string
	Description string
	Enabled     bool
	Lifetime    string
	Schedule    string
	RunAt       *time.Time
	Action      string
	Execute     Execute
	Spec        Spec
	NextRunAt   *time.Time
	Revision    int64
	CreatedAt   time.Time
	CreatedBy   string
	UpdatedAt   time.Time
	UpdatedBy   string
}

// Scope is the rule's scope name.
func (r Rule) Scope() string {
	if r.RepoID == 0 {
		return ScopeInstance
	}
	return ScopeRepository
}

// ruleDoc is a rule row as to_jsonb writes it.
type ruleDoc struct {
	ID               string          `json:"id"`
	RepoID           *int64          `json:"repo_id"`
	Key              string          `json:"key"`
	Description      string          `json:"description"`
	Enabled          bool            `json:"enabled"`
	Lifetime         string          `json:"lifetime"`
	Schedule         *string         `json:"schedule"`
	RunAt            *time.Time      `json:"run_at"`
	Action           string          `json:"action"`
	ExecuteMode      string          `json:"execute_mode"`
	ExecuteAt        *time.Time      `json:"execute_at"`
	ExecuteAfterDays *int            `json:"execute_after_days"`
	Spec             json.RawMessage `json:"spec"`
	NextRunAt        *time.Time      `json:"next_run_at"`
	Revision         int64           `json:"revision"`
	CreatedAt        time.Time       `json:"created_at"`
	CreatedBy        *string         `json:"created_by"`
	UpdatedAt        time.Time       `json:"updated_at"`
	UpdatedBy        *string         `json:"updated_by"`
}

func parseRule(doc string) (Rule, error) {
	var d ruleDoc
	if err := json.Unmarshal([]byte(doc), &d); err != nil {
		return Rule{}, err
	}
	r := Rule{
		ID: d.ID, Key: d.Key, Description: d.Description, Enabled: d.Enabled, Lifetime: d.Lifetime, RunAt: d.RunAt, Action: d.Action,
		Execute: Execute{Mode: d.ExecuteMode, At: d.ExecuteAt}, NextRunAt: d.NextRunAt, Revision: d.Revision, CreatedAt: d.CreatedAt,
		UpdatedAt: d.UpdatedAt,
	}
	if d.RepoID != nil {
		r.RepoID = *d.RepoID
	}
	if d.Schedule != nil {
		r.Schedule = *d.Schedule
	}
	if d.ExecuteAfterDays != nil {
		r.Execute.AfterDays = *d.ExecuteAfterDays
	}
	if d.CreatedBy != nil {
		r.CreatedBy = *d.CreatedBy
	}
	if d.UpdatedBy != nil {
		r.UpdatedBy = *d.UpdatedBy
	}
	if err := json.Unmarshal(d.Spec, &r.Spec); err != nil {
		return Rule{}, err
	}
	return r, nil
}

// Snapshot is the configuration of a rule as a run keeps it.
type Snapshot struct {
	Key         string  `json:"key"`
	Scope       string  `json:"scope"`
	Description string  `json:"description"`
	Enabled     bool    `json:"enabled"`
	Lifetime    string  `json:"lifetime"`
	Schedule    string  `json:"schedule,omitempty"`
	Action      string  `json:"action"`
	Execute     Execute `json:"execute"`
	Spec        Spec    `json:"spec"`
	Revision    int64   `json:"revision"`
}

// SnapshotOf is the snapshot of a rule.
func SnapshotOf(r Rule) Snapshot {
	return Snapshot{
		Key: r.Key, Scope: r.Scope(), Description: r.Description, Enabled: r.Enabled, Lifetime: r.Lifetime, Schedule: r.Schedule,
		Action: r.Action, Execute: r.Execute, Spec: r.Spec, Revision: r.Revision,
	}
}

// Counters are what a run counted.
type Counters struct {
	Evaluated int64 `json:"evaluated"`
	Selected  int64 `json:"selected"`
	Marked    int64 `json:"marked"`
	Unmarked  int64 `json:"unmarked"`
	Removed   int64 `json:"removed"`
	Unmatched int64 `json:"unmatched"`
	Failed    int64 `json:"failed"`
	// Kept counts the versions the rule matched and a protection kept; the run lists the first cleanup.max_kept_items_per_run as items of
	// the status kept and counts the rest in KeptUnlisted (R-STOR-042).
	Kept         int64 `json:"kept"`
	KeptUnlisted int64 `json:"kept_unlisted"`
	Bytes        int64 `json:"bytes"`
	BytesFreed   int64 `json:"bytes_freed"`
}

// Run is a stored run.
type Run struct {
	ID          string          `json:"id"`
	RuleID      *string         `json:"rule_id"`
	Scope       string          `json:"scope"`
	RepoID      *int64          `json:"repo_id"`
	RuleKey     string          `json:"rule_key"`
	Snapshot    json.RawMessage `json:"rule_snapshot"`
	Kind        string          `json:"kind"`
	Trigger     string          `json:"trigger"`
	TriggeredBy *string         `json:"triggered_by"`
	Status      string          `json:"status"`
	JobID       *string         `json:"job_id"`
	QueuedAt    time.Time       `json:"queued_at"`
	StartedAt   *time.Time      `json:"started_at"`
	FinishedAt  *time.Time      `json:"finished_at"`
	ErrorCode   *string         `json:"error_code"`
	ErrorDetail *string         `json:"error_detail"`
	Counters
}

// Open reports whether the run waits or runs.
func (r Run) Open() bool {
	return r.Status == StatusQueued || r.Status == StatusRunning || r.Status == StatusStopping
}

func parseRun(doc string) (Run, error) {
	var r Run
	err := json.Unmarshal([]byte(doc), &r)
	return r, err
}

// RunItem is what a run did to one version or file.
type RunItem struct {
	Seq            int64      `json:"seq"`
	RepoID         int64      `json:"repo_id"`
	Repository     string     `json:"repository"`
	Package        string     `json:"package"`
	Version        string     `json:"version"`
	Path           string     `json:"path"`
	VersionID      *int64     `json:"version_id"`
	ItemID         *int64     `json:"item_id"`
	Size           int64      `json:"size"`
	BytesFreed     int64      `json:"bytes_freed"`
	CreatedAt      *time.Time `json:"created_at"`
	LastDownloadAt *time.Time `json:"last_download_at"`
	// RevisedAt is the time of the revision the item is, nil for every other unit.
	RevisedAt *time.Time `json:"revised_at"`
	Status    string     `json:"status"`
	Message   *string    `json:"message"`
	// Reasons are why a kept item was kept; none for every other status.
	Reasons []Reason `json:"reasons"`
}

// Mark is a version or file a rule marked for a scheduled deletion.
type Mark struct {
	ID        string
	RepoID    int64
	VersionID int64
	ItemID    int64
	Package   string
	Version   string
	// RevisedAt is the time of the revision marked, nil for every other unit.
	RevisedAt *time.Time
	MarkedAt  time.Time
	ExecuteAt *time.Time
}

// Exception is a version or file a person kept against a rule.
type Exception struct {
	ID        string
	RepoID    int64
	VersionID int64
	ItemID    int64
	Package   string
	Version   string
	// RevisedAt is the time of the revision kept, nil for every other unit.
	RevisedAt *time.Time
	CreatedAt time.Time
	CreatedBy string
}

// UnitMark is the mark of a unit as its reads show it, a version's or a file's of a format without versions: the badge "deletion
// scheduled".
type UnitMark struct {
	MarkID  string
	RuleKey string
	Scope   string
	// Repo is the repository whose row or file the mark deletes, where Keep is decided and a repository's rule is found.
	Repo      qname.Repo
	MarkedAt  time.Time
	ExecuteAt *time.Time
	// Version is the version a file is deleted with, on the read of a file of a package version (storage.md Q-STOR-803); nil on a
	// version's read and on a file's own mark.
	Version *MarkedVersion
}

// MarkedVersion is the version whose mark a file's read carries: its format, package (the normalized name and the display name) and
// version, which name its page.
type MarkedVersion struct {
	Format, Package, DisplayName, Version string
}

// micros is a time as microseconds since the epoch, 0 for nil.
func micros(t *time.Time) int64 {
	if t == nil {
		return 0
	}
	return t.UnixMicro()
}

// fromMicros is the time of microseconds, nil for 0.
func fromMicros(us int64) *time.Time {
	if us == 0 {
		return nil
	}
	t := time.UnixMicro(us).UTC()
	return &t
}
