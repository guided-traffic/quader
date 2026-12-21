package support

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
)

// The parameters of a bundle and its part list (R-OPS-027): what an administrator asks for, and which file of which part holds it.

// Part names.
const (
	// ClusterPart is the part the collection job writes on a worker.
	ClusterPart = "cluster"
	// replicaPrefix starts the part of one replica: replica/<name>.
	replicaPrefix = "replica/"
)

// ReplicaPart is the name of a replica's part.
func ReplicaPart(replica string) string { return replicaPrefix + replica }

// States of a bundle.
const (
	StateCollecting = "collecting"
	StateReady      = "ready"
	StatePartial    = "partial"
	StateFailed     = "failed"
)

// Bounds of the parameters.
const (
	maxNameLen         = 100
	maxDescriptionLen  = 1000
	maxGoroutineDumps  = 10
	maxDumpInterval    = 10 * time.Second
	defaultDumpCount   = 1
	defaultDumpPattern = "0s"
)

// Include is what a bundle holds, as stored in the row's parameters and shown by the API.
type Include struct {
	SystemInfo            bool   `json:"systemInfo"`
	EffectiveConfig       bool   `json:"effectiveConfig"`
	ConfigExport          bool   `json:"configExport"`
	Logs                  bool   `json:"logs"`
	GoroutineDumps        int    `json:"goroutineDumps"`
	GoroutineDumpInterval string `json:"goroutineDumpInterval"`
	HeapProfile           bool   `json:"heapProfile"`
	CPUProfileSeconds     int    `json:"cpuProfileSeconds"`
	Metrics               bool   `json:"metrics"`
	Database              bool   `json:"database"`
	SlowQueries           bool   `json:"slowQueries"`
	Jobs                  bool   `json:"jobs"`
}

// DumpInterval is the pause between two goroutine dumps; the stored text was validated at the creation.
func (in Include) DumpInterval() time.Duration {
	d, _ := time.ParseDuration(in.GoroutineDumpInterval)
	return d
}

// IncludeInput is the include object of a request: an absent member takes its default, the value of the example in R-OPS-027.
type IncludeInput struct {
	SystemInfo            *bool   `json:"systemInfo"`
	EffectiveConfig       *bool   `json:"effectiveConfig"`
	ConfigExport          *bool   `json:"configExport"`
	Logs                  *bool   `json:"logs"`
	GoroutineDumps        *int    `json:"goroutineDumps"`
	GoroutineDumpInterval *string `json:"goroutineDumpInterval"`
	HeapProfile           *bool   `json:"heapProfile"`
	CPUProfileSeconds     *int    `json:"cpuProfileSeconds"`
	Metrics               *bool   `json:"metrics"`
	Database              *bool   `json:"database"`
	SlowQueries           *bool   `json:"slowQueries"`
	Jobs                  *bool   `json:"jobs"`
}

// Request is the body of POST /api/v1/system/support-bundles.
type Request struct {
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Include     IncludeInput `json:"include"`
}

func or[T any](p *T, def T) T {
	if p == nil {
		return def
	}
	return *p
}

// Resolve fills the defaults and checks the bounds: a name of 1 to 100 characters, a description of at most 1,000, 0 to 10 goroutine
// dumps at most 10 s apart, and a CPU profile of at most maxCPUSeconds (support.max_cpu_profile_seconds). Every refusal names its
// member's pointer.
func (r Request) Resolve(maxCPUSeconds int) (Include, error) {
	in := r.Include
	out := Include{
		SystemInfo: or(in.SystemInfo, true), EffectiveConfig: or(in.EffectiveConfig, true), ConfigExport: or(in.ConfigExport, true),
		Logs: or(in.Logs, true), GoroutineDumps: or(in.GoroutineDumps, defaultDumpCount),
		GoroutineDumpInterval: or(in.GoroutineDumpInterval, defaultDumpPattern), HeapProfile: or(in.HeapProfile, true),
		CPUProfileSeconds: or(in.CPUProfileSeconds, 0), Metrics: or(in.Metrics, true), Database: or(in.Database, true),
		SlowQueries: or(in.SlowQueries, false), Jobs: or(in.Jobs, true),
	}
	var fields []errs.FieldError
	add := func(f errs.FieldError) { fields = append(fields, f) }
	switch {
	case strings.TrimSpace(r.Name) == "":
		add(errs.Required("/name", "The name is required and has at most "+strconv.Itoa(maxNameLen)+" characters."))
	case utf8.RuneCountInString(r.Name) > maxNameLen:
		add(errs.AtMost("/name", maxNameLen, errs.UnitCharacters))
	}
	if utf8.RuneCountInString(r.Description) > maxDescriptionLen {
		add(errs.AtMost("/description", maxDescriptionLen, errs.UnitCharacters))
	}
	if out.GoroutineDumps < 0 || out.GoroutineDumps > maxGoroutineDumps {
		add(errs.Between("/include/goroutineDumps", 0, maxGoroutineDumps, errs.UnitNumber))
	}
	switch d, err := time.ParseDuration(out.GoroutineDumpInterval); {
	case err != nil:
		add(errs.InvalidValue("/include/goroutineDumpInterval", errs.ReasonDuration, `A duration from "0s" to "10s", written like "2s".`))
	case d < 0 || d > maxDumpInterval:
		add(errs.Between("/include/goroutineDumpInterval", 0, int64(maxDumpInterval/time.Second), errs.UnitSeconds))
	default:
		out.GoroutineDumpInterval = d.String()
	}
	if out.CPUProfileSeconds < 0 || out.CPUProfileSeconds > maxCPUSeconds {
		add(errs.Between("/include/cpuProfileSeconds", 0, int64(maxCPUSeconds), errs.UnitSeconds).Saying(
			"Between 0 and " + strconv.Itoa(maxCPUSeconds) + " seconds, the installation's support.max_cpu_profile_seconds."))
	}
	if len(fields) > 0 {
		return Include{}, errs.E(errs.Invalid, errs.CodeValidation, "The request is invalid.", errs.WithFields(fields...))
	}
	return out, nil
}

// Item states of the part list.
const (
	// ItemIncluded is a file the part holds.
	ItemIncluded = "included"
	// ItemExcluded is a file the parameters did not ask for.
	ItemExcluded = "excluded"
	// ItemAbsent is a file asked for that this installation cannot give; Reason says why.
	ItemAbsent = "absent"
	// ItemFailed is a file asked for whose capture failed; Reason holds the redacted error.
	ItemFailed = "failed"
)

// Item is one file of a part as the manifest and the part list name it.
type Item struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

// The files of the parts.
const (
	itemReplica         = "replica.json"
	itemLogs            = "logs.jsonl"
	itemHeap            = "heap.pb.gz"
	itemCPU             = "cpu.pb.gz"
	itemMetrics         = "metrics.txt"
	itemReadiness       = "readiness.json"
	itemPools           = "pools.json"
	itemValkey          = "valkey.json"
	itemSystemInfo      = "system-info.json"
	itemEffectiveConfig = "effective-config.json"
	itemConfigExport    = "config-export.json"
	itemReplicas        = "replicas.json"
	itemLocks           = "locks.json"
	itemBackupRuns      = "backup-runs.json"
	itemTasks           = "tasks.json"
	itemFailedJobs      = "failed-jobs.json"
	itemDatabase        = "database.json"
	itemSlowQueries     = "slow-queries.json"
)

// ConfigExportAbsent is why config-export.json is never included: the configuration export of R-OPS-032 is part of configuration as
// code, which is not built (Q-OPS-490). The part list says so instead of leaving the file out silently.
const ConfigExportAbsent = "configuration as code (R-OPS-032) is not built, so there is no configuration export"

// goroutineItem is the name of the n-th goroutine dump, from 1.
func goroutineItem(n int) string { return "goroutines-" + strconv.Itoa(n) + ".txt" }

// planned is one file of a part list with whether the parameters ask for it.
type planned struct {
	name  string
	asked bool
}

// ReplicaPlan is the files of a replica's part in their order, each with whether the parameters ask for it. replica.json, the
// readiness, the pools and the Valkey client state are always there.
func ReplicaPlan(in Include) []Item {
	p := []planned{{itemReplica, true}, {itemLogs, in.Logs}}
	for n := 1; n <= max(in.GoroutineDumps, 1); n++ {
		p = append(p, planned{goroutineItem(n), in.GoroutineDumps >= n})
	}
	p = append(p, planned{itemHeap, in.HeapProfile}, planned{itemCPU, in.CPUProfileSeconds > 0}, planned{itemMetrics, in.Metrics},
		planned{itemReadiness, true}, planned{itemPools, true}, planned{itemValkey, true})
	return plan(p)
}

// ClusterPlan is the files of the cluster part in their order. The replicas, the locks and the backup runs are always there;
// config-export.json is absent while configuration as code is not built.
func ClusterPlan(in Include) []Item {
	out := plan([]planned{
		{itemSystemInfo, in.SystemInfo},
		{itemEffectiveConfig, in.EffectiveConfig},
		{itemConfigExport, in.ConfigExport},
		{itemReplicas, true},
		{itemLocks, true},
		{itemBackupRuns, true},
		{itemTasks, in.Jobs},
		{itemFailedJobs, in.Jobs},
		{itemDatabase, in.Database},
		{itemSlowQueries, in.SlowQueries},
	})
	for i := range out {
		if out[i].Name == itemConfigExport && out[i].State == ItemIncluded {
			out[i] = Item{Name: itemConfigExport, State: ItemAbsent, Reason: ConfigExportAbsent}
		}
	}
	return out
}

func plan(p []planned) []Item {
	out := make([]Item, 0, len(p))
	for _, f := range p {
		st := ItemExcluded
		if f.asked {
			st = ItemIncluded
		}
		out = append(out, Item{Name: f.name, State: st})
	}
	return out
}
