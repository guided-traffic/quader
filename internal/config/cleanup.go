package config

import "time"

// Cleanup bounds the cleanup rules of the repositories (storage.md R-STOR-040, R-STOR-042): how often a permanent rule may run, how many
// runs run across the replicas and wait per project, how much one run may do, and how long the runs' history is kept. The rules themselves are
// written through the API by the repositories' maintainers and the administrators; none is declared here. The dispatch is
// maintenance.tasks.cleanup-dispatch.
type Cleanup struct {
	MinScheduleInterval   time.Duration `yaml:"min_schedule_interval" default:"6h" validate:"min=1m,max=720h" doc:"The shortest time between two runs a permanent cleanup rule's schedule may name; a schedule two of whose fire times in the four years after its save lie closer answers 422 schedule_too_frequent (R-STOR-040)."`
	MaxConcurrentRuns     int           `yaml:"max_concurrent_runs" default:"3" validate:"min=1,max=100" doc:"Cleanup runs (previews, applications and executions of marks) that run at the same time across the replicas; further runs wait as queued, and a free slot goes to the project with the fewest running runs (R-STOR-040)."`
	QueueSize             int           `yaml:"queue_size" default:"10" validate:"min=1,max=10000" doc:"Cleanup runs of one project that may wait; the instance-wide rules have as many places of their own. A person's further run answers 429 cleanup_queue_full and a scheduled one is put off to the next dispatch (R-STOR-040)."`
	MaxVersionsPerRun     int           `yaml:"max_versions_per_run" default:"100000" validate:"min=1,max=10000000" doc:"Versions (or files) one run removes or marks before it stops with stopped-limit; the next run goes on from what is left (R-STOR-040). It also bounds the audit events of one run."`
	MaxKeptItemsPerRun    int           `yaml:"max_kept_items_per_run" default:"10000" validate:"min=1,max=10000000" doc:"Kept versions (or files) one run lists as its items with why a protection kept them; it counts every one, and the ones past this bound only in keptUnlisted (R-STOR-042)."`
	MaxRunDuration        time.Duration `yaml:"max_run_duration" default:"2h" validate:"min=1m,max=24h" doc:"How long one cleanup run may run, counted from its first start; it then stops with stopped-limit and the next run goes on (R-STOR-040)."`
	ErrorThresholdPercent int           `yaml:"error_threshold_percent" default:"10" validate:"min=1,max=100" doc:"A run stops as failed when this share of its removals failed, after at least 100 attempts (R-STOR-040)."`
	BatchSize             int           `yaml:"batch_size" default:"500" validate:"min=1,max=10000" doc:"Versions (or files) a run removes or marks in one transaction (R-STOR-040)."`
	HistoryRetention      time.Duration `yaml:"history_retention" default:"2160h" validate:"min=24h" doc:"How long a finished cleanup run is kept (R-STOR-042)."`
	ItemDetailRetention   time.Duration `yaml:"item_detail_retention" default:"720h" validate:"min=1h" doc:"How long the versions a run selected, marked or removed are kept; the run's CSV report is read from them (R-STOR-042)."`
}
